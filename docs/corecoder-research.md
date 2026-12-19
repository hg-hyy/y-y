# CoreCoder 调研与 yy 缺口分析（2026-12-19）

> 对象：`D:\github\CoreCoder`（he-yufeng/CoreCoder，`v0.42.0`，commit `668c14b`，MIT）与 `yy`（HEAD `280c750`）。
> 口径：`【实测】`本机统计；`【源码】`读过实现并给行号；`【文档】`来自 README/pyproject；`【未验证】`未实跑。
> 一句话：CoreCoder 是“可通读的极简 coding agent”（4,964 行 Python），yy 是“带安全内核的桌面 agent”（48.6k 行 Go）。**CoreCoder 在 hooks 粒度、上下文分层压缩、子代理、任务清单、cwd 跟踪这五处比 yy 细；yy 在沙箱、策略、审计、MCP 服务端、桌面/浏览器上全面领先。**

---

## 0. 结论

1. **不是同一类产品**：CoreCoder 是教学/可 fork 的终端 coding agent（8 个工具、单 while 循环、2,165 行引擎），yy 是 Windows 桌面 agent（43 个工具、沙箱/策略/审批/审计一整套）。**不能按“功能多少”直接比，只能按“同一机制谁做得更细”比。**【文档 + 实测】
2. **CoreCoder 有 5 处机制比 yy 细**：hooks 可按工具匹配并阻断任意工具、三层上下文压缩（50/70/90%）、可并发的 coder 子代理团队、todo 清单每轮注入、bash 的 cwd 跨命令跟踪。【源码】
3. **yy 有 9 类能力 CoreCoder 完全没有**：OS 级沙箱（Windows Low 完整性 / Landlock）、策略红线、签名配置、审计、MCP **服务端**、桌面 computer-use、浏览器自动化、长期记忆、评测集。这些不该为了“像 CoreCoder 一样简单”而删。【源码】
4. **补全优先级**：P0 两个小件（todo 工具、cwd 跟踪）；P1 三件（hooks 粒度、分层压缩、子代理团队）；P2 三个体验件（会话离线 CLI、定价表/全局预算、provider 广度）。预计 P0 1–2 天、P1 1–2 周、P2 按需。

---

## 1. 对象与方法

| 项 | CoreCoder | yy |
|---|---|---|
| 语言/形态 | Python 3.10+，终端 CLI/REPL | Go，Windows 桌面应用（MyGo 原生 UI） |
| 版本/许可 | `v0.42.0`，MIT | 自有，见 `release.md` |
| 规模 | 28 个 py 文件、**4,964 行**（引擎 2,165 行）/ 205,755 B | 245 生产文件 / **48,627 行**；186 测试文件 / 39,966 行；827 个 `Test*` |
| 测试 | 31 个文件 / 6,682 行，`pytest` + CI | 186 文件 / 39,966 行 + `internal/archtest` 门禁 |
| 依赖 | openai、rich、prompt_toolkit、python-dotenv；可选 litellm | agent-framework-go、MyGo、goja 等 |
| 分发 | `pip install corecoder` / `corecoder` 命令 | `yy.exe`（约 62.6 MB） |
| 附加 | 8 篇双语“源码导读”文章 + 1 篇 Claude Code 源码分析 | `docs/` 37 篇 + 门禁 |

复现统计：`Get-ChildItem corecoder -Recurse -Filter *.py | Measure-Object`；行数用 `Measure-Object -Line`。【实测】

---

## 2. CoreCoder 拆解

### 2.1 定位

> “Strip a tool like Claude Code all the way down and the core is a `while` loop wrapped around a large model, plus seven or eight tools.” —— README

- 明确**不追产品化**：没有 GUI、没有沙箱、没有策略引擎；目标是“读完就能 fork”。
- 真的能跑：读写文件、执行 shell、子代理、三层压缩、plan 模式、hooks、checkpoints、MCP（stdio + HTTP）、skills、项目指令、token/美元统计。

### 2.2 模块与行数（前 10）

| 文件 | 行数 | 职责 |
|---|---:|---|
| `cli.py` | 839 | REPL、斜杠命令、审批交互、会话 CLI |
| `session.py` | 605 | 会话持久化、usage 记录、pin/title/搜索 |
| `llm.py` | 413 | OpenAI 兼容 + Anthropic + litellm、重试、成本与预算 |
| `mcp.py` | 391 | MCP stdio/HTTP、工具/资源/prompt 桥接 |
| `context.py` | 247 | 三层压缩 + token 估算（含 CJK） |
| `tools/agent.py` | 223 | 子代理与并发团队 |
| `agent.py` | 211 | while 循环、plan 模式、todo 注入 |
| `mcp_http.py` | 209 | Streamable HTTP 传输 |
| `tools/bash.py` | 180 | 危险命令检测、cwd 跟踪、输出截断 |
| `checkpoints.py` | 103 | 文件级撤销（跨重启） |

### 2.3 机制清单（与 yy 相关的部分）

| 机制 | CoreCoder 做法 | 位置 |
|---|---|---|
| 上下文压缩 | **三层**：>50% 剪枝旧工具输出（保留首尾 3 行）、>70% LLM 摘要（保留最近 8 条）、>90% 硬收敛（只留摘要+最近） | `context.py:1-14`、`118-134` |
| token 估算 | CJK 1.5 字/token、符号密集 2.8、普通 3.4，向上取整 | `context.py:30-38` |
| hooks | `PreToolUse`/`PostToolUse` + **matcher（工具名或 `*`）**，JSON 从 stdin 喂给脚本；pre 退出码 2 阻断任意工具，stderr 作理由；超时 10 s | `hooks.py:1-14`、`run_pre` |
| permissions | 只读工具直通；改状态的每次问；`always` 按工具持久化到 `~/.corecoder/permissions.json` | `permissions.py:1-16` |
| 子代理 | `agent` 工具：`coder`/`research` 两种模式，独立上下文；`tasks[]` 最多 **8** 个并发，结果按输入顺序合并 | `tools/agent.py:19-60` |
| todo | `todo_write` 整表替换；**每轮注入 system**，模型总看到最新清单；子代理各一份空表 | `tools/todo.py:1-20`、`agent.py:52-60` |
| cwd 跟踪 | 解析 `cd` 语句（含 `&&`/`;`、引号），线程内保留，下条命令沿用 | `tools/bash.py:95-101` |
| 会话 | 保存/恢复/列表/pin/改名/按内容搜索/`--json`/`--here`/inspect，原子写入 | `session.py` + README |
| 成本 | 内置价目表 + `pricing.json` 覆盖；`max_cost_usd` 全局预算，超预算拒绝调用 | `llm.py:99-124`、`185-197` |
| provider | OpenAI 兼容（改 base_url 即可）、Anthropic、litellm（100+） | `llm.py:3-9`、`80` |
| plan 模式 | 只读拒绝改状态工具，输出计划待批准；`PLAN_MODE_PROMPT` 每轮注入 | `agent.py:52-57` |
| MCP | stdio + Streamable HTTP；工具/资源/prompt；`/mcp reconnect` | `mcp.py:1-10` |
| skills | 仅项目 `.corecoder/skills/<name>/SKILL.md`，64 KB 上限，反 symlink | `skills.py` |
| 指令 | 仅工作目录 `CORECODER.md`，64 KB，不向上查找 | `instructions.py` |
| checkpoints | 仅 `edit_file`/`write_file` 的文件级撤销，持久化 | `checkpoints.py:1-8` |

### 2.4 值得单独记下的三个设计

1. **todo 每轮注入**：清单不进历史、不占旧工具结果，模型每轮都看到当前状态——比“写进对话再翻回去找”省 token 且不易漂移。
2. **子代理裁剪**：子代理拿到父工具表的浅拷贝**但去掉 `agent` 自身**，避免无限套娃；每个子代理独立空清单。
3. **cwd 解析而非 shell 包装**：不靠 `pwd` 回读（会污染输出），直接解析 `cd` 语句，遇到引号/分隔符都处理。

---

## 3. yy 现状（与对照相关）

| 能力 | yy 现状 | 证据 |
|---|---|---|
| 工具面 | 43 个原生工具（文件/搜索/bash/网页/浏览器/桌面/记忆/MCP/技能/SSH…） | `docs/generated/facts.md` |
| 上下文压缩 | 单层：超阈值 LLM 摘要 + 保留最近 20k tokens；工具输出在写入时按 `tool_output_max_chars` 截断 | `internal/compact/compact.go:12-30` |
| token 估算 | CJK 感知（1 字≈1 token，ASCII 4 字符/token） | `internal/app/contextmeter.go:220-235` |
| hooks | 4 个生命周期事件，**仅 `pre_bash` 能阻断**；文件签名、沙箱、程序黑名单、审计 | `internal/hooks/hooks.go:17-22`、`162-187` |
| 审批 | 每次调用的 call-level key；固定工具可“记住本次会话”；MCP/桌面/SSH 等动态面不可记住 | `internal/approval/allow.go:48-62` |
| 沙箱/策略 | Windows Low 完整性 / Linux Landlock；路径规则、TEN 红线、密钥外泄拦截 | `security.md`、`internal/policy` |
| 撤销 | 回合前整个工作区快照 + `/undo`（bash 副作用也回滚） | `internal/snapshot` |
| 会话 | `/resume`、`/fork`、`/rename`、`/undo`；transcript + meta 持久化 | `internal/app/chat.go:176-191` |
| 成本 | 每轮 token/缓存/费用展示；`cost.max_per_turn_usd` 上限 | `commands.go:140-160`、`config.go` |
| plan 模式 | 会话内只读模式 + plan 提示词 | `agent.go:325-341` |
| MCP | 客户端（stdio/HTTP）+ **服务端**（`yy mcp serve`） | `internal/mcp` |
| 技能 | 用户级 + 项目级（`.agents/skills`、`.yy/skills`），需信任目录 | `skills/cli.go:27-58` |
| 指令 | `AGENTS.md`（用户 + 项目，`/init` 生成） | `agents.go` |
| 桌面/浏览器 | 9 个 `desktop_*` + 5 个 `browser_*` | `desktoptools.go` |

---

## 4. 对照矩阵

| 能力 | yy | CoreCoder | 判断 |
|---|---|---|---|
| hooks 事件粒度 | 4 个生命周期；仅 pre_bash 阻断 | 任意工具 Pre/Post + matcher | **yy 缺**（G1） |
| hooks 承载 | 签名文件 + 沙箱 + 审计 | 明文 JSON + 10 s 超时 | yy 更强 |
| 上下文压缩 | 摘要 + 保留最近 | 剪枝/摘要/硬收敛三层 | **yy 缺**（G2） |
| token 估算 | CJK 感知 | CJK 感知 | 持平 |
| 子代理 | 仅只读 `research` 单代理 | coder/research + 最多 8 并发 | **yy 缺**（G3） |
| todo | 无 | `todo_write` + 每轮注入 | **yy 缺**（G4） |
| bash cwd | 每条命令固定工作区根 | 解析 cd，跨命令保留 | **yy 缺**（G5） |
| 会话 CLI | 应用内 `/resume` 等 | 离线 list/search/pin/inspect/JSON/`--here` | yy 弱（G6） |
| 成本 | 每轮上限 + provider 计费 | 全局预算 + 本地价目表覆盖 | yy 弱（G7） |
| provider | 仅 OpenAI 兼容 | Anthropic + litellm 100+ | yy 窄（G8） |
| 撤销 | 工作区快照（含 bash） | 仅文件级 | yy 更强 |
| 审批 | 每次 + 红线 + 沙箱 | 每次 + 持久 always-allow | yy 更严 |
| MCP | 客户端 + 服务端 | 客户端（stdio/HTTP） | yy 更强 |
| 技能 | 用户 + 项目多根 | 仅项目单根 | yy 更强 |
| 指令 | AGENTS.md 用户 + 项目 | 单个 CORECODER.md | yy 更强 |
| 桌面/浏览器 | 14 个工具 | 无 | yy 独有 |
| 记忆/评测 | memory + eval + 827 测试 | 无 | yy 独有 |
| 可读性 | 48.6k 行 | 4,964 行 + 8 篇导读 | 非功能差距 |

---

## 5. 缺口清单

| # | 缺口 | 现状/影响 | 证据 | 优先级 |
|---|---|---|---|---|
| G1 | hooks 不能按工具匹配、不能阻断 `write_file`/`edit_file`/MCP | 现在是“只有 bash 前能拦”，文件写入类只能靠审批；想做“改 .env 前必须确认”“每次 edit 后自动 fmt”做不到 | `hooks.go:17-22` | P1 |
| G2 | 无历史工具结果剪枝与硬收敛 | 长会话只能靠一次摘要；摘要本身很贵，且旧工具输出（几万字符）一直占着窗口 | `compact.go` 无 snip/collapse 分支 | P1 |
| G3 | 无 coder 子代理与并发团队 | 复杂任务只能串行做；`research` 只读，无法“并行改三个独立文件” | 43 工具清单无 `agent` | P1 |
| G4 | 无任务清单工具 | 多步任务的状态散落在回复里，模型容易漏步；yy 的 `memory` 不是清单语义 | 无 `todo_*` | P0 |
| G5 | bash 不跟踪 cwd | `cd sub` 之后的下一条命令仍从工作区根开始，模型会反复 `cd`，且容易误判相对路径 | `agent.go:694-701` 固定 `Dir: ws.Root` | P0 |
| G6 | 会话缺少离线 CLI 与管理面 | 只能进应用 `/resume`；脚本/自动化无法 list/search/pin/inspect，也没有 `--json` | `chat.go:176-191` | P2 |
| G7 | 无本地价目表覆盖、无全局预算 | `CostKnown=false` 时只能显示“未知”；`max_per_turn_usd` 只限一轮，长会话无总额上限 | `commands.go:140-160` | P2 |
| G8 | provider 只有 OpenAI 兼容 | 接 Anthropic 原生 / Bedrock / Vertex 需要另写 provider | `config.go:25-28` | P2（战略） |

---

## 6. 补全方案

### P0（1–2 天，独立小改）

**P0-1 任务清单工具 `todo_write`**

- 落点：`internal/tools` 新增 `todo` 工具 + `internal/tools/todo.go`；模型每次传完整列表（`content` + `status`）。
- 注入：在 `prompt.DefaultInstructions` 之外，每轮把清单拼进 system（照 CoreCoder 的 `_full_messages`），不写历史。
- 审批：只读工具，无需审批；写入 transcript meta 供 UI 显示。
- 验收：让它做 5 步任务，清单状态逐步推进且不丢步；`/context` 不因清单膨胀。

**P0-2 bash cwd 跟踪**

- 落点：`internal/app/agent.go` 的 bash 处理；解析命令里的 `cd`（`&&`、`;`、引号），把新目录存进会话状态，下条命令用它作 `Dir`。
- 约束：**新目录必须仍在沙箱允许范围内**（`policy` 的 workspace 前缀检查），越界则忽略并提示；`workspace_write` 沙箱要允许该子目录写入。
- 验收：`cd sub` → `ls` 看到 sub 内容；`cd ..\..\users` 被拒且不影响后续命令。

### P1（1–2 周，机制升级）

**P1-1 hooks 扩展到“按工具 + 可阻断”**

- 配置：在现有 4 事件之外加 `pre_tool` / `post_tool`，条目 `{matcher: "edit_file|write_file|mcp__*", command}`；仍写签名过的 `hooks.json`。
- 执行：stdin 传 `{tool_name, tool_input, call_id}`；pre 退出码 2 → 拒绝并把 stderr 回给模型；post 只观察。
- 安全：沿用现有沙箱与程序黑名单；hook 内不得读 `auth.json`（现状已由规则挡住）。
- 验收：`edit_file` 前 hook 拦截 `.env`；`mcp__*` 匹配生效；超时 10 s 不拖死回合。

**P1-2 三层上下文压缩**

- Layer 1（>50%）：把**旧**工具结果压成首尾各 3 行 + 一行“已截断 N 字符”，只动 N 轮之前的消息。
- Layer 2（>70%）：保留现有摘要（六段式），`keep recent` 从固定 20k 改为按窗口比例。
- Layer 3（>90%）：硬收敛到“摘要 + 最近 4 条”，并在摘要里注明被丢弃的范围。
- 验收：同一长任务（>100 次工具调用）token 峰值下降 ≥30%，任务完成率不降；`internal/eval` 加一组“压缩后继续”的 golden。

**P1-3 coder 子代理 + 并发团队**

- 复用 `research.go` 骨架：新增 `agent` 工具，参数 `task`、`mode(coder|research)`、`tasks[]`（≤8，并发）。
- 隔离：子代理独立 transcript/上下文；工具表为父表去掉 `agent` 与 `desktop_*`（防并发抢输入），coder 模式保留写文件与 bash。
- 审批：子代理的写操作仍逐次审批；并发时审批队列串行化。
- 验收：让它“并行改 3 个文件 + 1 个调研”，结果按输入顺序合并；主上下文不增长。

### P2（按需）

- **P2-1 会话离线 CLI**：`yy sessions list/search/pin/inspect --json`，复用 `internal/transcript`，只读、不需要 API key。
- **P2-2 价目表与全局预算**：`pricing.json` 覆盖（模型 → 输入/输出单价），`cost.max_per_session_usd`；`CostKnown=false` 时明确提示。
- **P2-3 provider 抽象**：先加 Anthropic 原生（Messages API），再评估 Bedrock/Vertex；与 `config.Provider` 字段对齐。

---

## 7. 不应照搬的部分

| CoreCoder 做法 | 为什么不照搬 |
|---|---|
| hooks.json 明文、无签名、无沙箱 | yy 的签名 + 沙箱 + 程序黑名单是审计里修过的 P0，不能回退 |
| `permissions.json` 明文持久化 always-allow | yy 的“动态面不可记住”是防提权设计；要持久化必须签名 + 明确 UI 确认 |
| 仅文件级 checkpoint | yy 的整工作区快照能回滚 bash 副作用，比只回滚两个工具强 |
| 正则黑名单判危险命令 | yy 有策略引擎 + OS 沙箱，正则易绕（`rm -rf` 变体） |
| 无上限子代理套娃 | yy 需要并发上限 + 深度上限 + 审批串行化 |

---

## 8. 未验证

1. **未实跑 CoreCoder**：能力描述来自源码与 README；未安装、未跑其测试，行为细节（如硬收敛后的任务连续性）未实测。
2. **yy 的 hooks 扩展成本**：`hooks.json` schema 变更要同步签名/迁移/设置页，未评估迁移路径。
3. **三层压缩对 yy 的收益未量化**：需要 `internal/eval` 上的长任务基线；30% 是目标不是实测。
4. **子代理并发与 yy 审批队列的交互**：现有审批是单窗口 UI，多子代理同时请求时的排队/超时策略未设计。
5. **cwd 跟踪与沙箱的边界**：`workspace_write` 下切到子目录写是否被 ossandbox 允许，需实测。
6. **token 估算口径差异**：yy 用 `transcript.EstimateTokens`，CoreCoder 用字符比例；两者对同一会话的估计可能差 10–20%，压缩阈值不能直接照搬数字。

---

## 附录 A：工具/命令映射

| CoreCoder | yy 等价 | 备注 |
|---|---|---|
| `read_file` / `write_file` / `edit_file` | `read_file` / `write_file` / `edit_file` | 持平 |
| `bash` | `bash`、`bash_async` | yy 多后台任务、沙箱、红线 |
| `glob` / `grep` | `rg`（含 glob 能力） | yy 合并为一个 |
| `todo_write` | 无 | G4 |
| `agent` | `research`（只读） | G3 |
| hooks Pre/PostToolUse | 4 生命周期 | G1 |
| checkpoints | `/undo` + 工作区快照 | yy 更强 |
| `/tokens`、`/context` | `/context`（token/费用/轮次） | 持平 |
| `/sessions`、`--list-sessions` | `/resume`、`/fork`、`/rename` | G6 |
| `pricing.json`、`max_cost_usd` | `cost.max_per_turn_usd` | G7 |
| MCP stdio/HTTP | MCP stdio/HTTP + 服务端 | yy 更强 |
| skills `.corecoder/skills` | 用户 + 项目多根 | yy 更强 |
| `CORECODER.md` | `AGENTS.md`（用户 + 项目） | yy 更强 |

## 附录 B：引用位置

| 事实 | 位置 |
|---|---|
| 三层压缩 | `CoreCoder/corecoder/context.py:1-14`、`118-134` |
| CJK token 估算 | `context.py:30-38` |
| hooks matcher 与阻断 | `CoreCoder/corecoder/hooks.py:1-14`、`run_pre` |
| 权限与持久化 | `permissions.py:1-16`、`_save` |
| 子代理与并发 | `tools/agent.py:19-60`、`_MAX_TEAM_SIZE` |
| todo 每轮注入 | `tools/todo.py:1-20`、`agent.py:52-60` |
| cwd 跟踪 | `tools/bash.py:95-101`、`_split_statements` |
| 会话 CLI | `session.py`、README「Commands」 |
| 定价与预算 | `llm.py:99-124`、`185-197` |
| yy 单层压缩 | `internal/compact/compact.go:12-30` |
| yy hooks 4 事件 | `internal/hooks/hooks.go:17-22` |
| yy 审批记忆边界 | `internal/approval/allow.go:48-62` |
| yy bash 固定 Dir | `internal/app/agent.go:694-701` |
| yy 43 个工具 | `docs/generated/facts.md`「tools」 |