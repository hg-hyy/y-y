# yy 真收益开发计划（三轮评估收敛版）

- **日期**：2026-12-26 · **状态**：`✅ done`（2026-12-27；P0 → P8 全部完成，本地门禁全绿；基线 `6a03ae9`）· **进度**：P0 完成、P1 完成、P2 完成（2026-12-27）、P3 完成（2026-12-27）、P4 完成（2026-12-27）、P5 完成（2026-12-27）、P6 完成（2026-12-27）、P7 完成（2026-12-27），P8 完成（2026-12-27）
- **基线**：`6a03ae9`（工作树含并行会话未提交改动，本计划未触碰）
- **来源**：三轮评估——① 12 项 Agent 工程能力逐条缺口核对；② `2026-12-26-testing-investment-policy.md` 与 `2026-12-26-xlsx-table-integration-plan.md` 收益评估；③ 9 条 Agent 工作流建议（`/swarm` 红队、批量删注释、压榨算力、大重构、上下文大扫除、CI 提速、踩坑固化 Skill、全仓文本审计、全自动循环）去留评估。只收「真缺口 + 真收益」，明确不做项见 §1。
- **口径**：估时与阈值均为**判断值（未验证）**；file:line 与现状为**代码审读（基线 `6a03ae9`）**。

---

## §0 总览

| 阶段 | 目标一句话 | 项 | 收益 | 估时（人日） | 依赖 |
|---|---|---|---|---|---|
| **P0** | 快速收益：取数 + 约定 + 导出 | 0.1 只读 xlsx 另存为 CSV/TSV；0.2 `AGENTS.md` 测试改动约定；0.3（可选）stdlib 导出 xlsx | 高 / 高 / 中 | 0.5–1.5 | 无 |
| **P1** | 经验固化与规则左移（③#7+#8a） | 1.1 踩坑→确定性规则清单；1.2 迁移占用回退；1.3 规则/Skill 巡检 | 高 | 1–2 | 无 |
| **P2** | 安全红队与绕过语料（③#1） | 2.1 表驱动绕过语料；2.2 fuzz 种子与 nightly 加时；2.3 fail-before 修复流 | 高 | 2–3 | 无 |
| **P3** | 生产 Trace → 评测闭环 | 3.1 完整请求/响应 opt-in 落盘；3.2 失败回合/点踩/死信 → 可回放用例；3.3 门禁跑新用例 | 高 | 2–3 | GAP-24 口径确认 |
| **P4** | 测试可信度 + 发布冒烟 | 4.1 `mutation_probe.py`（dsv/xlsx）；4.2 发布最小冒烟脚本 | 中 | 1–1.5 | P0 0.2、P1 1.1 |
| **P5** | 持久化执行自动续跑 | 5.1 回合检查点与重启续跑；5.2 编排记录可重载；5.3 后台作业跨重启 | 高（架构级） | 3–5 | 无 |
| **P6** | 慢节点审计 + 统一 Trace + 延迟预算（③#3） | 6.1 离线慢节点审计脚本；6.2 trace/span 贯穿；6.3 调用耗时与延迟预算；6.4 OTel opt-in | 中 | 2–3 | P5 可选 |
| **P7** | 版本治理 + 外部幂等 | 7.1 模型/工具版本治理；7.2 外部副作用幂等键与补偿 | 中（长期） | 2–4 | P3 基线 |
| **P8** | 维护小修（可穿插，③#4/#6） | 8.1 CI 重复作业核对；8.2 staticcheck triage 小步清死代码；8.3（可选）轻量 pre-commit 检查 | 低-中 | 0.5–1 | 无 |

推荐顺序：**P0 → P1 → P2 → P3 → P4 → P5 → P6 → P7**；P8 各项 ≤0.5 人日，可穿插在任意阶段之间。P0/P1/P2 是纯增量或只加测试，不动内核；P5/P6/P7 触及执行内核，需按批次单独评审。

### §0.1 第三轮 9 条建议的去留映射

| # | 建议 | 去留 | 落点 |
|---|---|---|---|
| 1 | `/swarm` 猎杀 Bug 和漏洞 | **收**（定向红队语料，不用 Agent 舰队乱改） | P2 |
| 2 | 批量干掉注释 | 不做（见 §1） | — |
| 3 | 压榨算力和工具调用（审计慢节点 + 实测核查） | **收**（离线审计脚本 + 前后实测） | P6.1、P6.3 |
| 4 | 大规模重构、清理垃圾代码 | 只收小步（staticcheck triage、死代码清理） | P8.2 |
| 5 | 上下文大扫除（自动删 PR/Issue/测试） | 不做（见 §1） | — |
| 6 | 给 CI 极限提速 | 只收小修（先测时长，再合并重复作业） | P8.1、P8.3 |
| 7 | 把踩过的坑固化成 Skill | **收**（最高性价比） | P1.1、P1.3 |
| 8 | 全仓文本大审计 | 8a「错左移进确定性规则」收；8b 全仓 `/no-prose` 不做 | P1.1（8a）；§1（8b） |
| 9 | 全自动循环 + auto-merge | 不做（见 §1） | — |

> 这些 `/swarm`、`/no-comments`、`/reflect` 等是外部 Agent 工具的斜杠命令，yy 仓库没有；本计划用现有脚本 + 子代理 + `.agents/skills` 等价实现，不为套命令引入新工具链。

---

## §1 明确不做（防重复立项）

| 项 | 理由 |
|---|---|
| 多租户隔离 / 账号体系 | yy 是单机单用户桌面产品，多租户是另一套服务端架构，不是补丁；现有隔离边界＝工作区 + 项目 + 会话 + 沙箱 + 远程设备 scope，维持即可 |
| 测试政策 P2（`ALLOW_TEST_EDITS=1` 环境变量门禁）、P4（flaky 周报） | 无 PR/label 流程、由同一个 AI 运行门禁，环境变量只能留痕不能拦截；flaky 仅 4 条且已有清单与重跑脚本，无 CI 数据源做周报是空转 |
| 测试/生产行比 ≤0.85、70/30 预算配比当门禁 | 判断值，无实验依据，可能反噬测试覆盖；仅作评审提示 |
| xlsx 方案 P1（重新实现只读） | 已用纯 stdlib 实现并上线（`internal/xlsx`、`ab42186` / `de3220b` / `cb0825a`），方案已过期 |
| xlsx 方案 P3（原地回写原工作簿） | 丢样式/图表/宏、数值与日期类型退化；现有解析器明确不做样式与合并单元格，回写风险高收益低 |
| 引入 `excelize` 依赖 | 只读已由 stdlib 完成；导出用 stdlib 可写最小工作簿，不新增依赖与解析攻击面 |
| 批量删注释（③#2） | 生产注释约 14% 且多为承重注释：`security.md` 的 `commitment:*` 锚点与 `TestSecurityCommitments` 同步、边界理由、中文使用说明；批量删会撞安全承诺同步与文档门禁。只在改到某文件时顺手清过时/复述代码的注释 |
| 自动删 PR/Issue/测试代码（③#5） | 测试是 oracle 资产（测试政策：oracle 归人，AI 只写实现）；未跟踪目录（`.qoder-input-files/`、`rag-contextual-run/` 等）是并行会话产物；双远端个人项目无积压 PR/Issue 可清。只做人工清单 + 确认后逐个删 |
| 全仓 `/no-prose` 去自然语言（③#8b） | 59 篇 docs 承载设计理由、安全边界、调研证据与中文说明，且受 D0–D14 门禁与交接日志只追加约束；只精简 prompt、`AGENTS.md`、SKILL.md，docs 不动 |
| 全自动循环 + auto-merge（③#9） | 与 `AGENTS.md`「不替用户 commit/push/打 tag/发布 Release」冲突；并行会话改动、安全不变量人工审均不能自动合并；yy 无 staging/遥测/灰度。保留开工前需求对齐，不开自动合并 |
| 大规模重构（③#4 的大改版） | 已有 ≤500 行白名单（仅 5 个生产文件超限）与依赖方向门禁；大改会碰审批/沙箱/持久化，回归成本远大于收益；只做 P8.2 小步清理 |
| 为套斜杠命令引入新 Agent 工具链 | 仓库已有 `.agents/skills` 与 `scripts/`；新增外部舰队/命令框架只增加依赖与攻击面，不增加能力 |

---

## §2 分阶段计划

### P0 — 快速收益（0.5–1.5 人日）

**阶段目标**：把「看得见取不出」的 xlsx 数据取出来；把测试改动约定写进 `AGENTS.md`；可选补「导出 Excel」。

| 项 | 现状证据 | 改动点 | 验收标准 | 测试门禁 |
|---|---|---|---|---|
| **0.1 只读 xlsx 另存为 CSV/TSV**（必做） | `internal/app/tableio.go:146` `saveAsDialog` 与 `:166` `saveAsPath` 在 `t.readOnly` 时直接返回；`tablepanel.go` 无导出入口 | 放开只读 tab 的另存为（仅 CSV/TSV，序列化用 `formatTable` + `writeTableAtomic`）；仍禁止写回原 xlsx 与自动保存 | 打开 `.xlsx` → 另存为 `.csv`/`.tsv` → 文件内容与网格显示一致（含中文/多行/引号）；只读 tab 仍不可编辑、`dirty` 不置位、不触发 600 ms 自动保存 | 新增流程测试（`internal/app/table_sheet_test.go` 或新文件）：只读 tab 另存为后读回断言；变异验证——去掉 `readOnly` 放行则失败、允许写回原 xlsx 则失败；`gofmt`/`go vet`/`archtest`/`verify_fast.py` |
| **0.2 `AGENTS.md` 测试改动约定**（必做） | `AGENTS.md:28` 只有变异验证一句；`verify_fast.py` 不检查 diff 构成 | 增两条：oracle 文件（`internal/eval/testdata/baseline.json`、`docs/generated/facts.md`、`internal/archtest/testdata/budget.txt`、`docs/registry.json`、`scripts/coverage_baseline.json`）改动必须独立提交并写明理由；`fix:` 提交说明写 `fail-before:` 或 `no-test:` | 两条规则在 `AGENTS.md` 可见且与本计划互链；不改 `verify_fast.py` 与 CI | `internal/archtest` 全绿（文档门禁）；`verify_fast.py` 通过；本项为纯文档，无代码测试 |
| **0.3 导出 xlsx**（可选） | 表格面板无 xlsx 导出；中文 CSV 不带 BOM 在 Windows Excel 易乱码 | 新 `internal/xlsx/write.go`（纯 stdlib，`Build(header, rows, sheetName) ([]byte, error)`：`[Content_Types].xml`、`_rels/.rels`、`xl/workbook.xml`、`xl/_rels/workbook.xml.rels`、`xl/worksheets/sheet1.xml`，表头加粗/冻结首行为可选 `styles.xml`）；工具栏「导出 Excel…」；sheet 名清洗（`[]:*?/\`、≤31 字符） | CSV/TSV/xlsx 来源的表格均可导出为新 `.xlsx`；用现有 `xlsx.Open` 读回单元格文本一致（中文、多行、逗号引号、空表、单列）；不覆盖原文件 | `internal/xlsx` 单测：`Build` → `Open` 往返断言、sheet 名清洗、空表；`internal/app` 流程测试（导出 → 读回）；变异验证（去掉列宽/行数上限或 sheet 名清洗断言失败）；`budget.txt` 注记 + `facts.md` 刷新 |

**P0 门禁（统一）**：`gofmt -l cmd internal` 无输出 → `go vet ./...` → `GOGC=20 GOMAXPROCS=2 go test -p 1 ./internal/xlsx ./internal/dsv ./internal/app -run 'Table|Xlsx' -count=1` → `go test -p 1 ./internal/archtest -count=1` → `python -B scripts/verify_fast.py`。

---

### P1 — 经验固化与规则左移（1–2 人日，③#7+#8a）

**阶段目标**：把最近几轮 Agent 踩过的坑分成「能确定性化的」和「只能写规则的」，前者变成 archtest/脚本门禁，后者写进 `AGENTS.md`/SKILL/prompt；顺手加固一处已暴露的迁移健壮性缺口。

| 项 | 现状证据 | 改动点 | 验收标准 | 测试门禁 |
|---|---|---|---|---|
| **1.1 踩坑→确定性规则清单**（必做） | 坑已散落在 `2026-12-24-handover-log.md` §197–§201、`2026-12-26-flaky-tests.md`、`AGENTS.md:28`；其中多条只有文字约定、无机器检查（变异验证、并行会话文件隔离、facts 刷新需 `git add -N`） | 建清单文档或 `AGENTS.md` 小节，逐条给落点：① 可确定性→`internal/archtest` 规则或 `scripts/verify_fast.py` 检查；② 只能约定→`AGENTS.md`/`.agents/skills/*/SKILL.md`/`internal/prompt/*.md`；③ 已有规则的（如 §200 shell 规则）只核对不重复写 | 每条坑都有唯一落点与状态（已机器化/已写规则/暂不处理）；新增机器检查有对应测试与变异验证；不新增空转规则（不改变行为的检查不做） | 新 archtest 规则/脚本单测；`go test -p 1 ./internal/archtest -count=1`；`python -B scripts/verify_fast.py`；`budget.txt` 若加测试行按 `test A -> B: 原因` 注记 |
| **1.2 迁移占用回退**（必做） | `internal/app/chatworkspace.go:279-309` `migrateLegacyWorkspaces`：`os.Rename(src, dst)` 失败（文件被占用）只 `applog.Printf` 后跳过，旧根残留（本轮会话 53 即因此手工补迁） | 失败时回退「先复制后清理」：`copyDir(src, dst)` → 校验目标完整 → 删除源目录；目标已存在仍不覆盖（沿用现有语义）；复制中失败保留源、清理半成品 | 占用场景下（测试里用打开句柄模拟）迁移后新根完整、旧根清理、`meta.json` cwd 已重签；目标已存在时不覆盖；原 `os.Rename` 快路径保留 | `TestLegacyWorkspacesMigrated` 扩展占用回退分支；变异验证——去掉回退分支或去掉「不覆盖」断言则失败；`internal/app` 定向测试 |
| **1.3 规则/Skill 巡检**（必做） | `.agents/skills` 6 个 auto-pr 技能共 453 行；`~/.yy/memories/global/` 有全局答复标准；prompt 规则刚改过 §200 | 核对 `AGENTS.md`、SKILL.md、prompt 规则与当前事实是否一致，删重复/过时条目（例如已由门禁覆盖却仍写成人工步骤的），只做减法与合并，不堆新文字 | 同一规则只有一个权威落点（`security.md`/`AGENTS.md`/prompt/SKILL 各司其职，互链不复述）；文档门禁全绿 | `internal/archtest` 全绿；`verify_fast.py`；无代码测试 |

**P1 门禁**：同 §3 统一收口门禁。

---

### P2 — 安全红队与绕过语料（2–3 人日，③#1）

**阶段目标**：把 yy 的安全边界从「有正向用例」补到「有对抗语料 + fuzz 种子」，每个新发现的绕过先落失败用例再修。

| 项 | 现状证据 | 改动点 | 验收标准 | 测试门禁 |
|---|---|---|---|---|
| **2.1 表驱动绕过语料**（必做） | 已有对抗风格测试：`internal/policy/normalize_test.go:9`（12 条拼写绕过）、`:60`（shell 展开绕过）、`shellwrite_test.go:96`（Start-Process）；但集中在 policy，`sandbox`/`ossandbox`/`charset` 缺系统语料 | 按攻击面补语料表：① policy——换行/分号/管道拼接、`cmd /c` 与 `pwsh -EncodedCommand`、别名与路径写法（引号、通配、尾随空格/点、8.3 短名）、`Start-Process` 参数变体；② 沙箱路径——junction/符号链接、UNC、`..` 归一、大小写、末尾点空格；③ `internal/charset`——UTF-16 LE/BE、混合编码、截断；④ Untrusted 预览与 MCP 网关权限边界 | 每类语料有明确期望（拒绝/允许）且全绿；新发现的真实绕过先提交失败用例再修；不改 `commitment:*` 锚点语义（若需改须同步 `security.md` 与 `TestSecurityCommitments`） | 新语料测试 + 每条修复的变异验证（去掉对应校验则断言失败）；`go test -p 1 ./internal/policy ./internal/sandbox ./internal/ossandbox ./internal/charset ./internal/mcp -count=1`；`internal/archtest` |
| **2.2 fuzz 种子与 nightly 加时**（必做） | 仅 3 个 fuzz：`internal/policy/fuzz_test.go` 的 `FuzzExplain`/`FuzzShellSegments`、`internal/charset/fuzz_test.go` 的 `FuzzDecode`；`nightly.yml` 各 60s | 把 2.1 的绕过样本加入 `f.Add` 种子；必要时补路径归一类 fuzz 目标；`nightly.yml` 将 fuzz 时长提高到 5–10 分钟（判断值，先测一次耗时再定） | nightly fuzz 作业通过且时长在 job 超时内；种子语料使 fuzz 从已知边界起跑；action SHA pin 不变 | 本地各跑一次短 fuzz（如 `-fuzztime 10s`）确认种子有效；workflow 改动过 `scripts/check_action_pins.py` |
| **2.3 修复流与记录**（必做） | `AGENTS.md:28` 变异验证靠手工；无「红队发现」登记处 | 每个发现按「失败用例 → 修复 → 变异验证 → 交接日志记录」走；跨会话的发现记入交接日志或本计划附录 | 本轮所有发现都有对应测试与记录；无「只修不测」项 | 同 2.1；`verify_fast.py` |

**风险**：语料可能暴露真实缺陷，修复要动审批/沙箱/解析器——必须按安全承诺同步规则评审；fuzz 加时不要超过 nightly 超时。

---

### P3 — 生产 Trace → 评测闭环（2–3 人日）

**阶段目标**：把真实会话里的失败（点踩、死信、失败回合）变成可回放的 golden 用例，让评测来自生产而不是手写。

| 项 | 现状证据 | 改动点 | 验收标准 | 测试门禁 |
|---|---|---|---|---|
| **3.1 完整请求/响应 opt-in 落盘**（前置，GAP-24） | 默认不落完整 prompt 与正文，回放只能靠测试内录制 | 设置项（默认关）：开启后按会话落盘完整模型请求/响应（含工具结果）到会话目录，受大小上限与清理策略约束 | 关闭时落盘内容与现状逐字节一致（无新增敏感字段）；开启后能据此重放一轮；设置项在设置页可见并登记 `settingsindex` | 单测：开关关闭不落盘、开启落盘字段齐全；`internal/app` 相关测试；`budget.txt` + `facts.md` |
| **3.2 失败回合/点踩/死信 → 用例** | `internal/eval/replay.go` 有录制/回放与 diff；`feedback.json` 未接入；用例为手写 golden（`internal/eval/testdata/golden/`） | 新增生成入口（CLI 或测试辅助）：从一条会话/一条 `feedback.json` 点踩/一条 `deadletter.jsonl` 记录产出 golden 或回放夹具；生成时脱敏（路径、密钥、邮箱） | 能从一条真实失败回合生成用例并在 `go test ./internal/eval` 回放复现同一失败；脱敏断言（生成物不含用户目录与密钥模式）；不改既有 golden 语义 | 新用例测试；回放/生成单测；变异验证（去掉脱敏或去掉失败断言则失败） |
| **3.3 门禁跑新用例 + 基线治理** | 基线仅 `YY_EVAL_UPDATE=1` 时记录 | CI/`verify_fast.py` 跑 `internal/eval` 新用例；基线更新按 P0 0.2 独立提交 | 新用例在默认门禁中执行；基线 diff 出现在独立提交 | `go test -p 1 ./internal/eval -count=1`；`archtest`；`verify_fast.py`；`internal/app` 全量（跳过 `TestPanelTerminal`，`-timeout 15m`） |

**风险**：隐私（默认关 + 脱敏 + 清理）；用例膨胀（单条生成、限量、按需）。

---

### P4 — 测试可信度 + 发布冒烟（1–1.5 人日）

**阶段目标**：让「测试是否真的会红」可度量（同时把 P1 1.1 的变异验证规则机器化）；发布前关键路径有脚本化冒烟。

| 项 | 现状证据 | 改动点 | 验收标准 | 测试门禁 |
|---|---|---|---|---|
| **4.1 变异探针** | `AGENTS.md:28` 只要求手工变异验证；无脚本 | 新 `scripts/mutation_probe.py`：对 `internal/dsv`、`internal/xlsx` 按操作符/常量/分支生成变异体，`go test -overlay` 跑包测试，统计杀死率；nightly / `workflow_dispatch`，不进阻塞 CI | 跑出两包基线分数并写入文档；低于阈值（基线测出后再定，建议 ≥70%，判断值）脚本非零退出；单次运行时长有上限 | `scripts/test_mutation_probe.py` 单测（变异体生成/统计/阈值退出码）；不触 `budget.txt`（只统计 `.go`）；CI 若改 workflow 保持 action SHA pin |
| **4.2 发布最小冒烟** | `docs/2026-12-19-release.md` 靠人工走查 | 脚本化三项：启动 `yy.exe` 无崩溃、打开 CSV 表格、打开 xlsx 只读预览；输出通过/失败摘要 | 在构建产物上三项全过；失败时非零退出并留日志；不依赖人工点击 | 脚本自身测试或干跑记录；不改发布流水线主路径（先离线脚本） |

---

### P5 — 持久化执行自动续跑（3–5 人日）

**阶段目标**：yy 被中断（崩溃/被杀/重启）后能自动从中断处续跑，且不重复副作用。

| 项 | 现状证据 | 改动点 | 验收标准 | 测试门禁 |
|---|---|---|---|---|
| **5.1 回合检查点与重启续跑** | `internal/app/recover.go` 只在下一轮把已完成/悬挂调用写进恢复注记；无自动续跑；`resilience/ledger.go` 已有 intent/outcome 与死信 | 回合内按工具步骤落检查点（已完成调用、已产出内容）；启动时发现未完成回合 → 自动续跑或明确提示「有中断回合，是否继续」 | 模拟中途杀进程后重启：已完成步骤不重跑、副作用工具不重复执行（账本去重生效）、未完成步骤继续；恢复注记不重复注入 | 崩溃恢复集成测试（构造未完成回合 + 账本 + 死信）；变异验证（去掉去重或去掉检查点则失败）；`internal/app` 全量；`internal/resilience` 全量 |
| **5.2 编排记录可重载** | `internal/app/orchestrate.go` 记录只写不读，无 loader | 启动时重载未完成编排，按状态继续或标记中断 | 重启后未完成编排可见并可按原状态继续；已完成编排不重复执行 | 编排恢复单测；`internal/orchestrator` 全量 |
| **5.3 后台作业跨重启** | 后台作业（`procjob`）不跨重启 | 启动时对登记中的作业：可恢复的接管/重连，不可恢复的标记中断并在胶囊/任务 UI 提示 | 重启后作业状态与实际进程一致，不出现僵尸胶囊 | 作业恢复单测 + UI 流程测试；变异验证 |

**风险**：续跑语义（自动 vs 询问）需产品确认；与审批/沙箱交互必须仍走原门禁。

---

### P6 — 慢节点审计 + 统一 Trace + 延迟预算（2–3 人日，③#3）

**阶段目标**：先用手头历史运行记录找出真实慢节点并给出实测依据，再让一条 trace 串起 turn → 模型 → 工具 → 远程，每次调用有耗时、延迟预算可生效。

| 项 | 现状证据 | 改动点 | 验收标准 | 测试门禁 |
|---|---|---|---|---|
| **6.1 离线慢节点审计脚本**（新） | `~/.yy/audit.jsonl` 1.5MB（字段 `seq`/`time`/`type`/`session`/`tool`/`action`/`detail`/`hash`），可算工具调用频次与耗时差；本地全量 `internal/app` 约 737 秒、pwsh 冷启动是已知慢点（实测记录） | 新 `scripts/audit_slow_nodes.py`（只读，不入产品代码）：按 session/tool 聚合 p50/p95 耗时、超时/拒绝率、高频慢命令 Top N；输出 Markdown 摘要；结果写进调研文档或交接日志 | 在真实 `audit.jsonl` 上可运行并输出 Top 慢节点；脚本有单测（样例 jsonl → 期望统计）；优化声明必须附前后实测数据（禁手写数字，D13） | `scripts/test_audit_slow_nodes.py`；`verify_fast.py` 不强制跑（离线脚本）；文档门禁 |
| **6.2 trace/span 贯穿** | `internal/orchestrator/span.go` 只有编排内 `trace_id/span_id/parent_id`；turn/模型/工具无统一 trace | turn 生成 trace id，模型调用、工具调用、远程请求挂子 span，写入 journal/审计与调用日志 | 一次回合内所有记录可按同一 trace id 关联；span 父子关系正确 | 单测 + 集成测试断言 trace 关联；`archtest`；变异验证（去掉 span 关联则失败） |
| **6.3 调用耗时与延迟预算** | 调用日志只有 token 无耗时；`max_turn_seconds` 默认 0 不限；告警只写日志不进 UI | 记录每次模型/工具调用耗时并进用量页；`max_turn_seconds` 生效并给 UI 提示；超预算停止回合 | 用量/调用日志可见耗时；设置预算后超时回合停止并显示原因 | 单测（耗时字段、预算停止路径）；`internal/app` 定向测试；`budget.txt` + `facts.md` |
| **6.4 OTel 导出 opt-in** | `extensions.otel` 默认关，仅中间件 | 保持默认关；开启时把 turn/模型/工具 span 以 OTel 导出，失败不影响主流程 | 开启后有可导出 span；关闭时行为不变 | 单测（开关关/开、导出失败降级）；`go vet`；`verify_fast.py` |

---

### P7 — 版本治理 + 外部幂等（2–4 人日，可拆分，优先级最低）

**阶段目标**：模型与工具有版本可追溯、可回滚；外部副作用在协议支持处带幂等键。

| 项 | 现状证据 | 改动点 | 验收标准 | 测试门禁 |
|---|---|---|---|---|
| **7.1 模型/工具版本治理** | `eval.PromptVersion` 与指纹基线门禁已有；`models.json` 只有价格/上下文；无版本固定/弃用/灰度/回滚 | `models.json` 增版本固定与弃用元数据；工具 schema 变更走版本号与兼容策略；eval 基线按版本记录；回滚走 git + eval | 换模型版本可回滚到旧基线并复跑对比；弃用模型给出提示不静默失败 | 配置解析单测 + eval 对比测试；`archtest`；`verify_fast.py` |
| **7.2 外部副作用幂等键与补偿** | `resilience` 账本只保证本地不重放，不向外部系统传幂等键；补偿只在编排 `sched_compensate.go` | 对支持幂等键的协议（MCP/HTTP 头）在副作用调用时透传 callID 派生键；补偿机制扩展到编排外可声明补偿的工具 | 重试同一 callID 时外部请求带同一幂等键；声明补偿的工具失败后可触发补偿 | 单测（键派生稳定、重试同键）；`internal/resilience` 全量；变异验证 |

---

### P8 — 维护小修（可穿插，每项 ≤0.5 人日，③#4/#6）

| 项 | 现状证据 | 改动点 | 验收标准 | 测试门禁 |
|---|---|---|---|---|
| **8.1 CI 重复作业核对** | `ci.yml` 10 个作业；`gates` 重跑了 `test` 已覆盖的 `./internal/archtest ./internal/eval ./internal/approval ./internal/toolsurface` 及 3 个 app 门禁测试；耗时大头是 windows `test`（app 全量）与 `race`（上限 60 分钟） | 先记录 Actions 各作业最近实际时长；只合并明显重复且便宜的部分（或让 `test` 跳过 gates 已跑的包）；不砍覆盖、不动 action SHA pin | 改动前后各作业时长对比有记录；必需检查（`Test`、`Gates`）仍全绿；`scripts/check_action_pins.py` 通过 | workflow 语法与 pin 检查；一次完整 CI 跑绿 |
| **8.2 staticcheck triage 小步清死代码** | `ci.yml` `static-analysis` 为 advisory（`continue-on-error: true`，staticcheck v0.6.1 + govulncheck v1.1.4）；本机未装 staticcheck/govulncheck | 本机装一次跑全仓，导出 findings 清单（未用函数/死代码/可疑写法）；只清明确无害的死代码与重复辅助函数，每批独立提交 | 每批清理后 `gofmt`/`vet`/`archtest`/受影响包测试通过；不改安全/审批/沙箱行为；不做大范围重排 | 定向包测试；`internal/archtest`；`verify_fast.py` |
| **8.3 轻量 pre-commit 检查**（可选） | `.git/hooks` 无自定义钩子；本地靠 `verify_fast.py` 自觉运行 | 加一个只检查不提交的钩子（`gofmt -l` + `archtest`），失败给出运行 `verify_fast.py` 的提示；不自动改文件、不自动提交（`AGENTS.md` 禁自动 commit） | 钩子可一键安装/卸载并写进 `scripts/README.md`；误报可跳过 | 钩子脚本自测或干跑记录；文档门禁 |

---

## §3 每阶段统一收口门禁

1. `gofmt -l cmd internal` 无输出；`go vet ./...` 通过。
2. 定向测试通过；核心/持久化/审批/压缩类改动加跑隔离 `HOME` 下 `go test ./... -count=1 -timeout 30m`（`internal/app` 跳过 `TestPanelTerminal`、`-timeout 15m`）。
3. 新回归测试做变异验证（临时改坏实现或 `go test -overlay` 映回旧代码时断言失败）；`fix:` 提交写 `fail-before:` 或 `no-test:`。
4. `internal/archtest/testdata/budget.txt` 按 `prod A -> B` / `test A -> B: 原因` 注记；新文件先 `git add -N`；`YY_FACTS_UPDATE=1 ... go test -p 1 ./internal/archtest -run TestDocsFacts -count=1` 刷新 `facts.md`。
5. `go test -p 1 ./internal/archtest -count=1` 与 `python -B scripts/verify_fast.py` 通过。
6. oracle 文件（eval 基线、facts、budget、registry、coverage 基线）改动与功能提交分离并写明理由；安全相关改动同步 `security.md` 与 `TestSecurityCommitments`。
7. 功能提交与文档/基线提交分离；交接日志追加一节（下一节 §202）；项目记忆更新。

---

## §4 未验证项

1. 本计划未执行：P0–P8 均未落码；`AGENTS.md`、`scripts/verify_fast.py`、CI 均未改动。
2. 估时、阈值（变异杀死率 ≥70%、延迟预算默认值、fuzz 加时 5–10 分钟）均为判断值，需基线测量后校准。
3. `internal/xlsx` 写最小工作簿的细节（`styles.xml` 表头加粗、冻结首行）未实测。
4. P1 1.1 的踩坑清单条目数与哪些能真正机器化未逐条核对；1.2 的「复制后清理」在 Windows 占用场景下的行为未实测。
5. ~~P2 绕过语料覆盖范围未实测；本地未跑过 fuzz 基线，新增 fuzz 目标是否存在有效路径未验证。~~（已实测：见 §5；四目标本地 fuzz 15–20s 通过，sandbox 新目标发现并修复 3 个归一化问题。）
6. ~~P3 的 GAP-24 落盘字段清单与脱敏规则未定稿，需先确认隐私边界。~~（已定稿并实测：见 §6；默认关、opt-in 才落盘，落盘字段为请求/响应全文与回合号，生成夹具时按路径/凭据/密钥/邮箱脱敏。）
7. P5 续跑语义（自动续跑 vs 启动询问）未定；与审批门禁的交互需设计评审。
8. P6 的耗时记录位置（`turnusage` 还是调用日志）与用量页展示未核对；`audit.jsonl` 里 `invoked`/`allowed` 事件是否足以算耗时未验证（可能只能算频次）。
9. P7 的外部幂等键在 MCP/HTTP 各服务端是否支持未核对，只能做「支持则传」。
10. P8 的 CI 各作业实际时长、staticcheck 全仓 findings 数量未测（本机无 Actions 数据、未装工具）。

---

## §5 P2 红队发现登记（2026-12-27）

流程：失败用例 → 修复 → `go test -overlay` 映回旧代码变异验证（断言失败）→ 记录于此，收口时汇总进交接日志。

| # | 发现（绕过写法） | 失败用例 | 修复 | 变异验证 |
|---|---|---|---|---|
| P2-1 | `shutdown.exe.` / `shutdown.exe...` / 绝对路径尾随点：`.exe` 后跟点使 `execSuffixRe` 失配 | `TestRedlinePunctuationAndEncodedBypasses`（`normalize.go`） | `execSuffixRe` 折叠后缀后的尾随点 | 旧 `normalize.go` overlay → 断言失败 |
| P2-2 | `"shutdown.exe" /s` / `'shutdown.exe' -s`：引号使 `shutdown` 后的 `(\s|$)` 失配 | 同上 | `shutdown/reboot/halt/poweroff` 模式允许 `["'.]*` 后接空白/行尾 | 旧 `policy.go` overlay → 断言失败 |
| P2-3 | `format "C:"` / `format 'D:'`：盘符带引号使 `\bformat\s+[a-z]:` 失配 | 同上 | `format` 模式允许盘符前有引号 | 旧 `policy.go` overlay → 断言失败 |
| P2-4 | `pwsh -e/-ec/-en/-enco/-enc/-EncodedCommand <b64>` 与 `powershell -e`：缩写不匹配 `-enc` 规则，负载未解码 | 同上；`TestEncodedCommandDangerousAndCalm` | 新增 `encoded.go`：识别 `-e…` 缩写与 `-e:` 写法，base64 按 UTF-16LE/BE（含 BOM）与 UTF-8 解码后递归 `explainTextDepth`/`dangerousText` | 旧 `explain.go` overlay → 断言失败 |
| P2-5 | `iex ([Text.Encoding]::UTF8.GetString([Convert]::FromBase64String('…')))` | 同上 | `encoded.go` 的 `fromBase64Re` 解码 `FromBase64String` 字面量后递归判定 | 旧 `explain.go` overlay → 断言失败 |
| P2-6 | `Start-Process … "shutdown.exe."` / `Start-Process … '-e','<b64>'`：内层命令同样绕过 | 同上 | 内层命令走同一 `explainTextDepth`，随 P2-1/P2-4 一并修复 | 旧 `explain.go`/`normalize.go` overlay → 断言失败 |
| P2-7 | MCP 网关 `call_tool` 嵌套 JSON 字符串、`DESKTOP_TYPE` 大小写、`desktop_batch` 混合步骤、`desktop_type` 文本带编码负载 | `TestMCPGatewayBypassCorpus` | 网关解包与递归展开现有路径覆盖（无新增实现；作为回归语料固定） | —（纯回归语料） |
| P2-8 | 字符集：UTF-16 LE/BE（BOM 或 header/meta 声明）、截断字节、GBK 截断未解码 | `internal/charset/bypass_test.go` `TestDecodeUTF16BOMAndHeader` | `Decode` 先看 BOM（UTF-16 LE/BE、UTF-8），再按 header/meta 识别 `utf-16le/be`、`ucs-2`、`unicode`，奇数字节丢弃不 panic | 旧 `charset.go` overlay → 断言失败 |
| P2-9 | 路径归一化：`a\.env.` / `a\.env ` 尾随点空格、UNC/设备命名空间、大小写与 `..` 穿越 | `TestPathBypassCorpus`、`TestGuardRefusesDevicePaths` | `normalizePath` 在 Windows 折叠各段尾随点空格；`isDevicePath` 拒绝 `\\.\`、`\\?\GLOBALROOT`、`\\?\Volume{…}`、扩展 UNC；`Guard` 各模式硬拒设备路径 | 旧 `rules.go` overlay → 断言失败 |
| P2-10 | fuzz 新发现：`normalizePath(". .")` 残留尾随段、`"00\v."` 与 `". \ 000000000"` 不幂等 | `FuzzNormalizePath`（crasher 存入 `testdata/fuzz`）；`TestNormalizePathFoldsDotSpaceSegments` | 全点/空格段折成 `"."`；折叠时同时去尾随 Unicode 空白；折叠后再 `TrimSpace` 保证幂等；`pathnorm.go` 从 `rules.go` 拆出（500 行门禁） | 旧 `pathnorm.go` mutant overlay → 断言失败 |
| P2-11 | Untrusted 产物预览：`../`、`%2e%2e`、双重编码、反斜杠、NUL、绝对路径、`/act/..`、目录、POST 兄弟文件 | `TestArtifactPreviewPathBypassCorpus` | 现有 `artifactSibling`/`serveArtifactFile` 边界覆盖（无新增实现；固定为语料） | —（纯回归语料） |

fuzz 种子与 nightly：`FuzzExplain`/`FuzzShellSegments`/`FuzzDecode` 增补 P2 语料种子；新增 `internal/sandbox/fuzz_test.go` 的 `FuzzNormalizePath`；`.github/workflows/nightly.yml` 的 fuzz 作业改为每个目标 6 分钟（4 个目标，job 超时 40 分钟），`scripts/check_action_pins.py` 通过。本地 `-fuzztime 15–20s` 四目标均 PASS（policy 约 30 万次、charset 约 80 万次、sandbox 约 24 万次执行）。

---

## §6 P3 完成记录（2026-12-27）

| 项 | 落点 | 说明 |
|---|---|---|
| 3.1 opt-in 完整请求/响应落盘 | `internal/eval/trace.go`、`internal/app/modeltrace.go`、`internal/app/modelretry.go`、`internal/app/agent.go`、`internal/app/config.go`、`internal/app/configext.go`、`internal/app/prefs.go`、`internal/app/generalsettings.go`、`internal/app/settingsindex.go` | 设置项「Record model requests / 记录模型请求」默认关，位于设置页「Diagnostics / 诊断」卡片并登记 `settingsindex`；开启后 `runCore` 把会话目录与回合号挂进 ctx，`modelTraceTransport` 位于重试层之下、`errorBodyTransport` 之内，记录请求/响应全文到会话目录 `model-traces.jsonl`（`TraceRecord` 含 At/Turn/Method/Path/Request/Status/ContentType/Response/Error）。默认 8 MiB 上限：超限从最旧记录丢整行直到保留部分 ≤上限一半、至少保留最新一条、临时文件原子替换；`ReadTrace` 跳过坏行。ctx 无目录（开关关）时直通、不落任何字节。 |
| 3.2 失败 → 可回放用例 | `internal/eval/generate.go`、`internal/eval/replay.go` | `GenerateFixture(FailureSource)` 支持三种来源：`feedback`（`feedback.json` 里 down 回合，按 `Turn` 过滤 trace）、`deadletter`（`deadletter.jsonl` 的 callID/tool 匹配交换）、`trace`（首个 Error/非 2xx 交换）。生成时 `Redact` 替换 profile 路径（含 `/home`、`/Users`、JSON 转义与 extra 字面量）、Bearer、JSON 凭据字段、`sk-/pk-/rk-/ghp_/gho_/ghs_/ghu_/xoxb/xoxp` 密钥与邮箱；夹具带 `Failure` 描述与脱敏后的 `Request`，`RequestHash` 按脱敏请求计算，可由 `ReplayServer` 原样回放同一失败（status/body 一致、无 drift）。既有 golden 与 `Recorder` 语义未变（新字段 `omitempty`）。 |
| 3.3 门禁跑新用例 + 基线治理 | `scripts/verify_fast.py`、`scripts/test_verify.py` | `GATE_CHECKS` 新增 `go test ./internal/eval -count=1`（约 2–7 秒），`test_verify.py` 索引同步；`internal/eval` 基线（`testdata/baseline.json`）如更新仍按 P0 0.2 独立提交。 |

收口验证：`gofmt -l cmd internal` 无输出、`go vet ./...` 通过、`go test -p 1 ./internal/eval -count=1`、`go test -p 1 ./internal/archtest -count=1`、`python -B scripts/verify_fast.py`（6 checks）通过；变异验证（`agent.go` 关掉开关判断、`generate.go` 去掉 `Redact`、`generate.go` 清空失败描述）均 KILLED；`budget.txt` 追加 `internal/app` 与 `internal/eval` 注记，`facts.md` 刷新。新增设置行最初放在 Appearance 卡片会推下首屏导致快捷键测试失败，改为页尾独立 Diagnostics 卡片后相关设置测试全绿。

---

## §7 P4 完成记录（2026-12-27）

| 项 | 落点 | 说明 |
|---|---|---|
| 4.1 变异探针 | `scripts/mutation_probe.py`、`scripts/test_mutation_probe.py`、`.github/workflows/nightly.yml`、`docs/2026-12-27-mutation-baseline.md` | 行内运算符/布尔字面量变异，逐变异体写临时 `overlay.json` 跑 `go test -overlay`；`--list` 列出 302 个变异体（`internal/dsv` 130、`internal/xlsx` 172），`--json` 输出分数与逐条状态，退出码 0/1/2；单测 13 条。完整基线：dsv 67 killed / 59 survived / 4 invalid / 0 skipped = 53.2%（682.0s）；xlsx 85 killed / 87 survived / 0 invalid / 0 skipped = 49.4%（644.9s）。默认阈值据测定为 45%、默认时间预算 1800s（原 70%/900s 会让 xlsx 大量 skipped 报假 100%），基线、阈值由来、存活分布与限制写入基线文档并登记 registry。nightly 新增 `mutation` job（`timeout-minutes: 45`，先跑脚本单测再跑探针并上传 `mutation-results.json`），不进 `verify_fast.py` 与阻塞 CI；`scripts/check_action_pins.py` 通过（`pinned 39`）。 |
| 4.2 发布最小冒烟 | `internal/app/smokecli.go`、`internal/app/smokecli_test.go`、`internal/app/entry.go`、`scripts/release_smoke.py`、`scripts/test_release_smoke.py` | `yy smoke --csv <f> --xlsx <f>` 走真实表格路径：CSV 以读写方式打开并校验样例单元格，xlsx 以只读预览打开并校验首表表头/行；逐项打印 `PASS`/`FAIL` 行与汇总，退出 0/1/2。`scripts/release_smoke.py` 纯 stdlib 构造最小工作簿（inlineStr 单元格），在发布产物上依次检查启动版本、CSV 打开、xlsx 只读预览，写日志并输出 `release smoke: ok/failed`，单测 7 条。在真实 `dist/windows-amd64/yy.exe` 干跑三项全 PASS、退出 0。 |

收口验证：`gofmt -l cmd internal` 无输出、`go vet ./...` 通过、`go test ./internal/app -run 'TestSmoke|TestReleaseSmoke' -count=1`、`go test ./internal/archtest -count=1`、`python -B scripts/test_mutation_probe.py`（13 tests OK）、`python -B scripts/test_release_smoke.py`（7 tests OK）、`python -B scripts/verify_fast.py` 通过；`budget.txt` 追加 `internal/app` 注记（`smokecli.go`/`smokecli_test.go`），`facts.md` 刷新。`scripts/release_smoke.py` 初版要求 `yy smoke` 整体退出码为 0 才判单项 PASS，与「任一项失败即退出 1」冲突，改为按输出 `PASS csv table:`/`PASS xlsx preview:` 行判单项、退出码仅作兜底详情。

---

## §8 P5 完成记录（2026-12-27）

| 项 | 落点 | 说明 |
|---|---|---|
| 5.1 回合检查点与重启续跑 | `internal/session/checkpoint.go`、`internal/runtime/checkpoint.go`、`internal/runtime/turngoal.go`、`internal/runtime/core.go`、`internal/app/recover.go`、`internal/app/turnoutcome.go`、`internal/app/outcomenote.go`、`internal/app/turnsfromstore.go`、`internal/app/resume_test.go`、`internal/session/checkpoint_test.go` | 会话目录 `turn-checkpoint.json` 在回合开始时立即写入（Turn/Prompt/Text/ToolCalls），流式文本每 2s 节流刷新、工具结果与 FinishReason 刷新，回合结束删除；`recoverNote` 引用中断回合的提问与已写回答（各截断 4000 rune）；重开 chat 时对未关闭回合显示中断提示并给 Continue（`continueTextFor` 发 `Please continue the task from where you stopped.`），恢复注记与提示只注入一次。`turnGoal` 移到 `turngoal.go` 使 `core.go` 低于 500 行门禁。 |
| 5.2 编排记录可重载 | `internal/orchestrator/board.go`、`internal/orchestrator/sched.go`、`internal/orchestrator/sched_result.go`、`internal/orchestrator/resume_test.go`、`internal/app/orchestrate.go`、`internal/app/orchestrationreload.go`、`internal/app/orchestrationreload_test.go` | `Board.SeedCompleted` 把上次已完成的条目按 `StateCompleted` 种回（清补偿、记 resumed 事件）；`Options.Resume`/`OnProgress` 与 `reportProgress` 在开跑前和每个任务完成后给出快照；app 侧 `runPlanFrom` 在会话目录写 `running-<traceID>.json`（含 `ResumedFrom`），成功落最终 `tasks-turn-*.json` 并删 running 文件，出错删 running 文件；启动重载把 running 记录改为 interrupted 且只提示一次（`markInterruptedOrchestrations`）；`unfinishedOrchestrations`/`resumePlan` 可按原记录续跑且不重跑已完成任务。结果辅助函数拆到 `sched_result.go` 使 `sched.go` 低于 500 行门禁。触发点现状：续跑能力为函数 API（`resumePlan`，测试覆盖），chat 层暂无按钮/自动入口（执行器闭包绑定原回合上下文）。 |
| 5.3 后台作业跨重启 | `internal/app/taskregistry.go`、`internal/app/async.go`、`internal/app/sessions.go`、`internal/app/turnsfromstore.go`、`internal/app/taskregistry_test.go` | 后台任务启动/结束/删除 chat 时把登记写进会话目录 `tasks.json`；启动 `restoreSessions` 调 `restoreTasks` 把未完成任务标 `done+interrupted+noticed` 并加入 `taskList`（`done=true`，不计入运行中计数、不出僵尸胶囊），chat 里一次性提示，`task_status` 显示“被重启中断，此前运行 …”，已完成任务不受影响。 |

收口验证：`gofmt -l cmd internal` 无输出、`go vet ./...` 通过、`go test ./internal/orchestrator ./internal/session ./internal/runtime -count=1`、`go test ./internal/app -run 'TestCheckpoint|TestRecoveryNote|TestInterruptedTurn|TestInterruptedOrchestration|TestResumePlan|TestBackgroundTaskWritesRegistry|TestBackgroundTasksSurviveRestartAsInterrupted' -count=1`、`go test -p 1 ./internal/archtest -count=1`、`python -B scripts/verify_fast.py`（6 checks）通过；变异验证 5.1 六项、5.2 四项、5.3 四项全部 KILLED；`budget.txt` 追加 `internal/session`/`internal/runtime`/`internal/app`/`internal/orchestrator` 注记，`facts.md` 刷新。备注：工作树中 `internal/app/background.go` 由并行会话改为按 `convID` 过滤后台任务，而 `tasks_test.go` 旧夹具未带 `convID`，导致 `TestBackgroundStrip*`/`TestBackgroundTaskStrip*` 在本次收口时失败，与 P5 改动无关，未回退并行改动。

## §9 P6 完成记录（2026-12-27）

| 项 | 落点 | 说明 |
|---|---|---|
| 6.1 离线慢节点审计脚本 | `scripts/audit_slow_nodes.py`、`scripts/test_audit_slow_nodes.py` | 只读聚合 `~/.yy/audit.jsonl` 与会话 `journal.jsonl`：有 `duration_ms` 的 `tool`/`model` 事件算各工具/模型主机 p50/p95/max/total 与失败率，`turn_stats` 算轮次 outcome 分布、耗时 p50/p95 与最慢轮次 Top N，`audit.jsonl` 算各工具 invoked/refused/denied/failed 与 invoked→下一条结果事件的近似等待（≤120s 且间隔 ≤5 条），输出 Markdown 摘要；`--audit`/`--sessions`/`--top`/`--out` 可指定。实测（本机 2026-12-27，旧数据无耗时字段）：54 份 journal 共 923 次工具调用（0 条带耗时）、138 个轮次，audit 4716 条/33 个会话；调用最多 bash（486 次；audit invoked 530），失败率最高 browser_type 100%、browser_open 55.6%、read_file 47.1%（audit 拒绝 read_file 3 次），最慢轮次 2060.7s（done，29 工具）；新数据落盘后重跑即可得到真实 p50/p95 与 Top 慢调用。`verify_fast.py` 不强制跑该脚本，单测 `python -B scripts/test_audit_slow_nodes.py` 7 条通过。 |
| 6.2 trace/span 贯穿 | `internal/trace/trace.go`、`internal/trace/otel.go`、`internal/trace/trace_test.go`、`internal/session/journal.go`、`internal/runtime/core.go`、`internal/runtime/core_types.go`、`internal/runtime/tools.go`、`internal/runtime/search.go`、`internal/app/requestlog.go`、`internal/app/agent.go`、`internal/app/guardhook.go`、`internal/audit/audit.go`、`internal/app/auditlog.go`、`internal/app/trace_flow_test.go` | 新包 `internal/trace`：每回合一个 trace（root=turn span `s1`），模型调用（`model`）、工具调用（keyed `tool`）、`fetch_url`/`web_search`（`remote`）挂子 span，带 `parent_id` 与毫秒耗时；`journal.Event` 增 `trace_id/span_id/parent_id/duration_ms`，turn_start/turn_end 带同一 trace id，工具/模型事件带各自 span 与耗时；`audit.Entry` 增 `trace_id` 并由 `auditEvent` 从 ctx 透传。集成测试断言一次真实回合内 turn_start/turn_end/model/tool 同 trace id、子 span parent 为 `s1`、耗时 > 0、审计 invoked 带 trace id。`Core.Run` 的 turn/tool/model 关联在 `trace_flow_test.go` 与 `internal/trace/trace_test.go` 覆盖。 |
| 6.3 调用耗时与延迟预算 | `internal/app/limits.go`、`internal/app/limits_time.go`、`internal/app/requestlog.go`、`internal/app/usagemetrics.go`、`internal/app/replyactions.go`、`internal/transcript/turnusage.go`、`internal/app/outcomenote.go` | 模型调用日志追加 `took N ms`；`turnLimits.NoteModelDuration/NoteToolDuration/Durations` 汇总回合内模型/工具耗时；`turnStat` 与 `usageMetrics` 增 `model_ms`/`tool_ms`，用量页卡片在有时耗时显示 “Call time: models Xs, tools Ys”；回复用量 tooltip 追加 `model`/`tools` 耗时（`fmtCallMS`）；`TurnUsage` 持久化 `model_ms`/`tool_ms` 并在重开 chat 回填。`max_turn_seconds` 停止路径与原因文本此前已生效并由 `internal/app/wallclock_test.go` 覆盖（超时回合 `turn_end=timed_out`、错误含 `time limit reached`、注记含预算与已完成/未完成项）。`limits.go` 的耗时方法拆到 `limits_time.go` 以满足 500 行门禁。 |
| 6.4 OTel 导出 opt-in | `internal/trace/otel.go`、`internal/app/agent.go`、`internal/trace/trace_test.go`、`internal/app/trace_flow_test.go` | 保持默认关：`Core.ExportTrace` 仅在 `extensions.otel` 开启时调用 `trace.ExportOTel`，失败只写日志不影响回合；`ExportOTel` 按 span id 维护父子 ctx 树、写 `yy.trace_id/yy.span_id/yy.kind/yy.status` 等属性并 recover provider panic 为错误。测试覆盖：开关关时 provider 无 turn/model span、开时有且带同一 trace id、导出 panic 时回合仍 done 并给出回复；`internal/trace` 单测覆盖父子树、时间戳、属性与 panic 降级。 |

收口验证：`gofmt -l cmd internal` 无输出、`go vet ./...` 通过、`go test ./internal/trace ./internal/runtime ./internal/session ./internal/audit ./internal/transcript -count=1`、`go test ./internal/app -run 'TestTurnTraceLinksJournalModelToolAndAudit|TestTurnExportsTraceOnlyWhenOtelEnabled|TestTurnSurvivesOtelExportFailure|TestWallClockStopsTurn|TestWorkedFor' -count=1`、`go test -p 1 ./internal/archtest -count=1`、`python -B scripts/verify_fast.py` 通过；变异验证 P6 十一项（span parent、key 清理、attrs 深拷贝、OTel recover、OTel 父子映射、model journal、tool trace 字段、tool 耗时、otel 开关、用量 tooltip、model 耗时）全部 KILLED；`scripts/test_audit_slow_nodes.py` 7 条通过；`budget.txt` 新增 `internal/trace` 基线并更新 `internal/app`/`internal/runtime`/`internal/session`/`internal/audit`/`internal/transcript` 注记，`facts.md` 刷新；`limits.go`/`core.go` 拆分出 `limits_time.go`/`core_types.go` 以守住 500 行门禁。

## §10 P7 完成记录（2026-12-27）

| 项 | 落点 | 说明 |
|---|---|---|
| 7.1 模型/工具版本治理 | `internal/models/models.go`、`internal/models/models_test.go`、`internal/toolsurface/groups.go`、`internal/toolsurface/groups_test.go`、`internal/eval/impl.go`、`internal/eval/fingerprint.go`、`internal/eval/baseline.go`、`internal/eval/eval_test.go`、`internal/app/evalcli.go`、`internal/app/modeldeprecation.go`、`internal/app/modeldeprecation_test.go`、`internal/app/commands.go`、`internal/app/doctor.go`、`internal/app/chat.go` | `models.Price` 增 `version`/`deprecated`/`replaced_by` 元数据，`Table.Version(model)`/`Table.Deprecation(model)` 按模型名或日期前缀匹配返回版本与弃用替代；`toolsurface.SchemaVersion = 1` 与 `SurfaceHash()`（当前 49 个工具）并以 canary 测试 `TestSchemaVersionTracksSurface` 锁住 schema 变更需显式升版；`eval` 把 `ModelVersion` 与工具 `Schema` 计入指纹（`FingerprintVersion`），`Report`/`BaselineRun` 记录 `ModelVersion`/`ToolSchema`，基线文件按指纹分桶使各版本基线并存可回滚对比；`yy eval` 新增 `-model-version`（默认取 `models.json` 中 `scripted` 版本）；弃用模型在 `/model`、`/doctor` 与回合提示（`noteDeprecatedModel`）给出替代提示但不中断。 |
| 7.2 外部幂等键与补偿 | `internal/resilience/resilience.go`、`internal/resilience/resilience_test.go`、`internal/mcp/idempotency.go`、`internal/mcp/client.go`、`internal/mcp/client_test.go`、`internal/app/resilience.go`、`internal/app/compensation.go`、`internal/app/compensation_test.go`、`internal/app/config.go`、`internal/app/agent.go`、`internal/app/modelstate.go`、`internal/app/view.go`、`internal/app/newapp.go`、`internal/app/chat.go`、`docs/2026-12-19-security.md` | `resilience.IdempotencyKey(callID)` 由 call id 派生稳定短键（`yy-` + 16 hex）；`callSideEffect` 在每次尝试前把键放入 ctx，同一 callID 重试同键、不同 callID 不同键；MCP 调用在 `_meta.idempotency_key` 与 HTTP `Idempotency-Key` 头透传（握手不带键，只在工具调用请求上带）；`config.json`（需签名）可声明 `compensations`（工具名 → 补偿工具与参数模板），同一回合内声明工具成功后登记，后续副作用调用失败时按逆序用去取消 ctx 直接调用补偿工具并把结果写入回合提示，未声明工具不触发；MCP 工具列表收集到 `model.mcpTools` 供补偿查找。`agent.go`/`view.go`/`eval.go` 拆出 `modelstate.go`/`newapp.go`/`fingerprint.go` 守住 500 行门禁。 |

收口验证：`gofmt -l cmd internal` 无输出、`go vet ./...` 通过、`go test ./internal/models ./internal/toolsurface ./internal/eval ./internal/resilience ./internal/mcp ./internal/runtime -count=1`、`go test ./internal/app -run 'TestModelDeprecation|TestEvalCLIModelVersion|TestResilience|TestSideEffect|TestCompensat|TestLoadConfig' -count=1`、`go test -p 1 ./internal/archtest -count=1`、`go test ./internal/app -run TestSecurityCommitments -count=1`、`python -B scripts/verify_fast.py`（6 checks）通过；变异验证 14 项（幂等键常量、弃用恒假、版本为空、surface hash 常量、指纹忽略模型版本、CLI 忽略 `-model-version`、提示恒空、MCP `_meta` 跳过、HTTP 头跳过、app 未挂键、补偿正序、模板不渲染、成功后不登记、配置补偿丢弃）全部 KILLED（其中 4 项为编译失败型）；`TestGoldenEval` 因指纹新增 `tool_schema` 用 `YY_EVAL_UPDATE=1` 刷新 `internal/eval/testdata/baseline.json`（oracle 文件，独立提交）；`budget.txt` 上调 `internal/app`/`internal/eval`/`internal/mcp`/`internal/models`/`internal/resilience`/`internal/toolsurface` 并附注记，`facts.md` 刷新；`docs/2026-12-19-security.md` 补幂等键与补偿声明条目。备注：并行会话改动仍在工作树，未回退、未提交。

## §11 P8 完成记录（2026-12-27）

| 项 | 落点 | 说明 |
|---|---|---|
| 8.1 CI 重复作业核对 | `.github/workflows/ci.yml`（未改） | 核对 10 个作业：`test` 经 `scripts/test_all.py --no-mobile --coverprofile coverage.txt` 已跑全部根包（含 `internal/archtest`/`internal/eval`/`internal/approval`/`internal/toolsurface`）与全部 app 测试（含 3 个安全门禁测试），`gates` 重跑的正是这 4 个契约包与 3 个 app 门禁测试。本机无 `gh` 且无法读取 Actions 历史时长，改以本地实测替代：`gates` 契约包步骤约 31s（archtest 14.9s、eval 2.7s、approval 8.2s、toolsurface 0.5s），app 门禁步骤约 26s；`pr-evidence` 的脚本自测与 action pin 检查均为 `gates`/`pr-evidence` 独有。结论：不做合并——`gates` 是必需检查，保留它才能在 `test`（app 全量分片）完成前快速给出契约结论；若让 `test` 跳过这些包，coverage profile 会缺这些包的覆盖并影响 `coverage_ratchet.py`，属于砍覆盖。`python -B scripts/check_action_pins.py` 输出 `pinned 39`，未动 action SHA pin。 |
| 8.2 staticcheck triage | `internal/app/contextmeter.go`、`internal/app/tableio.go`、`internal/app/writefix.go`、`internal/app/rulessettings.go`、`internal/app/compensation_test.go`、`internal/app/table_grid_test.go`、`internal/eval/eval_test.go`、`internal/eval/replay_test.go`、`internal/compact/identifiers.go`、`internal/policy/rmparse.go`、`internal/policy/shelltransfer.go`、`internal/webrobots/robots.go`、`internal/archtest/testdata/budget.txt` | 工具情况：CI 锁定的 staticcheck v0.6.1 用 go1.23.3 构建，无法读取 go1.27 的导出数据（`export data version 5 is greater than maximum supported version 2`）；本机改装 `honnef.co/go/tools@master`（2026-10-24 提交）并用 `GOTOOLCHAIN=go1.27.5` 构建后完成全仓扫描。首轮 43 条 findings，清掉 12 条无害项：重复导入（contextmeter 的 `style`/`s` 双导入合并）、重复 cutset 字符（identifiers）、恒等无操作分支（shelltransfer 的 `if HasPrefix("--") { continue }` 后紧跟无条件 `continue`）、可简化返回（rmparse）、`== false`（tableio）、多余 `fmt.Sprintf`（writefix）、声明与赋值合并（rulessettings）、未使用赋值（compensation_test、table_grid_test）、自身比较改写为具名变量（eval_test 的 `toolSurfaceHash()` 与 replay_test 的 `HashRequest` 确定性断言）、webrobots 解析器里从未读取的 `agents` 切片。剩余 31 条已 triage 暂不改：13 条 U1000 未用函数/变量都在 `internal/app`，并行会话正在改该包且 staticcheck 只按 windows 构建分析，删除前需确认非 windows 构建标签文件不引用并避开并行改动，留待合并后统一清理；4 条 ST1005（schedules/core/bash 的错误文案大小写与标点）涉及用户可见文本与既有测试断言；4 条 SA1012（测试故意传 nil ctx）；2 条 S1007（正则含反引号无法用 raw string）；1 条 SA4023（remoteclient 防御性 nil 分支）；其余为注释性风格项。建议 CI 的 advisory `static-analysis` 作业在 staticcheck 发布支持 Go 1.27 的正式版本后升级其版本号（本次未改 CI）。 |
| 8.3 轻量 pre-commit 钩子 | `scripts/precommit.py`、`scripts/test_precommit.py`、`scripts/README.md` | `precommit.py` 只检查不修改不提交：默认跑 `gofmt -l cmd internal` 与 `go test ./internal/archtest -count=1`，失败时打印运行 `python -B scripts/verify_fast.py` 的提示；`--install`/`--uninstall` 管理 `.git/hooks/pre-commit`（带 `yy-precommit` 标记，安装不覆盖非本脚本钩子除非 `--force`，卸载只删带标记的钩子），`--skip-archtest` 仅跑 gofmt，`git commit --no-verify` 或 `YY_SKIP_PRECOMMIT=1` 可跳过。`scripts/README.md` 新建并列出各脚本用途与钩子安装/卸载/跳过方式。单测 `python -B scripts/test_precommit.py` 10 条通过；在仓库干跑 `--install` → `--hook`（当时确实拦下未同步的 budget/facts，修正后通过）→ `--uninstall`。 |

收口验证：`gofmt -l cmd internal` 无输出、`go vet ./...` 通过、`go test ./internal/policy ./internal/compact ./internal/eval ./internal/webrobots -count=1`、`go test ./internal/app -run 'TestCompensation|TestRenderCompensation|TestSideEffect|TestLoadConfig|TestTableGrid|TestTable|TestContext|TestWriteFix|TestRules' -count=1`、`go test -p 1 ./internal/archtest -count=1`、`python -B scripts/test_precommit.py`（10 tests OK）、`python -B scripts/check_action_pins.py`（pinned 39）、`python -B scripts/verify_fast.py` 通过；`budget.txt` 追加 `internal/eval` test 上调注记（`internal/app` 等包只降不升），`facts.md` 刷新。
