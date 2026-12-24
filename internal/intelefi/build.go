package intelefi

import (
	"bytes"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/diskfs/go-diskfs"
	diskpkg "github.com/diskfs/go-diskfs/disk"
	"github.com/diskfs/go-diskfs/filesystem"
	"github.com/diskfs/go-diskfs/partition/gpt"
)

var required = []string{
	"BOOT/BOOTx64.efi", "OC/OpenCore.efi", config,
	"OC/Drivers/OpenRuntime.efi", "OC/Drivers/OpenHfsPlus.efi",
	"OC/Kexts/Lilu.kext/Contents/Info.plist", "OC/Kexts/Lilu.kext/Contents/MacOS/Lilu",
	"OC/Kexts/VirtualSMC.kext/Contents/Info.plist", "OC/Kexts/VirtualSMC.kext/Contents/MacOS/VirtualSMC",
}

// Build is run by the native packaging job before the host app is sealed.
func Build(source, output string) error {
	for _, name := range required {
		info, err := os.Lstat(filepath.Join(source, name))
		if err != nil || !info.Mode().IsRegular() || info.Size() == 0 {
			return fmt.Errorf("missing Intel EFI resource: %s", name)
		}
	}
	dir, err := os.MkdirTemp("", "ccbox-efi-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	image := filepath.Join(dir, "boot.img")
	if err := format(source, image); err != nil {
		return err
	}
	if err := verify(image, source, nil); err != nil {
		return err
	}
	in, err := os.Open(image)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(output, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0644)
	if err != nil {
		return err
	}
	z := gzip.NewWriter(out)
	_, err = io.Copy(z, in)
	return errors.Join(err, z.Close(), out.Close())
}

func format(source, target string) (err error) {
	disk, err := diskfs.Create(target, size, diskfs.SectorSize512)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, disk.Close()) }()
	table := &gpt.Table{LogicalSectorSize: 512, PhysicalSectorSize: 512, ProtectiveMBR: true, Partitions: []*gpt.Partition{{Index: 1, Start: 2048, End: size/512 - 34, Type: gpt.EFISystemPartition, Name: "Cage EFI"}}}
	if err := disk.Partition(table); err != nil {
		return err
	}
	fat, err := disk.CreateFilesystem(diskpkg.FilesystemSpec{Partition: 1, FSType: filesystem.TypeFat32, VolumeLabel: "CAGEBOOT"})
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, fat.Close()) }()
	var total int64
	return filepath.WalkDir(source, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		rel, err := filepath.Rel(source, path)
		if err != nil {
			return err
		}
		if rel == "." {
			return fat.Mkdir("/EFI")
		}
		name := "/EFI/" + filepath.ToSlash(rel)
		if entry.IsDir() {
			return fat.Mkdir(name)
		}
		info, err := entry.Info()
		if err != nil || !info.Mode().IsRegular() || info.Size() > 32<<20 {
			return errors.New("invalid Intel EFI resource")
		}
		total += info.Size()
		if total > 96<<20 {
			return errors.New("Intel EFI resources exceed the boot disk")
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		file, err := fat.OpenFile(name, os.O_CREATE|os.O_RDWR)
		if err != nil {
			return err
		}
		_, writeErr := file.Write(data)
		return errors.Join(writeErr, file.Close())
	})
}

// Reopen the finished partition and compare every file with the staged tree.
func verify(image, source string, personalized []byte) error {
	disk, err := diskfs.Open(image, diskfs.WithOpenMode(diskfs.ReadOnly), diskfs.WithSectorSize(diskfs.SectorSize512))
	if err != nil {
		return err
	}
	defer disk.Close()
	fat, err := disk.GetFilesystem(1)
	if err != nil {
		return err
	}
	defer fat.Close()
	return filepath.WalkDir(source, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		rel, err := filepath.Rel(source, path)
		if err != nil {
			return err
		}
		want, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if filepath.ToSlash(rel) == config && personalized != nil {
			want = personalized
		}
		got, err := readEFI(fat, "/EFI/"+filepath.ToSlash(rel))
		if err != nil || !bytes.Equal(got, want) {
			return fmt.Errorf("EFI disk verification failed for %s: %v", rel, err)
		}
		return nil
	})
}
