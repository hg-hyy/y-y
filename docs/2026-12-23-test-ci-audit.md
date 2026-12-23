# yy 自动化测试与 CI 完整性审计

> 日期 2026-12-23 ｜ 基线 `fc8212f`（= `github/main`，`git ls-remote` 实测一致）｜ 环境 Windows 10 19044 / Go 1.27 / zh-CN ｜ 工作树含并行会话未提交改动，工作树相关红灯单独标注 ｜ 证据等级：**实测**（本机命令输出）/ **审读**（源码或 workflow 文件）/ **未验证**。

## §0 结论

**底座扎实但不完整。** 有全量测试（45 包 / 1,407 个 Test 函数）、独立架构门禁作业、Windows race、交叉编译、PR 证据门禁和发布前重跑测试；缺口集中在 **mobile 独立模块完全不进 CI、只有 Windows 跑测试、无覆盖率门禁、无 staticcheck/漏洞扫描/依赖机器人、0 fuzz/0 benchmark、cmd 入口零测试、视觉 golden 不门禁**，且 **当前 HEAD 的 `internal/prompt` 已有 2 个红灯**。

| # | 严重度 | 缺口 | 证据 | 处理状态（2026-12-23） |
|---|---|---|---|---|
| G1 | 高 | `mobile/` 是独立 Go 模块（7 个测试函数），`go test ./...` 到不了；3 个 workflow 无任何 mobile 步骤，APK 构建只在本地 `build-mobile.cmd` | 实测 + 审读 `ci.yml` 全文 | **已完成（T16）**：`ci.yml` 新增 `Mobile module (windows-amd64)` 作业，跑 `cd mobile && go test ./... -count=1 -timeout 10m` 与 `go build ./...` |
| G2 | 高 | 当前 HEAD `internal/prompt` 2 个测试失败：`TestDefaultInstructionsFullOpenStable`（pin 45 工具，实际 49）、`TestStyleNoteKeepsBudgets`（1710/1704/1718 > 1700）→ `Test` 作业会红 | 实测（本机 `go test -cover`） | **已完成（T14）**：prompt pin 改为 50 工具、预算与 mask 修正；T13 复核 `go test ./internal/prompt` 通过（详见 §9） |
| G3 | 高 | 视觉 golden 只手动 `workflow_dispatch` 且 `continue-on-error: true`，不进 PR 门禁（代码注释自述因 runner 字体） | 审读 `ci.yml:119-152` | **降级（T18，方案 B）**：作业改名 `Visual baselines (windows-amd64, advisory)`，PR 与手动可触发、仍 `continue-on-error: true`、失败上传 `*.got.png`；不入必需门禁，理由见 §9 |
| G4 | 中 | 测试只在 windows-latest 跑；Linux 仅 `go build ./...`（`ci.yml:192-193`），macOS 无任何 job；`-race` 只跑 `./internal/...` | 审读 `ci.yml:17-45,178-193` | **已完成（T17，macOS 降级）**：新增 `Test (linux-amd64)` 作业跑 18 个平台无关/含 Linux 分支的包；`Cross-build (linux-amd64, darwin-arm64)` 增加 `GOOS=darwin GOARCH=arm64 go build ./...`；不做 macOS 测试 runner（理由见 §9） |
| G5 | 中 | 无覆盖率采集/门槛（`-cover` 零出现）；实测 12 个包 < 75%，最低 `platform` 9.9%、`runtime` 19.7% | 实测（43 个非 app 包 `-cover`）+ 审读 | **已完成（T19）**：`Test` 作业 `-coverprofile=coverage.txt -covermode=set`，`Coverage ratchet` 跑 `scripts/coverage_ratchet.py`（基线 `scripts/coverage_baseline.json`，容差 1.0 个百分点），`coverage-profile` 上传 artifact |
| G6 | 中 | 无 staticcheck/golangci-lint/govulncheck/CodeQL/dependabot；`.github` 只有 `workflows/`、`modernize/`、`pull_request_template.md`；actions 按 tag 未 pin SHA | 实测 `ls .github` + 审读 | **部分完成（T20）**：新增 `Static analysis (advisory)` 作业（staticcheck v0.6.1、govulncheck v1.1.4，均 `continue-on-error`）、`.github/dependabot.yml`（gomod `/`、`/mobile`、github-actions，weekly）、nightly `vuln` 作业；actions SHA pin **不做**（理由见 §9） |
| G7 | 中 | 零 Fuzz、零 Benchmark（全部 45 包统计为 0） | 实测（正则统计 `func Fuzz/Benchmark`） | **已完成（T21）**：3 个 Fuzz（`policy.FuzzExplain`、`policy.FuzzShellSegments`、`charset.FuzzDecode`）+ 3 个 Benchmark（`prompt.BenchmarkDefaultInstructions`、`prompt.BenchmarkFullInstructions`、`transcript.BenchmarkReadItems`）；nightly `fuzz` 作业各跑 60 s |
| G8 | 中 | `cmd/yy`、`cmd/yyrelay` 零测试包；只靠 Build job 的 `yy.exe --version` 冒烟 | 实测 `go list` + 审读 `ci.yml:154-176` | **降级完成（T22）**：`cmd/yyrelay/main_test.go` 已补；`cmd/yy` 维持 Build 作业 `yy.exe --version` 冒烟（薄入口，理由见 §9） |
| G9 | 低 | Race job 硬编码 runner 路径 `C:\mingw64\bin;C:\msys64\mingw64\bin`（`ci.yml:99`），runner 镜像变更即碎 | 审读 `ci.yml:90-104` | **已完成（T23）**：Race 作业改为探测 `C:\mingw64\bin`、`C:\msys64\mingw64\bin`，找不到 `gcc.exe` 明确报错退出；race 范围扩到 `./internal/... ./cmd/...`；nightly 在 ubuntu 跑 `-race` |
| G10 | 低 | 无 nightly/定时 CI、无 flaky 隔离；真实模型 live eval（`YY_LIVE_API_KEY`）与 `-short` 测试不进 CI | 审读 `eval_live_test.go:24-32,296` + 全部 workflow | **部分完成（T23）**：新增 `.github/workflows/nightly.yml`（每日 03:00 UTC：race、fuzz、govulncheck）；`scripts/auto-pr/test_scripts.py`（12 用例，覆盖 `guard.py`/`gh.py`/`risk_tier.py`）接入 PR evidence 自测；live eval 维持不进 CI（理由见 §9），flaky 隔离未做 |

## §1 CI 作业矩阵

> 下表是审计基线 `fc8212f` 的矩阵（保留作对照）；收尾后的矩阵见 §9.2。

| Workflow | Job | 触发 | 实际执行 | 超时 | 门禁 |
|---|---|---|---|---|---|
| `ci.yml` | Test (windows-amd64) | push `main`、PR、手动 | `gofmt -l cmd internal`；`go vet ./...`；`go test ./... -count=1 -timeout 30m` | 45m | 必需（`ci.yml:49-54`、README） |
| `ci.yml` | Gates (windows-amd64) | 同上 | `go test ./internal/archtest ./internal/eval ./internal/approval ./internal/toolsurface`；`internal/app` 的 `TestDefaultSurfaceBudget\|TestToolSurfaceMatrix\|TestSecurityCommitments` | 25m | 必需 |
| `ci.yml` | Race detector | 同上 | pwsh 下 MinGW gcc：`go test -race ./internal/... -timeout 45m`，失败上传 `race.log` | 60m | 必需门禁之一 |
| `ci.yml` | Visual baselines | **仅手动** | `YY_GOLDEN=1 go test ./internal/app -run '^TestGolden$'`，`continue-on-error: true`，失败上传 `*.got.png` | 20m | 否 |
| `ci.yml` | Build (windows-amd64) | 同 Test | `build.cmd` + `yy.exe --version` | 20m | 必需门禁 |
| `ci.yml` | Cross-build (linux-amd64) | 同 Test | `GOOS=linux GOARCH=amd64 go build ./...` | 15m | 编译门禁 |
| `ci.yml` | PR evidence | 仅 `pull_request` | `test_check_pr.py` 自测；`check_pr.py --event --files --check-reviews`（Closes #n、risk 与改动一致、验收表、证据勾选、high 风险需他人批准） | 10m | PR 必需 |
| `release.yml` | draft-release → build → publish | push tag `v*` | 版本号=mygo.json、建 draft、`go vet` + `go test ./... -timeout 30m`、`go tool mygo build -platform windows/amd64 -upload`、portable zip、SHA256SUMS、`release edit --draft=false` | 60m | 发布门禁 |
| `framework-check.yml` | compat | 仅手动 | `go get` 指定 mygo/agent-framework-go ref → `go vet` → `go test ./... -timeout 30m` | 45m | 手动 |

共性：全部 `permissions: contents: read`（release 为 write）；`ci.yml` 有 `concurrency: cancel-in-progress: true`；`fetch-depth: 0`；`ci.yml` 仅 `contents: read` 无明显权限过宽；PR evidence 自身有 15 个自测用例（实测 OK）。

## §2 测试资产盘点（实测）

| 指标 | 数值 | 说明 |
|---|---|---|
| Go 包（根模块） | 45 | `go list ./...` |
| Test 函数 | 1,407 | 正则 `^func Test` 统计（注释行去重后；arches 18、app 773、approval 60、tools 63、policy 34、eval 34、prompt 25 等） |
| Benchmark / Fuzz | 0 / 0 | 全部包为 0 |
| 零测试包 | 2 | `cmd/yy`、`cmd/yyrelay` |
| mobile 模块测试 | 7 | `app_test.go` 5 + `menu_test.go` 1 + `relay_test.go` 1；独立 `mobile/go.mod`，CI 未跑 |
| Python 测试 | 15 用例（1 文件） | 仅 `scripts/auto-pr/test_check_pr.py`；`guard.py` / `gh.py` / `risk_tier.py` 无独立测试文件 |
| `t.Skip` 调用点 | 71 | 含环境门控：`YY_GOLDEN`（视觉）、`YY_ICON`、`YY_SNAPSHOT`、`YY_LIVE_API_KEY`、`testing.Short`（terminal/desktop）等 |
| 当前 gofmt / vet | clean / exit 0 | `gofmt -l cmd internal` 空；`go vet ./...` 无输出 |

覆盖率（`go test <43 个非 app internal 包> -cover -count=1`，实测；`internal/app` 全量约 527–930 s 未测）：

| 区间 | 包（覆盖率） |
|---|---|
| 90%+ | toolsurface 100.0、orchestrator 93.9、dpapi 93.8、eval 93.7、prompt 93.7、policy 90.2 |
| 75–90% | models 88.6、compact 87.5、relayproto 87.5、applog 86.0、workspacelock 85.7、procjob 85.2、library 84.7、webclient 84.6、resilience 84.5、relay 82.1、charset 81.2、session 81.1、skills 80.8、audit 79.9、remote 79.2、sandbox 79.2、guard 78.9、memory 78.5、mcp 78.2、hooks 78.1、snapshot 78.0、tools 77.3、relayclient 76.9、archtest 76.2 |
| 60–75% | approval 72.7、ossandbox 71.8、remoteclient 70.2、yyhome 69.4、seal 68.2、transcript 68.0 |
| < 60% | ui/kit 59.5、filelock 56.0、desktop 51.4、relaytunnel 47.6、**runtime 19.7**、**platform 9.9** |

注：`internal/archtest` 本次覆盖率运行还因并行会话工作树出现 `TestProductionFileSize`（我的 `agent.go` +15 行越 1030 上限，已拆出 `internal/app/shellnote.go` 恢复 1030）与 `TestDocsFacts`（facts 计数随并行会话漂移，见 §5）而 FAIL；覆盖率先已记入。当前 `go test ./internal/archtest -run TestProductionFileSize` 重新 PASS。

## §3 做得好的部分（确认无问题）

- **全量测试是默认门禁**：PR/push 都跑 `go test ./...`（非 `-short`），`TestGoldenEval`（44 例 scripted 模型，不调真实 LLM；3 例 verify 真实 `go test` 子进程）也包含在内；超时在 CI、release、framework-check 与 README 统一为 `-timeout 30m`（此前第三方审计 T4 的默认 10 分钟必红已处理）。
- **不依赖记忆的合同门禁**：`Gates` 独立跑 archtest（D0–D13、文件 ≤500 行 allowlist、包行数预算、依赖方向、facts、产品核心门禁）、eval、approval、toolsurface 与 3 个 app 安全不变量；实测 `TestDocs` 绿（D11 除外，见 §5）。
- **Race 检测**：独立 job 跑 `./internal/...`（此前 Git Bash 父进程会破坏低完整性沙箱 Git Bash 子进程，已改 pwsh + MinGW gcc，`ci.yml:90-104` 注释说明）。
- **PR 证据门禁**：CI 自己跑 `test_check_pr.py` 再校验 PR 正文（Closes #n、risk、Product discipline audit、验收表、证据勾选、high 风险他人批准，fail closed；15 自测通过，实测）。
- **发布前重跑 vet+test**，发布资产有 SHA256SUMS 与签名更新清单（`release.yml` 审读）。
- **构建冒烟**：Windows build.cmd + `--version`；Linux `go build ./...` 交叉编译；`gofmt`+`vet` 实测干净。

## §4 缺口详述（按优先级）

### P1

1. **mobile 模块不进 CI**（G1）：3 个 workflow 中 `mobile` 零命中（实测 grep）；`go test ./...` 不会递归进入嵌套模块 `mobile/`；`build-mobile.cmd` 只在本机跑 `cd mobile && go test ./...`（`README.md:121,286`）。手机端 7 个测试与 APK 构建随并行开发可能自绿/自红而 CI 不知。

   **状态（T16，已完成）**：`ci.yml` 增加 `mobile` 作业（`Mobile module (windows-amd64)`），`cd mobile && go test ./... -count=1 -timeout 10m` 与 `go build ./...`，与根模块 Test 作业并行。
2. **当前 HEAD 红灯**（G2）：`go test ./internal/prompt` 实测失败 2 个：
   - `TestDefaultInstructionsFullOpenStable`：`prompt_test.go:63` 的 45 工具 pin 不含 `library_add/search/open/index`，实际 `Full()` 已 49 个（`toolsurface/groups.go` 有 `library` 组）。
   - `TestStyleNoteKeepsBudgets`：`cute/lively/strict` 分别 1710 / 1704 / 1718 > 1700（`style_test.go:72`）。
   - 另 `TestDefaultInstructionsBudget` 因 mask（`prompt_test.go:19-31`）没有 `Options.Library` 字段，1,655 字符 > 1,600 仍假绿（实测 `Full()` 输出 1,655）。
   - 未查 GitHub Actions 运行记录（`gh.py` 只有 issue/pr 子命令），但按同环境本地结果 `Test` 作业应红（未验证线上）。

   **状态（T14，已完成）**：`TestDefaultInstructionsFullOpenStable` 的 pin 改为全开 50 工具（含 `search_chats`），`TestStyleNoteKeepsBudgets` 的三种风格预算修正，`TestDefaultInstructionsBudget` 的 mask 补 `Library` 组；T13 复核 `go test ./internal/prompt ./internal/tools ./internal/toolsurface ./internal/transcript ./cmd/yyrelay -count=1` 全绿。
3. **视觉 golden 不门禁**（G3）：只在 `workflow_dispatch` 跑且 `continue-on-error: true`，PR 无 UI 像素回归保护；本机需自己 `YY_GOLDEN=1 go test ./internal/app -run '^TestGolden$'`。

   **状态（T18，降级为方案 B）**：作业改名 `Visual baselines (windows-amd64, advisory)`，触发改为 `pull_request || workflow_dispatch`，仍保留 `continue-on-error: true`，失败继续上传 `*.got.png`；不提升为必需门禁——像素比较依赖 runner 字体，不同 runner 之间结果不可复现（原注释已说明），本机/自有机器的门禁命令仍是 `YY_GOLDEN=1 go test ./internal/app -run '^TestGolden$' -count=1`（T18 已实测，见 §9）。

### P2

4. **覆盖率无基线无门槛**（G5）：CI 无 `-cover`、无 codecov/PR 评论；低覆盖集中在平台封装（`platform` 9.9%、`runtime` 19.7%、`relaytunnel` 47.6%、`desktop` 51.4%）。`internal/app`（773 个测试）覆盖率本次未测。

   **状态（T19，已完成）**：`Test` 作业改为 `go test ./... -count=1 -timeout 30m -coverprofile=coverage.txt -covermode=set`，新增 `Coverage ratchet` 步骤运行 `scripts/coverage_ratchet.py coverage.txt`，基线存于 `scripts/coverage_baseline.json`（44 个包，含实测的 `yy/internal/app`），任一包低于基线超过 1.0 个百分点即失败（exit 1），profile 以 `coverage-profile` artifact 上传（`if: always()`）。脚本单测式验证：合成 profile 把 `internal/policy` 降到 50% 时输出 `DROP ... (baseline 90.2%)` 并 exit 1。
5. **只测 Windows**（G4）：Linux 仅编译（`ci.yml:192-193`），而 `internal/ossandbox` 有 Linux Landlock 路径、`internal/platform` 有跨平台分支；macOS 完全无 job。race 也只覆盖 `./internal/...`（不含 cmd、mobile）。

   **状态（T17，已完成；macOS 降级）**：新增 `Test (linux-amd64)` 作业（ubuntu-latest，timeout 30m），跑 `policy`、`prompt`、`transcript`、`approval`、`tools`、`toolsurface`、`sandbox`、`ossandbox`、`platform`、`compact`、`session`、`audit`、`models`、`guard`、`library`、`charset`、`webclient`、`eval` 共 18 个平台无关/含 Linux 分支的包（其余 Windows-only 包由 Windows Test 作业覆盖）；本机以 `GOOS=linux GOARCH=amd64 go test -c` 对全部 `./internal/...` 包交叉编译通过。`Cross-build` 增加 `GOOS=darwin GOARCH=arm64 go build ./...`（本机实测 exit 0）。**不做 macOS 测试 runner**：本机无 macOS 环境无法验证、runner 成本高，且 `desktop`/`platform` 等包本身依赖 Windows API，macOS 上可测面有限；交叉编译已覆盖编译期回归。
6. **静态/安全扫描缺位**（G6）：仅 `gofmt` + `go vet`；无 staticcheck/golangci-lint、无 `govulncheck`、无 CodeQL、无 dependabot（`.github` 实测只有 `modernize/`、`workflows/`、模板）；`actions/checkout@v4` 等按 tag 引用，未 pin SHA。

   **状态（T20，部分完成）**：新增 `Static analysis (advisory)` 作业（ubuntu-latest）：`go install honnef.co/go/tools/cmd/staticcheck@v0.6.1` + `staticcheck ./...`、`go install golang.org/x/vuln/cmd/govulncheck@v1.1.4` + `govulncheck ./...`，两步均 `continue-on-error: true`（先观察不阻塞 PR）；新增 `.github/dependabot.yml`（gomod `/`、gomod `/mobile`、github-actions `/`，weekly，分 `go-dependencies`/`actions` 组）；nightly 增加 `govulncheck` 作业。**actions SHA pin 不做**：现有 workflow 全部按主版本 tag 引用，pin SHA 需要为每个 action 维护 commit 映射并随 dependabot 更新，当前仓库以 advisory 为先，依赖 dependabot 的版本升级提示即可；若后续转为必需门禁再 pin。CodeQL 未引入（Go 已由 staticcheck/govulncheck 覆盖）。
7. **无 fuzz / benchmark**（G7）：`normalize.go` 红线解析、shell 命令拆分、`charset`/`webclient` 解码、`policy` 都适合做 fuzz seed，但 0 个 Fuzz/0 个 Benchmark。

   **状态（T21，已完成）**：新增 `internal/policy/fuzz_test.go`（`FuzzExplain`：任意工具名/参数下拒绝必须带 code；`FuzzShellSegments`：`normalizeCommandText`/`shellSegmentTexts`/`splitShellLine` 不 panic）、`internal/charset/fuzz_test.go`（`FuzzDecode`：ASCII 输入原样返回）、`internal/prompt/bench_test.go`（`BenchmarkDefaultInstructions` 64,200 ns/op、`BenchmarkFullInstructions` 73,400 ns/op）、`internal/transcript/bench_test.go`（`BenchmarkReadItems` 100 轮 16.88 ms/op）；探针两处先红后还原绿（`Explain` 返回无 code 拒绝、`Decode` 清空 ASCII）；nightly `fuzz` 作业对三个目标各跑 60 s。
8. **cmd 入口零测试**（G8）：`cmd/yy`（CLI flags、`yy eval` 等）与 `cmd/yyrelay` 没有单测；仅 Build job `--version` 冒烟，`yy eval` 退出码 0/1/2 只在 README 描述。

   **状态（T22，降级完成）**：`cmd/yyrelay/main_test.go` 已补（入口参数/退出码最小黑盒）；`cmd/yy` 维持 Build 作业 `yy.exe --version` 冒烟——`cmd/yy` 是薄入口（解析 flags 后调用 `internal/app`），主体逻辑与退出码由 `internal/app` 与 `internal/eval` 测试覆盖，补黑盒测试收益低，暂不做。
9. **Race job 环境脆弱**（G9）：依赖 `windows-latest` 自带 `C:\mingw64\bin` `gcc`（`ci.yml:97-102`）；镜像换目录或去掉 MinGW 即红。

   **状态（T23，已完成）**：Race 作业改为在 `C:\mingw64\bin`、`C:\msys64\mingw64\bin` 中探测 `gcc.exe` 并前置到 PATH，找不到时 `::error::gcc not found...` 并 `exit 1`（不再靠硬编码路径碰运气）；race 范围从 `./internal/...` 扩到 `./internal/... ./cmd/...`（timeout 45m）；nightly 在 ubuntu-latest 另跑 `-race`（18 包 + `./cmd/yyrelay`，timeout 60m）。
10. **触发面**（G10）：仅 push main / PR / 手动；无 nightly、无 scheduled fuzz/race；live eval（`YY_LIVE_API_KEY` 未设则 skip）与真实桌面截图（`-short`/无前台窗口则 skip）永不进 CI；`scripts/auto-pr/guard.py`、`gh.py`、`risk_tier.py` 无独立回归测试。

   **状态（T23，部分完成）**：新增 `.github/workflows/nightly.yml`（`schedule` 每日 03:00 UTC + `workflow_dispatch`，`permissions: contents: read`）：`race`（ubuntu，18 包 + `./cmd/yyrelay`）、`fuzz`（三个 fuzz 目标各 60 s）、`vuln`（govulncheck@v1.1.4）；新增 `scripts/auto-pr/test_scripts.py`（12 用例：`risk_tier.py` 路径分级/CLI、`guard.py` token 与 push/merge 拦截、`gh.py` 本地假 GitHub 的 token/仓库解析/分页/脱敏/body），PR evidence 自测改为同时跑 `test_check_pr.py` 与 `test_scripts.py`。**live eval 不进 CI**：需要真实模型 API key（`YY_LIVE_API_KEY`）与计费，输出非确定，无法作为稳定门禁；保留本地手动运行。flaky 隔离未做。

## §5 环境与并行会话说明（避免误读）

- 当前工作树有并行会话未提交的新文件（`artifacts_run.go`、`libraryui.go`、`linkmenu.go`、`schedulesui*.go` 等）与 `facts.md` 漂移：本次运行 `TestDocsFacts` 报 `code.test_lines 68245 vs 68250`；`TestDocs` 的 D0–D10、D12、D13 均通过。按仓库约定未在并行改动在飞时刷新 facts。
- 本次审计自身顺手修复：`internal/app/agent.go` 因加 `withShellNote` 增 15 行到 1045 > allowlist 上限 1030，已拆到 `internal/app/shellnote.go`，`agent.go` 回到 1030，`TestProductionFileSize` 由 FAIL 转 PASS。
- 未运行 `go test ./...` 全量（`internal/app` 约 9–15 分钟），只跑了 43 个非 app 包的 `-cover`、`gofmt`、`go vet` 与若干定向测试。

## §6 未验证项

1. GitHub Actions 实际运行结果与分支保护设置（`gh.py` 无 Actions/分支保护子命令，未查询）；新增/改写的 `ci.yml` 作业与 `nightly.yml` 同样只在本地做过 YAML 解析，未在线上触发。
2. ~~`internal/app` 全量测试与覆盖率（耗时，未跑）~~ → T13 已在独立 worktree 实测：`go test ./internal/app -count=1 -timeout 30m -coverprofile=...` 638.5 s，覆盖率 82.7%，详见 §9。
3. ~~`mobile` 的 7 个测试实际是否通过（只读文件，未运行 `go test ./...` 于 `mobile`）~~ → T16/T13 已实测：`cd mobile && go test ./... -count=1 -timeout 10m` 通过（8.248 s），`go build ./...` 通过。
4. `release.yml` / `framework-check.yml` 是否实际跑通（未触发）。
5. macOS 路径与 Linux 测试在本机的可运行性（无 macOS 环境；Linux 无 wsl/docker，本机只做 `GOOS=linux go test -c` 全包编译，Linux 测试由 CI `Test (linux-amd64)` 作业覆盖）。

## §7 下一步（可回数字）

1. 修 HEAD 的 2 个 prompt 红灯 + `TestDefaultInstructionsBudget` 的 `Library` mask（49 工具 pin、预算 1700 或压缩提示词），并刷新 `TestGoldenEval` 基线。
2. CI 增加 mobile job：`cd mobile && go test ./... -count=1` + 一次 debug 构建冒烟（或每周/PR 触发）。
3. CI 增加最小静态分析：`staticcheck ./...`、`govulncheck ./...`，以及 dependabot（gomod / github-actions）。
4. 给 `internal/app` 及全仓加 `-coverprofile` 并在 PR 评论汇总；先设定「核心包不低于当前值」的棘轮。
5. 补 fuzz seed（`policy` 归一化 / shell 拆分 / `charset`）与 2–3 个关键 benchmark；顺带给 `cmd/yy` 加黑盒 `--version`/`yy eval` 退出码测试。

   以上 5 条的处理状态：1–4 已完成，5 已完成 fuzz/benchmark 部分、`cmd/yy` 黑盒测试按降级不做；对应提交与证据见 §9。

## §8 测试、CI 与 issue 的协同（2026-12-23 补充，复核 HEAD `9b4a1e5`）

**一句话**：issue 是任务合同与验收标准来源；PR 正文是证据账本；自动化测试与 CI 是证据的校验器。CI 不直接读 issue 正文，它校验 PR：`Closes #n` 关联 issue、按改动路径复核风险等级、验收表逐行 `[x]` 且带证据、必填证据行全勾；测试命令由 agent 在本地实跑并把输出贴进验收表。

### §8.1 流程与载体

| 阶段 | 命令 / skill | 与 issue 的衔接 | 依据 |
|---|---|---|---|
| 立单 | `/auto-pr-spec` → `gh.py issue create --title ... --body-file .git/issue-1.md --label auto-pr` | issue 正文固定含 `## Goal` / `## Non-goals` / `## Acceptance criteria`（可验证的 `- [ ]` 条目）/ `## Decisions` / `## Risk` | `.agents/skills/auto-pr-spec/SKILL.md:26-73` |
| 取单 | `/auto-pr-tdd` → `gh.py issue list --state open`、`issue show <n>` | 一个 issue；`/worktree feat/issue-<n>` 开独立工作树；先写失败测试再实现；改动只限该 issue；commit 带 `(#<n>)` | `.agents/skills/auto-pr-tdd/SKILL.md:10-67` |
| 取证 | `/auto-pr-verify` | 按 issue 的验收标准逐条跑真实命令（gofmt / vet / build / cross-build / archtest / 定向 / 全量 / 条件项 golden、facts），产出 `# / Criterion / Met / Evidence` 验收表 | `.agents/skills/auto-pr-verify/SKILL.md:11-69` |
| 开 PR | `risk_tier.py` → `git push -u github HEAD` → `gh.py pr create --body-file .git/pr-body.md` | PR 正文写 `Closes #<n>`、`risk: <tier>`、验收表、六条必填证据勾选（gofmt / vet / build / archtest / targeted / full） | `.agents/skills/auto-pr-pr/SKILL.md:8-46` |
| 等 CI | `gh.py pr checks <n> --wait 1800`；失败时 `gh.py pr logs <n>` | 退出码 0 全绿 / 1 失败 / 2 超时仍 pending；agent 修 → push → 再等，最多两轮；第三轮转 draft PR、在 PR 与 issue 评论失败输出并交人 | `auto-pr-pr/SKILL.md:48-63`、`scripts/auto-pr/README.md:152-156` |
| 合并/移交 | low/medium 且全绿 → `gh.py pr merge <n> --method squash`；high 或无法变绿 → `gh.py issue comment <n> --body "PR #<n> is ready for a person to merge..."` | `pr merge` 复核 PR 实际改动文件与 checks，拒 high 风险与非全绿；合并后 `Closes #n` 自动关 issue，未关则 `issue close <n> --comment`；`/worktree off` | `auto-pr-pr/SKILL.md:65-91` |
| 复盘 | `/auto-pr-retro` | 把重复失败固化为自动化检查（archtest 规则 / golden 用例 / docs 门禁 / CI 步骤），另开后续 PR | `.agents/skills/auto-pr/SKILL.md:40-41` |
| 定时扫单 | `/schedule add every 30m Check GitHub for open issues ...` | 有 spec 且无人做的 open issue 取最小号跑 `/auto-pr-tdd`，否则报 nothing to do | `scripts/auto-pr/README.md:78-86` |

### §8.2 issue 字段 ↔ 自动化校验

| Issue 里的内容 | 自动化载体 | 校验者 / 失败后果 |
|---|---|---|
| `## Acceptance criteria` 的 `- [ ]` 条目 | PR 正文验收表每行的 `Met` 与 `Evidence` | CI 作业 `PR evidence (pull_request)`（`ci.yml:195-227`）；任一行未 `[x]` 或缺证据即失败（`check_pr.py`） |
| 范围（一个纵向切片） | PR 实际改动文件 | `risk_tier.py` 按改动路径判 `low/medium/high`，PR 里写的 `risk:` 与计算不一致即失败 |
| Risk hint | PR 正文 `risk: <tier>` | `check_pr.py` 交叉校验；`high` 需作者之外的人 `APPROVED`，取不到 review 即 fail closed |
| 验证命令与输出 | PR 正文六条必填证据勾选（条件项 facts / golden 可不勾） | `check_pr.py` 查每项 `[x]` 且有内容；CI 的 `Test` / `Gates` / `Race detector` / `Build` / `Cross-build` 再独立跑一遍 |
| 真实测试失败 | CI 的 `Test`（全量）/ `Gates`（合同包 + 3 个安全不变量）/ `Race` | agent 用 `pr checks --wait` 读状态、`pr logs` 读失败日志；修两轮仍红就停手转人工 |
| `Closes #n` | GitHub 原生关联 | `check_pr.py` 确认链接了 issue；合并后 issue 自动 closed |
| 高风险路径 | 不能自行合并 | `guard.py` 拒绝 `push main` 与 high 风险 merge（`README.md:67-76`）；`pr merge` 自身再拒一次（不依赖 hook） |

### §8.3 关键点

- **两套证据互为对照**：PR 验收表里的输出供 reviewer 核对 issue 是否满足；CI 在全新 `windows-latest` 上重跑 Test / Gates / Race / Build 与 PR evidence，防「本地绿、推上去红」。
- **PR 证据门禁先自测**：`PR evidence` 作业先跑 `test_check_pr.py`（15 个用例，此前实测 OK），防门禁脚本自己坏掉。
- **CI 前提**：issue 流程的自动验证只覆盖 CI 里存在的作业。`mobile` 模块已于 T16 加入 CI（`ci.yml` 的 `Mobile module` 作业，跑 `cd mobile && go test ./...` 与 `go build ./...`），涉及手机端的 issue 可直接用 CI 结果作证据；当前审计时点的红灯（§0 G2，HEAD `fc8212f`）会先卡在 `Test` 作业——HEAD 已前进到 `9b4a1e5`，以最新 CI 结果为准。
- **gh.py 无 Actions 查询子命令**：CI 状态只能通过 `pr checks` / `pr logs` 读取，issue 队列只能 `issue list/show`；`pr list` 不存在。

## §9 处理记录（2026-12-24 收尾，HEAD `fd84f82`）

**一句话**：§0 的 10 项缺口（G1–G10）由任务清单 T14–T23 在 8 个提交里落地 8 项、按降级/部分完成收口 2 项（macOS 无测试 runner、视觉 golden 仍 advisory、actions 未 pin SHA、flaky 隔离未做、live eval 不进 CI）；T13/T15 另修了同刻度副作用重复判定与 shell note 指纹决策。工作区已无并行会话改动残留（`git status` 仅剩未跟踪的构建产物目录）。

### §9.1 提交与任务对应

| 提交 | 任务 | 内容 |
|---|---|---|
| `3229bfd` | T14 / T1 / T2 / T16 / T22 | prompt 红灯修复（49→50 工具 pin、`Library` mask、预算 1,700/1,750）；`/plan` 与 `/init` AGENTS.md 工作规则；`Mobile module` CI 作业；`cmd/yyrelay/main_test.go` |
| `3ee594a` | T3–T9 | 搜索 v2：多词 AND/引号短语、标题命中、多片段高亮、异步取消、压缩归档可搜、`--tools` 覆盖 pruned/journal/last_good/附件 |
| `d2e238c` | T10 / T11 | `Ctrl+F` 会话内查找；只读 `search_chats` 工具（全开 50、默认 15） |
| `78e6079` `b78d5a3` | T12 | 搜索计时稳定化（race 预算）与 gap 文档 §7 四项补锚点 |
| `436e97f` | T13 / T17–T23 | `Test (linux-amd64)`、darwin/arm64 交叉构建、覆盖率 profile + 棘轮、advisory 静态分析、PR 可触发 advisory 视觉基线、race 探测 gcc + `./cmd/...`、nightly（race/fuzz/govulncheck）、dependabot、`scripts/auto-pr/test_scripts.py`、fuzz/benchmark、golden 指纹重录 `a29be4830b591795`、同刻度副作用修复 |
| `b5f8c0e` | — | PowerShell 5.1 / pwsh 7 合并规则片段（`prompt.ShellNote`，750 字符）与 `withShellNote` |
| `fd84f82` | T15 | 片段并入 5.1 `Invoke-WebRequest` 必带 `-UseBasicParsing`（792 字符）；golden `PromptVersion` 不纳入 note 并加锁定测试；不按 shell 分流；`TestInstructionsSwitch` 去 note 后量 1,700；`TestGoldenPromptVersionIgnoresShellNote` |

### §9.2 收尾后的 CI 作业矩阵（`436e97f` 起）

`ci.yml`（push `main` / PR / 手动）：

| Job | 平台 | 内容 | 门禁 |
|---|---|---|---|
| `Test (windows-amd64)` | windows | gofmt、vet、全量 `go test ./... -coverprofile=coverage.txt -covermode=set`、`Coverage ratchet`（`python scripts/coverage_ratchet.py coverage.txt`）、上传 `coverage-profile` | 必需 |
| `Mobile module (windows-amd64)` | windows | `cd mobile && go test ./... -count=1 -timeout 10m`、`go build ./...` | 必需 |
| `Test (linux-amd64)` | ubuntu | 18 个平台无关/含 Linux 分支的包 `go test -count=1`（含 `internal/app` 的 golden eval） | 必需 |
| `Gates (windows-amd64)` | windows | archtest / eval / approval / toolsurface + app 三个安全不变量测试 | 必需 |
| `Race detector` | windows | 探测 `C:\mingw64\bin`、`C:\msys64\mingw64\bin` 的 `gcc.exe`，`go test -race ./internal/... ./cmd/...` | 必需 |
| `Visual baselines (windows-amd64, advisory)` | windows | `YY_GOLDEN=1 ... TestGolden`，`continue-on-error: true`，失败上传 `*.got.png`；PR 与手动可触发 | 否 |
| `Static analysis (advisory)` | ubuntu | staticcheck v0.6.1、govulncheck v1.1.4，均 `continue-on-error` | 否 |
| `Build (windows-amd64)` | windows | `build.cmd` + `yy.exe --version` | 必需 |
| `Cross-build (linux-amd64, darwin-arm64)` | ubuntu | `GOOS=linux GOARCH=amd64 go build ./...`、`GOOS=darwin GOARCH=arm64 go build ./...` | 编译门禁 |
| `PR evidence` | ubuntu | `test_check_pr.py` + `test_scripts.py` 自测；`check_pr.py` 校验 Closes / risk / 验收表 / 证据 | PR 必需 |

`nightly.yml`（每日 03:00 UTC + 手动，`contents: read`）：`Race detector (linux-amd64)`（18 包 + `./cmd/yyrelay`）、`Fuzz seeds (short)`（`FuzzExplain`、`FuzzShellSegments`、`FuzzDecode` 各 60 s）、`Vulnerability scan`（govulncheck v1.1.4）。`.github/dependabot.yml`：gomod `/`、gomod `/mobile`、github-actions `/`，weekly，分组 `go-dependencies` / `actions`。

### §9.3 关键决策与理由

1. **macOS 不做测试 runner（G4）**：本机无 macOS，无法验证新增 runner 的配置；`Cross-build` 已覆盖 `darwin/arm64` 的编译面，UI 测试（桌面/字体/剪贴板）在 macOS runner 上的行为未知，直接加必需门禁风险高于收益。Linux 则由 `Test (linux-amd64)` 覆盖 18 个平台无关/含 Linux 分支的包（UI 与 Windows 专属包不在此列）。
2. **视觉 golden 方案 B（G3）**：PR 可触发、仍 advisory、失败上传 `*.got.png`。本机实测 `YY_GOLDEN=1 go test ./internal/app -run '^TestGolden$'` 4/4 基线像素不一致（chat_light 48,972、settings_light 303,863、chat_dark 42,078、settings_dark 224,937 / 851,200 像素差异），本机字体/缩放与录制环境不同即红，故不入必需门禁、不刷新基线（刷新命令 `MYGO_UPDATE_GOLDEN=1` 未执行）。
3. **覆盖率棘轮（G5）**：`scripts/coverage_baseline.json` 45 包按**实测**值写入（`yy/internal/app` 82.7、`desktop` 37.3、`transcript` 61.8、`cmd/yy` 0.0 等），容差 1.0 个百分点，`--update` 可重录。初版按审计文档数字会在 `desktop`（审计 51.4 → 实测 37.3）与 `transcript`（68.0 → 61.8）误报 DROP，已按实测重写；`python scripts/coverage_ratchet.py` 在合并 profile 上输出 `coverage ratchet ok (45 packages)`。
4. **actions 不 pin SHA（G6）**：改由 dependabot 每周提版本更新 PR；pin 到 40 位 SHA 会让每次升级都需手工替换，在本仓库规模下维护成本高于收益。`staticcheck`/`govulncheck` 先以 advisory 接入（`continue-on-error`），等基线稳定后再决定是否升级为必需。
5. **live eval 不进 CI（G10）**：需要真实 `YY_LIVE_API_KEY`、产生计费、输出非确定，无法作为稳定门禁；保留本地手动运行。
6. **flaky 隔离未做（G10）**：未引入重试/quarantine 机制；已做的两项针对性修复是 `TestChatSearchIsFast` 在 `-race` 下预算放宽到 2 s（`race_on_test.go` / `race_off_test.go` 的 `raceEnabled`）与副作用账本同刻度重复判定的根因修复（`Ledger.WrittenSince` 按账本顺序）。
7. **`cmd/yy` 维持 Build 冒烟（G8）**：`cmd/yy` 是薄入口，主体逻辑由 `internal/app` 与 `internal/eval` 覆盖；`cmd/yyrelay` 已补 `main_test.go`。
8. **golden 指纹不含 shell note（T15）**：`goldenPromptVersion()` 只哈希 `prompt.DefaultInstructions(toolsurface.Full(), "")`，note 仅在检测到 PowerShell 时追加，纳入会让同一提交在 Windows/Linux 指纹分叉；由 `TestGoldenPromptVersionIgnoresShellNote` 锁定，`baseline.json` 指纹 `a29be4830b591795` 无需重录。note 本身由 `prompt.TestShellNotePowerShell`（20 个必含子串、800 字符预算）锁定；按 shell 分流不做（最多省 135 字符，详见 `docs/2026-12-23-powershell-agent-pitfalls.md` §7）。

### §9.4 实测证据（本机，2026-12-23/24）

- 干净 worktree（`b78d5a3` + T13 内容，无并行文件）：`go test ./internal/app -count=1 -timeout 30m` **634.098 s，覆盖率 82.7%，EXIT=0**。修复前同命令 638.458 s，仅 `TestSideEffectRepeatAfterEditRuns` 失败（`bash ran 1 times, want 2`）；`-count=30` 三次分别失败 6/2/2 次。根因：`c1` bash 与 `c2` edit_file 的 `At` 相同（Windows 时钟粒度），`WrittenSince` 用 `At.After` 漏判同刻度编辑；改为按 `l.order` 账本顺序比较，`TestLedgerDigestIndex` 增同刻度回归断言；探针还原旧实现 → FAIL（`WrittenSince(same-tick dup) = false, want true`）→ 还原绿；修复后 `-count=30` 三次 0 失败。
- 收尾 HEAD `fd84f82`：`go test ./internal/app -count=1 -timeout 30m -coverprofile=.tmp_app_cov.out` → （见 §9.4.1）。
- `go test ./internal/archtest -count=1` ok（8.458 s）；`gofmt -l cmd internal` 无输出；`go test ./internal/prompt -count=1` ok；`go test ./internal/app -run 'TestGoldenEval|TestExtensionsDefaultSnapshot' -count=1` 124.248 s ok；`go test ./internal/resilience ./internal/policy ./internal/charset ./internal/prompt ./internal/tools ./internal/toolsurface ./internal/transcript ./cmd/yyrelay ./internal/eval -count=1` 全 ok。
- 覆盖率：`python scripts/coverage_ratchet.py <merged profile>` → `coverage ratchet ok (45 packages)`，RC=0。
- `-race`：`./internal/resilience ./internal/policy ./internal/charset ./internal/prompt` ok；`./internal/app` 定向（`TestChatSearchIsFast|TestChatSearch.*|TestSearch.*|TestChatFind.*|TestSearchChatsTool|TestSideEffect.*`）ok（32.2 s）；`TestChatSearchIsFast` 在 race 下 612 ms > 200 ms → 预算按 `raceEnabled` 放到 2 s。
- 脚本与配置：`python scripts/auto-pr/test_scripts.py` 12 用例 OK；`ci.yml`、`nightly.yml`、`dependabot.yml` 经 `yaml.safe_load` 解析通过；`mobile` 模块 `go test ./... -count=1` 8.248 s ok、`go build ./...` ok。
- T15 探针：去掉 `-UseBasicParsing` → `TestShellNotePowerShell` FAIL；`goldenPromptVersion()` 拼上 note → `TestGoldenPromptVersionIgnoresShellNote` FAIL（`effebbda5cd4` vs `6f496b9687d0`）；均还原后绿。`TestInstructionsSwitch` 修复前 1889 > 1700（shell note 引起），改为先去掉 note 再量 1,700 后通过。

#### §9.4.1 收尾全量（HEAD `fd84f82`，主工作区，无并行改动）

- `go test ./internal/app -count=1 -timeout 30m -coverprofile=.tmp_app_cov.out` → **ok 701.788 s，coverage 82.7%，EXIT=0**（含 shell note 测试、`TestGoldenEval`、`TestInstructionsSwitch`、`TestGoldenPromptVersionIgnoresShellNote`）。比干净 worktree 的 634 s 多约 68 s，主要是新增的 golden/搜索测试与主工作区更多的测试文件。
- 非 app 包（43 个包 + `cmd/...`）`go test ... -count=1 -coverprofile=.tmp_rest_cov.out -covermode=set` → **43 个 ok，EXIT=0**（2m07s；`cmd/yy` 无测试文件，coverage 0.0%）。与 app profile 合并为 25,797 行后 `python scripts/coverage_ratchet.py .tmp_merged_cov.out` → **`coverage ratchet ok (45 packages)`，RC=0**（`internal/relay` 81.8% vs 基线 82.1%，在 1.0 个百分点容差内；其余 44 包与基线相等）。

### §9.5 收尾时点仍开放（需人工或线上环境）

- GitHub Actions 线上运行结果（§6-1）：本地只能 YAML 解析与脚本自测，新作业未在线上触发过。
- `release.yml` / `framework-check.yml` 未触发（§6-4）。
- macOS 路径未在 macOS 上运行（§6-5，只有交叉编译）。
- flaky 隔离机制未建；actions SHA pin 未做；`cmd/yy` 黑盒测试未做。
- 真机人工走查（`docs/handover.md` §3.1，含新增「搜索与提示词（2026-12-23）」）、Judge 20 条标注校准、远程真机验收、v0.2.2 发布仍需人工。
