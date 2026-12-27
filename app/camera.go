package main

import (
	"context"
	"fmt"
	"image"
	"math"
	"slices"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/imagepicker"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/shinnjyuu/satsuyaku/app/internal/camview"
)

const hardwareZoomThreshold = 1.9

func (a *app) resetPhoto() {
	a.viewport.Set(photoView{scale: 1})
	a.photo = nil
	a.lines = nil
	a.contours = nil
	a.baseFitWidth = 0
	a.count.Set(0)
	a.answer = translation{}
	a.problem = nil
	a.flash = time.Time{}
}

func (a *app) retake() { a.resetPhoto(); a.page.Set(live) }

func captureFrame(img image.Image, album, zoom bool, appliedZoom float64) image.Image {
	if !album && zoom && appliedZoom < hardwareZoomThreshold {
		return centerCrop(img)
	}
	return img
}

func (a *app) capture(cam *camview.Camera, album bool) {
	if a.busy.Peek() {
		return
	}
	a.busy.Set(true)
	zoom, win := a.zoom.Peek(), a.win
	m := a.tp()
	a.work(func(ctx context.Context, _ api, post postFunc) {
		var img image.Image
		var appliedZoom float64
		var err error
		switch {
		case album:
			var paths []string
			if mobileOS {
				paths, err = imagepicker.Pick(ctx, imagepicker.Options{Kind: imagepicker.Images, Limit: 1})
			} else {
				paths, err = mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: win, Title: m.choosePhoto, Filters: []mygo.FileFilter{{Name: m.images, Extensions: []string{"jpg", "jpeg", "png", "webp"}}}})
			}
			if err == nil && len(paths) > 0 {
				img, err = readPhoto(paths[0], mobileOS)
			}
		case cam != nil:
			var path string
			path, appliedZoom, err = cam.TakePhoto(ctx)
			if err == nil {
				img, err = readPhoto(path, true)
			}
		case !mobileOS:
			img = sample().img
		}
		var captured *photo
		if err == nil && img != nil {
			captured = newPhoto(captureFrame(img, album, zoom, appliedZoom))
		}
		post(func() {
			a.busy.Set(false)
			if err != nil {
				a.notify(a.tp().readFailed + localizeErrorText(err, a.peekLocale()))
				return
			}
			if captured == nil {
				return
			}
			a.resetPhoto()
			a.photo = captured
			if !album {
				a.flash = a.c.Now()
			}
			a.page.Set(frozen)
		})
	})
}

func (a *app) cameraView(mode screen) {
	m := a.t()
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
			ui.Row().PassThrough(true).Style(s.Position(s.Absolute), s.Top(func() float32 { return max(72, 118-a.c.SafeArea().Get().Top) }), s.Left(0), s.Right(0), center).Children(func() {
				ui.Show(func() bool { return a.viewport.Get().scale > 1.02 }, func() {
					button("b-reset-zoom", m.reset, func() { a.viewport.Set(photoView{scale: 1}) }, glass, s.Height(32), s.Padding(0, 14)).Children(func() {
						ui.Text(func() string { return fmt.Sprintf("%.1f× · %s", a.viewport.Get().scale, m.reset) }).Style(s.FontSize(12.5), s.TextColor(white))
					})
				})
				ui.Show(func() bool { return a.viewport.Get().scale <= 1.02 && a.count.Get() == 0 }, func() {
					text(m.hint, 12.5, white).IgnoreInput(true).Style(glass, s.Padding(7, 14))
				})
			})
			if !a.flash.IsZero() {
				start := a.flash
				ui.Box().IgnoreInput(true).Style(cover).Draw(func(p *ui.Painter, r ui.Rect) {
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

// Only enlarge the surface when the camera cannot provide 2× itself.
func (a *app) cameraSurface(view ui.NativeWebView) {
	size, safe := ui.Current().Size(), ui.Current().SafeArea()
	ui.Box().Style(cover, s.Overflow(s.Clip)).Children(func() {
		ui.WebView(view).Label(a.t().preview).Style(s.Position(s.Absolute), s.Dynamic(func() s.Attr {
			if !a.zoom.Get() || a.hwZoom.Get() {
				return s.Of(fill, s.Left(0), s.Top(0))
			}
			window, in := size.Get(), safe.Get()
			w, h := window.Width-in.Left-in.Right, window.Height-in.Top-in.Bottom
			return s.Of(s.Width(s.Percent(200)), s.Height(s.Percent(200)), s.Left(-w/2), s.Top(-h/2))
		}))
	})
}

func (a *app) cameraUnavailable(retry func()) {
	m := a.t()
	ui.Column().Style(cover, center, s.Background(ink), s.Padding(24), s.Gap(18)).Children(func() {
		text(m.unavailable, 14, white).Style(s.Width(s.Fill), s.TextAlign(s.Center))
		pill("b-retry", m.retry, 44, white, ink, retry).Disabled(a.busy)
	})
	a.topBar(true)
	ui.Row().Style(s.Position(s.Absolute), s.Bottom(46), s.Left(30)).Children(func() {
		iconButton("b-album", m.album, "album", 46, func() { a.capture(nil, true) }).Disabled(a.busy).Style(s.Radius(14))
	})
}

func fit3x4(box ui.Rect) ui.Rect {
	w, h := 300, 400
	if box.W > box.H {
		w, h = h, w
	}
	return fitRect(box, &image.Gray{Rect: image.Rect(0, 0, w, h)})
}

func clampToFrame(frame ui.Rect, margin, x, y float32) (float32, float32) {
	inset := func(p, start, size float32) float32 {
		m := min(margin, size/2)
		return min(start+size-m, max(start+m, p))
	}
	return inset(x, frame.X, frame.W), inset(y, frame.Y, frame.H)
}

func focusPoint(box ui.Rect, x, y float32) Point {
	cx, cy := clampToFrame(fit3x4(box), 34, x, y)
	return Point{(cx - box.X) / box.W, (cy - box.Y) / box.H}
}

func meterPoint(box ui.Rect, x, y float32) Point {
	cx, cy := clampToFrame(fit3x4(box), 1, x, y)
	return Point{(cx - box.X) / box.W, (cy - box.Y) / box.H}
}

func zoomRatio(zoom bool) float64 {
	if zoom {
		return 2
	}
	return 1
}

func (a *app) bindZoom(cam *camview.Camera) {
	// Keep the surface fitted until CameraX actually reports a limit.
	// A 1× reply alone says nothing about whether 2× is supported.
	a.hwZoom.Set(true)
	off := cam.OnZoom(func(desired, applied float64) {
		if desired >= hardwareZoomThreshold {
			a.hwZoom.Set(applied >= hardwareZoomThreshold)
		}
	})
	ctx, cancel := context.WithCancel(a.ctx)
	ui.OnCleanup(func() {
		cancel()
		off()
		a.hwZoom.Set(false)
	})
	// Serialize native calls, coalescing toggles while a call is in flight.
	requests := make(chan float64, 1)
	go func() {
		for {
			select {
			case <-ctx.Done():
				return
			case ratio := <-requests:
				_, _ = cam.SetZoom(ctx, ratio)
			}
		}
	}()
	ui.Effect(func() {
		ratio := zoomRatio(a.zoom.Get())
		select {
		case <-requests:
		default:
		}
		requests <- ratio
	})
}

func (a *app) preview(retry func()) {
	var cam *camview.Camera
	failed := ui.NewSignal(false)
	if mobileOS {
		var err error
		if a.win != nil {
			cam, err = camview.New(a.win, zoomRatio(a.zoom.Peek()))
		}
		if err != nil || cam == nil {
			a.cameraUnavailable(retry)
			return
		}
		offErr := cam.OnError(func(string) { failed.Set(true) })
		ui.OnCleanup(func() {
			offErr()
			cam.Destroy()
		})
		a.bindZoom(cam)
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
	var focusTime time.Time
	hud := ui.Box().Key("af").Style(cover)
	hud.OnPointer(func(e ui.PointerEvent) {
		if e.Kind == ui.PointerPress {
			r := hud.Bounds()
			if r.W <= 0 || r.H <= 0 {
				return
			}
			// Pointer positions are local to the HUD, including letterbox bars.
			r.X, r.Y = 0, 0
			focus = focusPoint(r, e.X, e.Y)
			focusTime = a.c.Now()
			hud.Repaint()
			if cam != nil {
				pt := meterPoint(r, e.X, e.Y)
				if a.zoom.Peek() && !a.hwZoom.Peek() {
					pt = Point{.25 + pt.X/2, .25 + pt.Y/2}
				}
				go cam.Focus(a.ctx, pt.X, pt.Y)
			}
		}
	}).Draw(func(p *ui.Painter, r ui.Rect) {
		if r.W <= 0 || r.H <= 0 {
			return
		}
		// Re-clamp after an orientation or safe-area change.
		pt := focusPoint(r, r.X+focus.X*r.W, r.Y+focus.Y*r.H)
		x, y := r.X+pt.X*r.W, r.Y+pt.Y*r.H
		scale, opacity := float32(1), float32(1)
		if t := p.Now().Sub(focusTime).Seconds() / .22; !focusTime.IsZero() && t < 1 {
			scale += .28 * float32((1-t)*(1-t))
			opacity -= .35 * float32(math.Sin(math.Pi*t))
			p.RepaintNext()
		}
		// Limit the pulse at the frame edges so brackets stay over the preview.
		frame := fit3x4(r)
		clearance := min(x-frame.X, frame.X+frame.W-x, y-frame.Y, frame.Y+frame.H-y)
		scale = max(0, min(scale, (clearance-1.5)/32))
		outer, inner := 32*scale, 20*scale
		var brackets ui.Path
		for _, i := range []float32{-1, 1} {
			for _, j := range []float32{-1, 1} {
				brackets.MoveTo(x+i*inner, y+j*outer).LineTo(x+i*outer, y+j*outer).LineTo(x+i*outer, y+j*inner)
			}
		}
		p.StrokePath(&brackets, 3, s.RGBA(0, 0, 0, .23*opacity))
		p.StrokePath(&brackets, 1.5, s.RGBA(255, 255, 255, opacity))
		p.Fill(ui.Rect{X: x - 1.5, Y: y - 1.5, W: 3, H: 3}, white, 2)
	})
	a.topBar(true)
	a.bottomBar(true, cam, nil)
	if mobileOS {
		ui.Show(failed.Get, func() { a.cameraUnavailable(retry) })
	}
}

func (a *app) topBar(isLive bool) {
	m := a.t()
	safe := a.c.SafeArea()
	ui.Row().PassThrough(true).Style(between, s.Position(s.Absolute), s.Top(func() float32 { return max(12, 58-safe.Get().Top) }), s.Padding(0, 16)).Children(func() {
		if isLive {
			iconButton("b-history", m.history, "clock", 40, func() { a.page.Set(history) }).Disabled(a.busy)
		} else {
			ui.Box().IgnoreInput(true).Style(s.Width(40))
		}
		ui.Row().Key("b-lang").Label(m.target).Role(ui.RoleButton).OnClick(a.openLanguages).Disabled(a.busy).Style(glass, center, s.Height(36), s.MaxWidth(s.Percent(68)), s.Padding(0, 12), s.Gap(8)).Children(func() {
			meta("AUTO →", 11, s.RGBA(255, 255, 255, .72))
			ui.Text(a.lang).Style(s.TextColor(white), s.FontSize(13.5), s.MaxLines(1))
			text("▾", 13, white)
		})
		if isLive {
			iconButton("b-settings", m.settings, "sliders", 40, func() { a.page.Set(settings) }).Disabled(a.busy)
		} else {
			ui.Box().IgnoreInput(true).Style(s.Width(40))
		}
	})
}

func (a *app) bottomBar(isLive bool, cam *camview.Camera, goFn func()) {
	m := a.t()
	safe := a.c.SafeArea()
	ui.Box().IgnoreInput(true).Style(s.Position(s.Absolute), s.Bottom(0), s.Left(0), s.Right(0), s.Height(190)).Draw(func(p *ui.Painter, r ui.Rect) {
		p.FillGradient(r, ui.LinearGradient{From: s.Transparent, To: s.RGBA(0, 0, 0, .46), Angle: 180}, 0)
	})
	ui.Row().PassThrough(true).Style(s.Position(s.Absolute), s.Bottom(func() float32 { return max(14, 46-safe.Get().Bottom) }), s.Left(0), s.Right(0), s.Padding(0, 30), s.Align(s.End)).Children(func() {
		disabled := func() bool { return a.count.Get() == 0 }
		ui.Row().PassThrough(true).Style(s.Grow(1), s.Width(0)).Children(func() {
			if isLive {
				iconButton("b-album", m.album, "album", 46, func() { a.capture(cam, true) }).Disabled(a.busy).Style(s.Radius(14))
			} else {
				pill("b-retake", m.retake, 44, s.Transparent, white, a.retake).Style(glass)
			}
		})
		if isLive {
			button("b-shutter", m.shutter, func() { a.capture(cam, false) }, s.Width(78), s.Height(78), s.BorderWidth(2.5), s.BorderColor(white)).Disabled(a.busy).Children(func() {
				ui.Box().Style(s.Width(62), s.Height(62), s.Background(white), s.Radius(31))
			})
		} else {
			button("b-go", "譯", goFn, s.Width(78), s.Height(78), s.Background(white),
				s.Disabled(s.BorderWidth(1.5), s.BorderColor(white), s.Background(s.Transparent))).Disabled(disabled).Children(func() {
				text("譯", 26, black).Style(s.FontWeight(s.Bold), s.When(disabled, s.TextColor(white)))
			})
		}
		ui.Row().PassThrough(true).Style(s.Grow(1), s.Width(0), s.Justify(s.End), s.Gap(8)).Children(func() {
			if isLive {
				button("b-zoom", m.zoom, func() { a.zoom.Set(!a.zoom.Peek()) }, glass, s.Width(46), s.Height(46)).Disabled(a.busy).Children(func() {
					ui.Text(func() string {
						if a.zoom.Get() {
							return "2×"
						}
						return "1×"
					}).Style(mono(), s.FontSize(12), s.TextColor(white))
				})
			} else {
				iconButton("b-undo", m.undo, "undo", 44, func() { a.trim(len(a.lines) - 1) }).Disabled(disabled)
				iconButton("b-clear", m.clear, "clear", 44, func() { a.trim(0) }).Disabled(disabled)
			}
		})
	})
}

func (a *app) trim(n int) {
	a.lines = a.lines[:max(0, n)]
	a.contours = nil
	if len(a.lines) != 0 {
		a.contours = selectionContours(a.photo.img.Bounds(), a.lines, a.baseFitWidth)
	}
	a.count.Set(len(a.lines))
}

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
	drawing := -1
	el := ui.Box().Key("ink").Style(cover)
	ui.Effect(func() { a.count.Get(); a.viewport.Get(); el.Repaint() })
	el.Draw(func(p *ui.Painter, r ui.Rect) {
		v := a.viewport.Peek()
		box := r
		r = zoomedRect(box, fitRect(box, photo.img), v)
		p.Clip(box, 0, func() {
			p.Image(photo.bitmap, r, ui.FillBox)
			p.Clip(r, 0, func() {
				xy := func(pt Point) (float32, float32) { return r.X + pt.X*r.W, r.Y + pt.Y*r.H }
				if len(a.contours) > 0 {
					var settledPath ui.Path
					for _, loop := range a.contours {
						settledPath.MoveTo(xy(loop.points[0]))
						for _, pt := range loop.points[1:] {
							settledPath.LineTo(xy(pt))
						}
						settledPath.Close()
					}
					p.FillPath(&settledPath, s.RGBA(10, 10, 10, selectionWashAlpha))
					p.StrokePath(&settledPath, 10, s.RGBA(255, 255, 255, .94))
					p.StrokePath(&settledPath, 5, s.RGB(10, 10, 10))
				}
				if drawing >= 0 && drawing < len(a.lines) {
					line := a.lines[drawing]
					if len(line.points) < 2 {
						return
					}
					var path ui.Path
					path.MoveTo(xy(line.points[0]))
					line.curve(func(a, b Point) { x, y := xy(a); u, v := xy(b); path.QuadTo(x, y, u, v) }, func(pt Point) { path.LineTo(xy(pt)) })
					ratio := v.scale / max(1, line.zoom)
					p.StrokePath(&path, brushWidthDIP*ratio, s.RGBA(10, 10, 10, selectionWashAlpha))
				}
			})
		})
	})
	if !active {
		return el
	}
	bounds := func() (ui.Rect, ui.Rect) {
		box := el.Bounds()
		box.X, box.Y = 0, 0
		return box, fitRect(box, photo.img)
	}
	transform := func(from, to Point, factor float32) {
		box, base := bounds()
		a.viewport.Set(a.viewport.Peek().transform(box, base, from, to, factor))
	}

	finish := func(cancel bool) {
		if drawing >= 0 && drawing == len(a.lines)-1 {
			_, base := bounds()
			line := a.lines[drawing]
			fw := line.fitW
			if fw <= 0 {
				fw = base.W
			}
			fh := fw * float32(photo.img.Bounds().Dy()) / float32(photo.img.Bounds().Dx())
			if cancel || line.length(fw, fh) < minStrokeLenDIP {
				a.lines = a.lines[:drawing]
			} else {
				a.baseFitWidth = base.W
				a.trim(len(a.lines))
			}
			el.Repaint()
		}
		drawing = -1
	}
	draw := func(phase ui.TouchPhase, p Point) {
		if phase == ui.TouchCanceled {
			finish(true)
			return
		}
		box, base := bounds()
		v := a.viewport.Peek()
		r := zoomedRect(box, base, v)
		if r.W <= 0 || r.H <= 0 {
			return
		}
		q := Point{(p.X - r.X) / r.W, (p.Y - r.Y) / r.H}
		pt := Point{min(1, max(0, q.X)), min(1, max(0, q.Y))}
		if phase == ui.TouchBegan {
			if q != pt {
				return
			}
			drawing = len(a.lines)
			a.lines = append(a.lines, stroke{points: []Point{pt}, zoom: max(1, v.scale), fitW: base.W})
		} else if drawing >= 0 && drawing < len(a.lines) {
			line := &a.lines[drawing]
			if pt != line.points[len(line.points)-1] {
				line.points = append(line.points, pt)
			}
			if phase == ui.TouchEnded {
				finish(false)
			}
		}
		el.Repaint()
	}

	// Keep the first two live contacts paired even when a third finger lands.
	contacts := make(map[uint64]Point)
	var ids []uint64
	var multiTouch bool
	const tentativeTravel = 28 // DIPs before a lead finger becomes a deliberate stroke.
	var travel float64
	distance := func(a, b Point) float64 { return math.Hypot(float64(a.X-b.X), float64(a.Y-b.Y)) }
	pair := func() (Point, float64) {
		p, q := contacts[ids[0]], contacts[ids[1]]
		return Point{(p.X + q.X) / 2, (p.Y + q.Y) / 2}, distance(p, q)
	}
	pointer := -1
	var last, pinchMid Point
	var pinching bool
	var rawScale float32 = 1
	var pinchAt time.Time
	var beforeMove float64
	var beforePoints int
	resetZoomPair := func() {
		rawScale = max(1, a.viewport.Peek().scale)
	}
	// Preserve a single alternating overshoot across split two-finger pan
	// updates at 1x/5x, while clamping repeated same-direction overshoot so
	// zoom reversals respond without lag.
	stepZoom := func(from, to Point, factor float32) {
		cur := max(1, a.viewport.Peek().scale)
		if min(5, max(1, rawScale)) != cur {
			rawScale = cur
		}
		if (rawScale > 5 && factor > 1) || (rawScale < 1 && factor < 1) {
			rawScale = cur
		} else {
			rawScale *= factor
		}
		clamped := min(5, max(1, rawScale))
		transform(from, to, clamped/cur)
	}
	el.OnTouch(func(t ui.Touch) {
		p := Point{t.X, t.Y}
		prev, known := contacts[t.ID]
		if !known && t.Phase != ui.TouchBegan {
			return
		}
		switch t.Phase {
		case ui.TouchBegan:
			if known {
				return
			}
			contacts[t.ID] = p
			ids = append(ids, t.ID)
			if len(ids) == 1 {
				travel = 0
				// A synthesized pointer press can precede the first raw touch.
				if pointer != 0 {
					draw(ui.TouchBegan, p)
				}
				pointer = -1
			} else {
				if len(ids) == 2 {
					resetZoomPair()
				}
				if !multiTouch {
					finish(travel < tentativeTravel)
					multiTouch = true
				}
			}
		case ui.TouchMoved:
			if len(ids) >= 2 {
				before, d := pair()
				contacts[t.ID] = p
				after, next := pair()
				factor := float32(1)
				if d > 4 && next > 4 {
					factor = float32(next / d)
				}
				stepZoom(before, after, factor)
			} else {
				contacts[t.ID] = p
				if !multiTouch {
					travel += distance(prev, p)
					draw(t.Phase, p)
				}
			}
		case ui.TouchEnded, ui.TouchCanceled:
			if !multiTouch {
				draw(t.Phase, p)
			}
			delete(contacts, t.ID)
			i := slices.Index(ids, t.ID)
			ids = slices.Delete(ids, i, i+1)
			if len(ids) >= 2 {
				resetZoomPair()
			}
			if len(ids) == 0 {
				multiTouch = false
			}
		}
	}).OnPointer(func(e ui.PointerEvent) {
		if len(ids) > 0 {
			return
		}
		p := Point{e.X, e.Y}
		switch e.Kind {
		case ui.PointerPress:
			if pointer != -1 || e.Button > 2 {
				return
			}
			beforeMove, beforePoints = 0, 0
			pinching = false
			resetZoomPair()
			travel = 0
			pointer = e.Button
			last = p
			if pointer == 0 {
				draw(ui.TouchBegan, p)
			}
		case ui.PointerMove:
			if pointer == 0 {
				beforeMove = travel
				if drawing >= 0 && drawing < len(a.lines) {
					beforePoints = len(a.lines[drawing].points)
				}
				travel += distance(last, p)
				last = p
				draw(ui.TouchMoved, p)
			} else if pointer > 0 && a.viewport.Peek().scale > 1 {
				transform(last, p, 1)
				last = p
			}
		case ui.PointerRelease, ui.PointerCancel:
			if pointer == 0 {
				if e.Kind == ui.PointerCancel {
					// MyGo moves the pointer to the window origin immediately
					// before canceling a mobile press. Discard that synthetic move.
					if e.Window == (ui.Point{}) && drawing >= 0 && drawing < len(a.lines) {
						travel = beforeMove
						line := &a.lines[drawing]
						line.points = line.points[:beforePoints]
						el.Repaint()
					}
					finish(e.Pointer != ui.PointerTouch || travel < tentativeTravel)
				} else {
					draw(ui.TouchEnded, p)
				}
			}
			pointer = -1
		}
	}).OnHover(func(in bool) {
		if !in {
			pinching = false
			resetZoomPair()
		}
	}).OnPinch(func(e ui.Pinch) {
		// MyGo mobile cancels the primary press and emits midpoint/scale
		// events per finger move instead of raw contacts. Re-anchor when
		// fingers pause or lift and re-clutch elsewhere.
		if len(ids) > 0 || pointer != -1 {
			return
		}
		now := a.c.Now()
		mid := Point{e.X, e.Y}
		if !pinching || (!pinchAt.IsZero() && now.Sub(pinchAt) > 120*time.Millisecond) || distance(pinchMid, mid) > 64 {
			pinchMid = mid
			resetZoomPair()
			pinching = true
		}
		pinchAt = now
		stepZoom(pinchMid, mid, e.Scale)
		pinchMid = mid
	}).OnScroll(func(e ui.ScrollEvent) bool {
		if len(ids) > 0 || pointer != -1 || e.DY == 0 {
			return false
		}
		p := Point{e.X, e.Y}
		transform(p, p, float32(math.Exp(-float64(e.DY)/300)))
		return true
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
	a.page.Set(loading)
	a.work(func(ctx context.Context, client api, post postFunc) {
		comp, err := compositeImage(img, lines, width)
		var answer translation
		if err == nil {
			answer, err = client.translate(ctx, comp, lang)
		}
		post(func() {
			if a.expired(err) {
				return
			}
			a.answer, a.problem = answer, err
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
	ui.Column().Style(s.Position(s.Absolute), s.Bottom(32), s.Left(0), s.Right(0), s.Align(s.Center)).Children(func() {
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
