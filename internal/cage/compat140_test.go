package cage

import "testing"

func TestPreSidebarGuest(t *testing.T) {
	m := GuestManifest{Protocol: 1, AppVersion: "1.4.1", Revision: "c3c1fd30b11bb1a10dc33b4279ec6d2befd9fa46363bead63235d0d656435858"}
	if !m.CanAttach() || !m.CanUpdateTools() {
		t.Fatal("the sidebar must not require replacing an existing guest")
	}
	m.Updating = true
	if m.CanAttach() {
		t.Fatal("must not attach during maintenance")
	}
}

func TestCompatible140Guest(t *testing.T) {
	// Generated from the unmodified 507f980 release sources.
	m := GuestManifest{Protocol: 1, AppVersion: "1.4.0", Revision: "6a488a73d64228a411dce3a6f75d9b05c7bf1a9c3afad1985ad9bd979569683d"}
	if m.Current() || !m.CanAttach() || !m.CanUpdateTools() {
		t.Fatal("existing disks must still attach without installing new components")
	}
	for _, change := range []func(*GuestManifest){
		func(v *GuestManifest) { v.Updating = true },
		func(v *GuestManifest) { v.Protocol++ },
		func(v *GuestManifest) { v.AppVersion = "1.3.0" },
		func(v *GuestManifest) { v.Revision += "0" },
	} {
		v := m
		change(&v)
		if v.CanAttach() || v.CanUpdateTools() {
			t.Fatalf("unexpected guest allowed: %+v", v)
		}
	}
}
