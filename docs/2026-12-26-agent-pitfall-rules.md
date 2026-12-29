# yy Agent 踩坑 → 确定性规则落点清单

> 用途：把最近几轮 Agent 踩过的坑逐条落到**唯一位置**：能确定性检查的进 `internal/archtest` 或 `scripts/verify_fast.py`，只能约定的进 `AGENTS.md` / SKILL / prompt，已有规则只核对不重复写。新增规则或门禁前先查本表，避免同一规则写两处。来源：`docs/_archive/implemented/2026-12-26-gains-development-plan.md` P1 1.1。

## 状态口径

- **已机器化**：门禁失败即拦截；落点给出规则/测试名（实现是权威，本表不复述规则正文）。
- **已写规则**：无法确定性检查；规则只写在一个权威落点，其余位置只互链。
- **计划中**：已排期到本计划后续阶段，暂以文字约定兜底。
- **只核对**：既有规则已覆盖，本轮只核对，不新增。

## 清单

| # | 踩过的坑 | 证据 | 状态 | 唯一落点 |
|---|---|---|---|---|
| 1 | 新 `.go` 文件没 `git add -N`，budget/facts 只统计已索引文件而静默漏计 | 本轮 P0/P1 多次手工补 `git add -N` | 已机器化 | `internal/archtest` 的 `TestUntrackedGoFilesNeedIntentToAdd`（`facts.go` 的 `untrackedGoFiles`）；约定写在 `AGENTS.md`「文档与预算门禁」 |
| 2 | 改代码/测试后 `docs/generated/facts.md` 未刷新，`TestDocsFacts` 红 | §202 全量测试唯一失败 | 已机器化 | `internal/archtest` 的 `TestDocsFacts`（`YY_FACTS_UPDATE=1` 刷新） |
| 3 | 预算上调没写 `prod A -> B` / `test A -> B: 原因` 注记 | 历史多次 | 已机器化 | `TestBudgetRaisesCarryNote`；约定写在 `AGENTS.md`「文档与预算门禁」 |
| 4 | 单生产文件超 500 行、新文件塞进 allowlist | 本轮 `artifactpreview.go` 543 行、`view.go` 超 allowlist 上限 | 已机器化 | `TestProductionFileSize` + `internal/archtest/testdata/allowlist.txt` |
| 5 | 改了打包文本源文件（prompt/changelog 等）忘了重跑打包，`.gz` 落后 | §202 打包过期 | 已机器化 | `TestPackedTextAssetsMatchSources`（重跑 `scripts/pack_text.py`） |
| 6 | CI workflow 的 `-coverprofile` 未加引号被 PowerShell 吞掉扩展名 | `docs/2026-12-26-flaky-tests.md` 已定位的工程假阳性 | 已机器化 | `TestWorkflowCoverProfileArgsQuoted` |
| 7 | 新增文档未登记 `docs/registry.json` / `docs/README.md`、文件名不合规、`as_of` 不存在、改写只追加日志 | docs 门禁 | 已机器化 | `internal/archtest/docs_test.go` 的 D0–D14 规则（`TestDocsRegistry`、`TestDocsAppendOnly` 等） |
| 8 | 活跃文档手写当前工具/测试/行数，随代码漂移 | D13 | 已机器化 | `TestDocsNoHandNumbers`（引用 `docs/generated/facts.md`） |
| 9 | 安全测试读生产 `.go` 源码文本做字符串匹配，重构即误报 | B4 | 已机器化 | `TestSecurityTestsDoNotReadSourceText`（改 AST/行为断言） |
| 10 | README 工具表、默认工具面与 `toolsurface` 漂移 | GAP-15 | 已机器化 | `TestReadmeToolTableMatchesSurface`、`TestDefaultSurfaceBudget`、`TestToolSurfaceMatrix` |
| 11 | 依赖方向越界（ui kit / platform / runtime / ossandbox、glass 与图标只经 kit） | archtest | 已机器化 | `TestDependencyDirection`、`TestGlassOnlyThroughKitAndBounded`、`TestIconsOnlyInKit` |
| 12 | 产品纪律审计字段缺失、默认开启工具组被改 | product-discipline | 已机器化 | `TestProductCoreGate` |
| 13 | 新回归测试没做变异验证，断言是否真会红无人知 | `AGENTS.md` 只有文字约定 | 计划中（P4 4.1 机器化） | 约定在 `AGENTS.md`「验证命令」；机器化落点 `scripts/mutation_probe.py`（P4 4.1，nightly/`workflow_dispatch`，不进阻塞 CI） |
| 14 | 并行会话/前序未提交改动被混进提交或误回退 | 多会话并行 | 已写规则 | `AGENTS.md`「默认禁改边界」第 3、4 条（提交前看 `git status --short` 并显式暂存；不清理他人未跟踪文件）。无法确定性检查，不做空转规则 |
| 15 | oracle 文件改动与功能提交混在一起、`fix:` 提交不写 `fail-before:`/`no-test:` | 测试投入政策提案 | 已写规则 | `AGENTS.md`「测试改动约定」（P0 0.2）。提交说明与 diff 构成需人/CI 判断，暂不做机器检查 |
| 16 | 时钟敏感断言或固定 `Sleep` 造成 flaky | FLK-01~04 | 已写规则 | `docs/2026-12-26-flaky-tests.md`「使用规则」第 3 条；CI 自动重跑标注用 `scripts/flaky_rerun.py` |
| 17 | 把已知 flaky 当真回归、或为变绿静默吞失败 | FLK-01~04 | 已写规则 | 同上「使用规则」第 1 条（先查表、仍重跑确认、未命中按真实失败处理） |
| 18 | 模型在 pwsh 里再包一层 `powershell.exe`，踩 5.1 的 GBK 读与 UTF-16LE 写 | §200 | 只核对（已有规则） | `internal/prompt/shell_powershell.md` 首条 + `internal/prompt/shell_test.go` 断言；不在别处复述 |
| 19 | UTF-16 文件被当 GB18030 解出乱码写回 | §198 | 已机器化 | `internal/tools/files_test.go` 的 `TestUTF16Files`（实现 `textcodec.go`） |
| 20 | 每聊目录更名/迁移后旧目录残留、`meta.json` 的 `cwd` 未重签 | §201 | 已机器化 | `internal/app/chatworkspace_test.go` 的 `TestLegacyWorkspacesMigrated` |
| 21 | Windows 下目录被占用时 `os.Rename` 失败导致迁移残留 | P1.2 | 已机器化 | `internal/app/chatworkspace_test.go` 的 `TestLegacyWorkspacesMigratedCopyFallback`、`TestMoveDirRollsBackWhenSourceCannotBeRemoved`（实现 `chatworkspace.go` 的 `moveDir`） |
| 22 | 拆分/重写文件时覆盖同文件既有函数导致编译失败 | 本轮 `internal/transcript/meta.go` | 已机器化（通用编译门禁） | `go build ./...` / `go vet ./...`（`scripts/verify_fast.py` 的 `GATE_CHECKS`）；不另加规则 |
| 23 | 交付前忘跑快验证（gofmt/vet/archtest） | `AGENTS.md` 验证命令 | 已机器化 | `scripts/verify_fast.py`（`GATE_CHECKS`）；命令清单在 `AGENTS.md`「验证命令」 |
| 24 | 发布构建体积超限、CI action 未按 SHA pin | §202、§206 `-max-size 50`、E2 | 已机器化 | `release.cmd` / `release.yml` 的 `mygo build -max-size`；`scripts/check_action_pins.py`（CI 作业） |
| 25 | 只读 xlsx 取不出数据、导出 xlsx 回读不一致、中文 CSV 在 Excel 乱码 | P0 | 已机器化 | `internal/xlsx/write_test.go`（往返/清洗/上限）、`internal/app/table_sheet_test.go`（另存为/导出流程） |
| 26 | 双聊并发时产物预览、后台任务、运行态与模型选择互相串 | 请求 D | 已机器化 | `internal/app/dualchat_test.go` |
| 27 | 新增内部上下文消息类型（压缩摘要 `[Summary]` 与 `<compaction_archives>` 指针）后，手机/导出/搜索/重建聊天等展示出口未同步过滤，把上下文原文打印给用户 | §223 手机端打印摘要；§224 发现 `/export`、聊天搜索、`search_chats` 读轮次与桌面重开聊天同样漏过滤 | 已机器化 | 单一过滤 `internal/shown`；`internal/archtest` 的 `TestInternalContextMarkersAreCentralized`（出口不得自写标记字面量）与 `TestPhoneReadPathHidesCompactionContext`（手机读路径端到端，常驻 `verify_fast`）；各出口行为测试 `TestDisplayExitsHideCompactionSummary`、`TestReadSessionHidesCompactionSummary`、`TestParseSessionsAndMessages`、`TestTranscriptHidesCompactionSummary` |
| 28 | 命令在窗口（UI）线程上同步调用模型（`chatText` 流式等待且无超时），模型响应慢或挂起时整个窗口卡死，且无进行中守卫会叠加调用 | §225 `/handover` 导致 yy 进程卡死；§226 排查出 `/compact`、`/memory tidy` 同根因 | 已机器化 | 命令的模型调用放后台 goroutine + `context.WithTimeout` + 进行中守卫，结果经 `a.post` 回写；`internal/archtest/ui_block_test.go` 的 `TestCommandPathNeverCallsTheModelOnTheWindowThread`（`command` 调用图内不得同步调 `chatText`/`runtime.ChatText`/`compactHistory`）与 `TestAppModelCallsSitInGoroutines`（`internal/app` 除 `llm.go` 外模型调用必须在 `go` 语句内），常驻 `verify_fast`；行为测试 `TestHandoverDoesNotBlockTheWindow`、`TestHandoverTimeoutReleasesPendingGuard`、`TestCompactDoesNotBlockTheWindow`、`TestCompactTimeoutReleasesGuard`、`TestMemoryTidyDoesNotBlockTheWindow`、`TestMemoryTidyTimeoutReleasesGuard` |
| 29 | 命令/面板在窗口（UI）线程同步运行 git 等外部进程（`runGit` 每次 60 秒超时仍会阻塞窗口，`tools.GitRoot` 5 秒） | §226 排查：`/worktree` 各子命令与 Diff 面板的 git 来源；`/diff` 命令本身只读文件历史与快照 | 计划中 | 待把 `worktreeCommand` 与 `diffSourceMenu`/`refreshDiff` 的 git 读取移出 UI 线程（同第 28 条的后台 goroutine + 守卫模式）；当前边界与风险评估见 `2026-12-24-handover-log.md` §226 |
| 30 | 测试按记录字节数与 `time.Now()` 序列化宽度设上限（trace 裁剪），小数秒尾零被省略使记录长短随毫秒变化而偶发失败 | §227 审计：`verify_fast.py` 的 `internal/eval` 偶发 `TestAppendTraceTinyLimitKeepsTwoRecords` 只保留 1 条 | 已机器化 | `internal/eval/trace_test.go` 的 `TestAppendTraceTinyLimitKeepsTwoRecords` 固定 `At` 时间戳（每条记录等宽）；裁剪实现 `internal/eval/trace.go` 的 `trimTrace` 不变 |
| 31 | 内部上下文新增类型（推荐后续问题 `<!-- yy:follow-ups -->` 标记块）只在单一显示出口剥离且受开关/完成态门控，手机与桌面旁路原样显示；远程可见范围门控只加在「发布事件」或只加在「列表/读取」一处，另一端漏掉使手机看不到运行态 | §228 桌面流式/查找/导出/重建与手机正文外露标记；项目聊天桌面运行但手机显示空闲且列表不可见 | 已机器化 | 标记与剥离统一在 `internal/shown`（`FollowUpMarker`/`SplitFollowUps`/`StripFollowUps`/`AssistantText`），`TestInternalContextMarkersAreCentralized` 禁止其它生产文件写字面量；`TestShownFiltersFollowUps`、`TestFollowUpsStripAndButtons`、`TestPhoneHidesFollowUpMarker`、`TestLocalTurnInProjectPublishesWithDefaultRemoteWorkspace`、`mobile/statusbar_test.go` 两场景 |
| 32 | 后台任务的进行中守卫用整个 app 的全局标志，一个聊天的 `/compact`/`/memory tidy`/`/handover` 冻结所有聊天发送与定时任务；后台摘要用调用前快照直接写回 `Store.Compact`，期间 `/clear` 或回退后的新历史被旧摘要覆盖 | §229 修复审计 F1/F2：`/clear` 后旧历史复活 4 条、A 聊天压缩时 B 聊天发送被拒 | 已机器化 | `conversation` 级 `compactPending`/`memoryTidyPending`/`handoverPending` 与 `internal/app/pending.go` 的按目录 `tidyScopes`；`transcript.Store` 修订号 `rev` + `Snapshot`/`CompactIfRev`（不匹配返回 `errCompactSuperseded`，`ReplaceItems` 与所有改写路径递增）；`TestCompactIfRevSkipsWhenStoreChanged`、`TestClearRefusedWhileCompacting`、`TestCompactLeavesChatChangedWhileSummaryPending`、`TestCompactionDoesNotBlockOtherChats`、`TestMemoryTidyIsPerScopeAndChat` 常驻回归 |
| 33 | Python 门禁脚本自身没有回归门禁：`verify_fast.py` 不跑 `scripts` 自测、CI PR evidence 只列部分自测，改坏门禁脚本时快检仍 `ok` | §229 修复审计 F6；同时 `scripts/test_*.py` 通配会误跑到整套测试运行器 `test_all.py` | 已机器化 | `scripts/verify_fast.py` 的 `SELF_TESTS` 把 10 个 Python 自测并入 `GATE_CHECKS`；`scripts/test_verify.py` 的 `test_gate_self_tests_cover_every_script_test` 要求 `scripts/test_*.py`（排除 `test_all.py`）与 `scripts/auto-pr/test_*.py` 与 `SELF_TESTS` 双向一致；CI `pr-evidence` 同步同清单 |
| 34 | 安全规则只匹配字面命令文本，动态拼接/变量/`iex` 构造的命令名绕过红线且绕过 `IsDangerous` 审批入口（`& ('re'+'move-item')`、`$c='Remove-Item'; & $c`）；预算上调后注释数值与条目不一致时 `TestPackageLineBudget`/`TestBudgetRaisesCarryNote` 仍红 | §230 交叉验证 §7.2 动态 PowerShell 命令名；预算 `internal/policy` 先填 5366 实际 5371 被门禁拦下 | 已机器化 | `internal/policy/psdynamic.go`/`psconst.go` 词法遮罩 + 常量折叠动态命令名后重走 `explainTextDepth`/`dangerousText`/`shellwrite`；折叠不了的未知调用在 `IsDangerous`/写检测层一律要求审批；`internal/policy/psdynamic_test.go` 的 15 条红线 + 7 条未知调用 + 1 条有界删除 + 14 条平静 + 4 条写检测断言 |

## 维护

- 新增一条坑时只填一行：能机器化的先落规则/测试再把状态改成「已机器化」；只能约定的写进对应权威落点后互链。
- 本表不重复规则正文；规则变更只改落点，避免两处不一致。
