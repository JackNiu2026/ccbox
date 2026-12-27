package workbench

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"net"
	"net/http"
	"sync/atomic"
	"time"

	"golang.org/x/sys/windows"
)

// Pass only a short, one-use loopback URL to the registered browser. Never put
// the signed gateway query in rundll32's command line or in the desktop WebView.
func openPagePay(target string) error {
	return openCheckoutRedirect(target, openBrowserURL, 12*time.Second)
}

func openBrowserURL(link string) error {
	verb, err := windows.UTF16PtrFromString("open")
	if err != nil {
		return err
	}
	url, err := windows.UTF16PtrFromString(link)
	if err != nil {
		return err
	}
	return windows.ShellExecute(0, verb, url, nil, nil, windows.SW_SHOWNORMAL)
}

func openCheckoutRedirect(target string, open func(string) error, timeout time.Duration) error {
	var nonce [24]byte
	if _, err := rand.Read(nonce[:]); err != nil {
		return err
	}
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return err
	}
	addr := ln.Addr().String()
	path := "/pay/" + hex.EncodeToString(nonce[:])
	handedOff := make(chan struct{})
	var used atomic.Bool
	srv := &http.Server{ReadHeaderTimeout: 3 * time.Second, WriteTimeout: 3 * time.Second, MaxHeaderBytes: 16384,
		Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Cache-Control", "no-store")
			w.Header().Set("Referrer-Policy", "no-referrer")
			w.Header().Set("Connection", "close")
			if r.Method != "GET" || r.Host != addr || r.RequestURI != path || !used.CompareAndSwap(false, true) {
				http.NotFound(w, r)
				return
			}
			w.Header().Set("Location", target)
			w.WriteHeader(http.StatusFound)
			if http.NewResponseController(w).Flush() == nil {
				close(handedOff)
			}
		})}
	defer srv.Close()
	defer ln.Close()
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	failed := make(chan error, 2)
	go func() { failed <- srv.Serve(ln) }()
	go func() {
		if e := open("http://" + addr + path); e != nil {
			failed <- e
		}
	}()
	select {
	case <-handedOff:
		return nil
	case e := <-failed:
		return e
	case <-ctx.Done():
		return errors.New("默认浏览器未访问收银台跳转地址")
	}
}
