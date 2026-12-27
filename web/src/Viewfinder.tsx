import { useEffect, useLayoutEffect, useRef, useState } from 'react'
import { useI18n } from './i18n'

const INK =
  'M191.7 134.6Q188.2 124.3 184.5 117.5Q180.5 114.2 176.5 114.6Q172.4 118.7 168.5 126.4Q164.7 137.4 161.3 151.7Q158.2 168.8 155.7 188.5Q153.6 210.4 152.2 233.9Q151.3 258.6 151.1 284.1Q151.5 309.7 152.5 334.9Q154.0 359.3 156.0 382.2Q158.4 403.3 161.2 422.0Q164.4 438.1 167.7 451.1Q171.3 460.7 174.9 466.9Q178.7 469.3 182.4 468.0Q186.2 463.0 189.8 454.4Q193.2 442.3 196.5 427.0Q199.5 408.7 202.1 388.0Q204.3 365.0 206.0 340.5Q207.2 314.7 207.8 288.4Q207.7 262.0 207.1 236.0Q205.7 211.1 203.8 187.7Q201.3 166.3 198.2 147.4Q194.7 131.4 190.8 118.7Q186.7 109.4 182.4 103.9Q178.1 102.3 173.9 104.5'

function Screen({ snap }: { snap: boolean }) {
  const { t: { demo }, locale } = useI18n()
  return (
    <div className="ph-screen">
      <div className="ph-photo" />
      <div className="ph-grain" />
      <svg className="ph-ink" viewBox="0 0 390 844" aria-hidden="true">
        <path className="halo" pathLength={1} d={INK} />
        <path className="core" pathLength={1} d={INK} />
      </svg>
      <div className="ph-af">
        <i />
        <i />
        <i />
        <i />
      </div>
      <div className="ph-island" />
      <div className="ph-status">
        <span>9:41</span>
        <i>
          <svg width="17" height="11" viewBox="0 0 17 11" fill="#fff">
            <rect y="7" width="3" height="4" rx=".7" />
            <rect x="4.5" y="5" width="3" height="6" rx=".7" />
            <rect x="9" y="2.5" width="3" height="8.5" rx=".7" />
            <rect x="13.5" width="3" height="11" rx=".7" />
          </svg>
          <svg width="25" height="12" viewBox="0 0 25 12">
            <rect x=".5" y=".5" width="21" height="11" rx="3.2" fill="none" stroke="#fff" opacity=".45" />
            <rect x="2" y="2" width="16" height="8" rx="1.8" fill="#fff" />
          </svg>
        </i>
      </div>
      <div className="ph-top">
        <span className="ph-btn ph-glass">
          <svg viewBox="0 0 24 24">
            <circle cx="12" cy="12" r="8.5" />
            <path d="M12 7.5V12l3 2" />
          </svg>
        </span>
        <span className="ph-lang ph-glass">
          <em>AUTO →</em>{demo.target}
        </span>
        <span className="ph-btn ph-glass">
          <svg viewBox="0 0 24 24">
            <path d="M4 8h9M18 8h2M4 16h2M11 16h9" />
            <circle cx="15.5" cy="8" r="2.2" />
            <circle cx="8.5" cy="16" r="2.2" />
          </svg>
        </span>
      </div>
      <div className="ph-hint ph-glass">
        <b />
        {demo.hint}
      </div>
      <div className="ph-scan" />
      <div className="ph-bottom live">
        <span className="ph-sq ph-glass">
          <svg viewBox="0 0 24 24">
            <rect x="4" y="5" width="16" height="14" rx="2.5" />
            <path d="M4 15.5l4.5-4 4.5 4.5 2.5-2.5L20 17" />
            <circle cx="15.5" cy="9.5" r="1.3" />
          </svg>
        </span>
        <span className="ph-shutter" />
        <span className="ph-zoom ph-glass">1×</span>
      </div>
      <div className="ph-bottom frozen">
        <span className="ph-pill ph-glass">{demo.retake}</span>
        <span className="ph-go">譯</span>
        <span className="ph-r">
          <span className="ph-glass">
            <svg viewBox="0 0 24 24">
              <path d="M9 14L4 9l5-5" />
              <path d="M4 9h10.5a5.5 5.5 0 010 11H11" />
            </svg>
          </span>
          <span className="ph-glass">
            <svg viewBox="0 0 24 24">
              <path d="M6 6l12 12M18 6L6 18" />
            </svg>
          </span>
        </span>
      </div>
      <div className="ph-sheet">
        <div className="ph-handle" />
        <div className="ph-meta">
          <span>{demo.meta}</span>
          <span>0.9 s</span>
        </div>
        <div className="ph-src" lang="ja">
          鯛の炙り刺身　九八〇円
        </div>
        <div className="ph-rule" />
        <div className="ph-dst">
          <span lang={locale === 'zh' ? 'zh-CN' : 'en'}>{demo.destination}</span>
          <i className="ph-copy">
            <svg viewBox="0 0 24 24">
              <rect x="8.5" y="8.5" width="11" height="11" rx="2.5" />
              <path d="M15.5 8.5V6.5a2 2 0 00-2-2h-7a2 2 0 00-2 2v7a2 2 0 002 2h2" />
            </svg>
          </i>
        </div>
        <div className="ph-acts">
          <span>{demo.more}</span>
          <span>{demo.next}</span>
        </div>
      </div>
      <div className={snap ? 'ph-curtain snap' : 'ph-curtain'} />
    </div>
  )
}

const timeline = [
  { state: 'live', duration: 2200, step: 0 },
  { state: 'live', duration: 120, step: 0, snap: true },
  { state: 'frozen', duration: 900, step: 1, snap: true },
  { state: 'drawing', duration: 1500, step: 1 },
  { state: 'loading', duration: 1000, step: 2 },
  { state: 'result', duration: 3600, step: 2 },
]
const result = timeline.length - 1
const reducedMotion = '(prefers-reduced-motion: reduce)'

export function Viewfinder() {
  const { t: { demo } } = useI18n()
  const stage = useRef<HTMLElement>(null)
  const phone = useRef<HTMLDivElement>(null)
  const [index, setIndex] = useState(() => (matchMedia(reducedMotion).matches ? result : 0))
  const { state, step, snap = false } = timeline[index]

  useLayoutEffect(() => {
    const frame = stage.current!
    const device = phone.current!
    function fit() {
      if (window.innerWidth <= 980) {
        device.style.removeProperty('--z')
        return
      }
      const zoom = Math.min(0.86, Math.max(0.5, (frame.clientHeight - 64) / 868))
      device.style.setProperty('--z', String(zoom))
    }
    fit()
    const observer = new ResizeObserver(fit)
    observer.observe(frame)
    window.addEventListener('resize', fit)
    return () => {
      observer.disconnect()
      window.removeEventListener('resize', fit)
    }
  }, [])

  useEffect(() => {
    const frame = stage.current!
    const motion = matchMedia(reducedMotion)
    let intersecting = false
    let current = 0
    let remaining = timeline[current].duration
    let deadline = 0
    let timer: number | undefined

    function schedule() {
      deadline = performance.now() + remaining
      timer = window.setTimeout(() => {
        current = (current + 1) % timeline.length
        setIndex(current)
        remaining = timeline[current].duration
        schedule()
      }, remaining)
    }

    function sync() {
      const paused = document.hidden || !intersecting || motion.matches
      frame.toggleAttribute('data-paused', paused)
      if (paused && timer !== undefined) {
        window.clearTimeout(timer)
        timer = undefined
        remaining = Math.max(0, deadline - performance.now())
      }
      if (motion.matches) {
        current = 0
        remaining = timeline[current].duration
        setIndex(result)
      } else if (!paused && timer === undefined) {
        setIndex(current)
        schedule()
      }
    }

    const observer = new IntersectionObserver((entries) => {
      intersecting = entries[entries.length - 1].isIntersecting
      sync()
    })
    observer.observe(frame)
    motion.addEventListener('change', sync)
    document.addEventListener('visibilitychange', sync)
    sync()
    return () => {
      observer.disconnect()
      observer.takeRecords()
      motion.removeEventListener('change', sync)
      document.removeEventListener('visibilitychange', sync)
      window.clearTimeout(timer)
    }
  }, [])

  return (
    <figure ref={stage} className="stage rv" aria-label={demo.aria}>
      <svg className="rings" viewBox="0 0 100 100" aria-hidden="true">
        <circle cx="50" cy="50" r="49.6" strokeWidth=".18" />
        <circle cx="50" cy="50" r="40" strokeWidth=".14" strokeDasharray=".4 1.2" />
        <g className="tick" strokeWidth=".18">
          <path d="M50 0v3M50 97v3M0 50h3M97 50h3" />
        </g>
      </svg>
      <div className="stage-mono" aria-hidden="true">
        28 MM
        <br />F / 2.8
      </div>
      <div ref={phone} className="phone" data-state={state} aria-hidden="true">
        <Screen snap={snap} />
      </div>
      <div className="steps-live" aria-hidden="true">
        {demo.stages.map((label, i) => (
          <span key={label} className={i === step ? 'on' : undefined}>
            {label}
          </span>
        ))}
      </div>
    </figure>
  )
}
