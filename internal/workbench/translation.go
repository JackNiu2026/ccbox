package workbench

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/sylvinus/agent-vm/internal/license"
)

var (
	replyPath           = regexp.MustCompile("^/(chat/|code/session_)[a-zA-Z0-9_-]+/?$")
	errReplyPath        = errors.New("guest rejected conversation path")
	errReplyUnsupported = errors.New("guest lacks reply reader")
	errReplyChanged     = errors.New("guest conversation changed")
)

// Account routes bypass the general unlock gate. Scope every request to the
// originating unlocked desktop, including cancellation on account changes.
func (s *Server) translationContext(w http.ResponseWriter, r *http.Request) (context.Context, func(), bool) {
	w.Header().Set("Cache-Control", "no-store")
	trusted := s.hasTrustedView(r)
	epoch, ok := s.account.accessFor(trusted, false)
	if !trusted || !ok || epoch == nil || !s.onlineEnabled() {
		http.Error(w, "请在本机 CCBox 解锁后使用翻译", 403)
		return nil, nil, false
	}
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	stop := context.AfterFunc(epoch, cancel)
	return ctx, func() { stop(); cancel() }, true
}

func (s *Server) translate(w http.ResponseWriter, r *http.Request) {
	ctx, finish, ok := s.translationContext(w, r)
	if !ok {
		return
	}
	defer finish()
	var in struct {
		Text   string `json:"text"`
		Source string `json:"source"`
	}
	if !readJSON(w, r, &in, 16384) {
		return
	}
	if (in.Source != "zh" && in.Source != "en") || strings.TrimSpace(in.Text) == "" || utf8.RuneCountInString(in.Text) > 1600 {
		http.Error(w, "翻译请求无效", 400)
		return
	}
	// Do not hold the global account lock across a model inference.
	onlineMu.Lock()
	_, token, err := s.onlineSession()
	onlineMu.Unlock()
	if err != nil || token == "" {
		http.Error(w, "请先登录 CCBox 账户", 403)
		return
	}
	device, err := license.DeviceID()
	if err != nil {
		http.Error(w, "设备不可用", 503)
		return
	}
	var reply struct {
		Text string `json:"text"`
	}
	err = onlineCall(ctx, "/v1/account/translate", token, map[string]string{"device": device, "text": in.Text, "source": in.Source}, &reply)
	if err != nil || ctx.Err() != nil || strings.TrimSpace(reply.Text) == "" || len(reply.Text) > 8192 {
		status := 503
		if onlineCode(err) == "rate_limited" {
			status = 429
		}
		if onlineCode(err) == "translation_busy" {
			w.Header().Set("Retry-After", "1")
			status = http.StatusServiceUnavailable
		}
		if onlineCode(err) == "session" {
			status = 403
		}
		http.Error(w, "在线翻译暂不可用", status)
		return
	}
	jsonReply(w, reply)
}

type inlineBlock struct {
	Key   string `json:"key"`
	Text  string `json:"text"`
	Draft bool   `json:"draft,omitempty"`
}

type inlineSync struct {
	Session string        `json:"session"`
	Mode    string        `json:"mode"`
	Updates []inlineBlock `json:"updates"`
}

var inlineKey = regexp.MustCompile("^[a-f0-9-]{36}$")

func (s *inlineSync) valid() bool {
	if !inlineKey.MatchString(s.Session) || (s.Mode != "both" && s.Mode != "zh" && s.Mode != "off") ||
		s.Updates == nil || len(s.Updates) > 8 {
		return false
	}
	for _, v := range s.Updates {
		if !inlineKey.MatchString(v.Key) || v.Draft || len(v.Text) > 24000 {
			return false
		}
	}
	return true
}

// Only opaque block keys and plain text cross the display boundary. No
// script, selector, URL or send action can be supplied by the provider.
func (s *Server) claudeReply(w http.ResponseWriter, r *http.Request) {
	ctx, finish, ok := s.translationContext(w, r)
	if !ok {
		return
	}
	defer finish()
	var target struct {
		ID       string      `json:"id"`
		Document string      `json:"document"`
		Path     string      `json:"path"`
		Inline   *inlineSync `json:"inline,omitempty"`
		Desktop  string      `json:"desktop,omitempty"`
	}
	if !readJSON(w, r, &target, 64<<10) {
		return
	}
	start := strings.TrimSuffix(target.Path, "/")
	composer := target.Inline != nil && strings.HasPrefix(target.Path, "/") &&
		(start == "" || start == "/new" || start == "/code" || start == "/code/new")
	desktop := target.Desktop != ""
	if desktop {
		_, numbered := numberedDesktopSlot(target.Desktop)
		if target.ID != "" || target.Path != "" || target.Document != "" || target.Inline == nil || !target.Inline.valid() ||
			(target.Desktop != "default" && (!numbered || !s.allowDesktopInstance(r))) ||
			s.clientOnly || s.macosGuest != nil || s.windowsGuest != nil {
			http.Error(w, "桌面对话不可用", 400)
			return
		}
	} else if target.ID == "" || len(target.ID) > 256 || len(target.Document) > 256 || len(target.Path) > 512 ||
		(!replyPath.MatchString(target.Path) && !composer) ||
		target.Inline != nil && (target.Document == "" || !target.Inline.valid()) {
		http.Error(w, "对话不可用", 400)
		return
	}
	s.mu.Lock()
	ready, token := s.ready, s.credentials.Token
	s.mu.Unlock()
	if !ready {
		http.Error(w, "对话不可用", 409)
		return
	}
	// A restored tab may predate the browser agent's navigation listener.
	// Without a loader ID never request DOM access or trust the UI's URL.
	if !desktop && target.Document == "" {
		tabs, err := s.guestAPI(ctx, token, "GET", "/tabs", nil)
		if err != nil || ctx.Err() != nil {
			http.Error(w, "暂时无法读取回复", http.StatusConflict)
			return
		}
		if !sameReplyTab(tabs, target.ID, "", target.Path) {
			http.Error(w, "对话已切换", http.StatusGone)
			return
		}
		jsonReply(w, map[string]string{"state": "visual", "text": ""})
		return
	}
	var data []byte
	var err error
	if desktop {
		data, err = s.desktopTranslation(ctx, target.Desktop, target.Inline)
	} else {
		body, _ := json.Marshal(target)
		data, err = s.guestAPI(ctx, token, "POST", "/claude-reply", body)
	}
	if errors.Is(err, errReplyPath) {
		// Older agents reject all Code sessions. Never treat a navigation,
		// private tab or split view as permission to read another surface.
		err = errReplyChanged
		if strings.HasPrefix(target.Path, "/code/") {
			tabs, e := s.guestAPI(ctx, token, "GET", "/tabs", nil)
			if e == nil && sameReplyTab(tabs, target.ID, target.Document, target.Path) {
				err = errReplyUnsupported
			}
		}
	}
	var reply struct {
		Text     string        `json:"text"`
		Message  string        `json:"message,omitempty"`
		State    string        `json:"state,omitempty"`
		Blocks   []inlineBlock `json:"blocks,omitempty"`
		Matched  int           `json:"matched,omitempty"`
		Composer bool          `json:"composer,omitempty"`
	}
	if errors.Is(err, errReplyUnsupported) {
		http.Error(w, "客机不支持读取回复", http.StatusNotImplemented)
		return
	}
	if errors.Is(err, errReplyChanged) {
		http.Error(w, "对话已切换", http.StatusGone)
		return
	}
	if err != nil || ctx.Err() != nil || json.Unmarshal(data, &reply) != nil ||
		len(reply.Text) > 800000 || len(reply.Message) > 80 || len(reply.State) > 20 || len(reply.Blocks) > 32 {
		http.Error(w, "暂时无法读取回复", 409)
		return
	}
	for _, block := range reply.Blocks {
		if target.Inline == nil || !inlineKey.MatchString(block.Key) || len(block.Text) > 40000 {
			http.Error(w, "暂时无法读取回复", 409)
			return
		}
	}
	jsonReply(w, reply)
}

func (s *Server) desktopTranslation(ctx context.Context, instance string, in *inlineSync) ([]byte, error) {
	runtime := "/run/cage-desktop"
	if instance != "default" {
		slot, ok := numberedDesktopSlot(instance)
		if !ok {
			return nil, errReplyChanged
		}
		runtime = slot.runtime()
	}
	command, err := s.linuxTemplate("sudo -H -u cage curl -q -fsS --noproxy '*' --max-time 3 --unix-socket " +
		runtime + "/translation.sock -H 'Content-Type: application/json' --data-binary @- http://localhost/sync")
	if err != nil {
		return nil, err
	}
	body, _ := json.Marshal(in)
	// Only the validated mode and opaque session key may appear in a poll
	// command. Translation text always goes over stdin, never process args.
	if len(in.Updates) == 0 {
		return s.guestQuick(ctx, command+" <<'CCBOX_INLINE'\n"+string(body)+"\nCCBOX_INLINE")
	}
	cmd := s.sshCommand(ctx, "-T", s.sshTarget(), "--", command)
	cmd.Stdin = bytes.NewReader(body)
	out, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err = cmd.Start(); err != nil {
		return nil, err
	}
	data, readErr := io.ReadAll(io.LimitReader(out, 65537))
	if readErr != nil || len(data) > 65536 {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		return nil, errors.New("invalid translation response")
	}
	return data, cmd.Wait()
}

func sameReplyTab(data []byte, id, document, path string) bool {
	var state struct {
		Active string
		Split  any
		Tabs   []struct {
			ID, Document, Kind, URL   string
			Incognito, Blocked, Login bool
		}
	}
	if json.Unmarshal(data, &state) != nil || state.Active != id || state.Split != nil {
		return false
	}
	for _, tab := range state.Tabs {
		if tab.ID != id || tab.Document != document || tab.Kind != "web" || tab.Incognito || tab.Blocked || tab.Login {
			continue
		}
		u, err := url.Parse(tab.URL)
		return err == nil && u.User == nil && u.Scheme == "https" && u.Host == "claude.ai" && u.EscapedPath() == path
	}
	return false
}
