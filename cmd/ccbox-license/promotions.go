package main

import (
	"bytes"
	"crypto/rand"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"image/png"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/sylvinus/agent-vm/internal/host"
	"github.com/sylvinus/agent-vm/internal/promotion"
)

// One service process owns the directory. Keep campaigns and counters out of
// orders.sqlite and the signed entitlement ledger, even when writes fail.
type promotionManager struct {
	mu      sync.Mutex
	db      *sql.DB
	dir     string
	config  promoConfig
	tickets map[string]*promoTicket
	limiter rateLimiter
	now     func() time.Time
}
type promoConfig struct {
	Version int        `json:"version"`
	Enabled bool       `json:"enabled"`
	Domains []string   `json:"domains"`
	Items   []campaign `json:"items"`
}
type campaign struct {
	promotion.Card
	Name     string `json:"name"`
	URL      string `json:"url"`
	Status   string `json:"status"`
	Priority int    `json:"priority"`
	Start    int64  `json:"start"`
	End      int64  `json:"end"`
}
type promoTicket struct {
	id              string
	revision        int
	expires         int64
	viewed, clicked bool
}
type promoChange struct {
	Action  string   `json:"action"`
	Version int      `json:"version"`
	Enabled bool     `json:"enabled"`
	Domains []string `json:"domains"`
	Item    campaign `json:"item"`
}
type promoStat struct {
	Views       int64 `json:"views"`
	Clicks      int64 `json:"clicks"`
	TodayViews  int64 `json:"today_views"`
	TodayClicks int64 `json:"today_clicks"`
}

func registerPromotions(mux *http.ServeMux, dir string) *promotionManager {
	p := &promotionManager{dir: dir, now: time.Now, tickets: make(map[string]*promoTicket)}
	mux.HandleFunc("POST "+promotion.Endpoint, p.public)
	return p
}
func (p *promotionManager) close() {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.db != nil {
		p.db.Close()
		p.db = nil
		clear(p.tickets)
		p.config = promoConfig{}
	}
}

// Do not create a database merely because a desktop queried an unconfigured site.
func (p *promotionManager) init(write bool) error {
	if p.db != nil {
		return nil
	}
	path := filepath.Join(p.dir, "promotions.sqlite")
	if info, e := os.Lstat(path); e == nil {
		if !info.Mode().IsRegular() {
			return errors.New("invalid promotion storage")
		}
	} else if !os.IsNotExist(e) {
		return e
	} else if !write {
		return nil
	}
	f, e := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0600)
	if e != nil {
		return e
	}
	if e = f.Close(); e != nil {
		return e
	}
	if e = host.ProtectFile(path); e != nil {
		return e
	}
	db, e := sql.Open("sqlite", path)
	if e != nil {
		return e
	}
	defer func() {
		if p.db == nil {
			db.Close()
		}
	}()
	db.SetMaxOpenConns(1)
	if _, e = db.Exec(`CREATE TABLE IF NOT EXISTS config(id INTEGER PRIMARY KEY CHECK(id=1), data TEXT NOT NULL);
 CREATE TABLE IF NOT EXISTS daily(day TEXT NOT NULL, campaign TEXT NOT NULL, views INTEGER NOT NULL, clicks INTEGER NOT NULL, PRIMARY KEY(day,campaign));`); e != nil {
		return e
	}
	var raw string
	var cfg promoConfig
	if e = db.QueryRow("SELECT data FROM config WHERE id=1").Scan(&raw); e == nil {
		if e = json.Unmarshal([]byte(raw), &cfg); e != nil {
			return e
		}
	} else if !errors.Is(e, sql.ErrNoRows) {
		return e
	}
	p.config = cfg
	p.db = db
	return nil
}
func promoDay(t time.Time) string { return t.In(time.FixedZone("CST", 8*3600)).Format("2006-01-02") }
func (p *promotionManager) report(now time.Time) (any, error) {
	stats := map[string]promoStat{}
	if p.db != nil {
		rows, e := p.db.Query(`SELECT campaign,sum(views),sum(clicks),sum(iif(day=?,views,0)),sum(iif(day=?,clicks,0)) FROM daily GROUP BY campaign`, promoDay(now), promoDay(now))
		if e != nil {
			return nil, e
		}
		defer rows.Close()
		for rows.Next() {
			var id string
			var st promoStat
			if e = rows.Scan(&id, &st.Views, &st.Clicks, &st.TodayViews, &st.TodayClicks); e != nil {
				return nil, e
			}
			stats[id] = st
		}
		if e = rows.Err(); e != nil {
			return nil, e
		}
	}
	return map[string]any{"config": p.config, "stats": stats, "now": now.Unix()}, nil
}
func promoText(s string, max int) bool {
	return s != "" && s == strings.TrimSpace(s) && utf8.RuneCountInString(s) <= max && strings.IndexFunc(s, func(r rune) bool { return unicode.IsControl(r) || unicode.Is(unicode.Cf, r) }) < 0
}
func cleanPromoLogo(data string) (string, error) {
	if data == "" {
		return "", nil
	}
	const prefix = "data:image/png;base64,"
	invalid := badRequest("Logo 需为不超过 96 × 96 的 PNG 图片")
	if !strings.HasPrefix(data, prefix) || len(data) > 64<<10 {
		return "", invalid
	}
	b, e := base64.StdEncoding.DecodeString(data[len(prefix):])
	if e != nil {
		return "", invalid
	}
	cfg, e := png.DecodeConfig(bytes.NewReader(b))
	if e != nil || cfg.Width > 96 || cfg.Height > 96 {
		return "", invalid
	}
	img, e := png.Decode(bytes.NewReader(b))
	if e != nil {
		return "", invalid
	}
	var out bytes.Buffer
	if png.Encode(&out, img) != nil || out.Len() > 46<<10 {
		return "", invalid
	}
	return prefix + base64.StdEncoding.EncodeToString(out.Bytes()), nil
}
func (p *promotionManager) change(in promoChange) (string, error) {
	next := p.config
	if in.Version != next.Version {
		return "", apiError{409, "配置已变更，请刷新后重试"}
	}
	next.Items = slices.Clone(next.Items)
	item := in.Item
	index := slices.IndexFunc(next.Items, func(c campaign) bool { return c.ID == item.ID })
	switch in.Action {
	case "settings":
		if len(in.Domains) > 64 {
			return "", badRequest("最多允许 64 个域名")
		}
		for _, d := range in.Domains {
			if !promotion.ValidDomain(d) {
				return "", badRequest("请输入完整的小写域名，不包含协议、端口或路径")
			}
		}
		slices.Sort(in.Domains)
		next.Domains = slices.Compact(in.Domains)
		next.Enabled = in.Enabled
		for i, c := range next.Items {
			if c.Status == "active" && !slices.Contains(next.Domains, c.Domain) {
				next.Items[i].Status = "paused"
				next.Items[i].Revision++
			}
		}
		item.ID = ""
	case "delete":
		if index < 0 || next.Items[index].Status == "active" {
			return "", badRequest("请先停用推广再删除")
		}
		next.Items = slices.Delete(next.Items, index, index+1)
	case "save":
		if !promoText(item.Name, 48) || !promoText(item.Platform, 24) || !promoText(item.Title, 32) || !promoText(item.Button, 12) || item.Description != "" && !promoText(item.Description, 72) {
			return "", badRequest("请检查名称、平台、标题、描述和按钮文案的长度与格式")
		}
		if item.Priority < 0 || item.Priority > 999 || !slices.Contains([]string{"draft", "active", "paused"}, item.Status) || item.Start < 0 || item.End < 0 || item.Start > 253402300799 || item.End > 253402300799 || item.End != 0 && item.End <= item.Start {
			return "", badRequest("请检查状态、优先级和投放时间")
		}
		if !promotion.ValidTarget(item.URL, item.Domain) || item.Status == "active" && !slices.Contains(next.Domains, item.Domain) {
			return "", badRequest("请填写有效的 HTTPS 地址，并在启用前批准该域名")
		}
		logo, e := cleanPromoLogo(item.Logo)
		if e != nil {
			return "", e
		}
		item.Logo, item.Ticket, item.Until = logo, "", 0
		if item.ID == "" {
			if len(next.Items) >= 64 {
				return "", badRequest("最多保存 64 条推广，请先清理旧记录")
			}
			item.ID = rand.Text()
			item.Revision = 1
			next.Items = append(next.Items, item)
		} else {
			if index < 0 {
				return "", badRequest("推广不存在")
			}
			item.Revision = next.Items[index].Revision + 1
			next.Items[index] = item
		}
		slices.SortStableFunc(next.Items, func(a, b campaign) int { return b.Priority - a.Priority })
	default:
		return "", badRequest("未知推广操作")
	}
	next.Version++
	raw, e := json.Marshal(next)
	if e != nil {
		return "", e
	}
	if _, e = p.db.Exec("INSERT OR REPLACE INTO config(id,data) VALUES(1,?)", string(raw)); e != nil {
		return "", e
	}
	p.config = next
	if in.Action == "settings" {
		clear(p.tickets)
	}
	return item.ID, nil
}
func (a *adminServer) promotionsAPI(r *http.Request, _ string) (any, error) {
	p := a.promotions
	if p == nil {
		return nil, apiError{503, "推广模块未启用"}
	}
	var in promoChange
	write := r.Method == http.MethodPost
	if write {
		dec := json.NewDecoder(http.MaxBytesReader(nil, r.Body, 96<<10))
		dec.DisallowUnknownFields()
		if dec.Decode(&in) != nil || dec.Decode(new(any)) != io.EOF {
			return nil, badRequest("推广配置格式错误或过大")
		}
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	unavailable := apiError{503, "推广数据暂不可用，请稍后重试"}
	if p.init(write) != nil {
		return nil, unavailable
	}
	if write {
		id, e := p.change(in)
		if e != nil {
			var known apiError
			if errors.As(e, &known) {
				return nil, e
			}
			return nil, unavailable
		}
		a.audit.recordBy(actor(r), a.now(), "promotions."+in.Action, id, clientAddress(r))
	}
	out, e := p.report(a.now())
	if e != nil {
		return nil, unavailable
	}
	return out, nil
}
func (p *promotionManager) live(now int64) []campaign {
	var items []campaign
	if !p.config.Enabled {
		return nil
	}
	for _, c := range p.config.Items {
		if c.Status != "active" || c.Start > now || c.End != 0 && c.End <= now || !slices.Contains(p.config.Domains, c.Domain) || !promotion.ValidTarget(c.URL, c.Domain) {
			continue
		}
		items = append(items, c)
		if len(items) == 2 {
			break
		}
	}
	return items
}
func (p *promotionManager) feed(now int64, previous string) promotion.Feed {
	out := promotion.Feed{Cards: []promotion.Card{}, Now: now}
	active := p.live(now)
	if len(active) == 0 {
		return out
	}
	if len(p.tickets) >= 8192 {
		for k, t := range p.tickets {
			if t.expires <= now {
				delete(p.tickets, k)
			}
		}
		if len(p.tickets) >= 16384 {
			return out
		}
	}
	for _, c := range active {
		card := c.Card
		for _, key := range strings.Split(previous, ",") {
			t := p.tickets[key]
			if t != nil && t.id == c.ID && t.revision == c.Revision && t.expires > now {
				card.Ticket = key
				break
			}
		}
		if card.Ticket == "" {
			card.Ticket = rand.Text()
		}
		card.Until = c.End
		if p.tickets[card.Ticket] == nil {
			p.tickets[card.Ticket] = &promoTicket{id: c.ID, revision: c.Revision}
		}
		p.tickets[card.Ticket].expires = now + 900
		out.Cards = append(out.Cards, card)
	}
	return out
}
func (p *promotionManager) event(action, ticket string, now time.Time) (any, error) {
	expired := reject(410, "inactive", "推广已变更或结束，请刷新后重试")
	t := p.tickets[ticket]
	if t == nil || t.expires <= now.Unix() {
		return nil, expired
	}
	for _, c := range p.live(now.Unix()) {
		if c.ID != t.id || c.Revision != t.revision {
			continue
		}
		view, click := 0, 0
		if !t.viewed {
			view = 1
		}
		if action == "open" && !t.clicked {
			click = 1
		}
		if view+click > 0 {
			_, err := p.db.Exec(`INSERT INTO daily(day,campaign,views,clicks) VALUES(?,?,?,?)
   ON CONFLICT(day,campaign) DO UPDATE SET views=views+excluded.views,clicks=clicks+excluded.clicks`, promoDay(now), c.ID, view, click)
			if err == nil {
				t.viewed = true
				t.clicked = t.clicked || click != 0
			} else {
				log.Print("推广统计写入失败")
			}
		}
		if action == "open" {
			return map[string]string{"url": c.URL, "domain": c.Domain, "id": c.ID}, nil
		}
		return struct{}{}, nil
	}
	return nil, expired
}
func (p *promotionManager) public(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	now := p.now()
	if !p.limiter.allow(clientAddress(r), 180, time.Minute, now) {
		w.WriteHeader(429)
		return
	}
	var in struct{ Action, Target string }
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024))
	d.DisallowUnknownFields()
	if d.Decode(&in) != nil || d.Decode(new(any)) != io.EOF || in.Action != "list" && in.Action != "view" && in.Action != "open" {
		w.WriteHeader(400)
		return
	}
	out, err := func() (any, error) {
		p.mu.Lock()
		defer p.mu.Unlock()
		if e := p.init(false); e != nil {
			return nil, reject(503, "offline", "推广暂不可用")
		}
		if in.Action == "list" {
			return p.feed(now.Unix(), in.Target), nil
		}
		return p.event(in.Action, in.Target, now)
	}()
	if err != nil {
		writePublicError(w, err)
		return
	}
	writeJSON(w, 200, out)
}
