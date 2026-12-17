package managedproxy

import (
	"crypto/sha256"
	"errors"
	"io"
	"os"
	"sync"
)

// Share only immutable parsed values. Never retain live network decisions
// or trust file timestamps.
type parsedConfig[T any] struct {
	mu    sync.Mutex
	path  string
	sum   [sha256.Size]byte
	value T
	err   error
}

func (c *parsedConfig[T]) read(path string, limit int64, decode func([]byte) (T, error)) (T, error) {
	var zero T
	f, err := os.Open(path)
	if err != nil {
		return zero, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return zero, err
	}
	if !info.Mode().IsRegular() || info.Size() > limit {
		return zero, errors.New("代理配置文件类型或大小无效")
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.path == path {
		h := sha256.New()
		n, err := io.Copy(h, io.LimitReader(f, limit+1))
		if err != nil {
			return zero, err
		}
		if n <= limit && c.sum == [sha256.Size]byte(h.Sum(nil)) {
			return c.value, c.err
		}
		if _, err = f.Seek(0, io.SeekStart); err != nil {
			return zero, err
		}
	}
	data, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil {
		return zero, err
	}
	if int64(len(data)) > limit {
		return zero, errors.New("代理配置过大")
	}
	// A writer can race the seek. Hash exactly the bytes passed to decode.
	c.path, c.sum = path, sha256.Sum256(data)
	c.value, c.err = decode(data)
	return c.value, c.err
}
