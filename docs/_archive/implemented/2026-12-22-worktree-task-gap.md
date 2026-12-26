# WorkBuddy Worktree Task 对照 yy：差距与验收项

- 日期：2026-12-22
- 对照对象：WorkBuddy 官方文档《Git 集成和并行开发》（`https://www.workbuddy.cn/docs/workbuddy/From-Beginner-to-Expert-Guide/Function-Description/Worktree-Task`，抓取于 2026-12-22）
- yy 基线：`b810250`（2026-12-22）
- 证据等级：本文每条判定标注来源——**代码**（file:line 可查）、**实测**（本次执行过的命令或测试）、**文档**（WorkBuddy 侧，只能引用其官方描述，未经实测）。
- 实现状态（2026-12-22 追加）：G4 已实现（`TestCreateWorktreeRollsBackOnFailure`）；G3 已实现（`TestAutoWorktreeBranch`、`TestWorktreeBases`）；G1 已实现（`TestWorktreeBadgeShowsBranchAndCopies`、`TestWorktreeBadgeFallbacks`）；G2 已实现（`TestWorktreeCleanupSkipsRiskyAndUnknownAge`、`TestWorktreeCleanupConfirmList`、`TestWorktreeCountHint`）；G5 按建议不做。入口并入 composer 底部左侧 Local / 工作树菜单（`TestWorktreeMenuCreatesOnFirstSend`、`TestWorktreeMenuNeedsGitProject`），合并与丢弃在 Diff 面板工作树来源（`TestWorktreeMergeBackToBase`、`TestWorktreeMergeConflictAborts`、`TestWorktreeMergeNeedsLock`、`TestWorktreeDiscardConfirm`）。下文 §0 为评估时的历史结论，未删改。

## 0. 结论

1. WorkBuddy 这份文档把能力劈成两半：**A 改主工作区的 HEAD（分支显示与切换）**、**B 不改主工作区、另开目录（Worktree Task）**。yy 走的是 B 路线，且已经完成 B 的主要骨架。
2. yy 在 B 的一半里有 4 项比 WorkBuddy 更严格：三态未合并风险检查、`meta.json` HMAC 签名 + 目录归属校验、机器级 worktree 清单（含无主目录）、同目录并发写由 `workspacelock` 直接拒绝。这些不需要向 WorkBuddy 靠。
3. yy 真正缺的是 5 项：**G1 分支不可见**、**G2 无批量清理**、**G3 分支名手填**、**G4 创建失败不回滚**、**G5 无分支切换（A 整半）**。按"先量再改"的顺序应为 G4 → G3 → G1 → G2，G5 建议不做。

## 1. WorkBuddy 定义了什么

| 半边 | 要点 | 本质 |
|---|---|---|
| A 分支显示与切换 | 建任务时显示当前分支；可切本地/远程分支并搜索；有未提交改动时三选一（Commit 为默认 / Stash / Discard 二次确认）；切换失败整体回滚；选远程分支自动建同名本地跟踪分支，本地同名则要求改名；任务内状态栏实时显示分支 | 改主工作区 HEAD |
| B Worktree Task | 建任务时开关（默认关）+ Base Branch 选择器（默认本地主分支、可搜索、可 fetch）；独立目录；自动分支 `workbuddy/{base}-{8hex}`；失败回滚 worktree 与分支；base 创建后锁定；源工作区未提交改动不影响；fork 类型图标；分支 Badge 只读、hover 详情、点击复制；批量清理（3/7/14/30/60 天 / 全部，跳过未提交、未推送、状态未知）；单仓库满 25 个时提示清理 | 不改主工作区，另开目录 |

文档自述的 V1 限制：云端与 WorkBuddy Code 不支持、非 Git 项目与跨多仓库不支持、不能从已有 Worktree Task fork、任务内不能切分支。

## 2. yy 现状逐条对照

| # | WorkBuddy 要点 | yy 现状 | 判定 | 证据（代码） |
|---|---|---|---|---|
| 1 | 独立 worktree 目录 | `%USERPROFILE%\.yy\worktrees\<session id>`，按聊天 id 命名，天然不撞名 | ✅ | `internal/app/worktree.go:25-31` |
| 2 | 基于指定基线创建 | `/worktree <branch> [base]`，base 可为分支/标签/提交，先 `rev-parse --verify` 校验 | ✅ | `worktree.go:198-207, 298-307` |
| 3 | 源工作区未提交改动不影响 | 从 baseRef 的 commit 建，天然不含未提交改动 | ✅ | `worktree.go:262` |
| 4 | 非 Git 项目不提供 | 无项目/非仓库时明确报错且不做任何改动 | ✅ | `worktree.go:232-239` |
| 5 | base 创建后锁定 | 存入 `meta.json`（`worktree_base`），换基线需先 `off` | ✅ | `internal/transcript/store.go:65-67` |
| 6 | 未合并/未提交保护 | 三态计数，`-1` 表示 git 无法判断、按风险处理 | ✅ 强于对照 | `internal/app/worktreestate.go:34-47` |
| 7 | 只读分支 Badge | 无。`worktreeBranch` 只出现在后端，UI 零引用 | ❌ G1 | worktree 入口是 `explorer.go:32` 工具栏图标 + `/worktree` 命令，`view.go:835` 只是对话框挂载，无 badge |
| 8 | 当前分支显示 | 无 | ❌ G1 | 同 #7 |
| 9 | 批量清理（按天 / 全部） | 无。worktree 系列文件里对 `days`/`cleanup`/`25` 零命中 | ❌ G2 | `rg` 无命中（实测） |
| 10 | 满 25 个提示 | 无 | ❌ G2 | 同上 |
| 11 | 自动分支命名 `前缀/base-hash` | 无，用户手填分支名 | ❌ G3 | `worktree.go:203` |
| 12 | 创建失败自动回滚 | 部分。实测 `git worktree add` 失败时目录与 worktree 登记不留，但会留下新建分支（Windows 超长路径时）；yy 失败后不清理残留分支 | ❌ G4 | `worktree.go:262-268` 直接 return；实测见 §6 |
| 13 | Base 选择器（下拉 + 搜索 + fetch） | 仅文本框参数，无下拉、无 fetch | ⚠️ 部分（B 半入口，不属 G5） | `worktreedialog.go:165` |
| 14 | 分支切换 + 未提交三选一 | 完全无（yy 没有 checkout 能力） | ❌ G5 | 全仓无 `checkout`/`switch` 调用（实测） |
| 15 | fork 类型图标 | 无 | ✅ 可接受 | — |
| 16 | 机器级清单 | `/worktree list` 列出全部，含未关联到聊天的目录 | ✅ 强于对照 | `worktreestate.go:148-182` |

yy 独有、对照文档里没有的两项：`meta.json` 的 HMAC 签名（`internal/transcript/store.go:73-76` 的 `Sig` 字段）与 worktree 目录归属校验（`worktree.go:46-78`），以及 `workspacelock`——同一目录第二个聊天直接拒绝并提示改用 `/worktree`（`internal/workspacelock/workspacelock.go:1-7`、`internal/app/workspacelock.go:56-60`）。

## 3. 五个差距与验收项

验收项写成"可执行、可判定"，每条都能落成一个测试或一条命令。

### G4 创建失败不回滚（最先做）

- 现象：`git worktree add` 失败后直接返回错误，不清理残留（`worktree.go:256-268`）。**实测勘误（2026-12-22）**：失败时目录与 `git worktree list` 登记不留，但**新建分支会留下**（Windows 路径超过 260 字符时复现：`refs/heads/<branch>` 仍存在，再次用同一分支名创建会撞「分支已存在」）；预置同名分支时 `-b` 直接失败、无任何残留。
- 验收：
  1. 可复现失败（超长路径 / 不可写 / 注入 `runGit` 失败）后，断言 `os.Stat(dir)` 为 `IsNotExist`；
  2. 断言 `git rev-parse --verify refs/heads/<branch>` 返回非零（新建的分支已回滚删除）——主断言；
  3. 断言 `git worktree list` 中不含该路径；
  4. 断言紧接着用同一分支名重试**成功**（幂等）；
  5. 预置同名分支时创建失败，既有分支仍在、目录不存在、`worktree list` 不含，错误可见；
  6. 单测名 `TestCreateWorktreeRollsBackOnFailure`，失败路径不删除"本次未创建"的既有分支（创建前记录 `worktreeBranchExists`，回滚仅在 `!existed` 时删分支）。
- 落点：`createWorktree` 内创建前记录分支是否存在，失败时按需 `git branch -D` + `git worktree remove --force`（若登记）+ 只删本次新建的空目录；复用 `worktreeBranchExists`（`worktreestate.go:108-110`）。

### G3 分支名手填

- 现象：必须自己想名字；WorkBuddy 用 `workbuddy/{base}-{8hex}` 把"任务自动生成"与"人手动建"区分开。
- 验收：
  1. 新增 `/worktree new [base]`（`branch` 为空时自动命名），返回分支名匹配 `^yy/[a-z0-9._-]+-[0-9a-f]{8}$`；
  2. base 含 `/` 或大写时被规范化（`origin/main` → `origin-main`），不得产出非法 ref；
  3. 同一 base 连续两次创建，分支名不重复；
  4. 保留手填路径 `/worktree <branch> [base]` 不变（回归测试已有用例必须继续通过）；
  5. 生成的名字通过 `validWorktreeBranch`（`worktree.go:101-115`）。
- 落点：`createWorktree` 入口 + 新函数 `autoWorktreeBranch(base string) string`；随机源用 `crypto/rand`。

### G1 分支不可见

- 现象：并行时不知道当前聊天在哪个目录、哪条分支；`worktreeBranch` 在 UI 层零引用。
- 验收：
  1. 有 worktree 的聊天，头部显示其分支名；无 worktree 的显示项目当前分支（`git rev-parse --abbrev-ref HEAD`）；非 git 项目显示空且不报错；
  2. hover 显示 worktree 路径与基线；点击复制分支名；
  3. 每回合最多触发一次 git 查询（缓存），开关 worktree 后立即刷新；
  4. git 失败时显示"未知"而不是崩溃或空字符串歧义。
- 落点：新文件 `internal/app/worktreebadge.go`；`ui.ButtonBase().Tooltip(...)` 已有用法（`internal/app/artifacts.go:203`）。

### G2 无批量清理

- 现象：删聊天时会自动清理干净且无风险的 worktree（有未合并提交或未提交改动时保留，`conversations.go:393-408`），`/worktree off` 可删当前聊天的 worktree；但没有按天 / 全部批量清理，也没有满 25 个提示，残留的 worktree 只能手工 `git worktree list` 清理。
- 验收：
  1. 给定三个 worktree（干净且 7 天前、有未提交改动、`created_at` 为零值），选"7 天"清理，断言只删第一个；
  2. 第二个被跳过并给出原因（未提交 N 项）；第三个被跳过（创建时间未知，不得当作 0 天前）；
  3. `unmerged`/`dirty` 为 `-1`（git 失败）一律跳过；
  4. 清理前列出待删清单并可取消；
  5. 达到阈值的第 26 个创建时**提示**而非硬拒（磁盘归用户管）。
- 落点：新文件 `internal/app/worktreecleanup.go`，`worktreeCandidates(days int, all bool)`；年龄取 `store.Meta.CreatedAt`（`internal/transcript/store.go:71`，已存在，无需加字段）；删除复用 `removeWorktree`。

### G5 分支切换（建议不做）

- 现象：yy 没有 checkout，A 整半缺失。
- 勘误（2026-12-22）：建任务处的分支选择器选的是 **base**（属于 B 半入口，对应上表 #13 的 Base 选择器缺口），不是切主工作区 HEAD；G5 仍指 A 半的 checkout / switch，建议不做。
- 不建议做的三条理由：① 单用户桌面，`git switch` 只差一个终端窗口；② 切换要改主工作区 HEAD，必须持有 `workspacelock`，而该锁作用域是"一轮运行"，需要新的锁语义；③ Discard 要 `reset --hard` + `clean -fd`，属破坏性动作，内部命令没有审批位，只能靠对话框二次确认。
- 若确实要做，最小验收：
  1. 只做 A1/A2/A5（显示 + 从远程分支建 worktree，base 参数已支持，只缺下拉）；
  2. 任何 checkout 前必须 `Acquire` 工作区锁，拿不到就拒绝并提示"另一个聊天正在运行"；
  3. 三态必须逐个可测：Commit（`git commit` 后切）/ Stash（`git stash push -u` 后切，可 pop 回来）/ Discard（二次确认文案含"无法恢复"）；
  4. 失败整体回滚：记录原分支 + stash ref，失败时切回并 pop，断言 `git status --porcelain` 与操作前一致。

## 4. 不必照搬

| WorkBuddy 项 | 判断 | 理由 |
|---|---|---|
| 云端 / 多租户 worktree | 不做 | yy 单机 |
| 跨多仓库任务 | 不做 | worktree 绑定单个 `p.path`，扩展成本高于收益 |
| 从 worktree fork 新任务 | 不做 | `off` 后重建语义够用 |
| 25 个硬上限 | 只提示不硬拒 | 磁盘归用户 |
| fork 类型图标 | 可选 | 可用文字标记替代 |

## 5. 与 yy 既有机制的交互

| 机制 | 交互点 | 证据 |
|---|---|---|
| 并发写 | 同目录第二个聊天被拒，提示开 worktree；desktop 端已落地 | `workspacelock.go:1-7`、`app/workspacelock.go:56-60` |
| 元数据可信 | worktree 路径来自 `meta.json`，重启时用 `validWorktreeDir` 校验归属，不符则丢弃并记日志 | `worktree.go:46-78` |
| 删聊天 | 有未合并提交/未提交改动时保留 worktree，只记日志不阻塞删除 | `conversations.go:393-408` |
| 侧栏对话 | `/side` 只读，不能创建 worktree | `worktree.go:223-225` |
| 快照与 undo | 文件、快照、`/undo` 都跟随 `chatRoot` | `worktree.go:372-382` |

## 6. 未验证

1. `store.Meta.CreatedAt` 对老聊天是否一定有值（字段为 `omitempty`，旧 meta 可能为零值）——G2 必须把零值归入"未知，跳过"，但零值在实际数据里的占比未统计。
2. 侧栏/会话头是否已有可挂 Badge 的容器——只确认 `view.go` 没有 worktree 引用，未逐行读布局。
3. ~~`git worktree add` 部分失败时是否真的会留下目录——只读了 yy 的错误分支，没有伪造失败实测。~~ 已实测（2026-12-22）：目录与 worktree 登记不留，留下的是新建分支（Windows 超长路径）；预置同名分支时无残留。
4. 从远程分支 `origin/main` 建 worktree 时 git 是否自动设 upstream——未实测。
5. WorkBuddy 侧行为全部来自其文档描述，**没有装客户端实测**。

## 7. 下一步

1. 只做 G4 + G3：`createWorktree` 一个函数内改完，配 `TestCreateWorktreeRollsBackOnFailure` 与自动命名用例。
2. 做 G1 + G2：badge 与批量清理，这是对照文档里唯一"缺得明显"的部分。
3. 做 G5 里的最小子集（只读显示 + 远程分支建 worktree），跳过 checkout。
4. 什么都不改，先把本文的验收项转成 issue 清单。