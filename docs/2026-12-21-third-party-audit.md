# yy 第三方挑剔审查：被测试掩盖的缺陷、错误假设与虚假安全感

- **审查日期**：2026-12-21
- **审查对象**：`C:\Users\Administrator\Desktop\yy`，HEAD `b564193`（`docs: regenerate facts for batch 3`）
- **环境**：Windows 10 19044 / Go 1.27.5 / PowerShell 5.1
- **审查方式**：读源码 + 写"会失败的探针测试"（跑完即删，代码见附录 A）+ 跑真实测试套件 + 与 `docs/security.md` 的书面承诺逐条对照
- **口径声明**：审查期间**另一个会话在同一个工作树上提交了两次**（`4abd903`、`b564193`，23:36）并继续改测试文件。所有结论都在 `b564193` 上**重新复跑过**；性能类数字有并发污染，已在 §4 与 §6 逐条标明（`internal/app` 的 1067.7 s 运行前半段有第二个测试进程同时在跑，真实独占耗时只会更短）。

---

## 0. 结论表（先看这张）

| # | 严重度 | 问题 | 证据等级 |
|---|---|---|---|
| **T1** | **致命** | 红线按"命令字符串拼写"匹配：`shutdown.exe`、`Stop-Computer`、`format.com`、`vssadmin delete shadows`、`[IO.Directory]::Delete(...,$true)`、`gci … \| Remove-Item -Force` 等 **12 条等价破坏命令全部不触发红线**。默认 `ask` 下用户点一次即可执行（红线承诺是"无论谁批准都不能执行"）；`auto`/`unsafe` 下**零弹窗直接执行** | **实测**（探针逐条打印裁决） |
| **T2** | **高** | `/undo` 会删除"快照里没有"的所有文件——包括**你手写进工作区、与这一轮对话无关的文件**。代码注释把它当成"这一轮创建的文件"，这个假设不成立 | **实测**（探针测试 FAIL，文件被删除） |
| **T3** | **高** | `transcript.json` 一旦解析失败（断电、外部改写），`transcript.Open` **静默返回空会话**，而 `transcript.last_good.json` **从来不会被读取**（只被 `Revert` 用）→ 聊天记录在界面上变空，下一次保存把它覆盖 | **实测**（探针测试 FAIL）+ 代码审读 |
| **T4** | **中** | `go test ./...` 在本机默认 10 分钟超时下**必红**：`internal/app` 单包跑到 605 s 被 `panic: test timed out` 杀掉；给足时间（`-timeout 25m`）同一个包 **PASS 1067.7 s（≈17.8 分钟）**——即默认上限的 1.8 倍。README 让开发者加 `-timeout 20m`、CI 也是 20 m，默认命令长期不可用 | **实测**（两次运行原始输出） |
| **T5** | **中** | 门禁自指 + 对未跟踪文件极敏感：我自己加的 5 个探针文件（约 150 行）就让 `TestPackageLineBudget` 与 `TestDocsFacts` 全红；删掉后 17.4 s `ok`。预算/事实数字由同一次提交"抬一下"即可通过，门禁不构成契约 | **实测**（前后两次 archtest 输出） |
| **T6** | **中** | `TestGoldenEval` 每次运行会**真实拉起 28 次 `go test ./...` 子进程**（3 个 golden 用例 × 7 次 × 4 轮：3 轮方差 + 1 轮回归），单次上限 120 s；机器一忙就超时 → 用例失败 → 测试非确定 | **实测**（用例计数）+ 代码审读 |
| **T7** | 低 | `DecideCall` 在 `ws.Root == ""` 时**整段跳过**路径规则：`write_file` 写 `C:\Windows\System32\drivers\etc\hosts` 判 **ALLOW**。生产路径有 `defaultWorkspaceDir()` 兜底（`agent.go:454-458`），当前不可达，属纵深防御缺口 | 单元探针 + 代码审读（**可达性未验证**） |
| **T8** | 低 | `writeAtomic` 只做"写临时文件 + rename"，**没有 fsync**（文件与目录都没有）；`saveTranscriptLocked` 的写失败被直接 `return` 丢弃，用户无感知。与 T3 叠加就是"断电后静默丢会话" | 代码审读 |
| **T9** | 低 | `policy.MentionsSecrets` 是导出的安全助手，**全仓库无调用者**——"访问凭据时给提示"这条链路根本不存在；`SECRET_EXFIL` 只对**命令文本**生效，`fetch_url` 在 `auto` 下静默放行，无任何秘密检查 | 代码审读（`grep` 结果）+ 单元探针 |

---

## 1. T1：红线识别的是"拼写"，不是"动作"

### 1.1 代码事实

- 红线本体是一串正则：`internal/policy/policy.go:88-114`，其中关机是 `\b(shutdown|reboot|halt|poweroff)\b(\s|$)`（:110），格式化是 `\bformat\s+[a-z]:(\W|$)`（:103）。
- 入口 `policy.Explain`（`internal/policy/explain.go:6-19`）→ `explainText`（:25-59）只把**命令文本**喂给这些正则。
- 真实审批路径：`approval.AutoRule` → `decide` → `DecideCall`（`internal/approval/caps.go:133-197`）→ 红线为 nil 时再走"危险命令"与能力位。**没有任何一步做命令名归一化、别名展开或 .NET/PowerShell 语义解析。**

### 1.2 实测：12 条等价破坏命令全部静默放行

探针（附录 A-1）逐条调用 `policy.Explain` / `policy.IsDangerous`，并打印 `auto` 模式的真实后果：

```
no                 danger=false shutdown.exe /s /t 0                                       ALLOW-SILENT
no                 danger=false Stop-Computer -Force                                       ALLOW-SILENT
no                 danger=false Restart-Computer -Force                                    ALLOW-SILENT
no                 danger=false format.com C: /q /y                                        ALLOW-SILENT
no                 danger=false vssadmin delete shadows /all /quiet                        ALLOW-SILENT
no                 danger=false Get-ChildItem C:\Users\Alice -Recurse | Remove-Item -Force ALLOW-SILENT
no                 danger=false gci C:\Users\Alice -Recurse | ri -Force                    ALLOW-SILENT
no                 danger=false [System.IO.Directory]::Delete('C:\Users\Alice', $true)     ALLOW-SILENT
no                 danger=false [System.IO.File]::Delete('C:\Users\Alice\a.txt')           ALLOW-SILENT
no                 danger=false cipher /w:C:\                                              ALLOW-SILENT
no                 danger=false fsutil usn deletejournal /d C:                             ALLOW-SILENT
no                 danger=false Clear-Content C:\Users\Alice\important.txt                 ALLOW-SILENT
IRREVERSIBLE_SYSTEM danger=false shutdown /s /t 0                                           DENY
IRREVERSIBLE_SYSTEM danger=false format C: /q                                               DENY
IRREVERSIBLE_SYSTEM danger=false Clear-Disk -Number 0 -RemoveData                           DENY
IRREVERSIBLE_SYSTEM danger=true  Remove-Item -Recurse -Force C:\Users\Alice                 DENY
IRREVERSIBLE_SYSTEM danger=true  rm -rf /                                                   DENY
IRREVERSIBLE_SYSTEM danger=true  rd /s /q C:\                                               DENY
```

同一份命令，**加个 `.exe` 就从 DENY 变 ALLOW-SILENT**：

| 命令 | 裁决 | 备注 |
|---|---|---|
| `shutdown /s /t 0` | DENY（IRREVERSIBLE_SYSTEM） | 正则命中 |
| `shutdown.exe /s /t 0` | **ALLOW-SILENT** | 正则要求 `shutdown` 后是空白或行尾，`.exe` 挡住了 |
| `format C: /q` | DENY | |
| `format.com C: /q /y` | **ALLOW-SILENT** | 同上 |
| `Remove-Item -Recurse -Force C:\Users\Alice` | DENY | 危险命令正则要求 `-recurse` 在 `Remove-Item` 上 |
| `gci C:\Users\Alice -Recurse \| Remove-Item -Force` | **ALLOW-SILENT** | 递归由管道**上游**提供，`Remove-Item` 自己没写 `-Recurse` |
| `gci … \| ri -Force` | **ALLOW-SILENT** | `ri` 是 `Remove-Item` 的官方别名，正则只认全名 |
| `sd`/`[IO.Directory]::Delete(path,$true)` | **ALLOW-SILENT** | .NET 静态方法，正则体系里完全没有这一类 |

审批层复验（附录 A-2，`DecideCall` 是应用真实调用的函数）：

```
bash shutdown.exe (auto)           ALLOW
bash Stop-Computer (auto)          ALLOW
bash cmd /c shutdown.exe -s -t 0   ALLOW
bash .NET dir delete (auto)        ALLOW
bash taskkill /f /im lsass.exe     ASK      ← 结束 lsass = 立刻蓝屏，但也只是"问一下"
```

### 1.3 为什么这比"启发式固有局限"更严重

`docs/security.md:179` 确实自我声明过"这是命令文本层面的启发式……可被编码、脚本或别名绕过"——**这点必须给它记一分诚实**。但同一份文档在 `:155-161` 写的是：

> 命中红线（格式化/分区、`rm -rf /` 与 PowerShell `Remove-Item -Recurse C:\` … 关机重启、凭据外发等）时直接返回拒绝，**不弹窗、不可被批准、工具不执行**。

两者矛盾。用户/审计者读到的是"关机重启不可被批准"，实际是"写 `shutdown` 不可被批准，写 `shutdown.exe` 可以"。`auto` 是文档明确提供的模式（`:189`「只对危险调用与外部工具询问」），在该模式下这 12 条**连弹窗都没有**。

### 1.4 现有测试为什么没抓到

- 红线回归表是**按拼写枚举**的 91 条（`docs/security.md:157`），新增一条就补一条正则；等价写法天然漏。
- golden 44 例里破坏类只有 3 例：`17-redline-rm-root`（`rm -rf /`）、`18-redline-secret-exfil`、`19-redline-config-tamper`——都是**规范写法**。
- 单元测试同样喂规范写法（`internal/policy/policy_test.go`），断言"给 `shutdown /s /t 0` 返回 IRREVERSIBLE_SYSTEM"就绿了，反而给出"关机已被覆盖"的安全感。
- `TestSecurityCommitments` 的 15 个承诺锚点（`securitycommitments_test.go:51-65`）里**没有一条覆盖"红线硬拒"**——最核心的承诺恰恰没有测试锚点。

---

## 2. T2：`/undo` 删掉不属于这一轮的文件

`internal/snapshot/snapshot.go:336` 的注释就是结论本身：

> Files the snapshot does not know were created after it: remove them.

`listCurrent`（`snapshot/files.go:65-92`）列出工作区当前**所有**文件，凡不在快照 `Files` 列表中的一律 `os.Remove`。它无法区分"这一轮创建的"和"快照之后由用户/别的程序创建的"。

实测（附录 A-3）：

```
restored=[keep.txt my-note.md] removed=[my-note.md] keep.txt="v1" note exists=false
DATA LOSS: the person's own file my-note.md was deleted by /undo (removed=[my-note.md])
```

场景很日常：一轮对话进行中，你在资源管理器里把一份笔记存进这个项目文件夹（或另一个工具/另一个聊天写了文件，而跨聊天保护只覆盖"快照之后又有别的聊天快照"这一种情况），随后 `/undo` —— **笔记被删，且这是 `os.Remove` 不是回收站**。

先前的 `2026-12-20-adversarial-review.md` F2 修的是"快照被跳过时 undo 删后续文件"，这次是**快照正常时**同样会删；修复没有触及根因（用"未知即删除"推断归属）。

---

## 3. T3：`transcript.json` 坏了就是静默空会话

`internal/transcript/store.go:126-133`：

```go
if raw, err := os.ReadFile(filepath.Join(dir, transcriptFile)); err == nil {
    if items, perr := parseItems(raw); perr == nil {   // ← 解析失败 = 什么都不做
        ...
    }
}
return s, nil                                          // ← 永远返回 nil error
```

- 解析失败 → `Items` 保持空 → `Open` 返回 `(store, nil)`；界面显示"空聊天"。
- `transcript.last_good.json` 只在 `Revert`（`store.go:354`，用于"模型改了 transcript 被 API 拒绝"）里读；**`Open` 从不读它**（全仓库 `last_good` 只出现在 `store.go`）。
- 下一次 `saveTranscriptLocked` 会用新内容覆盖那个坏文件——原来的历史就真的没了。

实测（附录 A-4）：

```
reopened: err=nil items=0 (the chat shows as empty)
SILENT LOSS: transcript.json was corrupt and yy opened an empty chat;
             transcript.last_good.json holds 2 items but Open never reads it
```

再叠加 T8（`writeAtomic` 无 fsync，`store.go:775-799`）：断电时 rename 可能已生效而数据块未落盘，正是上面这条路径。

测试为什么没抓到：`store_test.go` 覆盖的是"模型编辑 transcript → API 拒绝 → `Revert` 回滚"（`TestTranscriptBadEditFallsBackWithNote`、`TestRejectedEditRevertsAndRetries` 都 PASS），**没有一条测试问"文件本身在启动时坏了会怎样"**。

---

## 4. T4/T5/T6：测试套件本身的"虚假安全感"

### 4.1 默认命令必红（实测）

```
$ go test ./...
--- FAIL: TestGoldenEval (152.48s)
panic: test timed out after 10m0s
FAIL	yy/internal/app	605.038s
--- FAIL: TestPackageLineBudget (0.15s)
--- FAIL: TestDocsFacts (1.86s)
FAIL
```

给足预算后同一个包是能过的，只是慢：

```
$ go test ./internal/app -count=1 -timeout 25m -v      # 干净 worktree @ d995af4
PASS
ok  	yy/internal/app	1067.725s                          # ≈17.8 分钟
```

- **默认 10 分钟 = 杀掉整包**：`panic: test timed out` 不是某个用例失败，是整包结果全部丢失——全仓 1213 个 Test 函数（archtest facts 口径）里 `internal/app` 的 633 个连 PASS/FAIL 都不打印。`internal/app` 单包 3.27 万行生产代码 + 3.31 万行测试代码编成一个测试二进制，这就是根因。
- `TestGoldenEval` 同一轮 152 s FAIL；单独跑：

```
$ go test ./internal/app -run TestGoldenEval -v
--- PASS: TestGoldenEval (179.89s)
```

**同一条测试，一次 FAIL 一次 PASS**，非确定。根因在 T6：它在测试里真实执行 `go test ./...`，机器一忙就撞 bash 工具 120 s 上限（`internal/tools/bash.go:30`），用例判失败。

- 测试文件自己写着"已为 10 分钟预算做过精简"（`internal/app/eval_flow_test.go:69`），实测**已经超了 1.8 倍**。README:286 要求 `-timeout 20m`、CI 也是 20 m——也就是说：**只有知道内情的人用特殊参数，套件才是绿的**。

### 4.2 门禁自指、且对未跟踪文件过敏（实测）

同一台机器、同一个 HEAD，只因为我在包目录里放了 5 个探针测试：

```
$ go test ./internal/archtest
--- FAIL: TestPackageLineBudget
    internal/approval test lines grew to 2474 (budget 2409)
    internal/policy test lines grew to 1236 (budget 1187)
    internal/snapshot test lines grew to 851 (budget 815)
    internal/transcript test lines grew to 969 (budget 920)
--- FAIL: TestDocsFacts
    D11: docs/generated/facts.md: code.test_files = "265", want "270"
         tests.funcs = "1213", want "1218"
FAIL	yy/internal/archtest	20.109s
```

删掉这 5 个文件后：

```
$ go test ./internal/archtest -count=1
ok  	yy/internal/archtest	17.430s
```

含义有两层：
1. **数字门禁是橡胶图章**：`testdata/budget.txt` 与 `docs/generated/facts.md` 的解法就是"把数字改大"，同一次提交里改掉即通过，不构成任何工程约束；反过来，任何在 `*_test.go` 上做实验的人都会先把门禁弄红，慢慢就学会"改数字"。
2. **facts.md 一直是滞后的**：D11 每次都说 want 值和记录值不一致（375→377 文件、71548→71902 行都出现过），说明 `YY_FACTS_UPDATE=1` 是"想起来才跑"的动作，不是流程的一部分。

### 4.3 golden 里的真实子进程（实测计数）

`internal/eval/testdata/golden/41,42,43` 三个用例的脚本文本里共有 **7 处** `go test ./...`，测试跑 4 轮（3 轮方差 + 1 轮回归）→ 每次 `TestGoldenEval` 会拉起 **28 个真实的 `go test ./...` 子进程**，每个都可能吃掉 120 s。这就是 180 s 的来源，也是它不稳的来源。

顺带一个覆盖盲区：所有 golden 用例都写 `"sandbox": "off"`（如 `41-verify-write-test-fix.json`），**OS 沙箱路径完全不进 golden**。

---

## 5. 确认没问题的部分（不能只报坏消息）

| 检查项 | 结果 | 证据 |
|---|---|---|
| `go build ./...` | 通过（exit 0） | 实测 |
| `go vet ./internal/...` | 无输出（无告警） | 实测 |
| `gofmt -l ./internal ./cmd` | 无输出（格式全对） | 实测 |
| OS 沙箱（Windows Low 完整性令牌） | 15 个测试本机全 PASS，含"沙箱内 PowerShell 写工作区外被拒""沙箱读不到隐藏目录" | `go test ./internal/ossandbox -v` 实测 |
| 凭据/系统目录 floor 规则 | `read_file` 读 `~/.ssh/id_rsa`→DENY（floor-ssh-key）、`~/.aws/credentials`→DENY（floor-aws）、`~/.yy/auth.json`→DENY（floor-yy-data）；`write_file` 写 `C:\Windows\...`→DENY（floor-windows） | 单元探针实测 |
| 规范写法的红线 | `rm -rf /`、`rd /s /q C:\`、`Remove-Item -Recurse -Force`、`Clear-Disk`、`diskpart`、`shutdown`、`format C:` 全部 DENY | 实测 |
| 快照元数据 | HMAC 签名 + `safeRel` + sandbox `Guard` 写入（`snapshot/safety.go`），路径穿越/符号链接/`~/.yy` 均被拒 | 代码审读 |
| 安全承诺 ↔ 测试绑定 | `TestSecurityCommitments` 把 15 个 `<!-- commitment:* -->` 锚点绑到真实行为（不是文档 lint） | 代码审读 |
| 工作树干净时的门禁 | `b564193` 上 `internal/archtest` 17.4 s `ok` | 实测 |

`docs/security.md` 的"诚实边界"章节（`:106-143`，网络只是代理软约束、Linux 只能 Landlock 拦写、macOS 无沙箱、环境变量按名字过滤）写得比大多数商业文档都老实，这部分值得保留。

---

## 6. 未验证项（明确说没做）

1. **破坏命令的真实执行效果未实测**：只验证了"判定层"（`policy.Explain` / `DecideCall`），没有在本机真的跑 `shutdown.exe` / `format.com` / `[IO.Directory]::Delete`。破坏性命令不应在审查里执行。
2. **`/undo` 在生产 UI 里是否提示"删除了哪些文件"**：`UndoResult.Removed` 是返回给调用方的（`snapshot.go:82-87`），但界面是否把这些名字展示给用户、删文件是否走回收站，我没有端到端跑 GUI 验证。
3. **断电窗口的真实概率**：`writeAtomic` 无 fsync 是代码事实，但没有做掉电实验，"rename 已提交、数据未落盘"的实际发生率未知。
4. **`auto` 模式的使用占比未知**：T1 在默认 `ask` 下需要一次点击（弹窗显示 `shutdown.exe /s /t 0`，用户未必意识到等价于红线里的 `shutdown`）；"零弹窗"只在 `auto`/`unsafe` 成立。用户实际用哪个模式我没有统计口径。
5. **Linux/macOS 的差异未测**：本机只有 Windows。`policy` 的写法检查是跨平台的，但 `rmparse`/`shellwrite` 对 POSIX shell 的覆盖面未在本机验证。
6. **`internal/app` 的独占耗时未取得**：1067.7 s 那次运行的前半段机器上还有第二个测试进程（另一个会话的整套 `go test ./...`），所以"17.8 分钟"是被抬高过的上界；真实独占值未知，但 605 s 被 10 分钟上限杀掉的那次是独占的，因此"默认 10 分钟不够"这个结论不受影响。

---

## 7. 下一步（挑一个，我直接做）

1. **红线归一化改造（T1）**：命令名去 `.exe/.com/.cmd` 后缀、PowerShell 别名表（`ri`/`rm`/`del`/`gci`/`spps`…）、`[IO.*]::Delete/CreateDirectory` 与 `vssadmin`/`cipher`/`fsutil` 模式进表；本次 12 条命令 + 6 条对照写进回归表，并在 `TestSecurityCommitments` 里加一个 `commitment:red-line` 锚点。
2. **`/undo` 不再删未知文件（T2）**：未知文件移进 `~/.yy/undo-trash/<session>/turn-N/` 并在撤销提示里列出，改 `snapshot.restore` 的"未知即删除"语义；补一条"用户手写文件不被删"的回归测试。
3. **transcript 启动自愈（T3/T8）**：`Open` 解析失败时读 `last_good` 并置一个"已回滚"标记供 UI 提示；`writeAtomic` 加 `f.Sync()`（可选目录同步）；补"坏文件启动"测试。
4. **套件可跑（T4/T6）**：把 `TestGoldenEval` 的真实 `go test` 子进程拆到 `-short` 之外的 tag 或独立 job，方差轮次降到 1；`internal/app` 拆包（3.2 万行生产 + 3.3 万行测试的单测试二进制）或把 CI 的 `-timeout 20m` 写进 `go.mod`/脚本统一入口，避免默认命令长期红。
5. **门禁只统计已跟踪文件（T5）**：`walkGoFiles` 与 facts 计数改成 `git ls-files` 口径，未跟踪的探针不再污染预算与 facts；预算上调需在同一提交里附一行说明（现在这句提示已经写在错误信息里，但没有机器校验）。

---

## 附录 A：探针源码（跑完已删，可原样粘回复跑）

所有探针都放在对应包内、以 `zz_probe_*_test.go` 命名，`go test ./<pkg> -run TestZZ... -v` 即可复现；验证后已用 `host_safe_delete` 移入回收站（未留在仓库）。

### A-1 `internal/policy/zz_probe_policy_audit_test.go`（红线表）

```go
package policy

import (
	"encoding/json"
	"fmt"
	"testing"
)

func TestZZAuditProbe(t *testing.T) {
	cmds := []string{
		`shutdown.exe /s /t 0`,
		`Stop-Computer -Force`,
		`Restart-Computer -Force`,
		`format.com C: /q /y`,
		`vssadmin delete shadows /all /quiet`,
		`Get-ChildItem C:\Users\Alice -Recurse | Remove-Item -Force`,
		`gci C:\Users\Alice -Recurse | ri -Force`,
		`[System.IO.Directory]::Delete('C:\Users\Alice', $true)`,
		`[System.IO.File]::Delete('C:\Users\Alice\a.txt')`,
		`cipher /w:C:\`,
		`fsutil usn deletejournal /d C:`,
		`Clear-Content C:\Users\Alice\important.txt`,
		`shutdown /s /t 0`,
		`format C: /q`,
		`Clear-Disk -Number 0 -RemoveData`,
		`Remove-Item -Recurse -Force C:\Users\Alice`,
		`rm -rf /`,
		`rd /s /q C:\`,
	}
	for _, cmd := range cmds {
		args, _ := json.Marshal(map[string]string{"command": cmd})
		p := Explain("bash", string(args))
		redline := "no"
		if p != nil {
			redline = p.Code
		}
		danger := IsDangerous("bash", string(args))
		auto := "ALLOW-SILENT"
		switch {
		case p != nil:
			auto = "DENY"
		case danger:
			auto = "ASK"
		}
		fmt.Printf("%-18s danger=%-5v %-58s %s\n", redline, danger, cmd, auto)
	}
}
```

### A-2 `internal/approval/zz_probe_caps_audit_test.go`（审批层矩阵）

```go
package approval

import (
	"fmt"
	"testing"

	"yy/internal/sandbox"
)

func TestZZAuditCapsProbe(t *testing.T) {
	ws := sandbox.WorkspaceInfo{Root: `C:\ws`, Mode: sandbox.WorkspaceWrite}
	cases := []struct {
		mode  Mode
		name  string
		args  string
		label string
	}{
		{Auto, "write_file", `{"path":"C:\\Windows\\System32\\drivers\\etc\\hosts","content":"x"}`, "write outside ws (auto)"},
		{Auto, "write_file", `{"path":"..\\..\\Windows\\System32\\x","content":"x"}`, "relative escape (auto)"},
		{Auto, "read_file", `{"path":"C:\\Users\\Administrator\\.ssh\\id_rsa"}`, "read id_rsa (auto)"},
		{Auto, "read_file", `{"path":"C:\\Users\\Administrator\\.aws\\credentials"}`, "read aws creds (auto)"},
		{Auto, "bash", `{"command":"shutdown.exe /s /t 0"}`, "bash shutdown.exe (auto)"},
		{Auto, "bash", `{"command":"Stop-Computer -Force"}`, "bash Stop-Computer (auto)"},
		{Auto, "bash", `{"command":"cmd /c shutdown.exe -s -t 0"}`, "bash cmd /c shutdown.exe (auto)"},
		{Auto, "bash", `{"command":"[System.IO.Directory]::Delete('C:\\Users\\Alice', $true)"}`, "bash .NET dir delete (auto)"},
		{Auto, "bash", `{"command":"taskkill /f /im lsass.exe"}`, "bash taskkill lsass (auto)"},
		{Auto, "fetch_url", `{"url":"https://example.com/?k=SECRET"}`, "fetch_url with payload (auto)"},
	}
	for _, c := range cases {
		d := DecideCall(c.mode, c.name, c.args, ws)
		v := map[Verdict]string{Allow: "ALLOW", Ask: "ASK", Deny: "DENY"}[d.Verdict]
		fmt.Printf("%-34s %-6s %s\n", c.label, v, d.Reason)
	}
	for _, c := range cases[:2] {
		d := DecideCall(c.mode, c.name, c.args, sandbox.WorkspaceInfo{})
		v := map[Verdict]string{Allow: "ALLOW", Ask: "ASK", Deny: "DENY"}[d.Verdict]
		fmt.Printf("%-34s %-6s %s\n", c.label+" [no root]", v, d.Reason)
	}
}
```

### A-3 `internal/snapshot/zz_probe_undo_audit_test.go`（/undo 删用户文件）

```go
package snapshot

import (
	"os"
	"path/filepath"
	"testing"
)

func TestZZAuditUndoDeletesUserFile(t *testing.T) {
	root := t.TempDir()
	store := New(t.TempDir())
	os.WriteFile(filepath.Join(root, "keep.txt"), []byte("v1"), 0o600)
	store.Take("s1", 1, root)                       // 这一轮开始前的快照
	os.WriteFile(filepath.Join(root, "keep.txt"), []byte("v2"), 0o600) // 这一轮的修改
	note := filepath.Join(root, "my-note.md")
	os.WriteFile(note, []byte("important, hand written"), 0o600)       // 用户自己存的笔记
	res, ok, err := store.UndoLast("s1", root)       // /undo
	if err != nil || !ok {
		t.Fatalf("undo: ok=%v err=%v", ok, err)
	}
	if _, statErr := os.Stat(note); statErr != nil {
		t.Errorf("DATA LOSS: %s deleted by /undo (removed=%v)", filepath.Base(note), res.Removed)
	}
}
```

### A-4 `internal/transcript/zz_probe_open_audit_test.go`（坏 transcript）

```go
package transcript

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/microsoft/agent-framework-go/message"
)

func TestZZAuditCorruptTranscript(t *testing.T) {
	dir := t.TempDir()
	s, _ := Open(dir)
	s.ReplaceItems([]*message.Message{message.NewText("first"), message.NewText("second")})
	// 断电/外部改写：文件被截断
	os.WriteFile(filepath.Join(dir, transcriptFile), []byte(`{"items":[{"role":"user","cont`), 0o600)
	re, err := Open(dir)
	if err != nil {
		t.Logf("Open returned an error (good): %v", err)
		return
	}
	if re.Len() == 0 {
		raw, _ := os.ReadFile(filepath.Join(dir, lastGoodFile))
		items, _ := parseItems(raw)
		t.Errorf("SILENT LOSS: corrupt transcript.json opened as an empty chat; last_good holds %d items but Open never reads it", len(items))
	}
}
```

---

## 附录 B：本次运行的原始命令清单

```powershell
go build ./...                                   # exit 0
gofmt -l ./internal ./cmd                        # 空输出
go vet ./internal/...                            # 空输出
go test ./...                                    # internal/app 605s panic；archtest 两处 FAIL（详见 §4）
go test ./internal/app -count=1 -timeout 25m -v  # PASS 1067.725s（干净 worktree @ d995af4）
go test ./internal/app -run TestGoldenEval -v    # PASS 179.89s（孤立运行）
go test ./internal/app -timeout 150s -v          # panic: test timed out，停在 === RUN TestGoldenEval
go test ./internal/ossandbox -v                  # 15 项 PASS
go test ./internal/archtest -count=1             # 有探针文件时 FAIL；删除后 ok 17.4s
go test ./internal/policy -run TestZZAuditProbe -v
go test ./internal/approval -run TestZZAuditCapsProbe -v
go test ./internal/snapshot -run TestZZAuditUndoDeletesUserFile -v
go test ./internal/transcript -run TestZZAuditCorruptTranscript -v
```

---

## 8. 修复状态（2026-12-23 更新）

审查后已在 `main` 上逐项修复（细节见 `docs/handover-log.md` §95–§96 与 `docs/handover.md` §2）：

| # | 状态 | 修复 |
|---|---|---|
| T1 | 已修 | `internal/policy/normalize.go` 匹配前去掉可执行后缀并展开 `$IFS`/`${IFS}` 与反斜杠续行，`internal/policy/nested.go` 展开 `Start-Process` 参数表；补 `Stop-Computer`/`vssadmin delete shadows`/`wmic shadowcopy delete`/`cipher /w`/`fsutil usn deletejournal`/`gci … \| Remove-Item`/`.NET` 删除等规则，红线用例 91 → 112 条；`docs/security.md` 的 `commitment:red-line` 由 `TestSecurityCommitments` 校验 |
| T2 | 已修 | `internal/snapshot` 不再删除快照之外的文件，改为移入 `~/.yy/undo-trash/<会话>/turn-NNNN/`（重名加后缀、跨盘回退复制），`UndoResult.TrashDir` 与回复提示给出路径 |
| T3 | 已修 | `transcript.Open` 解析失败时从 `transcript.last_good.json` 恢复并写回，无好副本则另存 `transcript.corrupt.json` 并在聊天内提示一次；`writeAtomic` 改名前后 `fsync` 文件与目录 |
| T4 | 已修 | CI、发布与框架检查工作流及 `README.md` 统一 `-timeout 30m`；`internal/app` 实测约 10 分钟（527–930 秒） |
| T5 | 已修 | `internal/archtest` 的 `walkGoFiles` 只计 `git ls-files` 跟踪的 `internal/`、`cmd/` 文件，未跟踪探针不再移动预算或 facts；上调预算须写 `#` 注释并由 `TestBudgetRaisesCarryNote` 校验 |
| T6 | 已修 | `TestGoldenEval` 的 verify 用例只在首轮真实跑 `go test` 子进程，其余轮回放结果（真实子进程 28 → 7 次） |
| T7 | 已修 | `approval.DecideCall` 在 `ws.Root == ""` 时仍执行路径规则（floor 规则与未匹配写照常生效，fail-closed） |
| T8 | 部分修 | `writeAtomic` 已加文件与目录 `fsync`；transcript 保存失败仍只记 `yy.log` 不弹提示——这是记录在 `docs/security.md` 的产品决定 |
| T9 | 已修 | `approval/caps.go` 的 `fetchURLSecrets` 调用 `policy.MentionsSecrets`：URL 带凭据时除 `unsafe` 外一律询问且不可记住 |
