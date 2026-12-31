package workbench

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/sylvinus/agent-vm/internal/managedproxy"
)

type powerStep struct {
	ID    string `json:"id"`
	State string `json:"state"`
}

type powerProgress struct {
	Steps []powerStep `json:"steps"`
}

// Job snapshots are shallow copies handed to HTTP handlers. Publish a fresh
// list on every transition so a poll can never observe a later mutation.
func (j *Job) advancePower(id, state string) {
	var steps []powerStep
	if j.Power != nil {
		steps = slices.Clone(j.Power.Steps)
	}
	if n := len(steps); n > 0 && steps[n-1].State == "running" {
		if steps[n-1].ID == id {
			steps[n-1].State = state
			j.Power = &powerProgress{Steps: steps}
			return
		}
		steps[n-1].State = "done"
	}
	j.Power = &powerProgress{Steps: append(steps, powerStep{id, state})}
}

func (j *Job) finishPower(err error) {
	if j.Power == nil || len(j.Power.Steps) == 0 {
		return
	}
	last := j.Power.Steps[len(j.Power.Steps)-1]
	if last.State != "running" {
		return
	}
	state := "done"
	if errors.Is(err, context.Canceled) {
		state = "canceled"
	} else if err != nil {
		state = "failed"
	}
	j.advancePower(last.ID, state)
}

// An internal restart can still be unwinding after a stop superseded it.
func (s *Server) powerStep(kind, id, state string) {
	e := s.jobs.execution()
	e.owner.mu.Lock()
	defer e.owner.mu.Unlock()
	j := &e.owner.state
	if e.id != "" && j.ID == e.id && j.Running && j.Kind == kind {
		e.owner.lastFeedback = time.Now()
		j.advancePower(id, state)
	}
}

func (s *Server) startingService(id string) {
	s.powerStep("start", id, "running")
}

func (s *Server) stoppingService(id string) {
	s.powerStep("stop", id, "running")
}

// Only explicit stops run this sequence. The gate is revoked urgently before
// admission on Linux/macOS, even if a canceled job still holds the operation lock.
func (s *Server) shutdownEnvironment(disconnectErr error) error {
	// A remote Windows broker handles its own revocation on detach.
	if s.windowsGuest == nil || !s.windowsGuest.Remote() {
		s.stoppingService("disconnect")
		if s.windowsGuest != nil {
			s.closeWindowsNetwork()
		} else if disconnectErr != nil {
			s.powerStep("stop", "disconnect", "warning")
		}
	}
	if s.memoryLocal() {
		s.stoppingService("memory")
		s.setMessage("正在备份本机记忆…")
		err := s.backupMemory(s.operationContext(), memoryShutdown, time.Time{})
		switch {
		case errors.Is(err, errMemoryDisabled):
			s.powerStep("stop", "memory", "skipped")
		case errors.Is(err, errMemoryPartial):
			s.powerStep("stop", "memory", "partial")
		case err != nil:
			s.powerStep("stop", "memory", "warning")
		}
	}
	s.setMessage("正在停止 CCBox 环境…")
	s.stoppingService("watcher")
	if err := s.stopEnvironment(); err != nil {
		return err
	}
	s.stoppingService("proxy")
	return managedproxy.Stop(s.profile)
}
