package main

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"log"
	"runtime"
	"strings"
	"time"

	"github.com/egoist/mygo"
	_ "github.com/egoist/mygo/plugins/automation"
	"github.com/egoist/mygo/plugins/preferences"
	"github.com/egoist/mygo/ui"
)

var Version = "0.4.0"

const defaultURL = "https://satsuyaku.shenshou.site"
const mobileOS = runtime.GOOS == "android" || runtime.GOOS == "ios"

type config struct {
	Server string `json:"server_url"`
	User   string `json:"username"`
	Lang   string `json:"target_lang"`
	UILang string `json:"ui_lang,omitempty"`
	Token  string `json:"token,omitempty"`
	Secure bool   `json:"secure,omitempty"`
}

// Bind a protected token to its instance even if saving preferences fails.
func (cfg config) secretKey() string {
	return fmt.Sprintf("token-%x", sha256.Sum256([]byte(cfg.Server)))
}

func loadConfig() config {
	var cfg config
	preferences.Get("session", &cfg)
	cfg.UILang = normalizeUILang(cfg.UILang)
	if mobileOS && cfg.Token != "" {
		// Migrate legacy preferences, also scrubbing them if the key store fails.
		if err := saveConfig(cfg); err != nil {
			log.Print("无法迁移本地设置")
		}
	} else if mobileOS && cfg.Secure {
		b, err := mygo.Secrets.Get(cfg.secretKey())
		if err == nil {
			cfg.Token = string(b)
		}
	}
	return cfg
}

type tokenStore interface {
	Set(string, []byte, ...mygo.SecretOptions) error
	Delete(string) error
}

// Only the copy destined for JSON is stripped. A failed secure write leaves
// the running session usable, and a failed delete cannot restore it on boot.
func mobilePreferences(cfg config, secrets tokenStore) config {
	cfg.Secure = false
	if cfg.Token == "" {
		_ = secrets.Delete(cfg.secretKey())
	} else {
		cfg.Secure = secrets.Set(cfg.secretKey(), []byte(cfg.Token)) == nil
	}
	cfg.Token = ""
	return cfg
}

func saveConfig(cfg config) error {
	cfg.UILang = normalizeUILang(cfg.UILang)
	if mobileOS {
		cfg = mobilePreferences(cfg, mygo.Secrets)
	}
	return preferences.Set("session", cfg)
}

type screen string

const (
	login    screen = "login"
	live     screen = "live"
	frozen   screen = "frozen"
	loading  screen = "loading"
	result   screen = "result"
	history  screen = "history"
	settings screen = "settings"
)

type app struct {
	win                              *mygo.Window
	c                                *ui.Context
	ctx                              context.Context
	cancel                           context.CancelFunc
	launch                           func(func())
	persist                          func(config) error
	cfg                              config
	page                             *ui.Signal[screen]
	server, user, password           *ui.Signal[string]
	lang, custom                     *ui.Signal[string]
	uiLang                           *ui.Signal[string]
	sysLocale                        *ui.Signal[locale]
	uiLanguageSheet                  *ui.Signal[bool]
	message, toast                   *ui.Signal[string]
	connecting, language, busy, zoom *ui.Signal[bool]
	hwZoom                           *ui.Signal[bool]
	hideToast                        func()
	photo                            *photo
	flash                            time.Time
	viewport                         *ui.Signal[photoView]
	lines                            []stroke
	contours                         []contour
	baseFitWidth                     float32
	count                            *ui.Signal[int]
	answer                           translation
	problem                          error
	updates                          updater
	update                           *ui.Signal[updateState]
	progress                         *ui.Signal[transfer]
}

func newApp(cfg config) *app {
	first := login
	if cfg.Server != "" && cfg.Token != "" {
		first = live
	} else {
		cfg.Token = ""
	}
	if cfg.Server == "" {
		cfg.Server = defaultURL
	}
	cfg.UILang = normalizeUILang(cfg.UILang)
	system := detectSystemLocale()
	if cfg.Lang == "" {
		cfg.Lang = languageNames[effectiveLocale(cfg.UILang, system)]
	}
	ctx, cancel := context.WithCancel(context.Background())
	return &app{
		cfg: cfg, ctx: ctx, cancel: cancel,
		launch:          func(f func()) { go f() },
		page:            ui.NewSignal(first),
		server:          ui.NewSignal(cfg.Server),
		user:            ui.NewSignal(cfg.User),
		password:        ui.NewSignal(""),
		lang:            ui.NewSignal(cfg.Lang),
		uiLang:          ui.NewSignal(cfg.UILang),
		sysLocale:       ui.NewSignal(system),
		uiLanguageSheet: ui.NewSignal(false),
		custom:          ui.NewSignal(""),
		message:         ui.NewSignal(""),
		toast:           ui.NewSignal(""),
		connecting:      ui.NewSignal(false),
		language:        ui.NewSignal(false),
		busy:            ui.NewSignal(false),
		zoom:            ui.NewSignal(false),
		hwZoom:          ui.NewSignal(false),
		viewport:        ui.NewSignal(photoView{scale: 1}),
		count:           ui.NewSignal(0),
		updates:         githubUpdater(),
		update:          ui.NewSignal(updateState{}),
		progress:        ui.NewSignal(transfer{}),
	}
}

func (a *app) save() bool {
	if a.persist != nil && a.persist(a.cfg) != nil {
		a.notify(a.tp().saveFailed)
		return false
	}
	return true
}

func (a *app) notify(msg string) {
	if a.hideToast != nil {
		a.hideToast()
	}
	a.toast.Set(msg)
	a.hideToast = a.c.After(1800*time.Millisecond, func() { a.toast.Set("") })
}

func (a *app) copy(text, notice string) {
	if a.win != nil {
		mygo.Clipboard.WriteText(text)
	} else {
		a.c.WriteClipboard(text)
	}
	a.notify(notice)
}

// Workers receive immutable connection details and post only into the session
// that started them. In particular a late /me cannot log out a new account.
type postFunc func(func())

func (a *app) work(fn func(context.Context, api, postFunc)) {
	ctx, c, client := a.ctx, a.c, api{a.cfg.Server, a.cfg.Token}
	a.launch(func() {
		fn(ctx, client, func(f func()) {
			c.Post(func() {
				if ctx.Err() == nil {
					f()
				}
			})
		})
	})
}

func (a *app) connect() {
	if a.connecting.Peek() {
		return
	}
	url, err := serverURL(a.server.Peek())
	name, pw := strings.TrimSpace(a.user.Peek()), a.password.Peek()
	if err != nil {
		a.message.Set(localizeErrorText(err, a.peekLocale()))
		return
	}
	if name == "" || pw == "" {
		a.message.Set(a.tp().missingCredentials)
		return
	}
	a.message.Set("")
	a.connecting.Set(true)
	a.work(func(ctx context.Context, _ api, post postFunc) {
		token, who, err := (api{server: url}).login(ctx, name, pw)
		post(func() {
			a.connecting.Set(false)
			if err != nil {
				a.message.Set(localizeErrorText(err, a.peekLocale()))
				return
			}
			if who.Username != "" {
				name = who.Username
			}
			a.cfg.Server, a.cfg.User, a.cfg.Token = url, name, token
			a.server.Set(url)
			a.user.Set(name)
			a.password.Set("")
			a.retake()
			a.save()
		})
	})
}

func (a *app) checkSession() {
	a.work(func(ctx context.Context, c api, post postFunc) {
		who, err := c.me(ctx)
		post(func() {
			if err != nil {
				a.expired(err)
				return
			}
			if who.Username != "" && who.Username != a.cfg.User {
				a.cfg.User = who.Username
				a.user.Set(who.Username)
				a.save()
			}
		})
	})
}

func (a *app) expired(err error) bool {
	var e *apiError
	if !errors.As(err, &e) || e.Status != 401 {
		return false
	}
	a.cfg.Token = ""
	msg := a.tp().expired
	if e.Code == "USER_DELETED" {
		msg = a.tp().accountDeleted
	}
	a.logout(msg)
	return true
}

func (a *app) logout(msg string) {
	a.cancel()
	a.ctx, a.cancel = context.WithCancel(context.Background())
	a.cfg.Token = ""
	a.cfg.Secure = false
	a.password.Set("")
	a.uiLanguageSheet.Set(false)
	a.language.Set(false)
	a.message.Set(msg)
	a.busy.Set(false)
	a.update.Set(updateState{})
	a.resetPhoto()
	a.page.Set(login)
	a.toast.Set("")
	if a.save() && msg == "" {
		a.notify(a.tp().signedOut)
	}
}

func main() {
	mygo.App.WhenReady(func() {
		mygo.App.SetLanguages("zh-CN", "en", "ja")
		cleanUpdates(updateDir())
		a := newApp(loadConfig())
		a.persist = saveConfig
		a.win = mygo.NewWindow(mygo.WindowOptions{Title: "撮訳", Width: 390, Height: 844, BackgroundColor: "#000000", Content: ui.View(a.view)})
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
