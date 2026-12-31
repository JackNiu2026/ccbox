package cage

import (
	_ "embed"
	"encoding/json"
	"strings"
)

//go:embed translation-runtime.py
var translationRuntime string

// BrowserTranslationRuntime carries the host's plugin over local SSH stdin.
// Keep the adapter identical to a fresh install, including navigation guards.
func BrowserTranslationRuntime() string {
	section := func(start, end string) string {
		_, rest, ok := strings.Cut(browserAgent, start)
		part, _, found := strings.Cut(rest, end)
		if !ok || !found {
			return ""
		}
		return start + part
	}
	route := section(`      if (req.url === "/claude-reply") {`, `      if (req.url === "/assist") {`)
	seed := section("        if (!documents.has(id)) {", `        await cdp("Page.setInterceptFileChooserDialog"`)
	payload, _ := json.Marshal(map[string]string{
		"route": strings.Replace(route, "./browser-assist.mjs", "/run/ccbox-translation/browser-assist.mjs", 1),
		"seed":  seed, "assist": browserAssist, "inline": browserInline,
	})
	return translationRuntime + "\nprepare(" + string(payload) + ")\n"
}
