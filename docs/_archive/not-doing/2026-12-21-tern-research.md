# Tern 调研：Rust 原生终端工作台

> 调研对象：`D:\github\tern`（stencil-hq/tern），版本 1.0.1，HEAD `5803524`（2026-12-20），MIT。
> 调研方式：仓库结构与体量统计、README/FEATURES/AGENTS、`docs/src` 的架构与安全文档、关键模块头注释与目录布局。**未逐模块审读 245 万行代码**，文末列出未验证项。

## §0 结论

1. **Tern 是"终端重构"产品，不是终端插件**：自研 retained DOM + CSS + 布局 + 文本整形 + GPU 渲染（5 后端），不用 WebView、不打包 Chromium；shell、agent 聊天、git、文件、浏览器、notebook 都是同一种 block。
2. **架构分水岭是"会话归守护进程"**：窗口只是显示器，关窗/退出/重启/原地升级都不杀程序；桌面窗口、手机、浏览器、远程主机挂同一会话。
3. **网络层是产品级投入**：QUIC(UDP 8376) → 中继兜底 → 打洞直连，后量子主机身份（Ed448 + ML-DSA-44），能识别 Tailscale 地址，并有 `remote doctor` 逐项自诊断。
4. **agent 侧不自造协议**：实现 ACP 客户端，Claude Code / Codex / Copilot / Antigravity 进自家 chat，审批与推送走同一套卡片。
5. **代价是体量**：245 万行 Rust / 112 个 crate。yy 只能借"决策"，不能借"结构"。

## §1 定位

| 维度 | Tern | 说明 |
|---|---|---|
| 形态 | Rust 原生桌面应用（macOS/Windows/Linux）+ 手机 App + 浏览器客户端 | 单一 Rust 执行域，移动端是薄壳 |
| 核心卖点 | 终端 + 原生 UI block + 会话持久 + 多端同一会话 | 对标 Ghostty / kitty / tmux / Electron 系终端 |
| 终端兼容 | `TERM=xterm-kitty`，kitty 键盘/图形协议、OSC 66/5113/72、tmux `-CC` | terminfo 进程内编译，不依赖 `tic` |
| 扩展 | Luau 插件（宿主机半 + 窗口半）+ Surface Protocol SDK（Rust/Python/Go/TS） | 插件可画原生 UI，也可当 block 类型 |
| 商业模式痕迹 | 账号、云中继、推送网关、自动更新、`stencil.so` 分发 | 部分服务在别的仓库 |
| 许可 | MIT（`LICENSE` 确认），`vendor/` 有 10 个打补丁的第三方 crate，`THIRD-PARTY-NOTICES.txt` 2.1 MB | 与 yy 无授权冲突，但注意 vendored 代码的独立许可 |

## §2 规模（实测）

| 项 | 数值 | 统计口径 |
|---|---|---|
| 仓库体积 | 180.1 MB / 10,308 文件 | `Get-ChildItem -Recurse` 求和 |
| Rust 文件 | 4,746 个 `.rs` | `lib` 2,409、`app` 1,439 |
| Rust 行数 | **≈ 245 万行**：`lib` 1,451,712 + `app` 982,252 + `sdk` 20,004 | `rg -c "^" -g "*.rs"` |
| Cargo 包 | **112 个** | `Cargo.toml` 计数，排除 `target/`、`vendor/` |
| 测试 | **14,441 处** `#[test]` / `#[tokio::test]` | `rg -c` 求和；`AGENTS.md` 规定 `retries = 0` |
| 最大单 crate | `app/tern` **705,641 行** | 其中 `daemon/server.rs` 158 KB、`daemon/script.rs` 121 KB、`daemon/state.rs` 104 KB |
| UI / 终端核心 | `lib/ui` 136,480 行、`lib/term` 96,465 行 | 自研 UI 栈与 VT/VT-like 内核 |
| agent chat | `app/tern-acpchat` 34,190 行 | ACP 聊天 UI 与协议适配 |
| 文档 | `docs/src` 117 篇 Markdown（含协议、元素、脚本 API、SDK 书） | mdBook 源 |
| 活动度 | 版本 1.0.1，最新提交 2026-12-20 | `git log` |

## §3 架构七层

| 层 | 代码 | 关键设计 |
|---|---|---|
| 终端内核 | `lib/term`、`lib/termview`、`app/tern-prompt` | VT 解析成 kitty 兼容屏幕模型；网格按 run 重排；原生 prompt 条、原生补全 |
| 会话守护进程 | `app/tern/src/daemon` | 每用户一进程，持有 PTY；Unix socket / Windows 命名管道；状态落盘 + 后台写线程 |
| UI 栈 | `lib/ui`、`lib/layout`、`lib/css`、`lib/text`、`lib/gfx` | retained DOM、CSS 级联、block/flex/grid 布局、字体匹配与整形、5 个 GPU 后端 |
| 表面协议 | `app/tern-surface`、`docs/src/protocol` | APC 内联在 pty（`ESC _ tsp;…`），语义节点 + 帧差量；不认协议自动退 ANSI |
| 网络 | `lib/net` | QUIC + 中继 + 打洞（STUN/UPnP/NAT-PMP/PCP）+ 后量子身份 + 策略/限流 + Tailscale |
| Agent | `lib/acp`、`app/tern-acpchat`、`app/tern-ask` | ACP JSON-RPC 客户端；审批/提问卡片；推送走 sealed grant |
| 插件 / SDK | `app/tern-plugins`、`sdk/` | Luau 双半 VM，预算 2 s / 50 ms / 4 ms，256 MiB；SDK 四种语言同线协议 |

### 3.1 守护进程：会话的真正所有者

- **本地传输只有本用户可达**：Unix 上 socket `0600` + 目录 `0700` + 每条连接校验 peer uid；Windows 上命名管道 `\\.\pipe\tern-<user>`，受保护 DACL 只授本用户 SID、拒绝远程客户端，**首实例当锁**，客户端先校验服务端用户再说话（`app/tern/src/daemon/transport.rs` 头注释）。
- **状态是"清单 + 每 pane 分片"**：`daemon.state`（0600）配 `panes/` 下每个 pane 一个增量压缩分片；窗口发来结构时抓一次，pane 输出期间每 `SAVE_EVERY` 抓一次，`Store` 的线程限流并写盘，**事件循环从不等磁盘**（`daemon/state.rs`）。
- **崩溃/重启后按"程序是否被用户 quit"决定行为**：用户没退出的命令算"仍在运行"，重放；agent pane 用 `--resume`（omp 会话文件 / `tern acp --resume AGENT:SESSION`）；支持 **OSC 7577 程序自报 resume 命令**的，按 `argv` 原样恢复，不经 shell 解析。
- **Unix 原地升级**：新二进制 `exec` 覆盖自身，保留监听 socket 与所有 PTY，程序不断、窗口重连。

### 3.2 网络：把"可达性"当一等问题

- 连接优先 QUIC（UDP 8376），不通走 Stencil 中继，同时打洞并**在中继可用后继续竞速，直连一通就切换**（`lib/net/src/race.rs`、`punch/`）。
- 身份是混合后量子：Ed448 + ML-DSA-44 双签、X448 密封、`NodeId` = 证书 SPKI 的 SHA-256；旧 Ed25519 身份通过 alias 过渡（`lib/net/src/hybrid.rs`）。
- **认识 Tailscale**：`tailscale.rs` 读 tailscaled 的 LocalAPI（Linux socket、macOS loopback token、Windows 管理员管道）或 CLI，做 `whois`/`status`，用于判断"这条连接是不是 tailnet 来的"。
- `tern remote doctor [user@]HOST` 逐项测地址/密钥/UDP/中继/钉扎/登录，并打印对应修复。

### 3.3 Agent：ACP 客户端，而不是自造协议

- `lib/acp` 是 UI-free 的 ACP 客户端：子进程 + 每行一个 JSON 对象 + stdin/stdout；流程 `initialize → session/new|load|resume → session/prompt`，turn 内流 `Update`，可发 `Permission`，以 `Answer` 结束；文件与终端请求由客户端自己服务。
- 厂商扩展独立在 `ext/`（Claude/Codex 的 steering、配额、subagent；Cursor 的 `cursor/*`；旧 models 选择器），未识别的请求进 `Event::Request` 由 app 回答。
- JSON-RPC 双向流量记录且密钥脱敏，`TERN_ACP_LOG` 可落文件——**可复盘**是设计目标，不是事后补的。

### 3.4 插件与沙箱：把边界说清楚

- 插件分两半：host 半跑在守护进程（拥有 block 类型、lens、pane 钩子），window 半跑在窗口 UI 线程（命令、键位、覆盖、样式）；两半各有独立 VM，只能通过 Tern 搬运的消息/文件通信。
- 沙箱目标写得很直白：**"防 buggy 插件伤 Tern，不防恶意插件伤你"**；没有权限清单、没有签名、没有安装前提示，因为"终端插件本来就要能跑 kubectl、读项目文件"（`docs/src/concepts/security.md`）。
- 资源上限是另一套：`tern sandbox` 按 tab 限 CPU/内存——macOS governor、Linux systemd scope/cgroup、Windows **Job Object**（`JOB_OBJECT_LIMIT_JOB_MEMORY`、CPU 硬上限、`KILL_ON_JOB_CLOSE`），**做不出沙箱就拒绝运行**（fail-closed）。

## §4 六个可借的工程决策

| # | 决策 | 证据 | 为什么值得借 |
|---|---|---|---|
| 1 | 会话所有权放在守护进程，窗口只是渲染器 | `daemon/mod.rs`、`daemon/state.rs` | 关窗/崩溃/升级不丢工作；多端天然同源 |
| 2 | 状态"清单 + 分片"，写盘异步、限流 | `daemon/state.rs` 头注释 | 长会话不因写盘卡事件循环；分片让单 pane 损坏不毁全局 |
| 3 | 恢复要问"程序是否被用户退出"，并支持程序自报 resume | OSC 7577 / `Handle` / `launch` | 比"猜命令重跑"可靠；agent 会话可续 |
| 4 | 可达性分层 + 逐项自诊断 | QUIC/中继/打洞、`remote doctor` | NAT/代理/防火墙是常态，用户需要"哪一环坏了" |
| 5 | 无头控制协议测 UI：虚拟时钟 + `shot/dump/tree/pick/a11y/css reload` | `lib/harness`、`AGENTS.md` GUI 章 | UI 可脚本化回归；改 CSS 不用重编译 |
| 6 | 测试纪律：`retries = 0`，flaky 视为坏代码；Chrome 当布局 oracle | `AGENTS.md`、`tools/oracle/` | 避免"重跑就绿"掩盖真问题 |

补充一条不算"借"但值得记住的：**推送审批的端到端密封**。手机与主机各持 32 字节 grant key，推送网关/APNs/FCM 只运密文；锁屏上的 Allow/Deny 由扩展用同一密钥解封并回传（`app/tern/src/push/mod.rs`、`tools/ios/extensions/`）。这解释了为什么它敢把审批放到锁屏。

## §5 与 yy 的对照

| 维度 | Tern | yy 现状 | 判断 |
|---|---|---|---|
| 会话持久 | 守护进程持 PTY + 状态分片 + 原地升级 | journal/transcript + 文件快照 + worktree（`internal/session`、`internal/snapshot`） | yy 恢复的是"对话与文件"，不是"进程"；补进程级所有者是另一个量级的改造 |
| 恢复语义 | 程序自报 resume（OSC 7577）+ 是否 quit 判定 | 回合级恢复 + 台账对账（`internal/app/recover.go`） | 可借"程序自报恢复命令"这一条，成本低 |
| 远程/手机 | QUIC + 中继 + 打洞 + 后量子 + Tailscale 识别 + doctor | 局域网 TLS + 证书钉扎 + Ed25519；`yy-relay/1` 最小中继已落地（`docs/remote-relay.md`） | 方向一致；差在"分层竞速"和"自诊断"，不是差协议 |
| Agent 接入 | ACP 客户端，多家 agent 进同一 chat | 自家 agent + MCP 客户端 | 若要接 Claude/Codex，走 ACP 比自己适配便宜 |
| 资源上限 | tab 级 job object/cgroup，fail-closed | 审批 + 红线 + 路径规则 + 沙箱模式 | 可借"做不出限制就拒绝运行"的 fail-closed 口径 |
| UI 测试 | 控制协议 + 虚拟时钟 + oracle + goldens | `yy eval`（scripted model、离线 golden） | yy 缺"驱动真实 UI"的脚本通道，见 §7 选项 3 |
| 体量 | 245 万行 / 112 crate | 约 6 万行 Go | **不可类比，禁止按它的分层照搬** |

## §6 打折与未验证

1. **移动端主体不在本仓库**：只有 `tools/ios/extensions` 下 22 个 Swift 文件（Live Activity、通知扩展、KeyStore、`SeqLedger` 防重放）与 `tools/android` 的构建/测试脚本；`app/` 里没有 iOS/Android 工程。
2. **中继与推送网关是 Stencil 自家服务**（`push/mod.rs` 直接指向 "the platform repo's `apps/push`"），不在仓库；离线/自建场景会退化。
3. **性能结论是自测自报**：`bench/perf`、`tools/tern/vt-bench.ts` 可复跑，但本次**没有跑**，只确认脚本与对比对象（Ghostty / Electron / GPUI / Rune）存在。
4. **"7 平台 / 13 blocks / 73 lenses / 43 语言"是 README 自述**，本次仅逐项核对了 blocks 表、lenses 表与 SDK 目录，语言数与"73"未逐项核对。
5. **未逐模块审读 245 万行**：结论来自文档、模块头注释、目录与体量统计；`lib/gfx`、`lib/ui` 的实现质量未评估。
6. 版本与提交为调研时快照；仓库仍在活跃提交（最近一次 2026-12-20）。

## §7 下一步（可选）

1. **只读借鉴**：给 yy 的恢复链路加"程序自报恢复命令"（等价 OSC 7577 的本地约定），落到 `docs/` 与 `internal/session`。
2. **远程专项**：把 Tern 的"QUIC → 中继 → 打洞 + doctor 自诊断"拆成 yy 可实施的分步清单，对照 `docs/remote-relay.md` 的最小版。
3. **控制协议**：设计 `yy ctl`（shot/dump/tree/a11y + 虚拟时钟）草案，补 `yy eval` 缺的"驱动真实 UI"能力。