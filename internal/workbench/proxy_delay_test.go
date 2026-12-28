package workbench

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sylvinus/agent-vm/internal/managedproxy"
)

func TestProxyBatchDiscardsUpdatedSubscriptionEvenWithoutCoreRestart(t *testing.T) {
	s := testServer(t)
	p, _ := managedproxy.Load(s.profile)
	body, _ := json.Marshal(map[string]any{"node_ids": []string{p.Selected}, "revision": delayRevision(p)})
	s.delayProbe = func(context.Context, string, string, string) (int, string) {
		p.Sources[0].Updated = p.Sources[0].Updated.Add(time.Minute)
		if err := p.Save(s.profile); err != nil {
			t.Error(err)
		}
		return 5, ""
	}
	w := request(s, "POST", "/api/proxy/delay", s.origin, string(body), true)
	if w.Code != 409 || strings.Contains(w.Body.String(), "results") {
		t.Fatalf("accepted obsolete timing %d", w.Code)
	}
}

func TestProxyBatchScaleAndCancellation(t *testing.T) {
	for _, count := range []int{1, 50, 300} {
		t.Run(fmt.Sprint(count), func(t *testing.T) {
			ids := make([]string, count)
			for i := range ids {
				ids[i] = fmt.Sprint(i)
			}
			var active, peak, started atomic.Int32
			start := time.Now()
			rows, err := probeBatch(context.Background(), ids, func(ctx context.Context, id, target string) (int, string) {
				started.Add(1)
				n := active.Add(1)
				defer active.Add(-1)
				for old := peak.Load(); n > old; old = peak.Load() {
					if peak.CompareAndSwap(old, n) {
						break
					}
				}
				time.Sleep(time.Millisecond)
				return 1, ""
			})
			t.Logf("%d synthetic probes in %v, peak %d", started.Load(), time.Since(start), peak.Load())
			if err != nil || len(rows) != count || active.Load() != 0 || peak.Load() > 4 || int(started.Load()) != count {
				t.Fatal("unexpected completion")
			}
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			started.Store(0)
			rows, err = probeBatch(ctx, ids, func(ctx context.Context, id, target string) (int, string) {
				started.Add(1)
				active.Add(1)
				defer active.Add(-1)
				cancel()
				<-ctx.Done()
				return 0, "timeout"
			})
			if err != nil || len(rows) != 0 || started.Load() > 4 || active.Load() != 0 {
				t.Fatal("cancelled workers still active or reported")
			}
		})
	}
}

func TestProxyBatchValidatesBeforeMeasuring(t *testing.T) {
	s := testServer(t)
	p, _ := managedproxy.Load(s.profile)
	for _, body := range []any{
		map[string]any{"node_ids": []string{}},
		map[string]any{"node_id": p.Selected, "node_ids": []string{p.Selected}},
		map[string]any{"node_ids": []string{p.Selected, p.Selected}},
		map[string]any{"node_ids": []string{p.Selected, "missing"}},
		map[string]any{"node_ids": make([]string, 301)},
	} {
		data, _ := json.Marshal(body)
		if w := request(s, "POST", "/api/proxy/delay", s.origin, string(data), true); w.Code != 400 {
			t.Fatal(w.Code, w.Body.String())
		}
	}
	data, _ := json.Marshal(map[string]any{"node_ids": []string{p.Selected}, "revision": "stale"})
	if w := request(s, "POST", "/api/proxy/delay", s.origin, string(data), true); w.Code != 409 {
		t.Fatal(w.Code, w.Body.String())
	}
}

func TestProxyBatchMeasuresWithoutSelecting(t *testing.T) {
	s := testServer(t)
	p, _ := managedproxy.Load(s.profile)
	var list strings.Builder
	list.WriteString("proxies:\n")
	for i := range 12 {
		fmt.Fprintf(&list, "  - {name: port%d, type: http, server: 192.0.2.1, port: %d}\n", i, 2000+i)
	}
	if err := p.Import("batch", "", []byte(list.String()), "batch", 0, ""); err != nil {
		t.Fatal(err)
	}
	if err := p.Save(s.profile); err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, node := range p.Sources[len(p.Sources)-1].Nodes {
		ids = append(ids, node.ID)
	}
	var active, peak atomic.Int32
	s.delayProbe = func(ctx context.Context, profile, id, target string) (int, string) {
		n := active.Add(1)
		defer active.Add(-1)
		for old := peak.Load(); n > old; old = peak.Load() {
			if peak.CompareAndSwap(old, n) {
				break
			}
		}
		time.Sleep(10 * time.Millisecond)
		if id == ids[0] {
			return 0, "timeout"
		}
		return 52, ""
	}
	data, _ := json.Marshal(map[string]any{"node_ids": ids, "revision": delayRevision(p)})
	w := request(s, "POST", "/api/proxy/delay", s.origin, string(data), true)
	var got struct {
		Results []struct {
			ID      string `json:"node_id"`
			Delay   int
			Failure string
		}
	}
	if w.Code != http.StatusOK || json.Unmarshal(w.Body.Bytes(), &got) != nil || len(got.Results) != len(ids) {
		t.Fatal(w.Code, w.Body.String())
	}
	if peak.Load() != 4 || active.Load() != 0 {
		t.Fatal("unexpected worker count", peak.Load(), active.Load())
	}
	for i, row := range got.Results {
		if row.ID != ids[i] || i == 0 && row.Failure != "timeout" || i > 0 && row.Delay != 52 {
			t.Fatal(i, row)
		}
	}
	after, _ := managedproxy.Load(s.profile)
	if after.Selected != p.Selected || after.Revision != p.Revision {
		t.Fatal("measurement modified route")
	}
	s.delayProbe = func(context.Context, string, string, string) (int, string) { return 0, "core" }
	w = request(s, "POST", "/api/proxy/delay", s.origin, string(data), true)
	if w.Code != 503 || strings.Contains(w.Body.String(), "node_id") {
		t.Fatal("core failure labeled as node failure", w.Code, w.Body.String())
	}
}

func TestProxyBatchOnlyRetriesTargetTimeout(t *testing.T) {
	s := testServer(t)
	p, _ := managedproxy.Load(s.profile)
	body, _ := json.Marshal(map[string]any{"node_ids": []string{p.Selected}})
	calls := 0
	s.delayProbe = func(ctx context.Context, profile, id, target string) (int, string) {
		calls++
		if (calls == 1) != (target == "www.gstatic.com") {
			t.Error("unexpected test target", target)
		}
		if calls == 1 {
			return 0, "timeout"
		}
		return 12, ""
	}
	w := request(s, "POST", "/api/proxy/delay", s.origin, string(body), true)
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"target":"www.google.com"`) || calls != 2 {
		t.Fatalf("timeout fallback: %d calls, %s", calls, w.Body.String())
	}
	calls = 0
	s.delayProbe = func(ctx context.Context, profile, id, target string) (int, string) { calls++; return 0, "unloaded" }
	w = request(s, "POST", "/api/proxy/delay", s.origin, string(body), true)
	if calls != 1 || !strings.Contains(w.Body.String(), "unloaded") {
		t.Fatal("should not retry unloaded node", calls, w.Body.String())
	}
}

func TestProxyBatchDeadlineDoesNotMarkLateNodes(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	rows, err := probeBatch(ctx, []string{"ready", "late"}, func(ctx context.Context, id, target string) (int, string) {
		if id == "ready" {
			return 30, ""
		}
		<-ctx.Done()
		return 0, "core"
	})
	if err != nil || len(rows) != 1 || rows[0].NodeID != "ready" {
		t.Fatalf("partial reply: %v %v", rows, err)
	}
}
