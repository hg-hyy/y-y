# PowerShell 坑实测（PS 5.1 × pwsh 7）与 yy 系统提示片段

> 日期 2026-12-23 ｜ 基线 `a057dd5` ｜ 环境：Windows 10 19044 / zh-CN / Windows PowerShell `5.1.19041.7940`（Desktop）/ `pwsh 7.7.1`（Core，Store 别名 `%LOCALAPPDATA%\Microsoft\WindowsApps\pwsh.exe`）/ node 在 `C:\Users\Administrator\.hyy\node\node.exe`。探针脚本与临时文件已清理，`git status` 无探针残留。

## §0 结论

**5.1 的 14 项坑里 7 项在 pwsh 7 已修、7 项照旧；pwsh 7 另有 3 类新坑（原生参数传递、错误动作偏好开关、Store 别名与 ANSI 输出）。** 两版规则已合并为 750 字符的 `prompt.ShellNote` 片段，仅在 bash 工具落到 PowerShell 时追加到系统提示；`yy.md` 已无预算余量（全开 49 工具 1,655 字符 > 1,600），不能再往里塞。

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

- **预算实测**：`internal/prompt/yy.md` 974 字节；全开 49 工具 + 样例 transcript 路径下 1,655 字符（> 1,600 上限）。`TestDefaultInstructionsBudget` 的 mask（`prompt_test.go:19-31`）只有 10 位，未包含 `Options.Library`（`toolsurface/groups.go:151`），所以该测试仍 pass——**预算门禁存在盲区**。结论：shell 规则不能塞进 `yy.md`，必须按当前 shell 条件追加。
- **实现**：
  - `internal/prompt/shell_powershell.md`：750 字符合并片段（文本可改，`go:embed`）。
  - `internal/prompt/shell.go:26` `ShellNote(shell string) string`：`pwsh` / `powershell` / `powershell.exe` 返回片段；`bash` 等返回空。
  - `internal/app/agent.go:416-430` `baseInstructions` 的 grill/plan/minimal/default 四个分支经 `withShellNote`（`internal/app/shellnote.go`）追加；UNSAFE 分支不追加（保持 4 行/500 字符预算）。helper 单独成文件，避免 `agent.go` 越过 archtest 的 1030 行 allowlist 上限（实测越限后已拆出）。
  - `internal/app/phase6_flow_test.go:489-495` 期望值同步追加 note。
  - `internal/prompt/shell_test.go`：钉住 800 字符预算、19 个必含规则子串、非 PowerShell 返回空。
- **实测**：`go test ./internal/prompt -run 'TestShellNote' -count=1` PASS；`go test ./internal/app -run TestExtensionsDefaultSnapshot -count=1` `ok 2.570s`；`gofmt -l` 无输出。
- **指纹**：golden 的 `PromptVersion` 仍只哈希 `prompt.DefaultInstructions(toolsurface.Full(), "")`（`eval_flow_test.go:35`、`evalcli.go:60`），不含 shell note——Windows 上实际系统提示变了但 golden 指纹不变；是否把 note 纳入指纹需另定（跨平台指纹一致性 vs 变更可追踪）。

## §5 合并后的系统提示片段（`prompt.ShellNote`，750 字符）

```text
PowerShell rules (Windows PowerShell 5.1 / pwsh 7):
- Each shell call is one script: chain with `;` or `if ($?) { ... }` (no `&&`/`||` in 5.1; pwsh 7 has them).
- Not bash: call curl.exe, wget.exe, where.exe, sc.exe (5.1 aliases curl/wget/sc to Invoke-WebRequest/Set-Content); rm, ls, sort, diff, tee, ps, kill are cmdlet aliases in both.
- Change files with write_file/edit_file, not `>` or Out-File (5.1 writes UTF-16LE; `>` truncates).
- Use -LiteralPath for paths with [ ]; `-eq` on an array filters and ignores case; ConvertTo-Json needs -Depth 10.
- Check $LASTEXITCODE after native programs; Start-Process returns early; no Read-Host, -Confirm or pagers.
- 5.1: $ErrorActionPreference='Stop' with 2>&1 throws on native stderr; pwsh 7 does not.
```

追加后典型长度：全开默认提示 1,655 + 2 + 750 = 2,407 字符（仅 PowerShell 会话；bash 下不变）。

## §6 确认无问题与既有失败

- 确认无问题：yy 每条 PowerShell 命令已带 UTF-8 前缀（`bash.go:41,117`）；默认 shell 顺序 pwsh → powershell.exe → bash（`bash.go:71-79`）；`Shell.Label()` 已把 `-NoProfile -NonInteractive -Command` 写进 `<environment>`（`bash.go:127-138`）；本次 `TestShellNote*`、`TestDefaultInstructionsBudget`、`TestExtensionsDefaultSnapshot` 全 PASS。
- 既有失败（与本改动无关，未修）：
  - `TestDefaultInstructionsFullOpenStable`：pin 的 45 工具列表不含 `library_*`，实际 `Full()` 已 49 工具（`prompt_test.go:63` 过期）。
  - `TestStyleNoteKeepsBudgets`：`cute/lively/strict` 分别 1710 / 1704 / 1718 > 1700（`style_test.go:72`）。
  - `TestDefaultInstructionsBudget` 因 mask 缺 `Library` 字段假绿（见 §4）。

## §7 未验证项

- pwsh 7 的 `$PSNativeCommandArgumentPassing='Legacy'/'Standard'` 行为未逐一复现；5.1 对同一 node 参数组的输出未测（只测了 7）。
- PS 5.1 下 `$null ?? 'x'`、三元等 7 语法未单独跑（预期解析失败）。
- Store 版 `pwsh.exe` 在服务/计划任务上下文是否可解析未测。
- golden 指纹不含 shell note 的影响未跑 `TestGoldenEval` 验证（PromptVersion 未变，理论上不受影响）。
- 修正 `Library` mask 后的 1,600 预算是否应扩到 1,700+ 未决策。

## §8 下一步（可回数字）

1. 修既有 prompt 测试红灯：更新 `TestDefaultInstructionsFullOpenStable` 的 49 工具 pin、`TestDefaultInstructionsBudget` 补 `Library` 字段、决定 1,655 > 1,600 是扩预算还是压缩 `yy.md`。
2. 把 shell note 纳入 golden `PromptVersion`（或在 eval 中按 shell 固定）并跑 `YY_EVAL_UPDATE=1 go test ./internal/app -run TestGoldenEval -count=1`。
3. 给 `prompt.ShellNote` 按实际 shell 分流：`pwsh` 只发 7 规则、`powershell.exe` 只发 5.1 规则，进一步省 token。
4. 补 5.1/7 对 `$PSNativeCommandArgumentPassing` Legacy/Standard 与空串/引号参数的完整 A/B 表。
5. 评估在 `dry-run`/工具描述层把 `bash` 工具别名换成命令示例（`curl.exe` 等），与系统提示形成双保险。
