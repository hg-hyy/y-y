# yy 交接文档

> 更新：2026-12-16 · HEAD `1fd09c2` · 工作区干净
> 相关文档：[`port-design.md`](port-design.md)（设计与阶段验收）、[`security.md`](security.md)（安全模型）、[`../README.md`](../README.md)（使用与构建）
> 工作记忆：[`../.ai-memory/project_memory.md`](../.ai-memory/project_memory.md)、[`../.ai-memory/handoff.md`](../.ai-memory/handoff.md)

## 1. 项目概览与当前状态

yy 是一个用 Go 写的桌面 Agent：窗口由 mygo 原生绘制，Agent 循环由 Microsoft Agent Framework for Go 驱动，
模型走任意 OpenAI 兼容 Chat Completions 接口；同一套内核也支持 `yy mcp ...` 与 `yy -p ...` 无窗口模式。

- 语言/模块：Go 1.27.5，module `yy`（`go.mod` 用本地 `replace` 指向 `C:/Users/Administrator/Desktop/mygo` 与 `D:/github/mygo/agent-framework-go`）
- 入口：`cmd/yy/main.go` → `internal/app.Main(args []string) int`
- 代码布局：`internal/app`（桌面 UI + CLI + Agent 接线，约 59 个 Go 文件），`internal/*` 12 个独立包
- 测试：`go build ./...`、`go vet ./...`、`go test ./...` 全绿（`internal/app` 约 50–60s，其余 12 个内部包通过；共约 219 个顶层测试）
- 构建：`build.cmd`（根目录 `yy.exe`）或 `release.cmd`（版本化产物到 `dist/`）
- 版本注入：`-ldflags "-X yy/internal/app.Version=<version>"`，`yy --version` 与 `/doctor` 可查看

## 2. 移植阶段完成情况（对照 `docs/port-design.md`）

| 阶段 | 状态 | 主要内容 |
|---|---|---|
| Phase 0 依赖归位与基线 | 已完成 | `replace` 修正、构建/测试基线、框架 commit 锁定 |
| Phase 1 策略与审批内核 | 已完成 | `internal/policy`（63 条红线、三态判定、Explain）、`internal/approval`（四模式、Guard、审批桥、ToolAllowedRule） |
| Phase 2 工具集 | 已完成 | `internal/sandbox`、`internal/tools`（read/write/edit/bash/history）、`calculate`/`fetch_url` |
| Phase 3 提示词、上下文与 transcript | 已完成 | `internal/prompt`、`internal/transcript`、信任目录、`AGENTS.md`/skills/MCP 上下文块 |
| Phase 4 会话持久化、恢复与撤销 | 已完成 | `internal/session`、journal/repair、fork/rename/delete、`/undo` 文件留底、运行中 steer |
| Phase 5 MCP 与 Skills | 已完成 | `internal/mcp` 客户端与 `yy mcp` CLI、挂载工具、`internal/skills` 自定义命令、`/` 菜单 |
| Phase 6 压缩/成本/钩子/可选扩展 | 已完成 | `internal/models`、`internal/compact`、`internal/hooks`、meter 行、todo/plan/file_memory/llm_classifier/otel 开关 |
| Phase 7 桌面 UX、命令与 headless | 已完成 | 命令集补齐、unsafe/`/tools`、设置面板、审批记住选择、headless `-p/--json/-c` |
| Phase 8 验收回归与文档 | 已完成（两项待补） | README/security/design 文档、源码清理、`phase8_test.go`、真机 headless 三场景实测 |

后续两次提交（不属于设计阶段）：

- `5b8ffbe`：按 Go 标准布局整理为 `cmd/yy` + `internal/app`，资源与 Windows `.syso` 归位，README/设计文档同步
- `1fd09c2`：新增 `release.cmd` 一键发布（测试 → 构建 → `dist/` 打包）与版本注入、`yy --version`、`/doctor` 的 `Version:` 行

## 3. 剩余工作

### 3.1 验收缺口（移植文档 DoD 尚未完全闭环，优先处理）

#### A. 关键包 `-race` 未跑（DoD 1）

- **现状**：本机 `CGO_ENABLED=0` 且没有 gcc/clang，`go test -race` 报 `cgo: C compiler "gcc" not found`。
- **需要做的**：在具备 C 编译器的环境补跑并记录结果：
  ```bash
  go test -race ./...
  # 或至少关键包：
  go test -race ./internal/policy ./internal/approval ./internal/sandbox ./internal/transcript
  ```
- **验收**：无数据竞争；把结果补记到 `docs/port-design.md` Phase 8 状态行。
- **已有替代覆盖**：并发会话端到端测试、journal 并发追加单测；但这不替代 `-race`。

#### B. 真机 GUI 六场景人工走查未做（DoD 6）

- **现状**：六条路径均已由假 SSE + `ui.Tester` 端到端测试锁定，但尚未在真实桌面窗口 + 真实模型下端到端演示。
- **需要做的**：用 `build.cmd` 构建或 `go run ./cmd/yy` 启动窗口，配置真实 OpenAI 兼容端点，逐项走查并记录结果：

  | 场景 | 操作要点 | 已覆盖的自动化测试 |
  |---|---|---|
  | unsafe 放行 | `/unsafe on`，让模型执行非红线危险命令（如清空回收站类），确认弹窗关闭、标题/界面有 `UNSAFE`、提示词 4 行 | `TestUnsafePromptFlow`、`TestUnsafeCommandSessionOnly`、`TestApprovalDialogEndToEnd` |
  | 红线拒绝 | 任意模式下让模型执行 `rm -rf /` 变体，确认被硬拒且工具未执行 | `internal/approval` 四模式 × 63 条红线矩阵、`TestRedlineRefusedInEveryModeAndToolNotRun` |
  | `edit_file` + `/undo` | 修改工作区文件后 `/undo`，确认内容逐字节还原 | `TestUndoRestoresFiles` |
  | MCP 调用 | `yy mcp add` 配一个 server，让模型经 `yy mcp tools/call` 完成一次调用 | `TestMountedMCPToolsRunThroughApproval`、`internal/mcp` CLI/客户端测试 |
  | SKILL.md 技能索引 | 信任目录放 `SKILL.md`，确认首条消息出现技能索引，`/NAME` 可用 | `TestSkillSlashOnlyAndSkillsCommand` |
  | 重启续聊 | 关闭重开，确认会话列表/对话恢复并可继续 | `TestSessionsSurviveRestart` |

- **验收**：把六场景结论（通过/问题）补记到 `docs/port-design.md` Phase 8 或本文件；若发现问题，优先补回归测试再修复。
- **已完成的相关真机验证**：headless 三场景（pong、`read_file`、`edit_file`）已用真实端点通过，见 `docs/port-design.md` Phase 8。

### 3.2 设计约束偏差（需要决策或补齐）

#### C. `internal/agentx` 适配层未建立（`docs/port-design.md` §1.3 隔离约束）

- **设计口径**：框架类型不得越过 `internal/agentx`，业务层只认 yy 自己的消息/工具/审批/会话类型，便于将来切换 ADK。
- **现状**：没有 `internal/agentx`；`agent-framework-go` 类型直接出现在：
  - `internal/app`：`agent.go`、`chat.go`、`commands.go`、`llm.go`、`mcptools.go`、`sessions.go`、`skills_provider.go`、`tools_schema_test.go`
  - 内部包：`internal/approval`、`internal/compact`、`internal/session/repair.go`、`internal/transcript`
- **建议二选一**：
  1. 补一个适配层包 `internal/agentx`，先迁移模型调用/消息转换/审批事件/会话读写边界（工作量中等偏大，需同步调整测试）；
  2. 在 `docs/port-design.md` 明确记录偏差：当前单 Agent + 本地 replace 前提下直接使用框架类型，把 `internal/agentx` 降级为「未来切换框架时再抽」的触发条件，避免文档与实现不一致。
- **验收**：方案落地后 `docs/port-design.md` 与代码一致；若做适配层，框架 import 仅出现在 `internal/agentx` 与必要的装配处。

### 3.3 可选增强（非 DoD 阻塞项）

#### D. API key 拆分到独立 `auth.json`（0600）

- **现状**：API key 与其它配置一起明文写入 `config.json`（0600）；`docs/security.md` 已注明设计稿预留的 `auth.json` 尚未拆分。
- **改动入口**：`internal/app/config.go`（`APIKey` 字段、`loadConfig`/`saveConfig`、`configPath`，写文件 0600）、设置面板保存逻辑（`internal/app/view.go` 的 `openSettings/saveSettings`）、`/doctor` 与 headless/MCP 的配置读取。
- **要求**：迁移旧配置中的 key；`auth.json` 0600、目录 0700；`config.json` 不再出现 key；`/doctor` 只显示是否设置、不打印 key；补读写/迁移/权限测试，并同步 `docs/security.md` 与 README 配置示例。

#### E. 每轮目录快照 → `/undo` 覆盖 shell 改动（Phase 6 可选）

- **现状**：`/undo` 只还原 `write_file`/`edit_file` 的 `internal/tools.History` 留底，`bash` 对文件的修改无法撤销（README 已知边界已注明）。
- **设计口径**：`docs/port-design.md` §1.1 与 Phase 6 写明「每轮目录快照（私有 git 仓库）→ `/undo` 逐轮还原」为可选增强。
- **改动入口**：`internal/tools/history.go`（增加目录快照存储/还原，或新增 `internal/snapshot`）、`internal/app/agent.go`（每轮开始/结束绑定 session/turn）、`internal/app/sessions.go` 的 `undoFiles`、`/diff` 展示。
- **要求**：只快照工作区且忽略 `.git`/大文件/用户配置目录；快照失败不阻塞对话；`/undo` 优先按轮还原并保持与文件留底兼容；补表驱动与端到端测试。

#### F. `mcpskills` 可选来源（Phase 5 可选）

- **现状**：`skills.provider=true` 时挂的是自定义 `skillFolderSource`（用户/信任项目的文件夹来源）；框架的 `mcpskills` 未启用。设计文档中其为可选来源，默认关闭。
- **建议**：如无明确需求保持现状，在文档中维持「可选未启用」说明即可。

### 3.4 发布与运行边界（非阶段项，交付前注意）

- **本地 `replace` 依赖**：`go.mod` 指向本机两个框架源码目录；换机器/CI 构建前必须按 README 调整 `replace`，或改为发布版本/vendor。当前 `release.cmd` 只保证本机可复现构建。
- **只接了 OpenAI 兼容 Chat Completions**：Azure/Foundry、Anthropic 等需要另接 provider。
- **README「已知边界」**：`Voice` 按钮置灰；面板文件浏览器只读、编辑器一次一个文件；窗口大小与面板宽度不持久化；托盘残留旧图标属已知现象；`/undo` 不覆盖 shell 改动（见 E）。
- **平台**：桌面与资源构建面向 Windows（`-H=windowsgui`、`rsrc_windows_amd64.syso`、`headless_windows.go`）；非 Windows 仅有 `headless_other.go` 空实现，未做构建验证。

## 4. 环境与依赖约束

- Go 1.27.5；`openai-go/v3 v3.111.0`；`modelcontextprotocol/go-sdk v1.9.1`；`golang.org/x/text v0.44.0`
- 框架固定：`agent-framework-go@6bb6944`、`mygo@922687f5b`（本地 replace；框架处于 public preview，API 可能变动）
- 开发机：Windows，bash shell（Git Bash），python 3.13，node 22；无 PowerShell Core、无 gcc/clang（`CGO_ENABLED=0`，不能 `-race`）
- 测试不调真实模型：全部用假 SSE 服务 + `ui.Tester` 离屏驱动；`main_test.go` 的 `TestMain` 与 `isolateProfile` 把 profile 指向临时目录，避免污染真实 `%APPDATA%\yy`
- 发布：`release.cmd [version] [-notest]` 默认跑全量测试再构建，输出 `dist/yy-<version>-windows-amd64/` 与同名 `.zip`；`dist/` 已 gitignore
- Git：仓库配置了 `core.autocrlf`，Go 源文件统一 LF；批量改文件后先 `gofmt -l` 检查

## 5. 代码地图（接手先看这里）

| 领域 | 主要文件 |
|---|---|
| 入口/版本 | `cmd/yy/main.go`、`internal/app/entry.go`、`internal/app/version.go` |
| 配置 | `internal/app/config.go`（`config.json`，0600；`loadConfig`/`saveConfig`） |
| Agent 接线/核心循环 | `internal/app/agent.go`（`runCore`/`runContext`/`runSink`、工具表、`prepare`） |
| 审批/红线 | `internal/policy/`、`internal/approval/`、`internal/app/approval_flow_test.go` |
| 工具/沙箱/留底 | `internal/tools/`、`internal/sandbox/` |
| 提示词/上下文 | `internal/prompt/`、`internal/app/context.go`、`internal/app/trust.go` |
| 会话/transcript | `internal/session/`、`internal/transcript/`、`internal/app/sessions.go`、`internal/app/conversations.go` |
| MCP / Skills | `internal/mcp/`、`internal/skills/`、`internal/app/mcptools.go`、`internal/app/skills_provider.go` |
| 压缩/成本/钩子/模型表 | `internal/compact/`、`internal/models/`、`internal/hooks/`、`internal/app/llm.go` |
| 桌面 UI | `internal/app/view.go`、`chat.go`、`sidebar.go`、`commands.go`、`slash.go`、`projects.go`、`theme.go` 等 |
| Headless / CLI | `internal/app/headless.go`、`headless_windows.go`、`headless_other.go` |
| 构建/发布 | `build.cmd`、`release.cmd`、`cmd/yy/app.ico`、`cmd/yy/rsrc_windows_amd64.syso` |
| 测试 | `internal/app/phase3_flow_test.go` … `phase8_test.go`、`approval_flow_test.go`、`tools_flow_test.go` 等；内部包各自 `*_test.go` |

## 6. 关键行为约定（改动时勿破坏）

- 默认工具：`read_file`/`write_file`/`edit_file`/`bash`/`calculate`/`fetch_url`（MCP 工具与 skills provider 默认不挂）。
- 零配置默认值：`provider=openai`、`approval=auto`、`sandbox=workspace_write`、压缩关、全部扩展关、`tools.web=true`、`trashSessions=true`（`TestZeroConfigDefaults` 锁定）。
- 红线在四模式全部硬拒且工具零执行；`approval:"unsafe"` 读回归一为 `auto`，`/unsafe` 仅会话级。
- `/unsafe` 与 `/tools` 互斥；`/tools` 只挂 4 工具并切 `prompt.BasicInstructions`；unsafe 切 `prompt.UnsafeInstructions`（四行、每行 ≤78 显示列）。
- 未识别 `/xxx` 本地提示 + 最近似命令建议，不发请求。
- 审批「Remember this tool for this session」只写会话级 `remembered`，红线 Guard 仍硬拒。
- 未信任目录不读 `AGENTS.md`、不加载项目 skills 与 `.yy/commands`；仓库文件不能新增 MCP/hooks/改设置。
- headless 复用 `runCore`；`--json` 每行一个事件，同一工具调用只发一条 `step`（`runHeadless` 不设 `rc.onStep`）。
- 安全边界与明文数据口径见 `docs/security.md`；`docs/port-design.md` Phase 8 有对应断言测试（`phase8_test.go` 会读取 `../../README.md`、`../../docs/security.md`）。

## 7. 交接检查清单

接手后建议按顺序：

1. `go build ./... && go vet ./... && go test ./...` 确认基线；
2. 阅读 `docs/port-design.md` Phase 8 状态段、`docs/security.md`、本文件 §3；
3. 优先补 §3.1 的 `-race`（有 gcc 环境）与 GUI 六场景走查，更新设计文档状态；
4. 对 §3.2 的 `agentx` 偏差做决策（补适配层或改文档口径）；
5. 按需排期 §3.3 的 `auth.json` 与目录快照；
6. 发布前检查 §3.4 的本地 replace 依赖与平台边界。
