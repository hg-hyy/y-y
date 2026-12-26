# harness.md —— 最小 harness 与重 harness：FreeHand 与 AF-Go 的逐条对照

- 版本：2026-12-16
- 范围：`D:\github\mygo\FreeHand`（`src/freehand/runtime/`）与 `D:\github\mygo\agent-framework-go`（`agent/harness/` 及关联包）
- 口径：【实测】本机统计/抓取；【源码】直接读到的代码与配置；【自述】README/论文/文档声称；【推断】由用法反推
- 未改动任何仓库源码；未运行两端 runtime（见 §10）

### 相关文档与口径同步

本文件是专题文档，与仓库总报告共用同一批事实，需同步修改：

| 文档 | 覆盖内容 | 与本文件的重叠点 |
|---|---|---|
| `outputs/mygo-research.md` 附录 B | MyGo 生态能否支撑 agent 桌面应用（满足度、缺口、路线 A/B/C） | AF-Go 作为"原生运行时"选项、FreeHand 的定位 |
| `outputs/mygo-research.md` 附录 C | 三个 agent 框架（AF .NET/Python、AF-Go、FreeHand）的关系与选型 | 谱系图、成熟度、选型矩阵 |
| 本文件 §4 | 22 项决策点逐条对照 | 附录 C 只给结论，细节以本文件为准 |

口径约定：**成熟度与版本以官方声明为准**（AF 1.0 生产就绪、AF-Go public preview、FreeHand Alpha）；**词数与行数为文件块实测**，不作为 token 数；百分比类结论是工程判断，标注【推断】。

---

## 0. 一句话

**AF-Go 用 14 条默认规则把 agent 关进流程里，FreeHand 用 14 次让权把流程交给 agent。** 两者唯一的共识只有三点：单循环、compaction 默认关、provider 抽象。

```
决策权 100% 在框架 ←──────────────────────────────→ 决策权 100% 在模型
        AF-Go harness                              FreeHand

计划模式   ● plan/execute 内置，初始 plan
Todo       ● session 级工具
进度节流   ● 4 次工具调用必须汇报
审批       ● 中间件 + 常驻规则 + 自动批准
文件记忆   ● 每会话一个目录，跨会话保留
技能       ● 发现 + 脚本 + 审批
联网搜索   ● 默认挂载
压缩       ● 50% / 80% 阈值策略            ○ 可选、默认关
循环       ● 40 次/请求                    ○ 1000 轮 + 成本闸
上下文     ● 策略 + HistoryProvider        ○ 模型可写 transcript
错误       ● 中间件兜底                    ○ 6 条自愈分支
提示       96 词行为规范                   202 词授权声明
```

---

## 1. 为什么把这两个放在一起读

它们解决同一个问题——"模型怎么被接到工具上"——但给出的是光谱两端的答案：

| | FreeHand | AF-Go harness |
|---|---|---|
| 是什么 | 一个可运行的完整 agent 应用（CLI/TUI/Web/Desktop/ACP） | 一个配置函数：`harness.AgentConfig(...) → agent.Config`，嵌进你自己的服务 |
| 主张 | 框架只保留"循环 + 执行 + 记账"，其余交给模型 | 框架把计划、Todo、记忆、技能、审批、观测都装配好 |
| 代价 | 依赖前沿模型、无沙箱、无审批 | 规则多、提示重、弱模型友好但上限被流程约束 |
| 证据 | `src/freehand/runtime/agent.py` 1,909 行 | `agent/harness/harness.go` + 5 个子包 |

**读法建议**：先读 FreeHand 的 §2（理解"最小"到底有多小），再读 §3（理解"重"到底重在哪），最后看 §4 的 22 行对照表。

---

## 2. FreeHand：一台以磁盘为状态的循环机

### 2.1 会话即目录（磁盘就是 API）

`agent.py:9-17` 的 docstring 就是完整数据模型：

```
<session>/
├── task.md           无头模式的初始任务（run() 读它当第一条 user 消息）
├── transcript.json   发给模型的 input items；每轮重写；模型可改
├── config.json       模型/温度/超时/预算/上下文窗口/provider
├── prompt.md         系统提示（默认即那 202 词，可被会话覆盖）
├── log/
│   ├── journal.jsonl 每个事件一行（tool_call / transcript_edit / compaction / finish…）
│   ├── harness.log   人读的流水
│   ├── outputs/      t003_c1.txt —— 每条 bash 的完整输出
│   └── result.md     结束后写 `# <status>` + summary
└── .state/
    ├── meta.json     轮次/Token/成本/各类计数/transcript_sha
    ├── transcript.last_good.json  上一次被 API 接受的版本
    └── last_error.txt
```

`transcript.json` 有三重身份：**发给模型的上下文**、**模型的编辑对象**、**跨进程同步的介质**。三者用 `transcript_sha` 串起来（`agent.py:1002-1011`）。【源码】

### 2.2 一轮的完整时序（`run_turn`，`agent.py:1705-1879`）

```
        ┌─────────────────────────────────────────────────────────────┐
        │ while True:                                                 │
        │  1 预算闸门  max_turns(1716) / max_cost(1718)                │
        │  2 取编辑    load_transcript_if_edited()        (1721)       │
        │  3 冲刷 notes flush_notes()                     (1722)       │
        │  4 注入消息  take_pending()                     (1723-1726)  │
        │  5 可选压缩  compact_context()                  (1728-1729)  │
        │  6 调模型    call_model()  ──┬─ 失败→6 条自愈分支 (1742-1801) │
        │                              └─ 成功→account/digest          │
        │  7 执行工具  tool_bash() 逐个                   (1843-1869)  │
        │  8 再取编辑  (mid-turn)                         (1870)       │
        │  9 状态行 + 落盘                                (1872-1875)  │
        │ 10 无 tool call 且未截断 → 返回 done/replied     (1878-1879) │
        └─────────────────────────────────────────────────────────────┘
```

| 步 | 动作 | 行号 |
|---|---|---|
| 1 | 预算闸门：`max_turns`（默认 1000）/ `max_cost_usd` | 1716-1719 |
| 2 | **先取模型对本轮上下文的编辑** | 1721 |
| 3 | 冲刷待发 harness notes | 1722 |
| 4 | 注入排队 / 中途插入的用户消息 | 1723-1726 |
| 5 | 可选压缩 | 1728-1729 |
| 6 | `call_model()` + 错误自愈 | 1741-1803 |
| 7 | 记账 `account()`、解析 `digest()` | 1807, 1816 |
| 8 | 执行 tool call | 1843-1869 |
| 9 | **再取一次编辑**（本轮模型通过 bash 改的）、追加状态行、落盘 | 1870-1875 |
| 10 | 无 tool call 且响应非 `incomplete` → 结束 | 1878-1879 |

终止状态共 8 种：`done`、`replied`、`stopped_max_turns`、`stopped_max_cost`、`stopped_usage_limit`、`stopped_refusal`、`context_full`、`error`（1716-1801）。【源码】

#### 时序图（含三个"编辑采纳点"）

```mermaid
sequenceDiagram
    autonumber
    participant UI as 用户/界面
    participant L as run_turn
    participant T as transcript.json
    participant M as call_model
    participant API as provider
    participant B as bash 进程
    participant J as journal.jsonl

    L->>L: 预算闸门 max_turns / max_cost (1716-1719)
    Note over L,T: 编辑采纳点 ①：每次调用前
    L->>T: 读文件并比对 sha (1721, 1021)
    T-->>L: 已改则 items = 编辑版 + tail (1036)
    L->>L: flush notes (1722)
    L->>L: 注入排队消息 (1723-1726)
    L->>L: 可选 compaction (1728-1729)
    L->>M: call_model() (1741)
    M->>API: 发请求（HTTP 或 WS 流）
    API-->>M: 流式响应 / 错误
    alt API 拒绝模型对 transcript 的编辑
        M->>T: 回滚 transcript.last_good.json (1755)
        M->>L: 写 note 并重试本轮 (1757-1763)
    end
    M-->>L: 归一化响应（account + digest, 1807/1816）
    loop 每个 tool call
        L->>B: bash -lc（start_new_session, 1529-1531）
        B-->>L: 截断视图 + 完整输出路径 (1567-1582)
    end
    Note over L,T: 编辑采纳点 ②：本轮工具执行后（mid-turn）
    L->>T: 再读一次，保留本轮 tail (1870, 1023)
    L->>T: 写入 transcript.json + 更新 last_good (1874, 1009-1011)
    L->>J: 追加事件 (889-892)
    alt 无 tool call 且响应未被截断
        L-->>UI: done / replied (1878-1879)
    else 到预算或出错
        L-->>UI: stopped_max_turns / context_full / error
    end
```

```text
ASCII 版（同一流程，便于无 Mermaid 环境阅读）

  run_turn
    │
    ├─[1] 预算闸门 ─────────────── 超限 → 返回
    ├─[2] 读 transcript ◄──────── ①编辑采纳（+tail）
    ├─[3] flush notes
    ├─[4] 注入排队消息
    ├─[5] 可选压缩
    ├─[6] call_model ──┬─ 拒绝编辑 → 回滚 last_good → note → 重试
    │                  ├─ 图片/推理被拒 → 剥离 → 继续
    │                  ├─ 空回复 → 3 次重试
    │                  └─ 溢出 → 强制压缩一次 → 重试
    ├─[7] 逐个执行 bash（输出落盘，回模型截断视图）
    ├─[8] 再读 transcript ◄────── ②mid-turn 编辑采纳（+tail）
    ├─[9] 写 transcript + last_good 快照 + journal
    └─[10] 无 tool call 且非 incomplete → 结束
```

> 编辑采纳点 ③ 在两轮之间：`add_user_context`（`1658`）—交互式输入前会先 `sync()` 再采纳编辑。

关键默认值（`DEFAULT_CONFIG`，`agent.py:194-`）：

| 键 | 值 | 含义 |
|---|---|---|
| `model` | `gpt-6-astra` | 默认前沿模型 |
| `reasoning_effort` | `high` | 不省推理 |
| `max_turns` | `1000` | 单次 run 的上限 |
| `bash_timeout_s` | `120` | 单条命令默认超时 |
| `tool_output_max_chars` | `40000` | 回给模型的截断阈值 |
| `parallel_tool_calls` | `True` | 允许多工具并发 |
| `status_line` | `True` | 每轮追加账本行 |
| `progress_updates` | `False` | 进度提醒默认关（opt-in） |
| `compaction` | `enabled: False` | 压缩默认关 |

### 2.3 三个自愈回路（真正的工程价值）

**① transcript 被 API 拒绝 → 自动回滚**

模型改坏了上下文（删必填字段、破坏 tool 配对）→ 400/422 → 从 `transcript.last_good.json` 恢复，并给模型留 note（`1753-1763`）。
语义细节：**`last_good` 只在"API 已接受且当前无待定编辑"时更新**（`1009-1011`），所以崩溃的轮次永远不会污染回滚点。【源码】

**② tool call 没有结果（进程中途死）→ 补一个错误结果**

`repair_tool_pairs()` 给孤儿 tool_call 补 `NO_RESULT`，让下一次请求合法（`969-975`）；恢复会话时也会跑一次（`1632`），遇到 `UNPAIRED` 报错就地修（`1764-1765`）。【源码】

**③ 图片 / 推理块被拒 → 剥离后继续**

- 图片被拒：`strip_images()` 后继续，并在原位留"已移除"标记（`1766-1781`）
- reasoning 被拒（换模型后签名失效）：`strip_reasoning()` 后继续（`1782-1790`）
- 另两个静默兜底：连续空回复重试 3 次（`1817-1832`）；响应被输出上限截断时**不算结束**（`1878`）

本质：把"上下文是模型可写状态"带来的失败模式，收敛成**可回滚 + 可修复 + 有 note**。

### 2.4 bash 的真实实现（`tool_bash`，`agent.py:1502-1582`）

| 行为 | 实现 | 行号 |
|---|---|---|
| 超时 | 模型每次可自定 `timeout_s`，钳制 1–86400 秒 | 1513-1514 |
| 进程隔离 | `start_new_session=True`；超时/取消 `os.killpg(SIGKILL)` | 1531, 1537-1556 |
| 输出 | 完整写 `log/outputs/t{turn}_c{k}.txt`；>4MB 时保留头 2MB + 尾 2MB，中间标注字节数与路径 | 1567-1574 |
| 回给模型 | 再按 `tool_output_max_chars`（默认 40k）做中间截断，尾部附 `[exit N, 1.2s]` | 1580-1582 |
| 唯一拦截点 | `pre_bash_hook`（返回字符串即阻止）/ `post_bash_hook` | 1520-1523, 1562-1566 |
| 环境 | `shell_environment_policy` 过滤；注入 `FREEHAND_SESSION` | 1518-1519 |
| 取消语义 | 杀进程组后 `_check_cancel()` 抛出，**输出不给模型** | 1560 |

**模型看到的永远是截断视图，完整证据留在磁盘**——这是它敢只给一个工具的底气。

### 2.5 上下文：主路是模型自己改，副路才是框架压缩

**主路（默认常开）**：模型编辑 `transcript.json`，框架在三个时机采纳：

- 每次调用前（`1721`）
- 一轮中执行完工具后（`1870`）：保留 `tail`（本轮新产生的模型输出与工具结果）追加在编辑后的 items 之后（`1023, 1036`），避免"编辑发生在中途 → 丢掉本轮新消息"
- 两轮之间（`add_user_context`，`1658`）

采纳时记录：条目数/字节数/token 估算前后、是否属于"查看图片"（`1048-1054`），并给模型回一条 note（`1041`）。

**副路（默认关）**：`compaction` 是可选的滚动摘要，`DEFAULTS = {enabled: False, reserve_tokens: 16384, keep_recent_tokens: 20000}`（`compaction.py:13`），摘要模板固定 7 个标题（Goal / Constraints / Progress / Blocked / Key Decisions / Next Steps / Critical Context，`compaction.py:16-27`）。

实现巧思：`SummaryRequest` 复用 Agent 的取消、传输、计费，但**隔离 prompt / items / tools**，让压缩请求不能触发工具、也不污染主对话（`compaction.py:39-60`）。

**兜底**：即使 `enabled=False`，溢出时仍会强制压缩一次——"这一轮反正已经废了，不如捞回来"（`1407-1409, 1746-1749`）。

### 2.6 provider 层：3+1 方言

| 方言 | 覆盖 | 证据 |
|---|---|---|
| `openai-responses` | OpenAI 直连、ChatGPT 订阅登录 | `providers.py:221-386` |
| `anthropic` | Claude Messages，含 `cache_control` 断点 | `1252-1631` |
| `openai-chat` | 兼容层：Gemini / Groq / Mistral / OpenRouter / LiteLLM / 本地 | `881-1194` |
| `Copilot` | GitHub Copilot 通道（Chat 子类） | `1633-1687` |

- 路由：`claude-` → Messages、`gemini-` → Chat、其余 → Responses（`1195-1230, 1653`）
- 网关账号：`accounts` 前缀把模型钉到某个账号以保住 prompt cache（`1202-1213`）
- 缓存：`prompt_cache_key = session_id`（`335-336`）；Anthropic 断点按"上次请求的消息数"打（`1309-1337`）；OpenRouter 转发 `anthropic/*` 的 `cache_control`（`866-876`）
- 传输：先试 WebSocket 流，服务端拒绝则整会话回退 HTTP（`1336-1342`）
- 重试：request / stream / connection 三层；**连接中断默认不限次**（`1325-1330`）
- 换模型：`switch_api()` 把 transcript 转成目标方言，丢弃旧 reasoning 并告知模型（`931-957`）

### 2.7 并发、多端与观测

- **每会话一把 flock**：CLI 与 Web 同开一个会话，第二个进程拿 `SessionBusy`（`1585-1595`）
- **跨进程同步**：`sync()` 比对 `meta.json` 的 `transcript_sha`，发现别的进程写过就整份重载；若是人工编辑（sha 不符但 meta 未变）按"编辑"处理（`1056-1071`）
- **观测三件套**：`journal.jsonl` 逐事件追加（`889-892`）、`calltrace` 记录"实际发出去的 body"（`1350-1353`）、`status_line()` 生成 prompt 里承诺的账本行（`1602-1608`）、结束时写 `result.md`（`1613`）

### 2.8 系统提示原文（202 词）

`src/freehand/prompt.md` 全文 7 行、202 词、1,159 字节【实测】，只约定四件事：**只有一个 bash、上下文归模型、每轮报价、不调工具的回复即结束**。

#### 原文（逐字，`prompt.md:1-7`）

```text
You are a coding agent. You run inside a minimal framework: one loop that sends this
conversation to you, executes the tools you call, and appends their results. Nothing else
is decided for you. How you approach the task, how you use your context, and so on are all
yours to manage. We do not restrict how you complete the task; your goal is to complete it
as efficiently and accurately as possible, giving it your best effort.

Tool: bash.

Your editable context is stored in {transcript_path}. The framework writes it after every
turn. You can edit it to remove, shorten or reorganize anything; if the file changes, your
version is what gets sent next. Good context management should reduce overhead and remove
irrelevant information from the context so you can stay more focused and do better work.
To view an image, add it as {image_part} to {transcript_path}; you will see it on the next turn.

After each turn the framework appends one line with the turn number, the current context
size, tokens and cost so far, and elapsed time. When the task is done, reply without calling
a tool: that reply ends the task, so say what was produced and where.
```

#### 中文译文

> 你是一个编码 agent。你跑在一个极简框架里：**只有一个循环**——把你的对话发给模型、执行你调用的工具、把结果追加回去。**除此之外，任何事都不替你决定**。你怎么推进任务、怎么使用上下文，全归你管。我们不限制你怎么完成任务；目标只有一个：尽可能高效、准确地做完，尽全力。
>
> 工具：bash。
>
> 你可编辑的上下文存放在 `{transcript_path}`。框架每轮结束后写一次。你可以改它——删除、缩短、重排任何内容；**只要文件变了，下一轮发出去的就是你的版本**。好的上下文管理应当降低开销、移除无关信息，让你更专注、做得更好。要看图片，就把它作为 `{image_part}` 加到 `{transcript_path}` 里，下一轮你就能看到。
>
> 每轮之后，框架会追加一行：轮次号、当前上下文大小、累计 token 与成本、已耗时。任务完成时，**不要调用工具、直接回复**——这条回复即终止任务，请说明产出了什么、放在哪里。

#### 四句话对应的四个约定

| 段落 | 约定 | 由谁保证 |
|---|---|---|
| 第 1 段 | 框架只有"循环 + 执行 + 追加"，不替模型做决定 | `run_turn`（`agent.py:1705-1879`） |
| 第 2 段 | 工具只有 `bash` 一个 | `_tool_specs`（`agent.py:298-318`） |
| 第 3 段 | 上下文是可编辑文件，改了就生效；图片靠"加进 transcript"来查看 | `load_transcript_if_edited`（`1013-1054`）、`image_part`（`357`） |
| 第 4 段 | 每轮报价；不调工具的回复即终止 | `status_line`（`1602-1608`）、终止判定（`1878-1879`） |

#### 与 AF-Go 提示的体量对比

| | 行数 | 词数 | 内容性质 |
|---|---:|---:|---|
| FreeHand `prompt.md` | 7 | **202** | 授权声明（把决策还给模型） |
| AF-Go `harness.DefaultInstructions` | 10 | **≈96** | 行为规范（6 条"应该怎么做"） |

> 注意：AF-Go 的 96 词只是 harness 追加的**一段**，实际提示还叠加了 Todo / AgentMode / Skills / 审批各自的指令块；FreeHand 的 202 词是**全部**系统提示。

#### 模型首轮还看到什么

`<context>` 块（`session.py:1055-1078`）：`<environment>`、用户级 `AGENTS.md`、项目 `AGENTS.md`/`CLAUDE.md`（每文件上限 40,000 字符，超出截断并标注全文路径）、skills 列表（只列名字+描述+路径）、MCP server 名单。**未受信目录整段省略项目指令与 skills**——这是除 `pre_bash_hook` 外唯一的隔离手段。

另有工具描述与必填的 `description` 参数（`agent.py:275-297`）：要求用主动语态、一句人话说明命令做什么，不许用 "complex / risk"，不许复述命令本身——**这段是给审批/日志 UI 里的人看的，不是给模型看的**。

仓库 `AGENTS.md` 把"不加替模型决策的功能"写成硬规则：no plan mode / todo / sub-agent / automatic compaction / approval prompt。

---

## 3. AF-Go harness：把 14 件事替你决定

### 3.1 结构：一个配置函数，不是新类型

`harness.AgentConfig(harness.Config{}, agent.Config{...}) → agent.Config`，官方明确"不引入另一种 agent 类型或工具执行循环"（`docs/agent-harness.md:3-5`）。所有 `Disable*` 默认为 `false`。

### 3.2 默认组件表（`harness.go:53-90` + docs 默认表）

| 组件 | 默认行为 | 关闭方式 |
|---|---|---|
| Harness 指令 | 前置 `DefaultInstructions`（96 词行为规范，`harness.go:37-46`） | `Instructions` 置空/覆盖 |
| Todo | session 级 Todo 工具 + 指令 | `DisableTodo` |
| Agent 模式 | 内置 `plan`/`execute`，**初始 `plan`**（`agentmode.go:62-102`） | `DisableAgentMode` |
| 文件记忆 | `<workdir>/agent-file-memory/<session-uuid>/`，跨会话可重开 | `DisableFileMemory` |
| 技能 | 从工作目录发现（排除记忆子树），保留审批要求 | `DisableSkills` / `Skills` |
| 联网搜索 | 默认挂一个 `hostedtool.WebSearch` | `DisableWebSearch` |
| 工具审批 | 审批中间件 + 常驻规则 + 自动批准（`toolapproval.go:4-12`） | `DisableToolApproval` |
| 历史 | 内存历史 + **每次服务调用持久化**（`RequirePerServiceCallHistoryPersistence`） | 提供 `HistoryProvider` |
| 消息注入 | `EnableMessageInjection = true` | 置 false |
| 观测 | agent/tool/model 三类 OTel span | `DisableOpenTelemetry` |
| 工具自动调用 | `MaximumIterationsPerRequest` 默认 **40** | 置 0 |

`DefaultInstructions` 里最"重"的一条是行为节流：**"连续 4 次工具调用必须有进度更新"**——这在 FreeHand 里是被明令禁止的那类规则。

### 3.3 三个关键组件的实现要点

**agentmode**：`plan` 模式的指令是"分析需求、拆任务、出计划；这是交互模式——提问、讨论、在你批准前不要动手"（`agentmode.go:85-100`）；`execute` 模式才执行。切换靠 `mode_get`/`mode_set` 两个工具，且指令要求"只有用户明确允许才切换"（`agentmode.go:30-32`）。【源码】

**toolapproval**：支持"别再问我"的常驻规则——规则可精确到"某个工具的某组参数"；常驻规则与排队中的审批请求都**跨轮持久化**（`toolapproval.go:4-12, 40, 130`）；用户选"always approve"会沉淀成 standing rule（`256-312`）。【源码】

**compaction**（注意：**harness 默认不挂**，需显式接 `agent/compaction`）：`ContextWindowStrategy` 以模型输入预算为基准，**50% 淘汰旧工具结果、80% 截断最老消息组**，另提供滑动窗口与摘要两种策略（`compaction/contextwindow.go:10-31`）。【源码】

### 3.4 循环边界

- 单次请求内最多 40 次工具自动调用；到顶后最后一次请求**不再声明 schema 工具**（docs "Tool invocation stays with the provider"）
- 审批未响应 → 整轮挂起，由应用在同一 session 里回填审批响应
- 没有内建成本闸门（成本控制交给应用/模型网关）

---

## 4. 22 个决策点逐条对照

| # | 决策点 | AF-Go harness | FreeHand | 差异本质 |
|---|---|---|---|---|
| 1 | 系统提示基调 | "helpful assistant" + 6 条规范，96 词（`harness.go:37-46`） | "你管理一切，我只提供循环"，202 词（`prompt.md`） | 规则 vs 授权 |
| 2 | 工具集 | provider 自带 + harness 追加 todo/mode/skills/审批/搜索（`harness.go:53-90`） | **只有 bash**（`agent.py:298-318`） | 白名单 vs 万能口 |
| 3 | 计划模式 | 内置 plan/execute，初始 plan（`agentmode.go:62-102`） | 明令禁止（仓库 `AGENTS.md`） | 结构 vs 自由 |
| 4 | Todo | session 级工具 + 指令 | 无 | 外部记忆 vs 模型自记 |
| 5 | 进度节流 | 连续 4 次工具调用必须汇报 | 无（`progress_updates` 默认 False） | 过程可见 vs 不打扰 |
| 6 | 审批 | 中间件 + 常驻规则 + 自动批准（`toolapproval.go:4-12`） | 只有 `pre_bash_hook`（`agent.py:1520-1523`） | 制度 vs 单点 |
| 7 | 批准持久化 | standing rules 跨轮保留 | 无状态，每次现判 | 记住 vs 重来 |
| 8 | 文件记忆 | `<workdir>/agent-file-memory/<session>` | 无，仅 transcript | 长期记忆 vs 单会话 |
| 9 | 技能 | 文件发现 + 脚本 runner + 审批契约 | 首条消息只列名字+路径，模型按需 read（`session.py:1070-1076`） | 加载 vs 按需 |
| 10 | 联网搜索 | 默认挂 hosted web search | 无（bash + curl） | 一等能力 vs 组合 |
| 11 | 上下文溢出 | 50% 淘汰工具结果 / 80% 截断（`contextwindow.go:10-31`），默认不挂 | 默认关；溢出时强制摘要一次（`1407-1409, 1746-1749`） | 阈值策略 vs 最后手段 |
| 12 | 上下文所有权 | 框架策略 + HistoryProvider | 模型可编辑 transcript（`1013-1054`） | 框架管 vs 模型管 |
| 13 | 历史持久化 | 每次服务调用持久化 | 每轮全量写 + `last_good` 快照 | 增量 vs 全量 |
| 14 | 循环上限 | 40 次工具调用/请求 | 1000 轮 + 成本上限 | 短回合 vs 长任务 |
| 15 | 终止判定 | 无 tool call；审批可暂停 | 无 tool call 且非 `incomplete`（`1878`） | 简单 vs 带截断判定 |
| 16 | 消息注入 | 默认开 | 队列 + 中途 steering，仅 GPT-6 家族（`832-870`、`providers.py:374-387`） | 默认可插话 vs 能力决定 |
| 17 | 错误恢复 | 中间件 + 工具错误回给模型 | 6 条自愈分支（`1753-1832`） | 契约 vs 修补 |
| 18 | 观测 | OTel spans + feature bitmask | journal + calltrace + 状态行（`1602-1608`） | 标准遥测 vs 自省账本 |
| 19 | 多 provider | 9 个 provider 包 | 3+1 方言 + 网关账号 + WS→HTTP 回退 | 广度 vs 自适配 |
| 20 | 沙箱 | 无（`shelltool` 交边界给部署方） | 无，且无审批（只有 hook） | 都没解决 |
| 21 | 并行工具 | 依 provider 能力 | 默认 `parallel_tool_calls=True` | 保守 vs 激进 |
| 22 | 交付形态 | 库（嵌进服务） | 完整应用（CLI/TUI/Web/Desktop/ACP） | 积木 vs 成品 |

**归纳**：AF 拿走的 14 项里，**10 项是产品化必需品**（审批、记忆、技能、观测、历史持久化、进度可见）；FreeHand 交回的 12 项里，**9 项只有前沿模型接得住**（计划、压缩、何时看图、何时停、怎么修上下文）。

---

## 5. 两个案例：同一问题的两种解法

### 5.1 上下文快满了

- **AF**：50% 预算先淘汰工具结果、80% 再截断最老消息组，还有滑动窗口/摘要可选——**阈值由工程定，模型不参与**（`contextwindow.go:10-31`）
- **FreeHand**：默认不压缩；真溢出时兜底摘要一次，摘要模板写死 7 个标题（`compaction.py:16-27`）——**平时交给模型删，框架只在"反正要失败"时出手**

### 5.2 模型做了一半出错了

- **AF**：工具错误作为 tool result 回给模型，由中间件决定重试/暂停；审批未响应就挂起整轮（`toolapproval.go:256-312`）
- **FreeHand**：把错误当"上下文损坏"来修——回滚 `last_good`、补孤儿 tool 结果、剥掉被拒的图片/推理块，然后继续跑（`1753-1790`）

一个是"守住契约"，一个是"修补现场"。

---

## 6. 选型矩阵

| 场景 | 选 | 理由 |
|---|---|---|
| 企业内交付、需要审计与"别再问我" | **AF-Go** | 常驻审批 + OTel + per-call 历史持久化，是合规能过的最低配 |
| 弱模型 / 中等模型 | **AF-Go** | FreeHand 作者自述弱模型下传统 harness 更好（README） |
| 前沿模型 + 成本敏感 + 长任务 | **FreeHand** | 202 词 + 单工具，省的是每轮固定开销 |
| 需要多 agent / workflow / checkpoint | **AF-Go** | FreeHand 明确不做（`AGENTS.md`） |
| 只需要一个可靠 bash 执行器 | **FreeHand** | 运行逻辑 1,909 行，调试面极小 |
| 需要移动端/多端 | 都不直接给 | AF 有 A2A/AG-UI 协议，FreeHand 有 ACP |

---

## 7. 混搭方案（比二选一更实用）

目标：**流程用 AF，提示与上下文所有权用 FreeHand。**

### 7.1 配置骨架

```go
cfg, err := harness.AgentConfig(harness.Config{
    Instructions:         ptr(""),        // 去掉 96 词规范，换成自己的 202 词
    DisableTodo:          true,           // 不替模型记 todo
    DisableAgentMode:     true,           // 不默认进 plan
    DisableFileMemory:    true,           // 记忆交给 transcript（若保留则改 false）
    DisableWebSearch:     false,          // 保留：企业场景通常要审计搜索
    DisableToolApproval:  false,          // 保留：这是相对 FreeHand 的核心增量
    ToolApproval:         toolapproval.Config{ /* 规则见 7.3 */ },
    DisableOpenTelemetry: false,          // 保留：观测
}, agent.Config{Name: "harness"})
```

效果：**轻提示 + 重观测 + 有审批**，去掉"计划/待办/进度节流"三块最强的约束。

### 7.2 要自己补的三个适配器

| 适配器 | 作用 | 参考实现 |
|---|---|---|
| `context.Owner` | 允许模型编辑 transcript，并按 sha 采纳 | `agent.py:1002-1054`（含 `tail` 合并语义） |
| `approval.Policy` | 把"每次批准"升级成"本次/永久/改参数" | `toolapproval.go:40-130`（AF 已有，接线即可） |
| `output.Capture` | 大输出落盘 + 截断视图回模型 | `agent.py:1567-1582` |

### 7.3 三个必须照搬的语义细节

1. **回滚点只在"API 已接受且无待定编辑"时更新**（`agent.py:1009-1011`）——否则坏上下文会污染 `last_good`。
2. **编辑发生在中途时要保留 tail**（`agent.py:1023, 1036`）——否则本轮新消息丢失。
3. **大输出落盘、按字节保留头尾**（`agent.py:1567-1574`）——否则 4MB 的日志会直接撑爆上下文。

---

## 8. 可迁移清单

### 8.1 值得抄

| 模式 | 出处 | 为什么 |
|---|---|---|
| 状态在磁盘、模型可写、按 sha 采纳 | `agent.py:1002-1054` | 比任何 context API 都好调试：改文件即改上下文 |
| `last_good` 只在被接受后更新 | `1009-1011` | "可编辑上下文"能安全落地的关键 |
| 完整输出落盘 + 截断视图回模型 | `1567-1582` | 一个 bash 工具就能撑住任意大输出 |
| 孤儿 tool_call 补结果 | `969-975` | 崩溃恢复后请求仍然合法 |
| 压缩请求隔离成一个"假 Agent" | `compaction.py:39-60` | 复用取消/计费，又不污染主对话 |
| 常驻审批规则（"别再问我"） | `toolapproval.go:4-12` | 产品化的最低体验线 |

### 8.2 不要抄

| 反模式 | 原因 |
|---|---|
| 把"是否压缩/何时看图/要不要计划"全交给模型 | 只有前沿模型接得住；弱模型会失控（FreeHand README 自述） |
| 无沙箱 + 无审批 | 产品化过不了安全评审（对照 adar 的信任门 `git/read/repo.ts:85-175`） |
| 靠 6 个错误码分支维持一致性 | 这是"模型可写状态"的必然税，产品应换结构化校验层 |
| 默认 `parallel_tool_calls=true` 且无审批 | 并发写同一文件的竞态无人兜底 |

---

## 9. 一页速记

- **FreeHand 的核心**：7 个文件的会话目录 + 1 个 bash + 8 种终止状态 + 3 个自愈回路 + 1 个可编辑 transcript。
- **AF-Go 的核心**：1 个配置函数 + 10 个默认组件 + 40 次/请求的自动调用上限。
- **共识**：单循环、compaction 默认关、provider 抽象。
- **分歧**：谁拥有上下文、谁决定何时停、谁负责审批。
- **结论**：**流程编排用 AF-Go，提示与上下文所有权用 FreeHand**；两者的接缝在 `harness.Config` 的 6 个开关上。

---

## 10. 未验证项

1. **未运行 FreeHand runtime**：本文所有行为来自静态阅读；`pre_bash_hook` 与 `last_good` 回滚未做端到端复现。
2. **未运行 AF-Go harness**：`harness.AgentConfig` 的实际接线（尤其 `DisableAgentMode` 后是否仍注入 mode 指令）未验证，需本机跑 `examples/02-agents/harness/step04_composite_harness` 确认。
3. **未核实 Python 版 AF 的对应组件**：本文只对照 Go 版；Python 1.0 的 harness 默认值可能不同。
4. **96 词 / 202 词为文件块实测**（含或不含声明行差异 ±6 词），不代表 token 数。
5. **"14 项 / 12 项"是分析口径的归纳**，不是官方分类。