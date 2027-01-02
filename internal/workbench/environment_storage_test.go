package workbench

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/sylvinus/agent-vm/internal/cage"
	"github.com/sylvinus/agent-vm/internal/vm"
)

func TestStorageFirstSelectionAndMigrationThroughWorkbench(t *testing.T) {
	s := testServer(t)
	const endpoint = "/api/environment/storage"
	query := func() cage.StorageLocation {
		t.Helper()
		r := request(s, "GET", endpoint, s.origin, "", true)
		var loc struct {
			cage.StorageLocation
			FreeGiB      *int `json:"free_gib"`
			DiskLimitGiB int  `json:"disk_limit_gib"`
		}
		if r.Code != 200 || json.Unmarshal(r.Body.Bytes(), &loc) != nil {
			t.Fatalf("%d %s", r.Code, r.Body.String())
		}
		if loc.HasEnvironment {
			if loc.FreeGiB != nil || loc.DiskLimitGiB != 0 {
				t.Fatal("setup estimates should not be offered for an existing disk")
			}
		} else if loc.DiskLimitGiB != cage.DefaultDiskGiB || (loc.FreeGiB != nil && *loc.FreeGiB < 0) {
			t.Fatalf("invalid new environment disk estimates: %s", r.Body.String())
		}
		return loc.StorageLocation
	}
	previous := query()
	if previous.HasEnvironment {
		t.Fatal("fresh profile reported an environment")
	}
	target := filepath.Join(t.TempDir(), "CCBox 空间")
	write := func(target string, prior cage.StorageLocation) Job {
		t.Helper()
		body, _ := json.Marshal(map[string]any{"directory": target, "previous": prior.Directory, "migrate": prior.HasEnvironment})
		r := request(s, "POST", endpoint, s.origin, string(body), true)
		if r.Code != http.StatusOK {
			t.Fatal(r.Code, r.Body.String())
		}
		return awaitJobIdle(t, &s.jobs)
	}
	if job := write(target, previous); job.Error != "" {
		t.Fatal(job)
	}
	location := query()
	real, err := filepath.EvalSymlinks(target)
	if err != nil || location.Directory != real || !location.Custom {
		t.Fatal(location, real, err)
	}
	for _, path := range []string{target, filepath.Dir(target), filepath.Join(target, "state")} {
		if _, err := validateWorkspace(path, s.profile); err == nil {
			t.Fatal("environment storage exposed as project", path)
		}
	}
	project := t.TempDir()
	if err := s.rememberSharedProject(project); err != nil {
		t.Fatal(err)
	}
	if job := write(filepath.Join(project, "private-disks"), location); job.Error == "" {
		t.Fatal("saved project accepted as environment storage")
	}
	staleTarget := filepath.Join(t.TempDir(), "old-window")
	if job := write(staleTarget, previous); job.Error == "" {
		t.Fatal("stale window redirected the active environment", job)
	}
	if _, err := os.Stat(staleTarget); !os.IsNotExist(err) {
		t.Fatal("stale request created a destination", err)
	}
	// A disk added between showing the form and submitting it must now require
	// the migration confirmation. Exercise the subsequent cold move through
	// the same authenticated HTTP operation used by the settings page.
	relativeDisk := filepath.Join("state", "lima", "fixture", "diffdisk")
	if err := os.MkdirAll(filepath.Dir(filepath.Join(target, relativeDisk)), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(target, relativeDisk), []byte("isolated VM disk"), 0600); err != nil {
		t.Fatal(err)
	}
	second := filepath.Join(t.TempDir(), "CCBox 环境")
	if job := write(second, location); job.Error == "" {
		t.Fatal("unconfirmed migration was accepted")
	}
	from := query()
	if !from.HasEnvironment {
		t.Fatal("disk was not discovered")
	}
	if job := write(second, from); job.Error != "" {
		t.Fatal(job)
	}
	moved := query()
	if !moved.HasEnvironment || moved.Backup != from.Directory {
		t.Fatal(moved)
	}
	for _, root := range []string{moved.Backup, moved.Directory} {
		data, err := os.ReadFile(filepath.Join(root, relativeDisk))
		if err != nil || string(data) != "isolated VM disk" {
			t.Fatal(root, err)
		}
	}
}

func TestStorageChangeIsLocalAndRequiresUnlockedSession(t *testing.T) {
	s := testServer(t)
	const endpoint = "/api/environment/storage"
	s.remote = newRemoteGateway(s.profile)
	defer s.remote.manager.Close()
	s.remote.setRemote(true)
	if r := request(s, "POST", endpoint, s.origin, "{}", true); r.Code != http.StatusForbidden {
		t.Fatal("remote connection routed a storage request", r.Code)
	}
	s.remote.setRemote(false)
	s.account.lock()
	if r := request(s, "POST", endpoint, s.origin, "{}", true); r.Code != http.StatusLocked {
		t.Fatal("locked user could change storage", r.Code)
	}
}

func TestStorageReinstallWithDeletedBoxData(t *testing.T) {
	for _, residue := range []string{"absent", "empty folder", "empty state"} {
		t.Run(residue, func(t *testing.T) {
			s := testServer(t)
			root, err := filepath.EvalSymlinks(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			app := filepath.Join(root, "CCBox")
			old := filepath.Join(app, "BoxData")
			// Reinstalling in place points the packaged default at the old
			// path. This is a fixture only. No launcher or installer runs.
			if runtime.GOOS == "windows" {
				s.exe = filepath.Join(app, "resources", "cage.exe")
				if err := os.MkdirAll(filepath.Dir(s.exe), 0700); err != nil {
					t.Fatal(err)
				}
				for path, content := range map[string]string{
					s.exe: "", filepath.Join(app, "CCBox.exe"): "",
					filepath.Join(app, "ccBox.install-id"): "org.ccbox.desktop",
				} {
					if err := os.WriteFile(path, []byte(content), 0600); err != nil {
						t.Fatal(err)
					}
				}
				if cage.InitialStorageDirectory(s.exe) != old {
					t.Fatal("invalid packaged storage fixture")
				}
			}
			fresh, err := cage.GetStorageLocation(s.profile)
			if err != nil {
				t.Fatal(err)
			}
			original, err := cage.MoveStorage(t.Context(), s.profile, old, fresh, nil)
			if err != nil {
				t.Fatal(err)
			}
			if err := writePrivate(filepath.Join(s.profile, "initialization.json"), initializationRecord{Version: 1, Completed: true}); err != nil {
				t.Fatal(err)
			}
			oldIndex := aiIndex{Version: 1, Revision: 1, Disk: aiA, Profiles: []aiProfile{{ID: aiB, Provider: "codex", Label: "old"}}, Defaults: map[string]string{}}
			if err := writePrivate(filepath.Join(s.profile, aiProfileFile), oldIndex); err != nil {
				t.Fatal(err)
			}
			away := old + "-away"
			if err := os.Rename(old, away); err != nil {
				t.Fatal(err)
			}
			initial := initializationRequest(s, "", true)
			var view initializationView
			if initial.Code != 200 || json.Unmarshal(initial.Body.Bytes(), &view) != nil || !view.StorageMissing {
				t.Fatalf("missing setup gate: %s", initial.Body)
			}
			if loc := view.StorageLocation; loc == nil || !loc.Missing || loc.Directory != original.Directory || loc.SuggestedDirectory != "" {
				t.Errorf("desktop lost the initial missing-path snapshot: %s", initial.Body)
			}
			if public := initializationRequest(s, "", false); public.Code != 200 || strings.Contains(public.Body.String(), "storage_location") {
				t.Fatalf("exposed local storage details: %s", public.Body)
			}
			// Between the setup gate and the storage request, the old path
			// may reappear as an empty shell, without its disk or identity.
			if residue != "absent" {
				dir := old
				if residue == "empty state" {
					dir = filepath.Join(dir, "state")
				}
				if err := os.MkdirAll(dir, 0700); err != nil {
					t.Fatal(err)
				}
			}
			var reopened initializationView
			if r := initializationRequest(s, "", true); r.Code != 200 || json.Unmarshal(r.Body.Bytes(), &reopened) != nil || !reopened.StorageMissing || reopened.StorageLocation == nil {
				t.Fatalf("reopened without the recovery form: %s", r.Body)
			}
			const endpoint = "/api/environment/storage"
			for range 2 {
				r := request(s, "GET", endpoint, s.origin, "", true)
				var loc cage.StorageLocation
				if r.Code != 200 || json.Unmarshal(r.Body.Bytes(), &loc) != nil || !loc.Missing || loc.Directory != original.Directory {
					t.Fatalf("cannot select replacement: %d %s", r.Code, r.Body)
				}
			}
			replacement := filepath.Join(root, "new")
			body, _ := json.Marshal(map[string]any{"directory": replacement, "previous": original.Directory, "missing": true})
			if r := request(s, "POST", endpoint, s.origin, string(body), true); r.Code != 200 {
				t.Fatal(r.Code, r.Body)
			}
			if job := awaitJobIdle(t, &s.jobs); job.Error != "" {
				t.Fatal(job.Error)
			}
			next, err := cage.GetStorageLocation(s.profile)
			if err != nil || next.Backup != original.Directory || next.HasEnvironment || next.Missing || next.Directory != replacement || !next.ReplacedMissing {
				t.Fatalf("replacement %+v, %v", next, err)
			}
			idx, e := loadAIIndex(s.profile)
			if e != nil || len(idx.Profiles) != 0 || idx.Disk != "" {
				t.Fatalf("old AI binding after replacement: %+v %v", idx, e)
			}
			backups, _ := filepath.Glob(filepath.Join(s.profile, "client-profiles-backup-*.json"))
			if len(backups) != 1 {
				t.Fatal("missing previous index")
			}
			data, e := os.ReadFile(backups[0])
			var archived aiIndex
			if e != nil || json.Unmarshal(data, &archived) != nil || archived.Disk != aiA || archived.find(aiB) == nil {
				t.Fatal("old profile not preserved")
			}
			for _, provider := range []string{"codex", "antigravity", "grok"} {
				if e = idx.apply("", aiMutation{Revision: &idx.Revision, Provider: provider, Label: "new"}, ""); e != nil {
					t.Fatal(e)
				}
			}
			if e = s.reserveAIDisk(&idx); e != nil || !idx.Binding || idx.Disk == aiA {
				t.Fatal("new disk could not be reserved", e)
			}
			after := initializationRequest(s, "", true)
			var state initializationView
			if after.Code != 200 || json.Unmarshal(after.Body.Bytes(), &state) != nil || state.StorageMissing || state.Prepared || state.Started || state.Required != (vm.LiteInstaller() || vm.FullInstaller()) {
				t.Fatalf("stale completion after replacement: %s", after.Body)
			}
			if _, err := os.Lstat(filepath.Join(old, ".cage-storage-id")); !os.IsNotExist(err) {
				t.Fatal("reclaimed old storage")
			}
		})
	}
}

func TestStorageReinstallWithMissingAppFolder(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Windows installation folders")
	}
	for _, name := range []string{"CageData", "BoxData", "Custom"} {
		t.Run(name, func(t *testing.T) {
			s := testServer(t)
			root := t.TempDir()
			app := filepath.Join(root, "ccBox")
			if err := os.Mkdir(app, 0700); err != nil {
				t.Fatal(err)
			}
			fresh, err := cage.GetStorageLocation(s.profile)
			if err != nil {
				t.Fatal(err)
			}
			original, err := cage.MoveStorage(t.Context(), s.profile, filepath.Join(app, name), fresh, nil)
			if err != nil {
				t.Fatal(err)
			}
			if err := writePrivate(filepath.Join(s.profile, "initialization.json"), initializationRecord{Version: 1, Completed: true}); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(app, name, "state", ".agent-vm-base-version"), []byte("retained"), 0600); err != nil {
				t.Fatal(err)
			}
			expectSetup := false
			missing := func() bool {
				r := request(s, "GET", "/api/environment/initialization", s.origin, "", true)
				var state initializationView
				if r.Code != 200 || json.Unmarshal(r.Body.Bytes(), &state) != nil || state.Required != expectSetup || !state.Tracked {
					t.Fatalf("unexpected state %d %s", r.Code, r.Body.String())
				}
				return state.StorageMissing
			}
			if missing() {
				t.Fatal("existing environment should not reopen setup")
			}
			if err := os.Rename(app, app+"-away"); err != nil {
				t.Fatal(err)
			}
			if name == "Custom" {
				if missing() {
					t.Fatal("detached custom parent must not be treated as an uninstall")
				}
				return
			}
			if !missing() {
				t.Fatal("reinstall did not request a storage choice")
			}
			r := request(s, "GET", "/api/environment/storage", s.origin, "", true)
			var loc cage.StorageLocation
			if r.Code != 200 || json.Unmarshal(r.Body.Bytes(), &loc) != nil || !loc.Missing || loc.Directory != original.Directory {
				t.Fatalf("missing storage response %d %s", r.Code, r.Body.String())
			}
			dest := filepath.Join(root, "New Location")
			apply := func(ack bool) Job {
				body, _ := json.Marshal(map[string]any{"directory": dest, "previous": loc.Directory, "missing": ack})
				r := request(s, "POST", "/api/environment/storage", s.origin, string(body), true)
				if r.Code != 200 {
					t.Fatal(r.Code, r.Body.String())
				}
				return awaitJobIdle(t, &s.jobs)
			}
			if job := apply(false); job.Error == "" {
				t.Fatal("missing confirmation")
			}
			if err := os.Rename(app+"-away", app); err != nil {
				t.Fatal(err)
			}
			if missing() || apply(true).Error == "" {
				t.Fatal("reconnected environment must win over a stale choice")
			}
			if err := os.Rename(app, app+"-away"); err != nil {
				t.Fatal(err)
			}
			if job := apply(true); job.Error != "" {
				t.Fatal(job.Error)
			}
			expectSetup = vm.LiteInstaller() || vm.FullInstaller()
			next, err := cage.GetStorageLocation(s.profile)
			if err != nil || next.Backup != loc.Directory || next.HasEnvironment || missing() {
				t.Fatalf("bad replacement %+v, %v", next, err)
			}
			if _, err := os.Stat(filepath.Join(app+"-away", name, ".cage-storage-id")); err != nil {
				t.Fatal(err)
			}
		})
	}
}
