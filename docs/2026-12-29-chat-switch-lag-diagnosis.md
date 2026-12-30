# yy 切换聊天卡顿诊断：MyGo 还是应用层？（2026-12-29）

> 对象：`C:\Users\Administrator\Desktop\yy` · HEAD `add1e40` 干净克隆（`core.autocrlf=false` 对比用）+ 当前工作树（含并行会话未提交的 `sessions.go`/`perf_test.go` 修复）。时点：2026-12-29 22:05–22:25，Windows 10 x64（8 核）。
> 证据等级：**实测**＝本机 `go test`/overlay 探针原始输出（含耗时）；**代码审读**＝file:line；**推算**＝由实测线性外推，已标注。
> 方法：不修改仓库；在 HEAD 干净克隆中用 `go test -overlay` 注入临时探针（`writeLongChat`/`writeSearchSession` 生成持久化会话），分别计时 `openConversationNow`（Go 侧）与 `ui.Tester.Frame`（MyGo 布局+绘制），再用当前工作树同一探针 A/B 对照。相关：`docs/2026-12-24-handover-log.md` §219（长聊切换优化）、`docs/2026-12-29-test-gate-effectiveness-audit.md`。

## §0 一屏结论

**不是 MyGo 的渲染/布局性能问题（至少不是主因）。**

| 结论 | 实测证据 |
|---|---|
| 多轮会话本身不慢：渲染（MyGo）与重建（Go）都在毫秒级 | 120 轮长会话（1.26 MB transcript、240 个 UI 回合、含工具步骤+Markdown 表格/代码块）：HEAD 冷 `open` 60.8ms、冷首帧 22.2ms；热切换 `open` 2.0ms、`warmFrame` 6.0ms；`turnsFromStore` 重建 7.6ms |
| 真正慢的是“跨项目/全局↔项目切换”时的侧栏刷新：对每个项目会话读 `meta.json` 并验签 | 200 个项目会话：`chatsIn` 107.2ms、`refreshChats` 199.6ms；120 会话跨项目切换 `openConversationNow` **73.5ms/82.0ms**，而同一时刻 MyGo `tt.Frame()` 仅 **5.0ms/2.0ms** |
| 当前工作树里并行会话的修复（`convMeta` 缓存 meta）已验证有效 | 同一 120 会话跨项目探针：worktree `inOpen` 9.9ms / `outOpen` 5.8ms（HEAD 73.5/82.0ms，约 **8–14×** 改善）；frame 20.6/3.0ms（同量级） |
| MyGo 只是“执行 App 传入的闭包” | 侧栏每帧/每次 reactive 重算时调用的闭包 `visibleProjectChats` 里做磁盘 I/O；MyGo 侧 `ui.List` 虚拟化（`internal/app/view.go:747`）使 240 回合长会话帧成本仍 <25ms |

## §1 实测数据

### 1.1 现有性能测试（HEAD 干净克隆，`go test ./internal/app -run ... -v`）

| 测试 | 日志原文（实测） |
|---|---|
| `TestLongConversationFrameTime`（240 个 UI 回合） | `240-turn frame time: first 8.0027ms, next 0s` |
| `TestLongConversationSwitchIsFast`（24 轮 / 253KB） | `24-turn switch: first open 19.1131ms, first frame 14.1084ms; repeat open 999.4µs, repeat frame 3.9982ms` |
| `TestTurnsFromStoreIsFast`（24 轮） | `turnsFromStore: 10 rebuilds in 11.9987ms (1.19987ms each)` |

### 1.2 长会话分档探针（HEAD 干净克隆 + overlay，`writeLongChat` 真实形状）

| 输入轮数 / transcript | UI 回合数 | 冷 open | 冷首帧 | 热 open | 热帧 | 纯 turnsFromStore |
|---:|---:|---:|---:|---:|---:|---:|
| 10 / 100 KB | 20 | 21.9ms | 30.7ms | 1.0ms | 7.0ms | 1.2ms |
| 24 / 253 KB | 48 | 31.8ms | 17.0ms | 1.6ms | 5.3ms | 1.3ms |
| 60 / 632 KB | 120 | 40.5ms | 17.2ms | 2.0ms | 5.0ms | 4.5ms |
| 120 / 1.26 MB | 240 | 60.8ms | 22.2ms | 2.0ms | 6.0ms | 7.6ms |

> 原日志：`SCALE turns=120 uiTurns=240 coldOpen=60.8116ms coldFrame=22.2498ms nextFrame=0s warmOpen=1.9934ms warmFrame=6.0021ms rebuild=7.63178ms`（其余档位同趋势）。热切换复用 store 与 turns（`hydrate` 快路径，`internal/app/sessionlock.go:158-190`），不重新读盘。
> 推算：按线性外推 500 UI 回合约冷 open ≈120–250ms、热帧 ≈10–20ms；这只是推算，未用真实 10MB 会话验证。

### 1.3 侧栏项目会话与跨项目切换（根因）

| 场景（HEAD 干净克隆） | 实测 |
|---|---|
| 200 个会话全在一个展开的项目里：`a.chatsIn(p.id)`（best of 5） | **107.1806ms** |
| 同上：`a.refreshChats()`（best of 5） | **199.5563ms** |
| 同上：n=0 项目时 `chatsIn` | 0s |
| 120 个项目会话 + 120 轮长会话（240 UI 回合）；从全局小聊切到长聊再切回 | **inOpen=73.5311ms，inFrame=4.997ms；outOpen=82.008ms，outFrame=1.9961ms** |
| 同一探针在**当前工作树**（并行会话的 `convMeta` 缓存修复） | **inOpen=9.8521ms，inFrame=20.5995ms；outOpen=5.7964ms，outFrame=3.002ms** |

原日志：
```text
PROJECT n=200 chatsIn=107.1806ms frameForced=0s refreshChats=199.5563ms
SWITCH_MANY n=200 turns=240 bestOpen=6.0034ms bestForcedFrame=8.9982ms   (同项目内切，projID 不变)
CROSS_PROJECT n=120 longTurns=240 inOpen=73.5311ms inFrame=4.997ms outOpen=82.008ms outFrame=1.9961ms   (HEAD)
CROSS_PROJECT n=120 longTurns=240 inOpen=9.8521ms inFrame=20.5995ms outOpen=5.7964ms outFrame=3.002ms    (worktree)
```

## §2 机制审读（file:line）

| 位置 | 机制 | 影响 |
|---|---|---|
| `internal/app/sessions.go:162-179`（HEAD） | `lastActive(c)`：当 `c.store == nil`（除当前打开聊天外，所有会话默认如此）时执行 `transcript.SessionDir` + `session.Read(dir)` → `transcript.ReadMeta`（读 `meta.json` + HMAC 验签） | 每个未打开会话、每次调用一次磁盘读 + 验签（本机测得 ~0.5ms/会话） |
| `internal/app/sidebar.go:159,163` | 项目分组每次渲染/重算时调用 `len(a.visibleProjectChats(p.id))` 与 `ui.For(func() []*conversation { return a.visibleProjectChats(p.id) })`——每个展开的项目**两次** | 项目内 N 个会话 → 2N 次 `chatsIn` |
| `internal/app/sidebarfilter.go:52-54` | `visibleProjectChats` → `visibleChats(a.chatsIn(proj))` | 落入 `chatsIn` |
| `internal/app/projects.go:299-310` | `chatsIn`：过滤后调 `orderChats` | 排序前对每个会话调 `lastActive` |
| `internal/app/projects.go:257-276` | `orderChats`：`for _, c := range cs { at[c] = a.lastActive(c) }` | 串行 N 次 `meta.json` 读 + 验签 |
| `internal/app/projects.go:281-296` | `refreshChats` 末尾 `a.convs.Notify()` | 通知 MyGo reactive 侧栏重新求值上述闭包；跨项目切换（`internal/app/conversations.go:232-236`）或 turn 结束/发消息都会触发 |
| `internal/app/conversations.go:162-255` | `openConversationNow`：切换时 `hydrate(c)`（`:201`）、`restoreChatPreview`（`:217`）、`applyChatModelState`（`:223`）、跨项目时 `refreshChats()`（`:236`）、`followProject()`（`:255`，仅单层 `os.ReadDir`） | 跨项目切换的 73–82ms 主要来自 `refreshChats → convs.Notify → 侧栏闭包 → chatsIn → lastActive`（同一会话树内切仅 6ms open） |
| `internal/app/view.go:747` | 消息线程用 `ui.List(a.turns, ...)` 虚拟列表，仅物化可见行；长对话 240 UI 回合帧 2–22ms | MyGo 自己的布局成本不是主因 |
| `internal/app/sessions.go:167`（worktree） | 并行会话已改为 `a.convMeta(c)` 缓存（注释明确写“reading and verifying one meta.json per chat per refresh froze the window for hundreds of milliseconds with a few hundred chats”）；同探针验证 8–14× 改善 | 说明修复属 App 层（缓存元数据），无需改 MyGo |

## §3 回答“是否 MyGo 性能问题”

- **不是**。MyGo 在这些测量里只占 **2–22ms/帧**（冷/热），并且长会话用 `ui.List` 虚拟化；即使 240 个 UI 回合的带工具步骤+Markdown 会话，热帧仍 ~6ms。
- **主因是 yy 应用层**：`lastActive/orderChats/chatsIn` 在侧栏 reactive 重算时对每个未打开会话读 `meta.json` + 验签；项目会话越多、跨项目切换/刷新越频繁，越卡（200 会话时单次 `refreshChats` ~200ms；每次列表现脏会重复）。
- **多轮会话的关联**：冷打开大 transcript 需 `ensureStore` 解析 + `turnsFromStore`（120 轮 1.26MB 约 61ms 冷 open + 22ms 首帧），但仍远小于上述侧栏磁盘 I/O；若 transcript 达数 MB 或包含大量图片/产物，冷打开会更慢，需要单独 profile（见 §4 未验证）。
- **当前工作树已在修**：`sessions.go` 的 `convMeta` 缓存将 120 会话跨项目切换 open 从 73–82ms 降至 5.8–9.9ms；这是 App 层缓存，不是 MyGo 改动。

## §4 未验证事项

1. **真实窗口 GPU/合成器与 WebView 面板**：探针是无头 `ui.Tester` 的引擎布局+绘制，未测真实 D3D/字体加载、右侧预览 WebView 的 `restoreChatPreview` 重载、Diff 面板在展示时的 `refreshDiffIfShown` 大改动集合扫描；若用户卡顿发生在打开预览/Diff 面板时，需单独 profile。
2. **真实用户会话**：探针用 `writeLongChat` 合成（含 bash/read/write/edit、Markdown 表格/代码块）；未读取用户实际最大会话（可能是多 MB、截图附件、上千回合），线性外推仅为推算。
3. **真实机器**：8 核本机；磁盘为本地 SSD 假设；机械盘/杀软扫描下 `meta.json` 读会更慢（与“不是 MyGo”结论方向一致，但绝对值未测）。
4. **修复状态**：`convMeta` 改动当前是并行会话未提交工作树修改（`internal/app/sessions.go` diff），未提交/未跑 CI；且 38 项工作树改动仍在变动。
5. **MyGo 内部 pprof 归因**：CPU profile 采集包含测试夹具写盘（`runtime.cgocall` 70%），未做纯切换段的 CPU 火焰图；当前归因基于分段时间与代码审读。

## §5 下一步（回数字即可）

1. 接受/提交 worktree 的 `convMeta` 缓存修复（含新 perf 测试 `TestChatListOrderUsesCachedMeta`、`TestChatSwitchIsFastWithManyChats`），并在干净树复测 `CROSS_PROJECT` 与 `verify_fast`。
2. 补一个**反回归门禁**：render/switch 路径禁止未缓存 `session.Read/meta.json` 读（`archtest` AST 规则或 perf 预算：200 会话 `chatsIn < 10ms`、`refreshChats < 20ms`）。
3. 用真实 `yy.exe` 在用户机器上采火焰图（`pprof` 或 `audit_slow_nodes.py` 埋点）：分别记录“同项目切换 / 跨项目切换 / 打开 Diff 或预览面板 / 冷开 500+ 回合会话”四场景的 open 与 frame 时间。
4. 若真实会话冷开仍慢：对 `ensureStore`（`transcript.ReadItems` 快速解析）、`turnsFromStore`、`artifactSnapshot`/Diff 懒加载做单独 profile，再决定是否优化 transcript 解析缓存（当前 1.26MB 仅 61ms，不是首要）。
5. 核清多轮会话场景是否伴随“项目内很多历史聊天”（>100）：若是，`convMeta` 修复即解决；若只有单个多轮聊天且同项目内切换，需拿真实会话与 §4 的第 1 项一起再查。
