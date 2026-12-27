import { useCallback, useEffect, useMemo, useState, type FormEvent } from 'react'
import { createRoot } from 'react-dom/client'
import { adminAPI, message, type Overview, type Session } from './api'
import { DeepSeek } from './DeepSeek'
import { Users } from './Users'
import { Home, repository } from './Home'
import { I18nProvider, useI18n, type Locale } from './i18n'
import './console.css'
import './portal.css'

function Login({ enter }: { enter: (session: Session) => void }) {
  const { t, locale } = useI18n()
  const [error, setError] = useState<unknown>()
  const [pending, setPending] = useState(false)

  async function login(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    if (pending) return
    const data = new FormData(event.currentTarget)
    setPending(true)
    setError(undefined)
    try {
      enter(await adminAPI().login(String(data.get('username')), String(data.get('password'))))
    } catch (error) {
      setError(error)
    } finally {
      setPending(false)
    }
  }

  return <main className="c-login">
    <form className="box" onSubmit={login}>
      <h2>{t.admin.login}</h2>
      <div className="f">
        <label htmlFor="username">{t.admin.username}</label>
        <input id="username" name="username" autoComplete="username" required />
      </div>
      <div className="f">
        <label htmlFor="password">{t.admin.password}</label>
        <input id="password" name="password" type="password" autoComplete="current-password" required />
      </div>
      <button className="go2" disabled={pending}>{t.admin.enter}</button>
      <div className="msg" role="alert">{error ? message(error, locale) : ''}</div>
    </form>
  </main>
}

function Console({ session, logout }: { session: Session, logout: () => void }) {
  const api = useMemo(() => adminAPI(session, logout), [session, logout])
  const [overview, setOverview] = useState<Overview>()
  const { t, locale } = useI18n()
  const [error, setError] = useState<unknown>()

  const refresh = useCallback(async () => {
    try {
      setOverview(await api.overview())
      setError(undefined)
    } catch (error) {
      setError(error)
    }
  }, [api])

  useEffect(() => {
    refresh()
    window.addEventListener('focus', refresh)
    return () => window.removeEventListener('focus', refresh)
  }, [refresh])

  return <main className="c-wrap">
    {!!error && <div className="c-msg" role="alert">{message(error, locale)} <button className="cbtn" onClick={refresh}>{t.admin.retry}</button></div>}
    {overview && <>
      <div className="c-stat">
        <span><i className="dot" />{t.admin.running}</span>
        <span>{t.admin.version} <b>v{overview.version}</b></span>
        <span>{t.admin.users} <b>{overview.users_count}</b></span>
        <span>{t.admin.translations} <b>{overview.translations_count}</b></span>
      </div>
      <DeepSeek api={api} info={overview.deepseek} onSave={key => setOverview(prev =>
        prev && { ...prev, deepseek: { ...prev.deepseek, ...key } }
      )} />
      <Users api={api} users={overview.users} refresh={refresh} />
    </>}
  </main>
}

const sessionKey = 'satsuyaku.admin'
function App() {
  const { t, locale, setLocale } = useI18n()
  const [session, setSession] = useState<Session | null>(() => {
    try {
      return JSON.parse(sessionStorage.getItem(sessionKey) || 'null')
    } catch {
      return null
    }
  })
  const logout = useCallback(() => {
    try { sessionStorage.removeItem(sessionKey) } catch { /* Storage may be disabled. */ }
    setSession(null)
  }, [])
  const [path, setPath] = useState(location.pathname)
  const inConsole = path === '/console' || path.startsWith('/console/')
  useEffect(() => {
    const sync = () => setPath(location.pathname)
    window.addEventListener('popstate', sync)
    return () => window.removeEventListener('popstate', sync)
  }, [])
  useEffect(() => {
    document.documentElement.lang = locale === 'zh' ? 'zh-CN' : locale
    document.title = inConsole ? '撮訳 Satsuyaku — ' + t.nav.console : '撮訳 Satsuyaku'
  }, [inConsole, locale, t])

  const [scrolled, setScrolled] = useState(window.scrollY > 4)
  useEffect(() => {
    const update = () => setScrolled(window.scrollY > 4)
    window.addEventListener('scroll', update, { passive: true })
    update()
    return () => window.removeEventListener('scroll', update)
  }, [])

  const navigate: React.MouseEventHandler<HTMLAnchorElement> = event => {
    if (event.button || event.metaKey || event.ctrlKey || event.shiftKey || event.altKey) return
    event.preventDefault()
    const next = event.currentTarget.pathname
    if (next !== path) {
      history.pushState(null, '', next)
      setPath(next)
    }
    window.scrollTo(0, 0)
  }

  return <>
    <header className={scrolled ? 'top scrolled' : 'top'}>
      <nav aria-label={t.nav.aria}>
        <a className="c-mark" href="/" onClick={navigate}>
          <img src="/logo-mark.svg" width="28" height="28" alt="" />
          <b lang="ja">撮訳</b><span>SATSUYAKU</span>
        </a>
        <a href="/" onClick={navigate} aria-current={!inConsole ? 'page' : undefined}>{t.nav.home}</a>
        <a href={repository} target="_blank" rel="noreferrer">GitHub</a>
        <select className="lang-sel" aria-label={t.nav.language} value={locale}
          onChange={event => setLocale(event.target.value as Locale)}>
          <option value="zh" lang="zh-CN">中文</option>
          <option value="en" lang="en">EN</option>
          <option value="ja" lang="ja">日本語</option>
        </select>
        {inConsole
          ? (session && <div className="c-user"><span title={session.username}>{session.username}</span><button onClick={logout}>{t.nav.logout}</button></div>)
          : <a className="pill" href="/console" onClick={navigate}>{session ? t.nav.console : t.nav.login}</a>}
      </nav>
    </header>
    {!inConsole ? <Home /> : session
      ? <Console session={session} logout={logout} />
      : <Login enter={value => {
          try { sessionStorage.setItem(sessionKey, JSON.stringify(value)) } catch { /* Use memory only. */ }
          setSession(value)
        }} />}
  </>
}

createRoot(document.getElementById('console')!).render(<I18nProvider><App /></I18nProvider>)
