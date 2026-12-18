package main

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"
)

func TestMigrationCLI(t *testing.T) {
	if !strings.Contains(help, "cage migrate") {
		t.Fatal("missing cold migration entry")
	}
	cfg := filepath.Join(t.TempDir(), "config.json")
	for _, args := range [][]string{{}, {"import", "a"}, {"verify", "a", "--password", "secret"}, {"export", "a", "--password-stdin"}, {"import", "a", "b", "--password-stdin"}} {
		var out bytes.Buffer
		err := runMigration(t.Context(), cfg, args, strings.NewReader("short\n"), &out)
		if err == nil || strings.Contains(err.Error(), "secret") || strings.Contains(out.String(), "short") {
			t.Fatal("unsafe or invalid migration", err, out.String())
		}
	}
	var out bytes.Buffer
	if err := runMigration(t.Context(), cfg, []string{"--help"}, nil, &out); err != nil || !strings.Contains(out.String(), "--password-stdin") {
		t.Fatal(err, out.String())
	}
}
