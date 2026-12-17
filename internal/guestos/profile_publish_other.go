//go:build !windows

package guestos

import (
	"os"
	"path/filepath"
)

func publishSyncedProfileFile(source, path string) error {
	if err := os.Rename(source, path); err != nil {
		return err
	}
	dir, err := os.Open(filepath.Dir(path))
	if err != nil {
		return err
	}
	defer dir.Close()
	return dir.Sync()
}
