package workbench

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"os/exec"
	"strings"
	"testing"
	"time"
)

const (
	aiA = "00000000000000000000000a"
	aiB = "00000000000000000000000b"
	aiS = "00000000000000000000000c"
)

func TestAIStatusRejectsAmbiguousSessionOwnership(t *testing.T) {
	good := "codex 1.0-1 managed CCBox:" + aiS + ":" + aiA + "\nantigravity 2.42.3 external -\ngrok - none -\n"
	states, err := parseAIStatus(good)
	if err != nil || states["codex"].Session.ProfileID != aiA || !states["antigravity"].External {
		t.Fatal(err, states)
	}
	for _, bad := range []string{
		"", strings.Replace(good, "grok - none -", "", 1),
		strings.Replace(good, "grok - none -", "grok 3.37 managed CCBox:"+aiS+":"+aiB, 1),
		good + good, strings.Replace(good, "codex", "claude", 1), strings.Replace(good, "1.0-1", "1;date", 1),
		strings.Replace(good, aiA, "../../data", 1), strings.Replace(good, "external -", "external CCBox:"+aiS+":"+aiB, 1),
	} {
		if _, err := parseAIStatus(bad); err == nil {
			t.Fatal(bad)
		}
	}
}

func TestAISwitchRequiresActiveGenerationAndOwner(t *testing.T) {
	idx := aiIndex{Version: 1, Defaults: map[string]string{}, Profiles: []aiProfile{{ID: aiA, Provider: "codex", Label: "A"}, {ID: aiB, Provider: "codex", Label: "B"}}}
	client := aiClient{Provider: "codex", Installed: true, Session: &aiSession{aiS, aiA}}
	open := aiOpenRequest{ProfileID: aiA}
	if reuse, err := open.decide(client, idx); !reuse || err != nil {
		t.Fatal(err)
	}
	open.ProfileID = aiB
	if _, err := open.decide(client, idx); err == nil {
		t.Fatal("silent switch")
	}
	open.ConfirmSwitch = true
	open.ExpectedSessionID = aiB
	if _, err := open.decide(client, idx); err == nil {
		t.Fatal("old generation")
	}
	open.ExpectedSessionID = aiS
	if reuse, err := open.decide(client, idx); reuse || err != nil {
		t.Fatal(err)
	}
	client.Session = nil
	if _, err := open.decide(client, idx); err == nil {
		t.Fatal("disappeared old session")
	}
	open = aiOpenRequest{ProfileID: aiB}
	idx.Profiles[1].Archived = true
	if _, err := open.decide(client, idx); err == nil {
		t.Fatal("archived")
	}
	idx.Profiles[1].Archived = false
	client.Provider = "antigravity"
	if _, err := open.decide(client, idx); err == nil {
		t.Fatal("wrong provider")
	}
	client.Provider = "codex"
	client.External = true
	if _, err := open.decide(client, idx); err == nil {
		t.Fatal("external installation")
	}
}

func TestAIProfileActiveAndLoginScope(t *testing.T) {
	idx := aiIndex{Version: 1, Defaults: map[string]string{}, Profiles: []aiProfile{{ID: aiA, Provider: "codex", Label: "A"}}}
	m := aiMutation{Revision: &idx.Revision, Action: "confirm"}
	if idx.apply(aiA, m, aiB) == nil || idx.apply(aiA, m, aiA) != nil || !idx.Profiles[0].Confirmed {
		t.Fatal(idx)
	}
	m.Action = "archive"
	if idx.apply(aiA, m, aiA) == nil {
		t.Fatal("archived running profile")
	}
	s := testServer(t)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	l := &aiLogin{provider: "codex", session: aiSession{aiS, aiA}, token: aiB, cancel: cancel}
	s.aiClients.login = l
	s.endAILogin(aiB)
	if ctx.Err() != nil {
		t.Fatal("cancelled other session")
	}
	s.endAILogin(aiS)
	if ctx.Err() == nil {
		t.Fatal("login still active")
	}
	for _, action := range []string{"begin", "renew", "cancel"} {
		script := l.script(action)
		for _, part := range []string{aiDescription(l.session), aiRuntime(aiS), aiB} {
			if !strings.Contains(script, part) {
				t.Fatal(script)
			}
		}
	}
}

func TestAIJobRetryAndEpoch(t *testing.T) {
	s := testServer(t)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	in := aiOpenRequest{ProfileID: aiA, RequestID: "request-test"}
	r := httptest.NewRequest("POST", "/api/ai-clients/codex/open", nil).WithContext(context.WithValue(ctx, aiEpochKey{}, ctx))
	submit := func() *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		s.launchAI(w, r, "ai-client-open", in.RequestID, in, func(context.Context, context.Context) error { return fmt.Errorf("unexpected guest operation") })
		return w
	}
	first := submit()
	var job Job
	if first.Code != 200 || json.Unmarshal(first.Body.Bytes(), &job) != nil || job.ID == "" {
		t.Fatal(first.Code, first.Body)
	}
	s.jobs.workers.Wait()
	second := submit()
	var replay Job
	if second.Code != 200 || json.Unmarshal(second.Body.Bytes(), &replay) != nil || replay.ID != job.ID || replay.Running {
		t.Fatal(second.Code, second.Body)
	}
	in.ProfileID = aiB
	if submit().Code != 409 {
		t.Fatal("reused request for another profile")
	}
	cancel()
	if submit().Code != 423 {
		t.Fatal("expired epoch admitted")
	}
}

func TestAIClientScriptSyntaxAndRouting(t *testing.T) {
	session := aiSession{aiS, aiA}
	resize := aiResizeScript(aiRuntime(aiS), 1234, 720)
	if strings.Contains(resize, "/run/cage-") || strings.Contains(resize, "DISPLAY=:78") || !strings.Contains(resize, aiRuntime(aiS)+"/display") {
		t.Fatal(resize)
	}
	for _, provider := range []string{"codex", "antigravity"} {
		cmd := aiStartCommand(provider, session)
		for _, want := range []string{"ccbox-ai-" + provider, aiRuntime(aiS), aiDescription(session), "--collect", "KillMode=control-group", "RuntimeDirectoryMode=0700"} {
			if !strings.Contains(cmd, want) {
				t.Fatal(want)
			}
		}
		if strings.Contains(cmd, "%!") || strings.Contains(cmd, "--no-sandbox") {
			t.Fatal("bad format or flags")
		}
	}
	shell := aiTestShell(t)
	for name, script := range map[string]string{"install": aiInstallScript, "session": aiSessionScript, "probe": aiStatusScript, "resize": resize, "start": aiStartCommand("codex", session)} {
		ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
		cmd := exec.CommandContext(ctx, shell, "--noprofile", "--norc", "-n")
		cmd.Stdin = strings.NewReader(script)
		data, err := cmd.CombinedOutput()
		cancel()
		if err != nil {
			t.Fatal(name, err, string(data))
		}
	}
}
