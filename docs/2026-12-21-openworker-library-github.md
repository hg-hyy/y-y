# OpenWorker 调研：资料库、调研报告与 GitHub 连接

> 调研对象：`D:\github\openworker`（andrewyng/openworker），MIT，桌面 AI 同事 + Rust harness SDK。
> 问题：yy 如何实现资料库、读资料、整理资料、生成调研报告、连接 GitHub。
> 方法：源码阅读 + 体量统计；**未运行** OpenWorker，未做端到端实测。

## §0 结论

1. **OpenWorker 没有"资料库"模块**。它的资料库就是受权限约束的文件夹：多根、默认只读、附件有硬上限、`read_file` 带行号、`grep` 感知 `.gitignore`、长期记忆单独存 SQLite。全仓库 `rg` 找不到向量库 / BM25 / RAG 存储。
2. **它也没有"报告生成器"**。调研报告 = 让 agent 在工作目录写一个 `brief.md`，写前弹审批（`README.md:87`）。能力来自模型 + 文件工具 + skill。
3. **GitHub 连接器是读写分离的 10 个工具**，读 4、写 6；鉴权"手填 PAT 优先，否则云端 relay 换短时 installation token"；**没有 code search**，读代码靠 `github_clone` 后本地 grep。
4. **yy 缺的不是检索算法**，而是三件事：库目录与导入管线、可引用的读（`lib:<id>#L12`）、去重/聚类与报告引用校验。向量库可以最后再议。
5. **GitHub 今天就能通**（MCP，零代码），但 `mcp__*` 永不可"记住允许"（`internal/approval/allow.go:85-95`），每次读都要点审批；想顺手必须做内置连接器。

## §1 OpenWorker 定位与规模

| 项 | 实测 |
|---|---|
| 体积 | 76.2 MB / 3,243 文件 |
| Python | 609 个 `.py`；`coworker/` 266 文件 / **105,864 行** |
| Rust | 578 个 `.rs`；`harness/` **234,446 行** + 1.7 万行 TS SDK |
| 前端 | `surfaces/gui` 约 77,627 行 TS/TSX；`workerbots` 25,779 行 |
| 结构 | `coworker/`（引擎·工具·连接器·记忆·自动化）、`harness/`（Rust 运行时 + SDK）、`surfaces/gui/`（Tauri 桌面壳）、`skills/`、`workerbots/` |
| 定位 | 本地优先的桌面 AI 同事；治理四层（硬红线 → 逐次审批 → 常驻规则 → 允许清单）+ OpenShell/macOS/Windows 沙箱（`README.md:100-108`） |
| 许可 | MIT（`README.md:217`）——思路与代码都可借，无 AGPL 传染问题 |

## §2 它的"资料库 → 阅读 → 整理 → 报告"

| 环节 | 做法 | 证据 |
|---|---|---|
| 建库 | 会话选一个工作目录，再用 "Give access to a folder" 加多个根，**默认只读**，要写显式勾选 | `docs/desktop/guides/sessions-files.md` |
| 导入 | 附件直接进上下文，硬上限：8 个附件、图片 12M 字符、PDF 15M、单文本 200k | `coworker/attachments.py:15-18` |
| 阅读 | `read_file` 返回 `cat -n` 行号、大文件按窗口续读、多根绝对路径可达；`list_files` 连目录一起列（修 OPE-203"顶层只有一个子目录时看着像空的"） | `coworker/tools/files.py:1-14` |
| 检索 | `grep`：有 ripgrep 用 ripgrep（自动跳过 `node_modules`/`target`），没有则 Python 遍历；返回 `file:line:text` | `coworker/tools/search.py:1-3` |
| PDF | 模型不支持 PDF 时本地降级：抽文本（pypdf）或逐页转图（pypdfium2），**文件不出机器**，按内容哈希缓存 | `coworker/pdf_support.py:1-14` |
| 长期记忆 | `remember` / `memory_update` / `memory_forget` / `memory_read`；按 workspace/global 分域；索引模式只放摘要，正文按 id 取 | `coworker/memory/tools.py:1-8` |
| 整理方法 | 写进 skill：文件夹即真身，项目级 `<workspace>/.coworker/skills`、全局 `state_dir()/skills`；上传先暂存再确认 | `coworker/skills/store.py:1-8` |
| 出报告 | agent 在工作目录写 `brief.md`；提示词明确"改前先问"，写动作走审批 | `README.md:87` |
| 找资料 | GitHub / Slack / 邮件 / 日历连接器 + MCP；README 用例即"notes/files → briefs/reports" | `README.md:66-68`、`docs/desktop/guides/connectors.md` |

两条值得抄的判断：

- **"大目录让 agent 选读，比把整个目录塞进上下文更有用"**（`sessions-files.md`）。这和"什么都做 embedding"是两条路。
- **附件是"一次性投喂"，库是"可反复检索"**。附件上限（8 个 / 12M / 15M / 200k）本身就是"别把库塞进上下文"的证据。

## §3 GitHub 连接器

| 工具 | 读/写 | 说明 |
|---|---|---|
| `github_search` | read | 只搜 issues / PR / repositories，**不搜代码** |
| `github_get_issue` | read | 读 issue 或 PR |
| `github_list_commits` | read | 活动摘要用 |
| `github_clone` | **write** | 注释写明"写整棵树到本地磁盘"（OPE-111） |
| `github_pull` / `github_push` | write | 更新已有 clone / 推分支 |
| `github_create_issue` / `github_reply` / `github_review` / `github_open_pr` | write | 对外动作，全部走审批 |

来源：`coworker/connectors/tool_defs.py:169-243`、实现 `coworker/connectors/integration_tools.py:610-1100`。

鉴权三级阶梯（`integration_tools.py:442-472`）：

1. 手动 PAT（`github:default.token`）优先，**不改写**；
2. 否则 `mode=relay`，向云端换 **短时 installation token**，只在内存缓存、不落盘；
3. 都没有就返回 "github is not connected"。

**关键取舍：不做 code search。** GitHub 代码搜索要专门鉴权、配额紧，OpenWorker 直接 `github_clone` + 本地 grep。这条对 yy 直接适用。

## §4 yy 现状与差距

| 能力 | yy 现状 | 差距 |
|---|---|---|
| 建库 | 无库概念；`read_file` 被 `sandbox.Guard{Root}` 限死在工作区（`internal/tools/files.go:50-83`） | 库放工作区外就读不到：要么放项目内，要么加受控 root |
| 阅读 | `read_file` 每次上限 8000 字符（`internal/app/agent_tools.go:56`），支持 offset/tail | 无行号返回、无 outline、无 `lib:` 引用 |
| 检索 | `grep`、`glob`（`internal/tools/search.go`） | 无按条目/标签检索，无摘要层 |
| 记忆 | `memory_*` 五工具；单条 16 KB、单域 100 条、索引 4 KB（`internal/memory/memory.go:39-48`） | 装"事实"不装"资料"，长文档放不进 |
| 报告 | 写文件到工作区，`outputs/` 存长命令输出 | 无模板、无引用校验 |
| skill | `internal/skills`：`<dir>/*/SKILL.md`，后出现的按名覆盖先出现的（`internal/skills/skills.go:1-4`） | 可直接放 `research-report` |
| GitHub | 无连接器；只有 MCP 客户端（`yy mcp add …`，`internal/mcp/cli.go:16-30`） | `mcp__*` 不可记住（`allow.go:85-95`），每次弹审批 |
| 密钥 | `auth.json` 用 DPAPI 密封（`internal/app/authfile.go:145-180`） | 可复用存 PAT，不需要新建密钥库 |

## §5 yy 落地方案

### 5.1 库目录 schema（P0）

放项目内，绕开 `Guard.Root` 限制：

```
<project>/.yy/library/
  index.jsonl            # 一行一条：id/title/source/url/sha/tags/summary/lines
  items/<id>.md          # frontmatter + 正文（统一 Markdown）
  raw/<sha>.<ext>        # 原字节，去重靠它
  INDEX.md               # 人读目录，按 tag/日期分组
  problems.md            # 整理产出：重复/孤岛/无源/过期
```

`items/<id>.md` 头：

```yaml
id: sha256:8f3c1a2b9d0e        # 内容哈希前 12 位，天然去重
title: RustXNG README
source: file | url | github | manual
origin: https://github.com/.../README.md
fetched_at: 2026-12-21T10:00:00+08:00
tags: [search, rust]
summary: 自托管元搜索，38 引擎，无中文源
lines: 137
```

`index.jsonl` 一行：

```json
{"id":"sha256:8f3c1a2b9d0e","title":"RustXNG README","source":"url","tags":["search"],"summary":"…","lines":137,"path":"items/8f3c1a2b9d0e.md"}
```

引用约定：`[S1] lib:8f3c1a2b9d0e #L12-L20`。报告里没有 `lib:` 的断言一律标"无源"。

### 5.2 P0：库与读（1 个包 + 5 个工具）

| 项 | 内容 |
|---|---|
| 新包 | `internal/library/`：`store.go`（写入/去重/sha）、`index.go`（检索与排序）、`organize.go`（P1） |
| 新工具 | `internal/app/librarytools.go`：`library_add`、`library_search`、`library_open`、`library_tag`、`library_index` |
| 复用 | `fetch_url` 抓 URL、`read_file` 读原始文件、`write_file` 落库、`memory_*` 存"库索引摘要" |
| 检索 | 先做 trigram + 词频（纯 Go），不上向量；千条以内足够 |
| 验收 | 导入 20 份资料，能按 `lib:` 引用到具体行；`library_search` 中文召回抽样 20 条 |

### 5.3 P1：整理

`library_organize` 三步：

1. **精确去重**：同 `sha` 合并，保留最早 `fetched_at`；
2. **近似去重**：5-gram shingle + MinHash/Jaccard，阈值 0.85 只提示不自动删；
3. **聚类 + 摘要**：按 tag/来源聚簇，每簇 3–5 行摘要写进 `INDEX.md`，同时产 `problems.md`（重复 / 孤岛 / 无源 / 过期）。

验收：对同一批 20 份资料跑两遍，第二遍零变更（幂等）；`problems.md` 至少抓出一组人为构造的重复。

### 5.4 P2：调研报告

- 新 skill `research-report/SKILL.md`（`~/.yy/skills/` 或项目 `.yy/skills/`，`internal/skills` 的 Discover 自动按名覆盖）；
- 固定大纲：结论 → 证据表（每行带 `lib:`）→ 对照 → 未验证 → 来源；
- 硬规则：任何数字必须来自 `library_search` / `library_open` 的返回，禁止凭记忆写；
- 产出 `reports/<date>-<topic>.md`，写前审批；
- `report_lint`（先做 eval 用例，不做工具）：每个 `lib:` 必须存在、每条结论至少一个引用、未验证项非空；
- 并行读库用现成的 `fanout` / `research`：一个子代理读一个簇，主 agent 只收带引用的摘要。

### 5.5 P3：GitHub（两条路线）

**路线 A：MCP，今天可用（0 行代码）**

```powershell
yy mcp add github -- C:\tools\github-mcp-server.exe stdio
yy mcp add github -- npx -y @modelcontextprotocol/server-github --env GITHUB_PERSONAL_ACCESS_TOKEN=ghp_xxx
```

- 代价：`mcp__github__*` 不可记住（`allow.go:87`），**每次调用弹审批**；
- 建议加 `--persistent` 降低冷启动；
- 适合"一周用两次"的场景，不适合把 GitHub 当日常资料源。

**路线 B：内置连接器（推荐）**

| 项 | 设计 |
|---|---|
| 新包 | `internal/github/`：REST v3 客户端、ETag 缓存、`X-RateLimit-Reset` 退避、分页上限 100 |
| 读工具 | `github_repo`、`github_search`（issues/PR/repo）、`github_file`、`github_issue`、`github_pr_diff`、`github_commits` |
| 写工具 | `github_comment`、`github_create_issue`、`github_open_pr`、`github_review` |
| 鉴权 | PAT 存 DPAPI 密封的 `auth.json`（复用 `authfile.go:145-180`），暂不做 OAuth/App |
| 审批 | 读按 `fetch_url` 的网络模式可配置；**写一律 ASK**；`github_clone` 归"写本地磁盘" |
| 入库 | `library_add github:owner/repo@ref` → clone 到 `raw/git/…`；issue/PR 转 `items/<id>.md`，`origin` 记 URL |

## §6 三个取舍

| 取舍 | 选择 | 理由 |
|---|---|---|
| 要不要向量库 | **先不要** | OpenWorker 没有；千条级 trigram/BM25 够用；向量成本在切块、重建、跨模型一致性 |
| 要不要把资料灌进上下文 | **不要**，只给索引摘要 + 按需打开 | 附件上限与"大目录让 agent 选读"是同一条经验 |
| GitHub 要不要 code search | **不做**，clone 后本地 grep | API 鉴权与配额都麻烦，本地 grep 还能复用现有截断/外置 |

## §7 证据等级与未验证

证据等级：

- OpenWorker 结构、规模、行数、GitHub 工具清单与鉴权阶梯：**实测**（本机统计 + 源码阅读）。
- "没有 RAG/向量库"：**反向证据**（`coworker/` 全量 `rg embedding|vector_store|rag|bm25` 只命中 provider 的模型元数据），不是官方声明。
- yy 现状：**源码**（`files.go:50-83`、`agent_tools.go:56`、`memory.go:39-48`、`allow.go:85-95`、`skills.go:1-4`）。
- 方案里的性能与成本：**未实测**。

未验证：

1. OpenWorker 是否在 `coworker/` 之外有隐藏索引（未审 10.5 万行全部）。
2. yy 的 8000 字符上限是否可配置（只看到工具描述，未追常量）。
3. 官方 GitHub MCP 服务器的 Windows 二进制名与参数（未安装实测）。
4. trigram 对中文语料的召回（yy 用户以中文为主，需专门测）。
5. GitHub 写工具与 `policy.IsDangerous` 的交互（未构造用例）。

## §8 下一步

1. 落 P0：`internal/library` + 五个工具，导入 20 份资料验证 `lib:` 引用可用。
2. 落 `research-report` skill 与 `report_lint`，用现有 docs 做一次"库→报告"端到端。
3. GitHub 先按路线 A 接一次真用，统计审批弹窗次数，再决定路线 B 的工具集。
4. 若 P0 稳定，再评估 P1 的近似去重阈值（0.85 是拍的，需用真实重复样本校准）。