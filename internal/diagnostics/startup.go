package diagnostics

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
)

// StartupTiming records a single synchronous operation. Use constant phase
// names only. Do not record addresses, workspace paths or error text.
type StartupTiming struct {
	started, last time.Time
	scope, phase  string
	segments      []string
}

func NewStartupTiming(scope, phase string) *StartupTiming {
	now := time.Now()
	return &StartupTiming{started: now, last: now, scope: scope, phase: phase}
}

func (r *StartupTiming) Next(phase string) { r.next(phase, time.Now()) }
func (r *StartupTiming) next(phase string, now time.Time) {
	r.segments = append(r.segments, fmt.Sprintf("%s_ms=%d", r.phase, now.Sub(r.last).Milliseconds()))
	r.phase, r.last = phase, now
}

func (r *StartupTiming) summary(now time.Time, err error) string {
	result := "ready"
	if errors.Is(err, context.Canceled) {
		result = "canceled"
	} else if err != nil {
		result = "failed"
	}
	r.next("", now)
	return fmt.Sprintf("scope=%s result=%s total_ms=%d %s", r.scope, result, now.Sub(r.started).Milliseconds(), strings.Join(r.segments, " "))
}

// Finish emits one record after all timed phases, including on early returns.
func (r *StartupTiming) Finish(err error) { Log("info", "startup", r.summary(time.Now(), err)) }
