# agent-desktop 调研与 yy 缺口分析（2026-12-19）

> 对象：`D:\github\agent-desktop`（vercel-labs/agent-desktop，`v1.4.1`，commit `5cea3a7d4`，Apache-2.0）与 `yy`（HEAD `280c750`）。
> 口径：`【实测】`本机命令/统计；`【源码】`读过实现并给行号；`【文档】`来自仓库 README/CONCEPTS/skills；`【未验证】`未在本机跑通的推断。
> 一句话：**yy 不是没有 desktop 能力——已有 9 个 Windows 工具；真正的差距在“可靠性语义”和“跨平台/能力面”，不在“能不能点”。**

---

## 0. 结论

1. **yy 已有可用的 Windows computer-use 底座**：`internal/desktop` 走 COM UI Automation + `SendInput`，对外 9 个工具（screenshot / windows / focus / mouse / keyboard / uia / window / clipboard / procs），带审批、红线与审计。【源码】
2. **agent-desktop 的价值不在“多 50 个命令”，而在四件 yy 没有的东西**：快照限定的 ref 身份与结构化失败（`STALE_REF`/`AMBIGUOUS_TARGET`）、动作前可执行性判定（actionability battery + 遮挡检测 + auto-wait）、**投递语义**（delivered / verified / retry safe）、以及 secure field 的读侧/写侧脱敏。【文档 + 源码】
3. **跨平台与协调层是第二梯队差距**：macOS AX / Linux AT-SPI、session / trace / replay / cursor overlay / 交互租约 / sandbox provider。Rust 规模约 **42 万行**（core 110k、windows 73k、macos 59k、linux 146k、ffi 14k、CLI 18k），**不建议 Go 重写**。【实测】
4. **推荐路线**：先以 **MCP 接入（零代码）+ 只读模式**补能力面；同时在 yy 原生工具上按 P1 补“语义层”（ref 快照限定、typed error、secure field、actionability、delivery）。包装 CLI 或 cgo FFI 作为后续性能/延迟选项，自研跨平台适配器放最后。

---

## 1. agent-desktop 拆解

### 1.1 定位与形态

| 维度 | 事实 |
|---|---|
| 定位 | “Computer use for AI agents … through the OS accessibility tree”，**不含模型**，observe–act 循环在调用方 |
| 产物 | CLI + C 库（cdylib，带 committed header）+ MCP server（`agent-desktop mcp`）+ 内置 skills |
| 平台 | macOS（AX API）、Windows（UI Automation）、Linux（AT-SPI / X11 / Wayland / XWayland） |
| 命令面 | **61 个命令名，57 个可执行**；`key-down/up`、`mouse-down/up` 因缺 daemon 拒绝运行 |
| 分发 | npm `agent-desktop`、Homebrew、GitHub Releases 原生包 |
| 许可 | Apache-2.0（与 yy 集成无授权障碍） |
| 成熟度 | `v1.4.1`（2026-12-09）、PR 编号已到 **#966**、`tests/` 391 个文件、golden fixtures + E2E + benchmarks |

### 1.2 架构

```
apps/           文档站
crates/core/    PlatformAdapter trait、共享类型、命令实现（110,522 行 Rust）
crates/macos/   AX API（59,373）
crates/windows/ UI Automation（73,183）
crates/linux/   AT-SPI / X11 / Wayland（146,135）
crates/ffi/     cdylib + C header（13,988）
src/            CLI：cli/ dispatch/ batch/ command_policy/ mcp/（17,778）
skills/         编译进二进制的 agent 指南（desktop / platform / ffi / linux / macos / windows）
```

硬规则（`AGENTS.md`）：核心定义 `PlatformAdapter`，平台 crate 实现，禁止 app-specific 分支；`scripts/check_architecture.py` 强制依赖方向。【源码】

### 1.3 命令面（README 分组）

| 组 | 命令 |
|---|---|
| 观察 | `snapshot`、`find`、`get`、`is`、`screenshot`、`list-surfaces` |
| 按 ref 动作 | `click`、`double-click`、`triple-click`、`right-click`、`type`、`set-value`、`clear`、`focus`、`select`、`toggle`、`check`、`uncheck`、`expand`、`collapse`、`scroll`、`scroll-to` |
| 键鼠 | `press`、`hover`、`drag`、`mouse-move`、`mouse-click`、`mouse-wheel`、`key-down/up`、`mouse-down/up` |
| 应用/窗口 | `launch`、`close-app`、`list-apps`、`list-windows`、`list-displays`、`focus-window`、`resize-window`、`move-window`、`minimize`、`maximize`、`restore`、`open-system-surface` |
| 通知 | `list-notifications`、`dismiss-notification`、`dismiss-all-notifications`、`notification-action` |
| 剪贴板 | `clipboard-get`、`clipboard-set`、`clipboard-clear` |
| 等待 | `wait`（元素/窗口/文本/通知/菜单） |
| 会话/其他 | `session`、`trace`、`cursor-overlay`、`sandbox` |

### 1.4 真正值得借鉴的“可靠性语义”（CONCEPTS.md）

| 概念 | 解决什么 | yy 现状 |
|---|---|---|
| Snapshot ID + 限定 ref | ref 只在产生它的快照命名空间里有效（`@s8f3k2p9:e8`），跨会话不可用 | ❌ ref 是进程级 `u1/u2`，`snapshot` 直接清空全表 |
| Stale / Ambiguous | 0 个匹配 `STALE_REF`，≥2 个 `AMBIGUOUS_TARGET`；捕获时不唯一则先拒 | ❌ 只报 “no longer on its window” |
| Identity sandwich | 身份只用稳定字段（role+name+automation id+序号），值/边界永不作为身份 | 🟡 用 sig+ordinal，但无“捕获时不唯一”检查 |
| Actionability battery | 派发前检查 visible/stable/enabled/supported/policy/editable/receives events | ❌ 无预检 |
| Occlusion gate | 三点探测：直达 / 被谁遮挡 / 未知；未知时 fail-open | ❌ 坐标点击可能打到遮挡物 |
| Auto-wait | 默认 5 s 有界轮询（`type` 每字符 +30 ms），瞬时检查轮询、终态检查立即失败 | 🟡 只有 `wait_for` 单点，无动作前等待 |
| Delivery semantics | 区分“没投递（可安全重试）/可能已投递（不可重试）/已投递未验证” | ❌ 失败只有 error 文本 |
| Mutation classifier | 写失败按“是否已投递”分类，避免重复派发 | ❌ |
| Secure field | 密码框读侧不返回值、写侧不回显 | ❓ 需实测（`get_value` 可能直读） |
| Interaction lease | 全机输入互斥，避免两个调用方交错注入 | ❌ |
| Headless / headed | 默认语义操作（不抢焦点、不动光标）；物理输入需显式 `--headed` | ❌ click/type 一律物理输入 |
| Session / Trace / Replay | 状态根 `~/.agent-desktop`、快照持久化、trace 时间线、可回放 | ❌ |
| Cursor overlay | 只做展示的“手指光标”，多 agent 各有光标 | ❌ |
| Partial observation / drill-down | 预算耗尽返回部分树并标 complete；支持从 ref 下钻 | ❌ 300 元素/深度截断，无完整度标记 |

### 1.5 安全模型

| 机制 | 说明 |
|---|---|
| `--read-only` MCP | 只暴露不能改变状态的命令；只读调用强制 strict headless |
| Protected process | 系统关键进程不可操作/结束 |
| Interaction policy | headless 语义优先；物理输入需显式授权，且逐动作声明焦点/光标前置条件 |
| Secure field | 读侧脱敏 + 写侧不回显 |
| Trace 脱敏 | credential 形状的键在 trace 中脱敏 |
| Sandbox provider | provider 创建“另一张桌面”，命令在隔离桌面执行（`sandbox exec`） |

---

## 2. yy 现状（源码/实测）

### 2.1 工具面

`docs/generated/facts.md`：**43 个原生工具**，其中桌面相关 9 个，浏览器相关 5 个。【实测】

| yy 工具 | 实现 | 覆盖 |
|---|---|---|
| `desktop_screenshot` | 整屏 PNG，进 shot store 作为图像给模型 | 整屏 |
| `desktop_windows` | 枚举顶层窗口（id/title/class/bounds/focused/minimized） | 窗口列表 |
| `desktop_focus` | `SetForegroundWindow` 类调用 | 前台 |
| `desktop_mouse` | `SendInput`：move/click(1-3)/scroll | 物理坐标 |
| `desktop_keyboard` | `SendInput`：type / chord（含 ctrl/alt/win） | 物理键 |
| `desktop_uia` | COM UIA：`snapshot/find/wait_for/invoke/set_value/get_value` | 语义读写（仅 Invoke + Value 两个 Pattern） |
| `desktop_window` | `monitors/move/resize/close/minimize/maximize/restore` | 窗口控制 |
| `desktop_clipboard` | 读/写/清空剪贴板文本 | 剪贴板 |
| `desktop_procs` | 进程列表 / 结束进程（PID ≤4 禁杀） | 进程 |

### 2.2 实现细节与边界

- **Windows-only**：`desktop.Supported()` 在其它平台返回 `ErrUnsupported`（`internal/desktop/desktop.go:21-22`、`desktop_other.go`）。
- **UIA 扫描受限**：snapshot 最多 300 个节点、`wait_for` 最多 20 个、深度 8 或调用方传入（`desktop_windows_uia.go:159`、`270-300`）。
- **ref 身份**：进程级 `map[string]uiaRef`，格式 `u1`、`u2`…；`snapshot` 会重置整表；解析时重扫窗口按 `(sig, ordinal)` 找回，失败只有一句话错误（`desktop_windows_uia.go:92-107`、`315-330`）。
- **动作面**：UIA 只实现 `Invoke`（10000）和 `Value`（10002）两个 Pattern；没有 Toggle/Select/Expand/Scroll/RangeValue。
- **输入面**：鼠标键盘是物理 `SendInput`，会抢焦点、移动真实光标；没有 headless 语义点击。
- **已有治理**：所有 desktop 工具 `ApprovalRequiredFunc`、不可记住；`internal/policy/desktop.go` 对 `desktop_keyboard` 做红线（含 `explainText`：终端里打字等于执行命令）、`desktop_procs` 禁杀 PID≤4；每次调用入审计。【源码】

---

## 3. 对照矩阵

| 能力 | yy | agent-desktop | 差距等级 |
|---|---|---|---|
| 无障碍树观察 | ✅ UIA，300 节点/深度 8 | ✅ 三平台，预算+完整度+partial+drill-down | **P0**（质量） |
| ref 身份 | 🟡 `u1` 全局表，snapshot 重置 | ✅ 快照限定 + 严格解析 + 重识别 | **P0**（正确性） |
| 结构化失败 | ❌ 文本错误 | ✅ `STALE_REF`/`AMBIGUOUS_TARGET`/`TREE_TOO_LARGE` + disposition | **P0** |
| 动作前检查 | ❌ 无 | ✅ battery + occlusion + auto-wait | **P0** |
| 投递语义 | ❌ 无 | ✅ delivered/verified/retry safe | **P0** |
| 密码框脱敏 | ❓ 未验证 | ✅ 读侧/写侧契约 | **P0**（安全） |
| 语义动作种类 | 🟡 Invoke/SetValue | ✅ 20+（toggle/check/select/expand/scroll-to…） | P1 |
| 物理输入 | ✅ 坐标/键（默认物理） | ✅ 但默认 headless，物理需授权 | P1 |
| 应用生命周期 | ❌ 无 launch/close/list-apps | ✅ | P1 |
| 通知 | ❌ | ✅ 4 个命令 | P1 |
| 窗口/显示器 | ✅ 7 个 op + monitors | ✅ 12 个命令 | P2 |
| 剪贴板 | ✅ 文本 | ✅ 含 `--stdin`、clear | P2 |
| 进程 | ✅ list/kill | ❌（刻意不做） | yy 领先 |
| 等待 | 🟡 `wait_for` 单点 | ✅ 元素/窗口/文本/通知/菜单 | P1 |
| 会话/追踪/回放 | ❌ | ✅ | P2 |
| 交互租约 | ❌ | ✅ 全机互斥 | P2 |
| 跨平台 | ❌ Windows only | ✅ macOS/Linux | P2（大） |
| MCP 服务端 | ✅ `yy mcp serve`（yy 工具） | ✅ 全部命令 | 对等 |
| MCP 客户端 | ✅ | — | yy 领先 |
| 审批/审计/策略 | ✅ 每次审批 + 红线 + 审计 | ❌ 交给调用方 | yy 领先 |
| 浏览器自动化 | ✅ 5 个 browser_* 工具 | ❌ 明确不做（交给 agent-browser） | yy 领先 |
| FFI / C 库 | ❌ | ✅ | P3 |
| 测试/基准 | 827 个 Test* | golden + E2E + benchmarks | P2 |

---

## 4. 缺口清单（按影响排序）

| # | 缺口 | 影响 | 证据 |
|---|---|---|---|
| G1 | ref 无快照限定、无 stale/ambiguous 区分 | 模型在 UI 变化后复用旧 ref，可能点到**错误控件**（最危险） | `desktop_windows_uia.go:315-330` |
| G2 | 无 actionability/遮挡检测 | 点击落到遮挡窗口或不可用控件，产生“看起来成功”的假动作 | 同上（无预检代码） |
| G3 | 无投递语义 | 超时/失败后模型重试，可能**重复提交**（付款、发送、删除） | 工具返回仅 error 文本 |
| G4 | 密码框可能被读出 | **源码无 `IsPassword`（30018）检查**，`get_value` 直接读 ValuePattern（30045） | `desktop_windows_uia.go` 属性常量表 |
| G5 | UIA 只支持 Invoke/Value | Toggle/Expand/Select/Scroll 类控件只能退回坐标点击 | `uiaPatternInvoke/Value` 常量 |
| G6 | 无 headless 语义点击 | 每个点击都抢焦点、动光标，用户无法同时工作 | `desktop_mouse` 走 SendInput |
| G7 | 能力面缺通知/应用启动/surfaces/等待 | 无法做“等窗口出现再点”、“收通知后处理” | 命令清单对比 |
| G8 | 仅 Windows | macOS/Linux 用户完全不可用 | `desktop_other.go` |
| G9 | 无 session/trace | 无法复盘模型动作序列，评测与审计只有单调用 | 无对应包 |
| G10 | 无交互租约 | 多任务/多 agent 并发时输入交错 | 无对应实现 |

---

## 5. 补全方案

### 5.1 四条路线对比

| 路线 | 做法 | 覆盖 | 代码量 | 延迟 | 风险 |
|---|---|---|---|---|---|
| **甲：MCP 接入** | `agent-desktop mcp --read-only` 挂进 yy | 61 命令全覆盖 | ~0 | 一次 IPC/调用 | 绕过 yy 原生红线；两套 desktop 工具并存 |
| **乙：CLI 包装** | Go 工具包 `agent-desktop <cmd> --json`，解析 envelope | 全覆盖 | 小（1 个包 + 9→N 个工具） | 每动作一次进程启动 | 需管理 session/状态根 |
| **丙：cgo FFI** | 链接 `agent-desktop-ffi` cdylib | 全覆盖 | 中 | 进程内，最低 | 破坏 `CGO_ENABLED=0` 单文件分发；DLL 分发 |
| **丁：Go 自研适配器** | 只补 yy 原生 Windows 语义层 | Windows 子集 | 大 | 最低 | 42 万行 Rust 的语义不是短期能追平 |

**建议：甲（立刻）+ 丁的 P0 子集（G1–G4）+ 乙（按需）**。丙只在确认延迟是瓶颈后再评估。

### 5.2 路线甲：MCP 接入（当天可完成）

```powershell
npm install -g agent-desktop
agent-desktop status                 # 平台/权限/可用 surface
agent-desktop permissions --guide    # macOS 走 TCC；Windows 无需授权

# 只读接入，先让模型学会“看”
yy mcp add agent-desktop -- "C:\Users\<user>\AppData\Roaming\npm\agent-desktop.cmd" mcp --read-only --session yy
```

- 工具会以 `mcp__agent-desktop__desktop_snapshot` 等名字出现；超过 15 个自动走 `list_tools`/`call_tool` 网关（`config.go:163`）。
- **命名冲突**：yy 自己有 `desktop_*`，模型可能混淆。建议接入后把 yy 原生 desktop 工具在配置里关掉（或仅在“无 agent-desktop”的机器上启用），并在 skill 里明确“原生应用用 agent-desktop，网页用 browser_*”。
- **红线缺口**：`mcp__*` 只走审批，不走 `internal/policy/desktop.go` 的键盘红线。只读阶段无风险；开放动作前必须补 MCP 参数级策略（否则 `desktop_type` 可把命令打进终端，绕过 `DESKTOP_*` 红线）。
- 验收：`snapshot --app notepad -i`、`get`、`find` 三个只读动作成功，且审计里能看到 MCP 调用。

### 5.3 路线丁：yy 原生语义层（P0，建议优先做）

| 步骤 | 内容 | 落点 | 验收 |
|---|---|---|---|
| 1 | ref 快照限定：`@<snapshotID>:uN`，snapshot 表按窗口+会话隔离 | `internal/desktop` | 旧快照 ref 报 `STALE_REF`；两窗口同 ref 不串 |
| 2 | 结构化错误：`STALE_REF` / `AMBIGUOUS_TARGET` / `TREE_TOO_LARGE` / `NOT_ACTIONABLE` | 新增 error 类型 + 工具层映射 | 模型能看到错误码与建议动作 |
| 3 | 捕获时唯一性检查：签名在窗口内不唯一则拒绝分配 | `register()` | 同名“确定”按钮不再随机命中 |
| 4 | secure field：`IsPassword` 时 `get_value` 返回空并标注 `secret: true` | UIA 属性读取 | 密码框不泄露，且 trace/审计不落值 |
| 5 | actionability 预检：enabled/offscreen/可 Invoke 或可 SetValue/可见面积>0 | `UIA` 动作前 | 不可用控件返回 `NOT_ACTIONABLE` 而非静默失败 |
| 6 | delivery 字段：工具结果带 `delivered`、`verified`、`retry: safe/unsafe` | 工具返回结构 | 超时后模型不盲目重试 |
| 7 | 语义动作补齐：Toggle/Select/Expand/Collapse/Scroll（按 Pattern 探测降级） | `desktop_uia` op 扩展 | 复选框/树/下拉不再靠坐标 |
| 8 | 观察预算与完整度：返回 `complete/partial` 与被截断节点数 | `scan()` | 大窗口不再“看起来只有 300 个控件” |

### 5.4 路线乙：CLI 包装（按需，1–2 天）

- 一个 `internal/desktopx` 包：`exec agent-desktop <cmd> --json`，统一超时/取消，解析 `ok/data/error.disposition`。
- 把 `ref`、`error.code`、`retry` 原样交给模型；截图落 yy 的 shot store。
- 优点：能在 Go 侧插入红线（例如 `desktop_type` 文本过 `explainText`）与审计；缺点：每次动作一次进程启动，连续拖拽/滚动不划算。

### 5.5 阶段计划

| 阶段 | 内容 | 工作量 | 验收 |
|---|---|---|---|
| P0-a | 路线甲只读接入 + skill + 文档 | 0.5 天 | 能 snapshot/find/get，审计有记录 |
| P0-b | 原生 G1–G4（ref 限定、typed error、唯一性、密码框） | 2–3 天 | 5 个回归场景（记事本/计算器/资源管理器/Chrome/终端密码框） |
| P1 | 原生 G2/G3/G5/G7（预检、delivery、语义动作、等待/通知/launch） | 1–2 周 | 复刻 agent-desktop quick start 的“观察-动作-验证”闭环 |
| P2 | G6/G9/G10（headless 策略、session/trace、交互租约） | 2–4 周 | 动作可回放；两任务并发不交错 |
| P3 | G8 跨平台（Linux AT-SPI 优先）或路线丙 FFI | 数月 | 视用户分布决定 |

---

## 6. yy 的既有优势（不要为了对齐而丢掉）

| 能力 | 为什么重要 |
|---|---|
| 每次 desktop 调用都审批、不可记忆 | agent-desktop 把策略交给调用方；yy 自带闸门 |
| `DESKTOP_*` 红线（终端打字=命令、win+r/win+l/alt+f4、PID≤4） | 直接封住最危险的提权/破坏路径 |
| 审计 + 截图存储 + snapshot/undo | 动作可追溯，网页/文件/桌面统一 |
| `browser_*` 5 个工具 | agent-desktop 明确不做网页；yy 已覆盖 |
| MCP 客户端与服务端 | 既能接 agent-desktop，也能把自己的桌面能力暴露出去 |
| hooks / skills / policy | 可以把“先 snapshot、动作后复读”固化成纪律 |

---

## 7. 风险与未验证

1. **未实跑 agent-desktop**：本文命令与语义来自 README/CONCEPTS/AGENTS/CHANGELOG，本机未安装 CLI 或 MCP 服务，端到端未验证。
2. **密码框行为只到源码层**：已确认 yy 不读 `IsPassword`（30018）而直接读 ValuePattern（30045），源码层面没有脱敏；运行时是否真能读出取决于控件是否暴露 ValuePattern（部分安全控件不暴露），需在真实登录框上验证。
3. **MCP 红线缺口未验证**：`mcp__*` 是否完全绕开 `internal/policy` 的 `explainDesktop`，需要读 `approval` 与 `policy` 的调用链确认（本文按“只走审批”推断）。
4. **两套 desktop 工具并存**的模型选择成本未评估：可能需要 skill 或提示词强制路由。
5. **agent-desktop 的 Windows 覆盖面**（UIPI/提权窗口、Electron/Chrome 空树、Java/Swing 应用）未在本机验证；其 CHANGELOG 显示仍在快速修补。
6. **交互租约与 yy 的多任务模型**是否冲突未设计：yy 有 `bash_async` 后台任务，桌面输入需要类似的串行化。
7. **未测体积/启动成本**：npm 包含原生二进制，体积与冷启动未量化（可参照 `agent-desktop status` 的实测）。

---

## 附录 A：yy 9 个工具 → agent-desktop 命令映射

| yy | agent-desktop 等价 | 备注 |
|---|---|---|
| `desktop_screenshot` | `screenshot` | agent 支持窗口/显示器/区域 |
| `desktop_windows` | `list-windows` / `list-apps` | agent 有应用级列表 |
| `desktop_focus` | `focus-window` | — |
| `desktop_mouse` | `mouse-move/click/wheel`、`hover`、`drag` | agent 默认 headless ref 点击 |
| `desktop_keyboard` | `press`、`type` | agent 的 type 有 echo 校验 |
| `desktop_uia snapshot/find` | `snapshot`/`find`/`get`/`is` | agent 有限定 ref、partial、drill-down |
| `desktop_uia invoke/set_value/get_value` | `click`/`set-value`/`get` | agent 还有 toggle/check/select/expand/scroll-to |
| `desktop_uia wait_for` | `wait` | agent 支持窗口/文本/通知/菜单 |
| `desktop_window` | `resize/move/minimize/maximize/restore/close-app/list-displays` | — |
| `desktop_clipboard` | `clipboard-get/set/clear` | — |
| `desktop_procs` | 无 | yy 独有 |

## 附录 B：引用位置

| 事实 | 位置 |
|---|---|
| 61 命令 / 57 可执行 | `agent-desktop/README.md`「Commands」 |
| 架构与依赖倒置 | `agent-desktop/AGENTS.md`「Architecture」 |
| refs 严格解析 | `agent-desktop/AGENTS.md`「Refs and state」 |
| 快照/分面/部分观察 | `agent-desktop/CONCEPTS.md`（Snapshot/Surface/Partial Observation） |
| 可靠性语义 | `agent-desktop/CONCEPTS.md` Actionability / Occlusion / Delivery / Secure Field / Interaction Policy |
| MCP 只读 | `agent-desktop/README.md`「MCP」 |
| yy 桌面工具注册 | `internal/app/desktoptools.go:20-70`、`desktopv1tools.go:17-56` |
| yy UIA 扫描与 ref | `internal/desktop/desktop_windows_uia.go:92-107`、`159`、`270-330` |
| yy 桌面红线 | `internal/policy/desktop.go:12-60` |
| yy 工具总数 43 | `docs/generated/facts.md`「tools」 |