package host

import "testing"

func TestCommitHeadroom(t *testing.T) {
	for _, c := range []struct {
		limit, total, page, want uint64
		ok                       bool
	}{
		{10, 7, 4096, 12288, true}, {10, 10, 4096, 0, true}, {9, 10, 4096, 0, false}, {10, 0, 0, 0, false}, {0, 0, 4096, 0, false}, {^uint64(0), 0, 4096, 0, false},
	} {
		if got, ok := commitHeadroom(c.limit, c.total, c.page); ok != c.ok || got != c.want {
			t.Errorf("counters %+v => %d %t", c, got, ok)
		}
	}
	if n, ok := WindowsCommitAvailable(); ok {
		t.Logf("commit headroom: %d MiB", n>>20)
	}
}
