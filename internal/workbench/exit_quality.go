package workbench

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"time"
)

// Only the current caller's IP can be looked up. Never persist third-party
// responses, forward credentials, or use reputation to decide network access.
type ipQuality struct {
	IP           string    `json:"ip"`
	ASN          uint32    `json:"asn,omitempty"`
	Organization string    `json:"asOrganization,omitempty"`
	Score        *int      `json:"fraudScore,omitempty"`
	Residential  *bool     `json:"isResidential,omitempty"`
	Broadcast    *bool     `json:"isBroadcast,omitempty"`
	Country      string    `json:"country,omitempty"`
	Region       string    `json:"region,omitempty"`
	City         string    `json:"city,omitempty"`
	Timezone     string    `json:"timezone,omitempty"`
	Checked      time.Time `json:"checked_at"`
}

func queryIPPure(ctx context.Context, client *http.Client, ip string) (*ipQuality, error) {
	unavailable := errors.New("暂时无法获取 IPPure 数据，请稍后重试")
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://my.ippure.com/v1/info", nil)
	if err != nil {
		return nil, unavailable
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, unavailable
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, unavailable
	}
	const limit = 16 << 10
	body, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	var q ipQuality
	if err != nil || len(body) > limit || json.Unmarshal(body, &q) != nil ||
		q.Score != nil && (*q.Score < 0 || *q.Score > 100) || len(q.Organization) > 256 ||
		len(q.Country)+len(q.Region)+len(q.City)+len(q.Timezone) > 640 {
		return nil, unavailable
	}
	if q.IP != ip {
		return nil, errors.New("IPPure 返回的地址与当前出口不一致，请重新检查线路")
	}
	q.Checked = time.Now()
	return &q, nil
}

func (s *Server) exitQuality(w http.ResponseWriter, r *http.Request) {
	s.exitQualityUsing(w, r, queryIPPure)
}

func (s *Server) exitQualityUsing(w http.ResponseWriter, r *http.Request, lookup func(context.Context, *http.Client, string) (*ipQuality, error)) {
	w.Header().Set("Cache-Control", "no-store")
	if !s.hasTrustedView(r) {
		http.Error(w, "请在本机 CCBox 窗口查询出口", 403)
		return
	}
	var want exitIdentity
	if !readJSON(w, r, &want, 1024) {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 12*time.Second)
	defer cancel()
	observed, cfg, err := s.verifiedExit(ctx, want)
	if err != nil {
		http.Error(w, err.Error(), 409)
		return
	}
	client, err := exitProbeClient(cfg)
	if err != nil {
		http.Error(w, errExitChanged.Error(), 409)
		return
	}
	defer client.CloseIdleConnections()
	s.mu.Lock()
	if time.Now().Before(s.exits.nextLookup) {
		s.mu.Unlock()
		http.Error(w, "查询过于频繁，请稍后重试", 429)
		return
	}
	s.exits.nextLookup = time.Now().Add(30 * time.Second)
	version := s.safety.pauseVersion
	s.mu.Unlock()
	q, err := lookup(ctx, client, observed.IP)
	if err != nil {
		http.Error(w, err.Error(), 502)
		return
	}
	_, _, err = s.verifiedExit(ctx, want)
	s.mu.Lock()
	changed := version != s.safety.pauseVersion
	s.mu.Unlock()
	if err != nil || changed {
		http.Error(w, errExitChanged.Error(), 409)
		return
	}
	jsonReply(w, q)
}
