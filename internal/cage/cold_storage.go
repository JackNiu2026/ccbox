package cage

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"io"
	"os"
	"path/filepath"
)

// AcquireColdStorage takes the writer lease without replaying a pending move.
// The caller also holds the controller lock until the archive is closed.
func AcquireColdStorage(profile string) (*os.File, error) {
	lock, err := os.OpenFile(filepath.Join(profile, "environment-storage.lock"), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	ok, err := lockStorageFile(lock, true)
	if err != nil || !ok {
		lock.Close()
		return nil, errors.New("无法取得存储独占锁，请停止环境和存储操作")
	}
	if _, err := os.Lstat(filepath.Join(profile, pendingFile)); !os.IsNotExist(err) {
		lock.Close()
		return nil, errors.New("存在未完成的存储操作，请先在原电脑恢复")
	}
	if _, err = getStorageLocation(profile); err == nil {
		err = stoppedStorage(storageAnchor(profile))
	}
	if err != nil {
		lock.Close()
		return nil, err
	}
	return lock, nil
}

// RestoreColdFile keeps sparse disk holes and verifies the bytes on disk
// using the same rules as a local storage move.
func RestoreColdFile(ctx context.Context, target string, size int64, src io.Reader, buf, zero []byte) error {
	f, err := os.OpenFile(target, os.O_RDWR|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	defer f.Close()
	if size >= 1<<20 {
		if err = sparseStorageFile(f); err != nil {
			return err
		}
	}
	digest := sha256.New()
	for left := size; left > 0; {
		if err = ctx.Err(); err != nil {
			return err
		}
		p := buf[:min(left, int64(len(buf)))]
		if _, err = io.ReadFull(src, p); err != nil {
			return err
		}
		digest.Write(p)
		if bytes.Equal(p, zero[:len(p)]) {
			_, err = f.Seek(int64(len(p)), io.SeekCurrent)
		} else {
			_, err = f.Write(p)
		}
		if err != nil {
			return err
		}
		left -= int64(len(p))
	}
	if err = f.Truncate(size); err != nil {
		return err
	}
	if err = f.Sync(); err != nil {
		return err
	}
	if _, err = f.Seek(0, io.SeekStart); err != nil {
		return err
	}
	verify := sha256.New()
	for {
		if err = ctx.Err(); err != nil {
			return err
		}
		n, e := f.Read(buf)
		verify.Write(buf[:n])
		if e == io.EOF {
			break
		}
		if e != nil {
			return e
		}
	}
	if !bytes.Equal(digest.Sum(nil), verify.Sum(nil)) {
		return errors.New("迁移文件写入校验失败")
	}
	return f.Close()
}
