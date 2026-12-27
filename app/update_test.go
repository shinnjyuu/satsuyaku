package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/shinnjyuu/satsuyaku/app/internal/apkinstaller"
)

func TestVersions(t *testing.T) {
	for _, c := range []struct {
		tag, current string
		want         bool
	}{
		{"v0.10.2", "0.9.9", true}, {"1.2.3", "v1.2.3", false}, {"v2.0.0-rc.1", "2.0.0", false},
		{"v2.0.0-rc.10", "v2.0.0-rc.2", true}, {"v1.2.3+build", "1.2.3", false},
		{"garbage", "1.0.0", false}, {"v0.1.0", "0.1.1", false},
	} {
		if newer(c.tag, c.current) != c.want {
			t.Errorf("newer(%q,%q)", c.tag, c.current)
		}
	}
}

func TestReleaseAndDownload(t *testing.T) {
	data := bytes.Repeat([]byte("testAPK"), 100000)
	const name = "satsuyaku-v0.2.0-android-arm64.apk"
	sum := fmt.Sprintf("%x", sha256.Sum256(data))
	mux := http.NewServeMux()
	srv := httptest.NewServer(mux)
	defer srv.Close()
	u := updater{srv.URL, srv.Client()}
	mux.HandleFunc("GET /releases/latest", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "" {
			t.Error("sent an instance credential to GitHub")
		}
		fmt.Fprintf(w, `{"tag_name":"v0.2.0","body":"## Changes\r\n- First\n* Second","published_at":"2026-12-20T02:00:00Z","assets":[
 {"name":"other-arm64.apk","browser_download_url":"wrong"},
 {"name":"satsuyaku-universal.apk","browser_download_url":"wrong"},
 {"name":"satsuyaku-x86_64.apk","browser_download_url":"wrong"},
 {"name":%q,"browser_download_url":%q,"size":%d},
 {"name":"SHA256SUMS","browser_download_url":%q}]}`, name, srv.URL+"/app", len(data), srv.URL+"/sums")
	})
	mux.HandleFunc("GET /app", func(w http.ResponseWriter, r *http.Request) {
		for chunk := range slices.Chunk(data, 32000) {
			w.Write(chunk)
			w.(http.Flusher).Flush()
		}
	})
	mux.HandleFunc("GET /sums", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, "%s  other.apk\r\n%s *%s\r\n", strings.Repeat("0", 64), strings.ToUpper(sum), name)
	})
	mux.HandleFunc("GET /bad", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, "%s  %s", strings.Repeat("f", 64), name)
	})
	r, err := u.latest(t.Context(), "0.1.0")
	if err != nil || r == nil || r.apk.Name != name || r.Published.Day() != 20 || !slices.Equal(r.notes(), []string{"First", "Second"}) {
		t.Fatal(r, err)
	}
	dir := t.TempDir()
	dest := filepath.Join(dir, "satsuyaku-update.apk")
	var progress []int64
	err = u.download(t.Context(), r, dest, func(n, total int64) {
		if total != int64(len(data)) || n > total {
			t.Error(n, total)
		}
		progress = append(progress, n)
	})
	if err != nil || len(progress) < 2 || !slices.IsSorted(progress) || progress[len(progress)-1] != int64(len(data)) {
		t.Fatal(err, progress)
	}
	got, err := os.ReadFile(dest)
	if err != nil || !bytes.Equal(got, data) {
		t.Fatal("wrong payload", err)
	}
	r.sums.URL = srv.URL + "/bad"
	if err = u.download(t.Context(), r, dest, func(int64, int64) {}); err == nil || !strings.Contains(err.Error(), "SHA-256") {
		t.Fatal("accepted mismatch", err)
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 1 {
		t.Error("temporary files left", entries)
	}
	if _, err := checksum([]byte(sum+"  other.apk"), name); err == nil {
		t.Error("accepted wrong filename")
	}
	if latest, err := u.latest(t.Context(), "0.2.0"); err != nil || latest != nil {
		t.Fatal(latest, err)
	}
}

func TestCheckUpdate(t *testing.T) {
	for _, code := range []int{404, 200} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/api/auth/me" {
				w.Write([]byte(`{"username":"mai"}`))
				return
			}
			if code == 404 {
				http.NotFound(w, r)
				return
			}
			json.NewEncoder(w).Encode(release{Tag: "v2.0.0", Published: time.Date(2026, 12, 20, 0, 0, 0, 0, time.UTC), Body: "- 修复", Assets: []asset{{Name: "satsuyaku-universal.apk", URL: "https://example.com/a"}, {Name: "satsuyaku-armeabi-v7a.apk", URL: "https://example.com/b"}}})
		}))
		a := newApp(config{Server: srv.URL, Token: "token"})
		a.updates = updater{srv.URL, srv.Client()}
		d := mount(t, a)
		d.wait()
		d.tap("设置")
		d.tap("检查更新")
		d.wait()
		if code == 404 {
			d.shows("已是最新", "当前已是最新版本")
		} else {
			d.shows("下载并安装", "v2.0.0", "—  修复")
			if a.update.Peek().release.apk.Name != "satsuyaku-universal.apk" {
				t.Fatal("no fallback")
			}
			d.shot("update")
		}
		srv.Close()
	}
}

func TestAPKFiltering(t *testing.T) {
	for name, want := range map[string]int{
		"satsuyaku-x86_64.apk": 0, "satsuyaku-armeabi-v7a.apk": 0, "satsuyaku.apk": 0,
		"satsuyaku-v1.0.0-android-arm64.apk": 2, "satsuyaku-arm64-v8a.apk": 2,
		"satsuyaku-universal.apk": 1, "another-arm64.apk": 0, "satsuyaku-arm64.apk.zip": 0,
		"othersatsuyaku-arm64.apk": 0, "satsuyaku-notarm64.apk": 0,
	} {
		if got := apkPriority(name); got != want {
			t.Error(name, got)
		}
	}
}

func TestUpdateTransportAndSize(t *testing.T) {
	mux := http.NewServeMux()
	srv := httptest.NewServer(mux)
	defer srv.Close()
	u := updater{srv.URL, srv.Client()}
	mux.HandleFunc("/redirect", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "http://insecure.invalid/app.apk", 302)
	})
	mux.HandleFunc("/large", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", fmt.Sprint(maxAPKBytes+1))
		w.WriteHeader(200)
	})
	for _, address := range []string{"http://remote.invalid/app.apk", srv.URL + "/redirect"} {
		if _, err := u.get(t.Context(), address); err == nil || !strings.Contains(err.Error(), "HTTPS") {
			t.Error(address, err)
		}
	}
	if _, err := githubUpdater().get(t.Context(), srv.URL); err == nil {
		t.Error("production accepted HTTP")
	}
	dir := t.TempDir()
	for _, size := range []int64{0, maxAPKBytes + 1} {
		r := release{apk: asset{Name: "satsuyaku-arm64.apk", URL: srv.URL + "/large", Size: size}}
		if err := u.download(t.Context(), &r, filepath.Join(dir, "update.apk"), func(int64, int64) {}); !errors.Is(err, errAPKSize) {
			t.Error(err)
		}
	}
	if files, err := os.ReadDir(dir); err != nil || len(files) != 0 {
		t.Fatal(files, err)
	}
}

func TestUpdateCleanupAndCancellation(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"old.apk", "stale.part", "keep.txt"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("old"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	cleanUpdates(dir)
	if files, err := os.ReadDir(dir); err != nil || len(files) != 1 || files[0].Name() != "keep.txt" {
		t.Fatal(files, err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := apkinstaller.Install(ctx, "unused"); !errors.Is(err, context.Canceled) {
		t.Error(err)
	}
}
