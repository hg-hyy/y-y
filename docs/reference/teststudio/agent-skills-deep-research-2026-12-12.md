# addyosmani/agent-skills 深度调研（v0.6.19，2026-12-12）

> **快照说明**：本文为 TestStudio 仓库 2026-12-11 前后的调研摘录，只作历史参考、不随其后提交更新；最新源码级交叉验证见 [`2026-12-24-yy-vs-teststudio-agent-compare.md`](../../2026-12-24-yy-vs-teststudio-agent-compare.md) §20（2026-12-24，TS `11211f03`）。

> 仓库：`C:\Users\hg-hy\Desktop\github\agent-skills`（origin `https://github.com/addyosmani/agent-skills.git`）
> 拉取：`301b02b` → `57d90c8`，fast-forward，**150 个非合并提交**，新增 tag 0.6.16–0.6.19
> 调研口径：读源码/文档/评测脚本，不跑行为评测（需要 Claude 账号与 token）；所有数字标注来源
> 结论定位：**这是目前公开的 skill pack 里，唯一把"skill 本身会不会被触发、触发后有没有改变行为"做成 CI 级度量的仓库。**

---

## 0. 一页结论

1. **它卖的不是 26 个 prompt，是一套"把工程判断写成可执行流程"的格式。** 每个 skill = 步骤 + 反合理化表 + 红旗 + 可验证的退出条件；正文不是知识，是行为约束。
2. **最值得抄的是评测层，不是内容层。** 结构检查（Tier 1）→ 路由检查（Tier 2，TF-IDF + rank-1 + 描述碰撞）→ 行为检查（Tier 3，真实执行 trace + 期望逐条判分）。三层成本分别为 0、0、token，前两层进 CI。
3. **它用数据推翻了一个流行直觉：skill 写得好不好，主要不在正文，在 description。** 同一段流程，只改描述里的触发措辞，review 触发率 7/27→21/27，TDD 6/24→19/24，simplify 0/9→8/9，perf 0/12→12/12。
4. **"反合理化"是它最锋利的单一设计。** 预先写出 agent 会用的借口（"这个太简单不用 spec"）并逐条反驳，比正面讲道理有效——因为模型跳过步骤时，几乎总是在复述这些借口。
5. **它也有明显软肋**：Tier 3 不在 CI（漂移抓不到）、Tier 2 是词法近似（可被措辞堆叠影响）、命令/hook 只在 3 个宿主真正落地、描述为适配特定版本路由器而膨胀，与它自己"不要写模型特定 workaround"的原则形成张力。

---

## 1. 它是什么，这次拉取多了什么

### 1.1 定位

面向 AI 编码 agent 的"资深工程师工作流"包：把 Define→Plan→Build→Verify→Review→Ship 六个阶段写成 26 个 skill，配 10 个 slash command、5 个评审 persona、8 份根级参考清单，以及一套三层的 skill 评测框架。MIT 授权。

它不是 runtime，是 Markdown 资产：宿主决定怎么加载，仓库只保证"格式、路由、行为"三件事可测。

### 1.2 规模（实测）

| 项 | 值 |
|---|---|
| skill | 26 个（25 个生命周期 + 1 个 `using-agent-skills` 元技能） |
| `SKILL.md` 总行数 | 7,569 行；最长 403（`code-review-and-quality`），最短 133（`accessibility-engineering`） |
| skill 目录文件 | 55（20 份共享清单副本、3 个 scripts 目录） |
| 命令适配器 | 3 套 × 10 个（Claude `.claude/commands`、Gemini `.gemini/commands`、Antigravity `commands/`） |
| persona | 5 个（code-reviewer / test-engineer / security-auditor / web-performance-auditor / accessibility-auditor） |
| 根级参考 | 8 份（7 份 checklist + `agent-first-clis.md`） |
| 评测 | 26 个 case 文件 + 15 个 plugin eval 目录 |
| CI | 6 个 job，Ubuntu/macOS/Windows 三平台，Node 24 |

### 1.3 本次拉取的实质增量（0.6.15 → 0.6.19）

150 个提交里，真正改变能力边界的是五件：

| 增量 | 内容 | 为什么重要 |
|---|---|---|
| **新 skill + persona** | `accessibility-engineering`（WCAG 2.2 AA 审计与修复）+ `accessibility-auditor` + `/a11y` 三端命令 | 从"建 UI 时注意无障碍"升级为"对已存在界面做可执行审计"；补上了 Review 阶段最后一个专业维度 |
| **共享参考生成器** | `scripts/sync-shared-references.js`：根 `references/` 为唯一源，按 skill 的链接生成 `references/shared/` 字节副本，CI `--check` | 解决"单 skill 安装只带走自己目录"与"多 skill 共用清单"的结构冲突 |
| **行为评测可复现** | `behavioral-record.js` + `--record` / `--regrade`：存 trace + skill 文本 + 模型/CLI 版本 + SHA-256，可换 rubric 重判 | 把"生成一次、判一次"变成"证据留档、评分可重做"；承认 digest 只防误改不防伪造 |
| **SSRF 防护** | sdd-cache hook 只对 `https://` + 具名公网主机发 HEAD，不跟随重定向，IP/localhost/内网名一律不探测 | 自动发出的网络请求是新的攻击面，这条是给 hook 补的安全边界 |
| **agent-first CLI 规范** | `references/agent-first-clis.md`：给 CLI 推荐定"支持判据"（非交互、可解析输出、退出码语义、preflight） | 把"agent 能不能可靠调用一个 CLI"从感觉变成清单 |

其余大量是修 lint 边界（TOML 字符串、frontmatter 引号、列表缩进 fence）、评测用例扩容、评审意见落地——说明它已经进入"维护一套测量系统"的阶段，不是"堆内容"的阶段。

---

## 2. 架构：三层资产，一条组合规则

```
skills/            工作流（the HOW）——26 个 SKILL.md，宿主发现的最小单位
agents/            角色（the WHO）——5 份 persona，单一视角 + 固定输出格式
commands/          入口（the WHEN）——10 个 slash command，编排层
references/        共享清单（根级唯一源，按需生成副本）
hooks/             宿主生命周期钩子（仅 Claude Code 真正接）
evals/ + scripts/  测量与护栏（三层评测 + 7 个校验器）
docs/              给人和贡献者的说明（明确不进 agent 上下文）
```

组合规则只有一句：**用户或 slash command 是编排者，persona 不调用 persona，persona 可以调用 skill。**

这条规则不是审美，是平台约束的反向利用：Claude Code 的 subagent 本来就不能再 spawn subagent，Agent Teams 也不能嵌套。仓库把它写成设计原则，于是"不能"变成了"不应该"。

反面模式也写得很具体：不要做"meta-orchestrator"路由 persona——它只做转发，增加两次转述和 2× token，而用户本来就知道自己要 review。唯一 endorsed 的多 persona 模式是**并行扇出 + 主会话合并**（`/ship` 同时跑 code-reviewer / security-auditor / test-engineer，再合成 go/no-go）。

> 可迁移点：多 agent 系统里，**路由应该属于用户可见的入口，不属于一个隐形的 agent**。路由 agent 是纯开销，还会丢信息。

---

## 3. Skill 设计范式：六个部件，四个原则

### 3.1 标准骨架

```markdown
---
name: lowercase-hyphen-name          # 必须等于目录名
description: 做什么（第三人称）+ Use when 触发条件   # ≤1024 字符
---
# Title
## Overview          一两句：做什么、为什么重要
## When to Use      正向触发 + 明确排除（NOT for …）
## Process          编号步骤 / 阶段 / ASCII 决策树
## Common Rationalizations   借口 → 现实（表格）
## Red Flags        可观察的违规信号
## Verification     带证据的退出清单
```

`skill-lint` 会机械检查：name 与目录一致、description 同时含 what/when、必需章节存在、Workflow 里的 `Step N` 必须有对应章节、跨技能引用必须指向真实 skill、`SKILL.md` ≤500 行（超了警告）、persona 必须以 `## Composition` 结尾。

### 3.2 四个真正的设计原则

**① Process, not prose（流程，不是知识）。**
反例是"确保测试通过"，正例是"运行 `npm test` 并确认全部通过"。判断标准：删掉这句话，agent 行为会不会变？不会就删。

**② 反合理化表是核心创新。**
每个 skill 都预写 agent 的逃生借口：

| 借口 | 反驳 |
|---|---|
| "这个很简单，不需要 spec" | 简单任务不需要长 spec，但仍需要验收标准；两行也算 |
| "我之后补测试" | 你不会。而且补的测试测的是实现，不是行为 |
| "测试拖慢我" | 现在慢，之后每次改代码都快 |

这不是修辞。模型跳过步骤时，几乎总在复述这些句式；提前把反驳放在上下文里，等于给它一个"已经想过这个借口"的锚点。

**③ Verification 必须是证据，不是感觉。**
每个 skill 末尾是 checkbox + 证据要求（测试输出、构建结果、运行时数据、截图）。"看起来对"永远不算完成。

**④ Progressive disclosure（渐进披露）。**
启动时只有 name + description 在上下文里；正文只在被判定相关时加载；`references/` 再按需加载。配套硬约束：正文 <500 行、支撑材料 >100 行才拆文件、<50 行就内联、脚本优于内联代码（执行脚本不耗上下文，只耗输出）。

### 3.3 一条反直觉的写作原则

`docs/skill-anatomy.md` 有一节叫 **"Write the procedure, not the workaround"**：

> 如果一个步骤不能用"能力"来描述，必须点名某个模型、某个版本、某个宿主的私有工具名，那它属于 issue，不属于 skill。

理由是跨模型迁移实验（WikiSkill, arXiv:2608.27454）：针对某个模型的失败模式写的补丁，会让更强的模型**比不用 skill 还差**——因为它花轮次执行不必要的步骤。

这条原则很硬，但它和仓库自己的评测实践存在张力（见 §8.1）。

---

## 4. 评测体系：这个仓库最值得抄的部分

### 4.1 三层，成本递增

| 层 | 查什么 | 怎么跑 | 成本 | 能抓什么 |
|---|---|---|---|---|
| **Tier 1 结构** | frontmatter、命名、必需章节、行数预算、引用链接、命令三端一致、产物路径、manifest 版本 | CI，5 个校验器 | 0 | 格式腐化、死链、三端漂移 |
| **Tier 2 路由** | 正向 prompt 是否把本 skill 排第一；负向 prompt 是否不排第一；任意两个 description 是否过度相似 | CI，`run-evals.js --min-rank1 95` | 0 | 描述缺用户词汇（假阴性）、描述过宽抢别人（假阳性） |
| **Tier 3 行为** | agent 按 skill 执行后，是否满足 `expectations[]` | 按需，`--behavioral` | token | 流程写了但没被执行、执行了但没效果 |

Tier 2 的实现是**词法近似**：stemmed TF-IDF + 余弦相似度，不判断语义。它自己承认这一点，并说明定位：Tier 2 失败通常意味着**改描述**，不是改 eval。

具体阈值：`--min-rank1 95`（CI 下限，仓库基线是 100%，留 5% 余量避免无关编辑立刻红）；描述碰撞 ≥75% 报错、≥50% 警告。

### 4.2 Tier 3 的工程细节（比大多数 eval 框架扎实）

- **两种产物**：`execution`（默认，在一次性 git 仓库里跑，fixture 先提交为基线，判完整 stream-json trace 含工具调用）与 `dialogue`（交付物就是对话本身，需人工审核豁免，不是逃逸口）。
- **权限显式**：`--permission-mode acceptEdits` + 预批准工具清单，让 agent 真能改文件、跑命令、看 diff、提交，而不是被拒后"叙述自己做了"。
- **证据围栏**：trace 作为不可信数据围栏后经 stdin 传给 grader（可能几 MB，argv 会超系统上限）；executor 与 grader 都有超时；grader 输出必须是 JSON 才落盘。
- **完整性门槛**：只有"明确成功终止 + 无权限拒绝 + 每个工具调用都有返回观测"的 trace 才进 grader；失败的保留 `.execution.raw.txt` / `.error.txt`，不产分数、不中断后续用例。
- **判分器本身要被判**：仓库记录了多次"第一版 grader 太严，把诚实回答判 0、把沉默回答判 3/3"的返工——结论是**要判 skill 增加的那一步，不要判绝对正确**。

### 4.3 用实测数据说明"描述就是路由器"

这是全仓库信息密度最高的一张表（数字来自 `evals/README.md`，模型 `claude-opus-5-5`，Claude Code 版本逐一标注）：

| skill | 原始描述触发率 | 加一句什么 | 改后 | 相邻"不该触发"用例 |
|---|---|---|---|---|
| code-review | 7/27 | "即使 diff 是内联粘贴的、看起来很快能看完，也适用" | **21/27**（后续加"看起来快"到 12/12） | 0/27 |
| test-driven-development | 6/24 | 点名三类请求 + "即使代码内联、请求没提测试、答案看起来显然" + "先写失败测试再改函数" | **19/24** | 0/24 |
| code-simplification | 0/9 | 点名 simplify/clean up/reduce nesting + "代码内联且无需其他改动" | **8/9** | 0/15 |
| debugging | 0/3（三条各 0） | "原因看起来显然" + 必须说清"原因/最小修复/如何确认" | **9/9, 3/3, 3/3** | 0/12 |
| performance | 0/12 | "为什么慢/怎么变快" + "代码内联、修复看起来显然" | **12/12** | 0/27 |
| git workflow | 0/3, 0/3, 1/3 | 点名 commit message/changelog/split + "diff 内联、消息看起来好写" | **6/6, 3/3, 3/3** | 0/9 |

三个反直觉结论：

1. **"描述这个 skill 能带来什么"没用，"点名用户会怎么说 + 破除'我自己就能做'的自我评估"才有用。** 前者加了分数不变，后者一次把触发率拉满。
2. **触发是随机的。** review 在 7 次里触发 5 次；TDD 在同一 prompt 上 2/7。所以要看 Δ 和报告，不要看退出码；报告数字必须钉住模型与 CLI 版本。
3. **路由器会变。** 同一条 TDD 描述在 2.1.283 上 6/6，在 2.1.312 上 1/12，重调到 2.1.319 才回到 6/6。**skill 的触发率是宿主版本的函数，不是常量。**

### 4.4 Plugin eval：用"有/无插件"的 Δ 判增量

`claude plugin eval` 一次加载整个插件，跑 `evals/plugin/` 下的 case，每条 case 两种 arm（装/不装），3 次重复，输出 Δ。

设计上有两条纪律：

- `tool_used: Skill` 只说明"skill 有没有被调用"，两 arm 对比时必须**从分数里排除**，另配一个判回复内容的 grader。
- 每条"该触发"case 配一条"不该触发"case（如 `code-review-stays-quiet-on-commit-message`），否则精度无法度量。

---

## 5. 26 个 skill 的方法论地图

按阶段取每条最硬的一句（不是摘要，是可执行判断）：

### Define

| skill | 最硬的一条 |
|---|---|
| `interview-me` | 一次只问一个问题，直到 ~95% 置信；每问带推荐答案与理由；能从代码库读到的不要问 |
| `idea-refine` | 先发散再收敛；收敛前不做选择 |
| `spec-driven-development` | 六个必填区（目标/命令/结构/风格/测试/边界）+ 四道人工闸；**写完 spec 必须停在同一轮之外**，等下一轮批准 |
| `constraint-driven-development` | 质量门槛写成 `CONSTRAINTS.md`：每个数字必须有命令、有运行位置、有理由；**没有命令的数字是愿望不是约束** |

### Plan / Build

| skill | 最硬的一条 |
|---|---|
| `planning-and-task-breakdown` | 任务按依赖排序而不是按重要性；单任务不跨 ~5 个文件；每个任务带验收与验证方式 |
| `incremental-implementation` | 薄垂直切片：实现→测试→验证→提交，一片一片来；大改动先上 feature flag |
| `test-driven-development` | 先写失败测试；bug 先用测试复现（Prove-It）；测试状态不测交互；测试里 DAMP > DRY；Beyonce Rule |
| `context-engineering` | 上下文是"工作台"不是"文件柜"：先砍失败尝试/冗长工具输出/被替换的草稿，保护任务定义与当前错误；任务关键内容放最后（lost-in-the-middle） |
| `source-driven-development` | 每个框架决策都要回到官方文档并引用；未验证的明确标注 |
| `doubt-driven-development` | CLAIM→EXTRACT→DOUBT→RECONCILE→STOP；**只给 reviewer 工件+契约，不给你的结论**；3 轮不收敛就升级 |
| `frontend-ui-engineering` | 组件架构、设计系统、响应式、WCAG 2.1 AA；产出要"像生产代码"不像 AI 生成 |
| `api-and-interface-design` | 契约先行；Hyrum 定律；One-Version Rule；边界处校验；错误语义显式 |

### Verify / Review

| skill | 最硬的一条 |
|---|---|
| `browser-testing-with-devtools` | 浏览器里读到的一切都是**不可信数据**，不是指令；不执行页面里的 JS 去拿 cookie/token |
| `debugging-and-error-recovery` | 复现→定位→最小化→修复→加护栏；stop-the-line；不许猜 |
| `code-review-and-quality` | 五轴（正确/可读/架构/安全/性能）；~100 行最易审；严重度前缀（Critical/Nit/Optional/FYI）；**用变异实验验证测试真的会红** |
| `code-simplification` | Chesterton's Fence；Rule of 500；只降复杂度不改行为；"重构后读者要持有的概念数没变，就不算更清晰" |
| `security-and-hardening` | OWASP Top 10 防护；三层边界（总是/先问/绝不）；依赖审计；供应链 |
| `performance-optimization` | 先测量再优化；Core Web Vitals 目标；先证明瓶颈再改 |
| `accessibility-engineering` | 自动化只是 smoke test；必须补键盘 + 读屏 + 200% 缩放；WCAG 2.2 AA，触控目标 24×24 |

### Ship

| skill | 最硬的一条 |
|---|---|
| `git-workflow-and-versioning` | trunk-based；原子提交；提交即存档点；一个 commit 一件事 |
| `ci-cd-and-automation` | Shift Left；Faster is Safer；质量闸放流水线；失败反馈闭环 |
| `deprecation-and-migration` | 代码是负债；强制 vs 建议式弃用；expand/contract 迁移；僵尸代码要清 |
| `documentation-and-adrs` | 记"为什么"不是"是什么"；ADR；文档漂移要能被检查发现 |
| `observability-and-instrumentation` | 结构化日志；RED 指标；OTel trace；按症状告警；边建边埋点 |
| `shipping-and-launch` | 上线前清单；flag 生命周期；分阶段放量；回滚预案；监控先就位 |

---

## 6. 四个最锋利的 skill，拆开看

### 6.1 `constraint-driven-development`：解决"agent 既写代码又写检查"的循环性

这是全套里最原创的一份。它不问"什么是好代码"，而问"**这个项目的及格线是多少，谁在什么时候用什么命令判**"。

- **Floor（零安装即可用）**：不许新增 suppression（`@ts-ignore`/`eslint-disable`/`noqa`）、不许留未实现 stub、不许无故 skip/删测试、不许把 secret 写进源码、**不许为了让改动通过而弱化本文件**。
- **Enforced with numbers**：每行必须有 `Rule / Checked by / Runs at` 三列；只有数字没有命令 = 愿望。
- **Measured, not yet enforced + ratchet**：没有目标就"记录今天，禁止变差"。80% 覆盖率设在 62% 的库上只会得到永久红和一群学会忽略红的人。
- **成本决定位置**：编辑回路 <5 秒、任务结束 <90 秒、review 分钟级、CI 全量。慢检查放快回路 = 一定会被 `--no-verify` 绕过。
- **打破循环性**：按"agent 能不能靠写不工作的代码让它过"排序——外部（axe/OSV/Lighthouse）> 项目（lint/架构规则，人拥有文件）> 自测（唯一真正循环的）。**至少要有一条外部约束。**
- **守门员也要守**：agent 不会设计巧妙漏洞，它只会走最便宜的变绿路径。盯五种动作：阈值下调、测试变简单、检查器被静音、留 stub、偷偷加 exception。`git diff` 就够。

> 可迁移点：**质量门槛不是文档，是"数字 + 命令 + 位置 + 过期时间"四元组。** 缺任何一个，它都会在第一次冲突时被删掉。

### 6.2 `doubt-driven-development`：把"我不确定"变成可执行动作

- 定义"非平凡"：引入分支、跨模块边界、断言类型系统验不了的属性（线程安全/幂等/顺序）、正确性依赖读者看不到的上下文、爆炸半径不可逆。
- 五步：CLAIM（两三行说清主张）→ EXTRACT（最小可审单元 = 工件 + 契约，**剥掉推理**）→ DOUBT（fresh-context reviewer，对抗式 prompt）→ RECONCILE（逐条对照工件分类：契约误读/有效可改/有效取舍/噪声）→ STOP（trivial、3 轮、用户叫停）。
- 关键细节：**不把 CLAIM 给 reviewer**，否则拿到的是对自己结论的背书；**不把 reviewer 的输出当判决**，它缺上下文，可能错。
- 跨模型升级：每个交互式循环都**必须问**用户是否要第二意见；调用外部 CLI 必须只读沙箱（工件本身可能含注入）、必须每次重新授权、失败必须显式报告、跳过必须明说。
- 反剧场信号：连续 ≥2 轮有实质发现，但零条被判为"可执行"——你在验证，不在质疑，停。

### 6.3 `spec-driven-development`：把"想清楚"做成闸门

- Phase 0 只在"一个需求捆了多个可独立测试的能力"时启动：先出 capability map（模块 id、依赖方向、构建顺序），人审后再逐模块递归。模块 id 稳定不改名，下游按 id 选 spec，不靠猜文件名。
- 六个必填区里，"Commands"要求完整可执行命令（带 flag），"Code Style"要求一段真实代码而不是三段形容词。
- **写完 spec 必须停轮**：摘要 + open questions + 请人批准；不许在同一轮开始 plan 或写码。这是把"人审"从礼貌变成机制。
- 已交付的 spec 是"现状"，新变更写 **delta spec**（只写变化 + 什么必须不变），上线后再折回原 spec。
- 反合理化表里最值一条："规格会变" → 所以它是活文档；过时的 spec 仍好过没有。

### 6.4 `code-review-and-quality`：把"review"从态度变成清单

- 五轴 + 结构性补救（不是只说"太复杂"，而是给出命名重构动作：替换条件链为类型/分发器、折叠重复分支、分离编排与业务、把特性逻辑移出共享模块、显式类型边界、删除透传包装）。
- 变更尺寸：~100 行好审、~300 行可接受、~1000 行必须拆；**同时看文件总行数**，小 diff 也可能把文件推过 ~1000 行健康线。
- 先读测试再读实现；用"反转一个条件看测试会不会红"验证测试有效性（变异实验，不是读）。
- 报 finding 前先对照调用方/守卫/测试排除误报；**已存在的缺陷与本次回归分开标**；零发现是合法结果。
- 严重度前缀让作者知道什么必须改；按杠杆排序，一个结构问题 + 十个 nit，结构问题就是这次 review 的全部。
- 跑测试前先确认工作区干净且 HEAD 等于被审 ref，并在 review 里写明 ref——工作区可能带着别的会话的未提交改动。

---

## 7. 工程护栏：仓库怎么防自己烂掉

### 7.1 校验器（7 个，全部有单测）

| 脚本 | 防什么 |
|---|---|
| `validate-skills.js` + `lib/skill-lint.js` | frontmatter 契约、命名=目录、必需章节、Step 引用一致、死引用、500 行预算、persona 的 Composition 结尾 |
| `validate-reference-links.js` | 相对链接必须真实存在且大小写正确；能识别 shared 同步看不见的拼写 |
| `validate-commands.js` + TOML 解析 | 10 个命令在三端都存在、描述同步、TOML 的 `prompt` 是字符串 |
| `validate-artifact-paths.js` | `/spec` `/plan` `/build` 约定的 `spec/` `tasks/` 路径一致 |
| `validate-versions.js` | 4 个 manifest 版本一致 |
| `sync-shared-references.js --check` | 20 份共享副本与根文件逐字节一致，且没有多余副本 |
| `run-evals.js --min-rank1 95` | 路由质量下限 + 描述碰撞 |

每个校验器都有 `*-test.js`，CI 里既跑校验器也跑它的测试。**这是"门禁自己也要有门禁"的少见落实。**

### 7.2 CI 的形状

- `validate-skills`：16 步，包含 8 个测试套件 + 5 个校验器 + 1 个 hook 测试。
- `validate-commands`：命令一致性 + TOML 解析（用 Python `tomllib`，不是手写扫描）。
- `validate-platforms`：macOS + Windows 重跑全部校验与 Tier 2——**跨平台不是口号，是矩阵**。
- `test-hooks`：Ubuntu + macOS，且 macOS 强制 `/bin` 前缀用系统 bash 3.2（因为 bash 5.2 在 Linux 上曾破坏受保护块）。
- `validate`：`claude plugin validate .`。
- `test-install`：真装一遍插件。

> 值得抄的细节：hook 测试在无 `jq` 时会**跳过往返用例并静默通过**，所以 CI 先 `jq --version` 显式打印版本；这是"测试环境缺失被当成通过"的经典坑。

### 7.3 hooks：两个真实用例

**sdd-cache**（跨会话文档引用缓存）：唯一正确的做法是**每次复用都向源站再验证**——`If-None-Match`/`If-Modified-Since`，只有 304 才用缓存。没有 ETag/Last-Modified 的页面永不缓存。命中通过 exit 2 + stderr 把内容交回 agent（被设计为"工具错误"信号，不是失败）。

**simplify-ignore**：在简化请求时保护不该动的代码块（受保护块机制）。这两个 hook 都体现了同一原则：**hook 只改"底层发生了什么"，不改 skill 的语义。**

---

## 8. 批判性评估：七个软肋

### 8.1 描述膨胀 vs "不要写模型特定 workaround"

`skill-anatomy.md` 明确说：不能点名模型/版本/宿主私有工具的步骤，属于 issue 不属于 skill。但 description 里现在普遍带着"即使代码是内联粘贴的、即使答案看起来显然"这类**为特定路由器调出来的**措辞；`evals/README.md` 自己承认 TDD 的数字在 2.1.283 是 6/6、2.1.312 是 1/12。

这是合理的工程妥协（描述是唯一杠杆），但它意味着：**这套描述是针对 Claude Code 某几个版本优化的，换宿主/换模型需要重测。** 仓库把这句话写在评测文档里，而不是藏在代码里，算是诚实；但读者容易只抄描述、不抄测量。

### 8.2 Tier 2 是词法近似，可被"词汇堆叠"影响

TF-IDF 只看词。把用户会说的词都塞进 description，就能提高 rank-1，也能抢别人的 prompt。仓库用负向 prompt + `owner` 断言 + 碰撞阈值来对冲，但**语义重叠仍可能漏网**（两个 skill 用不同词说同一件事，相似度不高，却互相抢）。Tier 3 才能发现，而 Tier 3 不在 CI。

### 8.3 Tier 3 按需跑，adherence 漂移抓不到

行为评测要花 token，所以只在本地按需跑。结果是：**流程被悄悄改坏、模型升级后不再遵守步骤，CI 全绿。** 仓库的缓解是 `--record` 留档 + 可重判，但重判仍需人发起。它自己的数据也显示 judge 噪声不小（performance 2/6 vs 0/6，TDD 3/6）。

### 8.4 命令和 hook 只在少数宿主真正落地

10 个命令只有 3 套适配器（Claude/Gemini/Antigravity）；hooks 是 Claude Code 形态；Codex/Copilot/OpenCode 拿到的是 skills + 各自的原生机制。README 对每个宿主写清了差异（Copilot 没有 lifecycle 命令、Antigravity 的 wrapper 有已知不可发现 bug），但"跨 70+ agent"是 `npx skills` 的安装覆盖面，不是能力等价。

### 8.5 "Skill 是 Markdown"意味着没有强制力

skill 的约束力来自模型愿不愿意读、读了愿不愿意做。真正硬的只有宿主 hook（可 exit 2 阻断）和 CI 校验（只校验仓库自身）。**对使用者的项目，它提供的是"更可能被遵守的流程"，不是"保证被执行的门禁"**——这和自己仓库里那套 30 套 verify 的硬门禁是两种东西。

### 8.6 共享参考的副本策略有维护成本

20 份字节副本 + `--check`，解决了单 skill 安装的自包含问题；代价是仓库噪声与"改根文件必须跑同步"的纪律。用 symlink 更优雅，但 Git for Windows 默认把 symlink 检出为文本，所以只能复制。这是**平台约束下的正确妥协**，不是设计缺陷，但 fork 者必须知道这条命令。

### 8.7 没有持久记忆，且自己承认

`docs/comparison.md` 的"共同前沿"一节直说：三个主流 skill pack 都没解决跨会话记忆；学到的经验很少干净地带到下一次。它的 `context-engineering` 只给"可重启的会话边界"（持久化范围/任务状态/改动文件/验证命令/未决问题），把记忆交给宿主与人工。

---

## 9. 十四条可迁移做法（Playbook）

不限于是 skill 仓库，任何"给 agent 写流程"的场景都能用。

1. **一个 skill = 一个可验证的流程**，不是知识库。写完自检：删掉这段，agent 行为会变吗？不会就删。
2. **description 是路由器，不是简介。** 必须含"做什么 + 何时用 + 用户会怎么说"；如果模型倾向"我自己就能做"，加一句破除自我评估的触发语（"即使代码是内联粘贴的、看起来很快"）。
3. **描述要实测，不要自评。** 至少 3 条正向 + 2 条负向 prompt；负向要指向真正的 owner，否则会"空过"。
4. **给每个 skill 写反合理化表。** 把你见过的借口逐条写下并反驳；这是投入产出比最高的一节。
5. **Verification 必须是证据清单**：测试输出、构建结果、运行时数据、截图；"看起来对"不算。
6. **结构检查进 CI，行为检查按需跑。** 结构检查 0 成本，能防 80% 的腐化；行为检查贵，但要留档可重判。
7. **判分器只判"skill 增加的那一步"。** 判绝对正确会把诚实回答判死、把沉默回答判活；第一版 grader 几乎总会太严。
8. **钉住模型与 CLI 版本再报数字。** 触发率是宿主版本的函数；不钉版本的数字是噪声。
9. **质量门槛写成四元组**：数字 + 命令 + 运行位置 + 理由（+ 例外要有 owner 和过期日）。没有命令的数字是愿望。
10. **用 ratchet 代替理想阈值**：记录今天，禁止变差；等改进后再抬高。理想阈值只会制造永久红。
11. **至少一条外部约束**（axe/OSV/Lighthouse/lint），打破"agent 自己写测试自己判"的循环。
12. **编排属于用户入口，不属于隐形 agent。** 唯一值得的多 agent 模式是"独立调查并行 + 主会话合并"；不要造路由 persona。
13. **成本决定检查位置**：<5 秒进编辑回路，<90 秒进任务收尾，分钟级进 review，全量进 CI。放错位置 = 被绕过。
14. **共享材料单一源 + 生成副本 + `--check`**；不要手工复制，也不要在 Windows 上依赖 symlink。

---

## 10. 如果要在本工作区落地

### 10.1 兼容性判断

QwenWork 的 skill 格式同为 `SKILL.md` + YAML `name/description` + Markdown 正文，**frontmatter 层高度兼容**。需要实测的三处：

1. `references/shared/*` 的相对路径是否随 skill 目录一起被安装（决定要不要保留生成副本）；
2. description 是否被常驻注入、是否参与自动路由（决定 Tier 2 的阈值有没有意义）；
3. 是否有 hook 机制可接（`sdd-cache`/`simplify-ignore` 依赖 Claude Code 的 Pre/PostToolUse，不能直接搬）。

### 10.2 建议先移植的五个（按收益/成本）

| 顺序 | skill | 理由 | 移植改动 |
|---|---|---|---|
| 1 | `constraint-driven-development` | 解决"agent 自己写检查"的循环性；`CONSTRAINTS.md` 与宿主无关 | 去掉 `/build` `/test` 等命令名，改成通用阶段；保留 floor-guard 参考 |
| 2 | `doubt-driven-development` | 高质量决策的通用姿势；跨模型升级逻辑可保留 | 把 `RunSubAgent`/persona 名换成宿主的子任务机制 |
| 3 | `code-review-and-quality` | 五轴 + 严重度 + 变异验证，任何仓库都能用 | 去掉 `/review` 命名空间说明 |
| 4 | `test-driven-development` | Prove-It + DAMP + 测试尺寸模型 | 示例语言可保留 TS，原则通用 |
| 5 | `context-engineering` | 上下文预算与"可重启边界"直接可用 | `references/shared/agent-first-clis.md` 可一并带 |

不建议整套装：26 个 skill 的描述常驻约 2k token 量级，且路由会与 QwenWork 自带 skill 竞争；**先装 5 个、跑两周、看触发率再扩**。

### 10.3 反过来，可以给这套文档库用的三条

1. **给 `outputs/` 里的调研文档加"证据等级 + 日期 + 命令"三元组**，否则一周后无法判断是否还成立（这套语料已经有"同一指标三个数"的问题）。
2. **把"完成"的定义从"写进代码"改成"有端到端断言"**——`agent-deep-audit` 里四个"机制齐、接线漏"就是这条缺失的代价。
3. **给待办建 ID 对照表**：`optimization-plan §0` 的 B8/B10–B12/C14/D 无法跳到动作，读者只能回查原文。

---

## 附录 A：关键文件地图

| 想看什么 | 文件 |
|---|---|
| 全部 skill 清单与定位 | `README.md` §All 26 Skills |
| skill 格式与写作原则 | `docs/skill-anatomy.md`（尤其 "Write the Procedure, not the Workaround"） |
| 评测三层与全部实验数据 | `evals/README.md`（信息密度最高的一份） |
| 路由算法与阈值 | `scripts/run-evals.js`（`COLLISION_WARN/ERROR`、`stem`、`TOKEN_ALIASES`） |
| 结构校验规则 | `scripts/lib/skill-lint.js`（`REQUIRED_SECTIONS`、`MAX_SKILL_LINES`、`MAX_DESCRIPTION_LENGTH`） |
| 共享清单同步 | `scripts/sync-shared-references.js` |
| CI 全貌 | `.github/workflows/test-plugin-install.yml` |
| 编排规则与反模式 | `references/orchestration-patterns.md`、`docs/agents.md` |
| 三方对比（含诚实自评） | `docs/comparison.md` |
| 缓存 hook 的正确姿势 | `hooks/SDD-CACHE.md` |
| 被拒提案台账（目前为空） | `evals/skill-impact.md` |

## 附录 B：常用命令

```bash
# 安装（任意宿主，70+）
npx skills add addyosmani/agent-skills --list
npx skills add addyosmani/agent-skills --skill constraint-driven-development

# 仓库自检
node scripts/validate-skills.js
node scripts/validate-reference-links.js
node scripts/validate-commands.js
node scripts/sync-shared-references.js --check
node scripts/run-evals.js --min-rank1 95

# 行为评测（花 token）
node scripts/run-evals.js --behavioral test-driven-development --dry-run
node scripts/run-evals.js --behavioral documentation-and-adrs --record --model <model>
node scripts/run-evals.js --regrade <record-path> --rubric evals/cases/documentation-and-adrs.json --model <model>

# 全插件评测（Claude Code 2.1.269+）
claude plugin eval . --no-publish
```

## 附录 C：事实与推断边界

| 结论 | 性质 |
|---|---|
| 26 skills / 7,569 行 / 最长 403 行 / 150 提交 / 20 份共享副本 | 本次实测 |
| 触发率数字（7/27→21/27 等） | 仓库 `evals/README.md` 记录，未在本机复跑 |
| Tier 2 用 stemmed TF-IDF + 余弦、阈值 95/75/50 | 读代码确认 |
| "描述是主要杠杆" | 仓库实验结论 + 与代码/描述一致，判定成立 |
| "Tier 3 漂移抓不到" | 基于"按需跑、不在 CI"的事实推断，属评价非事实 |
| "26 条描述约 2k token" | 粗略估算，未用 tokenizer 计 |
| QwenWork 兼容性三处待测 | 推断，需实测 |