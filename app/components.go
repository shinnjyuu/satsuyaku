package main

import (
	"fmt"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"time"
)

func iconButton(key, label, name string, size float32, fn func()) ui.Element {
	return button(key, label, fn, glass, s.Width(size), s.Height(size)).Children(func() { icon(name, white) })
}

func icon(name string, color s.Color) {
	ui.Box().Style(s.Width(24), s.Height(24), s.NoShrink(true)).Draw(func(p *ui.Painter, r ui.Rect) {
		x, y := r.X, r.Y
		var path ui.Path
		line := func(coords ...float32) {
			path.MoveTo(x+coords[0], y+coords[1])
			for i := 2; i < len(coords); i += 2 {
				path.LineTo(x+coords[i], y+coords[i+1])
			}
		}
		switch name {
		case "clock":
			path.Circle(x+12, y+12, 8.5)
			line(12, 7.5, 12, 12, 15, 14)
		case "sliders":
			line(4, 8, 13, 8)
			line(18, 8, 20, 8)
			line(4, 16, 6, 16)
			line(11, 16, 20, 16)
			path.Circle(x+15.5, y+8, 2.2).Circle(x+8.5, y+16, 2.2)
		case "album":
			p.Border(ui.Rect{X: x + 4, Y: y + 5, W: 16, H: 14}, color, 1.5, 2.5)
			line(4, 15.5, 8.5, 11, 13, 15.5, 15.5, 13, 20, 17)
			path.Circle(x+15.5, y+9.5, 1.2)
		case "undo":
			line(9, 14, 4, 9, 9, 4)
			line(4, 9, 14.5, 9)
			path.CubeTo(x+22, y+9, x+22, y+20, x+14.5, y+20).LineTo(x+11, y+20)
		case "clear":
			line(6, 6, 18, 18)
			line(18, 6, 6, 18)
		case "back":
			line(15, 5, 8, 12, 15, 19)
		case "copy":
			p.Border(ui.Rect{X: x + 9, Y: y + 9, W: 11, H: 11}, color, 1.5, 2.5)
			line(9, 15, 6, 15, 5, 14, 5, 6, 6, 5, 14, 5, 15, 6, 15, 9)
		case "check":
			line(5, 12, 10, 17, 19, 7)
		}
		p.StrokePath(&path, 1.65, color)
	})
}

func (a *app) sheet() {
	peek := ui.NewSignal(false)
	m := a.t()
	res, problem := a.answer, localizeAPIError(a.problem, a.locale())
	src, dst, more := res.Source, res.Translated, m.more
	size := float32(24)
	if problem != nil {
		src, dst, more, size = "—", problem.Message, m.again, 20
	}
	again := func() { a.trim(0); a.flash = time.Time{}; a.page.Set(frozen) }
	ui.Shortcut(0, ui.KeyEscape, again)
	card().Key("sheet").Style(s.When(peek, s.Height(88))).Children(func() {
		button("b-handle", m.togglePreview, func() { peek.Set(!peek.Peek()) }, s.Height(32), s.NoShrink(true), s.Width(s.Fill)).Children(handle)
		ui.Row().Style(between, s.NoShrink(true)).Children(func() {
			meta(m.auto+a.cfg.Lang, 11, muted).Style(s.MaxLines(1))
			meta(fmt.Sprintf("%.1f s", float64(res.Elapsed)/1000), 11, muted)
		})
		ui.Show(func() bool { return !peek.Get() }, func() {
			ui.ScrollView().Scrollbars(false).Style(s.Width(s.Fill)).Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.Gap(13), s.Padding(12, 0, 16, 0)).Children(func() {
					text(src, 15, gray).Style(s.Width(s.Fill), s.LineHeight(1.7))
					divider()
					ui.Row().Style(s.Gap(12), s.Align(s.Start), s.Width(s.Fill)).Children(func() {
						ui.Column().Style(s.Width(0), s.Grow(1), s.Gap(6)).Children(func() {
							text(dst, size, ink).Style(s.Width(s.Fill), s.FontWeight(s.Medium), s.LineHeight(1.38))
							if problem != nil {
								text(problem.Detail, 13, muted).Style(s.Width(s.Fill))
							}
						})
						if problem == nil {
							button("b-copy", m.copy, func() { a.copy(dst, m.copied) }, s.Width(38), s.Height(38), s.BorderWidth(1), s.BorderColor(rule)).Children(func() { icon("copy", ink) })
						}
					})
				})
			})
			ui.Row().Style(s.Width(s.Fill), s.Gap(10), s.NoShrink(true)).Children(func() {
				pill("b-more", more, 52, pale, ink, again).Style(s.Grow(1), s.Width(0))
				pill("b-next", m.next, 52, ink, white, a.retake).Style(s.Grow(1), s.Width(0))
			})
		})
	})
}
