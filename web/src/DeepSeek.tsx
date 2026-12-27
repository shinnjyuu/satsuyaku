import { useCallback, useEffect, useRef, useState, type FormEvent } from 'react'
import { message, type AdminAPI, type KeyInfo, type Overview, type Probe } from './api'
import { localizeApiError, useI18n } from './i18n'

type Result = 'saved' | 'testing' | { probe: Probe } | { error: unknown }

function Outcome({ result, model }: { result: Result, model: string }) {
  const { t: { ds }, locale } = useI18n()
  if (result === 'saved') return <b>{ds.saved}</b>
  if (result === 'testing') return <><i className="sp" />{ds.testing}</>
  if ('error' in result) return message(result.error, locale)
  const { probe } = result
  const { ok, status_code: code, latency_ms: ms } = probe
  const detail = probe.code === 'OK' ? model + ' ' + ds.ready : localizeApiError(probe.code, probe.message, locale)
  return <span>
    <b>{ok ? '✓' : '✕'} {code || ds.failed} {ds.status[code]}</b> · {ms} ms · {detail}
  </span>
}

interface Props {
  api: AdminAPI
  info: Overview['deepseek']
  onSave: (key: KeyInfo) => void
}

export function DeepSeek({ api, info, onSave }: Props) {
  const { t: { ds, admin } } = useI18n()
  const [editing, setEditing] = useState(false)
  const [revealed, setRevealed] = useState('')
  const revealRequest = useRef(0)
  const [pending, setPending] = useState(false)
  const [result, setResult] = useState<Result | null>(null)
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
      if (request === revealRequest.current) setResult({ error })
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
      setResult('saved')
    } catch (error) {
      setResult({ error })
    } finally {
      setPending(false)
    }
  }

  async function test() {
    setPending(true)
    setResult('testing')
    try {
      setResult({ probe: await api.probe() })
    } catch (error) {
      setResult({ error })
    } finally {
      setPending(false)
    }
  }

  return <section className="c-sec">
    <div className="c-sh">
      <div className="t"><span className="n">01</span>
        <h3>DeepSeek</h3>
      </div>
      <span className="c-pill"><i className={configured ? 'dot' : 'dot hollow'} />{configured ? ds.configured : ds.unconfigured}</span>
    </div>
    <div className="kv">
      <span className="k">{ds.model}</span>
      <span className="v">{info.model}
        <span className="lock">
          <svg className="ico" viewBox="0 0 24 24" aria-hidden="true">
            <rect x="5" y="11" width="14" height="9" rx="2" /><path d="M8 11V8a4 4 0 018 0v3" />
          </svg>{ds.locked}
        </span>
      </span>
    </div>
    <div className="kv">
      <span className="k">{ds.apiKey}</span>
      {editing ? <form className="v" onSubmit={save}>
        <input className="kin" name="key" aria-label={ds.apiKey} placeholder="sk-…" autoComplete="off" autoFocus spellCheck={false} />
        <button className="cbtn solid" disabled={pending}>{ds.save}</button>
        <button className="cbtn text" type="button" disabled={pending} onClick={() => edit(false)}>{admin.cancel}</button>
      </form> : <div className="v">
        {configured ? <>
          <span className={revealed ? 'revealed grow' : 'masked grow'}>{revealed || masked_key}</span>
          <button className="cbtn text" onClick={toggleKey} onBlur={hideKey} title={ds.toggle} aria-label={ds.toggle} aria-pressed={!!revealed}>
            <svg className="ico" viewBox="0 0 24 24" aria-hidden="true">
              <path d="M2.5 12S6 5.5 12 5.5 21.5 12 21.5 12 18 18.5 12 18.5 2.5 12 2.5 12z" />
              <circle cx="12" cy="12" r="2.8" />
            </svg>
          </button>
          <button className="cbtn" disabled={pending} onClick={() => edit(true)}>{ds.replace}</button>
          <button className="cbtn" disabled={pending} onClick={test}>{ds.test}</button>
        </> : <>
          <span className="grow unset">{ds.unset}</span>
          <button className="cbtn solid" onClick={() => edit(true)}>{ds.setKey}</button>
        </>}
      </div>}
    </div>
    {result && <div className="probe" role="status"><Outcome result={result} model={info.model} /></div>}
  </section>
}
