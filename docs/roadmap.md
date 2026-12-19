# yy 后续开发路线图

> 初版：2026-12-16 · 第 2 版修订：2026-12-16（交叉验证 `_archive/yy-research-report-2026-12-16.md`、`harness-research.md`、`internal-app-optimization.md` 与 `mygo-research.md` 新增附录 B.8/C） · 第 3 版（2026-12-17）：新增 §7 剩余工作开发计划（SFTP 选型 `pkg/sftp`） · 2026-12-18：docs 整理（`_archive/yy-research-report-2026-12-16.md` 归档至 `_archive/`，基线更新）
> 基线：文档整理时 HEAD `a1f1376`（当前代码/测试数字以 `git log` 与 `docs/generated/facts.md` 为准，不在此手写；初版基线为 `834ef7d`）
> 依据：[`mygo-research.md`](mygo-research.md)（含附录 B.8/C）、[`harness-research.md`](harness-research.md)、[`_archive/yy-research-report-2026-12-16.md`](_archive/yy-research-report-2026-12-16.md)（已归档，历史基线）、[`internal-app-optimization.md`](internal-app-optimization.md) 与 `D:\github\mygo` 源码交叉验证、[`handover.md`](handover.md) §3、yy 当前实现实测
> 相关文档：[`port-design.md`](port-design.md)（移植设计与阶段验收）、[`security.md`](security.md)（安全模型）、[`../README.md`](../README.md)

## 0. 交叉验证结论（先读）

### 0.1 MyGo 生态调研（初版结论，保留）

调研报告对 MyGo 框架与生态的判断整体可信，但**涉及 yy 落地前必须注意以下四点**：

1. **yy 实际使用的不是 `mygo@v0.11.1`**：初版交叉验证时 `go.mod` 用本地 `replace` 指向本机源码（commit `922687f5b`，26 个插件、1,577 个非测试 Go 文件 / 557,356 行；2026-12-16 已改为锁定伪版本，见 §6）。报告里的行号已漂移（如 `NewWindow` 590→603、`NewTray` 923→1099、`NewNotification` 1178→1481、`StateKey` 在 `window.go:264`），**报告坐标只作参考，落地前按本地树复核**。
2. **数字口径有偏差**：v0.11.1 非测试代码实测 1,288 文件 / 437,017 行（报告 411,050，差约 6%）；“811 个导出函数”口径无法复现（`ui` 树顶层导出 290 个，含方法 1,996 个）；`docs-zh/ui` 为 89 篇（报告 92）。方向可信，精确数字不直接引用。报告里 zfm 的构建耗时/体积属此前实测，本轮未复测。
3. **生态事实核对通过**：MujicaUI 620 个测试文件 / 2,044 张黄金快照且无 CI；zfm 为 **AGPL-3.0**；repi 无 LICENSE；kero CI 只跑 `./internal/...`；onevra 仅 release/website；nsgo-onegit 需 macOS + Xcode；deep-eye 无 CI；FreeHand 明示原生 Windows 未支持；cove CI 覆盖 mac/ubuntu/windows；agent-framework-go 为 4 目标 × Go 1.26/1.27 + `-race -shuffle`。GOPROXY 最新为 `v1.0.0-beta.13`。新增附录 C 补充：AF（.NET/Python）1.0 生产就绪，AF-Go 仅 public preview（缺 DevUI/Handoff/Declarative 等），FreeHand 为 Alpha 且无原生 Windows（`os.killpg`），三者均 MIT。
4. **报告附录 B 的“必须自建三层”对 yy 已过时**：yy 已自建 Agent 运行时（agent-framework-go + openai-go）、审批/红线/沙箱、transcript/压缩/快照/会话。真正缺口不在“能不能做 Agent”，而在**交付可复现、桌面集成、安全默认值、上下文正确性与工程门禁**。

### 0.2 新增三份文档核实（2026-12-16 对照当前源码复测）

**总判断：`_archive/yy-research-report-2026-12-16.md` 的安全发现全部在当前代码中复现；`internal-app-optimization.md` 的三个缺陷有两个成立、一个（单 `a.cancel` 槽）在当前 UI 路径下未复现；`harness-research.md` 用于校准 yy 的上下文/恢复能力定位。**

| 来源 | 结论 | 复核结果 | roadmap 处理 |
|---|---|---|---|
| yy 调研 §6 | 默认 `auto` 下 `write_file`/`edit_file`/`bash`/`fetch_url` 静默执行 | ✅ 复核时仍存在（`config.go:305` 默认 `auto`；`approval.Decide` 的 Auto 分支只询问危险命令与 `externalTool`）；**已修复**：默认改为 `network`（`approval.Default`），工作区内写文件与普通命令仍自动，联网调用与外部工具询问 | 5.3 已完成（显式 `auto` 保留，`unsafe`/未知值回落 `network`） |
| yy 调研 §6 | 沙箱只做路径字符串前缀检查，不解析 symlink/junction | ✅ 仍存在：`sandbox.Resolve` 仅 `Clean`+`Rel`；全仓 0 处 `EvalSymlinks` | 新增 5.1（解析链接后判定 + junction 逃逸测试） |
| yy 调研 §6 | 默认工作区创建失败回落用户主目录 | ✅ 仍存在：`panel.go:118-124` 的 `defaultWorkspace` 失败返回 `homeDir()`；`workspace()` 等 6 处调用（`agent.go:479,680`、`context.go:110`、`sessions.go:132,279`、`terminal.go:149`） | 新增 5.2（fail closed，失败禁用文件工具并明示） |
| yy 调研 §6 | hooks 从 `config.json` 读 shell 命令、不经审批 | ✅ 仍存在：`hooks.go` 读取 `cfg.Hooks`；`agent.go:539/557/759/832` 直接执行；`bash` 无路径限制可改写 `config.json` | 新增 5.4（拆 `hooks.json` + 配置写入红线 + 审计） |
| yy 调研 §6 | 红线只覆盖 `bash`/`ssh`；技能脚本/MCP/`browser_eval` 不受约束 | ⚠️ 部分成立：内容级红线确实只查 `bash`/`ssh`（`policy.go` 的 `commandTools`，`Explain` 对非命令工具直接返回 nil）；但非 `unsafe` 模式下三者都走 `externalTool` 审批，且 `unsafe` 与 `/tools on` 只挂 4 个基础工具（`agent.go:299-304,412-415`），不存在“unsafe 会话里跑 `run_skill_script`”。残留风险是审批后脚本内容不扫描、勾选“本会话记住此工具”后不再询问 | 新增 5.5：降级为纵深防御项，不按原表述升级 |
| yy 调研 §6 | 自动压缩在采纳模型 transcript 编辑之前执行 | ✅ 仍存在：`runCore` 先 `compactHistory`（`ItemsCopy()` 不调用 `loadIfEditedLocked`），命中后 `Compact` 重置 SHA 并覆盖 `transcript.json`，未采纳的编辑丢失 | 新增 6.1 |
| yy 调研 §6 | 失败/停止回合覆盖同一 `turn-NNNN` 快照 | ✅ 仍存在：`snapshot.Take` 先 `RemoveAll(dir)`；`Turn` 只在 `EndTurn` 递增，失败/停止不递增，下次重试覆盖失败前快照 | 新增 6.2 |
| yy 调研 §6 | GUI 与 `yy -c` 可同时写同一会话 | ✅ 仍存在：transcript/session 无进程级文件锁；`entry.go` 的 headless 分支不取单实例锁 | 新增 6.4 |
| yy 调研 §6 | 中文 token 按 `runes/4` 低估 | ✅ 仍存在：`transcript/store.go:606-636` 与 `compact/compact.go:169-177` 均按 4 rune/token | 新增 6.3 |
| yy 调研 §6 | MCP 结果不截断、技能脚本 `CombinedOutput` 无独立超时/不截断 | ✅ 仍存在：`mcptools.go` 直接返回 `res.Text`（仅 base64 图片取前 120）；`skills_provider.go:119` 只随 turn ctx 取消 | 新增 6.5（与 FreeHand 的大输出落盘合并） |
| yy 调研 §6 | 红线口径 91 条 vs ≥50 条 | ✅ 实测 `RedlineCases` 为 91 条；`policy_test.go:17` 只断言 ≥50；handover 写 91，README/security 写 ≥50 | 13（统一为 91，测试断言精确值） |
| yy 调研 §9.2 | 文档漂移 6 处 | ⚠️ 3 处已随 P0 修复（roadmap 无自动更新、roadmap/handover 的 `-skip-installer`、README “六页”）；仍存在：README 功能节缺自动更新条目、`port-design.md:17` 写默认 5 工具、`port-design.md:554` 写 15 工具/5185 预算（现 18/7044）；README 设置导航已改为四页（通用/模型/安全/用量，2026-12-18） | 13（一次回填） |
| yy 调研 §5.9 | DiffView/Notification/GlobalShortcut/StateKey 未接线 | ⚠️ 已过时：P0-3（StateKey）、P0-4（通知/全局键）、P1-5 Diff（已提交 `c1fc946`）已接入 | §1 状态同步 |
| 优化方案 §2 | `done()` 提前 return 跳过收尾 | ✅ 成立但需修正表述：`c.busy`/`c.cancel` 已在 return 前按会话清掉；实际泄漏是 `a.running--` 与 `a.ticking=false` 被跳过 → 后台会话结束后 250ms ticker 永不停（`chat.go:478-488,510-520`），`a.running` 计数漂移 | 12（立即小修，建议随 P1 提交） |
| 优化方案 §2 | `post` 在 `a.c == nil` 时静默丢弃 | ✅ 成立（`chat.go:419-425`）；GUI 交互期 `a.c` 已就绪，主要影响启动/关闭与 headless 路径 | 12（记日志或有界队列） |
| 优化方案 §2 | 单 `a.cancel` 槽在并行会话时可能停错会话 | ❌ 当前 UI 路径未复现：`openConversation` 切换时保存/恢复 `c.cancel`（`conversations.go:82,106`），`stop()` 始终作用于当前会话；问题是状态两份维护、易碎 | 不作 P0 缺陷；12 拆包时收为会话级一份 |
| 优化方案 §2 | `doceditor.go` 在 `ui.Effect` 内写信号 | ✅ 成立：mygo 源码明确 effect 的 owned scope 内写信号会被 `WriteInOwnedScope` 报告（`Untrack` 不改变写归属，Tester/inspector 记录 `OwnedWrites`） | 12（改为 `ui.Watch` + apply） |
| 优化方案 §2 | `visibleSteps` 死代码 | ✅ 仍存在：`chat.go:587`，全仓无调用 | 12（删除） |
| harness 报告 §8 | FreeHand 可迁移语义 | ✅ yy 已具备：`last_good` 仅在 `good && !EditedPending` 更新、mid-turn tail 保留、孤儿 tool_call 修复、可编辑 transcript、meter 行、压缩摘要隔离；仍缺：完整输出落盘 + 截断视图、会话级 flock、溢出强制压缩兜底、常驻审批规则（仅本会话 map） | 分别并入 6.5、6.4、6.6 与 P4 |
| mygo 报告 附录 B.8/C | 三个 agent 框架的关系与选型 | 用于定位与风险：AF-Go 仅 public preview；FreeHand 无原生 Windows，不可直接移植，只借鉴语义；yy 的“AF-Go 编排 + FreeHand 式最小提示/上下文所有权”组合与报告结论一致 | §4 风险与 §0 依据 |

### 0.3 数字口径（实测，2026-12-16）

- 基线 `6080193`：仓库 152 个 `.go` / 36,387 行；`internal/app` 46 生产 + 42 测试（11,476 + 10,315 行）。
- 当前（含 5.3 默认审批改动）：仓库 162 个 `.go`（84 生产 / 78 测试）/ 39,045 行（20,956 / 18,089），377 个顶层 `func Test`；`internal/app` 51 生产文件 / 12,832 行 + 47 测试文件 / 11,597 行；`tr(` 561、`ui.NewSignal` 111、`a.post(` 39、`go func` 12；47 个测试文件仍全部 `package app`。 <!-- facts:ignore -->
- 报告里的 154 文件 / 36,816 行、90 文件 / 22,223 行（yy 报告）与 50 文件 / 12,391 行、46 测试、492 `tr(`、105 Signal、74 测试文件 / 347 函数（优化方案）均为当时口径（部分含未提交改动，且两份互不一致），**本路线图统一使用上列实测值**。

## 1. 现状盘点

**已具备**
- 20 个默认工具（Windows 上再加 5 个 `desktop_*` 桌面工具共 25 个；含 `browser_screenshot`，schema 预算 7848 / Windows 9340）、四模式审批（默认 `network`）与 91 条红线、沙箱、每轮目录快照与 `/undo`、会话持久化与 journal/repair、自动压缩与上下文看板、MCP 客户端与 Skills 安装器。
- 依赖锁定与 CI：`go.mod` 锁定 `mygo@v1.0.0-beta.13.0.20261215151100-922687f5b0d8` 与 `agent-framework-go@v0.4.1-0.20261215144827-6bb694456d3c`（无本地 `replace`）；`.github/workflows/ci.yml` 在 windows-latest 跑 gofmt/vet/test/gcc `-race`/`build.cmd`，ubuntu 跑 linux 交叉编译；`framework-check.yml` 手动跑框架升级兼容检查；`release.yml` 推送 `v*` 标签签名发布。
- mygo 集成：`mygo.json`（含 `updates` 更新源）+ `release.cmd`（`go tool mygo build`：安装包、签名更新归档与清单）、单实例、托盘、终端插件（内嵌 `ghostty-vt.dll`）、右侧面板（Web/Files/Editor/Terminal/Diff）、Markdown、WebView2 与 `browser_*` 工具、两栏设置面板（主题/语言/快捷键/模型/安全/用量/更新）、自动更新（设置页检查/安装/进度/回滚提示）、中文/英文界面翻译、审批记录、窗口与面板状态记忆（`window-state.json` + `config.json` 的 `window`）、系统通知（后台回复完成/审批/`ask_user`，点击回到窗口或对应聊天）、全局快捷键（显示/隐藏窗口、新建聊天、语音键，冲突提示）、Diff 视图（`c1fc946`）。
- 测试：78 个测试文件、377 个顶层测试函数（含 Diff 7 个、默认审批 2 个），`go vet ./...`、`go test ./... -count=1` 与 `-race`（gcc，16 个内部包）全绿；GitHub Actions run #9（`54261fb`）success。

**缺口（按影响排序）**
- **安全默认值与边界（新，最高）**：默认 `auto` 静默已由 5.3 修复（默认改 `network`）；沙箱不解析 symlink/junction；默认工作区创建失败回落用户主目录；hooks 从 `config.json` 读取且无审批；命令可改写 `~/.yy` 的配置与审批记录；无 append-only 审计日志（原 P1-7）。
- **上下文与恢复正确性（新）**：自动压缩先于 transcript 编辑采纳；失败/停止回合覆盖同一 `turn-NNNN` 快照；中文 token 估算偏低；GUI 与 `yy -c` 无会话锁；大输出（MCP/技能脚本）不截断、bash 截断后不落盘；压缩失败/溢出无兜底。
- **SSH 只有单条命令**：`ssh` 工具每次独立连接，无持久会话/SFTP；右侧终端仅本机。
- **子进程隔离不足**：`bash`/`ssh`/工具子进程树在 Windows 上未用 Job Object 兜底，超时/取消可能残留；无 `~/.yy/audit.jsonl` 审计日志。
- **语音未实现**：Voice 按钮与语音快捷键只 Toast。
- **编辑器单文件**：无多标签、无未保存保护。
- **质量门禁**：无 `ui/golden` 视觉回归、无长对话性能基准、Usage 页无趋势图（`ui/chart`）。
- **桌面外壳可靠性与单包膨胀（新）**：`done()` 后台完成时 ticker 泄漏；`post` 静默丢弃；`ui.Effect` 写信号；`internal/app` 51 生产文件 / 12,833 行单包，47 个测试全 `package app`。 <!-- facts:ignore -->
- **文档漂移（新，小）**：README 功能节缺自动更新（设置导航已随四页重构同步）；`port-design.md` 工具数与预算过期；红线 91/≥50 两种口径。
- **遗留**：`docs/handover.md` §3.1 B 真机 GUI 六场景人工走查未做；`mcpskills` 可选来源未启用；v0.1.0 标签发布验证未做。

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

### P1 · 安全与上下文正确性（新增，先做）

**5. 安全默认值与边界加固**（来自 `_archive/yy-research-report-2026-12-16.md` §6，2026-12-16 复核仍存在；5.3 已完成，5.1/5.2/5.4/5.5 待做）
- **5.1 沙箱解析链接**：`sandbox.Resolve` 在 `Clean`/`Rel` 判定前解析 symlink/junction（已存在路径 `EvalSymlinks`；新文件解析父目录再拼回文件名），解析后越界即 `Denied`；补 junction/symlink 逃逸测试（Windows 用 `mklink /J` 构造）。
- **5.2 默认工作区 fail closed**：`defaultWorkspace` 创建 `%USERPROFILE%\.yy\workspace` 失败时不再回落 `homeDir()`；改为返回空并禁用文件工具、明确报错（含修复提示），避免沙箱根变成 `%USERPROFILE%` 让 `.ssh` 等成为“工作区内”。补测试。
- **5.3 默认审批模式** —— ✅ 已完成（2026-12-16）：默认 `approval` 由 `auto` 改为 `network`（`approval.Default`）——工作区内写文件与普通命令仍自动（有沙箱 + 留底 + `/undo` 兜底），网络外发（`fetch_url`/`web_search`/`browser_*`/`ssh`/带网络 sink 的 `bash`）与外部工具一律询问；已有 `config.json` 中显式保存的 `auto`/`always` 不迁移，写成 `unsafe` 或未知值按 `network` 读取（`approval.ParseStored`）。`config.go` 的 `defaultConfig`/`loadConfig`、`view.go` 的 `newApp`、`settings.go` 的 `saveSettings`、`i18n.go` 的 `approvalName` 统一回落到 `approval.Default`；测试 `TestZeroConfigDefaults`/`TestUnsafeConfigIsNotKept` 更新，新增 `TestDefaultApprovalIsNetwork`（默认模式下写文件/普通命令放行，`fetch_url`/网络 `bash`/`ssh`/危险命令询问，红线拒绝）与 `TestStoredApprovalModes`（显式 `auto`/`network`/`always` 保留，`unsafe`/未知值回落 `network`）；README、`docs/security.md`、`CHANGELOG.md`、`docs/port-design.md` 已同步。
- **5.4 hooks 与 `~/.yy` 配置保护**：hooks 从 `config.json` 拆到 `~/.yy/hooks.json`；命令类工具（`bash`/`ssh`）命中写入 `~/.yy/config.json`、`hooks.json`、`approvals.json` 的命令文本时按红线拒绝（覆盖 PowerShell 重定向/`Set-Content` 等常见写法）；`policy_test` 补用例。可选：启动时发现 hooks 内容哈希变化在设置页提示确认。
- **5.5 外部执行类工具纵深防御**：复核确认 `unsafe` 与 `/tools on` 只挂 4 个基础工具（`run_skill_script`/MCP/`browser_eval` 不可用）；对非 `unsafe` 模式，`run_skill_script` 加独立超时（与 6.5 的输出上限共用），并评估“本会话记住此工具”是否对脚本类工具禁用，避免记住后绕过后续询问；红线不做脚本内容扫描（记录为已知边界）。
- 验收：新增 junction 逃逸拒绝、home 回落禁用、默认模式判定、hooks/配置写入红线 4 组测试；`docs/security.md` 同步安全陈述；`phase8_test.go` 文档断言通过。

**6. 上下文与恢复正确性**（来自 `_archive/yy-research-report-2026-12-16.md` §6 + `harness-research.md` §8）
- **6.1 压缩前先采纳编辑**：`compactHistory` 前先让 store 采纳外部编辑（或让 `ItemsCopy` 先 `loadIfEditedLocked`），`Compact` 不得覆盖未采纳的编辑；补 `TestCompactionDoesNotDropEdit`。
- **6.2 失败/停止回合不覆盖快照**：快照目录带 attempt 序号（或失败回合不覆盖已有目录），`/undo` 能回到失败前；补 `TestUndoAfterFailedTurn`。
- **6.3 中文 token 估算**：CJK 字符按约 1 token/字、ASCII 按 4 字符/token 加权（`transcript` 与 `compact` 同步），并用真实 usage 校准阈值。
- **6.4 会话级互斥**：会话目录加进程级文件锁（GUI 与 `yy -c`、两个 headless 互斥），第二个进程给出明确提示；补 `TestConcurrentSessionLock`。
- **6.5 大输出落盘 + 截断视图**（FreeHand 语义）：`bash` 完整输出写到会话目录 `outputs/`（>4MB 保留头尾 2MB 并标注），回模型仍走现有截断并附文件路径；MCP 工具结果与 `run_skill_script` 输出套同一上限（如 20k/8k 字符）；技能脚本加独立超时与进程树清理。
- **6.6 压缩兜底**：开启压缩但摘要失败、或模型报上下文超限时，强制摘要一次并重试（提示可能产生额外调用费用）；自动压缩路径不再 `_, _ =` 吞错，失败写入日志/提示。
- 验收：上述 5 条新测试 + 现有 `phase*_flow_test` 全绿；长对话与中文样本的估算偏差记录在 `docs/handover.md`。

### P2 · Agent 体验与桌面集成（2–4 周）

**7. Diff 视图**（原 5；状态：已完成，提交 `c1fc946`）
- 用 `ui/editor.DiffView` 接 `edit_file`/`write_file` 结果与 `/diff` 命令：统一/分栏切换，支持从 Diff 触发 `/undo`。
- 已实现：`internal/app/diffview.go`（右侧面板 Diff 标签、按文件列出本轮/本会话留底改动、点击查看、统一/分栏切换、从面板触发 `/undo`、`/diff` 打开面板并保留文本回复、撤销后标记已撤销）与 `diffview_test.go` 7 个测试（多文件、编辑、重复编辑、面板撤销、跟随 `/undo`、空态、标签配置名）；`TestDiff*` 通过。
- 验收：一次多文件改动可在右侧面板逐个文件查看差异，`/undo` 后 Diff 消失或标记已撤销（已由 `TestDiffPanelUndoButtonRestoresAndMarksUndone`、`TestDiffPanelFollowsUndoCommand` 覆盖）；待全量测试与提交。

**8. SSH 终端标签 + 持久会话**（原 6）
- 右侧终端新增 SSH 标签：基于 `x/crypto/ssh` + 终端插件的 `Options.Conn`（`io.ReadWriteCloser`，参考 kero 的 mux/重连思路），支持密码/私钥/agent、`~/.ssh/config` 别名、断线重连提示。
- 补 SFTP 文件读写工具（或扩展 `read_file`/`write_file` 的远端模式），与 `ssh` 工具共用 `~/.ssh/config` 解析与 `known_hosts` 校验。
- 验收：交互登录远端 shell、窗口缩放、断线重连；Agent 可读写远端文件并走同一套审批/红线。

**9. Shell 隔离加固与审计日志**（原 7）
- Windows 用 Job Object 包住 `bash`/`ssh`/工具子进程树，超时/取消时整棵树结束；POSIX 用进程组。
- 新增 `%USERPROFILE%\.yy\audit.jsonl`（0600，append-only + 哈希链防篡改）：记录工具调用、审批决定、红线拒绝、文件改动、hooks 启用/变更；安全页提供最近记录与导出（不含完整输出/密钥）。与 5.4 配套。
- 验收：取消运行中的长命令后无残留子进程；审计日志可按会话过滤且不泄露密钥。

**10. 语音输入**（原 8）
- 用 `plugins/audiocapture` 采集，调用可配置的 OpenAI 兼容 STT 端点（配置项放模型/快捷键页），接通 Voice 按钮与全局语音键；无端点时保持现有 Toast。
- 验收：按键开始/停止录音，转写文本进入输入框而非直接发送；无麦克风或端点失败有明确提示。

**11. 编辑器多标签与未保存保护**（原 9）
- 参考 zfm 的 tab 模型，右侧编辑器支持多文件标签、关闭确认、与产物/文件树联动；可选预览同步滚动。
- 验收：打开多个文件可切换，未保存关闭弹确认，保存后标签脏标记清除。

### P3 · 能力扩展与质量门禁（4–8 周）

**12. 桌面外壳可靠性修复与架构收敛**（来自 `internal-app-optimization.md`）
- 立即小修（建议随 P1 一起提交）：
  - `done()` 把 `a.running--` 与 `ticking` 收尾移出“非当前会话提前 return”（`c.busy`/`c.cancel` 已按会话处理），补 `TestBackgroundTurnStopsTicker`；`a.cancel` 双份状态在拆 runtime 时合并为会话级一份。
  - `post()` 在窗口未就绪时不再静默丢：至少记日志；推荐按方案 A1 做有界队列（256）+ 合并，就绪后按序 flush。
  - `doceditor.go` 把 `ui.Effect` 内写信号改为 `ui.Watch(Version, apply)`（apply 不追踪、可写）。
  - 删除 `visibleSteps` 死代码（`chat.go:587`）。
- Phase 0：`internal/archtest`（文件 ≤500/硬上限 700、包 ≤6,000，用 allowlist 逐项清空；依赖方向用 `go list -deps` 断言）接入 CI；采集基线（冷/增量构建耗时、200 轮帧耗时）。
- Phase 1–3：按 `ui/kit` → `platform` → `runtime`（`Poster`/`Sink`/`Page`/`Approver` 接口）逐步拆包，每阶段独立提交、行为不变；Phase 4–6（UI 四包、`app` ≤1,500 行、i18n）以 17 的 golden 基线为前提再决定。
- 修正：47 个测试仍 `package app`，迁出成本高；不追求一次到位；行数目标作门禁而非硬性；MyGo 跨包共享 `ui.Context` 需先做最小试验。
- 验收：`go test ./internal/archtest` 进 CI；立即小修项各带 1 个测试。

**13. 文档一致性回填**（来自 `_archive/yy-research-report-2026-12-16.md` §9.2 剩余项，小）
- README：设置导航已改为四页（通用/模型/安全/用量，2026-12-18）；功能节补自动更新条目。
- `port-design.md`：§0 默认工具 5 → 18；测试段 15 工具/5185 → 18/7044（或指向现状）。
- 红线口径统一为 91 条（`policy_test.go` 断言精确 91；README/security/handover 同步）。
- 验收：`phase8_test.go` 通过；`grep` 不再出现旧口径。

**14. Git worktree 隔离 / 并行会话**（原 10，参考 cove、nsgo-onegit）
- 每个会话可选独立 worktree（分支/目录），删除会话时清理；无 git 仓库时回退当前行为。
- 验收：同一仓库两个会话并行改动互不覆盖，合并/清理有明确入口。

**15. 子 Agent / Plan-Todo（opt-in）**（原 11）
- 在现有单 Agent 上增加子任务工具（受限工具集、独立上下文）或 plan 只读模式，按需启用框架 workflow。
- 备注：`harness-research.md` 指出 AF-Go harness 的 plan/todo/进度节流面向弱模型，FreeHand 主张交给强模型；yy 默认关闭是刻意选择，若做只做默认关的只读 plan 或显式子任务工具，并做 A/B 评估。
- 验收：主 Agent 可派发子任务并汇总结果；plan 模式下写工具被禁用，退出后恢复。

**16. MCP 双向**（原 12）
- 新增 `yy mcp serve` 暴露 yy 的工具/会话给外部客户端；启用 `mcpskills` 可选来源（默认仍关）。
- 验收：外部 MCP 客户端可列出并调用 yy 工具；`mcpskills` 开关不影响现有 skills 加载。

**17. 视觉回归与性能基准**（原 13）
- `ui/golden` 子进程快照（亮/暗 × 中/英）接入 CI；长对话（200+ 轮）帧耗时与内存基准；Usage 页用 `ui/chart` 画 token/成本趋势。
- 验收：UI 改动在 CI 出现可审阅的像素差异；性能回归超过阈值时 CI 失败（200 轮 p95 帧耗时基准也能捕获 ticker 泄漏类问题）。

**18. 合规与署名**（原 14）
- **不复制** zfm（AGPL-3.0）与 repi（无 LICENSE）代码；借鉴 MIT 仓库（cove、kero、FreeHand 等）需保留署名并补 `THIRD_PARTY_NOTICES`。FreeHand 无原生 Windows 且为 Alpha，只借鉴语义不复制代码；`harness-research.md` 仅作设计参考。
- 验收：仓库内有第三方声明文件，新增借鉴代码有来源注释。

### P4 · 探索项（有明确需求再立项）

- `yy serve` / daemon 模式与移动端（mygo mobile）。
- Linux / macOS 桌面构建（当前仅 Windows 桌面；非 Windows 只有 `headless_other.go` 空实现）。
- 迁移到 mygo i18n catalog（替换 `internal/app/i18n.go` 自建层，需 `mygo generate` 流程与现有 `go build` 并存）。
- Windows 11 Mica/Acrylic 材质（`WindowOptions.Vibrancy`，yy 暂未启用）。
- 常驻审批规则（AF-Go standing rules 的参数粒度“别再问我”，跨会话持久化；需与 9 的审计/红线一起评估）。
- FreeHand 式额外自愈（图片/推理块被拒时剥离后重试；按 Chat Completions 场景评估后决定）。
- 参考 AF-Go `contextwindow` 的 50%/80% 阈值策略，作为 6.6 之后的压缩策略备选。
- 验证 MyGo 的 `ui.Context` 能否跨包共享（12 的 Phase 4 前置试验）。

## 3. 建议排期与依赖

| 阶段 | 条目 | 依赖 | 主要收益 |
|---|---|---|---|
| P0 | 1 → 2 → 3 → 4（已完成） | 1 是其余项的门禁；2 依赖 1 的发布流水线 | 可交付、可升级、可日常使用 |
| P1 | 5（5.3 已完成；5.1/5.2/5.4/5.5 待做）、6（可并行；建议 5.1/5.2 先行） | 5.4 与 9 共享审计/配置保护；6.5 与 5.5 共享技能脚本超时/输出上限 | 默认安全与上下文不丢 |
| P2 | 7（已完成）→ 8、9、10、11 | 9 依赖 5.4；7 复用右侧面板 | Agent 体验与桌面集成 |
| P3 | 12–18（12 的小修可提前；13 可随时） | 12 的 Phase 4 依赖 17 的截图基线；14/15 依赖稳定的会话模型 | 工程质量与能力扩展 |
| 并行 | 真机 GUI 六场景走查（handover §3.1 B）；v0.1.0 标签发布验证 | 无 | 关闭移植 DoD 与发布遗留 |

## 4. 风险与前提

- **MyGo 与 AF-Go 均处于 preview**：MyGo 为 public preview；AF-Go 也是 public preview（AF 1.0 才生产就绪，Go 版缺 DevUI/Handoff/Declarative 等，见 mygo 报告附录 C）。任何框架升级都先跑 `framework-check.yml` + 全量测试 + `-race`，必要时保留旧伪版本回退点；报告中的 API 坐标以本地树为准。
- **调研报告的口径**：三份新报告基于 `6080193`，部分数字与实测不一致（§0.3），且 `internal-app-optimization.md` 的基线自述与数字口径矛盾；引用前按当前源码复核。
- **默认审批变更影响体验**：5.3 已确认并改为默认 `network`，会增加网络类询问；保留“本会话记住此工具”与一键切回 `auto`/`always`，已有配置显式保存的模式不迁移。
- **架构拆分风险**：47 个 `package app` 测试、MyGo 跨包共享未验证；按 allowlist 渐进，Phase 4 以 golden 基线为前提，不一次到位。
- **Windows 优先**：Job Object、WebView2、ConPTY、通知/全局快捷键都按 Windows 实现，跨平台项放 P4。
- **不破坏既有约定**：默认工具顺序与 schema 预算（`tools_schema_test.go`）、安全陈述（`phase8_test.go` 锁定 `README.md`/`docs/security.md`）、界面文案（`TestLanguageTranslatesUI` 等）在改动时同步更新测试与文档。
- **每次交付**：`gofmt -l`、`go vet ./...`、`go test ./... -count=1`，涉及并发时补 `-race`，并重建 `yy.exe`。

## 5. 本次文档同步说明

- 初版：新增本文件；`docs/handover.md` 增加路线图链接与“后续路线”指向；`.ai-memory/project_memory.md`、`.ai-memory/handoff.md` 与 `.workbuddy/memory/2026-12-16.md` 记录路线图要点与交叉验证结论。
- 第 2 版（2026-12-16）：交叉验证 `_archive/yy-research-report-2026-12-16.md`、`harness-research.md`、`internal-app-optimization.md` 与 `mygo-research.md` 新增附录 B.8/C（结论见 §0.2）；新增 P1「安全与上下文正确性」（5、6），原 P1 条目顺延为 7–11 并改归 P2，原 P2 条目顺延为 12–18 并改归 P3，原 P3 探索项改为 P4；修正 §1 现状与缺口、§3 依赖、§4 风险；实测数字统一到 §0.3。同步更新 `docs/handover.md`、`.ai-memory/project_memory.md`、`.ai-memory/handoff.md` 与 `.workbuddy/memory/2026-12-16.md`。
- 2026-12-16（5.3）：默认审批 `auto`→`network`；新增 `approval.Default`/`ParseStored` 与 2 个测试（`TestDefaultApprovalIsNetwork`、`TestStoredApprovalModes`）；同步 README、`docs/security.md`、`CHANGELOG.md`、`docs/port-design.md`、本文件、`docs/handover.md`、`.ai-memory/project_memory.md`、`.ai-memory/handoff.md` 与 `.workbuddy/memory/2026-12-16.md`。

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

- **2026-12-16 · 调研报告交叉验证与 roadmap 第 2 版：已完成**
  - 通读 `_archive/yy-research-report-2026-12-16.md`、`harness-research.md`、`internal-app-optimization.md` 与 `mygo-research.md` 更新（附录 B.8/C），对照当前源码逐条复核（见 §0.2）。
  - 复核确认：默认 `auto` 静默写/命令/fetch、沙箱不解析 symlink/junction、默认工作区回落 home、hooks 无审批、压缩先于编辑采纳、失败回合覆盖快照、无会话锁、中文 token 低估、MCP/技能脚本不截断、`done()` ticker 泄漏、`ui.Effect` 写信号、`visibleSteps` 死代码、文档漂移剩余项与 91 条红线口径。
  - 复核修正：`run_skill_script`/MCP/`browser_eval` 在 `unsafe`/`/tools on` 下不挂载（红线缺口降级为纵深防御）；单 `a.cancel` 槽在当前切换路径下未复现停错会话；yy 报告的 Diff/通知/全局键/状态记忆缺口已被 P0-3/P0-4/P1-5 覆盖。
  - roadmap 调整：新增 P1（5 安全默认值、6 上下文与恢复正确性），顺延重排 P2/P3/P4，新增 12 架构收敛与 13 文档回填，风险补充 AF-Go preview 与口径说明。
  - P1-5 Diff 视图代码同步提交为 `c1fc946`（`diffview.go`/`diffview_test.go` 及 `panel.go`/`state.go`/`icons.go`/`view.go`/`commands.go`/`sessions.go`/`agent.go`/`conversations.go`），`TestDiff` 7 个通过；本版将其编号为 P2-7，状态改为已完成。
  - 下一步：P1-5 安全默认值与边界加固（5.3 默认审批改 `network` 需产品确认）与 6 上下文/恢复正确性；12 的小修（`done()` 收尾、`post()` 日志、`doceditor.go` 改 `ui.Watch`、删 `visibleSteps`）可提前。

- **2026-12-16 · P1-5.3 默认审批模式改 `network`：已完成**
  - `internal/approval/mode.go` 新增 `Default = Network` 与 `ParseStored`（只接受 `auto`/`network`/`always`，`unsafe` 与未知值回落 `Default`）；`internal/app/config.go` 的 `defaultConfig` 改为 `approval.Default.String()`、`loadConfig` 改用 `ParseStored`；`view.go` 的 `newApp`、`settings.go` 的 `saveSettings`、`i18n.go` 的 `approvalName` 的 `unsafe` 回落统一为 `approval.Default`。
  - 行为：新配置默认 `network`——工作区内 `write_file`/`edit_file`/普通 `bash` 自动放行（沙箱 + 留底 + `/undo` 兜底）；`fetch_url`/`web_search`/`ssh`/`browser_*`/带网络 sink 的 `bash` 与外部工具询问；危险命令询问、红线硬拒。已有配置显式保存的 `auto`/`always` 保持不变。
  - 测试：更新 `phase8_test.go` 的 `TestZeroConfigDefaults` 与 `approval_flow_test.go` 的 `TestUnsafeConfigIsNotKept`（`unsafe` 读回 `network`）；新增 `TestDefaultApprovalIsNetwork` 与 `TestStoredApprovalModes`。`go test ./... -count=1` 全绿（16 个内部包，`internal/app` 约 105s）。
  - 文档：README（审批与红线、首次使用表、配置说明/示例/默认值）、`docs/security.md`（默认模式与工具表）、`CHANGELOG.md`、`docs/port-design.md`（模式表与默认配置）、本文件、`docs/handover.md`、`.ai-memory/project_memory.md`、`.ai-memory/handoff.md` 与 `.workbuddy/memory/2026-12-16.md` 同步。
  - 下一步：P1 5.1（沙箱解析 symlink/junction）、5.2（默认工作区 fail closed）、5.4/5.5 与 6 上下文/恢复正确性。

- **2026-12-16 · P1 安全与上下文正确性、P2/P3 批量推进：已完成（除下表「仍未完成」项）**
  - **5.1 沙箱解析链接**：`sandbox.Resolve` 在 `Clean`/`Rel` 后对根与目标做 `resolveReal`（存在路径 `EvalSymlinks`、新文件解析最深存在父目录、悬空 symlink 解析目标），任一越界返回 `*Denied`；`TestResolveDeniesLinkEscape`（Windows 用 `mklink /J` junction，其他用 symlink）。
  - **5.2 默认工作区 fail closed**：`defaultWorkspaceDir()` 失败返回错误、`defaultWorkspace()` 返回空（不再回落 `homeDir()`）；`tools.Workspace` 新增 `Unavailable`，`Read/Write/Edit/Search` 与 `runBash` 直接报错；`folderFor` 不再回落 `os.Getwd()`；终端仍以 `homeDir()` 兜底；`TestDefaultWorkspaceFailsClosed`。
  - **5.4 hooks 拆分与配置保护**：`internal/hooks/file.go`（`hooks.json`，0600，空配置删除文件，坏 JSON 视为无钩子）；`config.go` 的 `Hooks` 改 `json:"-"`，加载时读 `hooks.json` 并把旧 `config.json` 的 `hooks` 迁过去后重写去掉；`policy.ProtectedConfigWrite`（`.yy/{config,hooks,approvals,auth}.json` + 重定向/`Set-Content`/`Out-File`/`copy`/`move`/`rm`/`sed -i`/`python -c` 等写标记）返回 `CONFIG_TAMPER` 红线；`TestConfigFilesAreProtectedFromShellWrites`、`TestHooksFileRoundTrip`、更新 `TestHooksOnlyFromUserConfig`。
  - **5.5 外部执行纵深防御**：技能脚本经 `tools.RunCommand` 独立 60s 超时 + 进程树结束 + 8000 字符输出上限；`approval.Rememberable` 让动态执行工具（`mcp__*`、`run_skill_script`、`browser_eval`、`skill_install`、`mcp_add`）不可“本会话记住”，`ToolAllowedRule`/`toolRemembered`/`askAnswer` 同步；`TestRememberableRules`、`TestToolAllowedRuleSkipsDynamicTools`。
  - **6.1 压缩前采纳编辑**：`transcript.Store.ItemsCopy` 先 `loadIfEditedLocked`；`TestCompactionDoesNotDropEdit`（外部编辑 transcript.json 后自动压缩，摘要后仍保留编辑内容）。
  - **6.2 失败/停止回合快照不覆盖**：`snapshot` 增加 `Attempt` 与 `turn-NNNN-aNN` 目录，`Take` 选下一个不存在的尝试目录；排序/撤销/prune 按 (turn, attempt)；`TestUndoAfterFailedTurn`（失败回合 + 重试 + 两次 `/undo` 逐级回到失败前）。
  - **6.3 中文 token 估算**：`transcript.EstimateTextTokens`（CJK ~1 token/字，ASCII ~4 字符/token，向上取整），`estimateTokens` 与 `compact.tokenCounter` 共用；`TestEstimateCJKTokens`、更新 `TestEstimateWithoutUsage`（259）。
  - **6.4 会话级进程锁**：`session.Acquire`（`.lock`，Windows `LockFileEx` / 其他 `flock` 非阻塞独占）持锁至聊天关闭/进程退出；`ensureStore` 失败设 `storeErr`，GUI 发送/编辑/压缩与 headless 输出明确错误（`ErrLocked` 提示在另一个 yy 进程中打开）；删除聊天先释放锁；`OnWillQuit` 释放全部；`TestConcurrentSessionLock`、`TestAcquireMakesTheFolder`。
  - **6.5 大输出落盘与截断**：`bash` 输出超上限时完整文本写入 `sessions/<id>/outputs/bash-turn-...txt`（0600，>4MB 保留头尾各 2MB 并标注 UTF-8 安全边界），工具结果附路径；MCP 结果截断到 20k 字符；技能脚本 8k；`TestLongBashOutputSaved`、`TestRunCommandBoundsOutputAndTime`。
  - **6.6 压缩兜底**：自动压缩失败写 `applog`；`isContextOverflow` 识别上下文超限错误后强制摘要并重试同一轮；成功记日志。
  - **12 立即小修**：`done()` 把 `running--`/ticker 收尾移到“非当前会话早退”之前（`TestBackgroundTurnStopsTicker`）；`post()` 就绪前进入上限 256 的有界 backlog 并在窗口就绪时按序 flush（`TestPostQueuesBeforeWindowReady`）；`doceditor.go` 改为 `ui.Watch(a.docEd.Version, ...)`；删除 `visibleSteps` 死代码。
  - **13 文档回填**：README（设置导航含 Updates、自动更新/语音/多标签/SSH 终端/worktree/plan/审计/输出落盘/MCP serve、hooks.json、红线 91、工具与命令表）；`docs/security.md`（91 条 + CONFIG_TAMPER、symlink/junction、fail closed、hooks.json、会话锁、输出文件、动态工具不可记住、slow script 限制、测试节）；`port-design.md` 工具数/预算与新增包说明见后续同步；新增 `THIRD_PARTY_NOTICES.md`。
  - **14 Git worktree**：`/worktree [分支名|off]`（`worktree.go`）：在 `~/.yy/worktrees/<sid>` 用 `git worktree add -b <分支> ... HEAD` 建独立工作树，`conversation.worktree/worktreeBranch` 写入 `meta.json`（`worktree`/`worktree_branch`）并随重启恢复，`ask/workspace/folderFor/turnsFromStore/chatRoot` 使用该目录；删除聊天执行 `git worktree remove --force` + `git branch -D` + 清理目录；非 git 项目与非法分支名给出提示并保持原样；`TestWorktreeChatParallel`、`TestWorktreeNeedsGitProject`。
  - **15 Plan 模式（只读）**：`/plan [on|off]`（`plancmd.go`）挂载只读工具（read_file/calculate/rg/fetch_url/web_search/now/ask_user）并在提示词前置 PLAN 模式说明，切换时 `model.rebuild()` 重建 agent 保留会话；`/plan off` 恢复正常工具；`TestPlanModeIsReadOnlyUntilTurnedOff`。（未做子 Agent 工具。）
  - **16 MCP 双向（serve 侧）**：`yy mcp serve [--workspace <dir>]`（`internal/mcp/server.go`）通过 stdio 暴露 `yy_read_file`/`yy_write_file`/`yy_edit_file`/`yy_search`/`yy_bash`/`yy_now`/`yy_list_sessions`/`yy_read_session`；工作区沙箱与红线仍生效，会话 id 校验防止路径穿越；`TestToolServerExposesToolsAndSessions`。`mcpskills` 可选来源保持默认关闭（未启用）。
  - **17 性能与 Usage 图表**：`settingsUsage` 增加 `ui/chart` 柱状图（前 8 个聊天的 token 用量）；`TestLongConversationFrameTime`（240 轮布局首帧 <8s、稳定帧 <500ms）。（未接入 `ui/golden` 像素快照基线。）
  - **18 合规署名**：新增 `THIRD_PARTY_NOTICES.md`（直接依赖、内嵌 libghostty-vt、MIT 参考项目、明确未复制 AGPL 的 zfm 与无 LICENSE 的 repi）。
  - **8 SSH 终端标签**：`tools.SSHTerminal`（`OpenSSHTerminal`，PTY、`io.ReadWriteCloser`、`Resize(cols,rows)`，密钥/agent 与 known_hosts 同 `ssh` 工具），右侧终端面板地球按钮 + 主机/私钥对话框（`sshterminal.go`），新标签运行远端 shell；`TestOpenSSHTerminalShellAndResize`。SFTP 文件读写工具未做。
  - **9 Shell 隔离 + 审计**：`proc_job`（Windows Job Object `startProcTree`，超时/取消 `TerminateJobObject` + taskkill 兜底；非 Windows 进程组）用于 `Shell.Exec` 与 `RunCommand`；`internal/audit`（`%USERPROFILE%\.yy\audit.jsonl`，0600，append-only + SHA-256 哈希链，`Verify` 检出改动/删除，`Sanitize` 打码密钥并截 300 字，`Recent`/`Export`）；接入工具调用、审批决定、红线拒绝（`GuardConfig.OnRefusal`）、文件改动、hooks 启用；安全页显示最近 8 条并提供 `Export audit log`；`internal/audit/audit_test.go`。
  - **10 语音输入**：`voice.go` 用 `plugins/audiocapture` 录 16 kHz 单声道 PCM，二次按键停止后编码 WAV POST 到 OpenAI 兼容 `/audio/transcriptions`（`config.stt.baseURL/model`，空则复用模型端点与 `whisper-1`），识别文本填入输入框不自动发送；失败/无麦克风/录音过短均有 Toast；设置模型页新增 Speech-to-text 两项；`TestVoiceInputRecordsAndFillsDraft`、`TestVoiceCustomSTTConfig`、更新 `TestVoiceShortcut`（假麦克风后端）。
  - **11 编辑器多标签**：`doceditor.go` 重写为 `docTab` 列表（标题、脏点、关闭按钮），切换保留未保存文本与 Modified 状态，重复打开同文件切换标签，关闭脏标签弹确认 `docCloseDialog`，保存/另存更新标签；`TestEditorTabsKeepEditsAndWarnOnClose`、`TestEditorSaveMarksTabClean`。
  - **仍未完成 / 明确后置**：P3-12 的 `internal/archtest` 门禁与拆包 Phase；P3-15 子 Agent 工具（Plan 只读模式已做）；P3-16 `mcpskills` 可选来源（保持默认未启用）；P3-17 `ui/golden` 子进程视觉回归基线（Usage 图表与长对话帧预算已做）。P2-8 的 SFTP 文件读写工具（`ssh_file`）已于 2026-12-17 完成，见 §7.2。

## 7. 剩余工作开发计划（2026-12-17，SFTP 选型 `pkg/sftp`）

> 前置状态：P0/P1 全部与 P2/P3 大部分已在 2026-12-16 夜间完成并推送（`28190e0`；随后 `cf5c0e8`/`c201a90`/`e8017c8` 修 Voice 按钮、无设备提示与 Toast 顶部显示）。剩余项见 §6 末「仍未完成 / 明确后置」与 `docs/handover.md` §8，这里给出顺序、设计与验收。

### 7.1 顺序总览

| 阶段 | 内容 | 前置 | 产物 / 验收 |
|---|---|---|---|
| **W1** | SFTP 文件工具：单工具 `ssh_file`（`read`/`write`/`list`），依赖 `github.com/pkg/sftp` | 无 | `internal/tools/sshfile.go` + 测试、approval/policy 分类、schema 预算 18→19 与文档同步；相关测试 + `-race` 全绿 |
| **W2** | `internal/archtest` Phase 0 门禁（文件/包规模、依赖方向、allowlist，不拆包） | 无（可与 W1 并行） | 新包 `internal/archtest` 测试 + `testdata` 基线；现有 `go test ./...` 自动执行 |
| **W3** | `ui/golden` 视觉基线 4 张（聊天主界面/设置页 × 亮/暗）+ 可选 CI job | 建议 W1 后（互不依赖） | `internal/app/testdata/golden/*.png`、`MYGO_UPDATE_GOLDEN=1` 更新、门控测试 |
| **W4** | 真机 GUI 走查（原六场景 + `ssh_file`）+ 发布验证（`v0.1.0` → `v0.1.1` 自更新/回滚） | W1 完成 | `docs/port-design.md` Phase 8 结论、GitHub release 与更新验证记录（人工/外部动作） |
| **W5** | 观察后置：子 Agent、`mcpskills` 来源、拆包 Phase 1–3、`port-design` 口径声明 | 触发条件见 §7.6 | 默认不做；触发后再立项 |

原则：每阶段独立提交、独立测试、可回滚；不把未测完的改动与文档混在一个提交里；每阶段结束时 `gofmt -l`、`go vet ./...`、`go test ./... -count=1` 与相关 `-race` 全绿。

**当前状态（2026-12-18）**：W1 已完成（内核 `f13d034`、app 接线 `5319a8d`、文档同步 `7b1d858`；工具 19 个 / schema 预算 7717）；W2 已完成（`internal/archtest` Phase 0）；W3 已完成（`7f9e9ad`：4 张视觉基线 + `YY_GOLDEN=1` 门控 + 手动 CI job）；W4 部分完成：`v0.1.0`（release run `50220311318`）与 `v0.1.1`（release run `50230409969`，首次附带免安装版 `yy-0.1.1-windows-amd64-portable.zip` 与 `0.1.0→0.1.1` 增量包）均已发布，v0.1.0 安装与基本功能已人工确认正常，真机走查与 `v0.1.0 → v0.1.1` 自更新/回滚/免安装版解压运行仍待人工；W5 默认不做。

### 7.2 W1 · SFTP 文件工具（P2-8 剩余）—— ✅ 已完成（2026-12-17）

**选型结论（2026-12-17）**：`github.com/pkg/sftp` **≥ v1.13.13**（BSD-2-Clause；v1.13.13 于 2026-11-24 发布并修 GHSA-2cq8-f6vp-3rjq，2026-12 仍活跃；v2 仍 alpha 不用）。新增依赖只有它本身与间接依赖 `github.com/kr/fs`（BSD-3-Clause）；SSH 层复用已有 `golang.org/x/crypto v0.60.0` 与 `internal/tools/ssh.go` 的 `resolveSSH`/`sshAuth`/`sshHostKeyCallback`。评估后不选的其他包：`melbahja/goph` 与 `moov-io/go-sftp` 都是 `pkg/sftp` 的更高层包装（后者缺省跳过 host-key 校验且路径语义特殊）；`Clever/sftp` 是服务端可插拔后端分支；`go-filesystems/sftp` 只有服务端；`drakkan/sftpgo` 是完整套件。mygo 官方插件（26 个）与 `D://github//mygo` 全仓均无 SSH/SFTP 文件协议组件（`plugins/terminal` 只有 PTY 视图 + `Options.Conn`）。

**工具形态**：一个工具 `ssh_file`（不拆成三个工具，控制 schema 预算与审批噪音）。

```jsonc
// tools.SSHFileInput
{
  "host": "user@host | host:port | ~/.ssh/config 别名（同 ssh 工具）",
  "op": "read | write | list",
  "path": "/remote/path",
  "content": "op=write 时的完整文本，<=1 MiB",
  "offset": 0,                  // op=read 时的字节偏移，默认 0
  "identity_file": ""           // 可选私钥路径（不传则按 ssh 工具规则找 ~/.ssh 与 agent）
}
```

- **连接**：每次调用新建 SSH 连接（与 `ssh` 工具一致，无持久会话/连接池），`sshDialTimeout` 15s 握手，整次调用 60s 上限（`context.WithTimeout`，超时会话关闭并返回可读超时错误）；主机密钥按 `~/.ssh/known_hosts` 校验（`sshHostKeyCallback`），仅密钥/ssh-agent，不支持密码。
- **`read`**：`sftp.Open` 后从 `offset` 读取最多 32 KiB，按 UTF-8 边界截到 **8000 字符**（与 `read_file` 一致）；若还有更多内容追加 `[truncated: use offset ...]` 提示。
- **`write`**：`content` 必填且 ≤ **1 MiB**（超限直接报错、不截断不写）；`sftp.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_TRUNC)`，写后 `Close` 检查错误并返回写入字节数与路径。
- **`list`**：`ReadDir` 按名称升序返回 `name  size  mode  mtime`，最多 **200 条**，超出注明剩余数量。
- **校验/错误**：`op` 只接受 `read|write|list`，`path` 非空、不含 NUL；`write` 缺 `content` 报错；`~` 不在远端展开（提示用绝对路径或登录家目录相对路径）；SFTP 状态错误映射为 `no such file` / `permission denied` 等可读文本；主机/密钥错误沿用 `ssh` 工具文案。
- **明确边界**：远端路径不受本地 `sandbox` 限制、不进每轮 `snapshot`、不可 `/undo`、不进 `/diff`、不扫描红线（非命令工具，不执行远端命令）；无 `rm`/`rename`/`mkdir`/`chmod`。

**接线与分类**
- `internal/tools/ssh.go`：把 `RunSSH` 与 `OpenSSHTerminal` 重复的 `resolveSSH → sshAuth → sshHostKeyCallback → dial → ssh.NewClientConn` 抽成 `dialSSH(ctx, target) (*ssh.Client, error)`，保持现有错误文案不变（原测试必须继续通过）；新文件 `internal/tools/sshfile.go` 复用同一 helper。
- `internal/app/agent.go`：`tools()` 在 `ssh` 之后注册 `ssh_file`（`ApprovalRequiredFunc`，描述 ≤2 行）；`/doctor` 与 `toolNames()` 自动跟随；`/plan` 模式**不挂载**（`planTools` 不加）。
- `internal/approval/approval.go`：`externalTool(n)` 加 `ssh_file` → `auto`/`network`/`always` 每次都询问、`unsafe` 放行；`Rememberable("ssh_file")` 返回 **false**（远端写入在沙箱/快照/红线/`/undo` 之外且 host 可变，不提供「本会话记住」；后续如做按 host 白名单另立项）。
- `internal/policy/policy.go`：`ReachesNetwork` 将 `ssh_file` 计为联网工具（与 `fetch_url`/`web_search`/`ssh`/`browser_*` 同类）；`Explain` 不作用于 `ssh_file`。

**测试（先写测试）**
- `internal/tools/ssh_test.go` 的进程内 SSH 测试服务器新增 `subsystem` 请求处理：名为 `sftp` 时 `sftp.NewServer(ch).Serve()`；原 `exec`/PTY 用例保持不变。
- 新 `internal/tools/sshfile_test.go`：`list`/`write`/`read` 往返与排序；`offset` 与 8000 字符截断；写 >1 MiB 拒绝且远端文件未变；`list` >200 截断；空 `op`/空 `path`/非法 `op`/缺少 `content`；未知主机密钥拒绝（不连 SFTP）；连接超时与调用取消；`no such file` 文案。
- `internal/approval` 用例：四模式下 `ssh_file` 的判定（`auto`/`network`/`always` 为 Ask，`unsafe` 为 Allow）、`Rememberable("ssh_file") == false`、`ReachesNetwork("ssh_file", ...) == true`。
- `internal/app/tools_schema_test.go`：`wantNames` 18→**19**，`budget` 按实测新 total 写死（先跑 `go test -run TestToolSchemaBudget -v` 取 `perTool["ssh_file"]` 后的 total）；`prompt` 相关测试若列出工具/描述预算同步。
- 新 `internal/app/sftp_flow_test.go`：`network` 模式下模型调用 `ssh_file` 弹审批（工具名 + host/path 摘要），拒绝时不建连接；允许后经进程内 SSH 测试服务器完成一次 `read`/`list`；`/plan` 下工具集不含 `ssh_file`；`/doctor` 工具清单含 `ssh_file`；审计日志出现一次 `ssh_file invoked`。

**文档与提交**
- `THIRD_PARTY_NOTICES.md` 增补 `pkg/sftp`（BSD-2-Clause）与 `kr/fs`（BSD-3-Clause）；README 工具表与数量（18→19）、审批说明、已知边界（无删除/重命名，远端路径不在沙箱，不记住）；`docs/security.md` 工具表、审批矩阵、沙箱边界、上限（8000 字符读 / 1 MiB 写 / 200 条列表 / 60s）、known_hosts；`docs/port-design.md` 工具数与预算；`CHANGELOG.md`；本文件 §6、`docs/handover.md`、`.ai-memory/*`、`.workbuddy/memory`。
- 验收：`go get github.com/pkg/sftp@v1.13.13`（随后 `go mod tidy`）；`gofmt -l .`、`go build ./...`、`go vet ./...`、`go test ./internal/tools ./internal/approval ./internal/app -count=1`、`CGO_ENABLED=1 CC=clang go test -race ./internal/tools ./internal/approval -count=1`；`build.cmd` 重建 `yy.exe`；建议两个提交：① 依赖 + `dialSSH` 抽取 + `sshfile` 内核 + tools 测试；② app 接线/审批分类 + 流程测试 + 文档。

**完成记录（2026-12-17）**：提交 `f13d034`（依赖、`dialSSH`、`sshfile.go`、tools/approval/policy/prompt 测试）与 `5319a8d`（`agent.go` 接线、审批不可记住与弹窗隐藏复选框、`sftp_flow_test.go`、schema 预算 7717）；文档同步单独提交。验收命令全部通过（含 `-race`）。

### 7.3 W2 · `internal/archtest` Phase 0 —— ✅ 已完成（2026-12-17）

**目标**：把现有规模与依赖基线变成 CI 门禁，不拆 `internal/app`。

- **文件规模**：生产 `.go` 硬上限 700 行；>500 行须进入 `internal/archtest/testdata/allowlist.txt`（记录当前行数上限，**只减不增**：增长即失败，新文件 >500 失败，文件降到 ≤500 后必须从表里删掉）。当前基线（实现时用 `wc -l` 重新生成）：`internal/app/view.go` 1249、`internal/app/agent.go` 1192、`internal/transcript/store.go` 908、`internal/app/settings.go` 845、`internal/app/sidebar.go` 731、`internal/app/chat.go` 680、`internal/policy/policy.go` 676、`internal/approval/approval.go` 595、`internal/app/browsertools.go` 561。
- **包预算**：`internal/app` 与 15 个内部包的生产/测试行数上限写入基线（只减不增；上调需在同 PR 更新并说明）。
- **依赖方向**：`internal/policy`、`internal/sandbox` 不得导入 `internal/app`（及 `github.com/egoist/mygo` UI 包）；`internal/applog`、`internal/yyhome` 保持叶子（仅标准库）；生产代码不得导入 `internal/archtest`；`internal/app` 不被其他 `internal/*` 导入；`internal/tools` 不导入 `internal/app`。实现用 `go list -json ./...` 解析（不新增依赖、不引 `go/packages`）。
- **接线**：现有 `go test ./...` 自动运行；README「测试」节与 `docs/handover.md` §5 代码地图补一行；`CHANGELOG.md` 记录。禁止顺手改名/拆包。

**完成记录（2026-12-17）**：新增 `internal/archtest/`（`doc.go` + `archtest_test.go` + `testdata/allowlist.txt`、`testdata/budget.txt`）。按实测基线，allowlist 为 12 个文件（`view.go` 1252、`agent.go` 1221、`store.go` 908、`settings.go` 845、`sidebar.go` 737、`chat.go` 680、`policy.go` 676、`approval.go` 634、`browsertools.go` 561、`sessions.go` 532、`commands.go` 526、`config.go` 506）；包预算覆盖 `cmd/yy` 与 17 个 `internal/*` 包；`applog` 实际依赖 `yyhome`，故规则为 `applog` 仅标准库 + `yyhome`（`yyhome` 仅标准库），未改代码。三个测试 `TestProductionFileSize`/`TestPackageLineBudget`/`TestDependencyDirection` 随 `go test ./...` 运行，探针验证 503 行新文件会被拦截。

### 7.4 W3 · `ui/golden` 视觉基线（P3-17 剩余）—— ✅ 已完成（2026-12-17）

- **画面（4 张）**：聊天主界面（中文）× Light / Dark；设置面板（中文，模型页或安全页）× Light / Dark；固定 `ui.Tester` 尺寸（如 1120×760）、固定假数据（无动态时间/token/光标闪烁，多帧稳定后截）。
- **实现**：基线入库 `internal/app/testdata/golden/*.png`（mygo `ui/golden.Match(t, tt, path, golden.Tolerance{Channel: 2, PerMille: 5})`）；`MYGO_UPDATE_GOLDEN=1 go test ./internal/app -run TestGolden -count=1` 手动更新；默认测试用 `YY_GOLDEN=1` 或 `testing.Short()` 门控（避免任意机器默认跑像素比较）；CI 增加手动触发或单独可选 job，失败上传 `*.got.png`。
- **维护规则**：用比例阈值而非零差异；若 CI runner 字体/DPI 漂移导致假红，降级为本地/手动 job，不设必需门禁。基线落地后，§7.6 的拆包 Phase 1–3 才有视觉安全网。

**完成记录（2026-12-17）**：提交 `7f9e9ad`（`internal/app/golden_test.go`、`internal/app/testdata/golden/{chat,settings}_{light,dark}.png`、`internal/archtest/testdata/budget.txt`、`.github/workflows/ci.yml`）与文档同步提交。`golden_test.go` 用固定时钟 `2026-12-17 09:30 UTC` 与一段中文假对话（3 个步骤 + Markdown 回复），`ui.NewTester(a.view, 1120, 760)` 跑一帧；`settings` 用 `openSettingsOn(settingsModelTab)`。`YY_GOLDEN=1` 比对 4 张全部 PASS（0.5s），无门控时跳过；失败写同名 `*.got.png`。CI 新增 `golden` job：`if: github.event_name == 'workflow_dispatch'`，不参与 push/PR，失败用 `actions/upload-artifact@v4` 上传 `internal/app/testdata/golden/*.got.png`。因新增 102 行测试，`budget.txt` 的 `internal/app` 测试预算由 13020 上调到 13122 并在同次改动注释说明。`gofmt`/`go vet` 干净，`go test ./... -count=1` 除 `TestPanelTerminal` 一次高负载抖动（单跑 2.08s 通过）外全绿，`build.cmd` 重建 `yy.exe`。

### 7.5 W4 · 真机走查与发布验证（外部人工）

- **真机 GUI**：完成 `docs/handover.md` §3.1 B 的六场景（unsafe 放行、红线拒绝、`edit_file` + `/undo`、MCP 调用、SKILL.md 索引、重启续聊），并加第 7 项：`ssh_file` 对真实主机 `list`/`read`/`write` 各一次、拒绝弹窗一次（需先把主机加入 `known_hosts`）。结论补记 `docs/port-design.md` Phase 8 与 `docs/handover.md` §9。
- **发布**：推送 `v0.1.0` 标签 → 确认 `release.yml` 产出安装包/签名更新归档并发布（`CHANGELOG.md` 对应小节）；随后发 `v0.1.1` 在旧版本上点 `Check for updates`，验证下载、`Install and restart`、失败回滚；把验证日期与结果写入 `docs/port-design.md` Phase 8 与 `CHANGELOG.md`。

### 7.6 W5 · 观察后置（默认不做）

| 项 | 触发条件 | 若启动的最小范围 |
|---|---|---|
| 子 Agent 工具（P3-15） | `/plan` 只读模式在真实使用中不够 | 先只读 `delegate`：默认关、独立 transcript、仅 read/rg/web/now、独立 token/超时上限、结果摘要回传；不做可写全权限子 Agent |
| `mcpskills` 可选来源（P3-16） | 出现真实 MCP skill server 需求 | opt-in `skills.mcp_source=false`：用 `CommandTransport` 复用 `config.mcp_servers`，失败只跳过该来源；测试锁定「默认关且不影响现有 skills 加载」 |
| 拆包 `internal/app` Phase 4（P3-12） | W2 + W3 落地且出现实际维护痛点 | **Phase 1–3a 已完成**（`internal/ui/kit`、`internal/platform`、`internal/runtime`，见 `docs/handover.md`）；剩余 Phase 4 待做：每阶段独立提交、逐包验收，先 allowlist 再改依赖 |
| `port-design.md` 旧数字（P1-13 剩余） | 顺手时 | 只加顶部口径声明（当前口径以 roadmap §0.3/§7 与测试为准，正文为阶段记录）；只改仍以现在时误导操作的条目，不重写历史数字 |

## 8. 2026-12-17 审计报告交叉验证与修复批次（`docs/audit-report.md`）

- **交叉验证**：报告基于快照 `5319a8d`（W1 完成、W2/W3 之前）。逐条对照源码复核后，报告 §7 的修复清单与当前代码一致；其中三条 P0 与 N6 优先落地（独立提交、各自测试与 `archtest` 预算同次说明）：
  - **N1（`045dc55`）**：元数据路径白名单（worktree/snapshot/file-history）。
  - **N2（`8633d74`）**：文件层禁止写 `~/.yy` 敏感路径（`sandbox.CheckWrite` 全模式，解析 symlink/junction，放行 `workspace`/`worktrees`）；`CONFIG_TAMPER` 加固（`internal/policy/configwrite.go`：`cd ~/.yy` 后只写文件名、`WriteAllText` 等 .NET 写入、`curl -o`/`wget -O`/`-OutFile`、`mklink`/`ln -s`、`yy mcp add/remove`、`yy skill add/install/remove`）；hook 运行审计（`hooks.Runner.OnRun` → `internal/app/hookaudit.go`，记事件、结果、命令 sha256 前 16 位）。
  - **N3（`f166b04`）**：`SECRET_EXFIL` 纳入 `~/.yy` 下 `auth.json`/`config.json`/`hooks.json`/`approvals.json` 作为秘密源（下载写入归 `CONFIG_TAMPER`；本地读取放行）。
  - **N6（`e9e02f7`）**：删除运行中会话取消运行、结束时延迟删除（`deleted`/`finishDeleted`/`leaveDeletedChat`/`endTurnOf`），`running` 单点递减；`TestBackgroundTurnStopsTicker` 改闸门式假模型；新增 `deleterunning_test.go`。
- **测试稳定化与文档**：`docs/security.md` 修正过时的“未内置 SSH 终端标签”说明并更新 §7 测试清单；README/CHANGELOG/handover §10/记忆同步。
- **后续批次已全部落地（2026-12-17，每项独立提交与测试）**：
  - **N4（`8ad36e6`）**：审计日志改为 HMAC 哈希链（密钥 DPAPI 封装在 `%LOCALAPPDATA%\yy\audit.key`），外部锚点 `audit.anchor` + 跨进程锁 `audit.lock`；`Verify` 检出改写/删除/截断，窗口启动 Toast+通知、headless stderr 警告、导出前校验；新增 `internal/dpapi`、`internal/filelock`。
  - **N5（`551cbc5`）**：`yy mcp serve` 加固（`internal/mcp/safety.go`）：工作区必须是项目文件夹（非盘根/主目录或其上级）、会话只限记录在工作区内的聊天、每次调用写审计（参数摘要不含文件内容）、`yy_bash` 仅 `--allow-bash` 且仍拒绝红线；仅 stdio。
  - **N2/N3 补充（`7d6fa63`）**：新增 `internal/seal`（DPAPI 封装的 HMAC 密钥 `seal.key` 在 `~/.yy` 之外）；`config.json`/`hooks.json` 带 `.sig` 旁路签名，会话/快照/留底 `meta.json` 内嵌签名；未签名 `config.json` 按默认读取、未签名 `hooks.json` 不运行，安全页按命令 sha256 前 16 位确认（`internal/app/hooksettings.go`）；`auth.json` 改 DPAPI 封装（`internal/app/authfile.go`），旧明文首次读取自动加密。
  - **N7（`9f83393`）**：会话锁文件迁到 `%LOCALAPPDATA%\yy\locks`（按真实路径小写哈希命名），窗口只锁当前显示或运行中的聊天（后台/离开后释放，`yy -c` 可继续其他聊天）；`internal/app/sessionlock.go` 与 `internal/session/lock.go`。
  - **N8（`e7942ce`）**：文件写入经已校验句柄（`sandbox.OpenWrite`：`FILE_FLAG_OPEN_REPARSE_POINT` 打开并复核句柄最终路径）防止链接替换；新增 `internal/procjob`（Windows 挂起创建 + kill-on-close Job Object，其他系统独立进程组），`bash`/`git clone`/MCP stdio/技能脚本/`rg` 等子进程统一使用。
  - **N9（`ec58426`）**：SSH `identity_file` 解析链接后限于 `~/.ssh`；握手受 15 秒上限（无 ctx 截止也生效）；SSH 终端连接/打开 30 秒上限；SFTP `write` 先写同目录临时文件再改名覆盖（优先 `posix-rename`），目标为符号链接时拒绝；`~/.ssh/config` 解析抽到 `sshconfig.go`（含通配与 `!` 否定）。
  - **N10（`9687968`）**：语音转写独立 key（`auth.json` 的 `sttDpapi`，绝不给自定义端点发模型 key）；自定义端点必须 `https`（回环可 `http`），首次使用/地址变更须弹窗确认（`stt.confirmedURL`），每次发送写审计。
  - **N11（`baec172`）**：`/plan` 只读模式不挂 MCP server 与 skills provider（含 `run_skill_script`）；运行进行中拒绝切换（`plancmd.go`）。
  - **N12（`1e02d0a`）**：`/diff` 用每轮快照（`internal/snapshot/changes.go`，`meta.json` 记录 sha256）显示 `bash`/`ssh_file`/MCP 的工作区改动（Created/Updated/Deleted/undone，新→旧按轮），二进制文件只提示无法对比；编辑器切换聊天/新建聊天/关窗/退出前确认未保存修改（`docguard.go`），保存不再覆盖写盘期间的编辑；`ssh`/MCP 超长输出落 `outputs/`（20000 字符上限），每聊天 `outputs` 总量 32 MB 配额（删最旧）。
- **文档与验收**：`docs/security.md`、`README.md`、`CHANGELOG.md`、`docs/handover.md` §10/§11、`.ai-memory/*`、`.workbuddy/memory/2026-12-17.md` 全部同步；终态 `archtest` 预算 `internal/app 15552/14821`、`internal/snapshot 876/477`、`internal/tools 2685/2209` 等；全量 `go test ./... -count=1` 与 `-race`（clang）通过（见 handover §11）。
- **报告中 P2 #9–#13 的对应关系**：N8 写句柄/Job Object、N9 SSH 边界、N10 语音、N12 Diff/编辑器/outputs 已覆盖报告对应发现；其余“拆包 Phase 1–3 / 只读子 Agent / mcpskills”仍按 §7.6 观察后置。

## 9. 2026-12-17 computer-use：步骤 A 与 B

- **背景**：用户问「yy 是否具备 computer-use 能力」，确认现状只有右侧面板 WebView 的 DOM 级浏览器自动化（`browser_*`）、`bash`/`ssh`/MCP，缺截屏、工具结果图片进上下文、鼠标键盘窗口控制；定「先 A 后 B」。
- **步骤 A（已完成）**：`browser_screenshot`（`internal/app/browsershot.go`）把右侧页面 PNG 作为图片交给模型；工具结果图片通道（`internal/app/shots.go`）按 `CallID` 在 Provider 中间件追加 `RoleUser` 图片消息，只随该步发送、不进 transcript；MCP 图片结果同走该通道（`internal/mcp` 的 `Result.Images`）。
- **步骤 B（已完成）**：新增 `internal/desktop`（Windows 截屏/列窗口/聚焦/鼠标键盘）与 5 个 `desktop_*` 工具（仅 Windows 挂载，位置 `browser_*` 之后、`now` 之前；`/plan` 与 `/tools off` 不挂载）；`approval.externalTool` 含 `desktop_*`（`auto`/`network`/`always` 询问、`unsafe` 放行、不可记住）；`policy` 的桌面红线（`desktop_keyboard type` 文本按命令红线、`win+r`/`win+l`/`alt+f4` 硬拒）；`shortcuts.stop`（默认 `ctrl+alt+esc`）为第 4 个全局急停键，取消运行 ctx 时桌面工具循环立即中断；提示词/schema/flow/审批/红线测试按 `desktop.Supported()` 条件化（Windows 25 工具、schema 预算 9340；非 Windows 20 / 7848）；`internal/archtest` 预算新增 `internal/desktop 847 177` 并上调 app/approval/policy/prompt/tools（同次注释）。
- **文档**：README、`docs/security.md`、`docs/port-design.md` 口径与文末补充、`docs/handover.md` §19/§20、`CHANGELOG.md`、`.ai-memory/*`、`.workbuddy/memory/2026-12-17.md`。
- **后续可选**：真机验证桌面工具（审批弹窗、截图进上下文、鼠标键盘、急停键、`desktop_focus` 被系统拒绝时的提示）。

## 10. 2026-12-19 auto-pr 工作流（P0–P2，已启用）

- **目标**：把「一个 issue → 一个 worktree 分支 → 先写失败测试 → 真实验证 → 带证据开 PR → CI 看守 → 按路径风险合并 → retro 变自动检查」固化成仓库内的脚本与 skills：agent 可自跑低/中风险改动，高风险改动必须由人合并。
- **部件**：
  - `scripts/auto-pr/risk_tier.py`：按改动路径取最高风险级。low = `docs/`、`README.md`、`CHANGELOG.md` 等；high（必须人合）= `.github/`、`.agents/`、`scripts/auto-pr/`、`internal/{hooks,approval,policy,guard,sandbox,ossandbox,procjob,seal,dpapi,archtest}/`、`docs/registry.json`、`go.mod`/`go.sum`、`mygo.json`、`build.cmd`/`release.cmd` 等「裁判自身」路径；其余 medium。
  - `scripts/auto-pr/gh.py`：GitHub REST 封装（issue / PR / checks / 失败 job 日志 / merge）。token 只从 `~/.yy/github-token` 或环境变量读，错误信息脱敏；`pr merge` 自己复核风险级与 CI 状态，不依赖调用方记得规则。
  - `scripts/auto-pr/guard.py`：`pre_tool` 守卫，接在 yy 的 `internal/hooks` 新事件 `pre_tool` 上（环境变量 `YY_TOOL`/`YY_TOOL_ARGS`，由 `approval.Guard` 在工具执行前调用，与 bash 同一 OS 沙箱），拒绝读 token 文件、直接 push main、合并含 high 路径改动的分支（风险算不出也拒绝，fail closed）。
  - `scripts/auto-pr/check_pr.py` + CI 作业 `PR evidence (pull_request)`（`.github/workflows/ci.yml`）：校验 PR 正文不是空模板、有 `Closes #n`、风险段与改动文件一致、验收表逐行 `[x]` 且有证据、六条必填证据已勾选；high 风险 PR 还需作者之外的人批准（取不到评审即 fail closed）。
  - `.agents/skills/auto-pr{,-spec,-tdd,-verify,-pr,-retro}/SKILL.md`：六步流程（spec / tdd / verify / pr / retro 与总览）；`.github/pull_request_template.md`：PR 证据模板。
- **启用方式**：fine-grained PAT 写入 `~/.yy/github-token`（`icacls` 仅当前用户可读写）；`~/.yy/hooks.json` 配 `pre_tool` 并签名（设置 › 安全 › Hooks 核对哈希后 Confirm）；可选 `/schedule add every 30m ...` 定时扫 open issue。详见 `scripts/auto-pr/README.md`。
- **验收**：`python scripts/auto-pr/test_check_pr.py` 11 个用例通过；用 yy 的 `hooks.Runner` 在开启 OS 沙箱下实测守卫拒绝 `git push origin main`、放行普通命令与 `read_file`；首个真实 issue（#1，docs 改动）走完建 issue → 分支 → 证据 PR → `pr checks --wait`（含 `PR evidence` 作业）→ `pr merge --method squash`。
