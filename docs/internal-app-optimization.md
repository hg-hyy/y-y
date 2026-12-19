# internal/app 优化方案（yy）

- 对象：`C:\Users\Administrator\Desktop\yy\internal\app`
- 基线：HEAD `6080193`，`git status` 干净
- 现状：**50 个生产文件 / 12,391 行**（另 46 个测试文件全部 `package app`）；整仓 154 个 .go / 36,816 行【实测】
- 性质：重构方案，**不改业务行为**；每个阶段可独立回滚
- 证据分级：【实测】本机统计；【源码】读到的代码；【推断】按结构推演

---

## 0. 结论与目标

`internal/app` 的问题不是"写得差"，而是**一个包同时承担了五件事**：窗口与布局、聊天渲染、agent 装配、工具桥、平台集成。于是出现三个可量化的症状：

| 症状 | 现状 | 目标 |
|---|---|---|
| 单文件过大 | `view.go` 1,188、`agent.go` 1,024、`settings.go` 756、`sidebar.go` 725【实测】 | 单文件 ≤ 500 行（例外 ≤ 700 需注释） |
| 单包过大 | 12,391 生产行，50 个文件，105 个 `ui.NewSignal`【实测】 | `internal/app` ≤ 1,500 行（只做 composition root），单包 ≤ 6,000 |
| 边界靠人记 | UI/运行时/平台同包，"谁都能调谁"；`a.post` 有 39 处、`go func` 12 处、`a.cancel` 单槽【实测】 | 依赖方向编译期强制；主线程写入口唯一；每个会话独立取消 |

**判断**：应该拆，但不是"为了好看"，而是因为当前结构已经在制造真实缺陷——`post` 在窗口未就绪时**静默丢弃**（`chat.go:419-425`）、`done()` 在"切到别的会话"时**提前 return**，跳过 `busy=false / running-- / ticking=false / cancel=nil`（`chat.go:478-488`）、`a.cancel` 全局单槽在切会话时被交换（`conversations.go:82,104`）。这三处都是"状态散落在一个大结构体上"的直接后果。

---

## 1. 现状基线

### 1.1 文件规模（生产，前 20）

| 文件 | 行 | 主要职责 |
|---|---:|---|
| `view.go` | 1,188 | 窗口骨架、布局、聊天流、composer、上下文面板、`app` 结构体（105 个 Signal） |
| `agent.go` | 1,024 | agent 装配、18 个工具 schema、审批桥、`runCore`、快照/压缩调用、工具名可读化 |
| `settings.go` + `generalsettings.go` | 789 | 设置四页（通用/模型/安全/用量）；通用页含外观、语言、快捷键、更新 |
| `sidebar.go` | 725 | 会话/项目侧栏、审批弹窗、模型菜单 |
| `chat.go` | 630 | 发送、停止、`post`、`done`、排队、滚动跟随 |
| `browsertools.go` | 561 | 5 个 browser_* 工具（驱动面板 WebView） |
| `sessions.go` | 529 | 会话列表、hydrate、`/resume`、`/undo` |
| `commands.go` | 517 | 21 条斜杠命令（含 `/diff`、`/doctor`、`/export`） |
| `config.go` | 476 | 配置读写、默认值、`auth.json` 迁移 |
| `terminal.go` | 336 | ConPTY 终端、多标签、字体探测 |
| `projects.go` | 335 | 项目管理与信任 |
| `contextmeter.go` | 320 | 上下文用量看板与浮层 |
| `conversations.go` | 319 | 会话切换、busy、队列、删除/分叉 |
| `headless.go` | 308 | `-p/--json/-c` 无头模式 |
| 其余 36 个文件 | ≤283 | tools/websearch/browser/askuser/context/skills_provider/llm/update/… |

### 1.2 依赖与耦合

- **出边**（`internal/app` → 其它 internal 包，按 import 次数）：`approval` 19、`tools` 15、`transcript` 13、`applog` 13、`mcp` 10、`session` 9、`yyhome` 6、`sandbox` 6、`compact` 4、`prompt` 4、`snapshot` 3、`hooks` 2、`policy` 1、`skills` 1、`models` 1【实测】。
- **入边**：其它 internal 包**没有一个** import `internal/app`（无环，拆包天然安全）【实测】。
- **包内类型** 50 个；`app` 结构体字段集中在 `view.go:28-224`（58 个非 Signal 字段 + 105 个 Signal）【源码】。
- **测试**：46 个 `_test.go` 全部 `package app`，即测试直接捅内部字段；拆包会强制改为"公开入口 + 行为断言"——这正是重构的最大成本，也是最大收益。

### 1.3 线程模型现状

```
后台 goroutine（每轮一个）
   └─ Provider 流 → sink.text/step → a.post(fn) ×39
                                   └─ c.Post(fn)：c 为 nil 时直接 return（静默丢）
主线程（MyGo 事件循环）
   └─ Signal.Set/Update → 视图重建
```

- 没有 `win.Update`，统一 `Context.Post`（正确）【源码】。
- 但 `post` 无缓冲、无队列、无"窗口未就绪"处理（`chat.go:419-425`）。
- `doceditor.go:57-73` 在 `ui.Effect` 内写 `docText/docDirty`（用 `ui.Untrack` 包了写，但 MyGo 明确"Untrack 不改变写归属"）【源码 + `mygo:internal/reactive/reactive.go:244-255`】。

### 1.4 状态现状

- 105 个 Signal 平铺在 `app` 上：左侧栏宽度、面板宽、每个设置项、每个表单、每个弹窗开关、语言、主题……【实测】
- 派生量用 `ui.Memo`（`view.go:207,319`）。
- 会话级状态却在另一个结构里：`conversation{id, sid, proj, pinned, title, turns, store, hydrated, busy, cancel, queue}`（`conversations.go:17-37`）。
- 结果是"同一个语义两处存"：`busy` 既是 `a.busy` 又是 `c.busy`；取消既是 `a.cancel` 又是 `c.cancel`，靠 `conversations.go:82,104` 手工同步。

---

## 2. 问题清单（按"是否已在制造缺陷"排序）

| 级别 | 问题 | 证据 | 影响 |
|---|---|---|---|
| **P0** | `done()` 提前 return 跳过收尾（已修：收尾进 `defer`） | `chat.go:478-488` | 后台会话结束后 `ticking` 仍为 true（250ms 定时器持续重绘）、`running` 不复位、`cancel` 不释放 |
| **P0** | `post` 静默丢弃（已修：有界 backlog + 丢弃计数） | `chat.go:419-425` | 窗口未就绪/已销毁时，流式片段与状态更新永久丢失，且无日志 |
| **P0** | 单 `a.cancel` 槽（已修：按会话 `cancels` map + `TestStopTargetsOwnConversation`） | `chat.go:173`、`conversations.go:82,104` | 两会话并行时"停止"取决于最后一次切换，可能停错会话 |
| **P1** | UI 与 agent 运行时同包 | `agent.go` 直接 `a.post`、`a.ask`、`a.reportArtifact` | 无法单独测试运行时；任何运行时改动都可能碰 UI 状态 |
| **P1** | `app` 结构体 163 字段（58 + 105 Signal） | `view.go:28-224` | 新增一个功能平均要动 3 处共享结构，冲突率高 |
| **P1** | 46 个测试全部 `package app` | `*_test.go` | 只能断言内部字段，无法锁定包边界；拆包成本随时间上升 |
| **P2** | `ui.Effect` 内写信号 | `doceditor.go:57-73` | dev/Tester 模式报 `WriteInOwnedScope`；并发下有重入风险 |
| **P2** | 492 处 `tr(en, zh)` 硬编码对 | `i18n.go:39-44` + 全包 | 加第三种语言需改 492 处；文案被测试锁定 |
| **P2** | `visibleSteps` 死代码 | `chat.go:581-584` | 噪音 |
| **P2** | agent 与 panel 双向引用 | `agent.go` ↔ `browser.go`/`browsertools.go` | 面板生命周期与工具调用耦合，headless 下 browser_* 只能报错 |

---

## 3. 目标架构

### 3.1 包结构与依赖方向

```
                       ┌──────────────────────────┐
                       │        internal/app      │  composition root
                       │  Main / entry / wiring   │  ≤1,500 行
                       └───────┬──────────┬───────┘
              ┌────────────────┘          └────────────────┐
              ▼                                            ▼
   ┌────────────────────┐                       ┌─────────────────────┐
   │   internal/runtime │                       │    internal/ui/*    │
   │  装配/工具/审批桥/  │  ← 只依赖接口 ────────  │  shell/chatside/    │
   │  runCore / sink    │                       │  transcript/panel/  │
   └─────┬──────┬───────┘                       │  settings/kit       │
         │      │                               └──────┬──────────────┘
         ▼      ▼                                      ▼
  internal/{tools,approval,policy,          internal/{session,transcript,
  sandbox,mcp,skills,hooks,compact,          snapshot,yyhome,applog,models}
  prompt,models}
```

**允许的依赖**（编译期用 `go list` 断言）：

| 包 | 可以 import | 禁止 import |
|---|---|---|
| `internal/app` | 全部（唯一允许"全知"的地方） | — |
| `internal/runtime` | tools/approval/policy/sandbox/mcp/skills/hooks/compact/prompt/transcript/session | `ui/*`、`internal/app` |
| `internal/ui/*` | `ui/kit`、`internal/session`、`internal/transcript`（只读投影） | `internal/tools`、`internal/runtime`、`internal/app` |
| `internal/platform` | yyhome/applog/models | `ui/*`、`runtime` |
| `internal/ui/kit` | 仅 MyGo + applog | 其它 internal 包 |

### 3.2 包职责与拆分映射

| 目标包 | 承接文件 | 预估行数 | 职责 |
|---|---|---:|---|
| `internal/app` | `entry.go`、`config.go`、`version.go`、`state.go`（窗口状态）、`update.go`（装配） | ~1,300 | 进程分流、配置、窗口创建、把 runtime 与 ui 接起来 |
| `internal/platform` | `headless*.go`、`native_*.go`、`globalshortcuts.go`、`notify.go`、`tray.go`、`buttons.go`、`dib.go` | ~1,100 | 与 OS 打交道的一切；不含业务 |
| `internal/ui/kit` | `icons.go`、`logo.go`、`i18n.go`、`askuser.go`、`theme.go` | ~700 | 通用小组件、图标、主题 token、i18n、通用弹窗 |
| `internal/ui/shell` | `view.go`（骨架/布局/composer 之外的部分）、`panel.go` | ~900 | 三栏布局、Split、标题栏、拖窗、面板切换 |
| `internal/ui/chatside` | `sidebar.go`、`sessions.go`、`projects.go`、`conversations.go`、`queue.go`、`slash.go`、`commands.go` | ~2,400 | 侧栏、会话列表、项目、队列、斜杠命令 |
| `internal/ui/transcript` | `chat.go`、`artifacts.go`、`contextmeter.go`、`edit.go`、`view.go` 的 turn/composer 部分 | ~1,900 | 消息流、步骤行、产物卡、上下文条、停止/重发 |
| `internal/ui/panel` | `browser.go`、`explorer.go`、`doceditor.go`、`terminal.go` | ~1,000 | 右侧四页；对 runtime 只暴露 `Page` 接口 |
| `internal/ui/settings` | `settings.go`、`generalsettings.go`、`approvallog.go`（展示部分） | ~1,000 | 四页设置与用量（通用页含外观/语言/快捷键/更新） |
| `internal/runtime` | `agent.go`、`agents.go`、`tools.go`、`context.go`、`trust.go`、`llm.go`、`websearch.go`、`mcptools.go`、`skills_provider.go`、`installtools.go`、`browsertools.go` | ~3,400 | agent 装配、工具集、审批桥、runCore、browser 工具（经 Page 接口） |

> 校验：上表合计 ≈13,100 行，与现状 12,391 行相差 ~700，差额是跨包后新增的接口声明与文档注释——符合"拆包不消灭代码，只增加契约"的预期【推断】。

### 3.3 三个共享契约（拆包的前提）

```go
// internal/ui/kit/poster.go —— 主线程唯一的写入口
type Poster interface {
    Post(func())          // 永不丢：窗口未就绪时入队，就绪后按序 flush
    Ready() bool
    Invalidate()
}

// internal/runtime/sink.go —— 运行时 → UI 的唯一出口
type Sink interface {
    Text(full string)                  // 流式全文
    ResetText()
    Step(id, name, args string)
    EndStep(id, result string)
    Artifact(tool, path, content string)
    Note(text string)
}

// internal/ui/panel/page.go —— 运行时 → 面板的唯一入口
type Page interface {
    Open(url string) error
    Snapshot(maxChars int) (string, error)
    Click(ref int, selector string) error
    Type(text string, ref int, selector string, submit bool) error
    Eval(script string) (string, error)
}
```

**headless 的收益**：`runtime` 只依赖 `Sink`/`Page`/`Approver` 三个接口，无窗口时传 null 实现即可——现在 `browser_*` 在 headless 只能"报错"（`browsertools.go:19`），拆完可以换成"明确不支持"或"接远程浏览器"。

---

## 4. 迁移路线（六阶段，每阶段一个 commit 批次）

原则：**只搬不改行为**；每个阶段独立 `gofmt/vet/test/-race` 全绿；跨包移动用 `git mv` + 包名替换，禁止同 commit 混功能改动。

### Phase 0 — 基线冻结（不改代码）

- 记录并写进 CI：文件行数、包行数、导出符号数、`go list -deps` 依赖边、构建耗时（当前 30.8s 冷构建）【实测】。
- 新增 `internal/archtest/arch_test.go`：断言"文件 ≤500 行""包 ≤6,000 行"（超标清单先设为 allowlist，后续逐项清空）。
- 验收：`go test ./internal/archtest` 通过；CI 增加该门禁。

### Phase 1 — 抽 `ui/kit`（叶子，零风险）✅ 已落地

- 已迁 `icons.go`（`kit.Icon` + 34 个导出图标）、`dib.go`（`kit.DIBEntry`）、`i18n.go`（`kit.SetLanguage`/`Language`/`IsChinese`/`T`）、`theme.go`（`kit.BgWindow`…`kit.FgDanger`、`kit.LightTheme`/`DarkTheme`）；`logo.go`、`askuser.go` 依赖 `*app` 与窗口状态，留待 Phase 4。
- 交互方式：`app` 侧保留 `tr`/`isChinese`/`setInterfaceLanguage`/`bg*`/`fg*` 薄别名，调用点直接改为 `kit.*`（图标、主题构造函数）；`app/i18n.go` 保留审批/沙箱名称翻译。
- 门禁：`archtest` 新增 `internal/ui/kit` 只允许 stdlib + `github.com/egoist/mygo` 的依赖断言；`budget.txt` 新增 `internal/ui/kit 206 0`，`internal/app` 下调到 `23659 22883`。
- 验收：`go build ./...`、`go vet`、`internal/archtest`、`TestResearch|TestIcon|TestTheme|TestLanguage` 全绿。

### Phase 2 — 抽 `internal/platform` ✅ 已落地

- 新包 `internal/platform`（720 行生产 / 69 行测试）：`window.go`（`WindowStateStore`、`WindowConfig`、`Normalize`、`ClampWidth`、`PanelTabNames`/`PanelTabIndex`、`TabWeb…TabDiff` 与宽度常量）、`notify.go`（`Notice`、`Notice*` 种类、`ShowNotification`、`Deliver`、`TruncateNotice`）、`shortcuts.go`（`GlobalShortcut`、`ShortcutIssue`、`ShortcutIssueText`、`PrettyAccelerator`、`WindowShouldHide`）、`tray.go`（嵌入 `resources/tray.png`，`TrayIcon`/`StaysInTray`）、`headless.go`（`HeadlessUsage`、`HeadlessOpts`、`ParseHeadless`、`HeadlessEmitter`）、`native_*.go`（内嵌 `ghostty-vt.dll`，`PrepareNativeTerminal`/`NativeLibraryPath`）、`stdio_*.go`（`EnsureHeadlessStdio`）、`buttons.go`（`SyncWindowButtons`）、`hooks.go`（`Hooks{BeforeQuit, WillQuit, QuitCanceled}` + `InstallQuitHooks`）。
- `internal/app` 侧保留类型别名与薄包装（`windowConfig`/`windowStateStore`/`notice`/`headlessOpts`/`globalShortcut`/`shortcutIssue`、`truncateNotice`/`parseHeadless`/`staysInTray` 等），测试与调用点基本不改；`setUpQuit` 改走 `platform.InstallQuitHooks`。`internal/app` 生产行 23659 → 23152。
- 门禁：`archtest` 新增 `internal/platform` 依赖断言（只允许 stdlib、`github.com/egoist/mygo` 根、`yyhome`、`applog`、`approval`、`transcript`，禁止 app/ui/runtime/tools）；`budget.txt` 新增 `internal/platform 720 69`、下调 `internal/app 23152 22815`、上调 `internal/archtest 4 655`。
- 验收：`go build ./...`、`go vet`、`internal/platform` 测试、`internal/app` 相关测试（窗口状态/通知/快捷键/托盘/headless/终端/版本/图标）、`internal/archtest` 全绿。

### Phase 3 — 抽 `internal/runtime`（收益最大、风险最高）

**Phase 3a（已完成）：runtime 内核**

- 已迁入 `internal/runtime`（614 行生产 / 91 行测试）：`outcome.go`（`TurnOutcome`、`ClassifyTurn` 与三条 harness note）、`describe.go`（`OneLineText`、`BrowserTargetText`）、`tools.go`（`FormatNumber`、`NowText`、`Eval` 计算器、`BrowserAddress`、`NormalizeURL`、`FetchText`、`HTMLText`）、`search.go`（`WebSearch`、`ParseSearchResults`、`CleanSearchURL` 等）。`app` 侧保留同名薄包装，调用点与测试不改。
- 门禁：`archtest` 新增第 2d 条：`yy/internal/runtime` 不得 import `app`、`ui*`、`platform`、`tools`；`budget.txt` 新增 `internal/runtime 614 91`、下调 `internal/app 22629 22815`、上调 `internal/archtest 4 673`。
- 验收：`go build ./...`、`go vet`、`go test ./internal/runtime -count=1`、`go test ./internal/app -run 'TestClassifyTurn|TestNowText|TestCleanSearchURL|TestEval|TestBrowser|TestSearch|TestDescribe|TestHTML' -count=1`、`go test ./internal/archtest -count=1` 全绿。

**Phase 3b（已完成）：agent/runCore 迁移**

- 已迁入 `internal/runtime`（2183 行生产 / 91 行测试，Phase 3a 的 614 行在内）：
  - `core.go`：`Core`（runCore 全流程：会话准备、工作区/沙箱、hooks、快照、自动压缩、审批桥、side-effect ledger、限额与成本上限、流式 `Sink`、溢出重试、编辑回滚重试、length 续写、停止/空回复/成本超限收尾）与 `Sink`/`TurnLimits`/`Approver` 契约；
  - `browser.go` + `browser_script.go`：browser 工具逻辑与页面脚本/结果格式化，窗口侧经 `Page` 接口（`Browser{Page, Show}`）；
  - `mcp.go`：MCP 工具组/网关（`MCPGroup`、`GatewayTool`、`MCPGroups`、结果截断）与唯一 context key（`WithShotCallID`/`ShotCallID`）；
  - `skills.go`、`install.go`、`llm.go`：skills provider 选项、`skill_install`/`mcp_add` 流程、摘要/分类/纯文本请求辅助。
- `app` 侧只留薄适配：`runCore` 组装 `runtime.Core`（回调映射 `a.*`），`browsertools.go` 用 `mygoPage` 实现 `runtime.Page` 并组装 `runtime.Browser`，`shots.go`/`limits.go`/`requesttools.go` 委托或导出 runtime 需要的字段与方法（`SetCostCap`、`ObserveUsage`、`CostExceeded`、`CostSpent`）。`internal/app` 生产行 22683 → 21712，`agent.go` 1221 → 1030，`browsertools.go` 561 → 154（已移出 allowlist）。
- 同步修 P0：`done()` 的收尾放进 `defer`（panic 也不会留下 busy/计数）；取消从单槽 `a.cancel` 改为按会话的 `a.cancels map[int]context.CancelFunc`（`setCancel`/`clearCancel`/`cancelRun`），`stop()` 只取消 `a.cur` 的会话；补 `TestStopTargetsOwnConversation`（两会话并行时 `stop()` 不影响后台会话）。
- 门禁：`archtest` 2d 放宽为允许 `yy/internal/runtime` 使用 `yy/internal/tools`（`tools` 在 runtime 之下、不反向依赖 runtime/app；runtime 需要其输入类型与截断辅助），仍禁 `app`/`ui*`/`platform`；`budget.txt` 更新 `internal/runtime 2183 91`、`internal/app 21712 23171`、`internal/archtest 312 843`。
- 验收：`go build ./...`、`GOOS=linux go build ./...`、`go vet`、`gofmt -l .`、`go test ./internal/runtime ./internal/archtest -count=1`、`go test ./internal/app -count=1` 全绿。

### Phase 4 — 抽 UI 四包

- 顺序：`transcript` → `chatside` → `panel` → `settings`。
- 视图函数签名从 `func (a *app) xxx()` 改为 `func (s *State) xxx(c *ui.Context)`；`State` 由 `app` 注入，避免包级单例。
- 每迁一个包，把对应测试从 `package app` 改为 `package <新包>`（允许 `export_test.go` 暴露必要内部）。
- 验收：`ui.NewTester` 的截图基线（Phase 0 采集）逐像素一致（阈值 0）；不一致即视为行为变化，回滚。

### Phase 5 — `app` 收敛为 composition root

- 只剩 `Main`、`entry` 分流、`config`、窗口创建、`runtime`↔`ui` 接线。
- 目标 ≤1,500 行；`app` 结构体只剩 20~25 个字段（cfg、win、c、runtime、各屏 State 指针）。
- 验收：`internal/app` 无 `ui.Split`/`markdown`/`terminal` 等视图调用；只有装配代码。

### Phase 6 — 状态与 i18n 收尾

- 105 个 Signal 分组进五个 `State`（shell/chatside/transcript/panel/settings），每组 ≤12 个。
- `busy`/`cancel` 只保留会话级一份；`a.busy` 删除。
- `tr()` 收敛为 `kit.Messages` 表 + 生成器（或迁 MyGo i18n catalog）；先把 492 处调用改为 `kit.T(key)`，再逐条填表。
- 验收：`grep -c "tr("` ≤ 20（仅保留包装器）；`grep -c "ui.NewSignal"` ≤ 60。

---

## 5. 量化门禁

| 指标 | 当前 | 门禁 | 检查方式 |
|---|---:|---:|---|
| `internal/app` 生产行 | 12,391 | ≤1,500（Phase 5 后） | 脚本：按文件求和 |
| 最大文件行数 | 1,188 | ≤500（Phase 4 后），硬上限 700 | `archtest` |
| 单包生产行 | 12,391 | ≤6,000 | `archtest` |
| 包依赖环 | 0 | 0 | `go list -deps` + 断言表 |
| `ui.NewSignal` 数 | 105 | ≤60 | `grep -c` |
| `a.post(` 数 | 39 | ≤5（仅 `kit.Poster` 实现） | `grep -c` |
| `tr(` 数 | 492 | ≤20 | `grep -c` |
| 测试 | 74 文件 / 347 函数 | 全绿 + `-race` 全绿 | `go test ./...`、`go test -race ./internal/...` |
| 构建 | 30.8s（冷，含 toolchain） | 增量构建 ≤15s | CI 计时 |
| 流式帧耗时 | 未测 | p95 ≤16ms（200 轮会话） | 需先加基准 |

**流程门禁**：每个 Phase 一个 PR；PR 描述必须贴三组数字（行数变化、依赖边变化、测试通过数）；`gofmt -l` 为空。

---

## 6. 风险与回滚

| 风险 | 概率 | 影响 | 缓解 |
|---|---|---|---|
| MyGo 的即时模式要求"视图函数在包内共享 `*app`"，跨包后签名膨胀 | 高 | Phase 4 工期拉长 | 先做 Phase 1/3（叶子与运行时），UI 拆分放最后；`State` 用组合而非继承 |
| 46 个测试从 `package app` 迁出时大量失败 | 高 | 阻塞 Phase 4 | 先加 `export_test.go` 暴露最小面；`phaseN_flow_test` 保留在 app 作为集成测试 |
| 拆包引入行为变化（尤其滚动/焦点） | 中 | UI 回归 | Phase 0 采集 `ui.Tester` 截图基线，逐像素比对 |
| 运行时与 UI 的接口设计过度抽象 | 中 | 维护成本 | 只定 3 个接口（Poster/Sink/Page），不引入事件总线 |
| 单 `a.cancel` 改 map 时漏改调用点 | 中 | 停止错会话 | 编译期强制：删字段后所有引用报错；已补 `TestStopTargetsOwnConversation`（cancels_test.go） |

**回滚**：每 Phase 独立 commit，`git revert <commit>` 即可；跨包移动不涉及数据格式，回滚无需迁移。

---

## 7. 需要先决策的三点

**A. `kit.Poster` 的"不丢"语义**
A1 有界队列（如 256 帧）+ 满则合并（只保留最后一帧文本）——推荐，保证流式不丢最近状态；
A2 无界队列（窗口未就绪时全部缓存）——简单但可能积压；
A3 保持现状（丢弃 + 记日志）——最小改动，但流式仍可能缺段。

**B. `runtime` 与 UI 的通信用接口回调还是 channel**
B1 接口回调（`Sink`/`Approver`）——同进程、无缓冲开销、易测；
B2 channel + 单独 pump goroutine——解耦更强，但多一层调度与关闭语义。

**C. i18n 是否本轮就重写**
C1 只做包装（`kit.T(key)`）+ 保留中英双串，492 处改调用点——成本中，收益是加语种只改表；
C2 直接迁 MyGo 的 `i18n` catalog + 生成器——一步到位，但要动 46 个测试里被锁定的文案；
C3 本轮不动，只在 roadmap 记一笔。

**推荐组合：A1 + B1 + C1**——三步都能在一个 Phase 内独立验证，不阻塞主线拆包。

要我先落地哪个？
1. 按推荐组合出 Phase 0 的 `archtest` 与依赖断言脚本（可直接进 CI）
2. 先拆 Phase 3（runtime），给 `Sink`/`Page`/`Approver` 三个接口的完整签名与迁移清单
3. 先做 A1 的 `Poster` 实现并修 `done()`/`cancel` 两个 P0 缺陷（小步、可立即验证）
4. 只把本方案追加到 `outputs/yy-agetn.md` 作为附录

---

## 8. 未验证项

1. **未实测重构后的构建时间/帧耗时**：门禁里的 15s/16ms 是目标值，当前只有冷构建 30.8s 的实测。
2. **未验证 MyGo `ui` 能否在多个包间安全共享**：`ui.Context` 是否绑定"创建它的包"，需用 Phase 1 做一次最小试验。
3. **未核 46 个测试对内部字段的依赖程度**：只统计了文件与函数数，未逐个评估迁移成本。
4. **`ui.Effect` 内写信号是否已被 MyGo 新版允许**：`doceditor.go` 用了 `ui.Untrack` 包裹，需对照 `mygo@v1.0.0-beta.13` 的 `reactive` 实现确认。
5. **包行数预算 6,000 是经验值**，非实测最优；应在 Phase 2 后按编译时间与冲突率回调。