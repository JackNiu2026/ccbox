package workbench

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"time"
	"unicode/utf8"

	"github.com/sylvinus/agent-vm/internal/host"
)

const (
	memoryDomain   = "CCBox local Claude memory v1"
	memoryChunk    = 2 << 20
	memoryMax      = 32 << 20
	memoryQuota    = 512 << 20
	memoryVersions = 3
)

var (
	errMemoryStore   = errors.New("无法读取本机备份，请检查账户或文件完整性")
	errMemorySave    = errors.New("备份保存失败，请检查磁盘空间和权限")
	errMemoryFull    = errors.New("本机记忆备份已达到容量上限，请清理旧版本")
	errMemoryInvalid = errors.New("记忆内容为空、格式不支持或超过大小限制")
)

type memoryFile struct {
	Account string `json:"account"`
	Project string `json:"project"`
	Name    string `json:"name"`
	Size    int    `json:"size"`
	Stamp   int64  `json:"stamp"`
}
type memoryEntry struct {
	memoryFile
	ID     string `json:"id"`
	Kind   string `json:"kind"`
	Saved  int64  `json:"saved"`
	Digest string `json:"digest"`
	Stored int    `json:"stored"`
}
type memoryIndex struct {
	Enabled bool          `json:"enabled"`
	Checked int64         `json:"checked"`
	Skipped int           `json:"skipped"`
	Failed  bool          `json:"failed"`
	Entries []memoryEntry `json:"entries"`
}
type memoryStore struct {
	ctx              context.Context
	dir              string
	namespace        string
	guest            memoryCall
	cipher           cipher.AEAD
	index            memoryIndex
	pending, retired []string
}

// The CCBox account key survives a password change. Use a separate domain
// from the vault and authenticate the object name to prevent file swaps.
func (s *Server) memoryBase(ctx context.Context) (*memoryStore, error) {
	a := s.account
	a.mu.Lock()
	if len(a.key) != 32 || ctx.Err() != nil {
		a.mu.Unlock()
		return nil, errMemoryStore
	}
	mac := hmac.New(sha256.New, a.key)
	mac.Write([]byte(memoryDomain))
	a.mu.Unlock()
	key := mac.Sum(nil)
	defer clear(key)
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCMWithRandomNonce(block)
	if err != nil {
		return nil, err
	}
	m := &memoryStore{ctx: ctx, dir: filepath.Join(s.profile, "memory-backups"), cipher: gcm, namespace: memoryDigest(key)[:32]}
	m.index.Entries = []memoryEntry{}
	return m, nil
}
func (m *memoryStore) path(id string) string { return filepath.Join(m.dir, id+".json") }
func (m *memoryStore) write(id string, data []byte) error {
	if m.ctx.Err() != nil {
		return errMemorySave
	}
	encrypted := m.cipher.Seal(nil, nil, data, []byte(memoryDomain+id))
	if m.guest != nil {
		return m.guestWrite(id, encrypted)
	}
	if writePrivate(m.path(id), encrypted) != nil {
		return errMemorySave
	}
	return nil
}
func (m *memoryStore) read(id string, limit int64) ([]byte, error) {
	var encrypted []byte
	if m.guest != nil {
		var err error
		encrypted, err = m.guestRead(id, limit)
		if err != nil {
			return nil, err
		}
	} else {
		path := m.path(id)
		info, err := os.Lstat(path)
		if os.IsNotExist(err) {
			return nil, os.ErrNotExist
		}
		if err != nil || !info.Mode().IsRegular() || info.Size() > limit*2+1024 || host.CheckPrivateFile(path) != nil {
			return nil, errMemoryStore
		}
		raw, err := os.ReadFile(path)
		if err != nil || json.Unmarshal(raw, &encrypted) != nil {
			return nil, errMemoryStore
		}
	}
	plain, err := m.cipher.Open(nil, nil, encrypted, []byte(memoryDomain+id))
	if err != nil || int64(len(plain)) > limit {
		return nil, errMemoryStore
	}
	return plain, nil
}
func (m *memoryStore) commit() error {
	data, err := json.Marshal(m.index)
	if err != nil || len(data) > 16<<20 {
		return errMemoryFull
	}
	if err = m.write("index", data); err != nil {
		if m.guest == nil {
			return err
		}
		// The guest may already have renamed the new index before the
		// acknowledgement was lost. Never roll back possibly live objects.
		// Only retire previous versions after authenticating the exact index.
		m.pending = nil
		if m.ctx.Err() != nil {
			return err
		}
		published, readErr := m.read("index", 16<<20)
		if readErr != nil || !bytes.Equal(published, data) {
			return err
		}
	}
	m.pending = nil
	for _, id := range m.retired {
		m.discard(id)
	}
	m.retired = nil
	return nil
}
func (m *memoryStore) rollback() {
	for _, id := range m.pending {
		m.discard(id)
	}
}
func (m *memoryStore) content(e memoryEntry) ([]byte, error) {
	data, err := m.read(e.ID, memoryMax+1<<20)
	if err != nil {
		return nil, errMemoryStore
	}
	r, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		return nil, errMemoryStore
	}
	defer r.Close()
	body, err := io.ReadAll(io.LimitReader(r, memoryMax+1))
	if err != nil || len(body) != e.Size || memoryDigest(body) != e.Digest {
		return nil, errMemoryStore
	}
	return body, nil
}
func memoryDigest(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}
func (e memoryEntry) matches(f memoryFile) bool {
	return e.Account == f.Account && e.Project == f.Project && e.Name == f.Name
}
func (m *memoryStore) find(f memoryFile) int {
	return slices.IndexFunc(m.index.Entries, func(e memoryEntry) bool { return e.matches(f) })
}
func (m *memoryStore) remove(i int) {
	m.retired = append(m.retired, m.index.Entries[i].ID)
	m.index.Entries = slices.Delete(m.index.Entries, i, i+1)
}
func (m *memoryStore) add(f memoryFile, kind string, data []byte) error {
	if len(data) > memoryMax || len(bytes.TrimSpace(data)) == 0 || !utf8.Valid(data) || bytes.IndexByte(data, 0) >= 0 {
		return errMemoryInvalid
	}
	digest := memoryDigest(data)
	replaceBroken := -1
	if i := m.find(f); i >= 0 && m.index.Entries[i].Digest == digest {
		if _, err := m.content(m.index.Entries[i]); err == nil {
			m.index.Entries[i].Stamp = f.Stamp
			return nil
		}
		replaceBroken = i
	}
	var buf bytes.Buffer
	gz, _ := gzip.NewWriterLevel(&buf, gzip.BestSpeed)
	if _, err := gz.Write(data); err != nil {
		return errMemorySave
	}
	if gz.Close() != nil {
		return errMemorySave
	}
	size, count, drop := buf.Len(), 0, replaceBroken
	for i, e := range m.index.Entries {
		if i == replaceBroken {
			continue
		}
		size += e.Stored
		if e.matches(f) {
			count++
			if count >= memoryVersions {
				drop = i
				size -= e.Stored
			}
		}
	}
	if size > memoryQuota || len(m.index.Entries) >= 16000 && drop < 0 {
		return errMemoryFull
	}
	f.Size = len(data)
	e := memoryEntry{memoryFile: f, Kind: kind, ID: randomToken(), Saved: time.Now().UnixMilli(), Digest: digest, Stored: buf.Len()}
	if err := m.write(e.ID, buf.Bytes()); err != nil {
		return err
	}
	m.pending = append(m.pending, e.ID)
	if m.guest == nil {
		if _, err := m.read(e.ID, int64(e.Stored)); err != nil {
			m.pending = m.pending[:len(m.pending)-1]
			m.discard(e.ID)
			return errMemorySave
		}
	}
	if drop >= 0 {
		m.remove(drop)
	}
	m.index.Entries = slices.Insert(m.index.Entries, 0, e)
	return nil
}
