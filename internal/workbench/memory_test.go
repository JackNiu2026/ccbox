package workbench

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func testMemory(t *testing.T, s *Server) *memoryStore {
	t.Helper()
	m, err := s.openMemory(t.Context())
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
	if _, err := s.openMemory(t.Context()); err == nil {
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
	if !testMemory(t, s).index.Enabled {
		t.Fatal("setting not saved")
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
	m := testMemory(t, s)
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
	calls = 0
	if err := m.capture(accounts, call); err != nil || calls != 1 {
		t.Fatal("unchanged files copied", err, calls)
	}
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
}
