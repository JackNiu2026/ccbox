package workbench

import (
	"archive/zip"
	"bytes"
	"io"
	"io/fs"
	"net/http"
	"os"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

// User-selected files only. Don't poll browser caches, follow links or
// extract archive entries onto the host. Store one reviewable text per ZIP.
func webMemory(data []byte) ([]byte, error) {
	if len(data) == 0 || len(data) > memoryMax {
		return nil, errMemoryInvalid
	}
	if !bytes.HasPrefix(data, []byte("PK\x03\x04")) {
		if bytes.HasPrefix(data, []byte("PK\x05\x06")) || !utf8.Valid(data) || bytes.IndexByte(data, 0) >= 0 {
			return nil, errMemoryInvalid
		}
		return bytes.TrimPrefix(data, []byte("\xef\xbb\xbf")), nil
	}
	z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil || len(z.File) > 2048 {
		return nil, errMemoryInvalid
	}
	var out bytes.Buffer
	remaining := int64(memoryMax)
	seen := map[string]bool{}
	for _, f := range z.File {
		name := strings.TrimSuffix(f.Name, "/")
		key := strings.ToLower(name)
		if !fs.ValidPath(name) || name == "." || strings.ContainsAny(name, "\\:\x00\r\n") || seen[key] || f.Flags&1 != 0 || f.Mode()&fs.ModeSymlink != 0 {
			return nil, errMemoryInvalid
		}
		seen[key] = true
		if f.FileInfo().IsDir() || !strings.HasSuffix(key, ".md") {
			continue
		}
		if !f.Mode().IsRegular() || f.UncompressedSize64 > uint64(remaining) {
			return nil, errMemoryInvalid
		}
		file, err := f.Open()
		if err != nil {
			return nil, errMemoryInvalid
		}
		text, err := io.ReadAll(io.LimitReader(file, remaining+1))
		remaining -= int64(len(text))
		file.Close()
		if err != nil || remaining < 0 || !utf8.Valid(text) || bytes.IndexByte(text, 0) >= 0 {
			return nil, errMemoryInvalid
		}
		text = bytes.TrimPrefix(text, []byte("\xef\xbb\xbf"))
		if len(bytes.TrimSpace(text)) == 0 {
			continue
		}
		if out.Len() > 0 {
			out.WriteString("\n\n")
		}
		out.WriteString("## " + name + "\n\n")
		out.Write(text)
		if out.Len() > memoryMax {
			return nil, errMemoryInvalid
		}
	}
	if out.Len() == 0 {
		return nil, errMemoryInvalid
	}
	return out.Bytes(), nil
}

func (s *Server) memoryHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if !s.hasTrustedView(r) || !s.memoryLocal() {
		http.Error(w, "记忆备份仅限本机 CCBox 窗口", http.StatusForbidden)
		return
	}
	var input struct {
		Action  string        `json:"action"`
		ID      string        `json:"id"`
		Enabled bool          `json:"enabled"`
		Options memoryOptions `json:"options"`
	}
	if r.Method == http.MethodGet {
		input.Action = "status"
	} else if r.Header.Get("Content-Type") == "application/octet-stream" {
		input.Action = "web"
	} else if !readJSON(w, r, &input) {
		return
	}
	fail := func(err error) { http.Error(w, err.Error(), http.StatusBadRequest) }
	if input.Action == "backup" || input.Action == "flush" {
		if err := s.backupMemory(r.Context(), memoryTrigger(input.Action), time.Time{}); err != nil {
			fail(err)
			return
		}
		jsonReply(w, true)
		return
	}
	if !s.memoryMu.TryLock() {
		http.Error(w, "正在处理本机备份，请稍后重试", http.StatusConflict)
		return
	}
	defer s.memoryMu.Unlock()
	base, p, err := s.memorySettings(r.Context())
	if err != nil {
		fail(err)
		return
	}
	if input.Action == "configure" || input.Action == "enable" {
		opt := input.Options
		if input.Action == "enable" {
			opt = p.memoryOptions
			opt.Enabled = input.Enabled
		}
		if err = s.configureMemory(base, p, opt); err != nil {
			fail(err)
			return
		}
		jsonReply(w, true)
		return
	}
	m, err := base.destination(p.memoryOptions, s.memoryCall)
	if err == nil {
		if m.guest != nil && !s.memoryReady() {
			err = errMemoryGuest
		} else {
			err = m.loadIndex()
		}
	}
	if input.Action == "status" {
		status := struct {
			memoryIndex
			Options     memoryOptions `json:"options"`
			HasLegacy   bool          `json:"has_legacy"`
			Folder      string        `json:"folder"`
			Unavailable string        `json:"unavailable,omitempty"`
		}{Options: p.memoryOptions}
		if _, e := os.Lstat(base.path("index")); e == nil {
			status.HasLegacy = true
		}
		if err != nil {
			status.Unavailable = err.Error()
			status.Entries = []memoryEntry{}
		} else {
			status.memoryIndex = m.index
		}
		if m != nil {
			status.Folder = m.dir
			if m.guest != nil {
				status.Folder = "~/.local/share/ccbox/memory-backups/" + m.namespace
			}
		}
		status.Enabled = p.Enabled
		status.Failed = status.Failed || p.LastFailure
		jsonReply(w, status)
		return
	}
	if err != nil {
		fail(err)
		return
	}
	defer m.rollback()
	m.index.Enabled = p.Enabled
	switch input.Action {
	case "web":
		raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, memoryMax))
		if err != nil {
			fail(errMemoryInvalid)
			return
		}
		text, err := webMemory(raw)
		if err != nil {
			fail(err)
			return
		}
		key := memoryDigest(text)
		if err = m.add(memoryFile{Account: "web", Name: key, Stamp: time.Now().UnixMilli()}, "web", text); err != nil {
			fail(err)
			return
		}
	case "open", "restore", "delete":
		i := slices.IndexFunc(m.index.Entries, func(e memoryEntry) bool { return e.ID == input.ID })
		if i < 0 {
			http.Error(w, "未找到此备份", 404)
			return
		}
		if input.Action == "delete" {
			m.remove(i)
			break
		}
		e := m.index.Entries[i]
		data, err := m.content(e)
		if err != nil {
			fail(err)
			return
		}
		if input.Action == "open" {
			if r.Context().Err() == nil {
				jsonReply(w, map[string]string{"text": string(data)})
			}
			return
		}
		accounts, err := s.memoryAccounts()
		if err != nil || e.Kind != "note" || !slices.Contains(accounts, e.Account) || len(data) > memoryChunk || s.busy() {
			fail(errMemoryGuest)
			return
		}
		result, err := s.memoryCall(r.Context(), map[string]any{"op": "restore", "file": e.memoryFile, "data": data})
		if err != nil {
			fail(err)
			return
		}
		if result.Exists {
			http.Error(w, "同名笔记已存在，原文件未修改", 409)
			return
		}
		if !result.Restored {
			fail(errMemoryGuest)
			return
		}
		jsonReply(w, true)
		return
	default:
		http.Error(w, "未知的备份操作", 400)
		return
	}
	if err := m.commit(); err != nil {
		fail(err)
		return
	}
	jsonReply(w, true)
}
