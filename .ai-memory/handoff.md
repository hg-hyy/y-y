# 交接检查点（L3 handoff）

> 更新：2026-12-16 · HEAD `c6f2ddc` · 工作区含未提交改动 · `go build/vet/test ./...` 全绿
> 完整交接文档：`docs/handover.md`；项目记忆：`.ai-memory/project_memory.md`

## 当前阶段

- 移植设计 Phase 0–8 全部完成并提交（`ab63295` … `b893d61`）。
- 后续整理：`5b8ffbe` 按 Go 标准布局迁到 `cmd/yy` + `internal/app`；`1fd09c2` 新增 `release.cmd` 一键发布与版本注入。
- 2026-12-16 后续：数据目录统一到 `%USERPROFILE%\.yy\`、运行日志、默认工作区 `.yy/workspace`、产物卡片与右侧面板（Web/Files/Editor）、右侧 Terminal 标签与内嵌 `ghostty-vt.dll`、`mygo build` 发布（单 exe 的 zip）；Agent 新增 `ssh`、`web_search`、`now` 工具（默认工具 9 个，`web_search`/`ssh` 需审批，`tools.web=false` 同时去掉 `fetch_url` 与 `web_search`）；侧栏删掉重复的 `RECENT`，只留 `PROJECTS` + `CHATS` 两组等分高度，组内按「置顶优先 → 最近活跃」排序。 之后又新增 `ask_user` 工具（选项按钮 + 自定义文本输入，默认工具 10 个）与输入框上方的插话排队列表（可 × 撤回、运行结束丢弃并 Toast）。
- 2026-12-16 再后续：`yy skill` 安装器（`yy skill list/add/remove`，本地目录或 git 源装到 `%USERPROFILE%\.yy\skills`，`internal/skills/cli.go`）与 5 个右侧面板浏览器工具 `browser_open/snapshot/click/type/eval`（`internal/app/browsertools.go`，驱动 WebView2；默认工具 15 个，schema 预算 5185；`network`/`always` 全审批，`auto` 只问 `browser_eval`，headless 报无窗口提示；`tools.web=false` 一起关闭）。README、`docs/security.md`、`docs/handover.md`、`docs/port-design.md`、项目记忆同步。
- 2026-12-16 又后续：模型自助安装工具 `skill_install`（粘贴 SKILL.md 文本写入 `%USERPROFILE%\.yy\skills\<名>\SKILL.md`，`skills.InstallText`）与 `mcp_add`（写 `config.json` 的 `mcp_servers`，`mcp.AddServer`，stdio 命令过红线）；默认工具 17 个、schema 预算 6408；两者都按外部工具审批（`auto`/`network`/`always` 询问、`unsafe` 放行）；新 skill 下会话进索引（`/skills`、`/NAME` 立即），MCP 重启 yy 生效；提示词 `yy.md` 加一句指引。README/security/handover/port-design/记忆同步。
- 2026-12-16 收尾：装 scoop llvm/clang 跑 `CGO_ENABLED=1 CC=clang go test -race ./internal/... -count=1`，16 包全过，修掉 `internal/tools/ssh.go` 的 `RunSSH` 数据竞争（`lockedBuffer` + 关会话后等 `session.Run` 返回）；`docs/port-design.md` §1.3 末记录 `internal/agentx` 偏差并降级为切换框架触发条件；API key 拆到 `auth.json`（0600，旧 key 自动迁移，`internal/app/auth_test.go`）；新增每轮目录快照 `internal/snapshot`（`/undo` 优先快照、覆盖 shell 改动；`/diff` 快照段；`internal/app/undosnapshot_test.go`）；README/security/handover/port-design/记忆同步。
- 2026-12-16 上下文看板与自动压缩配置：输入框底部右侧新增上下文用量小条（`Context 51.0K / 128K · 40%`，≥70% 橙 ≥90% 红），点击弹出 `Context usage` 浮层（大号百分比、`used X / Y`、五色分段条、五行图例、脚注 `128K context · default`、`Auto-compact` 开关与 50–95 滑杆）；面板内开关/滑杆即时生效并落盘、保留当前会话，设置面板也加了同组控件（随 Save 生效）；`compactionConfig` 新增 `percent`（默认 87，有效 50–95；`reserve_tokens>0` 优先）、`threshold()`/`reserveFor()`、`model.setCompaction`、`/doctor` 输出压缩阈值；新 `internal/app/contextmeter.go`（分项估算 + 缩放 + 格式化）；`contextmeter_test.go` 11 个测试、快照新增 `screenshots/yy-dark-context.png`；README、`docs/port-design.md` §6、`docs/handover.md`、项目记忆同步。
- 2026-12-16 收尾（续）：新增 `rg` 搜索工具（`internal/tools/search.go`，默认工具 18 个、schema 预算 7044；只读、沙箱校验、50 默认/200 上限、30s 超时）；侧栏底部删除齿轮图标只留 yy logo 点击打开设置面板；设置面板重做为 720×540 两栏（左导航 `Theme`/`Shortcuts`/`Model`/`Security`，右页内容，新 `internal/app/settings.go`，原 `view.go` 单栏对话框删除）；快捷键页可配发送键（`Enter`/`Ctrl+Enter`）与语音快捷键（`Ctrl+Shift+Space`/`Ctrl+Alt+V`/`F9`），存 `config.json` 的 `shortcuts`；安全页新增审批记录列表（`approvals.json`，`Clear log`，弹窗/自动放行/取消/过期/记住均记录，`internal/app/approvallog.go`）；输入框底部左侧改为固定文案「内容由AI生成，请仔细核实」；新增 `settings_flow_test.go` 并同步各测试与 README/`docs/security.md`/`docs/handover.md`/`docs/port-design.md`/记忆；`gofmt` 干净、`go vet ./...`、`go test ./... -count=1` 全绿，重建 `yy.exe`。
- 2026-12-16 再补：设置面板左侧新增 `Usage` 导航（标题 `Token usage`），右侧为 token 消耗明细：顶部汇总所有会话的 in/out/cached/reasoning token 与成本，下方按 `input+output` 降序列出每个聊天（标题、总 token、`in / out / cached`、成本/`cost unknown`、模型、轮数、最后更新时间）；数据来自各会话 `meta.json`（`collectUsage`/`totalUsage`），`a.usageRows` 信号在打开设置与点 `Usage` 时刷新；新增 `TestUsagePage`（含未知价格模型）并扩展 `TestSettingsPages`；README/handover/port-design/记忆同步；全量测试与 `-race` 通过，重建 `yy.exe`。
- 2026-12-16 修复编辑重发丢上下文：日志显示 20:33 的 404 失败轮之后 20:36 同会话 `turn` 从 11 变 1、transcript 只剩 7 条且带 `<context>`，根因是 `edit.go` 的 `resend()` 调用 `store.Reset()` 清空整份 transcript 与 meta（标题/轮次/用量）。修复：`transcript.Store` 新增 `Len()`/`Rewind(n)`（保留前 n 条、按 `[harness] turn ` 行回退 `Meta.Turn`、重算 `LastContextTokens`、保留标题与累计用量），`turn.start` 记录 prompt 起始下标（`beginSend`/`notice`=`store.Len()`，`turnsFromStore`=条目下标，`steer`=-1 不截断），`resend()` 改用 `Rewind(t.start)`；新增 `TestResendKeepsEarlierContext`/`TestResendAfterFailedTurnKeepsContext`；全量测试与 `-race` 通过。
- 2026-12-16 语言接入翻译 + 发送按钮重构：新增 `internal/app/i18n.go`（`appLanguage`/`tr(en,zh)`/`convTitle`/`modeTitle`/`modeTitleName`/`modeHint`/`approvalName`/`sandboxName`），`view.go` 加 `a.lang` 并用 `ui.DynamicOn(a.lang, a.viewBody)` 整体重建；`saveSettings` 语言变化时 `setInterfaceLanguage`+`a.lang.Set`+`refreshTray()`；全部界面文件文案接入 `tr`（逻辑/存储保持英文，显示层翻译）；发送/停止按钮 32px 圆钮，停止态 `fgAccent` 高亮背景 + 18px `stopIcon`、发送态 `fgText` + 16px `arrowUpIcon`、悬停 `Opacity(0.86)`；新增 `TestLanguageTranslatesUI`/`TestStopButtonIsHighlighted`，更新 `TestComposerFooterText`/`TestLanguageSetting`；README/handover/port-design/记忆同步；全量测试与 `-race` 通过，重建 `yy.exe`。
- 2026-12-16 设置面板细化：左导航选中项背景高亮（`bgNavActive`/`bgNavHover`）；新增「语言」页（中文/English，`config.Language` 存 `config.json` 的 `language`，`config.language()` 归一 `en`/`zh`，目前只持久化偏好）；模型页删除 Auto-compact 整块（`settingsCompaction` 删除，`saveSettings` 不再写 `cfg.Compaction`，压缩只在上下文看板调）；`shortcutOption` 改名 `choiceOption`；新增 `TestLanguageSetting`/`TestLanguageConfigDefaults`/`TestModelPageHasNoAutoCompact` 并同步 `settings_test.go` 与 README/handover/port-design/记忆；全量测试与 `-race` 通过，重建 `yy.exe`。
- 2026-12-16 右侧问题历史条细化：`sidebar.go` 的 `navRail()` 标记 14×3→14×2（圆角 1，`navMarkW`/`navMarkH`/`navMarkGap`），`view.go` 新增 `navHover *ui.Signal[int]`；`navRow` 与标记的 `OnHover` 共用，悬浮面板行时对应标记高亮 `fgAccent` 并加长到 24（`navMarkHotW`），悬浮标记时面板行同步高亮；`navLeave` 超时与 `jumpTo` 关闭面板清空；`nav_test.go` 新增 `TestQuestionsRailHoverSync`（像素扫描）。
- 2026-12-16 新增 `docs/roadmap.md`：交叉验证 `docs/mygo-调研报告.md` 与 `D:\github\mygo` 后形成后续计划（P0 CI + 依赖锁定、自动更新、窗口/面板状态记忆、通知 + 全局快捷键；P1 Diff 视图、SSH 终端标签、Shell 隔离与审计、语音输入、编辑器多标签；P2 worktree、子 Agent/Plan、MCP 双向、视觉回归与性能、合规；P3 探索）。要点：yy 实际用本地 replace 的 mygo（`922687f5b`，26 插件）而非 v0.11.1，报告行号漂移；报告部分规模数字有偏差；zfm AGPL-3.0 / repi 无 LICENSE；报告附录 B“必须自建三层”对 yy 已过时。`docs/handover.md` 加路线图链接与取项顺序，`project_memory.md` 同步。
- 当前工作区含多轮未提交改动（含 `ask_user`、插话排队 UI、`yy skill`、`browser_*`、`auth.json`、目录快照、`rg`、两栏设置面板、快捷键、审批记录、语言设置、界面翻译、发送/停止按钮、重发保留历史、右侧历史条细化及文档/测试同步）；`dist/` 为 gitignore 的发布产物目录。

## 未完成检查点

1. **真机 GUI 六场景走查（DoD 6）**：unsafe 放行、红线拒绝、`edit_file`+`/undo`、MCP 调用、SKILL.md 技能索引、重启续聊；步骤与对应自动化测试见 `docs/handover.md` §3.1。
2. **后续路线（`docs/roadmap.md`）**：P0-1 CI + 依赖锁定已完成（2026-12-16：锁定伪版本、无本地 `replace`、`ci.yml` + `framework-check.yml`，推送 GitHub `hg-hyy/y-y`）；接下来 P0-2 自动更新（`mygo.Updater` + `mygo.json` updates）、P0-3 窗口/面板状态记忆（`StateKey`）、P0-4 通知 + 全局快捷键；P1/P2 见路线图。
3. **可选**：`mcpskills` 可选来源（无需求保持未启用）。
4. **交付注意**：仅验证 Windows 桌面构建（linux 交叉编译通过）；`-race` 需 clang（本机 scoop llvm）；`mygo.json` 无 `updates`、未接自动更新。

## 接手第一步

```bash
go build ./... && go vet ./... && go test ./...
export PATH="/c/Users/Administrator/scoop/apps/llvm/current/bin:$PATH"
CGO_ENABLED=1 CC=clang go test -race ./internal/... -count=1
```

然后读 `docs/port-design.md`（Phase 8 状态段）、`docs/security.md`、`docs/handover.md` §3、`docs/roadmap.md`。
