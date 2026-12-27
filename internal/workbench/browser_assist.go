package workbench

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
)

// The desktop pulls a single operation. A guest cannot push requests into the
// management API, choose a host path, specify a CDP method or approve a call.
type assistTarget struct {
	ID       string `json:"id"`
	Document string `json:"document"`
	URL      string `json:"url"`
}

func (t assistTarget) valid() bool {
	if t.ID == "" || len(t.ID) > 256 || t.Document == "" || len(t.Document) > 256 || len(t.URL) > 4096 {
		return false
	}
	u, err := url.Parse(t.URL)
	if err != nil || u.User != nil || u.Opaque != "" {
		return false
	}
	host := strings.ToLower(strings.TrimSuffix(u.Hostname(), "."))
	if host == "localhost" || host == "127.0.0.1" {
		switch u.Port() {
		case "3000", "4173", "5173", "8000", "8080":
			return u.Scheme == "http" || u.Scheme == "https"
		}
	}
	if u.Scheme != "https" || net.ParseIP(host) != nil || !strings.Contains(host, ".") {
		return false
	}
	for _, blocked := range []string{"localhost", "internal", "local", "claude.ai", "anthropic.com"} {
		if host == blocked || strings.HasSuffix(host, "."+blocked) {
			return false
		}
	}
	return true
}

type assistTask struct {
	Request     string `json:"request,omitempty"`
	Op          string `json:"op"`
	Ref         string `json:"ref,omitempty"`
	File        string `json:"file,omitempty"`
	Data        string `json:"data,omitempty"`
	Text        string `json:"text,omitempty"`
	Destination string `json:"destination,omitempty"`
	Delta       int    `json:"delta,omitempty"`
}

var assistRef = regexp.MustCompile(`^[0-9]{1,3}-[a-fA-F0-9]{1,12}$`)
var assistFile = regexp.MustCompile(`(?i)^[\p{L}\p{N}_ -][\p{L}\p{N}_ .-]{0,99}\.(txt|md|csv|png|pdf|jpe?g)$`)

func (a assistTask) valid() bool {
	if uuid.Validate(a.Request) != nil || len(a.Text) > 2048 || len(a.Destination) > 2048 {
		return false
	}
	if (a.Op == "type" || a.Op == "select") != (a.Text != "") || (a.Op == "open") != (a.Destination != "") ||
		(a.Op == "upload") != (a.Data != "") || (a.Op == "upload" || a.Op == "save") != (a.File != "") {
		return false
	}
	if a.File != "" && !assistFile.MatchString(a.File) {
		return false
	}
	if a.Op != "scroll" && a.Op != "wait" && a.Delta != 0 {
		return false
	}
	switch a.Op {
	case "upload":
		if len(a.Data) > 54616 {
			return false
		}
		b, e := base64.StdEncoding.DecodeString(a.Data)
		return assistRef.MatchString(a.Ref) && e == nil && len(b) > 0 && len(b) <= 40960
	case "click", "type", "select", "download":
		return assistRef.MatchString(a.Ref)
	case "save":
		return a.Ref == "" && strings.HasSuffix(strings.ToLower(a.File), ".txt")
	case "snapshot", "extract", "tabs", "open", "back", "screenshot":
		return a.Ref == ""
	case "scroll", "wait":
		return a.Ref == "" && a.Delta >= -2000 && a.Delta <= 2000
	}
	return false
}
func (a assistTask) passive() bool {
	switch a.Op {
	case "snapshot", "tabs", "extract", "wait", "scroll":
		return true
	}
	return false
}
func (a assistTask) fingerprint() [32]byte {
	b, _ := json.Marshal(a)
	return sha256.Sum256(b)
}

type assistGrant struct {
	ctx          context.Context
	cancel       context.CancelFunc
	key          string
	scope        string
	outstanding  string
	terminal     *terminalSession
	target       assistTarget
	runID        string
	pauseVersion uint64
	mu           sync.Mutex
	pending      string
	proof        [32]byte
}

func (g *assistGrant) alive() bool {
	return g.ctx.Err() == nil && g.terminal.ownsConversation()
}

func (s *Server) assistNetwork(ctx context.Context, g *assistGrant) bool {
	if !g.alive() || !s.phoneSurfaceNetwork(ctx) {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return g.runID != "" && s.safety.Gate != nil && s.safety.Gate.RunID == g.runID &&
		s.safety.pauseVersion == g.pauseVersion && !s.networkPaused && !s.closing && !s.proxyNetworkLost && s.ready
}

type assistResult struct {
	Text  string `json:"text"`
	Image string `json:"image"`
}

var errAssist = errors.New("浏览器协作不可用，请确认环境、授权页面和 Claude 终端状态")

// A scope identifies the first grant to poll a request. It is not the
// capability key used by the UI. Never send the latter to the guest.
func (s *Server) activateAssist(epoch context.Context, g *assistGrant) {
	g.scope = uuid.NewString()
	s.mu.Lock()
	if s.assist != nil {
		s.assist.cancel()
	}
	s.assist = g
	s.mu.Unlock()
	context.AfterFunc(g.ctx, func() {
		s.mu.Lock()
		if s.assist == g {
			s.assist = nil
		}
		s.mu.Unlock()

		// Wait out any in-flight poll or delivery. The account epoch, not
		// the revoked grant, bounds this cancellation-only notification.
		g.mu.Lock()
		defer g.mu.Unlock()
		if g.outstanding == "" || epoch.Err() != nil {
			return
		}
		ctx, cancel := context.WithTimeout(epoch, 5*time.Second)
		defer cancel()
		_, _ = s.assistExchange(ctx, g, "cancel", g.outstanding, assistResult{}, false)
	})
}

// Older guest helpers ignore cancellation and repeat their single pending
// request. Only its original, still outstanding grant may poll it again.
// Keep the last UUID on this terminal, never the task or the page content.
func (g *assistGrant) bindRequest(request string) bool {
	t := g.terminal
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.lastAssistRequest == request && g.outstanding != request {
		return false
	}
	t.lastAssistRequest = request
	g.outstanding = request
	return true
}

func (s *Server) assistExchange(ctx context.Context, g *assistGrant, step, request string, result assistResult, failed bool) (assistTask, error) {
	t := g.terminal
	t.mu.Lock()
	input := map[string]any{"action": "browser", "cli_id": t.assistCLI, "connection": t.connectionID, "step": step, "request": request, "scope": g.scope}
	workspace := t.workspace
	t.mu.Unlock()
	if step == "finish" {
		input["text"], input["image"], input["failed"] = result.Text, result.Image, failed
	}
	var response struct {
		OK   bool
		Task assistTask
	}
	record := &mobileRecord{}
	record.Workspace = workspace
	if step == "cancel" {
		if g.ctx.Err() == nil || !t.ownsConversation() || g.scope == "" || request == "" || request != g.outstanding {
			return assistTask{}, errAssist
		}
	} else if !g.alive() {
		return assistTask{}, errAssist
	}
	if ctx.Err() != nil || s.windowsConversationInput(record, input) != nil ||
		s.runCLIChannel(ctx, "rpc", input, &response) != nil || !response.OK {
		return assistTask{}, errAssist
	}
	if step == "poll" && uuid.Validate(response.Task.Request) == nil {
		if !g.bindRequest(response.Task.Request) {
			return assistTask{}, nil
		}
	} else if step == "finish" || step == "cancel" {
		g.outstanding = ""
	}
	return response.Task, nil
}

// Approval is scoped to the terminal's own project. Recheck at execution
// time, before an upload leaves the guest or a save is handed to the adapter.
func (s *Server) assistFileAllowed(workspace, op string) bool {
	if workspace == "" || isClientMountPath(workspace) || (op != "upload" && op != "save") {
		return false
	}
	if _, err := s.projectWorkspace(workspace); err != nil {
		return false
	}
	plan, err := s.filePlan()
	if err != nil || plan.Paused {
		return false
	}
	f := plan.find(workspace)
	return f != nil && f.Project && !f.Internal && (f.Mode == shareWrite || op == "upload" && f.Mode == shareRead)
}

// Reading the page may outlive the write grant. Check again immediately
// before returning any page text to the guest for exclusive creation.
func (s *Server) assistSaveResult(workspace string, result assistResult) (assistResult, bool) {
	if !s.assistFileAllowed(workspace, "save") {
		return assistResult{Text: "Project write permission changed. Request fresh approval."}, true
	}
	return result, false
}

func (s *Server) assistPage(ctx context.Context, g *assistGrant, task assistTask) (assistResult, error) {
	var result assistResult
	if !s.assistNetwork(ctx, g) {
		return result, errAssist
	}
	s.mu.Lock()
	token := s.credentials.Token
	s.mu.Unlock()
	if task.Op == "upload" || task.Op == "save" {
		g.terminal.mu.Lock()
		workspace := g.terminal.workspace
		g.terminal.mu.Unlock()
		if !s.assistFileAllowed(workspace, task.Op) {
			return result, errAssist
		}
	}
	body, _ := json.Marshal(struct {
		assistTarget
		assistTask
	}{g.target, task})
	if len(body) > 65536 || ctx.Err() != nil || !g.alive() {
		return result, errAssist
	}
	data, err := s.guestAPI(ctx, token, http.MethodPost, "/assist", body)
	if err != nil || json.Unmarshal(data, &result) != nil || len(result.Image) > 60000 || len(result.Text) > 48000 ||
		(task.Op == "screenshot") != (result.Image != "") || !g.alive() {
		return assistResult{}, errAssist
	}
	return result, nil
}

func (s *Server) allowBrowserAssist(r *http.Request) bool {
	return s.hasTrustedView(r) && s.pairedPhoneRoom(r) == nil && s.macosGuest == nil && (s.windowsGuest == nil || !s.windowsGuest.Remote())
}

// One live grant per workbench, bound to the account epoch and the actual
// terminal object. The capability is never delivered to the guest or persisted.
func (s *Server) browserAssist(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	fail := func() { http.Error(w, errAssist.Error(), http.StatusConflict) }
	if !s.allowBrowserAssist(r) {
		http.Error(w, "仅限本机工作台中的受支持客机", http.StatusForbidden)
		return
	}
	var in struct {
		Step     string       `json:"step"`
		Key      string       `json:"key"`
		Terminal string       `json:"terminal"`
		Target   assistTarget `json:"target"`
		Request  string       `json:"request"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	epoch, ok := s.account.access()
	if !ok {
		fail()
		return
	}
	if in.Step == "grant" {
		t := s.terminals.get(in.Terminal)
		if t == nil || !in.Target.valid() {
			fail()
			return
		}
		t.mu.Lock()
		eligible := t.assistCLI != "" && t.connectionID != "" && t.kind == "claude" && t.workspace != ""
		t.mu.Unlock()
		if !eligible {
			fail()
			return
		}
		lifetime, cancel := context.WithTimeout(epoch, 10*time.Minute)
		g := &assistGrant{ctx: lifetime, cancel: cancel, terminal: t, target: in.Target, key: randomToken()}
		s.mu.Lock()
		if s.safety.Gate != nil {
			g.runID = s.safety.Gate.RunID
		}
		g.pauseVersion = s.safety.pauseVersion
		s.mu.Unlock()
		if _, err := s.assistPage(r.Context(), g, assistTask{Op: "tabs"}); err != nil || r.Context().Err() != nil {
			cancel()
			http.Error(w, "请使用普通网页，并确认客机浏览器组件已更新", http.StatusConflict)
			return
		}
		s.activateAssist(epoch, g)
		jsonReply(w, map[string]string{"key": g.key})
		return
	}
	s.mu.Lock()
	g := s.assist
	if g == nil || in.Key == "" || !equalSecret(g.key, in.Key) {
		s.mu.Unlock()
		fail()
		return
	}
	if in.Step == "stop" {
		s.assist = nil
		g.cancel()
		s.mu.Unlock()
		jsonReply(w, map[string]bool{"ok": true})
		return
	}
	s.mu.Unlock()
	if !g.mu.TryLock() {
		fail()
		return
	}
	defer g.mu.Unlock()
	ctx, cancel := context.WithTimeout(r.Context(), 12*time.Second)
	stop := context.AfterFunc(g.ctx, cancel)
	defer func() { stop(); cancel() }()
	if !s.assistNetwork(ctx, g) {
		g.cancel()
		fail()
		return
	}
	if in.Step == "poll" {
		task, err := s.assistExchange(ctx, g, "poll", "", assistResult{}, false)
		if err != nil {
			fail()
			return
		}
		if task.Request == "" {
			g.pending = ""
			jsonReply(w, map[string]bool{"idle": true})
			return
		}
		if !task.valid() {
			fail()
			return
		}
		g.pending = task.Request
		g.proof = task.fingerprint()
		label := ""
		if task.Ref != "" {
			preview, err := s.assistPage(ctx, g, assistTask{Op: "preview", Ref: task.Ref})
			if err != nil {
				if _, err = s.assistExchange(ctx, g, "claim", task.Request, assistResult{}, false); err == nil {
					_, _ = s.assistExchange(ctx, g, "finish", task.Request, assistResult{Text: "Element unavailable. Refresh snapshot."}, true)
				}
				jsonReply(w, map[string]bool{"idle": true})
				return
			}
			label = preview.Text
		}
		size := 0
		if task.Data != "" {
			raw, _ := base64.StdEncoding.DecodeString(task.Data)
			size = len(raw)
		}
		task.Data = ""
		jsonReply(w, map[string]any{"task": task, "label": label, "size": size, "confirm": !task.passive()})
		return
	}
	if (in.Step != "allow" && in.Step != "deny") || in.Request == "" || in.Request != g.pending {
		fail()
		return
	}
	g.pending = ""
	task, err := s.assistExchange(ctx, g, "claim", in.Request, assistResult{}, false)
	if err != nil || !task.valid() || task.fingerprint() != g.proof {
		fail()
		return
	}
	result := assistResult{Text: "User declined this operation."}
	if in.Step == "allow" {
		result, err = s.assistPage(ctx, g, task)
		if err != nil {
			result = assistResult{Text: "Page changed, unavailable, or requires manual interaction."}
		}
	}
	failed := err != nil || in.Step == "deny"
	if !failed && !s.assistNetwork(ctx, g) {
		g.cancel()
		fail()
		return
	}
	if !failed && task.Op == "save" {
		g.terminal.mu.Lock()
		workspace := g.terminal.workspace
		g.terminal.mu.Unlock()
		result, failed = s.assistSaveResult(workspace, result)
	}
	if _, err = s.assistExchange(ctx, g, "finish", in.Request, result, failed); err != nil {
		fail()
		return
	}
	jsonReply(w, map[string]bool{"ok": !failed})
}
