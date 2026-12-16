# yy

<img src="internal/app/resources/icon.png" width="88" alt="yy">

一个用 Go 写的桌面 Agent：窗口由 [mygo](https://github.com/egoist/mygo) 自己绘制（原生 UI，不是 WebView），
对话与工具调用由 [Microsoft Agent Framework for Go](https://github.com/microsoft/agent-framework-go) 驱动，
模型走任意 OpenAI 兼容接口。也可以不开窗口，用 `yy -p` 在命令行里问一次。

界面是深色单窗口、居中的对话流、底部圆角输入区；左边是可折叠、可拖宽的会话栏，
右边是可折叠的工具面板（网页 / 文件 / Markdown 编辑器），中间分隔线可拖动。
侧栏底部单独一块固定区域放主题按钮和设置齿轮，不会被会话列表顶走。

![深色，一次完成的运行](screenshots/yy-dark-answer.png)

## 功能

- **对话**：流式 Markdown（标题、表格、代码块、引用、任务列表），步骤与耗时显示在回答上方；
  运行中显示当前命令与耗时；每轮 meter 显示上下文占比、token、成本与耗时；可停止、可中途补充指令。
- **工具**：`read_file` / `write_file` / `edit_file` / `bash` / `calculate`，以及可关闭的 `fetch_url`。
  文件工具限制在工作区文件夹内（`workspace_write` 默认），`bash` 由本机 shell 执行。
- **审批与红线**：四种模式 `auto` / `network` / `always` / `unsafe`；审批弹窗显示工具、参数摘要、当前模式，
  可勾选「本会话记住此工具」；红线表（≥50 条）在所有模式下硬拒，工具不会执行。
- **unsafe 模式**：会话级开关（不落盘），只挂 4 个基础工具，不弹审批、关闭文件沙箱、提示词缩成 4 行；
  窗口标题与界面显示 `UNSAFE` 标记；红线仍然硬拒。
- **信任目录**：首次在项目文件夹发消息时询问是否信任；未信任目录不读 `AGENTS.md`、不加载项目 skills 与 `.yy/commands`。
- **会话**：落盘到 `%APPDATA%\yy\sessions\<id>\`，重启后恢复列表与对话；支持新建、继续、分叉、重命名、
  置顶、删除（进回收站）、撤销文件改动、`/export` 导出 Markdown。
- **Skills 与自定义命令**：用户级与项目级 `SKILL.md`、`.yy/commands/*.md`（`$ARGUMENTS`），
  `/skills` 列表、`/NAME` 调用；可选的 skills provider 提供 `load_skill` 等原生工具。
- **MCP**：`yy mcp` CLI 管理 stdio / streamable HTTP server 与 `tools` / `call`；默认只在首条消息里列 server 名，
  可选把工具挂成 `mcp__<server>__<tool>` 并走审批。
- **桌面界面**：可折叠/可拖宽的会话栏（最近、项目、聊天三组），右侧 Web page / Files / Markdown 面板，
  设置面板（Provider、Base URL、Key、Model、审批模式、沙箱、MCP、Skills、信任目录），托盘与单实例。
- **Headless**：`yy -p "..."`、`yy -p -`（stdin）、`--json`（NDJSON 每行一个事件）、`yy -c -p "..."` 续最近会话。

安全边界（shell 无沙箱、审批不是隔离边界、密钥与 transcript 权限）见 [`docs/security.md`](docs/security.md)；
剩余工作与交接信息见 [`docs/handover.md`](docs/handover.md)。

## 构建与运行

需要 Go 1.27+（mygo 要求 `go 1.27.3`）。仓库里 `go.mod` 用 `replace` 指向本机的两个框架源码：

```go
replace github.com/egoist/mygo => C:/Users/Administrator/Desktop/mygo
replace github.com/microsoft/agent-framework-go => D:/github/mygo/agent-framework-go
```

按本机实际路径调整后：

```bash
go run ./cmd/yy          # 直接运行（会有控制台，方便看日志）
build.cmd                # 正式构建：无控制台、可拖动的 yy.exe
```

`build.cmd` 里的构建命令就是加上 `-H=windowsgui`：

```bash
go build -trimpath -ldflags "-s -w -H=windowsgui" -o yy.exe ./cmd/yy
```

`-H=windowsgui` 决定这个 exe 是 GUI 子系统，双击不会弹出 cmd 窗口。
GUI 构建下 stdout 默认不可见；headless 模式会在需要时附着父控制台，`yy -p ... > out.txt` 或管道重定向仍然可用。

一键发布（默认先跑全量测试 → 构建 → 打包到 `dist/`）：

```bash
release.cmd                   # 版本取 git describe（无 tag 时为提交号，如 5b8ffbe）
release.cmd v0.1.0            # 指定版本号，注入 yy --version 与 /doctor
release.cmd v0.1.0 -notest    # 跳过测试，只构建与打包
```

产物在 `dist/`（不纳入版本控制）：

```
dist/
  yy-<version>-windows-amd64/
    yy.exe
    README.md
    docs/security.md, docs/port-design.md, docs/handover.md
  yy-<version>-windows-amd64.zip
```

版本号通过 `-ldflags "-X yy/internal/app.Version=<version>"` 注入，`yy --version` 与 `/doctor` 的 `Version:` 行可查看。

窗口用 `TitleBarHidden`（系统按钮仍在右上角），顶栏那一条标记了 `ui.Element.DragWindow()`：
按住空白处可以拖动窗口，双击按系统标题栏的习惯最大化/还原。

## 首次使用

先点侧栏底部的齿轮打开设置，填入下面几项，才能向模型提问；没有 API Key 时，发送会在会话里给出提示，不会模拟回复：

| 字段 | 说明 |
|---|---|
| Provider | 目前只有 `openai`（OpenAI 兼容接口） |
| Base URL | 例如 `https://api.openai.com/v1`、`https://api.deepseek.com/v1`、本地 vLLM/Ollama 的 `/v1` |
| API key | 对应服务的密钥 |
| Model | 模型名，例如 `gpt-4.1-mini`、`deepseek-chat` |
| Approval mode | `auto` / `network` / `always`（`unsafe` 只能通过 `/unsafe` 临时开启，不落盘） |
| Sandbox | `workspace_write`（默认）/ `off` / `danger_full_access` |
| MCP servers | 已配置的 server 列表与 `Mount MCP tools` 开关 |
| Skills | `Use the skills provider` 开关 |
| Trusted folders | 已添加项目的信任状态 |

主题不在这里：侧栏左下角的 yy 图标点一下就在深色/浅色之间切换。

首次运行的环境变量也可以给初值：`OPENAI_BASE_URL`、`OPENAI_API_KEY`、`OPENAI_MODEL`。

设置保存在 `%APPDATA%\yy\config.json`（目录 0700、文件 0600，Key 以明文存放，仅本机使用）。
配置里的 `approval` 若写成 `unsafe` 会按 `auto` 读取；`sandbox` 默认 `workspace_write`。

## 配置

`%APPDATA%\yy\config.json` 的主要字段：

```json
{
  "provider": "openai",
  "baseURL": "https://api.openai.com/v1",
  "apiKey": "sk-...",
  "model": "gpt-4.1-mini",
  "theme": "system",
  "approval": "auto",
  "sandbox": "workspace_write",
  "projects": [{"name": "demo", "path": "D:\\demo", "trusted": true}],
  "tools": {"web": true},
  "mcp_servers": {
    "fs": {"command": "npx", "args": ["-y", "@modelcontextprotocol/server-filesystem", "D:\\demo"]},
    "remote": {"url": "https://example.com/mcp", "headers": {"Authorization": "Bearer ..."}}
  },
  "mcp": {"mount_tools": false},
  "skills": {"provider": false},
  "tool_output_max_chars": 20000,
  "hooks": {
    "on_session_start": "",
    "pre_bash": "",
    "post_bash": "",
    "post_turn": ""
  },
  "compaction": {
    "enabled": false,
    "window": 0,
    "reserve_tokens": 16384,
    "keep_recent_tokens": 20000
  },
  "extensions": {
    "todo": false,
    "plan": false,
    "file_memory": false,
    "llm_classifier": false,
    "otel": false
  },
  "trashSessions": true
}
```

- 默认零配置可用：`workspace_write`、`auto`、压缩关、todo/plan/memory 等扩展全关、MCP/skills 为空。
- 模型价格与上下文窗口内置在 `internal/models`，可在 `%APPDATA%\yy\models.json` 覆盖：
  `{"my-model": {"input": 0.5, "cached": 0.1, "output": 1.5, "context_window": 128000}}`（美元/百万 token）。
- 用户级 `AGENTS.md`、`skills/`、`commands/` 放在 `%APPDATA%\yy\` 下；项目级内容只在信任目录读取。
- 仓库内的文件不能新增 MCP server、不能改 hooks 或审批/沙箱设置。
- 数据目录：`sessions/`（transcript、meta、journal）、`file-history/`（文件改动留底）、`exports/`（`/export` 输出）。

## 命令

输入框里输入 `/` 会弹出候选菜单（技能与自定义命令在前，内置命令在后）。未识别的 `/xxx` 不会发给模型，
会在本地提示并给出最接近的命令建议。

| 命令 | 作用 |
|---|---|
| `/new` | 新建会话 |
| `/clear` | 清空当前会话消息 |
| `/resume [name\|id]` | 继续指定会话 |
| `/fork` | 分叉当前会话 |
| `/rename <name>` | 重命名当前会话 |
| `/undo`、`/rewind-files` | 撤销上一轮文件工具改动（从留底还原） |
| `/skills` | 列出当前文件夹可用的技能 |
| `/mcp` | 列出配置的 MCP server 与挂载开关 |
| `/model [name]` | 查看或切换模型（切换后上下文重开） |
| `/context` | 查看上下文占比、token、成本、轮次与耗时 |
| `/diff` | 列出本会话记录的文件改动 |
| `/export` | 导出当前会话为 Markdown |
| `/compact` | 手动压缩较早历史（需开启或超窗口） |
| `/unsafe [on\|off]` | 会话级 unsafe 开关（不落盘，与 `/tools` 互斥） |
| `/tools [on\|off]` | 会话级只挂 4 个基础工具（与 `/unsafe` 互斥） |
| `/doctor` | 显示配置路径、shell、模型、审批、沙箱、扩展、目录等诊断信息 |
| `/help` | 列出内置命令 |
| `/stop` | 停止当前运行 |
| `/exit` | 退出 yy |

## Headless

```bash
yy -p "解释一下这个项目"                 # 问一次，回答写到 stdout
yy -p - < prompt.txt                     # 从 stdin 读 prompt
yy -c -p "继续刚才的话题"                # 续最近一个有 transcript 的会话
yy -p "列出文件" --json                  # NDJSON：每行一个 JSON 事件
```

`--json` 的事件类型：`text`（增量文本）、`reset`、`step`、`step_end`、`approval`（无交互时一律拒绝并记录
`decision:"denied"`）、`result`（最终文本、轮数、token、成本、耗时）、`error`。

退出码：`0` 成功；`1` 运行失败（无 API key、模型请求失败等）；`2` 用法错误或空 prompt。
headless 没有信任弹窗，未信任的项目目录按未信任处理。

MCP 管理同样是命令行子命令，在窗口与单实例锁创建之前分发：

```bash
yy mcp list
yy mcp add demo -- node server.js
yy mcp add remote --url https://example.com/mcp --header "Authorization: Bearer x"
yy mcp tools demo
yy mcp call demo read_file '{"path":"a.txt"}'
yy mcp remove demo
```

## 界面

### 侧栏与项目

- 侧栏从上到下是三个分组：`RECENT`（最近 5 条会话，跨所有项目）、`PROJECTS`、`CHATS`（不属于任何项目的会话）。
  三个分组各占同样高的空间、各有自己的滚动条；点各自的标题行（左边的箭头会跟着变向）就能折叠/展开整个分组。
- 项目行只显示名字，完整路径在悬浮提示里。`PROJECTS` 右边的 `+` 选一个文件夹就是新项目；每行 `⋯` 有
  `New chat`、`Show the folder`、`Rename…`、`Remove`。
- 会话行显示标题、时间与 meter（`ctx N% · N tok · $cost · Ns`）；悬停时时间位置变成 `⋯`
  （`Rename…` / `Pin to top` / `Delete`）；置顶会话排在组内最前。
- 侧栏与聊天区之间的分隔线可拖动调宽（默认 252，最小 200，最大 420），双击回到 252；收起时侧栏连分隔线一起消失。
- 每个会话在 agent 里有自己的 session；重启后从 `%APPDATA%\yy\sessions\<id>\` 恢复列表与对话。
- 两处踩过的坑：`⋯` 用 `PopoverMenuButton`（左键展开，mygo 的 `PopoverMenu` 是右键菜单）；
  24px 的小按钮上不要加 `Tooltip`，提示浮层会盖住按钮本身导致点击落空。

### 右侧面板

| 标签 | 内容 |
|---|---|
| Web page | 地址栏 + 后退/前进/刷新，页面由系统 WebView2 渲染；没输地址时是起始页；键入网址回车打开，键入几个词则用 DuckDuckGo 搜索 |
| Files | 文件浏览器：从主目录开始，`↑` 上一级、右侧按钮换文件夹；文本文件点开送进 Markdown 编辑器 |
| Markdown | 编辑器 / 预览两态，`Open a file` 选文件、`Save` 存回原路径；未保存时文件名旁有小圆点 |

- 开合按钮在最小化键左边（面板开着时在面板标题栏里），快捷键 `Ctrl/Cmd+J`；拖中间分隔线调宽
  （默认 400，最小 280，最大 720），双击回到 400。
- `ui.WebView` 放在 `ui.Show(cond, page, startPage)` 里而不是 `ui.Dynamic`（后者按内容量高，web view 会拿到 0 高度）。

### 对话与对话框

- `Enter` 发送，`Shift+Enter` 换行；运行中点发送键变成的方钮停止。回答流式渲染并自动跟到底部，
  往上滚不会抢滚轮。
- 自己的消息靠右，可原地编辑重发（Enter/Send 重发，Esc/Cancel 放弃）；右侧边缘是会话导航条。
- 审批弹窗显示工具名、参数摘要、`Mode: ...` 与 `Remember this tool for this session` 复选框，Deny / Allow；
  取消或超时按拒绝处理，理由回给模型。
- 信任弹窗首次在项目文件夹发送时出现，选择写入配置。
- 关闭窗口留在托盘（Open yy / New chat / Quit yy）；单实例；`Quit yy` 真正退出并撤掉托盘图标；窗口不置顶。
- 设置面板可滚动，包含 Provider、Base URL、API key、Model、Approval mode、Sandbox、MCP servers、Skills、Trusted folders。

## 图标与窗口按钮

图标是靛蓝渐变圆角方块上的白色 `yy`（`#6F68FF → #4633D9`，135°），`internal/app/resources/icon.png` 为 1024×1024 原图，
`internal/app/resources/tray.png` 为 32×32 托盘图标，`cmd/yy/app.ico` 与 `cmd/yy/rsrc_windows_amd64.syso` 供 exe 使用。重新生成：

```bash
YY_ICON=1 go test -run TestIcon ./internal/app         # 画出 internal/app/resources/icon.png 与 cmd/yy/app.ico
rsrc -ico cmd/yy/app.ico -o cmd/yy/rsrc_windows_amd64.syso -arch amd64
build.cmd
```

窗口右上角系统按钮由 `buttons.go` 按主题切换深浅字形（`Window.SetWindowButtonsTheme`）。

## 测试

```bash
go test ./...            # 全量：内部包 + internal/app 端到端（假 SSE 服务，不调真实模型）
go vet ./...
YY_SNAPSHOT=1 go test -run TestSnapshots ./internal/app   # 重新生成 screenshots/yy-*.png
```

- 关键包（`internal/policy`、`internal/approval`、`internal/sandbox`、`internal/transcript` 等）可用
  `go test -race ./...` 跑竞态检测，需要本机有 C 编译器（cgo/gcc）；本仓库开发机上未安装 gcc，
  因此 `-race` 需在具备 gcc 的环境补跑。
- `internal/app` 流程测试用 `ui.Tester` 离屏驱动真实视图，覆盖发送/流式渲染、审批通过/拒绝、信任询问、
  unsafe 与 `/tools`、命令、设置面板、会话恢复、headless NDJSON 与退出码等。
- 安全回归：`go test ./internal/policy ./internal/approval ./internal/sandbox ./internal/prompt`。
- 界面图由 `ui.Render` / `ui.Tester.Image` 离屏渲染，web view 是系统子视图，离屏图里没有它。

## 目录结构

```
yy/
  cmd/yy/
    main.go       入口：调用 internal/app.Main，传递命令行参数与退出码
    app.ico       图标源文件
    rsrc_windows_amd64.syso  Windows 资源（图标），随 main 包链接
  internal/app/   桌面应用与 CLI 实现（package app）
    entry.go      Main：mcp / headless 子命令分发、窗口、托盘、单实例
    resources/    运行时嵌入的资源（icon.png、tray.png）
    view.go       窗口 UI：顶栏 / 对话 / 输入区 / 设置与审批对话框
    chat.go       会话状态（turn、step、信号）、发送、命令分发、计时、自动滚动
    commands.go   /mcp /model /context /diff /export /tools /doctor /help /exit 与未知命令建议
    slash.go      / 候选菜单
    sidebar.go    左侧会话栏、审批弹窗、模型与审批选择器、会话 meter
    projects.go   项目：新建 / 进入 / 改名 / 移除
    conversations.go 会话模型：新建、切换、标题、置顶、删除
    sessions.go   会话落盘恢复、fork、rename、/undo
    trust.go      信任询问弹窗
    context.go    工作区、上下文块、技能与命令发现
    agent.go      Agent Framework 接线：工具表、审批链、流式更新、runCore
    skills_provider.go  skills provider 与脚本执行
    mcptools.go   MCP 工具挂载
    tools.go      calculate 与 fetch_url
    headless.go   -p / --json / -c 命令行模式
    headless_*.go Windows 下附着控制台 / 其他平台空实现
    config.go     config.json 读写与默认值
    llm.go        摘要器与 LLM 分类器
    theme.go / icons.go / buttons.go / panel.go / browser.go / explorer.go / doceditor.go / tray.go / logo.go / dib.go
    *_test.go     单元测试与 phase3–7 端到端流程测试（假 SSE + ui.Tester）
  internal/       approval / compact / hooks / mcp / models / policy / prompt / sandbox /
                  session / skills / tools / transcript
  docs/           port-design.md（设计与阶段验收）、security.md（安全模型）、handover.md（交接与剩余工作）
  .ai-memory/     工作记忆：project_memory.md（项目记忆）、handoff.md（交接检查点）
  screenshots/    深色、浅色、进行中的界面图
  build.cmd       Windows GUI 快速构建脚本（输出根目录 yy.exe）
  release.cmd     一键发布：测试 → 构建 → 打包到 dist/（版本号可注入）
  dist/           发布产物目录（构建生成，不纳入版本控制）
```

几个实现要点：

- **原生 UI**：view 只构建一次，状态放在 `ui.Signal` 里，属性绑定信号；流式文本写进 `turn.text`，
  `markdown.Stream` 增量渲染，步骤写进 `turn.steps` 用 `ui.For` 渲染。
- **线程**：Agent 在 goroutine 里跑，所有 UI 变更都经 `Context.Post` 回主线程；取消用 `context`。
- **主题**：`ui.Context.SetThemes(light, dark)` + `SetTheme(nil/light/dark)`；颜色用 `style.LightDark` 表达两套主题。

## 已知边界

- **shell 无沙箱**：`bash` 以当前用户权限运行，文件沙箱只管文件工具；审批与红线是防误操作，不是隔离边界。
- **明文数据**：API key 在 `config.json`（0600），transcript、导出与留底均为明文；详见 `docs/security.md`。
- 只接了 OpenAI 兼容的 Chat Completions；Azure/Foundry、Anthropic 需要另接 provider。
- `/undo` 只还原 `write_file` / `edit_file` 的留底，不覆盖 `bash` 对文件做的改动（每轮目录快照未实现）。
- 自动压缩默认关闭，仅作上下文溢出兜底；`todo`/`plan`/`file_memory`/`llm_classifier`/`otel` 扩展默认关闭。
- `Voice` 按钮置灰未实现；面板文件浏览器只读浏览，编辑器一次一个文件；窗口大小与面板宽度只在本次运行有效。
- 托盘里如果已经堆着几个 yy 图标，那是旧版每次启动留下的空壳（进程已退出，图标还在），鼠标划过或重启资源管理器会消失。
