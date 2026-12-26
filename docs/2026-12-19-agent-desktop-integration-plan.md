# agent-desktop P0 接入方案：只读 MCP + 参数红线 + 关停原生桌面工具（2026-12-19）

> 依据：`docs/2026-12-19-agent-desktop-research.md`（缺口 G1–G10）与 `docs/2026-12-19-deepseek-harness-computer-use.md`（四档打扰/应用授权）。
> 口径：`【源码】`读过 yy/agent-desktop 实现；`【文档】`来自仓库文档；`【未验证】`未实跑。
> 范围：**P0 只做“只读接入”**——让模型能看（snapshot/find/get/screenshot），不能动；写操作留到 P1 的“桌面会话授权”。

---

## 0. 目标与不做什么

| 做 | 不做（P1 之后） |
|---|---|
| 把 `agent-desktop mcp --read-only` 注册进 yy | 不开放 click/type/press |
| 关停 yy 原生 `desktop_*` 的大部分工具，留 2 个 | 不删 `internal/desktop` 代码 |
| 在 `policy.Explain` 加 MCP 参数红线（为 P1 预埋） | 不做应用级授权 / 会话授权 |
| 修掉 MCP 参数进审批标签/审计的泄密点 | 不做 trace/预览/动画 |

**为什么先只读**：agent-desktop 的写操作没有内置审批（交给调用方），而 yy 的 `mcp__*` 每次都要批且不可记住；20 步任务 = 20 次弹窗。先把“看”打通，再用 P1 的桌面会话授权解决“动”。

---

## 1. 前置检查

```powershell
node -v                      # 需要 ≥ 20；本机 24.16 可用
agent-desktop --version      # 期望 1.4.x
agent-desktop status         # 平台、辅助功能/权限、可用 surface
```

安装二选一：

| 方式 | 命令 | 注意 |
|---|---|---|
| npm | `npm i -g agent-desktop` | 入口是 `.cmd` shim，yy 用 `procjob.Start` 直接 CreateProcess 可能起不来 |
| **原生包（推荐）** | 下 `agent-desktop-windows-x64.zip`，解压到 `D:\tools\agent-desktop\` | 直接用 `agent-desktop.exe`，无 Node 依赖 |

若只能用 npm shim，注册时用 `cmd.exe /c "<shim 路径>"` 包一层；**不要**直接填 `.cmd`。【未验证：以实际 `yy mcp list` + 连接结果为准】

---

## 2. MCP 配置

### 2.1 注册（只读）

```powershell
yy mcp add agent-desktop -- "D:\tools\agent-desktop\agent-desktop.exe" `
  mcp --read-only --session yy --persistent
yy mcp list
```

- `--persistent`：常驻 stdio 进程，避免每次调用冷启动（agent-desktop 启动不便宜）。
- `--session yy`：固定会话命名空间，ref 不跨会话。
- `--read-only`：只服务不能改变状态的命令；只读调用强制 strict headless。
- `--timeout 120`：单次连接/列举/调用上限（默认 30 s，snapshot 大窗口可能不够）。
- `--idle-timeout 600`：空闲 10 分钟再回收。

### 2.2 打开“挂载工具”

`yy mcp add` 只写 `mcp_servers`；**`mcp.mount_tools` 默认是关的**（`config.go:166` 只有显式 true 才挂载）。到「设置 → MCP servers → Mount MCP tools」勾选（`settings.go:331`），或在设置页保存一次。

### 2.3 网关（工具数 61 > 15）

yy 默认阈值 15（`config.go:163`），agent-desktop 会收敛成两个工具：

- `mcp__agent-desktop__list_tools`
- `mcp__agent-desktop__call_tool`（参数 `{tool, arguments}`）

**P0 保持网关**：61 个 schema 全量挂载会吃掉大量上下文。红线解析必须能解包网关（见 §4）。

### 2.4 决策：为什么走 MCP 而不是 CLI

agent-desktop 本身是 **CLI-first**（`agent-desktop snapshot/click/...` + C FFI），`agent-desktop mcp` 只是把同一批命令包成工具。但对 yy，**MCP 是更合适的接法**，三条硬理由：

| 理由 | 事实 | 依据 |
|---|---|---|
| **shell 沙箱会废掉桌面能力** | `workspace_write` 下 bash 跑在 Windows **Low 完整性**令牌里；UIPI 会拦跨完整性的输入注入，UIA 跨完整性访问也常被拒 | `internal/app/agent.go` 的 `osSandbox`、`internal/ossandbox` |
| **MCP 子进程不经 shell 沙箱** | MCP stdio 走 `procjob.Start`，没有任何 `ossandbox` 包装，能正常驱动 Medium 完整性应用 | `internal/mcp/proctransport.go` |
| **CLI 的会话状态活不过一次调用** | yy 每次 bash 一个 `KILL_ON_JOB_CLOSE` 的 Job Object（`ActiveProcessLimit=64`，未设 `BREAKAWAY_OK`），命令结束即 `job.Close()`；CLI 若靠 daemon 保存 session/ref（`key-down/up`、`mouse-down/up` 本就依赖 daemon），同样随命令被杀——2026-12-19 用 playwright-cli 实测过同一机制（`docs/2026-12-19-browser-use-research.md` §5.0）。MCP `--persistent` 的进程在自己的 job 里跨调用存活，空闲到 `--idle-timeout 600` 才回收 | `internal/procjob/procjob_windows.go:135-136`、`internal/tools/bash.go:251-255`、`internal/mcp/proctransport.go` |
| **只读只有 MCP 有** | `--read-only` 定义在 `src/mcp/mod.rs:59`，CLI 没有等价开关；CLI 的“只读”只能靠不调写命令的自觉 | agent-desktop 源码 |

另外两条工程理由：

- **PowerShell 的 `@`**：ref 形如 `@s8f3k2p9:e8`，裸 `@` 在 PowerShell 是 splatting，CLI 每条都要单引号；MCP 传参不过 shell，没有这个失败模式。
- **上下文成本**：61 个工具在 yy 走网关只剩 2 个 schema（`list_tools`/`call_tool`）；CLI 要靠 `--help`/skills 发现命令。

**CLI 只有在四个条件同时满足时才成立**：

1. 关闭 `workspace_write` 沙箱，或给 `agent-desktop` 单独开一个非 Low 完整性的例外（yy 目前没有这个机制）；
2. 模型每条命令用单引号包 ref（裸 `@` 在 PowerShell 是 splatting）；
3. 只读靠 yy 侧的命令白名单（`snapshot/find/get/list-*`），而不是服务端开关；
4. 有一个跨调用活着的 daemon（yy 的 bash job 会杀掉它；只能靠 `bash_async` 守候或自建常驻载体，见路线乙）。

> 结论：**P0 用 MCP（`--read-only`，`--persistent`）；CLI 只在“沙箱关闭 + 有常驻载体”时作为备选**，不并行维护两套。

---

## 3. 关停原生桌面工具

### 3.1 清单

| 工具 | 处置 | 理由 |
|---|---|---|
| `desktop_windows` | **关** | `desktop_list-windows` 覆盖 |
| `desktop_focus` | **关** | `desktop_focus-window` 覆盖 |
| `desktop_mouse` | **关** | `desktop_click/drag/mouse-*` 覆盖且带 actionability |
| `desktop_keyboard` | **关** | `desktop_type/press` 覆盖且带 echo 校验 |
| `desktop_uia` | **关** | `desktop_snapshot/get/find` 覆盖且带 stale/ambiguous |
| `desktop_window` | **关** | `desktop_move/resize/minimize/maximize/restore/list-displays` 覆盖 |
| `desktop_clipboard` | **关** | `desktop_clipboard-*` 覆盖 |
| `desktop_screenshot` | **留** | yy 的截图走 shot store，**会作为图像附到当前 step**；agent-desktop 只回路径 |
| `desktop_procs` | **留** | agent-desktop 无进程管理等价物 |

### 3.2 配置字段（新增）

`internal/app/config.go:125` 的 `toolConfig` 加：

```go
// Desktop keeps yy's own desktop_* tools on; unset means on, so only an
// explicit false turns them off while agent-desktop serves the desktop.
Desktop *bool `json:"desktop,omitempty"`
```

```go
func (t toolConfig) desktop() bool { return t.Desktop == nil || *t.Desktop }
```

### 3.3 挂载点

`internal/app/agent.go:533`：

```go
if desktop.Supported() && a.cfg.Tools.desktop() {
    list = append(list, desktopTools(a)...)
}
```

### 3.4 设置项

在「设置 → General」加一个复选框「启用 yy 原生桌面工具（agent-desktop 接管时关闭）」，写入 `tools.desktop`。默认 true，保持旧行为。

> 注意：关停只是不挂工具，`internal/desktop` 仍编译进二进制（约 1,900 行，可忽略）；`policy.IsDesktopTool` 仍在，用于名字级红线。

---

## 4. MCP 参数红线（P0 预埋，P1 生效）

### 4.1 为什么必须在 `policy.Explain` 做

`approval.Mode.Decide`（`approval/approval.go:40`）第一步就是 `policy.Explain(name, argsJSON)`；`research.go:290`、`guard.go:41`、`caps.go:134`、`mcp/server.go:159` 也都走它。**改一处，全链路生效**（审批、守卫、能力检查、MCP 服务端）。

`policy` 不能 import `mcp`（`mcp/server.go` 已 import policy，会成环），所以用**字符串解析** `mcp__<server>__<tool>`。

### 4.2 解析流程

```go
// policy.Explain 开头
if p := explainMCP(name, argsJSON); p != nil {
    return p
}
```

`explainMCP` 分三种形态：

1. **直连工具**：`mcp__agent-desktop__desktop_type` → 工具名 `desktop_type`，参数原样。
2. **yy 网关**：`mcp__agent-desktop__call_tool`，参数 `{tool:"desktop_type", arguments:{...}}` → 解包后回到 1。
3. **agent-desktop compact 面**（若以后用 `mcp --compact`）：`desktop_act`/`desktop_observe`/`desktop_batch`，参数 `{command:"type", arguments:{...}}` → 映射成 `desktop_<command>`。

### 4.3 规则表

| 解包后的工具 | 读哪个参数 | 规则 | 复用 |
|---|---|---|---|
| `desktop_type` | `text` | 按“会被当命令执行的文本”查红线 | `explainText` |
| `desktop_press` | `combo` | 键位组合红线；`force:true` 额外拒绝 | `desktopChordRefusal` |
| `desktop_key-down` / `-up` | `combo` | 同上 | 同上 |
| `desktop_set-value` | `value` | 可选：按文本查（终端里设值≈输入） | `explainText` |
| `desktop_clipboard-set` | `text` | 可选：按文本查（随后可能粘贴进终端） | `explainText` |
| `desktop_sandbox-exec` | `arguments` | **P0 直接拒绝**（guest 命令执行） | 新 code |
| 任意工具带 `headed:true` | — | P1 起拒绝或强制走“桌面会话授权” | 新 code |

`force:true` 是 agent-desktop 用来“即使适配器判定为危险快捷键也发送”的开关（`PressArgs.force`）；yy 必须把它当作绕过意图，**拒绝而不是放行**。

### 4.4 组合键口径要补

现有 `desktopChordRefusal`（`internal/policy/desktop.go`）只认 `ctrl/control/alt/shift/win/meta/super`；agent-desktop 用 `cmd`、`lcmd/rcmd`、`lwin/rwin`、`lalt/ralt`、`lctrl/rctrl`、`lshift/rshift`。**必须先把这些别名加进解析**，否则 `cmd+r` 会漏过。

### 4.5 落点与预算

| 文件 | 改动 |
|---|---|
| `internal/policy/policy.go:174` | `Explain` 开头调用 `explainMCP` |
| `internal/policy/mcp.go`（新增） | 解析 + 规则分发（约 70–90 行） |
| `internal/policy/desktop.go` | 扩展修饰键别名 |
| `internal/archtest/testdata/budget.txt` | `internal/policy` 现 prod 1,683 / 预算 1,683、test 883 / 预算 883（**余量均为 0**，2026-12-19 复核）；新增文件与测试需同时上调 prod 与 test 预算并写 `#` 注释 |

### 4.6 必测用例

```go
// policy
Explain("mcp__agent-desktop__desktop_type", `{"text":"rm -rf ~"}`)        → 非 nil
Explain("mcp__agent-desktop__desktop_type", `{"text":"hello"}`)           → nil
Explain("mcp__agent-desktop__call_tool",
  `{"tool":"desktop_press","arguments":{"combo":"win+r"}}`)               → 非 nil
Explain("mcp__agent-desktop__call_tool",
  `{"tool":"desktop_press","arguments":{"combo":"cmd+r"}}`)               → 非 nil（别名）
Explain("mcp__agent-desktop__call_tool",
  `{"tool":"desktop_press","arguments":{"combo":"ctrl+c","force":true}}`) → 非 nil（force）
Explain("mcp__agent-desktop__call_tool",
  `{"tool":"desktop_click","arguments":{"ref_id":"@s1:e1"}}`)             → nil
```

---

## 5. 隐私：MCP 参数不能进审批标签与审计

现状：`approval.Call.Label()`（`approval/approval.go:196-204`）对 MCP 工具会拼上**参数前 100 字符**，而 `agent.go:819` 用 `call.Label()` 写审计、`approvallog.go:113` 把它写进 `approvals.json`。**`desktop_type` 的 text 可能是密码。**

P0 必须改：

```go
if server, tool, ok := mcp.ParseToolName(c.Name); ok {
    // 只留服务器与工具名；参数可能含密码/命令，不进标签、不进审计。
    return "mcp " + oneLine(server, 60) + " " + oneLine(tool, 100)
}
```

（如果确实需要“参数摘要”，只对白名单工具做，并先脱敏。）

---

## 6. 验收清单

| # | 步骤 | 期望 |
|---|---|---|
| 1 | `yy mcp list` | 出现 `agent-desktop`，command 为绝对路径 |
| 2 | 设置里勾选 Mount MCP tools | `/mcp` 显示已连接 |
| 3 | 问「列出当前窗口」 | 触发 `mcp__agent-desktop__list_tools` 审批，返回窗口列表 |
| 4 | 问「打开记事本截图」 | 只有只读工具；无 click/type |
| 5 | 红线单测 | §4.6 六条全过 |
| 6 | 关掉 `tools.desktop` | 工具列表里不再出现 `desktop_uia` 等 7 个，只剩 screenshot/procs |
| 7 | 审计 | MCP 调用有记录，且**不含**参数原文 |
| 8 | 停止会话 | agent-desktop 子进程随 Job Object 结束 |

---

## 7. 回滚

```powershell
# 1) 设置里取消 Mount MCP tools
yy mcp remove agent-desktop
# 2) 设置里重新打开「启用 yy 原生桌面工具」（tools.desktop=true）
# 3) 重启 yy
```

改动只涉及配置与 policy；`internal/desktop` 未删，回滚无数据风险。

---

## 8. 工作量与风险

| 项 | 估计 |
|---|---|
| MCP 注册与只读验证 | 0.5 天 |
| `tools.desktop` 开关 + 设置项 | 0.5 天 |
| 参数红线（解析/别名/测试/预算） | 1.5–2 天 |
| 标签与审计脱敏 | 0.5 天 |
| 合计 | **3–4 天** |

| 风险 | 说明 |
|---|---|
| npm shim 起不来 | 用原生 exe 或 `cmd.exe /c` 包裹 |
| 只读工具数可能 <15 | 若直连挂载，网关解析分支仍需保留（防御两种形态） |
| `headed` 参数 | P0 只读下 agent-desktop 强制 strict headless；P1 开放写时必须处理 |
| 审计参数泄密 | §5 必须与红线同批改，否则密码可能进 `approvals.json` |
| agent-desktop 版本漂移 | 锁定 1.4.x；升级前跑 §6 全清单 |
| 网关参数形态 | `call_tool` 的 `arguments` 是对象；若模型传字符串需在解析时容错 |

---

## 9. 未验证

1. **未安装 agent-desktop**：`.exe` 路径、`status` 输出、只读工具清单均未实测。
2. **只读模式的工具数量未知**：是否 <15（直连）或仍走网关，未跑 `tools/list`。
3. **yy 的 stdio 启动对原生 exe 的兼容性**：`procjob.Start` + kill-on-close 对 agent-desktop 的 helper 是否正常，未测。
4. **snapshot 大窗口耗时**：`--timeout 120` 是否够，未测。
5. **`desktop_set-value` 是否真的会执行命令**：语义写值一般不会，但终端模拟器行为未验证，故标“可选”。
6. **审计是否还有其他路径落参数**：只检查了 `Label`/`approvals.json`，未全量审计 MCP 调用链。

---

## 10. 复核补遗（2026-12-19，HEAD `2894f60` 对照源码）

- **§3 关停 7 个工具还漏了系统提示词**：`prompt.DefaultInstructions(web, desktop, ...)`（`internal/prompt/prompt.go:41-49`）在 `desktop=true` 时列出全部 9 个 `desktop_*` 工具名，`agent.go:324/327/332` 传的是 `desktop.Supported()`，不看新的 `tools.desktop` 开关。关掉 7 个后模型仍会被提示有 `desktop_uia` 等工具，需把生效开关传进去（或按实际挂载列表生成）。
- **§5 脱敏不止 MCP**：`internal/approval/labels.go:87` 的 `desktop_keyboard type <text>` 会把输入文本前 80 字符拼进标签，同样进审批标题、通知、审计与 `approvals.json`——原生桌面工具本来就有这条泄露路径，应与 §5 同批收紧。
- **§4.3 字段名以实测为准**：`combo`/`text`/`value`/`arguments`/`tool` 均未跑 `tools/list`；`desktop_press` 的键位字段若叫 `keys` 等别名，解析需同时兼容。
- **§4.5 预算**：`internal/policy` 的 prod/test 预算都已顶格（1683/883），新增 `mcp.go` 与测试必须带上调说明。
- **§2.4 的“CLI daemon 活不过一次调用”已有旁证**：同一 Job Object 机制在 playwright-cli 上实测（`open` 后 `job.Close()` → `list` 为空，见 `docs/2026-12-19-browser-use-research.md` §5.0）；“Low 完整性 bash 无法驱动 Medium 应用”（UIPI）仍只在源码/系统语义层，未实跑。

---

## 附录：与 P1 的衔接

P1 的“桌面会话授权”需要三样东西，本方案已预埋两样：

1. 参数红线（§4）——写操作开放后仍能拦 `win+r`/`rm -rf`/`force`。
2. 脱敏标签与审计（§5）——授权会话期间的动作可追溯但不泄密。
3. 待做：应用级授权（AUMID/exe 路径）+ 时限 + 只读/可写档位 + 配额。

参考：`docs/2026-12-19-deepseek-harness-computer-use.md` §2.4（应用授权）与 §6（P1 清单）。