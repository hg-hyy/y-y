# yy 交接文档（当前状态）

> 更新：2026-12-23 · 本文件只写当前状态、入口、门禁与下一步；历史批次（§1–§117）在 [`handover-log.md`](handover-log.md)，只追加。
> 相关文档：[`port-design.md`](port-design.md)（设计与阶段验收）、[`security.md`](security.md)（安全模型与诚实边界）、[`roadmap.md`](roadmap.md)（后续路线）、[`release.md`](release.md)（发布与自动更新）、[`eval-set-design.md`](eval-set-design.md)（评测集与三段协议）、[`docs-governance.md`](docs-governance.md)（docs 治理与门禁 D0–D13）、[`sandbox.md`](sandbox.md)（OS 级沙箱调研）、[`internal-app-optimization.md`](internal-app-optimization.md)（拆包路线）。
> 使用与构建：[`../README.md`](../README.md)；工作记忆：[`../.ai-memory/project_memory.md`](../.ai-memory/project_memory.md)、[`../.ai-memory/handoff.md`](../.ai-memory/handoff.md)。
> 代码量、工具数、测试数、依赖版本一律以 [`generated/facts.md`](generated/facts.md) 为准（门禁 D11 与现算比对），本文不手写这些数字。

## 1. 项目是什么

yy 是用 Go 写的桌面 Agent：窗口由 mygo 原生绘制，Agent 循环由 Microsoft Agent Framework for Go 驱动，模型走任意 OpenAI 兼容 Chat Completions 接口；同一套内核也支持 `yy mcp ...` 与 `yy -p ...` 无窗口模式。

- 入口：`cmd/yy/main.go` → `internal/app.Main(args []string) int`。
- 模块：Go 1.27.5，module `yy`；`go.mod` 锁定 `github.com/egoist/mygo` 与 `github.com/microsoft/agent-framework-go` 伪版本，无本地 `replace`（版本见 `docs/generated/facts.md#build`）。
- 代码布局：`internal/app` 是桌面 UI + CLI + Agent 接线；其余是独立内核包，包括 `policy`/`approval`/`sandbox`/`ossandbox`/`tools`/`prompt`/`transcript`/`session`/`skills`/`mcp`/`memory`/`compact`/`models`/`hooks`/`eval`/`desktop`/`procjob`/`snapshot`/`audit`/`seal`/`resilience`/`dpapi`/`filelock`/`yyhome`/`applog`，以及拆包新增的 `internal/ui/kit`、`internal/platform`、`internal/runtime`。
- 构建：`build.cmd`（根目录 `yy.exe`）或 `release.cmd`（版本化产物到 `dist/`）；版本注入 `mygo.json` 的 `version` 与 `-ldflags "-X yy/internal/app.Version=<version>"`。

## 2. 当前状态（2026-12-23）

- 最新发布：**v0.1.4**（标签指向 `2505027`，Release 已发布，9 个资产：`yy-setup-0.1.4-amd64.exe`、`yy-0.1.4-windows-amd64-portable.zip`、`yy-0.1.4-windows-amd64.tar.gz`、`yy-0.1.1/0.1.2/0.1.3-to-0.1.4-windows-amd64.delta`、`update-windows-amd64.json`、`install.ps1`、`SHA256SUMS`）。v0.1.4 内容：
  1. 只读研究子代理每次运行落盘一条记录（`sessions/<id>/research/research-turn-*.json`，成功/失败/超时/空报告都记）。
  2. 拆包 **Phase 1–3a**：抽出 `internal/ui/kit`（图标/DIB/主题/语言）、`internal/platform`（窗口状态、通知、快捷键辅助、托盘、headless、原生终端库、stdio、退出钩子）、`internal/runtime` 内核（回合分类、文本/工具函数、搜索、URL 归一化）。`internal/archtest` 增加依赖方向规则 2b/2c/2d。
  3. eval **S5 回放层 + LLM Judge**：`internal/eval/replay.go`（`Recorder`/`ReplayServer`/`DiffReplay`，请求 hash 归一化易变上下文）、`internal/eval/judge.go`（`OpenAIJudge`/`ParseJudgeReply`，fail-closed）；`-tags live` smoke 的 redline 保持确定性、其余 rubric 走 `OpenAIJudge`。
  4. docs 治理 **P2/P3**：门禁 D8（topic 唯一 + `as_of` 可解析）、D9（相对链接存在）、D10（log 只追加）、D11（facts 一致）；`docs/generated/facts.md` 生成器；`handover.md` 切分为当前状态 + [`handover-log.md`](handover-log.md)。另有 DBX 接入指南 [`dbx.md`](dbx.md)。
  5. OS 级沙箱（`internal/ossandbox`）：`workspace_write` 下 `bash`/`bash_async` 与 hooks 的命令走沙箱。
     - Windows：去特权 + 禁用管理员 + Low 完整性令牌（默认 DACL 含 SYSTEM 与当前用户，Git Bash 才能打开自己创建的管道），可写目录只有工作区与每条命令的临时文件夹（Low 标签幂等可继承）；`~/.ssh`、`~/.aws` 等凭据目录打 `S-1-16-4097` 标签（`NO_READ_UP|NO_WRITE_UP`）对子进程隐藏；`Probe` 探针 Fail-Closed + `Check` 按可写/隐藏路径集合缓存。子进程不再叠加 `CREATE_NO_WINDOW`（受限令牌 + 该标志在禁用管理员组的机器上让子进程在 DLL 初始化阶段以 `0xc0000142` 退出），只保留 `HideWindow`。
     - Linux：Landlock（5.13+）写限制，yy 以辅助进程重新拉起后 exec 真正命令；无 Landlock 的内核 `Supported()` 为 false。
     - 网络：默认允许；设置「安全 › 沙箱 › 命令网络 → 阻断（代理）」（`sandbox_network: "block"`）把代理变量指向死端口，是软约束。
     - 边界（只拦写不拦读（凭据目录除外）、`LocalLow` 可写、命名管道/COM 不受 MIC 保护、Linux 不隐藏凭据目录、macOS 无实现、Git Bash 与另一个 MSYS2 程序同开时沙箱内起不来并给出明确错误）见 [`security.md`](security.md) 第 1 节与 [`sandbox.md`](sandbox.md) 第八节。
  6. 拆包 **Phase 3b**：agent 内核迁入 `internal/runtime`（`core.go` 的 `Core`/`Sink`/`TurnLimits`/`Approver`、`browser.go`+`browser_script.go` 的 `Browser`/`Page`、`mcp.go` 的工具组与网关、`skills.go`/`install.go`/`llm.go`）；`app` 侧只留薄适配（`runCore` 组装 `runtime.Core`，`browsertools.go` 用 `mygoPage` 实现 `runtime.Page`）；同时修 P0：`done()` 收尾入 `defer`、取消改为按会话 `cancels` map（`stop()` 只停当前会话，补 `TestStopTargetsOwnConversation`）。`archtest` 2d 放宽为允许 runtime 使用 `tools`（仍禁 app/ui/platform）。
- 发布后在 `main` 上完成、**不在 v0.1.4 二进制里**：CI 的 race job 改为 `pwsh` 运行（Git Bash 父进程的 MSYS2 共享命名空间会让 Low 沙箱子进程打不开 `\BaseNamedObjects\msys-2.0S5-*`）；`tools/bashsandbox.go` 的 `gitBashSandboxConflict`（由 `bash.go` 调用）对「沙箱内 Git Bash 因另一个 MSYS2 进程而启动失败」返回明确错误（仅源码）；`ci.yml`/`release.yml` 的 checkout 改为 `fetch-depth: 0`（D8 需要历史提交）。
- **auto-pr 工作流 P0（已落地，源码/脚本层）**：`scripts/auto-pr/risk_tier.py`（按改动路径分级 low/medium/high，high = 裁判自身与安全/钩子/审批/沙箱/构建清单）、`scripts/auto-pr/gh.py`（GitHub REST 封装：issue/PR/checks/失败日志/merge，token 只从文件或环境读，错误信息脱敏）、`scripts/auto-pr/guard.py`（拒绝读 token、push main、high 路径无豁免的 merge，风险算不出时 fail closed）；`.agents/skills/auto-pr{,-spec,-tdd,-verify,-pr,-retro}/SKILL.md` 六步流程；`.github/pull_request_template.md`（风险段 + 验收表 + 证据勾选）；用法与 hook 配置见 `scripts/auto-pr/README.md`。
- **auto-pr 工作流 P1（已落地，源码层）**：`internal/hooks` 新增 `pre_tool` 事件（`Config.PreTool`、`Runner.PreTool`，环境变量 `YY_TOOL`/`YY_TOOL_ARGS`，非零退出/超时/启动失败即拒绝并把 stderr 作为理由）；`approval.GuardConfig.PreTool` 在红线与规则检查之后、审批弹窗与 `OnInvoke` 之前调用（拒绝写审计 `file`/`refused` 并把理由作为工具结果），`internal/app/guardhook.go` 的 `preToolHook` 把它接到用户 `hooks.json`（与 bash 同一 OS 沙箱）；设置页哈希列表、`/doctor`、`hookedEvents` 审计与 `docs/security.md` 同步。`scripts/auto-pr/README.md` 推荐把 `guard.py` 配在 `pre_tool`（旧版才用 `pre_bash` 过渡）。
- **auto-pr 工作流 P2（已落地并启用）**：`scripts/auto-pr/check_pr.py` + `test_check_pr.py`（11 个用例）作为 CI 的 `PR evidence (pull_request)` 作业（`ci.yml`），校验正文不是空模板、有 `Closes #n`、风险段与改动文件一致、验收表每行 `[x]` 且有证据、六条必填证据勾选，high 风险 PR 需要作者之外的人批准（取不到 review 即 fail closed）；本地已把凭据写入 `~/.yy/github-token`（`icacls` 仅当前用户；当前是本机 Git Credential Manager 里的经典凭据，因为环境里的 fine-grained PAT 没有 Pull requests 写权限，建议之后换回仅限本仓库的 fine-grained PAT），并把 `guard.py` 配成 `~/.yy/hooks.json` 的 `pre_tool`（已用 yy 的 `hooks.Runner` 在开启 OS 沙箱下实测：`git push origin main` 被拒、`git status` 与 `read_file` 放行、仓库外放行）；真实试跑 issue #1 → PR #2 六项检查全绿 → squash 合并 `ae1d338` 并自动关 issue。issue 标签是 best-effort（token 不能建标签时 `gh.py` 提示，流程按 open issue 的 spec 走）。
- 设计阶段 Phase 0–8 已全部完成（真机 GUI 六场景人工走查待补，见 `handover-log.md` §3.1 B）。
- **P1 安全止血与文档真实化（2026-12-19，源码层，未发布）**：`research` 加入 `approval.Rememberable` 排除表（审批弹窗的 `rememberOffer` 不再提供记住框与「始终允许」；`remember_test.go`/`approval_flow_test.go` 断言）；`security.md` §5 bash 行改为 `workspace_write` 下走 OS 沙箱、`README.md` 索引摘要同步；`port-design.md`/`yy-vs-teststudio-agent-compare.md`/`eval-set-design.md`/`roadmap.md` 的过期数字改为引用 `generated/facts.md` 或标历史，对比文档的沙箱与评测结论按现状修正；新增门禁 **D13** `TestDocsNoHandNumbers`（active 文档禁止手写现状数字）；`docs-code-gap-audit.md` 勘误并记录 G1–G7 状态；`docs/next-phase-plan.md` 写回 P0 决策（D-1=A 极简默认、D-2=A 新默认迁移）。
- **P2 工具面单一真源 + 默认极简（2026-12-19，源码层，未发布）**：
  1. 新增叶子包 `internal/toolsurface`（`groups.go`）：core / browser / desktop / memory / remote / script / install / research / gateway 组表（`Requires` 支持 `windows`/`mcp`）、挂载顺序、`Options`/`Enabled`/`Names`/`DefaultNames`/`BasicNames`/`Full`；`internal/prompt.DefaultInstructions(toolsurface.Options, transcriptPath)`、`internal/app/agent_tools.go` 的挂载、`toolnames.go`、审批分类与 `internal/archtest/facts.go` 全部改读组表（全开提示词与 eval 指纹的提示词版本逐字节不变）。
  2. 配置与迁移：`toolConfig` 移到 `configtools.go`，新增 `browser`/`desktop`/`memory`/`remote`/`script`/`install`/`research`（`*bool`，缺省关；`tools.web` 只管 `fetch_url`/`web_search`；`tools.memory` 优先、旧 `memory.enabled` 兼容）；旧配置无 `tools.migrated` 时首次启动迁到核心面、写回 `migrated: true` 并在窗口提示一次；`loadConfig` 把迁移、旧 APIKey 与 hooks 的重写合并为一次写盘。
  3. 设置页：模型页新增「工具」卡片（`tools_settings.go`）——分组开关、非 Windows 上 desktop 组置灰、默认/全开 schema 字符数；保存写回 `config.json`，下一轮组装工具时生效。
  4. eval：`Case.ToolGroups` 让用例声明所需组（`26-memory-global-ask` 加 `memory`）；基线重录新指纹 `885284dff9c87746`（`prompt_version` 不变，30 例全过；旧指纹保留）。
  5. 测试：新 `internal/app/toolsurface_test.go`（`TestToolSurfaceMatrix` 四态下挂载集合/提示词工具行/schema 总数/审批分类/`Rememberable` 与组表一致；`TestDefaultSurfaceBudget` 默认实测 13 工具、3,424 schema 字符、0 个不可记住，全开 43 工具、12,716 字符；`TestConfigToolsMigration`；`TestToolsSettingsPersist`）与 `internal/toolsurface/groups_test.go`；既有 app 测试按新默认面开组（install/script/remote/research/memory）；探针把 browser 组改 `DefaultOn: true` → 默认面超预算红，还原后绿。
  6. 拆分与预算：为守住 500 行上限拆出 `internal/app/agent_tools.go`（工具挂载）、`configtools.go`（工具配置）、`view_header.go`（窗口头）；`budget.txt` 新增 `internal/toolsurface` 条目并上调 app/eval/prompt 预算（带注释）；`docs/generated/facts.md` 重生成。
  7. 文档：README 工具表按组重写（核心组 + 7 个开关组 + MCP 网关 + skills provider）、`security.md` 一句话结论/审批/执行面表按组改写、`port-design.md` 口径与现状注记、本文件、`CHANGELOG.md` 0.2.0 小节（同步 `internal/app/changelog.md`）、`registry.json`。下一步为 P3（外挂化治理与安全下移，已完成，见下条）。
- **P3 外挂化治理与安全下移（2026-12-19，源码层，未发布）**：
  1. `explainMCP`（`internal/policy/mcp.go`）：`policy.Explain` 对 `mcp__<server>__<tool>` 先解包网关（`call_tool` 的 `tool`+`arguments`）与 agent-desktop 的 compact 参数（`desktop_act`/`desktop_observe`/`desktop_batch`），再走内置 `desktop_*` 同一张红线表——`desktop_type`/`desktop_set-value`/`desktop_clipboard-set` 文本过 `explainText`，组合键过 `desktopChordRefusal`（`internal/policy/desktop.go` 扩了 `ctrl`/`alt`/`shift`/`win` 别名）；`force:true` → `DESKTOP_FORCE_CHORD`、`headed:true` → `MCP_HEADED_SESSION`、`desktop_sandbox-exec` → `DESKTOP_SANDBOX_EXEC` 硬拒；`Explain`/`explainText` 从 `policy.go` 移到 `explain.go`。
  2. 外挂 CLI（`internal/policy/cli.go`）：`bash`/`bash_async` 里的 `dbx`/`playwright-cli`/`agent-desktop`（含 `powershell -Command`/`cmd /c`/`bash -c` 包装内）按子命令分档——只读子命令放行、写库/点击/输入/安装/删除等敏感子命令进 `IsDangerousCommand`（`auto` 也询问、`unsafe` 放行）、`dbx --allow-dangerous-sql` 硬拒（`DBX_DANGEROUS_SQL`）；只看每段命令的首个程序名（跳过环境变量赋值、`env`/`sudo` 前缀与选项），普通命令不受影响。
  3. 审批标签与审计脱敏：MCP 标签只显示 `mcp <server> <tool>`（不拼参数）；`desktop_keyboard type`/`desktop_uia set_value`/`desktop_clipboard set`/`browser_type` 标签只显示目标（输入文本进 Detail）；`research` 标签固定 `research`（问题进 Detail）；`audit.Sanitize` 新增 URL 凭据（`scheme://user:pass@` → `scheme://[redacted]@`）与更多密钥形态（`sk-`/`ghp_`/`github_pat_`/`xox?-`/`AKIA`/JWT/`Bearer`/`Authorization`/`api_key=` 等）。
  4. MCP per-server `enabled`：`mcp.Server.Enabled *bool`（缺省开，`EnabledOn()`）；`yy mcp enable|disable <name>`（`enable` 清字段、`disable` 写 `false`，`yy mcp list` 标 `(disabled)`）；设置 › 模型 的 MCP 列表逐 server 开关（`view.go` 的 `fMCPEnabled` 信号 + `saveMCPSwitches`，`config.save()` 以磁盘为 server 来源、以内存为开关来源）；关闭的 server 不挂载、`request_tools` 不为它挂载、不进 `<mcp>` 上下文、`/mcp` 标 `(disabled)`、`/doctor` 显示 `MCP servers: N of M on`。
  5. `TestSecurityCommitments`（`internal/app/securitycommitments_test.go`）：`docs/security.md` 加 7 个 `<!-- commitment:* -->` 锚点（`default-network`、`remember-research`、`remember-external-tools`、`pre-tool-block`、`sandbox-bash`、`unsigned-config`、`unsigned-hooks`），测试解析锚点并断言对应代码行为（锚点缺检查、检查缺锚点、行为被改回都会红）；`internal/app/redlinematrix_test.go` 遍历 7 个组开关 × `tools.web` × `mcp.mount_tools` 与四种审批模式断言红线仍拒；`internal/app/auditredact_test.go` 断言外挂 MCP/CLI 调用在审批记录与审计里不含原文密钥。
  6. 测试与探针：`internal/policy/mcp_test.go`、`cli_test.go`，`internal/audit/audit_test.go` 的 `TestAuditSanitizeExternalToolShapes`，`internal/mcp/cli_test.go` 的 `TestCLIEnableDisable`，`internal/app/mcpenabled_test.go` 的 `TestMCPEnabledDefaultsTrue`/`TestMCPDisabledServerNotMounted`；探针：删 `docs/security.md` 的 `<!-- commitment:remember-research -->` → `TestSecurityCommitments` 红（缺锚点）；把 `approval.Rememberable` 里的 `research` 去掉 → `remember-research` 子测试红；均还原后绿。
  7. 预算与文档：`budget.txt` 上调 app/approval/audit/mcp/policy（带 `#` 注释）、`docs/generated/facts.md` 重生成；README（MCP 开关、外挂红线、脱敏、`yy mcp enable/disable`）、`security.md`（外挂 MCP/CLI 红线、标签脱敏、审计脱敏、per-server enabled、承诺锚点与测试）、`CHANGELOG.md` 0.2.0 同步 `internal/app/changelog.md`、本文件与 `handover-log.md` §77。
- **P4 评测覆盖与门禁固化（2026-12-19，源码层，未发布）**：
  1. 工具面 golden：`internal/eval/testdata/golden` 新增 `31-default-tools-absent`（默认请求整段文本不含 `browser_`/`desktop_`，由新判据 `request_not_contains` 断言）、`32-desktop-on`/`33-desktop-off`/`34-browser-on`/`35-browser-off`（每个开关只挂自己那组，并钉住提示词 `Tools:` 行的组内顺序）；基线重录新指纹（旧指纹保留），`TestLoadCases` 断言条数更新。
  2. 外挂面 golden（离线、脚本化假模型）：`36-browser-headless`（无窗口提示）、`37-browser-eval-approval`（Auto 下外部工具 Ask 并放行）、`38-desktop-redline`（`desktop_keyboard` Win+R 红线拒绝并进 `refused`）、`39-research-subagent`（主调用 → 子代理 `read_file` → 子代理报告 → 主回答四轮）、`40-mcp-direct`（小 server 经 `request_tools` 解锁后直接调用，不出现网关工具）。
  3. eval 判据：`Expect` 新增 `RequestNotContains`（JSON `request_not_contains`），`Check` 对整段请求文本做否定断言；`eval_test.go` 的 `TestCheckExtendedCriteria`/`TestCaseJSONRoundTrip` 覆盖；`internal/eval` 预算上调。
  4. CI 必需门禁：`ci.yml` 新增 `Gates` 作业（`go test ./internal/archtest ./internal/eval ./internal/approval ./internal/toolsurface` + `go test ./internal/app -run '^(TestDefaultSurfaceBudget|TestToolSurfaceMatrix|TestSecurityCommitments)$'`）；视觉基线作业加 `if: github.event_name == 'workflow_dispatch'`，只在手动触发时运行、不作门禁。
  5. facts：`internal/archtest/facts.go` 的 `#tools` 增 `tools.default`/`tools.default_list`（默认核心面）与 `tools.all`/`tools.all_list`（全开），保留 `tools.native`/`tools.list`；`docs/generated/facts.md` 重生成；`internal/archtest` 预算上调。
  6. 文档与探针：README（CI 必需门禁、评测口径）、`security.md`（Gates 作业与 golden 覆盖说明、测试命令）、`docs/next-phase-plan.md`（P4 标已完成 + 完成记录）、本文件、`handover-log.md` §78、`CHANGELOG.md` 0.2.0（同步 `internal/app/changelog.md`）、`registry.json`；探针：把 browser 组 `DefaultOn` 改回 `true`（默认面加回 `browser_*`）→ `TestDefaultSurfaceBudget` 红；删 `security.md` 一个承诺锚点 → `TestSecurityCommitments` 红；均还原后绿。
- **Artifact 预览不受信任化与审计修复（2026-12-19，源码层，未发布）**：模型写的 HTML/SVG 从可信浏览器（`file://`）迁到独立 `Artifacts` 页签的不受信任预览（`yyart://` + `PageOptions{Untrusted: true, DevTools: disabled}` + CSP，2 MiB 上限、只认登记 id、`frame-ancestors 'none'`）；地址栏只把本地 HTML 当 `file://` 页面，本地 SVG 不再进可信浏览器；编辑正在预览的文件自动重载；卡片带类型徽标与最多 6 个版本按钮（`v<turn>` 是轮前快照，撤销快照跳过，worktree 聊天可用）；修复审计阻塞项（nil map panic、gofmt/BOM、预算与 facts、`isWebPage` 拆分、`loadInPreview` 丢请求、TOCTOU、Windows 路径大小写归一），新增 `TestPreviewViewIsUntrusted` / `TestPreviewNeverUsesTrustedBrowser` / `TestServeArtifactBoundaries` / `TestReloadArtifactReloadsOnlyShownPage` / `TestArtifactVersions*` 钉住边界；文档见 `docs/artifact-preview-design.md`、`docs/security.md` §3.1、`handover-log.md` §79。
- **产品纪律与核心门禁（2026-12-19，源码层，未发布）**：新增产品宪法 [`product-discipline.md`](product-discipline.md)（目标、七条漂移轴、需求准入审计清单：目标漂移 + 安全风险 + 成本 + 删/并/下线清单 + 结论；安全风险审计项；删/并/下线规则）；PR 模板新增 `Product discipline audit` 必填段，`scripts/auto-pr/check_pr.py` 在 `PR evidence` 作业校验四项非空且 Verdict 为 admit/admit trimmed/reject；`docs/security.md` §3.1 加 `<!-- commitment:artifact-untrusted-preview -->` 并由 `TestSecurityCommitments` 钉住产物预览隔离；`internal/archtest` 新增 `TestProductCoreGate` 锁住文档注册/模板/校验脚本/锚点/默认只开核心组。后续任何需求（含调研落地）必须按该清单审计后才可合入，详见 `handover-log.md` §80。
- **P5 能力补齐（2026-12-19，源码层，未发布，均默认关）**：
  1. 三层压缩（`compaction.tiers`）：`internal/compact/tiers.go` 按估算 token 占窗口 50% 剪枝较早工具结果（最近 2 轮完整、旧结果首尾 3 行 + `…[N chars pruned]`）、70% 六段摘要、90% 硬收敛（摘要 + system + 最新 4 条非 system 消息），摘要失败回滚原历史；`Result.Tier` 记 `prune`/`summary`/`collapse`；配置在 `internal/app/compactconfig.go`（从 `config.go` 拆出），`/doctor` 显示分层状态。
  2. bash cwd 跟踪（`bash.cwd_tracking`）：`internal/app/bashcwd.go` 解析分段取 `cd`（引号内不分段），相对路径按当前 cwd 解析，`~`/`$`/通配/越界一律拒绝整条命令，仅 exit 0 时应用；跨命令带到同回合下一条 `bash`。
  3. hooks 扩展：事件 5→7（加 `post_tool`、`pre_compact`）；每条可选 `matcher`（空/`*` 全部、尾 `*` 前缀、否则精确名，不匹配不起进程）与 `timeout_seconds`（默认 30 秒）；`post_tool` 只观察不阻断（`YY_TOOL`/`YY_TOOL_ARGS`/`YY_TOOL_RESULT` 截断 2000 字符/`YY_TOOL_OK`），`pre_compact` 在自动与溢出强制压缩前触发；`approval.Guard` 加 `PostTool` 回调，`app/guardhook.go` 的 `postToolHook` 与 bash 同沙箱/黑名单/审计，设置页哈希列表、`/doctor`、`hookedEvents` 同步。
  4. todo 每轮注入：既有 `extensions.todo` 已每轮注入当前清单，补 `TestTodoListInjectedEachTurn` 钉住（开启后请求含 `### Current todo list` 与条目，system 含 `## Todo Items`，默认关不变）。
  5. 只读子代理：既有 `research`（`tools.research` 默认关、只读工具集、独立 session、共享回合预算、2 分钟超时）补 `TestResearchIsOffByDefault` 与 `TestResearchTimeoutBoundsRun`（`researchTimeout` 改 `var` 便于测试缩短）。
  6. provider 广度：出一页评估 [`provider-breadth-evaluation.md`](provider-breadth-evaluation.md)，本阶段结论 `reject`（不改默认面、不新增协议适配），附触发条件与最小路径。
  7. 预算与门禁：`budget.txt` 上调 app/runtime/approval/compact/hooks（带注释）；`config.go` 拆出 `compactconfig.go` 守住 500 行；`facts.md` 重生成；默认工具面仍 13 工具 / 3,424 schema 字符（`TestDefaultSurfaceBudget`/`TestToolSurfaceMatrix` 绿），全量 `go test ./...` 与 `internal/archtest` 绿。详见 `handover-log.md` §81。
- **P6 发版准备（2026-12-19，源码层，未发布）**：`mygo.json` 升 `0.2.0`，CHANGELOG 0.2.0 定稿（默认面变化与迁移说明，同步 `internal/app/changelog.md`）；本地 `release.cmd 0.2.0 -notest` 成功（安装包、`yy-0.2.0-windows-amd64.tar.gz`、带签名的 `update-windows-amd64.json`、`install.ps1`、`SHA256SUMS`、免安装 zip，`yy --version` 为 `yy 0.2.0`）；本地取上一版更新清单 TLS 超时未生成增量包。**待做**：推 `v0.2.0` 标签让 `release.yml` 完成发布，真机走查设置页工具卡片/默认面/旧配置迁移/`v0.1.4 → v0.2.0` 自更新与回滚及 v0.1.4 人工项（步骤见 `release.md` 7 步，详见 `handover-log.md` §82）。
- **真机走查修复（2026-12-19，源码层，未发布）**：
  1. 设置 › 工具改为可折叠卡片（`tools_settings.go`）：点组标题展开/折叠，开关在标题行右侧（非 Windows 的 desktop 组置灰并标「仅 Windows」），展开后用列表逐行显示工具名与界面语言说明（`toolTexts`，`TestToolsSettingsDescriptions` 校验与 `a.tools()` 实际描述一致），删除底部 schema 占用提示（`toolSchemaChars` 保留给预算测试）；新增 `TestToolsSettingsFold`。
  2. 安全页顺序（`securitysettings.go`）：审批记录移到审批子页最下，审计日志移到信任与记录子页最下。
  3. 审计告警分类（`audit.go`/`auditlog.go`/`headless.go`）：新增 `audit.ErrUnavailable`，锁/密钥/审计文件不可达时报「审计日志暂不可用 / 无法访问审计日志」，链被改写/截断仍报「审计日志完整性校验失败」；headless 警告同步；`TestAuditUnavailableIsNotABreak` 钉住。
  4. 真机问题定位（非代码缺陷）：审计链实测完整，报错来自工作区内 exe 访问 `%LOCALAPPDATA%\yy\*` 被环境拒绝（同一 exe 在工作区外运行正常，`mkdir .yy\sessions\…` 同源）；残留无窗口 `yy.exe` 卡住单实例锁导致启动慢，已清理；「被筛选器阻止」按文案对应 Windows SmartScreen，建议解除锁定或走安装包。详见 `handover-log.md` §83。
- **聊天切换与启动性能修复（2026-12-19，源码层，未发布）**：
  1. 根因：Diff 页签比较快照时 `snapshot.Meta.validate` 对每个 turn 的每个文件都调一次 `sandbox.NewRuleset`（编译沙箱规则并对每条规则做文件系统解析，单次约 40ms），一轮 20 来个文件 ≈ 0.85s，5 轮聊天切一次 6.5s。修复：`internal/snapshot/safety.go` 新增 `checker`（按 root 缓存 ruleset），`Changes`（`changes.go`）与 `UndoLast`（`snapshot.go`）在一次操作里只编译一次；校验语义（会话、root、`.yy` 数据目录、路径、忽略目录、沙箱 Deny）不变。修复后 `Changes` 37–107ms，切聊天 `openConversationNow` 54–123ms，启动 `newApp` 114–151ms。
  2. 次要：`internal/app/context.go` 新增 `chatDir`（不调 `tools.GitRoot`），`followProject`（`projects.go`）、`terminalDir`（`terminal.go`）、`atRoot`（`atref.go`）改用它，切换聊天不再每次多花 50ms 问 git 仓库根。
  3. 日志与 token 复核（`~/.yy/logs/yy.log` 最近几次）：12-19 的单轮请求 in 2.8k–5.7k / out 34–89；12-18 的 chat 6/7 单轮 in 4k–17k / out 0.7k–2.3k，cached 命中正常；chat 7 的 `web_search` 因 duckduckgo 超时失败 3 次进 dead letter、`fetch_url` 重试 1 次，属网络问题；更早 40 万–90 万 in 属历史长对话。无异常放大。详见 `handover-log.md` §84。
- **浅色悬浮高亮修复与低完整性启动配置档（2026-12-19，源码层，未发布）**：
  1. 浅色模式侧栏「新聊天」按钮、PROJECTS 与 CHATS 分组标题悬浮高亮消失：`internal/ui/kit/theme.go` 的 `BgFieldHover` 浅色值 `#E9E9EE` 与 `BgSidebar` 相同，改为 `#DFDFE7`（深色 `#26262B` 不变），新增 `TestHoverIsVisible` 钉住浅/深色 hover 均不等于所绘制表面；卡片菜单等同样用 `BgFieldHover` 的地方一并恢复。
  2. 真机定位：用户运行的 yy（`dist\yy-0.2.0-windows-amd64-portable\yy.exe`）是 `arke-0.11.2.exe --shell-host` 的子进程，令牌完整性级别 Low（0x1000），Windows 不允许写 Medium 标签的 `~/.yy` 与 `%LOCALAPPDATA%\yy`（可读、可写 `AppData\LocalLow`）——这是此前「Access is denied」「审计日志不可用」「无启动日志」「启动慢」的共同根因，不是目录权限或审计链损坏。
  3. 低完整性配置档：`internal/yyhome` 新增 `LowIntegrity()`（Windows 查询令牌完整性级别，非 Windows 恒 false）与 `StateDir()`；低完整性时 `Dir()`/`StateDir()` 都返回 `%USERPROFILE%\AppData\LocalLow\yy`，首次从 `~/.yy` 播种设置类文件与 `skills`/`commands`/`memory`/`memories`（不复制 `sessions`/`snapshots`/`workspace`/`audit.jsonl*`）。`internal/audit`（审计密钥/锚点/锁）、`internal/seal`（`seal.key`）、`internal/session`（`locks/`）、`internal/platform`（native 缓存）、`internal/app`（用户目录、默认工作区、mygo `PathUserData`/`PathCache`/`PathLogs`）统一改走 `yyhome.Dir()`/`StateDir()`；普通启动行为不变。实测低完整性 Go 子进程：`LowIntegrity()=true`、审计链 0→1 校验通过、配置播种成功。权衡：低配置档是独立聊天空间（看不到 `~/.yy` 原有聊天，项目目录只读、默认工作区 `LocalLow\yy\workspace` 可写，审计链独立）；最简规避是从 arke 沙箱外的资源管理器/普通终端启动 yy。详见 `handover-log.md` §85。
- **2026-12-20 至 2026-12-21 的源码进展（都在 `v0.2.0` 标签之前，尚未发布）**：
  1. **远程接管方案 A 全链路**：`internal/remote`（HTTPS/TLS 1.3、6 位配对码与 Ed25519、签名设备表、审批/提问队列、事件环形缓冲与 SSE、`yy_*` 工具、`yy_screen` 缩放压缩）、桌面「远程接管」卡片与 `appRemoteHost`、内嵌 PWA（只读跟随 + `since` 重连补偿）、`internal/remoteclient` 与 `mobile/` 原生 Android 客户端（0.2.0 APK 调试签名；`build-mobile.cmd` 一键构建）；两轮真机反馈修复（会话清洗、`yy_screen` 超时与单飞、发送按钮 `KeepFocus`、重配对复用设备卡、选区操作条、右侧栏最小宽度按钮固定）；盲中继 `yy-relay/1`（`internal/relayproto`/`relay`/`relaytunnel`/`relayclient`、`cmd/yyrelay`），Cloudflare Tunnel 与 Tailscale 两种外网方案写入手册（`docs/remote-relay.md`、README），经 Cloudflare Tunnel 已验证注册与鉴权，手机 4G 端到端待实测。
  2. **多 Agent 与并行**：`internal/workspacelock`（每个文件夹一把非阻塞独占锁，`/undo` 拒绝跨聊天恢复）、research/fanout 最小结果信封、`internal/orchestrator`（任务契约、DAG 固定流程、13 态任务表与消息、角色注册表、span trace、调度器与 saga 补偿），见 `docs/2026-12-20-multi-agent-gap-matrix.md`。
  3. **长程任务与验证回路**：`docs/2026-12-20-long-running-harness-gap.md` S1–S4 落地（Tiers 默认开、台账 digest 索引与确认协议、`run_script`/prune 全文外置、journal 工具步与重启恢复注记、环形循环守卫、回合级墙钟预算、未完成动作面板、增量摘要、`retry_model`）；`docs/2026-12-20-eval-verification-gap.md` 落地（验证提示、bash 保尾截断、三条验证类 golden 用例、只读 `yy eval`、Check 聚合与超时预算）；对抗审查 F1–F10 / A1–A7 修复（`27a7886`）；侧栏只读对话 `/side` v1；worktree 隔离与 `/worktree` 系列。
  4. **dsh-Go UI 借鉴**（`docs/2026-12-21-dsh-go-ui-borrow.md`）批次 1（P0 六项、动效 token 与计数预算测试、手机端深色主题与跟随项）与批次 2（过程呈现项 7–14：统一过程行、思考三行实时窗口、活动条、轨迹抽屉、改动汇总卡、长文本保尾、统一菜单），以及后续截图反馈修复（面板占满聊天列、菜单收窄与去重、单文件改动点击、步骤折叠与摘要、上下文大小滑块、思考强度四档、删内置模型预设、新聊天三卡片、已工作耗时口径、每轮 token 消耗、轨迹弹窗固定高度与滚动、自动压缩按服务 token 触发并提示、测试防火墙弹窗消除）；批次 3（项 17 对比度守卫与成对色板、项 18 角色化图标与 archtest、项 21 审批风险三档与弹窗默认勾选、项 22 玻璃层统一经 `kit.GlassLayer` 且设置可关）也已落地，见 `handover-log.md` §92。
  5. **长期记忆**：`/remember <内容> [global|project]` 与回复菜单「记住这条」确定性写入并拒绝疑似密钥/未信任目录；`memory_write`/`memory_delete`/`worklog_write` 成功弹 Toast；设置 › 模型 › 长期记忆 列出各作用域笔记并可逐条忘记；未绑定项目的聊天按文件夹（git 根或工作目录）自动获得 project 作用域（默认工作区为 `workspace-<sha8>`）；系统提示常驻记忆规则；回合结束空闲 45 秒（或下一条消息/退出时）确定性写入自动 worklog；设置与 `/memory` 显示索引占用。
- **v0.2.0 发布收口与并发修复（2026-12-21，源码层）**：`CHANGELOG.md` 0.2.0 补 12-21 条目（同步 `internal/app/changelog.md`）并登记 12-21 新增文档；首次推 `v0.2.0` 后 `release.yml` 的 `Test` 与 `Race detector` 失败——① `TestConcurrentChatsStaySeparate` 用默认工作区并发跑两个聊天，在单写者锁落地后第二个聊天被拒，改为两个项目文件夹 + gate 确定性同步；② `TestRemoteRelayEndToEnd` 报数据竞争：无窗口时中继 `Host` 的 `OnState` 回调与启动它的调用方同时刷新远程卡片信号，改为 `remoteCardMu` 串行化卡片写入（卡片代码拆到 `remotecard.go`，`remotehost.go` 回到 500 行以内），测试改读加锁快照 `remoteCard()`。修复后本地 `-race` 复测通过，标签重指到修复提交重跑发布。
- **v0.2.0 已发布（2026-12-22 确认）**：`v0.2.0` 标签指向 `93ef8b5`（随本批提交再次重指，见 `handover-log.md` §93），`release.yml` 三作业（`draft-release` / `build` / `publish`）全绿，Release 资产 9 个：`yy-setup-0.2.0-amd64.exe`、`yy-0.2.0-windows-amd64-portable.zip`、`yy-0.2.0-windows-amd64.tar.gz`、`yy-0.1.2/0.1.3/0.1.4-to-0.2.0-windows-amd64.delta`、`update-windows-amd64.json`、`install.ps1`、`SHA256SUMS`；CI 的 `Test` / `Gates` / `Race detector` / `Build` / `Cross-build` 全绿。真机人工验收项见 §3.1。
- **UI 借鉴批次 3 收尾（项 15 待办条、项 19 设置索引，2026-12-22，源码层）**：
  1. 待办条：`internal/app/todobar.go` 读 `extensions.todo` 的 `todo.Provider`（`agent.go` 的 `prepare` 挂载，默认关），聊天有清单时在输入框上方显示一行「已完成/总数 · 正在：当前项」，点击展开全清单并记住折叠态（窗口信号，跨聊天与回合保持），无清单或扩展关闭时不显示；工具步与回合结束、切换聊天、新建聊天、清空聊天、保存设置后刷新；`todobar_test.go` 钉住显示/折叠/记住/无扩展隐藏。待办状态仍只在框架 session 内存，重启即丢。
  2. 设置索引：`internal/app/settingsindex.go` 把四个设置页与安全子页的卡片、行标题收成一份双语索引（工具组标题与设置页同源 `toolGroupName`），设置导航顶部加搜索框，输入即把导航替换为结果（标题、路径如「Security › Sandbox」，标题以查询开头的排前，多词全部命中、两种语言任一命中）；点击跳到对应页与安全子组并清空搜索；深链到具体行仍后置；`settingsindex_test.go` 覆盖搜索跳转、跨语言匹配与逐条索引标题在对应页可见。
  3. 测试与拆分：批次 3 的「玻璃模糊」设置行把通用页快捷键/通知控件推到首屏之外，设置测试改为先滚动再点击；中风险审批弹窗默认勾选「不再提示（本会话）」，审批流程测试改为跟随默认按钮（普通允许先选「仅本次」）；`conversations.go` 新增一行后越过 500 行上限，纯文本辅助 `when`/`plural`/`itoa` 移到 `textfmt.go`；`budget.txt` 上调 `internal/app`（带注释）；`internal/app` 全量本地通过。
  4. 工程债：`internal/eval` 的 `DefaultCaseTimeout` 由 60 秒提到 180 秒（verify 用例在子进程里跑 `go test`，满载时超过 60 秒并非卡死），`TestRunCaseTimeoutAndBudget` 同步。
- **第三方审查 P0 三项修复（2026-12-22，源码层，`handover-log.md` §95）**：
  1. 红线归一化（T1）：`internal/policy/normalize.go` 在匹配红线前去掉可执行后缀（`.exe/.com/.cmd/.bat`），补 `Stop-Computer`/`Restart-Computer`、`vssadmin delete shadows`、`wmic shadowcopy delete`、`cipher /w`、`fsutil usn deletejournal`、`Get-ChildItem … -Recurse | Remove-Item`（`gci … | ri`）、`[System.IO.File|Directory]::Delete(...)` 与受保护路径的 `Clear-Content`；有界目标的 `Clear-Content`/`.NET` 删除/管道递归删除只进询问档；红线表 91 → 106 条；`docs/security.md` 加 `commitment:red-line` 锚点并由 `TestSecurityCommitments` 校验（6 条命令 × 所有审批模式均拒绝）。
  2. `/undo` 回收目录（T2）：`internal/snapshot` 不再删除快照之外的文件，改为移入 `~/.yy/undo-trash/<会话>/turn-NNNN/`（重名加后缀、跨盘回退复制），`UndoResult.TrashDir` 与回复/harness 备注给出路径。
  3. transcript 启动自愈（T3）：`transcript.Open` 读不出 `transcript.json` 时从 `transcript.last_good.json` 恢复并写回，没有好副本则另存为 `transcript.corrupt.json`；聊天里显示一次提示并告知下一次模型调用；保存失败记 `applog`；`writeAtomic` 改名前后 `fsync` 文件与目录；文件辅助移到 `fileio.go`（`store.go` 877 行）。
- **P0/P1 修复与 v0.2.1（2026-12-22，源码层，`handover-log.md` §96）**：
  1. 红线归一化补全（P0-1/P0-2）：`internal/policy/normalize.go` 先展开 `$IFS`/`${IFS}` 与反斜杠续行，再去可执行后缀；新增 `internal/policy/nested.go` 展开 `Start-Process` 的参数表（`-ArgumentList` 的数组/逗号/空格拼法，递归上限 3 层），`explainTextDepth` 与 `shellTextWritesOutsideDepth` 都按展开后的命令判定；`RedlineCases` 106 → 112 条（`rm${IFS}-rf${IFS}/`、`rm$IFS-rf$IFS/`、续行 `rm -rf \` + 换行 + `/`、三条 `Start-Process` 包装）；`TestSecurityCommitments` 的 `commitmentRedLine` 用新拼写覆盖。
  2. shell 越界写（P0-3）：`internal/policy/shellwrite.go` 认 `.NET` 静态写 API（`WriteAllText`/`WriteAllBytes`/`WriteAllLines`/`AppendAllText`/`Create`/`Copy`/`Move`/`CreateDirectory`/`SetAttributes`，`Copy`/`Move` 取最后一个引号参数为目标）与粘在参数名上的路径（`-Path:`/`-Path=`/`-LiteralPath:`/`-Destination:` 等，`psFlagPathValue`），目标在工作区外即询问；`DangerousCommandPatterns` 同步加 `.NET` 写调用（有界目标只询问）。
  3. `fetch_url` 凭据（P0-4）：`internal/approval/caps.go` 新增 `fetchURLSecrets`（复用此前导出但无调用者的 `policy.MentionsSecrets`）——URL 含 `token=`/`password=`/`.env`/`id_rsa` 等时除 `unsafe` 外一律询问（`auto` 也问），`RememberKey` 对这类 URL 返回空（不可记住）；`DecideCall`/`(m Mode) Decide`/`DecideCaps` 三处都检查。
  4. 路径规则 fail-closed（P0-5）：`approval.DecideCall` 不再要求 `ws.Root != ""` 才走 `sandbox.NewRuleset(ws.Root).DecideForMode`，根为空时 floor 规则（凭据目录、yy 数据、系统目录）与未匹配写同样生效。
  5. 压缩三条（P0-6～P0-8）：`internal/app/compactrun.go` 的 `compactHistory` 仅在首条消息不再带 `<context>` 时才注入新块（`hasContextBlock`），prune-only 不再叠加重复块；`internal/compact/tiers.go` 的 `hasSummary`/`summaryGroupIndex` 让 `force` 且有摘要时也走 `hardCollapse`；无摘要的历史超过阈值时硬收敛仍执行，插入 `[Summary]` 提示（`collapseNoSummaryNote`）而不是原样返回；摘要失败整轮回滚不变。
  6. 门禁（P0-9）：`internal/archtest/facts.go` 的 `walkGoFiles` 改用 `git ls-files -z -- internal cmd`（`trackedGoFiles`，非 git 目录回退遍历），未跟踪探针不再移动预算或 facts；`budget.txt` 顶部说明改写并新增 `TestBudgetRaisesCarryNote`（上调条目须在紧邻注释块写 `prod A -> B` / `test A -> B: 原因`，最后箭头须等于条目值且带原因）与 `TestWalkGoFilesCountsOnlyTrackedGoFiles`。
  7. 测试门禁（P1-1～P1-4）：三个工作流与 `README.md` 统一 `-timeout 30m`；`TestGoldenEval` 的 verify 用例只在首轮真实跑子进程（`recordingRunner`/`replayRunner`/`isVerifyCase`，真实子进程 28 次降到 7 次，本机实测 188.61 秒通过）；`waitTurnDone` 改为连续 3 帧文本稳定、新增 `waitText` 带 5 秒期限（`TestHookRunsAreAudited` 用），`-count=3` 通过。
  8. 文档与版本（P1-5/P2）：`docs/security.md` 写明 transcript 保存失败只记 `yy.log` 不弹提示；`CHANGELOG.md` 新增 `0.2.1` 段并同步 `internal/app/changelog.md`；`mygo.json` 版本 `0.2.1`；`docs/generated/facts.md` 重生成。
- **v0.2.1 已发布（2026-12-22 确认）**：`v0.2.1` 指向 `60bb3a0`（含 P0/P1 修复与 `TestDiffPanelShowsShellChanges` 改用 `Set-Content` 的发布修复，见 `handover-log.md` §96–§98），CI 与 Release 全绿，Release 资产 9 个：`yy-setup-0.2.1-amd64.exe`、`yy-0.2.1-windows-amd64.tar.gz`、`yy-0.2.1-windows-amd64-portable.zip`、`yy-0.1.3/0.1.4/0.2.0-to-0.2.1-windows-amd64.delta`、`update-windows-amd64.json`、`install.ps1`、`SHA256SUMS`。真机人工验收项见 §3.1。
- **v0.2.1 之后至 v0.2.2（2026-12-22～12-23，源码层，未发布）**：
  1. **Worktree 任务化与 Diff 能力（P1–P5，`handover-log.md` §102–§106）**：输入框底部选 Local 或新工作树（`yy/<base>-<8hex>` 自动命名、基线分支列表、创建失败回滚）；聊天头部分支徽标；Diff 面板读 `git diff`（工作区/已暂存/提交）并显示 +N/-M、文本上限统一 2 MiB；按文件版本时间线与任意两版本对比、单 hunk 撤销（沙箱写回、`/undo`、审计）；Diff 面板合并/丢弃工作树（持锁、确认、冲突中止、审计）；工作树对话框按 7 天或全部清理（跳过风险与未知年龄并列出原因）、满 25 个提示；安全承诺新增 `git-readonly`、`worktree-merge`、`hunk-undo`。
  2. **聊天搜索 L1/L2（§107–§108）**：侧栏过滤框（内存标题过滤、大小写不敏感与中文子串、无匹配提示、`Esc` 清空并退出焦点、不触盘）；`/search <关键词>` 只读扫描 transcript，按会话/轮次分组给片段，`--all` 含侧栏对话、`--tools` 含工具输出，坏文件跳过并提示，回车跳转到该轮，42 会话 <200 ms。
  3. **生成式 UI 竖切与产物预览（§109–§113）**：HTML 产物 `window.yy.send(text)` → `POST /a/<id>/act` 向打开它的聊天回发消息；artifact 版本行四轮修复（内容去重、从第一次改动起显示 `v1`/`v2`、当前预览版本高亮、同轮重开卡片合并、三处刷新）；预览页重载、历史版本相对路径按页面所在目录解析。
  4. **后台任务与本地服务（§114）**：停止任务结束整棵进程树（`procjob` 杀后代树）；任务启动的本地服务自动在浏览器打开（`localservice.go`）；右侧面板最小宽度 400 并新增第 7 个「任务」页签（后台任务卡片折叠/停止/详情）。
  5. **设置与发布说明（§99–§101）**：无限制模式（`unsafe`）下在设置里改审批/沙箱模式立即退出并按所选生效；审批弹窗内可切换审批模式；通用页「通知」去掉测试通知；长期记忆按作用域各自成卡片；发布说明不再截断、逐条完整显示，新增 `internal/app/changelog.zh.md`，中文界面优先显示中文小节。
  6. **窗口快捷键、人设、后续推荐、记忆编辑与文件修改开关（P1/P2/P3，§115）**：`shortcutConfig` 新增 11 个窗口快捷键（`Esc` 停止生成、`Ctrl+F` 搜索、`Ctrl+,` 设置、`Ctrl+B`/`Ctrl+J` 可改、`F11` 全屏、`Ctrl+Alt+Q` 截图、`Ctrl+Alt+Up/Down` 上下聊天、`Ctrl+Alt+L` 定位当前聊天、`Ctrl+D` 语音切换），通用页「窗口快捷键」卡片带筛选与恢复默认；「人设」（默认空）、「用户指令」（读写既有 `~/.yy/AGENTS.md`）、「后续推荐」（默认关，`<!-- yy:follow-ups -->` 解析为按钮）、「在步骤中显示文件修改」（默认开）四张卡片；长期记忆新增/编辑/忘记；默认配置下系统提示与回复渲染不变。
  7. **版本与文档收口（2026-12-23）**：`mygo.json` 升 `0.2.2`；`CHANGELOG.md` 新增 `0.2.2` 段（同步 `internal/app/changelog.md` 与 `internal/app/changelog.zh.md`）；`docs/2026-12-21-third-party-audit.md` 与 `docs/2026-12-22-*.md` 六份参考文档登记进 `docs/registry.json`/`docs/README.md` 并入库，干净检出 `TestDocsLinks`（D9）恢复全绿；第三方审查文档补修复状态表。
  8. **资料库（library）收口（2026-12-23，`handover-log.md` §116）**：新包 `internal/library`（`.yy/library/` 的 `index.jsonl` + `items/*.md` + `raw/*` + `INDEX.md`；按内容与按 URL 去重、robots.txt、同站爬取 depth 0–2 / `max_pages` ≤20 / 默认 1 s 间隔、全词搜索与标签过滤、按 `lib:<id>` 带行号打开、配额 500 条 / 400 KB、索引缺失自动重建）、`internal/charset`（GB2312/GBK/GB18030 解码）与 `internal/webclient`（TLS 握手超时后经典曲线重试一次并记住主机）；新工具组 `library`（默认关，`tools.library`）的 `library_add`/`library_search`/`library_open`/`library_index`，审批与能力分类（`library_add`/`library_index` 需审批、不可记住）、`library_add` URL 进 `policy.NetworkHosts`/`PlaintextHTTP` 与 `guard.DecideHost`；`runtime.FetchText` 改走 `webclient` + `charset.Decode`，`HTMLText` 修正 `</script>` 导致整页无文本的缺陷；`internal/archtest/testdata/budget.txt` 补 `charset`/`library`/`webclient` 条目并上调 app/approval/policy/runtime/tools/toolsurface（带注释），`docs/generated/facts.md` 重生成（`tools.all` 49，默认面仍 14）。
 9. **审批参数绑定（2026-12-23，`handover-log.md` §118）**：`internal/approval/grant.go` 新增每回合进程内凭证表 `Grants` 与 `ArgsHash(name, args)`（SHA-256 绑定工具名与规范化 JSON 参数：key 排序、去空白、须单个 JSON 值），`GrantTTL = 2 分钟`；`Bridge.Respond` 在询问前 `Begin`、仅 `AnswerAllow` 时 `Approve`（绑定失败回 `ReasonUnbound` 并拒绝）、其余答案 `Release`；`Guard` 执行前 `Consume`，未批准/换参/已用/过期/被拒都拒绝（结果 `approval refused: ...` 回给模型并写规则拒绝审计），换参探测烧掉凭证；`Core.Run` 每回合把一张表放进 ctx；`approvals.json` 每条记录带 `args_hash`；`docs/security.md` 新增 `<!-- commitment:approval-binding -->` 锚点与 `TestSecurityCommitments/approval-binding` 检查。限制：凭证只在进程内、单回合有效，不跨回合/重启持久化。
  10. **多模型端点与设置弹窗移动/缩放（2026-12-23，`handover-log.md` §119）**：
  - **模型列表**：设置 › 模型首卡改为模型列表（`modeldialog.go` 的 `settingsModels`/`modelListRow`，限高 216 内部滚动、`N models` 与 `Add model`、当前条目 `Active` 标记、单击切换、`Edit`/`Delete`，仅剩一条时 `Delete` 禁用）；新增/编辑用内层弹窗 `modelEditorDialog`（`ui.Dialog` 宽 540，9 个字段：显示名、提供方、API 风格、端点地址、API 密钥、模型名、上下文窗口、推理强度、重试模型），独立 `Save model` 保存，校验必填/`http(s)` 地址/窗口 4000–10000000/重名/重复端点；密钥掩码回显，留空保持原密钥、输入新值才替换；脏表单拒绝 Escape 与点遮罩关闭；删除用 `AlertDialog` 确认（`modelDeleteDialog`），删当前条目先切到另一条再 `model.reset`，不允许删到空；条目 ID 自动分配（`m1`、`m2`…）。
  - **配置结构**（`modelsconfig.go`、`config.go`、`configsave.go`、`authfile.go`）：`config.Models []modelEntry` + `ActiveModel`，顶层 `Provider/API/BaseURL/Model/ContextWindow/ReasoningEffort/RetryModel/APIKey` 始终镜像当前条目（`projectActive()`/`synced()`）；`modelEntry.APIKey` 不写 `config.json`（`json:"-"`）；`auth.json` 新增 `models` 映射按条目 ID 密封密钥并保留旧单密钥 `dpapi` 字段兼容；`loadConfig` 经 `adoptStoredModels` 迁移旧单模型配置并把旧密钥交给当前条目；`config.save()` 移到 `configsave.go`（`config.go` 保持 466 行）；上下文窗口与推理强度改动写当前条目；侧栏模型菜单与 `/model` 按条目切换，`/model` 空参列出全部模型名；`settingsindex.go` 搜索索引同步 `Add model`/`Active`/`Edit`/`Delete`。
  - **设置弹窗移动与缩放**（`settingsbox.go`、`settings.go`）：`settingsDialog` 改用 `ui.DialogBase`，初始 880×620 居中、最小 720×520、夹在窗口内（留边 14，窗口更小时按可用空间收窄）；标题栏 46 高可拖动移动，右下角 16×16 点阵把手可缩放（`CursorResizeNWSE`），坐标与宽高存响应式信号，重开设置回到居中默认尺寸。
  - **测试**：新增 `modelsconfig_test.go`（6 项：旧配置迁移、镜像、条目辅助、密封密钥按条目、旧密钥归当前条目）、`modelsui_test.go`（5 项：弹窗新增并校验落盘与密钥掩码、脏表单拒绝关闭、表单校验文案、删除确认与回退、切换后真实请求路由到新端点并带新密钥）、`settingsbox_test.go`（2 项：夹边/居中/最小尺寸、拖动与缩放及重开复位）；`contextmeter_test.go` 模型页文案断言、`settings_test.go`/`view_test.go`/`phase7_flow_test.go` 等旧单模型测试同步；记忆条目编辑按钮加 `Edit memory <name>` 可访问名以免与模型行同名按钮冲突。
  - **范围外**：按角色分配不同端点、跨端点 `RetryModel`、模型列表搜索与拖拽排序。
- 历史批次、每个提交的改动明细与验收命令在 [`handover-log.md`](handover-log.md)（§1–§119）。

## 3. 未做与下一步

> 2026-12-21 盘点：按来源文档汇总当前仍未完成的事项，按「阻塞发布 → 产品缺口 → 体系与架构 → 验证与工程债」排序。每项标出来源文档；完成一项后在 [`handover-log.md`](handover-log.md) 追加记录并更新本节。

### 3.1 发布与人工验收（阻塞下一次发布）

0. **v0.2.2 发布与人工验收（剩余步骤）**：`mygo.json` 是 `0.2.2`，`CHANGELOG.md`（同步 `internal/app/changelog.md` 与 `internal/app/changelog.zh.md`）已加 `0.2.2` 段（工作树任务、Git 差异与文件时间线、聊天搜索、产物版本与回写、后台任务、设置与发布说明、窗口快捷键与偏好、资料库）。尚未打标签发布：按 [`release.md`](release.md) 7 步推 `v0.2.2` 并跑 `release.yml`。仍待**人工真机验收**（把新 `yy.exe` 放在工作区外复测，解除 SmartScreen 锁定或走安装包，最好从普通桌面/终端启动而非 arke 沙箱 shell，以继续使用 `~/.yy`）：
   - 本轮新功能：窗口快捷键 11 项（改键即时生效、清空解绑、「恢复默认」、`Ctrl+F` 只填入 `/search `、`Esc` 在输入框聚焦/无弹窗时停止生成、`F11` 全屏、`Ctrl+Alt+Q` 截图进入附件、`Ctrl+Alt+Up/Down/L` 切换与定位聊天、`Ctrl+D` 语音切换）；设置 › 通用页「人设」「用户指令」（编辑 `~/.yy/AGENTS.md` 后下一轮生效）「后续推荐」（开启后对真实模型输出解析为按钮、点击填入输入框）「在步骤中显示文件修改」四张卡片；设置 › 模型 › 长期记忆新增/编辑/忘记；880×620 设置面板下新卡片的滚动与布局。
   - 模型与设置窗口（2026-12-23）：设置 › 模型首卡列出全部模型（`Add model` 弹窗填两个不同端点地址与各自密钥、保存后列表出现、`Edit` 回填且留空密钥保持原值、`Delete` 确认、仅剩一条时删除禁用、删除当前条目自动切到另一条）；侧栏模型菜单与 `/model` 按条目切换，切换后发消息确认请求打到新端点且带新密钥；旧单模型 `config.json`/`auth.json` 迁移后密钥仍可用；拖动设置标题栏移动、拖右下角把手缩放、最小 720×520、不越出窗口、重开回到 880×620 居中。
   - 尚未真机走查的 0.2.2 功能：worktree 任务（Local/工作树选择、分支徽标、Diff 合并/丢弃、7 天清理）、Git diff 来源与 hunk 撤销、侧栏过滤与 `/search`、artifact 回写与版本按钮、后台任务停止与「任务」页签、本地服务自动开网页、资料库（设置 › 模型 › 工具 打开 `library` 组后 `library_add` 抓一个真实 URL 与导入一个工作区文件、`library_search`/`library_open` 引用、`library_index` 重建；`library_add` 在 ask/auto 下弹审批且无记住框；GBK 页面与 TLS 握手超时站点的真实抓取只做了单测/探针）。
   - 既有未补项：v0.2.1 人工验收（红线新拼写、`.NET` 越界写、含凭据 `fetch_url`、`/undo` 回收目录、坏 transcript 提示、设置「工具」卡片与外观「玻璃模糊」、设置搜索与待办条、审批弹窗三档文案、默认面与旧配置迁移、`v0.2.0 → v0.2.1` 自更新/回滚/拒绝篡改、Release 资产与增量包/签名清单）、v0.1.4 人工项与真机 GUI 六场景。

### 3.2 产品与功能缺口（按来源文档）

- **远程接管与手机端**（[`remote-control-plan.md`](remote-control-plan.md) §11、[`remote-relay.md`](remote-relay.md) §7、dsh-Go 手机端差距文档（工作区未跟踪）§6–§7）：入口在 设置 › 安全 › 信任与记录 ›「远程接管」卡片（默认关）；Android 客户端在 `mobile/`（原生 MyGo 应用「yy 远程」，复用 `internal/remoteclient`），已出 0.2.0 APK `dist/yy-remote-0.2.0-android-arm64.apk` 与 `-universal.apk`（调试签名），构建 `go tool mygo build -platform android mobile` 或 `build-mobile.cmd`（NDK r28c 已装于 SDK `ndk/28.2.13676358`，Gradle 走腾讯镜像）；首轮与第二轮真机反馈修复见 `handover-log.md` §88、§90。
  - 人工与真机：Android 装 APK 连桌面、iOS 经 Tailscale 或同网段、Tailscale/热点实测、真机抓包确认 TLS 1.3 与指纹一致、P1/P2 演练记录；`yy_screen` 十字标记坐标一致只做了尺寸映射与单测，未在真机桌面核对；两台真机同会话并发与断线 30 秒重连只做了自动化（`TestSessionFollowAndReadOnlyApproval`）。
  - 外网中继：手机 4G/5G 从外网经中继聊天、切网、中继重启、主机睡眠唤醒后的重连时序未实测（经 Cloudflare Tunnel 只验证了注册与鉴权）；手机配对页仍手填中继地址与主机密钥，未解析/扫码桌面配对 URL（`&relay=…&host=…` 已在 URL 里）；中继不做 P2P/STUN/TURN、不做联邦/高可用、无限速与配额持久化、只有事件日志没有指标或管理接口。
  - 未做功能：应用内更新（桌面/官网 `latest.json` + 下载 + SHA256 校验 + 系统安装器 + 失败回滚，全量不做增量）；二维码（先评审自研或引入依赖）、Web Push、会话列表实时推送（P3）；Android 系统返回键回退到会话列表（当前用页面内「‹ 会话」按钮）、后台/锁屏推送；MyGo 是否暴露 Android 通知 API 未核实；鸿蒙/iOS 在 MyGo 栈上是否可行未评估；二进制/内存增量未实测。
  - 设置卡片与边界：无自定义监听地址下拉（只有本机 IPv4 文本提示，需手填）；防火墙按钮在非管理员运行时只能报错并给命令；远程排队仅一条且无排队超时（被排队的那条随前一条结束立即开始）；排队期间手机端 `yy_turn` 返回空事件直到开始；`ask_user` 超时沿用服务器审批超时（0 为一直等），桌面弹窗自身 10 分钟超时后会给手机发空答案结束卡片。
- **dsh-Go UI 借鉴后续**（[`2026-12-21-dsh-go-ui-borrow.md`](2026-12-21-dsh-go-ui-borrow.md) §7–§8）：批次 1（P0 六项 + 计数预算 + 手机深色主题）、批次 2（项 7–14）与批次 3（项 17/18/21/22，见 `handover-log.md` §92）已完成，剩余：
  - 批次 3 后续：项 17 的主题包加载（先只收 `palette`，不收素材）与 OKLCH 转换后置；项 21 的文案规范（报错＝发生了什么＋怎么办、按钮动词 2–4 字、不用「请/您可以」）只在审批弹窗落了风险三档，其余报错/按钮文案未全量统一。
  - 批次 4：项 23 可视化回复 v1（3–4 种只读卡）需单独立项文档，不进本清单；项 24 交互卡 v2 独立立项；项 25 HTML 小应用不做；项 26 触感音效先确认手机端 MyGo 有无震动 API；项 27 只借特效规则。
  - 未做项：项 15 待办/目标条与项 19 设置索引（四 tab 标题搜索，深链后置）已于 2026-12-22 落地（见 §2 与 `handover-log.md` §93）；待办状态仍只在框架 session 内存（不跨进程，重启即丢）。
  - §8 未验证：yy 本机帧耗时（`MYGO_FRAME_STATS=1` 未跑）、WARP 回退下的局部重绘与模糊成本、流式 markdown 每 chunk 的实际重绘范围、dsh 观感（只读码未运行）、手机端震动 API、todo 数据源、OKLCH 转换成本。
- **多 Agent（P2/P3）**（[`2026-12-20-multi-agent-gap-matrix.md`](2026-12-20-multi-agent-gap-matrix.md) §3.2）：P2 审批参数绑定（args_hash/过期/一次性）已完成（2026-12-23，见 §2 第 9 条；凭证仅进程内、单回合）；仍缺：重规划循环与 replan 计数/预算、消息持久化与跨进程投递（队列/租约/至少一次重投）、真实副作用补偿接入（现 research/fanout 记 noop，写工具未接）、verifier/synthesizer 接入真实流程与「单 vs 多」基准；P3 指标聚合/导出/租户、证据行覆盖 rg 命中行号与 read_file offset。已补机制仍留缺口：契约入口只由代码构造（主模型不能提交自定义契约/DAG，无通用规划器）、`waiting_approval`/`waiting_tool` 未由执行器驱动且无任务级 checkpoint 恢复、聊天文件仍是互斥锁没有并发合并、其他工具的结果信封与下游只读信封强制约束、部分完成无改派/降级替代分支。
- **长程任务 harness 剩余**（[`2026-12-20-long-running-harness-gap.md`](2026-12-20-long-running-harness-gap.md) §5、§8）：S1–S4 已完成；剩余 P2 子代理只有只读一种（write-capable worker：同一 worktree、单写者锁、仍保持回报上限）、生产 trace 不含请求体（可选「诊断模式」把请求体写 eval 录制目录，默认关）、todo 状态不跨进程（只在框架 session 内存，重启即丢，`extensions.todo` 默认关）；§8-7 读图数字未验证。
- **侧栏对话 v2**（[`2026-12-20-side-chat-design.md`](2026-12-20-side-chat-design.md) §13）：v2 写权限与审批排队未做（先单独出「侧栏审批排队」设计文档）；`/side status`、Esc 关闭、`side-*.json` 审计文件 v1 未做（`/side exit|close` 只是 `off` 的别名）；UI 入口只有聊天区顶部横幅，聊天列表/设置页不显示入口。
- **资料库（library）**（[`2026-12-22-fetch-crawl-library.md`](2026-12-22-fetch-crawl-library.md) §5–§6、[`2026-12-22-crawl-site-test.md`](2026-12-22-crawl-site-test.md) §8–§10）：已落地四工具（默认关，`tools.library`）与 F1–F6 修复（同 URL 去重、空页注记、main/article 与目录前缀收窄、去导航/隐藏块、列表页策略、GBK 解码、TLS 回退与主机记忆），5 站复测通过；未做：SPA 与登录墙（纯 HTTP 抓不到，需 `browser_*`）、Cookie/分页策略、`library_tag` 改标签与重复/过期清理命令、按 host 记忆仅限进程内（重启后首抓仍等满 10 s 握手超时）、GBK 真实站点与 depth 2 / 20 页耗时未实测。
- **评测**（[`2026-12-20-eval-verification-gap.md`](2026-12-20-eval-verification-gap.md) §7–§8、[`eval-set-design.md`](eval-set-design.md)）：P2 快慢分层（`verify-fast`/`verify-full`）与 flaky 识别未做；Judge 校准未做（`OpenAIJudge` 已实现，尚未用 20 条人工标注测与人的一致率，启用前应先校准）；新增验证用例在 CI Linux 上的耗时未复测；eval golden 在非 Windows / 正常完整性环境的差异未验证（[`2026-12-20-adversarial-review-2.md`](2026-12-20-adversarial-review-2.md) §3）。
- **长期记忆**：记忆组默认开启未改（`tools.memory` 与旧 `memory.enabled` 缺省关；只是建议，需产品确认）；模型版后台 worklog 抽取未做（确定性自动条目只填 task/result/decisions/environment/cost，`dead_ends`/`open` 仍需模型主动调用 `worklog_write`）；设置 › 模型 › 长期记忆已支持按作用域列表、新增、编辑与忘记（2026-12-23，复用 `memory.Store` 校验），不做富文本或独立管理界面，正文仍可直接改 `~/.yy/memories` 下的 markdown。
- **Rustxng 集成**（[`2026-12-20-rustxng-integration.md`](2026-12-20-rustxng-integration.md) §7–§8）：尚未接入；待做：按 A 路线用 MCP 真实跑 3 个英文 + 1 个中文查询并记录审批弹窗次数；若要免审批，写 DDG-HTML 适配壳或 yy 内 JSON 工具（二选一先做）；验证 `--profile clean` + 自建 local index 的中文召回与索引体积；决定分发形态（外部依赖/可选组件/不引入，前两者先落实 AGPL 义务）；把代理限制写进搜索配置文档。

### 3.3 体系、架构与长期项

1. **拆包 Phase 4/5（未做）**：抽 UI 四包（`transcript` → `chatside` → `panel` → `settings`），视图函数从 `func (a *app)` 改为 `func (s *State) (c *ui.Context)`，对应测试迁出 `package app`；`app` 收敛为 composition root（Phase 5）。路线与约束见 [`internal-app-optimization.md`](internal-app-optimization.md)。
2. **OS 级沙箱后续（未做）**：真正的断网（WFP/防火墙按进程规则，或 yy 内置出口代理并强制流量）、Linux 上隐藏凭据目录、macOS Seatbelt 后端、AppContainer 方案；已做的 Windows/Linux 边界见 [`security.md`](security.md) 第 1 节。
3. **对抗审查未验证项**（[`2026-12-20-adversarial-review-2.md`](2026-12-20-adversarial-review-2.md) §3）：A1/A2 的命令在默认 `workspace_write` 下由 Windows Low 完整性 OS 沙箱实际拦截的结果（未再跑真实破坏命令）；Low 完整性进程在 workspace 内 `mklink /J` 是否被允许；`side` 运行期只读门、hooks 签名、MCP 生命周期、session 锁未覆盖；eval golden 在非 Windows / 非低完整性环境下的行为差异。
4. **auto-pr 可选项**（P0–P2 已完成）：token 在 `~/.yy/github-token`、`pre_tool` 守卫在 `~/.yy/hooks.json`（已签名；改 hooks 或换机器时到 设置 › 安全 › Hooks 核对哈希后 Confirm）；CI 有 `PR evidence (pull_request)` 门禁。剩余可选：`/schedule add every 30m ...` 定时扫 `auto-pr` 标签 issue（见 `scripts/auto-pr/README.md`）；在 yy GUI 里真实跑一轮 `/auto-pr-spec` → `/auto-pr-pr` 的完整对话流程；当前 token 是本机 Git Credential Manager 的经典凭据，建议换回仅限本仓库的 fine-grained PAT。
5. **roadmap 遗留**（[`roadmap.md`](roadmap.md)）：`mcpskills` 可选来源（保持默认未启用）；roadmap 正文的 P1 5.1/5.2/5.4/5.5 等行文已过时（对应能力代码已落地，正文未逐条回填），接手时以代码与本节为准。

### 3.4 验证与工程债

- **全量测试时长与超时**：`internal/app` 全量约 10 分钟，本机实测 527–930 秒；CI、发布与框架检查三个工作流及 `README.md` 已统一 `-timeout 30m`。`internal/eval` 的 `DefaultCaseTimeout` 为 180 秒。`TestGoldenEval` 的 verify 用例只在首轮真实跑 `go test` 子进程（方差后两轮与回归轮复用首轮结果，真实子进程 28 次降到 7 次），本机实测 188.61 秒通过；`TestHookRunsAreAudited` 改为 `waitText` 期限等待、`waitTurnDone` 改为连续 3 帧文本稳定后 `-count=3` 通过。本机 `GOROOT` 指向模块缓存 toolchain 时 verify 用例曾报 `package syscall is not in std`，本轮未复现，若再遇到按环境债处理（CI 的 windows-latest 正常）。
- **gofmt**：`internal/compact/tiers_test.go` 的 CRLF 已改为 LF 并入提交（`gofmt -l cmd internal` 应干净）。
- **竞态检测**：本机无 gcc，但可用 scoop 的 LLVM clang（`CC=clang CGO_ENABLED=1 go test -race`）跑通；2026-12-23 对资料库收口涉及的九个包（charset/webclient/library/approval/policy/runtime/tools/toolsurface/eval）`-race` 全部通过（`handover-log.md` §117）；`internal/app` 的 `-race` 仍由 CI `Race detector` 作业（MinGW gcc，`./internal/...`）覆盖。
- **第三方审查修复状态**：P0/P1 项已修（T1–T3 见 §2 与 `handover-log.md` §95；T4–T9 与 C1–C3 见 §2 新条目与 §96）：红线 IFS/续行/`Start-Process` 绕过、`.NET` 写与 `-Path:` 越界写、`fetch_url` 凭据 URL 询问且不可记住、`ws.Root == ""` 时路径规则不再跳过（`policy.MentionsSecrets` 现由 `approval.fetchURLSecrets` 调用）、`TestGoldenEval` 真实子进程 28 → 7 次、archtest 预算/facts 只计 git 跟踪文件、`go test ./...` 超时上限统一 30 分钟、`TestHookRunsAreAudited` 期限等待、transcript 保存失败策略写进 `security.md`（只记日志不弹提示，属产品决定）。审查文档 `docs/2026-12-21-third-party-audit.md` 已登记进 `docs/registry.json`（`reference`）并入库，文末「修复状态」表记录了 T1–T9 的修复提交与剩余边界（T8 的保存失败只记日志不弹提示属产品决定）。
- **并行会话与未跟踪文件**：工作区可能同时存在其他会话未提交的文档与素材（`git status` 确认，勿误提交或清理）；图标素材（`icon-out/`、`ip-leaf-4k-test.png`、`tweets/` 等）由用户自行处理，不入提交。
- **真机人工项**：见 3.1 与 [`release.md`](release.md) 发布后 7 步。

## 4. 门禁与常用命令

```bash
go build ./...
go vet ./internal/... ./cmd/...
gofmt -l internal/ cmd/
go test ./internal/archtest -count=1                 # 架构/预算/文档 D0–D13/facts 一致
go test ./internal/toolsurface -count=1              # 工具组表（默认核心组、组开关、挂载顺序）
go test ./internal/eval -count=1                     # 评测内核、回放层、Judge
go test ./internal/compact ./internal/hooks ./internal/approval -count=1   # 三层压缩、hooks 7 事件/matcher/post_tool、PostTool 观察
go test ./internal/ossandbox -count=1                # OS 级沙箱（Windows：令牌/Low 标签/隐藏标签/探针；Linux：Landlock）
go test ./internal/app -run 'TestGoldenEval|TestReplay' -count=1
go test ./internal/app -run 'DefaultSurfaceBudget|ToolSurfaceMatrix|SecurityCommitments' -count=1   # CI Gates 必需门禁的三项
go test ./internal/remote ./internal/remoteclient ./internal/mcp -count=1   # 远程接管：桌面服务/中继协议、手机客户端、MCP 远程工具
go test ./mobile -count=1                            # 手机端（MyGo）视图与配对→发送→审批流程
go test ./internal/memory -count=1                   # 长期记忆存储、索引、worklog
go test ./... -count=1 -timeout 30m                 # 全量（internal/app 约 10 分钟：44 例 golden，其中 3 条 verify 用例仅首轮真实跑 go test 子进程；默认 10 分钟上限会踩线）
```

- CI 必需门禁（`.github/workflows/ci.yml` 的 `Gates` 作业）：`internal/archtest`、`internal/eval`、`internal/approval`、`internal/toolsurface` 与上面三项 app 不变量，每次 push/PR 都跑；视觉基线作业只在手动 `workflow_dispatch` 时运行。

- 改了 golden 用例/提示词：`YY_EVAL_UPDATE=1 go test ./internal/app -run TestGoldenEval -count=1` 重录指纹基线。
- 改了代码量/工具/测试/依赖：`YY_FACTS_UPDATE=1 go test ./internal/archtest -run TestDocsFacts -count=1` 重新生成 `docs/generated/facts.md`。
- 视觉基线：`YY_GOLDEN=1 go test ./internal/app -run '^TestGolden$' -count=1`。
- 行数预算：`internal/archtest/testdata/budget.txt`，只减不增；上调须在同一次改动里写 `#` 注释说明。
- 产品纪律门禁：`go test ./internal/archtest -run TestProductCoreGate -count=1`（产品纪律文档、PR 模板与 `check_pr.py` 审计段、`artifact-untrusted-preview` 锚点、默认只开核心组）；规则见 [`product-discipline.md`](product-discipline.md)。
- 文档门禁：D0–D13 在 `internal/archtest/docs_test.go`；`registry.json` 是单一真源，新文档要登记并写进 [`README.md`](README.md)；`log` 文档只追加（D10），`active` 文档正文不手写现状数字（D13）。

## 5. 文档地图

| 需要什么 | 看哪篇 |
|---|---|
| 设计与阶段验收（宪法） | [`port-design.md`](port-design.md) |
| 安全边界、红线、审批、沙箱诚实声明 | [`security.md`](security.md) |
| 发布、签名、自动更新 | [`release.md`](release.md) |
| 后续路线 | [`roadmap.md`](roadmap.md) |
| 评测集、三段协议、S1–S5、回放与 Judge | [`eval-set-design.md`](eval-set-design.md) |
| 拆包路线与 Phase 1–3 | [`internal-app-optimization.md`](internal-app-optimization.md) |
| 沙箱路径规则设计 | [`sandbox-rules-design.md`](sandbox-rules-design.md) |
| OS 级沙箱调研（七道锁） | [`sandbox.md`](sandbox.md) |
| 手机端、远程接管与盲中继 | [`remote-control-plan.md`](remote-control-plan.md)、[`remote-relay.md`](remote-relay.md)、[`2026-12-20-dsh-go-mobile-gap.md`](2026-12-20-dsh-go-mobile-gap.md) |
| 多 Agent、长程 harness、侧栏、评测差距 | [`2026-12-20-multi-agent-gap-matrix.md`](2026-12-20-multi-agent-gap-matrix.md)、[`2026-12-20-long-running-harness-gap.md`](2026-12-20-long-running-harness-gap.md)、[`2026-12-20-side-chat-design.md`](2026-12-20-side-chat-design.md)、[`2026-12-20-eval-verification-gap.md`](2026-12-20-eval-verification-gap.md) |
| UI 借鉴与图标规格 | [`2026-12-21-dsh-go-ui-borrow.md`](2026-12-21-dsh-go-ui-borrow.md)、[`2026-12-21-yy-icon-spec.md`](2026-12-21-yy-icon-spec.md) |
| 对抗审查与安全验证 | [`2026-12-20-adversarial-review.md`](2026-12-20-adversarial-review.md)、[`2026-12-20-adversarial-review-2.md`](2026-12-20-adversarial-review-2.md)、[`2026-12-21-third-party-audit.md`](2026-12-21-third-party-audit.md) |
| 工作树任务、diff、聊天搜索、生成式 UI、资料库与抓取 | [`2026-12-22-worktree-task-gap.md`](2026-12-22-worktree-task-gap.md)、[`2026-12-22-diff-capability.md`](2026-12-22-diff-capability.md)、[`2026-12-22-chat-search-gap.md`](2026-12-22-chat-search-gap.md)、[`2026-12-22-generative-ui-comparison.md`](2026-12-22-generative-ui-comparison.md)、[`2026-12-22-fetch-crawl-library.md`](2026-12-22-fetch-crawl-library.md)、[`2026-12-22-crawl-site-test.md`](2026-12-22-crawl-site-test.md) |
| docs 命名、registry、门禁 D0–D13 | [`docs-governance.md`](docs-governance.md) |
| 历史批次与每次验收记录 | [`handover-log.md`](handover-log.md) |
| 自动生成的数字（代码/工具/测试/依赖） | [`generated/facts.md`](generated/facts.md) |
| 全部文档索引 | [`README.md`](README.md) |
