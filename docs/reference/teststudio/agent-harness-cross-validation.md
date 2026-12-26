# Agent Harness 横向交叉验证报告

> **快照说明**：本文为 TestStudio 仓库 2026-12-11 前后的调研摘录，只作历史参考、不随其后提交更新；最新源码级交叉验证见 [`2026-12-24-yy-vs-teststudio-agent-compare.md`](../../2026-12-24-yy-vs-teststudio-agent-compare.md) §20（2026-12-24，TS `11211f03`）。

**8 个主流 Agent × 前序「五层质量闸门」结论**

> 调研日期：2026-12-11（所有版本号、星数为当日快照，会快速失效）
> 对象：Claude Code、OpenAI Codex、DeepSeek Harness、opencode、Pi、Google Antigravity、腾讯 WorkBuddy、QwenWork
> 方法：以官方文档、源码仓库、官方工程博客为一手证据（A 级），官方博客/发布说明为 B 级；未采信聚合站与二手评测
> 前序报告：`X五篇长文深度分析-AI产出的五层质量闸门.md`
> 本报告的唯一目的：**用 8 个真实产品的实现，去检验前序报告从 5 篇 X 长文里提炼出的那套结论——哪些被证实、哪些需要修正、哪些是文章作者的想当然。**

---

## 0. 一页结论

**结论一：前序报告的「五层」是分析框架，不是产品的真实分层。**

真实产品里这五层不是线性流水线，而是一个**四层堆栈 + 一个未实现层**：

```
            ┌─────────────────────────────┐
            │ 认知层（怎么做研究/怎么想）      │  ← 没有任何产品"实现"它
            ├─────────────────────────────┤     只提供接口：plan / goal / grill
   软约束 → │ 契约层（AGENTS.md、SKILL.md） │  ← 7/8 收敛，已成事实标准
            ├─────────────────────────────┤
   状态   → │ 角色/记忆层（记忆文件、人设）   │  ← 分歧最大，3 种立场
            ├─────────────────────────────┤
   硬约束 → │ 门禁层（hooks、审批、沙箱）     │  ← 与架构层强耦合，不能独立存在
            ├─────────────────────────────┤
   底座   → │ 架构层（事件总线、执行世界）     │  ← 门禁只是它的一个挂载点
            └─────────────────────────────┘
```

关键修正：**门禁层不是最后一层，而是挂在架构层事件总线上的横切层**。没有事件总线，就没有 hooks；没有"执行世界"抽象，就没有可替换的沙箱。前序报告把门禁讲成"第五道闸"，把架构讲成"第七个职责"，实际上顺序反了——**架构是前提，门禁是它的用法**。

**结论二：8 个产品的差异不在功能清单，而在三个取舍轴。**

功能清单高度同质（都能读写文件、跑命令、挂 MCP、定义技能）。真正分野的是：

| 取舍轴 | 问题 | 两个极端 |
|---|---|---|
| **轴一：上下文预算给谁** | 有限的 token 优先给人设与规则，还是优先给工具与按需加载？ | Pi（系统提示+4 工具 < 1000 token）↔ Claude Code（多级 CLAUDE.md + 18 类 hook + 厚工具面） |
| **轴二：确定性放在哪一层** | 靠模型自觉，还是靠 runtime 强制？ | Pi（默认 YOLO，作者称权限机制是 security theater）↔ Codex/Antigravity（OS 级沙箱默认开） |
| **轴三：谁拥有会话** | 单进程、服务端对象，还是平台资产？ | Pi（单进程 JSONL 树）↔ opencode（服务端对象，多客户端共享）↔ QwenWork/WorkBuddy（任务/项目为平台资产） |

**结论三：前序报告的三条跨篇结论，两条被证实、一条需要改写。**

| 前序结论 | 交叉验证结果 | 证据 |
|---|---|---|
| 「规则写两遍」：给模型读一遍、做成机械检查一遍 | **完全证实**，且这就是行业事实标准 | AGENTS.md（软）+ hooks/sandbox（硬）在 Claude Code、Codex、Antigravity、QwenWork 四家同时存在 |
| 「写的人不查自己的作业」 | **证实**，5/8 有显式独立验证者 | Codex `auto_review`、Antigravity `/teamwork` 的 Critic/Challenger/Auditor、Claude Code `/code-review`、opencode 的 plan agent、DeepSeek 的 code-review 类 skill |
| 「环境比指令重要」 | **需要改写**——两者不是同一根轴，不能互相替代 | 环境（沙箱/审批）决定**安全下限**；指令（契约）决定**质量上限**。8 个产品里没有一个用指令去替代沙箱；Pi 是唯一主动放弃沙箱的，且明确承认并承担风险 |

**结论四：一个前序报告漏掉、但 8 个产品全部指向的事实——上下文是唯一真正稀缺的资源。**

所有按需加载设计都指向同一件事：**不要一次把全部能力塞进 prompt**。

- Skills 只注入 `name + description` 目录，正文按需加载：DeepSeek、Codex、QwenWork、Antigravity、opencode、Pi 六家一致
- opencode 2.0 把 MCP 工具默认收进 Code Mode 命名空间，而不是直接列进工具表
- Pi 提供 `tool_search`，让模型自己声明"我需要哪个工具"
- Codex 的 AGENTS.md 链有 32 KiB 硬上限；Antigravity 单规则文件 24,000 bytes 截断、全局 + always_on 共享 20,000 tokens 预算
- Claude Code 的 `MEMORY.md` 启动时只加载前 200 行或 25 KB

**这不是优化技巧，这是所有 harness 在同一个物理约束下收敛出的同一套解法。**

---

## 1. 研究对象与证据边界

### 1.1 为什么这 8 个

用户点名的 8 个恰好覆盖了 4 种完全不同的产品哲学，这是本报告能做交叉验证的前提：

| 哲学 | 代表 | 核心主张 |
|---|---|---|
| **极简原语派** | Pi | 只给 primitives，不给 features；工作流归用户 |
| **平台化派** | Claude Code、Codex、DeepSeek Harness、opencode | 把 harness 做成可被二次开发的平台（SDK / App Server / 插件 / ACP） |
| **工作台派** | WorkBuddy、QwenWork | 交付物导向，用户不是工程师 |
| **Agent-first IDE 派** | Antigravity | 交互范式从"编辑文件"改成"审阅 artifact" |

### 1.2 证据等级与已知盲区

| 等级 | 含义 | 本次使用 |
|---|---|---|
| A | 官方文档、源码仓库 README、API 快照 | 主体 |
| B | 官方工程博客、官方发布说明 | 架构判断的主要依据 |
| C | 第三方评测、聚合站、社区文章 | **未采信**（Pi 的第三方对比、DeepSeek 的"两天 9 万星"类传闻均被排除） |

**必须先声明的盲区**（写进结论时会带标记）：

1. **QwenWork 是我自己所在的运行环境**。本报告中 QwenWork 一栏全部取自其公开文档站（docs.qwenwork.cn），不含任何内部实现信息；对其"内核/架构"层只做「未找到公开说明」标注，不做推断。
2. **WorkBuddy 与 CodeBuddy 是否同一内核，无官方声明**。有六条间接证据（共用文档站、静态资源走 `download.codebuddy.ai`、CLI 包名 `@tencent-ai/codebuddy-code` 而品牌叫 WorkBuddy、配置目录 `.codebuddy`、概念面重合），但**只能推断，不能断言**。
3. **WorkBuddy 桌面端的 hooks / 项目级指令文件规范未找到文档**。同站 hooks 文档属于 CodeBuddy CLI 分区，不能直接套用到桌面 App。
4. **Antigravity 是否完全闭源**：官网与文档均未见源码仓库或许可证声明，但这是「未找到」，不等于确认闭源。
5. **星数是瞬时值**，2026-12-11 抓取，且 DeepSeek Harness 处于极速增长期，数字时效性以天计。
6. **所有 benchmark 数字一律未引用**。Pi 作者自跑 Terminal-Bench 2.0，博文只给图表不给分数；DeepSeek、Antigravity、Codex 的官方页均未给出可与第三方横向比较的统一口径。

---

## 2. 基本盘对照

**表 1：形态、会话所有权、许可**

| 产品 | 厂商 | 形态 | 会话所有权 | 许可 | 星数@2026-12-11 | 版本 |
|---|---|---|---|---|---|---|
| **Claude Code** | Anthropic | CLI + VS Code/JetBrains + 桌面 + Web + 云 | 本地进程 / 云端会话 | **专有**（仓库公开，LICENSE = Commercial ToS） | 158,975 | v2.1.28x–3xx 区间 |
| **Codex** | OpenAI | CLI/TUI + 桌面 + 7+ IDE + Cloud | 本地 / 云端 workspace | **Apache-2.0**（CLI/SDK 开源；IDE、Cloud 闭源） | 137,956 | `rust-v0.177.1` |
| **DeepSeek Harness** | DeepSeek | 桌面(Electron) + Web + headless + SDK/ACP | profile 化的 dsh 运行时 | **MIT** | 293,462 | `0.2.2-rc.5`（developer preview） |
| **opencode** | Anomaly（原 sst） | TUI + 桌面(BETA) + Web + 独立 server | **服务端对象**，多客户端共享 | **MIT** | 232,445 | 2.x（2.2.x 门槛） |
| **Pi** | earendil-works | CLI/TUI + print + RPC + TS SDK | 单进程，JSONL 树 | **MIT** | 126,741 | `v1.9.1` |
| **Antigravity** | Google | 桌面 App + Web + CLI(`agy`) + 7 IDE 插件 + Python SDK | project（本地/云端） | 闭源 | — | App `2.39.0` |
| **WorkBuddy** | 腾讯 | 桌面 App + Web + IM 远程（微信/企微/钉钉/Slack/TG/Discord） | 任务 | 闭源 | — | 未取得 |
| **QwenWork** | 阿里 | Web + 桌面 + 移动 + 钉钉内嵌 | 任务 / 项目 / 协作空间 | 闭源 | — | 桌面 `2.5.2` |

三个立刻可见的事实：

1. **开源不等于可改**。Claude Code 仓库有 15.9 万星，但 LICENSE 全文是"All rights reserved"，公开的只是 issue 跟踪与插件样例。星数与可修改性是两件事。
2. **星数排序与工程成熟度排序不一致**。DeepSeek Harness 星数最高（29.3 万），但它是 developer preview，README 明写 *"THERE WILL BE COMPATIBILITY-BREAKING CHANGES"*，SAFETY.md 明写未做安全审计。opencode 23.2 万星，仓库还从 `sst/opencode` 迁到了 `anomalyco/opencode`。
3. **闭源的三个（WorkBuddy / QwenWork / Antigravity）都不是"少功能"，而是"换交付物"**：它们优化的是"用户能不能验收结果"，不是"开发者能不能改内核"。

---

## 3. 三个真正的取舍轴

这一节是本报告的分析骨架。后面所有横向对比表，都只是这三根轴在不同维度上的投影。

### 3.1 轴一：上下文预算给谁

同一个模型，装进不同的 harness，表现差异可以大于换模型。原因是 prompt 预算是零和的：给了人设就不能给工具，给了工具就不能给历史。

**两端与中间态：**

| 立场 | 产品 | 具体预算分配 |
|---|---|---|
| **极限压缩** | Pi | 系统提示 + 4 个工具定义（read/bash/edit/write）合计 **< 1000 token**；作者明确以此作为对 Claude Code「80% 功能用不上」的反驳 |
| **结构化管理** | Codex | prompt 三段式（instructions / tools / input）；AGENTS.md 链 **32 KiB 上限**；沙箱与审批模式变化时**追加新消息而不改旧消息**，以保住 prompt cache 前缀 |
| **分层预算** | Antigravity | 单规则文件 **24,000 bytes 截断**；全局 + `always_on` 规则共享 **20,000 tokens**；超额自动降级为"指针" |
| **懒加载索引** | Claude Code | `MEMORY.md` 启动只读前 **200 行 / 25 KB**，明细拆 topic 文件按需读；CLAUDE.md 支持 `@path` 导入但**最多 4 跳** |
| **命名空间折叠** | opencode 2.0 | MCP 工具默认收进 Code Mode 命名空间，不直接列进工具表（`codemode: false` 可退回） |
| **厚上下文** | Claude Code / WorkBuddy / QwenWork | 多级指令文件 + 内置连接器 + 技能目录 + 记忆系统同时在上下文里 |

**判断：**「极限压缩」和「厚上下文」都不是对错问题，是**任务类型问题**。改一个已知代码库的单点 bug，Pi 的 < 1000 token 提示让模型把所有注意力放在代码上；做一份跨 10 个数据源的调研报告，Pi 的极简提示反而是负债——它没有地方放"这个组织的报告规范"。

**这就是为什么 8 个产品里没有一家是纯极简或纯厚重：Pi 用扩展（skills/prompts/AGENTS.md）把自己变成可加厚；Claude Code 用子代理（独立上下文窗口，只回传摘要）把自己变薄。**

### 3.2 轴二：确定性放在哪一层

这是 8 个产品分歧最尖锐的地方，也是前序报告「门禁层」那一节真正该讨论的东西。

**三个答案：**

**答案 A：放进 runtime，用 OS 原语强制。**

| 产品 | 实现 | 默认状态 |
|---|---|---|
| Codex | macOS Seatbelt（`sandbox-exec` + SBPL，`deny default` 起手）、Linux bwrap + seccomp-bpf（vendor 了自己的 bwrap）、Windows 迁往 MXC | **git 仓库内默认 `workspace-write` + `on-request`**；非 git 目录默认 `read-only` |
| Antigravity | Linux kernel namespaces、macOS `sandbox-exec`、Windows AppContainer（需 Win11 24H2 + 2026-08 更新） | **默认开启**；默认只可写 workspace/temp/构建缓存，**默认无网络** |
| Claude Code | `@anthropic-ai/sandbox-runtime`（macOS Seatbelt / Linux bubblewrap + socat） | **默认关闭**（需 `/sandbox` 或 `sandbox.enabled`） |
| DeepSeek Harness | `dsh-sandbox-local`：Linux bwrap/Landlock、macOS Seatbelt、Windows ACL restricted-token | **per-call policy**（`read-only` / `workspace-write` / `danger-full-access`），按调用携带 |

**答案 B：放进模型，用规则与审批提醒。**

| 产品 | 实现 | 评价 |
|---|---|---|
| WorkBuddy | 两档权限（默认 / 完全访问）+ 安全中心（沙箱策略、删除保护、批量删除审批、敏感保护、审计日志） | 策略式，非 OS 原语；工作目录即权限边界 |
| QwenWork | 命令规则 35 条预设 + 文件规则 55 条预设，每条可选允许/询问/禁止，多条命中取更严格；策略组按优先级 1–9999 生效 | 规则引擎式；企业侧可下发"安全沙箱"策略（默认开/默认关/强制开） |
| opencode | 有序规则 `{action, resource, effect}`，**最后匹配者生效**，无匹配默认 `ask`；shell 权限由内置 scanner 解析 Bash/Zsh/sh/PowerShell | **明确无沙箱**：文档写明 shell 以宿主用户的文件系统/进程/网络权限运行 |
| Pi | **默认 YOLO**，无权限弹窗、无逐命令预检 | 作者原话：其它工具的权限机制多为 *"security theater"*；官方把"lack of a built-in sandbox"列为**预期行为**，建议整机跑在容器/VM 里 |

**答案 C：不做门禁，做可观测。**

Pi 是唯一明确选择这条路线的：它不拦你，但它让你**看得见**——`--mode json` 输出全量事件流、`/export` 导出 HTML/JSONL、`/session` 显示 token 与成本、`/bug` 生成含环境与诊断的报告。作者的理由是：**拦不住的东西不如看清楚**，而且权限弹窗会让用户形成"点允许"的肌肉记忆，反而降低警觉。

**交叉验证的关键发现：**

> 前序报告说「`echo "原因" >&2 && exit 2` 比一万句 prompt 都硬」——这句话被 8 个产品证实了，但**证实的方式比文章说的更根本**：hooks 之所以硬，不是因为它是 shell 脚本，而是因为它**挂在架构层的事件总线上，且不依赖模型的配合**。Pi 没有事件总线级别的 hooks 层，所以它做不到"硬"；它只能选择"不拦"。

### 3.3 轴三：谁拥有会话

| 模型 | 产品 | 含义 | 能开出什么能力 |
|---|---|---|---|
| **单进程** | Pi、Codex CLI、DeepSeek（本地 profile） | 会话是进程内存 + 一个 JSONL 文件 | 极低延迟、完全可读的会话格式、易于后处理；但不能多端接管 |
| **服务端对象** | opencode | TUI、Web、桌面**都连同一个中央进程**；`sessionID` 可被任意客户端 patch / fork / move / prompt | 远程驱动（`opencode pair`）、多客户端共享会话、把 session 移进新 worktree、agent 调用自身 API |
| **平台资产** | QwenWork、WorkBuddy、Antigravity | 会话是"任务/项目"，归属于工作空间 | 审计日志、定时任务、多端远程控制、团队共享、产物沉淀 |
| **云端 workspace** | Codex Cloud、Antigravity Remote Agents | 会话是隔离环境里的一次运行 | 电脑关机也能跑、并行多任务、环境可复用（VPN/Tailscale） |

**为什么这根轴重要：** 它决定了三件事的上限——**并行、审计、远程**。

opencode 的 client/server 架构是 8 个里最特别的：因为它把会话做成了服务端对象，所以它能做到"agent 调用自己的 API 把当前 session 移进一个新 worktree"。这个能力在单进程架构里做不出来。

---

## 4. 十维横向对照

### 4.1 形态与入口

| 产品 | CLI/TUI | IDE 插件 | 桌面 | Web | 移动 | 其他入口 |
|---|---|---|---|---|---|---|
| Claude Code | ✅ 主形态 | ✅ VS Code + JetBrains | ✅ macOS/Win | ✅ claude.ai/code | ✅ iOS/Android | GitHub Actions、GitLab CI、Channels（TG/Discord/iMessage）、`--teleport`、Agent SDK |
| Codex | ✅ `codex` / `codex exec` | ✅ VS Code/Cursor/Windsurf/Xcode/JetBrains | ✅ | ✅ | ✅ | Codex SDK、App Server、GitHub Action、`@codex review` |
| DeepSeek | ✅ headless / SDK / ACP profiles | ❌ | ✅ Electron | ✅ `:3080` | ❌ | Python/TS SDK、ACP server、SSH 执行后端 |
| opencode | ✅ TUI + `mini` + `run` | ❌ | ✅ BETA | ✅ `pair` 一次性链接 | ❌ | 独立 server + `@opencode/sdk`（可裁剪自建） |
| Pi | ✅ 唯一主形态 | ❌ | ❌ | ❌ | ❌ | print / `--mode json` / RPC（stdin-stdout JSON）/ TS SDK |
| Antigravity | ✅ `agy`（TUI + headless + ACP） | ✅ **7 个**（VS Code/VS/JetBrains/Android Studio/Zed/Xcode/Eclipse） | ✅ 独立 App | ✅ | ❌ | Python SDK、ACP server |
| WorkBuddy | ⚠️ 同族 CodeBuddy CLI 存在 | ⚠️ 同族 IDE 存在 | ✅ 主形态 | ✅ | ⚠️ 通过 IM 远程下发 | 内置浏览器、Office 窗口、6 个 IM 平台 |
| QwenWork | ❌ | ❌ | ✅ | ✅ | ✅ iOS/Android/HarmonyOS | 钉钉工作台内嵌、远程控制（手机操控本机）、OpenAPI |

**读法：**

- **只有 Pi 敢只做一个入口。** 其余 7 个都在铺 surface。Claude Code 的理由最明确也最值得抄：*"每个界面连接同一个 Claude Code 引擎"*，CLAUDE.md、settings、MCP 在各形态间通用——**surface 是壳，引擎是同一个**。
- **Antigravity 2.0 把 IDE 从 App 里删掉了。** 官方博客原话：*"a new, standalone desktop application … and there is no IDE"*。这是一个反直觉但有力的信号：agent-first 不等于"给 IDE 加个聊天框"，而是要一个**没有编辑器的地方**去审阅 agent 的产物。
- **WorkBuddy 与 QwenWork 把"移动端"做成了远程控制器而不是独立 agent。** QwenWork 的手机端可以操控已开启远控的那台电脑（调用本机应用、浏览器、本地文件，并在手机上处理权限请求）；WorkBuddy 走 IM 下发指令。这是"工作台派"的共同选择：**算力留在电脑上，手机只做遥控器**。

### 4.2 模型策略

| 产品 | 绑定 | 第三方 / 本地 | 模型路由 | 推理档位 |
|---|---|---|---|---|
| Claude Code | **仅 Claude** | ❌ 未找到非 Claude 接入 | `fallbackModel` 有序降级链 + `availableModels` 白名单 + 子代理独立模型 | `effortLevel` |
| Codex | 自家为主（`gpt-6.1-sol` 默认） | ✅ `--oss` 走 gpt-oss + Ollama/LM Studio；`[model_providers.*]` 任意 OpenAI 兼容端点 | `service_tier` / Fast mode / profile 切片 | `low`→`ultra` 六档 |
| DeepSeek | 自家为主 | ✅ 内置 anthropic/openai/moonshotai/zai provider；自定义端点四协议（OpenAI Chat / OpenAI Responses / Anthropic Messages / Gemini） | 子代理独立 `allowedRoutes` / `defaultRoute` | `low`/`high`/`max`，可声明式映射到线上字段 |
| opencode | 无绑定 | ✅ 大量 provider；**模型目录来自 models.dev**；自动发现 Ollama/LM Studio/vLLM | 无路由器，选择是显式 `provider/model#variant` | variant |
| Pi | 无绑定 | ✅ **15+ providers**；Ollama + llama.cpp/GGUF 专章 | 会话内 `/model` 热切换，**支持跨 provider 上下文交接**（thinking 转 `<thinking>` 文本） | 由 provider 决定 |
| Antigravity | Google 为主 | ⚠️ 含 **Claude Sonnet/Opus 5.5** 合作模型；**BYOK 仅 Gemini API Key**；SDK 侧可接 LiteRT/Ollama/LM Studio/vLLM | **"Orchestrator ≠ 路由器"**：planner 与 executor 在会话内来回交接，官方明确 *"isn't a router that classifies your prompt upfront"* | Low/Medium/High/Extra |
| WorkBuddy | 无绑定 | ✅ 混元/GLM/DeepSeek/Kimi/Gemini 内置；自定义 OpenAI 兼容 + OpenRouter + **Ollama** | 默认 Auto，由服务端路由（文档明示不保证覆盖所有模型） | 未找到 |
| QwenWork | 千问为基座 | ✅ 12 个模型可选（Qwen/GLM/DeepSeek/MiniMax/Step/Kimi）；企业版 **BYOK**；本地模型**未找到** | 模型策略组（按用户/部门白名单或黑名单，黑名单优先） | 未找到 |

**三个值得单独说的点：**

1. **Claude Code 是唯一"故意不支持第三方模型"的。** 这不是能力缺失，是产品选择：只有绑死模型，才能做 `auto` 模式那种"用另一个模型（默认 Sonnet 5）逐动作审查"的分类器设计。**换模型会让这套审查器的行为不可预测。**
2. **Antigravity 的 "Orchestrator" 是对"路由器"这个概念的公开否定。** 大多数产品把路由理解为"进门前分诊"；Antigravity 把它理解为"planning 与 execution 两种角色在同一会话内反复交接"，且两者可以用不同模型。这在架构上更接近"多智能体"，而不是"负载均衡"。
3. **Pi 的跨 provider 上下文交接是独有能力。** 换模型时把 Anthropic 的 thinking block 转成 `<thinking>` 文本，让新模型仍能读到上一段的推理过程。这是"同一会话中途换模型"能不能用的关键——大多数产品换模型等于丢推理链。

### 4.3 上下文与记忆

这是分歧最大的一维。**"记忆"在 8 个产品里至少有 4 种完全不同的理解。**

| 产品 | 压缩 | 记忆 | 检索 |
|---|---|---|---|
| **Claude Code** | `/compact` 手动 + auto-compact + idle compaction；`PreCompact`/`PostCompact` 可挂 hook | ✅ **auto memory**：写 `~/.claude/projects/<project>/memory/`，`MEMORY.md` 做索引，启动只读前 200 行/25 KB | Grep/Glob/LSP 工具 + 子代理探索；**无向量索引** |
| **Codex** | `/responses/compact` 专用端点，返回含 **opaque `encrypted_content`** 的 `type=compaction` 项；超 `auto_compact_limit` 自动 | ⚠️ `memories` feature，**默认 `false`** | 文件搜索工具；无向量索引 |
| **DeepSeek** | 压缩是**可替换能力缝**（`ctx.compaction`）：默认把区段换成一条摘要 + 三个 log-only 事件；支持 `compactRegion(start,end)` 按范围压缩；图片有 `compaction-image-offload` | ❌ **无内置记忆**，官方只给三个默认关闭的第三方记忆 MCP 参考配置 | 无 AGENTS.md 式多级加载；分层只体现在 **skills 发现优先级**（项目 `.dsh/skills` 100 → … → bundled 600） |
| **opencode** | `compaction.auto` 默认开，保留约 **15k tokens** 近期上下文，buffer 默认 15%；支持后台预写摘要 + provider 原生 checkpoint | ❌ 未找到 memory 功能 | **LSP 集成**（数十种语言服务器，默认关闭）；`references` 可把外部目录/Git 仓库作为命名上下文 |
| **Pi** | `contextTokens > contextWindow - reserveTokens`（默认 reserve 16384、keep 20000）；摘要格式固定为 Goal/Progress/Key Decisions/Next Steps/Critical Context | ❌ **无内建长期记忆**，官方定位"用扩展做" | 无索引；树状会话 + `/tree` 分支摘要 |
| **Antigravity** | 自动压缩 + `/compact`：把历史换成**结构化 checkpoint**，保留决策/文件路径/错误与修复/附件/活动后台任务/活着的 subagent/artifacts；CLI 会打印如 `182.4k → ~31.2k` | ❌ 未找到 | ✅ **文件索引**（workspace trust 后开始）+ `/codesearch`；无 LSP 文档 |
| **WorkBuddy** | ✅ 上下文压缩（更新日志证实）；**上下文用量可观测**：可看系统提示/对话/工具/MCP/Skills 各类别占用 | ✅ **本地记忆**：写本地文件跨会话保留；可"生成/管理/重置"；**可从 ChatGPT/Claude 导入记忆**；可按会话关闭 | 全局搜索 + 资料库；无向量索引文档 |
| **QwenWork** | ✅ 存在（从 `SessionStart` hook 的"压缩后重新进入会话"反推），策略未公开 | ✅ **最完整**：`SOUL.md` 人设 / 自定义指令 / `USER.md` 画像 / `MEMORY.md` 长期 / `memory/` 按天短期；可整目录导出导入做多设备同步 | 资料空间引用；无向量索引文档 |

**三种立场：**

**立场 1：记忆是产品能力（Claude Code、QwenWork、WorkBuddy）**

三家都做了"跨会话持久化 + 启动时按预算加载"。差别在**结构**：
- QwenWork 拆得最细：人设（SOUL）、画像（USER）、长期（MEMORY）、短期（memory/按天）四类分开，且可整目录同步；
- Claude Code 拆得最省：一个 `MEMORY.md` 当索引，明细拆 topic 文件，启动只读前 200 行——**用"索引 + 懒加载"换 token**；
- WorkBuddy 加了一个别人没有的入口：**从 ChatGPT / Claude 导入记忆**。这是把"迁移成本"当成增长手段。

**立场 2：记忆不是 harness 的事（DeepSeek、Pi、opencode）**

三家的理由不一样：
- DeepSeek 的理由是**架构纯粹性**：记忆会破坏"模型看得见 = 必须落日志"这条原则，所以干脆不做，让第三方 MCP 来做；
- Pi 的理由是**反功能主义**：记忆是 feature，不是 primitive；
- opencode 的理由未见明确表述，只是没做。

**立场 3：记忆默认关闭（Codex）**

`memories` feature 默认 `false`。这是一个折中：不否认记忆有价值，但默认不承担"记错了"的责任。

**交叉验证：前序报告说"环境比指令重要"，在记忆这一维上被部分证伪。**

如果环境（结构）真的比指令重要，那么"记忆文件长什么样"应该比"记忆里写什么"更重要。但实际证据是：**8 个产品里做得最细的记忆结构（QwenWork 四类文件）和做得最省的（Claude Code 一个索引）都能跑通**——真正决定记忆有没有用的，不是文件结构，而是**加载预算与触发时机**。Claude Code 的"前 200 行/25 KB"和 QwenWork 的"按天分文件"解决的是同一个问题：**别让记忆吃掉上下文**。

### 4.4 执行环境与沙箱（含网络）

**表：沙箱强度 × 网络管控**

| 产品 | 沙箱原语 | 默认 | 网络管控 | 受保护路径 |
|---|---|---|---|---|
| **Codex** | Seatbelt / bwrap+seccomp / MXC | git 内 `workspace-write`；非 git `read-only` | ✅ **最强**：`workspace-write` 默认断网；`[features.network_proxy]` + `domains` allow/deny（deny 优先，支持 `*.x`/`**.x`/`*`）；`allow_local_binding=false` 阻回环；**放行前做 DNS/IP 分类防 rebinding** | `.git`、`.agents`、`.codex`、`.aws` 递归只读 |
| **Antigravity** | namespaces / `sandbox-exec` / AppContainer | **默认开** | ✅ 默认无网络；`read_url` 授权域 → 出网白名单 | `~/.ssh`、`.env`、`~/.git-credentials`、配置目录默认屏蔽 |
| **Claude Code** | Seatbelt / bubblewrap+socat | **默认关** | ✅ 默认无直连出口，全经本机代理按 `network.allowedDomains` 校验（初始为空） | 默认隐藏 `~/.ssh`、`~/.aws`、`~/.config/gcloud`、`~/.azure`、`~/.kube` |
| **DeepSeek** | bwrap/Landlock / Seatbelt / ACL restricted-token | per-call policy | ❌ **明确不在词汇表内**：沙箱只管文件效果，"网络与进程可见性不在这个词汇表内" | 由 mode 决定可写根 |
| **WorkBuddy** | 策略式（文件/命令/网络访问策略） | 沙箱约束内运行 | ⚠️ 安全中心网络规则 + 代理策略（直接/跟随系统/手动） | 删除保护、敏感保护 |
| **QwenWork** | 策略式 + 企业可下发 | 默认开 / 可强制开 | ⚠️ 可信网络白名单 | 文件规则 55 条预设 + 自定义路径 |
| **opencode** | **无** | — | ❌ | 默认 `*.env` / `*.env.*` 为 `ask` |
| **Pi** | **无** | — | ❌ | 需 `protected-paths.ts` 示例扩展 |

**两个必须点出的结构性事实：**

**事实 1：只有 3 个产品做了"域级出网管控"（Codex、Antigravity、Claude Code），而这三家的实现路径不同。**

- Codex 最彻底：不只是 allow/deny，还做了 DNS rebinding 防护——**在放行前先解析域名并分类 IP**，防止 `evil.com` 解析到内网地址。
- Antigravity 最直观：把"允许读哪个 URL"直接映射成沙箱的出网白名单，语义一致。
- Claude Code 最保守：初始 `allowedDomains` 为空，等于默认全断。

**其余 5 个产品在这一维上是空的。** 这不是小缺口：agent 的主要数据外泄通道是网络，不是文件。

**事实 2：DeepSeek Harness 是唯一"公开承认沙箱语义不完整"的。**

其沙箱文档明确写："网络与进程可见性不在这个词汇表内"。这是一个罕见的工程诚实——大多数产品会把"文件沙箱"包装成"沙箱"，让用户以为全管了。

**事实 3：opencode 与 Pi 完全无沙箱，但两者的应对方式相反。**

- opencode 用**规则引擎**补：内置 scanner 解析 Bash/Zsh/sh/PowerShell，无法安全解析（`eval`、命令替换、heredoc）时**整条命令需审批**。这是一个很聪明的设计：**不试图沙箱化不可沙箱化的东西，而是识别"我读不懂这条命令"并升级为人工审批**。
- Pi 用**可观测性**补：不拦，但全量记录，并把"整机容器化"写进文档作为推荐部署方式。

### 4.5 权限模型

**表：审批粒度与模式**

| 产品 | 模式数 | 规则语法 | 特殊设计 |
|---|---|---|---|
| **Claude Code** | **6**（default / acceptEdits / plan / auto / dontAsk / bypassPermissions） | `Tool(content)`，如 `Bash(npm run lint)`、`Read(./.env)` | `auto` 由**独立分类器模型**（默认 Sonnet 5）逐动作审查；`deny` 在所有模式下生效，包括 bypass；**仓库内文件不能设 `auto`/`bypass` 为 defaultMode** |
| **Codex** | sandbox mode × approval policy 二维 | `[permissions.*]` profile + `requirements.toml` 管理员强制 | **默认值随目录是否受版本控制变化**；`approvals_reviewer="auto_review"` 把审批交给 reviewer agent，critical 直接拒，解析失败 **fail closed** |
| **Antigravity** | 三表 Deny/Ask/Allow | `action(target)`，**优先级 Deny > Ask > Allow**；POSIX 默认前缀匹配，`regex:` 可正则 | **命令含 `$(...)`、`<(...)`、Windows 全部 shell 时需整行精确匹配，否则回落 Ask**；隐式规则"写隐含读，拒读即拒写" |
| **opencode** | 有序规则，**最后匹配者生效** | `{action, resource, effect}`，effect ∈ allow/ask/deny；无匹配默认 `ask` | 审批选项 `once` / `always`（写入项目级 allow）/ `reject`；**保存的 allow 永不覆盖 deny**；上层 `policies` 为二元硬拒绝（不弹窗） |
| **DeepSeek** | 2（`ask` / `never`）+ sandbox mode | 预设只有 `workspace-write` 和 `danger-full-access` | **结果集封闭且 fail-closed**：`allowed-once`/`rejected`/`cancelled`/`unavailable`，只有第一个放行且**只放行被问的那一次**；`never` 在 waterfall 分发前生效，后注册的 listener 也绕不过 |
| **WorkBuddy** | 2（默认 / 完全访问） | 无工具级规则语法 | **完全访问是全局开关**，对所有已有与新建任务生效，且**不跨设备**；切换时明确列出放开的能力 |
| **QwenWork** | 3（每次询问 / 自动执行 / 禁用，针对电脑操控） | 命令规则 35 条 + 文件规则 55 条预设，每条可允许/询问/禁止，**多条命中取更严格**；策略组按优先级 1–9999，**组间不叠加** | 有【命中验证】；删除保护阈值默认 50 条；`PreToolUse` hook 可允许/拒绝/要求确认 |
| **Pi** | 0 | `--tools` / `--exclude-tools` / `--no-tools` 白名单 | **默认全放行**；只有 project trust（`.pi/settings.json` 等存在时要求信任决定） |

**四个设计细节值得单独记下来：**

1. **Claude Code 的 `auto` 模式是"用模型管模型"。** 这是唯一一个把审批本身交给 LLM 的设计，代价是审批行为不可预测（故有 `disableAutoMode` 给组织关）。Codex 的 `auto_review` 是同一思路但更保守：**只审"本来就要审批"的动作**，不是全部放行。
2. **DeepSeek 的审批语义是所有产品里最严的**：不是"允许这个工具"，而是"**允许这一次**"（`allowed-once`），且未应答即 `unavailable`（等于拒绝）。这是 fail-closed 的教科书实现。
3. **Antigravity 的"写隐含读、拒读即拒写"是一条被低估的设计。** 它堵住了一个常见漏洞：只 deny 读 `.env`，但允许写，模型可以先写一个脚本再执行它来读。
4. **opencode 的"最后匹配者生效"与 QwenWork 的"取更严格者"是相反的。** opencode 让用户能写"宽泛允许 + 后面精细拒绝"，是 Linux 风格；QwenWork 让多条规则命中时保守，是企业风格。两种都合理，但**不能混用**——同一套规则在两种引擎下结果不同。

### 4.6 扩展机制

**表：6 类扩展 × 8 产品**

| 产品 | Skills | MCP | Hooks | Subagents | 自定义命令 | 插件打包 |
|---|---|---|---|---|---|---|
| **Claude Code** | ✅ `skills/<name>/SKILL.md` | ✅ `.mcp.json`（可提交）+ 用户级 + 企业管控 | ✅ **~18 类事件** | ✅ `.claude/agents/*.md` | ✅ `commands/*.md` | ✅ 目录打包 skills/agents/hooks/MCP，marketplace 分发 |
| **Codex** | ✅ `~/.agents/skills` | ✅ `[mcp_servers.*]` | ✅ **12 类事件**（`hooks.json` 或 `config.toml` 内联） | ✅ `~/.codex/agents/*.toml` / `.codex/agents/` | ⚠️ `custom-prompts` 已废弃，官方指向 skills | ✅ plugin = skills + MCP，CLI `/plugins`（**IDE 不支持**） |
| **DeepSeek** | ✅ 目录包或扁平 `<name>.md`，**6 级发现优先级** | ✅ stdio + Streamable HTTP，工具名 `mcp__server__tool` | ❌ **无 hooks 层**，用 Cordis 事件（`agent/*`、`tools/*`、`approval/request` 等 waterfall）代替 | ✅ **一等公民**，且**可把别家 agent 当子代理**（Codex/Claude Code/ACP/DSH SDK） | ✅ `ctx.commands`（不产生模型回合） | ✅ bundle（npm 包或 git commit+path），自托管 JSON 索引 |
| **opencode** | ✅ `.opencode/skills/`，**兼容 `.claude/skills`、`.agents/skills`** | ✅ 本地/远程 + OAuth；2.0 默认进 Code Mode 命名空间 | ⚠️ 插件事件 | ✅ `mode: primary \| subagent \| all` | ✅ config `commands{}` | ✅ **80+ 内部插件**（2.0 把几乎全部功能做成插件） |
| **Pi** | ✅ `SKILL.md` + 附件，渐进披露 | ✅ stdio / streamable HTTP / OAuth（**态度已从"永不支持"反转为内建**） | ⚠️ 扩展事件（`session_before_compact`、tool/turn 生命周期） | ❌ **明确不做**，建议 tmux 开第二个实例 | ✅ prompt templates `/name` | ✅ "Pi packages" 经 npm/git（`pi install npm:@foo/pi-tools`） |
| **Antigravity** | ✅ `SKILL.md` | ✅ `~/.gemini/config/mcp_config.json` + `.agents/mcp_config.json`（remote 键 `serverUrl`） | ✅ **2.0 新增 JSON hooks** | ✅ `.agents/agents/<name>.md` + `define_subagent` 动态定义 | ✅ skills 即命令 | ✅ plugins + Marketplace |
| **WorkBuddy** | ✅ **市场 268 个 / 11 分类** + 上传 + AI 生成；兼容 **OpenClaw** 包 | ✅ 内置 5 个 + 自定义 | ❌ 桌面端未文档化 | ⚠️ 专家团（团长 + 分工），非用户可编程原语 | ✅ `/` 调用技能 | ⚠️ 技能包，非完整插件 |
| **QwenWork** | ✅ `~/.qwenworkcn/skills/`，`SKILL.md` 文件夹 | ✅ 自定义 MCP（JSON 导入 / 远程 URL / Streamable HTTP / 本地 stdio） | ✅ **6 类事件**（企业 HTTP 服务） | ⚠️ "多线并行"+"数字员工"，无用户可编程 subagent 文档 | ⚠️ 未见用户自定义命令文件 | ✅ 专家套件 / 技能 / 连接器三件套 + QWAPP 应用包 |

**三个结论：**

**结论 A：`SKILL.md` 已经是跨产品的事实标准。** Claude Code、Codex、DeepSeek、opencode、Pi、Antigravity、QwenWork 七家都用这个名字和大致相同的结构（`name` + `description` + 正文 + 可选附件），且都是"只注入元数据、正文按需加载"。**这是 8 个产品里收敛度最高的一件事**，比 AGENTS.md 还高——AGENTS.md 至少还有一个例外（DeepSeek）。

**结论 B：`hooks` 是分化最严重的一层，且分化方式不是"有没有"，而是"挂在哪"。**

- Claude Code / Codex / Antigravity / QwenWork：**配置文件里的声明式事件**（JSON/TOML），用户可写 shell 或 HTTP
- opencode / Pi：**代码里的扩展事件**（TS 模块注册 listener），用户要写代码
- DeepSeek：**没有 hooks 概念**，但有 Cordis 的 waterfall 事件——功能上等价，心智模型完全不同

这个分化有实际后果：**声明式 hooks 可以被非程序员维护，代码式不行。** 一个团队想让"每次 Edit 后跑 lint"，用 Claude Code 写 5 行 JSON，用 Pi 要写一个 TS 扩展模块。

**结论 C：DeepSeek 的子代理设计是 8 个里唯一的"反向兼容"。**

它可以把 **Codex、Claude Code、ACP、DSH SDK 当作子代理调用**（外部后端清单明确列出）。这意味着 dsh 可以当"编排层"，把别家 agent 当"执行层"。这是唯一一个在架构上承认"我可能不是最好的执行者"的产品。

### 4.7 多智能体与并行

| 产品 | Subagent 模型 | 嵌套上限 | 并行原语 | 独立上下文 |
|---|---|---|---|---|
| **Claude Code** | 内置 Explore（只读）/ Plan / general-purpose，按 `description` 自动委派 | 有深度上限 | 后台 agents 多会话并行 + `isolation: worktree` + cross-session messaging | ✅ 独立窗口，只回传摘要 |
| **Codex** | 内置 `default` / `worker` / `explorer`，同名可覆盖 | 未找到 | `max_concurrent_threads_per_session`（示例 8/6）+ Cloud 多任务 + worktree | ✅ 独立 thread，`/subagents` 切换 |
| **DeepSeek** | provider 注册表 + `startActivation`；**本地子代理是可续聊的 Agent**（独立 session、可冷恢复、可 `sendMessage`） | `maxDepth` | `SubagentCapacity { running, limit }` 显式容量 + Agent Teams（共享 task DAG） | ✅ 独立 session |
| **opencode** | `subagent` 工具，**始终后台运行**，父 agent 在子会话 idle 时收报告 | `experimental.subagent_depth` 默认 **1** | 后台 shell（`background: true`）+ worktree + 多 session 共享 server | ✅ 独立会话 |
| **Pi** | ❌ **无** | — | `codemode` 里用 `Promise.allSettled` 并发调工具 | — |
| **Antigravity** | 内置 `research`/`browser`/`self`；`define_subagent` 动态定义 | **10 层** | 三种编排器：`/boost`（窄而难）、`/swarm`（广而可切分，worker+verifier 共享留言板）、`/teamwork`（长周期 + Critic/Challenger/Auditor） | ✅ **不继承父上下文，从干净上下文起步** |
| **WorkBuddy** | 专家团（团长拆解 → 并行 → 整合）；"智能体团队管理"可关 | 未找到 | 多任务并行（产品级）+ 锁屏运行 | 未找到 |
| **QwenWork** | 数字员工（每协作空间 1 名）+ 托管智能体 | 未找到 | "任务编排：多线并行" | 未找到 |

**分歧点：subagent 是必需品还是反模式。**

- **Pi 的作者明确反对**：官方立场 "No sub-agents"，建议用 tmux 起第二个实例；并称"为不同功能并行开多个 subagent"是 anti-pattern。
- **其余 7 个全部把 subagent 做成一等公民**，Antigravity 甚至给到 10 层嵌套和 3 种编排器。

**怎么理解这个分歧：** Pi 的反对有具体理由——**可观测性**。子代理的上下文你看不见，它的错误你只能在父代理的摘要里看到，而摘要是有损的。Pi 选择"你能看见一切，代价是你得自己开 tmux"。

但 Antigravity 给出了一个反向解法：**子代理不继承父上下文，从干净上下文起步**。这同时解决了两个问题——污染（父上下文太长导致子代理跑偏）和可观测性（子代理的输入是明确的，你可以复现它）。

**这是本报告里我看到的最值得抄的一个设计。**

另一个值得记的：**DeepSeek 的 `SubagentCapacity { running, limit }` 是唯一把"并发容量"做成一等配置对象的。** 其他产品要么给个数字（`max_concurrent_threads_per_session`），要么不管。做成对象意味着它可被插件读取、可被 UI 展示、可被策略约束。

### 4.8 验证与可观测性

**表：回滚、审阅、日志**

| 产品 | 回滚机制 | 边界（不能回滚什么） | Diff | 日志/遥测 |
|---|---|---|---|---|
| **Claude Code** | ✅ **内置 checkpoint**：每轮生成，保留最近 **100** 个文件快照，`/rewind`（=`/undo`）可选恢复代码/恢复对话/"从这里总结" | **Bash 命令改动不追踪；子代理改动通常不恢复；符号链接/硬链接不恢复** | VS Code 内联 diff + 桌面视觉审 diff + `/code-review` | `~/.claude/debug/<session>.txt` + **OTel**（含 Audit security events / Audit MCP activity） |
| **Codex** | ⚠️ **交给 git**：官方两处都建议"任务前后打 Git checkpoint 以便 revert"；内部有 `task.undo` 埋点但无 `/undo` 文档 | — | `/diff`（含未跟踪文件）+ `/review`（PR 风格/未提交/单 commit/自定义，**只报发现不改工作区**） | **OTel**：`codex.conversation_starts` / `codex.api_request` / `codex.tool_decision`（含"来源是配置还是用户"）/ `codex.tool_result`；prompt 默认脱敏 |
| **DeepSeek** | ⚠️ **会话 fork**：`agents.create({source, inheritedEventCount})` 在 turn 边界分叉；日志可重放；`deliverables` 基于 git 快照做 `WorkspaceChangesSummary` | 无文件级 checkpoint | Web UI 就地显示 `turn 1 / +2 −1` | Trajectory 视图（timeline/turn/tool calls/payload/result/schema/timing）+ **OTLP 双通道** |
| **opencode** | ✅ **每步模型调用前后各一次快照**，`/undo`、`/redo`，**被撤下的 prompt 会放回输入框**；快照存独立内部 Git object DB | — | 交给 `git diff --stat` | session export（`--sanitize` 脱敏）+ `experimental/session/stats` |
| **Pi** | ❌ **无内置 undo/checkpoint**；可回退的是**对话**不是文件（`/tree` 在会话树跳转、`/fork`、`/clone`，原条目永不删除） | 文件改动需版本控制/快照/备份 | 无专门 diff 视图文档 | `/export`（HTML/JSONL）+ `/share` + `--mode json` 事件流 + `/session`（token/成本）+ `/bug` |
| **Antigravity** | ✅ `/rewind`（CLI）/ Revert（App）；`/fork` 分叉而非覆盖 | — | `/diff` 交互式查看器 + IDE 行级 Accept/Reject + **Artifacts 里的 unified multi-file diff** | `--output-format json\|stream-json` 输出 `step_update`（含 `tool_info`/`subagent_info`/逐 step usage）+ `result`（input/output/thinking/cache_read token）+ `init` 事件暴露工具清单与 `permission_mode` |
| **WorkBuddy** | ⚠️ 自动备份 + 删除保护 + 批量删除审批（无 rewind） | — | ✅ 结果区"变更"视图，逐文件查看改动 | 安全中心审计日志 + **上下文占用明细**（系统提示/对话/工具/MCP/Skills 分类） |
| **QwenWork** | ⚠️ 可恢复删除（非改动回滚） | — | ❌ 未找到 diff 视图 | **三层日志**：管理员日志（180 天）、用户日志（180 天）、**AI 日志（按对话轮次展示会话/模型/文件名/调用的技能/连接器/专家套件）** |

**三个关键观察：**

**观察 1：Claude Code 把"回滚边界"写进文档，这比回滚本身更有价值。**

它明确列出不能恢复的东西：Bash 命令的改动、子代理的改动、符号链接。这是罕见的诚实——大多数产品会说"支持 undo"，让你以为万事可回。**一个不知道边界的回滚机制，比没有回滚更危险。**

**观察 2：QwenWork 的"AI 日志"是 8 个里唯一以"对话轮次"为单位的审计。**

其他产品的日志是"工具调用日志"（Codex 的 `tool_decision`）或"会话日志"（Claude Code 的 debug 文件）。QwenWork 的 AI 日志按轮次展示"这轮用了哪个模型、读了哪些文件、调了哪些技能/连接器/专家套件"——**这是管理层要的东西，不是工程师要的东西**。这个差异恰好对应"工作台派"的定位。

**观察 3：只有 3 个产品有"独立审阅者"角色。**

Codex 的 `auto_review`（reviewer agent 查数据外泄/凭据探测/持久削弱安全/破坏性动作，critical 直接拒，**解析失败也 fail closed**）、Antigravity 的 `/teamwork`（Critic / Challenger / Auditor / Success Auditor 四个角色）、Claude Code 的 `/code-review`（+ 子代理独立上下文复审）。

这直接证实了前序报告的"写的人不查自己的作业"。但**证实的范围比文章说的窄**：8 个产品里只有 3 个把"独立审阅"做成了产品能力，其余 5 个要么交给 hook（自己配 lint），要么交给 git（自己 review diff）。

### 4.9 配置即代码

| 产品 | 指令文件 | 优先级 | 配置格式 |
|---|---|---|---|
| **Claude Code** | `CLAUDE.md` 四级（managed policy → `~/.claude/CLAUDE.md` → `./CLAUDE.md`/`./.claude/CLAUDE.md` → `./CLAUDE.local.md`）；**`AGENTS.md` 仅当无 CLAUDE.md 时读**，可用 `claude-md-and-agents-md` 同时读 | 设置五级：managed → `--settings` → `settings.local.json` → `settings.json` → `~/.claude/settings.json`；**列表型键跨层合并而非覆盖** | JSON（有官方 JSON Schema，可在编辑器内校验） |
| **Codex** | `AGENTS.md` 链：Codex home `AGENTS.override.md` → 项目根逐层到 cwd，每层按 `override → AGENTS.md → fallback` 取至多一个，**根到 cwd 顺序拼接，越近越后** | 七级：CLI 旗标 → 项目 `.codex/config.toml`（仅信任项目）→ `--profile` → 用户 → 云端托管 → `/etc/codex` → 内置 | **TOML** + `requirements.toml`（管理员强制） |
| **DeepSeek** | ❌ **无用户级多级指令文件**（仓库根 `AGENTS.md` 是给改 dsh 源码的 agent 用的）；分层只体现在 skills 发现优先级 6 级 | profile bundle → profile `cordis.patch.yml` → `$DSH_HOME/cordis.patch.yml` → `--patch`；**按 row id 整段替换** | **YAML**（Cordis 配置行 + patch 层，支持 `!!js`） |
| **opencode** | `AGENTS.md` 逐级加载（全局 → 向上至 home/项目根），`CLAUDE.md` 作为 fallback；`instructions` 支持 glob 与 HTTP(S) URL | 四级：`~/.config` → 项目 → `.opencode` → `/etc`；**同层 `.opencode` 覆盖直接文件** | **JSONC**（允许注释与尾逗号，有 schema） |
| **Pi** | `AGENTS.md` 从 `~/.pi/agent/` + 各级父目录 + cwd 分层加载；**也读 `CLAUDE.md`**；`SYSTEM.md` 替换系统提示、`APPEND_SYSTEM.md` 追加 | 项目级优先于用户级（**同名文件不合并**） | JSON + TS（扩展即代码） |
| **Antigravity** | `AGENTS.md` / `GEMINI.md` 常驻；`.agents/rules/*.md` **必须有合法 `trigger`，否则静默丢弃**；支持 `always_on` / `model_decision` / `glob` / `manual` 四种触发 | 工作区与全局**累加而非覆盖** | JSON（`settings.json`、`mcp_config.json`、JSON hooks） |
| **WorkBuddy** | ❌ 未找到项目级指令文件；可复用的载体是**技能目录**（用户级 / 项目级） | — | JSON（`~/.workbuddy-ai/models.json`，文档建议不用手改） |
| **QwenWork** | `AGENTS.md`（工作手册）+ `SOUL.md` + `USER.md` + `MEMORY.md`，位于 `~/.qwenworkcn/awareness/main`；**未找到项目级/目录级层级加载** | — | 文件 + UI；企业策略由后台下发 |

**这张表最重要的一行是"优先级语义"。** 同样是 `AGENTS.md`，四种不同语义：

1. **越近越强**（Codex、Claude Code、opencode、Pi）：子目录的规则覆盖父目录
2. **累加不覆盖**（Antigravity）：工作区与全局都生效，冲突时靠 `rules.json` 显式声明
3. **同名不合并**（Pi 的 `SYSTEM.md`）：项目级完全替换用户级
4. **只有一份**（QwenWork）：用户级单份，无项目概念

**这四条不能混用。** 一个人从 Codex 迁到 Antigravity，会以为"项目规则覆盖全局规则"，实际是"两个都生效"——这是迁移时最容易踩的坑。

**另一个值得记的细节：Antigravity 的 `.agents/rules/*.md` 缺 `trigger` 会静默丢弃。** 这是一个设计选择：宁可不加载，也不猜。代价是用户会以为规则生效了其实没有。

### 4.10 开放性与生态

| 产品 | 许可 | 可修改性 | 二次开发面 | 企业能力 |
|---|---|---|---|---|
| **Claude Code** | 专有（仓库公开但 All rights reserved） | ❌ 不可改 | Agent SDK（TS/Python）+ plugins + mods（JS 函数形式 hooks） | SSO、集中计费、server-managed settings、RBAC、Compliance API、HIPAA 配置档 |
| **Codex** | Apache-2.0（CLI/SDK/App Server 开源） | ✅ CLI 可改 | App Server + SDK + `openai/skills` + `openai/plugins` | RBAC、服务账号、网关、MDM/Intune/SCCM、合规 API、Usage Insights |
| **DeepSeek** | **MIT** | ✅ 全部可改（**连 agent loop 都是插件**） | bundle（npm/git）+ 自托管 JSON 索引 + ACP | ❌ **未找到**（无 RBAC/审计导出/SSO 文档） |
| **opencode** | **MIT** | ✅ 全部可改 | `@opencode/sdk`（可裁剪自建 server）+ `@opencode/client` + `@opencode/codemode` | 上层 `policies` 可经 MDM / `/etc/opencode` / Console workspace 下发 |
| **Pi** | **MIT** | ✅ 全部可改 | `pi-ai` / `pi-agent-core` / `pi-tui` / `pi-coding-agent` 四层可分别复用 | 无（个人工具定位） |
| **Antigravity** | 闭源 | ❌ | ACP server + Python SDK（PyPI `google-antigravity`） | IAM、VPC-SC、区域数据驻留、SSO/BYOID、请求/响应/遥测日志、Cloud Logging |
| **WorkBuddy** | 闭源 | ❌ | 连接器（MCP）+ 技能 + 专家套件 | **WorkBuddy Enterprise**（独立产品线）；审计日志、删除保护、批量删除审批 |
| **QwenWork** | 闭源 | ❌ | 开放平台（应用授权 + API Key + 会话 API：创建会话/发 prompt/读事件流/列 turns/取消 turn/取产物） | VPC / 旗舰版私有化 + PrivateLink；三层日志 180 天；模型策略组；BYOK |

**四个结论：**

1. **"开源"在这 8 个里分三档**：可改内核（DeepSeek、opencode、Pi）、可改外壳（Codex ——  CLI 开源但 IDE/Cloud 闭源）、不可改（Claude Code 仓库公开但 All rights reserved、三个闭源商业产品）。
2. **企业能力的分布与开源性负相关**。DeepSeek 最开放但企业能力最弱（无 RBAC/审计导出/SSO）；QwenWork/WorkBuddy/Antigravity 最闭源但企业能力最强（IAM、VPC、数据驻留、180 天日志）。
3. **闭源产品的开放面都在"API"而不是"源码"**：Antigravity 给 ACP + Python SDK，QwenWork 给会话 API + OpenAPI，WorkBuddy 给 MCP 连接器。**这是同一种策略：让你集成，不让你改。**
4. **Claude Code 的 `mods` 是一个信号**：它允许插件注册 JS 函数形式的 hooks 与 `agent.spawn`——在"不可改内核"的前提下，把"进程内扩展点"作为补偿。

---

## 5. 交叉验证：五层质量闸门 vs 8 个实现

### 5.0 复核方法

前序报告的五层，我用一句话各自复述，然后逐层问三个问题：**（1）有没有产品实现它？（2）实现得最完整的是谁？（3）文章的说法需要修正吗？**

| 层 | 前序报告的核心主张 |
|---|---|
| ① 认知层 | 好问题没有现成答案；四象限反幸存者偏差；找"临界切换值" |
| ② 契约层 | 把审美与规范写成可执行的契约（4px 栅格、9:1 配色、24px 框装 18px 图标、截图验收） |
| ③ 角色/记忆层 | 地基 7 条决定后面 43 条是否白搭；"环境比指令重要" |
| ④ 门禁层 | `echo "原因" >&2 && exit 2` 比一万句 prompt 都硬 |
| ⑤ 架构层 | Harness 七职责；模型只是推理引擎；先加传感器再加自主性 |

### 5.1 评分表

用 ●（产品级能力，有文档与默认行为）/ ◐（部分实现或需要用户自建）/ ○（无）三档。

| 层 | Claude Code | Codex | DeepSeek | opencode | Pi | Antigravity | WorkBuddy | QwenWork |
|---|---|---|---|---|---|---|---|---|
| ① 认知 | ◐ | ◐ | ◐ | ◐ | ○ | ● | ◐ | ◐ |
| ② 契约 | ● | ● | ○ | ● | ● | ● | ● | ● |
| ③ 角色/记忆 | ● | ◐ | ○ | ○ | ○ | ○ | ● | ● |
| ④ 门禁 | ● | ● | ◐ | ◐ | ○ | ● | ◐ | ● |
| ⑤ 架构 | ● | ● | ● | ● | ● | ◐ | ◐ | ◐ |

读法：**②和⑤是全员及格，③和④两极分化，①全员不及格。**

### 5.2 认知层：唯一没有人"实现"的一层

**没有任何产品内置"研究方法论"。** 8 个产品提供的都是**认知的接口**，不是认知本身：

| 产品 | 提供的接口 | 它其实是 |
|---|---|---|
| Antigravity | `/grill-me`（先反问对齐需求）、`/goal`（跑到完成不再中途要输入）、Artifacts 里的 implementation plan 需 Approve 后才动文件 | **把"想清楚"变成一道审批门** |
| Claude Code | `plan` 权限模式、Plan 子代理 | 只读规划阶段 |
| Codex | `update_plan` 工具、`/plan` | 待办列表 |
| opencode | `plan` agent（拒绝 edit） | 权限隔离出来的规划角色 |
| DeepSeek | `plan` / `goal` 工具 | 任务对象 |
| Pi | ❌ 无 plan mode，作者建议写 `PLAN.md` | 交给用户 |
| WorkBuddy / QwenWork | 任务拆解、专家团、多线并行 | 黑盒拆解 |

**这是本报告最重要的一个判断：前序报告把"认知层"放在第一层，是对的；但把它当成"可以写进 prompt 的东西"，是错的。**

证据：**8 个产品里没有一个试图用提示词教会模型"怎么找好问题"**。它们全都选择"在模型想完之后插一道人工审批"（Antigravity 的 plan Approve）、或"在模型想之前先逼它反问"（`/grill-me`）。

**换句话说：认知不可外包，只能被门禁化。** 产品能做的是"让你在错误方向上前进不超过一步"，不是"让模型学会判断方向"。

这恰好反过来支持了前序报告的一个隐含观点（好问题没有现成答案），但否定了它的实现路径（写 16 条法则进提示词）。

### 5.3 契约层：7/8 收敛，已是事实标准

**前序报告的"契约层"是全篇最实用的一节，也是被 8 个产品证实得最彻底的一节。**

| 前序主张 | 产品对应实现 |
|---|---|
| 把规范写成可执行契约 | `AGENTS.md`（7/8 支持）、`SKILL.md`（8/8）、`.agents/rules/*.md`（Antigravity）、`CLAUDE.md`（Claude Code、opencode fallback、Pi 兼容读） |
| 契约要有触发条件，不能全量加载 | Antigravity 的 `always_on` / `model_decision` / `glob` / `manual` 四触发；Claude Code 的 `.claude/rules/*.md` 按 `paths` 前置元数据做路径级按需加载；opencode 的 `instructions` 支持 glob |
| 契约要有硬预算 | Antigravity 单文件 24,000 bytes、全局 + always_on 共 20,000 tokens；Codex 32 KiB；Claude Code 200 行/25 KB |
| 用截图/产物验收，不靠自述 | Antigravity 的 Artifacts（截图、浏览器录制、unified multi-file diff）；WorkBuddy 的结果区预览（表格/文档/网页预览）；QwenWork 的"指哪儿改哪儿" |

**唯一的例外是 DeepSeek Harness。** 它没有用户级多级指令文件——仓库根的 `AGENTS.md` 是给"改 dsh 源码的 agent"用的，不是给用户配项目的。

这个例外很说明问题：**DeepSeek 把"契约"下沉到了 skills 的发现优先级**（项目 `.dsh/skills` 100 → … → bundled 600）。也就是说，它认为"规范"不是一份常驻文档，而是一组按优先级被发现的技能。**这是一个更彻底但也更贵的答案**：彻底在于没有"常驻 prompt 负担"，贵在于用户必须把规范改写成 skill。

### 5.4 角色/记忆层：分歧最大，且"环境比指令重要"需要改写

**先看记忆（已在上文 4.3 详述），这里只看"角色"。**

"角色"在 8 个产品里有一个清晰的谱系：

| 做法 | 产品 | 实现 |
|---|---|---|
| **角色 = 一个 agent 定义文件** | Claude Code（`.claude/agents/*.md`，可配 tools/model/permissionMode/maxTurns/skills/mcpServers/hooks/memory）、Codex（`~/.codex/agents/*.toml`）、opencode（Markdown + frontmatter）、Antigravity（`.agents/agents/<name>.md`） | 角色是**可版本控制的配置** |
| **角色 = 一份人设文件** | QwenWork（`SOUL.md` 协作风格 + `USER.md` 画像） | 角色是**跨任务常驻的状态** |
| **角色 = 一个产品包** | WorkBuddy（专家 = 人设 + 方法论 + 工具链；专家团 = 团长 + 分工） | 角色是**可分发的商品** |
| **角色 = 没有** | Pi（建议 tmux 开第二个实例）、DeepSeek（子代理有 `allowedRoutes`/`defaultRoute` 但没有"人设"概念） | 角色是**用户的工作流问题** |

**前序报告说"环境比指令重要"。交叉验证的结论是：这句话在 8 个产品里找不到支持，但它指向的东西是对的。**

找不到支持的理由：**没有一家用"环境"替代"指令"**。
- 最激进的 Pi 也只是**放弃门禁**换取可观测性，不是用"环境"去表达"规范"；
- 最厚的 Claude Code 是**两条腿走路**：`CLAUDE.md` 管质量，`hooks` + 沙箱管安全，谁也不替代谁。

但它指向的东西是对的：**指令的有效性依赖环境提供的反馈回路**。同一句"提交前跑测试"：
- 在 Claude Code 里，它可能被 `PostToolUse` hook 匹配 `Edit|Write` 强制执行 → 有效
- 在 Pi 里，它只是一句话 → 靠模型自觉

**所以正确的表述是：环境决定指令能不能被验证，不决定指令对不对。** 这是本报告对前序报告最重要的一处修正。

### 5.5 门禁层：hooks 成熟度阶梯

前序报告说「`echo "原因" >&2 && exit 2` 比一万句 prompt 都硬」。这句话被证实了，但**证实的机制比文章说的更根本**。

**先看证据：8 个产品的 hooks 成熟度阶梯。**

| 级别 | 产品 | 事件数 | 形态 | 能否阻断 |
|---|---|---|---|---|
| L4 全事件总线 | **Claude Code** | ~18 类（含 `PreToolUse`、`PostToolUseFailure`、`PostToolBatch`、`PermissionRequest`、`PreModelSwitch`、`InstructionsLoaded`、`ConfigChange`、`FileChanged`、`WorktreeCreate/Remove`、`PreCompact`/`PostCompact`、`SubagentStart/Stop`） | JSON 声明 + shell/HTTP | ✅ 含阻断、改写、side-record |
| L4 全事件总线 | **Codex** | 12 类（`SessionStart` 5 种触发 / `UserPromptSubmit` / `PreToolUse` / `PostToolUse` / `PermissionRequest` / `PreCompact` / `PostCompact` / `SubagentStart` / `SubagentStop` / `Stop` / `Interrupt` / `SessionEnd`） | `hooks.json` 或 `config.toml` 内联；动作可以是 shell 或 **MCP 工具调用** | ✅ |
| L3 关键点 | **Antigravity** | 2.0 新增 JSON hooks，文档未列全事件表 | JSON | ✅ "intercept and control" |
| L3 关键点 | **QwenWork** | 6 类（`SessionStart` / `UserPromptSubmit` / `PreToolUse` / `PostToolUse` / `Stop` / `Notification`） | 企业 HTTP 服务 | ✅ `PreToolUse` 可允许/拒绝/要求确认；`PostToolUse` **事后不可撤销** |
| L2 代码式 | **opencode** | 插件事件 | TS 模块 | ✅ |
| L2 代码式 | **Pi** | 扩展事件（`session_before_compact`、`session_before_tree`、tool/turn 生命周期） | TS 模块 | ✅ |
| L1 架构事件 | **DeepSeek** | 无 hooks 概念，但有 Cordis waterfall（`agent/*`、`tools/*`、`fs/*`、`system-prompt/assemble`、`approval/request`） | YAML 配置 + 插件 | ✅ **waterfall 语义 = 不调用 `next()` 就短路** |
| L0 无 | **WorkBuddy**（桌面） | 未文档化 | — | — |

**然后看机制：为什么 hooks 比 prompt 硬？**

前序报告的答案是"因为它是 shell 脚本，能被机械执行"。这只是表层。真正的机制有三条，都能在证据里看到：

**机制 1：hooks 挂在架构层的事件总线上，不依赖模型配合。**

DeepSeek 的文档把这件事说得最清楚：Cordis 的 waterfall 是"环绕中间件"语义，**监听器必须调用 `next()` 才委派下去，不调用即短路**。审批、权限、压缩之所以能插在链路中间，就是因为它们挂在这条总线上。

反过来说：**Pi 没有这条总线，所以它做不到 hook。** 它只能选择"不拦"（YOLO）或"在扩展里写代码"（L2）。这不是设计品味问题，是架构决定的。

**机制 2：hook 的返回值是封闭集合，模型无法用语言影响它。**

DeepSeek 的审批结果是 `allowed-once` / `rejected` / `cancelled` / `unavailable`，**只有第一个放行，且只放行被问的那一次**。Claude Code 的 `deny` 在包括 `bypassPermissions` 的所有模式下生效。opencode 的"保存的 allow 永不覆盖 deny"。

这些设计的共同点：**模型说什么都不改变结果。** 这正是"比一万句 prompt 硬"的物理含义。

**机制 3：`PostToolUse` 是"事后不可撤销"，这是故意设计的。**

QwenWork 的文档明确写 `PostToolUse` 事后不可撤销。这句话看着像限制，实际是一条门禁设计原则：**能拦的必须在事前拦，事后的钩子只做记录与补偿，不做否决。** 否则用户会形成"反正事后能撤回"的心理，放松事前审查。

**但 hooks 也有一个前序报告没提的代价：配置的复杂度会指数上升。**

Claude Code 有 18 类事件，每类都能挂多个 matcher，每个 matcher 可以指向一个 shell 命令。这让"配置即代码"逼近图灵完备——而图灵完备的配置文件，是一种新的编程语言，需要测试、需要 review、需要版本管理。**这是 hooks 模式的隐性成本：门禁本身成了需要门禁的东西。**

### 5.6 架构层：三种内核答案

前序报告的架构层主张：模型只是推理引擎，harness 有七项职责；先加传感器再加自主性。

**8 个产品给出了三种"内核"答案：**

**答案 A：可替换内核（DeepSeek Harness）**

官方原话：**"model adapter、tool registry、session log、agent loop 本身"都是插件**，"没有特权内核可打补丁，你只能在别的插件旁边再挂一个插件"。

这是 8 个里对"模型只是推理引擎"最彻底的实现：**连 agent loop 都能换**（改它必须同步改架构文档）。它落到"能力缝三件套"：Service Definition（接口）/ Service Provider（实现）/ Consumer（通常是面向模型的工具）。

**答案 B：可组合外壳（Claude Code、Codex、WorkBuddy）**

- Claude Code：官方明确"每个界面连接同一个 Claude Code 引擎"，CLAUDE.md / settings / MCP 跨形态通用。
- Codex：官方明确 CLI / Cloud / VS Code 扩展共享同一个 "Codex harness"。
- WorkBuddy：桌面 WorkBuddy 与同族 CLI（`@tencent-ai/codebuddy-code`）概念面重合（子代理、上下文压缩、MCP、Skills、记忆）——但**同内核无官方声明**，只能算间接证据。

**答案 C：极简原语（Pi）**

四层可分别复用：`pi-ai`（unified LLM API，把 provider 差异收敛到 4 种底层 API）→ `pi-agent-core`（agent loop）→ `pi-tui`（retained-mode + 差分渲染）→ `pi-coding-agent`（CLI）。

这不是"少做功能"，是**把功能做成库**。`pi-ai` 可以被别的项目单独用，`pi-tui` 也可以。**Pi 卖的不是产品，是可组装的零件。**

**这三种答案对应三种商业逻辑：**

| 答案 | 逻辑 | 谁买单 |
|---|---|---|
| 可替换内核 | 卖"自由度"，赌生态会长出来 | 想自建的团队 |
| 可组合外壳 | 卖"一致性"，赌同一引擎能覆盖多场景 | 想统一工具链的组织 |
| 极简原语 | 卖"可控性"，赌有人愿意自己组装 | 想完全掌控的个人/小团队 |

**关于"先加传感器再加自主性"：**

这句话被证实了，而且有具体的产品证据——**所有产品的迭代顺序都是先加可观测性，再加自动化**：

- Antigravity 先做 Artifacts（可审阅的产物）和 `/context`（上下文占用），2.0 才做 Dynamic subagents 和 Scheduled Tasks；
- Codex 先有 `/diff`、`/status`、`codex.tool_decision` 遥测，才有 `auto_review` 与 Cloud 并行；
- QwenWork 先有上下文占用明细与三层日志，才有"多线并行"；
- opencode 先有每步快照与 `/undo`，才有 `subagent` 后台运行。

**没有一家的顺序是反的。** 这是一个很强的经验规律：**可观测性是自主性的前置条件，不是伴随物。**

---

## 6. 八个真实分歧

前面几节是"共同点"。这一节是 8 个产品真正互相不同意的地方——**每一条都是路线选择，不是功能缺失。**

### 分歧 1：权限是边界，还是表演？

- **Pi**：`pi runs in full YOLO mode`。作者称其它工具的权限机制多为 *"security theater"*，并把"lack of a built-in sandbox"列为**预期行为**。
- **Codex / Antigravity**：OS 级沙箱**默认开**，Codex 还额外做 DNS rebinding 防护。

**这不是"严格 vs 宽松"，是对人性的不同判断。** Pi 的判断是：弹窗会让用户形成"点允许"的肌肉记忆，反而降低警觉，所以不如不弹、但全记录。Codex/Antigravity 的判断是：默认状态下不该给模型全权，因为大多数用户不会读弹窗。

**证据偏向后者**：8 个产品里 6 个有某种默认拦截（Codex/Antigravity/Claude Code/DeepSeek/QwenWork/WorkBuddy），只有 Pi 和 opencode 明确不拦。而 opencode 不拦是因为它选择用"规则引擎 + 无法解析就审批"来替代，这是第三种答案。

### 分歧 2：MCP 该默认全量暴露，还是折叠进命名空间？

- **DeepSeek / Codex**：MCP 工具直接以 `mcp__<server>__<tool>` 全量注册进工具表。
- **opencode 2.0**：默认收进 **Code Mode 命名空间**，`codemode: false` 可退回。
- **Pi**：曾明确"does not and will not support MCP"，后来内置，并用 `tool_search` 让模型按需声明。
- **opencode 的 `execute` 工具**：内置极简 JS 运行时，可批量组合工具、并行调用。

**这是一场关于"上下文税"的争论。** 每个 MCP server 暴露 10 个工具，5 个 server 就是 50 个工具定义进 prompt。DeepSeek/Codex 选择"全给，让模型自己挑"；opencode/Pi 选择"折叠，让模型先学会怎么用再调用"。

**目前没有定论，但有一个可观测的信号**：opencode 2.0 把 MCP 默认折叠，说明它在实践中发现"全量暴露"的代价大于收益。

### 分歧 3：subagent 是必需品，还是反模式？

- **Pi**：明确不做，建议 tmux 开第二个实例；作者称"为不同功能并行开多个 subagent"是 anti-pattern。
- **其余 7 个**：全部一等公民。Antigravity 给到 10 层嵌套 + 3 种编排器（`/boost`、`/swarm`、`/teamwork`）。

**Pi 的理由是可观测性**：子代理的上下文你看不见，错误只能在父代理的摘要里看到，而摘要是有损的。

**Antigravity 给出了一个可能让双方都满意的解法**：**子代理不继承父上下文，从干净上下文起步。** 这同时解决了污染（父上下文太长导致跑偏）和可观测性（子代理的输入是明确的，可复现）。

**这是本报告认为最值得跨产品移植的一个设计。**

### 分歧 4：记忆是产品能力，还是用户责任？

- **产品能力**：QwenWork（4 类文件 + 按天短期 + 可整目录同步）、Claude Code（auto memory + 索引 + 200 行预算）、WorkBuddy（本地记忆 + 可从 ChatGPT/Claude 导入）。
- **用户责任**：Pi（"用扩展做"）、DeepSeek（三个默认关闭的第三方 MCP）、opencode（未找到）。
- **默认关闭**：Codex（`memories` feature 默认 `false`）。

**分歧的实质是"谁来承担记错的责任"。** 产品能力派承担（所以要可重置、可按会话关闭、可整目录导出）；用户责任派不承担。

**一个容易被忽略的细节**：WorkBuddy 支持**从 ChatGPT / Claude 导入记忆**。这是把"迁移成本"变成增长手段——但同时也意味着**记忆是可被第三方格式污染的输入**。

### 分歧 5：会话归谁所有？

（已在 3.3 详述。）核心分歧：单进程（Pi/Codex CLI）vs 服务端对象（opencode）vs 平台资产（QwenWork/WorkBuddy/Antigravity）vs 云端 workspace（Codex Cloud）。

**这根轴的后果最实际**：opencode 因为会话是服务端对象，所以能做到"agent 调用自己的 API 把当前 session 移进一个新 worktree"；单进程架构做不出来。

### 分歧 6：内核该不该可替换？

- **DeepSeek**：连 agent loop 都是插件。
- **opencode**：2.0 把几乎全部功能做成 80+ 内部插件。
- **Pi**：primitives 化，四层库可分别复用。
- **Claude Code / Codex**：内核不可换，但开放扩展点（plugins、mods、App Server、SDK）。
- **三个闭源商业产品**：不可换，开放 API。

**这不是"开放程度"排序，是"谁来承担升级责任"的排序。** 可替换内核意味着升级可能破坏你的定制（DeepSeek 明写 breaking changes）；不可换内核意味着升级由厂商保证，但你的定制必须走扩展点。

### 分歧 7：配置该用什么格式？

| 格式 | 产品 | 优点 | 代价 |
|---|---|---|---|
| **TOML** | Codex | 无歧义、适合深嵌套 | 数组整体替换，无法局部合并（Codex 用 table 表达 permission profile 来绕过） |
| **YAML** | DeepSeek | 可读、支持 `!!js` 表达式 | 缩进敏感；表达式让配置变成代码 |
| **JSONC** | opencode | 可注释、有 schema | 不是标准 JSON，工具链要适配 |
| **JSON** | Antigravity、Claude Code、WorkBuddy、QwenWork | 有 schema、可校验（Claude Code 的 schema 挂在 json.schemastore.org） | 无法注释（Claude Code 靠文档而非注释） |
| **TS** | Pi | 图灵完备、可编程 | 需要编译/加载；配置不再是数据 |
| **UI + 文件混合** | WorkBuddy、QwenWork | 非工程用户可用 | 不可 diff、不可 code review |

**没有赢家。** 但有一个趋势：**越偏工程的越往代码走（Pi 的 TS、DeepSeek 的 YAML+JS），越偏办公的越往 UI 走。**

### 分歧 8：验证责任在谁？

| 立场 | 产品 | 具体做法 |
|---|---|---|
| **harness 内置回滚** | Claude Code（100 个快照 + `/rewind`）、opencode（每步前后快照 + `/undo`/`/redo`）、Antigravity（`/rewind` + `/fork`） | 用户不需要懂 git |
| **交给 git** | Codex（官方建议"任务前后打 Git checkpoint"）、Pi（建议"改动前先提交"）、DeepSeek（会话 fork + git 快照汇总） | 用户必须懂 git |
| **内置独立审阅者** | Codex（`auto_review`）、Antigravity（`/teamwork` 四角色）、Claude Code（`/code-review`） | 不靠用户 review |
| **什么都不内置** | Pi | 用户自己负责 |

**这一维的分野比"功能多少"更能说明产品定位。** 内置回滚是"我替你兜底"，交给 git 是"你自己兜底"，内置审阅者是"我不信你也不信模型"。

---

## 7. 选型决策树

不要按"功能最多"选，按**你的瓶颈在哪**选。

```
你的瓶颈是什么？
│
├─ ① "我要能看见模型每一步在干什么，并且能改它"
│   └─ Pi（< 1000 token 提示 + 全量事件流 + 四层库可拆）
│      代价：无沙箱、无 hooks、无 subagent、无 undo
│
├─ ② "我要团队统一，且门禁要硬到不可绕过"
│   └─ Claude Code（18 类 hooks + 6 权限模式 + checkpoint 100 快照）
│      代价：只能 Claude 模型；专有许可，不可改内核
│
├─ ③ "我要开源可改，同时沙箱与网络管控最强"
│   └─ Codex（Seatbelt/bwrap/MXC + 域级出网 + DNS rebinding 防护）
│      注意：IDE 与 Cloud 不开源
│
├─ ④ "我要改内核，甚至换掉 agent loop"
│   └─ DeepSeek Harness（连 agent loop 都是插件，MIT）
│      代价：developer preview，明写 breaking changes，无企业能力，无沙箱网络层
│
├─ ⑤ "我要多 provider + 多端共享会话 + 远程驱动"
│   └─ opencode（服务端对象 + `pair` + SDK 可裁剪自建）
│      代价：无沙箱、无 IDE 插件、无长期记忆
│
├─ ⑥ "我要审阅 agent 的产物，而不是盯着 tool call"
│   └─ Antigravity（Artifacts + plan 审批 + 三种编排器 + 10 层嵌套）
│      代价：闭源、模型以 Google 为主
│
└─ ⑦ "我的用户不是工程师，交付物是文档/表格/PPT/报告"
    ├─ 要腾讯生态（QQ 邮箱/腾讯文档/TAPD/微云）→ WorkBuddy
    └─ 要阿里/钉钉生态 + 企业管控（35+55 条规则、三层日志）→ QwenWork
       代价：闭源、无 CLI、规则不可移植
```

**一个补充判断：如果你不确定，先看"你团队里有没有人愿意写 hooks"。**

- 有 → 选 Claude Code 或 Codex，让门禁长在配置里
- 没有 → 选 QwenWork / WorkBuddy / Antigravity，让门禁长在默认值里

**这是 8 个产品里最真实的一条分界线：门禁的维护成本，决定了它会不会被用起来。**

---

## 8. 可移植的最小门禁集

下面 8 条是从 8 个产品的实现里抽出来的**共性最小集**。每条都标注"哪些产品原生支持"，方便你在任何工具上落地。

| # | 门禁 | 为什么必须有 | 原生支持的产品 |
|---|---|---|---|
| 1 | **指令文件单一真相源**：根 `AGENTS.md` + 目录级覆盖 | 规则写两遍的第一遍 | Claude Code（需开 `claude-md-and-agents-md`）、Codex、opencode、Pi、Antigravity、QwenWork、WorkBuddy（技能形式） |
| 2 | **`PreToolUse` 硬拦截**：危险命令前缀 deny（`git push`、`rm -rf`、`curl \| sh`） | 规则写两遍的第二遍 | Claude Code、Codex、Antigravity、QwenWork、opencode（规则引擎）、DeepSeek（waterfall） |
| 3 | **`PostToolUse` 机械校验**：`Edit\|Write` 后强制 lint/typecheck | 让"写的人不查自己的作业"变成机器的事 | Claude Code、Codex、Antigravity、QwenWork |
| 4 | **沙箱默认开 + 网络默认关** | 数据外泄的主通道是网络，不是文件 | Codex、Antigravity、QwenWork（可强制）、Claude Code（可选，需手动开） |
| 5 | **受保护路径 deny**：`.git`、`.env`、`.ssh`、云凭据 | 一次误读就是一次泄露 | Codex（内置递归只读）、Antigravity（默认屏蔽）、Claude Code（默认隐藏）、QwenWork（文件规则）、opencode（默认 `*.env` ask）、Pi（需扩展） |
| 6 | **独立验证者角色**：不让写的人自己判 | 自己 review 自己的 diff 等于没 review | Codex `auto_review`、Antigravity `/teamwork` 四角色、Claude Code `/code-review` |
| 7 | **可回滚**：checkpoint 或强制 git 提交 | 没有回滚的自动化是赌博 | Claude Code（100 快照）、opencode（每步快照）、Antigravity（`/rewind`）、Codex/Pi/DeepSeek（靠 git） |
| 8 | **审计出口**：OTel 或平台日志 | 出事时唯一能复盘的东西 | Claude Code（OTel + 安全/MCP 审计）、Codex（OTel + `tool_decision`）、DeepSeek（OTLP 双通道）、QwenWork（三层日志 180 天）、WorkBuddy（审计日志）、Antigravity（Cloud Logging） |

**如果你只能做三条，做 2、4、7。**

理由：2 拦住不可逆的破坏，4 拦住不可见的泄露，7 给前两条兜底。其余五条都是"提高质量"，这三条是"限制损失"。

**一个反直觉的建议：第 6 条（独立验证者）的投入产出比，通常高于第 3 条（lint 回路）。**

因为 lint 只能查语法与风格，而独立验证者能查"这个改动是不是解决了原问题"。Codex 的 `auto_review` 甚至专门查四类：数据外泄、凭据探测、持久削弱安全、破坏性动作——**这四类都不是 lint 能查的**。

---

## 9. 风险清单

### 9.1 供应链：配置文件就是代码执行面

`.claude/settings.json`、`.codex/hooks.json`、`.agents/rules/*.md`、`SKILL.md`、`hooks`、`plugins` —— **每一个都是"clone 即执行"的入口**。

| 产品 | 已有的防护 | 缺口 |
|---|---|---|
| Claude Code | `allowManagedHooksOnly`、`allowedMcpServers`/`deniedMcpServers`、项目级 allow 需"信任该文件夹" | hooks 本身可执行任意命令；`deny` 立即生效但 hook 不 deny |
| Codex | `requirements.toml` 管理员强制、项目配置仅信任时加载 | hooks 动作可以是 MCP 工具调用，等于把执行权交给第三方 server |
| QwenWork | 技能安装强制安全检测，**不可跳过**；`PreToolUse` 可拒绝 | 企业 HTTP 服务形式的 hook 依赖外部服务可用性 |
| WorkBuddy | 技能上传必检，"非高风险自动继续，高风险始终需要手动确认"，**检测不可跳过** | 桌面端 hooks 未文档化，等于不可审计 |
| DeepSeek | **无** —— SAFETY.md 明说"沙箱与审批不保证隔离"、未做安全审计 | 第三方插件可加载任意代码 |
| Pi | project trust（`.pi/settings.json` 等存在时要求信任决定） | **默认 YOLO**，trust 只决定"要不要读配置"，不决定"要不要限制执行" |
| opencode | 上层 `policies` 二元硬拒绝（不弹窗），可经 MDM 下发 | **无沙箱**：shell 以宿主用户权限运行 |
| Antigravity | Deny > Ask > Allow 三表；企业账号可禁 `Auto` 预设 | 闭源，无法审计 hook 实现 |

**最危险的一种组合是"仓库里提交了 hooks/settings + 团队成员直接 clone"。** Claude Code 的项目级 allow 规则需要"信任文件夹"才生效，但 `deny`/`ask` 立即生效——这意味着**一个恶意仓库可以立刻 deny 掉你的安全检查，或者 ask 到你放弃**。

### 9.2 Preview 风险与星数通胀

DeepSeek Harness 星数 293,462（2026-12-11），但它：
- README 明写 *"THERE WILL BE COMPATIBILITY-BREAKING CHANGES"*
- SAFETY.md 明写"未做安全审计"、"不得视为安全或可用于生产"
- 无 RBAC、无审计导出、无 SSO

**星数衡量的是"多少人在看"，不是"多少人在生产用"。** 本报告里 5 个开源产品的星数总和接近 95 万，但其中真正有企业能力的只有 Codex。

### 9.3 沙箱语义缺口

- **DeepSeek**：沙箱只管文件，**网络与进程可见性明确不在词汇表内**。
- **opencode / Pi**：完全无沙箱。
- **Claude Code**：沙箱默认关闭，且**只覆盖 shell 命令**——Read/Edit/Write/WebFetch、hooks、本地 MCP server、LSP 都在沙箱外运行。
- **Codex**：沙箱只约束 Codex 自己的 shell 工具，**MCP 工具不被约束**（官方给了用 `codex sandbox` 包住 MCP server 的例子）。

**四条加起来是一个必须知道的事实：几乎所有产品的"沙箱"都不覆盖 MCP。** 而 MCP 恰恰是外部代码进入的主要通道。

### 9.4 闭源锁定

WorkBuddy / QwenWork / Antigravity 的规则、hooks、技能格式**互不兼容，且都不可导出为标准格式**。

- Antigravity 的 `.agents/rules/*.md` 缺 `trigger` 会**静默丢弃**——迁移时你以为迁过去了，其实没有。
- QwenWork 的 `AGENTS.md` 只有用户级单份，**无项目级层级**——从 Codex/Antigravity 迁过来的人会以为项目规则生效了，其实全在用户级。
- WorkBuddy 的技能目录分用户级/项目级，但**无项目级指令文件**，规范只能写成技能。

**迁移成本不是"改配置"，是"发现哪些配置没生效"。**

### 9.5 记忆的隐私面

| 产品 | 落在哪 | 风险 |
|---|---|---|
| QwenWork | `~/.qwenworkcn/awareness/main`（明文文件） | 可整目录导出/导入 = 可被第三方格式污染 |
| Claude Code | `~/.claude/projects/<project>/memory/` | 项目级隔离，但多项目共享用户级 CLAUDE.md |
| WorkBuddy | 本地文件，**可从 ChatGPT/Claude 导入** | 导入即信任外部格式 |
| Codex | 默认关闭 | 风险最低 |

### 9.6 压缩与回滚的盲区

- **Codex 的 compaction item 是 opaque 的**（`encrypted_content`）：保留了模型的"潜在理解"，但**人不可读、不可审计**。
- **Claude Code 的 checkpoint 不追踪 Bash 命令的改动**：`rm` 掉的、脚本生成的、数据库里的，都不在快照里。
- **Claude Code 不恢复子代理的改动**：子代理改的文件，`/rewind` 之后可能还在。
- **Pi 的 `/tree` 只回退对话，不回退文件**：这个区别在文档里写得很清楚，但用户很容易误解。

**这四条合起来：没有一个产品的"回滚"是完整的。** 所以第 7 条门禁（可回滚）必须配 git，不能只靠 harness。

### 9.7 基准不可比

8 个产品里没有一个给出可与第三方横向比较的统一 benchmark 口径。Pi 作者自跑 Terminal-Bench 2.0 但博文只给图表不给分数；DeepSeek/Antigravity/Codex 的官方页只有定性描述。

**任何"某 agent 比某 agent 强 X%"的说法，在 2026-12 这个时点都缺乏可复现依据。**

---

## 10. 开放问题

这份报告回答不了、但 8 个产品的实现已经把问题提出来的四件事：

**1. 上下文压缩后的质量衰减，没有人度量。**

所有产品都在压缩（Claude Code `/compact`、Codex `/responses/compact`、Antigravity 结构化 checkpoint、Pi 固定摘要格式、opencode 保留 15k）。但没有一个公开"压缩前后同一任务的通过率变化"。

**这是当前 harness 工程最大的黑箱**：压缩是必需的，但没人知道它的代价。

**2. hooks 的复杂度上限在哪里？**

Claude Code 18 类事件、每类多 matcher、每个 matcher 一条 shell —— 这已经是一种编程语言。**当门禁本身需要测试和 review 时，谁来门禁门禁？**

目前没有产品回答这个问题。Codex 的 `requirements.toml`（管理员强制）是一种答案：**用更高优先级的策略压住低优先级的策略**。但这也只是把问题往上推了一层。

**3. 多 agent 的成本收益拐点在哪？**

WorkBuddy 的文档自己承认："专家团积分消耗通常为单个专家的数倍"。Antigravity 给了 10 层嵌套，但没说什么时候该用 10 层。

**目前所有产品的态度都是"给你能力，你自己判断"。** 这在早期是合理的，但迟早会有人问"什么时候不该开 subagent"。

**4. 闭源平台的规则文件，会不会收敛到同一个标准？**

开源侧已经收敛了：`AGENTS.md`（7/8）+ `SKILL.md`（8/8）。

闭源侧没有：Antigravity 用自己的 `trigger` frontmatter，QwenWork 用 `SOUL.md`/`USER.md`/`MEMORY.md` 四件套，WorkBuddy 用技能包。

**如果这三家不收敛，未来会出现"每个平台的规则都要写一遍"的局面——而这恰好是前序报告说的"规则写两遍"的恶化版：写 N 遍。**

---

## 附录 A：证据索引（可复核）

| 产品 | 主要一手来源 |
|---|---|
| Claude Code | `code.claude.com/docs/en/{overview,memory,context-window,sandboxing,permission-modes,settings,hooks,sub-agents,checkpointing,tools-reference,monitoring-usage,plugins/overview,claude-directory,third-party-integrations}`；`github.com/anthropics/claude-code`（LICENSE.md 全文为 All rights reserved）；官方博客 `claude.com/blog/a-harness-for-every-task-dynamic-workflows-in-claude-code`（2026-06-02）、`anthropic.com/engineering/effective-context-engineering-for-ai-agents`（2025-09-29） |
| Codex | `learn.chatgpt.com/docs/{codex/cli,agent-approvals-security,agent-configuration/agents-md,agent-configuration/subagents,hooks,plugins,permissions-modes,environments/modes,open-source,config-file/config-basic,config-file/config-advanced}`；官方博客 `openai.com/index/unrolling-the-codex-agent-loop/`（2026-01-23）、`openai.com/index/inside-the-codex-sandbox/`（2026-11-18）；`github.com/openai/codex`（Apache-2.0） |
| DeepSeek Harness | `deepseek-harness.github.io/deepseek-harness/en/reference/{,subsystems/{sandbox,approval,compaction,subagent,skills,permission-presets},cordis-primer}`；`github.com/deepseek-ai/deepseek-harness`（MIT，SAFETY.md）；`deepseek.com/en/harness/`；arXiv:2608.25512（Cordis 设计论文） |
| opencode | `opencode.ai/docs/{,config,permissions,policies,compaction,instructions,agents,skills,plugins,snapshots,server,tools,models,lsp}`；`anoma.ly/notes/opencode-2-0/`；`github.com/anomalyco/opencode`（MIT，原 sst/opencode 已重定向） |
| Pi | `pi.dev/`；`github.com/earendil-works/pi/blob/main/packages/coding-agent/docs/{cli,configuration,sessions,compaction,extensions,skills,mcp,security,containerization,how-pi-works,providers,llama-cpp}.md`；作者工程博客 `mariozechner.at/posts/2025-11-30-pi-coding-agent/`；MIT，v1.9.1 |
| Antigravity | `antigravity.google/docs/{overview,getting-started,models,sandbox,permissions,rules,subagents,artifacts,commands/compact,cli/headless,cli/gcli-migration,ide/extensions}`；官方博客 `antigravity.google/blog/introducing-google-antigravity-2/`（2026-05-19） |
| WorkBuddy | `workbuddy.ai/docs/zh/workbuddy/{Overview,Quickstart,Changelog,Results,pricing}`、`.../Function-Description/{Task-Bar,Skills,Connector,Automation,Model-Configuration,System-Settings,Assistant-Remote-Control}`；同站 `docs/zh/cli/{overview,hooks-guide,sub-agents}`（CodeBuddy 产品线） |
| QwenWork | `docs.qwenwork.cn/{product-introduction,llms.txt,features/{model-selection,extensions,skills,connectors},desktop/{memory,hooks,computer-use,remote-control},enterprise-ultimate/{security/security-center,models/model-policy-groups},web/{scheduled-tasks,collaboration},release-notes/desktop}`；`qwenwork.cn/`；`open.qwenwork.cn/` |

## 附录 B：术语对照（跨产品同义不同名）

| 概念 | Claude Code | Codex | DeepSeek | opencode | Pi | Antigravity | QwenWork |
|---|---|---|---|---|---|---|---|
| 项目指令文件 | `CLAUDE.md` | `AGENTS.md` | （无） | `AGENTS.md` / `CLAUDE.md` | `AGENTS.md` / `CLAUDE.md` | `AGENTS.md` / `GEMINI.md` | `AGENTS.md` |
| 工具前拦截 | `PreToolUse` | `PreToolUse` | Cordis waterfall | 插件事件 | 扩展事件 | JSON hooks | `PreToolUse` |
| 沙箱模式 | `sandbox.enabled` | `read-only`/`workspace-write`/`danger-full-access` | 同名三档 | （无） | （无） | 隐式（默认开） | 安全沙箱策略 |
| 审批策略 | 6 种 permission mode | `on-request`/`never`/`granular` | `ask`/`never` | allow/ask/deny | （无） | Deny/Ask/Allow | 允许/询问/禁止 |
| 回滚 | `/rewind` | git | 会话 fork | `/undo` `/redo` | `/tree` | `/rewind` | 可恢复删除 |
| 子代理 | subagent | subagent | subagent | subagent | （无） | subagent | 数字员工/托管智能体 |
| 技能 | `SKILL.md` | `SKILL.md` | `SKILL.md` | `SKILL.md` | `SKILL.md` | `SKILL.md` | `SKILL.md` |

**这张表本身就是结论：8 个产品在最表层（技能格式）完全一致，在次表层（指令文件）7/8 一致，在深层（沙箱语义、审批语义、回滚语义）几乎完全不兼容。**

**这意味着：换工具的成本不在"学新功能"，在"重写门禁"。**