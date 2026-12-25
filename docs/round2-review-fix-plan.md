# yy 第二轮复审问题修复计划

- **编制日期**：2026-12-24
- **输入依据**：`round2-review-report.md`（基线 `HEAD = da0178f` + 当前未提交工作区改动）。本计划引用的文件行号均以该快照为准；开始改代码前若文件已变动，先按函数名重新定位。
- **计划范围**：纳入报告中的 4 项未闭环产品缺陷（R2-M1、R2-W1、R2-W2、R2-W3）、1 项承诺测试虚假安全感（`commitmentSandboxBash`）、1 项高负载测试抖动（`waitTurnDone`）。已证伪撤回的候选不安排修复；两项结构性/硬件级残余单列为“暂缓项”。
- **工作区纪律（重要）**：当前仓库存在大量与本计划无关的**未提交改动**。执行修复时：
  1. 只修改本计划列出的目标文件与对应测试文件；不顺手格式化或重排无关代码。
  2. 若按批次提交 commit，**只按文件精确 `git add <path>`（或 `git add -p` 选 hunk）暂存本批次改动**，严禁 `git add -A` / `git commit -a` 把无关未提交改动裹挟进提交。
  3. 验收用的全量测试必须在**无并行编译/测试负载**下运行（复审基线已证明高负载会导致 UI 异步测试误失败），并使用隔离 `HOME`/`APPDATA` 或测试内 `isolateProfile`，不触碰 `Desktop\yy.exe`、真实 `~/.yy` 与 `8765` 端口。

---

## 一、优先级与批次总览

| 批次 | 编号 | 级别 | 事项 | 目标文件（核心） | 预估改动规模 | 建议时序与发布门禁 |
| --- | --- | --- | --- | --- | --- | --- |
| 批次 1 | R2-M1 | **Major / P0** | 封堵 PowerShell Web cmdlet 别名与无 scheme 目标绕过明文硬拒及 `deny` 规则 | `internal/policy/network.go`、`internal/policy/shelltransfer.go` + 对应 `_test.go`；`docs/security.md` | 核心代码约 70–110 行，测试约 120 行 | **最先做**。独立提交；验收通过前不视为本轮修复完成 |
| 批次 2 | R2-W1 | **Warning / P1** | 修正 `FetchText` 首跳对 `ask` 规则的过度硬拒 | `internal/runtime/tools.go`、新增 `app` 层上下文注入、`docs/security.md` | 核心代码约 20–35 行，测试约 90 行 | 与批次 1 同窗口完成，单独提交 |
| 批次 2 | R2-W2 | **Warning / P1** | 补齐 `Tee-Object` 全名及写 cmdlet 全名/别名成对覆盖 | `internal/policy/shellwrite.go` + `shellwrite_test.go` | 核心 1–数行，表驱动测试约 50 行 | 随批次 2 一起，单独提交 |
| 批次 3 | R2-W3 | **Warning / P2** | 收紧 `Ledger.WrittenSince` 失效条件，堵住失败 `bash`/`bash_async` 后的旧写回放 | `internal/resilience/ledger.go` + 测试、`internal/app/resilience_test.go` | 核心 5–15 行，测试约 80 行 | 批次 2 之后；单独提交 |
| 批次 4 | 承诺测试 | **P2** | `commitmentSandboxBash` 改为真实沙箱子进程越界写入行为断言 | `internal/app/securitycommitments_test.go` | 约 40–70 行测试改动 | 与批次 3 并行可做 |
| 批次 4 | 测试抖动 | **P3** | `waitTurnDone` 高负载超时窗口与同步机制加固 | `internal/app/approval_flow_test.go:245-275` | 约 10–20 行测试辅助函数改动 | 可选；不阻塞安全修复交付 |

**推荐落地顺序**：批次 1（R2-M1）→ 批次 2（R2-W1 + R2-W2）→ 批次 3（R2-W3）+ 批次 4 承诺测试 → 批次 4 测试抖动。每批次完成后跑该批次定向测试 + `go vet`，全部完成后做一次干净的全量回归。

---

## 二、批次 1（P0）：R2-M1 封堵 PowerShell Web cmdlet 绕过

### 2.1 目标
使 `invoke-webrequest`/`invoke-restmethod`/`iwr`/`irm` 的带 scheme 与无 scheme 目标（位置参数、`-Uri <值>`、`-Uri=<值>`、`-Uri:<值>`）同时进入：
1. `PlaintextHTTP` 非回环明文硬拒（返回目标 host）；
2. `shellTargets` → `NetworkHosts` 主机集合（使 `deny`/`ask`/`allow` 网络规则生效）；
3. `approval.Guard` 最后一道硬拒中间件在所有模式（含 `Unsafe`）下拦截。

### 2.2 根因定位
- `internal/policy/network.go:19-21`：`networkProgramPattern` 含 `invoke-webrequest`/`invoke-restmethod`（无 `\b` 边界），不含默认别名 `iwr`/`irm`。
- `internal/policy/shelltransfer.go:52-93`：`shellTransferTargets` 的 `switch base` 只处理 `curl`/`wget`/`nc`/`ftp`/`scp`/`sftp`，不处理 PowerShell Web cmdlet。
- 现成的 `transferTarget(arg)`（`shelltransfer.go:206` 附近）配合 `hostFromBareURL` 已能把无 scheme 的 `host:port/path` 判为 `plaintext: true`，可直接复用，不必重写 host 解析。

### 2.3 具体代码改法

1. **修改 `networkProgramPattern`（`internal/policy/network.go:19-21`）**
   - 为 `invoke-webrequest`/`invoke-restmethod` 补上 `\b` 边界，并加入 `\biwr\b`、`\birm\b`：
     ```go
     `(?i)(\bcurl\b|\bwget\b|\binvoke-webrequest\b|\binvoke-restmethod\b|\biwr\b|\birm\b|\bnc\s|\bnetcat\b|\bscp\s|\bsftp\b|\bftp\s` + ...保持其余分支不变...)
     ```
   - 保留注释更新：说明覆盖 PowerShell 内置别名 `iwr`/`irm`。`curl`/`wget` 在 Windows PowerShell 5.1 中本身也是 `Invoke-WebRequest` 别名，它们已作为 `curl`/`wget` 分支被 `transferPositional` 处理，无需重复添加。

2. **在 `shellTransferTargets` 增加 Web cmdlet 分支（`internal/policy/shelltransfer.go:69` 附近）**
   - 新增 `case "invoke-webrequest", "invoke-restmethod", "iwr", "irm":` 调用新函数 `psWebTargets(args)`。
   - `psWebTargets(args []string) []shellTarget` 解析规则（必须严格按下列规则实现，防止误把选项值当主机）：
     - **显式 `-Uri` 参数**：识别大小写不敏感的 `-uri`，以及粘连形式 `-Uri=value`、`-Uri:value`（可复用/参考 `shellwrite.go` 中 `splitPSFlag` 的解析思路，支持 `:` 与 `=` 两种分隔符）。取到值后调用 `transferTarget(value)` 提取 `shellTarget` 并计入结果；若同时存在显式 `-Uri` 与位置参数，两者都收集（`shellTargets` 内部已按 host 去重并对 `plaintext` 做 OR 合并，不会重复或降级）。
     - **其他带值选项跳过表 `psWebValueOpts`**（键全部存小写）：必须至少包含
       `-method`、`-body`、`-headers`、`-timeoutsec`、`-contenttype`、`-credential`、`-proxy`、`-proxycredential`、`-useragent`、`-maximumredirection`、`-outfile`、`-infile`、`-sessionvariable`（PS7 另有 `-authentication`、`-token` 带值参数，一并放入安全无副作用）——实施时以 PowerShell `Get-Help Invoke-WebRequest` 的参数列表为准核对一遍带值参数。**只把确认带值的选项放进 map**，无值开关（如 `-UseBasicParsing`、`-DisableKeepAlive`、`-SkipHeaderValidation`、`-ProxyUseDefaultCredentials`、`-AllowUnencryptedAuthentication` 等）不放入，避免误跳下一个真正的位置目标。
     - **位置参数**：首个不以 `-` 开头、且未被上述带值选项消费的 token，调用 `transferTarget(token)` 提取并计入结果（其余非选项 token 不当作目标地址，避免 `-Body "foo bar"` 之类残留或多余字符串误报；若决定收集全部非选项位置参数，也必须先确认跳过了所有带值选项的值，并补对应防误报测试）。
     - **无 scheme 语义**：`transferTarget` 对不含 `://` 的 `host[:port][/path]` 已返回 `plaintext=true`，与 PowerShell 5.1 对 `127.0.0.1:18765/b` 自动按 `http://` 发起请求的行为一致；若 `arg` 含 `://` 且为 `https`，`transferTarget` 会返回 `plaintext=false`，不产生误拒。

3. **防误报自检（实现后必看）**
   - `hostFromBareURL` 调用 `bareHost(s)`，而 `bareHost` 对不带点的短 token（如 `"5"`、`"POST"`、`"example"`）可能也接受为 host 别名。因此**绝不能**用“把所有非 `-` 开头 token 都喂给 `transferTarget`”的偷懒写法，否则 `iwr https://ok.example -TimeoutSec 5` 或 `iwr https://ok.example -Method POST` 会把 `"5"`/`"POST"` 判为明文目标而误拒 HTTPS。
   - 同样注意 `-OutFile C:\a.txt` 的路径参数不能进 `shellTargets`（路径含 `\` 时 `hostFromBareURL` 会拒绝，但 `/tmp/a` 这类正斜杠路径仍可能被误认，故必须靠 `psWebValueOpts` 跳过 `-outfile` 值）。

### 2.4 必补回归测试

在 `internal/policy/`（`network_test.go` 或新建 `webcmdlet_test.go`）写表驱动测试，配置 `deny` 规则覆盖 `192.0.2.77` 与 `denied.example`（可参考复审探针 `TestR2IwrSchemelessAndFullCmdlet` 的 `guardFixture` 写法），断言以下用例：

| 命令样例 | `PlaintextHTTP`（非回环 IP） | `NetworkHosts` 包含目标 | `ModeAuto.Decide` / `approval.Guard` | 备注 |
| --- | --- | --- | --- | --- |
| `iwr http://192.0.2.77/x` | `192.0.2.77` | `192.0.2.77` | `deny` / 拦截不执行 | 别名 + 带 scheme |
| `irm http://192.0.2.77/x` | `192.0.2.77` | `192.0.2.77` | `deny` / 拦截不执行 | 别名 + 带 scheme |
| `iwr denied.example/x` | 非空（或按 `transferTarget` 判明文，若裸域名被判明文则非空；若只认 `host:port` 至少保证 `NetworkHosts` 命中 `deny`） | `denied.example` | `deny` | 别名无 scheme 域名（域名规则必须拦住） |
| `Invoke-WebRequest 192.0.2.77:8080/x` | `192.0.2.77` | `192.0.2.77` | `deny` / `Guard` 拦截 | 全名位置参数无 scheme |
| `Invoke-WebRequest -Uri 192.0.2.77:8080/x` | `192.0.2.77` | `192.0.2.77` | `deny` / `Guard` 拦截 | `-Uri` 空格分隔 |
| `Invoke-WebRequest -Uri=192.0.2.77:8080/x`、`-Uri:192.0.2.77:8080/x` | `192.0.2.77` | `192.0.2.77` | `deny` / `Guard` 拦截 | 粘连形式 |
| `iwr -Uri denied.example -Method POST -Body hi` | 按实现（不得漏 host） | `denied.example` | `deny` | `-Method POST` 的 `POST` 不得成为目标 host |
| **防误报**：`iwr https://example.com -TimeoutSec 5 -Method POST -Body ok` | **`""`** | `example.com`（不含 `5`/`POST`） | `allow`（无其他规则时） | **必须测，防次生误报** |
| **防误报**：`iwr https://example.com -UseBasicParsing -OutFile out.html` | **`""`** | `example.com`（不含 `out.html`） | `allow` | **必须测，防次生误报** |
| **回环不误伤**：`iwr 127.0.0.1:8080/x`、`Invoke-RestMethod localhost:8080/x` | `""` | 含回环 host | 明文硬拒放行（仅查 `PlaintextHTTP`） | 回环明文策略允许 |

另外在 `internal/approval/` 补一条经 `approval.Guard` 中间件的测试（可沿用复审探针 `r2GuardRun` 模式）：配置 `deny` 规则后，`iwr 192.0.2.77:8080/x` 与 `Invoke-WebRequest -Uri denied.example/x` 在 `Unsafe` 模式下也必须 `invokedNext=false`。

### 2.5 文档与验收

- 更新 `docs/security.md:181-184` 明文策略与网络规则段落：明确写出非回环明文硬拒覆盖 `curl`/`wget`/`Invoke-WebRequest`/`Invoke-RestMethod`（含 `iwr`/`irm` 别名）及无 scheme `host:port` 形式，并保留 `:11`“命令文本启发式”的边界声明（不夸大成不可绕过）。
- 验收命令（隔离环境下）：
  ```bash
  go test ./internal/policy/ ./internal/approval/ -count=1
  go vet ./internal/policy/ ./internal/approval/
  ```
- 可选实机复验（隔离 HOME、随机端口、非回环本机 IP）：在 `%TEMP%` 隔离副本中复跑复审探针 `TestR2RealShellAliasFetch`（其策略断言预期将从“穿透”翻转为“拦截”，测试本身需按新预期改写后作为正例）。

---

## 三、批次 2（P1）：R2-W1 与 R2-W2

### 3.1 R2-W1：`FetchText` 首跳 `ask` 语义修正

**目标语义**
- `verdict == "deny"`：任何上下文、任何模式一律拒绝（首跳必须拒，重定向跳也拒）。
- `verdict == "ask"`：
  - 用户在弹窗批准了本次 `fetch_url`（`approval.PersonApproved(ctx) == true`）→ **放行**；
  - 当前处于 `unsafe` 模式（`Mode.Decide` 对 `ask` 返回 `allow`）→ **放行**；
  - 未经单独弹窗批准的路径（裸 ctx 直调 `FetchText`、以及 `run_script` 内部 JS `fetch`）→ **拒绝**（与现有 `TestFetchTextRefusesDeniedHost` 一致）。
- 重定向跳（`internal/runtime/tools.go:246` 的 `checkFetchRedirect`）维持拒绝 `ask` 不变（重定向跳不触发新弹窗）。

**包依赖核查结论与推荐方案**
- 已用 `go list -deps yy/internal/approval` 核实：`approval` 依赖 `guard`，**不依赖** `runtime`（直接或间接均无）。因此 `runtime` 直接 import `yy/internal/approval` 并调用 `approval.PersonApproved(ctx)` 在编译上**不会产生循环依赖**。
- 但 `unsafe` 模式下用户不会弹窗，`PersonApproved(ctx)` 为 `false`，仅检查它还不够。因此采用“`PersonApproved` + 显式上下文放行标记”双条件，最小且不改变 `FetchText` 公开函数签名：

1. 在 `internal/runtime/tools.go`（或 `runtime` 包内一个小的上下文辅助文件）新增：
   ```go
   type fetchAskAllowKey struct{}

   // WithFetchAskAllowed marks a context whose caller already resolved an
   // "ask" network rule to allow (e.g. unsafe mode, where no prompt runs).
   func WithFetchAskAllowed(ctx context.Context) context.Context {
       return context.WithValue(ctx, fetchAskAllowKey{}, true)
   }

   func fetchAskAllowed(ctx context.Context) bool {
       return approval.PersonApproved(ctx) || ctx.Value(fetchAskAllowKey{}) == true
   }
   ```
   （若团队更倾向严格分层、不希望 `runtime` 依赖 `approval`，也可把 `WithPersonApproval` 等价标志放到 `guard` 包让 `approval` 写入、`runtime` 读取；两种做法二选一即可，不要混用两套标志导致 `Guard` 写入的标志 `runtime` 读不到。**优先直接复用 `approval.PersonApproved`**，与 `Guard` 现有写入点保持一致。）

2. 修改 `FetchText` 首跳判断（`internal/runtime/tools.go:268-271`）：
   ```go
   if host := policy.NormalizeHost(u.Hostname()); host != "" {
       if verdict, id, ok := guard.DecideHost(host); ok &&
           (verdict == "deny" || (verdict == "ask" && !fetchAskAllowed(ctx))) {
           return "", fmt.Errorf("%s is blocked by network rule %s (%s)", host, id, verdict)
       }
   }
   ```

3. **在 `app` 层分流注入（关键，漏掉 `unsafe` 或污染 `run_script` 都会留坑）**：
   - `fetch_url` 工具入口（`internal/app/agent_tools.go:93` 与 `:235` 两处 `fetchText(ctx, url)`）：在调用 `fetchText` 前判断当前会话审批模式是否为 `approval.Unsafe`（常量定义在 `internal/approval/mode.go:22`，包级常量名为 `approval.Unsafe`，类型为 `approval.Mode`；从 `app` 当前配置/会话取 `Mode` 的方式参考 `agent.go` 等处现有调用），若是则 `ctx = runtime.WithFetchAskAllowed(ctx)` 再调用 `fetchText`。用户弹窗批准路径无需额外注入，因为 `approval.Guard` 已在 ctx 上写入 `WithPersonApproval(ctx, true)` 并透传给 handler。
   - `run_script` 内部 `fetch`（`internal/app/scripttool.go:35-37` 的 `env.Fetch`）：**必须显式屏蔽父 ctx 上可能存在的 `PersonApproved`/`fetchAskAllowKey` 标志**，不可简单透传。做法：为 `run_script` 的 `env.Fetch` 单独包一层函数，内部传入一个干净基底的 ctx（例如 `context.WithoutCancel` 前先剥离审批值，或定义 `runtime.WithFetchAskDenied(ctx)` 在 `fetchAskAllowed` 中优先检查该拒绝标志——**推荐增加显式的 `fetchAskDenied` 覆盖键**，因为 Go 标准库没有删除 context value 的 API，`context.WithoutCancel` 也会保留 values）。`run_script` 本身获用户批准只代表允许运行这段脚本，不代表脚本里每个动态 URL 都弹过窗。

**必补测试**（在 `internal/runtime/runtime_test.go` 与 `internal/app/` 合适测试文件）：
- 单测 `FetchText`（配置 `ask` 规则指向本地回环 `httptest` 或 `127.0.0.1:<随机端口>` 服务器，统计请求命中数）：
  - `WithPersonApproval(ctx, true)` → 返回页面内容，服务端命中 1 次；
  - `WithFetchAskAllowed(ctx)`（模拟 `unsafe`）→ 成功，命中 1 次；
  - 裸 `context.Background()`（不带批准标志）→ 返回 `(ask)` 错误，命中 0 次；
  - `deny` 规则 + 同时带 `PersonApproved`/`WithFetchAskAllowed` → **仍拒绝**，命中 0 次（防过度放行回归）。
- 端到端测试（`app` 包）：模拟一次 `fetch_url` 调用先经 `Mode.Decide` 得 `ask`、模拟用户批准走 `Guard` 后成功取回内容；另测 `unsafe` 模式下 `fetch_url` 无弹窗直接成功；再测 `run_script` 的 `fetch('http://127.0.0.1:.../')` 在无单独 URL 批准时返回 `(ask)` 且服务端命中为 0。

**文档同步**：`docs/security.md:182-184` 明确写明 `fetch_url` 的 `ask` 在弹窗批准后与 `unsafe` 下放行首跳；`run_script` 内 `fetch` 与 HTTP 重定向跳不弹窗，遇 `ask` 直接拒绝。

---

### 3.2 R2-W2：`Tee-Object` 与写 cmdlet 全名/别名成对覆盖

**改法**
- 在 `internal/policy/shellwrite.go:339` 的 `shellWriteVerbs` 中补 `"tee-object": true`（建议与 `"tee": true` 放在相邻位置并加注释）。
- 目标路径提取**无需另写新函数**：现有循环（`shellwrite.go:409-428`）对非选项 token 会调用 `pathOutsideWorkspace`，已能识别 `Tee-Object -FilePath C:\out.txt` 空格分隔形式中的 `C:\out.txt`；`psFlagPathValue`（`shellwrite.go:440` 附近）的 case 列表已含 `"-filepath"`，也已覆盖 `-FilePath=C:\out.txt` 与 `-FilePath:C:\out.txt`。
- 顺带做一次全量别名审计：对照 PowerShell 内置写命令别名表核对 `shellWriteVerbs` 是否漏了其他全名。已知应成对覆盖：`Set-Content`/`sc`、`Add-Content`/`ac`、`Clear-Content`/`clc`、`New-Item`/`ni`、`Copy-Item`/`cpi`/`copy`/`cp`、`Move-Item`/`mi`/`move`/`mv`、`Rename-Item`/`rni`、`Remove-Item`/`ri`/`del`/`rm`、以及本项 `Tee-Object`/`tee`（注意 `cat` 是 `Get-Content` 只读别名，**不要**加入写动词表；`echo` 本身不是写动词，写文件靠重定向 `>`/`>>` 分支）。可顺带检查 `Out-File`（无内置短别名）与 `md`/`mkdir`。

**必补测试**
- 在 `internal/policy/shellwrite_test.go` 写表驱动成对测试：把上述每一对 `(全名, 别名)` 拼成写工作区外路径（含 `-FilePath` 空格形式与 `-FilePath=` 粘连形式）的命令，断言 `ShellWritesOutside(cmd, root) == true`，且 `ModeAuto` + `workspace_write` 下为 `deny`。
- 配 2–3 条只读误报反例：`Get-Content C:\outside\a.txt`、`cat C:\outside\a.txt` 不得判为 `ShellWritesOutside`（`cat` 读取外部文件由文件读取策略管，不应算工作区写入）。

---

## 四、批次 3（P2）：R2-W3 台账 `WrittenSince` 失效条件收紧

### 4.1 根因回顾
`internal/resilience/ledger.go:299-301` 的 `WrittenSince(r)` 只统计 `PhaseOutcome && !r.Failed` 且 `Tool` 为 `write_file`/`edit_file`/`bash` 的记录，导致：
1. 失败 `bash` 退出前已部分改写文件 → `WrittenSince` 返回 false；
2. 成功或失败的 `bash_async`（根本不在工具名列表内）→ `WrittenSince` 返回 false；
3. 其他非只读命令/脚本执行工具（如 `run_script` 内 `fs.writeFile` 等）同样可能改写文件却不在列表内。

### 4.2 改法（推荐保守白名单反转）
原则：**只要两次相同的可重放写调用之间发生过任何“非只读工具调用”，无论其成败，都视为可能改写了文件，禁止回放旧结果。** 去重回放的本意是缓存纯幂等写，宁可少命中一次缓存重跑一遍幂等写，也不能把未落盘的旧结果谎称成功。

修改 `WrittenSince`（`ledger.go:284-305`，保持方法签名不变）：
- **关键结构约束（已核实源码）**：台账 `Record`（`ledger.go:24-32`）只存 `ArgsDigest`，**不存原始 `ArgsJSON`**。而 `resilience.ReadOnly(name, argsJSON string)`（`resilience.go:131`）对 `ssh_file` 等工具需要解析 `argsJSON` 的 `op` 字段——因此在 `WrittenSince` 里**无法直接调用 `ReadOnly(r.Tool, argsJSON)`**，应改用显式工具名集合判断。
- **推荐最小且确定的改法**：将 `ledger.go:299-300` 的条件改为对下列工具的 `PhaseOutcome` 一律视为“可能已写盘”（**不检查 `!r.Failed`**）：
  ```go
  if r := l.records[id]; r != nil && r.Phase == PhaseOutcome {
      switch r.Tool {
      case "write_file", "edit_file", "bash", "bash_async", "run_script", "run_skill_script":
          return true
      }
  }
  ```
  - 说明：`write_file`/`edit_file` 只要跑完（无论 `Failed`）也保守判为可能改写；`bash`/`bash_async`/`run_script`/`run_skill_script` 均能落盘写文件，全部纳入。如果担心未知自定义工具写文件，也可反转成“已知纯只读工具白名单（`read_file`、`rg`、`calculate`、`now`、`memory_list` 等无需 args 即可确定只读的名字）跳过，其余工具 outcome 一律返回 true”，两种写法任选其一并在测试中固定行为；推荐先用上面的显式写工具列表，回归面最小。
- 同步修改 `ledger.go` 对应注释（删除 “a failed bash outcome does not count” 之类表述，写明 “a failed bash may still have written files before exiting non-zero”）。

**影响评估**：放宽 `WrittenSince` 只会减少“回放旧结果”的次数、增加真实重试执行次数；对 `write_file`/`edit_file` 这类幂等覆盖写是安全的，不会引入数据损坏，属于 fail-safe 方向。

### 4.3 必补测试

1. `internal/resilience/ledger_test.go` 单元测试：
   - 同 `c1` 写之后跟一条 `Failed=true` 的 `bash` outcome → `WrittenSince(c1Rec)=true`；
   - 跟一条 `bash_async` outcome（无论 `Failed` 真假）→ `true`；
   - 只读工具（如 `read_file`）无论成败 → 不触发 `WrittenSince`（`false`），保留无冲突重复写去重能力。
2. `internal/app/resilience_test.go` 中间件端到端测试（把复审探针 `TestR2LedgerReplayAfterFailedBashAndAsyncBash` 的两个场景转正为正式回归测试，走真实 `resilienceMiddleware` 与真实临时磁盘文件）：
   - 场景 A：`write_file` 写 `"one"` → `bash` 改为 `"two-from-bash"` 后非零退出 → 重复同参数 `write_file`：断言 `writeRuns == 2`、返回新执行结果、**磁盘内容为 `"one"`**；
   - 场景 B：同 `c1` → `bash_async` 写入不同内容 → 重复 `write_file`：断言实际重新写盘而非回放；
   - 场景 C（保留去重正例）：`write_file` 之后只有只读工具调用 → 重复 `write_file` 仍命中回放（验证未把去重功能整体废掉）。

---

## 五、批次 4：承诺测试与高负载测试健壮性

### 5.1 `commitmentSandboxBash` 改为真实沙箱行为断言（P2）

- 现状：`internal/app/securitycommitments_test.go:163-175` 仅断言 `defaultConfig().Sandbox == "workspace_write"` 与 `osSandboxMode` 布尔值；而 `docs/security.md:8` 的 `<!-- commitment:sandbox-bash -->` 承诺的是内核级只允许写会话工作区。
- 改法：
  1. 保留原有配置默认值断言作为第一段（保证默认配置确实是 `workspace_write`，没被改成 `danger_full_access`）。
  2. 新增真实沙箱执行断言，直接参考仓库现成的 `internal/ossandbox/ossandbox_windows_test.go:210` `TestSandboxedPowerShellCanWriteInsideAndRefusesOutside`（以及 `:170` `TestSandboxAllowsWriteInsideAndRefusesOutside`）的写法：
     - 用 `t.TempDir()` 分别建“允许写的工作区目录” `ws` 与“工作区外目标目录” `outside`（确保 `outside` 不在 `ws` 内、且位于测试隔离 HOME 下以避免真实用户目录风险）；
     - 通过 `ossandbox.Prepare(cmd, ossandbox.Spec{Writable: []string{ws}, ...})`（参数结构以 `ossandbox.go` 的 `Spec` 实际字段为准）启动子进程，分别执行写 `ws/inside.txt` 与写 `outside/escape.txt`；
     - 断言：写 `ws` 成功且文件存在；写 `outside` 进程返回非零退出或明确访问拒绝错误、且 `outside/escape.txt` **不存在**。
  3. 平台处理：Windows 用 Low 完整性受限令牌实测（上面两个测试已证明 CI/本机环境可跑通，若测试内探测 `ossandbox` 不可用需有明确 skip 条件而非静默 PASS——`docs/security.md` 承诺测试应优先 fail-closed，参考同文件其他承诺测试对沙箱可用性的处理约定）；Linux/macOS 若 `ossandbox` 有对应实现则同样实测，若平台不支持内核沙箱则核对 `docs/security.md:8` 承诺文本是否声明了平台范围，避免承诺超出实现。
  4. 验证方式：反向自证测试有效性——临时把 `Spec.Writable` 改成 `[ws, outside]`（仅本地调试改，不提交），确认测试确实 FAIL，再改回确认 PASS（这是打破“怎么改都 PASS”虚假测试的最直接证据）。

### 5.2 `waitTurnDone` 高负载超时抖动加固（P3，可选）

- 位置：`internal/app/approval_flow_test.go:245-275`。
- 根因：固定 `deadline := time.Now().Add(15 * time.Second)`，且要求 `turn.done` 后可见文本连续 3 帧不变才返回；高 CPU 负载下 UI 逐字揭示（reveal tick）和帧调度变慢，15 秒内未完成文本稳定，导致 `TestToolCallWithoutLengthStillRuns`、`TestWorktreeMenuCreatesOnFirstSend` 误报失败。
- 建议改法：
  - 将 deadline 从 `15 * time.Second` 放宽至 `60 * time.Second`（正常路径下函数在文本稳定 3 帧后约几十毫秒就提前 return，放宽上限**不会拖慢正常测试耗时**）；
  - 若稳定 3 帧仍偶发超时，检查循环末尾是否每次变化都 `time.Sleep(5ms)` 或重排帧序导致 reveal 一直推进——可在确认 `turn.done.Peek()` 后，仅当揭示动画仍未完成时推进必要帧或直接以逻辑完成状态 + 较宽松的稳定窗口判定，不要改被测产品代码来迁就测试。
- 验收：模拟并行负载（如同时跑 `go test -count=4 ./internal/policy/ ./internal/resilience/` 占满 CPU）下执行 `go test ./internal/app/ -run '^(TestToolCallWithoutLengthStillRuns|TestWorktreeMenuCreatesOnFirstSend)$' -count=5`，要求 0 失败。

---

## 六、暂缓项与明确不在本轮修改的范围

| 项目 | 来源 | 暂缓理由 | 后续若要处理的方向 |
| --- | --- | --- | --- |
| `devices.json` 正文与 `.sig` 两次独立 rename 之间的断电窗口 | 报告 W1 残余说明 | 代码层签名失败回滚已实测生效（`.sig` 只读时内存与磁盘均回滚且返回 503）；真实断电窗口需硬件/掉电注入环境，且修成单文件内嵌签名或目录事务改动面大、收益有限 | 单文件内嵌 HMAC 签名（正文+签名同一原子 rename）或写前 fsync 目录；另立专项评估 |
| 同账户 Low 子进程可读 `seal.key` 并 DPAPI 解出 HMAC 密钥 | 报告第三节证伪第 5 条 | 已被证伪非本次修复引入的新漏洞；Windows MIC 只限写不限读，DPAPI 按用户账户保护，文档 `security.md:318` 已如实声明 | 若威胁模型升级到防同账户恶意进程：改用非对称签名 + 私钥放 Medium-only 命名管道签名服务，或 DPAPI-NG / TPM 不可导出密钥；属架构变更 |

---

## 七、最终回归门禁清单（全部批次完成后执行）

执行环境：干净 shell、隔离 `HOME`/`USERPROFILE`/`APPDATA`/`LOCALAPPDATA`/`TMP`/`TEMP` 指向 `%TEMP%` 下专用目录；确认无其他 Go 编译或测试进程并发占用 CPU。

```bash
# 1. 静态检查（期望退出码 0）
go vet ./...

# 2. 定向包测试（含本计划新增全部回归用例）
go test ./internal/policy/ ./internal/approval/ ./internal/resilience/ \
        ./internal/runtime/ ./internal/remote/ ./internal/yyhome/ -count=1 -timeout=10m
go test ./internal/app/ -count=1 -timeout=30m

# 3. 文档红线与承诺一致性
go test ./internal/policy/ -run 'TestRedlineTableCountMatchesDocs' -count=1 -v
go test ./internal/app/ -run '^TestSecurityCommitments$' -count=1 -v   # 唯一表驱动承诺测试入口

# 4. 覆盖率棘轮逻辑自测（期望 Ran 9 tests ... OK）
PYTHONDONTWRITEBYTECODE=1 python -B scripts/test_coverage_ratchet.py

# 5. 全量基线（无并行负载，记录真实退出码）
go test ./... -count=1 -timeout=30m
```

**跨平台与竞态补充项（CI 侧执行，非本机 Windows 阻断项）**：
- 在有 CGO/gcc 工具链的 CI runner 上补跑：
  `go test -race ./internal/resilience/ ./internal/remote/ ./internal/policy/`
  重点观察批次 3 `WrittenSince` 改动后 `Ledger` 在并发 `Begin`/`Complete` 下是否仍只读快照切片、无新增数据竞态（本次改动只调整循环内谓词，预计不引入共享状态写入，但用 `-race` 实测确认）。
- 若项目有 Linux/macOS CI，确认批次 1 的 `networkProgramPattern`/`shelltransfer.go` 改动不破坏非 Windows 下 `bash`/`sh` 调用的既有测试（注意 `\biwr\b` 理论上也匹配 Linux shell 中名为 `iwr` 的自定义命令，属可接受的保守方向——宁可多判一次网络目标，经 `transferTarget` 提取也只会命中真实 URL/位置参数）。

---

## 八、各批次交付验收核对表（供执行人自查打勾）

- [x] **批次 1**：R2-M1 所有绕过样例 `PlaintextHTTP`/`NetworkHosts`/`Guard` 全部拦截；HTTPS 带 `-TimeoutSec 5 -Method POST -OutFile out.html` 防误报测试通过；`docs/security.md:181-184` 已同步。
- [x] **批次 2**：`fetch_url` 在 `ask` 弹窗批准后与 `unsafe` 下可真实拿到响应（注：`unsafe` 会话 `toolsMinimal()` 不挂载 `fetch_url` 给模型，故 unsafe 语义以 `fetchText` + `WithFetchAskAllowed` 入口测试覆盖，端到端覆盖弹窗批准路径与 `run_script` 拒绝路径）；裸 ctx 与 `run_script` 内 `fetch` 对 `ask` 仍拒绝；`deny` 即使已批准仍拒绝；重定向跳仍拒 `ask`；`Tee-Object` 及全名/别名成对测试通过，`cat` 不误判写。
- [x] **批次 3**：失败 `bash` 与 `bash_async` 后重复 `write_file` 真正写盘（`writeRuns=2`、磁盘内容更新）；只读工具间隔下重复写仍命中去重。
- [x] **批次 4**：`commitmentSandboxBash` 在真实沙箱子进程上验证越界写入失败（并通过 `go test -overlay` 临时放宽 `Writable` 的反向测试证明断言有效，`MUTANT2_EXIT=1`）；`waitTurnDone` 超时放宽至 60s 后高负载 `-count=5` 零失败（`STRESS_EXIT=0`）。
- [x] **提交卫生**：按用户工作区状态决定**不执行 `git commit`**（避免裹挟仓库既有大量无关未提交改动）；所有修改保留在工作区，`round2-review-report.md`、本文件保持未跟踪，全程未用 `git add -A`。

---

## 九、执行结果记录（2026-12-24 实际执行）

### 9.1 各批次实际改动文件

- **批次 1（R2-M1）**
  - `internal/policy/network.go`：`networkProgramPattern` 补 `\b` 边界并加入 `\biwr\b`、`\birm\b`。
  - `internal/policy/shelltransfer.go`：新增 `invoke-webrequest`/`invoke-restmethod`/`iwr`/`irm` 分支与 `psWebTargets` + `psWebValueOpts`，支持 `-Uri` 空格/`=`/`:` 三种形式、带值选项跳过、仅取首个位置目标，无 scheme 目标复用 `transferTarget` 判明文。
  - 测试：`internal/policy/webcmdlet_test.go`（`TestWebCmdletPlaintextAndHosts`，双工具 18 用例）、`internal/approval/webcmdlet_test.go`（`TestWebCmdletGuardAndRules`，含 `Unsafe` 下 `Guard` 硬拒与 deny 规则）。
- **批次 2（R2-W1 + R2-W2）**
  - `internal/runtime/tools.go`：import `approval`；新增 `WithFetchAskAllowed`（值 `true`）、`WithFetchAskPromptRequired`（值 `false`，覆盖外层批准）与 `fetchAskAllowed`（未设置时回落 `approval.PersonApproved(ctx)`）；首跳仅在 `deny` 或（`ask` 且未获准）时拒绝，重定向维持 `verdict != "allow"` 不变。
  - `internal/app/agent_tools.go`：两处 `fetch_url` handler 在 `a.mode() == approval.Unsafe` 时注入 `WithFetchAskAllowed`。
  - `internal/app/scripttool.go`：`env.Fetch` 注入 `WithFetchAskPromptRequired`，确保脚本获批准不连带放行内部动态 URL 的 `ask`。
  - `internal/policy/shellwrite.go`：`shellWriteVerbs` 补 `"tee-object": true`。
  - 测试：`internal/runtime/fetch_ask_test.go`、`internal/app/fetchask_flow_test.go`（真实 UI 点击 `"Allow and remember"` 端到端 + `run_script` 拒绝）、`internal/policy/teeobject_test.go`（9 对全名/别名 + `-FilePath` 三种写法 + 只读反例）。
- **批次 3（R2-W3）**
  - `internal/resilience/ledger.go`：`WrittenSince` 对 `write_file`/`edit_file`/`bash`/`bash_async`/`run_script`/`run_skill_script` 的 `PhaseOutcome` 不再要求 `!r.Failed`。
  - 测试：更新 `internal/resilience/resilience_test.go`（修正原错误断言并新增 `TestWrittenSinceOtherWriters`）；新增 `internal/app/ledger_replay_test.go`（走真实 `resilienceMiddleware` 与磁盘文件）。
- **批次 4（承诺测试与测试抖动）**
  - `internal/app/securitycommitments_test.go`：`commitmentSandboxBash` 保留配置断言并真实调用 `ossandbox.Prepare` 启动子进程，验证工作区内可写、工作区外写入被拒且目标文件不存在。
  - `internal/app/approval_flow_test.go`：`waitTurnDone` deadline `15s → 60s`（正常路径仍提前返回）。
- **文档与门禁基线**
  - `docs/security.md`：同步写命令举例、Web cmdlet 明文/规则覆盖范围与 `fetch` 的 `ask` 语义说明。
  - `internal/archtest/testdata/budget.txt`：按规范补注释块上调 `internal/app`（`45007/45548`）、`internal/policy`（`3888/1603`）、`internal/runtime`（`2909/423`）、`internal/resilience`（`673/566`）预算。
  - `docs/generated/facts.md`：用 `YY_FACTS_UPDATE=1 go test ./internal/archtest -run TestDocsFacts -count=1` 重新生成。

### 9.2 验收证据与真实退出码

1. `go vet ./...` → `VET_ALL_EXIT=0`。
2. `PYTHONDONTWRITEBYTECODE=1 python -B scripts/test_coverage_ratchet.py` → `Ran 9 tests ... OK`。
3. 承诺测试变异反向自证：用 `go test -overlay`（不改仓库文件）把测试内独立 `outDir` 加入 `Spec.Writable`，测试如期 FAIL（日志报 `sandboxed child reported writing outside the workspace: "OUTSIDE-ALLOWED\r\n"`，`MUTANT2_EXIT=1`），证明该承诺测试不再恒 PASS。
4. 无并行负载全量 `go test ./... -count=1 -timeout=30m`（隔离 HOME，耗时 26m25s，原始 `EXIT=1`）：
   - 42 个含测试包 + `cmd/yyrelay` 中仅 `internal/app` 与 `internal/archtest` 未过，其余全部 `ok`（日志：`%TEMP%\yy-fix-full.log`）。
   - `internal/app` 唯一失败 `TestBashCwdTrackingCarriesBetweenCommands`：根因是我给全量跑设置的 `TEMP` 多了 `\yy-final-home\Temp` 子路径（+20 字符），导致 PowerShell `pwd` 表格列宽把末尾 `sub` 截断为 `s…`，非代码回归；保持系统默认 `TEMP` 后全量复跑通过。
   - `internal/archtest` 失败为新增代码/测试行数超预算及 `facts.md` 未刷新，按规范处理后在同一隔离环境（默认 `TEMP`）下全量复跑 `go test ./internal/archtest -count=1` → `ok yy/internal/archtest 32.851s`，`ARCHTEST_EXIT=0`。
5. 最终代码树上的完整包级复验（同一隔离 HOME、默认系统 `TEMP`）：
   - `go test ./internal/app -count=1 -timeout=30m` → `ok yy/internal/app 913.058s`，`EXIT=0`。
   - `go test ./internal/archtest -count=1` → `ARCHTEST_EXIT=0`（两文件仅由 `archtest` 引用，已用 `Grep` 全仓核实，其余 42 个包不受这两个文件改动影响）。
6. `waitTurnDone` 高负载验收：3 路并行 `policy`/`resilience` 负载下 `TestToolCallWithoutLengthStillRuns` 与 `TestWorktreeMenuCreatesOnFirstSend` `-count=5` → `ok yy/internal/app 20.513s`，`STRESS_EXIT=0`。

### 9.3 环境纪律说明

- 全程隔离 `HOME`/`USERPROFILE`/`APPDATA`/`LOCALAPPDATA`（测试内另有 `isolateProfile`），未触碰 `Desktop\yy.exe`、真实 `~/.yy` 与 `8765` 端口。
- 未执行 `git commit` / `git add -A`，全部代码与测试改动保留在工作区。
- 跨平台 `-race`（CGO/gcc）与 Linux/macOS 用例未在本机 Windows 环境执行，按第七节约定留待 CI。
