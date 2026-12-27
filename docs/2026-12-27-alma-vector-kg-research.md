# alma 是否引入向量与知识图谱（`D:\github\alma` 只读调研）

- 日期：2026-12-27
- 对象：`D:\github\alma`（origin yetone/alma），HEAD `ffd0e5582` = `v0.4.3041`（2026-12-25 08:28 +0800），工作树干净
- yy 基线：`HEAD 6a03ae9`（仅调研与文档登记，未改 yy 或 alma 任何代码）
- 证据等级：**代码审读**（file:line）、**实测**（本机 `git grep` / 行数 / 环境探测）、**文档**（`website/docs-src`、`server-go/PLAN.md`）
- 前篇：[`2026-12-25-alma-agent-core-research.md`](2026-12-25-alma-agent-core-research.md)（同 HEAD 的 Agent 内核调研，记忆只占一行未展开）、[`2026-12-24-memory-retrieval-evaluation.md`](2026-12-24-memory-retrieval-evaluation.md)（yy 不建向量库的依据）

## §0 结论（先看表）

| # | 问题 | 结论 | 证据等级 |
|---|---|---|---|
| 1 | 引入向量了吗 | **是，而且是记忆系统的主检索通道**（不是可选增强）：`sqlite-vec` 0.1.7-alpha.2 的 `vec0` 虚表 `memory_embeddings`，余弦检索 + 每轮自动召回（默认 top 5、阈值 0.1、查询改写） | 代码审读 §2 |
| 2 | 向量用在哪 | ① 长期记忆 `memories ↔ memory_embeddings`；② 记忆睡眠整合 L2 近重复 / L3 LLM 合成；③ 屏幕活动 OCR 帧；④ Crystal 种子语义扫描。**没有**文档 RAG / 切块检索 | 代码审读 §2 |
| 3 | 嵌入从哪来 | 远程 OpenAI 兼容（默认 `text-embedding-3-small`）/ Google / 自定义 / **本地 4 个 ONNX 模型（384 维 q8）**；换模型触发重建嵌入 | 代码审读 §2 |
| 4 | 没有嵌入模型怎么办 | 记忆**照存**（文本为准），检索降级为按词打分（`words.go`），之后有模型再 `fillVectors`；不自动回落远端（防维度错配） | 代码审读 §2 |
| 5 | 引入知识图谱了吗 | **没有**。`knowledge graph / 知识图谱 / knowledge_graph / RDF / OWL / Neo4j / SPARQL` 在 ts/go/sql/md 全仓 0 命中；数据库无 entity/triple/edge 表；无实体抽取、无关系抽取、无多跳图查询 | 实测 §3 |
| 6 | 那它有什么「图」 | ① `reference_links` 引用/提及邻域图（27 种 URI kind，depth≤3，`alma ref graph`）；② Crystal @对象结晶（重复称呼→候选→用户确认）+ 共享材料派生的 `relatedCrystals`（"derived, never asserted"）；③ i18n 的 `delegationGraph` 字样（无代码引用） | 代码审读 §3 |
| 7 | 对 yy 的意义 | 向量路线与 yy 2026-12-24 评估相反，**不借 sqlite-vec**；可借的是「无向量按词降级 / 照存」思路与「开场 query 改写」候选（P2）；**alma 自己也没做知识图谱**，为 yy「不做 #5 时序图谱」再添一个独立样本 | 对照 §4 |

一句话：**alma 是「向量做记忆、引用图做关联、结晶做实体候选」，不是知识图谱；yy 的替代路线（文件笔记 + 词面检索）在 alma 里反而有一份降级实现（`words.go`）。**

## §1 实测规模表（2026-12-27）

| 指标 | 实测结果 |
|---|---|
| 基线 | `git rev-parse --short HEAD` → `ffd0e5582`；`git describe --tags` → `v0.4.3041`；`package.json` version `0.4.3041`；`git status --short` 空 |
| 关键词覆盖（`git grep -l -i`） | `sqlite-vec\|sqlite_vec\|vec0` → 54 个文件；`embedding` → 270 个文件 |
| 命中行数（electron + server-go + desktop-native + package.json） | `sqlite-vec\|vec0\|vec_distance_cosine` 245 行；`memory_embeddings` 123 行；`reference_links` 189 行 |
| 知识图谱关键词 | `knowledge graph` / `knowledge_graph` / `knowledgeGraph` / `知识图谱`：0 命中；`图谱` 仅 2 个 locale 的 `delegationGraph`；`rdf/owl/sparql` 仅 MIME 表 `server-go/internal/herdr/sendtypes.go:724,827,852,945` |
| 引用 URI kind 数 | **27** 种（`electron/references/*.ts` 正则去重）：agent, artifact, bundle, cron, crystal, date, file, host, mail, mcp, memory, message, mission, model, module, plan, project, prompt, provider, rearview, scratch, skill, snippet, task, text, thread, tool |
| Electron 关键文件（总行/非空） | `memory-service.ts` 1595/1370 · `memory-sleep-service.ts` 1007/910 · `local-embedding-service.ts` 569/505 · `workers/embedding.worker.ts` 129/120 · `services/activityEmbedder.ts` 322/298 · `services/activityStore.ts` 1264/1162 · `references/links.ts` 345/330 · `references/api.ts` 564/524 · `crystal/service.ts` 618/572 · `tools/recall.ts` 224/203 |
| Go 关键文件（总行/非空） | `server-go/internal/memories` 生产 20 文件 / 7,773 行（另 21 个 `_test.go`）：`retrieve.go` 467/442 · `words.go` 397/377 · `rebuild.go` 401/376 · `embed_cache.go` 162/153；`internal/embeddings/embeddings.go` 468/445；`internal/refs/graph.go` 236/228；`internal/crystal` 5 个生产 go 文件 |
| 依赖 | `package.json:134` `"sqlite-vec": "0.1.7-alpha.2"`；pnpm-lock 含 darwin-arm64/x64、linux-arm64/x64、windows-x64 子包；Go 用 `ncruces/go-sqlite3`（WASM）+ 自带 `third_party/go-sqlite3`，无独立 Go 向量库 |
| 本机环境 | node v24.16.0 / pnpm 12.21.0（复核时实测）；`D:\github\alma\node_modules` 不存在；`%APPDATA%\alma`、`%LOCALAPPDATA%\alma`、`~/.config/alma`、`~/.alma` 均不存在 → alma 未在本机运行，无真实 DB 可查 |

## §2 向量机制审读（file:line）

| 层 | 机制 | 证据 |
|---|---|---|
| 存储 | `CREATE VIRTUAL TABLE IF NOT EXISTS memory_embeddings USING vec0(memory_id TEXT PRIMARY KEY, embedding FLOAT[1536])`；默认 1536 维；空表按实际模型维度重建（`ensureVectorTableDimensions`，`:344-367`）；`memory_metadata` 记 `embedding_model`；换模型走重建流程 | `electron/memory-service.ts:97,242-245,344-367`；`electron/server.ts:35775`（`rebuildMemoryEmbeddings`） |
| 嵌入来源 | 读 `settings.memory.embeddingModel`（`providerId:model` 或老格式）；`__local__` = 本地；provider 类型映射 openai 风格（openai/aihubmix/openrouter/deepseek/azure/moonshot/ollama）→ `openai`，google → `google`，其余 `custom`；默认 `text-embedding-3-small`；custom 带合法 baseURL 可无 Key（Ollama/LM Studio） | `electron/server.ts:35972-36027`；`electron/database-schema.ts:105-119` |
| 本地模型 | 4 个可选：all-MiniLM-L6-v2（~23 MB）/ bge-small-en-v1.5（~33 MB）/ multilingual-e5-small（~118 MB）/ paraphrase-multilingual-MiniLM-L12-v2（~118 MB），**全部 384 维**；`@huggingface/transformers` 在 worker_thread 跑 `feature-extraction`，`dtype: 'q8'` | `electron/local-embedding-service.ts:26-60,208-213`；`electron/workers/embedding.worker.ts` |
| 本地失败策略 | 本地模型加载失败**不自动回落远端**（模型 id/维度不通用），错误文案直接提示切换远程嵌入服务商 | `electron/memory-service.ts` `generateEmbedding`（local 分支） |
| 检索 | `1 - vec_distance_cosine(embedding, ?) as score`，`WHERE score >= threshold ORDER BY score DESC LIMIT ?`；再按 `userIds/threadId/tags` 过滤；命中的记忆回写 `lastAccessedAt/accessCount`（单事务） | `electron/memory-service.ts:813-845,851-913` |
| 每轮自动召回 | 默认 `autoRetrieve=true / maxRetrievedMemories=5 / similarityThreshold=0.1 / queryRewriting=true / activityInChats=true`；先可由 tool model 改写查询（超预算退回原话）；无嵌入提供方时上报 `noEmbeddingModel` | `electron/server.ts:26403-26416,26585-26655` |
| 无向量降级（Go） | 无 provider / 嵌入失败 / 向量表空 → `searchWords`（`words.go`：词/双字/二元组共享打分，阈值 0.05，`wordsShared=0.5`）；**记忆在无向量时照存**，之后 `fillVectors` 补向量 | `server-go/internal/memories/retrieve.go:188-230`；`server-go/internal/memories/words.go:1-39` |
| 抽取/删除/过期清理 | 抽取产出 add/delete 操作；delete 先向量 top10 候选再由 LLM 二段裁决；temporary 记忆按整段对话向量 top20（阈值 0.3）筛选后清理 | `electron/server.ts:27498-27520,27655-27675` |
| 睡眠整合 | 默认开、每日 03:00（错过则下次启动补跑）；L1 规则（精确重复 + TTL 30 天，无向量）；L2 余弦 ≥0.95 近重复合并（保留 survivor，其余归档）；L3 余弦 [0.75,0.95) 每批 20 交 LLM keep/merge/drop，合成后重新嵌入 | `electron/memory-sleep-service.ts:5-24,66-80,812-830` |
| 屏幕活动 OCR | `activity_ocr_frames` 存 `embedding BLOB / embedding_model / embedding_dim`；默认 `multilingual-e5-small`，每 5 min 检查、每批 4 帧、每次最多 32 帧；检索时对扁平归一化缓存做余弦 topK，相关阈值 0.75 | `electron/database-sqlite.ts:1173-1175`；`electron/services/activityEmbedder.ts:1-25,252-312`；`electron/services/activityContext.ts:267` |
| 屏幕活动记忆 | 活动记忆另进 `memories`（`onlyActivity` 过滤），每轮随主记忆一起召回并注入 `## Memories from Screen Activity` | `electron/server.ts:26522-26540` |
| Crystal 语义扫描 | 仅对词面漏掉的 seed、且本地嵌入模型**已加载**时做（不触发下载/不出网），cosine ≥ 0.62 才挂材料 | `electron/crystal/service.ts:398-441` |
| Go 等价实现 | `internal/embeddings` 移植 `getEmbeddingProvider` + OpenAI 兼容/Google 调用；本地走 `localembed.Runner`，否则 `ErrNode` 交回 Node bridge `POST /__alma_go/memory-embedding`；Go 侧 `vec0` + `embed_cache.go` 扁平 f32 缓存（跳过 vec0 WASM 虚表扫描） | `server-go/internal/embeddings/embeddings.go:1-14`；`electron/server.ts:21048-21070`；`server-go/internal/memories/rebuild.go:311-324`；`embed_cache.go:15-21`；`server-go/PLAN.md:1787-1797` |
| 工具面 | **没有**模型可调用的记忆工具：`builtInTools.ts:65-133` 无 memory/recall；`recallTool`（`electron/tools/recall.ts:145`）与 `operateMemoryTool`（`electron/tools/operateMemory.ts:52`）只定义未注册；召回=每轮自动注入 + HTTP API + `alma memory search/grep` CLI | `electron/tools/builtInTools.ts:65-136`；`electron/memory-service.ts:1392`（提示模型用 CLI 补查） |

## §3 知识图谱审读（结论：没有 KG）

| 检查 | 结果 |
|---|---|
| 关键词（ts/tsx/go/sql/md） | `knowledge graph` / `knowledge_graph` / `knowledgeGraph` / `knowledge-graph` → **0**；`知识图谱` / `图谱` → 仅 locale 的 `delegationGraph`（`shared/locales/zh.json:1723`、`desktop-native/internal/i18n/locales/zh.json:1723`），electron/shared 代码 0 引用 |
| 图数据库/标准 | `rdf` / `owl` / `sparql` 仅文件发送 MIME 表（`server-go/internal/herdr/sendtypes.go:724,827,852,945`）；无 neo4j / 图数据库 / 图算法依赖 |
| 数据库表名 | 全部 `CREATE TABLE` 中无 entity / triple / node / edge / kg / knowledge 表；与记忆/引用相关的是 `memories`、`memory_embeddings`、`memory_archive`、`memory_metadata`、`memory_sleep_runs`、`crystal_terms`、`crystals`、`crystal_bundles`、`crystal_materials`、`crystal_processed_anchors`、`reference_links`、`reference_snippets`、`scratch_references` |
| 记忆数据结构 | `MemoryMetadata` 只有 `source/tags/importance/lastAccessedAt/accessCount/durability/expiresAt`（`electron/database-schema.ts:977-985`）——无主体、谓词、客体、有效期字段 |
| 多跳查询 | 只有引用邻域图 `getReferenceGraph`（BFS，深度上限 3、节点上限 300、无推理）；没有沿实体关系多跳的查询接口 |

**三种「图状」机制（都不是知识图谱）：**

1. **引用/提及图 `reference_links`**：表 `from_uri, to_uri, to_kind, source, thread_id, message_id, label`（`electron/database-sqlite.ts:1329`）；邻域图 `getReferenceGraph`（`electron/references/links.ts:117-165`）；HTTP `/api/refs/backlinks|outlinks|graph|link|unlink|related`（`server-go/contract/ROUTES.md:656-669`）；CLI `alma ref graph <alma://kind/id> [--depth n]`（`bin/alma:6732`）。边 = 消息提及或手工 link，**无类型化谓词、无时间有效期、无推理**，服务对象是 @引用浏览。
2. **Crystal @对象结晶（实体候选）**：`crystal_terms → crystals → crystal_materials`（`electron/database-sqlite.ts:1446-1516`）；阈值 contours count≥4/turns≥3/spread≥2、nucleus 8/5/2、14 天休眠（`electron/crystal/service.ts:33-40`）；所谓「关系」`relatedCrystals` 只是**共享材料计数**，注释明写 "derived, never asserted"（`electron/crystal/service.ts:488-527`）；正式化只到 CONTENT、无执行路径（`service.ts:5-20`）。
3. **`delegationGraph`（"委派图谱"）**：只在 locale JSON 中存在，代码无引用，与记忆/知识无关。

## §4 与 yy 对照（可借 / 不借）

| 维度 | alma（HEAD `ffd0e5582`） | yy（HEAD `6a03ae9`） | 判断 |
|---|---|---|---|
| 记忆检索 | 向量 `vec0` 每轮自动 top5 + 查询改写 + 阈值 0.1（`server.ts:26412-26416,26610-26655`） | 词面精确 + IDF（`internal/memory/search.go:59-109`）+ 开场零注入门（`internal/memory/gate.go:98-117`）+ 按需 `memory_search/read` | 路线相反；yy 2026-12-24 评估已否决每轮按 query 召回注入（破前缀缓存/golden），维持 |
| 无向量兜底 | 无嵌入模型照存、按词检索、之后补向量（`words.go`、`retrieve.go:188-230`） | 本来就是纯词面 + 文件 | **无物可借**（yy 已是这条路的上位形态） |
| 查询改写 | tool model 把口语改写成检索词（`server.ts:26439-26655`） | 零注入门按原话分词（`gate.go:47-94`），无命中时提示 `memory_search`（`internal/memory/index.go:162`） | **P2 候选**：仅开场「no notes matched」时改写一次再匹配，先测漏召回率再定 |
| 睡眠/巩固 | L1 规则 + L2 向量 0.95 + L3 余弦 0.75–0.95 交 LLM 合成，每日 03:00（`memory-sleep-service.ts:5-24,66-80`） | `/memory tidy`（手动，只并 assistant 笔记、`memorycmd.go:179-189`）、`/memory retire` 90 天、worklog 月折叠、auto worklog 45 s | L1 的「精确重复 + TTL」规则可对照 yy tidy 补「重复内容」检查（与上一轮 P2-2 同落点）；L2 依赖向量不借 |
| 记忆形态 | SQLite（`chat_threads.db`）+ `vec0` + 睡眠表；工具面 0 个 memory 工具（`builtInTools.ts:65-133`） | Markdown 文件（global/project）+ 8 个 memory 工具（`internal/toolsurface/groups.go:75-78`）+ worklog | 不借 SQLite/vec0；yy「纯文件、可手改」保留 |
| 知识图谱 | 无；只有引用邻域图 + Crystal 实体候选 + 共享材料计数 | 无引用图、无结晶；笔记有 `source`/`supersedes`/`updated` | **alma 也没做 KG** → yy「不做 #5 时序图谱」再获独立样本支持；引用图与记忆无关，不借 |

- **可借 P0**：无。
- **P1 候选**：① 零注入门「换词漏召回」探针——用 24 条本机笔记做 N 组同义改写 query 测开场命中率，若漏召回显著再评估「开场一次小模型改写」或仅在无命中时强化提示（**推算**，未测）；② tidy 的确定性重复检测对照 alma L1（精确内容重复 + TTL）。
- **不借及理由**：`sqlite-vec/vec0`（原生 `vec0.dll/dylib/so` 扩展 + 1536/384 维绑定 + 重建流程；yy 是纯 stdlib 单二进制、Markdown 可手改）；每轮向量召回注入（前评估否决）；每日后台睡眠（需常驻调度 + 向量/LLM 成本，yy 手动命令已覆盖数据生命周期）；Crystal / 引用图 / 任何实体—关系图谱（yy 无 @-objects 场景）。

## §5 本机实测（2026-12-27，Windows 10）

| 项目 | 命令 / 结果 |
|---|---|
| 仓库状态 | `git -C D:\github\alma rev-parse --short HEAD` → `ffd0e5582`；`describe --tags` → `v0.4.3041`；`git status --short` → 空（只读，未改 alma） |
| 检索实测 | `git grep -l -i -e "sqlite-vec" -e "sqlite_vec" -e "vec0"` → 54 文件；`-e "embedding"` → 270 文件；`git grep -n -i "sqlite-vec\|vec0\|vec_distance_cosine" -- electron server-go desktop-native package.json` → 245 行；`memory_embeddings` → 123 行；`reference_links` → 189 行；引用 kind 去重 → 27；知识图谱关键词 → 0 |
| 行数统计 | PowerShell `Get-Content` 逐文件计数，结果见 §1 两行（Electron 10 文件 + Go 5 文件 + Go memories 目录 20 文件 / 7,773 行） |
| 环境 | node v24.16.0；pnpm 12.21.0；`Test-Path D:\github\alma\node_modules` → False；4 个 alma 数据目录探测均不存在 |
| 运行态 | **未运行** alma，未跑 JS/TS（vitest）或 Go 测试；无真实数据库可查 `memory_embeddings` / `reference_links` 行数 |
| 副作用 | 只读；未改 alma，未改 yy 生产代码 |

## §6 未验证事项

1. 未运行 alma（无 `node_modules`，未装依赖、未跑 vitest / go test / bench）：§2 结论全部来自代码审读与全仓 grep，未实测 vec0 召回质量、延迟、维度切换重建耗时与睡眠合并效果。
2. 本机无 alma 数据目录和 DB，未查看真实 `memories`、`memory_embeddings`、`reference_links`、`crystals` 的数据规模与占比。
3. 本地 ONNX 模型下载与 transformers.js 运行时在 Windows 上的真实可用性未验证（仅见 `pnpm-lock.yaml` 有 `sqlite-vec-windows-x64`、代码有 Windows 判定与错误文案）。
4. 「27 种 kind」是按 `kind: '...'` 正则去重统计的代码可见值，未逐个核对注册表/提供者是否全部生效。
5. 「无知识图谱」基于关键词、表名、依赖与调用点检索；未逐文件通读 alma 全仓（前篇报告口径约 140 万行生产代码）。若存在不叫 graph/kg 的图结构算法可能漏检。
6. 未核对 electron 与 server-go 两条实现在向量检索/降级上的 A/B 一致性（仓库有 `server-go/contract/ct_memory_without_embedder_test.go` 等契约测试，但未执行）。

## §7 下一步（回数字继续）

1. 出一页「alma 向量记忆 × yy 词面记忆」机制对照（把 §2/§4 落到 yy `search.go`/`gate.go` 的决策，不改码）。
2. 做 P1-1 探针：在本机 24 条笔记上构造同义改写 query 集，实测 yy 零注入门漏召回率，决定是否值得加「开场 query 改写」。
3. 对照 alma 睡眠 L1：给 yy `/memory tidy` 增加确定性「精确重复 + 过期」检查的可行性与测试用例（同上一轮 P2-2）。
4. 仅调研：alma `reference_links` 27 kind + `/api/refs/graph` 的交互（若 yy 以后要做「引用/提及」浏览可参考，不涉及记忆图谱）。
5. 不需要做：为 yy 引入 `sqlite-vec`/向量库或实体—关系—三元组知识图谱（alma 自己也没有 KG；yy 维持 2026-12-24 评估）。
