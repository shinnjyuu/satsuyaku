package main

import (
	"runtime"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/mobile"
)

var (
	black   = s.Hex("#000000")
	ink     = s.Hex("#0c0c0c")
	gray    = s.Hex("#575757")
	muted   = s.Hex("#8a8a8a")
	light   = s.Hex("#b4b4b4")
	rule    = s.Hex("#ededed")
	pale    = s.Hex("#f6f6f6")
	white   = s.Hex("#ffffff")
	fill    = s.Of(s.Width(s.Fill), s.Height(s.Fill))
	cover   = s.Of(s.Position(s.Absolute), s.Insets(0))
	center  = s.Of(s.Align(s.Center), s.Justify(s.Center))
	between = s.Of(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween))
	glass   = s.Of(s.Background(s.RGBA(18, 18, 18, .55)), s.BorderWidth(1), s.BorderColor(s.RGBA(255, 255, 255, .16)), s.Radius(999))
	slide   = ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 360 * time.Millisecond, Ease: ui.EaseOut}, Pose: true})
)

func mono() s.Attr {
	family := "monospace"
	switch runtime.GOOS {
	case "windows":
		family = "Consolas"
	case "darwin", "ios":
		family = "Menlo"
	}
	return s.Font(family)
}

func text(v string, size float32, color s.Color) ui.Element {
	return ui.Text(v).Style(s.FontSize(size), s.TextColor(color))
}

func meta(v string, size float32, color s.Color) ui.Element {
	return text(v, size, color).Style(mono())
}

func spacer(h float32) { ui.Box().Style(s.Height(h), s.NoShrink(true)) }
func divider()         { ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(rule), s.NoShrink(true)) }
func button(key, label string, fn func(), attrs ...s.Attr) ui.Element {
	b := ui.Box().Key(key).Label(label).Role(ui.RoleButton).Focusable().OnClick(fn).
		Style(center, s.Radius(999), s.Pressed(s.Opacity(.72), s.Scale(.97)), s.Disabled(s.Opacity(.4))).Style(attrs...)
	return b
}

func pill(key, title string, h float32, bg, fg s.Color, fn func()) ui.Element {
	b := button(key, title, fn, s.Height(h), s.Background(bg), s.Padding(0, 16))
	b.Children(func() { text(title, 14, fg).Style(s.FontWeight(s.Medium), s.MaxLines(1)) })
	return mobile.Ink(b)
}

func handle() { ui.Box().Style(s.Width(36), s.Height(4), s.Background(s.Hex("#d6d6d6")), s.Radius(2)) }
func card() ui.Element {
	return ui.Column().Style(s.Position(s.Absolute), s.Left(8), s.Right(8), s.Bottom(8), s.MaxHeight(s.Percent(96)),
		s.Background(white), s.Radius(34), s.Padding(0, 22, 22, 22), s.Overflow(s.Clip), s.Enter(s.TranslatePercent(0, 105)), slide)
}

func (a *app) view() {
	a.c = ui.Current()
	ui.OnCleanup(func() { a.cancel() })
	if a.page.Peek() == live {
		a.checkSession()
	}
	if mygo.App.IsReady() {
		off := mygo.App.OnLocaleChanged(func(string) { a.sysLocale.Set(detectSystemLocale()) })
		ui.OnCleanup(off)
		// An explicit MyGo locale can mask a system change while the app is away.
		ui.OnCleanup(mygo.App.OnActivate(func(bool) { a.sysLocale.Set(detectSystemLocale()) }))
		ui.Effect(func() {
			tag := string(a.locale())
			if tag == "zh" {
				tag = "zh-CN"
			}
			if mygo.App.IsReady() {
				mygo.App.SetLocale(tag)
			}
		})
	}
	ui.DynamicOn(a.locale, func(locale) {
		ui.DynamicOn(a.page.Get, func(page screen) {
			bright := page == settings || page == history
			if bright {
				theme := ui.LightTheme()
				theme.Focus = ink
				theme.DisableAutoDimming = true
				a.c.SetTheme(theme)
				if a.win != nil {
					mygo.SystemBars.SetStyle(mygo.BarStyleDark)
				}
			} else {
				theme := ui.DarkTheme()
				theme.Background = black
				theme.Focus = white
				theme.DisableAutoDimming = true
				a.c.SetTheme(theme)
				if a.win != nil {
					mygo.SystemBars.SetStyle(mygo.BarStyleLight)
				}
			}
			switch page {
			case login:
				a.loginView()
			case settings, history:
				a.panel(page)
			default:
				a.cameraView(page)
			}
		})
		ui.Show(a.language, a.languages)
		ui.Show(a.uiLanguageSheet, a.uiLanguages)
	})
	ui.Show(func() bool { return a.toast.Get() != "" }, func() {
		ui.Row().Style(s.Position(s.Absolute), s.Left(12), s.Right(12), s.Bottom(106), center).Children(func() {
			ui.Text(a.toast).Style(s.Background(s.RGBA(20, 20, 20, .94)), s.TextColor(white), s.FontSize(13), s.Padding(11, 18), s.Radius(24), s.MaxLines(2))
		})
	})
}

func (a *app) loginView() {
	m := a.t()
	size, safe := a.c.Size(), a.c.SafeArea()
	ui.ScrollView().Scrollbars(false).Key("v-login").Style(fill, s.Background(black)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Padding(0, 32), s.MinHeight(func() float32 {
			in := safe.Get()
			return max(540, size.Get().Height-in.Top-in.Bottom)
		})).Children(func() {
			ui.Row().Style(s.Gap(16), s.Align(s.Start), s.Padding(func() s.Edges { return s.Pad(max(40, min(150, size.Get().Height-660)), 0, 0, 0) })).Children(func() {
				ui.Column().Children(func() {
					for _, v := range []string{"撮", "訳"} {
						text(v, 56, white).Style(s.FontWeight(s.Bold), s.Height(65))
					}
				})
				ui.Column().Style(s.Padding(8, 0), s.Gap(6)).Children(func() {
					for _, v := range []string{"SATSUYAKU", "v" + Version} {
						meta(v, 11, muted)
					}
				})
			})
			ui.Box().Style(s.Grow(1))
			field := func(key, heading, label string, value *ui.Signal[string]) {
				ui.Column().Style(s.Height(70), s.Padding(13, 0, 7, 0), s.Gap(5), s.BorderWidth(0, 0, 1, 0), s.BorderColor(s.Hex("#333333")), s.FocusWithin(s.BorderColor(white))).Children(func() {
					meta(heading, 10, muted).Style(s.LetterSpacing(1.4))
					f := ui.TextInputBase(value).ReadOnly(a.connecting)
					if key == "lg-server" {
						f.Keyboard(ui.KeyboardURL)
					}
					if key == "lg-pass" {
						f.Password(true).OnSubmit(a.connect)
					}
					f.Key(key).Label(label).Style(s.Height(30), s.Width(s.Fill), s.FontSize(16), s.TextColor(white))
				})
			}
			field("lg-server", m.serverHeading, m.serverURL, a.server)
			field("lg-user", m.userHeading, m.username, a.user)
			field("lg-pass", m.passwordHeading, m.password, a.password)
			ui.Text(a.message).Style(s.Height(44), s.Padding(12, 0, 0, 0), s.FontSize(12), s.TextColor(s.Hex("#bdbdbd")), s.MaxLines(2))
			button("lg-btn", m.connect, a.connect, s.Width(s.Fill), s.Height(54), s.Background(white)).Disabled(a.connecting).Children(func() {
				ui.Text(func() string {
					if a.connecting.Get() {
						return m.connecting
					}
					return m.connect
				}).Style(s.TextColor(black), s.FontSize(15), s.FontWeight(s.Medium))
			})
			spacer(56)
		})
	})
}

func (a *app) openLanguages() { a.custom.Set(""); a.language.Set(true) }
func (a *app) choose(lang string) {
	lang = strings.TrimSpace(lang)
	if lang == "" || utf8.RuneCountInString(lang) > 64 {
		a.notify(a.tp().invalidLanguage)
		return
	}
	a.cfg.Lang = lang
	a.lang.Set(lang)
	a.language.Set(false)
	if a.save() {
		a.notify(a.tp().target + " · " + lang)
	}
}

var targetLanguagePresets = [][2]string{
	{"简体中文", "ZH"}, {"繁體中文", "TW"}, {"English", "EN"}, {"日本語", "JA"},
	{"한국어", "KO"}, {"Français", "FR"}, {"Deutsch", "DE"}, {"Español", "ES"},
	{"Italiano", "IT"}, {"Português", "PT"}, {"Русский", "RU"}, {"Tiếng Việt", "VI"},
	{"ไทย", "TH"}, {"Bahasa Indonesia", "ID"},
}

func (a *app) languages() {
	m := a.t()
	closeSheet := func() { a.language.Set(false) }
	ui.Box().Key("scrim").Style(cover, s.Background(s.RGBA(0, 0, 0, .42))).OnClick(closeSheet)
	ui.Shortcut(0, ui.KeyEscape, closeSheet)
	card().Key("lsheet").Role(ui.RoleDialog).Label(m.translateTo).OnClick(func() {}).Children(func() {
		button("lc-close", m.close, closeSheet, s.Height(32), s.Width(s.Fill)).Children(handle)
		text(m.translateTo, 18, ink).Style(s.FontWeight(s.Semibold))
		spacer(16)
		options := make([][2]string, 1, len(targetLanguagePresets)+1)
		options[0] = [2]string{a.cfg.Lang, "CUSTOM"}
		for _, v := range targetLanguagePresets {
			if v[0] == a.cfg.Lang {
				options[0] = v
			} else {
				options = append(options, v)
			}
		}
		ui.ScrollView().Scrollbars(false).Style(s.Width(s.Fill), s.MaxHeight(min(312, float32(len(options)*52)))).Children(func() {
			ui.Column().Children(func() {
				for _, v := range options {
					languageRow("lang-"+v[1], v[1], v[0], v[0] == a.cfg.Lang, func() { a.choose(v[0]) })
				}
			})
		})
		spacer(14)
		apply := func() { a.choose(a.custom.Peek()) }
		ui.Row().Style(s.Gap(10), s.Height(46), s.NoShrink(true)).Children(func() {
			ui.TextInputBase(a.custom).Placeholder(m.placeholder).OnSubmit(apply).Key("lc-in").Label(m.other).Style(s.Height(46), s.Grow(1), s.Width(0), s.Padding(0, 14), s.Radius(999), s.Background(pale), s.TextColor(ink), s.FontSize(14))
			pill("lc-ok", m.apply, 46, ink, white, apply)
		})
	})
}

func languageRow(key, code, name string, active bool, selectLanguage func()) {
	ui.Row().Key(key).Label(name).Role(ui.RoleButton).Focusable().OnClick(selectLanguage).Style(s.Height(52), s.Align(s.Center), s.Gap(12), s.BorderWidth(0, 0, 1, 0), s.BorderColor(rule), s.Pressed(s.Background(pale))).Children(func() {
		meta(code, 11, muted).Style(s.Width(46))
		text(name, 16, ink).Style(s.Grow(1), s.MaxLines(1))
		if active {
			icon("check", ink)
		}
	})
}

func (a *app) uiLanguages() {
	m := a.t()
	closeSheet := func() { a.uiLanguageSheet.Set(false) }
	ui.Box().Key("ui-scrim").Style(cover, s.Background(s.RGBA(0, 0, 0, .42))).OnClick(closeSheet)
	ui.Shortcut(0, ui.KeyEscape, closeSheet)
	card().Key("uisheet").Role(ui.RoleDialog).Label(m.appLanguage).OnClick(func() {}).Children(func() {
		ui.Box().Style(s.Height(32), s.Width(s.Fill), center).Children(handle)
		text(m.appLanguage, 18, ink).Style(s.FontWeight(s.Semibold))
		spacer(16)
		for _, val := range []string{"", "zh", "en", "ja"} {
			key := val
			if key == "" {
				key = "auto"
			}
			languageRow("uilang-"+key, strings.ToUpper(key), m.languageName(val), a.uiLang.Get() == val, func() {
				a.cfg.UILang = val
				a.uiLang.Set(val)
				saved := a.save()
				closeSheet()
				if saved {
					next := a.tp()
					a.notify(next.appLanguageToast + next.languageName(val))
				}
			})
		}
	})
}
