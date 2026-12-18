package workbench

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"slices"

	"github.com/lima-vm/lima/v2/pkg/limatype"
	"github.com/lima-vm/lima/v2/pkg/limatype/filenames"
	"github.com/lima-vm/lima/v2/pkg/limayaml"
	"github.com/lima-vm/lima/v2/pkg/yqutil"
	"github.com/sylvinus/agent-vm/internal/cage"
	"github.com/sylvinus/agent-vm/internal/guestos"
	"github.com/sylvinus/agent-vm/internal/hostimage"
	"github.com/sylvinus/agent-vm/internal/version"
	"github.com/sylvinus/agent-vm/internal/vm"
)

type coldInput struct {
	path        string
	info        os.FileInfo
	replacement []byte
}

func (f coldInput) unchanged() error {
	info, err := os.Lstat(f.path)
	if err != nil || !os.SameFile(f.info, info) || info.Size() != f.info.Size() || !info.ModTime().Equal(f.info.ModTime()) {
		return errors.New("导出期间源文件已变化，迁移已取消")
	}
	return nil
}
func (f coldInput) write(w io.Writer, buf []byte) error {
	var r io.Reader
	size := f.info.Size()
	if f.replacement != nil {
		size = int64(len(f.replacement))
		r = bytes.NewReader(f.replacement)
	} else {
		in, err := os.Open(f.path)
		if err != nil {
			return err
		}
		defer in.Close()
		if info, err := in.Stat(); err != nil || !os.SameFile(info, f.info) {
			return errors.New("源文件已被替换")
		}
		r = in
	}
	hash := sha256.New()
	n, err := io.CopyBuffer(io.MultiWriter(w, hash), io.LimitReader(r, size), buf)
	if err != nil {
		return err
	}
	if n != size {
		return io.ErrUnexpectedEOF
	}
	_, err = w.Write(hash.Sum(nil))
	return err
}

func coldSource(ctx context.Context, config string) (coldManifest, map[string]coldInput, error) {
	profile := filepath.Dir(config)
	m := coldManifest{Version: version.Version, Platform: runtime.GOOS, Arch: runtime.GOARCH}
	if _, err := cage.LoadEnvironmentRecord(profile); err != nil {
		return m, nil, err
	}
	mac, err := guestos.LoadMacOSProfile(profile)
	if err != nil {
		return m, nil, err
	}
	if mac != nil {
		m.Instance, m.System = "mac", guestos.MacOS
	} else {
		m.Instance = cage.InstanceName(profile, cage.EnvironmentDir(profile))
		m.IdentityDir = cage.EnvironmentIdentityDir(profile)
		m.System, err = hostimage.LinuxSystem(filepath.Join(profile, "state"))
		if err != nil {
			return m, nil, err
		}
	}
	dir := filepath.Join(profile, "state", "lima", m.Instance)
	if err = cage.AllowDiskResizeStart(dir, ""); err != nil {
		return m, nil, err
	}
	for _, name := range []string{cage.LimaInitialProvision, filenames.SwtpmDir, filenames.BaseDiskLegacy, filenames.ISO} {
		if _, e := os.Lstat(filepath.Join(dir, name)); !os.IsNotExist(e) {
			return m, nil, fmt.Errorf("检测到未完成的初始化或额外磁盘依赖 %s，已停止导出", name)
		}
	}
	slots := m.slots()
	var keys []string
	for key := range slots {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	files := map[string]coldInput{}
	for _, key := range keys {
		path := filepath.Join(profile, slots[key])
		if key == "config.json" {
			path = config
		}
		info, e := os.Lstat(path)
		if os.IsNotExist(e) {
			continue
		}
		if e != nil {
			return m, nil, e
		}
		if !info.Mode().IsRegular() {
			return m, nil, fmt.Errorf("拒绝迁移链接或特殊文件 %s", key)
		}
		for parent := filepath.Dir(path); parent != profile && parent != filepath.Join(profile, "state"); parent = filepath.Dir(parent) {
			st, e := os.Lstat(parent)
			if e != nil || !st.IsDir() || st.Mode()&(os.ModeIrregular|os.ModeSymlink) != 0 || parent == filepath.Dir(parent) {
				return m, nil, errors.New("迁移源含有外部目录链接")
			}
		}
		files[key] = coldInput{path: path, info: info}
		m.Files = append(m.Files, coldFile{key, info.Size()})
	}
	if err = m.validate(); err != nil {
		return m, nil, err
	}
	if err = m.checkProfile(profile, config, false); err != nil {
		return m, nil, err
	}
	for i, entry := range m.Files {
		f := files[entry.Slot]
		switch entry.Slot {
		case "account.json":
			a, e := loadLocalAccount(profile)
			if e != nil {
				return m, nil, e
			}
			if a.record == nil {
				return m, nil, errors.New("原账户缺失")
			}
			a.record.Devices = nil
			a.record.TrustedDevice = ""
			a.record.TrustedUnlock = nil
			f.replacement, err = json.Marshal(a.record)
		case "workbench.json":
			prefs := readPreferences(profile)
			prefs.Workspace = ""
			prefs.MobileRelay = ""
			f.replacement, err = json.Marshal(prefs)
		case "vm/lima.yaml":
			var data []byte
			data, err = os.ReadFile(f.path)
			if err == nil {
				f.replacement, err = yqutil.EvaluateExpression(ctx, ".mounts = []", data)
			}
		default:
			continue
		}
		if err != nil {
			return m, nil, err
		}
		files[entry.Slot] = f
		m.Files[i].Size = int64(len(f.replacement))
	}
	return m, files, m.validate()
}

func (m coldManifest) checkProfile(profile, config string, restored bool) error {
	cfg, err := cage.Load(config)
	if err != nil {
		return err
	}
	if cfg.GuestProfile == nil {
		return errors.New("原始客机配置缺失")
	}
	dir := filepath.Join(profile, "state", "lima", m.Instance)
	yaml, err := os.ReadFile(filepath.Join(dir, filenames.LimaYAML))
	if err != nil {
		return err
	}
	var y limatype.LimaYAML
	if err = limayaml.Unmarshal(yaml, &y, "migration"); err != nil {
		return err
	}
	if y.GuestIdentity == nil || y.GuestIdentity.Validate() != nil {
		return errors.New("缺少有效的持久虚拟机身份，不会生成新身份")
	}
	if restored && len(y.Mounts) != 0 {
		return errors.New("请在目标主机重新授权共享目录")
	}
	if y.VMType != nil && *y.VMType == "default" {
		y.VMType = nil
	}
	if err = vm.NetworkConfined(&y); err != nil {
		return err
	}
	for _, forward := range y.PortForwards {
		if !forward.Ignore {
			return errors.New("虚拟机包含额外端口转发，不能自动迁移")
		}
	}
	if len(y.AdditionalDisks) > 0 {
		return errors.New("存在外部数据盘，无法生成独立迁移包")
	}
	arch := map[string]string{"amd64": "x86_64", "arm64": "aarch64"}[runtime.GOARCH]
	if y.Arch != nil && *y.Arch != "default" && *y.Arch != arch {
		return errors.New("虚拟机架构与主机不匹配")
	}
	if y.VMType != nil && *y.VMType == "vz" && runtime.GOOS != "darwin" {
		return errors.New("虚拟化后端不兼容")
	}
	if y.VMType != nil && *y.VMType == "vz" {
		if info, e := os.Stat(filepath.Join(dir, filenames.VzIdentifier)); e != nil || info.Size() == 0 {
			return errors.New("缺少 VZ 机器标识")
		}
	}
	if m.Instance == "mac" {
		mac, err := guestos.LoadMacOSProfile(profile)
		if err != nil || mac == nil {
			return errors.New("macOS 客机绑定验证失败")
		}
	} else {
		system, err := hostimage.LinuxSystem(filepath.Join(profile, "state"))
		if err != nil || system != m.System || y.OS != nil && *y.OS != "Linux" && *y.OS != "default" {
			return errors.New("Linux 客机系统记录不匹配")
		}
	}
	return checkColdDisk(filepath.Join(dir, filenames.Disk))
}

func checkColdDisk(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	var h [104]byte
	if _, err = io.ReadFull(f, h[:]); err != nil {
		return err
	}
	if string(h[:4]) == "QFI\xfb" {
		v := binary.BigEndian.Uint32(h[4:])
		if v != 2 && v != 3 || binary.BigEndian.Uint64(h[8:]) != 0 || binary.BigEndian.Uint32(h[16:]) != 0 ||
			v == 3 && binary.BigEndian.Uint64(h[72:])&7 != 0 {
			return errors.New("QCOW2 包含外部依赖、未完成写入或不支持的格式")
		}
	}
	return nil
}

func (m coldManifest) prepareTarget(ctx context.Context, stage, target string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := m.checkProfile(stage, filepath.Join(stage, "config.json"), true); err != nil {
		return err
	}
	a, err := loadLocalAccount(stage)
	if err != nil {
		return err
	}
	if a.record == nil || a.record.TrustedDevice != "" || a.record.TrustedUnlock != nil || len(a.record.Devices) > 0 {
		return errors.New("迁移包含有原设备的信任记录")
	}
	if readPreferences(stage).Workspace != "" {
		return errors.New("请在目标电脑上重新授权项目")
	}
	env := cage.EnvironmentRecord{Directory: cage.DefaultEnvironmentDir(target), IdentityDirectory: m.IdentityDir}
	if err = writePrivate(filepath.Join(stage, "environment.json"), env); err != nil {
		return err
	}
	if m.Instance != "mac" && cage.InstanceName(stage, env.Directory) != m.Instance {
		return errors.New("无法定位原虚拟机")
	}
	if err = writePrivate(filepath.Join(stage, "initialization.json"), initializationRecord{Version: 1, Completed: true}); err != nil {
		return err
	}
	return writePrivate(filepath.Join(stage, "network-intent.json"), networkIntent{Version: 1, Paused: true, PauseVersion: 1})
}
