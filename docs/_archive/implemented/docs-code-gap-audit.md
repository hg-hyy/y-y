# docs × 源码交叉验证：文档缺口清单（2026-12-19）

> 对象：`docs/` 下 35 篇顶层文档 + `docs/registry.json`，对照 yy 源码（HEAD `90cadf7`）。
> 口径：`【源码】`读过实现并给行号；`【实测】`本机计数；`【文档】`文档原文。
> 范围：只看**对 yy 自身行为的断言**（功能、安全、数字、状态）；调研类文档（mygo/pi/dsh/rsi 等）与冻结参考不在本轮核对范围。
> 结论：**没有发现“整功能缺失”级别的缺口；发现 7 处文档与代码不符，其中 1 处是安全语义（代码比文档宽松），6 处是过期数字/状态。**
>
> **勘误与修复状态（2026-12-19，P1 已落地）**：本文 3 处笔误已在本轮修正（见 §0.1）；G1–G7 全部修复/勘误，状态见各条「状态」。

---

## 0. 结论

1. **安全模型的主体是准确的**：OS 沙箱、5 个 hook 事件与 `pre_tool` 阻断、签名、审计哈希链、floor 规则、桌面红线、`desktop_procs` 保护，抽查全部与代码一致。【源码】
2. **最严重的缺口是 `research` 的“不可记住”**：`security.md` 两处写明 `research` 每次询问、不能记住（`security.md:191`、`:320`；`:382` 是测试命令注释，不算承诺），但 `Rememberable("research")` 返回 **true**，`RememberKey` 落到默认分支返回 `"research"`——**记住一次就能自动放行之后所有 research 调用（含联网）**。【源码】
3. **`security.md` 自身有一处自相矛盾**：§1 说 `workspace_write` 下 bash 走 OS 沙箱，§5 表格却写 bash “**无 OS 沙箱**”（`security.md:311`）；`docs/README.md:18` 的安全模型摘要也还写着“shell 无沙箱”。【文档】
4. **active 文档的手写数字普遍过期**：`port-design.md` 说 20/25 工具、23 个包（实际 43/32）；`yy-vs-teststudio-agent-compare.md` 说 35 工具、10 条 golden、181 文件、712 个测试（实际 43、30、247 文件、833 个 `Test*`）；`eval-set-design.md` 同样停在 10 条 golden。【实测 vs 文档】
5. **根因是门禁只锁 `generated/facts.md`**：D11 校验 facts 与代码一致，但**正文里的手写数字没有任何门禁**；`docs-governance.md` 的“数字不手写”约定没有机械执行。

---

## 1. 方法与范围

| 项 | 内容 |
|---|---|
| 文档面 | 35 篇顶层 md；claim-bearing 的 10 篇（port-design、security、roadmap、handover、eval-set-design、sandbox-rules-design、docs-governance、yy-vs-teststudio-agent-compare、internal-app-optimization、release） |
| 源码面 | `internal/{policy,approval,sandbox,ossandbox,hooks,audit,seal,mcp,desktop,procjob,eval,archtest,app}` |
| 断言抽样 | 20 条（功能 12、安全 5、数字/状态 3） |
| 判定 | 一致 / 不符 / 未验证 |
| 基线数字 | `docs/generated/facts.md`（基线 `90cadf7`）：43 工具、247 生产文件 / 48,785 行、187 测试文件 / 40,172 行、833 个 `Test*`、32 个包【实测】（原表误用旧数 245/48,627/186/39,966/827） |

---

## 2. 已验证一致（抽样）

| # | 文档断言 | 源码证据 | 判定 |
|---|---|---|---|
| 1 | hooks 5 事件，`pre_tool` 可阻断 | `internal/hooks/hooks.go:19-23`、`PreTool`；`internal/app/guardhook.go:26-41` | ✅ |
| 2 | `pre_tool` 与 bash 同一 OS 沙箱 | `guardhook.go:35-36`（`Sandbox: a.osSandbox(ws)`） | ✅ |
| 3 | `workspace_write` 下 bash 走 OS 沙箱 | `agent.go:686`、`:701`（`Sandbox: a.osSandbox(ws)`）；`internal/ossandbox` | ✅（但 §5 表格自相矛盾，见 G2） |
| 4 | MCP stdio 子进程环境清洗 | `internal/mcp/env.go:13`（`tools.ScrubEnv`） | ✅ |
| 5 | 审计哈希链 + 外部锚点 | `internal/audit/seal.go:23`（`audit.anchor`） | ✅ |
| 6 | floor 规则（SSH 私钥、`~/.yy`、`.git/hooks`） | `internal/sandbox/ruletables.go:37-45` | ✅ |
| 7 | 桌面 9 工具、UIA 300 节点 / 深度 8 | `desktoptools.go:20-23`、`desktopv1tools.go:17-21`、`desktop_windows_uia.go:159` | ✅ |
| 8 | `desktop_procs` 拒绝 PID 4 与 yy 自身 | `policy/desktop.go:40`、`desktop/desktop.go:411` | ✅ |
| 9 | `desktop_keyboard` 前台仍是 yy 时拒绝 | `desktop/desktop_windows_input.go:224`（`ownWindowInFront`） | ✅ |
| 10 | bash 进程树预算 2 GiB / 64 进程 | `internal/procjob/procjob_windows.go:42`、`JobActiveProcessLimit` | ✅ |
| 11 | 默认审批模式 `network` | `app/config.go:46-51` | ✅ |
| 12 | `research` 计 `fs.read|net` | `approval/external_test.go:53` | ✅ |
| 13 | eval 30 条 golden + Judge + 回放 | `internal/eval/{eval,judge,replay}.go`、`testdata/golden/` 30 个 json | ✅ |
| 14 | 门禁 D0–D12 全部生效 | `internal/archtest/docs_test.go`（D0–D9）、`facts.go`（D11）、`TestDocsAppendOnly`（D10） | ✅ |
| 15 | `config.json`/`hooks.json` 带签名，未签名不采信 | `hooks/file.go:42-45`、`seal` 调用 | ✅ |

---

## 3. 缺口详情

### G1（高）`research` 可被“本次会话记住”，与文档相反

- **文档**：`security.md:191`、`:320` 两处写 `research` “每次都会询问，不能被记住”（`:382` 是 `go test ./internal/approval` 的测试清单注释，不是安全承诺——原表误计为第三处）。
- **源码**：`approval/allow.go:56-66` 的排除表只有 `mcp__*`、`desktop_*`、`run_skill_script`、`run_script`、`browser_eval`、`skill_install`、`mcp_add`、`ssh_file`、`request_tools`；**没有 `research`**。`approval/caps.go:338-416` 的 `RememberKey` 落到默认分支 `:415` 的 `return n`，键为 `"research"`（不带问题参数；原表行号 `:398-410` 有误）。审批弹窗按 `RememberKey != ""` 决定是否显示“记住”（`app/approvaldialog.go:88-93`）。
- **影响**：用户勾一次“记住”，之后任意 research 调用（不同问题、可联网）都不再询问——与文档承诺的“每次问”相反，也让 `net` 能力被一次性放行。
- **修复**：`Rememberable` 的 `switch` 加 `"research"`；`remember_test.go:16-18` 的 `no` 列表加 `research`（原表误写 `:19-27`），并补 `TestResearchNeverRemembered`（`RememberKey`/`CanAlwaysAllow` 为空、大小写变体）与 `TestRememberOfferForResearch`（弹窗 `rememberOffer` 不提供记住框与始终允许）。
- **状态**：✅ 已修（2026-12-19，`allow.go`、`approvaldialog.go`、`remember_test.go`、`approval_flow_test.go`）。

### G2（中）`security.md` 自相矛盾 + README 摘要过期

- **文档**：`security.md:8`、`:86` 说 `workspace_write` 下 bash/hooks 走 OS 沙箱；同文件 `:311` 的表格行却写 bash “**无 OS 沙箱**”。`docs/README.md:18` 的安全模型摘要仍是“（shell 无沙箱、审批不是隔离边界）”。
- **源码**：`app/agent.go:686`、`:701` 传 `Sandbox: a.osSandbox(ws)`；`internal/ossandbox` 存在 Windows Low 完整性 / Linux Landlock 两套后端。
- **影响**：读者只看 §5 表格或 README 会得出“yy 没有 shell 沙箱”的错误结论，直接低估安全边界。
- **修复**：删掉 `:311` 的“无 OS 沙箱”，改为指向 §1；`README.md:18` 改成“shell 有 OS 沙箱（Windows/Linux）”。
- **状态**：✅ 已修（2026-12-19）。

### G3（中）`port-design.md` 的“当前口径”停留在 25 工具 / 23 包

- **文档**：`port-design.md:10`（口径声明）与 `:19` 写“默认 20 个工具（Windows +5 `desktop_*` 共 25）”“`internal/` 共 23 包”；Phase 8 记录（`:457`）还写零配置默认 `approval=auto`。
- **源码/事实**：`facts.md` 为 **43 工具 / 32 包**；`config.go:46-51` 默认 `network`。
- **影响**：`port-design.md` 是 active 的“宪法”，开头“当前口径”直接误导；新读者会以为工具表和包结构还是 25/23。
- **修复**：把 `:10` 的“当前口径”改成引用 `generated/facts.md#tools` 与 registry，不再手写数字；`:457` 标注“历史记录，默认已改为 network”。
- **状态**：✅ 已修（2026-12-19）；另把 `:454`/`:457` 的「shell 无沙箱」标为历史并指向 `security.md` §1。

### G4（中）`yy-vs-teststudio-agent-compare.md` 的 yy 侧数字全面过期

- **文档**：`:7`、`:16`、`:18`、`:20`、`:31`、`:39` 写 **35 个原生工具、10 条 golden、181 文件 / 38,499 行、712 个 `Test*`**。
- **事实**：43 工具、30 条 golden、245 文件 / 48,627 行、827 个 `Test*`。【实测】
- **影响**：这是唯一“权威对比文档”，数字差 20–25%，对比结论（如“TS 有 yy 没有的评测集”）可能被误读——yy 已经有 30 条 golden + Judge + 回放。
- **修复**：把 yy 侧数字改为引用 `facts.md`；结论段重写“评测”一栏。
- **状态**：✅ 已修（2026-12-19）；同时修正原报告漏掉的 2 处 yy 侧断言：`:19` “yy 从不做 OS 级隔离”（已改为 `workspace_write` 下走 OS 沙箱）与 `:432`/`:437` “无 LLM Judge/回放”（已改为 30 条 golden + Judge + 回放）；`:40` 沙箱行、`:465` 安全边界行同步。

### G5（低）`eval-set-design.md` 停在 10 条 golden

- **文档**：`:3`、`:5`、`:13`、`:35`、`:79`、`:162` 写 10 条、35 工具、181 文件；registry 状态是 `implemented`。
- **事实**：30 条 golden（`internal/eval/testdata/golden/`），含红线/审批/沙箱/压缩/多轮/MCP/技能 20 条新增；已实现 Judge 与回放。
- **影响**：读者会以为“评测仍是 10 条、覆盖 17%”，与当前 30 条不符；文档本身是设计记录，但状态 `implemented` 容易被当成现状。
- **修复**：文首加“现状见 facts 与 `internal/eval/testdata`”，或把 §0 的“现有 10 条”改成“设计时 10 条，现已 30 条”。
- **状态**：✅ 已修（2026-12-19，文首加“现状注记”）。

### G6（低）`roadmap.md` §7.6 仍写“拆包 Phase 1–3 未做”

- **文档**：`roadmap.md:387` 的观察后置表把“拆包 `internal/app` Phase 1–3”列为待启动。
- **事实**：`handover.md:21`、`:29` 记录 Phase 1–3a（`internal/ui/kit`、`internal/platform`、`internal/runtime`）已完成；`internal/runtime` 已存在。
- **影响**：路线图与交接文档互相矛盾，容易被误判为“拆包还没开始”。
- **修复**：把该行改为“Phase 1–3a 已完成（见 handover），剩余 Phase 4 待做”。
- **状态**：✅ 已修（2026-12-19，`roadmap.md` §7.6）。

### G7（元缺口）正文数字没有门禁

- `docs-governance.md` §7 说“数字不手写”，但 D11 只校验 `generated/facts.md` 与现算一致；**正文里的“35 工具 / 10 条 golden / 181 文件”不受任何检查**，所以每次代码增长都会漂移。
- **建议**（P1）：在 `internal/archtest` 加一条“active 文档禁止手写工具数/测试数”的 lint（正则匹配 `\d+ 个工具`、`\d+ 条 golden`、`\d+ 个 Test`），命中即失败并指向 `facts.md`。这比逐篇修数字更能防复发。
- **状态**：✅ 已修（2026-12-19，`docs_test.go` 新增 D13 `TestDocsNoHandNumbers`；豁免 `facts.md`/实测/历史/目标/`≤`/`≥`/当时/取代/后改为/原为/快照/`<!-- facts:ignore -->`；`docs-governance.md` 门禁表与 `README.md` 索引同步 D0–D13）。

---

## 4. 修复顺序

| 优先级 | 动作 | 工作量 |
|---|---|---|
| **P0** | 修 G1（代码 + 测试），因为这是安全语义与文档相反 | 0.5 天 |
| **P0** | 修 G2 的两处“无沙箱”表述 | 10 分钟 |
| **P1** | 修 G3 / G4 / G5：把正文数字改成引用 `facts.md`，或加“历史快照”标注 | 1–2 小时 |
| **P1** | 加 G7 的正文数字 lint（archtest） | 0.5 天 |
| **P2** | G6 路线图状态同步；其余 reference 文档加 as_of 说明 | 30 分钟 |

---

## 5. 未验证

1. **只抽查了 20 条断言**：`release.md`、`sandbox-rules-design.md`、`adoption-plan.md`、`internal-app-optimization.md` 的大部分细节未逐条核对。
2. **`security.md` 的长尾断言**（如 `run_script` 的 64 KiB/30 s、截图 1600 px、审计 `Sanitize` 300 字符）未逐条跑到实现。
3. **`desktop_uia wait_for` 的 20 节点、`browser_*` 的审批标签**未核对。
4. **`.ai-memory/` 与 `handover-log.md`** 不在 docs 门禁范围，未审计。
5. **G3 的“approval=auto”是否为历史记录**：Phase 8 是状态记录，可能有意保留当时口径；我按“会误导当前读者”计入缺口——已在 `port-design.md:457` 标注为历史记录。

---

## 0.1 勘误（2026-12-19）

1. §1 基线数字误用旧值（245 生产文件 / 48,627 行、186 测试文件 / 39,966 行、827 个 `Test*`），已改为基线 `90cadf7` 的实测值（247 / 48,785 / 187 / 40,172 / 833）；§0 的 G4 对比表同步为 247 文件 / 833 个 `Test*`。
2. G1 的文档引用多算了一处：`security.md:382` 是 `go test` 注释不是承诺；另 `approval/caps.go` 的 `RememberKey` 行号应为 `:338-416`（默认分支 `:415`），不是 `:398-410`。
3. G1 的 `remember_test.go` 行号应为 `:16-18`（`no` 列表），不是 `:19-27`。
4. 原报告漏掉 2 处同类问题（本轮已修）：`yy-vs-teststudio-agent-compare.md:19` “yy 从不做 OS 级隔离”与 `:432`/`:437` “无 LLM Judge/回放”；另 `agent-desktop-research.md:235` 写 `browser_*` 5 个（实为 6 个）、`deepseek-harness-research.md:45` 的 yy 测试数停在 186/39,966/827、`docs/generated/facts.md` 的 `commit.head` 停在 `73c91b8`（本轮已重新生成）。

## 6. 下一步（4 选）

1. 我直接修 P0 两项（`research` 不可记住 + 两处“无沙箱”表述），跑 `go test ./internal/approval ./internal/archtest`
2. 我修 G3–G5 的数字（改成 `facts.md` 引用），不动代码
3. 我加 G7 的正文数字 lint（archtest 新规则 + 预算）
4. 先只出结论，暂不改文档/代码