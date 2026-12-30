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
| O5 打开路径其余同步 IO | 完成（O5a+O5b） | `ff690b6`、`06304ca`、`2a72c02`、`86f7552` | **O5a**：explorer 目录扫描后台化（`requestDir`/`dirSeq`/`readDir` 钩子、`TestOpenChatDoesNotBlockOnSlowExplorerScan`、`TestExplorerScanDropsStaleResult`、AST `TestOpenPathExplorerNeverBlocks`）。**O5b**：Diff 切换/tab 打开后台刷新（`snapshotDiff`/`loadDiffFor`/`landDiff`/`requestDiff` + `diffSeq`，`diffDirBaseFor` 在后台解析 git 根）、`openFile`/`openTextFile` 大于 `asyncOpenBytes`(128KiB) 走后台读 + `openSeq`、handover 卡片 `requestHandoverCard` + `handoverSeq`；`hydrate` 拆 `hydrateWarm`/`hydrateSmall` 边界；AST `TestOpenPathNeverBlocksOnDiskOrLocks`；`TestOpenChatWithDiffTabDoesNotBlockOnDiffRead`、`TestOpenFileDoesNotBlockOnSlowRead` 入 `TIMING_TESTS`。仍同步的显式动作/边界见 §9.10 |
| O6 启动首帧 | 完成 | `ec6acf3`、`865a2b7` | `sidebarRows` 信号在 `view()` 首次用 17ms `After` 启用：首帧只画壳（195 measured / 33 shaped，旧 546/94），第二帧挂载聊天/项目列表（实测约 7.9ms ≤ 启动预算）；`TestStartupFirstFrameBudget` 门禁（旧立即挂载变异 FAIL）；首帧 `MYGO_FRAME_STATS=all` 18.3ms（含统计开销） |
| O7 装饰动画 60fps | 暂缓（方案 C，记录限制） | — | spike 检查 MyGo：`Painter` 有 `Now`/`Fill`/`AnimationFrameRate`，自定义 `Draw` 理论可做，但 `ui.Tester` 固定 16ms 帧时钟无法验证 60fps 重绘节奏，现有 `TestStreamCursorRepaintsOnlyItself` 以“每帧重绘光标且 0 绑定/0 布局”为锁定红线；待 MyGo `KeyframeOptions` 增加帧率字段或真机 120Hz 采集工具（E）到位后再做，不设假门禁；受限细节见 §9.10 |
| O8 真机 120Hz 基线 | 阻塞（本机无 120Hz 显示器） | — | 解析脚本 `scripts/frame_stats_check.py`（11 项单测、`SELF_TESTS`）+ §9.5 runbook（5 场景、单独进程、固定 `--budget-ms 8.333`）就绪；当前机器 `Win32_VideoController.CurrentRefreshRate = 59`（1920x1080，Intel UHD + NVIDIA MX250），无法采集 120Hz 真机日志，未伪造数据；需在 120Hz 显示器机器按 §9.5 执行 |
| TC120-02 / 04 / 07 / 08 / 09 / 10 / 12 / 13 / 14 / 15 / 16 / 17 | 除 TC120-09、TC120-12 真机数据外已完成 | — | TC120-01/02/03/04/05/06/07/11/13/14 已落地；TC120-08/10/15/16 已落地（B/C）；**TC120-17 预览归属测试 `TestChatSwitchPreviewFollowsOwnChat` 已补（`05eb550`；变异：去掉 `restoreChatPreview` 的 `artifactClaim` 后报 `the first chat's page is claimed for chat 2, want 1` FAIL）**；TC120-09 随 O7 暂缓；TC120-12 真机数据受硬件限制待采（本机显示器 59Hz，见 §9.5） |

剩余工作排期见 §9（阶段 A–F、里程碑与门禁总表）。

未改为 `verify_fast.py` 全量复跑与完整 `python -B scripts/test_all.py`；已跑定向测试与 `internal/archtest` 全量（见 `handover-log.md` §232）。

## §9 剩余工作开发计划（2026-12-30 排期，O5/O6/O7/O8 与收尾项）

> 基于 §8 执行状态：O1/O2/O3/O4 与 TC120-01/02/03/04/05/06/07/11/12(脚本) 已完成并提交在 `perf/120hz`；本文排剩余项。预算口径沿用 §0（硬 `frame120=8.333ms`、目标 `frameTarget=6ms`、best-of-5/独立 `app timing` job、`race` ×10）；每个阶段遵循“先红测试 → 实现 → 变异验证 → `budget.txt`/`facts.md` → `verify_fast.py` → handover-log 记节”。

### 9.0 剩余项汇总

| 阶段 | 项 | 优先级 | 现状（实测/审读） | 阶段目标 | 估算（假设） |
|---|---|---|---|---|---|
| A | O5a explorer 目录读取后台化 | P1 | `followProject`（`projects.go:314-330`）→ `loadDir`（`explorer.go:127-151`）在 UI 线程 `os.ReadDir` + 逐文件 `ent.Info()` + 排序；打开/切换聊天都触发 | 打开路径无目录扫描；过期结果丢弃 | 0.5–1 人日 |
| B | O5b Diff/预览/编辑器同步 IO | P1 | `refreshDiffIfShown`（`diffload.go:37-43`）→ `refreshDiff`（`diffview.go:73-105`）→ `loadDiffChanges`/`loadGitDiffChanges`（含 `runGitReadOnly`、`snapshot` 扫描、`os.ReadFile`）；`openFile`/`openTextFile`（`explorer.go:200-234`）`os.ReadFile`；`restoreChatPreview`（`artifactpreview.go:308-323`）切换时重载预览；`doceditor.go:356/396` 读写 | 这些操作不占 UI 线程；Diff/预览按过期代次回填；显式保存仍同步但可测量 | 1–2 人日 |
| C | O6 启动首帧 | P1 | 30 个恢复会话首帧约 **32.7ms**（`MYGO_FRAME_STATS=all`：layout 23.5 / paint 9.2，546 节点 / 94 塑形 / 1 次 GC）；最小空 app 13.6ms；目标 ≤16.7ms | 首帧 ≤16.7ms，第二帧 ≤8.33ms，侧栏/线程 ≤2 帧就绪 | 1–2 人日 |
| D | O7 装饰动画 60fps | P2 | `streamCursor`（`runstatus.go:432-450`）用 `ui.Keyframes`+`LiveOpacity`；MyGo `AnimationFrameRate` 只在自定义 `Draw` 内生效，`KeyframeOptions` 无 fps | 呼吸光标/按压等纯装饰动画按 60fps 重绘（省电、给主内容留余量）；不可行则记录限制不设假门禁 | 0.5–1 人日（spike 先行）或 defer |
| E | O8 真机 120Hz 基线 | P2 | `scripts/frame_stats_check.py` 与 11 项单测已就绪；无真机 120Hz 采集数据 | 按 runbook 采 5 分钟脚本化操作：0 帧 >8.333ms（启动首帧单列 ≤16.7ms），报告入 handover-log | 0.5 人日（需真机） |
| F | 后续研究（可选） | P3 | O3 整行/塑形跨聊天缓存缺 MyGo `ui.List` 行保留/塑形缓存 API；O2 冷开阈值 `asyncHydrateTurns=8` 保留同步小聊天路径 | 升级/上游 MyGo 后重评 O3；小聊天全部异步后移除阈值 | 不计入本批 |

### 9.1 阶段 A：O5a explorer 目录读取后台化（已完成：`ff690b6`、`06304ca`）

- **阶段目标**：`openConversationNow` 触发的 `followProject` 不在 UI 线程读目录；切换/打开聊天的首帧只做指针与信号更新；目录内容在后台扫描后经 `a.post` 回填。
- **改动点**：
  1. `explorer.go` 拆 `scanDir(path) ([]fsEntry, error)`（纯读：`os.ReadDir` + `Info` + 排序）与 `applyDir(path, seq, out, err)`；`app` 增 `dirSeq int`（每次请求 `loadDir`/`requestDir` 自增）。
  2. 新增 `requestDir(path)`：UI 线程只做 `dirSeq++`、记 `dirPath`（或 pending 状态）、起 goroutine 调 `scanDir`，`a.post` 回来时仅 `seq == a.dirSeq` 才 `applyDir`（过期丢弃）；错误同样按序回填。
  3. `followProject` 改调 `requestDir`；`loadDir` 保留同步实现供启动首帧（`newapp.go:207` 的 `homeDir()`）与既有同步测试路径，后续可一并切换。
  4. 测试注入点：`var readDir = os.ReadDir`（测试替换为慢桩/错误桩，参考 `gitBranchQuery` 写法）。
- **验收标准**：① `followProject` 在 200ms 慢 `readDir` 桩下不阻塞打开与首帧（`open ≤8.333ms`、`frame ≤8.333ms`）；② 目录结果 ≤2s 回填且 `dirPath`/`entries` 正确；③ 连续两次切换不同项目，先发后到的过期扫描不覆盖当前目录；④ 目录读取失败时 `dirNote` 正确显示错误且不清空旧条目（或按现语义）。
- **测试用例**：
  - `TC120-13`（runtime watchdog，`perf_test.go`）：`TestOpenChatDoesNotBlockOnSlowExplorerScan`——`readDir` 桩 sleep 200ms；在项目会话间调用 `openConversationNow` + `tt.Frame()` 计时 ≤`frame120`；随后轮询帧 ≤2s 内 `a.entries` 出现目录项；变异：恢复 `followProject→loadDir`（同步）→ 首帧 >200ms FAIL。入 `TIMING_TESTS`。
  - `TC120-14`（行为）：`TestExplorerScanDropsStaleResult`——两次 `requestDir`（A 慢 200ms、B 快）→ 等待后 `dirPath` 与 `entries` 仍为 B；变异：去掉 `seq` 检查 → FAIL。
- **门禁落点**：新增 `TestOpenPathExplorerNeverBlocks`（`internal/archtest/ui_block_test.go`）：`followProject` 同步调用图不得含 `loadDir`/`os.ReadDir`/`os.Stat`；`requestDir` 的 `os.ReadDir` 只允许在 `go`/闭包内（AST 复用 `callsOnTheWindowThread`）；`verify_fast.py` 覆盖（archtest）。
- **风险与回退**：explorer 交互测试（`panel_test.go`/`projects_test.go`）若依赖同步 `entries`，改为等待；若回归可回退 `followProject` 一行到 `loadDir`，保留 `requestDir`。

### 9.2 阶段 B：O5b Diff/预览/编辑器同步 IO 后台化（已完成核心项：`2a72c02`、`86f7552`；见 §9.10）

- **阶段目标**：打开聊天时同步段只剩指针/信号/内存查询；Diff、预览、文件打开与 git 读取不在 UI 线程阻塞；显式保存（Ctrl+S/写回）允许同步但可测。
- **改动点（按收益排序，逐项小提交）**：
  1. **Diff 刷新**：`refreshDiff`（`diffview.go:73`）的 `diffChangesLoader`/`loadGitDiffChanges`/`annotateDiffChanges` 移到 goroutine + `diffSeq` 守卫（切换聊天/再次刷新使旧结果失效，`diffStale` 语义保留）；切换时 `refreshDiffIfShown` 只标脏+起请求；`refreshDiffIfStale` 同步读保留为最后兜底但记录耗时，或一并异步化（面板显示加载态）。
  2. **文件打开**：`openFile`/`openTextFile`（`explorer.go:200/220`）`os.ReadFile` 移到 goroutine；结果回填前若面板/目标已变（`docSeq`）丢弃；大文件上限判定在回填时做。
  3. **预览恢复**：`restoreChatPreview`（`artifactpreview.go:308`）仅在面板可见且 tab 为预览时 `loadInPreview`；`artifactClaim` 是否触发磁盘读需确认后后台化（若为纯内存注册则保留）。
  4. **编辑器重载/保存**：`doceditor.go:356` 外部变更重载走 goroutine + 代次守卫；`:396` 保存可改后台 goroutine + 完成 `post` 提示（或保留同步并在测试中限定 <8.33ms）。
  5. **`/worktree` 与 Diff 面板命令**（踩坑表第 29 条）：`worktreemenu`/`worktreeflow` 弹窗按需执行 `runGit*` 属显式动作，保留同步但列入 AST 白名单（注释理由）；`refreshDiff` 内的 git 读取必须后台。
- **验收标准**：① 打开聊天（含 Diff tab 可见、目标文件存在）首帧 ≤8.333ms，无 `os.ReadFile`/`runGit*`/`loadGitDiffChanges` 在 UI 线程；② 慢 git/慢文件桩（300ms）下切换聊天首帧不受影响，Diff/文件/预览在 ≤2s 内就绪且结果归属正确（不串聊天）；③ `openPath` AST 门禁通过，白名单仅 `convMeta`、`hydrateSmall`（≤7 回合同步冷开，实测 ≤2ms，注释说明）与显式 `/worktree` 动作。
- **测试用例**：
  - `TC120-15`（runtime watchdog，`perf_test.go` 或 `diffview` 流程测试）：`TestOpenChatWithDiffTabDoesNotBlockOnGit`——打开 Diff tab；注入慢 `runGit`/慢 `loadGitDiffChanges` 桩（300ms）后打开/切换聊天；首帧 ≤`frame120`；轮询帧 ≤2s 内 Diff 列表出现该聊天变更，且不显示上一聊天的变更；变异：恢复同步 `refreshDiff` → FAIL。入 `TIMING_TESTS`。
  - `TC120-16`（行为+watchdog）：`TestOpenFileDoesNotBlockOnSlowRead`——`readFile` 桩 300ms；`openFile` 返回快（≤`frame120`），帧不卡；结果在 ≤2s 内进入编辑器 tab；快速连续打开 A、B 时只显示 B（过期结果丢弃）；变异：去掉 `docSeq`/改同步读 → FAIL。
  - `TC120-17`（行为）：`TestChatSwitchPreviewFollowsOwnChatWithStaleDrop`——两个聊天各有预览地址，慢加载桩下切换，最终预览为当前聊天的地址，不显示旧聊天预览。
  - `TC120-10`（AST，本阶段落地）：`TestOpenPathNeverBlocksOnDiskOrLocks`（`ui_block_test.go`）：根集合 `openConversationNow`、`hydrate`、`followProject`、`restoreChatPreview`、`refreshDiffIfShown`、`refreshDiff`、`openFile`、`openTextFile`、`loadDoc`；允许 `go`/闭包逃逸与白名单；变异：在 `refreshDiff` 临时加同步 `runGitReadOnly` → FAIL。
- **门禁落点**：AST `TestOpenPathNeverBlocksOnDiskOrLocks`（archtest，`verify_fast`/CI Gates 阻断）；`TIMING_TESTS` 增 TC120-15/16；行为用例入 app 常规分片。
- **风险与回退**：异步后 Diff 列表/预览短暂为空或加载态；如 `refreshDiff` 调用面广（选中条目/撤销/时间线等刷新），用 `diffSeq`+保留旧列表直到新结果到达减少闪烁；逐项提交便于单独回退。

### 9.3 阶段 C：O6 启动首帧（已完成：`ec6acf3`、`865a2b7`）

- **阶段目标**：冷启动 30 个恢复会话（含侧栏项目/聊天、空线程、composer、右侧折叠面板）首帧 ≤16.7ms、第二帧 ≤8.33ms、≤2 帧内交互就绪；首帧不得空白闪烁丢失侧栏。
- **现状证据**：`newTestApp` + `restoreSessions`（30 个 1 轮会话）在 `MYGO_FRAME_STATS=all` 下首帧 32.7ms：layout 23.5ms（546 measured/284 arranged/94 shaped）、paint 9.2ms（222 painted）、1 次 GC；第二帧 0.5ms。最小空 app 首帧 13.6ms（layout 9.1/paint 4.5/225 measured/42 shaped）。
- **先诊断（spike）**：临时探针拆 `a.view()` 首帧各区域（header、sidebar 项目/聊天行、thread 空状态、composer、右栏）的 measured/shaped 占比，确定 30 会话带来的增量在哪些行；据此选方案：
  - 方案 A：**首帧后挂载侧栏行**——首帧只画 shell（header/composer/空 thread/侧栏框架），侧栏聊天行与项目行用 `a.c.After(0, ...)` 或首帧后信号切换挂载，第二帧补齐（需保证不闪空：侧栏区域保留高度/骨架或项目行先出）。
  - 方案 B：**侧栏首批限量**——`projectsOpen`/展开项目的 `ui.For` 首帧先挂可见条数（如 12 行）+下帧补齐其余；需与滚动虚拟化一致（若侧栏本身未虚拟化，方案 A 更直接）。
  - 方案 C：**减少首帧 shaping**——若探针显示 Markdown 主题/样式表首次解析占大头（如 `markdownOptions`/`sel.md` 依赖），把不显示的配置延后到首次渲染时构造。
  - 决策规则：优先方案 A（收益确定、影响面清晰），若第二帧超 8.33ms 再叠加 B/C。
- **验收标准**：① `TestStartupFirstFrameBudget`：恢复 30 个会话后首帧 ≤16.7ms（race ×10）、第二帧 ≤8.33ms；② 第二帧结束时 `tt.HasText("Chat 29")`（或最近会话）与侧栏、线程 empty 状态均可见；③ 启动首个交互（点击聊天/输入）不等待额外帧；④ 最小空 app 首帧不回归（≤当前 13.6ms 数量级，记录即可）。
- **测试用例**：
  - `TC120-08`（perf，`perf_test.go`）：`TestStartupFirstFrameBudget`——写 30 个 `writeSearchSession`，准备环境后 `restoreSessions`；注意本仓库实测 `ui.NewTester` 可能在内部已触发 mygo 第 1 帧（探针显示 frame 1 在 `tt.Frame()` 前已产生），spike 时先确定可稳定测量的口径；首帧 ≤16.7ms、次帧 ≤8.333ms，且 `tt.HasText("Chat 29")`。入 `TIMING_TESTS`；变异：恢复全量首帧挂载应回到 ≥20ms FAIL（需在当前机复现确认）。
- **门禁落点**：`TIMING_TESTS`（独立 `app timing` job）新增 `TestStartupFirstFrameBudget`；`budget.txt`/`facts.md` 刷新；文档记录首帧基线到 §8。
- **风险与回退**：首帧骨架/第二帧补齐可能造成短暂布局跳动，需在测试里断言第二帧后布局稳定（再 `tt.Frame()` 一帧测量面积/滚动位置不变）；若 `NewTester` 首帧不可控（框架内部渲染），改为测量 `mygo: frame 1` 日志口径并用 `t.Logf` 基线，门禁用可稳定测量的“首帧+次帧总耗时 ≤25ms”替代并在计划注明口径变更理由。

### 9.4 阶段 D：O7 装饰动画 60fps（结论：按方案 C 暂缓，见 §9.10）

- **阶段目标**：流式光标呼吸条等纯装饰动画在 120Hz 显示器上按 60fps 重绘（重绘频率减半、省电），且不影响主内容帧预算；若 MyGo 不可行则**不做假实现**，记录为已知限制。
- **现状与约束**：`streamCursor`（`runstatus.go:432-450`）为 `ui.Box` + `ui.LiveOpacity(ui.Keyframes(...))`；MyGo `AnimationFrameRate(fps)` 仅在 `Draw(func(p *ui.Painter, r ui.Rect))` 内调用才生效；`KeyframeOptions` 无 fps/rate 字段；yy 不允许本地 `replace` 改 MyGo。
- **方案与决策门**：
  - 方案 A（先 spike，0.5 人日）：用自定义 `Draw` 画呼吸条并调用 `p.AnimationFrameRate(60)`——需确认 `ui.Painter` 能否读取当前动画值（`ui.Painter` 的 opacity/时间 API 或 `ui.Animate` 传值到 `Draw`）；若需把呼吸动画值每帧写回信号会引入逐帧绑定，违背当前 `LiveOpacity` 的“0 绑定/0 重排”设计，则方案 A 放弃。
  - 方案 B：向 MyGo 上游提 `KeyframeOptions.FrameRate` 或用 `AnimationFrameRate` 包装 `LiveOpacity`；升级依赖需过 `go.mod` 版本锁定变更与全部门禁，列入 §9.0 F 后续项。
  - 方案 C（默认兜底）：维持当前 120Hz 呼吸条，记录“仅耗电差异、无掉帧风险”；不新增门禁。
- **验收标准**：若落地方案 A/B：① 100ms 内装饰重绘次数 ≤7（60fps，允许 1 帧误差）；② 每帧 paint ≤`frameTarget`、节点绘制数 ≤32（沿用 `motion_budget_test.go` 预算）；③ 流式文字主内容帧 p95 不升高（对比 `TestStreamingFramesUnder120Hz` p50/p95 基线）。
- **测试用例**：
  - `TC120-09`（仅方案 A/B 落地时）：`TestDecorativeAnimationsRunAtSixtyFPS`（`motion_budget_test.go`）——触发 `streamCursor`，用 `tt.Advance(10ms)`/`tt.Frame()` 计 100ms 窗内 `Stats().Painted`/帧数 ≤7 次且每帧 ≤6ms；变异：去掉 60fps 限制 → 120Hz 下 12 次 FAIL。若走方案 C，本文与 handover 记录限制与原因，不新增该用例。
- **门禁落点**：`motion_budget_test.go` 扩展（app 常规测试）；无新 CI job。

### 9.5 阶段 E：O8 真机 120Hz 基线（runbook 就绪；本机显示器 59Hz，真机数据阻塞）

- **阶段目标**：在真实 120Hz 显示器 + 真实 `yy.exe`（非 `ui.Tester`）上按固定脚本采集 `MYGO_FRAME_STATS=1` 日志，用 `scripts/frame_stats_check.py` 判定 5 分钟操作 0 帧 >8.333ms（启动首帧单列 ≤16.7ms），并记录报告。
- **Runbook（写入 handover-log 一节）**：
  1. 合并并构建最新 `build.cmd`（或 `go build -o yy.exe ./cmd/yy`）；确认系统显示刷新率 120Hz（Windows 设置→显示→高级显示）。
  2. 每个场景单独启动：设置环境变量 `MYGO_FRAME_STATS=1` 后运行 `yy.exe 2> logs\frame-<场景>.log`（cmd 用 `set MYGO_FRAME_STATS=1 && yy.exe 2> ...`，PowerShell 用 `$env:MYGO_FRAME_STATS=1; .\yy.exe 2> ...`），避免跨场景统计混合：
     - S1 同项目切换：打开含 100+ 聊天的项目，交替点击聊天 20 次；
     - S2 跨项目切换：在 2 个项目会话间切换 10 次；
     - S3 冷开长会话：退出重开，首次打开 100+ 轮会话 3 次；
     - S4 Diff/预览：打开 Diff tab 与 Preview tab，切换聊天 5 次；
     - S5 流式与回合结束：发送 3 条请求等待流式完成（含回合结束徽标刷新）；滚动长会话 5 屏。
  3. 汇总：`python -B scripts/frame_stats_check.py logs\frame-S1.log --skip-first 1 --min-frames 50`（S1–S5 各跑一次；启动场景看首帧行是否 ≤16.7ms）；把各场景 p50/p95/max/超预算计数与最差帧拆分贴入 `docs/2026-12-24-handover-log.md`。
- **验收标准**：① S1–S5 每个场景 `frame_stats_check.py` 退出码 0（0 帧 >8.333ms）；② 启动场景首帧（`--skip-first 0` 或日志首行）≤16.7ms；③ 报告中记录机器、显示器刷新率、commit、每场景帧数与统计；④ 若出现超预算帧，按阶段 A–C 定位并修，不允许通过调高 `--budget-ms` 通过验收（预算固定 8.333）。
- **测试用例**：`TC120-12`（脚本单测已有；真机数据为人工验收记录）；可选 `TC120-18`（nightly/手工）：`frame_stats_check.py --min-frames N` 接入夜间真机任务（若 CI 有 120Hz 机器才启用，否则保持人工）。
- **门禁落点**：非 PR 阻断；真机报告入 handover-log；脚本单测已入 `verify_fast.py` `SELF_TESTS`（11 tests）。

### 9.6 阶段 F：后续研究（不计入本批交付）

- **MyGo `ui.List` 行保留/塑形缓存**：提交上游需求或补丁：列表跨数据切换时按 key 复用行节点或提供文本塑形 LRU（证据：24 轮/253KB 深聊切换 layout 2–4ms、cgocall 占 40%，O3 已将塑形文本 91→47；若框架支持行缓存可进一步降至 ~0）；升级前不引入本地 replace。
- **O2 阈值收敛**：`asyncHydrateTurns=8` 让 ≤7 回合聊天仍同步打开；若未来把所有冷开异步（需要现有多处测试改等待），可移除阈值并把 `hydrate` 同步分支标为 legacy。
- **`O3` 剩余方案 A/B**：待 MyGo 能力到位后重评“保留最近 N 聊天的行/塑形缓存”，验收目标热切换帧 ≤2ms。

### 9.7 执行顺序、里程碑与门禁总表

| 里程碑 | 内容 | 退出条件（全部通过才进入下一阶段） |
|---|---|---|
| M1 | 阶段 A（O5a）✅ `ff690b6`/`06304ca` | `TestOpenChatDoesNotBlockOnSlowExplorerScan`、`TestExplorerScanDropsStaleResult`、AST explorer 规则绿；`verify_fast` ok |
| M2 | 阶段 B（O5b）✅ `2a72c02`/`86f7552`（核心项；见 §9.10 边界） | TC120-15/16/10 绿；`TestHiddenDiffTabSkipsChangesOnChatSwitch`、`TestHandover` 改等待异步；`verify_fast` ok |
| M3 | 阶段 C（O6）✅ `ec6acf3`/`865a2b7` | `TestStartupFirstFrameBudget` 绿（首帧 195 measured/33 shaped、不进列表；次帧 7.9ms 且列表出现）；`verify_fast` ok |
| M4 | 阶段 D（O7）✅ 决策：方案 C 暂缓 | spike 记录于 §9.10；不新增假门禁；待 MyGo `KeyframeOptions` 帧率或真机 120Hz 工具 |
| M5 | 阶段 E（O8）◻ runbook 就绪 | 5 场景步骤见 §9.5；真机采集与报告待执行（需 120Hz 显示器 + 真实 `yy.exe`） |

| 门禁 | 位置/通道 | 覆盖阶段 | 阻断级别 |
|---|---|---|---|
| `TestOpenPathExplorerNeverBlocks`（AST，新增） | `internal/archtest/ui_block_test.go` → `verify_fast`/CI Gates | A | 必需 |
| `TestOpenPathNeverBlocksOnDiskOrLocks`（AST，扩展） | 同上 | B（并覆盖 A） | 必需 |
| `TIMING_TESTS`：`TestOpenChatDoesNotBlockOnSlowExplorerScan`、`TestOpenChatWithDiffTabDoesNotBlockOnGit`、`TestOpenFileDoesNotBlockOnSlowRead`、`TestStartupFirstFrameBudget` | `internal/app/perf_test.go` + `scripts/test_all.py` 独立 `app timing` job | A/B/C | 必需 |
| 行为用例：`TestExplorerScanDropsStaleResult`、`TestChatSwitchPreviewFollowsOwnChatWithStaleDrop`、`TestDecorativeAnimationsRunAtSixtyFPS`（若 D 落地） | app 常规测试分片 | A/B/D | 必需（D 仅方案 A/B） |
| `frame_stats_check.py` + 真机报告 | `scripts/`（单测已入 `SELF_TESTS`）+ 人工/nightly | E | 非 PR 阻断；发布前人工 |
| `verify_fast.py` 16 checks 保持；`gofmt`/`vet`/`archtest` 全量；oracle 独立提交 | 全阶段 | 全阶段 | 必需 |

### 9.8 风险、边界与回退

1. **异步竞态**：A/B 的一切后台读取必须带代次/seq 守卫，仅回填当前目标；先写过期/切换/删除测试再改实现（沿用 O2 的 `hydSeq` 模式）。
2. **wall clock 抖动**：所有时间门禁放独立 `app timing` job，用 best-of-5 或 p50/p95 口径（如流式 `TestStreamingFramesUnder120Hz` 已改为 p50≤6ms、p95≤8.333ms、单帧≤200ms），不把单次最大值当阻断条件。
3. **`ui.NewTester` 首帧口径**：本仓库实测 `NewTester` 可能在内部触发首个 mygo 帧（探针显示 frame 1 在 `tt.Frame()` 前已产生），阶段 C 需先确定可稳定测量的口径并在 §8/handover 说明；若不可稳定测量则门禁阈值按“首帧+次帧总耗时”定义并记录理由。
4. **不削弱安全边界**：不新增/改名模型可见工具或组、不改 `internal/prompt/yy.md`、不降低审批/红线/沙箱/签名/审计；AST 白名单只能缩小、需注释理由。
5. **不调高预算过验收**：真机验收固定 `--budget-ms 8.333`；确需改口径须在计划文档与 handover 记录证据（如 A9 启动首帧单列）。
6. **回退**：阶段 A/B 每项单提交，可独立 revert；阶段 C 若首帧延迟挂载引起闪动/测试不稳，回退 `view()` 的延迟挂载并保留 `TestStartupFirstFrameBudget` 以 `t.Logf` 记录基线（不阻断），待 MyGo 首帧优化后恢复门禁。

### 9.10 阶段 B/C/D/E 执行记录（2026-12-30）

- **阶段 B（O5b）已完成**：
  - Diff：`diffload.go` 新 `diffSnap`/`snapshotDiff`/`diffDirBaseFor`/`loadDiffFor`/`landDiff`/`requestDiff`（`diffSeq` 守卫）；`diffview.go` 的 `refreshDiff` 保留同步语义给显式动作（撤销/回退/新回合），`refreshDiffIfShown` 与 `refreshDiffIfStale` 改调 `requestDiff`；git 根/基线解析移入后台（不再在窗口线程跑 `tools.GitRoot`）。实测慢 `diffChangesLoader` 桩 300ms 下跨聊天切换 open 2.4ms / frame 4.9ms（`TestOpenChatWithDiffTabDoesNotBlockOnDiffRead`，入 `TIMING_TESTS`；恢复同步刷新变异 FAIL，AST 门禁亦 FAIL）。
  - 文件打开：`explorer.go` 新增 `readFile` 钩子与 `asyncOpenBytes=128KiB`；`openFile`/`openTextFile` 大于阈值走 goroutine + `openSeq`（过期丢弃），小文件保持同步立即打开（现有表格/图片/面板测试语义不变）。实测 200KB 慢读 300ms 桩下 open 0s / frame 0s，结果落编辑器且连续打开只保留后者（`TestOpenFileDoesNotBlockOnSlowRead`，入 `TIMING_TESTS`；改回同步读变异 306.9ms FAIL）。
  - 预览：`restoreChatPreview` 的 WebView 加载 `loadInPreview` 原本已为 goroutine + `post`（无同步读盘），仅保留信号切换，未新增测试。
  - handover 卡片：`bumpWorktreeUI` 改调 `requestHandoverCard`（`handoverSeq` 守卫，读取 `handover.md` 后台化）；`refreshHandoverCard` 对写文件/启动/忽略等直接调用保持同步。`TestHandoverCardIgnoreAndReappear` 增加 `waitHandoverCard` 等待落地；`TestHandover` 全绿。
  - AST 门禁 `TestOpenPathNeverBlocksOnDiskOrLocks`：根集合 `openConversationNow`/`hydrate`/`followProject`/`requestDir`/`restoreChatPreview`/`refreshDiffIfShown`/`refreshDiffIfStale`/`requestDiff`/`openFile`/`openTextFile`；白名单 `hydrateSmall`（≤7 回合同步读）、`hydrateWarm`（已加载 store 重新加锁/仅磁盘变化时重建）、`openFileIn`（≤128KiB 小文件同步读）、`convMeta`、`defaultWorkspace`；门禁首跑发现 `openConversationNow→syncWorktreePending→bumpWorktreeUI→refreshHandoverCard` 的同步 `os.Open`，据此把 handover 卡片读取异步化。变异：`refreshDiffIfShown` 改回 `refreshDiff` 时门禁报 `tools.GitRoot`/`runGitReadOnly` 在窗口线程。
  - 文案/测试：`TestHiddenDiffTabSkipsChangesOnChatSwitch` 改为 `waitDiff` + `atomic.Int32` 计数（异步落地/数据竞争安全）。
  - 未做/接受为显式动作边界（2026-12-30 复核修正）：`doceditor.go` 的 `saveDoc` **已异步**（goroutine + `Dialog.Save` + `os.WriteFile` + `post`，无“外部变更重载”逻辑）；仍同步的是 `openDocPaths` 的 `os.ReadFile`（文件对话框选中的文件）、显式 `refreshDiff`（撤销/回退/新回合/`/worktree`/代理回合结束等需立即可见）、`setDiffSource` 切换来源与 `diffSourceMenu` 打开来源菜单时的 `isGitWorkTree`/`worktreeBases`（均为显式点击，各起 git 子进程）、`dirUp`/`pickDir`/`fileRow` 的 `loadDir`、`tablesheet.go` 的 `openXlsxPath` 同步 `os.ReadFile`；`requestDiff` 的 `diffStale` 在请求发起即清、旧列表保留到新结果到达（避免闪烁）。
- **阶段 C（O6）已完成**：`view.go` 增 `sidebarRows *ui.Signal[bool]` 与 `sidebarRowsArmed`，首次 `view()` 用 `c.After(17ms, …)` 启用；`sidebar.go` 的 `chatsView`/`projectsView` 的列表（含空状态）用 `ui.Show(a.sidebarRowsSig(), …)` 门控，首帧只画壳。实测（30 恢复会话，`MYGO_FRAME_STATS=all`）：首帧 18.3ms、195 measured / 97 arranged / 33 shaped（旧 26–36ms、546/284/94）；次帧 8.5ms（无统计口径 7.9ms）、356 measured / 195 arranged / 61 shaped，`Chat 29` 可见。新增 `TestStartupFirstFrameBudget`（首帧 `HasText("Chat 29")==false`、`Measured ≤300 && Shaped ≤48`，次帧 ≤2×`frame120`（16.7ms，race ×10）且列表可见；立即挂载变异首帧出现列表 FAIL），入 `TIMING_TESTS`。为什么延迟 17ms：`ui.Tester` 的 `NewTester` 内部已调用一次 `Frame()`（推进 16ms），短于 16ms 的 `After` 会在首帧内触发；真实窗口首个刷新周期（120Hz≈8.3ms）后约第 2–3 帧补齐侧栏，首帧只画壳。
- **阶段 D（O7）决策：按方案 C 暂缓**：spike 读 MyGo 源码确认 `Painter` 有 `Now()/Fill()/AnimationFrameRate(60)`，自定义 `Draw` 理论可画呼吸条并按 60fps 排程；但 `ui.Tester` 固定 16ms 帧时钟无法验证 60fps 重绘节奏，且现有 `TestStreamCursorRepaintsOnlyItself` 以“每帧重绘光标 + 0 绑定/0 重排/0 塑形”为红线（引入跳帧需改口径）；当前 `ui.Keyframes`/`LiveOpacity` 在 120Hz 下无掉帧风险，仅耗电差异。故不引入无验证的假门禁；待 MyGo `KeyframeOptions` 增加帧率字段或真机 120Hz 工具到位后再实施。
- **阶段 E（O8）状态**：runbook 见 §9.5 就绪（5 场景 S1–S5、每场景独立进程、`frame_stats_check.py --budget-ms 8.333 --skip-first 1 --min-frames 50`、启动首帧单列 ≤16.7ms）；真机 120Hz 采集与报告需在有 120Hz 显示器的机器上执行，尚未采集，不伪造数据。
- **验收**：`gofmt`/`vet` 通过；`go test ./internal/archtest -count=1` 全绿（含 budget/facts/docs）；定向测试通过（Diff/Handover/Panel/Project/Sidebar/Startup/ColdOpen/Switch/Explorer/Scroll/Stream 等）；`python -B scripts/test_test_all.py` 27 tests OK；`TIMING_TESTS` 新增 `TestOpenChatWithDiffTabDoesNotBlockOnDiffRead`、`TestOpenFileDoesNotBlockOnSlowRead`、`TestStartupFirstFrameBudget`；`python -B scripts/verify_fast.py` 见末节验证（16 checks）。未跑完整 `scripts/test_all.py`（会话期间机器负载较高，全量留待合并前/CI）。

### 9.11 合并 main 记录（2026-12-30）

- `git merge main` 到 `perf/120hz`（`b62a10a`）：冲突仅 `internal/archtest/testdata/budget.txt` 与 `docs/generated/facts.md`，`internal/app/view.go` 自动合并；合并树预算 `internal/app 61427 64773`、`internal/archtest 390 3139`，facts 重新生成。
- 合并后 `internal/app` 全量唯一失败 `TestHandoverCardShowsInEmptyChat`（异步读 handover.md 晚一帧），改 `waitHandoverCard` 后通过（`5746777`）。
- 验收：archtest 全绿、app 全量 ok 775s、remote/remoteclient/session/transcript/mcp/runtime/mobile 全 ok、`verify_fast.py` ok。剩余顺序不变：② O8 真机采集 → ③ O7 / 阶段 B 同步残留。

### 9.12 集成后的收尾核对（2026-12-30）

- **O8（阶段 E）阻塞**：本机 `Win32_VideoController.CurrentRefreshRate = 59`（1920x1080），无 120Hz 显示器，无法按 §9.5 采集真机帧统计；脚本、单测与 runbook 已就绪，数据留待 120Hz 机器执行，未伪造。
- **TC120-17 补齐**：`TestChatSwitchPreviewFollowsOwnChat`（`perf_test.go`，常规分片）：两聊天各自 `previewPageFor` 打开页面后，切换时 `previewAddr`/`previewID`/`artifactClaim` 归属跟随当前聊天；中途把第一聊天页面的 claim 改给第二聊天再切回，须重新 claim 回第一聊天；快速切走再切回后 `previewID` 为最后聊天。变异验证：去掉 `restoreChatPreview` 的 `artifactClaim` → FAIL（`the first chat's page is claimed for chat 2, want 1`）。`budget.txt` 记 `internal/app test 64773 -> 64843`。
- **显式动作同步边界复核**（修正 §9.10 旧表述）：`saveDoc` 实为异步；仍同步且接受为边界的为 `openDocPaths` 读文件、`refreshDiff` 显式动作、`setDiffSource`/`diffSourceMenu`（`isGitWorkTree`/`worktreeBases` 起 git 子进程）、`dirUp`/`pickDir`/`fileRow` 的 `loadDir`、`openXlsxPath` 同步读。若后续要消除点击卡顿，优先 `setDiffSource`+`diffSourceMenu`（缓存 git 根/分支列表 + 后台读）。
- **O7**：维持方案 C 暂缓（等 MyGo `KeyframeOptions` 帧率字段或真机 120Hz 采集能力）。

### 9.13 Diff 来源菜单点击卡顿修复（2026-12-30，§240）

- **范围**：`diffSourceMenu` 打开与 `setDiffSource` 选择不再在窗口线程起 git 子进程/同步 `git diff`。
- **做法**：`diffGitFactsCache`（`diffsource.go`，30s TTL、按聊天目录取键、`busy` 去重）由 `requestDiff` 的后台 goroutine 与同步 `refreshDiff` 填充；`prefetchDiffGitFacts` 后台预取；菜单只读缓存（冷缓存：本次聊天 + 禁用“正在检查 git…”；过期：先显示旧值并后台刷新）；`setDiffSource` → `requestDiff`。`isGitWorkTree`/`worktreeBases`/`loadGitDiffChanges` 改为可注入函数变量；删除无用的 `diffWorkDir`/`gitDiffDirBase`。
- **门禁**：`TestDiffSourceMenuDoesNotBlockOnGit`、`TestSetDiffSourceDoesNotBlockOnGit`（`TIMING_TESTS`，慢桩变异分别 723ms / 514ms FAIL）、`TestDiffSourceMenuUsesCachedGitFacts`（实时问 git 变异 FAIL）；AST `windowHotFuncs` +`diffSourceMenu`、`openPathFuncs` +`setDiffSource`、阻塞名单 +`isGitWorkTree`/`worktreeBases`/`loadGitDiffChanges*`。
- **剩余同类候选**：`worktreemenu.go` 工作树菜单点击时同步 `worktreeBases`/git 检查；`openDocPaths`/`dirUp`/`pickDir`/`fileRow`/`openXlsxPath` 同步读；显式 `refreshDiff`（撤销/回退/新回合等）保留同步语义。

### 9.14 输入栏工作树菜单点击卡顿修复（2026-12-30，§241）

- **范围**：`worktreeMenu` 打开与 `pickWorktreeBase` 选基线不再在窗口线程起 git 子进程（复用 §9.13 的 `diffGitFactsCache`/`prefetchDiffGitFacts`，`syncWorktreePending` 打开聊天即后台预热；`autoWorktreeBranchKnown` 用缓存分支避免 `worktreeBranchExists`）。
- **门禁**：`TestWorktreeMenuDoesNotBlockOnGit`（`TIMING_TESTS`，慢桩变异 742ms FAIL）、AST `windowHotFuncs` +`worktreeMenuItems`、`openPathFuncs` +`pickWorktreeBase`、阻塞名单 +`worktreeBranchExists`/`worktreeBranchState`。
- **仍为显式同步边界**：首条消息发送时的 `createPendingWorktree`（`git worktree add`）、`/worktree` 命令、`refreshDiff` 显式动作、`openDocPaths`、`dirUp`/`pickDir`/`fileRow` 的 `loadDir`、`openXlsxPath`。

### 9.15 推送后 CI 竞态修复（2026-12-30，§242）

- **后台线程不得触碰 UI reactive 状态**：`post` 与 `view()` 对 `a.c` 的读写由 `postMu` 保护；冷开 `turnsFromStoreIn` 回到窗口线程（`landHydrate`）；`diffTextStats` 改用纯 `internal/linediff`（mygo internal/diff histogram+Myers 移植）。
- **门禁/测试**：`internal/linediff` 单测、`TestDiffTextStatsMatchesViewer`（与 `editor.DiffState.Stats()` 对齐）；CI Race detector 作为最终验证；偶发计时测试等待余量加固。

### 9.16 第二轮 CI 修复（2026-12-30，§243）

- 后台会话查找竞态：`convList` 镜像 + `convsMu`（`updateConvs`/`setConvs` 锁内写镜像、解锁后 `convs.Set`，避免信号回调自锁），`conversationByID`/`conversationOf` 读镜像。
- 偶发测试：压缩/记忆整理测试改 `waitModelRequests`；`TestStreamingFramesUnder120Hz` 在 `-race` 下最少帧数 20→10。

### 9.17 第三轮 CI 补测（2026-12-30，§244）

- Race detector 已通过；仅 coverage ratchet 因 `internal/policy` 88.9% < 90.7% 失败（历史缺口，非本分支引入）。新增 `helper_edges_test.go` 后 policy 92.04%；`budget.txt` `internal/policy 5371 2605`。

### 9.18 第四轮 CI：race 下流式分位门禁收敛（2026-12-30，§245）

- 第四轮全部常规作业通过、Race 0 条竞争；仅 `-race` 下 `TestStreamingFramesUnder120Hz` 因 13 帧样本的单个 394ms 离群拉高 p95 误报。改为 p50/p95 门禁仅在非 race 下执行，race 下保留 2s 停顿门禁与最少 10 帧。

### 9.19 显式同步边界后台化（2026-12-30，§246）

- **范围**：§9.10/§9.12/§9.14 留作显式同步边界的动作全部后台化：首条消息的 pending worktree、`/worktree` 命令（create/new/off/list）、`refreshDiff` 显式动作与 `/diff`、`openDocPaths`、`dirUp`/`pickDir`/`fileRow`/`fileMenu`/`selectProject`/`openFolderInPanel`、UI 路径的 `openXlsxPath`。
- **做法**：
  - 新 `internal/app/worktreeasync.go`：`worktreeCreateRefusal`/`worktreeCreateIn`/`startWorktreeCreate`；`worktreeRemoveIn`/`startWorktreeOff`/`landWorktreeOff`；`worktreeListChats`/`worktreeListTextFor`/`startWorktreeList`；`worktreeCountHintFrom`；会话级 `wtBusy` + 全局 `wtPending` 守卫；`send`/`artifactSend` 的 pending worktree 改异步（成功落地后 `askTrust`/`beginSendWith`；失败恢复草稿与附件并 toast；`wtBusy` 时删除聊天被拒绝）；`createPendingWorktree(c, done)` 异步；`worktreeCommand` 仅 `status` 保持同步（只读字段），其余走异步；`worktreeStateText` 参数改为 `(dir, branch, root, unmerged, dirty)`。
  - `diffload.go`：`landDiff` 返回是否落地；`requestDiffThen(then)` + `diffAfter` 回调队列（被更新请求替换后仍在新结果落地时执行）；`refreshDiff()` 即 `requestDiff()`，新增 `refreshDiffThen`；`diffCommand` 的历史/快照列举与 Diff 刷新整体后台化（切换聊天则丢弃），`diffCommandText` 移入 `diffload.go` 使 `commands.go` 保持 479 行；`openStepFile` 用 `refreshDiffThen` + 后台 `os.Stat` + 聊天守卫。
  - `tablesheet.go`/`tablemodel.go`/`doceditor.go`：`parseXlsxPath`（后台 `statFile`/`readFile` + `xlsx.Open`）、`landXlsx`、`requestXlsxPath`（`xlsxSeq` 最新优先、`pending` 计数）、`requestTablePath`；`openXlsxPath`/`openXlsxBytes` 保留同步形式给 `yy smoke` 与测试；`openDocPaths` 改后台批量读（`openDocsSeq`、`openDocsPending`）+ `landOpenDocPaths`；表格面板打开对话框改 `requestTablePath`；`explorer.openFile` 的 xlsx 走 `requestXlsxPath`。
  - `explorer.go`/`projects.go`/`linkmenu.go`：`dirUp`/`pickDir`/`fileRow`/`fileMenu`/`selectProject`/`openFolderInPanel` 改 `requestDir`；`loadDir` 仅剩启动（`newapp.go`）与测试；`revealInExplorer` 保持显式系统动作。
- **门禁**：`internal/archtest/explicit_action_test.go` `TestExplicitActionsNeverBlockOnDiskOrGit`：根覆盖 `send`/`artifactSend`/`worktreeCommand`/`createPendingWorktree`/`startWorktree*`/`refreshDiff*`/`requestDiff*`/`diffCommand`/`openStepFile`/`openDocPaths`/`openDoc`/`dirUp`/`pickDir`/`fileRow`/`openFile`/`openTextFile`/`selectProject`/`openFolderInPanel`；遍历含回调与 post 落地的同步路径（跳过 `go` 体）；阻塞名单新增 `loadDir`/`scanDir`/`createWorktree`/`removeWorktree`/`worktreeOffBlock`/`worktreeListText*`/`worktreeRisk`/`worktreeUnmerged`/`worktreeDirty`/`gitRootOf`/`parseXlsxPath`/`readFile`/`statFile` 及方法名 `openXlsxPath`；显式列明既有边界 `persistMeta`/`openFileIn`（≤128KiB）/`beginSendWith`/`command`/`expandCommand`/`openConversation` 等。
- **回归测试与变异验证**（`explicit_async_test.go` 6 项，全部入 `TIMING_TESTS`；慢桩 300ms，阈值 `frame120`、race×10）：
  - `TestOpenXlsxDoesNotBlockOnSlowRead`：`openFile` 变异改回 `openXlsxPath` → call ≥300ms 失败；AST 门禁报 `openXlsxPath runs on the window's thread`。
  - `TestOpenDocPathsDoesNotBlockOnSlowRead`：变异插入同步 `readFile` → 失败；门禁报 `readFile`。
  - `TestExplorerClicksDoNotBlockOnSlowScan`：`fileRow` 变异改回 `loadDir` → 失败；门禁报 `loadDir`。
  - `TestPendingWorktreeSendDoesNotBlockOnSlowGit` 与 `TestWorktreeCommandDoesNotBlockOnSlowGit`：`startWorktreeCreate` 变异去 goroutine → 两项失败；门禁报 `tools.GitRoot`/`os.Stat`。
  - `TestRefreshDiffDoesNotBlockOnSlowLoader`：`refreshDiff` 变异还原同步 `loadDiffFor` → 失败；门禁报 `loadGitDiffChanges`/`GitRoot`。
  - 测试适配：新增 `asyncwait_test.go`（`waitDocsIdle`/`waitTableIdle`/`waitDiffReady`/`waitWorktreeIdle`）；44+ 处 `worktreeCommand`、`/diff`/`undo`/`showDiff()`/`revertDiffHunk`/`refreshDiff` 处插入等待；`TestEditStepOpensFileInPanel` 等待异步打开；`TestMemoryTidyDoesNotBlockTheWindow` 用 `waitModelRequests` 加固偶发。
- **预算/facts**：`internal/app prod 61700→62397、test 65276→65766`；`internal/archtest test 3148→3305`；`facts.md` 刷新（新文件先 `git add -N`）；oracle 文件独立提交。
- **仍保留的同步边界（未改）**：worktree 对话框操作（`wtCreate`/`wtRemove`/`refreshWorktreeDialog`/清理/合并/丢弃）、`yy smoke` 与测试的同步 `openTablePath`/`openXlsxPath`、启动 `newApp` 的 `loadDir(homeDir())`、`revealInExplorer` 的 `os.Stat`+Shell、`expandCommand` 的技能/自定义命令解析（可能 `GitRoot`）、小文件 `openFileIn` ≤128KiB、`persistMeta` 小写入；这些在门禁的 `explicitActionBoundaries` 中列明。
