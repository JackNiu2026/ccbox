package workbench

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"sync"
	"time"

	"github.com/sylvinus/agent-vm/internal/managedproxy"
)

// A saved source can be refreshed without restarting the proxy. Key latency
// data to the successful imports, not failed attempts or secrets.
func delayRevision(p managedproxy.Store) string {
	h := sha256.New()
	fmt.Fprintf(h, "%q %q %q\n", p.Revision, p.Selected, p.Chain)
	for _, source := range p.Sources {
		fmt.Fprintf(h, "%q %d %d\n", source.ID, source.Updated.UnixNano(), len(source.Nodes))
	}
	return fmt.Sprintf("%x", h.Sum(nil)[:16])
}

type delayResult struct {
	NodeID  string `json:"node_id"`
	Delay   int    `json:"delay,omitempty"`
	Failure string `json:"failure,omitempty"`
	Target  string `json:"target,omitempty"`
}

const delayTarget = "www.gstatic.com"
const alternateDelayTarget = "www.google.com"

func probeNode(ctx context.Context, profile, id, target string) (int, string) {
	var v struct {
		Delay int `json:"delay"`
	}
	err := managedproxy.API(ctx, profile, "GET", "/proxies/"+url.PathEscape(id)+"/delay?timeout=5000&url="+url.QueryEscape("https://"+target+"/generate_204"), nil, &v)
	if err != nil {
		return 0, managedproxy.DelayFailure(err)
	}
	if v.Delay <= 0 {
		return 0, "connection"
	}
	return v.Delay, ""
}

var errDelayCore = errors.New("无法连接代理核心，请重新应用线路后再测速")

// Keep the reply in request order. A deadline leaves unmeasured slots empty;
// cancellation must never turn a slow or unstarted probe into a bad node.
func probeBatch(ctx context.Context, ids []string, probe func(context.Context, string, string) (int, string)) ([]delayResult, error) {
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	rows := make([]delayResult, len(ids))
	pending := make(chan int, len(ids))
	for i := range ids {
		pending <- i
	}
	close(pending)
	var group sync.WaitGroup
	for range min(4, len(ids)) {
		group.Go(func() {
			for i := range pending {
				if ctx.Err() != nil {
					return
				}
				target := delayTarget
				delay, failure := probe(ctx, ids[i], target)
				if failure == "timeout" && ctx.Err() == nil {
					target = alternateDelayTarget
					delay, failure = probe(ctx, ids[i], target)
				}
				if ctx.Err() != nil {
					return
				}
				if failure == "core" {
					cancel(errDelayCore)
					return
				}
				rows[i] = delayResult{NodeID: ids[i], Delay: delay, Failure: failure, Target: target}
			}
		})
	}
	group.Wait()
	if errors.Is(context.Cause(ctx), errDelayCore) {
		return nil, errDelayCore
	}
	return slices.DeleteFunc(rows, func(r delayResult) bool { return r.NodeID == "" }), nil
}

func (s *Server) proxyDelay(w http.ResponseWriter, r *http.Request) {
	var in struct {
		NodeID   string   `json:"node_id"`
		NodeIDs  []string `json:"node_ids"`
		Revision string   `json:"revision"`
		BudgetMS int      `json:"budget_ms"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	batch := in.NodeIDs != nil
	if batch == (in.NodeID != "") || batch && len(in.NodeIDs) == 0 || len(in.NodeIDs) > 300 || in.BudgetMS < 0 || in.BudgetMS > 12000 {
		http.Error(w, "测速请求无效，请选择 1 到 300 个节点", http.StatusBadRequest)
		return
	}
	if batch {
		if !s.proxyBatchMu.TryLock() {
			http.Error(w, "正在测速，请稍后重试", http.StatusConflict)
			return
		}
		defer s.proxyBatchMu.Unlock()
	} else {
		in.NodeIDs = []string{in.NodeID}
	}
	p, err := managedproxy.Load(s.profile)
	if err != nil {
		requestError(w, err)
		return
	}
	const stale = "线路配置已更改，请刷新后重新测速"
	revision := delayRevision(p)
	if in.Revision != "" && revision != in.Revision {
		http.Error(w, stale, http.StatusConflict)
		return
	}
	remaining := make(map[string]bool, len(in.NodeIDs))
	for _, id := range in.NodeIDs {
		if id == "" || remaining[id] {
			http.Error(w, "测速节点为空或重复", http.StatusBadRequest)
			return
		}
		remaining[id] = true
	}
	for _, src := range p.Sources {
		for _, node := range src.Nodes {
			delete(remaining, node.ID)
		}
	}
	if len(remaining) > 0 {
		http.Error(w, "节点不存在", http.StatusBadRequest)
		return
	}
	cfg, err := loadConfig(s.configPath)
	if err != nil {
		requestError(w, err)
		return
	}
	if err = s.ensureProxyInterfaceBeforeUse(r.Context(), cfg); err != nil {
		http.Error(w, err.Error(), http.StatusServiceUnavailable)
		return
	}
	probe := s.delayProbe
	if probe == nil {
		probe = probeNode
	}
	if !batch {
		delay, failure := probe(r.Context(), s.profile, in.NodeID, delayTarget)
		if failure != "" {
			if failure == "core" {
				http.Error(w, errDelayCore.Error(), http.StatusServiceUnavailable)
				return
			}
			w.Header().Set("X-Cage-Proxy-Delay", failure)
			http.Error(w, map[string]string{"timeout": "测速超时", "unloaded": "节点未载入核心，请先应用线路", "connection": "节点连接失败"}[failure], http.StatusBadRequest)
			return
		}
		jsonReply(w, map[string]int{"delay": delay})
		return
	}
	if in.BudgetMS == 0 {
		in.BudgetMS = 12000
	}
	ctx, cancel := context.WithTimeout(r.Context(), time.Duration(in.BudgetMS)*time.Millisecond)
	defer cancel()
	rows, err := probeBatch(ctx, in.NodeIDs, func(ctx context.Context, id, target string) (int, string) { return probe(ctx, s.profile, id, target) })
	if err != nil {
		http.Error(w, err.Error(), http.StatusServiceUnavailable)
		return
	}
	if r.Context().Err() != nil {
		return
	}
	current, err := managedproxy.Load(s.profile)
	if err != nil || delayRevision(current) != revision {
		http.Error(w, stale, http.StatusConflict)
		return
	}
	jsonReply(w, map[string]any{"results": rows, "revision": revision})
}
