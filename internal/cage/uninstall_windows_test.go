package cage

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/lima-vm/lima/v2/pkg/limatype/filenames"
	"github.com/sylvinus/agent-vm/internal/hostimage"
)

func TestStorageDebianRemoval(t *testing.T) {
	for _, mode := range []string{"keep", "remove", "custom", "bad-id", "pending", "busy", "locked-base", "other-vm", "linked", "missing-disk", "changed"} {
		t.Run(mode, func(t *testing.T) {
			profile := t.TempDir()
			state := storageAnchor(profile)
			write := func(path string) {
				t.Helper()
				if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, []byte("fixture"), 0600); err != nil {
					t.Fatal(err)
				}
			}
			if mode == "custom" || mode == "bad-id" {
				dir := t.TempDir()
				state = filepath.Join(dir, "state")
				if err := os.Mkdir(state, 0700); err != nil {
					t.Fatal(err)
				}
				id := "0123456789abcdef0123456789abcdef"
				if err := claimStorageTarget(dir, id); err != nil {
					t.Fatal(err)
				}
				if mode == "bad-id" {
					id = "1123456789abcdef0123456789abcdef"
				}
				if err := writeStorageJSON(filepath.Join(profile, locationFile), storageRecord{Directory: dir, ID: id}); err != nil {
					t.Fatal(err)
				}
				if err := linkStorage(storageAnchor(profile), state); err != nil {
					t.Fatal(err)
				}
			}
			name := InstanceName(profile, EnvironmentDir(profile))
			vm := filepath.Join(state, "lima", name)
			disk := filepath.Join(vm, filenames.Disk)
			base := filepath.Join(state, "lima", "base")
			keep := []string{filepath.Join(profile, "workbench.json"), filepath.Join(profile, "proxy", "sources.json"), filepath.Join(state, "personal.txt"), filepath.Join(state, "archives", "backup"), filepath.Join(t.TempDir(), "project.txt")}
			cache := filepath.Join(state, "guest-media", "debian-13")
			plan := hostimage.Plan{Host: hostimage.Identity{System: "debian-13", Version: "13", Arch: "amd64"}, Version: "13", Format: "qcow2", Digest: "sha256:" + strings.Repeat("a", 64)}
			plan.Path = plan.CachedPath(cache)
			write(plan.Path)
			if err := hostimage.Save(cache, plan); err != nil {
				t.Fatal(err)
			}
			keep = append(keep, filepath.Join(cache, "personal.txt"))
			for _, file := range keep {
				write(file)
			}
			write(filepath.Join(profile, "initialization.json"))
			write(filepath.Join(profile, "guest-profile.json"))
			write(filepath.Join(state, ".agent-vm-base-version"))
			write(filepath.Join(vm, filenames.LimaYAML))
			if mode != "missing-disk" {
				write(disk)
			}
			write(filepath.Join(base, filenames.LimaYAML))
			write(filepath.Join(base, filenames.Disk))
			switch mode {
			case "pending":
				write(filepath.Join(profile, pendingFile))
			case "busy":
				lease, err := openStorageLock(profile, false)
				if err != nil {
					t.Fatal(err)
				}
				defer lease.Close()
			case "locked-base":
				f, err := os.Open(filepath.Join(base, filenames.Disk))
				if err != nil {
					t.Fatal(err)
				}
				defer f.Close()
			case "other-vm":
				write(filepath.Join(state, "lima", "different", filenames.Disk))
			case "linked":
				if err := linkStorage(filepath.Join(vm, "link"), filepath.Dir(keep[4])); err != nil {
					t.Fatal(err)
				}
			}
			prompts := 0
			err := removeDebian(profile, func(dir string) bool {
				prompts++
				if !sameStoragePath(dir, state) {
					t.Fatalf("wrong path %s", dir)
				}
				if mode == "changed" {
					write(filepath.Join(state, "lima", "other", filenames.Disk))
				}
				return mode != "keep"
			})
			removed := mode == "remove" || mode == "custom"
			if (err == nil) != removed {
				t.Fatalf("removal result %v", err)
			}
			if (removed || mode == "keep" || mode == "changed") != (prompts == 1) {
				t.Fatalf("unexpected confirmation count %d", prompts)
			}
			if mode == "keep" && !errors.Is(err, ErrRemovalCancelled) {
				t.Fatal(err)
			}
			for _, path := range []string{vm, base, plan.Path, filepath.Join(state, ".agent-vm-base-version"), filepath.Join(profile, "initialization.json"), filepath.Join(profile, "guest-profile.json")} {
				if _, err := os.Stat(path); os.IsNotExist(err) != removed {
					t.Errorf("%s: %v", path, err)
				}
			}
			for _, file := range keep {
				if b, err := os.ReadFile(file); err != nil || string(b) != "fixture" {
					t.Fatal("lost unrelated data", file, err)
				}
			}
			if removed {
				if loc, err := GetStorageLocation(profile); err != nil || loc.HasEnvironment {
					t.Fatal(loc, err)
				}
			}
		})
	}
}
