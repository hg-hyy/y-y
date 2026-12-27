# 《8 种核心 Agent 记忆架构》调研：文章拆解 × yy 现状对照

- 日期：2026-12-27
- 来源：X Article《8 种核心 Agent 记忆架构》，@XPulsel（X Pulse，6,191 粉丝）推文 `https://x.com/XPulsel/status/2137083816779092068`（2026-12-27 07:11 UTC；1,748 浏览 / 21 赞 / 1 转发 / 2 回复 / 13 收藏）→ article id `2137075821441585152`；84 个内容块 / 4,497 字符 / 封面 1 张 + 正文动图 8 张
- 全文转写：`tweets/2137083816779092068/2137083816779092068.md`（84 块逐字转写，与 API 文本比对 4,481 非空字符完全一致）
- yy 基线：`HEAD 6a03ae9`（工作树另有未提交改动，本报告只读核对，未改任何生产代码）
- 证据等级：**推文转写**（§1 全部来自原文）/ **代码审读**（yy file:line）/ **实测**（本机数量、`go test ./internal/memory`）/ **推算**
- 前篇：[`2026-12-24-memory-retrieval-evaluation.md`](2026-12-24-memory-retrieval-evaluation.md)（《The Bitter Lesson for Agent Memory》两篇 × yy，MEM-01..06）

## §0 结论（先看表）

| # | 结论 | 证据等级 / 依据 |
|---|---|---|
| 1 | 文章是**经验归纳式框架地图**，不是实验报告：3 层 8 类，每类固定「一句话看懂 + 数据流/机制 + 什么时候用 & 权衡」；全文无代码、无基准数字、无外链（只点名 CoALA、MemGPT/Letta、Zep/Graphiti、Generative Agents、Self-RAG） | 推文转写（84 块全文） |
| 2 | 8 类里 yy **已有对应机制的是 #1/#3/#4/#6/#7/#8**（形态不同），**没有且 2026-12-24 评估已定不立项的是 #2 向量 与 #5 时序知识图谱** | 代码审读 §2 |
| 3 | 文章三个对 yy 有用的提醒：#1「摘要多次折叠必丢精确字面量」→ yy 已有 identifiers 逐字回填 + `<compaction_archives>` 指针回应；#2「纯词面召回怕换词」→ yy 零注入门正是纯词面，靠 `memory_search`/`memory_list` 兜底；#7「巩固必须保留原始日志」→ yy tidy 只并 assistant 笔记、旧版进 `_archive/versions`、工作日志折叠为月摘要 | 代码审读 §3 |
| 4 | 文章未覆盖、yy 已领先的两点：**来源分级写闸 U>T>A**（`internal/memory/source.go:44-56,84`）与**硬字面量溯源**（`internal/memory/provenance.go:62`）——文章 #3 的 active/superseded 只表达新旧，不表达「谁说的」 | 代码审读 §4 |
| 5 | **没有值得立即动码的 P0**；可借候选只有 3 条且全在 P2（时间衰减、tidy 矛盾检查、索引溢出提示），当前规模 24 个记忆文件 / 44.8 KB、60 个会话 / 8.39 MB 不满足建设阈值 | 实测 §5 + **推算** |
| 6 | `go test ./internal/memory -count=1` → `ok yy/internal/memory 3.799s` | 实测 |

一句话：**yy 的「文件笔记 + 词面检索 + 工作日志 + 来源写闸」已覆盖文章 6/8 类；剩下 2 类（向量、时序图谱）正是 yy 明确不做的方向；真正可借的只有 #3/#7 的细节。**

## §1 文章拆解（推文转写，只归纳不增删）

| # | 架构 | 机制一句话 | 数据流（写 → 读） | 适用场景 | 文章给的权衡 |
|---|---|---|---|---|---|
| 1 | Sliding Window + Summary 滑动窗口+滚动摘要 | 最近 N 轮原文 + 更早聊天的滚动摘要 | 每轮追加缓冲；超阈值把最老片段交小模型压成 Summary → 无条件拼「摘要+最近 N 轮」进 LLM | 单会话客服、Demo、一次性助手、升级基线 | 成本最低、零外部库、延迟稳；但摘要不可逆有损，两三次折叠后精确数字/路径/专有名词/关键约束必丢 |
| 2 | Vector Semantic Memory 向量语义记忆 | 抽关键事实 Embedding 入库，按语义相似度召回 Top-k | 对话结束抽事实 → embedding；提问时相似度 Top-k 注入 Prompt | 个人知识随记、轻量陪伴/问答助手 | 跨会话简单直接；但对精确标识符（人名/项目代号/命令参数/ID）不稳，且不懂时间先后，「新旧打架」 |
| 3 | Hybrid + Temporal Memory 混合检索+时序衰减 | 向量 + BM25 双路（RRF 融合）+ 时间衰减 + 有效状态过滤 | 双路召回融合打分，按时间权重与 active/superseded 状态过滤 | 严肃个人助理、开发助手、企业 Agent | 性价比最高（SQLite FTS5 + 轻量向量索引可本地跑）；但写链要多做冲突检测与过期标记，不能只增不改 |
| 4 | Cognitive 3-Tier Memory 情景/语义/程序 | 按认知科学（CoALA）硬拆三类 | 情景=按时间事件日志可回溯；语义=稳定事实与画像低频变更；程序=工作流/规范/Skills 每次优先加载 | 长期陪伴个人 Agent、越教越顺手的工作流助手 | 解决「规则被聊天记录淹没」；但写入要分类路由，分错层（一次性要求当永久规矩）会让 Agent 死板 |
| 5 | Temporal Knowledge Graph 时序知识图谱 | 对话抽「实体—关系—生效时间」图（Zep/Graphiti 思路） | 离线/异步建图；在线沿关系边多跳遍历并保留变更历史（valid_from/valid_to） | CRM、投研、复杂项目、人脉/组织关系密集 | 跨对话关联推理与时效极强；但实体消歧与图谱增量维护贵，单任务工具不必上 |
| 6 | OS-Style Paged Memory 操作系统式分页 | Core Memory（常驻提示词）+ Archival/Recall（外存），Agent 用工具换入换出（MemGPT/Letta） | Core 小但常驻，可 `memory_replace` 原地改；外存不占 Token，需要时 Agent 主动检索分页调入 | 超长周期常驻 Agent、严控每轮 Token 成本 | 上下文预算极致、核心状态永远在线；但吃主模型工具调用能力，弱模型忘记换出或把 Core 改乱 |
| 7 | Reflective & Consolidating 反思巩固/后台做梦 | 在线轻量记录，后台离线整理：去重、合并、消解矛盾、淘汰流水账 | 用户离线时批处理近期日志，零碎记录压成高置信结论，过时条目归档/删除 | 高频个人 Agent、长期运维助理、自治系统 | 提升信噪比且不拖前台延迟；但需离线调度与 LLM 成本，必须保留原始日志可追溯防误删 |
| 8 | Agentic & Multi-Agent Shared 自主读写+跨 Agent 分层共享 | 不写死「每轮 Top-5」，Agent 自主判断查不查/记不记；多 Agent 分全局共享层与角色私有层 | 三层：全局共享（画像/偏好/规则）/ 工作流·项目层 / 私有层；按需触发（类 Self-RAG），闲聊不查、复杂跨任务多步检索 | 多机器人协作、企业多部门 Agent 平台、中央记忆管家 | 扩展性天花板最高、互通不串味；但权限边界、写冲突裁决、全链路可观测性必须补齐 |

文章「一眼选型」：MVP → #1；单 Agent 上线 → #3+#4；人物/项目关系复杂 → 叠 #5；长期高频几周以上 → 加 #7；多 Agent 协作 → #8 三层 + 自主读写。收尾句：做记忆的本质不是把过去全存下来，而是决定每一刻忘记什么、保留什么、相信哪一版。

## §2 yy 现状逐类对照（代码审读）

| # | 架构 | yy 对应机制（file:line） | 判定 |
|---|---|---|---|
| 1 | 滑动窗口+摘要 | 三层阈值 prune 50% / summary 70% / collapse 90%（`internal/compact/tiers.go:25-31`）；七段 `SummaryPrompt`（`compact.go:40-41`）；硬字面量逐字回填 `identifiersBlock` + `summaryAnchorRules`（`identifiers.go:15,39`、`compact.go:431-432`）；原文归档指针 `<compaction_archives>`（`archive.go:1-4,15-21`）；压缩后重注 `<context>`（`compactrun.go:75`） | **已有**，且比文章多「原文归档 + 逐字回填」 |
| 2 | 向量语义记忆 | 无 embedding / 向量索引 / SQLite 依赖（`go.mod` 无相关项；`memory.go:10` 明写 no database or embedding index needed）；跨会话=Markdown 笔记 + `memory_search` 词面检索（`index.go:90`、`search.go:59-109`：整串命中 +40、IDF 近似加权） | **刻意不做**（2026-12-24 评估：量级不满足；文章自己也列了向量两大短板） |
| 3 | 混合检索+时序 | 词面侧：精确短语 + 词项覆盖 ≥60% + Updated 平局（`search.go:91-118`）；过期/覆盖用三件套替代时间衰减——source 写闸（`source.go:44-56,84`）、覆盖/删除先归档旧版并写 `supersedes` 链（`versions.go:1-6,27`、`Write` `memory.go:303`）、`/memory retire` 90 天进城 `_archive`（`memorycmd.go:342-344`、`retire.go:15-18`）；写链校验硬字面量溯源（`provenance.go:62`）；零注入门（`gate.go:1-4,98-117`、`index.go:134`） | **部分对应**：无向量侧、**无显式时间衰减权重、无 valid_to/有效期字段**；用「来源 + 版本链 + 归档」达成同一目的 |
| 4 | 三分记忆 | 语义=记忆笔记 4 类 user/feedback/project/reference（`memory.go:183`；每域索引 ≤4 KB，`memory.go:44-47`）；情景=任务工作日志 `worklog/YYYY-MM-DD.md` 六字段（`worklog.go:1-10,38,87`）+ 空闲 45 s 自动工作日志（`autoworklog.go:15-27,31`）；程序=skills/commands（`context.go:144-153`）+ 用户/项目 `AGENTS.md`（`context.go:59-61,180-181`） | **已有**（笔记/日志/技能，名字不同） |
| 5 | 时序知识图谱 | 无实体—关系—时间图谱；笔记 frontmatter 仅 source/supersedes/updated（`entry.go:44-64`、`memory.go:58-72`） | **刻意不做**（单用户本地，无多跳关系场景） |
| 6 | OS 分页记忆 | 常驻=首条消息 `<context>` 里的 `<memory>` 块（`context.go:17-35`，≤8 KB/块 `memory.go:48-50`），由零注入门按开题消息过滤（`context.go:166-202`）；外存=笔记 ≤16 KB/条、100 条/域（`memory.go:38-43`），按需 `memory_read`/`memory_search`/`memory_list`（`memorytools.go:98-143`；memory 组 8 工具 `toolsurface/groups.go:75-78`）；worklog 不常驻、按需 `worklog_search`（`worklog.go:5-6`） | **部分对应**：有「常驻索引 + 外存按需」；**无**模型原地 `memory_replace` 的常驻块——索引由 `rebuildIndex` 确定性重建、下次开场再注（`index.go:62`、`context.go:19-22`） |
| 7 | 反思巩固 | `/memory tidy` 单次模型调用合并去重，只送 assistant 笔记（user/tool 不并），校验失败保持原样（`memorycmd.go:179-189,289`）；`/memory retire [days]` 默认 90 天（`memorycmd.go:342-344`）；工作日志超期折叠为月摘要只留标题/决策/死路（`worklog.go:8-10,252-256`），`AppendWorklog` 自动触发（`worklog.go:134`）；覆盖/删除先归档旧版（`versions.go:1-6`） | **已有**，但全部是命令触发或写入副作用，**无后台定时/离线巩固调度**；无专用于「消解矛盾」的提示段 |
| 8 | 自主读写+多 Agent 共享 | 分层=global / project（无项目时按 git root 或 default workspace 共享作用域，`context.go:117-140`、`chatworkspace.go:215`；worktree 共享项目记忆 `context.go:37-46`）；多 Agent=researcher/verifier 只读记忆（`orchestrator/role.go:30-50`、工具池交集 `research.go:55-68`），synthesizer 无工具（`role.go:51-56`）；写=只有主 Agent，source 默认 assistant、user 不可由模型写（`source.go:58-62`）；无「角色私有层」 | **部分对应**：防串味靠只读角色 + 全局/项目两层；无 per-agent 私有草稿层、无多写者冲突裁决（单进程单写者，文件覆盖语义） |

## §3 文章论断 × yy 是否已回应

| 文章论断 | yy 的回应（file:line） | 判定 |
|---|---|---|
| #1 摘要两三次折叠后精确数字/路径/专有名词几乎一定丢 | identifiers 逐字回填 + 锚点规则（`compact/identifiers.go:15-39`、`compact.go:431-432`）+ 归档指针可回查原文（`compact/archive.go:1-4,15-21`） | **已回应**（非零损失，但原文在归档可查） |
| #2 纯向量对精确标识符召回不稳 | yy 是纯词面：整串命中额外 +40，命中名称再 +20（`memory/search.go:99-104`），硬标识正是强项 | 方向与文章相反、结果一致 |
| #2/#3 向量不懂时间先后，新旧打架 | 同分按 `Updated` 降序（`memory/search.go:110-118`、`memory/gate.go:146-154`）+ source 写闸 + supersede 版本链 | **已回应**（无衰减权重） |
| #7 记忆库熵增，需要巩固且保留原始日志 | tidy 只并 assistant 笔记 + 版本归档 + retire + 月摘要折叠；但无自动触发 | **部分** |
| #8 权限边界与写冲突治理 | 单写者 + 只读子代理；无并发多 Agent 写记忆 | 当前**不适用** |

## §4 可借 / 不借（与 yy 对照）

| 候选 | 内容（落点） | 价值判断 | 建议 |
|---|---|---|---|
| P2-1 显式时间衰减 | `memory/search.go:36-48` 词项打分后，对 `Updated` 加递减权重（现在只在同分时比较 `search.go:110-118`） | 24 条笔记 / 44.8 KB 规模下收益很小；文章也没给衰减公式 | 先加 A/B 单测量化，不先改默认 |
| P2-2 tidy 矛盾检查 | `/memory tidy` 提示（`memorycmd.go:179-184`）增加「同一偏好的前后矛盾、重复条目」检查项，输出仍走 `parseTidyReply` | 文章 #7 把「消解矛盾」列为核心动作，yy 只合并去重；改动小（提示词 + 单测） | 值得做，估 20–40 行 |
| P2-3 巩固可操作提示 | 索引溢出已有 `showing N of M`（`memory/index.go:79-81`）；接近 `MaxEntries=100` 写失败会报错（`memory.go:43,331-332`）——在报错/状态里加「运行 /memory tidy 或 /memory retire」指引 | 学习 #7「后台巩固」但不加调度器与额外 LLM 成本，走确定性提示（同 MEM-05 路线） | 值得做，最小 |
| 不做：向量库/embedding（#2） | 需外部模型 + 索引运维；yy 刻意非目标向量库记忆；文章自列两大短板 | 不做 | 维持 2026-12-24 评估 |
| 不做：SQLite FTS5（#3 建议） | yy 纯 stdlib + 人可读可手改的 Markdown 笔记是产品约束 | 不做 | 触发阈值（>50 MB 或 >1000 会话）前不立项 |
| 不做：时序知识图谱（#5） | 实体消歧、增量维护贵；yy 无 CRM/投研类多跳关系场景 | 不做 | — |
| 不做：`memory_replace` 常驻 Core Memory（#6） | 文章自指弱模型会忘记换出/改乱；yy 用确定性门控注入；要做需 pinned 语义 + 并发写锁 | 不做 | — |
| 不做：后台定时 LLM 巩固（#7 Dreaming） | 无调度器、额外模型成本；tidy/retire/月折叠已覆盖数据生命周期 | 不做 | — |
| 不做：角色私有层（#8） | 只读子代理无状态，加了即引入生命周期与清理 | 不做 | — |

## §5 本机实测（2026-12-27，Windows 10）

| 项目 | 命令 / 结果 |
|---|---|
| 推文抓取 | FxTwitter v2 `https://api.fxtwitter.com/2/status/2137083816779092068`（curl.exe + 非空 UA）→ 200 / 32,174 B；`status.text` 只有 article 链接；`article.content.blocks` 84 块 = header-one 3 / header-two 8 / blockquote 8 / unordered-list-item 34 / unstyled 23 / atomic 8；文字 4,497 字符（含 8 个空格占位，非空 4,481） |
| 配图 | 封面 1 张 2000x800（`pbs.twimg.com/media/HahyNYQaEAApe0d.jpg`）；正文 8 张 `ApiGif`（预览 1000x600，仅 `video/mp4` 变体 `video.twimg.com/tweet_video/*.mp4`，无静态大图），按序对应第 1..8 节 |
| 归档校验 | `tweets/2137083816779092068/2137083816779092068.md` 正文与 API 文本逐字比对 `equal=True`，4,481 字符 |
| 本机 yy 数据 | `~/.yy/memories`：24 个 `.md` / 44,823 B（global 9 / projects 8 / worklog 7；去掉 3 个 `MEMORY.md` 索引后 21 个文件 / 42,796 B）；`~/.yy/sessions`：60 个目录 / 8,789,023 B（≈8.39 MB） |
| yy 单测 | `go test ./internal/memory -count=1` → `ok yy/internal/memory 3.799s` |
| 副作用 | 未改 yy 生产代码；仅新增 `tweets/` 归档、本报告及 `docs` 登记 |

## §6 未验证事项

1. 未下载/查看 8 张动图的画面内容（只用 API 元数据），归档里的 `![图N]` 不含图意。
2. 文章未给出 CoALA / MemGPT / Letta / Zep / Graphiti / Generative Agents / Self-RAG 的出处链接；本报告未逐篇复核这些原始主张，只按文章转述。
3. 文章「生产环境性价比最高」「几乎所有严肃落地」等为作者判断，无基准/样本支撑，本报告也未找到作者公开数据。
4. 未在更大记忆量上实测时间衰减的收益（本机仅 21 个笔记文件）；P2-1 的收益为**推算**。
5. 引用的 yy file:line 以当前工作树为准（HEAD `6a03ae9` + 未提交改动）；未核对未提交改动是否改变这些行号。
6. 未实测 tidy 在 20+ 条 assistant 笔记时的矛盾消解效果（现有覆盖仅 `TestMemoryTidyMergesWithOneModelCall` 的测试桩路径，`memory_flow_test.go:432`）。

## §7 下一步（回数字继续）

1. 出一页「文章 8 类 × yy 机制」对照速查表（只提炼 §2，供设计评审，不改码）。
2. 做 P2-2：给 `/memory tidy` 提示加「重复/矛盾偏好」检查项 + 单测（估 20–40 行）。
3. 做 P2-3：索引溢出（`showing N of M`）与 `MaxEntries` 报错处补 `/memory tidy`、`/memory retire` 可操作提示。
4. 做 P2-1 的 A/B 探针：在 `internal/memory` 加测试对比「同分旧笔记 vs 低分新笔记」的排序，量化是否需要显式时间衰减。
5. 不需要做：为 #2/#3/#5/#6/#7/#8 引入向量库、SQLite FTS5、时序图谱、`memory_replace` 常驻块、后台定时巩固、角色私有层（登记不做即可）。
