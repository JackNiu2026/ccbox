package cage

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"

	"github.com/lima-vm/lima/v2/pkg/limatype/filenames"
	"github.com/sylvinus/agent-vm/internal/guestprofile"
	"github.com/sylvinus/agent-vm/internal/hostimage"
	"github.com/sylvinus/agent-vm/internal/litemedia"
	"github.com/sylvinus/agent-vm/internal/vmname"
	"golang.org/x/sys/windows"
)

var ErrRemovalCancelled = errors.New("Debian removal cancelled")
var errUnsafeRemoval = errors.New("could not verify a single stopped CCBox Debian environment")

// ConfirmDebianRemoval is interactive even when the backend is invoked directly.
// There is deliberately no flag to bypass the second confirmation.
func ConfirmDebianRemoval(profile string) error {
	return removeDebian(profile, func(dir string) bool {
		message := fmt.Sprintf("Permanently delete this CCBox Debian environment?\n\nStorage: %s\n\nThis removes the virtual disk, all files and apps inside Debian, its base image and local Debian setup cache. This cannot be undone.\n\nHost projects, shared folders, backups and account settings are kept. Choose No to cancel uninstall.", dir)
		answer, err := windows.MessageBox(0, windows.StringToUTF16Ptr(message), windows.StringToUTF16Ptr("CCBox - Delete Debian environment"), windows.MB_YESNO|windows.MB_ICONWARNING|windows.MB_DEFBUTTON2|windows.MB_SETFOREGROUND|windows.MB_TOPMOST)
		const idYes = 6
		return err == nil && answer == idYes
	})
}

var debianCacheDigest = regexp.MustCompile(`^(sha256:[0-9a-f]{64}|sha512:[0-9a-f]{128})$`)

// Check delete access without marking anything for deletion. A locked base
// disk must stop the operation before the user's working disk is touched.
func checkRemovalAccess(path string) error {
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return err
	}
	h, err := windows.CreateFile(p, windows.DELETE, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE, nil, windows.OPEN_EXISTING, windows.FILE_FLAG_OPEN_REPARSE_POINT|windows.FILE_FLAG_BACKUP_SEMANTICS, 0)
	if err != nil {
		return err
	}
	return windows.CloseHandle(h)
}

type removalTarget struct {
	name string
	info os.FileInfo
}

// Validate the physical storage directory, not the junction in the profile.
// Never remove the storage root, a migration backup or a project directory.
func debianTargets(profile string) (string, []removalTarget, error) {
	for _, file := range []string{pendingFile, "windows-guest.json", "macos-guest.json", "guest-install.json"} {
		if _, err := os.Lstat(filepath.Join(profile, file)); !os.IsNotExist(err) {
			return "", nil, errUnsafeRemoval
		}
	}
	loc, err := getStorageLocation(profile)
	if err != nil {
		return "", nil, err
	}
	state := storageAnchor(profile)
	if loc.Custom {
		state = filepath.Join(loc.Directory, "state")
	}
	real, err := filepath.EvalSymlinks(state)
	if os.IsNotExist(err) && !loc.Custom && !loc.HasEnvironment {
		return "", nil, nil
	}
	if err != nil || !sameStoragePath(real, state) || localStorageVolume(real) != nil {
		return "", nil, errUnsafeRemoval
	}
	if _, err = LoadEnvironmentRecord(profile); err != nil {
		return "", nil, err
	}
	system, err := hostimage.LinuxSystem(real)
	if err != nil || system != "debian-13" {
		return "", nil, errUnsafeRemoval
	}
	name := InstanceName(profile, EnvironmentDir(profile))
	home := filepath.Join(real, "lima")
	entries, err := os.ReadDir(home)
	if err != nil && !os.IsNotExist(err) {
		return "", nil, err
	}
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), "_") {
			continue
		}
		if entry.Type()&os.ModeSymlink != 0 || (entry.IsDir() && entry.Name() != name && entry.Name() != vmname.Template) {
			return "", nil, errUnsafeRemoval
		}
	}
	var targets []removalTarget
	cache := filepath.Join("guest-media", "debian-13")
	paths := []string{filepath.Join("lima", name), filepath.Join("lima", vmname.Template),
		".agent-vm-base-version", ".agent-vm-base-built-by", "guest-media/host-system.yaml", "guest-media/host-system-source.json"}
	// Do not remove the whole media directory. Never use a recorded source
	// path as a deletion target: it may be an external user-supplied image.
	if plan, e := hostimage.Load(filepath.Join(real, cache)); e == nil {
		if plan.Host.System != "debian-13" || !debianCacheDigest.MatchString(plan.Digest) {
			return "", nil, errUnsafeRemoval
		}
		image := filepath.Join(cache, filepath.Base(plan.CachedPath(cache)))
		paths = append(paths, image, image+".lock", filepath.Join(cache, litemedia.Directory), filepath.Join(cache, "host-system-source.json"))
	} else if !os.IsNotExist(e) {
		return "", nil, errUnsafeRemoval
	}
	for _, rel := range paths {
		path := filepath.Join(real, rel)
		info, err := os.Lstat(path)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return "", nil, err
		}
		physical, err := filepath.EvalSymlinks(path)
		if err != nil || !sameStoragePath(path, physical) {
			return "", nil, errUnsafeRemoval
		}
		// Also reject junctions and non-symlink reparse points inside each tree.
		if err = filepath.WalkDir(path, func(candidate string, d fs.DirEntry, e error) error {
			if e != nil {
				return e
			}
			fi, e := d.Info()
			if e != nil {
				return e
			}
			if fi.Sys().(*syscall.Win32FileAttributeData).FileAttributes&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0 || (!fi.IsDir() && !fi.Mode().IsRegular()) {
				return errUnsafeRemoval
			}
			return checkRemovalAccess(candidate)
		}); err != nil {
			return "", nil, err
		}
		switch {
		case rel == filepath.Join(cache, litemedia.Directory):
			if !info.IsDir() {
				return "", nil, errUnsafeRemoval
			}
		case filepath.Dir(rel) == "lima":
			for _, required := range []string{filenames.LimaYAML, filenames.Disk} {
				f, e := os.Lstat(filepath.Join(path, required))
				if e != nil || !f.Mode().IsRegular() {
					return "", nil, errUnsafeRemoval
				}
			}
		default:
			if !info.Mode().IsRegular() {
				return "", nil, errUnsafeRemoval
			}
		}
		targets = append(targets, removalTarget{rel, info})
	}
	if err = stoppedStorage(real); err != nil {
		return "", nil, err
	}
	return real, targets, nil
}

func removeDebian(profile string, confirm func(string) bool) error {
	if _, err := os.Lstat(profile); os.IsNotExist(err) {
		return nil
	}
	if real, err := filepath.EvalSymlinks(profile); err != nil || !sameStoragePath(profile, real) {
		return errUnsafeRemoval
	}
	// Do not run automatic migration recovery as a side effect of uninstall.
	lock, err := os.OpenFile(filepath.Join(profile, "environment-storage.lock"), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return err
	}
	defer lock.Close()
	if ok, err := lockStorageFile(lock, true); err != nil || !ok {
		return errUnsafeRemoval
	}
	state, targets, err := debianTargets(profile)
	if err != nil || len(targets) == 0 {
		return err
	}
	profileRoot, err := os.OpenRoot(profile)
	if err != nil {
		return err
	}
	defer profileRoot.Close()
	var receipts []removalTarget
	for _, name := range []string{"initialization.json", guestprofile.Filename} {
		fi, e := profileRoot.Lstat(name)
		if os.IsNotExist(e) {
			continue
		}
		if e != nil || !fi.Mode().IsRegular() || checkRemovalAccess(filepath.Join(profile, name)) != nil {
			return errUnsafeRemoval
		}
		receipts = append(receipts, removalTarget{name, fi})
	}
	root, err := os.OpenRoot(state)
	if err != nil {
		return err
	}
	defer root.Close()
	if !confirm(state) {
		return ErrRemovalCancelled
	}
	current, check, err := debianTargets(profile)
	if err != nil || current != state || len(targets) != len(check) {
		return errUnsafeRemoval
	}
	for i, t := range targets {
		if t.name != check[i].name || !os.SameFile(t.info, check[i].info) {
			return errUnsafeRemoval
		}
	}
	for _, t := range receipts {
		if fi, e := profileRoot.Lstat(t.name); e != nil || !os.SameFile(fi, t.info) {
			return errUnsafeRemoval
		}
	}
	for _, t := range targets {
		info, e := root.Lstat(t.name)
		if e != nil || !os.SameFile(info, t.info) {
			return errUnsafeRemoval
		}
		if err = root.RemoveAll(t.name); err != nil {
			return err
		}
	}
	// Clear setup and machine identity so the next installation can choose
	// a new guest. Keep license, accounts, workspaces and storage binding.
	for _, t := range receipts {
		if err = profileRoot.Remove(t.name); err != nil {
			return err
		}
	}
	return nil
}
