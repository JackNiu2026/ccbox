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
)

func openCheckoutRedirect(target string, open func(string) error, timeout time.Duration) error {
	return openCheckoutPage(context.Background(), open, timeout, func(w http.ResponseWriter) {
		w.Header().Set("Location", target)
		w.WriteHeader(http.StatusFound)
	})
}

// Only a single GET from the browser may consume this short-lived local address.
func openCheckoutPage(parent context.Context, open func(string) error, timeout time.Duration, serve func(http.ResponseWriter)) error {
	if err := parent.Err(); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(parent, timeout)
	defer cancel()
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
			if ctx.Err() != nil || r.Method != "GET" || r.Host != addr || r.RequestURI != path || !used.CompareAndSwap(false, true) {
				http.NotFound(w, r)
				return
			}
			serve(w)
			if http.NewResponseController(w).Flush() == nil {
				close(handedOff)
			}
		})}
	defer srv.Close()
	defer ln.Close()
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
