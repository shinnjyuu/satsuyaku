package main

import (
	"errors"
	"net/http"
	"regexp"
	"strings"
	"unicode/utf8"

	"golang.org/x/crypto/bcrypt"
)

func maskKey(key string) string {
	if key == "" {
		return ""
	}
	runes := []rune(key)
	if len(runes) <= 8 {
		return "••••••••"
	}
	return string(runes[:3]) + "••••••••••••••" + string(runes[len(runes)-4:])
}

func keyInfo(key string) object {
	return object{"configured": key != "", "masked_key": maskKey(key), "model": model}
}

func (a *api) overview(w http.ResponseWriter, r *http.Request) {
	users, err := a.store.Users(r.Context())
	if err != nil {
		internalError(w)
		return
	}
	key, err := a.store.APIKey(r.Context())
	if err != nil {
		internalError(w)
		return
	}
	var total int64
	for _, u := range users {
		total += u.TranslationCount
	}
	ds := keyInfo(key)
	respond(w, 200, object{
		"version": a.cfg.Version, "users_count": len(users), "translations_count": total,
		"images_stored_bytes": 0, "deepseek": ds, "users": users,
	})
}

type keyInput struct {
	Key string `json:"api_key"`
}

func (a *api) revealKey(w http.ResponseWriter, r *http.Request) {
	key, err := a.store.APIKey(r.Context())
	if err != nil {
		internalError(w)
		return
	}
	respond(w, 200, keyInput{Key: key})
}

func (a *api) setKey(w http.ResponseWriter, r *http.Request) {
	var in keyInput
	if !readJSON(w, r, &in, false) {
		return
	}
	key := strings.TrimSpace(in.Key)
	if err := a.store.SetAPIKey(r.Context(), key); err != nil {
		internalError(w)
		return
	}
	respond(w, 200, keyInfo(key))
}

var usernamePattern = regexp.MustCompile(`^[a-zA-Z0-9_.-]{2,32}$`)

func passwordHash(w http.ResponseWriter, password, code, message string) (string, bool) {
	if utf8.RuneCountInString(password) < 6 {
		failCode(w, 400, code, message)
		return "", false
	}
	if len(password) > 72 {
		failCode(w, 400, "PASSWORD_TOO_LONG", "密码不能超过 72 字节")
		return "", false
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		internalError(w)
		return "", false
	}
	return string(hash), true
}

func (a *api) createUser(w http.ResponseWriter, r *http.Request) {
	var in credentials
	if !readJSON(w, r, &in, false) {
		return
	}
	if !usernamePattern.MatchString(in.Username) {
		failCode(w, 400, "INVALID_USERNAME", "用户名需为 2–32 位字母、数字或 _ . -")
		return
	}
	hash, ok := passwordHash(w, in.Password, "INITIAL_PASSWORD_TOO_SHORT", "初始密码至少 6 位")
	if !ok {
		return
	}
	u, err := a.store.CreateUser(r.Context(), in.Username, hash)
	if errors.Is(err, errDuplicate) {
		failCode(w, 409, "USERNAME_EXISTS", "用户名已存在")
		return
	}
	if err != nil {
		internalError(w)
		return
	}
	respond(w, 201, u)
}

func (a *api) resetPassword(w http.ResponseWriter, r *http.Request) {
	var in credentials
	if !readJSON(w, r, &in, false) {
		return
	}
	hash, ok := passwordHash(w, in.Password, "NEW_PASSWORD_TOO_SHORT", "新密码至少 6 位")
	if !ok {
		return
	}
	writeChange(w, a.store.ResetPassword(r.Context(), pathID(r), hash), "USER_NOT_FOUND", "用户不存在")
}

func (a *api) deleteUser(w http.ResponseWriter, r *http.Request) {
	writeChange(w, a.store.DeleteUser(r.Context(), pathID(r)), "USER_NOT_FOUND", "用户不存在")
}
