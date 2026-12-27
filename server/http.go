package main

import (
	"bytes"
	"embed"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"net/http"
	"path"
	"strconv"
	"strings"
	"time"
)

//go:embed all:webdist
var web embed.FS

type api struct {
	cfg     Config
	store   Store
	client  *http.Client
	uploads chan struct{}
	logins  loginThrottle
}

func newHandler(cfg Config, store Store) http.Handler {
	slots := cfg.TranslationSlots
	if slots <= 0 {
		slots = 8
	}
	a := &api{
		cfg:     cfg,
		store:   store,
		uploads: make(chan struct{}, slots),
		client: &http.Client{
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", func(w http.ResponseWriter, r *http.Request) {
		respond(w, 200, object{"ok": true, "version": cfg.Version})
	})
	mux.HandleFunc("POST /api/admin/login", a.adminLogin)
	mux.HandleFunc("GET /api/admin/overview", a.admin(a.overview))
	mux.HandleFunc("GET /api/admin/deepseek-key", a.admin(a.revealKey))
	mux.HandleFunc("PUT /api/admin/deepseek-key", a.admin(a.setKey))
	mux.HandleFunc("POST /api/admin/deepseek-test", a.admin(a.probe))
	mux.HandleFunc("POST /api/admin/users", a.admin(a.createUser))
	mux.HandleFunc("PUT /api/admin/users/{id}/password", a.admin(a.resetPassword))
	mux.HandleFunc("DELETE /api/admin/users/{id}", a.admin(a.deleteUser))
	mux.HandleFunc("POST /api/auth/login", a.userLogin)
	mux.HandleFunc("GET /api/auth/me", a.user(func(w http.ResponseWriter, r *http.Request, user Account) {
		respond(w, 200, user)
	}))
	mux.HandleFunc("POST /api/translate", a.user(a.translate))
	mux.HandleFunc("GET /api/translations", a.user(a.history))
	mux.HandleFunc("DELETE /api/translations/{id}", a.user(a.deleteTranslation))
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) { failCode(w, 404, "ROUTE_NOT_FOUND", "接口不存在") })
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		if r.URL.Path != "/api" && !strings.HasPrefix(r.URL.Path, "/api/") {
			serveSPA(w, r)
			return
		}
		h := w.Header()
		h.Set("Cache-Control", "no-store")
		h.Set("Access-Control-Allow-Origin", "*")
		h.Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
		h.Set("Access-Control-Allow-Headers", "Authorization, Content-Type")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		mux.ServeHTTP(w, r)
	})
}

func serveSPA(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	name := strings.TrimPrefix(r.URL.Path, "/")
	var data []byte
	if fs.ValidPath(name) && !strings.HasPrefix(name, ".") {
		data, _ = web.ReadFile("webdist/" + name)
	}
	if data == nil {
		if path.Ext(name) != "" || strings.HasPrefix(name, "assets/") {
			http.NotFound(w, r)
			return
		}
		name = "index.html"
		data, _ = web.ReadFile("webdist/index.html")
		if data == nil {
			data = []byte(`<!doctype html><meta charset="utf-8"><title>撮訳</title>Build the console with npm run build in web/.`)
		}
	}
	if strings.HasPrefix(name, "assets/") {
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	} else {
		w.Header().Set("Cache-Control", "no-cache")
	}
	http.ServeContent(w, r, name, time.Time{}, bytes.NewReader(data))
}

type object map[string]any

func respond(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

func failCode(w http.ResponseWriter, status int, code, message string) {
	respond(w, status, object{"error": message, "code": code})
}

func internalError(w http.ResponseWriter) {
	failCode(w, 500, "INTERNAL_ERROR", "服务端内部错误")
}

func userDeleted(w http.ResponseWriter) {
	failCode(w, 401, "USER_DELETED", "该账号已被管理员删除")
}

func writeChange(w http.ResponseWriter, err error, code, missing string) {
	switch {
	case errors.Is(err, errNotFound):
		failCode(w, 404, code, missing)
	case err != nil:
		internalError(w)
	default:
		respond(w, 200, object{"ok": true})
	}
}

func pathID(r *http.Request) int64 {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		return 0
	}
	return id
}

func readJSON(w http.ResponseWriter, r *http.Request, dst any, optional bool) bool {
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 64<<10))
	if err == nil && optional && len(bytes.TrimSpace(body)) == 0 {
		return true
	}
	if err != nil || json.Unmarshal(body, dst) != nil {
		failCode(w, 400, "BAD_JSON", "请求 JSON 无效")
		return false
	}
	return true
}
