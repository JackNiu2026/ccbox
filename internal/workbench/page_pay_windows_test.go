package workbench

import (
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestPagePayWindowsHandoff(t *testing.T) {
	target := "https://openapi.alipay.com/gateway.do?sign=" + strings.Repeat("A%2B", 950) + "&test=x%26y%3Dz"
	client := &http.Client{Timeout: 2 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	done := make(chan error, 1)
	err := openCheckoutRedirect(target, func(link string) error {
		if !strings.HasPrefix(link, "http://127.0.0.1:") || len(link) > 125 || strings.Contains(link, "sign") {
			return errors.New("gateway link exposed")
		}
		for _, suffix := range []string{"?redirect=x", "bad", ""} {
			res, e := client.Get(link + suffix)
			if e != nil {
				return e
			}
			res.Body.Close()
			if suffix != "" {
				if res.StatusCode != 404 || res.Header.Get("Location") != "" {
					return errors.New("invalid request accepted")
				}
			} else if res.StatusCode != 302 || res.Header.Get("Location") != target || res.Header.Get("Cache-Control") != "no-store" || res.Header.Get("Referrer-Policy") != "no-referrer" {
				done <- errors.New("redirect mismatch")
				return nil
			}
		}
		done <- nil
		return nil
	}, 3*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	if err = <-done; err != nil {
		t.Fatal(err)
	}
	failed := errors.New("no handler")
	if !errors.Is(openCheckoutRedirect(target, func(string) error { return failed }, time.Second), failed) {
		t.Error("handler failure hidden")
	}
	if openCheckoutRedirect(target, func(string) error { return nil }, 20*time.Millisecond) == nil {
		t.Error("false positive without browser")
	}
	if launchPagePay("https://example.invalid", "x") == nil {
		t.Error("untrusted URL")
	}
}
