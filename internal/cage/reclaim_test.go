package cage

import (
	"strings"
	"testing"
	"time"
)

func TestIncompleteSwapNeverShrinks(t *testing.T) {
	s, err := parseResources([]byte("MemTotal: 8126464\nMemAvailable: 7000000\nSwapTotal: 1000\nSwapFree: 500\noom_kill 3\nsome avg10=0.0\nboot 12345678-1234-1234-1234-123456789012\n"))
	if err != nil {
		t.Fatal(err)
	}
	p := memoryPolicy{maximum: 8 << 30, target: 8 << 30, idleSince: time.Now().Add(-time.Minute)}
	if got := p.next(time.Now(), s, false); got != p.target {
		t.Errorf("unverified swap shrank to %d", got)
	}
}

func TestMemoryBudgetZramAndAppleVZ(t *testing.T) {
	const gib = 1 << 30
	sample := ResourceSample{Total: 7 * gib, Available: 5 * gib, SwapTotal: 2 * gib, SwapFree: gib, zramUsed: gib}
	if got := sample.memoryBudget(8 * gib); got != 4*gib+256<<20 {
		t.Fatalf("wrong reservation or double-counted zram: %d", got)
	}
	for _, tc := range []struct {
		vm, arch string
		observe  bool
	}{{"vz", "arm64", true}, {"vz", "amd64", false}, {"qemu", "arm64", false}} {
		p := newMemoryPolicy(8*gib, tc.vm, tc.arch)
		p.idleSince = time.Now().Add(-time.Minute)
		if (p.next(time.Now(), sample, false) == p.maximum) != tc.observe {
			t.Errorf("incorrect policy %+v", tc)
		}
	}
}

func TestMixedSwapObservation(t *testing.T) {
	const base = "MemTotal: 8000000\nMemAvailable: 7000000\nSwapTotal: 2000\nSwapFree: 500\noom_kill 0\nballoon_inflate 0\nballoon_deflate 0\npage_size 4096\nsome avg10=0.02\nboot 12345678-1234-1234-1234-123456789012\n"
	for _, tc := range []struct {
		line       string
		zram       uint64
		incomplete bool
	}{
		{"swap_usage 1500 750", 750 << 10, false}, {"swap_usage 1500 0", 0, false}, {"swap_usage 1400 750", 0, true}, {"swap_usage 1500 1600", 0, true},
	} {
		s, err := parseResources([]byte(base + tc.line))
		if err != nil || s.reclaimIncomplete != tc.incomplete || s.zramUsed != tc.zram {
			t.Fatalf("%s: %+v %v", tc.line, s, err)
		}
	}
}

func TestMissingMemoryCountersBlockReclaim(t *testing.T) {
	const data = "MemTotal: 8000000\nMemAvailable: 6000000\nSwapTotal: 0\nSwapFree: 0\noom_kill 0\nballoon_inflate 0\nballoon_deflate 0\npage_size 4096\nsome avg10=0.0\nboot 12345678-1234-1234-1234-123456789012\n"
	for _, line := range []string{"balloon_inflate 0", "balloon_deflate 0", "page_size 4096", "some avg10=0.0"} {
		s, err := parseResources([]byte(strings.Replace(data, line, "", 1)))
		if err == nil && !s.reclaimIncomplete {
			t.Errorf("missing %s was treated as zero", line)
		}
	}
}
func TestBudgetCanRestoreHeadroomAfterBalloon(t *testing.T) {
	p := memoryPolicy{maximum: 8 << 30, target: 4 << 30}
	sample := ResourceSample{Total: 3840 << 20, Available: 768 << 20, Balloon: 4 << 30}
	if got := p.next(time.Now(), sample, false); got <= p.target {
		t.Fatalf("cannot restore headroom: %d", got)
	}
}
