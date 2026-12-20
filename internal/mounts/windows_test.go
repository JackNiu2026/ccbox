package mounts

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/sylvinus/agent-vm/internal/paths"
)

// C:/ is relative on Unix. On native Windows all writes must stay under
// the test directory, even when running as administrator.
func windowsFixture(t *testing.T) func(string) string {
	t.Helper()
	old := paths.Windows
	paths.Windows = func() bool { return true }
	t.Cleanup(func() { paths.Windows = old })
	dir := t.TempDir()
	t.Chdir(dir)
	if runtime.GOOS != "windows" {
		return func(s string) string { return s }
	}
	root := filepath.ToSlash(dir) + "/"
	guest := "/" + strings.ToLower(root[:1]) + root[2:]
	return strings.NewReplacer("C:/", root, `C:\`, dir+`\`, "/c/", guest).Replace
}

func fixtureFile(t *testing.T, name, data string) {
	t.Helper()
	if err := os.WriteFile(name, []byte(data), 0644); err != nil {
		t.Fatal(err)
	}
}

// A repository's own folder is found up to the drive, the drive's root
// excepted, as "/" is elsewhere.
func TestWindowsGitDirShare(t *testing.T) {
	p := windowsFixture(t)
	dirs := []string{"C:/proj", "C:/bare/objects", "C:/bare/refs", "C:/bare/sub"}
	// Only Unix can safely simulate a bare repository at the drive root.
	if runtime.GOOS != "windows" {
		dirs = append(dirs, "C:/objects", "C:/refs")
	}
	for _, d := range dirs {
		if err := os.MkdirAll(p(d), 0755); err != nil {
			t.Fatal(err)
		}
	}
	if runtime.GOOS != "windows" {
		fixtureFile(t, "C:/HEAD", "")
	}
	fixtureFile(t, p("C:/bare/HEAD"), "")
	if why, bad := GitDirShare(paths.Root(p("C:/proj"))); bad {
		t.Errorf("drive root: %s", why)
	}
	if why, bad := GitDirShare(p("C:/proj")); bad {
		t.Errorf("the root taken for a repository: %s", why)
	}
	if why, bad := GitDirShare(p("C:/bare/sub")); !bad || !strings.Contains(why, p("(C:/bare)")) {
		t.Errorf("inside a bare repository: %q %v", why, bad)
	}
}

// Check both Windows and Git Bash spellings on any host.
func TestWindowsVolumes(t *testing.T) {
	p := windowsFixture(t)
	for _, d := range []string{"C:/Users/me/proj", "C:/data", "C:/data2", "C:/data3", "C:/data4", "C:/data5", "C:/data6", "C:/st"} {
		if err := os.MkdirAll(p(d), 0755); err != nil {
			t.Fatal(err)
		}
	}
	fixtureFile(t, p("C:/f.txt"), "x")

	if got := hideDrives(`C:/data:/mnt/d:rw:C:/work/*`); got != "C"+driveColon+"/data:/mnt/d:rw:C"+driveColon+"/work/*" {
		t.Errorf("hideDrives: %q", got)
	}
	if got := hideDrives(`C:\data:x`); got != "C"+driveColon+`\data:x` {
		t.Errorf(`hideDrives(C:\data): %q`, got)
	}

	vols := strings.Join([]string{
		"C:/data",                              // its own path in the VM: /c/data
		`C:\data2:/mnt/d2:rw`,                  // backslashes
		"/c/data3",                             // 0.2's Git Bash spelling
		"C:/data4:sub:ro:C:/Users/me/*",        // a filter with a drive, matched
		"C:/data5:/mnt/x:ro:C:/other/*",        // not matched
		"C:/data6:/mnt/d6:ro:/c/Users/me/proj", // 0.2's filter spelling, matched
		"C:/data6:C:/x",                        // a destination with a drive: refused
		"C:/f.txt",                             // a single file, bound at /c/f.txt
		"C:/Users",                             // at /c/Users: over the project, refused
	}, "\n") + "\n"
	fixtureFile(t, "vols", p(vols))
	var warn bytes.Buffer
	es := Entries("vols", p("C:/Users/me/proj"), p("C:/Users/me"), nil, &warn)
	var got []string
	for _, e := range es {
		got = append(got, e.Src+">"+e.Dst+">"+e.Mode)
	}
	want := p("C:/data>>ro C:/data2>/mnt/d2>rw C:/data3>>ro C:/data4>sub>ro C:/data6>/mnt/d6>ro C:/f.txt>>ro")
	if strings.Join(got, " ") != want {
		t.Errorf("entries:\n got  %s\n want %s\n%s", strings.Join(got, " "), want, warn.String())
	}
	if !strings.Contains(warn.String(), p("'C:/data6:C:/x'")) || !strings.Contains(warn.String(), p("'C:/Users' (from ~/.agent-vm/volumes) would be mounted at /c/Users, which covers the project")) ||
		strings.Count(warn.String(), "Warning") != 2 {
		t.Errorf("warnings: %s", warn.String())
	}

	ms, files := Build(Shares{VM: "v", Dir: p("C:/Users/me/proj"), Writable: true, Entries: es, StateDir: p("C:/st"), Warn: &warn})
	if len(ms) == 0 {
		t.Fatalf("no mounts: %s", warn.String())
	}
	var mounts []string
	for _, m := range ms[:len(ms)-1] {
		mounts = append(mounts, m.Location+">"+m.MountPoint)
	}
	if want := p("C:/Users/me/proj>/c/Users/me/proj C:/data>/c/data C:/data2>/mnt/d2 C:/data3>/c/data3 C:/data4>/c/Users/me/proj/sub C:/data6>/mnt/d6"); strings.Join(mounts, " ") != want {
		t.Errorf("mounts:\n got  %s\n want %s", strings.Join(mounts, " "), want)
	}
	if len(files) != 1 || files[0].BindDst != p("/c/f.txt") || !strings.HasPrefix(files[0].Staging, p("C:/st/file-mounts/v/")) || ms[len(ms)-1].MountPoint != "/tmp/.agent-vm-file-mounts/0" {
		t.Errorf("single file: %+v %+v", files, ms[len(ms)-1])
	}
}
