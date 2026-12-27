// Package promotion contains the small, anonymous desktop referral protocol.
// Orders, identity, licenses and checkout credentials never enter this protocol.
package promotion

import (
	"net/url"
	"regexp"
	"strings"
	"unicode"
)

const Endpoint = "/v1/account/promotions"

type Card struct {
	ID          string `json:"id"`
	Revision    int    `json:"revision"`
	Title       string `json:"title"`
	Platform    string `json:"platform"`
	Description string `json:"description"`
	Button      string `json:"button"`
	Logo        string `json:"logo,omitempty"`
	Domain      string `json:"domain"`
	Ticket      string `json:"ticket,omitempty"`
	Until       int64  `json:"until,omitempty"`
}
type Feed struct {
	Cards []Card `json:"cards"`
	Now   int64  `json:"now"`
}

var label = regexp.MustCompile("^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$")
var suffix = regexp.MustCompile("^[a-z]{2,63}$")

func ValidDomain(host string) bool {
	parts := strings.Split(host, ".")
	last := parts[len(parts)-1]
	if len(host) > 253 || len(parts) < 2 || !suffix.MatchString(last) {
		return false
	}
	switch last {
	case "localhost", "internal", "local", "home", "lan", "invalid", "test", "onion", "arpa":
		return false
	}
	for _, v := range parts {
		if !label.MatchString(v) || strings.HasPrefix(v, "xn--") {
			return false
		}
	}
	return true
}

// Match the entire HTTPS authority, including case. No userinfo, wildcard,
// alternate port or browser-specific backslash/whitespace interpretation.
func ValidTarget(raw, host string) bool {
	if !ValidDomain(host) || len(raw) > 2048 || !strings.HasPrefix(raw, "https://"+host) || strings.ContainsAny(raw, "\\\"<>#") {
		return false
	}
	if strings.IndexFunc(raw, func(r rune) bool { return r < 33 || r > 126 }) >= 0 {
		return false
	}
	u, e := url.Parse(raw)
	if e != nil || u.Scheme != "https" || u.Host != host || u.User != nil || u.Opaque != "" || strings.HasPrefix(u.Path, "//") {
		return false
	}
	decoded, e := url.PathUnescape(raw)
	return e == nil && !strings.Contains(decoded, "\\") && strings.IndexFunc(decoded, unicode.IsControl) < 0
}
