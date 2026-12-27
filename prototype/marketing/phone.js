/* 撮訳 · shared phone markup. Fills every <div class="phone"> on the page.
   Exposes window.SatsuyakuPhone.loop(el) for the portal hero animation. */
(() => {
  const INK = 'M191.7 134.6Q188.2 124.3 184.5 117.5Q180.5 114.2 176.5 114.6Q172.4 118.7 168.5 126.4Q164.7 137.4 161.3 151.7Q158.2 168.8 155.7 188.5Q153.6 210.4 152.2 233.9Q151.3 258.6 151.1 284.1Q151.5 309.7 152.5 334.9Q154.0 359.3 156.0 382.2Q158.4 403.3 161.2 422.0Q164.4 438.1 167.7 451.1Q171.3 460.7 174.9 466.9Q178.7 469.3 182.4 468.0Q186.2 463.0 189.8 454.4Q193.2 442.3 196.5 427.0Q199.5 408.7 202.1 388.0Q204.3 365.0 206.0 340.5Q207.2 314.7 207.8 288.4Q207.7 262.0 207.1 236.0Q205.7 211.1 203.8 187.7Q201.3 166.3 198.2 147.4Q194.7 131.4 190.8 118.7Q186.7 109.4 182.4 103.9Q178.1 102.3 173.9 104.5'
  const ico = {
    clock: '<svg viewBox="0 0 24 24"><circle cx="12" cy="12" r="8.5"/><path d="M12 7.5V12l3 2"/></svg>',
    sliders: '<svg viewBox="0 0 24 24"><path d="M4 8h9M18 8h2M4 16h2M11 16h9"/><circle cx="15.5" cy="8" r="2.2"/><circle cx="8.5" cy="16" r="2.2"/></svg>',
    album: '<svg viewBox="0 0 24 24"><rect x="4" y="5" width="16" height="14" rx="2.5"/><path d="M4 15.5l4.5-4 4.5 4.5 2.5-2.5L20 17"/><circle cx="15.5" cy="9.5" r="1.3"/></svg>',
    undo: '<svg viewBox="0 0 24 24"><path d="M9 14L4 9l5-5"/><path d="M4 9h10.5a5.5 5.5 0 010 11H11"/></svg>',
    x: '<svg viewBox="0 0 24 24"><path d="M6 6l12 12M18 6L6 18"/></svg>',
    copy: '<svg viewBox="0 0 24 24"><rect x="8.5" y="8.5" width="11" height="11" rx="2.5"/><path d="M15.5 8.5V6.5a2 2 0 00-2-2h-7a2 2 0 00-2 2v7a2 2 0 002 2h2"/></svg>',
  }
  const html = (time) => `
  <div class="ph-screen">
    <div class="ph-photo"></div><div class="ph-grain"></div>
    <svg class="ph-ink" viewBox="0 0 390 844" aria-hidden="true"><path class="halo" pathLength="1" d="${INK}"/><path class="core" pathLength="1" d="${INK}"/></svg>
    <div class="ph-af"><i></i><i></i><i></i><i></i></div>
    <div class="ph-island"></div>
    <div class="ph-status"><span>${time}</span><i>
      <svg width="17" height="11" viewBox="0 0 17 11" fill="#fff"><rect y="7" width="3" height="4" rx=".7"/><rect x="4.5" y="5" width="3" height="6" rx=".7"/><rect x="9" y="2.5" width="3" height="8.5" rx=".7"/><rect x="13.5" width="3" height="11" rx=".7"/></svg>
      <svg width="25" height="12" viewBox="0 0 25 12"><rect x=".5" y=".5" width="21" height="11" rx="3.2" fill="none" stroke="#fff" opacity=".45"/><rect x="2" y="2" width="16" height="8" rx="1.8" fill="#fff"/></svg></i></div>
    <div class="ph-top"><span class="ph-btn ph-glass">${ico.clock}</span><span class="ph-lang ph-glass"><em>AUTO →</em>简体中文</span><span class="ph-btn ph-glass">${ico.sliders}</span></div>
    <div class="ph-hint ph-glass"><b></b>圈出要翻译的文字</div>
    <div class="ph-scan"></div>
    <div class="ph-bottom live"><span class="ph-sq ph-glass">${ico.album}</span><span class="ph-shutter"></span><span class="ph-zoom ph-glass">1×</span></div>
    <div class="ph-bottom frozen"><span class="ph-pill ph-glass">重拍</span><span class="ph-go">譯</span><span class="ph-r"><span class="ph-glass">${ico.undo}</span><span class="ph-glass">${ico.x}</span></span></div>
    <div class="ph-sheet">
      <div class="ph-handle"></div>
      <div class="ph-meta"><span>自动识别 → 简体中文</span><span>0.9 s</span></div>
      <div class="ph-src" lang="ja">鯛の炙り刺身　九八〇円</div>
      <div class="ph-rule"></div>
      <div class="ph-dst"><span>炙烤鲷鱼刺身 · 980 日元</span><i class="ph-copy">${ico.copy}</i></div>
      <div class="ph-acts"><span>继续圈选</span><span>拍下一张</span></div>
    </div>
    <div class="ph-curtain"></div>
  </div>`

  document.querySelectorAll('.phone').forEach(el => {
    el.innerHTML = html(el.dataset.time || '9:41')
    el.dataset.state = el.dataset.state || 'live'
  })

  const sleep = ms => new Promise(r => setTimeout(r, ms))
  async function loop(el) {
    if (matchMedia('(prefers-reduced-motion: reduce)').matches) { el.dataset.state = 'result'; return }
    const curtain = el.querySelector('.ph-curtain')
    for (;;) {
      el.dataset.state = 'live'; await sleep(2200)
      curtain.classList.remove('snap'); void curtain.offsetWidth; curtain.classList.add('snap')
      await sleep(120); el.dataset.state = 'frozen'; await sleep(900)
      el.dataset.state = 'drawing'; await sleep(1500)
      el.dataset.state = 'loading'; await sleep(1000)
      el.dataset.state = 'result'; await sleep(3600)
    }
  }
  window.SatsuyakuPhone = { loop }
})()
