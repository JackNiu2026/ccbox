package workbench

import "testing"

func TestBrowserDisplayObservation(t *testing.T) {
	for _, tc := range []struct {
		result           string
		forced, previous bool
		mode, reason     string
	}{
		{"gpu", false, false, "gpu", ""},
		{"gpu", true, false, "gpu", ""},
		{"driver", false, false, "vnc", "driver"},
		{"driver", true, false, "vnc", "forced"},
		{"host", false, true, "vnc", "previous_failure"},
		{"components", false, false, "vnc", "components"},
		{"device", false, false, "vnc", "device"},
		{"startup", false, false, "vnc", "startup"},
		{"", true, true, "unknown", ""},
		{"untrusted output", false, false, "unknown", ""},
	} {
		if got := observedBrowserDisplay(tc.result, tc.forced, tc.previous); got.Mode != tc.mode || got.Reason != tc.reason {
			t.Errorf("%+v: got %+v", tc, got)
		}
	}
}
