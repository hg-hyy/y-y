# alma 调研报告：Go + MyGo 的跨端 Agent Harness 与 herdr 图形客户端

- 日期：2026-12-25
- 调研对象：`https://github.com/yetone/alma` → 本地克隆 `D:\github\alma`（HEAD `ffd0e5582` = `0.4.3041`，2026-12-25 08:28 +0800；14,984 commits，4,020 tags；首提交 2025-08-18）
- yy 基线：`HEAD 031e4a7`（工作树有并行会话未提交改动，本报告只读核对，未触碰其文件；facts.md 的 `commit.head` 仍为 `a0fc645`）
- 证据等级：**实测**（本机命令/测试原始输出）、**代码审读**（file:line）、**文档**（README/CLAUDE.md/website 声明）、**推算**（估算）
- 说明：alma 仓库极大量数字来自作者文档与注释，未标「实测」的均不是本次复核。

## §0 结论（先看表）

| # | 问题 | 结论 | 证据等级 |
|---|---|---|---|
| 1 | alma 是什么 | yetone（MyGo 作者）的跨端 **AI agent harness + [herdr](https://herdr.dev) 图形客户端**：把 herdr 面板里的 Claude Code / Codex / pi / omp / Amp / OpenCode / Devin / Antigravity / Grok Build 变成可读可回复的对话；自身也有完整 agent（多 provider、52 个内置 skill、MCP、内置浏览器 + 浏览器扩展、记忆、语音、计算机使用），覆盖 macOS / Windows / Linux / iOS / Android / 浏览器 Web / Linux 服务器 | 文档 + 代码审读 |
| 2 | 与 yy 的关系 | **同一技术栈的「重装版」**：桌面与 yy 一样是 **Go + MyGo**（`desktop-native/`），但后端是 Node（`electron/` → `alma-server`）且正在用 Go 重写（`server-go/`，strangler）；yy 是同栈的单 Go 轻量实现 | 实测 + 代码审读 |
| 3 | 体量（实测） | 生产代码（Go/TS，不含 third_party）**1,384,739 行 / 4,501 文件**；测试 **683,318 行 / 4,477 文件**；另有 iOS 157,628 行 Swift、Android 141,165 行 Kotlin、vendored 修补版 MyGo 1,063 个 `.go`（`mygo.patch` 2.67 MB）、498 篇 postmortem、854 条路由清单 | 实测 |
| 4 | 后端架构 | `electron/` 仍是 TS 后端（Node sidecar，`server.ts` 单文件 47,274 行）；`server-go` 接管公开端口 23001，已按路由逐组迁到 Go，未迁的 HTTP/WS 反代给 Node；**854 路由（830 HTTP + 24 WS），755 条有黑盒契约测试覆盖（88%）** | 代码审读（`server-go/contract/ROUTES.md:5`）+ 实测计数 |
| 5 | 最值得 yy 借的三样 | ① **跨端线程状态账本**：9 条不可协商规则 + 参考规范 + 4 端实现 + CI fence（来自反复复发的 P0「消息消失」事故族）；② **黑盒契约测试 + 路由逐组接管 + 环境变量 kill switch** 的演进工程学；③ **498 篇 postmortem + 复现者署名** 的运维文化 | 代码审读 |
| 6 | 不建议照搬 | 双后端（Node + Go）并存、1.38M 行体量与 1,335 个生产文件挤在 `internal/app` 一个包、vendored 2.67 MB MyGo 补丁、向量库记忆（与 yy 的「全量原始记录 + 按需检索」评估结论方向相反，暂不立项）；`CLAUDE.md` 的「skill-first 不增内置工具」与官网约 48 个内置工具自相矛盾，`docs/plugin-system-design.md` 仍按已删除的 React UI 写，均属文档漂移 | 代码审读 + 文档 |
| 7 | 本机 Windows 实测 | Go 1.27.5：`go test ./internal/ledger` **ok 0.822 s**；`internal/app` 的 11 个 `TestMp*` / `TestSentMessageFloatsInOnce` / `TestArrivedMessageFloatsInOnce` / `TestSendKey` 全过（5.184 s）；`TestEntryMotionIsEarnedNotDrawn` **panic**——根因是测试扫源码找 `\n}\n`，而本机 `core.autocrlf=true` 检出为 CRLF（仓库无 `.gitattributes`），CI 只在 macOS（LF）跑 | 实测 + 代码审读 |

## §1 仓库速览

| 项 | 值 | 证据等级 |
|---|---|---|
| 仓库 / 版本 | `yetone/alma`，`package.json` name `alma` v`0.4.3041`，MIT | 实测 |
| 社区（GitHub API） | 1,129★、206 fork、8 open issues、2 watchers；`created_at` 2026-12-24T12:09:19Z、`pushed_at` 2026-12-25T00:29:09Z、size 405,679 KB、language Go、homepage alma.now | 实测（API） |
| 提交 / 标签 | 14,984 commits；4,020 tags（`v0.0.1` … `v0.4.3041`）；2026-12-24 08:00 之后 211 次提交——日均节奏极快 | 实测（git） |
| 发布 | `release.yml` 用 tag dispatch 到 `yetone/alma-releases` 构建四平台；GitHub 本仓 releases API 返回空；`CLAUDE.md:129-136` 要求「写完就发版」，并要求 `pnpm verify:release` 独立核对 4 份 feed、每个 URL 200 且字节一致、dmg 挂载、spctl 公证 | 文档 + 代码审读 + 实测（API 空） |
| 许可 | MIT；第三方许可见 `desktop-native/THIRD_PARTY_NOTICES.md`；有 `SECURITY.md` | 文档 |
| 顶层布局（体积） | `desktop-native` 68.5 MB、`server-go` 54.7 MB、`ios-native` 37.1、`android-native` 36.3、`electron` 21.4、`website` 7.4、`design-assets` 5.8、`postmortem` 5.0、`shared` 2.5、`public` 3.8 | 实测 |
| 构建要求 | Go 1.27.3（desktop-native go.mod）、Go 1.26.0（server-go go.mod）、Node 22+、pnpm 10.14；桌面 `cd desktop-native && go run .`；服务端 `pnpm build:server` | 文档 + 实测（go.mod） |
| 依赖（根） | `ai` ^7.0.30 + `@ai-sdk/*`（anthropic/openai/google/azure/deepseek/openrouter/openai-compatible）、`better-sqlite3` ^12.2、`drizzle-orm`、`express` ^5.1、`playwright`、`sqlite-vec`、`node-pty`、`discord.js`、`@larksuiteoapi/node-sdk`、`@modelcontextprotocol/sdk`、`acpx`、`@anthropic-ai/sandbox-runtime`、`@huggingface/transformers`、`sherpa-onnx-node`、`pptxgenjs`、`pdfjs-dist`、`mammoth`、`xlsx`、`jszip`、`weixin-agent-sdk` 等 | 代码审读 |
| 文档 | 根 `CLAUDE.md`（290 行规则书）+ `AGENTS.md`；`desktop-native/PARITY.md`（14 节 parity 清单）、`ALIGNMENT-BACKLOG.md`（111 KB，逐窗对照 Electron 参考的 diff%）、`PACKAGING.md`（46 KB）；`docs/` 10 篇设计；`website/docs-src` 104 篇（55 篇英文 + 中文镜像）；`shared/locales` en/ja/ru/zh 各 416–610 KB；`postmortem/` 498 篇 | 实测 |
| 测试资产 | `*_test.go`：desktop-native 1,515 / server-go 2,158（含 `contract/ct_*_test.go` 451）；`*.test.ts`/`*.etest.ts` 831（排除 node_modules/third_party）；CI 5 个 workflow，`tests.yml` 4 个 job（Unit / Native-runtime 在 macos-15，Desktop-native fences 在 macos-15，Android chat fences 在 ubuntu） | 实测 + 代码审读（`.github/workflows/tests.yml`） |
| 平台矩阵 | macOS / Windows / Linux 桌面；iOS 17+（Swift 6，v1.69）；Android minSdk 28 / targetSdk 36（v10.12, versionCode 667）；浏览器 Web（同一 MyGo 应用 `GOOS=js GOARCH=wasm`）；Linux 服务器版 + Docker（`ghcr.io/yetone/alma-server`） | 文档（website guide/server、installation）+ 代码审读（project.yml、build.gradle.kts） |

### 1.1 代码规模（实测，行数含空行）

| 区域 | 生产文件 | 生产行 | 测试文件 | 测试行 |
|---|---:|---:|---:|---:|
| `desktop-native`（Go，不含 third_party） | 1,645 | 424,791 | 1,515 | 210,903 |
| `server-go`（Go，不含 third_party） | 1,965 | 619,306 | 2,158 | 354,656 |
| `electron`（TS，不含 node_modules） | 852 | 331,661 | 780 | 115,051 |
| `shared`（TS） | 39 | 8,981 | 24 | 2,708 |
| **合计** | **4,501** | **1,384,739** | **4,477** | **683,318** |

另：`desktop-native/internal/app` 一个包内 **1,335 个生产 `.go` + 1,292 个测试 `.go`**；`server-go/internal` 有 214 个子包；`electron/server.ts` **47,274 行 / 2.59 MB**；`electron/` 根目录 754 个文件；`electron/tools` 211 个文件（38,955 行）；`electron/herdr` 216 文件（67,928 行）；`desktop-native/internal/herdr` 234 文件（48,445 行）；`server-go/PLAN.md` 1.79 MB。

## §2 架构拆解

### 2.1 三端一后端（同一产品，四套代码）

| 层 | 目录 | 职责 | 证据等级 |
|---|---|---|---|
| 桌面 App | `desktop-native/` | Go + MyGo（GPU 自绘）。`main.go:1-158`：单实例锁、托盘、主窗口（1200×800，`TitleBarHidden`）、`sidecar.StartWith(Attach:true)` 附着健康后端或启动 alma-server、再 `a.Connect(s.BaseURL)` 连 HTTP/WS（默认 23001）；`gd1` client-only 启动路径不启后端；`--self-test` 内建自检 | 代码审读 |
| 后端（现役） | `electron/` | `alma-server`：Express 5 + Better-SQLite3（WAL）+ Drizzle，54 张表（`database-schema.ts` 46 处 `sqliteTable(`）；Electron shell 已退役，以 `ALMA_HEADLESS=1` 作为 Node sidecar 运行（`CLAUDE.md:154-158`）；AI SDK、工具、herdr、通道、插件、语音、relay/push 全在这里 | 代码审读 |
| 后端（Go 移植中） | `server-go/` | `cmd/alma-server/main.go:1-15`：兼容 Node CLI 的 `serve/pair/unpair/status/chat/update/help/version`；**自己占公开端口**，已迁路由由 Go 服务，其余 HTTP+WS 反代到私有端口上的 Node 子进程；开关 `ALMA_NODE_SERVER` / `ALMA_NODE_BIN` / `ALMA_NODE_PORT` / `ALMA_GO_ROUTES=all\|off\|列表\|-排除`；共用同一 SQLite（WAL），Go 写后经 internal endpoint 让 Node 广播 | 代码审读 |
| Web UI | 同上（wasm） | 同一个 MyGo 应用编成 `GOOS=js GOARCH=wasm`（`main_js.go`、`pnpm build:web`、`cmd/almapack -web-only`），由 `alma-server` 托管；**React/Electron 渲染层已删除**，`CLAUDE.md:23-28` 明令不许加回 | 文档 + 代码审读 |
| 共享契约 | `shared/` | `lib/threadStateLedger.ts`（23 KB）+ 45 KB 测试为**线程消息对账唯一规范**；API 类型、locales、themes、relay E2E | 代码审读 |

### 2.2 server-go 的「strangler」移植工程学

- `server-go/PLAN.md:1-42`：目标（用户 2026-11-08）「先把最常用的库用 Go 重写，再铺开到全部」；布局含 `mockllm`（确定性假 LLM HTTP 服务）、`contract`（**黑盒**契约测试，build tag `contract`，只通过 HTTP/WS 对 `ALMA_CT_URL` 说话，同一套用例同时判 Node 和 Go）、`ai`（Vercel AI SDK 子集的 Go 移植，按 golden 对齐）、`cmd/alma-server`（Go 接管公开端口）。
- 迁移规则：**契约测试必须先在 Node 全绿**（发现 Node bug 用 `// NODE-BUG:` 记录行为而不是改期望）；一个路由组只有在契约测试对 Go 全绿后才迁；共享 SQLite WAL 时 Go 写必须让 Node 广播，客户端不能漏事件。
- 现状实测：`ROUTES.md:3-5` 生成自 `electron/**/*.ts`：**854 条路由（830 HTTP + 24 WS），755 条被契约测试声明覆盖（88%）**；`server-go/contract` 451 个 `ct_*_test.go`；覆盖低的组：`herdr` 83 条仅 31、`boards` 2 条 0、`lead` 1 条 0、`acp` 2 条 0（仍在迁）。
- `server-go/internal/server/server.go` 单文件 168 KB，另有 `noderoutes.json`（49 KB）记录哪些路由还给 Node；`PLAN.md` 末尾 G469–G471 显示移植遇到「为什么又回落 Node」时要求给出固定短语的 why（可观测的渐进迁移）——这是很成熟的迁移工程实践，但对 yy（单 Go、无历史包袱）**不适用**。

### 2.3 跨端一致性：线程状态账本 + 每消息身份

`CLAUDE.md:46-88` 把反复出现的 P0「流式消息消失直到刷新 / 新消息清掉上一轮」的 P0 事故族固化为**唯一规则书**（桌面 `internal/ledger/`、iOS `ThreadLedger.swift`、Android `ThreadLedger.kt` 与参考规范 `shared/lib/threadStateLedger.ts` 各自实现同一套）：

1. 禁止直接 `setCurrentThread(snapshot)`；服务端快照必须走 `reconcileSnapshot(prev, snapshot, requestedAt)`，`requestedAt` 在 fetch 开始**前**捕获；缓存来源对象只能走 `applyCacheMetadata()`，绝不触碰消息数组。
2. 快照删除消息必须有**证据**：id 已被 tombstone（`addTombstone`）或快照是消息最后一次 live write **之后**发起的服务端拉取；其余一律 merge-only。
3. 每次 live WebSocket 写入调用 `markLiveWrite(messageId)`；删除/回滚 `addTombstone(messageId)`。
4. 绝不从事件/快照单独覆盖 `activePathRef`，从对账后的消息列表推导。
5. VanishGuard 自愈并上报 `thread_messages_vanish_guard_triggered`，出现即视为新 P0，不许静默。
6. 改动必须保持 `shared/lib/threadStateLedger.test.ts` 绿并补场景。
7. 广播事件不得语义过载：「重置/同步」必须带 `reason:'reset'`，完成类副作用以 `reason !== 'reset'` 为门（PM-012）。
8. 路由入口缓存不是可提交历史：进线程后的正常历史必须等入口栅栏之后发起的拉取；`prev=null` 会绕过 live 账本复活半截消息数组。
9. 路径替换必须原子：截断 + 替换行 + activePath 追加在同一 SQLite 事务里（`beginReplaceAtSlot()` 不落盘）。

`CLAUDE.md:90-110` 再补**每消息 UI 身份**：行 key / 动画 / 高度测量 / 展开 / 滚动锚点一律用发送身份（`ledger.SendKey(m)` = `metadata.optimisticId` 否则 id），绝不用原始 message id；入场动画只能由事件（本端发送、live `message_added`）赚取，不能绘制时推断；守卫测试 `sent_float_once_test.go`、iOS `RowKeysTests.swift`、Android `RowKeysTest.kt` 必须保持绿，并设了 CI「Desktop-native fences / Android chat fences」job——`tests.yml` 注释直言这个 workflow 的存在就是为了让这类回归「不可能悄悄进 main」。

### 2.4 功能面盘点（代码审读为主）

| 面 | 内容 | 证据 |
|---|---|---|
| herdr 图形客户端 | 连接本机 herdr socket（`HERDR_SOCKET_PATH`/`<config>/herdr/...`），把每个 Claude Code / Codex / pi 等面板变成对话；website 文档称支持 macOS/Windows/Linux/iPhone/Android；服务端 `herdr` 路由 83 条；Agent 列表见 `docs/lead.md:6-8`（Claude Code、Codex、pi、omp、Amp、OpenCode、Devin、Antigravity、Grok Build） | 文档 + 代码审读 |
| 多 Agent 编排 | `docs/lead.md`：Lead 是指挥型对话，把任务拆给线程（Alma 聊天或本机/远程 herdr 里的编码 agent）；`docs/legion.md`：常备「小队」（callsign/role/agent/model/computer、formation、orders、objectives，operation 由 Lead 指挥）；`docs/swarm.md`：多编码 agent 通过共享 board 做同一任务，对齐 Antigravity CLI 的 `/swarm`；`docs/board.md`：4 列看板，卡片在各自 herdr 对话里跑并由 `alma board` 驱动；`docs/team-workspace-design.md`：团队主机（草稿不出本机，提交才共享），实现见 `team`/`teamhost` 包 | 文档 + 代码审读 |
| IM 通道 | Telegram / Discord / 飞书 / 微信 / 钉钉 / Email + bots；`electron/channels/telegram-bot.ts` 195,685 B、`discord-bridge.ts` 129,134 B、`feishu-bridge.ts` 74,227 B、`weixin-bridge.ts` 61,556 B、`email-manager.ts` 25,755 B；server-go 对应 `telegrambridge`(32 文件)/`discordbridge`(17)/`feishubridge`(15)/`weixinbridge`(10)/`dingtalk`/`email`/`bots`；定时任务结果可投递到通道 | 代码审读 + 文档（website features/team、scheduled-tasks） |
| Skills | **52 个内置 skill 目录**（`electron/skills/bundled/`：browser、computer-use、herdr、lead、legion、board、team、scheduler、memory-management、presentations、image-gen、music-gen、travel、twitter-cli、xiaohongshu-cli…）；渐进式披露（元数据→SKILL.md→资源）；`skillsManager.ts` 53,121 B 支持个人/项目/agentPlugins 目录、bundled 状态、offer/subagent 分池、手动 skill | 实测（目录计数）+ 代码审读 |
| 记忆 | `electron/memory-service.ts` 70,206 B：SQLite + **sqlite-vec** 向量表、OpenAI/Google/本地嵌入、维度变更重建、LLM 去重（`addMemoryWithLLMDedup`）、线程/活动记忆；`memory-sleep-service.ts` 45,919 B 做睡眠期整合；server-go `internal/memories` 20 个生产文件（`sleep.go` 46,938 B、`extract.go` 32,986 B、`search.go` 17,954 B） | 代码审读 |
| 浏览器（两条线） | ① 内置 IAB：`iabManager.ts` 157,096 B、`iab-rtc-bridge.ts` 50,733 B，11 个 `Browser*` 工具；② **Chrome Relay**：`chromeRelayManager.ts` 91,614 B + 11 个扩展文件（`electron/chrome-extension/`），12 个 `ChromeRelay*` 工具，用**用户自己的浏览器登录态**，每个对话独立标签页组（名为 Alma），返回回执（匹配元素/跳转/新标签） | 代码审读 + 文档（website zh features/chrome-relay、tools） |
| Computer Use | macOS：`computer-use/src` 31 个 Swift 文件（`Daemon.swift` 108,750 B、`AXBridge.swift` 58,468 B、`MCPServer.swift` 49,993 B、`EventDispatch.swift` 54,115 B、`Capture.swift` 38,302 B）走 MCP + AX；服务端 30 条 `computer-use` 路由含审批/动作日志/app 状态；Windows/Linux 侧 `server-go/internal/computeruse` 有驱动与通道 | 实测（文件）+ 代码审读 |
| 屏幕与手机 | `server-go/internal/screenlive`（`session.go` 30,337 B、`control.go` 29,272 B、`rtc.go` 19,142 B、`phone.go` 14,099 B）：WebRTC 把电脑屏幕（含「手机形状」显示）直播给手机并可操作；`desktop-native/internal/herdr` 大量 `z4_rtc*`/`sl_vdisplay*` 文件对应 | 代码审读 |
| 模型 / Provider | 根依赖 Vercel AI SDK 7 + 多家 `@ai-sdk/*`；另有 `copilot-sdk` 25 文件、`claude-subscription-service.ts` 53,936 B（Claude 订阅 OAuth）、`acp-session-manager.ts` 91,717 B + `acpx`（ACP 外部 agent 作为后端）、插件 provider；server-go `internal/providers` 35 个生产文件 | 代码审读 |
| 内容与生成式 UI | Artifacts 预览（HTML/React/SVG/Mermaid/Markdown）；`pieChart`/`barChart`/`widgetRenderer`/`widgetReadme` 4 个图表/组件工具；`presentations`（36 文件，pptxgenjs + 渲染器）；Prompt Apps、Prompts、主题编辑器、实时翻译（`livetranslate`） | 文档 + 代码审读 |
| 语音 | Whisper（`@fugood/whisper.node`、`@fugood/node-whisper-darwin-arm64`）、`sherpa-onnx-node`、`electron/speech` 28 文件、`electron/tts` 20 文件、`dictation` 路由、`lib/livetranslate` | 代码审读 |
| 远程 / 手机 | `mobile-relay-client.ts` 53,459 B；`relay-server/` 只钉版本与 Cloudflare 配置，实际中继是独立仓 `yetone/alma-relay`（`relay-server/README.md`：E2E 加密、社区账号门 `RELAY_TOKEN_SECRET`、APNs/FCM/TURN、多区域 `LOCATION_HINT=auto`、流窗口 16 MiB）；手机配对二维码；iOS（379 生产 Swift / 157,628 行，v1.69）/ Android（377 生产 Kotlin / 141,165 行，v10.12 (667)）为完整原生 App（Alma/Agents/Boards/Lead/Legion/Chat/Artifacts/Relay…） | 实测（行数）+ 文档 + 代码审读 |
| CLI / 服务器版 | `electron/headless/cli.ts`：`serve` 默认，`pair/unpair/status/chat/update/help/version` 等；`bin/alma` 835,756 B Node 脚本；Docker/`alma-server` 包内置 Node、原生模块、bun、uv | 代码审读 + 文档 |
| 插件 | `electron/plugins` 25 文件（`pluginManager.ts` 65,576 B、`context.ts` 89,132 B、`hooks.ts` 19,380 B、`providerRegistry.ts` 18,182 B、`panelManager.ts`、`statusBarManager`）：manifest 权限、hooks、面板、provider、主题、zip 安装、5 s dispose 超时 | 代码审读 |

### 2.5 工程与质量文化

| 机制 | 内容 | 证据等级 |
|---|---|---|
| Postmortem 库 | 498 篇（编号到 491，但 **10 个编号重复**：011×3、012/037/065/135/140/214/411/467×2）；有 `postmortem-check.yml`/`postmortem-generate.yml`；`CLAUDE.md:37-44` 要求先搜 postmortem；修复提交按 `(Discord: …)/(X: @…)/(GitHub: alma-releases#N)` 署名复现者（`CLAUDE.md:138-150`） | 实测（文件/重号）+ 代码审读 |
| 版本节奏 | 4,020 tags / 14,984 commits；`CLAUDE.md:129-131`：「写完就发版，不要等确认」「改完一处就提交、合进 main、发版、核对线上，一口气走完」 | 实测 + 文档 |
| 独立发布核对 | 不信任 CI 绿灯：四份 feed 版本一致、每个 URL 200 且字节一致、dmg 可挂载、`spctl` 公证 | 文档（`CLAUDE.md:136`） |
| UI 像素对照 | `ALIGNMENT-BACKLOG.md` 111 KB 逐窗记录与 Electron 参考截图的 diff%（如 Gallery 0.04–0.36%、Browser panel 0.7%、Share 2.6–2.7%），并注明哪些只是 eye-checked、真实窗口从未在测试里打开 | 代码审读 |
| MyGo 深度绑定/修补 | `desktop-native/go.mod`：`github.com/egoist/mygo v0.7.4` + `replace => ./third_party/mygo`（注释「Patched for Electron-exact list layout」）；vendored 1,063 个 `.go`；`third_party/mygo.patch` 2,667,563 B（含 audio/voice、nsis、winsign、darwin capture 等） | 实测 + 代码审读 |
| 测试策略 | 单元/原生运行时/两端「回归 fence」在 GitHub CI；`tests.yml` 注释说明 **desktop 与 Android 全量套件在作者的测试 Mac 上跑**；server-go 契约套件靠 `scripts/contract.sh node\|go` 在 mac 上跑 | 代码审读 |
| 文档漂移（发现） | ① `CLAUDE.md:33-35`「skill-first，绝不新增内置工具」vs 官网 `features/tools.md` 列出约 48 个内置工具（文件 5 + Shell 3 + 网络 2 + 代理 7 + 图表 4 + Browser 11 + ChromeRelay 12 + Presentation 4+）；② `docs/plugin-system-design.md` 35 KB 仍描述 React 组件插件，而 React 渲染层已删（`CLAUDE.md:7-15`） | 文档 + 代码审读 |

## §3 本机 Windows 实测（2026-12-25）

环境：Windows 10 zh-CN x64，Go 1.27.5 windows/amd64；克隆 `D:\github\alma`（`core.autocrlf=true`，无 `.gitattributes`）；只读运行，未改仓库文件（`go test` 曾令 `desktop-native/go.mod` 把 `pion/sdp/v3` 从 indirect 挪到 direct，已 `git checkout --` 还原，`git status` 空）。

| 测试 | 命令 | 结果 | 证据等级 |
|---|---|---|---|
| 线程账本包 | `cd desktop-native; go test ./internal/ledger -count=1` | **ok 0.822 s**（含首次模块下载共 57.8 s） | 实测 |
| 桌面回归 fence（除源码扫描那条） | `go test ./internal/app -run 'TestMp\|TestSentMessageFloatsInOnce\|TestArrivedMessageFloatsInOnce\|TestSendKey' -count=1 -v` | **11 个测试 + 5 个子测试全部 PASS**，5.184 s | 实测 |
| 入场动效 fence | 同上，加 `TestEntryMotionIsEarnedNotDrawn` | **FAIL：panic slice bounds out of range [5284:5283]**（`sent_float_once_test.go:206`） | 实测 |
| 根因定位 | 读 `sent_float_once_test.go:198-212` + 检查字节 | 该测试读取 `mp_messages.go` 源码后用 `strings.Index(src[i:], "\n}\n")` 找函数结尾；本机检出为 **CRLF**（前 4,000 字符内 108 个 `\r\n`），`\n}\n` 找不到返回 -1 → 切片越界；CI 该 job 在 macos-15（LF）跑，故上游绿 | 实测 + 代码审读 |
| 未做 | 未 `pnpm install`/`vitest`；未跑 server-go 与 contract 套件；未构建/启动桌面 App 或 Web WASM；未跑 iOS/Android 构建；未接真实 herdr/通道/relay | 未验证 |

**结论**：alma 的核心回归资产在 Windows 上**部分可执行**（账本包与行为 fence 全过）；唯一失败是测试自身对行结束符的硬编码，属「源码字符串扫描式测试」的跨平台脆弱性，与 yy 审查中「安全测试避免源码字符串匹配」的教训同源。仓库体量与依赖规模不适合在本机全量跑。

## §4 yy 现状 × alma 对照

yy 数字来自 `docs/generated/facts.md`（工作树刷新于 `a0fc645`：生产 477 文件 / 91,701 行、测试 351 文件 / 76,011 行、46 包、工具全开 50 个、1,570 个 Test 函数）；yy 能力来自 `README.md` 与 `internal/` 包清单。

| # | 能力面 | alma（HEAD `ffd0e5582`） | yy（HEAD `031e4a7`） | 判定 / 差距 |
|---|---|---|---|---|
| 1 | 平台与客户端 | macOS/Windows/Linux 桌面 + iOS + Android + 浏览器 Web(WASM) + Linux 服务器/Docker | Windows 桌面 + Android 遥控端（Go+MyGo，经 `build-mobile.cmd`）+ `yy -p` headless + `yyrelay` | **大差距**：yy 无 macOS/Linux 客户端、无 iOS、无 Web UI、无服务器版 |
| 2 | UI 栈 | MyGo v0.7.4，vendored 并打了 2.67 MB 补丁；同一 UI 编 WASM | MyGo v1.0.0-beta.13 上游伪版本，未 fork；`mobile/` 用 MyGo Android | yy 依赖更新更干净；alma 证明 MyGo 可同码出 Web 端（yy 若要 Web UI 有现成路径） |
| 3 | 后端形态 | Node TS sidecar + Go strangler（854 路由，88% 契约覆盖，双写共享 SQLite） | 单 Go 二进制（`cmd/yy`）+ Microsoft Agent Framework for Go | yy 更简单；alma 的双栈是历史包袱，**不照搬**；可借「同一套黑盒契约测试同时判新旧实现」的思路 |
| 4 | 外部编码 Agent 接入 | herdr 图形客户端：9 种 agent（Claude Code/Codex/pi/omp/Amp/OpenCode/Devin/Antigravity/Grok Build），herdr 路由 83 条，两端 herdr 代码约 11.6 万行 | 无（yy 只有自带 agent；`research`/`fanout` 是只读子代理） | **P1 大缺口**：可用 ACP/CLI 路线评估，不必做完整终端复用器 |
| 5 | 多 Agent 编排 | lead（指挥对话）/ legion（常备小队）/ swarm（多 agent 共板）/ board（看板卡→herdr 对话）/ team（团队主机） | `internal/orchestrator`（任务契约/DAG/状态机）+ 只读 `research`/`fanout` + worktree 任务；无写态并行小队、无看板、无指挥/团队 | yy 已有编排基础，缺「面向人的指挥面」与写态 squad；alma 文档先例（`docs/lead.md` 等）可直接当设计参照 |
| 6 | IM 通道与团队 | Telegram/Discord/飞书/微信/钉钉/Email + bots + 团队主机（邀请链接、默认端口 23111、中继可达） | 无 IM 通道；远程入口只有 Android 遥控 App | **P1 缺口**：yy 有定时任务与远程协议，接 1–2 个 IM 是最小闭环 |
| 7 | Skills | 52 个内置 skill（多文件/脚本/playbook），个人/项目/agentPlugins 目录，hub/search、offer/subagent 分池、状态持久化 | Skills provider（`load_skill`/`read_skill_resource`/`run_skill_script`）+ `skill_install`（仅单文件 SKILL.md）+ 自定义命令 | 差距在**内置目录 + 多文件 bundle 安装 + 搜索/分发**；yy 的 `skill_install` 装不了多文件包（已在 Horizon 调研记录） |
| 8 | 记忆 | sqlite-vec 向量 + 嵌入（OpenAI/Google/本地）+ LLM 去重 + 睡眠整合（`memory-sleep-service.ts`）+ 活动记忆 | `~/.yy/memories/` Markdown 索引 + worklog + `search_chats` 全词 AND；`docs/2026-12-24-memory-retrieval-evaluation.md` 明确当前不建向量库 | **路线不同**：不照搬向量库；alma 的「睡眠整合/去重」可列为未来触发项（yy 已有触发阈值） |
| 9 | 浏览器 | 内置 IAB（11 工具）+ **Chrome Relay**（12 工具，扩展 + 用户登录态 + 每对话独立标签页组 + 回执） | WebView2 右面板 6 工具（`browser_*`）+ `fetch_url`/`web_search` | 差距在**用户浏览器登录态/扩展/标签组隔离**；yy 可评估「扩展 relay」vs「外部 browser CLI/MCP」两条路线，先出方案 |
| 10 | 桌面 Computer Use | macOS Swift AX daemon + MCP（31 文件）+ 30 条路由 + 应用级审批/动作日志/AppShot；Windows/Linux 有 Go 驱动骨架 | Windows 9 工具（整屏/窗口/鼠标键盘/UIA/剪贴板/进程）+ 每次审批不可记住 + `Ctrl+Alt+Esc` 急停 + OS 沙箱 | yy 在 **Windows 安全治理**（能力位审批 + 12 类红线（112 条用例） + 路径规则 + diff 预览）更强；alma 的**应用级授权/动作回执/playbook** 可对照补 |
| 11 | 远程 / 手机 | E2E 中继（默认开启）、社区账号门、二维码配对、APNs/FCM 推送、TURN、WebRTC 屏幕直播到手机；iOS/Android 为完整原生客户端 | 6 位配对码 + 自签 TLS + 证书指纹钉扎 + 自托管中继 / Tailscale / Cloudflare Tunnel；Android 端可看会话/流式/工具步骤/审批/`ask_user`/截图 | yy **更可自托管**（Tailscale/CF 零公网方案是 alma 文档没有的）；差距：无 iOS、无系统推送、无屏幕直播、手机端不渲染 Markdown |
| 12 | Provider / 模型协议 | AI SDK（OpenAI/Anthropic/Google/Azure/DeepSeek/OpenRouter/兼容）+ Copilot SDK + Claude 订阅 OAuth + ACP 外部 agent + 插件 provider | 任意 OpenAI 兼容端点 + 7 个服务商预设 + 测试连接 + agent-framework-go | yy 缺**非 OpenAI 协议**与**外部 agent 作为 provider**（ACP）；与 `_archive/not-doing/provider-breadth-evaluation.md` 的结论一致 |
| 13 | 内容 / 生成式 UI | Artifacts（HTML/React/SVG/Mermaid/MD）、4 个图表/组件工具、presentations（pptxgenjs）、Prompt Apps、Prompts | Artifacts 页签（HTML/SVG，`yyart://` + Untrusted WebView + CSP）、文件卡片、编辑器、Changes | 差距：图表/widget 工具、演示文稿、Prompt Apps；yy 的 Artifacts 安全边界更明确 |
| 14 | 语音 | Whisper STT（本地/云）、sherpa/mlx TTS、听写、实时翻译 | 语音输入（`voice.go`，OpenAI 兼容 `stt.baseURL`，默认 `whisper-1`） | yy 缺本地 STT、TTS、实时翻译；非优先 |
| 15 | 定时任务 | croner：一次性/间隔/Cron（本地时区），结果可回原对话或发通道，运行记录在设置 | `/schedule add every\|daily` + 签名 `schedules.json` + 仅 yy 运行时触发 | alma 更完整（cron 表达式、通道投递、运行历史）；差距中等 |
| 16 | 工程护栏 | 线程账本 9 条 + send-key 3 条 + 4 端实现 + CI fence；451 份黑盒契约测试；498 篇 postmortem；发布后独立核对 | 审批/红线/沙箱/审计/文件历史/撤销（安全强项）+ `internal/archtest` 文档与预算门禁 + golden eval + 1,570 Test 函数 | 各有所长：yy 的安全与门禁更系统；alma 的「P0 事故族 → 规则书 + 源码/行为 fence + CI job」和「postmortem 库」可直接学 |
| 17 | 国际化 | en/ja/ru/zh（416–610 KB/份） | zh / en | 小差距，非优先 |

## §5 可借项与不借项

### P0（建议先做，成本低、有直接事故对照）

1. **把「线程状态账本」写成 yy 自己的规则文档 + 行为 fence**：yy 已有桌面端与手机遥控端（`internal/remoteclient`/`internal/relay*`/`mobile/`）两套消息视图，与 alma 四端同构；先审计远程合并路径是否存在「快照覆盖 live 消息」「无证据删除」「路径替换非原子」三类问题，再补规则书与回归测试（参考 `shared/lib/threadStateLedger.ts` 的 requestedAt/tombstone/liveWrite 三件套）。*不改功能，先立规则与测试。*
2. **`skill_install` 支持多文件 bundle + 内置精选 skill 目录**：alma 的 `electron/skills/bundled/` 证明「SKILL.md + scripts/ + references/ + playbooks/」是标准形态；yy 目前只能装单文件 SKILL.md，Horizon 调研已记录该缺口。改动面在 `internal/skills` 与工具审批面，需同步 archtest 预算/facts。

### P1（需先评估方案，再决定是否写码）

3. **外部编码 agent 接入（ACP 路线）**：alma 用 `acp-session-manager.ts` + `acpx` + `@mcpc-tech/acp-ai-provider` 把外部 agent 接入，用 herdr 做终端侧展示；yy 可先评估「ACP 客户端」而非重做 herdr，产出方案对比（协议支持、审批映射、会话恢复、Windows 兼容）。
4. **用户浏览器（Chrome Relay 路线）**：alma 的扩展 + 标签页组隔离 + 回执机制解决「WebView2 没登录态、拿不到用户网站」的硬伤；yy 已有 `internal/webclient`/WebView2 6 工具，可对比「扩展 relay」与「外部 browser CLI/MCP」成本后二选一。
5. **IM 通道最小闭环（Telegram 或飞书其一）**：alma 的 telegram/discord/feishu/weixin 桥接与「定时任务结果投递到通道」可直接作需求清单；yy 已有 `/schedule` 与远程协议可复用。

### P2（有余力再看）

6. 生成式 UI 工具（chart/widget）与演示文稿工具；记忆「睡眠整合」；团队主机；i18n 扩语言。

### 不借（明确不做）

- **双后端 Node + Go strangler**：yy 无 Electron 历史包袱，单 Go 更简单；只借「契约测试先绿 + 路由级接管 + kill switch」的方法论。
- **1.38M 行体量 / `internal/app` 单包 1,335 个生产文件 / `server.ts` 4.7 万行**：维护成本反例。
- **vendored MyGo fork（2.67 MB 补丁）**：yy 已用上游更新的 v1.0.0-beta.13，不要反向 fork。
- **向量库记忆**：与 yy 的 `memory-retrieval-evaluation` 结论冲突（当前 47 会话 / 2.83 MB 远低于触发阈值）。
- **52 个内置 skill 全量照搬**：按 yy 场景挑 5–10 个（browser / web-fetch / web-search / scheduler / daily-report / plan-mode 类）改写为 yy 习惯。

## §6 未验证项

1. 未 `pnpm install`，831 个 vitest/etest 测试文件是否全绿未知（`tests.yml` 只在 macOS 跑）。
2. 未跑 `server-go` 全量测试与 451 份契约套件（仅读 `ROUTES.md`/`PLAN.md` 与计数）。
3. 未构建/运行 alma 桌面 App、Web WASM 或 Linux 服务器版；`--self-test` 未跑。
4. 未查 `yetone/alma-releases` 的资产；本仓 releases API 返回空。
5. 未跑 iOS/Android 构建与测试（无 Xcode/Gradle 环境）。
6. 未运行 herdr、computer-use、channels、relay E2E（需要 macOS、herdr 安装与外部凭据）。
7. GitHub API `created_at=2026-12-24T12:09:19Z` 与 14,984 条历史提交的关系未核实（推测仓库此前未公开或重建，未证实）。
8. `ALIGNMENT-BACKLOG.md` 中的 diff 百分比、`PACKAGING.md` 的 Verified 记录均未复核。

## §7 下一步（编号选一个，可连续做）

1. 审计 yy 远程接管/手机端的消息合并路径（`internal/remoteclient`、远程会话投影），对照 alma 线程账本 9 条规则输出差距清单。
2. 产出 yy 版「线程状态账本」规则文档 + 回归 fence 测试设计（不改生产代码先评审）。
3. 出 `skill_install` 多文件 bundle 改造方案（目录结构、审批面、配额、archtest/facts 影响）。
4. 出「ACP 外部编码 agent 接入」可行性评估（对照 alma 的 acp-session-manager，给最小闭环与风险）。
5. 出「浏览器登录态」与「IM 通道」二选一的 P1 方案对比（扩展 relay vs 外部 browser CLI；Telegram vs 飞书）。
