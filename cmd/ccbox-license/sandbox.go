//go:build ccbox_payment_sandbox

package main

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"net"
	"net/http"
	"os"
	"time"

	"github.com/sylvinus/agent-vm/internal/license"
)

func runPaymentSandbox(parent string) error {
	// Never load production credentials, supplier settings or public listeners.
	store, key, err := license.NewPaymentSandbox(parent)
	if err != nil {
		return err
	}
	if err = store.OpenCommerce(); err != nil {
		return err
	}
	defer store.CloseCommerce()
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return err
	}
	defer listener.Close()
	mux := http.NewServeMux()
	accounts := registerAccountAPI(mux, store)
	accounts.supplier = demoSupplier{}
	origin := "http://" + listener.Addr().String()
	password := rand.Text()
	adminDir, err := os.MkdirTemp(parent, "sandbox-admin-")
	if err != nil {
		return err
	}
	admin := newAdminServer(store, adminDir, "sandbox", password, []string{origin})
	admin.promotions = registerPromotions(mux, adminDir)
	defer admin.promotions.close()
	admin.supplier = accounts.supplier
	admin.register(mux)
	if err = json.NewEncoder(os.Stdout).Encode(map[string]string{"url": origin, "key": base64.RawURLEncoding.EncodeToString(key), "password": password}); err != nil {
		return err
	}
	server := &http.Server{Handler: mux, ReadTimeout: 10 * time.Second, WriteTimeout: 10 * time.Second, IdleTimeout: 30 * time.Second, MaxHeaderBytes: 8 << 10}
	return server.Serve(listener)
}
