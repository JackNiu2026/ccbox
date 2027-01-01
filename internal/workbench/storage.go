package workbench

import (
	"errors"
	"fmt"
	"net/http"
	"os"
	"runtime"
	"strings"

	"github.com/sylvinus/agent-vm/internal/cage"
	"github.com/sylvinus/agent-vm/internal/containerenv"
	"github.com/sylvinus/agent-vm/internal/diagnostics"
	"github.com/sylvinus/agent-vm/internal/guestos"
	"github.com/sylvinus/agent-vm/internal/host"
)

func (s *Server) localVMStorage() bool {
	return !s.clientOnly && !containerenv.Configured(s.profile)
}

type storageRecoveryView struct {
	Required      bool   `json:"required"`
	Error         string `json:"error,omitempty"`
	RepairAllowed bool   `json:"repair_allowed"`
}

func (s *Server) storageRecoveryStatusLocked() storageRecoveryView {
	return storageRecoveryView{
		Required: s.storageRecoveryError != "", Error: s.storageRecoveryError,
		RepairAllowed: s.storageRecoveryError != "" && s.windowsGuest != nil && runtime.GOOS == "windows",
	}
}

func (s *Server) storageRecoveryStatus() storageRecoveryView {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.storageRecoveryStatusLocked()
}

func (s *Server) requireStorageReady() error {
	state := s.storageRecoveryStatus()
	if state.Required {
		return fmt.Errorf("环境存储待恢复，请在设置中恢复后继续。%s", state.Error)
	}
	return nil
}

func (s *Server) failStorageRecovery(err error) error {
	s.mu.Lock()
	s.storageRecoveryError = err.Error()
	s.ready = false
	s.mu.Unlock()
	diagnostics.Log("error", "storage", "environment storage recovery failed: "+err.Error())
	return err
}

// Recovery keeps local account access and host diagnostics available. Guest
// reads can also create sessions, so admission names the host-only reads.
func storageRecoveryRoute(r *http.Request) bool {
	path := r.URL.Path
	if !strings.HasPrefix(path, "/api/") || strings.HasPrefix(path, "/api/account/") || strings.HasPrefix(path, "/api/diagnostics") {
		return true
	}
	switch path {
	case "/api/account", "/api/session", "/api/launch", "/api/handoff", "/api/remote/manifest", "/api/environment/storage/recover", "/api/desktop-license":
		return true
	}
	if r.Method == http.MethodGet {
		switch path {
		case "/api/status", "/api/settings", "/api/appearance", "/api/favorites", "/api/proxy", "/api/agent/routes", "/api/environment/storage", "/api/environment/initialization":
			return true
		}
	}
	return false
}

func (s *Server) recoverEnvironmentStorage(w http.ResponseWriter, r *http.Request) {
	if !s.localVMStorage() {
		http.Error(w, "请在虚拟机所在电脑上恢复环境存储", http.StatusConflict)
		return
	}
	if !s.storageRecoveryStatus().Required {
		http.Error(w, "当前环境存储无需恢复", http.StatusConflict)
		return
	}
	var input struct {
		Repair bool `json:"repair"`
	}
	if !readJSON(w, r, &input) {
		return
	}
	s.launch(w, "storage-recovery", func() error {
		if input.Repair {
			s.setMessage("正在修复 Windows 系统助手，请完成系统授权…")
			kit, _ := s.nativeComponentKit()
			if err := guestos.RepairWindowsHostManager(s.operationContext(), s.profile, kit, s.jobs.execution(), s.jobs.execution()); err != nil {
				return s.failStorageRecovery(executionFailure("修复 Windows 系统助手", err, s.jobs.snapshot().Log))
			}
		}
		s.setMessage("正在恢复环境存储并检查数据位置…")
		if err := guestos.RecoverWindowsStorage(s.operationContext(), s.profile); err != nil {
			return s.failStorageRecovery(err)
		}
		if _, err := cage.GetStorageLocation(s.profile); err != nil {
			return s.failStorageRecovery(err)
		}
		if s.windowsGuest != nil {
			binding, err := guestos.LoadWindowsProfile(s.profile)
			if err != nil {
				return s.failStorageRecovery(err)
			}
			if binding == nil || binding.VMID != s.windowsGuest.VMID || binding.GUIUserSID != s.windowsGuest.GUIUserSID {
				return s.failStorageRecovery(errors.New("Windows 客机绑定已改变，请重新打开原工作台后恢复"))
			}
		}
		if err := s.prepareEnvironment(); err != nil {
			return s.failStorageRecovery(err)
		}
		s.mu.Lock()
		s.storageRecoveryError = ""
		s.mu.Unlock()
		s.setMessage("环境存储已恢复，可以启动环境")
		return nil
	})
}

type missingStorageView struct {
	cage.StorageLocation
	Error              string `json:"error"`
	SuggestedDirectory string `json:"suggested_directory,omitempty"`
}

func (s *Server) missingStorage(location cage.StorageLocation, err error) *missingStorageView {
	suggested := cage.InitialStorageDirectory(s.exe)
	if suggested != "" && cage.ValidateStorageTarget(s.profile, suggested) != nil {
		suggested = ""
	}
	return &missingStorageView{location, err.Error(), suggested}
}

func (s *Server) environmentStorage(w http.ResponseWriter, r *http.Request) {
	if !s.localVMStorage() {
		http.Error(w, "仅本机虚拟机支持调整存储位置", http.StatusConflict)
		return
	}
	if r.Method == http.MethodGet {
		if recovery := s.storageRecoveryStatus(); recovery.Required {
			jsonReply(w, map[string]any{"recovery": recovery})
			return
		}
		location, err := cage.GetStorageLocation(s.profile)
		if errors.Is(err, cage.ErrStorageMissing) && s.macosGuest == nil && s.windowsGuest == nil {
			jsonReply(w, s.missingStorage(location, err))
			return
		}
		if err != nil {
			if errors.Is(err, cage.ErrStorageRuntimeRecovery) {
				s.failStorageRecovery(err)
				jsonReply(w, map[string]any{"recovery": s.storageRecoveryStatus()})
				return
			}
			requestError(w, err)
			return
		}
		suggested := ""
		if !location.Custom && !location.HasEnvironment {
			initialization, err := s.initializationState()
			if err != nil {
				requestError(w, err)
				return
			}
			if initialization.Required && !initialization.Started && !initialization.Prepared {
				suggested = cage.InitialStorageDirectory(s.exe)
			}
		}
		var free *int
		var diskLimit int
		// Report only the existing or suggested volume. Never probe a path supplied
		// by a browser query, or change the installation policy based on this hint.
		if !location.HasEnvironment {
			dir := location.Directory
			if suggested != "" {
				dir = suggested
			}
			if dir != "" {
				if available, ok := host.FreeGiB(dir); ok {
					free = &available
				}
			}
			diskLimit, _ = cage.ConfiguredDiskLimit(s.configPath)
		}
		jsonReply(w, struct {
			cage.StorageLocation
			FreeGiB            *int   `json:"free_gib,omitempty"`
			DiskLimitGiB       int    `json:"disk_limit_gib,omitempty"`
			SuggestedDirectory string `json:"suggested_directory,omitempty"`
		}{location, free, diskLimit, suggested})
		return
	}

	var input struct {
		Directory string `json:"directory"`
		Previous  string `json:"previous"`
		Migrate   bool   `json:"migrate"`
		Missing   bool   `json:"missing"`
	}
	if !readJSON(w, r, &input) {
		return
	}
	s.launch(w, "storage", func() error {
		if err := guestos.RecoverWindowsStorage(s.operationContext(), s.profile); err != nil {
			return s.failStorageRecovery(err)
		}
		current, err := cage.GetStorageLocation(s.profile)
		missing := input.Missing && errors.Is(err, cage.ErrStorageMissing)
		if err != nil && !missing {
			return err
		}
		if missing && (s.windowsGuest != nil || s.macosGuest != nil || s.vmRunning()) {
			return errors.New("请恢复原存储位置并停止已有环境后重试")
		}
		if current.Directory != input.Previous || current.HasEnvironment != input.Migrate || current.Missing != input.Missing {
			return errors.New("环境或存储位置已改变，请重新打开设置后再选择")
		}
		if err = cage.ValidateStorageTarget(s.profile, input.Directory); err != nil {
			if errors.Is(err, os.ErrPermission) {
				return errors.New("无法读取或写入所选存储目录，请在当前页面选择有权限的本地文件夹后重试，已有数据已保留")
			}
			return err
		}
		if err = s.validateStoragePlacement(input.Directory); err != nil {
			return err
		}
		if current.HasEnvironment {
			if err = s.stopEnvironment(); err != nil {
				return err
			}
		}
		s.setMessage("正在检查环境存储…")
		var runtime cage.StorageRuntime
		if s.windowsGuest != nil {
			runtime = guestos.WindowsStorageRuntime(s.profile)
		}
		_, err = cage.MoveStorageWithProgress(s.operationContext(), s.profile, input.Directory, current, runtime, func(p cage.StorageProgress) {
			if p.Phase == "switch" {
				s.setMessage("正在切换存储位置…")
				return
			}
			phase := "复制"
			if p.Phase == "verify" {
				phase = "校验"
			}
			s.setMessage(fmt.Sprintf("正在%s环境数据 · 逻辑大小 %.1f / %.1f GiB（实际占用取决于稀疏文件）", phase, float64(p.Bytes)/(1<<30), float64(p.Total)/(1<<30)))
		})
		if err != nil {
			if _, recoveryErr := cage.GetStorageLocation(s.profile); errors.Is(recoveryErr, cage.ErrStorageRuntimeRecovery) {
				return s.failStorageRecovery(err)
			}
		}
		if errors.Is(err, os.ErrPermission) {
			return errors.New("无法写入所选存储目录。请在当前页面选择有写入权限的本地文件夹后重试，已有数据已保留")
		}
		return err
	})
}
