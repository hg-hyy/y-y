# yy 剩余工作开发计划（发布前必做 / 产品缺口 / 工程债）

> 基线 `129e60f`（= `github/main`，2026-12-24）｜依据 [`2026-12-24-handover.md`](2026-12-24-handover.md) §3 与 [`_archive/implemented/2026-12-23-test-ci-audit.md`](_archive/implemented/2026-12-23-test-ci-audit.md) §9.5｜状态 `todo`：完成一项后在 [`2026-12-24-handover-log.md`](2026-12-24-handover-log.md) 追加记录，并把本文件对应行与 `2026-12-24-handover.md` §3 同步。

> **进度与环境勘误（2026-12-26）**：远端名勘误——当前仓库只有 `origin` 指向 GitHub `hg-hyy/y-y`，下文 `github` 远端写法一律按 `origin` 执行；§1 中的 `D://CS//go` 与 LLVM 路径是编制机路径，执行机以 `go env` 与 `PATH` 实测为准。E1 运行时侧已完成、轻量余项（flaky 清单、手动 `app-stability`、不吞红的重跑脚本）排在 `2026-12-26-todo-closure-plan.md` P6；E2 与 E3 排在 P1；E4 调整为优先补 `internal/runtime` 与 `internal/transcript`（P6）；E5 继续长期后置；R1–R5 发布收口排在 P2。 E7 决策（2026-12-26）：维持 `Cross-build` 交叉编译 `darwin/arm64`，暂不启用付费 macOS runner 作业；E6 的破坏性 VM 内沙箱实测仍列为外部环境人工项，不以本地未测冒充完成。本文状态保持 `todo`。

## §0 原则与阶段总览

三条约束：

1. 每项工作都有可回数字的验收（命令、输出、测试名），不写「看起来正常」。
2. 代码改动一律过 §1 的通用门禁，不另设私有检查；人工项用用例编号跟踪，不伪装成自动化。
3. 新加的自动化检查必须先证明「改坏会红」（探针），否则不算门禁。

| 阶段 | 主题 | 目标 | 出口 |
|---|---|---|---|
| P0 发布前必做 | v0.2.2 上线 | 打标签、产物核对、线上 CI 首跑、真机走查、记录回填 | v0.2.2 正式 release + 走查记录入库 |
| P1 工程债 | 让门禁可信 | flaky 隔离、供应链 pin、`cmd/yy` 黑盒、低覆盖包、拆包、沙箱复核 | 门禁误报为 0，供应链版本固定 |
| P2 产品缺口 | 功能补全 | 资料库、评测、远程/手机、多 Agent、侧栏 v2、UI 借鉴、杂项 | 各主题验收表全 PASS |

依赖关系：

```text
P0 (R1..R5) ──> 发布 v0.2.2
P1: E2 -> E3 -> E1 -> E4 -> E5（拆包，最大）
P1: E6（沙箱复核）、E7（macOS 评估）与 P0 并行
P2: F3（评测校准）-> F4（多 Agent 基准）；F2（资料库）独立；F1（远程）独立
```

## §1 通用门禁（每个代码提交都必须过）

本地环境（Windows Git Bash）：

```bash
export PATH="$HOME/.hyy/go/bin:/c/Users/Administrator/scoop/apps/llvm/current/bin:$PATH"
export GOMODCACHE="D:\\CS\\go\\pkg\\mod"
```

| 编号 | 命令 | 通过标准 |
|---|---|---|
| G1 | `gofmt -l cmd internal` | 无输出 |
| G2 | `go vet ./...` | 退出码 0 |
| G3 | `go test ./internal/archtest -count=1` | ok（D0–D13 文档门禁、行预算、facts 一致、changelog 同步） |
| G4 | `go test ./... -count=1 -timeout 30m` 且 `cd mobile && go test ./... -count=1` | 全 ok |
| G5 | `go test ./internal/app -count=1 -timeout 30m -coverprofile=coverage.txt` 后 `python scripts/coverage_ratchet.py coverage.txt` | `coverage ratchet ok (N packages)`（1.0 个百分点容差） |
| G6 | `CC=clang CGO_ENABLED=1 go test -race <触及的包> -count=1` | ok |
| G7 | 改发布说明时 `cmp CHANGELOG.md internal/app/changelog.md` | 无输出；`changelog.zh.md` 含同一小节 |
| G8 | 改了文件/行/测试数后 `YY_FACTS_UPDATE=1 go test ./internal/archtest -run TestDocsFacts -count=1` | `docs/generated/facts.md` 同步 |
| G9 | GitHub Actions 该次运行：`Test`、`Gates`、`Test (linux-amd64)`、`Mobile module`、`Race detector`、`Build`、`Cross-build` 全绿 | 线上运行绿色 |
| G10 | 涉及行预算（`internal/archtest/testdata/budget.txt`）时同步上调并写 `#` 原因 | archtest 通过 |

门禁自身也要被探针验证：新测试先改坏生产代码确认变红，再还原确认变绿。

## §2 P0 发布前必做（目标：v0.2.2 上线）

| 项 | 内容 | 依赖 | 执行人 | 验收 |
|---|---|---|---|---|
| R1 | 发布前核对与打标签 | 无 | 用户 | §5 REL-01..REL-07 |
| R2 | 线上 CI 首次运行核对 | 推送 `main` | 用户 | §7 CI-01..CI-15 |
| R3 | 0.2.2 真机走查（本轮新功能） | 新 `yy.exe` | 用户 | §6 MAN-A/B/C/D/E 全 PASS |
| R4 | 历史遗留人工验收（v0.2.1 / v0.1.4 / GUI 六场景） | 无 | 用户 | §6 MAN-F |
| R5 | 发布记录回填 | R1–R4 | 开发 | handover / release / roadmap 更新 |

### R1 发布前核对与打标签

**阶段目标**：版本号、变更日志、构建产物、标签与发布说明四者一致，且只在 CI 全绿后打标签。

**开发计划**

1. 核对 `mygo.json` `version` = `0.2.2`、`CHANGELOG.md` 有 `## 0.2.2`、三份 changelog 同步（G7）。
2. 本地过 G1–G6、G8；`release.cmd 0.2.2 -notest` 生成 `dist/yy-0.2.2-windows-amd64/`，核对 `yy.exe --version`。
3. 等 `main` 的 CI 全绿（R2），再 `git tag v0.2.2 <sha> && git push github v0.2.2`（`origin` 是 gitee，与发布无关）。
4. 观察 `release.yml`：`draft-release` → `build` → `publish`；在草稿页核对资产与正文后放行。
5. 按 `2026-12-19-release.md` 7 步在干净机/VM 做安装、免安装、更新、回滚、拒绝篡改验证。

**验收标准**

- `yy --version` 输出 `yy 0.2.2`；`CHANGELOG.md` 与嵌入副本逐字节一致。
- 远端 `github` 的 `refs/tags/v0.2.2` 指向 `main` 最新提交；GitHub Release 为正式发布（非草稿）。
- 资产齐全：`yy-setup-0.2.2-amd64.exe`、`yy-0.2.2-windows-amd64-portable.zip`、`yy-0.2.2-windows-amd64.tar.gz`、`update-windows-amd64.json`（含 `signature`/`signature2`）、`install.ps1`、`SHA256SUMS`，以及上一版到 `0.2.2` 的增量包（若 CI 取到上一版清单）。
- 发布正文为 `CHANGELOG.md` 的 `0.2.2` 小节原文，不是 compare 链接。
- `sha256sum -c SHA256SUMS` 全 OK。

**测试用例**：§5 REL-01..REL-14。

**门禁**：G1–G9；REL-01..REL-07 在本地与 Actions 记录上逐条核对。

### R2 线上 CI 首次运行核对

**阶段目标**：确认新增的 CI 作业在真实 GitHub runner 上按预期触发、按预期绿/按预期 advisory，且不破坏分支保护。

**开发计划**

1. 推 `main` 后打开 Actions，核对 10 个作业全部出现、耗时未超 `timeout-minutes`。
2. 对 advisory 作业（`Visual baselines`、`Static analysis`）记录结果但不作为阻塞；失败时下载 `golden-got`/日志并登记。
3. 手动触发一次 `Nightly`（`workflow_dispatch`），核对 race / fuzz / govulncheck 三作业。
4. 核对分支保护的必需检查仍是 `Test (windows-amd64)` 与 `Gates (windows-amd64)`。
5. 推 `v0.2.2` 标签后核对 `release.yml` 三作业（与 R1 第 4 步同一件事）。

**验收标准**

- 阻塞作业（Test、Gates、Test (linux-amd64)、Mobile module、Race detector、Build、Cross-build）全绿。
- `Coverage ratchet` 步骤输出 `coverage ratchet ok (N packages)`；`coverage-profile` 制品可下载。
- advisory 作业有明确结论（绿，或列出告警/像素差异并说明是否接受）。
- Nightly 三作业绿；次日 03:00 UTC 定时运行也绿。
- PR evidence 作业在 `pull_request` 上触发且自测脚本通过。

**测试用例**：§7 CI-01..CI-15。

**门禁**：G9；CI-01..CI-15 逐条勾销。

### R3 0.2.2 真机走查

**阶段目标**：新功能在真实桌面、真实模型、真实文件系统上逐项可用；不依赖测试替身。

**开发计划**

1. 用发布版 `yy.exe`（安装包或免安装版）在干净用户目录启动。
2. 按 §6 的 A–E 组逐条执行并记录（日期、版本、结果、截图/日志路径）。
3. 发现问题先归因：产品缺陷 → 开 issue/任务；测试缺口 → 补自动化用例；环境问题 → 记录。
4. 走查结论写入 `2026-12-24-handover-log.md`（追加）与 `2026-12-24-handover.md` §3.1。

**验收标准**

- MAN-A01..MAN-E04 每条有 PASS/FAIL 结论；FAIL 项有复现步骤与处理去向。
- 自动化侧：`go test ./internal/app -run 'TestShellNotePowerShell|TestInstructionsSwitch|TestGoldenPromptVersionIgnoresShellNote|TestGoldenEval' -count=1` 通过。

**测试用例**：§6 MAN-A..MAN-E（共 36 条）。

**门禁**：G4 + 走查记录入库；走查结论与 `2026-12-24-handover.md` §3.1 一致。

### R4 历史遗留人工验收

**阶段目标**：v0.2.1、v0.1.4 与真机 GUI 六场景的人工项有结论（PASS、FAIL 或明确「已过时不再验」）。

**开发计划**：按 `2026-12-24-handover.md` §3.1 第 0 条「既有未补项」逐条过；无法复现的旧版本项（v0.1.4）标注过时并说明理由。

**验收标准**：MAN-F01、MAN-F02 每条有结论；过时项写明原因。

**测试用例**：§6 MAN-F。

**门禁**：走查记录入库。

### R5 发布记录回填

**阶段目标**：文档与真实发布状态一致，后来者不再误以为未发布。

**开发计划**

1. `2026-12-24-handover-log.md` 追加本次发布小节（版本、标签、提交、产物、走查结论）。
2. `2026-12-19-release.md` 末尾「现状」段更新为 v0.2.2 已发布及验证情况。
3. `2026-12-17-roadmap.md` 的 W4 行更新。
4. 本文件对应行标为完成。

**验收标准**：三份文档与 GitHub Release 状态一致；`go test ./internal/archtest -count=1` 通过（D10 只追加、D9 链接）。

**测试用例**：REL-14；文档侧 G3。

**门禁**：G3、G9。

## §3 P1 工程债

| 编号 | 项 | 优先级 | 预估 | 依赖 | 主要交付 |
|---|---|---|---|---|---|
| E1 | flaky 隔离与测试稳定性 | P1 | 2–3 天 | 无 | nightly `app-stability`、失败重跑标注、flaky 清单（运行时 flaky 标注已于 2026-12-24 落地，见下） |
| E2 | Actions SHA pin 与依赖固定 | P1 | 0.5 天 | 无 | 全部 `uses:` 固定 40 位 SHA + 校验步骤 |
| E3 | `cmd/yy` 黑盒测试 | P1 | 1 天 | 无 | `cmd/yy/main_test.go` |
| E4 | 低覆盖率包补齐 | P1 | 3–5 天 | E3 | desktop / transcript / cmd/yyrelay / platform 覆盖率上调并更新基线 |
| E5 | 拆包 Phase 4/5 | P2 | 1–2 周 | E1 | 抽 UI 四包，`app` 收敛为 composition root |
| E6 | OS 沙箱与对抗审查未验证项 | P2 | 3–5 天 | 无 | 实测记录（§3.3 第 3 条） |
| E7 | macOS 实机 / runner 评估 | P2 | 1 天 | R2 | 决策记录（启用 runner 或维持仅交叉构建） |

### E1 flaky 隔离与测试稳定性

**阶段目标**：任何 `internal/app` 测试失败都能区分真失败与环境抖动；抖动不静默吞掉，且已知抖动用例可追溯。

> **进度（2026-12-24）**：运行时侧已完成——`internal/app/bashflaky.go` 在同一次运行内对同一目录同一 bash 命令的退出码变化追加「疑似 flaky，不要重跑碰通过」提示（只标注不拦截，超时不比较）；验证入口 `scripts/verify_fast.py` / `verify_full.py`（`--list` 可打印命令）与自测 `scripts/test_verify.py` 已落地。仍待做：nightly `app-stability`、CI 失败重跑标注、`docs/2026-12-26-flaky-tests.md` 与 E1-T1～T3。

**开发计划**

1. `.github/workflows/nightly.yml` 增 `app-stability` 作业：`go test ./internal/app -count=3 -timeout 90m`（advisory），失败时上传日志制品。
2. CI `Test` 作业的 `internal/app` 失败自动重跑 1 次并把重跑结果写进 `$GITHUB_STEP_SUMMARY`（首次失败、重跑通过 → 标注 `FLAKY` 但仍以第一次结果为准，避免吞红）。
3. 时钟敏感断言统一改为条件等待（`waitText` / `waitTurnDone` 模式）；已知时钟竞争已修（`resilience.WrittenSince` 按账本顺序，见 `2026-12-24-handover-log.md` §131），补 `-count=30` 复现脚本说明。
4. 新增 `docs/2026-12-26-flaky-tests.md`（status `reference`，登记 flaky 用例、首次发现日期、根因、状态），按 D0–D13 登记到 `docs/registry.json` 与 `docs/README.md`。

**验收标准**

- 连续 3 次 `nightly` 的 `app-stability` 绿。
- 探针：临时在一个测试里注入 `time.Sleep` 竞争，`-count=3` 能红，且 CI 重跑标注流程可见（本地以脚本模拟验证）。
- `docs/2026-12-26-flaky-tests.md` 通过 D6/D7。

**测试用例**

| 编号 | 步骤 | 预期 |
|---|---|---|
| E1-T1 | `go test ./internal/app -run '^(TestSideEffectRepeatAfterEditRuns|TestLedgerDigestIndex|TestHookRunsAreAudited)$' -count=30 -count=1`（分三次） | 0 失败 |
| E1-T2 | 注入 `time.Sleep(1ms)` 竞争后同命令 | 至少一次失败，日志指出断言 |
| E1-T3 | nightly 手动 dispatch `app-stability` | 作业出现在 Actions，耗时 < 90 min |

**门禁**：G1–G9；nightly 连续 3 次绿；`archtest` 通过。

### E2 Actions SHA pin 与依赖固定

**阶段目标**：第三方 action 不再随 tag 漂移；新 workflow 无法引入未固定 action。

**开发计划**

1. 用 `gh api repos/actions/checkout/git/ref/tags/v4` 等取各 action 的 commit SHA，把 `.github/workflows/*.yml` 的 `uses: actions/xxx@vN` 改为 `uses: actions/xxx@<40位SHA> # vN.x.y`。
2. 新增 `scripts/check_action_pins.py`：扫描 `.github/workflows/*.yml` 的 `uses:`，要求 `@` 后为 40 位十六进制；允许本地 `./` 路径。`scripts/auto-pr/test_scripts.py` 增其自测用例（含 `@v4` 应失败）。
3. `ci.yml` 的 `Gates` 作业增加一步 `python3 scripts/check_action_pins.py`。
4. dependabot 的 `github-actions` 配置保持 weekly，自动提 SHA 更新 PR。

**验收标准**

- 工作流中所有 `uses:` 带 40 位 SHA 与版本注释。
- 探针：把某处改回 `@v4` → `python scripts/check_action_pins.py` 退出非 0；还原后 0。
- CI `Gates` 新增步骤绿。

**测试用例**

| 编号 | 步骤 | 预期 |
|---|---|---|
| E2-T1 | `python scripts/check_action_pins.py` | 退出 0，输出 pinned 数量 |
| E2-T2 | 改一个 `@v4` 再跑 | 退出非 0 并指出文件行 |
| E2-T3 | `python scripts/auto-pr/test_scripts.py` | 含 pin 自测全 OK |

**门禁**：G1–G9、G3（workflow 不参与 Go 构建）；新步骤在 `Gates` 线上绿。

### E3 `cmd/yy` 黑盒测试

**阶段目标**：`cmd/yy` 从零测试变为有黑盒覆盖：命令行子命令的退出码与输出被钉住。

**开发计划**

1. 新建 `cmd/yy/main_test.go`（`package main`），用 `os/exec` 编译并运行 `yy.exe`（或 `go run`）测试无窗口路径：
   - `--version` / `-version` / `version` → stdout `yy <Version>`，退出 0；
   - `eval --help` / 非法参数 → usage 写到 stderr，退出非 0（以 `RunEvalCLI` 实际语义为准）；
   - `mcp help` → usage，退出 0；`mcp unknown` → 非 0；
   - `skill list` → 退出 0（临时 `YY_HOME`/`HOME` 避免读真实目录）；
   - `-p` 无模型配置 → 非 0 且有可读错误（用临时 `YY_HOME` 隔离）。
2. 明确不测会开窗口的路径（无子命令的默认启动、单实例锁）。
3. `scripts/coverage_baseline.json` 中 `yy/cmd/yy` 从 0.0 更新为实测值。

**验收标准**

- `go test ./cmd/yy -count=1` 通过，且不弹出窗口、不依赖真实 `~/.yy`。
- 至少覆盖 `--version`、`eval`、`mcp`、`skill`、`-p` 五条路径；`yy/cmd/yy` 覆盖率 > 0（目标 ≥ 40%）。

**测试用例**

| 编号 | 步骤 | 预期 |
|---|---|---|
| E3-T1 | `go test ./cmd/yy -count=1` | ok |
| E3-T2 | 探针：把 `--version` 输出改为 `yy v` | 测试 FAIL |
| E3-T3 | `go test ./cmd/yy -cover -count=1` | 覆盖率 > 0 |

**门禁**：G1–G9；`Test (windows-amd64)` 自动覆盖新测试。

### E4 低覆盖率包补齐

**阶段目标**：低覆盖包（`internal/desktop`、`internal/transcript`、`cmd/yyrelay`、`internal/platform`）覆盖率抬升到可维护水平，棘轮基线随之上调。

**开发计划**

1. 以 `go test ./... -coverprofile` 找每包未覆盖函数（`go tool cover -func`），按「纯函数 → 状态机 → 平台分支」顺序补测。
2. 先补 `internal/transcript`（保存/读取/归档/损坏自愈）与 `cmd/yyrelay`（参数校验、退出码），再补 `internal/desktop`（能测的纯逻辑；平台调用用接口注入）。
3. 每包完成后更新 `scripts/coverage_baseline.json`（用 `scripts/coverage_ratchet.py --update` 或手改并实测验证）。

**验收标准**

- 每包覆盖率较 2026-12-24 基线提升 ≥ 5 个百分点，或达到 70%（取较低者）；`internal/desktop` 目标 ≥ 45%。
- `python scripts/coverage_ratchet.py` 在新基线上通过。
- 新增测试全部可在 CI Linux/Windows 上稳定运行（无平台专属 skip 外的依赖）。

**测试用例**

| 编号 | 步骤 | 预期 |
|---|---|---|
| E4-T1 | `go test ./internal/transcript ./cmd/yyrelay ./internal/desktop ./internal/platform -cover -count=1` | 覆盖率达标 |
| E4-T2 | 合并 profile 后 `python scripts/coverage_ratchet.py` | ok |
| E4-T3 | `go test ./... -count=1 -timeout 30m` | 全 ok |

**门禁**：G1–G9、G5。

### E5 拆包 Phase 4/5

**阶段目标**：`internal/app` 从单体收敛为 composition root；UI 逻辑按 `transcript` → `chatside` → `panel` → `settings` 四包迁出（见 `2026-12-16-internal-app-optimization.md`）。

**开发计划**

1. 先立 archtest 边界规则（新包不得反向依赖 `internal/app`）。
2. 每阶段只迁一个包：视图函数改 `func (s *State) (c *ui.Context)`，测试随迁出，`package app` 只保留接线。
3. 每阶段跑全量 `internal/app` 测试与覆盖率棘轮，确保不降。

**验收标准**

- 四包迁出完成，`internal/app` 生产行数较起点明显下降（引用 `docs/generated/facts.md`）。
- `go list -deps` 无循环；archtest 新规则通过；覆盖率不低于迁移前。

**测试用例**

| 编号 | 步骤 | 预期 |
|---|---|---|
| E5-T1 | `go test ./internal/app ./internal/app/... -count=1 -timeout 30m` | ok |
| E5-T2 | `go test ./internal/archtest -count=1` | ok（含新边界规则） |
| E5-T3 | `python scripts/coverage_ratchet.py` | ok |

**门禁**：G1–G9。

### E6 OS 沙箱与对抗审查未验证项

**阶段目标**：把 `docs/_archive/implemented/2026-12-20-adversarial-review-2.md` §3 的未验证项变成实测结论。

**开发计划**：在隔离 VM 里逐条实测——默认 `workspace_write` 下 A1/A2 破坏命令被 Windows Low 完整性拦截；`mklink /J` 在 workspace 内是否允许；`side` 运行期只读门；hooks 签名；MCP 生命周期；session 锁；eval golden 在非 Windows 环境差异。结果追加到审查文档「修复状态」表。

**验收标准**：每条有命令、输出、结论（拦截/允许/不适用）；发现绕过即开 P0 修复任务。

**测试用例**

| 编号 | 步骤 | 预期 |
|---|---|---|
| E6-T1 | VM 内以 Low 完整性运行 A1/A2 命令 | 被拦截并写审计 |
| E6-T2 | workspace 内 `mklink /J` | 记录允许或拒绝及依据 |
| E6-T3 | `-race` 下跑 `side` 只读门与 hooks 签名测试 | ok |

**门禁**：G3（文档链接/登记）；无代码改动则不需要 G4–G6。

### E7 macOS 实机 / runner 评估

**阶段目标**：明确 macOS 是「只交叉构建」还是「上 runner 跑测试」。

**开发计划**：评估 GitHub `macos-latest` 成本与时长、平台相关包（`internal/platform`、`internal/ossandbox`）在 macOS 上的可测性；给出决策并写入审计文档 §9.3。

**验收标准**：决策记录（含理由与成本）；若启用，CI 增 `Test (macos-arm64)` 作业且首跑有结论。

**测试用例**

| 编号 | 步骤 | 预期 |
|---|---|---|
| E7-T1 | 若启用：手动触发 CI 看 macOS 作业 | 通过或列出平台失败清单 |
| E7-T2 | 若维持：`Cross-build` 作业含 `darwin/arm64` | 绿 |

**门禁**：G9。

## §4 P2 产品缺口

| 编号 | 主题 | 预估 | 依赖 | 来源 |
|---|---|---|---|---|
| F1 | 远程接管与手机端 | 1–2 周 | 无 | `2026-12-24-handover.md` §3.2 |
| F2 | 资料库补全 | 3–5 天 | 无 | `_archive/implemented/2026-12-22-fetch-crawl-library.md` §5–§6 |
| F3 | 评测：Judge 校准与快慢分层 | 3–5 天 | 无 | `_archive/implemented/eval-set-design.md`、`_archive/implemented/2026-12-20-eval-verification-gap.md`（快慢验证入口已落地，Judge 校准待做） |
| F4 | 多 Agent 与长程 harness | 2–3 周 | F3 | `_archive/implemented/2026-12-20-multi-agent-gap-matrix.md` §3.2 |
| F5 | 侧栏对话 v2 | 1 周 | 无 | `_archive/implemented/2026-12-20-side-chat-design.md` §13 |
| F6 | dsh-Go UI 借鉴后续 | 1 周 | 无 | `2026-12-21-dsh-go-ui-borrow.md` §7–§8 |
| F7 | 杂项（记忆默认、worklog 抽取、Rustxng、auto-pr 可选） | 按项 | 无 | `2026-12-24-handover.md` §3.2–§3.3 |

### F1 远程接管与手机端

**阶段目标**：手机端在真机与外网可稳定接管桌面会话。

**开发计划**

1. 真机验收：Android 装 APK 连桌面、iOS 经 Tailscale/同网段、热点实测、抓包确认 TLS 1.3 与指纹、`yy_screen` 十字标记坐标核对。
2. 外网中继实测：4G/5G 经中继聊天、切网、中继重启、主机睡眠唤醒重连时序。
3. 功能补全：配对页解析桌面配对 URL（`&relay=…&host=…`）、Android 系统返回键回退会话列表、会话列表实时推送（P3）、后台推送（视 MyGo 能力）。

**验收标准**：真机与外网每条用例有记录；`go test ./internal/remoteclient ./internal/relaytunnel -count=1` 与 `cd mobile && go test ./...` 通过。

**测试用例**

| 编号 | 步骤 | 预期 |
|---|---|---|
| F1-T1 | 手机 4G 经中继连接并聊天 | 消息往返 < 2 s，断网 30 s 内自动重连 |
| F1-T2 | 切网（WiFi → 4G） | 会话不丢，自动重连 |
| F1-T3 | 中继重启 | 主机与手机重新注册，旧会话恢复 |
| F1-T4 | 手机点「返回」 | 回到会话列表（或记录当前行为） |
| F1-T5 | 配对页扫桌面二维码/粘贴 URL | 自动填入 relay 与 host |

**门禁**：G1–G9；真机记录入库。

### F2 资料库补全

**阶段目标**：资料库覆盖常见网页形态与日常维护操作。

**开发计划**：SPA/登录墙标注与提示（不强行抓）；Cookie 与分页策略；`library_tag` 改标签与重复/过期清理命令；host 握手失败记忆持久化；GBK 真实站点与 depth 2 / 20 页耗时实测。

**验收标准**：新工具进 `toolsurface` 表（默认面预算不涨，G3 的 `TestToolSurfaceMatrix`/`TestDefaultSurfaceBudget` 通过）；`library_*` 权限分类正确（写类需审批不可记住）；真实站点抓取记录。

**测试用例**

| 编号 | 步骤 | 预期 |
|---|---|---|
| F2-T1 | `library_add` 抓 GBK 站点 | 正文中文正确 |
| F2-T2 | depth 2 / 20 页抓取 | 耗时可接受且不丢页 |
| F2-T3 | 重启后首次抓同一 TLS 超时站点 | 不再等满 10 s（若已持久化） |
| F2-T4 | `library_tag` 与清理命令 | 索引同步，`library_search` 可查到新标签 |

**门禁**：G1–G9、G5。

### F3 评测：Judge 校准与快慢分层

**阶段目标**：`OpenAIJudge` 与人工一致率达到可用阈值；验证有快慢两档。

> **进度（2026-12-24）**：快慢两档已落地为 `scripts/verify_fast.py`（gofmt + `go vet ./...` + `internal/archtest` + 改动包 `go test`；改到 `internal/app` 时只跑三项 CI 门禁测试，本机实测约 54 s）与 `scripts/verify_full.py`（再跑 `go test ./... -timeout 30m`、mobile 测试与构建），`/init` 的 AGENTS.md 起始模板要求写明两条命令；运行时 flaky 识别见 `internal/app/bashflaky.go`。仍待做：20 条人工标注跑 `OpenAIJudge` 的一致率与偏差、`TestGoldenEval` 复测。

**开发计划**：用 20 条人工标注样本跑 `OpenAIJudge`，计算一致率与偏差；`verify-fast`/`verify-full` 分层与 flaky 识别；结果写入 `_archive/implemented/eval-set-design.md`。

**验收标准**：一致率有数字（建议 ≥ 0.8 才启用 Judge 判分）；`verify-fast` 在 60 s 内完成且覆盖核心用例；`TestGoldenEval` 仍绿。

**测试用例**

| 编号 | 步骤 | 预期 |
|---|---|---|
| F3-T1 | 20 条标注跑 Judge | 输出一致率报告 |
| F3-T2 | `go test ./internal/eval -count=1` | ok |
| F3-T3 | `YY_EVAL_UPDATE=1 go test ./internal/app -run '^TestGoldenEval$'`（仅校准后） | 指纹按预期更新 |

**门禁**：G1–G9；G8（facts）。

### F4 多 Agent 与长程 harness

**阶段目标**：补齐 P2/P3 剩余机制，使多 Agent 从「可演示」到「可恢复、可计量」。

**开发计划**：重规划循环与 replan 计数/预算；消息持久化与跨进程投递（队列/租约/至少一次重投）；真实副作用补偿接入；verifier/synthesizer 接入真实流程与「单 vs 多」基准；write-capable worker 子代理（同一 worktree、单写者锁、回报上限）；诊断模式请求体录制（默认关）；todo 跨进程。

**验收标准**：每项有单测与集成测；基准有数字；默认关闭的开关保持默认关。

**测试用例**

| 编号 | 步骤 | 预期 |
|---|---|---|
| F4-T1 | replan 预算耗尽 | 停止重规划并给出原因 |
| F4-T2 | 投递中断后重投 | 至少一次投递且不重复副作用 |
| F4-T3 | write worker 并发写 | 单写者锁生效 |
| F4-T4 | 诊断模式 | 仅开启时写请求体，默认不写 |

**门禁**：G1–G9、G5、G6。

### F5 侧栏对话 v2

**阶段目标**：侧栏会话支持写权限与审批排队，补审计与入口。

**开发计划**：先出「侧栏审批排队」设计文档；实现写权限与排队；`/side status`、`Esc` 关闭、`side-*.json` 审计；聊天列表/设置页入口。

**验收标准**：设计文档登记；侧栏写操作走审批；`Esc` 关闭且不残留；审计文件格式有测试。

**测试用例**

| 编号 | 步骤 | 预期 |
|---|---|---|
| F5-T1 | `/side` 内请求写文件 | 弹审批，批准后写入 |
| F5-T2 | 审批排队两条 | 顺序处理不丢 |
| F5-T3 | `Esc` 关闭侧栏 | 会话只读状态与审计记录正确 |

**门禁**：G1–G9。

### F6 dsh-Go UI 借鉴后续

**阶段目标**：主题包加载、文案规范、批次 4 立项评估。

**开发计划**：主题包先只收 `palette`；报错/按钮文案按「发生了什么＋怎么办」规范全量统一；批次 4（可视化回复 v1）单独立项文档。

**验收标准**：文案规范检查（可写成 archtest 或 lint 规则）；主题包加载有测试；立项文档登记。

**测试用例**

| 编号 | 步骤 | 预期 |
|---|---|---|
| F6-T1 | 切换主题包 | 调色板生效，重启保留 |
| F6-T2 | 文案扫描 | 无「请/您可以」类禁止词 |
| F6-T3 | 批次 4 文档 | 登记且通过 D0–D13 |

**门禁**：G1–G9。

### F7 杂项

**阶段目标**：逐项决策并落地或明确不做。

**开发计划**：长期记忆组默认开关（需产品确认）；模型版后台 worklog 抽取；Rustxng 集成（A 路线 MCP 实测或适配壳）；auto-pr 可选项（定时扫 issue、GUI 全流程、fine-grained PAT）。

**验收标准**：每项有决策记录；做了的有测试与门禁。

**测试用例**

| 编号 | 步骤 | 预期 |
|---|---|---|
| F7-T1 | 记忆组默认开关决策 | 文档记录 + 配置默认值测试 |
| F7-T2 | worklog 抽取 | 生成 `dead_ends`/`open` 且可关闭 |
| F7-T3 | Rustxng 实测 | 记录审批次数与召回结果 |

**门禁**：G1–G9。

## §5 发布详细测试用例（REL）

环境：本地仓库（Windows Git Bash）与 GitHub 网页/Actions。每条记录命令、输出与日期。

| 编号 | 前置 | 步骤 | 预期 |
|---|---|---|---|
| REL-01 | 工作区干净 | `python -c "import json;print(json.load(open('mygo.json'))['version'])"`；`grep -c '^## 0.2.2' CHANGELOG.md`；`cmp CHANGELOG.md internal/app/changelog.md`；`grep -c '^## 0.2.2' internal/app/changelog.zh.md` | 输出 `0.2.2`；三份各 ≥ 1 个 `## 0.2.2`；`cmp` 无输出 |
| REL-02 | 工作区干净 | 依次跑 G1–G6、G8 | 全部通过 |
| REL-03 | 本地有更新私钥（`%APPDATA%\mygo\update-keys\mygo-update.key` 或 `MYGO_UPDATER_PRIVATE_KEY`） | `release.cmd 0.2.2 -notest`；`dist/yy-0.2.2-windows-amd64/yy.exe --version`；`ls dist/yy-0.2.2-windows-amd64/`；`unzip -l dist/yy-0.2.2-windows-amd64-portable.zip` | 版本输出 `yy 0.2.2`；目录含安装包/tar.gz/update json/install.ps1/SHA256SUMS；portable zip 含 `yy.exe`、`README.md`、`LICENSE`、`THIRD_PARTY_NOTICES.md` |
| REL-04 | `main` CI 全绿（CI-01..CI-11） | `git tag v0.2.2 <main-sha> && git push github v0.2.2`；`git ls-remote github refs/tags/v0.2.2` | 远端 tag 指向同一 SHA |
| REL-05 | REL-04 | Actions 打开 `Release` 运行；等 `draft-release` 完成 | 三作业出现；draft release 创建；正文等于 `CHANGELOG.md` 的 `0.2.2` 小节原文（非 compare 链接）；标签与 `mygo.json` 一致 |
| REL-06 | REL-05 | 等 `build` 完成；在草稿页核对资产；下载 `SHA256SUMS` 后 `sha256sum -c SHA256SUMS` | 资产：`yy-setup-0.2.2-amd64.exe`、`yy-0.2.2-windows-amd64-portable.zip`、`yy-0.2.2-windows-amd64.tar.gz`、`update-windows-amd64.json`（含 `signature` 与 `signature2`）、`install.ps1`、`SHA256SUMS`，以及上一版到 `0.2.2` 的 `.delta`（若存在）；`SHA256SUMS` 含 portable zip 行；校验全 OK |
| REL-07 | REL-06 | 等 `publish` 完成；刷新 Releases 页 | 草稿转正式；`latest` 为 `v0.2.2` |
| REL-08 | 干净 Windows 机/VM | 下载并运行 `yy-setup-0.2.2-amd64.exe`；安装后终端 `yy --version`；启动 yy | 输出 `yy 0.2.2`；托盘图标出现；再次启动只激活已有窗口（单实例）；设置 › 通用可打开 |
| REL-09 | 干净目录 | 解压 `yy-0.2.2-windows-amd64-portable.zip`；运行 `yy.exe --version`；打开右侧面板终端标签 | 输出 `yy 0.2.2`；终端标签可开（无附带 DLL，`ghostty-vt.dll` 已内嵌）；`SHA256SUMS` 有该 zip 行 |
| REL-10 | 已安装 v0.2.1（或 v0.2.0） | 设置 › 通用 › `Check for updates`；查看说明；点 `Install and restart` | 显示 `0.2.2` 与发布说明；确认前不下载；下载显示百分比；重启后 `yy --version` = `yy 0.2.2` |
| REL-11 | REL-10 后 | 破坏新版本目录的 `yy.exe` 使其窗口出现前退出；重启 yy | 自动回滚旧版本；通用页提示被回滚版本；同一版本不再提示更新 |
| REL-12 | 有更新可用时 | 修改下载到的 `update-windows-amd64.json` 或更新归档一字节后触发检查/安装 | 签名或 SHA-256 校验失败并提示；旧版本保留 |
| REL-13 | 任一作业失败场景 | 在 Actions 对该次运行点 `Re-run failed jobs` | `draft-release` 检测到草稿已存在跳过创建；`build` 重跑并上传；`publish` 转正；不产生重复草稿 |
| REL-14 | REL-07..REL-12 | 更新 `docs/2026-12-24-handover.md` §3.1、`docs/2026-12-24-handover-log.md`（追加）、`docs/2026-12-19-release.md`「现状」段、`docs/2026-12-17-roadmap.md` W4 行、本文件状态 | 文档与 Release 状态一致；`go test ./internal/archtest -count=1` 通过 |

## §6 真机走查详细测试用例（MAN）

通用前置：发布版 `yy.exe` 放在工作区外（解除 SmartScreen 或走安装包）；从普通桌面/终端启动（非沙箱 shell），以使用真实 `~/.yy`；模型已配置可用的真实端点；每条记录「日期 / 版本 / PASS 或 FAIL / 证据（截图或 `yy.log` 路径）」。

### A. 本轮新功能（快捷键与设置）

| 编号 | 步骤 | 预期 |
|---|---|---|
| MAN-A01 | 生成回复时按 `Esc`；输入框聚焦时按 `Esc`；有弹窗时按 `Esc` | 停止生成；清空/还焦点；关闭弹窗（按上下文优先级） |
| MAN-A02 | 依次按 `Ctrl+F`、`Ctrl+,`、`Ctrl+B`、`Ctrl+J`、`F11`、`Ctrl+Alt+Q`、`Ctrl+Alt+Up`、`Ctrl+Alt+Down`、`Ctrl+Alt+L`、`Ctrl+D` | `Ctrl+F` 只在输入框填入 `/search `（不直接执行）；`Ctrl+,` 开设置；`Ctrl+B` 切侧栏；`Ctrl+J` 切面板；`F11` 全屏切换；`Ctrl+Alt+Q` 截图进附件；上下切会话；`Ctrl+Alt+L` 定位当前会话；`Ctrl+D` 语音开关 |
| MAN-A03 | 设置 › 通用 › 窗口快捷键：改一项、清空一项、点「恢复默认」 | 改动即时生效（不重启）；清空后按键无动作；恢复默认回到默认表 |
| MAN-A04 | 设置 › 通用 四张卡片：人设、用户指令、后续推荐、在步骤中显示文件修改 | 人设追加到系统提示；用户指令编辑 `~/.yy/AGENTS.md` 下一轮生效；后续推荐开启后回复下方出现 2–3 个按钮且点击填入输入框；文件修改开关切换后步骤内改动可见性随之变化 |
| MAN-A05 | 设置 › 模型 › 长期记忆：新增一条、编辑、忘记；重启 yy | 列表按作用域分组；增改删生效并持久化；重启后保留 |
| MAN-A06 | 880×620 设置面板逐页滚动到新卡片 | 卡片布局正常、可滚动、无遮挡或截断 |

### B. 模型与设置窗口（2026-12-23）

| 编号 | 步骤 | 预期 |
|---|---|---|
| MAN-B01 | 设置 › 模型：Add model 填两个不同端点地址与各自密钥并保存；Edit 回填且密钥留空保存；Delete 一条；只剩一条时看删除按钮 | 列表出现新条目；留空密钥保持原值；删除需确认；仅剩一条删除禁用；删除当前条目自动切到另一条 |
| MAN-B02 | 侧栏模型菜单与 `/model` 切换模型后发一条消息 | 请求打到新端点且带新密钥（看服务端日志） |
| MAN-B03 | 用旧单模型 `config.json`/`auth.json` 启动 | 迁移为列表后密钥仍可用，无需重填 |
| MAN-B04 | 拖设置标题栏移动；悬停右下角并拖动缩放；缩到最小；拖出窗口外；关闭重开 | 标题栏拖动时指针为普通箭头；悬停右下角出现缩放光标但无点阵；最小 720×520；不越出主窗口；重开回到 880×620 居中 |
| MAN-B05 | 发一条会改文件的请求：看回复下改动卡片；点标题折叠再展开；点右下角「在面板中打开」；点文件行 | 卡片默认展开列全部改动文件；折叠后只剩标题行；再点展开；按钮打开右侧改动页签；点文件行打开该文件改动 |
| MAN-B06 | 让模型一次问 2–3 个问题（`ask_user` 多题）：逐题作答、切上一题、末步发送 | 头部有上一题/下一题箭头与 `N / M` 步号；切换保留已选/已填；末步「发送回答」；聊天步骤下方每题一行、答案另起一行，步骤行写明题数；模型收到每题一行的合并答案 |
| MAN-B07 | 打开右侧面板与问题导航条；点改动页签「分栏视图」；切回「统一视图」 | 导航条不压住用户消息气泡；1200 窗口侧栏展开到 527、折叠到 720；1440 窗口展开到 720；切回不变窄 |
| MAN-B08 | 改动对比视图看右侧；看详情按钮文案 | 无绿色竖条；按钮为「对比其他版本」 |
| MAN-B09 | 把聊天区拖到最窄 420 | 输入框附件/语音/工作树只剩图标；发送按钮不被面板或导航条压住 |
| MAN-B10 | 触发后台任务（长命令或运行中回合）：看输入框上方胶囊；点击展开；点卡片 × | 默认折叠为「后台任务」+ 运行数胶囊；展开列出全部后台任务（含其他会话运行中的回合与本地后台命令）；× 折叠回胶囊 |
| MAN-B11 | 改动页签打开长文件：拖滚动条滑块、点轨道、在差异区滚轮 | 自绘滚动条可拖可点可滚；滑块跟随滚动；无绿色竖条 |
| MAN-B12 | 拖动改动列表与差异之间的分隔线到最小/最大；双击；展开折叠文件时间线 | 列表最小 58、详情至少 120、不超过列表行数；双击复位到 172；展开折叠时差异视图与滚动位置不跳动 |
| MAN-B13 | 设置 › 通用 › 外观 › 小地图：开，看编辑器与改动页签；关，再看 | 开：编辑器右侧小地图并隐藏自带滚动条（点击/拖动/滚轮可滚）；改动页签小地图替代滚动条（拖框、点列、列上滚轮）；关：小地图消失、滚动条回来、滚动位置保持 |
| MAN-B14 | 在工作区跑一次 `npm` 或构建；看改动页签与「本次聊天」来源；撤销一次 | 不出现 `.npm-cache`、`node_modules`、`__pycache__`、`dist`、`build` 等；撤销不恢复也不删除这些目录（旧快照仍可撤销） |

### C. 0.2.2 未走查功能

| 编号 | 步骤 | 预期 |
|---|---|---|
| MAN-C01 | 新建会话选「工作树」发任务；看聊天头部；在 Diff 面板合并或丢弃；打开工作树清理对话框 | 分支自动命名 `yy/<base>-<8hex>`；头部显示分支徽标；合并/丢弃需确认并写审计；清理按 7 天或全部，跳过风险项并给出原因 |
| MAN-C02 | Diff 面板切「工作树 / 已暂存 / 某提交」；看 +N/-M；对单个 hunk 撤销；`/undo` | 三种来源结果正确；+N/-M 合计正确；单 hunk 撤销只回退该 hunk 且 `/undo` 可回收 |
| MAN-C03 | 侧栏过滤框输入大小写与中文子串；无命中；按 `Esc`；`/search 词1 词2`、`/search "短语"`；看标题命中、片段高亮、200 上限 footer、分组折叠；扫描中按 `Esc`；关闭再开 | 过滤即时且无磁盘读；无命中提示；`Esc` 清空并离开焦点；多词 AND 与短语生效；标题标 `title`；一条消息多片段高亮；footer 显示上限；分组可折叠；`Esc` 取消扫描；关闭清空结果 |
| MAN-C04 | 长会话压缩一次后 `/search` 旧轮次关键词 | 命中归档内容并提示已压缩 |
| MAN-C05 | 用 `--tools` 跑一条命令后再 `/search` 其输出关键词 | 能搜到保存的输出 |
| MAN-C06 | 当前会话按 `Ctrl+F`：输入词、Enter、Shift+Enter、`Esc`；按 `Ctrl+Shift+F` | 计数正确、Enter 下一个/Shift+Enter 上一个、高亮并滚动、`Esc` 还焦点；`Ctrl+Shift+F` 预填 `/search ` |
| MAN-C07 | 在会话里让模型调用 `search_chats`（默认 / `include_tools` / `include_side` / `limit` / 空查询） | 结果含片段；各参数行为正确；空查询报错 |
| MAN-C08 | 让产物 HTML 调 `window.yy.send("hi")`；多次改动看卡片版本按钮；同回合合并；外部改文件 | 消息回到聊天；版本按钮 `v1`/`v2`… 出现且标记当前版本；同回合卡片合并；文件变更后重载；旧版本相对路径可解析 |
| MAN-C09 | 启动一个长命令任务并停止；让任务起本地服务；看面板「任务」页签 | 停止后整棵进程树结束；本地服务自动开浏览器；「任务」页签列出全部任务 |
| MAN-C10 | 设置 › 模型 › 工具打开 `library` 组；`library_add` 抓真实 URL 与导入工作区文件；`library_search`/`library_open`/`library_index`；ask 模式下看审批框；抓一个 GBK 页面 | 条目入库到 `.yy/library/`；搜索命中与引用带行号；索引重建成功；`library_add` 弹审批且无记住框；GBK 正文正确；空目录不创建 `.yy/library` |
| MAN-C11 | 侧栏底部打开定时任务页：新建、编辑、启用开关、立即运行、删除、看运行记录与跳过原因；`/schedule` 命令 | 卡片与筛选计数正确；表单校验生效；立即运行产出记录；重启后任务保留；与 `/schedule` 互通 |
| MAN-C12 | 打开资料库页看左侧导航「最近」「我的资料」 | 图标与文字靠左对齐（非居中），选中态整行高亮仍正常 |
| MAN-C13 | 产物区对 `.ps1`/`.bat`/`.cmd` 卡片右键选「在终端中执行」 | 在脚本目录开终端标签并切到终端页签 |
| MAN-C14 | 回复中的文件链接悬浮、右键；网页链接右键 | 悬浮显示完整路径；右键有 打开/打开文件夹/另存为…/分享给好友/添加到对话；网页链接有 在浏览器中打开/复制链接 |

### D. 搜索与提示词（2026-12-23）

| 编号 | 步骤 | 预期 |
|---|---|---|
| MAN-D01 | 输入 `/plan 重构资料库索引` | 输出含假设、歧义、取舍与每步验证 |
| MAN-D02 | 输入 `/init` 并查看生成的 `AGENTS.md` 模板 | 含四条工作规则（先读后改、小步验证、不越界、如实汇报） |
| MAN-D03 | 对比开启 `search_chats` 前后的工具面 | 默认面仍 15 工具；`search_chats` 可记住且不需审批 |

### E. Windows shell 规则（2026-12-24）

| 编号 | 步骤 | 预期 |
|---|---|---|
| MAN-E01 | 在装有 pwsh 7 或 Windows PowerShell 5.1 的机器开新会话；查看系统提示（或日志/调试） | 末尾出现 `PowerShell rules (Windows PowerShell 5.1 / pwsh 7):`；`bash` 会话不出现 |
| MAN-E02 | 核对片段六条内容 | 含 `;`/`if ($?)`（5.1 无 `&&`/`||`）、`curl.exe` 等原生调用与 `-UseBasicParsing`、用 `write_file`/`edit_file` 改文件、`-LiteralPath`、`$LASTEXITCODE`、`$ErrorActionPreference` 5.1 差异 |
| MAN-E03 | 让模型在 PowerShell 会话执行 `curl.exe -sI https://example.com` 与一条含 `Get-ChildItem` 的命令 | 模型遵守规则（不写 `&&`、不依赖别名、检查 `$LASTEXITCODE`）；无语法错误 |
| MAN-E04 | 运行 `go test ./internal/app -run 'TestShellNotePowerShell|TestInstructionsSwitch|TestGoldenPromptVersionIgnoresShellNote' -count=1` | 全绿；golden 指纹仍 `a29be4830b591795` |

### F. 历史遗留人工验收

| 编号 | 步骤 | 预期 |
|---|---|---|
| MAN-F01 | 按 `2026-12-24-handover.md` §3.1 第 0 条「既有未补项」逐条：v0.2.1 红线新拼写、`.NET` 越界写、含凭据 `fetch_url`、`/undo` 回收目录、坏 transcript 提示、设置「工具」卡片与外观「玻璃模糊」、设置搜索与待办条、审批弹窗三档文案、默认面与旧配置迁移、`v0.2.0 → v0.2.1` 自更新/回滚/拒绝篡改、Release 资产与增量包/签名清单 | 每条 PASS/FAIL 或标注过时；FAIL 开任务 |
| MAN-F02 | v0.1.4 人工项与真机 GUI 六场景 | 同上（过时项写明原因） |

## §7 线上 CI 核对详细测试用例（CI）

前置：`github/main` 已推送最新提交；有仓库 Actions 读取权限（网页或 `gh run list`）。

| 编号 | 触发 | 步骤 | 预期 |
|---|---|---|---|
| CI-01 | `push` 到 `main` | 打开 Actions 的该次 `CI` 运行 | 出现 10 个作业：Test (windows-amd64)、Mobile module、Test (linux-amd64)、Gates、Race detector、Visual baselines (advisory)、Static analysis (advisory)、Build、Cross-build、PR evidence（PR evidence 在 push 上不运行，属正常） |
| CI-02 | CI-01 | 展开 `Test (windows-amd64)` 日志与制品 | 全绿；`Coverage ratchet` 步骤输出 `coverage ratchet ok (N packages)`；制品 `coverage-profile` 可下载；总耗时 < 45 min |
| CI-03 | CI-01 | 看 `Mobile module` 日志 | `go test ./...` 与 `go build ./...` 在 `mobile/` 下通过 |
| CI-04 | CI-01 | 看 `Test (linux-amd64)` 日志 | 18 个包全部 ok（policy/prompt/transcript/approval/tools/toolsurface/sandbox/ossandbox/platform/compact/session/audit/models/guard/library/charset/webclient/eval） |
| CI-05 | CI-01 | 看 `Gates` 日志 | `Contract packages`（archtest/eval/approval/toolsurface）与 `App security invariants`（TestDefaultSurfaceBudget / TestToolSurfaceMatrix / TestSecurityCommitments）通过 |
| CI-06 | CI-01 | 看 `Race detector` 日志 | 日志显示定位到 gcc；`./internal/... ./cmd/...` 通过；若失败则有 `race-log` 制品 |
| CI-07 | 开一个 PR 或手动 `workflow_dispatch` | 看 `Visual baselines (windows-amd64, advisory)` | 仅 PR/手动触发；红不阻塞合并；失败时 `golden-got` 制品含 `*.got.png` 供比对 |
| CI-08 | CI-01 | 看 `Static analysis (advisory)` 日志 | staticcheck@v0.6.1 与 govulncheck@v1.1.4 有输出；`continue-on-error` 不影响整体；记录告警数量与是否可修 |
| CI-09 | CI-01 | 看 `Build` 日志 | `build.cmd` 通过；`./yy.exe --version` 输出 `yy 0.2.2` |
| CI-10 | CI-01 | 看 `Cross-build` 日志 | `GOOS=linux GOARCH=amd64 go build ./...` 与 `GOOS=darwin GOARCH=arm64 go build ./...` 均通过 |
| CI-11 | 提一个测试 PR（或用真实 PR） | 看 `PR evidence (pull_request)` | 仅 PR 触发；自测 `python3 scripts/auto-pr/test_check_pr.py` 与 `test_scripts.py` 通过；证据检查按模板执行 |
| CI-12 | `Nightly` 手动 `workflow_dispatch` | 看 `Nightly` 三个作业 | Race detector (linux-amd64)、Fuzz seeds (short)（FuzzExplain / FuzzShellSegments / FuzzDecode 各 60 s）、govulncheck 均运行；次日 03:00 UTC 定时运行一次并核对 |
| CI-13 | 推 `v0.2.2` 标签 | 看 `Release` 运行 | `draft-release` → `build` → `publish` 顺序完成（与 REL-05..REL-07 对应） |
| CI-14 | 手动 `workflow_dispatch` | 看 `Framework compatibility` | 通过或记录失败原因 |
| CI-15 | CI-01 后 | 仓库 Settings › Branches 看保护规则 | 必需检查仍为 `Test (windows-amd64)` 与 `Gates (windows-amd64)`；新作业未被误设为必需 |

## §8 建议顺序

1. **第 1 周（发布）**：R1 核对 → R2 线上 CI 首跑 → R3/R4 真机走查 → 打标签发布 → R5 回填。走查发现的产品缺陷优先于 P1。
2. **第 2 周（工程债）**：E2 → E3 → E1 → E4；E6 在 VM 空闲时做。
3. **第 3–6 周（产品）**：F2 资料库 → F3 评测校准 → F1 远程真机 → F5 侧栏 v2 → F6 UI 借鉴 → F4 多 Agent → F7 杂项。
4. **长期**：E5 拆包 Phase 4/5、E7 macOS 决策、E6 未验证项。

完成一项：`2026-12-24-handover-log.md` 追加 → 本文件对应行改「完成（日期，提交）」→ `2026-12-24-handover.md` §3 同步 → 过 G1–G9。
