# Lody 调研报告：团队共享的 Coding Agent 工作空间（ACP 多机调度 + Loro 本地优先 + Rust daemon）

- 日期：2026-12-25
- 调研对象：`D:\github\Lody`（`LodyAI/Lody`，HEAD `21e4a41340` = 2026-12-25 01:37 +0000，4,486 commits，102 tags，Apache-2.0；GitHub API：2,026★ / 233 fork / 419 open issues / 6 watchers，2026-08-07 创建，size 376,423 KB，homepage lody.ai）
- yy 基线：`HEAD 031e4a7`（工作树有并行会话未提交改动，只读核对；facts.md 当前：生产 483 文件 / 92,896 行、测试 362 / 77,400、50 工具、1,585 Test）
- 证据等级：**实测**（本机命令/统计/探测原始输出）、**代码审读**（file:line / 目录规模）、**文档**（README / AGENTS.md / specs / site-docs 声明）、**推算**（估算）
- 说明：仓库共 12 个 git 子模块（原生 iOS/Android、8 个 ACP 扩展 + core、skills）在本地克隆中**全部未初始化**；未安装任何依赖，未运行任何测试。

## §0 结论（先看表）

| # | 问题 | 结论 | 证据等级 |
|---|---|---|---|
| 1 | Lody 是什么 | 面向**团队**的 coding-agent 共享工作空间：装一个自带 Node 运行时的 daemon 连接任意机器（笔记本/服务器/云 VM），通过 **ACP** 接入 Claude Code、Codex、Kimi、OpenCode、Devin、Grok、DeepSeek dsh、Pi、MiniMax Code 等，从桌面 / 移动 / 网页 / CLI 调度；会话可共享与实时交接、逐轮/全 session diff + 行级评论、PR/CI 与 GitHub/GitLab Review 线程、浏览器/模拟器预览 + 元素级批注、多 agent 跨会话协调（主 Agent 派生子会话并自动收回执） | 文档 + 代码审读 |
| 2 | 体量（实测） | TypeScript 生产 **4,547 文件 / 1,467,968 行**、测试 **1,349 / 756,720**；Rust `cli-rs` **935 文件 / 911,059 行**（24 crates，`#[test]` 1,849）；其中 `apps/cli` 生产 784 / 318,183、`packages/components` 2,449 / 783,226、`packages/shared` 362 / 133,172、`electron` 206 / 49,852；`mobile-capacitor` 48 / 5,124 TS + 38 Swift / 4,817；原生 iOS/Android 在子模块中（未计入） | 实测 |
| 3 | 架构骨架 | pnpm monorepo：`apps/cli` 是 Node/TS daemon（机器执行宿主 + relay + RPC + ACP/worktree 管理 + 内置 MCP + Automations + preview gateway）；`apps/cli-rs` 是**同名 Rust 重写**（CLI + daemon + app-server + 黑盒 conformance harness，spec 状态 draft，Node↔Rust A/B 对比）；`apps/electron` 桌面壳默认 local-only；`packages/*` 拆出 E2EE（6 个包，`e2ee-core` 40,375 行）、Loro/Flock/Roost CRDT（`loro-streams-rpc`）、iroh 原生传输、`turn-diff-store`、`genui`、`plugin-sdk`、`code-review-*`、`components/ui/views/shared/platform/cloud-api` | 代码审读（`specs/rust-cli-daemon-architecture.md`、`apps/cli-rs/README.md`） |
| 4 | 差异化核心 | ① **多机**：机器默认私有，Owner 显式共享；一次性配对令牌；macOS/Linux 可远程更新 daemon；② **多 Agent**：8 个 ACP 扩展子模块 + 文档称 11 个内置 AI Provider / 3 个 Claude 兼容预设 / 15 个官方 MCP 集成；③ **多 Agent 协调**：文档称 23 个内置 `lody_session_*` MCP 工具，链路深度上限 16，子会话自动收回 completion receipt 唤醒父会话；④ **本地优先协作**：Loro + Flock + Roost CRDT + E2EE 签名账本/密钥轮换 epoch/后量子签名 + iroh 传输；⑤ **共享上下文**：Today 大纲笔记、Agent Roles、Prompt Shortcuts、Automations、静态分享与实时交接 | 文档 + 代码审读 |
| 5 | 对 yy 最值钱的东西 | ① **ACP 多 Agent 接入**的完整产品先例（yy 只有 OpenAI 兼容 + 自研 agent）；② **permission-requests 交互规范**（单一 live 面、composer 尺度、拆分按钮、建议答案、原词不改写、已答留一行/撤回不留——与上一份 alma UI 报告结论互证）；③ **逐轮/全 session diff + 行级评论 + 发回 chat/PR**；④ **preview 元素级批注回传 + 响应式视口 + cookie 导入 + 模拟器预览**；⑤ **GenUI**（```` ```genui ```` 围栏、声明式组件、宿主状态、流式部分编译、模型不产出可执行 Web 代码）；⑥ **Agent Role / Prompt Shortcut / Today / Lody Memory（SOUL.md + MEMORY.md + 6 个 `lody_memory_*` 工具）**；⑦ **`npx lody review` 单文件 HTML 审查报告**；⑧ 工程文化：Specs + Agent Notes（1,923 篇 implemented）+ 139 份分层 AGENTS.md + 边界检查脚本 + conformance A/B + 1000 行社区 PR 上限 | 代码审读 + 文档 |
| 6 | 本机 Windows 实测 | Node v24.16.0 / pnpm 12.21.0 / cargo 1.98.1；**无 node_modules**、12 个子模块未初始化。`cargo test -p lody-kernel` 3 分 01 秒后 **exit 101**：git 依赖 `loro-dev/loro-repo` rev `c1bc774…` 拉取失败（需认证/找不到 rev），未进入编译；`node --test scripts/glob-abort.test.mjs …` **exit 1**：缺 `packages/shared/node_modules`。仓库工作树保持干净 | 实测 |
| 7 | 与 yy 的关系 | 定位不同：Lody 是**团队 + 多机器 + 可选云**的控制平面，功能大多以「账号/后端/daemon/协作者」为前提；yy 是**单用户本地** Windows 开发者 agent。可直接落地的借点是**单机也能成立**的交互与协议层（ACP、permission UX、diff 评论、preview 批注、genui、roles、review 报告）；**不借** E2EE 工作区/CRDT/iroh/团队账号/Electron 壳/Rust 重写 | 对照（§4） |

## §1 仓库速览

| 项 | 值 | 证据等级 |
|---|---|---|
| 仓库 / 版本 | `LodyAI/Lody`，Apache-2.0；根 `package.json` name `lody` v1.0.0（private）；`apps/cli` 与 `apps/electron` v**0.113.1**，而 `apps/cli-rs/bins/lody` v**0.121.0**、最新 tag `nightly-0.125.0-nightly.7`——版本口径不一致，原因未查 | 实测 |
| 社区（GitHub API） | 2,026★ / 233 fork / 419 open issues / 6 watchers；`created_at` 2026-08-07T02:09:16Z、`pushed_at` 2026-12-25T01:53:18Z；language TypeScript | 实测（API） |
| 提交 / 标签 | 4,486 commits；首提交 `chore: prepare public source history [risk:high]`（2026-08-07）；最近 `#5196`；102 tags；近期 release 多为 `mobile-uniffi-*`（5 资产）与 `nightly-*`，发布物在 lody.ai/download 而 GitHub 不传安装包（README:160-168） | 实测 |
| 目录（体积） | `packages` 88.2 MB、`apps` 79.2 MB、`site-docs` 51.1 MB、`.agents` 14.7 MB、`locales` 6.8 MB、`specs` 2.8 MB、`e2e` 1.0 MB | 实测 |
| 应用 | `apps/cli`（Node/TS daemon，src 含 agent / android-emulator / automations / bot / commands / device-preview / ios-simulator / lib / mcp / memory / monitor / orchestration / platform / plugins / preview / session）、`apps/cli-rs`（Rust，24 crates）、`apps/electron`（桌面壳）、`apps/mobile`（原生 iOS/Android 子模块 + docs/shared）、`apps/mobile-capacitor` | 实测 |
| 运行要求 | Node `>=22.23.4 <23 \|\| >=24.22.1 <25 \|\| >=26.12.1 <27`（engines + devEngines 强约束）；pnpm 12.21.0；Rust `rust-version = "1.91"` | 代码审读 |
| 文档体系 | `specs/` 282 篇（139 篇带 `.zh`）；`.agents/notes` 1,923 篇 implemented（非中文 974）+ 42 proposed + 20 rejected + 32 archived；**139 份 AGENTS.md**；`site-docs` 368 篇 md/mdx = **8 语言 × 46 篇**；`locales/`；`CHANGELOG.md` 399 KB | 实测 |
| CI / 测试 | 29 个 workflow：`ci.yml`（25 KB）、`nightly-cloud.yml`（63 KB）、`release-clients.yml`（88 KB）、`publish-{electron,android,ios,ios-native,mobile-uniffi,daemon-rs,daemon-sea,cli-existing}.yml`、`e2e-{smoke,daily,scout,acceptance}`、`e2ee-acceptance`、`rust-lody-rs`、`macos-product-tests`、`pr-policy`/`pr-scope` 等；`e2e/src` 106 文件 + `e2e/journeys`（3 文件：registry + schema） | 实测 |
| 许可与边界 | Apache-2.0；`THIRD_PARTY_NOTICES.md` 232 KB；公开源只含 `apps/{cli,electron,mobile}` 及其 packages，**排除托管后端、计费/运维配置、私有 Web 源码**（`AGENTS.md:90-96`）；不得依赖 `@lody/convex` 或私有包（`AGENTS.md:93-95`） | 文档 |

### 1.1 子项目规模（实测，总行数含空行，排除 node_modules/target/dist）

| 区域 | 生产文件 | 生产行 | 测试文件 | 测试行 |
|---|---:|---:|---:|---:|
| `apps/cli`（TS） | 784 | 318,183 | 414 | 284,738 |
| `apps/cli-rs`（Rust） | 935 | 911,059 | —（`#[test]` 1,849 处） | — |
| `apps/electron`（TS） | 206 | 49,852 | 9 | 3,676 |
| `apps/mobile-capacitor` | 48（TS） | 5,124 | 8 | 5,146 |
| ↳ 同目录 Swift / Kotlin | 38 / 1 | 4,817 / 194 | — | — |
| `packages/components`（TS/TSX） | 2,449 | 783,226 | — | — |
| `packages/shared` | 362 | 133,172 | — | — |
| `packages/e2ee-core` | 183 | 40,375 | — | — |
| `packages/e2ee-client` | 43 | 22,192 | — | — |
| `packages/ui` | 91 | 20,266 | — | — |
| `packages/e2ee-lab` | 79 | 17,463 | — | — |
| `packages/loro-streams-rpc` | 23 | 14,971 | — | — |
| `packages/views` | 70 | 12,384 | — | — |
| `packages/code-review-helper` | 40 | 11,209 | — | — |
| `packages/client-e2ee` | 19 | 8,984 | — | — |
| 其余 `packages/*`（turn-diff-store、cloud-api、genui、platform、plugin-sdk、e2ee-machine-sharing、cli-supervisor、ignore） | — | 约 20,000 | — | — |
| **全仓 TS/TSX**（apps+packages+scripts+e2e） | **4,547** | **1,467,968** | **1,349** | **756,720** |

Rust `cli-rs`（935 文件 / 911,059 行）24 crates 中最大的：`runtime` 294 文件 / 319,124、`lody-client` 109 / 133,817、`backend` 70 / 60,026、`entry` 75 / 54,726、`engine` 61 / 51,161、`lody-mobile-uniffi` 36 / 45,617、`lody-agent` 46 / 37,443、`lody-mobile-projection` 18 / 24,047、`worktree` 20 / 20,512、`sqlite` 19 / 18,977、`sandbox` 2 / 1,243（QuickJS CodeMode 条件求值器）、`kernel` 17 / 8,461（纯确定性状态机）。

## §2 架构拆解

### 2.1 `apps/cli`（Node/TS daemon）与 `apps/cli-rs`（Rust 重写）

- `specs/rust-cli-daemon-architecture.md:7-30`：`apps/cli` 同时是机器的执行宿主、本地/云端协作文档 relay、本地与远程 RPC server、ACP 进程与 worktree 管理器、内置 MCP server、Automations 宿主与 preview gateway。问题分两类：**与语言绑定**（Node 单线程事件循环 + Loro/Flock 的 WASM 内存上限，把一个 daemon 拆成 watchdog、Worker、HTTP MCP host、4 类 Code Collab worker 和若干包装进程）；**与语言无关**（会话状态散落在 `MessageHandler` / `SessionExecutionService` / `SessionDispatchWatcher`；一个用户动作在 CLI 命令、MCP 工具、本地控制、远程 RPC 各实现一遍；三类输入路径互相竞争）。Spec 决定**先分职责、语言第二**。
- `apps/cli-rs/README.md:5-24`：`bins/lody`（CLI/daemon 组合根，默认纯本地，`--features connected` 才链接后端）、`bins/lody-app-server`（桌面常驻单进程后台，三角色隔离 + JSON-RPC 2.0 + 二进制帧路由 + schema codegen）；`env`（所有环境变量名唯一来源，clippy 强制）、`ports`（纯端口 trait）、`kernel`（零 I/O 零时钟零 async 的确定性状态机）、`app`（统一命令/查询接口与调用者授权）、`runtime`、`entry`（CLI/MCP/local IPC/remote RPC 投影）、`sqlite`、`sandbox`、`lody-agent`（ACP over stdio + 托管 runtime 安装器）、`worktree`（含 LTD1 v2 FastCDC 内容寻址 TurnDiffStore）、`engine`（`loro-repo-engine`/`flock-rs`/`loro` 适配）、`backend`、`scripted-acp`（确定性 ACP 替身）、`conformance`（单目标运行 + A/B 基线-vs-候选 + Node→Rust→Node 共享目录交接）。
- **Code Collab v3**（`specs/code-collab-v3.md:6-25`、`apps/cli-rs/README.md:26-80`）：目录/文件/Turn diff 全部改**分页**（每个请求与响应各 ≤ **262,144 字节**；区块 ≤ 64 KiB），打开文件只取可见字节；保存冲突时客户端保留草稿，只在用户要对比时拉磁盘版本；大文件 `save(begin/put/commit)` 分阶段，回包丢失用 save ID 查询。Node 保留旧协议并 opt-in 只读 v3；E2EE 工作区只有 Rust daemon 提供 v3（`query/read/save` 保留给机器所有者，`diff/diff-read` 跟 `sessionRead` 授权）。
- `specs/remote-diff-delivery.md:1-8`：看另一台机器 diff 的成员只收到其打开文件所需内容，并复用未变内容；daemon 仍是必要（渲染层缓存不提供离线 diff 服务）。

### 2.2 本地优先与 E2EE

- `specs/e2ee-foundations.md:1-6`：状态 **approved**，含后量子签名与可检查点账本（whitepaper 0.21）、X-Wing HPKE / Snapshot v6、移动端种子交接、签名执行意图（signed execution intent）、机器共享增量；多次由 owner（`zxch3n`）审批并保留 approval 记录。
- 技术分层（`specs/unified-rust-engine-architecture.zh.md` 术语表）：三种 CRDT——`LoroDoc`（文档/富文本）、`Flock`（键值目录表：工作区与机器元数据）、`Roost`（只追加流式历史：对话消息）；Durable Streams（`loro-streams`）只存转加密字节流；**数据面**做逐帧加解密签名（`LSCE v2` + `content-v1`），**控制面**做成员准入、设备配对、密钥轮换与恢复；公开签名的 Permission Ledger + Epoch（移除成员/换钥即升级代次）；`ExecutionIntent`（发往机器的消息/审批/定时任务附设备签名与账本链头）与 machine-sharing（机器主人复合签名的“允许团队用我机器上哪些项目”策略）；`lody-app-server` 类似 Codex App Server 的单一 Rust 后台；UniFFI 编成 iOS XCFramework / Android `.so`。
- 规模：`packages/e2ee-core` 183 文件 / 40,375 行、`e2ee-client` 43 / 22,192、`e2ee-lab` 79 / 17,463（对抗性使用方与持久化探针）、`client-e2ee` 19 / 8,984、`e2ee-machine-sharing` 8 / 1,578、`loro-streams-rpc` 23 / 14,971、`iroh-native`、`turn-diff-store` 11 / 3,262。

### 2.3 Agent 接入、协调与权限

| 面 | 内容（证据） |
|---|---|
| ACP 扩展 | 9 个子模块目录：`acp-extension-{core,claude,codex,kimi,grok,dsh,pi,devin,minimax-code}`（`.gitmodules`，本地未初始化）；`apps/cli/package.json:95-100` 依赖 codex/devin/grok/minimax-code 等 workspace 扩展；`apps/cli/src/agent/` 含 `agent-client.ts`（156 KB）、`acp-authentication.ts`（68 KB）、`acp-runner.ts`（41 KB）、`acp-binary-manager.ts` 等；文档 `ai-providers` 称 **11 个内置 AI Provider + 3 个 Claude 兼容预设**，`mcp` 称 **15 个官方一键 MCP 集成**，`acp-feature-support` 提供 ACP 能力对照表 |
| Provider 配置 | `agent-account-profiles` / `codex-account-profiles` / `machine-owned-agent-config` / `magpie-provider-import` / `provider-quota-overview`（specs 列表） |
| 多 Agent 协调 | 文档 `session-orchestration`：**23 个公开内置 MCP 工具**；投递模式 `queue` / `steer` / `interrupt`；`specs/session-orchestration.md:7-16` 链路深度上限 **16**，超限 `CHAIN_DEPTH_EXCEEDED` 不可重试；completion receipt 不增加 hop；`guides/agent-collaboration`：子会话折叠在父会话下、不产生未读噪音、子会话结束时自动把 receipt 送回父会话唤醒、Stop 可暂停整棵委派树、`@role` 冻结该次运行配置 |
| 权限请求 | `specs/permission-requests.md:10-30`：**单一 live 面**（替代 composer 的提示条，对话里只显示 “Waiting for your answer”，答后留**一行记录**，请求撤回则不留）；标题/理由/选项用**服务商原词**不重写；命令完整显示含目录；标记**建议答案**（`defaultToNo` 或 ACP 拒绝在前→首个一次性拒绝；否则首个一次性允许；「always」永不作为建议）；composer 尺度而非对话框：**拆分按钮**（拒绝一族 / 允许一族，各自主按钮=一次性答案，带「不再询问」「封禁该 host」等长期选项的菜单）；过长时退化为菜单触发器；方向键在答案间走、Enter/Space 激活；provider 选项不得合并改写 |
| Agent Roles / 记忆 | `guides/agent-roles`：一次保存 机器+Provider+模型+推理强度+权限+默认指令+Memory，`@alias` 与 description 可被 agent 发现，按次冻结；`specs/lody-memory.md`：Markdown 仓库 `SOUL.md` + `MEMORY.md`，仅 Bot 挂载（普通 Role 会话用外部记忆 provider），6 个 `lody_memory_*`（list/read/search/write/move/delete）内置 MCP 工具，MEMORY.md 以**有界转义数据**注入而非可信指令，跨成员请求只读 |
| 会话工具 | `README.md:109-113`：Agent 可创建/复用其他会话、读状态与历史、追加指令、取消运行中工作、取回结果；`/session` 类 `@` 引用；`specs/session-relations` 区分 Tab 与独立 Session；`session-goal-control`（持久目标）、`session-worktree-lifecycle`、`session-sharing`（静态分享：选定会话快照，`Update deployment` 原子替换不改链接；捕获时剔除终端句柄、权限请求、运行时 ID、diff 记账、发送配置等） |

### 2.4 工作区功能面（来自 `site-docs/content/docs/en` 46 篇 + specs，文档等级）

| 面 | 能力摘要 |
|---|---|
| 会话与调度 | `session`（fork、tabs、side panels、detached windows、会话中途换 agent）、`agent-collaboration`、`agent-roles`、`session-handoff`（实时交接 / 公开只读链接 / 图片 / Markdown 四种分享）、`team`（Owner/Admin/Member 权限、资源可见性矩阵、成员会话过滤、用量、导入导出） |
| Diff / 代码审查 | `diff-viewer`：每轮结束自动对比并显示变更摘要，点文件直达 hunk；右侧 Changes 全 session；Unified/Split；**行级评论**（Markdown），可发回 chat 或同步到 GitHub PR / GitLab MR；`lody-review`：`npx lody review` 把结构化 `.review.md` 变成**单文件自包含 HTML**（file:// 打开、本地只读、无需账号，P0/P1/P2 分级） |
| 预览 | `preview`：Browser Preview（本地 dev server 直连、可编辑 URL、**导入本地浏览器 cookie** 复用登录、响应式视口、**元素级视觉批注直接发回 chat**、可选 tunnel 分享）、iOS Simulator / Android Emulator 实时交互预览（并排/浮窗）；`preview-annotation-availability`：批注运行时缺失/被阻断时不能遮挡页面或误报加载失败；`quick-tunnel-preview` |
| 文件与编辑 | `file-list`（项目/会话文件浏览、搜索与快速打开、Markdown/SVG/CSV/PDF/Office/媒体预览、发送文件、在编辑器打开）、`file-attachments`（附件选择器、拖拽、粘贴）、`mention`（`@` 与 `$` 引用文件/会话/Role/Issue/PR/Skill/草稿附件） |
| 生成式 UI | `genui`：```` ```genui ```` 围栏 + 内联标签；`packages/genui` 9 文件 / 2,451 行，无 React/DOM 的 `UiNode` 解释器 + `SurfaceState` 宿主状态；流式**部分编译**（只有闭合节点才挂载）；`specs/generative-ui.md`：组件是 Lody 自己的、状态属于宿主、模型永不产出可执行 Web 代码 |
| 自动化 | `automations`：任意真实状态变化触发会话（HTTP 服务、本地命令、长时间构建、会话事件）；`scheduled-tasks`（带执行账本 `schedule_runs`/`schedule_cursors`，agent 可提议/暂停，发送到远端）；`scheduled-task-permissions` |
| 其他 | `today-notes`（按日大纲笔记，节点可引用会话并显示实时状态，可一键转 agent 任务）、`prompt-shortcuts`（`/command` 可带 `@file/@role`，按 Project/Machine/Agent 范围）、`slash-commands`（Desktop Slash Command Hub，英/中/拼音）、`terminal`（最多 8 个交互终端标签，自动 worktree 工作目录，VS Code 主题）、`notification`、`usage-and-quota`（上下文、token/费用估算、订阅配额）、`device-resource-monitoring`（停止失控/空闲常驻 ACP 进程并保留历史）、`keyboard-shortcuts`（命令面板）、`plugin-system`（内部扩展点 + 工作流分享，**取代第三方可执行插件平台提案**） |

### 2.5 工程文化（值得单独看）

| 机制 | 内容（证据） |
|---|---|
| 规则分层 | 139 份作用域 `AGENTS.md`；根 `AGENTS.md:5-70` 要求“读目标路径的祖先与作用域 AGENTS → Specs → `.agents/docs` → 模块 README/notes；**维护即读**（发现的过时/失链文档在同一 PR 修）”；绑定规则必须是完整句子，超过字数上限就迁移主题或申请提高上限，**不许压成碎片**（`AGENTS.md:67-69`） |
| Spec / Note 分层 | `AGENTS.md:45-54`：Spec 表达意图、docs 解释实现、notes 记录决策；**不许改 Spec 来迁就 bug**；普通修复不需要新 Spec；只有持久理由才写 Agent Note，新 note 跑“取代检查”。实测 282 specs、1,923 implemented notes（多为 en+zh 成对） |
| 测试纪律 | `AGENTS.md:140-151`：显式信号、注入时钟、假计时器、确定性夹具，禁真实 sleep/墙钟竞争/网络/机器负载；断言可观察行为而非 mock 调用次数；**删除浅测试**（源码字符串/正则断言、仅 mock 调用、重复测试），测试真实边界与失败；不因追求数量而丢行为覆盖 |
| 边界检查 | `package.json` 脚本：`check:public-boundary`、`check:platform-boundaries`、`check:cli-process-boundary`、`check:local-loro-writer-boundary`、`check:operation-inbox-boundary`、`check:legacy-cloud-access`、`check:external-boundary-decode`、`check:code-collab-imports`、`check:effect-presence-boundary`；`check` 汇总；`test:ci` 分脚本、site-docs、components、cli、rest、electron 六段并行 |
| 产品原则 | `AGENTS.md:112-119`：每个客户端对已确认动作**立即响应**（同一次交互关闭弹层、显示选中态、绝不为等远端而锁界面；失败回滚并无模态报错、输入可重试；只有必须原地等待的步骤才等待且可关闭）；`AGENTS.md:158-163`：**工具只传用户请求与 agent 查不到的事实**，不追加用户未要求的工作流/审查/提交指令（避免每次投递都去带偏或重复 agent 工作）；`AGENTS.md:164-168`：界面安静自解释，不做常驻说明段落，输入框尺寸随内容，用设计系统令牌 |
| 审查与贡献 | `AGENTS.md:170-179`：Codex Review 只报 P0/P1、安全优先；P0 = 可利用安全/泄密/授权绕过/数据丢失/边界破坏，P1 = 可能随发布损坏或持久契约违反；`CONTRIBUTING.md:19-27`：社区 PR **≤ 1000 改动行**，超过先开 Issue，维护者可指派；超过 1000 行直接关是审查容量声明 |
| 版本与发布 | `README.md:160-168`：推 `vX.Y.Z` tag 生成同步所有 `apps/*/package.json` 版本的草稿 PR，再发 GitHub Release，**不上传安装包/自动更新文件**；`release-please` 清单 + prerelease 两套；`nightly-*`、`mobile-uniffi-*` 独立 tag；`AGENTS.md:79-86` 生命周期代码向原生 **Effect v4** 迁移，小型迁移随修同行 |
| 文档与国际化 | `site-docs` 8 语言 × 46 篇同构；`specs` 成对 `.zh.md`（139 篇）；`pnpm run docs status` 开场、`docs check` 收尾；`AGENTS.md:56-64` 强调 check 与翻译既不代表正确也不代表批准 |

## §3 本机 Windows 实测（2026-12-25）

环境：Windows 10 x64；Node v24.16.0，pnpm 12.21.0，cargo/rustc 1.98.1；仓库 `D:\github\Lody`，`git status` 干净，`git submodule status` 显示 12 个子模块全部带 `-` 前缀（未初始化）。

| 测试 | 命令 | 结果 | 证据等级 |
|---|---|---|---|
| 依赖状态 | `Test-Path node_modules` / `apps\cli-rs\target` | 均为 False（未安装/未构建） | 实测 |
| Rust 单元测试 | `CARGO_TARGET_DIR=%TEMP%\lody-target cargo test -p lody-kernel --manifest-path apps\cli-rs\Cargo.toml` | **3 分 01 秒后 exit 101**：`failed to get loro-e2ee as a dependency of package lody v0.121.0`；`unable to update https://github.com/loro-dev/loro-repo?rev=c1bc774…`（git 提示 `could not read Username for 'https://github.com'` / rev not found），未进入编译 | 实测 |
| 脚本测试 | `node --test scripts/glob-abort.test.mjs scripts/run-local-check.test.mjs scripts/repository-files.test.mjs` | **exit 1**（10.5 s）：`ENOENT … packages\shared\node_modules`（需要先 `pnpm install`） | 实测 |
| 未做 | `pnpm install`、任何 vitest、桌面/移动构建、e2e | 体量与时间不允许，未验证 | 未验证 |

**结论**：本机克隆**无法直接运行测试**——TS 侧缺依赖安装，Rust 侧卡在 git 依赖拉取（其 `loro-repo` rev 需要认证或已不可取），子模块内容也缺失。所有功能结论只能依据文档与源码审读。

## §4 yy 现状 × Lody 对照

yy 数字来自 `docs/generated/facts.md`（生产 483 文件 / 92,896 行、测试 362 / 77,400、50 工具、1,585 Test）；yy 能力来自 `README.md` 与 `internal/` 清单。

| # | 能力面 | Lody（HEAD `21e4a41340`） | yy（HEAD `031e4a7`） | 判定 / 差距 |
|---|---|---|---|---|
| 1 | 定位 | 团队共享 coding-agent 工作空间 + 多机调度 + 可选云；桌面/移动/Web/CLI 四入口 | 单用户本地 Windows 开发者 agent + Android 遥控 + headless | **不同赛道**；Lody 的能力大多以团队/多机/云为前提 |
| 2 | Agent 接入 | **ACP 多 Agent**：8 个扩展子模块（Claude Code、Codex、Kimi、Grok、dsh、Pi、Devin、MiniMax Code）+ 内置 Lody Agent/dsh/devin/pi/dimcode 等；文档称 11 内置 AI Provider + 3 Claude 兼容预设；`acp-feature-support` 能力对照表 | 仅 OpenAI 兼容端点 + Microsoft Agent Framework for Go + 7 个服务商预设（OpenAI/DeepSeek/Qwen/Kimi/GLM/SiliconFlow/OpenRouter） | **P1 最大差距**：ACP 是把手头所有 CLI agent 接进来的最短路径；Lody 的扩展包拆分与能力矩阵可作设计蓝本 |
| 3 | 多机 / daemon | 任意机器装 `lody` daemon（自带 Node 运行时 + SHA-256 校验 + 登录/配对令牌 + 开机自启 + macOS/Linux 远程更新）；机器默认私有、Owner 显式共享；`lody machine restore-id` 离线恢复身份 | 单机；`yyrelay` + Android 遥控；无多机调度/无 daemon 集群 | **不借**（yy 单机），但“配对令牌一行命令 + 安装器自带运行时”对 yy 远程接管体验有参考 |
| 4 | 移动端 | 原生 iOS（Swift）/ Android（Kotlin Compose）子模块 + Capacitor 版；通知、批审批、看 diff、**iOS Live Activities** 实时活动里直接批权限 | Android 遥控端（Go+MyGo）可看会话/流式/审批/`ask_user`/截图；无 iOS、无推送、无 Live Activity | 差距在 iOS/系统级推送/Live Activity；yy 的自托管 Tailscale/CF 方案 Lody 文档未提 |
| 5 | 多 Agent 协调 | 23 个 `lody_session_*` MCP 工具；`queue/steer/interrupt`；链路深度 ≤16；completion receipt 自动唤醒父会话；子会话折叠在父行下且不产未读；`@role` 冻结；`@session` 引用 | `internal/orchestrator`（任务契约/DAG/状态机）+ 只读 `research`/`fanout`；无跨会话委派/无自动回执 | **P1**：yy 已有编排基础，可借“子会话折叠 + 角色冻结 + 回执唤醒 + 链深上限”四条规则 |
| 6 | Diff / Review | 每轮摘要 + 全 session Changes + Unified/Split + **行级评论（Markdown）发回 chat / 同步 GitHub PR / GitLab MR** + PR/CI 与 review 线程；`npx lody review` 单文件 HTML（P0/P1/P2） | Diff 面板（逐文件版本时间线、任意两版对比、minimap、undo、只读 git diff）；无行级评论、无 PR/CI 面板 | **P0 小**：行级评论 + 发送到对话（纯本地、不动 git 写路径）；`lody review` 风格 HTML 报告可作 `/review` 产物（yy 已有 `/review`） |
| 7 | 预览 / 批注 | 浏览器预览（本地 dev server、编辑 URL、**导入本机浏览器 cookie**、响应式视口、**元素级视觉批注回传 chat**、可选 tunnel）；iOS Simulator / Android Emulator 实时预览 | WebView2 右面板 6 工具（同一页面）+ Artifacts 预览（Untrusted WebView + CSP） | **P1**：元素级批注回传 + 视口切换对 yy 的 WebView2 面板可直接做；cookie 导入涉及安全需先设计；模拟器预览依赖移动开发，P2 |
| 8 | 生成式 UI | ```` ```genui ```` 围栏 + 内联标签；声明式组件目录；`SurfaceState` 宿主状态；流式部分编译；**模型不产出可执行 Web 代码**；`packages/genui` 9 文件 / 2,451 行 | Artifacts 预览 HTML/SVG（沙箱 iframe/Untrusted WebView + CSP）；无声明式组件协议 | **P1**：与 yy 既有「生成式界面选 A2UI 声明式侧」的判断一致；Lody 的 `@lody/genui` 是一份可对照的声明式运行时实现 |
| 9 | 记忆 | `lody-memory`：Markdown 仓库 `SOUL.md` + `MEMORY.md`，仅 Bot 挂载，6 个 `lody_memory_*` MCP 工具（限绑定仓库，无 repository 选择器）；跨成员请求只读；MEMORY.md 以**有界转义数据**注入 | `~/.yy/memories/` Markdown（global/project）+ 4 KB 索引 + `worklog` + AND 扫描；明确不建向量库 | 方向一致（都在 Markdown + 索引）；可借「**数据不信任**（有界转义注入）」与「读写工具分离」 |
| 10 | 权限请求 UX | **composer 尺度**的单一 live 条：拆分按钮 + 建议答案 + 服务商原词 + 菜单收纳长期选项 + 答后一行记录/撤回无记录 + 方向键/Enter | 470px 居中模态：影响三行 + diff 预览 + 三模式 + 风险 + once/session/always 单选 + 签名规则 + 红线 | **P0**（与 alma UI 报告结论互证）：借「答后一行记录」「建议答案」「长期选项收进菜单，不占主按钮」「原词不改写」；yy 的授权模型更强，保留 |
| 11 | 自动化 / 计划 | Automations（HTTP 服务/本地命令/构建/会话事件触发）+ Scheduled Tasks（执行账本、agent 可提议/暂停、跨机发送） | `/schedule add every\|daily` + 签名文件 + 仅运行中触发 | 差距在**外部事件触发**与执行账本/暂停语义；yy 可先加“本地命令/文件变化触发” |
| 12 | Roles / 快捷指令 | Agent Roles（机器+Provider+模型+推理+权限+默认指令+Memory 的 `@alias` 预设）；Prompt Shortcuts（`/command` 带 `@file/@role` 与作用域）；Today 笔记（节点引用会话、转任务） | 7 个 provider 预设 + 自定义命令（静态文本）+ Skills `@` 引用文件 | 可借「Role = 完整运行配置包 + 描述供 agent 发现」；Prompt Shortcuts 的作用域机制 |
| 13 | 安全 / 隐私 | E2EE 工作区（签名账本/epoch/PQ 签名/iroh）、机器共享策略、ExecutionIntent、默认 local-only 桌面构建、本地遥测硬禁用、公开/云端边界检查脚本 | OS 沙箱 + 能力位审批 + 12 类红线（112 条用例） + PII 外发审批 + 签名规则 + 哈希链审计 | 威胁模型不同：yy 强在**本机执行隔离**，Lody 强在**多人多机数据边界**；yy 不借 E2EE/CRDT |
| 14 | 工程体系 | 282 specs + 1,923 notes + 139 份 AGENTS.md + 9 个边界检查脚本 + conformance A/B + 29 workflows + e2e journeys + 1000 行 PR 上限 + Effect v4 迁移 | `internal/archtest` 文档/预算门禁 + golden eval + 356 测试文件；有 `/handover` 与 docs 登记 | 双方都重视门禁；Lody 的「Spec/Note/docs 三分 + 维护即读 + 删除浅测试 + 边界检查脚本」可对照 yy 的 docs-governance 做一次缺口检查 |

## §5 可借项与不借项

### P0（单机可落地、与已有结论互证）

1. **权限请求交互规范落地**（`specs/permission-requests.md`）：在 yy 现有 `approvaldialog_view.go` 之外或之上补四条：答后留一行记录（含所选答案与时间）、建议答案标记（不把「始终允许」作为建议）、长期选项收进子菜单、拒绝理由/原词不改写。与上一份 alma UI 报告“决策回执行/风险 pill”同向，可合并成一份设计方案。
2. **diff 行级评论 + 发回对话**：在 yy 的 Changes 面板（`diffview.go`/`difflist.go`）加行级 Markdown 评论，一键把评论线程作为引用发到 composer（纯本地只读路径，不触碰 git 写操作）。
3. **ACP 接入可行性评估**：对照 Lody 的 8 个扩展 + `acp-feature-support` 能力表，评估 yy 作为 ACP 客户端接入 Claude Code / Codex / Kimi 等外部 agent 的成本（认证、权限映射到 yy 审批/红线、会话恢复、Windows 兼容），先出设计不写码。

### P1（有价值但需设计/实验）

4. **预览元素级批注回传**：WebView2 面板加“点选元素 → 截图/坐标/选择器/文本 → 回到输入框引用”，以及桌面/移动视口切换；cookie 导入与 tunnel 分享单列安全评估。
5. **GenUI 声明式围栏**：参考 `packages/genui` 的 `UiNode` + `SurfaceState` + 流式部分编译，为 yy 的 Markdown 渲染加 `genui` 代码块白名单组件（不执行模型代码）。
6. **多 agent 协调最小规则**：链深上限、角色冻结、完成回执自动唤醒、子会话折叠/静默（落到 yy 的 `orchestrator`/`research`）。
7. **Agent Role 预设包 + Prompt Shortcut 作用域**：把 yy 的 7 个 provider 预设 + 自定义命令 + skills 组合成一个可被模型发现的 `@role` / `/command` 体系。
8. **`/review` 单文件 HTML 报告**：参考 `npx lody review`，把 yy `/review` 输出成自带样式的 HTML（file:// 可开、只读）。

### P2（观望或明确不做）

9. 外部事件触发的 Automations（HTTP/本地命令/构建/session 事件）+ 计划执行账本；Today 大纲笔记；iOS Live Activities/系统推送；多机 daemon 与远程更新；团队工作区/分享链接/图片分享；模拟器预览。
10. **不借**：E2EE 工作区（签名账本/epoch/PQ 签名/iroh 传输）、Loro/Flock/Roost CRDT 与云端 Durable Streams、团队账号/计费/后端、Electron 壳、Rust 重写 daemon（24 crates / 91 万行，yy 是 Go 单二进制）、Effect v4 迁移。

## §6 未验证项

1. **未安装依赖、未跑任何测试**：TS 侧无 `node_modules`（唯一 `node --test` 尝试因缺 `packages/shared/node_modules` 失败）；Rust 侧 `cargo test -p lody-kernel` 3 分 01 秒后因 git 依赖 `loro-repo@c1bc774…` 拉取失败（需认证/找不到 rev）exit 101。
2. **12 个 git 子模块全部未初始化**：原生 iOS/Android（`LodyAI/lody-ios`、`LodyAI/lody-android`）、8 个 ACP 扩展 + core、`LodyAI/skills` 的内容与行数均未计入、未审读。
3. 未运行 Electron 桌面 App、移动端、Web、CLI；所有 UI/交互（权限条、预览批注、diff 评论、GenUI 等）来自 site-docs 与 specs 的声明，未实机核对。
4. 未逐篇读 282 specs / 1,923 notes；只抽读了 rust-cli-daemon、unified-rust-engine、code-collab-v3、e2ee-foundations、session-orchestration、session-sharing、permission-requests、generative-ui、lody-memory、plugin-system、remote-diff-delivery、today-outline、session-goal-control 等。
5. 版本口径不一致（apps 0.113.1 vs cli-rs bins/lody 0.121.0 vs tag nightly-0.125.0-nightly.7）原因未查；`cli-rs` 是否已进入默认分发（存在 `publish-daemon-rs`/`publish-daemon-sea` 工作流）未验证。
6. 未核查 GitHub issue 质量、社区活跃度与 PR 政策执行情况；stars/forks 为 2026-12-25 的 API 快照。
7. 行数统计用 `Get-Content` 总行数（含空行），排除 `node_modules/target/dist/build/vendor`；`apps/mobile-capacitor` 的 Swift 含测试文件未拆分；`#[test]` 为 `rg` 计数 1,849 处。
8. 未验证文档宣称的“11 个内置 AI Provider / 3 个 Claude 兼容预设 / 15 个官方 MCP 集成 / 23 个内置 MCP 工具”与代码逐一对齐。

## §7 下一步（编号选一个，可连续做）

1. 出「yy 权限请求交互规范」设计方案（合并 Lody `permission-requests` 与 alma 审批卡结论：答后一行记录、建议答案、长期选项入菜单、原词不改写、风险/依据来源），先评审不改码。
2. 出「Changes 面板行级评论 + 发回对话」设计与实现（落点 `diffview.go`/`difflist.go`/`composer`）。
3. 出「yy 接入 ACP 外部 coding agent」可行性评估（对照 Lody 8 个 ACP 扩展与 `acp-feature-support` 矩阵，给 Windows 最小闭环）。
4. 出「WebView2 预览元素级批注 + 视口切换」方案（含 cookie 导入/tunnel 的安全边界）。
5. 出「GenUI 声明式围栏」最小方案（对照 `packages/genui` 的 `UiNode`/`SurfaceState`/流式部分编译，先在 yy Markdown 里加 `genui` 白名单块）。
