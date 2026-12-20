package workbench

import (
	"bytes"
	"context"
	"errors"
	"os"
	"testing"
	"time"
)

func TestMemoryRepairUnchangedSource(t *testing.T) {
	for _, damage := range []string{"truncated", "same-length", "missing"} {
		t.Run(damage, func(t *testing.T) {
			s := testServer(t)
			m := testMemory(t, s)
			body := []byte("keep the original")
			f := memoryFile{Account: "default", Project: "p", Name: "MEMORY.md", Size: len(body), Stamp: 123}
			reads := 0
			src := func(_ context.Context, req map[string]any) (memoryResponse, error) {
				switch req["op"] {
				case "list":
					return memoryResponse{Files: []memoryFile{f}}, nil
				case "read":
					reads++
					return memoryResponse{Parts: [][]byte{body}}, nil
				}
				return memoryResponse{}, errMemoryGuest
			}
			capture := func() {
				t.Helper()
				if err := m.capture([]string{"default"}, src); err != nil {
					t.Fatal(err)
				}
				if err := m.commit(); err != nil {
					t.Fatal(err)
				}
			}
			capture()
			capture()
			if reads != 1 {
				t.Fatal("unnecessary guest read")
			}
			file := m.path(m.index.Entries[0].ID)
			data, err := os.ReadFile(file)
			if err != nil {
				t.Fatal(err)
			}
			switch damage {
			case "missing":
				err = os.Remove(file)
			case "truncated":
				err = os.Truncate(file, 1)
			case "same-length":
				data[5] ^= 1
				err = os.WriteFile(file, data, 0600)
			}
			if err != nil {
				t.Fatal(err)
			}
			capture()
			fresh := testMemory(t, s)
			if len(fresh.index.Entries) != 1 {
				t.Fatal("repair duplicated entry")
			}
			restored, err := fresh.content(fresh.index.Entries[0])
			if err != nil || !bytes.Equal(restored, body) {
				t.Fatalf("backup returned success, reads=%d restore=%v", reads, err)
			}
		})
	}
}

func TestMemoryMissingSourceCannotHideDamagedHistory(t *testing.T) {
	s := testServer(t)
	m := testMemory(t, s)
	if err := m.add(memoryFile{Account: "default", Project: "p", Name: "note.md"}, "note", []byte("keep")); err != nil {
		t.Fatal(err)
	}
	if err := m.commit(); err != nil {
		t.Fatal(err)
	}
	empty := func(context.Context, map[string]any) (memoryResponse, error) {
		return memoryResponse{Files: []memoryFile{}}, nil
	}
	if err := m.capture([]string{"default"}, empty); err != nil {
		t.Fatal(err)
	}
	if err := os.Truncate(m.path(m.index.Entries[0].ID), 1); err != nil {
		t.Fatal(err)
	}
	if err := m.capture([]string{"default"}, empty); !errors.Is(err, errMemoryStore) || len(m.index.Entries) != 1 {
		t.Fatalf("missing source must not hide or discard damaged history: %v", err)
	}
}

func TestMemoryGuestIndexReplyLost(t *testing.T) {
	for _, readable := range []bool{true, false} {
		t.Run(map[bool]string{true: "reconciled", false: "offline"}[readable], func(t *testing.T) {
			s := testServer(t)
			m := testMemory(t, s)
			objects := map[string][]byte{}
			call := func(_ context.Context, in map[string]any) (memoryResponse, error) {
				id := in["id"].(string)
				switch in["op"] {
				case "put":
					objects[id] = in["data"].([]byte)
					if id == "index" {
						return memoryResponse{}, errors.New("connection lost after rename")
					}
					return memoryResponse{OK: true}, nil
				case "remove":
					delete(objects, id)
					return memoryResponse{OK: true}, nil
				case "get":
					if !readable {
						return memoryResponse{}, errMemoryGuest
					}
					b, ok := objects[id]
					return memoryResponse{Total: len(b), Data: b, Missing: !ok}, nil
				}
				return memoryResponse{}, errMemoryGuest
			}
			m.guest = call
			if err := m.add(memoryFile{Account: "default", Project: "p", Name: "MEMORY.md"}, "note", []byte("abc")); err != nil {
				t.Fatal(err)
			}
			if err := m.commit(); (err == nil) != readable {
				t.Errorf("readable=%v unexpected commit response: %v", readable, err)
			}
			m.rollback()
			readable = true
			fresh := testMemory(t, s)
			fresh.guest = call
			if err := fresh.loadIndex(); err != nil {
				t.Fatal(err)
			}
			if len(fresh.index.Entries) != 1 {
				t.Fatal("missing index")
			}
			if body, err := fresh.content(fresh.index.Entries[0]); err != nil || string(body) != "abc" {
				t.Errorf("lost published backup: %v", err)
			}
		})
	}
}

func TestMemoryFailureBackoff(t *testing.T) {
	s := testServer(t)
	base, p, err := s.memorySettings(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	p.Location = "host"
	p.Directory = t.TempDir() + "/offline"
	if err = base.saveSettings(p); err != nil {
		t.Fatal(err)
	}
	s.ready = true
	now := time.Now()
	start := now.Add(-3 * time.Hour)
	if err := s.backupMemory(t.Context(), memoryPeriodic, start); err == nil {
		t.Fatal("expected offline backup error")
	}
	_, p, err = s.memorySettings(t.Context())
	if err != nil || !p.LastFailure || p.due(now.Add(time.Minute), start) || !p.due(now.Add(time.Hour), start) {
		t.Fatalf("bad retry interval: %+v %v", p, err)
	}
}
