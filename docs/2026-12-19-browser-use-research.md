# browser-use 调研：yy 要不要走“和 computer use 一样”的接法（2026-12-19）

> 对象：`D:\github\browser-use`（browser-use/browser-use，`v1.0.12`，commit `68dd14f0b`，MIT）与 yy 的 `browser_*` 工具（HEAD `dba2678`）。
> 口径：`【实测】`本机统计；`【源码】`读过实现；`【文档】`来自 README/pyproject；`【未验证】`未实跑。
> 一句话：**browser-use 是“会写 Python 的浏览器 agent”，不是浏览器工具层；yy 不该用它替代自己的浏览器能力。要“像 computer use 一样接”，官方给 coding agents 的推荐是 Playwright CLI（`@playwright/cli` + skills），不是 browser-use。**

---

## 0. 结论

1. **层不对**：browser-use 1.0 的 MCP 只暴露 4 个工具（`browser_exec` / `browser_screenshot` / `browser_login` / `browser_feedback`），其中 `browser_exec` 是**持久 Python REPL + browser-harness 助手 + 裸 CDP**；0.x 的结构化工具（navigate/click/type/get_state…）已被删除。【源码】
2. **yy 现在的 `browser_*` 不是“自研 browser-use”**：它驱动的是 **MyGo 右面板 WebView 页面**（`EvalContext` 注入 JS），只能在 yy 窗口里用，无窗口/后台任务直接不可用；没有 CDP、标签页、隐身、验证码。【源码】
3. **computer use 的方案能成立，是因为 agent-desktop 无模型、纯工具层**；browser-use 自带“模型写 Python”的范式（库路径默认 `bu-4.0` + 云浏览器），接进来会多一层 agent/运行时/密钥。两者不同构。【文档】
4. **推荐**：保留 `browser_*` 做“右面板页面”场景；通用浏览器能力走 **Playwright CLI + skills**（官方明确“coding agents 用 CLI，MCP 留给 specialized agentic loops”），但**不能直接塞进 yy 的 bash**：yy 每次 bash 调用新建一个 Job Object（`KILL_ON_JOB_CLOSE`），命令结束即 `job.Close()`，playwright-cli 的 daemon 与 Chromium 一起被杀，跨调用不保留会话（2026-12-19 实测，见 §5.0）。落地要么加常驻载体（yy 侧 Go 包装，或 `bash_async` 守候），要么退回 **Playwright MCP（`--persistent`）**。browser-use 只在“需要 stealth/验证码/住宅代理/云浏览器”时作为**可选委派 agent**。【实测+源码】
5. **若坚持接 browser-use**：可做，但必须把它当“动态执行面”（等同 `run_script`）：Python 运行时、默认云 key/登录、telemetry 默认开、任意 Python 代码、版本必须精确锁 `==1.0.12`。【源码】

---

## 1. browser-use 是什么

| 维度 | 事实 |
|---|---|
| 版本/许可 | `1.0.12`，MIT，Python ≥ 3.11 |
| 规模 | `browser_use/` **47 文件 / 15,428 行**；`tests/` 27 文件 / 16,150 行【实测】 |
| 范式 | “模型写 Python 单元 → 持久 REPL 执行 → 输出回模型”，底层 raw CDP + `browser-harness` |
| 三条路径 | ① 全托管 Cloud agent；② CLI（`browser-use`，面向 shell-capable agent）；③ Python 库 `Agent(...).run_sync()` |
| 默认依赖 | `browser-harness==0.1.16`、`pydantic-ai-slim`、`mcp==2.3.0`、`genai-prices`、`pillow` |
| 默认模型/浏览器 | `bu-4.0`（Browser Use 网关）+ **Browser Use Cloud 浏览器**；本地 Chrome 可换，但要显式配 |
| 密钥 | 默认要 `BROWSER_USE_API_KEY`（登录一次自动保存）；无 key 时桌面端弹登录，服务器/CI 直接报错 |
| 卖点 | Stealth Bench V2 97.6%、CAPTCHA 自动解、住宅代理、live view 链接（**拿到链接的人都能控制**） |
| 隐私 | 匿名 telemetry **默认开**，`ANONYMIZED_TELEMETRY=false` 或 `browser-use telemetry disable` 才关 |
| 稳定性 | README 明确要求**精确锁版本**（`==`，不要 `>=`），“releases move fast and can break APIs” |

### 1.1 1.0 的 MCP 面（关键）

```python
TOOLS = ('browser_exec', 'browser_screenshot', 'browser_login', 'browser_feedback')
```

- 旧 0.x 的 `browser_navigate`、`browser_click`、`browser_type`、`browser_get_state`、`retry_with_browser_use_agent` 等 **全部移除**（`OLD_TOOLS` 集合里只剩提示）。
- `browser_exec` 的执行环境：持久 REPL + `browser_harness.helpers`（`goto_url`、`click_at_xy`、`js`、`list_tabs`…）+ raw CDP；**客户端模型自己写 Python**。
- `browser_login` 是云登录入口；`browser_exec` 里 `start_remote_daemon()` 起云浏览器，本地则直接驱动本机 Chrome。
- 因此：**MCP 路径不是“浏览器工具集”，而是“带浏览器助手的代码执行器”**。【源码】

---

## 2. yy 现在的浏览器能力

| 工具 | 实现 | 边界 |
|---|---|---|
| `browser_open` | 在**右面板 WebView** 加载 URL/本地 HTML，等 DOM ready | 无窗口即失败（`errNoBrowserWindow`） |
| `browser_snapshot` | JS 枚举可交互元素并编号，返回标题/地址/可见文本 | 同一页面快照，无跨页 |
| `browser_screenshot` | `CapturePage()` → shot store → 作为图像附到当前 step | 依赖窗口 |
| `browser_click` | 按编号 ref 或 CSS selector 触发点击 | 无 actionability/遮挡检测 |
| `browser_type` | 向输入框写文本，可选 Enter/提交 | 同上 |
| `browser_eval` | 在页面里执行任意 JS | 动态执行面 |

规模：`internal/runtime/browser.go` 9.7 KB + `app/browser*.go` 约 14 KB。【源码】

**它解决的问题**：让模型“看并操作 yy 自己右面板里的网页”（类似内嵌浏览器助手）。
**它不解决的问题**：登录态复用、多标签、下载、网络拦截、隐身/反爬、验证码、无头运行、后台/定时任务里的网页操作。

---

## 3. “和 computer use 一样方案”是否成立

| 维度 | agent-desktop（computer use 的方案） | browser-use |
|---|---|---|
| 是否含模型 | **否**，纯工具；observe-act 循环在调用方 | 库/CLI 路径**含**（`bu-4.0` 或自配模型）；MCP 路径把 Python 交给调用方模型写 |
| MCP 工具面 | 61 个结构化命令（snapshot/click/type…） | **4 个**：exec/screenshot/login/feedback |
| 依赖 | 原生二进制（无 Node/Python） | Python ≥3.11 + 15k 行包 + 默认云 key |
| 安全面 | 无任意代码执行；有 refs/actionability | `browser_exec` = 任意 Python（可读写文件、发网络） |
| 默认姿态 | 本地、headless 默认 | 云浏览器 + 云端模型 + telemetry 默认开 |

结论：**“接 agent-desktop”是接工具；“接 browser-use”是接一个代码执行器/另一个 agent。** 想让浏览器能力和 computer use 同构，官方给 coding agents 的推荐是 **Playwright CLI**（MCP 留给 specialized agentic loops），见 §5。

---

## 4. 五种方案对照

| 方案 | 层 | 依赖 | 安全 | 覆盖 | 成本 | 建议 |
|---|---|---|---|---|---|---|
| A 保留/增强 `browser_*` | 应用内 WebView | 无新增 | 高（同进程 JS） | 右面板页面 | 低 | ✅ 保留 |
| **B Playwright CLI + skill** | 工具层（无模型） | Node ≥20 + 浏览器 | 中（bash 审批/红线） | 通用 web、无头、多标签、登录态、网络 | 低（`npm i -g @playwright/cli`）+ 载体 | ✅ **官方推荐**（yy 需常驻载体，见 §5.0） |
| B2 Playwright MCP | 工具层 | Node + 浏览器 | 中（每次审批） | 同 B，结构化工具/持久状态 | 中（`yy mcp add --persistent` + 网关） | 🟡 备选（yy 里最省事：常驻进程自带会话） |
| C Chrome DevTools MCP | 工具层 | Chrome | 中 | 已登录 Chrome、调试 | 低 | 🟡 备选 |
| D browser-use MCP | 代码执行层 | Python + 云 key（默认） | **低**（任意 Python） | 反爬/验证码/云浏览器 | 中高 | 🟡 仅按需 |
| E browser-use CLI 当子代理 | 另一个 agent | Python + 模型 key | 低 | 长任务委派 | 中 | 🟡 仅按需 |

**推荐组合：A + B。** A 负责“用户看得见的右面板”，B 负责“真正的浏览器自动化”（后台任务、无头、多标签）。D/E 只在 B 打不过反爬时启用。

---

## 5. 接入 Playwright CLI 的形态（官方推荐）

### 5.0 先决问题：daemon 活不过一次 bash 调用（2026-12-19 实测）

yy 的 `bash` 每次调用都新建一个 Windows Job Object（`internal/procjob/procjob_windows.go:135-136`：`KILL_ON_JOB_CLOSE | JOB_MEMORY | ACTIVE_PROCESS`，`ActiveProcessLimit=64`，未设 `BREAKAWAY_OK`），命令结束即 `defer job.Close()`（`internal/tools/bash.go:251-255`）。playwright-cli 的 daemon 由 Node `spawn(process.execPath, daemonArgs, {detached: true})` 启动（`@playwright/cli/node_modules/playwright-core/lib/tools/cli-client/program.js:196-255`），而 libuv 的 `detached` 只加 `DETACHED_PROCESS | CREATE_NEW_PROCESS_GROUP`、**不带 `CREATE_BREAKAWAY_FROM_JOB`**——daemon 和它拉起的 Chromium 仍在 job 内，随 `job.Close()` 一起结束。

实测（本机 `playwright-cli` v0.1.26，Node 22.23.4，用 `procjob.StartWith` 跑 `cmd /c playwright-cli open about:blank`，命令返回后 `job.Close()`）：

```text
open out: ### Browser `default` opened with pid 22224. ... ### Snapshot r1 - [Snapshot](.playwright-cli\page-2026-12-19T06-23-58-356Z.yml)
after close list:     (no browsers)
after close snapshot: The browser 'default' is not open, please run open first
```

结论：在 yy 的 bash 里，`playwright-cli open` 之后的下一条 `playwright-cli click e2` 会找不到会话——**每条命令都是“开新浏览器 → 被杀”**。真终端里“daemon 常驻、headless 1 小时空闲自停”（`open --help` 的 `--idle-timeout` 默认 1 小时）在 yy 里不成立；“会话结束跑 `close-all` 清理”也不需要（yy 之外没有活着的 daemon）。两个附带事实：`.playwright-cli/.gitignore` 由 CLI 自己创建（不脏仓库）；快照 ref 形如 `- button "Go" [ref=e2]`，命令写 `click e2`（不带 `@`，PowerShell 的 splatting 问题只影响 agent-desktop）。

### 5.1 三种落地形态（按改造成本排序）

| 形态 | 做法 | 会话跨调用 | 审批/安全 | 成本 |
|---|---|---|---|---|
| ① **Playwright MCP**（`--persistent`） | `yy mcp add playwright -- cmd.exe /c playwright-mcp --headless --isolated`（本机已有 `playwright-mcp` 0.0.77）；设置里勾 Mount MCP tools | ✅ 常驻进程在自己的 job 里（`internal/mcp/proctransport.go`），空闲 `--idle-timeout` 回收（默认 300 s，可调 600） | 每次 `mcp__*` 审批且不可记住；参数进 `Call.Label()`（`fill` 的文本可能是密码）；工具数走网关 | 低（只改配置） |
| ② **yy 常驻载体**（路线乙） | 新增 `internal/browserx`（或一个 `browser_cli` 工具）：yy 持有一个长生命周期 job 跑 `playwright-cli` daemon，工具调用 → Go 侧 `playwright-cli ... --json` 解析 → 返回快照路径 | ✅ daemon 随 yy 会话生命周期 | 参数级审批（像 `browser_click`），可做前缀白名单 + 敏感子命令红线 | 中（新包 + policy/预算） |
| ③ **`bash_async` 守候**（仅验证） | `bash_async` 跑 `playwright-cli open <url>; sleep 1700`（该命令的 job 一直活着），前台 bash 再 `playwright-cli click e2` 经 daemon 管道连过去 | 🟡 守候任务在则活；`task_stop`/取消/30 分钟上限即死（`tools.MaxTimeout`） | 仍按整行审批 | 低（不改代码，但脆） |

推荐：**先 ① 打通能力面，想要 CLI 的 token 效率再上 ②**；③ 只用于验证。若坚持“直接用 bash 跑 playwright-cli”，只能把一串动作塞进同一条 bash 命令（`open && snapshot && click ...`），模型看不到中间快照，失去 observe-act 循环，不建议。

### 5.2 安装、技能与注意事项

```powershell
npm install -g @playwright/cli@latest      # Node ≥20；本机已装 0.1.26
playwright-cli --help
playwright-cli install --skills=agents     # 装到项目 .agents/skills（yy 信任项目后读取）
# 或把 skills/playwright-cli/SKILL.md 复制到 %USERPROFILE%\.yy\skills\playwright-cli\
```

- 每次命令输出“页面状态 + 快照文件路径”（`.playwright-cli/page-*.yml`），模型用 `read_file` 读快照拿 ref，再 `click e2`。
- headless 默认，`--headed` 才可见；`-s=name` 多会话；`--idle-timeout` 默认 headless 1 小时、headed 永不。
- yy 的 `bash` 经 shell 执行（Windows 默认 PowerShell），npm 的 `.cmd` shim 能跑（MCP 的 procjob 直接 CreateProcess 才有问题）。
- **锁版本、关更新检查**：`@playwright/cli@0.1.26` 固定版本；`playwright-cli` 在 `open/attach/list/install/install-browser` 时会 `spawn("npm view ... version")` 做更新检查（1.5 s 超时），设 `NO_UPDATE_NOTIFIER=1` 或 `CI=1` 可关。
- **审批**：yy 的 bash “记住”是**整行命令**（`internal/approval/caps.go:338-353`，注释明确“不按第一个词”），所以 `playwright-cli click e5` 每条都要批。要真正好用，P1 需要加“浏览器 CLI 前缀白名单”（以 `playwright-cli ` 开头、且不含敏感子命令时可整会话记住）。
- **红线**：`attach`（复用用户登录态）、`state-load`（导入 cookie）、`upload`（上传文件）、`eval`/`run-code`（页面 JS）、`route`（改网络）应单独确认或禁止。
- **沙箱/网络**：`workspace_write` 下浏览器 profile 落在工作区 `.playwright-cli/` 可写；若开了「沙箱网络阻断」，浏览器可能无法联网；低完整性令牌里 node/Chromium 能否启动未实测。

### 5.3 什么时候仍用 MCP

- 需要结构化工具调用（不是 shell）：MCP 把 navigate/click/type 做成工具，参数可校验。
- 需要持久状态 + 迭代推理：官方描述 MCP 适合 exploratory automation、self-healing tests、long-running workflows。
- 运行环境没有 shell（yy 的 `toolsMinimal` 或未来无 bash 的 profile）。

MCP 形态（`--persistent` 是跨调用保活的关键；本机已有 `playwright-mcp` 0.0.77）：

```powershell
yy mcp add playwright -- cmd.exe /c playwright-mcp --headless --isolated --persistent --idle-timeout 600
# 或锁版本：... cmd.exe /c npx -y @playwright/mcp@0.0.77 --headless --isolated --persistent --idle-timeout 600
# 设置 → MCP servers → Mount MCP tools
```

- `--isolated` 把 profile 放内存（不碰用户 Chrome 登录态）；要复用登录态用 `--user-data-dir`/`--storage-state`，属敏感配置。
- 工具数通常 >15，会走 `list_tools`/`call_tool` 网关；`mcp__*` 每次审批且不可记住；`Call.Label()` 会把参数前 100 字符拼进审批标题/审计（`approval.go:196-204`），`fill` 的文本可能是密码。
- 截图只回文件路径，不进 yy 的 shot store；快照树直接进上下文（token 比 CLI 的“读文件”高）。

---

## 6. 如果一定要接 browser-use：最小方案与风险

```powershell
uv tool install browser-use==1.0.12     # 或 pip，Python ≥3.11
# yy 里注册（--mcp 与 --cli-mcp 等价）
yy mcp add browser-use -- "C:\Users\<u>\AppData\Local\uv\tools\browser-use\Scripts\browser-use.exe" --mcp
```

必须同时做的 6 件事：

1. **关 telemetry**：`ANONYMIZED_TELEMETRY=false`（默认是开的）。
2. **锁版本**：`==1.0.12`，升级前读 release notes。
3. **当动态执行面**：`browser_exec` 等同 `run_script`——每次审批、不可记住、沙箱内运行、输出截断。
4. **密钥隔离**：`BROWSER_USE_API_KEY` 放 yy 的密封存储/环境，不进 config 明文、不进审计。
5. **审计脱敏**：`browser_exec` 的 code 可能含密码/令牌；MCP 标签与 `approvals.json` 不能落原文（同 `2026-12-19-agent-desktop-integration-plan.md` §5）。
6. **接受云依赖**：默认云浏览器 + 云模型；本地 Chrome 要显式配置，且 live view 链接谁拿到谁能控制。

风险：Python 运行时（yy 目前只内置 goja JS，不保证有 Python）、任意代码逃逸、云端数据合规、telemetry、API 破坏性变更。

---

## 7. 未验证

1. **未安装/未跑 browser-use**：`browser_exec` 在本地 Chrome 下是否完全不需要 key、工具 schema 细节、超时行为，均未实测。
2. **Playwright CLI 只实测了 daemon 生命周期**：本机 `playwright-cli` v0.1.26 已装（Node 22.23.4，Chromium 已装），`open` → `job.Close()` → `list` 为空已实测（§5.0）。**未测**：`install --skills=agents` 装到 `.agents/skills` 后 yy 的 skills 发现是否直接可读、PowerShell 下 `.cmd` shim 经 yy bash 的实际调用、`workspace_write` 低完整性沙箱里 node/Chromium 能否启动、`playwright-mcp` 0.0.77 经 `yy mcp add --persistent` 的 `tools/list` 数量与网关行为。
3. **yy 的 MCP 网关对 20+ 工具的 list/call 成功率**未验证（agent-desktop 调研里同一问题也未实测）。
4. **`browser_exec` 与本机 Python 环境的兼容**（uv/pip、PATH）未验证。
5. **browser-use 1.0 的 TypeScript 版本**（README 提到 Python 和 TypeScript）未调研。
6. **yy 的右面板 WebView 能否导出登录态给 Playwright**：不设计，保持隔离。
7. **Playwright CLI 与 yy 沙箱的交互**：`workspace_write` 下 Chrome 子进程、profile 目录与网络阻断是否正常，未实测。

---

## 附录 A：能力映射

| 能力 | yy `browser_*` | browser-use 1.0 MCP | Playwright CLI（预期） |
|---|---|---|---|
| 打开页面 | ✅ 仅右面板 | ✅ `browser_exec` 里 `goto_url()` | ✅ `browser_navigate` |
| 读页面结构 | ✅ 编号元素 + 文本 | ✅ 自己写 Python 用 helpers | ✅ 快照/refs |
| 点击/输入 | ✅ ref/selector | ✅ 自己写 Python | ✅ ref 点击/输入 |
| 截图 | ✅ 进 shot store | ✅ `browser_screenshot` | ✅ 返回路径 |
| 多标签 | ❌ | ✅ `list_tabs` 等 | ✅ |
| 无头/后台 | ❌（无窗口即失败） | ✅ | ✅ |
| 已登录 Chrome | ❌ | ✅ 本地 Chrome/profile | ✅（可接 CDP） |
| 反爬/验证码 | ❌ | ✅ 云浏览器 | ❌ |
| 任意代码 | 🟡 `browser_eval`（页面 JS） | ✅ Python REPL | ❌ |

## 附录 B：引用位置

| 事实 | 位置 |
|---|---|
| 三条路径与默认云/模型 | `browser-use/README.md`「Path 1/2/3」、Quickstart |
| MCP 只给 `browser_exec` | `README.md:105`；`browser_use/mcp/cli_mcp.py:188` |
| 旧结构化工具已删 | `cli_mcp.py:66-70`（`OLD_TOOLS`） |
| REPL + browser-harness + CDP | `cli_mcp.py:33-40`、`93-95` |
| telemetry 默认开 | `README.md:187` |
| 精确锁版本 | `README.md:70`、`129` |
| yy 右面板浏览器 | `internal/runtime/browser.go:1-5`、`internal/app/browsertools.go:19-60` |
| yy 无窗口不可用 | `internal/app/browsertools.go:16-18` |
| yy 截图进 shot store | `internal/app/browsershot.go` |
| yy run_script 是 goja JS | `internal/tools/script.go:1-10` |
| agent-desktop 无模型/61 命令 | `docs/2026-12-19-agent-desktop-research.md` §1 |
| dsh 的浏览器 provider 选择 | `docs/2026-12-19-deepseek-harness-research.md` §3 |