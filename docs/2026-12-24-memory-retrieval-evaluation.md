# yy 长期记忆「全量原始记录 + 按需检索」评估与开发计划

- 日期：2026-12-24
- yy 基线：`HEAD 09a3b53`（工作树有并行会话未提交改动，本评估只读核对，未触碰其文件）
- 对照材料：
  - 上篇《The Bitter Lesson for Agent Memory》（2026-12-21，DolphinBench 600 项）：全部历史原样落 SQLite，只给查看/全文检索/只读 SQL/读原文；提前摘要 = 预测未来什么有用。
  - 下篇续篇（RLM，2026-12-24，Letta Frontier Memory 15 任务 / 800 会话 / 约 4,650 万 Token）：存储不变，取用侧引入递归语言模型（JS 执行环境写代码批量查），平均通过率 +9~15 个百分点、记忆检索占主上下文 Token 减 20%–40%。
  - 同仓对照：[`2026-12-24-gap-list-and-plan.md`](2026-12-24-gap-list-and-plan.md)（GAP-06/07/11/19/21/23/26）、[`2026-12-24-aibutler-research.md`](2026-12-24-aibutler-research.md)、[`_archive/implemented/2026-12-22-chat-search-gap.md`](_archive/implemented/2026-12-22-chat-search-gap.md)、[`2026-12-24-yy-vs-teststudio-agent-compare.md`](2026-12-24-yy-vs-teststudio-agent-compare.md) §20.9/§20.13A（2026-12-24 TestStudio 交叉验证）。
- 证据等级：**代码审读**（file:line / 函数名）、**实测**（本机 `~/.yy` 统计）、**推算**（规模外推与估算）。

> **进度（2026-12-26，对照当前代码）**：MEM-01（B1 `search_chats` 区间读取）、MEM-03（B3 删除归档/覆盖留旧版）、MEM-04（B4 `source` 来源锚点）已完成；MEM-02 完成一半（压缩归档指针已做，摘要锚点 + 自动压缩 `compact` 事件待 `2026-12-26-todo-closure-plan.md` P4 与 `<identifiers>` 合并实施）；MEM-05 的关闭可见性提示排在 P5，`memory.inject_index` 裁剪为可选后置；MEM-06 未做、按需。本文状态保持 `todo`。

## §0 结论

yy 现有架构与两篇文章的主张同向：**原始记录已完整保留（L2），记忆与摘要只当索引（L0/L1）**。不需要 RLM 执行环境、向量库、知识图谱或 SQLite 迁移；真收益集中在三件事：

1. **把 L1 索引接回 L2 原始记录**（MEM-01 `search_chats` 区间读取、MEM-02 摘要锚点与自动压缩留痕）——现在拿到 `chat id + turn` 后没有受控读原文的途径。
2. **堵住写入侧会不可逆丢数据的口子**（MEM-03 `/memory tidy` 与 `memory_write` 覆盖保留旧版）——这正是文章"写入时筛选会不可逆丢信息"在 yy 的真实暴露点。
3. **给记忆条目补确定性来源锚点**（MEM-04），与 MEM-01 配对形成"笔记 → 原文"可验证路径。

按需项：MEM-05（记忆组关闭的可见性提示 + `memory.inject_index`）、MEM-06（`search_chats` `scope=all` 并入 worklog）。合计约 **6.5–11.5 人日**（不含按需项约 5–8.5 人日）。

> **TestStudio 交叉验证补注（2026-12-24）**：结论与优先级不变，B1 仍第一。两条反证支持本评估：① TestStudio 的 `VectorChatHistoryProvider` 命名含 Vector 但实测不做向量检索，其 L2 同样**没有**跨会话按区间读原文的模型工具（只能 `ListLogs`/`ReadFile` 绕路），说明 L1→L2 断链是通病而非 yy 独有；② TestStudio 的 L0 每轮按 query 召回并放在提示前段，是 yy 不能照搬的做法——会破坏前缀缓存与 golden 稳定性，MEM-05 只能走“首条 `<context>` 显式开关 + 精简索引”。

## §1 两篇文章主张 × yy 现状对照

| 文章主张 | yy 现状（代码证据） | 判定 |
|---|---|---|
| 保留全量原始记录当底片 | `~/.yy/sessions/<sid>/transcript.json`、`transcript.archive.jsonl`（`internal/transcript/archive.go`）、`journal.jsonl`、`sideeffects.jsonl`、`outputs/`；资料库 `.yy/library/raw/` 原文 + `lib:<id> #Lx-Ly` 引用 | **已具备** |
| 摘要降级为索引 | `MEMORY.md` 是每作用域 ≤4 KB 索引（`internal/memory/memory.go` `MaxIndexBytes`，`index.go` `Block`/`rebuildIndex`）；笔记 ≤16 KB / 100 条；正文按需 `memory_read` | **方向一致** |
| 检索交给 Agent | `search_chats`（核心工具默认开启，`toolsurface/groups.go`）全量扫描 + 全词 AND + ≤20 命中 × ≤160 rune 片段（`internal/app/chattool.go`）；`worklog_search`（`memory/worklog.go` `SearchWorklog`）；`library_search` | **部分**：只有 L1 命中，没有 L2 区间读取（GAP-06） |
| 写入时不替未来猜 | `memory_write` 存模型摘要；自动 worklog 六字段；`/memory tidy` 调模型合并并 `Replace` 整个作用域（`internal/app/memorycmd.go`） | **有丢数据风险**：`Replace` 对未保留笔记直接 `os.Remove`（`memory.go:374-381`），`Write` 覆盖旧版不留痕（`memory.go:325`） |
| 复杂系统不是默认答案 | `go.mod` 无 sqlite / 向量库依赖；记忆检索是确定性 AND 扫描 | **符合** |
| 摘要只用来定位，随时回底片 | `SummaryPrompt` 六段（`internal/compact/compact.go:36-61`）未告知原文位置；自动压缩不写 `compact` journal 事件（仅手动 `/compact` 在 `compactrun.go:155` 写） | **缺口**（GAP-11） |

## §2 三处需要纠正的前提

1. **"yy 有 `run_script`（goja）与 `bash`，可查本地文件/库"只对了一半。**
   - `run_script` 的 `read`/`search` 走沙箱规则集（`internal/tools/script.go:256-272`），而 `~/.yy/**` 被 `floor-yy-data` 整体 Deny（`internal/sandbox/ruletables.go:38`）——脚本**读不到** transcript、memory、worklog，只能读工作区（含 `.yy/library`）。且 `script` 组默认关闭。
   - `bash` 的读路径不受该规则约束：OS 沙箱只隐藏凭证目录（`internal/ossandbox/ossandbox.go:70-82`），Linux 读不限制（`ossandbox_linux.go:170-174`），因此 bash 能 grep `~/.yy`——但这是**旁路**，不是受控读入口，且本机 PATH 无 `sqlite3`/`jq`（实测）。
   - 结论：不是"已具备 RLM 能力"，而是"缺受控读入口"——正是 MEM-01 要补的。

2. **aibutler 的 cheatsheet 不是"检索策略记忆"。** cheatsheet 是"识别任务 → 展开检查方面"，`rule-ledger` 是"纠错 → 升级规则"；两者都不是"记录哪条查询/路径找到过有用记忆"。RLM 续篇"把有效检索策略存下来复用"的设想目前没有成熟实现可借；yy 如需留痕，用现有 `worklog` 的 `dead_ends` 或一条 `reference` 笔记即可，不新增机制。

3. **文章基准规模与 yy 不在一个量级。** 见 §3。

## §3 规模实测与触发阈值

| 指标 | 本机实测（2026-12-24） | 文章基准 | 比例 |
|---|---|---|---|
| 会话数 / 原始正文 | 47 个 / 2.83 MB（`~/.yy/sessions` 目录 4.2 MB） | 800 会话 / 约 4,650 万 Token | 约 1/65（按字节粗算） |
| 记忆体量 | 59 KB / 19 个文件 | — | — |
| 单次 `search_chats` 返回 | ≤20 命中 × ≤160 rune ≈ 3 KB | 检索结果占主上下文 20%–40% | 无上下文挤压 |
| 全量扫描耗时 | 测试基线 42 会话约 1 MB 目标 <200 ms（实测 209–301 ms，见 `chatsearch_test.go`） | — | 按 2.8 MB 推算约 0.6–0.9 s |

**触发阈值（写进计划，不提前建设）**：会话正文 >50 MB 或会话数 >1000，**且**出现实测慢查询（`search_chats` p95 >1 s）或检索结果挤压上下文（单次返回 >10 KB 且无法截断）时，再评估倒排索引或外置检索脚本。当前不满足，RLM / SQLite / 向量库均不立项。

## §4 真收益项

| 编号 | 项 | 对应 GAP | 为什么是真收益 | 估算（人日） | 结论 |
|---|---|---|---|---|---|
| MEM-01 | `search_chats` 区间读取（`chat_id` + `from_turn`/`to_turn`） | GAP-06 | 唯一断掉的 L1→L2 链路；文章"摘要只当索引、随时回底片"的落点 | 2–3 | **先做** |
| MEM-02 | 摘要提示词加原文/产物锚点 + 自动压缩写 `compact` 事件 | GAP-11 | 当前摘要不告诉模型原文在哪；自动压缩在 journal 断档 | 1–2 | **做** |
| MEM-03 | 记忆写入不丢底：`tidy`/`Replace` 删除归档、`Write` 覆盖留旧版 | 新增 | 写入侧筛选不可逆丢信息在 yy 的真实暴露点 | 1–1.5 | **做** |
| MEM-04 | 记忆条目确定性来源锚点（`source` frontmatter） | 新增 | `/remember`、「记住这条」由程序写入 `chat <sid> turn <n>`，配合 MEM-01 可验证 | 0.5–1 | **做** |
| MEM-05 | 记忆组关闭但磁盘有笔记时的可见性提示 + `memory.inject_index` | GAP-07 | 用户写了笔记却不知道没注入模型；默认路径不变 | 0.5–1 | 可做，小收益 |
| MEM-06 | `search_chats` `scope=all`（并入 worklog） | GAP-21 | 省一次工具调用、统一来源标签；依赖 MEM-01 的 schema 形态 | 1–2 | 按需，排在 MEM-01 后 |

## §5 不是当前真收益 / 不做

| 候选 | 判断 |
|---|---|
| RLM 式 JS 执行环境查记忆 | 规模差约 65 倍，无上下文挤压；开放 `run_script` 读 `~/.yy` 等于给 `floor-yy-data` 开沙箱读口，安全成本高于收益；触发条件未到，**不立项** |
| 向量库 / 知识图谱 / 嵌入检索 / 后台整理 Agent | 文章本身反对；yy 记忆 59 KB、检索是确定性 AND 扫描，不存在语义查询构造失败场景；**不做** |
| SQLite 迁移 | 2.8 MB 历史 + 59 KB 记忆，文件系统直接扫描足够；引入依赖且违背"纯文件、用户可读写"；**不做**（规模触发再说） |
| "把检索策略本身也记住" | yy 是字面全文扫描，不存在"猜用户口吻构造查询"的语义检索问题；留痕用现有 worklog 即可，**不新增机制** |
| 并行子模型分析记忆 | 已有 `fanout`/`research`（默认关、只读），与 RLM 并行分支作用重叠，**不重复建设** |
| `memory_delete` 也改为归档 | 显式"忘记"应真删（且走审批），否则违背用户意图；只有**隐式丢失**（tidy 合并、覆盖写）才归档。**保持真删** |

## §6 开发计划

> 排期单位"人日"为估算（1 名熟悉 Go 与 yy 架构的开发者，含测试与门禁）。每批独立提交，便于小步回退。通用门禁：`gofmt`、`go vet ./...`、`go test ./internal/archtest -count=1`、相关包 `go test -count=1`；改动行数增长在 `internal/archtest/testdata/budget.txt` 按 `prod A -> B, test A -> B: <原因>` 同步上调；`docs/generated/facts.md` 用 `YY_FACTS_UPDATE=1 go test ./internal/archtest -run TestDocsFacts -count=1` 重算。

### §6.1 批次总表

| 批次 | 项 | 主要文件 | 前置依赖 | 估算 | 模型面影响 |
|---|---|---|---|---|---|
| **B1** | MEM-01 `search_chats` 区间读取 | `internal/tools/inputs.go`、`internal/app/chattool.go`、`internal/transcript/`（只读区间 API）、`internal/app/chattool_test.go` | 无 | 2–3 | 改现有工具 schema/description，**工具数不变**；需 product-discipline 审计 |
| **B2** | MEM-02 摘要锚点 + 自动压缩事件 | `internal/compact/compact.go`、`internal/compact/incremental.go`、`internal/app/compactrun.go` | 无（可与 B1 并行） | 1–2 | 仅改摘要提示词（不进主 system prompt / `yy.md`） |
| **B3** | MEM-03 记忆写入归档 | `internal/memory/memory.go`、`internal/memory/retire.go`、`internal/app/memorycmd.go`（tidy 提示词微调） | 无 | 1–1.5 | 不改模型面（tidy 提示词一句） |
| **B4** | MEM-04 来源锚点 | `internal/memory/memory.go`（`Entry`/`render`/`parseEntry`/`validate`）、`internal/app/memorytools.go`、`internal/app/remember.go` | 建议在 B3 后（同改 `memory.go`，避免冲突） | 0.5–1 | `memory_write` 增可选 `source` 字段，**工具数不变** |
| **B5** | MEM-05 可见性提示 + `memory.inject_index` | `internal/app/config.go`、`configtools.go`、`context.go`、`memorysettings.go` | 无 | 0.5–1 | 默认路径 `<context>` 逐字节不变；新配置开启才改注入 |
| **B6**（按需） | MEM-06 `search_chats scope=all` | `internal/tools/inputs.go`、`internal/app/chattool.go`、`internal/memory/worklog.go`（复用 `SearchWorklog`） | B1 合并后 | 1–2 | 改现有工具 schema/description，需审计 |

依赖图：

```text
B1 (MEM-01) ──> B6 (MEM-06，按需)
B2 (MEM-02) 独立，越早越好（提升后续所有长会话压缩质量）
B3 (MEM-03) ──> B4 (MEM-04，同改 memory.go 建议串行)
B5 (MEM-05) 独立
```

### §6.2 B1 / MEM-01：`search_chats` 区间读取（GAP-06）

**目标**：模型拿到 `chat <sid>, turn N` 后，能用同一工具读取该轮前后的完整对话，不必靠 bash 旁路 grep。

**改动点**
1. `internal/tools/inputs.go` `ChatSearchInput` 新增可选字段：`ChatID string`（`json:"chat_id,omitempty"`）、`FromTurn int`（`from_turn`）、`ToTurn int`（`to_turn`）、`IncludeContext bool`（`include_context`，默认剥离用户消息里的 `<context>…</context>` 环境块）。`Query` 的 jsonschema 说明改为"搜索模式必填；给 `chat_id` 时进入区间读取模式"。
2. `internal/app/chattool.go` `searchChatsTool`：`strings.TrimSpace(in.ChatID) != ""` 时走区间分支：
   - 用 `transcript.ValidSessionID(chatID)` 校验（本轮 09a3b53 新增）防路径穿越；只读 `~/.yy/sessions/<sid>` 下存在的会话，已删除/不存在返回明确错误文案。
   - `FromTurn` 缺省或 ≤0 时取 `ToTurn`（缺省 1）；`ToTurn < FromTurn` 时交换；区间夹紧到 `[1, 最后一轮]`，单次最多 20 轮（超出提示收窄）。
   - 读取 `transcript.ReadItems(dir)` 与 `transcript.ReadArchive(dir)`，按 turn 合并；每轮输出 `## turn N (user|assistant|archived)` 与正文，工具调用只给一行摘要（名称 + 首行截断）。
   - 返回上限 8000 字符：超出保留开头并追加 `… (truncated; full range saved to <path>)`，完整区间文本写到当前会话 `outputs/search-chats-<ts>.txt` 并返回相对路径。
3. 新增只读 helper（建议放 `internal/transcript/range.go`，避免 `store.go` 逼近 500 行）：`ReadRange(dir string, from, to int) ([]RangeTurn, int, error)` 返回合并后的区间与最后一轮号。
4. description 增一句"give chat_id (from a previous search_chats hit) with from_turn/to_turn to read the full turns"；同步 `internal/app` golden / `internal/prompt` 工具 pin（工具名列表不变，description 变）。

**验收标准**
- 单测：关键词命中拿到 `chat_id` + turn → 区间模式读 `turn-1..turn+1` → 返回完整正文（不受 160 rune 限制）。
- 边界：不存在的 `chat_id`、`from_turn < 0`、`from_turn > to_turn`、区间超出最后一轮（自动夹紧）、区间 >20 轮（提示收窄）、超 8000 字符（外置文件存在且内容完整）、归档轮次标注 `archived`。
- 安全：`chat_id = "../x"` 或含分隔符被 `ValidSessionID` 拒绝；默认输出不含 `<context>` 块，`include_context=true` 才保留。
- 门禁：`toolsurface` 默认工具清单不变（`groups_test.go` 的 `wantDef` 不变）；`TestProductCoreGate` 通过；`budget.txt` 同步。

**风险**：`internal/app` 是最大包，新增逻辑必须放 `chattool.go` 内或新文件（如 `chattool_range.go`），单文件 ≤500 行。

### §6.3 B2 / MEM-02：摘要锚点与自动压缩留痕（GAP-11）

**目标**：摘要告诉模型"原文与产物在哪、怎么找回"；每次压缩在 `journal.jsonl` 都有记录。

**改动点**
1. `internal/compact/compact.go` `SummaryPrompt`（保持六段标题 `Goal / Constraints / Progress / Files / Open Questions / Next Steps` 不变）：
   - `Progress` 段说明追加："list unfinished sub-agent delegations and where their results are"；
   - `Files` 段说明追加："list Skill file paths read, and externalised artifacts (`outputs/…`, pruned outputs, library refs)"；
   - 末尾追加一句："Full turns are archived in the chat history; use search_chats with the chat id and turn to read them back."（不写死工具清单，避免与工具面 golden 耦合。）
2. `internal/compact/incremental.go` 增量摘要沿用同一段说明（引用同一常量，避免两处漂移）。
3. `internal/app/compactrun.go`：抽出 `appendCompactEvent(dir string, res compact.Result, trigger string)`，手动 `/compact`（`compactCommand`）传 `"manual"`，自动压缩（`compactHistory` 成功路径，含三档与溢出）传 `"auto-tier"`/`"overflow"`；`session.Event{Type: "compact", Text: fmt.Sprintf("%s: %d -> %d messages, %d -> %d tokens", trigger, ...)}`（`session.Event` 无独立字段，先复用 `Text`，不动 `internal/session` schema）。

**验收标准**
- `internal/compact` 测试：新提示词仍要求六段，缺段重问逻辑不变（现有测试不改期望即通过，新增断言包含 `search_chats` 与 Skill/outputs 字样）。
- `compactrun` 测试：自动压缩（三档/溢出）后 `journal.jsonl` 恰好一条 `compact` 事件且 `Text` 含触发来源；手动 `/compact` 仍恰好一条（不重复写）。
- 不动 `yy.md`；主提示词预算测试不变。

### §6.4 B3 / MEM-03：记忆写入不丢底

**目标**：隐式丢失（tidy 合并删除、覆盖写）保留旧版到作用域 `_archive/`；显式 `memory_delete` 仍真删。

**改动点**
1. `internal/memory/memory.go` 新增内部 helper `archiveNote(dir, name, stamp string) error`：`MkdirAll(dir/_archive)` → `os.Rename(dir/<name>.md, dir/_archive/<name>-<stamp>.md)`；目标已存在则跳过（不覆盖更早的底片）。
2. `Replace`：对 `!seen[o.Name]` 的旧笔记改为 `archiveNote(dir, o.Name, today)`（`today` 为 `2006-01-02`；同日重名追加 `-2`/`-3` 或时分秒后缀，取 `20060102-150405` 更稳）。
3. `Write`：读旧文件成功后、写新文件前，若内容确有变化（`rendered != old`），先 `archiveNote(dir, e.Name, oldUpdated)` 保留上一版；旧 `updated` 为空用 `today`。
4. `Delete` 保持不变（显式忘记 = 真删，走审批）。
5. `internal/app/memorycmd.go` tidy 提示词把"drop notes that are obsolete or empty"改为"merge obsolete notes into the kept one or retire them; removed notes are archived under _archive"（模型行为不变，文案与实现一致）。
6. `List`/`Block`/`rebuildIndex` 已忽略目录（`List` 跳过 `de.IsDir()`，`_archive` 不参与索引与 `MaxEntries`），无需改动；在测试中钉死。

**验收标准**
- `Replace` 删除的笔记出现在 `<scope>/_archive/`，且 `List`/`Block`/`MEMORY.md` 不含归档项、`MaxEntries` 计数不含归档。
- `Write` 覆盖已有笔记后 `_archive/` 有上一版且内容为旧正文；内容未变的重写不产生归档；同名同日多次覆盖不丢最早底片（命名冲突追加序号）。
- `Delete` 后磁盘无该笔记、`_archive/` 无新增。
- 现有 `internal/memory` 测试全绿（若有测试断言 tidy 后目录恰好 N 个文件需同步调整）。

**风险**：`_archive` 已由 `Retire` 使用（`retire.go`）；命名规则要兼容 `Archived()` 读取（只列文件名，无格式假设，已核对）。

### §6.5 B4 / MEM-04：记忆条目确定性来源锚点

**目标**：由程序（不是模型猜测）把"这条笔记来自哪次对话哪一轮"写进 frontmatter。

**改动点**
1. `memory.Entry` 增 `Source string`；`render` 输出 `source: <单行>`（非空时）；`parseEntry` 读 `source:`；`validate` 清洗为单行、≤200 rune（与 `Description` 同规则）。
2. `internal/app/remember.go` `saveRemembered` 增参数或上下文：`/remember` 用当前会话 `sid` + 当前轮号；`rememberReply(t)` 用 `t` 的 turn 与所属会话。格式固定为 `chat <sid> turn <n>`（与 `search_chats` 输出格式一致，模型可直接喂给 MEM-01 的 `chat_id`/`from_turn`）。
3. `internal/app/memorytools.go` `memoryWriteInput` 增可选 `Source string`（`json:"source,omitempty"`）；`memory_write` description 追加"if the note comes from a chat or file, pass source (e.g. `chat <id> turn <n>` or a path)"。
4. `memory_read` 输出在有 `Source` 时多一行 `Source: …`（`memorytools.go` 读工具格式化处）；`MEMORY.md` 索引行不加（4 KB 预算紧）。

**验收标准**
- `/remember` 与「记住这条」写入的笔记 frontmatter 含 `source: chat <sid> turn <n>`；模型 `memory_write` 传 `source` 时落盘、不传时无该行。
- 旧笔记（无 `source`）解析/列表/索引不报错；覆盖写保留或更新 `source` 行为在测试中明确。
- 工具数不变；`memory_write` schema golden 同步。

### §6.6 B5 / MEM-05：记忆关闭可见性与 `memory.inject_index`（GAP-07）

**改动点**
1. 设置页（`internal/app/memorysettings.go`）：`memoryOn()==false` 且 `store.Counts(project)` 非零或全局 `MEMORY.md` 非空时显示提示"已有记忆笔记未注入模型上下文（记忆组已关闭）"+ 一键开启。
2. 配置 `memory.inject_index`（`internal/app/config.go` 布尔，默认未设置）：`context.go` `memoryBlock` 条件改为 `(memoryOn() || cfg.memoryInjectIndex()) && f.trusted`；`inject_index=true` 且 `!memoryOn()` 时块内标注"记忆工具已关闭（只读索引）"。

**验收标准**
- 默认配置下 `<context>` 与现状逐字节一致（golden/前缀缓存测试）。
- `inject_index=true` + trusted → 注入 `<memory>`；untrusted → 任何开关下都不注入。

### §6.7 B6 / MEM-06：`search_chats` `scope=all`（GAP-21，按需）

**改动点**：`ChatSearchInput` 增 `Scope string`（`chats` 默认 / `worklog` / `all`）；`all` 时复用 `memory.Store.SearchWorklog` 返回 `[worklog] <day> …` 行与 `[chat] …` 行，分别排序合并、共享 `limit`。默认不传 `scope` 行为与现在完全一致。

**验收标准**：`scope=all` 同时返回带 `[worklog]` 与 `[chat]` 标签的命中；默认路径输出逐字节不变；`worklog` 单源模式与 `worklog_search` 结果一致。

## §7 对 gap-list 的修订建议

- GAP-06、GAP-11 是这两篇文章对应的核心项，**先于** GAP-07、GAP-21（本计划 B1/B2 先做）。
- 新增两项：MEM-03（tidy/覆盖归档）、MEM-04（来源锚点），合计约 1.5–2.5 人日。
- GAP-19（踩坑自动晋升规则）与"检索策略记忆"不是同一件事，保持 P5；GAP-23、GAP-26 结论不变——文章反而支持"保留全量 + 摘要作索引 + 按需回底片"的现有方向。

## §8 未验证项

1. 本机规模（47 会话 / 2.83 MB）是单机样本，不代表重度用户；触发阈值（50 MB / 1000 会话 / p95 1 s）需真实数据校准。
2. `outputs/` 外置文件命名与现有 `read_file` 外置惯例（`pruned-*.txt`）未逐行核对，B1 实现时对齐。
3. `session.Event` 目前无 `trigger` 字段，B2 先复用 `Text` 前缀；若有前端/审计读取方依赖 `compact` 事件结构，需另行核对。
4. `internal/memory` `Replace`/`Write` 的现有测试是否断言目录文件数未逐一核对，B3 落地时同步。
5. 手机端是否挂载 `search_chats`/记忆工具未核对，B1/B4 schema 变化不影响其工具数。
6. `internal/app` 工具 golden 的具体测试名（`prompt_test.go` 工具 pin 与 `eval` golden）需在 B1 实现时确认更新点。

## §9 参考

- 上篇：The Bitter Lesson for Agent Memory（2026-12-21）；下篇：RLM 续篇（2026-12-24），数据来自用户提供的要点对照表。
- [`2026-12-24-gap-list-and-plan.md`](2026-12-24-gap-list-and-plan.md) §3 GAP-06/07、§4 GAP-11、§6 GAP-21、§8 计划表
- [`_archive/implemented/2026-12-22-chat-search-gap.md`](_archive/implemented/2026-12-22-chat-search-gap.md)（搜索容量实测与"现在不该建索引"结论）
- [`2026-12-24-aibutler-research.md`](2026-12-24-aibutler-research.md)（命题图记忆与 cheatsheet/rule-ledger 定位）
- `docs/generated/facts.md`（工具数、包数、代码量引用口径）
