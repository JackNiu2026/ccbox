package workbench

import (
	"github.com/sylvinus/agent-vm/internal/cage"
	"testing"
	"time"
)

func TestPortPressureRecheck(t *testing.T) {
	now := time.Now()
	r := cage.ResourceStatus{HostPressure: true, Guest: &cage.ResourceSample{}, UpdatedAt: now, ObservedAt: now}
	if !hostPressureOnly(r) {
		t.Fatal("healthy guest was deferred")
	}
	r.Pressure = true
	if hostPressureOnly(r) {
		t.Fatal("guest under pressure")
	}
	r.Pressure = false
	r.UpdatedAt = now.Add(time.Second)
	if hostPressureOnly(r) {
		t.Fatal("stale sample")
	}
}
