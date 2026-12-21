package license

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestLedgerReplacementWaitsForReader(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "ledger.json")
	if err := os.WriteFile(path, []byte("original"), 0600); err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { time.Sleep(120 * time.Millisecond); done <- f.Close() }()
	err = writeLedger(dir, path, ledger{TrialMinutes: 55})
	if e := <-done; e != nil {
		t.Fatal(e)
	}
	if err != nil {
		t.Fatal(err)
	}
	if data, e := os.ReadFile(path); e != nil || string(data) == "original" {
		t.Fatal("replacement missing", e)
	}
}
