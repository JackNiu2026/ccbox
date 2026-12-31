package workbench

import (
	"crypto/sha512"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/sylvinus/agent-vm/internal/cage"
	"github.com/sylvinus/agent-vm/internal/guestos"
	"github.com/sylvinus/agent-vm/internal/vm"
)

func initializationRequest(s *Server, action string, trusted bool, deferCLI ...bool) *httptest.ResponseRecorder {
	method, body := http.MethodGet, ""
	if action != "" {
		params := map[string]any{"action": action}
		if len(deferCLI) > 0 {
			params["defer_cli"] = deferCLI[0]
		}
		data, _ := json.Marshal(params)
		method, body = http.MethodPost, string(data)
	}
	r := httptest.NewRequest(method, s.origin+"/api/environment/initialization", strings.NewReader(body))
	r.Header.Set("Origin", s.origin)
	r.Header.Set("Content-Type", "application/json")
	r.AddCookie(&http.Cookie{Name: s.cookieName(), Value: s.session})
	if trusted {
		r.AddCookie(&http.Cookie{Name: s.cookieName() + "-desktop", Value: trustedViewProof(s.token)})
	}
	w := httptest.NewRecorder()
	s.handler().ServeHTTP(w, r)
	return w
}

func TestUpgradeDistinguishesRetainedDiskFromInterruptedSetup(t *testing.T) {
	s := testServer(t)
	if err := os.MkdirAll(s.instanceDir(), 0700); err != nil {
		t.Fatal(err)
	}
	disk := filepath.Join(s.instanceDir(), "disk")
	if err := os.WriteFile(disk, []byte("existing data"), 0600); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(s.profile, "initialization.json")
	read := func(required bool, handoff string) {
		t.Helper()
		res := initializationRequest(s, "", true)
		var view initializationView
		if res.Code != 200 || json.Unmarshal(res.Body.Bytes(), &view) != nil || !view.Prepared || view.Required != required || view.HomeInstallation != handoff {
			t.Fatalf("required=%v handoff=%q: %s", required, handoff, res.Body)
		}
	}
	save := func(record initializationRecord) {
		t.Helper()
		if err := writePrivate(path, record); err != nil {
			t.Fatal(err)
		}
	}
	save(initializationRecord{Version: 1}) // begin was recorded, install never started
	read(false, "")
	marker := filepath.Join(s.instanceDir(), cage.LimaInitialProvision)
	if err := os.WriteFile(marker, []byte("pending"), 0600); err != nil {
		t.Fatal(err)
	}
	read(true, "")
	save(initializationRecord{Version: 1, Started: true})
	read(true, "")
	save(initializationRecord{Version: 1, MediaReady: true})
	read(false, "resume")
	if err := os.Remove(marker); err != nil {
		t.Fatal(err)
	}
	read(false, "")
	if data, err := os.ReadFile(disk); err != nil || string(data) != "existing data" {
		t.Fatalf("upgrade modified retained disk: %q %v", data, err)
	}
}

func TestUntrackedInitializationRecognizesExistingLimaDisk(t *testing.T) {
	s := testServer(t)
	view, err := s.initializationState()
	if err != nil || !view.Required || view.Prepared || view.Tracked {
		t.Fatalf("fresh profile: %+v, %v", view, err)
	}

	instance := filepath.Join(s.profile, "state", "lima", cage.InstanceName(s.profile, s.environmentDir()))
	if err := os.MkdirAll(instance, 0700); err != nil {
		t.Fatal(err)
	}
	for name, contents := range map[string]string{"lima.yaml": "vmType: qemu\n", "disk": "persistent user disk"} {
		if err := os.WriteFile(filepath.Join(instance, name), []byte(contents), 0600); err != nil {
			t.Fatal(err)
		}
	}
	view, err = s.initializationState()
	if err != nil || view.Required || !view.Prepared || view.Tracked {
		t.Fatalf("existing Lima v2 profile: %+v, %v", view, err)
	}
}

func TestInitializationPersistsBeforeDiskCreationAndDoesNotResetExisting(t *testing.T) {
	s := testServer(t)
	read := func() initializationView {
		t.Helper()
		w := initializationRequest(s, "", true)
		var view initializationView
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &view) != nil {
			t.Fatalf("initialization: %d %s", w.Code, w.Body.String())
		}
		return view
	}
	if !read().Required {
		t.Fatal("fresh profile bypassed initialization")
	}
	for _, action := range []string{"begin", "install"} {
		if w := initializationRequest(s, action, true); w.Code != 200 {
			t.Fatal(w.Code, w.Body.String())
		}
	}
	if err := os.MkdirAll(filepath.Join(s.profile, "state"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(s.profile, "state", ".agent-vm-base-version"), []byte("fixture"), 0600); err != nil {
		t.Fatal(err)
	}
	view := read()
	if !view.Required || !view.Started || !view.Tracked {
		t.Fatalf("partial installation bypassed durable state: %+v", view)
	}
	// A new controller sees the same state, even after creating its base disk.
	restarted := testServer(t)
	restarted.profile = s.profile
	if next, err := restarted.initializationState(); err != nil || !next.Required || !next.Started {
		t.Fatalf("restart: %+v %v", next, err)
	}
	if err := os.Remove(filepath.Join(s.profile, "initialization.json")); err != nil {
		t.Fatal(err)
	}
	if read().Required {
		t.Fatal("existing Linux installation forced to reinstall")
	}
	s.windowsGuest = &guestos.WindowsProfile{}
	if next, err := s.initializationState(); err != nil || next.Required {
		t.Fatalf("existing Windows installation: %+v %v", next, err)
	}
	s.windowsGuest = nil
	s.macosGuest = &guestos.MacOSProfile{}
	if next, err := s.initializationState(); err != nil || next.Required {
		t.Fatalf("existing Mac installation: %+v %v", next, err)
	}
}

func TestInterruptedProvisionOnlyResumesDuringTrackedFirstInstall(t *testing.T) {
	s := testServer(t)
	if s.canResumeInterruptedProvision("start", errGuestMaintenanceInterrupted) {
		t.Fatal("untracked environment would be provisioned")
	}
	path := filepath.Join(s.profile, "initialization.json")
	if err := writePrivate(path, initializationRecord{Version: 1, Started: true}); err != nil {
		t.Fatal(err)
	}
	if !s.canResumeInterruptedProvision("start", errGuestMaintenanceInterrupted) ||
		!s.canResumeInterruptedProvision("guest-install", errGuestMaintenanceInterrupted) {
		t.Fatal("interrupted first install cannot resume")
	}
	if s.canResumeInterruptedProvision("proxy-network", errGuestMaintenanceInterrupted) ||
		s.canResumeInterruptedProvision("start", errGuestUpdateRequired) {
		t.Fatal("ordinary maintenance bypassed its explicit approval")
	}
	if err := writePrivate(path, initializationRecord{Version: 1, Started: true, Completed: true}); err != nil {
		t.Fatal(err)
	}
	if s.canResumeInterruptedProvision("start", errGuestMaintenanceInterrupted) {
		t.Fatal("installed environment would be provisioned on startup")
	}
}

func TestInitializationWaitsForBackgroundOperationWithoutAJob(t *testing.T) {
	s := testServer(t)
	s.op.Lock()
	result := make(chan *httptest.ResponseRecorder, 1)
	go func() { result <- initializationRequest(s, "install", true) }()
	select {
	case w := <-result:
		s.op.Unlock()
		t.Fatalf("background operation blocked setup: %d %s", w.Code, w.Body.String())
	case <-time.After(150 * time.Millisecond):
		s.op.Unlock()
	}
	select {
	case w := <-result:
		if w.Code != http.StatusOK {
			t.Fatalf("setup did not resume: %d %s", w.Code, w.Body.String())
		}
	case <-time.After(3 * time.Second):
		t.Fatal("setup did not resume when the lock was released")
	}
	if state, err := s.initializationState(); err != nil || !state.Started {
		t.Fatalf("installation state was not saved: %+v %v", state, err)
	}
}

func TestInitializationIdentifiesRunningJob(t *testing.T) {
	s := testServer(t)
	s.setJobForTest(Job{Running: true, Kind: "storage"})
	w := initializationRequest(s, "install", true)
	if w.Code != http.StatusConflict || !strings.Contains(w.Body.String(), jobName("storage")) {
		t.Fatalf("running job was not identified: %d %s", w.Code, w.Body.String())
	}
	if state, err := s.initializationState(); err != nil || state.Started {
		t.Fatalf("setup advanced during another job: %+v %v", state, err)
	}
}

func TestInitializationCompletionRequiresReadyGuestAndCurrentNetworkEvidence(t *testing.T) {
	s := testServer(t)
	if w := initializationRequest(s, "begin", false); w.Code != http.StatusForbidden {
		t.Fatal("untrusted initialization accepted", w.Code)
	}
	if w := initializationRequest(s, "install", true); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	if w := initializationRequest(s, "complete", true); w.Code == 200 {
		t.Fatal("unready guest accepted")
	}
	s.windowsGuest = &guestos.WindowsProfile{}
	s.windowsState.Running = true
	s.ready = true
	if w := initializationRequest(s, "complete", true); w.Code == 200 {
		t.Fatal("missing network report accepted")
	}
	cfg, err := cage.Load(s.configPath)
	if err != nil {
		t.Fatal(err)
	}
	report := cage.SafetyReport{Policy: cage.SafetyPolicyVersion, ID: "initialization", RunID: "test-vm", CheckID: "test-check", Configuration: cfg.Fingerprint(), CreatedAt: time.Now()}
	for _, id := range []string{"egress_policy", "proxy_transport", "dns_transport", "guest_settings", "browser_settings", "filesystem_boundary", "management_boundary", "fail_closed", "udp_policy", "ipv6_policy", "exit_consistency"} {
		report.Checks = append(report.Checks, cage.SafetyCheck{ID: id, Critical: true, State: cage.CheckPassed, Evidence: "isolated test", CheckedAt: report.CreatedAt})
	}
	s.safety.Gate = &cage.GateStatus{Mode: cage.GateOpen, PolicyVerified: true, RunID: report.RunID, Configuration: cfg.Fingerprint(), Until: time.Now().Add(time.Minute), Report: &report}
	s.setJobForTest(Job{Running: true, Kind: "start"})
	if w := initializationRequest(s, "complete", true); w.Code == 200 {
		t.Fatal("unfinished job accepted")
	}
	s.setJobForTest(Job{})
	s.safety.Gate.Configuration = "another-config"
	if w := initializationRequest(s, "complete", true); w.Code == 200 {
		t.Fatal("stale configuration accepted")
	}
	s.safety.Gate.Configuration = cfg.Fingerprint()
	if w := initializationRequest(s, "complete", true); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	s.ready = false
	s.windowsState.Running = false
	if view, err := s.initializationState(); err != nil || view.Required {
		t.Fatalf("completed stopped environment lost initialization: %+v %v", view, err)
	}
}

func TestDeferCLIPersistsAcrossInitialization(t *testing.T) {
	s := testServer(t)
	if w := initializationRequest(s, "begin", true); w.Code != 200 {
		t.Fatal(w.Body)
	}
	if w := initializationRequest(s, "install", true, true); w.Code != 200 {
		t.Fatal(w.Body)
	}
	for _, a := range []string{"install", "begin"} {
		if w := initializationRequest(s, a, true); w.Code != 200 {
			t.Fatal(w.Body)
		}
		state, err := s.initializationState()
		if err != nil || !state.DeferCLI || !s.cliDeferred() {
			t.Fatal(state, err)
		}
	}
}

func TestChangeCLIChoiceBeforeProvisioning(t *testing.T) {
	for _, first := range []bool{true, false} {
		s := testServer(t)
		if w := initializationRequest(s, "begin", true); w.Code != 200 {
			t.Fatal(w.Body)
		}
		for _, choice := range []bool{first, !first} {
			if w := initializationRequest(s, "install", true, choice); w.Code != 200 {
				t.Fatal(w.Body)
			}
			state, err := s.initializationState()
			if err != nil || state.Prepared || s.cliDeferred() != choice {
				t.Fatalf("retry defer_cli=%t: %+v %v", choice, state, err)
			}
		}
	}
}

func TestBundledDebianOfflinePreparationBeforeNetworkSelection(t *testing.T) {
	s := testServer(t)
	plan, err := liteImagePlan()
	if err != nil {
		t.Fatal(err)
	}
	const payload = "isolated pinned debian image"
	plan.Digest = fmt.Sprintf("sha512:%x", sha512.Sum512([]byte(payload)))
	source := filepath.Join(t.TempDir(), "base.qcow2")
	run := func() Job {
		_, err := s.submitJob("setup", func() error {
			return s.prepareLiteMedia(guestInstallRequest{System: "debian-13"}, plan, browserTransport(func(r *http.Request) (*http.Response, error) {
				t.Error("unexpected network request", r.URL.Host)
				return nil, fmt.Errorf("offline")
			}), source)
		})
		if err != nil {
			t.Fatal(err)
		}
		return awaitJobIdle(t, &s.jobs)
	}
	for _, data := range []string{"", "bad image", payload} {
		if data != "" {
			if err := os.WriteFile(source, []byte(data), 0600); err != nil {
				t.Fatal(err)
			}
		}
		result := run()
		if (result.Error == "") != (data == payload) {
			t.Fatal(result.Error, data)
		}
	}
	cache := filepath.Join(s.profile, "state", "guest-media", "debian-13")
	disk, err := os.ReadFile(plan.CachedPath(cache))
	if err != nil || string(disk) != payload || s.vmRunning() || s.homeInstallation() != "pending" {
		t.Fatal("bad media handoff", err)
	}
	var record initializationRecord
	data, err := os.ReadFile(filepath.Join(s.profile, "initialization.json"))
	if err != nil || json.Unmarshal(data, &record) != nil || !record.MediaReady || record.Started {
		t.Fatalf("expected prepared media awaiting network selection: %+v, %v", record, err)
	}
	if _, err := os.Stat(s.trialPath()); !os.IsNotExist(err) {
		t.Fatal("trial started during setup")
	}
}

func TestLegacyOnlineLiteMediaPrefetchBeforeGuestNetwork(t *testing.T) {
	s := testServer(t)
	plan, err := liteImagePlan()
	if err != nil || !strings.HasPrefix(plan.Digest, "sha512:") || !strings.HasPrefix(plan.URL, "https://cloud.debian.org/") {
		t.Fatal(plan, err)
	}
	const image = "isolated test image"
	plan.Digest = fmt.Sprintf("sha512:%x", sha512.Sum512([]byte(image)))
	attempts := 0
	sources := vm.LiteDebianSources(plan.URL)
	if len(sources) != 3 || sources[2] != plan.URL {
		t.Fatal(sources)
	}
	optional := 0
	run := func() Job {
		_, err := s.submitJob("setup", func() error {
			return s.prepareLiteMedia(guestInstallRequest{System: "debian-13"}, plan, browserTransport(func(r *http.Request) (*http.Response, error) {
				if !strings.HasSuffix(r.URL.Path, ".qcow2") {
					optional++
					if !strings.HasSuffix(r.URL.Path, "/Packages.xz") && r.URL.Host != "cdn.npmmirror.com" {
						t.Errorf("unexpected host request %s", r.URL)
					}
					return nil, fmt.Errorf("offline optional source")
				}
				if r.URL.String() != sources[attempts%3] {
					t.Errorf("unexpected mirror %s", r.URL)
				}
				attempts++
				body := image
				if attempts <= 4 {
					body = "corrupt"
				}
				return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body)), ContentLength: int64(len(body))}, nil
			}), "")
		})
		if err != nil {
			t.Fatal(err)
		}
		return awaitJobIdle(t, &s.jobs)
	}
	if job := run(); job.Error == "" || attempts != 3 || optional != 0 {
		t.Fatal(job, attempts)
	}
	if state, err := s.initializationState(); err != nil || !state.Required {
		t.Fatal(state, err)
	}
	if job := run(); job.Error != "" || attempts != 5 || optional == 0 || job.SetupProgress == nil || job.SetupProgress.Operation != "prefetch" {
		t.Fatal(job, attempts)
	}
	var record initializationRecord
	data, err := os.ReadFile(filepath.Join(s.profile, "initialization.json"))
	if err != nil || json.Unmarshal(data, &record) != nil || !record.MediaReady || record.Completed || record.Started || s.vmRunning() || s.environmentPrepared() {
		t.Fatal("host download must not complete guest setup", record, err)
	}
	if _, err := os.Stat(s.trialPath()); !os.IsNotExist(err) {
		t.Fatal("trial changed during media download", err)
	}
	if r := initializationRequest(s, "complete", true); r.Code == 200 {
		t.Fatal("host download bypassed guest checks")
	}
	if err := os.MkdirAll(filepath.Join(s.profile, "state", "lima", "existing"), 0700); err != nil {
		t.Fatal(err)
	}
	if job := run(); job.Error == "" || attempts != 5 {
		t.Fatal("existing environment accepted media installation", job)
	}
}

func TestLiteMediaVirtualizationRecovery(t *testing.T) {
	if !vm.LiteInstaller() {
		t.Skip("requires lite installer flags")
	}
	s := testServer(t)
	stubVirtualization(t, featureOff)
	w := trustedRequest(s, http.MethodPost, "/api/environment/initialization", `{"action":"prepare-media","guest_system":"debian-13"}`)
	if w.Code != http.StatusConflict || w.Header().Get("X-Cage-Recovery") != "virtualization" || s.jobs.snapshot().ID != "" {
		t.Fatalf("expected recovery before media download: %d %v %q", w.Code, w.Header(), w.Body.String())
	}
}

func TestLiteReinstalledEmptyStorage(t *testing.T) {
	if !vm.LiteInstaller() {
		t.Skip("requires lite installer flags")
	}
	s := testServer(t)
	if err := writePrivate(filepath.Join(s.profile, "initialization.json"), initializationRecord{Version: 1, Completed: true}); err != nil {
		t.Fatal(err)
	}
	view, err := s.initializationState()
	if err != nil || !view.Required || view.Prepared || view.Started {
		t.Fatal("stale completion hid setup", view, err)
	}
	if r := initializationRequest(s, "prepare-media", false); r.Code != http.StatusForbidden {
		t.Fatal(r.Code)
	}
	if err := os.MkdirAll(filepath.Join(s.profile, "state"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(s.profile, "state", ".agent-vm-base-version"), []byte("retained"), 0600); err != nil {
		t.Fatal(err)
	}
	view, err = s.initializationState()
	if err != nil || view.Required || !view.Prepared {
		t.Fatal("retained environment reset", view, err)
	}
}

func TestLiteReloadDuringHomeInstallation(t *testing.T) {
	if !vm.LiteInstaller() {
		t.Skip("requires lite installer flags")
	}
	s := testServer(t)
	if err := writePrivate(filepath.Join(s.profile, "initialization.json"), initializationRecord{Version: 1, MediaReady: true}); err != nil {
		t.Fatal(err)
	}
	// The cache may no longer contain the media while the guest takes over.
	for _, running := range []bool{false, true, false} {
		s.jobs.mu.Lock()
		s.jobs.state = Job{Kind: "start", Running: running}
		s.jobs.mu.Unlock()
		r := initializationRequest(s, "", true)
		var view initializationView
		if r.Code != 200 || json.Unmarshal(r.Body.Bytes(), &view) != nil || view.Required == running {
			t.Fatalf("running=%v: %s", running, r.Body)
		}
	}
}

func TestHomeInstallationFollowsGuestProvisioning(t *testing.T) {
	s := testServer(t)
	check := func(want string) {
		t.Helper()
		res := httptest.NewRecorder()
		s.status(res, httptest.NewRequest("GET", "/api/status", nil))
		var view struct {
			Installation string `json:"home_installation"`
		}
		if res.Code != 200 || json.Unmarshal(res.Body.Bytes(), &view) != nil || view.Installation != want {
			t.Fatalf("want %q: %s", want, res.Body)
		}
	}
	check("")
	path := filepath.Join(s.profile, "initialization.json")
	if err := writePrivate(path, initializationRecord{Version: 1, MediaReady: true}); err != nil {
		t.Fatal(err)
	}
	check("pending")
	state := filepath.Join(s.profile, "state")
	if err := os.MkdirAll(filepath.Join(state, "lima", "base-building"), 0700); err != nil {
		t.Fatal(err)
	}
	check("resume")
	if err := os.WriteFile(filepath.Join(state, ".agent-vm-base-version"), []byte("ready"), 0600); err != nil {
		t.Fatal(err)
	}
	check("resume")
	if err := os.MkdirAll(s.instanceDir(), 0700); err != nil {
		t.Fatal(err)
	}
	marker := filepath.Join(s.instanceDir(), cage.LimaInitialProvision)
	if err := os.WriteFile(marker, []byte("pending"), 0600); err != nil {
		t.Fatal(err)
	}
	check("resume")
	if err := os.Remove(marker); err != nil {
		t.Fatal(err)
	}
	check("")
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	check("")
}
