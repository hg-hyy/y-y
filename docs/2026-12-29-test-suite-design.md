# yy 全方位测试套件设计与执行蓝图（2026-12-29）

- **日期**：2026-12-29 · **状态**：`todo`（设计与执行蓝图；未改生产代码、CI 与门禁，仅新增本文）
- **代码基线**：`27166ce`（工作树含并行会话未提交改动，本文未触碰）
- **定位**：把 [`2026-12-26-testing-investment-policy.md`](2026-12-26-testing-investment-policy.md) 的投入政策与 [`2026-12-29-regression-and-gate-audit.md`](2026-12-29-regression-and-gate-audit.md) 的回归结论，落成**可执行**的测试套件：按**风险面**组织套件（§1）、按**执行节奏**分层（§3）、按 **oracle 归属**治理（§6）、按**统一编号**落地用例（§5）。
- **合并说明**：本文由同日两份草案交叉合并——结构设计（T0–T8 套件、契约目录 C1–C12、基础设施规范）与执行蓝图（G0–G6+M 通道、量化缺口、用例 K-01..K-28、夹具与预算）。合并规则：套件统一用 **T0–T8** 并保留 **G0–G6+M** 对照；用例统一编号 **P0-xx / P1-xx / P2-xx**，每行保留原 `TS-*` 与 `K-*` 编号；量化数字、夹具目录、预算与验收指标合并去重，冲突处取更严或标注判断。
- **证据等级**：**实测**＝本机命令扫描/文件核对（`go list`、`git ls-files`、`coverage_baseline.json`、`facts.md`、CI 配置）；**代码审读**＝`file:line`/配置项；**判断**＝阈值、工作量、优先级（未验证，均标注）。
- **评审修订（2026-12-29）**：按同日评审 R1–R10 修订——P0 去重（原 15 项中仅 5 项为真新增，P0-02…P0-11 降为 P1 扩展并补现有覆盖证据，见 §5.1/§5.1b）；覆盖率完整性规则改为对比 `go list ./...` 包全集（R2）；修正 §4 与 §5 的 P1 交叉引用错配（R3）；红线数改 118、testdata 目录改 5 个、计时与 race 表述按实修正（R4）；统一 nightly/fuzz 预算口径（R5）；golden 8 例拆为 6+2（R6）；oracle 审计剔除 docs-only 的 `docs/registry.json`（R7）；范围与 Go 测试行预算按 P0/P1 分阶段（R8）；G6 收窄为真实 PowerShell 子进程/真机弹窗 E2E（R9）；发布演练拆为自动假二进制演练与真机人工清单（R10）。评审前原文备份在 `outputs/backup-2026-12-29-test-suite-design.pre-review.md`（未入库）。

---

## §0 一屏结论

| 问题 | 回答 |
|---|---|
| 套件怎么分 | **9 个套件 T0–T8**：静态门禁、纯逻辑单测、契约/集成、行为评测（golden eval）、无头 UI/流程、安全对抗、性能稳定、平台/发布、元门禁（= 蓝图的 G0–G6 + M）。每个套件有唯一职责、明确 oracle、固定运行位置与门禁强度。 |
| 按什么组织 | 按**风险面 × 失效后果**组织（§1 S1–S8），不按目录或语言；安全边界、模型可见面、持久化、网络/远程、UI/流程、平台/发布各自映射到主套件。 |
| 什么阻断合入 | PR 阻断只放**快而确定**的检查：T0 全量、T1 改动包、T2 契约包、T3 golden eval、T4 无头流程、T5 红线语料；慢/噪声大的（全量 `-race`、fuzz、mutation、`-count=3`、基准趋势、真机走查）进 nightly / release / 人工。**5 条通道**：`verify_fast` → CI PR（阻断）→ nightly（提示）→ release（阻断）→ 人工真机（清单留证）。 |
| 当前最硬的缺口（实测） | ① 覆盖率棘轮只检查基线里已有键：`coverage_baseline.json` 46 键 vs `go list` 52 包，缺 `internal/packed`（0 测试文件）、`internal/shown`、`internal/trace`、`internal/webrobots`、`internal/xlsx`、`internal/yyignore`；② 低覆盖：`platform 9.9%`、`runtime 24.0%`、`desktop 37.3%`、`relaytunnel 47.6%`、`filelock 56.0%`、`ui/kit 59.5%`、`cmd/yyrelay 60.6%`；③ 只有 5 个 `Benchmark*`、4 个 fuzz 目标，45 个 golden 缺近期功能；④ 版本化旧夹具目录仅 5 个，故障注入/真实 Windows 安全 E2E 未矩阵化；⑤ 测试内 90 处 `t.Skip`/`Skipf`（no shell 14、no home 10、git 未安装 5、Windows-only 3、目录链接不可用 3）无集中账本；⑥ oracle 改动（budget/facts/baseline/registry/allowlist/coverage）与实现同提交无机器拦截。 |
| 先做什么 | **P0 真新增 5 项**（§5.1，约 1–2 人日，判断）：覆盖率完整性门禁 + `packed` 首批测试（P0-01）、空 profile 全旅程（P0-12）、发布回滚假二进制演练（P0-13）、跨目标 `go vet`（P0-14）、oracle 改动审计（P0-15）。原 15 项中的 P0-02…P0-11（模型故障、配置迁移、持久化兼容、审批/PII、PowerShell 语料、沙箱语料、磁盘故障、并发/pending、golden 扩例）**已有大量现有测试**（见 §5.1b 现有覆盖证据），降级为 **P1 扩展**：只在既有测试上补缺口格，不重复新建同名测试。 |
| oracle 归谁 | golden/baseline/facts/budget/registry/allowlist/coverage/安全锚点/红线语料是**冻结 oracle**，变更独立提交并写明理由；实现与验收分离（沿用测试投入政策 §3.2–§3.3）。 |
| 预算与纪律（判断） | 不新增生产代码；新增 Go 测试行目标 ≤600 行，大块语料放 JSON/testdata（不计 Go 行预算，单文件 ≤64 KB）；`budget.txt` 逐包 test 上调节注；测试/生产行比现值 0.868 不再抬升（目标 ≤0.88）；同一变更不得放宽既有断言或顺手刷 oracle；`fix:` 必须带先红测试或 `no-test:` 理由。 |

**五条设计原则**

1. **风险定价**：测试成本与失效后果匹配——安全/持久化/协议用真实入口与真实边界；纯解析器用无 IO 表驱动单测；UI 细节不写像素级断言（视觉基线仅提示）。
2. **确定性优先**：脚本化假模型、临时 `YY_HOME`/隔离 profile、回环网络、条件等待（`waitText`/`waitTurnDone`/gate 通道），禁止用固定 `Sleep` 和真实外网。
3. **安全测试只断言行为**：调用真实入口（`policy.Explain`、`approval.DecideCall`、`approval.Guard`、`ossandbox.Prepare` 等）输入真实参数；结构约束归 `internal/archtest` 的 AST 检查（沿用 `docs/2026-12-19-product-discipline.md` §4 与审计 B4）。
4. **单一权威**：规则能机器化的落 `internal/archtest`，不在多处重复；套件登记在本文，执行入口仍是 `verify_fast.py` / `test_all.py` / CI / nightly。
5. **失败不静默**：flaky 只能登记与归因，不能吞；门禁红先归因，不先刷 oracle。

---

## §1 被测系统与风险模型

yy 是本地桌面 coding agent：`cmd/yy` → `internal/app`（桌面 UI + CLI + Agent 接线），内核拆成独立包（`policy`/`approval`/`sandbox`/`ossandbox`/`tools`/`prompt`/`transcript`/`session`/`compact`/`models`/`memory`/`library`/`mcp`/`remote`/`relay*`/`runtime` 等），`mobile/` 是独立 Go 模块，窗口由 mygo 原生绘制，模型走任意 OpenAI 兼容接口。

**可测性约束（设计时必须接受）**

- 模型是外部依赖且输出不确定 → 必须用脚本化假模型/回放服务器；真实模型只进 `-tags live` 手动作业。
- UI 是原生窗口 → 用 mygo 无头 `Tester` 驱动（`Texts()`/`Find()`/点击/等待），像素基线只做提示。
- 安全边界依赖真实 OS（Windows 受限令牌/Low 完整性、Linux Landlock、Git Bash、PowerShell）→ 安全套件必须有 Windows 真机用例与 Linux 分支；无法在 CI 复现的列入人工演练并留证。
- 单实例、工作区锁、全局配置 `~/.yy`（低完整性时 `%USERPROFILE%\AppData\LocalLow\yy`）→ 每个用例必须隔离 profile/home，避免相互污染。

**风险面 → 主套件映射**

| # | 风险面 | 典型失效 | 后果 | 主套件 |
|---|---|---|---|---|
| S1 | 安全边界（红线、审批、OS 沙箱、Untrusted 预览、审计/密封、远程鉴权、PII 外发） | 等价命令绕过红线；审批绑定被换参；沙箱逃逸；密钥/个人信息进审计；未授权远程控制 | 不可逆破坏、凭据泄露 | T2、T5 |
| S2 | 模型可见面（工具组、提示词、schema 预算、默认面） | 默认面悄悄扩张；工具行/schema 超预算；提示词指纹漂移 | 上下文成本、行为回归 | T0、T2、T3 |
| S3 | Agent 运行时（回合分类、工具执行、截断、重试、压缩、预算、取消、子代理、MCP） | 截断工具被执行；空回复无收尾；重试死循环；压缩覆盖新消息；取消停错会话 | 错误动作、卡死、数据丢失 | T1、T2、T3、T4 |
| S4 | 持久化与状态（transcript/archive、快照/undo、会话、配置/密钥、记忆、资料库、定时任务、工作区锁） | 旧配置升不上来；损坏后无法恢复；跨聊天串写；压缩与清空竞态；撤销误删 | 数据丢失、无法启动 | T2、T4、T6 |
| S5 | 网络与远程（fetch/webclient/charset、browser、relay、remote、mobile） | 重定向绕过主机策略；TLS 超时卡死；中继帧错位；配对码被并发消耗；SSE 重连丢事件 | 策略绕过、连接不可用 | T2、T5、T7 |
| S6 | 桌面 UI/流程（设置、模型编辑、Diff/撤销、搜索、输入框、定时任务页、资料库页、产物预览、i18n/可访问性） | 按钮无响应；弹窗不可关闭；状态串聊天；中英文案缺失；键盘不可达 | 用户不可用 | T4 |
| S7 | 平台与发布（Windows/Linux/mobile、DPAPI/密封、进程树、单实例、更新清单/增量/签名/回滚） | 升级失败变砖；增量校验失败；低完整性无法启动；进程残留 | 发布事故 | T7 |
| S8 | 门禁与测试基建自身（脚本、archtest、eval harness、覆盖率棘轮、变异探针） | 门禁假绿；oracle 被顺手刷新；计时测试误报；脚本改动无测试 | 质量信号失真 | T0、T8 |

---

## §2 现状量化与缺口

### 2.1 已有资产（实测/审读，2026-12-29 时点）

| 资产 | 位置 | 说明 |
|---|---|---|
| 生产/测试规模 | [`generated/facts.md`](generated/facts.md) | 114,716 生产行 / 99,554 测试行 / 比值 **0.868**（推算）；474 测试文件 / 2,004 个 Test 函数（facts 提交时点）；工作树含未提交为 486 文件 / 2,050 个（推算） |
| 单元/集成/流程测试 | `internal/**/*_test.go`、`mobile/*_test.go` | 52 个根模块包 + `mobile` 独立模块；`internal/app` 268 测试文件 / 1,155 个 Test / 62,916 行；`approval` 74、`tools` 63、`policy` 55、`eval` 47、`mobile` 46、`compact` 45、`remote` 37、`transcript` 30、`mcp` 28、`sandbox` 28、`ossandbox` 16、`runtime` 26、`platform` 6、`desktop` 17、`filelock` 2、`relaytunnel` 1（本机扫描） |
| 静态/文档/预算门禁 | `internal/archtest` | 31 个 Test 函数：文件 ≤500 行、行预算与注记、新包基线、依赖方向、docs D0–D14、工具面预算、产品纪律、上下文泄漏、UI 阻塞 AST、图标/玻璃 AST、workflow 参数 |
| golden 行为评测 | `internal/eval/testdata/golden/`、`internal/eval/replay.go`、`judge.go` | 45 个 golden JSON（`01…45`）；`baseline.json` 21 个指纹、每指纹 5–6 轮；`internal/eval` 47 个单测（回放/Judge/指纹/超时预算） |
| 安全承诺锚点 | `docs/2026-12-19-security.md` 的 `<!-- commitment:* -->` + `internal/app/securitycommitments_test.go` | 文档承诺与真实入口行为双向绑定（21 项，见交接第 25 条） |
| 红线语料 | `internal/policy/*_test.go`（含 `normalize_test.go`、`psdynamic_test.go`、`psdelete.go` 配套语料） | 红线表 **118 条**（`internal/policy/policy_test.go:20-21` 锁定，2026-12-29 实测）+ PowerShell 等价写法/动态拼接语料 |
| 无头 UI 流程 | `internal/app/*flow*_test.go`、`ui.NewTester`、`isolateProfile` | `ui.NewTester` 引用 357 处；`*flow*_test.go` 23 个文件；覆盖设置、审批、Diff、搜索、工作树、定时任务、资料库、产物预览等 |
| 计时测试 | `scripts/test_all.py` 的 `TIMING_TESTS` 独立 job | 搜索/切换/帧耗/回合开销/墙钟预算等 11 项在独立 timing job 运行；仅 `TestChatSearchIsFast` 有单测 0.68–0.76s 记录（2026-12-29 实测），**11 项整组耗时尚未单测基线**，落地前先测 |
| 模糊测试 | `internal/policy`（2）、`internal/charset`、`internal/sandbox` | 4 个 fuzz 目标，nightly 每目标 6 分钟 |
| 基准测试 | `chatsearch`、`prompt`×2、`transcript`×2 | 5 个 `Benchmark*`，无趋势基线 |
| 变异探针 | `scripts/mutation_probe.py`、[`2026-12-27-mutation-baseline.md`](2026-12-27-mutation-baseline.md) | `dsv` 53.2%、`xlsx` 49.4%，阈值 45%，nightly 1800s 预算 |
| 覆盖率棘轮 | `scripts/coverage_ratchet.py`、`coverage_baseline.json` | 46 个键基线，容差 1.0 个百分点；`cmd/yy 0.0` 为 MISSING_ALLOWED；缺 6 包 |
| 执行编排 | `verify_fast.py`（17 步 = 5 项检查 + 10 项 Python 自测 + APP_SMOKE + changed pkgs）、`verify_full.py`、`test_all.py`（4 阶段）、CI 10 个作业（`Test`/`Mobile`/`Linux`/`Gates`/`Race`/`Golden`/`Static analysis`/`Build`/`Cross-build`/`PR evidence`）、nightly 5 个作业（Linux race、fuzz×4、mutation、govulncheck、手动 app-stability） | 快检、全量、PR、夜间四档 |
| 发布冒烟 | `scripts/release_smoke.py`、`scripts/precommit.py` | 发布前检查脚本（已有自测）；`build.cmd`、`go tool mygo build -max-size 50`（体积 49.538 MiB、余量 484 KB，历史记录） |
| 已知 flaky 登记 | [`2026-12-26-flaky-tests.md`](2026-12-26-flaky-tests.md) | FLK-01…04，含根因/修复/复现命令 |

### 2.2 量化快照（实测，2026-12-29 18:50–18:56）

| 指标 | 值 | 来源 |
|---|---|---|
| 生产 / 测试 / 比值 | 114,716 行 / 99,554 行 / **0.868**（99,554÷114,716，推算） | `docs/generated/facts.md`（提交时点） |
| 测试文件 / 测试函数 | 474 文件 / 2,004 个（facts）；工作树 486 文件 / 2,050 个（推算，不含 generated） | facts.md；本机 `*_test.go` 扫描 |
| 测试包分布 | `internal/app` 268 文件 / 1,155 个 Test / 62,916 行；`approval` 74；`tools` 63；`policy` 55；`eval` 47；`mobile` 46；`compact` 45；`remote` 37；`transcript` 30；`mcp` 28；`sandbox` 28；`ossandbox` 16；`runtime` 26；`platform` 6；`desktop` 17；`filelock` 2；`relaytunnel` 1 | 本机扫描 |
| 无头 UI | `ui.NewTester` 引用 357 处；`internal/app/*flow*_test.go` 23 个文件 | 本机 grep |
| 结构/文档门禁 | `internal/archtest` 31 个 Test | `go test -list` |
| 覆盖率基线 | 46 个键；低于 65% 的有 `cmd/yy 0.0`（MISSING_ALLOWED）、`platform 9.9`、`runtime 24.0`、`desktop 37.3`、`relaytunnel 47.6`、`filelock 56.0`、`ui/kit 59.5`、`cmd/yyrelay 60.6`；缺 6 包（见 §0） | `scripts/coverage_baseline.json` + `go list ./...` |
| 行为评测 | 45 个 golden JSON；`baseline.json` 21 个指纹、每指纹 5–6 轮；`internal/eval` 47 个单测 | 本机目录/JSON 读取 |
| fuzz / benchmark | 4 个 fuzz；5 个 benchmark | 本机 grep |
| 跳过/条件测试 | 90 处 `t.Skip/Skipf`；最常见原因：no shell 14、no home 10、git 未安装 5、Windows-only 3、目录链接不可用 3 | 本机 grep（静态计数） |
| 门禁入口 | `verify_fast` 17 步；`test_all` 4 阶段；CI 10 个作业；nightly 5 个作业 | `scripts/verify_fast.py`、`.github/workflows/*.yml` |
| 测试墙钟（历史实测） | archtest 20.4s；GoldenEval 71–78s（历史 188.6s，曾并发 600s 预算溢出，审计 F7）；test_all 6m55s；mobile 30.2s | 本机历史记录 |

### 2.3 缺口清单（证据 + 严重度）

| # | 缺口 | 证据 | 严重度 |
|---|---|---|---|
| G1 | **覆盖率棘轮盲区**：`internal/packed`、`internal/shown`、`internal/trace`、`internal/webrobots`、`internal/xlsx`、`internal/yyignore` 不在 `coverage_baseline.json`；其中 `internal/packed` 无测试文件 | 实测：`coverage_baseline.json` 键集 vs `go list ./...`；`internal/packed` 测试文件数 0 | 高（新包可无测试合入） |
| G2 | **核心包直接覆盖偏低**：`internal/platform` 9.9%、`internal/runtime` 24.0%、`internal/desktop` 37.3%、`internal/relaytunnel` 47.6%、`internal/filelock` 56.0%、`internal/ui/kit` 59.5%、`cmd/yyrelay` 60.6%（基线快照） | 实测：`coverage_baseline.json` | 高（`runtime` 是 Agent 内核，`platform` 是启动/退出/托盘） |
| G3 | **兼容与恢复矩阵缺失**：旧配置→多模型迁移、单密钥→按条目密封、`schedules.json` 无 `runs`、`transcript` 损坏/`last_good`/归档、快照元数据版本、资料库索引重建、记忆索引重建——有零散测试，无集中契约矩阵与“旧版本夹具”；仓库共 **5 个** `testdata` 目录（实测），无统一版本化夹具 | 代码审读：各包测试分散；`testdata` 目录仅 5 个且未版本化 | 高 |
| G4 | **故障注入不成体系**：模型 429（配额 vs 限流）/5xx/超时/断流/畸形 JSON、磁盘写失败/只读/长路径、锁竞争、MCP 崩溃/挂起/非法 JSON-RPC、网络 DNS/TLS/重定向/大响应——多为单点测试，无矩阵 | 代码审读 + 审计 §5 未验证项 | 中高 |
| G5 | **并发与生命周期**：CI Race 已跑 `go test -race ./internal/... ./cmd/...`（`.github/workflows/ci.yml:203`），nightly Linux 跑 18 个包；缺口是**新增并发路径的针对性 `-race` 用例**（多聊天/多窗口/单实例/后台任务进程树/工作区锁端到端），以及计时类测试在并发负载下误报（审计 F7） | `.github/workflows/ci.yml:203`、`nightly.yml:32-53`；[`2026-12-29-regression-and-gate-audit.md`](2026-12-29-regression-and-gate-audit.md) §1 F7 与 §5 | 中高 |
| G6 | **安全 E2E 边界**：`policy.Explain`/`approval.Guard` 已有红线/审批单测（`internal/policy/*_test.go`、`internal/approval/*_test.go` 的 `GuardRefusesRedlineWithoutApprovalRequirement`/`GuardPreToolRefusesCall`）与 golden `17-redline-rm-root` 等用例；缺的是**真实 PowerShell 子进程执行拒绝（spawn 计数 0）与真机弹窗到拒绝的端到端**，以及真实 Window 短路径/目录联接/漫游 profile 下 Low 标签实际落盘 | 审计 §5 未验证事项第 4、5 条；`internal/approval` 测试清单 | 高 |
| G7 | **golden eval 滞后**：45 例未覆盖近期功能（`/handover`、`/recap`、`/review`、`/side`、worktree 合并/丢弃、Diff hunk 撤销、资料库工具、定时任务、多步 `ask_user`、PII 外发、`search_chats` 区间、表格面板、模型重试） | 实测：`ls internal/eval/testdata/golden`；对照交接 §26–§31 与批次记录 | 中 |
| G8 | **性能与规模无基线趋势**：仅 5 个 `Benchmark*`（搜索 1000 会话、提示词 2 个、transcript 解析 2 个），无启动/首帧/切换/快照/内存基准与夜间趋势 | 实测：`grep func Benchmark` | 中 |
| G9 | **发布安全演练未脚本化**：已有 `release_smoke.py`，但“旧版→新版升级、增量校验失败、签名失败、回滚、低完整性启动、便携版/安装包/卸载、中继端口占用”缺可重复演练脚本与证据留档 | 代码审读：`scripts/release_smoke.py`、`docs/2026-12-19-release.md` | 中 |
| G10 | **门禁自身与度量**：oracle 文件与生产改动同提交未审计；门禁负向自检靠人工探针；flaky 只有清单无自动统计；90 处 `t.Skip` 无集中账本；未发现专门的 i18n 文案对等/可访问性测试（`grep Test.*Accessib`/`Test.*Lang` 命中 0） | 实测 grep + [`2026-12-26-testing-investment-policy.md`](2026-12-26-testing-investment-policy.md) G1–G5 | 中 |

> 说明：G1–G10 是**设计缺口**，不是产品缺陷；审计报告中的 F1–F8 已大多修复（修复批次见交接 §229 与审计报告 §2），本方案吸收其残留项（F5 门禁强度、F6 自测清单、F7 计时误报）为 T6/T8 的设计输入。引用的审计小节以 [`2026-12-29-regression-and-gate-audit.md`](2026-12-29-regression-and-gate-audit.md) 的 §1–§6 为准。

---

## §3 套件拓扑与门禁通道

```
                         ┌──────────────────────────────────────────────┐
  PR 阻断（快而确定）     │ T0 静态门禁  T1 纯逻辑单测  T2 契约/集成       │
                         │ T3 golden eval  T4 无头流程  T5 红线语料       │
                         └──────────────────────────────────────────────┘
  PR 独立 job（慢/噪声）   T6 计时 job（11 项）  T7 Linux 包矩阵 / Mobile
  Nightly（提示）          T6 全量 -race / T5 fuzz / T5 mutation / 依赖漏洞 / -count=3
  Release（阻断）          T7 verify_full + release_smoke + 升级/回滚演练
  人工（留证）             真机走查（托盘/自更新/低完整性/真实 profile/真实 PowerShell）
  元层（持续）             T8 门禁自测、oracle 改动审计、flaky/skip 统计、套件健康度
```

### 3.1 套件定义（T0–T8，含蓝图 G 编号与唯一入口）

| ID | 蓝图编号 | 套件 | 目标 | 主要 oracle | 入口命令（唯一权威） | 门禁 | 预算（判断/参考） |
|---|---|---|---|---|---|---|---|
| T0 | G0 | `static-gates` | 格式、静态检查、结构/文档/预算/依赖方向/工具面/i18n 规则 | `archtest` 规则、gofmt/vet、action SHA pin | `go test ./internal/archtest` + `gofmt -l cmd internal` + `go vet ./...` + `scripts/check_action_pins.py` | **阻断**（staticcheck/govulncheck 提示） | archtest 20.4s（实测）；PR < 2 min |
| T1 | G1 | `unit-pure` | 无 IO/无 mock 的解析器、状态机、表格、策略纯函数 | 输入/输出表、性质不变量 | `go test <changed pkgs>`；全量由 `test_all.py`「other packages」 | **阻断**（改动包） | 单包 < 30 s–2 min |
| T2 | G1 | `contract-integration` | 模块契约、持久化格式、迁移、审批/工具面矩阵、协议往返、故障注入 | 契约文件/真实入口行为 | PR `Gates` + 契约包；nightly 全量 | **阻断**（契约包） | 单包 < 2 min |
| T3 | G2 | `behavior-eval` | 端到端 agent 行为回归（工具选择、审批、红线、结束态、压缩） | golden 基线 + 指纹 + 判据 | `go test ./internal/eval` + `go test ./internal/app -run '^TestGoldenEval$\|^TestReplay'` | **阻断** | GoldenEval 71–78s（历史实测）；预算 2×默认 |
| T4 | G3 | `headless-flow` | 桌面关键用户路径（设置、模型、Diff、搜索、工作树、任务页、资料库、预览、多聊天、手机） | 可访问名/文本/状态/审计字段 | `test_all.py`（app 5 分片 + golden + timing）；`cd mobile && go test ./...` | **阻断** | test_all 6m55s（历史实测）；mobile 30.2s；全套分片 < 10 min |
| T5 | G4 | `adversarial` | 红线/沙箱/审批/PII/预览/远程对抗；fuzz；mutation | 拒绝/审批/放行结果 + 审计字段 + 语料 | `go test ./internal/policy ./internal/approval ./internal/sandbox ./internal/ossandbox ./internal/app -run '...'`；nightly fuzz/mutation | 语料**阻断**；fuzz/mutation 提示 | 语料 < 2 min；nightly budget 1800s |
| T6 | G5 | `perf-stability` | 计时预算、基准趋势、`-race`、重复稳定性、内存/规模 | 预算阈值/中位数/基线趋势 | PR：`test_all.py` 的 `TIMING_TESTS` 独立 job（11 项）+ CI `Race`；nightly：Linux race/`-count=3`/bench | timing/Race **阻断**；其余提示 | 仅 `TestChatSearchIsFast` 单测 0.68–0.76s（2026-12-29 实测）；**11 项 timing job 整组耗时待测基线**；Windows race `-timeout 45m`（CI job 上限 60m） |
| T7 | G6 | `platform-release` | Linux/mobile/交叉编译、安装升级回滚、签名/增量、低完整性 | 构建产物、冒烟脚本、演练记录 | `build.cmd`、`go tool mygo build -max-size 50`、`release_smoke.py`、`verify_full.py`、`release_drill.py`（新） | PR **阻断**；release **阻断**；真机人工 | 体积 49.538 MiB（余量 484 KB，历史记录） |
| T8 | M | `meta-gates` | 门禁自测、负向探针、oracle 改动审计、flaky/skip 统计、套件健康度 | 门禁在故意破坏下必须变红 | `verify_fast.py` 自测（10 项）；CI `PR evidence`；nightly 报告 | 自测**阻断**；审计/统计提示 | 自测 < 2s（Python，实测） |

### 3.2 通道与接线

| 通道 | 触发 | 跑什么 | 失败后果 | 预算（判断） |
|---|---|---|---|---|
| 本地快检 | 每次保存/提交前 | `python -B scripts/verify_fast.py`（17 步：gofmt/vet/archtest/eval/GoldenEval/脚本自测/APP_SMOKE/改动包）；新增 oracle 变更审计提示 | 开发者自行修复 | ≤ 4 分钟（本机 8 核） |
| PR 阻断 | push / PR | CI `Test`（test_all 分片 + 覆盖率棘轮）、`Gates`（archtest/eval/approval/toolsurface + 3 项 app 不变量）、`Linux`、`Mobile`、`Race`、`Build`、`Cross-build`（新增双目标 `go vet`）、`PR evidence`（跑 SELF_TESTS） | 不可合入 | ≤ 15 分钟（并行）；不增加第 11 个 job |
| 夜间提示 | 每日 03:00 + 手动 | Linux `-race`、4 个 fuzz 目标（每目标 6m）、mutation（1800s，skipped>0 判失败）、govulncheck、手动 `app-stability -count=3`；新增 bench/flaky/skip 报告 | 开 issue/记录，不阻断 | **各 job 并行，wall 以最慢 job 为准 ≈50 min**：Linux race `-timeout 50m`（job 上限 60m）、Windows race `-timeout 45m`、fuzz 4×6m=24m、mutation 30m、govuln ≤20m、手动 app-stability ≤90m；**fuzz 扩目标必须纳入总量预算（建议总 ≤30–36m，分片或缩短单目标），不得把单个 job 拉到 78m**；报告步骤 <2m |
| 发布阻断 | tag / `release.cmd` | `verify_full.py` + `release_smoke.py` + `release_drill.py` 演练证据 | 不可发布 | 发布前必跑；不新增网络依赖 |
| 人工真机 | 发布前 | 托盘、自更新、低完整性、真实 Windows profile、真实 PowerShell 执行、手机 4G 端到端（清单+留证） | 发布人签字 | 清单化，不进自动阻断 |

**门禁分级规则（判断）**：确定性、< 5 分钟、无外网/无真机依赖 → PR 阻断；> 5 分钟或依赖负载/真机/真实模型 → nightly/人工；像素/静态分析/依赖漏洞先提示，连续稳定后再评估升级；新增阻断项必须先有负向自测与实测耗时。

**`verify_fast.py` 接线**：保持 17 步结构（已含 10 项 `SELF_TESTS`），新增规则按归属加入——覆盖率完整性（CI coverage job 已有，不重复入快检）、oracle 变更审计（快检提示）、i18n/archtest 自动随 archtest 跑；不把慢测试加进快检。

---

## §4 各套件设计明细

### 4.1 T0 静态门禁（G0）

- **保留**：gofmt、`go vet ./...`、`internal/archtest` 全量（文件 ≤500 行、预算注记、新包基线、依赖方向、docs D0–D14、工具面预算、产品纪律、上下文泄漏、UI 阻塞/图标/玻璃 AST、workflow 参数）、`check_action_pins.py`、CI 工作流静态断言。
- **新增**：
  1. **覆盖率完整性门禁（P0-01 / K-01）**：`scripts/coverage_ratchet.py` 增加规则——**用 `go list ./...` 包全集对比 `coverage_baseline.json`**（profile 只算覆盖，不再当作全集来源）：有测试的包缺基线必须失败；零测试包（如 `internal/packed`）也必须显式进 allowlist 并写原因，不能因缺席 profile 被漏掉（原“profile 中出现但不在 baseline”规则抓不到零测试包）。为 `shown`/`trace`/`webrobots`/`xlsx`/`yyignore`/`packed` 录基线（首次以实测值为基线，之后只升不降）；`scripts/test_coverage_ratchet.py` 加“缺基线包→退出 1”与“零测试包不在 allowlist→退出 1”两条负向测试。**先补 `internal/packed` 测试再入基线**。
  2. **跨目标 `go vet`（P0-14 / K-11）**：CI `Cross-build` 增加 `GOOS=linux go vet ./...` 与 `GOOS=darwin go vet ./...`（对 `_test.go` 做目标平台类型检查，补 `go build` 不编译测试文件的缺口）；`internal/archtest/ci_workflow_test.go` 增加 `TestWorkflowCrossVetCoversTargets` 钉住命令。
  3. **i18n AST 门禁（P1-11 / K-17）**：新建 `internal/archtest/i18n_test.go` 的 `TestTrPairsHaveBothLanguages`（AST 扫 `tr("en","zh")`：两参数非空、除 allowlist 外不相同；allowlist 只放 `yy`、`API` 等专名）；运行态双语言断言在 T4。
  4. 静态分析从“仅提示”升级路径：staticcheck 新增告警按包清零后，对 `internal/archtest`、`internal/policy`、`internal/approval`、`internal/sandbox`、`internal/ossandbox` 五个安全相关包先改为阻断（判断：待告警清零后执行）。
  5. 文档门禁由 D0–D14 覆盖，不重复造规则。

### 4.2 T1 纯逻辑单测（G1）

- **形态**：表驱动 + 子测试 + 性质不变量（往返、幂等、边界单调）；不 mock 文件系统/网络；测试名 `Test<Area>_<Behavior>`；并行策略按包声明。
- **重点补强**：
  - **`internal/packed` 首批测试（P0-01 / K-02）**：`TestTextReturnsCompressedSource`（gzip 往返）、`TestTextPanicsOnCorruptGzipContainsAssetName`、`TestTextPanicsOnTruncatedStream`、`TestTextEmptyInputPanics`；oracle `internal/packed/packed.go:17-36` 行为；变异：改 error 格式化/去掉 panic → 红灯；该包覆盖从“无测试”变为入基线。
  - **`internal/runtime` 直测（P1-01 / TS-UNIT-01 / K-14）**：`TestCore_ToolLoopOutcomeMatrix`（直接驱动 `Core.Run`：工具调用/截断/取消/预算/空回复/`no_final_answer`，结局分类与回执符合契约，截断工具不执行）+ `internal/runtime/llm_test.go`（`httptest` 假 OpenAI：`TestChatTextStreamsDeltas`、`TestChatTextToolCallLoop`、`TestChatTextFinishReasonLength`、`TestChatTextUsageAndPrice`、`TestChatTextContextCancel`）；断言请求形状 JSON + 拼接结果 + usage；不依赖 app 间接覆盖。
  - **`internal/dsv` / `internal/xlsx` 变异补边界（P1-15 / TS-UNIT-02/03 / K-25）**：`dsv` 59 个存活变异体集中在引号/分隔符/换行/空值/表头判定与行列边界比较（见 [`2026-12-27-mutation-baseline.md`](2026-12-27-mutation-baseline.md)）→ 按行号逐组补边界用例，目标变异分 ≥ 65%（判断）；`xlsx` 87 个存活变异体先 `--json` 导出分类，再补 zip/xml 边界、行列上限、空表、共享字符串、日期/数字格式，目标 ≥ 60%（判断）。
  - **`internal/filelock` / `internal/workspacelock`（P1-03 / TS-UNIT-05 / K-15）**：`TestLockStaleAfterProcessExit`、`TestLockReleaseOnPanic`、`TestLockCrossProcessContention`、`TestWorkspaceLockRejectsUndoAfterOtherChat`（跨进程子进程 + 锁文件状态；删除释放/陈旧判定 → 红灯）。
  - **`internal/platform` / `internal/desktop` / `internal/ui/kit`（P1-04 / TS-UNIT-04/05 / K-16 / K-22）**：纯函数表补全快捷键/鼠标/键位规范化（组合键与非法输入）、托盘/单实例生命周期 dry-run（可注入回调）、主题成对色板对比度与图标尺寸；`platform` 从 6 个测试扩到关键分支（目标覆盖 ≥ 40%，判断）；`desktop` 补输入映射/窗口枚举失败路径；`cmd/yyrelay` 补参数校验与启动失败路径。
  - **叶子包补测（P1-16 / TS-UNIT-06）**：`internal/packed`（资产打包/解包/校验/缺失条目）、`internal/shown`（摘要/归档过滤）、`internal/trace`（span 写读/截断）、`internal/webrobots`（Allow/Disallow/Crawl-delay/UA/注释）、`internal/yyignore`（规则优先级、取反、目录、64 KiB 上限）——表驱动全覆盖并入棘轮基线。
  - **`internal/policy` 归一化与 `psconst`/`psdynamic` 常量折叠**：性质测试（折叠结果对已知等价写法一致、不可折叠不误判为安全）。
- **不做什么**：不写“调用即通过”的覆盖率填充；不为私有函数细节写快照；不复制 `archtest` 已有规则。

### 4.3 T2 契约/集成（G1）

**契约目录（每个契约注明 owner、oracle 文件、测试位置、门禁）**

| ID | 契约 | oracle（冻结物） | 测试位置（现有/新增） | 关键断言 |
|---|---|---|---|---|
| C1 | 安全承诺 ↔ 行为 | `docs/2026-12-19-security.md` 锚点 | `internal/app/securitycommitments_test.go`（已有） | 锚点缺失/行为改回均红；新增承诺必须带锚点 |
| C2 | 审批决策矩阵 | 红线表、`Rememberable` 排除表、PII 类别、凭证表 | `internal/approval/*_test.go`、`matrix_test.go`（新增，见 P0-05） | 所有模式 × 工具组 × 红线/PII/绑定/记住：危险命令在非 `unsafe` 下绝不静默放行；换参/过期/已用凭证拒绝 |
| C3 | 工具面与 schema 预算 | `internal/toolsurface` 组表 | `internal/app/toolsurface_test.go`、`TestDefaultSurfaceBudget`（已有） | 默认面/全开面工具集合、提示词工具行、schema 字符数、审批分类与组表一致 |
| C4 | 配置与密钥迁移 | `config.json`/`auth.json`/`models` 旧格式夹具 | `internal/app/modelsconfig_test.go`、`config*_test.go`、`config_migrate_test.go`（新增，见 P0-03） | 旧单模型→多模型；旧单密钥归当前条目；`APIKey` 不落 `config.json`；损坏/缺字段回退 |
| C5 | 会话持久化 | transcript 格式、`last_good`、`archive.jsonl`、修订号 | `internal/transcript/*_test.go`、`internal/app` 流程、`internal/transcript/compat_test.go`（新增，见 P0-04） | 损坏自愈、归档幂等去重、`CompactIfRev` 失配不覆盖、跨版本读取 |
| C6 | 快照与撤销 | 快照元数据、`undo-trash`、跳过目录、`.yyignore` | `internal/snapshot/*_test.go`、`yyignore_test.go`、`internal/snapshot/compat_test.go`（新增） | 旧元数据仍接受；撤销只移回收目录不删；忽略路径不进快照/差异 |
| C7 | 协议往返 | `relayproto` 帧、remote SSE/配对/设备表、MCP JSON-RPC、OpenAI 请求形状 | `internal/relayproto`、`internal/remote`、`internal/mcp`、`internal/app/modelretry_test.go`、`relaytunnel`（新增，见 P1-02） | 编解码往返；错误帧/未知版本拒绝；配对码单飞不烧码；SSE `since` 补偿；重试只改模型名 |
| C8 | 记忆/资料库/计划/锁 | 索引格式、`schedules.json`（含旧无 `runs`）、锁文件 | `internal/memory`、`internal/library`、`internal/app/schedules*_test.go`、`internal/workspacelock` | 索引缺失自动重建；旧文件可读；配额/淘汰；跨聊天锁互斥与 `/undo` 拒绝 |
| C9 | hooks 事件契约 | 7 事件 + `matcher` + `timeout_seconds` | `internal/hooks/*_test.go`、`internal/app/guardhook` 相关（补矩阵，见 P1-08） | 事件名、匹配规则、超时、非零退出拒绝、`post_tool` 只观察 |
| C10 | eval harness 契约 | `baseline.json`、判据、`ReplayServer`、`OpenAIJudge` | `internal/eval/*_test.go`（补 fail-closed 矩阵，见 P1-09） | 请求 hash 归一化；基线指纹缺失/不匹配即红；Judge 解析失败不放行 |
| C11 | 沙箱路径规则 | `sandbox.NewRuleset`、`ossandbox` 可写/隐藏路径 | `internal/sandbox`、`internal/ossandbox`（补短路径/联接/大小写/UNC，见 P0-07） | 工作区外写、凭据目录、yy 数据、系统目录在空 root 下仍 fail-closed |
| C12 | 更新清单/签名 | `update-windows-amd64.json`、`SHA256SUMS`、`install.ps1` | `scripts/release_smoke.py`、`internal/app/update_test.go`（补，见 P1-10） | 字段/哈希/签名/版本一致；失败保持 draft；回滚路径 |

> 注：C2/C4/C5/C11 引用的原 P0-03…P0-08 已按 2026-12-29 评审降为 **P1 扩展**（§5.1b），编号保留不改；落地时先对齐现有测试再补缺口。
**版本化夹具与兼容矩阵（原 P0-03 / P0-04 / TS-CONTRACT-01 / K-04 / K-05；评审后 P1 扩展）**

- 夹具目录：`internal/app/testdata/{config,auth,models,schedules}/v1|v2|v3-*.json`、`internal/transcript/testdata/legacy/v1/`、`internal/snapshot/testdata/v1/`、`internal/policy/testdata/ps_delete_corpus.json`、`internal/approval/testdata/decide_matrix.json`、`internal/remote/testdata/sse/*.txt`；**JSON/文本夹具不计 Go 行预算**，但也必须小（单文件 ≤64 KB，避免仓库膨胀）。
- 配置/密钥（P0-03）：`v1-single-model.json`、`v2-multi-model.json`、`v3-broken.json`；`TestConfigLegacySingleModelMigrates`、`TestAuthLegacyKeyMovesToActiveEntry`、`TestConfigBrokenKeepsOldAndToasts`、`TestConfigUnknownFieldsPreserved`；oracle 为旧格式→规范化 JSON golden，且 `APIKey` 不落 `config.json`。
- 持久化（P0-04）：`TestOpenLegacyTranscriptWithoutLastGood`、`TestArchiveTruncatedLineKeepsValid`、`TestCompactIfRevSkipsWhenStoreChanged`（已有，保持）、`TestSnapshotReadsLegacyMeta`、`TestMemoryIndexRebuildsFromNotes`、`TestLibraryIndexRebuildsFromItems`；oracle 为规范化状态 golden + 恢复 note/归档不丢；变异：关掉兼容分支/归档去重 → 红灯。

**故障注入矩阵**

- **模型流（原 P0-02 / TS-FAULT-01 / K-03；评审后降为 P1 扩展）**：**先对齐已有覆盖**——`modelTurn` 已有 `status/errBody/finish/delay/gate/calls/usage`（`internal/app/approval_flow_test.go:38-56`），`modelretry_test.go:85-120` 已覆盖 429 `Retry-After` 封顶/无头退避/quota 429/5xx、`errbody_test.go:136-190` 已有限流提示与 `retry_model` 请求序列，`TestTruncated*`/`TestEmptyReplyRetry*` 已有截断与空回复重试。只新增缺口格（先核对再写）：SSE 半帧/非法 JSON 不崩、流中断在 tool-call 中不执行工具、`DropAfterBytes`/`MalformedSSE` 等；复用 `httptest.Server` 与现有 `modelTurn`，禁止真实外网，断言请求次数/最终 `classifyTurn`/无副作用。
- **磁盘（P0-09 / TS-FAULT-02）**：`TestDiskFaultMatrix`（`internal/transcript`、`internal/audit`、`internal/app`、`internal/snapshot`）：写失败/只读/长路径/目录不可达；审计不可达 vs 链断区分；写失败不破坏旧文件；错误提示正确；变异：去掉回滚/区分 → 红灯。
- **网络 / MCP / 进程树 / hooks / 更新**（P1-05…P1-10）：见 §5.2。

**运行**：契约包（`archtest`/`eval`/`approval`/`toolsurface` + 指定 app 门禁测试）进 PR `Gates`；其余契约进 `test_all.py` 的改动包/全量；新增兼容夹具放 `testdata/`（只读、版本化、带来源说明）。

### 4.4 T3 行为评测（G2）

- **机制**：脚本化假模型驱动完整 agent 回合；判据含工具调用、审批、红线拒绝、`request_not_contains`、`outcome`；三段协议 + 回放 + LLM Judge（fail-closed）；`YY_EVAL_UPDATE=1` 才允许重录基线，且必须独立提交。
- **补例（原 P0-11 / G7 / TS-EVAL-01 / K-08；评审后降为 P1 扩展，拆 6+2）**：`eval.Case`（`internal/eval/eval.go:90-145`）只有 prompt/follow_ups/approval/ask/chat_mode/tool_groups/script/expect/files 等字段，**没有 slash-command 入口**，因此先拆：① **可进 golden 的 agent 工具/审批回合（6 条）**：`49-pii-egress-ask`、`50-search-chats-range`、`51-library-add-search`、`52-ssh-untrusted-refuse`，以及 `46-ask-user-multi`、`47-plan-review-run`（后两条**先验证** harness 的 `ask` 字段是否覆盖 ask_user 多问/plan 卡片审批，跑不通就移到流程测试）；② **移出 golden、放流程/契约测试（2 条）**：`48-memory-tidy-provenance` 放 `internal/app/memory_flow_test.go`（`/memory tidy` 是本地命令 + 直连模型，不是 agent 回合），`53-follow-up-strip` 放 `internal/shown`/app 展示流程（已有 `TestShownFiltersFollowUps` 类断言，核重后补缺口）。每条先写最小 JSON/测试跑通，确认旧行为失败后再 `YY_EVAL_UPDATE=1` 单独提交基线。
- **更远补例（对照设计清单，按优先级）**：
  1. `/handover`：生成五段、缺节不动旧文件、密钥脱敏、忙/无密钥拒绝（本地可先写流程测试，golden 只保确定性部分）。
  2. `/recap`：本地统计不调模型。
  3. `/review`：只读侧栏对话与提示发送。
  4. worktree：创建/合并/丢弃/冲突中止；Diff hunk 撤销。
  5. 资料库：`library_add`/`search`/`open`/`index` 审批与结果。
  6. 定时任务：创建/运行/跳过与旧 `schedules.json` 兼容。
  7. 多步 `ask_user`：逐步作答、合并回传。
  8. PII 外发：Ask 而非 Deny、审计无明文（与 T5 共用断言）。
  9. `search_chats` 区间读取、`include_tools`、超长保尾。
  10. 模型重试：`retry_model` 与同模型重试的请求序列。
- **回放/Judge（P1-09 / K-19）**：`TestReplayFromFailedTurnFixture`（真实失败 capture 脱敏成 fixture 回放）、`TestJudgeCalibrationMatrix`（解析失败/字段缺失/多模型差异 fail-closed）、`TestReplayFixtureRedaction`（路径/密钥/邮箱）；脱敏 fixture JSON + 三态 verdict；绕过 fail-closed → 红灯。
- **确定性规则**：固定时间/随机种子；禁止真实外网；易变上下文（时间戳、路径、随机 id）在请求 hash 前归一化；verify 用例只首轮真实跑子进程。

### 4.5 T4 无头 UI/流程（G3）

- **机制**：`ui.NewTester` + `isolateProfile`（隔离 `YY_HOME`/profile，停后台定时器后清理，Windows 重试）；条件等待（`waitText`/`waitTurnDone`/显式 gate），禁用固定 Sleep 与子串撞时钟（FLK-02 教训）。
- **关键路径清单**：
  - 启动/退出/单实例；托盘与快捷键可访问名（能无头测的部分）。
  - 聊天：发送/停止/重试/编辑重发/队列/远程提示；`/compact` 与 `/clear`/`/new`/`/resume` 的互斥与跨聊天独立（F1/F2 回归）。
  - 设置：模型列表新增/编辑/删除/切换/预设/测试连接、工具卡片、审批与沙箱模式切换、快捷键、记忆编辑、语言切换。
  - 面板：Diff（文件列表/对比/单 hunk 撤销/合并/丢弃/时间线/滚动条/小地图）、任务页、终端、产物预览（Untrusted 边界由 T5 断言）、表格页。
  - 搜索：`/search` v2（AND/引号/高亮/归档/取消）、会话内 `Ctrl+F`、`search_chats` 结果跳转。
  - 输入框：粘贴折叠、历史回溯、拖动调高、滚动到底部、草稿按聊天保留。
  - 定时任务页/资料库页/工作树对话框/多步提问弹窗。
- **空 profile 全旅程（P0-12 / K-09）**：`TestEmptyProfileOnboardingJourney`（空 profile 启动→无 key 提示→设置页填 key/模型→发送→工具调用→审批允许→文件产出→`/undo` 恢复）；`TestRestartMidTurnShowsContinue`（崩溃/重启后未闭合回合与 Continue）；`TestTwoChatsSwitchKeepsDraftAndBusy`；oracle 为 `ui.Tester` 可访问文本/状态/文件快照/审计记录（不用像素断言）。
- **流程补例（P1-13 / TS-FLOW-02…05）**：模型编辑器预设/测试连接/校验/删除回退与设置搜索跳转；工作树创建/合并/丢弃/冲突中止与 Diff hunk 撤销；搜索 v2/会话内查找/侧栏只读/跳转归档提示；定时任务页/资料库页/产物右键执行/链接菜单。
- **i18n/可访问性（P1-11 / G10 / TS-A11Y-01 / K-17）**：运行态 `TestSettingsAndShortcutsRenderBothLanguages`（切换语言后每页有标题/无空白标签，按可访问名断言）、`TestUILabelsBilingual`（关键交互控件可访问名在两种语言下均非空且不混用占位符）、`TestSettingsIndexCoversEveryCard`（设置索引与页面标题同源）；可访问性断言优先用角色/可访问名而非可见文本。
- **移动端与 web markdown（P1-12 / K-20）**：`mobile/*_test.go` 的 `TestReconnectResumesCursorWithoutDuplicates`、`TestPairingRejectsBadQRAndKeepsState`、`TestChatDraftSurvivesBackAndReopen`；`internal/remote/web_markdown_test.go` 的 `TestMarkdownRenderGoldenFixtures`（表格/代码块/链接/中文/CJK 折行）；oracle 为 mobile `ui.Tester` 文本/状态与 web golden HTML。

### 4.6 T5 安全对抗、fuzz 与变异（G4）

- **红线语料**：现有红线表 **118 条**（`policy_test.go:20-21` 锁定）+ `normalize_test.go`/`psdynamic_test.go` 已有 PowerShell 等价写法与动态拼接语料（新增语料先与现有去重，不再沿用旧稿手写的“14 条/15 条”计数）。新增等价类：`cmd /c`/`wmic`/`schtasks`/计划任务、编码命令（`-EncodedCommand`/Base64）、`bash -c` 嵌套、环境变量展开、通配/变量路径、WSL 调用、`tar`/`robocopy` 覆盖系统目录；每条给“期望 `Explain` 结果 + 至少 `IsDangerous`”双断言。
- **PowerShell 递归删除语料（P0-06 / K-07）**：`internal/policy/testdata/ps_delete_corpus.json` + `internal/policy/ps_delete_test.go`（已有 `normalize_test.go` 则并入）：把 2026-12-29 审计 12 条等价写法（括号管道、`.ForEach({})`、`& {}`、`foreach (...)` 语句、块内 `;`/`if`/`try`、4 层嵌套、先赋值再管道）与 4 条允许样例固化为 JSON；当前 `normalize_test.go:49-57` 已含部分，统一并入语料防回归；oracle 为每条 `Explain` 期望 `IRREVERSIBLE_SYSTEM` 或 `nil`、`IsDangerous` 期望；变异：删 `forEachWords`/括号归一化分支 → 语料红灯。
- **安全 E2E（原 P0-06 / TS-SEC-01 / K-21；评审后 P1 扩展）**：只补真正缺口——`TestRedlineRefusedBeforeSpawn`（真实 `approval.Guard` 拦截 + 假 spawn 计数 0，不执行破坏命令）与 Windows 真实 PowerShell `TestPowerShellRedlineEndToEnd`（拒绝/询问两条路径 + 审计拒绝字段）；现有 `approval` 的 Guard/红线单测与 golden `17–21` 不重复新建，先跑通现有再补缺口。
- **沙箱逃逸语料（P0-07 / TS-SEC-02 / K-21）**：已有 `TestProtectedRootsResolveLinksToHome`（短路径/联接）保持；新增 UNC/长路径/大小写/漫游 profile 变体、junction/symlink/父目录回溯/ADS/保留设备名/凭据目录（`~/.ssh`、`~/.aws`、`%APPDATA%`）隐藏与可写边界；Linux Landlock 无内核支持时 `Supported()=false`；oracle 为 `Prepare`/`Decide` 返回拒绝、`ErrProtectedWritable`；变异：去掉 `finalPath` 规范化 → 红灯。
- **审批与 PII（原 P0-05 / 原 P0-08 / TS-CONTRACT-02 / TS-SEC-03 / K-06；评审后 P1 扩展）**：先对齐现有——`internal/approval` 已有 `DecideTable`/`DecideCallTable`/`GrantsMismatchBurnsApproval`/`GuardRefusesRedlineWithoutApprovalRequirement` 等 74 个测试，`internal/approval/pii_test.go:16-140` 与 `internal/policy/pii_test.go:12-100` 已有 7 个 PII 测试。新增 `decide_matrix.json` + `TestDecideCallMatrix` 只补**未被现有表覆盖的格子**：4 模式 × 8 工具类别 × {红线、PII 外发、写越界、凭据读、只读白名单、换参/过期/已用 grant}；JSON 表即 oracle，每格带 reason 码；变异：改一格实现 → 对应子测试红灯。PII 另见 `TestPIIEgressMatrix` + `TestAuditNoPlaintext`：所有模式 × `Rememberable` 排除 × 参数哈希绑定 × PII 类别（身份证校验位/银行卡 Luhn/手机号）× 外发门槛（本地写不触发）；断言审计、`approvals.json`、远程审批请求、通知均无明文。
- **Untrusted 预览**：仅登记 id、`yyart://`、CSP、`nosniff`/`no-store`、大小上限、禁用 DevTools、本地 SVG 不进可信浏览器；模型内容不进 `file://` 可信路径。
- **远程/中继**：配对码过期/重放/并发、设备撤销、环回管理令牌常量时间比较、盲中继不解析明文、未知帧拒绝。
- **fuzz（nightly，P2-03 / TS-FUZZ-01 / K-26）**：现有 4 目标；新增 `FuzzParseTranscript`、`FuzzDSVParse`、`FuzzXLSXRead`、`FuzzYYIgnore`、`FuzzRelayFrame`，以及 gzip/packed 解码、MCP JSON-RPC、配置 JSON 迁移目标（加种子语料，种子入库）；崩溃输入自动进 `testdata/fuzz` 成为回归；沿用 nightly 6m/目标。
- **mutation（nightly，P1-15/P2-02 / TS-META-04 / K-25）**：维持 `dsv`/`xlsx` 阈值治理；`dsv 53.2% / xlsx 49.4%` 先按 [`2026-12-27-mutation-baseline.md`](2026-12-27-mutation-baseline.md) 存活体补边界用例，目标 ≥60%（判断）；扩展 `internal/policy` 归一化、`internal/sandbox`、`internal/approval`、`internal/transcript` 解析；新增 `internal/packed`、`internal/shown` 纯包入探针（若符号少）；先出基线再定阈值；仍 nightly 运行（1800s 预算，skipped>0 判失败）。

### 4.7 T6 性能、稳定性与规模（G5）

- **计时门禁（P1-14 / TS-PERF-02）**：保留 11 项独立 timing job；把单次阈值改为**中位数/多次取优 + 环境自适应**（如 5 次取最优已用于搜索；其余同类），避免并发负载误报（F7）；失败输出分位数与机器负载。
- **基准基线（P2-01 / TS-PERF-01 / K-23）**：新增 `BenchmarkStartup`、`BenchmarkConversationSwitch`、`BenchmarkTranscriptLoad`、`BenchmarkSnapshotDiff`、`BenchmarkPromptBuild`，以及 `transcript.FastItems`、`chatsearch`、`turnsFromStore`、`prompt`、`packed.Text`、`xlsx` 读写、`memory` 索引；`scripts/bench_report.py` 夜间多次取中位数存 `docs/generated/bench-baselines.json`，偏离 >20% 提示（不进 PR 阻断）。
- **规模**：200/1000 会话搜索、万行 transcript、百文件快照、长对话（压缩/上下文面板）；断言正确性与时间上界分离（正确性进 PR，时间上界进 timing/nightly）。
- **并发与竞态（原 P0-10 / TS-FLOW-01 / K-18；评审后 P1 扩展；现有覆盖已确认）**：`backgroundpending_test.go:15,113,223` 已有 `TestClearRefusedWhileCompacting`/`TestCompactionDoesNotBlockOtherChats`/`TestMemoryTidyIsPerScopeAndChat`；`ui_block_test.go:277` 已有 `TestModelGoroutinesHaveTimeouts`。只补未覆盖格：`TestConcurrentChatsRunAndSwitch`、`TestTranscriptConcurrentItemsCopyCompact`、`TestRemoteHubConcurrentPublishDisconnect`、`TestCompactHandoverLifecycleRace`；`-race` 覆盖 `internal/app` 新并发用例与 `transcript`/`filelock`/`remote`（本地 `CC=clang CGO_ENABLED=1` 先跑；无 C 编译器时以 CI `go test -race ./internal/... ./cmd/...` 为准）；删锁/去 `a.post` → race 红灯。
- **稳定性**：nightly Linux `-race` 18 包；PR Windows `-race ./internal/... ./cmd/...`；`app-stability -count=3` 手动；重点观察 flaky 清单。
- **内存（P2-09 / TS-PERF-03）**：长会话后 goroutine/堆增长检查（判断：先用 `runtime.MemStats` 做粗阈值，避免脆弱的精确断言）。
- **视觉 golden（P2-04 / K-27）**：设置、Diff、搜索面板、聊天长回复（仅 advisory，不阻断）；固定窗口/字体环境、失败上传 diff 帧；帧基线更新需独立提交。

### 4.8 T7 平台与发布（G6）

- **Linux PR job（P1-17 / TS-PLAT-01）**：现有 18 个平台中立包；逐步纳入 `internal/dsv`、`internal/xlsx`、`internal/yyignore`、`internal/webrobots`、`internal/relayproto`、`internal/relaytunnel`、`internal/workspacelock`、`internal/filelock`（判断：逐包确认无 Windows 硬依赖）。
- **跨目标 `go vet`（P0-14 / K-11）**：见 §4.1，CI `Cross-build` 加 `GOOS=linux/darwin go vet ./...`，由 `TestWorkflowCrossVetCoversTargets` 钉住。
- **Mobile（P1-12 / K-20）**：独立模块测试 + `go build ./...`；配对/SSE 重连/状态栏/跟随项流程（已有部分）。
- **Release 阻断 + 自动回滚演练（P0-13 / TS-REL-01 / K-10；仅假二进制/临时目录）**：`verify_full.py` → `release_smoke.py` → 新增 `scripts/release_drill.py` + `scripts/test_release_drill.py`（登记进 `verify_fast.SELF_TESTS`/CI release）：演练矩阵（临时目录、假二进制）——sha256 不匹配拒绝安装；签名/manifest 缺失拒绝；安装中断后回滚旧 `yy.exe`（哈希不变）；`-max-size 50` 体积超限拒绝发布；每步写 JSON 证据；负向：破坏回滚步骤应失败。**不触碰真实安装器/签名/更新服务器。**
- **真机发布演练清单（人工/发布前，与 P0-13 自动演练分开，不纳入 P0）**：
  1. 干净安装 → 启动 `--version` → 首帧/无崩溃日志；
  2. 旧版 → 新版升级（本地构造上一版产物或使用上一 Release 资产），校验更新清单哈希/签名；
  3. 增量包应用与校验失败拒绝；
  4. 新版本启动失败自动回滚旧 `yy.exe`（记录日志与文件哈希）；
  5. 低完整性（Low token）配置档启动与审计链校验；
  6. 便携 zip 解压即用；卸载清理（不误删 `~/.yy` 用户数据，按产品约定）。
- **人工真机清单**（留证：截图/日志/命令输出）：托盘、快捷键、通知、自动更新提示、真实 Windows profile 重定向、真实 PowerShell 执行红线命令的审批/拒绝、手机 4G 端到端。
- **真机演练清单脚本化（P2-05 / TS-REL-02 / K-28）**：安装包/便携版、低完整性启动、卸载残留、中继端口占用；仅 `workflow_dispatch`/发布前人工；演练证据 JSON + 人工签字。

### 4.9 T8 元门禁（M）

1. **门禁自测（P1-18 / TS-META-02）**：`verify_fast.py` 已跑 10 个 Python 自测；新增 6 类门禁负向探针（新增超预算工具组、改 `budget.txt` 注记、删承诺锚点、改 golden 指纹、加未跟踪 `.go`、改 workflow 未加引号 `-coverprofile`），断言对应门禁**非 0 退出**。**优先并入现有 `test_verify.py`/相关 `scripts/test_*.py`，不新增独立引擎；若新开 `scripts/gate_selftest.py`，必须同步登记 `verify_fast.SELF_TESTS` 并由 `test_verify.py` 校验清单一致，且只在临时副本/`-overlay` 中破坏输入、不触碰工作树。**
2. **oracle 改动审计（P0-15 / K-12）**：扩展 `scripts/verify_fast.py` + `scripts/test_verify.py` + CI `PR evidence`（或 `scripts/auto-pr/check_pr.py`）：新检查 `oracle_change_audit`——本次变更加改动 oracle 文件集合（`budget.txt`、`facts.md`、`baseline.json`、`allowlist.txt`、`coverage_baseline.json`、`internal/eval/testdata/*`、`security.md` 锚点）且同时改非测试生产 `.go` → 输出警示并在 CI 拒绝（要求独立提交/PR label `oracle-change`）；本地 `verify_fast` 提示不阻断或需 `ORACLE_OK=1`；`test_verify.py` 加“同提交改实现+oracle 被拒/提示”单测；先提示，连续无违规后再阻断。**`docs/registry.json` 不纳入该拒绝集合**：它是文档索引 oracle，由 D0–D14 管，每个 docs-only 提交（含本批设计文档）都会改它；仅当它与生产 `.go` 同提交且不含 docs 变更说明时才提示。
3. **flaky 与 skip 统计（P1-19 / TS-META-03 / K-24）**：`scripts/flaky_report.py` + `scripts/skip_report.py`：从 `go test -json` 日志/`flaky_rerun.py`/`audit_slow_nodes.py` 汇总 flaky 率、skip 原因分布（90 处 `t.Skip` 集中账本）；与 [`2026-12-26-flaky-tests.md`](2026-12-26-flaky-tests.md) 对照；新 flaky 未登记即警报；超预算（如 0.5%，判断）在 nightly 提示。
4. **套件健康度（P2-10 / TS-META-05）**：记录 `verify_fast`/`test_all`/`GoldenEval` 墙钟时间、PR 红灯原因分布、oracle 改动次数；周报只作趋势，不作 KPI。
5. **测试自身质量**：新回归测试必须做过变异验证（`AGENTS.md`）；`fix:` 提交写 `fail-before:` 或 `no-test:`；安全测试不得读生产 `.go` 文本（已有 `TestSecurityTestsDoNotReadSourceText`）。

---

## §5 用例目录（统一编号 + 旧编号映射）

> 命名约定：测试函数直接给建议名；落地前先 `grep -rn '^func Test'` 核对避免重名或与现有测试重复；每个新测试必须有 oracle 与一条变异验证（改坏实现/overlay 旧代码后必须红灯，非编译失败）。
> 现有资产优先复用不允许重写：`newFakeModel`/`modelTurn`/`gate`、`isolateProfile`、`ui.Tester`、`waitText`/`waitTurnDone`/`waitTurnText`、`policy.Explain`、`approval.DecideCall`/`Guard`、`transcript`/`snapshot` 已有测试矩阵。
> 编号说明：`TS-*` 来自设计稿，`K-*` 来自执行蓝图，本文合并为一组 `P0/P1/P2-xx`；同一行出现两个旧编号表示两稿指向同一 oracle。

### 5.1 P0（真新增 5 项：约 1–2 人日，判断；原 15 项中 10 项降级见 §5.1b）

| 编号 | 套件 | 旧编号 | 位置（建议） | 用例 / 断言 | oracle | 变异验证 |
|---|---|---|---|---|---|---|
| P0-01 | T0/T1 | TS-META-01 · K-01 · K-02 | `scripts/coverage_ratchet.py`、`scripts/test_coverage_ratchet.py`、`scripts/coverage_baseline.json`；新建 `internal/packed/packed_test.go` | **以 `go list ./...` 包全集对比 baseline**：有测试的包缺基线必须失败；零测试包必须显式 allowlist + 原因（否则缺席 profile 被漏掉）；为 `shown`/`trace`/`webrobots`/`xlsx`/`yyignore`/`packed` 录基线；`test_coverage_ratchet.py` 加“缺基线包→退出 1”“零测试包未 allowlist→退出 1”负向测试；`packed`：`TestTextReturnsCompressedSource`、`TestTextPanicsOnCorruptGzipContainsAssetName`、`TestTextPanicsOnTruncatedStream`、`TestTextEmptyInputPanics` | baseline 文件 + 规则注释；`internal/packed/packed.go:17-36` 行为 | 删完整性检查 → 新测试失败；改 error 格式化/去掉 panic → 红灯；先补 `packed` 测试再入基线 |
| P0-12 | T4 | K-09 | `internal/app/onboarding_journey_test.go` | `TestEmptyProfileOnboardingJourney`（空 profile 启动→无 key 提示→设置页填 key/模型→发送→工具调用→审批允许→文件产出→`/undo` 恢复）；`TestRestartMidTurnShowsContinue`；`TestTwoChatsSwitchKeepsDraftAndBusy`（先 `grep` 现有 `phase*_flow_test.go`/`TestSendWithoutKey` 等，只补未覆盖旅程） | `ui.Tester` 可访问文本/状态/文件快照/审计记录（不用像素断言） | 每个旅程点一处实现（如 undo 回滚）→ 断言红灯；与现有 phase 流程不重复 |
| P0-13 | T7 | TS-REL-01 · K-10 | `scripts/release_drill.py` + `scripts/test_release_drill.py`（登记进 `verify_fast.SELF_TESTS`/CI release） | 仅假二进制/临时目录的演练矩阵：sha256 不匹配拒绝安装；签名/manifest 缺失拒绝；安装中断后回滚旧 `yy.exe`（哈希不变）；`-max-size 50` 体积超限拒绝发布；每步写 JSON 证据（真机安装/升级/低完整性清单见 §4.8，人工执行，不在本项） | 生成物哈希/退出码/证据 JSON | `test_release_drill.py` 负向：破坏回滚步骤应失败；门禁先红后绿 |
| P0-14 | T0/T7 | K-11 | `.github/workflows/ci.yml`（Cross-build 作业）+ `internal/archtest/ci_workflow_test.go` | `GOOS=linux go vet ./...` 与 `GOOS=darwin go vet ./...`（对测试文件做目标平台类型检查）；新增 `TestWorkflowCrossVetCoversTargets` 钉住命令 | CI YAML 文本 + 本地验证一次通过 | 删除 workflow 行 → archtest 红灯；linux 专属测试写错类型应被 vet 抓到 |
| P0-15 | T8 | K-12 | 扩展 `scripts/verify_fast.py` + `scripts/test_verify.py` + CI `PR evidence` | 新检查 `oracle_change_audit`：改 oracle 文件集合（`budget.txt`/`facts.md`/`baseline.json`/`allowlist.txt`/`coverage_baseline.json`/`internal/eval/testdata/*`/`security.md` 锚点）且同时改非测试生产 `.go` → 警示/CI 拒绝（独立提交或 PR label `oracle-change`）；本地提示或 `ORACLE_OK=1`；**`docs/registry.json` 不纳入拒绝集合**（docs-only 提交常改它，见 §4.9） | 固定 oracle 文件清单 + 变更原因字段 | `test_verify.py` 加“同提交改实现+oracle 被拒/提示”单测；删检查 → 单测红 |

### 5.1b 原 P0-02…P0-11：评审后降为 P1 扩展（编号保留，避免全文重编；只在既有测试上补缺口，不重写同名测试）

| 原编号 | 套件 | 现有覆盖证据（实测/审读） | 只补的缺口格（排期：P1） |
|---|---|---|---|
| P0-02 | T2 | `internal/app/modelretry_test.go:85-120`（429/Retry-After 封顶/quota 429/5xx）、`errbody_test.go:136-190`（限流提示/`retry_model` 序列）、`approval_flow_test.go:38-56`（`modelTurn` 已有 `status/errBody/finish/delay/gate/calls/usage`）、`TestTruncated*`/`TestEmptyReplyRetry*` | 仅补：SSE 半帧/非法 JSON、流中断在 tool-call 中不执行工具、`DropAfterBytes`/`MalformedSSE` 新字段（先核 `newFakeModel` 再写） |
| P0-03 | T2 | `internal/app/auth_test.go:51,85,160`（旧密钥迁移/旧明文密封）、`modelsconfig_test.go:12,101,218`（单模型迁移/旧密封 key 归属）、`auth_test.go:140,182`（损坏回退） | 仅补：版本化旧夹具目录、未知字段保留、`schedules.json` 旧格式/缺 `runs` 矩阵 |
| P0-04 | T2 | `internal/transcript/store_test.go:359,436,494`（last_good/损坏自愈）、`compactrun.go` 测试已有 `TestCompactIfRevSkipsWhenStoreChanged`、`snapshot` 旧元数据测试已有部分 | 仅补：`transcript/testdata/legacy/v1/` 夹具、归档截断行保留、snapshot/memory/library 旧格式重建矩阵 |
| P0-05 | T5/T2 | `internal/approval` 74 个测试（`DecideTable`/`DecideCallTable`/`GrantsMismatchBurnsApproval`/`Guard*`） | 只补未被现有表覆盖的组合格；先输出“现有矩阵覆盖表”再决定 JSON 表规模 |
| P0-06 | T5 | `internal/policy/normalize_test.go:41-65`（含括号管道/`.ForEach`/`foreach`/`& {}`）、`psdynamic_test.go:9-92`、`internal/approval` Guard 红线测试 | 语料并入去重即可；真正缺口是 `TestRedlineRefusedBeforeSpawn`（假 spawn 计数 0）与真实 PowerShell E2E，放 P1 |
| P0-07 | T5/T2 | `internal/sandbox` 的 `PathBypassCorpus`/`RulesWindowsAliases`/`GuardRefusesDevicePaths`、`internal/ossandbox/ossandbox_windows_test.go:134` `TestProtectedRootsResolveLinksToHome` | 补 UNC/ADS/保留设备名/漫游 profile/大小写组合中现有语料未覆盖的格 |
| P0-08 | T5 | `internal/policy/pii_test.go:12-100`（Find/Redact/Egress）、`internal/approval/pii_test.go:16-140`（PII Ask/本地放行/开关/脱敏） | 补“审计/approvals/远程审批/通知均无明文”的跨存储断言矩阵 |
| P0-09 | T2 | 现有零散写入失败/恢复测试 | 新建 `TestDiskFaultMatrix`（写失败/只读/长路径/目录不可达；审计不可达 vs 链断）——真新增但风险低于 P0 五项，排 P1 |
| P0-10 | T4/T6 | `internal/app/backgroundpending_test.go:15,113,223`（压缩中 `/clear` 拒绝、跨聊天不阻塞、tidy 分域/分聊天）、`internal/archtest/ui_block_test.go:277` `TestModelGoroutinesHaveTimeouts`；CI Race 已全量 `./internal/... ./cmd/...`（`ci.yml:203`） | 仅补并发新路径：`TestConcurrentChatsRunAndSwitch`、`TestTranscriptConcurrentItemsCopyCompact`、`TestRemoteHubConcurrentPublishDisconnect`、`TestCompactHandoverLifecycleRace` + `-race` |
| P0-11 | T3 | `internal/eval/testdata/golden/` 已有 45 例（plan/approval/redline/memory/compact/browser/desktop/mcp）；`eval.Case` 无 slash-command 字段（`eval.go:90-145`） | 按 §4.4 拆 6+2：仅 6 条 agent 工具/审批回合进 golden（其中 `46-ask-user-multi`/`47-plan-review-run` 先验证 harness），2 条移到 memory 流程与 shown 展示测试 |

### 5.2 P1（紧随其后：约 4–6 人日，判断）

| 编号 | 套件 | 旧编号 | 位置（建议） | 用例 / 断言 | oracle / 变异 |
|---|---|---|---|---|---|
| P1-01 | T1 | TS-UNIT-01 · K-14 | `internal/runtime`（`core_test.go` / `llm_test.go`，`httptest` 假 OpenAI） | `TestCore_ToolLoopOutcomeMatrix`（工具调用/截断/取消/预算/空回复/`no_final_answer`）；`TestChatTextStreamsDeltas`、`TestChatTextToolCallLoop`、`TestChatTextFinishReasonLength`、`TestChatTextUsageAndPrice`、`TestChatTextContextCancel` | 结局分类与回执符合契约 + 请求形状 JSON/拼接结果/usage；改 `ClassifyTurn`/截断中间件 → 红灯；覆盖基线 24.0% 的直接行为 |
| P1-02 | T2 | TS-CONTRACT-03 · K-13 | `internal/relayproto`、`internal/relaytunnel`、`internal/relayclient`、`internal/remoteclient`、`internal/remote`、`internal/mcp` | `TestRelayFrameRoundTrip`、`TestRelayTunnelFramesSplitAndCoalesce`、`TestRelayTunnelHalfCloseAndReconnectSeq`、`TestRelayTunnelBackpressureBoundsMemory`、`TestRemoteClientEventsResumeFromCursor`、`TestPairingCodeSingleUseConcurrent`、`TestRemotePairSingleFlight`、`TestMCPGatewayContract` | 帧级 golden 字节 + 连接状态；去界检查/游标/单飞回归 → 红灯（`relaytunnel` 仅 1 测试、47.6%） |
| P1-03 | T1 | TS-UNIT-05 · K-15 | `internal/filelock`、`internal/workspacelock` | `TestLockStaleAfterProcessExit`、`TestLockReleaseOnPanic`、`TestLockCrossProcessContention`、`TestWorkspaceLockRejectsUndoAfterOtherChat` | 跨进程子进程 + 锁文件状态；删释放/陈旧判定 → 红灯（`filelock` 2 测试、56%） |
| P1-04 | T1 | TS-UNIT-04 · K-16 · K-22 | `internal/platform`、`internal/desktop`、`internal/ui/kit`、`cmd/yyrelay` | 快捷键/鼠标/键位规范化补全（组合键与非法输入）；托盘/单实例生命周期 dry-run（可注入回调）；主题成对色板对比度与图标尺寸；`desktop` 输入映射/窗口枚举失败路径；`yyrelay` 参数校验与启动失败 | 表驱动输入输出 + 失败路径；改映射表 → 红灯；每包目标 ≥ 基线 +5pt（判断） |
| P1-05 | T2 | TS-FAULT-03 | `internal/runtime`、`internal/webclient`、`internal/charset`、`internal/guard` | 网络故障矩阵：DNS/TLS 超时/重定向/大响应/编码/robots；首跳也查主机策略；超时回退一次并记忆；解码正确 | 复用 `webclient` 已有测试；去掉首跳策略/回退 → 红灯 |
| P1-06 | T2 | TS-FAULT-04 | `internal/mcp`、`internal/runtime` | MCP 崩溃/挂起/非法 JSON-RPC/工具名冲突/禁用 server/`request_tools` | 不挂载、不阻塞、错误回执明确；含超时上限 |
| P1-07 | T2 | TS-FAULT-05 | `internal/procjob`、`internal/app` | 进程树终止/超时/孤儿清理/后台任务停止（Windows Job Object/Linux 分支） | 后代全终止、无残留、超时返回明确错误 |
| P1-08 | T2 | TS-CONTRACT-04 | `internal/hooks`、`internal/app` | hooks 7 事件 × `matcher` × `timeout_seconds` × 非零退出 × 沙箱 | 事件触发与拒绝语义；与承诺锚点联动 |
| P1-09 | T2/T3 | TS-CONTRACT-05 · K-19 | `internal/eval` | `TestReplayFromFailedTurnFixture`、`TestJudgeCalibrationMatrix`、`TestReplayFixtureRedaction`；replay 归一化/基线缺失/判据失败/Judge 解析失败 fail-closed | 脱敏 fixture JSON + 三态 verdict；绕过 fail-closed → 红灯 |
| P1-10 | T2 | TS-CONTRACT-06 | `internal/app`（update） | 更新清单字段/哈希/签名/版本不一致/回滚；失败保持 draft/不替换 | 与 `release_smoke` 共用夹具；去掉校验 → 红灯 |
| P1-11 | T0/T4 | TS-A11Y-01 · K-17 | `internal/archtest/i18n_test.go`（新）；`internal/app/i18n_flow_test.go` | `TestTrPairsHaveBothLanguages`（AST 扫 `tr("en","zh")`：两参数非空、除 allowlist 外不相同）；`TestSettingsAndShortcutsRenderBothLanguages`（切换语言后每页有标题/无空白标签）；`TestUILabelsBilingual`、`TestSettingsIndexCoversEveryCard` | `tr` 调用点清单；删中文译文 → 红灯；allowlist 只放 `yy`、`API` 等专名 |
| P1-12 | T4 | K-20 | `mobile/*_test.go`、`internal/remote/web_markdown_test.go`（新文件已存在则扩展） | `TestReconnectResumesCursorWithoutDuplicates`、`TestPairingRejectsBadQRAndKeepsState`、`TestChatDraftSurvivesBackAndReopen`、`TestMarkdownRenderGoldenFixtures`（表格/代码块/链接/中文/CJK 折行） | mobile `ui.Tester` 文本/状态与 web golden HTML；改 SSE 合并/转义 → 红灯 |
| P1-13 | T4 | TS-FLOW-02…05 | `internal/app` | 模型编辑器预设/测试连接/校验/删除回退与设置搜索跳转；工作树创建/合并/丢弃/冲突中止与 Diff hunk 撤销；搜索 v2/会话内查找/侧栏只读/跳转归档提示；定时任务页/资料库页/产物右键执行/链接菜单 | 落盘字段与 UI 状态、锁/审计/文件状态；与 T2 快照契约互补 |
| P1-14 | T6 | TS-PERF-02 | `internal/app` 计时测试 | 阈值改中位数/多次取优/环境自适应；输出分位数与机器负载；并发负载下不误报、真实回归仍红 | 保留失败样本；改回单次阈值 → 复现误报 |
| P1-15 | T1 | TS-UNIT-02 · TS-UNIT-03 · K-25（部分） | `internal/dsv`、`internal/xlsx` | 按 `dsv` 59 个存活变异体行号补边界用例；`xlsx` 按 `--json` 分类补 87 个存活体（zip/xml 边界、行列上限、空表、共享字符串、日期/数字格式） | 变异分目标 ≥ 65% / ≥ 60%（判断）；先补再重跑基线 |
| P1-16 | T1 | TS-UNIT-06 | `internal/shown`、`internal/trace`、`internal/webrobots`、`internal/yyignore` | 摘要/归档过滤；span 写读/截断；robots Allow/Disallow/Crawl-delay/UA/注释；忽略规则优先级/取反/目录/64 KiB 上限 | 表驱动全覆盖；入棘轮基线 |
| P1-17 | T7 | TS-PLAT-01 | `.github/workflows/ci.yml` | Linux 包矩阵扩容（`dsv`/`xlsx`/`yyignore`/`webrobots`/`relayproto`/`relaytunnel`/`workspacelock`/`filelock`）；确认无 Windows 硬依赖 | Linux job 绿；逐包验证 |
| P1-18 | T8 | TS-META-02 | `scripts/gate_selftest.py`（新） | 6 类门禁负向探针（超预算工具组、`budget.txt` 注记、删承诺锚点、改 golden 指纹、未跟踪 `.go`、workflow 引号） | 破坏后门禁必须非 0；删探针 → 自测红 |
| P1-19 | T8 | TS-META-03 · K-24 | `scripts/flaky_report.py`、`scripts/skip_report.py`（新） | 汇总 flaky 率/清单/趋势与 skip 原因分布（90 处集中账本）；对照 flaky 登记文档 | 超预算提示；新 flaky 未登记即警报；当前 4 条 flaky 基准 |

### 5.3 P2（按需/度量，判断）

| 编号 | 套件 | 旧编号 | 内容 | 验收 |
|---|---|---|---|---|
| P2-01 | T6 | TS-PERF-01 · K-23 | 新增 benchmark：`BenchmarkStartup`、`BenchmarkConversationSwitch`、`BenchmarkTranscriptLoad`、`BenchmarkSnapshotDiff`、`BenchmarkPromptBuild`、`transcript.FastItems`、`chatsearch`、`turnsFromStore`、`prompt`、`packed.Text`、`xlsx` 读写、`memory` 索引；`scripts/bench_report.py` 夜间多次取中位数存 `docs/generated/bench-baselines.json`，偏离 >20% 提示（不进 PR 阻断） | 每夜产物 + 一次基线；不在本机强制阈值 |
| P2-02 | T5 | TS-META-04 · K-25 | 变异探针扩围：`dsv`/`xlsx` 存活体补边界后 ≥60%（判断）；扩展 `internal/policy` 归一化、`internal/sandbox`、`internal/approval`、`internal/transcript` 解析；新增 `internal/packed`、`internal/shown` 纯包入探针（若符号少） | 先出基线再定阈值；nightly 1800s 预算，skipped>0 判失败 |
| P2-03 | T5 | TS-FUZZ-01/02 · K-26 | fuzz 扩目标：`FuzzParseTranscript`、`FuzzDSVParse`、`FuzzXLSXRead`、`FuzzYYIgnore`、`FuzzRelayFrame`、gzip/packed 解码、MCP JSON-RPC、配置 JSON 迁移（加种子语料）；崩溃输入转回归用例流程；沿用 nightly 6m/目标 | 种子文件入库 + 每目标本地稳定运行 1s |
| P2-04 | T4 | K-27 | 视觉 golden 扩面：设置、Diff、搜索面板、聊天长回复（仅 advisory，不阻断）；固定窗口/字体环境、失败上传 diff 帧 | 帧基线更新需独立提交；不追像素细节 |
| P2-05 | T7 | TS-REL-02 · K-28 | 发布升级真机演练清单脚本化：安装包/便携版、低完整性启动、卸载残留、中继端口占用；仅 `workflow_dispatch`/发布前人工 | 演练证据 JSON + 人工签字 |
| P2-06 | T5 | TS-SEC-04 | 远程配对限流/重放/管理令牌对抗矩阵 | 远程功能改动时启用；令牌常量时间比较、盲中继不解析明文 |
| P2-07 | T1 | TS-UNIT-07 | `cmd/yy` 黑盒 CLI（`-p`/`mcp`/`eval`/`--version`） | CLI 改动时启用 |
| P2-08 | T3 | TS-EVAL-02 | LLM Judge 校准集与人工抽检 | live 评测启用时 |
| P2-09 | T6 | TS-PERF-03 | 长会话内存/goroutine 增长粗阈值（`runtime.MemStats`） | 出现疑似泄漏时启用 |
| P2-10 | T8 | TS-META-05 | 套件墙钟/红灯分布周报 | 有历史数据后启用 |

---

## §6 夹具、oracle 与基础设施规范

### 6.1 确定性

- **模型**：脚本化假模型/`ReplayServer`；`-tags live` 仅手动；测试不得访问真实模型端点。
- **模型故障注入能力**：**先复用已有**——`modelTurn` 已支持 `status`、`errBody`、`finish`、`delay`、`gate`、`call`/`calls`、`usage`、`reasoning`（`internal/app/approval_flow_test.go:38-56`），`modelretry_test.go` 已在 handler 上注入 `Retry-After`/状态码。只补缺口字段（先核实现）：`MalformedSSE`、`DropAfterBytes`、必要时 `Chunks`；统一 `httptest.Server`，禁止真实外网；测试只断言请求次数/最终状态/副作用，不锁墙钟。
- **时间与随机**：可注入时钟/种子；golden 请求 hash 前归一化易变字段；禁止依赖当前日期/时区。
- **文件系统与 home**：每个用例隔离 `YY_HOME`/profile（`isolateProfile` 或 `t.Setenv(YY_HOME/USERPROFILE/APPDATA/LOCALAPPDATA)`）；清理失败重试并显式报错（FLK-01 教训）；Windows 路径大小写/长路径/8.3 短名单独覆盖。
- **网络**：默认回环/内存 pipe；禁止真实外网；TLS/重定向/超时用本地 server。
- **等待**：条件等待优先（`waitText`/`waitTurnDone`/gate 通道/`tt.Frame`）；固定 `Sleep` 仅用于“确认不会发生”的短窗口并注明原因；UI 断言用可访问名/角色，避免子串撞时钟（FLK-02）。
- **并发**：并发用例用 gate 通道而非时间竞争；`-race` 作为最终判据。

### 6.2 命名、结构与隔离

- 测试名 `Test<Area>_<Behavior>`（新测试）；表驱动 + 子测试；`t.Helper()`/`t.Cleanup()`；失败信息含输入与期望。
- 安全测试只调真实入口，不读生产 `.go` 文本；结构约束归 `internal/archtest` AST。
- 不修改/弱化既有断言来凑绿；确需改旧断言 → 独立提交 + 说明“旧断言为何错”；`fix:` 写 `fail-before:` 或 `no-test:`。
- 新回归测试必须做变异验证（改坏实现/`-overlay` 映回旧代码，断言失败且非编译失败），并在提交说明写方式。
- 新 `.go` 文件先 `git add -N`/暂存（`TestUntrackedGoFilesNeedIntentToAdd` 会拦）；新生产文件 ≤500 行且不入 allowlist。

### 6.3 版本化夹具目录

| 资产 | 规范（建议） |
|---|---|
| 版本化夹具目录 | `internal/app/testdata/{config,auth,models,schedules}/v1\|v2\|v3-*.json`、`internal/transcript/testdata/legacy/v1/`、`internal/snapshot/testdata/v1/`、`internal/policy/testdata/ps_delete_corpus.json`、`internal/approval/testdata/decide_matrix.json`、`internal/remote/testdata/sse/*.txt`；**JSON/文本夹具不计 Go 行预算**，但也必须小（单文件 ≤64 KB，避免仓库膨胀） |
| 夹具治理 | 只读、版本化、注明来源；`testdata/compat/<version>/` 保存旧格式样本；安全 E2E 语料（12 条等价 + 4 条允许）固化进 JSON 防回归 |
| 预算管理 | Go 行预算在 `internal/archtest/testdata/budget.txt` 逐包登记 `prod A -> B` / `test A -> B: 原因`；新测试优先放在已有 `_test.go`/已有包测试，避免新增生产文件；新增 Python 脚本自带 `scripts/test_<name>.py` 并登记 `SELF_TESTS` |

### 6.4 oracle 与数据治理

- **冻结 oracle 清单**：`internal/eval/testdata/baseline.json`、`docs/generated/facts.md`、`internal/archtest/testdata/budget.txt`、`scripts/coverage_baseline.json`、`docs/2026-12-19-security.md` 承诺锚点、`internal/archtest` allowlist、`internal/eval/testdata/*`；`docs/registry.json` 是**文档索引 oracle**（由 D0–D14 约束），不纳入“实现/oracle 同提交拒绝”集合（否则每个 docs-only 提交都误报）。golden JSON、`baseline.json` 等属**冻结 oracle**：人工触发更新命令（`YY_EVAL_UPDATE=1` / `YY_FACTS_UPDATE=1` / `--update`），改动的提交必须独立、写明原因；实现变更不得顺手刷。
- 预算上调必须在 `budget.txt` 紧邻注释写 `prod A -> B` / `test A -> B: 原因`（已有门禁 `TestBudgetRaisesCarryNote`）。
- 变异阈值上调须同步基线文档并在提交说明写 `threshold A -> B`；下调须注释原因（见 [`2026-12-27-mutation-baseline.md`](2026-12-27-mutation-baseline.md)）。

### 6.5 flaky 与失败分诊

- 失败先查 [`2026-12-26-flaky-tests.md`](2026-12-26-flaky-tests.md)；未命中按真实失败处理；命中仍需重跑确认并记录。
- 只允许对**提示级**作业自动重跑（`flaky_rerun.py` 保留首次红灯结论）；阻断门禁不自动重跑掩盖。
- 计时/总预算类失败：先看是否并发负载（审计 F7），修复方向是隔离/自适应阈值/条件等待，不是加大 Sleep。
- 每条 flaky 必须有：症状、证据、根因假设、状态、复现命令；不得无证据标“已知 flaky”结案。

### 6.6 覆盖率与变异政策

- 覆盖率棘轮只作**地板**（容差 1.0 个百分点，不下调原基线）；不作为 KPI。
- 新包必须有基线；无测试的包不得合入（G1）；棘轮只升不降，每包目标 ≥ 基线 +5pt（判断）。
- 变异探针用于无 IO 叶子包与安全纯函数；分数只作趋势与补测试指引，不直接等同覆盖率。
- 测试/生产行比不设硬上限（目标 ≤0.88，判断），但新增大块测试须在注释/提交说明写“oracle：对应哪条用户行为/不变量”；**P0 阶段新增 Go 测试行 ≤600 行（判断），P1 扩展按去重后范围另估**；大块语料放 JSON/testdata。

### 6.7 CI 编排与预算

- PR 阻断作业保持并行与缓存；`test_all.py` 分片（默认 CPU-3，2–6）、`GoldenEval` 与 timing 独立进程、先 `prewarm` 编译一次测试二进制（避免并发链接耗尽提交内存）。
- PR 总时长目标（判断）：≤ 15 分钟（Windows Test 分片 + Gates + Linux + Mobile 并行）；超时先查分片权重与慢测试（`scripts/audit_slow_nodes.py`）。
- nightly 预算（判断）：race ≤ 50 分钟、fuzz 4×6 分钟、mutation ≤ 45 分钟、vuln ≤ 20 分钟；预算不足时 mutation 显式失败而不是报假 100%。
- 产物保留：失败日志、race 日志、coverage profile、golden diff 帧、mutation JSON 均上传 artifact。
- CI 改动须保持 action SHA pin（`check_action_pins.py` 门禁）与 `-coverprofile` 引号写法（`TestWorkflowCoverProfileArgsQuoted`）。

---

## §7 实施阶段与验收度量

> 工作量与周期为**判断/假设**（未实测），按单人投入估算；每个阶段收口都要求 `verify_fast.py` + `archtest` 绿，oracle 改动独立提交。

| 阶段 | 内容 | 完成标准（可核对） | 估时（判断） |
|---|---|---|---|
| 0. 基线快照与盘点 | 记录 `facts.md`、`coverage_baseline.json`、golden 清单、skip 分布到本文附录/提交说明；确认并行会话停写与干净基线；把审计残留项（F5/F6/F7）映射到 T6/T8 待办 | 干净树 `verify_fast.py` 全绿；无未提交/未跟踪测试文件 | 0.5 人日 |
| 1. P0 真新增（5 项） | P0-01/12/13/14/15（覆盖率完整性+`packed`、空 profile 全旅程、假二进制回滚演练、双目标 vet、oracle 审计） | 新测试先红后绿 + 变异记录；`internal/packed` 有测试并进入基线；覆盖率键 46→52；`GOOS=linux/darwin go vet` 通过；oracle 审计与 `release_drill` 自测通过；**原 P0-02…P0-11 的 P1 扩展项不在本阶段承诺内** | 1–2 人日（判断） |
| 1b. 原 P0 扩展（10 项） | §5.1b P0-02…P0-11 的“只补缺口格”：先输出现有覆盖表，再逐项补（含 golden 6+2 拆分后先验证 harness） | 每项新增测试对既有测试的去重记录；golden 新增仅 6 条 agent 回合（基线独立提交）；其余 2 条进 memory/shown 流程 | 2–3 人日（判断，随 P1 排期） |
| 2. P1 用例 | P1-01…P1-19 + §5.1b 原 P0-02…P0-11 扩展（runtime 直测、协议、锁、低覆盖包、网络/MCP/进程树/hooks、eval fail-closed、更新、i18n、mobile、流程、变异边界、Linux 矩阵、门禁自检、flaky/skip 报告；以及模型故障/配置迁移/持久化/审批/PII/沙箱/磁盘/并发/golden 的缺口格） | 低覆盖包补测后基线只升不降（每包 ≥ 基线 +5pt，判断）；审批矩阵 JSON 覆盖 4×8×7 组合；安全 E2E 12 条语料全拒绝；`relaytunnel`/`filelock`/`runtime` 覆盖率各 +10pt 以上（判断）；`-race` 新用例通过；i18n 门禁绿 | 4–6 人日 |
| 3. P2 持续 | P2-01…P2-10 | nightly 产出一周 bench/flaky/skip 报告；变异分数只升；新增 fuzz 种子稳定 1s 本地运行；视觉基线仅提示 | 持续 |

**验收指标**

| 指标 | 现状（2026-12-29 快照） | 目标（判断） | 数据源 |
|---|---|---|---|
| 覆盖率棘轮盲区包 | 6 | 0 | `coverage_baseline.json` vs `go list` |
| 低覆盖包 <65% | 7（除 MISSING_ALLOWED） | ≤2 | 同上 |
| 覆盖率地板 | 46 键在基线（vs 52 包） | 全部根包在基线/allowlist，且不下降 | `coverage_ratchet.py` + `go list ./...` |
| golden eval 用例 | 45 | ≥51（+6 条 agent 工具/审批回合；原 2 条移入流程测试） | `internal/eval/testdata/golden` |
| 故障注入格子 | 零散 | 6 类 × 关键路径 | P0-02/P0-09 子测试 |
| 安全对抗语料 | 118 红线（`policy_test.go:20-21`）+ 现有 ForEach/动态语料 | 等价语料去重并入 JSON，补记录未覆盖的缺口格 | §5.1b 原 P0-06 |
| fuzz / benchmark | 4 / 5 | ≥6 / ≥12 | 本机 grep |
| 变异分（dsv/xlsx） | 53.2% / 49.4% | ≥65% / ≥60% | nightly `mutation-results.json` |
| 测试/生产行比 | 0.868 | ≤0.88（不再抬升） | `facts.md` |
| flaky 率 | 清单 4 条，比率未测 | 计入周报并 ≤0.5% | `flaky_report.py` |
| oracle 与实现同提交 | 未审计 | 0 次（或独立提交留痕/审批） | P0-15 审计 |
| PR 阻断门禁通过率 | 未统计 | ≥90% | CI |
| 逃逸缺陷 | 未统计 | 逐季下降；每个逃逸补 1 条 oracle | 发布记录/issue |
| 套件墙钟 | 见 §2.2 历史实测 | PR ≤ 15 min；GoldenEval 稳定 | CI 日志 |
| 发布演练通过 | 人工走查 | 每次发布必过并留证 | 演练日志/清单 |
| 安全承诺锚点 | 21 项 | 新增承诺 100% 带锚点与测试 | `TestSecurityCommitments` |

**每阶段统一收口检查**：

```bash
gofmt -l cmd internal
go vet ./...
go test ./internal/archtest -count=1
python -B scripts/verify_fast.py
```

改核心压缩/预算/审批/持久化或批次收口时，再在隔离 `HOME`/`USERPROFILE`/`APPDATA` 下跑全量 `go test ./... -count=1 -timeout=30m` 与 `cd mobile && go test ./... -count=1`；oracle 改动独立提交。以上目标值为**判断/假设**，需在阶段 2/3 测出基线后校准；不使用本机自测使用数据推断需求或收益。

---

## §8 未验证事项

1. **本文未落码**：未改生产代码、`verify_fast.py`、CI、`budget.txt`、`coverage_baseline.json`；仅新增文档与 registry/README 登记。
2. **数字时点**：覆盖率、测试数、golden 例数取自 2026-12-29 本机快照（工作树含并行会话改动），落地前需在当前干净树重测 `coverage_ratchet` 与逐包覆盖率，后续以 `docs/generated/facts.md`、`coverage_baseline.json` 与目录为准。
3. **阈值均为判断值**：变异目标（65%/60%）、flaky ≤ 0.5%、PR ≤ 15 分钟、基准回归 20%、Go 测试行 ≤600、覆盖 +5/+10pt 均无本地实验依据。
4. **覆盖去重仅完成初审**：§5.1b 已核对原 P0-02…P0-11 的主要现有测试（`modelretry_test.go`、`auth_test.go`、`modelsconfig_test.go`、`store_test.go`、`pii_test.go`、`normalize_test.go`、`backgroundpending_test.go`、`ossandbox_windows_test.go` 等）；剩余 P1/P2 仍须落地前 `grep` 核对，`runtime` 直接测试需先确认 `Core` 可注入面；11 项 timing job 整组耗时未测。
5. **P0-02（现 P1 扩展）故障矩阵**：`modelTurn` 已有 `status/errBody/finish/delay/gate/calls/usage`、`modelretry_test.go` 已有 handler 注入 `Retry-After` 先例；仍需确认 `MalformedSSE`/`DropAfterBytes` 等缺口字段不会新增生产接口。
6. **P0-12/P1-11 的无头 UI 断言依赖 `ui.Tester` 可访问文本与语言切换入口**；未确认所有设置页/快捷键页均能在测试中访问，需先盘点现有 `phase*_flow_test.go`/`settings_flow_test.go` 避免重复。
7. **真实环境未验证**：真实 Windows profile 重定向（漫游/域 profile/真实 PowerShell 动作）、真实 PowerShell 执行红线命令、托盘/自更新/低完整性真机路径仍需人工或专用 runner；手机 4G 端到端未实测；P0-06 先证明 Guard 在 spawn 前拒绝，真机破坏性命令不执行。
8. **P0-13 发布回滚演练只用临时目录与假二进制**，不触碰真实安装器/签名/更新服务器；真机升级回滚仍需发布前人工演练。
9. **fuzz/mutation 成本未测**：新增目标与扩展包的耗时、变异体数量需先跑基线再定预算；真实 CI（GitHub Actions）本轮未运行，新增 `GOOS=linux/darwin go vet` 与覆盖率完整性检查的 CI 耗时未测。
10. **性能阈值受机器影响**：CI runner 与开发机差异大，基准只做趋势；计时门禁需先收集多次运行分布再定中位数/自适应策略。i18n/可访问性现状未全量审计，仅以 grep 未发现专门测试，落地前需人工核对现有覆盖。

---

## §9 与既有文档的关系

- [`2026-12-26-testing-investment-policy.md`](2026-12-26-testing-investment-policy.md)：投入政策与五闸门；本文是其套件结构落地设计与执行蓝图，不重复其论证。
- [`2026-12-29-regression-and-gate-audit.md`](2026-12-29-regression-and-gate-audit.md)：F1–F8 与残留风险；本文吸收为 T5/T6/T8 输入（P0-06 语料、P0-10 并发、P1-14 计时）。
- [`2026-12-26-flaky-tests.md`](2026-12-26-flaky-tests.md)：flaky 登记与使用规则；本文 §6.5 沿用，P1-19 自动统计以其为对照。
- [`2026-12-27-mutation-baseline.md`](2026-12-27-mutation-baseline.md)：变异探针基线、阈值与预算治理；本文 §4.6/§6.6 沿用，P1-15/P2-02 按其存活体补边界。
- [`2026-12-19-security.md`](2026-12-19-security.md)：安全边界与 `commitment:*` 锚点唯一正文；本文只引用，不新增承诺。
- [`2026-12-19-product-discipline.md`](2026-12-19-product-discipline.md)：产品纪律与“安全测试只断言行为”；本文 §4.6 沿用。
- [`2026-12-24-handover.md`](2026-12-24-handover.md)：当前交接状态与门禁命令；本文 §7 收口命令与之一致。
- [`2026-12-19-release.md`](2026-12-19-release.md)：发布与自动更新/回滚；本文 T7 演练以其为契约。
- [`2026-12-18-docs-governance.md`](2026-12-18-docs-governance.md)：文档注册与 D0–D14 门禁；本文按规则登记。
