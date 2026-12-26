# Runner 调研报告：Rust + GPUI 的终端 Agent 编排器（Crew / Mission / E2EE 远程）

- **日期**：2026-12-25 · **仓库**：`D:\github\runner`（`https://github.com/yicheng47/runner`，全量 clone，工作树干净）
- **基线**：HEAD `5126b4be`（2026-12-25 22:08 +0800），版本 `0.22.3`，175 tags / 3,341 commits，首提交 2026-04-21（Tauri 2 + React 起步，v0.6.0 2026-08-23 切 GPUI）
- **yy 基线**：`b8a3419`（工作树含并行会话改动；`docs/generated/facts.md`：生产 516 文件/98,684 行、测试 83,258 行、50 工具、1,711 Test）
- **证据等级**：规模/测试/许可/git 历史为**实测**（本机命令 + GitHub API）；架构与机制为**代码审读**（主会话复核关键协议/OSC/迁移/CLI/许可，其余来自 5 个并行只读审查）；README/roadmap/AGENTS 为**文档宣称**。**未构建未运行桌面 app**；本机仅跑了 `runner-core` 的单测与 `ghostty-vt-sys` 的构建探针（见 §7）。

---

## §0 结论先行

| 项 | 结论 |
|---|---|
| **是什么** | **不是 agent，而是给 CLI coding agent 用的原生终端复用器 + 多智能体编排器 + 远程控制客户端**。Runner 自己不调用模型、不内置对话循环/工具/审批；它把 Claude Code、Codex、Antigravity CLI、pi 等真实 CLI 进程跑在真实 PTY 里，保留各自终端界面、账号、MCP、技能与历史，由 `runnerd` 后台守护、由 Crew/Role/Mission 组织协作 |
| **与 yy 关系** | 同为「本地优先桌面 AI coding 工具 + 手机远程」，但路线相反：yy 是**自带 agent（Go+MyGo、内置 50 工具、审批/沙箱/审计）**；Runner 是**宿主（Rust+GPUI+libghostty-vt、外部 CLI、无内置模型调用）**。正面竞争小，可借面集中在 ①OSC 7501 状态协议与归约器 ②CPace+Noise 远程配对/E2EE ③事件日志驱动的 crew/mission 编排 ④给 agent 用的 CLI 契约与 skill 注入 ⑤QA/发布工程管线 |
| **强项** | 真实终端体验（libghostty-vt 内嵌、Kitty graphics、10k 回滚、分屏/多窗口）；远程三路由（LAN/Tailscale/中继）自动升级 + 端到端加密与 OS 密钥库；过程工程化极重（约 6,000 测试属性、7 套 workflow、204 份 QA run、508 例回归、签名/公证/回读校验）；单人极速迭代（9 个月 3,341 commits、v0.22.3 当日仍在提交） |
| **弱项/风险** | 单人巴士因子（`yicheng47` 占 3,324/3,341 commits）；超大文件（`remote/client/route.rs` 14,078 行、`terminal/element.rs` 11,700 行）；默认**开启**匿名心跳遥测（可 opt-out）；Linux 密钥为 0600 明文文件；构建链重（gpui 0.3.0 锁定、Zig 0.17 + LLVM + MSVC）；AGENTS/文档 576 篇、42 KB 规则表，维护成本高；GPL 历史（2026-08-22..09-22 发布版为 GPL-3.0-only，当前 MIT） |
| **实跑** | 本机 Win10 + rustc 1.98.1（仓库锁 1.100.1，rustup 自动装入）：`cargo test -p runner-core --locked` → **275 passed, 0 failed**（测试本体 29.29 s，总墙钟 585 s 含拉依赖与编译）；`cargo check -p ghostty-vt-sys --locked` → **exit 101**，`build.rs:491` panic「failed to run Zig … Zig 0.17.0 required」，本机无 Zig，整机不可构建 |

---

## §1 实测数据

| 维度 | 实测值 |
|---|---|
| GitHub（API，2026-12-25） | 675★ / 55 fork / 98 open issues / MIT / Rust / created 2026-04-21 / pushed 2026-12-25 / 152 MB / 10 contributors |
| 提交与发布 | 3,341 commits（`yicheng47` 3,324、`ruizer` 7、`Burakceliks` 3，其余 6 人各 1），近 30 天 581 commits；175 tags；最新 `v0.22.3`（2026-12-24）、`v0.22.2`（12-21）、`v0.22.1`（12-16）、`v0.22.0`（12-15） |
| 许可 | 根 `LICENSE` MIT（Copyright 2026 Yicheng Wang）；`git log -- LICENSE`：`6966d614` 2026-08-22 改 GPL-3.0-only → `19216819` 2026-09-23 改回 MIT（README 同述） |
| 体量（本机统计，含注释空行） | Rust 生产 **675 文件/563,456 行** + 测试 **169 文件/377,413 行**（占生产 66%）；另有脚本 8,262 行 py/mjs |
| 分 crate（prod / test 行） | `runner-app` 333,291 / 130,333；`runner-daemon` 217,793 / 128,385；`runner-terminal` 33,372 / 18,987；`runner-core` 29,796 / 6,760；`runner-cli` 24,692 / 15,167；`ghostty-vt-sys` 690 / 759 |
| 测试属性 | `#[test]`/`#[tokio::test]` **5,997**（app 2,408、daemon 2,668、core 296、cli 274、terminal 335、ghostty 16）+ `#[gpui::test]` 39 |
| 依赖/工具链 | `Cargo.lock` **894** packages；Rust `1.100.1`（edition 2024）；GPUI `=0.3.0`（crates.io）；`portable-pty`、`rusqlite 0.32 bundled`、`snow 0.9.6`、`curve25519-dalek`、tokio；构建需 Zig 0.17.0 + libclang + MSVC/Windows SDK（Windows） |
| 仓库内资产 | `vendor/libghostty-vt`（vt-1.0.2，796 个 `.zig`，6 组本地补丁）；`assets` 40.1 MB；`docs` 10.5 MB / **576** 篇 md（`arch` 6、`features` 14+archive 83、`guide` 48（en/zh 各 24）、`impls` 68、`tech` 10、`tests` 342） |
| CI/发布 | 7 workflow：`ci.yaml`(24.9 KB)、`nightly.yml`(39.1 KB)、`nightly-on-merge.yml`、`nightly-retry.yml`、`preview-nightly.yml`、`release.yml`(28.0 KB)、`core-review.yml`；`script/` 20 个脚本（`qa-lock` 15.7 KB、`perf-mac.py` 128 KB、`test-ci.py` 36.9 KB、`test-nightly.py` 45.5 KB 等） |
| 仓库外部分 | 移动端 `runner-ios`、`runner-android` 为独立仓库（本仓无移动 UI）；官方中继服务端不在本仓；设计稿在私有 `YeelinksCo/yeelinks_design`（`.pen`） |

---

## §2 产品面（读码核实）

| 模块 | 内容 | 证据 |
|---|---|---|
| 原生终端 | 每对话/Shell/任务成员一个真实 PTY；分屏 tabs/panes、多窗口、10k 回滚（1k–50k）、搜索/选区、链接、IME、Kitty graphics（含流式与动画帧）、OSC 7501/7/52/1337/1332/133、SGR-Pixels、DEC 2026 | `crates/runner-terminal`、`docs/tech/libghostty-vt.md` |
| Agent 适配 | 一级：Claude Code、Codex、Antigravity CLI(`agy`)、pi；社区：Grok Build、Copilot CLI、Cursor、OpenCode v2、TRAE CLI；基线：oh-my-pi（声明式 `GenericAdapter`） | `runtimes/`；`docs/guide/zh-CN/reference/supported-agents.md` |
| Crew / Role / Mission | Role 存 runtime/command/args/cwd/system_prompt/env/model/effort/speed/permission_mode；Crew=slots+团队约定；Mission=一次运行（每 slot 一 session），共享事件日志与消息流，支持加/删角色、问题卡片、中断恢复、归档、关联 chat 汇报 | `protocol/role.rs`、`ops/mission/*`、`router/prompt.rs` |
| 远程控制 | 桌面侧边栏切换主机；All Hosts 底部选择器（#1832）；`--node` 从 CLI 在远端启/管 mission 与 session；手机经 iOS（TestFlight 公测）/Android（Alpha APK）配对连接 | `surfaces/remote_client/`、`remote/`、`cli` `--node` |
| 文件与改动 | 文件浏览器（图片 PNG/JPEG/GIF/WebP/BMP/SVG ≤16k 边/64MP、Markdown 内联图片、tree-sitter 25 语法高亮）；Git changes 面板（Unified/Split 虚拟化 diff、Viewed 标记、分支/提交对比、`changes_snapshot`、#1632 stat 缓存） | `surfaces/files/`、`surfaces/changes/`、`docs/features/1631-*`、`1786-*` |
| 自动化/扩展 | `runner` CLI（15 组、约 86 条叶命令、`--json`/`-q`/`--node`）；MCP 与技能按 agent 管理（直接改写各 CLI 的用户级配置）；内置 Runner skill 注入 4 个 agent 技能根目录；应用内命令面板、12 主题、en/zh-Hans | `crates/runner-cli`、`ops/mcp.rs`、`ops/skills.rs`、`surfaces/command_palette/` |
| 后台/生命周期 | 关闭窗口可「保持运行」；`runnerd` 独立守护；开发版与正式版数据目录隔离（`com.wycstudios.runner[-dev]`）；macOS Sparkle / Win·Linux minisign 验签更新；Windows Inno Setup + Certum 签名；0.22.3 新增 Windows WSL2 agent 执行（`--target native\|wsl`、WSL 路径翻译） | `docs/2026-12-17-roadmap.md`、`script/bundle-*`、`daemon/wsl/` |

---

## §3 架构与进程模型

```
Runner (GPUI, runner-app)   runner CLI (runner)        iPhone/Android (独立仓)
        │  长度前缀二进制 IPC            │ 同一 IPC                          │ 远程通道
        └──────────────┬────────────────┴───────────────┐                  │
                       ▼                                ▼                  ▼
                 runnerd（sidecar，单写者）── SQLite runner.db、PTY、事件总线/router、remote host/client ── LAN / Tailscale / Relay
                       ├─ session manager（portable-pty / ConPTY / WSL2）
                       ├─ runtime adapters（Claude/Codex/agy/pi/…）
                       └─ mission event log（events.ndjson）
```

- **进程边界**：`runner-app` 只依赖 `runner-core`/`runner-terminal`，不链接 daemon（`crates/runner-app/Cargo.toml:36-37`）；`runner`、`runnerd`、`runner-agent-cli` 是**同一个二进制**按文件名/参数分发（`runner-cli/Cargo.toml:17-21`、`main.rs:133,173`）。
- **IPC**：不是 JSON lines，而是 `1 字节 type + u32LE 长度 + 载荷`，类型 `HELLO(1)…GRAPHICS_ACK(23)`，单帧上限 64 MiB（`runner-core/src/protocol/wire.rs`）；Unix 为 `<data>/runnerd.sock`，Windows 为命名管道 `\\.\pipe\com.wycstudios.runnerd`（`app_paths.rs:88-100`）。`Hello{exe_sha256,client}` 做版本/更新探测：exe 哈希不符时停旧 daemon 再拉起；`runnerd.lock` 串行启动（`daemon_process.rs:140,441,465`）。
- **数据**：`runner.db`（SQLite，33 个 `.sql` 文件 = 32 迁移 + `schema.sql`；起始 5 表 crews/runners/slots/missions/sessions，后续 roles/projects/nodes/session_attention/_app_state/_migrations 等）；数据目录 `%APPDATA%/com.wycstudios.runner[-dev]`（macOS Application Support、Linux XDG）；日志 `runnerd.log`；任务日志 `<data>/crews/<crew>/missions/<id>/events.ndjson`。
- **终端链路**：daemon 持唯一权威 `TerminalModel`，app 持每 pane 的 `TerminalMirror`，双方各跑一个 libghostty-vt actor；app 消费不可变 `ViewportSnapshot`，`TerminalElement` 手写 GPUI `Element` 以整数设备像素网格绘制（`runner-app/src/terminal/element.rs`，11,700 行）；attach 先取序号 N 快照再同锁订阅，溢出触发 resync（`docs/arch/concurrency.md`）。
- **事件总线**：mission 内两个专用线程（event-bus、mission-dispatch）；`events.ndjson` 追加写 + fs2 独占锁 + 单调 ULID + 崩溃截尾修复（`event_log/log.rs`）；`Event{id,ts,crew_id,mission_id,kind:signal|message,from,to,signal_type,payload}`。
- **复杂度热点**：`runner-daemon/src/remote/client/route.rs` 14,078 行、`runner-app/src/remote_client/tests.rs` 24,331 行、`runner-app/src/terminal/element.rs` 11,700 行、`runner-terminal/src/terminal/tests.rs` 11,610 行。

---

## §4 Agent 适配、状态机与协作机制（Runner 最有借鉴价值的层）

| 机制 | 实现（读码） |
|---|---|
| **OSC 7501 程序状态** | 终端内嵌状态协议：`states=idle,working,done,blocked,error:kinds=permission,question,auth`，可带 `app`、`message`、`id=` 子记录（`runner-terminal/src/program_status.rs:22`）；归约器在 `session/state/agent/mod.rs:34` + 各适配器 `StatusSemantics` 产出 `Activity/TurnOutcome/HumanInteraction`（`protocol/status.rs`）；**按 agent 版本设最低门槛**（Claude ≥2.1.295、Codex ≥0.164.0、agy ≥1.5.8/1.5.28、pi ≥1.1.0、OpenCode ≥2.1.0、TRAE ≥0.217.0、omp ≥19.4.11、Grok ≥1.0.89） |
| **Hooks 只做身份与协调** | 状态主源是 OSC 7501，钩子只上报 `HookReport{版本,session,generation,event}`（`protocol/hook.rs:14`），runnerd 按会话+进程代际校验。注入方式各异：Claude `--settings` hooks（`claude_code/mod.rs:101`）、Codex 经 MCP tool `runner_hooks`（`codex/mod.rs:223`）、pi `-e runner-status.ts` 5 钩子（`pi/mod.rs:291`）、Grok 写 `hooks/runner-status.json`、Copilot `--plugin-dir` 13 事件插件、OpenCode `tui.mjs` 轮询；**Cursor / TRAE 为零钩子** |
| **降级链** | 无 OSC 7501 → 终端活动/标题启发式 → 屏幕 `InputProbe` → transcript/db 兜底（Claude/Codex rollout、Grok `updates.jsonl`、OpenCode `session_v2.idle_outcome`）；`bridge_unavailable`/`ProgramIdentityUnavailable` 走回退 |
| **Prompt 组合** | `TEAM_COORDINATION_PREAMBLE` + `== Mission goal ==` + `== Team conventions ==` + `== Your brief ==`（`router/prompt.rs:16-85`）；Claude/pi/OpenCode/omp 把前置+约定+角色说明写进**原生系统提示文件**，首轮只发目标（压缩后仍保留）；任务目标上限 8 KB（`ops/mission.rs:139`） |
| **Mission 状态机** | 阶段优先级 `Ended > NeedsYou > Failed > Interrupted > Working > Settled`（`ops/mission/report.rs:71`）；`SETTLE_WINDOW=5s`（`:22`，实测确认）；中断由重启时写入 `session_interrupted` 事件实现 |
| **协作事件类型** | `mission_start/stopped/reopened`、`role_joined/removed`、`slot_restarted`、`ask/respond/dismiss_question/reopen_question/withdraw_question`、`session_status`、`session_interrupted`、`inbox_read`、`mission_warning`（`protocol` SignalKind） |
| **推送式 [inbox]** | 新消息/问题到达时向收件人终端直接注入 `[inbox]` 通知（`router/dispatch.rs:846`），成员结束当前轮次等待即可，不必轮询/休眠；pi 的 `editor_draft` 会暂缓投递 |
| **关联 chat 汇报** | 从 Runner 聊天里 `runner mission start` 自动关联（`started_by_session_id`）；进入 NeedsYou/Failed/Interrupted/Settled 时向发起 chat 写 `[runner]` 行等待空闲；`--no-report` 只保留关联 |
| **隔离与并发** | 同 mission 成员共享 cwd、**无文件锁**，真正并行依赖 `.worktrees/<flattened-branch>` 各自独立工作树；mission 写操作按 mission 加互斥；目标/约定说明是流程约束不是技术强制 |

---

## §5 远程访问与安全（对照 yy 最有价值）

| 项 | Runner 做法 | yy 现状对照（既有认知） |
|---|---|---|
| 路由 | LAN → Tailscale → Relay 三档优先级、可自动升级且不断终端（`remote/client/route.rs:20-25`）；中继 `runner.yeelinks.com.cn`，邀请制内测、仅中国大陆 | yy 远程为盲中继 + TLS（无看屏链路、无 P2P/NAT 打洞） |
| 配对 | ① 一次性二维码/链接 `runner://pair?v=1&fp=…&k=<16–64B>`；② 兼容 0.21 的 6 位 PIN；两种都 **CPace（ristretto255）→ Noise_XXpsk3_25519_ChaChaPoly_SHA256**（prologue `runner-pair-v1` / `runner-pair-link-v1`）；配对窗口 300 s，PIN 5 次失败锁（`trust.rs:90-97`、`pairing_window.rs:19-20`） | yy 未做密码学配对/指纹钉扎（按既有调研结论） |
| 后续连接 | **Noise_IK_25519_ChaChaPoly_SHA256**（`runner-connect-v1`），host 公钥由二维码指纹钉扎（`companion/channel/handshake.rs:41-46`） | — |
| 直连监听 | WS `/runner/v1/channel`：路径精确、**禁止任何 Origin 头**、单 IP 8 连接 + 2 握手、握手 10 s 超时（`remote/direct_listener.rs:32-39,583-600`） | — |
| E2EE 边界 | 中继可见：Bearer 凭证、`hostId/name/account`、`HostInfo{hostname,platform,arch,os_version,runner_version}`、channel id、帧大小/时序；终端内容/输入/快照全加密；本地 IPC 不加密靠 OS ACL | yy 中继同样可见连接元数据；Runner 明确边界值得学 |
| 密钥存储 | macOS Keychain；**Windows 凭据管理器**（`CRED_PERSIST_LOCAL_MACHINE`，`remote/store.rs:96-155`）；Linux 0600 文件且校验属主；一次性配对 secret 仅内存 + zeroize；信任列表 `remote-trust.json` 0600 | yy 可对照 DPAPI/凭据管理器 |
| 遥测 | 默认**开**：每 UTC 日至多 1 次匿名心跳到 `https://runnersh.dev/api/heartbeat`（`telemetry.rs`、`protocol/telemetry.rs`）：随机 `install_id`、version/build_stamp/channel/os/arch/remote_enabled、`meta.active_runtimes`/`used_mission_7d`/路由开关；不含 prompt/代码/路径；`DO_NOT_TRACK=1`/`RUNNER_TELEMETRY=0` 关闭，开发版不发，5 s 超时禁重定向，失败冷却 1 h | yy 无遥测；若未来有，应学其字段白名单+文档逐字段，但**不默认开** |
| 更新 | macOS Sparkle（EdDSA appcast + Developer ID 公证）；Win/Linux 安装包 **minisign 验签内嵌公钥** + Authenticode；发布后 appcast 回读校验 | — |
| 凭据/权限 | 远程 `login/pin/pair/reset-identity` 拒绝 agent 执行（`login_allowed`）；`runner call` 在 mission 内禁用 `session_*`、`mission_link`（`command.rs:945-981`） | yy 类似审批思路 |

---

## §6 CLI 与自动化界面

- **命令面**（`crates/runner-cli/src/command/cli.rs:14-114`）：15 个顶级组、**约 86 条叶命令**：`remote`(11)、`hook`(3，隐藏，其中 `serve` 是只暴露 `report` 的 stdio JSON-RPC MCP)、`daemon/status`(3)、`node`(2)、`project/worktree/role`(16)、`crew`(11)、`mission`(20)、`session`(15)、`msg/ask/call/help`(5)。无 `chat`/`mcp`/`skill`/`update` 组。
- **机器可读**：`--json` 直出 daemon `raw_json`；`-q` 仅打印 ID（`capture` 拒绝 `-q`）；`--node <host>` 仅对 mission 10 项、session 11 项生效；错误 stderr 为纯文本非 JSON。
- **退出码**：`0` 成功、`1` 拒绝/协议错/结果 unknown、`2` 用法、`3` daemon 未运行、`5` 沙箱阻止；`mission wait` 另有 `10` 需你处理 / `11` 失败 / `12` 中断 / `13` 超时 / `130` SIGINT（`wait.rs:5-11`）。
- **协同惯用法**：`runner mission start --crew … --worktree <branch> --goal-file - -q` → `runner mission wait <id> --json --timeout 30m` → `runner mission feed <id> --watch --json --since <next_offset>`（NDJSON 游标续传）；`runner msg post/read`、`runner ask --choices`；内嵌 `runner help agents`（AGENT_GUIDE 随二进制版本化）。
- **底层接口**：daemon RPC **263 个**（`protocol/api.rs`），CLI 只暴露约 **61 个**（`runner call <tool>` 白名单，`client.rs:624-872`）；**没有 HTTP/WS 公共 API，没有通用 MCP server**（旧 `runner-mcp` 39 工具已退役，`docs/arch/arch.md:701`）；协议**无版本号**，靠 `Hello` 与 `app_version` 探测偏斜。
- **MCP 与技能**：Runner 不存数据，直接结构化读改写各 agent 的用户级配置：Claude `~/.claude.json`（多账号 `<acct>/.claude.json`）、Codex `~/.codex/config.toml`、Trae `~/.trae/traecli.toml`、Grok `~/.grok/config.toml`、Copilot `~/.copilot/mcp-config.json`、Antigravity `~/.gemini/config/mcp_config.json`、OpenCode `~/.config/opencode/opencode.jsonc`；Cursor 与 pi 无（`ops/mcp.rs`、`protocol/mcp.rs:59-147`）。仅全局作用域；技能只列目录/改 `SKILL.md` + 3 家开关。Runner 自有技能安装到 `.claude/skills`、`.agents/skills`、`.trae/skills`、`.gemini/antigravity-cli/skills` 并写 `.runner-managed` 标记。
- **Worktree**：`runner worktree create <branch>` → `.worktrees/<flat>`（`/`→`-`），首次写入 `info/exclude`；`remove` 拒绝 main、非托管、被未归档 session/mission 占用、有未提交改动者，**从不用 `--force`**，不删分支（`files/worktree.rs:1229-1336,1600-1707`）。
- **文档与代码漂移**：#1537 宣称的远程 `feed/wait/answer/rename/pin/move`（Slice 2）不在 `supports_node_flag` 中（代码审读）；`--node` 报错文案漏列 `link/unlink`。

---

## §7 桌面 UI、终端与打包

- **UI**：`gpui = "=0.3.0"`（crates.io 版本，不是 zed fork；Windows 走 `gpui_platform_windows` d3d11）；18 个 surfaces（`app_shell`、`sidebar`、`panes`、`chat`、`mission_workspace`、`files`、`changes`、`remote_client`、`settings`、`start_chat`、`crews`、`roles`、`command_palette`、`windowing` 等）；命令面板 5 作用域（Root/Search/SwitchComputer/SwitchTheme/Settings）；12 主题（6 深/6 浅）；语言 `en` + `zh-Hans`；设置含 Agent/MCP/技能/远程/更新。
- **终端引擎**：`vendor/libghostty-vt`（vt-1.0.2，MIT，Zig 0.17.0 静态库 + bindgen 0.72，5 个 Zig target；支持 `LIBGHOSTTY_VT_PREBUILT_DIR/KEY` 预编译缓存 + sha256 校验）；`runner-terminal/src/vt/` 用 `PhantomData<*mut ()>` 强制 `!Send/!Sync`；`TerminalModel`（daemon 权威）与 `TerminalMirror`（app，7,367 行）actor；publish-before-parse + 4 ms 合并唤醒；6 个 bench 目标（app `kitty_transport`/`terminal`、terminal `input_tracker`/`open_sessions`、cli `socket_requests`/`socket_terminal`）。
- **打包**：`script/bundle-mac`（Sparkle 2.9.5，最低 macOS 12）、`bundle-windows.ps1`（Inno Setup + Certum SimplySign + minisign + 静态 CRT + 内置 ConPTY dll/OpenConsole）、`bundle-linux`（tar.gz/deb）；**不需要 WebView**；Windows 构建需 Rust + Zig 0.17 + LLVM/libclang + MSVC v143 + Windows SDK。

---

## §8 工程质量与流程（Runner 的另一大特色）

| 项 | 实测/审读 |
|---|---|
| 测试形态 | 约 6,000 个测试属性（§1）；GPUI 确定性测试（`TestAppContext`，105 文件）、golden/fixture（daemon 314、core 137、terminal 63 个 fixture）、少量真进程集成；`.config/nextest.toml` slow-timeout 60 s×5、`real-daemon` 组 max-threads=2、CI 重试 1 次且只靠重试通过者标 FLAKY；AGENTS 要求真实后台测试 `--stress-count 20` |
| Live QA | `docs/tests/runs` **204** 文件 + archive 123；回归套件 10 表、文档称 **508 例**（44 smoke/464 full）；开发版数据目录隔离 `com.wycstudios.runner-dev`；`script/qa-lock`（15.7 KB）用 OS 进程锁串行化「开发版 app + 屏幕」；QA 由 crew 的 `qa` 角色执行，coder/reviewer 不启动 app；实机运行需按 `runs/<issue>-<slug>-<platform>.md` 留证 |
| CI | `ci.yaml`：changes 分类（纯 docs 跳过 Rust）→ macOS 单 job（fmt、clippy 两遍、全量 nextest、CLI 参考校验）+ Windows 4 路矩阵（checks + 3 分片，TMP 重定向到 runner.temp）+ Linux x86_64/arm64；`libghostty-vt` 精确 key 预编译缓存；聚合必过 `Rust / macOS`、`Rust / Windows` |
| Nightly/Release | `nightly.yml` 39 KB：dispatch 生成 `channel.sha7.stamp`，mac/win/linux 构建 90/90/120 min，`verify-nightly-appcast.py` 校验，移动滚动 tag，公网回读，按平台裁剪旧包；`nightly-on-merge` 静默 20 分钟合并去抖；`nightly-retry` 只重试「从未分配到 hosted runner」且 ≤3 次；`release.yml` tag `v*` 必须等于 workspace 版本，mac 公证 + Sparkle appcast、Win 云 HSM 签名、Linux 签名更新、draft 发布 |
| 治理 | `AGENTS.md`（42 KB）规定 Test Scope（按 diff 选例、不做全量回归，除全量 smoke）、worktree、PR 标签（`core-review` 自动、每 PR 恰一个 `risk-low/medium/high`、`needs-live-test`、`reviewed`、`frontend-only`）、合并只 merge commit、只 rebase 不合 main、crew 启动须逐次确认；`CONTRIBUTING.md` 要求 PR 正文写证据（命令+退出码+截图+缺口）；docs 归档策略要求**删除小特性/修复类 spec 而非归档**；Runner 用 Runner 开发 Runner（neon trio：agy coder + codex reviewer + codex qa；neon duo 无实机检查时） |
| 风险 | 治理规则依赖单人（人名+日期）记忆；`docs/tests` 342 文件/6.3 MB 持续膨胀；默认遥测；Linux 密钥明文；单一维护者（3,324/3,341 提交）；GPL 时段版本（2026-08-22..09-22）商用需避开 |

---

## §9 与 yy 对照和可借鉴清单

| 维度 | Runner | yy（facts：516 文件/98,684 行、50 工具） |
|---|---|---|
| 定位 | 终端复用 + 外部 agent 编排 + 远程控制 | 自带 agent（模型循环/工具/审批/沙箱/记忆）+ 桌面 + Android 遥控 |
| 技术栈 | Rust + GPUI 0.3.0 + libghostty-vt + Zig;`runnerd` + SQLite | Go + MyGo + WebView2(Vite/TS) + goja;单二进制 |
| Agent 来源 | 外部 CLI（Claude Code/Codex/agy/pi/… 10 种），不内置模型调用 | 自带 agent + 只读子代理；接 MCP 客户端 |
| 多智能体 | Crew/Role/Mission + 事件日志 + [inbox] 推送 + 关联 chat 汇报 | orchestrator + 只读子代理 + worktree；无外部 CLI 成员 |
| 远程/移动 | LAN/Tailscale/Relay + CPace/Noise E2EE + OS 密钥库；iOS/Android 独立仓 | 盲中继 + TLS；Android 遥控端 |
| 终端/UI | 原生 PTY 终端（Kitty graphics、分屏、多窗口、命令面板、12 主题） | 对话式 UI、diff/文件/审批弹窗；无内置终端 |
| 扩展 | MCP/技能按 agent 重写配置 + Runner skill 注入 4 根 + `.runner-managed` | MCP 客户端 + skill_install（单文件）+ 只读子代理 |
| 数据/许可 | SQLite + NDJSON；MIT（历史 GPL 段）；默认心跳遥测 | 本地文件 + audit；无遥测 |

**可借清单**

| 编号 | 可借 | 来源（证据） | yy 落点建议 |
|---|---|---|---|
| **P0-1** | **OSC 7501 式程序状态协议 + 归约器**：`idle/working/done/blocked/error` + `kind=permission\|question\|auth` + `app/version` 门 + 回退链（活动/标题→屏幕探针→transcript），状态机输出 Activity/TurnOutcome/HumanInteraction | `runner-terminal/src/program_status.rs:22`；`session/state/agent/mod.rs:34`；`runtimes/*/mod.rs` | 若 yy 远程/手机端或子代理需要显示「在跑/等你审批/失败/空闲」，统一成枚举+归约器，而非各处字符串判断 |
| **P0-2** | **远程配对与 E2EE 设计**：一次性二维码/链接 `fp+k` 或 6 位 PIN → CPace → Noise_XXpsk3；后续 Noise_IK 指纹钉扎；300 s 窗口、PIN 5 次锁；OS 密钥库（Win 凭据管理器/Keychain/Linux 0600）；中继只可见元数据；直连禁 Origin/限流 | `companion/channel/handshake.rs:41-46`；`remote/store.rs:96-201`；`remote/direct_listener.rs:32-39,583-600` | `internal/remote`、`relay`、`remoteclient`：先拿「元数据边界清单 + 配对/密钥存储/失败锁定」，再评估是否替换 yy 现有握手 |
| **P0-3** | **事件日志驱动的 Mission 编排**：Role/Crew/Mission/Session 四层；只追加 NDJSON（fs2 锁 + ULID + 崩溃截尾）；推送式 `[inbox]` 非轮询；阶段优先级 `Ended>NeedsYou>Failed>Interrupted>Working>Settled`；`SETTLE_WINDOW=5s`；NeedsYou/Failed/Interrupted/Settled 汇报给发起 chat | `daemon/ops/mission/report.rs:22,71`；`event_log/log.rs`；`router/dispatch.rs:846`；`docs/guide/zh-CN/orchestration/how-it-works.md` | `internal/orchestrator`（若做多 agent/长任务）：事件日志作唯一事实源 + 状态机 + 汇报，不靠轮询；worktree 做隔离 |
| **P0-4** | **给 agent 的 CLI 契约**：`--json`/`-q`/`--node`；细分退出码（wait：10 需处理/11 失败/12 中断/13 超时）；`feed --watch --since next_offset` 游标续传；`help agents` 内嵌指南随版本；`runner call` 白名单 + mission 内禁用 `session_*`；`runner worktree create/remove` 拒绝脏/占用工作树且不用 `--force` | `crates/runner-cli/src/command/cli.rs`、`wait.rs:5-11`、`command.rs:945-981`、`files/worktree.rs:1600-1707` | yy 若开放给其他 agent 驱动：定义 agent-facing CLI/skill 契约（输出 schema + 退出码 + 续传游标 + 白名单） |
| **P0-5** | **app/daemon 进程与协议边界**：app 不链接 daemon；单二进制改名分发；`Hello{exe_sha256}` 探测版本/更新；二进制帧带长度与 64 MiB 上限；单写者 SQLite 持有者唯一；溢出 resync | `runner-app/Cargo.toml:36-37`、`protocol/wire.rs`、`daemon_process.rs:140,441,465`、`concurrency.md` | `internal/app`/`internal/remote`：若 yy 已有 sidecar/多窗口/远程，可借 exe 哈希更新重启、协议版本校验、resync 语义 |
| **P1-1** | **Git changes 面板刷新去重与性能**（#1631/#1632 invalidate 去抖 + changes_snapshot + git lookup 缓存 + stat 削减） | `docs/features/1631-side-panel-git-refreshes.md`、`surfaces/changes/` | `internal/app` 的 diff/改动面板：大仓库刷新去抖与缓存 |
| **P1-2** | **MCP/技能跨 agent 配置管理**：结构化读改写各 CLI 用户级配置 + 写入 `.runner-managed` 技能与标记 + catalog/copy/edit/remove/validate | `ops/mcp.rs`、`ops/skills.rs`、`core/src/lib.rs:33-39` | yy 的 MCP 与 skill 管理：加 managed 标记防覆盖、validate 与 catalog |
| **P1-3** | **遥测透明与退出开关**：单心跳、字段白名单、不含 prompt/代码/路径、`DO_NOT_TRACK=1`/`RUNNER_TELEMETRY=0`、开发版不发、5 s 超时禁重定向、失败 1 h 冷却 | `telemetry.rs`、`docs/guide/zh-CN/guides/privacy.md` | 若 yy 永不遥测则只借「字段白名单 + 文档逐字段」；**不借默认开启** |
| **P1-4** | **QA/发布工程**：dev 数据目录隔离 + `qa-lock` 进程锁 + QA 角色只做验证不改码 + `runs/<issue>-<slug>-<platform>.md` 留证 + 回归套件与 run 结果分离 + nightly 合并后去抖 20 min + 只重试「未分配到 runner」+ 发布后 appcast 回读 | `script/qa-lock`、`AGENTS.md:79-93`、`.github/workflows/nightly*.yml`、`release.yml` | yy 的 archtest/docs registry 已有门禁：补「QA run 归档格式 + 锁 + nightly 去抖/回读校验」 |
| **P2-1** | **渲染/终端经验**：`!Send` 封装 + 不可变 `ViewportSnapshot` + 设备像素网格 + 4 ms 合并唤醒 + viewer 独占 graphics；yy 不迁 GPUI，但可借「快照不可变 + 合并唤醒 + 按 viewer 节流」 | `runner-terminal/src/terminal.rs:442`、`terminal/element.rs:1969,3183`、`docs/tech/terminal-rendering.md` | `internal/app` 渲染/刷新 |
| **P2-2** | **PDF/图片/Markdown 预览清单**：图片 ≤16k 边/64MP、25 语法、Markdown 安全渲染器与内联图片规则 | `surfaces/files/`、`docs/features/1786-*` | 若做文件预览 |

**不借**：GPUI + Zig + libghostty-vt 技术栈（yy 是 MyGo/WebView2，迁移等同重写）；原生终端复用/Shell 分屏（yy 不是终端应用）；默认开启心跳遥测；单人「人名+日期」规则治理与私有 `.pen` 设计库；WSL2 target；万行级单文件与 576 篇文档体量；GPL-3.0-only 历史发布版（商用需避开该时段产物）；把模型/工具/审批交给外部 CLI 的设计（yy 的安全模型是自己的强项）。

---

## §10 未验证项

1. **未构建未运行 Runner 桌面 app**（本机无 Zig 0.17，`ghostty-vt-sys` 构建于 `build.rs:491` panic；未跑 GPUI 渲染、UI、远程、mission、移动端）；仅 `cargo test -p runner-core --locked` 实跑（275 passed/0 failed，29.29 s，总 585 s）与 `ghostty-vt-sys` 失败探针。
2. 中继服务端不在本仓、为邀请制；中继可见元数据、Tailscale 自动升级、手机配对端到端未实测。
3. 各外部 agent CLI 的真实状态/版本门槛/钩子注入只读代码，未实跑 Claude Code/Codex/agy/pi 等；Windows 上多运行时的 OSC/钩子（Grok 零钩子，Antigravity/Cursor/Grok/OpenCode/TRAE/omp 未验证）。
4. 文档与代码漂移只核了部分：`SETTLE_WINDOW`（5 s vs 文档旧 30 s）已核；`#1537` 远程 Slice 2 未落地、`--node` 报错文案遗漏为子审查读码结论；`docs/tests` 508 例/342 文件来自文档与目录计数，未逐条读。
5. 遥测字段与默认值以本仓源码/指南为准，未实网抓包；Windows 凭据管理器实际写入、更新签名验证未跑。
6. 测试属性计数有口径差：主会话 `rg '#\[(tokio::)?test\]'` = 5,997（+39 `#[gpui::test]`）；子审查给出 6,191，差异来自匹配规则；`ruff`/nextest 实际运行全量未在本机执行。
7. 许可历史以 `git log -- LICENSE` 为准（2026-08-22 GPL-3.0-only → 2026-09-23 MIT），未逐个 release 资产核 license 字段。

---

## §11 下一步（回数字即可）

1. 出「yy 远程安全增强」设计方案：对照 Runner 的 CPace+Noise 配对/指纹钉扎/OS 密钥库/PIN 锁定/中继元数据边界，先给差距表与不改码方案。
2. 出「yy 任务/多智能体状态机」设计：单事件日志（NDJSON、ULID、崩溃截尾）+ `Ended>NeedsYou>Failed>Interrupted>Working>Settled` 阶段 + 5 s settle + 汇报给发起 chat，先只读审计现有 orchestrator。
3. 出「yy 给 agent 的 CLI/skill 契约」设计：`--json`/`-q`、细分退出码、游标续传 feed、白名单工具与 mission 内禁用项、managed 技能标记。
4. 出「yy 进程边界/单写者改造」评估：app 与后台服务分离、exe 哈希版本探测、二进制帧/64 MiB/resync 是否适用于 yy 的远程与多窗口。
5. 出「Runner 值得 yy 抄的工程门禁清单」：QA 角色与 `qa-lock`、runs 留证格式、nightly 去抖/只重试分配失败/发布回读、遥测字段白名单（默认关）。
