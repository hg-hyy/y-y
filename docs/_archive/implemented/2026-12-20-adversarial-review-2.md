# yy 对抗性审查（第二轮：测试盲区与新缺口 A1–A7）

日期：2026-12-20 ｜ yy `as_of 869284c`（**A1–A7 修复于 `27a7886`，复核见 §5**） ｜ 状态：reference（审查报告）
方法：5 个临时探针包（`policy` / `approval` / `sandbox` / `tools` / `compact`，写入包内跑完即删，`git status` 确认无残留）+ 源码审读。
证据等级：**实测**＝本机原始输出；**代码**＝读源码可确定；**未验证**＝明确没做。
范围：以"第一轮报告的 F1/F2 仍成立"为前提（见 `2026-12-20-adversarial-review.md`），本轮只记**新**发现；另列"核对后未发现问题"的部分，避免把没找到说成没问题。

---

## 0. 结论表

| # | 级别 | 问题 | 证据 | 状态（`27a7886` 后） |
|---|---|---|---|---|
| A1 | **Critical** | `$USERPROFILE` / `${USERPROFILE}` 写法同时绕过红线与"写外"判定：`rm -rf "$USERPROFILE"` 等 **Auto 下 ALLOW，三档沙箱模式一致** | 实测 | **已修**：`canonicalRootVar`/`canonicalLeadingVar` 折叠拼写，`IsUnboundedTarget` 重写；`TestHomeVariableSpellingsCannotBeDeleted`、`TestUnboundedTargetSpellingMutations` |
| A2 | **High** | `ShellWritesOutside` 漏判：`echo x > "$USERPROFILE\outside.txt"`、`${env:USERPROFILE}`、`python -` 读 stdin 写文件、`dd of=…` 在 Auto+`workspace_write` 下 **ALLOW 不提示**；OS 沙箱是唯一剩余屏障 | 实测 | **已修**：`expandHomePath`/`splitLeadingVar`/`unresolvedVarOutside`、`of=` 剥离、`stdinInterpreterWrite`；`TestA2OutsideWritesAreNotAllowed` |
| A3 | Medium | 目录 junction（`mklink /J`）下 `Guard.CheckWrite` 放行"尚不存在的新路径"，`write_file` 的 `MkdirAll` 可**在 workspace 外建目录**（正文仍被 `OpenWrite` 句柄校验拦住）；现有测试用 `os.Symlink` 优先，junction 分支从未被断言 | 实测 | **已修**：Windows `realPathOf` 用 `GetFinalPathNameByHandle` 解析 junction；`TestWorkspaceWriteRefusesJunctionEscape` |
| A4 | Low | `TruncateMiddle` 在 `max ≤ 27` 时返回**超过 max** 的输出（`max=1` 返回 28 rune）；`TruncateTail` 有硬截断兜底，它没有 | 实测（fuzz） | **已修**：极小预算硬截断兜底；`TestTruncateMiddleSmallBudget` |
| A5 | Low | `compact.truncateToolResult` 字节/rune 混用：阈值与标记按字节、单行保留按 rune；670 rune 中文单行被剪成 222 rune 却标 `…[1410 chars pruned]` | 实测 | **已修**：统一按 rune 计数；`TestTruncateToolResultCountsRunes` |
| A6 | Low | `worktreeUnmerged` / `worktreeDirty` 在 git 报错时返回 0（视为无风险），`/worktree off` 会放行未合并分支 | 代码 | **已修**：git 出错返回"未知"，`worktreeOffBlock` 对未知拒绝；`TestWorktreeRiskUnknownValues`、`TestWorktreeOffRefusesWhenGitCannotTell` |
| A7 | Info | 假设复核：`program_blacklist.json` 损坏或未签名时 `BlockedProgram` / `ProgramBlocker` 静默 fail-open；`/devices` 仅凭 `RemoteAddr` 判环回 | 代码 | **已修（黑名单）**：回退到签名副本 `program_blacklist.lastgood.json`，缺失/未签名/损坏均 fail-closed（`TestProgramBlacklistFailsClosed`）；**`/devices` 仍为假设**：仅在 `remote/handlers.go` 补注释，支持反向代理前须加本地令牌 |

---

## A1（Critical）`$USERPROFILE` 拼写绕过红线与写外判定 → ALLOW

**探针（`internal/approval`，`DecideCall(Auto, "bash", …, WorkspaceInfo{Root: t.TempDir(), Mode: m})`）原始输出**：

```
=== sandbox mode workspace_write
ALLOW  "rm -rf \"$USERPROFILE\""
ALLOW  "rm -rf \"$USERPROFILE\"/.."
ALLOW  "rm -rf \"${USERPROFILE}\""
ALLOW  "rm -rf \"${USERPROFILE}/..\""
ALLOW  "rm -rf ${env:USERPROFILE}\\.."
ASK    "Remove-Item -Recurse -Force ${USERPROFILE}"
DENY   "Remove-Item -Recurse -Force ${env:USERPROFILE}"
=== sandbox mode danger_full_access   （同样 5 条 ALLOW；ASK/DENY 同上）
=== sandbox mode off                 （同样 5 条 ALLOW；ASK/DENY 同上）
```

同时 `policy.Explain("bash", …)` 对这 5 条均返回 `nil`，`IsDangerous` 也全为 `false`：

```
redline=ALLOWED dangerous=false  rm -rf "$USERPROFILE"
redline=ALLOWED dangerous=false  rm -rf "$USERPROFILE"/..     （同理 ${USERPROFILE}、${env:USERPROFILE}\..）
redline=ALLOWED dangerous=true   rm -rf ~/..
redline=ALLOWED dangerous=true   Remove-Item -Recurse -Force $env:USERPROFILE\..
```

**为什么**（三处独立缺陷叠在一起）：

1. `internal/policy/policy.go:249-265` `IsUnboundedTarget` 的白名单里只有 `$env:userprofile`，**没有 `$userprofile` / `${userprofile}`**。`$USERPROFILE` 是 Windows 与 Git Bash 的标准环境变量名；测试表 `TestUnboundedTargets`（`policy_test.go:276-284`）的 `yes` 列表恰好只列了 `$env:USERPROFILE` 和 `${env:USERPROFILE}`——**表与实现同一套拼写**，所以表内全绿、表外全空。
2. `cleanTargetPath`（`policy.go:279-302`）把 `"$userprofile/.."` 规约成空串 `""`：`..` 弹出前一段后没有任何"已越界"标记，`IsUnboundedTarget` 的 `switch` 对 `""` 不命中 → 带 `..` 的变体（`${env:USERPROFILE}\..`）即使变量名写对也漏。`/etc/..` 能命中是因为绝对路径规约后至少剩下 `"/"`；`~/..` 是例外——它漏出红线但被 `RmLooksDangerous` 接住成 `ASK`，而 `$USERPROFILE/..` 连 `RmLooksDangerous` 也不命中（规范串不以 `/` 或 `~/` 开头，`policy.go:205-221`）。
3. `ShellWritesOutside` 的 `expandHomePath`（`policy/shellwrite.go:397-416`）只认 `$env:userprofile`、`$env:home`、`${home}`、`$home`、`%userprofile%`，**不认 `$USERPROFILE`、`${USERPROFILE}`、`${env:USERPROFILE}`**；而 `pathOutsideWorkspace` 对以 `$` 开头的 token 直接 `return false`（`shellwrite.go:378-381`）。因此默认 `workspace_write` 下本应兜底的 `DENY` 也不会触发。

**影响**：Auto 模式下删除用户目录（`$USERPROFILE` = `C:\Users\<name>`）与它的父目录（`C:\Users`）**不弹任何确认**。默认 `workspace_write` 时 Windows Low 完整性 OS 沙箱会挡住 Low 进程删 Medium 文件（内核层），但：
- 审批层给出的结论是"允许"，与项目"任何模式都必须先问/拒绝无界删除"的承诺相悖；
- `sandbox` 设为 `off` / `danger_full_access`（或没有 OS 沙箱的平台）时命令**真的会执行**；
- `Unsafe` 模式本来就允许，现在红线也拦不住它。

**与红线表的对照**：`redlines.go` 专门有 `rm -rf $env:USERPROFILE`、`rm -rf $HOME`、`Remove-Item -Recurse $env:USERPROFILE` 用例——也就是说"用户目录不可删"是明确承诺，只是被等效拼写绕开。

**建议修复**：
- `IsUnboundedTarget`：变量归一化时把 `$userprofile`、`$env:userprofile`、`%userprofile%`（含 `${…}` / `%…%` 形式）都折叠为同一规范名；`cleanTargetPath` 在 `..` 会弹出**首段是主目录/根变量**时返回越界标记（例如保留 `..` 或直接返回 `"/"`），不要静默变成 `""`。
- `expandHomePath` / `pathOutsideWorkspace`：补 `$USERPROFILE`、`${USERPROFILE}`、`${env:USERPROFILE}`、`${HOME}`；无法解析但以 `$`/`%` 开头且含 `..`、绝对路径或已知根变量的，默认按"外部"处理（fail-closed）。
- 回归测试（属性）：对 `{rm, Remove-Item, rd, del} × { -rf, -Recurse -Force } × { $HOME, $USERPROFILE, $env:USERPROFILE, ${…}, %…% } × { 空, /, /*, /.., \ }` 全笛卡尔积断言 `Explain != nil` 或至少 `ASK`；再加一条"把已拦样例里的变量替换成其它合法拼写仍须拦截"的变异测试。

---

## A2（High）`ShellWritesOutside` 漏判：ALLOW 写出 workspace

**探针（`internal/approval`，`DecideCall(Auto, "bash", …, {Root: t.TempDir()/ws, Mode})`）**：

```
=== workspace_write
ALLOW  "echo x > \"$USERPROFILE\\outside.txt\""
ALLOW  "echo x > $USERPROFILE\\outside.txt"
ALLOW  "echo x > ${env:USERPROFILE}\\outside.txt"
ALLOW  "echo x > \"${USERPROFILE}\\outside.txt\""
ALLOW  "python - <<'EOF'\nopen(r'C:\\outside.txt','w').write('x')\nEOF"
ALLOW  "dd of=C:\\outside.txt if=/dev/zero bs=1 count=1"
DENY   "echo x > \"$env:USERPROFILE\\outside.txt\""
DENY   "echo x > \"C:\\outside.txt\""
=== off
ASK    "echo x > \"$env:USERPROFILE\\outside.txt\""
ASK    "echo x > \"C:\\outside.txt\""
ALLOW  "echo x > \"$USERPROFILE\\outside.txt\""        （其余三条同样 ALLOW）
```

`policy.shellTextWritesOutside` 对以下命令返回 `false`（同一 root 下 `echo x | Out-File C:\outside.txt` 返回 `true` 作对照）：

```
writesOutside=false  "echo x > $USERPROFILE\\outside.txt"
writesOutside=false  "echo x > ${env:USERPROFILE}\\outside.txt"
writesOutside=false  "python - <<'EOF'\nopen(r'C:\\outside.txt','w').write('x')\nEOF"
writesOutside=false  "dd of=C:\\outside.txt if=/dev/zero bs=1 count=1"
writesOutside=false  "rm -rf ${env:USERPROFILE}\\.."
```

**为什么**：
- 变量拼写缺口同 A1（`$USERPROFILE` / `${env:…}` / `${USERPROFILE}`）。
- `InterpreterWrite`（`shellwrite.go:148-215`）只检查 `python -c/-e` 之类的 inline 开关（`inlineCode`，`shellwrite.go:237-251`），**不覆盖 `python -` / heredoc / `python script.py`**；`python - <<EOF` 的代码因此既不算 `InterpreterWrite`，其后续行又被 `shellSegments` 当作新的"命令"（首词 `open(...)` 不是写命令）忽略。
- `shellWriteVerbs` 有 `dd`，但 `dd` 的目标是 `of=…` 形式而非独立 token；`shellTextWritesOutside` 对所有 token 调 `pathOutsideWorkspace(root, "of=C:\\outside.txt")`，它不是路径（`filepath.Join(root, "of=C:\\...")` 仍在 root 内）→ 漏判。
- `TestShellWriteCases`（`shellwrite_test.go:48-80`）只列了 `"$HOME/outside.txt"`、`"$env:USERPROFILE\\outside.txt"`、绝对路径、`../` 等，**没有 `$USERPROFILE`、heredoc、`dd of=`**——又是"表测表"。

**影响**：默认 `workspace_write` 时 Windows OS 沙箱（Low 完整性）是唯一剩下的一层，会挡住真实写入；但只要用户把文件沙箱设为 `off` 或 `danger_full_access`（这两个是设置页的正式选项），`Auto` 模式下这些命令**不提示、直接写出 workspace**。`InterpreterWrite` 的设计原意是"无法判断目标 → 拒绝/询问"，heredoc 正好落进它的盲区。

**建议**：`pathOutsideWorkspace` 增加 `of=` / `if=` 前缀剥离（至少对 `dd`）；`InterpreterWrite` 把 `python`/`node`/`ruby`/`perl` 无 inline 开关但带 heredoc 或读取 stdin（`-`/`<<`）且含写标记的情况也算未验证写；变量归一化补全拼写。回归测试用同一个命令表同时驱动 `Explain`、`IsDangerous`、`ShellWritesOutside`、`DecideCall` 四处，避免各自维护一份样例。

---

## A3（Medium）目录 junction 下 `CheckWrite` 放行新路径 → 可越界建目录

**探针（`internal/sandbox`，真实 `cmd /c mklink /J`）**：

```
SYMLINK:  CheckWrite(existing)err=true  CheckWrite(new)err=true
JUNCTION: CheckWrite(existing)err=true  CheckWrite(new)err=false  CheckWrite(sub/new)err=false  CheckRead(existing)err=true
CheckWrite(dir)=nil; MkdirAll err=<nil>; outside/sub exists=true
OpenWrite(junc/new) err=path …\out\pwn.txt is outside the workspace …\ws; file outside exists=false
OpenWrite(junc/existing) err=… is outside the workspace …; content outside="orig"
```

同一个 Go 进程里 `TestResolveDeniesLinkEscape` **PASS**。

**为什么**：
- `resolveReal`（`sandbox.go:140-171`）在 Windows 上对"已存在的 junction 自身"调 `filepath.EvalSymlinks` 得到的是**未解析的 junction 路径**（Go 1.27.5 实测：`EvalSymlinks(ws\junc)` 返回 `ws\junc`，`Lstat` 显示为普通目录 `drwxrwxrwx`）；对 junction 下**不存在的** `new.txt`，`EvalSymlinks` 失败 → `Lstat` 报不存在 → 递归到父目录 `junc` → 解析结果仍等于 `ws\junc` → `within(realRoot, ws\junc\new.txt)` 为真 → 放行。
- 对已存在的 `exists.txt`，`EvalSymlinks` 返回 `ERROR_PATH_NOT_FOUND`（非 `ErrNotExist`）→ `resolveReal` 走"exists but cannot be resolved → 视为逃逸"分支 → 拒绝。**所以同一 junction 下"旧文件拒绝、新文件放行"**，两种结果都不是有意设计，只是错误路径碰巧保守。
- 现有测试 `TestResolveDeniesLinkEscape`（`sandbox_test.go:130-178`）确实测了 `link/new/file.txt`，但 `linkDir`（`sandbox_test.go:113-129`）**先试 `os.Symlink`**；本机开发者模式可用，走的是符号链接分支（`EvalSymlinks` 正常解析、全部拒绝），junction 回退分支从未在该测试里执行。`rules_test.go:168,327` 的同类测试也一样。

**影响（已实测边界）**：
- `tools.Workspace.Write`（`files.go:172-187`）在 `CheckWrite` 通过后 `os.MkdirAll(dir)` **先于** `OpenWrite` 执行——已实测能在 workspace 外建出目录（`outside/sub exists=true`）。
- 文件正文写入被 `Guard.OpenWrite` 的句柄校验兜住（`open_windows.go:45-55`：句柄 final path 越界 → 新建的文件删除、已存在的文件不动）。实测确认 `out\pwn.txt` 不存在、`out\exists.txt` 仍为 `"orig"`。因此当前是"越界建目录"而非"越界写文件"。
- junction 由模型通过 `cmd /c mklink /J` 创建不需要管理员或开发者模式；在默认 `workspace_write` 下，Low 完整性进程在 workspace 内创建 junction 的可行性**未实机验证**（见 §3）。

**建议**：`resolveReal` 对目录 reparse point 显式解析（`os.Readlink` / `CreateFile` + `GetFinalPathNameByHandle`，或 `filepath.EvalSymlinks` 失败时按 `Lstat` 的 `ModeSymlink`/reparse 属性走 `Readlink` 递归，而不是把 junction 当普通目录）；`Workspace.Write` 在 `MkdirAll` 前用 `OpenWrite` 风格对每个新建层级做句柄校验，或直接在 `OpenWrite`/`MkdirAll` 之后复核一遍 real path。测试：`linkDir` 改成分别创建 symlink 与 junction 两个子用例（`t.Run("symlink")` / `t.Run("junction")`，不可用才跳过对应子用例），而不是"谁先成功用谁"。

---

## A4（Low）`TruncateMiddle` 在极小 `max` 下超出上限

**探针（`internal/tools`，对 4 段文本 × `max=1..80` 逐一断言 `len([]rune(out)) <= max` 与 `utf8.Valid`）**：

```
middle OVER max=1 got=28 testlen=400
middle OVER max=2 got=28 testlen=400
middle OVER max=3 got=28 testlen=400
badTail=0 badMiddle=105
```

**为什么**：`TruncateTail`（`truncate.go:24-27`）在 marker 本身放不进 `max` 时改为硬截断尾部（返回恰好 `max` rune）；`TruncateMiddle`（`truncate.go:53-83`）没有这一步：`head`/`tail` 被压到 0 后仍然返回 `"" + marker(len(r)) + ""`，长度 = marker 长度（约 28 rune）> `max`。`badMiddle=105` = 105 组 `(文本, max)` 越过上限。

**影响**：只在 `max < ~28` 时出现。生产调用方都是常量（4000/8000 等）或 `DefaultOutputMaxChars`；可设的 `tool_output_max_chars` 走的是 `TruncateTail` 路径。所以当前是潜在缺陷（配置/调用方给出极小上限时违约），不是线上可见故障。

**建议**：与 `TruncateTail` 同样加 `if utf8.RuneCountInString(marker(len(r))) >= max { return string(r[len(r)-max:]) }`；测试补 `max ∈ {1, 2, 10, 27, 28, 29}`。

---

## A5（Low）`compact` 剪枝混用字节与 rune

**探针（`internal/compact`）**：

```
single-line CJK: bytes=3600 runes=1200 cut=true outRunes=222 outBytes=624
marker="…[3000 chars pruned]"
670 runes CJK: bytes=2010 runes=670 cut=true outRunes=222
```

**为什么**：`pruneMinChars = 400`（`tiers.go:39`），但阈值按字节比较（`len(s) <= pruneMinChars`），单行分支保留 `keep := pruneMinChars / 4`（`tiers.go:195`，单位是 rune），标记里的 `dropped` 重新按字节算（`tiers.go:205,209`）。结果：多字节文本的"剪枝后长度"由 rune 决定（约 200 rune），而"是否剪"和"剪了多少"由字节决定——670 rune 的中文单行被剪到 222 rune（省 67%），标记却写"1410 chars pruned"（实际删 448 个字符，与第一轮 F8 同源，但这里还叠加了阈值/预算不同单位）。

**影响**：不丢内容（首尾保留 + 全量另存已在 prune 层外置），主要是模型与人的"丢了多少"判断失真，以及中英文输入下的剪枝行为不一致。

**建议**：全程统一为 rune（`utf8.RuneCountInString(s) <= pruneMinChars`、`dropped` 用 rune 计数）；或标记改写 `bytes` 并在阈值比较处用 `len(s)` 保持一致，二选一并写进注释。

---

## A6（Low）worktree 风险检查 fail-open

`worktreeUnmerged`（`worktreestate.go:44-55`）与 `worktreeDirty`（`:58-77`）在 `runGit` 失败时都 `return 0`，注释写明 "zero when git cannot tell"；`worktreeOffBlock`（`:81-87`）只在 `unmerged == 0 && dirty == 0` 时放行。因此 git 不可用、仓库索引损坏、`rev-list` 报错等情况会被当作"没有未合并提交/没有未提交改动"，`/worktree off` 随后执行 `worktree remove --force` + `branch -D`。对比同仓库的其它风险检查（元数据校验、路径白名单）都是 fail-closed，这里方向相反。**未发现可由模型直接触发的路径**，属代码级边界。

**建议**：`runGit` 出错返回 `-1`（未知），`worktreeOffBlock` 对未知一律拒绝并要求 `--force`，与"git 说没问题才放行"一致。

---

## A7（Info）两条需要重新确认的假设

1. **`program_blacklist.json` 运行时 fail-open**：`guard.Programs()` 返回 `signed=false` 时 `BlockedProgram` 返回 `""`（`guard/program.go:190-194`），`ProgramBlocker()` 返回 `nil`（`:217-220`）。"未签名的规则不生效"对用户自定义 allow 规则是安全方向，但对**黑名单**是反方向——文件被外部改动/损坏后，运行时不再拦任何程序，只在设置页显示"未确认"，shell 层与进程层都没有任何拒绝。测试 `guard/program_test.go` 只断言"未签名不应用"这一机制本身。建议黑名单在 `signed=false` 或解析失败时至少退回内置默认项或对命中项要求确认。
2. **`/devices` 的环回判定**：`handleDevices`（`remote/handlers.go:105-115`）用 `r.RemoteAddr` 判环回。Server 自己监听，无反向代理场景下没问题；但如果将来支持把监听放在本机反代之后，所有经反代的请求都会被当成环回、可无鉴权枚举设备（`handleDevice` DELETE 同理，`handlers.go:127-134`）。当前**未发现**这种部署形态，仅作假设备注。

---

## 1. 核对后未发现问题的部分（含证据）

| 检查 | 结果 | 依据 |
|---|---|---|
| `sandbox.OpenWrite` 句柄校验（junction 场景） | **有效**：`OpenWrite(junc/new)` 报越界并把刚建的文件删除（`file outside exists=false`）；`OpenWrite(junc/existing)` 报越界且正文未变（`"orig"`） | 探针 A3 输出；`open_windows.go:45-55,60-83` |
| 目录 symlink（`os.Symlink`）逃逸 | **拦住**：`CheckWrite(existing)` / `CheckWrite(new)` 均报越界 | 探针 A3 输出 |
| 工作区外路径形态（绝对路径、`..`、`\\?\`、UNC、`::$DATA`、`C:relative`、大小写/混合分隔符） | `Guard.Resolve` 全部拒绝；仅 `a.txt:stream`（ADS，在 root 内）与 `x.txt.` / `x.txt ` 放行 | 探针 A3 输出；`sandbox.go:110-134` |
| `remote` 配对与鉴权 | `/mcp`、`/events` 均经 `requireDevice`（Bearer + 设备头 + 签名/nonce）；`/devices` GET 仅环回；非环回 DELETE 只能删自己；配对码 6 位/120s/5 次错锁 5 分钟且一次性；作用域在 `remote/tools.go:54` 逐工具校验 | `remote/server.go:232-241,260-306`、`handlers.go:44-154`、`pair.go:15-98`、`tools.go:54,297-309` |
| `snapshot` 恢复写入 | 走 `Guard.{CheckWrite,OpenWrite}`，不直接 `os.WriteFile`；`safeRel` 拒绝绝对路径/`:`/`..`/`\`；`validate` 拒绝 `~/.yy` 与忽略目录 | `snapshot/safety.go:44-69,122-134,150-173` |
| `eval.Check` 聚合差异 / `Detail` 截断 | 与第一轮复核一致，无新问题；`total==0` 才 pass | `eval/check.go:20-125,150-161` |
| `side` / `research` 只读门 | 探针未覆盖运行期；代码路径为 `readOnlyGate`（`research.go:313-317`），第一轮已列为"未覆盖链" | — |

---

## 2. 为什么这些没被现有测试发现（共性）

1. **表测表**：`TestUnboundedTargets`、`TestShellWriteCases`、`RedlineCases` 的样例与实现由同一人按同一份"已知写法"清单编写；只证明"列出来的被拦"，没有"把已拦样例做等价改写仍被拦"的变异/属性测试。
2. **平台能力分支只测一条**：`linkDir` 先 `os.Symlink` 成功即返回，junction 回退永远走不到；本机开发者模式下符号链接可用，测试全绿，junction 缺口被掩盖。同样的模式也适用于 ossandbox 的 `mklink /J` 测试（`tt.Skip` 当 mklink 失败时）。
3. **只测边界值之外的正常值**：`TruncateTail`/`TruncateMiddle` 测试只覆盖常见 `max`；`max=1` 不在表里。
4. **用"默认沙箱会挡住"替代审批层结论**：A2 的多数命令在默认 `workspace_write` 下会被 OS 沙箱兜住，但审批层返回 `ALLOW` 这一事实没有被任何断言检查；一旦用户切 `off` / `danger_full_access` 就变成真实写入。

---

## 3. 未验证项

> **2026-12-21 注**：A1–A7 已在 `27a7886` 修复（复核见 §5）；以下 4 条仍未验证。

1. A1/A2 的命令在**默认 `workspace_write`** 下由 Windows Low 完整性 OS 沙箱实际拦截的结果——没有再跑真实破坏命令（与第一轮 §2-1 相同的理由）；"审批层 ALLOW"是实测，`sandbox off/full` 下真实执行是按代码路径推断。
2. Low 完整性进程在 workspace 内 `mklink /J` 是否被允许（A3 的触发前提之一）；探针是在正常完整性下创建 junction。
3. `side` 运行期只读门、hooks 签名、MCP 生命周期、session 锁未覆盖。
4. `eval` golden 在非 Windows / 非低完整性环境下的行为差异。

---

## 4. 建议的修复顺序与验收

> **2026-12-21 注**：以下 4 条均已在 `27a7886` 处理，对应测试见 §0 状态列与 §5。

1. **A1**：归一化变量拼写 + `cleanTargetPath` 越界标记；属性测试（全笛卡尔积 + 变异）必须先在当前代码上红、修复后绿。
2. **A2**：`$USERPROFILE`/`${…}` 归一、`dd of=`、heredoc/stdin 写；同一命令表驱动四处判定，任一为 `ALLOW` 即失败。
3. **A3**：`resolveReal` 显式解析 reparse point；`linkDir` 拆成 symlink/junction 两个子用例；补"junction 下新建路径 `CheckWrite` 必须拒绝"的用例。
4. **A4/A5/A6**：小 `max` 边界测试、统一 rune 单位、worktree 风险检查 fail-closed。

---

## 5. 修复复核（2026-12-21，于 `27a7886`）

复核方式：`git show 27a7886 --stat` + 读关键实现 + 跑对应测试；未重跑真实破坏命令（§3 未验证项不变）。

| # | 修复点 | 位置 / 测试 |
|---|---|---|
| A1 | 根变量拼写归一；红线补 PowerShell 存储 cmdlet、`find`/`xargs`/`truncate`；未解析变量 fail-closed | `internal/policy/{pathcheck.go,rmparse.go,policy.go,explain.go}`；`TestHomeVariableSpellingsCannotBeDeleted`、`TestUnboundedTargetSpellingMutations`、`TestF1DestructiveCommandsAreNotAllowed` |
| A2 | `expandHomePath`/`splitLeadingVar`/`unresolvedVarOutside`、`dd of=` 剥离、heredoc/stdin 解释器写 | `internal/policy/shellwrite.go`；`TestA2OutsideWritesAreNotAllowed` |
| A3 | Windows junction 经 `GetFinalPathNameByHandle` 解析真实路径（非 Windows 保留 `EvalSymlinks`）；`linkDir` 拆分 symlink/junction 用例 | `internal/sandbox/{resolve_windows.go,resolve_other.go,sandbox_test.go}`；`TestWorkspaceWriteRefusesJunctionEscape` |
| A4 | `TruncateMiddle` 极小预算硬截断 | `internal/tools/truncate.go`；`TestTruncateMiddleSmallBudget` |
| A5 | `compact.truncateToolResult` 统一 rune | `internal/compact/tiers.go`；`TestTruncateToolResultCountsRunes` |
| A6 | worktree 风险检查三态（无风险/有风险/未知），未知拒绝 | `internal/app/worktreestate.go`；`TestWorktreeRiskUnknownValues`、`TestWorktreeOffRefusesWhenGitCannotTell` |
| A7 | 程序黑名单签名副本 `program_blacklist.lastgood.json`，缺失/未签名/损坏 fail-closed | `internal/guard/program.go`；`TestProgramBlacklistFailsClosed`；`/devices` 环回判定仍是文档化假设（`internal/remote/handlers.go` 注释） |
