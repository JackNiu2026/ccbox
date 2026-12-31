package workbench

import (
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/sylvinus/agent-vm/internal/license"
)

// Paid grants retain their existing offline behavior. A trial is recovered
// from the server on each controller restart, not from a local wall clock.
type trialSession struct {
	mu       sync.Mutex
	state    license.Trial
	deadline time.Time
	timer    *time.Timer
}

func (s *Server) trialPath() string { return filepath.Join(s.profile, "trial-session.json") }

func (s *Server) clearTrial() {
	s.trial.mu.Lock()
	defer s.trial.mu.Unlock()
	if s.trial.timer != nil {
		s.trial.timer.Stop()
		s.trial.timer = nil
	}
	s.trial.state = license.Trial{}
	_ = os.Remove(s.trialPath())
}

func (s *Server) trialView() licenseView {
	s.trial.mu.Lock()
	g, until := s.trial.state, s.trial.deadline
	s.trial.mu.Unlock()
	if g.State == "" {
		return licenseView{}
	}
	record, err := s.loadOnlineRecord()
	if err != nil {
		return licenseView{State: "unavailable"}
	}
	v := licenseView{State: g.State, Expires: g.Expires, Device: g.Device, TrialMinutes: g.Minutes}
	if record != nil && record.User == g.Account {
		v.Account = record.Username
	} else if g.Account != license.DeviceTrialSubject(g.Device) {
		return licenseView{State: "unavailable"}
	}
	if g.State == "trial" {
		left := time.Until(until)
		// Use both clocks. Rolling the wall clock back cannot extend a running session.
		if wall := time.Unix(0, until.UnixNano()).Sub(time.Now()); wall < left {
			left = wall
		}
		if left <= 0 {
			v.State = "trial_expired"
		} else {
			v.Remaining = int64((left + time.Second - 1) / time.Second)
		}
	}
	return v
}

func (s *Server) watchTrial(id string, deadline time.Time) {
	s.trial.mu.Lock()
	if s.trial.state.Account != id || s.trial.deadline != deadline || s.trial.state.State != "trial" {
		s.trial.mu.Unlock()
		return
	}
	left := min(time.Until(deadline), time.Unix(0, deadline.UnixNano()).Sub(time.Now()))
	if left > 0 {
		s.trial.timer = time.AfterFunc(min(left, 30*time.Second), func() { s.watchTrial(id, deadline) })
		s.trial.mu.Unlock()
		return
	}
	s.trial.state.State = "trial_expired"
	s.trial.mu.Unlock()
	if v, e := s.licenseStatus(); e == nil && v.State == "active" {
		s.clearTrial()
		return
	}
	_ = s.pauseNetworkNow("试用已结束，请激活 CCBox 后继续使用")
}

func (s *Server) fetchTrial(ctx context.Context, action string) error {
	onlineMu.Lock()
	defer onlineMu.Unlock()
	record, err := s.loadOnlineRecord()
	if err != nil || (record == nil && (s.account == nil || !s.account.view().Unlocked || !s.onlineEnabled())) {
		return errLicenseRequired
	}
	device, err := license.DeviceID()
	if err != nil {
		return err
	}
	var reply struct{ Token string }
	sent := time.Now()
	subject := license.DeviceTrialSubject(device)
	if record == nil {
		err = onlineCall(ctx, "/v1/account/device-trial", "", map[string]string{"device": device, "target": action}, &reply)
	} else {
		subject = record.User
		err = s.signedInCallLocked(ctx, "/v1/account/trial", map[string]string{"target": action}, &reply)
	}
	if err != nil {
		return err
	}
	key, err := base64.RawURLEncoding.Strict().DecodeString(licensePublicKey)
	if err != nil {
		return err
	}
	g, err := license.VerifyTrial(ed25519.PublicKey(key), reply.Token, device, subject)
	if err != nil {
		return err
	}
	deadline := sent.Add(time.Duration(g.Expires-g.Issued) * time.Second)
	s.trial.mu.Lock()
	if err := writePrivate(s.trialPath(), reply.Token); err != nil {
		s.trial.mu.Unlock()
		return err
	}
	if s.trial.timer != nil {
		s.trial.timer.Stop()
		s.trial.timer = nil
	}
	s.trial.state, s.trial.deadline = g, deadline
	s.trial.mu.Unlock()
	if g.State == "trial" && time.Until(deadline) > 0 {
		s.watchTrial(g.Account, deadline)
		return nil
	}
	if action == "check" && g.State == "eligible" {
		return nil
	}
	return errLicenseRequired
}

func (s *Server) admitStartup() error {
	err := s.requireLicense()
	if !errors.Is(err, errLicenseRequired) || !s.onlineEnabled() {
		return err
	}
	v, e := s.licenseStatus()
	if e != nil || v.State != "inactive" {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	return s.fetchTrial(ctx, "check")
}

// No download, interrupted install, or failed safety check can start the clock.
func (s *Server) completeTrial(ctx context.Context) error {
	if !s.licenseEnabled() || s.trialView().State != "eligible" || !s.phoneSurfaceNetwork(ctx) {
		return nil
	}
	if v, e := s.licenseStatus(); e == nil && v.State == "active" {
		s.clearTrial()
		return nil
	}
	if err := s.fetchTrial(ctx, "start"); err != nil {
		_ = s.pauseNetworkNow("试用未能开始，请重试或激活")
		return err
	}
	return nil
}

func (s *Server) trialBlocked(path, method string) bool {
	if !s.licenseEnabled() {
		return false
	}
	// Installation, settings, recovery, payment, and saving existing work
	// remain available. Never admit a new workload on a preparation response.
	desktop := strings.HasPrefix(path, "/api/claude-desktop/")
	terminal := strings.HasPrefix(path, "/api/terminals/")
	workload := method == "POST" && (path == "/api/terminals" || strings.HasPrefix(path, "/api/cli/") ||
		strings.HasPrefix(path, "/api/browser/") || (desktop && !strings.HasSuffix(path, "/stop")) ||
		path == "/api/projects/open" || path == "/api/safety/check")
	stream := path == "/api/vnc" || path == "/api/vnc-credentials" ||
		(desktop && (strings.HasSuffix(path, "/vnc") || strings.HasSuffix(path, "/vnc-credentials"))) ||
		(terminal && strings.HasSuffix(path, "/stream"))
	mobile := strings.HasPrefix(path, "/api/mobile/cli/") || strings.HasPrefix(path, "/api/mobile/browser/") || strings.HasPrefix(path, "/api/mobile/desktop/")
	aiWorkload := aiClientPath(path) && (method == "POST" || strings.HasPrefix(path, "/api/ai-sessions/")) &&
		!(strings.HasPrefix(path, "/api/ai-sessions/") && strings.HasSuffix(path, "/actions"))
	if !workload && !stream && !mobile && !aiWorkload {
		return false
	}
	v := s.trialView()
	if v.State == "" {
		if _, err := os.Stat(s.trialPath()); os.IsNotExist(err) {
			// Refunding a paid account must not reopen new workloads simply
			// because checkout cleared the trial file. Never interrupt saves.
			record, err := s.readGrantRecord()
			if err != nil {
				paid, _ := s.licenseStatus()
				return paid.State != "active"
			}
			if record == nil || (!record.Revoked && record.Grant == "" && record.Expires == 0) {
				return false
			}
			paid, err := s.licenseStatus()
			return err != nil || paid.State != "active"
		}
	}
	if v.State == "trial" || (v.State == "eligible" && path == "/api/safety/check") {
		return false
	}
	if paid, err := s.licenseStatus(); err == nil && paid.State == "active" {
		s.clearTrial()
		return false
	}
	return true
}
