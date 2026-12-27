import { useEffect, useState } from 'react'

export const repository = 'https://github.com/shinnjyuu/satsuyaku'

function Health() {
  const [status, setStatus] = useState('SATSUYAKU')
  useEffect(() => {
    const controller = new AbortController()
    async function check() {
      try {
        const response = await fetch('/api/health', { signal: controller.signal })
        const data = await response.json()
        if (!response.ok || !data.ok || !data.version) throw new Error()
        setStatus('实例在线 · v' + data.version)
      } catch {
        if (!controller.signal.aborted) setStatus('实例暂不可用')
      }
    }
    check()
    return () => controller.abort()
  }, [])
  return <span className="health" role="status"><i className="dot" />{status}</span>
}

function Endpoint() {
  const [feedback, setFeedback] = useState('')
  useEffect(() => {
    if (!feedback) return
    const timer = setTimeout(() => setFeedback(''), 2000)
    return () => clearTimeout(timer)
  }, [feedback])

  async function copy() {
    try {
      await navigator.clipboard.writeText(location.origin)
      setFeedback('已复制')
    } catch {
      setFeedback('请手动复制')
    }
  }

  return <div className="endpoint">
    实例地址<code>{location.origin}</code>
    <button onClick={copy} aria-live="polite">{feedback || '复制'}</button>
  </div>
}

function Preview() {
  return <figure className="preview" aria-label="取景翻译示例">
    <span className="auto">AUTO → 简体中文</span>
    <div className="finder" lang="ja">
      <b>お品書き</b>
      <span>鯛の炙り刺身　九八〇円</span>
      <span>出汁巻き玉子　五八〇円</span>
      <svg viewBox="0 0 100 260" aria-hidden="true">
        <defs><path id="ink" d="M68 21 C46 -5 19 20 16 81 S12 213 37 241 C63 269 83 213 84 141 S79 6 48 11" /></defs>
        <use href="#ink" stroke="white" strokeWidth="10" />
        <use href="#ink" stroke="black" strokeWidth="5" />
      </svg>
    </div>
    <figcaption>
      <div>自动识别 → 简体中文<span>0.9 s</span></div>
      <p lang="ja">鯛の炙り刺身　九八〇円</p>
      <strong>炙烤鲷鱼刺身 · 980 日元</strong>
    </figcaption>
  </figure>
}

const features = [
  ['开屏即拍', '启动直入相机取景，免去跳转与二次确认。'],
  ['落笔即译', '原图自由圈选目标文字，自动识别任意源语言。'],
  ['私有可控', '独立实例部署，支持客户端应用内检查更新。'],
]

export function Home() {
  return <>
    <main>
      <section className="hero">
        <div>
          <Health />
          <h1>拍下，圈出，即译。</h1>
          <p>随身光学取景翻译工具。打开即达取景器，指尖圈出画面中的文字，即刻呈现准确译文。</p>
          <div className="actions">
            <a className="cbtn solid" href={repository + '/releases/latest'}>
              <svg className="ico" viewBox="0 0 24 24" aria-hidden="true">
                <path d="M12 3v12m-5-5 5 5 5-5M4 15v5h16v-5" />
              </svg>
              下载 Android 版
            </a>
          </div>
          <Endpoint />
        </div>
        <Preview />
      </section>
      <ol className="features">
        {features.map(([title, description], i) => <li key={title}>
          <h2><span>0{i + 1}</span>{title}</h2>
          <p>{description}</p>
        </li>)}
      </ol>
    </main>
    <footer className="foot">撮訳 Satsuyaku · Apache-2.0 · <a href={repository}>github.com/shinnjyuu/satsuyaku</a></footer>
  </>
}
