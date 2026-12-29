# yy 回归与测试/门禁有效性全面审计（2026-12-29）

> 对象：`C:\Users\Administrator\Desktop\yy` · HEAD `5dc5cd6` + 工作树 76 项未提交改动（§222–§226 及未登记的搜索/差异面板改动）。
> 时点：2026-12-29 00:00–00:40。**审计期间 WorkBuddy/codebuddy 会话在同一工作树持续改写**（00:09–00:29 修改 60+ 文件），部分先前失败在审计中被对方修掉；下文结论均在 00:30–00:40 于当前树重新复核，状态变化见 §2。
> 环境：Windows 10 x64（8 核）、Go 1.27.5 windows/amd64、Python 3.13.11。未改生产代码；功能探针用 `go test -overlay` 映射到临时目录的 `_test.go`，不落仓库。
> 证据等级：**实测**＝本机命令/probe 原始输出；**代码审读**＝file:line；**推算**＝未运行。

## 1. 一屏结论

| # | 严重度 | 发现 | 等级 | 复核状态 |
|---|---|---|---|---|
| F1 | P1 | 后台 `/compact` 等待模型时执行 `/clear`，清空后的聊天被写回旧历史（探针实测复活 4 条消息），因为 `/clear` 不检 `compactPending`，压缩 goroutine 用旧快照 `store.Compact(out)` 覆盖 | 实测 | 00:30/00:33 仍复现 |
| F2 | P1 | 后台 `/compact`、`/memory tidy`、`/handover` 的 pending 是 **app 全局**：A 聊天压缩时，B 聊天的普通发送被拒（探针实测草稿保留、0 新回合、模型请求 2→2），所有定时任务跳过，B 聊天的同名命令也被拒 | 实测 | 00:33 仍复现 |
| F3 | P1 | PowerShell 递归删除红线门禁仍可被常见等价写法绕过：12 条等价命令仅 2 条返回 `IRREVERSIBLE_SYSTEM`，其余 10 条 `Explain=nil`（`IsDangerous=true`，仍弹审批但不是硬拒绝） | 实测 | 00:31 仍复现 |
| F4 | P1 | `ossandbox` 的 home 保护在 `USERPROFILE` 为 8.3 短路径时失效：junction→home 的 `Prepare` 返回 `nil`，自带测试 `TestPrepareRefusesJunctionToHome` 直接失败 | 实测 | 00:30 仍复现 |
| F5 | P2 | 新常驻 AST 门禁只查直接 `chatText`/`runtime.ChatText`/`compactHistory` 同步调用；注释宣称要求“goroutine + 超时”，实际只跳过 `go` 语句、不检查超时/ctx；词法门禁漏 `compactHistory`/`CompactObserved` | 代码审读 | 仍存在 |
| F6 | P2 | `verify_fast.py` 不跑任何 Python 门禁自测（只统计 `.go` 变更）；CI PR evidence 只跑 5 个自测脚本，缺 `test_verify.py`、`test_mutation_probe.py`、`test_precommit.py`、`test_release_smoke.py`、`test_audit_slow_nodes.py` | 代码审读 | 仍存在 |
| F7 | P2 | 性能/总预算测试在并发负载下误报：`TestChatSearchIsFast` 395.5ms > 200ms 一次、`GoldenEval` 600s 总预算“32 过 13 败”一次；单跑分别 PASS / 71–78s。属门禁抗压问题，非产品回归 | 实测（受控环境放大部分） | 单跑 PASS |
| F8 | P3 | 工作树被并发写：审计结束仍有 76 项未提交、`mobile/zz_scratch_test.go` 未跟踪残留；本批未登记进 `docs/2026-12-24-handover-log.md`（仅到 §226） | 实测 | 仍存在 |

**确认没问题的部分**：HEAD 干净克隆（`core.autocrlf=false`）`internal/archtest` 31.0s 通过、`TestChatSearchIsFast` 0.76s 通过；当前树 00:29 `verify_fast.py` 7 项全过（gofmt/vet/archtest/eval/GoldenEval/APP_SMOKE/changed pkgs）；`mobile` `go test ./...` 00:34 ok 30.2s；`scripts` 10 个自测文件本身全部通过（`test_all.py` 失败仅因并行负载，见 F7）；F3 的 10 条绕过路径 `IsDangerous=true`，仍会弹审批，不是静默执行；`internal/shown` 的摘要/归档过滤与手机读路径端到端门禁当前通过。

## 2. 门禁与测试实跑记录

| 时点 | 命令 | 结果 | 关键输出 / 说明 |
|---|---|---|---|
| 00:36 | HEAD 干净克隆 `go test ./internal/archtest -count=1` | PASS | `ok yy/internal/archtest 31.026s`；克隆 `core.autocrlf=false` 时 `TestPackedTextAssetsMatchSources` 通过（claude 之前的失败是克隆首检用 autocrlf=true 污染文件，已排除误报） |
| 00:29 | 当前树 `python -B scripts/verify_fast.py` | PASS | `verify_fast: ok (7 checks)`；archtest 17.7s、eval 4.7s、GoldenEval 71.3s、APP_SMOKE 15.4s、changed pkgs 分别 ok |
| 00:34 | `cd mobile && go test ./... -count=1` | PASS | `ok yy/mobile 30.201s`（含未跟踪的 `zz_scratch_test.go`） |
| 00:05 | `go test ./...`（隔离 HOME/USERPROFILE） | FAIL 3 类 | archtest（当时未提交改动导致，见下行，已被并发会话修复）；`TestChatSearchIsFast` 395.499ms > 200ms（F7）；`ossandbox TestPrepareRefusesJunctionToHome` 失败（隔离目录用短路径，见 F4） |
| 23:52–00:11 | 冻结快照 archtest | FAIL（已被并发会话修复） | 当时：`chat.go` 511 行、`diffview.go` 506 行 >500；app prod 59539 > 59426、transcript 2686 > 2584、ui/kit 679 > 678；facts prod 112625 vs 112842、test 97425 vs 97414。00:19 仍 budget/facts 失败，00:29 已全绿；证明门禁本身能拦住，但本批曾长时间带红 |
| 00:03 | `scripts/test_*.py`（11 文件） | 10 过 / test_all 败 | `test_all.py`：“2 job(s) failed”：app golden eval 600s 预算超时（32 过 13 败，全部 Detail 含 `run budget of 10m0s exceeded`）、app 分片含 `TestChatSearchIsFast` 395ms 失败；其余自测 OK |
| 00:10 | 冻结快照 `go build ./internal/app` | FAIL | 并发编辑中间态：`chatsearch_scan.go:245 h.artifact undefined`、`displayfilter_test.go:73/76 too many arguments in call to messageTexts`；00:15 后恢复 |

## 3. 发现详述

### F1 [P1] 后台 `/compact` + `/clear`：清空的聊天被旧历史“复活”

实测探针（`go test -overlay ./internal/app -run TestAuditProbeClearDuringCompact`，未改仓库）：

```text
zz_audit_probe_test.go:50: items after /clear + compact finish = 4
zz_audit_probe_test.go:52: RESURRECTED: /clear cleared the chat but the background /compact wrote back 4 items
--- FAIL: TestAuditProbeClearDuringCompact (0.43s)
```

根因（代码审读）：
- `internal/app/compactrun.go:238-275`：`compactCommand` 校验后把 `compactPending` 置真，`go func()` 里 `compactHistory(ctx, c, store, ...)`；`compactHistory` 在 `:85` 用调用前的 `items` 算出 `out` 后 `store.Compact(out)`，不做任何“期间 store 被清空/改写”的检查。
- `internal/app/send.go:24-66`：斜杠命令在 `pendingSendBlock()`（`:66`、定义 `:101-112`）之前就分派；`:105-112` 只拦普通消息，且 `compactPending` 是 `view.go:498` 的 app 全局标志。
- `internal/app/chat.go:235-258`：`/new`、`/clear`、`/resume`、`/fork`、`/trash` 等直接执行；`internal/app/sessions.go:183-196` 的 `clearChat` 只检查 `c.busy`（`:188`），不检查 `compactPending`/`memoryTidyPending`，随后 `st.Reset()`（`:194`）清空 transcript；压缩完成时旧 `out` 覆盖回去。
- 未走 `send()` 的入口（`retryTurn`、`resend`、队列 `beginSendWith`、远程提示）同样不检 pending（`internal/app/runstatus.go:361`、`internal/app/edit.go`、`internal/app/queue.go:429`）。

影响：用户在 2 分钟压缩窗口内 `/clear`（或先 `/clear` 再切回同一聊天等其他命令组合）导致已清空内容回到 transcript；`/memory tidy` 期间 `/memory forget` 存在同构覆盖风险（未实测，见 §5）。

### F2 [P1] 全局 pending 把“单聊天后台任务”变成全应用冻结

实测探针（`TestAuditProbeOtherChatBlockedWhileCompacting`）：A 聊天 `/compact` 卡在模型门控时调用 `a.newChatNow()` 新建 B 聊天并发送：

```text
draft after send in other chat = "hello other chat"; turns=0->0; model requests before=2 after=2
REGRESSION: a send in an unrelated chat was blocked by chat A's background compaction
--- FAIL: TestAuditProbeOtherChatBlockedWhileCompacting (0.60s)
```

根因：`compactPending`、`memoryTidyPending`、`handover.pending` 都是 `app` 级 `atomic.Bool`（`view.go:498-502`、`handovercard.go:64`）；`send.go:66/105-112` 不看当前聊天直接拒发并保留草稿；`schedules.go:172-176` 全局跳过所有定时任务；`compactrun.go:243`、`memorycmd.go:204`、`handover.go:86` 也跨聊天互斥。单聊天压缩最长 2 分钟（`compactTimeout`/`memoryTidyTimeout`/`handoverTimeout`），期间任何其他聊天的正常对话与定时任务都不可用。

### F3 [P1] `ForEach-Object` 递归删除红线修复（1575005）仍可被常见写法绕过

实测探针（`go test -overlay ./internal/policy`）：

```text
explain=IRREVERSIBLE_SYSTEM | Get-ChildItem C:\Users\Alice -Recurse | ForEach-Object { Remove-Item -Recurse $_.FullName }
explain=<nil> dangerous=true   | (Get-ChildItem C:\Users\Alice -Recurse).ForEach({ Remove-Item -Recurse $_.FullName })
explain=<nil> dangerous=true   | (Get-ChildItem C:\Users\Alice -Recurse) | % { Remove-Item -Recurse $_.FullName }
explain=<nil> dangerous=true   | Get-ChildItem C:\Users\Alice -Recurse | & { process { Remove-Item -Recurse $_.FullName } }
explain=<nil> dangerous=true   | foreach ($f in (Get-ChildItem C:\Users\Alice -Recurse)) { Remove-Item -Recurse $f.FullName }
explain=<nil> dangerous=true   | gci C:\Users\Alice -Recurse | % { $x = $_; Remove-Item -Recurse $x.FullName }
explain=<nil> dangerous=true   | gci C:\Users\Alice -Recurse | % { if ($true) { Remove-Item -Recurse $_.FullName } }
explain=<nil> dangerous=true   | gci C:\Users\Alice -Recurse | % { try { Remove-Item -Recurse $_.FullName } catch {} }
explain=<nil> dangerous=true   | gci C:\Users\Alice -Recurse | % { % { % { % { ri $_ } } } }
explain=<nil> dangerous=true   | (Get-ChildItem C:\Users\Alice -Recurse) | Remove-Item -Force
```

合计 12 条等价命令仅 2 条 `IRREVERSIBLE_SYSTEM`（含直接 `| % { $_ | Remove-Item -Recurse }`），其余 10 条 `Explain=nil`。根因（代码审读）：`internal/policy/normalize.go:187-190` 的 `forEachWords` 只认 `foreach-object/%/foreach`；`:198-213` 的管道分段对括号、赋值、方法调用不友好；`:224-244` 的 `stageDeletes` 只在 `forEachWords` 命中时递归、`depth >= 3` 直接放弃、块内 `;`/`if`/`try` 不拆语句。测试只钉死 5 条规范写法（`internal/policy/normalize_test.go:41-62`），给了“已封死等价写法”的假保证；仍会弹 `IsDangerous=true` 审批，但硬拒绝红线已被绕过。

### F4 [P1] `ossandbox` home 保护在 8.3 短路径 `USERPROFILE` 下失效

复现命令（不改代码，仅覆盖测试进程环境变量）：

```powershell
$d = "$env:TEMP\yy-repro-home-1"   # C:\Users\ADMINI~1\AppData\Local\Temp\yy-repro-home-1
$env:HOME=$d; $env:USERPROFILE=$d; $env:APPDATA=$d; $env:LOCALAPPDATA=$d
go test ./internal/ossandbox -run TestPrepareRefusesJunctionToHome -count=1 -v
```

```text
--- FAIL: TestPrepareRefusesJunctionToHome
    ossandbox_windows_test.go:126: Prepare(junction to home) = <nil>, want ErrProtectedWritable
FAIL yy/internal/ossandbox 1.980s
```

另 `FSO.GetFolder(...).ShortPath` 得到的 `...YY-REP~2` 同样失败。根因（代码审读）：`internal/ossandbox/ossandbox.go:123-132` 的 `protectedRoots()` 直接用未规范化的 `os.UserHomeDir()`（8.3 短名），`checkWritable`（`:138-160`，`:153` `within(c, root)`）做词法 `filepath.Rel`；而 `internal/ossandbox/ossandbox_windows_guard.go:16-23,27-53` 的 `finalPath` 通过 `GetFinalPathNameByHandle` 把 junction 解析成长路径，两种拼写不相等→跳过保护。影响：短名/重定向 profile 下把 junction 指向 home 作为可写目录时，整个 home（含 `~/.yy` 配置、密钥、审计）会被标 Low，与 `ErrProtectedWritable` 的承诺相反；普通 `C:\Users\Administrator` 环境测试通过，故长期未暴露。

### F5 [P2] 常驻 AST 门禁的强度被注释高估

- `internal/archtest/ui_block_test.go:19-28` `syncCallsInBody` 遇到 `*ast.GoStmt` 整棵跳过；`:65-138` 的调用图只识别 `chatText`、`runtime.ChatText`、`receivers.compactHistory`（`:35-55`），且只沿包级函数与“当前 receiver 变量名”的方法走，参数传递、其他变量调用、`Compactor.CompactObserved`、直接 OpenAI 客户端调用都漏。
- 文件头注释（`:56-64`）宣称命令路径必须“在带自己超时的 goroutine”中调用模型，但实现从不检查 `context.WithTimeout`/`WithCancel`/Timer；删掉 `/handover`、`/compact`、`/memory tidy` 的超时后门禁仍绿（代码审读，未做变异）。
- `TestAppModelCallsSitInGoroutines`（`:145-180`）只查 `chatText`/`runtime.ChatText`，漏 `compactHistory`/`CompactObserved`；`TestCompactDoesNotBlockTheWindow`（`phase6_flow_test.go:653`）只覆盖“同聊天发送被拦/重复命令被拒”，没有覆盖 F1/F2 的 `/clear`、跨聊天、远程/队列/重试路径。

### F6 [P2] 门禁脚本自身缺少回归门禁

`scripts/verify_fast.py:25-32` 的 `GATE_CHECKS` 全是 Go 命令；`packages_of`（`:60-78`）只取 `.go` 文件（`:66`），`scripts/` 下改动不触发任何 changed-package 测试，也没有 `python scripts/test_*.py` 步骤；`docs`/`scripts` 自测不在 verify_fast 里。`.github/workflows/ci.yml:346-351` PR evidence 只跑 `test_check_pr.py`、`test_scripts.py`、`test_coverage_ratchet.py`、`test_flaky_rerun.py`、`test_test_all.py`，遗漏 `test_verify.py`、`test_mutation_probe.py`、`test_precommit.py`、`test_release_smoke.py`、`test_audit_slow_nodes.py`（`verify_fast.py` 本身就在 673fe61 改过）。门禁脚本改坏时快检仍会 `ok`。

### F7 [P2 / 环境放大] 计时与总预算门禁在并发负载下误报

- 00:05 我同时跑了 `go test ./...`、`mobile go test ./...`、`scripts/test_*.py`，并有并发会话在跑测试；`TestChatSearchIsFast` 最差 395.499ms（测试预算 200ms，`chatsearch_test.go:348-380` 注释“best of 5”），单跑 0.68–0.76s PASS。
- 同时 `scripts/test_all.py` 的 golden eval job 在 600.06s 触发 `runner error: run budget of 10m0s exceeded`（`internal/eval/eval.go:251-252`），32 过 13 败；单独 `TestGoldenEval` 71.3–77.6s PASS。`scripts/test_all.py:49-56` 默认按 CPU 数并行 5 个 app shard + golden eval（8 核上 6 个重进程），再加任何外部测试就过载。
- 结论：不是产品回归，但说明“性能预算/全量总预算”类门禁在开发机并行、CI 次优 runner、夜间 `-count=3` 稳定性任务下会假红；应加 `-short`/串行/重试或放宽为环境自适应阈值。

### F8 [P3] 并发写工作树与未跟踪残留

00:40 仍有 76 项未提交（`git status --porcelain`），并残留未跟踪的 `mobile/zz_scratch_test.go`（00:28 生成，2933 B，含 `scratchServer` 等测试辅助代码）；`docs/2026-12-24-handover-log.md` 只记到 §226，本批搜索/差异面板/图标等改动没有对应批次条目。与项目“同一工作区不并行写作者”的纪律冲突，也解释了 00:09–00:15 期间 `go build ./internal/app` 一次语法错误/两次字段不匹配的中间态。

## 4. 本机实测原始摘要

| 项目 | 值 |
|---|---|
| HEAD | `5dc5cd6`（`docs: handover §221…`）；分支 `main` |
| 未提交 | 76 项（67+ modified, 9+ untracked/staged，含新增 `internal/shown`、`internal/app/localturn.go` 等） |
| 本机核数 / Go / Python | 8 / go1.27.5 windows/amd64 / Python 3.13.11 |
| 当前树强门禁（00:29） | `verify_fast.py ok (7 checks)`：archtest 17.7s、eval 4.7s、GoldenEval 71.3s、APP_SMOKE 15.4s、changed pkgs 逐个 ok |
| HEAD 干净克隆 archtest（00:36） | `ok yy/internal/archtest 31.026s` |
| mobile 模块（00:34） | `ok yy/mobile 30.201s` |
| 审计新增探针 | 3 个 overlay 探针（app 2 个用例、policy 3 组、ossandbox 用自带测试+环境变量），0 个文件写入仓库；临时文件在 `%TEMP%\yy-probe-*` |

## 5. 未验证事项

1. 当前树最终态未重跑完整 `go test ./... -count=1 -timeout=30m`（00:05 那次在并发编辑前，之后仅跑 verify_fast 7 项、mobile、定向探针）；本批最新改动是否全绿未知。
2. `/memory tidy` 进行中执行 `/memory forget` 的“笔记复活”与数据竞争只做了代码路径推断，未写探针实测。
3. 并发数据竞争未用 `-race` 验证：本机 `CGO_ENABLED=0`，有 `clang.exe` 但未跑 race 构建；`compactHistory` 在后台 goroutine 里调用 `a.chatModel(c)`、`a.contextBlockFor(c,…)`、`a.mode()` 等 UI 线程可写状态，存在竞态嫌疑。
4. F3 只验证了当前 `Explain` 返回值；真实 `yy` 运行时按模式走“拒绝/弹审批”的接线未做端到端 UI/真实 PowerShell 执行验证（只确认 `IsDangerous=true`）。
5. 真机/真实 Windows profile 重定向（非 8.3 短名的目录联接、漫游配置）下的 F4 行为与 Low 标签实际落盘结果未实测。
6. F7 的 600s/395ms 是在我并行跑三套重测试 + 并发会话测试的过载下测得；未在“单跑 test_all + 并发会话背景测试”的受控组合下重复定量。

## 6. 下一步（回数字即可）

1. **修 F1/F2**：把 pending 改成按聊天/存储粒度，或在 `/clear`、`/new`、`/resume`、`/undo`、`/fork`、`/trash`、`retryTurn`、`resend`、队列与远程提示入口统一检查/拒绝；把本报告两个 app 探针转成常驻回归测试。
2. **修 F3**：重构 PowerShell 递归删除判定（去 `depth>=3` 上限、识别括号/赋值/`.ForEach()`/`&{}`/`foreach(...)` 语句、块内 `;`/`if`/`try`），把本报告 12 条命令全部加入 `TestForEachPipelineDeleteIsRefused` 并做先红后绿。
3. **修 F4**：`protectedRoots()` 用 `finalPath`/`EvalSymlinks` 规范化 home 与 `LOCALAPPDATA\yy`（并统一大小写/长路径），补短路径、目录联接、大小写变体回归测试。
4. **加固 F5/F6/F7**：AST 门禁检查 goroutine 内显式 `WithTimeout/WithCancel/Timer` 并覆盖 `compactHistory/CompactObserved`；`verify_fast.py` 加 `python -B scripts/test_*.py`（或至少 test_verify/test_mutation_probe/test_precommit），CI PR evidence 补齐遗漏的自测；性能/总预算测试加串行重试或环境自适应阈值。
5. **清理 F8 并封版取证**：移除 `mobile/zz_scratch_test.go`，等并发会话停写后提交本批并登记 §227+；干净树跑 `verify_full.py` + `go test ./...` + `cd mobile && go test ./...`，把输出作为本批收口证据。

## 7. 交叉验证与收口复核（2026-12-29 07:15–07:25）

> 复核对象：同一工作树（HEAD 仍为 `5dc5cd6`，未提交改动 76 → 103 项，新增 `internal/policy/psdelete.go`、`internal/app/pending.go`、`internal/app/backgroundpending_test.go`、`internal/archtest/ui_block_test.go` 与本报告）。上文 §1–§6 为 00:00–00:40 的审计时点记录；本节逐项对照当前实现、常驻测试与实跑输出复核，并验证 §5 未验证项。环境：8 核 / Go 1.27.5 / Python 3.13.12 / clang 23.1.7（`CGO_ENABLED=0`，运行 race 时临时 `CC=clang CGO_ENABLED=1`）。

### 7.1 F1–F8 逐项交叉验证

| # | 原发现 | 交叉验证证据（当前树） | 当前状态 |
|---|---|---|---|
| F1 | 后台 `/compact` 覆盖 `/clear` 后的空聊天 | `internal/transcript/store.go:218` `Snapshot()` 返回 `(items, rev)`、`:230` `CompactIfRev(rev, build)` 在锁内校验修订号，失配直接返回 `(tokens,false)` 且不执行 `build`；`store.go` 10 处 + `replace.go:16` `rev++`（含 `Reset/Rewind/ReplaceItems/loadIfEditedLocked`）；`compactrun.go:23` `errCompactSuperseded`、`:47` 取快照、`:77` 归档与 `<context>` 注入移入 `CompactIfRev` 回调、`:301` 提示分支；`sessions.go:192` 压缩中拒绝 `/clear`；`memorycmd.go:172/222` tidy 中拒绝 `/memory forget`。测试：`store_test.go:898 TestCompactIfRevSkipsWhenStoreChanged`、`backgroundpending_test.go:16 TestClearRefusedWhileCompacting`、`:64 TestCompactLeavesChatChangedWhileSummaryPending`（断言清空与撤回后旧摘要不写回 transcript.json。） | **已修复** |
| F2 | 全局 pending 冻结所有聊天与定时任务 | `conversations.go:101` 起 3 个 per-chat `atomic.Bool`（`compactPending/memoryTidyPending/handoverPending`），`view.go` 全局字段已删；`pending.go`（49 行）`tidyScopes` 按 `filepath.Clean(dir)` 互斥；`send.go:107` `pendingSendBlock(c)` 按聊天判断并在 `send/beginSendWith/retryTurn/resend/startNextQueued/beginRemoteSend` 统一调用；`schedules.go:193` 仅 `SameChat` 且该聊天挂起时跳过。测试：`TestCompactionDoesNotBlockOtherChats`（A 压缩时 B 发送成功、可独立压缩）、`TestMemoryTidyIsPerScopeAndChat`（同作用域 tidy/forget 互斥、异聊天可对话）。 | **已修复** |
| F3 | PowerShell 递归删除红线被 10 条等价写法绕过 | `internal/policy/psdelete.go`（496 行，≤500 上限）实现块/括号感知递归 `psDeleteIn`，覆盖 `.ForEach()`、`(…) \| %`、`\| & { process {…} }`、`foreach` 语句、变量别名、`if`/`try` 嵌套与 4 层 `%`；`normalize_test.go:41` `TestForEachPipelineDeleteIsRefused` 红线语料 5→14 条（含报告 9 条绕过写法）并保留 2 条 bounded/无删除放行用例；旧实现 overlay 先红已验证（9 条新语料全部失败），当前 `go test ./internal/policy` ok 3.323s。 | **已修复**（新残留见 7.2，已修复） |
| F4 | `USERPROFILE` 为 8.3 短路径时 home 保护失效 | `ossandbox.go:126` `protectedRoots` 与 `:182` `checkWritable` 改用 `rootSpellings`（原拼写、解析后真实路径、缺失尾部重接，`:147`）；新增 `ossandbox_windows_test.go:130 TestProtectedRootsResolveLinksToHome`。**按报告复现命令重放**：以 `C:\Users\ADMINI~1\AppData\Local\Temp\yy-repro-home-audit` 作 `HOME/USERPROFILE/APPDATA/LOCALAPPDATA` 跑 `TestPrepareRefusesJunctionToHome\|TestProtectedRootsResolveLinksToHome`，两条均 PASS（ok 1.639s）；此前用短路径时原测试为 FAIL。 | **已修复** |
| F5 | AST 门禁未检查超时、漏 `compactHistory`/`CompactObserved` | `ui_block_test.go`（310 行）重写：`TestAppModelCallsSitInGoroutines` 改用 `ast.Inspect` 节点栈，词法/选择器覆盖 `chatText`、`runtime.ChatText`、`compactHistory`、`CompactObserved`，仅放行 `go` 语句内、`compactrun.go` 内部与 `runtime.Core{Compact:…}` 钩子；新增 `TestModelGoroutinesHaveTimeouts` 要求含模型调用的 goroutine 所在函数或 goroutine 自身有 `context.WithTimeout/WithDeadline`（`:250`–`:303`）。前轮变异：`WithTimeout`→`WithCancel` 与同步调用 `compactHistory` 均报错后还原。当前 `go test ./internal/archtest -count=1` ok 16.035s。 | **已修复** |
| F6 | `verify_fast.py` 不跑 Python 门禁自测，CI 自测清单不全 | `scripts/verify_fast.py:31` `SELF_TESTS` 10 条并入 `GATE_CHECKS`（固定项 7→15，加 APP_SMOKE 与改动包共 17 项，`--list` 已确认）；`test_verify.py` 新增 `test_gate_self_tests_cover_every_script_test` 双向校验 `scripts/**/test_*.py`（排除运行器 `test_all.py`）；`ci.yml:346` PR evidence 补齐 10 条自测并注明同清单；`scripts/README.md` 同步。本轮 `test_verify.py` 9 tests OK、`test_test_all.py` 27 tests OK。 | **已修复** |
| F7 | 计时/总预算测试在并发负载下误报 | `test_all.py:150` `TIMING_TESTS` 增 `TestLongConversationSwitchIsFast`、`TestTurnsFromStoreIsFast`；`eval_flow_test.go:104` GoldenEval `TotalBudget: 2 * evalpkg.DefaultTotalBudget`（`internal/eval/eval.go:252` 默认 10 分钟常量与 `eval_test.go` 断言未变）。全量实跑（01:34 日志）：`test_all: 10 jobs in 4 phases`，app shard 1–5 均 ok（190.8–232.6s）、**app golden eval 214.5s ok**（预算 1200s）、**app timing 14.0s ok**、other 94.8s、mobile 60.4s、mobile build 2.0s，`test_all: ok (10 jobs)`。 | **已缓解**（`TestChatSearchIsFast` 单测 200ms 阈值未改，见 7.4） |
| F8 | 并发写工作树、未跟踪残留、交接未登记 | `mobile/zz_scratch_test.go` 已删除并转正到 `mobile/statusbar_test.go`；`mobile/followup_test.go` 与本报告已 `git add -N`（`git status --short` 无 `??`）；`docs/2026-12-24-handover-log.md` 已追加 **§229**，`handover.md` 与 `docs/README.md` 指针同步至 §1–§229；本报告已登记 `docs/registry.json` 与 `docs/README.md`；changelog 三件套与 `.gz` 同步。提交本身按约定留给用户。 | **已清理**（待用户审阅提交） |

### 7.2 交叉验证新发现：动态拼接命令名的 PowerShell 删除可同时绕过红线与 `IsDangerous`（已修复）

审计时点的 F3 对“字面写法”的等价命令成立；本轮用临时 overlay 探针（`go test -overlay ./internal/policy`，不落仓库文件）检查动态命令名变体，发现：

```text
dangerous=false explainCode=<nil> | & ('re'+'move-item') -Recurse C:/Users/Alice
dangerous=false explainCode=<nil> | $c='Rem'+'ove-Item'; & $c -Recurse C:/Users/Alice
dangerous=true  explainCode=<nil> | $c='Remove-Item'; & $c -Recurse C:/Users/Alice
dangerous=false explainCode=<nil> | Get-ChildItem C:/Users/Alice -Recurse | & ('re'+'move-item') -Recurse
dangerous=false explainCode=<nil> | (Get-ChildItem C:/Users/Alice -Recurse).ForEach({ & ('re'+'move-item') -Recurse $_ })
dangerous=true  explainCode=<nil> | $cmds = 'Remove-Item'; Get-ChildItem C:/Users/Alice -Recurse | ForEach-Object { & $cmds $_.FullName }
```

- 结论：把删除命令名拆成字符串拼接（`'re'+'move-item'`）再用调用运算符 `&` 执行时，`psAnyDeleteRe` 等字面正则不命中，policy 层既不断言 `IRREVERSIBLE_SYSTEM`，也不返回 `IsDangerous=true`（字面 `'Remove-Item'` 变量别名仍会被标高危）。
- 评级：**P2 待定 / 残留边界**（**已修复**，见下方「修复记录」）。PowerShell 语法无边，纯字面匹配无法封尽；但该构造比审计列出的 10 条等价写法更隐蔽，因为其绕过了审批提示入口（`approval` 依赖 `Explain`/`IsDangerous`），而不仅是红线。未做真实运行时的端到端执行验证，是否被其他审批/沙箱层兜底未确认。
- 建议（已按此实施）：最小加固是将 `&`/`.` 调用动态表达式或字符串拼接得到的命令名，以及 `Invoke-Expression` 之外的动态调用统一标记为高危（至少 `IsDangerous=true` 弹审批）；若要硬拒绝需引入有限的分段求值/命令名还原，成本高于收益，可先按“至少审批”收口。
- **修复记录（2026-12-29，交接日志 §230）**：新增 `internal/policy/psdynamic.go`（341 行）与 `internal/policy/psconst.go`（276 行）：在 `psCodeMask` 词法遮罩（引号内容与注释不参与、保留字节偏移）上扫描语句起点的简单变量赋值 `$name = <常量表达式>`、调用运算符 `& expr` / `. expr` 与 `Invoke-Expression`/`iex [-Command] expr`，用 `psConstString` 折叠单/双引号字符串、括号、`+` 拼接、`$var`/`${var}` 与双引号插值（未知则不折叠），把可折叠命令名替换为 `psCommandText(val)` 后重走既有 `Explain` 红线、`IsDangerous` 与 `shellwrite` 写检测；`powershell -Command`/`pwsh -c`/`bash -c` 等包装器内层命令最多递归 3 层，折叠最多 4 轮。折叠不了且非路径类目标（`psLooksLikePathTarget`：含 `/`、`\` 或 `.ps1/.psm1/.exe/.cmd/.bat/.com/.msi/.dll`）记 `unresolved=true`：`Explain` 不直接硬拒绝，但 `IsDangerous`（`policy.go`、`nested.go`）一律 true，`shellTextInterpreterWrites`/`shellTextWritesOutsideDepth` 一律视为写/越界要求审批；`DesktopInputCommand` 用折叠后文本判定。`policy.go` 的 `commandText` 移入 `explain.go`，`policy.go` 477 行（≤500）。测试 `internal/policy/psdynamic_test.go`（107 行）：15 条红线语料（字符串拼接、双引号、变量/`${c}`、`$a + $b`、管道/`.ForEach({})`/`ForEach-Object` 脚本块、`ri` 别名、`iex`/`Invoke-Expression`、`powershell -Command` 与 `pwsh -NoProfile -Command` 包装）全部 `IRREVERSIBLE_SYSTEM`；7 条未知动态调用与 1 条有界递归删除 `Explain=nil` 且 `IsDangerous=true`；14 条平静用例（`$tool='git'; & $tool --version`、`. "$HOME/scripts/env.ps1"`、`& "$PSHOME\pwsh.exe" ...`、`Write-Output ('re'+'move-item')`、`sleep 1 & echo done`、`$((1 & $mask))`、`iex 'Write-Output hi'` 等）保持非危险；`TestPSDynamicWriteOutsideIsDetected` 验证拼接写/删与未知调用算越界写、常量 `Get-Content` 读取不算写。先红后还原变异：`psResolveOnce` 开头临时 `if true { return text, false }` → 红线/未知调用/写检测断言全部失败，还原后 `go test ./internal/policy -count=1` ok 11.688s。`budget.txt` 上调 `internal/policy 5371 2363` 并刷新 `docs/generated/facts.md`。**仍属边界**：动态值来自运行时（`Get-Command`、环境变量拼接、函数返回值等）无法折叠时只升级为审批而非红线；PowerShell 语法无边，纯文本启发式无法覆盖所有求值形式；未做真实 PowerShell 执行端到端验证。

### 7.3 §5 未验证项的复核结果

| §5 项 | 复核结果 |
|---|---|
| 1. 当前树完整 `go test ./...` | **已覆盖**：`scripts/test_all.py` 的 10 jobs 覆盖全部 app 测试（5 分片逐测试列表）、`other_packages(root)` 全部非 app 包、`mobile` 测试与编译、golden eval、timing，01:34 全绿；并非单独执行一条 `go test ./... -count=1 -timeout=30m`。 |
| 2. `/memory tidy` 中 `/memory forget` | **已验证**：`TestMemoryTidyIsPerScopeAndChat` 断言同作用域 forget 被拒、笔记条目不变，异聊天发送成功；该测试本轮 `-race` 通过。 |
| 3. 并发 `-race` | **部分验证**：用 `CC=clang CGO_ENABLED=1 go test -race` 实跑 `internal/transcript` 修订号测试（ok 2.595s）与 4 个 F1/F2 新测试（ok 23.414s），无数据竞争报告；全包/全仓 `-race` 未跑（本批 CI Race job 仍为最终依据）。 |
| 4. F3 端到端真实 PowerShell 执行 | **未做**：当前只验证 policy 层 `Explain`/`IsDangerous` 返回值与 14 条语料硬拒绝；真实 UI 审批接线与执行未端到端验证。 |
| 5. 真实 Windows profile 重定向 | **部分验证**：按 8.3 短路径环境变量重放原失败用例（`TestPrepareRefusesJunctionToHome` 与 `TestProtectedRootsResolveLinksToHome`）已 PASS（见 7.1 F4）；真实漫游/目录联接 profile 下的 Low 标签落盘未做。 |
| 6. F7 受控重复 | **部分验证**：完整 `test_all.py` 自身 6 个重 job 并行下 golden eval 214.5s、timing 14.0s 全过；未在“外部并发会话 + 全量套件”的过载组合下重复定量。 |

### 7.4 本轮复跑命令与结果（2026-12-29 07:15–07:25）

| 命令 | 结果 |
|---|---|
| `go test ./internal/transcript ./internal/policy ./internal/ossandbox -count=1` | ok 3.310s / 3.323s / 2.183s |
| `go test ./internal/app -run 'TestClearRefusedWhileCompacting\|TestCompactLeavesChatChangedWhileSummaryPending\|TestCompactionDoesNotBlockOtherChats\|TestMemoryTidyIsPerScopeAndChat' -count=1` | ok 3.282s |
| `go test ./internal/archtest -count=1` | ok 16.035s |
| `python -B scripts/test_verify.py` / `test_test_all.py` | 9 tests OK / 27 tests OK |
| `CC=clang CGO_ENABLED=1 go test -race ./internal/transcript -run TestCompactIfRevSkipsWhenStoreChanged -count=1` | ok 2.595s |
| `CC=clang CGO_ENABLED=1 go test -race ./internal/app -run '<4 个 F1/F2 新测试>' -count=1` | ok 23.414s |
| 8.3 短路径 HOME 环境重放 `TestPrepareRefusesJunctionToHome\|TestProtectedRootsResolveLinksToHome` | 均 PASS（1.639s） |
| 历史全量日志（01:26 / 01:34） | `verify_fast: ok (17 checks)`；`test_all: ok (10 jobs)`（明细见 7.1 F7） |

### 7.5 与原报告正文的差异说明

1. 原报告是 00:40 的快照：§1 表“复核状态”、§2 失败记录与 §6 下一步均反映修复前状态；修复后现状以本节 7.1 为准。F8 所述“76 项未提交”已随修复增至 103 项。
2. F3 原报告探针摘录实际贴出 10 行（1 条 `IRREVERSIBLE_SYSTEM` + 9 条 `<nil>`），正文称“12 条、2 条红、10 条黑”；差异应为摘录省略 2 行，不影响结论。当前 14 条语料测试全部硬拒绝。
3. 原报告称“被绕过的 10 条仍 `IsDangerous=true`”对其列出的字面写法成立；但 7.2 的字符串拼接变体出现 `IsDangerous=false`，是原报告未覆盖的新边界。
4. 完整套件通过由 `test_all.py` 分片编排覆盖（含全部 app 测试与 other packages），与单命令 `go test ./...` 等价性依赖 `other_packages(root)` 与分片清单的完整性；本轮未发现漏包，但未逐包枚举核对。

### 7.6 残留风险与建议（按优先级）

1. **[已修复]** 动态拼接命令名的 PowerShell 删除绕过（7.2）：已按建议在 policy 层折叠常量命令名（`&`/`.` 调用、变量赋值、`iex`/`Invoke-Expression`、包装器内层命令）并按原规则硬拒绝红线删除；不可折叠的动态调用在 `IsDangerous` 与写检测层一律要求审批；回归语料见 `internal/policy/psdynamic_test.go`（15 红线 + 7 未知调用 + 1 有界删除 + 14 平静 + 4 写检测），详见 7.2「修复记录」。
2. **[P3]** `TestChatSearchIsFast` 单测 200ms 阈值（`chatsearch_test.go:437`）未改，仍可能受外部重负载影响；已独立到 `app timing` job，全套运行下 14.0s 通过。
3. **[P3]** `-race` 只覆盖 4 个 F1/F2 新测试与 transcript 修订号测试；全仓 race 以 CI `Race detector` 作业为准。
4. **[P3]** F3 真实 PowerShell 执行/审批接线、F4 真实 profile 重定向的落盘标签仍属未验证项；原报告 §5 第 4、5 项保留。
5. **[流程]** 工作树 103 项未提交：按 `AGENTS.md`，oracle 文件（`budget.txt`、`facts.md`、`docs/registry.json`、`scripts/coverage_baseline.json` 等）改动须独立提交并写明理由，且提交前先 `git status --short` 逐项确认，不替用户 commit/push。
