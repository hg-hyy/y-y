# yy 聊天搜索缺口：三层证据与 L1–L3 验收项

- 日期：2026-12-22
- yy 基线：`cace0ce`
- 复核日期：2026-12-23
- 复核 HEAD：`9b4a1e5`（基线后 32 个提交）
- 证据等级：**代码**（file:line）、**实测**（本次执行的 `rg` 与文件统计）、**推算**（线性外推，已标注）。
- 结论先行（基线，已部分过时）：**三层全缺**——UI 无搜索框、命令表无检索、`transcript` 无索引；且聊天记录在沙箱之外，连 agent 自己也搜不到。复核见 §9：L1 与 L2 已落地，§3 结构性缺口仍在。

## 0. 结论

1. 用户侧的"全局搜索"不存在：侧栏是纯列表，26 个内置命令里没有检索，也没有 `Ctrl+F` 式对话内查找。**（复核：已补齐——侧栏过滤、`/search` 与 `Ctrl+F` 均已实现；但 `Ctrl+F` 打开的是全局 `/search `，仍无当前会话内查找，见 §9。）**
2. 唯一近似物是 `/resume [name or id]`，但它只匹配 **sid 前缀**与**标题子串**，不触碰正文（`internal/app/sessions.go:218-228`）。**（复核：仍成立。）**
3. 聊天记录存于 `~/.yy/sessions/<sid>/transcript.json`，`rg` 工具走与 `read_file` 相同的沙箱边界（`internal/tools/search.go:2, 46`），因此**模型也无法检索历史对话**。**（复核：仍成立，`agent_tools.go` 仍无会话检索工具，`rg` 仍受 `guard().CheckRead` 工作区沙箱约束。）**
4. 容量实测：本机 42 个会话、合计 1.0 MB、全量扫描 79 ms——**现阶段不需要索引**，扫描式搜索足够。**（复核：本机 37 个 `transcript.json`、1.25 MB、Python 粗读 30 ms；口径不同但结论不变。）**

## 1. 三层缺口

| 层 | 基线现状 | 证据 | 复核（2026-12-23） |
|---|---|---|---|
| L0 侧栏 UI | 纯列表：项目分组 + 会话行，无输入框、无过滤 | `internal/app/sidebar.go:92`（`projectsView`）、`:113`（`chatsView`）、`:142-287`（分组与行渲染）；该文件对 `search`/`filter`/`query` 零命中（实测） | 已实现：`internal/app/sidebarfilter.go`（标题子串、大小写不敏感、无匹配提示、Esc 清空退焦点、过滤不读盘），测试 `sidebarfilter_test.go` |
| L0 命令 | 26 个内置命令，无 `/search`、`/find` | `internal/app/slash.go:19-48` | 已实现：`/search`（`internal/app/chatsearch.go`）；内置命令 26 → 29（`builtinSlashItems`，新增 `/search`、`/side`、`/plan`、`/grill-me` 等） |
| L0 数据 | `transcript` 包内对 `index`/`fts`/`tokenize` 零命中，每次整文件读写 | `internal/transcript/store.go:30`（`transcriptFile`）、`:80-110`（内存态与 `SavedLen`）；`rg` 实测无索引 | 仍成立：无索引，整文件读写 |
| L0 对话内查找 | 无 `Ctrl+F`；`navRail` 是按**轮次**跳转，不是搜索 | `internal/app/sidebar.go:324-444`（`navRail`/`navEntry`/`jumpTo`/`questionCount`）；`rg "Ctrl\+F"` 零命中 | 部分：`Ctrl+F` 已绑定（`prefs.go:175-177` 的 `openSearch`），但预填 `/search ` 到输入框（全局搜索），不是会话内 find；`navRail` 仍只按轮次跳转 |

`/resume` 的匹配逻辑（决定了它不能当搜索用）：

```go
// internal/app/sessions.go:218-228
low := strings.ToLower(arg)
if c.sid == arg || strings.HasPrefix(strings.ToLower(c.sid), low) ||
    strings.Contains(strings.ToLower(c.title.Peek()), low) {
```

只读标题，命中即 `break`（第一个匹配），没有正文、没有片段、没有多结果。

## 2. 四处"看起来像但不是"的搜索

| 功能 | 实际搜什么 | 证据 |
|---|---|---|
| 设置页搜索框 | 设置项 | `internal/app/settingsindex.go:252-253` |
| `memory_search`（工具） | 长期记忆笔记 | `internal/app/tools_settings.go:93` |
| `worklog_search`（工具） | 任务工作日志 | `internal/app/tools_settings.go:97` |
| `/export` | 导出单聊 Markdown，导出后可外部 grep | `internal/app/slash.go:33` |

这四条容易被误当成"已有聊天搜索"，实际都不碰 `transcript` 正文。

## 3. 结构性缺口：agent 也搜不到

- 存储位置：`~/.yy/sessions/<sid>/transcript.json`，不在工作区内。
- 工具边界：`rg` 的路径「checked against the same sandbox boundary as read_file」（`internal/tools/search.go:2, 46`）。
- 后果：用户问"上次我们定的方案是什么"，模型只能靠 `memory_search` 命中被显式记住的笔记；正文里的历史结论它看不到，除非用户手动把文件复制进工作区。

这条比 UI 缺搜索更值得注意：它同时限制了"回忆"与"审计"两种用法。

**复核（2026-12-23）：仍成立。** `internal/app/agent_tools.go` 的工具清单没有会话检索工具；`rg` 的路径仍按 `guard().CheckRead` 的工作区沙箱检查。§8 第 4 项未做。

## 4. 容量基线（实测）

| 项 | 值 |
|---|---|
| 会话数 | 42 个 `transcript.json` |
| 总体积 | 1.0 MB，平均 25 KB |
| 全量 `rg` 扫描 | 79 ms |
| 文件结构 | `{"items":[{"Contents":[{"Text": "..."}]}]}`，正文可直接检索 |

结论：**先做扫描，不要建索引**。索引的成本不在查询，在失效与重建；1 MB / 79 ms 的规模下纯亏。

**复核（2026-12-23）：** 本机当前 37 个 `transcript.json`、合计 1.25 MB，Python 粗读约 30 ms（与基线 79 ms 口径不同，量级一致）。`TestChatSearchIsFast`（42 个会话、约 1 MB、3 次取最小、< 200 ms）仍在，但全量并行负载下偶发 221 ms 超时，单跑通过。

## 5. L1–L3 验收项

每条都能落成测试或一条命令，判定标准写死。

### L1 侧栏过滤框（最小，不碰磁盘）

落点：`chatsView`（`internal/app/sidebar.go:113`）上方加输入，过滤 `a.convs` 内存列表。

**复核（2026-12-23）：验收 1–5 全部满足**（`internal/app/sidebarfilter.go`、`sidebarfilter_test.go`）。

验收：

1. 输入 `wor` 后只剩标题含 `wor` 的会话；清空输入恢复全部；
2. 大小写不敏感；中文子串（如 `图标`）能命中；
3. 过滤**不触发磁盘读写**（可断言：过滤前后 `transcript.json` 的 mtime 不变，或计数无新增 `os.Open`）;
4. `Esc` 清空并退出输入焦点，列表恢复；
5. 没有任何会话匹配时显示"无匹配"，而不是空白区域。

### L2 `/search <关键词>`（扫 transcript）

落点：新增 `internal/app/chatsearch.go`（命名随仓库习惯）+ `slash.go` 增加条目。

**复核（2026-12-23）：验收 2、3、4、5、7 满足；验收 1 弱满足（同会话连续、行格式「标题 · 第 N 轮 · 片段」，无分组头/分隔）；验收 6 不稳定（并行负载偶发 221 ms）。**

验收：

1. 结果按会话分组，每行给「会话标题 · 第 N 轮 · 命中片段（前后各若干字符）」；
2. **排除 side 对话**（`/side` 是临时只读会话，见 `internal/app/side.go`），且 `--all` 可显式包含；
3. 坏 `transcript.json` 跳过并在结果末尾提示"跳过 N 个无法读取的会话"，不中断整体搜索（对应 `store.go:159-178` 的 `recoverCorrupt` 路径）；
4. 空关键词报用法；无命中给明确文案，不返回空列表；
5. 回车跳到该轮（复用 `jumpTo`，`sidebar.go:430`）；
6. 性能：本机 42 个会话全量搜索 < 200 ms（基线实测 79 ms，留 2.5 倍余量）；
7. 搜索范围默认**不含** tool 调用结果的大段输出（避免命中噪音），可用 `--tools` 打开。

### L3 索引（现在不做，只定义触发条件与降级）

**复核（2026-12-23）：未做，符合原结论。**

验收（将来落地时）：

1. 触发条件二选一：会话数超过上限，或 `transcript.json` 总字节超过上限；阈值写进配置而不是硬编码；
2. 索引缺失、损坏、版本不符时**自动回退到 L2 扫描**，并提示"索引不可用，已改为扫描"；
3. 增量更新依据 `mtime` 或内容哈希，删除会话时清理对应索引；
4. 索引文件与 `transcript.json` 不一致时以 `transcript.json` 为准。

## 6. 不该现在做的

| 事项 | 理由 |
|---|---|
| 倒排 / SQLite FTS / bleve | 1 MB、79 ms，收益为负 |
| 语义（向量）搜索 | 会话量级下关键词足够；引入 embedding 会带来切块、重建、跨模型一致性问题 |
| 让 agent 直接读 `~/.yy/sessions` | 等于给沙箱开后门；正确做法是把检索做成显式工具（返回片段，不返回整文件） |

## 7. 未验证

1. 会话数上千后的扫描成本：按 1 MB → 79 ms 线性外推，100 MB 约 8 s（**推算，未实测**）。
2. tool 结果在 `transcript` 里占的体积比例——决定"默认排除 tool 输出"是否会让搜索结果漏掉关键结论。
3. 是否存在用户把工作区设在 `~/.yy` 之下、使沙箱边界恰好覆盖 sessions 的情况。
4. `transcript.json` 里 `Contents` 的结构在不同版本间是否稳定（只看了最大的一个样本）。

**复核（2026-12-23，任务 T12）：四项已补测试锚点，结论如下。**

1. **千会话扫描成本**：`TestSearchManyChatsCost`（200 会话 × 4 轮，3 次取最小）实测 **420 ms**；`BenchmarkSearchChats1000`（1000 会话 × 4 轮，约 2.5 MB，`-benchtime=1x`）实测 **3.23 s**。耗时主要来自每会话 3 次文件打开（meta.json、transcript.json、尝试读取不存在的 archive）与 Windows 文件系统开销，而非文本匹配；按此线性外推 100 MB 约 1 分钟量级。结论：千会话以内仍可接受显式搜索；会话数上千或单会话更大时触发 §5 L3 的索引条件（记录在案，暂不做）。
2. **tool 输出体积占比**：对本地 `~/.yy/sessions` 37 个 transcript（967 条消息，1,127,915 字节）统计：`role=tool` 消息 316 条，加上 `functionCall`/`functionResult` 内容合计 **906,867 字节，占 80.4%**。结论：默认排除 tool 数据会跳过约八成字节，查找文件内容/命令结论时必须加 `--tools`（界面）或 `include_tools: true`（`search_chats`）；`TestSearchToolOutputShare` 用合成会话固定了「默认不中、`--tools` 命中」的行为。另发现真实数据中存在 1 个 `data` 类型内容（未知类型）。
3. **工作区在 `~/.yy` 下的沙箱边界**：`TestSearchSandboxReadBoundary` 验证：工作区在 `~/.yy` 之外时 `CheckRead` 拒绝；即使工作区就是 `~/.yy` 本身或处于 `DangerFullAccess`，读取 `~/.yy/sessions/.../transcript.json` 仍被 floor 规则 `floor-yy-data` 拒绝。结论：不存在「把工作区设在 `~/.yy` 就能用 rg 读会话」的边界，agent 只能通过 `search_chats` 检索历史。
4. **`Contents` 结构容忍**：`TestSearchToleratesUnknownContents` 写入带未知字段（`future_field`、`future`）与未知内容类型（`image_url`）的 transcript，`searchChats` 不报错、不 panic，仍能找到已知文本；真实数据中已出现 `data` 类型，进一步说明需要容忍。

## 8. 下一步

1. 只做 L1：`chatsView` 加过滤输入，一条测试覆盖大小写与中文子串。**（复核：已完成，见 §9。）**
2. 做 L2：`/search` 扫 `transcript.json`，排除 side、跳过坏文件、回车跳转，性能断言 < 200 ms。**（复核：已完成，见 §9；验收 1 弱满足、验收 6 偶发超时。）**
3. 先量再定 L3：造 500 个会话压测扫描耗时，据此定阈值。**（复核：已量，见 §7 复核第 1 条——千会话 3.23 s，L3 维持暂不做。）**
4. 把"agent 检索历史"做成显式只读工具（返回片段 + 会话 id + 轮次），而不是放开沙箱。**（复核：已完成，`search_chats`，见 §9.7。）**
5. 让压缩后的历史仍可搜索：`compactHistory` 当前用摘要替换 `transcript.json`（`last_good` 同步为新内容），被折叠的旧正文离开搜索范围；把 pruned 输出纳入范围或另存可搜索原文，见 §9.4 第 1 条。**（复核：已完成，压缩前写 `transcript.archive.jsonl` 并纳入搜索，见 §9.6。）**

## 9. 复核（2026-12-23，HEAD `9b4a1e5`）

### 9.1 已补齐（对照 §5 验收项）

| 文档项 | 现状 | 证据 |
|---|---|---|
| L1 侧栏过滤 1–5 | 全部满足：大小写/中文子串、无匹配提示、Esc 清空退焦点、过滤不读盘（mtime/size 断言）、项目内会话联动 | `internal/app/sidebarfilter.go`、`sidebarfilter_test.go` |
| L2 验收 2/3/4/5/7 | 满足：排除 side（`--all` 包含）、坏文件跳过并提示、空词报用法/无命中文案、Enter 跳转（含跨会话）、默认不搜 tool（`--tools` 打开） | `internal/app/chatsearch.go`、`chatsearch_test.go` |
| L2 验收 1 | 弱满足：同会话连续、行格式「标题 · 第 N 轮 · 片段」，但无分组头/分隔 | `searchHitLine`、`searchPanel` |
| L2 验收 6 | 测试存在（42 会话 ~1 MB，3 次取最小 < 200 ms）；本机实测 37 个 transcript、1.25 MB、Python 粗读 30 ms，基线仍成立；但并行负载下偶发 221 ms | `TestChatSearchIsFast` |
| Ctrl+F | 已绑定：预填 `/search ` 到输入框，不是侧栏过滤，也不是会话内查找 | `internal/app/prefs.go:175-177`、`prefs_test.go` |

L3 未做，符合文档「现在不做」的结论。

### 9.2 已过时的事实

- 「26 个内置命令」现为 **29 个**（`internal/app/slash.go` 的 `builtinSlashItems`，新增 `/search`、`/side`、`/plan`、`/grill-me` 等）。
- 多处行号引用已漂移（`sidebar.go`、`slash.go`、`sessions.go` 等），以复核 HEAD 为准。
- §0 结论 1、§1 表中「侧栏无输入框 / 无 `/search` / 无 `Ctrl+F`」均不成立；「对话内查找」仍缺（`Ctrl+F` 是全局 `/search`）。
- §8 第 1、2 项已完成。

### 9.3 文档列出但仍未落地

1. **§3 结构性缺口仍在**：`agent_tools.go` 工具清单无会话检索工具；`rg` 仍受 `guard().CheckRead` 工作区沙箱限制。§8 第 4 条（只读历史检索工具）未做。
2. **§7 四项未验证**仍无测试锚点：千会话扫描成本、tool 输出体积占比、工作区设在 `~/.yy` 下的边界、`Contents` 结构跨版本稳定性。
3. **验收 6 测试不稳定**：全量并行负载下 `TestChatSearchIsFast` 偶发 221 ms 超 200 ms（单跑通过）。

**后续状态（2026-12-23，T10–T12）**：以上三项均已落地——只读工具 `search_chats`（§9.7）、§7 四项测试锚点（§7 复核）、`TestChatSearchIsFast` 计时稳定化与锚点测试（`chatsearch_anchors_test.go`，`78e6079`）。

### 9.4 复核新发现的缺口

1. **压缩后历史不可搜**：`compactHistory` → `store.Compact(out)` 直接替换 `transcript.json`（`saveTranscriptLocked(true)` 同时把 `transcript.last_good.json` 写为新内容），被摘要/折叠替换的旧正文永久离开搜索范围；越老的会话可搜内容越少。prune 保存的 `outputs/pruned-*.txt` 也不在搜索范围。
2. **压缩后的命中跳转静默失效**：`turnsFromStore` 从压缩后的 items 重建 turns，旧轮次不在 `a.turns`，`landOnTurn` → `turnByNumber` 返回 nil，不滚动也无提示。
3. **`/search` 不搜标题**：只扫 items 的 user/assistant/tool 文本；关键词只在标题时 `/search` 无结果。侧栏过滤只搜标题、不搜正文——两个入口语义割裂，没有「标题+正文」统一搜索。
4. **多词是精确短语**：`parseSearchArgs` 将多词 `Join(" ", words)` 做子串匹配，非 AND/OR；`/search foo bar` 要求连续出现 "foo bar"，文档与界面未说明。
5. **每段文本只报第一处**：`searchSnippet` 仅取首次 `strings.Index`，一条消息多次命中只出一条。
6. **无上限/分页/总数/高亮**：`searchChats` 返回全部 hits，`searchPanel` 一次性渲染全部按钮；会话或命中多时成本线性上升。
7. **同步扫描占 UI 线程**：`searchCommand` 直接调用 `searchChats`，无 goroutine、取消或进度；按 §7 第 1 条外推 100 MB ≈ 8 s 时会卡界面。
8. **覆盖范围外**：不搜 `journal.jsonl`、`transcript.last_good.json`、附件/图片内容；只读磁盘，未落盘的流式内容不在范围。
9. **无当前会话内查找**（find / 下一个），`Ctrl+F` 只是打开全局 `/search `。
10. **小问题**：关闭面板不清 `hits`；结果面板无会话内条数、折叠与命中词高亮。

### 9.5 复核结论

- L1/L2 按 §5 验收已基本闭环（验收 1 弱满足、验收 6 不稳定）。
- 剩余最高价值项：压缩后历史可搜（9.4-1）、压缩后跳转失效（9.4-2）、会话内查找（9.4-9）、标题+正文统一搜索（9.4-3）、异步可取消扫描（9.4-7）。
- L3 维持「暂不做」：本机 37 个会话、1.25 MB，扫描成本仍在毫秒级。
- 复核基于当前 HEAD `9b4a1e5`；验证方式为代码走读、定向测试与文件统计（`~/.yy/sessions` 37 个 transcript、1.25 MB）。
- 2026-12-23 后续批次（T3–T12）已补齐：多词 AND/引号短语、标题命中、多片段高亮、异步可取消扫描、上限/总数/分组折叠、压缩归档与跳转提示、`--tools` 保存输出、会话内 `Ctrl+F` 查找、只读工具 `search_chats`，以及 §7 四项锚点（见 §9.6、§9.7 与 §7 复核）。
### 9.6 搜索批次补齐（2026-12-23，任务 T3–T9）

| §9.4 缺口 | 处理 | 位置 |
|---|---|---|
| 4 多词为精确短语 | 非引号词按 AND 匹配；`"quoted phrase"` 作为整体子串；中英文引号均可 | `chatsearch_query.go` 的 `searchTerms` |
| 3 不搜标题 | 标题命中单独一条（`title · title · 片段`，turn 0，Enter 只切会话不跳转） | `runSearch`、`searchHitLine` |
| 5 每段只报第一处 | 每段文本最多 3 个片段（按首词出现位置），片段内所有词高亮；`total` 为首词出现次数 | `searchTextHits`、`searchHighlight` |
| 6 无上限/总数/高亮 | 最多保留 200 条；footer 显示 `Showing first N of M matches.` / `M matches.`；按会话分组、组头可折叠（`▾/▸ 标题 (N)`），选中行跳过折叠组 | `chatsearch.go`、`chatsearch_panel.go` |
| 7 同步扫描占 UI 线程 | 扫描在 goroutine 运行，`gen` 代际号丢弃过期结果；Escape 或关闭面板即取消并提示 `Search cancelled.`；扫描中不响应上下/Enter | `searchCommand`、`cancelSearch` |
| 1 压缩后历史不可搜 | `compactHistory` 压缩前把即将离开窗口的消息写入 `transcript.archive.jsonl`（带轮次号，按消息 JSON 的 sha256 去重，重复调用幂等）；搜索同时读归档，行尾标 `archived` | `internal/transcript/archive.go`、`compactrun.go`、`runSearch` |
| 2 压缩后跳转静默失效 | 归档命中跳转时提示 `Turn N was compacted out of the window; this match comes from the chat's archive.`；窗口内缺失提示 `Turn N is no longer in the current window.` | `openSearchHit` |
| 8 覆盖范围外 | `--tools` 额外搜 `outputs/pruned-*.txt`（≤8 MB，标 `saved output`）。**明确排除** `journal.jsonl`（重复 transcript 里已有的工具结果）与 `transcript.last_good.json`（`transcript.json` 的副本），避免同一命中重复计数；附件/图片内容仍不搜 | `scanOutputs`、`messageTexts` |
| 10 关闭面板不清 hits / 无折叠高亮 | 关闭清空 hits/sel/footer/collapsed；组头折叠与命中词背景高亮已做 | `closeSearchPanel`、`searchPanel` |

仍未做（见 §9.3）：只读历史检索工具（9.3-1，任务 T11）、§7 四项测试锚点（9.3-2，任务 T12）、`TestChatSearchIsFast` 负载稳定性（9.3-3，任务 T12）、会话内 Ctrl+F 查找（9.4-9，任务 T10）。以上四项已由 T10–T12 完成，见 §9.7 与 §7 复核。

### 9.7 会话内查找与只读检索工具（2026-12-23，任务 T10–T11）

- **T10 会话内查找（§9.4-9）**：`Ctrl+F` 不再预填 `/search`，改为打开输入框上方的查找条（`internal/app/chatfind.go`）：输入即忽略大小写查找当前会话所有轮次文本，显示 `n/m` 计数与片段，命中轮次整行背景高亮并滚动到该轮；`Enter` 下一个、`Shift+Enter` 上一个、`Esc` 关闭并把焦点还给输入框；无命中显示 `No matches`。全局搜索仍是 `/search` 命令，`Ctrl+Shift+F` 把 `/search ` 预填进输入框。局限：高亮是命中轮次的整行底色，未在 markdown 渲染文本内逐字符高亮。
- **T11 只读会话检索工具（§3/§8.4）**：新增 `search_chats`（`internal/app/chattool.go`，输入 `internal/tools.ChatSearchInput`：`query`、`include_tools`、`include_side`、`limit` 默认 10、上限 20），复用 `/search` 的扫描（含标题、归档轮次与 `--tools` 对应开关），返回 `标题 (chat <sid>, turn N[, archived|title|saved output]): 片段`，片段压成单行并截到 160 字符，不返回整文件；空查询返回 `query is required`。它属于核心工具组（`internal/toolsurface`），默认与全开都挂载，`planTools()`/`toolNames()` 只读清单也包含，`describe_call.go`/`envelope.go`/`tools_settings.go` 同步；全开工具数 49→50，默认 14→15；golden 指纹已随 T13 重录为 `a29be4830b591795`（`internal/eval/testdata/baseline.json`，干净工作树录制），提示词预算与 T15 决策见 `docs/2026-12-23-test-ci-audit.md`。
