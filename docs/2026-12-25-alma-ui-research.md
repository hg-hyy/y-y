# alma UI 设计调研：yy 可以借鉴什么（Git 面板 / 审批弹窗 / ask-user 弹窗 及更多）

- 日期：2026-12-25
- 调研对象：`D:\github\alma`（HEAD `ffd0e5582` = 0.4.3041）桌面 UI：`desktop-native/internal/app/`（生产 1,335 个 `.go` / 355,588 行，测试 1,292 个 `.go` / 182,206 行；其中 `ux*.go` **100 个文件 / 15,173 行**）
- yy 基线：`HEAD 031e4a7`（`internal/app` 生产 232 个 `.go`；facts：生产 477 文件 / 91,701 行、测试 357 / 76,544、50 工具、1,570 Test）；工作树有并行会话未提交改动，本报告只读核对
- 证据等级：**代码审读**（file:line；Alma 文件头注释多标注原 React 组件名/来源 PR/用户反馈）、**实测**（本机文件/行数统计、yy grep）、**文档**（注释里引用的设计说明）
- 说明：**未运行** alma 或 yy 的桌面窗口，视觉/动效/手感全部来自源码；「yy 没有」以 grep 无实现为准，可能以其他命名存在（见 §6）。

## §0 结论（先看表）

| # | 问题 | 结论 | 证据等级 |
|---|---|---|---|
| 1 | alma UI 的本质 | 逐文件把 Electron React UI 1:1 移植成 Go+MyGo（文件头写 `GitPanel.tsx` / `ChatMessageCard` / `CommandPalette.tsx`），再叠加大量 **T3Code 交互借鉴**（`ux*.go` 100 个文件，注释多为 `after T3Code's …`）与 Discord/X 用户反馈修复。它是一份**已产品化的交互清单**，可直接当 yy 的 UI backlog | 代码审读 + 实测 |
| 2 | **Git 面板**（yy 最大空白） | alma 右侧 dock 有 `Commit` 与 `Changes` 两个 tab：分支选择/创建/checkout + ahead/behind + fetch/pull/push；Commit 消息框带 **AI 生成消息**魔杖；Staged / Changes / Conflicts 三段可折叠、三态全选、逐文件 stage/unstage/discard；Stash 弹出/推入；History 列表 + commit 详情（消息/stat/逐文件 diff）；GitHub PR 区（Create PR / Commit & Push / Push / **Fix CI 自动下载失败日志并把路径写进提示词** / Update / Merge）+ 合并后对话框 + 冲突解决面板；另有 `ux62` **改动构成悬停**（+N −N 拆成 代码/测试/mock/生成/文档）与 `ux54` 从 PR URL/#42 checkout。yy 只有**只读** git diff（unstaged/staged/HEAD/branch/worktree-vs-base）+ 文件版本时间线 + minimap + undo，**没有任何写 git 的 UI** | 代码审读（`artifacts_git*.go` 9 文件 / 3,207 行；yy `gitdiff.go`、`diffsource.go`） |
| 3 | **审批弹窗** | 范式不同：alma 是**内联卡片**（在等待的工具调用下方；无对应 part 时在对话底部 pin 一列；不是模态），有「谁要做什么 + 已等待秒数 + 为什么问（模型/规则/没查成） + 风险 pill（High risk · May modify files） + 命令滚动框 + Deny With Reason + Deny / Allow in This Chat / Allow（danger 实心红）」；决策后卡片收成一行回执（`✓ Approved · 12s ago` / `⊘ Denied · 理由`）；后台线程审批触发**带 Allow/Deny 的系统通知**；打字中出现的审批被挂起 1.5 s 防误触；等待中发消息会先拒绝等待调用再送入。yy 是 470px **居中模态**：影响 3 行 + 原因 + 脱敏 diff 预览 + 三模式就地切换 + 风险说明 + 授权单选（仅本次 / 本会话 / 始终）+ 签名规则 + 12 类红线（112 条用例）。**yy 的授权与安全模型更强，alma 的叙述/回执/不打断/可操作通知更强** | 代码审读（`messages_pending.go:236-736, 1573-1600`；`ux30_redirect.go`、`ux31_approval_notify.go`；yy `approvaldialog*.go`、`approval.go`、`platform/notify.go`） |
| 4 | **ask-user 弹窗** | alma 是**贴在输入框上方的卡片**（宽与 composer 一致，非模态）：`Alma · header` + 进度 `1/3` + X 取消；选项在左侧细线 rail 上，每项 = 数字 chip（空 composer 按 1–9 选）+ 标签 + `(Recommended)` 徽章（解析多语言后缀）+ 可选 info/preview + 描述（换行合并、2 行截断、hover 全文）；`Other… tell Alma what to do` 自填行（Enter 推进；secret 题用密码单行框）；选项区限高 `min(窗口-430, 36%)`；底部 `Later`（折成一行保留草稿）/ Previous / Next·Submit（带 ↵ 提示）；请求消失时**已输入答案回到 composer**；回答后工具调用处渲染**全宽总结卡**（选中项深描边 + 绿勾/Dismissed，多题可翻页）。yy 是 460px 模态：可折叠成细条、步骤导航、复选选项、自填框、Skip/Next/Send answer；**选项 schema 只有 `[]string`**（无描述、无单/多选标记、无推荐标记），回答后只在步骤下注一行文字，无总结卡/无 Later/无数字键 | 代码审读（`messages_pending.go:738-1303, 1421-1505`；`ux1_keys.go`、`ux_qreturn.go`；yy `askuserdialog.go`、`askuser.go`、`internal/tools/inputs.go:48-63`） |
| 5 | 其他高分可借 | ① 命令行面板（93 个注册项 + 文件 + 会话/内容搜索 + 最近查询）；② 项目内容搜索 ⌘⇧F（大小写/整词/正则、按文件分组、跳行）；③ 变更摘要增强（回复后文件清单 + 改动构成分类 + 流式 Edit 内联 diff 20 行/360px）；④ 侧栏收件箱化（Working 折叠、未读、Snooze、Archive、悬停卡、工作区分组）；⑤ 旁聊（右栏 tab + 选中文字引用胶囊）；⑥ Composer（提示暂存、队列拖拽、目标/循环、悬停卡互斥）；⑦ 项目脚本按钮；⑧ Worktree/PR checkout；⑨ 分屏会话（P2） | 代码审读（§3） |
| 6 | 不应照搬 | ① `Run every tool without asking from now on`（**全局**自动放行，`messages_pending.go:1587-1591`）与 `Trust this project – stop asking for its tools`（`1583-1586`）——比 yy 现模型宽松，应明确拒绝；yy `unsafe` 仅会话级已足够；② 为 parity 背下的 1,335 文件单包与逐像素 React 移植注释；③ 100 个 `ux*` 快捷键全量照抄（大量 Cmd 专用、macOS 语义）；④ herdr 专属 UI（per-pane 权限盾牌、swarm/lead/legion 面板）在有对应能力前无载体 | 代码审读 |

## §1 alma 桌面 UI 地图（`desktop-native/internal/app`，实测）

| 区域 | 生产文件 | 总行数 | 代表文件（特征） |
|---|---:|---:|---|
| 聊天消息 / 活动段 / 工具卡 / 编辑 diff | 60 | 21,207 | `messages_pending.go`（审批 + AskUser，1,627 行）、`messages_row.go`、`messages_activity.go`、`messages_tool.go`、`messages_tool_task.go`、`w5_changes.go`、`w6_diff.go` |
| 输入框 | 26 | 10,182 | `composer.go`、`composer_state.go`、`composer_slash.go`、`composer_refs.go`、`composer_queue.go`、`composer_stash.go`、`composer_goal.go`、`composer_cards.go`、`composer_model.go`、`hdc_composer.go` |
| 侧栏（含收件箱/Snooze/Archive/悬停卡） | 23 | 10,536 | `hds_sidebar.go`（96 KB）、`sidebar.go`、`sidebar_gtd.go`、`sidebar_project.go`、`ux_inbox.go`、`ux28_snooze.go`、`ux38_archive.go`、`ux29_hovercard.go`、`ux72_spaces.go` |
| 命令面板 / 查找 / 搜索 | 17 | 5,030 | `palette.go` + `palette_gen.go`（93 个 id）、`palette_files.go`、`palette_agents.go`、`ux18_search.go`（项目搜索）、`ux12_find.go`（会话内查找）、`settings_search.go` |
| Git（Commit/Changes tab） | 9 | 3,207 | `artifacts_git.go`、`artifacts_git_sections.go`、`artifacts_git_branch.go`、`artifacts_git_pr.go`、`artifacts_git_detail.go`、`artifacts_git_ui.go`、`artifacts_diff.go`、`w5_changes.go`、`w6_diff.go`、`ux62_change_kinds.go` |
| Artifacts dock / 预览 | 48 | 19,634 | `artifacts_dock.go`（pin/close/compact/fold）、`ap_preview.go`、`ap_preview_office.go`（Excel/Zip/PPTX）、`qw_pa_editor.go`、`qw_pa_runner.go`（Prompt Apps） |
| 设置 | 127 | 44,916 | 各 `settings_*.go`、`settings_search.go` |
| herdr 侧栏/聊天 | 109 | 37,346 | `hds_*.go`、`hdc_*.go`（herdr 的 agent 面板、权限盾牌、Swarm） |
| Lead/Legion/Board/Team | 26 | 15,626 | `lead_ui.go`、`bd_page.go`、`hdc_swarm.go`、`lg_page.go` |
| 布局 / 分屏 | 36 | 18,565 | `chatview_split.go`（嵌套行列分屏 + 拖拽停靠 + 每 pane 完整会话） |
| 全部 `ux*.go` | 100 | 15,173 | 交互打磨/可访问性/快捷键/防误触，大量注释 `after T3Code's …` |

## §2 三个点名面的深挖

### 2.1 Git 面板（Commit tab + Changes tab）

| 要素 | alma 实现（证据） | yy 现状（证据） | 可借建议 |
|---|---|---|---|
| 分支行 | 分支选择器：本地/远端分组、checkout、新建、删除；ahead/behind；fetch / pull / push（`artifacts_git_branch.go:1-2`，`artGBranchRow` / `artGBranchPicker`） | 无分支 UI；只有 diff 来源选择里的 branch 只读对比（`diffsource.go:1-3`） | **P1**：先只读 ahead/behind + 分支列表；写操作（checkout/pull/push/fetch）逐个加审批 |
| 提交框 | 消息输入 + **AI 魔杖生成 commit message** + Commit 按钮 + 快捷键 kbd 提示（`artifacts_git_sections.go:19-20, 73, 116`） | 无 | **P1**：`git commit` 只在用户点按钮时执行；AI 生成消息走已有模型调用并随审批弹出 |
| 暂存区 | Staged / Changes / Conflicts 三段，可折叠；段头**三态全选**（全选=全部 unstage，空=全部 stage，部分=补齐）；文件行 = 复选框 + 状态字母 + 文件名 + 目录（点击开 diff）+ tracked 未暂存的 discard 按钮（`artifacts_git_sections.go:184-187, 249-252, 288-290`） | 无 stage/unstage/discard；`gitdiff.go` 明确 `runGitReadOnly` 只允许 diff/rev-parse 等只读命令（`gitdiff.go:8-11`） | **P1**：不要放宽 `runGitReadOnly`；新增独立白名单执行器（参数列表、无 shell、`--no-optional-locks`、审批、审计）；discard 需 diff 预览 + 二次确认 |
| Stash | 列表（hover 出现 pop/drop）+ `+` 推入（可选消息）（`artifacts_git_sections.go:439-440, 496-497`） | 无 | P2 或与 Changes 同批 |
| 历史 | commit 列表：短 hash、消息、作者、相对时间（`artifacts_git_sections.go:611-612`）；`GitCommitDetail`：完整消息 + stat 列表 + 逐文件 diff（`artifacts_git_detail.go:1-4`） | 无 UI；`diffview.go` 可对 HEAD/branch 做只读 diff，但无提交列表 | **P0**：纯只读，先做（`git log` / `git show` 走 `runGitReadOnly`） |
| GitHub PR | `GitHubStatusWarning`（gh 未装→打开安装页；未登录→显示 `gh auth login`）；`GitPRSection`：Create PR / Commit & Push / Push / **Fix CI**（把失败日志下载到文件，把路径写进提示词发给 chat，`artifacts_git_pr.go:25-29`）/ Update / Merge；`PostMergeDialog`；`ConflictResolutionPanel`（`artifacts_git_pr.go:1-4`） | 无 | **P1**：先只读展示 `gh pr view` 状态与 checks；动作按钮按 alma 模式**把结构化任务发进对话**（走 yy 既有审批/审计），不要 UI 直连 merge |
| Changes tab | 线程的 AI 文件写入/编辑列表（5 s 轮询 `/api/threads/:id/file-writes`，可展开内容或 unified diff；`artifacts_diff.go:1-5`） | 已有 Changes 面板 + 逐文件版本时间线 + 任意两版对比 + minimap + undo 上一轮（`diffview.go:1-5`、`difflist.go:1-3`） | **保留 yy 现有**；alma 的增强点并入 §3 |
| 改动构成 | 悬停 `+N −N` 拆成 代码 / 测试 / mock（mocks/fixtures/snapshots/testdata）/ 生成（锁文件/生成目录/`*.pb.go` 等）/ 文档，按路径分类（`ux62_change_kinds.go:1-7, 20-60`） | 无分类；`turnchanges.go` / `difflist.go` 只有增删总数 | **P0**：纯前端/路径正则，无写操作风险 |
| 回复后变更清单 | 整行显示文件全名 + 目录 + 行数，逐文件 diff 一键（`w5_changes.go:1-8`）；回复底部 `+N −M`、点开逐文件计数（折叠），文件可在编辑器打开到第一个改动行（`hdc_changed.go:1-5`） | `turnchanges.go:1-4` 已有「文件数 + 总增删 + 逐文件名 + 打开 Changes 页」 | 补：目录、逐文件计数、点击直达该文件 diff |
| PR checkout | `ux54`：粘贴 PR URL / checkout 命令 / `#42` → 显示 PR 信息 → Worktree 或 Local 新开聊天（`ux54_pr_checkout.go:1-10`） | `worktreedialog.go` 可创建/删除/列出 worktree（未合并/未提交保护），无 PR 接入 | P2 |
| 只读护栏经验 | Git 视图 5 s 轮询 status、文件变更立即刷新（`artifacts_git.go:13-14, 157-166`）；`settings_git.go:10-20` 生成消息语言可独立于 UI 语言、`Powered by Alma` 水印可关、`leadFixCI` 开关 | yy `gitdiff.go` 的只读护栏更严格（`--no-ext-diff`、`--no-textconv`、ref 校验、60 s、8 MiB），应保留为写操作之外的第二层防线 | 借状态刷新节奏与设置项拆分，不借把 PR 动作直接做完 |

**判断**：Git 面板是「alma 独有、yy 完全空白」且用户价值最高的一块；按 `只读历史/构成 → stage+commit → branch/stash/PR` 三段推进，第一阶段不改任何写路径，最安全。

### 2.2 审批弹窗：alma 内联卡片 vs yy 模态

| 维度 | alma（证据） | yy（证据） | 判断 / 可借 |
|---|---|---|---|
| 呈现位置 | 内联在等待的工具调用下（`messages_pending.go:236-245`）；无对应工具 part 的请求在对话底部 pin 一列卡（`702-736`）；不是模态，对话仍可读 | 居中模态 470px（`approvaldialog_view.go:25-177`），遮罩阻挡交互；单次只允许一个审批（`approvaldialog.go:124-127`） | 保留 yy 模态做拦截面；**P2** 可评估低风险调用改非模态卡片 |
| 标题与主语 | 30px 图标块（高危红）+ `Alma wants to` + 动作短语（`Run a command` / `Run a script` / `Use <tool>`，`411-426`）+ 已等待时长（秒级跳动，`298-320`） | `yy 的审批` 标记 + `允许这次工具调用？` + 影响三行（`approvaldialog_view.go:32-51`，`describeImpact 282-314`）+ meta 行（工具 · 模式） | 可借：**已等待时长** tick；动作短语映射比通用问句更易读 |
| 为什么问 | `why.reason` 来自三态：`basis=model`（模型描述）/ `basis=rule`（命令类可删改文件、改仓库、装软件）/ 其他（没模型或检查失败，所以先问）（`626-660`） | `call.Reason` 单行显示（`view:48-50`）；无「依据来源」概念 | **P0**：把「问题依据」结构化显示（模型判断 / 规则命中 / 无法判断） |
| 风险 | 窄 pill：`• High risk`（红点+红字+浅红底）+ 余下 `May modify files`（`442-452, 542-550`） | 风险提示两行文案（`riskNotice 183-193`，高/中风险不同） | **P0**：改窄 pill + 单行补充，节省垂直空间且更醒目 |
| 详情 | 命令/正文 mono 框，MaxHeight 117，可选中（`506-511`） | 影响行（MaxLines 3）+ diff 预览（脱敏、最多 8 行、`… 另有 N 行未显示`，`approvalpreview.go`） | yy 的 diff 预览更强；可借 mono 框高度/滚动上限经验 |
| 拒绝 | 左侧 `Deny With Reason` 一键展开输入框，`Submit Deny Reason` 以 `deny_with_reason` 回传，理由进回执与模型（`552-591, 264-294`） | 只有 `Deny`（`approval.AnswerDeny`），回给模型的是固定文案 `ReasonDenied`（`internal/approval/approval.go:110-121`） | **P0**：加「带理由拒绝」：`AnswerDenyWithReason` + 理由进回执和下一轮模型上下文 |
| 允许 | `Deny`（outline，hover 变红）/ `Allow in This Chat`（文案点明授权范围：thread 级，`669-678`）/ `Allow`（主按钮；`danger` 类型为实心 destructive，`680-700`） | 授权单选三档：仅本次 / 本会话记住（中风险默认勾选）/ 始终允许（写签名规则文件）；主按钮文案随选择变化（`approvaldialog_view.go:138-175`，`approvaldialog.go:318-376`） | **yy 更强，保留**；只借「danger 实心红」与「文案写明授权范围」 |
| 决策后 | 卡片立刻收成一行回执：`✓ Approved · 12s ago` / `⊘ Denied · 理由`（等 45 ms hitstop 后乐观收卡，失败 15 s 超时回滚重显卡片，`255-284, 322-406`） | 弹窗关闭后只留审批日志/审计记录；对话里没有回执行 | **P0**：在工具调用下渲染决策回执行（含时间、授权范围、理由） |
| 跨端 | 另一窗口/手机/通道已决通过 WS `resolved` 帧到达即把卡片变成决策行（`w6_approvals.go:1-12`） | 远程回合桌面与手机竞速，先答者胜（`approvaldialog.go:53-108`），但桌面侧弹窗关闭后无回执行 | 借「已决即回执行」的即时视觉 |
| 后台线程 | 审批出现在非当前线程 → 系统通知卡片带 **Allow / Deny** 按钮，点击可不开线程直接裁决；只处理 `show` 帧，当前聚焦线程不重复通知（`ux31_approval_notify.go:1-16`） | 仅发通知不可操作：`Notice` 无动作字段，`ShowNotification` 只挂 `OnClick`（`internal/platform/notify.go:11-46`） | **P0/P1**：桌面通知加 Allow/Deny（Windows toast 动作按钮可行性未验证）；通知去重已有 `ID` 机制可复用 |
| 防误触 | 正在输入时出现的审批被挂起，直到停顿 1.5 s / 离开输入框 / 发送；等待审批时发消息会先把等待中的调用 decline 再送入消息（`ux30_redirect.go:1-14, 50-51, 75-86`） | 模态弹窗拦截键盘；需检查弹窗打开时 Enter 是否会直接触发默认按钮（未实测） | **P1**：检查并加「弹窗刚出现时忽略 Enter/Esc 200–500 ms」或输入静默门 |
| 其他授权入口 | 卡片下小链接：`Trust this project – stop asking for its tools` 与 `Run every tool without asking from now on`（`messages_pending.go:1573-1600`，`trust_project.go:1-12`）；herdr 每 pane 权限盾牌 `ask / auto / bypass`（`hds_perm.go:1-12`） | 未信任目录仅限制读 AGENTS.md/skills/memory（`trust.go`）；审批每次必问；`unsafe` 仅会话级不可落盘 | **不借**：全局免问与「信任项目即跳过审批」削弱 yy 现模型 |
| 并发/队列 | 多条 pending 各自成卡；`msgQ` / `reasonOpen` / `responding` 按请求隔离 | 第二个调用直接拒绝（`approvaldialog.go:124-127`） | 保持 yy 串行（避免误批）；可显示「还有 N 个等待」 |

### 2.3 ask-user 弹窗：alma 贴输入框卡片 vs yy 模态

| 维度 | alma（证据） | yy（证据） | 判断 / 可借 |
|---|---|---|---|
| 位置与宽度 | 贴在 composer 上方（`messages_pending.go:804-822`），宽度与输入框一致（`938-941` 注释：468 宽曾让输入框右半空着） | 460px 居中模态，可折叠成细条（`askuserdialog.go:186-235`） | **P2** 可评估卡片化；yy 折叠条已缓解遮挡 |
| 头部 | 图标 + `Alma · header` + 进度 `n/total` + 右上 X（取消，`943-968`） | `yy 的提问` + 折叠按钮 + 多题 `‹ n / m ›`（`198-235, 324-334`） | 接近；可借 `header` 副标题展示 |
| 题干 / 错误 | 15px semibold；提交失败红字显示（`971-974`） | 15px semibold（`241-243`）；错误未显式展示（失败保留输入，`askuser.go`） | 可借失败文案就地显示 |
| 选项形态 | 左侧 rail 竖线 + tick 接每项（`1049-1066`）；数字 chip（空 composer 按 1–9，`1085-1100`）；多选选中显示对勾 | 选项按钮带复选框，**所有题都按多选处理**（`244-293`；`userAskToggle`） | **P0**：schema 加 `multiSelect`（默认 false）；仅多选时显示复选框，单选时用圆点/radio |
| 推荐 / 描述 / 预览 | `(Recommended)/(推荐)` 等多语言后缀解析为徽章（不进答案，`1072-1080`）；描述换行合并为 ` · `、2 行截断、hover 全文（`1102-1124`）；可选 info 图标 tooltip `Preview`（`1155-1172`） | schema 只有 `[]string`（`internal/tools/inputs.go:48-63`），无描述/推荐/预览 | **P0**：选项升级为对象 `{label, description?, preview?, recommended?}`，兼容旧字符串；在 UI 渲染徽章 + 描述 |
| 自定义答案 | `Other… tell Alma what to do` 行，编号=选项数+1；Enter 提交并前进、Shift+Enter 换行（不误触提交）；`IsSecret` 题用密码单行框（`1183-1229`） | 独立输入框 + `Enter` 走 `userAskPrimary`（`297-301`）；无 secret 处理 | **P1**：加 secret 单行框；Enter 与换行规则对齐 |
| 多题与 Later | 一次一题，`1/3` 进度；`Later` 把卡折成一行标题条（保留草稿，再点展开，`1233-1255`）；`Previous` / `Next·Submit` 带 ↵ 提示，未答或未全答禁用（`1002-1033`） | 多题步骤导航 + 折叠条（保留答案）+ Skip / Next / Send answer（全空禁用）（`186-320`） | yy 已接近；把「折叠」语义说清为 Later，并允许先看别的 |
| 滚动 | 选项区 `MaxHeight = max(132, min(窗口-430, 窗口*0.36))`，窗口小也不把按钮顶出屏（`1041-1047`） | 模态高度固定，无显式选项滚动上限（未实测长选项） | **P1**：给选项区加限高滚动 |
| 提问中 / 已答 | 未答时工具调用处显示等待卡（脉冲点 + `Waiting for your answer…`）；答后显示**全宽总结卡**：题干 + 选项列表（选中深描边）+ 绿勾 / `Dismissed` + 多题翻页（`1421-1505`） | 只在询问步骤下注一行结果文字（`askuser.go:113-122, 335-351`，`noteAskChoice`） | **P0**：在聊天流渲染「问答卡」（问题 + 选中/自填 + Dismissed），可在历史回看 |
| 键盘 | 空 composer 数字键选选项、Enter 下一题/提交；带输入静默保护（`ux1_keys.go:1-8`） | 无数字快捷键；Enter 提交（`297-301`） | P1（注意与 `↑` 历史回溯、`/` `@` 菜单冲突） |
| 草稿不丢 | 问题消失（turn 停止/过期/未答被撤）时，已输入的自定义答案回到该会话 composer（`ux_qreturn.go:1-10`） | 取消/超时直接清空草稿（`userAskAnswer` 设 nil，`askuserdialog.go:18-28`） | **P0**：请求消失或超时时把已填内容写回 composer 草稿 |
| 外部 agent | herdr 里 Claude Code / agy 的 AskUserQuestion 用同一套卡与结果卡展示（`hdc_ask.go:1-6`） | 无（yy 只有自带 agent） | 无载体，不借 |

## §3 其他值得借鉴的 UI（按价值排序）

| 优先 | 面 | alma 做法（证据） | yy 现状（证据） | 可借点 |
|---|---|---|---|---|
| **P0** | 工具内联 diff | Edit/Write 在聊天流里直接显示带行号、语法高亮的 diff：从工具 `start_line` 编号，最多 20 行 / 360px 滚动，流式增长时**跟随末尾除非用户上滚**；设置 `ui.showEditDiffPreview` 关掉则显示 `+N −M lines` 摘要（`w6_diff.go:1-12, 29-31, 332-365`） | 聊天里只有步骤行与行数（`stepview.go:1-4`），diff 要到右栏 Changes 看；审批弹窗有 8 行预览（`approvalpreview.go`） | 在 `stepview.go` 的 Edit/Write 行下内联可折叠 diff，复用 `diffview` 的解析与着色；跟随末尾逻辑照抄 |
| **P0** | 改动构成分类 | 悬停 `+N −N` 显示多少行是代码 / 测试 / mock / 生成 / 文档，按常见命名约定分类（锁文件 21 种、`*.pb.go`、`__mocks__`、`testdata`、`*.spec.ts` 等）（`ux62_change_kinds.go:1-7, 20-60`） | `turnchanges.go` / `difflist.go` 只有总增删 | 在 yy 的变更摘要和 Changes 列表加分类 popover；纯展示，零安全面 |
| **P0** | 会话内查找 | ⌘F 在会话顶部显示查找条：统计/高亮全部命中（当前更亮、切换时 pop 一次）、Enter/Shift+Enter 步进滚动、再按 ⌘F 带着当前词进入全局搜索（`ux12_find.go:20-26`） | `chatfind.go:1-4` 已有会话内查找（Ctrl+F、逐条跳转） | 已具备；可补「全局搜索词联动」与命中高亮风格 |
| **P1** | 命令面板 | ⌘F 命令面板：`palette_gen.go` 93 个条目（导航/设置项开关/动作）+ 当前项目文件组（`palette_files.go:16-18`）+ 会话组（输入停顿后按聊天内容搜，`palette_agents.go:1-10`）+ 最近查询（`palette.go:207-240`）+ 空面板最近会话（`ux6_palrecent.go:1-12`）+ 模糊匹配排序（`ux26_rank.go`、`ux27_palrank.go`） | 无命令面板（grep 无实现；只有 `settingsindex.go` 设置搜索与 `slash.go` 命令菜单） | yy 可直接复用 `slash`/`atref`/`settingsindex` 的数据源，先做「命令 + 设置跳转 + 最近会话 + 当前项目文件」四组 |
| **P1** | 项目内容搜索 | ⌘⇧F 打开工作区内容搜索对话框：Match case / Whole word / Regex 开关，按文件分组，Enter/点击在面板打开文件并定位行；仓库内用 git 已跟踪且未忽略文件（`ux18_search.go:20-27`） | 无 UI（仅 agent 的 `rg` 工具与 `chatfind`） | 复用 yy `rg` 工具的调用与结果模型；对用户直接可见，适合开发者 |
| **P1** | 设置搜索定位 | 搜索框输入后单条设置替换分组列表，结果显示「设置标题 / 所属区块」，选中后**打开区块并滚动到卡片，卡片脉冲**(`settings_search.go:13-17`) | `settingsindex.go:1-4` 已有双语索引并打开页面 | 补「滚动到卡片 + 高亮脉冲」即可 |
| **P1** | 侧栏收件箱化 | 时间排序侧栏顶部折出 `Working` 组（后台运行线程进去，需用户时离开：结束/等待审批或回答/失败；刚停的线程保持折叠防闪烁；`ux_inbox.go:1-12`）；Snooze（1h/3h/今晚/明天/下周，toast 带 Undo；`ux28_snooze.go:1-14`）；Archive（菜单/面板/Unarchive；`ux38_archive.go:1-10`）；失败红点（`ux26_failbadge.go:1-5`）；悬停卡（`ux29_hovercard.go:1-4`）；工作区分组（`ux72_spaces.go:1-10`）；GTD 模式（`sidebar_gtd.go:1-3`） | `sidebar.go`（PROJECTS/CHATS、折叠、过滤、拖宽）；无未读/归档/Snooze/Working 组 | 先做「Working 折叠组 + 失败红点 + 未读 + 归档」小闭环；Snooze/工作区/GTD 后置 |
| **P1** | 项目脚本按钮 | 标题旁 ▶ 菜单列出项目声明脚本：`package.json` scripts（按 lockfile 选包管理器）、Makefile targets、cargo、go；一键在 dock Terminal 的独立命名会话运行，再点重启而非堆终端（`ux35_actions.go:1-12`） | `terminal.go` 有本机终端与 SSH 标签（README） | 读取声明文件生成菜单；运行走现有终端（不是 agent 工具，不占审批） |
| **P1** | 输入框打磨 | 提示暂存（⌘S 收入全局列表，空框再按取回/开列表，跨重启；`composer_stash.go:1-6`）；排队消息可拖拽排序 + 可预览图片（`composer_queue.go`、`ux25_queuepics.go:1-3`）；悬停卡菜单栏任意时刻只开一张、不叠影（`composer_cards.go:10-22`）；模型名模糊搜索（`ux26_modelq.go`）；上传中可发送/失败保留/撤销移除（`ux24_upload.go`、`ux_attretry.go`、`ux27_attundo.go`）；每会话草稿跨重启（`ux2_drafts.go:1-2`）；空输入 Enter 续跑失败回合（`ux64_enter_continue.go:1-2`）；输入即聚焦（`ux13_typefocus.go:1-2`）；目标/循环按钮（`composer_goal.go:1-8`） | `composerbar.go`、`composerkeys.go`、`composerresize.go`、`inputhistory.go`（↑↓ 历史）、`queue.go`（排队消息列在输入框上方）、`composer` 草稿 | 优先：暂存、悬停卡互斥、模型模糊搜索、空输入续跑 |
| **P1** | 回复后变更清单 | 见 §2.1：文件名+目录+计数，逐文件点开 diff（`w5_changes.go:1-8`） | `turnchanges.go:1-4` 已有基础版 | 补目录、逐文件计数、点击直达 |
| **P1** | 子代理 / 任务卡 | `Task` 工具卡：工作点阵动画、已耗时、`Resume as New Run`、运行中状态轮询；回复下显示 `N background agents running`（`tk_task.go:1-3`、`messages_tool_task.go:1-3`）；活动段 `N tools used` 折叠成时间线 rail（`messages_activity.go:1-4`） | `stepview.go` 有轨迹行；`research`/`fanout` 无专卡 | 给 yy 的 `research` / `fanout` 做专用卡（耗时/取消/重跑） |
| **P1** | 用量上限横幅 | 429 不再只显示 Generation error：横幅 `Usage limit reached · Resets at 3:40 PM`，可开「恢复后自动续跑」（`ux33_usage_limit.go:1-5`） | `retrymodel.go`/`resilience.go` 有重试；UI 是否专显未核对 | 在 yy 错误条上区分限流并显示重置时间 |
| **P2** | 旁聊 Side chat | 右栏 `Side chat` tab：不打断主对话；主对话**选中文字 →「Ask in side chat」** 变成输入框上方引用胶囊；首问前不创建后端线程（`ux34_side_chat.go:1-12`） | `side.go:1-5` 已有 `/side` 隐藏只读会话（独立 transcript、不进列表、重启删除） | 把 `/side` 升级为右栏 tab + 选区引用 |
| **P2** | 分屏会话 | 行列嵌套分屏可拖分隔、拖拽停靠；每个 pane 是完整会话（独立 thread state，同 entry-fence + fetch 路径）（`chatview_split.go:1-12`） | 无（grep `SplitHost` 仅命中 `splitPanelWidth` 的右栏宽度） | 大改，等有需求再做 |
| **P2** | Worktree / PR | 工作区 Worktree 对话框（新建/基线分支/列表）（`hds_worktree.go:1-8`）；PR URL/#42 检出到新 worktree 或本地（`ux54_pr_checkout.go:1-10`） | `worktreedialog.go:1-5` 已有建/删/列 worktree + 未合并/未提交保护 | 补 PR 检出与基线选择即可 |
| **P2** | 文档预览 | CSV/TSV 当表格预览（自动识别分隔符，列宽可拖）；Excel 表、Zip 树、PPTX 幻灯片预览（`ux23_csv.go:1-4`、`ux24_xlcols.go`、`ap_preview_office.go:1-2`） | `artifactpreview.go` / `doceditor.go`（代码/文本/图片/产物，无 Office 专预览） | 按需：CSV/TSV 表格预览性价比最高 |
| **P2** | Prompt Apps | 模板 + 输入字段，每 app 独立运行窗口，填占位符执行并流式回显（`qw_pa_editor.go`、`qw_pa_runner.go`） | `slash.go` 自定义命令（静态文本）；无表单式模板 | 给常用自定义命令加参数表单 |
| **P2** | 通知/防误触细节 | 终端仍运行程序时关闭先提示占用者（`ux60_term_close.go:1-5`）；`Cmd+Q` 按住或按两次才退出（`ux14_quithold.go:1-5`）；自动归档/自动 settle 空闲会话（`ux_autoarchive.go`、`ux25_autosettle.go`） | `terminal.go` / `tray.go` / `globalshortcuts.go` 无对应保护（未实测） | 终端关闭确认适合 yy（Windows 同样有效） |
| **P2** | 多智能体面板 | Lead 条/面板（`lead_ui.go:1-2`）、Swarm Overview/Board/Members/Graph（`hdc_swarm.go:1-4`）、Legion/Board 页面 | 无对应能力（`orchestrator` 无 UI） | 等 yy 有多 agent 能力再做 |

## §4 建议推进顺序（映射到 yy 文件与风险）

| 批次 | 内容 | 落点（yy） | 风险/门禁 |
|---|---|---|---|
| **P0-a** | 审批：决策回执行、风险 pill + 依据来源、带理由拒绝、通知可操作（Allow/Deny） | `internal/app/approvaldialog_view.go`、`approvaldialog.go`、`approvallog.go`、`internal/approval/approval.go`（加 `AnswerDenyWithReason`）、`internal/platform/notify.go`（动作按钮） | 改 `approval` 公共接口要同步 agent 循环/远程协议/审计；通知动作在 Windows 的可行性先做小探针；`archtest` 预算与 facts |
| **P0-b** | ask-user：schema 加 `description/multiSelect/recommended/preview`（兼容旧 `[]string`）、Recommended 徽章、描述展示、请求消失草稿回填、问答总结卡 | `internal/tools/inputs.go`、`internal/app/askuser.go`、`askuserdialog.go`、`stepview.go`（渲染总结卡） | JSON schema 变更影响模型提示与 golden；选项保持 `[]string` 兼容；加测试 |
| **P0-c** | 变更摘要：目录+逐文件计数、改动构成悬停分类、Edit/Write 内联 diff（折叠、20 行/360px、跟随末尾、可关） | `internal/app/turnchanges.go`、`difflist.go`、`stepview.go`、`diffview.go`、新增 `changekinds.go` | 纯展示；注意长会话性能（按需计算分类、不要每帧正则） |
| **P1-a** | Git 面板第一阶段（**只读**）：History 列表 + commit 详情（消息/stat/逐文件）、ahead/behind、PR 状态与 checks | 新 `gitlog.go` / `gitpanel*.go`，复用 `gitdiff.go` 的 `runGitReadOnly` | 不改写路径；`runGitReadOnly` 白名单只扩 `log/show/status` 等只读子命令 |
| **P1-b** | Git 面板第二阶段（**写**）：branch checkout/create、stage/unstage/discard（带 diff 与确认）、commit 框（含模型生成消息）、stash；全部走新白名单执行器 + 审批 | 同上 + `internal/approval` 注册新调用类型 | 每个写动作明确审批能力位、不可记住、审计落盘；discard/checkout 前检查脏工作区；与 `workspace lock` 协同 |
| **P1-c** | 命令面板 ⌘F（命令 + 设置跳转 + 最近会话 + 当前项目文件 + 最近查询）；项目搜索 ⌘⇧F | 新 `palette.go`/`projectsearch.go`，复用 `slash.go`、`settingsindex.go`、`atref.go`、`rg` 结果模型 | 键盘冲突：yy 现有 Ctrl+F 是会话内查找、Ctrl+Shift+F 是 /search（需重新分配或复用） |
| **P1-d** | 侧栏收件箱最小版：Working 折叠组、未读/失败红点、归档；设置搜索定位脉冲；项目脚本按钮 | `sidebar.go`、`sidebarfilter.go`、`settingsindex.go`、`terminal.go`、`view_header.go` | 状态来源（会话是否在跑/失败）需从现有 `runstatus.go`/`tasks.go` 取 |
| **P2** | 旁聊右栏 tab、分屏、Prompt Apps、PR checkout、CSV 预览、终端关闭确认、多智能体面板 | — | 各自独立评估 |

## §5 不借 / 反模式

- **全局自动放行**：alma 审批卡下 `Run every tool without asking from now on` 写 `security.autoApproveToolRequests`（`messages_pending.go:1587-1591`）；`Trust this project – stop asking for its tools`（`1583-1586`）让整个项目跳过审批。yy 的 `unsafe` 仅会话级不可落盘 + 12 类红线（112 条用例） + 签名规则更强，**不要引入**。
- **把「始终允许」扩成项目级免审批**：yy 的 trust 目前只影响读 `AGENTS.md`/项目 skills/记忆；不要与审批豁免混为一体。
- **逐像素 parity 的维护方式**：1,335 个生产文件挤在单包、多数注释在描述 Electron 像素差异；yy 按功能拆文件即可。
- **100 个 `ux*` 全量照搬**：大量 macOS `Cmd` 语义与 yy 现有快捷键（Ctrl+F、Ctrl+Shift+F、↑↓ 历史）冲突，按 Windows 习惯筛选。
- **herdr / herdr 侧栏 / swarm / lead 面板**：依赖 yy 尚无的 herdr 多 agent 能力，先不做壳。

## §6 未验证项

1. **未运行** alma 与 yy 的桌面窗口：所有视觉、动效、焦点/键盘行为均来自代码审读；yy 的模态在弹窗打开瞬间对 Enter/Esc 的实际处理未实测。
2. 「yy 没有」以文件名/函数名/关键字 grep 为准：命令面板、分屏会话、项目内容搜索、Snooze/归档/未读、通知动作按钮；可能以其他命名存在但未发现。
3. 未核对 Windows 系统通知是否支持自定义动作按钮（alma 的通知卡在 macOS 用 `NSUserNotification` 风格能力，yy `platform/notify.go` 走 mygo 通知，仅 `OnClick`）——P0-a 的「通知可操作」需先探针。
4. 未核对 yy 的 `ask_user` 选项长文本/多题实际渲染（是否溢出、是否滚动）；未核对新增 `description/multiSelect` 字段对模型提示预算与 golden 的影响。
5. alma 的 `ux*.go` 只读了头注释与关键文件；未逐个核查其测试覆盖与在真实 0.4.3041 上是否全部启用（部分受设置开关控制）。
6. 未估算人日（仅按风险排批次）；未查 `ALIGNMENT-BACKLOG.md` 中对应的视觉 diff 百分比。
7. Git 面板写操作（stage/commit/branch/stash）对 yy「同目录 `workspacelock`、审批不可记住、规则签名」的具体冲突面未逐条核对，P1-b 前需先出安全设计。

## §7 下一步（编号选一个，可连续做）

1. 出「审批弹窗增强」设计方案与改动清单（决策回执行、风险 pill + 依据来源、带理由拒绝、通知 Allow/Deny 探针），先不动代码。
2. 出「ask-user 升级」设计方案（选项对象化 schema、`multiSelect`、Recommended/描述、Later、总结卡、草稿回填），核对提示预算与 golden 影响。
3. 出「变更摘要与内联 diff」方案（改动构成分类、目录+计数、Edit/Write 折叠 diff、跟随末尾）。
4. 出「Git 面板第一阶段（只读）」设计方案：History/commit 详情/ahead-behind/PR 状态，复用 `runGitReadOnly`。
5. 出「命令面板 + 项目搜索」设计方案（快捷键冲突解决、数据源复用、性能上限）。
