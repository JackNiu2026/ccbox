package workbench

import (
	"bytes"
	"context"
	_ "embed"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"
)

//go:embed client-app-install.sh
var aiInstallWrapper string

//go:embed client-app-install.py
var aiInstallProgram string

var aiInstallScript = strings.Replace(aiInstallWrapper, "# CCBOX_INSTALL_PROGRAM", aiInstallProgram, 1)

var aiTransaction = regexp.MustCompile("^[a-f0-9]{64}$")
var errAIInstall = errors.New("客户端维护未完成，请检查官方源签名、网络、空间、包冲突和组件状态后重新检查")

type aiMaintenanceRequest struct {
	Action    string `json:"action"`
	RequestID string `json:"requestId"`
	PlanID    string `json:"planId"`
}

func aiOrigin(provider string) string {
	switch provider {
	case "codex":
		return "persistent.oaistatic.com"
	case "grok":
		return "downloads.cursor.com"
	case "antigravity":
		return "us-central1-apt.pkg.dev"
	}
	return ""
}
func (in aiMaintenanceRequest) offline() bool {
	return in.Action == "check-remove" || in.Action == "remove"
}
func (in aiMaintenanceRequest) checking() bool {
	return in.Action == "check" || in.Action == "check-remove"
}
func (in aiMaintenanceRequest) valid() bool {
	if !aiRequestID.MatchString(in.RequestID) {
		return false
	}
	switch in.Action {
	case "check", "check-remove":
		return in.PlanID == ""
	case "install", "repair", "update", "remove":
		return aiID.MatchString(in.PlanID)
	}
	return false
}
func parseAIPlan(raw string) (aiPlan, error) {
	f := strings.Fields(raw)
	if len(f) == 3 && f[0] == "REMOVE" && aiTransaction.MatchString(f[1]) && aiVersion.MatchString(f[2]) {
		return aiPlan{ID: randomToken()[:24], Version: f[2], RemoveOnly: true, transaction: f[1], expires: time.Now().Add(10 * time.Minute),
			Summary: "仅卸载已由 CCBox 管理的主包，保留登录资料和依赖。"}, nil
	}
	if len(f) != 7 || f[0] != "PLAN" || !aiTransaction.MatchString(f[1]) || !aiVersion.MatchString(f[2]) || f[6] != "true" && f[6] != "false" {
		return aiPlan{}, errAIInstall
	}
	var sizes [3]uint64
	for i, v := range f[3:6] {
		n, err := strconv.ParseUint(v, 10, 42)
		if err != nil || n == 0 {
			return aiPlan{}, errAIInstall
		}
		sizes[i] = n
	}
	return aiPlan{ID: randomToken()[:24], Version: f[2], CanUpdate: f[6] == "true", transaction: f[1], expires: time.Now().Add(10 * time.Minute),
		Summary: fmt.Sprintf("含依赖下载 %.1f MiB，安装约 %.1f MiB，共 %d 个包。", float64(sizes[0])/(1<<20), float64(sizes[1])/1024, sizes[2])}, nil
}

func (plan aiPlan) matches(c aiClient, epoch context.Context) bool {
	return epoch != nil && epoch.Err() == nil && plan.epoch == epoch && plan.previous == c.Version &&
		plan.expires.After(time.Now()) && !c.External && !c.Unavailable && c.Session == nil && (!plan.RemoveOnly || !c.Pending)
}

func (s *Server) aiMaintenance(w http.ResponseWriter, r *http.Request) {
	var in aiMaintenanceRequest
	if !readJSON(w, r, &in) {
		return
	}
	if !in.valid() {
		http.Error(w, "请先检查软件源并确认操作", 400)
		return
	}
	provider := r.PathValue("provider")
	path := r.URL.Path
	s.launchAI(w, r, "ai-client-maintenance", in.RequestID, in, func(ctx, epoch context.Context) error {
		if err := s.guardAIMaintenance(); err != nil {
			return err
		}
		state, err := s.aiSnapshot(ctx)
		if err != nil {
			return err
		}
		client := state[provider]
		if client.Unavailable {
			return errAIProbe
		}
		if client.External || client.Session != nil || in.offline() && (!client.Installed || client.Pending) {
			return errors.New("不能维护外部安装或运行中的客户端")
		}
		s.aiClients.mu.Lock()
		plan, ok := s.aiClients.plans[provider]
		if !in.checking() && (!ok || plan.ID != in.PlanID || plan.RemoveOnly != in.offline() || !plan.matches(client, epoch)) {
			s.aiClients.mu.Unlock()
			return errors.New("安装计划已失效，请重新检查")
		}
		delete(s.aiClients.plans, provider)
		s.aiClients.mu.Unlock()
		if in.checking() {
			plan = aiPlan{}
		}
		origin := aiOrigin(provider)
		previous := client.Version
		if previous == "" {
			previous = "-"
		}
		if origin == "" || previous != "-" && !aiVersion.MatchString(previous) || plan.transaction != "" && !aiTransaction.MatchString(plan.transaction) {
			return errAIInstall
		}
		free, err := s.aiHostSpace(in.offline())
		if err != nil {
			return err
		}
		script := fmt.Sprintf("provider=%s\naction=%s\nprevious=%s\nexpected=%s\nfree=%d\n", provider, in.Action, previous, plan.transaction, free) + strings.ReplaceAll(aiInstallScript, "\r\n", "\n")
		cfg, err := loadConfig(s.configPath)
		if err != nil {
			return errAIInstall
		}
		if in.offline() {
			origin = aiOfflineOrigin
			s.setMessage("正在核实本地卸载范围…")
		} else {
			s.setMessage("正在验证官方软件源和软件包变更…")
		}
		var output bytes.Buffer
		ctx, cancel := context.WithTimeout(ctx, 25*time.Minute)
		defer cancel()
		s.mu.Lock()
		s.aiClients.maintenanceCancel = cancel
		s.mu.Unlock()
		defer func() { s.mu.Lock(); s.aiClients.maintenanceCancel = nil; s.mu.Unlock() }()
		authorize := s.aiMaintenanceAuthorization(epoch, plan, in.offline(), path)
		if !authorize(ctx, false) {
			return aiInstallError("ERROR AUTH")
		}
		if !in.checking() {
			if err := writePrivate(s.maintenanceReceipt(), map[string]string{"provider": provider, "action": in.Action, "transaction": plan.transaction}); err != nil {
				return errAIInFlight
			}
		}
		if runMaintenanceOrigin(ctx, s.configPath, cfg, script, origin, authorize, &output, io.Discard) != nil {
			if !in.checking() && s.guardAIMaintenance() != nil {
				return errAIInFlight
			}
			if !authorize(ctx, false) {
				return aiInstallError("ERROR AUTH")
			}
			return aiInstallError(output.String())
		}
		if in.checking() {
			result, err := parseAIPlan(output.String())
			if err != nil || result.RemoveOnly != in.offline() {
				return aiInstallError(output.String())
			}
			if !authorize(ctx, false) {
				return aiInstallError("ERROR AUTH")
			}
			result.previous = client.Version
			result.epoch = epoch
			s.aiClients.mu.Lock()
			if s.aiClients.plans == nil {
				s.aiClients.plans = make(map[string]aiPlan)
			}
			s.aiClients.plans[provider] = result
			s.aiClients.mu.Unlock()
			return nil
		}
		if strings.TrimSpace(output.String()) != "DONE" {
			return aiInstallError(output.String())
		}
		if err := os.Remove(s.maintenanceReceipt()); err != nil {
			return errAIInFlight
		}
		state, err = s.aiSnapshot(ctx)
		if err != nil {
			return err
		}
		if c := state[provider]; c.External || c.Pending || c.Unavailable || (in.Action == "remove" && c.Installed) || (in.Action != "remove" && c.Version != plan.Version) {
			return errAIInstall
		}
		return nil
	})
}
