import { useCallback, useEffect, useMemo, useState, type FormEvent } from 'react'
import { createRoot } from 'react-dom/client'
import { adminAPI, message, type Overview, type Session } from './api'
import { DeepSeek } from './DeepSeek'
import { Users } from './Users'
import './console.css'

function Brand() {
  return <div className="c-mark"><img className="bm" src="/logo-mark.svg" alt="" /><b lang="ja">撮訳</b><span>CONSOLE</span></div>
}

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
      <Brand />
      <h2>管理员登录</h2>
      <p>凭据来自服务端环境变量 <code>ADMIN_USER</code> / <code>ADMIN_PASS</code></p>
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
    <header className="c-head">
      <Brand />
      <div className="c-user">{session.username}<button onClick={logout}>退出</button></div>
    </header>
    {error && <div className="c-msg" role="alert">{error} <button className="cbtn" onClick={refresh}>重试</button></div>}
    {overview && <>
      <div className="c-stat">
        <span><i className="dot" />运行中</span>
        <span>VERSION <b>v{overview.version}</b></span>
        <span>USERS <b>{overview.users_count}</b></span>
        <span>TRANSLATIONS <b>{overview.translations_count}</b></span>
        <span>IMAGES STORED <b>{overview.images_stored_bytes} B</b></span>
      </div>
      <DeepSeek api={api} info={overview.deepseek} onSave={key => setOverview(prev =>
        prev && { ...prev, deepseek: { ...prev.deepseek, ...key } }
      )} />
      <Users api={api} users={overview.users} refresh={refresh} />
      <footer className="c-foot">
        <span>MYSQL · satsuyaku · settings / users / translations</span>
        <a href="https://github.com/shinnjyuu/satsuyaku">github.com/shinnjyuu/satsuyaku</a>
      </footer>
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
  if (session) return <Console session={session} logout={logout} />
  return <Login enter={value => {
    sessionStorage.setItem(sessionKey, JSON.stringify(value))
    setSession(value)
  }} />
}

createRoot(document.getElementById('console')!).render(<App />)
