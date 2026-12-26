# 外部调研汇总：alma / alma UI / alma Agent 内核 / Lody / Hey Momo / MemKernel 与 yy 可借鉴特性

- 日期：2026-12-25
- 范围：汇总本轮 6 份分报告（均已完成登记与 `TestDocs`）；**未重新调研**，数字与结论均引自各分报告及其标注的证据等级：
  - [alma 调研](2026-12-25-alma-research.md)（yetone/alma，Go+MyGo 跨端 Agent Harness + herdr 图形客户端）
  - [alma UI 设计调研](2026-12-25-alma-ui-research.md)（Git 面板 / 审批弹窗 / ask-user 弹窗 及更多）
  - [alma Agent 内核调研](2026-12-25-alma-agent-core-research.md)（Vercel AI SDK 7 之上的自研 turn 流水线：核心/上下文/记忆/工具）
  - [Lody 调研](2026-12-25-lody-research.md)（团队共享 coding-agent 工作空间：ACP 多机 + Loro 本地优先 + Rust daemon）
  - [Hey Momo 调研](2026-12-25-hey-momo-research.md)（消费级个人 Agent：可编辑动作卡 + 三层执行位置 + bot 透明页）
  - [MemKernel 调研](2026-12-25-memkernel-research.md)（固定字节语义分页记忆内核：C++ 5 区 + U>T>A 信任锁）
- yy 基线：`HEAD 031e4a7`（调研时 facts：生产 483 文件 / 92,896 行、测试 362 / 77,400、50 工具、1,585 Test；工作树有并行会话未提交改动，本汇总未触碰代码）。**交叉验证注（2026-12-25）**：此后已合入 7 个修复提交，HEAD 为 `da0a564`，facts 更新为生产 489 文件 / 93,720 行、测试 370 / 78,527、1,612 Test、`internal/app` 240 个生产 `.go`；正文「yy 现状」按 `031e4a7` 记录，引用前请按 HEAD 复核。
- 证据等级：本汇总为**二次归纳**（引用分报告；分报告内标注「实测 / 代码审读 / 文档 / 推算」）。关键实测只有两处：alma 的 `internal/ledger` 与 11 个 fence 测试；MemKernel 的本机 wheel 安装 + 87 passed / 3 skipped。

## §0 结论（先看表）

| # | 判断 | 依据 |
|---|---|---|
| 1 | 六个对象里，只有 **alma 与 yy 同栈同类**（Go + MyGo 桌面 agent，且 alma 把同一套 MyGo 编成 Web/WASM）；其余分别是**交互参照**（alma UI）、**内核参照**（alma Agent 内核）、**不同赛道**（Lody 团队工作空间、Hey Momo 消费级个人助手）、**可选部件**（MemKernel 记忆引擎） | 各分报告 §0/§1 |
| 2 | **最该先做的 P0（ROI 最高、跨报告互证）**：① 审批 / ask-user 交互升级（可编辑动作卡 + 执行回执 + 改动哈希审计；决策回执行、风险 pill + 依据来源、带理由拒绝、通知 Allow/Deny；ask-user 选项对象化/Recommended/描述/Later/总结卡/草稿回填）；② 上下文压缩增强 + 工具治理（硬事实回填、原文归档、清旧工具输出、从拒答学上限；`repairToolCall`、输出压缩、hooks 取消点、目录常驻 + `activeTools` 线缆过滤 + `ToolSearch` 中途激活 + 常亮/宠物工具规则）；③ 记忆规则层（来源分级 U>T>A 写闸、硬字面量溯源、零注入门、supersede 归档 + 记忆进 messages/召回指南 + `/memory tidy` 三层 sleep） | §3；alma UI、Lody、Hey Momo、alma 内核、MemKernel |
| 3 | **第二梯队 P1**：Git 面板（先只读 History/commit 详情/ahead-behind/PR 状态，再 stage/commit/branch/stash 走白名单+审批）；工具内联 Edit diff + 改动构成分类 + 行级评论发回对话；ACP 外部编码 agent 接入评估；WebView2 预览元素级批注 + 视口；命令面板 + 项目搜索 + 设置搜索定位；侧栏收件箱（Working/未读/Snooze/Archive/悬停卡）；GenUI 声明式围栏；多 agent 协调四规则；Agent Role + Prompt Shortcut；skill 多文件 bundle | §3 P1 |
| 4 | **跨报告共识（交叉验证）**：①「审批答后留一行记录、候选答案原词不改写、建议答案不选 always」——alma 卡片 + Lody `permission-requests` 两份独立得出；②「敏感字段永不代填、最后提交归用户、一次性凭证直通、device token 只存 hash」——alma Chrome Relay + Hey Momo 三层执行位置 + Lody 预览 cookie 共同指向；③「记忆用 Markdown/文件 + 索引、原始记录可读可查」——alma 文件记忆、Lody Memory、MemKernel（其路线不同但同认原记录可溯）、yy 自己的评估一致；④「删浅测试、测真实边界」——Lody AGENTS.md 与 yy archtest 同向；⑤「不能拿快照覆盖 live 消息」——alma 线程账本与 yy 远程合并审计同向 | 见 §2 主题矩阵 |
| 5 | **明确不借**：alma 的 Node/Go 双后端、47k 行单文件 `server.ts`、Vercel AI SDK 依赖、全局「Run every tool without asking」与 trust-project 免审批；Lody 的 E2EE 工作区/CRDT/iroh/团队账号/Electron/Rust 重写；Hey Momo 的代打电话、社交层、账号体系、支付代下单；MemKernel 的 C++ 5 区固定字节存储、双 GGUF 模型、dsh 插件 | §4 |
| 6 | **实测口径**：MemKernel 本机有效（`uv` 拉 CPython 3.12 + v1.2.1 wheel；`layout` 与 README 一致；`audit` ok；`pytest` 87 passed / 3 skipped）；alma 只跑过 `internal/ledger` ok + 11 个 fence 测试全过（CRLF 下 1 例源码扫描测试 panic，属环境差异）；Lody TS/Rust 测试均因缺依赖/子模块/私有 git 依赖未跑；Hey Momo 未登录只读公开页 | §6 |
| 7 | **建议顺序**：B1 审批+ask-user → B2 压缩+工具治理 → B3 记忆规则层 → B4 变更/diff 体验（内联 diff、构成分类、行级评论）→ B5 Git 面板只读 → B6 命令面板/搜索/收件箱 → 之后 ACP/预览批注/GenUI 等评估 | §5 |

> **补篇（§2.1）**：对照 `2026-12-25-mainstream-agent-three-dimensions-research.md` 的三维度（配置自知与代改 / 资料库读取与使用 / 定时任务与唤醒），已补入 alma 的实现读码结果与 yy 可借项（P0-10、P0-11、P1-11~13、P2-14）。

## §1 调研对象总览

| 对象 | 类型 / 许可 / HEAD | 体量（实测口径见分报告） | 一句话定位 | 对 yy 的关系 |
|---|---|---|---|---|
| **alma** | `yetone/alma`，MIT，HEAD `ffd0e5582` = 0.4.3041，14,984 commits / 4,020 tags / 1,129★ | Go+TS 生产 1,384,739 行 / 测试 683,318 行；`desktop-native` Go 424,791（MyGo fork v0.7.4）、`server-go` 619,306、`electron` 331,661、`shared` 8,981；iOS 157,628 行 Swift、Android 141,165 行 Kotlin；498 篇 postmortem | 跨端 Agent Harness + herdr 图形客户端：9 种编码 agent 变对话、lead/legion/swarm/board/team、52 内置 skill、多通道、Chrome Relay、Swift computer-use、E2E relay/推送/屏幕直播 | **同栈重装版**：Go+MyGo 桌面 + Node sidecar + Go strangler（854 路由 / 88% 契约） |
| **alma UI** | 同上（`desktop-native/internal/app`，生产 1,335 go / 355,588 行，`ux*.go` 100 文件 / 15,173 行） | — | Git 面板、审批内联卡、贴输入框的 ask-user 卡、命令面板、收件箱侧栏、旁聊、分屏等交互 backlog（大量 `after T3Code's…`） | 交互参照：yy 现为只读 diff、模态审批/提问、无命令面板/收件箱 |
| **alma Agent 内核** | 同上（`electron` + `server-go`） | `electron/server.ts` 47,274 行、`tools/` 109 生产 ts / 32,155 行、`agentExecutor` 130 KB、`turn-prompt` 68 KB、`context-compactor` 114 KB、`memory-service` 70 KB；`server-go/ai` 95 / 29,475、`internal/turns` 168 / 55,531、`turnprep` 35 / 7,733、`compaction` 8 / 5,180、`memories` 20 / 7,773 | **Vercel AI SDK 7 底座 + 自研编排**：五阶段 turn（prepare/prepareTurnRequest/stream/finalize/finalizeTurnError）+ retry 壳；55 内置工具目录常驻 + `activeTools` 上线 + `ToolSearch` 中途激活；四段压缩 + 硬事实回填 + 原文归档；文件+sqlite-vec 双轨记忆 + 三层 sleep | 内核参照：yy 用 `agent-framework-go`，可借具体机制而非框架 |
| **Lody** | `LodyAI/Lody`，Apache-2.0，HEAD `21e4a41340`，4,486 commits / 102 tags / 2,026★ | TS 生产 4,547 文件 / 1,467,968 行 + 测试 1,349 / 756,720；Rust `cli-rs` 935 / 911,059（24 crates，`#[test]` 1,849）；`components` 783,226、`apps/cli` 318,183；specs 282、notes 1,923、AGENTS.md 139、29 workflows | 团队共享 coding-agent 工作空间：daemon 连任意机器、经 ACP 接入 8 个扩展（Claude Code/Codex/Kimi/Grok/dsh/Pi/Devin/MiniMax Code）、会话共享与实时交接、行级 diff 评论、PR/CI、预览批注、GenUI、Agent Roles、Today、Automations、Lody Memory、E2EE/CRDT/iroh | 不同赛道（团队+多机+可选云）；权限 UX、diff 评论、预览批注、ACP、review HTML 可借 |
| **Hey Momo** | `hey-momo.com`，闭源消费级产品，2026-12 上线候补 | 无源码；公开首页 41,992 B 静态 HTML、`home.js` 93 KB、`/app` 77 懒加载 chunk + 13 语言包 | 消费级个人 Agent：可编辑动作卡 + 执行回执 + 改动只存哈希新值；三层执行位置（服务器沙箱浏览器 / 设备 WebView 涂黑敏感字段 / Chrome 扩展独立 tab）；`/bot` 透明页 + Web Bot Auth Ed25519 | 不同赛道；审批卡、凭证隔离、bot 透明化可借 |
| **MemKernel** | `flufy3d/MemKernel`，MIT，HEAD `25e3995`，v1.2.1，56 commits / 6 tags / 243★ | C++ 19 / 22,025、Python 11 / 4,816、tests 14 / 2,446、benchmarks 7 / 3,152、dsh 插件 9 / 1,399 行 TS | 固定字节语义分页记忆内核：5 区（128 KB 默认、32 KB–4 MB）、8 物理不变量、原子 Tx、U>T>A 来源锁、硬字面量溯源、零注入门、三层 sleep；作者自测基准（v0.5 冻结，v1.1/1.2 未重跑） | 可选记忆部件/设计参照；yy 明确当前不建向量库（阈值 >50 MB 或 >1000 会话） |

## §2 横向主题矩阵（alma / Lody / Hey Momo / MemKernel × yy 现状）

| 主题 | alma | Lody | Hey Momo | MemKernel | yy 现状 | 可借 |
|---|---|---|---|---|---|---|
| **Agent 内核** | Vercel AI SDK 7（`streamText`/`generateText`/`repairToolCall`/`stopWhen`/`prepareStep`）+ 自研 turn 五阶段与 retry 壳；无 LangChain/Mastra/Claude Agent SDK 主干；Go 移植 `server-go/ai` | Node/TS daemon + Rust 重写（spec：先分职责再换语言；conformance 黑盒 A/B）；Code Collab v3 分页 ≤262,144 B | 闭源；模型分工 Claude（主对话+通话决策+每日滥用审查）/ Azure OpenAI / OpenAI 仅语音 / Gemini 仅图片 | C++ 内核 + Python 绑定 + C11 ABI + 本地 HTTP 服务 | 单 Go + Microsoft Agent Framework；`orchestrator` DAG；30 次/轮上限、重复熔断、副作用账本 | 显式完成工具 + 独立 retry 壳（分层：空流/429/压缩恢复/steering）；turn 阶段显式化；不借框架与双实现 |
| **工具系统** | 55 内置 + MCP + 插件；**全目录常驻、`activeTools` 上线、`ToolSearch` 中途激活**；常亮 = ToolSearch/AskUserQuestion/4 GenUI；宠物工具随行（Bash→BashOutput/KillShell、Task→TaskOutput）；`repairToolCall`；`run_script` Bun PTC；RTK 压缩 Bash 输出；hashline；hooks willExecute/didExecute/onError | 权限请求规范：单一 live 面、拆分按钮、建议答案（always 永不作为建议）、服务商原词不改写、答后一行记录、撤回不留 | 动作卡可编辑字段；执行回执（outcome/summary/录音/转录）；改动只存「字段 + 哈希后的新值」 | — | 50 工具按组（默认 15）；`toolsurface`；MCP 网关阈 15；`run_script` goja；bash 保尾截断；`/undo` 文件历史；hooks（`internal/hooks`） | P0：参数自愈、执行期输出压缩、hooks 取消点、目录/线缆/常亮/宠物规则与 PM-011/PM-126 回归；P1：PTC 不换 Bun |
| **上下文 / 压缩** | 静态头 + `prepareTurnRequest` 追加；记忆注入 **messages** 护 prompt caching；`autoCompact` 默认 80% / keep 4；摘要四段 Active work/Constraints/Decisions/Context + **硬事实 verbatim 回填** + 上限（25/3000、30/3600）；**原文归档 `<compaction_archives>`**；压缩时清旧工具输出；`contextLimits` 从拒答学上限并 clamp；子代理独立压缩；`assembleBasePrompt` 纯函数 + Go 孪生 + golden | Code Collab v3 分页读取、保存冲突保草稿；压缩提示 `compaction-*`（自身） | 上下文外显（卡片可改）、AI 标识 | 固定字节 5 区，淘汰按 Log-Det 留一杠杆 + 影子价格 | `compaction.tiers` 50/70/90 三层 + `/compact`；GAP-11 缺原文锚点；无上限学习；摘要 8/4k 截断 | P0：硬事实回填、原文归档、清旧工具输出、拒答学上限（§3 P0-3） |
| **记忆** | 文件 `~/.config/alma/{SOUL,USER,MEMORY,HEARTBEAT}.md + memory/YYYY-MM-DD.md + people/groups/chats/selfies/skills/plugins/reports`；SQLite `memories`+`memory_embeddings`（sqlite-vec 余弦）+ LLM 去重 + archive + **三层 sleep**（规则/TTL→向量近重复→边界簇 LLM 合并）；自动注入 Relevant Memories；静态 Context Recall 指南教 CLI 查原记录 | Lody Memory：`SOUL.md`+`MEMORY.md` Markdown 仓库，仅 Bot 挂载，6 个 `lody_memory_*` 工具，跨成员只读；MEMORY.md 以有界转义数据注入 | Memory 可编辑删除；Diary 独立域（不进 memory、不外传）；Help improve 整轮排除 | 固定字节记忆库；U>T>A 来源锁；硬字面量溯源；零注入门（τ=0.10）；supersede；后台 LLM 抽取（额外调用） | Markdown global/project + 4 KB 索引 + worklog + `search_chats` AND；`/memory tidy`（已知丢版本）；不建向量库 | P0：来源分级写闸、字面量溯源、零注入门、supersede 归档（MEM-03）；P1：记忆进 messages、召回指南、SOUL/USER/MEMORY 分层、`/memory tidy` 三层 sleep |
| **审批 / 权限** | 内联卡：谁+动作短语+等待秒数+why 三态（model/rule/unchecked）+风险 pill+mono 框+`Deny With Reason`+`Deny / Allow in This Chat / Allow`（danger 红）；决策回执行 `✓ Approved · 12s ago`/`⊘ Denied · 理由`（45 ms hitstop + 15 s 回滚）；跨端 resolved 即变回执行；后台通知带 Allow/Deny；打字静默 1.5 s；等待中发消息先 decline 再送入 | `permission-requests`：单一 live 条、composer 尺度、拆分按钮、建议答案、原词不改写、长选项入菜单、答后一行记录/撤回不留 | 可编辑动作卡（改后 7 天回显、哈希新值审计）；Actions=High 仅草稿/日程免问 | — | 470px 模态：影响 3 行 + 脱敏 diff 预览 + 三模式切换 + 风险说明 + 授权 once/session/always + 签名规则 + 12 类红线（112 条用例）；无回执行/依据来源/带理由拒绝/可操作通知 | P0：四份互证的交互升级（§3 P0-1）；**不借**全局免问与 trust-project 免审批（yy 模型更严） |
| **多 Agent / 外部 Agent** | ACP/CLI 子代理（Claude Code/Codex，`acpx`）+ 7 种 `SubagentType` + 运行中 steer/stop/list + Task 卡；herdr 9 种 agent；lead/legion/swarm/board/team | 8 个 ACP 扩展子模块 + 11 内置 AI Provider；23 个 `lody_session_*` MCP 工具、链深 ≤16、completion receipt 自动唤醒、子会话折叠不产未读、`@role` 冻结 | —（Momo 间社交/代答，非编码） | — | `research`/`fanout` 只读子代理；`orchestrator` DAG；无 ACP | P1：ACP 接入评估；多 agent 协调四规则；子代理 stop/steer/list |
| **浏览器 / 预览 / computer-use** | WebView2？不，是 IAB（11 工具）+ Chrome Relay（13 工具，扩展 + 标签组）+ macOS Swift computer-use（30 路由）+ 屏幕直播 | 浏览器预览（本地 dev server、编辑 URL、**导入本机 cookie**、响应式视口、**元素级视觉批注回传 chat**、tunnel）+ iOS Simulator/Android Emulator 预览 | 三层执行位置：服务器沙箱浏览器 / 设备 WebView 以你身份（密码·卡·OTP 与支付框涂黑、下单按钮你批准后按一次）/ Chrome 扩展独立 tab（只永不代填、永不按 checkout/pay/book） | — | WebView2 面板 6 工具（同一页面）+ Artifacts（Untrusted WebView + CSP）+ Windows 桌面 9 工具 | P1：元素级批注+视口；Chrome 扩展独立 tab + 敏感字段涂黑规则；P2 cookie 导入需安全设计 |
| **共享 / 多端 / 远程** | 线程状态账本 9 条规则 + send-key 身份 + 4 端实现 + CI fence；手机推送/屏幕直播；E2E relay | 会话静态分享（Update deployment 不改链接）+ 实时交接 + 团队角色 Owner/Admin/Member；E2EE 签名账本/epoch/PQ 签名/iroh | 账号/朋友/群/帖子/举报（Momo Town 当前下线）；电话 | — | 单用户本地 + Android 遥控 + yyrelay（Tailscale/CF 方案）；无账号无协作 | P0：线程账本规则落到远程合并路径；其余不借（团队/账号/E2EE） |
| **UI 交互细节** | Git 面板（Commit：分支/AI commit/三态全选 stage/stash/history/PR Fix CI/冲突；Changes；`ux62` 改动构成；`ux54` PR checkout；`w5` 变更清单；`w6` Edit 内联 diff）；命令面板 93 项+文件+会话；项目搜索 ⌘⇧F；设置搜索定位脉冲；侧栏 Working/未读/Snooze/Archive/悬停卡/工作区；旁聊；分屏；Prompt Apps | 行级评论 + 发回 chat/PR；`npx lody review` 单文件 HTML；GenUI `genui` 围栏（声明式、宿主状态、流式部分编译、模型不产出可执行代码）；Agent Roles；Prompt Shortcuts；Today；Automations；项目脚本 | — | — | Diff 面板（版本时间线、minimap、undo、只读 git diff）；模态审批/提问；`/side` 只读会话；`/schedule`；Todo 条；上下文看板 | §3 的 P0/P1 全表 |
| **工程 / 质量门禁** | 451 黑盒契约测试（854 路由 / 755 覆盖 88%）；498 篇 postmortem；CI fences（Desktop-native fences / Android chat fences）；`internal/app` 1,335 文件单包（反例）；`server-go` strangler + kill switch | specs 282（139 带 zh）、notes 1,923、AGENTS.md 139、「维护即读」、删除浅测试、9 个边界检查脚本、29 workflows、社区 PR ≤1000 行 | — | `memkernel audit`（`re.*` ≤15、核心 3 文件 ≤2500 行、禁用符号、JSON violations）；tests 87 过 | `internal/archtest` 文档/预算门禁、golden eval、1,585 Test、`/handover`、docs 登记 | P1：契约/黄金孪生（纯函数 + golden）；`audit` 式优雅度门禁；删浅测试；不借单包 1,335 文件 |
| **隐私 / 外发透明** | 本地遥测硬禁用（**未验证**：`CLAUDE.md`/`docs`/`website/docs-src/features` 检索无直接证据，待补源码 file:line）；公开/云端边界检查脚本 | dsh 文档三张清单（发抽取模型 / 发主模型 / 永不外发）+ 服务失败降级 | `/bot` 透明页：UA/IP/无 IPv6/robots/1 请求每页+≤3 重定向/≤2 并发/≤1 MB/15 s/headless 与 Wayback 回退/Web Bot Auth Ed25519；Help improve 默认关且「整轮排除」 | 记忆与召回本地；抽取模型可云端（消息+回复+≤4000 字符工具输出） | 模型端点用户配置；红线 SECRET_EXFIL / 配置防篡改；fetch_url UA `yy/0.1` 不读 robots | P0：bot 透明化（robots 全链路 + 限流 + `/bot` 页 + 可选签名）；P1：外发清单文档 |

## §2.1 补篇：alma 在《主流Agent调研报告》三维度上的实现（读码，2026-12-25）

> 参照 `2026-12-25-mainstream-agent-three-dimensions-research.md`（WorkBuddy / QwenWork / Claude Code / Antigravity / Codex / Pi 的「配置自知与代改」「资料库读取与使用」「定时任务与唤醒」三维度）+ 直接读 `D:\github\alma` HEAD `ffd0e5582` 源码。**未运行 alma**，证据为代码/文档审读（file:line）。

### A. 配置自知与代改：两个内置 skill + 官方 CLI + 模型 shell 身份拒绝

| 问题 | alma 实现（证据） | 与报告 6 家对比 | yy 可借 |
|---|---|---|---|
| 模型怎么知道 Alma 怎么用 | **两个内置 skill（渐进披露，Skill 工具按需加载）**：① `alma-guide`（15,765 B，桌面/手机界面、每个 Settings 分区、快捷键、herdr、远程屏幕；声明「每版对照代码校验」，规定可信顺序：本 skill → `alma --help` / `alma config list` → alma.now/docs → 最后才搜应用文件）；② `self-management`（12,862 B，description 写明 **MUST USE**：用户要改声音/TTS/模型/任何配置必须用它；Golden Rule 第 1 条「改任何设置前先 `alma config list`，绝不猜配置路径」） | 报告里只有 Claude Code（`claude-code-guide` 子代理）与 Antigravity（`/antigravity-guide` + `/agy-customizations`）是专用入口；alma 用 **skill 而非子代理**，且把「先读现配置再改」写死 | yy 系统提示只有 ~15 行、不含设置/快捷键；可加 `yy-guide` / `yy-self-management` 内置 skill（或提示里 30–50 行索引），规定「先查当前配置再改」 |
| 配置真相来源与查询 | **`alma config get <path>` / `list` / `set <path> <value>`**（`bin/alma:2966-3023`）：走本地 HTTP `GET /api/settings`、`PUT /api/settings`（读整树→深写→写回，删 `needsEmbeddingRebuild`）；`alma providers / models / voices / soul / user / skill list / tool list / tool call / heartbeat / update` 等一长串自查/管理子命令（`bin/alma:1466-1700` 的 MAIN_HELP） | 比报告里「Pi 文档索引 + 直接读 JSON」更收敛：**官方 CLI 是唯一读写接口**，settings 是 DB 里的 JSON 树，模型不需要猜文件位置 | yy 可加只读 `get_settings`（或 `yy config get/list`）并把配置键路径写进提示（= 主流报告 P0-2） |
| 能不能直接代改 | **能，且是官方路径**：`alma config set` 直接 PUT settings 并广播热生效；普通配置无额外确认。仅两处校验：`chat.defaultModel` / `telegram.defaultModel` 必须是存在且启用的 provider，且拒绝 image-only 模型（`bin/alma:2997-3009`） | 与 Pi/Claude Code/Antigravity 的「纯文本/JSON 配置可被模型改」同派；但**没有** Codex 的 `.codex` 只读沙箱，也**没有** Antigravity 式「AI 起草→人工扳开关」的自动化/权限闸——alma 的约束在 Bash 审批 / 红线 / trusted workspace / `autoApproveToolRequests` 层 | yy 的 `~/.yy/**` 已有 `floor-yy-data` 禁写 + `ProtectedConfigWrite` 红线（主流报告 §8.1）；**不要学 alma 放开模型直接写配置**，按主流报告 P1 做受控 `update_settings` 后端工具（敏感项拒绝模型改） |
| 哪些动作模型 shell 不能做 | `bin/alma` 用 **`ALMA_TOOL_CALL_ID` 环境变量识别「模型 shell」**，命令内 `userOnly(...)` 拒绝：团队托管/邀请/吊销、渠道创建、thread 分享、`project card/config/folders` 写、workspace pin/unpin、`mail send`、`bot delete`（`bin/alma:7228-7480` 多处）；并带 `X-Alma-Tool-Call-Id` 头给服务端归因 | 报告里没看到「按调用者身份在 CLI 内做命令级拒绝」；alma 用它把「模型可起草、用户做最终决定」落到 CLI 层 | yy 可借：工具/CLI 入口带调用者身份（模型 shell vs 用户手动），对「发邮件 / 撤销分享 / 删除 bot」这类最终动作做硬拒绝；与 yy 红线互补 |
| 配置写保护现状 | `rg` 在 `electron/tool-approval.ts`、`tools/bash.ts` 未见 `~/.config/alma` 路径写保护或 `ProtectedConfigWrite` 等价物；是否被拦取决于 Bash 审批模式 / trusted workspace / `autoApproveToolRequests`；`self-management` skill 甚至直接教模型用 Bash `echo >> ~/.config/alma/SOUL.md` 修改 | 报告 §七-2 的行业红线「防止 Agent 改自己的审批/沙箱设置」，alma 只在审批/信任层处理，不是路径级硬保护 | yy 现有保护更严，**保持** |
| 人类入口 | 桌面设置搜索（`settings_search.go`：搜单项→跳转+脉冲）；提示词给出全部 `alma://settings/<section>` 深链（`turn-prompt.ts:560`）供模型生成可点卡片 | — | yy 已有 `settingsindex.go`，可加「滚动到卡片+脉冲」 |

### B. 资料库 / 知识库：没有云端资料库，用「可寻址引用对象 + 双链」替代

alma **没有统一的「资料库/网盘」标签页与云解析管线**；走编程型路线（指令文件 + Skills + MCP），但比报告里 Claude Code/Codex 多一层对象引用体系：

| 能力 | alma 实现（证据） | 与报告 6 家对比 | yy 可借 |
|---|---|---|---|
| 什么算「资料」 | **引用对象（references）**：`shared/lib/references/core.ts:50-77` `REFERENCE_KINDS` 共 **26 种**（`date/thread/message/snippet/file/project/host/skill/agent/mission/plan/prompt/mcp/model/memory/artifact/tool/task/provider/cron/module/mail/rearview/crystal/bundle/scratch`）；每个对象有 `alma://kind/id` URI，消息里用 `@[label](alma://...)` 内联（`references/SKILL.md` 为 always-inject） | 各家的「资料」是文件/附件或云资料空间；alma 把**项目、会话、消息、记忆、技能、MCP、模型、邮件、定时任务都变成可 `@` 引用对象** | yy 可借「把工作区文件 + 会话 + 记忆 + 技能统一成可 `@` 引用的 URI 对象」，而不只做文件资料库（对应主流报告 P2-2 显式注入入口） |
| 模型怎么取用 | 当前回合每个引用只在提示里放**短卡片**（`<referenced_objects>`：kind/title/summary/下一步）；要正文用 **`alma ref resolve <uri> --full`**（`file` 仅当存在、非目录、≤512 KiB 时内联正文，`references/providers.ts:499`；`thread` 用 `alma thread messages <id> 20 --full --offset 0` 分页读原文）；另有 `ref search / backlinks / outlinks / related / link / unlink / graph / snippet / open / context / token` | 比「全文塞上下文」省 token；比报告里 Skills 渐进披露粒度更细（对象级） | yy 可借「卡片 + 按需 resolve / 分页读原文」；落点可从现 `@` 文件引用与 `library_open` 扩展 |
| 文档解析 | `electron/server.ts`：**DOCX 用 `mammoth.extractRawText` 抽正文为 TextPart**（`server.ts:80, 14657, 14817`）；**PDF 只对 anthropic/google/openai/copilot 直传原始 PDF part**（`PDF_CAPABLE_PROVIDER_TYPES`，`server.ts:14661, 14837-14855`），不支持的 provider 替换为占位文本并明确告知用户；CSV/TSV/Office/图片/PDF 在 UI 有预览（`file-list`、`ap_preview_office.go`） | 印证报告 §四.2「编程型不内置云端解析管线」；DOCX 本地抽文本、PDF 靠模型多模态，无能力者明确占位 | 直接可借：yy `library` 的二进制占位可升级为「DOCX 抽文本 / PDF 能力白名单 + 明确占位」，不再假装读过 |
| 检索通道 | ① `alma thread search` + `alma messages search`（SQLite FTS：`messages_fts` contentless 表+映射，`server.ts:37117-37128`；`--since/--until/--thread/--project/--role/--json`）② `alma memory search`（sqlite-vec 余弦）③ `alma activity search [semantic <q>]`（屏幕 OCR 语义检索）④ `alma group search/history`、`alma mail list/show`、`alma skill search`、`alma ref search` | 比编程型「只靠文件工具 grep」多跨会话/消息/记忆/活动/邮件多通道，但仍是分通道而非整库向量 RAG | yy 可借「多通道但各有边界」：消息 FTS、记忆检索、资料库分开，并配「读原文 / 跟分页 / 引用 id」指南（alma 已有 `contextRecallGuidance`） |
| 时间线索 | `references/timeClues.ts` + `temporalIndex.ts`（zod 事实 schema：title/quote/state 四态/eventDate/dueDate/completedDate，校验「承诺/计划不是完成」）；UI Time clues 索引；提示词声明它是「原始日期表达索引，不是任务清单、不负责提醒」 | 6 家未见把日期表达单独抽索引 | 可作 yy `worklog` / `@` 引用的后续（P2） |
| 外部知识 | 15 个官方一键 MCP 集成 + 自定义 stdio/HTTP MCP + OAuth；52 个内置 skill（含 `google-drive` 等）；`alma ref resolve --full` 可读 `alma://mcp/...` | 与 Claude Code/Codex 的 MCP 路线一致 | yy 已有 MCP/网关，不需改 |

### C. 定时任务与唤醒：cron（进程内）+ heartbeat + webhook + daemon/Alma Server

| 问题 | alma 实现（证据） | 与报告 6 家对比 | yy 可借 |
|---|---|---|---|
| 创建方式 | `scheduler` 内置 skill（16,260 B）教模型用 **`alma cron add <name> <at|every|cron> <schedule>`**，选项：`--mode main|isolated`、`--prompt`、`--thread-id`、`--deliver-to` + `--delivery-platform telegram|discord|weixin|feishu|lark`、`--via-agent`、`--model`、`--reasoning-effort`、`--timezone`、`--timeout`、`--mcp`；`alma cron list/update/run/history/enable/disable/remove --json`；`alma heartbeat ...`、`alma webhook ...`（`bin/alma` MAIN_HELP、`skills/bundled/scheduler/SKILL.md`） | 与 QwenWork/Claude Code「对话让 AI 创建」一致；参数比 Antigravity `/schedule` 更细（模型/思考深度/超时/渠道/时区/交个人 agent） | yy 的 `/schedule add every|daily` 可补：cron 表达式、时区、每任务模型/思考深度/超时、main 注入 vs isolated 新会话、渠道投递、`--json` 历史 |
| 调度与持久化 | `electron/services/cronService.ts`（98,944 B）：JSON 文件 `~/.config/alma/cron/`（jobs + runs）+ `croner`（cron）+ `setInterval`（every）+ 分片 `setLongTimeout`（at，按绝对 `dueAt` 重算，`scheduleJob` 1457-1555）；**跑在 alma-server 进程内**；`cron.defaultTimeoutSeconds` 默认 600s；stuck watchdog（timeout / orphaned）；**重启恢复**：被重启打断的 run 标 `resumedAfterRestart` 或恢复其线程（713-746）/失败记 `RESTARTED_RUN_ERROR`（993）；**一次性过期且未跑→启动立即执行**（1478-1487「is in the past, executing now」）；`cron`/`every` 未见补跑分支 | 对应报告三层里的**本地后台调度**（需 server 进程在跑 + 系统唤醒）；比 QwenWork 桌面版多了「一次性过期补跑 + 中断 run 恢复」；无托管云调度 | yy 已有同层能力（进程退出不能自唤醒、启动补跑一次）；可借 run 历史状态（ok/skipped/failed/running）、超时看门狗、重启恢复 run、每任务模型/时区 |
| 唤醒 / 常驻边界 | ① 桌面 App 运行（tray 常驻）；② **后台守护进程**：`alma daemon install/status/restart/logs` 用 **macOS launchd LaunchAgent / Linux systemd --user**（`desktop-native/internal/daemon/daemon.go:1-35`），在端口 23001 与桌面 App 无缝交接（`settings_daemon.go`）；**Windows 明确 `ErrUnsupported`**（`daemon_other.go`）；③ **Alma Server**：Linux 服务器 / Docker 镜像 `ghcr.io/yetone/alma-server`（`website/zh/guide/server.md`），headless 常驻、手机/浏览器/终端接入；④ **不能把睡眠/关机的电脑唤醒**（`powerSaveBlocker` 仅 screen-live 防显示睡眠，不用于 cron） | 三层对照：alma **没有会话内 cron 工具**；cron = 本地后台层；「关机也能跑」靠**自托管 Linux Alma Server/Docker**（非托管云，不在本机）；也没有 Pi 式「OS 任务计划调 `-p`」的官方路线 | yy 可借：① daemon/服务常驻 idea（Windows 服务或任务计划 + 开机自启）；② 如实告知「本机调度需 yy 运行 + 系统唤醒」，关机需求引导 OS 任务计划程序调 `yy -p` 或 Linux/云侧 headless；③ 休眠恢复后补跑策略显式 |
| 结果投递 | `executeJob`：`main` 注入指定 thread、`isolated` 新开临时会话；结果 `--deliver-to`（五渠道，需显式平台）或 `--via-agent`（交个人 agent 读 USER.md/记忆决定是否以及如何告诉用户，没事沉默）；失败/超时也发通知到 deliver-to；`alma cron history` 记 ok/skipped/failed/running；`main` 继承会话思考深度、`isolated` 用默认；连续检查链先建最后一项、成功后 `alma cron disable` 关后续 | 比各家多 `--via-agent` 与显式平台，避免按数字 ID 猜平台 | yy 可借「结果交个人 agent 决定是否打扰」与每任务参数、平台白名单 |
| 心跳 | `electron/services/heartbeatService.ts`（41,182 B）：默认关，默认 30 分钟、活跃时段 8–23 点；在主会话周期触发一轮 agent turn，读 `~/.config/alma/HEARTBEAT.md` 巡检；无事回 `HEARTBEAT_OK` 被抑制不外发，有事才告警；`alma heartbeat enable/disable/interval/config/status/patrol` | 6 家无此形态；不绑当前会话、OK 抑制噪声 | 可借：独立于定时任务的一层轻巡检（默认关 + 活跃时段 + OK 抑制） |
| 外部事件唤醒 | **Webhooks**（`server-go/internal/webhooks` 3 个生产文件；`scheduler` skill）：`alma webhook add <name> --verify hmac|github|stripe|slack|standard|token --events ... --prompt "{{event}} {{payload.*}}" --target run|inbox|thread --allow-ip CIDR --rate N`；`alma webhook listen 0.0.0.0:23100`（监听器默认关，只服务 `POST /hooks/<name>`）；GitHub/Stripe/Slack/Svix 签名超 5 分钟拒绝；同 delivery id 72h 去重；`{{payload}}` 截 16KB；**payload 是外部数据不是用户指令** | 比通用「事件推入会话」更接近可审计网关（验签+去重+IP 白名单+限速+默认关） | P2：等 yy 需要事件驱动（GitHub/CI/邮件）再借；默认回环只读 |

### D. 这三维度给 yy 的净新增可借项（并入 §3 编号）

| 编号 | 特性 | 来源 | 说明 |
|---|---|---|---|
| P0-10 | **配置自查 + 受控代改**：`yy config get/list` 只读输出当前设置；`yy-guide`/`yy-self-management` 内置 skill（先查再改、禁猜键名）；`update_settings` 后端工具（schema 校验 + 快捷键冲突 + 签名 + 热更新），敏感项拒绝模型改；模型 shell 身份标记（如 `YY_TOOL_CALL_ID`）对最终动作做 CLI 级 `userOnly` 拒绝 | alma `self-management`/`alma-guide` skill、`alma config get/set/list`、`ALMA_TOOL_CALL_ID` userOnly | 与主流报告 §8 P0/P1 同一结论；alma 给出「skill + CLI + 调用者身份拒绝」的落地形态 |
| P0-11 | **统一引用对象（双链）**：文件/会话/消息/记忆/技能/项目/主机等统一 `yy://kind/id` 与 `@` 内联；提示里只放短卡片；按需 `resolve --full`（file ≤512 KiB / 会话分页）；backlinks/outlinks/graph/pins | alma `references`（26 种 kind、`alma ref *`） | 对应主流报告 P2-2 显式注入入口；比单独资料库标签更通用 |
| P1-11 | **文档解析两档**：DOCX 抽文本为 TextPart（mammoth 式）；PDF 只给支持原生 PDF 的 provider，其他模型返回明确占位提示（不假装读过）；CSV/Office 预览 | alma `server.ts` DOCX/PDF 分支 | 直接回应主流报告 P2-1 |
| P1-12 | **调度增强**：cron 表达式/时区、main vs isolated、每任务模型/思考深度/超时（默认 600s 可改）、run 历史状态、超时/孤儿看门狗、重启恢复 run、一次性过期补跑、`--via-agent` 交个人 agent 决定是否打扰、连续检查链成功后自动 disable 后续 | alma `cronService.ts` + `scheduler` skill | 在 yy 现有 `/schedule` 上增量，无需云端 |
| P1-13 | **心跳巡检 HEARTBEAT.md**：默认关、30 分钟、活跃时段、主会话醒来、`HEARTBEAT_OK` 抑制噪声、群聊巡逻冷却 | alma `heartbeatService.ts` | 独立于 cron 的轻量巡检层 |
| P2-14 | **Webhook 事件网关**：多方案验签、5 分钟窗口、72h 去重、IP 白名单、限速、payload 16KB 截断、监听器默认关、`--target run|inbox|thread`、payload 当数据不当指令 | alma `server-go/internal/webhooks` + `scheduler` skill | 需要事件驱动时再做，先只读事件源 |

**这三维度对 alma 的不借项**：① 不借「模型可无约束 `alma config set` 全量设置、无 `~/.config` 路径级写保护、无自动化/权限设置的人工闸」（yy 保留 `ProtectedConfigWrite` + `floor-yy-data` 红线 + 受控 `update_settings`）；② 不借全量 26 种 reference（yy 先做文件/会话/消息/记忆/技能/项目几种）；③ 不借 launchd/systemd（yy 在 Windows，用任务计划/服务或 OS 计划任务调 `yy -p`）；④ 不借托管云调度（alma 也没有，用自托管 Alma Server 替代）。

## §3 yy 可借鉴特性总清单（按优先级）

### P0（低风险、单机可落地、跨报告互证）

| 编号 | 特性 | 来源 | 为什么值得 | yy 落点 / 注意 |
|---|---|---|---|---|
| P0-1 | **审批交互四件套**：① 决策回执行（✓ Approved · 12s ago / ⊘ Denied · 理由，含授权范围）② 风险 pill + 依据来源三态（模型判断 / 规则命中 / 无法判断所以先问）③ **带理由拒绝**（`AnswerDenyWithReason`，理由进回执与下一轮模型上下文）④ 桌面通知可操作（Allow / Deny） | alma 审批卡；Lody `permission-requests`；Hey Momo 动作卡/回执 | 三份独立来源指向同一方向；yy 模态授权模型已强，缺的是反馈闭环与「拒绝原因可达模型」 | `approvaldialog_view.go`、`approvaldialog.go`、`internal/approval/approval.go`（加答案类型）、`internal/platform/notify.go`（动作按钮需先做 Windows toast 探针） |
| P0-2 | **审批/ask-user 文案与结构细节**：答后一行记录、撤回不留记录；建议答案标记（always 永不作为建议）；长期选项收进菜单不占主按钮；答案原词不改写；输入静默/防误触（新弹窗短暂忽略 Enter） | Lody `permission-requests`；alma 审批卡（`Allow in This Chat`、risk pill） | 低成本纯 UI/文案；防止「误按 Enter 通过/拒绝」 | 同上 + `approvaldialog.go` 键盘处理；模态刚出现时忽略 Enter/Esc 200–500 ms |
| P0-3 | **ask-user 升级**：选项对象化 schema（`description / multiSelect / recommended / preview`，兼容旧 `[]string`）；Recommended 徽章；描述 2 行 hover 全文；`Later` 折叠；请求消失/超时时已填草稿回到 composer；聊天流渲染**问答总结卡**（问题 + 选中/自填 + Dismissed）；选项区限高滚动 | alma ask-user 卡 | yy 当前所有题都按多选、答后仅一行 note、取消即清空草稿；四项可独立小改 | `internal/tools/inputs.go`、`internal/app/askuser.go`、`askuserdialog.go`、`stepview.go`；注意 schema 变更影响提示预算/golden |
| P0-4 | **上下文压缩增强**：① 摘要后跑「骨架检查 + 上版 Constraints/Hard facts verbatim 回填」② 被压缩原文落本地归档并在摘要带 `<compaction_archives>` 指针（GAP-11）③ 压缩时清旧工具输出（保留最近 N token）④ 从 provider「prompt too long」拒答解析真实上限并下调阈值 | alma Agent 内核（`compaction-checkpoint.ts`、`compaction-archive.ts`、`tool-output-clearing.ts`、`contextLimits.ts`） | yy 已有三层压缩与摘要，缺的是「细节不丢」「可回原文」「上限校准」 | `internal/compact`、`internal/app/compactrun.go`、`internal/runtime`；摘要模板与 golden 需更新 |
| P0-5 | **工具治理**：① 工具参数自愈（字符串数字、近似参数名、缺省默认）② 执行期输出压缩开关（RTK 思路：在工具执行时压缩而非事后截断）③ hooks 增 `tool.willExecute`（可取消）/`tool.didExecute`/`tool.onError` ④ 显式规则：默认线缆集、常亮集、宠物工具随行（如 `bash_async`→`task_status/task_stop`）、**默认不得全目录上线**，并加回归测试（引用 PM-011 / PM-126 事故） | alma Agent 内核（`activeToolSet.ts`、`toolCallRepair.ts`、`rtkBridge.ts`、`toolHooks.ts`） | yy 50 工具/默认 15 已是线缆过滤，但缺中途搜索激活、参数自愈、输出压缩、hooks 取消点与显式回归 | `internal/tools`、`internal/toolsurface`（加常亮/宠物/默认线缆集与测试）、`internal/hooks`、`internal/runtime` |
| P0-6 | **记忆规则层**：① 记忆条目加 `source`（user/assistant/tool），`tool/assistant` 永不能改写或合并 `user` 规则（U>T>A 写闸，拒绝并计数）② 硬字面量溯源校验（端口/路径/错误码/版本号/非日期数字须来源原文出现；日期 ±5 年例外）③ 零注入门（检索相关性低于阈值就不注入，不硬凑 4 KB 索引）④ supersede 链 + 写前归档（旧版保留可恢复，替代直接 `os.Remove`/覆盖） | MemKernel（`mk_store.cpp:1676-1712`、`lody-memory.md` 的「有界数据注入」）；alma 记忆/压缩（原文可查） | 直接对应 yy 现有 MEM-03 与「不可逆丢数据」风险；全部可落在现有 Markdown 体系内，无需向量库/模型 | `internal/memory`（写入/覆盖/索引）、`memory_write`/`worklog_write`/`/memory tidy`、`internal/app/memorycmd.go`；需加回归测试 |
| P0-7 | **变更与 diff 体验**：① Edit/Write 聊天内联折叠 diff（带 `start_line` 编号/语法着色/最多 20 行 360px/流式跟随末尾除非上滚/可关）② 改动构成悬停分类（代码/测试/mock/生成/文档，按路径约定）③ 回复后变更清单显示目录 + 逐文件计数 + 点击直达该文件 diff ④ 行级 Markdown 评论，可一键发回 composer（可选发到 PR） | alma UI（`w6_diff.go`、`ux62_change_kinds.go`、`w5_changes.go`）；Lody `diff-viewer` | 纯本地只读，零安全面；对开发者日常「看改了什么」收益直接；yy 已有 `turnchanges.go`/`stepview.go`/`diffview.go` 可增量 | `internal/app/stepview.go`、`turnchanges.go`、`difflist.go`、`diffview.go`；注意长会话性能（按需算分类） |
| P0-8 | **bot 透明化**：`/bot` 等价说明（UA、限速、是否读 robots、headless 回退、失败处理）；`fetch_url` 读 robots.txt 并加并发/体积/超时上限；`library_add` 已读 robots 对齐 UA 与限速；可选 Web Bot Auth（Ed25519）签名与公钥目录 | Hey Momo `/bot` 页；alma 抓取（websites 侧） | 抓取对象站点的可预期性，减少被封/误判；与前两份抓取审计（webxtract / crawl-site）结论互补 | `internal/runtime/tools.go`（`FetchText` UA `yy/0.1`、512 KiB / 6,000 字符）、`internal/runtime/search.go`、`internal/library`；文档页放站点/仓库 |
| P0-9 | **线程状态账本 + 回归 fence**：把「快照只允许有证据删除消息」「live write 标记」「tombstone」「路径替换原子事务」「每消息身份用发送身份（optimisticId）」写成 yy 自己的规则文档，并先审计 `internal/remoteclient`/手机端合并路径 | alma 线程账本 9 条 + send-key 3 条 + CI fences（`sent_float_once_test.go` 等） | yy 有桌面 + 手机遥控两套消息视图，与 alma 多端同构；alma 的血泪教训是反复复发的 P0 事故族 | `internal/remoteclient`、`internal/relay*`/`remote` 投影、`mobile/`；先只读审计再补 fence |

### P1（需设计/实验）

| 编号 | 特性 | 来源 | 要点 |
|---|---|---|---|
| P1-1 | **Git 面板**（分两阶段） | alma UI（`artifacts_git*.go` 9 文件 / 3,207 行） | **阶段一（只读）**：History 列表 + commit 详情（消息/stat/逐文件 diff）+ ahead/behind + 分支列表 + PR 状态/checks（`gh pr view`）；**阶段二（写）**：branch checkout/create、stage/unstage/discard（diff 预览+确认）、commit 框 + 模型生成消息、stash、PR 动作只把结构化 prompt 发进对话走既有审批。保留 yy 现有逐文件版本时间线/minimap/undo 与 `runGitReadOnly`（不放宽只读护栏，写走新白名单执行器 + 审批 + 审计 + `workspacelock` 协同） |
| P1-2 | **ACP 外部编码 agent 接入** | Lody（8 个 ACP 扩展 + `acp-feature-support` 矩阵）；alma（`acp-session-manager.ts` 91.7 KB、`acpx`、子代理 Claude Code/Codex） | 先出可行性评估：认证、权限映射到 yy 审批/红线、会话恢复、Windows 兼容；最小闭环可只做一个 agent（Claude Code 或 Codex），把外部 agent 当 provider 或子代理 |
| P1-3 | **WebView2 预览元素级批注 + 视口切换** | Lody `preview`（元素批注回传、响应式视口、cookie 导入、tunnel、模拟器预览）；alma Chrome Relay；Hey Momo 三层执行位置 | 最小版：面板「点选元素 → 截图/坐标/选择器/文本 → 回输入框引用」+ 桌面/移动视口；cookie 导入与 tunnel 单列安全设计；长期方向：Chrome 扩展独立 tab（只读该 tab、永不代填密码/卡/OTP、永不按 checkout/pay/book、device token 只存 hash） |
| P1-4 | **命令面板 + 项目内容搜索 + 设置搜索定位** | alma UI（`palette.go` 93 注册项 + 文件组 + 会话/内容搜索 + 最近查询 + 模糊排序；`ux18_search.go` ⌘⇧F；`settings_search.go` 滚动到卡片+脉冲） | 复用 yy `slash.go`/`atref.go`/`settingsindex.go`/`rg` 数据源；先「命令 + 设置跳转 + 最近会话 + 当前项目文件」四组；注意与 yy 现有 Ctrl+F 会话查找、Ctrl+Shift+F `/search` 的快捷键冲突 |
| P1-5 | **侧栏收件箱化** | alma UI（`ux_inbox.go` Working 折叠组、`ux26_failbadge.go` 失败红点、未读、`ux28_snooze.go` 1h/3h/今晚/明天/下周、`ux38_archive.go`、`ux29_hovercard.go`、`ux72_spaces.go` 工作区分组） | 先做「Working 折叠 + 失败红点 + 未读 + 归档」小闭环；Snooze/工作区/GTD 后置；数据从 `runstatus.go`/`tasks.go` 取 |
| P1-6 | **GenUI 声明式围栏** | Lody `packages/genui`（`genui` 代码块、`UiNode` + `SurfaceState`、流式部分编译、模型不产出可执行 Web 代码）；alma 4 个 GenUI 工具 | 在 yy Markdown 渲染里加 `genui` 白名单组件（不执行模型代码），与 yy 既有「生成式界面选声明式侧」判断一致 |
| P1-7 | **多 agent 协调四规则** | Lody `session-orchestration` / `agent-collaboration`；alma `lead/legion/swarm/board/team` | 链深上限（≤16）、角色冻结、完成回执自动唤醒父会话、子会话折叠且不产未读；落到 yy `orchestrator` / `research` / `fanout`；alma 的 lead/swarm/board 可作将来 UI 参照 |
| P1-8 | **Agent Role + Prompt Shortcut** | Lody `agent-roles` / `prompt-shortcuts`；alma `Agent Roles` / prompt apps | Role = 一台机器/Provider/模型/推理强度/权限/默认指令/Memory 的可被模型发现的 `@alias` 预设（按次冻结）；Prompt Shortcut 支持 `@file/@role` 与作用域；yy 已有 7 个 provider 预设 + 自定义命令可升级 |
| P1-9 | **Skill 多文件 bundle + 内置目录** | alma 52 bundled skills（SKILL.md + scripts/references/playbooks，状态与 offer 分池）；Lody skills-lock.json / 官方 skills 子模块 | yy `skill_install` 只写单文件 SKILL.md；扩为多文件包 + 校验 + 精选内置目录；可顺带借 alma 的 skill 自动提取/推荐（afterturn/skillextract）评估 |
| P1-10 | **工程门禁补强** | MemKernel `audit`（`re.*` ≤15、核心文件 ≤2500 行、禁用符号、JSON violations）；Lody 删除浅测试 / 边界检查脚本 / Spec-Note-AGENTS 维护即读；alma「纯函数 + Go 孪生 + 共享 golden」与黑盒契约测试 | 在 yy `internal/archtest` 增优雅度门禁；把「删浅测试」写进测试规范；对关键判定（压缩摘要、提示拼装）保留共享 golden |

### P2（观望 / 按需）

旁聊右栏 tab + 选中文字引用胶囊（yy `/side` 可升级）；分屏会话（嵌套行列、拖拽停靠）；提示暂存 `Ctrl+S`；队列拖拽排序；悬停卡互斥（同时只开一张）；模型模糊搜索；项目脚本按钮（package.json scripts/Makefile/go/cargo）；Task 子代理卡（点阵、耗时、Resume）；用量上限横幅（重置时间 + 恢复后自动续跑）；显式完成工具 `AttemptCompletion`；`/review` 单文件 HTML 报告（`npx lody review` 思路）；CSV/Office 预览；终端关闭确认；多机 daemon/配对令牌体验；`memkernel serve` 作为可选外部记忆后端经 MCP/skill 旁路 A/B（需 Python 3.12 + 1.3 GB 模型 + 1.71 GB 显存，等 yy 触发阈值后再评估）。

## §4 明确不借（附理由）

| 来源 | 不借项 | 理由 |
|---|---|---|
| alma | Node/Go 双后端与 strangler、`server.ts` 47k 单文件、`internal/app` 1,335 文件单包、Vercel AI SDK 依赖、vendored MyGo fork（2.67 MB 补丁） | yy 是单 Go 二进制、无历史包袱；双实现/单包/单文件是维护成本反例；yy 依赖 MyGo 更新版本 |
| alma | `Run every tool without asking from now on`、`Trust this project – stop asking for its tools` | 全局/项目级免审批，削弱 yy 现有「unsafe 仅会话级 + 12 类红线（112 条用例） + 签名规则」模型 |
| Lody | E2EE 工作区（签名账本/epoch/后量子签名/iroh）、Loro/Flock/Roost CRDT、团队账号/计费/后端、Electron 壳、Rust 重写 daemon（911k 行） | yy 单用户本地，远程已有自签 TLS + 证书钉扎 + 自托管中继（Tailscale/CF）；不需要重造分布式协作与 24 crates 的 Rust |
| Hey Momo | 代打电话（+1 限定、录音法规、Twilio/OpenAI 语音依赖）、社交层（朋友/群/Momo Town）、账号体系、支付代下单、每日模型审查、广告像素 | 与 yy 定位/合规面不符；闭源不可核验 |
| MemKernel | 5 区固定字节 C++ 存储与 `.npz`、双 GGUF 模型（1.3 GB）+ llama.cpp 分支、C11 实时 ABI、dsh 插件 | yy 记忆是 Markdown + 零依赖；直接集成代价高，基准在 SWE-Bench-CL 上 12/19 与无记忆持平；只借规则层，作为可选服务候补 |
| 全部 | 照搬快捷键/像素 parity/整页交互 | yy 是 Windows/中文优先，且已有大量自身快捷键与门禁 |

## §5 建议落地路线（批次）

| 批次 | 内容（对应 §3 编号） | 性质 | 风险/门禁 |
|---|---|---|---|
| **B1** | 审批交互四件套 + 文案细节 + ask-user 升级（P0-1、P0-2、P0-3） | 交互/接口小改 | 改 `internal/approval` 公共类型需同步 agent 循环/远程协议/审计；ask-user schema 变更影响提示预算与 golden；通知动作需 Windows toast 探针 |
| **B2** | 压缩增强 + 工具治理（P0-4、P0-5） | 内核健壮性 | 摘要格式改动影响 golden；`repairToolCall` 与输出压缩需回归真实 tool 行为；`toolsurface` 规则需测试（默认不得全目录上线） |
| **B3** | 记忆规则层 + 记忆注入/召回指南（P0-6 + P1 中的 memory 小件） | 数据正确性 | 写入闸/溯源校验需覆盖已有 memory 文件兼容；`/memory tidy` 归档可恢复（MEM-03） |
| **B4** | 变更/diff 体验：内联 Edit diff、改动构成分类、回复后清单、行级评论（P0-7） | 纯展示/本地 | 长会话性能（按需算分类）；diff 解析复用现有 `diffview` |
| **B5** | Git 面板只读阶段（P1-1 阶段一）+ bot 透明化（P0-8） | 只读/抓取策略 | 只扩只读 git 子命令白名单；`fetch_url` 改 robots/限流需回归现有抓取测试 |
| **B6** | 命令面板 + 项目搜索 + 设置搜索定位 + 侧栏收件箱最小版（P1-4、P1-5） | 导航/检索 | 快捷键冲突（Ctrl+F / Ctrl+Shift+F）；状态来源确认 |
| **评估批** | ACP 接入（P1-2）、预览元素级批注 + 视口（P1-3）、GenUI 声明式围栏（P1-6）、多 agent 四规则（P1-7）、Agent Role/Prompt Shortcut（P1-8）、skill bundle（P1-9）、工程门禁补强（P1-10） | 设计方案先行 | 各自独立评审，不动主流程；触发条件满足再做 |

## §6 未验证项（各分报告汇总，详见原文）

1. **alma**：未运行桌面 App/服务/Web WASM；只跑了 `internal/ledger`（ok 0.822 s）与 11 个 app fence（5.184 s 全过）；`TestEntryMotionIsEarnedNotDrawn` 因 CRLF 检出 panic（环境差异，非代码 bug）；未跑 server-go / 契约套件 / 移动构建；`server-go` turn 移植当前覆盖面未实测；55 为 `rawBuiltInTools` 源码键计数、~145 为注释口径；未读 `server.ts` 全文；「本地遥测硬禁用」在 `CLAUDE.md`/`docs`/`website/docs-src/features` 中 grep 未命中，标为未验证（见 §2 隐私行）。
2. **alma UI**：未运行窗口；视觉/动效/键盘行为全为代码审读；「yy 没有」以 grep 为准；Windows 通知是否支持动作按钮未探针；ask-user 新字段对提示预算影响未核对。
3. **Lody**：未安装 `node_modules`、12 个子模块未初始化、Rust `cargo test -p lody-kernel` 因 git 依赖 `loro-repo` rev 拉取失败 exit 101、`node --test` 缺依赖 exit 1 → 所有功能结论为文档/源码审读；基准/发布路径未验证。
4. **Hey Momo**：未注册/未登录 `/app`；能力来自公开页/隐私政策/前端 chunk；首页展示 Ask a friend's Momo 与隐私政策「Momo Town 下线」口径冲突未验证；1:23 宣传片未看；未核实第三方调用与主体信息。
5. **MemKernel**：未下载 1.3 GB GGUF 模型（真实语义召回/延迟/显存未测，3 个 skip 中 2 个因此而来）；未编译 C++、未跑 `test_capi`；未核对 wheel 与 HEAD 源码二进制一致；未跑 benchmarks（作者自测、v0.5 冻结、v1.1/1.2 未重跑）；「hardware-enforced」实为进程内 C++ `can_override` + `SourceLockError`，未见 TEE/硬件隔离。
6. **yy 侧**：所有「yy 现状/缺口」来自代码审读与 grep/README/facts，未在本轮运行 yy 桌面窗口或测试；facts 计数随并行会话漂移（本报告写于 `HEAD 031e4a7`；交叉验证时 HEAD 已至 `da0a564`，facts 489/93,720、370/78,527、1,612 Test，yy 现状需按 HEAD 复核）。
7. **§2.1 补篇（alma 三维度读码）**：未运行 alma；`cron` 的 croner/`setInterval` 在被系统挂起/休眠后是否补跑未见代码分支（只确认 `at` 过期补跑与重启恢复 run）；`cronService.ts` 内未检出自动批准（cron 回合如何过工具审批未逐行核对）；`alma config set` 未见模型 shell 禁用（除 defaultModel 校验），`~/.config/alma` 亦未见路径级写保护（只按 Bash 审批/信任层推断）；`alma ref resolve --full` 对 DOCX/PDF 不做解析抽取，只是原文读取（`file` 仅存在、非目录、≤512 KiB 时内联）；mammoth 仅用于附件转 TextPart；`cron`/`every` 与 `every` 的时区/间隔相位语义未实跑；webhook 与 heartbeat 未实跑。

## §7 下一步（编号选一个，可连续执行）

1. 出「B1 审批 + ask-user 交互规范与实现方案」：合并 alma/Lody/Hey Momo 结论（决策回执行、风险 pill + 依据来源、带理由拒绝、通知 Allow/Deny、答后一行记录/建议答案/原词不改写、ask-user 选项对象化/总结卡/草稿回填），先出设计不改码。
2. 出「B2 压缩增强 + 工具治理方案」：硬事实回填/原文归档/清旧工具输出/拒答学上限 + `repairToolCall`/输出压缩/hooks 取消点/`toolsurface` 常亮·宠物·默认线缆集规则与回归。
3. 出「B3 记忆规则层方案」：U>T>A 来源分级写闸、硬字面量溯源、零注入门、supersede 归档（MEM-03）+ 记忆进 messages/召回指南/`/memory tidy` 三层 sleep。
4. 出「B4 变更与 diff 体验方案」：Edit/Write 内联折叠 diff、改动构成分类、回复后变更清单、行级评论发回对话（落点 `stepview.go`/`turnchanges.go`/`difflist.go`/`diffview.go`）。
5. 出「B5 只读 Git 面板 + bot 透明化方案」：Git History/commit 详情/ahead-behind/PR 状态 + `fetch_url`/`library_add` robots/限流/`/bot` 页（含可选 Web Bot Auth）。
