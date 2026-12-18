# Pi 深度调研报告

- 对象：`D:\github\agents\pi`（`https://github.com/earendil-works/pi`）
- 拉取基线：`b09d0d907`（2026-12-08）→ **`cac6cedd1`（2026-12-17）**
- 版本：`pi-coding-agent@1.10.0`（release v1.10.0，2026-12-11）
- 仓库基线：14,604 提交 / 343 位作者 / 341 个 tag / 首提交 2025-08-09 / MIT
- 证据分级：**【实测】** 本机跑出来的；**【源码】** 读到的代码与文档；**【自述】** 项目自己的说法；**【推断】** 按结构推演

---

## 0. 结论摘要

**一句话：Pi 不是"一个 coding agent"，而是"一套 agent 零件箱 + 一个极端克制的默认壳"，外面套着一个正在成形的 agent 操作系统（Pi Roam / p4）。**

七条关键判断：

1. **核心极小**：默认只有 4 个工具（read/write/edit/bash），CLI 全量 8 个；系统提示自述为同类最短之一。**扩展系统才是产品**（可注册工具、命令、快捷键、provider、MCP server、TUI 渲染器）。
2. **真正的技术差异点是 `codemode`**：模型写 JavaScript，在 QuickJS(WASM) 沙箱里调用工具，**嵌套工具调用不进 LLM 上下文，只有脚本输出回模型**。这是对"MCP 工具声明污染上下文"的正面回答。
3. **会话是树，不是线性历史**：JSONL + `id/parentId`，可 branch/fork/clone；切换分支自动做 branch summary；压缩在 `contextTokens > contextWindow - 16384` 时触发。
4. **存在两个世代**：`apps/p2` 是自述"即将消失的 prototype"；`apps/p4`（Pi Roam）才是目标形态——**一人一台 Pi 服务器 + 每会话一个 worker 进程 + React 页面 + 原生壳（Swift / WinUI3）**，37 个内置插件。
5. **安全观是"不设权限系统，改用容器/VM"**：README 与 `docs/security.md` 明说没有文件/进程/网络/凭据的权限系统；project trust 只控制"启动时是否加载项目里的可执行扩展"，**明确声明不是边界**。
6. **工程强度罕见**：30 天 6,556 个提交、90 天 8,214 个、14,110 个测试文件、341 个 tag；`AGENTS.md` 本身就是写给 agent 的编码规范（禁 `any`、禁 `in` 判别联合、禁序列化比较、成本守卫、GC 测试）。
7. **生态位已被验证**：**OpenClaw（396,330★）跑在 Pi 之上**；Pi 自身 127,441★（2026-12-17 实测）。

---

## 1. 定位：Pi 在生态里的真实位置

### 1.1 三层身份

| 层 | 名字 | 是什么 | 证据 |
|---|---|---|---|
| 库 | `pi-ai`、`pi-agent-core`、`pi-durable`、`chord`、`pi-tui`、`pi-mcp`、`pi-codemode`、`pi-env`、`pi-schema`、`pi-telemetry` | 可独立发布、可被外部产品依赖的零件 | 【源码】12 个 `packages/*`，各自独立 `package.json` |
| 应用 | `pi` CLI（`packages/coding-agent`） | 交互 / print / json / rpc / SDK 五种接口的 coding agent | 【源码】`docs/how-pi-works.md` |
| 平台 | `apps/p4` = Pi Roam | 每人在自己机器上跑一台 Pi 服务器，浏览器/桌面/手机共用；一切都是插件 | 【自述】`apps/p4/docs/pi-roam.md:1-12` |

### 1.2 与 OpenClaw 的关系（重要）

- README 直接把 OpenClaw 列为 "real-world integration"。
- Armin Ronacher 2026-01-31 博文标题即《Pi: The Minimal Agent Within OpenClaw》：**OpenClaw 的底层是一个叫 Pi 的小 coding agent**。
- 实测星数：OpenClaw **396,330★**、Pi **127,441★**。

**含义**：评价 Pi 不能只看它自己的 CLI 体验，它的真实影响力来自"被别的 agent 当运行时用"。

---

## 2. 规模画像

### 2.1 代码量（本机统计，排除 node_modules/dist/target/.git）

| 范围 | 文件 | 生产行数 |
|---|---:|---:|
| `apps/p4` | 2,050 | **328,442** |
| `apps/p2`（prototype） | 800 | 153,571 |
| `packages/coding-agent` | 479 | **132,274** |
| `packages/chord` | 482 | **130,008** |
| `packages/evals` | 79 | **126,094** |
| `packages/durable` | 133 | 47,046 |
| `packages/ai` | 343 | 36,689 |
| `packages/env` | 87 | 24,035（含 Rust 18,130） |
| `packages/tui` | 69 | 21,688 |
| `apps/p4-windows`（C#） | 165 | 19,130 |
| `apps/p4-mac`（Swift） | 154 | 16,827 |
| `packages/mcp` | 39 | 5,809 |
| `packages/schema` | 49 | 4,691 |
| `packages/codemode` | 29 | 4,566 |
| `packages/agent` | 13 | 3,520 |

按语言：TypeScript 6,682 文件 / 1,336,842 行；TSX 863 / 152,752；Rust 54 / 18,130；Swift 198 文件；C# 85 文件。

### 2.2 活跃度

| 指标 | 值 |
|---|---|
| 提交总数 | 14,604 |
| 近 30 天提交 | **6,556**（≈218/天） |
| 近 90 天提交 | 8,214 |
| 作者数 | 343（Mario Zechner 9,761；Armin Ronacher 1,597；Christian Klotz 791） |
| tag 数 | 341（16 个月） |
| 测试文件 | 14,110（`*.test.ts/tsx`） |
| 许可 | MIT |

> 【推断】30 天 6.5k 提交 / 343 作者，配合 `AGENTS.md` 的"给 agent 的规范"与 p4 文档里的"Tokens are bytes / 3.5"阅读预算，可判断这套仓库本身是**高度 agent 自举开发**的。

---

## 3. 架构分层

```
apps/                     p2（prototype，待废）   p4（Pi Roam）   p2-mac  p4-mac(Swift)  p4-windows(WinUI3)
                              │                      │
                              └──────┬───────────────┘
                                     ▼
packages/coding-agent      CLI：交互/print/json/rpc/SDK，会话管理、压缩、扩展宿主、MCP、codemode 工具
                                     ▼
packages/agent             agent-loop（steering / follow-up / tool loadout / 并行工具）
                                     ▼
packages/ai                44 个 provider 目录、OAuth、虚拟模型、classifier/image 模型、成本与缓存
                                     ▼
packages/schema  ──►  packages/durable（持久化会话/任务/子 agent/任务图，SQLite 或 JSONL）
                                     ▼
packages/chord             对象运行时：contract / facet / 引用 / principal / document / 事务 / 插件热替换 / HTTP / workers
                                     ▼
packages/env（Rust+TS）     远程执行：SSH 或 Radius relay、PTY/ConPTY、kept terminal、搜索/watch、HTTP 代理（含 CA）
packages/mcp                MCP 客户端/服务端（stdio + HTTP，含 OAuth）
packages/codemode           QuickJS-WASM 沙箱，模型写的 JS 编排工具与 classify/image 模型
packages/tui                差分渲染 TUI + 原生剪贴板（win32/darwin/linux 的 .node 预编译）
packages/telemetry          厂商中立的遥测契约与一致性测试
```

**依赖单向**：`coding-agent → agent → ai`；`p4 → chord + durable + coding-agent 的零件`。`chord` 与 `durable` 是**通用底座**，不依赖 agent。

---

## 4. 核心机制逐个拆

### 4.1 Agent loop：三种"打断"与一种"声明"

`packages/agent/src/agent-loop.ts` 的 `runLoop`（:172）把 agent 跑成双层循环：内层 `hasMoreToolCalls || pendingMessages.length > 0`，外层在 agent 本该停止时检查 follow-up。

三种外部输入被严格区分：

| 输入 | 时机 | 实现 |
|---|---|---|
| **steering** | 当前 assistant turn 之后、下一轮之前 | `getSteeringMessages()`，每轮轮询；准备阶段（如压缩）耗时长时再补一次轮询 |
| **follow-up** | agent 已完成所有待办、即将停止时 | `getFollowUpMessages()`，进入外层循环继续 |
| **abort** | 立即停止，排队消息退回编辑器 | `AbortSignal` + `finishTurn` |

三个值得单独记的设计：

1. **工具装载声明（tool loadout）**：`context.tools` 是"运行时能执行什么"，transcript 里的 system message 才是"模型以为能调用什么"。每轮请求前 `declareToolChanges`（:342）把差值写成 `toolsAdded/toolsRemoved`，并替换未提交的 pending system message——**重放一定收敛到运行时真实工具集**。这是"中途换工具而不破坏缓存、不误导模型"的正解。
2. **截断即失败**：`stopReason === "length"` 时该消息里所有 tool call 一律失败（`:488` `failToolCallsFromTruncatedMessage`），**绝不执行参数被截断的调用**。
3. **并行是默认**：`executeToolCalls`（:518）先看是否有工具声明 `executionMode: "sequential"`，没有就并行（:592）。

### 4.2 会话：JSONL 树 + 压缩 + 分支摘要

- 存储：`~/.pi/agent/sessions/--<path>--/<timestamp>_<session-id>.jsonl`，每行一个 entry，`id/parentId` 构成树（v2）；v3 把 `hookMessage` 改名 `custom` 以统一扩展消息。
- 当前 entry 指向活动分支，**模型上下文由活动分支重建**；原始 entry 永远保留，压缩只插入一条 summary entry。
- 两种摘要：**compaction**（自动/`/compact`）与 **branch summarization**（`/tree` 切换分支时）。
- 压缩阈值 `contextTokens > contextWindow - reserveTokens`，默认 `reserveTokens = 16384`。
- 压缩发生在 `prepareNextTurn`——"工具结果已追加、下一次 assistant 响应之前"，而不是等 API 报溢出；API 溢出仍保留一次"压缩并重试"的回收。

> 与 FreeHand 对照：FreeHand 把"上下文所有权"交给模型（可编辑 transcript.json），Pi 把"历史结构"交给树、把"压缩策略"交给框架。两者都在处理同一个问题——**长任务里上下文是可变状态**。

### 4.3 Provider 层：44 个目录、虚拟模型、非 LLM 模型

- **44 个 provider 带模型目录**（`*.models.ts`）：OpenAI、Anthropic、Google、Vertex、Bedrock、Azure、Mistral、Groq、Cerebras、Fireworks、Baseten、OpenRouter、Vercel AI Gateway、Cloudflare（Workers AI / AI Gateway）、HuggingFace、NVIDIA、Together、DeepSeek、xAI、Meta、MiniMax（含 CN）、Moonshot（含 CN）、Z.ai（含 coding-cn）、Xiaomi（4 个区）、Qwen Token Plan（4 个变体）、Kimi Coding、OpenCode（含 go）、GitHub Copilot、OpenAI Codex、Radius（自有网关）、Typesafe、Ant Ling 等。
- **12 组 OAuth**：Anthropic、ChatGPT、Codex、Copilot、Google AI Ultra、Kimi、xAI、OpenRouter、Radius、Meta 等，含 device-code 与回调服务器两种流程。
- **虚拟模型（virtual models）**：用户选一个逻辑模型，router 每次请求决定"物理模型 + thinking level"；选择与派发分开记录（`model_change` vs 每条 assistant message 的 `provider/api/model`），**换物理模型不破坏回放**。
- **非 chat 模型是一等公民**：`classifier`（choice/score/bool，可带图）与 `image`（生成/编辑）可在 codemode 脚本里 `models.classify()` / `models.generateImages()` 调用。
  实测目录规模：openrouter 416 chat / 79 image / 58 classifier；vercel-ai-gateway 304/0/30；opencode 86/0/6。

### 4.4 工具面与 `codemode`（最大差异点）

内置 8 个工具：`read`、`write`、`edit`、`bash`、`powershell`、`grep`、`find`、`ls`（`core/tools/index.ts` 的 `ToolName`）。默认装载 4 个。

`codemode` 是可选工具，机制：

| 维度 | 行为 |
|---|---|
| 执行环境 | QuickJS 编译到 WASM，**无 Node API、无文件系统、无网络、无定时器**；只能通过 `tools.*` 与 `models` 触达外部 |
| 输入 | 裸 JavaScript 源码（不是 JSON、不是 markdown 围栏），作为 async 函数体，支持顶层 `await`/`return` |
| 输出 | 只有 `text()`/`image()`/`return`/`console` 回模型；**中间工具调用与原始大结果不进上下文** |
| 并行 | `Promise.all` 直接并行调工具；`bash` 返回结构化 `{output, exit_code, wall_time_seconds, full_output_path}`，`output` 上限 1 MiB（超长留头尾各 512 KiB） |
| 状态 | `store/load` 跨调用持久化，**只随成功脚本落盘**，成为 session 自定义 entry |
| 工具发现 | `api()`、`searchTools()`（BM25）、`describeTool()`、`ALL_TOOLS`；MCP 工具按 namespace 懒加载，名字可任意拼写 |
| 资源限制 | 256 MB VM、16 MiB 输出、10 万次输出调用、全局最多 2 个 worker（`PI_CODEMODE_MAX_WORKERS`） |

**为什么关键**：MCP 的根本困难是"工具声明必须进上下文"，工具集一变大就污染 prompt、破坏缓存。codemode 把"工具编排"降级成"代码"，上下文只留结果。

### 4.5 扩展系统：把"改自己"变成一等能力

`core/extensions/types.ts`（2,086 行）的注册面：

- `registerTool`（含 `outputSchema`、`exposure`、`prepareLoadout`、`renderCall/renderResult`、`annotations`、`executionMode`）
- `registerCommand`、`registerShortcut`、`registerFlag`
- `registerProvider`（模型 provider 与 MCP server 两种重载）
- `registerToolRenderer`、`registerMarkdownTransformer`
- `registerPendingNamespace`（MCP server 还在连接时先占位，脚本可按名调用，最多等 1 分钟）

工程效果：扩展**跑在 Pi 进程内**、可直接渲染 TUI 组件；扩展状态可**持久化进 session**，因此支持"agent 写扩展 → 热重载 → 测试 → 再改"的自举循环；扩展可处理 `project_trust` 事件。

### 4.6 durable：崩溃可续的 agent 运行时

`pi-durable`（README 明标 **Experimental**）：

- **先落盘再展示**：对话、模型轮次、工具调用、自定义状态先提交存储；进程中途死亡 `resume()` 从断点继续；"死在同一个请求上"计为失败尝试并重试，所以"每次杀进程的请求"会终止而非无限重试。
- **幂等提交**：`submit({requestId})` 重放返回同一条 submission。
- **sleep 是 phase 状态**：`runtime.sleepUntil(at, {phase})` 把等待写进存储，不占 invocation，重启后到点续跑；`{status:"sleeping", until, checkpoint, signals}` 可被 signal 唤醒。
- **子 agent / 子任务 / 任务图**：README 有 `Abort and Subagents`、`Child Tasks`、`Task Graph` 三节——**CLI 说"不做 sub-agent"，库层其实做了**，p4 用 `plugins/subagents` 暴露。
- **可跑在 Cloudflare Durable Objects 上**：`onWake` 让 host 自己管 alarm。

### 4.7 chord：对象运行时（p4 的地基）

- **对象类型 = 契约**：名字 + 参数 + 宿主 + 成员 + 版本，JSON Schema 描述（`pi-schema` builder）。
- **facet = 一个插件在一个宿主上的声明**：server / worker / browser 三宿主，工厂只声明，Chord 负责激活。
- **大家拿到引用，不是对象**：引用是活的、跨 link 一致、持引用即保活。
- **document**：对象拥有的命名 JSON 值，事务写入并持久化；**derive** 从 watchable 派生；**job** 比调用活得更久。
- **每次调用都有 principal**：link 打戳，对象按 principal key 隔离。
- **reload**：把插件代码换进运行中的应用，按宿主滚动发布，**数据、连接、在跑的工作尽量存活**。

`docs/design.md` 31 节（Goals / Hosts & links / Principals / Documents / Store / Derives / Routines / Jobs / Facet / Registries / Presence / Reload & rollout / Wire / Cost model / Rejected…），按 vertical slice 施工，`test/examples/` 有 71 个可运行示例。

### 4.8 env：不是"远程 shell"，是"被编排的机器"

- **Rust daemon（18,130 行）**：framed protocol over stdin/stdout，做 exec、fs、search（1,286 行）、watch（761 行）、PTY/ConPTY、**kept terminal**（持久终端）、**HTTP 代理（含 CA）**、Windows 专有层（`sys/windows.rs` 1,726 行）。
- **`pi-env agent`**：把一台机器**常驻接入 Radius**（自有 relay），无需 SSH；owner 的 Pi 像走 SSH 一样在这台机器上跑会话，并把本地 HTTP 服务作为端口转发暴露。安装成 systemd-user / launchd / **schtasks** / termux 服务。

安全细节（值得单独抄）：SSH 一律 `BatchMode`、严格 host key 校验（应用自己的 known_hosts + 固定 alias）、**禁止任何转发**、不共享连接；daemon 二进制按 SHA-256 命名并**每次启动前校验**。

### 4.9 p4：一人一台 Pi

| 维度 | 事实 |
|---|---|
| 进程模型 | **server 一个 + 每会话一个 worker 进程**（`src/worker.ts`：先取会话锁再开存储；关闭超 3 秒强制退出） |
| 三宿主插件 | 每个插件是 `server.ts` + `worker.ts` + `web.tsx` 三个 facet，只能通过 p4 API 导入 |
| 内置插件 | **37 个**：sessions、harness、coding、tools、transcript、subagents、terminals、ssh、mcp、secrets、canvas、chrome、files、search、providers、model-tools、prompt、commands、layout、home、docs、markdown-documents、html-widgets、mentions、ports、radius、runner、backup、auth、sign-in、environments、control、preferences、host-bridge、shell-env、things、translations-de |
| 页面 | React 19 + Elanor（自有设计系统）+ CodeMirror 6 + shiki + katex + marked + **libghostty-vt（WASM 终端渲染）** |
| 数据模型 | **workspace（place）→ thing（kind 实例）→ grant/tick（谁可以对它做什么）**；World 回答"谁能做什么"；`ThingsStore` 单写者 |
| 共享 | Radius：邀请链接、Radius 账号、跨机器访问；host 协议 `pi-server.host.v6` |
| 状态 | 【自述】`pi-roam.md` 称"experimental agentic operating system"；`install.md` 标 "(planned)" |

### 4.10 原生壳：Windows 与 macOS 的做法（对桌面 agent 最有参考价值）

`apps/p4-windows`（C# / WinUI 3 / Windows App SDK 2.7 / WebView2）：

- 无边框窗口，系统 caption 按钮浮在页面上，**把安全区告知页面**；
- 页面由本机 p4 服务器提供；**app 从不启动/停止 Pi**（`p4 start` 才启动）；
- 与服务器的通道是 **Windows 命名管道**，`apps/p4/src/local-pipe.ts` 的设计值得整段抄：
  - 管道名 = socket 路径小写后的 SHA-256 前 32 位（`\\.\pipe\p4-<hash>`）；
  - **管道名本身就是锁**：首个监听者持有，进程退出内核释放，无 stale；
  - 监听后**把新密钥写进数据目录**（仅本用户可读），客户端发请求前服务器必须用该密钥证明身份（HMAC + nonce + `timingSafeEqual`）；
  - 别的用户可抢先占名造成 DoS，但**无法冒充** p4；
- 登录态存在 WebView 源存储（与浏览器一致），owner link 只在没有登录态时兑换；
- MSIX 打包、Native AOT、自更新，x64 + ARM64。

`apps/p4-mac` 是 Swift 的对应实现（同一套 `WindowState` 语义）。

---

## 5. 安全模型：罕见的诚实

| 主张 | 位置 | 含义 |
|---|---|---|
| 没有内置权限系统 | `README.md` "Permissions & Containerization" | 文件/进程/网络/凭据都不管，用启动它的用户权限跑 |
| 不每次工具调用都请求批准 | `docs/security.md` | 与 Claude Code / Codex / yy 的审批路线相反 |
| project trust **不是**完整边界 | `docs/security.md` | 解析 trust **之前**就读了项目的 `sessionDir`；trust 只挡"启动时加载可执行资源" |
| 上下文文件无论是否信任都加载 | 同上 | 等于明确承认"提示注入不设防" |
| 隔离靠外部 | `docs/containerization.md` | 四条：Plain Docker、Docker Sandboxes（凭据留宿主、代理替换）、OpenShell（策略化）、**Gondolin**（Pi 留宿主，只把内置工具与 `!` 命令送进本地 Linux 微 VM） |

**Windows 口径**（`docs/windows.md`）：原生 Windows 默认用 **Git Bash** 跑 `bash` 工具，可选启用 `powershell` 工具；或者整个跑 WSL；没有沙箱，边界仍靠容器/VM。

> 对照：Codex 选"专用沙箱用户 + write-restricted token + ACL + 防火墙"（真管网络）；Claude Code 在 Windows 要求 WSL2 + bubblewrap 并自述"不是安全边界"；yy 选"红线 + 路径规则 + 审批"。**Pi 是第四派：不管，交给容器。**

---

## 6. 工程质量与开发流程

`AGENTS.md`（14,924 字节）是一份"给 agent 和人的编码规范"，可执行性很强：

- **类型纪律**：禁 `any`；禁 `in` 区分联合（必须 tagged union）；禁对 TS 已保证的类型做运行时检查；禁 `JSON.stringify` 比较；禁内联 `import()`；只允许 erasable TS 语法。
- **成本纪律**：热路径不做没被要求的 walk/copy/compile；缓存只用 `WeakMap` 且必须有 GC 测试；禁模块级强缓存。
- **Chord v2 风格**：一文件一概念（可 1,000 行，但不能两个概念）；每个导出必有一行 doc；禁布尔开关参数；每个 slice 必须加可运行示例。
- **验证纪律**：`npm run check` 是提交前强制项（Biome 变更集 + 根 tsc + p4 tsc + 依赖/导入/入口图/安装锁 + 浏览器 smoke + 机器路径 + mutation 路径）；测试共享 worker 时禁直接赋值 `process.env`；"单独过、全量挂"默认判为上一文件泄漏。
- **供应链硬化**：直接依赖精确版本、`.npmrc` `save-exact=true` + `min-release-age=2`、锁文件是真源、pre-commit 阻止意外改锁、CI 用 `npm ci --ignore-scripts`、定期 `npm audit --omit=dev` + `audit signatures`。

两个"元事实"：`npm run check` **并行跑 14 个步骤**（`scripts/check.mjs` 用 `Promise.all`），工程上快、小内存机器会 OOM；p4 文档写 "Tokens are bytes / 3.5" 并给每个任务标 "about 37k"——**文档是按 agent 的上下文预算设计的**。

---

## 7. 本机实测（Windows 10 IoT LTSC 19044 / 11.8 GB RAM / Node 24.16 / Cargo 1.98.1）

### 7.1 能跑通的

| 步骤 | 结果 |
|---|---|
| `git fetch + pull --ff-only` | ✅ `b09d0d907` → `cac6cedd1` |
| `npm install --ignore-scripts` | ✅ 46 秒（120 added / 8 removed / 16 changed），**工作树保持干净** |
| `npm run hydrate:model-data` | ✅ 17 秒（拉 pi.dev 模型目录） |
| 构建 `telemetry/schema/tui/codemode/chord/mcp/durable/env` | ✅ 全部 exit 0 |
| 构建 `packages/ai`（`build:offline`） | ✅ 7 秒 |
| 构建 `packages/agent` | ✅ 1 秒 |
| 构建 `packages/coding-agent` | ✅ 31 秒，bundle **93 文件 / 9.8 MiB** |
| `pi --version` | ✅ `1.10.0` |
| `pi --help` | ✅ 完整命令表（install/update/auth/mcp/config…） |
| `pi --list-models` | ✅ 目录可用（1.0M 上下文、thinking、images 标记） |
| `pi -p "say hi"`（无密钥） | ✅ 走到 provider 并返回 `401 Invalid credential`（链路通，仅缺凭据） |
| `packages/agent` 测试 | ✅ **5 文件 / 97 用例全过，6.7 秒** |
| `coding-agent/test/suite/agent-session-queue.test.ts`（faux provider） | ✅ **16 用例全过，13.6 秒** |
| 根 `tsc --noEmit`（单独跑，4 GB heap） | ✅ 14 秒 |
| `apps/p4` `tsc --noEmit`（单独跑） | ✅ 17 秒 |

### 7.2 跑不通 / 受限的

| 项 | 现象 | 判定 |
|---|---|---|
| `npm run check`（聚合） | exit 1/134，`fatal error: out of memory`；`tsc`、`p4 tsc`、`runtime deps`、`p4 machine paths` 四步 OOM | **环境限制**：14 步并行，本机 11.8 GB / 空闲 3.5 GB 不够；单独跑 tsc 正常 |
| `apps/p4` 启动 | `p4: needs Node 26.3.1 or newer; this is Node 24.16.0` | **硬门槛**：p4 要求 Node ≥ 26.3.1，CLI 只需 ≥ 22.19 |

> 结论：**Pi CLI 在这台 Windows 上"能构建、能启动、测试能跑"；p4（Pi Roam）需要 Node 26；全量 check 需要更多内存或串行执行。**

---

## 8. 横向对比：它在"决策权光谱"的哪一格

| 决策点 | Pi | FreeHand | Claude Code | Codex | agent-framework-go |
|---|---|---|---|---|---|
| 默认工具数 | **4**（全量 8） | 1（bash） | 十余个 | 若干 | provider + harness 追加 |
| 系统提示 | 短（自述 minimal） | **202 词** | 长 | 长 | ≈95 词行为规范 |
| 计划模式 | ❌（p4 用插件） | ❌ 明令禁止 | ✅ | ✅ | ✅ plan/execute |
| 子 agent | ❌ CLI / ✅ durable 库 + p4 插件 | ❌ | ✅ Task | 部分 | ✅ |
| 审批/权限 | **❌ 无**（靠容器） | ❌ 仅 pre_bash_hook | ✅ 权限规则 | ✅ 沙箱+审批 | ✅ 审批中间件 |
| 沙箱 | ❌ 外部（4 种容器方案） | ❌ | WSL2 bubblewrap | **✅ 独立用户+防火墙** | ❌ |
| 上下文管理 | 树 + compaction + **codemode 折叠** | 模型可编辑 transcript | 自动压缩 | 自动压缩 | 阈值策略 |
| 扩展性 | **极强**（进程内 TS，可改 TUI） | 极弱 | hooks/skills/MCP | MCP | 中间件 |
| 会话持久化 | JSONL 树，可 fork | 目录即状态 | 有 | 有 | 需自建 |
| 交付形态 | CLI + SDK + RPC + 平台 | CLI/TUI/Web | CLI | CLI | 库 |

**一句话**：FreeHand 是"把决策权全交模型"，AF-Go 是"全收归框架"，**Pi 是"核心极小 + 扩展极大 + 安全外包"**——它不在核心回答"该不该问用户"，而是让需要的人用扩展实现，或在容器里跑。

---

## 9. 演进观察（本次 pull 能看到的）

| 变化 | 证据 | 含义 |
|---|---|---|
| MCP 从"不做"变成"内置" | Armin 2026-01 博文："There is no MCP support in it"；当前 `packages/mcp` + `pi mcp` 命令 + `--no-mcp` + `registerMcpServer` | **哲学让位于实用**；且 codemode 的懒加载 namespace 化解了上下文污染问题 |
| 工具从 4 个变成 8 个 | README 仍写 "read, bash, edit, write"；`tools/index.ts` 有 8 个 | 文档落后于代码的典型点 |
| 子 agent 从"不做"变成"库+插件" | README "skips features like sub-agents"；durable 有 Subagents/Child Tasks/Task Graph；`p4/plugins/subagents` 702 行工具实现 | 核心仍不加，能力下沉到平台层 |
| p2 → p4 | `apps/p2/README.md`："p2 is a prototype. It will be gone soon."；p4 用 Chord 重写并加原生壳 | 从"自托管 UI"转向"agent OS" |
| p4 内部重构 | 本次 pull 把 `apps/p4/plugins/` 大量文件迁到 `apps/p4/src/things/` | 基础层与插件层边界在收敛 |
| 检查脚本并行化 | `scripts/check.mjs` Promise.all 14 步 | 速度优先，牺牲低内存机器 |

---

## 10. 对 yy 的可执行启示

### 10.1 值得抄的五条

1. **tool loadout 声明**（`agent-loop.ts:342`）：把"运行时能执行"与"模型以为能调用"分开，用 system message 的 delta 表达变化。yy 的动态工具（MCP 连接中、技能加载）可直接套用，避免"换工具就破坏前缀缓存"。
2. **命名管道 + 密钥证明**（`apps/p4/src/local-pipe.ts`）：管道名即锁、监听后写新密钥、客户端用 nonce 验 HMAC。yy 的 Windows GUI↔daemon 通道可整套替换掉"只靠路径/ACL"的做法。
3. **每会话一个 worker 进程 + 会话锁**（`apps/p4/src/worker.ts`）：先 `processLock` 再开存储，关闭超时 3 秒强退。直接对应 yy 里"删运行中会话不取消 / running 双递减"这类跨会话 bug。
4. **codemode 式工具折叠**：不是让模型逐个调 20 个工具，而是让它写一段脚本、只回结果。对 yy 的"多工具 + 大输出"（grep/日志/SFTP 列举）收益最大。
5. **sleep-as-phase**（durable）：等待写成状态而不是占着协程，重启后续跑。yy 的定时/重试/长任务可用同一模型，避免"重启即丢"。

### 10.2 明确不该抄的三条

1. **"没有权限系统"**：Pi 敢这样做是因为它把用户定位成"能在容器里跑的人"，且文档反复声明"不是边界"。yy 是交付给终端用户的桌面应用，不可移植。
2. **"project trust 当作安全"**：Pi 自己都写明 trust 不是边界，且会先读 `sessionDir`。yy 的项目信任若被当成安全机制，会重演 N2 类问题。
3. **"扩展跑在主进程"**：进程内 TS 换来极强可塑性，代价是"装一个扩展等于交出一切"。yy 若走插件化，至少要把扩展放进独立进程 + 明确能力清单。

### 10.3 直接可比的架构选择

| 维度 | Pi 的做法 | yy 现状（据前次审计） | 建议 |
|---|---|---|---|
| UI | 终端 TUI + p4 React 页面 + 原生壳 | MyGo 原生自绘 | 保持原生；可借 p4 的"原生壳 + 本地服务器 + 页面"双形态 |
| 权限 | 无，靠容器 | 四模式审批 + 91 条红线（有绕过面） | 保留审批，补"规则表 + floor"（见 `sandbox-rules-design.md`） |
| 沙箱 | 外部容器/微 VM | 路径字符串比较 + Job Object | 中期走"受限令牌 + 低完整性"或独立用户（Codex 路线） |
| 会话 | JSONL 树，可 fork/branch | 目录 + transcript | 树模型对"侧任务修工具再回主分支"极有价值 |
| 工具编排 | codemode（QuickJS） | 18 个工具直接暴露 | 先加一个"批处理脚本"工具，观察 token 曲线 |

---

## 11. 风险与未验证项

1. **p4 未实跑**：本机 Node 24.16 < 26.3.1，只验证到"明确拒绝启动"。37 个插件、Chord 热替换、libghostty 终端均**未做运行时验证**。
2. **全量 check 未通过**：不是代码问题（tsc 单跑通过），是本机内存不够 14 步并行；CI 上的真实结果未知。
3. **测试只抽跑两组**：`packages/agent` 全部（97）+ `coding-agent` 一个 suite 文件（16）；14,110 个测试文件未跑。
4. **docs 与代码存在漂移**：README 说 4 工具（实为 8）、说"不做 MCP"（已内置）、说"不做 sub-agent"（库与 p4 都有）。引用 README 时需回源码核对。
5. **p4 / Pi Roam 成熟度**：`pi-roam.md` 自述 experimental，`install.md` 标题带 "(planned)"；`apps/p2` 明确将废弃。不要把 p4 当稳定 API。
6. **Radius 是闭源服务**：`radius` provider、`pi-env agent` 的 relay、p4 的共享都依赖 `radius.pi.dev`，可自托管性未知。
7. **`evals` 未验证**：126k 行的评测体系需要 `PI_PROVIDER`/`PI_MODEL` 与 Docker，本机未跑。
8. **30 天 6.5k 提交**意味着**行号很快失效**；本报告行号引用以 `cac6cedd1` 为准。

---

## 12. 附录：证据索引（`cac6cedd1`）

| 主题 | 位置 |
|---|---|
| 定位与"最小 harness" | `README.md` 首段；`packages/coding-agent/docs/how-pi-works.md` |
| 无权限系统 / 容器化 | `README.md` "Permissions & Containerization"；`docs/security.md`；`docs/containerization.md` |
| 工具清单（8 个） | `packages/coding-agent/src/core/tools/index.ts`（`ToolName`） |
| agent loop（steering/follow-up/loadout） | `packages/agent/src/agent-loop.ts:172`、`:342`、`:518`、`:592` |
| 截断工具调用一律失败 | `agent-loop.ts:488`（`failToolCallsFromTruncatedMessage`） |
| 会话树 / 版本 / 位置 | `packages/coding-agent/docs/session-format.md` |
| 压缩阈值与时机 | `packages/coding-agent/docs/compaction.md` |
| codemode 语义与限制 | `packages/coding-agent/docs/codemode.md`；`packages/codemode/README.md` |
| 虚拟模型 | `packages/coding-agent/docs/virtual-models.md` |
| provider 目录（44） | `packages/ai/src/providers/*.models.ts` |
| durable 持久化/恢复/子 agent/任务图 | `packages/durable/README.md:115`、`:917`、`:964`、`:991` |
| chord 设计（31 节） | `packages/chord/docs/design.md`；`packages/chord/README.md` |
| env daemon 与 Radius agent | `packages/env/README.md`；`packages/env/docs/agent.md`；`packages/env/daemon/src/**` |
| p4 定义与插件模型 | `apps/p4/docs/README.md`；`apps/p4/docs/pi-roam.md`；`apps/p4/docs/harness.md` |
| p4 things 层（workspace/thing/grant） | `apps/p4/docs/things.md` |
| 命名管道鉴权 | `apps/p4/src/local-pipe.ts:1-60` |
| 会话 worker | `apps/p4/src/worker.ts:1-40` |
| Windows 原生壳 | `apps/p4-windows/README.md`；`Pi/Pi.csproj` |
| macOS 原生壳 | `apps/p4-mac/`（Swift） |
| 开发规范 | `AGENTS.md` |
| 检查脚本（14 步并行） | `scripts/check.mjs` |
| 供应链硬化 | `README.md` "Supply-chain hardening" |
| 与 OpenClaw 的关系 | `README.md` "OpenClaw"；Armin Ronacher《Pi: The Minimal Agent Within OpenClaw》2026-01-31 |