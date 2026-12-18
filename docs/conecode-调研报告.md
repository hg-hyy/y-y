# ConeCode 深度调研报告

- 对象：`D:\github\agents\ConeCode`（`https://github.com/songguomix/ConeCode`）
- 版本：`2.4.30`（`package.json`），HEAD `c57168c`（2026-12-10 17:49 +0800）
- 拉取状态：`git fetch` 后 `local == origin/main`，**已是最新**（`behind=0`，工作树干净）
- 环境：Windows 10 IoT LTSC 19044 / 11.8 GB RAM / Node v24.16.0 / npm 11.13.0
- 证据分级：**【实测】** 本机跑出来的；**【源码】** 读到的代码与配置；**【自述】** 项目自己的文档/README；**【推断】** 按结构推演

---

## 0. 结论摘要

**一句话：ConeCode 是一个"单人、三个月、十万行级"的 Electron 桌面 agent 工作台，功能密度远超同类，工程骨架（RSI / Memory 2.0 / CUA / 插件市场）确实有真东西；但它的安全模型是"UI 层审批"，而审批只覆盖了执行面的一部分，Windows 上等于没有沙箱。**

六条关键判断：

1. **形态**：Electron 42 + React 18 + TypeScript + Vite 7 + Tailwind + Zustand；主进程 18,413 行、渲染层 94,659 行、两个独立运行时（`cua/` 22,169 行、`github-reply-bot/` 17,526 行）。
2. **真正独特的不是工具数量，而是 RSI**：`ASSESS→DISCOVER→SAMPLE→DECLARE→EXECUTE→VERIFY→SCORE→DREAM→STOP` 九阶段 + 10 步程序门控 + 目标向量哈希冻结 + 外部验证级联 + Pareto 前沿 + DREAM 离线回放。文档给了完整数学定义，代码常量可对（`REWARD_FAIL=-999`、编辑预算 6 文件/400 行）。
3. **审批模型有结构性缺口**：只有 `exec`、`edit_file`、`delete`、`rename`、`copy` 走审批卡；**`create_file`（任意路径、自动应用）、`create_dir`、`open_app`、`open_path`、`download`、`mcp_call`、`computer`、`page_eval` 全部直通**。默认的 "Confirm each step" 并不等于 README 说的"每次文件编辑和命令都要确认"。
4. **Windows 上没有沙箱**：命令沙箱只有 macOS Seatbelt（`sandboxAvailable()` 硬编码 `darwin`）；Windows 命令以用户权限直接跑，`Job Object` 之类的进程树约束也没有。
5. **手机远程是一条"绕过审批的执行通道"**：配对后的手机可直接 `exec`（`bridge.ts:689`），不经审批卡；服务监听 `0.0.0.0`，token 走 URL query，比较用 `!==`。
6. **质量两极**：2,134 个测试用例、`typecheck` 与 `build` 均通过，但主应用**没有 CI**（只有 `cua/` 与 `dsh-market/` 两条 path-filtered workflow）；590 个源文件里有 455 处 `: any`、269 处 `TODO`。

---

## 1. 它到底是什么

### 1.1 产品定位

【自述】README 首句："A desktop coding workspace for agents that improve software with evidence—not vibes."

四个 agent 模式：

| 模式 | 行为 | 关键实现 |
|---|---|---|
| Standard | 一问一答的编码循环 | `runAgentLoopBody` |
| Goal | 追一个可外部验证的目标，直到检查通过 | `/goal` + 目标跟踪 |
| Orchestrate | 指挥者拆解 + 并行子 agent | `spawn_agent` → `investigateSubAgent` |
| **RSI** | 有界、外部锚定的递归自我改进 | `src/core/agents/rsi*.ts`（约 4,500 行 + 测试） |

### 1.2 功能清单（README 自述，已抽查实现）

多模型（OpenAI/Anthropic/Gemini/DeepSeek/OpenRouter/自定义 OpenAI 兼容）、文件树 + 多根工作区、内置编辑器、集成终端、Git 变更评审与 worktree、浏览器预览与自动化、桌面 Computer Use、五层记忆 + 云同步 + Dream、Image Studio、DSH 插件市场、Skills、MCP、后台任务、性能监控、自动更新、手机远程。

**这不是"功能列表式 README"**：抽查的点（43 工具、9 插件、17 命令、4 语言、Memory 2.0 的 BM25+CJK、CUA 的 Playwright/macOS 原生驱动）都能在代码里找到对应实现。

---

## 2. 规模与活跃度

### 2.1 代码量（本机统计，排除 node_modules/.git/dist）

| 目录 | 文件 | 行数（ts/tsx/js/mjs/css/html/py/rs） |
|---|---:|---:|
| `src/`（渲染层 + 核心） | 463 | **94,659** |
| ├ `core/` | 222 | 37,886 |
| ├ `stores/` | 96 | 29,804 |
| └ `components/` | 132 | 25,006 |
| `cua/`（独立 CUA 运行时） | 107 | **22,169** |
| `electron/`（主进程） | 78 | 18,413 |
| `github-reply-bot/` | 73 | 17,526 |
| `docs/` | 49 | 3,111 |
| `server/`（记忆云参考实现） | 12 | 901 |
| `scripts/` | 4 | 610 |

按扩展名：`.ts` 552 文件 / 107,655 行；`.tsx` 129 / 26,947；`.css` 8 / 1,711。合计约 **135k 行**。

### 2.2 开发史（git 实测）

| 指标 | 值 |
|---|---|
| 首提交 | **2026-09-12** |
| 末提交 | 2026-12-10 |
| 提交数 | **103** |
| tag 数 | 29（v2.4.x 系列） |
| 作者 | `pinecones` 99 + `Pinecone` 4（同一人） |
| 单提交规模 | 常见 12–113 文件、数百至 4,375 行 |
| 提交信息含 "ConeCode" | 17 条，其中一条为 `Update via ConeCode` |

【推断】三个月、单人、135k 行、2,134 个测试、提交信息为中文自动风格且出现 `Update via ConeCode` —— **这个仓库本身大概率是 agent 写出来的**（dogfooding）。这也解释了"功能极多但安全路径不齐"的组合特征：功能面由模型铺开，边界条件靠人工补。

---

## 3. 架构

```
┌─ renderer（React 18 / Zustand）────────────────────────────┐
│  src/stores/chat.store.ts   5,424 行：agent loop 全在这里   │
│  src/core/tools/definitions.ts  43 个工具 schema            │
│  src/core/agents/rsi*.ts   RSI 纯函数决策核心                │
│  src/core/memory/v2/*      Memory 2.0                       │
│  src/core/providers/*      6 类模型适配器（薄）              │
└──────────────┬─────────────────────────────────────────────┘
               │ contextBridge（nodeIntegration:false / contextIsolation:true）
               │ ≈208 个 ipcMain.handle（173 在 main.ts）
┌──────────────▼─────────────────────────────────────────────┐
│ electron/main.ts 2,275 行：窗口、fs、exec、git、browser、    │
│ computer、remote(HTTPS+SSE)、preview、terminal、updates      │
│ electron/dsh-market/*  1,870+1,044 行：插件市场 + Cordis 宿主 │
│ worker_threads：conversation-storage-worker / dsh-worker     │
└──────────────┬─────────────────────────────────────────────┘
               │
   cua/（独立进程/库）           github-reply-bot/（独立服务）
   Playwright + macOS 原生       Fastify + Octokit + SQLite
   SQLite WAL + MCP + CLI        HMAC webhook 校验
```

**关键结构判断**：渲染进程是"大脑"（agent loop、工具解析、审批决策），主进程是"手"（文件、命令、浏览器、桌面）。这个划分让 UI 可以实时渲染工具卡，但也意味着**渲染进程一旦被攻破，就等于拿到全部 fs/exec 能力**（preload 暴露了 `fs:*` 全套与 `exec:run`，无路径白名单）。

---

## 4. 核心机制

### 4.1 Agent loop：一个 2,000 行的函数

`chat.store.ts:2747 runAgentLoopBody` 从 2747 行延伸到约 4769 行。它同时承担：模式判定、工作区快照、记忆召回、系统提示构建、流式调用与重试、工具解析与执行、审批编排、压缩、成本锁、RSI 叠加。

值得肯定的地方（不是"乱"）：

- **运行身份用 AbortController 而不是"当前会话"**：`ownsRun()` 每步校验，切换会话不会让旧 run 误改状态（`chat.store.ts:2760`）。
- **两种工具通道统一到一个执行器**：原生 function calling 与"````json 代码块协议"都归一成 `FileAction`，再进同一个 `switch`（`toolCallToAction`，`:1379`）。
- **截断与预算**：单工具结果 30,000 字符、批量 60,000 字符上限（`:1354-1371`）。
- **流式重试**：`MAX_STREAM_RETRIES=2`、`MAX_TURN_RETRIES=2`，配合指数退避与 429 感知（`:996-1152`）。

值得警惕的地方：

- **单函数 2,000 行**，且职责跨 8 个域，任何一处改动都要求通读；这是典型的"agent 逐步追加"形成的结构债。
- 工具执行是一个巨型 `switch`（约 900 行），新增工具的默认路径是"直通"，而不是"默认拒绝"。

### 4.2 43 个工具与审批覆盖（本报告最重要的一张表）

工具定义在 `src/core/tools/definitions.ts`（43 个 `name:` 条目，README 写 42）。执行点在 `chat.store.ts` 的 switch 里，是否过 `propose()` 决定有没有审批卡：

| 工具 | 是否审批 | 证据 |
|---|---|---|
| `exec` | ✅ propose | `chat.store.ts:4166` |
| `edit_file` | ✅ propose | `:4100` |
| `delete` | ✅ propose | `:4135` |
| `rename` | ✅ propose | `:4146` |
| `copy` | ✅ propose | `:4156` |
| **`create_file`** | ❌ **自动应用** | `:3819`，注释直言 "creating a file has never asked for approval" |
| **`create_dir`** | ❌ 立即执行 | `:3853` |
| **`open_app`** | ❌ 立即执行 → `shell.openExternal(appName)` | `:3861`；`electron/main.ts:1626` |
| **`open_path`** | ❌ 立即执行 → `shell.openPath(path)` | `electron/main.ts:1633` |
| **`download`** | ❌ 立即执行，dest 任意 | `:3946`；`main.ts:1850` |
| **`mcp_call`** | ❌ 立即执行 | `:3961` |
| **`page_eval`** | ❌ 立即执行（页面内任意 JS） | `:4346` |
| **`computer`** | ❌ 立即执行（鼠标/键盘/截屏） | `:4366` |
| `read_file` / `search` / `glob` / `web_*` | ❌（只读或网络，合理） | `:3770+` |

`shouldAutoApprove`（`:1807`）只对三种模式与 `ChangeKind` 做判断；`ChangeKind` 里根本没有 `create`、`openApp`、`mcp`、`computer` 这些类型。

**结论**：所谓 "Confirm each step" 实际覆盖的是"改已有文件 / 删 / 改名 / 复制 / 跑命令"；**新建文件（可写任意绝对路径）、启动程序、下载到任意路径、MCP 工具、桌面控制都不确认**。

### 4.3 RSI：这个项目真正的技术资产

【源码】`docs/rsi/RSI_TECHNICAL_REPORT.md`（248 行）给了完整设计与公式，抽查代码常量全部对得上：

| 机制 | 实现 | 证据 |
|---|---|---|
| 9 阶段循环 | `ASSESS→DISCOVER→SAMPLE→DECLARE→EXECUTE→VERIFY→SCORE→DREAM→STOP` | `rsiLoop.ts:36` |
| 目标冻结 | `GOAL_VECTOR.md` + djb2 哈希，每轮前比对 | `rsiPersistence.ts:32` |
| 候选静态校验 | 路径必须在 workspace 内、不得触碰冻结区、预算必须合法 | `rsiLoop.ts:validateCandidate` |
| 外部验证级联 | 类型检查→定向测试→全量测试→冻结指标命令，**首个非零即早停** | `rsiVerify.ts` |
| 奖励 | `1.2·M̄ + 0.8·J̄ − P_cost`，硬门控短路返回 **-999** | `rsiReward.ts:126` |
| 编辑预算惩罚 | 超过 6 文件 / 400 行开始扣分 | `rsiReward.ts:52` |
| Pareto 前沿 | `replace-best` / `retain-frontier` / `reject` 四态归档 | `rsiLoop.ts:261` |
| 多评委 | ≥3 面板截尾均值；单面板 `discipline=0` 一票否决 | `rsiReward.ts` |
| 运行时证据 | `RsiExecutionMonitor`：拒绝管道/重定向/子 shell，只认只读前缀与冻结命令；产品文件写入使 `revision+1` 并作废已过检查 | `rsiRuntime.ts` |
| 视觉收尾 | 结束时强制 `auto_screenshot`，模型必须消费像素才算 complete | `chat.store.ts` |
| 成本熔断 | `spendUsd > 2×maxEpisodeCost` | `chat.store.ts` |
| 归档 | `GOAL_VECTOR.md` / `BASELINE.json` / `LOOP_STATE.json` / `trees/<n>.json` / `iterations/<id>.md` / `EVOLUTION_LOG.md` / `REFLECTIONS.md` / `STRATEGY.md` | 技术报告 §2.1 |

**评价**：这是同类产品里少见的"把自我改进当作可验证工程问题"的做法——生成权（模型）与裁决权（确定性 TS）严格分离，且拒绝把"模型说好"当作通过条件。它的弱点不在设计，而在**执行环境的隔离**：验证命令最终由 `exec` 跑，而 `exec` 的沙箱在 Windows 上不存在（见 §5）。

### 4.4 Memory 2.0 / Dream

- 五层：global / project / episodic / semantic / working（TTL）。
- 状态机：`confirmed / inferred / pending / superseded / archived`，自动抽取不得覆盖用户确认，冲突保留 `conflicts_with`。
- 检索：**BM25 + CJK 二元切分**（`src/core/memory/text.ts:17-28`；`retrieval.ts:48`），语义 embedding 只留了 provider 缝。
- 云同步：`server/memory-cloud/server.mjs`（308 行零依赖参考实现，单 token + 租户白名单）+ `postgres-schema.sql`（72 行）；客户端可选 AES-256-GCM（PBKDF2 120k）端到端加密。
- Dream：空闲 10 分钟后做离线归并，产出只读 wiki，双端脱敏、版本保留 8 份/180 天、合并用 `MOVED TO [[target]]` 存根。

**注意一处 Windows 缺陷**：`memoryFiles.ts:38` 的 `joinPath` 用 `/` 拼接、`parentOf` 用 `lastIndexOf('/')` 找父目录。在 Windows 上 `C:\repo` 里没有 `/`，**祖先目录（monorepo 根）的 AGENTS.md/CLAUDE.md 记忆继承直接失效**，且返回混合分隔符路径（`C:\repo/CLAUDE.md`）。这不是测试问题，是功能在 Windows 上不工作（见 §7 的失败用例）。

### 4.5 CUA：独立于 Electron 的第二个产品

`cua/` 是一个可单独发布/运行的 Computer Use runtime：

- 协议：task / observation / action / verification / event，SQLite **WAL** 落日志；
- 驱动：真实 Chromium（Playwright）+ macOS 原生 `CGEvent`（`native/desktop-agent.swift` 750 行，`macos-driver.ts` 837 行）；
- 形态：CLI、typed SDK、HTTP、stdio **MCP server**、React console；
- 确定性评测：4 个 baseline 用例（含 `fake_success_rejected`、`budget_exhaustion_is_terminal`）在 CI 里跑（`.github/workflows/cua.yml`，`CUA_RUN_REAL_MODEL=0`）。

与主应用的关系是"同仓不同产品"，主应用另有一套 `electron/computer/*` 实现。**两套桌面控制代码并存**，是维护风险点。

### 4.6 DSH 插件市场

- 依赖 `@deepseek-ai/cordis@4.1.0`（DeepSeek Harness 的插件框架），插件在 `worker_threads` 里跑（`dsh-worker.js` 198 KB），宿主是 `electron/dsh-market/runtime-host.ts`。
- 安装流程做得比多数市场严谨：`github:owner/repo` → 解析 ref 到**精确 commit** → 浅取该树 → 读真实 manifest 与 `dsh.bundle.patch` → 预览 → 安装；支持 rollback、`--ignore-scripts`、探测激活后再切换。
- **但隔离是"依赖注入隔离"，不是安全隔离**：Cordis 作用域能约束插件"拿到哪些宿主服务"，插件进程仍是普通 Node worker，可以直接 `require('fs')`/`child_process`。README 也只在"Privacy"里提了"high-authority features"，没有说清"装插件 = 执行任意代码"。

### 4.7 手机远程访问

- HTTPS + SSE（非 WebSocket），TLS 证书**每次安装本地生成**，手机通过指纹 `fp=` 固定（`electron/remote/tls.ts`）；
- 配对：QR 里带 token，密码单独输入；**公网隧道（Cloudflare/ngrok）强制要求密码**（通过 `cf-connecting-ip`/`x-forwarded-*` 判断，`server.ts:222-247`）；
- 控制面：桌面 push 状态快照，手机 POST `/cmd`；可踢设备（按 IP 拉黑）。

设计方向对（指纹固定、双因子、公网强制密码），实现有三处薄弱：监听 `0.0.0.0`、token/password 用 `!==` 比较（非常量时间）、token 出现在 URL query（会进日志/Referer）。

---

## 5. 安全审计（按可利用性排序）

### P0-1 审批绕过的"等价权限"通道

默认模式 `approvalMode: 'suggest'`（`settings.store.ts:81`），README 承诺"Every file edit and command requires confirmation"。但下列路径等价于命令执行，却**没有审批**：

| 路径 | 能力 | 组合后果 |
|---|---|---|
| `create_file` 任意绝对路径 + 自动应用 | 写任何用户可写文件 | 写 `.git/hooks/pre-commit`（下次 commit 执行）、`%APPDATA%\Microsoft\Windows\Start Menu\Programs\Startup\*.bat`（下次登录执行） |
| `open_app` → `shell.openExternal(name)` | ShellExecute 任意目标 | 启动刚写入的可执行文件 / 打开任意 URL |
| `download` → `net.download(url, dest)`，dest 无限制 | 任意路径落盘 | 下载载荷到自启动目录 |
| `mcp_call` | 任意 MCP 工具 | MCP 常暴露 shell/fs；绕过全部 UI 审批 |
| `computer` | 鼠标/键盘/截屏 | 直接操作宿主桌面 |
| `page_eval` | 预览页内任意 JS | 读取该页 session、发起同源请求 |

`shouldAutoApprove`/`ChangeKind` 里不存在这些类型，说明不是"配置问题"，而是**审批模型没有覆盖执行面**。这是本报告的最高优先级问题：在当前形态下，"确认每个步骤"给用户的安全感与真实边界不一致。

### P0-2 手机远程 = 免审批执行通道

`src/core/remote/bridge.ts:689` 的 `case 'exec'` 直接调用 `electronAPI.exec.run(...)`，**不经过 `propose()`、不产生审批卡**；`approvalScope.ts` 的注释却写着 "Commands remain explicit one-by-one approvals on desktop and phone"。

配合三件事构成完整风险链：监听 `0.0.0.0`（LAN 可达）；token 在 QR 链接与 URL query 中；无密码时仅靠 token。**同一局域网内拿到 token 即可在宿主机执行任意命令**，Windows 上无沙箱。

### P0-3 凭据明文

README 自己写明："Model provider API keys are currently stored in local JSON rather than an OS keychain—protect this directory"。落盘位置是 `app.getPath('userData')` 下的数据目录（`main.ts:1251` 读写 `settings.json`；provider 走 `providerRepo`）。任何以该用户身份运行的进程都能读走全部模型密钥。云 token 与 Drive refresh token 用了 `safeStorage`，**模型密钥没有**。

### P1-1 DSH 插件 = 全权代码执行

插件在 Node worker 内运行，可自由使用 `fs`/`net`/`child_process`；市场一键安装 + 支持 `github:` 仓库导入。`--ignore-scripts` 只挡 npm 生命周期脚本，不挡插件入口代码。这不是 bug（VS Code 扩展同构），但**产品文档没有把它写成"安装即授权"**。

### P1-2 渲染进程是单点

preload 暴露 `fs.readFile/writeFile/deleteFile/deleteDir/...` 与 `exec.run`，主进程侧**无路径白名单**（`electron/main.ts` 的 `fs:*` 系列直接调用 `fs` 模块）。当前没有 `dangerouslySetInnerHTML`，也没有把远程 HTML 注入渲染进程，所以暂时没有直接 XSS 入口；但 208 个 IPC 通道 + 无边界的设计意味着任何一次渲染层漏洞都会升级为完全失陷。

### P1-3 Autopilot 把"全局"审批模式改成全自动

`autopilot.store.ts:147,174` 记录旧值 → `setState({approvalMode:'fullAuto'})` → `finally` 恢复（`:212`）。恢复是对的（且用的是 `setState`，不会持久化，崩溃后不会残留 full-auto）。但 `approvalMode` 是**全局单例**，`effectiveApprovalMode()` 直接读它，因此 Autopilot 运行期间**用户在另一个会话里的操作也变成全自动**。

### P2-1 主应用无 CI

`.github/workflows/` 只有两条：`cua.yml`（只对 `cua/**` 触发）、`dsh-market.yml`（只对市场相关路径触发）。**主应用的 `typecheck` 与 2,134 个测试没有 CI 门禁**，全部依赖作者本地跑。

### P2-2 依赖漏洞

`npm audit --registry=https://registry.npmjs.org --omit=dev`：

```
semver 7.0.0 - 7.8.5  Severity: moderate
node-semver ReDoS in range parsing  GHSA-rfgr-cjwv-66j6
1 moderate severity vulnerability
```

`semver` 被精确锁定在 `7.7.2`（`package.json`），修需要 7.8.6。

### P2-3 更新链路未校验哈希

`updateClient.ts:242` 把 `sha256`（或 `signature` 字段）解析进 `UpdateInfo`，但全仓没有任何校验调用；下载走 Chromium 的 download，仅校验 HTTPS + 主机白名单（`agibase.dev`/`github.com`/`objects.githubusercontent.com`）。应用**不自动执行**安装包（只 reveal），所以风险是"用户手动运行了未校验的包"。

### P2-4 其余

- `create_dir` 立即执行且路径任意（低危，单独无危害，但可配合 P0-1）。
- 手机端 `uploadFile` 只做了文件名替换，写入 `<root>/.conecode/uploads`（可接受）。
- 远程 server 的 `blocked` 列表按 IP，NAT 后可能误伤/误放。

---

## 6. 工程质量

### 6.1 做得好的

- **测试密度**：243 个测试文件 / **2,134 个 `it()`**，覆盖 RSI 奖励、路径回滚、远程鉴权、插件安装 e2e 等关键路径（如 `electron/dsh-market/compat.e2e.test.ts` 会真装 npm 包）。
- **纯函数核心**：RSI 的奖励/验证/树结构/持久化全部与 `node:fs`、React 解耦，通过 `RsiFs` 注入——这是它能被 4,500 行测试覆盖的前提。
- **文档规格化**：`docs/compose/spec/*.md` 是"先写规格再实现"的产物；`RSI_TECHNICAL_REPORT.md`、`MEMORY2_TECHNICAL_REPORT.md` 甚至带公式与验收项。
- **供应链意识（局部）**：插件安装固定到 commit、`--ignore-scripts`、更新主机白名单、Electron `contextIsolation:true`/`nodeIntegration:false`/`will-attach-webview` 清 preload。

### 6.2 做得差的

| 项 | 数值 | 说明 |
|---|---:|---|
| `: any` | **455** | 590 个源文件里约每 1.3 个文件 1 处 |
| `as any` | 169 | 主要在 IPC 边界与 provider 响应 |
| `TODO` / `FIXME` | 269 / 26 | 集中在 `chat.store.ts`、`store` 层 |
| `console.log` | 59 | 主进程与渲染层混用 |
| 最大单函数 | ≈2,000 行 | `runAgentLoopBody` |
| 无 CI | — | 主应用无门禁 |

`tsconfig.json` 是 `strict: true`，但 `noUnusedLocals/Parameters: false` + 455 个 `any` 让"类型通过"的信息量打折。

---

## 7. 本机实测

### 7.1 通过项

| 步骤 | 结果 |
|---|---|
| `git fetch` 对齐 origin/main | ✅ 已最新（`c57168c`） |
| `npm ci --ignore-scripts` | ✅ 149 秒，477 包 |
| `npm run typecheck`（tsc -p tsconfig.check.json） | ✅ **30 秒，exit 0** |
| `npm run build`（Vite + 4 个 electron bundle） | ✅ **16 秒**，`dist` 17 文件/2 MB，`dist-electron` 5 文件/1 MB |
| `npm test`（vitest run） | ⚠️ 52.5 秒：**2,076 通过 / 8 失败 / 34 跳过**（205 文件，4 文件失败） |

### 7.2 8 个失败的三类归因

| 类别 | 用例 | 判定 |
|---|---|---|
| **Windows 真实缺陷** | `src/core/memory/memoryFiles.test.ts` ×4、`quickCapture.test.ts` ×1 | `memoryFiles.ts` 用 `/` 拼路径、`lastIndexOf('/')` 找父目录 → Windows 上祖先记忆继承失效、返回混合分隔符。**产品 bug** |
| **测试不可移植** | `electron/rsi/store.test.ts` ×1 | 代码用 `path.join`（`\`），断言写死 `/ws/proj/...`。仅测试问题 |
| **并发隔离/偶发** | `electron/githubProject.test.ts` ×2 | 单独跑 `12 passed / 16.9s`，全量跑失败 → git 分支操作在并行 worker 间互相干扰。**测试稳定性问题** |

> 这正是"有测试但没有 CI"的代价：这三类失败如果在 CI 上跑，会在提交当天暴露，而不是留给用户。

### 7.3 未做

- **未启动 GUI**（会弹窗打扰当前桌面）；因此 Electron 主进程的运行时行为（窗口、IPC 注册顺序、CUA 权限）**未验证**。
- **未跑 `cua/` 与 `github-reply-bot/` 的测试**（各自独立 `package.json` 与依赖）。
- **未验证 `dist:win` 打包**（需要 electron-builder 下载 Windows 工具链）。

---

## 8. 横向对比

| 维度 | ConeCode | Pi | Claude Code | Codex |
|---|---|---|---|---|
| 形态 | Electron 桌面全功能工作台 | CLI + 平台（p4） | CLI | CLI |
| 核心循环所在 | 渲染进程 Zustand store | 独立库 `pi-agent-core` | 闭源 | 闭源 |
| 工具数 | **43** | 4（全量 8） | 十余 | 若干 |
| 工具调用方式 | 文本 JSON 协议 + 原生 function calling 双通道 | 原生 | 原生 | 原生 |
| 审批 | UI 卡片，**覆盖不全** | **无**（靠容器） | 权限规则 | 沙箱 + 审批 |
| 沙箱 | **仅 macOS Seatbelt** | 外部容器/微 VM | WSL2 bubblewrap | 独立用户 + 防火墙 |
| 会话 | SQLite/worker 持久化 | JSONL 树 + fork | 有 | 有 |
| 扩展 | DSH 市场（Cordis worker）+ 原生插件 + MCP + Skills | 进程内 TS 扩展 | hooks/skills/MCP | MCP |
| 自改进 | **RSI（9 阶段 + 外部裁决）** | 无 | 无 | 无 |
| 测试 | 2,134 用例，无主 CI | 14,110 文件，强 CI | — | — |
| 中文 | 一等公民（zh/zhHant/ja） | 无 | 无 | 无 |

**定位差异很清楚**：Pi 走"极小核心 + 容器兜底"，ConeCode 走"极大功能 + UI 审批兜底"。前者把安全问题交给 OS，后者把安全问题交给"用户点确认"——而后者只有在**所有等价权限都过确认**时才成立，目前不是。

---

## 9. 对 yy 的启示

### 9.1 值得抄的四条

1. **RSI 的"生成权/裁决权分离"**：模型只提假设与改动，通过/拒绝由确定性代码 + 外部命令决定，奖励硬门控返回哨兵值。yy 若做"自动修 bug/降错误数"，这套骨架（目标向量冻结 + 哈希校验 + 验证级联 + Pareto 归档）可以直接借。
2. **正向存在性快照**（`rsiBridge.ts` 的 `absentPaths` 协议）：读失败不等于"文件不存在"，否则回滚会误删。yy 的 `/undo` 与 snapshot 恢复正缺这一条。
3. **运行身份 = AbortController，而不是"当前会话"**：yy 的"单 `a.cancel` 槽 / running 双递减"问题，用这个模型可以一次性解决。
4. **远程配对的"指纹固定 + 公网强制密码"**：TLS 指纹写进配对链接、隧道流量必须带密码。yy 若做手机伴生端，这两个约束应写进设计。

### 9.2 明确不该抄的三条

1. **"审批只覆盖部分工具"**：等价权限必须同权审批。判定标准应是"能否写文件/起进程/发网络"，而不是"是不是一个叫 exec 的工具"。
2. **"渲染进程持有全量 fs/exec IPC"**：yy 的 MyGo 原生壳可以天然避免这一层；如果保留 web 前端，至少要把 fs/exec 收窄成"按会话能力令牌 + 路径根"。
3. **"单文件 5,000 行 store + 2,000 行函数"**：ConeCode 已经在为它付代价（新增工具的默认路径是直通，导致审批缺口）。yy 的 `internal/app` 重构应引以为戒。

### 9.3 一张对照表

| 维度 | ConeCode | yy 现状 | 建议 |
|---|---|---|---|
| 审批粒度 | 工具级，覆盖不全 | 四模式 + 91 条红线（有绕过面） | 改成"能力级"（write/exec/net）+ 默认拒绝 |
| 沙箱 | macOS only | 路径字符串 + Job Object | 补 Windows 受限令牌/低完整性（Codex 路线） |
| 远程 | HTTPS+SSE，exec 直通 | 无 | 若做，先定"远程=只读镜像"或"逐条审批" |
| 记忆 | 五层 + BM25/CJK + 云端 | 无 | 可借其"状态层级 + 冲突保留"模型 |
| 自改进 | RSI | 无 | 优先借"目标冻结 + 外部验证"两件，不必上全套 |

---

## 10. 未验证项

1. **GUI 未实跑**：窗口、CUA 权限弹窗、IPC 注册顺序、`dsh-worker` 启动均未运行时验证。
2. **Windows 打包未验证**：`npm run dist:win` 未执行，NSIS 产物未知。
3. **`cua/` 与 `github-reply-bot/` 未跑**：两者是独立工程，本报告只做了代码级审阅。
4. **`npm audit` 结果只覆盖生产依赖**，且是在 `registry.npmjs.org` 上取的（本机默认镜像不支持 audit API）。
5. **P0-1/P0-2 的利用链是代码推演**，未做实际利用验证（不越权操作）。
6. **RSI 的论文级指标**（"5 benchmark 全胜"之类）本项目未声称，本报告也未评测其效果。
7. **性能数据缺失**：未测启动时间、内存占用、长会话上下文成本。
8. **行号会漂移**：所有引用以 `c57168c` 为准；该项目三个月 103 次提交、29 个 tag，迭代很快。

---

## 11. 附录：证据索引（`c57168c`）

| 主题 | 位置 |
|---|---|
| 产品定位与功能清单 | `README.md:1-26`、`:30-38`、`:142-158` |
| 四种模式 | `README.md:42-49`；`src/core/agents/modePrompts.ts` |
| RSI 设计（含公式） | `docs/rsi/RSI_TECHNICAL_REPORT.md`（九阶段 §4.1、奖励 §5.2、Pareto §5.3、运行时证据 §6） |
| RSI 常量 | `src/core/agents/rsiReward.ts:52,126`；`rsiLoop.ts:36`；`rsiPersistence.ts:32` |
| agent loop | `src/stores/chat.store.ts:2715`（runAgentLoop）、`:2747`（runAgentLoopBody） |
| 工具定义（43） | `src/core/tools/definitions.ts` |
| 审批分叉 | `chat.store.ts:3735-3785`（propose）、`:1807`（shouldAutoApprove） |
| 审批缺口 | `chat.store.ts:3819`（create_file）、`:3853`（create_dir）、`:3946`（download）、`:3961`（mcp_call）、`:4346`（page_eval）、`:4366`（computer） |
| 沙箱仅 macOS | `src/core/exec/sandbox.ts:29-31`（`sandboxAvailable` 判 `darwin`） |
| 远程 exec 直通 | `src/core/remote/bridge.ts:689` |
| 远程鉴权 | `electron/remote/server.ts:222-247`（token/password/隧道判定）、`:211,220`（listen 0.0.0.0） |
| IPC 面 | `electron/preload.ts`（contextBridge 全量）、`electron/main.ts`（173 个 `ipcMain.handle`） |
| 窗口安全 | `main.ts:849-860`（webPreferences）、`:915`（will-navigate）、`:938`（will-attach-webview） |
| `shell.openExternal` | `main.ts:1626`；`app:openPath` `:1633` |
| 下载 | `main.ts:1850`（net:download） |
| 记忆 Windows 缺陷 | `src/core/memory/memoryFiles.ts:38-56` |
| 记忆检索 | `src/core/memory/v2/retrieval.ts:48`；`text.ts:17-28` |
| 记忆云 | `server/memory-cloud/server.mjs:1-30`；`postgres-schema.sql` |
| CUA | `cua/README.md`；`cua/src/drivers/desktop/macos-driver.ts`；`cua/native/desktop-agent.swift` |
| DSH 市场 | `docs/dsh-market/README.md`；`electron/dsh-market/runtime-host.ts:1-40`；`market-service.ts` |
| Autopilot 提权 | `src/stores/autopilot.store.ts:147,174,212` |
| 默认值 | `src/stores/settings.store.ts:81`（approvalMode）、`:94`（costLock=false）、`:95`（maxEpisodeCost=0.5） |
| 更新 | `electron/updates/ipc.ts`；`src/core/updates/updateClient.ts:242` |
| CI | `.github/workflows/cua.yml`、`.github/workflows/dsh-market.yml` |
| 依赖漏洞 | `npm audit --omit=dev` → semver ReDoS（GHSA-rfgr-cjwv-66j6） |
