# yy 与主流 Agent 差距检查（安全 · 稳定 · 好用）

> 检查日期：2026-12-24 · 对照对象：腾讯 WorkBuddy、阿里 QwenWork、字节 Trae、Claude Code、OpenAI Codex CLI、Google Antigravity 2.0
> yy 基线：HEAD `031e4a7` 工作树（含运行时加固 B0–B6、`/handover`、滚动到底部与输入框调高、本轮四项优化，以及差距检查 G 项全部：G-01/02/03/07、G-06/08、G-04/05/09/10 与回收站式删除拦截）；代码量、工具数、测试数见 [`generated/facts.md`](generated/facts.md)
> 性质：竞品能力对标与优化记录（reference），不是发布承诺；外部产品信息来自各家公开文档与 2026-12 的公开报道，可能随版本变化

## 1. 结论

1. **安全是 yy 的强项，不是短板。** 在"红线硬拒 + 能力位审批 + 审批参数绑定 + OS 级沙箱 + 哈希链审计 + PII 外发审批"这套组合上，yy 与 Codex CLI 同级，覆盖面比桌面类产品（WorkBuddy / QwenWork / Trae / Antigravity）更细；主要差距在**用户可感知的防护**：改动前预览、修改前备份与回收站式删除保护（本轮已补审批 diff 预览、修改前备份提示与纯删除命令的回收站拦截）、后台自动审查。
2. **稳定性差距集中在"模型请求与长任务"**：主流产品普遍把瞬时失败重试、断点续跑、自动压缩做成了默认行为；yy 在本轮之前只在配置了 `retry_model` 时才有模型级重试，未配置时一次 5xx 或网络抖动就会让整轮失败。本轮已把同模型重试做成默认。
3. **好用差距集中在"输入与配置的低摩擦"**：六家产品普遍具备输入历史回溯、服务商预设与一键连通性测试、会话级草稿、计划产物审批、只读代码审查预设等；yy 在界面密度、命令面、记忆与评测上并不落后，短板是这些细节。本轮已补输入历史、服务商预设与测试连接、审批 diff 预览，以及计划产物与内联 diff 批准、运行中切换模型与实时语音转写。
4. **不建议照搬的部分**：云端 7×24 托管（QwenWork/WorkBuddy 云端）、内置 IDE（Trae）、多模型并行 Swarm 看板（Antigravity）、自动审批分类器模型（Claude Code / Codex `auto_review`）——与 yy 的本地单二进制、审批即人、零额外模型调用的产品纪律冲突，或收益不足以覆盖复杂度（见 §7）。

## 2. 检查范围与方法

- 三轴：**安全**（默认防护、审批、隔离、审计、数据外发）、**稳定**（失败恢复、长任务、上下文管理、并发与持久化）、**好用**（输入、配置、可见性、命令面、协作与可发现性）。
- 对每家产品列出其公开可查的能力要点，逐项对照 yy 的现状（源码与文档核对），只把"用户能感知且 yy 可落地"的项计入差距。
- 外部信息为 2026-12 时点的公开资料（官方文档、发布说明、产品页），未做装机实测；因此对具体交互细节保留不确定性，结论以能力类别为单位。

## 3. 逐家对照

### 3.1 腾讯 WorkBuddy

- **定位**：桌面 Craft / Plan / Ask 三模式 Agent，叠加 Experts、Skills、Connectors、Automation 定时任务与 IM 远程。
- **安全**：权限两档；安全中心提供文件 / 命令 / 网络三态规则；**修改已有文件前自动快照备份**；**删除保护（进回收站、批量删除阈值 50 需审批）**；敏感数据保护与审计中心。
- **稳定**：本地与云端沙箱双轨；Automation 定时与失败记录。
- **好用**：输入框空时 `↑` 回溯最近 20 条历史输入；超长粘贴折叠；模型可中途切换；IM 远程与专家/技能市场。
- **yy 对照**：yy 有快照（`/undo`、`/rewind-files`、文件时间线、单 hunk 撤销）与路径规则表，**本轮已补修改前备份提示与回收站式删除拦截**（纯删除命令的目标移入 `.yy/trash`，`/trash` 可列出、恢复或清空，见 §5 第 15 条；复杂命令仍交 shell，回收站不构成隔离边界），删除类命令在 `ask` 下询问、在 `auto` 下仅靠红线（批量删除 ≥50 个文件也会询问）；yy 无 IM 远程（有手机远程接管）；**本轮已补运行中切换下一轮模型**（`/model` 与模型菜单在当前回合结束后切换，见 §5 第 13 条）。输入历史与超长粘贴折叠本轮已补齐（20 条、草稿保存；超长粘贴折叠见 §5 第 10 条）。

### 3.2 阿里 QwenWork

- **定位**：桌面 + 云端 7×24 + 企业协同；Awareness 记忆、可复用技能/工作流、专家套件、连接器、定时任务、浏览器自动化（仅桌面端）、百万上下文、Office 产物、并行任务队列、工具调用自我纠错、企业管理员权限边界。
- **yy 对照**：yy 有长期记忆（Markdown 笔记 + 索引）、Skills、MCP 连接器、定时任务、浏览器工具组（默认关）、并行 `fanout`（只读 1–3 支）与 `bash_async` 任务队列；**本轮已补写工具失败的自我纠错**（`write_file` / `edit_file` 的确定性失败回给模型一条 `Next step:` 修正，同一失败再次出现则要求停止重试，不绕过审批、沙箱与读集，见 §5 第 12 条；只读工具退避重试与熔断、截断守卫续写、空回复重试仍保留）；无云端托管与 Office 产物生成（yy 产物是 HTML/SVG 预览与文件卡片）。

### 3.3 字节 Trae

- **定位**：IDE（Builder / SOLO / Chat）与 Agent 模式；2026-10 合并 TraeWork 与 TraeCode。
- **安全**：`.traeignore`；无本地模式（隐私/遥测争议）。
- **稳定**：Plan 模式、SPEC 模式、skill / rules（`.trae/rules/`）/ memory、多模型、云端并发、手机查看进度。
- **yy 对照**：yy 有 `/plan`、`/grill-me`、AGENTS.md 与 `@path` 导入、`.yy/commands`、`.gitignore` 语义的快照排除；无 SPEC 产物式工作流；`.traeignore` 类项目级忽略文件本轮已补（工作区根 `.yyignore`，见 §5 第 9 条）；yy 纯本地，无遥测。

### 3.4 Claude Code

- **安全**：6 种权限模式（`auto` 由第二分类器模型后台审查）；hooks 29 种事件；检查点为 Claude 编辑的文件做快照；沙箱默认关、仅 macOS / Linux / WSL2。
- **稳定**：自动压缩抖动保护；Subagents 可嵌套 5 层；`/rewind`（含 Summarize from here）。
- **好用**：60+ 斜杠命令（`/btw`、`/rewind`、`/plan`、`/compact`、`/recap`、`/tasks`、`/permissions`、`/ultrareview`、`/usage`、`/doctor`）；Skills；CLAUDE.md / AGENTS.md + auto memory；VS Code 扩展内联 diff 审批；remote control。
- **yy 对照**：yy 审批弹窗**本轮之前不显示 diff**（本轮已加 edit_file / write_file 改动行预览与脱敏）；yy 有 `/doctor`、`/plan`、`/compact`、`/diff`、`/export`、`/undo`、`/rewind-files`、`/handover`、`/side`、`/worktree`、`/schedule`、`/memory`、`/search` 等，但缺 `/recap`（会话回顾）、`/btw`（旁支提问——`/side` 已覆盖大部分场景）、`/tasks`（后台任务有面板，无独立命令）、`/usage`（每轮 meter 与用量页已覆盖）；yy 无 auto memory 式的模型自动写记忆（有自动 worklog 与 `/remember`）；yy 有 OS 沙箱（Windows / Linux）比 Claude Code 的默认关闭更实。

### 3.5 OpenAI Codex CLI

- **安全**：沙箱三档（`read-only` / `workspace-write` / `danger-full-access`）+ 审批（`on-failure` / `on-request` / `never`）；`workspace-write` 默认断网；OS 级沙箱；`approvals_reviewer = "auto_review"` 自动审查子智能体；MCP OAuth 凭据存钥匙串；`requirements.toml` 托管策略与 granular approval policy。
- **稳定**：`codex resume`、`--image`、subagents、`--search`、`/compact`、`/new`。
- **好用**：`/review` 多预设只读代码审查；`/diff`、`/status`；`AGENTS.md` + `/init`；`config.toml` profiles；`codex exec`。
- **yy 对照**：yy 的 OS 沙箱（`internal/ossandbox`，Windows Low 完整性 / Linux Landlock）与审批组合在思路上与 Codex 最接近，且默认审批更保守（`ask`）；yy 网络默认允许（可选阻断代理，软约束），Codex `workspace-write` 默认断网；yy 有 `/diff`、`/init`、AGENTS.md、headless `yy -p`，**缺 `/review` 类只读审查预设**（可用自定义命令 `.yy/commands/adversarial-review.md` 近似，但不是只读强制）；yy 无 profiles 与托管策略文件（配置即 `config.json` + 签名 hooks/规则）。

### 3.6 Google Antigravity 2.0

- **定位**：桌面指挥中心 + Mobile / Web / CLI / IDE / SDK；Gemini 4 + Orchestrator。
- **安全**：权限三档（Request Review / Auto / Turbo）；浏览器下载需审批；企业 admin 控制。
- **稳定**：Implementation Plans 产物（结构化计划 + 内联 diff，批准后才执行）；Walkthrough；Swarm 看板（Coordinator + 专家子 Agent + verifier）；Automations（cron）。
- **好用**：`/swarm`、`/goal`、`/grill-me`、`/schedule`、`/btw`；Review 统一多文件 diff；内置浏览器验证器 `/browser`；实时语音转写；插件市场；会话分叉；Settings Search；OpenTelemetry；Generative UI；长对话"滚动到顶部"按钮。
- **yy 对照**：yy 有 `/grill-me`、`/schedule`、会话分叉、设置搜索（`settingsindex.go`）、生成式 UI 竖切（artifact 回发消息）、浏览器工具组、定时任务页、滚动到底部按钮；**本轮已补 Implementation Plans 式的"计划产物 + 内联 diff 批准后执行"**（`/plan` 回合把计划写入工作区 `.yy/plans/`，回复下方显示含内联 diff 与「批准并执行」的计划卡片，见 §5 第 11 条）；yy 有 `fanout` 与多智能体编排记录，但无 Swarm 看板式并行写任务；**本轮已补录音中的实时语音转写**（见 §5 第 14 条）；无 OpenTelemetry。

## 4. 三轴差距矩阵

| 轴 | yy 已具备（与主流同级或更强） | 本轮补齐 | 仍存在的差距（按收益排序） |
| --- | --- | --- | --- |
| 安全 | 112 条红线硬拒；能力位审批与 `auto/ask/unsafe`；审批参数绑定（`args_hash`）；OS 沙箱（Windows Low / Linux Landlock）；哈希链审计；密钥脱敏；PII 外发审批；路径规则表；信任目录；不可记住类工具；安全承诺行为测试 | 审批弹窗 diff 预览（`edit_file` / `write_file` 改动行，`-` 行标红、密钥脱敏、单行 96 字符截断、最多 8 行并提示剩余行数）；批量删除确认（单条 shell 命令删除 50 个及以上已有文件时 auto 模式也询问，理由含 `/undo` 提示）；改动前备份提示（预览首行注明已有文件先存入文件历史）；删除目标预览（列出 `rm` / `Remove-Item` / `find -delete` 的目标与文件数）；项目级忽略文件 `.yyignore`（只影响只读遍历：快照 / 差异 / 撤销、`rg`、`@` 列表，不放宽安全边界）；回收站式删除拦截（纯删除命令的字面工作区目标移入 `.yy/trash/<时间戳>/`，`/trash list\|restore <id\|latest>\|empty` 可恢复或清空，失败整体回滚；复杂/通配/动态命令仍交 shell，属执行面增强不构成隔离边界） | 网络默认更严（可选）；托管策略文件；回收站不接管复杂删除（管道、重定向、通配符、变量、命令替换、`find -delete`） |
| 稳定 | 只读工具退避重试与熔断；`retry_model` 切换；输出截断续写；空回复与无最终回答兜底；循环守卫；副作用账本；中断回合恢复；三层压缩；单轮费用与墙钟上限；快照与原子写 | 无 `retry_model` 时的同模型瞬时失败重试（传输错误 / 5xx / 非配额 429，`Retry-After` 上限 10 秒，否则 800ms–2s 抖动；最多 2 次重试；可取消；配额 429 与 400/401/403 不重试）；写工具失败的自我纠错（确定性失败给一条 `Next step:`，同轮同一失败再次出现要求停止重试，不绕过审批/沙箱/读集）；计划产物与批准后执行（`/plan` 回合写 `.yy/plans/` 并在回复下方显示计划卡片，批准后关闭规划模式、切回完整工具并执行） | 后台自动审查；更细的断点续跑（按工具调用恢复） |
| 好用 | 流式 Markdown、步骤与耗时、可停止、排队插话可撤回、产物卡片与版本、每轮用量、回复动作行、follow-up、命令胶囊、`/` 与 `@` 菜单、设置搜索、多模型与独立密钥、`/handover`、`/side`、`/plan`、`/grill-me`、`/schedule`、`/memory`、`/doctor`、手机远程、托盘与全局快捷键 | 输入框 `↑`/`↓` 历史回溯（最近 20 条、保留草稿、不覆盖 `/` `@` 菜单选择）；模型编辑器 7 个服务商预设与"测试连接"（`GET <base>/models`，10 秒超时，错误脱敏截断）；按聊天保留草稿（切换聊天保存并恢复未发送文本）；`/review [risk|tests|simplify] [focus]` 只读审查（在只读侧栏对话中发送审查提示）；`/recap` 本地回顾（提问/回复数、首末问题、改动文件，不调用模型）；超长粘贴折叠（超过 1500 字的粘贴折叠为显示字数的胶囊，可展开编辑、移除或随消息发送，折叠文本不作为命令解析）；计划卡片（内联 diff、批准并执行 / 保留计划 / 打开计划）；运行中切换模型（排队到当前回合结束，流式回合与审批绑定保持旧模型）；录音中实时语音转写（每 1.2 秒转写最近 30 秒，最终结果替换实时文本） | Swarm 式并行写任务；OpenTelemetry |

## 5. 已实施（源码层）

1. **审批弹窗 diff 预览（安全）**：`internal/app/approvalpreview.go` 解析 `edit_file` 的 `old_text` / `new_text`（去掉公共前后缀行）与 `write_file` 的 `content`，生成 `-` / `+` 行；每行经 `audit.MaskSecrets` 脱敏、制表符展平、超过 96 个字符截断；最多 8 行，超出显示"另有 N 行未显示"。`approvaldialog.go` 在弹窗打开时写入 `askPreview` / `askPreviewMore`，`approvaldialog_view.go` 在原因与元信息之间用 `ui.Dynamic` + `ScrollView`（最高 132 DIP）展示，`-` 行用 `fgDanger`。测试：`approvalpreview_test.go`（改动行提取、密钥打码、20 行截断、其他工具为空、真实审批流程点 Deny 后文件不变）。
2. **同模型瞬时失败重试（稳定）**：`internal/app/modelretry.go` 的 `sameModelRetryTransport` 在未配置 `retry_model`（或与主模型相同）时挂载；只处理请求体含 `model` 的请求；失败分类与退避复用 `retrymodel.go` 的 `retryableModelFailure` / `retryWait`；默认最多重试 2 次（共 3 次请求），上下文取消即停，等待期间记 `applog`。配置了不同的 `retry_model` 时仍走原 `retryModelTransport`，两者不叠加。测试：`modelretry_test.go`（5xx 恢复、重试耗尽保留最后一次响应、失败分类表、取消、端到端假模型 503 后成功）。
3. **输入框历史回溯（好用）**：`internal/app/inputhistory.go` 保存最近 20 条已发送文本（去首尾空白、忽略空文本、相邻重复不追加、超出丢弃最旧），浏览时保存当前草稿，`↑` 逐条回看、`↓` 前进、越过最新恢复草稿；`composerKey` 中浏览态优先归历史，非浏览态 `↑` 依次让位给 `/` 菜单与 `@` 菜单，`↓` 不启动历史；其他任意按键结束浏览。`send()` 记录文本（含命令与未知 `/`）。测试：`inputhistory_test.go`（步进与上限、真实发送两次后 Up/Down 与草稿恢复）。
4. **模型编辑器服务商预设与测试连接（好用）**：`internal/app/modelpresets.go` 提供 OpenAI、DeepSeek、Qwen、Kimi、GLM、SiliconFlow、OpenRouter 七个预设（点击填接口地址与接口类型，当前地址匹配时高亮）；"测试连接"按钮后台 `GET <base>/models`（带 `Authorization: Bearer`，编辑已有模型且密钥留空时用已存密钥，10 秒超时），成功报可用模型数，失败报 HTTP 状态与脱敏截断的错误信息，结果显示在按钮行。测试：`modelpresets_test.go`（预设合法且唯一、探针成功/401 脱敏/非法地址、真实设置页点击预设与测试连接）。
5. **批量删除确认与备份提示（安全，G-01）**：新增 `internal/policy/deletecount.go`：`DeleteTargets` 从 `rm`、`Remove-Item` 及其别名、`find -delete` 的命令文本读出删除目标（过滤 cmd 开关、去重）；`DeleteTargetFiles` 按工作区根解析目标、展开通配符并统计目录下已有文件数（上限 `BulkDeleteThreshold = 50`）；`BulkDeleteFiles` 汇总。`approval/caps.go` 的 `DecideCall` 在非 unsafe 模式下，若删除文件数达到阈值就返回 Ask 并在理由中说明数量与 `/undo` 兜底；`approvalpreview.go` 在预览首行对已有文件的 `edit_file` / `write_file` 注明「修改前会把当前文件存入文件历史，可用 /undo 恢复」，并对删除命令逐行列出目标与文件数（如 `- build （3 个文件）`）。测试：`deletecount_test.go`、`approval/bulkdelete_test.go`、`approvalpreview_test.go`（备份提示、删除目标预览、真实审批弹窗显示 `- build (2 files)` 且 Deny 后文件不变）。
6. **按聊天保留草稿（好用，G-02）**：`conversation` 增加 `draft` 字段；`openConversationNow` 切换前把当前输入框文本存回旧聊天、切换后把新聊天的草稿写回输入框并结束历史浏览；复用空白聊天时清空。测试：`draft_test.go`（两个聊天各自草稿切换后保留、复用空白聊天不残留草稿）。
7. **只读审查命令 `/review`（好用，G-03）**：新增 `internal/app/reviewcmd.go`：`/review [risk|tests|simplify] [focus]` 在主聊天空闲时打开（或复用）只读侧栏对话并发送审查提示（预设重点 + 额外关注 + 「不要改文件或运行命令」与按严重程度给出文件路径、行号、原因、修复建议的要求）；在侧栏中或主聊天运行中给出说明而不执行。`chat.go` 与 `slash.go` 注册命令与菜单项。测试：`reviewcmd_test.go`（预设提示、未知预设回落 risk、真实流程打开只读侧栏并把提示发给模型且主聊天记录不变）。
8. **本地会话回顾 `/recap`（好用，G-07）**：新增 `internal/app/recapcmd.go`：统计当前聊天的提问与回复数、首个与最近问题（单行、截到 90 字符）、本聊天改动的文件（来自文件历史，按会话过滤、去重、最多显示 8 个并提示剩余），全部本地生成，不调用模型；空聊天给出提示。`chat.go` 与 `slash.go` 注册命令与菜单项。测试：`recapcmd_test.go`（真实两轮对话后的回顾内容与请求计数不变、空聊天、长文本裁剪）。
9. **项目级忽略文件 `.yyignore`（好用，G-06）**：新增叶子包 `internal/yyignore`（只依赖标准库）：`File(root)` 在 `root/.yyignore` 为常规文件且不超过 `MaxBytes = 64 KiB` 时返回路径，`Load(root)` 读入解析，`Parse(text)` 支持 `.gitignore` 的可预测子集——空行与 `#` 注释跳过、尾部 `/` 仅匹配目录、首部或中间 `/` 锚定工作区根、不含 `/` 的段在任意深度按名称匹配、`*`/`?` 限于单段、`**` 整段匹配 0..n 段、`!` 取反且后出现的规则覆盖先出现的、畸形模式不匹配也不 panic。接入三处只读遍历：`internal/snapshot`（`files.go` 的 `listWorkspace`/`listCurrent` 遍历时跳过被忽略目录与文件，`changes.go` 的 `currentFiles` 与 `diffLists` 过滤回合差异与旧快照里已列出的被忽略路径，因此快照、差异与 `/undo` 都不再看见被忽略路径）；`internal/tools/search.go` 的 `rg` 追加 `--ignore-file <root>/.yyignore`（叠加在 rg 自身的 `.gitignore` 与隐藏文件规则之上）；`internal/app/atref.go` 的 `@` 文件列表在遍历时跳过被忽略项，并以 `.yyignore` 的 `ModTime:Size` 作为缓存戳，改动忽略文件后重新遍历。明确不改 `read_file` / `write_file` / `edit_file` / `bash`、审批、沙箱与红线：被忽略路径直接点名时仍可读写执行，`.yyignore` 不是安全边界。测试：`yyignore_test.go`（20 例模式表、边界与畸形模式、`Load` 读取 / 目录 / 超限）、`TestSnapshotHonorsYYIgnore`（快照列表与差异不含被忽略路径、撤销不触碰被忽略文件）、`TestSearchHonorsYYIgnore`、`TestAtFilesHonorYYIgnore`（含缓存戳失效）。
10. **超长粘贴折叠（好用，G-08）**：输入框粘贴超过 `pasteFoldChars = 1500` rune 的文本时不再整段填入输入框，而是折叠为输入框上方的胶囊「已粘贴长文本 · N 字 / Pasted text · N characters」（`images.go` 的 `attachment.text`、`isText()`、`pasteIntoComposer`、`foldPaste`、`textAttachmentPill`）；点胶囊在输入框中展开编辑（`expandPastedText`，并入现有草稿）或点 × 移除；发送时 `send.go` 的 `takeFolded()` 把折叠文本并入消息（草稿在前，空两行后接折叠文本），随轮次、transcript 与模型请求一起发出；带折叠文本的消息不做命令解析，以 `/` 开头的长粘贴按文本发送。短文本与图片粘贴行为不变。测试：`pastefold_test.go`（短粘贴进草稿、长粘贴折叠为胶囊并显示字数、展开与移除、真实两轮发送含 `Summarize this:` 加折叠文本与以 `/` 开头的长文本不被当作命令）。
11. **计划产物与内联 diff 批准（稳定，G-04）**：`/plan` 回合结束时（`chat.go` 的 `done()` 调 `attachPlan`）把回复正文写入聊天工作区 `.yy/plans/plan-<聊天ID>-<轮次>.md`（`.yy` 已在快照排除清单内，不进快照与 `/undo`，不需要新的全局存储），并给回合挂上 `planNote`（`plancard.go`）；回复下方的计划卡片（`artifacts.go` 的 `artifactCards` 订阅 `t.done` 显示）含标题、状态胶囊（待批准 / 已批准 / 已保留）、计划文件路径、内联改动预览与三个按钮：`Approve and run`（`approvePlan`：关闭规划模式并 `model.rebuild()` 切回完整工具、把其他待批准计划标为已保留、把计划文件路径发给模型开始执行）、`Keep planning`（`dismissPlan`：只把状态改为已保留，保持规划模式）与 `Open plan`（在右侧面板打开计划文件）。内联 diff 从回复里第一个 ```` ```diff ```` / ```` ```patch ```` 块解析（`planDiff`：`-` 为删除、`+` 为新增、`---`/`+++` 文件头与 `@` 块头按上下文显示、最多 12 行并提示剩余行数，单行截断），没有 diff 块时显示纯文本预览；`planInstructions`（`plancmd.go`）要求模型把拟改内容放进 ```` ```diff ```` 块便于在卡片上审阅。测试：`plancard_test.go`（diff 解析、真实 `/plan` 回合写计划文件并显示卡片、批准后关闭规划模式且模型收到计划路径并以完整工具执行写文件、保留计划保持规划模式）。
12. **写工具失败自我纠错（稳定，G-05）**：新增 `internal/app/writefix.go`。`write_file` 与 `edit_file` 的包装器（`agent_tools.go`）改走 `writeResult`：失败时用 `classifyWriteFailure` 归类——读集拒绝（`ErrUnreadOverwrite`）、文件不存在（`ErrEditFileMissing`）、目标是目录（`ErrEditTargetFolder`）、文件过大（`ErrEditTooLarge`）、沙箱越界（`sandbox.Denied`）、`~/.yy` 受保护（`sandbox.Protected`）、路径规则拒绝（`sandbox.RuleDenied`）与 `tools.EditFailure` 的四种编辑失败（`old_text` 为空 / 前后相同 / 找不到 / 多处匹配）——把确定性原因与唯一一条 `Next step: ...` 提示附在错误文本后回给模型；同一回合内同一工具、同一路径、同一失败类再次出现时（`runContext.writeFails` 计数）改为提示已同样失败 N 次、停止重试并向用户报告。`internal/tools/editfailure.go` 提供带类型的 `EditFailureKind` / `EditFailure` 与三个哨兵错误，`ApplyTextEdit` 四处返回 `&EditFailure{...}`（`Error()` 文本不变）。纠错只是给模型的提示文本：模型仍须发起一次新的、经过审批/沙箱/读集的新调用，不自动重试、不绕过任何检查。测试：`writefix_test.go`（失败分类表、真实一轮里读集拒绝后模型按提示先读再写成功、同轮重复失败第二次改为停止重试提示、沙箱拒绝给出越界提示且不执行写入）。
13. **运行中切换模型（好用，G-09）**：`sidebar.go` 的 `useModel` / `useModelID` 在 `a.busy` 为真且有当前聊天时不立即切换，而是经 `modelswitch.go` 的 `queueModelSwitch` 把模型记在 `conversation.pendingModel` 上并弹出提示「模型：<名称> — 当前任务结束后切换」；`chat.go` 的 `done()` 在最后一个运行结束后调 `applyPendingModels`（主线程）统一应用排队的切换（按条目 ID 走 `switchToModelID`，新模型名走 `switchToModel`）。当前流式回合与它已绑定的审批凭证保持旧模型，不重建进行中的回合。测试：`modelswitch_test.go`（运行中 `/model` 与 `useModelID` 排队且当前请求仍用旧模型、回合结束后切到新模型；排队时切换为同一模型或未知条目被拒）。
14. **语音实时转写（好用，G-10）**：`voice.go` 录音期间在后台每 `voiceLiveEvery`（默认 1.2 秒，测试可缩短）调 `liveVoice`：把当前录音缓冲的最后 30 秒（`voiceLiveWindow`）交给 `transcribeVoice`，结果经 `showLiveVoice` 实时写入输入框（保留录音开始时的草稿前缀 `joinDraft(base, text)`，用户编辑草稿或最终结果落地后停止写入）；停止录音时 `stopVoiceRecording` 先 `waitLive()` 等实时循环退出，再用最终转写替换实时文本（`finishVoice`），失败与空文本走原有提示。自定义转写端点在确认前（`voicePendingConfirm`）实时循环不发送任何音频；实时失败只写 `applog` 不打扰用户。测试：`voicelive_test.go`（录音中草稿实时更新、停止后最终结果替换且不重复；未确认的自定义端点录音期间零请求）。
15. **回收站式删除拦截（安全，限制 6 的后续）**：新增 `internal/app/trash.go`。`runBash` 在 `PreBash` hooks 通过之后、真正执行 shell 之前调 `trashMoveCommand(ws.Root, dir, in.Command)`：只有当命令是「纯删除命令 + 纯字面路径」时才接管——命令文本含 `|`、`&`、`;`、`<`、`>`、`$`、反引号、换行、通配符、`~`、`%` 等即不接管；程序名限 `rm` / `del` / `erase` / `rd` / `rmdir` / `Remove-Item` / `ri`，选项只接受已知删除开关（`--` 结束选项，`-Path` / `-LiteralPath` 取路径）；任一目标不存在、越出工作区、是 `.yy` 自身或工作区根则整体不接管、原样交回 shell。接管时把目标按相对路径移入 `<工作区>/.yy/trash/<YYYYMMDD-HHMMSS[-N]>/` 并写 `manifest.json`，外层目录包含的嵌套目标先去重；任一 `rename` 失败则逆序全部移回并报「nothing was deleted」；成功时工具结果说明移入数量、条目 ID、可用 `/trash restore <id>` 恢复，并照常触发 `PostBash` hook。`/trash [list|restore <id|latest>|empty]`（`trashCommand`）：列出条目与恢复/清空提示；恢复前检查忙（运行中拒绝）、越界与目标冲突（任一目标已存在则整体不恢复），成功后删除条目；`empty` 清空 `.yy/trash`。审批、沙箱、红线与批量删除确认仍先在 `approval.Guard` 对原命令执行，回收站只改变执行面，不构成隔离边界；`.yy/trash` 在 `.yy` 下，不进快照与 `/undo`。测试：`trash_test.go`（命令解析正反例、越界/`.yy`/根/缺失/含缺失项整体不接管、嵌套去重与内容保留、真实两轮删除→`/trash list`→恢复→清空）。

以上各项均带变异探针（改坏即红后还原）：去掉 `audit.MaskSecrets` → 脱敏测试红；`modelRetryAttempts = 0` → 恢复测试红；首次 `↑` 起点改为 0 → 历史测试红；去掉 `Authorization` 头 → 探针测试红；移除 snapshot 的 `.yyignore` 过滤 → `TestSnapshotHonorsYYIgnore` 红；去掉 `--ignore-file` → `TestSearchHonorsYYIgnore` 红；移除 atref 的过滤 → `TestAtFilesHonorYYIgnore` 红；破坏 `yyignore` 锚定逻辑 → 模式表测试红；`pasteFoldChars * 1000` → 折叠测试红；`takeFolded` 恒返回空 → 发送测试红；移除 `send.go` 的折叠守卫 → 以 `/` 开头的长文本被当作命令的测试红。

G-04、G-05、G-09、G-10 与回收站同样各带变异探针（改坏即红后还原）：注释 `done()` 里的 `attachPlan` → 计划文件与卡片测试红；删去 `approvePlan` 里关闭规划模式的一行 → 批准后规划模式仍开着的测试红；去掉 `writeResult` 的 `Next step:` 追加 → 分类与端到端纠错测试红；`queueModelSwitch` 改为直接 `switchToModel` → 运行中切换仍用旧模型的测试红；实时循环不调 `showLiveVoice` → 录音中草稿不更新测试红；去掉实时循环对未确认端点的跳过 → 未确认端点零请求测试红；禁用 `trashMoveCommand` 调用 → 删除仍由 shell 直接执行的测试红；去掉 `.yy` 排除 → `rm -rf .yy` 被接管的测试红；去掉 `pruneNested` → 嵌套目标移入失败测试红。

## 6. 真收益优先级（其余项，按收益/成本排序）

G-01（删除保护与备份提示）、G-02（按聊天草稿）、G-03（`/review`）、G-07（`/recap`）、G-06（项目级忽略文件）、G-08（超长粘贴折叠）、G-04（计划产物 + 内联 diff 批准）、G-05（写工具失败的自我纠错）、G-09（模型中途切换）、G-10（语音转写）与回收站式删除拦截均已落地（见 §5 第 1–15 条），本清单无剩余项。仍存在的差距见 §4「仍存在的差距」列与 §7 不做清单。

## 7. 不做清单与理由

- **云端 7×24 托管与云端沙箱**（QwenWork / WorkBuddy）：与 yy 的本地优先、单二进制、用户自持密钥的定位冲突；会引入账号、云端存储与合规面。
- **内置 IDE / SPEC 工作流**（Trae）：yy 的定位是桌面 Agent + 右侧面板，不重做编辑器。
- **自动审批分类器模型 / `auto_review`**（Claude Code / Codex）：每次审批多一次模型调用，且把安全判断交给模型；与 yy"审批即人、红线硬拒"的安全模型冲突。
- **Swarm 式并行写任务与看板**（Antigravity）：并行写同一工作区会放大冲突与审批噪声；yy 保留只读 `fanout` 与工作树隔离作为替代。
- **遥测 / OpenTelemetry 默认上报**：yy 无遥测；如需可观测性应做成显式开启的本地日志。
- **`/swarm`、`/goal`、`/btw` 等纯命令别名**：`/side`、`/grill-me`、`/plan`、`/schedule` 已覆盖同类场景，不新增同义命令。

## 8. 未验证与限制

1. 六家产品的能力点来自公开资料，未装机逐项实测；交互细节（如 WorkBuddy 删除阈值的具体行为）以官方说明为准，可能随版本变化。
2. 同模型重试只覆盖请求级瞬时失败（传输错误 / 5xx / 非配额 429），不覆盖模型返回 200 但内容为空或截断——后者由截断守卫与空回复重试处理。
3. 审批预览只解析 `edit_file` 与 `write_file` 的改动行，以及删除命令的目标路径；`bash` 的其它改动（重定向、脚本写入）仍以命令文本与影响说明呈现；预览中的行号与上下文不显示，超长单行被截断。
4. 输入历史为会话级内存状态，不跨重启持久化；含敏感文本的命令也会进入历史（与主流产品一致，未做排除）。
5. 模型连接测试只请求 `/models` 端点，部分兼容服务可能不实现该端点而返回 404（此时提示 HTTP 状态，不判定为失败阻断保存）。
6. 批量删除确认只统计命令字面目标（含通配符展开与目录递归）下的已有文件；目标含 shell 变量、命令替换或由管道动态生成时计数为 0，仍按原有规则（红线、危险命令、审批模式）处理。回收站只接管「纯删除命令 + 纯字面工作区路径」（`rm` / `del` / `erase` / `rd` / `rmdir` / `Remove-Item` / `ri`，只接受已知删除开关）：命令含管道、重定向、分隔符、通配符、变量、命令替换、`~` 等，或任一目标不存在、越出工作区、是 `.yy` 自身或工作区根时整体不接管、原样交 shell，`find -delete` 也不接管；回收站属于执行面增强，不构成隔离边界（审批、沙箱、红线与批量删除确认仍先对原命令判定）；`.yy/trash` 在 `.yy` 下不进快照与 `/undo`，恢复/清空在运行中拒绝，任一恢复目标已存在则整体不恢复，`/trash empty` 后不可恢复；`manifest.json` 写失败只记日志不回滚已完成的移动。
7. `/review` 复用只读侧栏对话，审查范围是当前聊天简报与工作区只读工具能读到的内容，不是对全仓库的静态分析；`/recap` 只统计本地轮次与文件历史，不生成语义摘要。
8. `.yyignore` 只作用于只读遍历（快照、回合差异与撤销、`rg`、`@` 列表），不改变安全边界：被忽略的路径直接点名时 `read_file` / `write_file` / `edit_file` / `bash` 仍可读写执行，审批、沙箱与红线不变；`rg` 的 `--ignore-file` 叠加在它自身的 `.gitignore` 与隐藏文件规则之上（`rg --no-ignore` 等仍可用）；模式为 `.gitignore` 的子集（不支持字符组取反、花括号展开等细节），畸形模式不匹配，超过 64 KiB 的 `.yyignore` 整份忽略；`.yyignore` 本身也会进入快照（除非被规则匹配）。
9. 超长粘贴折叠阈值为 1500 字符（rune），折叠后的文本不在输入框中显示，只能展开编辑或移除；折叠文本随消息发出前不参与命令解析；短文本与图片粘贴行为不变；折叠胶囊与图片、文件附件共用附件区。
10. G-04 计划文件写在聊天工作区 `.yy/plans/`（不进快照与 `/undo`，不跨聊天共享）；只有 `/plan` 回合会写计划文件，卡片只解析回复中第一个 ```` ```diff ```` / ```` ```patch ```` 块并最多显示 12 行；运行中有任务时点「批准并执行」会被拒绝（等回合结束后再点），批准会关闭规划模式并把其他待批准计划标为已保留。G-05 只覆盖 `write_file` / `edit_file` 的可修正失败，不自动重试也不绕过审批、沙箱与读集，同一失败类在同一回合内只给一次 `Next step:`；磁盘错误、工作区不可用等无法靠改参数解决的失败原样返回。G-09 的切换只在最后一个运行结束后生效，当前流式回合与其绑定的审批凭证保持旧模型；排队期间同一聊天的待切换模型只保留最后一个。G-10 的实时转写每隔约 1.2 秒把最近 30 秒音频发给已确认的转写端点（自定义端点未确认前不发送），实时失败静默只记日志，用户编辑草稿后不再实时写入，停止录音后的最终结果替换实时文本；实时转写会增加转写端点的调用次数。

## 9. 下一步

1. G-01 至 G-10 与回收站式删除拦截已全部完成（见 §5 第 1–15 条），本差距检查的清单已清空。
2. 仍存在的差距（§4「仍存在的差距」列）按收益排序留待后续立项：后台自动审查（与"审批即人"的纪律冲突，需先评审）、按工具调用恢复的断点续跑、更严的网络默认与托管策略文件、Swarm 式并行写任务与 OpenTelemetry（后者在 §7 不做清单）。
3. 回收站暂不接管复杂删除（管道、重定向、通配符、变量、命令替换、`find -delete`）；如要扩展需先按 [`product-discipline.md`](product-discipline.md) 审计，并保持审批、沙箱与红线先于回收站执行。
