package license

import (
	"errors"
	"os"
	"time"

	"golang.org/x/sys/windows"
)

func lockLedger(file *os.File) error {
	return windows.LockFileEx(windows.Handle(file.Fd()), windows.LOCKFILE_EXCLUSIVE_LOCK, 0, 1, 0, &windows.Overlapped{})
}

// Readers that open ledger.json without FILE_SHARE_DELETE can briefly block
// replacement. Keep the ledger lock and retry only the same atomic rename;
// never repeat a redemption or delete the previous ledger.
func replaceLedger(source, path string) error {
	for delay := 10 * time.Millisecond; ; delay *= 2 {
		err := os.Rename(source, path)
		if delay > 320*time.Millisecond || (!errors.Is(err, windows.ERROR_SHARING_VIOLATION) && !errors.Is(err, windows.ERROR_ACCESS_DENIED)) {
			return err
		}
		time.Sleep(delay)
	}
}

func syncLedgerDirectory(string) error { return nil }
