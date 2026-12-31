package main

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/sylvinus/agent-vm/internal/host"
	"github.com/sylvinus/agent-vm/internal/license"
	"github.com/sylvinus/agent-vm/internal/supply"
	_ "modernc.org/sqlite"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		log.Fatal(err)
	}
}

func run(args []string) error {
	if len(args) == 2 && args[0] == "check-translation" {
		return checkTranslation(args[1])
	}
	if len(args) == 1 && (args[0] == "check-alipay" || args[0] == "probe-alipay") {
		g, err := loadAliConfig()
		if err != nil {
			return err
		}
		if args[0] == "probe-alipay" {
			var nonce [12]byte
			if _, err = rand.Read(nonce[:]); err != nil {
				return err
			}
			result, e := g.Query(context.Background(), fmt.Sprintf("%x", nonce))
			if e != nil || result.State != "MISSING" {
				return errAli
			}
			fmt.Println("支付宝正式网关查单签名验证通过，未创建订单")
		} else {
			fmt.Println("支付宝本地配置检查通过")
		}
		return nil
	}
	if len(args) == 1 && args[0] == "check-wechat" {
		if _, err := loadWXConfig(); err != nil {
			return err
		}
		fmt.Println("微信支付本地配置检查通过，未发起网络请求，未验证交易权限")
		return nil
	}
	if len(args) == 2 && args[0] == "sandbox" {
		return runPaymentSandbox(args[1])
	}
	if len(args) == 2 && args[0] == "init-key" {
		public, private, err := ed25519.GenerateKey(rand.Reader)
		if err != nil {
			return err
		}
		if err = saveKey(args[1], private.Seed()); err != nil {
			return err
		}
		fmt.Println(base64.RawURLEncoding.EncodeToString(public))
		return nil
	}
	if len(args) < 3 {
		return errors.New("usage: ccbox-license check-wechat | init-key KEY | issue STATE KEY [7|30] | serve STATE KEY | transfer STATE KEY FROM TO")
	}
	if err := host.CheckPrivateFile(args[2]); err != nil {
		return err
	}
	data, err := os.ReadFile(args[2])
	if err != nil {
		return err
	}
	seed, err := base64.RawURLEncoding.Strict().DecodeString(strings.TrimSpace(string(data)))
	if err != nil || len(seed) != ed25519.SeedSize {
		return errors.New("invalid license signing key")
	}
	store := license.NewStore(args[1], ed25519.NewKeyFromSeed(seed))
	clear(seed)
	switch {
	case args[0] == "issue" && (len(args) == 3 || len(args) == 4):
		days := license.DefaultCodeDays
		if len(args) == 4 {
			days, err = strconv.Atoi(args[3])
			if err != nil {
				return license.ErrCodeDuration
			}
		}
		code, err := store.IssueForDays(days)
		if err == nil {
			fmt.Println(code)
		}
		return err
	case args[0] == "transfer" && len(args) == 5:
		token, err := store.Transfer(args[3], args[4], time.Now())
		if err == nil {
			fmt.Println(token)
		}
		return err
	case args[0] == "serve" && len(args) == 3:
		if err = store.OpenCommerce(); err != nil {
			return err
		}
		defer store.CloseCommerce()
		limit, err := maxDevicesFromEnv(os.Getenv("CCBOX_LICENSE_MAX_DEVICES"))
		if err != nil {
			return err
		}
		store.MaxDevices = limit
		mux := http.NewServeMux()
		mux.HandleFunc("POST /v1/redeem", redeemHandler(store))
		supplier, err := supply.FromEnv()
		if err != nil {
			log.Print("供货商户配置无效，已关闭第三方商品。请核对 CCBOX_SUPPLY_APP_ID 和 CCBOX_SUPPLY_KEY_FILE")
		}
		gateway, err := wxFromEnv()
		if err != nil {
			log.Print("微信支付配置无效，已关闭微信收款，请核对商户配置和证书")
		} else if gateway != nil {
			stop, err := serveNative(mux, store, gateway)
			if err != nil {
				log.Print("微信支付未启用，请检查未结订单的商户号和 AppID")
			} else {
				defer stop()
			}
		}
		promos := registerPromotions(mux, args[1])
		defer promos.close()
		accounts := registerAccountAPI(mux, store)
		if accounts.deepSeek == nil && os.Getenv("CCBOX_DEEPSEEK_API_KEY") == "" {
			key, keyErr := translationKey(args[1])
			if keyErr != nil {
				log.Print("DeepSeek private file unavailable, continuing with local translation")
			} else if key != "" {
				accounts.configureDeepSeek(key)
			}
		}
		var aliActive *aliGateway
		if enabled := os.Getenv("CCBOX_ALIPAY_ENABLED"); enabled == "1" {
			ali, e := loadAliConfig()
			if e != nil {
				log.Print(errAliConfig)
			} else if stop, e := servePayments(mux, store, ali, "alipay", aliNotifyPath); e != nil {
				log.Print("支付宝未启用，请检查待核对订单的商户及应用")
			} else {
				defer stop()
				accounts.alipayBuyer = ali.buyer
				accounts.alipayMode = ali.mode
				aliActive = ali
			}
		}
		if gateway != nil && store.NativeEnabled() {
			accounts.wechatBuyer = gateway.buyer
		}
		if supplier != nil {
			accounts.supplier = supplier
		}
		updates := newUpdateChannel(args[1])
		updates.register(mux)
		mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) { _, _ = io.WriteString(w, "ok\n") })
		var handler http.Handler = mux
		if path := os.Getenv("CCBOX_LICENSE_ADMIN_PASSWORD_FILE"); path != "" {
			if err := host.CheckPrivateFile(path); err != nil {
				return err
			}
			data, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			password := strings.TrimSpace(string(data))
			if utf8.RuneCountInString(password) < 6 {
				return errors.New("administrator password must have at least 6 characters")
			}
			username := strings.TrimSpace(os.Getenv("CCBOX_LICENSE_ADMIN_USER"))
			if username == "" {
				username = "admin"
			}
			if !validUsername(username) {
				return errors.New("administrator username must be 1-64 printable characters without spaces")
			}
			origins, err := parseOrigins(os.Getenv("CCBOX_LICENSE_ADMIN_ORIGINS"))
			if err != nil {
				return err
			}
			admin := newAdminServer(store, args[1], username, password, origins)
			admin.promotions = promos
			if err := admin.loadOperators(os.Getenv("CCBOX_LICENSE_OPERATORS_FILE")); err != nil {
				return err
			}
			admin.ali = aliActive
			admin.updates = updates
			admin.supplier = accounts.supplier
			handler, err = admin.mount(mux, os.Getenv("CCBOX_LICENSE_ADMIN_HOST"))
			if err != nil {
				return err
			}
		}
		address := "127.0.0.1:8791"
		if os.Getenv("CCBOX_LICENSE_CONTAINER") == "1" {
			address = ":8791"
		}
		server := &http.Server{Addr: address, Handler: handler,
			ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second,
			WriteTimeout: 10 * time.Second, IdleTimeout: 30 * time.Second, MaxHeaderBytes: 8 << 10}
		return server.ListenAndServe()
	default:
		return errors.New("invalid license command")
	}
}

func saveKey(path string, seed []byte) error {
	file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	if err = host.ProtectFile(path); err == nil {
		_, err = fmt.Fprintln(file, base64.RawURLEncoding.EncodeToString(seed))
	}
	if err == nil {
		err = file.Sync()
	}
	if err = errors.Join(err, file.Close()); err != nil {
		_ = os.Remove(path)
	}
	return err
}

func redeemHandler(store *license.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var input struct {
			Code   string `json:"code"`
			Device string `json:"device"`
		}
		w.Header().Set("Cache-Control", "no-store")
		decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024))
		if decoder.Decode(&input) != nil || decoder.Decode(new(any)) != io.EOF ||
			len(input.Code) > 64 || !license.ValidDevice(input.Device) {
			http.Error(w, license.ErrInvalid.Error(), http.StatusBadRequest)
			return
		}
		token, err := store.Redeem(input.Code, input.Device, time.Now())
		switch {
		case errors.Is(err, license.ErrInvalid), errors.Is(err, license.ErrRevoked):
			// Clients treat 400 as an unusable code; the body names which kind.
			http.Error(w, err.Error(), http.StatusBadRequest)
		case errors.Is(err, license.ErrUsed):
			http.Error(w, err.Error(), http.StatusConflict)
		case err != nil:
			log.Printf("license ledger unavailable: %v", err)
			http.Error(w, "授权服务暂时不可用", http.StatusServiceUnavailable)
		default:
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]string{"token": token})
		}
	}
}
