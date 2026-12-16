# yy 后续开发路线图

> 制定：2026-12-16 · 基线 HEAD `c6f2ddc`（工作区含未提交改动）
> 依据：[`mygo-调研报告.md`](mygo-调研报告.md) 与 `D:\github\mygo` 源码交叉验证、[`handover.md`](handover.md) §3 剩余项、yy 当前实现盘点
> 相关文档：[`port-design.md`](port-design.md)（移植设计与阶段验收）、[`security.md`](security.md)（安全模型）、[`../README.md`](../README.md)

## 0. 交叉验证结论（先读）

调研报告对 MyGo 框架与生态的判断整体可信，但**涉及 yy 落地前必须注意以下四点**：

1. **yy 实际使用的不是 `mygo@v0.11.1`**：交叉验证时 `go.mod` 用本地 `replace` 指向 `C:/Users/Administrator/Desktop/mygo`（commit `922687f5b`，26 个插件、1,577 个非测试 Go 文件 / 557,356 行；2026-12-16 已改为锁定伪版本，见 §6）。报告里的行号已漂移（如 `NewWindow` 590→603、`NewTray` 923→1099、`NewNotification` 1178→1481、`StateKey` 在 `window.go:264`），**报告坐标只作参考，落地前按本地树复核**。
2. **数字口径有偏差**：v0.11.1 非测试代码实测 1,288 文件 / 437,017 行（报告 411,050，差约 6%）；“811 个导出函数”口径无法复现（`ui` 树顶层导出 290 个，含方法 1,996 个）；`docs-zh/ui` 为 89 篇（报告 92）。方向可信，精确数字不直接引用。报告里 zfm 的构建耗时/体积属此前实测，本轮未复测。
3. **生态事实核对通过**：MujicaUI 620 个测试文件 / 2,044 张黄金快照且无 CI；zfm 为 **AGPL-3.0**；repi 无 LICENSE；kero CI 只跑 `./internal/...`；onevra 仅 release/website；nsgo-onegit 需 macOS + Xcode；deep-eye 无 CI；FreeHand 明示原生 Windows 未支持；cove CI 覆盖 mac/ubuntu/windows；agent-framework-go 为 4 目标 × Go 1.26/1.27 + `-race -shuffle`。GOPROXY 最新为 `v1.0.0-beta.13`。
4. **报告附录 B 的“必须自建三层”对 yy 已过时**：yy 已自建 Agent 运行时（agent-framework-go + openai-go）、审批/红线/沙箱、transcript/压缩/快照/会话。真正缺口不在“能不能做 Agent”，而在**交付可复现、桌面集成、体验深化与工程门禁**。

## 1. 现状盘点

**已具备**
- 18 个默认工具（schema 预算 7044）、四模式审批与 91 条红线、沙箱、每轮目录快照与 `/undo`、会话持久化与 journal/repair、自动压缩与上下文看板、MCP 客户端与 Skills 安装器。
- 依赖锁定与 CI：`go.mod` 锁定 `mygo@v1.0.0-beta.13.0.20261215151100-922687f5b0d8` 与 `agent-framework-go@v0.4.1-0.20261215144827-6bb694456d3c`（无本地 `replace`）；`.github/workflows/ci.yml` 在 windows-latest 跑 gofmt/vet/test/gcc `-race`/`build.cmd`，ubuntu 跑 linux 交叉编译；`framework-check.yml` 手动跑框架升级兼容检查；`release.yml` 推送 `v*` 标签签名发布。
- mygo 集成：`mygo.json`（含 `updates` 更新源）+ `release.cmd`（`go tool mygo build`：安装包、签名更新归档与清单）、单实例、托盘、终端插件（内嵌 `ghostty-vt.dll`）、右侧面板（Web/Files/Editor/Terminal）、Markdown、WebView2 与 `browser_*` 工具、两栏设置面板（主题/语言/快捷键/模型/安全/用量/更新）、自动更新（设置页检查/安装/进度/回滚提示）、中文/英文界面翻译、审批记录、窗口与面板状态记忆（`window-state.json` + `config.json` 的 `window`）、系统通知（后台回复完成/审批/`ask_user`，点击回到窗口或对应聊天）、全局快捷键（显示/隐藏窗口、新建聊天、语音键，冲突提示）。
- 测试：77 个测试文件、368 个顶层测试函数，`go vet ./...`、`go test ./... -count=1` 与 `-race`（gcc，16 个内部包）全绿。

**缺口（按影响排序）**
- **无 Diff 视图**：`edit_file`/`write_file` 改动只能看文本，未用 `ui/editor.DiffView`。
- **SSH 只有单条命令**：`ssh` 工具每次独立连接，无持久会话/SFTP；右侧终端仅本机。
- **子进程隔离不足**：`bash`/`ssh`/工具子进程树在 Windows 上未用 Job Object 兜底，超时/取消可能残留；无 `~/.yy/audit.jsonl` 审计日志。
- **语音未实现**：Voice 按钮与语音快捷键只 Toast。
- **编辑器单文件**：无多标签、无未保存保护。
- **质量门禁**：无 `ui/golden` 视觉回归、无长对话性能基准、Usage 页无趋势图（`ui/chart`）。
- **遗留**：`docs/handover.md` §3.1 B 真机 GUI 六场景人工走查未做；`mcpskills` 可选来源未启用。

## 2. 优先级与计划

### P0 · 交付可复现与桌面基础（1–2 周）

**1. CI + 依赖锁定** —— ✅ 已完成（2026-12-16）
- 新增 `.github/workflows/ci.yml`：windows-latest 跑 `gofmt -l`、`go vet ./...`、`go test ./... -count=1`、clang `CGO_ENABLED=1 CC=clang go test -race ./internal/...` 与 `build.cmd` + `yy.exe --version`；ubuntu-latest 跑 `GOOS=linux GOARCH=amd64 go build ./...`。
- `.github/workflows/framework-check.yml`（手动触发，输入两个 ref）升级框架模块并跑 `go vet`/`go test`，作为升级兼容检查；升级流程写入 README。
- `go.mod` 去掉两个本地 `replace`，改为锁定伪版本（`mygo v1.0.0-beta.13.0.20261215151100-922687f5b0d8`、`agent-framework-go v0.4.1-0.20261215144827-6bb694456d3c`），`go.sum` 同步；`go build ./...`、`go vet ./...`、`go test ./... -count=1`（16 个内部包 + app）与 `build.cmd` 均通过。
- 验收：CI 配置就绪、仓库无本机绝对路径；首次远端运行见 GitHub Actions（推送后触发）。

**2. 发布与自动更新** —— ✅ 已完成（2026-12-16）
- `mygo.json` 补 `updates`（`publicKey` 来自 `mygo keygen`、`github: hg-hyy/y-y`、`tagPrefix: v`），新增 `CHANGELOG.md`（`## 0.1.0` 成为发布说明）。
- 接入 `mygo.Updater`：启动约 4 秒后静默检查；设置新增“更新”页（当前版本、检查更新、发布说明、安装并重启、状态/进度）；托盘菜单加“检查更新…”；安装进度、失败保留旧版本并可重试、`RolledBack` 回滚提示（`internal/app/update.go`，测试 `update_test.go`）。
- `version.go` 在未注入 `internal/app.Version` 时回落到 `mygo.App.Version()`，使 `yy --version` 与更新器比较的版本一致。
- `release.cmd`：版本默认取 `mygo.json`；自动读取 `%APPDATA%\mygo\update-keys\mygo-update.key` 或 `MYGO_UPDATER_PRIVATE_KEY` 签名；产出 `yy.exe`、NSIS 安装包、更新归档、`update-windows-amd64.json`、`install.ps1`、`SHA256SUMS`。
- 新增 `.github/workflows/release.yml`：推送 `v*` 标签 → 校验标签与 `mygo.json` 版本一致 → 创建草稿 release → windows-latest 上 `go vet`/`go test` 后 `go tool mygo build -platform "windows/amd64" -upload` → 发布草稿；仓库 secret `MYGO_UPDATER_PRIVATE_KEY` 已设置（私钥存于本机 `%APPDATA%\mygo\update-keys\`，勿入库）。
- 流程文档：`docs/release.md`；README「mygo build 发布」节同步。
- 本地验证：`go tool mygo build`（带密钥）产出安装包+签名清单，`yy.exe --version` → `yy 0.1.0`；`release.cmd 0.1.0 -notest` 全流程通过；`gofmt`/`go vet`/`go test ./... -count=1` 全绿。
- 待办（需对外发布动作）：打 `v0.1.0` 标签实际走一遍 `release.yml`，再发一个更高版本验证 vN→vN+1 自更新与回滚。

**3. 窗口与面板状态记忆** —— ✅ 已完成（2026-12-16）
- `entry.go` 的窗口选项加 `StateKey: "main"`（`windowOptions`），并通过 `App.SetWindowStateStore(windowStateStore{})` 把状态存到 `%USERPROFILE%\.yy\window-state.json`（0600，与 `config.json` 同目录；`state.go` 实现 `LoadWindowStates`/`SaveWindowStates`，损坏文件忽略）。离屏回落由 mygo 的 `restoreWindowStateFrom` 负责：保存的位置不在任何显示器工作区内时按主屏尺寸适配并居中。
- `config.json` 新增 `window` 字段（`sidebarWidth` / `sidebarClosed` / `panelWidth` / `panelOpen` / `panelTab`）；`newApp` 读取并 clamp 到分隔线允许范围（会话栏 200–420 默认 252，面板 320–720 默认 400，未知标签回落到 `web`），越界值不会把窗口开坏。
- 拖动分隔线、折叠/打开会话栏或面板、切换面板标签后由 `ui.Watch` 触发，约 300ms 防抖后写回 `config.json`；退出时 `OnWillQuit` 调 `flushLayout()` 立即落盘。`rememberLayout` 只在窗口创建后置真，测试里的 app 不会写真实用户配置。
- 测试：`state_test.go`（`TestWindowStateStore`、`TestWindowOptionsRememberState`、`TestLayoutRestored`、`TestLayoutClamped`、`TestLayoutSavedAcrossRestart`）。文档：README 的界面/配置/目录结构/已知边界同步。

**4. 系统通知 + 全局快捷键** —— ✅ 已完成（2026-12-16）
- `internal/app/notify.go`：`showNotification` 用 `mygo.NewNotification`（ID `yy-turn-done` / `yy-approval` / `yy-question`，同类替换上一条；`Group: "yy"`），点击回调聚焦窗口或定位会话。`notifier` 与 `isForeground` 挂在 `app` 上：只有真实窗口（`entry.go` 的 `WhenReady`）才接 mygo，`isForeground` 为 `IsVisible && !IsMinimized && IsFocused`，测试注入假 notifier 捕获通知。
- 触发点：`chat.go` 的 `done`（窗口不在前台或回复来自另一个聊天时通知，失败轮标题为 `Turn failed`，点击 `revealConversation` 回到窗口并 `openConversation` 对应聊天）、`sidebar.go` 的 `askApproval`（窗口不在前台时通知，点击 `showWindow`）、`askuser.go` 的 `askUser`（同上）；正文折成单行并截到 120 字符。窗口回到前台（`OnDidBecomeActive`）调 `mygo.ClearNotifications()`；`showWindow` 先 `Restore()` 最小化的窗口再 `Show`/`Focus`。
- `internal/app/globalshortcuts.go`：`GlobalShortcut` 注册显示/隐藏窗口（`ctrl+alt+space`）、新建聊天（`ctrl+alt+n`）、语音键（`config.Shortcuts.voiceKey()`）；`config.Shortcuts` 新增 `toggleWindow` / `newChat`（`none` 关闭）。`applyGlobalShortcuts` 先注销旧键再注册，系统拒绝或与 yy 自己的另一快捷键重复时记入 `shortcutIssues`，设置面板「快捷键」页列出并显示原因，启动与保存时 Toast 提示；退出时 `OnWillQuit` 调 `releaseGlobalShortcuts()`。`toggleWindow` 在前台时隐藏、最小化或在后面时带到前台（`windowShouldHide` 判定）。
- 测试：`notify_test.go` 7 个（后台完成通知/前台静默/点击回到对应聊天/审批与提问通知/截断）、`globalshortcuts_test.go` 9 个（默认注册/冲突与重复/关闭/跟随设置/退出注销/配置默认/显示格式/隐藏判定/设置页显示）；`settings_test.go` 等既有测试同步通过。
- 验收说明：窗口最小化/后台时通知由 mygo 系统 Toast 显示，点击回窗与定位聊天由自动化测试覆盖（假 notifier）；全局键在窗口失焦时由 mygo 注册回调生效，冲突提示与退出注销由假注册表测试覆盖；真机 Toast 外观需人工确认。

### P1 · Agent 体验与桌面集成（2–4 周）

**5. Diff 视图**
- 用 `ui/editor.DiffView` 接 `edit_file`/`write_file` 结果与 `/diff` 命令：统一/分栏切换，支持从 Diff 触发 `/undo`。
- 验收：一次多文件改动可在右侧面板逐个文件查看差异，`/undo` 后 Diff 消失或标记已撤销。

**6. SSH 终端标签 + 持久会话**
- 右侧终端新增 SSH 标签：基于 `x/crypto/ssh` + 终端插件的 `Options.Conn`（`io.ReadWriteCloser`，参考 kero 的 mux/重连思路），支持密码/私钥/agent、`~/.ssh/config` 别名、断线重连提示。
- 补 SFTP 文件读写工具（或扩展 `read_file`/`write_file` 的远端模式），与 `ssh` 工具共用 `~/.ssh/config` 解析与 `known_hosts` 校验。
- 验收：交互登录远端 shell、窗口缩放、断线重连；Agent 可读写远端文件并走同一套审批/红线。

**7. Shell 隔离加固与审计日志**
- Windows 用 Job Object 包住 `bash`/`ssh`/工具子进程树，超时/取消时整棵树结束；POSIX 用进程组。
- 新增 `%USERPROFILE%\.yy\audit.jsonl`（0600）：记录工具调用、审批决定、红线拒绝、文件改动，安全页提供最近记录与导出（不含完整输出/密钥）。
- 验收：取消运行中的长命令后无残留子进程；审计日志可按会话过滤且不泄露密钥。

**8. 语音输入**
- 用 `plugins/audiocapture` 采集，调用可配置的 OpenAI 兼容 STT 端点（配置项放模型/快捷键页），接通 Voice 按钮与全局语音键；无端点时保持现有 Toast。
- 验收：按键开始/停止录音，转写文本进入输入框而非直接发送；无麦克风或端点失败有明确提示。

**9. 编辑器多标签与未保存保护**
- 参考 zfm 的 tab 模型，右侧编辑器支持多文件标签、关闭确认、与产物/文件树联动；可选预览同步滚动。
- 验收：打开多个文件可切换，未保存关闭弹确认，保存后标签脏标记清除。

### P2 · 能力扩展与质量门禁（4–8 周）

**10. Git worktree 隔离 / 并行会话**（参考 cove、nsgo-onegit）
- 每个会话可选独立 worktree（分支/目录），删除会话时清理；无 git 仓库时回退当前行为。
- 验收：同一仓库两个会话并行改动互不覆盖，合并/清理有明确入口。

**11. 子 Agent / Plan-Todo 模式**
- 在现有单 Agent 上增加子任务工具（受限工具集、独立上下文）或 plan 只读模式，按需启用框架 workflow。
- 验收：主 Agent 可派发子任务并汇总结果；plan 模式下写工具被禁用，退出后恢复。

**12. MCP 双向**
- 新增 `yy mcp serve` 暴露 yy 的工具/会话给外部客户端；启用 `mcpskills` 可选来源（默认仍关）。
- 验收：外部 MCP 客户端可列出并调用 yy 工具；`mcpskills` 开关不影响现有 skills 加载。

**13. 视觉回归与性能基准**
- `ui/golden` 子进程快照（亮/暗 × 中/英）接入 CI；长对话（200+ 轮）帧耗时与内存基准；Usage 页用 `ui/chart` 画 token/成本趋势。
- 验收：UI 改动在 CI 出现可审阅的像素差异；性能回归超过阈值时 CI 失败。

**14. 合规与署名**
- **不复制** zfm（AGPL-3.0）与 repi（无 LICENSE）代码；借鉴 MIT 仓库（cove、kero、FreeHand 等）需保留署名并补 `THIRD_PARTY_NOTICES`。
- 验收：仓库内有第三方声明文件，新增借鉴代码有来源注释。

### P3 · 探索项（有明确需求再立项）

- `yy serve` / daemon 模式与移动端（mygo mobile）。
- Linux / macOS 桌面构建（当前仅 Windows 桌面；非 Windows 只有 `headless_other.go` 空实现）。
- 迁移到 mygo i18n catalog（替换 `internal/app/i18n.go` 自建层，需 `mygo generate` 流程与现有 `go build` 并存）。
- Windows 11 Mica/Acrylic 材质（`WindowOptions.Vibrancy`，yy 暂未启用）。

## 3. 建议排期与依赖

| 阶段 | 条目 | 依赖 | 主要收益 |
|---|---|---|---|
| P0 | 1 → 2 → 3 → 4 | 1 是其余项的门禁；2 依赖 1 的发布流水线 | 可交付、可升级、可日常使用 |
| P1 | 5、6、7、8、9 | 5/9 共享右侧面板；6/7 共享 SSH 与子进程层 | Agent 体验与安全边界 |
| P2 | 10、11、12、13、14 | 13 依赖 1 的 CI；10/11 依赖稳定的会话模型 | 能力扩展与质量门禁 |
| 并行 | 真机 GUI 六场景走查（handover §3.1 B） | 无 | 关闭移植 DoD 最后一项 |

## 4. 风险与前提

- **MyGo 处于 public preview**：任何框架升级都先跑全量测试 + `-race`，必要时保留旧伪版本回退点；报告中的 API 坐标以本地树为准。
- **Windows 优先**：Job Object、WebView2、ConPTY、通知/全局快捷键都按 Windows 实现，跨平台项放 P3。
- **不破坏既有约定**：默认工具顺序与 schema 预算（`tools_schema_test.go`）、安全陈述（`phase8_test.go` 锁定 `README.md`/`docs/security.md`）、界面文案（`TestLanguageTranslatesUI` 等）在改动时同步更新测试与文档。
- **每次交付**：`gofmt -l`、`go vet ./...`、`go test ./... -count=1`，涉及并发时补 `-race`，并重建 `yy.exe`。

## 5. 本次文档同步说明

- 新增本文件；`docs/handover.md` 增加路线图链接与“后续路线”指向；`.ai-memory/project_memory.md`、`.ai-memory/handoff.md` 与 `.workbuddy/memory/2026-12-16.md` 记录路线图要点与交叉验证结论。

## 6. 进度记录

- **2026-12-16 · P0-1 CI + 依赖锁定：已完成**
  - 仓库推送到 `https://github.com/hg-hyy/y-y`（远端 `github`，分支 `main`）。
  - `go.mod` 去掉两个本地 `replace`，改为锁定伪版本：`github.com/egoist/mygo v1.0.0-beta.13.0.20261215151100-922687f5b0d8`、`github.com/microsoft/agent-framework-go v0.4.1-0.20261215144827-6bb694456d3c`（与本地源码 commit 一致）；`go.sum` 更新。
  - 新增 `.github/workflows/ci.yml`：windows-latest 跑 `gofmt`、`go vet ./...`、`go test ./... -count=1`、MinGW gcc `-race ./internal/...`、`build.cmd` + `yy.exe --version`；ubuntu-latest 跑 `GOOS=linux GOARCH=amd64 go build ./...`。
  - 新增 `.github/workflows/framework-check.yml`（手动触发，输入两个 ref）：升级模块后跑 `go vet`/`go test`，作为框架升级兼容检查。
  - 新增 `.gitattributes` 统一 LF（Windows runner 上 `gofmt -l` 才不误报）；`-race` 改用 runner 自带 MinGW gcc（LLVM 20 的 lld-link 与 Go 的 `-T` 调试脚本不兼容）。
  - 修复 `TestTerminalFollowsProject` 的 `t.TempDir` 清理竞态（shell 退出后 conhost 仍短暂占用工作目录，改为退出后重试清理的 `tempProjectDir`）。
  - 本地验证：`go build ./...`、`go vet ./...`、`go test ./... -count=1`（16 个内部包 + app 全绿）、`build.cmd` 与 `go tool mygo --help` 通过（`GOPROXY=off`，全部来自锁定模块缓存）；远端 CI 全绿（含 gcc `-race`）。

- **2026-12-16 · P0-2 发布与自动更新：已完成**
  - `mygo.json` 加 `updates`（`publicKey`/`github: hg-hyy/y-y`/`tagPrefix: v`），新增 `CHANGELOG.md`。
  - `internal/app/update.go` + `update_test.go`：检查更新（启动静默检查、设置页与托盘手动检查）、下载进度、安装并重启、失败保留旧版本、`RolledBack` 回滚提示；设置新增“更新”页，托盘加“检查更新…”。
  - `release.cmd` 产出安装包+签名更新文件；`.github/workflows/release.yml` 推送 `v*` 标签自动构建、签名、上传并发布；`docs/release.md` 记录流程；仓库 secret `MYGO_UPDATER_PRIVATE_KEY` 已设置。
  - 下一步：P0-3 窗口/面板状态记忆 → P0-4 通知 + 全局快捷键；实际打 tag 发布验证自更新。

- **2026-12-16 · P0-3 窗口与面板状态记忆：已完成**
  - 新增 `internal/app/state.go`：`windowStateStore` 把窗口状态存到 `%USERPROFILE%\.yy\window-state.json`（`App.SetWindowStateStore`）；`windowOptions` 加 `StateKey: "main"`；`windowConfig` 读写 `config.json` 的 `window`（`sidebarWidth`/`sidebarClosed`/`panelWidth`/`panelOpen`/`panelTab`），`normalized()` clamp 宽度并把未知标签回落 `web`。
  - `newApp` 按 `window` 恢复会话栏/面板宽度、折叠状态与面板标签；`viewBody` 的 `ui.Watch` 监听布局变化，300ms 防抖写回 `config.json`；`OnWillQuit` 调 `flushLayout()` 立即落盘；`rememberLayout` 保证测试 app 不写真实用户配置。
  - 窗口离屏回落沿用 mygo 的 `restoreWindowStateFrom`（不在任何显示器工作区时按主屏尺寸适配并居中）。
  - 新增 `state_test.go` 5 个测试；README/roadmap/handover/记忆同步；全量 `go test ./... -count=1` 全绿。
  - 下一步：P0-4 系统通知 + 全局快捷键。

- **2026-12-16 · P0-4 系统通知 + 全局快捷键：已完成**
  - 新增 `internal/app/notify.go`：后台回复完成（含其他聊天）、等待审批、`ask_user` 时用 `mygo.NewNotification` 提醒；点击回到窗口，回复完成直接定位对应聊天；窗口回到前台清通知；`showWindow` 先还原最小化窗口。
  - 新增 `internal/app/globalshortcuts.go`：`GlobalShortcut` 注册显示/隐藏窗口（`Ctrl+Alt+Space`）、新建聊天（`Ctrl+Alt+N`）、语音键（跟随 `config.Shortcuts.voice`）；`config.json` 的 `shortcuts` 新增 `toggleWindow` / `newChat`（`none` 关闭）；冲突原因显示在设置「快捷键」页并 Toast 提示；退出注销全部快捷键。
  - 新增 `notify_test.go`（7 个）与 `globalshortcuts_test.go`（9 个）；README/roadmap/handover/记忆同步；全量 `go test ./... -count=1` 全绿。
  - 下一步：P1-5 Diff 视图（`ui/editor.DiffView` 接 `edit_file`/`write_file` 与 `/diff`）。
