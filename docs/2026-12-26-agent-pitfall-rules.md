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

## 维护

- 新增一条坑时只填一行：能机器化的先落规则/测试再把状态改成「已机器化」；只能约定的写进对应权威落点后互链。
- 本表不重复规则正文；规则变更只改落点，避免两处不一致。
