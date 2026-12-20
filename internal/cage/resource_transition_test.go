package cage

import (
	"fmt"
	"testing"
	"time"
)

func TestZeroSwapTotalRejectsInconsistentUsage(t *testing.T) {
	for _, usage := range []int{0, 1048576} {
		data := fmt.Sprintf("MemTotal: 8388608\nMemAvailable: 4194304\nSwapTotal: 0\nSwapFree: 0\noom_kill 0\nballoon_inflate 0\nballoon_deflate 0\npage_size 4096\nsome avg10=0.00\nboot 12345678-1234-1234-1234-123456789012\nswap_usage %d %d\n", usage, usage)
		sample, err := parseResources([]byte(data))
		if err != nil {
			t.Fatal(err)
		}
		p := newMemoryPolicy(8<<30, "qemu", "amd64")
		p.idleSince = time.Now().Add(-5 * time.Minute)
		target := p.next(time.Now(), sample, false)
		t.Logf("swapTotal=0 zram=%d incomplete=%v budgetMiB=%d targetMiB=%d", usage, sample.reclaimIncomplete, sample.memoryBudget(8<<30)>>20, target>>20)
		if usage > 0 && (!sample.reclaimIncomplete || sample.zramUsed != 0 || target < p.maximum) {
			t.Error("reclaim on inconsistent counters")
		}
	}
}
