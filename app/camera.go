package main

import (
	"context"
	"errors"
	"fmt"
	"image"
	"math"
	"slices"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/camera"
	"github.com/egoist/mygo/plugins/imagepicker"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (a *app) resetPhoto() {
	a.photo = nil
	a.lines = nil
	a.count.Set(0)
	a.answer = translation{}
	a.problem = nil
	a.upload = composite{}
	a.flash = time.Time{}
}

func (a *app) retake() { a.resetPhoto(); a.page.Set(live) }

func (a *app) capture(cam *camera.Camera, album bool) {
	if a.busy.Peek() {
		return
	}
	a.busy.Set(true)
	zoom, win := a.zoom.Peek(), a.win
	a.work(func(ctx context.Context, _ api, post postFunc) {
		var img image.Image
		var err error
		switch {
		case album:
			var paths []string
			if mobileOS {
				paths, err = imagepicker.Pick(ctx, imagepicker.Options{Kind: imagepicker.Images, Limit: 1})
			} else {
				paths, err = mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: win, Title: "选择图片", Filters: []mygo.FileFilter{{Name: "图片", Extensions: []string{"jpg", "jpeg", "png", "webp"}}}})
			}
			if err == nil && len(paths) > 0 {
				img, err = readPhoto(paths[0], mobileOS)
			}
		case cam != nil:
			var path string
			path, err = cam.TakePhoto(ctx)
			if err == nil {
				img, err = readPhoto(path, true)
			}
		case !mobileOS:
			img = sample().img
		}
		var captured *photo
		if err == nil && img != nil {
			if !album && zoom {
				img = centerCrop(img)
			}
			captured = newPhoto(img)
		}
		post(func() {
			a.busy.Set(false)
			if err != nil {
				a.notify("读取照片失败 · " + err.Error())
				return
			}
			if captured == nil {
				return
			}
			a.photo = captured
			if !album {
				a.flash = a.c.Now()
			}
			a.page.Set(frozen)
		})
	})
}

func (a *app) cameraView(mode screen) {
	ui.Box().Key("v-cam").Style(fill, s.Background(black), s.Overflow(s.Clip)).Children(func() {
		if mode == live {
			attempt := ui.NewSignal(0)
			ui.DynamicOn(attempt.Get, func(n int) { a.preview(func() { attempt.Set(n + 1) }) })
			return
		}
		canvas := a.annotated(mode == frozen)
		switch mode {
		case frozen:
			ui.Shortcut(0, ui.KeyEscape, a.retake)
			a.topBar(false)
			a.bottomBar(false, nil, func() { a.translate(canvas) })
			ui.Show(func() bool { return a.count.Get() == 0 }, func() {
				ui.Row().Style(s.Position(s.Absolute), s.Top(func() float32 { return max(72, 118-a.c.SafeArea().Get().Top) }), s.Left(0), s.Right(0), center).Children(func() {
					ui.Row().Style(glass, center, s.Height(32), s.Padding(0, 14), s.Gap(8)).Children(func() {
						ui.Box().Style(s.Width(6), s.Height(6), s.Background(white), s.Radius(3))
						text("用手指圈出要翻译的文字", 12.5, white)
					})
				})
			})
			if !a.flash.IsZero() {
				start := a.flash
				ui.Box().Style(cover).Draw(func(p *ui.Painter, r ui.Rect) {
					f := float32(p.Now().Sub(start).Seconds() / .26)
					if f < 1 {
						p.Fill(r, s.RGBA(0, 0, 0, 1-f), 0)
						p.RepaintNext()
					}
				})
			}
		case loading:
			a.scanning()
		case result:
			a.sheet()
		}
	})
}

// Center a non-shrinking native surface so the clip shows its middle half
// at 2×, including when the viewport changes size or safe area.
func (a *app) cameraSurface(view ui.NativeWebView) {
	size, safe := ui.Current().Size(), ui.Current().SafeArea()
	ui.Box().Style(cover, s.Overflow(s.Clip)).Children(func() {
		ui.WebView(view).Label("相机预览").Style(s.Position(s.Absolute), s.Dynamic(func() s.Attr {
			if !a.zoom.Get() {
				return s.Of(fill, s.Left(0), s.Top(0))
			}
			window, in := size.Get(), safe.Get()
			w, h := window.Width-in.Left-in.Right, window.Height-in.Top-in.Bottom
			return s.Of(s.Width(s.Percent(200)), s.Height(s.Percent(200)), s.Left(-w/2), s.Top(-h/2))
		}))
	})
}

func (a *app) cameraUnavailable(retry func()) {
	ui.Column().Style(cover, center, s.Background(ink), s.Padding(24), s.Gap(18)).Children(func() {
		text("无法访问相机，请检查相机权限或从相册选图", 14, white).Style(s.Width(s.Fill), s.TextAlign(s.Center))
		pill("b-retry", "重试", 44, white, ink, retry).Disabled(a.busy)
	})
	a.topBar(true)
	ui.Row().Style(s.Position(s.Absolute), s.Bottom(46), s.Left(30)).Children(func() {
		iconButton("b-album", "相册", "album", 46, func() { a.capture(nil, true) }).Disabled(a.busy).Style(s.Radius(14))
	})
}

func (a *app) preview(retry func()) {
	var cam *camera.Camera
	if mobileOS {
		var err error
		if a.win != nil {
			cam, err = camera.New(a.win, camera.Options{})
		}
		if err != nil || cam == nil {
			a.cameraUnavailable(retry)
			return
		}
		ui.OnCleanup(cam.Destroy)
		a.cameraSurface(cam)
	} else {
		img := sample()
		preview := ui.Box().Style(cover).Draw(func(p *ui.Painter, r ui.Rect) {
			if a.zoom.Peek() {
				r = ui.Rect{X: r.X - r.W/2, Y: r.Y - r.H/2, W: 2 * r.W, H: 2 * r.H}
			}
			p.Image(img.bitmap, r, ui.Contain)
		})
		ui.Effect(func() { a.zoom.Get(); preview.Repaint() })
	}
	focus := Point{.5, .46}
	hud := ui.Box().Key("af").Style(cover)
	hud.OnPointer(func(e ui.PointerEvent) {
		if e.Kind == ui.PointerPress {
			r := hud.Bounds()
			focus = Point{e.X / r.W, e.Y / r.H}
			hud.Repaint()
		}
	}).Draw(func(p *ui.Painter, r ui.Rect) {
		x, y := r.X+focus.X*r.W, r.Y+focus.Y*r.H
		var brackets ui.Path
		for _, i := range []float32{-1, 1} {
			for _, j := range []float32{-1, 1} {
				brackets.MoveTo(x+i*20, y+j*32).LineTo(x+i*32, y+j*32).LineTo(x+i*32, y+j*20)
			}
		}
		p.StrokePath(&brackets, 3, s.RGBA(0, 0, 0, .23))
		p.StrokePath(&brackets, 1.5, white)
		p.Fill(ui.Rect{X: x - 1.5, Y: y - 1.5, W: 3, H: 3}, white, 2)
	})
	a.topBar(true)
	a.bottomBar(true, cam, nil)
}

func (a *app) topBar(isLive bool) {
	safe := a.c.SafeArea()
	ui.Row().Style(between, s.Position(s.Absolute), s.Top(func() float32 { return max(12, 58-safe.Get().Top) }), s.Padding(0, 16)).Children(func() {
		if isLive {
			iconButton("b-history", "历史", "clock", 40, func() { a.page.Set(history) }).Disabled(a.busy)
		} else {
			ui.Box().Style(s.Width(40))
		}
		ui.Row().Key("b-lang").Label("目标语言").Role(ui.RoleButton).OnClick(a.openLanguages).Disabled(a.busy).Style(glass, center, s.Height(36), s.MaxWidth(s.Percent(68)), s.Padding(0, 12), s.Gap(8)).Children(func() {
			meta("AUTO →", 11, s.RGBA(255, 255, 255, .72))
			ui.Text(a.lang).Style(s.TextColor(white), s.FontSize(13.5), s.MaxLines(1))
			text("▾", 13, white)
		})
		if isLive {
			iconButton("b-settings", "设置", "sliders", 40, func() { a.page.Set(settings) }).Disabled(a.busy)
		} else {
			ui.Box().Style(s.Width(40))
		}
	})
}

func (a *app) bottomBar(isLive bool, cam *camera.Camera, goFn func()) {
	safe := a.c.SafeArea()
	ui.Box().Style(s.Position(s.Absolute), s.Bottom(0), s.Left(0), s.Right(0), s.Height(190)).Draw(func(p *ui.Painter, r ui.Rect) {
		p.FillGradient(r, ui.LinearGradient{From: s.Transparent, To: s.RGBA(0, 0, 0, .46), Angle: 180}, 0)
	})
	ui.Row().Style(s.Position(s.Absolute), s.Bottom(func() float32 { return max(14, 46-safe.Get().Bottom) }), s.Left(0), s.Right(0), s.Padding(0, 30), s.Align(s.End)).Children(func() {
		disabled := func() bool { return a.count.Get() == 0 }
		ui.Row().Style(s.Grow(1), s.Width(0)).Children(func() {
			if isLive {
				iconButton("b-album", "相册", "album", 46, func() { a.capture(cam, true) }).Disabled(a.busy).Style(s.Radius(14))
			} else {
				pill("b-retake", "重拍", 44, s.Transparent, white, a.retake).Style(glass)
			}
		})
		if isLive {
			button("b-shutter", "快门", func() { a.capture(cam, false) }, s.Width(78), s.Height(78), s.BorderWidth(2.5), s.BorderColor(white)).Disabled(a.busy).Children(func() {
				ui.Box().Style(s.Width(62), s.Height(62), s.Background(white), s.Radius(31))
			})
		} else {
			button("b-go", "譯", goFn, s.Width(78), s.Height(78), s.Background(white),
				s.Disabled(s.BorderWidth(1.5), s.BorderColor(white), s.Background(s.Transparent))).Disabled(disabled).Children(func() {
				text("譯", 26, black).Style(s.FontWeight(s.Bold), s.When(disabled, s.TextColor(white)))
			})
		}
		ui.Row().Style(s.Grow(1), s.Width(0), s.Justify(s.End), s.Gap(8)).Children(func() {
			if isLive {
				button("b-zoom", "变焦", func() { a.zoom.Set(!a.zoom.Peek()) }, glass, s.Width(46), s.Height(46)).Disabled(a.busy).Children(func() {
					ui.Text(func() string {
						if a.zoom.Get() {
							return "2×"
						}
						return "1×"
					}).Style(mono(), s.FontSize(12), s.TextColor(white))
				})
			} else {
				iconButton("b-undo", "撤销", "undo", 44, func() { a.trim(len(a.lines) - 1) }).Disabled(disabled)
				iconButton("b-clear", "清空", "clear", 44, func() { a.trim(0) }).Disabled(disabled)
			}
		})
	})
}

func (a *app) trim(n int) { a.lines = a.lines[:max(0, n)]; a.count.Set(len(a.lines)) }

func fitRect(box ui.Rect, img image.Image) ui.Rect {
	b := img.Bounds()
	if b.Empty() || box.W <= 0 || box.H <= 0 {
		return ui.Rect{}
	}
	scale := min(box.W/float32(b.Dx()), box.H/float32(b.Dy()))
	w, h := float32(b.Dx())*scale, float32(b.Dy())*scale
	snap := func(v float32) float32 { return float32(math.Round(float64(v))) }
	w, h = max(1, snap(w)), max(1, snap(h))
	return ui.Rect{X: box.X + snap((box.W-w)/2), Y: box.Y + snap((box.H-h)/2), W: w, H: h}
}

func (a *app) annotated(active bool) ui.Element {
	photo := a.photo
	el := ui.Box().Key("ink").Style(cover)
	ui.Effect(func() { a.count.Get(); el.Repaint() })
	el.Draw(func(p *ui.Painter, r ui.Rect) {
		r = fitRect(r, photo.img)
		p.Image(photo.bitmap, r, ui.FillBox)
		p.Clip(r, 0, func() {
			xy := func(pt Point) (float32, float32) { return r.X + pt.X*r.W, r.Y + pt.Y*r.H }
			for _, line := range a.lines {
				if len(line) < 2 {
					continue
				}
				var path ui.Path
				path.MoveTo(xy(line[0]))
				line.curve(func(a, b Point) { x, y := xy(a); u, v := xy(b); path.QuadTo(x, y, u, v) }, func(pt Point) { path.LineTo(xy(pt)) })
				p.StrokePath(&path, 10, s.RGBA(255, 255, 255, .92))
				p.StrokePath(&path, 5, s.RGB(10, 10, 10))
			}
		})
	})
	if !active {
		return el
	}
	var line stroke
	draw := func(phase ui.TouchPhase, x, y float32) {
		box := el.Bounds()
		box.X, box.Y = 0, 0
		fit := fitRect(box, photo.img)
		if fit.W <= 0 || fit.H <= 0 {
			return
		}
		q := Point{(x - fit.X) / fit.W, (y - fit.Y) / fit.H}
		pt := Point{min(1, max(0, q.X)), min(1, max(0, q.Y))}
		if phase == ui.TouchBegan {
			if q != pt {
				return
			}
			line = stroke{pt}
			a.lines = append(a.lines, line)
		} else if line != nil && len(a.lines) > 0 {
			if pt != line[len(line)-1] {
				line = append(line, pt)
				a.lines[len(a.lines)-1] = line
			}
			if phase == ui.TouchCanceled || phase == ui.TouchEnded {
				if phase == ui.TouchCanceled || len(line) < 2 {
					a.trim(len(a.lines) - 1)
				}
				line = nil
			}
		}
		a.count.Set(len(a.lines))
		el.Repaint()
	}
	// Native touch streams also synthesize pointer events. Tester.FingerDown
	// sends only that pointer stream. Use whichever arrives first for a press.
	var finger uint64
	var touch, pointer bool
	el.OnTouch(func(t ui.Touch) {
		if pointer {
			return
		}
		if t.Phase == ui.TouchBegan && !touch {
			finger, touch = t.ID, true
		}
		if touch && finger == t.ID {
			draw(t.Phase, t.X, t.Y)
			if t.Phase == ui.TouchEnded || t.Phase == ui.TouchCanceled {
				touch = false
			}
		}
	}).OnPointer(func(e ui.PointerEvent) {
		if touch || e.Button != 0 {
			return
		}
		switch e.Kind {
		case ui.PointerPress:
			pointer = true
			draw(ui.TouchBegan, e.X, e.Y)
		case ui.PointerMove:
			if pointer {
				draw(ui.TouchMoved, e.X, e.Y)
			}
		case ui.PointerRelease:
			if pointer {
				draw(ui.TouchEnded, e.X, e.Y)
				pointer = false
			}
		case ui.PointerCancel:
			if pointer {
				draw(ui.TouchCanceled, e.X, e.Y)
				pointer = false
			}
		}
	})
	return el
}

func (a *app) translate(canvas ui.Element) {
	if len(a.lines) == 0 {
		return
	}
	img, lang := a.photo.img, a.cfg.Lang
	width := fitRect(canvas.Bounds(), img).W
	lines := slices.Clone(a.lines)
	a.ticker.Set("COMPOSITE …")
	a.page.Set(loading)
	a.work(func(ctx context.Context, client api, post postFunc) {
		comp, err := compositeImage(img, lines, width)
		var answer translation
		var stopTicker func() // Only accessed by UI callbacks.
		if err == nil {
			post(func() {
				a.ticker.Set(fmt.Sprintf("COMPOSITE %d×%d · JPEG Q85 · %d KB", comp.width, comp.height, (len(comp.data)+1023)/1024))
				stopTicker = a.c.After(450*time.Millisecond, func() {
					if ctx.Err() == nil {
						a.ticker.Set("POST /api/translate → deepseek-flash")
					}
				})
			})
			answer, err = client.translate(ctx, comp.data, lang)
		}
		post(func() {
			if stopTicker != nil {
				stopTicker()
			}
			if a.expired(err) {
				return
			}
			a.answer, a.upload, a.problem = answer, comp, nil
			if err != nil && !errors.As(err, &a.problem) {
				a.problem = &apiError{Message: "翻译服务调用失败", Detail: err.Error()}
			}
			a.page.Set(result)
		})
	})
}

func (a *app) scanning() {
	start := a.c.Now()
	ui.Box().Style(cover).Draw(func(p *ui.Painter, r ui.Rect) {
		t := p.Now().Sub(start).Seconds()
		y := r.Y + r.H*(.48-.36*float32(math.Cos(math.Pi*t/1.1)))
		scan := ui.Rect{X: r.X, Y: y, W: r.W, H: 1}
		p.Shadow(scan, 0, 0, 0, 16, 2, s.RGBA(255, 255, 255, .64))
		p.Fill(scan, white, 0)
		p.RepaintNext()
	})
	ui.Column().Style(s.Position(s.Absolute), s.Bottom(32), s.Left(0), s.Right(0), s.Align(s.Center), s.Gap(14)).Children(func() {
		ui.Text(a.ticker).Style(mono(), s.FontSize(11), s.TextColor(white), s.Background(s.RGBA(0, 0, 0, .55)), s.Padding(6, 10), s.Radius(12))
		ui.Box().Style(center, s.Width(92), s.Height(92)).Draw(func(p *ui.Painter, r ui.Rect) {
			p.Border(r, s.RGBA(255, 255, 255, .3), 1.5, 46)
			var path ui.Path
			for i := range 25 {
				t := p.Now().Sub(start).Seconds()*math.Pi*2/.8 + float64(i)*math.Pi/48
				x, y := r.X+46+45*float32(math.Cos(t)), r.Y+46+45*float32(math.Sin(t))
				if i == 0 {
					path.MoveTo(x, y)
				} else {
					path.LineTo(x, y)
				}
			}
			p.StrokePath(&path, 1.5, white)
			p.RepaintNext()
		}).Children(func() {
			ui.Box().Style(center, s.Width(78), s.Height(78), s.Radius(39), s.Background(black)).Children(func() { text("譯", 26, white) })
		})
	})
}
