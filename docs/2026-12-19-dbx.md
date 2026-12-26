# DBX 接入 yy：数据库操作指南（2026-12-18）

> 依据：DBX 官方文档 <https://dbxio.com/en/docs/cli>、<https://dbxio.com/en/docs/mcp>（2026-12-18 抓取）；yy 源码 `internal/mcp`、`internal/skills`、`internal/approval`、`internal/app`。
> 口径：`【源码】`读过 yy 实现；`【文档】`来自 DBX 官方文档；`【未验证】`本机尚未端到端跑通（见 §7）。

---

## 0. 结论

1. **yy 没有内置数据库能力**：`internal/tools/` 只有 `bash`、`files`、`git`、`script`、`search`、`ssh` 六类，没有任何 SQL / 连接 / schema 工具。要让 yy 操作数据库，只能外接 DBX。【源码】
2. **三条路线，能力不同**：MCP 给模型新增结构化工具；CLI 让模型借用 `bash`；Skill 只是“教会模型怎么用 CLI”。A 与 B 可同时开，DBX 侧共享同一份连接与安全策略。【文档】
3. **写权限有三重上限**：DBX 的连接级只读 / 生产保护 / 数据库权限，是 CLI 开关与 MCP 权限都突破不了的硬顶；yy 侧再加一层审批（`mcp__*` 不能“记住允许”）。【源码 + 文档】
4. **最容易踩的坑**：MCP 工具数超 15 走网关（要先 list 再 call）、Windows 注册必须用绝对路径、CLI 直连只覆盖部分数据库类型、CLI 不支持显式事务。【源码 + 文档】

| 路线 | 模型看到什么 | 写能力 | 适合 | yy 改造成本 |
|---|---|---|---|---|
| A. DBX MCP | `mcp__dbx__list_tools` / `mcp__dbx__call_tool`（工具多时）或 30+ 个 `mcp__dbx__*` | 由 DBX 权限档位决定 | 让模型自己看 schema、查数、解释计划 | 一条 `yy mcp add` |
| B. DBX CLI | 无新工具，走 `bash` | `--allow-writes` / `--allow-dangerous-sql` | 人工排障、脚本、CI | 零 |
| C. DBX Skill | 一个技能（提示层） | 最终仍走 `bash` | 让 CLI 用法稳定可复用 | 一条 `dbx agent setup` |

---

## 1. 路线 A：DBX MCP（推荐）

### 1.1 安装 MCP 服务

```powershell
# 原生二进制，无需 Node；装到 ~/.dbx/bin/dbx-mcp.exe
irm https://dbxio.com/install-mcp.ps1 | iex
dbx-mcp --version
```

替代方式：`npm i -g @dbx-app/mcp-server`（需 Node ≥ 18.18），或让 DBX Desktop 直接托管 HTTP 端点（Settings → MCP → HTTP Service，默认 `127.0.0.1:5225/mcp` + Bearer token）。【文档】

便携版 DBX 需设 `DBX_DATA_DIR` 指向 `DBX.exe` 旁的 `data` 目录（是目录，不是 `dbx.db` 文件）。

### 1.2 在 yy 注册

yy 的 MCP 定义只认用户级 `config.json`，**项目目录不能添加 MCP**（`internal/app/config.go:65-67`）。用 CLI 写最省事（`internal/mcp/cli.go:16-21`）：

```powershell
# stdio：GUI 进程不继承 shell 的 PATH，必须用绝对路径
yy mcp add dbx -- "C:\Users\Administrator\.dbx\bin\dbx-mcp.exe" --persistent

# 或 HTTP（DBX Desktop 已开启 HTTP Service）
yy mcp add dbx --url http://127.0.0.1:5225/mcp --header "Authorization: Bearer <token>"

yy mcp list
```

- `--persistent` 让 stdio 进程常驻，避免每次调用冷启动；`--idle-timeout <秒>`（默认 300）控制空闲回收，`--timeout <秒>`（默认 30）控制单次连接/列举/调用。
- 需要给子进程传环境变量时用 `--env KEY=VALUE`（可重复），例如 `--env DBX_DATA_DIR=D:\dbx\data`。

### 1.3 模型会看到什么

DBX MCP 暴露 30+ 个工具（`dbx_list_connections`、`dbx_list_tables`、`dbx_describe_table`、`dbx_query`、`dbx_explain_query`、`dbx_execute_query`、`dbx_open_session`…）。yy 默认阈值是 **15 个工具**（`internal/app/config.go:163`），超过就切成两个网关工具： <!-- facts:ignore -->

| 工具 | 作用 |
|---|---|
| `mcp__dbx__list_tools` | 列出该服务器的工具，一行一个（可带过滤） |
| `mcp__dbx__call_tool` | 传 `tool` + `arguments` 调用其中一个 |

想给模型直连每个工具，把 `config.json` 的 `mcp.gateway_threshold` 调高（0 或负数表示不收敛）。工具多时网关更省上下文，但会多一次往返。

### 1.4 权限双闸门

| 层 | 控制点 | 说明 |
|---|---|---|
| DBX | Settings → MCP → Permission management | 全局默认 + 连接/数据库级权限：read only / data read-write / full access；另有 connection read-only、production protection、危险 SQL 分类 |
| DBX | Capabilities | 按类别/工具集/单个工具关闭；客户端拿到的列表是过滤后的 |
| DBX | Access control | 只暴露选定连接与数据库；未选中的库跨库请求直接拒绝 |
| yy | 审批 | `mcp__*` 属动态执行面，**不能被“记住允许”**（`internal/approval/allow.go:49-62`），每次调用都要过审批 |
| yy | 配置来源 | MCP 只能由用户 `config.json` 定义（该文件由 yy 签名），项目文件加不进来 |

### 1.5 典型对话

```text
列一下我的数据库连接
local-pg 上有哪些表？
看一下 users 表结构，字段类型列全
统计最近 7 天订单数（只读）
给这条查询出执行计划
```

---

## 2. 路线 B：DBX CLI + `bash`

### 2.1 安装

```powershell
npm i -g @dbx-app/cli     # Node ≥ 18.18
# 或下载 packages-v* 的原生包，解压后 dbx.exe 直接用，无需 Node
dbx --version
dbx doctor
dbx capabilities          # 哪些类型可直连，以输出为准
```

### 2.2 常用命令

```powershell
dbx connections list --json
dbx schema list local --json
dbx schema describe local users --json
dbx query local "select count(*) as total from users" --json
dbx query local "select * from users" --limit 50 --timeout 10s --format csv
dbx query local --file .\query.sql --json
dbx context local --tables users,orders
```

`DBX_CONNECTION=local` 可省略连接名；`--json` / `--format csv` 给稳定机器输出；错误写 stderr 并非 0 退出。

### 2.3 写与危险 SQL

```powershell
dbx query local "update users set name='Ada' where id=1" --allow-writes
dbx query local "alter table users add column note text" --allow-writes --allow-dangerous-sql
```

- 默认 **只读**；`DROP` / `TRUNCATE` / `ALTER` 需要两个开关同时给。
- 开关**不能放大 DBX 里保存的权限**：连接级只读、生产保护、数据库权限仍是硬顶。
- CLI **不支持显式事务**（`BEGIN/COMMIT` 被拦）；需要多步会话/事务走 MCP 的 `dbx_open_session`。

### 2.4 yy 侧注意事项

- `bash` 在 `workspace_write` 模式下套 OS 沙箱（`workspace` + 每命令临时目录可写），DBX 数据目录是**只读**访问，通常没问题。
- 输出会按 `tool_output_max_chars` 截断，大结果集用 `--limit` 或先落文件再读。
- 设置里把「沙箱网络」设成“阻断（代理）”时，直连数据库可能失败；MCP 是独立进程，不受这条设置影响。

---

## 3. 路线 C：DBX 官方 Skill

```powershell
dbx agent setup --skills-dir "$env:USERPROFILE\.yy\skills"
dbx agent status
yy skill list          # 应出现 dbx
```

- yy 的技能根是 `%USERPROFILE%\.yy\skills`（`internal/skills/cli.go:27-58`）；项目内还读 `.agents\skills` 与 `.yy\skills`（需先信任该目录）。
- Skill 只解决“模型知道何时、如何调 CLI”，**执行仍走 `bash`**，审批、沙箱、红线一个不少。
- DBX 会拒绝覆盖被本地改过的 Skill（`SKILL_MODIFIED`），升级用 `--force`；`setup` 全程离线，可重复执行升级。

---

## 4. 安全模型对照

| 风险 | 控制 |
|---|---|
| 模型误删/误改 | DBX 权限档位 + 危险 SQL 分类 + `--allow-*` 双开关；CLI 旗标不能越权 |
| 连到生产库 | DBX 生产检测 / connection read-only / production protection（与档位独立） |
| 越权读别的库 | MCP access control 的数据库范围；跨库请求拒绝 |
| 模型偷偷跑工具 | yy 对 `mcp__*` 每次审批，不可记住；bash 同样要审批（按模式） |
| 项目投毒 | 项目不能加 MCP、不能加 hooks；MCP 只来自用户签名的 `config.json` |
| 凭据外泄 | 凭据留在 DBX 存储（`dbx.db`），不进模型上下文；deep link 带密码时别贴日志/聊天 |
| 审计 | yy 审计记录 MCP 调用与 bash 命令；DBX 侧另有自己的策略日志 |

---

## 5. 常见坑

| 坑 | 处理 |
|---|---|
| 工具突然变成 `list_tools`/`call_tool` | 正常，超过 15 个工具自动收敛；要直连调高 `mcp.gateway_threshold` | <!-- facts:ignore -->
| `mcp__dbx__*` 调不通 | 先 `dbx doctor`；确认 `DBX_DATA_DIR`；确认用的是**绝对路径**注册 |
| 连接名对但查询报找不到 | 连接 ID 与显示名是两回事；CLI 列表不给 ID，改连接要用 MCP `dbx_list_connections` |
| 某些库 CLI 查不了 | CLI 直连仅部分类型（PostgreSQL/Redshift/MySQL/Doris/StarRocks/Manticore/SQLite/rqlite/KWDB/QuestDB）；其余要 Desktop bridge 或 Agent/JDBC 组件，`dbx capabilities` 为准 |
| Redis 不能用 `dbx query` | 用 MCP 的 Redis 工具或 DBX 工作区 |
| `dbx open` 报 `DBX_NOT_RUNNING` | 它是 Desktop UI 操作，必须开着 DBX |
| 事务跑不了 | CLI 不支持显式事务；用 MCP `dbx_open_session`（MySQL 原生连接才支持显式事务） |
| 结果被截断 | `--limit` / `--format csv` / 落文件；或调 `tool_output_max_chars` |

---

## 6. 验证清单

```powershell
# 1) DBX 侧
dbx doctor
dbx connections list --json
dbx query <conn> "select 1 as ok" --json

# 2) yy 侧（MCP）
yy mcp list                     # 出现 dbx，command 为绝对路径
# 在 yy 里问：「列出 dbx 的工具」→ 应触发 mcp__dbx__list_tools 审批

# 3) yy 侧（Skill，可选）
yy skill list                   # 出现 dbx
```

通过标准：能列出连接、能读一张表的结构、能跑一条只读查询；写操作在 DBX 未开写权限时应被拒绝。

---

## 7. 未验证项

1. **端到端未跑通**：本文的 DBX 命令来自官方文档，本机未安装 `dbx-mcp` / `dbx` 并连接真实数据库。【未验证】
2. **工具数量与名字以版本为准**：DBX 迭代快，`dbx_*` 工具集合、`capabilities` 覆盖的数据库类型都可能变；以 `dbx capabilities --json` 为准。
3. **网关阈值对 DBX 的实际效果未验证**：按源码 30+ 工具会收敛，但未实测 list/call 两跳的模型成功率。
4. **MCP 常驻进程的内存占用未测**（`--persistent` 的代价）。
5. **Windows 沙箱与 `dbx` 的交互未验证**：DBX 若把缓存写到工作区外，`workspace_write` 模式下可能被沙箱拒绝写（读一般不受限）。
6. **DBX Desktop 的 HTTP 端点**（token/端口）未在本机开启验证。

---

## 附录 A：命令速查

| 目的 | 命令 |
|---|---|
| 诊断 | `dbx doctor --json` |
| 能力 | `dbx capabilities --json` |
| 连接 | `dbx connections list --json` |
| 表 | `dbx schema list <conn> --json` |
| 结构 | `dbx schema describe <conn> <table> --json` |
| 查询 | `dbx query <conn> "<sql>" --json [--limit N] [--timeout 10s]` |
| 写 | `dbx query ... --allow-writes` |
| 危险 | `... --allow-writes --allow-dangerous-sql` |
| 装 Skill | `dbx agent setup --skills-dir "$env:USERPROFILE\.yy\skills"` |
| yy 注册 MCP | `yy mcp add dbx -- "<abs>\dbx-mcp.exe" --persistent` |

## 附录 B：引用位置

| 事实 | 位置 |
|---|---|
| yy 无数据库工具 | `internal/tools/`（仅 bash/files/git/script/search/ssh） |
| `yy mcp add` 语法 | `internal/mcp/cli.go:16-21` |
| MCP server 字段 | `internal/mcp/config.go`（command/args/env/url/headers/persistent/idle_timeout_s/timeout_s） |
| 网关阈值 15 | `internal/app/config.go:152-174` |
| MCP 只认用户配置 | `internal/app/config.go:65-67` |
| `mcp__*` 不可记住 | `internal/approval/allow.go:49-62` |
| 技能根 | `internal/skills/cli.go:27-58` |
| 沙箱网络阻断 | `internal/app/sandboxnet.go` |
| DBX CLI/MCP 行为 | <https://dbxio.com/en/docs/cli>、<https://dbxio.com/en/docs/mcp> |