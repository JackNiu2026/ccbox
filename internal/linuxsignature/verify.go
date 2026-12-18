// Package linuxsignature checks detached CCBox signatures before manual installation.
package linuxsignature

import (
	"crypto/ed25519"
	"crypto/sha256"
	"crypto/x509"
	_ "embed"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"

	"golang.org/x/mod/semver"
)

//go:embed ccbox-linux.pem
var pinned []byte

var packageName = regexp.MustCompile(`^CCBox-([0-9]+\.[0-9]+\.[0-9]+)-linux-amd64\.deb$`)

// Verify never invokes the package manager or reads a key from the download directory.
func Verify(path, current string) error {
	block, _ := pem.Decode(pinned)
	if block == nil {
		return errors.New("missing Linux signing key")
	}
	key, err := x509.ParsePKIXPublicKey(block.Bytes)
	pub, ok := key.(ed25519.PublicKey)
	if err != nil || !ok {
		return errors.New("invalid Linux signing key")
	}
	return verify(path, current, pub)
}

func verify(path, current string, pub ed25519.PublicKey) error {
	name := filepath.Base(path)
	m := packageName.FindStringSubmatch(name)
	if m == nil || !semver.IsValid("v"+m[1]) || !semver.IsValid("v"+current) || semver.Compare("v"+m[1], "v"+current) < 0 {
		return errors.New("invalid or older CCBox Linux package")
	}
	sidecar, err := os.Open(path + ".sig")
	if err != nil {
		return err
	}
	defer sidecar.Close()
	sig, err := io.ReadAll(io.LimitReader(sidecar, ed25519.SignatureSize+1))
	if err != nil || len(sig) != ed25519.SignatureSize {
		return errors.New("invalid Linux signature length")
	}
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer file.Close()
	hash := sha256.New()
	if _, err := io.Copy(hash, file); err != nil {
		return err
	}
	if !ed25519.Verify(pub, fmt.Appendf(nil, "%x  %s\n", hash.Sum(nil), name), sig) {
		return errors.New("CCBox Linux signature verification failed")
	}
	return nil
}
