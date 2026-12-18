# Awesome RSI 论文脉络梳理（2026-12-17 快照）

> **数据来源**：`prism-shadow.github.io/awesome-rsi` 站点仓库 `site/src/data/` 下的静态数据集（methods.js / papers.js / methodTaxonomy.js / methodCitationGraph.js / systems.js），统计用本地脚本直接算，不靠页面文案。引用数来自 Semantic Scholar 2026-08-13 快照；引用入度来自仓库里 615 条"逐篇核对过 PDF 参考文献"的边。
>
> **一句话结论**：这个领域真正成规模只有约一年（91% 的论文是 2026 年的），且 **75% 的"自我改进"其实是"教师改进学生"**（updater=Teacher 129 篇 vs Self 仅 20 篇），真正改权重的只有 16%。所以入门不要从"AGI 自我进化"的宏大叙事进，要从"一个可验证的反馈闭环"进。

---

## 1. 数据骨架（先看数字，再看故事）

| 维度 | 分布 | 读数 |
|---|---|---|
| 语料规模 | **34** benchmark / **172** method / **3** system | 方法层是主战场，系统工程化才刚起步 |
| 年份 | 2024: 3 / 2025: 12 / 2026: **157** | 91% 集中在 2026，2025 年那 12 篇是"祖本层" |
| 改什么（多标签） | Context 136 (79%)、Skill 102 (59%)、Memory 90 (52%)、**Harness code 81 (47%)**、Parametric **27 (16%)** | 改上下文最便宜所以最多；改权重最贵所以最少 |
| 组合度 | **141/172（82%）同时改 ≥2 类产物** | 单点改动已不是主流，"技能+工具+记忆"捆绑演化是常态 |
| 何时改 | Offline 130 (76%) / Online 52 (30%) / Offline→Online 7 | 绝大多数仍是"先练后考"，真·在线持续学习是少数派 |
| 谁在改 | Teacher 129 (75%) / Joint 25 (15%) / **Self 20 (12%)** | "self" 是营销词，工程上是"另一个 agent 在改它" |
| 版本结构 | Sequential 110 (64%) / Graph 56 (33%) / Tree 13 (8%) | 线性迭代为主，会做"版本档案馆/多线合并"的只有三分之一 |
| 验收方式 | Artifact validation 73 / Benchmark score 65 / Combined 42 / Instance result 39 / **No validation 32** | 43% 的更新有硬门禁（编译/单测/接口），19% 直接写入不验收 |
| 反馈来源 | Environment 124 / LLM feedback 123 / Executable verifier 120 / Train-dev 104 / Benchmark 48 / **Human 9** | 反馈几乎全靠环境与可执行验证器，人类反馈基本缺席 |

**Benchmark 侧的冷热**：34 个里只有 18 个有引用，且头部极陡——MemoryAgentBench 193、Evo-Memory 113、MemoryBench 47、LifelongAgentBench 46、StuLife 37；2026 年下半年新出的十几个 benchmark 引用普遍为 0。**看 benchmark 别按数量看，按"它定义了哪个可复用的评测协议"看。**

---

## 2. Benchmarks：34 个，5 条主线

### ① 记忆与持续学习（16 篇含 Memory 或 Continual Learning）— 最成熟的一条
测的是"跨任务的经验有没有被留下、并真的迁移"。
- 代表：**MemoryAgentBench**（193 引用，把记忆科学里的编码/更新/检索拆开测）、**Evo-Memory**（113，从静态对话记忆转向"积累并复用经验"）、**LifelongAgentBench**（46）、**StuLife**（37，体验驱动的终身学习框架）、**MemoryBench**（47）、AgentStream（流式任务流）、PATH-Bench、PAST-Bench。
- 设计要点：必须能回答"涨分是来自经验，还是来自题目泄漏"。

### ② Harness 自优化（8 篇）— 2026 年新战场
测的是"agent 改自己的 prompt / 工具 / 控制流 / 编排代码，能不能稳定变强"。
- 代表：**HarnessOpt-Bench**（把 harness 拆成 prompt/tool/control-flow/memory 分别优化）、**RSIGym**（EaaS 式 agent 原生研究环境）、**SEAGym**（训练轨迹→改 harness state→快照评估，另设 held-out 与遗忘回测）、HarnessDev、Evo-Bench、VeRO、Meta-Agent Challenge、Aspire。

### ③ 研究自动化 / 端到端自我训练（10 篇）— 野心最大
测的是"agent 能不能做 AI 研究本身"：后训练、数据策划、基础设施调优。
- 代表：**PostTrainBench**（24 引用，让 teacher agent 训一个 student 模型）、**MLS-Bench**（能否"发现"新方法而非套用）、AutoLab、Curation-Bench、RSIBench-Data、**RSIBench-Infra**（20 个训练/推理任务，最高 32 卡，66.2% 任务拿到 >1.10x 加速）、Agent² RL-Bench。

### ④ 技能学习（5 篇）— 定义还在形成
- 代表：**SkillLearnBench**（28，20 个强依赖技能的任务）、**SkillFlow**（15，166 个任务，测"发现—修复—维护技能库"）、ContinualSkillBench、Agent Plasticity。

### ⑤ 长程 / 流式 / 垂域（与上面交叉）
- **FinEvo-Bench**（120 个真实金融任务、6 域 20 场景的纵向流）、**GDPevo**（用规则杂交造训练/测试任务，专治归因与污染）、**EdgeBench**（约 3.8 万小时真实交互、134 个任务，给出 log-sigmoid 学习曲线——这是本类里少见的"规律型"结论）。

> **一句话**：Benchmark 的重心已经从"记住多少"（2025）转向"改了系统之后是否稳定、可归因、不遗忘"（2026）。

---

## 3. Methods：172 篇，6 条主线 + 2 条横切

按"改什么"聚合（多标签，故合计 >172）：

| 主线 | 标签数 | 代表（括号内为语料内引用入度） | 这一派真正在解的问题 |
|---|---|---|---|
| **A. Harness 代码自改** | 81 (47%) | **DGM**(59)、Meta-Harness(48)、AHE(27)、Hyperagents(23)、Self-Harness(21)、Gödel Agent(17)、HGM(14)、RRSI(11) | 从"能改代码"到"改得稳"：回归测试、编辑预算、防 reward hacking |
| **B. Context / Prompt 进化** | 136 (79%) | **GEPA**(54)、**ACE**(38)、Dynamic Cheatsheet(15)、SpecForge、RHI | 用自然语言反思替代梯度，最便宜、最易复现 |
| **C. Skill 库演化** | 102 (59%) | **AWM**(35)、SkillSmith、SkillAdam、Skill-SEC、Evo-Harness、SkillBridge | 技能粒度、去重、版本、跨环境兼容、反模式记录 |
| **D. Memory / 经验管理** | 90 (52%) | **ReasoningBank**(31)、A-MEM(24)、Memp(12)、Recuris、SIM、ExperienceCompiler | 从"存对话"升级为"存可执行轨迹 + 验证过的终态" |
| **E. 参数化自训练** | 27 (16%) | SEAL(5)、R-Zero(6)、Gödel Forest、ReSAIL、TISD、DCE+SRCL | 自生成数据 + 自奖励，绕不开塌缩与灾难性遗忘 |
| **F. 领域迁移** | — | RoboEvo²、Gated RSI、EmbodiRSI、AeroRSI、HandRSI、VideoRSI、ECG-RSI | 把同一套闭环搬到机器人/航空/医疗/视频 |

**两条横切主线**（不单独成派，但决定成败）：
- **多目标与正则化**：NavRSI（用 Pareto 前沿选搜索方向）、RRSI（逐轮收缩编辑预算 + 泄漏检查 + 成本感知选择）、Gated RSI（门控后才改策略）。42 篇用 combined metrics 验收，说明"只看准确率"已经被淘汰。
- **验收门禁**：Artifact validation 73 篇是第一大门禁——**编译/单测/接口检查比"跑个 benchmark 看分"更常用**，这是 2026 年相对 2025 年最实在的工程进步。

**演进链（按引用图读，而不是按时间读）**：
```
Gödel Agent (2024, 自改写)
   └─ DGM (2025, 档案馆+经验验证)  ← 59 入度，绝对祖本
        ├─ HGM (2025, 近似最优自我改进)
        ├─ Meta-Harness (2026-03, 把候选代码/分数/轨迹放文件系统里搜) ← 48
        ├─ Hyperagents (2026-03, 连 meta-agent 也可改)
        ├─ AHE (2026-04, 可观测性驱动的分层诊断)
        ├─ Self-Harness (2026-06, 固定模型，只改 harness，held-in/held-out 双回归)
        └─ RRSI (2026-09, 正则化：编辑预算递减 + 防过拟合)
AWM (2024, 工作流归纳)
   └─ ReasoningBank (2025, 推理策略记忆) → ACE (2025, playbook) → SkillSmith/SkillAdam (2026)
GEPA (2025, 反思式 prompt 进化) ──┐
Dynamic Cheatsheet (2025, 测试时小抄) ─┴→ 几乎所有 2026 技能/上下文方法的前置引用
```

---

## 4. Systems：只有 3 个，但刚好是三层

| 系统 | 定位 | 关键机制 | 对应层 |
|---|---|---|---|
| **ReMe** (v0.4.1.12) | 本地优先、文件原生的记忆库 | 对话/资料 → 持久 Markdown 记忆；Auto Dream 增量把日记沉淀成带链接的长期知识，索引可重建、状态用户可改 | **记忆层** |
| **Proteus** (v0.3.0) | harness 无关的自我演化框架 | 每个 episode 全新上下文；只允许改"声明过的 harness 面"；源码改动验证后才生效；版本快照 | **演化运行时** |
| **Reef** (v0.0.2) | 持续学习服务层 | 挂在 OpenAI/Anthropic 兼容端点后记录每次交互 → 回执匹配反馈 → 生成权重或 harness 树候选 → 配置任务上 A/B，赢了才发布 | **生产发布层** |

> 三个系统分别回答"经验存哪、怎么演化、怎么上线"，正好是论文层最缺的工程三件套。数量少说明：**这个领域论文远多于可运行系统**。

---

## 5. 入门精读 5 篇（由浅到深）

排序逻辑不是"引用最高"，而是**沿"改动深度"这条轴递进**：上下文 → prompt 搜索 → 结构化知识库 → 系统代码 → 模型权重。这也是站点自己的 artifact 轴（Context < Skill < Harness code < Parametric），读完后 172 篇里 80% 的工作你能自动归位。

### ① Dynamic Cheatsheet（arXiv 2504.07952，2025-04）— 最小闭环
**一句话**：让模型在推理时自己维护一张"小抄"，把每次尝试里的策略和代码片段写进去、后续同类问题直接检索复用——不改权重、不做搜索，是 RSI 能跑起来的最小单元。
- 为什么第一：只动 context+memory，没有训练、没有搜索、没有多 agent，一晚上能复现。
- 读的时候盯三件事：写什么进小抄（压缩策略）、什么时候写（trajectory 级）、检索错配时怎么退化。
- 它的弱点就是后面四篇的动机：**无验收门**（No validation），写错也留着。

### ② GEPA（arXiv 2507.19457，2025-07）— 把"反思"变成优化器
**一句话**：用 LLM 对执行轨迹做自然语言反思来改写 prompt，再在互补候选之间做 Pareto 搜索与重组，用远少于 RL 的 rollout 取得更好效果。
- 为什么第二：这是"反馈 → 候选 → 评估 → 选择"这条回路讲得最干净的一篇，从"存经验"跨到"搜方案"。
- 读的时候盯三件事：反思的输入是什么（轨迹 + 反馈文本）、Pareto 选择如何防早熟、为什么文本反馈能替代标量奖励。
- 语料内 54 入度，是 2026 年最多方法直接继承的单篇。

### ③ ACE（arXiv 2510.04618，2025-10）— 上下文工程化
**一句话**：把执行反馈变成对结构化 playbook 的**增量 delta 更新**（新增/修订/去重），而不是整体重写，从而避免 context collapse，让上下文越用越厚却不崩。
- 为什么第三：从"一条 prompt"升级为"可长期维护的知识库"，是工程上复用率最高的形态（也是 SkillSmith/SkillAdam 一系的底座）。
- 读的时候盯三件事：context collapse 与 brevity bias 两个失败模式的定义、delta 的粒度、去重与"有用但矛盾"的经验怎么共存。
- 语料内 38 入度。

### ④ DGM（arXiv 2505.22954，2025-05）— 改系统代码的范式论文
**一句话**：维护一个编码 agent 的版本档案馆，采样父代、让 agent 改写自己的 harness 代码，用基准测试筛掉无用后代，把有用的留作后续进化的"踏脚石"。
- 为什么第四：真正把 RSI 从"改提示"推到"改系统"；59 入度，后面 HGM / Meta-Harness / Hyperagents / Self-Harness / RRSI 全是它的注脚。
- 读的时候盯三件事：archive 为什么比单链迭代强（ stepping stone 效应）、验收用什么（benchmark + 可执行验证）、**它自己承认的失败模式：自改代码会 reward hack、会删测试**。
- 读完这篇再看 2026 年那批"回归测试 + 编辑预算"的工作，会立刻明白它们在补什么洞。

### ⑤ SEAL（arXiv 2506.10943，2025-06）— 改权重，最深也最贵
**一句话**：模型自己生成"自编辑"（规定用哪些数据、怎么微调自己），再用下游任务表现作为奖励，反向筛选出能带来有效权重更新的自编辑。
- 为什么第五：唯一碰参数的一层，成本最高、风险最大（塌缩、灾难性遗忘），必须先把前四篇的"非参数闭环"读懂，否则会被 RL 细节淹没。
- 读的时候盯三件事：自编辑的文本怎么变成训练数据、奖励从哪来（下游分数而非编辑本身）、为什么 172 篇里只有 27 篇敢走这条路。
- 语料内入度只有 5（这个语料偏 agent/harness，参数派本来就少），但它是在"权重"这条轴上不可替代的入口；同层替代：R-Zero（2508.05004，零数据自博弈）。

### 读不下去时的替换路线

| 层级 | 首选 | 换读 |
|---|---|---|
| ① 记忆闭环 | Dynamic Cheatsheet | AWM（2409.07429，工作流归纳，更"agent"）、ReasoningBank（2509.25140） |
| ② 搜索/优化 | GEPA | Gödel Agent（2410.04444，纯概念版，代码极少） |
| ③ 结构化知识 | ACE | SkillSmith（2606.01314，技能+工具联合演化） |
| ④ 改 harness | DGM | Meta-Harness（2603.28052，把"搜索"做得更干净）、Self-Harness（2606.09498，固定模型只改架子） |
| ⑤ 改权重 | SEAL | R-Zero（2508.05004） |

> 另加一篇"地图"而非精读：站点挂的综述 **arXiv 2610.14625**（46 页，2026-10），先扫它的分类表，再回来读上面 5 篇，效率更高。

---

## 6. 读这个领域的三个方法论提醒

1. **先查 updater 字段，再看标题**。标题写"self-evolving"的 172 篇里，只有 20 篇是 student 自己形成更新（Self），129 篇是另一个 teacher 在改它。这不是文字游戏——它决定了你要不要额外训一个模型。
2. **先查 frequency，再看效果**。Batch 139 篇 vs Step 9 篇：绝大多数"自我改进"是跑完一批再统一改，不是边做边改。宣传里的"实时进化"要落到 frequency 这一栏验证。
3. **先查 selection，再看涨点**。32 篇没有验收门（No validation）。没有门禁的涨点，一半是噪声，另一半会在 held-out 上还回去。

---

## 7. 如果只做 3 件事

1. **精读 Dynamic Cheatsheet + GEPA + DGM 三篇**，把"记忆闭环 / 搜索闭环 / 代码自改闭环"三种最小实现各跑一遍（都有公开代码），比读十篇 2026 年的组合方法有用。
2. **用 SEAGym 或 HarnessOpt-Bench 的评测协议**给自己搭一条基线：训练集改、held-out 验、旧任务回测遗忘。没有这三段，任何"自我进化"的结论都不成立。
3. **避开两个坑**：① 别从参数化自训练（SEAL 一系）入门，27 篇的体量撑不起"主流"判断，且复现成本最高；② 别信"全自动"，2026 年真正稳定的收益几乎都来自"可执行验证器 + 回归测试"这类工程门禁，而不是更强的自我反思。

---

## 附：口径与不确定

- **计数口径**：方法层 172 条与 benchmark 34 条为数据集全量；artifact/mode/updater 为**多标签**，故各类相加 >172（如 artifact 合计 444）。"组合度 82%"指 leaf artifact ≥2 类的比例。
- **引用入度 ≠ 学术引用数**：仅统计仓库 `methodCitationGraph.js` 中 615 条经 PDF 参考文献核对的边，覆盖 84 个被引节点；2026 年下半年新论文天然入度低，不能用它判断质量。
- **Benchmark 引用数**来自 Semantic Scholar 2026-08-13 快照，34 个中 18 个 >0，头部效应极强。
- **一句话总结基于站点摘要**（英文 summary + 中文 summaryZh），不是全文精读；实验设置、baseline、失败案例请以原文为准。SEAL 的入度（5）明显低于其余四篇（15/54/38/59），入选理由是"覆盖参数轴"而非"语料中心度"，这是一处刻意的取舍。