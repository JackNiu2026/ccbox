package appupdate

import (
	"context"
	"encoding/hex"
	"errors"
	"net/http"
	"os"
	"path/filepath"

	"github.com/sylvinus/agent-vm/internal/appupdate/catalog"
	"github.com/sylvinus/agent-vm/internal/appupdate/delta"
	"github.com/sylvinus/agent-vm/internal/host"
)

var (
	errUpdateSpace   = errors.New("更新目录空间不足，请释放空间后重试")
	errUpdateDigest  = errors.New("发行包 SHA-256 校验失败，请重新下载")
	errUpdateMissing = errors.New("更新源找不到请求的版本或安装包（HTTP 404）。请稍后检查更新；需要手动安装时，请核对 CCBox 官网中的对应平台文件。")
	errUpdateSize    = errors.New("发行包大小与发布信息不一致")
)

func partialSize(path, digest string, limit int64) int64 {
	info, err := os.Lstat(path + "." + digest[:16] + ".part")
	if err == nil && info.Mode().IsRegular() && info.Size() <= limit {
		return info.Size()
	}
	return 0
}

// The ordinary download and the reconstructed setup use exactly the same
// native signature, product, version, launch and rollback checks.
func downloadRelease(ctx context.Context, client *http.Client, c candidate, digest, path string, progress func(int64, int64), retry func(), free func(string) (uint64, bool)) error {
	full := func() error {
		return download(ctx, client, c.Archive, digest, path, func(n int64) { progress(n, c.Archive.Size) }, retry)
	}
	if c.Archive.Name != "CCBox-"+c.Version+"-windows-amd64-setup.exe" || c.Archive.Size <= 0 || c.Archive.Size > maxArchive {
		return full()
	}
	if _, err := catalog.DigestValue("sha256:" + digest); err != nil {
		return err
	}
	if verifiedArchive(ctx, path, c.Archive.Size, digest) {
		progress(c.Archive.Size, c.Archive.Size)
		return ctx.Err()
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	dir := filepath.Dir(path)
	staged := filepath.Join(dir, "Cage-setup.rebuilding")
	if info, err := os.Lstat(staged); err == nil && info.Mode().IsRegular() {
		if verifiedArchive(ctx, staged, c.Archive.Size, digest) {
			if err := os.Rename(staged, path); err != nil {
				return errors.New("无法保存更新文件")
			}
			progress(c.Archive.Size, c.Archive.Size)
			return ctx.Err()
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err := os.Remove(staged); err != nil {
			return errors.New("无法清理未完成的更新文件")
		}
	}
	// Preserve any partial full download. Neither a corrupt delta nor a
	// subsequent retry should throw away a successful full-file transfer.
	have := partialSize(path, digest, c.Archive.Size)
	space, known := free(dir)
	if known && space < uint64(c.Archive.Size-have) {
		return errUpdateSpace
	}
	if have > 0 || c.Delta == nil || !catalog.ValidDelta(c.Version, c.Archive, *c.Delta) {
		return full()
	}
	patch := *c.Delta
	pd, _ := catalog.DigestValue(patch.Digest)
	bd, _ := catalog.DigestValue(patch.BaseDigest)
	base := filepath.Join(filepath.Dir(dir), "delta-base.bin")
	info, err := os.Lstat(base)
	if err != nil || !info.Mode().IsRegular() || info.Size() <= 0 || info.Size() > delta.MaxSize || !verifiedArchive(ctx, base, info.Size(), bd) {
		return full()
	}
	payload := filepath.Join(dir, "payload.delta")
	patchBytes := patch.Size - partialSize(payload, pd, patch.Size)
	if verifiedArchive(ctx, payload, patch.Size, pd) {
		patchBytes = 0
	}
	if known && space < uint64(c.Archive.Size+patchBytes) {
		return full()
	}
	progress(0, patch.Size)
	err = download(ctx, client, patch, pd, payload, func(n int64) { progress(n, patch.Size) }, retry)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		// Interrupted transfers, throttling and local write errors are resumable.
		// Do not start another, larger transfer on those paths.
		if !errors.Is(err, errUpdateMissing) && !errors.Is(err, errUpdateDigest) && !errors.Is(err, errUpdateSize) {
			return err
		}
		return full()
	}
	err = rebuild(ctx, base, payload, staged, path, c.Archive.Size, digest)
	if err == nil || errors.Is(err, delta.ErrInvalid) {
		_ = os.Remove(payload)
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if errors.Is(err, delta.ErrInvalid) {
		return full()
	}
	if err != nil {
		if diskFull(err) {
			return errUpdateSpace
		}
		return errors.New("无法在私有更新目录重建安装包，请检查磁盘空间与权限")
	}
	return nil
}

func rebuild(ctx context.Context, base, payload, staged, path string, size int64, digest string) error {
	want, err := hex.DecodeString(digest)
	if err != nil || len(want) != 32 {
		return delta.ErrInvalid
	}
	if host.CheckPrivateFile(base) != nil || host.CheckPrivateFile(payload) != nil {
		return delta.ErrInvalid
	}
	from, err := os.Open(base)
	if err != nil {
		return delta.ErrInvalid
	}
	defer from.Close()
	patch, err := os.Open(payload)
	if err != nil {
		return delta.ErrInvalid
	}
	defer patch.Close()
	out, err := os.OpenFile(staged, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	published := false
	defer func() {
		if !published {
			_ = out.Close()
			_ = os.Remove(staged)
		}
	}()
	if err = host.ProtectFile(staged); err != nil {
		return err
	}
	if err = delta.Apply(ctx, from, patch, out, size, [32]byte(want)); err != nil {
		return err
	}
	if err = out.Sync(); err != nil {
		return err
	}
	if err = out.Close(); err != nil {
		return err
	}
	if !verifiedArchive(ctx, staged, size, digest) {
		return delta.ErrInvalid
	}
	if err = os.Rename(staged, path); err != nil {
		return err
	}
	published = true
	return nil
}
