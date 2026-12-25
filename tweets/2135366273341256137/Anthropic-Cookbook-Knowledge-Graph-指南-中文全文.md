# Anthropic Cookbook：用 Claude 构建知识图谱（中文全文转写）

- 原页面：<https://platform.claude.com/cookbook/capabilities-knowledge-graph-guide>（标题 `Knowledge graph construction with Claude | Claude Cookbook`，页面 HTML 142,640 B，含 `knowledge_graph/guide.ipynb` 标识）
- 权威来源：`anthropics/claude-cookbooks` 仓库 `capabilities/knowledge_graph/guide.ipynb`（`raw.githubusercontent.com` 下载 686,089 B，nbformat 4，31 个单元：16 markdown + 15 code，实测 2026-12-24）
- 抓取方式：`platform.claude.com` 为 JS 应用壳，正文以 GitHub 原始 notebook 为准提取（代码单元只保留关键片段，完整代码见原 notebook；配套文件 `data/sample_triples.json`、`data/alias_map.json`、`evaluation/eval_extraction.py`、`evaluation/README.md`、`README.md` 在仓库同目录）
- 证据等级：正文为**读文件转写**（英译中）；只加了小节编号，未改动技术含义

---

## 用 Claude 构建知识图谱（Knowledge Graph Construction with Claude）

你有一堆非结构化文档，需要回答横跨多份文档的问题——「谁和做过 X 项目的人是同事」「哪些供应商与这起事故有关」。没有任何一份文档包含答案，RAG 检索也不会替你串联事实。你需要一张知识图谱：**实体**作节点、**带类型的关系**作边，让多跳推理变成图遍历。

以前建一张图意味着：在自家领域数据上训练命名实体识别器、训练关系分类器、写实体消歧启发式规则，还要在数据漂移时同时维护这三样。有了 Claude，**每一个阶段都变成一个 prompt**。

### 你将学到

- 用**结构化输出（structured outputs）**从任意文本抽取带类型的实体和主-谓-宾三元组，零训练数据；
- 用 **Claude 驱动的实体消歧**把同一实体的不同字面形式归并成规范节点，替代脆弱的字符串相似度启发式；
- 组装并查询一张内存中的图，把子图序列化回 Claude 来回答**多跳问题**；
- 用**对照金标集的精确率/召回率**衡量抽取质量，并理解 Haiku 与 Sonnet 之间的成本/质量取舍。

全部在内存里跑，不需要数据库。需要扩展时，这些技巧可以直接迁移到 Neo4j、Neptune 或 Postgres 邻接表。

### 前置条件

- Python 3.11+
- Anthropic API key
- 对图（节点、边、遍历）有基本了解

## 环境准备

```python
%pip install anthropic requests networkx matplotlib python-dotenv pydantic

import anthropic
client = anthropic.Anthropic()

EXTRACTION_MODEL = "claude-haiku-5-5"
SYNTHESIS_MODEL = "claude-sonnet-5-5"
```

用两个模型：**Haiku** 负责高频、受 schema 约束的抽取（速度和成本比细微语义更重要）；**Sonnet** 负责实体消歧和摘要（需要跨文档权衡冲突证据）。

## 构建语料

需要几份讨论重叠实体的文档，让实体消歧有活可干。阿波罗计划是个好试验场：6 篇简短的维基百科摘要都提到 NASA、月球、若干宇航员和运载火箭，但每篇的命名略有不同。

从 Wikipedia REST API 抓**摘要**而不是全文以压低 token 成本。生产流水线里你会切分完整文档；抽取逻辑完全一样。

```python
ARTICLE_TITLES = ["Apollo program", "Apollo 11", "Neil Armstrong",
                  "Saturn V", "Buzz Aldrin", "Kennedy Space Center"]
WIKI_API = "https://en.wikipedia.org/api/rest_v1/page/summary/"

def fetch_summary(title: str) -> str:
    slug = quote(title.replace(" ", "_"), safe="")
    r = requests.get(WIKI_API + slug, headers=HEADERS, timeout=10)
    r.raise_for_status()
    return r.json()["extract"]

documents = [{"id": i, "title": t, "text": fetch_summary(t)}
             for i, t in enumerate(ARTICLE_TITLES)]
```

## 实体与关系抽取

传统 NER 给文本片段打标签（PERSON/ORG/LOC），传统关系抽取再把片段对分类到关系类型，两者都要按领域标注训练数据。

这里把两个阶段合并成**每个文档一次 Claude 调用**。关键是**结构化输出**：把输出形状定义成 Pydantic 模型传给 `client.messages.parse()`，响应保证通过 schema 校验并以类型化 Python 对象返回——不用正则、不用 JSON 解码容错、不用防御性 `isinstance` 检查。

```python
EntityType = Literal["PERSON", "ORGANIZATION", "LOCATION", "EVENT", "ARTIFACT"]

class Entity(BaseModel):
    name: str
    type: EntityType
    description: str

class Relation(BaseModel):
    source: str
    predicate: str
    target: str

class ExtractedGraph(BaseModel):
    entities: list[Entity]
    relations: list[Relation]

EXTRACTION_PROMPT = """Extract a knowledge graph from the document below.

<document>
{text}
</document>

Guidelines:
- Extract only entities that are central to what this document is about — skip incidental mentions.
- For each entity, write a one-sentence description grounded in this document. These descriptions are used later to disambiguate entities with similar names.
- Predicates should be short verb phrases ("commanded", "launched from", "part of").
- Every relation must connect two entities you extracted."""

def extract(text: str) -> ExtractedGraph:
    response = client.messages.parse(
        model=EXTRACTION_MODEL, max_tokens=4096,
        messages=[{"role": "user", "content": EXTRACTION_PROMPT.format(text=text)}],
        output_format=ExtractedGraph,
    )
    return response.parsed_output
```

对每份文档循环调用 `extract`，把 `source_doc`（来源文档标题）记到每个实体和关系上。抽出来的结果里同一个现实实体以不同字面形式出现——这正是下一步要解决的实体消歧问题。

## 实体消歧（Entity resolution）

原始抽取会给出重叠的指称："NASA" 与 "National Aeronautics and Space Administration"、"Neil Armstrong" 与 "Armstrong"，可能还有 "the Moon" 与 "Moon"。直接建图会得到一张碎片化的乱网：同一概念被拆成互不相连的节点。

传统做法是字符串相似度（编辑距离、token 的 Jaccard）加分块规则，能处理拼写错误，但处理不了 "Edwin Aldrin" 与 "Buzz Aldrin"——两个字符零重叠但指同一个人。

这里改成让 Claude 按类型聚类实体，**用抽取阶段生成的一句话描述作为消歧上下文**。描述很关键："Armstrong——第一个登月的人" 与 "Armstrong——爵士小号手" 同名但不该合并。

```python
class Cluster(BaseModel):
    canonical: str
    aliases: list[str]

class ResolvedClusters(BaseModel):
    clusters: list[Cluster]

RESOLVE_PROMPT = """Below are {entity_type} entities extracted from several documents. Some are different surface forms of the same real-world entity.

<entities>
{entity_list}
</entities>

Cluster them. Each input name must appear in exactly one cluster's aliases list. Entities that are genuinely distinct get their own single-element cluster. Use the descriptions to avoid merging entities that merely share a name. The canonical name should be the most complete, unambiguous form."""

def resolve(entity_type: str, entities: list[dict]) -> list[Cluster]:
    unique = {}
    for e in entities:
        unique.setdefault(e["name"], e["description"])
    entity_list = "\n".join(f"- {name}: {desc}" for name, desc in unique.items())
    response = client.messages.parse(
        model=SYNTHESIS_MODEL, max_tokens=4096,
        messages=[{"role": "user", "content": RESOLVE_PROMPT.format(
            entity_type=entity_type, entity_list=entity_list)}],
        output_format=ResolvedClusters,
    )
    return response.parsed_output.clusters
```

**两个要盯住的失败模式**：其一，Claude 漏掉任何原始名字（不在任何 cluster 里）时，`alias_to_canonical` 里没有对应项，该节点会从图中无声消失——生产级 resolver 应为未命中名字兜底成单元素 cluster，避免丢节点。其二，resolver 可能**过度合并**：比如把 "Gemini 12" 这个具体任务并入更宽的 "Project Gemini"，因为描述有重叠。前者丢节点，后者丢精确率。两者都值得在输出里抽检。

## 组装图

有了干净的别名映射，把每条关系的端点改写成规范名并载入 NetworkX。用 `MultiDiGraph` 是因为两个实体之间可能有多条不同谓词的边（"launched from" 和 "operated by"），且方向有意义（"Armstrong commanded Apollo 11" 不等于反向）。

每个节点带：类型、提到它的文档集合、提及次数。每条边带：谓词和来源文档。

```python
G = nx.MultiDiGraph()

for e in raw_entities:
    canonical = alias_to_canonical.get(e["name"])
    if canonical is None:
        continue  # 注意：上面提到的「漏节点」就在这一行发生
    if canonical not in G:
        G.add_node(canonical, type=canonical_info[canonical]["type"],
                   description=e["description"], source_docs=[], mentions=0)
    G.nodes[canonical]["source_docs"].append(e["source_doc"])
    G.nodes[canonical]["mentions"] += 1

for r in raw_relations:
    src = alias_to_canonical.get(r["source"])
    tgt = alias_to_canonical.get(r["target"])
    if src and tgt and src != tgt:
        G.add_edge(src, tgt, predicate=r["predicate"], source_doc=r["source_doc"])

for n in G.nodes:
    G.nodes[n]["source_docs"] = sorted(set(G.nodes[n]["source_docs"]))
```

随后用 matplotlib + spring_layout 画图：节点大小随度数增长（枢纽节点是把语料串起来的实体），颜色编码类型（如果几乎只有一个颜色说明语料太窄；颜色齐全说明抽取覆盖了人、地、物）。只有一个连通分量说明实体消歧起了作用——出现碎片孤岛说明本应合并的变体没合并。

## 实体摘要（Entity summarization）

此时每个节点只带着「哪篇文档先提到它」时那句话描述。对枢纽节点——出现在很多文档里的那些——可以做得更好：汇集所有提及，把图的邻域作为上下文加进去，让 Claude 合成一份像样的档案。

这一步把「标签的图」变成「知识的图」。摘要会成为搜索结果里展示的节点内容，或喂给下游问答的输入。

```python
class TimeRange(BaseModel):
    start: str  # YYYY 或 YYYY-MM，或 "unknown"
    end: str    # YYYY 或 YYYY-MM，或 "ongoing"

class EntityProfile(BaseModel):
    summary: str
    key_facts: list[str]
    time_range: TimeRange

SUMMARIZE_PROMPT = """Generate a knowledge-graph profile for this entity.

Entity: {name} ({etype})

Source excerpts mentioning this entity:
{excerpts}

Known relations in the graph:
{relations}

Write a 2-3 paragraph factual summary synthesized from the excerpts, resolving any contradictions by preferring the most specific claim. Include 3-5 atomic key facts, each traceable to the sources. For the time range, use YYYY or YYYY-MM format, or "unknown"/"ongoing" where appropriate. Do not invent facts not supported by the excerpts."""

def summarize_entity(name: str) -> EntityProfile:
    docs_with_entity = G.nodes[name]["source_docs"]
    excerpts = "\n\n".join(f"[{d['title']}]\n{d['text']}" for d in documents if d["title"] in docs_with_entity)
    relations = ("\n".join(f"- {name} --{d['predicate']}--> {tgt}" for _, tgt, d in G.out_edges(name, data=True))
                 + "\n" + "\n".join(f"- {src} --{d['predicate']}--> {name}" for src, _, d in G.in_edges(name, data=True)))
    response = client.messages.parse(
        model=SYNTHESIS_MODEL, max_tokens=4096,
        messages=[{"role": "user", "content": SUMMARIZE_PROMPT.format(
            name=name, etype=G.nodes[name]["type"], excerpts=excerpts, relations=relations)}],
        output_format=EntityProfile,
    )
    return response.parsed_output
```

对度数最高的前 3 个枢纽节点调用 `summarize_entity`，把 `profile` 挂到节点上并打印。

## 查询图（多跳推理）

建知识图谱的回报是多跳推理：回答需要串联从未在同一文档里共现过的事实的问题。「哪些地点与乘坐过阿波罗 11 号的人有关？」需要抽取器在一篇文档里找到 人→任务 的边、在另一篇里找到 人→地点 的边，再由消歧把人物节点统一，这些边才真正接上。

做法：把相关子图序列化成三元组让 Claude 在其上推理；作为对照，先不带图上下文问同一个问题。

```python
def serialize_subgraph(center: str, hops: int = 2) -> str:
    nodes = {center}
    frontier = {center}
    for _ in range(hops):
        nxt = set()
        for n in frontier:
            nxt |= set(G.successors(n)) | set(G.predecessors(n))
        frontier = nxt - nodes
        nodes |= frontier
    sub = G.subgraph(nodes)
    lines = [f"({s}) --[{d['predicate']}]--> ({t})" for s, t, d in sub.edges(data=True)]
    return "\n".join(sorted(set(lines)))

def ask(question: str, graph_context: str | None = None) -> str:
    if graph_context is not None:
        prompt = f"""Answer using only the knowledge graph below. Cite the specific edges that support your answer.

<graph>
{graph_context}
</graph>

Question: {question}"""
    else:
        prompt = question
    response = client.messages.create(
        model=SYNTHESIS_MODEL, max_tokens=4096,
        messages=[{"role": "user", "content": prompt}],
    )
    text_block = next((b for b in response.content if b.type == "text"), None)
    if text_block is None:
        raise ValueError(f"No text block in response (stop_reason={response.stop_reason})")
    return text_block.text
```

不带上下文的回答靠 Claude 的预训练知识，可能也对——阿波罗 11 号太有名了。但**带图上下文的回答是可追溯的**：每个论断都引用一条我们从具体文档抽出来的边。在 Claude 没有先验知识的私有语料上，只有带图上下文的回答才成立。

## 评估（Evaluation）

知识图谱质量用对照金标集的精确率与召回率衡量。仓库里带了手工标注的小集合 `data/sample_triples.json`（覆盖其中两篇文章），以及 `data/alias_map.json`（把字面变体归一成金标名，使 "the Moon" 与 "Moon" 算同一个命中）。

下面的检查并排给两个分数：原始抽取结果，和经过消歧步骤的 `alias_to_canonical` 之后的结果。当 resolver 选出的规范形式是别名表认识的（或与金标逐字一致），resolved 召回会上升；当它选了一个别名表没覆盖的冗长形式——比如 "Neil Alden Armstrong"——resolved 召回反而可能**下降**，因为消歧前能匹配金标的名字消歧后匹配不上了。这不是 resolver 的 bug，是计分假象。修法是在 `alias_map.json` 里补上你看到的、计分器不认识的规范形式。

这个单元只给**实体**计分。独立脚本还给关系计分，按 (source, target) 对匹配、忽略谓词措辞——因此它的关系召回是上界。从仓库根目录运行：

```bash
uv run python capabilities/knowledge_graph/evaluation/eval_extraction.py
```

```python
def norm(name: str) -> str:
    lower = name.lower().strip()
    return ALIASES.get(lower, lower)

def prf(predicted: set, gold: set) -> tuple[float, float, float]:
    tp = len(predicted & gold)
    p = tp / len(predicted) if predicted else 0.0
    r = tp / len(gold) if gold else 0.0
    f1 = 2 * p * r / (p + r) if (p + r) else 0.0
    return p, r, f1

for doc_title, labels in gold.items():
    gold_names = {norm(e["name"]) for e in labels["entities"]}
    raw = {norm(e["name"]) for e in raw_entities if e["source_doc"] == doc_title}
    rp, rr, rf = prf(raw, gold_names)
    resolved = {norm(alias_to_canonical.get(e["name"], e["name"]))
                for e in raw_entities if e["source_doc"] == doc_title}
    _, resolved_r, _ = prf(resolved, gold_names)
    print(f"{doc_title:<20}  raw F1={rf:.2f} (P={rp:.2f} R={rr:.2f})  resolved R={resolved_r:.2f}")
```

## 扩大规模（Scaling up）

这个 notebook 在内存里处理了 6 篇文档，生产级知识图谱来自成千上万篇。几点说明：

- **抽取成本**：Haiku 足够便宜，可以跑大语料；当抽取 schema 和指令固定时，**prompt caching** 能进一步降本——缓存系统提示与 schema，只为文档正文付全价。**Message Batches API** 对能等 24 小时的任务给 50% 折扣。
- **大规模实体消歧**：把一万个 PERSON 实体塞进一个 prompt 行不通。先**分块**：按廉价信号（相同姓氏、重叠 token、embedding 相似度）给候选分组，只让 Claude 在小块内仲裁。上面的消歧 prompt 原样适用于 50–100 个一块。
- **增量更新**：新文档到来时，抽取它的实体，把实体**对照已有规范集合**（而不是彼此）做消歧，只加新边；只有当实体的来源文档集合发生实质变化时才重新摘要。
- **存储**：NetworkX 撑到几十万条边没问题。再往上，schema 可直接映射到属性图（Neo4j、Neptune）或三张 Postgres 表：`entities(id, name, type, summary)`、`relations(source_id, target_id, predicate)`、`aliases(entity_id, alias)`。抽取与消歧代码不变，只换持久层。

## 总结

你只用 prompt 就搭出了一条完整的知识图谱流水线：

- **抽取**——每篇文档一次结构化输出调用，替代了以前训练出来的 NER 模型 + 关系分类器。Pydantic schema 是唯一需要的「训练」。
- **消歧**——Claude 用抽取描述作上下文对字面形式聚类，抓住了字符串相似度完全漏掉的 "Edwin Aldrin" → "Buzz Aldrin"。
- **摘要**——枢纽节点得到跨全部提及文档合成的丰富档案，带结构化时间范围和可追溯的关键事实。
- **查询**——序列化子图让 Claude 以边级引用回答多跳问题，把答案钉在你建的图上而不是预训练记忆里。

`evaluation/` 里的评估工具给你一个反馈回路：改抽取 prompt、重跑评分器、看 F1 怎么动。正是这个回路把 demo 变成生产系统。

## 相关 cookbook

- `tool_use/extracting_structured_json.ipynb`——同一抽取模式的 tool-use 路线，适合你已经在用 agent 工具调用流程时
- `retrieval_augmented_generation/guide.ipynb`——需要文档检索而不是事实遍历时的互补方案
- `contextual-embeddings/guide.ipynb`——在切块嵌入前加富上下文，同一个「索引前先加语境」思想在向量检索上的应用
