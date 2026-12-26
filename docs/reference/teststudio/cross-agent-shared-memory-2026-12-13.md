# 跨 agent 共享记忆：横向实测（2026-12-13）

> **快照说明**：本文为 TestStudio 仓库 2026-12-11 前后的调研摘录，只作历史参考、不随其后提交更新；最新源码级交叉验证见 [`2026-12-24-yy-vs-teststudio-agent-compare.md`](../../2026-12-24-yy-vs-teststudio-agent-compare.md) §20（2026-12-24，TS `11211f03`）。

> 目标：回答"让 Claude Code / Codex / Cursor / 自研 Agent 共用一套记忆"该选什么、代价多大。
> 方法：**本机真装、真跑、真计时**，不是读 README 转述；跑不起来的明确标注"未实测"。
> 原始数据：`outputs/cross-agent-memory-2026-12-13/*.json`
> 环境：Windows 10 19044 · Python 3.13.11 · Node 24.16 · uv 0.5.4 · **无 Docker**

---

## 0. 结论

1. **能共享，但"共享"的瓶颈不是存储，是写入口。** CLI 每次调用要 8–11 秒（basic-memory）或 0.3 秒（ai-memory）；放进 agent 的回合循环里，只有**常驻 MCP server** 才可用。
2. **语义检索不是默认能力。** basic-memory 要现场下载 104 秒的本地 embedding 模型；ai-memory 默认 **202 条页面 0 条 embedding**（语义检索关闭）。两者"开箱即用"的都是关键词检索。
3. **并发不是难点。** 4 路并发写/索引，两家都 **0 失败**；难的是**一致性语义**（谁覆盖谁、怎么合并、凭什么信）。
4. **TestStudio 现状是"每会话一份文件"**：`ChatMemory/{sessionId}/memory.json`，有 Evidence/Proof 但没有索引、没有跨会话共享、MCP 服务器也不暴露记忆。**模型很好，缺的是"Hub + 检索 + 单一写入口"。**
5. 选型建议：**自建轻量 Hub（SQLite WAL + FTS5）+ MCP 工具面**，不要直接嵌 basic-memory（**AGPL-3.0**，商用分发要评估）；ai-memory（MIT）适合借架构、不适合整包吞（81 MB 单文件 + 27 个 MCP 工具）。

---

## 1. 实测矩阵

| 项目 | Stars | 语言/许可 | 形态 | 本机实测 | 结论 |
|---|---:|---|---|---|---|
| **basic-memory** | 4,924 | Python / **AGPL-3.0** | Markdown 文件 + SQLite/vec，MCP server | ✅ 装好、索引 200 条、查询、并发、MCP 握手 | 可用，CLI 太慢 |
| **ai-memory** | 16,996 | Rust / MIT | 单 exe + 本地 HTTP 服务 + wiki 文件 + SQLite | ✅ 起服务、写 200 页、搜索、并发、27 个工具 | 可用，架构最贴近"跨 agent" |
| mem0 | 70,415 | Python / Apache-2.0 | 库 + 向量库 + 托管 | ❌ 未实测 | 需 embedding/LLM key 或向量库 |
| MemOS | 12,625 | TS / Apache-2.0 | 记忆操作系统 + 服务 | ❌ 未实测 | 需 Docker/服务栈 |
| supermemory | 32,184 | TS / MIT | 云服务优先 | ❌ 未实测 | 需账号/API key |
| cognee | 33,977 | Python / Apache-2.0 | 图谱 + 向量管线 | ❌ 未实测 | 依赖 LLM/向量库 |
| mcp-memory-service | 2,207 | Python / Apache-2.0 | MCP + 本地向量 | ❌ 未实测 | 需 sentence-transformers 模型 |
| obsidian-second-brain | 5,658 | Python / MIT | Obsidian 库 + 脚本 | ❌ 未实测 | 面向单库，非多 agent |

> 未实测不是"不好"，是**本机没有 Docker、也不想给评测塞 API key**。下面的结论只覆盖前两家，其余只做架构参照。

---

## 2. basic-memory 实测

安装：`uv tool install basic-memory`（装出一大坨依赖，含 `sqlite-vec`、`tokenizers`、`fastembed`）。

| 指标 | 实测值 |
|---|---|
| CLI 版本 | `1.1.0` |
| MCP server 自报 | `Basic Memory 4.2.6`（**版本号不一致，见 §6**） |
| MCP 工具数 | **16**（`bm_context`、`bm_edit`、`bm_find`、`bm_list`、`bm_move`…） |
| 冷启动（`--version` 中位） | **2.28 s** |
| 首次 `project add`（200 条 / 43 KB） | **203.0 s**，其中 **104 s 是下载 HF 模型**（bge-small-en-v1.5，384 维） |
| 二次 `project index` | **9.05 s** |
| CLI 查询（1 条命中） | **11.1 s** |
| CLI 查询（10 条命中） | **7.7 / 10.8 s** |
| 语义查询（`--semantic`） | **8.5 / 12.7 / 9.0 s**（模型已在本地） |
| 4 路并发 `project index` | **9.43 s** 全部返回 0，无锁错误 |
| 数据落盘 | 笔记 50.8 KB（Markdown 原文件）+ 索引库（SQLite/vec） |

**关键观察**：查询耗时**与命中数无关**（1 条也要 11 秒），说明时间全花在"进程启动 + 打开项目 + 同步检查"上；顺序跑 3 次分别是 26.2 / 8.8 / 11.0 秒，波动大。**这意味着它不适合被 agent 每次检索时以 CLI 调用**——必须挂在 MCP server 上（16 个工具就是给这个场景准备的）。

---

## 3. ai-memory 实测

形态：单个 `ai-memory.exe`（**81,063,424 B ≈ 77 MB**）+ 本地 HTTP 服务 + `wiki/` 文件 + `db/` SQLite。

| 指标 | 实测值 |
|---|---|
| 冷启动（`--version` 中位） | **0.047 s** |
| `init` | **0.196 s**（生成 `data-dir`、`config.toml`、root bearer token） |
| 服务启动到 `/healthz` 可用 | **1.36 s** |
| 写 100 页（CLI→HTTP，串行） | **32.4 s**，中位 **307 ms/次**，p95 **542 ms** |
| 4 路并发写 100 页 | **29.75 s**，失败 **0/100** |
| 搜索（FTS5，4 个查询） | **0.089–0.095 s** |
| 存储 | 1.3 MiB（202 页） |
| 语义检索 | **没有**：`embeddings: 0 rows; 202 latest pages missing` |
| MCP 工具数 | **27**（`memory_search`、`memory_briefing`、`memory_consolidate`、`memory_handoff_*`、`memory_auto_improve`…） |
| 精确 token 检索 | `zzq137` → 1 条命中 ✅ |
| 中文检索 | `重试风暴` → 10 条命中 ✅ |

**关键观察**：

- **它的"共享"是三层作用域**：workspace → project → session；工具说明里明确"静态 MCP 客户端必须同时传 `project` 和 `workspace`"，还有 `audit-contamination` 专门查"串项目污染"。
- **它不只存记忆**：还有 session 捕获、workstream、跨项目 mailbox（`message`）、handoff（`memory_handoff_begin/accept`）、自动改进（`memory_auto_improve`）。这是"跨 agent 协作层"，记忆只是其中一块。
- **写入口是 HTTP 服务**，CLI 只是客户端；服务端搜索 90 ms，说明"常驻进程"才是正确用法。

---

## 4. TestStudio 现状（基线）

读代码 + 已知结构（未改源码）：

| 项 | 现状 |
|---|---|
| 存储 | `{DataRoot}/ChatMemory/{sessionId}/memory.json`（真源）+ `memory.md`（人类可读视图） |
| 模型 | 每条含 `Evidence`（证据来源）、`Proof`（确认次数）、`LastConfirmed`；有 `MemoryConflict` 处理 |
| 写入口 | `WorkingMemoryTools`：Read / Append / Replace，**按会话** |
| 跨会话 | ❌ 无（sessionId 隔离） |
| 检索 | ❌ 无索引（全量读 JSON 再过滤） |
| 对外 | ❌ MCP server 只挂 `ReadOnlyMcpTools`，不暴露记忆 |
| 并发 | 进程内单实例，多进程（桌面/TUI/Web）没有协调 |

**诊断**：TestStudio 的记忆**数据模型比两家都好**（证据 + 确认次数，正好对应"记忆是提示不是事实"），缺的是基础设施三件套：**统一存储 / 单一写入口 / 检索**。

---

## 5. 三条反直觉结论

### 5.1 共享记忆的成本在"写"，不在"存"

- basic-memory 一次查询 8–11 s：不是数据库慢，是**每次都要起一个 Python 进程并检查项目同步**。
- ai-memory CLI 写一次 307 ms：其中大部分是**进程启动 + HTTP 往返**；服务端本身是毫秒级。
- 结论：**任何"每次工具调用起进程"的设计都进不了 agent 循环**；必须常驻（MCP server / 本地服务）。

### 5.2 语义检索是个"可选项"，而且很贵

- basic-memory：为了 200 条笔记的语义检索，**下载 104 秒的模型**，每次语义查询再花 8–13 秒。
- ai-memory：默认**不算 embedding**（202 条缺失），搜索是纯 FTS5；要用语义得自己配 provider。
- 结论：**先做 FTS5 关键词 + 结构化过滤**，语义作为 P2 的可选增强；不要把"向量库"当成共享记忆的入场券。

### 5.3 "共享"不是"同一张表"，是"作用域 + 污染检测"

- ai-memory 的 workspace/project/session 三级 + `audit-contamination`（专门找"session 的 cwd 属于另一个项目"）说明：多 agent 共享时，**最大的风险是写错作用域**，不是写冲突。
- 结论：设计时先定作用域与命名空间，再谈合并策略。

---

## 6. 风险与坑（实测到的）

| 坑 | 证据 | 影响 |
|---|---|---|
| **AGPL-3.0** | basic-memory 仓库许可 | 若把它的代码/服务并入产品并对内网提供服务，法务要评估 |
| 版本号不一致 | CLI 报 1.1.0，MCP server 报 4.2.6 | 排查问题时容易对不上文档 |
| 首次索引 203 s | 含 104 s 模型下载 | 首次启动体验差；离线环境直接失败 |
| 云路由超时 | 不加 `--local` 时 `project info` 9.3 s，加 `--local` 2.5 s（本机实测） | 国内网络下默认路径不可用，必须显式 `--local` |
| ai-memory 默认无向量 | `embeddings: 0 rows; 202 missing` | 语义检索要另配，别按 README 想当然 |
| CLI 每次 0.3 s | 100 次写 32.4 s | 高频写入要合并批量，别一 token 一写 |
| 81 MB 单文件 | 实测 exe 大小 | 分发/冷启动可接受，但塞进安装包要算体积 |

---

## 7. 对 TestStudio 的落地设计

### 7.1 目标形态

```
桌面(WPF) ─┐
TUI ───────┼─→ MemoryHub（进程内单例 / 本地 HTTP）
Web ───────┤      ├─ SQLite（WAL）+ FTS5 索引
子 Agent ──┘      ├─ memory.json（真源，保持现有格式）
                  └─ MCP tools：memory_search / memory_get / memory_append / memory_confirm
```

- **真源仍是 `memory.json`**（不迁移、不破坏现有 `Evidence/Proof`）。
- Hub 只做**索引 + 并发写 + 检索**；`memory.md` 视图保留。
- 作用域：`workspace`（工作区）→ `session`（会话）→ `global`（跨会话沉淀），默认只读 `session`，`global` 需显式提升。

### 7.2 分阶段

| 阶段 | 做什么 | 验收 |
|---|---|---|
| **P0**（不动存储） | 建 FTS5 索引表，索引现有 `memory.json`；新增 `memory_search` 工具（关键词 + 作用域过滤） | 200 条语料下 p95 < 100 ms；不存在的词返回空而不是"相似结果" |
| **P1**（单一写入口） | 所有写走 Hub（文件锁 / 单例）；跨进程（TUI 与桌面同时开）不丢写；冲突用现有 `MemoryConflict` 合并 | 4 路并发写 200 条，0 丢失；重复条目按 `Proof++` 合并 |
| **P2**（可选语义） | `sqlite-vec` + 本地小模型（按需下载，默认关）；语义结果必须带"来源 + 证据" | 模型缺失时自动降级 FTS5，不报错 |
| **P3**（对外共享） | MCP server 暴露记忆工具；给 Claude Code / Codex 用；加 `audit` 查跨项目污染 | 两个客户端读到同一条记忆；污染能被列出 |

### 7.3 明确不做

- 不引入 basic-memory 作为依赖（AGPL + Python 运行时）。
- 不整包嵌 ai-memory（81 MB + 27 个工具会撑爆上下文）。
- 不做"自动把所有对话写进记忆"——按 ai-memory 的经验，**写入要靠显式工具调用 + 审核**，否则记忆很快变成垃圾场。

---

## 8. 可勾选验收

- [ ] 同一台机器上，TUI 与桌面进程写入同一条记忆，另一侧 1 秒内可检索到
- [ ] 4 路并发写 200 条，最终条数 == 200，`Proof` 正确累加
- [ ] `memory_search("不存在的词")` 返回 0 条（不是"最相似"）
- [ ] 200 条语料、10 个查询，p95 < 100 ms（本机 ai-memory 实测 89 ms，可作为目标）
- [ ] 关掉 embedding 模型时，语义查询自动降级、不影响关键词检索
- [ ] 跨 workspace 检索默认关闭，显式 `--scope global` 才可见
- [ ] 索引可重建：删掉 SQLite，能从 `memory.json` 全量恢复

---

## 9. 未验证项

1. mem0 / MemOS / supermemory / cognee / mcp-memory-service / obsidian-second-brain **均未实装**，只有仓库元数据（stars/语言/许可），不能据此排名。
2. basic-memory 的 MCP 工具**实际调用延迟**未测（只做了 `initialize` + `tools/list` 握手，16 个工具）。
3. ai-memory 的 27 个工具只看了名字与 schema，**没跑 `memory_search` 的 MCP 调用**（用的是 CLI `search`，走同一 HTTP 服务）。
4. 两家在**多机共享**（服务端部署 + 多客户端）场景未测；本机只验证了"单机多进程"。
5. ai-memory 的 auto-improve / handoff 依赖 LLM provider，未配置、未验证效果。
6. 中文分词质量未评估（FTS5 用的是默认 tokenizer；"重试风暴"能命中，但词组切分未细看）。
7. 长期运行的内存/磁盘增长未测（只跑了 200 条）。

---

## 附：原始数据

| 文件 | 内容 |
|---|---|
| `outputs/cross-agent-memory-2026-12-13/bench-result.json` | basic-memory 安装/索引/查询/并发原始结果 |
| `outputs/cross-agent-memory-2026-12-13/bm-extra.json` | basic-memory 查询延迟明细 + MCP 握手（16 工具） |
| `outputs/cross-agent-memory-2026-12-13/ai-result.json` | ai-memory 服务启动/写入/并发/搜索原始结果 |

复现：`%TEMP%\qwenwork\mem\bench.py`、`ai_bench.py`、`bm_extra.py`（需先 `uv tool install basic-memory` 并解压 ai-memory Windows 包）。