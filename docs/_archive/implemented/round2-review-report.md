# yy 修复第二轮严格复审报告（独立第三方测试视角）

- **复审日期**：2026-12-24（Windows 11 / win32 实机）
- **复审基线**：原仓库 `HEAD = da0178f`（含修复提交 `09a3b53`、`127e1a2`）叠加当前**未提交工作区改动**。复审结束时已用 `cmp` 对 13 个核心被审文件（`policy/network.go`、`shellwrite.go`、`shelltransfer.go`、`approval/guardlists.go`、`remote/handlers.go`、`devices.go`、`runtime/tools.go`、`resilience/ledger.go`、`tools/bash.go`、`yyhome/yyhome.go`、`app/securitycommitments_test.go`、`app/resilience.go`、`scripts/coverage_ratchet.py`）逐一比对，与复审快照**零漂移**。
- **只读与安全边界**：原仓库产品代码、测试与配置**零修改**；所有对抗探针只写入隔离副本 `%TEMP%\yy-audit-r2`，并在独立隔离的 `HOME`/`USERPROFILE`/`APPDATA`/`LOCALAPPDATA`/`TEMP` 下运行。全程未触碰 `Desktop\yy.exe`、真实 `~/.yy` 数据与 `8765` 端口（本地 HTTP 验证仅用随机回环端口或临时监听器 `18765`/`18766`）。
- **交付文件说明**：第一轮生成的 `审查报告.md` 在本轮开始核查时已不在仓库根目录（非本轮删除或移动）。本报告写入新文件 `round2-review-report.md`（原根目录 `复审报告.md`），不覆盖任何已有文件。
- **证据留档**：统一实测输出日志位于 `C:\Users\Administrator\AppData\Local\Temp\yy-r2-evidence-all.log`（24,948 字节）；纯净基线全量测试日志位于同目录 `yy-r2-full.log`。

---

## 一、复审结论摘要

1. **第一轮 14 项 M/W/S 问题：10 项已完全修复并实测通过，4 项主体修复但留有残余通道或副作用。**
   - 完全修复（实测通过）：M1（IPv6）、M2（SSH 主机/别名归一化）、M4（环回管理混淆代理）、W1（设备落盘假成功/配对码烧毁）、W2（低完整性配置与 hooks 静默失效）、W5（浮点取模）、W6（超时乘法溢出）、S1（熔断器并发探测）、S3（截断切断 UTF-8）、S4（会话 ID 路径校验）。
   - 部分修复（存在残余，详见第二节与第三节）：**M3**（无 scheme 明文传输只覆盖了 curl/wget 系，未覆盖 PowerShell Web cmdlet）、**W3**（漏 `Tee-Object` 全名）、**W4**（`deny` 首跳已拦住，但把 `ask` 也过度硬拒）、**S2**（只把成功 `bash` 计入 `WrittenSince`）。
2. **新发现产品缺陷：0 项 Critical、1 项 Major、3 项 Warning。**
   - **R2-M1（Major）**：PowerShell 原生 Web cmdlet 的别名（`iwr`/`irm`）及全名的**无 scheme** 目标（位置参数或 `-Uri`）同时绕过明文 HTTP 全模式硬拒与 `deny` 网络域名/IP 规则；`Auto` 模式下连弹窗都不弹（`autoVerdict=allow`、`Guard` 放行执行），已用真实 PowerShell 发出明文请求并收到 200 响应闭环证实。
   - **R2-W1（Warning）**：W4 修复过度拦截——网络规则为 `ask` 时，即使用户已在弹窗批准（`WithPersonApproval=true`）或在 `unsafe` 模式（`Mode.Decide` 返回 `allow`），`fetch_url`/`FetchText` 仍直接报错拒绝，与文档和 `guardListDecision` 语义矛盾。
   - **R2-W2（Warning）**：`ShellWritesOutside` 漏识别 PowerShell 全名 `Tee-Object`（只有别名 `tee`），写工作区外目标时 `auto` 模式直接 `allow`。
   - **R2-W3（Warning）**：S2 修复残余——失败的 `bash` 若退出前已部分写入文件（以及成功的 `bash_async`），不计入 `WrittenSince`，导致 10 分钟去重窗口内重复的 `write_file` 被台账**静默回放旧结果而不真正写盘**，模型被告知成功但磁盘仍是旧内容。
3. **虚假安全感与文档整改：大部分已落实，1 项承诺测试仍为配置布尔断言。**
   - 已落实：README 红线数改为 112 且 `TestRedlineTableCountMatchesDocs` 实测 PASS；`git-readonly`/`worktree-merge`/`hunk-undo` 改为真实行为测试、`remote-token-hash` 增加磁盘重载断言、`pii-egress` 新增行为测试（在全量基线中均通过）；覆盖率棘轮对缺失包默认失败（仅白名单豁免）并新增 9 个 Python 单测（实测 9/9 OK）且已挂入 CI；`docs/security.md` 网络规则与低完整性章节已同步更新。
   - 未落实：`commitment:sandbox-bash` 对应的 `commitmentSandboxBash`（`internal/app/securitycommitments_test.go:163-175`）仍只断言默认配置字符串和 `osSandboxMode` 布尔值，并未真正启动低完整性沙箱进程验证越界写入被内核拒绝。
4. **基线健康度**：`go vet ./...` 真实退出码 `0`；纯净快照全量 `go test ./... -count=1 -timeout=30m -coverprofile=...` 终态为 **`EXIT=1`**（仅 `internal/app` 的 2 项 UI 异步回合测试在本机并行高负载下超时，无并行隔离重跑 `-count=3` 全部通过，已按证伪门禁撤回为修复回归，见第四节）。

---

## 二、逐项修复核验与本轮新发现

### 2.1 第一轮问题逐项核验表

| 原编号 | 状态 | 本轮实测 / 核查证据（均在隔离副本真实执行） |
| --- | --- | --- |
| **M1** IPv6 URL 漏提与归一化 | ✅ 已修复 | `curl http://[2001:db8::1]/x` → `pt="2001:db8::1" auto=deny guardExec=false`；展开式 `[2001:0db8:0:0:0:0:0:1]:8080`、IPv4-mapped `[::FFFF:192.0.2.55]`（归一为 `192.0.2.55`）、带 zone 的 `[fe80::1%25Ethernet0]` 全部命中明文硬拒；`https://[2001:db8::1]/x` 命中 `deny-v6` 网络规则（`auto=deny`）。userinfo 混淆 `https://denied.example@allowed-looking.test/` 正确识别真实主机为 `allowed-looking.test`。 |
| **M2** SSH 主机/别名绕过网络规则 | ✅ 已修复 | `alice@denied.example:2222` → `hosts=[denied.example] auto=deny guardExec=false`；SSH config 别名 `myalias` → `hosts=[myalias real-denied.example]` 命中 `deny-real`；通配别名 `foo.glob.test`、大小写/尾点/IPv6 `[2001:db8::1]:2222` 均与 `resolveSSH` 实际拨号目标一致。策略与 `tools/ssh.go` 共用 `policy.SSHConfigFor`，`ssh` 工具走 Go `net.Dialer` 直连而非 `ssh.exe`，`Match` 块两侧均不展开、无分叉。 |
| **M3** 省略 scheme 的明文 curl | ⚠️ 部分修复 | `curl 192.0.2.77:8080/x`、`curl -sL denied.example`、`curl -o out.txt denied.example` 均 `PlaintextHTTP` 非空、`auto=deny`、`guardExec=false`；`curl.exe` 全路径与 `cmd /c curl` 包装也拦截。**但 PowerShell `Invoke-WebRequest`/`Invoke-RestMethod` 的无 scheme 目标与别名 `iwr`/`irm` 全形态未覆盖，见 R2-M1。** |
| **M4** 环回管理接口混淆代理 | ✅ 已修复 | 无 `X-YY-Admin` 头 GET/DELETE `/devices` → `403`，带头 GET → `200`；伪造非环回 `RemoteAddr` 即使带管理令牌也 `403`。**真实 Low 受限令牌子进程 + ForceTLS HTTPS** 下无令牌 GET/DELETE 均 `403`，且设备吊销后 `tokenStillValidOnDisk=true`（重载磁盘仍有效）。令牌仅在内存、32 字节随机数、常量时间比较，`docs/security.md` 已补充说明。 |
| **W1** 设备库写盘假成功 / 配对码烧毁 | ✅ 已修复 | `devices.json` 只读时 `Revoke`/`SetScopes` 返回 error，HTTP DELETE 返回 `503`，内存与重载磁盘均不变（`reloadScopes=[read chat]`）；**仅 `.sig` 只读**时正文 rename 成功后签名失败，回滚生效（`httpDel=503`、`reloadTampered=false`、内存 `tokenInMem=true`）。配对时目录不可写返回 `503` 并释放占位码，恢复可写后**同一配对码重试 `retrySameCode=200`** 成功。残余说明：正文与 `.sig` 是两次独立原子 rename，两次 rename 之间的真实断电窗口未做硬件断电注入测试（代码层签名失败回滚已验证）。 |
| **W2** 低完整性配置/hooks 静默回退 | ✅ 已修复 | 真实 Low 受限令牌子进程实测：复制来的 `config.json` 在新 Low 配置档下 `VerifyFile=true`、`hooks.Load().PreTool="exit 1"`、`pending=false`，原有配置与 hooks 不再静默失效（`seedSealKey` 生效）。关于共享 `seal.key` 的安全推演已按证伪门禁撤回（见第四节第 5 条）。 |
| **W3** PowerShell 写命令别名绕过 | ⚠️ 部分修复 | `sc`、`ri`、`del`、`ac`、`ni` 及嵌套 `powershell -c "sc ..."`、`$env:TEMP\..\..\..` 路径在 `workspace_write` 下均 `so=true autoWS=deny`。**但全名 `Tee-Object -FilePath ...` 漏识别（`so=false autoWS=allow`），见 R2-W2。** |
| **W4** `FetchText` 首跳不查网络规则 | ⚠️ 已修复但引入副作用 | `deny` 规则下 `FetchText` 返回 `err=127.0.0.1 is blocked by network rule deny-lb (deny)` 且读不到 body；`run_script` 的 JS `fetch(...)` 端到端实测报错 `script error: GoError: ... (deny)`、`newServerHits=0`。**副作用：首跳判断条件为 `verdict != "allow"`，把 `ask` 也硬拒，用户弹窗批准后与 `unsafe` 下均被误拦，见 R2-W1。** |
| **W5** `Eval` 取模异常 | ✅ 已修复 | 改用 `math.Mod`（`runtime/tools.go:137-139`），实测 `5.5%2=1.5`、`10%1.5=1`、`10%0.5=0`、`-5.5%2=-1.5`、`5%-2=1`、`0%0.5=0` 均正确，`10/0` 返回 `division by zero` 无 panic。 |
| **W6** `TimeoutFromSeconds` 溢出 | ✅ 已修复 | 乘法前先按整数比较 `MaxTimeout/time.Second` 上限（`tools/bash.go:42-50`），实测 `0`、`-1` → `2m0s`，`1800`、`1801`、`MaxInt32`、`MaxInt64 (9223372036854775807)` 全部返回 `30m0s`，无负值或溢出。 |
| **S1** 熔断器冷却并发探测击穿 | ✅ 已修复 | 实测 `duringOpen=false firstTrial=true concurrentAdditionalAllowed=0`（20 并发额外放行数为 0）；探测失败立即重开（`failReopens=true`），探测悬挂超时一轮冷却后可放新探测（`probeAfterTimeout=true`）。 |
| **S2** 台账重复写回放与 bash 改写冲突 | ⚠️ 部分修复 | 成功的 `bash` 已计入（`WrittenSince=true`）；但**失败 `bash`（部分写入）与成功 `bash_async` 后仍 `WrittenSince=false`**，并通过 `resilienceMiddleware` 端到端复现了旧 `write_file` 结果被静默回放、文件未恢复，见 R2-W3。 |
| **S3** 截断切断 UTF-8 | ✅ 已修复 | 长中文页面截断输出实测 `byteLen=6013`（6000 正文 + 后缀）、`validUTF8=true`，不再产出半截汉字乱码。 |
| **S4** 会话 ID 路径遍历 | ✅ 已修复 | 新增 `transcript.ValidSessionID`/`SessionDir` 入口校验并接入 `scripttool.go` 与 `chattool_read.go`。实测 `""`、`"."`、`".."`、`"../evil"`、`"..\\evil"`、`"a/b"`、`"a\\b"`、`"C:x"`、`"C:\\evil"` 全部 `ValidSessionID=false` 且 `SessionDir` 返回 error；合法 `"ok-123_abc"` 正常通过。 |

### 2.2 测试、CI 与文档“虚假安全感”核验表

| 检查项 | 状态 | 证据与说明 |
| --- | --- | --- |
| 红线计数文档不一致（111 vs 112） | ✅ 已修复 | `README.md:45,82` 均为 `112`，新增 `internal/policy/policy_test.go:19` `TestRedlineTableCountMatchesDocs` 实测 `PASS`。 |
| 承诺测试只查表/字符串（`git-readonly`、`worktree-merge`、`hunk-undo`） | ✅ 已修复 | `securitycommitments_test.go` 中对应函数已改为真实 git 操作、合并冲突与 hunk 撤销的行为断言；在纯净基线全量 `internal/app` 运行中通过（该包仅 2 个无关 UI 测试失败）。 |
| `remote-token-hash` 未验证持久化 | ✅ 已修复 | 已加入写入后从磁盘重载校验的断言，并在基线运行中通过。 |
| 覆盖率棘轮对缺失基线包静默放行 | ✅ 已修复 | `coverage_ratchet.py` 未提交改动使缺失包默认失败（仅 `MISSING_ALLOWED = {"yy/cmd/yy"}` 豁免），新增 `scripts/test_coverage_ratchet.py` 与 `.github/workflows/ci.yml` 步骤。`python -B scripts/test_coverage_ratchet.py` 实测 **Ran 9 tests ... OK**。 |
| `commitmentSandboxBash` 承诺测试 | ❌ 未改（残余） | `internal/app/securitycommitments_test.go:163-175` 仍只检查 `defaultConfig().Sandbox == "workspace_write"`、`(config{}).sandboxMode()` 和 `a.osSandboxMode(...)` 的布尔返回值。该测试即使沙箱进程边界失效也照样 PASS，与 `docs/security.md:8` `<!-- commitment:sandbox-bash -->` 标记的“内核只允许写会话工作区”强度不对等（注：仓库 `internal/ossandbox` 包有其他独立沙箱测试，但这条承诺绑定测试本身仍是配置断言）。 |
| 安全文档同步 | 大部分已同步 | `docs/security.md:122,182-184,318,490` 已补充 IPv6/SSH 别名/裸主机网络匹配、`fetchText` 首跳查规则、Low 配置档共享 `seal.key` 原因与环回 `X-YY-Admin` 令牌。未同步项：`:184` 明文策略仍笼统写“联网 shell 命令”，未反映 PowerShell Web cmdlet 无 scheme 参数解析缺失（R2-M1 修复后应补齐并配行为测试）；`FetchText` 首跳 `ask` 语义文档与实现互相矛盾（R2-W1）。 |

---

### 2.3 本轮新发现（产品代码缺陷）

#### R2-M1（Major）PowerShell `Invoke-WebRequest`/`Invoke-RestMethod` 别名及无 scheme 参数绕过明文 HTTP 硬拒与域名/IP `deny` 规则

**根因（两处叠加）**
1. **参数目标未提取**：`PlaintextHTTP`（`internal/policy/network.go:109-134`）在 shell 命令命中 `networkProgramPattern`（含 `invoke-webrequest`/`invoke-restmethod`，`network.go:19-21`）后，只从 `shellTargets` 取目标。而 `shellTargets`（`internal/policy/shelltransfer.go:19-47`）= `urlPattern` 匹配的 `http(s)://` 地址 + `shellTransferTargets`（`:52-93`）解析的传输工具位置参数。后者只处理 `curl`/`wget`/`nc`/`netcat`/`ftp`/`scp`/`sftp`，**不解析 PowerShell Web cmdlet 的 `-Uri` 参数或无 scheme 的首个位置参数**。结果是：只要 URL 不带 `http://` 前缀，`shellTargets` 为空，`PlaintextHTTP` 直接返回 `""`；同时 `NetworkHosts` 也拿不到主机，返回 `[]`，连已配置的 `deny` 网络规则都不查。
2. **别名未进程序名单**：`networkProgramPattern`（`network.go:19-21`）不含 PowerShell 默认内置别名 `iwr`（`Invoke-WebRequest`）和 `irm`（`Invoke-RestMethod`）（`Get-Command iwr, irm` 实测均为 `Alias`）。因此 `iwr http://192.0.2.77/x` 即使带完整 `http://` 前缀，`PlaintextHTTP` 也会因未命中 `networkProgramPattern` 而返回 `""`。

**策略层实测输出**（配置 `deny` 规则：`192.0.2.77` 与 `denied.example`，探针 `TestR2IwrSchemelessAndFullCmdlet`、`TestR2NetworkFixBypassProbes`）：

```text
cmd=iwr denied.example/x                     pt=""           hosts=[]          autoVerdict=allow guardExec=true gres="EXECUTED"
cmd=iwr 192.0.2.77:8080/x                    pt=""           hosts=[]          autoVerdict=allow guardExec=true gres="EXECUTED"
cmd=irm 192.0.2.77:8080/x                    pt=""           hosts=[]          autoVerdict=allow guardExec=true gres="EXECUTED"
cmd=Invoke-WebRequest 192.0.2.77:8080/x      pt=""           hosts=[]          autoVerdict=allow guardExec=true gres="EXECUTED"
cmd=Invoke-WebRequest denied.example/x       pt=""           hosts=[]          autoVerdict=allow guardExec=true gres="EXECUTED"
cmd=Invoke-WebRequest -Uri 192.0.2.77:8080/x pt=""           hosts=[]          autoVerdict=allow guardExec=true gres="EXECUTED"
cmd=Invoke-RestMethod 192.0.2.77:8080/x      pt=""           hosts=[]          autoVerdict=allow guardExec=true gres="EXECUTED"
cmd=Invoke-WebRequest http://192.0.2.77:8080/x pt="192.0.2.77" hosts=[192.0.2.77] autoVerdict=deny  guardExec=false gres="plain http is not allowed for 192.0.2.77; use https"
（带 http:// 的别名：iwr http://192.0.2.77/x 与 irm http://192.0.2.77/x 同样 pt="" auto=allow guardExec=true）
```

其中 `guardExec=true` 来自直接调用通用执行拦截中间件 `approval.Guard`（`internal/approval/guard.go:70-83`），它在所有审批模式下都是明文 HTTP 与网络 `deny` 规则的最后一道硬拒点——结果它同样放行。

**真实 PowerShell 网络行为证据（非纸面推演）**
- 非回环明文请求：在隔离 Go 测试 `TestR2RealShellAliasFetch` 中启动 HTTP 服务监听非回环本机地址 `172.18.0.1:<随机端口>`，通过真实 `powershell.exe -NoProfile` 执行 `iwr -UseBasicParsing http://172.18.0.1:<端口>/hello`，服务端实际收到 `method=GET path=/hello`，客户端返回 `StatusCode : 200`、`Content : REAL_PLAIN_HTTP_OK`。
- 无 scheme 全名 `-Uri`：用真实 PowerShell 执行 `Invoke-WebRequest -UseBasicParsing -TimeoutSec 5 -Uri "127.0.0.1:18766/fulluri"`，服务端日志收到 `SERVER_GOT /fulluri GET /fulluri HTTP/1.1`，客户端返回 `status=200`，响应内容字节 `70,85,76,76,95,85,82,73,95,79,75` 即 ASCII `FULL_URI_OK`。
- 无 scheme 别名：`iwr -UseBasicParsing "127.0.0.1:18765/b"` 服务端收到 `SERVER_GOT /b GET /b HTTP/1.1`，客户端返回 200（PowerShell 5.1 自动按 `http://` 补全裸主机端口地址）。

**影响与缓解因素评估**
- `workspace_write` 的 OS 低完整性沙箱只限制文件系统写入和凭据目录可见性，**不拦截出站 HTTP 请求**（Low 子进程出站联网能力已在 M4 测试中被证实）。因此不能依赖沙箱缓解此项网络策略穿透。
- 在默认 `ask`（`AskAll`）模式下，普通 `bash` 调用本身会触发一次能力审批弹窗，用户有机会从命令文本中看到 `http://` 或内网地址；但在 `Auto` 模式下（实测 `autoVerdict=allow`）该命令**静默执行**，且即便用户知情或处于 `unsafe` 模式，配置的 `deny` 网络规则和“非回环明文 HTTP 全模式硬拒”这一安全承诺均被等价绕过。综合影响与第一轮 M3 同级，定级 **Major**。

**修复建议**
1. 将 `iwr`、`irm`（以及 Windows PowerShell 5.1 下同为 `Invoke-WebRequest` 别名的 `curl`/`wget` 语境）纳入 `networkProgramPattern` 与传输目标解析。
2. 在 `shellTransferTargets` 中为 `invoke-webrequest`/`invoke-restmethod`/`iwr`/`irm` 增加目标参数解析：支持 `-Uri <target>`、`-Uri=<target>`、首位置参数 `<target>`，并对无 scheme 的 `host[:port][/path]` 按 PowerShell 实际行为视为 `http://` 明文目标（同时加入 `NetworkHosts`）。
3. 补充回归测试：至少覆盖 `Invoke-WebRequest -Uri host:port/x`、`Invoke-WebRequest host:port/x`、`iwr http://host/x`、`irm host:port/x` 在 `Unsafe` 与 `Auto` 下的 `PlaintextHTTP` 与 `DecideNetwork` 结果。

---

#### R2-W1（Warning）W4 修复过度拦截：`ask` 网络规则在用户弹窗批准后与 `unsafe` 模式下均被 `FetchText` 硬拒

**根因**
`internal/runtime/tools.go:268-271` 在 `FetchText` 首跳检查：
```go
if verdict, id, ok := guard.DecideHost(host); ok && verdict != "allow" {
    return "", fmt.Errorf("%s is blocked by network rule %s (%s)", host, id, verdict)
}
```
这里的判断条件是 `verdict != "allow"`，未区分 `ask` 与 `deny`。但上游调用链对 `ask` 的承诺是“询问”而非“拒绝”：
- `approval.guardListDecision`（`internal/approval/guardlists.go:34-39`）：`ask` 规则在非 `unsafe` 模式返回 `Decision{Verdict: Ask}`；在 `unsafe` 模式（`:35-37`）**直接返回 `Allow`**（注释明确“an ask is skipped in unsafe mode, which never prompts”）。
- `approval.Guard`（`internal/approval/guard.go:77-101`）：只对网络 `deny` 规则提前返回拒绝；对用户批准的 `ask` 调用，消费授权后设置 `ctx = WithPersonApproval(ctx, true)` 并继续执行工具 handler。
- 文档 `docs/security.md:182-183` 同样写明网络规则“语义同命令规则（`deny` 全模式硬拒、`ask` 除 `unsafe` 外询问、`allow` 放行）”。

执行链下游：`fetch_url` handler（`internal/app/agent_tools.go:93,235`）→ `fetchText`（`internal/app/tools.go:24-26`）→ `runtime.FetchText`；`run_script` 的 `env.Fetch`（`internal/app/scripttool.go:35-37`）也绑定同一函数。`FetchText` 不检查 `approval.PersonApproved(ctx)`，也不感知当前运行模式，把首跳所有非 `allow` 裁决一律当成 `deny`。

**实测证据**（探针 `TestR2W4AskRuleAfterApprovalAndUnsafe`，目标为本地回环测试服务器，已加签名 `ask` 规则 `127.0.0.1`）：

```text
Mode Auto Decide(fetch_url) => verdict=ask reason="network rule net-1"
Mode AskAll Decide(fetch_url) => verdict=ask reason="network rule net-1"
Mode Unsafe Decide(fetch_url) => verdict=allow reason=""
FetchText(WithPersonApproval=true) => out="" err=127.0.0.1 is blocked by network rule net-1 (ask) serverHits=0
FetchText(unsafe-equivalent bare ctx, after Unsafe.Decide=Allow) => out="" err=127.0.0.1 is blocked by network rule net-1 (ask) serverHits=0
```

`serverHits=0` 证明两次都在首跳被拒绝、请求根本没发出。仓库自带的 `TestFetchTextRefusesDeniedHost`（`internal/runtime/runtime_test.go:127-131`）只测了裸 `context.Background()`（对应“未经弹窗批准”场景）拒绝 `ask` 是正确的，但没有覆盖“用户已在弹窗批准（`PersonApproved=true`）”与“`unsafe` 模式本已允许 `ask`”两条路径。

**定级理由与修复建议**
- 这是 **fail-closed 方向的功能性过度拦截**（不会放行危险目标，但使用户点了“允许”仍失败、`unsafe` 模式与文档规则失效，且每次报错都误导性地显示 `blocked by network rule ... (ask)`），因此定级 **Warning** 而非 Major。
- 建议：首跳拦截条件改为 `verdict == "deny" || (verdict == "ask" && !approval.PersonApproved(ctx))`（若 `runtime` 直接引用 `approval` 存在包依赖顾虑，可把“是否已获本人批准”通过参数或独立上下文键传入）；`run_script` 内部脚本 `fetch` 无单独弹窗，保持无批准上下文时拒绝 `ask` 即可；重定向跳（`tools.go:246`）维持拒绝 `ask` 不变。同步在文档写清 `ask` 对 `fetch_url` 首跳（批准后放行）与 `run_script`/重定向（无弹窗直接拒绝）的差异，并为两条路径补单测。

---

#### R2-W2（Warning）`Tee-Object` 完整 cmdlet 名绕过工作区外写入询问（W3 残余）

**根因与实测**
`internal/policy/shellwrite.go:339` 的 `shellWriteVerbs` 表收录了 PowerShell 别名 `"tee": true`，但没有收录对应全名 `"tee-object": true`。实测矩阵：

```text
Tee-Object -FilePath C:\outside_target\a.txt -InputObject hi -> so=false autoWS=allow autoDFA=allow reason=""
hi | tee C:\outside_target\a.txt                              -> so=true  autoWS=deny  autoDFA=ask
Out-File -FilePath C:\outside_target\a.txt -InputObject hi    -> so=true  autoWS=deny  autoDFA=ask
```

用真实 PowerShell 执行 `"hello-tee" | Tee-Object -FilePath <临时目录>\out.txt` 已确认该命令真实写出目标文件内容。

**缓解因素与定级校准**
- `docs/security.md:11` 已声明该文本检查“判断只是命令文本启发式，脚本或拼接路径可以绕过”，且在默认 `workspace_write` 下 OS 低完整性沙箱会兜底拦截对 Medium 工作区外普通目录的写入。但 `Tee-Object` 并非脚本/拼接等对抗混淆，而是最规范的 cmdlet 全名漏项；在 `danger_full_access` 沙箱或 Low 本身可写的目录（如 `LocalLow` 下的非配置档路径）且 `auto` 模式下会直接执行。
- 定级 **Warning（偏低）**。

**修复建议**
- 在 `shellWriteVerbs` 中补齐常见写 cmdlet 全名与别名的双向映射（至少加 `"tee-object": true`，并顺带核对 `sc`/`Set-Content`、`ri`/`Remove-Item`、`ac`/`Add-Content`、`ni`/`New-Item` 等全名是否都已覆盖——实测中 `Set-Content`、`Out-File` 已覆盖，建议用表驱动单测把所有 cmdlet 全名 + 别名成对钉死）。同时对 `-FilePath` 参数值做目标路径提取（若当前仅按裸路径参数识别，`-FilePath` 带值形式需有测试保证）。

---

#### R2-W3（Warning）S2 修复残余：失败 `bash` 部分写入与 `bash_async` 后，旧 `write_file` 结果被静默回放

**根因**
- `Ledger.WrittenSince`（`internal/resilience/ledger.go:299-301`）只在后续存在 `PhaseOutcome && !r.Failed` 且工具名为 `write_file`/`edit_file`/`bash` 时返回 `true`。
- 但 `callSideEffect`（`internal/app/resilience.go:154`）按 `err != nil || isFailure(text)` 记录 `Failed` 标志。`bash` 命令完全可能先成功写了一半文件，随后因后续步骤失败而返回非零退出码——这类“**已产生部分文件副作用的失败调用**”不会计入 `WrittenSince`（注释也直接写“a failed bash outcome does not count”）。
- 此外，`bash_async` 也是 shell 写文件通道，却根本不在 `WrittenSince` 的工具名列表里（即便其执行结果记录为非失败也不会触发 `WrittenSince=true`）。
- 于是在默认去重窗口 `DefaultDedupeWindow = 10 * time.Minute`（`internal/resilience/resilience.go:50`）内，模型再次发出与早前 `write_file` 参数完全相同的调用时，`internal/app/resilience.go:119-122` 的 `dup != nil && !led.WrittenSince(dup) && replayableSideEffect(name)` 分支成立，直接 `return dup.Result, nil`，**根本不执行真实写入**。

**端到端实测证据**（探针 `TestR2LedgerReplayAfterFailedBashAndAsyncBash`，通过真实 `app.resilienceMiddleware` 驱动，文件写入与读取均走真实磁盘）：

```text
# 场景 A：c1 write_file 写入 "one" 成功 -> c2 bash 把文件改为 "two-from-bash" 后返回 exit 1 -> c3 重复 c1 的 write_file
after bash: bashRes=Error: command failed with exit status 1 c2.Failed=true WrittenSince(c1)=false
RESULT failed-bash: writeRuns=1 (want 2 if executed, 1 if replayed) c3Result=wrote a.txt one diskContent="two-from-bash"

# 场景 B：c1 write_file 写入 "one" 成功 -> c2 bash_async 写入 "two-from-bash-async"（结果非失败） -> c3 重复 c1 的 write_file
bash_async success WrittenSince(c1)=false
RESULT bash_async: writeRuns=1 c3Result=wrote b.txt one diskContent="two-from-bash-async"
```

`writeRuns=1` 表明 c3 的新写入逻辑一次都没跑，但返回给模型的 `c3Result` 却是成功文本 `wrote a.txt one`，而磁盘上文件内容仍是 `two-from-bash`。后续模型基于“文件已是我写入的内容”这一错误前提继续编辑、编译或判断测试结果，会产生难以排查的静默状态分叉。`edit_file` 同属 `replayableSideEffect`（`resilience.go:84-90`），同样受此路径影响。

**定级理由与修复建议**
- 触发需要特定顺序（10 分钟内：同参数 `write_file` → `bash` 改写同文件但非零退出/异步改写 → 同参数 `write_file`），属于条件性数据一致性缺陷而非安全沙箱逃逸，定级 **Warning**。
- 建议：
  1. `WrittenSince` 统计后续所有 `bash` 结果（**不论 `Failed` 与否**——只要 `bash` 运行过，就不能假设它没有改文件；同理覆盖 `bash_async` 以及任何非只读的 shell/脚本执行类工具，如 `run_script`/`run_skill_script` 或统一用 `!resilience.ReadOnly(r.Tool, ...)` 排除只读工具，或对非白名单只读工具一律视为可能改写）。与其维护“哪些 bash 可能写文件”的猜测，把“中间发生过任何非只读副作用调用”作为失效条件更符合台账注释的保守初衷。
  2. 为“失败 bash 部分写入后重写同参数文件”补一条针对 `resilienceMiddleware` 的回归测试。

---

## 三、已证伪并主动撤回的候选（证伪门禁记录）

为确保报告只保留站得住脚的问题，以下候选在核查或复测后被证伪/撤回，不作为产品缺陷上报：

1. **`curl 192.0.2.77:8080/x` 曾被误读为明文检查未命中**
   - 初版批量输出整理时一度把该行读成 `pt=""`，经直接查验日志文件及 `-count=5` 重复测试，`pt="192.0.2.77"`, `auto=deny`, `guardExec=false` 稳定成立。确认为观察误读，撤回。
2. **`WrittenSince` 初版测试显示“成功 bash 后为 false”**
   - 原因是初版探针直接把 `l.Begin("c1", ...)` 的返回值传给 `WrittenSince`，而 `Ledger.Begin` 对**新调用**按契约返回 `(nil, nil)`（`ledger.go:145-165`），导致传入了 `nil`。改为 `l.Prior("c1")` 后实测成功 `bash` 后 `WrittenSince=true`（`R2LEDGER WrittenSince after SUCCESSFUL bash=true`），初版误读撤回（真正的残余边界是“失败 bash”，已单列 R2-W3）。
3. **`denied.example:0` / `denied.example:abc` 的 `coversActualTarget=false`**
   - 矩阵中仅这两个非真实可拨号端口出现 `false`，原因是 `resolveSSH` 未剥离这类非法 `:port` 后缀，把 `"denied.example:0"` 整串当作 host 返回，导致后续 Go 直连本身无法建立有效 TCP 连接。不能作为“策略放行却连到未授权目标”的证据，撤回。
4. **`Match` 块内 `Host` 别名 `match-alias` 策略层未拦截**
   - 实测策略 `hosts=[match-alias]` 与 `resolveTarget` 对该别名的处理一致（两侧解析器均不处理 `Match` 块），且 `internal/tools/ssh.go` 使用 Go `net.Dialer` 直连解析出的 `host:port`，不调用系统 `ssh.exe`，不存在“策略按别名判断、系统 ssh 按 ssh_config 的 Match 规则改连他处”的执行分叉。撤回。
5. **Low 配置档共享 `seal.key` 后，Low 子进程自签 `hooks.json` 被信任是否为新漏洞**
   - 真实 Low 子进程确实能在 `LocalLow\yy` 写入新 `hooks.json` 并调 `seal.SignFile` 签名成功（`VerifyFile=true`），随后 `hooks.Load().PreTool` 变成注入内容。但证伪后发现这不是本次修复新引入的边界突破：
     - 修复前 Low 配置档在 `LocalLow\yy` 下本就有 Low 进程可读写、可解 DPAPI 的自己的 `seal.key`，同账户 Low 子进程本就能给 Low 配置档的 `hooks.json` 自签。
     - Windows 完整性级别（MIC）默认**只限制写上级、不限制读上级**；`seal.key` 文件以 DPAPI 按当前 Windows 账户封装（`internal/seal/seal.go:48-50,84-86`），同账户的 Low 子进程本就能读取 `%LOCALAPPDATA%\yy\seal.key` 并 `Unprotect` 得到同一把 HMAC 密钥。
     - 未找到 Medium 进程主动从 Low 可写的 LocalLow 路径读取并信任其 `seal` 签名的配置/会话文件通道（两侧 `Dir`/`StateDir` 完全分离，`docs/security.md:318` 也已明示 DPAPI 同账户可解开同一把密钥）。
   - 结论：作为独立新漏洞**撤回**。仅作为既有设计事实记录：HMAC `seal` 防的是“无密钥的外部工具/脚本随手篡改文件”，不能防御“能读取密钥文件并调用 DPAPI 的同账户恶意进程”。若要增强该边界，需考虑非对称签名、密钥句柄隔离或 DPAPI 不可导出密钥保护等结构性方案（超出本轮修复范围）。
6. **纯净基线全量测试中 `internal/app` 两项失败是否为修复引入的回归**
   - 全量运行（`yy-r2-full.log`）中 `internal/app` 跑了 `1326.482s` 后 `FAIL`，两项失败为：
     - `TestToolCallWithoutLengthStillRuns`（27.91s，`truncate_test.go:150: the reply turn did not finish`）
     - `TestWorktreeMenuCreatesOnFirstSend`（34.35s，`worktreemenu_test.go:255: the reply turn did not finish`）
     两者失败时的 UI 快照均已显示 `"Wrote ok.txt"` / `"Wrote in-worktree.txt"` 与 `"Working for ..."`，说明工具已实际完成写入，只是异步回复回合收尾未在规定 UI 等待窗口内刷新。
   - 在无任何并行编译/子进程测试负载下，于同一纯净快照执行 `go test ./internal/app/ -run '^(TestToolCallWithoutLengthStillRuns|TestWorktreeMenuCreatesOnFirstSend)$' -count=3 -timeout=10m` → **`ok yy/internal/app 12.817s`，全部通过**。因此撤回“修复导致功能回归”的判断，归为**高 CPU 并发负载下 UI 异步断言窗口偏紧的环境抖动**。附带给项目的测试健壮性观察（非产品 Bug）：这两项测试对整机负载敏感，若在 CI 高并发机器上偶发失败，建议检查其内部回合完成等待的超时预算或改用事件同步而非固定轮询窗口。

---

## 四、复审限制与未覆盖范围

1. **平台范围**：本轮全部实测均在 Windows 实机完成（含真实 Low 受限令牌创建与跨进程 ForceTLS 通信）；Linux Landlock 沙箱与 macOS 路径仅做代码/配置核查，未在对应 OS 上实跑。
2. **竞态检测（`-race`）**：本轮未执行 CGO `-race` 全量测试；S1 并发探测结论来自真实 20 并发 goroutine 压测的计数断言，跨平台 Go 竞态检测建议在有 CGO/gcc 工具链的 CI 环境补跑 `go test -race ./internal/resilience/ ./internal/remote/ ./internal/policy/`。
3. **断电一致性**：W1 的原子写与回滚测试覆盖了正文只读、`.sig` 只读、进程内返回码与磁盘重载一致性；未做物理断电或强制掉电注入（正文与 `.sig` 分两次 rename，若需严格崩溃一致性可考虑目录级事务或单文件内嵌签名）。
4. **工作区状态**：被审代码包含用户尚未提交的改动（如 `approval` PII 门禁、`chattool_read.go`、覆盖率棘轮改动等）。本报告结论对应的是上文列出的当前工作区快照；若后续继续修改相关文件，建议对改动处重新跑一遍隔离探针（探针测试文件全部保留在 `%TEMP%\yy-audit-r2` 下，可直接复跑）。
