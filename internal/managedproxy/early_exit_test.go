package managedproxy

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestReadinessRejectsExitedCore(t *testing.T) {
	exited := make(chan struct{})
	close(exited)
	if err := waitForCoreReady(context.Background(), exited, time.Second, func() error { return nil }); err == nil {
		t.Fatal("exited process reported ready")
	}
}

func TestCoreReadinessExitDuringProbe(t *testing.T) {
	exited := make(chan struct{})
	err := waitForCoreReady(context.Background(), exited, 2*time.Second, func() error { close(exited); return nil })
	if err == nil {
		t.Fatal("reported ready after exit")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := waitForCoreReady(ctx, nil, time.Second, func() error { return nil }); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}
