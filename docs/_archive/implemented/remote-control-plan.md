# yy 远程接管方案：设计、安全与开发计划（方案 A：GUI 当宿主）

> status: implemented（P0–P3 代码与自动化验收完成；人工验收见 §11 未完成项） · date: 2026-12-20 · 基线：`HEAD 4131552` · 纪律：[`product-discipline.md`](product-discipline.md) · 安全：[`security.md`](security.md) · 相关：[`size-startup-mobile-research.md`](size-startup-mobile-research.md) §4
>
> 本文合并了原 `remote-bridge-design.md`（威胁模型、scope、协议细节）与 `remote-control-plan.md`（方案 A 开发计划、安全性评估与治理），是远程接管的唯一正文。范围：只做方案 A（桌面窗口进程当宿主，手机是视图）；方案 B（独立 `serve` 宿主、GUI 变客户端）不在本次范围，见 §10。现状数字一律以 [`generated/facts.md`](generated/facts.md) 为准，本文不手写。

## 0. 目标、非目标与场景

### 0.1 目标

| 档 | 能力 | 阶段 |
|---|---|---|
| 看 | 手机会话列表、会话内容、审批/提问卡片、桌面截图 | P1 只读 + 聊天；P2 截图与审批 |
| 控 | 手机下指令 → 桌面 agent 执行（`desktop_*` 控键鼠/UIA、workspace 内命令、写文件） | P2 |
| 连 | 同网段或 Tailscale 直连，桌面窗口进程即宿主，无云端依赖 | P1 |

### 0.2 非目标（明确不做）

1. **不做双向会话同步/离线聊天**：桌面是唯一权威；手机不提供离线聊天，也不合并历史（方案 A 下桌面视图实时同源，是因为桌面与手机看的是同一宿主进程里的同一会话）。
2. **不做多用户/团队共享**：一台桌面 = 一个所有者 + 若干已配对设备。
3. **不做公网中继**：云中转 P2 之后另评；公网暴露（端口映射/DDNS）列为不支持，异地用 Tailscale / WireGuard。
4. **不在手机上跑 yy 桌面 UI**：手机端是客户端（聊天/审批/提问/截图），不是三栏工作台的移植。
5. **不允许远程切到 Unsafe**：远程会话固定 `AskAll`，红线照旧。
6. **不做独立 headless `serve` 进程**：那是方案 B，见 §10。

### 0.3 验收故事与业界对照

**验收故事**：桌面开一个新对话 → 任务未完成 → 有事外出 → 手机接着聊、看任务进度、审批工具调用、看结果、继续发任务 → 回家后桌面窗口里就是完整历史（实时同步，不用重开、不用切会话）。

业界同构案例（均为「本机托管 + 手机窗口」）：Claude Code Remote Control（终端进程当宿主，终端/浏览器/手机交替发消息，权限弹窗推手机并挂起等待）、OpenAI Codex（ChatGPT 桌面 App 当宿主，手机续聊/审批）、Cursor Remote（本机 Agent + 手机接管、推送、保持不休眠）。共同点：**单一宿主拥有活会话；审批等人；防休眠；断线重连；历史只在宿主一处**。本方案逐条对齐。

### 0.4 待评审决策（D1–D9）

**已冻结（2026-12-20 评审通过：D1–D9 全部取 A）**，实现与验收以本表为准，变更需走 §6.3 变更控制。

| # | 决策点 | 选项 | 结论 | 影响面 |
|---|---|---|---|---|
| D1 | 审批超时与推送 | A：P1/P2 保持 300 s 超时 + P2 提供「不超时（等待回答）」选项，P3 评估 Web Push；B：把 Web Push 提前到 P2 | **A（已定）** | §5.3、R16、P2/P3 范围 |
| D2 | 锁屏/屏保后的桌面工具 | A：接受限制——锁屏后只保证文件/命令类工具，界面明确提示；B：引导用户不锁屏（防休眠不等于不锁屏） | **A（已定）** | R15、§9-3、界面提示 |
| D3 | `ask_user` 时机 | A：P1 远程回合屏蔽 `ask_user`，P2 双端同源转发；B：P1 就做同源 | **A（已定）** | §5.3、P1/P2 验收 |
| D4 | 远程工作区 | A：固定单工作区（默认 `~/.yy/workspace`，桌面选一个项目）；B：支持手机切换项目 | **A（已定）** | §3.1 决定 5、§5.2、P1 验收 |
| D5 | 证书与指纹 | A：自签 + 人工核对指纹，Tailscale HTTPS 作为推荐路径；B：P1 就要求 Tailscale HTTPS 或提前做原生壳 | **A（已定）** | §5.5、R4 |
| D6 | 手机断连语义 | A：断连只取消该设备这一票，桌面弹窗继续等；B：断连即拒绝 | **A（已定）** | §5.3、`remote-approval-deny` |
| D7 | 桌面弹窗的「记住/始终允许」 | A：远程回合在桌面弹窗也隐藏该选项与授权方式；B：保留 | **A（已定）** | §5.3、`remote-no-remember`、R5 |
| D8 | 协议字段冻结 | A：`client_msg_id`、`yy_turn` 的 `since` 游标与 `reset` 纳入 P0 冻结；B：后置 | **A（已定）** | §5.4、P0 验收 |
| D9 | 远程回合的桌面视图 | A：后台运行、不切桌面当前会话（侧栏标运行中/待审批）；B：自动切到该会话 | **A（已定）** | §5.2、P1 验收 |

## 1. 产品纪律准入审计（`product-discipline.md` §3 必答）

| 项 | 结论 |
|---|---|
| 目标漂移 | **模型可见面零变化**：不新增/改名/删除工具与组，不改 `internal/toolsurface`、提示词、默认面、schema 预算（`yy_ask`/`yy_turn`/`yy_approve`/`yy_screen` 是远程 MCP 客户端可见的工具，不进本地模型工具表）。**默认面**：远程能力默认关闭。**存储与协议**：新增 `~/.yy/devices.json` 与 `~/.yy/remote/tls.crt|key`（见 §5.1 配额/清理/签名/白名单）与一个默认关闭、仅存在于 GUI 进程内的监听端口，不新增后台常驻进程、不做云同步。**外壳密度**：不新增设置页与新弹窗——在 设置 › 安全 › 信任与记录 并入一张「远程接管」卡片（现有入口放得下：开关、监听、工作区、证书、超时、设备、配对码、待审批都在一屏内），桌面审批与提问复用现有弹窗。**依赖**：零新增第三方模块（`net/http`、`crypto/tls`、go-sdk 的 `NewStreamableHTTPHandler` 已在依赖内）；P0 不做二维码，避免引入 QR 库。 |
| 安全风险 | 新增网络输入面（HTTP / MCP Streamable HTTP / SSE）与远程审批入口。闸门：默认关；非环回监听强制 TLS；设备令牌只存哈希 + 签名文件；新设备默认只有 `read`+`chat`；`write`/`desktop` 只能由桌面端逐设备开启；远程会话固定 `AskAll`、不可切 `Unsafe`；远程回合不走常驻许可/已记住规则，桌面弹窗在远程回合也隐藏「记住/始终允许」；远程审批无「记住允许」；超时/宿主退出/无人可答 = 拒绝（手机断连只取消该端）；红线、沙箱、审批、审计照旧；远程工具面按 scope 过滤，远程只能访问桌面端固定的远程工作区。每条承诺在 `security.md` 加 `<!-- commitment:* -->` 锚点并配测试（§5.6）。 |
| 成本 | 代码约 1.5–2.5k 行含测试（`internal/remote` + app 接入 + PWA 静态页）；模型上下文/schema 成本 0；存储 `devices.json` 每设备 <1 KB、上限 32 台，不写工作区、不进快照；二进制增量主要是 handler 与远程协议代码（`net/http` 约 0.40 MB、`crypto/tls` 约 0.30 MB 已在现有 exe 内），预计 <0.5 MB，P1 落地实测。 |
| 删/并/下线清单 | ① 原 `remote-bridge-design.md` 合并进本文并删除（宿主形态统一为方案 A）；② 下线原设计里「P0 独立 headless `serve` 进程 + 会话锁互斥」路线，由方案 A 取代；③ 取消 `--allow-bash`/`--allow-desktop` 服务端总闸，统一为逐设备 scope；④ 取消「临时目录里的 PWA」，改为 `go:embed` 内嵌单页；⑤ `yy mcp serve`（stdio）保留不动，不与远程面合并。 |
| 结论 | **admit trimmed**：裁掉二维码（P0 不做）、Web Push 推送（P3 再评）、多会话并发调度（同一会话单写者，忙时排队/拒绝，见 §5.2）。 |

## 2. 现状与代码事实（2026-12-20 已逐条核对源码与依赖源码）

| 事实 | 证据 | 影响 | 核对 |
|---|---|---|---|
| 没有任何对外监听 | 全仓 `net.Listen` 仅出现在测试 | 需要新增监听 | ✓ `internal/`、`cmd/` 非测试代码无监听调用 |
| 服务端只有 stdio（客户端已支持 HTTP） | `internal/mcp/cli.go:434`（`&mcp.StdioTransport{}`）；客户端 `internal/mcp/client.go:254` 已用 `StreamableClientTransport` 连 `url` 型 MCP 服务 | 换 HTTP 传输即可复用，客户端那半套现成可参照 | ✓ 行号与行为一致 |
| `yy mcp serve` 已暴露 8 个工具与只读会话 | `internal/mcp/server.go:79/146/200`（`yy_read_file`/`yy_write_file`/`yy_edit_file`/`yy_search`/`yy_bash`/`yy_now`/`yy_list_sessions`/`yy_read_session`；`yy_bash` 仅在 `--allow-bash` 时挂载） | 工具面不用重写，按 scope 过滤即可 | ✓ 8 个工具名逐一吻合 |
| 该 server **无鉴权、无审批**，只写审计 | `internal/mcp/server.go:1-9`（包注释）、`internal/mcp/safety.go` | 直接暴露 = 公网 RCE，必须加鉴权与审批 | ✓ 包注释明说 "No approval dialog runs… adding an HTTP listener later must bring authentication" |
| 审批有现成注入点 | `internal/approval/bridge.go`（`Bridge.Ask func(ctx context.Context, call Call) Answer`） | 远程审批只需提供 `Ask` 实现 | ✓ 签名一致 |
| 审批模式 | `internal/approval/mode.go`：`Auto` / `AskAll`(默认 `approval.Default`) / `Unsafe` | 远程强制 ≥ AskAll | ✓ `approval.Default = AskAll` |
| 模型提问入口 | `internal/app/askuser.go`（`askUser`） | 远程回合的提问需要同源转发（§5.3） | ✓ 现有弹窗支持多选/折叠/自定义 |
| headless 内核可复用 | `internal/app/headless.go:38`（`runHeadless`），支持 `-p`、`--json`、`-c` | `yy_ask` 的底座 | ✓ 行号与参数一致 |
| 会话/审计/密封已就绪 | `internal/session`（会话锁 `lock.go` + `journal.go`）、`internal/transcript`（会话存储）、`internal/audit`、`internal/seal`（`seal.key` 由 DPAPI 保护，`SignFile`/`VerifyFile`） | 设备令牌可沿用密封存储 | ✓ 锁文件在 `%LOCALAPPDATA%\yy\locks`，会话存储在 `internal/transcript` |
| go-sdk 自带 HTTP 传输 | `mcp@v1.9.1/mcp/streamable.go:288`（`NewStreamableHTTPHandler`） | 传输层是接线而不是造轮子 | ✓ 版本与行号一致 |
| 桌面控制 9 个工具 | `internal/toolsurface/groups.go`（`desktop` 组，`RequiresWindows`） | 「控桌面」的执行面已存在 | ✓ 9 个，`RequiresWindows` |
| 终端库无 android/ios 产物 | mygo `plugins/terminal/mygo-plugin.json` | 手机端没有终端面板 | ✓ 仅 darwin/linux/windows 六产物 |

**部署形态约束**：宿主必须在**登录用户的交互会话**里运行（桌面工具依赖 Win32 窗口站/桌面），不能注册为 Windows 服务（Session 0 里 UI 自动化不可用）。方案 A 的窗口进程天然满足。

## 3. 架构（方案 A）

### 3.1 进程与数据流

```
手机 PWA（内嵌单页）
   │  HTTPS（Tailscale / 局域网 + TLS）· Bearer 设备令牌
   ▼
yy 窗口进程（宿主，托盘常驻）
   ├─ internal/remote：/pair  /mcp  /events  /healthz  + devices.json（seal 签名）
   ├─ 会话路由：yy_ask → 现有 conversation 管理器 → runTurn（同一 agent 循环、同一 transcript、同一会话锁）
   ├─ 审批与提问：askApproval / askUser 包装成「桌面弹窗 + 手机卡片」同源，任一端先答生效
   ├─ 事件：turn 的 onUpdate 同时喂桌面视图与远程订阅者（P2 SSE，断线用 Last-Event-ID 补）
   └─ 模型 / 工具 / 桌面 / 文件 / 审计（全部留在电脑上，模型面与提示词不变；远程只能进桌面端选定的远程工作区）
```

关键决定：

1. **宿主 = 窗口进程**。`yy` 已有「关窗口留托盘、单实例」（`internal/app/view.go` 的 `tray`）；远程服务默认不启动，在设置里打开后由同一进程监听。不新增进程、不新增系统服务。
2. **会话只有一个写者**。远程消息经 `Host` 接口回到 app 现有的会话管理器（`lockChat`/`ensureStore`/`runTurn`），桌面视图与手机读的是同一份内存状态与同一份 `transcript.json`；回家看到的不是“重新读盘的结果”，而是本来就同步的同一会话。
3. **审批与提问同源**。`askApproval`（`internal/app/approvaldialog.go`）与 `askUser`（`internal/app/askuser.go`）分别是工具审批与模型提问的唯一入口；包装后桌面弹窗照常出现，同时向已连接手机发卡片，先答先得，另一端自动关闭。
4. **远程面不碰模型面**。远程 MCP 工具面从 `internal/mcp/server.go` 的 `NewToolServer` 抽出的 scope 过滤复用（`yy_read_file`/`yy_search`/`yy_list_sessions`/`yy_read_session`/`yy_write_file`/`yy_edit_file`/`yy_bash`/`yy_now` + 新增 `yy_ask`/`yy_turn`/`yy_approve`/`yy_screen`），只挂在 `/mcp`，不注册到本地模型工具表；`yy_bash` 对远程设备等价于「有 `write` scope 才挂载」，stdio 的 `--allow-bash` 语义不变。
5. **远程只能进一个固定工作区**。卡片里选定「远程工作区」（默认 `~/.yy/workspace`）；远程会话列表、文件工具、`yy_ask` 新建会话都只在这个工作区内，`yy_ask` 不接受路径参数，手机不能探测或指定其他项目。

### 3.2 为什么是「MCP 传输 + 应用工具」，不是新协议

- 工具面（读/写/搜索/bash/会话）已经以 MCP 形式存在，换传输即可被任意 MCP 客户端或自研 App 调用。
- 聊天不是 MCP 的原生语义，因此用**一个非阻塞 `yy_ask` + 轮询 `yy_turn`（P2 起 SSE）**补上；流式（SSE）留到 P2，不阻塞 P0/P1。
- 审批/提问是「回合内挂起」语义，MCP 的请求-响应模型需要额外的 `yy_approve` 通道（§5.3、§5.4）；`yy_ask` 立即返回 `turn_id`，同一连接可以继续调 `yy_turn`/`yy_approve`，不依赖 Streamable HTTP 的并发语义。

### 3.3 与窗口版/历史形态的关系

| 形态 | 进程 | 说明 |
|---|---|---|
| 窗口版 | `yy` | 现有 GUI，同时是方案 A 的远程宿主；远程回合与桌面共用同一会话管理器 |
| 一次性 | `yy -p` | 不变，继续用于脚本/CI |
| `yy mcp serve` | stdio | 不变，保留给本地 MCP 客户端（`--allow-bash` 语义不变） |
| 独立 `serve`（方案 B） | `yy serve` | 不在本次范围（§10）；切换时必须保持「同一会话单一写者」 |
| 手机端 | PWA（内嵌） | 只是视图：配对、会话、聊天、审批/提问、设备 |

## 4. 模块与落点

### 4.1 新增 `internal/remote`（不 import `internal/app`）

| 文件 | 职责 |
|---|---|
| `server.go` | mux、TLS（最低 1.3）、监听绑定策略（默认 `127.0.0.1:8765`；非环回无证书拒绝启动）、CSP/`nosniff`/`no-store`、不开放跨源 CORS（保留 SDK 的 Origin 校验）、请求鉴权中间件（Bearer + `X-YY-Device` + 时间戳 ±60 s + nonce 防重放） |
| `protocol.go` | 事件、错误码、`yy_ask`/`yy_turn`/`yy_approve`/`yy_screen` 的请求/响应 JSON 类型（P0 冻结） |
| `pair.go` | 6 位一次性配对码（TTL 120 s、5 次失败锁 5 分钟；锁定期桌面可重新生成码并清零计数，防止被恶意锁死）、`POST /pair`（Ed25519 公钥验签，码一次性）、令牌签发（只存 SHA-256） |
| `devices.go` | `~/.yy/devices.json`（`yyhome` + `seal.SignFile`）：名称、公钥、令牌哈希、scopes、配对时间、最近在线（内存/节流落盘，不每次重签）；上限 32 台 |
| `approvals.go` | 待决审批队列、超时/宿主退出拒绝、手机断连只取消该端、事件、按 `device_id` 绑定回答方 |
| `events.go` | 每回合事件环形缓冲（`yy_turn` 轮询，缓冲淘汰时返回 `reset` 让客户端重新拉会话内容）与 SSE 订阅（`/events`，支持 `Last-Event-ID`） |
| `tools.go` | `yy_ask`/`yy_turn`/`yy_approve`/`yy_screen` 的 MCP 工具定义与 scope 过滤；按设备 scope 生成各自的工具集（`NewStreamableHTTPHandler` 的 `getServer` 按请求构造） |
| `host.go` | `Host` 接口：`Ask`、`Turn`、`Approve`、`AskUser`、`Screen`、`Sessions`、`Subscribe`——由 app 实现，remote 不反向依赖 app |
| `web/` | `go:embed` 手机单页（配对、会话、聊天、审批/提问、设备），严格 CSP、无内联脚本/样式、无外部 CDN，模型内容只经 `textContent` 渲染 |

### 4.2 app 侧改动（尽量小）

| 文件 | 改动 |
|---|---|
| `internal/app/config.go` | `remoteConfig{Enabled, Listen, Workspace, TLSCert, TLSKey, ApprovalTimeoutSeconds, KeepAwake}`，默认关；随 `config.json` 签名 |
| `internal/app/settingsio.go` | 保存设置时启停远程服务（`applyRemote`），与现有 `applyTheme`/`applyOpenAtLogin` 同级 |
| `internal/app/remotehost.go`（新） | 实现 `remote.Host`：按 `session_id` 找/建会话（只限远程工作区）→ 走 `runTurn`；把 `onUpdate` 广播给远程订阅者；`yy_screen` 复用现有桌面截图代码；远程回合的 `Bridge.Mode` 恒为 `AskAll` 且跳过常驻许可/已记住规则 |
| `internal/app/approvaldialog.go` | `askApproval` 包装为 `askApprovalRemote`：远程回合时同时发手机并保留桌面弹窗；**远程回合在桌面弹窗上也隐藏「记住/始终允许」与授权方式选项** |
| `internal/app/askuser.go` | `askUser` 同样双端同源转发（P2）：桌面提问弹窗 + 手机选项卡片，先答生效 |
| `internal/app/remotesettings.go`（新） | 设置 › 安全 › 信任与记录 的「远程接管」卡片：开关、监听地址、远程工作区、证书（默认自动生成自签，可填自定义路径）、审批超时、防休眠、配对码与倒计时（可重新生成）、设备列表（scope 开关、移除）、待处理远程审批、防火墙引导 |
| `internal/platform/*` | 防休眠（Windows `SetThreadExecutionState`，`ES_CONTINUOUS|ES_SYSTEM_REQUIRED`，在常驻线程调用；其他平台 no-op 并在界面注明）；无新依赖 |
| `internal/mcp/server.go` | 抽出可复用的工具注册与 scope 过滤（不改 stdio 行为、不改工具名；`allowBash` 参数保留给 stdio） |
| `internal/audit` | 复用现有事件类型并补 `remote.*` 细分（`remote.pair`/`remote.call`/`remote.approve`/`remote.deny`/`remote.revoke`），沿用脱敏 |

### 4.3 复用与规模

- 复用：`approval.Bridge.Ask` 注入点（`internal/approval` 不改）、`runHeadless` 的 agent 组装（`internal/app/headless.go` 抽出「按会话跑一轮」供 `-p` 与 `yy_ask` 共用，行为不变）、`NewToolServer` 的工具注册与 `workspaceRoot` 校验（`internal/mcp`）、`yyhome` + `seal`、现有桌面截图/桌面工具代码、现有审计与脱敏。
- 规模估算（非实测）：新包 1.5–2.5k 行含测试，改动 6 个既有文件；二进制增量预计 <0.5 MB（见 §1 成本）。

### 4.4 不做（本方案红线）

不改模型可见工具/提示词/默认面；不新增依赖；不做公网中继、多用户、云同步、Windows 服务、后台常驻进程；不允许远程切 `Unsafe`/改审批模式/改沙箱/改信任；远程审批没有「记住允许」；不允许 `0.0.0.0` + 无 TLS；不允许远程指定工作区或路径。

## 5. 关键机制

### 5.1 认证、配对与设备

**配对流程**

1. 桌面在 设置 › 安全 › 信任与记录 ›「远程接管」打开开关并保存：默认只绑 `127.0.0.1:8765`；要手机连，填局域网/Tailscale 地址 + 证书（默认自动生成自签，可填自定义）。卡片显示 `配对码 384-712（120 秒）` 与配对 URL `https://<ip>:8765/pair#code=…&fp=<证书指纹>`（`#` 后内容不进请求日志）。`<ip>` 必须是手机可达地址（局域网 IP 或 Tailscale 地址）；只绑 `127.0.0.1` 时只有本机能连。
2. 手机生成 Ed25519 密钥对（私钥存手机；PWA 阶段存浏览器存储，§9 原生壳再升级），`POST /pair`：`{code, name, pubkey, platform}`，请求体用私钥签名。
3. 宿主校验码（一次性、TTL 120 s、最多 5 次失败锁 5 分钟），登记设备，返回 `{device_id, token, scopes}`；码用后即废。
4. 令牌只存哈希（SHA-256）于 `~/.yy/devices.json`（`yyhome`，Windows 为 `%USERPROFILE%\.yy\devices.json`），文件用 `internal/seal` 的 `SignFile` 签名（`seal.key` 由 DPAPI 保护，防篡改；令牌本身只存哈希，没有明文可泄露）。
5. 每个请求：`Authorization: Bearer <token>` + `X-YY-Device: <id>` + 时间戳（±60 s）+ nonce（服务端内存窗口，有上限），防重放。

**作用域**

| scope | 允许 | 默认 |
|---|---|---|
| `read` | `yy_read_file`/`yy_search`/`yy_list_sessions`/`yy_read_session` | 开 |
| `chat` | `yy_ask`/`yy_turn`/`yy_approve` | 开 |
| `write` | `yy_write_file`/`yy_edit_file`/`yy_bash` | 关（桌面逐设备开） |
| `desktop` | `desktop_*`、`yy_screen` | 关（桌面逐设备开） |

新设备默认只读 + 聊天；写与桌面控制必须由**桌面上的人**在设置里逐设备打开（手机端不能自我提权）。scope 修改下一请求即生效。

**传输安全**：默认只绑 `127.0.0.1`；非环回地址必须同时有证书/私钥，否则拒绝保存/启动；推荐 Tailscale `100.x` 地址或 WireGuard 内网；公网端口映射列为不支持；`/healthz` 只回 `{ok, version}`，不含 workspace 路径与设备数。

**撤销**：桌面移除设备（或手机端「移除本设备」）→ 删除记录、断开该设备长连接、写审计；令牌立即 401。

**`devices.json`（新文件的四项交代）**

- **路径白名单**：仅 `~/.yy/devices.json`（`yyhome.Path`）与自动生成的自签证书/私钥 `~/.yy/remote/tls.crt`、`tls.key`（私钥 0600，不签名、可删除重生成，重生成后指纹变化需重新核对）；不写工作区、不进快照、不做项目级覆盖。
- **签名**：`seal.SignFile`/`VerifyFile`，未签名或签名不符时忽略文件并拒绝所有设备令牌（记审计）；文件不存在时按空设备列表启动（正常首启）。
- **配额**：最多 32 台，超出时拒绝新配对并提示先移除；单条只存哈希与元数据，不存明文令牌。
- **清理**：移除设备即删记录并断开长连接、写审计；配对码、nonce 窗口、事件缓冲均为内存态、有上限、随进程退出释放；「最近在线」先写内存、节流落盘，避免频繁重签文件。

### 5.2 会话与实时同步

- **`yy_ask` 非阻塞**：立即返回 `{turn_id, session_id}`，回合在宿主后台 goroutine 里跑，手机用 `yy_turn` 轮询（P1）或 `/events`（P2）拿事件——MCP 请求不阻塞等待审批，避免同一连接上无法并发 `yy_approve`。请求带 `client_msg_id`，宿主按会话去重，手机网络抖动重试不会把同一条消息发两遍。
- **会话串行队列**：桌面与手机共用同一条按会话的队列——当前回合 + 最多排队 1 条，再来的返回「忙碌」；同一会话永远只有一个写者（现有会话锁 `lockChat`/`ensureStore` 自然成立）。
- **远程回合在后台跑**：不强制切换桌面当前会话；侧栏标「运行中/待审批」，桌面切到该会话就看到同一回合；手机新建会话归到桌面选定的远程工作区（默认工作区则无项目），`yy_ask` 不接受路径参数。
- 回合事件（文本增量、工具调用/结果、审批/提问请求、回合结束）写入环形缓冲并广播：桌面视图直接更新；手机 P1 轮询 `yy_turn`（游标 `since`），缓冲淘汰时返回 `reset`，客户端重新拉取会话内容；P2 起改用 `/events` SSE（`Last-Event-ID` 补偿）。
- 回家：桌面窗口本来就是宿主视图，历史实时可见；即使期间窗口被关到托盘，重新显示时状态仍在同一进程内。

### 5.3 审批与提问

- **桌面弹窗始终存在**：远程回合的审批同时出现在桌面弹窗与手机卡片上，任一端先答生效，另一端自动收起；远程端只有「拒绝 / 允许一次」。
- **远程回合不走「记住」**：远程回合不查询常驻许可（standing）与已记住规则，每次调用都进 `Ask`；桌面弹窗在远程回合也**隐藏「记住/始终允许」与授权方式选项**（与外部工具的 never-remember 处理一致），否则桌面点一次「始终允许」就会让后续远程调用不再询问。
- **断连语义**：手机断连只取消该设备这一票（该端卡片收起），不影响桌面弹窗继续等待；**超时（默认 300 s，可配 60–900 s）、宿主退出、或到点无人回答 = 拒绝**。
- **绑定**：`yy_approve` 只接受发起该审批的设备令牌；待处理项在桌面卡片与托盘气泡列出（复用现有通知通道）；远程会话固定 `AskAll`，`Unsafe` 不可选。
- **提问（`ask_user`）同源**：远程回合里模型调用 `ask_user` 时，桌面提问弹窗与手机选项卡片同时出现（沿用多选、展开折叠、自定义输入），先答生效；超时按现有提问取消语义处理。P1 远程回合先**屏蔽 `ask_user`**（不挂给模型），P2 再改为双端同源转发。
- **事件示例**：

```json
{"type":"approval_request","id":"ap_7f3","turn":"turn_12","tool":"desktop_mouse",
 "summary":"click (812, 344) left","impact":"controls the screen","expires_in":300}
```

```json
{"type":"approval_answer","id":"ap_7f3","answer":"allow|deny","by":"device:phone-1","at":"2026-12-20T12:00:00Z"}
```

### 5.4 协议与工具面

**HTTP 面**

| 方法 | 路径 | 说明 |
|---|---|---|
| GET | `/healthz` | `{ok, version}`，不含敏感信息，可不鉴权 |
| POST | `/pair` | 配对，见 §5.1 |
| POST | `/mcp` | MCP Streamable HTTP（工具列表按设备 scope 过滤） |
| GET | `/events` | SSE：`text_delta`、`tool_call`、`approval_request`、`ask_user_request`、`turn_done`（P2；P0/P1 走 `yy_turn` 轮询） |
| GET/DELETE | `/devices[/<id>]` | 设备管理（仅桌面本地调用/管理员令牌，P1 由卡片调用） |

**工具面（现有 8 个之上新增；远程 MCP 客户端可见，不进本地模型工具表）**

| 工具 | 入参 | 出参 | scope |
|---|---|---|---|
| `yy_ask` | `{prompt, session_id?, client_msg_id?}` | `{turn_id, session_id}` | `chat` |
| `yy_turn` | `{turn_id, since?}` | `{events:[...], done, next, reset?}` | `chat` |
| `yy_approve` | `{approval_id, allow}` | `{ok}` | `chat`（按待决项 `device_id` 绑定，不能跨设备批准） |
| `yy_screen` | `{max_width?, format?}` | `{png_base64, width, height}`（≤200 KB，按 `max_width` 缩放，仍超限则报错） | `desktop` |

`yy_ask` 不接受 `mode` 参数（远程恒为 `AskAll`）；`yy_turn` 的 `since` 是上一页返回的 `next`，缓冲淘汰时 `reset=true`，客户端重拉会话内容。

### 5.5 网络与连通

**两条链路独立**：手机 ↔ 桌面 yy（控制面）与桌面 yy ↔ 模型 API（推理面）互不依赖——手机不需要能上公网也能控制桌面；只有桌面调模型通常要出网（Base URL 指向局域网 Ollama / LM Studio 时可全离线）。控制面**不需要公网、不需要公网 IP、不需要端口映射**。

| 方式 | 需要公网？ | NAT / 公网 IP | 延迟量级（推断，未实测） | 适用 | 方案 A 口径 |
|---|---|---|---|---|---|
| 同网段直连 `https://192.168.x.x:8765` | 不需要 | 不需要 | <5 ms | 同 Wi-Fi、手机热点 | **默认推荐**：设置里显式开启并填局域网地址 + 证书（默认自签）；配对 URL 带证书指纹供人工核对 |
| Tailscale / WireGuard `https://100.x.y.z:8765` | 协调/中继在公网，但不需要你的公网 IP | 打洞成功即直连 | 直连 20–40 ms；DERP 60–150 ms | 4G/5G、异地 | 绑定 `100.x` 地址；文档给「装、登录、看 IP」三步；可用其 HTTPS 证书免自签警告 |
| USB / ADB 反代（Android） | 不需要 | 不需要 | <2 ms | 调试、无 Wi-Fi | `adb reverse tcp:8765 tcp:8765`；iOS 无通用等价物 |
| 公网暴露（DDNS + 端口映射/反代） | 需要 | 需要 | 20–80 ms | 高级用户 | **不支持**：非环回无 TLS 拒绝启动；文档列为不做 |
| 云中继（P2 之后另评） | 手机与桌面都主动外连服务端 | 不碰 NAT | 取决于服务端 | 真正异地且不装 Tailscale | 不在本次范围，需独立安全评审 |

**协议口径**：HTTPS（TLS 1.3）上的 MCP Streamable HTTP（JSON-RPC），默认端口 8765；`POST /pair` 换 Bearer 令牌，每请求 `Authorization` + `X-YY-Device` + 时间戳 ±60 s + nonce；P0/P1 轮询 `yy_turn`，P2 上 SSE `/events`（PWA 用 `fetch()` 读流并手动带鉴权头与 `Last-Event-ID`，**不用 `EventSource`**——它不能设请求头；服务端不接受 query 里的令牌）；不做 mDNS（Windows 默认没有），配对 URL 直接带 `https://<ip>:8765/pair#code=…&fp=…`；会话只在桌面，手机只持有令牌与当前回合缓存。

**自签证书与指纹**：浏览器/PWA 的 JS 无法读取或固定 TLS 证书指纹，`fp` 只用于**人工核对**（与浏览器证书警告里显示的指纹对照，并在卡片与手机上展示同一指纹）；免警告、免核对的做法是用 Tailscale 提供的 HTTPS 证书或用户自己的受信证书。

**本机约束（2026-12-20 实测/查证）**

| 约束 | 实测结果 | 落法 |
|---|---|---|
| Windows 防火墙 | Domain / Private / Public 三 profile 均启用，入站默认 `NotConfigured`（阻止）；当前无任何 yy 规则 | 首次开启非环回监听时在卡片里提示放行，并提供「添加防火墙规则」按钮：只加 Private profile、`RemoteAddress=LocalSubnet`（或用户填的子网），**不自动放行 Public** |
| 多网卡 | 本机同时有 `192.168.1.3`、`192.168.20.166` 两个有线地址，另有 WLAN `192.168.54.170` 与 VMware / vEthernet / singbox_tun 虚拟网卡 | 卡片里列出本机非环回 IPv4 让用户选监听地址（或 `0.0.0.0` + 防火墙限子网）；配对 URL 用所选地址，不自动取第一块网卡 |
| 端口 8765 | 实测可 bind（空闲） | 默认端口；被占用时保存报错并提示换端口 |
| iOS | 首次访问局域网弹「本地网络」权限 | PWA 连接失败时给出「检查本地网络权限 / 证书指纹 / 是否同一网段」的分步提示 |
| Android 9+ | 默认禁明文 HTTP | 只提供 HTTPS；PWA 对证书不受信/混合内容给出明确提示，不用 `usesCleartextTraffic` 绕 |
| 手机热点 | 桌面连手机热点后同网段，流量不耗移动数据 | 无 Wi-Fi 时的零公网方案，文档给步骤 |

**未验证**（P1/P3 手测补齐）：同网段真实往返时延、Tailscale 打洞成功率与中继延迟、iOS 本地网络权限被拒后的具体报错、Android 自签证书在 PWA 下的接受度、双网卡选错时的行为（本机只有一台设备）。

### 5.6 安全承诺锚点（`security.md` 新增，配 `TestSecurityCommitments` 检查）

| 锚点 | 承诺 |
|---|---|
| `remote-default-off` | 远程服务默认关闭，只有设置显式开启后才监听 |
| `remote-tls-required` | 非环回监听必须 TLS，否则拒绝启动/保存 |
| `remote-no-unsafe` | 远程会话固定 `AskAll`，远程无法切 `Unsafe` 或改安全设置 |
| `remote-no-remember` | 远程回合的审批没有「记住允许」：不走常驻/已记住规则，桌面弹窗也不提供「记住/始终允许」 |
| `remote-approval-deny` | 审批超时、宿主退出或无人回答都按拒绝处理；手机断连只取消该端，不阻断桌面回答 |
| `remote-token-hash` | 令牌只存 SHA-256 哈希，`devices.json` 签名，撤销即 401 |

## 6. 安全性评估与治理

远程面是 yy 第一个对外监听端口，安全评估与治理按「评估 → 登记 → 门禁 → 演练 → 应急」闭环写进每个阶段；承诺的唯一正文仍是 [`security.md`](security.md)，本文只列方案 A 特有的评估项、风险登记与治理规则。

### 6.1 评估范围与方法

- **保护对象**：桌面会话与 `transcript.json`、模型 API 密钥（`auth.json`）、工作区文件、桌面控制（Win32 键鼠/UIA/截图）、审批决策、设备令牌与设备私钥、配对码、审计日志、`devices.json` 与 `~/.yy/remote/tls.key`。
- **信任边界**：手机（不可信网络、可能丢失）、局域网 / Tailscale（传输通道）、GUI 宿主进程（可信计算基）、模型输出与抓取内容（不可信数据）、远程 MCP 客户端（只信任其令牌与 scope）。
- **方法**：STRIDE 威胁建模 → 攻击面清单 → 滥用用例/红队测试（每阶段）→ 依赖与构建审查（零新依赖）→ 代码评审门禁（`risk_tier.py` high 必人审）→ 发布前安全检查单。
- **节奏**：P0 设计评审（威胁模型 v1 通过才开工 P1）→ P1 攻击面测试 → P2 审批/scope 红队 + 6 条承诺锚点全覆盖 → P3 推送/二维码/多设备复评 → 之后每次新增端点、工具、scope、字段或依赖都重跑本节。

### 6.2 风险登记（方案 A）

| # | 威胁 / 场景 | 等级 | 缓解（阶段） | 残余风险 | 验证 |
|---|---|---|---|---|---|
| R1 | 同网段未授权设备扫到 8765 并调用 | 中 | 默认只绑 `127.0.0.1`；开启后 Bearer 令牌 + 设备绑定；`/healthz` 只回 `{ok, version}`（P1） | 已配对设备的令牌被盗用（见 R3） | 未授权请求 401 测试；默认不监听测试 |
| R2 | 配对码暴力、重放、过期码复用 | 中 | 6 位一次性码、TTL 120 s、5 次失败锁 5 分钟（锁定期桌面可重新生成码并清零计数，避免被恶意锁死）、nonce + 时间戳 ±60 s、码用后即废（P1） | TTL 内同网段猜测（仅 5 次机会，概率可忽略） | 锁定/过期/重放/一次性测试 |
| R3 | 手机丢失或被攻破 | 高 | 逐设备令牌可撤销（立即 401 + 断连）、默认最小 scope（`read`+`chat`）、逐次审批、远程无「记住」、审计可追（P1/P2） | 丢失到撤销之间的窗口 | 撤销测试；审计含 `device_id`/IP/工具 |
| R4 | 中间人（伪造 Wi-Fi / ARP 欺骗） | 中 | 非环回强制 TLS 1.3；配对 URL 与卡片展示证书指纹 `fp` 供人工核对；推荐 Tailscale HTTPS 免核对（P1） | 浏览器/PWA 无法固定指纹，用户忽略证书警告即失效；自签证书管理不当 | 非环回无证书拒绝测试；真机抓包确认 TLS；指纹展示一致性测试 |
| R5 | `yy_bash` / `desktop_*` 变远程 RCE | 高 | `write`/`desktop` scope 默认关且只能桌面端逐设备开；每次审批；远程回合跳过常驻/已记住许可且桌面弹窗隐藏「记住/始终允许」；红线与沙箱照旧；远程固定 `AskAll`（P2） | 用户在手机连续点「允许一次」 | 红队用例矩阵；无 `Unsafe` 接口断言；带常驻许可时远程仍询问的测试 |
| R6 | 提示注入诱导模型在远程回合调危险工具 | 中 | 既有策略层 + 审批为最后闸门；审批卡片必须展示工具名、脱敏参数摘要、影响（P2） | 用户误点允许 | 审批卡片字段测试；注入样例走查 |
| R7 | 远程提权（改 scope/模式/沙箱/信任、配对新设备、改设置） | 高 | 远程 MCP 工具面不含任何设置类工具；`yy_approve` 绑定 `device_id`；远程不能切 `Unsafe`；scope 只能桌面端改（P1/P2） | 桌面端本机用户主动放开 | 接口层断言：远程无设置入口 |
| R8 | 令牌/密钥泄露（文件被读） | 中 | 令牌只存 SHA-256 哈希、明文只在配对响应出现一次、`devices.json` 签名、设备私钥只在手机（P1） | 进程内存中的令牌 | 文件内容断言无明文；篡改文件失效测试 |
| R9 | 重放、时钟漂移导致误拒或重放 | 低 | 时间戳 ±60 s + nonce 窗口（内存、有上限）；时钟漂移返回明确错误码（P1） | 手机时间被手动改 | 重放/过期请求测试 |
| R10 | 资源耗尽（大请求、大截图、长回合、海量连接） | 中 | 请求体上限、`yy_screen` ≤200 KB、事件环形缓冲有上限、单会话单回合排队、连接数上限、请求超时（P1/P2） | 同网段刷 `/healthz` | 上限与超时单测 |
| R11 | 宿主崩溃/退出/更新中断远程回合 | 中 | 断连/退出 = 审批拒绝；会话在 `transcript.json`；重启后设备仍有效（`devices.json`）；回合标记中断（P1/P2） | 进行中的回合丢失部分输出 | 退出/重启测试 |
| R12 | 手机端 PWA 令牌存储与证书风险 | 中 | 严格 CSP、无外部资源、模型内容只经 `textContent`；令牌存 PWA 存储并写明弱于原生 Keychain（P1，§10 原生壳再升级） | 手机浏览器被攻破可读存储 | CSP 测试；页面不用 `innerHTML` 渲染模型内容 |
| R13 | 供应链与依赖 | 低 | 零新依赖；P3 若引入 QR 库须过许可/体积/供应链审查并更新 `THIRD_PARTY_NOTICES`（P3） | 既有依赖 CVE | 依赖清单复核 |
| R14 | 隐私与数据外流 | 低 | 无云中继；审计沿用脱敏；`devices.json` 仅本机 `~/.yy`（全程） | 用户自行映射公网（文档不支持） | 审计脱敏测试；无外连断言 |
| R15 | 桌面锁屏/屏保后 `desktop_*` 与 `yy_screen` 失效（安全桌面不允许 UIA/输入/截图） | 中 | 明确告知：锁屏后只能保证文件/命令类工具；远程回合遇到桌面工具失败时把错误如实回给模型与手机（P2） | 用户以为锁屏也能点桌面 | 手测：锁屏前后各跑一次 `desktop_screenshot`/`desktop_mouse` 并记录结果 |
| R16 | 手机后台无推送导致审批在 300 s 超时 | 中 | P1/P2 打开应用时实时可见；P3 评估 Web Push；P2 起可把超时设为「不超时（等待回答）」（设置项上限放宽） | 应用在后台时依赖用户主动打开 | 后台/锁屏场景手测；超时配置测试 |

**红线**：任何情况下不允许非环回监听 + 无 TLS 的组合；不允许远程把模式切到 `Unsafe` 或改沙箱/信任；不允许对远程回合的 `desktop_*`/写/命令提供「记住允许」；不允许远程指定工作区或越出远程工作区；不允许把设备令牌明文落盘。

### 6.3 治理规则

- **所有权**：远程面安全由改动作者负责，合入由作者以外的人审（`risk_tier.py` 把 `internal/approval`、`internal/archtest`、`docs/registry.json` 等列为 high；`internal/remote` 归 medium，但碰审批包装的 PR 按 high 走人审）。承诺正文只在 `security.md`，锚点 + `TestSecurityCommitments` 是唯一裁判。
- **三道闸**：① 设计闸——本方案与 §6.2 风险登记评审通过才开工 P1；② 代码闸——每个 PR 的 `Product discipline audit` 四项 + 新增/变更锚点的测试 + §6.2 对应行的验证；③ 发布闸——P2 结束前完成 §6.4 安全验收单，未过不发布。
- **变更控制**：任何新增远程端点、工具、scope、配置字段、推送通道或依赖，必须同 PR 更新 `security.md` 锚点与测试、§6.2 风险登记与红线；缺一项按「文档承诺」漂移轴拒绝合入。
- **默认值基线（不可漂移，测试钉住）**：远程默认关；默认只绑 `127.0.0.1`；非环回强制 TLS；新设备仅 `read`+`chat`；远程 `AskAll`；远程回合不走常驻/已记住许可、无「记住允许」；审批超时 300 s；`devices.json` 上限 32 台且签名；远程工作区固定（默认 `~/.yy/workspace`，不能由手机指定）；审计全开。
- **运行期治理**：审计新增 `remote.pair`/`remote.call`/`remote.approve`/`remote.deny`/`remote.revoke`，进现有审计与设置页「审计日志」；卡片与托盘展示在线设备、待处理远程审批；设备列表显示最近在线并可一键撤销；kill switch 就是设置里的总开关（关掉即停止监听并断开全部连接）。
- **应急响应（Runbook）**：手机丢失 → 设置 › 安全 › 远程接管 移除该设备（立即 401 + 断连）→ 看审计 → 需要时关闭总开关；怀疑令牌泄露 → 移除全部设备 + 关总开关 + 必要时轮换模型 API 密钥；发现高危漏洞 → 先关远程总开关止血，再修复并补锚点测试与发版说明。
- **演练与复查**：P1、P2 各做一次「未授权访问 / 撤销 / 超时拒绝」演练，结果记入 `handover-log.md`；每季度或每次新增 scope/端点时复查 §6.2。

### 6.4 分阶段安全验收

| 阶段 | 必须通过 | 证据 |
|---|---|---|
| P0 | 威胁模型与 scope 表评审通过；零新依赖确认 | 评审记录；`go.mod` 无变更 |
| P1 | 默认不监听、未授权 401、配对锁定、令牌哈希、TLS 强制、撤销即 401、审计字段、`devices.json` 篡改失效 | `internal/remote` 测试 + 真机一次 |
| P2 | 审批同源/超时/宿主退出拒绝、远程回合绕过常驻许可且桌面弹窗隐藏「记住/始终允许」、手机断连不阻断桌面回答、`ask_user` 双端同源、远程无 `Unsafe`、scope 过滤、截图上限、6 条锚点全覆盖、抓包确认 TLS | `TestSecurityCommitments` + 红队用例 + 真机抓包记录 |
| P3 | 推送/二维码/多设备复评；Tailscale 加密与热点连通确认；新增依赖审查记录 | 复评记录；`THIRD_PARTY_NOTICES`（若有变更） |

## 7. 阶段目标与验收标准

| 阶段 | 目标 | 工作量 | 依赖 |
|---|---|---|---|
| P0 契约与骨架 | 冻结 `Host` 接口、事件/协议类型、scope 表；文档与门禁登记 | 0.5–1 天 | 无 |
| P1 最小闭环 | 设置开关 + 配对 + 设备令牌 + 只读会话 + 聊天 + 实时同步（PWA 轮询） | 3–4 天 | P0 |
| P2 审批与控制 | 远程审批/提问（同源、挂起、超时拒绝）+ `write`/`desktop` scope + `yy_screen` + SSE | 3–4 天 | P1 |
| P3 打磨 | 二维码（可选，先评审依赖）、推送评估、多设备只读跟随、断线补偿、Tailscale/热点实测 | 2–3 天 | P2 |

### P0 · 契约与骨架（0.5–1 天）

任务：写 `internal/remote/host.go` 的 `Host` 接口与 `protocol.go` 事件/错误码（含 `client_msg_id`、`since`/`next`/`reset`）；确定 scope→工具映射表；`internal/remote` 空实现 + 单测占位；`budget.txt` 为新包预留并写 `#` 注释；本文登记进 `registry.json` 与 `docs/README.md`。

验收：
- [ ] `Host` 接口与事件协议经评审并写入本文 §4.1/§5.4；scope 表与 `internal/mcp/server.go` 现有 8 个工具逐一对应。
- [ ] §6.2 风险登记与威胁模型 v1 评审通过；§0.4 的 D1–D9 有结论；零新依赖（`go.mod`/`go.sum` 无变更）；§6.4 P0 安全验收项有评审记录。
- [ ] `go build ./...`、`go test ./internal/archtest -count=1` 绿；新文档 D6/D7/D12 通过。
- [ ] 模型可见面零变化：`TestDefaultSurfaceBudget`、`TestToolSurfaceMatrix`、`facts.md` 无需更新。

### P1 · 最小闭环（3–4 天）

任务：`remoteConfig` + 设置卡片（开关/监听地址选择/远程工作区/证书（默认自动生成自签，可填自定义）/超时/防休眠/防火墙引导/配对码重新生成）；`pair.go`/`devices.go`/鉴权中间件；`/healthz`、`/pair`、`/mcp`（`read`+`chat` scope：现有只读工具 + `yy_ask`/`yy_turn`）；`remotehost.go` 接入会话管理器与 `runTurn`（`yy_ask` 非阻塞、`client_msg_id` 去重、远程工作区限制、P1 远程回合屏蔽 `ask_user`）；PWA 配对/会话/聊天/设备页（含连接失败的分步提示）；`security.md` 加 P1 已成立的 3 条锚点（`remote-default-off`、`remote-tls-required`、`remote-token-hash`）+ 测试。

验收（自动化测试 + 一次真机手测）：
- [ ] **默认关**：新配置启动后端口未监听；设置里打开才监听，且默认仅 `127.0.0.1`；填非环回地址但不给证书 → 保存被拒并提示；端口被占用时保存报错并提示换端口。
- [ ] **同网段连通**：显式填局域网地址 + 证书（或自动生成自签）后，手机访问 `/healthz` 200 并完成配对；卡片展示证书指纹供人工核对；防火墙未放行时卡片提示并可一键添加规则（仅 Private + `LocalSubnet`，不碰 Public）；多网卡时配对 URL 用所选网卡的地址。
- [ ] **客户端提示**：iOS 本地网络权限被拒、Android 明文/证书不受信、不在同一网段时，PWA 显示对应分步提示而不是静默失败。
- [ ] **配对**：错码 5 次锁定 5 分钟（桌面可重新生成码并清零计数）；正确码换到 `{device_id, token}` 且码立即作废；`devices.json` 只有 SHA-256 哈希且签名有效；手改文件后签名校验失败、设备令牌全部失效并写审计。
- [ ] **场景脚本**：桌面新建会话并发送一条 → 手机配对后看到该会话 → 手机发消息 → **桌面视图不刷新、不重开即出现用户消息与 yy 回复** → 桌面再发一条 → 手机看到 → 手机断网 30 s 重连后历史与进行中回合完整；同一 `client_msg_id` 重试不产生两条消息。
- [ ] **工作区**：手机会话列表与文件工具只看到远程工作区；`yy_ask` 传路径参数被忽略/拒绝；访问其他项目路径被拒绝。
- [ ] **scope**：`read`+`chat` 设备看不到 `yy_write_file`/`yy_edit_file`/`yy_bash`，直接调用返回拒绝；桌面端会话列表、回合内容与手机一致。
- [ ] **撤销**：移除设备后旧令牌立即 401，长连接断开；审计含 `device_id`、IP、工具名（脱敏）。
- [ ] **防休眠**：远程连接存在或远程回合运行中阻止系统休眠（单测 + 手测各一次）。
- [ ] 门禁：`go test ./internal/remote ./internal/app -count=1`、`internal/archtest` 绿；`budget.txt` 与 `facts.md` 已更新。

### P2 · 审批与控制（3–4 天）

任务：`askApprovalRemote`（桌面弹窗 + 手机卡片同源，先答生效；远程回合跳过常驻/已记住许可，桌面弹窗隐藏「记住/始终允许」与授权方式）；`askUser` 远程双端同源（并解除 P1 的 `ask_user` 屏蔽）；`approvals.go` 队列、超时/宿主退出拒绝、手机断连只取消该端、`yy_approve` 设备绑定；`write`/`desktop` scope 逐设备开关与工具挂载过滤；`yy_screen`（≤200 KB PNG、坐标一致）；`/events` SSE（PWA 用 `fetch()` 读流、手动带鉴权头与 `Last-Event-ID`，不用 `EventSource`）+ 轮询兜底；PWA 审批/提问卡片（倒计时、影响说明、拒绝/允许一次；单选/多选/自定义输入）与截图展示；`security.md` 补齐 `remote-no-unsafe`、`remote-no-remember`、`remote-approval-deny` 锚点与检查。

验收：
- [ ] **审批同源**：手机触发 `yy_bash`/`desktop_mouse` → 桌面弹窗与手机卡片同时出现 → 手机点「允许一次」→ 执行并落审计；手机点拒绝 → 不执行；桌面点允许同理；两端同时点只有先到的生效，另一端自动收起；桌面弹窗在远程回合不显示「记住/始终允许」。
- [ ] **不走常驻许可**：桌面端预先配置 `write_file` 的常驻许可（或已记住）后，远程回合的 `write_file` 仍弹审批（桌面 + 手机），测试断言 `Ask` 被调用。
- [ ] **超时与断连**：测试配置 2 s 超时 → 拒绝；审批中杀手机连接 → 手机卡片收起，**桌面弹窗仍可回答**；无人回答到超时或宿主退出 → 拒绝；远程端界面没有「记住/始终允许」选项，接口层传该参数被忽略。
- [ ] **提问同源**：远程回合模型调用 `ask_user` → 桌面提问弹窗与手机选项卡片同时出现（多选/自定义可用）→ 任一端回答后回合继续；无人回答按现有取消语义处理。
- [ ] **模式**：远程会话的审批模式恒为 `AskAll`；没有任何接口能把它切到 `Unsafe` 或改沙箱/信任（测试断言）。
- [ ] **scope 即时性**：桌面端开/关某设备的 `write`/`desktop`，下一请求即生效；`write` 设备看不到 `desktop_*`；`desktop` 设备才能调 `yy_screen`。
- [ ] **截图**：`yy_screen` 返回 PNG ≤200 KB，截图内十字标记坐标与桌面一致（自动化校验）。
- [ ] **承诺锚点**：`TestSecurityCommitments` 对 6 条锚点全部有检查且绿；`docs/security.md` 新增「远程面」一节。
- [ ] **安全验收单**：§6.4 P2 各项通过——红队用例（越权/重放/伪造指纹/注入样例）有记录，真机抓包确认 TLS 1.3 与证书指纹一致；P1/P2 各做一次「未授权访问 / 撤销 / 超时拒绝」演练并记入 `handover-log.md`。
- [ ] **真机走查**：iOS/Android 各一台，经 Tailscale 完成「桌面开局 → 外出续聊/看进度/审批/看结果/继续派任务 → 回家桌面看到全部历史」。

### P3 · 打磨（2–3 天，可按需裁）

任务：二维码图形（P1 先用 URL 文本 + 6 位码手输；P3 再上图形，先评审：自研 QR 或引入依赖并更新 `THIRD_PARTY_NOTICES`）；Web Push 评估（需 HTTPS + Service Worker，自签证书场景的降级路径）；多设备同时连接（同一会话单写者，其余只读跟随）；SSE 重连补偿与事件序号；会话列表实时更新；Tailscale 与手机热点的实测（打洞成功率、直连/DERP 延迟、热点同网段连通），把结果回写 §5.5。

验收：
- [ ] 二维码内容含地址、一次性码与证书指纹，手机扫码后与手输结果一致；未引入未登记依赖。
- [ ] Tailscale（打洞直连与 DERP 中继）与手机热点各完成一次端到端回合，记录延迟量级并回写 §5.5「未验证」。
- [ ] 两台手机同时在线：A 发消息时 B 只读跟随并实时看到同一回合；A 断线 30 s 重连补齐不漏事件。
- [ ] 推送（若做）：后台收到审批/完成通知，点击回到对应会话；自签证书下明确降级为应用内提示。
- [ ] 全量回归：`go test ./... -count=1 -timeout 20m` 绿；`YY_GOLDEN=1 go test ./internal/app -run '^TestGolden$' -count=1` 若窗口有改动则更新基线并说明。

## 8. 门禁与纪律（每个 PR 必过）

| 门禁 | 命令 / 检查 | 期望 |
|---|---|---|
| 格式与静态检查 | `gofmt -l internal/ cmd/`、`go vet ./internal/... ./cmd/...` | 空 / 无输出 |
| 构建 | `go build ./...`、`GOOS=linux go build ./...` | 通过 |
| 架构门禁 | `go test ./internal/archtest -count=1` | 全绿（含 D0–D13、`TestProductCoreGate`、`TestSecurityCommitments`、预算） |
| 专项测试 | `go test ./internal/remote ./internal/app -count=1` | 全绿 |
| 全量测试 | `go test ./... -count=1 -timeout 20m` | 全绿（或说明未跑原因） |
| 数字与预算 | 代码/测试数变化时 `YY_FACTS_UPDATE=1 go test ./internal/archtest -run TestDocsFacts -count=1`；`budget.txt` 同次更新并写 `#` 注释 | 一致 |
| 窗口改动 | `YY_GOLDEN=1 go test ./internal/app -run '^TestGolden$' -count=1` | 基线更新并人工过目 |
| 文档 | `registry.json` + `docs/README.md` 登记（D6/D7/D12）；active 文档不手写现状数字（D13）；相对链接存在（D9） | 通过 |
| 产品纪律 | PR 模板 `Product discipline audit` 四项（Goal drift / Security risk / Delete-merge-retire / Verdict）+ `Acceptance criteria` 表 + `Verification evidence` | 无占位符、无空项 |
| 安全验收 | 按 §6.4 对应阶段逐项通过；新增/变更承诺锚点同 PR 更新 `security.md` 文字、锚点与 `TestSecurityCommitments`；新增端点/工具/scope/依赖同 PR 更新 §6.2 与红线 | 无缺项 |
| 风险分级 | `python scripts/auto-pr/risk_tier.py --worktree` | 碰 `internal/approval`、`internal/archtest`、`docs/registry.json` 等为 **high**，必须由人合入，不自动合并；`internal/remote`、`internal/app` 为 medium |

每阶段收尾：更新 [`handover.md`](handover.md) 的下一步与门禁命令；不新增未登记文档。

## 9. 风险与未验证

1. PWA 在自签证书下的安装与 Service Worker（推送、离线壳）受限；Tailscale HTTPS 场景需实测。
2. 手机锁屏/切后台后 PWA 的 SSE/轮询被系统挂起：P1/P2 只保证打开应用时实时，后台通知依赖 P3 推送或未来的原生壳；无推送时 300 s 审批超时可能在外出场景误拒（见 §6.2 R16，评审时决定是否在 P2 提供「不超时」选项或把推送提前）。
3. **桌面锁屏/屏保后** `desktop_*` 与 `yy_screen` 可能整体失效（安全桌面不允许 UIA/输入/截图）：锁屏期间只能保证文件/命令类工具；需在 P1/P2 手测并把限制写进文档与界面提示（见 §6.2 R15）。
4. 防休眠的耗电与策略差异（电源计划、现代待机）需在目标机器手测；防休眠不等于不锁屏。
5. 远程 MCP 会话内 `yy_ask` 已定为非阻塞（立即返回 `turn_id`），但 Streamable HTTP 同一会话并发调用 `yy_turn`/`yy_approve` 的兼容性仍需实测。
6. 桌面 `desktop_*` 工具在 GUI 进程内与现有行为一致，但远程触发时的 UIA/DPI 场景未逐一覆盖。
7. 二进制与内存增量（内嵌 PWA + HTTP/TLS 复用）在 P1 落地时实测并回写。
8. 原生 iOS/Android App（复用 mygo 移动能力）未开工；P1/P2 用 PWA。

## 10. 后续（另评，不在本次）

方案 B（独立 `serve` 宿主、GUI 变客户端）、原生 mygo 手机 App、公网中继、多用户——等方案 A 落地并跑通真实使用后再评估；切换时必须保持「同一会话单一写者」。

## 11. 实施进度（2026-12-20）

**状态**：P0 完成；P1 完成；P2 代码与自动化验收完成（真机走查、抓包与演练记录待人工执行）；P3 完成「多设备只读跟随 + SSE 重连补偿」，其余（二维码、Web Push、Tailscale/热点实测、会话列表实时推送）待评审或人工；**Android 客户端（`mobile/`，原生 MyGo 应用「yy 远程」）已出 0.2.0 APK 供真机测试**。门禁：`internal/archtest`、`internal/remote`、`internal/remoteclient`、`internal/app`、`mobile` 测试全绿（`go test ./internal/archtest -count=1`）。

**已完成（均有测试）**

- `internal/remote`：`server.go`/`tls.go`/`handlers.go`（默认 `127.0.0.1:8765`、非环回强制 TLS 或自动生成自签、TLS 1.3、安全响应头）、`pair.go`（6 位码、120 s、5 次锁 5 分钟、重新生成清零、码一次性、Ed25519 验签）、`devices.go`（`~/.yy/devices.json` 只存 SHA-256 哈希、`seal.SignFile` 签名、32 台上限、篡改即忽略全部设备）、鉴权（Bearer + `X-YY-Device` + 时间戳 ±60 s + nonce 防重放）、`events.go`（每回合环形缓冲、淘汰返回 `reset`、排队中的回合预先登记）、`/events` SSE（回放 `since` 之后的事件、缓冲淘汰发 `event: reset`、20 s 心跳）、`approvals.go`（审批/提问待决队列、超时拒绝、断连只取消该端、`CloseApproval`/`CloseQuestion`、按 `device_id` 绑定）、`tools.go`（`yy_ask` 非阻塞 + `client_msg_id` 去重 + 忙碌时排队一条并返回 `queued`、`yy_turn` 的 `since`/`next`/`reset`、`yy_approve`、`yy_answer`、`yy_screen` 返回 `width/height/orig_width/orig_height` 以便把缩略图坐标映射回屏幕像素，按设备 scope 生成工具集并逐调用复核）、`web/`（内嵌 PWA：严格 CSP、无内联脚本、`fetch` 流式 MCP 客户端；`followTurn` 用 `fetch` 读 `/events` 并带 `since` 重连、失败三次回退 `yy_turn` 轮询；审批卡片、单选/多选提问卡片、`yy_screen` 桌面预览；配对/会话/聊天/设备页）。
- `internal/mcp`：`NewRemoteToolServer` 按 scope 注册工具；stdio `NewToolServer` 行为不变。
- `internal/approval`：`noauto.go`（`WithNoAuto`/`NoAuto`/`ModeFor`：远程回合固定 `AskAll`，常驻/已记住规则对远程回合不生效）。
- `internal/platform`：Windows 防休眠（`SetThreadExecutionState`）；防火墙规则助手（`FirewallRuleArgs`/`FirewallRuleCommand`/`AddFirewallRule`：仅 `profile=private`、`remoteip=localsubnet`、入站 TCP，不碰 Public；无管理员权限时报错并给出可复制命令）。
- `internal/app`：`remoteConfig`（`remoteconfig.go`）、设置 › 安全 › 信任与记录 的「远程接管」卡片（开关/监听/工作区/证书与私钥路径/本机 IPv4 提示/防火墙放行按钮/超时/防休眠/配对码与 URL/指纹/设备 scope/移除/重新生成配对码）、`applyRemote` 启停、`appRemoteHost`（会话管理、后台回合、事件广播、`Sessions`/`Transcript`、`Screen` 接 `desktop.Screenshot` + `fitScreenPNG` 压到 ≤200 KB）、同会话排队一条（`beginRemoteSend` 排队、`done` 结束时启动下一条、删除会话时失败收尾）、`askApprovalRemote`（桌面弹窗隐藏「记住/始终允许」+ 手机卡片先答生效）、`askUserRemote`（桌面提问弹窗与手机卡片同源，先答生效，桌面被占用时只走手机）、Windows 防休眠。
- `docs/security.md` §8「远程面」+ 6 条承诺锚点（`remote-default-off`、`remote-tls-required`、`remote-no-unsafe`、`remote-no-remember`、`remote-approval-deny`、`remote-token-hash`）+ `TestSecurityCommitments` 检查。
- 多设备只读跟随（P3）：hub 把回合绑定到会话（`bind`/`latestTurn`），`yy_turn` 接受 `session_id` 跟随该会话最新回合，`/events?session=<id>` 订阅该会话所有回合（首次只回放进行中的回合，重连按 `since` 补齐，淘汰发 `reset`），回合开始时发布 `user_message` 事件；审批/提问仍只接受发起设备（`device_id` 绑定），PWA 对非本机发起的回合显示只读卡片、打开会话即跟随、本机回合由 `followTurn` 单独绘制避免重复。
- Android 客户端（`mobile/` 独立模块 + `internal/remoteclient`）：`internal/remoteclient` 提供配对（Ed25519 密钥 + `yy-pair-v1` 签名）、证书指纹固定（自签证书下 InsecureSkipVerify + VerifyPeerCertificate 比对 SHA-256，首次配对后记录并固定）、带 `Authorization`/`X-YY-Device`/`X-YY-Time`/`X-YY-Nonce` 的 MCP Streamable HTTP 会话，以及 `ListSessions`/`ReadSession`/`Ask`/`Turn`/`Approve`/`Answer`/`Screen`/`RevokeSelf`；`mobile/` 是 MyGo 原生 UI 单窗口应用（配对页 / 会话列表 / 聊天页：流式文本、工具步骤、审批卡片、单选多选提问卡片、`yy_screen` 预览、状态与错误提示；`state.json` 存地址、设备、令牌与指纹，启动自动重连；`mygo.json` 配了腾讯镜像的 Gradle 下载与调试签名，APK 位于 `mobile/dist/android/`）。测试：`internal/remoteclient/client_test.go`（对真实 `remote.Server` 的配对/提问/审批/撤销与指纹固定）、`mobile/app_test.go`（配对→发送→审批→回合结束的端到端逻辑，以及三屏渲染）。
- 测试：`internal/remote/remote_test.go`、`internal/remote/remote_extra_test.go`、`internal/remoteclient/client_test.go`、`internal/app/remoteapp_test.go`、`internal/app/remoteflow_test.go`、`internal/app/securitycommitments_test.go`、`mobile/app_test.go`。

**未完成 / 已知差距**

1. P2 的人工验收项未做：iOS/Android 真机走查、Tailscale/热点实测、真机抓包确认 TLS 1.3 与指纹一致、P1/P2 演练记录（`handover-log.md`）；`yy_screen` 的「十字标记坐标一致」只做了尺寸映射与单测，未在真机桌面核对。Android 客户端 0.2.0 已构建（arm64 17.0 MB / universal 47.4 MB，调试签名），本机内存不足未能启动模拟器，只做了桌面单测与对真实 `remote.Server` 的逻辑测试；首轮真机反馈后已修：会话记录里的 `<context>` 块与 `[harness]` 计量行不再显示成用户气泡（`remoteclient.ParseMessages` 与桌面 `turnsFromStore` 同规则）；`yy_screen` 在超大桌面上可能超过手机超时（原逐级 0.85 缩放 + CatmullRom 编码），改为先按 1280 长边与字节比估算一次缩放、BiLinear、10 秒采集超时与单飞保护，手机端超时 40 秒并区分权限错误与网络错误。已知未做：系统返回键回退到会话列表（当前用页面内「‹ 会话」按钮）、后台/锁屏时的推送、多设备跟随别的设备发起的回合（只显示本机发起的回合事件）。第二轮真机反馈已修：手机发送按钮加 `KeepFocus`（第一次点击即发送，不再只收键盘）、`yy_read_session` 先剥离 `<context>` 块与 `[harness]` 行再截断（手机与 PWA 都不再显示 context）、手机/PWA 保存 Ed25519 密钥且桌面按公钥更新已有设备（重新配对不再多出卡片）、手机端新增「新对话」入口。
2. 设置卡片暂无自定义监听地址下拉（列出本机 IPv4 文本提示，仍需手填）；防火墙按钮在非管理员运行时只能报错并给命令。
3. 二维码（需先评审自研或引入依赖）、Web Push、会话列表实时推送、Tailscale/热点实测未做（P3）；多设备只读跟随已做，但两台真机同会话并发与断线 30 s 重连只做了自动化（`TestSessionFollowAndReadOnlyApproval`），未做真机走查。
4. 二进制/内存增量未实测。
5. 已知边界：远程回合排队仅一条且无排队超时（被排队的那条随前一条结束立即开始）；排队期间手机端 `yy_turn` 返回空事件直到开始；`ask_user` 超时沿用服务器审批超时（0 为一直等），桌面弹窗自身 10 分钟超时后会给手机发空答案结束卡片。
