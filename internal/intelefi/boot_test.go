package intelefi

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestGuestDisk(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "EFI")
	for _, name := range required {
		path := filepath.Join(src, name)
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, bytes.Repeat([]byte(name), 64), 0600); err != nil {
			t.Fatal(err)
		}
	}
	image := filepath.Join(dir, "boot.img.gz")
	if err := Build(src, image); err != nil {
		t.Fatal(err)
	}
	disk := filepath.Join(dir, "guest.img")
	edit := func(b []byte) ([]byte, error) {
		if !bytes.HasPrefix(b, []byte(config)) {
			t.Fatal("wrong input configuration")
		}
		return []byte("personalized"), nil
	}
	if err := Create(context.Background(), image, disk, edit); err != nil {
		t.Fatal(err)
	}
	if err := Create(context.Background(), image, disk, edit); err == nil {
		t.Fatal("overwrote existing guest disk")
	}
	if err := verify(disk, src, []byte("personalized")); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(src, required[0])); err != nil {
		t.Fatal(err)
	}
	if err := Build(src, filepath.Join(dir, "broken.gz")); err == nil {
		t.Fatal("accepted incomplete boot resources")
	}
	if err := os.WriteFile(image, []byte("bad gzip"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := Create(context.Background(), image, filepath.Join(dir, "bad.img"), edit); err == nil {
		t.Fatal("accepted corrupt boot template")
	}
}
