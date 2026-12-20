package workbench

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/sylvinus/agent-vm/internal/cage"
)

func testMemory(t *testing.T, s *Server) *memoryStore {
	t.Helper()
	m, err := s.memoryBase(t.Context())
	if err == nil {
		err = m.loadIndex()
	}
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(m.rollback)
	return m
}
func TestMemoryEncryptionVersionsAndCancel(t *testing.T) {
	s := testServer(t)
	f := memoryFile{Account: "default", Project: "private-project", Name: "MEMORY.md"}
	m := testMemory(t, s)
	for _, v := range []string{"one", "two", "three", "four", "four"} {
		if err := m.add(f, "note", []byte("private body "+v)); err != nil {
			t.Fatal(err)
		}
		if err := m.commit(); err != nil {
			t.Fatal(err)
		}
	}
	m = testMemory(t, s)
	if len(m.index.Entries) != 3 {
		t.Fatal("retention or dedup")
	}
	files, _ := os.ReadDir(m.dir)
	if len(files) != 4 {
		t.Fatal("orphan data", len(files))
	}
	for _, file := range files {
		raw, err := os.ReadFile(filepath.Join(m.dir, file.Name()))
		if err != nil || bytes.Contains(raw, []byte("private")) {
			t.Fatal("plaintext on disk", err)
		}
	}
	first := m.index.Entries[0]
	if data, err := m.content(first); err != nil || string(data) != "private body four" {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	m.ctx = ctx
	if err := m.add(f, "note", []byte("not committed")); err != nil {
		t.Fatal(err)
	}
	cancel()
	if m.commit() == nil {
		t.Fatal("published after cancellation")
	}
	m.rollback()
	m = testMemory(t, s)
	if m.index.Entries[0].ID != first.ID {
		t.Fatal("lost last good version")
	}
	other, _ := os.ReadFile(m.path(m.index.Entries[1].ID))
	if err := os.WriteFile(m.path(first.ID), other, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := m.content(first); err == nil {
		t.Fatal("accepted swapped files")
	}
	s.account.setKey(bytes.Repeat([]byte{1}, 32))
	if _, _, err := s.memorySettings(t.Context()); err == nil {
		t.Fatal("incorrect account unlocked the backups")
	}
}

func TestMemoryWebAndAccess(t *testing.T) {
	s := testServer(t)
	path := "/api/memory"
	if w := request(s, "GET", path, s.origin, "", true); w.Code != 403 {
		t.Fatal("untrusted", w.Code)
	}
	if w := desktopRequestForTest(s, "POST", path, []byte(`{"action":"enable","enabled":true}`)); w.Code != 200 {
		t.Fatal(w.Code, w.Body)
	}
	base, p, err := s.memorySettings(t.Context())
	if err != nil || !p.Enabled {
		t.Fatal("enabled setting", err)
	}
	opt := p.memoryOptions
	opt.Location = "host"
	// macOS temporary directories can be reached through /var -> /private/var.
	// The backup store requires a physical destination, not a link.
	opt.Directory, err = filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err = s.configureMemory(base, p, opt); err != nil {
		t.Fatal(err)
	}

	send := func(data []byte) *httptest.ResponseRecorder {
		r := httptest.NewRequest("POST", s.origin+path, bytes.NewReader(data))
		r.Header.Set("Origin", s.origin)
		r.Header.Set("Content-Type", "application/octet-stream")
		r.AddCookie(&http.Cookie{Name: s.cookieName(), Value: s.session})
		r.AddCookie(&http.Cookie{Name: s.cookieName() + "-desktop", Value: trustedViewProof(s.token)})
		w := httptest.NewRecorder()
		s.handler().ServeHTTP(w, r)
		return w
	}
	archive := func(name string) []byte {
		var buf bytes.Buffer
		w := zip.NewWriter(&buf)
		item, err := w.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = item.Write([]byte("笔记内容"))
		if err = w.Close(); err != nil {
			t.Fatal(err)
		}
		return buf.Bytes()
	}
	for _, bad := range [][]byte{archive("../x.md"), archive("data.json"), []byte(" "), []byte{0xff}, []byte("PK\x03\x04bad")} {
		if w := send(bad); w.Code == 200 {
			t.Fatal("invalid file accepted")
		}
	}
	for _, data := range [][]byte{archive("notes/work.md"), []byte("手动输入"), []byte("手动输入")} {
		if w := send(data); w.Code != 200 {
			t.Fatal(w.Code, w.Body)
		}
	}
	w := desktopRequestForTest(s, "GET", path, nil)
	var index memoryIndex
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &index) != nil || len(index.Entries) != 2 || strings.Contains(w.Body.String(), "笔记内容") {
		t.Fatal("status", w.Code, w.Body)
	}
	id := index.Entries[1].ID
	action := func(action string) *httptest.ResponseRecorder {
		return desktopRequestForTest(s, "POST", path, []byte(`{"action":"`+action+`","id":"`+id+`"}`))
	}
	if w = action("open"); w.Code != 200 || !strings.Contains(w.Body.String(), "笔记内容") || w.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("open", w.Code, w.Body)
	}
	if action("restore").Code == 200 {
		t.Fatal("web note written to VM")
	}
	if action("delete").Code != 200 || action("open").Code != 404 {
		t.Fatal("delete failed")
	}
	s.clientOnly = true
	if s.memoryLocal() || action("enable").Code == 200 {
		t.Fatal("remote client accepted")
	}
	s.clientOnly = false
	s.account.lock()
	if w = desktopRequestForTest(s, "GET", path, nil); w.Code != 423 {
		t.Fatal("locked", w.Code)
	}
}

func TestMemoryLocalGuestRoundTrip(t *testing.T) {
	python := os.Getenv("CCBOX_TEST_PYTHON")
	if python == "" {
		var err error
		python, err = exec.LookPath("python3")
		if err != nil {
			t.Skip("requires Python 3")
		}
	}
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("CAGE_CLI_ACCOUNT_ROOT", filepath.Join(home, "accounts"))
	dir := filepath.Join(home, ".claude", "projects", "-workspace")
	if err := os.MkdirAll(filepath.Join(dir, "memory"), 0700); err != nil {
		t.Fatal(err)
	}
	write := func(path, data string) {
		if err := os.WriteFile(path, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	note := filepath.Join(dir, "memory", "MEMORY.md")
	write(note, "keep this note")
	write(filepath.Join(dir, "memory", "credentials.json"), "excluded")
	write(filepath.Join(home, ".claude", ".credentials.json"), "excluded")
	write(filepath.Join(dir, "invalid.jsonl"), "excluded")
	_ = os.Symlink(note, filepath.Join(dir, "memory", "link.md"))
	transcript := filepath.Join(dir, "12345678-1234-1234-1234-123456789012.jsonl")
	record := `{"type":"user","content":"` + strings.Repeat("x", memoryChunk) + `"}` + "\n"
	write(transcript, record+"{")
	calls := 0
	call := func(ctx context.Context, input map[string]any) (memoryResponse, error) {
		calls++
		data, _ := json.Marshal(input)
		cmd := exec.CommandContext(ctx, python, "-I", "-c", string(memoryGuestScript))
		cmd.Stdin = bytes.NewReader(data)
		raw, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("guest %v: %.300s", err, raw)
		}
		var reply memoryResponse
		err = json.Unmarshal(raw, &reply)
		return reply, err
	}
	s := testServer(t)
	base, p, err := s.memorySettings(t.Context())
	if err != nil || p.Location != "guest" || !p.OnPause || !p.Enabled || p.Minutes != 120 {
		t.Fatalf("defaults %#v %v", p, err)
	}
	m, err := base.destination(p.memoryOptions, call)
	if err != nil {
		t.Fatal(err)
	}
	if err = m.loadIndex(); err != nil {
		t.Fatal(err)
	}
	accounts := []string{"default"}
	if err := m.capture(accounts, call); err != nil {
		t.Fatal(err)
	}
	if len(m.index.Entries) != 2 || m.index.Skipped == 0 {
		t.Fatal("scope", m.index)
	}
	var entry memoryEntry
	for _, e := range m.index.Entries {
		data, err := m.content(e)
		if err != nil {
			t.Fatal(err)
		}
		if e.Kind == "session" && string(data) != record {
			t.Fatal("partial or truncated JSONL")
		}
		if e.Kind == "note" {
			entry = e
		}
	}
	write(transcript, record+"{}\n")
	if err := m.capture(accounts, call); err != nil {
		t.Fatal(err)
	}
	if err = m.commit(); err != nil {
		t.Fatal(err)
	}
	if _, e := os.Stat(base.path("index")); !os.IsNotExist(e) {
		t.Fatal("unexpected host archive")
	}
	fresh, err := base.destination(p.memoryOptions, call)
	if err != nil {
		t.Fatal(err)
	}
	if err = fresh.loadIndex(); err != nil || len(fresh.index.Entries) != 3 {
		t.Fatal("guest reload", err)
	}
	m = fresh
	payload := make([]byte, memoryChunk+53)
	_, _ = rand.Read(payload)
	key := randomToken()
	if err = m.write(key, payload); err != nil {
		t.Fatal(err)
	}
	dataDir := filepath.Join(home, ".local", "share", "ccbox", "memory-backups", m.namespace)
	stored, err := os.ReadFile(filepath.Join(dataDir, key+".bin"))
	if err != nil || bytes.Contains(stored, payload[:128]) {
		t.Fatal("guest encryption", err)
	}
	if got, e := m.read(key, int64(len(payload))); e != nil || !bytes.Equal(got, payload) {
		t.Fatal("guest chunking", e)
	}
	m.discard(key)
	if _, e := os.Stat(filepath.Join(dataDir, key+".bin")); !os.IsNotExist(e) {
		t.Fatal("failed removal")
	}
	calls = 0
	if err := m.capture(accounts, call); err != nil || calls != 1 {
		t.Fatal("unchanged files copied", err, calls)
	}
	// A truncated encrypted object must be rebuilt without touching the source.
	write(filepath.Join(dataDir, entry.ID+".bin"), "truncated")
	if err = m.capture(accounts, call); err != nil {
		t.Fatal(err)
	}
	if err = m.commit(); err != nil {
		t.Fatal(err)
	}
	if len(m.index.Entries) != 3 || m.index.Entries[0].ID == entry.ID || m.index.Entries[0].Name != "MEMORY.md" {
		t.Fatal("did not repair missing content")
	}
	entry = m.index.Entries[0]
	data, err := m.content(entry)
	if err != nil {
		t.Fatal(err)
	}
	req := map[string]any{"op": "restore", "file": entry.memoryFile, "data": data}
	write(note, "newer")
	if r, err := call(t.Context(), req); err != nil || !r.Exists {
		t.Fatal("missing conflict", err)
	}
	if b, _ := os.ReadFile(note); string(b) != "newer" {
		t.Fatal("overwritten")
	}
	if err = os.Remove(note); err != nil {
		t.Fatal(err)
	}
	if r, err := call(t.Context(), req); err != nil || !r.Restored {
		t.Fatal("restore failed", err)
	}
	if b, _ := os.ReadFile(note); string(b) != "keep this note" {
		t.Fatal("restored data mismatch")
	}
	// Ask the actual helper for tiny pages to exercise a continuation even
	// when all original objects are already backed up.
	write(filepath.Join(dir, "memory", "zz-last.md"), "last page")
	pages := 0
	paged := func(ctx context.Context, input map[string]any) (memoryResponse, error) {
		if input["op"] == "list" {
			input["limit"] = 1
			pages++
		}
		return call(ctx, input)
	}
	if err := m.capture(accounts, paged); err != nil || pages < 3 || m.index.Entries[0].Name != "zz-last.md" {
		t.Fatalf("incomplete guest pagination: %d pages, %v", pages, err)
	}
}

func TestMemoryOptionsAndDestinations(t *testing.T) {
	s := testServer(t)
	ctx := t.Context()
	base, p, err := s.memorySettings(ctx)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	if p.due(now.Add(119*time.Minute), now) || !p.due(now.Add(120*time.Minute), now) {
		t.Fatal("two hour interval")
	}
	for _, n := range []int{-1, 0, 10081} {
		invalid := p.memoryOptions
		invalid.Minutes = n
		if s.configureMemory(base, p, invalid) == nil {
			t.Fatal("accepted interval", n)
		}
	}
	if w := desktopRequestForTest(s, "GET", "/api/memory", nil); w.Code != 200 || !strings.Contains(w.Body.String(), `"unavailable"`) || !strings.Contains(w.Body.String(), `"location":"guest"`) {
		t.Fatal("offline guest status", w.Body)
	}
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	marker := filepath.Join(root, "untouched.txt")
	if err := os.WriteFile(marker, []byte("user data"), 0600); err != nil {
		t.Fatal(err)
	}
	opt := memoryOptions{Enabled: true, Minutes: 45, OnPause: true, Location: "host", Directory: root}
	config, _ := json.Marshal(map[string]any{"action": "configure", "options": opt})
	if w := desktopRequestForTest(s, "POST", "/api/memory", config); w.Code != 200 {
		t.Fatal(w.Body)
	}
	base, p, err = s.memorySettings(ctx)
	if err != nil || p.memoryOptions != opt || !p.due(now.Add(45*time.Minute), now) {
		t.Fatal("preferences lost", p, err)
	}
	dest, err := base.destination(opt, s.memoryCall)
	if err != nil {
		t.Fatal(err)
	}
	if err = dest.add(memoryFile{Name: "MEMORY.md"}, "note", []byte("archive")); err != nil {
		t.Fatal(err)
	}
	if err = dest.commit(); err != nil {
		t.Fatal(err)
	}
	if _, err = os.Stat(dest.path("index")); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(marker); string(b) != "user data" {
		t.Fatal("folder changed")
	}
	opt.Location = "guest"
	if err = s.configureMemory(base, p, opt); err != nil {
		t.Fatal(err)
	}
	if err = dest.loadIndex(); err != nil || len(dest.index.Entries) != 1 {
		t.Fatal("lost previous archive")
	}
	opt.Location = "host"
	opt.Directory = filepath.Join(root, "offline")
	if err = s.configureMemory(base, p, opt); err == nil {
		t.Fatal("created missing backup disk")
	}
}

func TestMemoryLegacyAndPause(t *testing.T) {
	s, gate := interfaceMonitorServer(t)
	base := testMemory(t, s)
	if err := base.commit(); err != nil {
		t.Fatal(err)
	}
	ctx := t.Context()
	base, p, err := s.memorySettings(ctx)
	if err != nil || p.Location != "legacy" || p.Enabled || p.OnPause || p.Minutes != 120 {
		t.Fatal("legacy opt-out", p, err)
	}
	// An offline destination exercises dispatch without accessing a live VM.
	p.Location = "host"
	p.Directory = filepath.Join(t.TempDir(), "offline")
	if err = base.saveSettings(p); err != nil {
		t.Fatal(err)
	}
	s.ready = true
	pause := func() {
		t.Helper()
		w := desktopRequestForTest(s, "POST", "/api/safety/close", []byte("{}"))
		if w.Code != http.StatusOK {
			t.Fatalf("pause %d %s", w.Code, w.Body)
		}
		s.activities.Wait()
		if !s.networkPaused || gate.Status().Mode != cage.GateClosed {
			t.Fatal("backups must leave external networking paused")
		}
	}
	pause()
	_, check, err := s.memorySettings(ctx)
	if err != nil || check.LastFailure {
		t.Fatal("disabled trigger ran", err)
	}
	p.OnPause = true
	if err = base.saveSettings(p); err != nil {
		t.Fatal(err)
	}
	pause()
	_, check, err = s.memorySettings(ctx)
	if err != nil || check.LastFailure {
		t.Fatal("legacy pause flag bypassed disabled automatic backups", err)
	}
	p.Enabled = true
	if err = base.saveSettings(p); err != nil {
		t.Fatal(err)
	}
	pause()
	_, check, err = s.memorySettings(ctx)
	if err != nil || !check.LastFailure {
		t.Fatal("pause did not trigger an enabled backup", err)
	}
	if _, err = os.Stat(p.Directory); !os.IsNotExist(err) {
		t.Fatal("fallback directory created")
	}
}
