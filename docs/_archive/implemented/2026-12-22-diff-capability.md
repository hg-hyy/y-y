# yy diff 能力评估

- 日期：2026-12-22
- yy 基线：`b810250`
- 证据等级：**代码**（file:line）、**实测**（本次执行的测试）、**推算**（由代码常量推导，未构造用例）。
- 实现状态（2026-12-22 追加）：D1 已实现（只读 git 数据源与来源选择器：`TestDiffGitSource`、`TestDiffGitSourceNonRepo`、`TestDiffGitSourceUnborn`、`TestWorktreeDiffAgainstBase`、`TestParseUnifiedDiff`、`TestGitDiffRefValidation`、`TestGitDiffIgnoresExternalDiff`、`TestGitDiffOutputLimit`）；D2 已实现（`TestDiffStats`）；D3 已实现（阈值统一为快照上限：`TestDiffLimitMatchesSnapshot`）；D4 已实现（`TestParseUnifiedDiff` 重命名用例）；D6 已实现（文件版本时间线与任意两版对比、hunk 级撤销：`TestDiffFileTimelineGroupsEdits`、`TestDiffFileTimelineCompareAnyTwo`、`TestDiffHunkRevertWritesFile`、`TestDiffHunkRevertRefused`、`TestDiffHunkRevertIsUndoable`、`TestDiffHunkRevertWriteFails`）；D5、D7、D8 仍按评估搁置。下文 §0 为评估时的历史结论，未删改。

## 0. 结论

1. yy 有一套自研 diff 面板，口径是**「这次对话里 agent 改了什么」×「逐文件 × 逐回合」**，不是 git diff。
2. 对"看这一轮改了哪几行"这类问题，能力完整：统一/分栏、词级内联高亮、按文件名判语法、能看见 shell/SSH/MCP 改的文件、可撤销上一轮，10 个面板测试全部通过（实测）。
3. 对"仓库现状 / staged / 分支差异 / commit 历史"完全没有数据源，只能 `bash git diff`；另有 7 项粒度与边界缺陷（详见 §4）。

## 1. 能力清单

| 能力 | 实现 | 证据 |
|---|---|---|
| `/diff` 命令 | 列出当前聊天的文件改动，选中最新一条并打开面板 | `internal/app/commands.go:169-205`、`internal/app/chat.go:181` |
| Changes 面板标签 | 与 web/files/term/preview 并列（`TabDiff`） | `internal/app/panel.go:53`、`internal/platform/window.go:139` |
| 统一 / 分栏切换 | `diffUnifiedLayout` / `diffSplitLayout` | `internal/app/diffview.go:27-31, 333-349` |
| 语法高亮 | `editor.LanguageFor(filepath.Base(path))` | `diffview.go:467-470` |
| 词级内联高亮 | 未设 `Inline`，取 mygo 默认 `DiffInlineWordAlt`（iota 零值） | mygo `ui/editor/diffview.go:249-260` + `yy diffview.go:461-466` |
| 两个数据源 | ① 文件历史（read/write/edit 的副本）② 回合快照（能看见 bash / SSH / MCP 改的文件） | `diffview.go:107-146`、`internal/snapshot/changes.go:1-5, 34-90` |
| 逐次改动配对 | old = 本次改动前副本；new = 下一次改动前副本，最新一条取当前文件 | `diffview.go:171-223` |
| 撤销上一轮 | 面板按钮 + `/undo`，撤销后条目显示"已撤销" | `diffview.go:350`、`internal/app/sessions.go:308+` |
| 大小 / 二进制兜底 | >1 MiB 提示太大；含 NUL 字节判二进制；CRLF 归一为 LF | `diffview.go:35, 38, 41, 273-305` |
| 忽略目录 | `.git`/`.yy`/`.ssh`/`node_modules`/`.hg`/`.svn` 不参与比对 | `internal/snapshot/snapshot.go:41-48` |

## 2. 实测

```
go test ./internal/app -run "TestDiffPanel|TestDiffTab" -v -count=1
  10 个用例全部 PASS，包耗时 21.8 s
go test ./internal/snapshot -run "TestChanges" -count=1
  ok  1.5 s
```

覆盖场景：新建、编辑、重复编辑、撤销按钮、`/undo` 后面板跟随、空状态、shell 命令造成改动、二进制文件、无改动回合、标签配置名。

## 3. 为什么是"逐轮"而不是"对 HEAD"

`loadDiffChanges` 把两个来源合并后按 `(turn, path)` 去重（`diffview.go:107-146`）：

- 文件历史来源：每条记录保存改动**前**的副本，改动**后**的文本取"同一文件下一条更新的记录"，最新一条取磁盘现状（`diffview.go:201-219`）；
- 快照来源：每轮快照与前一轮快照（最新轮则与当前工作区）比较（`snapshot/changes.go:58-88`）。

因此一个文件被改 N 次，就有 N 条记录，链条连续但**没有"相对初始状态"的合成 diff**，也没有跨轮汇总。这是设计选择，不是缺陷遗漏——但对"这个 PR 整体改了什么"这类问题不适用。

## 4. 短板

| # | 短板 | 后果 | 证据 |
|---|---|---|---|
| D1 | **没有 git 数据源**：全仓对 `"diff"` 的引用里没有 `git diff`，工具表里也没有 diff 工具 | 打开已有未提交改动的仓库，面板为空；看不到 staged/unstaged、分支差异、commit 之间 | `rg '"diff"' internal` 无 git 命中；工具表见 `internal/toolsurface/groups.go:51,78,93` |
| D2 | **无整轮汇总，无 +/− 统计** | 一轮改多个文件要逐个点开；面板不显示增删行数 | `diffRow` 只有文件名/动作/轮次（`diffview.go:388-417`） |
| D3 | **1 MiB 与 2 MiB 不自洽** | 快照肯收 2 MiB 单文件，面板 1 MiB 就拒绝渲染 → 1–2 MiB 的文件"有记录、看不了" | `diffMaxText = 1<<20`（`diffview.go:35`）vs `MaxFileBytes = 2<<20`（`snapshot.go:27`） |
| D4 | **不识别重命名** | 改名显示为 Deleted + Created 两条，看不出是同一文件 | `snapshot/changes.go:100-135` 按 path 做 map 匹配 |
| D5 | **二进制只报"有改动"** | 图片/PDF/表格改了看不到任何预览 | `errDiffBinary`（`diffview.go:41, 288-290`） |
| D6 | **撤销粒度只有整轮** | 不能只撤一个文件或一个 hunk。mygo `ui/editor` 原生已有 `HunkActions`（`ui/editor/diffview.go:97-100`）与 `Revert(i)`/`Accept(i)`（`diffview.go:406,414`、`diffparts.go:146-147`），yy 只传 `{Old,New,Layout,Editable:false}`、未开 `HunkActions`（2026-12-22 核对；已移入开发计划 P4） | `diffview.go:461-466` |
| D7 | **无相对初始版本的合成 diff** | 长会话里要拼多次条目才能看全貌 | 同 §3 |
| D8 | **快照被跳过则整轮不可见** | 单文件超限 / 文件数超限 / 总量超限时该轮无 diff（`skip.go` 会在 `/diff` 里列出被跳过的回合） | `snapshot.go:25-31`、`internal/snapshot/skip.go:5` |

## 5. 诉求对照

| 想回答的问题 | 能否回答 | 说明 |
|---|---|---|
| 刚才这轮 agent 改了哪几行 | ✅ | 逐文件逐轮，词级高亮 |
| 它用 bash 改的文件呢 | ✅ | 走快照来源 |
| 整个仓库跟 HEAD 差了什么 | ❌ | D1 |
| 暂存区与工作区分别是什么 | ❌ | D1 |
| worktree 那条分支和 main 差多少 | ❌ | D1，需 `git -C <worktree> diff main` |
| 这个图片改成什么样 | ❌ | D5 |
| 只撤掉这一个文件 | ❌ | D6 |

## 6. D1 补齐草案（若做）

面板已经是"拿到两段文本 → 渲染"的结构，加数据源即可复用全部渲染能力：

```go
// 新数据源
func loadGitDiffChanges(root string, mode gitDiffMode) []diffChange
// mode: 未暂存 / 已暂存 / 对 HEAD / 对指定 ref

func parseUnifiedDiff(text string) []diffChange // @@ 分块 → Old/New
```

要点：

1. `loadDiffChanges` 增加"来源选择器"，默认仍是聊天；git 来源是并列选项而不是替换，避免破坏现有语义。
2. `runGit` 超时 60 s（`internal/app/worktree.go:82`），大仓库首次 diff 可能不足，需要按来源放宽。
3. 输出必须走 `--no-color` 与固定 `-U3`，否则解析会受配色与上下文行数影响。
4. D2（+/− 统计）与 D3（阈值统一）可一并做，改动量小。

## 7. 未验证

1. 词级内联高亮是否真的生效——只从 `Inline` 的 iota 默认值推断，**未在 GUI 目视确认**。
2. D3 的 1–2 MiB 边界表现未构造用例。
3. 数百文件的大回合，Changes 列表滚动性能未测（列表高度封顶，`diffview.go:369-372`）。
4. `git diff` 的大输出经 agent 读取时被 `bash` 截断的边界，本轮未复核。

## 8. 下一步

1. 做 D1（git 数据源 + 来源选择器），唯一"整块缺失"的能力。D1 / D2 / D3 / D4 / D6 已纳入 `.workbuddy/plans/2026-12-22-worktree-diff-plan.md`（P2 / P4，2026-12-22）。
2. 先做 D2 + D3 + D4（统计、阈值统一、rename 检测），都是小改，收益直接。
3. 接 D6（hunk 级撤销）：已确认（2026-12-22）`HunkActions` 是独立于 `Editable` 的字段（`ui/editor/diffview.go:97-100`），`Editable:false` 下可只开动作；`Revert(i)` 只改内存 buffer，写盘 / 历史 / 审计需应用层补；已移入开发计划 P4。
4. 做一次 GUI 实测：造 3 个文件改动（含 bash 改的与 1 个二进制），逐项核对本文结论。