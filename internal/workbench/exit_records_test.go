package workbench

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestExitRecordIdentity(t *testing.T) {
	obs := exitRecord{IP: "1.1.1.1", Route: []string{"relay", "out"}}
	list, err := changeExits(nil, exitEdit{Action: "save", Name: " A "}, obs)
	if err != nil || len(list) != 1 || list[0].Name != "A" || list[0].ID == "" {
		t.Fatal(list, err)
	}
	id := list[0].ID
	if _, err = changeExits(list, exitEdit{Action: "save", Name: "B"}, obs); err == nil {
		t.Fatal("duplicate IP")
	}
	obs.IP = "8.8.8.8"
	list, err = changeExits(list, exitEdit{Action: "save", Name: "B"}, obs)
	if err != nil || list[0].ID == id || len(list) != 2 {
		t.Fatal(list, err)
	}
	list, err = changeExits(list, exitEdit{Action: "rename", ID: id, Name: "C"}, obs)
	if err != nil || list[1].ID != id || list[1].IP != "1.1.1.1" || list[1].Name != "C" {
		t.Fatal(list, err)
	}
	if _, err = changeExits(list, exitEdit{Action: "refresh", ID: id}, obs); err == nil {
		t.Fatal("refresh reassigned an exit to a different IP")
	}
	list, err = changeExits(list, exitEdit{Action: "refresh", ID: id}, exitRecord{IP: "1.1.1.1", Route: []string{"new"}})
	if err != nil || list[1].ID != id || list[1].Name != "C" || list[1].Route[0] != "new" {
		t.Fatal(list, err)
	}
	list, err = changeExits(list, exitEdit{Action: "remove", ID: id}, obs)
	if err != nil || len(list) != 1 || list[0].Name != "B" {
		t.Fatal(list, err)
	}
}

func TestExitRecordsDesktopOnly(t *testing.T) {
	s := testServer(t)
	path := "/api/proxy/exits"
	if w := request(s, "GET", path, s.origin, "", true); w.Code != 403 {
		t.Fatal(w.Code)
	}
	if w := desktopRequestForTest(s, "POST", path, []byte(`{"action":"save","name":"test","ip":"1.1.1.1","run_id":"old","revision":"r"}`)); w.Code != 409 {
		t.Fatal(w.Code, w.Body.String())
	}
	if w := desktopRequestForTest(s, "POST", "/api/proxy/quality", []byte(`{"ip":"1.1.1.1"}`)); w.Code != 409 {
		t.Fatal(w.Code)
	}
	file := filepath.Join(s.profile, "exit-records.json")
	if err := writePrivate(file, []exitRecord{{ID: "a", IP: "8.8.8.8", Name: "A", Route: []string{"old"}}}); err != nil {
		t.Fatal(err)
	}
	if w := desktopRequestForTest(s, "POST", path, []byte(`{"action":"rename","id":"a","name":"B"}`)); w.Code != 200 {
		t.Fatal(w.Body.String())
	}
	w := desktopRequestForTest(s, "GET", path, nil)
	var entries []exitRecord
	if json.Unmarshal(w.Body.Bytes(), &entries) != nil || len(entries) != 1 || entries[0].Name != "B" || entries[0].ID != "a" {
		t.Fatal(w.Body.String())
	}
	if validExitRecords(append(entries, entries[0])) || validExitRecords([]exitRecord{{ID: "a", Name: "B", IP: "8.8.8.8"}}) {
		t.Fatal("duplicate or incomplete records must be rejected")
	}
	if err := os.WriteFile(file, []byte("broken"), 0600); err != nil {
		t.Fatal(err)
	}
	if w = desktopRequestForTest(s, "POST", path, []byte(`{"action":"remove","id":"a"}`)); w.Code != 500 {
		t.Fatal(w.Code)
	}
	if b, _ := os.ReadFile(file); string(b) != "broken" {
		t.Fatal("damaged records overwritten")
	}
}

func TestExitSaveVerifiesCurrentGate(t *testing.T) {
	s, gate := interfaceMonitorServer(t)
	grantTestGate(t, gate)
	s.publishGate(gate.Status())
	s.ready = true
	s.safety.ExitIP = "8.8.8.8"
	s.safety.VerifiedAt = time.Now()
	s.location = &Location{IP: "1.1.1.1", City: "stale"}
	edit := exitEdit{Action: "save", Name: "Desk", exitIdentity: exitIdentity{Run: gate.Status().RunID, IP: s.safety.ExitIP}}
	post := func(expected int) []byte {
		body, _ := json.Marshal(edit)
		w := desktopRequestForTest(s, "POST", "/api/proxy/exits", body)
		if w.Code != expected {
			t.Fatalf("%d %s", w.Code, w.Body.String())
		}
		return w.Body.Bytes()
	}
	// Round-trip the public snapshot exactly as the Lines panel does.
	var snapshot struct{ Revision string }
	view := desktopRequestForTest(s, "GET", "/api/proxy", nil)
	if view.Code != 200 || json.Unmarshal(view.Body.Bytes(), &snapshot) != nil || snapshot.Revision == "" {
		t.Fatal("missing proxy snapshot", view.Code)
	}
	edit.Revision = snapshot.Revision
	// Round-trip the quality response with an offline IPPure transport.
	payload, _ := json.Marshal(edit.exitIdentity)
	req := httptest.NewRequest("POST", s.origin+"/api/proxy/quality", bytes.NewReader(payload))
	req.Header.Set("Content-Type", "application/json")
	req.AddCookie(&http.Cookie{Name: s.cookieName() + "-desktop", Value: trustedViewProof(s.token)})
	reply := httptest.NewRecorder()
	s.exitQualityUsing(reply, req, func(ctx context.Context, client *http.Client, ip string) (*ipQuality, error) {
		client.Transport = browserTransport(func(*http.Request) (*http.Response, error) {
			return locationResponse(200, `{"ip":"8.8.8.8","fraudScore":7}`), nil
		})
		return queryIPPure(ctx, client, ip)
	})
	var result ipQuality
	if reply.Code != 200 || json.Unmarshal(reply.Body.Bytes(), &result) != nil || result.IP != edit.IP || result.Score == nil || *result.Score != 7 {
		t.Fatal(reply.Code, reply.Body.String())
	}
	quality := func(expected int) {
		body, _ := json.Marshal(edit.exitIdentity)
		w := desktopRequestForTest(s, "POST", "/api/proxy/quality", body)
		if w.Code != expected {
			t.Fatalf("quality: got %d, want %d: %s", w.Code, expected, w.Body.String())
		}
	}
	quality(429)
	edit.Revision = "stale"
	quality(409)
	post(409)
	edit.Revision = snapshot.Revision
	s.networkPaused = true
	quality(409)
	post(409)
	s.networkPaused = false
	edit.IP = "1.1.1.1"
	quality(409)
	post(409)
	edit.IP = s.safety.ExitIP
	var records []exitRecord
	body := post(200)
	if json.Unmarshal(body, &records) != nil || len(records) != 1 || records[0].City != "" || records[0].IP != edit.IP || len(records[0].Route) != 1 || strings.Contains(string(body), "secret") {
		t.Fatal(string(body))
	}
	post(400)
}

func TestExitQualityResponse(t *testing.T) {
	for _, tc := range []struct {
		body   string
		status int
		valid  bool
	}{
		{`{"ip":"1.1.1.1","fraudScore":0,"isResidential":false,"extra":"secret"}`, 200, true},
		{`{"ip":"1.1.1.1"}`, 200, true},
		{`{"ip":"8.8.8.8","fraudScore":20}`, 200, false},
		{`{"ip":"1.1.1.1","fraudScore":101}`, 200, false},
		{`{"ip":"1.1.1.1"}`, 429, false},
		{strings.Repeat(" ", 17000), 200, false},
	} {
		client := &http.Client{Transport: browserTransport(func(r *http.Request) (*http.Response, error) {
			if r.URL.String() != "https://my.ippure.com/v1/info" || r.Method != "GET" || len(r.Header) != 0 {
				t.Fatal("unexpected request")
			}
			return locationResponse(tc.status, tc.body), nil
		})}
		q, err := queryIPPure(t.Context(), client, "1.1.1.1")
		if (err == nil) != tc.valid {
			t.Fatal(q, err)
		}
		if tc.valid {
			withScore := strings.Contains(tc.body, "fraudScore")
			if (q.Score != nil) != withScore || (q.Residential != nil) != withScore || q.Checked.IsZero() {
				t.Fatal(q)
			}
			if data, _ := json.Marshal(q); strings.Contains(string(data), "secret") {
				t.Fatal("leaked extra fields")
			}
		}
	}
}
