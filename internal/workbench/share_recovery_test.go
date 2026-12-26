package workbench

import (
	"context"
	"strings"
	"testing"
)

func TestShareRecoveryRequiresExplicitMissingMount(t *testing.T) {
	missing := guestObservation{PrivateFile: "unreachable", SharedFileStatus: "missing"}
	if !shareRepairEligible(true, false, missing) {
		t.Fatal("lost mount was not eligible")
	}
	for _, b := range []guestObservation{{PrivateFile: "unreachable"}, {PrivateFile: "readable", SharedFileStatus: "missing"}, {PrivateFile: "unreachable", SharedFile: true, SharedFileStatus: "missing"}, {PrivateFile: "unreachable", SharedFileStatus: "denied"}} {
		if shareRepairEligible(true, false, b) {
			t.Fatalf("unexpected repair for %+v", b)
		}
	}
	if shareRepairEligible(false, false, missing) || shareRepairEligible(true, true, missing) {
		t.Fatal("invalid layout or container")
	}
	cmd := shareRepairScript("/guest/test folder", "/host/test folder")
	for _, bad := range []string{"fusermount", "umount", "nonempty", "mkdir", "chown", "rm -"} {
		if strings.Contains(cmd, bad) {
			t.Fatal(bad)
		}
	}
	if !strings.Contains(cmd, "&& exec sshfs ") || !strings.Contains(cmd, "nodev,nosuid") {
		t.Fatal("unverified command")
	}
}

func TestShareRecoveryNeverReplacesLiveTransport(t *testing.T) {
	s := &Server{}
	first := &projectShare{done: make(chan struct{})}
	if !s.keepRepair(context.Background(), first) {
		t.Fatal("first transport rejected")
	}
	next := &projectShare{done: make(chan struct{})}
	if s.keepRepair(context.Background(), next) || s.repairedShare != first {
		t.Fatal("live connection replaced")
	}
	close(first.done)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if s.keepRepair(ctx, next) {
		t.Fatal("adopted after cancellation")
	}
	s.closing = true
	if s.keepRepair(context.Background(), next) {
		t.Fatal("adopted during shutdown")
	}
	s.closing = false
	close(next.done)
	if s.keepRepair(context.Background(), next) {
		t.Fatal("adopted dead transport")
	}
}
