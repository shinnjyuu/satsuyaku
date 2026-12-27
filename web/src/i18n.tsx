import { createContext, useContext, useState, type ReactNode } from 'react'

export type Locale = 'zh' | 'en' | 'ja'

const zh = {
  nav: {
    aria: '主导航',
    language: '界面语言',
    home: '主页',
    login: '登录',
    console: '控制台',
    logout: '退出',
  },
  home: {
    online: '实例在线',
    version: '实例在线 · v',
    offline: '实例暂不可用',
    hero: ['拍下，', '圈出，', '即译。'],
    lede: '随身的取景翻译。打开即是取景器，指尖圈出或涂抹文字，译文随即呈现。',
    cta: '下载 Android 版',
    endpoint: '实例地址',
    copy: '复制',
    copied: '已复制',
    manual: '请手动复制',
    steps: [
      ['开屏即拍', '打开即是取景器，没有跳转，也无需二次确认。'],
      ['圈涂即译', '在照片上随手一圈或一涂，任意语言都能识别。'],
      ['私有可控', '部署在自己的服务器上，应用内一键更新。'],
    ],
  },
  demo: {
    aria: '取景、圈选、译文演示',
    target: '简体中文',
    hint: '圈出或涂抹要翻译的文字',
    retake: '重拍',
    meta: '自动识别 → 简体中文',
    destination: '炙烤鲷鱼刺身 · 980 日元',
    more: '继续圈选',
    next: '拍下一张',
    stages: ['取景', '圈选', '译文'],
  },
  admin: {
    login: '管理员登录',
    username: '用户名',
    password: '密码',
    enter: '进入控制台',
    running: '运行中',
    retry: '重试',
    version: '版本',
    users: '用户',
    translations: '翻译次数',
    cancel: '取消',
    failed: '请求失败，请重试',
  },
  ds: {
    configured: '已配置',
    apiKey: 'API Key',
    status: {
      200: '成功', 400: '请求无效', 401: '未授权', 402: '需要付款', 403: '禁止访问',
      404: '未找到', 429: '请求过于频繁', 500: '服务器内部错误', 502: '网关错误',
      503: '服务不可用', 504: '网关超时',
    } as Record<number, string>,
    unconfigured: '未配置',
    model: '模型',
    locked: '已锁定',
    save: '保存',
    toggle: '显示/隐藏',
    replace: '更换',
    test: '测试连通',
    unset: '未设置',
    setKey: '填写 Key',
    saved: '已保存',
    testing: '测试中…',
    failed: '连接失败',
    ready: '可用',
  },
  users: {
    title: '用户',
    add: '新增用户',
    new: '新增',
    username: '用户名',
    createdAt: '创建于',
    actions: '操作',
    reset: '重置密码',
    remove: '删除',
    confirmDelete: '确认删除',
    newFor: (u: string) => `为 ${u} 设置新密码`,
    newPassword: '新密码（≥ 6 位）',
    initialPassword: '初始密码（≥ 6 位）',
    newLabel: '新密码',
    initialLabel: '初始密码',
    confirm: '确认',
    create: '创建',
    created: (u: string) => `已创建 ${u}`,
    changed: (u: string) => `${u} 的密码已重置`,
    deleted: (u: string) => `已删除 ${u} 及其翻译记录`,
  },
}

const en: typeof zh = {
  nav: {
    aria: 'Main navigation',
    language: 'Language',
    home: 'Home',
    login: 'Sign in',
    console: 'Console',
    logout: 'Sign out',
  },
  home: {
    online: 'Instance online',
    version: 'Online · v',
    offline: 'Instance unavailable',
    hero: ['Snap,', 'Circle,', 'Read.'],
    lede: 'Pocket viewfinder translation. Opens straight to the camera—circle or brush any text and read it right away.',
    cta: 'Download for Android',
    endpoint: 'Instance',
    copy: 'Copy',
    copied: 'Copied',
    manual: 'Copy manually',
    steps: [
      ['Instant Camera', 'Opens straight to the live viewfinder—no splash screens, no extra taps.'],
      ['Circle or Brush', 'Loop around a block or brush across a line; source language is detected automatically.'],
      ['Self-Hosted', 'Runs on your own server with one-tap in-app updates.'],
    ],
  },
  demo: {
    aria: 'Frame, select, and translate demo',
    target: 'English',
    hint: 'Circle or brush text to translate',
    retake: 'Retake',
    meta: 'Auto → English',
    destination: 'Seared sea bream sashimi · ¥980',
    more: 'Select More',
    next: 'New Photo',
    stages: ['FRAME', 'SELECT', 'READ'],
  },
  admin: {
    login: 'Admin Sign In',
    username: 'USERNAME',
    password: 'PASSWORD',
    enter: 'Enter Console',
    running: 'Running',
    retry: 'Retry',
    version: 'VERSION',
    users: 'USERS',
    translations: 'TRANSLATIONS',
    cancel: 'Cancel',
    failed: 'Request failed. Try again.',
  },
  ds: {
    configured: 'Configured',
    apiKey: 'API Key',
    status: {
      200: 'OK', 400: 'Bad Request', 401: 'Unauthorized', 402: 'Payment Required',
      403: 'Forbidden', 404: 'Not Found', 429: 'Too Many Requests', 500: 'Internal Server Error',
      502: 'Bad Gateway', 503: 'Service Unavailable', 504: 'Gateway Timeout',
    },
    unconfigured: 'Not Configured',
    model: 'Model',
    locked: 'Locked',
    save: 'Save',
    toggle: 'Show/Hide',
    replace: 'Replace',
    test: 'Test',
    unset: 'Not set',
    setKey: 'Set Key',
    saved: 'Saved',
    testing: 'Testing…',
    failed: 'Connection failed',
    ready: 'ready',
  },
  users: {
    title: 'Users',
    add: 'New User',
    new: 'NEW',
    username: 'Username',
    createdAt: 'CREATED',
    actions: 'Actions',
    reset: 'Reset Password',
    remove: 'Delete',
    confirmDelete: 'Confirm',
    newFor: (u: string) => `New password for ${u}`,
    newPassword: 'New password (≥ 6 chars)',
    initialPassword: 'Initial password (≥ 6 chars)',
    newLabel: 'New password',
    initialLabel: 'Initial password',
    confirm: 'Confirm',
    create: 'Create',
    created: (u: string) => `Created ${u}`,
    changed: (u: string) => `Password reset for ${u}`,
    deleted: (u: string) => `Deleted ${u} and their history`,
  },
}

const ja: typeof zh = {
  nav: {
    aria: 'メインナビゲーション',
    language: '表示言語',
    home: 'ホーム',
    login: 'ログイン',
    console: 'コンソール',
    logout: 'ログアウト',
  },
  home: {
    online: '稼働中',
    version: '稼働中 · v',
    offline: '接続できません',
    hero: ['撮る、', '囲む、', 'すぐ訳す。'],
    lede: 'ポケットの中のファインダー翻訳。開いた瞬間すぐ撮影、指先で文字を囲むか塗るだけで訳文が現れます。',
    cta: 'Android 版をダウンロード',
    endpoint: 'インスタンス',
    copy: 'コピー',
    copied: 'コピー済み',
    manual: '手動でコピー',
    steps: [
      ['起動即カメラ', '開いた瞬間そのままファインダー。余計な画面遷移も確認もありません。'],
      ['囲む・塗るだけ', '写真の上を囲むか指でなぞるだけ。元の言語は自動で判別します。'],
      ['セルフホスト', '自分のサーバーで完結し、アプリ内からワンタップで更新できます。'],
    ],
  },
  demo: {
    aria: '撮影・選択・翻訳のデモ',
    target: 'English',
    hint: '翻訳したい文字を囲むか塗る',
    retake: '撮り直す',
    meta: '自動認識 → English',
    destination: 'Seared sea bream sashimi · ¥980',
    more: '続けて選択',
    next: '次を撮る',
    stages: ['撮影', '選択', '訳文'],
  },
  admin: {
    login: '管理者ログイン',
    username: 'ユーザー名',
    password: 'パスワード',
    enter: 'コンソールに入る',
    running: '稼働中',
    retry: '再試行',
    version: 'バージョン',
    users: 'ユーザー',
    translations: '翻訳数',
    cancel: 'キャンセル',
    failed: 'リクエストに失敗しました。もう一度お試しください',
  },
  ds: {
    configured: '設定済み',
    apiKey: 'API キー',
    status: {
      200: '成功', 400: '不正なリクエスト', 401: '認証エラー', 402: '支払いが必要です',
      403: 'アクセス禁止', 404: '未検出', 429: 'リクエスト過多', 500: 'サーバー内部エラー',
      502: 'ゲートウェイエラー', 503: 'サービス利用不可', 504: 'ゲートウェイタイムアウト',
    },
    unconfigured: '未設定',
    model: 'モデル',
    locked: '固定',
    save: '保存',
    toggle: '表示/非表示',
    replace: '変更',
    test: '接続テスト',
    unset: '未設定',
    setKey: 'キーを設定',
    saved: '保存しました',
    testing: 'テスト中…',
    failed: '接続失敗',
    ready: '利用可能',
  },
  users: {
    title: 'ユーザー',
    add: 'ユーザー追加',
    new: '新規',
    username: 'ユーザー名',
    createdAt: '作成日',
    actions: '操作',
    reset: 'パスワード変更',
    remove: '削除',
    confirmDelete: '削除を確認',
    newFor: (u: string) => `"${u}" の新しいパスワード`,
    newPassword: '新しいパスワード（6文字以上）',
    initialPassword: '初期パスワード（6文字以上）',
    newLabel: '新しいパスワード',
    initialLabel: '初期パスワード',
    confirm: '確定',
    create: '作成',
    created: (u: string) => `${u} を作成しました`,
    changed: (u: string) => `${u} のパスワードを変更しました`,
    deleted: (u: string) => `${u} と翻訳履歴を削除しました`,
  },
}

const catalogs = { zh, en, ja }
const storageKey = 'satsuyaku.lang'

function initialLocale(): Locale {
  try {
    const saved = localStorage.getItem(storageKey)
    if (saved === 'zh' || saved === 'en' || saved === 'ja') return saved
  } catch { /* Storage may be disabled. */ }
  for (const tag of navigator.languages?.length ? navigator.languages : [navigator.language]) {
    const prefix = tag.slice(0, 2).toLowerCase()
    if (prefix === 'zh' || prefix === 'en' || prefix === 'ja') return prefix
  }
  return 'en'
}

const I18n = createContext<{
  locale: Locale
  setLocale: (locale: Locale) => void
  t: typeof zh
} | null>(null)

export function I18nProvider({ children }: { children: ReactNode }) {
  const [locale, select] = useState(initialLocale)
  function setLocale(value: Locale) {
    select(value)
    try {
      localStorage.setItem(storageKey, value)
    } catch { /* Keep the in-memory choice. */ }
  }
  return <I18n.Provider value={{ locale, setLocale, t: catalogs[locale] }}>{children}</I18n.Provider>
}

export function useI18n() {
  const value = useContext(I18n)
  if (!value) throw new Error('Missing I18nProvider')
  return value
}

const errors: Record<string, Record<Locale, string>> = {
  ROUTE_NOT_FOUND: { zh: '接口不存在', en: 'Endpoint not found', ja: '指定された API が見つかりません' },
  INTERNAL_ERROR: { zh: '服务端内部错误', en: 'Internal server error', ja: 'サーバー内部エラー' },
  USER_DELETED: { zh: '该账号已被管理员删除', en: 'This account was deleted by an administrator', ja: 'このアカウントは管理者に削除されました' },
  BAD_JSON: { zh: '请求 JSON 无效', en: 'Invalid JSON request', ja: 'リクエストの JSON が無効です' },
  UNAUTHORIZED: { zh: '请重新登录', en: 'Please sign in again', ja: '再度ログインしてください' },
  LOGIN_RATE_LIMITED: { zh: '登录尝试过于频繁，请稍后重试', en: 'Too many sign-in attempts. Try again later.', ja: 'ログイン試行回数が多すぎます。しばらくしてからお試しください' },
  INVALID_ADMIN_CREDENTIALS: { zh: '凭据不正确', en: 'Invalid administrator credentials', ja: '管理者のユーザー名またはパスワードが違います' },
  INVALID_CREDENTIALS: { zh: '用户名或密码错误', en: 'Incorrect username or password', ja: 'ユーザー名またはパスワードが違います' },
  INITIAL_PASSWORD_TOO_SHORT: { zh: '初始密码至少 6 位', en: 'Initial password must be at least 6 characters', ja: '初期パスワードは6文字以上にしてください' },
  NEW_PASSWORD_TOO_SHORT: { zh: '新密码至少 6 位', en: 'New password must be at least 6 characters', ja: '新しいパスワードは6文字以上にしてください' },
  PASSWORD_TOO_LONG: { zh: '密码不能超过 72 字节', en: 'Password cannot exceed 72 bytes', ja: 'パスワードは72バイト以内にしてください' },
  INVALID_USERNAME: { zh: '用户名需为 2–32 位字母、数字或 _ . -', en: 'Use 2–32 letters, digits, or _ . - for the username', ja: 'ユーザー名には半角英数字または _ . - を2〜32文字使用してください' },
  USERNAME_EXISTS: { zh: '用户名已存在', en: 'Username already exists', ja: 'このユーザー名は既に使われています' },
  USER_NOT_FOUND: { zh: '用户不存在', en: 'User not found', ja: 'ユーザーが見つかりません' },
  RECORD_NOT_FOUND: { zh: '记录不存在', en: 'Translation not found', ja: '翻訳履歴が見つかりません' },
  PAYLOAD_TOO_LARGE: { zh: '请求体不能超过 20 MB', en: 'Request cannot exceed 20 MB', ja: 'リクエストは 20 MB 以内にしてください' },
  TRANSLATE_RATE_LIMITED: { zh: '翻译请求过于频繁，请稍后重试', en: 'Too many translation requests. Try again later.', ja: '翻訳リクエストが多すぎます。しばらくしてからお試しください' },
  INVALID_IMAGE: { zh: '图片数据无效', en: 'Invalid image data', ja: '画像データが無効です' },
  UNSUPPORTED_IMAGE: { zh: '仅支持 JPEG、PNG、WebP 或 GIF 图片', en: 'Only JPEG, PNG, WebP and GIF images are supported', ja: 'JPEG、PNG、WebP、GIF 画像のみ対応しています' },
  INVALID_TARGET_LANG: { zh: '目标语言无效', en: 'Invalid target language', ja: '翻訳先言語が無効です' },
  API_KEY_UNSET: { zh: '尚未配置 API Key', en: 'API key not configured', ja: 'API キーが設定されていません' },
  UPSTREAM_INVALID_KEY: { zh: '上游拒绝了 API Key', en: 'DeepSeek rejected the API key', ja: 'DeepSeek が API キーを拒否しました' },
  UPSTREAM_FAILED: { zh: '翻译服务调用失败', en: 'Translation service failed', ja: '翻訳サービスの呼び出しに失敗しました' },
  UPSTREAM_BAD_FORMAT: { zh: '翻译服务调用失败', en: 'Translation service failed', ja: '翻訳サービスの呼び出しに失敗しました' },
  NO_TEXT: { zh: '圈内没有识别到文字', en: 'No text detected in the selection', ja: '選択範囲に文字が見つかりませんでした' },
  INVALID_QUERY: { zh: '查询参数无效', en: 'Invalid query parameters', ja: '検索条件が無効です' },
  INVALID_KEY: { zh: 'Key 无效或已被吊销', en: 'Invalid or revoked API key', ja: 'API キーが無効または失効しています' },
  BAD_FORMAT: { zh: '上游响应格式无效', en: 'Invalid upstream response format', ja: '上流サービスの応答形式が無効です' },
}

const upstream: Record<string, Record<'en' | 'ja', string>> = {
  '无法编码请求': { en: 'Could not encode the request', ja: 'リクエストをエンコードできませんでした' },
  '上游地址无效': { en: 'Invalid upstream URL', ja: '上流サービスの URL が無効です' },
  '无法连接上游服务或请求超时': { en: 'Could not connect to the upstream service or the request timed out', ja: '上流サービスに接続できないかタイムアウトしました' },
  '读取上游响应失败': { en: 'Could not read the upstream response', ja: '上流サービスの応答を読み取れませんでした' },
  '上游响应超过 2 MiB': { en: 'Upstream response exceeds 2 MiB', ja: '上流サービスの応答が 2 MiB を超えています' },
}

export function localizeApiError(code?: string, fallback?: string, locale: Locale = 'en'): string {
  if (locale === 'zh' && fallback) return fallback
  if (code === 'UPSTREAM_ERROR' && fallback && locale !== 'zh') return upstream[fallback]?.[locale] || fallback
  return (code && errors[code]?.[locale]) || fallback || catalogs[locale].admin.failed
}
