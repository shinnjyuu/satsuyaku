import { useCallback, useEffect, useRef, useState, type FormEvent, type ReactNode } from 'react'
import { message, type AdminAPI, type KeyInfo, type Overview, type Probe } from './api'

const labels: Record<number, string> = {
  200: 'OK', 400: 'Bad Request', 401: 'Unauthorized', 402: 'Payment Required',
  403: 'Forbidden', 404: 'Not Found', 429: 'Too Many Requests', 500: 'Internal Server Error',
  502: 'Bad Gateway', 503: 'Service Unavailable', 504: 'Gateway Timeout',
}

function Outcome({ result }: { result: Probe }) {
  const { ok, status_code: code, latency_ms: ms, message } = result
  return <span>
    <b>{ok ? '✓' : '✕'} {code || '连接失败'} {labels[code]}</b> · {ms} ms · {message}
  </span>
}

interface Props {
  api: AdminAPI
  info: Overview['deepseek']
  onSave: (key: KeyInfo) => void
}

export function DeepSeek({ api, info, onSave }: Props) {
  const [editing, setEditing] = useState(false)
  const [revealed, setRevealed] = useState('')
  const revealRequest = useRef(0)
  const [pending, setPending] = useState(false)
  const [result, setResult] = useState<ReactNode>()
  const { configured, masked_key } = info

  const hideKey = useCallback(() => {
    // Ignore responses that arrive after blur, edit or a newer request.
    revealRequest.current++
    setRevealed('')
  }, [])

  useEffect(() => {
    window.addEventListener('blur', hideKey)
    return () => {
      window.removeEventListener('blur', hideKey)
      revealRequest.current++
    }
  }, [hideKey])

  async function toggleKey() {
    if (revealed) return hideKey()
    const request = ++revealRequest.current
    try {
      const { api_key } = await api.revealKey()
      if (request === revealRequest.current) setRevealed(api_key)
    } catch (error) {
      if (request === revealRequest.current) setResult(message(error))
    }
  }

  function edit(value: boolean) {
    setResult(null)
    hideKey()
    setEditing(value)
  }

  async function save(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    if (pending) return
    hideKey()
    const key = String(new FormData(event.currentTarget).get('key')).trim()
    if (!key) return edit(false)
    setPending(true)
    try {
      onSave(await api.saveKey(key))
      edit(false)
      setResult(<span><b>已保存</b> · 实时生效，无需重启</span>)
    } catch (error) {
      setResult(message(error))
    } finally {
      setPending(false)
    }
  }

  async function test() {
    setPending(true)
    setResult(<><i className="sp" />POST api.deepseek.com/chat/completions …</>)
    try {
      setResult(<Outcome result={await api.probe()} />)
    } catch (error) {
      setResult(message(error))
    } finally {
      setPending(false)
    }
  }

  return <section className="c-sec">
    <div className="c-sh">
      <div className="t"><span className="n">01</span>
        <div><h3>DeepSeek</h3><p>翻译请求由服务端转发，图片只在内存中停留</p></div>
      </div>
      <span className="c-pill"><i className={configured ? 'dot' : 'dot hollow'} />{configured ? '已配置' : '未配置'}</span>
    </div>
    <div className="kv">
      <span className="k">模型</span>
      <span className="v">{info.model}
        <span className="lock">
          <svg className="ico" viewBox="0 0 24 24" aria-hidden="true">
            <rect x="5" y="11" width="14" height="9" rx="2" /><path d="M8 11V8a4 4 0 018 0v3" />
          </svg>已锁定
        </span>
      </span>
    </div>
    <div className="kv">
      <span className="k">API Key</span>
      {editing ? <form className="v" onSubmit={save}>
        <input className="kin" name="key" aria-label="API Key" placeholder="sk-…" autoComplete="off" autoFocus spellCheck={false} />
        <button className="cbtn solid" disabled={pending}>保存</button>
        <button className="cbtn text" type="button" disabled={pending} onClick={() => edit(false)}>取消</button>
      </form> : <div className="v">
        {configured ? <>
          <span className={revealed ? 'revealed grow' : 'masked grow'}>{revealed || masked_key}</span>
          <button className="cbtn text" onClick={toggleKey} onBlur={hideKey} title="显示/隐藏" aria-pressed={!!revealed}>
            <svg className="ico" viewBox="0 0 24 24" aria-hidden="true">
              <path d="M2.5 12S6 5.5 12 5.5 21.5 12 21.5 12 18 18.5 12 18.5 2.5 12 2.5 12z" />
              <circle cx="12" cy="12" r="2.8" />
            </svg>
          </button>
          <button className="cbtn" disabled={pending} onClick={() => edit(true)}>更换</button>
          <button className="cbtn" disabled={pending} onClick={test}>测试连通</button>
        </> : <>
          <span className="grow unset">未设置</span>
          <button className="cbtn solid" onClick={() => edit(true)}>填写 Key</button>
        </>}
      </div>}
    </div>
    {result && <div className="probe" role="status">{result}</div>}
  </section>
}
