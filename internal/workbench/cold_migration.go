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
	"strings"

	"github.com/lima-vm/lima/v2/pkg/limatype/filenames"
	"github.com/sylvinus/agent-vm/internal/cage"
	"github.com/sylvinus/agent-vm/internal/coldmove"
	"github.com/sylvinus/agent-vm/internal/host"
	"github.com/sylvinus/agent-vm/internal/managedproxy"
	"github.com/sylvinus/agent-vm/internal/paths"
	"github.com/sylvinus/agent-vm/internal/state"
	"github.com/sylvinus/agent-vm/internal/version"
	"github.com/sylvinus/agent-vm/internal/vmname"
)

// No archive-supplied paths are extracted. Slots are mapped to a fixed list
// on both hosts, including the original instance's version markers.
type coldManifest struct {
	Version        string
	Platform       string
	Arch           string
	Instance       string
	IdentityDir    string
	IdentitySHA256 [sha256.Size]byte
	System         string
	Files          []coldFile
}
type coldFile struct {
	Slot string
	Size int64
}

const coldMemorySettings = "memory-backups/settings.json"

func (m coldManifest) slots() map[string]string {
	slots := map[string]string{}
	// Never install the source's encrypted host directory as a live grant.
	// It can only be interpreted after the user unlocks the destination.
	slots[coldMemorySettings] = filepath.Join("memory-backups", "imported", "settings.json")
	for _, p := range []string{
		"config.json", "account.json", "guest-profile.json", "dns.json", "password-vault.json",
		"favorites.json", "workbench.json", "appearance.json", "claude-accounts.json", aiProfileFile, "resource-limits.json",
		"proxy/sources.json", "state/lima/_config/user", "state/lima/_config/user.pub",
	} {
		slots[p] = p
	}
	if m.Instance == "mac" {
		slots["macos-guest.json"] = "macos-guest.json"
		slots["macos-known-hosts"] = "macos-known-hosts"
	} else {
		for _, p := range []string{"state/guest-media/host-system.yaml", "state/guest-media/host-system-source.json"} {
			slots[p] = p
		}
		for _, k := range []string{state.VersionOf, state.BuiltByOf, state.SSHFSOf, state.TermOf} {
			slots[k] = "state/" + k + m.Instance
		}
	}
	for _, k := range []string{filenames.LimaYAML, filenames.Disk, filenames.LimaVersion,
		filenames.Kernel, filenames.KernelCmdline, filenames.Initrd, filenames.QemuEfiCodeFD,
		filenames.VzIdentifier, filenames.VzHwModel, filenames.VzAux, filenames.VzEfi,
		filenames.MacOSBootDisk, "cage-macos-identity.json", "qemu-efi-vars.fd"} {
		slots["vm/"+k] = "state/lima/" + m.Instance + "/" + k
	}
	return slots
}

func (m coldManifest) validate() error {
	if m.Platform != runtime.GOOS || m.Arch != runtime.GOARCH || m.Version != version.Version {
		return fmt.Errorf("请使用与源电脑相同的平台、架构和 CCBox 版本（%s/%s %s）", m.Platform, m.Arch, m.Version)
	}
	if m.Instance == "mac" {
		if runtime.GOOS != "darwin" || m.System != "macos" {
			return errors.New("macOS 客机平台不匹配")
		}
	} else if !filepath.IsAbs(m.IdentityDir) || strings.ContainsAny(m.IdentityDir, "\x00\r\n") || len(m.Instance) < 10 || len(m.Instance) > 76 ||
		vmname.Limit(len(m.Instance)).Name(paths.Host(filepath.Clean(m.IdentityDir))) != m.Instance {
		return errors.New("原虚拟机目录与身份不匹配")
	}
	slots, seen := m.slots(), map[string]bool{}
	for _, file := range m.Files {
		limit := int64(64 << 20)
		switch file.Slot {
		case coldMemorySettings:
			limit = 128 << 10
		case "state/lima/_config/user", "state/lima/_config/user.pub":
			limit = 64 << 10
		case "vm/disk":
			limit = 16 << 40
		case "vm/kernel", "vm/initrd", "vm/cage-opencore.img", "vm/vz-aux":
			limit = 2 << 30
		}
		if slots[file.Slot] == "" || seen[file.Slot] || file.Size < 0 || file.Size > limit || file.Slot == "vm/disk" && file.Size < 512 {
			return errors.New("迁移文件重复、超限或不受支持")
		}
		seen[file.Slot] = true
	}
	for _, key := range []string{"config.json", "account.json", "guest-profile.json", "vm/lima.yaml", "vm/disk", "state/lima/_config/user", "state/lima/_config/user.pub"} {
		if !seen[key] {
			return fmt.Errorf("环境缺少 %s，不能完整迁移", key)
		}
	}
	if m.Instance != "mac" && !seen[state.BuiltByOf] && !seen[state.SSHFSOf] {
		return errors.New("缺少原虚拟机版本标记")
	}
	if m.Instance == "mac" {
		required := []string{"macos-guest.json", "macos-known-hosts"}
		if runtime.GOARCH == "arm64" {
			required = append(required, "vm/vz-identifier", "vm/vz-hwmodel", "vm/vz-aux")
		} else {
			required = append(required, "vm/cage-macos-identity.json", "vm/qemu-efi-vars.fd", "vm/qemu-efi-code.fd", "vm/cage-opencore.img")
		}
		for _, key := range required {
			if !seen[key] {
				return fmt.Errorf("缺少原 Mac 硬件或固件文件 %s", key)
			}
		}
	}
	return nil
}

// ExportColdVM never stops, starts or repairs a guest. Prevent both a
// controller and detached Lima processes from starting during the snapshot.
func ExportColdVM(ctx context.Context, config, archive string, password []byte) error {
	profile := filepath.Dir(config)
	control, err := openControllerLock(profile, os.O_CREATE|os.O_RDWR)
	if err != nil {
		return err
	}
	defer control.Close()
	if err = lockController(control); err != nil {
		return errors.New("请先停止环境并完全退出 CCBox")
	}
	defer unlockController(control)
	return exportColdVMLocked(ctx, config, archive, password)
}

// The CLI holds the controller lock above. The local desktop controller
// already owns it and serializes this job with VM startup through Server.op.
func exportColdVMLocked(ctx context.Context, config, archive string, password []byte) error {
	profile := filepath.Dir(config)
	var err error
	for _, p := range []string{"container.json", "remote-instance.json", "windows-guest.json", "macos-install-recovery.json"} {
		if _, err = os.Lstat(filepath.Join(profile, p)); !os.IsNotExist(err) {
			return fmt.Errorf("当前环境或未完成安装不支持 Lima 冷迁移（%s）", p)
		}
	}
	if _, e := os.Lstat(filepath.Join(profile, "guest-install.json")); !os.IsNotExist(e) {
		if _, e = os.Lstat(filepath.Join(profile, "macos-guest.json")); e != nil {
			return errors.New("安装尚未完成，无法迁移")
		}
	}
	lease, err := cage.AcquireColdStorage(profile)
	if err != nil {
		return err
	}
	defer lease.Close()
	if err = managedproxy.ConfirmStopped(ctx, profile); err != nil {
		return err
	}
	dest, err := cage.StoragePhysicalPath(archive)
	if err != nil {
		return err
	}
	for _, dir := range []string{profile, filepath.Join(profile, "state")} {
		src, e := filepath.EvalSymlinks(dir)
		if e != nil {
			return e
		}
		if cage.StorageContains(src, dest) {
			return errors.New("请将迁移包保存在配置和虚拟机目录之外")
		}
	}
	if err = mustNotExist(dest); err != nil {
		return err
	}
	m, files, err := coldSource(ctx, config)
	if err != nil {
		return err
	}
	out, err := os.CreateTemp(filepath.Dir(dest), ".ccbox-export-*")
	if err != nil {
		return err
	}
	defer func() { out.Close(); os.Remove(out.Name()) }()
	if err = host.ProtectFile(out.Name()); err != nil {
		return err
	}
	err = coldmove.Seal(ctx, out, password, func(w io.Writer) error {
		data, err := json.Marshal(m)
		if err != nil {
			return err
		}
		if err = binary.Write(w, binary.BigEndian, uint32(len(data))); err != nil {
			return err
		}
		if _, err = w.Write(data); err != nil {
			return err
		}
		buf := make([]byte, 1<<20)
		for _, entry := range m.Files {
			if err = files[entry.Slot].write(w, buf); err != nil {
				return fmt.Errorf("%s: %w", entry.Slot, err)
			}
		}
		for _, source := range files {
			if err = source.unchanged(); err != nil {
				return err
			}
		}
		return ctx.Err()
	})
	if err != nil {
		return err
	}
	if err = out.Sync(); err != nil {
		return err
	}
	if err = out.Close(); err != nil {
		return err
	}
	if err = VerifyColdVM(ctx, out.Name(), password); err != nil {
		return err
	}
	if err = ctx.Err(); err != nil {
		return err
	}
	return coldmove.Publish(out.Name(), dest)
}

func mustNotExist(path string) error {
	if _, err := os.Lstat(path); os.IsNotExist(err) {
		return nil
	} else if err != nil {
		return err
	}
	return errors.New("目标已存在，请指定全新的路径，现有数据不会被覆盖")
}

func VerifyColdVM(ctx context.Context, archive string, password []byte) error {
	return readColdVM(ctx, archive, "", password)
}

// Before reading the manifest, only reject paths that cannot fit even the
// shortest supported identity. Recheck the actual name before staging files.
func checkColdTargetPath(target, instance string) error {
	if !filepath.IsAbs(target) || filepath.Clean(target) != target {
		return errors.New("目标配置目录必须是规范的绝对路径")
	}
	required := len(instance)
	if instance == "" {
		required = 10 // Minimum Lima identity accepted by coldManifest.validate.
		if runtime.GOOS == "darwin" {
			required = len("mac")
		}
	}
	if required > int(vmname.HomeLimit(filepath.Join(target, "state", "lima"), false)) {
		return errors.New("目标路径过长，无法保留原虚拟机名称，请选择更短的路径")
	}
	return nil
}

func ImportColdVM(ctx context.Context, archive, target string, password []byte) error {
	if err := checkColdTargetPath(target, ""); err != nil {
		return err
	}
	if err := checkColdDestination(target); err != nil {
		return err
	}
	return readColdVM(ctx, archive, target, password)
}

func checkColdDestination(target string) error {
	if err := mustNotExist(target); err != nil {
		return err
	}
	// The workbench may mount its downloads directory on first launch.
	// Do not silently grant access to an existing destination or link.
	downloads := cage.DefaultEnvironmentDir(target)
	if err := mustNotExist(downloads); err != nil {
		return fmt.Errorf("目标下载目录不可用：%w", err)
	}
	parent, err := filepath.EvalSymlinks(filepath.Dir(target))
	if err != nil {
		return err
	}
	for dir := parent; dir != filepath.Dir(dir); dir = filepath.Dir(dir) {
		for _, marker := range []string{".cage-storage-id", "environment-storage.json", "environment.json", "guest-profile.json", "windows-guest.json", "lima.yaml"} {
			if _, e := os.Lstat(filepath.Join(dir, marker)); !os.IsNotExist(e) {
				return errors.New("请选择现有环境和存储目录以外的新位置")
			}
		}
	}
	return nil
}

func readColdVM(ctx context.Context, archive, target string, password []byte) error {
	in, err := os.Open(archive)
	if err != nil {
		return err
	}
	defer in.Close()
	var m coldManifest
	var stage string
	defer func() {
		if stage != "" {
			os.RemoveAll(stage)
		}
	}()
	err = coldmove.Open(ctx, in, password, func(r io.Reader) error {
		var n uint32
		if err := binary.Read(r, binary.BigEndian, &n); err != nil || n > 64<<10 {
			return errors.New("无效的环境清单")
		}
		b := make([]byte, n)
		if _, err := io.ReadFull(r, b); err != nil {
			return err
		}
		d := json.NewDecoder(bytes.NewReader(b))
		d.DisallowUnknownFields()
		if d.Decode(&m) != nil || d.Decode(new(any)) != io.EOF {
			return errors.New("无法读取环境清单")
		}
		if err := m.validate(); err != nil {
			return err
		}
		if target != "" {
			if err := checkColdTargetPath(target, m.Instance); err != nil {
				return err
			}
			stage, err = os.MkdirTemp(filepath.Dir(target), ".ccbox-import-*")
			if err != nil {
				return err
			}
			if err = host.EnsurePrivateDir(stage); err != nil {
				return err
			}
		}
		slots := m.slots()
		buf, zero := make([]byte, 1<<20), make([]byte, 1<<20)
		for _, entry := range m.Files {
			h := sha256.New()
			if target == "" {
				if _, err = io.CopyN(h, r, entry.Size); err != nil {
					return err
				}
			} else {
				path := filepath.Join(stage, slots[entry.Slot])
				if err = os.MkdirAll(filepath.Dir(path), 0700); err != nil {
					return err
				}
				if err = cage.RestoreColdFile(ctx, path, entry.Size, io.TeeReader(r, h), buf, zero); err != nil {
					return err
				}
				if err = host.ProtectFile(path); err != nil {
					return err
				}
			}
			var sum [sha256.Size]byte
			if _, err = io.ReadFull(r, sum[:]); err != nil || !bytes.Equal(h.Sum(nil), sum[:]) {
				return fmt.Errorf("%s 校验失败", entry.Slot)
			}
		}
		return nil
	})
	if err != nil || target == "" {
		return err
	}
	if err = m.prepareTarget(ctx, stage, target); err != nil {
		return err
	}
	if err = ctx.Err(); err != nil {
		return err
	}
	if err = checkColdDestination(target); err != nil {
		return err
	}
	if err = coldmove.Publish(stage, target); err != nil {
		return err
	}
	stage = ""
	return nil
}
