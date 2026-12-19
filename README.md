# yy

<img src="internal/app/resources/icon.png" width="88" alt="yy">

**一个用 Go 写的 Windows 桌面 Agent。** 原生 UI（[mygo](https://github.com/egoist/mygo) 自绘，不是 WebView），
对话与工具调用由 [Microsoft Agent Framework for Go](https://github.com/microsoft/agent-framework-go) 驱动，
模型走任意 OpenAI 兼容接口；也可以不开窗口，用 `yy -p` 在命令行里问一次。

![深色模式，一次完成的运行](screenshots/yy-dark-answer.png)

## 下载与安装

从 [Releases](https://github.com/hg-hyy/y-y/releases) 下载最新版本：

| 方式 | 文件 | 说明 |
|---|---|---|
| 安装包（推荐） | `yy-setup-<版本>-amd64.exe` | 装到本机，支持应用内自动更新（设置 › 通用 › 更新） |
| 免安装版 | `yy-<版本>-windows-amd64-portable.zip` | 解压即用，只要 `yy.exe` 一个文件 |
| 一行命令 | `install.ps1` | `irm https://github.com/hg-hyy/y-y/releases/latest/download/install.ps1 \| iex` |
| 更新归档 | `yy-<版本>-windows-amd64.tar.gz`、`update-windows-amd64.json` | 供应用内自动更新使用，一般无需手动下载 |

- 运行要求：Windows 10/11 x64；网页面板依赖系统 WebView2（Win11 自带）。
- 终端库 `ghostty-vt.dll` 已内嵌进 `yy.exe`，免安装版不需要任何附带文件。
- 校验：`SHA256SUMS` 可校验下载完整性；更新包另有 Ed25519 签名，由 `mygo.json` 里的公钥验证。
- 免安装版与安装包是同一个 `yy.exe`：自动更新按安装目录原地替换，免安装版建议手动下载新版本替换。

## 快速开始

1. 启动 yy，点侧栏底部的 yy 图标 → **设置 › 模型**，填写 Base URL、API key 与 Model
   （任意 OpenAI 兼容端点，如 `https://api.deepseek.com/v1` + `deepseek-chat`）。
2. 点会话栏 `PROJECTS` 右侧的 `+` 选择项目文件夹并确认信任；没有项目时聊天以
   `%USERPROFILE%\.yy\workspace` 为工作区。
3. 输入问题，`Enter` 发送。生成的文件以产物卡片显示在回答下方，网页 / SVG 在右侧面板 Artifacts 页签的不受信任预览里打开，图片 / 文件在编辑器打开。

首次运行也可以用环境变量给初值：`OPENAI_BASE_URL`、`OPENAI_API_KEY`、`OPENAI_MODEL`。

## 功能

| 模块 | 能力 |
|---|---|
| 对话 | 流式 Markdown、步骤与耗时、可停止、运行中排队插话（可撤回）、产物卡片、每轮 meter（上下文 / token / 成本 / 耗时） |
| 上下文 | 输入框底部上下文看板（分项占比、压缩开关与 50–95% 阈值滑杆，默认 75%）；超水位自动摘要较早历史；`compaction.tiers` 可选 50/70/90% 三层压缩（默认关）；`/compact` 手动压缩 |
| 工具 | 默认只挂核心组（文件读写改、shell 与后台任务、ripgrep、网页抓取与搜索、算术、时间、`ask_user`）；浏览器、Windows 桌面 computer-use、长期记忆、SSH/SFTP、`run_script`、安装类、只读研究子代理与 MCP 网关按组开关（见下表） |
| 护栏 | 每轮最多 30 次工具调用；同一调用重复返回熔断；只读工具退避重试与熔断；副作用调用账本防重放；单轮费用上限；输出截断自动续写；轮次结局分类 |
| 审批与红线 | `auto` / `network`（默认）/ `always` / `unsafe` 四种模式；按能力位裁决；审批可记住本会话或始终允许；四层路径规则表；91 条红线硬拒（含外挂 MCP 参数解包与外挂 CLI 敏感子命令）；`CONFIG_TAMPER` / `SECRET_EXFIL` 防篡改与外泄 |
| 界面 | 深色 / 浅色 / 跟随系统（设置里实时预览）；中文 / English；可拖宽的会话栏与右侧面板（Web page / Files / Editor / Changes / Artifacts / Terminal）；全局快捷键；托盘与系统通知 |
| 扩展 | Skills（`SKILL.md`）、自定义命令、MCP（按组解锁与网关）、`@` 引用工作区文件、粘贴图片、语音输入 |
| 其他入口 | Headless `yy -p`（含 `--json` NDJSON）、`yy mcp` / `yy skill` CLI、`yy mcp serve` 反向暴露工作区工具 |

### 工具一览

工具按组挂载，组表是唯一真源（`internal/toolsurface`，工具清单见 [`docs/generated/facts.md`](docs/generated/facts.md#tools)）。
**核心组始终开启**，其余各组默认关闭，在 设置 › 模型 › 工具（或 `config.json` 的 `tools.<组>`）打开后生效：

| 组（开关） | 工具 | 说明 |
|---|---|---|
| 核心（始终开启） | `read_file` `write_file` `edit_file` `bash` `calculate` `rg` `fetch_url` `web_search` `now` `ask_user` `bash_async` `task_status` `task_stop` | 文件读写改限制在工作区内（`workspace_write` 默认），`rg` 调用本机 ripgrep；`bash_async` 后台运行、结束落盘并通知，`timeout_s` 默认 1800 秒；`fetch_url` 抓整页、`web_search` 查 DuckDuckGo 结果页（无需 key），两者同受 `tools.web` 控制；`calculate` 算术、`now` 本机时间、`ask_user` 弹窗向人提问 |
| 浏览器（`tools.browser`） | `browser_open` `browser_snapshot` `browser_click` `browser_type` `browser_eval` `browser_screenshot` | 直接驱动右侧面板的 WebView2（同一页面同一标签），截图作为图片交给模型 |
| 桌面（`tools.desktop`，仅 Windows） | `desktop_screenshot` `desktop_windows` `desktop_focus` `desktop_mouse` `desktop_keyboard` `desktop_uia` `desktop_window` `desktop_clipboard` `desktop_procs` | 整屏截取、列窗口、置前、鼠标键盘、UIA 控件树与 ref 操作、窗口控制/显示器、剪贴板、进程；每次都审批且不可记住；`Ctrl+Alt+Esc` 急停 |
| 记忆（`tools.memory`，兼容旧 `memory.enabled`） | `memory_read` `memory_search` `memory_list` `memory_write` `memory_delete` `worklog_search` `worklog_read` `worklog_write` | 长期记忆（`~/.yy/memories/`，global + project 两个作用域）与工作记忆；写入全局作用域在任何模式都询问 |
| 远端（`tools.remote`） | `ssh` `ssh_file` | 密钥 / ssh-agent、`~/.ssh/config` 别名、`known_hosts` 校验；`ssh_file` 走 SFTP `read` / `write` / `list`，每次新建连接且不可记住 |
| 脚本（`tools.script`） | `run_script` | goja 只读 JS（`read` / `search` / `fetch` / `store` / `load` / `print`），把多次小调用折成一次，中间内容不进会话 |
| 安装（`tools.install`） | `skill_install` `mcp_add` | 安装 Skill、写入 MCP 配置（每次都审批且不可记住） |
| 调研（`tools.research`） | `research` | 只读研究子代理（独立上下文，只回 ≤8000 字符报告，每次都审批且不可记住） |
| MCP 网关（随 `mcp.mount_tools`） | `request_tools` | 打开 `mcp.mount_tools` 且配置了 server 时挂载：按组解锁 `mcp__<server>__<tool>`（单 server 工具数超过 `gateway_threshold`（默认 15）改为 `list_tools` / `call_tool` 网关）；`mcp_servers.<name>.enabled=false`（或 `yy mcp disable <name>`、设置 › 模型 的 MCP 列表开关）的 server 不挂载、也不进 `<mcp>` 上下文 |
| Skills provider（`skills.provider`） | `load_skill` `read_skill_resource` `run_skill_script` | 开启 skills provider 后由框架提供：加载技能与执行技能脚本（`run_skill_script` 按外部工具审批且不可记住） |

- `tools.web=false` 只关闭 `fetch_url` / `web_search`；浏览器工具是独立组（`tools.browser`），不受它影响。
- `/plan`、`/grill-me` 按只读工具集裁剪挂载；`/tools off` 与 `unsafe` 只挂 4 个基础工具（`read_file` `write_file` `edit_file` `bash`）。
- 旧版本写下的 `config.json` 没有 `tools.migrated` 标记时，首次启动迁到默认核心面（把 `"migrated": true` 写回）并提示一次；原先想继续用的组到 设置 › 模型 › 工具 重新打开即可。

### 审批、沙箱与红线

- **模式**：`auto` 只对危险调用与外部工具询问；`network`（默认）工作区只读放行，写文件 / 执行命令 / 联网 /
  截屏 / 外部工具先询问；`always` 更严格；`unsafe` 全部放行（红线与 `meta` 除外，仅会话级、不落盘）。
- **记住**：审批弹窗可勾选「本会话记住这类调用」或点「始终允许」（写入带签名的规则文件，跨会话生效）；
  动态执行 / 远端 / 桌面 / 安装 / 研究 / MCP 类工具（`run_script`、`browser_eval`、`ssh_file`、`desktop_*`、`skill_install`、`mcp_add`、`request_tools`、`research`、`mcp__*` 等）每次都询问且不可记住。
- **路径规则表**：`floor`（内置、不可放宽）→ 用户 `%USERPROFILE%\.yy\sandbox_rules.json` → `preset` → 默认，
  按路径 × read/write/delete 裁决；用户规则一条路径同时设置读取/写入/删除三档裁决，从上到下首条命中、新规则置顶、可上移下移；
  带 yy 签名，可在设置 › 安全页管理并预览裁决结果。
- **红线**：91 条在所有模式下硬拒（不弹窗、不可批准、工具不执行）；`CONFIG_TAMPER` 拒绝 shell 改写 `~/.yy` 配置，
  `SECRET_EXFIL` 拒绝把凭据发往网络。外挂面同样过红线：`mcp__*` 先解包网关与 compact 参数再按对应 `desktop_*` 规则判定（`headed`、`desktop_sandbox-exec`、`force` 组合键硬拒），
  `bash` 里调用 `dbx` / `playwright-cli` / `agent-desktop` 的只读子命令放行、写库/点击/输入/安装等敏感子命令在 `unsafe` 之外询问、`dbx --allow-dangerous-sql` 硬拒。
- **脱敏**：审批标签对 MCP 只显示 `mcp <server> <tool>`，`desktop_keyboard type` / `desktop_uia set_value` / `desktop_clipboard set` / `browser_type` 只显示目标、不显示输入文本，`research` 只显示工具名；审计 `Sanitize` 打码 URL 凭据与密钥形态后截到 300 字符。
- **信任目录**：未信任目录不读 `AGENTS.md`、不加载项目 skills 与 `.yy/commands`、不注入长期记忆。
- 完整安全边界（shell 无沙箱、审批不是隔离边界、明文数据）见 [`docs/security.md`](docs/security.md)。

### 长期记忆与定时任务

- **长期记忆**：`%USERPROFILE%\.yy\memories\` 下 `global\` 与 `projects\<slug>-<sha8>\` 两个作用域，各一份
  `MEMORY.md` 索引加若干笔记 `.md`；首条消息与压缩摘要后注入索引，模型需要细节再读取。`/memory` 查看、
  `/memory forget` 删除、`/memory tidy` 合并去重；记忆组默认关闭，在 设置 › 模型 › 工具 打开（`tools.memory`，旧字段 `memory.enabled` 仍兼容）。
- **定时任务**：`/schedule add every 30m|daily 09:00 [--same] <提示词>`，到点在项目里新建（或复用）聊天并发出提示词；
  `/schedule list|on|off|run|remove` 管理；排期存在 `%USERPROFILE%\.yy\schedules.json`（带签名），只在 yy 运行时触发。

### 界面与快捷键

- **布局**：左侧会话栏（`PROJECTS` / `CHATS` 两组，可折叠、可拖宽 200–420）；中间对话流；右侧面板
  （Web page / Files / Editor / Changes / Artifacts / Terminal，可拖宽 320–720，`Ctrl+J` 开合）；设置面板两栏
  （General / Model / Security / Usage，通用页含外观、语言、快捷键、更新）。
- **产物预览**：模型写的 HTML / SVG 在独立的 Artifacts 页签打开（`yyart://` + `Untrusted` WebView + CSP），
  调不到 Go 方法、不能联网、不能跨源导航；编辑同一文件时预览原地刷新，卡片在保留多轮快照时显示版本按钮（`v<轮次>`，即该轮开始前的内容）。
- **全局快捷键**：`Ctrl+Alt+Space` 显示/隐藏窗口、`Ctrl+Alt+N` 新建聊天、`Ctrl+Shift+Space` 语音输入、
  `Ctrl+Alt+Esc` 停止当前任务（急停）；发送键与语音键在设置 › 通用 选择，系统快捷键在通用页点击录制或清空。
- **终端**：右侧面板 Terminal 标签，ConPTY 本机 shell 与 SSH 标签（多标签、跟随会话目录、自动选 Nerd Font）；
  终端由你手动操作，不经 Agent 审批，也不在文件沙箱内。
- 窗口后台或最小化时，回复完成 / 等待审批 / `ask_user` 提问发系统通知；关闭窗口留在托盘，单实例。

## 命令

输入框输入 `/` 弹出候选菜单（技能与自定义命令在前），`↑`/`↓` 选择，`Tab`/`Enter` 补全。

| 命令 | 作用 |
|---|---|
| `/new` `/clear` `/resume [name\|id]` `/fork` `/rename <name>` | 会话：新建 / 清空 / 继续 / 分叉 / 重命名 |
| `/undo` `/rewind-files` | 撤销上一轮文件改动（优先每轮目录快照，退回文件留底） |
| `/diff` `/export` | 列出本会话文件改动与快照 / 导出 Markdown |
| `/context` `/compact` | 上下文占比与用量 / 手动摘要压缩 |
| `/model [name]` | 查看或切换模型（切换后上下文重开） |
| `/skills` `/init` `/mcp` | 列出技能 / 生成项目 `AGENTS.md` / 列出 MCP server |
| `/memory [list\|forget\|tidy] [global\|project]` | 查看、删除、整理长期记忆 |
| `/schedule [list\|add\|remove\|on\|off\|run]` | 定时任务 |
| `/plan [on\|off]` | 只读规划模式：只挂只读工具，不改文件不跑命令 |
| `/grill-me [on\|off\|主题]` | 追问模式：逐轮提问并附推荐答案，与 `/plan` 互斥 |
| `/unsafe [on\|off]` `/tools [on\|off]` | 会话级 unsafe / 只挂 4 个基础工具（互斥） |
| `/doctor` | 诊断：配置路径、模型、审批、沙箱、压缩、扩展、记忆、定时任务等 |
| `/stop` `/help` `/exit` | 停止当前运行 / 命令列表 / 退出 |

## Headless 与 CLI

```bash
yy -p "解释一下这个项目"          # 问一次，回答写到 stdout
yy -p - < prompt.txt             # 从 stdin 读 prompt
yy -c -p "继续刚才的话题"         # 续最近一个有 transcript 的会话
yy -p "列出文件" --json           # NDJSON：text / step / step_end / approval / result / error
```

退出码：`0` 成功；`1` 运行失败；`2` 用法错误或空 prompt。headless 下审批一律拒绝并记录。

```bash
yy mcp list|add|enable|disable|tools|call|remove     # 管理 stdio / HTTP MCP server（enable/disable 切单个 server 的挂载开关）
yy skill list|add|remove              # 安装本地文件夹或 git 仓库里的 Skill
yy mcp serve [--workspace <dir>]      # 反向把工作区工具以 MCP stdio 提供给其他客户端
```

## 配置

数据目录在 `%USERPROFILE%\.yy\`（目录 0700、文件 0600）：

| 路径 | 内容 |
|---|---|
| `config.json` | 主配置（带 `.sig` 签名；未签名或被改动按默认读取） |
| `auth.json` | API key（DPAPI 加密，仅当前 Windows 账户可解） |
| `sessions/` | 会话 transcript、meta、journal、`outputs/`、`sideeffects.jsonl` |
| `memories/` `skills/` `commands/` `AGENTS.md` | 长期记忆、用户级技能、自定义命令、用户级指令 |
| `sandbox_rules.json` `standing_rules.json` `hooks.json` `schedules.json` | 路径规则 / 始终允许 / 生命周期 hooks / 定时任务（均带签名） |
| `approvals.json` `audit.jsonl` `logs/yy.log` | 审批记录 / 哈希链审计日志 / 运行日志 |
| `%LOCALAPPDATA%\yy\` | 签名密钥、审计密钥与锚点、锁文件、`natives/` 终端库缓存 |

`config.json` 主要字段（未写即默认）：

```json
{
  "provider": "openai",
  "api": "chat",
  "baseURL": "https://api.openai.com/v1",
  "model": "gpt-4.1-mini",
  "approval": "network",
  "sandbox": "workspace_write",
  "language": "en",
  "theme": "system",
  "checkUpdates": true,
  "tools": { "web": true, "browser": false, "desktop": false, "memory": false, "remote": false, "script": false, "install": false, "research": false, "max_calls_per_turn": 30, "migrated": true },
  "cost": { "max_per_turn_usd": 0 },
  "memory": { "enabled": true },
  "compaction": { "enabled": true, "percent": 75, "reserve_tokens": 0, "keep_recent_tokens": 20000 },
  "mcp": { "mount_tools": false, "gateway_threshold": 15 },
  "mcp_servers": {},
  "skills": { "provider": false },
  "shortcuts": { "send": "enter", "voice": "ctrl+shift+space" }
}
```

- `api`：`chat`（Chat Completions，默认）或 `responses`（Responses API）。
- `checkUpdates`：启动时检查一次更新，默认开启；关闭后仍可在 设置 › 通用 手动检查。
- `compaction.percent` 有效范围 50–95（越界按 75）；`reserve_tokens > 0` 时直接按水位计算。`compaction.tiers=true` 时改用三层预算：到 50% 剪枝较早的工具结果、到 70% 摘要、到 90% 硬收敛（默认关）。
- `bash.cwd_tracking=true` 时同回合里 `cd` 的结果带到下一条命令（仅限工作区内，越界会拒绝整条命令），默认关。
- `tools.<组>`：可选工具组开关（`browser` / `desktop` / `memory` / `remote` / `script` / `install` / `research`），
  不写按默认关闭；核心组始终挂载（组表见 `internal/toolsurface`）；`desktop` 仅在 Windows 生效；
  `tools.web=false` 只关闭 `fetch_url` / `web_search`。旧配置没有 `migrated` 时首次启动迁到核心面并提示一次。
- `mcp.gateway_threshold`：单 server 工具数超过该值改用 `list_tools` / `call_tool` 网关；写 0 关闭网关。
- `mcp_servers.<name>.enabled`：写 `false` 关闭该 server（不写按开启）；`yy mcp disable/enable <name>` 与设置页 MCP 列表开关写的就是这个字段，关闭的 server 不挂载工具、不进 `<mcp>` 上下文、`/mcp` 标 `(disabled)`。
- 模型价格与上下文窗口内置在 `internal/models`，可用 `%USERPROFILE%\.yy\models.json` 覆盖（美元 / 百万 token）。
- 其余字段（`window` 布局、`stt` 语音转写、`extensions`、`projects` 等）按需写入即可，缺省值见 `internal/app/config.go`、`internal/app/configtools.go` 与 `internal/app/compactconfig.go`。

## 构建与测试

需要 Go 1.27+（mygo 要求 `go 1.27.3`），`go.mod` 锁定 mygo 与 agent-framework-go 的伪版本：

```bash
go run ./cmd/yy          # 直接运行（带控制台，方便看日志）
build.cmd                # 正式构建：go build -trimpath -ldflags "-s -w -H=windowsgui" -o yy.exe ./cmd/yy
release.cmd              # 一键发布：测试 → go tool mygo build → 打包 dist/（安装包 + 签名更新 + 免安装 zip）
go test ./...            # 全量测试（假 SSE，不调真实模型）
go test ./internal/archtest   # 架构门禁：文件 ≤500 行、包行数预算、依赖方向、docs 注册表与门禁 D0–D13、facts 一致、产品核心门禁
```

后续任何需求（含调研落地）必须先按 [`docs/product-discipline.md`](docs/product-discipline.md) 审计：是否导致产品目标漂移、是否带来安全风险；审计结论填进 PR 的 `Product discipline audit` 段。

`-H=windowsgui` 让 exe 是 GUI 子系统，双击不弹控制台；headless 模式需要时附着父控制台，管道重定向仍可用。

- **CI**（`.github/workflows/ci.yml`）：windows-latest 上 `gofmt` / `go vet` / `go test ./...` /
  `-race ./internal/...` / `build.cmd`，ubuntu 上 `GOOS=linux go build ./...` 交叉编译。必需门禁作业
  `Gates` 额外单独跑 `internal/archtest`、`internal/eval`、`internal/approval`、`internal/toolsurface`
  以及 `TestDefaultSurfaceBudget` / `TestToolSurfaceMatrix` / `TestSecurityCommitments`；视觉基线 job
  只在手动触发（`workflow_dispatch`）时运行，不作门禁。
- **视觉基线**：`YY_GOLDEN=1 go test -run TestGolden ./internal/app`；重写基线用 `MYGO_UPDATE_GOLDEN=1`。
- **评测**：`internal/eval` 的 golden 行为用例（`internal/eval/testdata/golden`，脚本化假模型跑真实 `runCore`，
  含默认工具面与 browser/desktop/research/MCP 外挂面的开关、审批与红线），基线在
  `internal/eval/testdata/baseline.json`；改提示词或增改用例后用
  `YY_EVAL_UPDATE=1 go test ./internal/app -run '^TestGoldenEval$' -count=1` 刷新。
- **发布**：改 `mygo.json` 的 `version` 与 `CHANGELOG.md` 对应小节 → 推送 `main` 等 CI 绿 → 打 `v*` 标签触发
  `release.yml`（构建、签名、上传安装包 / 免安装 zip / 更新文件并发布）；细节见 [`docs/release.md`](docs/release.md)。

## 文档

| 文档 | 内容 |
|---|---|
| [`docs/README.md`](docs/README.md) | 文档总索引（机器可读注册表 `docs/registry.json`） |
| [`docs/security.md`](docs/security.md) | 安全模型与边界 |
| [`docs/product-discipline.md`](docs/product-discipline.md) | 产品纪律：目标、漂移轴与需求准入审计（目标漂移 + 安全风险） |
| [`docs/release.md`](docs/release.md) | 发布、签名与自动更新 |
| [`docs/roadmap.md`](docs/roadmap.md) | 后续开发路线 |
| [`docs/port-design.md`](docs/port-design.md) | 移植设计与阶段验收 |
| [`docs/handover.md`](docs/handover.md) | 交接日志 |
| [`docs/yy-vs-teststudio-agent-compare.md`](docs/yy-vs-teststudio-agent-compare.md) | 与 TestStudio Agent 层对比 |

## 已知边界

- **shell 无沙箱**：`bash` 以当前用户权限运行；文件沙箱与路径规则只管文件工具（含 `run_script` 的读），
  审批与红线是防误操作，不是隔离边界。
- **明文数据**：API key 经 DPAPI 加密，但 transcript、目录快照、导出与文件留底为明文。
- **模型接口**：OpenAI 兼容 Chat Completions / Responses API；Azure/Foundry、Anthropic 需另接 provider。
- **SSH / 桌面**：`ssh` 与 `ssh_file` 不支持密码交互与持久会话；`desktop_*` 只支持 Windows，
  批准后仍可能点到或输入到预期之外的窗口。
- **后台与定时任务**：只在 yy 进程运行时存在或触发；退出 yy 即停止全部后台任务，错过的定时点下次启动补跑一次。
- **浏览器工具**：只驱动右侧面板 WebView2（headless 不可用）；需要完整 Chromium 自动化时用外部
  Playwright/CDP（`WEBVIEW2_ADDITIONAL_BROWSER_ARGUMENTS=--remote-debugging-port=9222`）。
- 更多细节见 [`docs/security.md`](docs/security.md) 与 [`docs/handover.md`](docs/handover.md)。

## License

MIT — see [LICENSE](LICENSE). Third-party notices are in [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md).
