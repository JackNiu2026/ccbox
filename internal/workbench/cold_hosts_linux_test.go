//go:build ccbox_cold_smoke

package workbench

import (
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

// Only built by scripts/cold-migration-smoke.py for its disposable initramfs.
// The serial port transports the encrypted synthetic archive after A exits.
func TestColdMigrationExternalHost(t *testing.T) {
	if os.Getppid() != 1 || os.Getenv("CCBOX_TEST_INITRAMFS") != "1" {
		t.Skip("requires disposable test host")
	}
	ctx := t.Context()
	const incoming = "/from-a.ccbox"
	const target = "/restored"
	digest := func(profile string) {
		t.Helper()
		m, files, err := coldSource(ctx, filepath.Join(profile, "config.json"))
		if err != nil {
			t.Fatal(err)
		}
		h := sha256.New()
		h.Write(m.IdentitySHA256[:])
		for _, slot := range []string{"vm/disk", "guest-profile.json", "state/lima/_config/user"} {
			data, err := os.ReadFile(files[slot].path)
			if err != nil {
				t.Fatal(err)
			}
			h.Write(data)
		}
		account, err := loadLocalAccount(profile)
		if err != nil {
			t.Fatal(err)
		}
		if err = account.unlock("test-password"); err != nil {
			t.Fatal(err)
		}
		key, err := account.desktopKey()
		if err != nil {
			t.Fatal(err)
		}
		h.Write(key)
		fmt.Printf("VMRESULT %s %x\n", m.Instance, h.Sum(nil))
	}
	if _, err := os.Stat(incoming); os.IsNotExist(err) {
		root, src, _ := makeColdProfile(t)
		digest(src)
		out := filepath.Join(root, "export.ccbox")
		if err = ExportColdVM(ctx, filepath.Join(src, "config.json"), out, migrationPass); err != nil {
			t.Fatal(err)
		}
		data, err := os.ReadFile(out)
		if err != nil {
			t.Fatal(err)
		}
		fmt.Printf("ARCHIVE %s\n", base64.StdEncoding.EncodeToString(data))
		return
	}
	if err := VerifyColdVM(ctx, incoming, migrationPass); err != nil {
		t.Fatal(err)
	}
	if err := ImportColdVM(ctx, incoming, target, migrationPass); err != nil {
		t.Fatal(err)
	}
	digest(target)
}
