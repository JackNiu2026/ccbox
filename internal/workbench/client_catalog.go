package workbench

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"regexp"
	"strings"
	"sync"
	"time"
)

type aiClientState struct {
	purge     aiPurgeTicket // guarded by Server.op
	login     *aiLogin
	viewers   map[string]int
	admission sync.Mutex
	receipts  []aiReceipt
	display   sync.RWMutex
	last      aiReplay // guarded by Server.op
	mu        sync.Mutex
	plans     map[string]aiPlan
}
type aiPlan struct {
	ID          string `json:"id"`
	Version     string `json:"version"`
	Summary     string `json:"summary"`
	CanUpdate   bool   `json:"canUpdate"`
	expires     time.Time
	epoch       context.Context
	transaction string
	previous    string
}
type aiSession struct {
	ID        string `json:"id"`
	ProfileID string `json:"profileId"`
}
type aiClient struct {
	Provider  string     `json:"provider"`
	Installed bool       `json:"installed"`
	Version   string     `json:"version"`
	External  bool       `json:"external"`
	Session   *aiSession `json:"session,omitempty"`
	Plan      *aiPlan    `json:"plan,omitempty"`
}

func aiClientPath(path string) bool {
	return strings.HasPrefix(path, "/api/ai-")
}

func (s *Server) registerAIClients(mux *discoverableMux) {
	for pattern, handle := range map[string]http.HandlerFunc{
		"GET /api/ai-clients":                         s.listAIClients,
		"POST /api/ai-clients/{provider}/maintenance": s.aiMaintenance,
		"POST /api/ai-clients/{provider}/open":        s.aiOpen,
		"GET /api/ai-profiles":                        s.aiProfiles,
		"POST /api/ai-profiles":                       s.aiProfiles,
		"POST /api/ai-profiles/{id}/actions":          s.aiProfiles,
		"GET /api/ai-sessions/{sid}/{action}":         s.aiDisplay,
		"POST /api/ai-sessions/{sid}/{action}":        s.aiDisplay,
	} {
		mux.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Cache-Control", "no-store")
			if !s.allowDesktopInstance(r) || s.pairedPhoneRoom(r) != nil || (r.PathValue("provider") != "" && !aiProvider(r.PathValue("provider"))) {
				http.NotFound(w, r)
				return
			}
			if os.Getenv("CCBOX_DISABLE_AI_CLIENTS") == "1" && !(r.Method == "POST" && r.PathValue("action") == "actions") {
				if r.URL.Path == "/api/ai-clients" {
					jsonReply(w, map[string]any{"supported": false, "clients": []aiClient{}})
					return
				}
				http.NotFound(w, r)
				return
			}
			if r.URL.Path != "/api/ai-clients" && !strings.HasPrefix(r.URL.Path, "/api/ai-profiles") && !s.vmRunning() {
				http.Error(w, "请先启动 CCBox 环境", 409)
				return
			}
			handle(w, r)
		})
	}
}

var errAIProbe = errors.New("无法核实客户端和会话状态，请检查客机组件或稍后重试")
var aiVersion = regexp.MustCompile("^[0-9][0-9A-Za-z.+:~_-]{0,95}$")

// Use systemd's live service identity, not a stale host-side session cache.
// Only constant package and unit names are queried. No apt refresh on GET.
const aiStatusScript = `set -eu
. /etc/os-release
test "$ID:$VERSION_ID" = debian:13
case "$(dpkg --print-architecture)" in amd64|arm64) ;; *) exit 1;; esac
for pair in codex:chatgpt antigravity:antigravity-app; do
 p=${pair%:*}; pkg=${pair#*:}
 ver=-; owner=none
 status=$(dpkg-query -W -f='${Status}' "$pkg" 2>/dev/null) || test "$?" = 1
 if [[ -n "$status" && "$status" != "deinstall ok config-files" && "$status" != "unknown ok not-installed" ]]; then
   ver=$(dpkg-query -W -f='${Version}' "$pkg")
   owner=external
   for marker in "/var/lib/ccbox-clients/$p" "/var/lib/ccbox-clients/$p.pending"; do
     if test "$status" = 'install ok installed' && test -f "$marker" && test ! -L "$marker" && test "$(stat -c %u "$marker")" = 0 && test "$(cat "$marker")" = "$ver"; then owner=managed; fi
   done
 fi
 unit=ccbox-ai-$p.service
 state=$(systemctl show "$unit" -p ActiveState --value) || test "$state" = inactive
 case "$state" in
   inactive|failed) desc=- ;;
   active) desc=$(systemctl show "$unit" -p Description --value) ;;
   *) exit 1 ;;
 esac
 printf '%s %s %s %s\n' "$p" "$ver" "$owner" "$desc"
done`

func parseAIStatus(raw string) (map[string]aiClient, error) {
	states := map[string]aiClient{}
	for _, line := range strings.Split(strings.TrimSpace(raw), "\n") {
		f := strings.Fields(line)
		if len(f) != 4 || !aiProvider(f[0]) || states[f[0]].Provider != "" {
			return nil, errAIProbe
		}
		c := aiClient{Provider: f[0]}
		if f[1] != "-" {
			if !aiVersion.MatchString(f[1]) || (f[2] != "managed" && f[2] != "external") {
				return nil, errAIProbe
			}
			c.Version = f[1]
			c.Installed = true
			c.External = f[2] == "external"
		} else if f[2] != "none" {
			return nil, errAIProbe
		}
		if f[3] != "-" {
			parts := strings.Split(f[3], ":")
			if len(parts) != 3 || parts[0] != "CCBox" || !aiID.MatchString(parts[1]) || !aiID.MatchString(parts[2]) {
				return nil, errAIProbe
			}
			c.Session = &aiSession{parts[1], parts[2]}
		}
		states[c.Provider] = c
	}
	if len(states) != 2 {
		return nil, errAIProbe
	}
	a, b := states["codex"].Session, states["antigravity"].Session
	if a != nil && b != nil && a.ID == b.ID {
		return nil, errAIProbe
	}
	return states, nil
}
func (s *Server) aiSnapshot(ctx context.Context) (map[string]aiClient, error) {
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	data, err := s.guestQuick(ctx, aiStatusScript)
	if err != nil {
		return nil, errAIProbe
	}
	return parseAIStatus(string(data))
}
func (s *Server) listAIClients(w http.ResponseWriter, r *http.Request) {
	if !s.vmRunning() {
		jsonReply(w, map[string]any{"supported": false, "reason": "请先启动 CCBox 环境", "clients": []aiClient{}})
		return
	}
	states, err := s.aiSnapshot(r.Context())
	if err != nil {
		http.Error(w, err.Error(), 503)
		return
	}
	clients := []aiClient{states["codex"], states["antigravity"]}
	epoch, _ := s.account.access()
	s.aiClients.mu.Lock()
	for i, c := range clients {
		if plan, ok := s.aiClients.plans[c.Provider]; ok && plan.matches(c, epoch) {
			clients[i].Plan = &plan
		}
	}
	s.aiClients.mu.Unlock()
	jsonReply(w, map[string]any{"supported": true, "clients": clients})
}

type aiEpochKey struct{}

type aiReceipt struct {
	id     string
	digest [32]byte
	epoch  context.Context
	job    Job
}

// Jobs outlive their submitting HTTP request, never their unlock generation.
func (s *Server) launchAI(w http.ResponseWriter, r *http.Request, kind, requestID string, input any, run func(context.Context, context.Context) error) {
	epoch, ok := r.Context().Value(aiEpochKey{}).(context.Context)
	if !ok || epoch.Err() != nil || r.Context().Err() != nil {
		http.Error(w, "请重新登录", 423)
		return
	}
	path := r.URL.Path
	s.aiClients.admission.Lock()
	defer s.aiClients.admission.Unlock()
	body, _ := json.Marshal(input)
	digest := sha256.Sum256(append(body, path...))
	for _, rec := range s.aiClients.receipts {
		if rec.epoch == epoch && rec.id == requestID {
			if rec.digest != digest {
				http.Error(w, errAIConflict.Error(), 409)
				return
			}
			if latest := s.jobs.snapshot(); latest.ID == rec.job.ID {
				jsonReply(w, latest)
			} else {
				http.Error(w, errAIConflict.Error(), 409)
			}
			return
		}
	}
	job, err := s.submitJob(kind, func() error {
		ctx, cancel := context.WithCancel(s.operationContext())
		defer cancel()
		stop := context.AfterFunc(epoch, cancel)
		defer stop()
		if epoch.Err() != nil || !s.vmRunning() || s.trialBlocked(path, "POST") {
			return errors.New("当前授权或客机状态已变化，请重新打开")
		}
		if kind != "ai-client-stop" && !s.phoneSurfaceNetwork(ctx) {
			return errors.New("请先通过网络安全检查")
		}
		return run(ctx, epoch)
	})
	if err == nil && requestID != "" {
		receipts := append(s.aiClients.receipts, aiReceipt{requestID, digest, epoch, job})
		s.aiClients.receipts = receipts[max(0, len(receipts)-64):]
	}
	replyJob(w, job, err)
}
