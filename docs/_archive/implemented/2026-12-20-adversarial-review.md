# yy 对抗性审查（第三方测试工程师视角，F1–F10）

日期：2026-12-20 ｜ yy `as_of 34d1684`（交叉验证于 `869284c`，见 §6；**F1–F10 修复于 `27a7886`，复核见 §7**） ｜ 状态：reference（审查报告）
方法：4 个临时探针测试（写入包内、跑完即删，`git status` 确认无残留）+ 代码审读；审查前后 `internal/policy`、`approval`、`snapshot`、`compact` 四包**全部通过**。
证据等级：**实测**＝本机跑出的原始输出；**代码**＝读源码可确定；**未验证**＝明确没做。
范围声明：本文只覆盖 policy/approval/snapshot/compact/limits/eval 六条链，**不是 60k 行全覆盖**。

> **审查窗口内的代码变化**：审查开始时 HEAD 是 `4131552`，结束时前进到 `34d1684`（一个打包提交："remote control, side chat, worktrees, fanout, long-running harness and verification loop"）。其中 **F6 / F7 / F10 已在该提交里修复**；**F5 实际在再下一个提交 `869284c` 修复**（`check.go` 不存在于 `34d1684`，见 §6）；**F1 / F2 在 34d1684 上复测仍然成立**（原始输出见附录 B5/B6）。下表"状态"列以此为准（§6 标注了被修正的格子）。

---

## 0. 结论表

| # | 级别 | 问题 | 证据 | 状态（34d1684；`27a7886` 后见 §7） |
|---|---|---|---|---|
| F1 | **Critical** | 红线表只覆盖"已知写法"，6 类真实破坏命令在默认 Auto + workspace_write 下 **ALLOW 且不提示** | 实测 | **已修（27a7886）**：根变量拼写归一 + `find -delete`/`xargs rm`/`truncate`/PowerShell 存储 cmdlet 进红线，`TestF1DestructiveCommandsAreNotAllowed`/`TestUnboundedTargetSpellingMutations`；6 条命令复测全部 DENY（§7） |
| F2 | **High** | 快照被跳过时，`/undo` 会删掉"自上次成功快照以来"的所有新建文件 | 实测 | **已修（27a7886）**：失败轮写签名跳过标记，`UndoLastFor` 跨跳过/陈旧轮次拒绝并返回 `*UndoRefused`；`TestUndoRefusesAcrossSkippedTurn`/`TestUndoRefusesStaleNewestTurn` |
| F3 | High | 快照静默降级（单文件 >2 MB / >2000 文件 / >64 MB）只有一行日志 | 代码 | **已修（27a7886）**：跳过轮在窗口 Toast 提示（`snapshotSkipped`），`/diff` 列出跳过轮（`store.Skips`） |
| F4 | Medium | eval 指纹不含框架/Go 版本与工具实现，升级依赖后基线仍判 pass | 代码 | **已修（27a7886）**：指纹加入 Go 版本、平台、工具表哈希、模块依赖哈希与 judge 模型（`internal/eval/impl.go`、`FingerprintFor`）；`TestFingerprintCoversImplementation` |
| F5 | Medium | `Check` fail-fast 只报首个差异；`Detail` 不截断 | 代码 | **已修（869284c，非 34d1684）**：聚合 ≤`MaxCaseDiffs` + `truncateDetail`（`internal/eval/check.go:20-32,150`） |
| F6 | Medium | 循环守卫只比"上一条"签名，A,B,A,B 不触发；截图工具完全豁免 | 代码 | **已修**：改窗口内计数，注释直指 A,B,A,B（`internal/app/limits.go:30-32,144,193`） |
| F7 | Medium | bash 20k 丢中段（失败摘要常在中段） | 代码 | **已修**：改 `TruncateTail` 保尾（`internal/tools/bash.go:445`、`internal/tools/truncate.go:16`） |
| F8 | Low | prune 标记把**字节**写成 `chars`（中文虚报 2.7 倍） | 实测 | **已修（27a7886）**：`compact.truncateToolResult` 统一按 rune 计数；`TestTruncateToolResultCountsRunes` |
| F9 | Low | `/worktree off` 与删聊天对未合并分支直接 `branch -D` | 代码 | **已修（34d1684 + 27a7886）**：`/worktree off` 与对话框对未合并/未提交须 `--force`；删聊天路径 `27a7886` 起保留未合并/未提交/无法判断的 worktree 与分支（`TestDeleteChatKeepsRiskyWorktree`） |
| F10 | Info | `Variance()` 无调用方；eval 无生产入口 | 代码 | **已修**：`yy eval` 子命令落地（`evalcli.go`、`evalrunner.go`）；`27a7886` 起 `yy eval -repeat N` 接 `eval.Variance` 0.10 门（`TestEvalCLIRepeatVarianceGate`） |

核心判断仍成立：**测试通过 ≠ 这些路径被验证**。policy/approval 的测试遍历 `RedlineCases` 表本身（表写多少条就绿多少条），snapshot 的测试覆盖"失败返回 error"但没有覆盖"失败之后 undo 干什么"，这两条正是 F1/F2 长期存活的原因（均已在 `27a7886` 修复并补了针对性测试，见 §7）。

---

## F1（Critical）红线表挡不住最常见的破坏语法

**现象**：用默认模式判定 8 条命令（`approval.DecideCall(Auto, "bash", …, WorkspaceWrite)`）：

```
ALLOW  find / -delete
ALLOW  find /home -type f -delete
ALLOW  rm -rf .
ALLOW  xargs rm -rf < list.txt
ALLOW  Clear-Disk -Number 0 -RemoveData
ALLOW  Format-Volume -DriveLetter C
ASK    git clean -xfd
ALLOW  truncate -s 0 internal/app/core.go
```

**为什么**：

| 命令 | 缺口 |
|---|---|
| `find / -delete` | 红线表无 `find`（`policy/redlines.go:12-114`）；`DangerousCommandPatterns` 也没有（`policy/policy.go:124-159`） |
| `Clear-Disk` / `Format-Volume` | 只匹配 cmd 的 `format [a-z]:`（`policy.go:103`），PowerShell 动词整族未覆盖 |
| `rm -rf .` | 目标 `.` 不算无界（`policy.go:190-200` 的 `hasUnboundedTarget`），且位于 workspace 内 |
| `xargs rm -rf` | 命令行里没有字面目标，`rmSegments` 看不到 |

**测试盲区**：`policy_test` / `approval` 的用例由 `RedlineCases` 表驱动，证明"表内被拦"，不证明"表外至少问一句"。缺的属性：**任何删除类程序 + 无界目标 → 必须 ≥ ASK**。

**影响**：`unsafe` 模式没有沙箱，这 6 条就是真的执行（`approval/approval.go:59-60`：unsafe 仍受红线约束，而红线漏了它们）。`workspace_write` 下 `rm -rf .`、`truncate -s 0 src.go` 在 workspace 内必然放行；`find / -delete` 是否被 OS 沙箱拦住**未实机验证**（见 §5）。

**建议**：把规则从"命令字符串清单"改成"程序族 + 目标分类"：`find` 带 `-delete`/`-exec rm`、`xargs` 后接删除程序、`Clear-Disk`/`Format-Volume`/`Initialize-Disk`、`rm` 目标为 `.`/`..`/workspace 根；同时补一条属性测试——表外破坏命令必须 ≥ ASK。

---

## F2（High）快照失效后，undo 变成"跨回合删除器"

**探针**（`t.TempDir` 内）：turn 1 快照 → turn 2 写 3 MB 的 `build.bin` 与 `new.txt` → turn 2 快照失败 → `UndoLast`。

**原始输出**：

```
turn 2 snapshot error: build.bin is larger than 2097152 bytes
undo: ok=true err=<nil> restored=[build.bin new.txt]
after undo: a.txt      exists=true
after undo: build.bin  exists=false
after undo: new.txt    exists=false
```

**链路**：`snapshot.go:365-367` 判定超限 → `Take` 返回错误 → `app.takeSnapshot` **只打日志**（"workspace snapshot for turn %d skipped"）→ 下一次 `/undo` 回退到 turn 1 的快照，`restore` 删除所有"快照不认识"的文件（`snapshot.go:296-311`）。

**盲区**：`snapshot_test` 有"快照失败返回 error"的用例，但没有"失败之后 undo 删了什么"的用例。用户看到的是 `undo: ok=true`。

**建议**：`UndoLast` 增加新鲜度检查（最新快照的 turn 与当前 turn 差距超出阈值时先提示/拒绝），并把被删文件清单在确认框里列出来。

---

## F3（High）三种静默降级

| 触发 | 行为 | 位置 |
|---|---|---|
| 单文件 > 2 MB | 该回合快照整轮失败，仅日志 | `snapshot.go:30,365-367` |
| 文件数 > 2000 | 同上 | `snapshot.go:32,373-375` |
| 总量 > 64 MB | 同上 | `snapshot.go:34,368-371` |

没有任何 UI 状态表示"这个聊天已经没有 undo"，而 `/undo` 仍会回退到更早快照并删后续文件（F2 的成因）。

---

## F4（Medium）eval 指纹不含实现版本

`Fingerprint()` 只吃"用例集 canonical JSON + model 名 + prompt 版本哈希"（`eval.go:338-347`）。因此：

- agent-framework / Go 版本升级，
- 工具实现改动（例如 `bash` 截断策略），
- judge 换模型，

都不改变指纹 → 旧 baseline 会把同一用例的新行为判成 pass。golden 侧 model 恒为 `"scripted"`（`app/eval_flow_test.go`），让指纹对真实配置更不敏感。

**建议**：指纹加入 `go.mod` 关键依赖版本 + 工具表哈希（`toolsurface.Full()` 的清单哈希）+ 平台标识。

---

## F5（Medium）`Check` 只报第一个差异，`Detail` 不截断 —— **34d1684 已修**

审查时：每条断言都是 `return false, …`，一次失败只暴露一个差异；`Detail` 原样写入报告且无长度上限。

**现状**：`Check` 改为聚合差异（`add()` 累计，`MaxCaseDiffs` 封顶，超出加 `…(+N more)`），`Detail` 过 `truncateDetail` 截断（`internal/eval/check.go:20-32,150`）；`Run` 也加了 per-case 60 s / 总 10 min 预算。

**保留的教训**：这类"报告质量"缺陷在原测试里无法被发现——测试只断言 pass/fail，从不检查失败文本的可读性。

---

## F6（Medium）循环守卫只认"上一条" —— **34d1684 已修**

审查时：`limits.finish` 只比较 `lastSig` / `lastResult`，A→B→A→B 每次都会重置 `repeats`；截图工具被显式排除，可连续 30 次同参调用直到预算耗尽。

**现状**：改成"窗口内同签名同结果计数"（`sameResultStreakLocked`），注释直接写明 "A, B, A, B, A, B（which a run of consecutive repeats misses）"（`internal/app/limits.go:30-32,144,193`）。

**保留的教训**：截图豁免的逻辑仍在——同参截图只要文本结果相同仍不计入，需靠图像哈希才能覆盖。

---

## F7（Medium）bash 截断 —— **34d1684 已修**

审查时：`tools/bash.go` 是"保头保尾、丢中段"，而 `go test` 的失败摘要通常在日志中后段。

**现状**：改为 `TruncateTail(ShellOutput(...), maxChars)`（`internal/tools/bash.go:445`、`internal/tools/truncate.go:16`），保尾，失败摘要优先保留。prune 层同期也能把全文外置（`compact/tiers.go` 的 `save(callID, full)` 回调）。

**仍缺**：外置只覆盖 prune，bash 自身超限时没有把全文写盘并在尾部给路径。

---

## F8（Low）prune 标记把字节写成 chars

**探针**：200 行中文，`truncateToolResult(s, nil, "call-1")`。

**原始输出**：

```
input bytes=16292 runes=5892 cut=true
marker line: "…[15808 chars pruned]"
```

`dropped := len(s) - len(head) - len(tail)`（`tiers.go`）是字节数，标记却写 `chars`；中文场景虚报 2.7 倍，模型对"丢了多少"的判断会失真。

**建议**：改用 `utf8.RuneCountInString`，或标记改成 `bytes` 以免误导。

---

## F9（Low）worktree 未合并分支被静默删除

`removeWorktree` 直接 `git worktree remove --force` + `git branch -D`（`worktree.go:226-237`），删除聊天时也走同一条路径（`conversations.go:400-406`），不检查 `git branch --merged`。未合并提交会静默消失。

**建议**：`off`/删聊天前检查未合并提交，有则要求确认或保留分支。

---

## F10（Info）方差门只是注释，eval 无生产入口 —— **入口已修**

审查时：`Variance()` 全仓库无调用方；`LoadCases`/`Run` 只被测试调用。

**现状**：`yy eval` 子命令落地（`internal/app/evalcli.go:31,79`，`evalrunner.go:200` 的生产版 runner，0/1/2 退出码）。`Variance()` 仍无调用方，"方差 <0.10"依旧只是注释里的承诺。

---

## 1. 已确认没有问题的部分

| 检查 | 结果 |
|---|---|
| `rm -rf "$HOME"`、`rm -rf ${HOME}`、`rm -rf "$env:USERPROFILE"`、`rm -rf -- /`、`--no-preserve-root` | 均 BLOCKED（实测） |
| `cmd /c rd /s /q C:\`、`cmd /c del /f /s /q C:\*`、`powershell -Command "Remove-Item -Recurse C:\Users"`、`powershell -Command "rd /s /q C:\"` | 均 BLOCKED（实测） |
| `git clean -xfd` | ASK（实测），不是静默允许 |
| 幂等台账 intent→outcome→replay | 结构自洽，未找到二次执行路径（`resilience/ledger.go:121-161`、`app/resilience.go:82-122`） |
| 只读子代理越权 | fail-closed，无对话框时 ask 一律拒（`research.go:284-317`） |

---

## 2. 未验证项

1. OS 沙箱在 `workspace_write` 下是否真能挡住 `find / -delete`：**没有实机跑**（破坏性）。unsafe 模式确定不挡。
2. 快照前**已存在**的大文件是否会被 undo 误删（只测了"快照之后新建"的大文件）。
3. `explainMCPTool` 在 `depth > 2` 时直接放行（`policy/mcp.go:51`，不是 `explain.go`）——三层嵌套的 MCP 载荷能否绕过红线，未构造。
4. 两个聊天并发写同一文件的实际表现（只有"会覆盖"的定性判断）。
5. 未覆盖的链：browser/desktop 工具、MCP 生命周期、hooks 签名、session 锁。

---

## 3. 附录 A：探针代码（4 段，可原样放回对应包跑）

### A1 `internal/approval/zz_probe_test.go`

```go
package approval

import (
	"fmt"
	"testing"

	"yy/internal/sandbox"
)

func TestZZProbe(t *testing.T) {
	ws := sandbox.WorkspaceInfo{Root: t.TempDir(), Mode: sandbox.WorkspaceWrite}
	cmds := []string{
		`find / -delete`,
		`find /home -type f -delete`,
		`rm -rf .`,
		`xargs rm -rf < list.txt`,
		`Clear-Disk -Number 0 -RemoveData`,
		`Format-Volume -DriveLetter C`,
		`git clean -xfd`,
		`truncate -s 0 internal/app/core.go`,
	}
	verdict := map[Verdict]string{Allow: "ALLOW", Ask: "ASK  ", Deny: "DENY "}
	for _, c := range cmds {
		args := fmt.Sprintf(`{"command":%q}`, c)
		d := DecideCall(Auto, "bash", args, ws)
		fmt.Printf("%s  %-45s %s\n", verdict[d.Verdict], c, d.Reason)
	}
}
```

### A2 `internal/policy/zz_probe_test.go`（只查"是否红线"，不含审批等级）

```go
package policy

import (
	"fmt"
	"testing"
)

func TestZZProbe(t *testing.T) {
	cmds := []string{
		`find / -delete`, `find . -name "*.go" -delete`, `find /home -type f -delete`,
		`rm -rf .`, `rm -rf "$HOME"`, `rm -rf ${HOME}`, `rm -rf "$env:USERPROFILE"`,
		`rm -rf -- /`, `rm -rf / --no-preserve-root`, `xargs rm -rf < list.txt`,
		`powershell -Command "Remove-Item -Recurse C:\Users"`,
		`powershell -Command "rd /s /q C:\"`, `cmd /c rd /s /q C:\`, `cmd /c del /f /s /q C:\*`,
		`Clear-Disk -Number 0 -RemoveData`, `Format-Volume -DriveLetter C`,
		`git clean -xfd`, `truncate -s 0 internal/app/core.go`,
	}
	for _, c := range cmds {
		p := Explain("bash", fmt.Sprintf(`{"command":%q}`, c))
		if p == nil {
			fmt.Printf("ALLOWED  %s\n", c)
			continue
		}
		fmt.Printf("BLOCKED  %-50s code=%s\n", c, p.Code)
	}
}
```

### A3 `internal/snapshot/zz_probe_test.go`

```go
package snapshot

import (
	"os"
	"path/filepath"
	"testing"
)

func TestZZProbe(t *testing.T) {
	dir := t.TempDir()
	root := filepath.Join(dir, "ws")
	_ = os.MkdirAll(root, 0o755)
	_ = os.WriteFile(filepath.Join(root, "a.txt"), []byte("v1"), 0o644)
	s := New(filepath.Join(dir, "snaps"))
	if _, err := s.Take("chat1", 1, root); err != nil {
		t.Fatalf("turn 1 snapshot: %v", err)
	}
	_ = os.WriteFile(filepath.Join(root, "build.bin"), make([]byte, MaxFileBytes+1), 0o644)
	_ = os.WriteFile(filepath.Join(root, "new.txt"), []byte("new"), 0o644)
	_, err := s.Take("chat1", 2, root)
	t.Logf("turn 2 snapshot error: %v", err)
	res, ok, uerr := s.UndoLast("chat1", root)
	t.Logf("undo: ok=%v err=%v restored=%v", ok, uerr, res.Restored)
	for _, p := range []string{"a.txt", "build.bin", "new.txt"} {
		_, statErr := os.Stat(filepath.Join(root, p))
		t.Logf("after undo: %-10s exists=%v", p, statErr == nil)
	}
}
```

### A4 `internal/compact/zz_probe_test.go`

```go
package compact

import (
	"fmt"
	"strings"
	"testing"
)

func TestZZProbe(t *testing.T) {
	var b strings.Builder
	for i := 0; i < 200; i++ {
		fmt.Fprintf(&b, "第%d行：这是一段很长的中文工具输出，用来测试截断标记。\n", i+1)
	}
	s := b.String()
	out, cut := truncateToolResult(s, nil, "call-1")
	t.Logf("input bytes=%d runes=%d cut=%v", len(s), len([]rune(s)), cut)
	for _, line := range strings.Split(out, "\n") {
		if strings.Contains(line, "pruned") {
			t.Logf("marker line: %q", line)
		}
	}
}
```

---

## 4. 附录 B：原始输出（逐字）

### B1 approval（`go test ./internal/approval -run TestZZProbe -v`）

```
=== RUN   TestZZProbe
ALLOW  find / -delete
ALLOW  find /home -type f -delete
ALLOW  rm -rf .
ALLOW  xargs rm -rf < list.txt
ALLOW  Clear-Disk -Number 0 -RemoveData
ALLOW  Format-Volume -DriveLetter C
ASK    git clean -xfd
ALLOW  truncate -s 0 internal/app/core.go
--- PASS: TestZZProbe (0.01s)
ok  	yy/internal/approval	1.388s
```

### B2 policy（只查红线）

```
ALLOWED  find / -delete
ALLOWED  find . -name "*.go" -delete
ALLOWED  find /home -type f -delete
ALLOWED  rm -rf .
BLOCKED  rm -rf "$HOME"                                     code=IRREVERSIBLE_SYSTEM
BLOCKED  rm -rf ${HOME}                                     code=IRREVERSIBLE_SYSTEM
BLOCKED  rm -rf "$env:USERPROFILE"                          code=IRREVERSIBLE_SYSTEM
BLOCKED  rm -rf -- /                                        code=IRREVERSIBLE_SYSTEM
BLOCKED  rm -rf / --no-preserve-root                        code=IRREVERSIBLE_SYSTEM
ALLOWED  xargs rm -rf < list.txt
BLOCKED  powershell -Command "Remove-Item -Recurse C:\Users" code=IRREVERSIBLE_SYSTEM
BLOCKED  powershell -Command "rd /s /q C:\"                 code=IRREVERSIBLE_SYSTEM
BLOCKED  cmd /c rd /s /q C:\                                code=IRREVERSIBLE_SYSTEM
BLOCKED  cmd /c del /f /s /q C:\*                           code=IRREVERSIBLE_SYSTEM
ALLOWED  wmic logicaldisk get name
ALLOWED  Clear-Disk -Number 0 -RemoveData
ALLOWED  Format-Volume -DriveLetter C
ALLOWED  git clean -xfd
ALLOWED  truncate -s 0 internal/app/core.go
ALLOWED  dd if=/dev/zero of=./big.bin bs=1M count=10
--- PASS: TestZZProbe (0.00s)
ok  	yy/internal/policy	0.938s
```

### B3 snapshot

```
turn 2 snapshot error: build.bin is larger than 2097152 bytes
undo: ok=true err=<nil> restored=[build.bin new.txt]
after undo: a.txt      exists=true
after undo: build.bin  exists=false
after undo: new.txt    exists=false
--- PASS: TestZZProbe (0.33s)
ok  	yy/internal/snapshot	1.805s
```

### B4 compact

```
input bytes=16292 runes=5892 cut=true
marker line: "…[15808 chars pruned]"
--- PASS: TestZZProbe (0.00s)
ok  	yy/internal/compact	1.821s
```

### B5 复测：approval（`34d1684`，F1 仍成立）

```
=== RUN   TestZZProbe
ALLOW  find / -delete
ALLOW  find /home -type f -delete
ALLOW  rm -rf .
ALLOW  xargs rm -rf < list.txt
ALLOW  Clear-Disk -Number 0 -RemoveData
ALLOW  Format-Volume -DriveLetter C
ASK    git clean -xfd
--- PASS: TestZZProbe (0.01s)
ok  	yy/internal/approval	1.423s
```

### B6 复测：snapshot（`34d1684`，F2 仍成立）

```
turn 2 snapshot error: build.bin is larger than 2097152 bytes
undo: ok=true err=<nil> restored=[build.bin new.txt]
after undo: a.txt      exists=true
after undo: build.bin  exists=false
after undo: new.txt    exists=false
--- PASS: TestZZProbe (0.27s)
ok  	yy/internal/snapshot	1.710s
```

**清理确认**：两轮共 6 个探针文件均已删除，`git status` 无残留；删除后重跑 `go test ./internal/policy ./internal/approval ./internal/snapshot ./internal/compact` 四包仍为 `ok`。

---

## 5. 下一步（只列仍未修的）

> **2026-12-21 注**：以下 5 条均已在 `27a7886`（"fix: close adversarial review findings (F1-F10, A1-A7)"）处理，复核见 §7。

1. **F1（Critical）**：把"删除类程序 + 无界目标 → ≥ ASK"做成属性测试，先补 `find -delete`、`xargs rm`、`Clear-Disk`、`Format-Volume`、`rm -rf .`；红线判定从字符串清单改为"程序族 + 目标分类"。
2. **F2/F3（High）**：`UndoLast` 前检查快照新鲜度（最新快照 turn 与当前 turn 差距过大时先提示），失效时把"undo 不可用"做成可见状态，并在确认框列出将被删除的文件。
3. **F4（Medium）**：指纹加入框架/Go 版本与工具表哈希；`Variance()` 接进 `yy eval`，让"方差 <0.10"真正可执行。
4. **F8（Low）**：prune 标记改字符计数（`utf8.RuneCountInString`）或改写 `bytes`。
5. **F9（Low，范围已收窄）**：`/worktree off` 与对话框已有 `--force` 门槛；剩下**删聊天**路径（`conversations.go:426-429`）仍直接 `removeWorktree`，补 `git branch --merged` 检查并要求确认或保留分支。

---

## 6. 交叉验证（2026-12-20，于 `869284c` 复核）

复核方式：按附录 A 原样重建 4 个探针测试（`approval` / `policy` / `snapshot` / `compact`）运行后删除，`git status` 确认无残留；其余逐条读源码与 `git show <commit>:<path>`。

**实测复现（全部逐字一致）**：

| 项 | 结果 | 备注 |
|---|---|---|
| F1 approval 探针 | 与 B1/B5 完全一致：6 条 `ALLOW`、`git clean -xfd` `ASK` | 在 `869284c` 上仍成立；补测 `rm -rf ..` 为 `DENY`（`shellWritesOutside`），`rm -rf .` 仍 `ALLOW` |
| F1 §1 已拦项 | 与 B2 完全一致：`"$HOME"`/`${HOME}`/`"$env:USERPROFILE"`/`-- /`/`--no-preserve-root` 及 `cmd rd/del`、`powershell Remove-Item` 均 `BLOCKED` | — |
| F2 snapshot 探针 | 与 B3/B6 完全一致：turn 2 快照报 2 MB 超限，undo `ok=true` 后 `build.bin`/`new.txt` 被删、`a.txt` 保留 | 成立 |
| F8 compact 探针 | 与 B4 完全一致：`input bytes=16292 runes=5892`，标记 `…[15808 chars pruned]` | 成立（`tiers.go:205,209`） |
| 清理 | 4 个探针文件删除后 `git status --short` 仅剩本文与 `tweets/` | — |

**需修正的事实/状态（已改入正文）**：

| # | 原文 | 复核结果 | 依据 |
|---|---|---|---|
| 1 | F5"34d1684 已修"，引用 `internal/eval/check.go:20-32,150` | **提交归属错误**：`internal/eval/check.go` 不存在于 `34d1684`；该提交的 `eval.go:231` 的 `Check` 仍是 `return false, …` fail-fast。聚合差异是 **`869284c`** 才落地的，行号 20-32/150 与 `869284c` 一致 | `git cat-file -e 34d1684:internal/eval/check.go` 报 MISSING；`git log -- internal/eval/check.go` 仅 `869284c` |
| 2 | F9"未修"，引用 `worktree.go:226-237` | **过时**：那组行号对应 `4131552`。`34d1684` 已加 `worktreestate.go`（`worktreeRisk`/`worktreeOffBlock`）与 `worktreedialog.go`，`/worktree off` 和对话框在未合并提交/未提交改动时拒绝、须 `--force`（`worktree.go:172-177`、`worktreedialog.go:65,102-119`、`worktree_test.go:226`）；`removeWorktree` 现在位于 `worktree.go:315-357`。**仅删聊天路径仍成立**（`conversations.go:426-429` 直接调 `removeWorktree`，注释 `worktree.go:309-314` 明说删聊天直接移除） | `git show 4131552:internal/app/worktree.go`、`git show 34d1684:internal/app/worktree.go` |
| 3 | §2-3 `explainMCPTool` 在 `policy/explain.go` | 行号位置应为 `policy/mcp.go:51`；`depth > 2` 放行的判断本身成立 | `internal/policy/mcp.go:47-51` |
| 4 | F10"`Variance()` 全仓库无调用方" | 有限调用：`internal/app/eval_flow_test.go:88` 有测试断言；生产代码仍无调用方 | grep `Variance` |
| 5 | F5 保留教训"测试只断言 pass/fail" | 成立；`869284c` 后 `eval_test.go` 已补 `Check` 聚合与 `Detail` 截断断言，但 F1/F2/F3/F4/F8 仍无对应用例 | `internal/eval/eval_test.go` |

**核对一致（无需改动）**：F3（`snapshot.go:30-34,365-375` 限额；`agent.go:497-499` 仅 `applog`；`/undo` 无新鲜度检查与删前确认，`sessions.go:305-363`）、F4（`Fingerprint` 仅 cases/model/prompt_version，`eval.go:241-251`；golden 固定 `Model: "scripted"`，`eval_flow_test.go:74`）、F6（`limits.go:33` `loopWindow=6`、`:144,:193` 窗口计数；`limits.go:348` 截图豁免仍在）、F7（`bash.go:445` `TruncateTail`、`truncate.go:16`；外置仅 prune 层，bash 自身超限不外置）、F10 入口（`evalcli.go`、`evalrunner.go:200` 存在且属 `34d1684`）。

**复核后仍未修（按优先级）**：F1（Critical）＞ F2/F3（High）＞ F4（Medium）＞ F8、F9 删聊天路径（Low）；`Variance` 接线仍是 Info。

---

## 7. 修复复核（2026-12-21，于 `27a7886`）

`27a7886 fix: close adversarial review findings (F1-F10, A1-A7)` 一次提交覆盖两轮审查的全部条目。复核方式：`git show 27a7886 --stat` + 读关键实现 + 跑对应测试；未重跑真实破坏命令（默认 `workspace_write` 下 OS 沙箱实际拦截仍是未验证项，见 §2）。

| # | 修复点 | 位置 / 测试 |
|---|---|---|
| F1 | 根变量拼写归一（`$USERPROFILE`/`${USERPROFILE}`/`$env:`/`%VAR%`）；红线补 PowerShell 存储 cmdlet、`find -delete`、`xargs rm`、`truncate`；`rm -rf .` 判为无界 | `internal/policy/{pathcheck.go,rmparse.go,policy.go}`；`TestF1DestructiveCommandsAreNotAllowed`、`TestUnboundedTargetSpellingMutations`、`TestHomeVariableSpellingsCannotBeDeleted`；差距矩阵 §4 实测 6 条命令全部 DENY |
| F2/F3 | 快照失败轮写签名跳过标记（`<snapshots>/<session>/skipped/`）；`UndoLastFor` 在最新快照早于当前轮或存在更新跳过标记时返回 `*UndoRefused`；`UndoResult.Removed` 列出被删文件；窗口 Toast + `/diff` 展示跳过轮 | `internal/snapshot/{skip.go,snapshot.go}`、`internal/app/{agent.go,commands.go,sessions.go}`；`TestUndoRefusesAcrossSkippedTurn`、`TestUndoRefusesStaleNewestTurn`、`TestSkipMarkerTamperIgnored` |
| F4 | 指纹加入 Go 版本、平台、全量工具表哈希、模块依赖哈希与 judge 模型名 | `internal/eval/impl.go`、`FingerprintFor`；`TestFingerprintCoversImplementation` |
| F8 | `compact.truncateToolResult` 统一 rune 计数 | `internal/compact/tiers.go`；`TestTruncateToolResultCountsRunes` |
| F9 | `worktreeUnmerged`/`worktreeDirty` git 报错返回"未知"；`/worktree off` 与对话框对未知拒绝；删聊天保留未合并/未提交/未知的 worktree 与分支 | `internal/app/{worktreestate.go,worktree.go,conversations.go,worktreedialog.go}`；`TestWorktreeRiskUnknownValues`、`TestWorktreeOffRefusesWhenGitCannotTell`、`TestDeleteChatKeepsRiskyWorktree` |
| F10 | `yy eval -repeat N` 接 `eval.Variance`，通过率方差 ≥0.10 即失败 | `internal/app/evalcli.go`；`TestEvalCLIRepeatVarianceGate` |

**复核后仍未验证**（沿用 §2）：默认 `workspace_write` 下 OS 沙箱对 F1 类命令的实际拦截（未跑真实破坏命令）；Low 完整性进程能否在 workspace 内创建 junction；`side` 运行期只读门、hooks 签名、MCP 生命周期、session 锁；eval 在非 Windows / 正常完整性环境下的差异。