# Agent 记忆与上下文：GitHub 优质仓库调研

> 调研时间：2026-12-17
> 取证方式：GitHub Search API + Repos API + `git/trees?recursive=1` 文件树统计
> 证据等级：【API】= GitHub API 实测数字；【README】= 仓库自述；【论文】= 有 arXiv/会议论文；【推断】= 我的判断；【未读源码】= 机制描述依据文档，未逐行核对

---

## 0. 结论先行

### 如果只记六个名字

| 场景 | 选它 | 一句话理由 |
|---|---|---|
| 要一个通用、生态最全的记忆层 | **mem0ai/mem0** | Python+TS 双 SDK、364 个文档文件、334 个测试文件，集成面最广【API】 |
| 记忆需要"随时间变化"（事实会过期） | **getzep/graphiti** | 双时态（bi-temporal）知识图谱，有论文 + CI（lint/test/pyright）【API+论文】 |
| 要"数据进 → 图+向量出"的完整管线 | **topoteretes/cognee** | ECL 管线，4,045 个 py / 2,066 个测试文件，工程密度最高之一【API】 |
| 想让 agent **自己编辑记忆** | **letta-ai/letta-code** | MemGPT 血统；注意：25.7k star 的 `letta-ai/letta` 已是空壳，源码在 `letta-code`【API】 |
| 桌面/本地 agent，要"文件即真相" | **tigerless-labs/agent-memory** 或 **zilliztech/memsearch** | Markdown 作为 source of truth + 本地检索，Claude Code / Codex 共用一个库【README】 |
| 只想要 Go、能嵌进二进制 | **alash3al/stash** | Go + Postgres，episodes/facts/working context，自带 MCP server【API】 |

### 三个必须先说的坑

1. **`letta-ai/letta`（25,753 stars）已经不是源码仓库**——只剩 12 个文件、7 个 md，README 指向 `letta-ai/letta-code`（TypeScript，4,019 stars，2026-12-17 仍在提交）。按 star 搜到它并 clone，会得到一份"导航页"。【API】
2. **2026 年的 star 数普遍虚高，不能当质量指标**：`hindsightai/hindsight` 建仓 2025-10 就 74,289 stars，`volcengine/OpenViking` 建仓 2026-01 就 43,789 stars，README 里带 star-history / trendshift 徽章与 "Star this repo" 号召。【API+README】热度是真，但**选型要看测试密度、CI、许可、最近提交**。
3. **许可分三档**：MIT/Apache-2.0 可放心；`OpenViking` 是 **AGPL-3.0**（网络服务也要开源）；`TencentDB-Agent-Memory` 是 **NOASSERTION/Other**（商用需法务）。【API】

---

## 1. 筛选口径

按 star 排序会得到两类噪声：**"agent harness"被误标成 memory**（如 `affaan-m/ECC` 324k stars，主业是 harness 优化），以及**教程/清单**混进"记忆系统"。所以本次用四个可核验信号：

| 信号 | 取法 | 作用 |
|---|---|---|
| 活跃度 | `pushed_at` 是否在 30 天内 | 排除停滞项目 |
| 工程密度 | 文件树里 `tests/` 与 `docs/` 占比 | 区分"有测试的库"与"演示仓库" |
| 许可 | `license.spdx_id` | 商用可行性 |
| 可解释性 | 是否有论文 / CI / 结构化文档 | 判断是否只是营销 |

实测结果（`git/trees?recursive=1`，`tests` 含 fixtures 会偏高，仅作相对比较）：

| 仓库 | 文件数 | py | go | ts | tests | docs | md |
|---|---:|---:|---:|---:|---:|---:|---:|
| topoteretes/cognee | 5,751 | 4,045 | 0 | 800 | 2,066 | 20 | 171 |
| volcengine/OpenViking | 10,020 | 2,415 | 23 | 3,056 | 2,242 | 1,047 | 714 |
| hindsightai/hindsight | 5,918 | 2,347 | 343 | 864 | 1,590 | 0 | 874 |
| mem0ai/mem0 | 1,843 | 421 | 0 | 593 | 334 | 364 | 138 |
| EverMind-AI/EverOS | 1,426 | 1,142 | 0 | 27 | 696 | 30 | 83 |
| getzep/graphiti | 477 | 356 | 0 | 0 | 138 | 0 | 40 |
| memvid/memvid | 217 | 0 | 0 | 0 | 14 | 15 | 29 |
| letta-ai/letta | **12** | 0 | 0 | 0 | 0 | 0 | 7 |

> 读法：`graphiti` 是"小而密"（356 py / 138 test ≈ 39% 测试占比），适合读源码；`cognee`/`OpenViking` 是"大而全"，适合当产品底座；`letta` 的 12 个文件是迁移信号，不是工程信号。

---

## 2. 分类清单

### 2.1 通用记忆运行时（生产取向）

#### ① mem0ai/mem0 — 70,615★ / Python+TS / Apache-2.0 / 2026-12-16
- **机制**【README+推断】：LLM 抽取事实 → 与既有记忆比对 → 产出 `ADD / UPDATE / DELETE / NOOP` 决策 → 写入向量库（可叠加图存储）。支持 user / session / agent 多级作用域。
- **工程信号**【API】：1,843 文件、421 py + 593 ts（双 SDK）、334 tests、**364 docs**、138 md。文档体量是全清单最大的一档。
- **适合**：要"drop-in"接进现有应用、不想自己设计记忆 schema。
- **注意**：核心价值在"抽取与去重策略"，不在存储；托管版与 OSS 版能力有差异，需读 self-hosted 文档。

#### ② getzep/graphiti — 33,630★ / Python / Apache-2.0 / 2026-12-16
- **机制**【README+论文 arXiv 2501.13956】：**双时态知识图谱**——事件时间（`valid_at`/`invalid_at`）与摄入时间分开记录，新 episode 到来时增量抽取实体/关系并让旧事实"失效"而不是删除；检索走语义 + BM25 + 图遍历混合。
- **工程信号**【API】：477 文件、356 py、138 tests，README 带 lint / unit tests / pyright 三个 CI badge。
- **适合**：事实会随时间变化的场景（用户职位、项目状态、价格）。
- **注意**：Zep 是商业公司，`getzep/zep`（5,049★）只是 examples/integrations，**核心引擎是 Graphiti**——别 clone 错。

#### ③ topoteretes/cognee — 34,050★ / Python / Apache-2.0 / 2026-12-17
- **机制**【README】：ECL 管线（Extract → Cognify → Load），把原始数据变成"图 + 向量"的混合记忆，可换图库/向量库后端。
- **工程信号**【API】：4,045 py、2,066 tests、800 ts（含 UI/TS 侧），是清单里**代码量最大**的。
- **适合**：要把一堆异构文档变成可查询记忆，且愿意接受"管线式"而不是"API 式"。

#### ④ MemTensor/MemOS — 12,662★ / TypeScript / Apache-2.0 / 2026-12-17
- **机制**【README】：MemCube（参数化记忆 / 激活记忆 / 明文记忆）+ 记忆调度，强调"跨任务技能复用"。
- **工程信号**【API】：2025-07 建仓，活跃。
- **注意**：README 的 "35.24% token savings" 是**自述指标，未独立复现**【自述】。学术味重，适合读设计而非直接上生产。

#### ⑤ volcengine/OpenViking — 43,789★ / Python+TS / **AGPL-3.0** / 2026-12-17
- **机制**【README】：自称 "Context Database"，把 Agent Memory、知识 RAG、Skills 统一到一个上下文数据库。
- **工程信号**【API】：10,020 文件、1,047 docs、714 md——文档量最大。
- **注意**：**AGPL-3.0**，如果你要做 SaaS 或闭源分发，法务先过一遍。star 增速异常（2026-01 建仓）。

#### ⑥ MemMachine/MemMachine — 3,107★ / Python / Apache-2.0 / 2026-12-17
- **机制**【README】：通用记忆层，强调"可扩展、可互操作"的存储与检索抽象。
- **适合**：想要比 mem0 更"薄"的抽象层，自己接后端。

### 2.2 本地/文件优先（最适合桌面 agent）

这一类的共同点：**Markdown 或单文件是真相源，向量库只是索引**。对"用户拥有数据"的桌面产品，这比托管服务更合适。

| 仓库 | ★ | 语言/许可 | 机制要点 | 适合 |
|---|---:|---|---|---|
| **tigerless-labs/agent-memory** | 3,068 | Python / MIT | Markdown 为 source of truth；本地排序检索；独立 "sleep-time Manage" 层做整理；Claude Code 与 Codex 共用一个库；无需 API key【README】 | 桌面 agent 的长期记忆 |
| **zilliztech/memsearch** | 3,074 | Python / MIT | Markdown + Milvus；面向 Claude Code / Codex / DSH 的统一记忆层【README】 | 已有 Milvus 的团队 |
| **EverMind-AI/EverOS** | 14,108 | Python / Apache-2.0 | local-first、Markdown-native、自称跨应用自演化【README】；1,142 py / 696 tests【API】 | 想要"可移植记忆" |
| **alash3al/stash** | 773 | **Go** / Apache-2.0 | episodes + facts + working context 存 Postgres；单二进制；自带 MCP server【README】 | **Go 项目直接嵌** |
| **memvid/memvid** | 17,461 | **Rust** / Apache-2.0 | 单文件记忆层，宣称替代复杂 RAG 管线；158 个 `.rs`【API】 | 要"一个文件带走记忆" |
| **doobidoo/mcp-memory-service** | 2,215 | Python / Apache-2.0 | REST + 知识图谱 + 自动 consolidation；面向 LangGraph/CrewAI/AutoGen/Claude【README】 | MCP 生态接入 |

### 2.3 上下文工程：方法论与压缩工具

注意：这一节大多**不是记忆存储**，而是"怎么把正确的信息放进窗口"。混为一谈是常见错误。

| 仓库 | ★ | 类型 | 价值 |
|---|---:|---|---|
| **coleam00/context-engineering-intro** | 13,936 | 教程/模板 | 把 context engineering 落成一套可抄的目录与提示结构；以 Claude Code 为中心【README】 |
| **jasontang-ai/Context-Engineering** | 9,332 | 手册 | 第一性原理讲"上下文设计/编排/优化"，引 Karpathy 的定义【README】 |
| **muratcankoylan/Agent-Skills-for-Context-Engineering** | 18,536 | Skills 集合 | 以 Agent Skills 形式给出上下文管理、多 agent 架构的可执行片段【README】 |
| **Compresr-ai/Context-Gateway** | 648 | **Go** / Apache-2.0 | 一个"agentic proxy"，套在任意 agent 前面做历史压缩与上下文优化【README】 | 
| **alexgreensh/token-optimizer** | 3,353 | 工具 | 找"幽灵 token"、诊断压缩后质量衰减【README】 |
| **fudan-generative-vision/Remory** | 1,565 | 研究 | 用"残差记忆"做上下文压缩（论文配套）【论文】 |

> 判断：**Context-Gateway 是这一节里唯一对 Go 后端有直接参考价值的**——它验证了"压缩可以放在代理层，而不必改 agent 本体"。

### 2.4 综述 / 评测 / 研究

| 仓库 | ★ | 类型 | 用途 |
|---|---:|---|---|
| **IAAR-Shanghai/Awesome-AI-Memory** | 1,341 | 综述 | 覆盖长期记忆、推理、检索、memory-native 系统设计；中英双语【README】 |
| **TeleAI-UAGI/Awesome-Agent-Memory** | 761 | 综述 | 系统/benchmark/论文索引，偏学术【README】 |
| **OSU-NLP-Group/HippoRAG** | 4,193 | 研究（NeurIPS'24） | 海马体启发的 RAG：知识图谱 + Personalized PageRank，做多跳记忆【论文】 |
| **agiresearch/A-mem** | 1,243 | 研究 | Agentic Memory：让 agent 自己组织记忆网络【论文】 |
| **TIMAN-group/PlugMem** | 313 | 研究（ICML'26） | 即插即用长期记忆【论文】 |
| **wangyu-ustc/MemoryLLM** | 332 | 研究（ICML'24） | 把记忆做进模型参数（自更新）【论文】 |

### 2.5 知识图谱 / 代码记忆（相邻但不同）

| 仓库 | ★ | 说明 |
|---|---:|---|
| **DeusData/codebase-memory-mcp** | 50,102 | 代码/文档/基础设施的持久图 + MCP 工具；解决"agent 记住代码库结构"【README】 |
| **iwe-org/iwe** | 1,888 | Markdown 知识图谱 + LSP + CLI/MCP 记忆，Rust【README】 |
| **memgraph/memgraph** | 4,707 | 内存图数据库（Cypher），常被当作记忆的存储底座【README】 |
| **TencentCloud/TencentDB-Agent-Memory** | 31,529 | 团队级记忆中枢（Chat Memory / Skill / LLM-Wiki / Code-Graph）；**许可 NOASSERTION**，商用需确认【API】 |

---

## 3. 横向对比（选型用）

| 仓库 | 语言 | 许可 | ★ | 最近提交 | 测试文件 | 一句话定位 | 主要代价 |
|---|---|---|---:|---|---:|---|---|
| mem0 | Py+TS | Apache-2.0 | 70.6k | 12-16 | 334 | 通用记忆层，生态最全 | 托管/OSS 能力差异 |
| Graphiti | Py | Apache-2.0 | 33.6k | 12-16 | 138 | 双时态图记忆 | 依赖图库，写入成本高 |
| cognee | Py | Apache-2.0 | 34.1k | 12-17 | 2,066 | ECL 数据→图+向量 | 管线重，学习曲线陡 |
| Letta(code) | TS | Apache-2.0 | 4.0k | 12-17 | - | 自编辑记忆的 agent 运行时 | 旧仓已空，文档易走错 |
| MemOS | TS | Apache-2.0 | 12.7k | 12-17 | - | 记忆 OS / MemCube | 学术味，指标自述 |
| OpenViking | Py+TS | **AGPL-3.0** | 43.8k | 12-17 | 2,242 | 上下文数据库 | 许可 + 体量 |
| agent-memory | Py | MIT | 3.1k | 12-16 | - | Markdown 记忆 + 睡眠整理 | 新，生态小 |
| memsearch | Py | MIT | 3.1k | 12-11 | - | Markdown + Milvus | 绑 Milvus |
| EverOS | Py | Apache-2.0 | 14.1k | 12-16 | 696 | 可移植本地记忆 | 概念多 |
| stash | **Go** | Apache-2.0 | 773 | 11-28 | - | Postgres 记忆 + MCP | 需 Postgres |
| memvid | Rust | Apache-2.0 | 17.5k | 07-14 | 14 | 单文件记忆 | 5 个月未更新 |
| Context-Gateway | **Go** | Apache-2.0 | 648 | 10-21 | - | 压缩代理 | 项目小，需自评 |

> 注意 `memvid` 的 `pushed_at` 是 2026-07-14，**已 5 个月未更新**——活跃度不达标，只适合读设计。

---

## 4. 六个仓库的机制要点（读源码前先看这段）

### 4.1 mem0：把"记忆"变成一次 LLM 决策

```
对话 → LLM 抽取候选事实 → 检索相似记忆 → LLM 判定 ADD/UPDATE/DELETE/NOOP → 写入 vector(+graph)
```
关键设计不在存储，而在**判定函数**：同一句话在不同上下文里可能是"新增"也可能是"修正"。读码入口应找 `memory` 的 add/update 逻辑，而不是向量库适配层。【README+推断，未读源码】

### 4.2 Graphiti：记忆的"有效期"是一等公民

- 每条边带 `valid_at / invalid_at`（事件时间）与 `created_at`（摄入时间）；
- 新信息到来时，旧事实被**标记失效**而不是删除；
- 查询时可以问"在 2026-03 这一刻，这个事实成立吗"。
这对"用户换工作/项目改状态"这类场景是决定性的。【README+论文，未读源码】

### 4.3 cognee：ECL 三段式

`Extract`（抽取）→ `Cognify`（建图/建向量）→ `Load`（写入）。它的卖点是"换后端不改管线"，代价是你要接受它的数据模型。【README，未读源码】

### 4.4 Letta：agent 自己编辑记忆（MemGPT 血统）

- **core memory**：常驻上下文、agent 可读写；
- **archival memory**：外部存储，按需检索；
- **recall memory**：历史消息。
关键机制是 **self-editing**：agent 通过工具调用修改自己的 core memory，而不是由外部框架决定"什么该记"。【README+论文，未读源码】

### 4.5 agent-memory：把"整理"做成独立阶段

它把记忆分成"写入 / 检索 / **sleep-time Manage**"三段，最后一段在空闲时做去重、合并、摘要。这个思路比"边聊边整理"更可控，也更省在线延迟。【README，未读源码】

### 4.6 stash：Go 侧最接近"可直接用"的形态

`episodes`（原始片段）+ `facts`（抽取后的事实）+ `working context`（当前工作集），全部落 Postgres；自带 MCP server 与单二进制部署。对 yy 这种 Go 桌面应用，"sidecar 进程 + Postgres/SQLite" 的形态比嵌 Python 现实得多。【README，未读源码】

---

## 5. 按场景选型

| 你的情况 | 推荐 | 理由 |
|---|---|---|
| Python 服务、要最快接上 | mem0 | SDK 成熟、文档 364 个文件 |
| 事实会过期、要可追溯 | Graphiti | 双时态是刚需时无可替代 |
| 一堆文档要变可查询记忆 | cognee | ECL 管线省掉自己拼图 |
| 要 agent 自主管理记忆 | Letta(code) | self-editing 是其核心命题 |
| 桌面/本地、数据归用户 | agent-memory / memsearch / EverOS | Markdown 为真相源，可离线 |
| **Go 单体、要单二进制** | **stash**（读码/直接用） | 唯一 Go + Postgres + MCP 的完整形态 |
| 只想给现有 agent 加"压缩" | Context-Gateway | 代理层方案，不改 agent |
| 做研究/评测 | Awesome-AI-Memory + HippoRAG/A-Mem | 先看地图再看实现 |

---

## 6. 对 yy 的三条具体建议

1. **不要让 yy 直接嵌 Python 记忆库**。可行形态是"Go 内嵌 stash 的核心表结构（episodes/facts/working）"或"本地 sidecar + HTTP/MCP"。理由：yy 是单二进制桌面应用，Python 运行时会把安装包和签名更新复杂度拉高一个量级。

2. **上下文压缩抄 Context-Gateway 的"代理层"思路，而不是抄某个压缩算法**。在模型调用前拦截历史、按预算重写，比在每个工具里手写截断更可控——这和 yy 现有 `internal/app` 的"每轮拼上下文"是同一层，改造成本最低。

3. **记忆的"整理"必须离线化**（agent-memory 的 sleep-time Manage）。在线只做"写入 + 检索"，去重/合并/摘要放到空闲或会话结束时。否则每轮对话都要多一次 LLM 调用，桌面场景的延迟和成本都吃不消。

---

## 7. 风险与未验证项

| # | 项 | 说明 |
|---|---|---|
| 1 | **star 通胀** | 2026 年多个仓库一年内 4–7 万 star，README 带 star-history/trendshift 徽章与求 star 文案；本报告只用它做"热度"参考，选型依据是活跃度/测试/许可 |
| 2 | **benchmark 多为自建** | mem0、Hindsight、MemOS 的对比数字来自各自 README 或自建榜单，**未独立复现** |
| 3 | **机制描述未逐行核对源码** | §4 全部基于 README/论文，未 clone 阅读实现；若要做技术选型，应按 §8 的顺序读码 |
| 4 | **tests 计数含 fixtures** | `git/trees` 统计的 tests 是路径匹配，测试数据文件也被计入，比例仅作相对参考 |
| 5 | **许可风险** | OpenViking（AGPL-3.0）、TencentDB-Agent-Memory（NOASSERTION）商用前需法务 |
| 6 | **Letta 仓库迁移** | 旧仓 `letta-ai/letta` 已是导航页；引用 star 数会严重误导 |
| 7 | **memvid 停滞** | 最近提交 2026-07-14，5 个月无更新 |
| 8 | **未做本地实测** | 本次未 clone/安装任何仓库，也未跑其测试或 benchmark |

---

## 8. 如果只读三个，按这个顺序

| 顺序 | 仓库 | 读什么 | 为什么 |
|---|---|---|---|
| 1 | **getzep/graphiti** | 356 py / 138 test，先看 episode 摄入与 `valid_at/invalid_at` 的处理 | 最小、最密、有论文，能一次看懂"时序记忆" |
| 2 | **mem0ai/mem0** | 找 add/update 的判定逻辑，不看向量库适配 | 看懂"记忆写入是一次决策"这个核心 |
| 3 | **alash3al/stash** | 表结构 + MCP server | 直接对应 Go 侧的落地形态 |

---

## 附录：证据索引

| 结论 | 来源 |
|---|---|
| star / 许可 / 语言 / 最近提交 | GitHub Repos API，2026-12-17 快照 |
| 文件数 / py / go / ts / tests / docs | `api.github.com/repos/{r}/git/trees/HEAD?recursive=1` |
| Letta 迁移 | `letta-ai/letta` README 首段指向 `letta-ai/letta-code`；旧仓 12 blobs |
| Graphiti 论文 | arXiv 2501.13956（README 徽章） |
| Hindsight 论文 | arXiv 2512.12818（README 徽章） |
| memvid 语言 | 文件树 `.rs` 158 个 |
| OpenViking 许可 | Repos API `license.spdx_id = AGPL-3.0` |
| TencentDB 许可 | `license.name = Other`，`spdx_id = NOASSERTION` |
| memOS 35.24% | 仓库 description 自述 |

---

## 附录 B：Claude Code 官方 memory 文档要点

> 来源：`https://code.claude.com/docs/en/memory`（Markdown 源，2026-12-17 抓取，684 行）
> 定位：上文盘点的是"第三方记忆库"，本附录补上"一线产品自己怎么做记忆"的官方口径。
> 说明：原「附录：证据索引」视为附录 A，编号沿用；正文未改动。
> 证据等级：本节全部为【官方文档】，行号指 `memory.md` 的行号。

### B.1 官方只承认两种跨会话载体

官方把"跨会话记忆"拆成**人写的**和**模型写的**两类，并给了明确的职责边界（`memory.md:30-41`）：

| | CLAUDE.md / AGENTS.md | Auto memory |
|---|---|---|
| 谁写 | 你 | Claude |
| 内容 | 指令与规则 | 学到的偏好与模式 |
| 作用域 | 项目 / 用户 / 组织 | 每仓库一份，**worktree 共享** |
| 何时进入上下文 | 每个会话 | 开启时，**只加载 MEMORY.md 的前 200 行或 25 KB** |
| 用来装什么 | 编码规范、工作流、架构 | 你的偏好、你给的纠正、代码里推不出来的项目背景 |

一句话：**"该做什么"写 CLAUDE.md，"我学到什么"进 auto memory**（`memory.md:32`）。

### B.2 CLAUDE.md 的四个层级与加载顺序

按"从宽到窄"加载，越具体越靠后（`memory.md:63-72`）：

| 优先级 | 位置 | 共享范围 |
|---|---|---|
| 1（最先） | Managed policy：`C:\Program Files\ClaudeCode\CLAUDE.md`（Win）/ `/etc/claude-code/CLAUDE.md`（Linux）/ `/Library/Application Support/ClaudeCode/CLAUDE.md`（macOS） | 全组织 |
| 2 | 用户级：`~/.claude/CLAUDE.md`（或 `CLAUDE_CONFIG_DIR` 下） | 只你 |
| 3 | 项目级：`./CLAUDE.md` 或 `./.claude/CLAUDE.md` | 团队（进版本库） |
| 4（最后） | 本地：`./CLAUDE.local.md`（应进 `.gitignore`） | 只你，当前项目 |

- 工作目录**之上**的 CLAUDE.md 在启动时加载；**子目录**里的按需加载（`memory.md:72`）。
- 支持 `@path/to/file` 导入，最多 4 跳；**导入不减少上下文开销**，因为被导入文件与被导入者一起加载（`memory.md:112-114, 98`）。
- Windows 上导入路径必须用正斜杠，反斜杠会静默不加载（`memory.md:118`）。

### B.3 三处硬限制与退化行为（本节最值得抄）

这是官方文档里最像"工程规格"的部分——不是建议，是**超限后会怎样**：

| 对象 | 限制 | 超限后的行为 | 出处 |
|---|---|---|---|
| CLAUDE.md | 目标 < 200 行；**> 4 MiB 直接跳过** | 文件不生效 | `memory.md:98, 574, 641` |
| 按需加载的文件（子目录 CLAUDE.md、rules、`@path` 导入） | 200K 窗口 **40,000 字符**；1M 窗口 **200,000**（Opus/Sonnet 4.6）、**150,000**（后续模型） | **只注入开头**，结尾附一句"用 Read 工具读剩余"；模型没读之前，后面的指令不在上下文里 | `memory.md:653-669` |
| `MEMORY.md`（auto memory 索引） | 前 **200 行或 25 KB**，先到者为准 | 写入仍成功，但下次加载**丢弃超出部分**；系统会先提醒模型精简索引 | `memory.md:39, 568-570` |

工程含义：**"截断而不报错"是这类系统的默认行为**。如果你自己实现记忆层，必须像官方这样给出"截断点 + 提示模型去读全文"，否则记忆会静默丢失。

### B.4 auto memory 的实现细节（可直接照搬的形态）

存储（`memory.md:552-560`）：

```
~/.claude/projects/<project>/memory/
├── MEMORY.md            # 索引，一行一条，会话启动时加载
├── user_role.md         # 一条记忆一个文件
├── feedback_testing.md
└── ...
```

关键规则：

| 规则 | 内容 | 出处 |
|---|---|---|
| 归类 | 每条记忆在 frontmatter 里带 `type`：`user` / `feedback` / `project` / `reference` | `memory.md:500-505` |
| 不记什么 | 能从代码库推导的（架构、路径、调试修复）；CLAUDE.md 已经写过的 | `memory.md:507` |
| 写入时机 | 不是每轮都写，由模型判断"未来会不会用到" | `memory.md:509` |
| 索引瘦身 | `MEMORY.md` 逼近上限时提醒模型"一条一行、细节移到 topic 文件、合并或删除过期条目" | `memory.md:570` |
| 时间戳 | 记忆文件带 frontmatter 时，自动写入 `modified`（ISO 8601），让"这条事实有多新"可见 | `memory.md:580` |
| 保留期 | 会话 transcript 到期会被清理，**memory 目录被排除在清理之外** | `memory.md:564` |
| 关闭 | `autoMemoryEnabled`（用户/项目设置）或 `CLAUDE_CODE_DISABLE_AUTO_MEMORY=1` | `memory.md:515-532` |
| 按需读 | topic 文件**启动时不加载**，由模型用普通文件工具按需读 | `memory.md:576` |

> 对照上文 §2.2：`tigerless-labs/agent-memory` 与 `zilliztech/memsearch` 的 "Markdown 为真相源 + 索引 + 按需检索" 与官方形态**同构**；差别是官方**没有独立的 sleep-time 整理阶段**，整理发生在写入时的"提醒瘦身"，而 agent-memory 把它拆成离线阶段。两种取舍：官方省一次模型调用，agent-memory 换来更干净的索引。

### B.5 AGENTS.md 的四个坑

官方现在原生读 `AGENTS.md`（需 v2.1.277+），但默认规则很容易踩（`memory.md:376-404`）：

| 你的仓库有 | Claude 实际读什么 |
|---|---|
| 只有 `AGENTS.md` | 读 `AGENTS.md` |
| `AGENTS.md` + 任意 `CLAUDE.md`/`.claude/CLAUDE.md`/`CLAUDE.local.md`（含上层目录） | **只读 CLAUDE.md**，不读 AGENTS.md |
| `CLAUDE.md` 里 `@AGENTS.md` 导入 | 读 CLAUDE.md，AGENTS.md 通过导入进来 |

四个坑：
1. **`CLAUDE.local.md` 也算"有 CLAUDE.md"**，加一个本地文件就会让 `AGENTS.md` 静默失效（`memory.md:404`）；
2. 想两者都读，要把 **Project instructions** 设为 `claude-md-and-agents-md`（`memory.md:413`）；
3. `AGENTS.local.md`、`AGENTS.override.md`、`.agents/` 目录**不会被读**（`memory.md:400`）；
4. 以前用 `SessionStart` hook 打印 AGENTS.md 的，原生支持后要删掉，否则上下文里有两份（`memory.md:459`）。

### B.6 `/compact` 之后什么会活下来

这是"上下文 vs 记忆"的分界线（`memory.md:671-675`）：

| 内容 | compact 后 |
|---|---|
| 项目根 `CLAUDE.md` | **活**——从磁盘重读并重新注入 |
| 子目录嵌套 `CLAUDE.md`、`paths:` 规则 | 需要重新匹配文件才再加载 |
| 只在对话里说过的指令 | **丢**——没写进文件就不存在 |

官方的结论很直接：**"把只在对话里给过的指令写进 CLAUDE.md，它才会持久"**（`memory.md:675`）。

### B.7 与本报告正文的五条对照

| # | 官方口径 | 对正文的影响 |
|---|---|---|
| 1 | **CLAUDE.md 不是强制配置**，它作为 user message 注入在 system prompt 之后；要强制就用 `PreToolUse` hook（`memory.md:44, 600, 613`） | 解释了为什么"写 MUST 也会被忽略"；也印证前一份 `claude-code-best-practice` 报告里"规则靠自觉"的判断 |
| 2 | 官方记忆 = 文件 + 索引 + 按需读 + 截断提示 | 与 §2.2 的 Markdown-native 阵营同构；**"文件即真相源"不是小众做法，是一线产品的默认** |
| 3 | 官方**没有**向量检索也**没有**图记忆 | 说明"记忆"未必需要 RAG；对 yy 这种桌面应用，先用文件+索引足够，向量/图是规模化后的优化 |
| 4 | 三处硬限制都是"截断不报错" | 自研记忆层必须显式处理超限，否则静默丢数据 |
| 5 | `InstructionsLoaded` hook 可记录"哪个文件何时为何被加载" | 这是排查"规则没生效"的最低成本手段，yy 可直接借鉴为事件 |

### B.8 可直接抄的三条

1. **索引 + 分片**：`MEMORY.md` 只放一行一条的索引，细节进 topic 文件，启动只读索引。成本恒定，容量近无限。
2. **写入即带时间戳**：`modified` 让"这条记忆是否过期"可判断——比任何"记忆重要度打分"都便宜。
3. **截断即提示**：超限时不是丢弃，而是"只给开头 + 告诉模型用工具读剩余"。模型有补救路径，系统不静默失败。