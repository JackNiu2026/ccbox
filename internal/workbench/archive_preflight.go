package workbench

import (
	"errors"
	"os"
	"path/filepath"
	"strings"

	"github.com/sylvinus/agent-vm/internal/vmname"
)

// Refuse incomplete or inconsistent archives before stopping the live VM.
// This also prevents unlisted disk data being discarded after a restore.
func checkArchiveContents(dir string, a deviceResetArchive) error {
	bad := errors.New("旧环境归档与清单不一致，已停止恢复并保留原有数据")
	if name := a.InstanceName; name != "" && (!filepath.IsLocal(name) || strings.ContainsAny(name, "/\\:") || name == "." || strings.EqualFold(name, vmname.Template) || strings.EqualFold(name, "base-building")) {
		return bad
	}
	if a.RuntimeKind == "container" {
		if a.ContainerArchiveID != a.ID || a.HasInstance || a.HasBaseTemplate || a.HasBaseBuiltBy || a.HasBaseVersion {
			return bad
		}
	} else if !a.HasInstance && !a.HasBaseTemplate && !a.HasGuestProfile {
		return bad
	}
	if a.HasAIIndex {
		if _, err := loadAIIndex(dir); err != nil || a.RuntimeKind != "container" && !a.HasInstance {
			return bad
		}
	}
	files := map[string]bool{aiProfileFile: a.HasAIIndex, "manifest.json": true, "base-version": a.HasBaseVersion, "base-built-by": a.HasBaseBuiltBy, "guest-profile.json": a.HasGuestProfile}
	dirs := map[string]bool{"lima-instance": a.HasInstance, "lima-base": a.HasBaseTemplate}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		info, e := entry.Info()
		if e != nil {
			return e
		}
		name := entry.Name()
		switch {
		case files[name] && info.Mode().IsRegular():
			delete(files, name)
		case dirs[name] && info.IsDir():
			delete(dirs, name)
		default:
			return bad
		}
	}
	for _, set := range []map[string]bool{files, dirs} {
		for _, missing := range set {
			if missing {
				return bad
			}
		}
	}
	return nil
}

// An unexpected file created during the swap must survive it. Never recursively
// remove the old archive on the successful restore path.
func finishRestoredArchive(dir string) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	if len(entries) != 1 || entries[0].Name() != "manifest.json" {
		return errors.New("恢复期间归档内容已变化，已保留归档，请检查")
	}
	if err = os.Remove(filepath.Join(dir, "manifest.json")); err != nil {
		return err
	}
	return os.Remove(dir)
}
