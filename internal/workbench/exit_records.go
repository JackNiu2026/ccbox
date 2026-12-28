package workbench

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/sylvinus/agent-vm/internal/cage"
	"github.com/sylvinus/agent-vm/internal/managedproxy"
)

type exitManager struct {
	records    sync.Mutex
	nextLookup time.Time // protected by Server.mu
}

// An ID names one immutable expected IP and its last explicitly saved route.
// Route IDs are only hints for the editor. They cannot authorize a session:
// even a node with the same ID may later resolve to a different exit.
type exitRecord struct {
	ID       string    `json:"id"`
	Name     string    `json:"name"`
	IP       string    `json:"ip"`
	Route    []string  `json:"route"`
	Country  string    `json:"country,omitempty"`
	Region   string    `json:"region,omitempty"`
	City     string    `json:"city,omitempty"`
	Timezone string    `json:"timezone,omitempty"`
	Verified time.Time `json:"verified_at"`
}

type exitIdentity struct {
	IP       string `json:"ip"`
	Run      string `json:"run_id"`
	Revision string `json:"revision"`
}

var errExitChanged = errors.New("出口已变化或尚未验证，请确认当前线路后重试")

// Obtain a fresh grant for the same configuration as the managed proxy.
// Neither the address to save nor the route is supplied by the caller.
func (s *Server) verifiedExit(ctx context.Context, want exitIdentity) (exitRecord, cage.Config, error) {
	var record exitRecord
	cfg, err := loadConfig(s.configPath)
	if err != nil || want.Revision == "" {
		return record, cfg, errExitChanged
	}
	// Applied checks the private config revision. The client only receives
	// the snapshot revision from GET /proxy, which also covers route edits.
	p, err := managedproxy.Applied(s.profile, cfg.ProxyURL, cfg.ProxyRevision)
	if err != nil || delayRevision(p) != want.Revision {
		return record, cfg, errExitChanged
	}
	route, err := p.Route()
	if err != nil {
		return record, cfg, errExitChanged
	}
	client, err := s.gateClient()
	if err != nil {
		return record, cfg, errExitChanged
	}
	gate, err := client.Status(ctx)
	now := time.Now()
	if err != nil || want.Run == "" || gate.RunID != want.Run || gate.Mode != cage.GateOpen || gate.Fault ||
		!gate.PolicyVerified || gate.Configuration != cfg.Fingerprint() || !gate.Until.After(now) ||
		gate.Report == nil || gate.Report.Authorizes(gate.RunID, gate.Configuration, now) != nil {
		return record, cfg, errExitChanged
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	state := s.safety
	ip, err := netip.ParseAddr(state.ExitIP)
	if err != nil || !ip.Is4() || !ip.IsGlobalUnicast() || ip.IsPrivate() || state.ExitIP != want.IP ||
		!s.ready || s.closing || s.networkPaused || s.proxyNetworkLost || s.currentNetworkErrorLocked() != "" ||
		state.Error != "" || state.Gate == nil || state.Gate.RunID != gate.RunID || state.Gate.Epoch != gate.Epoch ||
		state.Gate.Mode != cage.GateOpen || state.VerifiedAt.IsZero() || ctx.Err() != nil {
		return record, cfg, errExitChanged
	}
	record = exitRecord{IP: state.ExitIP, Route: route, Verified: state.VerifiedAt}
	if loc := s.location; loc != nil && loc.IP == state.ExitIP {
		record.Country, record.Region, record.City, record.Timezone = loc.Country, loc.Region, loc.City, loc.Timezone
	}
	return record, cfg, nil
}

type exitEdit struct {
	exitIdentity
	Action string `json:"action"`
	ID     string `json:"id"`
	Name   string `json:"name"`
}

func changeExits(entries []exitRecord, edit exitEdit, observed exitRecord) ([]exitRecord, error) {
	name := strings.TrimSpace(edit.Name)
	if (edit.Action == "rename" || edit.Action == "save") && (name == "" || utf8.RuneCountInString(name) > 48 || strings.IndexFunc(name, unicode.IsControl) >= 0) {
		return nil, errors.New("请填写 1 至 48 个字符的出口名称")
	}
	if edit.Action == "save" {
		if len(entries) >= 256 {
			return nil, errors.New("最多保存 256 个出口 IP")
		}
		for _, e := range entries {
			if e.IP == observed.IP {
				return nil, errors.New("此 IP 已保存，请查看已有记录")
			}
		}
		observed.ID, observed.Name = randomToken(), name
		return append([]exitRecord{observed}, entries...), nil
	}
	i := slices.IndexFunc(entries, func(e exitRecord) bool { return e.ID == edit.ID && e.ID != "" })
	if i < 0 {
		return nil, errors.New("未找到已保存的出口")
	}
	switch edit.Action {
	case "refresh":
		if observed.IP != entries[i].IP || observed.IP == "" {
			return nil, errExitChanged
		}
		observed.ID, observed.Name = entries[i].ID, entries[i].Name
		entries[i] = observed
	case "rename":
		entries[i].Name = name
	case "remove":
		entries = slices.Delete(entries, i, i+1)
	default:
		return nil, errors.New("不支持的出口操作")
	}
	return entries, nil
}

// Corrupt entries must not take down the route editor or allow two records
// to claim the same identifier or address.
func validExitRecords(entries []exitRecord) bool {
	if entries == nil || len(entries) > 256 {
		return false
	}
	ids, ips := map[string]bool{}, map[string]bool{}
	for _, e := range entries {
		ip, err := netip.ParseAddr(e.IP)
		if err != nil || !ip.Is4() || !ip.IsGlobalUnicast() || ip.IsPrivate() ||
			e.ID == "" || ids[e.ID] || ips[e.IP] || strings.TrimSpace(e.Name) == "" || len(e.Route) == 0 {
			return false
		}
		ids[e.ID], ips[e.IP] = true, true
	}
	return true
}

func (s *Server) exitRecords(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if !s.hasTrustedView(r) {
		http.Error(w, "请在本机 CCBox 窗口管理出口", 403)
		return
	}
	var edit exitEdit
	if r.Method == http.MethodPost && !readJSON(w, r, &edit, 2048) {
		return
	}
	s.exits.records.Lock()
	defer s.exits.records.Unlock()
	path := filepath.Join(s.profile, "exit-records.json")
	entries := []exitRecord{}
	data, err := os.ReadFile(path)
	if !os.IsNotExist(err) && (err != nil || json.Unmarshal(data, &entries) != nil || !validExitRecords(entries)) {
		http.Error(w, "无法读取出口记录，请保留原文件", 500)
		return
	}
	if r.Method == http.MethodPost {
		var observed exitRecord
		if edit.Action == "save" || edit.Action == "refresh" {
			ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
			defer cancel()
			observed, _, err = s.verifiedExit(ctx, edit.exitIdentity)
			if err != nil {
				http.Error(w, err.Error(), 409)
				return
			}
		}
		entries, err = changeExits(entries, edit, observed)
		if err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		if r.Context().Err() != nil || writePrivate(path, entries) != nil {
			http.Error(w, "无法保存出口记录", 500)
			return
		}
	}
	jsonReply(w, entries)
}
