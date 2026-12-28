package diagnostics

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestStartupPhases(t *testing.T) {
	start := time.Unix(0, 0)
	for _, tc := range []struct {
		err  error
		want string
	}{
		{nil, "ready"}, {errors.New("private data"), "failed"}, {errors.Join(context.Canceled, errors.New("details")), "canceled"},
	} {
		r := NewStartupTiming("vm", "preflight")
		r.started, r.last = start, start
		r.next("mount", start.Add(10*time.Millisecond))
		r.next("attach", start.Add(23*time.Millisecond))
		r.next("mount", start.Add(39*time.Millisecond))
		got := r.summary(start.Add(44*time.Millisecond), tc.err)
		want := "scope=vm result=" + tc.want + " total_ms=44 preflight_ms=10 mount_ms=13 attach_ms=16 mount_ms=5"
		if got != want {
			t.Errorf("timing = %q", got)
		}
	}
}
