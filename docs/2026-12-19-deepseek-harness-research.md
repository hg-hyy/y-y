# DeepSeek Harness 深度调研：作为 yy 核心参考标准的全方位对比（2026-12-19）

> 对象：`D:\github\agents\deepseek-harness`（deepseek-ai/deepseek-harness，`v0.3.0-rc.4`，commit `9e7a095561`，MIT）与 `yy`（HEAD `dba2678`）。
> 口径：`【实测】`本机统计；`【源码】`读过实现/类型定义；`【文档】`来自仓库 README/docs；`【未验证】`未实跑。
> 关联：[`2026-12-19-deepseek-harness-computer-use.md`](2026-12-19-deepseek-harness-computer-use.md)（dsh 0.3.0 CUA 专题）
> 前提：dsh 官方自述“实验性开发者预览，**未接受安全审计**”，不得视为生产可用”。因此它只能做 **架构与工程方法的参考**，不能做安全实现的参考。
>
> **更新注记（2026-12-19，按 `2894f60` 复核）**：以下三处已过时——① §6 的 **P3（waterfall 拦截）**：hooks 现为 5 个事件，新增 `pre_tool` 并在 `internal/approval.Guard` 中可阻断任意工具调用（提交 `cab7726`），P3 不止 35%；② **G9（无 todo/goal）**：`todos_*`（`todos_add/complete/remove/get_remaining/get_all`）与 `mode_*` 已作为可选扩展存在（`extensions.todo` / `extensions.plan`，默认关闭，`internal/app/agent.go:105-112`，`/plan` 命令另见 `chat.go:155`），“无 todo”应读作“有但默认关闭、仍无同会话 goal”；③ **G15（遥测弱）**：OTel 中间件已存在（`extensions.otel`，默认关闭，`internal/app/agent.go:148`），只缺 token-meter 与大输出 spill。其余结论与数字仍按 `as_of` 读。

---

## 0. TL;DR

1. **量级差 40 倍**：dsh 的 `packages/` 有 **14,281 个文件 / 1,869,740 行** TypeScript，447 个 `package.json`、54 个包组、**86 个工具**；yy 是 245 个生产文件 / 48,627 行 Go、43 个工具。**结论只能是“学架构”，不可能“搬代码”。**【实测】
2. **dsh 的核心不是工具多，而是四件事**：① 一切皆插件（Cordis，连 agent loop 本身可替换）；② **会话日志是唯一真相**（模型可见即已记录，可从日志重建请求）；③ 能力 seam（定义/提供方/消费方三角色，换提供方即换实现）；④ 全链路 waterfall 拦截 + fail-closed 审批。【文档】
3. **yy 的真缺口是“可重放性”与“可组合性”**：yy 的 transcript 是“存储 + 派生消息”，不是事件溯源的日志；审批/沙箱/压缩/子代理都是内置实现，没有 seam。功能面上的缺口（todo/goal/jobs/LSP/文档）反而好补。【源码】
4. **dsh 有 15 项能力 yy 完全没有**：会话事件日志与格式迁移、插件树、审批策略预设、可替换压缩、子代理树、团队任务板、Goal、Jobs、Schedule（7 种时间类型）、LSP、文档/交付、终端会话、ACP/SDK、OTel 遥测、86 工具分类治理。【文档】
5. **建议路线**：把 dsh 当“准则手册”而不是“依赖”。P0 先补 4 件低成本高杠杆（todo、审批策略、压缩事件化、会话事件层），P1 补子代理树/jobs/LSP/文档，P2 再抽 5 个 seam。**明确不照搬**：Cordis 全插件树、447 包、Electron 双端、IM/liveshare/朗读/翻译。

### 0.1 从 dsh 提炼的十条准则（后文逐条打分）

| # | 准则 | 一句话 |
|---|---|---|
| P1 | 日志即真相 | 每个模型请求都必须能从会话日志重建；新增模型可见输入必须新增会话事件 |
| P2 | seam 三角色 | 能力 = 定义 + 提供方 + 消费方；只替换提供方就能换实现 |
| P3 | waterfall 拦截 | pre-step / request / tools / llm 逐层可拦截，监听器必须 `next()` 才委托 |
| P4 | fail-closed | 审批不可用即拒绝；沙箱只能部分强制就明确上报 `partial` |
| P5 | 作用域注册 | 工具与状态按 agent 作用域隔离，子代理不共享父注册表 |
| P6 | 有界预算 | 压缩有锁、子代理有容量、jobs 有生命周期、token 有计量 |
| P7 | 可回放可迁移 | 会话格式带版本与相邻迁移链，压缩/计划/审批都是日志事件 |
| P8 | 沙箱诚实 | 三种文件效果模式 + `full/partial` 强制完整性，不假装隔离 |
| P9 | 插件可逆 | 注册即副作用，卸载即撤销；没有需要打补丁的特权内核 |
| P10 | 文档与类型同源 | 生成的目录/图、`type-equiv` 校验、双语配对、漂移测试 |

---

## 1. 规模与方法

| 指标 | dsh | yy |
|---|---|---|
| 语言/运行时 | TypeScript（Node `^24.22.3 \|\| >=26.13.1`，pnpm 11.28.5） | Go 1.27 |
| 生产代码 | `packages/` 14,281 文件 / **1,869,740 行**；`apps/` 1,909 / 219,968 | 245 文件 / **48,627 行** |
| 工具代码 | `scripts/` 548 / 124,284 | — |
| 原生 | `native/` 79 / 3,575；`python/` 70 / 9,406 | 纯 Go（MyGo 自绘） |
| 测试 | **2,970 个 test/spec 文件 / 845,856 行** | 187 文件 / 40,172 行 / 833 个 `Test*`（2026-12-19 复核；现状见 `generated/facts.md`） |
| 文档 | **1,067 篇 md / 10,122,808 B**，中英双语配对 | 51 篇 / 1,658,607 B |
| 包 | 447 个 `package.json`（packages）+ 27（apps），54 个包组 | 32 个 internal 包 |
| 工具 | **86 个**，分属 37 个工具包 | 43 个 |
| 版本/成熟度 | v0.3.0-rc.4，PR #10732，开发者预览 | 自有版本线 |
| 许可 | MIT | — |

统计命令：`Get-ChildItem packages -Recurse -Include *.ts,*.tsx | Measure-Object -Line`；工具数用 `docs/tool-catalog.zh.md` 的 `### \`` 标题计数。【实测】

---

## 2. 架构拆解

### 2.1 一切皆插件：Cordis 插件树

- 底层是 [Cordis](https://github.com/cordiverse/cordis)：插件向共享 `ctx` 贡献服务、类型化事件和**可逆副作用**；模型适配器、工具注册表、会话日志、**agent loop 本身**都是插件。【文档】
- 运行中的 `dsh` 是一棵插件树：**profile**（`$DSH_HOME/profiles/<name>`）叠 **bundle**（Cordis 配置 + 挂载代码），再叠用户 `cordis.patch.yml`；`dsh --profile web --dump-config` 可打印完整配置树。
- 随附 profile 都叠在 `dsh-base` 之上（模型适配器、工具、持久化、沙箱与审批策略、设置、凭据、遥测、插件管理器）。

**对 yy 的含义**：这不是“加个插件接口”，而是把内核让位给组合。yy 若照搬会推翻现有 32 个 internal 包的边界，**只能借“seam”而不借“插件树”**。

### 2.2 能力 seam（最值得抄的部分）

一个 seam = **Service Definition**（接口）+ **Service Provider**（实现）+ **Consumer**（通常是面向模型的工具）。文档 `capability-seams.zh.md`（89 KB）逐个列出。

关键洞察（原文）：“把文件系统与进程提供方指向远程沙箱，就把 Bash、PTY 与 LSP 一并搬了过去，无需提供方专属 fork。”

已明确的 seam（节选）：`ctx.llm`、`ctx.tools`、`ctx.fs`、`ctx.shell`、`ctx.terminals`、`ctx.subprocess`、`ctx.sandbox`、`ctx.sandboxPolicy`、`ctx.approval`、`ctx.compaction`、`ctx.sessionProjections`、`ctx.sessions`、`ctx.sessionData`、`ctx.sessionTitle`、`ctx.agents`、`ctx.agentLoop`、`ctx.jobs`、`ctx.schedule`、`ctx.goals`、`ctx.planMode`、`ctx.todo`、`ctx.lsp`、`ctx.mcp`、`ctx.cuaAccess`、`ctx.webhookRuntime`、`ctx.commands`、`ctx.systemPrompt`。

### 2.3 事件三域与轮次时序

| 事件域 | 用途 | 例子 |
|---|---|---|
| 会话事件（持久） | 必须重放后仍存在的事实 | `turn/start`、`step/start`、`user/message`、`assistant/message`、`tool/call`、`tool/result`、`compaction/*`、`plan/mode`、`approval/*`、`job/*` |
| Agent 事件（实时） | 观察/拦截进行中的工作 | `agent/pre-step`、`agent/request`、`agent/request-error`、`agent/turn-stopping`、`agent/assistant-stream` |
| 能力事件（seam） | 给某能力挂策略/适配器 | `fs/*`、`tools/*`、`telemetry/*`、`cua/*` |

轮次 = 0..N 个步骤；步骤 = 一次模型请求 + 它调用的工具。`agent/pre-step`（waterfall）可拒绝/改写已领取消息；`agent/request` 调整控制参数；`tools/pre-execute|execute|post-execute` 三段；`agent/turn-stopping` 是终止检查点。【文档】

### 2.4 会话日志即真相

- `deriveMessages()` 从日志投影模型历史；**每次模型请求都必须能从日志重建**（新增模型可见输入必须新增会话事件）。
- JSONL 持久化：v0 用 `session.jsonl[.zstd]`，v1+ 用小写 `session.vN.jsonl[.zstd]`；只增不改，**相邻迁移包各管一跳**（`vN → vN+1`），打开时校验。
- fork/恢复/transcript/遥测全部从持久 settlement 派生；进程硬中断不留下“假的” attempt stream。

### 2.5 上下文压缩是 seam，不是主循环

- `dsh-compaction`（定义）+ `dsh-compaction-basic`（提供方）+ `/compact` 命令（消费方）；压缩是**可选能力**，不进 agent loop 主干。
- 事件：`compaction/start`（拿锁）→ `compaction/summary`（摘要 + 被遮蔽的 surface 范围/seq + token 数 + provider/model）→ `compaction/end`（释放锁）。**锁覆盖整个操作**，中途崩溃留下可检测的“未配对 start”。
- 触发：`agent/pre-step` 压力检查先剪枝工具结果，再摘要；`agent/request-error` 处理真实溢出。图片另有 `compaction-image-offload`（按位置省略，保留节点身份）。

### 2.6 审批与沙箱（fail-closed 的样板）

| 维度 | dsh 做法 |
|---|---|
| 审批结果 | 闭合四值：`allowed-once` / `rejected` / `cancelled` / `unavailable`；**缺失/异常应答者一律 `unavailable` → 调用方拒绝** |
| 会话策略 | `ApprovalPolicy = 'ask' \| 'never'`；`never` 直接 `rejected`，供 CI/无人值守 |
| 审计 | `approval/asked` + `approval/decided` 成对事件，独立 RequestId |
| 沙箱模式 | `read-only` / `workspace-write` / `danger-full-access`（只有前两种能交给提供方） |
| 后端 | Linux bwrap/Landlock、macOS Seatbelt、**Windows ACL 受限令牌**；另有 SSH 远端后端 |
| 诚实性 | `SandboxEnforcement = full \| partial`；Windows ACL 的硬链接、读不受限、AppContainer 边界会如实报 `partial`；Windows 子进程**忽略**额外可写根，由文件工具独立执行 |

---

## 3. 能力全景（按域）

| 域 | dsh 能力（包/工具） | yy 对应 |
|---|---|---|
| 会话 | 事件日志、projection、fork、query、title、reference、telemetry、持久化迁移 | transcript store、`/fork`、`/resume`、`/rename` |
| 上下文 | compaction seam + basic + image offload、token-meter、spill | compact（单层）、contextmeter |
| 工具 | 86 个，37 个工具包（fs/patch/bash/pwsh/terminal/str-replace/glob/grep/ask-user/plan/todo/document/present/im/mcp-resources/…） | 43 个 |
| 权限 | user-approval seam、permission-presets、ACP 一次性机器决策 | approval（call-level key）、policy 红线 |
| 沙箱 | 三模式 + 四后端 + enforcement 报告 | Windows Low 完整性、Linux Landlock |
| 子代理 | subagent seam（容量/深度/delivery/context fresh|fork）、控制工具 | `research`（只读单代理） |
| 团队 | agent-team：共享任务 DAG（revision CAS、blockedBy、writeScopes） | 无 |
| 计划/目标/清单 | plan-mode（软指引 + `exit_plan_mode`）、goal（revision + phase）、todo（整表替换 + 过时提醒） | plan 模式只有提示词 |
| 后台任务 | jobs（kind 命名空间、running/stopping/completed/killed/failed、`job/registered|settled`） | `bash_async` + `task_status/stop` |
| 调度 | schedule：`after/at/every/daily/weekly/cron/rrule` 七种时间类型、持久任务、复用/新建 Session | 应用内定时提示 |
| 技能 | skills seam | 用户 + 项目多根 |
| MCP | client + resources + prompts | client（stdio/HTTP）+ **server** |
| LSP | 4 查询：定义/引用/实现/hover（stdio 宿主） | 无 |
| 终端 | 持久 PTY：`terminal_open/send/read/signal/list/close` | 无（bash 非持久） |
| SSH | ssh 子系统 + sandbox-ssh 远端后端 | `ssh`、`ssh_file` |
| 浏览器 | browser-use seam；Playwright MCP / Chrome DevTools MCP / Stagehand 三提供方 | 5 个 `browser_*` 内置 |
| 电脑操作 | computer-use（CUA）：macOS+Windows，应用授权、系统权限、`cua-mcp` profile | 9 个 `desktop_*` 内置 |
| 文档/交付 | document（convert/render/recalculate）、office-kit、deliverables、present | 无 |
| 通信/语音 | IM（8 工具）、read-aloud、voice-input、translation | 无 |
| 协作 | liveshare、worktrees、webhook | 无（有 `/worktree` 命令？见下） |
| UI | CLI 启动器 + Web UI（127.0.0.1:3080）+ Electron 桌面（Windows 安装/签名） | MyGo 原生桌面 |
| SDK/协议 | TS SDK、Python SDK、ACP、API gateway、plugin market | MCP server |

---

## 4. 工程与治理

| 项 | dsh | yy |
|---|---|---|
| 测试 | 2,970 个 test/spec、845,856 行；vitest 多配置（unit/e2e/snapshot/web/web-perf/bench） | 827 个 Test*；`internal/archtest` 门禁 D0–D12 |
| 基准 | `benchmarks/` 14 个场景（首请求、会话打开、长会话浏览器、终端 IO、流重连…） | `internal/eval` 10 条 golden + LLM judge |
| 文档治理 | 生成的目录/图、`type-equiv` 校验、双语配对、漂移测试；1,067 篇 | 51 篇 + registry/README/D0–D12 |
| Lint/格式化 | oxlint（15 KB 配置）、jscpd、lefthook、.editorconfig | gofmt/go vet + 包行数预算 |
| CI | GitHub Actions + GitLab CI（8.8 KB） | `.github` + `ci.yml` |
| 发布 | rc 版本线、桌面签名、更新 | `2026-12-19-release.md`（构建/签名/回滚） |

---

## 5. 对照矩阵

### 5.1 架构

| 维度 | dsh | yy | 差距 |
|---|---|---|---|
| 扩展模型 | Cordis 插件树，loop 也是插件 | 单体 + 配置开关 | **结构性**（G1） |
| 能力替换 | seam（定义/提供方/消费方） | 直接调用 internal 包 | **结构性**（G1） |
| 事件模型 | 三域 + waterfall + serial | hooks 4 事件 | 大（G2） |
| 会话真相 | 日志派生消息 | store + 派生 | 中（G2） |
| 会话格式 | 版本化 + 相邻迁移 | 自有格式，无迁移链 | 中（G3） |
| 生命周期 | turn/step 显式事件 | loop 内隐式 | 中（G2） |

### 5.2 运行时

| 维度 | dsh | yy | 差距 |
|---|---|---|---|
| 审批 | seam + 四值 + ask/never + 审计对 | 审批 + 红线，无策略预设/机器决策 | 中（G4） |
| 沙箱 | 三模式 + 四后端 + full/partial | 两平台后端，无 enforcement 报告 | 中（G5） |
| 压缩 | seam + 锁 + 图片 offload | 单层摘要 | 中（G6） |
| 子代理 | 树 + 容量 + 深度 + 收件箱 | 只读 research | 大（G7） |
| 团队 | 任务 DAG + CAS | 无 | 大（G8） |
| 计划/目标/清单 | 三件套，均日志化 | 仅 plan 提示词 | 中（G9） |
| 后台/调度 | jobs + 7 种时间类型 | bash_async + 定时提示 | 中（G10） |
| 工具治理 | 86 工具 / 37 包 / 作用域注册 | 43 工具，扁平注册 | 中（G11） |

### 5.3 能力

| 维度 | dsh | yy | 差距 |
|---|---|---|---|
| LSP | 4 查询 | 无 | 中（G12） |
| 终端会话 | 持久 PTY 6 工具 | 无 | 中 |
| 文档/交付 | document/office-kit/deliverables/present | 无 | 中（G13） |
| 浏览器 | seam + 三提供方 | 内置 5 工具 | yy 更简单但不可换 |
| 电脑操作 | CUA + 应用授权 + cua-mcp | 内置 9 工具 | yy 缺授权模型 |
| 通信/语音 | IM/朗读/语音/翻译 | 无 | 低（非核心） |
| SDK/协议 | TS/Python SDK、ACP、API gateway | MCP server | 中（G14） |
| 遥测 | OTel + product-telemetry + token-meter | applog + audit（OTel 中间件在 `extensions.otel`，默认关） | 中（G15） |

### 5.4 工程

| 维度 | dsh | yy | 差距 |
|---|---|---|---|
| 测试规模 | 845,856 行测试 | 39,966 行 | 大（但 yy 有门禁） |
| 文档 | 1,067 篇 / 10 MB | 51 篇 / 1.66 MB | 大 |
| 可读性 | 1.87M 行，单人不可通读 | 48.6k 行，可通读 | yy 更好 |
| 安全姿态 | 自述未审计 | 有审计报告与红线 | **yy 更好** |
| 稳定性 | rc，明确破坏兼容 | 版本线自控 | yy 更稳 |

---

## 6. 十条准则逐条打分（yy 现状）

| # | 准则 | 打分 | 说明 |
|---|---|---|---|
| P1 | 日志即真相 | 🟡 60% | transcript 有持久化，但不是“事件 + 投影”模型；无法从日志重放一次请求的完整组装 |
| P2 | seam 三角色 | 🔴 20% | 只有 MCP 与沙箱算半个 seam；llm/tools/compaction 都是内置 |
| P3 | waterfall 拦截 | 🟡 35%（已过时，见更新注记） | hooks 只有 4 个生命周期，且仅 pre_bash 可阻断；2026-12-19 起新增 `pre_tool` 可阻断任意工具 |
| P4 | fail-closed | 🟢 90% | 审批拒绝即停；但缺 `unavailable` 与策略预设的显式语义 |
| P5 | 作用域注册 | 🔴 25% | 工具全局注册；子代理只读且不复用注册表 |
| P6 | 有界预算 | 🟡 60% | 每轮工具预算、token 窗口、成本上限都有；缺压缩锁与子代理容量 |
| P7 | 可回放可迁移 | 🟡 45% | 快照 `/undo` 强；但会话格式无版本迁移，压缩/计划不是日志事件 |
| P8 | 沙箱诚实 | 🟡 55% | 两平台后端可用；缺 `full/partial` 上报与三模式语义的统一表达 |
| P9 | 插件可逆 | 🔴 15% | 单体；扩展靠配置与内置包 |
| P10 | 文档与类型同源 | 🟡 50% | docs 门禁强（D0–D12），但没有生成的目录/图与类型校验 |

---

## 7. 缺口清单

| # | 缺口 | 影响 | 证据 | 优先级 |
|---|---|---|---|---|
| G1 | 无 seam/插件模型 | 换模型提供方、换沙箱后端、换压缩策略都要改内核 | `internal/` 直连 | P2 |
| G2 | 无事件溯源会话 | 无法精确重放“这次请求看到了什么”，评测与审计只能靠快照 | `internal/transcript` | **P0** |
| G3 | 无会话格式迁移 | 升级后旧会话可能读不了，或只能整包兼容 | 同上 | P1 |
| G4 | 审批缺策略预设与机器决策 | CI/无人值守只能靠 `--yes` 类开关，粒度粗 | `internal/approval` | **P0** |
| G5 | 沙箱缺 `full/partial` 与三模式 | 无法诚实告诉用户“这个平台只挡了一半” | `internal/ossandbox` | P1 |
| G6 | 压缩缺 seam/锁/图片省略 | 长会话只有一种摘要策略；图片一直占窗口 | `internal/compact` | P1 |
| G7 | 子代理只有只读 research | 无法并行改代码、无法隔离长任务 | `research.go` | P1 |
| G8 | 无团队任务板 | 多代理协作只能靠人 | 无 | P2 |
| G9 | 无 todo/goal（已过时，见更新注记） | 多步任务状态漂移；无“同会话目标” | 43 工具清单 | **P0** |
| G10 | jobs/schedule 弱 | 后台任务只有 bash_async；调度只有应用内提示 | `async.go`、`schedules.go` | P1 |
| G11 | 工具扁平注册 | 86→43 不是问题，问题是缺作用域与分组治理 | `internal/tools` | P2 |
| G12 | 无 LSP | 模型只能 grep，不能“跳定义/找引用” | 无 | P1 |
| G13 | 无文档/交付工具 | 不能生成 docx/xlsx/pptx 并渲染校验 | 无 | P2 |
| G14 | 无 SDK/ACP | 只能 MCP 单向暴露，不能被编辑器/IDE 驱动 | `yy mcp serve` | P2 |
| G15 | 遥测弱（部分过时，见更新注记） | 只有 applog/audit，无 OTel/token-meter/spill | `internal/applog` | P2 |

---

## 8. 采纳路线

### P0（2–4 周，低成本高杠杆）

1. **会话事件层（最小版）**：在 `internal/transcript` 之上加 `Event{Seq, Type, Payload}`，先覆盖 `user/message`、`assistant/message`、`tool/call|result`、`turn/start|end`；`deriveMessages()` 从事件投影，旧存储走兼容读。验收：任取一轮，能从日志重建发给模型的 messages 且与实际请求一致。
2. **todo 工具**：整表替换 + 每轮注入（照 dsh 的 `todo/write` 语义，3 状态、可选过时提醒）。验收：5 步任务不丢步。
3. **审批策略**：加 `ask | never` 与会话级覆盖；`never` 下改状态工具确定性拒绝，供 CI。验收：无人值守跑一轮不改磁盘。
4. **压缩事件化**：`compaction/start|summary|end` 三事件 + 互斥锁，先不做 seam。验收：压缩中途 kill 进程，下次打开能检测未配对 start。

### P1（1–2 月）

5. **沙箱诚实性**：统一 `read-only | workspace-write | danger-full-access` 三模式，后端上报 `full/partial`，UI 明示；Windows 额外可写根的行为与 dsh 对齐（进程忽略、文件工具执行）。
6. **压缩增强**：剪枝旧工具结果（首尾 3 行）→ 摘要 → 硬收敛；图片按位置省略并记录投影。
7. **子代理树**：从只读 research 扩到 `coder|research`，容量 `limit`、深度 `depthLimit`、delivery `parent|caller`、独立上下文；写操作仍逐次审批。
8. **jobs + schedule**：把 `bash_async` 升级为带 `job/registered|settled` 的 jobs；调度补 `every/daily/weekly/cron`（yy 已有部分）。
9. **LSP 工具**：4 个查询（定义/引用/实现/hover），stdio 宿主，按项目配置语言服务器。
10. **会话格式迁移**：给现有格式加版本号与 `vN→vN+1` 一跳迁移，拒绝未来版本。

### P2（按需）

11. **抽 5 个 seam**：`llm`、`tools`、`session`、`sandbox`、`compaction`——只抽这五个，不做 Cordis 插件树。
12. **ACP/SDK**：让编辑器能驱动 yy（ACP 是 dsh 与 Zed 等集成的入口）。
13. **遥测**：OTel span + token-meter + 大输出 spill 到文件。
14. **文档/交付**：present/document（渲染 + 重算）作为工具域补全。

### 明确不照搬

| dsh 做法 | 理由 |
|---|---|
| Cordis 全插件树（447 包） | 维护成本与 yy 团队规模不匹配；yy 需要的是 seam 不是插件市场 |
| Electron + Web + CLI 三端 | yy 已有 MyGo 原生桌面，双端会分裂体验 |
| 86 个工具全量 | 工具越多，模型选择成本越高；yy 43 个已覆盖主场景 |
| IM/朗读/语音/翻译/liveshare | 非 yy 核心场景，且各自需要独立权限模型 |
| 类型级 i18n 双语配对 | 工程收益真实，但需要专门工具链；yy 用 docs 门禁已够 |
| 未审计的安全实现 | dsh 自述“不得视为安全软件”；yy 的安全参考应继续用自身 `2026-12-19-security.md` |

---

## 9. 风险与未验证

1. **未实跑 dsh**：所有行为来自文档与源码；`dsh web` 未启动，86 个工具的实际手感未验证。
2. **rc 阶段**：v0.3.0-rc.4 明确“未来破坏兼容”；引用其设计要标注版本，不能假设稳定。
3. **事件溯源改造的工作量未评估**：yy 现有 transcript 与 UI 都读“消息列表”，改成“事件 + 投影”会牵动 UI、评测、压缩、导出。
4. **测试规模差距不可短期补齐**：dsh 845k 行测试对应 1.87M 行代码；yy 若按同比例需要 ~22k 行测试。
5. **Node 版本门槛**：dsh 要 Node 24.22+/26.13+，yy 机器虽有 Node 24，但并行跑 dsh 与本机 agent 会争资源。
6. **许可**：MIT，可参考可借鉴；但“参考架构”不等于“复制文档措辞”，本报告只提炼机制。
7. **安全结论不可迁移**：dsh 的沙箱/审批是“降低风险”而非“保证隔离”（原文），yy 的安全边界仍以 `2026-12-19-security.md` 与审计报告为准。

---

## 附录 A：工具面对照（节选）

| 域 | dsh（86） | yy（43） |
|---|---|---|
| 文件 | `read`、`write`、`edit`、`apply_patch`、`str_replace_editor`、`glob`、`grep`、`read_image` | `read_file`、`write_file`、`edit_file`、`rg` |
| 命令 | `bash`、`bash`（persistent）、`pwsh`、`pwsh`（persistent）、`terminal_*` | `bash`、`bash_async`、`run_script` |
| 会话控制 | `session_send_message`、`session_query` | `task_status`、`task_stop` |
| 计划/清单 | `exit_plan_mode`、`todo_write`（tool-todo 包） | `todos_*` 与 `mode_*` 在 `extensions.todo` / `extensions.plan` 里（默认关）；`/plan` 命令 |
| 提问/呈现 | `ask_user_question`、`present` | `ask_user` |
| 文档 | `document_convert`、`document_render`、`document_recalculate` | 无 |
| LSP | `lsp`（4 查询） | 无 |
| MCP | `list_mcp_resources`、`read_mcp_resource`、`list_mcp_resource_templates` | `request_tools`（网关） |
| 浏览器 | `stagehand_*`（6） | `browser_open/snapshot/screenshot/click/type/eval` |
| 桌面 | CUA（通过 `cua-mcp` profile 暴露） | `desktop_*`（9） |
| 通信 | `im_*`（8） | 无 |
| 代码执行 | `run_code`（PTC） | `browser_eval` |
| 插件 | `plugin_manager`、`plugin_market` | `skill_install`、`mcp_add` |

## 附录 B：引用位置

| 事实 | 位置 |
|---|---|
| 一切皆插件 / Cordis | `docs/architecture.zh.md`「Cordis」 |
| profile / bundle / patch | `docs/architecture.zh.md`「Profile 与组合包」 |
| 核心包与事件三域 | `docs/architecture.zh.md`「核心包」「事件」 |
| 轮次时序 | `docs/agent-lifecycle.zh.md`（Mermaid） |
| 日志即真相与迁移 | `docs/architecture.zh.md`「会话日志」 |
| 压缩 seam 与事件 | `docs/subsystems/compaction.zh.md` |
| 审批四值与策略 | `docs/subsystems/approval.zh.md` |
| 沙箱三模式/四后端/partial | `docs/subsystems/sandbox.zh.md` |
| 子代理容量与 delivery | `docs/subsystems/subagent.zh.md` |
| 团队任务 DAG | `docs/subsystems/agent-team.zh.md` |
| todo 语义 | `docs/subsystems/todo.zh.md` |
| goal / plan / jobs / schedule | `docs/subsystems/{goal,plan,jobs,schedule}.zh.md` |
| LSP 四查询 | `docs/subsystems/lsp.zh.md` |
| 浏览器/电脑操作 | `docs/subsystems/{browser-use,computer-use}.zh.md` |
| 工具目录（86 个） | `docs/tool-catalog.zh.md` |
| 安全声明 | `SAFETY.zh.md` |
| yy 43 工具 | `docs/generated/facts.md`「tools」 |
| yy 压缩/审批/hooks | `internal/compact/compact.go`、`internal/approval`、`internal/hooks/hooks.go` |