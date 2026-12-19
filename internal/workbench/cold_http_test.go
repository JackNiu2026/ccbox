package workbench

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sylvinus/agent-vm/internal/cage"
)

func TestColdMigrationLocalOnly(t *testing.T) {
	s := testServer(t)
	const path = "/api/environment/migration"
	s.remote = newRemoteGateway(s.profile)
	defer s.remote.manager.Close()
	s.remote.setRemote(true)
	if w := request(s, "POST", path, s.origin, "{}", true); w.Code != http.StatusForbidden {
		t.Fatal("remote migration request forwarded", w.Code)
	}
	s.remote.setRemote(false)
	s.account.lock()
	if w := request(s, "POST", path, s.origin, "{}", true); w.Code != http.StatusLocked {
		t.Fatal("locked account allowed migration", w.Code)
	}
}

func TestColdMigrationDesktop(t *testing.T) {
	root, src, _ := makeColdProfile(t)
	s := testServer(t)
	s.profile, s.configPath = src, filepath.Join(src, "config.json")
	lock, err := openControllerLock(src, os.O_CREATE|os.O_RDWR)
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Close()
	if err := lockController(lock); err != nil {
		t.Fatal(err)
	}
	defer unlockController(lock)
	archive, target := filepath.Join(root, "desk.ccbox"), filepath.Join(root, "B")
	post := func(trusted bool, op, file, dest, password string, want int) Job {
		t.Helper()
		data, _ := json.Marshal(map[string]string{"operation": op, "archive": file, "target": dest, "password": password})
		r := httptest.NewRequest("POST", s.origin+"/api/environment/migration", bytes.NewReader(data))
		r.Header.Set("Origin", s.origin)
		r.AddCookie(&http.Cookie{Name: s.cookieName(), Value: s.session})
		r.Header.Set("Content-Type", "application/json")
		if trusted {
			r.AddCookie(&http.Cookie{Name: s.cookieName() + "-desktop", Value: trustedViewProof(s.token)})
		}
		w := httptest.NewRecorder()
		s.handler().ServeHTTP(w, r)
		s.jobs.workers.Wait()
		job := s.jobs.snapshot()
		if w.Code != want || strings.Contains(w.Body.String()+job.Message+job.Error+job.Log, password) {
			t.Fatalf("%s: %d %s %+v", op, w.Code, w.Body, job)
		}
		if want == 200 && (job.Kind != "migration-"+op || job.Running || job.Canceled) {
			t.Fatal(job)
		}
		return job
	}
	pass := string(migrationPass)
	post(false, "export", archive, "", pass, 403)
	s.clientOnly = true
	post(true, "export", archive, "", pass, 403)
	s.clientOnly = false
	post(true, "export", "relative.ccbox", "", pass, 400)
	post(true, "import", archive, "relative", pass, 400)
	post(true, "import", archive, filepath.Join(root, strings.Repeat("d", 110)), pass, 400)
	post(true, "export", archive, "", "short", 400)
	post(true, "delete", archive, "", pass, 400)
	s.setJobForTest(Job{Kind: "start", Running: true})
	post(true, "export", archive, "", pass, 409)
	s.setJobForTest(Job{})
	lease, _, err := cage.AcquireStorageUse(src)
	if err != nil {
		t.Fatal(err)
	}
	busy := post(true, "export", archive, "", pass, 200)
	lease.Close()
	if busy.Error == "" {
		t.Fatal("exported while VM storage was busy")
	}
	if job := post(true, "export", archive, "", pass, 200); job.Error != "" {
		t.Fatal(job)
	}
	if job := post(true, "verify", archive, "", pass, 200); job.Error != "" {
		t.Fatal(job)
	}
	if job := post(true, "import", archive, target, pass+"x", 200); job.Error == "" {
		t.Fatal("wrong password accepted")
	}
	if _, err := os.Stat(target); !os.IsNotExist(err) {
		t.Fatal("partial import published")
	}
	if job := post(true, "import", archive, target, pass, 200); job.Error != "" {
		t.Fatal(job)
	}
	if _, err := os.Stat(filepath.Join(target, "config.json")); err != nil {
		t.Fatal(err)
	}
	if job := post(true, "import", archive, target, pass, 200); job.Error == "" {
		t.Fatal("overwrote target")
	}
}
