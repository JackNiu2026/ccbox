package workbench

import (
	"errors"
	"io"
	"os"
	"runtime"
	"syscall"

	"github.com/sylvinus/agent-vm/internal/host"
)

// Only a regular configuration file may cross volumes. The disk itself must
// stay on its original volume. Never truncate another recovery candidate.
func moveArchive(src, dst string) error { return moveArchiveWith(src, dst, os.Rename) }

func moveArchiveWith(src, dst string, rename func(string, string) error) error {
	if _, err := os.Lstat(dst); err == nil {
		return os.ErrExist
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	err := rename(src, dst)
	if err == nil || !(errors.Is(err, syscall.EXDEV) || runtime.GOOS == "windows" && errors.Is(err, syscall.Errno(17))) {
		return err
	}
	return copyArchiveFile(src, dst, io.Copy)
}

func copyArchiveFile(src, dst string, copyData func(io.Writer, io.Reader) (int64, error)) error {
	info, e := os.Lstat(src)
	if e != nil {
		return e
	}
	if !info.Mode().IsRegular() {
		return errors.New("跨卷归档仅支持普通文件")
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	if fi, e := in.Stat(); e != nil || !os.SameFile(info, fi) {
		return errors.New("归档源文件已变化")
	}
	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	created, err := out.Stat()
	if err != nil {
		out.Close()
		return err
	}
	done := false
	defer func() {
		if !done {
			out.Close()
			if current, e := os.Lstat(dst); e == nil && os.SameFile(created, current) {
				_ = os.Remove(dst)
			}
		}
	}()
	if err = host.ProtectFile(dst); err != nil {
		return err
	}
	n, err := copyData(out, in)
	if err != nil {
		return err
	}
	if n != info.Size() {
		return io.ErrUnexpectedEOF
	}
	if err = out.Sync(); err != nil {
		return err
	}
	if err = out.Close(); err != nil {
		return err
	}
	if err = in.Close(); err != nil {
		return err
	}
	if fi, e := os.Lstat(src); e != nil || !os.SameFile(info, fi) || fi.Size() != n || !fi.ModTime().Equal(info.ModTime()) {
		return errors.New("归档源文件已变化")
	}
	if fi, e := os.Lstat(dst); e != nil || !os.SameFile(created, fi) || fi.Size() != n {
		return errors.New("归档目标文件已变化")
	}
	if err = os.Remove(src); err != nil {
		return err
	}
	done = true
	return nil
}
