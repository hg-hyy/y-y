# yy 项目记忆（L3）

> 更新：2026-12-16 · HEAD `1fd09c2` · 详见 `docs/handover.md` 与 `.ai-memory/handoff.md`

## 项目概览

- **yy**：Go 桌面 Agent，原生窗口（mygo）+ Microsoft Agent Framework for Go + OpenAI 兼容 Chat Completions。
- 模块 `yy`，Go 1.27.5；`go.mod` 本地 replace：`github.com/egoist/mygo => C:/Users/Administrator/Desktop/mygo`，`github.com/microsoft/agent-framework-go => D:/github/mygo/agent-framework-go`。
- 布局：`cmd/yy/main.go` 薄入口 → `internal/app`（package app，UI/CLI/Agent 接线）；`internal/` 12 包：approval、compact、hooks、mcp、models、policy、prompt、sandbox、session、skills、tools、transcript。
- 移植来源：TestStudio Agent 通用内核 + FreeHand 理念；源码中禁止 TestStudio 专属标识（`teststudio`/`Sos`/`BugGate`/`WeCom` 0 命中，测试有锁）。

## 约定与规则

- **测试先行**：不调真实模型；用假 SSE 服务 + `ui.Tester` 离屏驱动；表驱动覆盖内部包，`phase3_flow_test.go`…`phase8_test.go` 端到端。
- **测试隔离**：`internal/app/main_test.go` 的 `TestMain` 与 `isolateProfile(t)` 把 profile 指向临时目录；新增测试涉及配置/会话必须先调 `isolateProfile(t)`。
- **构建/发布**：`build.cmd` → 根目录 `yy.exe`（`-H=windowsgui`）；`release.cmd [version] [-notest]` → `dist/yy-<version>-windows-amd64/` + zip；`dist/` 已忽略。版本经 `-ldflags -X yy/internal/app.Version=...` 注入，`yy --version` / `/doctor` 可见。
- **格式**：Go 源文件 LF；改完跑 `gofmt -l`；仓库有 `core.autocrlf`，批量改文件注意别引入整文件换行 diff。
- **环境**：Windows + Git Bash + python/node；无 gcc/clang（`CGO_ENABLED=0`，不能 `-race`）；不要从 Bash 调 PowerShell。
- **安全口径**：`docs/security.md` 的陈述由 `phase8_test.go` 锁定；README 构建/headless/命令关键字符串也由 `TestReadmeCoversBuildAndHeadless` 锁定，改文档需保持这些关键词。
- **路径锁定**：`phase8_test.go` 读 `../../README.md`、`../../docs/security.md`；`snapshot_test.go` 写 `../../screenshots`；`icon_test.go` 写 `resources/*` 与 `../../cmd/yy/app.ico`（cwd 为 `internal/app`）。

## 关键决策

- 默认工具：`read_file`/`write_file`/`edit_file`/`bash`/`calculate`/`fetch_url`；MCP 与 skills provider 默认不挂（只列索引/名单）。
- 零配置默认：`provider=openai`、`approval=auto`、`sandbox=workspace_write`、压缩关、扩展全关、`tools.web=true`、`trashSessions=true`。
- 红线硬拒在 Function 中间件 `Guard`，四模式均拒绝且工具零执行；审批 `AutoApprovalRules` 只管非红线。
- `/unsafe` 会话级不落盘（`approval:"unsafe"` 读回归一为 `auto`）；unsafe 只挂 4 工具、切 `UnsafeInstructions`（四行、每行 ≤78 显示列）；与 `/tools` 互斥。
- 审批「记住工具」是会话级 `a.remembered` + `approval.ToolAllowedRule`，红线仍硬拒。
- 未识别 `/xxx` 本地提示（Levenshtein 最近似建议），不发请求。
- 未信任目录不读 `AGENTS.md`、不加载项目 skills/`.yy/commands`；仓库文件不能新增 MCP/hooks/改设置；headless 无信任弹窗按未信任处理。
- headless 复用 `runCore`/`runContext`/`runSink`；`--json` NDJSON 事件 `text/reset/step/step_end/approval/result/error`；`runHeadless` 不设 `rc.onStep`（避免重复 `step`）；无交互审批一律拒绝。
- transcript 归模型可编辑，sha 比对采纳；自动压缩默认关；meter 行与 `CostMicros` 计入 meta。
- 状态存储 `%APPDATA%\yy\`：`config.json`（0600）、`sessions/<id>/`（transcript/meta/journal）、`file-history/`、`exports/`、`skills/`、`commands/`、`models.json`、`memory/`（扩展开时）。

## 关键命令

```bash
go build ./... && go vet ./... && go test ./...
go run ./cmd/yy
build.cmd
release.cmd v0.1.0 -notest
YY_ICON=1 go test -run TestIcon ./internal/app
YY_SNAPSHOT=1 go test -run TestSnapshots ./internal/app
```

## 已知问题与剩余工作

- **DoD 缺口**：关键包 `-race` 未跑（本机无 gcc，需有 C 编译器环境补 `go test -race ./...` 并回写 Phase 8）；真机 GUI 六场景人工走查未做（unsafe 放行、红线拒绝、`/undo`、MCP 调用、SKILL.md 索引、重启续聊；自动化测试已覆盖，见 `docs/handover.md` §3.1）。
- **设计偏差**：设计稿 §1.3 要求框架类型隔离在 `internal/agentx`，实际无该包，框架 import 在 `internal/app` 及 `approval/compact/session/transcript`；需补适配层或改设计文档口径。
- **可选未做**：API key 拆 `auth.json`（0600）；每轮目录快照让 `/undo` 覆盖 shell 改动；`mcpskills` 来源未启用。
- **发布风险**：`go.mod` 依赖本机绝对路径 replace，换机/CI 需调整或 vendor；桌面构建面向 Windows，非 Windows 仅 `headless_other.go` 空实现未验证。
- **历史坑**：headless 曾对同一工具调用重复发 `step`（已修并加断言）；旧 `phase5` 断言曾与「未知命令不发请求」冲突（已同步）；`settings_test.go` 有不能出现 `System`/`Light`/`Dark` 的断言；`models.ContextWindow` 现为 `modelWindow`。

## 术语

- **红线（redline）**：`internal/policy` 命令文本规则，硬拒，不可被审批放行。
- **unsafe**：会话级关闭审批与文件沙箱、缩提示词的应急模式，红线仍在。
- **tools minimal / `/tools`**：只挂 4 基础工具并切 `BasicInstructions`。
- **留底（History）**：`write_file`/`edit_file` 修改前备份，供 `/undo` 还原。
- **meter**：每轮追加的 harness 行（轮次、上下文、token、成本、耗时）。
