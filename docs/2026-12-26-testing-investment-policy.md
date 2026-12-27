# yy 测试投入政策提案：AI 时代加投什么、砍什么，谁来写、谁来执行

- **日期**：2026-12-26 · **状态**：`todo`（政策提案；未改任何生产代码、门禁、AGENTS.md 或 CI，仅新增本文）
- **yy 基线**：`4959ff8`（工作树含并行会话未提交改动，本提案未触碰）
- **缘起**：观点文《Unit Tests Are Dead. And That's Fine》（@e_matsyuk，2026-12-23，X Article 2135762822361432064）及中文解读（@shao__meng，2026-12-25，X 2136343510055793020）；本地存档 `C:\Users\Administrator\Desktop\单元测试已死也没关系-shuomeng-2026-12-26.md`（154 行 / 非空 94 行；下述行号均指该存档）。
- **证据等级**：文章主张 = **读文转写**（观点文，作者 Kaspresso 作者 / 测试老兵；无对照实验、无数据，属作者经验判断）；yy 现状数字 = **实测**（`docs/generated/facts.md` 与命令输出，时点 `commit.head 4959ff8`）或**代码审读**（file:line，逐条给出）；比例、阈值、阶段估时 = **判断（未验证）**。

---

## §0 结论先行

| 问题 | 提案回答 |
|---|---|
| 该不该加大投入 | **加，但不是加“测试用例数量”**。把新增测试预算的 ≥70% 投向「确定性检查（规则/门禁）→ 契约/集成 → 少量 E2E → 发布安全」四层；**压减**“方法级、堆 mock、AI 写 AI 过人不读”的单测与覆盖率填充。纯逻辑/解析器（无 IO、无 mock）单测保留在 ≤30% 内。 |
| 谁来写 | **人定 oracle（验收标准与红线），AI 写用例实现与维护**。实现 agent 与“验收”分离：同一变更里不得放宽既有断言或刷新 golden/基线/facts 来凑绿（必须单独提交、写明理由、人审）。 |
| 谁来执行 | **日常 100% 机器执行**（CI + `scripts/verify_fast.py` 每次提交全量跑，人只看摘要）；人只做四件事：审 oracle 变更、真机/发布验收、处置 flaky、决定删/豁免；AI 做失败分诊（flaky 归因、最小复现、修复提案）。 |
| 防“AI 测试幻觉”靠什么 | 五条闸门：① oracle 冻结 ② 实现 diff 与既有断言改动分离 ③ bugfix 先红后绿 ④ 关键纯包变异测试 ⑤ 指标换血（看 flaky 率 / 逃逸缺陷 / 断言删改次数 / 变异杀死率，不看用例数与覆盖率）。 |
| 一句话 | 测试从“AI 产出的代码资产”回归为“**独立于实现的 oracle 资产**”：oracle 归人，构造与执行归机器，AI 只负责写和维护用例。 |

---

## §1 缘起：文章主张摘要（观点，非实证）

| 文章主张 | 存档行号 | 性质判断 |
|---|---|---|
| 支撑单测的两大理由（质量、架构）在 AI 时代失效：模型能写对方法级逻辑；微观架构靠静态分析 + 精炼 Skills 管 | L21-L24、原文 L75-L93 | 经验判断，无数据；“架构靠确定性规则管”成立，可被 yy 的 archtest 门禁印证 |
| AI 生成大量单测没人读；agent 拿测试迁就自己的代码、随意 mock，形成危险的安全幻觉；TDD 是在浪费上下文 | L26-L28、原文 L95-L103 | 与 yy 一手经验一致（§2） |
| 保留三道防线：E2E、契约级集成测试（仅核心模块）、安全发布（feature flag + 指标告警 + 一键关停） | L30-L34、原文 L105-L115 | 方向同意；yy 是本地单用户桌面端，无云端灰度/遥测，“关停”只能落到可回滚自动更新 + 本地日志（`docs/2026-12-19-release.md:81`），契约/E2E 权重应更高 |
| 经典单测与一大半集成测试应淘汰 | L19、原文 L59 | 部分同意：该淘汰的是“mock 密集的方法级单测”；无 IO 的纯逻辑（解析器/状态机/表格）单测仍最便宜，不该砍 |

---

## §2 yy 现状证据

### 2.1 规模与运行数据（实测，时点 `commit.head 4959ff8`，2026-12-26）

| 指标 | 值 | 来源 |
|---|---|---|
| 生产文件 / 行 | 537 / 103,096 | `docs/generated/facts.md` |
| 测试文件 / 行 | 424 / 87,789 | 同上 |
| **测试行 / 生产行** | **≈ 0.85**（计算 87,789 ÷ 103,096） | 同上（推算） |
| 测试函数 | 1,813（约每 57 行生产代码 1 个） | 同上 `tests.funcs` |
| 已知 flaky | 4 条（FLK-01…04，如 Windows `t.TempDir()` 清理竞争、UI 帧文本异步） | [`2026-12-26-flaky-tests.md`](2026-12-26-flaky-tests.md)；`scripts/flaky_rerun.py` |
| facts 漂移 | 本会话实测 `TestDocsFacts` 两次红（`prod_lines 101,975 → want 101,995`、`test_lines 86,927 → want 86,930`），随后被并行会话刷新到上表数字 | 本会话 `go test ./internal/archtest -run TestDocs` 输出（实测） |

> 测试/生产行比 0.85 与文章“半个代码库是测试”的描述同量级；数字随并行会话变动，引用时以当日 `facts.md` 为准。

### 2.2 已有的“确定性门禁”资产（代码审读）

| 机制 | 位置（file:line） | 性质 |
|---|---|---|
| 文档门禁 D0–D14（registry/反向覆盖/命名/README 索引/topic+as_of/链接/只追加/facts 一致/禁手写数字/归档分类） | `internal/archtest/docs_test.go:86-536`（10 个 `TestDocs*`） | L0 确定性规则 |
| 生产文件 ≤500 行、超限须 allowlist | `internal/archtest/archtest_test.go:19`、`:128` | L0 |
| 行预算与注记（`prod A -> B` / `test A -> B: 原因`）、新包基线、依赖方向 | `internal/archtest/archtest_test.go:227`、`:275`、`:372`；`internal/archtest/testdata/budget.txt` | L0 |
| 安全承诺锚点 / 工具面预算 / 产品纪律门禁 | `internal/archtest/product_discipline_test.go:18`、`toolsurface_gate_test.go:95`；`scripts/verify_fast.py:35-39`（`TestDefaultSurfaceBudget`、`TestToolSurfaceMatrix`、`TestSecurityCommitments`） | L0 + L2 |
| facts 自动生成，仅 `YY_FACTS_UPDATE=1` 时改写 | `internal/archtest/facts.go:23-24`、`docs_test.go:434` | oracle 冻结雏形 |
| golden eval 基线，仅 `YY_EVAL_UPDATE=1` 时记录 | `internal/app/eval_flow_test.go:89,137-140`、`internal/eval/testdata/baseline.json` | L2 契约 + oracle 冻结雏形 |
| 提交前验证命令（gofmt / vet / archtest / verify_fast） | `AGENTS.md:18-25`、`scripts/verify_fast.py:24-30` | L0 |
| CI：windows/linux/mobile 测试 + `-coverprofile` + Coverage ratchet + gates + race job | `.github/workflows/ci.yml:17-160`、`scripts/coverage_ratchet.py`、`scripts/coverage_baseline.json` | 执行层（机器） |
| **新回归测试必须做过变异验证**（临时改坏实现或 `go test -overlay` 映回旧代码时断言失败） | `AGENTS.md:28` | 已有约定，**无机器检查、无记录** |
| 发布自动回滚（新版本异常时恢复旧 `yy.exe`） | `docs/2026-12-19-release.md:81` | L4 发布安全 |

### 2.3 缺口（对照 §3 四层）

| # | 缺口 | 证据 | 严重度 |
|---|---|---|---|
| G1 | **实现与验收同手**：没有任何机器检查阻止同一提交/同一会话里 agent 既改实现又删改既有测试断言、重录 golden/baseline/facts（`AGENTS.md` 只有“单独提交、写明理由”的流程约定；`verify_fast.py` 不检查 diff 构成） | `scripts/verify_fast.py:24-39`、`AGENTS.md:33-36` | 高（正是文章说的“拿测试迁就代码”） |
| G2 | **“先红后绿 / 变异验证”只靠自觉**：`AGENTS.md:28` 写了规则，但没有失败测试先行或变异验证的任何留痕 | `AGENTS.md:28` | 中 |
| G3 | **覆盖率棘轮只看涨不看“测试是否会被打红”**：`coverage_ratchet.py` 防下降，但 AI 可用无 oracle 的测试填数，棘轮无法区分 | `scripts/coverage_ratchet.py:2-10`、`ci.yml:49-50` | 中 |
| G4 | **无 flaky 率与断言删改次数统计**：flaky 只有 4 条清单与重跑脚本，无按周比率；无“既有断言被删除/弱化”的计数 | `2026-12-26-flaky-tests.md`、`scripts/flaky_rerun.py` | 中 |
| G5 | **D11/facts 类 oracle 被频繁触碰**：并行会话下 facts/budget 漂移常红（§2.1 实测两次），说明 oracle 更新入口虽已收口到 env 开关，但缺少“谁在什么上下文刷新的”留痕与提交前本地兜底 | 本会话实测；`facts.go:24`、`eval_flow_test.go:137` | 中 |
| G6 | **E2E 依赖人肉真机走查**：桌面端关键路径（自动更新、沙箱、托盘、多窗口）无脚本化真机冒烟；发布验收靠人 | `AGENTS.md:27`、`docs/2026-12-19-release.md:94-96`（手动验收记录） | 中 |

---

## §3 政策提案

### 3.1 投入结构（钱和人往哪放）

| 层 | 投入方向 | 谁定标准 | 谁写 | 谁执行 | yy 落点（现有 → 新增） |
|---|---|---|---|---|---|
| **L0 确定性检查**（lint / vet / archtest / 命名 / 预算 / 依赖方向 / docs 门禁） | **加投（最划算，一次性规则复利）** | 人定规则 | 规则人写；AI 修违规 | CI 每次跑 | 现有 D0–D14、budget、verify_fast → 新增 G1/G4 的机器检查（§3.3） |
| **L1 纯逻辑单测**（无 IO、无 mock、oracle 可穷举） | **保持/选择性加（≤30% 新增测试预算）** | 人给边界清单 | AI 生成 + 独立会话审查 | CI | 现有 `internal/dsv`、`internal/xlsx`、`internal/archtest` → 试点变异测试（§3.3 ④） |
| **L2 契约/集成测试**（模块契约、工具契约、golden eval） | **加投** | 人写/人签契约与 golden | AI 在契约下补场景、对拍、夹具 | CI | 现有工具面/schema 预算、golden eval → 契约清单化（每契约注明 owner 与 oracle 文件） |
| **L3 E2E（关键用户路径）** | 保持“少而关键”，尽量脚本化；“无头 UI 测试”与“真机验收”分开记 | 人列关键路径与验收项 | AI 写脚本与夹具；人补真机清单 | 机器跑无头；人做真机验收 | 现有 `ui.NewTester` 无头测试 + Windows 实机走查清单 → 补 release 冒烟脚本（§3.5 P4） |
| **L4 发布安全**（回滚/开关/日志/告警） | **加投** | 人定回滚与开关策略 | AI 写体检/冒烟脚本 | CI + 发布人演练 | 现有 `release.md:81` 自动回滚 → 发布前冒烟与回滚演练记录化 |
| **压减项** | 方法级 mock 单测、无人读的覆盖率填充、实现细节快照、为凑棘轮的测试 | — | — | — | 判据：去掉 mock 就测不了，或删掉它没有任何用户可见行为/不变量会失守 |

**预算口径（建议，判断值）**：新增测试投入 ≥70% 放 L2+L3+L4，≤30% 放 L1；**测试/生产行比不高于现状 0.85**（新增大块测试必须附一行“oracle：对应哪条用户行为/不变量”，写不出就删）；L0 规则尽量复用一个门禁文件（`internal/archtest`），不新增规则引擎。

### 3.2 谁来写、谁来执行（角色矩阵）

| 角色 | 负责 | 明确禁止 |
|---|---|---|
| 人（owner / 评审） | 写验收标准（Given/When/Then）与红线 oracle（golden / 预算 / 安全规则 / registry）；决定删或豁免测试；发布验收与回滚演练 | 不写琐碎用例实现 |
| 规格 / 规划 agent | 从需求 / issue / bug 出验收清单与边界枚举（**人审后生效**） | 不得把“实现现状”反向写成规格 |
| 实现 agent | 写实现 + **新增**测试；自己新增的回归测试必须按 `AGENTS.md:28` 做变异验证并写明方式 | **不得在同一变更里放宽既有断言、改 golden/baseline/facts/budget/registry 来凑绿**；要改必须单独提交、写明理由并人审 |
| 对抗 / 审查 agent（不同模型、不同上下文；只给 spec 与 diff，不给实现思路） | 写反例测试、边界枚举；抽查“把这些断言删掉/改坏后测试是否还红” | 不得看实现后照着实现写测试 |
| CI / 机器（`ci.yml` + `verify_fast.py`） | 每次提交全量执行、flaky 统计与重跑、报告摘要 | — |
| AI 分诊 | flaky 归因、最小复现、修复提案、失败归档 | 不得自行把失败标成“已知 flaky”结案（沿用 `2026-12-26-flaky-tests.md` 的登记口径） |
| 发布人 | 真机 / 手动 E2E 走查、回滚与开关演练 | 不用“几千条生成单测”代替真实可用性验证 |

### 3.3 五条闸门（能机器化的写“落法”，不能的写流程约定）

| # | 闸门 | 具体规则 | 建议落法（尚未实现） | yy 现状 |
|---|---|---|---|---|
| ① | **oracle 冻结** | golden / baseline / facts / budget / registry / allowlist / coverage 基线只能人改：改这些文件的提交必须显式带人工审批（或 label），且同一提交不得混入实现改动 | CI / `verify_fast.py` 扫描 `git diff --name-only`：命中 `internal/eval/testdata/baseline.json`、`docs/generated/facts.md`、`internal/archtest/testdata/budget.txt`、`docs/registry.json`、`scripts/coverage_baseline.json` 时要求环境变量/PR label 或独立提交；`YY_FACTS_UPDATE` / `YY_EVAL_UPDATE` 仅在人审时使用 | 已有 env 开关（`facts.go:24`、`eval_flow_test.go:137`）；无审批检查 |
| ② | **实现 diff 与既有断言改动分离** | 同一提交里修改非测试生产代码 + 修改/删除既有 `*_test.go` 中的断言 ⇒ 拒绝（新增测试文件或新增测试函数放行）；确需改旧断言时拆成独立提交并写明“旧断言为什么错” | `scripts/verify_fast.py` 增一步 `changed_assertions`：解析 `git diff -U0`，对既有 `_test.go` 统计被删的 `t.Error*/t.Fatal*/assert/expect` 行与 golden 常量行，命中即提示并要求 `ALLOW_TEST_EDITS=1`（或 CI label `tests-changed`） | 无 |
| ③ | **bugfix 先红后绿** | 每个 `fix:` 提交必须带一个“在旧代码上会失败、在新代码上通过”的测试，并在提交信息写 `fail-before:` 一行（怎么验证的：overlay / 临时回退 / 手抄旧实现）；无测试的修复必须写明“无法测试”的原因 | 轻量：`git log` 检查 `fix:` 提交含 `_test.go` 或 `fail-before:`/`no-test:` 标记；或靠人工评审清单（20 个抽样/月） | `AGENTS.md:28` 有规则，无留痕 |
| ④ | **关键纯包变异测试** | 对无 IO 的叶子包（先 `internal/dsv`、`internal/xlsx`，后续 `internal/archtest` 规则本身不做）跑变异探针：随机/按操作符改坏实现（取反比较、改常量、删分支），统计“测试变红”的比例（mutation score）；目标基线测出后再定（建议 ≥70%，判断值） | 新脚本 `scripts/mutation_probe.py`：`go test -overlay` 映射变异体（沿用 `AGENTS.md:28` 的 overlay 思路）→ 跑包测试 → 统计杀死率；`workflow_dispatch` / nightly，不进阻塞 CI | 无；`AGENTS.md:28` 只要求“新回归测试手动做过变异验证” |
| ⑤ | **指标换血** | 不以用例数、覆盖率、测试行数为目标（coverage 棘轮保留为“不下降”地板，不作为考核）；改为按周看：flaky 率、逃逸缺陷数、红灯→恢复时长、既有断言被删改次数、变异杀死率、带失败测试的 fix 比例 | `scripts/flaky_report.py`（从 CI 重跑记录/`flaky_rerun.py` 汇总 flaky 率）+ ②的断言改动计数 + ④的变异分数，输出到 `docs/` 或 CI summary | 仅 flaky 清单 4 条与覆盖率棘轮 |

### 3.4 分层所有权（谁可以自主，谁必须人签）

| 所有权 | 范围 | 自主方 | 人工介入 |
|---|---|---|---|
| AI 可较自主 | 叶子纯包的单测新增（`internal/dsv`、`internal/xlsx`）、夹具、边界枚举 | 实现 / 审查 agent | 仅抽查变异验证方式 |
| 必须人签 | 核心契约与 golden/eval 基线、安全承诺锚点（`TestSecurityCommitments`）、预算/facts/registry/allowlist、发布与回滚演练 | — | 人审 + 独立提交 |

### 3.5 不做什么（防走极端）

1. 不搞“全员 TDD 循环”，也不**一刀切删除**现有测试；先按 §3.1 压减项判据逐包清理（如无 mock 不能活的单测、只为棘轮的测试），清理本身单独提交。
2. 不追覆盖率百分比；`coverage_ratchet` 只当地板，不把“新测试数”当 KPI。
3. 不把 E2E 或发布安全当唯一依赖——yy 是本地桌面端，没有云端灰度与遥测，契约测试与 L0 规则不可省。
4. 不让 AI 改写 oracle（golden/facts/budget/registry/安全锚点）后自我宣布通过。
5. 不在提案阶段改 `AGENTS.md`、`verify_fast.py`、CI：本提案只给方案与落地拆分（§4），任何落码需另行确认。

---

## §4 落地拆分（建议按阶段，均未执行）

| 阶段 | 内容 | 文件 | 估工作量 |
|---|---|---|---|
| P1 约定先行（纯文档） | `AGENTS.md`「验证命令」下增 3 条测试改动规则（②③ 的流程版）+ 引用本文；本文状态改 `active` | `AGENTS.md`（+~6 行）、本文件状态字段 | 0.5 小时（估） |
| P2 机器闸门（① ②） | `scripts/verify_fast.py` 增 `oracle_files` 与 `changed_assertions` 两步；`scripts/test_verify.py` 补单测；CI `ci.yml` gates job 复用 | `scripts/verify_fast.py`、`scripts/test_verify.py`、`.github/workflows/ci.yml`（gates job 调用 verify_fast 时） | 生产 ~120–180 行 + 测试 ~100–150 行；0.5–1 人日（估） |
| P3 变异试点（④） | `scripts/mutation_probe.py`（overlay 变异体）+ `scripts/test_mutation_probe.py`；先对 `internal/dsv`、`internal/xlsx` 出基线分数；nightly / `workflow_dispatch` 手动作业 | 新脚本 ~180–260 行 + 测试 ~120 行 | 1–1.5 人日（估） |
| P4 度量与 flaky（⑤） | `scripts/flaky_report.py` 从重跑记录汇总 flaky 率；CI summary 增加“断言被删改次数 / fix 带测试比例”周报（先离线脚本，后接 CI） | 新脚本 ~120–180 行 | 0.5–1 人日（估） |
| P5 发布冒烟（L3/L4，可后置） | Windows 发布前冒烟清单脚本化（启动/打开 CSV/打开 xlsx/自动更新回滚演练留痕） | 待定（先手工清单转脚本） | 估 1 人日 |

> 门禁：新 Go 生产文件 ≤500 行且不入 allowlist（`internal/archtest/archtest_test.go:19`）；新 Python 脚本不触 `budget.txt`（只统计 `.go`），但 `scripts/test_verify.py`、`scripts/test_flaky_rerun.py` 已有脚本测试先例；CI 若改 workflow 需保持 action SHA pin（`ci.yml:147`）。

---

## §5 验收指标（提案生效后按周看；基线为 2026-12-26 现状）

| 指标 | 基线（现状） | 目标（建议，判断值） | 数据来源 |
|---|---|---|---|
| 测试/生产行比 | ≈0.85（87,789 ÷ 103,096） | 不再上升（新增大块测试须写 oracle 对应行） | `facts.md` |
| 已知 flaky 条数 / flaky 率（失败 run ÷ 总 run） | 4 条；比率未统计 | 条数清零；比率 ≤0.5% | `2026-12-26-flaky-tests.md`、CI 重跑统计 |
| 既有断言被删改次数（周） | 未统计 | 全部有 `ALLOW_TEST_EDITS` 记录与独立提交说明 | P2 检查输出 |
| `fix:` 提交带失败测试比例 | 未统计 | ≥90%（抽样 20 个/月，其余写 `no-test:` 原因） | `git log` + 抽样 |
| `internal/dsv` / `internal/xlsx` 变异杀死率 | 未测（无基线） | 测出基线后 ≥70% | P3 脚本输出 |
| facts/budget 类 D11 漂移红灯 | 本会话实测 2 次（并行会话） | 0 次进入主干（提交前本地 `verify_fast.py` 兜底） | `go test ./internal/archtest` 结果 |
| D0–D14 文档/架构门禁 | 全绿（除并行改动导致的 D11 临时漂移） | 保持全绿；D11 失败先归因不先刷 | `internal/archtest` |

---

## §6 未验证项

1. **本提案未执行**：P1–P5 均未落码；`AGENTS.md`、`scripts/verify_fast.py`、`ci.yml`、`coverage_ratchet.py`、`flaky_rerun.py` 均未改动。
2. **比例与阈值是判断值**：70/30 预算、≤0.85 行比、flaky ≤0.5%、变异杀死率 ≥70%、fix 带测试 ≥90% 均无本地实验依据，需在 P3/P4 测出基线后再校准。
3. **文章为观点文**：无数据、无对照实验；“模型达到中级工程师水平所以方法级逻辑错误很少”未被独立验证，本文只借用其“AI 测试幻觉”与“契约/E2E/发布安全优先”的框架。
4. **变异探针成本未测**：`go test -overlay` 逐变异体重编译的耗时、可变异体数量、对 `internal/app`（UI 测试慢）是否可行均未评估；P3 只覆盖无 IO 叶子包。
5. **flaky 率数据源未核对**：`flaky_rerun.py` 现有的重跑输出格式与 CI 日志归档位置未核对，P4 需按实际格式适配。
6. **CI 细节只做了关键字审读**：`ci.yml` job 结构与步骤名从 `ci.yml:17-160` 读到，但未实际跑过 CI；新增检查是否拖慢 `verify_fast.py` 未测。
7. **覆盖率棘轮的实际门禁值**：`scripts/coverage_baseline.json` 内容未逐包核对，仅知 `coverage_ratchet.py:2-10` 语义为“不得下降”。

---

## §7 下一步（回数字即可）

1. P1：先只改文档——`AGENTS.md` 加测试改动三条规则 + 本文状态改 `active`。
2. P2：落 `verify_fast.py` 的 oracle 冻结与“既有断言改动分离”检查 + 单测 + CI 接线。
3. P3：落 `mutation_probe.py`，对 `internal/dsv`、`internal/xlsx` 先测变异杀死率基线。
4. P4：落 `flaky_report.py` 周报（flaky 率 + 断言删改次数 + fix 带测试比例）。
5. 先做基线测量（不改代码）：抽 20 个最近 `fix:` 提交人工算“失败测试先行”比例 + 手工对 `internal/dsv` 做 10 个变异体。
