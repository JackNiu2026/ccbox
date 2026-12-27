package main

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"strings"
	"unicode/utf8"

	"github.com/sylvinus/agent-vm/internal/host"
)

// Operators provisioned from private files at startup are read-only in the UI.
// Only the original administrator can grant entitlements or change the trial.
type operator struct {
	user           string
	name, password [32]byte
	role           string
}
type operatorKey struct{}
type operatorRoleKey struct{}

func (a *adminServer) loadOperators(file string) error {
	if file == "" {
		return nil
	}
	if err := host.CheckPrivateFile(file); err != nil {
		return err
	}
	f, err := os.Open(file)
	if err != nil {
		return err
	}
	defer f.Close()
	var entries []struct {
		User         string `json:"user"`
		Role         string `json:"role"`
		PasswordFile string `json:"password_file"`
	}
	d := json.NewDecoder(f)
	d.DisallowUnknownFields()
	if err = d.Decode(&entries); err != nil {
		return err
	}
	if d.Decode(new(any)) != io.EOF {
		return errors.New("unexpected data in operator configuration")
	}
	seen := map[string]bool{strings.ToLower(a.user): true}
	var result []operator
	for _, e := range entries {
		key := strings.ToLower(e.User)
		if !validUsername(e.User) || seen[key] || !roleKnown(e.Role) {
			return errors.New("invalid administrator name, role or duplicate")
		}
		seen[key] = true
		if err = host.CheckPrivateFile(e.PasswordFile); err != nil {
			return err
		}
		raw, err := os.ReadFile(e.PasswordFile)
		if err != nil {
			return err
		}
		password := strings.TrimSpace(string(raw))
		if utf8.RuneCountInString(password) < 12 {
			return errors.New("additional administrator password must have at least 12 characters")
		}
		result = append(result, operator{e.User, sha256.Sum256([]byte(e.User)), sha256.Sum256([]byte(password)), e.Role})
	}
	a.operators = result
	return nil
}

func roleKnown(role string) bool {
	return role == "viewer" || role == "support" || role == "operations" || role == "publisher"
}

func (a *adminServer) authenticate(name, password string) string {
	user := sha256.Sum256([]byte(name))
	pass := sha256.Sum256([]byte(password))
	role := ""
	check := func(op operator) {
		if subtle.ConstantTimeCompare(user[:], op.name[:])&subtle.ConstantTimeCompare(pass[:], op.password[:]) == 1 {
			role = op.role
		}
	}
	check(operator{a.user, a.username, a.password, "owner"})
	for _, op := range a.operators {
		check(op)
	}
	if len(a.security.Operators) > 0 {
		// Also verify a dummy password for unknown and file-based names.
		op, exists := a.security.Operators[name]
		valid := op.accepts(password)
		if exists && valid && !op.Disabled && role == "" {
			role = op.Role
		}
	}
	return role
}

func allowed(role, method, endpoint string) bool {
	if role == "owner" {
		return true
	}
	if !roleKnown(role) {
		return false
	}
	if method == "POST" {
		if endpoint == "logout" {
			return true
		}
		switch role {
		case "publisher":
			return endpoint == "updates"
		case "support":
			return endpoint == "codes/lookup" || endpoint == "reminders"
		case "operations":
			return endpoint == "products" || endpoint == "storefront" || endpoint == "categories" || endpoint == "supplier" || endpoint == "codes" || endpoint == "codes/lookup" || endpoint == "sales" || endpoint == "reminders" || endpoint == "channels" || endpoint == "versions"
		}
		return false
	}
	if method != "GET" && method != "HEAD" {
		return false
	}
	switch endpoint {
	case "session":
		return true
	case "updates":
		return role == "publisher"
	case "business":
		return role == "operations" || role == "viewer"
	case "overview":
		return role == "support" || role == "operations"
	case "products", "orders":
		return role == "operations"
	case "users", "users/detail", "codes", "batches", "devices", "sales", "reminders", "search":
		return role == "support" || role == "operations"
	}
	return false
}

func (a *adminServer) authorize(r *http.Request, token string) (*http.Request, error) {
	a.mu.Lock()
	current := a.sessions[token]
	a.mu.Unlock()
	if current == nil {
		return nil, apiError{http.StatusUnauthorized, "请重新登录"}
	}
	if !allowed(current.role, r.Method, strings.TrimPrefix(r.URL.Path, adminPrefix+"api/")) {
		return nil, apiError{http.StatusForbidden, "当前角色无权执行此操作"}
	}
	ctx := context.WithValue(r.Context(), operatorKey{}, current.user)
	return r.WithContext(context.WithValue(ctx, operatorRoleKey{}, current.role)), nil
}

func actorRole(r *http.Request) string {
	role, _ := r.Context().Value(operatorRoleKey{}).(string)
	return role
}

func actor(r *http.Request) string {
	name, _ := r.Context().Value(operatorKey{}).(string)
	return name
}
