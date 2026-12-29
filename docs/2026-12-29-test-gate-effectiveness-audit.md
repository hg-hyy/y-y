# yy 测试用例与门禁有效性审计（交叉合并版，2026-12-29）

- **对象**：`C:\Users\Administrator\Desktop\yy`，HEAD `add1e40` + 工作树未提交改动（含并行会话的 `mobile/*`、`internal/remote/web/*` 与 2 个未跟踪 `mobile` 测试文件）。本批只改 `docs/` 与 `scripts/suite_inventory.py`，未改生产代码、测试、CI、门禁与 oracle 文件。
- **时点**：2026-12-29 20:00–21:35。**证据等级**：**实测**＝本机命令/脚本输出；**代码审读**＝`file:line`；**推算/判断**＝未运行或目标假设，均已标注。
- **复现**：`python -B scripts/suite_inventory.py`（只读；断言分类已改为 Go AST 扫描，见 §1）；当前树 `python -B scripts/verify_fast.py` 实测 `ok (15 checks)`。
- **合并说明**：本文由同日两份独立审计交叉验证后合并——`test-gate-effectiveness-audit`（E1–E10、门禁逐项审计、逃逸复盘、EDC 口径）与 `test-suite-meta-audit`（T1–T9、量化矩阵、100× 有效检出路线、AST 断言统计）。发现编号统一保留 **E1–E10**，并给出 **T1–T9 对照**；冲突数字以本轮复测裁决，见 §1。
- **定位**：回答一个问题——**为什么 yy 自己的测试与门禁多次没有拦住回归**，并把「100 倍覆盖率」翻译成可核对的目标与路线；新增用例清单沿用 [`2026-12-29-test-suite-design.md`](2026-12-29-test-suite-design.md)，前次缺陷审计沿用 [`2026-12-29-regression-and-gate-audit.md`](2026-12-29-regression-and-gate-audit.md)。

## §0 一屏结论

**根因不是“测试太少”，而是“可证明的缺陷检出能力没有被测度、且门禁执行面有多处系统性盲区”。** 测试/生产行比 0.868（`docs/generated/facts.md`），2,046 个追踪测试，但唯一做过变异度量的两个包（`internal/dsv`、`internal/xlsx`）注入缺陷杀伤率只有 53.2% / 49.4%（合计 152/302 = 50.3%），其余 50 个包的断言强度从未被度量；前次审计的 4 个 P1 缺陷（压缩中 `/clear` 复活、全局 pending、ForEach 删除绕过、短路径 home 保护）都是在测试全绿、archtest 全绿时由 overlay 探针才发现的。

| # | 原编号 | 严重度 | 发现 | 证据 | 根因 |
|---|---|---|---|---|---|
| E1 | T1 | P0 | 本地「完成定义」`verify_fast` 有执行面盲区：只跑**未提交**改动的 `internal/`、`cmd/` 包；`mobile/` 被显式排除（实测 `packages_of(['mobile/chat.go']) == []`，`test_verify.py:37-41` 钉死该行为）；app 改动只跑 3 个 `APP_SMOKE` 测试，不跑 268 个 app 测试文件、不跑 race / timing / 棘轮 / 变异 / fuzz | 实测 + 代码审读 `scripts/verify_fast.py:60-123` | R3 |
| E2 | T4 | P0 | 数据竞争门禁不阻断：`ci.yml:133-140` 注释只列 `Test` 与 `Gates` 为分支保护必需（外部设置无法本地核实，推算），`Race` 不在必需集合；`Race` 只跑 `./internal/... ./cmd/...`，不含 `mobile` 独立模块；历史 `324b0d6`、FLK-03 均为 race 逃逸 | 代码审读 + 历史提交 | R3 |
| E3 | T2 | P0 | 覆盖率棘轮三处失效：① 基线 46 键 vs `go list ./...` 52 包，缺 `packed`（0 测试、实测 0.0%）/`shown`/`trace`/`webrobots`/`xlsx`/`yyignore`，`check()` 忽略基线外的包；② `--update` 直接按实测重写（`coverage_ratchet.py:120-133`），可无提示下调地板；容差 1.0pp；③ **基线过期（E3b，本轮新增）**：最后更新 `fb53486` 2026-12-26，实测 `desktop` 51.4% vs 基线 37.3%（+14.1pp）、`platform` 15.7 vs 9.9、`runtime` 26.2 vs 24.0、`filelock` 56.6 vs 56.0，地板低于现状，回退最多 14.1pp 不被发现 | 实测 `go test -cover` + 读 `coverage_ratchet.py:14-15,26,32,78-103,121-134` + `git log -- scripts/coverage_baseline.json` | R4/R5 |
| E4 | T3 | P0 | 变异测试只覆盖 2/52 包、杀伤率约 50%、门槛 45%、仅夜间运行：`dsv` 130 变异体 67 杀（53.2%），`xlsx` 172 变异体 85 杀（49.4%），合计 302 变异体 / 152 杀 / 146 存活 = 50.3%；算子仅 9 个映射（等值/大小比较、逻辑与/逻辑或、布尔字面量取反），无返值、调用删除、条件取反、边界常量、错误吞掉；预算 1800s，`nightly.yml:81-101` 非阻塞 | 实测读 `docs/2026-12-27-mutation-baseline.md:12-15`、`mutation_probe.py:42,48,52,79-94` | R1 |
| E5 | T6 | P1 | 断言强度弱（AST 实测，修正初稿的文本启发式）：2,053 个测试中 substring-only 146（其中严格到不含任何比较的 58）、nil-only 116，**弱断言合计 262，占 12.8%**（追踪文件 260/2,046 = 12.7%）；825 个测试使用 `strings.Contains`；无断言 13（追踪 8 + 未跟踪 mobile 5）；`t.Parallel` 0；`time.Sleep` 166 处调用（130 处在 97 个 Test 内，36 处在 helper/TestMain）；FLK-02 实证子串断言撞时间戳（`"21"` vs `"08:21"`） | 实测 AST（`scripts/suite_inventory.py`） | R1 |
| E6 | T5 | P1 | 场景维度靠枚举样例、golden 语义弱：红线 118 条 + `normalize_test` 14 例两次被等价写法绕过（`1575005`→`8e307d9`）；fuzz 仅 4 目标/3 个语料文件；golden 45 例 **split 全为空（45 train、0 held-out、0 regression）、rubric 0**；`expect` 字段 `tools` 45（非空 34）、`final_contains` 45、`max_steps` 45、`max_tool_calls` 34、`tool_results_contain` 25、`files` 14、`request_tools_present` 12、`request_tools_absent` 10、`approvals` 6、`transcript_contains` 5、`request_not_contains` 5、`refused` 4、`outcome` 3、`request_contains` 3、`final_not_contains` 2、`transcript_not_contains` 1 | 实测读全部 45 JSON + `internal/eval/eval.go:90-145` | R2 |
| E7 | T8 | P1 | 低覆盖区与逃逸高发区重合（实测 live，括号为基线）：`platform` 15.7（9.9）、`runtime` 26.2（24.0）、`desktop` 51.4（37.3）、`relaytunnel` 47.6、`filelock` 56.6（56.0）、`ui/kit` 59.5、`cmd/yyrelay` 60.6、`cmd/yy` 0.0（`MISSING_ALLOWED`）；基线 mean 74.2%、median 79.2%，7 包 <60%、11 包 <70%、25 包 <80%——正是窗口状态、手机/Web、远程隧道类修复所在 | 实测 `go test -cover` + `coverage_baseline.json` | R4 |
| E8 | T7 | P1 | 门禁自身缺少负向/治理验证：`internal/archtest` 31 个测试中仅 6 处 `t.TempDir()` 负向夹具，19 处 `ReadFile`、18 处 `strings.Contains` 以文本/AST 结构断言为主；无 oracle 变更审计；`fail-before` 只靠提交说明（近 80 提交 11 个 `fix:`，8 个有，3 个缺：`d54b3ed`/`7e77b61`/`324b0d6`，无 `no-test:` 标记）；90 处 `t.Skip` 无账本/预算；无 flaky 统计（`flaky_rerun.py` 只格式化）；`release_smoke.py` 自述未接入发布流水线 | 实测 git log + archtest grep + 脚本审读 | R5 |
| E9 | T4 | P2 | 跨平台与发布编排缺口：Linux CI 只跑 18/52 包；`cross-build` 只 `go build` 不编译 `_test.go`（`GOOS=linux/darwin go vet ./...` 未落地）；`release.yml:72-75` 只跑根模块 `go vet ./...` + 未分片 `go test ./...`，不含 mobile、不调用 `verify_full`/`release_smoke` | 代码审读 `ci.yml:53,91-131,307-326`、`release.yml:68-75` | R3 |
| E10 | T9 | P2 | 反馈循环与门禁强度冲突：`internal/app` 268 个测试文件、1,154 个 Test，全量 `test_all.py` 历史约 6m55s（4 阶段分片 + 独立 timing job 11 项），因此 `verify_fast` 只跑 3 个冒烟门禁测试；开发者本地绿 ≠ CI 全量绿 | 实测 + `scripts/test_all.py` | R3 |

**已闭环的前次审计项**：F1–F7 在 HEAD 均有对应回归测试（`TestClearRefusedWhileCompacting`、`TestCompactionDoesNotBlockOtherChats`、`TestProtectedRootsResolveLinksToHome`、`TestForEachPipelineDeleteIsRefused`、`TestPSDynamicCommandDeleteIsRefused`、`TestModelGoroutinesHaveTimeouts`、`TestInternalContextMarkersAreCentralized` 等，实测存在）；F8 未闭环——工作树仍有并行会话未提交改动。

## §1 交叉验证：两稿冲突与裁决（本轮复测）

| # | 指标 | 初稿（有效性审计） | 元审计稿 | 复测方法与结果 | 裁决与采用 |
|---|---|---|---|---|---|
| 1 | 测试规模 | 52 包 / 486 文件 / 2,046 测试 / 101,859 行 | 2,050 Test；facts 474 文件 / 2,004 Test | AST 全量扫描：追踪文件 486 / 2,046 Test / 101,859 行；工作树 488 / 2,053 Test（+2 个未跟踪 mobile 测试文件、+7 Test）；`facts.md` 仅统计根模块（不含 mobile 12 个测试文件、42 Test、约 2,305 行） | 采用双口径：**根模块 = facts 474/2,004；含 mobile 追踪 = 486/2,046；工作树 = 488/2,053**；引用时注明范围 |
| 2 | 弱断言 | 714（contains-only 382 + err-nil-only 332），约 35% | 56 个 contains-only（AST） | AST 重测：substring-only 146（严格不含任何比较 58）、nil-only 116、弱断言 262/2,053 = **12.8%**（追踪 260/2,046 = 12.7%）。初稿文本正则把“含 `strings.Contains` 且无字符串等值/DeepEqual”都算弱断言，未排除 `len()`、字段、排序等比较，**高估约 2.7 倍**；元审计 56 ≈ 严格口径 58（差异来自 `HasPrefix/HasSuffix` 计入） | **采用 AST 口径 262（12.8%）**；`suite_inventory.py` 已重写为内嵌 Go AST 扫描，不再使用文本启发式 |
| 3 | 无断言测试 | 8（含 2 个 helper 进程） | 12（含 4 TestMain、4 helper 子进程） | AST：追踪 8（全在 internal）+ 未跟踪 mobile 5 = 13；helper/TestMain 内的断言属另一口径 | 采用 **追踪 8 + 未跟踪 5 = 13**，并注明 helper/TestMain 未计入 |
| 4 | `t.Skip` | 90 处 | 81 处（64 个测试函数） | AST：90 个调用点 = **81 个在 64 个 Test 函数内** + 9 个在 helper 函数内；全部在 `internal/`，`cmd/`、`mobile/` 为 0 | 两稿均对，采用 **90 调用点 / 81 在 Test 内 / 64 函数 / 9 helper** |
| 5 | `time.Sleep` | 166 处 | 97 个 Test 含 Sleep | grep 计数 166 处调用；AST：130 处在 97 个 Test 函数内，36 处在 helper/TestMain | 两个指标并列：**166 调用 / 97 Test** |
| 6 | golden `tools` | 45 例都有 `tools` 键 | 34 例用 `tools` | 读全部 JSON：`tools` 键存在 45，非空 34（11 例为空数组，如 `01-answer-only`、`31-default-tools-absent`）；`max_tool_calls` 另为 34 | 采用 **键 45（非空 34）**，并单列 `max_tool_calls` 34 |
| 7 | `fail-before` 缺口 | 近 60 提交 10 个 fix，2 个缺（`d54b3ed`/`7e77b61`） | 近 80 提交 11 个 fix，3 个缺（+`324b0d6`） | `git log -80` 复测：11 个 `fix:`，10 个改测试文件（`673fe61` 为纯门禁脚本修复但写了 `fail-before`），8 个含 `fail-before:`，缺的 3 个为 `d54b3ed`、`7e77b61`、`324b0d6` | 采用 **80 提交窗口：11 fix / 8 有 / 3 缺** |
| 8 | 低覆盖包 | `platform` 9.9 / `runtime` 24.0 / `desktop` 37.3 / `filelock` 56.0（基线） | `platform` 15.7 / `runtime` 26.2 / `filelock` 56.6（live） | 本轮 `go test -count=1 -cover` 复测：platform 15.7、runtime 26.2、desktop 51.4、relaytunnel 47.6、filelock 56.6、ui/kit 59.5、cmd/yyrelay 60.6、packed 0.0；基线最后更新 2026-12-26 `fb53486` | **现状用 live 值**；基线过期成为新发现 **E3b**（desktop 漂移 +14.1pp，棘轮地板失效） |
| 9 | 变异基线 | 2 包 / 53.2% 与 49.4% / 门槛 45% | 302 变异体 152 杀 146 存活 50.3% / 9 算子 / 1800s | 两稿一致（源自 `2026-12-27-mutation-baseline.md`，本轮未重跑） | 一致，合并表述为「2 类语义（比较/布尔）、9 个映射」 |

**未发现冲突但需并列的口径**：`100×` 的两种算法（见 §6）——元审计以“被杀变异体数”为主指标（152 → 15,200），初稿以归一化 `EDC` 为指标（0.82% → 60.7%，约 74×）；两者不矛盾，§6 同时保留并说明换算关系。两份审计均确认：覆盖率基线 46/52、缺失 6 包、缺失但已有测试的 5 包实际覆盖 `shown` 96.8 / `trace` 89.4 / `webrobots` 94.9 / `xlsx` 90.5 / `yyignore` 98.7、golden 45 例全 train 且 rubric 0、archtest 31 测试 / 6 处 TempDir、verify_fast 15 项检查（5 门禁 + 10 自测）、CI 10 作业 / nightly 5 作业 / release 3 作业。

## §2 门禁逐项审计

| 门禁 | 入口/位置 | 实际证明什么 | 不证明什么（盲区） | 级别 |
|---|---|---|---|---|
| `verify_fast.py` | 本地、`AGENTS.md` 完成定义 | gofmt、`go vet`、archtest、eval、GoldenEval、10 个 Python 自测（共 15 项检查）、（app 改动时）3 个冒烟、（未提交的 `internal`/`cmd` 包）定向测试 | 已提交改动、`mobile/` 改动、app 全量、race、timing、覆盖率棘轮、跨包影响（改 `policy` 不跑 `app`）、变异、fuzz | P0 |
| `verify_full.py` / `test_all.py` | 发布前/CI `test` | 分片全量（app 分片 + golden 独立进程 + timing 独立进程 + 其他包 + mobile）、合并覆盖率 profile | 不跑 race；`-count=1`；不含 Linux 运行与交叉 vet | P1 |
| `precommit.py` | 可选 hook | gofmt + archtest | 与 `verify_fast` 同源盲区；可被 `--no-verify` 跳过 | P2 |
| `coverage_ratchet.py` | CI `test` 作业 | 基线包覆盖率跌幅 ≤1.0pp、基线包缺席即失败 | 基线外 6 包被忽略；`--update` 可下调；容差内漂移不报；**基线过期（E3b）**；行覆盖≠断言强度 | P0 |
| `mutation_probe.py` | nightly `mutation` | `dsv`/`xlsx` 两包杀伤率 ≥45%、不完整运行失败 | 其余 50 包；9 个映射之外的真实缺陷；PR 阻断 | P0 |
| `flaky_rerun.py` | CI 摘要 | 首次失败/重跑结果的文字结论 | 不自动重跑、不统计 flaky 率、不入库 | P1 |
| `release_smoke.py` | 离线脚本 | 构建产物 `--version`、CSV、xlsx 三条烟测 | **发布流水线未调用**；无签名/哈希/回滚/体积演练 | P1 |
| `audit_slow_nodes.py` | 手动 | 读 `~/.yy/audit.jsonl` 慢节点 | 不参与任何阻断 | P2 |
| `check_action_pins.py` | CI `gates` | Actions `uses:` 钉 SHA | 不校验其它供应链面 | P2 |
| `auto-pr/check_pr.py` | CI `pr-evidence` | PR 模板、风险等级、验收表、证据勾选、高风险评审 | 不校验证据真假；不校验 `fail-before` 是否存在/成立 | P1 |
| `archtest` 31 门禁 | CI `gates` / 本地 | 架构方向、文档登记 D0–D14、预算/facts、工具面、若干 AST 结构不变量 | 行为正确性；文本/AST 断言可被重构或别名绕过；负向夹具仅 6 处 `t.TempDir` | P1 |
| golden eval（45 例） | CI `test` 分片、`verify_fast` | 脚本化模型下的工具序列 + 最终答案子串 + 步数/调用上限；指纹变更须显式刷新基线 | 状态副作用（仅 14 例查文件）、审批（6）、拒绝（4）、outcome（3）、held-out/regression 分桶（0）、Judge/rubric（0）、跨存储不变量 | P1 |
| CI `test`（windows） | 必需 | 全量分片 + 棘轮 | 单平台；`-count=1`；无变异/增量变异 | P1 |
| CI `gates` | 必需 | 合约包 + 3 个 app 安全不变量 + SHA pin | 同上 | P1 |
| CI `race` | 非必需 | `-race ./internal/... ./cmd/...` | 不阻断；不覆盖 `mobile`；本地通常跑不了 | P0 |
| CI `golden` | advisory | 像素基线对比 | `continue-on-error: true`，不阻断 | P2 |
| CI `static-analysis` | advisory | staticcheck / govulncheck | advisory | P2 |
| CI `linux` | 非必需 | 18 个包的 Linux 运行 | `runtime`/`remote`/`relay*`/`mcp`/`hooks`/`filelock`/`procjob` 等不在列表 | P1 |
| CI `cross-build` | 非必需 | linux/darwin `go build ./...` | 不编译 `_test.go`，测试文件的目标平台类型错误漏检 | P1 |
| nightly `race`/`fuzz`/`mutation`/`vuln`/`app-stability` | 夜间/手动 | 4 个 fuzz 目标各 6 分钟；2 包变异；`-count=3` 仅手动 | 不进 PR；fuzz 语料 3 个文件；变异预算 1800s 只覆盖 2 包 | P1 |
| `release.yml` | tag | 草稿发布、`go vet` + 未分片 `go test ./...`、构建签名上传 | 不跑分片入口、不跑 `release_smoke`、不含 mobile、无升级/回滚演练 | P1 |
| Python 自测 10 个 | `verify_fast` + `pr-evidence` | 门禁脚本自身逻辑（含 `test_verify` 对 `SELF_TESTS` 双向核对） | 多数只测正路径；`test_coverage_ratchet.py` 未覆盖“包缺席/零测试/下调”场景 | P1 |

## §3 逃逸复盘：近期修复为什么没被现有测试拦住

近 80 个提交中有 11 个 `fix:`（`4e3276a`…`324b0d6`）：8 个写了 `fail-before`，3 个没有（`d54b3ed`、`7e77b61`、`324b0d6`）；除 `673fe61`（纯门禁脚本）外都改了测试文件。**问题不在“事后没补测试”，而在补之前的测试缺口是可复现的固定类型**：

| 提交 | 逃逸的缺陷 | 门禁当时状态与原有测试为什么没拦住 | 类型 |
|---|---|---|---|
| `4e3276a` | 全屏窗口重开变窗口化；聊天列表时间未按日历日；搜索命中不滚动到锚点；`/handover` 头缺来源与背景任务；空回答被静默接受 | 全绿；窗口状态测试未覆盖 `FullScreen` 持久化；时间测试只测格式不测跨日边界；搜索只断言高亮存在、不测落点；handover 只断言内容存在、不测 provenance 与审计 | 状态断言缺失 |
| `0b07889` | 手机/Web 读路径把模型专用 `@file` 展开块当作用户气泡显示；Web 不渲染助手 Markdown | 全绿；读路径测试断言“消息出现”，从不断言“模型专用块必须消失”；4 条读路径没有共享契约测试，直到修复才抽出 `shown` | 跨路径不变量缺失 |
| `ca3336a` | `/clear` 与后台压缩竞态复活消息；全局 pending 冻结其他聊天；手机镜像与内部上下文泄漏 | HEAD `5dc5cd6` 时 `verify_fast` 全绿、干净克隆 archtest 31s 通过；只测单聊天单路径；AST 门禁只认直接调用；无跨聊天/后台/手机矩阵；`APP_SMOKE` 只跑 3 个安全不变量 | 并发与路径矩阵缺失 |
| `8e307d9`、`1575005` | PowerShell 递归删除红线被 `ForEach-Object`、`%`、`.ForEach()`、`& {}`、`foreach` 语句、动态拼接命令名等 20+ 等价写法绕过（12 条等价写法中 10 条 `Explain=nil`） | 当时 `policy` 全包通过；语料是手写规范写法（原 5 例），无等价类生成器、无差分、无针对规范化器的 fuzz；红线表只测文本 | 枚举样例代替等价类 |
| `7b999ed` | xlsx `inlineStr` 被当数字重读（`"00123"`→`"123"`）；XML 非法字符静默丢失 | 夹具只覆盖 shared strings；`inlineStr` 分支不可达但行覆盖仍 80%——行覆盖不反映分支语义 | 夹具维度缺失 |
| `c9a6381` | `USERPROFILE` 为 8.3 短路径时 junction→home 未被保护；删除 `SELF_TESTS` 一项后 `verify_fast` 静默跳过自测仍全绿 | 常规环境全过；测试环境用常规长路径；路径规范化两侧拼写不一致无负向用例；门禁自身列表没有负向自测 | 门禁自证缺失 |
| `7e77b61` | 模型只“宣布下一步”而不调工具时回合直接结束，无 Continue | 无对应 outcome 断言；修复提交本身也没写 `fail-before` | 行为结果未建模 |
| `324b0d6` | 语音实时转写数据竞争 | race 作业非必需、非确定性复现；本地无 C 编译器跑不了 `-race`；提交缺 `fail-before` | 并发门禁不阻断 |
| `d54b3ed` | 表格打开对话框选 `.xlsx` 被送进 CSV 解析器 | 对话框分发测试未枚举 `.xlsx` 扩展名；无 `fail-before` | 分发矩阵缺失 |

**结论**：逃逸里绝大多数属于「测试数量不少但没有覆盖该等价类/状态/路径」，少数属于「门禁自身失效或未阻断」；没有一个是因为“没有写测试文件”。修复后才补的测试，在下一次新路径/新状态组合出现时仍然依赖自觉。

## §4 量化快照（AST 实测，2026-12-29 21:20–21:35）

### 4.1 规模与断言强度

```text
packages 52  tracked files 486  tracked tests 2046  lines 101859
working tree: files 488  tests 2053  (+2 untracked mobile test files, 7 tests)
AST assertion style: substring-only 146 (strict 58)  nil-only 116  other 1777  noassert 13  weak 12.8%
contains tests 825  value-compare tests 1720  DeepEqual/cmp.Diff tests 14  t.Parallel 0
t.Skip 90 call sites (81 in 64 Test funcs, 9 in helpers)
time.Sleep 166 calls (130 in 97 Test funcs, 36 in helpers/TestMain)
```

- **断言口径**：`substring-only`＝只用 `strings.Contains/HasPrefix/HasSuffix` 断言且无值比较（`==`/`!=` 非 nil、大小比较、DeepEqual/cmp.Diff）；`nil-only`＝无子串断言、只做 nil 比较（多数为 `err != nil`）；严格口径（连 `err != nil` 也没有）为 58。弱断言合计 262/2,053 = 12.8%（追踪文件 260/2,046 = 12.7%）。
- **弱断言最集中的包**：`internal/app` 131（sub 80 / nil 48 / noassert 3）、`internal/tools` 16、`internal/policy` 10、`internal/remote` 10、`internal/eval` 9、`internal/mcp` 7、`internal/prompt` 7、`internal/runtime` 7、`mobile` 7（含未跟踪 5 个 noassert）、`internal/desktop` 6。
- **skip 与 sleep**：`t.Skip` 90 个调用点全部在 `internal/`（`app` 29、`tools` 13、`ossandbox` 13、`sandbox` 8、`desktop` 7、`archtest` 7、`hooks` 4 等），无预算、无 CI 清单；`time.Sleep` 166 处（`app` 126 处 / 72 个 Test），是 FLK-01/02/04 的土壤；`t.Parallel` 为 0，测试串行执行。
- **限制**：AST 统计无法识别经 helper 函数间接断言的测试（会低估“other”），也无法识别仅靠 `if !ok` 布尔判断的断言；因此 12.8% 应视为**下限估计**，但初稿 35% 的文本正则口径已被证伪并弃用。

### 4.2 覆盖率与基线

- **基线**：46 键 vs `go list ./...` 52 包；mean 74.2%、median 79.2%、7 包 <60%、11 包 <70%、25 包 <80%；最后更新 `fb53486` 2026-12-26（已 3 天未刷新）。
- **缺失 6 包**：`packed`（无测试文件，实测 0.0%）、`shown` 96.8、`trace` 89.4、`webrobots` 94.9、`xlsx` 90.5、`yyignore` 98.7——后 5 个已有测试且覆盖高，只是未录入基线，棘轮对它们完全失明。
- **低覆盖实测（基线值）**：`platform` 15.7（9.9）、`runtime` 26.2（24.0）、`desktop` 51.4（37.3）、`relaytunnel` 47.6、`filelock` 56.6（56.0）、`ui/kit` 59.5、`cmd/yyrelay` 60.6、`cmd/yy` 0.0（`MISSING_ALLOWED`）。
- **E3b 基线过期**：live 高于基线的包中 `desktop` 差 14.1pp、`platform` 5.8pp、`runtime` 2.2pp、`filelock` 0.6pp；棘轮只在“低于基线 1.0pp”时报错，因此当前允许最高 14.1pp 的回退而不告警。

### 4.3 golden、fuzz、变异与门禁纪律

- **golden**：45 例，split 全空（45 train / 0 held-out / 0 regression），rubric 0；字段见 E6；**每一例都依赖子串或工具名，只有不到三分之一（14 例）验证落盘状态**。
- **fuzz / bench**：4 个 fuzz 目标（`FuzzDecode`、`FuzzExplain`、`FuzzShellSegments`、`FuzzNormalizePath`），3 个语料文件，5 个 benchmark；均不进 PR。
- **变异**：仅 `internal/dsv`、`internal/xlsx`，默认门槛 45.0%，基线 53.2% / 49.4%，合计 302 变异体 / 152 杀 / 146 存活（50.3%）；算子为 2 类语义（比较/布尔）共 9 个映射。
- **门禁自身**：`archtest` 31 个测试、6 处 `t.TempDir()` 负向夹具；`verify_fast` 15 项检查（5 门禁 + 10 Python 自测）；`release_smoke.py` 未接入 `release.yml`；`release.yml` 在 tag 时跑未分片根模块测试。
- **提交纪律**：近 80 提交 11 个 `fix:`，10 个改测试文件，8 个有 `fail-before:`，3 个缺（`d54b3ed`、`7e77b61`、`324b0d6`）；无 `no-test:` 标记。

## §5 五类系统性根因

| 根因 | 说明 | 对应发现 |
|---|---|---|
| R1 断言强度不足 | 测试“执行到了”但没断言“结果必须是什么”：子串、nil 判断、UI 文本存在性；变异杀伤率仅有的两个数据点约 50% | E4、E5、E10 |
| R2 枚举样例代替等价类 | 安全红线、路径、协议、持久化兼容都用手写样例覆盖，没有生成器/属性/差分/模型测试；一次修复只封死当时想到的写法 | E6、`8e307d9`/`1575005` |
| R3 门禁执行面与必需性缺口 | 本地完成定义不含 mobile/已提交改动/race/timing/棘轮；race 非必需；fuzz/变异只在夜间；Linux 只跑 18 包、不 vet 测试文件；发布烟测未接线 | E1、E2、E9 |
| R4 度量与覆盖盲区 | 覆盖率棘轮 6 包在视野外、容差 1pp、`--update` 可下调、基线过期（E3b）；低覆盖包恰是逃逸高发区；行覆盖被误当作质量指标 | E3、E7 |
| R5 门禁自证与流程缺口 | 门禁没有负向自测；oracle 改动无审计；`fail-before` 无机器校验；skip/flaky 无账本；`archtest` 以文本结构为主 | E8 |

## §6 「100× 覆盖率」的定义与目标

### 6.1 字面 100× 不可实现，也不应作为 KPI

| 口径 | 现状 | 字面 100× | 判断 |
|---|---|---|---|
| 语句覆盖率（基线 46 包均值） | 74.2% | 7,420% > 100% | **不可能**；即使做到 100% 也只有 1.35×（+25.8pp） |
| 测试数量/行数 | 2,046 Test / 101,859 行 | ≈20 万 Test / ≈1,000 万测试行 | 测试/生产比从 0.868→86.8；预算与耗时不可行，且不证明检出率上升（现 146/302 变异存活） |
| 变异杀伤率 | 50.3%（2 包） | >100% | 不可能；上限 100% |

`internal/app` 已约 82.7%、`internal/xlsx` 行覆盖 90.5% 但变异杀伤只有 49.4%，说明**继续堆行覆盖与缺陷检出率不相关**。

### 6.2 重定义：100× 有效缺陷检出能力

- **主指标（元审计口径）**：被杀死的变异体数 × 包覆盖广度 × 算子广度。现状 152 killed → 目标 15,200 killed = **约 100×**，拆解为：受测包 2→52（26×）× 杀伤率 50.3%→90%（1.79×）× 算子/变异体密度约 2.2×（≈102×）。
- **辅指标（归一化当量，初稿口径）**：`EDC = Σ_pkg(语句覆盖率_pkg × 变异杀伤率_pkg) / 包总数`（未度量包杀伤率记 0）。现状仅 `dsv` 可算：0.800×0.532=0.426 → **EDC ≈ 0.82%**；目标 52 包全入、核心 12 包 ≥0.90×0.85、其余 40 包 ≥0.80×0.70 → **EDC ≈ 60.7%（约 74×）**，取更严目标约 **87×**。

两者都是**路线目标与推算，不是承诺**；成本需先测基准确认（见 §9）。

### 6.3 合并目标表（×10 广度 × ×10 深度）

| 维度 | 现状（实测/快照） | 目标（判断） |
|---|---|---|
| 覆盖率棘轮纳管 | 46/52 包，6 盲区，基线过期 | 52/52、0 盲区、基线与 CI 同步刷新；均值 ≥90%、所有包 ≥80%、容差 ≤0.2pp、`--update` 需 `--allow-drop` 留痕 |
| 变异受测包 | 2/52 | 52/52 全量采样；PR 对高危包（`policy`/`approval`/`ossandbox`）抽样阻断 |
| 生成/杀死变异体 | 302 / 152（50.3%） | ≥30,000 / ≥15,200（杀伤 ≥90%） |
| 变异算子 | 2 类语义、9 个映射 | ≥25 类（条件取反、边界 ±1、返值零值/nil、错误分支删除、调用删除、算术/拼接替换等） |
| golden 用例 | 45（45 train / 0 held-out / 0 regression / 0 rubric） | ≥150（train 90 / held-out 30 / regression 30）+ rubric/Judge 校准 ≥10；每条含 `outcome` + 至少一个状态/审批/拒绝语义字段，子串只作补充 |
| 弱断言占比（AST） | 12.8%（262） | ≤5%，只降不升；新增测试禁止裸子串断言与固定 Sleep |
| 无断言 / Sleep / Skip | 8 追踪（13 工作树）/ 166 调用（97 Test）/ 90 调用点（64 Test） | 无断言 0（或显式 `oracle:` 标注）；Sleep 改条件等待/gate；skip 100% 登记原因，新增 0 静默 skip |
| fuzz / benchmark | 4 目标 / 3 语料 / 5 bench | ≥20 目标且每目标持续积累语料 / ≥12 bench（启动、切换、搜索、快照、工具循环、流式） |
| 门禁负向自证 | archtest 31 规则 / 6 处 TempDir；10 个脚本自测 | 31/31 规则各 1 个“破坏后必须红”夹具；oracle 改动审计、`fail-before` 提交校验、flaky/skip 统计自动化 |
| 提交纪律 | 近 80 提交 11 fix，8 有 `fail-before`、3 缺 | 100% 带失败测试或 `no-test:`；新增回归测试 100% 有变异验证记录 |
| 运行平台与阻断 | Windows 全量 + Linux 18 包 + 交叉 build；race 非必需 | Windows/Linux 全量非专属包 + 双目标 `go vet`（含测试文件）；race 为 PR 必需且覆盖 mobile；release 走分片全量 + mobile + `release_smoke` |

## §7 实施路线（合并两稿，估时为判断）

| 阶段 | 内容（目标可核对） | 规模/预算（判断） |
|---|---|---|
| 0. 冻结与盘点（0.5 天） | 固定 HEAD 与干净树；确认并行会话停写；记录 facts、baseline、golden、skip/sleep/弱断言账本；把本审计与设计文档 P0 清单合并排序 | 只读脚本 + 文档，不改生产 |
| 1. P0 堵门禁漏洞（1–2 天） | ① `coverage_ratchet.py`：对比 `go list` 包全集、零测试包 allowlist、`--update` 单调保护、**刷新过期基线（E3b）**；补 `internal/packed` 测试；`test_coverage_ratchet.py` 加“缺基线/零测试/下调/基线过期”负向单测。② `verify_fast`：改动包改用 merge-base diff（含已提交改动）、纳入 `mobile/`、app 改动扩到受影响测试。③ 必需门禁补 `Race`（并加 mobile）；CI 加 `GOOS=linux/darwin go vet ./...`；Linux 作业扩到全部非 Windows 专属包；`release.yml` 改走 `verify_full`/`test_all` 分片 + mobile + `release_smoke`。④ oracle 改动审计（排除 `docs/registry.json`）；`fail-before` 提交校验（存在性 + 本地 `-overlay` 复核）。⑤ skip/flaky 账本（`go test -json` 解析 skip，新增需登记） | 门禁脚本 + workflow；Go 测试新增 ≤600 行；oracle 改动独立提交 |
| 2. 变异扩面（3–5 天） | 先对 15 个核心包（policy/approval/sandbox/ossandbox/transcript/compact/eval/mcp/remote/remoteclient/memory/library/tools/runtime/xlsx）跑全量基线；算子扩到 ≥25 类；夜间按包分片（8–16 shard，目标单 shard ≤20m）；PR 对改动包抽样 100 变异体并阻断高危包；阈值 45→60→75→90 分阶段提 | 先测 4.2s/变异体成本再定采样；分片成本未实测 |
| 3. golden 分层与语义（2–3 天） | 45 例全标 `split`：train/held-out/regression 分桶（至少 30/10/5 起步，目标 90/30/30）；新增用例强制 `outcome` + 至少一个 `files/approvals/refused/transcript_*` 语义字段，`final_contains` 不作唯一断言；rubric/Judge 校准 ≥10 例；每类历史逃逸补 1 条 | 新用例 JSON 为主（不计 Go 行预算）；基线独立提交 |
| 4. 基建与断言质量（3–5 天） | ① 清零 substring-only/nil-only、固定 Sleep、无断言测试进白名单并标注 oracle；② mobile 加入 race/PR 矩阵；③ skip 账本按原因分类，能在 CI 跑的移出 skip；④ 新增 6 个 fuzz 目标（transcript/xlsx/yyignore/relay frame/DSV/MCP JSON）+ 种子入 testdata；⑤ 属性/差分测试（红线规范化器等价命令生成器、沙箱路径生成器、协议帧往返、持久化 legacy fixtures 矩阵）；⑥ E2E 旅程（空 profile 全旅程、重启续跑、跨聊天并发、手机/Web 读路径、设置/模型编辑/工作树/Diff 撤销/搜索/资料库）；⑦ 低覆盖包每包 +10pt | 先建账本再改测试；`budget.txt` 逐包注记 |
| 5. 持续度量（持续） | ① 提交级 `fail-before` 检查；② flaky/skip/断言削弱周报；③ mutation PR 抽样与夜间全量 dashboard；④ 性能趋势（benchstat、`-count=3`、goroutine/内存泄漏）；⑤ 视觉基线与 a11y/i18n 门禁；⑥ 逃逸回填制度（每个线上问题落 1 条 `fail-before` 测试并归因 R1–R5）；⑦ 终局“100× 有效覆盖”跟踪表（§6 指标） | 只作门禁/报告，不进生产 |

## §8 与既有文档的关系

- [`2026-12-29-test-suite-design.md`](2026-12-29-test-suite-design.md)：套件拓扑 T0–T8、契约 C1–C12、P0/P1/P2 用例清单与夹具规范；本文是其**审计依据与度量口径**，§7 阶段 1 直接对应其 P0-01/P0-14/P0-15。
- [`2026-12-29-regression-and-gate-audit.md`](2026-12-29-regression-and-gate-audit.md)：F1–F8 缺陷审计；本文复核 F1–F7 已闭环、F8 未闭环。
- [`2026-12-27-mutation-baseline.md`](2026-12-27-mutation-baseline.md)：变异基线 53.2%/49.4% 与 45% 门槛来源。
- [`2026-12-26-flaky-tests.md`](2026-12-26-flaky-tests.md)：FLK-01..04 与假阳性工程记录（FLK-02 是弱断言实证）。
- [`2026-12-26-testing-investment-policy.md`](2026-12-26-testing-investment-policy.md)：投入政策；本文不改变其“新增测试预算 ≥70% 投确定性门禁/契约集成”的方向。

## §9 未验证事项

1. 本文**未改生产代码、测试、CI、门禁与 oracle 文件**；只更新审计文档、只读盘点脚本 `scripts/suite_inventory.py` 与登记条目。
2. **全量覆盖率未重跑**：本轮只对低覆盖包与 6 个缺失包做了 `go test -cover` 定向实测，其余包取 `coverage_baseline.json` 快照；最终数值以干净树 `test_all.py --coverprofile` 为准。
3. **变异分数未重跑**：`dsv 53.2% / xlsx 49.4%` 来自 `2026-12-27-mutation-baseline.md`；之后有改动，实际分数需重跑确认（预算 1800s）。
4. **GitHub 分支保护**：`ci.yml:133-140` 注释称分支保护要求 `Gates` + `Test`；仓库外设置无法本地核实，“`Race` 不阻断”属基于注释的推算。
5. **100× 目标成本**：按 4.2s/变异体估算 15,200 killed ≈17.7 小时单进程；分片成本、算子扩到 25 类后的变异体总量/编译时间未实测，需先跑 2–3 个中等包校准。
6. **并行会话影响**：工作树有未提交改动与 2 个未跟踪 mobile 测试文件（7 Test、其中 5 个无断言）；本报告数字为 21:20–21:35 快照，落地前需在停写的干净树复测。
7. **计时类断言**：11 项 timing job 整组耗时未测；高负载下已知会误报（前次审计 F7）。
8. **AST 断言统计的局限**：helper 间接断言、布尔 `if !ok` 断言会被归入 `other` 或被低估；严格口径 58 与元审计 56 的 2 例差异来自 `HasPrefix/HasSuffix` 是否计入。
