package litemedia

import (
	"archive/tar"
	"io"
	"os"
)

const Directory = "lite-packages-v1"

// Stream only fixed regular-file entries, never a host-supplied tar, path,
// command or symlink. No user volume is mounted in the building VM.
func Stream(dir string) *io.PipeReader {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil
	}
	names := []string{"mise.tgz"}
	for _, group := range groups {
		for _, p := range group {
			names = append(names, p+".deb")
		}
	}
	var files []string
	var total int64
	for _, name := range names {
		info, err := root.Lstat(name)
		if err == nil && info.Mode().IsRegular() && info.Size() > 0 && info.Size() <= maxFile && total+info.Size() <= maxBatch {
			files = append(files, name)
			total += info.Size()
		}
	}
	if len(files) == 0 {
		root.Close()
		return nil
	}
	r, w := io.Pipe()
	go func() {
		defer root.Close()
		archive := tar.NewWriter(w)
		for _, name := range files {
			err := addFile(archive, root, name)
			if err != nil {
				w.CloseWithError(err)
				return
			}
		}
		w.CloseWithError(archive.Close())
	}()
	return r
}

func addFile(archive *tar.Writer, root *os.Root, name string) error {
	f, err := root.Open(name)
	if err != nil {
		return err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() || info.Size() <= 0 || info.Size() > maxFile {
		return os.ErrInvalid
	}
	if err := archive.WriteHeader(&tar.Header{Name: name, Size: info.Size(), Mode: 0644, Typeflag: tar.TypeReg}); err != nil {
		return err
	}
	_, err = io.CopyN(archive, f, info.Size())
	return err
}
