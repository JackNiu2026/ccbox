package workbench

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"regexp"
	"strings"
	"time"

	"al.essio.dev/pkg/shellescape"
)

// The dedicated TigerVNC listener offers only VncAuth. noVNC negotiates
// RFB 3.8, then the server sends a 16-byte challenge and SecurityResult.
// Ignore failed or unknown handshakes for login eligibility.
type aiViewerReader struct {
	io.Reader
	header    [34]byte
	n         int
	connected func() func()
	release   func()
}

func (v *aiViewerReader) Read(buf []byte) (int, error) {
	n, e := v.Reader.Read(buf)
	if v.n < len(v.header) {
		v.n += copy(v.header[v.n:], buf[:n])
		if v.n == len(v.header) && string(v.header[:14]) == "RFB 003.008\n\x01\x02" && bytes.Equal(v.header[30:], []byte{0, 0, 0, 0}) {
			v.release = v.connected()
		}
	}
	return n, e
}

func (s *Server) findAISession(ctx context.Context, sid string) (aiClient, error) {
	// A cached route only selects the lock and runtime. Commands always
	// check the live unit generation or address its non-reused socket.
	s.aiClients.mu.Lock()
	cached, ok := s.aiClients.routes[sid]
	s.aiClients.mu.Unlock()
	if ok {
		return cached, nil
	}
	states, err := s.aiSnapshot(ctx)
	if err != nil {
		return aiClient{}, err
	}
	for _, c := range states {
		if c.Session != nil && c.Session.ID == sid {
			return c, nil
		}
	}
	return aiClient{}, errAIConflict
}

func aiResizeScript(runtime string, width, height int) string {
	return strings.NewReplacer(desktopPhoneResizeGuard, "", "DISPLAY=:78", "DISPLAY=$(cat "+runtime+"/display)", "/run/cage-desktop/", runtime+"/").Replace(desktopResizeScript(width, height, ""))
}

var aiPassword = regexp.MustCompile("^[0-9a-f]{8}$")

func (s *Server) aiDisplay(w http.ResponseWriter, r *http.Request) {
	sid, action := r.PathValue("sid"), r.PathValue("action")
	if !aiID.MatchString(sid) {
		http.NotFound(w, r)
		return
	}
	if r.Method == "POST" && action == "actions" {
		var in struct {
			Action    string `json:"action"`
			RequestID string `json:"requestId"`
		}
		if !readJSON(w, r, &in) {
			return
		}
		if in.Action == "begin-login" || in.Action == "cancel-login" {
			s.aiLoginAction(w, r, sid, in.Action, in.RequestID)
			return
		}
		if in.Action != "stop" {
			http.Error(w, "不支持的会话操作", 400)
			return
		}
		if in.RequestID != "" && !aiRequestID.MatchString(in.RequestID) {
			http.Error(w, "请求编号无效", 400)
			return
		}
		s.launchAI(w, r, "ai-client-stop", in.RequestID, in, func(ctx, _ context.Context) error {
			c, err := s.findAISession(ctx, sid)
			if err != nil {
				return err
			}
			lock := s.aiClients.displayLock(c.Provider)
			lock.Lock()
			defer lock.Unlock()
			return s.stopAI(ctx, c)
		})
		return
	}
	stream := r.Method == "GET" && action == "vnc"

	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	c, err := s.findAISession(ctx, sid)
	if err != nil {
		http.Error(w, err.Error(), 409)
		return
	}
	if !stream {
		lock := s.aiClients.displayLock(c.Provider)
		if !lock.TryRLock() {
			http.Error(w, errAIConflict.Error(), 409)
			return
		}
		defer lock.RUnlock()
	}
	if action == "login-status" && r.Method == "GET" {
		s.aiClients.mu.Lock()
		l := s.aiClients.login
		active := l != nil && l.session.ID == sid && l.requestID == r.URL.Query().Get("requestId")
		s.aiClients.mu.Unlock()
		jsonReply(w, map[string]bool{"active": active})
		return
	}
	if !s.ownsAIProfile(c) {
		http.Error(w, errAIConflict.Error(), 409)
		return
	}
	runtime := aiRuntime(sid)
	guard := aiGuard(c.Provider, *c.Session)
	switch {
	case stream:
		// Count viewers only after a successful RFB security result.
		streamCtx, end := context.WithCancel(r.Context())
		defer end()
		go func() {
			tick := time.NewTicker(5 * time.Second)
			defer tick.Stop()
			for {
				select {
				case <-streamCtx.Done():
					return
				case <-tick.C:
					if s.trialBlocked(r.URL.Path, "GET") {
						end()
						return
					}
				}
			}
		}()
		s.streamClaudeDesktopVNC(w, r.WithContext(streamCtx), runtime)
	case r.Method == "GET" && action == "vnc-credentials":
		data, err := s.guestQuick(ctx, guard+"cat "+runtime+"/password; echo; cat "+runtime+"/base-display-scale")
		f := strings.Fields(string(data))
		if err != nil || len(f) != 2 || !aiPassword.MatchString(f[0]) || f[1] != "1.5" && f[1] != "2" {
			http.Error(w, errAIConflict.Error(), 409)
			return
		}
		scale := 2.0
		if f[1] == "1.5" {
			scale = 1.5
		}
		jsonReply(w, map[string]any{"password": f[0], "display_scale": scale, "dynamic_scale": false})
	case r.Method == "POST" && action == "resize":
		var input struct {
			Width  int     `json:"width"`
			Height int     `json:"height"`
			Scale  float64 `json:"scale"`
		}
		if !readJSON(w, r, &input) {
			return
		}
		if input.Width < 320 || input.Height < 240 || input.Width > 8192 || input.Height > 8192 || !validDisplayDensity(input.Scale) {
			http.Error(w, "画面尺寸无效", 400)
			return
		}
		if _, err = s.guestQuick(ctx, guard+aiResizeScript(runtime, input.Width, input.Height)); err != nil {
			http.Error(w, "无法调整客户端画面", 502)
			return
		}
		jsonReply(w, map[string]bool{"ok": true})
	case r.Method == "POST" && action == "input":
		var input browserInput
		if !readJSON(w, r, &input, 65536) {
			return
		}
		if input.Target != "desktop" || input.ID != "desktop" || len(input.Text) > 16384 {
			http.Error(w, "输入目标或文字无效", 400)
			return
		}
		body, _ := json.Marshal(input)
		script := guard + `exec env HOME="$HOME/.local/share/ccbox/ai/` + c.Provider + "/" + c.Session.ProfileID + `" /usr/local/bin/cage-native-input --request`
		cmd := s.sshCommand(ctx, "-T", s.sshTarget(), "--", "exec /bin/bash -c "+shellescape.Quote(script))
		cmd.Stdin = bytes.NewReader(append(body, '\n'))
		data, err := cmd.Output()
		if err != nil || len(data) > 32768 || !json.Valid(data) {
			if input.Mode == "status" {
				jsonReply(w, map[string]bool{"available": false})
				return
			}
			http.Error(w, "客户端输入已断开，请重新点击输入框", 502)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(data)
	default:
		http.NotFound(w, r)
	}
}
