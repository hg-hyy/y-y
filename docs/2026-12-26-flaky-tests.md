# yy 已知 flaky 测试与 CI 抖动清单

> 用途：记录已在线上 CI 或本机复现过的间歇性失败用例（症状、证据、根因假设与复现命令），区分「真回归」与「环境/并发抖动」。本文件只登记现象与证据，不允许为了变绿而静默吞掉失败。

## 使用规则

1. 测试失败先查本表：命中已有条目的，仍需重跑确认并在 [`2026-12-24-handover.md`](2026-12-24-handover.md) 或 `2026-12-24-handover-log.md` 记录；未命中的一律先按真实失败处理。
2. CI 失败自动重跑标注使用 `scripts/flaky_rerun.py`（脚本本身输出说明并退出 0，但调用它的 CI 作业仍保留首次失败的红灯结论）。轻量 CI 默认**不**自动重跑整个 `internal/app`；夜间 `app-stability` 仅允许 `workflow_dispatch` 手动触发 `-count=3` 稳定性运行，连续稳定后再评估是否加定时。
3. 时钟敏感断言优先改为条件等待（`waitText` / `waitTurnDone` / 显式 gate 通道），不要靠加大固定 `Sleep` 掩盖竞争。

## 清单

### FLK-01 `TestVoiceOpenErrorHintsMissingDevice` — Windows 临时目录清理竞争

- **首次线上证据**：2026-12-26，提交 `1966603` 的 `Test (windows-amd64)` 作业（GitHub Actions run `51860083717`，job `160332810693`）。测试断言本身 0.00s 未报错，失败发生在 `testing` 的 `TempDir RemoveAll cleanup`。
- **症状原文**：`TempDir RemoveAll cleanup: unlinkat C:\Users\RUNNER~1\AppData\Local\Temp\TestVoiceOpenErrorHintsMissingDevice...001\.yy: The directory is not empty.`
- **根因假设**：测试结束后仍有后台 goroutine 往临时目录 `.yy` 下写入（如日志或语音错误延迟落盘），Windows 的 `RemoveAll` 与并发创建文件交错导致目录非空删除失败。
- **状态**：根因已修复（测试基建层，待线上 CI 复验）——测试本身不开麦克风，失败来自 `isolateProfile` 的裸 `t.TempDir()` 单次 `RemoveAll` 与 app 启动后尚未排空的防抖/后台写盘在 Windows 上交错。`isolateProfile` 改为自管目录并在 `newTestApp` 停止 `autoWorklog` 定时器/调度器/终端/会话锁之后最后执行 `RemoveAll`（最多 10 秒间隔重试，超期仍失败则 `t.Errorf` 报错不吞），该用例本地 `-count=100` 连跑全过。
- **复现**：`go test ./internal/app -run '^TestVoiceOpenErrorHintsMissingDevice$' -count=30 -timeout 5m`

### FLK-02 `TestStepInlineDiffCapsAt20` — 线上 UI 文本断言抖动

- **首次线上证据**：2026-12-26 查询历史时发现提交 `e0ac0ae` 的 `Test (windows-amd64)` 运行（job `160309209324`）失败于 `TestStepInlineDiffCapsAt20`（0.07s），失败时输出了包含输入框提示语的整屏 `Texts()` 列表。
- **症状**：UI 渲染帧文本尚未包含期望的内联 diff 内容时就断言（或元素尚未可见）。
- **根因假设**：UI 帧更新与异步快照/diff 计算完成时序不一致；属时钟敏感断言，宜改为条件等待目标文本出现。
- **根因与修复**：`Tester.HasText` 是子串匹配（`strings.Contains`），测试用 `tt.HasText("21")` 断言第 21 行未显示时，撞上了窗口时间戳 `"08:21"`（失败现场 Texts 里正好有 `"08:21"`，属时钟碰撞而非截断失效）。已改为精确可访问性标签断言：`tt.Find("Quote line 20")` 必须存在、`tt.Find("Quote line 21")` 必须不存在，`-count=50` 本地连跑全过（待线上 CI 复验）。
- **复现**：`go test ./internal/app -run '^TestStepInlineDiffCapsAt20$' -count=20 -timeout 5m`

### FLK-03 `TestVoiceLiveTranscriptionReplacesLiveTextOnFinal` — voice 录制回调数据竞争

- **首次线上证据**：提交 `e0ac0ae` 的 `Race detector (windows-amd64)`（job `160309208781`），race 栈指向 `internal/app/voice.go:133` 的 `(*app).beginVoiceRecording.func1()`；同一提交族后续 `1966603` 的 Race 作业通过，说明是并发交错窗口命中概率问题。
- **症状**：`-race` 报 `race detected during execution of test`，失败于 `TestVoiceLiveTranscriptionReplacesLiveTextOnFinal`。
- **根因假设**：实时转写回调 goroutine 与 UI/结束回调同时写 live 文本状态，缺少同一把锁或统一经 `a.post` 串行化。下次 Race 作业复现时按栈修锁，不应简单重跑掩盖。
- **状态**：根因已修复（本地提交，待线上 `-race` 复验）——`liveVoice` 原先在 `voicelive.go` 的 `time.NewTicker(voiceLiveEvery)` 中由后台 goroutine 读取包级全局变量，测试 `t.Cleanup` 恢复或下一测试改写该全局时发生读写竞争；改为 `voiceSession.liveEvery` 在 `beginVoiceRecording` 主线程一次性捕获，后台只读实例字段。本地 `TestVoice*` 连跑 5 轮通过，线上 `Race detector` 推送后复核。
- **复现**（需本机 C 编译器或线上 runner）：`go test -race ./internal/app -run '^TestVoiceLiveTranscriptionReplacesLiveTextOnFinal$' -count=20 -timeout 10m`

### FLK-04 `TestPanelTerminal` — 高负载下终端面板超时

- **来源**：2026-12-24 `remaining-work-plan` / `todo-closure-plan` 既有登记（单跑通过、高负载多包并行时超时）。
- **根因假设**：终端启动、PTY/ConPTY 输出回读在 CPU 满载时超过测试内固定等待窗口。
- **状态**：观察中，优先补 `waitTerm` 条件等待而非直接放宽超时。
- **复现**：`go test ./internal/app -run '^TestPanelTerminal$' -count=10 -timeout 10m`

## 已定位并修复的工程假阳性（非测试 flaky）

- **CI `profile not found: coverage.txt`**（自 `436e97f` 引入 `-coverprofile` 起存在，2026-12-26 在 `0b182e8` 全测试 `ok` 时再次复现定位）：GitHub Actions `Test` 步骤默认 `pwsh` 中未加引号的 `-coverprofile=coverage.txt` 被 PowerShell 把 `.txt` 解析掉，实际生成名为 `coverage` 的文件。已改为双引号 `"-coverprofile=coverage.txt"`（Bash 与 PowerShell 通用），并由 `internal/archtest` 的 `TestWorkflowCoverProfileArgsQuoted` 门禁防止未加引号写法回潮。
- **覆盖率棘轮三包漂移**：基线自 `436e97f` 未随代码演进更新，修复 profile 生成后暴露出 `policy`/`sandbox`/`seal` 覆盖低于原基线。处理方式为补真实行为测试把覆盖拉回基线之上（以及上调已达成的 `runtime`、`transcript` 和新增 `dsv` 基线），**不下调原棘轮标准**。
