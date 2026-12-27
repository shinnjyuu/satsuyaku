package main

import (
	"errors"
	"os"
	"strings"

	"github.com/egoist/mygo"
)

type locale string

const (
	localeZH locale = "zh"
	localeEN locale = "en"
	localeJA locale = "ja"
)

var languageNames = map[locale]string{localeZH: "简体中文", localeEN: "English", localeJA: "日本語"}

func normalizeUILang(choice string) string {
	if _, ok := languageNames[locale(choice)]; ok {
		return choice
	}
	return ""
}

func languageTag(tag string) locale {
	tag = strings.ToLower(tag)
	for _, l := range []locale{localeZH, localeEN, localeJA} {
		if strings.HasPrefix(tag, string(l)) {
			return l
		}
	}
	return ""
}

func resolveLocale(choice string, preferred []string) locale {
	if val := normalizeUILang(choice); val != "" {
		return locale(val)
	}
	for _, tag := range preferred {
		if l := languageTag(tag); l != "" {
			return l
		}
	}
	if len(preferred) > 0 {
		return localeEN
	}
	return localeZH
}

func detectSystemLocale() locale {
	if l := languageTag(os.Getenv("SATSUYAKU_LOCALE")); l != "" {
		return l
	}
	if mygo.App.IsReady() {
		return resolveLocale("", mygo.App.PreferredLanguages())
	}
	return localeZH
}

func effectiveLocale(choice string, system locale) locale {
	if choice != "" {
		return locale(choice)
	}
	return system
}

func (a *app) locale() locale     { return effectiveLocale(a.uiLang.Get(), a.sysLocale.Get()) }
func (a *app) peekLocale() locale { return effectiveLocale(a.uiLang.Peek(), a.sysLocale.Peek()) }
func (a *app) t() msgCatalog      { return catalogs[a.locale()] }
func (a *app) tp() msgCatalog     { return catalogs[a.peekLocale()] }

func (m msgCatalog) languageName(choice string) string {
	if choice == "" {
		return m.system
	}
	return languageNames[locale(choice)]
}

type msgCatalog struct {
	serverURL          string
	username           string
	password           string
	serverHeading      string
	userHeading        string
	passwordHeading    string
	connect            string
	connecting         string
	missingCredentials string
	expired            string
	accountDeleted     string
	signedOut          string
	saveFailed         string
	preview            string
	history            string
	target             string
	settings           string
	album              string
	shutter            string
	zoom               string
	undo               string
	clear              string
	togglePreview      string
	copy               string
	back               string
	close              string
	unavailable        string
	retry              string
	choosePhoto        string
	images             string
	readFailed         string
	retake             string
	reset              string
	hint               string
	auto               string
	more               string
	again              string
	next               string
	copied             string
	sourceCopied       string
	translateTo        string
	placeholder        string
	other              string
	apply              string
	invalidLanguage    string
	records            string
	loading            string
	loadFailed         string
	count              string
	empty              string
	emptyHistory       string
	today              string
	yesterday          string
	copySource         string
	copyTranslation    string
	delete             string
	confirm            string
	deleted            string
	instance           string
	server             string
	account            string
	targetLanguage     string
	appLanguage        string
	appLanguageToast   string
	system             string
	version            string
	installed          string
	check              string
	checking           string
	current            string
	latest             string
	checkFailed        string
	download           string
	downloading        string
	installing         string
	installerOpened    string
	signOut            string
	translateFailed    string
}

var catalogs = map[locale]msgCatalog{
	localeZH: {
		serverURL:          "服务器地址",
		username:           "用户名",
		password:           "密码",
		serverHeading:      "SERVER",
		userHeading:        "USERNAME",
		passwordHeading:    "PASSWORD",
		connect:            "连接",
		connecting:         "连接中…",
		missingCredentials: "请填写用户名和密码",
		expired:            "登录已过期，请重新连接",
		accountDeleted:     "该账号已被管理员删除",
		signedOut:          "已退出登录",
		saveFailed:         "无法保存本地设置",
		preview:            "相机预览",
		history:            "历史",
		target:             "目标语言",
		settings:           "设置",
		album:              "相册",
		shutter:            "快门",
		zoom:               "变焦",
		undo:               "撤销",
		clear:              "清空",
		togglePreview:      "切换预览",
		copy:               "复制",
		back:               "返回",
		close:              "关闭",
		unavailable:        "无法访问相机，请检查相机权限或从相册选图",
		retry:              "重试",
		choosePhoto:        "选择图片",
		images:             "图片",
		readFailed:         "读取照片失败 · ",
		retake:             "重拍",
		reset:              "复位",
		hint:               "圈出或涂抹要翻译的文字",
		auto:               "自动识别 → ",
		more:               "继续圈选",
		again:              "重新圈选",
		next:               "拍下一张",
		copied:             "译文已复制",
		sourceCopied:       "原文已复制",
		translateTo:        "翻译为",
		placeholder:        "其他语言，如 Français",
		other:              "其他语言",
		apply:              "使用",
		invalidLanguage:    "请输入 1 至 64 个字符的语言名称",
		records:            "记录",
		loading:            "加载中…",
		loadFailed:         "获取记录失败",
		count:              "共 %d 条",
		empty:              "空",
		emptyHistory:       "还没有翻译记录",
		today:              "TODAY · 今天",
		yesterday:          "YESTERDAY · 昨天",
		copySource:         "复制原文",
		copyTranslation:    "复制译文",
		delete:             "删除",
		confirm:            "确认删除",
		deleted:            "已删除 1 条记录",
		instance:           "INSTANCE",
		server:             "服务器",
		account:            "账号",
		targetLanguage:     "目标语言",
		appLanguage:        "界面语言",
		appLanguageToast:   "界面语言 · ",
		system:             "跟随系统",
		version:            "VERSION",
		installed:          "INSTALLED",
		check:              "检查更新",
		checking:           "检查中…",
		current:            "已是最新",
		latest:             "当前已是最新版本",
		checkFailed:        "检查更新失败 · ",
		download:           "下载并安装",
		downloading:        "下载中…",
		installing:         "正在安装…",
		installerOpened:    "已打开系统安装程序",
		signOut:            "退出登录",
		translateFailed:    "翻译服务调用失败",
	},
	localeEN: {
		serverURL:          "Server URL",
		username:           "Username",
		password:           "Password",
		serverHeading:      "SERVER",
		userHeading:        "USERNAME",
		passwordHeading:    "PASSWORD",
		connect:            "Connect",
		connecting:         "Connecting…",
		missingCredentials: "Enter username and password",
		expired:            "Session expired, please reconnect",
		accountDeleted:     "This account was deleted by an administrator",
		signedOut:          "Signed out",
		saveFailed:         "Could not save local settings",
		preview:            "Camera preview",
		history:            "History",
		target:             "Target language",
		settings:           "Settings",
		album:              "Album",
		shutter:            "Shutter",
		zoom:               "Zoom",
		undo:               "Undo",
		clear:              "Clear",
		togglePreview:      "Toggle preview",
		copy:               "Copy",
		back:               "Back",
		close:              "Close",
		unavailable:        "Camera unavailable. Check camera permission or pick from album.",
		retry:              "Retry",
		choosePhoto:        "Choose photo",
		images:             "Images",
		readFailed:         "Failed to load photo · ",
		retake:             "Retake",
		reset:              "Reset",
		hint:               "Circle or brush text to translate",
		auto:               "Auto → ",
		more:               "Select More",
		again:              "Try Again",
		next:               "New Photo",
		copied:             "Translation copied",
		sourceCopied:       "Source copied",
		translateTo:        "Translate to",
		placeholder:        "Other language, e.g. العربية",
		other:              "Other language",
		apply:              "Apply",
		invalidLanguage:    "Enter a language name (1–64 characters)",
		records:            "History",
		loading:            "Loading…",
		loadFailed:         "Failed to load history",
		count:              "%d items",
		empty:              "—",
		emptyHistory:       "No translations yet",
		today:              "TODAY",
		yesterday:          "YESTERDAY",
		copySource:         "Copy Source",
		copyTranslation:    "Copy Translation",
		delete:             "Delete",
		confirm:            "Confirm",
		deleted:            "Deleted 1 item",
		instance:           "INSTANCE",
		server:             "Server",
		account:            "Account",
		targetLanguage:     "Target Language",
		appLanguage:        "App Language",
		appLanguageToast:   "App language · ",
		system:             "System",
		version:            "VERSION",
		installed:          "INSTALLED",
		check:              "Check Update",
		checking:           "Checking…",
		current:            "Up to Date",
		latest:             "You're on the latest version",
		checkFailed:        "Update check failed · ",
		download:           "Download & Install",
		downloading:        "Downloading…",
		installing:         "Installing…",
		installerOpened:    "Opened system installer",
		signOut:            "Sign Out",
		translateFailed:    "Translation service failed",
	},
	localeJA: {
		serverURL:          "サーバー URL",
		username:           "ユーザー名",
		password:           "パスワード",
		serverHeading:      "SERVER",
		userHeading:        "USERNAME",
		passwordHeading:    "PASSWORD",
		connect:            "接続",
		connecting:         "接続中…",
		missingCredentials: "ユーザー名とパスワードを入力してください",
		expired:            "セッションの有効期限が切れました。再接続してください",
		accountDeleted:     "このアカウントは管理者に削除されました",
		signedOut:          "ログアウトしました",
		saveFailed:         "設定を保存できませんでした",
		preview:            "カメラプレビュー",
		history:            "履歴",
		target:             "翻訳先言語",
		settings:           "設定",
		album:              "アルバム",
		shutter:            "シャッター",
		zoom:               "ズーム",
		undo:               "元に戻す",
		clear:              "クリア",
		togglePreview:      "プレビュー切替",
		copy:               "コピー",
		back:               "戻る",
		close:              "閉じる",
		unavailable:        "カメラにアクセスできません。権限を確認するかアルバムから選択してください",
		retry:              "再試行",
		choosePhoto:        "写真を選択",
		images:             "画像",
		readFailed:         "写真の読み込みに失敗 · ",
		retake:             "撮り直す",
		reset:              "リセット",
		hint:               "翻訳したい文字を囲むか塗る",
		auto:               "自動認識 → ",
		more:               "続けて選択",
		again:              "選び直す",
		next:               "次を撮る",
		copied:             "訳文をコピーしました",
		sourceCopied:       "原文をコピーしました",
		translateTo:        "翻訳先",
		placeholder:        "その他の言語（例：粤語）",
		other:              "その他の言語",
		apply:              "適用",
		invalidLanguage:    "1〜64 文字の言語名を入力してください",
		records:            "履歴",
		loading:            "読み込み中…",
		loadFailed:         "履歴の取得に失敗しました",
		count:              "全 %d 件",
		empty:              "空",
		emptyHistory:       "翻訳履歴はまだありません",
		today:              "TODAY · 今日",
		yesterday:          "YESTERDAY · 昨日",
		copySource:         "原文をコピー",
		copyTranslation:    "訳文をコピー",
		delete:             "削除",
		confirm:            "削除を確認",
		deleted:            "1 件削除しました",
		instance:           "INSTANCE",
		server:             "サーバー",
		account:            "アカウント",
		targetLanguage:     "翻訳先言語",
		appLanguage:        "表示言語",
		appLanguageToast:   "表示言語 · ",
		system:             "システム",
		version:            "VERSION",
		installed:          "INSTALLED",
		check:              "更新を確認",
		checking:           "確認中…",
		current:            "最新です",
		latest:             "最新バージョンです",
		checkFailed:        "更新の確認に失敗 · ",
		download:           "ダウンロードしてインストール",
		downloading:        "ダウンロード中…",
		installing:         "インストール中…",
		installerOpened:    "インストーラーを開きました",
		signOut:            "ログアウト",
		translateFailed:    "翻訳サービスの呼び出しに失敗しました",
	},
}

// The wire text remains authoritative for Chinese and unknown codes.
type translatedText struct{ en, ja string }

func (t translatedText) in(loc locale) string {
	if loc == localeJA {
		return t.ja
	}
	return t.en
}

var apiMessages = map[string]translatedText{
	"ROUTE_NOT_FOUND":            {"Endpoint not found", "指定された API が見つかりません"},
	"INTERNAL_ERROR":             {"Internal server error", "サーバー内部エラー"},
	"BAD_JSON":                   {"Invalid JSON request", "リクエストの JSON が無効です"},
	"LOGIN_RATE_LIMITED":         {"Too many sign-in attempts. Try again later.", "ログイン試行回数が多すぎます。しばらくしてからお試しください"},
	"INVALID_ADMIN_CREDENTIALS":  {"Invalid administrator credentials", "管理者のユーザー名またはパスワードが違います"},
	"INVALID_CREDENTIALS":        {"Incorrect username or password", "ユーザー名またはパスワードが違います"},
	"INITIAL_PASSWORD_TOO_SHORT": {"Initial password must be at least 6 characters", "初期パスワードは6文字以上にしてください"},
	"NEW_PASSWORD_TOO_SHORT":     {"New password must be at least 6 characters", "新しいパスワードは6文字以上にしてください"},
	"PASSWORD_TOO_LONG":          {"Password cannot exceed 72 bytes", "パスワードは72バイト以内にしてください"},
	"INVALID_USERNAME":           {"Use 2–32 letters, digits, or _ . - for the username", "ユーザー名には半角英数字または _ . - を2〜32文字使用してください"},
	"USERNAME_EXISTS":            {"Username already exists", "このユーザー名は既に使われています"},
	"USER_NOT_FOUND":             {"User not found", "ユーザーが見つかりません"},
	"RECORD_NOT_FOUND":           {"Translation not found", "翻訳履歴が見つかりません"},
	"PAYLOAD_TOO_LARGE":          {"Request cannot exceed 20 MB", "リクエストは 20 MB 以内にしてください"},
	"TRANSLATE_RATE_LIMITED":     {"Too many translation requests. Try again later.", "翻訳リクエストが多すぎます。しばらくしてからお試しください"},
	"INVALID_IMAGE":              {"Invalid image data", "画像データが無効です"},
	"UNSUPPORTED_IMAGE":          {"Only JPEG, PNG, WebP and GIF images are supported", "JPEG、PNG、WebP、GIF 画像のみ対応しています"},
	"INVALID_TARGET_LANG":        {"Invalid target language", "翻訳先言語が無効です"},
	"API_KEY_UNSET":              {"API key not configured", "API キーが設定されていません"},
	"UPSTREAM_INVALID_KEY":       {"DeepSeek rejected the API key", "DeepSeek が API キーを拒否しました"},
	"NO_TEXT":                    {"No text detected in the selection", "選択範囲に文字が見つかりませんでした"},
	"INVALID_QUERY":              {"Invalid query parameters", "検索条件が無効です"},
}

var apiDetails = map[string]translatedText{
	"NO_TEXT":              {"Try circling the entire line and closing the loop.", "行全体を途切れないように囲んでみてください。"},
	"API_KEY_UNSET":        {"Ask the administrator to set the DeepSeek API key in the web console and try again.", "管理者に Web コンソールで DeepSeek API キーを設定してもらい、もう一度お試しください。"},
	"UPSTREAM_INVALID_KEY": {"Replace the invalid DeepSeek API key in the console.", "コンソールで無効な DeepSeek API キーを変更してください。"},
	"UPSTREAM_BAD_FORMAT":  {"Invalid upstream response format", "上流サービスの応答形式が無効です"},
}

// Local errors and upstream diagnostics have no machine-readable code.
var diagnostics = map[string]translatedText{
	"安装包不存在或为空":                  {"APK is missing or empty", "APK が存在しないか空です"},
	"未授予安装未知应用权限":                {"Permission to install unknown apps was denied", "不明なアプリのインストールが許可されていません"},
	errServerURL.Error():         {"Server URL must start with https://", "サーバー URL は https:// で始めてください"},
	errMissingToken.Error():      {"Server returned no login token", "サーバーからトークンが返されませんでした"},
	errDelete.Error():            {"Could not delete translation", "削除できませんでした"},
	errPhotoSize.Error():         {"Image file exceeds 64 MiB", "画像ファイルが 64 MiB を超えています"},
	errPhotoDimensions.Error():   {"Image dimensions are too large", "画像サイズが大きすぎます"},
	errInvalidDimensions.Error(): {"Invalid image dimensions", "画像サイズが無効です"},
	errAPKSize.Error():           {"APK exceeds 128 MiB", "APK が 128 MiB を超えています"},
	errUpdateHTTPS.Error():       {"Update URL must use HTTPS", "更新 URL には HTTPS が必要です"},
	errUpdateRedirects.Error():   {"Too many update redirects", "更新リクエストのリダイレクトが多すぎます"},
	errReleaseVersion.Error():    {"Invalid release version", "リリースのバージョン番号が無効です"},
	errMissingAPK.Error():        {"No compatible arm64 or universal APK in this release", "新しいバージョンに対応する arm64 または汎用 APK がありません"},
	errMissingChecksum.Error():   {"No valid APK checksum in SHA256SUMS", "SHA256SUMS に有効な APK のチェックサムがありません"},
	errIncompatibleAPK.Error():   {"APK is incompatible with this device", "この端末に対応していない APK です"},
	errIncompleteAPK.Error():     {"Incomplete APK download", "APK のダウンロードが完了していません"},
	errAPKChecksum.Error():       {"APK SHA-256 verification failed", "APK の SHA-256 検証に失敗しました"},
	"仅 Android 支持安装 APK":         {"APK installation requires Android", "APK のインストールは Android のみ対応しています"},
	"无法编码请求":                     {"Could not encode the request", "リクエストをエンコードできませんでした"},
	"上游地址无效":                     {"Invalid upstream URL", "上流サービスの URL が無効です"},
	"无法连接上游服务或请求超时":              {"Could not connect to the upstream service or the request timed out", "上流サービスに接続できないかタイムアウトしました"},
	"读取上游响应失败":                   {"Could not read the upstream response", "上流サービスの応答を読み取れませんでした"},
	"上游响应超过 2 MiB":               {"Upstream response exceeds 2 MiB", "上流サービスの応答が 2 MiB を超えています"},
}

func localizeAPIError(err error, loc locale) *apiError {
	if err == nil {
		return nil
	}
	var original *apiError
	m := catalogs[loc]
	if !errors.As(err, &original) {
		return &apiError{Message: m.translateFailed, Detail: localizeErrorText(err, loc)}
	}
	e := *original
	if loc == localeZH {
		return &e
	}
	switch e.Code {
	case "USER_DELETED":
		e.Message = m.accountDeleted
	case "UNAUTHORIZED":
		e.Message = m.expired
	case "UPSTREAM_FAILED", "UPSTREAM_BAD_FORMAT":
		e.Message = m.translateFailed
	default:
		if text, ok := apiMessages[e.Code]; ok {
			e.Message = text.in(loc)
		}
	}
	if text, ok := apiDetails[e.Code]; ok {
		e.Detail = text.in(loc)
	} else if text, ok := diagnostics[e.Detail]; ok && e.Code == "UPSTREAM_FAILED" {
		e.Detail = text.in(loc)
	}
	return &e
}

func localizeErrorText(err error, loc locale) string {
	if err == nil {
		return ""
	}
	var e *apiError
	if errors.As(err, &e) {
		return localizeAPIError(e, loc).Message
	}
	if loc != localeZH {
		for cause := err; cause != nil; cause = errors.Unwrap(cause) {
			message := cause.Error()
			if native, ok := cause.(*mygo.NativeError); ok {
				message = native.Message
			}
			if text, ok := diagnostics[message]; ok {
				return text.in(loc)
			}
		}
	}
	return err.Error()
}
