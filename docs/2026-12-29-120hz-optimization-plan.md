# yy 120Hz 优化清单、开发计划、验收标准、测试用例与门禁（2026-12-29）

> 目标：以 **120Hz（8.333ms/帧）** 为帧预算目标，把 yy 桌面端所有交互路径（空闲、动效、流式、滚动、同项目/跨项目切换、冷开长会话、回合结束、启动）优化到不掉帧，并把“不得回归”固化为 CI 可阻断的门禁。
> 基线：HEAD `add1e40` + 当前工作树（含 `convMeta` 缓存修复 §231 与并行会话改动）；测量环境 Windows 10 x64 8 核，`ui.Tester` 无头布局+绘制（纯 CPU，不含 GPU 呈现）。
> 证据来源：`docs/2026-12-29-chat-switch-lag-diagnosis.md`（分档探针）、`docs/2026-12-24-handover-log.md` §219/§231、MyGo `ui/rendering.md`/`performance.md` 与 D3D11 源码审读。标注：**实测**＝本机 `go test` 原始输出；**审读**＝file:line；**估算**＝由源码路径或线性外推，未单独计时。
> 状态：**todo（尚未执行）**；本文只排计划与门禁，不改生产代码。

## §0 结论与预算口径

1. 卡顿主因在应用层（侧栏 `lastActive` 逐聊天读 `meta.json` 验签，§231 已修），不在 MyGo 渲染/布局；修复后剩余超 120Hz 预算的点集中在 **四类**：回合结束的同步 git 子进程、冷开长会话的同步读盘解析、切换帧的文本重塑形、以及若干未后台化的同步 IO（打开路径、Diff/预览、文件树/编辑器）。
2. **预算口径**（所有测试与验收统一）：
   - 硬预算 `frame120 = 8333µs`（120Hz 一帧）；超过即掉帧，门禁以此阻断（`raceEnabled` 时 ×10）。
   - 目标 `frameTarget = 6000µs`（72% 预算），留 2.33ms 给 present/合成/GC/系统抖动；目标值用于优化验收与报告，门禁阈值取硬预算。
   - 测量取 **best-of-5**（与现有 `perf_test.go` 风格一致），并记录 p95；性能测试放独立 `app timing` job（`scripts/test_all.py` 的 `TIMING_TESTS`），不与并发分片混跑。
   - **零容忍规则**：窗口线程（UI 线程）上不允许同步磁盘/子进程/文件锁/网络/模型调用；单次同步阻塞 >1ms 即视为缺陷，无论是否落在当前测试场景。

### 现状基线（实测，除注明外）

| 场景 | 现状 | 8.33ms 硬预算 | 6ms 目标 | 差距/来源 |
|---|---|---:|---:|---|
| 空闲帧 | 0 绑定、0 绘制（`motion_budget_test.go` 断言） | 满足 | 满足 | — |
| 按压反馈 / 流式光标 | 绘制 ≤21 节点，0 绑定/布局/重塑形（预算 32） | 满足 | 满足 | — |
| 240 UI 回合长会话稳态 | 首帧 8.0–12.0ms，稳态 0s（`ui.List` 虚拟化） | 首帧边缘 | 首帧超 | `perf_test.go` 实测 |
| 201 聊天同项目切换 | refreshChats 0ms、chatsIn 0ms、open 3–5ms、frame 3–8ms | 边缘 | 边缘 | §231 实测 |
| 24 轮 / 253KB 热切换 | open 2.75ms、**frame 8.79ms**（layout 占 85%，91 文本重塑形，paint 1–3ms） | **超 0.5ms** | 超 2.8ms | 实测；报告另测 repeat frame 4.0ms |
| 跨项目 120 会话切换 | inOpen 9.9ms / outOpen 5.8ms；**inFrame 20.6ms** / outFrame 3.0ms | open 超；inFrame 待归因 | 超 | worktree 探针实测，20.6ms 疑似首帧/噪声 |
| 冷开 120 轮（1.26MB，240 UI 回合） | **open 60.8ms + 首帧 22.2ms ≈ 83ms** | **掉约 10 帧** | 掉约 10 帧 | 报告实测 |
| 回合结束重读分支徽标 | `dropBranchBadge` → 下一帧同步 `tools.GitRoot` + `runGit rev-parse` 两个子进程（源码注释：Windows ~0.1s） | **掉 12–24 帧** | 同左 | 审读，未单独计时（估算 100–200ms） |
| 启动首帧 | 26.5ms（layout 18.6 + paint 7.8，42 次文本塑形） | 一次性，豁免 | 超 | 实测；目标 ≤16.7ms |

## §1 优化清单（O1–O9）

| 编号 | 优先级 | 项 | 现状与证据 | 改动点 | 预期 | 成本/风险 |
|---|---|---|---|---|---|---|
| **O1** | P0 | 分支徽标 git 读取移出 UI 线程 | `chat.go:359` 回合结束调 `dropBranchBadge`（`worktreebadge.go:64-73` 删缓存）；下一帧渲染绑定 `branchBadgeOf`（`:81-92`）未命中即同步 `readBranchBadge`（`:97-127`）→ `gitRootOf`（`worktreestate.go:19-27`，`tools.GitRoot`）+ `gitBranchQuery`（`:32-40`，`runGit rev-parse`） | 徽标缓存加 dirty/reading 状态与 revision；`dropBranchBadge` 只标脏并起 goroutine 读（同 root 去重）；结果经 `a.post` + 版本守卫回填并 `badgeRev` 递增；渲染只读缓存（未就绪保留旧值/空），不等待 | 回合结束 UI 线程 0 子进程；帧 ≤6ms；徽标 ≤500ms 内异步更新 | 中：并发/过期回填守卫；约 +60 生产行、+120 测试行 |
| **O2** | P0 | 冷开长会话异步化 | `openConversationNow`（`conversations.go:162`）内 `hydrate`（`sessionlock.go:158`）→ `ensureStore`/`turnsFromStore`，以及 `restoreChatPreview`、`followProject`（`projects.go:314` → `loadDir` `os.ReadDir`）；120 轮 1.26MB 实测 60.8ms open + 22.2ms 首帧 | 读 transcript、解析 JSON、重建 turns 移到 goroutine（chat 版本号 token + `a.post` 回填）；期间显示占位或上次内容；切换/清空/发消息使 token 失效并丢弃旧结果；UI 线程只做指针切换与缓存 meta（`hydrate` 已有 store 的快路径保持同步 O(1)） | 冷开首帧 ≤6ms（硬 8.33ms），内容 ≤100ms 后台就绪 | 中高：竞态与顺序；约 +150 生产行、+200 测试行 |
| **O3** | P0 | 切换帧文本塑形/布局缓存 | 24 轮热切换 frame 8.79ms（layout ~85%，91 文本重新塑形）；虚拟化列表跨聊天卸载/重挂可见行 | 先 profile 选型：A 按（内容+宽度+样式）key 的行/文本塑形 LRU 缓存；B `ui.List` 跨切换保留最近 N 聊天的已挂载行；C 减少每行节点数/合并文本节点；内存上限固定 | 热切换帧 ≤6ms；layout ≤5ms | 中：内存上限与命中率待测（spike 先行） |
| **O4** | P1 | 侧栏每渲染双次求值 | `sidebar.go:159,163` 对每个展开项目每渲染两次调 `visibleProjectChats`（`len()==0` 判断 + `ui.For`），各走 `chatsIn→orderChats→sort`；§231 后已内存化（0ms 级）但仍是 2×O(N log N) | 每次渲染/项目求值一次并复用 slice（局部变量或按渲染代次缓存） | 200 会话/30 项目帧 ≤6ms；`chatsIn` 每项目每渲染 ≤1 次 | 低：约 +20 生产行 |
| **O5** | P1 | 打开路径其余同步 IO | `followProject→loadDir`、`restoreChatPreview`（`artifactpreview.go:308`）、`refreshDiffIfShown`（`diffload.go:37`，大改动集合扫描）、`explorer.loadDir`（`explorer.go:127`，`os.ReadDir`）、`doceditor` `os.ReadFile`、`/worktree` 与 Diff 的 `runGitReadOnly`/`runGitLimited`（`gitdiff.go:85/117`，踩坑表第 29 条） | 逐项先量化再后台化（goroutine + 版本守卫 + `a.post` 回填）；Diff/预览按需加载 | 打开路径同步段无磁盘/子进程；Diff/预览不阻塞帧 | 中：涉及面广，按项拆提交 |
| **O6** | P1 | 启动首帧 | 26.5ms（layout 18.6 + paint 7.8，42 次文本塑形） | 延迟挂载不可见面板（右栏非当前 tab、设置/上下文等），首帧骨架后分帧补齐 | 首帧 ≤16.7ms，交互就绪 ≤2 帧 | 低中：注意首帧空窗 |
| **O7** | P1 | 流式与装饰动画帧率 | 动效已 ≤21 节点；流式样本少；持续动画当前按显示器刷新率跑（120Hz 更耗电） | 光标/按压/spinner 等纯装饰动画用 `Painter.AnimationFrameRate(60)`；用 `MYGO_FRAME_STATS=1` 记录流式帧拆分 | 流式 p95 ≤6ms、max ≤8.33ms；动效帧 ≤6ms 且重绘频率 60fps | 低：需确认 `AnimationFrameRate` 在 `ui.Tester` 可断言 |
| **O8** | P2 | 真实窗口/真实会话基线 | 探针为无头 `ui.Tester`；真实 D3D 呈现、WebView 预览重载、Diff 面板、500+ 回合/图片附件会话均未测 | 真实 `yy.exe` + 120Hz 显示器 + `MYGO_FRAME_STATS=1`/`MYGO_UNCAPPED=1`，四场景脚本化操作；`scripts/frame_stats_check.py` 解析并汇总 >8.33ms 帧 | 5 分钟脚本化操作 0 帧 >8.33ms（启动首帧单列 ≤16.7ms） | 低：需真机；脚本化难度中等 |
| **O9** | P2 | 120Hz 测试夹具与常量 | `ui.Tester` 帧时钟固定 16ms，yy perf 测试用 wall clock + 手动 `tt.Frame()`；缺统一预算常量与断言助手 | `perf_test.go` 增 `frame120 = 8333 * time.Microsecond`、`frameTarget = 6 * time.Millisecond` 与 `assertFrameBudget`；真实 120Hz 节奏只由 O8 真机验证 | 全部帧预算断言同一口径 | 低 |

## §2 开发计划（阶段 0–6）

每阶段统一流程：**先写 fail-before 测试（旧实现实测失败）→ 修复 → 还原旧实现做变异验证（断言失败而非编译失败）→ 更新 `budget.txt`（带 `prod A -> B` / `test A -> B: 原因` 注释）与 `facts.md`（`YY_FACTS_UPDATE=1`）→ `gofmt`/`go vet`/定向测试/`verify_fast.py` → handover-log 记一节**。oracle 文件（`budget.txt`/`facts.md`）独立提交并写明理由；不替用户 commit/push。

| 阶段 | 内容 | 退出条件（门禁） |
|---|---|---|
| **阶段 0** 基线与度量 | 记录 §0 基线；复测 worktree `inFrame 20.6ms` 归因（干净树重复 5 次）；加 `frame120`/`frameTarget`/`assertFrameBudget`；确认 `ui.Tester` 下 `AnimationFrameRate` 可观测 | 基线表写入本文/交接日志；常量编译通过；既有 `TIMING_TESTS` 全绿 |
| **阶段 1** O1 徽标 | 先写 TC120-02（旧实现下 500ms 桩卡帧 FAIL）→ 改 `worktreebadge.go` 后台读取 + 版本回填 → 扩展 AST 热路径门禁（TC120-01，旧实现报 `readBranchBadge: gitBranchQuery/runGit`） | TC120-01/02 绿；变异验证通过；回合结束帧 ≤6ms |
| **阶段 2** O2 冷开异步 | 先写 TC120-04（旧实现 open 60.8ms FAIL）→ `sessionlock.go`/`conversations.go` 异步 hydrate + token 守卫 → 新增打开路径 AST 门禁（TC120-10） | TC120-04/10 绿；过期回填丢弃测试绿；冷开首帧 ≤8.33ms |
| **阶段 3** O3 切换帧 | profile 选型（A/B/C）→ 实现缓存 → 先写 TC120-03（旧实现 frame 8.79ms 对 6ms 目标 FAIL）与 TC120-05 | TC120-03/05/06 绿；内存上限断言；layout ≤5ms |
| **阶段 4** O4+O5 | O4 侧栏一次求值（TC120-11）；O5 按项后台化 `followProject`/`loadDir`/`restoreChatPreview`/`refreshDiffIfShown`/`explorer`/`doceditor`/`runGit`，逐项入打开路径门禁 | TC120-10/11 绿；打开路径无同步 IO |
| **阶段 5** O6+O7 | 首帧延迟挂载（TC120-08）；装饰动画 `AnimationFrameRate(60)`（TC120-09）；流式帧门禁（TC120-07） | TC120-07/08/09 绿；启动首帧 ≤16.7ms |
| **阶段 6** O8+收口 | 真机 120Hz + `MYGO_FRAME_STATS=1` 采四场景基线；`scripts/frame_stats_check.py`（TC120-12）；更新本文状态、`docs/2026-12-24-handover.md` 与 `handover-log.md` | 真机报告入交接日志；`verify_fast` 全绿；`-race` 以 CI 为准 |

## §3 验收标准

| # | 场景 | 硬预算（阻断） | 目标（验收） | 测量方法 | 对应用例 |
|---|---|---|---|---|---|
| A1 | 空闲 | 0 绑定/0 绘制 | 同左 | `motion_budget_test.go` | 既有 |
| A2 | 按压/光标动效 | 节点 ≤32，0 绑定/布局/塑形；帧 ≤8.33ms | 帧 ≤6ms；60fps 重绘 | `motion_budget_test.go` 扩展 | TC120-09 |
| A3 | 流式输出 | p50 ≤6ms、p95 ≤8.33ms、单帧 ≤200ms（避免共享机噪声误报，200ms 视为可见冻结） | p50 ≤6ms | 假模型分片 + 逐帧计时（样本 ≥50） | TC120-07 |
| A4 | 240 回合稳态与滚动 | 每帧 ≤8.33ms | 稳态 ≤6ms | `tt.Frame()` 逐帧 | TC120-06 |
| A5 | 同项目切换（201 聊天 + 24 轮长聊） | open/frame ≤8.33ms；refreshChats/chatsIn ≤50ms | open/frame ≤6ms | best-of-5 | TC120-03 |
| A6 | 跨项目切换（120 项目会话 + 240 UI 回合） | in/out open ≤8.33ms；frame ≤8.33ms | ≤6ms | best-of-5 | TC120-05 |
| A7 | 冷开 120 轮（1.26MB，≥8 回合） | open 与首帧各 ≤8.33ms；内容 ≤2s 就绪；过期/删除结果丢弃 | open/首帧 ≤6ms；内容 ≤100ms（实测 49–63ms） | `TestColdOpenLongChatDoesNotBlockWindow` + `TestColdOpenStaleHydrateDropped` | TC120-04 |
| A8 | 回合结束（徽标） | 帧 ≤8.33ms；UI 线程 0 子进程 | 帧 ≤6ms；徽标 ≤500ms 更新 | 阻塞桩 `gitBranchQuery` | TC120-02 |
| A9 | 启动首帧 | ≤16.7ms（豁免 8.33） | ≤16.7ms，交互 ≤2 帧 | 启动后首帧计时 | TC120-08 |
| A10 | 真实 120Hz 窗口 | 5 分钟脚本化操作 0 帧 >8.33ms（启动单列） | 0 帧 >6ms（p95） | `MYGO_FRAME_STATS=1` 解析 | TC120-12 |
| A11 | 静态规则 | 热路径与打开路径 AST 门禁 0 违规 | — | `go test ./internal/archtest` | TC120-01/10/11 |

全局规则：① 性能门禁在独立 `app timing` job 跑，`raceEnabled` 阈值 ×10；② 新增测试必须做过变异验证；③ 不削弱既有门禁/审批/红线/沙箱/签名/审计；④ 不改模型可见工具、组、`internal/prompt/yy.md`；⑤ 未跑 `-race` 时不得声称本地已跑（本机无 C 编译器，以 CI Race job 为准）。

## §4 测试用例（TC120-01..12）

| 编号 | 类型 | 用例/落点 | 夹具与断言 | 旧实现预期（fail-before） | 变异验证 |
|---|---|---|---|---|---|
| TC120-01 | AST | 扩展 `TestWindowHotPathsNeverBlockOnDiskOrLocks`（`internal/archtest/ui_block_test.go`） | `windowHotFuncs` 增 `branchBadge`、`branchBadgeOf`、`readBranchBadge`、`dropBranchBadge`、`projectRow` 等（按实现命名）；`isBlockingWindowCall` 增 `runGit`/`runGitLimited`/`runGitReadOnly`/`gitBranchQuery` | 旧 `readBranchBadge` 同步调 `gitBranchQuery` → FAIL | 在已修复函数里临时加回 `gitBranchQuery` 调用应 FAIL |
| TC120-02 | runtime watchdog | `TestTurnEndBadgeDoesNotBlockFrame`（`internal/app/perf_test.go`） | 替换 `gitBranchQuery` 为阻塞 500ms 桩；发送一轮并结束；断言 `tt.Frame()` ≤8.33ms（目标 6ms）且徽标 ≤2s 内异步显示新分支 | 旧实现帧被 500ms 卡住 → FAIL | 还原同步 `readBranchBadge` 应 FAIL |
| TC120-03 | perf（TIMING_TESTS） | `TestChatSwitchFrame120Hz`（`perf_test.go`） | 24 轮/253KB 长聊 + 201 聊天；热切换 open ≤8.33ms（目标 6ms）、frame ≤8.33ms（目标 6ms），best-of-5；断言复用 store 与 turns | 旧实现 frame 8.79ms 对 6ms 目标 FAIL（门禁阈值 8.33ms 下记录 p95） | 还原旧渲染路径应超阈值 |
| TC120-04 | perf（TIMING_TESTS） | `TestColdOpenLongChatDoesNotBlockWindow`（`perf_test.go`） | 120 轮/1.26MB（`writeLongChat`）；`openConversationNow` 后首帧 ≤8.33ms（目标 6ms）；≤2s 内 240 UI 回合就绪；期间切换/清空使旧回填丢弃 | 旧实现同步 open 60.8ms → FAIL | 去掉 token 守卫应出现过期回填或卡帧 |
| TC120-05 | perf（TIMING_TESTS） | `TestCrossProjectSwitchUnder120Hz`（`perf_test.go`） | 120 项目会话 + 240 UI 回合长聊；in/out open 与 frame 均 ≤8.33ms（目标 6ms） | 旧 `lastActive` 读盘（HEAD）73–82ms → FAIL；worktree 20.6ms 若真实则 FAIL | 还原 `convMeta` 缓存应 FAIL |
| TC120-06 | perf（TIMING_TESTS） | `TestLongChatScrollFramesUnder120Hz`（`perf_test.go`） | 240 回合，滚动 20 帧；每帧 ≤8.33ms，稳态中位数 ≤6ms | 首帧 >8.33ms 的路径若命中则 FAIL | 关闭 `ui.List` 虚拟化应 FAIL |
| TC120-07 | perf（TIMING_TESTS） | `TestStreamingFramesUnder120Hz`（`perf_test.go`） | 假模型分片流式 200 片；逐帧计时，样本 ≥50：max ≤8.33ms、p95 ≤6ms | 引入同步重活（如每片读盘）应 FAIL | 在流式回调加同步 IO 应 FAIL |
| TC120-08 | perf（TIMING_TESTS） | `TestStartupFirstFrameBudget`（`perf_test.go`） | 冷启动首帧 ≤16.7ms | 旧启动 26.5ms → FAIL | 还原全量挂载应 FAIL |
| TC120-09 | perf/motion | `TestDecorativeAnimationsRunAtSixtyFPS`（`motion_budget_test.go` 扩展） | 按压/光标动画 `AnimationFrameRate(60)` 生效：100ms 窗口重绘 ≤7 帧、每帧 ≤6ms；节点预算仍 ≤32 | 未设帧率时 120Hz 重绘 12 帧 → FAIL | 去掉帧率设置应 FAIL |
| TC120-10 | AST | `TestOpenPathNeverBlocksOnDiskOrLocks`（`ui_block_test.go` 新增） | 根集合 `openConversationNow`/`hydrate`/`ensureStore`/`restoreChatPreview`/`followProject`/`refreshDiffIfShown`/`loadDir`；允许 `go` 语句逃逸，禁止同步 session/transcript/os/exec/git/锁/网络；白名单仅 `convMeta` 与注释说明的已缓存快路径 | 旧 `hydrate`/`loadDir` 同步读盘 → FAIL | 在 `hydrate` 临时加同步 `session.Read` 应 FAIL |
| TC120-11 | AST/行为 | `TestSidebarEvaluatesProjectChatsOncePerRender`（`perf_test.go` 或 `ui_block_test.go`） | 200 会话 30 项目：渲染帧 ≤6ms；`chatsIn` 调用次数/项目/渲染 ≤1 | 双次求值下计数为 2 → FAIL | 还原 `sidebar.go:159,163` 双调用应 FAIL |
| TC120-12 | 真机脚本（nightly/人工） | `scripts/frame_stats_check.py` + 真机流程 | 解析 `MYGO_FRAME_STATS=1` 输出：5 分钟四场景 0 帧 >8.33ms（启动段单列 ≤16.7ms）；输出拆分表入交接日志 | 修复前场景记录（冷开/回合结束/切换）出现 >8.33ms 帧 | 不适用（真机验收） |

## §5 门禁落点

| 门禁 | 文件/通道 | 触发 | 阻断级别 | 状态 |
|---|---|---|---|---|
| 热路径 AST 门禁（含徽标） | `internal/archtest/ui_block_test.go` → `TestWindowHotPathsNeverBlockOnDiskOrLocks` | `verify_fast.py`（archtest）+ CI Gates | 必需 | 扩展（TC120-01） |
| 打开路径 AST 门禁 | `internal/archtest/ui_block_test.go` → `TestOpenPathNeverBlocksOnDiskOrLocks` | 同上 | 必需 | 新增（TC120-10） |
| 帧预算性能门禁 | `internal/app/perf_test.go` + `scripts/test_all.py` `TIMING_TESTS`（独立 `app timing` job） | `test_all.py` / CI `Test` job | 必需 | 新增/扩展（TC120-03..08） |
| 动效预算门禁 | `internal/app/motion_budget_test.go` | `go test ./internal/app` | 必需 | 扩展（TC120-09） |
| 侧栏求值计数 | `perf_test.go` / AST | 同上 | 必需 | 新增（TC120-11） |
| 真机帧统计 | `scripts/frame_stats_check.py` + `MYGO_FRAME_STATS=1` | nightly/人工 | 非 PR 阻断 | 新增（TC120-12，P2） |
| 元门禁 | `AGENTS.md` 约定：fail-before、变异验证、oracle 独立提交、`verify_fast.py` 17 checks 保持 | 每次提交 | 必需 | 沿用 |

新增预算常量（`perf_test.go`）：`frame120 = 8333 * time.Microsecond`、`frameTarget = 6 * time.Millisecond`；断言助手 `assertFrameBudget(t, name, d, hard)`，`raceEnabled` 时阈值 ×10。

## §6 风险与边界

1. **wall clock 抖动**：性能门禁依赖 CPU 帧成本；已放独立 timing job、best-of-5、双阈值（目标值仅验收用，门禁取硬预算）；CI 负载极高时仍可能偶发，需按 `docs/2026-12-26-flaky-tests.md` 登记而非放宽预算。
2. **O2 异步竞态**：切换/清空/新消息/关闭 store 与后台读取并发，必须 token + 版本守卫 + `a.post` 回填；新增过期丢弃、重复打开去重、关闭时取消测试。
3. **O3 内存上限**：塑形/行缓存需固定容量 LRU，避免长会话内存增长；命中率未测，先 spike 再定方案。
4. **MyGo 回退路径**：无 GPU 驱动时走 WARP/CPU 光栅（`MYGO_GPU=0`），120Hz 无保障；本计划的 120Hz 承诺以 D3D11 默认路径为前提。
5. **`ui.Tester` 固定 16ms 时钟**：单测只能测 CPU 帧成本，不能证明 vsync 节奏；真实 120Hz 由 O8/TC120-12 真机验收。
6. **不改边界**：不新增/改名模型可见工具或组、不改 `internal/prompt/yy.md`、不削弱审批/红线/沙箱/签名/审计。

## §7 未验证与待定

1. 真实 120Hz 显示器 + D3D11 呈现（含 `MYGO_UNCAPPED=1` 帧余量）未测。
2. 徽标 git 耗时 100–200ms 来自源码注释，未单独计时（TC120-02 会实测并固化）。
3. worktree `inFrame 20.6ms` 归因未定（阶段 0 复测）。
4. O3 方案 A/B/C 的塑形缓存命中率与内存成本未测（阶段 3 profile 选型）。
5. 500+ 回合、含图片附件的真实会话冷开未测；500 UI 回合冷开 120–250ms 为线性推算。
6. Diff 面板 `refreshDiffIfShown` 与右侧 WebView 预览重载成本未测（O5/O8）。
7. 本机无 C 编译器，`-race` 以线上 CI `Race detector` 作业为准；未跑完整 `scripts/test_all.py` 时以 `verify_fast.py` + 定向测试为准。

## §8 执行状态（2026-12-29，分支 `perf/120hz`，worktree `../yy-120hz`）

| 项 | 状态 | 提交 | 实测/说明 |
|---|---|---|---|
| 阶段 0 预算常量 | 完成 | `7affeb6` | `perf_test.go` 增 `frame120 = 8333µs`、`frameTarget = 6ms`；尚未复测 worktree `inFrame 20.6ms` 归因 |
| O1 徽标 git 后台化 | 完成 | `7affeb6`、`cfebb34` | 项目分支读取改 goroutine + `a.post` + epoch/每聊天 generation 守卫；worktree 徽标仍纯内存；`TestTurnEndBadgeDoesNotBlockFrame`（300ms git 桩下 drop+下帧须 ≤8.333ms；旧同步实现实测 375ms FAIL）与 AST 门禁（旧实现 `branchBadgeOf: gitBranchQuery / tools.GitRoot` FAIL） |
| O4 侧栏双次求值去重 | 完成 | `8b4249e`、`5da0cf7` | `projectHasVisibleChats` 无排序空状态检查；AST 门禁 `TestSidebarEvaluatesProjectChatsOncePerRender`（旧实现 `projectGroup calls visibleProjectChats 2 times` FAIL） |
| TC120-03 / TC120-05 切换 120Hz 门禁 | 完成 | `6ee3ab1`、`e83e87d` | `TestChatSwitchFrame120Hz`：跨项目切入已暖 24 轮长聊 + 150 其他聊天，open/frame 均须 ≤8.333ms（best-of-5，race ×10）；恢复旧 `lastActive` 实测 FAIL `139.7601ms`；修复后 open 0s、frame 3.567ms。入 `TIMING_TESTS` |
| TC120-06 长聊滚动 120Hz 门禁 | 完成 | `6ee3ab1` | `TestLongChatScrollFramesUnder120Hz`：240 回合滚动 12 次，最差帧 537.1µs（目标 6ms）；入 `TIMING_TESTS` |
| TC120-07 流式帧门禁 | 完成 | `835b5e0`、`758db5b` | `TestStreamingFramesUnder120Hz`：60 个 SSE 分片，逐帧计时，p95 ≤6ms 且最差 ≤8.333ms；实测 p95 1.75ms / 最差 7.85ms；每片加 15ms 阻塞变异实测最差 959.9ms FAIL；入 `TIMING_TESTS` |
| TC120-12 真机帧统计脚本 | 脚本完成（真机采基线待做） | 见 `handover-log.md` §233 | `scripts/frame_stats_check.py`：解析 `mygo: frame N took X ms`（含 animation/layout/paint/present/other 与 paced/uncapped），`--budget-ms` 默认 8.333、`--skip-first` 默认 1、`--min-frames` 防空日志误过；11 项单测（`scripts/test_frame_stats_check.py`，已入 `verify_fast.py` `SELF_TESTS`） |
| O2 冷开拆解（为下一批准备） | 已测量 | — | 120 轮/1.26MB 实测：`session.Acquire` 4.6ms、`transcript.Open` 25.7ms、`syncStoreMeta` 17.2ms（写 meta 签名+fsync）、`turnsFromStore` 10.3ms（240 UI 回合）、`openConversationNow` 合计 70.5ms（含重复重建）；`turnsFromStore` 内改 `a.ids++` 并读 `a.convs`/`a.chatRoot`，全异步需先解决这些共享状态（或仅后台化 Acquire+Open+syncMeta，把 turns 留在 UI 需优化到 <6ms） |
| O2 冷开长会话异步化 | 完成（≥8 回合） | `f10030d`、`0ce8dbd` | `c.hasMeta && c.meta.Turn >= asyncHydrateTurns(8)` 的冷开走 `startHydrate`：后台 `SessionDir`+`session.Acquire`+`transcript.Open`+按需 `SetMeta`+`turnsFromStoreIn`（`hydrateView` 快照），经 `a.post` 由 `landHydrate` 按 `hydSeq`/`deleted`/已有 `store` 守卫落地并释放多余锁；`turnsFromStore` 拆出 `turnsFromStoreIn`、`artifactSnapshotSetFor`、id 改 `nextID()` 互斥；删除会话使在途读取失效；≤7 回合聊天保持同步打开（现有测试语义不变）。120 轮冷开：修复后 open 3.0ms / 首帧 2.0ms / 内容 49–63ms；还原同步实现变异实测 open 47.0ms FAIL。新增 `TestColdOpenLongChatDoesNotBlockWindow`（入 `TIMING_TESTS`）、`TestColdOpenStaleHydrateDropped`；3 个既有长聊 perf 测试改 `waitTurns` 等异步落地 |
| O3 切换帧塑形/布局缓存 | 完成（可行部分） | `f0441ae`、`c2971aa` | Profile（80 次热切换，24 轮/253KB）：切换帧 layout 主导（2–4ms），其中 cgocall（字体塑形）约 40%；MyGo 固定版本 `ui.List` 无跨聊天行缓存/塑形缓存 API（无 `Cache`/`Retain` 选项），启动/滚动测试证明 app 层 `replyDisplay` 已缓存。采用方案 C（减少每帧挂载行）：线程列表 `.Overscan(1)` 替代默认 2，每次切换塑形文本 91→47、节点 measured 386→215，热切换平均帧 2.99ms→2.25ms、`TestChatSwitchFrame120Hz` 帧 2.0ms（目标 6ms / 硬 8.333ms）；代价为 Tab/辅助技术越界预读由 2 行降为 1 行（注释已写明）。门禁 `TestChatSwitchShapesNearbyRows`（单次切换塑形 ≤64，默认 overscan 2 实测 91 FAIL）；未做整行缓存（需 MyGo 侧支持，记为后续） |
| O5 打开路径其余同步 IO | 未开始 | — | `followProject→loadDir`、`restoreChatPreview`、`refreshDiffIfShown`、`explorer`/`doceditor`、`/worktree` 与 Diff 的 `runGit*` 仍同步 |
| O6 启动首帧 | 未开始 | — | 复测（临时探针）：30 个恢复会话首帧约 32.7ms（`MYGO_FRAME_STATS=all`：layout 23.5ms / paint 9.2ms，546 节点 / 94 文本塑形，含 1 次 GC）；最小空 app 13.6ms；未优化 |
| O7 装饰动画 60fps | 未开始 | — | 查 MyGo 源码：`AnimationFrameRate` 仅能在自定义 `Draw` 内调用，yy 的 `streamCursor` 用 `ui.Keyframes`/`LiveOpacity`，无逐动画帧率参数；需自定义绘制或 MyGo 支持，暂缓 |
| O8 真机 120Hz 基线 | 部分 | — | 解析脚本 `scripts/frame_stats_check.py` 与 11 项单测完成；真机采基线仍待做 |
| TC120-02 / 04 / 07 / 08 / 09 / 10 / 12 | 部分完成 / 未开始 | — | TC120-01 并入热路径 AST 扩展；TC120-02 徽标 watchdog 完成；TC120-03/05/06 切换与滚动；TC120-04 冷开异步完成（见 O2）；TC120-07 流式完成（见上）；TC120-12 脚本完成；TC120-08 启动首帧、TC120-09 动画帧率、TC120-10 打开路径 AST 仍待做 |

未改为 `verify_fast.py` 全量复跑与完整 `python -B scripts/test_all.py`；已跑定向测试与 `internal/archtest` 全量（见 `handover-log.md` §232）。
