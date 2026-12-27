import { useEffect, useRef, useState } from 'react'
import { useI18n } from './i18n'
import { Viewfinder } from './Viewfinder'

export const repository = 'https://github.com/shinnjyuu/satsuyaku'

function Health({ visible }: { visible: boolean }) {
  const { t: { home } } = useI18n()
  const [status, setStatus] = useState<string | null>()
  useEffect(() => {
    const controller = new AbortController()
    async function check() {
      try {
        const response = await fetch('/api/health', { signal: controller.signal })
        const data = await response.json()
        if (!response.ok || data.ok !== true || typeof data.version !== 'string' || !data.version.trim()) throw new Error()
        setStatus(data.version)
      } catch {
        if (!controller.signal.aborted) setStatus(null)
      }
    }
    check()
    return () => controller.abort()
  }, [])
  return <span className={`health rv${visible ? ' in' : ''}${status === null ? ' off' : ''}`} role="status">
    <i /><span>{status === null ? home.offline : status ? home.version + status : home.online}</span>
  </span>
}

function Endpoint() {
  const { t: { home } } = useI18n()
  const [feedback, setFeedback] = useState<{ key: 'copied' | 'manual' }>()
  useEffect(() => {
    if (!feedback) return
    const timer = setTimeout(() => setFeedback(undefined), 2000)
    return () => clearTimeout(timer)
  }, [feedback])

  async function copy() {
    try {
      await navigator.clipboard.writeText(location.origin)
      setFeedback({ key: 'copied' })
    } catch {
      setFeedback({ key: 'manual' })
    }
  }

  return <div className="endpoint rv">
    <span>{home.endpoint}</span><code>{location.origin}</code>
    <button onClick={copy} aria-live="polite">{feedback ? home[feedback.key] : home.copy}</button>
  </div>
}

export function Home() {
  const { t: { home } } = useI18n()
  const main = useRef<HTMLElement>(null)
  const [healthVisible, setHealthVisible] = useState(false)

  useEffect(() => {
    const observer = new IntersectionObserver(entries => {
      for (const entry of entries) {
        if (!entry.isIntersecting) continue
        if (entry.target.matches('.health')) setHealthVisible(true)
        else entry.target.classList.add('in')
        observer.unobserve(entry.target)
      }
    }, { threshold: 0.15 })
    main.current!.querySelectorAll<HTMLElement>('.rv').forEach((el, i) => {
      if (i < 6) el.style.transitionDelay = i * 70 + 'ms'
      observer.observe(el)
    })
    return () => observer.disconnect()
  }, [])

  return <>
    <main ref={main}>
      <section className="hero">
        <div className="copy">
          <Health visible={healthVisible} />
          <h1 className="rv">{home.hero.map(line => <span key={line}>{line}</span>)}</h1>
          <p className="lede rv">{home.lede}</p>
          <a className="cta rv" href={repository + '/releases/latest'}>
            <svg className="ico" viewBox="0 0 24 24" aria-hidden="true">
              <path d="M12 4v11m-5-5 5 5 5-5M5 19h14" />
            </svg>
            {home.cta}
          </a>
          <Endpoint />
        </div>
        <Viewfinder />
      </section>
      <ol className="steps">
        {home.steps.map(([title, description], i) => <li className="rv" key={i}>
          <span className="n">0{i + 1}</span>
          <h2>{title}</h2>
          <p>{description}</p>
        </li>)}
      </ol>
    </main>
    <footer className="foot">
      <span>撮訳 Satsuyaku · Apache-2.0</span>
      <a href={repository}>github.com/shinnjyuu/satsuyaku</a>
    </footer>
  </>
}
