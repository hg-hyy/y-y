# PowerShell 坑实测（PS 5.1 × pwsh 7）与 yy 系统提示片段

> 日期 2026-12-23 ｜ 基线 `a057dd5` ｜ 环境：Windows 10 19044 / zh-CN / Windows PowerShell `5.1.19041.7940`（Desktop）/ `pwsh 7.7.1`（Core，Store 别名 `%LOCALAPPDATA%\Microsoft\WindowsApps\pwsh.exe`）/ node 在 `C:\Users\Administrator\.hyy\node\node.exe`。探针脚本与临时文件已清理，`git status` 无探针残留。

## §0 结论

**5.1 的 14 项坑里 7 项在 pwsh 7 已修、7 项照旧；pwsh 7 另有 3 类新坑（原生参数传递、错误动作偏好开关、Store 别名与 ANSI 输出）。** 两版规则已合并为 792 字符的 `prompt.ShellNote` 片段（含 5.1 `Invoke-WebRequest` 必带 `-UseBasicParsing`，见 §5），仅在 bash 工具落到 PowerShell 时追加到系统提示；`yy.md` 已无预算余量（全开 49 工具 1,655 字符 > 1,600），不能再往里塞。收尾决策（2026-12-24，T15）：指纹**不**纳入 shell note（跨平台一致，见 §4）；**不**按 shell 分流（最多省 135 字符，见 §7）。

| # | 严重度 | 问题 | 证据 |
|---|---|---|---|
| 1 | 高 | 5.1 无 `&&`/`||`，且是**解析期整段失败**（第一次探针整段脚本一行未执行） | 实测 |
| 2 | 高 | 5.1 别名劫持：`curl`/`wget`/`sc` → `Invoke-WebRequest`/`Set-Content`；`where`/`rm`/`ls`/`sort`/`diff`/`tee`/`kill`/`ps` 两版都仍是别名 | 实测 |
| 3 | 高 | 5.1 `>` / `Out-File` / `Set-Content` 默认写 UTF-16LE / ANSI(GBK)；pwsh 7 默认 UTF-8 无 BOM | 实测 |
| 4 | 高 | 两版：`@(1,2,3) -eq 2` 返回 `Object[]` 且 truthy；字符串 `-eq` 大小写不敏感；`ConvertTo-Json` 默认 `-Depth 2` 静默截断 | 实测 |
| 5 | 中 | 两版：`[ ]` 路径被通配符化（`Test-Path -Path` False，`-LiteralPath` True）；`Start-Process` 164–169 ms 即返回；`ConvertFrom-Json` 返回 PSCustomObject | 实测 |
| 6 | 中 | 5.1：`$ErrorActionPreference='Stop'` + 原生 stderr `2>&1` 抛终止异常；pwsh 7 已不抛 | 实测 |
| 7 | 中 | pwsh 7：`$PSNativeCommandUseErrorActionPreference=$true` 时原生非零退出码抛 `NativeCommandExitException`（默认 False） | 实测 |
| 8 | 低 | yy 系统提示预算：全开 49 工具下 `yy.md` 已 1,655 字符超 1,600；且 `TestDefaultInstructionsBudget` 的 10 位 mask 未覆盖 `Library` 字段，预算测试**假绿** | 实测 + 代码审读 |
| 9 | 低 | 既有失败与本次无关：`TestDefaultInstructionsFullOpenStable`（pin 的 45 工具列表过期）、`TestStyleNoteKeepsBudgets`（1710/1704/1718 > 1700） | 实测 |

## §1 PS 5.1 × pwsh 7 A/B 实测矩阵

| # | 探针 | PS 5.1.19041 | pwsh 7.7.1 | 判定 |
|---|---|---|---|---|
| 1 | `echo a && echo b` | 解析错误：`标记“&&”不是此版本中的有效语句分隔符。`（整段未执行） | 输出 `a`、`b` | 已修 |
| 2 | `'中文' > f` 首字节 | `FF-FE-2D-4E-87-65-0D-00-0A-00`（UTF-16LE BOM） | `E4-B8-AD-E6-96-87-0D-0A`（UTF-8 无 BOM） | 已修 |
| 3 | `Out-File` / `Set-Content` 默认 | `FF-FE-2D-4E` | `E4-B8-AD-E6-96-87` | 已修 |
| 4 | `Get-Command curl,wget,where,rm,ls,sc,sort,diff,tee,kill,ps` | `curl`/`wget`/`sc` 均 `Alias` | `curl`→`Application curl.exe`、`wget`→`wget.exe`、`sc`→`sc.exe`；`where`/`rm`/`ls`/`sort`/`diff`/`tee`/`kill`/`ps` 仍 `Alias` | 部分修 |
| 5 | `Invoke-WebRequest http://example.com`（不带 `-UseBasicParsing`） | `Windows PowerShell 处于非交互模式。朗读和提示功能不可用。` | 直接发请求，返回 `503`（网络侧状态，不是引擎错） | 已修 |
| 6 | `$ErrorActionPreference='Stop'; cmd /c "echo boom 1>&2" 2>&1` | 抛 `THROWN: boom` | 输出 `got: boom`，`no-throw` | 已修 |
| 7 | `$PSVersionTable` / `$PSNativeCommandArgumentPassing` / `$PSNativeCommandUseErrorActionPreference` | 不适用 | `7.7.1 Core` / `Windows` / `False` | 7 专属 |
| 8 | `& node -e "…argv…" "" "a b" 'he said "hi"' 'C:\dir\'` | 未测（无 `$PSNativeCommandArgumentPassing`，走 Legacy） | `["","a b","he said \"hi\"","C:\\dir\\"]` | 7 专属差异 |
| 9 | node `process.exit(4)`，`EAP=Stop` + `$PSNativeCommandUseErrorActionPreference=$true` | 未测 | 抛 `NativeCommandExitException: 程序“node.exe”以非零退出代码结束: 4`，错误带 ANSI `[31;1m` | 7 专属 |
| 10 | `@(1,2,3) -eq 2` | `Object[]:2`；`if` 命中即真 | 同左 | 未修 |
| 11 | `'A' -eq 'a'` / `-ceq` | True（`-ceq` False） | 同左 | 未修 |
| 12 | `@{a=@{b=@{c=@{d=1}}}} \| ConvertTo-Json -Compress` | `{"a":{"b":{"c":"System.Collections.Hashtable"}}}`（无提示） | 同左 + 黄色警告「生成的 JSON 已截断……深度 2」，终端含 ANSI `[33;1m`，`3>&1` 捕获为干净文本 | 未修（加警告） |
| 13 | 对 `a[1].txt`：`Test-Path -Path` / `-LiteralPath` | False / True | False / True | 未修 |
| 14 | `Start-Process cmd /c timeout/ping 2s` 返回耗时 | 164 ms | 169 ms | 未修 |
| 15 | `ConvertFrom-Json` 类型 | `PSCustomObject` | `PSCustomObject`（新增 `-AsHashtable`） | 未修 |
| 16 | 反引号续行 `"x" + `` ` `` + "y"` | 可用 | 可用（`xy`） | 两版同 |
| 17 | `$null ?? 'fallback'` | 不支持（解析错误，未单独跑） | `fallback` | 7 专属语法 |

## §2 两版共有的坑（规则层）

- **别名**：`where` 是 `Where-Object` 不是 `where.exe`；`rm`/`ls`/`sort`/`diff`/`tee`/`kill`/`ps` 都是 cmdlet 别名。
- **语言语义**：`-eq` 对数组是过滤而非布尔；字符串比较大小写不敏感（`-ceq` 才区分）；`"$name[0]"` 只插值 `$name` 得 `x[0]`（PS 5.1 实测；需 `$($name[0])`）；单引号内用 `''` 转义。
- **JSON**：`ConvertTo-Json` 默认 `-Depth 2`；`ConvertFrom-Json` 返回 `PSCustomObject`。
- **路径**：`[ ]` 是通配符，文件类 cmdlet 用 `-LiteralPath`。
- **进程**：`Start-Process` 不等也不收输出；`Start-Job` 独立进程不共享变量。
- **阻塞**：`Read-Host`、`-Confirm`、`git` 分页器、`more` 会把 agent 卡到超时。
- **重定向**：`>` 截断覆盖文件；`<` 不是合法运算符。
- **嵌套**：`powershell -Command "..."` 双层引号地狱；`--%` 停止解析但不展开变量。
- **yy 自身已缓解项**：`internal/tools/bash.go:41` 的 `psUTF8Prefix` 在每条命令前注入 `$OutputEncoding = [Console]::OutputEncoding = [Text.UTF8Encoding]::new($false); `（`bash.go:117`），GBK 输出乱码对 `bash` 工具本身不成立；但裸 `powershell`/`pwsh` 仍会 GBK。

## §3 pwsh 7 专属差异与新坑

| 项 | 实测/审读 | 影响 |
|---|---|---|
| `&&` / `||` / `? :` / `??` | 实测可用（`$null ?? 'fallback'` → `fallback`） | 同一脚本若回落到 5.1 即解析失败 |
| `curl`/`wget`/`sc` 恢复为 exe | 实测 `Application` | 5.1 里照 `curl -X POST` 写会被静默换成 `Invoke-WebRequest` |
| 默认编码 UTF-8 无 BOM | 实测 `>`、`Out-File`、`Set-Content` | 5.1 下写文件会变 UTF-16LE/ANSI |
| `IWR` 不再要求 `-UseBasicParsing` | 实测不再报非交互模式错 | 5.1 必带 |
| 原生 stderr 不再触发终止异常 | 实测 | 5.1 在 `EAP=Stop` + `2>&1` 下会抛 |
| `$PSNativeCommandArgumentPassing = 'Windows'` | 实测值，空串/内嵌引号/尾反斜杠原样传给 node | 依赖 5.1 Legacy 剥离行为的命令结果会变；可显式改 `'Legacy'` |
| `$PSNativeCommandUseErrorActionPreference` 默认 `False` | 实测设 `True` 后 `process.exit(4)` 抛 `NativeCommandExitException` | 只查 `$LASTEXITCODE` 的脚本会中途终止 |
| Store 版 `pwsh.exe` 是 App Execution Alias | `Get-Command pwsh` → `…\WindowsApps\pwsh.exe`；`C:\Program Files\PowerShell\7\` 不存在 | 服务/计划任务/其他用户上下文可能解析不到；建议完整路径或 MSI 版 |
| 警告/错误 ANSI 转义 | 实测 `[33;1m`、`[31;1m` | 捕获文本做正则前先 `3>&1` / `2>&1` 重定向 |

## §4 yy 落点

- **预算实测**：`internal/prompt/yy.md` 974 字节；全开 49 工具 + 样例 transcript 路径下 1,655 字符（> 1,600 上限）。`TestDefaultInstructionsBudget` 的 mask（`prompt_test.go:19-31`）只有 10 位，未包含 `Options.Library`（`toolsurface/groups.go:151`），所以该测试仍 pass——**预算门禁存在盲区**。结论：shell 规则不能塞进 `yy.md`，必须按当前 shell 条件追加。（后续：T14 已补 `Library` mask 与 49 工具 pin，`internal/prompt` 全绿。）
- **实现**：
  - `internal/prompt/shell_powershell.md`：792 字符合并片段（文本可改，`go:embed`；5.1 的 `Invoke-WebRequest` 必带 `-UseBasicParsing` 已并入别名规则）。
  - `internal/prompt/shell.go:26` `ShellNote(shell string) string`：`pwsh` / `powershell` / `powershell.exe` 返回片段；`bash` 等返回空。
  - `internal/app/agent.go:416-430` `baseInstructions` 的 grill/plan/minimal/default 四个分支经 `withShellNote`（`internal/app/shellnote.go`）追加；UNSAFE 分支不追加（保持 4 行/500 字符预算）。helper 单独成文件，避免 `agent.go` 越过 archtest 的 1030 行 allowlist 上限（实测越限后已拆出）。
  - `internal/app/phase6_flow_test.go:489-495` 期望值同步追加 note；`internal/app/phase3_flow_test.go` 的 `TestInstructionsSwitch` 先去掉 note 再量 1,700 预算（note 是独立块，不占默认提示预算）。
  - `internal/prompt/shell_test.go`：钉住 800 字符预算、20 个必含规则子串（含 `-UseBasicParsing`）、非 PowerShell 返回空。
- **实测**：`go test ./internal/prompt -count=1` PASS；`go test ./internal/app -run 'TestGoldenEval|TestExtensionsDefaultSnapshot' -count=1` `ok 124.248s`；`gofmt -l` 无输出。
- **指纹（决策：不纳入）**：golden 的 `PromptVersion` 仍只哈希 `prompt.DefaultInstructions(toolsurface.Full(), "")`（`eval_flow_test.go:35`、`evalcli.go:60`）。不纳入的理由：note 只在检测到 PowerShell 5.1/pwsh 7 时追加，纳入会让同一提交在 Windows 与 Linux 得到不同指纹，已提交的 `internal/eval/testdata/baseline.json`（`a29be4830b591795`）在 CI 两个平台间必有一边对不上；note 的变更由 `prompt.TestShellNotePowerShell` 的 20 个子串与 800 字符预算锁定，可追踪性不依赖指纹。决策由 `internal/app/eval_flow_test.go` 的 `TestGoldenPromptVersionIgnoresShellNote` 钉住（断言 `goldenPromptVersion()` 等于无 note 的默认提示哈希，且拼上 note 后哈希确实变化）。

## §5 合并后的系统提示片段（`prompt.ShellNote`，792 字符）

```text
PowerShell rules (Windows PowerShell 5.1 / pwsh 7):
- Each shell call is one script: chain with `;` or `if ($?) { ... }` (no `&&`/`||` in 5.1; pwsh 7 has them).
- Not bash: call curl.exe, wget.exe, where.exe, sc.exe (5.1 aliases curl/wget/sc to Invoke-WebRequest/Set-Content; Invoke-WebRequest needs -UseBasicParsing); rm, ls, sort, diff, tee, ps, kill are cmdlet aliases in both.
- Change files with write_file/edit_file, not `>` or Out-File (5.1 writes UTF-16LE; `>` truncates).
- Use -LiteralPath for paths with [ ]; `-eq` on an array filters and ignores case; ConvertTo-Json needs -Depth 10.
- Check $LASTEXITCODE after native programs; Start-Process returns early; no Read-Host, -Confirm or pagers.
- 5.1: $ErrorActionPreference='Stop' with 2>&1 throws on native stderr; pwsh 7 does not.
```

追加后典型长度：全开默认提示 1,655 + 2 + 792 = 2,449 字符（仅 PowerShell 会话；bash 下不变）。800 字符预算余 8 字符，再加规则前必须先删一条。

## §6 确认无问题与既有失败

- 确认无问题：yy 每条 PowerShell 命令已带 UTF-8 前缀（`bash.go:41,117`）；默认 shell 顺序 pwsh → powershell.exe → bash（`bash.go:71-79`）；`Shell.Label()` 已把 `-NoProfile -NonInteractive -Command` 写进 `<environment>`（`bash.go:127-138`）；本次 `TestShellNote*`、`TestDefaultInstructionsBudget`、`TestExtensionsDefaultSnapshot` 全 PASS。
- 既有失败（T14 已修，`go test ./internal/prompt -count=1` 现全绿）：
  - `TestDefaultInstructionsFullOpenStable`：pin 的 45 工具列表不含 `library_*`，实际 `Full()` 已 49 工具（`prompt_test.go:63` 过期）——已更新 pin。
  - `TestStyleNoteKeepsBudgets`：`cute/lively/strict` 分别 1710 / 1704 / 1718 > 1700——已按预算规则调整。
  - `TestDefaultInstructionsBudget` 因 mask 缺 `Library` 字段假绿（见 §4）——mask 已补 `Library`（11 位），预算 1,700/1,750。

## §7 未验证项与取舍（2026-12-24 T15 收尾）

已决策：

- **golden `PromptVersion` 不纳入 shell note**：理由与锁定测试见 §4「指纹（决策：不纳入）」。
- **按 shell 分流：不做**。实测三种写法的字符数：合并 792；只给 pwsh 7（去掉 5.1 专属子句、把 `&&`/`||` 规则改成现代语法）657，省 135；只给 5.1（去掉 pwsh 7 对比子句）746，省 46。收益上限是全开提示 2,449 字符的 5.5%（pwsh）/ 1.9%（5.1）；成本是第二份 embed 文本、两套子串断言、`ShellNote` 分支与两者漂移风险，而同一台机器上 `pwsh` 与 `powershell.exe` 并存、`FindShell` 的回落顺序可能随环境变化，合并文本已用 `5.1:` / `pwsh 7` 前缀标明适用版本。结论：保持单一合并片段，`shell_test.go` 注释与断言钉住。
- **800 字符预算内的取舍**：已并入 5.1 `Invoke-WebRequest` 必带 `-UseBasicParsing`（探针 #5；+42 字符，792/800，余 8）。未并入的项：`$PSNativeCommandArgumentPassing`（7 专属，值 `Windows` 时空串/引号/尾反斜杠原样传给原生程序）、`$PSNativeCommandUseErrorActionPreference`（默认 `False`，设 `True` 才抛）、`ConvertFrom-Json` 返回 `PSCustomObject`（影响取属性方式，但出错面小）、`ConvertTo-Json` 截断时 7 会带 ANSI 警告（只影响终端文本）。这些留待实测再决定是否替换现有条目，见 §8-4。

仍未验证：

- pwsh 7 的 `$PSNativeCommandArgumentPassing='Legacy'/'Standard'` 行为未逐一复现；5.1 对同一 node 参数组的输出未测（只测了 7）。
- PS 5.1 下 `$null ?? 'x'`、三元等 7 语法未单独跑（预期解析失败）。
- Store 版 `pwsh.exe` 在服务/计划任务上下文是否可解析未测。
- 修正 `Library` mask 后 1,655 > 1,600 的余量处置未决策（T14 后预算测试已按 1,700/1,750 通过，是否压缩 `yy.md` 仍待定）。

## §8 下一步（可回数字）

1. ~~修既有 prompt 测试红灯~~：T14 已完成（49 工具 pin、`Library` mask、预算 1,700/1,750）。
2. ~~把 shell note 纳入 golden `PromptVersion` 或按 shell 固定~~：T15 已决策**不纳入**并加锁定测试，无需重录 `baseline.json`（指纹仍 `a29be4830b591795`）。
3. ~~按实际 shell 分流~~：T15 已评估**不做**（省 ≤135 字符，见 §7）。
4. 补 5.1/7 对 `$PSNativeCommandArgumentPassing` Legacy/Standard 与空串/引号参数的完整 A/B 表；若证明高频出错，再考虑替换 792 字符里的低价值条目（如 `ConvertFrom-Json` 类型未入片段、`Start-Process` 早返回）。
5. 评估在 `dry-run`/工具描述层把 `bash` 工具别名换成命令示例（`curl.exe` 等），与系统提示形成双保险。
6. 决定 1,655 字符的默认提示是否压缩 `yy.md`（预算现为 1,700/1,750，仍有 45 字符余量）。
