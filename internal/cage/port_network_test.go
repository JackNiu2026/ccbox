package cage

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestPortProxyRefusalStopsProbe(t *testing.T) {
	for _, code := range []int{407, 429} {
		var count atomic.Int32
		p := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { count.Add(1); w.WriteHeader(code) }))
		defer p.Close()
		c := DefaultConfig()
		c.ProxyURL = p.URL
		e, err := NewEgress(c)
		if err != nil {
			t.Fatal(err)
		}
		svc := exitProbeService{id: "local", name: "local", endpoint: "https://probe.invalid/"}
		_, err = probeExitIPServices(context.Background(), e.client, []exitProbeService{svc, svc}, time.Minute, "")
		if err == nil || !strings.Contains(err.Error(), strconv.Itoa(code)) || count.Load() != 1 {
			t.Errorf("status %d, attempts %d: %v", code, count.Load(), err)
		}
		tr := e.client.Transport.(*http.Transport)
		if tr.MaxConnsPerHost != 2 || tr.TLSHandshakeTimeout <= 0 {
			t.Error("unbounded resolver")
		}
	}
}
func TestPortEchoRateLimitCanFallBack(t *testing.T) {
	a := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(429) }))
	defer a.Close()
	b := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("8.8.4.4")) }))
	defer b.Close()
	ip, err := probeExitIPServices(context.Background(), a.Client(), []exitProbeService{{endpoint: a.URL}, {endpoint: b.URL}}, time.Minute, "")
	if err != nil || ip != "8.8.4.4" {
		t.Fatal(ip, err)
	}
}
