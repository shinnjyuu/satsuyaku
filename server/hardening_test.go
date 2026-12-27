package main

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestDeploymentConfig(t *testing.T) {
	t.Setenv("MYSQL_DSN", "test")
	t.Setenv("ADMIN_USER", "operator")
	t.Setenv("ADMIN_PASS", "example-test")
	t.Setenv("JWT_SECRET", "")
	t.Setenv("DEEPSEEK_BASE_URL", "http://127.0.0.1:8081/v1")
	if _, err := loadConfig(); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"ADMIN_PASS", "JWT_SECRET"} {
		t.Run(name, func(t *testing.T) {
			for _, value := range []string{"change-me", "change-me-random-secret"} {
				t.Setenv(name, value)
				if _, err := loadConfig(); err == nil {
					t.Fatal(name, value)
				}
			}
		})
	}
	for _, url := range []string{"http://localhost.example.com", "https://", "http://localhost@remote.test", "ftp://localhost"} {
		t.Setenv("DEEPSEEK_BASE_URL", url)
		if _, err := loadConfig(); err == nil {
			t.Error(url)
		}
	}
}

func TestEmbeddedConsole(t *testing.T) {
	h := newHandler(Config{}, NewInMemoryStore())
	get := func(path string, status int) *httptest.ResponseRecorder {
		t.Helper()
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		if w.Code != status || w.Header().Get("X-Content-Type-Options") != "nosniff" {
			t.Fatal(path, w.Code, w.Header())
		}
		return w
	}
	for _, path := range []string{"/missing.svg", "/assets/missing", "/assets/missing.js", "/missing.woff2", "/missing.map"} {
		get(path, 404)
	}
	for _, name := range []string{"index.html", "favicon.svg", "favicon.ico", "logo-mark.svg", "apple-touch-icon.png", "icon-192.png", "icon-512.png"} {
		data, err := web.ReadFile("webdist/" + name)
		if err != nil {
			t.Fatalf("build web before server tests: %v", err)
		}
		w := get("/"+name, 200)
		if len(data) == 0 || !bytes.Equal(data, w.Body.Bytes()) || w.Header().Get("Cache-Control") != "no-cache" {
			t.Fatal(name, w.Header())
		}
	}
	assets, err := web.ReadDir("webdist/assets")
	if err != nil || len(assets) == 0 {
		t.Fatal(err)
	}
	for _, file := range assets {
		if get("/assets/"+file.Name(), 200).Header().Get("Cache-Control") != "public, max-age=31536000, immutable" {
			t.Fatal(file)
		}
	}
}

func TestLoginThrottle(t *testing.T) {
	f := setup(t)
	for range loginFailureLimit {
		f.call("POST", "admin/login", "", credentials{"admin", "wrong"}, 401)
	}
	f.call("POST", "admin/login", "", credentials{"operator", "test-password"}, 429)
	f.call("POST", "auth/login", "", credentials{"missing", "password"}, 429)
}

func TestUploadLimitAndRevocation(t *testing.T) {
	f := setup(t)
	token := f.create(f.admin(), "alice")
	if err := f.store.SetAPIKey(t.Context(), "valid"); err != nil {
		t.Fatal(err)
	}
	f.cfg.TranslationSlots = 1
	handler := newHandler(f.cfg, f.store)
	request := func(body io.Reader) *httptest.ResponseRecorder {
		r := httptest.NewRequest("POST", "/api/translate", body)
		r.Header.Set("Authorization", "Bearer "+token)
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		return w
	}
	reader, writer := io.Pipe()
	defer writer.Close()
	defer reader.Close()
	done := make(chan *httptest.ResponseRecorder, 1)
	go func() { defer reader.Close(); done <- request(reader) }()
	// First read proves the first handler passed authentication and holds the slot.
	if _, err := io.WriteString(writer, `{"image_base64":"`); err != nil {
		t.Fatal(err)
	}
	body := strings.NewReader("unread")
	if w := request(body); w.Code != 429 || !strings.Contains(w.Body.String(), "翻译请求过于频繁，请稍后重试") || body.Len() != 6 {
		t.Fatal(w.Code, w.Body)
	}
	if err := f.store.ResetPassword(t.Context(), 1, "replaced"); err != nil {
		t.Fatal(err)
	}
	if _, err := io.WriteString(writer, png+`"}`); err != nil {
		t.Fatal(err)
	}
	writer.Close()
	if w := <-done; w.Code != 401 {
		t.Fatal(w.Code, w.Body)
	}
}

func TestProbeValidation(t *testing.T) {
	f := setup(t)
	token := f.admin()
	for _, tc := range []struct {
		body, code string
	}{
		{"<html>", "BAD_FORMAT"}, {`{}`, "BAD_FORMAT"}, {`{"id":"ok"}`, "OK"}, {`{"choices":[]}`, "OK"},
		{`{"id":"ok"}` + strings.Repeat(" ", 2<<20), "UPSTREAM_ERROR"},
	} {
		mock := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, tc.body) }))
		f.cfg.DeepSeekBaseURL = mock.URL
		f.server = httptest.NewServer(newHandler(f.cfg, f.store))
		got := f.call("POST", "admin/deepseek-test", token, keyInput{"test"}, 200)
		f.server.Close()
		mock.Close()
		valid := tc.code == "OK"
		if got["code"] != tc.code || got["ok"] != valid || !valid && got["status_code"] != 502.0 {
			t.Error(got)
		}
	}
}

func TestSelectionValidation(t *testing.T) {
	for _, value := range []string{"", "  ", "DATA:image/jpeg;base64,fake", strings.Repeat("a", 32001)} {
		for _, pair := range []selection{{Source: value, Translated: "ok"}, {Source: "ok", Translated: value}} {
			content, _ := json.Marshal(pair)
			body, _ := json.Marshal(object{"choices": []object{{"message": object{"content": string(content)}}}})
			if _, ok := parseSelection(body); ok {
				t.Error("accepted invalid field")
			}
		}
	}
}

func TestHistoryCap(t *testing.T) {
	f := setup(t)
	user := f.create(f.admin(), "reader")
	for range 201 {
		if _, err := f.store.SaveTranslation(t.Context(), 1, Translation{}); err != nil {
			t.Fatal(err)
		}
	}
	page := f.call("GET", "translations?limit=201", user, nil, 200)["items"].([]any)
	if len(page) != 200 || page[199].(map[string]any)["id"] != 2.0 {
		t.Fatal("expected 200 newest records")
	}
}
