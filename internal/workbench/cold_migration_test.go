package workbench

import (
	"bytes"
	"crypto/ed25519"
	"encoding/binary"
	"encoding/json"
	"encoding/pem"
	"errors"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strconv"
	"strings"
	"testing"

	"github.com/lima-vm/lima/v2/pkg/guestidentity"
	"github.com/sylvinus/agent-vm/internal/cage"
	"github.com/sylvinus/agent-vm/internal/guestprofile"
	"github.com/sylvinus/agent-vm/internal/host"
	"github.com/sylvinus/agent-vm/internal/limaembed"
	"github.com/sylvinus/agent-vm/internal/state"
	"github.com/sylvinus/agent-vm/internal/vm"
	"golang.org/x/crypto/ssh"
)

var migrationPass = []byte("migration archive test")

func TestColdMigrationMemoryPreferences(t *testing.T) {
	for _, location := range []string{"guest", "host", "legacy"} {
		t.Run(location, func(t *testing.T) {
			root, src, _ := makeColdProfile(t)
			open := func(path string) *Server {
				t.Helper()
				account, err := loadLocalAccount(path)
				if err != nil {
					t.Fatal(err)
				}
				if err := account.unlock("test-password"); err != nil {
					t.Fatal(err)
				}
				t.Cleanup(account.lock)
				return &Server{account: account, profile: path}
			}
			base, p, err := open(src).memorySettings(t.Context())
			if err != nil {
				t.Fatal(err)
			}
			p.Enabled = location != "guest"
			p.OnPause = false
			p.Minutes = 45
			p.Location = location
			if location == "host" {
				p.Directory = t.TempDir()
			}
			p.LastRun = 123
			p.LastFailure = true
			if err = base.saveSettings(p); err != nil {
				t.Fatal(err)
			}
			archive, target := filepath.Join(root, "memory.ccbox"), filepath.Join(root, "B")
			if err = ExportColdVM(t.Context(), filepath.Join(src, "config.json"), archive, migrationPass); err != nil {
				t.Fatal(err)
			}
			if err = ImportColdVM(t.Context(), archive, target, migrationPass); err != nil {
				t.Fatal(err)
			}
			b := open(target)
			base, got, err := b.memorySettings(t.Context())
			if err != nil {
				t.Fatal(err)
			}
			if got.Minutes != 45 || got.OnPause || got.Enabled != p.Enabled || got.Directory != "" || got.LastFailure || got.LastRun != 0 {
				t.Fatalf("unexpected settings: %+v", got)
			}
			if location == "guest" {
				if got.Location != "guest" {
					t.Fatal("guest archive not retained")
				}
			} else if _, err := base.destination(got.memoryOptions, nil); !errors.Is(err, errMemoryDirectory) {
				t.Fatal("expected explicit folder reauthorization")
			}
			opt := got.memoryOptions
			opt.Location = "guest"
			opt.Minutes = 60
			if err = b.configureMemory(base, got, opt); err != nil {
				t.Fatal(err)
			}
			if _, again, err := b.memorySettings(t.Context()); err != nil || again.memoryOptions != opt {
				t.Fatal("new target preferences did not take precedence", err)
			}
		})
	}
}

func TestColdMigrationDestinationIsolation(t *testing.T) {
	root, src, _ := makeColdProfile(t)
	archive := filepath.Join(root, "external.ccbox")
	if err := ExportColdVM(t.Context(), filepath.Join(src, "config.json"), archive, migrationPass); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(root, "B")
	if err := os.Mkdir(target+"-downloads", 0700); err != nil {
		t.Fatal(err)
	}
	if err := ImportColdVM(t.Context(), archive, target, migrationPass); err == nil {
		t.Error("would share pre-existing files on B")
	}
	if err := ImportColdVM(t.Context(), archive, filepath.Join(src, "state", "other"), migrationPass); err == nil {
		t.Error("would nest a profile in an existing VM")
	}
	tooDeep := filepath.Join(root, strings.Repeat("d", 110))
	// An impossible destination must be rejected before opening the archive.
	if err := ImportColdVM(t.Context(), filepath.Join(root, "missing.ccbox"), tooDeep, migrationPass); err == nil || !strings.Contains(err.Error(), "目标路径过长") {
		t.Errorf("missing path preflight: %v", err)
	}
	if err := ImportColdVM(t.Context(), archive, tooDeep, migrationPass); err == nil || !strings.Contains(err.Error(), "目标路径过长") {
		t.Errorf("socket limit ignored: %v", err)
	}
	if _, err := os.Lstat(tooDeep); !os.IsNotExist(err) {
		t.Fatal("rejected target was created")
	}
}

func TestColdMigrationDoesNotAcceptUnknownSlots(t *testing.T) {
	_, src, _ := makeColdProfile(t)
	m, _, err := coldSource(t.Context(), filepath.Join(src, "config.json"))
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range []coldFile{{"../outside", 1}, {"/other", 4}, {"config.json", 2}, {"vm/disk", -1}, {"vm/disk", 17 << 40}, {"online-account.json", 512}} {
		bad := m
		bad.Files = append(bad.Files, f)
		if bad.validate() == nil {
			t.Fatal(f)
		}
	}
	bad := m
	bad.Arch = "other"
	if bad.validate() == nil {
		t.Fatal("incompatible host")
	}
	bad = m
	bad.Instance = "../other"
	if bad.validate() == nil {
		t.Fatal("invalid instance accepted")
	}
}

func TestColdMigrationPreservesCredentialBoundary(t *testing.T) {
	root, src, instance := makeColdProfile(t)
	path := filepath.Join(instance, "lima.yaml")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(path, append(data, []byte("portForwards:\n  - guestPort: 2222\n    hostPort: 2222\n")...), 0600); err != nil {
		t.Fatal(err)
	}
	if err = ExportColdVM(t.Context(), filepath.Join(src, "config.json"), filepath.Join(root, "a"), migrationPass); err == nil {
		t.Fatal("unmanaged forwarded port")
	}
}

func TestColdMigrationLimaIdentityAndCustomStorage(t *testing.T) {
	root, source, instance := makeColdProfile(t)
	config := filepath.Join(source, "config.json")
	t.Setenv(cage.ConfigEnv, config)
	t.Setenv("LIMA_HOME", "")
	t.Setenv("CAGE_LOGICAL_LIMA_HOME", "")
	t.Setenv("LIMA_TEMPLATES_PATH", "")
	open := func(profile string) *vm.Lima {
		s := filepath.Join(profile, "state")
		l, err := vm.NewLima(filepath.Join(s, "lima"), s)
		if err != nil {
			t.Fatal(err)
		}
		return l
	}
	l := open(source)
	name := filepath.Base(instance)
	// Replace just the synthetic config with one created by the shipped Lima.
	if err := os.Rename(instance, filepath.Join(root, "fixture")); err != nil {
		t.Fatal(err)
	}
	mounts := []vm.Mount{}
	err := l.Create(t.Context(), name, "template:debian-13", vm.Settings{Mounts: &mounts}, io.Discard)
	if errors.Is(err, limaembed.ErrNoAssets) {
		t.Skip("requires bundled Lima guest assets")
	}
	if err != nil {
		t.Fatal(err)
	}
	if err = os.Rename(filepath.Join(root, "fixture", "disk"), filepath.Join(instance, "disk")); err != nil {
		t.Fatal(err)
	}
	oldID, err := l.CurrentIdentity(t.Context(), name)
	if err != nil {
		t.Fatal(err)
	}
	location, err := cage.GetStorageLocation(source)
	if err != nil {
		t.Fatal(err)
	}
	custom := filepath.Join(root, "BoxData")
	if _, err = cage.MoveStorage(t.Context(), source, custom, location, nil); err != nil {
		t.Fatal(err)
	}
	file, target := filepath.Join(root, "copy.ccbox"), filepath.Join(root, "B")
	if err = ExportColdVM(t.Context(), config, file, migrationPass); err != nil {
		t.Fatal(err)
	}
	if err = os.Rename(custom, filepath.Join(root, "removed-volume")); err != nil {
		t.Fatal(err)
	}
	if err = ImportColdVM(t.Context(), file, target, migrationPass); err != nil {
		t.Fatal(err)
	}
	t.Setenv(cage.ConfigEnv, filepath.Join(target, "config.json"))
	newID, err := open(target).CurrentIdentity(t.Context(), cage.InstanceName(target, cage.EnvironmentDir(target)))
	if err != nil || oldID.Identity == nil || !reflect.DeepEqual(oldID, newID) {
		t.Fatalf("identity changed: %v", err)
	}
}

func TestColdMigrationUnsupportedSources(t *testing.T) {
	root, src, instance := makeColdProfile(t)
	cfg := filepath.Join(src, "config.json")
	proxyBlocker := "proxy/managed-process.json"
	if runtime.GOOS == "darwin" {
		// launchd does not use a process record, and a stopped service may
		// retain its plist. A non-directory parent makes that lookup fail
		// with ENOTDIR without interacting with a real launchd service.
		proxyBlocker = "proxy"
	}
	for _, p := range []string{"container.json", "remote-instance.json", "windows-guest.json", "environment-storage-pending.json", "guest-install.json", proxyBlocker, "state/lima/_config/override.yaml", "state/lima/_config/default.yaml"} {
		path := filepath.Join(src, p)
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("{}"), 0600); err != nil {
			t.Fatal(err)
		}
		if err := ExportColdVM(t.Context(), cfg, filepath.Join(root, "bad"), migrationPass); err == nil {
			t.Fatal("accepted", p)
		}
		if err := os.Remove(path); err != nil {
			t.Fatal(err)
		}
	}
	for _, config := range []string{"mounts: []", "networks: [{lima: shared}]", "additionalDisks: [extra]", "arch: armv7l", "copyToHost: [{guest: /tmp/test, host: /tmp/old}]"} {
		path := filepath.Join(instance, "lima.yaml")
		old, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		data := append(old, []byte(config+"\n")...)
		if config == "mounts: []" {
			data = []byte(config)
		}
		if err = os.WriteFile(path, data, 0600); err != nil {
			t.Fatal(err)
		}
		if _, _, err = coldSource(t.Context(), cfg); err == nil {
			t.Errorf("accepted %s", config)
		}
		if err = os.WriteFile(path, old, 0600); err != nil {
			t.Fatal(err)
		}
	}
	disk := filepath.Join(instance, "disk")
	f, err := os.OpenFile(disk, os.O_RDWR, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = f.WriteAt([]byte("QFI\xfb\x00\x00\x00\x03\x00\x00\x00\x00\x00\x00\x00\x01"), 0); err != nil {
		t.Fatal(err)
	}
	f.Close()
	if _, _, err = coldSource(t.Context(), cfg); err == nil {
		t.Fatal("accepted backing disk")
	}
}

func TestColdMigrationRejectsMalformedDisks(t *testing.T) {
	path := filepath.Join(t.TempDir(), "disk")
	for _, magic := range []string{"QFI\xfb\x00\x00\x00\x03", "vhdxfile", "KDMV", "# Disk DescriptorFile", "conectix"} {
		data := make([]byte, 4096)
		copy(data, magic)
		if err := os.WriteFile(path, data, 0600); err != nil {
			t.Fatal(err)
		}
		if checkColdDisk(path) == nil {
			t.Errorf("accepted unsupported or incomplete disk %q", magic)
		}
	}
	// A plausible header with tables outside the actual image.
	data := make([]byte, 65536)
	copy(data, "QFI\xfb\x00\x00\x00\x03")
	binary.BigEndian.PutUint32(data[20:], 16)
	binary.BigEndian.PutUint64(data[24:], 1<<30)
	binary.BigEndian.PutUint32(data[36:], 2)
	binary.BigEndian.PutUint64(data[40:], 2<<16)
	binary.BigEndian.PutUint64(data[48:], 1<<16)
	binary.BigEndian.PutUint32(data[56:], 1)
	binary.BigEndian.PutUint32(data[100:], 104)
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	if checkColdDisk(path) == nil {
		t.Fatal("accepted truncated QCOW2 tables")
	}
}

func TestColdMigrationPasswordlessAccount(t *testing.T) {
	root, src, _ := makeColdProfile(t)
	config := filepath.Join(src, "config.json")
	devices := t.TempDir()
	if err := os.Rename(filepath.Join(src, "account.json"), filepath.Join(root, "fixture-account")); err != nil {
		t.Fatal(err)
	}
	a, err := loadLocalAccount(src)
	if err != nil {
		t.Fatal(err)
	}
	if err = a.trustedLogin("create", "", devices); err != nil {
		t.Fatal(err)
	}
	if _, _, err = coldSource(t.Context(), config); err == nil || !strings.Contains(err.Error(), "密码") {
		t.Fatal("device-only account would be locked out", err)
	}
	if err = a.trustedLogin("protect", "first-password", devices); err != nil {
		t.Fatal(err)
	}
	if err = a.trustedLogin("enable", "first-password", devices); err != nil {
		t.Fatal(err)
	}
	file, target := filepath.Join(root, "archive.ccbox"), filepath.Join(root, "B")
	if err = ExportColdVM(t.Context(), config, file, migrationPass); err != nil {
		t.Fatal(err)
	}
	if err = ImportColdVM(t.Context(), file, target, migrationPass); err != nil {
		t.Fatal(err)
	}
	b, err := loadLocalAccount(target)
	if err != nil {
		t.Fatal(err)
	}
	if b.trustedLogin("resume", "", devices) == nil || b.unlock("first-password") != nil || !bytes.Equal(a.key, b.key) {
		t.Fatal("invalid local unlock behavior on destination")
	}
}

func TestColdMigrationChecksIdentityAndKeys(t *testing.T) {
	_, src, instance := makeColdProfile(t)
	_, other, _ := makeColdProfile(t)
	cfg := filepath.Join(src, "config.json")
	m, files, err := coldSource(t.Context(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	yaml := filepath.Join(instance, "lima.yaml")
	if err = os.WriteFile(yaml, files["vm/lima.yaml"].replacement, 0600); err != nil {
		t.Fatal(err)
	}
	if err = m.checkProfile(src, cfg, true); err != nil {
		t.Fatal(err)
	}
	for _, file := range []string{"guest-profile.json", "state/lima/_config/user.pub"} {
		path := filepath.Join(src, file)
		original, e := os.ReadFile(path)
		if e != nil {
			t.Fatal(e)
		}
		replacement, e := os.ReadFile(filepath.Join(other, file))
		if e != nil {
			t.Fatal(e)
		}
		if err = os.WriteFile(path, replacement, 0600); err != nil {
			t.Fatal(err)
		}
		if m.checkProfile(src, cfg, true) == nil {
			t.Errorf("restored mismatched %s", file)
		}
		if file != "guest-profile.json" {
			if _, _, err = coldSource(t.Context(), cfg); err == nil {
				t.Error("exported mismatched keypair")
			}
		}
		if err = os.WriteFile(path, original, 0600); err != nil {
			t.Fatal(err)
		}
	}
}

func makeColdProfile(t *testing.T) (root, profile, instance string) {
	t.Helper()
	// Lima includes the complete instance path in its socket limit.
	base := ""
	if runtime.GOOS == "darwin" {
		// macOS user temp paths under /var/folders can consume the socket budget.
		base = "/tmp"
	}
	root, err := os.MkdirTemp(base, "cm-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(root) })
	if err = host.EnsurePrivateDir(root); err != nil {
		t.Fatal(err)
	}
	profile = filepath.Join(root, "old")
	if err := host.EnsurePrivateDir(profile); err != nil {
		t.Fatal(err)
	}
	if err := writePrivate(filepath.Join(profile, "config.json"), cage.DefaultConfig()); err != nil {
		t.Fatal(err)
	}
	account, err := loadLocalAccount(profile)
	if err != nil {
		t.Fatal(err)
	}
	if err = account.create("alice", "test-password", ""); err != nil {
		t.Fatal(err)
	}
	id, err := guestidentity.New()
	if err != nil {
		t.Fatal(err)
	}
	if _, err = guestprofile.Create(profile, guestprofile.Options{Hostname: id.Hostname}); err != nil {
		t.Fatal(err)
	}
	name := cage.InstanceName(profile, cage.EnvironmentDir(profile))
	instance = filepath.Join(profile, "state", "lima", name)
	raw, _ := json.Marshal(id)
	arch := map[string]string{"amd64": "x86_64", "arm64": "aarch64"}[runtime.GOARCH]
	pub, key, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	private, err := ssh.MarshalPrivateKey(key, "lima")
	if err != nil {
		t.Fatal(err)
	}
	public, err := ssh.NewPublicKey(pub)
	if err != nil {
		t.Fatal(err)
	}
	data := make([]byte, 3<<20)
	data = append(data, "private guest disk"...)
	for rel, b := range map[string][]byte{
		"state/lima/" + name + "/lima.yaml":  []byte("arch: " + arch + "\nvmType: qemu\nmounts:\n  - location: /old/share\nguestIdentity: " + string(raw) + "\n"),
		"state/lima/" + name + "/disk":       data,
		"state/lima/" + name + "/ssh.config": []byte("host-specific"),
		"state/lima/_config/user":            pem.EncodeToMemory(private),
		"state/lima/_config/user.pub":        ssh.MarshalAuthorizedKey(public),
		"state/" + state.BuiltByOf + name:    []byte("1.2.8"),
		"online-account.json":                []byte("host-only"),
		"control.json":                       []byte("expired"),
		"network-intent.json":                []byte(`{"version":1,"paused":false,"pause_version":5}`),
		"workbench.json":                     []byte(`{"workspace":"host-only","balanced_display":true}`),
		"password-vault.json":                []byte("sealed vault"),
	} {
		path := filepath.Join(profile, rel)
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, b, 0600); err != nil {
			t.Fatal(err)
		}
	}
	return
}

func TestColdMigrationRoundTrip(t *testing.T) {
	root, src, vm := makeColdProfile(t)
	index := aiIndex{Version: 1, Revision: 5, Profiles: []aiProfile{{ID: "0123456789abcdef01234567", Provider: "codex", Label: "test"}}, Defaults: map[string]string{}}
	if err := writePrivate(filepath.Join(src, aiProfileFile), index); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(root, "new")
	file := filepath.Join(root, "archive.ccbox")
	cfg := filepath.Join(src, "config.json")
	source := func(path string) []byte {
		b, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	disk := source(filepath.Join(vm, "disk"))
	yaml := source(filepath.Join(vm, "lima.yaml"))
	original, err := loadLocalAccount(src)
	if err != nil {
		t.Fatal(err)
	}
	if err = original.unlock("test-password"); err != nil {
		t.Fatal(err)
	}
	oldKey, _ := original.desktopKey()
	if err = ExportColdVM(t.Context(), cfg, file, migrationPass); err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(source(file), []byte("private guest disk")) {
		t.Fatal("disk leaked")
	}
	if err = ExportColdVM(t.Context(), cfg, file, migrationPass); err == nil {
		t.Fatal("archive overwritten")
	}
	if err = VerifyColdVM(t.Context(), file, migrationPass); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(yaml, source(filepath.Join(vm, "lima.yaml"))) {
		t.Fatal("changed source")
	}
	if err = os.Rename(src, filepath.Join(root, "offline")); err != nil {
		t.Fatal(err)
	}
	if err = ImportColdVM(t.Context(), file, target, migrationPass); err != nil {
		t.Fatal(err)
	}
	if err = ImportColdVM(t.Context(), file, target, migrationPass); err == nil {
		t.Fatal("overwrote existing target")
	}
	if restored, e := loadAIIndex(target); e != nil || restored.Revision != index.Revision || restored.find(index.Profiles[0].ID) == nil {
		t.Fatal("client profiles lost during migration", e)
	}
	name := cage.InstanceName(target, cage.EnvironmentDir(target))
	moved := filepath.Join(target, "state", "lima", name)
	if name != filepath.Base(vm) || !bytes.Equal(disk, source(filepath.Join(moved, "disk"))) {
		t.Fatal("original disk not selected")
	}
	if !bytes.Equal(source(filepath.Join(target, "state", state.BuiltByOf+name)), []byte("1.2.8")) {
		t.Fatal("missing marker")
	}
	if bytes.Contains(source(filepath.Join(moved, "lima.yaml")), []byte("/old/share")) {
		t.Fatal("old mount restored")
	}
	for _, path := range []string{"control.json", "online-account.json", "state/lima/" + name + "/ssh.config"} {
		if _, err = os.Lstat(filepath.Join(target, path)); !os.IsNotExist(err) {
			t.Fatal(path, err)
		}
	}
	if readPreferences(target).Workspace != "" || !readPreferences(target).BalancedDisplay {
		t.Fatal("preferences")
	}
	s := &Server{profile: target}
	if !s.environmentPrepared() || s.restoreNetworkIntent() != nil || !s.networkPaused {
		t.Fatal("not ready or not paused")
	}
	account, err := loadLocalAccount(target)
	if err != nil {
		t.Fatal(err)
	}
	if err = account.unlock("test-password"); err != nil {
		t.Fatal(err)
	}
	key, err := account.desktopKey()
	if err != nil || !bytes.Equal(key, oldKey) {
		t.Fatal("guest keyring binding changed", err)
	}
}

func TestColdMigrationRejectsLiveVMAndBusyProfile(t *testing.T) {
	root, src, vm := makeColdProfile(t)
	archive := filepath.Join(root, "a")
	refuse := func() {
		t.Helper()
		if err := ExportColdVM(t.Context(), filepath.Join(src, "config.json"), archive, migrationPass); err == nil {
			t.Fatal("exported")
		}
		if _, err := os.Stat(archive); !os.IsNotExist(err) {
			t.Fatal(err)
		}
	}
	lease, _, err := cage.AcquireStorageUse(src)
	if err != nil {
		t.Fatal(err)
	}
	refuse()
	lease.Close()
	lock, err := openControllerLock(src, os.O_CREATE|os.O_RDWR)
	if err != nil {
		t.Fatal(err)
	}
	if err = lockController(lock); err != nil {
		t.Fatal(err)
	}
	refuse()
	unlockController(lock)
	lock.Close()
	if err = os.WriteFile(filepath.Join(vm, "ha.pid"), []byte(strconv.Itoa(os.Getpid())), 0600); err != nil {
		t.Fatal(err)
	}
	refuse()
}

func TestColdMigrationCorruptionDoesNotPublish(t *testing.T) {
	root, src, _ := makeColdProfile(t)
	file, target := filepath.Join(root, "a"), filepath.Join(root, "b")
	if err := ExportColdVM(t.Context(), filepath.Join(src, "config.json"), file, migrationPass); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	b[len(b)-1] ^= 1
	if err = os.WriteFile(file, b, 0600); err != nil {
		t.Fatal(err)
	}
	if err = ImportColdVM(t.Context(), file, target, migrationPass); err == nil {
		t.Fatal("bad tag accepted")
	}
	entries, err := os.ReadDir(root)
	if err != nil || len(entries) != 2 {
		t.Fatalf("residue %v %v", entries, err)
	}
}
