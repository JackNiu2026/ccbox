package linuxsignature

import (
	"crypto/ed25519"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func TestLinuxPackage(t *testing.T) {
	pub, secret, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	name := "CCBox-1.2.7-linux-amd64.deb"
	path := filepath.Join(t.TempDir(), name)
	write := func(path string, data []byte) {
		t.Helper()
		if err := os.WriteFile(path, data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	body := []byte("fixture")
	sig := ed25519.Sign(secret, fmt.Appendf(nil, "%x  %s\n", sha256.Sum256(body), name))
	write(path, body)
	if verify(path, "1.2.6", pub) == nil {
		t.Fatal("missing signature accepted")
	}
	write(path+".sig", sig)
	if err := verify(path, "1.2.6", pub); err != nil {
		t.Fatal(err)
	}
	if Verify(path, "1.2.7") == nil || verify(path, "1.2.8", pub) == nil {
		t.Fatal("untrusted key or downgrade accepted")
	}
	other := filepath.Join(filepath.Dir(path), "CCBox-1.2.8-linux-amd64.deb")
	write(other, body)
	write(other+".sig", sig)
	if verify(other, "1.2.6", pub) == nil {
		t.Fatal("renamed package accepted")
	}
	write(path, []byte("modified"))
	if verify(path, "1.2.6", pub) == nil {
		t.Fatal("modified package accepted")
	}
	write(path, body)
	for _, bad := range [][]byte{sig[:63], append(sig, 0), make([]byte, 64)} {
		write(path+".sig", bad)
		if verify(path, "1.2.6", pub) == nil {
			t.Fatal("modified signature accepted")
		}
	}
}
