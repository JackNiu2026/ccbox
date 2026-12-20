package workbench

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/base64"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"

	"al.essio.dev/pkg/shellescape"
)

//go:embed memory_guest.py
var memoryGuestScript []byte

var errMemoryGuest = errors.New("无法读取本机虚拟机的 Claude 文件，请检查环境及客机组件版本")

type memoryPart struct {
	memoryFile
	Offset int `json:"offset"`
	Length int `json:"length"`
}
type memoryResponse struct {
	Objects  map[string]int `json:"objects"`
	OK       bool           `json:"ok"`
	Missing  bool           `json:"missing"`
	Data     []byte         `json:"data"`
	Total    int            `json:"total"`
	Files    []memoryFile   `json:"files"`
	Next     []string       `json:"next"`
	Skipped  int            `json:"skipped"`
	Parts    [][]byte       `json:"parts"`
	Restored bool           `json:"restored"`
	Exists   bool           `json:"exists"`
}
type memoryCall func(context.Context, map[string]any) (memoryResponse, error)

func (s *Server) memoryLocal() bool {
	return !s.desktopEntry && s.localVMStorage() && (s.windowsGuest == nil || !s.windowsGuest.Remote())
}
func (s *Server) memoryReady() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.ready && !s.closing
}
func (s *Server) memoryAccounts() ([]string, error) {
	s.claudeAccounts.mu.Lock()
	defer s.claudeAccounts.mu.Unlock()
	list, err := s.loadClaudeAccounts()
	if err != nil {
		return nil, errMemoryGuest
	}
	accounts := []string{"default"}
	for _, a := range list.Accounts {
		if id := a.guestID(); id != "default" {
			accounts = append(accounts, id)
		}
	}
	return accounts, nil
}

func (s *Server) memoryCall(ctx context.Context, input map[string]any) (memoryResponse, error) {
	var reply memoryResponse
	if !s.memoryLocal() || !s.memoryReady() {
		return reply, errMemoryGuest
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	if s.windowsGuest != nil {
		if s.windowsCLIRequest(ctx, map[string]any{"action": "local-memory", "input": input}, &reply) != nil {
			return reply, errMemoryGuest
		}
		return reply, nil
	}
	python := "python3"
	if s.macosGuest != nil {
		python = macCLIInstall + "/bin/python3"
	}
	// The command contains only trusted embedded code. Notes travel on stdin.
	script := "import base64;exec(base64.b64decode('" + base64.StdEncoding.EncodeToString(memoryGuestScript) + "'))"
	cmd := s.sshCommand(ctx, "-T", s.sshTarget(), "--", "exec "+shellescape.QuoteCommand([]string{python, "-I", "-c", script}))
	req, err := json.Marshal(input)
	if err != nil {
		return reply, errMemoryGuest
	}
	cmd.Stdin = bytes.NewReader(req)
	var buf bytes.Buffer
	cmd.Stdout = &boundedWindowsStatusWriter{buffer: &buf, remaining: 4 << 20}
	cmd.WaitDelay = 2 * time.Second
	if cmd.Run() != nil || json.Unmarshal(buf.Bytes(), &reply) != nil {
		return reply, errMemoryGuest
	}
	return reply, nil
}

// Batch small files; a changed file spanning multiple requests is committed
// only after every part was read at the same size and mtime.
func (m *memoryStore) capture(accounts []string, call memoryCall) error {
	request := map[string]any{"op": "list", "accounts": accounts, "limit": 512}
	if m.guest != nil {
		request["namespace"] = m.namespace
	}
	var after []string
	var objects map[string]int
	// Include history whose source has disappeared. Each old host object
	// needs one integrity check per capture, even across page boundaries.
	unchecked := make(map[string]bool)
	if m.guest == nil {
		for _, e := range m.index.Entries {
			unchecked[e.ID] = true
		}
	}
	m.index.Skipped = 0
	for scanned := 0; ; {
		if err := m.ctx.Err(); err != nil {
			return err
		}
		page, err := call(m.ctx, request)
		// Older guest helpers ignore limit and return up to 4096 entries.
		if err != nil || page.Files == nil || len(page.Files) > 4096 {
			return errMemoryGuest
		}
		if len(after) == 0 {
			objects = page.Objects
		}
		scanned += len(page.Files)
		if scanned > 16000 {
			return errMemoryFull
		}
		m.index.Skipped += page.Skipped
		if err := m.capturePage(accounts, call, page.Files, objects, unchecked); err != nil {
			return err
		}
		if len(page.Next) == 0 {
			for _, e := range m.index.Entries {
				if !unchecked[e.ID] {
					continue
				}
				if err := m.ctx.Err(); err != nil {
					return err
				}
				if _, err := m.read(e.ID, int64(e.Stored)); err != nil {
					return errMemoryStore
				}
			}
			return nil
		}
		if len(page.Files) == 0 || len(page.Next) != 4 || slices.Compare(page.Next, after) <= 0 {
			return errMemoryGuest
		}
		after = page.Next
		request["after"] = after
	}
}

func (m *memoryStore) capturePage(accounts []string, call memoryCall, files []memoryFile, objects map[string]int, unchecked map[string]bool) error {
	var parts []memoryPart
	for _, f := range files {
		if err := m.ctx.Err(); err != nil {
			return err
		}
		if !slices.Contains(accounts, f.Account) || f.Size <= 0 || f.Size > memoryMax || f.Project == "" || f.Name == "" {
			return errMemoryGuest
		}
		if i := m.find(f); i >= 0 {
			e := m.index.Entries[i]
			if e.Size == f.Size && e.Stamp == f.Stamp {
				if m.guest != nil {
					if objects[e.ID] == e.Stored+m.cipher.Overhead() {
						continue
					}
				} else if _, err := m.read(e.ID, int64(e.Stored)); err == nil {
					// Authenticate the local ciphertext before skipping the guest
					// read. Equal-length damage must not count as a good backup.
					delete(unchecked, e.ID)
					continue
				}
			}
		}
		for offset := 0; offset < f.Size; offset += memoryChunk {
			parts = append(parts, memoryPart{f, offset, min(memoryChunk, f.Size-offset)})
		}
	}
	var body []byte
	written := 0
	for len(parts) > 0 {
		if m.ctx.Err() != nil {
			return m.ctx.Err()
		}
		count, size := 0, 0
		for count < len(parts) && count < 128 && size+parts[count].Length <= memoryChunk {
			size += parts[count].Length
			count++
		}
		batch := parts[:count]
		parts = parts[count:]
		result, err := call(m.ctx, map[string]any{"op": "read", "files": batch})
		if err != nil || len(result.Parts) != count {
			return errMemoryGuest
		}
		for i, p := range batch {
			if p.Offset == 0 {
				body = nil
			}
			if len(body) == p.Offset && len(result.Parts[i]) == p.Length {
				body = append(body, result.Parts[i]...)
			}
			if p.Offset+p.Length < p.Size {
				continue
			}
			if len(body) != p.Size {
				m.index.Skipped++
				continue
			}
			kind := "note"
			if strings.HasSuffix(p.Name, ".jsonl") {
				kind = "session"
				// A live writer may still be appending the last JSON record.
				if body[len(body)-1] != '\n' {
					tail := bytes.LastIndexByte(body, '\n') + 1
					if !json.Valid(body[tail:]) {
						body = body[:tail]
						m.index.Skipped++
					}
				}
				if len(body) == 0 {
					continue
				}
			}
			if err = m.add(p.memoryFile, kind, body); err == errMemoryInvalid {
				m.index.Skipped++
			} else if err != nil {
				return err
			}
			// An initial archive may take several passes on a slow guest.
			// Checkpoint completed files so the next pass can skip them.
			written += len(body)
			if len(parts) > 0 && (len(m.pending) >= 64 || written >= 16<<20) {
				m.index.Failed = true
				if err := m.commit(); err != nil {
					return err
				}
				written = 0
			}
		}
	}
	return nil
}

type memoryTrigger string

const (
	memoryManual   memoryTrigger = "backup"
	memoryFlush    memoryTrigger = "flush"
	memoryShutdown memoryTrigger = "shutdown"
	memoryPause    memoryTrigger = "pause"
	memoryPeriodic memoryTrigger = "timer"
)

var errMemoryDisabled = errors.New("自动备份已关闭")
var errMemoryPartial = errors.New("部分记忆文件未备份")

func (s *Server) backupMemory(ctx context.Context, trigger memoryTrigger, start time.Time) error {
	if !s.memoryLocal() || !s.memoryReady() {
		return errMemoryGuest
	}
	epoch, ok := s.account.access()
	if !ok {
		return errMemoryStore
	}
	ctx, cancel := context.WithTimeout(ctx, 90*time.Second)
	stop := context.AfterFunc(epoch, cancel)
	defer func() { stop(); cancel() }()
	for !s.memoryMu.TryLock() {
		switch trigger {
		case memoryPeriodic:
			return nil
		case memoryManual:
			return errors.New("正在处理本机备份，请稍后重试")
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(150 * time.Millisecond):
		}
	}
	defer s.memoryMu.Unlock()
	base, p, err := s.memorySettings(ctx)
	if err != nil {
		return err
	}
	switch trigger {
	case memoryPause:
		// The former pause preference can veto, but never override, the master setting.
		if !p.Enabled || !p.OnPause {
			return nil
		}
	case memoryShutdown:
		if !p.Enabled {
			return errMemoryDisabled
		}
	case memoryFlush:
		if !p.Enabled {
			return nil
		}
	case memoryPeriodic:
		if !p.due(time.Now(), start) {
			return nil
		}
	case memoryManual:
	default:
		return errMemoryInvalid
	}
	m, err := base.destination(p.memoryOptions, s.memoryCall)
	if err == nil {
		err = m.loadIndex()
	}
	if err == nil {
		defer m.rollback()
		var accounts []string
		accounts, err = s.memoryAccounts()
		if err == nil {
			err = m.capture(accounts, s.memoryCall)
		}
		m.index.Enabled = p.Enabled
		m.index.Failed = err != nil
		if err == nil {
			m.index.Checked = time.Now().UnixMilli()
		}
		if saveErr := m.commit(); saveErr != nil {
			err = saveErr
		}
	}
	p.LastFailure = err != nil
	if err == nil {
		p.LastRun = m.index.Checked
		p.RetryAfter, p.Failures = 0, 0
	} else {
		// Only the timer observes the backoff. An explicit backup or stop
		// can always retry immediately after a disk is reconnected.
		p.Failures = min(max(p.Failures, 0), 3) + 1
		p.RetryAfter = time.Now().Add((5 * time.Minute) << (p.Failures - 1)).UnixMilli()
	}
	if saveErr := base.saveSettings(p); saveErr != nil {
		return saveErr
	}
	if trigger == memoryShutdown && err == nil && m.index.Skipped > 0 {
		return errMemoryPartial
	}
	return err
}
func (s *Server) monitorMemory(ctx context.Context) {
	start := time.Now()
	tick := time.NewTicker(time.Minute)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			if !s.busy() {
				_ = s.backupMemory(ctx, memoryPeriodic, start)
			}
		}
	}
}

// Pausing external networking must never wait for the guest or the disk.
// Own the work past the HTTP response, but not past logout or service exit.
func (s *Server) backupAfterPause() {
	if !s.memoryLocal() || !s.memoryReady() {
		return
	}
	epoch, ok := s.account.access()
	if !ok {
		return
	}
	ctx, done, err := s.beginActivity(epoch)
	if err != nil {
		return
	}
	go func() { defer done(); _ = s.backupMemory(ctx, memoryPause, time.Time{}) }()
}
func (s *Server) flushMemory() {
	ctx, cancel := context.WithTimeout(s.lifetimeContext(), 5*time.Second)
	defer cancel()
	_ = s.backupMemory(ctx, memoryFlush, time.Time{})
}
