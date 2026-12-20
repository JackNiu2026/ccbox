package workbench

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func shareTestDir(t *testing.T, s *Server) string {
	t.Helper()
	dir, err := validateWorkspace(t.TempDir(), s.profile)
	if err != nil {
		t.Fatal(err)
	}
	return dir
}

func changeGrant(t *testing.T, s *Server, c fileChange) filePlan {
	t.Helper()
	method := "POST"
	if c.Action == "" {
		method = "GET"
	}
	body, err := json.Marshal(c)
	if err != nil {
		t.Fatal(err)
	}
	w := desktopRequestForTest(s, method, "/api/projects/shares", body)
	var result filePlan
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &result) != nil {
		t.Fatalf("%s: %d %s", c.Action, w.Code, w.Body.String())
	}
	return result
}

func TestFileShareLegacyProjectsAndOrdinaryFolders(t *testing.T) {
	s := testServer(t)
	a, b, c := shareTestDir(t, s), shareTestDir(t, s), shareTestDir(t, s)
	s.preferences.Workspace = a
	file := filepath.Join(s.profile, "projects.json")
	groups := []projectGroup{{Name: "Original", Workspace: a, Folders: []string{a, b}, Pinned: true}}
	old := struct {
		Paths  []string       `json:"paths"`
		Groups []projectGroup `json:"groups"`
	}{[]string{a, b}, groups}
	raw, _ := json.Marshal(old)
	if err := os.WriteFile(file, raw, 0600); err != nil {
		t.Fatal(err)
	}
	plan := changeGrant(t, s, fileChange{})
	if len(plan.Folders) != 2 || plan.find(a).Mode != shareWrite || plan.find(b).Mode != shareWrite {
		t.Fatal(plan)
	}
	if after, err := os.ReadFile(file); err != nil || !bytes.Equal(raw, after) {
		t.Fatal("view rewrote legacy grants")
	}
	plan = changeGrant(t, s, fileChange{Action: "add", Path: c})
	if f := plan.find(c); f == nil || f.Project || f.Mode != shareRead {
		t.Fatal(plan)
	}
	if _, err := s.projectWorkspace(c); err == nil {
		t.Fatal("ordinary directory became a project")
	}
	if _, err := s.fileAccess(c, false); err == nil {
		t.Fatal("project flow could override ordinary grant")
	}
	if read, err := s.fileAccess(c, true); err != nil || !read {
		t.Fatal(read, err)
	}
	changeGrant(t, s, fileChange{Action: "mode", Path: b, Mode: shareOff})
	if err := s.ensureProjectShare(b); !errors.Is(err, errShareDisabled) {
		t.Fatal(err)
	}
	if dirs, err := s.projectAdditionalDirectories(a); err != nil || len(dirs) != 0 {
		t.Fatal(dirs, err)
	}
	changeGrant(t, s, fileChange{Action: "mode", Path: a, Mode: shareRead})
	changeGrant(t, s, fileChange{Action: "pause"})
	for _, p := range []string{a, b, c} {
		if _, err := s.fileAccess(p, p == c); !errors.Is(err, errShareDisabled) {
			t.Fatal(p, err)
		}
	}
	reload := testServerAtProfile(t, s.profile)
	if !changeGrant(t, reload, fileChange{}).Paused {
		t.Fatal("pause lost after restart")
	}
	plan = changeGrant(t, reload, fileChange{Action: "resume"})
	if plan.find(a).Mode != shareRead || plan.find(b).Mode != shareOff || plan.find(c).Mode != shareRead {
		t.Fatal(plan)
	}
	if got, err := reload.projectGroups(); err != nil || !reflect.DeepEqual(got, groups) {
		t.Fatal(got, err)
	}
	changeGrant(t, reload, fileChange{Action: "mode", Path: c, Mode: shareWrite})
	doc := filepath.Join(c, "keep.txt")
	if err := os.WriteFile(doc, []byte("keep"), 0600); err != nil {
		t.Fatal(err)
	}
	plan = changeGrant(t, reload, fileChange{Action: "remove", Path: c})
	if data, err := os.ReadFile(doc); err != nil || string(data) != "keep" || plan.find(c) != nil {
		t.Fatal(plan, err)
	}
}

func TestFileShareRejectInvalidAndOverlappingGrants(t *testing.T) {
	s := testServer(t)
	if w := request(s, "GET", "/api/projects/shares", s.origin, "", true); w.Code != 403 {
		t.Fatalf("untrusted %d", w.Code)
	}
	parent := shareTestDir(t, s)
	project := filepath.Join(parent, "project")
	child := filepath.Join(project, "child")
	if err := os.MkdirAll(child, 0700); err != nil {
		t.Fatal(err)
	}
	s.preferences.Workspace = project
	for _, c := range []fileChange{
		{Action: "add", Path: parent}, {Action: "add", Path: child}, {Action: "add", Path: project},
		{Action: "add", Path: s.profile}, {Action: "add", Path: "."}, {Action: "add", Path: shareTestDir(t, s), Temporary: true},
		{Action: "remove", Path: project}, {Action: "mode", Path: project, Mode: "unknown"},
	} {
		if err := s.changeFileShare(context.Background(), c, false); err == nil {
			t.Fatal("accepted", c)
		}
	}
	if _, err := os.Stat(filepath.Join(s.profile, "projects.json")); !os.IsNotExist(err) {
		t.Fatal("unexpected write", err)
	}
	if _, err := s.fileAccess(child, false); err == nil {
		t.Fatal("nested project would bypass permissions")
	}
	changeGrant(t, s, fileChange{Action: "mode", Path: project, Mode: shareOff})
	s.preferences.Workspace = ""
	if p, err := s.filePlan(); err != nil || p.find(project) == nil || p.find(project).Mode != shareOff {
		t.Fatal("legacy selection was lost", p, err)
	}
}

func TestFileShareLegacyOverlapCanBeRestricted(t *testing.T) {
	s := testServer(t)
	parent := shareTestDir(t, s)
	child := filepath.Join(parent, "child")
	if err := os.Mkdir(child, 0700); err != nil {
		t.Fatal(err)
	}
	if err := writePrivate(filepath.Join(s.profile, "projects.json"), sharedProjects{Paths: []string{parent, child}}); err != nil {
		t.Fatal(err)
	}
	change := func(path, mode string) error {
		return s.changeFileShare(t.Context(), fileChange{Action: "mode", Path: path, Mode: mode}, false)
	}
	if change(child, shareOff) == nil {
		t.Fatal("cannot promise revocation under a writable parent")
	}
	if err := change(parent, shareOff); err != nil {
		t.Fatal(err)
	}
	if _, err := s.fileAccess(parent, false); !errors.Is(err, errShareDisabled) {
		t.Fatal(err)
	}
	if ro, err := s.fileAccess(child, false); err != nil || ro {
		t.Fatal("lost independent grant", err)
	}
	if err := change(child, shareRead); err != nil {
		t.Fatal(err)
	}
	if change(parent, shareWrite) == nil {
		t.Fatal("reintroduced parent overlap")
	}
	s.projectShares = map[string]*projectShare{parent: {}}
	if change(child, shareOff) == nil {
		t.Fatal("active parent transport still exposes the child")
	}
	delete(s.projectShares, parent)
	if err := change(child, shareOff); err != nil {
		t.Fatal(err)
	}
}

func TestFileShareTemporaryGrantExpiresAndCannotBePersisted(t *testing.T) {
	s := testServer(t)
	path := shareTestDir(t, s)
	ctx := context.Background()
	// Simulate a connection failure after authorization without starting a VM.
	s.closing = true
	if err := s.changeFileShare(ctx, fileChange{Action: "add", Path: path, Temporary: true}, true); err != nil {
		t.Fatal(err)
	}
	s.closing = false
	if p, err := s.filePlan(); err != nil || p.find(path) == nil || !p.find(path).Temporary {
		t.Fatal(p, err)
	}
	changeGrant(t, s, fileChange{Action: "add", Path: shareTestDir(t, s)})
	if saved, err := s.readSharedProjects(); err != nil || len(saved.Folders) != 1 || saved.Folders[0].Path == path {
		t.Fatal(saved, err)
	}
	s.closeProjectShares()
	if p, err := s.filePlan(); err != nil || p.find(path) != nil || len(p.Folders) != 1 {
		t.Fatal(p, err)
	}
	if _, err := s.fileAccess(path, true); err == nil {
		t.Fatal("expired path reconnected")
	}
}

func TestFileShareDisconnectBeforeRevocation(t *testing.T) {
	s := testServer(t)
	dir := shareTestDir(t, s)
	changeGrant(t, s, fileChange{Action: "add", Path: dir, Mode: shareWrite})
	detached := false
	s.projectShares = map[string]*projectShare{dir: {detach: func() { detached = true }}}
	changeGrant(t, s, fileChange{Action: "mode", Path: dir, Mode: shareRead})
	if !detached || s.projectShares[dir] != nil {
		t.Fatal("old writer still attached")
	}
	if ro, err := s.fileAccess(dir, true); err != nil || !ro {
		t.Fatal(ro, err)
	}
}
