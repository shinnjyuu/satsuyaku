import { useEffect, useRef, useState } from 'react'
import { Viewfinder } from './Viewfinder'

export const repository = 'https://github.com/shinnjyuu/satsuyaku'

function Health({ visible }: { visible: boolean }) {
  const [status, setStatus] = useState<string | null>('实例在线')
  useEffect(() => {
    const controller = new AbortController()
    async function check() {
      try {
        const response = await fetch('/api/health', { signal: controller.signal })
        const data = await response.json()
        if (!response.ok || data.ok !== true || typeof data.version !== 'string' || !data.version.trim()) throw new Error()
        setStatus('实例在线 · v' + data.version)
      } catch {
        if (!controller.signal.aborted) setStatus(null)
      }
    }
    check()
    return () => controller.abort()
  }, [])
  return <span className={`health rv${visible ? ' in' : ''}${status ? '' : ' off'}`} role="status">
    <i /><span>{status ?? '实例暂不可用'}</span>
  </span>
}

function Endpoint() {
  const [feedback, setFeedback] = useState<{ text: string }>()
  useEffect(() => {
    if (!feedback) return
    const timer = setTimeout(() => setFeedback(undefined), 2000)
    return () => clearTimeout(timer)
  }, [feedback])

  async function copy() {
    try {
      await navigator.clipboard.writeText(location.origin)
      setFeedback({ text: '已复制' })
    } catch {
      setFeedback({ text: '请手动复制' })
    }
  }

  return <div className="endpoint rv">
    <span>实例地址</span><code>{location.origin}</code>
    <button onClick={copy} aria-live="polite">{feedback?.text || '复制'}</button>
  </div>
}

const steps = [
  ['开屏即拍', '打开即是取景器，没有跳转，也无需二次确认。'],
  ['落笔即译', '在照片上随手一圈，任意语言都能识别。'],
  ['私有可控', '部署在自己的服务器上，应用内一键更新。'],
]

export function Home() {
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
          <h1 className="rv"><span>拍下，</span><span>圈出，</span><span>即译。</span></h1>
          <p className="lede rv">随身的取景翻译。打开即是取景器，指尖圈出文字，译文随即呈现。</p>
          <a className="cta rv" href={repository + '/releases/latest'}>
            <svg className="ico" viewBox="0 0 24 24" aria-hidden="true">
              <path d="M12 4v11m-5-5 5 5 5-5M5 19h14" />
            </svg>
            下载 Android 版
          </a>
          <Endpoint />
        </div>
        <Viewfinder />
      </section>
      <ol className="steps">
        {steps.map(([title, description], i) => <li className="rv" key={title}>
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
