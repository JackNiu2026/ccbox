package workbench

import (
	"errors"
	"net/http"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/sylvinus/agent-vm/internal/cage"
)

func TestPowerShutdown(t *testing.T) {
	for _, tc := range []struct {
		want    string
		enabled bool
	}{{"skipped", false}, {"warning", true}} {
		t.Run(tc.want, func(t *testing.T) {
			s, gate := interfaceMonitorServer(t)
			base, p, err := s.memorySettings(t.Context())
			if err != nil {
				t.Fatal(err)
			}
			p.Enabled = tc.enabled
			p.Location = "host"
			p.Directory = filepath.Join(t.TempDir(), "offline")
			if err := base.saveSettings(p); err != nil {
				t.Fatal(err)
			}
			s.ready = true
			// Delay the worker. External access must be revoked even before admission completes.
			s.op.Lock()
			w := desktopRequestForTest(s, "POST", "/api/stop", []byte("{}"))
			closed := gate.Status().Mode == cage.GateClosed
			s.op.Unlock()
			if w.Code != http.StatusOK || !closed {
				t.Fatalf("stop %d %s closed=%v", w.Code, w.Body, closed)
			}
			job := awaitJobIdle(t, &s.jobs)
			want := []powerStep{{"disconnect", "done"}, {"memory", tc.want}, {"watcher", "done"}, {"terminals", "done"}, {"shares", "done"}, {"environment", "done"}, {"proxy", "done"}}
			if job.Error != "" || job.Power == nil || !reflect.DeepEqual(job.Power.Steps, want) {
				t.Fatalf("shutdown %+v %+v", job, job.Power)
			}
			_, p, err = s.memorySettings(t.Context())
			if err != nil || p.LastFailure != tc.enabled || s.memoryReady() {
				t.Fatalf("backup before stop %+v %v", p, err)
			}
		})
	}
}

func TestPowerSnapshotsAndFailure(t *testing.T) {
	s := testServer(t)
	var before Job
	_, err := s.jobs.submit(&s.op, "start", 0, nil, nil, func() error {
		s.startingService("prepare")
		before = s.jobs.snapshot()
		s.stoppingService("proxy")
		s.startingService("network")
		return errors.New("network unavailable")
	})
	if err != nil {
		t.Fatal(err)
	}
	job := awaitJobIdle(t, &s.jobs)
	if before.Power == nil || !reflect.DeepEqual(before.Power.Steps, []powerStep{{"prepare", "running"}}) {
		t.Fatalf("earlier snapshot changed %+v", before.Power)
	}
	if job.Power == nil || !reflect.DeepEqual(job.Power.Steps, []powerStep{{"prepare", "done"}, {"network", "failed"}}) {
		t.Fatalf("failed step %+v", job.Power)
	}
}
