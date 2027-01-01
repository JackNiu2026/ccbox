package workbench

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/lima-vm/lima/v2/pkg/limatype/filenames"
	"github.com/sylvinus/agent-vm/internal/cage"
	"github.com/sylvinus/agent-vm/internal/guestos"
	"github.com/sylvinus/agent-vm/internal/hostimage"
	"github.com/sylvinus/agent-vm/internal/hostproxy"
	"github.com/sylvinus/agent-vm/internal/vm"
)

type initializationRecord struct {
	MediaReady bool `json:"media_ready,omitempty"`
	CLIChosen  bool `json:"cli_chosen,omitempty"`
	DeferCLI   bool `json:"defer_cli,omitempty"`
	Version    int  `json:"version"`
	Completed  bool `json:"completed"`
	Started    bool `json:"started,omitempty"`
}

type initializationView struct {
	HomeInstallation string              `json:"home_installation,omitempty"`
	StorageMissing   bool                `json:"storage_missing,omitempty"`
	StorageLocation  *missingStorageView `json:"storage_location,omitempty"`
	CLIChosen        bool                `json:"cli_chosen,omitempty"`
	DeferCLI         bool                `json:"defer_cli,omitempty"`
	Lite             bool                `json:"lite,omitempty"`
	Full             bool                `json:"full,omitempty"`
	Required         bool                `json:"required"`
	Started          bool                `json:"started"`
	Tracked          bool                `json:"tracked"`
	Prepared         bool                `json:"prepared"`
}

func (s *Server) initializationState() (initializationView, error) {
	if !s.localVMStorage() || s.storageRecoveryStatus().Required {
		return initializationView{}, nil
	}
	data, err := os.ReadFile(filepath.Join(s.profile, "initialization.json"))
	if err == nil {
		var record initializationRecord
		if json.Unmarshal(data, &record) != nil || record.Version != 1 {
			return initializationView{}, errors.New("初始化记录无法读取，请保留现有数据并导出诊断包")
		}
		pending, err := guestos.LoadInstallation(s.profile)
		if err != nil {
			return initializationView{}, err
		}
		prepared := s.environmentPrepared()
		// A completion on the previous disk cannot skip setup after the user
		// explicitly chose new empty storage. Preserve existing Full upgrades.
		if (vm.LiteInstaller() || vm.FullInstaller()) && (!record.Started || record.Completed) && pending == nil && !prepared && s.macosGuest == nil && s.windowsGuest == nil {
			if loc, e := cage.GetStorageLocation(s.profile); e == nil && !loc.HasEnvironment && (vm.LiteInstaller() || loc.ReplacedMissing) {
				return initializationView{Required: vm.FullInstaller() || !record.MediaReady || !s.liteMediaPresent(), Tracked: true, CLIChosen: record.CLIChosen, DeferCLI: record.DeferCLI}, nil
			}
		}
		unboundMac := pending != nil && pending.System == guestos.MacOS && s.macosGuest == nil
		needsSetup := !record.Completed && !record.MediaReady
		// A stale begin record can predate the restored disk. Never bypass a
		// started install, an unfinished clone, or a guest waiting for activation.
		if needsSetup && !record.Started && pending == nil && prepared && s.windowsGuest == nil && s.macosGuest == nil && s.retainedGuestDisk() {
			needsSetup = false
		}
		return initializationView{CLIChosen: record.CLIChosen, DeferCLI: record.DeferCLI, Required: needsSetup || s.macSetupPending() || unboundMac, Started: record.Started || unboundMac, Tracked: true, Prepared: prepared}, nil
	}
	if !errors.Is(err, os.ErrNotExist) {
		return initializationView{}, err
	}
	// Retain existing VM profiles even when they predate the initialization record.
	pending, err := guestos.LoadInstallation(s.profile)
	if err != nil {
		return initializationView{}, err
	}
	if s.macosGuest != nil || s.windowsGuest != nil {
		return initializationView{Required: s.macSetupPending(), Prepared: s.environmentPrepared()}, nil
	}
	prepared := s.environmentPrepared()
	return initializationView{Required: pending != nil || !prepared, Started: pending != nil, Prepared: prepared}, nil
}

func (s *Server) retainedGuestDisk() bool {
	dir := s.instanceDir()
	if _, err := os.Lstat(filepath.Join(dir, cage.LimaInitialProvision)); !errors.Is(err, os.ErrNotExist) {
		return false
	}
	for _, name := range []string{filenames.Disk, filenames.DiffDiskLegacy} {
		if info, err := os.Lstat(filepath.Join(dir, name)); err == nil && info.Mode().IsRegular() && info.Size() > 0 {
			return true
		}
	}
	return false
}

// A pending component may outlive setup. Respect the original choice even
// after upgrading the host with a different installer.
func (s *Server) cliDeferred() bool {
	data, err := os.ReadFile(filepath.Join(s.profile, "initialization.json"))
	if os.IsNotExist(err) {
		return false
	}
	var record initializationRecord
	return err != nil || json.Unmarshal(data, &record) != nil || record.Version != 1 || record.DeferCLI
}

// MediaReady is the hand-off from the Lite wizard, not a provisioning
// receipt. A base may already exist while its first clone is still pending.
// Missing metadata on an older installation must not trigger onboarding.
func (s *Server) homeInstallation() string {
	var record initializationRecord
	data, err := os.ReadFile(filepath.Join(s.profile, "initialization.json"))
	if err != nil || json.Unmarshal(data, &record) != nil || record.Version != 1 || !record.MediaReady || record.Completed {
		return ""
	}
	if info, err := os.Lstat(filepath.Join(s.instanceDir(), cage.LimaInitialProvision)); err == nil && info.Mode().IsRegular() {
		return "resume"
	}
	state := filepath.Join(s.profile, "state")
	home := filepath.Join(state, "lima")
	if retained, err := cage.HasRetainedLimaEnvironment(home); err != nil || retained {
		return ""
	}
	for _, path := range []string{filepath.Join(home, "base-building"), filepath.Join(state, ".agent-vm-base-version")} {
		if _, err := os.Lstat(path); err == nil {
			return "resume"
		}
	}
	return "pending"
}

func (s *Server) finishInitialization() error {
	if s.macSetupPending() {
		return errors.New("请先完成客机的系统权限确认")
	}
	s.mu.Lock()
	ready, gate := s.ready, s.safety.Gate
	s.mu.Unlock()
	if !ready || !s.vmRunning() {
		return errors.New("客机尚未就绪，请继续安装并完成启动检查")
	}
	cfg, err := loadConfig(s.configPath)
	if err != nil {
		return err
	}
	if err := cfg.RequireManagedProxy(s.profile); err != nil {
		return err
	}
	if gate == nil || gate.Mode != cage.GateOpen || !gate.PolicyVerified || gate.Fault || gate.Report == nil || !gate.Until.After(time.Now()) || gate.Configuration != cfg.Fingerprint() || gate.Report.Authorizes(gate.RunID, cfg.Fingerprint(), time.Now()) != nil {
		return errors.New("环境网络检查尚未通过，请在初始化界面重新检查")
	}
	return writePrivate(filepath.Join(s.profile, "initialization.json"), initializationRecord{Version: 1, Completed: true, DeferCLI: s.cliDeferred()})
}

// Earlier builds removed the initial-provision marker even while the guest's
// update marker was present. A user resuming tracked onboarding can finish
// that transaction in the existing guest. Ordinary starts of installed
// environments continue to require explicit component maintenance.
func (s *Server) canResumeInterruptedProvision(jobKind string, err error) bool {
	if (jobKind != "start" && jobKind != "guest-install") || !errors.Is(err, errGuestMaintenanceInterrupted) {
		return false
	}
	view, stateErr := s.initializationState()
	return stateErr == nil && view.Tracked && view.Required && view.Started
}

func (s *Server) initialization(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet {
		state, err := s.initializationState()
		if err != nil {
			requestError(w, err)
			return
		}
		// Uninstall keeps the user profile. A completed setup record must
		// not hide a missing disk when the app is reinstalled elsewhere.
		if s.localVMStorage() && s.windowsGuest == nil && s.macosGuest == nil && !s.storageRecoveryStatus().Required {
			location, storageErr := cage.GetStorageLocation(s.profile)
			state.StorageMissing = errors.Is(storageErr, cage.ErrStorageMissing)
			// Give the local recovery form the same snapshot that opened it.
			// A later read can fail. The storage job still revalidates under lock.
			if state.StorageMissing && s.hasTrustedView(r) {
				state.StorageLocation = s.missingStorage(location, storageErr)
			}
		}
		// A reload during provisioning must rejoin the running workbench.
		// Only override the GET view for a verified Lite hand-off. A missing
		// disk, a stale completion or an idle reinstall still needs setup.
		if state.Required && state.Tracked && !state.Started && !state.StorageMissing && vm.LiteInstaller() &&
			s.windowsGuest == nil && s.macosGuest == nil {
			if job := s.jobs.snapshot(); job.Running && job.Kind == "start" && s.homeInstallation() != "" {
				state.Required = false
			}
		}
		state.Lite = state.Required && vm.LiteInstaller()
		state.Full = state.Required && vm.FullInstaller()
		// Prepared also covers a base image awaiting its first clone. Give the
		// workbench this distinction before it paints the first status snapshot.
		if state.Prepared && !state.Required && !state.StorageMissing && s.windowsGuest == nil && s.macosGuest == nil {
			state.HomeInstallation = s.homeInstallation()
		}
		jsonReply(w, state)
		return
	}
	if !s.hasTrustedView(r) || !s.localVMStorage() {
		http.Error(w, "请在本机 CCBox 窗口完成初始化", http.StatusForbidden)
		return
	}
	var input struct {
		guestInstallRequest
		Action   string `json:"action"`
		DeferCLI *bool  `json:"defer_cli"`
	}
	if !readJSON(w, r, &input) {
		return
	}
	if input.Action == "prepare-media" {
		if !vm.LiteInstaller() || input.System != "debian-13" || input.CloneKey != "" || input.Media != "" || input.SHA256 != "" {
			http.Error(w, "此安装方式不支持当前系统", http.StatusConflict)
			return
		}
		if report, blocked := s.virtualizationBlocked(r.Context()); blocked {
			writeVirtualizationBlocked(w, report)
			return
		}
		s.launch(w, "setup", func() error {
			plan, err := liteImagePlan()
			if err != nil {
				return err
			}
			transport := hostproxy.NewTransport()
			defer transport.CloseIdleConnections()
			source, err := vm.BundledDebianPath()
			if err != nil {
				return err
			}
			return s.prepareLiteMedia(input.guestInstallRequest, plan, transport, source)
		})
		return
	}
	if !s.lockForInitialization(w, r) {
		return
	}
	defer s.op.Unlock()
	if job := s.jobs.snapshot(); job.Running {
		http.Error(w, initializationBusyMessage(job), http.StatusConflict)
		return
	}
	state, err := s.initializationState()
	if err != nil {
		requestError(w, err)
		return
	}
	switch input.Action {
	case "begin":
		if state.Required {
			err = writePrivate(filepath.Join(s.profile, "initialization.json"), initializationRecord{Version: 1, Started: state.Started, CLIChosen: state.CLIChosen, DeferCLI: state.DeferCLI})
		}
	case "install":
		if state.Required {
			// The first request can precede a rejected /start. Allow an explicit
			// revision while no VM or pending guest installation owns this choice.
			if input.DeferCLI != nil && !state.Prepared {
				pending, loadErr := guestos.LoadInstallation(s.profile)
				if loadErr != nil {
					err = loadErr
					break
				}
				if pending == nil && (!state.Started || state.CLIChosen) {
					state.CLIChosen = true
					state.DeferCLI = *input.DeferCLI
				}
			}
			err = writePrivate(filepath.Join(s.profile, "initialization.json"), initializationRecord{Version: 1, Started: true, CLIChosen: state.CLIChosen, DeferCLI: state.DeferCLI})
		}
	case "complete":
		if err = s.completeTrial(r.Context()); err != nil {
			break
		}
		if s.licenseEnabled() && s.trialView().State == "eligible" {
			err = errors.New("未能确认试用资格或网络检查，请重试")
			break
		}
		err = s.finishInitialization()
	default:
		err = errors.New("未知的初始化操作")
	}
	if err != nil {
		requestError(w, err)
		return
	}
	jsonReply(w, map[string]bool{"completed": input.Action == "complete" || !state.Required})
}

func initializationBusyMessage(job Job) string {
	return fmt.Sprintf("当前正在%s，完成后即可继续。", jobName(job.Kind))
}

func (s *Server) lockForInitialization(w http.ResponseWriter, r *http.Request) bool {
	// Health and network monitors also hold op briefly without publishing a job.
	// Wait for those reads, while leaving real jobs in control of the environment.
	deadline := time.NewTimer(8 * time.Second)
	defer deadline.Stop()
	retry := time.NewTicker(50 * time.Millisecond)
	defer retry.Stop()
	for r.Context().Err() == nil {
		if job := s.jobs.snapshot(); job.Running {
			http.Error(w, initializationBusyMessage(job), http.StatusConflict)
			return false
		}
		if s.op.TryLock() {
			return true
		}
		select {
		case <-r.Context().Done():
			return false
		case <-deadline.C:
			http.Error(w, "后台环境检查尚未完成。请稍后重试，当前设置已保留。", http.StatusServiceUnavailable)
			return false
		case <-retry.C:
		}
	}
	return false
}

func liteImagePlan() (hostimage.Plan, error) { return vm.DebianImagePlan() }

func (s *Server) liteMediaPresent() bool {
	plan, err := liteImagePlan()
	if err != nil {
		return false
	}
	cache := filepath.Join(s.profile, "state", "guest-media", "debian-13")
	saved, err := hostimage.Load(cache)
	if err != nil || saved.Digest != plan.Digest || saved.Host != plan.Host {
		return false
	}
	info, err := os.Lstat(plan.CachedPath(cache))
	return err == nil && info.Mode().IsRegular() && info.Size() > 0 && info.Size() == saved.Bytes && info.ModTime().UnixNano() == saved.Modified
}

// Only host-owned installation media may be prepared before the user picks
// a route. Starting a guest still goes through the normal admission checks.
func (s *Server) prepareLiteMedia(input guestInstallRequest, plan hostimage.Plan, transport http.RoundTripper, source string) error {
	lease, loc, err := cage.AcquireStorageUse(s.profile)
	if err != nil {
		return err
	}
	defer lease.Close()
	pending, err := guestos.LoadInstallation(s.profile)
	if err != nil {
		return err
	}
	if !s.localVMStorage() || s.macosGuest != nil || s.windowsGuest != nil || loc.HasEnvironment || s.environmentPrepared() || pending != nil || s.vmRunning() {
		return errors.New("检测到已有环境或安装任务，请继续原安装")
	}
	state, err := s.initializationState()
	if err != nil {
		return err
	}
	if !state.Required || state.Started {
		return errors.New("环境状态已变化，请重新打开工作台")
	}
	cache := filepath.Join(s.profile, "state", "guest-media", "debian-13")
	minimum := hostCloneSystemReserve(plan) + int((plan.RemainingBytes(cache)+(1<<30)-1)/(1<<30))
	if free, ok := installFreeGiB(cache); ok && free < minimum {
		return fmt.Errorf("存储空间不足，至少需要 %d GiB 可用空间，当前有 %d GiB", minimum, free)
	}
	job := s.jobs.execution()
	job.setSetupProgress(&SetupProgress{Phase: "image", System: "debian-13", Label: "正在准备 Debian 13 系统镜像"})
	if source != "" {
		job.setSetupProgress(&SetupProgress{Phase: "image", System: "debian-13", Operation: "verify", Label: "正在校验内置 Debian 13 镜像"})
		if _, err := hostimage.ImportBundled(s.operationContext(), cache, plan, job, source, func(size int64) error {
			required := hostCloneSystemReserve(plan) + int((size-1)/(1<<30)) + 1
			if free, ok := installFreeGiB(cache); ok && free < required {
				return fmt.Errorf("存储空间不足，复制镜像至少需要 %d GiB 可用空间，当前有 %d GiB", required, free)
			}
			return nil
		}); err != nil {
			return fmt.Errorf("内置镜像准备失败，请检查可用空间和首装包：%w", err)
		}
	} else {
		if err := downloadLiteImage(s.operationContext(), cache, plan, job, transport); err != nil {
			return err
		}
		prepareLitePackages(s.operationContext(), cache, plan.Host.Arch, job, transport)
	}
	if err := s.operationContext().Err(); err != nil {
		return err
	}
	if err := s.prepareGuestProfile(input.GuestProfile, "debian-13"); err != nil {
		return err
	}
	return writePrivate(filepath.Join(s.profile, "initialization.json"), initializationRecord{Version: 1, MediaReady: true, CLIChosen: state.CLIChosen, DeferCLI: state.DeferCLI})
}
