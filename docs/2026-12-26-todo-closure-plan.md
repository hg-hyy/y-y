# yy 收口与下一阶段开发计划（P0–P6 重排版）

- **修订日期**：2026-12-26（替换原 2026-12-26「批次 0–5」版）
- **代码基线**：`572d83f`（`origin/main` 已快进到该提交；`mygo.json` 为 `0.2.2`，本地与 GitHub 远端最新 tag 均为 `v0.2.1`，`v0.2.2` **尚未发布**）
- **工作区现状前提**：工作区有已完成并验证通过的「第三方安全审查修复」未提交改动（对应 `2026-12-24-handover-log.md` 工作区草稿 §174、`2026-12-24-handover.md` 草稿第 49 条），以及并行研究任务留下的未跟踪 `outputs/`。本计划**不把 `outputs/` 纳入任何提交**。
- **输入依据**：`docs/registry.json` 中 6 份 `todo` 上游文档（`2026-12-25-table-panel-plan.md`、`2026-12-24-gap-list-and-plan.md`、`2026-12-24-remaining-work-plan.md`、`_archive/implemented/2026-12-24-teststudio-hardening-plan.md`、`2026-12-24-memory-retrieval-evaluation.md`、`2026-12-19-agent-desktop-integration-plan.md`）、`2026-12-24-handover.md` §3、`alma-vs-yy-code-research-2026-12-26.md` 交叉验证结论，以及当前源码实测。
- **状态**：代码与自动化部分已完成——P0–P6 全部实现、测试与预算/文档均已本地提交；P4+P5 全量测试退出 0，覆盖率棘轮 46 包在不降原基线下退出 0，修复三项基线抖动后的最终全量 `go test ./...` 退出 0（提交 `c4d85fb`）。统一推送 `origin/main` 后线上 CI 结果追加到 handover-log。仍需人工项：非作者安全评审、v0.2.2 真机走查与打 tag 发布确认、E6 VM 破坏性实测、手动 dispatch nightly `app-stability`。
- **排序原则**：先落盘已验证的安全修复并过线上 CI 与人审 → 低成本发布门禁加固（E2、E3）→ 冻结范围发布 v0.2.2 → 用户已确认的表格面板 → 合并后的压缩证据批（MEM-02 + alma `<identifiers>`）→ 记忆词面检索与轻量可见性 → 定向工程债与安全增强。重型重构、未校准的多 Agent 编排和高成本 LLM/向量基础设施继续后置。

---

## 总览

| 阶段 | 阶段目标 | 主要改动面 | 预估规模 | 是否触发核心纪律关注点 |
|---|---|---|---|---|
| **P0** | 安全修复独立落盘并过线上 CI；登记状态与根规则文档对齐 | 安全修复提交（不含 `outputs/`）；随后纯文档批次改 `registry.json`、`docs/README.md`、上游进度块、根 `AGENTS.md` | 安全批已就绪；文档批纯 Markdown | 安全路径为 HIGH 风险需人审；根 `AGENTS.md` 进 trusted `<context>`（不进 `yy.md`） |
| **P1** | E2 Actions SHA pin + E3 `cmd/yy` 黑盒冒烟 + 0.2.2 变更日志核对 | 4 个 workflow、`check_action_pins.py`、自测、`cmd/yy/main_test.go`、CHANGELOG | Python ~180 / Go test ~150 | `.github/` 属 HIGH 风险路径；不动模型面与默认组 |
| **P2** | 冻结范围发布 v0.2.2（R1–R5） | 本地 release 构建、GitHub CI 核对、真机分级走查、打 tag、Release 与记录回填 | 以人工/线上核对为主 | 不改代码模型面；发布配置与 tag 由用户确认 |
| **P3** | 表格面板 spike + `internal/dsv` + 右栏表格 tab（用户已确认需求） | 新包 `internal/dsv`、`internal/app/table*.go`、`panel.go`、`platform/window.go` | 生产 ~1,300–1,700 行 / 测试 ~900–1,300 行（方案估） | **外壳密度轴**：新页签需论证为何现有入口放不下；不改工具面 |
| **P4** | 压缩证据合并批：MEM-02 锚点与 compact 事件 + alma `<identifiers>` | `internal/compact`、`internal/app/compactrun.go` 及调用点 | Go prod ~130 / test ~320（估） | **模型可见压缩提示词**：七段标题与 `yy.md` 不变，不进 `PromptVersion` 哈希 |
| **P5** | 记忆词面检索/排序升级 + 记忆关闭可见性提示（`inject_index` 可选后置） | `internal/memory/index.go`、`gate.go`、设置页提示 | Go prod ~150 / test ~280（估） | 默认记忆组仍关，`TestProductCoreGate` 不受影响；非默认 `<memory>` 排序变化需审计说明 |
| **P6** | 定向覆盖率（`runtime`/`transcript`）、E1 轻量版、E6 沙箱 VM 实测；GAP-08 单独立项评估 | 测试文件、`coverage_baseline.json`、轻量 CI 脚本、`flaky-tests.md` | 测试与脚本为主 | GAP-08 触碰核心网页工具结果/description，单独立项审计，不默认并入本批 |

> 编号与 handover 规则：**不预占固定 § 号或列表序号**。每个执行批次在写入时读取 `docs/2026-12-24-handover-log.md` 当前最大节号 **+1** 顺延（安全修复工作区草稿已占 §174，其正式提交前若远端无新增则沿用 §174），`docs/2026-12-24-handover.md` 列表取当前下一空闲序号并同步头部与尾部的 `§1–§N` 指针。原计划的「批次 0–5 固定写 §174–§179 / 第 49 条」作废。

---

## P0：安全修复落盘与登记对齐（前置必做）

### P0-a 安全修复独立提交并过线上 CI（最高优先）

**目标**：把已在隔离环境全量验证通过的安全修复从工作区独立落盘，不混入后续计划或文档改动，借线上 CI 补本机缺失的 `-race` 与 Linux 实跑验证。

**步骤**
1. 核对工作区安全修复文件清单与 `docs/2026-12-19-security.md`、`CHANGELOG.md` 三件套、`budget.txt`、`facts.md`、`2026-12-24-handover.md`/`2026-12-24-handover-log.md` 中已有的安全批草稿；确认 `go test ./... -count=1 -timeout=30m`、`verify_fast.py`、`archtest` 结果仍有效（若在 `572d83f` 后未再改 Go 代码，可引用最近全量结果并在提交说明注明基线快进）。
2. 单独提交安全修复相关文件：**严禁 `git add -A` 或 `git add .`**，显式列出安全批文件；排除未跟踪的 `outputs/`、本计划文档、`docs/registry.json` 和 `docs/README.md`（本计划的三处写回留在 P0-b 或独立文档提交）。
3. 推送到 `origin`（`https://github.com/hg-hyy/y-y.git`；当前仓库**没有**旧文档假设的 `github` 远端）。若走 PR 路径，按 `Product discipline audit` 模板完整填写，因触及 `internal/policy`、`internal/approval` 和 `internal/archtest` 预算文件属 `scripts/auto-pr/risk_tier.py` 的 **HIGH** 规则，必须取得作者以外的人审批（对应 `2026-12-24-handover.md` §3.5 的安全策略非作者人审）。
4. 在 GitHub Actions 核对 `Test`、`Gates`、`Test (linux-amd64)`、`Mobile module`、`Race detector`、`Build`、`Cross-build` 全绿；手动 dispatch 一次 Nightly 跑 race / fuzz / govulncheck。本机当前 PATH 与默认 scoop 路径均未找到 `gcc`/`clang`，不以本地未跑 `-race` 冒充已验证。

**验收**
- 安全提交不含 `outputs/` 或本计划重排文件；线上 CI 上述阻塞作业全绿。
- 安全策略与承诺测试经非作者复核；若人审要求改动，单独小提交并复跑定向安全包测试。

### P0-b 登记状态与规则文档对齐（纯文档，对应原批次 0 + GAP-14 精简版）

**改动点**
1. `docs/registry.json`：把 `_archive/implemented/2026-12-24-teststudio-hardening-plan.md` 的 `status` 由 `todo` 改为 `implemented`（保留真实提交 `as_of` `da0178f`）；同步把 `docs/README.md` 中该行从「计划（todo）」表移到「对比与设计（active/implemented）」表并改为 ✅（反引号文件名保留，D6/D7 才绿）。
2. 三份上游 `todo` 文档只加「进度（2026-12-26）」块、保持 `status: todo`：
   - `2026-12-24-gap-list-and-plan.md`：已落地 GAP-01～06、09、10、12、13、15；部分 GAP-11（锚点/事件与本计划 P4 合并）；未落地 GAP-07（P5 可见性部分）、08、14（P0-b 根规则文档部分）、16–22；GAP-23～26 有意不做。
   - `2026-12-24-memory-retrieval-evaluation.md`：MEM-01/03/04 已完成；MEM-02 待 P4 合并批；MEM-05 的可见性提示在 P5、`inject_index` 裁剪为可选；MEM-06 未做、按需。
   - `2026-12-24-remaining-work-plan.md`：记录修正后的远端事实（`origin` 即 GitHub `hg-hyy/y-y`，无 `github` 远端）；E1 轻量余项在 P6；E2/E3 在 P1；E4 定向部分在 P6；E5 继续长期后置。
3. 根目录新建精简 `AGENTS.md`（≤80 行）：只写产品定位一句话、必读相对链接（`docs/2026-12-19-product-discipline.md`、`docs/2026-12-24-handover.md`）、本机实际可跑的验证命令（`scripts/verify_fast.py`、定向包测试、`go vet`）与禁改边界（不默认新增工具/组、不改 `yy.md`、安全审批代码须人审、不替用户 commit）。`/init` 模板本轮不改，避免扩大 P0 面。

**产品纪律与门禁说明**
- 根 `AGENTS.md` 只在目录受信任时进入首条 `<context>` 项目指令（`prompt.Context.ProjectFiles`），**不改 `yy.md` 或 `PromptVersion` 哈希**；但它在 `risk_tier.py` 的 HIGH 规则中，且属纪律文档的「文档/上下文承诺」，PR 路径需非作者审批。
- 纯文档批运行 `go test ./internal/archtest -count=1`（D0–D13）与 `python -B scripts/verify_fast.py`；`TestProductCoreGate` 应保持绿。

---

## P1：发布前低成本工程加固（E2 SHA pin + E3 CLI 黑盒）

**目标**：第三方 action 不随 tag 漂移；发布二进制入口从 0% 覆盖率变为有黑盒冒烟保护；0.2.2 发布说明完整。

**改动点**
1. **E2 SHA pin**：用 `git ls-remote https://github.com/actions/<repo> 'refs/tags/vN*'` 现取带 `^{}` 的 peeled commit SHA（不写死历史查到的 SHA），把当前 33 处 `uses:` 改为 `uses: actions/<repo>@<40位SHA> # vX.Y.Z`（`ci.yml` 22、`framework-check.yml` 2、`nightly.yml` 6、`release.yml` 3）。新增纯 stdlib 脚本 `scripts/check_action_pins.py`：扫描 `.github/workflows/*.yml` 的 `uses:`，`@` 后非 40 位十六进制即打印 `file:line` 并退出 1，`./` 本地路径放行。在 `scripts/auto-pr/test_scripts.py` 增自测（合法 SHA、`@v4`、39 位、`./local`）。在 `ci.yml` 的 `gates`（windows runner）加一步 `python scripts/check_action_pins.py`（用 `python`，不是 `python3`）。dependabot 保持现状。
2. **E3 `cmd/yy` 黑盒测试**：新增 `cmd/yy/main_test.go`，用 `go build` 出的临时二进制跑不依赖外部模型/网络/桌面的入口：`--version` 输出含 `0.2.2`、未知子命令/非法参数非 0 退出、`mcp list`（隔离 `HOME`/`USERPROFILE`/`APPDATA` 到临时目录）等；断言退出码与 stdout/stderr 关键字段。测试通过后把 `yy/cmd/yy` 在 `scripts/coverage_baseline.json` 的基线按实测覆盖率上调（不回退、不写假数字）。
3. **0.2.2 CHANGELOG 核对**：确认 `CHANGELOG.md` 的 `## 0.2.2` 小节已覆盖工作树、搜索、后台任务、资料库、第三方安全审查修复、任务队列、输入框单按钮与工具预算档位；执行 G7：`cmp CHANGELOG.md internal/app/changelog.md` 必须无差异，且 `internal/app/changelog.zh.md` 含同一 `0.2.2` 中文小节（**注意：`changelog.zh.md` 不要求与英文文件逐字节相等**，修正原批次 5 表述）。

**测试与门禁**
- `python scripts/check_action_pins.py` 输出 `pinned 33` 且退出 0；探针把一处改回 `@v4` → 退出 1 并指出文件行 → 还原回 0。
- `python -c "import yaml,sys; [yaml.safe_load(open(f,encoding='utf-8')) for f in sys.argv[1:]]" .github/workflows/*.yml`、`python -B scripts/auto-pr/test_scripts.py`、`python -B scripts/test_coverage_ratchet.py` 全通过。
- `go test ./cmd/yy -count=1` 全绿；`go test ./internal/archtest -count=1` 与 `verify_fast.py` 通过。
- 产品纪律审计：`.github/` 与脚本门禁属 HIGH 风险路径，若走 PR 需非作者审批；不改 `toolsurface`、`yy.md`、存储或协议，结论 `admit`。无 Go 生产代码改动，不强制跑本地全量；push 后线上 CI 必须绿。

---

## P2：冻结范围发布 v0.2.2（R1–R5，用户决策门）

**目标**：结束 `0.2.2` 版本号自 2026-12-23 起长期挂起不发的问题，让安全修复和已积压功能到达真实用户；发布前不再往 v0.2.2 塞新功能。

**步骤与验收**
1. **R1 本地核对**：确认 `mygo.json` `version == "0.2.2"`；跑 `release.cmd 0.2.2 -notest` 生成安装包、免安装 zip/tar、带签名的 `update-windows-amd64.json`、`install.ps1`、`SHA256SUMS`；核对 `yy.exe --version` 输出 `yy 0.2.2`。
2. **R2 线上 CI**：P0/P1 推送后核对 GitHub Actions 10 个左右既有作业（含 `Gates` 的 pin 检查）全绿，分支保护必需检查仍为 `Test (windows-amd64)` 与 `Gates (windows-amd64)`；手动 dispatch Nightly 确认 race / fuzz / govulncheck 三作业有结论。
3. **R3/R4 真机分级走查**（把新 `yy.exe` 放在工作区外、普通桌面权限启动；解除 SmartScreen 锁定或用安装包）：
   - **发布阻塞级（必须 PASS 或修复后重测）**：远端配对/审批/吊销与本轮远端安全边界（scope 降权、远端 `yy_bash` 双端审批与沙箱）；worktree 创建/合并/丢弃/冲突中止；审批弹窗（ArgsHash 绑定、三档模式、不可记住项）；模型新增/切换/密钥迁移与仅剩一条保护；自更新、回滚、`SHA256SUMS` 与签名清单校验。
   - **重要功能级（逐条记录 PASS/FAIL，FAIL 开单）**：`library` 组真实网页/文件导入与审批；11 项窗口快捷键与设置搜索；worktree Diff/hunk 撤销；后台任务页签与停止进程树；任务队列三按钮与工具预算「继续」；定时任务页与资料库页、文件链接右键菜单。
   - **允许标过时的旧项**：v0.1.4 专属人工项若已无法在新栈复现或已被后续 UI 替代，按 R4 规则逐条写「已过时不再验 + 理由」，不无限期挂账。
4. **R1/R5 发布与回填（用户确认后执行）**：以上阻塞项通过后打 `git tag v0.2.2 <sha> && git push origin v0.2.2`；核对 `release.yml` 的 `draft-release → build → publish` 三作业与 9 项资产（安装器、portable zip、tar.gz、delta、更新清单、install.ps1、SHA256SUMS 等），发布正文为 `0.2.2` 原文；回填 `2026-12-24-handover-log.md`（动态下一节号）、`2026-12-19-release.md` 现状段与 `2026-12-17-roadmap.md` 对应行。

**纪律边界**：发布本身不改 `TestProductCoreGate`；打 tag、push tag 和放行 GitHub Release 必须由用户明确确认，AI 不自动执行。

---

## P3：表格面板（0.2.3 首个主打功能，用户已确认需求）

**目标**：按 `docs/2026-12-25-table-panel-plan.md` 落地右栏「表格」tab：本地 CSV/TSV 为唯一数据真源，首版完整编辑、自动保存不丢数据、外部改动不静默覆盖。详细规格（列上限、快捷键、 sniff 分隔符、BOM/换行保持、撤销步数、冲突条按钮）以该方案 §1–§6 为准。

**执行顺序与改动点**
1. **S0 原型 spike（先于完整实现）**：用最小可丢弃原型实测方案 §8 未验证项——MyGo `ui.Table` 的 `Tab`/`Shift+Tab` 单元格导航是否需自建、`TypeToEdit`/`EditChosen` 事件、剪贴板块 TSV 读写、Windows 下 Excel 占用目标文件时原子替换的错误码、600ms 防抖自动写回在窗口关闭时的 flush 可靠性。spike 结论写回表格方案「进度/实测」段。
2. **`internal/dsv`（纯 stdlib 新包）**：RFC4180 引号/转义/字段内换行解析、UTF-8 BOM 与 LF/CRLF 记忆、参差行补齐、行列增删与重命名、≥50 步快照式撤销/重做、视图排序（不改底层行序）、`size + mtime + sha256` 外部冲突检测、同目录临时文件 + 原子替换写回；单文件 ≤500 行。
3. **UI 接线（`internal/app/table*.go` 新文件 + 最小接线）**：右栏第 8 个 tab `TabTable`（改 `platform/window.go` 常量、名称登记与持久化、`panel.go` 注册）；Files 面板点击 `.csv`/`.tsv` 自动切表并载入，同时保留「用文本编辑器打开」；面板内多文件 tab、dirty 圆点、冲突条（重新加载/覆盖保存/另存为）、外部删除提示；`view.go` 仅做最小字段挂接（当前 1139 行、allowlist 上限 1156，最多加 2–3 行，超出部分全部放 `table*.go` 或新文件）。
4. **工作区副作用核查（本计划新增验收点）**：CSV 文件默认建在 `a.workDir(c)` 工作区中，600ms 自动保存会改写磁盘文件——必须实测并明确说明它与 snapshot/`Diff` 面板、`git status`、写前先读门的关系：表格面板的合法编辑不被「write_file 写前先读」误拦（不经 `write_file`），且自动保存不应在快照/改动面板制造刷屏式无意义记录；若产生噪声，给出排除或合并策略并加测试。

**验收与测试门禁**
- `go test ./internal/dsv -count=1`：往返解析、CRLF/BOM 保持、撤销重做、外部修改冲突拒绝静默覆盖全绿。
- `go test ./internal/app -run 'TestTable' -count=1`：打开/新建/多 tab 切换/自动保存/冲突条三按钮/关闭前 flush/文本编辑回退全绿；既有 `panel`、平台 tab 持久化测试更新后全绿。
- 新生产文件全部 ≤500 行且不进 `allowlist`；`internal/dsv` 在 `budget.txt` 新建基线条目（紧邻注释写清原因），`internal/app` 预算上调带 `prod A -> B: 原因` 注释（保持 `budget.txt` 当前 LF 换行，实测 CRLF=0，不整文件转 CRLF）；新 `.go` 文件先 `git add -N`（或提交暂存）使 `git ls-files` 计入 facts，`YY_FACTS_UPDATE=1` 刷新 facts 后跑 `archtest` 与 `verify_fast`。
- 改 Go 批提交后跑 `go test ./... -count=1 -timeout=30m` 与 `cd mobile && go test ./... -count=1`。
- 模型默认工具组、工具 schema、`yy.md` 全部不变（`TestProductCoreGate`、`TestDefaultSurfaceBudget`、`TestToolSurfaceMatrix` 原样绿）。

---

## P4：压缩证据合并批（MEM-02 余项 + alma `<identifiers>`）

**目标**：摘要告诉模型原文、委派结果、Skill 与外置产物在哪；首轮压缩不丢只出现过一次的关键句柄；四种压缩触发在 `journal.jsonl` 各留且只留一条 `compact` 事件。

**改动点**
1. **摘要提示锚点（七段标题不变）**：当前 `SummarySections` 实测为 `Goal / Constraints / Hard Facts / Progress / Files / Open Questions / Next Steps`（`internal/compact/compact.go:38`）。在 `SummaryPrompt` 的 `Progress` 段补未完成委派子任务及其结果位置，在 `Files` 段补已读取的 `SKILL.md` 路径与外置产物（`outputs/…`、pruned 输出文件、资料库 `lib:` 引用），末尾补“完整轮次已归档到聊天历史，用 `search_chats` 按 chat id 与 turn 区间读回”。上述说明抽成共享常量，`IncrementalSummaryPrompt` 引用同一常量，避免增量与全量漂移。
2. **首次摘要 `<identifiers>` 确定性块**：按 alma `compaction-identifiers.ts` 的规则在 Go 侧实现纯函数（无模型调用）：从被压缩消息文本的 code span 与裸 URL 中提取像句柄的字符串（含路径分隔符、三位及以上数字、数字+连字符、commit 哈希等，排除含空格的长句），每条保留最近一次提及行（截断到约 160 字符），去重并按最近优先取上限 200 条，作为 `<identifiers>` 块附在首次摘要输入末尾，要求模型只把仍属未完成工作或约束的项写进现有七段。若直接复用 alma 的 JSON 测试向量，因 alma 为 MIT License，保留版权说明并在 `THIRD_PARTY_NOTICES.md` 登记，同时补中文路径/规则用例。
3. **统一 `compact` journal 事件**：`internal/app/compactrun.go` 新增 `appendCompactEvent(dir string, res compact.Result, trigger string)`，`Text` 形如 `<trigger>: N -> M messages, A -> B tokens`。`compactHistory` 增 `trigger` 参数（或等价内部参数结构），在 `res.Compacted` 成功路径写一次：调用点分别为 `agent.go` 的 `Compact` 回调（`force=false` → `auto`，`force=true` → `overflow`）、`midTurnCompactor`（`mid-turn`）与 `compactCommand`（`manual`）。**删除 `compactCommand`（`compactrun.go` 约 249 行附近）原有的手动内联 `session.AppendEvent` 调用**，防止手动触发写两条。不改 session schema（复用 `Event.Type`/`Text` 字段），不改 `yy.md`。
4. **本轮不做 LLM 二次 gap 审计调用**：先观察锚点 + `<identifiers>` 的确定性收益；若后续实测摘要仍丢关键规则，再单独提「带代码复核 drop 理由与失败兜底」的可选审计提案并核算每次压缩成本。

**测试与验收**
- `internal/compact`：`SummaryPrompt` 与 `IncrementalSummaryPrompt` 含三类锚点与 `search_chats` 提示、七个 `## ` 标题齐全且顺序不变；`<identifiers>` 提取正例/反例（普通长句、空格 prose、去重、最近行覆盖、200 条封顶）。
- 新 `internal/app/compactevent_test.go`：分别走 auto 三档、manual `/compact`、mid-turn、假模型返回 overflow 后重试四条路径，断言 journal 中 `compact` 类型事件恰好 1 条且 `Text` 前缀正确；手动路径不重复。
- 变异探针：删掉 `<identifiers>` 注入、删掉 `appendCompactEvent` 调用、把 `trigger` 改错、删掉 `Progress` 锚点常量 → 对应测试 FAIL，还原 GREEN。
- `go test ./internal/compact -count=1`、定向 `go test ./internal/app -run 'TestCompact|TestPhase6|TestMidTurn|TestContext' -count=1` → 预算/facts → `archtest` 全量 → `verify_fast` → 提交后全量 `go test ./... -count=1 -timeout=30m`。

**产品纪律核对**：改的是**压缩器提示词与摘要输入**，不属于 `PromptVersion` 哈希输入（`PromptVersion` 只哈希 `prompt.DefaultInstructions(toolsurface.Full(), "")`，即 `yy.md` + 启用工具名列表）；`TestDefaultSurfaceBudget` 不变。但按纪律漂移轴「模型可见提示词」仍须在 PR/提交审计中如实申报提示词文本变化，结论 `admit`（七段标题、主提示与工具面不动）。

---

## P5：记忆词面检索升级 + 记忆关闭可见性提示

**目标**：让开启记忆的用户在中文换词/换序、多关键词查询下命中真正相关的笔记，而不是被整串子串漏掉或被排在前面的低分笔记挤掉；默认路径零变化。

**改动点**
1. **词面打分函数（纯 Go，`internal/memory`）**：借鉴 alma `words.go` 的词面兜底思想：英文小写、去常见停用词、简单单复数折叠；中文以字对（bigram）为主权重、有效单字小权重（滤掉虚字）；按集合内文档频率计算类 IDF 稀有词加权。新增或扩展检索方法返回「得分 + 条目」，替换/补充 `Store.Search` 目前要求整个 query 连续子串的召回方式（多词换序也能召回）。
2. **门控排序与预算截断**：`internal/memory/gate.go` 的 `indexFor` 在分数达标后**先按得分降序排序（同分按 `Updated` 新近优先），再按字节预算截断**，避免遍历顺序导致低分长笔记挤掉高分短笔记；保留 `BlockFor(projectPath, query)` 默认行为签名（未开 `inject_index` 时仍走同一逻辑，但排序更合理）。
3. **设置页可见性提示（保留 MEM-05 的高价值一半）**：`memoryOn() == false` 且 `store.Counts(project)` 的全局或本项目计数非零时，在设置长期记忆卡显示「记忆已关闭，已有笔记不会自动注入」提示 + 「开启」按钮（点击置 `fMemory` 为 true，随设置保存生效）；无笔记时不显示。控制新增行数，逻辑放 `memorysettings.go` 或新 `memoryhint.go`，不碰 `view.go` 超额上限。
4. **`memory.inject_index` 裁剪为可选项（默认不做）**：只有 P5 前 3 项实测后仍收到「关工具但要只读索引」明确诉求才单独做。若做，必须满足：配置 `InjectIndex *bool` 默认 nil/false 且 false 时不写出键；`context.go` 仅在 `(memoryOn() || injectIndex()) && f.trusted` 时注入，`inject_index=true && !memoryOn()` 带只读说明；默认配置 `<context>` 与基线**逐字节一致**，untrusted 下任何开关都不注入。

**测试与门禁**
- 记忆召回基准：中文语序调换、多词乱序、稀有词 vs 高频虚词、同分新近优先、字节预算截断后只保留高分条目；`TestMemory*`、`TestContext*` 回归全绿。
- 设置页 `TestTester`：关记忆 + 有笔记显示提示与「开启」按钮，点击后 `fMemory.Peek()==true`；无笔记不显示提示。
- 跑 `go test ./internal/eval ./internal/memory -count=1` 与 `TestGoldenEval` 相关用例（`26-memory-global-ask` 是脚本化 fake model 且测的是拒绝 `memory_write`，预期不受检索排序影响，但仍实测确认）。
- 预算/facts/`archtest`/`verify_fast` → 提交后全量测试。若裁剪掉 `inject_index`，产品纪律结论为 `admit trimmed`（砍掉配置键与额外注入分支，只保留检索质量与关闭提示）。

---

## P6：定向测试债、E1 轻量版、E6 VM 实测与 GAP-08 独立门

**改动点（前三项可一个批次内分提交做）**
1. **E4 定向覆盖率（调整原目标优先级）**：优先给 `internal/runtime`（当前 `coverage_baseline.json` 为 **19.7%**，核心回合/预算/结局判定主循环）补直接单测，其次补 `internal/transcript` 的写失败回滚与 `ReplaceItems` 分支；`internal/platform`（9.9%）多为原生窗口调用，不设强制涨幅、避免为凑覆盖率写脆弱 UI 测试。每次按实测值阶梯上调 `scripts/coverage_baseline.json` 并用 `python scripts/coverage_ratchet.py` 验证。
2. **E1 轻量版**：新增 `docs/2026-12-26-flaky-tests.md`（`status: reference`、`topic: flaky-tests`、`date: 2026-12-26`、`as_of` 留空，登记 `TestStepInlineDiffCapsAt20`、`TestPanelTerminal` 等已知抖动项，同步 `registry.json` 与 `docs/README.md` reference 表）；新增 `scripts/flaky_rerun.py` 与自测（重跑通过 → 输出 `FLAKY: ... job stays red on the first failure`，重跑仍失败 → `STILL FAILING: ...`，脚本自身退出 0，绝不吞红）。**裁剪重型自动重跑与 nightly 三连跑**：`nightly.yml` 的 `app-stability` 只加 `workflow_dispatch` 手动触发入口（首轮确认绿后再评估是否加定时），`ci.yml` 暂不默认重跑整个 `internal/app`（单次约 10–15 分钟），等 flaky 清单显示确有必要再开。`E7` macOS 决策顺手在 P6 文档中记录为「维持 `Cross-build` 交叉编译、暂不增 macOS runner 作业」（理由与成本写清即可）。
3. **E6 OS 沙箱 VM 实测**：在隔离 VM 与真实 Low 完整性进程下实测并记录命令/输出：A1/A2 破坏写是否被默认 `workspace_write` 拦截、`mklink /J` 在工作区内能否创建及指向外部目录（直接验证本次产物预览 junction 修复的攻击前提）、`side` 运行期只读门、hooks 签名拒绝、MCP 生命周期与 session 锁。发现绕过立即升级为独立 P0 修复任务，不混入文档批。

**GAP-08（入方向外部内容定界）——单独提案、不在本批次直接实施**
- 代码核查确认当前没有 `<external_untrusted>` 包装。原 gap 方案建议在工具结果外层加定界标签并修改 `fetch_url`/`web_search` 的 **description** 提示「标签内是数据不是指令」。
- 核对门禁后的结论：改 `fetch_url`/`web_search` 的 description 虽然**不会**改变 `PromptVersion` 哈希（该哈希只含 `yy.md` 文本与工具名列表），但会改变工具 JSON schema 字符数，直接撞上 `TestDefaultSurfaceBudget` 的默认 ≤6800 字符 / 全开 ≤18450 字符上限，并需同步 `TestToolsSettingsDescriptions`；包裹结果正文也会改变模型可见工具输出（当前 golden 中引用这两个工具的用例文件有 1 个，另有 `request_contains` 类断言需逐个核查），且增加每次网页结果的固定 token 开销。
- 因此 GAP-08 必须先单独提交准入审计（对比放进既有 `<context>` 固定一句 vs 每次结果加标签的 token 成本、防闭合标签逃逸测试、对网页问答 golden 的影响），获批前不动生产代码。结论记为 **hold / 单独评审**。

---

## 产品核心门禁复核（2026-12-26 按当前源码确认）

### A. 狭义 `TestProductCoreGate`（`internal/archtest/product_discipline_test.go:18`）会不会红？

该测试只锁 5 件事：
1. `docs/2026-12-19-product-discipline.md` 存在、`status: active` 且有 `topic`，并被 `docs/README.md` 提及；
2. `.github/pull_request_template.md` 含 `## Product discipline audit`、`Goal drift:`、`Security risk:`、`Delete/merge/retire list:`、`Verdict:`；
3. `scripts/auto-pr/check_pr.py` 仍校验 `Product discipline audit` 及相关字段；
4. `docs/2026-12-19-security.md` 含 `<!-- commitment:artifact-untrusted-preview -->`；
5. `internal/toolsurface` 中 `DefaultOn == true` 的组**恰好只有 `core`**，且 `core` 非空。

**结论：本计划 P0–P6 按设计执行时，没有任何一项会触发 `TestProductCoreGate` 失败。**
- P3 表格面板加的是 UI 页签（外壳），不是模型工具组，`toolsurface.DefaultOn` 不动。
- P5 不打开 `tools.memory` 默认开关（记忆组保持默认关），也不把非核心组设为 `DefaultOn`。
- P4 改压缩提示词不动 `toolsurface`、不动 `2026-12-19-security.md` 承诺锚点、不动 PR 模板或 `check_pr.py`。
- 唯一硬约束提醒：实施过程中**不得顺手把 `memory`、`script`、`desktop` 等任何非 core 组的 `DefaultOn` 改成 `true`**；一旦改动，`TestProductCoreGate` 和 `TestProductCoreGate` 之外的产品核心测试都会立即变红。

### B. 广义产品纪律门禁（`2026-12-19-product-discipline.md` + 模型面/安全/PR 检查）逐批核对

| 批次 | 是否触发 `TestProductCoreGate` 变红 | 是否触及纪律漂移轴 / 相邻硬门禁 / HIGH 审批 | 准入结论与必须满足的条件 |
|---|---|---|---|
| P0-a 安全修复提交 | 否 | 触及 `internal/policy`、`internal/approval`、`internal/archtest`（HIGH 规则）；改安全模型文字与测试 | `admit`：保留 `2026-12-19-security.md` 所有 `commitment:*` 锚点、`TestSecurityCommitments` 全绿；PR 路径需非作者审批；线上 Race detector 必绿 |
| P0-b 根 `AGENTS.md` 与登记 | 否 | `AGENTS.md` 属 HIGH 规则；进入 trusted `<context>`（不进 `yy.md` / `PromptVersion`）；改 `docs/registry.json`（HIGH 规则，D6–D8） | `admit`：根规则 ≤80 行、与 `yy.md` 不冲突；`archtest` 与 `verify_fast` 全绿；PR 路径需非作者审批 |
| P1 E2/E3/CHANGELOG | 否 | `.github/` 属 HIGH 规则；改 `coverage_baseline.json`；E2 新增 pin 门禁脚本 | `admit`：pin 探针与 YAML 解析通过；不改工具/schema/提示词；PR 路径需非作者审批 |
| P2 发布 v0.2.2 | 否 | 发布 tag、`mygo.json`/release 产物、签名与更新清单 | 代码冻结后 `admit`：tag/push/release 放行须用户确认；线上 CI 与走查阻塞项全过 |
| P3 表格面板 | 否 | **外壳密度轴**：新增右栏第 8 个 tab、新 `TabTable` 持久化值；新 `internal/dsv` 包；`view.go` 行上限；工作区自动写文件与快照/Diff 关系 | `admit`：审计中说明为何现有 Files/Editor 放不下完整网格编辑与冲突条（多文件表格 tab、600ms 自动保存、列布局/选区状态独立）；不引新依赖、无新隐藏存储目录、无新模型工具；补齐快照/自动保存交互测试 |
| P4 压缩证据合并批 | 否 | **模型可见压缩提示词轴**（改 `SummaryPrompt` 文本与摘要输入 `<identifiers>`），但不在 `PromptVersion` 哈希内、不改 `SummarySections` 七段标题、不改工具 schema | `admit`：审计中显式披露压缩提示词与摘要输入变化及 token 成本；缺段重问、摘要编辑与压缩归档测试全绿；直接复用 alma 测试向量则补 MIT 版权与 `THIRD_PARTY_NOTICES.md` |
| P5 记忆检索 + 可见性 | 否 | 非默认记忆组的 `<memory>` 注入排序变化（模型可见上下文内容，但 `memory` 组仍默认关）；设置页新增提示行 | 裁剪 `inject_index` 时 `admit trimmed`；若保留可选 `inject_index` 则须证明默认 `<context>` 逐字节不变且 untrusted 永不注入 |
| P6 覆盖率/E1/E6 | 否 | 覆盖率基线与 `budget.txt`/`archtest` 变更属 HIGH 规则；E1 新 reference 文档登记；E6 不改生产码 | `admit`：覆盖率只升不降、flaky 脚本不吞红、新文档 D6/D7/D12 全过 |
| GAP-08（单列） | 否（不改 `DefaultOn` 仍绿） | **直接触及核心模型可见面**：改 `fetch_url`/`web_search` JSON schema description（撞 `TestDefaultSurfaceBudget` ≤6800/≤18450 字符上限、`TestToolsSettingsDescriptions`）及工具结果文本（影响网页工具 golden 与 token 成本） | **暂不列入执行队列（hold）**：需单独 PR 准入审计与 schema/ golden 预算评估，不得作为顺手改动混入 P6 |

### C. 其它容易被误伤的相邻硬门禁（实施时必查）

- **工具面与 schema 预算**：`TestDefaultSurfaceBudget` 当前上限为默认 ≤15 工具 / ≤6800 schema 字符 / ≤11 不可记住，全开 ≤50 工具 / ≤18450 schema 字符（`internal/app/toolsurface_test.go:180`）；`TestToolSurfaceMatrix` 校验四态挂载集合。P3–P6 默认都不改工具表；只有未获批的 GAP-08 会碰 description。
- **提示词指纹**：`PromptVersion` = `eval.PromptVersion(prompt.DefaultInstructions(toolsurface.Full(), ""))`，而 `DefaultInstructions` 只把 `toolsurface` 启用的**工具名列表**填进 `yy.md` 的 `{{tools}}` 占位。因此改工具 JSON description、改 `SummaryPrompt` **不会**改 `PromptVersion`；改 `yy.md` 或增删启用工具名才会——本计划明确不改这两项。
- **PR 证据与 HIGH 风险审批**：`scripts/auto-pr/risk_tier.py` 把 `.github/`、`AGENTS.md`、`docs/registry.json`、`internal/archtest/`、`internal/approval/`、`internal/policy/`、`mygo.json`、`build.cmd`/`release.cmd` 等判为 HIGH。P0/P1/P3（若动 archtest 基线）走 PR 时都必须完整填 `Product discipline audit` 并取得作者以外审批；直接推 `main` 也受 GitHub 分支保护与 `guard.py` 约束（本机 hooks 已配 `guard.py` 拒绝直接 push main 的历史配置需在执行前确认当前仍生效，若生效则统一走 PR 流程）。

---

## 通用测试与提交门禁（每个执行批次固定）

1. **格式与静态检查**：`gofmt -l cmd internal` 无输出；改 Go 时 `go build ./...` 与 `go vet ./...` 退出 0（纯文档批免 build/vet，但仍跑 archtest）。
2. **定向与回归**：先跑本批指定的定向测试与相邻回归；失败未查清根因不提交。
3. **变异探针**：新增测试先证明「改坏对应生产代码会变红」（可用 `go test -overlay` 映射回旧实现，不污染工作区），且失败必须是**断言失败**而非编译/setup 错误，随后还原确认 GREEN。
4. **文件与包预算**：新生产 `.go` 文件 ≤500 行且**不入 allowlist**；`view.go`（当前 1139 行、cap 1156）与 `store.go`（cap 834）等 allowlist 文件只准缩不准涨；`budget.txt` 上调必须紧邻注释写 `prod A -> B` / `test A -> B: 原因`（最后箭头值等于新条目值）。`budget.txt` 当前为 LF 换行，局部编辑保持原行尾。
5. **facts 与文档**：facts/预算按 `git ls-files` 统计，因此新增 `.go` 文件在跑 facts 前至少执行 `git add -N <新文件>` 或正式暂存；执行 `YY_FACTS_UPDATE=1 go test ./internal/archtest -run TestDocsFacts -count=1` 刷新，再跑 `go test ./internal/archtest -count=1` 和 `python -B scripts/verify_fast.py`。
6. **changelog 与 handover**：英文两份 `cmp CHANGELOG.md internal/app/changelog.md` 无差异；中文 `changelog.zh.md` 含同版本对应条目。每批向 `docs/2026-12-24-handover-log.md` **追加**新节（节号按当时最大节号 +1，不改写旧节），并同步 `docs/2026-12-24-handover.md` 的当前摘要项与 `§1–§N` 指针。安全承诺变动必须同时改 `2026-12-19-security.md` 文字、`commitment:*` 锚点与 `TestSecurityCommitments` 行为断言。
7. **提交卫生**：只显式暂存本批文件并提交，绝不提交并行任务产物 `outputs/`、临时日志或他人未跟踪文件；不在安全修复提交里夹带后续批次代码。改 Go 的批次（P3/P4/P5）提交后跑隔离 profile 下全量 `go test ./... -count=1 -timeout=30m` 与 `cd mobile && go test ./... -count=1`，结果补记到对应 handover 节（可单独补记提交）。

---

## 明确不做 / 继续后置清单

- **E5 拆包 Phase 4/5**：1–2 周重构，等 P3 表格面板落地后再评估 UI 四包抽取，避免一边改面板结构一边抽包双重冲突。
- **E7 macOS runner**：P6 只落「维持交叉编译」决策记录，不新增付费 runner 作业。
- **F4 / GAP-22 多 Agent DAG、replan、持久消息队列**：前置硬条件是先完成 F3 的 20 条人工标注样本跑 `OpenAIJudge` 一致率 ≥0.8 与「单 vs 多」基准报告；未达标前不开放主模型自定义 DAG、不接无补偿真实副作用 saga。
- **F5 侧栏写权限 v2、F2 资料库深度扩展、F6 可视化回复卡**：不阻塞主线，有明确用户诉求再单独立项。
- **MEM-06 / GAP-21 `search_chats scope=all`**：按需项，默认检索行为不变；GAP-16–20 中非 P0-b 覆盖的体验模板/自动路由提示均不进入本轮队列（GAP-20 先测量原则保留，不主动加异步队列）。
- **agent-desktop 集成计划（registry 仍 `todo`）**：其核心安全件（`explainMCP` 参数红线、`cli.go` 子命令分档、审批标签脱敏）已落地；剩余的「引外部 `agent-desktop mcp --read-only` 替换原生默认关闭的 desktop 组」不进入本开发序列。建议后续单独做登记决策（改为按需手动配置外部 MCP，而非内置替换），本轮不改其 registry 状态。
- **alma 侧明确不借鉴**：LLM 版 `ToolSearch`（无 tool model/JSON 失败即空结果、无词面兜底）、默认 `sqlite-vec` 或捆绑嵌入模型、默认定时自动 LLM 记忆睡眠、通用 PTC（JS 脚本回调宿主任意写/bash 工具）、自动改系统提示词/Skill 的自优化闭环（GAP-23）。向量召回（仅复用已有 OpenAI 兼容 `/embeddings` 且失败退回词面）与 LLM 二次 gap 审计，只在 P4/P5 确定性版本实测不足后再评估。
- **GAP-23～26**：维持「有意不做 / 禁止直接实施」；GAP-19 即使未来做也只能生成候选草稿、用户确认后才写规则文件。
- **人工发布/真机项与破坏性操作**：打 tag、push tag、发布 Release、真机安装走查、VM 内破坏性沙箱测试均需用户知情与配合执行；AI 不擅自打 tag 或推 release。
