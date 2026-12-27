package main

import (
	"errors"
	"net/http"
	"regexp"
	"strings"
)

var adminHostname = regexp.MustCompile(`^([a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z]{2,63}$`)

// mount keeps the path-based installation available to existing self-hosted
// servers. A dedicated host never serves the desktop API or a second admin API.
func (a *adminServer) mount(public *http.ServeMux, host string) (http.Handler, error) {
	if host == "" {
		a.register(public)
		return public, nil
	}
	if len(host) > 253 || !adminHostname.MatchString(host) {
		return nil, errors.New("CCBOX_LICENSE_ADMIN_HOST must be a lowercase DNS name")
	}
	a.dedicated = true
	a.origins = []string{"https://" + host}
	admin := http.NewServeMux()
	a.register(admin)
	pages := http.NewServeMux()
	for _, path := range strings.Fields("/{$} /login /dashboard /users /codes /licenses /orders /products /analytics /audit /settings /batches /reminders /search /updates /permissions /security") {
		pages.HandleFunc("GET "+path, a.page)
	}
	// Keep internal paths intact for authorization and business reporting.
	forward := func(w http.ResponseWriter, r *http.Request) {
		req := r.Clone(r.Context())
		req.URL.Path = adminPrefix + strings.TrimPrefix(r.URL.Path, "/")
		req.URL.RawPath = ""
		admin.ServeHTTP(w, req)
	}
	pages.HandleFunc("/assets/", forward)
	pages.HandleFunc("/api/", forward)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.EqualFold(r.Host, host) {
			pages.ServeHTTP(w, r)
			return
		}
		public.ServeHTTP(w, r)
	}), nil
}

func (a *adminServer) cookieScope() (name, path string) {
	if a.dedicated {
		return "__Host-" + adminCookie, "/"
	}
	return adminCookie, adminPrefix
}
