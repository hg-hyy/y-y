# MyGo 生态工作区调研报告

- 调研对象：`D:\github\mygo` 下 11 个仓库，共约 103 万行代码
- 调研日期：2026-12-16
- 调研方式：静态阅读 + 行数/依赖/CI 实测 + 一次真实构建验证；未修改任何仓库源码
- 证据分级：【实测】本机跑出的数据；【源码】直接读到的代码/配置；【自述】README 或文档声称、未独立验证；【推断】由用法反推

---

## 0. 摘要（结论先行）

1. **`D:\github\mygo` 不是 MyGo 框架本体，而是一个围绕它建立的"参考仓库集"**：6 个 MyGo 原生应用/组件库（cove、kero、zfm、repi、MujicaUI、onevra）+ 1 个邻近框架应用（nsgo-onegit）+ 1 个 Electron 对照物（adar）+ 3 个 AI 框架（agent-framework-go、FreeHand、deep-eye）。框架本体 `github.com/egoist/mygo@v0.11.1` 已在本机模块缓存中取证：**1,288 个非测试 Go 文件 / 411,050 行**【实测】。

2. **MyGo 的真实定位是"Go 原生 GPU 桌面应用工具箱"，且已不是纯原生 UI 框架**。v0.11 同时支持两条前端路线：① 原生 UI（`ui` 包自绘，811 个导出函数）；② Go 后端 + TS/Vite 前端（WebView，`mygo.config.ts` 的 `devUrl`/`frontendDist`，见 mygo `docs-zh/frontend.md`）【源码】。外加 Android/iOS 目标、24 个官方插件、原生模块（Swift/Kotlin/Rust/Zig）。

3. **能力覆盖面比"自绘 UI"这四个字大得多**：窗口/多窗口/隐藏标题栏/毛玻璃、原生菜单与托盘、全局快捷键、通知与 Dock 角标、剪贴板与原生拖放、文件对话框、系统 Shell、代码编辑器、Diff 视图、Markdown、终端（libghostty-vt）、WebView + 内容拦截、图表、视频、着色器、SQLite、生物识别、相机、地图、推送……证据见 §3.2 与附录 A。

4. **框架的"缺口"同样清晰**：没有应用级状态管理/ORM、没有内建路由以外的导航范式、没有沙箱、没有跨应用语义化持久层（官方 `plugins/sqlite` 存在，但 4 个应用——cove/kero/zfm/repi——全部自建 JSON + 原子写，无一使用）。所以这 11 个仓库最有价值的不是"功能清单"，而是**在框架缝隙里长出来的工程模式**（§7）。

5. **工程密度最高的三个仓库**：cove（168k 行 Go，131 个测试文件，1012 个用例）、zfm（57k 行，96 个测试文件，测试/生产 ≈ 1:2）、agent-framework-go（242k 行，204 个测试文件，测试:实现 ≈ 1.6:1，CI 四平台 `-race -shuffle`）【实测】。

6. **质量反差极大**：MujicaUI 有 620 个测试文件 + 2,044 张黄金快照，但**没有任何 CI workflow**；deep-eye 有 30k 行却没有 CI、没有 conftest、合规 JSON 目录缺失；repi 没有 LICENSE 文件【实测/源码】。

7. **版本阶梯天然构成 MyGo 的 API 演进样本**：repi v0.7.4 → MujicaUI v0.8.3 → kero v0.9.1 → onevra v0.10.0 → zfm v0.11.1 → cove v1.0.0-beta.2；GOPROXY 上 MyGo 已到 **v1.0.0-beta.13**【实测】。

8. **一个需要纠正的常见误判**：不能因为 "zfm 不用托盘/全局快捷键" 就推断"框架没有"。实际 `mygo.NewTray`（`modules.go:923`）与 `mygo.GlobalShortcut`（`modules.go:692`）都在框架内，kero 正在用（`kero/tray.go:70`、`kero/quick.go:70`）【源码，已交叉验证】。

9. **本机可跑性**：Windows 10 + 现成 Go 1.23.3 可直接编译 MyGo 应用——**zfm 实测构建成功：196.4 秒 / 32.3 MB 单文件 exe**（自动拉取 go1.27.4 toolchain + 依赖）【实测】。构建不是障碍，障碍在使用侧（GTK3、Python/PyTorch、Node、macOS+Xcode 等）。

10. **若目标是"用 MyGo 做自己的桌面应用"，最优学习顺序**：zfm（分层与持久化）→ kero（daemon + 线协议 + 多窗口）→ cove（agent 适配层 + 远程/移动通道）→ MujicaUI/onevra（组件与主题）→ cove/onevra 的测试基建。

---

## 1. 调研范围与方法

### 1.1 范围

| 类别 | 仓库 | 与 MyGo 的关系 |
|---|---|---|
| MyGo 原生应用 | cove、kero、zfm、repi | 直接依赖 `github.com/egoist/mygo` |
| MyGo 组件库 | MujicaUI、onevra | 构建在 `mygo/ui` 之上 |
| 邻近框架应用 | nsgo-onegit | 依赖 `github.com/nsgo-dev/nsgo`（NSH 的 Go 移植），**不是 MyGo** |
| 非 Go 对照 | adar | Electron + React，**0 个 .go 文件** |
| AI 框架 | agent-framework-go、FreeHand、deep-eye | 与 MyGo 无技术耦合，属"能力参考" |

### 1.2 方法

- **规模实测**：递归统计各仓库 `.go/.ts/.tsx/.py/.js/.rs` 行数（含空行），排除 `.git`；测试文件单独计数。
- **框架取证**：构建 zfm 时 MyGo v0.11.1 被下载到 `D:\CS\go\pkg\mod\github.com\egoist\mygo@v0.11.1`，据此核对框架真实 API 与文档，而非只依赖二手结论。
- **交叉验证**：同一能力要求至少两条独立证据（框架源码 + 应用调用点）。本文已修正一处子调研的推断错误（托盘/全局快捷键）。
- **构建实测**：`go build -o %TEMP%\zfm-test.exe ./cmd/zfm`（GOTOOLCHAIN=auto），记录耗时、产物大小、退出码。
- **未做**：未运行 GUI、未跑任何仓库的完整测试套件、未联网抓取 GitHub issue/star。

---

## 2. 仓库全景与量化基线

### 2.1 总览

```
D:\github\mygo  (~1.03M 行代码, 11 repos)
│
├─ MyGo 原生应用 ─────────────────────────────────────────────┐
│  cove      AI coding agent 工作台（worktree 隔离 + 移动端）  │ 168k 行 Go
│  kero      coding agent 终端（kerod daemon + 远程主机）      │  68k 行 Go
│  zfm       文件管理器（零 WebView，四层架构）                │  58k 行 Go
│  repi      英语听力训练器（本地 TTS + 卡拉OK + 生词本）      │  14k 行 Go
├─ MyGo 组件库 ───────────────────────────────────────────────┤
│  MujicaUI  488 组件 / 宫廷哥特风 / 黄金快照                  │ 152k 行 Go
│  onevra    主题化中性风 / Lucide / 玻璃与着色器              │  93k 行 Go
├─ 邻近范式 ──────────────────────────────────────────────────┤
│  nsgo-onegit  worktree 为中心的原生 Git 客户端（NSGo）       │  43k 行 Go
│  adar         Electron 版 Git GUI + Claude/Codex 协作        │  95k 行 TS
├─ AI 框架 ───────────────────────────────────────────────────┤
│  agent-framework-go  MAF 的 Go 实现（workflow/checkpoint）   │ 242k 行 Go
│  FreeHand            1 个 bash 工具 + 202 词 prompt          │  66k 行 Py/JS
│  deep-eye            AI 渗透测试编排（71 项检查）            │  30k 行 Py
└─────────────────────────────────────────────────────────────┘
```

### 2.2 量化基线【实测】

| 仓库 | 定位 | 主语言 | 文件数（除 .git） | 代码行 | 测试文件 | MyGo 版本 | 许可 | 最近提交 | CI 跑测试 |
|---|---|---|---:|---:|---:|---|---|---|---|
| cove | 多 agent × worktree 工作台 | Go | 661 | 168,179 | 131 Go | v1.0.0-beta.2 | MIT | 2026-12-15 | 是（三平台） |
| agent-framework-go | 微软 Agent Framework Go 版 | Go | 716 | 242,372 | 204 Go | — | MIT | 2026-12-15 | 是（4 平台 ×2 版本） |
| MujicaUI | 组件库（488 组件） | Go | 3,990 | 152,281 | 620 Go | v0.8.3 | MIT | 2026-11-10 | **否（无 workflow）** |
| adar | Electron Git GUI | TS/TSX | 724 | 95,444 | 134 TS | — | MIT | 2026-12-15 | 是 |
| onevra | 组件库 + 主题 | Go | 777 | 92,788 | 181 Go | v0.10.0 | MIT | 2026-11-26 | **否** |
| kero | agent 终端 | Go | 605 | 67,828 | 126 Go | v0.9.1-伪版本 | MIT | 2026-12-07 | 部分（仅 internal） |
| FreeHand | 极简 agent harness | Python | 335 | 66,298 | 154 Py | — | MIT | 2026-12-13 | 是（分片） |
| zfm | 文件管理器 | Go | 377 | 58,130 | 96 Go | v0.11.1 | **AGPL-3.0** | 2026-12-14 | **否（仅 vet）** |
| nsgo-onegit | 原生 Git 客户端 | Go | 156 | 42,582 | 36 Go | NSGo v0.6.0 | MIT | 2026-12-13 | **否（无 workflow）** |
| deep-eye | AI 渗透测试 | Python | 315 | 30,257 | 37 Py | — | MIT | 2026-10-06 | **否（无 workflow）** |
| repi | 听力训练器 | Go | 156 | 13,693 | 30 Go + 5 Kotlin | v0.7.4 | **无 LICENSE** | 2026-12-11 | 仅 Linux |

> 口径说明：代码行为按扩展名统计的物理行（含空行/注释）；测试文件数为 `*_test.go`、`test_*.py`、`*.test.ts` 的数量。MyGo 版本取自各仓库 `go.mod`。

### 2.3 三条值得注意的分布特征

- **规模与"是否自研 UI"强相关**：cove 的 168k 行里 79.5k 行是 `internal/ui`；MujicaUI 的 152k 行几乎全是组件。反过来，repi 只写 5k 行视图就做出了完整产品——框架的"即时模式"确实能压缩 UI 代码量。
- **测试密度两极**：agent-framework-go 测试行 148,882 / 实现 93,468（1.6:1）；deep-eye 是 4,247 / 26,010（0.16:1）。
- **CI 覆盖与仓库声量无关**：MujicaUI（2044 张快照）和 nsgo-onegit（零 CI）是两个极端；zfm 明确"CI 不跑单测，只 vet + 交叉编译"（`.github/workflows/release.yml`）。

---

## 3. MyGo 框架：特性与能力盘点

> 本章以框架本机源码 `mygo@v0.11.1` 为主证据，以 6 个应用的真实调用点为交叉证据。行号均指该版本源码或对应仓库当前工作树。

### 3.1 定位与三种形态

MyGo 不是"Go 版 Electron"，也不是"Go 版 Qt"，它同时提供三条交付形态：

| 形态 | 实现 | 证据 |
|---|---|---|
| **原生 GPU UI**（主形态） | 自绘布局 + Metal / D3D11 / OpenGL 后端，无 WebView、无 cgo | `internal/gpu/{metal,d3d11,gl}`；cove README「zero WebView, zero Electron, CGO_ENABLED=0」 |
| **Web 前端窗口** | 内嵌 WebView，`mygo://localhost`（Win 为 `http://mygo.localhost`）提供前端产物；`mygo dev` 代理到 Vite | `docs-zh/frontend.md`、`window.go` 的 `Page()`/`LoadURL`、`internal/webview2` |
| **移动端** | Android/iOS host + wire 协议 + `ui/mobile` | `internal/mobile/{android,ios,wire}`；cove `mobile/` 用同一套 REST/SSE |

框架本体规模：**1,288 个非测试 Go 文件 / 411,050 行**（不含 examples）【实测】；根包 ~160 个源文件，按能力切分为 `app.go`、`window.go`、`menu.go`、`dialog.go`、`webview.go`、`document*.go`、`watch*.go`、`pdf.go`、`updater.go`、`modules.go` 等。

### 3.2 能力域矩阵（12 域）

「框架提供」列均有源码坐标；「生态实证」列是该能力在生产仓库中的真实用法。

#### ① 应用生命周期与单实例

| 框架提供 | 源码 | 生态实证 |
|---|---|---|
| `App.Run/WhenReady/Quit`、前后台/激活/退出钩子 | `app.go`、`events.go` | cove `main.go:302,350`；kero `main.go:103-126` |
| 单实例锁 + 第二实例回调 | `single_instance.go` | kero `main.go:77,102` |
| 激活策略（无 Dock 图标）、崩溃上报 | `active.go`、`crash.go` | kero `main.go:128-130` |
| 深链 / 打开文件 / 恢复 | `deeplink.go`、`appfile*.go`、`restore.go` | zfm `main.go:150`（`OnOpenFile`） |

#### ② 窗口系统

| 框架提供 | 源码 | 生态实证 |
|---|---|---|
| 多窗口、min/max 尺寸、StateKey 位置记忆 | `window.go:590`、`window_state.go` | kero 三窗口（主窗/设置/quick）；zfm `main.go:415-428` |
| 隐藏标题栏（`TitleBarHidden` / `HiddenInset`）、红绿灯位置、标题栏高度、隐藏窗口按钮、自动隐藏菜单栏 | `window.go`（WindowOptions） | kero `platform.go:97-112`；zfm `tabbar.go:25` |
| 毛玻璃/材质（Vibrancy） | `vibrancy.go`、`corners_*.go` | kero `main.go:160`、`app.go:1027`；onevra `shells/sidebar/shell.go:192-213` |
| 主线程写模型 `win.Update(fn)` | `window.go` | cove `main.go:35-39`、AGENTS.md「Never block the UI frame」 |
| 窗口内 WebView、页面事件/内容规则 | `webview.go`、`content_rules.go` | kero `browser.go:75`、`adblock.go`（50,000 条规则上限） |

#### ③ 菜单、托盘、通知、快捷键

| 框架提供 | 源码 | 生态实证 |
|---|---|---|
| 原生菜单 + 系统 Role + 加速键 + 勾选/单选 + 运行时替换 + SVG/位图菜单图标 | `menu.go:225`、`menu_icon_svg.go:49`、`menu_text.go` | cove `main.go:64-70`；kero `actions.go:288-311`；zfm `cmd/zfm/menu.go:39-215` |
| 托盘（模板图标/彩色图标 + 菜单） | `modules.go:923` | kero `tray.go:70` |
| 系统级全局快捷键注册/注销 | `modules.go:692` | kero `quick.go:64-72` |
| 桌面通知 + 点击路由 + 清除 | `modules.go:1178` | cove `notifications.go:164`；kero `app.go:392-404` |
| Dock 角标/弹跳、跳转列表、缩略图工具栏、任务栏进度 | `badge_other.go`、`jumplist.go`、`thumbbar_other.go` | kero `app.go:448,464` |

#### ④ 系统集成

| 框架提供 | 源码 | 生态实证 |
|---|---|---|
| 文件对话框（Open/Save/目录/过滤器/Parent） | `dialog.go:15` | cove `attachments.go:242`；repi `export_view.go:69-75`；zfm `main.go:440` |
| 剪贴板：文本 / 文件列表 / URI 列表 / PNG，含格式探测 | `clipboard.go`、`clipboard_watch.go` | cove `attachments.go:176`；zfm `main.go:393-402` |
| 原生拖放（多格式、多操作、拖拽源/目标） | `drag.go` | zfm `ui/dragdrop.go:21-23,249-257,332`（macOS 直写 `NSURL`、Windows `CF_HDROP`、Linux `text/uri-list`） |
| Shell：打开路径、在文件夹中显示、回收站、文件图标、类型图标、已安装应用 | `modules.go:31`（`ShellModule`，:174 `InstalledApps`） | zfm `main.go:382-413`；kero `platform.go:26-28` |
| 系统电源空闲时间、现在播放、屏幕查询 | `power.go:20`、`nowplaying.go`、`modules.go:303` | kero `app.go:137` |
| 系统主题跟随（Light/Dark/System）与更新回调 | `modules.go:432` | kero `main.go:86`；zfm `main.go:497-505` |
| 密钥存储、权限、cookies、下载、文件监听（含 inotify/kqueue/ReadDirectoryChangesW） | `secrets.go`、`permissions.go`、`cookies.go`、`downloads.go`、`watch*.go` | zfm `core/watch.go:71`；cove 文件树刷新 |

#### ⑤ 渲染与布局

| 框架提供 | 源码/文档 | 生态实证 |
|---|---|---|
| 布局原语：Row/Column/Box/Grid/Split/Scroll/Spacer/Center/Fill/Grow/Shrink | `ui/*.go`（811 个导出函数） | repi `view.go` 全篇链式修饰；zfm `filelist.go:107` |
| Flex/Grid/FitContent/Fr/Absolute/Percent | `ui.FitContent`、`ui.Fr`、`ui.Grid` | MujicaUI `chat/cost_estimator.go:60`；onevra `components/table.go:309` |
| 自绘：Painter/Path/渐变/阴影/遮罩/设备像素吸附 | `ui/drawing` 文档、`p.Scale()` | MujicaUI `internal/paint.go:13-42`；zfm `workspace.go:191` |
| 图片：解码/缩放解码/ImageSize/GIF/APNG/EXIF 方向/覆盖与包含 | `ui.DecodeBitmap`、`NewGIFDecoder`、`NewAPNGDecoder` | cove `imagecache.go:131-145`；zfm `thumb_cache.go:447,603` |
| SVG 解析与图标 | `ui.ParseSVG`、`MustParseSVG` | 6 仓库全用；zfm 65 个 Tabler 图标 `sync.Once` 缓存 |
| 文本整形与度量（按容器宽度换行、字号自适应） | `ui.ShapeText`、`Painter.MeasureText` | repi `bigscreen.go:181-199`（二分字号）；MujicaUI `chart/chart_crosshair.go:70` |
| 字体注册/系统字体枚举/OpenType 特性 | `ui.RegisterFont`、`FontFamilies` | cove `fonts.go:31`；onevra 用 `tnum` 等宽数字 |
| 动画：弹簧/时间曲线/关键帧/姿态/颜色过渡/内容数值过渡/帧循环/ReduceMotion | `ui.Animate`、`SpringOptions`、`OnFrame`、`Loop` | cove `components/motion.go:214,286`；kero `panes.go:372`；onevra `card_stack.go:127-131` |
| GPU 着色器（自定义片元） | `ui/shader` | onevra `components/shaders/shaders.go:125` |

#### ⑥ 交互与控件

| 框架提供 | 生态实证 |
|---|---|
| 全套原生控件：Button/Checkbox/Radio/Switch/Slider/RangeSlider/Rating/Select/Combobox/Autocomplete/Segmented/Stepper/NumberInput/DecimalInput/DateInput/TimeInput/ColorPicker/TokenField/SearchField | repi `view.go:209-211,348-382`；MujicaUI 全部自绘于 `*Base` 之上；onevra 组合封装 |
| 虚拟化列表/表格/网格（List/Table/GridView + 状态对象） | cove `sidebar.go:169`；zfm `filelist.go:107-140`；onevra `table_virtualized.go:26` |
| 滚动状态外置、`TrackScroll`、`ScrollIntoView` | cove `tabs.go:91-146`；zfm `scroll_jump.go:125` |
| 文本输入（单行/多行/大文档 buffer，IME 组合态不丢） | cove `chat.go:1408`；MujicaUI `input/text_input.go:62-159` |
| 快捷键作用域绑定、焦点句柄、上下文菜单、Popover/Dialog/Tooltip/Toast | cove `chat.go:3618`；kero `panes.go:19-29`；zfm `ui/app.go:1001-1108` |
| 无障碍（Role/Label/Description/FocusVisible）与 RTL | MujicaUI `input/text_input.go:165`；mygo `docs-zh/ui/accessibility.md`、`right-to-left.md` |

#### ⑦ 富内容：编辑器、Diff、Markdown、图表、终端、视频

| 能力 | 框架 | 生态实证 |
|---|---|---|
| 代码编辑器（行号、语法、只读、主题） | `ui/editor` | zfm `editor_modal.go:73-154`；cove `model.go:123` |
| Diff 视图（Unified/Split、行选中） | `ui/editor.DiffView`（`docs-zh/ui/diff-viewer.md`） | cove `diffpanel.go:317-353` |
| Markdown（流式渲染、代码块扩展、行内对象、Math） | `ui/markdown` + `parser` | cove `chat.go:1954,2009`；zfm `editor_preview.go:93` |
| 图表（标度/坐标轴/图例/刷选/导出） | `ui/chart` | onevra `components/chart/cartesian.go:58-145`；MujicaUI 56 种图自绘于 Painter |
| 终端（libghostty-vt：PTY/镜像/主题/缩放） | `plugins/terminal` | cove `app.go:1913`；kero 全仓（daemon 持有 PTY，客户端 mirror） |
| 视频播放 | `ui/video`、`NewEngineVideoPlayer` | MujicaUI `media` 包；mygo `examples/video` |
| 音频解码（WAV 内置 + mp3/flac/vorbis/aac/mp4 子包） | `audio/*` | zfm `core/audio.go:7-13`；repi `internal/player/audio.go` |
| PDF 文本抽取 | `pdf.go`、`pdf_text_darwin.go` | 未见生态使用（框架新能力）【推断】 |

#### ⑧ 路由、文档与状态

| 能力 | 框架 | 生态实证 |
|---|---|---|
| 路由器 | `ui.NewRouter`（`ui/navigation`） | MujicaUI `navigation/navigation_menu.go:34` |
| 文档模型（多文档、恢复、监听、最近文档） | `document*.go`、`recent_docs.go` | zfm 用自研 tab 模型，未用框架文档层【推断】 |
| 响应式状态（Signal/Memo/Effect/Dynamic） | `ui.Signal`、`ui.Effect`、`ui.DynamicOn` | cove `signals.go:19-40,818`（分片 revision 细粒度重渲染） |
| 会话/状态持久化 | `session.go`、`session_state.go`、`keepstate` | kero `settings.json` 双端共享；zfm 5 份 JSON |

#### ⑨ 插件体系（24 个官方插件）

`automation`、`background`、`biometrics`、`camera`、`fetch`、`game`、`glass`、`imagepicker`、`loading`、`location`、`maps`、`permissionflow`、`preferences`、`purchases`、`push`、`render`、`sensors`、`sfsymbols`、`sqlite`、`terminal`、`updater`、`videoplayer`、`watch`、`websocket`【源码，`plugins/` 目录】。

生态实证：kero `mygo.Use(native.Plugin)` + `plugins/updater` + `plugins/glass`；onevra 大量 `glass.*`（Blur/Glass/ScrollEdge）与 `shader`；zfm `plugins/updater/native` + `audio/mp3|flac|vorbis` 副作用注册。

#### ⑩ 构建、打包、分发、更新

| 能力 | 证据 |
|---|---|
| `mygo.json` 声明式工程（name/slug/identifier/version/icon/main/out/i18n/updates/macos/linux/windows） | kero `mygo.json`、zfm `mygo.json` |
| `mygo` CLI：`init / install-skills / vet / migrate-ui / generate / i18n check / dev / build / native / keygen / devices / publish / doctor / version` | `mygo@v0.11.1/cmd/mygo/main.go` 的 usage 常量 |
| 打包产物：mac `.app`+`.dmg`（含公证）、Win `.exe`+NSIS 安装包、Linux 二进制+`.desktop`+deb/rpm/PKGBUILD+`install.sh` | `docs-zh/distribution.md`；zfm `release.yml` 逐项断言 |
| 交叉编译：`CGO_ENABLED=0`，任意机器可编任意平台；`darwin/universal` | `docs-zh/distribution.md` |
| 增量更新 + Ed25519 签名 + 公钥内置 + SHA-256 校验 | `updater.go:58`、`plugins/updater`；kero `internal/update/update.go`；zfm `mygo.json:9-13` |
| i18n：CLDR 目录 + `mygo generate` 生成 catalog + 内置 ja/zh-Hans/zh-Hant | `i18n/`、`locales/`；cove 8 语言；zfm `SetLanguages` |
| TypeScript 绑定生成（Go 服务 → TS 客户端） | `typescript.go:21`、`packages/cli`、`bridge.go` |

#### ⑪ 测试与自动化

| 能力 | 证据 |
|---|---|
| 无头渲染测试器 `ui.NewTester(view,w,h)` + 按键/点击/像素/帧推进 | cove `app_test.go:36`；zfm `ui/app_test.go:39`；repi `e2e_test.go:69` |
| 黄金快照（框架自带 `ui/golden`） | MujicaUI `internal/snaptest`（2,044 张） |
| 自动化 CLI（驱动真实 app：点击/输入/截图） | `plugins/automation`、`internal/automationcli`；kero 的 `kero` CLI 供 agent 驱动 |

#### ⑫ 移动端与原生模块

| 能力 | 证据 |
|---|---|
| Android/iOS 目标 + wire 协议 + 设备/模拟器列举 | `internal/mobile/*`、`mygo devices` |
| 原生模块（Swift/Kotlin/Rust/Zig，`mygo native`） | `native/`、`cmd/mygo` usage；`examples/native-module` |
| 移动端专用 UI 子包 | `ui/mobile` |

### 3.3 版本阶梯：从 6 个仓库读出 API 演进

| 版本 | 使用仓库 | 该版本可见的能力面 |
|---|---|---|
| v0.7.4 | repi | 基础窗口/控件/Modal/PopoverMenu/ShapeText/主题注入；无 editor/markdown/transfer/updater 使用 |
| v0.8.3 | MujicaUI | `*Base` 无样式基类成熟（自绘组件库可行）；RichText/Router/GridView 可用 |
| v0.9.1(伪版本) | kero | 托盘、全局快捷键、WebView + 内容规则、多窗口、Vibrancy、glass 插件 |
| v0.10.0 | onevra | 玻璃材质/着色器/Lucide 全量/图表标度/i18n 直通 |
| v0.11.1 | zfm | editor/markdown/transfer/updater/audio 解码器/`mygo.json` 全链路打包 |
| v1.0.0-beta.2 | cove | Signal/Memo/Effect、DiffView、Markdown 流式、终端插件、Split、`ui.NewTester` |
| v1.0.0-beta.13 | （GOPROXY 最新） | 未在本工作区取证 |

**结论**：MyGo 在 v0.7→v1.0 的一年内补齐了"组件库可建、终端可嵌、更新可签、打包可发布"四件事；`v1.0.0-beta` 的核心增量是**声明式状态（Signal）+ 富内容（Diff/Markdown/终端）**，这恰好是 AI 类应用最需要的两块。

### 3.4 能力边界：框架明确不提供什么

| 缺口 | 证据/后果 | 各仓库的绕法 |
|---|---|---|
| **持久化层**（无 ORM；`plugins/sqlite` 是可选插件） | cove 用原子 JSON + 只读导入外部 SQLite（`extsync/sqlite.go`，注释明确「never modified」） | zfm 5 份 JSON + `.bad` 隔离；kero 单 `settings.json` 双端共享；repi `materials.json` + flock |
| **应用级状态管理** | 框架给 Signal，但跨进程/跨窗口一致性要自建 | kero 用 daemon 作唯一事实源；cove 用 Journal 重放 |
| **沙箱/权限隔离** | 命令以用户权限执行（FreeHand 同理，见 §5） | 无（cove 用进程组 + 取消；kero 用 PTY 会话） |
| **跨平台"系统级接管"** | 需平台特化 | zfm macOS 接管 Finder（`takeover_darwin.go`），Windows 明确不做 |
| **后端服务化** | 无内建 HTTP/daemon 模板 | cove `cove serve`、kero `kerod`、repi `repi serve` 各自实现 |
| **视觉回归门禁** | 有 golden API，但无 CI 模板 | MujicaUI 自建子进程快照；onevra 只做像素采样 |

---

## 4. 六个 MyGo 仓库逐一剖析

### 4.1 cove —— 多 AI Agent × Git worktree 工作台

**定位**：把本地 CLI coding agent（16+ 种：Claude Code、Codex、Gemini、OpenCode、Copilot、Qwen、Cline…）按 worktree 隔离并行运行，桌面 + headless + iOS/Android 三端【自述，README.md:27-63】。

**规模**：388 个 Go 文件 / 168,179 行；`internal/ui` 133 文件 79,558 行、`internal/agent` 117 文件 40,877 行、`internal/bots` 20 文件 14,732 行；131 个测试文件、1,012 个用例【实测/源码】。

**架构**（GUI + 后台 serve 双进程）：

```
cove(GUI) ──HTTP over unix socket──▶ cove serve (core.Engine)
  │ main.go:249-353                     │ internal/core/engine.go:47
  ├─ internal/ui        (79.5k 行)      ├─ Thread/Worktree/Approval 状态机
  ├─ internal/components (领域无关 kit)  ├─ Journal 重放（崩溃恢复）
  ├─ internal/agent     (16+ CLI 适配)   └─ /api/v1/* REST+SSE
  ├─ internal/git        (exec git/gh)
  └─ internal/updater    (SemVer+流式 SHA-256)
```

**值得复用的实现**：
1. **主线程只做状态**：`main.go:333-348` 把终端库解压、PATH 探测、CLI 检测全部推到窗口可见之后；`AGENTS.md` 把 `app.Win.Update(func(){})` 写成硬规则。
2. **分片 revision 细粒度重渲染**：`signals.go:19-40` 为 sidebar/panes/chat/diff/settings 各维护一个 `*ui.Signal[int]`，配合 `ui.DynamicOn`（`app.go:2627`）只重建受影响子树——这是 79k 行 UI 仍能保持帧率的关键。
3. **turn 所有权与 UI 解耦**：`core/journal.go:11-19` 明确「Cancelling Watch must never cancel the provider turn」，桌面关窗/切 host 都不会杀掉正在跑的 agent。
4. **整棵进程树取消**：`agent/proc_unix.go:12-25` `Setpgid` + `kill(-pid)`；Windows 用 Job Object。
5. **终端 DLL 版本化缓存**：`terminal.go:24-52` 用 SHA-256 做目录名缓存 ghostty DLL，规避 Windows 上"旧进程占用 DLL 无法更新"。

**门槛**：Go 1.27.3；Windows/macOS/Linux 三平台 CI 全跑 `go test ./...`；运行时需 `git`（必须）、`gh`（PR）、至少一个 agent CLI。

**局限**：`internal/ui` 是 79.5k 行的"上帝包"；远程模式显式禁用终端/附件/本地编辑器等（`README.md:165`）；无 `mygo.json`，打包靠自研 shell/PowerShell 脚本，与 kero 的 `go tool mygo build` 路线分叉。

---

### 4.2 kero —— 给 coding agent 用的终端

**定位**：会话跑在 `kerod` daemon 里，关窗不退；侧栏按项目分组并显示 working/waiting/idle/error/exited；可被 agent 通过 CLI 驱动【自述，README.md:3-11】。

**规模**：276 个 Go 文件 / 67,828 行（root `package main` 85 文件 25,285 行 + `internal` 188 文件 33,639 行）；126 个测试文件、583 个用例【实测】。

**架构**（GUI / CLI / daemon 三态，同一二进制）：

```
kero GUI ─┐
kero CLI ─┼─ JSON-line 控制 + 二进制 attach 帧（proto.Version=3）─▶ kerod
kero __kerod ─┘                                      │ 持有 PTY + 终端模拟器
                                                     └─ NewMirror() 按帧推给每个连接
远程：app ──yamux over WebSocket(/kero/mux) 或 SSH `kero __bridge`──▶ 远端 kerod
```

**值得复用的实现**：
1. **daemon 持有 PTY、客户端只持 mirror**：`internal/daemon/session.go:871` + `proto/frame.go:13-20`，使"重连即重放"成为协议性质而非应用补丁。
2. **agent 状态检测数据驱动**：`internal/detect/manifests/*.toml`（claude/codex/cursor/kiro/qwen 等 14 个），新增 agent 只加 TOML；判定源包括屏幕文本、标题、OSC 9;4。
3. **协议版本化 + 降级策略**：`proto/proto.go:28-31` 拒绝异版本 daemon 并提示重启；`RELEASING.md` 规定"新可选字段不涨版本"。
4. **远程多路复用调参**：`remote/mux.go:24-38` `pingEvery=5s / pingTimeout=20s / maxWindow=256KiB`，注释解释"小窗口让心跳不被大流量饿死"。
5. **Windows PTY 自给自足**：内置 `conpty.dll` + `OpenConsole.exe`（amd64/arm64），Job Object 兜住子进程树。

**门槛**：Go 1.27.3；`tool github.com/egoist/mygo/cmd/mygo`；发布需 `mygo.json` + NSIS；server 构建需 `jq/curl/zip`。

**局限**：CI 只跑 `go test ./internal/...`，root 包 36 个测试文件（含 1,116 行的 `view_test.go`）不在 CI；`plans/screen.md:3` 明确"proposed, nothing implemented"；root 单包 25k 行无边界。

---

### 4.3 zfm —— 零 WebView 的文件管理器（架构范本）

**定位**：macOS 13+ / Win10-11 / Linux（GTK3）的轻量文件管理器；多标签、双栏、收藏、图片查看、文本编辑 + Markdown 预览、OCR（仅 macOS）、回收站、原生拖放、自动更新【自述】。

**规模**：227 个 Go 文件 / 58,130 行；`internal/ui` 63 文件 23,534 行、`internal/core` 40 文件 12,563 行、`internal/platform` 75 文件 7,361 行；96 个测试文件 / 19,463 行（34.1%）【实测】。

**架构**（严格四层，依赖单向）：

```
cmd/zfm/main.go  组装：日志/panic 落盘/config/session/telemetry/窗口/更新
   │
   ├─ internal/ui       纯渲染 + 瞬时 UI 状态（ListState/GridState/ScrollState）
   ├─ internal/core     AppState/Tab/PaneState，禁止 import UI（AGENTS.md:24）
   ├─ internal/fsops    扫描/排序/复制/压缩包/探测（分批可取消）
   ├─ internal/platform 75 个 build-tag 文件：dirwatch/clipboard/recyclebin/volumes/OCR/openin…
   └─ internal/{config,theme,i18n,imgurl,telemetry,applog}
```

**值得复用的实现**：
1. **后台结果帧首落地**：`core/state.go:112` `loadResult` → UI 队列 → `ui/app.go:552` `DrainAsync()`，保证帧内零 I/O。
2. **虚拟化 + 缩略图代际淘汰**：每帧 `thumbs.BeginFrame()`，后台 worker 跳过已离屏任务（`thumb_cache.go:209`）；10k 条目 perf test（`ui/perf_test.go:18-40`）。
3. **五路独立持久化 + "最新快照 + 单写协程"**：`main.go:200-362`，避免旧快照覆盖新状态；损坏文件改名 `.bad` 而不静默覆盖（`main.go:67-79`）。
4. **跨应用拖放做到协议层**：macOS 直接写 `NSURL`/`NSFilenamesPboardType`、Windows `CF_HDROP`、Linux `text/uri-list`（`main.go:397-402`），方向按"同卷移动 / 跨卷复制 + 修饰键反转"对齐 Finder。
5. **平台隔离纪律**：75 个 `platform` 文件按 `darwin/windows/linux/other` 收窄 tag，CI 额外做 `GOOS=linux go build ./...` 防 tag 写错。
6. **官网截图由无头渲染器产出**（`ui/website_shots_test.go`），禁止手工拼图。

**门槛**：Go 1.27.4 + `go tool mygo`；Linux 需 GTK3/glibc（不支持 musl）；**AGPL-3.0**（商用需注意）。

**局限**：CI 不跑单测（仅 vet + 交叉编译）；OCR 仅 macOS；`.7z/.rar/加密包` 不支持解压；Windows 不接管系统"打开方式"（改 `Winlogon\Shell` 风险太高）。

---

### 4.4 repi —— 本地 TTS 听力训练器（小体量完整产品）

**定位**：粘贴文本 → Kokoro-82M 本地逐句朗读，卡拉 OK 大屏、离线 ECDICT 查词、SM-2 生词本、句子翻译、导出 `.repi` 给 Android 离线听【自述】。

**规模**：83 个 Go 文件 / 13,693 行（root 5,039 + internal 8,402）；30 个测试文件 4,270 行（31.8%）；Android Kotlin 4,666 行【实测】。

**架构**：单 `model` 结构 + 11 个 `*_view.go` 即时模式视图 + `internal/{tts,store,player,align,dict,translate,pack,server,setup,text}` 服务层；第二条形态 `repi serve` 是无窗口 HTTP 服务，与桌面共享音频缓存。

**值得复用的实现**：
1. **内容寻址音频缓存**：`hash(voice+speed+text)` 单句 WAV，已合成先播、其余并发；带代际号 `gen` 防串（`model.go:314-322,359-403`）。
2. **词级卡拉 OK 不靠强制对齐模型**：纯 Go 解析 WAV 振幅找静音间隙（`internal/align/speech.go:15-30`），再按词长摊到语音区间；定时器只按"下一词开始时刻"排一次（`bigscreen.go:61-68`）。
3. **一键安装 AI 运行时**：自研 uv/Python/PyTorch/kokoro 安装器，三套国内镜像 + GPU 探测 + 分步进度 + 可取消（`internal/setup/consts.go:11-40`）。
4. **写入安全**：`materials.json` 跨进程 flock + 崩溃残留 15s 接管（`store/lock.go:10-20`）；导出先写临时文件再 rename。

**门槛（最重）**：Python 3.12 + PyTorch 2.15 + kokoro + misaki（`internal/setup/consts.go:12-20`）；可选 Chatterbox 3.5GB；Linux 录音需 portaudio；**Windows/macOS 仅交叉编译、未上真机**（`README.md:44`）。

**局限**：无 LICENSE 文件；`repi serve` 明文 HTTP + Bearer token（明确"不要暴露公网"）；词级对齐是估算，长静音会漂移；CI 只有 release，仅 Linux 跑测试。

---

### 4.5 MujicaUI —— 488 组件的高密度组件库

**定位**：宫廷哥特风（象牙白/炭黑/酒红 `#7D2034`/旧金 `#AD9164`/衬线标题），3 档密度（Compact 间距 3 DIP、控件高 28 DIP）【源码，`theme/tokens.go:39-127`】。

**规模**：1,336 个 `.go` / 152,281 行；**534 个导出构造器**、488 篇组件文档；620 个测试文件 / 64,918 行；**2,044 张黄金快照**（511 用例 × 明暗 × darwin/linux）【实测/源码】。

**关键判断**：**没有生成代码**（0 处 `go:generate`、0 处 `Code generated`）；看似生成的 `pages_*_code.go` 是手写，但被 `core/docs_test.go:58-105` 与文档 ID 双向锁死【源码】。

**组件面（22 个分类包，节选）**：chart 56 种（K 线/瀑布/桑基/和弦/网络图/深度图/市场热力…）、finance 17 种（订单簿/L2/深度梯/期权链/Greeks/盈亏图）、chat 16 种（消息列表/流式文本/思考块/工具开关/Token 计数/成本估算）、agent 17 种（计划/步骤/工具调用/子 agent 树/检查点/权限提示/沙箱状态）、datetime 26 种（日历/日期范围/重复规则/Cron 编辑器/时区）、input 34 种、data 12 种、code 16 种（终端/Hex/火焰图/调用栈/断点）、git 13 种（三方合并/冲突解决/Blame/提交图）。

**工程质量**：`internal/snaptest` 每个快照在**独立子进程**重跑（因 MyGo 路径缓存是进程级，`snaptest.go:92-111`）；`Advance(400ms)` 统一 settle；WCAG 对比度校验（`theme/contrast.go:10-16`）。

**门槛/局限**：Go 1.27.3 + MyGo v0.8.3 + pele-go（Mermaid，+6MB）；**零 git tag**，只能 `@main` 伪版本取用；**无任何 CI workflow**（README 声称"CI 校验"但仓库没有）；只实测 macOS arm64，Windows/Linux 未宣称支持；仓库 30MB。

---

### 4.6 onevra —— 主题化中性风组件库（MyGo 新特性直通）

**定位**：暖白/暖炭 + 赤陶 `#bd481b`，圆角 8；自述 "experimental, product-neutral"，公开 API 不稳定；原则是"上游 MyGo 有等价物就删自己的"【源码，`ARCHITECTURE.md:3,11-12`】。

**规模**：529 个 `.go` / 92,788 行；~109 个导出构造器；181 个测试文件；**10 个生成文件 25,795 行（占 28%）**，其中 `icons/lucide/icons_gen.go` 11,277 行 / 1,879 个图标【实测】。

**与 MujicaUI 的分工**：onevra 是"组合层"（组合 MyGo 基类 + 成品控件 + 官方插件），MujicaUI 是"重绘层"（只用基类，样式完全自持）。因此 onevra 能用上 `plugins/glass`（毛玻璃弹层/滚动边缘）、`ui/shader`（Ripple/SignalField）、`ui/chart` 标度、`i18n`、`transfer`。

**独有复杂组件**：`flow`（有向图分层布局 + 正交路由）、`graph`（力导向，相机/悬停深度/揭示动画）、`treemap`（squarified + 下钻 + morph）、`shaders`（自定义片元）、`command`（命令面板 + AppKit 输入源适配）、`chat`（含 Floating Glass 会话、EffortPicker、Quota/Meter）。

**工程质量**：行为断言 + 像素采样（`tt.Image().RGBAAt`、slice 比对），**无黄金图**；`components/mygo_compat_test.go:10,37` 专门回归 MyGo 升级兼容性；`ONEVRA_NATIVE_SMOKE=1` 可选原生冒烟（Tray/DockMenu/启动-恢复-退出）。

**门槛/局限**：Go 1.27.3 + MyGo v0.10.0；模块路径带 `/source`，语义化标签 `source/v0.2026.19`；**无测试 CI**（只有 release 与 website 部署）；明确"headless 通过 ≠ 原生支持"，Win/Linux 需各自原生评审。

## 5. 其余五个仓库：能力参考而非 MyGo 样本

### 5.1 agent-framework-go —— 微软 Agent Framework 的 Go 实现（工程化天花板）

- **规模**：644 个 Go 文件 / 242,372 行；非测试 93,468 行、测试 148,882 行（1.6:1）；204 个测试文件【实测】。
- **核心抽象**：Agent = `RunFunc`（流式 `iter.Seq2`）+ 三类中间件（run / provider call / function call，`agent/middleware.go:22-38`）；Tool 四级（Tool → SchemaTool → FuncTool → ApprovalRequiredTool）；Workflow 用 `Builder` 组装 DAG，`inproc` 运行时支持 checkpoint 提交/恢复（`workflow/inproc/run.go:36-53`）。
- **多 Agent 编排**：Sequential / Concurrent（`MessageAggregator`）/ GroupChat（默认 40 轮）/ hosting。
- **互操作**：A2A 双向（客户端 `a2aprovider.NewAgent`、服务端 `NewExecutor/NewHandler`）、AG-UI 双向、MCP 双向（`mcptool` + 反向 `AddTool`）。
- **可观测性**：OTel 通过 `modelcall.Decorator` 注入（`internal/modelcall/modelcall.go:48-60`），不改 provider 公共契约；指标含 token_usage、operation_duration（自定义 bucket）。
- **最值得抄的一条**：**agentic CI 自我移植**——`_catalog/dotnet-go-sdk-symbol-mapping.json`（1.5MB）驱动 nightly "把 .NET 缺口移植成 Go API"，并用 `symbolmap audit-check` 拒绝被 agent 改过的计划。
- **风险**：public preview；README 自相矛盾（:61 宣传 RAG、:218 说 "not yet available"）；checkpoint 只做结构校验、可被投毒（`workflow/checkpoint/manager.go:35-37`）；默认向 Foundry 追加 feature-usage bitmask（README:208-212）。

### 5.2 FreeHand —— "把决策交给模型"的极简 harness

- **规模**：Python 216 文件 / 50,449 行 + 前端 28,030 行；154 个离线测试【实测】。
- **设计（源码可验证）**：只有 1 个 `bash` 工具（`runtime/agent.py:298-318,1502`）；系统提示 **202 词**（`src/freehand/prompt.md`，实测 1,159 字节）；上下文 = 可编辑的 `transcript.json`（模型改动即生效，`agent.py:1013-1054`）；压缩默认关（`compaction.py:13`）。
- **工程亮点**：runtime 纯标准库可拷进容器；154 个测试全用假 provider + 伪终端；CI 分片（core 3 + browser 3）并测试 CI 自身（`test_ci.py`）；nightly live-provider smoke 抓上游 SSE 漂移。
- **硬风险**：**无沙箱、无审批提示**（README:41-43、`docs/2026-12-19-security.md:3-9`），命令以你的权限运行；`/undo` 只覆盖工作目录内 <1MB 且非 gitignore 的文件；**无原生 Windows**（用 `os.killpg`/`SIGKILL`，需 WSL2）；benchmark "全胜"是自述，仓库只有 Harbor 适配器，没有竞品对跑编排（`docs/benchmarks.md:9-22`）。

### 5.3 deep-eye —— AI 渗透测试编排器

- **规模**：235 个 Python 文件 / 30,257 行；38 个测试文件（0.16:1）【实测】。
- **能力**："50+" 属实——`config/config.example.yaml:149-223` 列了 **71 项** `enabled_checks`；`modules/` 64 个插件目录用 importlib 动态加载；11~13 个 provider 带指数退避 failover（`ai_providers/provider_manager.py:148-237`）；7 种报告（HTML/PDF/JSON/SARIF/JUnit/CSV/XLSX）。
- **工程质量问题（源码可证）**：**无 CI**；`utils/compliance/mapper.py:12-16` 需要的 `frameworks/*.json` **整目录缺失**，合规映射只会 warning 后返回空；README 说支持 `requesty`，但 `_initialize_providers` 没有该分支；`scanner_engine.py` 44KB、`vulnerability_scanner.py` 79KB 仍在膨胀。
- **适用**：一次性端到端扫描并要 SARIF 接 GitHub Code Scanning 的场景；需自备合规 JSON 与 `mitmweb/frida` 等外部二进制。

### 5.4 nsgo-onegit —— 同为"Go 原生非 WebView"，但框架不是 MyGo

- **关键事实**：依赖 `github.com/nsgo-dev/nsgo` v0.6.0（NSH 的 Go 移植，挂载**平台原生控件**：AppKit/Direct2D/GTK4），与 MyGo 的"自有 GPU 自绘"是两条路线【源码】。
- **规模**：133 个 Go 文件 / 42,582 行；36 个测试文件；无 CI【实测】。
- **值得借鉴**：worktree 为导航单位（`worktrees_ui.go:114-128` 明确"绝不 checkout"）；**零轮询**刷新（`refsSignature` 比对，引用未变则复用历史，`view.go:817,824`）；每 worktree 串行化写操作 + 取消 + Activity Log（`sync.go:191-233`）；冲突三方合并（`conflicts.go:35-175`）。
- **门槛**：Go 1.27.5；**构建需 macOS + Xcode**（`nsgo build` 一次出全平台）。

### 5.5 adar —— Electron 对照物（功能面最全，技术栈与 MyGo 无关）

- **规模**：495 个 ts/tsx / 94,032 行（main 26,222 + renderer 53,543 + shared 8,486）；**0 个 .go 文件**【实测】。
- **能力**：四平台 PR 评审（GitHub/GitLab/Bitbucket/Azure DevOps）、commit graph（纯布局 `layout.ts:67-159` + SVG path + 虚拟化）、worktree、交互式 rebase、reflog 恢复（`reflog.ts:20-90`）、内建终端跑 Claude Code/Codex 并识别"等待输入"（`terminal/manager.ts:154-208`）。
- **最值得抄的一条**：**信任门**——`openRepo` 拒绝打开"本地 config 会执行命令"的仓库（`core.fsmonitor`/`core.sshCommand`/`core.hooksPath`/`credential.helper`/`filter.*`/`diff.external`/`merge.*.driver`/`gpg.*.program`/`include.path` + 可执行 hooks），用户显式 `trustRepo()` 才放行（`git/read/repo.ts:85-175`）。这是 Git GUI 类产品的必备安全设计。
- **门槛**：Node 22 + Electron 44；macOS 仅 Apple Silicon；运行时唯一 native 依赖 `node-pty`。

---

## 6. 横向对比与选型

### 6.1 技术栈对比

| 维度 | MyGo 系（cove/kero/zfm/repi） | NSGo（onegit） | Electron（adar） | 纯 Web |
|---|---|---|---|---|
| 渲染 | 自有 GPU 自绘（Metal/D3D11/GL） | 平台原生控件 | Chromium | 浏览器 |
| 二进制体积 | 10~32MB 单文件【实测 zfm 32.3MB】 | 相近 | 100MB+ 量级【推断】 | N/A |
| 语言边界 | Go 为主，前端可选 | Go | TS + Node | JS |
| 跨平台 | mac/Win/Linux（+移动端） | mac/Win/Linux + 移动/Web | mac/Win/Linux | 全平台 |
| UI 迭代速度 | 中（需重编译，但 `mygo dev` 热重载） | 中 | 快（HMR） | 最快 |
| 原生感 | 最强 | 最强 | 中 | 弱 |
| 生态组件 | 2 个库（MujicaUI 488 / onevra ~109） | 少量 | 海量（React） | 海量 |

### 6.2 "我想做 X，该读哪个仓库"

| 目标 | 首选 | 理由 |
|---|---|---|
| 学 MyGo 工程分层与持久化 | **zfm** | core/ui/fsops/platform 四层 + 5 份 JSON 原子写 + 75 个平台文件 |
| 学 daemon 化 + 自定义线协议 | **kero** | 版本化 JSON-line + 二进制帧 + mirror 重放 + 远程 yamux |
| 学 agent 适配与远程/移动通道 | **cove** | 16+ CLI 适配、Journal 所有权、REST+SSE、relay |
| 学"小团队也能做完"的产品闭环 | **repi** | 13k 行做出 TTS + 对齐 + 生词本 + Android 导出 + 安装器 |
| 直接拿组件做界面 | **MujicaUI**（求多）/ **onevra**（求新） | 488 vs 109；MujicaUI 零 tag、onevra API 不稳 |
| 学测试基建 | **MujicaUI + zfm** | 子进程黄金快照 + 无头渲染测试器 |
| 做多 agent 后端 | **agent-framework-go** | workflow/checkpoint/OTel/互操作最完整 |
| 做安全工具 | **deep-eye**（但先补 CI 与合规 JSON） | 71 项检查 + SARIF |
| 做 Git 工具 | **adar**（功能面）+ **onegit**（原生范式） | 前者有信任门与四平台 PR，后者有零轮询与 worktree 模型 |

### 6.3 一个反直觉的结论

> **这 11 个仓库里，对"用 MyGo 做产品"帮助最大的不是功能最多的 cove，而是代码最少、分层最严的 zfm。**

理由：cove 的 79k 行 UI 单包无法照搬；zfm 的每一层都能单独抽出来复用，且它踩过的坑（`mygo.json` 的 `infoPlist` 覆盖 `fileAssociations`、CI 不跑单测、平台 tag 写错）都是新项目必然会踩的。kero 次之：它的 daemon/协议/mirror 三件套是"终端类应用"的标准答案。

---

## 7. 可复用工程模式（12 条，均带出处）

| # | 模式 | 出处 | 适用场景 |
|---|---|---|---|
| 1 | **帧内零 I/O**：后台结果进队列，帧首 `DrainAsync()` 落地 | zfm `ui/app.go:552`、cove AGENTS.md | 任何列表/扫描类应用 |
| 2 | **分片 revision 重渲染**：按区域持 Signal，只重建受影响子树 | cove `signals.go:19-40` | 大 UI 保帧率 |
| 3 | **daemon 持有资源、客户端持镜像**：重连=重放 | kero `daemon/session.go:871` | 终端/长任务/远程 |
| 4 | **所有权与视图解耦**：取消订阅 ≠ 取消任务 | cove `core/journal.go:11-19` | agent/后台任务 |
| 5 | **内容寻址缓存 + 代际号**：`hash(input)` 作键，`gen` 防串 | repi `model.go:314-403` | 生成式内容/媒体 |
| 6 | **最新快照 + 单写协程**：避免旧快照覆盖新状态 | zfm `main.go:200-362` | 多份配置持久化 |
| 7 | **损坏文件隔离而非覆盖**：改名 `.bad` | zfm `main.go:67-79` | 用户配置 |
| 8 | **虚拟化 + 代际淘汰**：每帧 BeginFrame，跳过离屏任务 | zfm `thumb_cache.go:209` | 万级列表 + 缩略图 |
| 9 | **数据驱动状态检测**：TOML 规则 + OSC/标题/屏幕文本 | kero `detect/manifests/` | 多 agent 状态识别 |
| 10 | **协议版本化 + 只增字段** | kero `proto/proto.go:28-31`、RELEASING.md | 客户端/daemon 分离 |
| 11 | **无头渲染测试器当 e2e**：按键序列 + 像素断言 + 可选 PNG 快照 | zfm `ui/app_test.go:27-48`、repi `e2e_test.go:69` | GUI 回归 |
| 12 | **信任门**：打开仓库/项目前检查会执行命令的本地配置 | adar `git/read/repo.ts:85-175` | 任何"打开任意目录"的工具 |

补充两条"反模式"（这些仓库自己也在承受）：

- **上帝包**：cove `internal/ui` 79.5k 行、kero root 25k 行单包 —— 边界靠 AGENTS.md 人工约束，无编译期保护。
- **CI 不跑单测**：zfm（96 个测试文件）、MujicaUI（620 个）、onegit（36 个）的测试全部只在本地跑 —— 测试资产无法转化为回归门禁。

---

## 8. 本机（Windows 10）可运行性

环境事实【实测】：Windows 10.0.19044 x64；`go version go1.23.3 windows/amd64`；`GOPROXY=https://goproxy.cn`（可达，HTTP 200）；`D:\CS\go\pkg\mod\golang.org\toolchain@v0.0.1-go1.27.5.windows-amd64` 等 toolchain 已在本地缓存；8 逻辑核 / 11.8GB 内存 / C: 约 103GB、D: 约 68GB。

### 8.1 已完成的实测：zfm 构建

```
命令：go build -o %TEMP%\qwenwork\zfm-test.exe ./cmd/zfm   (GOTOOLCHAIN=auto)
结果：exit=0，耗时 196.4 秒，产物 32.3 MB
过程：自动下载 go1.27.4 toolchain + github.com/egoist/mygo v0.11.1 + 9 个依赖
```

**结论：MyGo 应用在本机可以直接编译，不需要 WSL2 / Docker。** 首次构建的 3 分钟主要花在 toolchain 与依赖下载；二次构建会快很多。

> 未做：未启动该 exe（GUI 会占用桌面）。因此"能编译"已实测，"能正常运行"未实测——保留为未验证项。

### 8.2 逐仓库判断

| 仓库 | 本机能否直接跑 | 条件 / 障碍 | 证据等级 |
|---|---|---|---|
| **zfm** | ✅ 已编译成功 | 运行时需 Windows 10/11 桌面 + GPU；`go tool mygo dev` 需 go1.27.4 | 【实测】构建 |
| **cove** | ✅ 可编译 | 需 `git` 在 PATH；agent 功能需至少装一个 CLI（claude/codex…）；`gh` 可选 | 【推断】同栈同平台，CI 覆盖 windows |
| **kero** | ✅ 可编译 | 需 ConPTY 资源（已内置 conpty.dll）；远程需 SSH/Tailscale | 【推断】release matrix 含 windows |
| **MujicaUI** | ✅ 可编译 | Go 1.27.3 + MyGo v0.8.3；跑 `examples/gallery` 即可；无 CI 风险 | 【推断】 |
| **onevra** | ✅ 可编译 | Go 1.27.3 + MyGo v0.10.0；gallery 可跑 | 【推断】 |
| **repi** | ⚠️ 能编译，功能受限 | TTS 需 uv + Python 3.12 + PyTorch（数 GB）；作者标注 Windows **experimental、未上真机**；录音需 portaudio | 【源码】README:44 / consts.go |
| **nsgo-onegit** | ❌ 不能直接构建 | README 明确构建需 macOS + Xcode（`nsgo build` 一次出多平台） | 【源码】README:49,72 |
| **adar** | ✅ 可跑 | 需 Node 22 + `npm ci`；Electron 44 | 【推断】 |
| **agent-framework-go** | ✅ 可跑测试 | Go 1.26（本地有 1.26.10 toolchain）；单元测试不需要 API key；live 示例需 Foundry 端点 | 【推断】 |
| **FreeHand** | ❌ 不支持原生 Windows | 代码用 `os.killpg`/`SIGKILL`/`start_new_session`；README 明示 "Native Windows: coming soon" → 需 **WSL2 或 Docker** | 【源码】 |
| **deep-eye** | ⚠️ 能装，功能残缺 | 42 条 pin（含 pandas/sklearn/playwright/selenium/litellm）；`mitmweb`、`frida` 等外部二进制在 Windows 上缺；合规 JSON 缺失 | 【源码/推断】 |

### 8.3 一句话回答

- **要"立刻看到东西"**：`cd zfm; go tool mygo dev`（或已构建的 exe）。
- **要"跑测试学架构"**：zfm / kero 的 `go test ./...`，或 MujicaUI 的 `go test ./...`（会跑 2,044 张快照，耗时长）。
- **要"必须用 WSL2/Docker"的只有 FreeHand**；其他要么原生可跑，要么根本不该在本机构建（onegit 需要 macOS+Xcode）。

---

## 9. 风险与未验证项

### 9.1 风险分级

| 级别 | 风险 | 影响 | 证据 |
|---|---|---|---|
| **P0** | zfm 是 **AGPL-3.0** | 直接复制其代码进闭源产品会触发传染性许可 | `zfm/LICENSE` |
| **P0** | repi **无 LICENSE** | 法律上默认保留全部权利，不可默认复用 | 目录无 LICENSE 文件 |
| **P0** | FreeHand 无沙箱、无审批 | 在宿主上跑模型命令 = 交出你的 SSH/云凭证 | README:41-43 |
| **P1** | deep-eye 是主动扫描器 | 未授权使用即违法；且合规 JSON 缺失会给出"空合规结论" | README:252-259、`utils/compliance/mapper.py:12-16` |
| **P1** | MujicaUI 零 tag + 无 CI | 依赖只能钉 `@main`，上游一改就编译失败；声称的 CI 不存在 | `git tag` 空、`.github/` 无 workflow |
| **P1** | onevra API 不稳定 | 自述 "experimental"；升级 MyGo 0.10 即 breaking | `ARCHITECTURE.md:3`、`CHANGELOG.md:13` |
| **P2** | cove `internal/ui` 上帝包 | 79.5k 行单包，重构成本高、编译慢 | `internal/ui/app.go` 4,190 行 |
| **P2** | zfm/MujicaUI/onegit CI 不跑单测 | 测试资产无法防回归 | 各 `.github/workflows` |
| **P2** | `mygo.json` 的 `infoPlist` 整键覆盖 `fileAssociations` | 文件关联会静默失效，需手写 `CFBundleDocumentTypes` | zfm `AGENTS.md:78`、`mygo.json:17-33` |
| **P3** | 部分 README 自述与代码不一致 | 误判能力 | agent-framework-go README:61 vs 218；deep-eye requesty 分支缺失 |

### 9.2 未验证项（明确列出）

1. **GUI 未启动**：zfm 的 exe 已产出，但未在桌面运行，未验证窗口/渲染/文件操作实际表现。
2. **未跑任何仓库的完整测试套件**：测试数量来自文件统计，绿色状态未知。
3. **未验证 MujicaUI 2,044 张快照在 Windows 上是否通过**：其 `docs/compat.md:12-19` 明确只实测 macOS arm64。
4. **未验证 MyGo 的 Linux/GTK3 路径**：zfm 文档要求 GTK3 + glibc，本机为 Windows，未测。
5. **未做性能基准**：各仓库自述的性能数字（如 cove 平滑滚动数万提交、zfm 10k 条目）未复现。
6. **未核实第三方榜单/星标**：README 中的 Trendshift/Awesome MyGo 徽章属外部声明。
7. **未测移动端**：cove iOS/Android、repi Android、MyGo 的 `internal/mobile` 均未构建。
8. **MyGo v1.0.0-beta.13 未取证**：本机仅有 v0.11.1 源码；beta 系列的 Signal/Diff/Markdown 结论来自 cove 的调用点，非框架源码。

---

## 附录 A：关键证据索引

### A.1 MyGo 框架本体（`mygo@v0.11.1`）

| 事实 | 坐标 |
|---|---|
| 框架规模 1,288 非测试文件 / 411,050 行 | 本机递归统计【实测】 |
| 窗口构造 | `window.go:590` `func NewWindow(opts WindowOptions) *Window` |
| 托盘 | `modules.go:923` `func NewTray(opts TrayOptions)` |
| 全局快捷键 | `modules.go:692` `GlobalShortcutModule` |
| 通知 | `modules.go:1178` `func NewNotification` |
| 对话框 | `dialog.go:15` `var Dialog DialogModule` |
| 剪贴板 | `clipboard.go`（含 watch） |
| 菜单 / SVG 菜单图标 | `menu.go:225`、`menu_icon_svg.go:49` |
| 插件注册 | `plugin.go:39` `func Use(ps ...Plugin)` |
| TS 客户端生成 | `typescript.go:21` `func GenerateTypeScript()` |
| 更新 | `updater.go:58` `var Updater = &UpdaterModule{}` |
| CLI 命令全集 | `cmd/mygo/main.go` usage 常量 |
| 前端形态（devUrl/frontendDist） | `docs-zh/frontend.md` |
| 分发产物矩阵 | `docs-zh/distribution.md` |
| 24 个官方插件 | `plugins/` 目录 |
| UI 文档 92 篇 | `docs-zh/ui/*.md` |
| 导出函数 811 个 | `ui/*.go` 的 `^func [A-Z]`【实测】 |

### A.2 生态仓库调用点（抽样）

| 能力 | 坐标 |
|---|---|
| 多窗口 + 无边框 + 自绘窗口按钮 | `kero/platform.go:97-112`、`kero/settings_view.go:128` |
| 托盘 + 菜单 | `kero/tray.go:70` |
| 全局快捷键 | `kero/quick.go:64-72` |
| 内嵌 WebView + 内容拦截 | `kero/browser.go:75`、`kero/adblock.go:1` |
| 终端 mirror | `kero/internal/daemon/session.go:871` |
| Signal/Memo/Effect | `cove/signals.go:19-40,452`、`cove/app.go:2627` |
| DiffView | `cove/diffpanel.go:317-353` |
| Markdown 流式 + 自定义代码块 | `cove/chat.go:1954,2009`、`cove/diagrams.go:150` |
| 虚拟化 Table/GridView | `zfm/filelist.go:107-140`、`zfm/filegrid.go:81` |
| 原生拖放（多格式） | `zfm/ui/dragdrop.go:21-23,249-257,332` |
| Split 可拖拽 + 复位 | `zfm/ui/app.go:642-651` |
| 无头测试器 | `zfm/ui/app_test.go:39`、`repi/e2e_test.go:69` |
| 黄金快照（子进程） | `MujicaUI/internal/snaptest/snaptest.go:54-111` |
| 玻璃/着色器 | `onevra/components/shaders/shaders.go:125`、`onevra/components/scroll_edge_bar.go:226-251` |
| 主题 token 注入 | `MujicaUI/core/theme.go:54-111`、`onevra/source/theme/theme.go:68-102` |

### A.3 量化数据（全部本机实测）

| 仓库 | 文件数 | 代码行 | Go/TS/Py 测试文件 |
|---|---:|---:|---:|
| cove | 661 | 168,179 | 131 |
| agent-framework-go | 716 | 242,372 | 204 |
| MujicaUI | 3,990 | 152,281 | 620 |
| adar | 724 | 95,444 | 134 |
| onevra | 777 | 92,788 | 181 |
| kero | 605 | 67,828 | 126 |
| FreeHand | 335 | 66,298 | 154 |
| zfm | 377 | 58,130 | 96 |
| nsgo-onegit | 156 | 42,582 | 36 |
| deep-eye | 315 | 30,257 | 37 |
| repi | 156 | 13,693 | 30(+5) |
| **合计** | **8,812** | **1,029,852** | **1,749** |

---

*报告结束。所有结论均可在上述坐标复核；标注【自述】与【推断】的部分请勿当作实测事实引用。*

---

# 附录 B：MyGo 生态能否支撑 agent 原生桌面应用（追加评估）

> 本附录为第 2 轮追加内容，正文未作任何修改。证据等级沿用正文口径：【实测】本机跑出；【源码】直接读到的代码/配置；【自述】仓库自称；【推断】由用法反推。

## B.1 结论

**满足度约 70–75%：桌面壳与富内容层接近开箱，agent 运行时与隔离层必须自建或外挂。** 该判断不是纸面推演——cove 与 kero 已是可运行的生产级样本，证明「MyGo 做 agent 桌面端」成立【源码 + 自述】。

拆开看：

| 层 | 满足度 | 依据 |
|---|---|---|
| 桌面壳（窗口/托盘/通知/更新） | ~95% | 框架原生提供，kero/zfm 全链路实证【源码】 |
| 富内容（Markdown/Diff/终端/图表） | ~90% | `ui/markdown`、`ui/editor.DiffView`、`plugins/terminal`，cove 实证【源码】 |
| agent 运行时（LLM/工具循环/会话） | ~10% | 框架零提供；cove 用「外接 CLI」绕开【源码】 |
| 审批/沙箱/隔离 | ~20% | 无审批原语、无沙箱；cove 自建 hook + Job Object【源码】 |
| 组件生态 | ~40% | MujicaUI 488 但零 tag 无 CI；onevra ~109 且自述 experimental【实测】 |
| 打包/签名/增量更新 | ~95% | `mygo.json` + `go tool mygo build` + Ed25519/delta【源码】 |
| 可测试性 | ~90% | `ui.NewTester`、`ui/golden`，zfm/MujicaUI 实证【源码】 |

## B.2 需求—能力对照矩阵

| agent 桌面应用需求 | MyGo 框架 | 生态参考 | 判定 | 等级 |
|---|---|---|---|---|
| 窗口/多窗口/隐藏标题栏/毛玻璃 | `window.go:590`、`vibrancy.go` | kero 三窗口自绘按钮 `platform.go:97-112` | 开箱 | 【源码】 |
| 托盘/全局快捷键/通知/Dock 角标 | `modules.go:923`、`modules.go:692`、`modules.go:1178` | kero `tray.go:70`、`quick.go:70`、`app.go:464` | 开箱 | 【源码】 |
| Markdown 流式 + 代码块扩展 | `ui/markdown` + `parser` | cove `chat.go:2009`、`diagrams.go:150` | 开箱 | 【源码】 |
| Diff 审查（Unified/Split） | `ui/editor.DiffView` | cove `diffpanel.go:317-353` | 开箱 | 【源码】 |
| 内嵌终端 | `plugins/terminal`（libghostty-vt） | cove `app.go:1913`；kero 全仓 | 开箱 | 【源码】 |
| 工具审批 / HITL | 仅通用 Dialog/Popover，无审批原语 | cove `internal/agent/hook.go:27-40` + Approval 状态机 | 需自建 | 【源码】 |
| Agent 运行时（LLM 调用/工具循环/重试） | 不提供 | cove 外接 16+ CLI；agent-framework-go 可作 Go 运行时 | 必须自建/外挂 | 【源码】 |
| 多 agent 编排 / checkpoint | 不提供 | agent-framework-go `workflow/builder.go:22`、`checkpoint/manager.go:17` | 可借用（preview） | 【源码】 |
| 会话 / transcript 持久化 | 仅 `plugins/sqlite` 底座 | cove Journal 重放；kero daemon 单一事实源；repi JSON+flock | 半自建 | 【源码】 |
| Worktree 隔离 | 不提供 | cove `internal/git/worktree.go` 调 `git worktree` | 自建（有范本） | 【源码】 |
| 进程树终止 / 资源限制 | 不提供 | cove `agent/proc_unix.go:12-25`（`Setpgid`+`kill(-pid)`）；Windows Job Object | 自建（有范本） | 【源码】 |
| 长驻后端 + 流式通道 | IPC/bridge/channel | cove `serve`（unix socket + REST/SSE）；kero `kerod`（自定义帧 + mirror） | 半自建 | 【源码】 |
| 远程 / 移动伴随端 | `internal/mobile` + WebView | cove iOS/Android + relay（WebSocket+yamux） | 可选，成本高 | 【源码】 |
| 打包/签名/增量更新 | `mygo.json` + `updater.go:58` + `go tool mygo build` | kero/zfm release 全链路 | 开箱 | 【源码 + 实测 zfm 构建】 |
| UI 回归测试 | `ui.NewTester`、`ui/golden` | zfm 96 个测试文件；MujicaUI 2,044 张快照 | 开箱 | 【源码】 |
| 组件库（现成 UI kit） | — | MujicaUI 488 组件（零 tag、无 CI）/ onevra ~109（API 不稳） | 弱项 | 【实测】 |
| 无障碍 / IME | Role/Label/FocusVisible + IME 组合态 | MujicaUI 自陈组合态未公开（`docs/upstream.md:29`，v0.8.3 语境） | 中 | 【源码】 |
| LLM SDK 生态 | — | Go 侧 openai-go / anthropic-sdk-go / MCP Go SDK（agent-framework-go 已集成） | 可用但少于 TS/Python | 【源码】 |

## B.3 三个必须自建的层（含成本证据）

**① agent 运行时与审批层（最大工作量）**

- cove 的 `internal/agent` 为 **117 文件 / 40,877 行**，覆盖 16+ CLI 的 stream-json / JSONL / ACP / app-server 协议【实测】。
- 审批不是「弹个框」：cove 用本地回环 Hook 在 `PreToolUse` 阶段**阻塞** provider 进程（`internal/agent/hook.go:27-40`），配合 `core` 的 Approval 状态机与 Journal 重放，才能做到「关窗不丢 turn」（`core/journal.go:11-19`）【源码】。
- 若走原生运行时，还需自建：工具注册与 schema 校验、上下文压缩、transcript 可编辑与回滚、token/成本计量——这些 MyGo 一行不给，agent-framework-go 只覆盖其中一部分（compaction 在 `agent/compaction/strategy.go:15`，审批仅到 `ApprovalRequiredTool` 抽象）【源码】。

**② 隔离与安全层（真实缺口）**

- MyGo 无进程沙箱，命令以用户权限执行；对照 FreeHand 的公开声明（无沙箱、无审批，README:41-43）与 adar 的信任门设计（`git/read/repo.ts:85-175`）【源码】。
- 最低要求：Windows Job Object 兜子进程树（cove `proc_windows.go`）、工作目录白名单、命令行审计日志；否则一次 prompt injection 即可读走 `~/.ssh`【推断，基于 FreeHand 安全文档的威胁模型】。

**③ 组件与主题层**

- 两个组件库都不能「拿来即用」：MujicaUI 零 git tag（只能 `@main` 伪版本）、无任何 CI workflow【实测】；onevra 自述 "experimental, product-neutral"、API 不稳定【源码 `ARCHITECTURE.md:3`】。
- 现实做法：以 MyGo 原生控件为主，参考 MujicaUI 的 `*Base` 自绘法与 `theme/tokens` 结构，按需抄 20–30 个组件，而不是整库引入【推断】。

## B.4 推荐分层（依赖单向，可直接落到目录）

```
MyGo 原生壳
├── window / tray / notification / updater            ← 框架
├── rich content: markdown / editor.DiffView / terminal / chart  ← 框架
├── session UI: transcript 视图 + 工具卡 + 审批弹层    ← 自建（范本 cove/internal/ui）
├── scheduler: 单写串行 + 取消 + Journal 重放          ← 自建（范本 cove/internal/core）
├── runtime: CLI 适配器（壳式） 或 agent-framework-go（原生）  ← 二选一
└── isolation: worktree + 进程组/Job Object + 目录白名单  ← 自建（范本 cove/internal/git）
```

## B.5 三条路线与取舍

| 路线 | 做法 | 增量工作量（相对纯壳） | 代价 | 等级 |
|---|---|---|---|---|
| **A 壳式**（cove 模式） | MyGo + 接 Claude Code / Codex 等本地 CLI | 最小，不用 LLM SDK | 依赖用户装 CLI；上下文控制受限；受 CLI 版本漂移影响 | 【推断，cove 为实证】 |
| **B 原生运行时** | MyGo + agent-framework-go + 自建审批/沙箱 | 最大 | preview 组件；需自建 transcript/压缩；换来单二进制全可控 | 【推断】 |
| **C Web 前端** | MyGo v0.11 TS/Vite 前端 + Go 后端 | 中 | 失去原生自绘与体积优势；可复用 React 组件生态 | 【源码 `docs-zh/frontend.md`】 |

**选型倾向**：面向开发者的 agent 工作台选 A（cove 是活样板）；面向终端用户的交付型应用选 B，但必须先落沙箱与审批，再谈界面【推断】。

## B.6 分阶段路径与验收门禁

| 阶段 | 交付物 | 验收标准（可勾选） |
|---|---|---|
| P0 壳 | MyGo 窗口 + 会话列表 + 输入框 | `go tool mygo dev` 可跑；窗口状态可记忆；冷启动 ≤ 2s |
| P1 流式 | 单 agent 流式输出 + Markdown 渲染 | 输出逐字可见；代码块/表格正确；帧耗时 p95 < 16ms |
| P2 工具与审批 | 工具卡 + 审批弹层 + 取消 | 拒绝一次调用后 agent 继续；取消后 3s 内进程树全灭 |
| P3 持久化 | transcript 落盘 + 崩溃恢复 | 强杀进程后重启可恢复未完成 turn（对照 cove Journal） |
| P4 隔离 | worktree + 目录白名单 + 审计日志 | 越界写入被拒并留痕；子进程无残留 |
| P5 分发 | `mygo.json` + 签名 + 增量更新 | 三平台产物齐备；更新校验 SHA-256；回滚可用 |

门禁（量化）：`go vet` 零告警；核心包单测覆盖 ≥ 60%；`ui.NewTester` e2e 覆盖「发送→流式→审批→落盘」主链路；首次冷启动 ≤ 2s（本机 32.3MB exe 基准【实测】）。

## B.7 本附录的未验证项

1. **未实测**：cove / kero 在本机的 GUI 运行与「关窗不丢 turn」行为，仅源码推断。
2. **未实测**：agent-framework-go 与 MyGo 同进程集成的可行性（Go 1.26 与 MyGo 1.27 的 toolchain 组合未跑通）。
3. **未验证**：MujicaUI / onevra 在当前 MyGo 版本上的实际可用组件数（其兼容矩阵分别停在 v0.8.3 / v0.10.0）。
4. **满足度百分比是工程判断**，不是可复现指标；如需硬指标，应按 B.6 门禁逐项实测。

## B.8 相关文档与口径同步

本附录与 `outputs/harness.md`（专题文档）共用同一批事实，改动需两边同步：

| 文档 | 覆盖内容 | 与本附录的重叠点 | 以谁为准 |
|---|---|---|---|
| `outputs/harness.md` | FreeHand 核心机制（循环/自愈/bash/上下文/provider）+ AF-Go harness 22 项决策对照 + 混搭方案 | AF-Go 作为"原生运行时"选项；FreeHand 的定位与能力 | 机制细节以 harness.md 为准 |
| 本附录 B.1–B.6 | MyGo 生态满足度、缺口、路线 A/B/C、阶段门禁 | 路线 B 的运行时选型 | 选型结论以本附录为准 |
| 本报告附录 C | 三个 agent 框架（AF .NET/Python / AF-Go / FreeHand）的关系与成熟度 | FreeHand 与 AF-Go 的定位 | 谱系与版本以附录 C 为准 |

口径约定：成熟度以官方声明为准（AF 1.0 生产就绪 / AF-Go public preview / FreeHand Alpha）；词数、行数为文件块实测，不代表 token 数；百分比类结论为工程判断。

---

# 附录 C：三个 agent 框架的关系与选型（追加）

> 本附录为第 3 轮追加内容，正文与附录 B 未作修改。证据等级沿用正文口径。

## C.1 一句话关系

**同一家公司、三个不同层**：Agent Framework（.NET/Python）是生产级 SDK；`agent-framework-go` 是同一 SDK 的第三种语言实现（Go，public preview）；FreeHand 不是框架，而是微软研究院关于"harness 该怎么设计"的论文产物。【源码 + 自述】

```
AutoGen  +  Semantic Kernel
        └──▶ Microsoft Agent Framework  (.NET + Python，1.0 生产就绪)
                     │
                     ├──▶ agent-framework-go   （Go 实现，public preview，跟随 .NET 语义）
                     │
                     └╌╌ FreeHand  —— 不在谱系上：不是实现，而是 harness 层的另一种答案
```

## C.2 三者对照

| 维度 | AF（.NET/Python） | agent-framework-go | FreeHand |
|---|---|---|---|
| 抽象层 | SDK / 运行时：Agent + Workflow + 记忆 + 观测 | 同左，Go 绑定 | Harness：模型与工具之间的最小循环 |
| 成熟度 | **1.0 生产就绪**（2026-04，官方博客与 Visual Studio Magazine），另有《Python 2026 重大变更指南》 | **public preview**，官方明说"不是 .NET/Python 的每个特性都有"（`TRANSPARENCY_FAQ.md:47`） | **Alpha**（`pyproject.toml` 标 3-Alpha） |
| 交付形态 | `pip install agent-framework[-*]` / NuGet | Go module | `pip install freehand-ai` + CLI/TUI/Web/Electron/ACP |
| 规模 | 多包拆分（core + provider/扩展） | 644 文件 / 242,372 行；测试:实现 ≈ 1.6:1【实测】 | Python 50,449 行 + 前端 28,030 行；154 个离线测试【实测】 |
| 给模型多少脚手架 | 多：中间件、context provider、审批、harness（Todo/AgentMode/FileMemory/Skills） | 与 .NET 对齐（`agent/harness/harness.go`、`docs/agent-harness.md`） | **极少**：1 个 `bash` + 202 词提示（`prompt.md`，实测 1,159 字节） |
| 上下文管理 | 框架侧：compaction 策略 + 记忆 | `agent/compaction/*`（默认不挂） | **模型侧**：可编辑 `transcript.json`（`agent.py:1013-1054`） |
| 工作流 | `WorkflowBuilder` + checkpoint + HITL | `workflow/builder.go:22`、`checkpoint/manager.go:17` | 无（明令不做 plan mode / todo / sub-agent） |
| 互操作 | MCP / A2A / AG-UI / OpenAPI | MCP、A2A、AG-UI 双向齐备 | 无标准协议；四端 + ACP |
| 观测 | OpenTelemetry | `otelprovider` + workflow tracer | `journal.jsonl` + calltrace + 状态行 |
| 安全模型 | 库，边界由宿主决定 | 同左（含 `shelltool`） | **无沙箱、无审批**，命令以用户权限执行（README:41-43） |
| 平台 | 跨平台 | Windows/macOS/Linux（CI 四平台 `-race`） | **无原生 Windows**（`os.killpg`），需 WSL2/容器 |
| 许可 | MIT | MIT | MIT |

## C.3 三个容易混淆的点

1. **Go 版不是"移植版"，是"对齐版的第三种实现"**：维护 1.5MB 的 .NET↔Go 符号映射（`_catalog/dotnet-go-sdk-symbol-mapping.json`），并有跨 Go/.NET/Python 的一致性测试（`TRANSPARENCY_FAQ.md:28`）。但 **Python↔Go 没有映射表**——"Go 和 Python 谁更全"没有官方答案。【源码】
2. **Go 版缺的是"产品集成"，不是"核心编排"**：未实现 Declarative agents、AF Labs、DevUI、Handoff orchestration、Foundry 托管部署（README）；workflow / checkpoint / 中间件 / compaction / skills / RAG / MCP / A2A / AG-UI / OTel 都在。【源码】
3. **FreeHand 与 AF 是同一问题的相反答案**：AF 的 harness 替你决定 Todo、计划、文件记忆、审批；FreeHand 主张这些交回模型。两者可直接做 A/B（同模型、同 benchmark）。FreeHand 的"5 benchmark 全胜"属**论文/README 自述**，仓库只有 Harbor 适配器，没有竞品对跑编排。【自述】

> 若要逐条看"哪些决策被框架拿走、哪些交给模型"，见 `outputs/harness.md` §4 的 22 项对照。

## C.4 选型

| 场景 | 选择 | 理由 |
|---|---|---|
| 生产 Python 服务 | **AF 1.0** | 唯一"生产就绪"标签，生态与文档最全 |
| 生产 Go 服务 / 单二进制 | **AF-Go** | 核心编排齐、测试密度高；接受 preview 与 DevUI/Handoff 缺失 |
| 研究 harness 设计、跑 benchmark | **FreeHand** | 设计纯粹、可读、可当 baseline；先备容器 |
| 桌面 agent 应用 | 都不是首选 | 需要 MyGo 这类壳 + 上面任一运行时（见附录 B 路线 A/B） |

**三条要点**：AF 与 AF-Go 是同一 SDK 的两个语言实现（能力对齐、成熟度不对齐）；FreeHand 与它们不在同一抽象层；三者共同点是 MIT + 微软出品 + 多 provider，但**只有 AF 1.0 能直接对客户承诺生产可用**。

## C.5 本轮未验证项

1. **未验证 Python 1.0 与 Go 版的具体特性差**：官方只维护 .NET↔Go 映射，Python 侧仅能依据文档与公开报道。
2. **未运行任何一方的示例**：AF-Go 的 `examples/02-agents/harness/*` 未执行。
3. **版本状态具时效性**：AF/Go/FreeHand 均在快速演进，本附录结论以 2026-12 的公开信息为准。