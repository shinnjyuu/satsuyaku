package main

import (
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/bcrypt"
)

type claims struct {
	Role    string `json:"role"`
	Subject string `json:"sub"`
	UID     int64  `json:"uid,omitempty"`
	Version int64  `json:"ver"`
	Expires int64  `json:"exp"`
}

var jwtHeader = base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"HS256","typ":"JWT"}`))

func (a *api) signature(data string) []byte {
	mac := hmac.New(sha256.New, a.cfg.JWTSecret)
	mac.Write([]byte(data))
	return mac.Sum(nil)
}

func (a *api) issue(c claims) string {
	payload, _ := json.Marshal(c)
	data := jwtHeader + "." + base64.RawURLEncoding.EncodeToString(payload)
	return data + "." + base64.RawURLEncoding.EncodeToString(a.signature(data))
}

func (a *api) verify(r *http.Request, role string) (claims, bool) {
	var c claims
	scheme, token, ok := strings.Cut(r.Header.Get("Authorization"), " ")
	if !ok || !strings.EqualFold(scheme, "Bearer") {
		return c, false
	}
	p := strings.SplitN(token, ".", 3)
	if len(p) != 3 || p[0] != jwtHeader {
		return c, false
	}
	sig, err := base64.RawURLEncoding.Strict().DecodeString(p[2])
	if err != nil || !hmac.Equal(sig, a.signature(p[0]+"."+p[1])) {
		return c, false
	}
	raw, err := base64.RawURLEncoding.DecodeString(p[1])
	if err != nil || json.Unmarshal(raw, &c) != nil {
		return c, false
	}
	return c, c.Role == role && c.Expires > time.Now().Unix()
}

func (a *api) admin(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if _, ok := a.verify(r, "admin"); !ok {
			failCode(w, 401, "UNAUTHORIZED", "请重新登录")
			return
		}
		next(w, r)
	}
}

func (a *api) user(next func(http.ResponseWriter, *http.Request, Account)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		c, ok := a.verify(r, "user")
		if !ok || c.UID <= 0 {
			failCode(w, 401, "UNAUTHORIZED", "请重新登录")
			return
		}
		if account, ok := a.currentAccount(w, r, c.UID, c.Version); ok {
			next(w, r, account)
		}
	}
}

func (a *api) currentAccount(w http.ResponseWriter, r *http.Request, id, version int64) (Account, bool) {
	account, err := a.store.AccountByID(r.Context(), id)
	switch {
	case errors.Is(err, errNotFound):
		userDeleted(w)
	case err != nil:
		internalError(w)
	case account.TokenVersion != version:
		failCode(w, 401, "UNAUTHORIZED", "请重新登录")
	default:
		return account, true
	}
	return Account{}, false
}

// Count failures per direct peer. Forwarding headers are untrusted by default.
const loginFailureLimit = 10

type loginThrottle struct {
	mu       sync.Mutex
	failures map[string]int
	reset    time.Time
}

func (l *loginThrottle) failureCount(r *http.Request, record bool) int {
	ip, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		ip = r.RemoteAddr
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if now := time.Now(); !now.Before(l.reset) {
		l.failures = make(map[string]int)
		l.reset = now.Add(time.Minute)
	}
	if record {
		l.failures[ip]++
	}
	return l.failures[ip]
}

var dummyPasswordHash = func() []byte {
	hash, err := bcrypt.GenerateFromPassword([]byte("missing account"), bcrypt.DefaultCost)
	if err != nil {
		panic(err)
	}
	return hash
}()

type credentials struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

func equalCredential(s, expected string) int {
	x, y := sha256.Sum256([]byte(s)), sha256.Sum256([]byte(expected))
	return subtle.ConstantTimeCompare(x[:], y[:])
}

func (a *api) adminLogin(w http.ResponseWriter, r *http.Request) {
	if a.logins.failureCount(r, false) >= loginFailureLimit {
		failCode(w, 429, "LOGIN_RATE_LIMITED", "登录尝试过于频繁，请稍后重试")
		return
	}
	var in credentials
	if !readJSON(w, r, &in, false) {
		return
	}
	if equalCredential(in.Username, a.cfg.AdminUser)&equalCredential(in.Password, a.cfg.AdminPass) != 1 {
		a.logins.failureCount(r, true)
		failCode(w, 401, "INVALID_ADMIN_CREDENTIALS", "凭据不正确")
		return
	}
	token := a.issue(claims{Role: "admin", Subject: in.Username, Expires: time.Now().Add(7 * 24 * time.Hour).Unix()})
	respond(w, 200, object{"token": token, "username": in.Username})
}

func (a *api) userLogin(w http.ResponseWriter, r *http.Request) {
	if a.logins.failureCount(r, false) >= loginFailureLimit {
		failCode(w, 429, "LOGIN_RATE_LIMITED", "登录尝试过于频繁，请稍后重试")
		return
	}
	var in credentials
	if !readJSON(w, r, &in, false) {
		return
	}
	u, err := a.store.UserByName(r.Context(), in.Username)
	if err != nil && !errors.Is(err, errNotFound) {
		internalError(w)
		return
	}
	hash := []byte(u.PasswordHash)
	if err != nil {
		hash = dummyPasswordHash
	}
	if bcrypt.CompareHashAndPassword(hash, []byte(in.Password)) != nil || err != nil || len(in.Password) > 72 {
		a.logins.failureCount(r, true)
		failCode(w, 401, "INVALID_CREDENTIALS", "用户名或密码错误")
		return
	}
	token := a.issue(claims{Role: "user", Subject: u.Username, UID: u.ID, Version: u.TokenVersion, Expires: time.Now().Add(30 * 24 * time.Hour).Unix()})
	respond(w, 200, object{"token": token, "user": u.Account})
}
