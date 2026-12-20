package workbench

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/sylvinus/agent-vm/internal/cage"
	"github.com/sylvinus/agent-vm/internal/host"
	"github.com/sylvinus/agent-vm/internal/paths"
)

const defaultMemoryMinutes = 120

type memoryOptions struct {
	Enabled   bool   `json:"enabled"`
	OnPause   bool   `json:"on_pause"`
	Minutes   int    `json:"minutes"`
	Location  string `json:"location"`
	Directory string `json:"directory"`
}
type memorySettings struct {
	memoryOptions
	LastRun     int64 `json:"last_run"`
	LastFailure bool  `json:"last_failure"`
	RetryAfter  int64 `json:"retry_after,omitempty"`
	Failures    int   `json:"failures,omitempty"`
}

var errMemoryDirectory = errors.New("备份目录不可用，请选择本机已有的独立文件夹")

// Preferences stay in the locked CCBox profile. Each destination has its own
// encrypted index and objects, so switching back does not mix or move versions.
func (s *Server) memorySettings(ctx context.Context) (*memoryStore, memorySettings, error) {
	defaults := memorySettings{memoryOptions: memoryOptions{Enabled: true, OnPause: true, Minutes: defaultMemoryMinutes, Location: "guest"}}
	base, err := s.memoryBase(ctx)
	if err != nil {
		return nil, defaults, err
	}
	if _, err = os.Lstat(base.path("settings")); os.IsNotExist(err) {
		imported := *base
		imported.dir = filepath.Join(base.dir, "imported")
		if _, e := os.Lstat(imported.path("settings")); !os.IsNotExist(e) {
			data, e := imported.read("settings", 64<<10)
			var opt memoryOptions
			if e != nil || json.Unmarshal(data, &opt) != nil || opt.Minutes < 1 || opt.Minutes > 10080 {
				return nil, defaults, errMemoryStore
			}
			// The guest archive travelled on the VM disk. All host-backed
			// destinations must be selected again, even on an identical path.
			opt.Directory = ""
			if opt.Location != "guest" {
				opt.Location = "host"
			}
			defaults.memoryOptions = opt
			return base, defaults, nil
		}
		if _, err = os.Lstat(base.path("index")); os.IsNotExist(err) {
			return base, defaults, nil
		}
		// Retain a previously configured host archive and its opt-out.
		if err = base.loadIndex(); err != nil {
			return nil, defaults, err
		}
		defaults.Location = "legacy"
		defaults.Enabled = base.index.Enabled
		defaults.OnPause = base.index.Enabled
		defaults.LastRun = base.index.Checked
		return base, defaults, nil
	}
	data, err := base.read("settings", 64<<10)
	if err != nil || json.Unmarshal(data, &defaults) != nil || defaults.Minutes < 1 || defaults.Minutes > 10080 {
		return nil, defaults, errMemoryStore
	}
	return base, defaults, nil
}
func (m *memoryStore) saveSettings(p memorySettings) error {
	data, err := json.Marshal(p)
	if err != nil {
		return errMemorySave
	}
	return m.write("settings", data)
}
func (m *memoryStore) destination(opt memoryOptions, call memoryCall) (*memoryStore, error) {
	store := &memoryStore{ctx: m.ctx, cipher: m.cipher, dir: m.dir, namespace: m.namespace}
	store.index.Entries = []memoryEntry{}
	switch opt.Location {
	case "guest":
		store.guest = call
		store.dir = ""
	case "legacy":
	case "host":
		if !filepath.IsAbs(opt.Directory) || strings.HasPrefix(filepath.ToSlash(opt.Directory), "//") || strings.ContainsAny(opt.Directory, "\x00\r\n") {
			return nil, errMemoryDirectory
		}
		parent, err := cage.StoragePhysicalPath(opt.Directory)
		if err != nil || !paths.Equal(parent, filepath.Clean(opt.Directory)) {
			return nil, errMemoryDirectory
		}
		info, err := os.Stat(parent)
		if err != nil || !info.IsDir() {
			return nil, errMemoryDirectory
		}
		// Never change permissions on the folder the user chose.
		store.dir = filepath.Join(parent, "CCBox-Memory-"+m.namespace)
		physical, err := cage.StoragePhysicalPath(store.dir)
		if err != nil || !paths.Equal(physical, store.dir) || cage.StoragePathsOverlap(store.dir, filepath.Dir(m.dir)) {
			return nil, errMemoryDirectory
		}
	default:
		return nil, errMemoryDirectory
	}
	return store, nil
}

func (m *memoryStore) loadIndex() error {
	data, err := m.read("index", 16<<20)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if json.Unmarshal(data, &m.index) != nil || m.index.Entries == nil {
		return errMemoryStore
	}
	return nil
}
func (s *Server) configureMemory(base *memoryStore, p memorySettings, opt memoryOptions) error {
	if opt.Minutes < 1 || opt.Minutes > 10080 {
		return errors.New("备份间隔应为 1 至 10080 分钟")
	}
	if opt.Location != "host" {
		opt.Directory = ""
	}
	if opt.Location != p.Location || opt.Directory != p.Directory {
		next, err := base.destination(opt, s.memoryCall)
		if err != nil {
			return err
		}
		if opt.Location == "host" {
			if err = s.validateStoragePlacement(next.dir); err != nil {
				return errMemoryDirectory
			}
			if host.EnsurePrivateDir(next.dir) != nil {
				return errMemoryDirectory
			}
			if err = next.loadIndex(); err != nil {
				return err
			}
		}
		p.LastRun = 0
		p.LastFailure = false
	}
	p.memoryOptions = opt
	p.RetryAfter, p.Failures = 0, 0
	return base.saveSettings(p)
}

func (p memorySettings) due(now, start time.Time) bool {
	if !p.Enabled {
		return false
	}
	if wait := time.UnixMilli(p.RetryAfter).Sub(now); p.LastFailure && wait > 0 && wait <= time.Hour {
		return false
	}
	if p.LastRun > 0 && p.LastRun <= now.UnixMilli() {
		start = time.UnixMilli(p.LastRun)
	}
	return !now.Before(start.Add(time.Duration(p.Minutes) * time.Minute))
}

func (m *memoryStore) guestWrite(id string, sealed []byte) error {
	transfer := randomToken()
	for offset := 0; offset < len(sealed); offset += memoryChunk {
		part := sealed[offset:min(len(sealed), offset+memoryChunk)]
		reply, err := m.guest(m.ctx, map[string]any{"op": "put", "namespace": m.namespace, "transfer": transfer, "id": id, "offset": offset, "total": len(sealed), "data": part})
		if err != nil || !reply.OK {
			return errMemorySave
		}
	}
	return nil
}
func (m *memoryStore) guestRead(id string, limit int64) ([]byte, error) {
	var result []byte
	total := 0
	for {
		reply, err := m.guest(m.ctx, map[string]any{"op": "get", "namespace": m.namespace, "id": id, "offset": len(result)})
		if err != nil {
			return nil, errMemoryGuest
		}
		if reply.Missing && len(result) == 0 {
			return nil, os.ErrNotExist
		}
		if reply.Total < 1 || int64(reply.Total) > limit+int64(m.cipher.Overhead()) || total != 0 && total != reply.Total || len(reply.Data) != min(memoryChunk, reply.Total-len(result)) {
			return nil, errMemoryStore
		}
		total = reply.Total
		result = append(result, reply.Data...)
		if len(result) == total {
			return result, nil
		}
	}
}
func (m *memoryStore) discard(id string) {
	if m.guest != nil {
		_, _ = m.guest(m.ctx, map[string]any{"op": "remove", "id": id, "namespace": m.namespace})
	} else {
		_ = os.Remove(m.path(id))
	}
}
