package delta

import (
	"crypto/sha256"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// TestArchivedCCBoxBytes reads two public manual preview packages as inert
// data. This exercises the real packaging layout without enabling automatic
// updates, invoking an installer or needing a signed release environment.
func TestArchivedCCBoxBytes(t *testing.T) {
	dir := os.Getenv("CCBOX_DELTA_FIXTURE_DIR")
	if dir == "" {
		t.Skip("set CCBOX_DELTA_FIXTURE_DIR to the directory with both archived packages")
	}
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	verify := func(f *os.File, size int64, digest string) [32]byte {
		t.Helper()
		_, err := f.Seek(0, io.SeekStart)
		check(err)
		hash := sha256.New()
		n, err := io.Copy(hash, io.LimitReader(f, size+1))
		check(err)
		if n != size || fmt.Sprintf("%x", hash.Sum(nil)) != digest {
			t.Fatal("unexpected archive size or SHA-256")
		}
		return [32]byte(hash.Sum(nil))
	}
	open := func(version string) *os.File {
		t.Helper()
		path := filepath.Join(dir, "CCBox-"+version+"-windows-amd64-setup.exe")
		info, err := os.Lstat(path)
		check(err)
		if !info.Mode().IsRegular() {
			t.Fatal("expected a regular archive")
		}
		f, err := os.Open(path)
		check(err)
		t.Cleanup(func() { f.Close() })
		return f
	}
	// Pinned from www/src/data/release.json at CCBox 507f980.
	const before, after = 493062539, 493102880
	const targetHash = "a7c1be7cd66740decb16cd00fd8b332afef81d1a1d064f61a76331b97306e8a1"
	base, target := open("1.2.6"), open("1.2.7")
	verify(base, before, "0d2f0bec09a44aac4f13bf503c0dfd5bd4ab0809167f3f15138698e0f5b28444")
	want := verify(target, after, targetHash)
	scratch := t.TempDir()
	patch, err := os.Create(filepath.Join(scratch, "candidate.delta"))
	check(err)
	defer patch.Close()
	start := time.Now()
	check(Build(base, target, patch))
	check(patch.Sync())
	length, err := patch.Seek(0, io.SeekCurrent)
	check(err)
	t.Logf("base=%d target=%d delta=%d saved=%.2f%% eligibleBySize=%v clientPayloadPeak=%d build=%s", before, after, length, 100-100*float64(length)/after, length <= after*4/5, before+after+length, time.Since(start))
	for i := range 3 {
		_, err = patch.Seek(0, io.SeekStart)
		check(err)
		out, err := os.Create(filepath.Join(scratch, "reconstructed.bin"))
		check(err)
		func() {
			defer out.Close()
			start = time.Now()
			check(Apply(t.Context(), base, patch, out, after, want))
			check(out.Sync())
			elapsed := time.Since(start)
			verify(out, after, targetHash)
			t.Logf("run=%d applyAndSync=%s verified=true", i+1, elapsed)
		}()
	}
}
