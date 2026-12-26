# yy /side 设计草案：旁支会话（复用 research 骨架 + 主线上下文裁剪）

日期：2026-12-20 ｜ yy `as_of 4131552` ｜ 状态：implemented（裁剪版 v1 已实现，见 §13 落地记录）
目标：在 yy 里加一个"顺带一问"的能力——**独立 transcript、不污染主线、主聊天可继续跑**，对标 Codex 的 `/side`（别名 `/btw`）。

---

## 0. 定位

| 能力 | 上下文 | 结果去向 | 用途 |
|---|---|---|---|
| `research` 工具 | 子代理独立会话 | 回给主线模型（进 transcript） | 只探查资料 |
| `/fork` | 复制当前聊天成新聊天 | 新聊天，不回来 | 换一条路走 |
| **`/side`（本设计）** | **主线简报 + 独立会话** | **只在侧栏，主线只多一行"开过侧栏"记录** | 问一句就走，不占主线窗口 |
| `/worktree` | 同上下文、不同工作目录 | 同一聊天 | 并行改代码 |

一句话：`/side` = "带一份主线简报、用完即弃的临时聊天"。

---

## 1. 目标 / 非目标

**目标**

1. `/side [问题]` 打开侧栏；侧栏独立 transcript，主聊天继续跑（主线 spinner 照常）。
2. 侧栏**自动带上主线简报**（目标/约束/最近几轮/涉及文件），不需要人复述。
3. 简报有硬预算（默认 6000 token），超了就砍"最近对话"而不是砍"目标"。
4. `/side off`（或 Esc）回到父聊天并清理侧栏；侧栏默认**不保存**。
5. 侧栏默认**只读**：不发审批弹窗，避免与主线正在跑的审批撞车。

**非目标（v1 明确不做）**

- 不做侧栏里再开侧栏（对应 Codex 的"不能套娃"）。
- 不做写操作与审批（留给 v2，见 §11）。
- 不做侧栏历史持久化与侧栏列表（Codex 在全屏工作区才保存；yy v1 只留审计记录）。
- 不改主线的 compaction 策略：简报是只读快照。

---

## 2. 交互与状态

| 命令 | 行为 |
|---|---|
| `/side` | 无参数：已有侧栏则打开它，否则新建空的 |
| `/side <问题>` | 新建侧栏并立即提问 |
| `/side off` / `/side exit` | 关闭并清理（`removeConversation` 的清理路径复用） |
| `/side status` | 显示侧栏状态：轮数、简报 token、是否只读 |

状态机：

```
主聊天（busy 可运行）
   │ /side
   ▼
侧栏（sideActive，父=主聊天，只读）
   │ 提问 → 独立 turn → 独立 transcript
   │ /side off / Esc
   ▼
主聊天（保持原状，主线 transcript 只多一条 journal 事件）
```

UI 最小改动：聊天区顶部一条横幅 `侧栏 · 父聊天「<标题>」 · 只读`，右侧一个 × 等于 `/side off`；`a.active` 用侧栏自己的 id，视图复用现有 chat 视图（`conversations.go:91` 的 `openConversationNow` 只依赖 `*conversation`）。

---

## 3. 骨架复用：research 已经解决的部分

| 能力 | research 现成实现 | 侧栏怎么用 |
|---|---|---|
| 独立会话 + 独立 agent 实例 | `internal/app/research.go:110-141`（`newProviderAgent` + `ag.CreateSession`） | 同样构造，指令换成侧栏 prompt |
| 每轮工具调用共享主回合预算 | `research.go:124-128`（`a.limitsMiddleware()`） | v1 复用，预算独立计数 |
| 只读白名单 + 失败即拒 | `research.go:64-68`（`researchTools`）、`research.go:284-317`（`researchGate`，无对话框时 ask 一律拒） | v1 直接用同一套 gate |
| 结果上限 | `research.go:38-40`（8000 字符）、`truncateReport` `research.go:269-276` | 侧栏不截断回答（人在看），截断的是**简报**，不是输出 |
| 审计留痕 | `research.go:219-267`（`sessions/<id>/research/*.json`） | 同构：`sessions/<id>/side/*.json` |
| 超时 | `research.go:46`（2 分钟） | 侧栏默认 5 分钟，可配 |

**不复用**的部分：research 的"结果回给主线"与"禁止多轮对话"——侧栏要多轮、且不回流。

---

## 4. 主线上下文裁剪（本设计的核心）

### 4.1 原则

1. **不复制原始 transcript**：把主线最近消息整段塞进侧栏，等于双倍 token、且会把工具结果垃圾带过去。
2. **硬锚点优先**：目标与约束是压缩时最不能丢的部分（与 `internal/compact/compact.go:36` 的六段摘要同源），预算再紧也不砍。
3. **一次性注入**：简报只作为侧栏首条 user 消息注入一次（进侧栏自己的 transcript），后续轮次不再重发。
4. **只读快照**：读 `store.ItemsCopy()`（`internal/transcript/store.go:180-185`），不触发主线 compaction，不改主线任何状态。

### 4.2 输入与产物

```go
// internal/compact/seed.go（新增）
type SeedConfig struct {
    BudgetTokens int // 默认 6000，允许 2000–16000
    RecentTurns  int // 默认 6
    MaxFiles     int // 默认 20
    MaxQuoteRune int // 默认 600（首条用户消息截断）
}

type SeedStats struct {
    Tokens, Turns, Files, DroppedTurns int
    HadSummary                        bool // 简报是否踩在 [Summary] 上
}

func Seed(items []*message.Message, cfg SeedConfig) (string, SeedStats)
```

估算沿用 `transcript.EstimateTokens`（CJK≈1 token/字，其他约 4 字符/token，见 `compact.go:284-291` 的 tokenCounter）。

### 4.3 算法（五步）

| 步 | 动作 | 数据来源 |
|---|---|---|
| S1 | 取最新 `[Summary]` 消息正文作为"目标/约束/进度"底稿；没有则取父会话第一条 user 文本前 `MaxQuoteRune` | `compact.go:208-211` 的 `[Summary]` 前缀 |
| S2 | 取最近 `RecentTurns` 轮：只留 user/assistant **纯文本**；工具结果整条丢弃，工具调用折叠成一行（`read_file internal/app/x.go`、`bash go test …` 取前 80 字符） | `message.FunctionCallContent` 的 Name/Arguments |
| S3 | 从 S2 的工具调用参数里抽路径（`read_file`/`write_file`/`edit_file`/`rg` 的 `path`/`pattern`），去重、按出现次数排序，最多 `MaxFiles` 条 | 参数 JSON 浅解析 |
| S4 | 渲染四个固定小节：`## 主线目标` / `## 已达成与未决` / `## 最近对话` / `## 涉及文件` | —— |
| S5 | 按预算配额裁剪（见 4.4），超限按"最近对话→涉及文件"的顺序丢整轮/整条 | —— |

### 4.4 预算配额与降级

| 小节 | 默认配额 | 超限时 |
|---|---|---|
| 主线目标 | 1500 token | **永不裁**（硬锚点；本身超限则按 rune 硬截并标注） |
| 已达成与未决 | 1500 token | 保留前若干条 |
| 最近对话 | 2500 token | 从最旧的整轮开始丢，丢到够为止（`DroppedTurns` 计数） |
| 涉及文件 | 500 token | 从尾部截断 |

降级顺序：

1. 没有 `[Summary]` 且历史超预算 → 只保留首条 user 消息 + 最近 4 轮，其余丢。
2. 历史为空（新聊天刚开）→ 简报为空串，侧栏照常可用（等同于一个新聊天）。
3. 预算 < 2000 → 钳到 2000，避免简报退化成一句标题。

### 4.5 侧栏指令（system prompt 草案）

```
你是 yy 的侧栏助手，服务于一个正在进行的主聊天。下面是一份主线简报：
它可能不完整，遇到与判断相关的细节先用只读工具核实，不要凭简报猜。

规则：
- 侧栏是只读的：不能写文件、不能执行命令、不能改设置、不能问用户。
- 回答短、直给结论；需要引用时给 文件:行号。
- 侧栏的结论不会自动回主线：让人自己复制，或明确说"这句可以贴回主线"。
```

---

## 5. 权限与安全边界（v1 只读）

| 面 | v1 行为 | 依据 |
|---|---|---|
| 工具集 | `researchTools` 白名单交集（read_file/rg/calculate/now/fetch_url/web_search/memory_*） | `research.go:64-68` |
| 审批 | 不弹窗：`approval.Auto` + gate 失败即拒（fail closed） | `research.go:150-158,284-317` |
| 红线 | 仍走 `policy.Explain` 拒绝并记审计 | `research.go:293-299` |
| 路径 | 与父聊天同一 workspace 根（含 worktree） | `agent.go:770-779` |
| 网络 | 沿用 `fetch_url`/`web_search` 现有策略 | `runtime/tools.go` |

写操作留到 v2 的理由：主线在跑时再弹一个审批框，会出现"两个对话框抢焦点"和"审批归属不清"；只读先把体验跑通。

---

## 6. 预算、成本与生命周期

| 项 | 设计 | 复用点 |
|---|---|---|
| 工具调用预算 | 侧栏独立 `turnLimits`，默认同 `DefaultToolCallsPerTurn=30` | `internal/app/limits.go:16-19` |
| 循环守卫 | 沿用连续同参三次告警、第四次终止 | `limits.go:141-157` |
| 成本 | 侧栏单独计（写到侧栏 meta），不并入主线 `meta.json` 的 token 累计 | 主线 `transcript.Store` 只读 |
| 墙钟 | 默认 5 分钟，超时按"已做/未做"收尾 | `runtime/core.go` 的 `WallClock` 字段 |
| 关闭 | `/side off` 删除侧栏目录；异常退出时下次启动清理孤儿目录 | `removeConversation` 的清理路径（`conversations.go:387-406`） |

---

## 7. 数据布局与审计

```
%USERPROFILE%\.yy\sessions\<sid>\
├── transcript.json          # 主线（侧栏永不写）
├── meta.json                # 主线（侧栏永不写）
└── side\
    ├── side-0001\
    │   ├── transcript.json  # 侧栏自己的对话（关闭时删）
    │   └── meta.json
    └── side-0001.json       # 审计记录：简报统计、轮数、耗时、只读、模型
```

`side-*.json` 沿用 `researchRecord` 的字段风格（`research.go:224-235`）：`question / model / chat / status / steps / seed_tokens / seed_files / dropped_turns / elapsed_ms / at`。

主线只写一条 journal 事件（`session.AppendEvent`，`internal/session/journal.go:14-20`）：`type=side, text="opened (seed 4.2k tokens, 6 turns)"`。

---

## 8. 改动清单（估算，非实测）

| 文件 | 类型 | 估行数 | 内容 |
|---|---|---|---|
| `internal/compact/seed.go` | 新增 | ~180 | `Seed()` + 配额/降级算法 + `SeedStats` |
| `internal/compact/seed_test.go` | 新增 | ~200 | 预算、硬锚点、降级、空历史 |
| `internal/app/side.go` | 新增 | ~230 | `sideState`、`/side` 命令、开/关/清理、审计记录 |
| `internal/app/side_test.go` | 新增 | ~250 | 隔离、并发、清理、只读 gate |
| `internal/app/chat.go` | 改 | ~6 | `case "/side"` 分发（现有 switch 在 `chat.go:135-229`） |
| `internal/app/slash.go` | 改 | ~2 | 帮助表加一行（现有表在 `slash.go:22-36`） |
| `internal/app/send.go` | 改 | ~12 | 侧栏打开时把输入路由到侧栏（`send.go:13-47`） |
| `internal/app/view.go` | 改 | ~40 | 横幅 + 关闭按钮 |
| `internal/app/conversations.go` | 改 | ~10 | `sideOf`/`ephemeral` 字段；`refreshChats` 过滤侧栏 |
| `docs/security.md` | 改 | ~15 | 补"侧栏只读"边界声明 |

---

## 9. 测试计划

| 用例 | 断言 | 参照 |
|---|---|---|
| 简报预算 | 30 轮历史 + 6000 token 预算 → `Tokens ≤ 6000` 且 `## 主线目标` 完整 | `compact/tiers_test.go` 风格 |
| 硬锚点 | 目标节本身超限 → 仍保留且标注截断 | 新增 |
| 降级 | 无 `[Summary]`、历史 50 轮 → `Turns ≤ 4`，`DroppedTurns > 0` | 新增 |
| 空历史 | 新聊天开侧栏 → 简报空串，不 panic | 新增 |
| 隔离 | 侧栏跑完 3 轮 → 主线 `transcript.json` 字节数不变 | `transcript/store_test.go` 风格 |
| 并发 | 主线 busy 时开侧栏提问 → 主线不被打断，`running` 信号仍为真 | `worktree_test.go` 的并行聊天写法 |
| 清理 | `/side off` → `sessions/<sid>/side/` 下目录消失、`side-*.json` 保留 | 同 worktree 清理 |
| 只读 gate | 侧栏调 `write_file` → 返回 `Error: … may not call write_file` | `research_test.go` |

回归：`go test ./internal/app ./internal/compact ./internal/archtest -run 'Side|Seed|TestDocs'`。

---

## 10. 风险与未验证项

| # | 项 | 说明 |
|---|---|---|
| R1 | 侧栏是"不在 `a.convs` 里的 conversation" | `openConversationNow` 只依赖 `*conversation`（`conversations.go:91-130`），但 `refreshChats`/`hydrate` 是否容忍它**未验证**，需要先写一个最小用例 |
| R2 | `a.busy` 是"当前聊天"的镜像 | `send.go:34` 读 `a.busy`，切聊天时写回 `a.cur.busy`（`conversations.go:100-101`）；侧栏并发时会不会误判主线空闲**未验证** |
| R3 | `a.model` 的 session 表按 conv id 索引 | `agent.go:877` `a.model.session(ctx, ag, conv)`；侧栏用独立 id（`newSessionID`，`conversations.go:57-59`）理论不冲突，需实测 |
| R4 | 简报里的路径可能来自 worktree | 父聊天在 worktree 时，简报里的相对路径以 worktree 为根；侧栏 workspace 必须与父一致（`agent.go:770-779` 已按 worktree 取根） |
| R5 | 双倍模型费用 | 主线跑 + 侧栏问 = 两次并发计费；v1 只能在 UI 上显式提示，不做合并 |
| R6 | 侧栏关闭时机 | 主线结束不等于侧栏该关；v1 只在 `/side off`、删聊天、进程退出时清 |

---

## 11. 分阶段

| 阶段 | 范围 | 完成判据 |
|---|---|---|
| S1 | `compact.Seed` + 单测；`/side` 打开只读空侧栏（不含简报） | `go test ./internal/compact` 全绿；侧栏能多轮问答 |
| S2 | 接入简报（§4）、横幅、`/side off` 清理 | 简报 token ≤ 预算；关闭后目录与主线 transcript 均符合 §7 |
| S3 | 审计记录、并发回归、孤儿目录清理 | 并发用例通过；进程异常退出后无残留侧栏目录 |
| v2（另评） | 允许写操作 + 审批排队（侧栏审批串行到主线程） | 需先解决 R2 |

---

## 12. 下一步

1. 先做 S1 的 `compact.Seed` 与单测（纯函数、无 UI 依赖，风险最低）。
2. 先用最小用例验证 R1/R2（不在 `a.convs` 的会话能否正常 `openConversation` + `send`），再动 `side.go`。
3. 接 S2：简报 + 横幅 + `/side off`，跑一遍交互回归。
4. 补 S3 的审计与孤儿清理，写进 `docs/security.md` 的只读边界。
5. v2 再议写权限：先把"侧栏审批排队"的方案单独出文档。

---

## 13. 落地记录（2026-12-20，裁剪版 v1）

按评审后的「admit trimmed」范围落地，未做 v2（写权限与审批排队）与 §1 非目标：

| 块 | 落地内容 | 位置 |
|---|---|---|
| 简报 | `compact.Seed(items, SeedConfig)`：四段（主线目标/已达成与未决/最近对话/涉及文件），默认 6000 token、钳 2000–16000；最新 `[Summary]` 为底稿（Goal+Constraints 进目标，Progress/Open/Next/Files 进已达成与未决），无摘要时取第一条真实 user 文本（去 `<context>` 块、跳过 `[harness]`）；工具结果整条丢弃、工具调用折一行、路径按出现次数进文件表；四段配额 25/25/8.3/41.7%，目标永不裁（超配额硬截并标 `TruncatedGoal`），最近对话从最旧整轮丢、单轮超限时缩短最新一轮，文件表从尾部截断；空历史返回空串 | `internal/compact/seed.go`、`seedparse.go`、`seed_test.go` |
| 会话模型 | 侧栏是注册在 `a.convs` 里的 `side` 会话（`sideParent` 指向主聊天），**不是** §R1 说的"不在 `a.convs` 的会话"：`conversationOf`/`conversationByID`/取消/压缩回调都只扫 `a.convs`，放进去就不必改这些路径；`refreshChats`/`chatsIn`/`latestChat`/`/resume`/`headless -c`/远程 `Sessions`/删聊天回退都跳过 `side`；`/fork` 与 `/worktree` 拒绝侧栏 | `internal/app/side.go`、`conversations.go`、`sessions.go`、`projects.go`、`remotehost.go`、`headless.go`、`worktree.go`、`worktreestate.go` |
| 存储 | 侧栏用普通扁平会话目录 `sessions/<side sid>/`（**未采用** §7 的嵌套 `sessions/<sid>/side/`：`session.Delete/Fork`、快照、`replyactions` 文件名都假设 sid 不含分隔符）；`meta.side=true`（签名覆盖），`restoreSessions` 遇到即删除目录、不恢复；`/side off` 删目录并解除 session/锁；删除主聊天连带删除其侧栏。审计只留主线一条 `type=side` journal 事件（`opened (seed N tokens, M turns, K files)`），未写 `side-*.json` | `internal/transcript/store.go`、`meta.go`、`internal/app/sessions.go`、`side.go` |
| 只读代理 | `model.prepareSide` 独立 agent（`yy-side`）：`researchToolPool()` + `approval.Auto` + `readOnlyGate(a, "the read-only side chat")`（由 `researchGate` 泛化，原报错文案不变）；独立 `turnLimits`（30 次/回合，环形循环守卫）、`sideWallClock = 5min`、关闭压缩与回合快照；提示词 `sideInstructions` 附 `Working folder`；主聊天 busy 时照常可问（后台运行） | `internal/app/agent.go`、`research.go`、`side.go` |
| 交互 | `/side`（开/已有则打开）、`/side <问题>`（打开并提问）、`/side off|exit|close`；已带简报作为首条 `[harness]` user 消息写入侧栏 transcript（`shownPrompt` 跳过，不显示成气泡）；聊天区顶部横幅 `侧栏 · 只读 · 主聊天「标题」` + × 关闭；`/side` 帮助行 | `internal/app/chat.go`、`slash.go`、`view_header.go`、`side.go` |
| 安全声明 | `docs/security.md` 新增「侧栏对话只读」承诺与 `<!-- commitment:side-readonly -->` 锚点；`TestSecurityCommitments` 检查只读池、gate 拒绝 `write_file`、`fillMeta` 写 `Side`、提示词声明只读 | `docs/security.md`、`internal/app/securitycommitments_test.go` |

与草案的差异 / 修正：
- R1 已核实：`conversationOf`/`conversationByID` 只遍历 `a.convs`（`conversations.go:196-211`），原方案"不在 `a.convs` 的会话"会丢 `sessionID`/项目根/压缩回调，改为 `a.convs` 内 `side` 标记会话后，R2/R3 一并消除（`send.go` 无需改动：`firstPrompt` 因 store 非空自然不加 `<context>` 块）。
- `/side status`、Esc 关闭、`side-*.json` 审计文件 v1 未做；`/side exit|close` 只是 `off` 的廉价别名。
- UI 入口只有聊天区顶部横幅（进入侧栏后可见）；聊天列表/设置页不显示侧栏入口。

测试：`internal/compact/seed_test.go`（空历史、预算与硬锚点、目标超限截断、无摘要回退、工具结果丢弃与文件表、单轮超限缩短最新轮）；`internal/app/side_test.go`（简报注入/工具面/主线零改动/banner/关闭清理、只读 gate、主线 busy 时并发提问、重启清理、规则守卫）；`TestSecurityCommitments/side-readonly`。
