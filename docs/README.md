# yy docs 索引

> 本目录的**唯一人读索引**。机器可读元数据在 [`registry.json`](registry.json)；门禁由 `internal/archtest/docs_test.go`（D0–D13）检查；命名规则、维护约定与 P2/P3 门禁见 [`docs-governance.md`](docs-governance.md)。

## 状态图例

- 🟢 **active** — 当前有效，改代码前先读
- ✅ **implemented** — 已实现的设计，追溯用
- 🟡 **todo** — 计划中（见下方「计划（todo）」）
- 🔵 **reference** — 调研 / 审计 / 冻结参考（按 `as_of` 读，不要求最新）
- 📜 **log** — 只追加日志

## 宪法与路线（active）

| 文档 | 说明 |
|---|---|
| [`port-design.md`](port-design.md) | 🟢 移植设计方案 · 阶段目标 · 验收标准 |
| [`security.md`](security.md) | 🟢 安全模型与边界（shell 有 OS 沙箱：Windows / Linux；审批不是隔离边界） |
| [`release.md`](release.md) | 🟢 发布与自动更新（构建、签名、回滚） |
| [`roadmap.md`](roadmap.md) | 🟢 后续开发路线图 |
| [`next-phase-plan.md`](next-phase-plan.md) | 🟢 下阶段开发计划 · 阶段目标 · 验收标准（P0 决策门 → P1 安全止血与文档真实化（已完成） → P2 工具面单一真源与默认极简（已完成） → P3 外挂化治理 → P4 评测与门禁 → P5 按需） |
| [`docs-governance.md`](docs-governance.md) | 🟢 docs 治理方案 v2（命名规则、registry schema、门禁 D0–D13、维护约定） |
| [`product-discipline.md`](product-discipline.md) | 🟢 产品纪律（目标、漂移轴、需求准入审计清单：目标漂移 + 安全风险 + 删/并/下线；PR 模板与 `TestProductCoreGate` 门禁） |
| [`handover.md`](handover.md) | 🟢 交接当前状态（入口、门禁命令、下一步；历史批次见 `handover-log.md`） |
| [`dbx.md`](dbx.md) | 🟢 DBX 接入 yy：数据库操作指南（MCP / CLI / Skill 三条路线、权限双闸门、坑与验证清单） |

## 对比与设计（active / implemented）

| 文档 | 说明 |
|---|---|
| [`yy-vs-teststudio-agent-compare.md`](yy-vs-teststudio-agent-compare.md) | 🟢 yy × TestStudio Agent 层交叉比对（唯一权威；**§20 为 2026-12-24 最新深度运行时交叉验证**（`yy da0178f × TS 11211f03`）：6 处默认值/接线纠偏、入方向三层护栏 vs OS 写沙箱与 HMAC、工具并发/截断/结束态/防胡编/记忆/观测评测对照、优缺点总表与映射 GAP 的双向借鉴路线，优先于 §0–§19 历史快照） |
| [`eval-set-design.md`](eval-set-design.md) | ✅ 评测集设计（S1–S5 已落地 `internal/eval`，含回放层与 OpenAIJudge） |
| [`sandbox-rules-design.md`](sandbox-rules-design.md) | ✅ 沙箱路径规则表设计（已落地） |
| [`remote-relay.md`](remote-relay.md) | ✅ 盲中继 `yy-relay/1` 最小版（透明转发 + 一次性 ticket + 心跳 + 替旧 + 配额；TLS 1.3 端到端，中继看不到明文；`cmd/yyrelay`、桌面设置卡片与手机配对页已接通）；§5 使用含三种外网方案：自建 yyrelay（VPS + 反代）、Cloudflare Tunnel + 本机 yyrelay、Tailscale 直连（不经中继） |
| [`artifact-preview-design.md`](artifact-preview-design.md) | ✅ Artifact 预览与安全渲染面（`yyart://` + `PageOptions.Untrusted` + CSP + 版本列表，已落地） |

## 计划（todo）

| 文档 | 说明 |
|---|---|
| [`agent-desktop-integration-plan.md`](agent-desktop-integration-plan.md) | 🟡 agent-desktop P0 接入方案（只读 MCP、参数红线、关停 7 个原生桌面工具、3–4 天） |
| [`remote-control-plan.md`](remote-control-plan.md) | 🟡 远程接管方案：设计、安全与开发计划（方案 A：GUI 当宿主；待评审决策 D1–D9 + 纪律准入审计 + 网络与连通 + 安全性评估与治理（R1–R16 / 红线 / 治理规则 / 应急 Runbook / 分阶段安全验收）+ P0 契约 → P1 最小闭环 → P2 审批与控制 → P3 打磨） |
| [`2026-12-20-side-chat-design.md`](2026-12-20-side-chat-design.md) | 🟢 `/side` 侧栏会话设计 + 裁剪版 v1 落地记录（`compact.Seed` 四段简报 6000 token 配额硬锚点不裁；隐藏临时只读会话注册在 `a.convs`、`meta.side` 启动清理、独立只读代理 `researchToolPool`+`readOnlyGate`、5 分钟墙钟；未做 `/side status`、审计 json、Esc、写权限） |
| [`2026-12-24-remaining-work-plan.md`](2026-12-24-remaining-work-plan.md) | 🟡 剩余工作开发计划：发布前必做 R1–R5（v0.2.2 发布/线上 CI 首跑/真机走查/记录回填）· 工程债 E1–E7（flaky 隔离、Actions SHA pin、cmd/yy 黑盒、低覆盖包、拆包、沙箱复核、macOS 评估）· 产品缺口 F1–F7；每项含阶段目标/开发计划/验收标准/测试用例/门禁，§5–§7 为 REL-01..14、MAN-A..F、CI-01..15 详细用例 |
| [`2026-12-24-gap-list-and-plan.md`](2026-12-24-gap-list-and-plan.md) | 🟡 三组材料对照缺口清单与改进计划（按优先级 P1–P6 六档共 26 项 GAP：P1 结束态/空回复/截断工具调用止血，P2 模型 429 退避与预算提醒及 L0/L1/L2 记忆闭环，P3 入方向定界/写前先读/PII 与压缩锚点，P4 测试与 CI 去水分及根规则文档防腐，P5 体验编排按需项，P6 暂缓项与受控替代路线）；含 §8 批次改进计划表与 §9 已具备能力防误报基线 |
| [`2026-12-24-teststudio-hardening-plan.md`](2026-12-24-teststudio-hardening-plan.md) | 🟡 运行时加固开发计划（TestStudio 交叉验证真收益落地，基线 `da0178f`）：批次 B0–B6 按 ROI 排序——B0 CI 红灯与覆盖率棘轮（GAP-13）→ B1 结束态与截断安全（GAP-03→01→02）→ B2 429 fallback 与退避抖动（GAP-04）→ B3 写前先读（GAP-09）→ B4 安全测试去源码字符串匹配（GAP-12 剩余；工具表行为断言门禁已落地）→ B5 `search_chats` 区间读取（GAP-06）→ B6 PII 外发确定性检测（GAP-10，硬前置审查报告 M1–M3）；每批含改动点/验收标准/探针/门禁影响，约 12–17 人日；含依赖图、门禁不放宽约束、条件收益与非真收益不进入本计划、5 项未验证 |

## 调研与审计（reference）

| 文档 | 说明 |
|---|---|
| [`audit-report.md`](audit-report.md) | 🔵 安全与质量审计报告（`as_of 5319a8d`，N1–N12 已修复） |
| [`adoption-plan.md`](adoption-plan.md) | 🔵 从 Pi / ConeCode / FreeHand / cove 取什么、怎么落 |
| [`internal-app-optimization.md`](internal-app-optimization.md) | 🔵 `internal/app` 优化方案（`as_of 6080193`） |
| [`mygo-research.md`](mygo-research.md) | 🔵 MyGo 生态调研 |
| [`harness-research.md`](harness-research.md) | 🔵 最小 harness vs 重 harness 对照 |
| [`pi-research.md`](pi-research.md) | 🔵 Pi 深度调研 |
| [`conecode-research.md`](conecode-research.md) | 🔵 ConeCode 深度调研 |
| [`antigravity-research.md`](antigravity-research.md) | 🔵 Google Antigravity 深度调研 |
| [`claude-code-best-practice-research.md`](claude-code-best-practice-research.md) | 🔵 claude-code-best-practice 深度调研 |
| [`agent-memory-context-research.md`](agent-memory-context-research.md) | 🔵 Agent 记忆与上下文仓库调研（长期记忆依据） |
| [`kubai-icons-usage-report.md`](kubai-icons-usage-report.md) | 🔵 Kubai Icons 体积与可用性实测（JS 打包 / 静态 SVG / go:embed 三口径；`as_of 1a6249b`） |
| [`liquid-glass-feasibility-report.md`](liquid-glass-feasibility-report.md) | 🔵 Liquid Glass 组件库落到 MyGo 的可行性（`plugins/glass` 实测、21 组件映射、§3.6 体积/帧耗成本模型；`as_of 1a6249b`） |
| [`windows-agent-toolkit-spec.md`](windows-agent-toolkit-spec.md) | 🔵 Windows Agent Toolkit 规格草案 v0.3.0（9 工具 / 96 op；评审后收敛 v1） |
| [`windows-agent-toolkit-spec-review.md`](windows-agent-toolkit-spec-review.md) | 🔵 对上述规格的评审（S1–S7、B1–B18、v1 范围建议） |
| [`agent-discipline-memory-token-design.md`](agent-discipline-memory-token-design.md) | 🔵 错误→纪律、任务→记忆、token 预算的自改进机制设计（轻量部分已落地） |
| [`sandbox.md`](sandbox.md) | 🔵 Agent Sandbox 的七道锁（推文提炼：进程组、环境变量、Mount+Namespace、bwrap、断网、OverlayFS） |
| [`agent-desktop-research.md`](agent-desktop-research.md) | 🔵 agent-desktop 调研与 yy 缺口分析（61 命令/三平台 vs yy 9 个 Windows 工具；G1–G10 缺口与四条补全路线） |
| [`corecoder-research.md`](corecoder-research.md) | 🔵 CoreCoder 调研与 yy 缺口分析（4,964 行极简 coding agent vs yy 43 工具；G1–G8 与 P0/P1/P2 方案；2026-12-19 复核：G1/G4/G6/G7 已收窄，仍缺三层压缩、coder 子代理、cwd 跟踪、provider 广度） |
| [`provider-breadth-evaluation.md`](provider-breadth-evaluation.md) | 🔵 Provider 广度评估（G8：非 OpenAI 兼容接口的适配成本、安全面与结论；本阶段不做，不承诺实现） |
| [`deepseek-harness-research.md`](deepseek-harness-research.md) | 🔵 DeepSeek Harness 深度调研（1.87M 行 TS / 447 包 / 86 工具；十条准则、15 项缺口、P0–P2 采纳路线与不照搬清单） |
| [`deepseek-harness-computer-use.md`](deepseek-harness-computer-use.md) | 🔵 dsh 0.3.0 Computer Use 深度调研（默认开启、应用级授权、四档打扰、held-input、输入空隙、app-cast）与 yy desktop 核心逐项对比 |
| [`browser-use-research.md`](browser-use-research.md) | 🔵 browser-use 调研（1.0 只暴露 browser_exec 等 4 工具；yy 右面板 WebView 6 工具；结论：通用浏览器用 Playwright CLI + skills，但 yy 的 bash Job Object 会杀掉 daemon，需 MCP `--persistent` 或常驻载体；browser-use 仅按需） |
| [`auto-pr/auto-pr.md`](auto-pr/auto-pr.md) | 🔵 agent 自动开 PR / 合 PR 的工作流（X 推文整理：规格先行、一 issue 一 PR、证据 + CI 看守、风险分级裁判不自审）；落地见 `scripts/auto-pr/README.md` |
| [`rsi.md`](rsi.md) | 🔵 RSI 全景（三道关/四级阶梯/自测题、172 method 论文全景、ConeCode RSI 子系统拆解与落地清单） |
| [`docs-code-gap-audit.md`](docs-code-gap-audit.md) | 🔵 docs × 源码交叉验证（20 条断言 / 7 处不符：research 可记住、security §5 自相矛盾、多处过期数字） |
| [`reference/README.md`](reference/README.md) | 🔵 TestStudio 参考文档索引（14 篇，`reference/teststudio/`） |
| [`size-startup-mobile-research.md`](size-startup-mobile-research.md) | 🔵 体积 / 启动 / 手机端实测（安装包 14.7 MB、exe 66.6 MB；去 goja -14.9 MB；窗口 0.30 s、首帧 104 ms；iOS/Android 构建阻塞与三条路线） |
| [`2026-12-20-long-running-harness-gap.md`](2026-12-20-long-running-harness-gap.md) | 🔵 长程 Agent Harness 工程清单 × yy 对照（27 项矩阵、P0 四缺口：Tiers 默认关 / run_script 与 prune 未外置 / 幂等键=CallID 且空 ID 无保护 / 无 run 级 checkpoint；已交叉验证并更正 16 处，§10；S1–S4 已落地（§11）；§8-4 实测 20k 输出 prune 省 86% token，`44-tiers-prune` golden 已补；`as_of 4131552`） |
| [`2026-12-20-rustxng-integration.md`](2026-12-20-rustxng-integration.md) | 🔵 RustXNG（SearXNG 的 Rust 版，自托管元搜索）能不能给 yy 用：本机实测 28.1 MB / 启动 222 ms / 38 引擎 / MCP 4 工具；无百度必应、中文不相关、有代理即禁用页读；AGPL 与三条接入路线 |
| [`2026-12-20-multi-agent-cost-benefit.md`](2026-12-20-multi-agent-cost-benefit.md) | 🔵 多 Agent 必要性评估：墙钟 `T=max(分支)+串行`、成本 `C≈Σ(共享+任务)`、可靠性 `∏p×∏交接` 三组公式与算例；yy 三档建议（T0 保持 / T1 只读并行值得做 / T2 写 worker 暂缓，前置幂等+checkpoint+单写者锁+trace+信封）；6 项未验证；§8 核验记录（框架同轮工具调用默认串行）；T1 `fanout` 已落地（§9） |
| [`2026-12-20-eval-verification-gap.md`](2026-12-20-eval-verification-gap.md) | 🟢 Osmani 五条验证判据 × yy eval/golden 差距表 + 落地记录（§8：yy.md 验证指令、bash 保尾截断、41–43 编码→验证 golden、只读 `yy eval` 子命令、台账 WrittenSince；**P1 已补**：`Check` 聚合差异上限 8 / `Detail` 4k / `Run` 60s+10min 超时预算；仅剩 P2 verify 分层与 flaky） |
| [`2026-12-20-adversarial-review.md`](2026-12-20-adversarial-review.md) | 🟢 对抗性审查 F1–F10（含 4 段可复跑探针与逐字输出）：**F1 Critical** 默认 Auto 下 `find / -delete`、`Clear-Disk`、`Format-Volume`、`rm -rf .` 全 ALLOW 无提示；**F2 High** 快照被跳过时 undo 删掉后续新建文件；F5/F6/F7/F10 在 `34d1684`/`869284c` 修复；**F1–F10 其余项已在 `27a7886` 全部修复**（状态列与 §7 修复复核） |
| [`2026-12-20-adversarial-review-2.md`](2026-12-20-adversarial-review-2.md) | 🟢 第二轮对抗性审查 A1–A7：**A1 Critical** `$USERPROFILE`/`${USERPROFILE}` 绕过红线与写外判定；**A2 High** `ShellWritesOutside` 漏判；A3 junction 新路径放行；A4 `TruncateMiddle` 小 max 超限；A5 字节/rune 混用；A6 worktree 风险检查 fail-open；A7 黑名单未签名/损坏 fail-open；**A1–A7 已在 `27a7886` 全部修复**（`/devices` 环回仍是假设），§5 修复复核 |
| [`2026-12-20-multi-agent-gap-matrix.md`](2026-12-20-multi-agent-gap-matrix.md) | 🔵 Multi-Agent 架构 40 要点（33 分节 + 7 贯穿判据）× yy 三列对照：6 项已对齐、15 项部分、**0 项完全缺失**；2026-12-21 补跨聊天写保护（#20）、research/fanout 最小结果信封（#12/#35），再补原缺失 6 项机制（`internal/orchestrator`：任务契约/DAG 固定流程/任务表状态机与消息/角色/span/调度器与 saga 补偿），剩余 P2/P3 缺口见 §3.2 |
| [`2026-12-20-dsh-go-mobile-gap.md`](2026-12-20-dsh-go-mobile-gap.md) | 🔵 dsh-Go（Flutter 多端客户端，AGPL，约 205 MB）对比 yy 手机端（Go+MyGo 遥控端，17 MB）10 项差距：公网盲中继、手机执行端、悬浮岛、ACP 多后端、蜂巢、应用内增量更新（6–8% 为估算，实测整包补丁 85.5%）、原生通知、语音、平台覆盖；2026-12-21 交叉验证修正 3 处，yy-relay/1 最小版已落地（`remote-relay.md`）改判 #1 已补；借鉴 P0 中继 + P0 全量更新（不做增量），含两个最小实现要点与 6 项未验证 |
| [`2026-12-21-dsh-go-ui-borrow.md`](2026-12-21-dsh-go-ui-borrow.md) | 🔵 dsh-Go UI 可借鉴清单 × yy：AGPL 只借思想；现状（动效 API 零调用、硬编码双主题、状态三行文字）；P0 六项（动效 token、按压/复制反馈、流式光标、空状态卡、数字格式分档、行内凭据遮挡）＋计数预算测试、P1 过程呈现、P2 体系、P3 重投入（dsh-ui 可视化回复先 v1）；**MyGo 已内置流式 Markdown 修复与代码块标题条，不移植**；§4 收益评估四列决策；§5 动效性能（保留式 + 脏区 + GPU，只有 Size 才布局，LivePose/LiveOpacity 绘制期零绑定，三条红线）；§7 批次 3 项 17/18/21/22 与 12-22 项 15 待办条、项 19 设置索引已落地 |
| [`2026-12-21-tern-research.md`](2026-12-21-tern-research.md) | 🔵 Tern（stencil-hq/tern 1.0.1，MIT，Rust 原生终端工作台）调研：实测 180 MB / 4,746 个 .rs / **≈245 万行 Rust** / 112 crate / 14,441 处测试（`retries=0`）；架构七层（kitty 兼容终端核、每用户会话守护进程 + Windows 命名管道 DACL + 状态分片 + `exec` 原地升级、retained UI + 5 GPU 后端、APC 内联 Surface Protocol、QUIC→中继→打洞 + Ed448/ML-DSA-44 混合后量子 + Tailscale 感知 + `remote doctor`、ACP 客户端、Luau 双半插件 + fail-closed Job Object 限制）；六个可借决策与 yy 七行对照（会话持久/恢复语义/远程手机/Agent 接入/资源上限/UI 测试/体量）；§6 六项未验证（移动端主体与推送网关不在仓库） |
| [`2026-12-21-openworker-library-github.md`](2026-12-21-openworker-library-github.md) | 🔵 OpenWorker（andrewyng/openworker，MIT，桌面 AI 同事）调研：**没有资料库模块、没有报告生成器**——资料库=受权限约束的文件夹（多根、默认只读）+ 带行号 `read_file` + gitignore 感知 `grep` + 附件硬上限（8 个/12M/15M/200k）+ 本地 PDF 降级与哈希缓存 + 四工具记忆（workspace/global 分域）+ 文件夹即真身 skill；报告=在工作目录写 brief 文件并审批；全仓无向量库。GitHub 连接器 10 工具读写分离、PAT 优先否则 relay 短时 token、**不做 code search（clone+本地 grep）**。yy 方案：P0 库 schema（`.yy/library/` + `lib:<id>#L12` 引用）+ `internal/library` 五工具，P1 去重聚类产 problems 清单，P2 `research-report` skill + `report_lint`，P3 GitHub 两路线（MCP 零代码但每次审批 / 内置连接器读写分权）；三个取舍（不先上向量库、不灌上下文、不做 code search）与 5 项未验证 |
| [`2026-12-21-third-party-audit.md`](2026-12-21-third-party-audit.md) | 🔴 第三方挑剔审查（HEAD `b564193`）：**T1 致命** 红线按拼写识别，12 条等价破坏命令不触发（`shutdown /s /t 0` DENY vs `shutdown.exe /s /t 0` ALLOW-SILENT，含 `[IO.Directory]::Delete`、`gci\|Remove-Item -Force`）；**T2 高** `/undo` 用 `os.Remove` 删掉「快照里没有」的用户手写文件；**T3 高** 坏 `transcript.json` 静默开空会话、`last_good` 从不被读；P1：`go test ./...` 默认 10 分钟必红（`internal/app` 605 s panic）、门禁自指且怕未跟踪文件、`TestGoldenEval` 每次拉起 28 次真实 `go test ./...`；确认无问题：build/vet/gofmt、ossandbox 15 项、floor 规则；含 4 个探针源码与 6 项未验证 |
| [`2026-12-21-yy-icon-spec.md`](2026-12-21-yy-icon-spec.md) | 🔵 yy 图标规格 v1：实测基线（icon.png 1024 ARGB 圆角透明 104 KB；tray.png 32 ARGB；app.ico 6 档 16–256，16–64 为 BMP、128/256 为 PNG；syso 55,728 B；mobile 图标为母版副本）；母版要求（1024、圆角 22.37% 烘进 alpha、主体 72–76%、最小特征 ≥64px、≤300 KB）；逐档规则（16/20/24 单独绘制，≥48 从母版缩）；Windows（ICO 缺 20/24、改 ico 必重建 syso 且无脚本、托盘应改单色 glyph）；Android（mipmap 5 档、adaptive 未配）；10 条验收含 ICO 自检脚本；4 项未验证 |
| [`2026-12-22-worktree-task-gap.md`](2026-12-22-worktree-task-gap.md) | 🔵 WorkBuddy Worktree Task 对照（HEAD `b810250`）：拆成「A 分支显示/切换」「B 另开目录」两半，yy 逐条 16 行对照——B 侧已具备独立目录、指定基线、meta 锁定、三态未合并风险检查、机器级清单、HMAC 归属校验、`workspacelock` 同目录直拒（四项强于对照）；**5 个差距** G4 创建失败不回滚 / G3 分支名手填 / G1 分支不可见 / G2 无批量清理 / G5 分支切换（建议不做），每条给 4–5 项可判定验收；不照搬云端、多仓、25 硬上限；5 项未验证 |
| [`2026-12-22-diff-capability.md`](2026-12-22-diff-capability.md) | 🔵 yy diff 能力评估：自研面板口径是「本次对话 × 逐文件 × 逐回合」而非 git diff；双数据源（文件历史 + 回合快照，能看 bash/SSH/MCP 改动）、统一/分栏、词级内联高亮、语法着色、撤销上一轮，10 个面板测试全 PASS；**8 项短板** D1 无 git 数据源（staged/分支/commit 全缺）、D2 无汇总与增删统计、D3 1 MiB 与 2 MiB 不自洽、D4 不识别重命名、D5 二进制只报有改动、D6 仅整轮撤销、D7 无相对初始合成 diff、D8 快照跳过即不可见；含 D1 补齐草案与 4 项未验证 |
| [`2026-12-22-generative-ui-comparison.md`](2026-12-22-generative-ui-comparison.md) | 🔵 生成式界面三列对照（OpenAI Intelligent UI / Google A2UI 1.0 / yy，HEAD `cace0ce`）：A2UI 是**声明式**（应用 `catalog.json` 掌握组件、模型禁写脚本、白名单函数 `allowedCallers`，Express 官方基准输入 token −45.4%、UI 代码 −63.2%/−67.3%，但 Compose/Lynx 仍 0.9）；Intelligent UI 是**可执行**（Markdown+JSX+JS、编译器/运行时/原生渲染器三段、默认值兜观感、沙箱 + Daybreak 红队）；三个分歧（能否执行 / 谁掌握观感 / 谁保证安全）yy 全选 A2UI 侧。yy 现状：桌面 `markdown.Stream`，`markdownOptions` 只用 3 个字段，**mygo 的 `Block`/`Code`/`HTML` 钩子一个未用**（现成入口）、artifact 只是文件卡片、无交互回写；纠正两点——**手机端不渲染 Markdown**（富 UI 是两套工作量）、Markdown 只够纯文字。四步最短路径（```ui 围栏 + `Code["ui"]` → 6–8 个零配置组件 → 组件树转 MyGo → 外部动作仍走审批）与 4 项未验证 |
| [`2026-12-22-chat-search-gap.md`](2026-12-22-chat-search-gap.md) | 🔵 聊天搜索缺口（HEAD `cace0ce`）：**三层全缺**——侧栏纯列表无过滤（`sidebar.go:92/113/142-287`）、26 个内置命令无检索（`slash.go:19-48`）、`transcript` 无索引（`store.go:30`）；唯一近似物 `/resume` 只匹配 sid 前缀与标题子串（`sessions.go:218-228`），`navRail`/`jumpTo` 是按轮跳转不是搜索，`Ctrl+F` 零命中。四处同名前缀非聊天搜索（设置搜索、`memory_search`、`worklog_search`、`/export`）。结构性缺口：记录在 `~/.yy/sessions`，`rg` 走 read_file 同一沙箱边界（`tools/search.go:2,46`）→ **agent 也搜不到**。容量实测 42 会话 / 1.0 MB / 全量扫描 79 ms → **现在不该建索引**。含 L1 侧栏过滤、L2 `/search`、L3 索引触发与降级三组验收项，及 4 项未验证 |
| [`2026-12-22-fetch-crawl-library.md`](2026-12-22-fetch-crawl-library.md) | 🟢 抓取实验与资料库落地（HEAD `ce3a934`）：**`fetch_url` 曾有致命 bug**——`HTMLText` 把 `</script>` 解析成空标签名，`skip` 永不回落，任何带 script 的页面返回空文本（修复前 go.dev 0 字符 / 修复后 13,592 字符，curl 原文 47,386 B）；修好后静态博客可用（6000 字符截一半），SPA（excalidraw 32 字符）与登录墙（github 落登录页、x.com 仅 `X`）纯 HTTP 仍不可用。落地 **`internal/library`**（`.yy/library`：`index.jsonl` + `items/<short>.md` + `raw/<short><ext>` + INDEX 文件；sha256 去重、同站 BFS depth 0–2、`max_pages`≤20、默认 1s 间隔、robots.txt、4 MiB/20s/5 跳、非回环 https；全词 AND 搜索 + 标签过滤；`lib:<id> #L12-L20` 行号打开；500 条/400 KB 配额；索引自动重建）与四个默认关闭工具 `library_add` / `library_search` / `library_open` / `library_index`（新组 `library`，全开 45→49 工具、schema 13,676→15,079；`library_add`/`library_index` 需审批、不可记住；URL 接入 `NetworkHosts`/`PlaintextHTTP` 与 `guard.DecideHost`；写前 `CheckWrite`）；测试与 archtest 预算全绿，4 项未验证 |
| [`2026-12-22-crawl-site-test.md`](2026-12-22-crawl-site-test.md) | 🔴 抓取抽测 5 个真实站点（HEAD `a743dc4`）：**1 个 SPA 0 行、1 个 Go TLS 握手超时、3 个正文夹杂大量导航**。workbuddy 0 行（VitePress 壳）；qwenwork 设置页 145 行但正文仅 34 行（23%）；playwright.net.cn 默认 `TLS handshake timeout` 10.06 s，`GODEBUG=tlsmlkem=0` 后 338 ms/141 行，`fetch_url` 同样复现（10.03 s vs 373 ms），curl/.NET 正常——Go 1.27 默认 X25519MLKEM768 被站点挂起（推断，A/B 实测）；claude 388 行/11,470 字符（正文约 45%）；siemens 603 行/5,855 字符。失败模式 F1–F6：同 URL 二次抓取按 raw sha 去重失效导致重复条目（claude 388/406、siemens、workbuddy 各两条）、SPA 空条目入库、depth 1 链接按 DOM 顺序吃满配额在导航（首页/产品页/llms.txt/aixiaoxi）、导航与隐藏弹层混入正文、编码/分页/Cookie 未覆盖；含确认无问题项、4 项未验证、5 条下一步 |

| [`2026-12-23-powershell-agent-pitfalls.md`](2026-12-23-powershell-agent-pitfalls.md) | 🔵 PowerShell 坑 A/B 实测（5.1.19041 vs 7.7.1 Core，HEAD `a057dd5`）：5.1→7 修 7 项（`&&`、UTF-8 默认、curl/wget/sc 别名、IWR、EAP+stderr）仍存 7 项（`-eq` 过滤、`-Depth 2`、`[ ]` 通配、`Start-Process` 早返回等），7 新增 3 类坑（原生参数传递 / `PSNativeCommandUseErrorActionPreference` / Store 别名与 ANSI）；两版规则合并为 792 字符 `prompt.ShellNote`（含 5.1 `Invoke-WebRequest` 必带 `-UseBasicParsing`），内置提示词已 1,655>1,600 无余量故按 shell 条件追加；T15 收尾：golden `PromptVersion` 不纳入 note、不按 shell 分流（省 ≤135 字符）、既有 prompt 红灯已由 T14 修复；含 4 项未验证、6 条下一步 |

| [`2026-12-23-test-ci-audit.md`](2026-12-23-test-ci-audit.md) | 🔵 自动化测试与 CI 完整性审计（HEAD `fc8212f`）：45 包/1,407 Test/0 Fuzz/0 Bench，mobile 独立模块 7 测试不进 CI，cmd 零测试，仅 Windows 跑测试、Linux 只 build、无 macOS；视觉 golden 手动不门禁；无覆盖率门禁/静态扫描/依赖机器人；43 非 app 包覆盖率实测（platform 9.9%、runtime 19.7% 等 12 包<75%）；当前 HEAD `internal/prompt` 2 红灯（45 工具 pin 过期、风格预算 1700 超限）+ `Library` mask 假绿；5 项未验证、5 条下一步；§8 补测试/CI 与 issue 协同（立单→worktree→先写失败测试→验收表→PR evidence 门禁→`pr checks --wait`→风险分流合并/移交→retro 固化，含字段映射与前提）；§0 状态列与 §9 处理记录：T14–T23 已收口（`ci.yml` 10 作业 + nightly、覆盖率棘轮 45 包、3 Fuzz + 3 Benchmark、advisory 静态分析、golden 方案 B、同刻度副作用修复；macOS/actions pin/live eval/flaky 隔离为降级或不做），收尾 HEAD `fd84f82`，全量 app 82.7% |

| [`2026-12-24-framework-removal-evaluation.md`](2026-12-24-framework-removal-evaluation.md) | 🔵 去框架评估（HEAD `63a4358`）：yy 直接导入框架 14 包、构建链接 27 包 19,762 行；53 非测试文件/13,384 行（15.1%）+ 35 测试文件/11,485 行耦合；框架符号仅占 0.8%（0.77 MiB），体积收益 <1%；自实现 5,000–7,500 行 + 测试 4,000–6,000 行，单人 6–10 周，最大难点 Responses API 与 Chat 流式边界；收益以控制权为主（消除 6 处规避、解锁并行工具/持久状态/增量压缩/确定性幂等键）；结论：先抽 `internal/agentx` 边界（3–5 天），不全量重写，按触发条件进入 S1 |

| [`2026-12-24-nsgo-nsh-ecosystem.md`](2026-12-24-nsgo-nsh-ecosystem.md) | 🔵 NSGo × NSH 生态调研（HEAD `63a4358`）：NSH（Rust 1.73M 行 + TSX 109k，v0.11.0，5,500★）与 NSGo（NSH 的 Go 移植，Go 1.79M 行，v0.7.0，1,149★；nsgo-dev 35 个公开仓）规模/平台分级/授权；**实测** NSGo 本地 HEAD 与 origin/main 在 Windows 构建 `examples/hello` 失败（`text_grown.go:153` 缺 `drawClippedBackground`），tag `v0.7.0` 构建 84 s、`go test` 无头 1.2 s PASS；benchmark 旧版数据对照（Windows MyGo v0.8.3 / macOS beta.10）；yy 对照：不替换 MyGo，可借 NSH 沙箱签名包模型、nsgo-agio host/wire/views、nsgo-onegit worktree Git、`ui/chat` 与 `nsgotest`；含 P0-1..P0-6、7 项未验证 |

| [`2026-12-24-nsgo-remote-research.md`](2026-12-24-nsgo-remote-research.md) | 🔵 NSGo Remote 调研（HEAD `63a4358`）：Go 远程桌面库+应用，270 个 `.go`/69,837 行（生产 41,084 + 测试 28,753/471 Test），70 提交、12★、无 release，依赖 NSGo nightly 伪版本；零信任通道（无认证无加密，默认 `127.0.0.1:47100`），16 消息类型、四车道发送队列、回显心跳、硬件 H.264/HEVC/AV1+自适应、显示日志先行恢复、可选 UMDF2 VHF HID 驱动；**实测** `go build ./...` 143 s 通过、`go test ./...` 105 s 15/20 包 ok，host 3 例 Windows 确定性失败（测试桩双实例共享文件，非生产代码）、transfer 1 例与 server 3 例重跑 PASS（时序抖动）；yy 对照：yy 远程是盲中继+TLS 的 agent 会话接管，无看屏链路；可借协议兼容三规则/车道队列/显示日志/只读与文件不变量/HID 路线，不借零认证与 FFmpeg 依赖；含 P0-1..P0-4、8 项未验证 |
| [`2026-12-24-fxembed-research.md`](2026-12-24-fxembed-research.md) | 🔵 FxEmbed 调研（HEAD `d880fad`）：MIT/TS/Hono 的 Cloudflare Worker（FxTwitter/FxBluesky 等，6,522★，HEAD `7c3132df`），X 取数走 guest token+GraphQL+transaction-id 生成，Node 26/workerd 运行不可嵌入 yy、自托管不划算；**实测** yy `fetch_url` 抓 x.com 只得 1 字符 `X`，直指 `api.fxtwitter.com/2/status` 被压单行并 6,000 截断，v2 单帖 7,778 B/中位 2.45 s、Article 24 块/13,769 字符、视频 4 档 mp4、`?lang=zh-cn` 翻译 provider=grok，无 UA 401、search 503、profile statuses 间歇 500；推荐 S1（新包 `internal/fxembed` + `fetch_url`/`library_add` 改写+Markdown 摘要，约 250–350 行 Go，不新增工具），不做新工具/默认自建，保留 `YY_FXEMBED_API` 与双 host 校验；含 7 项未验证、5 条下一步 |
| [`2026-12-24-aibutler-research.md`](2026-12-24-aibutler-research.md) | 🔵 aibutler 调研（yy HEAD `09a3b53`）：Electron 33 桌面长程 Agent（单作者 128 commits、20★、Apache-2.0 但子包 agent-sdk UNLICENSED；JS/TS 约 7 万行，monologue+docs-versions 占 50 MB）；核心=命题图记忆 v2（SQLite 单文件：claim/数字主键/anchors/多语言/supersedes/只追加修订；词法+本地 e5-small 向量+图扩散三信号检索；doctor 冲突仲裁）+ 引擎强制治理（save-first/query-first/红线 PreToolUse+trigger 校验/纠错三级升级 rule-ledger）+ agent-sdk（Vercel AI SDK drop-in）+ JSON 插件沙箱 + 多 IM 通道 + 本地 `POST /v1/poke`；**实测** Windows Node 24 根依赖 686 包 4 min、agent-sdk 92 用例 87 过/3 败/2 超时、`npm test` 目录参数报错、scripts 测试 store 18/18 过而 engine 18/26、redline 28/30、tools 10/32 且硬编码 `/tmp`、无 CI；yy 对照：yy 记忆为 Markdown 笔记无声称/冲突/修订/锚点，治理有审批+hooks 无纠错账本，无 IM 通道/本地戳醒；最值借 P0 纠错三级升级+红线校验、P1 claim/anchors 元数据与本地 poke；含 7 项未验证、5 条下一步 |

| [`2026-12-24-memory-retrieval-evaluation.md`](2026-12-24-memory-retrieval-evaluation.md) | 🟡 长期记忆「全量原始记录 + 按需检索」评估与开发计划（`as_of 09a3b53`）：两篇文章（Bitter Lesson for Agent Memory / RLM 续篇）主张 × yy 现状（原始记录已具备、记忆为索引、检索为全词 AND）；实测 47 会话 / 2.83 MB、记忆 59 KB，与基准差约 65 倍，定触发阈值 >50 MB 或 >1000 会话；真收益 6 项 MEM-01..06（`search_chats` 区间读取、摘要锚点+自动压缩事件、tidy/覆盖归档、source 锚点、记忆关闭可见性、`scope=all`）分 B1–B6 批次，合计 6.5–11.5 人日；不做 RLM 执行环境/向量库/SQLite 迁移 |

| [`2026-12-24-webxtract-research.md`](2026-12-24-webxtract-research.md) | 🔵 Webxtract 调研（yy HEAD `da0178f`）：MIT 本地 GBDT 文章抽取器（634★，2026-12-21 创建 3 天 80 提交，npm webxtract@0.0.6），返回 title/authors/publishedAt/bodyText 或 markdown/html + codeBlocks/equations/schemaOrgData 等；8 个 GBDT 权重 brotli+base64 内嵌，训练语料私有；作者基准 710 页 Markdown Title 98.17/Body 93.80/All 75.67 vs Defuddle 50.67、Trafilatura 48.32；**实测** 本机 `npm test` 76/76 PASS、bundle 92.6/94.2 KB gzip、go.dev Text 65–90 ms、三页 A/B（claudecook body 23,562 vs yy HTMLText 34,877 去 chrome 约 33%；go.dev 去导航约 8 KB）/ yy HTMLText 98,085；不能直接内嵌 Go 单二进制（ESM+node:zlib/DecompressionStream）；推荐先借设计做 `internal/htmlextract` 最小 Go 版（600–1,000 行），完整移植 4,000–7,000 行暂缓；含 7 项未验证、5 条下一步 |

| [`2026-12-24-wails-research.md`](2026-12-24-wails-research.md) | 🔵 Wails 调研（yy HEAD `da0178f`）：MIT Go+系统 WebView 桌面框架（37,417★/1,979 fork/445 issue，v3.2.0 2026-12-23 + v2.17.4，仓库 ~753 MB）；v3 5,894 个 `.go`（生产 3,620 文件/748,888 行 + 测试 2,274/411,512 行），FluidUI 占大头（`pkg/fluidui` 127,907 行 + `internal/fluidui` 346,320 行）；v3.2 主推 FluidUI（GPU 自绘 Go UI 工具包，115 篇组件含 `approval-request`/`plan-card`/`reasoning`/`tool-call`/`diff-view`/`terminal`，实验态）与 Constructor；两套 MCP（`wails3 mcp --stdio --root` 项目生命周期 + `-tags mcp` 应用内 127.0.0.1:9099 控窗/DOM 快照/模拟输入/调用绑定方法）；**实测** Go 自动切 1.26.10、`go build ./cmd/wails3` 得 72,413,184 B exe、`--help` 约 25 命令、9 模板、68 examples、21 CI workflow；yy 对照：不建议迁移（MyGo 240 文件强绑定），可借 FluidUI Agent 组件语义清单（P0）、应用内 MCP 控制面与文件关联/URL 协议（P1）、setup/doctor/shot 与多平台发布矩阵（P2）；含 6 项未验证、5 条下一步 |

| [`2026-12-24-horizon-research.md`](2026-12-24-horizon-research.md) | 🔵 Horizon 调研（yy HEAD `da0178f`）：MIT Python 个人 AI 新闻雷达（16,595★/2,432 fork/1 issue，v2.0.0，456 commits）；10 类来源 → Profile（5 个内置，Markdown rubric 可改）评分 0–10 → 阈值/去重/配额 → enrich → 中英日 Markdown 简报 → Markdown/GitHub Pages/Email/Webhook（飞书钉钉 Slack Discord）/微信；`src/` 76 个 `.py`/14,747 行、75 测试文件/782 个 test_；**两套对外接口**：`horizon-mcp`（12 工具 + 7 只读 resource，stdio，敏感字段打码）与 `skills/horizon` 5 文件 Agent Skill 包（SKILL.md + references + scripts + evals）；**实测** `uv sync --locked --extra dev` 成功、`horizon --version` = 2.0.0、全量 pytest 91% 处 4 F 后挂起被中止（未定位）、子集 47 用例全过；yy 对照：yy 可零改动接 `horizon-mcp`（12 工具 < 网关阈值 15）或手动复制 skill，但 `skill_install` 只写单文件 SKILL.md 装不了多文件 bundle；可借 Profile 文件化 rubric、阶段化 run 只读资源、skill evals；含 6 项未验证、5 条下一步 |
| [`2026-12-24-mainstream-agent-gap-review.md`](2026-12-24-mainstream-agent-gap-review.md) | 🔵 yy 与主流 Agent 差距检查（yy HEAD `da0178f`）：对照 WorkBuddy / QwenWork / Trae / Claude Code / Codex CLI / Antigravity 2.0 三轴（安全 · 稳定 · 好用）；安全为 yy 强项（红线、能力位审批、参数绑定、OS 沙箱、哈希链审计、PII 外发审批），差距在改动前预览、修改前备份与删除保护；本轮已落地审批 diff 预览、无 `retry_model` 时的同模型瞬时失败重试、输入框 `↑`/`↓` 历史回溯、模型编辑器 7 个服务商预设与测试连接（均带测试与变异探针）；含三轴差距矩阵、G-01..G-10 后续优先级、不做清单与 6 项未验证 |

## 日志（log，只追加）

| 文档 | 说明 |
|---|---|
| [`handover-log.md`](handover-log.md) | 📜 yy 交接历史批次（§1–§133，最新批次在文末；D10 只追加） |

## 归档（`_archive/`，不登记、只读）

| 文档 | 归档原因 |
|---|---|
| [`_archive/yy-research-report-2026-12-16.md`](_archive/yy-research-report-2026-12-16.md) | 结论已被 roadmap / adoption-plan 取代 |
| [`_archive/rethinking-claude-code-best-practices.md`](_archive/rethinking-claude-code-best-practices.md) | 原文摘录，非结论 |
| [`_archive/agent-context-notes.md`](_archive/agent-context-notes.md) | 推文合集素材 |
| [`_archive/rsi-paper-landscape-2026-12-19.md`](_archive/rsi-paper-landscape-2026-12-19.md) | 已完整并入 `rsi.md` §2，避免同主题两份重复 |

## 命名规则

- 全小写 ASCII kebab-case（`a-z0-9-`），不含中文、空格、大写、下划线；门禁 D12 强制。
- 按内容定名，日期不写进 yy 自己的文件名（日期在 `registry.json` 的 `date`，基线在 `as_of`）。
- 稳定文档（宪法 / 路线 / 日志 / 已实现设计）用短名：`port-design.md`、`security.md`、`docs-governance.md`。
- 一次性文档带类别后缀：`-research`（调研）、`-audit` / `audit-report`（审计）、`-plan`（方案）、`-optimization`、`-compare`（对比）。
- 不加 `yy-` 前缀（仓库即 yy）；仅对比类保留 `yy-vs-…`。
- `reference/<来源>/` 保留来源原名（含日期）；来源名含非 ASCII 时改英文，并在 `reference/README.md` 记原文件名。
- 归档加日期后缀：`_archive/<stem>-<YYYY-MM-DD>.md`。

## 维护约定

1. **新增文档**：按命名规则放进 `docs/`（外部冻结参考放 `docs/reference/<来源>/`），在 `registry.json` 加一条，并在本文件对应分区加一行。
2. **改名**：`git mv` + 同步 `registry.json`、本文件、正文相对链接（D9）；不要留旧名副本。
3. **改状态**：只改 `registry.json` 的 `status` / `as_of` / `note`，正文不用动。
4. **同主题只留一篇 active**（`topic` 相同）；被取代的改 `reference` 并在 `note` 写"被 `<file>` 取代"。
5. **归档**：用 `git mv docs/<file> docs/_archive/<stem>-<日期>.md`，从 `registry.json` 删除，在本文件"归档"表加一行；不要 `rm`。
6. **数字不手写**：代码量 / 工具数 / 测试数 / 依赖版本引用 `generated/facts.md`；改代码后用 `YY_FACTS_UPDATE=1 go test ./internal/archtest -run TestDocsFacts -count=1` 重新生成（D11 校验一致）。
7. **不写"最终版 / v2 / 最新"**：用 `status` + `as_of` 表达。
8. 门禁：`go test ./internal/archtest -count=1`（D0–D12 全部生效：D8 topic 唯一 + `as_of` 可解析、D9 相对链接存在、D10 log 只追加、D11 facts 一致；规则见 `docs-governance.md` §6）。
