package main

import (
	"context"
	_ "embed"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/shinnjyuu/satsuyaku/app/internal/apkinstaller"
)

//go:embed resources/logo-mark.svg
var logoSVG []byte
var logoMark = ui.MustParseSVG(logoSVG)

func (a *app) panel(page screen) {
	m := a.t()
	title := m.settings
	sub := ui.NewSignal("")
	if page == history {
		title = m.records
	}
	safe := a.c.SafeArea()
	ui.Shortcut(0, ui.KeyEscape, a.retake)
	ui.Column().Key("v-"+string(page)).Style(fill, s.Background(white), s.Padding(func() s.Edges { return s.Pad(max(10, 62-safe.Get().Top), 0, 0, 0) }), s.Enter(s.TranslatePercent(100, 0)), slide).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Padding(0, 22)).Children(func() {
			button("b-back", m.back, a.retake, s.Width(40), s.Height(40), s.X(-10)).Children(func() { icon("back", ink) })
			spacer(14)
			text(title, 32, ink).Style(s.FontWeight(s.Bold))
			if page == history {
				spacer(6)
				ui.Text(sub).Style(mono(), s.FontSize(11), s.TextColor(muted))
			}
		})
		ui.ScrollView().Scrollbars(false).Style(s.Width(s.Fill), s.Grow(1)).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Padding(12, 22, 40, 22)).Children(func() {
				if page == history {
					a.historyView(sub)
				} else {
					a.settingsView()
				}
			})
		})
	})
}

func group(title string) { meta(title, 10, muted).Style(s.LetterSpacing(1.4), s.Padding(22, 0, 6, 0)) }
func chip(key, title string, fn func()) ui.Element {
	return button(key, title, fn, s.Padding(0, 9), s.Height(32), s.BorderWidth(1), s.BorderColor(s.Hex("#dcdcdc"))).Children(func() { text(title, 12, ink) })
}

func dayLabel(at, now time.Time, locales ...locale) string {
	loc := localeZH
	if len(locales) > 0 {
		loc = locales[0]
	}
	m := catalogs[loc]
	at = at.In(now.Location())
	switch at.Format(time.DateOnly) {
	case now.Format(time.DateOnly):
		return m.today
	case now.AddDate(0, 0, -1).Format(time.DateOnly):
		return m.yesterday
	}
	return at.Format("1/2")
}

func (a *app) historyView(sub *ui.Signal[string]) {
	m := a.t()
	rows := ui.NewSignalFunc[[]translation](nil, slices.Equal)
	status := ui.NewSignal(m.loading)
	opened := ui.NewSignal(int64(0))
	a.work(func(ctx context.Context, c api, post postFunc) {
		items, err := c.history(ctx)
		post(func() {
			if a.expired(err) {
				return
			}
			if err != nil {
				status.Set(localizeErrorText(err, a.peekLocale()))
				sub.Set(m.loadFailed)
				return
			}
			rows.Set(items)
			status.Set("")
		})
	})
	ui.Effect(func() {
		if status.Get() == "" {
			sub.Set(fmt.Sprintf(m.count, len(rows.Get())))
		}
	})
	ui.Dynamic(func() {
		msg, items := status.Get(), rows.Get()
		if msg != "" {
			text(msg, 14, muted).Style(s.Padding(22, 0))
			return
		}
		if len(items) == 0 {
			ui.Column().Style(s.Align(s.Center), s.Padding(120, 0), s.Gap(10)).Children(func() {
				text(m.empty, 40, s.Hex("#dcdcdc"))
				text(m.emptyHistory, 13, light)
			})
			return
		}
		day := ""
		now := a.c.Now().Local()
		for _, r := range items {
			at := time.UnixMilli(r.Created).Local()
			if d := at.Format(time.DateOnly); day != d {
				day = d
				group(dayLabel(at, now, a.locale()))
			}
			id := fmt.Sprint(r.ID)
			ui.Column().Key("record-"+id).Label(r.Translated).Role(ui.RoleButton).Style(s.Padding(16, 0), s.Gap(6), s.Width(s.Fill), s.Pressed(s.Background(pale))).OnClick(func() {
				if opened.Peek() == r.ID {
					opened.Set(0)
				} else {
					opened.Set(r.ID)
				}
			}).Children(func() {
				text(r.Translated, 16.5, ink).Style(s.Width(s.Fill), s.LineHeight(1.45))
				text(r.Source, 13, gray).Style(s.Width(s.Fill), s.LineHeight(1.6))
				meta("→ "+r.Target+" · "+at.Format("15:04"), 10, light)
			})
			ui.Show(func() bool { return opened.Get() == r.ID }, func() {
				confirm, deleting := ui.NewSignal(false), ui.NewSignal(false)
				var cancel func()
				ui.OnCleanup(func() {
					if cancel != nil {
						cancel()
					}
				})
				remove := func() {
					if !confirm.Peek() {
						confirm.Set(true)
						cancel = a.c.After(2600*time.Millisecond, func() { confirm.Set(false) })
						return
					}
					cancel()
					deleting.Set(true)
					a.work(func(ctx context.Context, c api, post postFunc) {
						err := c.delete(ctx, r.ID)
						post(func() {
							if a.expired(err) {
								return
							}
							if err != nil {
								a.notify(localizeErrorText(err, a.peekLocale()))
								deleting.Set(false)
								confirm.Set(false)
								return
							}
							rows.Set(slices.DeleteFunc(slices.Clone(rows.Peek()), func(t translation) bool { return t.ID == r.ID }))
							opened.Set(0)
							a.notify(m.deleted)
						})
					})
				}
				ui.Row().Style(s.Gap(6), s.Padding(0, 0, 16, 0)).Children(func() {
					chip("copy-src-"+id, m.copySource, func() { a.copy(r.Source, m.sourceCopied) })
					chip("copy-dst-"+id, m.copyTranslation, func() { a.copy(r.Translated, m.copied) })
					label := func() string {
						if confirm.Get() {
							return m.confirm
						}
						return m.delete
					}
					button("delete-"+id, m.delete, remove, s.Padding(0, 9), s.Height(32), s.BorderWidth(1), s.BorderColor(rule), s.When(confirm, s.Background(ink))).Disabled(deleting).Label(label).Children(func() {
						ui.Text(label).Style(s.FontSize(12), s.TextColor(ink), s.When(confirm, s.TextColor(white)))
					})
				})
			})
			divider()
		}
	})
}

type updateState struct {
	checking, current, downloading bool
	release                        *release
}

type transfer struct{ done, total int64 }

func (t transfer) pct() float32 {
	if t.total <= 0 {
		return 0
	}
	return min(100, float32(t.done)*100/float32(t.total))
}

func (a *app) checkUpdate() {
	a.update.Set(updateState{checking: true})
	u := a.updates
	a.work(func(ctx context.Context, _ api, post postFunc) {
		ctx, cancel := context.WithTimeout(ctx, 25*time.Second)
		defer cancel()
		r, err := u.latest(ctx, Version)
		post(func() {
			a.update.Set(updateState{current: err == nil && r == nil, release: r})
			if err != nil {
				a.notify(a.tp().checkFailed + localizeErrorText(err, a.peekLocale()))
			} else if r == nil {
				a.notify(a.tp().latest)
			}
		})
	})
}

func (a *app) download(r *release) {
	a.progress.Set(transfer{total: r.apk.Size})
	a.update.Set(updateState{release: r, downloading: true})
	u := a.updates
	a.work(func(ctx context.Context, _ api, post postFunc) {
		dest := filepath.Join(updateDir(), "satsuyaku-update.apk")
		err := u.download(ctx, r, dest, func(done, total int64) { post(func() { a.progress.Set(transfer{done, total}) }) })
		if err == nil && ctx.Err() == nil {
			err = apkinstaller.Install(ctx, dest)
		}
		post(func() {
			a.update.Set(updateState{release: r})
			if err != nil {
				a.notify(localizeErrorText(err, a.peekLocale()))
			} else {
				a.notify(a.tp().installerOpened)
			}
		})
	})
}

func (a *app) settingsView() {
	m := a.t()
	group(m.instance)
	row := func(label string, value func() string) ui.Element {
		r := ui.Row().Style(between, s.Height(54), s.Gap(12)).Children(func() {
			text(label, 14.5, gray).Style(s.NoShrink(true))
			ui.Text(value).Style(mono(), s.FontSize(12.5), s.TextColor(ink), s.MaxLines(1))
		})
		divider()
		return r
	}
	row(m.server, func() string { _, host, _ := strings.Cut(a.cfg.Server, "://"); return host })
	row(m.account, func() string { return a.user.Get() })
	row(m.targetLanguage, func() string { return a.lang.Get() + "  ›" }).Key("st-lang-row").Role(ui.RoleButton).Label(m.targetLanguage).OnClick(a.openLanguages)
	row(m.appLanguage, func() string { return a.t().languageName(a.uiLang.Get()) + "  ›" }).Key("st-uilang-row").Role(ui.RoleButton).Label(m.appLanguage).OnClick(func() { a.uiLanguageSheet.Set(true) })
	group(m.version)
	ui.Row().Style(between, s.Padding(20, 0, 18, 0)).Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(12)).Children(func() {
			ui.Image(logoMark).Style(s.Width(52), s.Height(52), s.Radius(15), s.NoShrink(true))
			ui.Column().Style(s.Gap(4)).Children(func() {
				meta(m.installed, 10, muted)
				meta("v"+Version, 30, ink)
			})
		})
		ui.DynamicOn(a.update.Get, func(st updateState) {
			label := m.check
			if st.checking {
				label = m.checking
			} else if st.current {
				label = m.current
			}
			chip("b-check", label, a.checkUpdate).Disabled(st.checking || st.downloading)
		})
	})
	divider()
	ui.DynamicOn(a.update.Get, func(st updateState) {
		r := st.release
		if r == nil {
			return
		}
		spacer(16)
		ui.Column().Key("upd").Style(s.Width(s.Fill), s.Padding(18), s.Radius(20), s.BorderWidth(1), s.BorderColor(s.Hex("#dcdcdc")), s.Gap(9)).Children(func() {
			ui.Row().Style(between).Children(func() {
				text(r.Tag, 15, ink).Style(s.FontWeight(s.Semibold))
				meta(r.Published.Format(time.DateOnly), 10.5, muted)
			})
			for _, note := range r.notes() {
				text("—  "+note, 13, gray).Style(s.Width(s.Fill), s.LineHeight(1.5))
			}
			label := m.download
			if st.downloading {
				label = m.downloading
				ui.Box().Style(s.Width(s.Fill), s.Height(2), s.Background(rule)).Children(func() {
					ui.Box().Style(s.Height(2), s.Background(ink), s.Dynamic(func() s.Attr { return s.Width(s.Percent(a.progress.Get().pct())) }))
				})
				ui.Row().Style(between, mono(), s.TextColor(muted), s.FontSize(10)).Children(func() {
					ui.Text(func() string {
						p := a.progress.Get()
						return fmt.Sprintf("%.1f / %.1f MB", float64(p.done)/1048576, float64(max(0, p.total))/1048576)
					})
					ui.Text(func() string { return fmt.Sprintf("%.0f%%", a.progress.Get().pct()) })
				})
			}
			ui.DynamicOn(func() bool { return st.downloading && a.progress.Get().pct() == 100 }, func(installing bool) {
				title := label
				if installing {
					title = m.installing
				}
				pill("b-dl", title, 48, ink, white, func() { a.download(r) }).Style(s.Width(s.Fill)).Disabled(st.downloading)
			})
		})
	})
	spacer(22)
	button("b-logout", m.signOut, func() { a.logout("") }, s.Height(44), s.AlignSelf(s.Start)).Children(func() {
		text(m.signOut, 14, gray).Style(s.Underline(true), s.UnderlineOffset(4))
	})
}
