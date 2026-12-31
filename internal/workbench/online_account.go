package workbench

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/sylvinus/agent-vm/internal/guestos"
	"github.com/sylvinus/agent-vm/internal/host"
	"github.com/sylvinus/agent-vm/internal/license"
	"github.com/sylvinus/agent-vm/internal/promotion"
)

// Online CCBox accounts. The account service runs next to the license
// service. The session token it returns is sealed with the local account
// key, so it is only usable while CCBox is unlocked; the local password still
// protects this device's data and works offline.

const onlineSessionPurpose = "online session v1"

var (
	onlineMu          sync.Mutex
	errSessionUnsaved = errors.New("账户已创建，但本机未能保存线上会话，请重新登录")
	errOnlineDisabled = errors.New("此版本未接入 CCBox 线上账户")
	errOnlineNetwork  = errors.New("无法连接 CCBox 账户服务，请检查网络后重试")
	errOnlineSignedIn = errors.New("线上账户登录已失效，请在「设置 → 账户」重新登录")
)

// onlineError carries the service's message and machine-readable code.
type onlineError struct {
	RetryAfter int
	Status     int
	Code       string
	Message    string
}

func (e *onlineError) Error() string { return e.Message }

func onlineCode(err error) string {
	var known *onlineError
	if errors.As(err, &known) {
		return known.Code
	}
	return ""
}

type onlineAccount struct {
	ID         string               `json:"id"`
	Username   string               `json:"username"`
	Expires    int64                `json:"expires,omitempty"`
	Active     bool                 `json:"active"`
	MaxDevices int                  `json:"max_devices"`
	Devices    []license.DeviceInfo `json:"devices"`
}

type onlineRecord struct {
	Version  int    `json:"version"`
	User     string `json:"user"`
	Username string `json:"username"`
	Nonce    []byte `json:"nonce"`
	Sealed   []byte `json:"sealed"`
	// Account grants never replace the independent device activation code.
	Expires   int64  `json:"expires,omitempty"`
	Grant     string `json:"grant,omitempty"`
	Revoked   bool   `json:"revoked,omitempty"`
	SignedOut bool   `json:"signed_out,omitempty"`
}

func (s *Server) onlineEnabled() bool { return s.licenseEnabled() && !s.clientOnly && !s.desktopEntry }

func onlineServiceURL(path string) string {
	return strings.TrimSuffix(licenseEndpoint, "/v1/redeem") + path
}

func (s *Server) onlinePath() string { return filepath.Join(s.profile, "online-account.json") }

func onlineDeviceMeta() (string, string) {
	name, _ := os.Hostname()
	if len([]rune(name)) > 64 {
		name = string([]rune(name)[:64])
	}
	return name, runtime.GOOS
}

// onlineCall posts JSON to the account service and decodes the reply.
func onlineCall(ctx context.Context, path, token string, body map[string]string, out any) error {
	data, _ := json.Marshal(body)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, onlineServiceURL(path), bytes.NewReader(data))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	// Older servers ignore the header and retain their local model. Older
	// clients never send it, so a server upgrade cannot change their provider.
	if path == "/v1/account/translate" {
		req.Header.Set("X-CCBox-Translation", "deepseek")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	response, err := activationHTTP.Do(req)
	if err != nil {
		return errOnlineNetwork
	}
	defer response.Body.Close()
	limit := int64(64 << 10)
	if path == "/v1/account/catalog" || path == "/v1/account/orders" || path == promotion.Endpoint {
		limit = 1 << 20
	}
	payload, err := io.ReadAll(io.LimitReader(response.Body, limit))
	if err != nil {
		return errOnlineNetwork
	}
	if response.StatusCode != http.StatusOK {
		var reply struct {
			Error string `json:"error"`
			Code  string `json:"code"`
		}
		if json.Unmarshal(payload, &reply) != nil || reply.Error == "" {
			return errOnlineNetwork
		}
		retryAfter, _ := strconv.Atoi(response.Header.Get("Retry-After"))
		return &onlineError{Status: response.StatusCode, Code: reply.Code, Message: reply.Error, RetryAfter: retryAfter}
	}
	if out == nil {
		return nil
	}
	if err := json.Unmarshal(payload, out); err != nil {
		return errOnlineNetwork
	}
	return nil
}

type onlineAuthReply struct {
	Token   string        `json:"token"`
	Account onlineAccount `json:"account"`
}

// onlineAuthenticate registers or signs in this device.
func onlineAuthenticate(ctx context.Context, mode, username, password string) (onlineAuthReply, error) {
	return authenticateWithContact(ctx, mode, username, password, "")
}
func authenticateWithContact(ctx context.Context, mode, username, password, contact string) (onlineAuthReply, error) {
	device, err := license.DeviceID()
	if err != nil {
		return onlineAuthReply{}, err
	}
	name, platform := onlineDeviceMeta()
	var reply onlineAuthReply
	body := map[string]string{"username": strings.TrimSpace(username), "password": password, "device": device, "device_name": name, "platform": platform}
	if contact = strings.TrimSpace(contact); mode == "register" && contact != "" {
		if !license.ValidContact(contact) {
			return onlineAuthReply{}, license.ErrContactRequired
		}
		body["contact"] = contact
		if body["username"] == "" {
			delete(body, "username")
		}
	}
	err = onlineCall(ctx, "/v1/auth/"+mode, "", body, &reply)
	if err == nil && (len(reply.Token) != 64 || reply.Account.ID == "") {
		err = errOnlineNetwork
	}
	return reply, err
}

func (s *Server) saveOnlineSession(reply onlineAuthReply) error {
	onlineMu.Lock()
	defer onlineMu.Unlock()
	s.grantChecked = time.Time{}
	nonce, sealed, err := s.account.sealSecret(onlineSessionPurpose, []byte(reply.Token))
	if err != nil {
		return err
	}
	next := onlineRecord{Version: 1, User: reply.Account.ID, Username: reply.Account.Username, Nonce: nonce, Sealed: sealed, Expires: reply.Account.Expires}
	// A new session is not a new device grant. Preserve the last verified
	// window on same-account login until a replacement has been verified.
	if prev, e := s.readGrantRecord(); e == nil && prev != nil && prev.User == next.User {
		next.Grant, next.Revoked = prev.Grant, prev.Revoked
		if prev.Grant != "" || prev.Revoked {
			next.Expires = min(prev.Expires, next.Expires)
		}
	}
	return writePrivate(s.onlinePath(), next)
}

// Apply only a reduction from a current, authenticated response. Extending
// access always requires a freshly verified device grant. Caller holds onlineMu.
func (s *Server) reduceAccountTerm(id string, expires int64) error {
	record, err := s.loadOnlineRecord()
	if err != nil {
		return err
	}
	if record == nil || record.User != id {
		return errOnlineSignedIn
	}
	if expires >= record.Expires {
		return nil
	}
	record.Expires = expires
	if expires <= time.Now().Unix() {
		record.Grant = ""
		record.Revoked = true
	}
	return writePrivate(s.onlinePath(), record)
}

func (s *Server) loadOnlineRecord() (*onlineRecord, error) {
	record, err := s.readGrantRecord()
	if record != nil && record.SignedOut {
		return nil, nil
	}
	return record, err
}

// After explicit sign-out only a bounded device grant can remain, never
// the account name, login material or access to authenticated APIs.
func (s *Server) readGrantRecord() (*onlineRecord, error) {
	path := s.onlinePath()
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if err := host.CheckPrivateFile(path); err != nil {
		return nil, err
	}
	var record onlineRecord
	if len(data) > 8<<10 || json.Unmarshal(data, &record) != nil || record.Version != 1 || record.User == "" {
		return nil, errors.New("线上账户记录损坏，请重新登录")
	}
	return &record, nil
}

// onlineSession returns the signed-in account's token, or "" when this
// device is not signed in.
func (s *Server) onlineSession() (*onlineRecord, string, error) {
	record, err := s.loadOnlineRecord()
	if err != nil || record == nil {
		return nil, "", err
	}
	if s.account == nil {
		return record, "", nil
	}
	token, err := s.account.openSecret(onlineSessionPurpose, record.Nonce, record.Sealed)
	if err != nil {
		return record, "", err
	}
	return record, string(token), nil
}

func (s *Server) clearOnlineSession() error {
	onlineMu.Lock()
	defer onlineMu.Unlock()
	return s.clearOnlineSessionLocked(false)
}

func (s *Server) clearOnlineSessionLocked(disabled bool) error {
	record, err := s.readGrantRecord()
	if err == nil && record != nil && (record.Expires > 0 || record.Grant != "" || record.Revoked) {
		record.SignedOut = true
		record.Username, record.Nonce, record.Sealed = "", nil, nil
		if disabled {
			record.Grant = ""
			record.Expires = 0
			record.Revoked = true
		}
		return writePrivate(s.onlinePath(), record)
	}
	err = os.Remove(s.onlinePath())
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}

// signedInCall runs a request for the signed-in account. A rejected session
// is cleared so the app asks to sign in again.
func (s *Server) signedInCall(ctx context.Context, path string, body map[string]string, out any) error {
	onlineMu.Lock()
	defer onlineMu.Unlock()
	return s.signedInCallLocked(ctx, path, body, out)
}

func (s *Server) signedInCallLocked(ctx context.Context, path string, body map[string]string, out any) error {
	_, token, err := s.onlineSession()
	if err != nil {
		return err
	}
	if token == "" {
		return errOnlineSignedIn
	}
	device, err := license.DeviceID()
	if err != nil {
		return err
	}
	if body == nil {
		body = map[string]string{}
	}
	body["device"] = device
	err = onlineCall(ctx, path, token, body, out)
	if code := onlineCode(err); code == "session" || code == "disabled" {
		_ = s.clearOnlineSessionLocked(code == "disabled")
	}
	return err
}

const shopRefreshInterval = 5 * time.Minute

func (s *Server) refreshOnlineGrant(ctx context.Context) (licenseView, error) {
	onlineMu.Lock()
	defer onlineMu.Unlock()
	return s.refreshGrantLocked(ctx)
}

func (s *Server) refreshGrantLocked(ctx context.Context) (licenseView, error) {
	if !s.onlineEnabled() {
		return licenseView{}, errOnlineDisabled
	}
	record, err := s.loadOnlineRecord()
	if err != nil {
		return licenseView{}, err
	}
	if record == nil || s.account == nil {
		return licenseView{}, errOnlineSignedIn
	}
	var reply struct {
		Token   string
		Account onlineAccount
	}
	if err = s.signedInCallLocked(ctx, "/v1/account/grant", nil, &reply); err != nil {
		var rejected *onlineError
		if errors.As(err, &rejected) && rejected.Status == http.StatusForbidden && rejected.Code == "no_entitlement" {
			if record.Expires > time.Now().Unix() || record.Grant != "" {
				if e := s.reduceAccountTerm(record.User, time.Now().Unix()); e != nil {
					return licenseView{}, e
				}
			}
			s.grantChecked = time.Now()
		}
		return licenseView{}, err
	}
	device, err := license.DeviceID()
	if err != nil {
		return licenseView{}, err
	}
	g, err := verifyLicense(reply.Token, device)
	if err != nil || g.Account != record.User || reply.Account.ID != record.User || g.Expires > reply.Account.Expires || !g.Active(time.Now()) {
		return licenseView{}, errors.New("账号授权签名、归属或期限无效")
	}
	record.Grant, record.Expires, record.Revoked = reply.Token, reply.Account.Expires, false
	if err = writePrivate(s.onlinePath(), record); err != nil {
		return licenseView{}, errors.New("无法保存账号授权，请重试")
	}
	s.grantChecked = time.Now()
	s.clearTrial()
	v, err := s.licenseStatus()
	v.AccountExpires = record.Expires
	return v, err
}

// On the first admission after restart, recheck a cached account grant even
// if the unlock callback hasn't run yet. Transport failures keep its signed TTL.
func (s *Server) refreshGrantIfDue(ctx context.Context, scheduled bool) {
	if s.account == nil || !s.onlineEnabled() || !s.account.view().Unlocked {
		return
	}
	onlineMu.Lock()
	defer onlineMu.Unlock()
	if !scheduled && time.Since(s.grantChecked) < shopRefreshInterval {
		return
	}
	record, err := s.loadOnlineRecord()
	if err != nil || record == nil {
		return
	}
	if !s.grantChecked.IsZero() && time.Since(s.grantChecked) < 6*time.Hour && record.Grant != "" {
		device, e := license.DeviceID()
		if g, e2 := verifyLicense(record.Grant, device); e == nil && e2 == nil && !g.Shop && g.Expires > time.Now().Add(6*time.Hour).Unix() {
			return
		}
	}
	_, _ = s.refreshGrantLocked(ctx)
}

// refreshOnlineGrantSoon renews the grant in the background, for example
// right after an unlock. Failures are ignored; the next attempt retries.
func (s *Server) refreshOnlineGrantSoon() {
	if !s.onlineEnabled() {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		_, _ = s.refreshOnlineGrant(ctx)
	}()
}

// Recheck shop purchases promptly. Code-only grants retain the long cadence.
func (s *Server) onlineGrantLoop(done <-chan struct{}) {
	ticker := time.NewTicker(shopRefreshInterval)
	defer ticker.Stop()
	for {
		select {
		case <-done:
			return
		case <-ticker.C:
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			s.refreshGrantIfDue(ctx, true)
			cancel()
		}
	}
}

// redeemOnline applies a code to the signed-in account and saves a new grant.
func (s *Server) redeemOnline(ctx context.Context, code string) (licenseView, error) {
	if err := s.signedInCall(ctx, "/v1/account/redeem", map[string]string{"code": code}, nil); err != nil {
		return licenseView{}, err
	}
	return s.refreshOnlineGrant(ctx)
}

// onlineAccountView is what the settings page shows about the online account.
type onlineAccountView struct {
	TrialExpired bool           `json:"trial_expired,omitempty"`
	Enabled      bool           `json:"enabled"`
	Linked       bool           `json:"linked"`
	Username     string         `json:"username,omitempty"`
	Account      *onlineAccount `json:"account,omitempty"`
	Error        string         `json:"error,omitempty"`
}

// onlineAccountRoute serves GET /api/account/online and the signed-in
// actions on it. Callers must have unlocked CCBox in the local window.
func (s *Server) onlineAccountRoute(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if _, ok := s.account.accessFor(s.hasTrustedView(r), false); !ok || !s.hasTrustedView(r) {
		http.Error(w, "请在本机 CCBox 窗口解锁后管理线上账户", http.StatusForbidden)
		return
	}
	view := onlineAccountView{Enabled: s.onlineEnabled(), TrialExpired: s.trialView().State == "trial_expired"}
	if !view.Enabled {
		jsonReply(w, view)
		return
	}
	if r.Method == http.MethodPost {
		var input struct {
			Action string `json:"action"`
			Target string `json:"target"`
		}
		if !readJSON(w, r, &input, 1024) {
			return
		}
		var err error
		switch input.Action {
		case "remove-device":
			err = s.signedInCall(r.Context(), "/v1/account/devices/remove", map[string]string{"target": input.Target}, nil)
		case "refresh":
			_, err = s.refreshOnlineGrant(r.Context())
			if onlineCode(err) == "no_entitlement" {
				err = nil
			}
		default:
			http.Error(w, "未知操作", http.StatusBadRequest)
			return
		}
		if err != nil {
			requestError(w, err)
			return
		}
	}
	onlineMu.Lock()
	defer onlineMu.Unlock()
	record, err := s.loadOnlineRecord()
	if err != nil {
		requestError(w, err)
		return
	}
	if record == nil {
		jsonReply(w, view)
		return
	}
	view.Linked, view.Username = true, record.Username
	var reply struct {
		Account onlineAccount `json:"account"`
	}
	if err := s.signedInCallLocked(r.Context(), "/v1/account", nil, &reply); err != nil {
		if code := onlineCode(err); code == "session" || code == "disabled" {
			view.Linked = false
		}
		view.Error = err.Error()
	} else {
		view.Account = &reply.Account
		view.Username = reply.Account.Username
		if err := s.reduceAccountTerm(reply.Account.ID, reply.Account.Expires); err != nil {
			view.Error = err.Error()
		} else if reply.Account.Expires > time.Now().Unix() && (reply.Account.Expires != record.Expires || record.Grant == "") {
			_, _ = s.refreshGrantLocked(r.Context())
		}
	}
	jsonReply(w, view)
}

// createWithOnline creates the local account after registering or signing
// in online, so both use the same username and password. Builds without the
// online service keep the local-only account.
func (s *Server) createWithOnline(mode, username, password, avatar string, r *http.Request) error {
	return s.createWithContact(mode, username, password, avatar, "", r)
}
func (s *Server) createWithContact(mode, username, password, avatar, contact string, r *http.Request) error {
	mac := s.macAccountHost()
	if !s.onlineEnabled() {
		if mode == "login" {
			return errOnlineDisabled
		}
		return s.account.createAccount(username, password, avatar, mac)
	}
	if s.account.exists() {
		return errors.New("此配置已创建本地账户，请解锁后在「设置 → 账户」登录线上账户")
	}
	name := strings.TrimSpace(username)
	if err := validAccountPassword(password); err != nil {
		return err
	}
	if mode == "register" && (name != "" || contact == "") {
		if err := validAccountName(name); err != nil {
			return err
		}
	}
	if mac {
		// Check the macOS password rule before the service sees the request,
		// so a successful sign-in is never followed by a local failure.
		if err := validMacAccount(macLocalName(name), password); err != nil {
			return err
		}
	}
	reply, err := authenticateWithContact(r.Context(), mode, username, password, contact)
	if err != nil {
		return err
	}
	name = reply.Account.Username
	if mac {
		name = macLocalName(name)
	}
	if err := s.account.createAccount(name, password, avatar, mac); err != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = onlineCall(ctx, "/v1/auth/logout", reply.Token, map[string]string{}, nil)
		return err
	}
	// If saving the session fails the local account still exists; signing in
	// again from settings recovers it.
	if err := s.saveOnlineSession(reply); err != nil {
		return errSessionUnsaved
	}
	return nil
}

// changeOnlinePassword keeps the online password in step with the local
// one. It runs first, so a network failure changes neither. An account whose
// online password already differs keeps it.
func (s *Server) changeOnlinePassword(ctx context.Context, oldPassword, newPassword string) error {
	if !s.onlineEnabled() {
		return nil
	}
	if err := s.account.checkPassword(oldPassword); err != nil {
		return err
	}
	if err := validAccountPassword(newPassword); err != nil {
		return err
	}
	_, token, err := s.onlineSession()
	if err != nil || token == "" {
		return nil
	}
	err = s.signedInCall(ctx, "/v1/account/password", map[string]string{"old_password": oldPassword, "password": newPassword}, nil)
	switch code := onlineCode(err); {
	case err == nil, code == "credentials", code == "session", code == "disabled":
		return nil
	default:
		return err
	}
}

// macLocalName is the local account name for an online account on a Mac.
// There the local name is also the shared macOS login, which allows only
// lowercase letters, digits and underscores. Online names are case-insensitive
// and may also contain hyphens and dots, so map them onto that set.
func macLocalName(online string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(strings.TrimSpace(online)) {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '_' {
			b.WriteRune(r)
		} else {
			b.WriteByte('_')
		}
	}
	local := b.String()
	if local == "" || local[0] < 'a' || local[0] > 'z' {
		local = "u" + local
	}
	local = local[:min(len(local), 31)]
	if !guestos.ValidMacOSAccountName(local) {
		local = "cage_" + local
		local = local[:min(len(local), 31)]
	}
	return local
}
