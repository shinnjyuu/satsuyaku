package main

import (
	"bytes"
	"encoding/json"
	"image/jpeg"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

type driver struct {
	*ui.Tester
	t    *testing.T
	jobs chan func()
}

func mount(t *testing.T, a *app) *driver {
	t.Helper()
	d := &driver{t: t, jobs: make(chan func(), 8)}
	a.launch = func(f func()) { d.jobs <- f }
	d.Tester = ui.NewTester(a.view, 390, 844)
	t.Cleanup(d.Close)
	return d
}

func (d *driver) wait() {
	d.t.Helper()
	select {
	case f := <-d.jobs:
		done := make(chan struct{})
		go func() { defer close(done); f() }()
		<-done
	default:
		d.t.Fatal("no queued job", d.Texts())
	}
	d.Frame()
	d.Advance(time.Second)
}

func (d *driver) tap(label string) {
	d.t.Helper()
	if err := d.Click(label); err != nil {
		r, _ := d.Find(label)
		d.t.Fatalf("%s %v %v: %v", label, r, d.Texts(), err)
	}
	d.Advance(500 * time.Millisecond)
}

func (d *driver) typeIn(field, value string) {
	d.t.Helper()
	if err := d.Focus(field); err != nil {
		d.t.Fatal(err)
	}
	d.Type(value)
	d.Frame()
}

func (d *driver) shows(want ...string) {
	d.t.Helper()
	for _, v := range want {
		if !d.HasText(v) {
			d.t.Fatalf("missing %q in %q", v, d.Texts())
		}
	}
}

func (d *driver) shot(name string) {
	if dir := os.Getenv("SATSUYAKU_SCREENSHOTS"); dir != "" {
		f, err := os.Create(filepath.Join(dir, name+".png"))
		if err != nil {
			d.t.Fatal(err)
		}
		defer f.Close()
		if err = png.Encode(f, d.Image()); err != nil {
			d.t.Fatal(err)
		}
	}
}

func TestClientFlow(t *testing.T) {
	record := translation{ID: 7, Source: "出汁巻き玉子", Translated: "高汤玉子烧", Target: "简体中文", Elapsed: 920}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/auth/login", func(w http.ResponseWriter, r *http.Request) {
		var credentials map[string]string
		if json.NewDecoder(r.Body).Decode(&credentials) != nil || credentials["username"] != "mai" || credentials["password"] != "secret" || r.Header.Get("Authorization") != "" {
			t.Error("bad login")
		}
		w.Write([]byte(`{"token":"session","user":{"id":5,"username":"mai"}}`))
	})
	mux.HandleFunc("POST /api/translate", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			JPEG []byte `json:"image_base64"`
			Lang string `json:"target_lang"`
		}
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil || in.Lang != "简体中文" {
			t.Error("bad translation request", err)
		}
		cfg, err := jpeg.DecodeConfig(bytes.NewReader(in.JPEG))
		if err != nil || cfg.Height != 1600 {
			t.Errorf("JPEG %+v %v", cfg, err)
		}
		json.NewEncoder(w).Encode(record)
	})
	mux.HandleFunc("GET /api/translations", func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(map[string]any{"items": []translation{record}})
	})
	mux.HandleFunc("DELETE /api/translations/7", func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(`{"ok":true}`)) })
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/auth/login" && r.Header.Get("Authorization") != "Bearer session" {
			t.Error("missing token", r.URL)
		}
		mux.ServeHTTP(w, r)
	}))
	defer server.Close()
	a := newApp(config{Server: server.URL + "///"})
	var saved config
	a.persist = func(c config) error { saved = c; return nil }
	d := mount(t, a)
	record.Created = d.Now().UnixMilli()
	d.shows("撮", "訳", "连接", "SERVER")
	d.shot("login")
	d.tap("连接")
	d.shows("请填写用户名和密码")
	d.typeIn("用户名", "mai")
	d.typeIn("密码", "secret")
	d.tap("连接")
	d.wait()
	if saved.Token != "session" || saved.Server != server.URL || a.page.Peek() != live {
		t.Fatal("login", saved, d.Texts())
	}
	d.shot("live")
	d.tap("变焦")
	d.shows("2×")
	d.tap("变焦")
	d.tap("快门")
	d.wait()
	d.shows("重拍", "用手指圈出要翻译的文字")
	d.FingerDown(ui.Point{X: 160, Y: 183})
	d.FingerMove(ui.Point{X: 230, Y: 195})
	d.FingerMove(ui.Point{X: 230, Y: 440})
	d.FingerMove(ui.Point{X: 155, Y: 430})
	d.FingerUp(ui.Point{X: 160, Y: 183})
	if len(a.lines) != 1 || len(a.lines[0]) < 4 {
		t.Fatalf("stroke %#v", a.lines)
	}
	d.shot("frozen")
	d.tap("譯")
	d.shows("COMPOSITE …")
	d.shot("loading")
	d.wait()
	d.shot("result")
	d.shows(record.Translated, record.Source, "0.9 s", "继续圈选", "拍下一张")
	d.tap("复制")
	d.shows("译文已复制")
	d.tap("切换预览")
	if d.HasText("拍下一张") {
		t.Fatal("peek")
	}
	d.tap("切换预览")
	d.tap("继续圈选")
	d.Drag(ui.Point{X: 82, Y: 220}, ui.Point{X: 246, Y: 400})
	if len(a.lines) != 1 {
		t.Fatal("mouse drag", a.lines)
	}
	d.tap("撤销")
	d.shows("用手指圈出要翻译的文字")
	d.tap("重拍")
	d.tap("历史")
	d.wait()
	d.shows("TODAY · 今天", record.Translated, "1 条 · 仅保存文本，不存图片")
	d.tap(record.Translated)
	d.tap("删除")
	d.shows("确认删除")
	d.shot("history")
	d.Advance(2600 * time.Millisecond)
	d.shows("删除")
	d.tap("删除")
	d.tap("确认删除")
	d.wait()
	d.shows("还没有翻译记录", "已删除 1 条记录")
	d.tap("返回")
	d.tap("目标语言")
	d.shot("languages")
	d.tap("English")
	if saved.Lang != "English" {
		t.Fatal(saved)
	}
	d.tap("设置")
	d.shows("Apache-2.0 · 服务端不保存任何图片")
	d.shot("settings")
	d.tap("目标语言")
	d.typeIn("其他语言", "Français")
	d.tap("使用")
	if saved.Lang != "Français" {
		t.Fatal(saved)
	}
	d.tap("目标语言")
	d.shows("CUSTOM", "Français")
	d.tap("关闭")
	d.tap("退出登录")
	d.shows("已退出登录", "连接")
	if saved.Token != "" || saved.User != "mai" {
		t.Fatal(saved)
	}
}

func TestFastBoot(t *testing.T) {
	for _, tc := range []struct{ code, notice string }{{"USER_DELETED", "该账号已被管理员删除"}, {"", "登录已过期，请重新连接"}} {
		s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method != "GET" || r.URL.Path != "/api/auth/me" || r.Header.Get("Authorization") != "Bearer saved" {
				t.Error(r.URL)
			}
			w.WriteHeader(401)
			json.NewEncoder(w).Encode(map[string]string{"code": tc.code})
		}))
		a := newApp(config{Server: s.URL, Token: "saved"})
		d := mount(t, a)
		d.shows("快门")
		d.wait()
		d.shows("连接", tc.notice)
		if a.cfg.Token != "" {
			t.Error("token retained")
		}
		s.Close()
	}
}

func TestRecoveryAndRevocation(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/auth/me", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"id":1,"username":"mai"}`))
	})
	responses := make(chan int, 2)
	responses <- 422
	responses <- 401
	mux.HandleFunc("POST /api/translate", func(w http.ResponseWriter, r *http.Request) {
		switch <-responses {
		case 422:
			w.WriteHeader(422)
			w.Write([]byte(`{"error":"圈内没有识别到文字","detail":"请重新圈选"}`))
		case 401:
			w.WriteHeader(401)
			w.Write([]byte(`{"code":"USER_DELETED"}`))
		}
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()
	a := newApp(config{Server: srv.URL, Token: "token"})
	d := mount(t, a)
	d.wait()
	d.SetInsets(32, 0, 24, 0)
	d.tap("变焦")
	d.tap("快门")
	d.wait()
	if a.photo.img.Bounds().Dx() != sample().img.Bounds().Dx()/2 {
		t.Fatal("missing 2x crop")
	}
	orig := a.photo
	d.FingerDown(ui.Point{X: 100, Y: 200})
	d.FingerCancel()
	if len(a.lines) != 0 {
		t.Fatal("canceled contact left ink")
	}
	mark := func() { d.Drag(ui.Point{X: 90, Y: 330}, ui.Point{X: 220, Y: 385}) }
	mark()
	mark()
	d.tap("清空")
	d.shows("用手指圈出要翻译的文字")
	mark()
	d.tap("譯")
	d.wait()
	d.shows("圈内没有识别到文字", "请重新圈选", "重新圈选")
	d.shot("error")
	d.tap("重新圈选")
	if orig != a.photo || len(a.lines) > 0 {
		t.Fatal("retry did not preserve a clean photo")
	}
	mark()
	d.tap("譯")
	d.wait()
	d.shows("该账号已被管理员删除", "连接")
	if a.cfg.Token != "" || a.photo != nil {
		t.Fatal("session data retained")
	}
}

func TestServerURLAndDayLabels(t *testing.T) {
	for _, v := range []string{"", "example.com", "https://", "ftp://wrong", "https://secret@host"} {
		if _, err := serverURL(v); err == nil {
			t.Error("invalid", v)
		}
	}
	if v, err := serverURL("  https://example.com/test/// "); v != "https://example.com/test" || err != nil {
		t.Error(v, err)
	}
	zone := time.FixedZone("HKT", 8*3600)
	now := time.Date(2026, 1, 1, 0, 1, 0, 0, zone)
	for i, want := range []string{"TODAY · 今天", "YESTERDAY · 昨天", "12/30"} {
		if got := dayLabel(now.AddDate(0, 0, -i).UTC(), now); got != want {
			t.Error(i, got, want)
		}
	}
}

func TestCameraSurfaceGeometry(t *testing.T) {
	a := newApp(config{})
	defer a.cancel()
	view := &ui.TestWebView{}
	d := ui.NewTester(func() { ui.Box().Style(fill).Children(func() { a.cameraSurface(view) }) }, 390, 844)
	defer d.Close()
	check := func(want ui.Rect) {
		t.Helper()
		d.Frame()
		if r, ok := d.Find("相机预览"); !ok || r != want {
			t.Fatalf("got %+v, want %+v", r, want)
		}
	}
	check(ui.Rect{W: 390, H: 844})
	a.zoom.Set(true)
	check(ui.Rect{X: -195, Y: -422, W: 780, H: 1688})
	d.SetInsets(32, 0, 24, 0)
	check(ui.Rect{X: -195, Y: 32 - 394, W: 780, H: 1576})
	d.SetInsets(0, 0, 0, 0)
	a.zoom.Set(false)
	check(ui.Rect{W: 390, H: 844})
}

func TestCameraUnavailable(t *testing.T) {
	a := newApp(config{})
	defer a.cancel()
	retried := false
	d := ui.NewTester(func() { a.c = ui.Current(); a.cameraUnavailable(func() { retried = true }) }, 390, 844)
	defer d.Close()
	if !d.HasText("无法访问相机，请检查相机权限或从相册选图") {
		t.Fatal(d.Texts())
	}
	if _, ok := d.Find("相册"); !ok {
		t.Error("album unavailable")
	}
	if _, ok := d.Find("快门"); ok {
		t.Error("shutter active without camera")
	}
	if err := d.Click("重试"); err != nil || !retried {
		t.Fatal(err)
	}
}
