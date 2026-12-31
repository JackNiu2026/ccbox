package workbench

import (
	"context"
	"net/http"
	"runtime"
	"strings"
	"time"

	"github.com/sylvinus/agent-vm/internal/guestos"
)

func (s *Server) macAccountHost() bool {
	return runtime.GOOS == "darwin" && (runtime.GOARCH == "arm64" || runtime.GOARCH == "amd64") && s.localVMStorage()
}

func (s *Server) accountStatus(w http.ResponseWriter, r *http.Request) {
	jsonReply(w, s.accountView(r))
}

func (s *Server) accountView(r *http.Request) accountView {
	v := s.account.viewFor(s.hasTrustedView(r))
	v.QuickStart = !v.Exists && s.hasTrustedView(r) && s.canCreateWorkspace()
	v.MacOSAccountHost = s.macAccountHost()
	v.BackgroundRunning = s.vmRunning()
	if s.macosGuest != nil {
		v.GuestSystem = "macos"
		v.InitialMacSetup = s.macSetupPending()
		v.MacOSGuestUser = s.macosGuest.User
	}
	if v.OnlineEnabled = s.onlineEnabled(); v.OnlineEnabled {
		if record, err := s.loadOnlineRecord(); err == nil && record != nil {
			v.OnlineUsername = record.Username
		}
	}
	if s.windowsGuest != nil {
		v.GuestSystem = "windows-11"
		if s.windowsGuest.Remote() {
			v.GuestSystem = "windows-remote"
		}
	}
	if v.MacOSAccountHost && v.Unlocked && !v.MacOSCredentialsReady && v.MacOSGuestUser == "" {
		if install, err := guestos.LoadInstallation(s.profile); err == nil && install != nil {
			if previous, err := s.account.legacyMacGuestPassword(r.Context(), install.ID); err == nil && previous != "" {
				v.MacOSGuestUser = "cage"
			}
		}
	}
	return v
}

func (s *Server) accountAction(w http.ResponseWriter, r *http.Request) {
	if s.account == nil {
		http.Error(w, "本地账户尚未初始化", 503)
		return
	}
	action := r.PathValue("action")
	if action != "prepare-macos" && action != "create" && action != "unlock" && action != "profile" && action != "password" && action != "logout" && action != "suspend" && action != "device-enroll" && action != "device-revoke" && action != "device-unlock" &&
		action != "login" && action != "link" && action != "online-logout" && action != "online-reset" {
		http.NotFound(w, r)
		return
	}
	if (action == "login" || action == "link" || action == "online-logout" || action == "online-reset") && !s.onlineEnabled() {
		http.Error(w, errOnlineDisabled.Error(), http.StatusNotFound)
		return
	}
	if action != "create" && action != "unlock" && action != "device-unlock" && action != "login" && action != "online-reset" {
		if _, ok := s.account.accessFor(s.hasTrustedView(r), false); !ok {
			http.Error(w, "请先解锁 CCBox", http.StatusLocked)
			return
		}
	}
	if (action == "logout" || action == "device-enroll") && s.account.view().TrustedLocal {
		http.Error(w, "请先在本机的「设置 → 账户」设置密码", http.StatusConflict)
		return
	}
	var input struct {
		Username        string           `json:"username"`
		Contact         string           `json:"contact"`
		Password        string           `json:"password"`
		ConfirmPassword string           `json:"confirm_password"`
		OldPassword     string           `json:"old_password"`
		ResetCode       string           `json:"reset_code"`
		Avatar          string           `json:"avatar"`
		Kind            string           `json:"kind"`
		Credential      deviceCredential `json:"credential"`
	}
	if !readJSON(w, r, &input, 3<<20) {
		return
	}
	s.account.mu.Lock()
	vaultLease := s.account.vaultLease
	s.account.mu.Unlock()
	var err error
	if action == "password" || action == "prepare-macos" {
		if !s.op.TryLock() {
			http.Error(w, "环境操作仍在进行，请等待完成后设置密码", http.StatusConflict)
			return
		}
		defer s.op.Unlock()
		if s.busy() {
			http.Error(w, "环境操作仍在进行，请等待完成后设置密码", http.StatusConflict)
			return
		}
	}
	switch action {
	case "create":
		if input.Password != input.ConfirmPassword {
			http.Error(w, "两次密码不一致", 400)
			return
		}
		err = s.createWithContact("register", input.Username, input.Password, input.Avatar, input.Contact, r)
	case "login":
		err = s.createWithOnline("login", input.Username, input.Password, input.Avatar, r)
	case "link":
		if input.Kind != "register" && input.Kind != "login" {
			http.Error(w, "未知操作", http.StatusBadRequest)
			return
		}
		if input.Kind == "register" && input.Password != input.ConfirmPassword {
			http.Error(w, "两次密码不一致", http.StatusBadRequest)
			return
		}
		var reply onlineAuthReply
		if reply, err = authenticateWithContact(r.Context(), input.Kind, input.Username, input.Password, input.Contact); err == nil {
			err = s.saveOnlineSession(reply)
			if err != nil && input.Kind == "register" {
				err = errSessionUnsaved
			}
			if err == nil {
				// Publish the restored entitlement before the UI reads it. A failed
				// refresh does not undo a successful sign-in.
				if reply.Account.Active {
					_, _ = s.refreshOnlineGrant(r.Context())
				} else if s.trialView().State != "" {
					_ = s.fetchTrial(r.Context(), "check")
				}
			}
		}
	case "online-logout":
		if _, token, loadErr := s.onlineSession(); loadErr == nil && token != "" {
			ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
			_ = onlineCall(ctx, "/v1/auth/logout", token, map[string]string{}, nil)
			cancel()
		}
		err = s.clearOnlineSession()
	case "online-reset":
		if input.Password != input.ConfirmPassword {
			http.Error(w, "两次密码不一致", http.StatusBadRequest)
			return
		}
		err = onlineCall(r.Context(), "/v1/auth/reset", "", map[string]string{"username": strings.TrimSpace(input.Username),
			"code": strings.TrimSpace(input.ResetCode), "password": input.Password}, nil)
	case "prepare-macos":
		if !s.macAccountHost() || !s.hasTrustedView(r) {
			http.Error(w, "请在本机 CCBox 窗口设置共用账密", http.StatusForbidden)
			return
		}
		if input.Password != input.ConfirmPassword {
			http.Error(w, "两次密码不一致", http.StatusBadRequest)
			return
		}
		guests := map[string]macGuestCredential{}
		install, loadErr := guestos.LoadInstallation(s.profile)
		if loadErr != nil {
			requestError(w, loadErr)
			return
		}
		if s.macosGuest != nil && install == nil {
			http.Error(w, "原客机安装记录缺失，请恢复备份后继续", http.StatusConflict)
			return
		}
		if install != nil {
			previous, loadErr := s.account.savedMacGuestPassword(r.Context(), install.ID)
			if loadErr != nil {
				requestError(w, loadErr)
				return
			}
			if s.macosGuest != nil && previous == "" {
				http.Error(w, "原客机凭据缺失，请恢复加密保险箱后继续", http.StatusConflict)
				return
			}
			if previous != "" {
				user := "cage"
				if s.macosGuest != nil {
					user = s.macosGuest.User
				}
				if input.Username != user {
					http.Error(w, "请使用现有客机用户名；安装记录和原文件已保留", http.StatusConflict)
					return
				}
				guests[install.ID.String()] = macGuestCredential{Username: user, Password: previous}
			}
		}
		err = s.account.prepareMacAccount(input.Username, input.Password, guests)
	case "unlock":
		err = s.account.unlock(input.Password)
	case "profile":
		err = s.account.updateProfile(input.Username, input.Avatar)
	case "password":
		if input.Password != input.ConfirmPassword {
			http.Error(w, "两次密码不一致", 400)
			return
		}
		if err = s.changeOnlinePassword(r.Context(), input.OldPassword, input.Password); err == nil {
			err = s.account.changePassword(input.OldPassword, input.Password)
		}
	case "suspend":
		s.account.lock()
	case "device-enroll":
		var credential deviceCredential
		credential, err = s.account.enrollDevice(input.Kind)
		if err == nil {
			jsonReply(w, credential)
			return
		}
	case "device-revoke":
		err = s.account.revokeDevice(input.Kind)
	case "device-unlock":
		err = s.account.unlockDevice(input.Kind, input.Credential)
	case "logout":
		s.requestStop(w, true)
		return
	}
	if err == errSessionUnsaved {
		// Creation was committed. Keep the unlocked local view and prompt
		// only for sign-in, even when the session location is unwritable.
		jsonReply(w, struct {
			accountView
			Unsaved bool `json:"online_session_unsaved"`
		}{s.accountView(r), true})
		return
	}
	if err != nil {
		requestError(w, err)
		return
	}
	if action == "suspend" {
		s.clearBrowserVault(vaultLease)
	}
	if action == "create" || action == "login" || action == "unlock" || action == "device-unlock" {
		s.refreshOnlineGrantSoon()
	}
	if (action == "password" || action == "prepare-macos") && s.macosGuest != nil && s.vmRunning() {
		// The account write already succeeded. A failed guest update remains a
		// durable pending state, rather than reporting that the old Cage password works.
		_ = s.syncMacGuestPassword(r.Context())
	}
	s.accountStatus(w, r)
}
