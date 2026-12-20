package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLiteralGatePaths(t *testing.T) {
	for _, p := range []string{"normal", "VM[1]", "VM["} {
		root := filepath.Join(t.TempDir(), p)
		for _, driver := range []string{"container", "lima"} {
			dir := filepath.Join(root, "state", driver, "probe")
			if err := os.MkdirAll(dir, 0700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(dir, "cage-gate.json"), []byte("{}"), 0600); err != nil {
				t.Fatal(err)
			}
		}
		paths, err := managedGateFiles(root)
		if err != nil || len(paths) != 2 {
			t.Errorf("root=%q expected=2 found=%d err=%v", p, len(paths), err)
		}
	}
}
