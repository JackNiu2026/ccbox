package workbench

import (
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/skip2/go-qrcode"
	"github.com/sylvinus/agent-vm/internal/guestos"
	"github.com/sylvinus/agent-vm/internal/license"
	_ "modernc.org/sqlite"
)

// fakeAccountService answers the desktop's account requests from a real
// license store, mirroring the service's status codes.
func fakeAccountService(t *testing.T, store *license.Store) *http.Client {
	return &http.Client{Transport: activationTransport(func(r *http.Request) (*http.Response, error) {
		var input map[string]string
		if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
			t.Fatalf("request body: %v", err)
		}
		token, _ := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		now := time.Now()
		var reply any
		var err error
		switch strings.TrimPrefix(r.URL.String(), strings.TrimSuffix(licenseEndpoint, "/v1/redeem")) {
		case "/v1/account/catalog":
			if token != "" || len(input) != 0 {
				t.Fatal("catalog sent account data")
			}
			products, productErr := store.Products()
			err = productErr
			reply = map[string]any{"products": products}
		case "/v1/account/orders":
			account, accountErr := store.Account(token, input["device"], now)
			if accountErr != nil || input["username"] != account.Username || input["revision"] != "1" {
				t.Fatal("wrong session or order", accountErr)
			}
			orders, orderErr := store.ShopOrders(account.ID, input["action"], input["target"], 1, now)
			err = orderErr
			reply = map[string]any{"orders": orders, "account_expires": account.Expires}
		case "/v1/auth/register":
			var info license.AccountInfo
			token, info, err = store.RegisterWithContact(input["username"], input["password"], input["device"], license.DeviceMeta{Name: input["device_name"]}, input["contact"], now)
			reply = map[string]any{"token": token, "account": info}
		case "/v1/auth/login":
			var info license.AccountInfo
			token, info, err = store.Login(input["username"], input["password"], input["device"], license.DeviceMeta{}, now)
			reply = map[string]any{"token": token, "account": info}
		case "/v1/auth/logout":
			err = store.Logout(token)
			reply = map[string]bool{"ok": true}
		case "/v1/auth/reset":
			err = store.ResetPassword(input["username"], input["code"], input["password"], now)
			reply = map[string]bool{"ok": true}
		case "/v1/account":
			var info license.AccountInfo
			info, err = store.Account(token, input["device"], now)
			reply = map[string]any{"account": info}
		case "/v1/account/device-trial":
			if r.Header.Get("Authorization") != "" || len(input) != 2 {
				t.Fatal("unexpected identifying fields")
			}
			var signed string
			signed, err = store.DeviceTrialGrant(input["device"], input["target"] == "start", now)
			reply = map[string]string{"token": signed}
		case "/v1/account/trial":
			var signed string
			signed, err = store.TrialGrant(token, input["device"], input["target"] == "start", now)
			reply = map[string]string{"token": signed}
		case "/v1/account/grant":
			var signed string
			var info license.AccountInfo
			signed, info, err = store.AccountGrant(token, input["device"], now)
			reply = map[string]any{"token": signed, "account": info}
		case "/v1/account/redeem":
			_, err = store.RedeemToAccount(token, input["device"], input["code"], now)
			reply = map[string]bool{"ok": true}
		case "/v1/account/password":
			err = store.ChangePassword(token, input["device"], input["old_password"], input["password"], now)
			reply = map[string]bool{"ok": true}
		default:
			t.Fatalf("unexpected request %s", r.URL)
		}
		w := httptest.NewRecorder()
		if err != nil {
			status, code := http.StatusBadRequest, "invalid_request"
			for _, known := range []struct {
				err    error
				status int
				code   string
			}{
				{license.ErrCredentials, 401, "credentials"}, {license.ErrSession, 401, "session"},
				{license.ErrNoEntitlement, 403, "no_entitlement"}, {license.ErrUsernameTaken, 409, "username_taken"},
			} {
				if errors.Is(err, known.err) {
					status, code = known.status, known.code
				}
			}
			w.WriteHeader(status)
			_ = json.NewEncoder(w).Encode(map[string]string{"error": err.Error(), "code": code})
			return w.Result(), nil
		}
		jsonReply(w, reply)
		return w.Result(), nil
	})}
}

func onlineTestServer(t *testing.T) *Server {
	t.Helper()
	s := &Server{profile: t.TempDir(), token: "test-desktop-token"}
	account, err := loadLocalAccount(s.profile)
	if err != nil {
		t.Fatal(err)
	}
	s.account = account
	return s
}

func TestServiceStore(t *testing.T) {
	store, public, err := license.NewPaymentSandbox(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err = store.OpenCommerce(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(store.CloseCommerce)
	key, client := licensePublicKey, activationHTTP
	t.Cleanup(func() { licensePublicKey, activationHTTP = key, client })
	licensePublicKey = base64.RawURLEncoding.EncodeToString(public)
	activationHTTP = fakeAccountService(t, store)
	s := onlineTestServer(t)
	request := httptest.NewRequest(http.MethodPost, "/api/account/create", nil)
	if err := s.createWithOnline("register", "store-buyer", "password1", "", request); err != nil {
		t.Fatal(err)
	}
	check := func(trusted bool, body string, status int, want string) http.Header {
		t.Helper()
		method := "GET"
		if body != "" {
			method = "POST"
		}
		r := httptest.NewRequest(method, "/api/account/store", strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		if trusted {
			r.AddCookie(&http.Cookie{Name: s.cookieName() + "-desktop", Value: trustedViewProof(s.token)})
		}
		w := httptest.NewRecorder()
		s.serviceStore(w, r)
		if w.Code != status || !strings.Contains(w.Body.String(), want) {
			t.Fatal(w.Code, w.Body.String())
		}
		return w.Header()
	}
	check(false, "", 403, "")
	check(true, "", 200, `"price_fen":3900`)
	body := `{"action":"create","target":"ccbox-30d","revision":1,"username":"store-buyer"}`
	check(true, body, 200, `"price_fen":9900`)
	activationHTTP = &http.Client{Transport: activationTransport(func(r *http.Request) (*http.Response, error) {
		var in map[string]string
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			t.Fatal(err)
		}
		if in["channel"] != "wechat" || in["username"] != "store-buyer" || in["device"] == "" || r.Header.Get("Authorization") == "" || in["amount_fen"] != "" {
			t.Fatal("native checkout session or pricing boundary")
		}
		out := httptest.NewRecorder()
		if in["target"] == "denied" {
			out.WriteHeader(422)
			jsonReply(out, map[string]string{"code": "wechat_unavailable", "error": "gateway internals"})
			return out.Result(), nil
		}
		if in["target"] == "uncertain" {
			out.WriteHeader(503)
			jsonReply(out, map[string]string{"code": "payment_pending", "error": "gateway internals"})
			return out.Result(), nil
		}
		reply := map[string]any{"wechat_payments": true, "orders": []license.Order{}}
		if in["action"] == "pay" {
			reply["server_time"] = time.Now().Unix()
			reply["orders"] = []license.Order{{ID: "native-order", PayChannel: "wechat", Status: "pending", Expires: time.Now().Unix() + 1800, Product: license.Product{Kind: license.LicenseProduct, Price: 3900}}}
			png, err := qrcode.Encode("weixin://wxpay/bizpayurl?pr=Fixture", qrcode.Medium, 256)
			if err != nil {
				t.Fatal(err)
			}
			reply["wechat_qr"] = base64.StdEncoding.EncodeToString(png)
			if in["target"] == "native-order" && in["revision"] == "2" {
				reply["wechat_qr"] = "not-a-png"
			}
		}
		jsonReply(out, reply)
		return out.Result(), nil
	})}
	check(true, `{"action":"create","target":"ccbox-7d","revision":1,"username":"store-buyer","channel":"wechat"}`, 200, `"wechat_payments":true`)
	const wechat = `{"action":"pay","target":"native-order","username":"store-buyer","channel":"wechat"}`
	check(true, strings.Replace(wechat, "native-order", "denied", 1), 422, "微信支付暂不可用")
	check(true, strings.Replace(wechat, "native-order", "uncertain", 1), 503, "支付结果待核对")
	check(true, strings.Replace(wechat, "native-order", "another", 1), 400, "微信付款码与订单不匹配")
	check(true, strings.Replace(wechat, `"action"`, `"revision":2,"action"`, 1), 400, "微信付款码与订单不匹配")
	check(true, wechat, 200, `"wechat_qr":"iVBOR`)
	checkBrowser := func(id, channel, provider string) {
		t.Helper()
		original := activationHTTP
		defer func() { activationHTTP = original }()
		item := license.Order{ID: id, PayChannel: channel, Status: "pending", Expires: time.Now().Unix() + 1800, Product: license.Product{Kind: license.LicenseProduct, Price: 3900}}
		activationHTTP = &http.Client{Transport: activationTransport(func(r *http.Request) (*http.Response, error) {
			var in map[string]string
			if err := json.NewDecoder(r.Body).Decode(&in); err != nil || in["action"] != "list" || in["username"] != "store-buyer" || in["target"] != "" || in["channel"] != "" || r.Header.Get("Authorization") == "" {
				t.Fatal("browser fallback must only query the signed-in account")
			}
			out := httptest.NewRecorder()
			jsonReply(out, map[string]any{"orders": []license.Order{item}, "wechat_payments": true, "alipay_payments": true, "server_time": time.Now().Unix()})
			return out.Result(), nil
		})}
		opened := make(chan string, 2)
		s.payQR.open = func(link string) error {
			page, err := readCheckoutPage(link)
			if err == nil {
				opened <- page
			}
			return err
		}
		body := `{"action":"open-qr","username":"store-buyer","channel":"` + channel + `","target":"` + id + `"}`
		check(false, body, 403, "")
		check(true, strings.Replace(body, id, "wrong", 1), 400, "付款码")
		check(true, body, 200, `"pending"`)
		select {
		case html := <-opened:
			if !strings.Contains(html, provider) || !strings.Contains(html, "39.00") || !strings.Contains(html, "data:image/png;base64,iVBOR") || strings.Contains(html, "store-buyer") {
				t.Fatal("wrong QR page")
			}
		case <-time.After(2 * time.Second):
			t.Fatal("browser did not read checkout")
		}
		item.Status = "cancelled"
		check(true, body, 200, `"cancelled"`)
		item.Status = "pending"
		check(true, body, 400, "付款码")
		if len(opened) != 0 {
			t.Fatal("stale QR opened")
		}
	}
	checkBrowser("native-order", "wechat", "微信")
	const pay = `{"action":"pay","target":"ali-order","username":"store-buyer","channel":"alipay","checkout":"embed"}`
	check(true, strings.Replace(pay, `,"checkout":"embed"`, "", 1), 400, "请选择支付宝付款方式")
	order := license.Order{Expires: time.Now().Unix() + 1800, ID: "ali-order", PayChannel: "alipay", Status: "pending", Product: license.Product{Kind: license.LicenseProduct}}
	order.Product.Price = 3900
	response := map[string]any{"alipay_payments": true, "alipay_embed": true, "alipay_frame_url": testAlipayFrameURL(), "server_time": time.Now().Unix()}
	activationHTTP = &http.Client{Transport: activationTransport(func(r *http.Request) (*http.Response, error) {
		var in map[string]string
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil || in["checkout"] != "embed" || in["channel"] != "alipay" || in["target"] != "ali-order" || r.Header.Get("Authorization") == "" {
			t.Fatal("incorrect Alipay checkout request")
		}
		out := httptest.NewRecorder()
		if in["revision"] == "3" {
			out.WriteHeader(422)
			jsonReply(out, map[string]string{"code": "alipay_unavailable", "error": "gateway internals"})
			return out.Result(), nil
		}
		response["orders"] = []license.Order{order}
		jsonReply(out, response)
		return out.Result(), nil
	})}
	check(true, strings.Replace(pay, "{", `{"revision":3,`, 1), 422, "支付宝未授权扫码收款")
	check(true, pay, 200, `"alipay_frame":"`)
	testEmbeddedTicket(t, s)
	order.ID = "different"
	check(true, pay, 400, "订单状态已变化")
	order.ID = "ali-order"
	order.Status = "cancelled"
	check(true, pay, 400, "订单状态已变化")
	order.Status = "pending"
	order.Product.Price = 100
	check(true, pay, 400, "与订单不匹配")
	order.Product.Price = 3900
	delete(response, "alipay_frame_url")
	check(true, pay, 503, "支付结果待核对")
	response["alipay_qr"] = "not-a-png"
	check(true, pay, 400, "与订单不匹配")
	png, err := qrcode.Encode("https://qr.alipay.com/fixture", qrcode.Medium, 256)
	if err != nil {
		t.Fatal(err)
	}
	response["alipay_qr"] = base64.StdEncoding.EncodeToString(png)
	check(true, pay, 200, `"alipay_qr":"iVBOR`)
	checkBrowser("ali-order", "alipay", "支付宝")
	response["server_time"] = order.Expires
	check(true, pay, 400, "与订单不匹配")
	delete(response, "alipay_qr")
	response["server_time"] = time.Now().Unix()
	response["alipay_url"] = "https://example.invalid"
	check(true, pay, 400, "与订单不匹配")
	for _, tc := range []struct {
		status             int
		code, header, want string
	}{
		{429, "rate_limited", "Retry-After", "23"},
		{503, "order_accepted", "X-Cage-Recovery", "order_accepted"},
	} {
		activationHTTP = &http.Client{Transport: activationTransport(func(r *http.Request) (*http.Response, error) {
			w := httptest.NewRecorder()
			w.Header().Set("Retry-After", "23")
			w.WriteHeader(tc.status)
			jsonReply(w, map[string]string{"code": tc.code, "error": "订单"})
			return w.Result(), nil
		})}
		if got := check(true, body, tc.status, "订单").Get(tc.header); got != tc.want {
			t.Fatalf("%s: %s", tc.header, got)
		}
	}
	s.account.lock()
	check(true, body, 403, "")
}

func TestOnlineAccountWeeklyAndMonthlyExpiry(t *testing.T) {
	public, private, _ := ed25519.GenerateKey(nil)
	key, client := licensePublicKey, activationHTTP
	t.Cleanup(func() { licensePublicKey, activationHTTP = key, client })
	licensePublicKey = base64.RawURLEncoding.EncodeToString(public)
	store := license.NewStore(t.TempDir(), private)
	activationHTTP = fakeAccountService(t, store)
	s := onlineTestServer(t)
	req := httptest.NewRequest(http.MethodPost, "/api/account/create", nil)
	if err := s.createWithOnline("register", "weekly-user", "password1", "", req); err != nil {
		t.Fatal(err)
	}
	var previous int64
	for _, days := range []int{7, 30, 7} {
		code, err := store.IssueForDays(days)
		if err != nil {
			t.Fatal(err)
		}
		view, err := s.redeemOnline(context.Background(), code)
		if err != nil || view.Expires > time.Now().Add(license.AccountGrantTerm).Unix() {
			t.Fatalf("%d-day redemption: %+v %v", days, view, err)
		}
		if previous != 0 && view.AccountExpires != previous+int64(days)*86400 {
			t.Fatal("incorrect mixed renewal")
		}
		previous = view.AccountExpires
		cached, err := s.loadOnlineRecord()
		if err != nil || cached == nil || cached.Expires != previous {
			t.Fatal("account term not cached", err)
		}
	}
}

func TestOnlineAccountRegisterRedeemAndSignIn(t *testing.T) {
	public, private, _ := ed25519.GenerateKey(nil)
	key, client := licensePublicKey, activationHTTP
	t.Cleanup(func() { licensePublicKey, activationHTTP = key, client })
	licensePublicKey = base64.RawURLEncoding.EncodeToString(public)
	store := license.NewStore(t.TempDir(), private)
	activationHTTP = fakeAccountService(t, store)
	request := httptest.NewRequest(http.MethodPost, "/api/account/create", nil)

	s := onlineTestServer(t)
	if !s.onlineEnabled() {
		t.Fatal("online accounts should be enabled in a licensed build")
	}
	if err := s.createWithOnline("register", "x", "password1", "", request); err == nil {
		t.Fatal("invalid local name accepted")
	}
	if err := s.createWithOnline("register", "Alice-1", "password1", "", request); err != nil {
		t.Fatalf("register: %v", err)
	}
	record, token, err := s.onlineSession()
	if err != nil || record.Username != "Alice-1" || len(token) != 64 {
		t.Fatalf("session: %+v %v", record, err)
	}
	if raw, _ := os.ReadFile(s.onlinePath()); strings.Contains(string(raw), token) {
		t.Fatal("session token stored in plain text")
	}
	if err := s.requireLicense(); !errors.Is(err, errLicenseRequired) {
		t.Fatalf("account without term admitted: %v", err)
	}
	code, _ := store.Issue()
	view, err := s.redeemOnline(context.Background(), code)
	if err != nil || view.State != "active" || view.Expires > time.Now().Add(license.AccountGrantTerm).Unix() {
		t.Fatalf("redeem: %+v %v", view, err)
	}
	if err := s.requireLicense(); err != nil {
		t.Fatalf("redeemed account blocked: %v", err)
	}
	if err := s.createWithOnline("register", "other", "password1", "", request); err == nil {
		t.Fatal("second local account created")
	}

	// The password changes online and locally together.
	if err := s.changeOnlinePassword(context.Background(), "wrong-pass", "password2"); err == nil {
		t.Fatal("wrong current password accepted")
	}
	if err := s.changeOnlinePassword(context.Background(), "password1", "password2"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := store.Login("alice-1", "password2", strings.Repeat("e", 64), license.DeviceMeta{}, time.Now()); err != nil {
		t.Fatalf("online password not changed: %v", err)
	}

	// A new device signs in with the same account and gets its own local
	// account under the canonical name.
	other := onlineTestServer(t)
	if err := other.createWithOnline("login", "ALICE-1", "wrong-pass", "", request); onlineCode(err) != "credentials" {
		t.Fatalf("wrong password sign-in: %v", err)
	}
	if other.account.exists() {
		t.Fatal("failed sign-in created a local account")
	}
	if err := other.createWithOnline("login", "ALICE-1", "password2", "", request); err != nil {
		t.Fatalf("sign in: %v", err)
	}
	wantLocal := "Alice-1"
	if other.macAccountHost() {
		wantLocal = "alice_1"
	}
	if other.account.view().Username != wantLocal {
		t.Fatalf("local name: %q", other.account.view().Username)
	}

	// Locked: the sealed token is unreadable, and the grant renewal waits.
	other.account.lock()
	if _, _, err := other.onlineSession(); err == nil {
		t.Fatal("session readable while locked")
	}
}

func TestOnlineAccountsOffWithoutLicenseKey(t *testing.T) {
	key := licensePublicKey
	t.Cleanup(func() { licensePublicKey = key })
	licensePublicKey = ""
	s := onlineTestServer(t)
	if s.onlineEnabled() {
		t.Fatal("online accounts enabled without a license key")
	}
	request := httptest.NewRequest(http.MethodPost, "/api/account/create", nil)
	if err := s.createWithOnline("login", "alice", "password1", "", request); !errors.Is(err, errOnlineDisabled) {
		t.Fatalf("login without service: %v", err)
	}
	if err := s.createWithOnline("register", "alice", "password1", "", request); err != nil {
		t.Fatalf("local-only create: %v", err)
	}
	if _, err := os.Stat(s.onlinePath()); !os.IsNotExist(err) {
		t.Fatal("local-only create wrote an online session")
	}
}

func TestOnlinePasswordResetFromLockedDevice(t *testing.T) {
	public, private, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	key, client := licensePublicKey, activationHTTP
	t.Cleanup(func() { licensePublicKey, activationHTTP = key, client })
	licensePublicKey = base64.RawURLEncoding.EncodeToString(public)
	store := license.NewStore(t.TempDir(), private)
	activationHTTP = fakeAccountService(t, store)

	s := testServer(t)
	s.account, err = loadLocalAccount(s.profile)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.account.lock)
	const registration = `{"username":"test_user","password":"original-test-password","confirm_password":"original-test-password"}`
	created := request(s, http.MethodPost, "/api/account/create", s.origin, registration, true)
	if created.Code != http.StatusOK || !s.account.view().Unlocked || strings.Contains(created.Body.String(), "recovery") {
		t.Fatal("registration failed or exposed retired recovery state", created.Code)
	}
	record, _, err := s.onlineSession()
	if err != nil || record == nil {
		t.Fatal("missing online account session", err)
	}
	code, _, err := store.IssueReset(record.User, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	s.account.lock()
	body, err := json.Marshal(map[string]string{"username": "test_user", "reset_code": code, "password": "reset-online-password", "confirm_password": "reset-online-password"})
	if err != nil {
		t.Fatal(err)
	}
	if w := request(s, http.MethodPost, "/api/account/online-reset", s.origin, string(body), true); w.Code != http.StatusOK || s.account.view().Unlocked {
		t.Fatal("online reset failed or unlocked the device", w.Code)
	}
	if _, _, err := store.Login("test_user", "reset-online-password", strings.Repeat("e", 64), license.DeviceMeta{}, time.Now()); err != nil {
		t.Fatal("new password cannot sign in online", err)
	}
	if err := s.account.unlock("original-test-password"); err != nil {
		t.Fatal("online reset changed the device password", err)
	}
	for _, action := range []string{"recovery-generate", "recovery-reset"} {
		if w := request(s, http.MethodPost, "/api/account/"+action, s.origin, `{}`, true); w.Code != http.StatusNotFound {
			t.Fatalf("retired endpoint %s returned %d", action, w.Code)
		}
	}
}

func TestMacLocalNameIsAValidMacOSLogin(t *testing.T) {
	for online, want := range map[string]string{
		"alice":                                "alice",
		"Alice-1":                              "alice_1",
		"j.doe":                                "j_doe",
		"7seas":                                "u7seas",
		"_x":                                   "u_x",
		"Root":                                 "cage_root",
		"GUEST":                                "cage_guest",
		"a.b-c_d9":                             "a_b_c_d9",
		"abcdefghijklmnopqrstuvwxyz0123456789": "abcdefghijklmnopqrstuvwxyz01234",
	} {
		got := macLocalName(online)
		if got != want || !guestos.ValidMacOSAccountName(got) {
			t.Errorf("macLocalName(%q) = %q, want %q", online, got, want)
		}
	}
}

func TestTrialStartup(t *testing.T) {
	public, private, _ := ed25519.GenerateKey(nil)
	key, client := licensePublicKey, activationHTTP
	t.Cleanup(func() { licensePublicKey, activationHTTP = key, client })
	licensePublicKey = base64.RawURLEncoding.EncodeToString(public)
	store := license.NewStore(t.TempDir(), private)
	activationHTTP = fakeAccountService(t, store)
	s, gate := interfaceMonitorServer(t)
	account, err := loadLocalAccount(s.profile)
	if err != nil {
		t.Fatal(err)
	}
	s.account = account
	t.Cleanup(s.clearTrial)
	req := httptest.NewRequest("POST", "/api/account/create", nil)
	if err := s.createWithOnline("register", "FirstRun", "password1", "", req); err != nil {
		t.Fatal(err)
	}
	if err := s.admitStartup(); err != nil {
		t.Fatal(err)
	}
	if s.trialView().State != "eligible" || s.requireLicense() == nil {
		t.Fatal("setup granted access")
	}
	if err := s.completeTrial(context.Background()); err != nil {
		t.Fatal(err)
	}
	if s.trialView().State != "eligible" {
		t.Fatal("machine was not ready")
	}
	s.ready = true
	if err := s.completeTrial(context.Background()); err != nil || s.trialView().State != "eligible" {
		t.Fatal("a ready guest with a closed gate cannot start a trial", err)
	}
	grantTestGate(t, gate)
	if err := s.completeTrial(context.Background()); err != nil {
		t.Fatal(err)
	}
	v := s.trialView()
	if v.State != "trial" || v.Remaining < 21590 || s.requireLicense() != nil {
		t.Fatal(v)
	}
	if err := s.admitStartup(); err != nil || s.trialView().Expires != v.Expires {
		t.Fatal("replay")
	}
	s.trial.mu.Lock()
	s.trial.deadline = time.Now().Add(-time.Second)
	id, deadline := s.trial.state.Account, s.trial.deadline
	s.trial.mu.Unlock()
	s.watchTrial(id, deadline)
	if s.phoneSurfaceNetwork(context.Background()) || !s.networkPaused {
		t.Fatal("expiry failed to pause network")
	}
	if s.requireLicense() == nil || !s.trialBlocked("/api/terminals", "POST") {
		t.Fatal("expired")
	}
	for _, route := range []string{"/api/vnc", "/api/vnc-credentials", "/api/claude-desktop/vnc", "/api/claude-desktop/instances/1/vnc", "/api/terminals/1/stream"} {
		if !s.trialBlocked(route, "GET") {
			t.Errorf("expired session allowed %s", route)
		}
	}
	for _, route := range []string{"/api/ai-clients/codex/maintenance", "/api/ai-clients/antigravity/open", "/api/ai-profiles", "/api/ai-sessions/id/input", "/api/ai-sessions/id/resize"} {
		if !s.trialBlocked(route, "POST") {
			t.Fatal("expired trial admitted", route)
		}
	}
	if !s.trialBlocked("/api/ai-sessions/id/vnc", "GET") || !s.trialBlocked("/api/ai-sessions/id/vnc-credentials", "GET") || s.trialBlocked("/api/ai-sessions/id/actions", "POST") {
		t.Fatal("expired trial must block display but allow stopping")
	}
	if !s.trialBlocked("/api/claude-desktop/start", "POST") {
		t.Error("expired desktop allowed")
	}
	if s.trialBlocked("/api/projects/save", "POST") || s.trialBlocked("/api/desktop-license", "POST") || s.trialBlocked("/api/stop", "POST") {
		t.Fatal("cannot activate or stop")
	}
	codes, _ := store.IssueBatch(1)
	if _, err := s.redeemOnline(context.Background(), codes[0]); err != nil {
		t.Fatal(err)
	}
	if s.trialBlocked("/api/terminals", "POST") || s.requireLicense() != nil {
		t.Fatal("paid activation")
	}
	s.clearTrial()
}

func TestAnonymousTrialStartup(t *testing.T) {
	public, private, _ := ed25519.GenerateKey(nil)
	key, client := licensePublicKey, activationHTTP
	t.Cleanup(func() { licensePublicKey, activationHTTP = key, client })
	licensePublicKey = base64.RawURLEncoding.EncodeToString(public)
	store := license.NewStore(t.TempDir(), private)
	activationHTTP = fakeAccountService(t, store)
	s, gate := interfaceMonitorServer(t)
	var err error
	s.account, err = loadLocalAccount(s.profile)
	if err != nil {
		t.Fatal(err)
	}
	if err = s.account.trustedLogin("create", "", t.TempDir()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.clearTrial)
	if err = store.SetTrialMinutes(725); err != nil {
		t.Fatal(err)
	}
	if err = s.admitStartup(); err != nil {
		t.Fatalf("no account should be necessary: %v", err)
	}
	if err = s.completeTrial(t.Context()); err != nil || s.trialView().State != "eligible" || s.requireLicense() == nil {
		t.Fatal("preparation started a trial", err)
	}
	s.ready = true
	grantTestGate(t, gate)
	if err = s.completeTrial(t.Context()); err != nil {
		t.Fatal(err)
	}
	v := s.trialView()
	if v.Account != "" || v.State != "trial" || v.Remaining < 43490 || s.requireLicense() != nil {
		t.Fatal(v)
	}
	if r, e := s.loadOnlineRecord(); e != nil || r != nil {
		t.Fatal("unexpected online registration")
	}
	s.trial.mu.Lock()
	s.trial.timer.Stop()
	s.trial.state = license.Trial{}
	s.trial.mu.Unlock()
	req := httptest.NewRequest("GET", "/api/desktop-license", nil)
	req.AddCookie(&http.Cookie{Name: s.cookieName() + "-desktop", Value: trustedViewProof(s.token)})
	w := httptest.NewRecorder()
	s.desktopLicense(w, req)
	var restored licenseView
	if json.Unmarshal(w.Body.Bytes(), &restored) != nil || restored.State != "trial" || restored.Expires != v.Expires {
		t.Fatal(w.Body.String())
	}
	link := httptest.NewRequest("POST", "/api/account/link", strings.NewReader(`{"kind":"register","username":"LinkedUser","password":"password1","confirm_password":"password1"}`))
	link.SetPathValue("action", "link")
	link.Header.Set("Content-Type", "application/json")
	link.AddCookie(&http.Cookie{Name: s.cookieName() + "-desktop", Value: trustedViewProof(s.token)})
	w = httptest.NewRecorder()
	s.accountAction(w, link)
	if w.Code != http.StatusOK {
		t.Fatal(w.Code, w.Body.String())
	}
	if s.trialBlocked("/api/terminals", "POST") || s.trialView().State != "trial" || s.trialView().Expires != v.Expires || s.trialView().Account != "LinkedUser" {
		t.Fatal("link interrupted active trial", s.trialView())
	}
}

func TestExpiredTrialContactThroughDesktop(t *testing.T) {
	_, key, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	store := license.NewStore(t.TempDir(), key)
	old := activationHTTP
	activationHTTP = fakeAccountService(t, store)
	t.Cleanup(func() { activationHTTP = old })
	device, err := license.DeviceID()
	if err != nil {
		t.Fatal(err)
	}
	if _, err = store.DeviceTrialGrant(device, true, time.Now().Add(-7*time.Hour)); err != nil {
		t.Fatal(err)
	}
	for _, contact := range []string{"", "invalid"} {
		if _, err = authenticateWithContact(t.Context(), "register", "", "password1", contact); err == nil {
			t.Fatal("missing contact accepted")
		}
	}
	reply, err := authenticateWithContact(t.Context(), "register", "", "password1", "  test@example.org ")
	if err != nil {
		t.Fatal(err)
	}
	user, err := store.User(reply.Account.ID, time.Now())
	if err != nil || user.Contact != "test@example.org" {
		t.Fatal("missing contact", err)
	}
}

func TestCreatedAccountSurvivesSessionWriteFailure(t *testing.T) {
	store, public, err := license.NewPaymentSandbox(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	key, client := licensePublicKey, activationHTTP
	t.Cleanup(func() { licensePublicKey, activationHTTP = key, client })
	licensePublicKey = base64.RawURLEncoding.EncodeToString(public)
	activationHTTP = fakeAccountService(t, store)
	s := onlineTestServer(t)
	if err = os.Mkdir(s.onlinePath(), 0700); err != nil {
		t.Fatal(err)
	}
	r := httptest.NewRequest("POST", "/api/account/create", strings.NewReader(`{"username":"buyer","password":"password1","confirm_password":"password1"}`))
	r.SetPathValue("action", "create")
	r.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	s.accountAction(w, r)
	if w.Code != 200 || !s.account.exists() || !strings.Contains(w.Body.String(), `"online_session_unsaved":true`) {
		t.Fatalf("%v %s", w.Code, w.Body.String())
	}
	if err = os.Remove(s.onlinePath()); err != nil {
		t.Fatal(err)
	}
	reply, err := onlineAuthenticate(r.Context(), "login", "buyer", "password1")
	if err != nil {
		t.Fatal(err)
	}
	if err = s.saveOnlineSession(reply); err != nil {
		t.Fatal(err)
	}
	if _, token, err := s.onlineSession(); err != nil || token == "" {
		t.Fatal("login recovery", err)
	}
}
