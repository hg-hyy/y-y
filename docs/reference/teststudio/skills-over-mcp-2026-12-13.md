# Skills over MCP 调研：规范、现状、对 TestStudio 的落地（2026-12-13）

> **快照说明**：本文为 TestStudio 仓库 2026-12-11 前后的调研摘录，只作历史参考、不随其后提交更新；最新源码级交叉验证见 [`2026-12-24-yy-vs-teststudio-agent-compare.md`](../../2026-12-24-yy-vs-teststudio-agent-compare.md) §20（2026-12-24，TS `11211f03`）。

> 调研对象：Anthropic 2026-11-24 公告 + MCP 官方 Skills 扩展规范（SEP-2640）+ 本仓库技能与 MCP 实现
> 证据标注：**【规范】**= modelcontextprotocol.io/extensions/skills（已抓取全文）；**【公告】**= claude.com 官方文章；
> **【实测】**= 本机脚本/反射跑出来的数字；**【推断】**= 由代码结构推出，未端到端验证。

---

## 0. 结论

1. **这不是新协议，是 MCP 的一个官方扩展**：`io.modelcontextprotocol/skills`（SEP-2640，已 Final）。只新增两个方法 `skills/list`、`skills/get`，技能正文与附件仍走既有的 `resources/read`。
2. **它解决的是"分发"而不是"能力"**：本地 `SKILL.md` 早就能用；扩展的价值是让技能跟服务器一起版本化、集中更新、跨机器共享，并且**按需付费上下文**（先目录、再正文、再附件）。
3. **你的技能结构已经基本合规**【实测】：17 个技能 / 110 个文件 / 4.46 MB，`name == 目录名` 全对、description 全非空、最大 2.79 MB / 44 文件（限额是 512 文件 / 16 MiB）。只有 `_third-party/` 不含 `SKILL.md`，发布时必须排除。
4. **但有一个会直接破坏 digest 的坑**【实测】：110 个文件里 **72 个是 CRLF**、1 个带 BOM，而仓库 `.gitattributes` 强制 `* text=auto eol=lf` + 本机 `core.autocrlf=true`。同一份技能在 Windows 工作区与 Linux 检出后**字节不同** → manifest 的 sha256 不同 → 客户端的"批准绑定 manifest"会被判成"内容变了"。
5. **.NET SDK 还没封装，但已经够用**【实测】：`ModelContextProtocol` 2.4.1 里搜不到 `skills/list`，但有 `ServerCapabilities.Extensions`、`McpServerOptions.RequestHandlers`、`McpServerRequestHandler{Method,…}`、`McpClient.SendRequestAsync`。**自己接，不用等 SDK。**
6. 建议：**先做"发布"（A），不做"消费"（B）**。你的技能是 QA 领域知识（SUT 回归、原理图审计、PLC），价值在"别的 agent 能用、团队集中更新"；消费外部技能的收益要等有供给方再说。

---

## 1. 这次发布到底是什么

| 项 | 内容 | 证据 |
|---|---|---|
| 时间 | 2026-11-24 | 【公告】 |
| Skills over MCP | Claude / Claude Code **public beta**；Pro/Max/Ultra 默认开，Team 需管理员开启，Enterprise 稍后 | 【公告】 |
| Tasks | **GA**（长任务后端执行 + 轮询 + 中途要输入） | 【公告】【规范】 |
| Elicitation | **GA**（服务器中途向用户要输入/确认） | 【公告】 |
| File Uploads | 即将推出（文件不过上下文窗口，直接给服务器） | 【公告】 |
| 规范身份 | 扩展 id `io.modelcontextprotocol/skills`，SEP-2640 Final，`ext-skills` 仓库维护 | 【规范】 |
| 协议版本 | 示例按 `2026-07-28` 或更新（stateless，每请求带 `_meta`） | 【规范】 |

公告里的 700M/月 SDK 下载、10k+ connectors 是**厂商自述**，本文未独立验证。

---

## 2. 协议拆解（实现要照这个来）

### 2.1 能力声明

服务器**必须**同时声明 `resources` 和扩展；`directoryRead` 可选（默认 false）【规范】：

```json
{ "capabilities": {
    "resources": {},
    "extensions": { "io.modelcontextprotocol/skills": { "directoryRead": true } }
} }
```

### 2.2 `skills/list`

返回**目录**，不是正文。每条含【规范】：

- `uri`：技能 `SKILL.md` 的资源 URI（建议 `skill://<name>/SKILL.md`，也可用别的 scheme）
- `frontmatter`：YAML 头**原样**返回（含 `name`、`description` 及自定义字段）
- `resources`：完整文件清单 `[{uri, digest: "sha256:…", size}]`，或字符串 `"dynamic"`
- 结果级：`resultType: "complete"`、`ttlMs`、`cacheScope`，支持分页 `nextCursor`

**清单必须完整**（含 `SKILL.md` 和每个附件），客户端不需要再调 `skills/get` 补元数据。

### 2.3 `skills/get`

按 URI 取单条，形状同 list 的元素。**未在列表里的技能也必须能按 URI 取到**；未知 URI 返回 `-32602`。

### 2.4 `resources/read`

读 `SKILL.md` 或附件，`mimeType: text/markdown` 等；相对引用按技能根解析（`references/checklist.md` → `skill://code-review/references/checklist.md`）。

### 2.5 `resources/directory/read`（可选）

列目录直接子项；子目录 `mimeType: inode/directory`；**不能**把实时目录结果当作扩展后的 manifest。

### 2.6 完整性与批准（最容易做错的部分）

客户端**必须**【规范】：

1. 文件读取限制在保留的 manifest 内；
2. 每次使用前校验**原始字节的 size 与 sha256**；
3. 逐字段比对 `SKILL.md` frontmatter 与条目里的 `frontmatter`；
4. **批准绑定整份 manifest**（URI+digest 集合）；文件新增/删除/变化 → 批准失效，重新批准；
5. 缓存必须不可被模型/工具/其他用户修改，或每次访问校验；
6. **缓存目录必须排除在本地技能扫描路径之外**，并保留 MCP 来源。

规范原话要记住：**digest 只证明"与服务器清单一致"，不证明"内容可信"**。

### 2.7 身份与安全

- 技能身份 = **服务器身份 + URI**；`name` 只是标签，不保证唯一；
- 同名技能不得静默互相替换；
- 读取必须绑定到来源服务器（host 分配的标签）；跨服务器读取要**显式逐次批准**；
- 技能内容视为**不可信输入**；`allowed-tools` 这类授权要**逐技能**用户批准；
- 嵌套技能要重新征求同意——读它的 `SKILL.md` 不等于激活它。

### 2.8 限额

服务器**不应**超过 **512 文件 / 16 MiB 每技能**（含 `SKILL.md`），客户端必须支持到这两个上限【规范】。

### 2.9 Tasks（同一批发布，和技能互补）

状态机：`working → input_required → completed / failed / cancelled`；服务器返回 `resultType: "task"` + `taskId` + `ttlMs` + `pollIntervalMs`，客户端 `tasks/get` 轮询、`tasks/update` 回答 `inputRequests`、`tasks/cancel` 取消（协作式）【规范】。

对 TestStudio 的直接意义：**跑回归/跑长用例**这类几分钟的活，正是 Tasks 的形状——技能告诉 agent"怎么跑"，Tasks 让"跑"不阻塞对话。

---

## 3. 与本地 `SKILL.md` 的差别

| 维度 | 本地技能 | Skills over MCP |
|---|---|---|
| 分发 | 拷贝到每台机器 / 随仓库 | 服务器更新即生效，客户端零安装 |
| 版本 | git（每人可能不同步） | 服务器发布 + digest + `ttlMs` |
| 发现成本 | 扫目录 | `skills/list` 一条 | 
| 正文成本 | 读文件 | `resources/read`（同样按需） |
| 信任 | 本地文件（仍可能是投毒） | 显式来源 + 批准绑定 manifest |
| 离线 | 可用 | 不可用（除非缓存，且缓存要校验） |
| 执行 | 本地脚本，权限=本机 | 远程内容不可信；`allowed-tools` 需批准 |
| 适用 | 单机、少而稳定 | 多机、团队共享、频繁更新 |

**什么时候不值得**：技能只有几个、只有你一个人用、天天改——本地文件更简单，MCP 只会增加一层审批和缓存。

---

## 4. TestStudio 现状（实测）

### 4.1 技能盘点

`src/Agent/Templates/DefaultSkills/`：

| 指标 | 值 |
|---|---|
| 目录数 | 18 |
| 有效技能（含 `SKILL.md`） | **17** |
| 无 `SKILL.md` 的目录 | `_third-party/`（只有 md/txt，应为署名/许可） |
| 文件总数 | 110 |
| 总字节 | 4,464,375（4.46 MB） |
| 最大技能 | `electrical-schematic-gen`：44 文件 / 2.79 MB |
| 次大 | `mindflow-diagram`：37 文件 / 1.39 MB |
| `name == 目录名` | **17/17 通过** |
| description 非空 | **17/17 通过** |
| 超 512 文件 / 16 MiB | **0** |
| 附件类型 | `.md .mjs .js .css .html .xml .json .py` |
| frontmatter 额外字段 | `license`、`source`、`version`、`compatibility`、`agent_created`（规范要求原样保留） |

### 4.2 会破坏 digest 的字节问题

| 指标 | 值 |
|---|---|
| 含 CRLF 的文件 | **72 / 110** |
| 带 UTF-8 BOM 的文件 | 1 |
| 非 ASCII 路径 | 0（URI 不用转义了） |
| `.gitattributes` | `* text=auto eol=lf`；仅 `.bat/.cmd` 为 CRLF |
| 本机 `core.autocrlf` | `true` |

**后果**：manifest 如果在 Windows 工作区对"工作区字节"算 sha256，Linux 检出后同一技能 digest 全变 → 客户端认为 manifest 被改 → 撤销批准 / 拒绝加载。**必须先定"字节的权威来源"**（见 §6.1）。

### 4.3 运行时与 MCP 现状

| 事实 | 位置 | 含义 |
|---|---|---|
| 安装技能时从模板复制到数据根的 `SkillTemplates` 分类 | `SkillService.EnsureDefaultSkills()` | 对外应发布**已安装**技能，不是仓库模板 |
| 技能可带脚本，执行超时 10 分钟 | `SkillService.cs` `ScriptTimeoutMinutes` | 远程技能=可执行内容，安全等级要提高 |
| `mcp-serve` 只挂 `ReadOnlyMcpTools` | `McpServerRunner.cs:54` | **只暴露工具，没有 resources/prompts**，所以现在连"能读文件"都还没有 |
| 已有 MCP 客户端 | `Agent/Tools/McpLoader.cs`（`McpClient.CreateAsync`） | 消费侧有落脚点 |
| SDK | `ModelContextProtocol` **2.4.0**（仓库）/ 最新 2.4.1 | 见 §4.4 |

### 4.4 SDK 能力（反射实测 2.4.1）

| 检查 | 结果 |
|---|---|
| 含 `skills/list` / `skills/get` / `resources/directory/read` 字面量 | **否** |
| `ServerCapabilities.Extensions`（`IDictionary`） | **有** → 能声明扩展 |
| `DiscoverResult{SupportedVersions, Capabilities, ResultType, Ttl, CacheScope}` | **有** → SDK 已说 `server/discover` 这套 |
| `McpServerOptions.RequestHandlers`（`IList<McpServerRequestHandler>`） | **有** → 能注册自定义方法 |
| `McpServerRequestHandler{ Method, RoutingNameParameter, Handler }` | **有** |
| `McpClient.SendRequestAsync(string method, …)` | **有** → 客户端能自己发 `skills/list` |
| `McpClient.ListSkillsAsync` | **没有** |

结论：**协议层可自实现，SDK 只是没封装。**

---

## 5. 三条路线

| 路线 | 做什么 | 收益 | 代价 | 建议 |
|---|---|---|---|---|
| **A. 发布**（TestStudio 当 server） | `mcp-serve --with-skills` 暴露 17 个技能 | 团队/别的 agent 直接用你的 QA 方法论；改一处全体生效 | manifest+digest+审批+缓存一套（~800 行 + 测试） | **先做** |
| **B. 消费**（TestStudio 当 client） | 从中心服务器拉技能给自家 agent | 统一知识源 | 审批 UI、缓存隔离、注入风险 | 等有供给方 |
| **C. 不做** | 保持本地文件 | 零成本 | 分发靠拷贝，团队易漂移 | 若只有你一个人用 |

---

## 6. 若做 A：落地设计

### 6.1 先定"字节权威"（否则 digest 必炸）

三选一，**必须显式选**：

1. **发布时做归一化**：读入后 `\r\n → \n`、去 BOM，再算 digest，也按归一化后的字节提供服务。副作用：与工作区文件不完全一致，但跨平台稳定。
2. **发布构建产物**：`dotnet publish`/打包时生成 `skills.bundle`（固定字节 + 预计算 digest），运行时只读 bundle。最稳，也最像"服务器发布"。
3. **只对 git blob 算**（`git cat-file blob`）：一致性最好，但运行时依赖 git，服务器部署不适用。

推荐 **2**，退而求其次 **1**。验收里要有一条：Windows 与 Linux 产出的 manifest 完全一致。

### 6.2 服务端结构（新增，不改现有工具行为）

| 模块 | 职责 | 估算 |
|---|---|---|
| `Agent/Mcp/SkillManifest.cs` | 扫描已安装技能根；解析 frontmatter；算 sha256/大小；过滤 `_third-party`、隐藏目录、`.git`；启动时构建 + mtime 失效重建 | 250 行 |
| `Agent/Mcp/SkillCatalog.cs` | `skills/list`（分页/过滤）、`skills/get`（按 URI，含未列出）、URI↔路径映射、name 冲突处理 | 180 行 |
| `Agent/Mcp/SkillResources.cs` | `resources/read` + 可选 `resources/directory/read`；**强制 manifest allowlist**（防 `..`、绝对路径、符号链接逃逸） | 200 行 |
| `McpServerRunner` 接线 | `--with-skills` 开关；`ServerCapabilities.Extensions["io.modelcontextprotocol/skills"]`；`RequestHandlers` 注册；`resources` 能力 | 80 行 |
| 测试 | manifest 稳定性、digest 校验、未知 URI `-32602`、路径穿越、上限、CRLF 归一 | 200 行 |

**URI 方案**：`skill://<dir-name>/SKILL.md`（目录名已是 kebab-case，无中文/空格，实测 0 个非 ASCII 路径）。`name` 冲突时以 `uri` 为准，不合并。

**缓存头**：`ttlMs = 300000`、`cacheScope = "public"`（技能不含用户私有数据的话；含的话用 `private`，两者语义不同）。

**版本**：把 frontmatter 的 `version` 原样带出；内容一变 digest 就变，客户端自然会重新批准——不要试图"悄悄更新"。

### 6.3 安全清单（按规范 MUST 逐条）

1. 所有 `resources/read` 只允许 manifest 内 URI；解析后必须仍在技能根下（realpath 校验）。
2. 技能内容按不可信处理：不要在服务端把技能里的脚本当"可信代码"执行。
3. 跨服务器读取不提供；如果要，需要客户端显式批准（那是客户端的事，服务端只保证来源标记）。
4. 同名技能不允许静默覆盖：manifest 里 name 重复 → 启动时报错，而不是取最后一个。
5. 限额：单技能 > 512 文件或 > 16 MiB 直接拒绝发布（现在最大 2.79 MB，安全）。

### 6.4 客户端（若做 B）

- 连接后读 `server/discover` 的 `capabilities.extensions`；有 skills 才调 `skills/list`。
- 只在用户/模型**选定**时 `skills/get` + `resources/read`，**不预取**（规范 MUST NOT）。
- 校验 size/digest/frontmatter；失败即拒绝并刷新条目。
- 缓存目录独立（如 `%APPDATA%/TestStudio/mcp-skills/<server>/`），**不得**加入本地技能扫描根。
- 命名空间 `server:skill`；与本地同名时报冲突，不覆盖。
- 审批走现有审批通道（TUI 已有 `ConsoleApprovalBroker`）。

---

## 7. 风险

| 风险 | 说明 | 缓解 |
|---|---|---|
| digest 跨平台漂移 | CRLF/BOM（本仓库 72/110 文件是 CRLF） | §6.1 归一化或 bundle |
| 远程技能=提示词注入面 | 技能正文会进模型上下文 | 来源标记 + 首次批准 + 变更重新批准；不自动执行脚本 |
| 巨型 manifest | 16 MiB/512 文件上限仍可塞满上下文 | 只返回元数据，正文按需；客户端限制单次读取大小 |
| SDK 未封装 | 方法名/`_meta`/`resultType` 要自己拼 | 用 `RequestHandlers` + `SendRequestAsync`，按规范逐字段对齐 |
| 审批失效体验 | 改一个错别字 → 所有客户端重新批准 | 按技能粒度批准，不按服务器整体 |
| 本地缓存被当成本地技能 | 规范 MUST 排除缓存目录 | 扫描根显式排除 `mcp-skills/` |

---

## 8. 验收（可勾选）

- [ ] `skills/list` 返回 **17** 条，`_third-party` 不出现
- [ ] 每条 manifest 的 `resources` 覆盖该技能**全部**文件（数量与磁盘一致）
- [ ] `resources/read` 返回字节的 size+sha256 与 manifest 完全一致（脚本逐条校验）
- [ ] 未知 URI → `-32602`；`skills/get` 能取到未列出的技能
- [ ] 路径穿越（`../`、绝对路径、符号链接）全部拒绝
- [ ] Windows 与 Linux 生成的 manifest **逐字节一致**（CRLF 归一后）
- [ ] 单技能超 512 文件 / 16 MiB 时拒绝并给出明确错误
- [ ] 同名技能启动即报错，不静默覆盖
- [ ] `mcp-serve` 不带 `--with-skills` 时，现有工具行为与输出**零变化**（回归）
- [ ] Claude Code 能 `skills/list` → 选中一个技能 → 读到 `SKILL.md`（端到端，需真客户端）

---

## 9. 未验证项

1. **没有真的用 Claude Code 连过我们的 server**：协议形状按规范实现，端到端未跑。
2. **SDK 自定义 handler 的接线细节**：只验证了类型存在（`RequestHandlers`、`McpServerRequestHandler`），没写完整 server；`server/discover` 与 `initialize` 双栈行为未测。
3. **客户端支持矩阵不可靠**：官方 matrix 是社区维护，Markdown 里 Claude 行是空的（图标被剥离），不能据此判断；"Claude Code 支持"来自 Anthropic 公告。
4. **Tasks 与本地长任务**（跑回归）结合的收益未评估。
5. **File Uploads** 只有公告一句话，规范未细读。
6. **技能里的脚本**（`.mjs`/`.py`）在远程场景该不该允许执行——规范只要求"内容不可信 + 授权需批准"，产品策略未定。

---

## 附：本次实测命令

- 技能盘点：Python 遍历 `src/Agent/Templates/DefaultSkills`，读 frontmatter、统计文件/字节、比 name 与目录名
- 字节检查：检测 `\r\n`、BOM、非 ASCII 路径
- SDK 反射：`ModelContextProtocol` 2.4.1，打印 `ServerCapabilities`、`McpServerOptions`、`McpServerRequestHandler`、`McpClient` 成员
- 规范全文：`https://modelcontextprotocol.io/extensions/skills/overview.md`、`.../tasks/overview.md`（已落盘 `%TEMP%\qwenwork\mcp\`）