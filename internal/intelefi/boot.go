// Package intelefi prepares the OpenCore disk used only by Intel macOS guests.
package intelefi

import (
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"

	"github.com/diskfs/go-diskfs"
)

const (
	size       = 128 << 20
	config     = "OC/config.plist"
	configPath = "/EFI/" + config
)

// Create writes only a new guest disk. The host never installs or loads guest
// kernel extensions. Existing machines keep their original bound boot disks.
func Create(ctx context.Context, image, target string, edit func([]byte) ([]byte, error)) (err error) {
	if err := ctx.Err(); err != nil {
		return err
	}
	src, err := os.Open(image)
	if err != nil {
		return err
	}
	defer src.Close()
	z, err := gzip.NewReader(src)
	if err != nil {
		return err
	}
	defer z.Close()
	out, err := os.OpenFile(target, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			os.Remove(target)
		}
	}()
	// Read through the gzip trailer to verify its checksum, bounded to one disk.
	n, err := io.Copy(out, io.LimitReader(z, size+1))
	if err := errors.Join(err, out.Close()); err != nil {
		return err
	}
	if n != size {
		return fmt.Errorf("invalid EFI disk size: %d", n)
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	disk, err := diskfs.Open(target, diskfs.WithSectorSize(diskfs.SectorSize512))
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, disk.Close()) }()
	fat, err := disk.GetFilesystem(1)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, fat.Close()) }()
	raw, err := readEFI(fat, configPath)
	if err != nil {
		return err
	}
	data, err := edit(raw)
	if err != nil {
		return err
	}
	file, err := fat.OpenFile(configPath, os.O_TRUNC|os.O_RDWR)
	if err != nil {
		return err
	}
	_, err = file.Write(data)
	if err := errors.Join(err, file.Close()); err != nil {
		return err
	}
	got, err := readEFI(fat, configPath)
	if err != nil {
		return err
	}
	if !bytes.Equal(got, data) {
		return errors.New("failed to persist Intel guest EFI configuration")
	}
	return nil
}

// Read the exact directory entry size in one buffer. Incremental reads in
// go-diskfs v1.9.4 can include padding at the end of the final FAT cluster.
func readEFI(fat fs.FS, name string) ([]byte, error) {
	f, err := fat.Open(name)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() < 0 || info.Size() > 32<<20 {
		return nil, fmt.Errorf("invalid EFI file: %s", name)
	}
	data := make([]byte, info.Size())
	_, err = io.ReadFull(f, data)
	return data, err
}
