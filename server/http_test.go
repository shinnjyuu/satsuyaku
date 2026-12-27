package main

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"
)

type fixture struct {
	t      *testing.T
	server *httptest.Server
	store  *InMemoryStore
	cfg    Config
}

func setup(t *testing.T) *fixture {
	t.Helper()
	upstream := httptest.NewServer(mockDeepSeek(t))
	t.Cleanup(upstream.Close)
	cfg := Config{
		AdminUser: "operator", AdminPass: "test-password", JWTSecret: []byte("test-secret"),
		Version: "0.4.0", DeepSeekBaseURL: upstream.URL,
	}
	store := NewInMemoryStore()
	server := httptest.NewServer(newHandler(cfg, store))
	t.Cleanup(server.Close)
	return &fixture{t, server, store, cfg}
}

func (f *fixture) request(method, path, token, contentType string, body io.Reader, want int) object {
	f.t.Helper()
	req, err := http.NewRequest(method, f.server.URL+path, body)
	if err != nil {
		f.t.Fatal(err)
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	req.Header.Set("Content-Type", contentType)
	resp, err := f.server.Client().Do(req)
	if err != nil {
		f.t.Fatal(err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		f.t.Fatal(err)
	}
	if resp.StatusCode != want || resp.Header.Get("Content-Type") != "application/json; charset=utf-8" {
		f.t.Fatalf("%s %s: got %d (%s), want JSON %d", method, path, resp.StatusCode, raw, want)
	}
	var out object
	if err := json.Unmarshal(raw, &out); err != nil {
		f.t.Fatal(err)
	}
	if code, _ := out["code"].(string); want >= 400 && code == "" {
		f.t.Fatalf("%s %s: missing error code: %s", method, path, raw)
	}
	return out
}

func (f *fixture) call(method, path, token string, body any, want int) object {
	f.t.Helper()
	var reader io.Reader
	if body != nil {
		encoded, err := json.Marshal(body)
		if err != nil {
			f.t.Fatal(err)
		}
		reader = bytes.NewReader(encoded)
	}
	return f.request(method, "/api/"+path, token, "application/json", reader, want)
}

func (f *fixture) admin() string {
	f.t.Helper()
	result := f.call("POST", "admin/login", "", credentials{"operator", "test-password"}, 200)
	if result["username"] != "operator" {
		f.t.Fatal(result)
	}
	return result["token"].(string)
}

func (f *fixture) create(admin, name string) string {
	f.t.Helper()
	user := credentials{name, "password"}
	f.call("POST", "admin/users", admin, user, 201)
	return f.call("POST", "auth/login", "", user, 200)["token"].(string)
}

func checkToken(t *testing.T, token, role, name string, id int64, days int) {
	t.Helper()
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		t.Fatal("malformed token")
	}
	raw, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		t.Fatal(err)
	}
	var c claims
	if json.Unmarshal(raw, &c) != nil || c.Role != role || c.Subject != name || c.UID != id {
		t.Fatalf("unexpected claims %s", raw)
	}
	left := time.Until(time.Unix(c.Expires, 0))
	want := time.Duration(days) * 24 * time.Hour
	if left < want-5*time.Second || left > want {
		t.Fatalf("expiry: %v", left)
	}
}

func TestAdminAndProbe(t *testing.T) {
	f := setup(t)
	for _, in := range []credentials{{"operator", "bad"}, {"bad", "test-password"}} {
		if got := f.call("POST", "admin/login", "", in, 401); got["code"] != "INVALID_ADMIN_CREDENTIALS" || got["error"] != "凭据不正确" {
			t.Fatal(got)
		}
	}
	token := f.admin()
	checkToken(t, token, "admin", "operator", 0, 7)
	a := api{cfg: f.cfg}
	expired := a.issue(claims{Role: "admin", Expires: time.Now().Unix() - 1})
	for _, invalid := range []string{"", token + "x", expired} {
		f.call("GET", "admin/overview", invalid, nil, 401)
	}
	f.call("GET", "auth/me", token, nil, 401)
	info := f.call("GET", "admin/overview", token, nil, 200)
	if info["version"] != "0.4.0" || info["images_stored_bytes"] != 0.0 || len(info["users"].([]any)) != 0 {
		t.Fatal(info)
	}
	probe := f.call("POST", "admin/deepseek-test", token, nil, 400)
	if probe["ok"] != false || probe["code"] != "API_KEY_UNSET" || probe["message"] != "尚未配置 API Key" || probe["latency_ms"] != 0.0 {
		t.Fatal(probe)
	}

	short := f.call("PUT", "admin/deepseek-key", token, keyInput{"12345678"}, 200)
	if short["masked_key"] != "••••••••" {
		t.Fatal(short)
	}
	key := "sk-test-secret-3f9a"
	saved := f.call("PUT", "admin/deepseek-key", token, keyInput{" " + key + " "}, 200)
	info = f.call("GET", "admin/overview", token, nil, 200)
	ds := info["deepseek"].(map[string]any)
	if ds["model"] != "deepseek-flash" {
		t.Fatal(ds)
	}
	for _, item := range []object{saved, ds} {
		if _, leaked := item["api_key"]; item["configured"] != true || leaked || item["model"] != model || item["masked_key"] != "sk-••••••••••••••3f9a" {
			t.Fatal(item)
		}
	}
	f.call("GET", "admin/deepseek-key", "", nil, 401)
	if got := f.call("GET", "admin/deepseek-key", token, nil, 200); got["api_key"] != key {
		t.Fatal(got)
	}
	for bad, status := range map[string]float64{"unauthorized": 401, "forbidden": 403} {
		probe = f.call("POST", "admin/deepseek-test", token, keyInput{bad}, 200)
		if probe["ok"] != false || probe["status_code"] != status || probe["code"] != "INVALID_KEY" || probe["message"] != "Key 无效或已被吊销" {
			t.Fatal(probe)
		}
	}
	for _, body := range []any{nil, keyInput{" "}} {
		probe = f.call("POST", "admin/deepseek-test", token, body, 200)
		if probe["ok"] != true || probe["status_code"] != 200.0 || probe["latency_ms"].(float64) < 0 || probe["code"] != "OK" || probe["message"] != "deepseek-flash 可用" {
			t.Fatal(probe)
		}
	}
}

func TestAccountLifecycle(t *testing.T) {
	f := setup(t)
	admin := f.admin()
	for _, tc := range []struct {
		in      credentials
		message string
	}{
		{credentials{"a!", "password"}, "用户名需为 2–32 位字母、数字或 _ . -"},
		{credentials{"name", "六个字吗"}, "初始密码至少 6 位"},
		{credentials{"name", "12345"}, "初始密码至少 6 位"},
	} {
		if got := f.call("POST", "admin/users", admin, tc.in, 400); got["error"] != tc.message {
			t.Fatal(got)
		}
	}
	creds := credentials{"alice", "password"}
	created := f.call("POST", "admin/users", admin, creds, 201)
	if created["id"] != 1.0 || created["username"] != "alice" || created["translation_count"] != 0.0 || created["password_hash"] != nil {
		t.Fatal(created)
	}
	if _, err := time.Parse(time.DateOnly, created["created_at"].(string)); err != nil {
		t.Fatal(err)
	}
	u, err := f.store.UserByName(t.Context(), "alice")
	if err != nil || bcrypt.CompareHashAndPassword([]byte(u.PasswordHash), []byte(creds.Password)) != nil {
		t.Fatal("password not hashed")
	}
	if got := f.call("POST", "admin/users", admin, creds, 409); got["code"] != "USERNAME_EXISTS" || got["error"] != "用户名已存在" {
		t.Fatal(got)
	}
	f.call("POST", "auth/login", "", credentials{"alice", "wrong"}, 401)
	f.call("POST", "auth/login", "", credentials{"missing", "password"}, 401)
	login := f.call("POST", "auth/login", "", creds, 200)
	user := login["token"].(string)
	checkToken(t, user, "user", "alice", 1, 30)
	f.call("GET", "admin/overview", user, nil, 401)
	me := f.call("GET", "auth/me", user, nil, 200)
	if me["username"] != "alice" || me["id"] != 1.0 || len(me) != 2 || login["user"].(map[string]any)["id"] != 1.0 {
		t.Fatal(me, login)
	}

	if got := f.call("PUT", "admin/users/1/password", admin, object{"password": "short"}, 400); got["code"] != "NEW_PASSWORD_TOO_SHORT" || got["error"] != "新密码至少 6 位" {
		t.Fatal(got)
	}
	reset := credentials{"alice", "new-password"}
	f.call("PUT", "admin/users/9/password", admin, reset, 404)
	f.call("PUT", "admin/users/1/password", admin, reset, 200)
	f.call("POST", "auth/login", "", creds, 401)
	f.call("GET", "auth/me", user, nil, 401)
	f.call("POST", "translate", user, object{"image_base64": png}, 401)
	user = f.call("POST", "auth/login", "", reset, 200)["token"].(string)
	f.call("GET", "admin/deepseek-key", user, nil, 401)

	f.call("PUT", "admin/deepseek-key", admin, keyInput{"valid"}, 200)
	f.call("POST", "translate", user, object{"image_base64": png}, 200)
	f.call("DELETE", "admin/users/1", admin, nil, 200)
	f.call("DELETE", "admin/users/1", admin, nil, 404)
	history, err := f.store.History(t.Context(), 1, 0, 200)
	if err != nil || len(history) != 0 {
		t.Fatal("orphan translations", history)
	}
	for _, result := range []object{
		f.call("GET", "auth/me", user, nil, 401),
		f.call("POST", "translate", user, nil, 401),
		f.call("GET", "translations", user, nil, 401),
	} {
		if result["code"] != "USER_DELETED" || result["error"] != "该账号已被管理员删除" {
			t.Fatal(result)
		}
	}
	f.call("POST", "auth/login", "", reset, 401)
}

func TestHealthCORSAndSPA(t *testing.T) {
	f := setup(t)
	if got := f.call("GET", "health", "", nil, 200); got["ok"] != true || got["version"] != "0.4.0" {
		t.Fatal(got)
	}
	f.call("GET", "not-found", "", nil, 404)
	req, _ := http.NewRequest("OPTIONS", f.server.URL+"/api/translate", nil)
	resp, err := f.server.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != 204 || resp.Header.Get("Access-Control-Allow-Origin") != "*" ||
		!strings.Contains(resp.Header.Get("Access-Control-Allow-Headers"), "Authorization") ||
		!strings.Contains(resp.Header.Get("Access-Control-Allow-Methods"), "DELETE") {
		t.Fatal(resp.Header)
	}
	for _, path := range []string{"/", "/console", "/console/nested", "/index.html"} {
		res, err := f.server.Client().Get(f.server.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		body, err := io.ReadAll(res.Body)
		res.Body.Close()
		html := string(body)
		if err != nil || res.StatusCode != 200 || !strings.HasPrefix(res.Header.Get("Content-Type"), "text/html") ||
			!strings.Contains(html, "撮訳") || !strings.Contains(html, `<div id="console"></div>`) || !strings.Contains(html, "/assets/") {
			t.Fatalf("SPA %s: %s", path, body)
		}
	}
}

func TestConfiguration(t *testing.T) {
	for _, name := range []string{"MYSQL_DSN", "ADMIN_USER", "ADMIN_PASS", "JWT_SECRET", "DEEPSEEK_BASE_URL", "APP_VERSION", "PORT", "LISTEN_ADDR"} {
		t.Setenv(name, "")
	}
	if _, err := loadConfig(); err == nil {
		t.Fatal("accepted missing settings")
	}
	t.Setenv("MYSQL_DSN", "satsuyaku")
	t.Setenv("ADMIN_USER", "operator")
	t.Setenv("ADMIN_PASS", "secret")
	cfg, err := loadConfig()
	if err != nil || cfg.ListenAddr != ":8080" || cfg.Version != "0.4.0" || len(cfg.JWTSecret) != 32 || cfg.DeepSeekBaseURL != "https://api.deepseek.com" {
		t.Fatal("defaults", err)
	}
	t.Setenv("PORT", "8081")
	t.Setenv("APP_VERSION", "v1.2.3")
	t.Setenv("DEEPSEEK_BASE_URL", "http://localhost///")
	t.Setenv("JWT_SECRET", "fixed")
	cfg, err = loadConfig()
	if err != nil || cfg.ListenAddr != ":8081" || cfg.Version != "1.2.3" || string(cfg.JWTSecret) != "fixed" || cfg.DeepSeekBaseURL != "http://localhost" {
		t.Fatal("configuration overrides")
	}
	t.Setenv("LISTEN_ADDR", "localhost:9999")
	if cfg, err := loadConfig(); err != nil || cfg.ListenAddr != "localhost:9999" {
		t.Fatal("listen override")
	}
}
