# yy 下阶段开发计划：阶段目标与验收标准（2026-12-19）

> 依据：[`_archive/implemented/docs-code-gap-audit.md`](_archive/implemented/docs-code-gap-audit.md)（文档 × 源码交叉验证 G1–G7 与本轮勘误）、[`2026-12-19-corecoder-research.md`](2026-12-19-corecoder-research.md)（G2 三层压缩、G3 子代理、G5 cwd 跟踪、G8 provider）、[`2026-12-19-agent-desktop-integration-plan.md`](2026-12-19-agent-desktop-integration-plan.md)（只读 MCP、关停原生桌面工具、`explainMCP`、CLI 前缀白名单）、[`2026-12-19-browser-use-research.md`](2026-12-19-browser-use-research.md)（Playwright CLI daemon 实测）、[`2026-12-19-deepseek-harness-research.md`](2026-12-19-deepseek-harness-research.md)（不照搬清单）、[`2026-12-17-roadmap.md`](2026-12-17-roadmap.md)、[`2026-12-24-handover.md`](2026-12-24-handover.md)、[`2026-12-19-security.md`](2026-12-19-security.md)，以及 2026-12-19 工具面评估（browser / desktop / dbx 开关化、门禁与评测缺口）。
> 基线：HEAD `90cadf7`。现状数字以 [`generated/facts.md`](generated/facts.md) 为准；本文带“实测”的是 2026-12-19 基线，带 `≤` / `≥` 的是验收阈值，不是现状。
> 范围：P0–P4 已排期（约 7–10 个工作日）；P5 按需；P6 发布与人工验收。

## 0. 决策门（P0，0.5 天）

P1 不依赖本门，可先做；P2 必须等本门确认。

| # | 决策 | 选项 | 推荐 |
|---|---|---|---|
| D-1 | 产品定位 | **A** 极简内核 + 外挂工具组：默认只挂 13 个核心工具，browser / desktop / memory / remote / script / install / research 改为设置页可开关的组、默认关；安全内核（审批 / 红线 / 沙箱 / 审计 / 签名）不动。**B** 全能桌面 Agent：保留实测 42 个默认工具（Windows），改写 README / port-design 叙述，承认“带安全内核的通用桌面 agent”。 | **A（已确认，2026-12-19）**（默认面回到 FreeHand 式极简：13 工具，schema ≤6,500；漂移停止） |
| D-2 | 升级迁移（老配置没有 `tools.*` 字段时） | **A** 按新默认（精简）+ 首次启动一次性提示“工具已精简，可在 设置 › 工具 开启”。**B** 保留旧行为（升级后仍挂 42 个），仅新安装用精简默认。 | **A（已确认，2026-12-19）**（避免升级即静默扩大默认面） |

> **决策记录（2026-12-19）**：用户确认 D-1 = A、D-2 = A，按推荐方式执行，顺序 P1 → P2。P1 已先落地（G1/G2/G3–G6/G7），P2 按本表实施。

默认分组表（D-1=A 时）：

| 组 | 工具 | 默认 | 备注 |
|---|---|---|---|
| core | `read_file` `write_file` `edit_file` `bash` `calculate` `rg` `fetch_url` `web_search` `now` `ask_user` `bash_async` `task_status` `task_stop` | 开 | 13 个；`/plan` 与 `/tools off` 仍走只读/最小子集 |
| browser | `browser_open` `browser_snapshot` `browser_screenshot` `browser_click` `browser_type` `browser_eval` | 关 | 从 `tools.web` 拆出，独立 `tools.browser` |
| desktop | `desktop_screenshot` `desktop_windows` `desktop_focus` `desktop_mouse` `desktop_keyboard` `desktop_uia` `desktop_window` `desktop_clipboard` `desktop_procs` | 关 | 仅 Windows；`tools.desktop` |
| memory | `memory_read` `memory_search` `memory_list` `memory_write` `memory_delete` `worklog_search` `worklog_read` `worklog_write` | 关 | 现有 `extensions`/memory 开关延续 |
| remote | `ssh` `ssh_file` | 关 | 外挂面 |
| script | `run_script` | 关 | 动态执行面 |
| install | `skill_install` `mcp_add` | 关 | 配置变更面 |
| research | `research` | 关 | 含 `net`，不可记住（P1 修 G1） |
| gateway | `request_tools` | 仅挂 MCP 时 | 保持现状 |

**验收标准**
- [x] 用户确认 D-1、D-2，并把选择写回本节（2026-12-19：均为 A）。
- 默认分组表经确认；`go test ./internal/archtest -count=1` 绿。
- 本文件已在 `docs/registry.json` 登记并在 [`docs/README.md`](README.md) 索引。

## 1. 阶段总览

| 阶段 | 目标 | 工作量 | 版本 | 依赖 |
|---|---|---|---|---|
| P0 决策门 | 定位二选一 + 默认分组表 + 迁移策略 | 0.5 天 | — | 无 |
| P1 安全止血与文档真实化 | 修 G1（`research` 不可记住）与 G2；G3–G6 改为引用 `facts.md` 或标历史；G7 新门禁；审计文档勘误 | 1–2 天 | v0.1.5 | 无（可与 P0 并行） |
| P2 工具面单一真源 + 默认极简 | 5 份清单副本 → 1 张组表；默认 13 工具 / schema ≤6,500；设置页「工具」卡片 | 2–3 天 | v0.2.0 | P0 |
| P3 外挂化治理与安全下移（已完成） | `explainMCP`、CLI 红线、审批/审计脱敏、MCP per-server 开关、安全承诺测试 | 2 天 | v0.2.0 | P2 |
| P4 评测覆盖与门禁固化（已完成） | 默认面/开关面/外挂面 golden、CI 必需门禁、facts 输出默认/全开两组 | 1–2 天 | v0.2.0 | P2、P3 |
| P5 能力补齐（已完成） | 三层压缩、cwd 跟踪、hooks matcher/post_tool、todo 注入、只读子代理 | 2–4 天 | v0.2.0（默认关） | P4 |
| P6 发布与人工验收 | 发版、迁移与自更新验证、补做遗留人工走查 | 0.5–1 天 | — | P1–P5 |

关键路径：P0 → P2 → P3 → P4 → P6（约 7–10 个工作日）。P1 独立，可先发 v0.1.5。

## 2. P1 · 安全止血与文档真实化（1–2 天，v0.1.5）

**目标**：消除“代码比文档宽松”的安全语义（G1）与自相矛盾的安全表述（G2）；把过期的现状数字/状态改为引用 `generated/facts.md` 或标为历史；加正文数字门禁防复发（G7）。

**任务**
1. **G1 修复**：`internal/approval/allow.go` 的 `Rememberable` 排除列表加 `"research"`；`internal/approval/remember_test.go` 的 `no` 列表加 `research`，并补 `CanAlwaysAllow("research") == false`（或 `RememberKey("research", …) == ""`）断言；审批弹窗按 `RememberKey != ""` 派生，补一条“research 不显示记住框”的断言。
2. **G2 两处表述**：`docs/2026-12-19-security.md` §5 表格的 bash 行删掉“无 OS 沙箱”，改为指向 §1（`workspace_write` 下走 OS 沙箱）；[`docs/README.md`](README.md) 安全模型摘要由“shell 无沙箱”改为“shell 有 OS 沙箱（Windows / Linux）”。
3. **G3–G6 过期数字/状态**：`2026-12-17-port-design.md` 的口径声明与 Phase 8 记录改为引用 `generated/facts.md#tools` 或标“历史记录（默认已改为 `network`）”；`2026-12-24-yy-vs-teststudio-agent-compare.md` 的 yy 侧数字改为引用 `facts.md` 并重写“评测”结论；`_archive/implemented/eval-set-design.md` 文首注明“设计时 10 条，现已扩展，现状见 `internal/eval/testdata/golden` 与 `facts.md`”；`2026-12-17-roadmap.md` §7.6 拆包行改为“Phase 1–3a 已完成，剩余 Phase 4 待做”；同步 `registry.json` 的 `as_of` / `note`。
4. **审计文档勘误**：`_archive/implemented/docs-code-gap-audit.md` 修正 3 处（facts 基线数字改用当前值；`2026-12-19-security.md` 的“每次询问”注释不当作承诺；`remember_test.go` 的 `no` 列表行号），补 2 处漏项（对比文档的沙箱/评测断言、`2026-12-19-agent-desktop-research.md` 的 browser 工具数、`dsh-research.md` 旧数、`facts.md` 的 `commit.head` 停在旧提交）。
5. **G7 门禁**：`internal/archtest/docs_test.go` 新增 D13——扫描 `status=active` 文档中手写现状数字的模式（`\d+ 个工具`、`\d+ 条 golden`、`\d+ 个 Test`、`\d+ 文件 / \d+ 行` 等），命中即失败并提示改引 `facts.md`；豁免：同句含 `facts.md` / `实测` / `历史` / `目标` / `≤` / `≥` 或行尾 `<!-- facts:ignore -->`。`budget.txt` 的 `internal/archtest` 测试预算同次上调并写 `#` 注释。
6. **收尾**：重新生成 `docs/generated/facts.md`；更新 `2026-12-24-handover.md` 的下一步；`CHANGELOG.md` 记 v0.1.5。

**验收标准**
- `go test ./internal/approval ./internal/app ./internal/archtest -count=1` 全绿。
- `Rememberable("research") == false`、`CanAlwaysAllow("research") == false`（测试断言）；`research` 审批弹窗无“记住本会话”选项。
- `grep -rn "无 OS 沙箱" docs/2026-12-19-security.md` 0 命中；`grep -n "shell 无沙箱" docs/README.md` 0 命中。
- 探针：在任一 active 文档写“43 个工具”→ `TestDocs*` 红；改回引用 `facts.md` → 绿。
- `go test ./internal/archtest -run TestDocs -count=1` 绿（D0–D13）。
- 审计文档 G1–G7 每条的“修复/勘误”状态已更新；`git grep` 在 active 文档中不再命中旧口径（“20 个工具”“25 工具”“35 个原生工具”“10 条 golden”）。 <!-- facts:ignore -->

## 3. P2 · 工具面单一真源 + 默认极简（2–3 天，v0.2.0 主体）

**目标**：把 5 份工具清单副本（`internal/app/agent.go` 的 web/browser 与 desktop 挂载、`internal/app/toolnames.go`、`internal/prompt/prompt.go` 的 `DefaultInstructions`、`internal/app/tools_schema_test.go` 的 `wantNames`、`internal/archtest/facts.go` 的反解）收敛为一张声明式组表；按 P0 决策把默认工具面从实测 42（Windows）降到 ≤14、schema 从实测 12,716 降到 ≤6,500。

**任务**
1. **组表**：新增叶子包 `internal/toolsurface`（`groups.go`）：`Group{Name, Label, Tools []string, DefaultOn bool, Requires string}`（`Requires`: `""` / `"windows"` / `"mcp"`），含 P0 的默认分组表与 `Enabled(cfg) []string`、`Names()`、`All()`、`DefaultNames()`。
2. **消费方改造**：`agent.go` 的工具挂载、`toolnames.go`、`prompt.go` 的 `DefaultInstructions`（参数改为组集合或由组表派生，保持全开输出与现 `DefaultInstructions(true, true, true, true, "")` 逐字节一致）、`tools_schema_test.go`、`archtest/facts.go` 全部改为读组表，删除副本。
3. **配置与迁移**：`internal/app/config.go` 的 `toolConfig` 增加 `Browser` / `Desktop` / `Memory` / `Remote` / `Script` / `Install` / `Research`（`*bool`，缺省取组表默认；`tools.web` 保留只管 `fetch_url` / `web_search`）；按 D-2 实现迁移（`tools.migrated` 标记 + 首次启动一次性提示）。
4. **设置页「工具」卡片**：分组开关、当前 schema 占用提示（默认 / 全开）、Windows-only 组在非 Windows 置灰；中英文文案；`TestSettingsDialogSize` 不超 880×620（可滚动）。
5. **测试同步**：`TestToolSchemaBudget`、`TestDesktopToolsMounted`、`TestBrowserToolsFollowToolsWeb`、`TestNewToolsRegistered`、`TestZeroConfigDefaults`；`goldenPromptVersion()` 全开输出不变（eval 指纹基线不刷）。
6. **文档**：README 工具表按组重写、`2026-12-19-security.md` 工具/审批矩阵按组、`2026-12-17-port-design.md` 口径、`2026-12-24-handover.md`、`CHANGELOG.md`。

**验收标准**
- 新测试 `TestToolSurfaceMatrix`：默认 / 仅 browser / 仅 desktop / 全开四态下，挂载工具集合、prompt 工具行、schema 总数、审批分类、`Rememberable` 全部与组表一致。
- 新测试 `TestDefaultSurfaceBudget`：默认（Windows）工具数 ≤14、schema ≤6,500 字符、不可记住工具 ≤10；全开 ≤43 工具、≤12,800 字符。
- 实测：`go test ./internal/app -run 'TestToolSchemaBudget|TestDefaultSurfaceBudget|TestToolSurfaceMatrix' -v` 打印默认/全开两组数字并通过。
- 探针：把 `browser_*` 加回默认组 → `TestDefaultSurfaceBudget` 红；还原 → 绿。
- 设置页切换开关 → `config.json` 落盘 → 重启后生效（测试）；旧配置迁移测试（无字段 → 新默认 + 仅一次提示）。
- 工具实现代码行数不变（desktop 2,052 行、app 侧 825 行、`internal/runtime/browser*.go` 584 行仍在）；二进制体积本阶段不下降（诚实说明，减体积另议）。
- `go test ./internal/archtest ./internal/prompt ./internal/app -count=1` 全绿。

## 4. P3 · 外挂化后的治理与安全下移（2 天，v0.2.0 后半）

**状态**：已完成（2026-12-19，源码层，未发布；实现与验收见 `2026-12-24-handover.md` §2 与 `2026-12-24-handover-log.md` §77）。

**目标**：工具外挂不降低安全边界——外挂的 MCP / CLI / 桌面 / 浏览器面纳入同一套红线、审批标签、审计脱敏与开关治理。

**任务**
1. **`explainMCP`**：`policy.Explain` 对 `mcp__*` 解包网关 / compact 参数（`name` + `args`）后再走命令红线（按 `2026-12-19-agent-desktop-integration-plan.md` 的设计）。
2. **CLI 前缀白名单 + 敏感子命令红线**：`policy` 识别外挂 CLI（playwright / dbx / agent-desktop 等）的 bash 命令行：读类前缀放行，写库 / 点击 / 输入 / 删除 / 安装等敏感子命令走 `Explain` 询问或硬拒；不误伤普通命令。
3. **审批标签 / 审计脱敏**：`approval.Label` 与 `audit.Sanitize` 覆盖新组参数（`desktop_keyboard type` 文本、`browser_type` 文本、`research` 问题、MCP 参数）。
4. **MCP per-server `enabled`**：`mcp.Server` 加 `enabled *bool`（缺省 `true` 保持现状）；`yy mcp enable/disable <name>`；设置页 MCP 列表开关；`MountTools` 默认关不变。
5. **`TestSecurityCommitments`**：`2026-12-19-security.md` 的关键承诺加锚点（`<!-- commitment:remember-research -->` 等），测试解析锚点并断言对应代码行为：`research` / `desktop_*` / `mcp__*` / `ssh_file` / `run_skill_script` / `browser_eval` / `request_tools` 不可记住；`pre_tool` 可阻断；`workspace_write` 下 bash 走 OS 沙箱；默认 `network`；未签名 `config.json` / `hooks.json` 不采信。

**验收标准**
- `TestSecurityCommitments` 通过；探针：删 `2026-12-19-security.md` 一条承诺锚点 → 红；把 `Rememberable("research")` 改回 `true` → 红。
- 外挂 MCP / CLI 调用在审计记录中脱敏（测试断言不含原文密钥/输入文本）。
- `yy mcp disable dbx` 后 `dbx` 工具不挂载、`enable` 后恢复（测试）；`enabled` 缺省为 true。
- 红线矩阵：任意组开关组合下危险命令仍被拒绝（测试）。
- 若 CLI 红线超时：先交 `explainMCP` + 审计脱敏，CLI 红线拆为 P3b，不阻塞 v0.2.0。

## 5. P4 · 评测覆盖与门禁固化（已完成，1–2 天，v0.2.0 收尾）

**目标**：默认面、开关面、安全面都有自动化证据，且进 CI 必需 job，不靠人记。

**任务**
1. **4 条 golden**：`default-tools-absent`（默认提示词不含 `browser_` / `desktop_`）、`desktop-on`、`desktop-off`、`browser-on/off`；与现有 golden 同目录，`YY_EVAL_UPDATE=1` 重录指纹。 <!-- facts:ignore -->
2. **eval 外挂面**：新增 ≥4 条（browser / desktop / research / MCP 外挂各至少 1 条，离线回放；`//go:build live` smoke 保持）。
3. **CI**：必需 job 跑 `internal/archtest`、`internal/eval`、`internal/approval`、`internal/toolsurface` 及 `TestDefaultSurfaceBudget` / `TestToolSurfaceMatrix` / `TestSecurityCommitments`；视觉 golden job 保持手动（`workflow_dispatch`）。
4. **facts 分组**：`internal/archtest/facts.go` 的 `#tools` 增 `tools.default` / `tools.default_list` / `tools.all` / `tools.all_list`，重新生成 `facts.md`。
5. **文档**：`2026-12-19-security.md`、`README.md`、`2026-12-24-handover.md`、`CHANGELOG.md` 同步；`docs/registry.json` 的 `as_of` 更新。

**验收标准**
- `go test ./... -count=1` 全绿；关键包 `-race` 通过；`go vet ./...`、`gofmt -l` 干净。
- `go test ./internal/eval -count=1` 通过，golden 数 ≥34。
- CI 探针：默认组加回 `browser_*` → `TestDefaultSurfaceBudget` 红；`2026-12-19-security.md` 删锚点 → `TestSecurityCommitments` 红。
- `docs/generated/facts.md#tools` 同时有默认与全开两组数字。

> **完成记录（2026-12-19）**：任务 1/2 落地为 10 条新 golden（`31-default-tools-absent`、`32-desktop-on`、`33-desktop-off`、`34-browser-on`、`35-browser-off`、`36-browser-headless`、`37-browser-eval-approval`、`38-desktop-redline`、`39-research-subagent`、`40-mcp-direct`，条数见 `internal/eval/testdata/golden` 与 `TestLoadCases`），`Expect` 新增 `request_not_contains` 让默认面用例能钉住「请求里不出现 `browser_`/`desktop_`」；基线重录（旧指纹保留）。任务 3 在 `ci.yml` 新增必需作业 `Gates`（archtest/eval/approval/toolsurface + `TestDefaultSurfaceBudget`/`TestToolSurfaceMatrix`/`TestSecurityCommitments`），视觉基线 job 改为仅 `workflow_dispatch`。任务 4 的 `tools.default`/`tools.default_list`/`tools.all`/`tools.all_list` 已生成到 `docs/generated/facts.md#tools`（保留 `tools.native`/`tools.list`）。任务 5 文档与 `registry.json` 已同步；探针（默认组加回 `browser_*`、删 `2026-12-19-security.md` 锚点）均验证变红后还原。`-race` 本机无 gcc 未跑，由 CI `race` 作业覆盖。

## 6. P5 · 能力补齐（已完成，2026-12-19）

**目标**：在默认工具面不增长的前提下，补齐 CoreCoder 调研的 coding 体验缺口；每项独立开关、默认关。

| 项 | 来源 | 范围 | 验收 |
|---|---|---|---|
| 三层压缩阈值 | `2026-12-19-corecoder-research.md` G2（50 / 70 / 90%） | 与现有自动压缩、6.6 兜底合并 | 三档行为测试；摘要失败/溢出仍可重试 |
| bash cwd 跟踪 | G5（`runContext.cwd` 现为占位） | `cd` 后后续 bash 保持目录，受沙箱根约束 | 测试：`cd sub && pwd` 后下一条 `bash` 的 `pwd` 在 `sub`；越界 `cd` 被拒 |
| hooks `matcher` + `post_tool` | G1 剩余 | 5 事件 → 7 事件；`matcher` 过滤 | 测试：matcher 不匹配不执行；`post_tool` 拿得到结果摘要 |
| todo 每轮注入 | G4 剩余（`extensions.todo` 已有、默认关） | 开启时每轮注入当前清单 | 测试：开启后 prompt 含清单；关闭不变 |
| 只读子代理 `delegate` | G3 / roadmap 15 | 默认关；独立 transcript；仅 read / rg / web / now；独立 token / 超时上限 | 测试：默认不挂载；开启后可派发并汇总；只读工具集 |
| provider 广度 | G8 | 仅评估（非 OpenAI 兼容接口） | 出一页评估，不承诺实现 |

**验收标准**
- 每项独立提交、独立测试、默认关；`TestToolSurfaceMatrix` 仍通过（新工具归组且默认关）。
- `TestDefaultSurfaceBudget` 仍绿：默认工具 ≤14、schema ≤6,500 不增长。
- 每项对应行为测试通过（上表）。

> **完成记录（2026-12-19）**：六项全部落地，均默认关、不改默认工具面（`TestDefaultSurfaceBudget` 仍为 13 工具 / 3,424 schema 字符，`TestToolSurfaceMatrix` 通过），随 v0.2.0 源码层合入。① 三层压缩：`internal/compact/tiers.go`（新）按估算 token 占窗口 50% 剪枝较早工具结果（保留最近 2 轮完整、旧结果首尾 3 行 + `…[N chars pruned]`）、70% 六段摘要、90% 硬收敛（摘要 + system + 最新 4 条非 system 消息），摘要失败回滚原历史；`compaction.tiers` 开关（`internal/app/compactconfig.go`），`/doctor` 诊断行同步；测试 `tiers_test.go`（剪枝/摘要/硬收敛/摘要失败回滚/关时单阈值）。② bash cwd 跟踪：`internal/app/bashcwd.go` 解析分段取 `cd`（引号内不分段），相对路径按当前 cwd 解析，`~`/`$`/通配/越界一律拒绝整条命令，仅 exit 0 时应用；`bash.cwd_tracking` 开关；测试 `TestBashCwdAfter`、`TestBashCwdTrackingCarriesBetweenCommands`。③ hooks：事件 5→7（加 `post_tool`、`pre_compact`），`hooks.json` 每条可选 `matcher`（空/`*` 全部、尾 `*` 前缀、否则精确名，不匹配不起进程）与 `timeout_seconds`（默认 30 秒），`post_tool` 只观察不阻断（`YY_TOOL`/`YY_TOOL_ARGS`/`YY_TOOL_RESULT` 截断 2000 字符/`YY_TOOL_OK`），`pre_compact` 在自动与溢出强制压缩前触发；`approval.Guard` 加 `PostTool` 观察回调，`app/guardhook.go` 的 `postToolHook` 与 bash 同沙箱/黑名单/审计，`hooksettings.go`/`auditlog.go`/`doctor.go` 事件表同步；测试 `TestMatchesTool`、`TestMatcherSkipsHookProcess`、`TestPostToolSeesResultSummary`、`TestPostToolHookMatcherSkipsOtherTools`、`TestPostToolHookTimeoutDoesNotBlockTurn`、`TestSummarizeResultBoundsText`、`TestConfiguredTimeoutBoundsHook`、`TestGuardPostToolObservesResult`。④ todo 每轮注入：既有 `extensions.todo` 已每轮注入清单，补 `TestTodoListInjectedEachTurn` 钉住（开启后第二轮请求含 `### Current todo list` 与条目，system 含 `## Todo Items`，关闭不变）。⑤ 只读子代理：既有 `research`（`tools.research` 组默认关、只读工具集、独立 session、共享回合预算、超时 2 分钟）补 `TestResearchIsOffByDefault` 与 `TestResearchTimeoutBoundsRun`，`researchTimeout` 改 `var` 便于测试缩短。⑥ provider 广度：出一页评估 [`_archive/not-doing/provider-breadth-evaluation.md`](_archive/not-doing/provider-breadth-evaluation.md)，结论本阶段 `reject`（不改默认面、不新增协议适配），给出触发条件与最小路径。行预算上调 app/runtime/approval/compact/hooks（带注释），`config.go` 拆出 `compactconfig.go` 守住 500 行上限；`facts.md` 重生成；`go test ./... -count=1` 与 `internal/archtest` 全绿。

## 7. P6 · 发布与人工验收（0.5–1 天）

**任务**
- 版本：v0.1.5 = P1；v0.2.0 = P2 + P3 + P4 + P5（P5 各项默认关、默认工具面不增长；CHANGELOG 写明默认工具面变化与迁移说明）。
- 真机走查：设置页「工具」卡片开关、默认面确认、旧配置迁移、v0.1.4 → v0.2.0 自更新 / 回滚；补做 v0.1.4 人工验证与真机 GUI 六场景（`2026-12-24-handover-log.md` §3.1 B）。
- 记录：走查结果写入 `2026-12-24-handover-log.md`；`docs/registry.json` 的 `as_of` 更新。

**验收标准**
- `release.yml` 成功，安装包 / 免安装版 / 增量包 / 签名清单齐全；自更新与回滚人工确认。
- 走查记录入库；`go test ./... -count=1` 与 `internal/archtest` 全绿。

> **完成记录（2026-12-19，本地部分）**：`mygo.json` 升 `0.2.0`、CHANGELOG 0.2.0 定稿（含默认面变化与迁移说明，同步 `internal/app/changelog.md`）；本地 `release.cmd 0.2.0 -notest` 成功，`dist/yy-0.2.0-windows-amd64/` 含 `yy.exe`（`--version` 为 `yy 0.2.0`）、安装包、`yy-0.2.0-windows-amd64.tar.gz`、签名更新清单（`signature`/`signature2`）、`install.ps1`、`SHA256SUMS`，并有免安装 zip；本地取上一版更新清单 TLS 超时，增量包留给 CI。`go test ./... -count=1` 与 `internal/archtest` 绿。**未完成**：推 `v0.2.0` 标签跑 `release.yml`（三作业与增量包）、真机走查（设置页工具卡片、默认面、旧配置迁移、自更新/回滚）与 v0.1.4 人工项——见 `docs/2026-12-19-release.md` 7 步与 `2026-12-24-handover-log.md` §82。

## 8. 依赖、排期与风险

| 阶段 | 前置 | 可并行 |
|---|---|---|
| P1 | 无 | 与 P0 并行 |
| P2 | P0 决策 | — |
| P3 | P2 | 与 P4 的 golden 录制部分并行 |
| P4 | P2、P3 | — |
| P5 | P4（按需） | — |
| P6 | P1–P5 | — |

- **默认极简是破坏性变更**：迁移策略（D-2）+ 设置页提示 + CHANGELOG；老用户可一键恢复全开。
- **5 份副本收敛期测试大面积变红**：一次提交只改组表与消费方，测试同次更新；全开 `DefaultInstructions` 输出必须逐字节不变（eval 指纹不刷）。
- **开关不删代码**：desktop / browser 实现与二进制体积不降（v0.1.4 实测 exe 66.19 MB）；减体积需另立“删除周”或 build tag（P5 后评估），本计划不承诺。
- **G7 lint 误伤**：只扫 `active`，豁免 `facts.md` / 实测 / 历史 / 目标 / `≤` / `≥` / `<!-- facts:ignore -->`。
- **安全承诺测试耦合文案**：只认 `2026-12-19-security.md` 的承诺锚点，不改正文措辞。
- **P3 可能超时**：`explainMCP` + 审计脱敏先交，CLI 红线拆 P3b，不阻塞 v0.2.0。
- **文档与测试同步**：改工具面/安全陈述时同步 `phase8_test.go`、`tools_schema_test.go`、`2026-12-19-security.md`、`README.md`；每次交付跑 `gofmt -l`、`go vet ./...`、`go test ./... -count=1`。

## 9. 不做清单（本计划期间）

- 不新增默认工具；任何新增原生工具必须同时给出删除 / 合并项，并默认关。
- 不接 browser-use；通用浏览器走 Playwright MCP `--persistent`（见 `2026-12-19-browser-use-research.md`）。
- 不做 agent-desktop 全量 61 命令；只读 MCP P0 按 `2026-12-19-agent-desktop-integration-plan.md` 单独排期（P5 后）。
- 不启动拆包 Phase 4（等维护痛点或 golden 基线稳定后再议）。
- 不做 OS 沙箱后续（真断网 / Linux 隐藏凭据 / macOS）、`yy serve` / daemon、移动端、i18n catalog 迁移（roadmap P4）。
- 不把调研的“缺口 + 采纳”直接变默认能力：每篇调研必须同时给“删 / 并 / 下线”清单（治漂移根因）。

## 10. 2026-12-22 追加阶段：git worktree 任务化与 Diff 能力补齐（P0–P5，已完成）

> 阶段计划与逐项验收见工作区计划文件 `.workbuddy/plans/2026-12-22-worktree-diff-plan.md`（不入库）与 [`2026-12-24-handover-log.md`](2026-12-24-handover-log.md) §102–§106；输入评估为 [`_archive/implemented/2026-12-22-worktree-task-gap.md`](_archive/implemented/2026-12-22-worktree-task-gap.md) 与 [`_archive/implemented/2026-12-22-diff-capability.md`](_archive/implemented/2026-12-22-diff-capability.md)。

**范围与结果**
- P0 基线归位：两篇输入文档按实测勘误（G4 失败残留的是新建分支；G2 缺按天 / 全部批量清理与满额提示；D6 的 hunk 动作可在只读 viewer 上只开按钮）。
- P1 入口与创建安全：composer 底部左侧 Local / 工作树菜单，首条消息发送前创建；失败回滚只删本次新建的分支与目录；`yy/<slug>-8hex` 自动命名；base 列表只读本地 refs。验收：`TestCreateWorktreeRollsBackOnFailure`、`TestAutoWorktreeBranch`、`TestWorktreeBases`、`TestWorktreeMenuCreatesOnFirstSend`、`TestWorktreeMenuNeedsGitProject`。
- P2 Git diff 数据源：只读 git diff（未暂存 / 已暂存 / 对 HEAD / 对分支 / 工作树 vs 基线），子命令白名单与数组传参，`+N −M`，阈值统一 2 MiB，`commitment:git-readonly`。验收：`TestParseUnifiedDiff`、`TestGitDiffRefValidation`、`TestGitDiffIgnoresExternalDiff`、`TestGitDiffOutputLimit`、`TestDiffLimitMatchesSnapshot`、`TestDiffStats`、`TestDiffGitSource`、`TestDiffGitSourceNonRepo`、`TestDiffGitSourceUnborn`、`TestWorktreeDiffAgainstBase`、`TestDiffSourceResetsPerChat`。
- P3 回流与可见性：聊天头部分支 badge（点击复制）、Diff 面板工作树来源的合并 / 丢弃（主工作区锁、二次确认、冲突 `merge --abort`、审计），`commitment:worktree-merge`。验收：`TestWorktreeBadgeShowsBranchAndCopies`、`TestWorktreeBadgeFallbacks`、`TestWorktreeMergeBackToBase`、`TestWorktreeMergeRefusedWhenDirty`、`TestWorktreeMergeConflictAborts`、`TestWorktreeMergeNeedsLock`、`TestWorktreeDiscardConfirm`。
- P4 修改痕迹：Diff 面板按文件分组的版本时间线（`v0` / `v1…` / `current`，带回合与步骤）与任意两版本对比；本次聊天来源的 hunk 级「撤销此段」经沙箱写回，写前记 `file-history` 副本供 `/undo` 还原，写审计，`commitment:hunk-undo`。验收：`TestDiffFileTimelineGroupsEdits`、`TestDiffFileTimelineCompareAnyTwo`、`TestDiffHunkRevertWritesFile`、`TestDiffHunkRevertRefused`、`TestDiffHunkRevertIsUndoable`、`TestDiffHunkRevertWriteFails`。
- P5 清理与收尾：工作树对话框「清理…」按 7 天前 / 全部批量清理，跳过有未合并提交、有未提交改动、git 无法判断、聊天正在运行与创建时间未知的工作树并列出原因；机器上满 25 个工作树时创建成功与 `/worktree list` 给出清理提示（不硬拒）。验收：`TestWorktreeCleanupSkipsRiskyAndUnknownAge`、`TestWorktreeCleanupConfirmList`、`TestWorktreeCountHint`。

**删 / 并 / 下线清单**
- 未删除任何模型工具、设置页或既有命令；默认工具面与提示词不变（`TestProductCoreGate`、`TestDefaultSurfaceBudget` 绿）。
- 合并：worktree 入口并入 composer 工具行与既有工作树对话框；清理入口并入同一对话框的「清理…」确认框；Diff 面板聊天来源由平铺行改为「文件 → 版本」两级列表，git 来源行与只读 viewer 保留。
- 不做 / 裁掉：G5 主工作区分支切换；自动 fetch；`.worktreeinclude`；编辑器 `DiffBase` 选项；二进制内容展示等其余 diff 能力仍按原评估搁置。
- 安全承诺：`docs/2026-12-19-security.md` 新增 `git-readonly`、`worktree-merge`、`hunk-undo` 三个锚点，由 `TestSecurityCommitments` 校验。
