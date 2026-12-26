# DeepSeek Harness 0.3.0 Computer Use 深度调研与核心对比（2026-12-19）

> 对象：`D:\github\agents\deepseek-harness`（`v0.3.0-rc.4`，commit `9e7a095561`）的 `packages/computer-use/*` 与 `yy` 的 `internal/desktop`（HEAD `dba2678`）。
> 口径：`【实测】`本机统计；`【源码】`读过实现；`【文档】`来自仓库 README/docs；`【未验证】`未实跑。
> 一句话：**dsh 的 CUA 是“对象 API + 应用级授权 + 四档打扰 + 原生 helper 协议”，yy 是“9 个固定工具 + 逐次审批 + 进程内 syscall”。差别不在工具数量，在控制模型。**
>
> 关联：[`2026-12-19-deepseek-harness-research.md`](2026-12-19-deepseek-harness-research.md)（dsh 总调研与十条准则）· [`2026-12-19-agent-desktop-research.md`](2026-12-19-agent-desktop-research.md)（agent-desktop 对照）· [`2026-12-19-agent-desktop-integration-plan.md`](2026-12-19-agent-desktop-integration-plan.md)（P0 接入方案）

---

## 0. TL;DR

1. **0.3.0 把 CUA 从“可选插件”变成产品默认**：`Enable Computer Use by default`（#10585）、`cua skill` 默认注册（#10396），并新增 `app-cast`（桌面端实时预览）、`cua-animations`（窗口边框 + 光标动画）、审批 30 s 超时与倒计时、Windows 按住输入清理与输入空隙策略。【源码 + git log】
2. **dsh 的 CUA 有 7 个子包、593 个文件、81,894 行**（TS 168 + Swift 127 + C# 74）；yy 的 desktop 是 **7 个文件、1,900 行 Go**。**这不是同一个量级的实现，不宜按行数对齐，只能按控制模型对齐。**【实测】
3. **dsh 默认比 yy 更“轻手”**：默认 `useSystemInput=false`，优先后台 AX `invoke`（不抢焦点、不动鼠标）；系统键鼠要用户显式开关 + 逐次授权。yy 的 `desktop_mouse`/`desktop_keyboard` **默认就是物理输入**。【文档 + 源码】
4. **dsh 的授权粒度是“应用”**（AUMID/可执行路径身份，可记住“始终允许/拒绝”，会话授权被子代理继承）；yy 是“每次调用”，桌面工具不可记住。【源码】
5. **yy 可借鉴的四件低成本改造**：窗口级截图替代整屏、密码框脱敏（`IsPassword`）、UIA 树的 `truncated/hasUnreadable/STALE` 标记、输入空隙与取消释放。**不建议照搬**：`cua_run_code` 的 Node REPL、.NET helper 进程、app-cast 投屏、动画层。

---

## 1. 0.3.0 里 CUA 到底变了什么

来自 `git log -- packages/computer-use` 与 README 变更点【源码】：

| 变更 | 含义 | 影响 |
|---|---|---|
| `Enable Computer Use by default`（#10585） | 内置 CUA 默认开启 | 用户不必先找插件；首次选应用有一次性提示 |
| `cua skill` 默认注册（#10396/#3fb5598） | 模型自带 computer-use 指南 | 模型知道“先读树、再动作、后验证” |
| `app-cast` 新包 | Desktop 里实时预览 Agent 正在操作的窗口（macOS WindowServer + AX 关联窗口、子窗口、拖拽） | 用户能“看着 Agent 操作” |
| `cua-animations` 新包 | 在被操作窗口上画边框与光标轨迹 | 可解释性；不改变输入策略 |
| 审批 30 s 超时 + 倒计时（#10622 系列） | `approvalTimeoutMs` 默认 30000；超时返回 `APP_ACCESS_TIMED_OUT` / `SYSTEM_INPUT_APPROVAL_TIMED_OUT`，不缓存拒绝 | 防止无人应答卡死 |
| Windows held-input 修复（#10506 等） | 按住键/鼠标跨调用保留，失败/取消/断开时按逆序释放；`getHeldInputs`/`releaseHeldInputs` | 避免“键卡住” |
| Windows 输入空隙策略 | `quietForMs/maxWaitMs/events`，拿桌面队列前检查用户是否正在输入 | 不与真人抢键鼠 |
| 窗口输入监视 | 外部按键/点击命中被操作窗口 → 下一次请求前提醒模型 | 防“人在操作时 Agent 乱动” |
| `cua-mcp` profile | 把 CUA 以 MCP 暴露给 Codex/Claude Code 等外部 harness | 复用同一套授权 |

---

## 2. dsh CUA 架构拆解

### 2.1 分层

```
调用方（模型 / cua_run_code 程序 / 外部 MCP）
  → @deepseek-ai/dsh-cua        对象门面、授权、截图接纳、坐标、held-input 提醒
  → @deepseek-ai/dsh-cua-macos  Swift helper（AX + 屏幕录制 + 输入）
    @deepseek-ai/dsh-cua-windows C# helper（UIA + 截图 + 输入）
  → 原生协议（JSON schema，generate-protocol 生成）
```

- 平台提供方只做原生执行；**授权、图像接纳、坐标换算、清理提醒都在共享层**。
- 原生 helper 独立进程：Windows 侧加入 **kill-on-close Job**，最后一个 Host 句柄关闭即结束 helper；连接超时默认 600 s。【文档】

### 2.2 对象模型（与 yy 最大的差别）

```
cua.listApps() / findApps(q) → App
app.launch() / app.activate() / app.show() / app.getWindows() / app.getWindow(id)
window.getScreenshot() / window.getAccessibilityTree({maxElements,maxDepth,showDiff})
app.getAccessibilityTree(...)
window.click / drag / mouseMove / toggleMouse / scroll / pressKey / typeText / paste / invoke(id) / setValue(id,v) / performAction(id,action)
```

- **元素 ID 属于“当前观察”**：读一次树得到一份快照；元素操作必须用最新树里的 ID；跨窗口混用会失效。【文档】
- `showDiff: true` 只返回与上一次可比较观察的差异（Windows 用 UIA 通知，最多 50 条）。【文档】
- 截图、指针输入**只能通过显式 window 对象**；先选应用、再选窗口、再动作。【文档】

### 2.3 四档打扰（dsh 最值得抄的设计）

| 档 | 手段 | 抢焦点 | 动鼠标 | 需要授权 |
|---|---|---|---|---|
| 4（最小） | 后台 `invoke(id)` / `setValue` | 否 | 否 | 应用授权 |
| 3 | `window.show()` 恢复最小化 | 否 | 否 | 应用授权 |
| 2 | `app.activate()` 切前台 | 是 | 否 | 应用授权 |
| 1（最大） | `useSystemInput: true` 系统键鼠 | 是 | 是 | 应用授权 + 系统输入开关 + 逐次确认 |

- 系统输入开关**默认关闭**；关闭时模型看到的 schema 里连 `useSystemInput` 都不出现。【文档】
- `toggleMouse` 支持按下/抬起分离；`click({holdMs})` 支持长按；取消/超时会松开。【文档】

### 2.4 权限模型

| 维度 | 做法 |
|---|---|
| 授权单位 | **应用**（AUMID / 可执行路径；属性可合并同版本/副本） |
| 决定 | 允许 / 拒绝 / 始终允许 / 始终拒绝；记住的写 profile 存储 |
| 作用域 | 会话授权在该对话及其**委派子代理**生效；fork/侧边对话要重新授权 |
| 超时 | 默认 30 s，倒计时在拒绝按钮；超时不缓存拒绝 |
| 失败语义 | `APP_ACCESS_DENIED`、`APP_APPROVAL_UNAVAILABLE`、`APP_ACCESS_TIMED_OUT` 等结构化错误 |
| 存储 | `$DSH_HOME/storages/cua_permissions_<hash>.json`，文件锁内读写 |

### 2.5 安全与恢复（dsh 的“硬功夫”）

- **held inputs**：显式按下跨程序/回合保留；成功调用后系统提醒“还有哪些键按着”；失败/取消/断开按逆序释放；清理失败会禁用该任务后续 CUA。【文档】
- **输入空隙**：`activate`/`useSystemInput` 前检查用户最近输入（默认 `quietForMs` 1000/500），拿不到桌面队列返回 `DESKTOP_QUEUE_TIMEOUT`，有人在用返回 `USER_ACTIVE`。【文档】
- **窗口输入监视**：外部输入命中被操作窗口 → 下一次模型请求前合并成一条提醒（默认 30 s 窗口）。【文档】
- **`cua/operation-prepare`**：在 helper 派发前触发，能拿到即将输入的文本（**可能含密码**），供宿主做脱敏/拦截；等待最多 2 s，之后 helper 重做全部检查（窗口变了 → `WINDOW_CHANGED`）。【文档】
- **Windows 平台语义**：UIA 默认最多 2000 节点/深度 25；读不到的子项显示 `[One child could not be read.]`，根消失才 `STALE_SNAPSHOT`；桌面锁定/提权状态下有专门警告。【文档】

### 2.6 UI 与可观测

- 对话里每次 CUA 调用显示为**操作行**（点击/输入/截图/窗口），失败附原因，文本截断到 200 字符。【文档】
- 会话面板新增「自动电脑操作」分栏：列出运行中会话（含子代理）访问过的应用、状态 `running/done/inactive`。【文档】
- 偏好：显示实时预览、显示操作动画、允许系统键鼠（默认关）。【文档】

### 2.7 对外复用

`cua-mcp` profile 把 CUA 暴露成 MCP（`cua_get_api_reference`、`cua_run_code`、`cua_reset`），外部 harness 通过它获得同一套应用授权与输入策略。【文档】

---

## 3. yy 的 desktop 核心现状

| 维度 | 现状 | 证据 |
|---|---|---|
| 实现 | 进程内 Go：COM UIA + `SendInput` + 窗口 API | `internal/desktop/*.go`，7 文件 / 1,900 行 |
| 工具 | `desktop_screenshot/windows/focus/mouse/keyboard/uia/window/clipboard/procs` | `desktoptools.go`、`desktopv1tools.go` |
| 观察 | UIA 树，**snapshot 最多 300 节点、深度 8**；`wait_for` 20 节点 | `desktop_windows_uia.go:159` |
| ref | 进程级 `u1/u2`，snapshot 重置；按 `(sig, ordinal)` 重扫 | `desktop_windows_uia.go:92-107` |
| 动作 | UIA `Invoke` + `Value` 两个 Pattern；鼠标/键盘是物理 `SendInput` | 同上 |
| 坐标 | 屏幕像素；无相对坐标、无窗口截图 | `desktop_mouse` 参数 |
| 授权 | 每次调用审批；桌面工具**不可记住**；键盘红线（终端打字/win+r/win+l/alt+f4）、PID≤4 禁杀 | `internal/approval/allow.go:56-58`、`policy/desktop.go` |
| 恢复 | 无 held-input、无输入空隙、无取消释放（除命令本身结束） | 无对应代码 |
| 平台 | 仅 Windows | `desktop_other.go` |
| 安全缺口 | 不读 `IsPassword`，`get_value` 直读 ValuePattern | `desktop_windows_uia.go` 属性常量 |

---

## 4. 核心对比矩阵

| 维度 | dsh CUA | yy desktop | 差距 |
|---|---|---|---|
| 交互模型 | 对象 API（`cua_run_code` 里可组合多步） | 9 个固定工具，逐次调用 | **结构性** |
| 观察入口 | 应用 / 窗口 / 元素三级；显式窗口 | 窗口 UIA 树 + 整屏截图 | 中 |
| 树规模 | 默认 2000 节点 / 深度 25，可调 | 300 / 8，不可调 | 大 |
| 增量观察 | `showDiff`（UIA 通知，≤50 条） | 无 | 中 |
| 不可读元素 | `[One child could not be read.]` + `hasUnreadableElements` | 静默缺失 | 中 |
| 截图 | **窗口级**（`window.getScreenshot`） | 整屏 | 中 |
| 坐标 | 像素或 0–999 相对；窗口变化拒绝旧坐标 | 屏幕像素 | 中 |
| 语义动作 | invoke/setValue/performAction/select/toggle… | 仅 invoke/setValue | 大 |
| 物理输入 | 需 `useSystemInput` + 开关 + 逐次授权 | **默认物理** | 大（方向相反） |
| 应用级授权 | ✅ 可记住、可拒绝、子代理继承 | ❌ 仅调用级 | 大 |
| 输入空隙 | ✅ 默认检查用户是否在输入 | ❌ | 中 |
| held inputs | ✅ 跨调用保留 + 逆序释放 + 提醒 | ❌ | 中 |
| 取消/停止 | 释放输入、禁用后续、等待清理 | 仅中断命令 | 中 |
| 密码脱敏 | 读侧不明文、写侧不回显、prepare 可拦 | **不读 IsPassword** | 大（安全） |
| 预览/动画 | app-cast + cua-animations | 无 | 低（体验） |
| 对外复用 | cua-mcp | 无（仅内部工具） | 中 |
| 平台 | macOS + Windows（+ Linux 无 CUA） | Windows | 大 |
| 默认姿态 | 语义优先、系统输入默认关 | 物理输入默认开 | 大（安全） |
| 代码量 | 81,894 行 / 593 文件 | 1,900 行 / 7 文件 | 42× |

---

## 5. 五个决定性差异

1. **API vs 工具**：dsh 的 `cua_run_code` 里一个程序可以“选应用→读树→点三个控件→截图验证”，一次模型往返；yy 要走 5–8 次工具调用，每次都要审批。**多步任务成本差一个数量级。**
2. **默认打扰等级**：dsh 默认后台 AX，物理输入要显式开关；yy 默认 `SendInput`，用户正在打字时也会被抢焦点。**这是体验与安全同时受影响的差异。**
3. **授权粒度**：dsh 记住“这个应用可以自动化”，之后同会话不再逐次问；yy 每次点击都弹审批。**长任务里 yy 的审批疲劳会把用户训练成“无脑同意”。**
4. **恢复语义**：dsh 有 held-input、输入空隙、窗口监视、清理失败禁用；yy 没有“键卡住”的概念，因为每次都是完整按键，但拖拽/长按场景会缺能力。
5. **安全缺口**：yy 的 `get_value` 不检查 `IsPassword`；dsh 在读侧/写侧/事件侧三处都做了脱敏契约。**这一条优先级最高。**

---

## 6. 可借鉴清单

### P0（1–2 周，低成本高收益）

| 项 | 做法 | 落点 | 验收 |
|---|---|---|---|
| 窗口级截图 | 用 `PrintWindow`/Windows.Graphics.Capture 截指定 HWND，替代整屏 | `internal/desktop` 新增 `ScreenshotWindow` | 截记事本只出记事本；多显示器坐标正确 |
| 密码框脱敏 | 读 `IsPassword`(30018)，true 时 `get_value` 返回空并标 `secret:true` | `desktop_windows_uia.go` | 登录框读不到明文；审计不落值 |
| 树完整性标记 | 返回 `truncated`、`hasUnreadableElements`、`STALE_SNAPSHOT` | `scan()` + 工具输出 | 大窗口不再“看起来只有 300 个控件” |
| 输入空隙 | 物理输入前检查 `GetLastInputInfo`，有人在用则等待/拒绝 | `desktop_windows_input.go` | 用户打字时 Agent 不抢焦点 |

### P1（1–2 月）

| 项 | 做法 |
|---|---|
| 应用级授权 | 以 AUMID/可执行路径为身份，会话内“始终允许”，写入签名存储；子任务继承 |
| `useSystemInput` 开关 | 默认只允许语义动作；物理输入需会话开关 + 逐次确认 |
| 操作事件 | 加 `desktop/operation-prepare`/`submit` 内部事件，供审计与脱敏钩子 |
| 批处理 | 一个工具接受动作数组（点击序列/填表），减少往返（不引入 JS 运行时） |
| 树深度/节点可调 | 参数化 `maxElements/maxDepth`，默认提到 1000/16 |

### P2（按需）

| 项 | 做法 |
|---|---|
| 窗口预览 | MyGo 已能画图像，订阅窗口截图帧即可做“Agent 正在操作”的浮层 |
| 动画层 | 在目标窗口画边框/光标（需分层窗口，Windows 可行） |
| 对外 MCP | 把 `desktop_*` 作为 MCP 暴露（yy 已有 `yy mcp serve`，可加 profile） |
| 跨平台 | macOS AX / Linux AT-SPI，参考 dsh 的 provider 分层 |

### 不照搬

| dsh 做法 | 理由 |
|---|---|
| `cua_run_code` 的 Node REPL + PTC 运行时 | yy 是 Go 单进程；引入 JS 运行时会让体积/安全模型失控 |
| .NET 10 helper 独立进程 | yy 进程内 syscall 已够用；除非要做崩溃隔离 |
| app-cast 投屏管线 | MyGo 截图帧足够；完整投屏是产品级工程 |
| cua-animations 原生渲染器 | 需要额外原生窗口层，收益低于成本 |
| 86 工具式的 CUA 动作拆分 | yy 的 9 工具 + 批处理更省上下文 |

---

## 7. 未验证

1. **未实跑 dsh CUA**：以上行为来自 README/源码，`dsh web` 未启动，Windows helper 未运行。
2. **yy 的 `IsPassword` 缺口只到源码层**：已确认没有读取该属性，但实际控件是否暴露 ValuePattern 未测。
3. **窗口截图在 Windows 11/WinUI 的可用性**：`PrintWindow` 对 UWP/Chrome 可能黑屏，需实测后决定是否用 WGC。
4. **输入空隙的误判率**：`GetLastInputInfo` 对合成输入是否计数，需实测。
5. **审批 30 s 超时是否适合 yy**：yy 是用户桌面常驻，超时可能打断合法操作，需产品决策。
6. **dsh 0.3.0 仍是 rc**：CUA 语义可能再变，引用需标版本。
7. **`typeText`/`paste`/`scroll` 的输入路径有一处细节未逐条核对**：Windows README 写它们“始终发送系统输入，使用 `useSystemInput` 策略”，而系统输入开关默认关闭；二者叠加后的确切拦截顺序（是先拒绝还是走后台）未实跑确认。

---

## 附录 A：动作面映射

| dsh | yy 现状 | 备注 |
|---|---|---|
| `listApps/findApps/getApp` | `desktop_windows`（按窗口）+ `desktop_focus` | yy 没有应用对象 |
| `app.launch()` | 无 | yy 只能靠 bash 启动 |
| `app.activate()` | `desktop_focus` | 等价 |
| `window.show()` | 无（restore 窗口级有） | — |
| `window.getScreenshot()` | `desktop_screenshot`（整屏） | 差距 |
| `getAccessibilityTree({showDiff})` | `desktop_uia snapshot` | 无 diff |
| `invoke(id)` | `desktop_uia invoke` | 等价 |
| `setValue(id,v)` | `desktop_uia set_value` | 等价 |
| `click/drag/mouseMove/scroll` | `desktop_mouse` | yy 物理 |
| `pressKey/typeText/paste` | `desktop_keyboard` | yy 物理、无 paste |
| `toggleMouse`/`holdMs` | 无 | — |
| `getActionSchema` | 无（工具 schema 由 Go 定义） | — |

## 附录 B：引用位置

| 事实 | 位置 |
|---|---|
| CUA 包群与职责 | `packages/computer-use/README.zh.md` |
| 对象 API / 授权 / 坐标 / held-input | `packages/computer-use/cua/README.zh.md`（§使用本包、§理解实现） |
| 四档打扰 / `useSystemInput` | `cua/README.zh.md` 第 58–64 段 |
| 应用授权与超时 | 同上，第 54 段；`approvalTimeoutMs` 默认 30000 |
| 操作事件 prepare/submit | 同上，第 129–131 段 |
| Windows 原生语义 | `packages/computer-use/cua-windows/README.zh.md`（§接口语义、§交互规范） |
| 默认开启 / skill 默认 | `git log`：#10585、#10396 |
| app-cast / 动画 | `packages/computer-use/app-cast/README.zh.md`、`cua-animations/README.zh.md` |
| yy 9 个工具 | `internal/app/desktoptools.go`、`desktopv1tools.go` |
| yy UIA 上限与 ref | `internal/desktop/desktop_windows_uia.go:92-107`、`159` |
| yy 不可记住桌面工具 | `internal/approval/allow.go:56-58` |
| yy 桌面红线 | `internal/policy/desktop.go` |