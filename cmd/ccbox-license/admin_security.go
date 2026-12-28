package main

import (
	"cmp"
	"crypto/rand"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/sylvinus/agent-vm/internal/host"
	"golang.org/x/crypto/argon2"
)

// Security state is published only after a successful atomic replacement.
// Writers acquire loginMu before mu. Readers hold either lock.
type securityConfig struct {
	loginPolicy
	Operators map[string]managedOperator `json:"operators"`
}

type loginPolicy struct {
	IdleMinutes int `json:"idle_minutes"`
	MaxFailures int `json:"max_failures"`
}

func (p loginPolicy) idle() time.Duration { return time.Duration(p.IdleMinutes) * time.Minute }

// A session-only cookie may survive browser session restoration. Bound its
// server-side lifetime even when idle expiry is disabled.
func (p loginPolicy) deadline(s *session) time.Time {
	if p.IdleMinutes == 0 {
		return s.started.Add(browserSessionLimit)
	}
	return s.seen.Add(p.idle())
}

func (p loginPolicy) valid() bool {
	return (p.IdleMinutes == 0 || p.IdleMinutes >= 5 && p.IdleMinutes <= 240) && p.MaxFailures >= 3 && p.MaxFailures <= 20
}

type managedOperator struct {
	Role     string `json:"role"`
	Disabled bool   `json:"disabled"`
	Salt     []byte `json:"salt"`
	Hash     []byte `json:"argon2id"`
}

// Match the cost parameters used for CCBox account passwords.
func operatorHash(password string, salt []byte) []byte {
	return argon2.IDKey([]byte(password), salt, 2, 19*1024, 1, 32)
}

func (op managedOperator) accepts(password string) bool {
	return subtle.ConstantTimeCompare(operatorHash(password, op.Salt), op.Hash) == 1
}

func (a *adminServer) registerSecurity(mux *http.ServeMux) {
	a.security = securityConfig{loginPolicy{MaxFailures: maxLoginFailures}, map[string]managedOperator{}}
	if err := a.loadSecurity(); err != nil {
		// Keep file-provisioned access available for recovery. Never overwrite
		// a damaged or conflicting file with a fresh set of credentials.
		log.Print("administrator security configuration unavailable; managed operators disabled")
		a.security.IdleMinutes = 45 // Restrict recovery sessions when the saved policy cannot be read.
		a.securityErr = apiError{http.StatusServiceUnavailable, "后台安全配置不可用，请检查服务端安全文件、权限及重复账号"}
	}
	for _, method := range []string{"GET", "POST"} {
		mux.HandleFunc(method+" "+adminPrefix+"api/operators", a.api(true, a.manageOperators))
		mux.HandleFunc(method+" "+adminPrefix+"api/security", a.api(true, a.loginSecurity))
	}
	mux.HandleFunc("POST "+adminPrefix+"api/security/revoke", a.api(true, a.revokeSession))
}

func (a *adminServer) securityFile() string { return filepath.Join(a.audit.dir, "admin-security.json") }

func validOperatorName(user string) bool {
	return validUsername(user) && strings.IndexFunc(user, func(r rune) bool { return !unicode.IsPrint(r) || unicode.IsSpace(r) }) < 0
}

// Match both the file operator lowercase rule and Unicode case folding.
// The two differ for some names, including i and İ.
func sameOperatorName(a, b string) bool {
	return strings.EqualFold(a, b) || strings.ToLower(a) == strings.ToLower(b)
}

func (a *adminServer) reservedName(user string) bool {
	return sameOperatorName(a.user, user) || slices.ContainsFunc(a.operators, func(op operator) bool { return sameOperatorName(op.user, user) })
}

func (a *adminServer) loadSecurity() error {
	file := a.securityFile()
	if err := host.CheckPrivateFile(file); errors.Is(err, os.ErrNotExist) {
		return nil
	} else if err != nil {
		return err
	}
	f, err := os.Open(file)
	if err != nil {
		return err
	}
	defer f.Close()
	d := json.NewDecoder(f)
	d.DisallowUnknownFields()
	config := securityConfig{loginPolicy: loginPolicy{IdleMinutes: -1}}
	if err = d.Decode(&config); err != nil {
		return err
	}
	if d.Decode(new(any)) != io.EOF || !config.valid() || config.Operators == nil {
		return errors.New("invalid administrator security policy")
	}
	var seen []string
	for user, op := range config.Operators {
		if !validOperatorName(user) || a.reservedName(user) || !roleKnown(op.Role) || len(op.Salt) != 16 || len(op.Hash) != 32 {
			return errors.New("invalid managed operator")
		}
		if slices.ContainsFunc(seen, func(name string) bool { return sameOperatorName(user, name) }) {
			return errors.New("duplicate managed operator")
		}
		seen = append(seen, user)
	}
	a.security = config
	return nil
}

func (a *adminServer) saveSecurity(config securityConfig) error {
	if err := host.EnsurePrivateDir(a.audit.dir); err != nil {
		return err
	}
	f, err := os.CreateTemp(a.audit.dir, ".admin-security-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if err = host.ProtectFile(f.Name()); err == nil {
		err = json.NewEncoder(f).Encode(config)
	}
	if err == nil {
		err = f.Sync()
	}
	if err = errors.Join(err, f.Close()); err != nil {
		return err
	}
	if err = os.Rename(f.Name(), a.securityFile()); err != nil {
		return err
	}
	a.security = config
	return nil
}

type operatorView struct {
	User     string `json:"user"`
	Role     string `json:"role"`
	Source   string `json:"source"`
	Disabled bool   `json:"disabled"`
	Sessions int    `json:"sessions"`
}

func (a *adminServer) operatorList() any {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.pruneSessions(a.now())
	active := map[string]int{}
	for _, s := range a.sessions {
		active[s.user]++
	}
	rows := []operatorView{{a.user, "owner", "owner", false, active[a.user]}}
	for _, op := range a.operators {
		rows = append(rows, operatorView{op.user, op.role, "file", false, active[op.user]})
	}
	for _, user := range slices.Sorted(maps.Keys(a.security.Operators)) {
		op := a.security.Operators[user]
		rows = append(rows, operatorView{user, op.Role, "managed", op.Disabled, active[user]})
	}
	return map[string]any{"items": rows}
}

func (a *adminServer) manageOperators(r *http.Request, token string) (any, error) {
	if a.securityErr != nil {
		return nil, a.securityErr
	}
	if r.Method != http.MethodPost {
		return a.operatorList(), nil
	}
	var in struct{ Action, User, Role, Password string }
	if err := decodeBody(r, &in); err != nil {
		return nil, err
	}
	if !validOperatorName(in.User) {
		return nil, badRequest("账号不可为空或包含空白字符，最多 64 字节")
	}
	if a.reservedName(in.User) {
		return nil, badRequest("管理员和文件账号只能在服务端管理")
	}
	a.loginMu.Lock()
	defer a.loginMu.Unlock()
	next := a.security
	op, exists := next.Operators[in.User]
	if in.Action == "create" {
		for user := range next.Operators {
			if sameOperatorName(in.User, user) {
				return nil, badRequest("账号已存在")
			}
		}
	} else if !exists {
		return nil, badRequest("找不到可管理的账号")
	}
	if in.Action == "role" || in.Action == "create" {
		if !roleKnown(in.Role) {
			return nil, badRequest("请选择有效角色")
		}
		op.Role = in.Role
	} else if in.Role != "" {
		return nil, badRequest("本次操作不能更改角色")
	}
	if in.Action == "reset" || in.Action == "create" {
		if utf8.RuneCountInString(strings.TrimSpace(in.Password)) < 12 || len(in.Password) > 1024 {
			return nil, badRequest("密码至少需要 12 个字符，最多 1024 字节")
		}
		op.Salt = make([]byte, 16)
		if _, err := rand.Read(op.Salt); err != nil {
			return nil, err
		}
		op.Hash = operatorHash(in.Password, op.Salt)
	} else if in.Password != "" {
		return nil, badRequest("本次操作不能更改密码")
	}
	switch in.Action {
	case "disable":
		op.Disabled = true
	case "enable":
		op.Disabled = false
	case "create", "reset", "role":
	default:
		return nil, badRequest("未知的账号操作")
	}
	next.Operators = maps.Clone(next.Operators)
	next.Operators[in.User] = op
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.sessions[token] == nil {
		return nil, apiError{http.StatusUnauthorized, "请重新登录"}
	}
	if err := a.saveSecurity(next); err != nil {
		return nil, apiError{http.StatusServiceUnavailable, "无法保存后台账号，请检查安全配置目录权限和剩余空间"}
	}
	for key, s := range a.sessions {
		if s.user == in.User {
			delete(a.sessions, key)
		}
	}
	a.audit.recordBy(actor(r), a.now(), "operators."+in.Action, in.User+" · "+op.Role, clientAddress(r))
	return map[string]bool{"ok": true}, nil
}

func (a *adminServer) pruneSessions(now time.Time) {
	for key, s := range a.sessions {
		if !now.Before(a.security.deadline(s)) {
			delete(a.sessions, key)
		}
	}
}

type sessionView struct {
	ID      string `json:"id"`
	User    string `json:"user"`
	Role    string `json:"role"`
	Address string `json:"address"`
	Started int64  `json:"started"`
	Seen    int64  `json:"seen"`
	Current bool   `json:"current"`
}

func (a *adminServer) loginSecurity(r *http.Request, token string) (any, error) {
	if r.Method == http.MethodPost {
		if a.securityErr != nil {
			return nil, a.securityErr
		}
		policy := loginPolicy{IdleMinutes: -1}
		if err := decodeBody(r, &policy); err != nil {
			return nil, err
		}
		if !policy.valid() {
			return nil, badRequest("请关闭闲置退出或设置 5–240 分钟，登录失败次数应为 3–20 次")
		}
		a.loginMu.Lock()
		defer a.loginMu.Unlock()
		a.mu.Lock()
		defer a.mu.Unlock()
		// Discard expired sessions before a longer idle limit can revive them.
		a.pruneSessions(a.now())
		if a.sessions[token] == nil {
			return nil, apiError{http.StatusUnauthorized, "请重新登录"}
		}
		next := a.security
		next.loginPolicy = policy
		if err := a.saveSecurity(next); err != nil {
			return nil, apiError{http.StatusServiceUnavailable, "无法保存登录策略，请检查安全配置目录权限和剩余空间"}
		}
		a.pruneSessions(a.now())
		label := "关闭闲置退出"
		if policy.IdleMinutes > 0 {
			label = fmt.Sprintf("闲置 %d 分钟后退出", policy.IdleMinutes)
		}
		a.audit.recordBy(actor(r), a.now(), "security.policy", fmt.Sprintf("%s · 每 15 分钟 %d 次", label, policy.MaxFailures), clientAddress(r))
		return policy, nil
	}
	entries, err := a.audit.read(500)
	if err != nil {
		return nil, err
	}
	events := []auditEntry{}
	for _, e := range entries {
		switch e.Action {
		case "login", "login.failed", "login.blocked", "logout", "security.revoke":
			events = append(events, e)
		}
		if len(events) >= 50 {
			break
		}
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	a.pruneSessions(a.now())
	rows := []sessionView{}
	for key, s := range a.sessions {
		rows = append(rows, sessionView{s.id, s.user, s.role, s.address, s.started.Unix(), s.seen.Unix(), key == token})
	}
	slices.SortFunc(rows, func(x, y sessionView) int { return cmp.Compare(y.Seen, x.Seen) })
	return map[string]any{"policy": a.security.loginPolicy, "sessions": rows, "events": events, "read_only": a.securityErr != nil}, nil
}

func (a *adminServer) revokeSession(r *http.Request, token string) (any, error) {
	var in struct{ ID string }
	if err := decodeBody(r, &in); err != nil {
		return nil, err
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	a.pruneSessions(a.now())
	if a.sessions[token] == nil {
		return nil, apiError{http.StatusUnauthorized, "请重新登录"}
	}
	for key, s := range a.sessions {
		if s.id != in.ID || in.ID == "" {
			continue
		}
		if key == token {
			return nil, badRequest("请使用退出登录结束当前会话")
		}
		delete(a.sessions, key)
		a.audit.recordBy(actor(r), a.now(), "security.revoke", s.user+" · "+s.address, clientAddress(r))
		return map[string]bool{"ok": true}, nil
	}
	return nil, badRequest("此会话已结束，请刷新列表")
}
