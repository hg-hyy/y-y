# NSGo × NSH 生态调研报告（2026-12-24）

> 调研对象：`D:\github\nsgo`（github.com/nsgo-dev/nsgo，本地 HEAD `e8577edd7`，origin/main `6165ff834`）与 `D:\github\nsh`（github.com/longbridge/nsh，本地 HEAD `aefeb5c70`）；另经 GitHub API 核实 nsgo-dev / longbridge 两个组织的公开仓库元数据（2026-12-24）。
> 环境：Windows 10 19044 / Go `1.27.5 windows/amd64` / rustc `1.98.1` / cargo `1.98.1` / node `v24.16.0`（无 bun）。
> 证据等级：**实测**＝本机命令输出；**代码审读**＝本机仓库源码/文档直读；**API**＝GitHub REST 返回值；**文档转写**＝仓内文档自述、未独立复核；**推算**＝由前几项推出。
> 临时文件：NSGo v0.7.0 的解包副本与测试产物放在 `%TEMP%`（`nsgo-v070`、`nsgo-hello*.exe`），未写入两仓库工作树；对 `D:\github\nsgo` 只做了 `git fetch origin main`（只更新远端跟踪引用），两仓库 `git status` 均保持原样。

## §0 结论

**一句话：NSH 是 Rust 写的「原生控件 + TSX/Rust」跨端 UI 框架，NSGo 是它两个月前启动的 Go 移植；两者同属一个高速演进的生态，规模已达百万行级，但都明确「API 未稳定」。对 yy 的正确姿势不是替换 MyGo，而是从它们的沙箱规范、agent 宿主分层、worktree Git 与 chat 组件设计里定向取经。**

| # | 结论 | 证据等级 | 证据 |
|---|---|---|---|
| 1 | 两项目都极新且迭代极快：NSH 仓库创建 2026-10-14，v0.1.0（10-17）→ v0.11.0（12-23），约每周一个 minor；NSGo 创建 2026-10-21，v0.1.0（11-16）→ v0.7.0（12-17），同样周级发版，另有每日 nightly | API + 实测 | GitHub API；`git log -1 --date=short <tag>` |
| 2 | 规模：NSGo 追踪文件 8,986、Go 1.79M 行（含测试 2,835 文件/72.3 万行）；NSH 4,670 文件、Rust 1.73M 行（含 489 测试文件/33.1 万行）+ TSX 10.9 万行 + Java 5.9 万行 | 实测 | 脚本遍历 `git ls-files` |
| 3 | 两者是同一设计的双语言实现：NSGo `NOTICE` 明确「NSGo is a Go port of Native Shell (NSH)」，非 Longbridge 关联；NSGo 的 `AGENTS.md` 把 `../nsh` 视为只读参考 | 代码审读 | `D:\github\nsgo\NOTICE:4-7`、`D:\github\nsgo\AGENTS.md` |
| 4 | 定位相反于 MyGo：NSGo/NSH 走「每个平台的原生控件（Win32/D2D、AppKit、GTK4、UIKit、Android View、DOM）」，MyGo 走「自绘 GPU 或系统 WebView」；NSGo 的对比文档自己承认 API 早期、生态小 | 文档转写 | `D:\github\nsgo\docs\public\en\comparison.md` |
| 5 | **实测风险**：NSGo 本地 HEAD `e8577edd7` 与 origin/main `6165ff834` 在本机 `go build ./examples/hello` 失败（Windows 后端接口未对齐，`internal\platform\windows\text_grown.go:153` 缺 `drawClippedBackground`）；同机用 tag `v0.7.0` 解包构建成功（84 s，产物 21.9 MB 未 strip），`go test ./examples/hello`（nsgotest 无头）1.2 s 通过 | 实测 | 见 §8.1 原始输出 |
| 6 | 性能不是替换理由：NSGo 自排 benchmark 里 Windows 文件（2026-11-10，MyGo v0.8.3 旧版）NSGo 只赢 4.7 ms 启动和 20% 体积；按它的口径把进程 CPU 与合成器 CPU 相加，`list`/`quotes` 两个场景 NSGo 反而更差（154.9 vs 134.7；175.6 vs 127.2）；macOS 文件（2026-12-10，MyGo v1.0.0-beta.10）MyGo 启动明显更快（182.8 vs 332.4 ms），NSGo 内存更低 | 实测（读取仓内 JSON） | `benchmark/results/{windows,darwin,linux}.json` |
| 7 | 生态是「一个框架 + 三十多个同时可当库的应用」：nsgo-dev 35 个公开仓，覆盖 agent 客户端（nsgo-agio）、Git 客户端（nsgo-onegit）、持久终端（weft-app）、Markdown 编辑器（jimo）、TSX 插件运行时（nsgo-tsx）、AI 设计（nsgo-scenra）、远程桌面（nsgo-remote）、游戏引擎（nsgo-game）等；NSH 侧有 gpui-kit/gpui-fast/nsh-longbridge/nsh-showcases 与社区小程序平台 | API + 文档转写 | GitHub API 列表；各仓 README |
| 8 | 与 yy 最直接可借的四块：① NSH/nsgo-tsx 的「签名包 + 能力声明 + 资源限额 + 硬化」生成式 UI 运行时模型；② nsgo-agio 的 host / wire / views 三层 agent 宿主边界；③ nsgo-onegit 的 worktree 中心 Git 工作流（对应 yy diff 评估的 D1 缺口）；④ nsgo `ui/chat`（会话/输入/reasoning/effort/find 组件）与 nsgotest 用户级测试风格 | 代码审读 + 文档转写 | 见 §7.3 |
| 9 | 许可：两者均为 Apache-2.0（NSGo `LICENSE` 版权 ONEO，`NOTICE` 记录对 NSH 的归属，`TRADEMARKS.md` 声明名称/Logo 不在许可内）；借鉴代码需保留 NOTICE 与归属；NSH 的核心设计记录在私有仓 `longbridge/nsh-docs`，外部贡献者拿不到全量算法文档 | 代码审读 | `LICENSE`/`NOTICE`/`TRADEMARKS.md`；`D:\github\nsh\AGENTS.md` |

## §1 调研口径

| 项 | 内容 |
|---|---|
| 本地仓库 | `D:\github\nsgo`（HEAD `e8577edd7`，2026-12-24 00:53 +0800，6191 提交；已 fetch 后 origin/main `6165ff834` 多 9 个提交）<br>`D:\github\nsh`（HEAD `aefeb5c70`，2026-12-23 18:40 +0800，5610 提交；`v0.11.0-21-gaefeb5c70`） |
| 外部元数据 | GitHub REST：orgs/nsgo-dev/repos（35 个）、orgs/longbridge/repos、两仓 releases/stars/forks/created_at |
| 实测动作 | ① 行数/文件数统计（Python 读 `git ls-files`，排除 `website/`、`testdata/`）；② NSGo 本地 HEAD 构建 `examples/hello`；③ `git archive v0.7.0` 解包到 `%TEMP%\nsgo-v070` 后构建 + `go test ./examples/hello`；④ yy 基线统计（`git ls-files` 只数 `*.go`） |
| 未做 | 未编译 NSH（Rust workspace 体量过大，未预取依赖）；未运行 NSGo 带窗口的 `nsgo dev`；未 clone nsgo-dev 其他 34 个仓库（仅 README 与元数据） |

## §2 项目元数据与规模

### 2.1 元数据（GitHub API + 本地 git，2026-12-24）

| 项 | NSGo | NSH |
|---|---|---|
| 仓库 | `nsgo-dev/nsgo` | `longbridge/nsh` |
| 一句话 | Build cross-platform apps in Go with truly native UI | Native Shell：native UI framework（Rust/TSX） |
| 创建 / 首版 | 2026-10-21 / v0.1.0 2026-11-16 | 2026-10-14 / v0.1.0 2026-10-17 |
| 最新稳定版 | v0.7.0（2026-12-17）；nightly 每日 `v0.7.1-nightly.YYYYMMDD` | v0.11.0（2026-12-23） |
| Stars / Forks / Open issues | 1,149 / 101 / 334 | 5,500 / 477 / 105 |
| 本地提交数 | 6,191 | 5,610 |
| 主语言与运行时 | Go 1.27.5（`go.mod:3`）；桌面目标纯 Go（purego + syscall/COM），Apple/Android 链接层面才用 cgo | Rust 2024，`rust-version 1.97`（`Cargo.toml`）；QuickJS（rquickjs）跑 TSX |
| 许可 | Apache-2.0（LICENSE 10,284 B，版权 ONEO）+ NOTICE + TRADEMARKS | Apache-2.0（LICENSE-APACHE） |
| 公开文档规模 | 1,446 个 `.md` / 12.4 万行；`docs/public/en` 50+ 篇 | 375 个 `.md` / 3.9 万行；`docs/dev` 50 篇；官网 `website/zh-CN` |

### 2.2 代码规模（实测，非空行略；排除 website/testdata）

| 语言 | NSGo 文件 / 行 | NSH 文件 / 行 |
|---|---|---|
| Go | 6,115 / 1,788,045（其中 `_test.go` 2,835 个 / 723,305 行 → 生产约 1.06M 行） | — |
| Rust | 9 / 571 | 1,916 / 1,727,877（测试 489 个 / 331,455 行 → 生产约 1.40M 行） |
| TSX / TS | 1 / 54；2 / 4 | 1,293 / 109,133；42 / 5,071（另有 JS 48/31,170、测试 TSX 1,140/60,363） |
| Java | 772 / 88,284（Android 运行时与测试宿主） | 194 / 58,576（Android 宿主） |
| Swift / C / Python / Shell | 11 / 3,488；6 / 1,427；3 / 441；12 / 809 | 2 / 1,257；3 / 418；50 / 5,749；2 / 42 |
| 其它值得记的 | JSON 25/14,860、YAML 134/14,923、JS 29/6,539、Rust 9/571 | MD 89/38,548、JSON 178/11,190、YAML 23/3,156 |

## §3 架构与平台矩阵

### 3.1 NSGo 平台分级（`support-tiers.yaml` + `ARCHITECTURE.md`，代码审读）

| 目标 | 级别 | 系统通道 | 发布门禁 | 备注 |
|---|---|---|---|---|
| macOS | Tier 1 | purego + ObjC runtime（AppKit），`CGO_ENABLED=0` | 阻塞 | 主机开发平台 |
| iOS / App Clips | Tier 1 | 同上 + Xcode 链接 | 阻塞 | 模拟器与真机，Clip 仅模拟器验过 |
| Android | Tier 1 | 预编译 Java 运行时启动 Go 可执行文件，管道通信；arm64 无 cgo，x86_64 模拟器需 NDK | 阻塞 | 运行时 `classes.dex`/`classes.jar` 预构建入库 |
| Windows | Tier 1 | `syscall` + COM：Direct2D、DirectWrite、WebView2、Media Foundation | 阻塞 | 本次实测唯一可跑目标 |
| Linux | Tier 1 | purego 加载 GTK 4/Pango/Cairo，WebKitGTK、GStreamer | 阻塞 | Steam Runtime 打包内置 GTK 4 |
| Web | Tier 1 | `syscall/js` + WASM，DOM | 阻塞 | 另有 `nsgo` Web 播放器用于嵌入 |
| tvOS / watchOS | Tier 2 | iOS 后端 + 各自 SDK；watchOS 用 SwiftUI 宿主 | 非阻塞 | watchOS 仅 Series 9/Ultra 2 及以上 |
| Terminal（TUI） | 实验 | tcell 纯 Go | 非阻塞 | `nsgotui` |
| 微信/QQ/支付宝/抖音小程序与微信/抖音小游戏 | 实验 | WASM 逻辑层 + `setData` 视图树 | 非阻塞 | 包体易超 2 MB；小游戏未真机跑过 |
| HarmonyOS | 实验 | `GOOS=js/wasm` 跑在 ArkWeb + ArkTS 宿主 FrameNode | 非阻塞 | 模拟器可跑，可选 HAP 签名 |

### 3.2 NSH 平台（README / AGENTS，文档转写）

| 平台 | 绘制 | 嵌入方式 | 最低要求 |
|---|---|---|---|
| iOS | UIKit、CoreText | `NshAppView`（Swift，XCFramework） | iOS 15+ |
| Android | Android View、StaticLayout | `NshView`（Java/Kotlin，AAR） | Android 8（API 26）+ |
| macOS | AppKit、Core Animation、CoreText | `AppView`（`nsh-platform-macos`） | macOS 14+ |
| Windows | Win32、Direct2D、DirectWrite | `AppView`（`nsh-platform-windows`） | Windows 10 1809+ |
| Linux | GTK 4、Pango | `AppView`（`nsh-platform-linux`） | GTK 4.14+ |
| GPUI（三桌面） | GPUI / GPUI Fast | GPUI view | Linux 需 Vulkan |
| Terminal | ratatui，字符 Cell 网格 | ratatui frame 区域 | 三平台终端 |
| Web | HTML、CSS | `createPlayer` 或 iframe | 现代浏览器 |

### 3.3 架构差异对照

| 维度 | NSGo | NSH | MyGo（对照） | yy 现状 |
|---|---|---|---|---|
| 语言 | Go（+ 通过 nsgo-tsx 写 TSX） | Rust（+ TSX，或 TSX 调 Rust nshm crate） | Go | Go + MyGo |
| 渲染 | 原生控件，每平台自绘 | 原生控件，每平台自绘 | 自绘 GPU 或系统 WebView | MyGo 自绘（桌面）+ Android 遥控端 |
| 反应式 | `core.NewSignal` + 组件函数（函数体只跑一次） | Rust signals / TSX Solid 式细粒度响应 | 自有的 signal/onFrame | 用 MyGo API |
| 可执行 UI 包 | `nsgo-tsx`：签名 TSX 包 + 沙箱 + OTA（仓外） | 仓内 `nsh-package`/`nsh-js`/`nsh-engine`：签名 `.nshpkg` + 每 surface 一个 QuickJS VM + 能力声明 + 限额 + 硬化 | — | 无插件运行时；生成式 UI 仅方案（`docs/2026-12-22-generative-ui-comparison.md`） |
| 构建全部目标 | 声明「一台 Mac + Go + Xcode」即可，无需 NDK/JDK/GTK/Windows 工具链 | 需各平台系统库（GTK 4、WebKitGTK、MSVC 等）与 Rust | 各平台按 MyGo 要求 | 仅 Windows 为主，linux 只 build，无 macOS runner |

## §4 NSGo 深潜

### 4.1 代码地图（生产 Go 行数 Top 25，实测）

| 目录 | 文件 | 行数 | 说明 |
|---|---|---|---|
| `internal/platform` | 1,293 | 368,428 | 各平台后端（windows/macos/ios/android/linux/web/watchos/harmonyos/tui/miniprogram…）+ 服务子系统（audio、camera、canvas、shader、updater、imageload… 共 60 个子目录） |
| `cmd/nsgo` | 296 | 139,754 | CLI 工具链：dev/build/test/check/doctor/package/publish、各平台宿主模板（Swift/Java/ArkTS）、changelog、release |
| `core` | 213 | 83,572 | 元素、环境、样式、布局、反应式、动画、服务 API |
| `examples/gallery` | 108 | 66,291 | 全功能 Gallery（同时是端到端测试载体） |
| `internal/driver` | 167 | 54,459 | 引擎/后端之间的 driver 契约与共享实现 |
| `nsgotest` | 93 | 26,848 | 无头/目标测试框架（press/type/find/scroll…） |
| `base` | 67+ | 23,761(+子包) | 无样式控件；另有 `base/richeditor` 18.3k、`base/terminal` 16.7k、`base/editor` 12.9k、`base/textview` 11.9k、`base/plot` 11.3k、`base/diff` 4.9k、`base/datatable` 4.4k、`base/dock` 2.5k、`base/flow` 2.0k |
| `ui` | 95 | 12,847 | 有样式控件；`ui/chat` 4,340 行（conversation/composer/reasoning/effort/draft/find/actions） |
| `gpu` | 33 | 10,295 | Go 编写 shader（WGSL 前端 + HLSL/GLSL/SPIR-V 翻译） |
| `gamepad` / `screencapture` / `microphone` / `camera` / `audio/voice` | — | 6.2k / 5.6k / 5.0k / 4.9k / 4.9k | 设备与媒体服务 |
| `ble` / `cloud` / `widget` / `desktop` / `mobile` / `web` / `tools` / `i18n` / `project` / `nativeext` / `devtools` / `updater` | — | 3.8k / 2.5k / 2.5k / 2.0k / … | 蓝牙、云、小组件/实况、桌面服务、移动服务、交互式 WebView、工具 API、i18n、项目模型、原生扩展、调试器、更新器 |

其它：`icons/lucide` 15k 行图标；`internal/shaderir` 18.9k + `internal/shader` 13.6k；`internal/layout` 12.3k；`internal/brotli` 8k；`internal/tailwind` 2.2k；`toolplugin` 定义插件钩子（build/test/check/watch/built/reload）。

### 4.2 关键设计约定（`AGENTS.md`，代码审读）

| 约定 | 内容 | 对 yy 的参考价值 |
|---|---|---|
| 不手写 C | 系统 API 走 purego/syscall；cgo 仅 Apple/Android 链接与该导出的一个函数；Swift 仅限 Apple 无其他接口处（widget、watch 宿主、StoreKit） | 证明纯 Go 也能触达 COM/D2D/ObjC；yy 的 Windows 工具可查是否有类似可替代的手写层 |
| 用原生视图、达到 MyGo 质量 | 组件每平台观感一致；某平台原生特性（如 Liquid Glass）其他平台要仿而不是省 | 把 MyGo 当质量基线这句话本身就是第三方对 MyGo 的定位 |
| 不按设备隐式改行为 | 尺寸/形态只随 `ui.SetAdapt` 与字体缩放变化 | 与 yy 移动端/桌面两套 UI 的显式分支一致 |
| 原生输入手感 | 滚轮/触控板/惯性/边缘回弹逐平台遵循系统；web 也按桌面应用而非网页处理 | 输入法/滚动是桌面 agent UI 常被忽略的长期成本 |
| 滚动条贴边、列表不做 hover、光标不自定义 | 细节规范 | 可直接抄进 yy UI 规范 |
| 测试 | 一切用 `go tool nsgo check/test`；PR 必填 Local CI 块并由 bot 打标签 | 与 yy 的 PR evidence 门禁同款思路，可互相印证 |
| 规模纪律 | 每包 import 边界由 `internal/moduletest/layering_test.go` 检查；API 可破坏性清理（带 `Breaking:` changelog 片段） | 大型 Go 仓的可维护性门禁样例 |

### 4.3 工具链与 agent 资产

| 资产 | 实测/审读 |
|---|---|
| CLI | `nsgo init/dev/build/test/check/doctor/package/publish` + 插件机制（`toolplugin`：Go tool 以 JSON-in/JSON-out 提供 build/test/check/watch/built/reload 钩子；`nsgo.yaml plugins:` 声明） |
| 测试 | `nsgotest`：`app.Find("text:/^Clicks: /")`、`app.Press("role:button …")`、`app.Type(id, …)`；无头或 `-target` 逐平台；`nsgo test` |
| 面向 coding agent | 仓内 `skills/nsgo/`（SKILL.md + 5 篇 reference）、`.agent/skills/nsgo`、官网 `llms.txt`、`docs/public/en` 50+ 篇（含 `comparison.md`、`embedding.md`、`testing.md`） |
| 嵌入 | `nsgo build -embed -target …`：iOS/tvOS 出 XCFramework、Android AAR、Web 静态包；桌面 Go 宿主用 `nsgo.NewView(app.Root, nsgo.HostChannel(channel), …)`，拿到的 `Handle` 是 NSView/GtkWidget/子窗口；`core.Host` 通道以 JSON 传参/事件/回调，宿主机可注册 `core.Native` 原生组件 |

## §5 NSH 深潜

### 5.1 Crate 地图（生产 Rust 行数 Top 16，实测）

| crate | `.rs` 文件 | 行数 | 角色 |
|---|---|---|---|
| `nsh-core` | 338 | 378,930 | 原语、几何、样式、布局、反应式，无平台/JS 依赖 |
| `nsh-base` | 384 | 320,534 | 无样式功能组件、状态、输入、焦点、可访问性；仅依赖 core |
| `nsh-platform-windows` | 84 | 162,936 | Win32/D2D/DirectWrite 后端 |
| `nsh-platform-macos` | 192 | 140,929 | AppKit 后端 |
| `nsh-cli` | 96 | 104,307 | `nsh` 单二进制：init/run/package/publish/test/check/compat |
| `nsh-js` | 87 | 90,665 | JS 面与 QuickJS 绑定、协议序列化 |
| `nsh-engine` | 102 | 83,352 | 引擎：一次 `Core::commit` → `MountBatch` → 主线程一次切换 |
| `nsh-platform-linux` | 56 | 72,893 | GTK 4 后端 |
| `gpui`（独立 workspace） | 52 | 62,491 | GPUI 嵌入后端（不进根 workspace 默认检查） |
| `nsh-platform-ios` | 55 | 61,163 | UIKit 后端 |
| `nsh-testing` | 45 | 46,246 | 测试驱动/无头追踪 |
| `nsh-platform-tui` | 62 | 44,913 | ratatui 终端后端 |
| `nsh-platform-web` | 62 | 25,631 | HTML/CSS 后端（含 `compiler` wasm 特性） |
| `nsh-extra` | 42 | 18,735 | 相机/相册/定位/推送/分享/语音等可选能力 |
| `nsh-platform-android` / `nsh-bundler` / `nsh-platform-apple` / `nsh-macros` | 35/21/27/13 | 18.5k / 18.2k / 15.6k / 9.6k | Android 宿主、打包器、Apple 共用、过程宏 |

### 5.2 TSX 运行时、签名包与沙箱（`docs/dev/signed-packages.md`、`docs/dev/sandbox.md`，代码审读）

| 机制 | 细节（原文要点） |
|---|---|
| 进程模型 | 每个 surface 一个 QuickJS VM；bundle 只含应用代码，运行时/渲染器/模块全在 Rust；字节码被视为**可信输入**（QuickJS 不校验字节码），只从应用资源、dev server 或校验过的包加载 |
| 默认限额（仅嵌入方设限，`Limits::default`） | 堆 256 MB、栈 4 MB、加载 10 s、每次调用 2 s（一次事件+渲染、一次列表绑定、一次定时器、一帧回调、微任务排空共用最外层预算）、节点数 200,000；树深上限 1024；数组上限 2^20；样式/子节点嵌套上限 64；超时用中断异常，OOM/配额超限直接停 VM（`Host::fatal`） |
| 硬化（dev server 来源除外） | 删除 `eval`，`Function`/`AsyncFunction`/生成器构造器抛错，冻结 `Object`/`Array`/`Function`/`String`/`Number`/`Promise`/`Map`/TypedArray` 原型；`Error.prototype` 保留可写并修复 override mistake |
| 能力声明（`nsh.json` `"capabilities"`） | `network`（hosts/http 细到方法、scheme、端口、路径前缀）、`webview`（hosts、`input` 默认关、`runtimeOrigin` 默认关）、`statusBar`、`process`（`execute` 只认精确可执行名/绝对路径/`asset:/`；`exit`；`env`）、`fs`（`read`/`write` 受信根）、`clipboard`、`picker`、`share`、`photos`；未声明即拒绝 |
| 签名包 `.nshpkg` | 两级密钥：离线 root key 签发 release key 证书（可限定 app id 模式与有效期），release key 签包并携证书→可轮换；每个签名上下文分隔（`context\0sha256(message)`）；包 = JSON 头（app id/版本/声明能力/字节码版本/最低运行时/签名时间/文件表 SHA-256）+ 文件（源码、字节码、source map、资源）+ 签名；format 2 用 zstd 压缩但签名/身份覆盖原始编码 |
| 宿主需求匹配 | 包头可选 `requires`（所需 Rust nshm 最低版本，caret）与 `parts`（不加载则无法运行的部分）；宿主以 `HostProfile`（运行时版本 + 已链接 nshm + 可用 parts）回答，`HostProfile::check` 在代码运行前判定，不满足则加载失败并列出全部缺项 |
| 发布与校验 | `nsh publish` 拒绝设备会拒绝的包（证书须覆盖 app 与时间）；支持 `--min-runtime` / `nsh.json minRuntime` 最低运行时、`nsh check` 对 nshm 需求做静态检查、`nsh compat record` 记录 API 版本以便 `requires` 校准；源码图可 `nsh symbolicate` |
| 架构定位 | NSH 自述「在既有应用/独立应用里嵌入**动态下发的原生 UI**」；README 明确把「apps load TSX modules at run time — plugins, features, UI generated by AI — delivered as signed packages and run in a sandbox the host configures」列为卖点 |

### 5.3 性能规则（README/AGENTS，文档转写）

QuickJS 是「最慢的一环」，规则要求 JS 只做最少的事：反应式图/渲染器/模块全在 Rust，编译后的 JSX 直接调原生；一次 JS turn 的操作入队 → 一次 `Core::commit` → 一次 `MountBatch` → 一次主线程切换，禁止逐项跨 FFI；热路径用稠密 `Vec` 槽位而非 HashMap；不发送未变化的样式/帧；文本测量按约束缓存；热路径改动必须附 `nsh test --trace` 前后对比。

## §6 生态地图（GitHub API 实测，2026-12-24）

### 6.1 nsgo-dev 组织（35 个公开仓库）

| 分类 | 仓库（stars） |
|---|---|
| 核心/运行时 | `nsgo`（1,149，Apache-2.0 + 商标）、`nsgo-tsx`（7，TSX + 签名包 + 沙箱 + OTA，Go module 插件）、`nsgo-ui`（7，Vercel UI SDK 移植：headless 组件 + 进程内语义 agent bridge + 契约测试）、`nsgo-game`（16，纯 Go 2D/3D 游戏引擎，27 模板、场景编辑器、MCP、statedump、glTF/PBR/CSG）、`setup-nsgo`（1，GitHub Action 安装 CLI） |
| Agent / 开发工具 | `nsgo-agio`（18，coding agent 库 + 应用：驱动 pi/Codex/Claude Code/OpenCode/Grok Build/Antigravity/Kiro/Muse Code/fx/CodeBuddy Code，单进程或 server/client，桌面与手机视图）、`nsgo-onegit`（13，worktree 中心多仓 Git 客户端，对齐 Fork 工作流）、`weft-app`（7，持久 server-client 终端/复用器，libghostty-vt，agent hooks/inbox/提示队列，内置浏览器/Git diff/Markdown/文件面板）、`jimo`（16，原生 Markdown 编辑器 + CLI，PDF/Word 审阅、导出、批注）、`nsgo-scenra`（40，AI 对话设计界面与流程图，.scenra 纯文本设计文件）、`nsgo-remote`（12，VPN 内远程桌面：H.264/HEVC/AV1、剪贴板/文件双向、无账号无中继）、`nsgo-hando`（30，局域网/AirDrop 替代传文件）、`nsgo-rich`（4，数学公式与 Mermaid 图）、`nsgo-media`（6，视频播放内核）、`nsgo-stage`（6，Go 做视频与音乐）、`headless-kiln`（4，面向 agent 的无头 3D 建模/渲染/动画）、`nsgo-onegit`、`nspet`（7，可嵌入 NSGo 的桌面宠物）、`reel-app`（7，Linux/macOS/Win 录屏）、`spruce-app`（0，磁盘清理）、`packsmith`（0，WoW 插件管理器）、`nsgo-umapp`（1，Umami 分析客户端）、`nsgo-cadence`（0，习惯/专注计时）、`agy-monitor`（0，本地 Antigravity agent 监控）、`ci-status`（0，GitHub Actions 可视化） |
| 游戏样例 | `game-ember-vigil`（2）、`game-sandial`（1）、`orbit-academy-game`（1）、`aether-game`（0）、`catgame`（2） |
| 图标/站点/基建 | `nsgo-icons-kubai`（6，已归档，上游已直接支持）、`nsgo-icons-flags`（1）、`nsgo-website`（1，TS）、`homebrew-tap`、`nsgo-labic`、`.cirun` |

模式观察（代码审读 + 文档转写）：nsgo-dev 的应用普遍「一份代码两种用法」——`nsgo-agio` 同时是库（`host.Host` + `wire.ListenAndServe/Dial` + `chatview.Conversation`）与应用（`cmd/agio`）；`nsgo-remote` 同时是 `host.Host`/`client.SessionView` 库与应用；`nsgo-game` 同时是引擎与编辑器。每个仓库都带 README 截图、release 产物与自带 skill/llms.txt 的趋势明显。

### 6.2 NSH 侧（longbridge 组织与社区）

| 仓库 | Stars | 说明 |
|---|---|---|
| `longbridge/nsh` | 5,500 | 主仓（Rust，Android 宿主 Java 5.9 万行） |
| `longbridge/gpui-kit` | 23,802 | 其 `gpui-base` 是无样式基础组件来源，`nsh-base` 沿用其命名与范围及 Coding/Design Guides（NSH README 致谢） |
| `longbridge/gpui-fast` | 843 | GPUI 性能分支，NSH 的 gpui 后端支持 |
| `longbridge/nsh-showcases` | 14 | NSH 展示应用（TS） |
| `longbridge/nsh-longbridge` | 19 | 面向 NSH 的组件库（Rust，一份实现多端） |
| `longbridge/nsh-compat` | 2 | 已冻结 API 记录与兼容性检查 |
| `longbridge/nsh-perf-bench` | 0 | 性能基准 |
| `huacnlee/nsh-platform-miniprogram` | 文档引用 | 社区微信小程序平台示例（`docs/dev/platforms.md`） |
| 其它 | — | `nsh-docs` 为私有设计仓；致谢名单含 GPUI(Zed)、GPUI Kit、shadcn/ui（主题 token）、Solid（反应式模型） |

## §7 对 yy 的对照与可借清单

### 7.1 yy 基线（本机测，HEAD `63a4358`，工作树含并行会话改动）

| 项 | 实测值 |
|---|---|
| 模块 / Go 版本 | `module yy`，`go 1.27.5`（`go.mod:1-3`）；`mobile/go.mod` 亦为 `go 1.27.5`；`cmd/yy/main.go` 只 import `yy/internal/app` |
| UI 框架 | `github.com/egoist/mygo v1.0.0-beta.13.0.20261215151100-922687f5b0d8`（`go.mod:7`）；`internal/app/view.go:12-18` 直接 import mygo/style/ui/editor/markdown |
| 生产 Go 行数（`git ls-files`，排除 docs/scripts/.github/.agents/screenshots） | 88,446 行 / 非测试文件；其中 `internal/app` 214 文件 44,075 行、`internal/tools` 16/3,751、`internal/policy` 15/2,982、`internal/runtime` 14/2,498、`internal/approval` 15/2,386、`internal/remote` 12/2,208、`internal/desktop` 7/2,052、`internal/library` 9/1,989、`internal/mcp` 8/1,803、`internal/orchestrator` 8/1,769、`internal/sandbox` 8/1,563、`internal/eval` 7/1,520、`internal/transcript` 7/1,467、`internal/compact` 5/1,433、`internal/snapshot` 9/1,421、`mobile` 3/1,254；测试另 42.8k 行于 internal/app 等；全部 Go（含测试）158,358 行。与同日另一报告 88,375 行同量级（口径/并行改动差） |
| 渲染面 | 桌面 `markdown.Stream`（MyGo）；`internal/app/*.go` 中 `markdown.Options/Stream` 5 处引用；mobile/view.go 只有 1 处 `markdown`（注释，第 269 行），27 处 `ui.Text(`；仓库无前端（Vite/TS）目录，`internal/webclient` 仅 131 行抓取辅助 |
| 插件/沙箱 | 无第三方 UI 插件运行时；工具侧有 `internal/sandbox`、`internal/ossandbox`、`internal/guard`、`internal/policy`；生成式 UI 仅路线评估（`docs/2026-12-22-generative-ui-comparison.md`，选 A2UI 侧） |
| 与 Git 数据 | diff 面板按「逐文件 × 逐回合」双源，不读 git（`docs/2026-12-22-diff-capability.md` D1–D8 缺口） |
| 与远程/手机 | `internal/remote`/`remoteclient`/`relay`/`relayproto`/`relaytunnel` 自研协议（约 4k 行），mobile 为独立 Go 模块（3 个非测试 .go，1,254 行） |

### 7.2 能力矩阵（NSGo / NSH / MyGo / yy）

| 能力 | NSGo | NSH | MyGo（yy 现用） | yy 自身 |
|---|---|---|---|---|
| 原生系统控件（文本、输入法、无障碍、选择、滚动） | 是（Tier 1 六端） | 是 | 否（自绘；WebView 模式可显示网页） | 依赖 MyGo 自绘 |
| 自绘 GPU 一致性 | 否（各端原生观感略有差异，文档自认） | 否 | 是 | 是（当前） |
| 平台覆盖 | macOS/iOS/Android/Win/Linux/Web + tvOS/watchOS(T2) + TUI/小程序/HarmonyOS(实验) | iOS/Android/macOS/Win/Linux/Web/GPUI/TUI | macOS/Win/Linux/iOS/Android/Web | Windows 桌面 + Android 遥控端 |
| 无 cgo 桌面 | 是（purego/syscall） | 不适用（Rust FFI） | 是（MyGo 纯 Go） | 是 |
| 桌面壳：托盘/通知/菜单/多窗口/文件拖放/更新与安装包 | 全内置（`updater`、安装器、MSIX/pkg/dmg/AAB/Flatpak 等，roadmap 逐项列缺口） | 全内置（`nsh-updater`、打包签名，按 OS 出 runner） | MyGo 提供窗口/部分系统能力，安装与更新 yy 自建 | 自建（`internal/desktop`、tray、updater 12 处引用） |
| 富文本/编辑器/diff/终端/图表 | `base/editor`、`base/richeditor`、`base/diff`、`base/terminal`、`base/plot`、`base/datatable`、`base/dock`、`base/flow` | `nsh-base` 含 Editor/DiffView/RichEditor/Terminal/plot（Cargo feature 可裁） | MyGo 有 markdown/editor/diffview 等 | 用 MyGo 组件 + 自研 diffview |
| 内建 chat 组件 | `ui/chat`（4,340 行：conversation/composer/reasoning/effort/draft/find/actions） | `nsh-base` 无独立 chat 目录（有基础组件与 design guides） | 无（yy 自建会话 UI 于 internal/app 44k 行） | 自建 |
| 可执行/签名 UI 插件与热更新 | nsgo-tsx（仓外）：TSX 解释执行 + 签名包 + 沙箱 + OTA | 仓内成熟方案：`.nshpkg`、QuickJS VM、HostLimits、capabilities、硬化、两级密钥 | 无 | 无 |
| Agent 宿主/远程分层 | nsgo-agio：host/wire/views 库 | 不在 NSH 本体 | — | `internal/remote` 等自研 |
| 用户级测试框架 | `nsgotest`（press/type/find/scroll，无头或逐目标） | `nsh test`（无头/`--trace`/逐目标） | MyGo 有 Tester（yy 已用于若干视觉测试） | go test + golden + archtest |
| Agent 友好资产 | `skills/nsgo` + `llms.txt` + 50+ 公开文档 | `skills/nsh`/`nsh-design-guides` + llms.txt + 公开文档 | — | `.agents/skills/auto-pr*` 面向自身开发 |
| API 稳定性 | README：「early, API is not stable yet」 | 有冻结记录与 compat 测试，但 0.x 快速发版 | beta | 0.2.x |

### 7.3 生态项目 → yy 可借清单

| 来源 | 它做了什么（文档转写/审读） | yy 现状 | 可借什么、不借什么 |
|---|---|---|---|
| NSH `signed-packages.md` + `sandbox.md` | 动态下发 TSX 的完整信任模型：能力声明、默认限额、硬化、两级密钥、宿主需求匹配、发布拒绝不合格包 | yy 生成式 UI 只有 A2UI 式声明方案，未定运行时限额/能力声明/签名 | **借模型**：给 `internal/richui` 方案补「能力声明 + 限额 + 签名/校验 + 升级回滚」四节；不借 QuickJS（yy 不打算执行模型 JS） |
| `nsgo-tsx`（仓外） | 把同一套能力以 Go module 插件交付给 NSGo：`compiler.App`、`#plugin` 模板（签名 TSX 包声明 capabilities 与 limits）、OTA | yy 无插件机制 | 参考其「插件=签名包 + 能力 + OTA」的产品化形态；需 clone 核实细节（本报告未 clone） |
| `nsgo-agio` | 10 种 agent CLI 驱动 + `host.Host` + `wire.ListenAndServe/Dial` + `chatview`/`chatview.Bind`，单进程或 server/client 同一套视图 | yy 是自有 agent 内核（非 CLI 多路复用），远程链路 `internal/remote*` 自研 | 借**边界划分**（宿主/传输/视图三层与「phone 只做 client」）；不照搬多 CLI 驱动（与 yy 单 agent 定位不同） |
| `nsgo-onegit` | worktree 中心的多仓 Git 客户端（统一侧栏、in-place worktree 切换、对齐 Fork 的工作流） | yy 有 worktree（`~/.yy/worktrees/<sid>`、三态风险检查），但 diff 面板无 git 数据源（D1） | 借 **worktree 优先的信息架构**与「git 数据源」补齐思路，对应 `docs/2026-12-22-diff-capability.md` 的 D1/D2 |
| `weft-app` | 常驻 server 持有 shell/tab/split；客户端重启不丢；Claude Code/Codex/Gemini hooks 的 agent 状态与提示队列/收件箱；内置浏览器、Git diff、Markdown、文件面板 | yy 有 `internal/hooks`（用户生命周期 hook）、bash/SSH 工具，无持久终端的 server/client 拆分 | 借「agent 状态 hook + 提示排队」交互与「会话归守护进程」持久化；不换 yy 工具执行模型 |
| NSGo `ui/chat` | composer/draft/reasoning/effort/find/actions 等聊天专用组件 | yy 聊天气泡、活动条、思考行自建 | 借组件切分与状态字段（如 effort、draft 持久化、会话内查找） |
| NSGo `nsgo-ui` | headless 组件 + 进程内语义 agent bridge + 契约测试 | yy 无 UI 语义桥/组件契约测试 | 评估「界面语义可被 agent 发现与驱动」是否值得为 yy 的 agent 自检增加 |
| NSGo `nsgo-scenra` | 让现成 coding agent 以纯文本 `.scenra` 文件设计屏幕/流程图，应用实时重绘并可模拟点按 | yy 的 artifact 是文件卡片 | 参考「文件即设计稿 + 应用渲染 + 退出重载」的 artifacts 交互 |
| `nsgo-remote` | H.264/HEVC/AV1 远程桌面，明说「无密码、不加密，仅在 VPN/隧道内使用」 | yy 远程走 TLS/中继/配对码（见 `docs/remote-relay.md`） | **反面教材**：不借其安全模型；可看其自适应码率/剪贴板文件双向设计 |
| NSGo `nsgo-game`/`headless-kiln` | 纯 Go 3D + 面向 agent 的无头建模渲染，带 JSON Schema/MCP/statedump | 与 yy 无关 | 只作为「生态把 agent 当一等用户」的样本 |
| NSGo `docs/public/en/comparison.md` | 自评：优势原生视图/体积/单命令发布/可嵌入；劣势生态小、平台有差异、TSX 解释执行较慢 | — | 第三方对 MyGo 的定位引用：MyGo＝自绘 GPU、可网页承载、Go 无 cgo、覆盖桌面/手机/Web |

### 7.4 性能对照（直接读取仓内 `benchmark/results/*.json`，实测读取；单位按 README：启动 ms，内存 MB，CPU 为单核百分比）

Windows（2026-11-10，Ultra 9 285K；versions `mygo v0.8.3`、`nsgo 03896f1`、`nsh 0.4.0`）：

| 场景 | NSGo | MyGo | NSH | 备注 |
|---|---|---|---|---|
| counter 二进制体积 | 7.98 MB | 10.54 MB | 43.28 MB | README 榜面写「约 8 MB」 |
| counter 启动 / 内存 | 160.7 / 56.5 | 165.4 / 59.8 | 160.7 / 57.5 | 三者几乎相同（NSGo 快 4.7 ms） |
| list 启动 / 内存 / fps | 21.3 / 68.2 / 260 | 28.7 / 73.7 / 259.1 | 161 / 61.9 / 260 | NSGo 启动最快 |
| list 进程 CPU + 合成器 CPU | 27.7 + 127.2 = **154.9** | 30.5 + 104.2 = **134.7** | 23.1 + 125.6 = 148.7 | 按 README「两者相加比较」口径，NSGo 比 MyGo 高约 15% |
| quotes 启动 / 进程 CPU + 合成器 CPU | 156.3；47.0 + 128.6 = **175.6** | 30.0；39.7 + 87.5 = **127.2** | 160.6；33.7 + 124.1 = 157.8 | NSGo 启动慢 126 ms、合计 CPU 高约 38% |

macOS（2026-12-10，Apple M1 Max；`mygo v1.0.0-beta.10`、`nsgo cce6c3b8f`、`nsh 0.9.0`）：

| 场景 | NSGo | MyGo | NSH |
|---|---|---|---|
| counter 启动 / 内存 / 体积 | 332.4 / 24.8 / 10.72 MB | 182.8 / 30.8 / 10.89 MB | 296.8 / 20.5 / 12.87 MB |
| list 启动 / 内存 / cpu+comp | 290.4 / 35.8 / 14+23.8=37.8 | 186.8 / 64.0 / 12.6+23.7=36.3 | 284.1 / 26.6 / 14.1+7=21.1 |
| quotes 启动 / 内存 / cpu+comp | 300.9 / 46.3 / 20.1+16=36.1 | 256.7 / 71.4 / 15.1+21.7=36.8 | 308.6 / 54.9 / 24.5+24.9=49.4 |

Linux（2026-11-10，Ryzen 9 6900HX；`mygo v0.8.3`、`nsgo 03896f1`、`nsh 0.4.0`）：NSGo 体积 7.53 MB vs MyGo 9.99 MB vs NSH 38.24 MB；counter 启动 81.2 / 98.1 / 90.0 ms，内存 45.4 / 67.2 / 47.6 MB；list 与 quotes 的 cpu+comp 分别是 NSGo 13.4 / 24.0、MyGo 11.2 / 15.6。

口径提醒（文档转写 + 推算）：① 三个结果文件日期与版本不一致（Windows/Linux 停在 2026-11-10 的 MyGo v0.8.3，darwin 在 2026-12-10 更新到 MyGo v1.0.0-beta.10；yy 现用 beta.13），不能跨平台/跨条目混比；② Windows 的合成器读数是 `dwm.exe`，需要提权桌面会话，且 README 自承 GPU 渲染器（MyGo/GPUI）与原生视图（NSGo/NSH）要相加才算公平；③ 「counter 启动最快」仅成立在 Windows 这份旧数据上（4.7 ms），macOS 上 NSGo 反而慢 150 ms 左右；④ 基准程序是最小 counter/quotes/list，不代表真实 agent 应用（yy 桌面 44k 行、含 Markdown 流式与编辑器），**只能说明量级同阶，不能推出替换后更快**。

### 7.5 许可与归属

| 项 | NSGo | NSH | 对 yy 的含义 |
|---|---|---|---|
| 许可证 | Apache-2.0（`LICENSE` 版权 ONEO） | Apache-2.0（`LICENSE-APACHE`） | 可复用代码，但需保留版权/许可/NOTICE，标明修改 |
| 归属声明 | `NOTICE`：Go 包译自 NSH，非 Longbridge 关联；另列 purego ObjC block、Microsoft MRT Core、Material Color Utilities、Tailwind 调色板等来源 | README 致谢 GPUI/gpui-kit/shadcn/solid；核心设计在私有 `nsh-docs` | 若从 NSGo 抄实现片段，需同时遵守其对 NSH 的 NOTICE 链；yy 现有许可证需核对兼容（本报告未审 yy LICENSE，**未验证**） |
| 商标 | `TRADEMARKS.md`：NSGo 名称与 Logo 不随 Apache 许可授予 | 正式产品名 Native Shell | 不得用其名义宣传兼容，除非获得许可 |

## §8 风险与未验证项

### 8.1 实测原始输出（本机，2026-12-24）

```text
# NSGo 本地 HEAD e8577edd7，workdir D:\github\nsgo
exit=1 elapsed=66s
go: downloading golang.org/x/net v0.64.0 ...（略）
# github.com/nsgo-dev/nsgo/internal/platform/windows
internal\platform\windows\text_grown.go:153:30: cannot use (*grownTextLayout)(nil) (value of type *grownTextLayout) as drawnText value
 in variable declaration: *grownTextLayout does not implement drawnText (missing method drawClippedBackground)

# origin/main 领先本地 9 个提交（以 terminal 主选区、nowplaying、updater 为主），不包含 text_grown 修复
origin/main=6165ff834

# tag v0.7.0 经 git archive 解包到 %TEMP%\nsgo-v070（workdir 内首次误在源仓编译复现同一错误）
exit=0 elapsed=84s
exe_bytes=21938688

# v0.7.0 无头测试
exit=0 elapsed=66s
ok  	github.com/nsgo-dev/nsgo/examples/hello	1.209s
```

### 8.2 风险矩阵

| # | 严重度 | 风险 | 证据 |
|---|---|---|---|
| 1 | 高 | NSGo 主分支（含 origin/main）在 Windows 目标**当前不可编译**：连续提交做 `backgroundClip` 文本跨端改造时 Windows 后端接口未同步 | 实测；`text_grown.go:153`；`git log -- text_grown.go` 最近两次为 12-23 14:27 与 13:56，其后还有 12-24 00:53 的提交 |
| 2 | 高 | 两项目 API 均未稳定（NSGo README 明说；NSH 每 PR 可破坏性清理并逐版本记录），按天迭代；「今天照它写的代码，下个 minor 可能编译不过」 | README + changelog 规则（代码审读） |
| 3 | 中 | NSGo 的隐蔽平台耦合：声明「一台 Mac 即可构建所有目标」，Windows 只覆盖 Windows 宿主；Linux 依赖 GTK 4 与系统库，iOS/watchOS 需 Xcode，x86_64 Android 需 NDK | `AGENTS.md`、`ARCHITECTURE.md` |
| 4 | 中 | 性能榜版本滞后且口径多：三份 results 日期/版本不一，Windows 仍拿 MyGo v0.8.3 比；合成器需要提权读 dwm | `benchmark/results/*.json`、`benchmark/README.md` |
| 5 | 中 | NSH 的完整设计依据不可见：核心算法/阈值/性能分析在私有 `longbridge/nsh-docs`，外部贡献者只能写「Maintainers」 | `D:\github\nsh\AGENTS.md` 第 1 节 |
| 6 | 中 | NSH 把 QuickJS 字节码视为可信输入（QuickJS 不校验字节码，伪造字节码可破坏内存），安全边界依赖「只从签名/可信来源加载」；若 yy 将来引入类似运行时要独立审计 | `docs/dev/signed-packages.md:4-7` |
| 7 | 低 | 规模与热度会放大维护预期：NSGo 334 个 open issues、NSH 105 个；大量功能只在模拟器/单平台验证过（roadmap 逐项列出「尚未在真机验证」） | GitHub API、`docs/roadmap.md` |
| 8 | 低 | 商标与归属：NSGo 名称/Logo 不随 Apache 许可；标注「兼容 NSH/NSGo」需注意 | `TRADEMARKS.md`、`NOTICE` |

### 8.3 未验证项

| # | 未验证内容 | 原因 |
|---|---|---|
| 1 | NSH 在本机能否构建/测试（cargo build nsh-cli / cargo test --workspace） | 1.7M 行 Rust + 未预取依赖，本次未跑 |
| 2 | NSGo 的 `nsgo dev`/真实窗口渲染、输入法、无障碍、TUI、Web 目标在本机表现 | 只跑了 `go test ./examples/hello` 的无头用例与 `go build` |
| 3 | nsgo-tsx / nsgo-agio / nsgo-onegit / weft-app 等 34 个仓的实际代码质量、测试与体积 | 未 clone，结论仅来自 README 与 GitHub API 元数据 |
| 4 | NSGo 生态项目的安全模型（如 agio 的 wire 认证/加密细节、nsgo-remote 依赖网络隔离的实际风险） | 仅读 README 自述（nsgo-remote 明说不加密、无密码） |
| 5 | NSGo/NSH 2026-12-24 之后版本对「生成式 UI / 签名包 / 沙箱」的改动（当前只核到本地 HEAD） | 固定快照 |
| 6 | yy 侧 `docs/registry.json` 与 `docs/README.md` 之外是否有并行会话同时改文档 | 本轮只追加单条并跑 TestDocs，见 §9 收尾 |
| 7 | 性能：yy 实际桌面平均帧耗时/输入延迟 vs NSGo 同功能样例 | 未构建 yy 视觉基线对照，benchmark 只覆盖最小 counter/quotes/list |

## §9 P0 缺口清单（yy 视角）

| # | 严重度 | 问题 | 证据 |
|---|---|---|---|
| P0-1 | 高 | 生成式 UI 方案缺「运行时限额 + 能力声明 + 签名/回滚」三件套：yy 现选 A2UI 式（声明式、不执行模型代码），但一旦要支持可安装 UI 包/插件，没有对应的宿主能力声明与资源上限模型可依 | `docs/2026-12-22-generative-ui-comparison.md`；NSH `docs/dev/sandbox.md`、`docs/dev/signed-packages.md` 给出可比对基线（256 MB/4 MB/10 s/2 s/200k 节点） |
| P0-2 | 高 | Git 数据源缺失（D1）与 worktree 能力脱节：yy 已有 worktree 管理但没有 staged/分支/commit 维度的 diff 数据源，也没有 worktree 中心的多仓视图（nsgo-onegit 已把这套做成完整产品） | `docs/2026-12-22-diff-capability.md` D1–D8；nsgo-onegit README（API 实测 13★） |
| P0-3 | 中 | 远程/手机链路的协议边界自研且分散（`internal/remote`/`remoteclient`/`relay`/`relayproto`/`relaytunnel`），对照 nsgo-agio 的 host/wire/views 三层与「单进程或 server+client 同视图」，yy 缺少可复用的传输抽象与协议契约测试 | 实测算行（见 §7.1）；nsgo-agio README 文档转写 |
| P0-4 | 中 | 桌面壳与更新/安装资产靠自建（`internal/desktop` 2,052 行、tray/updater/installer 分散在 app 层），对照 NSGo/NSH 把「签名安装包 + 自动更新 + 各平台发布目标」做成工具链一等公民，yy 的发布/更新体验与可验证性存在明显差距 | 实测算行；NSGo `docs/architecture/tool.md`、`docs/architecture/updates.md`（代码审读） |
| P0-5 | 中 | 缺少「界面语义可被 agent 发现/驱动」的机制：nsgo-ui 的 agent bridge 与 NSH 的能力声明/可访问性规范都面向 AI；yy 的生成式 UI 只到组件渲染，未定义交互回写与可访问语义 | nsgo-ui README、NSH `docs/dev/sandbox.md`（文档转写）；yy `docs/2026-12-22-generative-ui-comparison.md` |
| P0-6 | 低 | 面向 agent 的公开文档/技能资产不对齐：NSGo（`skills/nsgo` + `llms.txt` + 1,446 个 md）与 NSH（`skills/nsh` + `llms.txt`）把「让 coding agent 会用本框架」做成发行物；yy 目前只有 `.agents/skills/auto-pr*` 面向自身开发，**未核实**是否已有面向外部用户的 llms.txt/技能包 | 代码审读 `D:\github\nsgo\skills`、`D:\github\nsh\skills`；yy 仓根目录列表（实测未见 `llms.txt`） |

**确认没问题的部分**：① 两仓库本地工作树干净、未被我改动；② NSGo v0.7.0 在 Windows 上可构建、可无头测试（实测通过）；③ 两项目许可均为 Apache-2.0 系且归属声明清晰，yy 若要借鉴代码在法律路径上不存在阻断（仍需履行 NOTICE/商标义务）；④ NSH 的沙箱/签名文档给的是可量化、可逐项对照的规范，不是营销话术。

## §10 下一步（供选，回数字即可）

1. **只出方案不改代码**：把 §7.3 的 P0-1/P0-5 写成 `docs/2026-12-24-richui-sandbox-spec.md`（给 yy `richui` 补能力声明、限额、签名/回滚、agent bridge 四节），并映射到 NSH/nsgo-tsx 的对应字段。
2. **定向源码调研**：clone `nsgo-agio`、`weft-app`、`nsgo-onegit` 到 `D:\github`（只读），各出一页「协议/状态机/UX 可借清单」，不搬代码。
3. **最小 PoC**：用固定 tag `v0.7.0` 在 `%TEMP%` 搭 NSGo 的 `examples/hello` + `ui/chat` + `base/terminal` 样例，实测 Windows 输入法/DPI/启动/内存与 MyGo 同功能对照，限时 1 天出数据，结论仅用于「借不借设计」，不做迁移评估。
4. **并入现有计划**：把 §9 的 P0-1..P0-6 作为候选写入 `docs/2026-12-24-remaining-work-plan.md` 的 F 系列（只改文档，不启动实现）。
5. **测试风格对照**：评估 `nsgotest` 式用户级断言（press/type/find）与 yy 现有 golden/archtest 的分工，判断是否值得为 yy 桌面 UI 增加一套「无头按用户操作断言」的测试层。
