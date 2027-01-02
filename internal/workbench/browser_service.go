package workbench

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"path/filepath"
	"time"

	"github.com/sylvinus/agent-vm/internal/containerenv"
)

var (
	errBrowserNotReady = errors.New("环境尚未就绪")
	errBrowserBusy     = errors.New("环境正在执行其他操作")
)

type browserInputError struct{ error }

type browserInput struct {
	BrowserProfile string  `json:"browserProfile,omitempty"`
	Platform       string  `json:"platform,omitempty"`
	Incognito      bool    `json:"incognito,omitempty"`
	Enabled        *bool   `json:"enabled,omitempty"`
	CookieKey      string  `json:"cookieKey,omitempty"`
	Scope          string  `json:"scope,omitempty"`
	Query          string  `json:"query,omitempty"`
	Page           int     `json:"page,omitempty"`
	Left           string  `json:"left,omitempty"`
	Right          string  `json:"right,omitempty"`
	ID             string  `json:"id"`
	URL            string  `json:"url"`
	X              int     `json:"x,omitempty"`
	Y              int     `json:"y,omitempty"`
	DeltaX         int     `json:"deltaX,omitempty"`
	DeltaY         int     `json:"deltaY,omitempty"`
	Width          int     `json:"width,omitempty"`
	Height         int     `json:"height,omitempty"`
	Scale          float64 `json:"scale,omitempty"`
	Workspace      string  `json:"workspace,omitempty"`
	ProjectID      string  `json:"project_id,omitempty"`
	ProjectGrant   string  `json:"grant,omitempty"`
	Text           string  `json:"text,omitempty"`
	Mode           string  `json:"mode,omitempty"`
	Target         string  `json:"target,omitempty"`
	Session        string  `json:"session,omitempty"`
	Context        string  `json:"context,omitempty"`
	Sequence       int     `json:"sequence"`
	SelectionStart int     `json:"selectionStart,omitempty"`
	SelectionEnd   int     `json:"selectionEnd,omitempty"`
}

func (s *Server) browserClient() *browserClient {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.browserControl == nil {
		s.browserControl = newBrowserClient(s.lifetimeContextLocked())
		transport := s.browserControl.http.Transport.(*http.Transport)
		lifetime := s.browserControl.ctx
		if containerenv.Configured(s.profile) {
			transport.DialContext = func(ctx context.Context, network, _ string) (net.Conn, error) {
				environment, err := containerenv.Load(s.profile)
				if err != nil {
					return nil, err
				}
				state, err := environment.State(ctx)
				if err != nil {
					return nil, err
				}
				if !state.Ready {
					return nil, errBrowserNotReady
				}
				return (&net.Dialer{Timeout: 3 * time.Second}).DialContext(ctx, network, state.BrowserAddress)
			}
		} else {
			transport.DialContext = func(ctx context.Context, _, _ string) (net.Conn, error) {
				return s.dialGuestLoopback(ctx, lifetime, "127.0.0.1:18500")
			}
		}
	}
	return s.browserControl
}

func (s *Server) guestAPI(ctx context.Context, token, method, path string, body []byte) ([]byte, error) {
	if s.macosGuest != nil || s.windowsGuest != nil {
		return s.nativeBrowserAPI(ctx, method, path, body)
	}
	return s.browserClient().request(ctx, token, method, path, body)
}

func (s *Server) setBrowserHome(ctx context.Context, token, home string) error {
	body, _ := json.Marshal(map[string]string{"url": home})
	_, err := s.guestAPI(ctx, token, http.MethodPost, "/homepage", body)
	return err
}

// Resolve only stable, locally registered identities. Never accept an email,
// user-supplied directory or another provider's account as a browser profile.
func (s *Server) browserAccountAllowed(platform, id string) bool {
	if !aiID.MatchString(id) {
		return false
	}
	if platform == "claude" {
		s.claudeAccounts.mu.Lock()
		defer s.claudeAccounts.mu.Unlock()
		list, err := s.loadClaudeAccounts()
		if err != nil {
			return false
		}
		for _, a := range list.Accounts {
			if a.ID == id {
				return a.Status != "duplicate"
			}
		}
		return false
	}
	idx, err := loadAIIndex(s.profile)
	if err != nil {
		return false
	}
	p := idx.find(id)
	return p != nil && p.Provider == platform && !p.Archived && !p.Purging
}

func (s *Server) browserAction(ctx context.Context, action string, input *browserInput) ([]byte, error) {
	s.mu.Lock()
	ready, token := s.ready, s.credentials.Token
	s.mu.Unlock()
	if !ready {
		return nil, errBrowserNotReady
	}
	method := http.MethodGet
	var body []byte
	if input != nil {
		method = http.MethodPost
		if action == "download-retry" && (s.macosGuest != nil || s.windowsGuest != nil) {
			if handled, err := s.retryNativeDownload(input.ID); handled {
				return []byte(`{"ok":true}`), err
			}
		}
		if action == "cookies" && (input.ID == "" ||
			(input.Mode != "list" && input.Mode != "details" && input.Mode != "delete" && input.Mode != "clear") ||
			(input.Scope != "site" && input.Scope != "all") || len(input.Query) > 800 || input.Page < 0 ||
			((input.Mode == "delete" || input.Mode == "details") && len(input.CookieKey) != 64)) {
			return nil, browserInputError{errors.New("Cookie 操作或目标标签无效")}
		}
		if (action == "copy-context" || action == "copy" || action == "cut") && (input.ID == "" || !validInputToken(input.Context)) {
			return nil, browserInputError{errors.New("复制操作或目标标签无效")}
		}
		if action == "resize" && !validDisplayDensity(input.Scale) {
			return nil, browserInputError{errors.New("画面像素密度无效")}
		}
		if action == "wheel" {
			// Only the Linux guest's controller scrolls a page by a distance.
			// The native displays take it inside their own display stream.
			if s.macosGuest != nil || s.windowsGuest != nil || !validWheel(input) {
				return nil, browserInputError{errors.New("滚动位置或距离无效")}
			}
			body, _ := json.Marshal(map[string]int{"x": input.X, "y": input.Y, "deltaX": input.DeltaX, "deltaY": input.DeltaY})
			return s.guestAPI(ctx, token, method, "/wheel", body)
		}
		if action == "insert-text" && (input.ID == "" || input.Text == "" || len(input.Text) > 8192) {
			return nil, browserInputError{errors.New("输入文字或目标标签无效")}
		}
		if action == "ime" {
			selectionLimit := 0
			for _, char := range input.Text {
				selectionLimit++
				if char > 0xffff {
					selectionLimit++
				}
			}
			validMode := input.Mode == "status" || input.Mode == "begin" || input.Mode == "update" || input.Mode == "commit" || input.Mode == "cancel"
			validTarget := input.Target == "browser" && input.ID != "" || input.Target == "desktop" && input.ID == "desktop"
			validSession := input.Mode == "status" || validInputToken(input.Session)
			if !validTarget || !validMode || !validSession || input.Mode == "begin" && !validInputToken(input.Context) || input.Sequence < 0 || len(input.Text) > 8192 || input.SelectionStart < 0 || input.SelectionEnd < input.SelectionStart || input.SelectionEnd > selectionLimit {
				return nil, browserInputError{errors.New("输入法组合状态无效")}
			}
		}
		if action == "new" && input.URL == "" {
			s.mu.Lock()
			input.URL = browserHomeURL(s.preferences)
			s.mu.Unlock()
		}
		if input.BrowserProfile != "" && input.Platform == "" {
			return nil, browserInputError{errors.New("缺少浏览器平台")}
		}
		if input.Platform != "" {
			if action != "new" || input.Incognito {
				return nil, browserInputError{errors.New("平台浏览器请求无效")}
			}
			switch input.Platform {
			case "claude", "codex", "antigravity", "grok":
			default:
				return nil, browserInputError{errors.New("不支持的浏览器用户")}
			}
			if s.macosGuest != nil || s.windowsGuest != nil {
				return nil, browserInputError{errors.New("当前客机不支持独立平台浏览器，请切换至 Linux 环境")}
			}
			// An older agent ignores unknown fields on /new. Use a distinct
			// endpoint so it can never silently open a shared browser profile.
			action = "platform-new"
			if input.BrowserProfile != "" {
				if !s.browserAccountAllowed(input.Platform, input.BrowserProfile) {
					return nil, browserInputError{errors.New("浏览器账号已变更，请刷新账号管理后重试")}
				}
				// The platform-only agent ignores the profile field on /platform-new.
				action = "platform-account-new"
			}
		}
		if action == "editor" || action == "editor-restart" {
			if !s.op.TryLock() {
				return nil, errBrowserBusy
			}
			defer s.op.Unlock()
			s.mu.Lock()
			closing := s.closing
			s.mu.Unlock()
			if closing {
				return nil, errJobsClosed
			}
			workspace, err := s.connectProject(input.Workspace, false)
			if err != nil {
				return nil, browserInputError{err}
			}
			input.Workspace = guestPath(workspace)
			if s.macosGuest != nil {
				if isClientMountPath(workspace) {
					return nil, browserInputError{errors.New("请先打开并授权本机项目")}
				}
				input.Workspace = filepath.Base(macOSProjectPath(s.macosGuest.User, workspace))
			} else if s.windowsGuest != nil {
				project, err := s.windowsProjectForHost(workspace)
				if err != nil {
					return nil, browserInputError{err}
				}
				input.Workspace = project.Path
				input.ProjectID = project.ID
				input.ProjectGrant = project.Grant
			}
		}
		body, _ = json.Marshal(input)
	}
	data, err := s.guestAPI(ctx, token, method, "/"+action, body)
	if err != nil {
		return nil, err
	}
	if action == "tabs" {
		data, err = s.browserStateForHost(data)
	}
	if len(data) > browserResponseLimit {
		return nil, errors.New("浏览器响应超出大小限制")
	}
	return data, err
}

// browserWheelLimit bounds a position and a scrolled distance, both in
// framebuffer pixels. The display itself is at most this wide and high.
const browserWheelLimit = 8192

func validWheel(input *browserInput) bool {
	within := func(value, low int) bool { return value >= low && value <= browserWheelLimit }
	return within(input.X, 0) && within(input.Y, 0) && within(input.DeltaX, -browserWheelLimit) &&
		within(input.DeltaY, -browserWheelLimit) && (input.DeltaX != 0 || input.DeltaY != 0)
}

func validInputToken(value string) bool {
	if len(value) != 32 {
		return false
	}
	for _, char := range value {
		if !(char >= '0' && char <= '9' || char >= 'a' && char <= 'f') {
			return false
		}
	}
	return true
}

func (s *Server) subscribeBrowser(ctx context.Context) (io.ReadCloser, error) {
	s.mu.Lock()
	ready, token := s.ready, s.credentials.Token
	s.mu.Unlock()
	if !ready {
		return nil, errBrowserNotReady
	}
	if s.macosGuest != nil || s.windowsGuest != nil {
		return s.subscribeNativeBrowser(ctx), nil
	}
	return s.browserClient().events(ctx, token)
}
