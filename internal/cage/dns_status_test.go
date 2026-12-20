package cage

import (
	"context"
	"encoding/json"
	"sync/atomic"
	"time"

	"github.com/miekg/dns"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestGateDNSHealth(t *testing.T) {
	g := fixtureGate(t)
	fixtureGrant(t, g)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(403) }))
	defer srv.Close()
	g.raw.client = srv.Client()
	g.raw.dnsURLs = []string{srv.URL}
	q := new(dns.Msg).SetQuestion("example.org.", dns.TypeA)
	if _, err := g.ExchangeDNS(context.Background(), q); err == nil {
		t.Fatal("expected DNS failure")
	}
	_, _ = g.ExchangeDNS(context.Background(), new(dns.Msg).SetQuestion("local.", dns.TypeAAAA))
	data, _ := json.Marshal(g.Status())
	var v struct {
		Failed bool `json:"dns_unavailable"`
	}
	if err := json.Unmarshal(data, &v); err != nil || !v.Failed {
		t.Fatal("local reply masked upstream failure")
	}
}

func TestGateDNSLateFailureCannotMaskRecovery(t *testing.T) {
	g := fixtureGate(t)
	fixtureGrant(t, g)
	slow := make(chan struct{})
	release := make(chan struct{})
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if calls.Add(1) == 1 {
			close(slow)
			select {
			case <-release:
			case <-r.Context().Done():
				return
			}
			w.WriteHeader(http.StatusForbidden)
			return
		}
		reply := new(dns.Msg)
		reply.Response = true
		b, _ := reply.Pack()
		_, _ = w.Write(b)
	}))
	defer srv.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	g.raw.client = srv.Client()
	g.raw.dnsURLs = []string{srv.URL}
	query := func() error {
		_, err := g.ExchangeDNS(ctx, new(dns.Msg).SetQuestion("example.org.", dns.TypeA))
		return err
	}
	done := make(chan error, 1)
	go func() { done <- query() }()
	select {
	case <-slow:
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	if err := query(); err != nil {
		t.Fatal(err)
	}
	close(release)
	if err := <-done; err == nil || g.Status().DNSUnavailable {
		t.Fatal("stale failure overwrote recovery")
	}
}
