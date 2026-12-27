# 撮訳 · 门户 / Showcase / README 施工交接

> [!IMPORTANT]
> 设计稿已经定好，都在 `prototype/marketing/`。你的工作是**把它们落进真实代码，并完成发布前的检查**，不需要重新设计。视觉有疑问时以原型为准；原型和本文冲突时以本文为准。

## 0. 设计稿清单

| 文件 | 内容 | 怎么看 |
|---|---|---|
| [portal.html](portal.html) | 门户首页 `/` 高保真原型（桌面 + 移动端，带取景 → 圈选 → 译文循环动效） | 浏览器直接打开；把窗口缩到 375 px 看移动端 |
| [phone.css](phone.css) · [phone.js](phone.js) | 共用的「手机取景器」组件：样式 + 标记 + 动效时间线 | 门户和海报都引用它 |
| [poster.html](poster.html) | 海报唯一源文件，`?preset=showcase / readme`，`&theme=light / dark` | 浏览器打开时带上参数 |
| [export.py](export.py) | 一键导出所有静态图（Edge/Chromium 无头截图 + Pillow 压缩） | `python prototype/marketing/export.py` |

已经导出的成品（**不用重做**，只需核对）：

| 文件 | 尺寸 | 用途 |
|---|---|---|
| `brand/satsuyaku.jpg` | 1600×1000，约 196 KB | 提交到 mygo.run/showcase |
| `brand/readme-hero.png` / `brand/readme-hero-dark.png` | 1280×640 | README 顶部横幅（浅色/深色自动切换） |
| `brand/social-preview.jpg` | 1280×640，约 114 KB | GitHub 仓库的社交分享预览图 |
| `brand/showcase-entry.yaml` | — | 追加到 showcase.yaml 的条目 |

---

## 1. 任务 A：门户首页落进 React（主任务）

**要改的文件**：`web/src/Home.tsx`、`web/src/portal.css`，`web/src/main.tsx` 只调顶栏样式。控制台（`/console`、`console.css`、`DeepSeek.tsx`、`Users.tsx`）**不要动**。

### 1.1 结构对照

| 原型里的结构 | React 落点 |
|---|---|
| `.top`（mark · 主页 · GitHub · 唯一胶囊） | `main.tsx` 现有的 `<header className="top">`。DOM 不变，只套用原型的样式：sticky、毛玻璃、滚动后出现底边线 |
| `.hero > .copy`：在线状态 / 三行标题 / 一句话介绍 / 下载按钮 / 实例地址 | `Home.tsx` 的 `Health`、`Endpoint` 组件保持现有逻辑，只换结构和样式 |
| `.stage`：灰色底板 + 光学刻度环 + 手机 + 左下步骤指示 | 新建 `Viewfinder` 组件（可以写在 `Home.tsx` 内，也可以单独建 `Viewfinder.tsx`） |
| `.steps`：三栏说明 01/02/03 | 替换现有的 `features` 列表，文案用原型里的 |
| `.foot` | 保留 |

### 1.2 Viewfinder 组件要点
1. **标记**：把 `phone.js` 里的 `html()` 模板改写成 JSX（`class` 改 `className`，`pathLength` 保持不变，`stroke-width` 这类属性改驼峰写法）。圈选路径 `INK` 原样复制，它的坐标已经对准菜单上「鯛の炙り刺身 九八〇円」这一列。
2. **样式**：`phone.css` 整段并入 `portal.css`。`--menu` 改成门户自己的图片地址（见下一条）。
3. **菜单底图**：`app/resources/menu.jpg` 是 1170×2532，正好是 390×844 屏幕的 3 倍。不要直接引用 `app/` 目录。导出一张 Web 用图，放到 `web/public/viewfinder.webp`：780×1688，质量约 80，目标 ≤ 150 KB。再加一张同尺寸 JPEG 作为兜底，用 CSS `image-set()` 或在 `<picture>` 里给出。
4. **动效时间线**（照搬 `phone.js` 的 `loop`）：`live 2200ms → 快门遮帘 → frozen 900ms → drawing 1500ms → loading 1000ms → result 3600ms → 循环`。
   - 用 `useEffect` 加 `setTimeout` 链驱动 `data-state`，卸载时必须清理。
   - 页面不可见（`document.hidden`）或组件滚出视口（IntersectionObserver）时暂停。
   - `prefers-reduced-motion: reduce` 时直接停在 `result`，不循环。
   - 左下步骤指示：`live`=取景；`frozen` 和 `drawing`=圈选；`loading` 和 `result`=译文。
5. **缩放**：手机按 390×844 的逻辑尺寸编写，用 CSS `zoom` 缩放。桌面端按舞台高度计算，`min(.86, (stageHeight - 64) / 868)`；≤980 px 时为 `.66`，≤560 px 时为 `.58`。
6. **无障碍**：舞台用 `<figure aria-label="取景、圈选、译文演示">`，内部的装饰元素全部 `aria-hidden`。动效不能抢焦点，也不能响应点击。

### 1.3 铁律（沿用上一版交接文档，原型已经遵守，落地时不能破坏）
1. 全页进入 `/console` 的入口**只有顶栏右上角一个胶囊**（未登录显示「登录」，已登录显示「控制台」，位于 `/console` 时不显示）。
2. **页面上不出现任何技术说明**：没有 API 路径，没有模型名，没有「不存图 / 合成上传」之类的解释小字。手机里的 UI 文案也一样（原型已经去掉）。
3. 保留三个实用控件：`GET /api/health` 在线胶囊（失败时显示「实例暂不可用」，并给胶囊加 `.off`，圆点改为空心、停止闪烁），唯一的主按钮「下载 Android 版」，实例地址一键复制（`location.origin`）。
4. 零运行时依赖：纯 React + 原生 CSS。`cd web && npm run build` 必须零报错，产物输出到 `../server/webdist`。

### 1.4 验收
- [ ] 在 1440×900、1280×800、768×1024、375×812 四个尺寸下都没有横向滚动条。375 宽时实例地址用省略号截断，「实例地址」四个字不换行。
- [ ] 首屏桌面端左右分栏，标题三行错位排列；移动端标题左对齐、不错位，手机在文字下方。
- [ ] 动效循环正常；切到别的标签页再回来，不出现状态错乱或计时器堆积。
- [ ] 开启「减少动态效果」后，直接显示结果卡片。
- [ ] `/api/health` 失败时能优雅降级；复制按钮显示「已复制 / 请手动复制」后 2 秒恢复。
- [ ] `npm run build` 通过，`server/webdist` 更新。

---

## 2. 任务 B：MyGo Showcase 投稿

成品已经导出，你只需**核对并准备 PR**：
1. 核对 `brand/satsuyaku.jpg`：1600×1000，小于 300 KB（当前约 196 KB），文件名全小写。
2. 拉取 `egoist/mygo-showcase`，**先读它的 `schema.json` 和 `scripts/check.ts`**，确认 `name` 是否允许中日文字符。不允许的话，把 `name` 改成 `"Satsuyaku"`，并把这件事告诉用户。
3. 图片复制为 `images/satsuyaku.jpg`，再把 `brand/showcase-entry.yaml` 的条目追加到 `showcase.yaml` 末尾，运行该仓库自带的检查脚本，确认通过。
4. PR 标题建议：`Add Satsuyaku`。**不要自行推送或提交 PR**，准备好后交给用户确认。

改海报只改 `poster.html`，然后运行 `python prototype/marketing/export.py`，所有图片会一起重新生成。脚本会自动把 showcase 图压到 240 KB 以内。

---

## 3. 任务 C：README

把 README 最顶部的 logo 区块（第一个 `<p align="center">…</p>`）**替换**为下面这段。横幅本身已经包含 logo 和标语，所以原来那行加粗的中文标语可以删掉，英文那行一句话简介保留：

```html
<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="brand/readme-hero-dark.png">
    <img src="brand/readme-hero.png" alt="撮訳 Satsuyaku — 拍下，圈出，即译。" width="100%">
  </picture>
</p>
```

- README 其余部分不动。编辑时注意**保持 UTF-8 编码**（在 Windows PowerShell 5 里用 `Get-Content` / `Set-Content` 默认会把中文写坏，请用编辑器或者显式指定 `-Encoding UTF8`）。
- `brand/social-preview.jpg` 需要用户自己在 GitHub 仓库的 **Settings → General → Social preview** 里上传，在交付说明里提醒用户。

---

## 4. 交付时请回报
1. 改动文件列表，以及 `npm run build` 的输出摘要。
2. 门户在四个尺寸下的截图。
3. showcase 检查脚本的结果，以及 `name` 字段的最终取值。
4. 需要用户手动完成的事项（上传社交预览图、确认并提交 PR）。
