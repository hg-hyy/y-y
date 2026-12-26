# yy docs 索引

> 本目录的**唯一人读索引**。机器可读元数据在 [`registry.json`](registry.json)；门禁由 `internal/archtest/docs_test.go`（D0–D13）检查；命名规则、维护约定与 P2/P3 门禁见 [`2026-12-18-docs-governance.md`](2026-12-18-docs-governance.md)。

## 状态图例

- 🟢 **active** — 当前有效，改代码前先读
- ✅ **implemented** — 已实现的设计（现存条目为空：落地后移入 `_archive/implemented/`，不再登记）
- 🟡 **todo** — 计划中（见下方「计划（todo）」）
- 🔵 **reference** — 调研 / 审计 / 冻结参考（按 `as_of` 读，不要求最新）
- 📜 **log** — 只追加日志

## 宪法与路线（active）

| 文档 | 说明 |
|---|---|
| [`2026-12-17-port-design.md`](2026-12-17-port-design.md) | 🟢 移植设计方案 · 阶段目标 · 验收标准 |
| [`2026-12-19-security.md`](2026-12-19-security.md) | 🟢 安全模型与边界（shell 有 OS 沙箱：Windows / Linux；审批不是隔离边界） |
| [`2026-12-19-release.md`](2026-12-19-release.md) | 🟢 发布与自动更新（构建、签名、回滚） |
| [`2026-12-17-roadmap.md`](2026-12-17-roadmap.md) | 🟢 后续开发路线图 |
| [`2026-12-19-next-phase-plan.md`](2026-12-19-next-phase-plan.md) | 🟢 下阶段开发计划 · 阶段目标 · 验收标准（P0 决策门 → P1 安全止血与文档真实化（已完成） → P2 工具面单一真源与默认极简（已完成） → P3 外挂化治理 → P4 评测与门禁 → P5 按需） |
| [`2026-12-18-docs-governance.md`](2026-12-18-docs-governance.md) | 🟢 docs 治理方案 v2（命名规则、registry schema、门禁 D0–D13、维护约定） |
| [`2026-12-19-product-discipline.md`](2026-12-19-product-discipline.md) | 🟢 产品纪律（目标、漂移轴、需求准入审计清单：目标漂移 + 安全风险 + 删/并/下线；PR 模板与 `TestProductCoreGate` 门禁） |
| [`2026-12-24-handover.md`](2026-12-24-handover.md) | 🟢 交接当前状态（入口、门禁命令、下一步；历史批次见 `2026-12-24-handover-log.md`） |
| [`2026-12-19-dbx.md`](2026-12-19-dbx.md) | 🟢 DBX 接入 yy：数据库操作指南（MCP / CLI / Skill 三条路线、权限双闸门、坑与验证清单） |

## 对比与设计（active）

| 文档 | 说明 |
|---|---|
| [`2026-12-24-yy-vs-teststudio-agent-compare.md`](2026-12-24-yy-vs-teststudio-agent-compare.md) | 🟢 yy × TestStudio Agent 层交叉比对（唯一权威；**§20 为 2026-12-24 最新深度运行时交叉验证**（`yy da0178f × TS 11211f03`）：6 处默认值/接线纠偏、入方向三层护栏 vs OS 写沙箱与 HMAC、工具并发/截断/结束态/防胡编/记忆/观测评测对照、优缺点总表与映射 GAP 的双向借鉴路线，优先于 §0–§19 历史快照） |

## 计划（todo）

| 文档 | 说明 |
|---|---|
| [`2026-12-19-agent-desktop-integration-plan.md`](2026-12-19-agent-desktop-integration-plan.md) | 🟡 agent-desktop P0 接入方案（只读 MCP、参数红线、关停 7 个原生桌面工具、3–4 天） |
| [`2026-12-24-remaining-work-plan.md`](2026-12-24-remaining-work-plan.md) | 🟡 剩余工作开发计划：发布前必做 R1–R5（v0.2.2 发布/线上 CI 首跑/真机走查/记录回填）· 工程债 E1–E7（flaky 隔离、Actions SHA pin、cmd/yy 黑盒、低覆盖包、拆包、沙箱复核、macOS 评估）· 产品缺口 F1–F7；每项含阶段目标/开发计划/验收标准/测试用例/门禁，§5–§7 为 REL-01..14、MAN-A..F、CI-01..15 详细用例 |
| [`2026-12-24-gap-list-and-plan.md`](2026-12-24-gap-list-and-plan.md) | 🟡 三组材料对照缺口清单与改进计划（按优先级 P1–P6 六档共 26 项 GAP：P1 结束态/空回复/截断工具调用止血，P2 模型 429 退避与预算提醒及 L0/L1/L2 记忆闭环，P3 入方向定界/写前先读/PII 与压缩锚点，P4 测试与 CI 去水分及根规则文档防腐，P5 体验编排按需项，P6 暂缓项与受控替代路线）；含 §8 批次改进计划表与 §9 已具备能力防误报基线 |

| [`2026-12-25-table-panel-plan.md`](2026-12-25-table-panel-plan.md) | 🟡 yy 右侧栏本地表格面板方案（MyGo `ui.Table` + CSV/TSV；仅调研未实现，`as_of 5900b85`）：右栏新增第 8 个 tab「表格」+ 打开 `.csv`/`.tsv` 自动切表 tab；数据为本地 CSV/TSV（yy/agent 生成或新建，落 `a.workDir(c)` 工作区/项目目录），不需要在线；第一版完整编辑（单元格 F2/双击/TypeToEdit、增删行列与重命名、撤销/重做、块复制粘贴 TSV、视图排序、列宽/冻结列/行号列、600 ms 防抖自动保存+原子写+外部冲突条）；已核实 yy 锁定的 mygo beta.13 已含 `ui.Table`/`CellSelect`/`TypeToEdit`/`EditableText`/`Columns`/`VirtualColumns`，缺口（剪贴板/撤销/行列操作/CSV IO/自动保存/冲突）由新包 `internal/dsv` + `internal/app` `table*.go`（每文件 ≤500 行）自建；含现状证据 file:line、5 个提交拆分（生产估 ~1,300–1,700 行/测试 ~900–1,300 行/3–5 人日）、测试与 archtest 门禁（budget 注记/新包基线/图标仅 kit）、风险与 7 项未验证、5 条编号下一步 |
| [`2026-12-26-todo-closure-plan.md`](2026-12-26-todo-closure-plan.md) | 🟡 yy 收口与下一阶段开发计划（P0–P6 重排版，基线 `572d83f`）：P0 安全修复独立落盘过 CI/人审 + 登记对齐 → P1 E2 Actions SHA pin + E3 `cmd/yy` 黑盒测试 → P2 冻结范围发布 v0.2.2 → P3 表格面板（用户已确认需求，先 spike）→ P4 MEM-02 压缩锚点/事件 + `<identifiers>` 合并批 → P5 记忆词面检索排序与关闭可见性提示 → P6 定向覆盖率/E1 轻量版/E6 VM 实测；含逐批 `TestProductCoreGate` 与产品纪律准入审计矩阵，尚未执行 |
| [`2026-12-26-small-patches-plan.md`](2026-12-26-small-patches-plan.md) | 🟡 小补丁收口计划（9 项，基线 `572d83f`，尚未执行）：1 `<library>` 索引块（仅 library 组开 + trusted + 库非空时输出指针行 + 门控列表 ≤8 条/≤1500 字节，只读 `index.jsonl`，不注入正文）→ 2 `YY_HOME` 开发数据目录隔离（`Dir`/`StateDir` 跟随，沙箱保护路径自动跟随）→ 3 release `publish` 前回读校验（资产齐全 + `sha256sum -c` + 版本一致，失败保持 draft）→ 4 浏览器快照/回填敏感输入值置空（password / one-time-code / cc-* / otp\|token\|secret\|card，goja 单测）→ 5 F3 Judge 校准验收口径（纯文档）→ 6 Changes 面板行级评论 + 发回对话（仅 chat 变更源接线 mygo `DiffState.OnGutterButton`/`Annotations`/`RenderAnnotation`，评论存 `sessions/<id>/diff-comments.json` 按 ChangeID 隔离，发送复用 `> 相对路径:行号 原文` 引用格式，纯本地不同步 PR，不升 mygo 依赖）→ 7 待办条（任务摘要）可见与持久化（设置页 `extensions.todo` 开关 + `sessions/<id>/todos.json` 重启恢复，默认仍关，不加空状态占位）→ 8 上下文面板工具清单补全（追加扩展工具段与 `request_tools` 一行说明，不调 `ListTools`）→ 9 设置页「技能」卡片列出技能（复用 `skillsFor`，标用户/项目/仅斜杠）；§11 留档不纳入项（独立任务监控面板、待办空状态占位、research/fanout 写待办、独立技能面板）；每项含现状证据/改动点/验收标准/测试用例/门禁 |

## 调研与审计（reference）

| 文档 | 说明 |
|---|---|
| [`2026-12-26-flaky-tests.md`](2026-12-26-flaky-tests.md) | 🔵 已知 flaky 测试与 CI 抖动清单（线上 CI 实证用例的症状、根因假设、复现命令与状态；E1 轻量登记） |
| [`2026-12-16-internal-app-optimization.md`](2026-12-16-internal-app-optimization.md) | 🔵 `internal/app` 优化方案（`as_of 6080193`） |
| [`2026-12-16-mygo-research.md`](2026-12-16-mygo-research.md) | 🔵 MyGo 生态调研 |
| [`2026-12-16-harness-research.md`](2026-12-16-harness-research.md) | 🔵 最小 harness vs 重 harness 对照 |
| [`2026-12-18-liquid-glass-feasibility-report.md`](2026-12-18-liquid-glass-feasibility-report.md) | 🔵 Liquid Glass 组件库落到 MyGo 的可行性（`plugins/glass` 实测、21 组件映射、§3.6 体积/帧耗成本模型；`as_of 1a6249b`） |
| [`2026-12-18-agent-discipline-memory-token-design.md`](2026-12-18-agent-discipline-memory-token-design.md) | 🔵 错误→纪律、任务→记忆、token 预算的自改进机制设计（轻量部分已落地） |
| [`2026-12-18-sandbox.md`](2026-12-18-sandbox.md) | 🔵 Agent Sandbox 的七道锁（推文提炼：进程组、环境变量、Mount+Namespace、bwrap、断网、OverlayFS） |
| [`2026-12-19-agent-desktop-research.md`](2026-12-19-agent-desktop-research.md) | 🔵 agent-desktop 调研与 yy 缺口分析（61 命令/三平台 vs yy 9 个 Windows 工具；G1–G10 缺口与四条补全路线） |
| [`2026-12-19-corecoder-research.md`](2026-12-19-corecoder-research.md) | 🔵 CoreCoder 调研与 yy 缺口分析（4,964 行极简 coding agent vs yy 43 工具；G1–G8 与 P0/P1/P2 方案；2026-12-19 复核：G1/G4/G6/G7 已收窄，仍缺三层压缩、coder 子代理、cwd 跟踪、provider 广度） |
| [`2026-12-19-deepseek-harness-research.md`](2026-12-19-deepseek-harness-research.md) | 🔵 DeepSeek Harness 深度调研（1.87M 行 TS / 447 包 / 86 工具；十条准则、15 项缺口、P0–P2 采纳路线与不照搬清单） |
| [`2026-12-19-deepseek-harness-computer-use.md`](2026-12-19-deepseek-harness-computer-use.md) | 🔵 dsh 0.3.0 Computer Use 深度调研（默认开启、应用级授权、四档打扰、held-input、输入空隙、app-cast）与 yy desktop 核心逐项对比 |
| [`2026-12-19-browser-use-research.md`](2026-12-19-browser-use-research.md) | 🔵 browser-use 调研（1.0 只暴露 browser_exec 等 4 工具；yy 右面板 WebView 6 工具；结论：通用浏览器用 Playwright CLI + skills，但 yy 的 bash Job Object 会杀掉 daemon，需 MCP `--persistent` 或常驻载体；browser-use 仅按需） |
| [`auto-pr/auto-pr.md`](auto-pr/auto-pr.md) | 🔵 agent 自动开 PR / 合 PR 的工作流（X 推文整理：规格先行、一 issue 一 PR、证据 + CI 看守、风险分级裁判不自审）；落地见 `scripts/auto-pr/README.md` |
| [`2026-12-19-rsi.md`](2026-12-19-rsi.md) | 🔵 RSI 全景（三道关/四级阶梯/自测题、172 method 论文全景、ConeCode RSI 子系统拆解与落地清单） |
| [`reference/README.md`](reference/README.md) | 🔵 TestStudio 参考文档索引（14 篇，`reference/teststudio/`） |
| [`2026-12-20-size-startup-mobile-research.md`](2026-12-20-size-startup-mobile-research.md) | 🔵 体积 / 启动 / 手机端实测（安装包 14.7 MB、exe 66.6 MB；去 goja -14.9 MB；窗口 0.30 s、首帧 104 ms；iOS/Android 构建阻塞与三条路线） |
| [`2026-12-20-rustxng-integration.md`](2026-12-20-rustxng-integration.md) | 🔵 RustXNG（SearXNG 的 Rust 版，自托管元搜索）能不能给 yy 用：本机实测 28.1 MB / 启动 222 ms / 38 引擎 / MCP 4 工具；无百度必应、中文不相关、有代理即禁用页读；AGPL 与三条接入路线 |
| [`2026-12-20-dsh-go-mobile-gap.md`](2026-12-20-dsh-go-mobile-gap.md) | 🔵 dsh-Go（Flutter 多端客户端，AGPL，约 205 MB）对比 yy 手机端（Go+MyGo 遥控端，17 MB）10 项差距：公网盲中继、手机执行端、悬浮岛、ACP 多后端、蜂巢、应用内增量更新（6–8% 为估算，实测整包补丁 85.5%）、原生通知、语音、平台覆盖；2026-12-21 交叉验证修正 3 处，yy-relay/1 最小版已落地（`_archive/implemented/remote-relay.md`）改判 #1 已补；借鉴 P0 中继 + P0 全量更新（不做增量），含两个最小实现要点与 6 项未验证 |
| [`2026-12-21-dsh-go-ui-borrow.md`](2026-12-21-dsh-go-ui-borrow.md) | 🔵 dsh-Go UI 可借鉴清单 × yy：AGPL 只借思想；现状（动效 API 零调用、硬编码双主题、状态三行文字）；P0 六项（动效 token、按压/复制反馈、流式光标、空状态卡、数字格式分档、行内凭据遮挡）＋计数预算测试、P1 过程呈现、P2 体系、P3 重投入（dsh-ui 可视化回复先 v1）；**MyGo 已内置流式 Markdown 修复与代码块标题条，不移植**；§4 收益评估四列决策；§5 动效性能（保留式 + 脏区 + GPU，只有 Size 才布局，LivePose/LiveOpacity 绘制期零绑定，三条红线）；§7 批次 3 项 17/18/21/22 与 12-22 项 15 待办条、项 19 设置索引已落地 |
| [`2026-12-21-openworker-library-github.md`](2026-12-21-openworker-library-github.md) | 🔵 OpenWorker（andrewyng/openworker，MIT，桌面 AI 同事）调研：**没有资料库模块、没有报告生成器**——资料库=受权限约束的文件夹（多根、默认只读）+ 带行号 `read_file` + gitignore 感知 `grep` + 附件硬上限（8 个/12M/15M/200k）+ 本地 PDF 降级与哈希缓存 + 四工具记忆（workspace/global 分域）+ 文件夹即真身 skill；报告=在工作目录写 brief 文件并审批；全仓无向量库。GitHub 连接器 10 工具读写分离、PAT 优先否则 relay 短时 token、**不做 code search（clone+本地 grep）**。yy 方案：P0 库 schema（`.yy/library/` + `lib:<id>#L12` 引用）+ `internal/library` 五工具，P1 去重聚类产 problems 清单，P2 `research-report` skill + `report_lint`，P3 GitHub 两路线（MCP 零代码但每次审批 / 内置连接器读写分权）；三个取舍（不先上向量库、不灌上下文、不做 code search）与 5 项未验证 |
| [`2026-12-21-yy-icon-spec.md`](2026-12-21-yy-icon-spec.md) | 🔵 yy 图标规格 v1：实测基线（icon.png 1024 ARGB 圆角透明 104 KB；tray.png 32 ARGB；app.ico 6 档 16–256，16–64 为 BMP、128/256 为 PNG；syso 55,728 B；mobile 图标为母版副本）；母版要求（1024、圆角 22.37% 烘进 alpha、主体 72–76%、最小特征 ≥64px、≤300 KB）；逐档规则（16/20/24 单独绘制，≥48 从母版缩）；Windows（ICO 缺 20/24、改 ico 必重建 syso 且无脚本、托盘应改单色 glyph）；Android（mipmap 5 档、adaptive 未配）；10 条验收含 ICO 自检脚本；4 项未验证 |
| [`2026-12-22-generative-ui-comparison.md`](2026-12-22-generative-ui-comparison.md) | 🔵 生成式界面三列对照（OpenAI Intelligent UI / Google A2UI 1.0 / yy，HEAD `cace0ce`）：A2UI 是**声明式**（应用 `catalog.json` 掌握组件、模型禁写脚本、白名单函数 `allowedCallers`，Express 官方基准输入 token −45.4%、UI 代码 −63.2%/−67.3%，但 Compose/Lynx 仍 0.9）；Intelligent UI 是**可执行**（Markdown+JSX+JS、编译器/运行时/原生渲染器三段、默认值兜观感、沙箱 + Daybreak 红队）；三个分歧（能否执行 / 谁掌握观感 / 谁保证安全）yy 全选 A2UI 侧。yy 现状：桌面 `markdown.Stream`，`markdownOptions` 只用 3 个字段，**mygo 的 `Block`/`Code`/`HTML` 钩子一个未用**（现成入口）、artifact 只是文件卡片、无交互回写；纠正两点——**手机端不渲染 Markdown**（富 UI 是两套工作量）、Markdown 只够纯文字。四步最短路径（```ui 围栏 + `Code["ui"]` → 6–8 个零配置组件 → 组件树转 MyGo → 外部动作仍走审批）与 4 项未验证 |





| [`2026-12-24-nsgo-remote-research.md`](2026-12-24-nsgo-remote-research.md) | 🔵 NSGo Remote 调研（HEAD `63a4358`）：Go 远程桌面库+应用，270 个 `.go`/69,837 行（生产 41,084 + 测试 28,753/471 Test），70 提交、12★、无 release，依赖 NSGo nightly 伪版本；零信任通道（无认证无加密，默认 `127.0.0.1:47100`），16 消息类型、四车道发送队列、回显心跳、硬件 H.264/HEVC/AV1+自适应、显示日志先行恢复、可选 UMDF2 VHF HID 驱动；**实测** `go build ./...` 143 s 通过、`go test ./...` 105 s 15/20 包 ok，host 3 例 Windows 确定性失败（测试桩双实例共享文件，非生产代码）、transfer 1 例与 server 3 例重跑 PASS（时序抖动）；yy 对照：yy 远程是盲中继+TLS 的 agent 会话接管，无看屏链路；可借协议兼容三规则/车道队列/显示日志/只读与文件不变量/HID 路线，不借零认证与 FFmpeg 依赖；含 P0-1..P0-4、8 项未验证 |
| [`2026-12-24-fxembed-research.md`](2026-12-24-fxembed-research.md) | 🔵 FxEmbed 调研（HEAD `d880fad`）：MIT/TS/Hono 的 Cloudflare Worker（FxTwitter/FxBluesky 等，6,522★，HEAD `7c3132df`），X 取数走 guest token+GraphQL+transaction-id 生成，Node 26/workerd 运行不可嵌入 yy、自托管不划算；**实测** yy `fetch_url` 抓 x.com 只得 1 字符 `X`，直指 `api.fxtwitter.com/2/status` 被压单行并 6,000 截断，v2 单帖 7,778 B/中位 2.45 s、Article 24 块/13,769 字符、视频 4 档 mp4、`?lang=zh-cn` 翻译 provider=grok，无 UA 401、search 503、profile statuses 间歇 500；推荐 S1（新包 `internal/fxembed` + `fetch_url`/`library_add` 改写+Markdown 摘要，约 250–350 行 Go，不新增工具），不做新工具/默认自建，保留 `YY_FXEMBED_API` 与双 host 校验；含 7 项未验证、5 条下一步 |
| [`2026-12-24-aibutler-research.md`](2026-12-24-aibutler-research.md) | 🔵 aibutler 调研（yy HEAD `09a3b53`）：Electron 33 桌面长程 Agent（单作者 128 commits、20★、Apache-2.0 但子包 agent-sdk UNLICENSED；JS/TS 约 7 万行，monologue+docs-versions 占 50 MB）；核心=命题图记忆 v2（SQLite 单文件：claim/数字主键/anchors/多语言/supersedes/只追加修订；词法+本地 e5-small 向量+图扩散三信号检索；doctor 冲突仲裁）+ 引擎强制治理（save-first/query-first/红线 PreToolUse+trigger 校验/纠错三级升级 rule-ledger）+ agent-sdk（Vercel AI SDK drop-in）+ JSON 插件沙箱 + 多 IM 通道 + 本地 `POST /v1/poke`；**实测** Windows Node 24 根依赖 686 包 4 min、agent-sdk 92 用例 87 过/3 败/2 超时、`npm test` 目录参数报错、scripts 测试 store 18/18 过而 engine 18/26、redline 28/30、tools 10/32 且硬编码 `/tmp`、无 CI；yy 对照：yy 记忆为 Markdown 笔记无声称/冲突/修订/锚点，治理有审批+hooks 无纠错账本，无 IM 通道/本地戳醒；最值借 P0 纠错三级升级+红线校验、P1 claim/anchors 元数据与本地 poke；含 7 项未验证、5 条下一步 |

| [`2026-12-24-memory-retrieval-evaluation.md`](2026-12-24-memory-retrieval-evaluation.md) | 🟡 长期记忆「全量原始记录 + 按需检索」评估与开发计划（`as_of 09a3b53`）：两篇文章（Bitter Lesson for Agent Memory / RLM 续篇）主张 × yy 现状（原始记录已具备、记忆为索引、检索为全词 AND）；实测 47 会话 / 2.83 MB、记忆 59 KB，与基准差约 65 倍，定触发阈值 >50 MB 或 >1000 会话；真收益 6 项 MEM-01..06（`search_chats` 区间读取、摘要锚点+自动压缩事件、tidy/覆盖归档、source 锚点、记忆关闭可见性、`scope=all`）分 B1–B6 批次，合计 6.5–11.5 人日；不做 RLM 执行环境/向量库/SQLite 迁移 |

| [`2026-12-24-webxtract-research.md`](2026-12-24-webxtract-research.md) | 🔵 Webxtract 调研（yy HEAD `da0178f`）：MIT 本地 GBDT 文章抽取器（634★，2026-12-21 创建 3 天 80 提交，npm webxtract@0.0.6），返回 title/authors/publishedAt/bodyText 或 markdown/html + codeBlocks/equations/schemaOrgData 等；8 个 GBDT 权重 brotli+base64 内嵌，训练语料私有；作者基准 710 页 Markdown Title 98.17/Body 93.80/All 75.67 vs Defuddle 50.67、Trafilatura 48.32；**实测** 本机 `npm test` 76/76 PASS、bundle 92.6/94.2 KB gzip、go.dev Text 65–90 ms、三页 A/B（claudecook body 23,562 vs yy HTMLText 34,877 去 chrome 约 33%；go.dev 去导航约 8 KB）/ yy HTMLText 98,085；不能直接内嵌 Go 单二进制（ESM+node:zlib/DecompressionStream）；推荐先借设计做 `internal/htmlextract` 最小 Go 版（600–1,000 行），完整移植 4,000–7,000 行暂缓；含 7 项未验证、5 条下一步 |


| [`2026-12-25-alma-research.md`](2026-12-25-alma-research.md) | 🔵 alma 调研（yetone/alma，本地 HEAD `ffd0e5582` = 0.4.3041，14,984 commits / 4,020 tags，MIT，1,129★）：**同栈重装版**——Go + MyGo(v0.7.4 fork) 桌面 + Node alma-server + Go strangler（854 路由，88% 黑盒契约覆盖）+ iOS/Android/Web(WASM)/Linux 服务器；核心是 **herdr 图形客户端**（Claude Code/Codex/pi 等 9 种 agent 变对话）+ lead/legion/swarm/board/team + 52 内置 skill + 多通道 + Chrome Relay + Swift computer-use + E2E relay/推送/屏幕直播；实测生产 1,384,739 行、测试 683,318 行（Go/TS）+ iOS 157,628 / Android 141,165 行、498 篇 postmortem；**本机 Windows 实测** `internal/ledger` ok 0.822 s、11 个 app fence 全过，`TestEntryMotionIsEarnedNotDrawn` 因 CRLF 检出 panic（测试扫源码 `\n}\n`）；yy 对照 17 行差距表，可借 P0 线程账本规则书+fence、skill 多文件 bundle，P1 ACP/浏览器登录态/IM，不借双后端与向量库；含 8 项未验证、5 条编号下一步 |
| [`2026-12-25-hey-momo-research.md`](2026-12-25-hey-momo-research.md) | 🔵 Hey Momo 调研（`https://hey-momo.com/#cases`，闭源消费级个人 Agent，站点公开页+公开前端 bundle 实测，未登录）：iPhone/iPad/Mac App（未上架）+ Web App + Chrome 扩展 + **Momo 代打电话**（+1 美加、20 通/天、AI+录音开场白）；`#cases` 三组 9 例（Steps/Memory/Approvals/Diary；Ask a friend's Momo/Time/Posts；Group chat/Trip/Split）；隐私分工 Anthropic+Azure OpenAI+OpenAI(仅语音)+Gemini Vertex(仅图片)+Composio OAuth+Twilio/LiveKit+Stripe Link；亮点：**可编辑动作卡**（改后 7 天回显、只存哈希新值）、**三层执行位置与凭证隔离**（服务器沙箱/设备 WebView 涂黑敏感字段/Chrome 扩展独立 tab 永不代填密码·卡·OTP、永不按 checkout/pay/book）、**Help improve 整轮排除**、**`/bot` 透明页 + Web Bot Auth Ed25519**（单 IP 无 IPv6、读 robots、1 请求/页+≤3 重定向、≤2 并发/站、≤1 MB、15 s、headless 与 Wayback 回退）；Momo Town 已下线与首页展示 Ask a friend's Momo 口径冲突（未验证）；实测首页 41,992 B、home.js 93,124 B、/app 77 chunk + 13 语言包、nginx、A 104.238.222.194、AASA `KZ526NCHQ5.com.hey-momo.app`；yy 对照 12 行表，可借 P0 审批可编辑卡+回执+哈希审计、三层执行位置规则、bot 透明化，不借电话/社交/支付；含 8 项未验证、5 条编号下一步 |
| [`2026-12-25-alma-ui-research.md`](2026-12-25-alma-ui-research.md) | 🔵 alma UI 设计调研（`D:\github\alma` HEAD `ffd0e5582`，`internal/app` 生产 1,335 go/355,588 行、`ux*.go` 100 文件/15,173 行；yy HEAD `031e4a7`）：① **Git 面板**（yy 空白）：Commit tab 分支/ahead-behind/fetch-pull-push、AI 魔杖 commit 消息、三段三态全选 stage/unstage/discard、Stash、History+commits 详情、GitHub PR（Fix CI 下载失败日志写进提示词/Update/Merge）+ 冲突面板 + `ux62` 改动构成分类（代码/测试/mock/生成/文档）+ `ux54` PR URL/#42 checkout + `w6` Edit 内联 diff（start_line/着色/20 行 360px/跟随末尾）；yy 只有只读 git diff+版本时间线+minimap+undo → P0 只读 History+分类、P1 stage/commit/branch/stash 新白名单执行器+审批、PR 动作只发 prompt 进对话；② **审批弹窗**：alma 内联卡（Alma wants to+动作短语+等待秒数+why 三态 model/rule/unchecked+风险 pill+mono 框+Deny With Reason+Deny/Allow in This Chat/Allow danger 红）+ 决策回执行（✓ Approved·12s ago/⊘ Denied·理由，45 ms hitstop+15 s 回滚）+ 跨端 resolved 即变回执行 + 后台通知 Allow/Deny + 输入静默 1.5 s；yy 470px 模态授权模型（once/session/always+签名规则+红线）更强 → 借回执行/依据来源/带理由拒绝/可操作通知，不借全局免问与 trust-project 免审批；③ **ask-user**：alma 贴输入框卡片（宽同 composer、数字 chip 1–9、Recommended 多语言后缀、描述 2 行 hover、preview、Other 行、secret 单行、限高 min(窗-430,36%)、Later 折叠、Previous/Next·Submit ↵、请求消失草稿回 composer、全宽总结卡含 Dismissed）；yy 460px 模态、选项 schema 仅 `[]string`、回答仅一行 note → 借对象化 schema、徽章/描述、草稿回填、总结卡、限高；④ 其他 P0/P1：内联 Edit diff、改动构成、命令面板（93 id+文件+会话+最近查询）、项目搜索 ⌘⇧F、设置搜索定位脉冲、侧栏收件箱（Working/未读/失败红点/Snooze/Archive/悬停卡/工作区/GTD）、旁聊右栏 tab+选区胶囊、提示暂存/队列拖拽/悬停卡互斥/模型模糊搜索、项目脚本按钮、Task 子代理卡、用量上限横幅、PR checkout、分屏会话（P2）、CSV/Office 预览、Prompt Apps；含 7 项未验证、5 条编号下一步 |
| [`2026-12-25-lody-research.md`](2026-12-25-lody-research.md) | 🔵 Lody 调研（`D:\github\Lody` HEAD `21e4a41340`，Apache-2.0，2,026★/233 fork/419 issue，4,486 commits；实测 TS 生产 4,547 文件/1,467,968 行 + 测试 1,349/756,720、Rust cli-rs 935/911,059 行/24 crates/`#[test]` 1,849、components 2,449 文件/783,226 行、specs 282、notes 1,923、AGENTS.md 139、site-docs 8 语言×46、29 workflows）：**团队共享 coding-agent 工作空间**——daemon 连接任意机器（自带 Node 运行时安装器+配对令牌+远程更新）、经 **ACP 接入 8 个扩展子模块**（Claude Code/Codex/Kimi/Grok/dsh/Pi/Devin/MiniMax Code）、桌面/移动/Web/CLI 调度、会话共享与实时交接、逐轮/全 session diff+**行级评论发回 chat/同步 PR·MR**、PR/CI、浏览器与 iOS/Android 模拟器预览+**元素级批注**+cookie 导入、23 个 `lody_session_*` MCP 工具（链深≤16+completion receipt 自动唤醒+子会话折叠）、GenUI（`genui` 围栏/声明式/宿主状态/流式部分编译/模型不产可执行 Web 代码）、Agent Roles、Prompt Shortcuts、Today、Automations、计划任务、Lody Memory（SOUL.md+MEMORY.md+6 工具）、`npx lody review` 单文件 HTML、Loro+Flock+Roost CRDT + E2EE 签名账本/epoch/后量子签名/iroh；`apps/cli` Node daemon 318k 行、`apps/cli-rs` Rust 重写 911k 行（spec 先分职责再换语言，conformance Node↔Rust A/B，Code Collab v3 每请求响应 ≤262,144 B 分页）；12 子模块（iOS/Android/8 ACP 扩展+core/skills）本地未初始化；**本机实测** Node v24.16.0/pnpm 12.21.0/cargo 1.98.1，无 node_modules，`cargo test -p lody-kernel` 3 分 01 秒 exit 101（git 依赖 loro-repo rev 拉取失败需认证），`node --test scripts/*.test.mjs` exit 1（缺 packages/shared/node_modules）；yy 对照 14 行表：可借 P0 权限请求交互规范（答后一行记录/建议答案/长期选项入菜单/原词不改写，与 alma UI 报告互证）、diff 行级评论发回对话、ACP 接入可行性评估；P1 预览元素级批注+视口/GenUI 声明式围栏/多 agent 协调四规则/Agent Role+Prompt Shortcut/单文件 HTML review；不借 E2EE/CRDT/iroh/团队账号/Electron/Rust 重写；含 8 项未验证、5 条编号下一步 |
| [`2026-12-25-memkernel-research.md`](2026-12-25-memkernel-research.md) | 🔵 MemKernel 调研（`D:\github\MemKernel` HEAD `25e3995`，v1.2.1，MIT，243★/31 fork，56 commits，2026-12-17 创建；实测 C++ 19 文件/22,025 行、Python 11/4,816、tests 14/2,446、benchmarks 7/3,152、dsh 插件 9/1,399 行 TS）：**固定字节语义分页记忆内核**——C++ 5 区固定字节（128 KB=131,023 B，可 32 KB–4 MB）+ 8 条物理不变量 + 原子 Tx/快照 + MVCC 冷历史；Log-Det/实体扩散/BM25 → Qwen3-Reranker-0.6B → 零注入门 τ=0.10 → 设施选址子模选择；淘汰留一杠杆+影子价格；后台 LLM 抽取短事实（ADD/SUPERSEDE、日历锚点 ±5 年、硬字面量须原文出现）；**U>T>A 来源锁**（T/A 不可覆盖 U）；`memkernel serve` 本地 HTTP + dsh 插件（每 git 仓库记忆、worktree 共享、SDK/ACP prompt 默认不可信）；基准（**作者自测、v0.5 冻结提交、v1.1/1.2 未重跑**）：LongMemEval-S pilot100 73.0%=Full-Context 73.0% @1,567 vs 108,106 tok（-98.6%）、Full-500 67.8%（FC 未测）、LoCoMo 77.1–78.2% vs 82.0%、SWE-Bench-CL 12/19 = NoMem 12/19（FC 11、RAG 10）；**本机 Windows 实测有效**：uv 拉 CPython 3.12.7 建临时 venv 装 v1.2.1 win_amd64 wheel，`layout` 输出 32722/131023/524284/1048552 与 README 一致，`audit` ok（re 调用 5≤15、核心 1332≤2500 行），`pytest` **87 passed / 3 skipped**（18.03 s）；审读发现「hardware-enforced」实为进程内 C++ `can_override`+`SourceLockError`，非硬件隔离；yy 对照 10 行表：可借 P0 记忆来源分级写闸/字面量溯源/零注入门/supersede 归档，P1 可选 `memkernel serve` 旁路 A/B、`audit` 式优雅度门禁、外发清单+失败降级；不借 C++ 固定字节存储/双 GGUF 1.3 GB/dsh 插件；含 8 项未验证、5 条编号下一步 |
| [`2026-12-25-alma-agent-core-research.md`](2026-12-25-alma-agent-core-research.md) | 🔵 alma Agent 内核调研（`D:\github\alma` HEAD `ffd0e5582`，未运行、代码审读；electron `server.ts` 47,274 行、tools 109 生产 ts/32,155 行、agentExecutor 130 KB、turn-prompt 68 KB、context-compactor 114 KB、memory-service 70 KB；server-go/ai 95/29,475、internal/turns 168/55,531、turnprep 35/7,733、compaction 8/5,180、memories 20/7,773、afterturn 10/2,488）：**是否用框架**——模型/工具底座是 **Vercel AI SDK 7**（`ai` ^7.0.30 + 10 个 `@ai-sdk/*`，electron 非测试 123 文件 `from 'ai'`、49 文件引用 `@ai-sdk/*`，用 `streamText/generateText/stepCountIs/repairToolCall/stopWhen/prepareStep/activeTools`），**没有 LangChain/LangGraph/Mastra/Claude Agent SDK 主干**，编排全自研，Claude Code/Codex 等只作 ACP/CLI 子代理或 provider，server-go/ai 是 AI SDK 子集 Go 移植；**核心** = retry 壳 + 五阶段 `prepareTurn→prepareTurnRequest→streamTurn→finalizeTurn/finalizeTurnError`（PLAN.md:425-470）、主循环 `streamText` + `stopWhen` 步数/steering/`AttemptCompletion`、ACP `maxSteps:1`、空流重试/退避换 AbortController/token-limit 压缩恢复/late-steering；**上下文** = 静态头+动态追加（纯函数 `assembleBasePrompt` + Go 孪生 + golden）、记忆注入 messages 护缓存、autoCompact 默认 80%/keep 4、摘要四段 Active work/Constraints/Decisions/Context + 硬事实 verbatim 回填 + 上限（25 行/3000、30 行/3600）、原文归档 `<compaction_archives>`、清旧工具输出、`contextLimits` 从 provider 拒答学真实上限、子代理独立压缩；**记忆** = `~/.config/alma` 文件（SOUL/USER/MEMORY/HEARTBEAT/每日笔记/people/groups/chats/selfies…）+ SQLite `memories`+`memory_embeddings`（sqlite-vec 余弦）+ LLM 去重 + archive + 三层 sleep（规则/TTL → 向量近重复 → 边界簇 LLM 合并）+ 自动注入 Relevant Memories + 静态 Context Recall 指南（`alma memory search/grep`、`alma thread search/messages search` 读原文/跟分页/引用 id）+ activity 与对话记忆分离；**工具** = `rawBuiltInTools` 55 键 + MCP(`server__tool`)+插件(`plugin--id--tool`)、全目录常驻 + `activeTools` 上线 + `ToolSearch` 中途激活（PM-011 全发 ~145 工具、PM-126 漏 GenUI 常亮；常亮 ToolSearch/AskUserQuestion/4 GenUI；Bash→BashOutput+KillShell、Task→TaskOutput 宠物）、`run_script`=Bun 沙箱 PTC、`repairToolCall` 自愈、toolHooks willExecute/didExecute/onError、bashApprovalGate+bash-analyzer、rtkBridge、hashline、missionHarness、7 种 SubagentType+中途 steer/stop。yy 对照 12 行：可借 P0 压缩硬事实/归档/清旧工具输出/上限学习、工具参数自愈+输出压缩+hooks、目录常驻/线缆过滤/宠物规则；P1 记忆注入 messages+召回指南、SOUL/USER/MEMORY 分层、`/memory tidy`→三层 sleep（MEM-03）、子代理 stop/steer/list、显式完成工具 `AttemptCompletion`；不借 AI SDK 依赖、Node/Go 双实现、47k 单文件、Bun 沙箱、missionHarness；含 7 项未验证、5 条编号下一步 |
| [`2026-12-25-external-research-synthesis.md`](2026-12-25-external-research-synthesis.md) | 🔵 外部调研汇总（本轮 6 份分报告二次归纳：alma / alma UI / alma Agent 内核 / Lody / Hey Momo / MemKernel；yy 基线 `031e4a7`）：§0 结论表（只有 alma 与 yy 同栈同类；**P0 三项** = ① 审批/ask-user 交互升级 ② 压缩增强+工具治理 ③ 记忆规则层；跨报告共识 5 条；不借清单）；§1 六对象总览（类型/许可/HEAD/体量/定位/与 yy 关系）；§2 11 主题横向矩阵（内核/工具/压缩/记忆/审批/多 agent/浏览器预览/共享多端/UI/工程门禁/隐私外发）；§3 可借总清单表：**P0-1 审批四件套**（决策回执行、风险 pill+依据来源、带理由拒绝、通知 Allow/Deny）、**P0-2 文案细节**（答后一行记录、建议答案不选 always、长期选项入菜单、原词不改写、防误触）、**P0-3 ask-user**（对象化 schema description/multiSelect/recommended/preview、Recommended 徽章、Later、草稿回填、问答总结卡、限高）、**P0-4 压缩增强**（硬事实 verbatim 回填、原文归档 `<compaction_archives>`、清旧工具输出、从 provider 拒答学上限）、**P0-5 工具治理**（`repairToolCall`、执行期输出压缩、hooks willExecute/didExecute/onError、目录常驻+`activeTools` 线缆过滤+`ToolSearch`+常亮/宠物工具规则、PM-011/PM-126 回归）、**P0-6 记忆规则层**（U>T>A 来源分级写闸、硬字面量溯源、零注入门、supersede 归档 = MEM-03）、**P0-7 变更与 diff**（内联 Edit diff 20 行/360px、改动构成分类、回复后清单、行级评论发回对话）、**P0-8 bot 透明化**（`/bot` 页、`fetch_url` 读 robots+限流、可选 Web Bot Auth）、**P0-9 线程状态账本+fence**；P1-1..P1-10（Git 面板两阶段、ACP 接入、预览元素批注+视口、命令面板+项目搜索+设置定位、侧栏收件箱、GenUI 声明式围栏、多 agent 四规则、Agent Role+Prompt Shortcut、skill bundle、工程门禁补强）；P2 观望项；§4 不借清单（alma 双后端/AI SDK/47k 单文件/MyGo fork/全局免问；Lody E2EE+CRDT+iroh/团队账号/Electron/Rust 重写；Hey Momo 电话/社交/账号/支付；MemKernel C++ 固定字节/双 GGUF）；§5 落地路线 B1→B6+评估批；§6 未验证项汇总；§7 下一步 5 条（B1..B5 方案，先设计不改码）；**补篇 §2.1**（对照《主流Agent调研报告.md》三维度补 alma 读码实现）：A 配置自知与代改 = `alma-guide`/`self-management` 两内置 skill + `alma config get/list/set`（本地 `/api/settings`，仅校验 defaultModel）+ `ALMA_TOOL_CALL_ID` 模型 shell `userOnly` 拒绝 + 无 `~/.config/alma` 路径写保护；B 资料库 = 无云资料库，`references` 双链 26 种 kind（`alma://kind/id`、`@[label](uri)`、提示只放短卡、`alma ref resolve --full` file ≤512 KiB / thread 分页、backlinks/graph）+ DOCX mammoth 抽文本 / PDF 能力白名单占位 + FTS/语义/activity 多通道；C 定时任务 = `scheduler` skill 管 `alma cron add at|every|cron`（main|isolated、deliver-to+platform、via-agent、model/effort/timezone/timeout）+ 进程内 croner/JSON `~/.config/alma/cron/` + 一次性过期补跑/重启恢复/超时看门狗 + daemon 仅 macOS launchd/Linux systemd（Windows `ErrUnsupported`）/Alma Server Linux·Docker + 无睡眠唤醒 + `heartbeatService` 巡检 HEARTBEAT.md + webhooks 验签/去重/限速；新增 P0-10 配置自查+受控代改+模型 shell `userOnly`、P0-11 统一引用对象双链、P1-11 文档解析两档、P1-12 调度增强、P1-13 心跳巡检、P2-14 webhook 网关 |

| [`2026-12-25-autotest-research.md`](2026-12-25-autotest-research.md) | 🔵 自动化测试仓库调研（克隆至 `D:\github\autotest`；yy 基线 `cd0d7ad`，未安装/未运行任何项目）：**Midscene.js**（MIT，16,079★，v1.21.2，23 packages+9 apps，生产 213,036 行/测试 246,066 行，截图优先 VLM、26 family、TaskCache、200 题仅 grounding 自测，Windows 有 CI 但安装重）｜**Hercules**（Apache-2.0，1,297★，v2.3.2，Python 3.13+LangGraph 双层状态机、SoM+置信门 0.5/0.6、代码判定+模型 0.7/0.6 灰区 unverified≠pass、每步脱敏证据+junit.xml、39 MCP 工具+daemon `127.0.0.1:7373`+`init --agent` 写 6 种 agent 配置；遥测默认开 PostHog；Windows 多处 `fcntl`/POSIX-only）｜**qa-agent**（FSL-1.1-ALv2，1,362★，包名 `passmark` 1.0.16 与 README `@bug0/ai` 不一致，停更 3 月、无 CI，13 测试文件/166 全 mock；Redis 缓存 `new Function` 回放+快照校验+失败回退 AI；Claude+Gemini 断言+Gemini arbiter 每次≥3 次调用；2,521 行 acorn AST 白名单解释器）｜**Auto Inspector**（根 Apache-2.0/backend UNLICENSED，261★，44 提交全在 2025-02-04..14 已停更；NestJS+LangChain 0.3+gpt-4o 硬编码，测试 95 行脚手架、无鉴权/无持久化、评测默认 completed）｜**MeterSphere v3.x**（GPLv3+附加条款，13,697★，v3.6.11-lts，Spring Boot 3.5.16+Java 21+Spring AI 1.1.8，生产 552,471 行/测试 68,756；zip 快照无 .git；AI 仅对话抽屉+模板式功能/接口用例生成，无 agent/MCP/视觉/RAG，CE 无性能/UI 测试且 API 执行需外置 task-runner/result-hub）；yy 对照：browser 组 6 工具 → 可借 P0-1 SoM+置信门、P0-2 判定分层+脱敏证据链+junit.xml、P0-3 spec/lint/approve/run/export、P0-4 测试能力 MCP/CLI；P1 缓存回放/按需断言共识/外发边界；不借 5 仓库运行时、qa-agent FSL+`new Function`、auto-inspector 整体、MeterSphere 重型平台；含 7 项未验证、5 条编号下一步 |

| [`2026-12-25-runner-research.md`](2026-12-25-runner-research.md) | 🔵 Runner 调研（`D:\github\runner`，HEAD `5126b4be`，v0.22.3，MIT，675★/55 fork/98 issue，3,341 commits，175 tags，10 contributors；yy 基线 `b8a3419`）：**不是 agent，而是给 CLI coding agent 用的原生终端复用器 + 多智能体编排器 + 远程控制客户端**（Claude Code/Codex/agy/pi 一级，Grok Build/Copilot CLI/Cursor/OpenCode v2/TRAE 社区，oh-my-pi 基线；不内置模型/工具/审批）；Rust 生产 **563,456 行** + 测试 **377,413 行**（66%）；分 crate prod/test：app 333,291/130,333、daemon 217,793/128,385、terminal 33,372/18,987、core 29,796/6,760、cli 24,692/15,167；`#[test]/#[tokio::test]` **5,997** + `#[gpui::test]` 39；Cargo.lock 894 包；vendor libghostty-vt vt-1.0.2（796 .zig，6 补丁）；docs 576 md（features 14+archive 83、guide 48、tests 342、runs 204）+ 7 workflows（ci 24.9KB、nightly 39.1KB、release 28KB 等）；进程 `Runner`(GPUI `=0.3.0`, 不链接 daemon) ↔ `runnerd` sidecar（单写者 SQLite `runner.db` 32 迁移、portable-pty/ConPTY/WSL2、任务 `events.ndjson`、推送式 `[inbox]`、阶段 `Ended>NeedsYou>Failed>Interrupted>Working>Settled` + `SETTLE_WINDOW=5s`）↔ `runner` CLI（15 组约 86 叶命令，`--json`/`-q`/`--node`，退出码 0/1/2/3/5 + wait 10/11/12/13，daemon RPC 263 仅暴露约 61，无 HTTP API/无通用 MCP server，MCP/技能直接改写各 agent 用户配置 + `.runner-managed` 技能）；IPC 为 1 字节 type+u32LE 长度（≤64 MiB），UDS / Windows 命名管道 `\\.\pipe\com.wycstudios.runnerd`，`Hello{exe_sha256}` 更新重启；终端 daemon `TerminalModel` + app `TerminalMirror`（`!Send/Sync` libghostty-vt）+ 不可变 `ViewportSnapshot` + `TerminalElement` 11,700 行，10k 回滚、Kitty graphics、OSC 7501 状态协议（`idle/working/done/blocked/error:kinds=permission,question,auth`，按 agent 版本门槛+回退链），hooks 仅做身份/协调；远程 LAN→Tailscale→Relay 自动升级，配对 CPace(ristretto255)→Noise_XXpsk3→Noise_IK 指纹钉扎，300s 窗口、PIN 5 次锁，Keychain/Windows 凭据管理器/Linux 0600，中继仅可见元数据；遥测默认**开**（每日 1 次匿名心跳，`DO_NOT_TRACK=1` 可关）；更新 Sparkle 公证 + Win/Linux minisign；**本机实测**：`cargo test -p runner-core --locked` **275 passed/0 failed**（测试 29.29s，总 585s），`cargo check -p ghostty-vt-sys` exit 101（`build.rs:491` 无 Zig 0.17.0），未构建桌面 app；yy 对照：可借 **P0-1 OSC 7501 状态协议+归约器**、**P0-2 远程配对/E2EE**、**P0-3 事件日志驱动 Mission 编排**、**P0-4 agent-facing CLI 契约**、**P0-5 app/daemon 进程与协议边界**；P1 Git changes 刷新去重、MCP/技能跨 agent 配置+managed 标记、遥测透明（不借默认开）、QA/发布工程（qa-lock/runs 留证/nightly 去抖/回读）；不借 GPUI+Zig 栈、原生终端复用、默认遥测、单人流程治理/私有 .pen、WSL2 target、万行单文件、GPL 时段版本；含 7 项未验证、5 条编号下一步 |
| [`2026-12-25-mainstream-agent-three-dimensions-research.md`](2026-12-25-mainstream-agent-three-dimensions-research.md) | 🔵 主流 Agent 三维度横向调研（WorkBuddy / QwenWork / Claude Code / Antigravity / Codex / Pi 的配置自知与代改、资料库读取与使用、定时任务与唤醒；`as_of a5efbf5`，原根目录「主流Agent调研报告.md」）：执行摘要、逐产品机制、yy 对照与 P0/P1/P2 建议；`2026-12-25-external-research-synthesis.md` §2.1 的对照来源 |
| [`2026-12-25-kiri-research.md`](2026-12-25-kiri-research.md) | 🔵 Kiri 调研（`D:\github\kiri`，HEAD `22d09eb0`，v0.3.4，Apache-2.0，19,015★/952 fork/106 issue/63 contributors，创建 2026-11-02，706 commits，17 tags；yy 基线 `572d83f`）：**Rust 轻量容器运行时**（Docker Engine API 1.48 + Compose/buildx 兼容；macOS 用 VZ/自研 HVF VM、Windows 经 WSL2（`kiri-win.exe` 仅桥）、Linux 直跑内核；无 runc/shim/dockerd——guest PID 1 约 900 KB 静态 Rust agent，`clone3`+`CLONE_INTO_CGROUP`+自研 seccomp deny-list+手写 rtnetlink/nftables+DNS/DHCP）；Rust 生产 **363 文件/403,918 行**（`kiri` 243k、`kiri-init` 59.5k、`kiri-win` 28.9k、`kiri-image` 25.1k、`kiri-vmm` 20.7k、`kiri-api-proto` 18.3k）+ `#[test]` **3,216**；另有 UI 测试 JS 194/18,160、`tests/e2e.sh` 3,993 行/911 断言、Kiri 的 fix-registry 415 条（无 CI 强制）、`regressions.tsv` 1,135 行、22 个内核补丁、42 语言、7 workflows；**文档漂移 11 项**（中文 README 38 vs 42 语言、development.md 仍写 Virtualization.framework 而默认已 HVF、HVF 下 Rosetta 不可用、sleep 实为关机、Forge 实为外部 worker 二进制非 Cargo 依赖、ROADMAP 过期、bench 停在 VZ 时代等）；**本机实测**：`cargo test -p kiri-proto -p kiri-zstd` 42+3 passed（16.1 s）、`cargo test -p kiri-image --lib` 257 passed/1 ignored（89 s）；未构建 daemon/VM/UI；yy 不同赛道非竞品，可借 P0 回归因果登记+具名检查、真实二进制 e2e+SOAK、插件权限清单+secret 代次+宿主渲染、CI 防自改/两阶段签名，P1 i18n 门禁+headless 页面测试、perf 对照 main、更新安全对照，P2 外部容器沙箱评估；不借自研 VMM/内核补丁/无 runc 运行时/万行单文件/WSL2 前置；含 7 项未验证、5 条编号下一步 |

## 日志（log，只追加）

| 文档 | 说明 |
|---|---|
| [`2026-12-24-handover-log.md`](2026-12-24-handover-log.md) | 📜 yy 交接历史批次（§1–§183，最新批次在文末；D10 只追加） |

## 归档（`_archive/`，不登记、只读）

> 三分类目录：`_archive/outdated/`、`_archive/implemented/`、`_archive/not-doing/`。归档文档**只读**、不登记进 `registry.json`（门禁 D5 禁止登记），文件名保持归档时的原名（不加日期前缀，门禁 D12 只对顶层强制日期）；门禁 D14 要求每个归档文件位于三目录之一，并在 `_archive/README.md` 列出。

### 过时（已被取代 / 早期调研 / 未推进草案）

| 文档 | 归档原因 |
|---|---|
| [`_archive/outdated/yy-research-report-2026-12-16.md`](_archive/outdated/yy-research-report-2026-12-16.md) | 2026-12-16 现状调研，结论已被 roadmap 取代 |
| [`_archive/outdated/rethinking-claude-code-best-practices.md`](_archive/outdated/rethinking-claude-code-best-practices.md) | 原文摘录，非结论 |
| [`_archive/outdated/agent-context-notes.md`](_archive/outdated/agent-context-notes.md) | 推文合集素材，非结论 |
| [`_archive/outdated/rsi-paper-landscape-2026-12-19.md`](_archive/outdated/rsi-paper-landscape-2026-12-19.md) | 已完整并入 rsi.md §2 |
| [`_archive/outdated/adoption-plan.md`](_archive/outdated/adoption-plan.md) | 2026-12-17 早期借鉴方案，已被 roadmap/next-phase-plan 与落地取代 |
| [`_archive/outdated/pi-research.md`](_archive/outdated/pi-research.md) | 2026-12-17 早期调研，借鉴项已落地或否决 |
| [`_archive/outdated/conecode-research.md`](_archive/outdated/conecode-research.md) | 2026-12-17 早期调研，借鉴项已落地或否决 |
| [`_archive/outdated/antigravity-research.md`](_archive/outdated/antigravity-research.md) | 2026-12-17 早期调研，借鉴项已落地或否决 |
| [`_archive/outdated/claude-code-best-practice-research.md`](_archive/outdated/claude-code-best-practice-research.md) | 2026-12-17 早期调研，借鉴项已落地或否决 |
| [`_archive/outdated/agent-memory-context-research.md`](_archive/outdated/agent-memory-context-research.md) | 早期调研，结论已并入 2026-12-24-memory-retrieval-evaluation.md |
| [`_archive/outdated/windows-agent-toolkit-spec.md`](_archive/outdated/windows-agent-toolkit-spec.md) | 未采纳草案（评审指出结构性错误后未推进） |
| [`_archive/outdated/windows-agent-toolkit-spec-review.md`](_archive/outdated/windows-agent-toolkit-spec-review.md) | 上述草案的评审，随草案归档 |

### 已实现（计划、审计与差距清单已全部收口）

| 文档 | 归档原因 |
|---|---|
| [`_archive/implemented/audit-report.md`](_archive/implemented/audit-report.md) | 审计 N1–N12 已修复（历史审计记录） |
| [`_archive/implemented/docs-code-gap-audit.md`](_archive/implemented/docs-code-gap-audit.md) | G1–G7 全部修复/勘误 |
| [`_archive/implemented/eval-set-design.md`](_archive/implemented/eval-set-design.md) | 评测集设计，S1–S5 已落地 |
| [`_archive/implemented/sandbox-rules-design.md`](_archive/implemented/sandbox-rules-design.md) | 沙箱路径规则表，已落地 |
| [`_archive/implemented/artifact-preview-design.md`](_archive/implemented/artifact-preview-design.md) | Artifact 预览与安全渲染面，已落地 |
| [`_archive/implemented/remote-control-plan.md`](_archive/implemented/remote-control-plan.md) | 远程接管方案 A，P0–P3 已落地 |
| [`_archive/implemented/remote-relay.md`](_archive/implemented/remote-relay.md) | 盲中继 yy-relay/1 最小版已落地 |
| [`_archive/implemented/2026-12-20-side-chat-design.md`](_archive/implemented/2026-12-20-side-chat-design.md) | /side 裁剪版 v1 已落地 |
| [`_archive/implemented/2026-12-24-teststudio-hardening-plan.md`](_archive/implemented/2026-12-24-teststudio-hardening-plan.md) | 运行时加固 B0–B6 全部完成 |
| [`_archive/implemented/round2-review-report.md`](_archive/implemented/round2-review-report.md) | 第二轮复审问题已全部修复 |
| [`_archive/implemented/round2-review-fix-plan.md`](_archive/implemented/round2-review-fix-plan.md) | 修复计划已全部完成 |
| [`_archive/implemented/2026-12-20-adversarial-review.md`](_archive/implemented/2026-12-20-adversarial-review.md) | F1–F10 修复于 27a7886 |
| [`_archive/implemented/2026-12-20-adversarial-review-2.md`](_archive/implemented/2026-12-20-adversarial-review-2.md) | A1–A7 修复于 27a7886 |
| [`_archive/implemented/2026-12-21-third-party-audit.md`](_archive/implemented/2026-12-21-third-party-audit.md) | 问题修复于 1966603 |
| [`_archive/implemented/2026-12-23-test-ci-audit.md`](_archive/implemented/2026-12-23-test-ci-audit.md) | T1–T24 已收口 |
| [`_archive/implemented/2026-12-24-mainstream-agent-gap-review.md`](_archive/implemented/2026-12-24-mainstream-agent-gap-review.md) | G-01..G-10 全部落地，清单已清空 |
| [`_archive/implemented/2026-12-20-long-running-harness-gap.md`](_archive/implemented/2026-12-20-long-running-harness-gap.md) | S1–S4 已实现 |
| [`_archive/implemented/2026-12-20-multi-agent-gap-matrix.md`](_archive/implemented/2026-12-20-multi-agent-gap-matrix.md) | 40 项机制层已落地（完全缺失 0 项） |
| [`_archive/implemented/2026-12-20-multi-agent-cost-benefit.md`](_archive/implemented/2026-12-20-multi-agent-cost-benefit.md) | T1 fanout 已落地（T2 暂缓） |
| [`_archive/implemented/2026-12-20-eval-verification-gap.md`](_archive/implemented/2026-12-20-eval-verification-gap.md) | 差距已闭环，§8 落地记录 |
| [`_archive/implemented/2026-12-22-worktree-task-gap.md`](_archive/implemented/2026-12-22-worktree-task-gap.md) | G1–G4 已实现（G5 不做） |
| [`_archive/implemented/2026-12-22-diff-capability.md`](_archive/implemented/2026-12-22-diff-capability.md) | D1–D4/D6 已实现（D5/D7/D8 搁置） |
| [`_archive/implemented/2026-12-22-chat-search-gap.md`](_archive/implemented/2026-12-22-chat-search-gap.md) | L1/L2 已落地（L3 暂不做） |
| [`_archive/implemented/2026-12-22-fetch-crawl-library.md`](_archive/implemented/2026-12-22-fetch-crawl-library.md) | fetch_url 缺陷修复 + library 四工具落地 |
| [`_archive/implemented/2026-12-22-crawl-site-test.md`](_archive/implemented/2026-12-22-crawl-site-test.md) | 缺陷修复后复跑通过 |
| [`_archive/implemented/2026-12-23-powershell-agent-pitfalls.md`](_archive/implemented/2026-12-23-powershell-agent-pitfalls.md) | 规则已合并进 ShellNote（T15 不做） |

### 明确不做（评估结论为否决 / 不迁移 / 不采纳）

| 文档 | 归档原因 |
|---|---|
| [`_archive/not-doing/provider-breadth-evaluation.md`](_archive/not-doing/provider-breadth-evaluation.md) | 本阶段不做（reject），仅保留评估结论 |
| [`_archive/not-doing/2026-12-24-framework-removal-evaluation.md`](_archive/not-doing/2026-12-24-framework-removal-evaluation.md) | 现阶段不做全量去框架重写 |
| [`_archive/not-doing/2026-12-24-wails-research.md`](_archive/not-doing/2026-12-24-wails-research.md) | 不建议迁移 Wails/FluidUI |
| [`_archive/not-doing/2026-12-24-horizon-research.md`](_archive/not-doing/2026-12-24-horizon-research.md) | 不搬 Python 流水线、不重写内核 |
| [`_archive/not-doing/2026-12-24-nsgo-nsh-ecosystem.md`](_archive/not-doing/2026-12-24-nsgo-nsh-ecosystem.md) | 不替换 MyGo |
| [`_archive/not-doing/2026-12-21-tern-research.md`](_archive/not-doing/2026-12-21-tern-research.md) | 不迁移，只借决策 |
| [`_archive/not-doing/kubai-icons-usage-report.md`](_archive/not-doing/kubai-icons-usage-report.md) | 不建议整套入仓 |

## 命名规则

- **顶层文档统一「日期+名称」**：`docs/` 下的顶层 Markdown 文档一律 `YYYY-MM-DD-<name>.md`，日期前缀为文档创建/基线日期（取 `registry.json` 的 `date`），`<name>` 为小写 ASCII kebab-case（`a-z0-9-`），不含中文、空格、大写、下划线；门禁 D12 强制。`README.md` 豁免。
- 日期前缀只是文件名的一部分，不替代 `registry.json` 的 `date`（最后更新日期）与 `as_of`（代码基线）；改内容时不必改文件名。
- 按内容定名，类别后缀沿用：`-research`（调研）、`-audit` / `audit-report`（审计）、`-plan`（方案）、`-optimization`、`-compare`（对比）。
- 不加 `yy-` 前缀（仓库即 yy）；仅对比类保留 `yy-vs-…`。
- `reference/<来源>/`、`auto-pr/`、`_archive/`、`generated/` 等子目录**不强制日期前缀**，只要求 kebab-case（`reference/` 保留来源原名，来源名含非 ASCII 时改英文并在 `reference/README.md` 记原文件名）；归档文档保持归档时的原名。
- 归档分三目录：`_archive/outdated/`、`_archive/implemented/`、`_archive/not-doing/`，文件名不变。

## 维护约定

1. **新增文档**：按命名规则放进 `docs/`（`YYYY-MM-DD-<name>.md`；外部冻结参考放 `docs/reference/<来源>/`），在 `registry.json` 加一条，并在本文件对应分区加一行。
2. **改名**：`git mv` + 同步 `registry.json`、本文件、正文相对链接（D9）；不要留旧名副本。
3. **改状态**：只改 `registry.json` 的 `status` / `as_of` / `note`，正文不用动。
4. **同主题只留一篇 active**（`topic` 相同）；被取代的改 `reference` 并在 `note` 写"被 `<file>` 取代"。
5. **归档**：判定为过时 / 已实现 / 明确不做后，`git mv docs/<file> docs/_archive/<outdated|implemented|not-doing>/<file>`，从 `registry.json` 删除，在 `_archive/README.md` 与本文件归档表加一行，正文入链改为 `_archive/<分类>/<file>`；不要 `rm`。
6. **数字不手写**：代码量 / 工具数 / 测试数 / 依赖版本引用 `generated/facts.md`；改代码后用 `YY_FACTS_UPDATE=1 go test ./internal/archtest -run TestDocsFacts -count=1` 重新生成（D11 校验一致）。
7. **不写"最终版 / v2 / 最新"**：用 `status` + `as_of` 表达。
8. 门禁：`go test ./internal/archtest -count=1`（D0–D14 全部生效：D8 topic 唯一 + `as_of` 可解析、D9 相对链接存在（归档兜底递归 `_archive/**`）、D10 log 只追加、D11 facts 一致、D12 顶层日期+名称 / 子目录 kebab-case、D13 active 不手写数字、D14 归档三分类且已列入 `_archive/README.md`；规则见 `2026-12-18-docs-governance.md` §6）。
