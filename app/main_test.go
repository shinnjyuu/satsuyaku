package main

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo"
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
		if err != nil || cfg.Height != 1280 {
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
	d.shows("重拍", "圈出或涂抹要翻译的文字")
	d.FingerDown(ui.Point{X: 160, Y: 183})
	d.FingerMove(ui.Point{X: 230, Y: 195})
	d.FingerMove(ui.Point{X: 230, Y: 440})
	d.FingerMove(ui.Point{X: 155, Y: 430})
	d.FingerUp(ui.Point{X: 160, Y: 183})
	if len(a.lines) != 1 || len(a.lines[0].points) < 4 {
		t.Fatalf("stroke %#v", a.lines)
	}
	d.shot("frozen")
	d.tap("譯")
	d.shows("譯")
	checkTranslationUI := func() {
		t.Helper()
		for _, label := range d.Texts() {
			for _, debug := range []string{"COMPOSITE", "deepseek-flash", "/api/translate", "已上传合成图", "服务端不落盘"} {
				if strings.Contains(label, debug) {
					t.Fatalf("unexpected translation detail %q", label)
				}
			}
		}
	}
	checkTranslationUI()
	d.shot("loading")
	d.wait()
	checkTranslationUI()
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
	d.shows("圈出或涂抹要翻译的文字")
	d.tap("重拍")
	d.tap("历史")
	d.wait()
	d.shows("TODAY · 今天", record.Translated, "共 1 条")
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
	d.shows("检查更新", "退出登录")
	if d.HasText("Apache-2.0") || d.HasText("github.com/"+repo) {
		t.Fatal("unexpected settings footer", d.Texts())
	}
	d.shot("settings")
	d.tap("目标语言")
	d.typeIn("其他语言", "粤语")
	d.tap("使用")
	if saved.Lang != "粤语" {
		t.Fatal(saved)
	}
	d.tap("目标语言")
	d.shows("CUSTOM", "粤语")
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
	d.shows("圈出或涂抹要翻译的文字")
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
	a.hwZoom.Set(true)
	check(ui.Rect{W: 390, H: 844})
	a.hwZoom.Set(false)
	d.SetInsets(32, 0, 24, 0)
	check(ui.Rect{X: -195, Y: 32 - 394, W: 780, H: 1576})
	d.SetInsets(0, 0, 0, 0)
	a.zoom.Set(false)
	check(ui.Rect{W: 390, H: 844})
}

func TestCaptureFrame(t *testing.T) {
	img := image.NewGray(image.Rect(0, 0, 300, 400))
	for _, tc := range []struct {
		album, zoom bool
		applied     float64
		width       int
	}{
		{false, true, 2, 300},
		{false, true, 1.9, 300},
		{false, true, 1, 150},
		{false, false, 1, 300},
		{true, true, 0, 300},
	} {
		got := captureFrame(img, tc.album, tc.zoom, tc.applied)
		if got.Bounds().Dx() != tc.width || got.Bounds().Dy() != tc.width*4/3 {
			t.Errorf("capture %+v yielded %v", tc, got.Bounds())
		}
	}
}

func TestFocusPoint(t *testing.T) {
	for _, tc := range []struct{ box, frame ui.Rect }{
		{ui.Rect{W: 390, H: 844}, ui.Rect{Y: 162, W: 390, H: 520}},
		{ui.Rect{W: 844, H: 390}, ui.Rect{X: 162, W: 520, H: 390}},
	} {
		if r := fit3x4(tc.box); r != tc.frame {
			t.Fatal(r)
		}
		first := focusPoint(tc.box, 0, 0)
		last := focusPoint(tc.box, tc.box.W, tc.box.H)
		if first.X*tc.box.W != tc.frame.X+34 || first.Y*tc.box.H != tc.frame.Y+34 ||
			last.X*tc.box.W != tc.frame.X+tc.frame.W-34 || last.Y*tc.box.H != tc.frame.Y+tc.frame.H-34 {
			t.Fatal("focus outside inset", first, last)
		}
		if p := focusPoint(tc.box, tc.box.W/2, tc.box.H/2); p != (Point{.5, .5}) {
			t.Fatal(p)
		}
	}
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

func frozenDriver(t *testing.T) (*app, *driver) {
	a := newApp(config{})
	a.photo = sample()
	a.page.Set(frozen)
	return a, mount(t, a)
}

func TestSelectionHistory(t *testing.T) {
	a := newApp(config{})
	img := image.NewRGBA(image.Rect(0, 0, 390, 520))
	draw.Draw(img, img.Bounds(), image.NewUniform(color.Gray{200}), image.Point{}, draw.Src)
	a.photo = newPhoto(img)
	a.page.Set(frozen)
	d := mount(t, a)
	check := func(n, loops int) {
		t.Helper()
		if len(a.lines) != n || a.count.Peek() != n || len(a.contours) != loops {
			t.Fatalf("got %d lines, count %d, %d contours", len(a.lines), a.count.Peek(), len(a.contours))
		}
		if d.HasText("圈出或涂抹要翻译的文字") != (n == 0) {
			t.Fatal(d.Texts())
		}
		for _, name := range []string{"撤销", "清空", "譯"} {
			if button, ok := d.AccessByRole(ui.RoleButton, name); !ok || button.Disabled != (n == 0) {
				t.Fatalf("button %s found=%v disabled=%v, lines=%d", name, ok, button.Disabled, n)
			}
		}
	}
	check(0, 0)
	start := ui.Point{X: 100, Y: 350}
	d.FingerDown(start)
	d.FingerUp(ui.Point{X: 107, Y: 350})
	d.Touch(1, ui.TouchBegan, start)
	d.Touch(1, ui.TouchEnded, ui.Point{X: 103, Y: 354})
	check(0, 0)
	d.Drag(start, ui.Point{X: 290, Y: 350})
	check(1, 1)
	first := &a.contours[0].points[0]
	d.Pinch(ui.Point{X: 195, Y: 422}, 2)
	d.Pinch(ui.Point{X: 205, Y: 422}, 1.1)
	if &a.contours[0].points[0] != first {
		t.Fatal("rebuilt contours while zooming")
	}
	d.tap("复位")
	at := func(y int) uint8 { return color.GrayModel.Convert(d.Image().At(195, y)).(color.Gray).Y }
	wash := at(350)
	if wash >= 200 || wash < 145 {
		t.Fatalf("expected translucent wash, got %d", wash)
	}
	d.Drag(start, ui.Point{X: 290, Y: 350})
	check(2, 1)
	if got := at(350); got != wash {
		t.Fatalf("overlapping wash changed from %d to %d", wash, got)
	}
	d.Drag(ui.Point{X: 100, Y: 500}, ui.Point{X: 290, Y: 500})
	check(3, 2)
	if err := d.Click("撤销"); err != nil {
		t.Fatal(err)
	}
	check(2, 1)
	if got := at(500); got != 200 {
		t.Fatal("undo left selection", got)
	}
	if err := d.Click("清空"); err != nil {
		t.Fatal(err)
	}
	check(0, 0)
	if got := at(350); got != 200 {
		t.Fatal("clear left selection", got)
	}
}

func TestFrozenGestures(t *testing.T) {
	a, d := frozenDriver(t)
	tt := d.Tester
	d.shows("圈出或涂抹要翻译的文字")
	tt.Touch(1, ui.TouchBegan, ui.Point{X: 140, Y: 422})
	tt.Touch(1, ui.TouchMoved, ui.Point{X: 145, Y: 422})
	if len(a.lines) != 1 {
		t.Fatal("missing tentative stroke")
	}
	tt.Touch(2, ui.TouchBegan, ui.Point{X: 245, Y: 422})
	if len(a.lines) != 0 || a.count.Peek() != 0 {
		t.Fatal("lead stroke retained")
	}
	tt.Touch(1, ui.TouchMoved, ui.Point{X: 45, Y: 422})
	tt.Touch(2, ui.TouchMoved, ui.Point{X: 345, Y: 422})
	tt.Touch(1, ui.TouchMoved, ui.Point{X: 65, Y: 452})
	tt.Touch(2, ui.TouchMoved, ui.Point{X: 365, Y: 452})
	tt.Touch(1, ui.TouchEnded, ui.Point{X: 65, Y: 452})
	tt.Touch(2, ui.TouchMoved, ui.Point{X: 210, Y: 350})
	tt.Touch(2, ui.TouchEnded, ui.Point{X: 210, Y: 350})
	v := a.viewport.Peek()
	near := func(a, b float32) bool { return a-b < .001 && b-a < .001 }
	if !near(v.scale, 3) || !near(v.panX, 20) || !near(v.panY, 30) || len(a.lines) != 0 {
		t.Fatalf("view %+v ink %v", v, a.lines)
	}
	d.shows("3.0× · 复位")
	if _, ok := tt.Find("复位"); !ok {
		t.Fatal("reset missing")
	}
	tt.Touch(1, ui.TouchBegan, ui.Point{X: 215, Y: 452})
	for _, p := range []ui.Point{{X: 245, Y: 482}, {X: 215, Y: 512}, {X: 185, Y: 482}} {
		tt.Touch(1, ui.TouchMoved, p)
	}
	tt.Touch(1, ui.TouchEnded, ui.Point{X: 215, Y: 452})
	if len(a.lines) != 1 {
		t.Fatal(a.lines)
	}
	l := a.lines[0]
	if !near(l.zoom, 3) || len(l.points) != 5 || !near(l.points[0].X, .5) || !near(l.points[0].Y, .5) || !near(l.points[1].X, .5+30.0/1170) {
		t.Fatal(l)
	}
	a.page.Set(result)
	tt.Frame()
	d.tap("继续圈选")
	if a.viewport.Peek() != v || len(a.lines) != 0 {
		t.Fatal("lost viewport on continue")
	}
	d.tap("复位")
	if a.viewport.Peek() != (photoView{scale: 1}) {
		t.Fatal(a.viewport.Peek())
	}
	d.shows("圈出或涂抹要翻译的文字")
	// Travel, not displacement, decides whether to keep an intentional mark.
	p := ui.Point{X: 150, Y: 410}
	tt.Touch(1, ui.TouchBegan, p)
	tt.Touch(1, ui.TouchMoved, ui.Point{X: 164, Y: 410})
	tt.Touch(1, ui.TouchMoved, p)
	tt.Touch(2, ui.TouchBegan, ui.Point{X: 250, Y: 410})
	tt.Touch(2, ui.TouchCanceled, p)
	tt.Touch(1, ui.TouchEnded, p)
	if len(a.lines) != 1 || len(a.lines[0].points) != 3 {
		t.Fatal(a.lines)
	}
	// Raw two-finger horizontal pan at 1x limit must not ratchet zoom.
	d.tap("清空")
	tt.Touch(1, ui.TouchBegan, ui.Point{X: 100, Y: 422})
	tt.Touch(2, ui.TouchBegan, ui.Point{X: 200, Y: 422})
	tt.Touch(1, ui.TouchMoved, ui.Point{X: 120, Y: 422})
	tt.Touch(2, ui.TouchMoved, ui.Point{X: 220, Y: 422})
	tt.Touch(1, ui.TouchEnded, ui.Point{X: 120, Y: 422})
	tt.Touch(2, ui.TouchEnded, ui.Point{X: 220, Y: 422})
	if got := a.viewport.Peek(); got.scale != 1 || got.panX != 0 {
		t.Fatalf("raw 1x two-finger pan drifted zoom: %+v", got)
	}
}

func TestFrozenPointerAndPinch(t *testing.T) {
	a, d := frozenDriver(t)
	p := ui.Point{X: 195, Y: 422}
	d.FingerDown(p)
	d.FingerMove(ui.Point{X: 200, Y: 422})
	d.FingerCancel()
	d.Pinch(p, 2)
	d.Pinch(ui.Point{X: 215, Y: 422}, 1.5)
	if v := a.viewport.Peek(); v.scale != 3 || v.panX != 20 || len(a.lines) != 0 {
		t.Fatal(v, a.lines)
	}
	d.tap("复位")
	d.FingerDown(p)
	d.FingerMove(ui.Point{X: 230, Y: 422})
	d.FingerCancel()
	d.Pinch(p, 2)
	if len(a.lines) != 1 || len(a.lines[0].points) != 2 || a.lines[0].points[1].X <= .5 {
		t.Fatal("pinch changed deliberate stroke", a.lines)
	}
	// Android SurfaceWindow emits one PointerZoom per finger during ACTION_MOVE.
	// Verify two-finger horizontal pans at 1x and 5x bounds do not ratchet zoom,
	// and lifting/re-clutching fingers far away does not teleport pan.
	d.tap("复位")
	d.tap("撤销")
	d.Pinch(ui.Point{X: 150, Y: 422}, 1) // no-op ignored by engine
	d.Pinch(ui.Point{X: 160, Y: 422}, 0.8)
	d.Pinch(ui.Point{X: 170, Y: 422}, 1.25)
	if v := a.viewport.Peek(); v.scale != 1 || v.panX != 0 {
		t.Fatalf("1x split-finger pan drifted zoom: %+v", v)
	}
	d.Pinch(p, 5)
	vStart := a.viewport.Peek()
	for i := range 3 {
		x0 := p.X - float32(20*i)
		d.Pinch(ui.Point{X: x0 - 10, Y: 422}, 1.2)
		d.Pinch(ui.Point{X: x0 - 20, Y: 422}, 1.0/1.2)
	}
	v5 := a.viewport.Peek()
	if v5.scale < 4.999 || v5.panX-vStart.panX > -59.9 || v5.panX-vStart.panX < -60.1 {
		t.Fatalf("5x split-finger pan drifted: start=%+v end=%+v", vStart, v5)
	}
	// Re-clutching second finger >64 DIPs away without PointerPress re-anchors cleanly.
	d.Pinch(ui.Point{X: 320, Y: 620}, 1.01)
	if next := a.viewport.Peek(); next.panX-v5.panX > 5 || v5.panX-next.panX > 5 {
		t.Fatalf("re-clutch jumped viewport from %+v to %+v", v5, next)
	}
	// Immediate direction reversal after paired over-pinch past 5x must respond without dead zone.
	d.Pinch(p, 1.4)
	d.Pinch(p, 1.4)
	d.Pinch(p, 0.8)
	if rev := a.viewport.Peek(); rev.scale > 4.01 || rev.scale < 3.99 {
		t.Fatalf("zoom reversal lagged after over-pinch: %+v", rev)
	}
	d.tap("复位")
	d.Wheel(ui.Point{X: 150, Y: 422}, 0, -120, true, 0)
	v := a.viewport.Peek()
	if v.scale <= 1 || v.panX <= 0 {
		t.Fatal(v)
	}
	for _, button := range []int{1, 2} {
		d.PressButton(p, button, 1)
		q := ui.Point{X: 205, Y: 422}
		d.MoveTo(q)
		d.ReleaseButton(q, button)
		if next := a.viewport.Peek(); next.panX <= v.panX || len(a.lines) != 0 {
			t.Fatal(button, next, a.lines)
		}
		v = a.viewport.Peek()
	}
	d.tap("重拍")
	if a.viewport.Peek() != (photoView{scale: 1}) {
		t.Fatal(a.viewport.Peek())
	}
	// Shutter capture mounts the flash and bottom gradient overlays; verify neither blocks pinch.
	d.tap("快门")
	d.wait()
	if a.flash.IsZero() {
		t.Fatal("expected shutter flash timestamp")
	}
	d.Pinch(ui.Point{X: 195, Y: 422}, 2)
	d.Pinch(ui.Point{X: 140, Y: 680}, 1.5)
	if got := a.viewport.Peek(); got.scale != 3 {
		t.Fatalf("overlay blocked captured-photo pinch: %+v", got)
	}
}

func TestTargetLanguagePresets(t *testing.T) {
	a := newApp(config{Lang: "日本語"})
	a.page.Set(settings)
	d := mount(t, a)
	for _, first := range []string{"JA", "CUSTOM"} {
		d.tap("目标语言")
		codes := []string{"ZH", "TW", "EN", "JA", "KO", "FR", "DE", "ES", "IT", "PT", "RU", "VI", "TH", "ID"}
		d.shows("简体中文", "繁體中文", "English", "日本語", "한국어", "Français", "Deutsch", "Español", "Italiano", "Português", "Русский", "Tiếng Việt", "ไทย", "Bahasa Indonesia")
		top, ok := d.Find(first)
		if !ok || len(targetLanguagePresets) != 14 {
			t.Fatal(first, d.Texts())
		}
		previous := top.Y
		for _, code := range codes {
			if code == first {
				continue
			}
			r, ok := d.Find(code)
			if !ok || r.Y <= previous {
				t.Fatalf("expected %s after y=%v, got %+v", code, previous, r)
			}
			previous = r.Y
		}
		if r, ok := d.Find("其他语言"); !ok || r.Y+r.H > 844 || r.Y-top.Y > 330 {
			t.Fatalf("custom input %+v, first row %+v", r, top)
		}
		if first == "JA" {
			d.typeIn("其他语言", " 粤语 ")
			d.tap("使用")
			if a.cfg.Lang != "粤语" {
				t.Fatal(a.cfg.Lang)
			}
		} else {
			d.shows("粤语")
			d.tap("关闭")
		}
	}
}

func TestSwitchUILanguage(t *testing.T) {
	mygo.App.SetPath(mygo.PathUserData, t.TempDir())
	t.Cleanup(func() { mygo.App.SetPath(mygo.PathUserData, "") })
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"items":[]}`))
	}))
	defer srv.Close()
	a := newApp(config{Server: srv.URL, Token: "session", Lang: "粤语"})
	a.persist = saveConfig
	d := mount(t, a)
	d.wait()
	d.tap("设置")
	d.tap("界面语言")
	d.shows("跟随系统", "简体中文", "English", "日本語")
	d.shot("ui-languages")
	d.tap("English")
	d.shows("Settings", "Target Language", "App Language", "Sign Out", "App language · English")
	d.shot("settings-en")
	if cfg := loadConfig(); cfg.UILang != "en" || cfg.Lang != "粤语" || cfg.Token != "session" {
		t.Fatal(cfg)
	}
	d.tap("Back")
	d.tap("Shutter")
	d.wait()
	d.shows("Circle or brush text to translate", "粤语")
	d.tap("Retake")
	d.tap("History")
	d.wait()
	d.shows("No translations yet")
	d.tap("Back")
	d.tap("Settings")
	d.tap("App Language")
	d.tap("日本語")
	d.shows("設定", "翻訳先言語", "表示言語", "ログアウト", "表示言語 · 日本語")
	d.shot("settings-ja")
	d.tap("戻る")
	d.tap("シャッター")
	d.wait()
	d.shows("翻訳したい文字を囲むか塗る", "粤语")
	d.tap("撮り直す")
	d.tap("設定")
	d.tap("ログアウト")
	d.shows("接続", "ログアウトしました")
	if saved := loadConfig(); saved.Lang != "粤语" || saved.UILang != "ja" || saved.Token != "" || a.cfg.Token != "" {
		t.Fatal(saved, a.cfg)
	}
}

func TestLocaleResolution(t *testing.T) {
	for _, tc := range []struct {
		choice string
		tags   []string
		want   locale
	}{
		{"", []string{"zh-Hans-CN"}, localeZH}, {"", []string{"ja-JP"}, localeJA},
		{"", []string{"en-US"}, localeEN}, {"", []string{"fr-FR"}, localeEN},
		{"", []string{"fr-FR", "JA-jp", "en"}, localeJA}, {"ja", []string{"zh"}, localeJA},
		{"en", []string{"ja"}, localeEN}, {"zh", []string{"en"}, localeZH},
	} {
		if got := resolveLocale(tc.choice, tc.tags); got != tc.want {
			t.Errorf("%+v got %s", tc, got)
		}
	}
	for tag, want := range map[string]string{"JA-jp": "日本語", "en-US": "English", "zh-Hans-CN": "简体中文", "": "简体中文"} {
		t.Setenv("SATSUYAKU_LOCALE", tag)
		a := newApp(config{UILang: "unknown"})
		if a.cfg.Lang != want || a.cfg.UILang != "" {
			t.Fatal(tag, a.cfg)
		}
		a.cancel()
	}
}

func TestLocalizedErrors(t *testing.T) {
	for _, tc := range []struct{ code, en, ja string }{
		{"NO_TEXT", "No text detected in the selection", "選択範囲に文字が見つかりませんでした"},
		{"USER_DELETED", "This account was deleted by an administrator", "このアカウントは管理者に削除されました"},
		{"INVALID_CREDENTIALS", "Incorrect username or password", "ユーザー名またはパスワードが違います"},
	} {
		original := &apiError{Code: tc.code, Message: "自定义错误", Detail: "自定义详情"}
		for loc, want := range map[locale]string{localeEN: tc.en, localeJA: tc.ja, localeZH: "自定义错误"} {
			if got := localizeErrorText(original, loc); got != want {
				t.Error(tc.code, loc, got)
			}
			if tc.code == "NO_TEXT" {
				a := newApp(config{UILang: string(loc)})
				a.page.Set(result)
				a.photo = sample()
				a.problem = original
				d := mount(t, a)
				d.shows(want, localizeAPIError(original, loc).Detail)
			}
		}
		if original.Detail != "自定义详情" || original.Message != "自定义错误" {
			t.Fatal("modified API response")
		}
	}
}

func TestLocalDiagnostics(t *testing.T) {
	for _, err := range []error{errServerURL, errMissingToken, errPhotoSize, errPhotoDimensions, errInvalidDimensions,
		errAPKSize, errUpdateHTTPS, errUpdateRedirects, errReleaseVersion, errMissingAPK, errMissingChecksum, errIncompatibleAPK, errIncompleteAPK, errAPKChecksum,
		&mygo.NativeError{Code: "Denied", Message: "未授予安装未知应用权限"}} {
		zh, en, ja := localizeErrorText(err, localeZH), localizeErrorText(err, localeEN), localizeErrorText(err, localeJA)
		if zh != err.Error() || zh == en || zh == ja || en == ja || en == "" || ja == "" {
			t.Error(zh, en, ja)
		}
	}
}

func TestLocalizedLoginAndRevocation(t *testing.T) {
	for _, tc := range []struct{ lang, username, password, connect, invalid, deleted string }{
		{"en", "Username", "Password", "Connect", "Incorrect username or password", "This account was deleted by an administrator"},
		{"ja", "ユーザー名", "パスワード", "接続", "ユーザー名またはパスワードが違います", "このアカウントは管理者に削除されました"},
	} {
		t.Run(tc.lang, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(http.StatusUnauthorized)
				if r.URL.Path == "/api/auth/me" {
					w.Write([]byte(`{"code":"USER_DELETED","error":"该账号已被管理员删除"}`))
				} else {
					w.Write([]byte(`{"code":"INVALID_CREDENTIALS","error":"用户名或密码错误"}`))
				}
			}))
			defer srv.Close()
			a := newApp(config{Server: srv.URL, Token: "old", UILang: tc.lang})
			d := mount(t, a)
			d.wait()
			d.shows(tc.deleted)
			// In Japanese the visible heading and field share the same name.
			for _, field := range []struct{ label, value string }{{tc.username, "mai"}, {tc.password, "wrong"}} {
				input, ok := d.AccessByRole(ui.RoleTextField, field.label)
				if !ok || input.Offscreen {
					t.Fatalf("missing input %q", field.label)
				}
				r := input.Bounds
				d.ClickAt(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2})
				d.Type(field.value)
				d.Frame()
			}
			d.tap(tc.connect)
			d.wait()
			d.shows(tc.invalid)
		})
	}
}

func TestFollowSystem(t *testing.T) {
	t.Setenv("SATSUYAKU_LOCALE", "en-US")
	a := newApp(config{UILang: "ja"})
	a.page.Set(settings)
	d := mount(t, a)
	d.tap("表示言語")
	d.tap("システム")
	d.shows("Settings", "System  ›", "日本語  ›")
	a.sysLocale.Set(localeZH)
	d.Frame()
	d.shows("设置", "跟随系统  ›", "日本語  ›")
	if a.cfg.UILang != "" || a.cfg.Lang != "日本語" {
		t.Fatal(a.cfg)
	}
}
