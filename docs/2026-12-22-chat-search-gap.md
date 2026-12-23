# yy 聊天搜索缺口：三层证据与 L1–L3 验收项

- 日期：2026-12-22
- yy 基线：`cace0ce`
- 证据等级：**代码**（file:line）、**实测**（本次执行的 `rg` 与文件统计）、**推算**（线性外推，已标注）。
- 结论先行：**三层全缺**——UI 无搜索框、命令表无检索、`transcript` 无索引；且聊天记录在沙箱之外，连 agent 自己也搜不到。

## 0. 结论

1. 用户侧的"全局搜索"不存在：侧栏是纯列表，26 个内置命令里没有检索，也没有 `Ctrl+F` 式对话内查找。
2. 唯一近似物是 `/resume [name or id]`，但它只匹配 **sid 前缀**与**标题子串**，不触碰正文（`internal/app/sessions.go:218-228`）。
3. 聊天记录存于 `~/.yy/sessions/<sid>/transcript.json`，`rg` 工具走与 `read_file` 相同的沙箱边界（`internal/tools/search.go:2, 46`），因此**模型也无法检索历史对话**。
4. 容量实测：本机 42 个会话、合计 1.0 MB、全量扫描 79 ms——**现阶段不需要索引**，扫描式搜索足够。

## 1. 三层缺口

| 层 | 现状 | 证据 |
|---|---|---|
| L0 侧栏 UI | 纯列表：项目分组 + 会话行，无输入框、无过滤 | `internal/app/sidebar.go:92`（`projectsView`）、`:113`（`chatsView`）、`:142-287`（分组与行渲染）；该文件对 `search`/`filter`/`query` 零命中（实测） |
| L0 命令 | 26 个内置命令，无 `/search`、`/find` | `internal/app/slash.go:19-48` |
| L0 数据 | `transcript` 包内对 `index`/`fts`/`tokenize` 零命中，每次整文件读写 | `internal/transcript/store.go:30`（`transcriptFile`）、`:80-110`（内存态与 `SavedLen`）；`rg` 实测无索引 |
| L0 对话内查找 | 无 `Ctrl+F`；`navRail` 是按**轮次**跳转，不是搜索 | `internal/app/sidebar.go:324-444`（`navRail`/`navEntry`/`jumpTo`/`questionCount`）；`rg "Ctrl\+F"` 零命中 |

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

## 4. 容量基线（实测）

| 项 | 值 |
|---|---|
| 会话数 | 42 个 `transcript.json` |
| 总体积 | 1.0 MB，平均 25 KB |
| 全量 `rg` 扫描 | 79 ms |
| 文件结构 | `{"items":[{"Contents":[{"Text": "..."}]}]}`，正文可直接检索 |

结论：**先做扫描，不要建索引**。索引的成本不在查询，在失效与重建；1 MB / 79 ms 的规模下纯亏。

## 5. L1–L3 验收项

每条都能落成测试或一条命令，判定标准写死。

### L1 侧栏过滤框（最小，不碰磁盘）

落点：`chatsView`（`internal/app/sidebar.go:113`）上方加输入，过滤 `a.convs` 内存列表。

验收：

1. 输入 `wor` 后只剩标题含 `wor` 的会话；清空输入恢复全部；
2. 大小写不敏感；中文子串（如 `图标`）能命中；
3. 过滤**不触发磁盘读写**（可断言：过滤前后 `transcript.json` 的 mtime 不变，或计数无新增 `os.Open`）;
4. `Esc` 清空并退出输入焦点，列表恢复；
5. 没有任何会话匹配时显示"无匹配"，而不是空白区域。

### L2 `/search <关键词>`（扫 transcript）

落点：新增 `internal/app/chatsearch.go`（命名随仓库习惯）+ `slash.go` 增加条目。

验收：

1. 结果按会话分组，每行给「会话标题 · 第 N 轮 · 命中片段（前后各若干字符）」；
2. **排除 side 对话**（`/side` 是临时只读会话，见 `internal/app/side.go`），且 `--all` 可显式包含；
3. 坏 `transcript.json` 跳过并在结果末尾提示"跳过 N 个无法读取的会话"，不中断整体搜索（对应 `store.go:159-178` 的 `recoverCorrupt` 路径）；
4. 空关键词报用法；无命中给明确文案，不返回空列表；
5. 回车跳到该轮（复用 `jumpTo`，`sidebar.go:430`）；
6. 性能：本机 42 个会话全量搜索 < 200 ms（基线实测 79 ms，留 2.5 倍余量）；
7. 搜索范围默认**不含** tool 调用结果的大段输出（避免命中噪音），可用 `--tools` 打开。

### L3 索引（现在不做，只定义触发条件与降级）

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

## 8. 下一步

1. 只做 L1：`chatsView` 加过滤输入，一条测试覆盖大小写与中文子串。
2. 做 L2：`/search` 扫 `transcript.json`，排除 side、跳过坏文件、回车跳转，性能断言 < 200 ms。
3. 先量再定 L3：造 500 个会话压测扫描耗时，据此定阈值。
4. 把"agent 检索历史"做成显式只读工具（返回片段 + 会话 id + 轮次），而不是放开沙箱。