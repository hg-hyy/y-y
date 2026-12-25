# yy 遗留 todo 收口开发计划（批次 0–5）

- **编制日期**：2026-12-26
- **基线**：`e0ac0ae`（编制时 HEAD，工作区干净；计划中的文件、行数、门禁规则均按该基线逐项核对）
- **输入依据**：`docs/registry.json` 的 6 份 `todo` 文档（`2026-12-25-table-panel-plan.md`、`2026-12-24-gap-list-and-plan.md`、`2026-12-24-remaining-work-plan.md`、`2026-12-24-teststudio-hardening-plan.md`、`2026-12-24-memory-retrieval-evaluation.md`、`agent-desktop-integration-plan.md`）与当前代码事实逐条核对后，只保留有真收益且低风险的遗留项。
- **计划范围**：6 个批次（0–5）。0 是只改文档的状态核对；1–4 是四项有真收益的改动（MEM-02 余项、E2 Actions SHA pin、E1 余项、MEM-05）；5 是文档收口。每批 1 个功能提交，改 Go 的批次再各带 1 个全量测试补记提交。
- **状态**：待执行（批次 0–5 尚未开始；本文只登记计划，不改变代码或既有登记状态）。

---

## 总览

| 批次 | 阶段目标 | 改动面 | 预估规模 | 提交 |
|---|---|---|---|---|
| **0** | 把登记表与三份计划文档的状态对齐代码事实 | `docs/registry.json`、`docs/README.md`、3 份计划文档 | 纯文档 | 1 |
| **1** | MEM-02 余项：摘要锚点 + 自动压缩写 `compact` 事件 | `internal/compact`、`internal/app` | Go prod ~50 / test ~180 | 1 + 补记 |
| **2** | E2：33 处 `uses:` 固定 40 位 SHA + 校验脚本 + Gates 步骤 | 4 个 workflow、`scripts/check_action_pins.py`、`test_scripts.py` | Python ~180 | 1 |
| **3** | E1 余项：flaky 清单、nightly `app-stability`、CI 失败重跑标注 | `nightly.yml`、`ci.yml`、`docs/flaky-tests.md`、脚本 + 自测 | 脚本 ~120 + 1 篇文档 | 1 |
| **4** | MEM-05：记忆关闭可见性提示 + `memory.inject_index` | `config.go`、`context.go`、`memory/index.go`、`memorysettings.go`、`settingsio.go`、`view.go`(+2 行) | Go prod ~120 / test ~220 | 1 + 补记 |
| **5** | 文档收口：CHANGELOG 三份同步、README、security、handover | 文档 | 纯文档 | 1 |

---

## 批次 0：登记状态核对（零代码）

**阶段目标**：消除「已完成却仍标 todo」的误判，让 `docs/registry.json` 与三份计划文档如实反映代码。

**改动点**

1. `docs/2026-12-24-teststudio-hardening-plan.md` 正文已写 `✅ done`，因此把 `docs/registry.json` 中该条 `status` 由 `todo` 改为 `implemented`（`as_of` 保留 `da0178f`，是仓库真实提交）；`docs/README.md` 把该行从「计划（todo）」表移到「对比与设计（active/implemented）」表（反引号文件名保持，D7 才绿）。
2. `docs/2026-12-24-gap-list-and-plan.md` 加「进度（2026-12-26）」块：已落地 GAP-01～06、09、10、12、13、15；部分 GAP-11（锚点已做、留痕待批次 1）；未落地 GAP-07（批次 4）、08、14、16–22；GAP-23～26 有意不做。保持 `todo`。
3. `docs/2026-12-24-memory-retrieval-evaluation.md` 加进度：MEM-01/03/04 已完成（B1/B3/B4）；MEM-02 完成一半（`compaction_archives` 锚点已做，摘要锚点 + 自动压缩事件待批次 1）；MEM-05 待批次 4；MEM-06 未做。保持 `todo`。
4. `docs/2026-12-24-remaining-work-plan.md` 加进度：E1 运行时侧已完成，余项待批次 3；E2 待批次 2；E3/E4/E5 未做。保持 `todo`。
5. `docs/handover-log.md` 追加 **§174**。

**验收标准**

- `go test ./internal/archtest -count=1` 全绿（D6 登记覆盖、D7 README 反引号解析、D8 `as_of` 是真实提交、D13 仅查 `active` 故不受影响）。
- 三份计划文档的进度块与代码事实逐条可查（GAP 表、MEM 表、E 表各自标注对应批次）。
- 不改任何 Go 文件，`budget.txt`/`facts.md` 不变。

**测试门禁**：`go test ./internal/archtest -count=1` → `python scripts/verify_fast.py` → 提交（不跑全量，无 Go 改动）。

---

## 批次 1：MEM-02 余项（摘要锚点 + 自动压缩留痕）

**阶段目标**：摘要告诉模型「原文与产物在哪、怎么找回」；每次压缩（自动三档、mid-turn、溢出、手动）在 `journal.jsonl` 都有且只有一条 `compact` 记录。

**改动点**

1. `internal/compact/compact.go` `SummaryPrompt`（**七段标题不变**，现为 Goal / Constraints / Hard Facts / Progress / Files / Open Questions / Next Steps）：
   - `Progress` 段追加未完成委派子任务及结果位置的说明；
   - `Files` 段追加 Skill 文件路径与外置产物（`outputs/…`、pruned outputs、library refs）；
   - 末尾追加 "Full turns are archived in the chat history; use search_chats with the chat id and turn to read them back."；
   - 三段说明抽成常量，供增量提示复用。
2. `internal/compact/incremental.go`：`IncrementalSummaryPrompt` 引用同一常量，避免两处漂移。
3. `internal/app/compactrun.go`：新增 `appendCompactEvent(dir string, res compact.Result, trigger string)`，`Text` 格式 `trigger: N -> M messages, A -> B tokens`；`compactHistory` 增 `trigger` 参数，成功路径（`res.Compacted` 后）写事件；调用点：`agent.go` 的 `Compact` 回调（`force=false` → `auto`，`force=true` → `overflow`）、`midTurnCompactor` → `mid-turn`、`compactCommand` → `manual`（**删除**原内联 `AppendEvent`，避免手动重复写）。
4. 不改 `yy.md`、不动 `internal/session` schema、不动 runtime。

**验收标准**

- 四种触发各恰好一条 `compact` 事件且 `Text` 带对应前缀；手动 `/compact` 仍恰好一条（`phase6_flow_test.go` 只断言存在，仍通过）。
- 摘要提示仍要求七段，缺段重问逻辑与现有测试期望不变；新提示含 `search_chats`、`outputs/`、Skill/委派锚点。
- 主提示预算测试（`TestDefaultSurfaceBudget` 等）不变。

**测试用例**

| 编号 | 步骤 | 预期 |
|---|---|---|
| 1-T1 | `go test ./internal/compact -count=1` | `SummaryPrompt`/`IncrementalSummaryPrompt` 含三类锚点且七段齐全，原有测试全绿 |
| 1-T2 | 新 `internal/app/compactevent_test.go`：自动压缩一轮 | journal 恰 1 条 `compact`，前缀 `auto:` |
| 1-T3 | 同文件：`/compact` | 恰 1 条，前缀 `manual:`，不重复 |
| 1-T4 | mid-turn 压缩（`midturncompact_test.go` 路径）与溢出（假模型返回 overflow 后重试） | 分别写 `mid-turn:`、`overflow:` 各 1 条 |
| 1-T5 | 变异探针：删掉 `appendCompactEvent` 调用 / 改 `trigger` 常量 / 把 `Progress` 锚点删掉 | 对应测试 FAIL，还原 GREEN |

**门禁**：gofmt/build/vet → 定向 + 回归（`TestCompact|TestPhase6|TestMidTurn|TestContext`）→ 探针 → `budget.txt` 上调（`internal/app`、`internal/compact` 视需要，CRLF 带注释）→ 新测试文件先 `git add` → facts 重生成 → archtest 全量 → `verify_fast` → §175 → 提交 → 提交后全量分步测试 → 补记 §175。

---

## 批次 2：E2 Actions SHA pin

**阶段目标**：第三方 action 不再随 tag 漂移，新 workflow 无法引入未固定 action。

**改动点**

1. 用 `git ls-remote https://github.com/actions/<repo> 'refs/tags/vN*'` 现取 peeled SHA（带 `^{}` 后缀；已实测本机网络可达，`actions/checkout` v4 当前为 `11d5960a326750d5838078e36cf38b85af677262`），把 **33 处** `uses:` 改为 `uses: actions/xxx@<40位SHA> # vN.x.y`：`ci.yml` 22 处、`framework-check.yml` 2 处、`nightly.yml` 6 处、`release.yml` 3 处（仅 checkout / setup-go / upload-artifact 三个 action）。
2. 新增 `scripts/check_action_pins.py`（纯 stdlib）：扫描 `.github/workflows/*.yml` 的 `uses:`，要求 `@` 后为 40 位十六进制；`./` 本地路径放行；输出 `pinned N`，违规打印 `file:line` 并退出 1。
3. `scripts/auto-pr/test_scripts.py` 增用例（把 `scripts/` 加入 `sys.path` 后 import）：合法 SHA 通过、`@v4` 失败、39 位失败、`./local` 放行。
4. `ci.yml` 的 `gates` 作业（windows runner）增一步 `python scripts/check_action_pins.py`（注意用 `python` 而非 `python3`）。
5. dependabot 的 `github-actions` weekly 已存在，不改。

**验收标准**

- `python scripts/check_action_pins.py` 退出 0 并输出 `pinned 33`；所有 workflow 用 `python -c "import yaml,sys; [yaml.safe_load(open(f)) for f in sys.argv[1:]]"` 解析通过（本机有 PyYAML，已验证）。
- 探针：一处改回 `@v4` → 退出 1 并指出 `file:line`；还原 → 0。
- `python scripts/auto-pr/test_scripts.py`、`python scripts/test_coverage_ratchet.py` 全 OK。

**测试门禁**：脚本探针 → 自测 → YAML 解析 → archtest → `verify_fast` → §176 → 提交（无 Go 改动，不跑全量）。线上 `Gates` 步骤需 push 后在 Actions 确认，记入遗留。

---

## 批次 3：E1 余项（flaky 可追溯 + nightly + 重跑标注）

**阶段目标**：已知 flaky 有清单可查；夜间有 `-count=3` 稳定性作业；CI 失败能区分「首次失败/重跑通过」与「确实失败」，且不吞红。

**改动点**

1. `nightly.yml` 增 `app-stability` 作业（windows-latest，`timeout-minutes: 120`）：`go test ./internal/app -count=3 -timeout 90m`（`shell: bash` + `set -o pipefail` + `tee app-stability.log`），失败时上传 `app-stability.log` 制品。
2. `ci.yml` 的 `Test` 作业：`Test` 步加 `id: test`；新增一步 `if: steps.test.outcome == 'failure'`，重跑 `go test ./internal/app -count=1 -timeout 30m` 一次，把退出码交给 `python scripts/flaky_rerun.py --first-exit 1 --rerun-exit $rc >> "$GITHUB_STEP_SUMMARY"`；作业仍因首次失败保持红。
3. 新增 `scripts/flaky_rerun.py`：输出 Markdown 标注（重跑通过 → `FLAKY: internal/app passed on rerun; the job stays red on the first failure.`；重跑仍失败 → `STILL FAILING: …`），退出 0；新增 `scripts/test_flaky_rerun.py` 单测两分支与参数校验，并把 `python3 scripts/test_flaky_rerun.py` 加入 `ci.yml` 的 `pr-evidence` 自测步骤。
4. 新增 `docs/flaky-tests.md`：登记 `TestStepInlineDiffCapsAt20`（时间相关）、`TestPanelTerminal`（高负载超时、单跑通过）两条，含首次发现日期、症状、根因假设、状态、复现命令；`docs/registry.json` 增条目（`status: reference`、`topic: flaky-tests`、`date: 2026-12-26`、`as_of` 空）；`docs/README.md` 的 reference 表增一行。

**验收标准**

- `docs/flaky-tests.md` 通过 D6/D7/D12；`python scripts/test_flaky_rerun.py` 全绿；全部 workflow YAML 解析通过。
- 本批不改既有测试断言（时钟敏感断言的统一改造不纳入，发现新问题记入 `flaky-tests.md`）。
- nightly 的 `app-stability` 实际 dispatch 属线上项，push 后手动触发确认，记入遗留。

**测试门禁**：自测 → 探针（`flaky_rerun.py` 两分支各一例）→ YAML 解析 → archtest → `verify_fast` → §177 → 提交（无 Go 改动，不跑全量）。

---

## 批次 4：MEM-05（记忆关闭可见性 + `memory.inject_index`）

**阶段目标**：用户写了记忆却因记忆组关闭而没注入时，设置页看得见并一键开启；新增只读注入开关，**默认路径逐字节不变**。

**改动点**

1. `internal/app/config.go`：`memoryConfig` 增 `InjectIndex *bool \`json:"inject_index,omitempty"\`` 及取值方法（默认 false）。
2. `internal/memory/index.go`：`blockWith` 增 note 参数（空串行为不变），新增 `BlockForNote(projectPath, query, note string)`，`BlockFor` 传空串保持默认字节不变。
3. `internal/app/context.go` `memoryBlockFor`：条件改为「`memoryOn() || injectIndex()` 且 `f.trusted`」；`inject_index=true && !memoryOn()` 时传入只读说明（`tr` 双语文案：记忆工具已关闭、此索引只读、可在设置开启）；untrusted 下任何开关都不注入。
4. `internal/app/memorysettings.go`：`memoryOn==false` 且 `store.Counts(project)` 全局或本项目非零时显示提示 + 「开启」按钮（`a.fMemory.Set(true)`，随设置保存生效）；新增复选框「记忆关闭时仍注入只读记忆索引」绑定 `fMemoryInject`。
5. `internal/app/view.go` 只加 2 行（字段 `fMemoryInject *ui.Signal[bool]` + 初始化；现 1139 行、cap 1156，余 17 行）；`settingsio.go`：`openSettings` 填信号，`saveSettings` 写回（true 写 `&true`，false 置 `nil` 让 config.json 不出现多余字段）。
6. `settingsindex.go`：在 `memory` 卡下补复选框标题行；若 `TestSettingsIndexMatchesPages` 对提示文案做反向校验，再按测试输出补登记。

**验收标准**

- 默认配置下 `<context>` 与现状逐字节一致；`inject_index=true` + trusted → 注入 `<memory>` 且带只读标注；untrusted → 任何组合都不注入；`memoryOn=true` 时行为与现状一致（不加只读标注）。
- 设置页：关闭且有笔记 → 提示 + 一键开启可见、点击后 `fMemory` 为 true；无笔记 → 不显示提示；`memory.inject_index` 保存/重开可回读，关闭后 config.json 不再写出该键。

**测试用例**

| 编号 | 步骤 | 预期 |
|---|---|---|
| 4-T1 | 默认配置调用 `contextBlock` | 与基线字节一致，不含 `<memory>` |
| 4-T2 | `inject_index=true` + trusted | 含 `<memory>` 与只读标注；untrusted 下为空 |
| 4-T3 | 设置页 `TestTester`：关记忆 + 有笔记 | 提示与「开启」按钮存在；点击后 `fMemory.Peek()==true` |
| 4-T4 | 保存设置 | config.json 出现 `memory.inject_index: true`，再取消后键消失；`loadConfig()` 回读正确 |
| 4-T5 | 探针：去掉 trusted 判断 / 把默认值改成 true / 去掉只读标注 | 对应测试 FAIL，还原 GREEN |

**门禁**：gofmt/build/vet → 定向 + 回归（`TestMemory|TestContext|TestSettings`）→ 探针 → `budget.txt` 上调（`internal/app`、`internal/memory`，CRLF 带注释）→ 新测试文件先 `git add` → facts → archtest 全量 → `verify_fast` → §178 → 提交 → 提交后全量分步测试 → 补记 §178。

---

## 批次 5：文档收口

**阶段目标**：把 0–4 的变化写进用户可见文档与交接入口，门禁全绿。

**改动点**

1. `CHANGELOG.md` 在 `0.2.2` 段追加四条（MEM-02 锚点与自动压缩留痕、Actions SHA pin、flaky 清单/nightly/重跑标注、`memory.inject_index` 与记忆关闭提示），并**逐字节同步** `internal/app/changelog.md` 与 `internal/app/changelog.zh.md`（`cmp` 验证 EN 两份一致）。
2. `README.md`：配置示例补 `memory.inject_index` 说明；`docs/security.md`：补「`inject_index` 只读索引仍受 trusted 限制、untrusted 不注入」与 CI 供应链 pin 一句。
3. `docs/handover.md`：新增第 49 条（本组五个批次摘要与门禁结果），指针更新到 §179。
4. 登记表终态：`memory-eval` 剩 MEM-06 仍 `todo`；`remaining-work-plan` 剩 E3/E4/E5 仍 `todo`；`gap-list` 更新进度块；`docs/README.md` 与之一致。
5. `docs/handover-log.md` 追加 **§179**；facts/archtest/verify_fast 复核。

**验收标准**：三份 changelog 同步测试绿、D0–D13 全绿、`verify_fast` 通过、全量分步测试（若批次 1/4 之后未再改 Go，可引用其结果并在 §179 注明）。

---

## 通用测试门禁（每批固定）

1. `gofmt -l cmd internal` 空 → `go build ./...` → `go vet ./...`（纯文档/脚本批次免）。
2. 定向测试 + 相关回归（批次 1/4 为 Go 改动，必跑）。
3. 变异探针：Go 改动逐条先红后还原；脚本改动用「改坏一处 → 非 0 → 还原 0」。
4. `go test ./internal/archtest -run 'TestProductionFileSize|TestPackageLineBudget|TestBudgetRaisesCarryNote'`；新生产文件 ≤500 行且**不入 allowlist**；新测试文件先 `git add`。
5. `budget.txt`（CRLF）带注释上调 → `YY_FACTS_UPDATE=1 go test ./internal/archtest -run TestDocsFacts -count=1` → `go test ./internal/archtest -count=1` → `python scripts/verify_fast.py`。
6. 文档同步：`docs/handover-log.md` 每批一节（§174–§179，模板 `yy_hlog_NNN.md` 追加）。
7. 只暂存本批文件并提交；批次 1、4 提交后跑全量分步测试（`internal/app` 30m、其余 44 包 `-p 2`、`mobile`），结果补记并单独提交。批次 0/2/3/5 无 Go 改动，以 archtest + `verify_fast` + 脚本自测替代全量，并在日志注明。

## 主要风险与注意

- **线上项无法本地验**：批次 2 的 Gates 新步骤、批次 3 的 nightly `app-stability` 与重跑标注，只能 push 后在 Actions 确认；本地覆盖为脚本自测 + 探针 + YAML 解析。
- **Actions SHA 会变**：实施时现取 `refs/tags/vN*` 的 peeled SHA，不写死今天查到的值。
- **`view.go` 仅剩 17 行余量**：批次 4 只能加 2 行，其余逻辑放现有文件或新文件。
- **新文档登记**：`docs/flaky-tests.md` 必须同时改 registry + README，否则 D6/D7 红。
- **默认路径零变化**：`memory.inject_index` 默认 false、config.json 不写出多余键；`BlockFor` 默认字节不变。

**不做清单**：GAP-08（不可信内容定界）、GAP-19（规则候选）单独立项；E3/E4/E5、GAP-14/16/17/21、表格面板、agent-desktop、release 人工项（打 tag、真机走查）不在本计划内；不触碰 `.qoder-input-images/`。
