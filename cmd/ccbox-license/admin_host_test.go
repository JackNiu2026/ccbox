package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestAdminHost(t *testing.T) {
	_, _, a := newTestAdmin(t)
	const host = "admin.ccbox.org"
	const origin = "https://" + host
	public := http.NewServeMux()
	public.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(204) })
	handler, err := a.mount(public, host)
	if err != nil {
		t.Fatal(err)
	}
	var cookie *http.Cookie
	call := func(path string, from string, want int) *httptest.ResponseRecorder {
		t.Helper()
		method := "GET"
		if from != "" {
			method = "POST"
		}
		r := httptest.NewRequest(method, path, strings.NewReader(`{"username":"operator","password":"`+goodLogin["password"]+`"}`))
		if cookie != nil {
			r.AddCookie(cookie)
		}
		r.Header.Set("Origin", from)
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("%s %s returned %d, want %d", method, path, w.Code, want)
		}
		return w
	}
	for _, page := range strings.Fields("/ /login /dashboard /users /codes /licenses /orders /products /analytics /audit /settings /updates /batches /search /reminders /security /permissions") {
		w := call(origin+page, "", 200)
		if !strings.Contains(w.Body.String(), "assets/admin.js") || !strings.Contains(w.Body.String(), "noindex") {
			t.Fatal(page)
		}
	}
	call(origin+"/assets/admin.js", "", 200)
	call(origin+"/assets/business.js", "", 200)
	call(origin+"/assets/security.js", "", 200)
	call(origin+"/assets/workspace.js", "", 200)
	call(origin+"/users?status=active", "", 200)
	call(origin+"/api/users", "", 401)
	call(origin+"/api/login", "https://ccbox.org", 403)
	call(origin+"/api/login", "http://"+host, 403)
	call(origin+"/healthz", "", 404)
	call(origin+"/api/unknown", "", 404)
	call(origin+"/admin/license/", "", 404)
	call("https://ccbox.org/healthz", "", 204)
	call("https://ccbox.org/dashboard", "", 404)
	call("https://ccbox.org/admin/license/api/session", "", 404)
	w := call(origin+"/api/login", origin, 200)
	cookie = w.Result().Cookies()[0]
	if !strings.HasPrefix(cookie.Name, "__Host-") || cookie.Path != "/" || !cookie.Secure || !cookie.HttpOnly || cookie.Domain != "" || cookie.SameSite != http.SameSiteStrictMode {
		t.Fatal("admin cookie scope")
	}
	call(origin+"/api/users", "", 200)
	call(origin+"/api/business", "", 200)
	call(origin+"/api/logout", origin, 200)
	call(origin+"/api/users", "", 401)
}

func TestInvalidAdminHost(t *testing.T) {
	for _, h := range []string{"https://admin.example.org", "admin.example.org/", "example.org:80", "user@example.org", "*.example.org", "admin.example.org?x"} {
		_, _, a := newTestAdmin(t)
		if _, err := a.mount(http.NewServeMux(), h); err == nil {
			t.Errorf("accepted %q", h)
		}
	}
}
