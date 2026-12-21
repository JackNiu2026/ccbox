//go:build !windows

package license

import (
	"errors"
	"os"

	"golang.org/x/sys/unix"
)

func lockLedger(file *os.File) error {
	for {
		err := unix.Flock(int(file.Fd()), unix.LOCK_EX)
		if !errors.Is(err, unix.EINTR) {
			return err
		}
	}
}

func replaceLedger(source, path string) error { return os.Rename(source, path) }

func syncLedgerDirectory(dir string) error {
	file, err := os.Open(dir)
	if err != nil {
		return err
	}
	defer file.Close()
	return file.Sync()
}
