import { useCallback, useEffect, useMemo, useState, type FormEvent } from 'react'
import { createRoot } from 'react-dom/client'
import { adminAPI, message, type Overview, type Session } from './api'
import { DeepSeek } from './DeepSeek'
import { Users } from './Users'
import { Home, repository } from './Home'
import './console.css'
import './portal.css'

function Login({ enter }: { enter: (session: Session) => void }) {
  const [error, setError] = useState('')
  const [pending, setPending] = useState(false)

  async function login(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    if (pending) return
    const data = new FormData(event.currentTarget)
    setPending(true)
    setError('')
    try {
      enter(await adminAPI().login(String(data.get('username')), String(data.get('password'))))
    } catch (error) {
      setError(message(error))
    } finally {
      setPending(false)
    }
  }

  return <main className="c-login">
    <form className="box" onSubmit={login}>
      <h2>管理员登录</h2>
      <div className="f">
        <label htmlFor="username">USERNAME</label>
        <input id="username" name="username" autoComplete="username" required />
      </div>
      <div className="f">
        <label htmlFor="password">PASSWORD</label>
        <input id="password" name="password" type="password" autoComplete="current-password" required />
      </div>
      <button className="go2" disabled={pending}>进入控制台</button>
      <div className="msg" role="alert">{error}</div>
    </form>
  </main>
}

function Console({ session, logout }: { session: Session, logout: () => void }) {
  const api = useMemo(() => adminAPI(session, logout), [session, logout])
  const [overview, setOverview] = useState<Overview>()
  const [error, setError] = useState('')

  const refresh = useCallback(async () => {
    try {
      setOverview(await api.overview())
      setError('')
    } catch (error) {
      setError(message(error))
    }
  }, [api])

  useEffect(() => {
    refresh()
    window.addEventListener('focus', refresh)
    return () => window.removeEventListener('focus', refresh)
  }, [refresh])

  return <main className="c-wrap">
    {error && <div className="c-msg" role="alert">{error} <button className="cbtn" onClick={refresh}>重试</button></div>}
    {overview && <>
      <div className="c-stat">
        <span><i className="dot" />运行中</span>
        <span>VERSION <b>v{overview.version}</b></span>
        <span>USERS <b>{overview.users_count}</b></span>
        <span>TRANSLATIONS <b>{overview.translations_count}</b></span>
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
  const [session, setSession] = useState<Session | null>(() => JSON.parse(sessionStorage.getItem(sessionKey) || 'null'))
  const logout = useCallback(() => {
    sessionStorage.removeItem(sessionKey)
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
    document.title = inConsole ? '撮訳 Satsuyaku — Console' : '撮訳 Satsuyaku'
  }, [inConsole])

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
      <nav aria-label="主导航">
        <a className="c-mark" href="/" onClick={navigate}>
          <img src="/logo-mark.svg" width="28" height="28" alt="" />
          <b lang="ja">撮訳</b><span>SATSUYAKU</span>
        </a>
        <a href="/" onClick={navigate} aria-current={!inConsole ? 'page' : undefined}>主页</a>
        <a href={repository} target="_blank" rel="noreferrer">GitHub</a>
        {inConsole
          ? (session && <div className="c-user"><span title={session.username}>{session.username}</span><button onClick={logout}>退出</button></div>)
          : <a className="pill" href="/console" onClick={navigate}>{session ? '控制台' : '登录'}</a>}
      </nav>
    </header>
    {!inConsole ? <Home /> : session
      ? <Console session={session} logout={logout} />
      : <Login enter={value => {
          sessionStorage.setItem(sessionKey, JSON.stringify(value))
          setSession(value)
        }} />}
  </>
}

createRoot(document.getElementById('console')!).render(<App />)
