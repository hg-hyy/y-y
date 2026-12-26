# TestStudio 形态评估：与主流 Agent 项目的结构性差距（2026-12-14）

> **快照说明**：本文为 TestStudio 仓库 2026-12-11 前后的调研摘录，只作历史参考、不随其后提交更新；最新源码级交叉验证见 [`2026-12-24-yy-vs-teststudio-agent-compare.md`](../../2026-12-24-yy-vs-teststudio-agent-compare.md) §20（2026-12-24，TS `11211f03`）。

> 对象：`C:\Users\Administrator\Desktop\TestStudio`，`master` / `f271b83c`
> 方法：全仓静态阅读 + 今日实测（全量单测、目录/注册点统计）+ 与既有 4 份对标文档交叉核对
> 既有材料：`agent-deep-audit-vs-claude-code-2026-12-11.md`（能力级对比）、`agent-vs-mainstream-2026-12-07.md`、`Agent-Harness横向交叉验证-8个主流Agent×五层质量闸门.md`、`ai-testing-agent-landscape-2026-12-12.md`
> **本文不复述功能清单**。前四份已经把"有什么/缺什么"写尽了；这份只回答一个问题：**它是什么形状，以及这个形状为什么不划算。**

---

## 0. 一句话结论

**这是一个"内核、产品、平台"三种形态同时长在一个进程里的项目：内核达到了开源 harness 的上游水位，产品只覆盖了一条业务链，平台只具备接口没有具备运营能力——它承担了三种形态的成本，却只拿到一种形态的收益。**

真正的差距不在能力，而在**形状**：主流项目用"薄内核 + 厚产品 + 开放生态"三分法摊薄复杂度，TestStudio 把三者编译进了同一个 27.5 万行的单体。

---

## 1. 先看形态：主流 Agent 项目的五种稳定解

2026 年能活下来的 Agent 项目，基本都收敛到下面五种之一，且**每种只优化一个指标**：

| 形态 | 代表 | 优化目标 | 交付物 | 生态位 |
|---|---|---|---|---|
| **A. 编码 Agent CLI** | Claude Code、Codex CLI、Aider、OpenHands | 单任务成功率 × 日活 | 一个命令 / 一个 IDE 扩展 | 抢占"开发者入口" |
| **B. Agent 框架 / SDK** | MAF、LangGraph、ADK、Vercel AI SDK、AG-UI | 被引用次数 | 库 + 文档 + 示例 | 做别人的地基 |
| **C. 垂直 Agent 产品** | Devin、各类 QA/客服/运维 Agent | 一条业务链的端到端交付率 | 一个业务界面 | 卖结果，不卖工具 |
| **D. Agent 平台 / 工作流** | Dify、Coze、n8n | 模板数 × 租户数 | 托管运行时 + 编排 UI | 卖产能 |
| **E. 桌面工作台** | Cursor、Windsurf、Claude Desktop | 留存时长 | 一个常驻客户端 | 抢占"桌面" |

分界线很清楚：**内核归内核（可替换）、产品归产品（用户只感知结果）、平台归平台（多租户 + 生态）**。三者可以共存于一家公司，但极少共存于一个可执行文件。

### 1.1 TestStudio 实际是什么形状

它不是五种里的任何一种，而是 **B 的内核 + C 的产品 + A/E 的宿主 + D 的接口**：

```
                    ┌─────────────────────────────────────────┐
   D 的接口（有壳无核）│ A2A / AG-UI / MCP / Web 宿主 / 配额       │
                    ├─────────────────────────────────────────┤
   A/E 的宿主（四套） │ WPF 桌面 │ TUI/CLI │ Windows 服务 │ Web  │
                    ├─────────────────────────────────────────┤
   C 的产品（一条链） │ 需求→方案→用例→执行→Bug→报告（QA 垂直）    │
                    ├─────────────────────────────────────────┤
   B 的内核（很厚）   │ 主循环 / 审批 / 压缩 / 记忆 / 子代理 / 评测 │
                    └─────────────────────────────────────────┘
                              全部编译进同一个进程
```

实测证据（今日）：

| 维度 | 数值 | 含义 |
|---|---|---|
| `src` 代码量 | 1,140 个 `.cs` / **275,582 行** | 相当于一个中型商业产品 |
| 其中 Agent 内核 | 69,305 行（232 文件） | 比多数开源 harness 更厚 |
| 宿主数量 | **4 套**（WPF / TUI+CLI / 服务 / Web） | 4 份入口、4 份交互、4 份测试面 |
| slnx 工程 | 20 个（含 2 个空目录 `ExplorerModule`/`TestMind`） | 名实不符 |
| 工具声明 | **202 处** `AIFunctionFactory.Create` | 常驻 22 / cap 28，靠关键词路由 |
| 内置技能 | 18 个（`Templates/DefaultSkills`） | 有库无市场 |
| 单测 | **4,501 / 0 failed / 10 skip / 160s**（今日实测） | 同规模个人项目里罕见 |
| 门禁 | **34 套**（`verify-all.sh`） | 已从"腐化"修到全绿 |
| 离线评测 | **26 条**（`eval/cases/core.json`） | 与 4,501 条单测严重不匹配 |

**这张表最值得注意的是最后两行**：4,501 条单测守的是"代码没坏"，26 条评测量的是"Agent 有没有变聪明"。前者是工程纪律，后者才是 Agent 产品的生命线——而它只有 26 条。

---

## 2. 六条结构性差距（按"形状"而非"功能"排）

### G1 分发与生态：最致命，也最少被提起

| 项 | TestStudio | 主流 |
|---|---|---|
| 安装 | 单文件 exe（既往测量约 400 MB，内含 Playwright 三引擎/字体/技能） | `npx` / 单二进制 / 安装器 |
| 更新 | **无自动更新、无代码签名**（全仓 0 处 `AutoUpdate`/`Squirrel`/`Velopack`/`signtool`） | 自更新 + 签名 + 灰度 |
| 扩展 | MCP + SKILL.md + 自研 hooks，但**技能无版本、无依赖声明、无注册表** | 插件市场 / MCP Registry / 版本兼容策略 |
| 反馈 | 无遥测回传（只有本地 OTel） | 崩溃上报 + 使用统计 + 用户反馈闭环 |

**这不是"还没做"，是"形态没选"**：单文件 exe 是"交付给一个内网团队"的形态，不是"分发"的形态。18 个内置技能是私有资产，不是生态——生态的门槛是"第三方能写、能发、能装、能升级"。

> 判据：**一个改进能不能触达第二个用户？** 目前不能。这是所有工程投入的收益率上限。

### G2 工具面：202 个工具，8 处注册，关键词路由

- 202 处声明（`src/Agent` 内），单请求常驻 22 / cap 28，TTL 6 轮；工具 schema 占每轮输入约 27%（仓库自测值）。
- 新增一个工具要改 **8 处**（`GetBuiltinTools` / `ToolRoutingCatalog` / `ReadOnlyCallCache` / `ToolConcurrencyGate` / `ChatModeCatalog` / 提示词 / `Toolconfig.json` / 条件组），漏一处就是"面板勾了、系统说已挂载、但调不到"。
- 路由靠关键词 + 意图组，长尾意图落到 `RequestTools` 二次加载；TUI 实机已经出现过"131 个工具挂上去，模型挑不中，转调名字最像的那个，连拒 7 次"。

主流已转向**渐进披露**（ToolSearch / 按需加载 / 工具即文档）。差距不在"工具多"，在"工具的存在方式还是静态清单"。

### G3 执行边界：Windows 有收容无隔离，Linux 全裸

- 三套沙箱实现（JobObject / RestrictedToken / AppContainer）**全是 Win32**；`AgentHost` 是 `net10.0` 跨平台交付物 ⇒ 在 Linux 上连进程收容都没有，只剩审批。
- `SandboxPolicy.cs` 自述"只做进程树收容 + 资源上限，不做文件系统隔离"；实际生效的只有写路径预检。
- **无后台 shell 三件套**（今日 grep：`BashOutput`/`KillShell`/`run_in_background` 0 命中）。长任务（压测、构建、稳定性跑）必须占住一轮对话。
- 无容器镜像、无 Dockerfile ⇒ 无法以"runner"形态部署到 CI/K8s。

### G4 评测：26 条用例撑不起一个 Agent 产品

- `eval/cases/core.json` 26 条；有 judge 指纹、回放题机制（`ReplayCaseStore`）、`/replay` 命令——**机制齐全，语料贫瘠**。
- 4,501 条单测 vs 26 条评测，比例 173:1。这个比例说明团队更擅长"验证实现符合预期"，而不是"验证行为符合价值"。
- 主流做法：内部 eval 集从真实失败中长出来（每次线上/实机失败 → 一条回放题），公开分数（SWE-bench/Terminal-bench 类）用于外部信任。

> 判据：**改一个提示词/换一个模型，你有没有 5 分钟内回答"变好了还是变坏了"的能力？** 26 条给不了统计置信度。

### G5 内核耦合：MAF preview 绑死 + 单文件 2,487 行

- `Microsoft.Agents.AI.*` 1.28.0，其中 `Tools.Shell` / `A2A` 仍是 `-preview.261106.1`；`A2A.*` 是 `1.0.0-preview4`。
- `AgentService.cs` 2,487 行（主循环 + 审批 + trace + 结局判定 + 工具名显示 + 退出码）；`AgentFactory.cs` 2,876 行；`AgentWebHost.cs` **3,954 行在"内核"工程里**并引用 `Microsoft.AspNetCore.App`。
- `kernel-decoupling-design-2026-12-08.md` 自评"L2 才可换"，未做。

主流 SDK 形态的第一条纪律是"内核薄、宿主外置、可替换"。这里反过来了：宿主长在内核里，内核长在框架上。

### G6 多用户：有身份，无租户

- 有 `sessionUsers`、每人每日请求/token 配额、告警引擎、A2A 鉴权拦截器——**单机多用户**已经做得很细。
- 但没有 RBAC、没有租户隔离、没有审计导出、没有组织/项目层级；Web 宿主是单进程 SQLite。
- 这决定了它**只能是"内网一台机器上的团队工具"**，不可能是 D 形态的平台。

### G7（附带）形态不干净的信号

`src/Agent/Plugins/AgentPlugin.cs` 里还躺着 `WeatherProvider` 示例，`src/Agent/Skills/WeatherAnalysisSkill.cs` 也是样例。这类残留不影响运行，但说明**内核边界没有被人为守护过**——真正的 SDK 不会让 demo 活在生产工程里。

---

## 3. 它真正领先的地方（这些不能为了"对齐主流"而丢）

| # | 护城河 | 为什么别人短期做不出来 |
|---|---|---|
| 1 | **垂直链路闭环** | 用例 JSON 按 Excel 表头**动态列对齐**、执行证据（截图/步骤/退出码）、套件报告、缺陷草稿——这是 QA 业务知识，不是通用 Agent 能力 |
| 2 | **成本/预算/审批账本** | 请求-决定-耗时-nonce 全留痕 + Token/价格/缓存计量 + 预算硬闸。Claude Code 只有 `/cost`，企业环境这是刚需 |
| 3 | **失败恢复中间件群** | `ToolCallPairGuard`/`TruncatedToolCallGuard`/`ToolCallRecovery`/`ToolRetryPolicy`/`ToolFailureBreaker`/`DeadLetterStore`/`ModelRetry`/`ModelRecovery`/`StuckDetector` 十余个，每个都有单测。自研 Agent 最容易死在这，这里几乎全覆盖 |
| 4 | **多协议 + 国产模型适配** | 四协议（OpenAI/Responses/Gemini/Anthropic）按 `AiModel.Protocol` 分派；中文 SOP/纪律策略。Claude Code 不会做 |
| 5 | **上下文工程的前缀缓存意识** | Provider 链按"变化频率"排序 + `PromptCacheMeter`/`CacheChurnDetector`；工具路由 monotonic 挂载保前缀。比多数开源 harness 更懂 |
| 6 | **可审计的子代理** | `DelegationLedger` + `WorkspaceProbe`（派发前后 git 快照抓只读子代理偷写）+ `ReviewProtocol`（零上下文评审、连续两轮 clean、5 轮上限） |

**判断：这六条里，1/2/6 是"别人抄不走"的；3/5 是"别人抄得走但要花半年"；4 是"窗口期优势"。**

---

## 4. 建议：三条路线，明确推荐一条

### 路线 A（推荐）：收敛为"垂直 QA Agent 产品"，内核降级为实现细节

**主张**：这个项目的价值在"需求→报告"这条链，不在"我是一个 Agent 平台"。把形态收成 C，把内核当实现细节藏起来。

- 对外只讲一件事：**给测试团队用，能把一条需求跑到可审计的报告**。
- 四宿主重新定位：WPF = 主产品；TUI/CLI = **同一产品的远程/批处理入口**（不是独立产品）；Web = 团队查看与审批；服务 = 无人值守执行。
- 冻结与 QA 无关的形态扩张（电气设计、思维导图、Git、Im 这些模块**先别删**，但要明确"它们是相邻业务，不是 Agent 能力展示"）。
- 分发按产品做：安装器 + 自动更新 + 签名 + 首启引导 + 崩溃上报。

**收益**：所有工程投入第一次有了"触达第二个用户"的可能；复杂度停止增长。
**代价**：放弃"通用 Agent 平台"的想象空间。

### 路线 B：内核独立成 SDK/开源，产品做第一个消费者

**主张**：这套 harness 的质量确实到了可以独立存在的水平（4,501 测试 / 34 门禁 / 十余个恢复中间件 / 前缀缓存感知）。把它抽出来，和 MAF/LangGraph 正面比。

**前置条件（缺一不可）**：
1. `AgentWebHost.cs`（3,954 行）移出内核工程；
2. `IAgentKernel` 落地，MAF 变成默认实现之一；
3. 工具注册收敛成单一真源（源生成器/清单生成 8 处）；
4. 3 个可运行示例 + 版本 + changelog + 兼容策略。

**收益**：形态 B 的天花板最高（做别人的地基）。
**代价**：6 个月量级，且要面对"为什么不用 MAF"的正面竞争。**在没有第二个用户之前，这条路是自嗨。**

### 路线 C：维持现状，只补"可交付性"

**主张**：不动形态，只把"能装、能升、能报错、能上手"补上。

**收益**：改动最小，2 周可见。
**代价**：形态问题不解决，复杂度继续涨，一年后同样的评估会再写一遍。

### 推荐组合

> **A 为主线（产品形态收敛 + 分发补齐），B 的内核解耦作为技术债按季度偿还（先做前置条件 1/2/3，不承诺开源），不做 C 的"包装优先"。**

理由：A 的投入产出比最高且不可逆（一旦有第二个用户，反馈循环就建立起来了）；B 的前置条件 1/2/3 恰好也是 A 需要的（拆 `AgentService`、宿主外置、工具单一真源），两条路在前 3 步是同一件事——**所以先做这 3 步，不用现在决定要不要开源。**

---

## 5. 分阶段动作（含可验收判据）

### 阶段 1：形态止血（2 周）

| 动作 | 验收判据 |
|---|---|
| ~~删样例残留（`AgentPlugin.cs` 的 WeatherProvider、`WeatherAnalysisSkill.cs`）~~ ✅ 2026-12-15 已删（连同 `AgentRunLoop.cs` 的注释示例；`grep -r "Weather" src/Agent` 仅剩 `PermissionClassifierEval.cs` 的 `mismatch-weather` 正常用例） | 全仓无 `WeatherProvider`/`CurrentTimeProvider`/`WeatherAnalysisSkill`/`AgentPlugin` 引用 |
| `AgentService` 拆三块：流式消费 / 审批决策 / 结局判定 | 单文件 ≤ 1,200 行，三块各有独立测试类 |
| `AgentWebHost` 移出 `Agent` 工程（新 `AgentHosting` 项目） | `Agent.csproj` 不再引用 `Microsoft.AspNetCore.App` |
| 工具注册单一真源 | 新增一个工具只改 1 个文件（脚本断言） |
| 发布链路：签名 + 自动更新 + 崩溃上报 | 装一次旧版，能自动升到新版且签名校验通过 |

### 阶段 2：执行边界（1 个月）

| 动作 | 验收判据 |
|---|---|
| Windows：`RestrictedTokenSandbox`/`AppContainerSandbox` 接进 `ExecuteProcessAsync` 主路径（Tier 选择） | 越权写测试 5 条全拒（`..\..\Windows`/绝对路径/符号链接/UNC/环境变量展开） |
| Linux：要么接 bubblewrap，要么在启动日志 + README 明写"不支持沙箱" | 非 Windows 启动时有一行可见声明 |
| 后台 shell 三件套并入 `BackgroundJobService`（不新开一套） | 一个 10 分钟任务可脱离单轮，可查输出、可 kill |
| 容器化 runner（Dockerfile + 无状态 CLI 入口） | `docker run` 能跑通一条 CLI 任务 |

### 阶段 3：评测与生态（1 个季度）

| 动作 | 验收判据 |
|---|---|
| eval 从 26 → 200 条，**每条必须来自一次真实失败**（实机/回放） | 新增用例的 commit message 里有失败现场 |
| 技能包版本化 + 依赖声明 + 安装/升级命令 | `skills install <name>@<ver>` 可用；升级不覆盖用户改动 |
| 换模型/改提示词有 A/B 基线 | `/eval compare` 输出通过率与成本差 |

### 阶段 4：平台化（按需，有第二个团队再启动）

RBAC / 租户 / 审计导出 / 配额分级。**没有第二个用户之前不做。**

---

## 6. 明确不要做的事

| 不做 | 理由 |
|---|---|
| 砍掉工具分类目录、改任意路径读写 | 这是本仓安全模型的一部分（Windows 上无沙箱，审批是唯一防线） |
| 追公开 benchmark（SWE-bench 等） | 垂直 QA 场景与编码基准不同分布，刷分不产生用户价值 |
| 做通用编码 Agent | 正面撞 Claude Code/Codex，且丢掉唯一护城河 |
| 重写 WPF / 上 Web 前端全家桶 | 形态问题不在 UI 技术栈 |
| 引向量库全家桶 / FTS5 记忆检索 | 当前条目量级不需要，维护面 > 收益（12-13 已论证） |
| 为了"对齐 Claude Code"拆审批体系 | 审批账本是护城河 2，不是负债 |

---

## 7. 一页纸决策表

| 问题 | 答案 |
|---|---|
| 它现在是什么？ | 一个形态混合体：B 的内核 + C 的产品 + A/E 的宿主 + D 的接口 |
| 最大差距是什么？ | 不是能力，是**分发**（G1）与**评测语料**（G4）——两者都指向"没有第二个用户" |
| 最该保的是什么？ | 垂直链路闭环、审批/成本账本、失败恢复中间件、可审计子代理 |
| 最该改的是什么？ | 内核与宿主分离（`AgentWebHost` 外置）、工具注册单一真源、`AgentService` 拆分 |
| 该选哪条路？ | A（垂直产品收敛）为主线；B 的前 3 步作为技术债按季度还；不做 C |
| 6 个月后怎么判断成功？ | 有第二个团队在用；eval ≥ 200 条且能 5 分钟回答"变好没"；新增工具只改 1 个文件；装机能自动升级 |

---

## 附：本次实测命令与数据

```powershell
# 全量单测（今日 4,501 / 0 failed / 10 skip / 159.7s）
& "Tests\StudioTest\bin\Debug\net10.0-windows10.0.19041.0\Test.exe" -parallel none

# 规模
Get-ChildItem src -Recurse -Filter *.cs | ? { $_.FullName -notmatch '\\(obj|bin)\\' }   # 1,140 文件 / 275,582 行

# 工具声明
rg -c "AIFunctionFactory.Create" src/Agent --include=*.cs   # 202

# 门禁清单
grep -c "verify-" src/ChatModule/tools/verify-all.sh        # 34 套

# 形态缺口
rg "AutoUpdate|Squirrel|Velopack|signtool" src   # 0
rg "BashOutput|KillShell|run_in_background" src  # 0
ls Dockerfile* docker-compose*                   # 不存在
rg "Tenant|RBAC" src                             # 仅 WeCom 角色匹配，非租户
```
