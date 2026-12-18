# claude-code-best-practice 深度调研报告

> 调研对象：`D:\github\claude-code-best-practice`（github.com/shanraisshan/claude-code-best-practice）
> 调研时间：2026-12-17
> 仓库快照：`cee187ab`（2026-12-16），3,117 commits，工作树干净
> 证据等级：【实测】= 本机对仓库文件的直接核对；【官方】= code.claude.com / GitHub API 原文；【推断】= 由证据推出但未获作者确认；【未验证】= 本次未做

---

## 0. 结论先行

**它是一个高影响力的"Claude Code 配置资料库 + 可运行样例集"，不是软件项目。**

| 维度 | 判断 |
|---|---|
| 定位 | 文档/课程型仓库（466 文件、124 个 md、78.8 MB），唯一可执行代码是 hooks.py 与 video-studio 的 3 个 Node 脚本 |
| 影响力 | **71,710 stars / 7,053 forks / 505 watchers**，MIT，2025-10-31 建仓，持续更新到 2026-12-16【官方 GitHub API】 |
| 真实价值 | ① 249+ settings / 403+ env 的结构化索引（`claude-settings.md` 1,304 行）② Boris/Thariq/Dex/Matt 的公开言论归档（README 内 116 条 X 链接、32 个视频时间戳）③ 一套能跑的 `Command → Agent → Skill` + 30 事件 hooks + 5 级验证清单 |
| 最大问题 | **11 个 agent 的 `allowedTools:` 字段是无效字段**，按官方文档会被静默忽略 → 这些 agent 实际拥有全部工具权限【实测+官方】 |
| 第二问题 | 自身示例 `permissions.allow` 含 `Bash(*)`、`sandbox` 完全未启用，与"最小权限最佳实践"的定位相悖 |
| 第三问题 | 3,117 commits 中 **87% 是 chore/other/changelog 自动化提交**，`feat` 仅 44、`fix` 仅 21 → "很活跃"不等于"内容增量大" |

一句话：**当成"Claude Code 能力地图 + 别人的实践样本"读，价值很高；当成"可以直接抄的配置模板"用，会踩到三个真坑（字段名、放行面、字段滞后）。**

---

## 1. 基本信息与活跃度

### 1.1 硬指标【官方 GitHub API + 实测】

| 项 | 值 |
|---|---|
| 仓库 | `shanraisshan/claude-code-best-practice` |
| Stars / Forks / Watchers | 71,710 / 7,053 / 505 |
| Open issues | 63 |
| License | MIT（`LICENSE:1-3`，Copyright 2025-2026 Shayan Rais） |
| 体积 | 85,433 KB（约 83.4 MB，含 `.git`）；工作树 466 文件 / 78.78 MB |
| 文件构成 | `.md` 124、`.png` 132、`.svg` 58、`.mp3` 45、`.wav` 45、`.webp` 14、`.jpg` 13、`.json` 8、`.html` 6、`.py` 2、`.psd` 2 |
| 建仓 / 最后提交 | 2025-10-31 / 2026-12-16 |
| Commits | 3,117 |
| 贡献者 | 5（见 1.2） |

### 1.2 "活跃"的构成：自动化占绝大多数【实测】

```
$ git shortlog -sn --all
2368  Claude            ← AI 自动提交
 861  Shayan Rais       ← 作者本人
 666  Claude Routine    ← 定时任务自动提交
   4  claude[bot]
   1  neutmute
```

提交类型分布（按 conventional commit 前缀）：

| 前缀 | 数量 | 占比 |
|---|---:|---:|
| chore | 1,187 | 38.1% |
| other（无前缀/自由文本） | 1,183 | 38.0% |
| changelog | 338 | 10.8% |
| docs | 292 | 9.4% |
| **feat** | **44** | **1.4%** |
| readme | 25 | 0.8% |
| **fix** | **21** | **0.7%** |
| 其余（settings/merge/assets/refactor/commands） | 27 | 0.9% |

结论：**chore + other + changelog = 2,708 / 3,117 = 86.9%**。这个仓库的"高频更新"主要是 badge 刷新、changelog 追加、格式化，而不是内容重写。近 30 天 290 次提交、近 7 天 60 次，同样以自动化为主。

> 判断价值：**不要用 commit 数推断内容新鲜度**。真正的时效指标是 `changelog/*/verification-checklist.md` 与各文档顶部的 `Last Updated` badge，而这两者都可能滞后（见 §6 P2-4）。

### 1.3 维护模式

- 单人 + 双 AI 自动化（`Claude` / `Claude Routine`）；
- 无 CI：`.github/` 只有 `FUNDING.yml`（316 B），没有 workflow【实测】；
- 提交规则写在 `CLAUDE.md:110-119`：**每个文件单独一次 commit**，便于 revert/cherry-pick；
- `changelog/` 有 12 份按主题拆分的 changelog（最大 `concepts/changelog.md` 1.2 MB），配套 4 份 `verification-checklist.md`。

---

## 2. 仓库地图

| 目录 | 文件数 | 职责 | 代表文件（行数） |
|---|---:|---|---|
| `best-practice/` | 8 篇 + assets | Claude Code 各子系统的参考手册 | `claude-settings.md`（1,304）、`claude-commands.md`（41 KB） |
| `reports/` | 12 篇 | 深度专题分析 | `claude-advanced-tool-use.md`（318）、`why-harness-is-important.md`（160） |
| `tips/` | 9 篇 | 名人 tips 的逐条整理 | `claude-boris-15-tips-30-mar-26.md` |
| `implementation/` | 6 篇 | 功能"怎么落地"的说明 | `claude-agent-teams-implementation.md` |
| `development-workflows/` | 2 套 | 跨模型工作流 + RPI 工作流 | `rpi/`（8 agents + 3 commands） |
| `orchestration-workflow/` | 1 套 | `Command → Agent → Skill` 完整示例 | `weather-orchestrator` 三件套 |
| `agent-teams/` | 1 套 | 多 agent 协作示例（time） | `time-orchestrator.md` |
| `.claude/` | 配置 | 本仓库自己使用的 Claude Code 配置 | `settings.json`（12.5 KB）、hooks、agents、skills、rules |
| `.codex/` | 配置 | 同一套 hooks 的 Codex 移植 | `hooks.json`、`hooks.py`（11.6 KB） |
| `presentation/` | 2 个 HTML | 演讲 deck（217 KB / 229 KB） | `index.html` |
| `video-studio/` | 1 套引擎 | 用代码生成视频（HTML 场景 + TTS） | `build.cjs`（10.4 KB）、`tts.mjs` |
| `videos/` | 8 篇 | 视频/播客笔记 | `claude-boris-y-combinator-17-feb-26.md`（175） |
| `tutorial/` | day0/day1 | 安装与首日上手 | `day0/{linux,mac,windows}.md` |
| `changelog/` | 12 份 | 版本追踪 | `concepts/changelog.md`（1.2 MB） |
| `!/` | 35+58 资源 | badge/标签/封面素材 | `tags/*.svg` |

> 结构性观察：**内容（best-practice/reports/tips）与素材（`!/`、`assets/`）与元数据（`changelog/`）三者的体积比接近 1:4:3**。这是一个"以文档为产品、以素材为包装、以 changelog 为质保"的仓库，而不是工程仓库。

---

## 3. 内容体系评估

### 3.1 `best-practice/`：八篇手册

| 文件 | 体量 | 覆盖 | 质量判断 |
|---|---:|---|---|
| `claude-settings.md` | 173 KB / 1,304 行 | 249+ settings、403+ env、12 大类 | **最高价值**。层级表、权限语法、hooks、MCP、sandbox、plugins、模型、显示、AWS/OTel、env 全索引；带 `Sources`（1470 行） |
| `claude-commands.md` | 41.6 KB | slash command 模式 + 内置命令参考 | 高 |
| `claude-skills.md` | 11.7 KB | SKILL.md frontmatter 与 progressive disclosure | 高 |
| `claude-subagents.md` | 4.2 KB | frontmatter 字段表 | **有滞后**，见 §6 P2-4 |
| `claude-mcp.md` | 5.3 KB | MCP 配置与匹配 | 中 |
| `claude-memory.md` | 5.5 KB | CLAUDE.md / rules / memory 的分层 | 中 |
| `claude-cli-startup-flags.md` | 10.2 KB | CLI 启动参数 | 中 |
| `claude-power-ups.md` | 2.0 KB | 交互技巧 | 低（偏 tips） |

`claude-settings.md` 的 sandbox 章节（482-548 行）值得单独指出：它列了 40+ 个 sandbox 参数，覆盖 `failIfUnavailable`、`autoAllowBashIfSandboxed`、`excludedCommands`、`allowUnsandboxedCommands`、`network.allowedDomains`/`strictAllowlist`、`filesystem.allowWrite/denyRead`、**`credentials.files[].mode: mask` + `injectHosts` + TLS 终止代理 + JWT/AWS SigV4 重签**。这一段的密度超过大多数第三方整理。

### 3.2 `reports/`：十二篇专题

| 报告 | 主题 | 亮点 / 问题 |
|---|---|---|
| `claude-advanced-tool-use.md` | 程序化工具调用（PTC）、动态过滤、Tool Search、Tool Use Examples | 给出 ~37% / ~24% / ~85% / 72–90% 四个数字【自述，未复现】；结构清晰 |
| `why-harness-is-important.md` | 为什么"harness ≠ prompt" | 10 条 harness 能力对照表，是本仓库最有观点的文章；但**它自己举的 `allowed-tools` 例子在示例 agent 里写错了**（见 §6 P0） |
| `claude-agent-command-skill.md` | Command / Agent / Skill 三者边界 | 与 `orchestration-workflow` 互补 |
| `claude-agent-sdk-vs-cli-system-prompts.md` | SDK 与 CLI 的系统提示差异 | 适合做 SDK 选型 |
| `claude-global-vs-project-settings.md` | 全局 vs 项目配置 | 与 settings 层级表重复度较高 |
| `claude-skills-for-larger-mono-repos.md` | monorepo 下 skill 的组织 | 实用 |
| `claude-in-chrome-v-chrome-devtools-mcp.md` | 浏览器自动化两条路线对比 | 有明确取舍 |
| `claude-agent-memory.md` | agent 持久记忆 scope | 与 `memory` 字段配套 |
| `claude-usage-and-rate-limits.md` | 用量与限流 | **时效风险最高**（数值随计划变化） |
| `claude-spinner-verbs-and-tips.md` | spinner 文案定制 | 偏玩梗 |
| `llm-day-to-day-degradation.md` | 模型日常波动 | 观点文，证据为截图 |
| `learning-journey-weather-reporter-redesign.md` | 示例重构复盘 | 可作为"如何迭代 prompt"的案例 |

### 3.3 `tips/` 与 README 的 84 条

- 9 篇按人物/日期归档：Boris Cherny（10/12/13/15/2/2/6 条）、Thariq（2 篇）；
- README 内联 84 条，按 16 个主题分类（Prompting / Planning / Context / Session / CLAUDE.md / Agents / Commands / Skills / Hooks / Workflows / Advanced / Git-PR / Debugging / Utilities / Daily / Usage）；
- **每条都带来源**：X 链接（全文 116 个）、视频时间戳（32 个）、官方文档（135 处 `code.claude.com`）【实测统计】。

这是它最被低估的价值：**把散落在推特和播客里的"经验"变成了可检索、可引用、带出处的一条条断言**。例如 "context rot ~300–400k on 1M model"、"dumb zone ~40%"、"rewind > correct"、"用 subagent 做上下文管理：20 次读文件 + 12 次 grep 留在子上下文"。

> 注意：这些都是**转述**，不是第一手实测。引用时应保留"某人说"的归属，不要当成已验证结论。

### 3.4 其余

- `implementation/`：6 篇（agent teams / commands / goal / scheduled tasks / skills / subagents），是"功能 → 怎么用"的桥接层，多为截图 + 步骤；
- `videos/`：8 篇视频笔记（Boris YC 访谈、Pragmatic Engineer、Matt Pocock、Dex MLOps 等），每篇 150–240 行；
- `presentation/`：2 个自包含 HTML deck（217 KB / 229 KB），可直接浏览器打开；
- `video-studio/`：一个"用代码做视频"的流水线——`scenes.html.tpl`（20.8 KB 场景模板）+ `build.cjs`（渲染）+ `tts.mjs`（ElevenLabs TTS）+ 产出 mp4/srt；
- `tutorial/day0`：Linux/macOS/Windows 三份安装说明，Windows 只有 807 B（最薄）。

---

## 4. 可运行资产（真正能抄的部分）

### 4.1 `.claude/` 配置全貌【实测】

| 资产 | 体量 | 说明 |
|---|---|---|
| `settings.json` | 12.5 KB | permissions（allow 24 条 / ask 22 条）、spinnerVerbs、statusLine、attribution、env、**30 个 hook 事件** |
| `agents/` | 6 个 + `workflows/best-practice/` 5 个 | weather / time / presentation ×3 / research / 5 个文档 agent |
| `commands/` | 3 个 + `workflows/` 6 个 | weather-orchestrator、time-command、5 个 workflow 命令 |
| `skills/` | 7 个 | agent-browser、weather-fetcher、weather-svg-creator、time-skill、presentation ×3 |
| `rules/` | 2 个 | `markdown-docs.md`（`paths: **/*.md`）、`presentation.md`（`paths: presentation/**`） |
| `hooks/` | 30 事件 + 18.2 KB 脚本 + 60 组音效 | 单一 `hooks.py` 分发，按事件播不同声音 |
| `agent-memory/` | 2 个 | weather-agent 的 `MEMORY.md` / `readings.md`（演示 `memory: project`） |

### 4.2 weather 系统：三段式的最小完整样本【实测】

```
/weather-orchestrator (command, model: haiku, allowed-tools: AskUserQuestion/Agent/Skill)
  ├─ Step 1  AskUserQuestion → C or F
  ├─ Step 2  Agent(subagent_type="weather-agent", model="haiku")
  │            └─ weather-agent（skills: [weather-fetcher] 预加载）
  │                 └─ 调 Skill 工具 → weather-fetcher → WebFetch open-meteo
  └─ Step 3  Skill(weather-svg-creator) → 写 weather.svg + output.md
```

它做对了三件很少见的事：

1. **执行契约**（`weather-orchestrator.md:13-22`）：
   > "You MUST complete this command by delegating to the `weather-agent` subagent. You are forbidden from: Fetching weather data yourself via Bash, WebFetch… If you cannot invoke the Agent tool, stop and report the error. **Do not improvise.**"
   这直接堵死了"主 agent 图省事自己干"的退化路径。
2. **fail-closed 守卫**（同文件 37 行附近）：agent 若未返回"数值 + 单位"，**禁止**进入 Step 3，直接报错停止。
3. **两种 skill 形态对照**：`weather-fetcher` 是 agent 预加载（`skills:` 字段，进上下文）；`weather-svg-creator` 是独立 skill（由 command 通过 Skill 工具调用）。这正是官方文档里"预加载 vs 按需调用"的活样本。

### 4.3 RPI 工作流：研究 → 计划 → 实施

`development-workflows/rpi/` 是最完整的一套工程方法：

- 3 个命令：`research.md`（12.6 KB / 275 行）、`plan.md`（12.4 KB / 313 行）、`implement.md`（17.2 KB / **455 行**）；
- 8 个角色 agent：requirement-parser、product-manager、ux-designer、technical-cto-advisor、constitutional-validator（9.4 KB）、senior-software-engineer、code-reviewer、documentation-analyst-writer；
- 产物结构固定：`REQUEST.md → research/RESEARCH.md（含 GO/NO-GO 裁决）→ plan/{pm,ux,eng,PLAN}.md → 分阶段实施`；
- **constitutional-validator** 是其中最特别的：一个专门检查"方案是否违反项目宪法"的 agent。

对任何要做"多阶段 + 门禁"的 agent 系统，这套目录结构与命令契约都可以直接映射。

### 4.4 `.codex/`：同一套 hooks 的跨工具移植

`config.toml`（64 B）+ `hooks.json`（2.5 KB）+ `hooks.py`（11.6 KB）+ 8 类音效。说明作者把"hook 音效"抽象成了可移植层：事件名对齐（PreToolUse/PostToolUse/Stop/SessionStart…），脚本按事件查表播放。这是"同一套体验跨 CLI 复用"的实用示例。

### 4.5 video-studio：代码生成视频

`scenes.html.tpl` 定义场景 HTML → `build.cjs` 渲染 → `tts.mjs` 合成语音 → 输出 mp4 + srt。属于"文档仓库里的自动化彩蛋"，与 Claude Code 主题弱相关，但演示了"用 agent 产出可发布资产"的闭环。

---

## 5. 六个可复用设计模式（对 yy 最值钱）

### P1 Command → Agent → Skill 三段式

- Command 负责**交互与编排**（问用户、决定顺序）；
- Agent 负责**单一取数职责**（只做一件事，带预加载技能）；
- Skill 负责**产出物生成**（不参与决策）。

价值：把"决策 / 执行 / 生成"分开，任何一段坏了都能单独替换。yy 目前把三者混在 `internal/app` 的一个循环里，这是可借鉴的分层。

### P2 窄接口 + 执行契约 + fail-closed

不是"请你尽量用 agent"，而是"你必须用 agent，禁止自己做，做不到就报错停止"。三句话构成一个**可测试的约束**。对 yy 的子 agent / workflow 编排，这比"提示模型要协作"有效得多。

### P3 Progressive disclosure

`weather-svg-creator` 把 `SKILL.md`（1.3 KB 指令）与 `examples.md`（1.9 KB）、`reference.md`（1.7 KB）分开；`rpi` 的 agent 也只把必要内容放进 system prompt。**默认只加载摘要，需要时再读细节**。

### P4 `rules` + `paths` 懒加载

```yaml
---
paths:
  - "presentation/**"
---
```
`rules/presentation.md` 只在碰到 `presentation/**` 时进入上下文；`rules/markdown-docs.md` 用 `**/*.md`。这比把所有规范塞进 CLAUDE.md（每次都加载）省 token，也比"全靠模型自觉去读"可靠。

### P5 全事件 hooks 总线

30 个事件 → 一个 `hooks.py` → 一张 `HOOK_SOUND_MAP`（31 行映射）+ 一张 `AGENT_HOOK_SOUND_MAP`（67 行）+ 日志。支持 `once`、`async`、`statusMessage`、`if`、`asyncRewake`（`HOOKS-README.md:267-334`）。

**它证明了"事件总线 + 单一分发器"比"每个事件一个脚本"更可维护**：加事件只改表，不改代码。

### P6 Verification checklist（5 级深度）

`changelog/best-practice/claude-subagents/verification-checklist.md:5-13` 把"核对"分成五档：

| 深度 | 含义 |
|---|---|
| `exists` | 章节/表格是否存在 |
| `presence-check` | 某个条目在不在 |
| `content-match` | 逐字比对官方文档 |
| `field-level` | 官方每个字段是否都在表里 |
| `cross-file` | 同一值在多个文件是否一致（如 CLAUDE.md vs report） |

规则**只增不减**，且要求"每次 workflow-changelog 运行必须执行全部规则"。这是把"文档不会漂移"工程化的正确思路——**可惜没有 CI 去执行它**（见 §6 P2-2）。

---

## 6. 缺陷与风险

### P0-1 `allowedTools:` 是无效字段，11 个 agent 的工具白名单静默失效【实测 + 官方】

官方 `sub-agents` 文档的 frontmatter 参考表明确：字段名是 **`tools`**（多词字段用 camelCase，如 `maxTurns`、`disallowedTools`），并且——

> "Claude Code ignores a field it doesn't recognize without reporting an error."【官方：code.claude.com/docs/en/sub-agents】

仓库实际写法（11 处）：

| 文件 | 行 | 写法 |
|---|---:|---|
| `.claude/agents/weather-agent.md` | 4 | `allowedTools:` |
| `.claude/agents/presentation-claude-code.md` | 4 | `allowedTools:` |
| `.claude/agents/presentation-claude-gemini.md` | 4 | `allowedTools:` |
| `.claude/agents/presentation-vibe-coding.md` | 4 | `allowedTools:` |
| `.claude/agents/time-agent.md` | 4 | `allowedTools:` |
| `.claude/agents/development-workflows-research-agent.md` | 6 | `allowedTools:` |
| `.claude/agents/workflows/best-practice/workflow-claude-{commands,settings,skills,subagents,concepts}-agent.md` | 6 | `allowedTools:` ×5 |

唯一写对的是 `development-workflows/rpi/.claude/agents/time-agent.md`，用的是 `tools:`【实测】。

后果链：
1. 这些 agent 声明的最小权限（如 `weather-agent` 只要 `Read, Skill`）**不生效**；
2. 它们继承"subagent 可用工具全集"（含 Bash/Write/Edit）；
3. 而仓库自己的 `reports/why-harness-is-important.md:52` 正在论证"harness-enforced tool restrictions 是 prompt 无法替代的关键能力"——**用错误字段的示例去打自己文章的脸**；
4. `CLAUDE.md:61` 也写的是 `tools:`，与示例文件自相矛盾。

> 这不是"文档小错"，而是**示例即配置**：别人复制 `weather-agent.md` 就复制了一个没有工具约束的 agent。影响面是全部 11 个。

**修复**：全局替换 `allowedTools:` → `tools:`，并加一条 CI：`claude plugin validate .claude/agents`（官方提供的前置校验），或自写 YAML schema 校验。

### P1-1 `permissions.allow` 含 `Bash(*)`，与"最小权限"定位相悖

`.claude/settings.json:7` 放行 `Bash(*)`，随后在 `ask`（30-52 行）列了 22 条危险前缀（`rm`、`dd`、`mkfs`、`chmod`、`docker`、`gcloud`、`kill`…）。

按官方 `Deny > Ask > Allow` 的优先级，ask 能覆盖 allow，**设计上成立**；但它依赖"ask 列表穷举"，而这些显然没被覆盖：

```
find . -delete
git clean -fdx
python -c "import shutil;shutil.rmtree('.')"
truncate -s 0 file
git push --force
npm publish
```

也就是说：**默认放行 + 黑名单兜底**，而不是默认询问 + 白名单。对一个演示"最佳实践"的仓库，这恰好是最坏示范。`sandbox` 也完全没启用（见 P1-2）。

### P1-2 文档讲了 40+ 个 sandbox 参数，自身 `settings.json` 里没有任何 sandbox 键【实测】

- `best-practice/claude-settings.md:482-548` 有完整 sandbox 章节；
- `.claude/settings.json` 中 `sandbox` 出现次数：**0**。

这不矛盾（示例仓库不需要沙箱），但**读者会误以为"照抄 settings.json 就获得了最佳实践"**，而事实是连最基本的 `sandbox.enabled` 都没开。文档与示例之间缺少一句显式说明。

### P1-3 hook 事件数量三处口径不一致

| 位置 | 说法 |
|---|---|
| `CLAUDE.md:43` | "…（列出 30 个）… (**33 events total**)" |
| `.claude/settings.json` | 实际配置 **30** 个事件 |
| `.claude/hooks/HOOKS-README.md:4` | "Official **30** Hooks" |

`CLAUDE.md` 列了 30 个却说 33 个，且配置里也没有 `DirectoryAdded`（它列在 CLAUDE.md 里但 settings.json 未配）。**同一仓库内三个数字，两个是 30、一个是 33。**

### P2-1 自动压缩阈值与自己的建议冲突

- `.claude/settings.json:81`：`"CLAUDE_AUTOCOMPACT_PCT_OVERRIDE": "80"`；
- `CLAUDE.md:98`："Perform manual `/compact` at ~50% context usage"；
- README tips（Context 节）引 Thariq："dumb zone ~40%… auto-compact 时模型处于最不聪明的位置"。

三者放在一起看：**配置把自动压缩推到 80%，而文档说 40% 就开始退化、50% 就该手动压**。作为演示可以理解（展示这个 env 怎么用），但没有任何注释说明"这不是推荐值"。

### P2-2 没有 CI，验证清单只能靠人触发

`.github/` 仅 `FUNDING.yml`。后果直接可见：
- §6 P0-1 的字段错误没被发现；
- §6 P2-4 的字段滞后没被发现；
- 无法校验 markdown 链接（README 有 116 个 X 链接 + 135 个官方链接，极易腐烂）。

作者已经有 `verification-checklist.md`（P6 模式）和 `changelog`，**缺的只是把它接进 CI**。这是一处"方法论比工程实现超前"的典型。

### P2-3 仓库卫生：78.8 MB 里大量二进制

| 类型 | 数量 | 说明 |
|---|---:|---|
| png | 132 | 截图为主，单张最大 1.2 MB |
| mp3 + wav | 90 | hooks 音效，wav 未压缩（单个最大 304 KB） |
| psd | 2 | `boris-slider.psd` 2.05 MB（源文件） |
| mov | 1 | `agent-creation.mov` 16.6 MB |

加上 `changelog/concepts/changelog.md` 单文件 1.2 MB、`README.md` 76 KB，克隆成本偏高。对文档仓库可接受，但不是好示范（应放 release/图床，或用 Git LFS）。

### P2-4 `best-practice/claude-subagents.md` 滞后于官方（字段缺口）

该文件标题写 "Frontmatter Fields (**16**)"，但官方当前表格有 19 个字段（含 `name`/`description`）。实测缺失：

| 官方字段 | 引入版本 | 仓库命中次数 |
|---|---|---:|
| `autoCompactWindow` | v2.1.296 | 0 |
| `omitClaudeMd` | v2.1.271 | 0 |
| `experimental.cacheTtl` | v2.1.248 | 0 |

而 `claude-settings.md` 已经收录到 v2.1.224 的 `sandbox.credentials`，说明**仓库并非整体陈旧，而是各文档更新不同步**。这正是 P6 的 `cross-file` / `field-level` 检查该抓、但没 CI 去跑的问题。

### P3-1 个人彩蛋混入配置

`settings.json:55-79` 的 `spinnerVerbs` 是 8 条 "Admiring Shayan's code / Copying Shayan's genius / Praising Shayan's repo"，`spinnerTipsOverride` 是 "This is shayan custom tip#1/#2"，`statusLine` 是固定 echo。作为功能演示没问题，但和"最佳实践模板"的定位混在一起，容易让读者误以为是推荐配置。

### P3-2 README 的营销密度

76 KB / 480 行里，`STARTUPS / BUSINESSES`（"Claude 替代了 Greptile/CodeRabbit/Devin…"）、`SUBSCRIBE`、`Sponsor My Work`、`Billion-Dollar Questions`（留邮箱）占了约 1/4。内容与推广混排，检索时要跳过。

### 风险汇总

| 级别 | 项 | 影响 |
|---|---|---|
| **P0** | `allowedTools` 11 处失效 | 复制即得到无约束 agent |
| **P1** | `Bash(*)` 默认放行 | 黑名单漏一条即静默执行 |
| **P1** | 文档讲沙箱但自身未启用 | 读者误判"照抄即安全" |
| **P1** | hook 事件 30/30/33 三口径 | 无法据此核对完整性 |
| **P2** | autocompact 80% vs 建议 40–50% | 配置与建议互相打脸 |
| **P2** | 无 CI | 已知错误无法被自动发现 |
| **P2** | 78.8 MB 二进制 + 1.2 MB changelog | 克隆/检索成本 |
| **P2** | subagents 文档缺 3 个官方字段 | 索引不完整 |
| **P3** | 个人彩蛋、营销混排 | 干扰阅读 |

---

## 7. 对 yy（MyGo + MAF-Go）的借鉴

按"投入产出"排序，前三条建议直接落地：

### 7.1 立刻可用：执行契约模板（P2 模式）

yy 的子 agent / workflow prompt 目前没有"禁止越权"的硬约束。可直接套用：

```
## Execution Contract (non-negotiable)
You MUST complete this task by <单一手段>. You are forbidden from:
- <替代手段 1>
- <替代手段 2>
If you cannot <单一手段>, stop and report the error. Do not improvise.
```

再加 fail-closed 守卫（"若返回不含 X，禁止进入下一步"）。成本几乎为零，收益是"agent 不再绕开你设计的路径"。

### 7.2 立刻可用：规则按路径懒加载（P4 模式）

yy 现在把规范一次性塞进系统提示。改成：

```yaml
---
paths: ["internal/app/**"]
---
```

只在 agent 触碰匹配文件时注入。对 yy 这种"一个大包 2 万行"的代码库，这能直接减少每轮固定 token。

### 7.3 中期：把"验证清单"接进 CI（P6 + P2-2 的反面教训）

这个仓库已经把"文档核对"拆成 5 级深度（exists / presence / content-match / field-level / cross-file），但**没有 CI 执行**，于是 `allowedTools` 和三个缺失字段都活了下来。

yy 的做法应该是：
1. 写 `archtest`（包行数、依赖方向、审批覆盖率）；
2. 写 `configtest`（用 schema 校验 agent/skill frontmatter，未知字段直接 fail）；
3. 两者都进 CI，PR 不过不让合。

**核心教训不是"要写清单"，而是"清单不跑等于没有"。**

### 7.4 中期：三段式分层（P1 模式）

把 yy 的"对话循环"拆成：Command（交互/编排）/ Agent（单一职责取数）/ Skill（产出物生成）。好处是每一段可单独测试——目前 `internal/app` 22k 行就是因为决策、执行、渲染混在一起。

### 7.5 可选：事件总线式 hooks（P5 模式）

yy 若要加生命周期钩子，学它的"一张表 + 一个分发器"，而不是"每个事件一个脚本"。`once` / `async` / `statusMessage` / `if` 这四个选项也值得照搬（分别解决：只跑一次、不阻塞、有反馈、条件触发）。

### 7.6 反面清单（不要学）

| 不要学 | 原因 |
|---|---|
| `Bash(*)` + 黑名单 | 默认放行，漏一条就是洞 |
| 用无效字段名 | 静默失效，无报错 |
| 文档讲沙箱、示例不开 | 读者会误判安全性 |
| 个人彩蛋写进共享配置 | 团队会困惑 |
| 把 psd/mov/wav 提交进 git | 克隆成本 |
| 用 commit 数证明活跃 | 87% 是自动化 |

---

## 8. 未验证项

| # | 未验证 | 原因 | 影响 |
|---|---|---|---|
| 1 | `allowedTools` 是否被 Claude Code 当作历史别名兼容 | 本机未装 Claude Code，无法实跑；官方文档明确"未识别字段静默忽略" | 若兼容则 P0 降级为 P2；建议用 `claude --debug` + `does not recognize or apply` 实测 |
| 2 | 30 vs 33 事件哪个是当前真实数量 | 未抓官方 hooks 页面逐条比对 | 只确认"仓库内三处不一致"这一事实 |
| 3 | `reports/` 里 37%/24%/85%/72–90% 四个数字 | 未复现实验 | 只能标注为"作者自述" |
| 4 | 84 条 tips 是否逐条准确 | 只抽读 Context/Planning 两节 | 个别转述可能有偏差 |
| 5 | presentation HTML 能否直接打开 | 未在浏览器验证 | 不影响结论 |
| 6 | video-studio 依赖与可运行性 | 未执行 `npm install` / build | 未验证 |
| 7 | star/fork 的时效 | GitHub API 快照（2026-12-17） | 数字会变 |
| 8 | `best-practice` 其余 6 篇与官方的一致性 | 只抽检 settings / sandbox / subagents | 可能存在更多字段漂移 |

---

## 附录 A：证据索引

| 结论 | 证据 |
|---|---|
| 仓库定位与体量 | 顶层 466 文件 / 78.78 MB / 124 md（本机统计） |
| star/fork/许可 | GitHub API `repos/shanraisshan/claude-code-best-practice` |
| 贡献者与自动化 | `git shortlog -sn --all`：Claude 2368 / Shayan 861 / Claude Routine 666 |
| 提交类型 87% 元数据 | `git log --format=%s` 前缀统计 |
| 每文件单独提交 | `CLAUDE.md:110-119` |
| hook 33 vs 30 | `CLAUDE.md:43`、`HOOKS-README.md:4`、`settings.json`（30 个事件键） |
| `tools` 是官方字段 | code.claude.com/docs/en/sub-agents frontmatter reference |
| `allowedTools` 11 处 | 各 agent 文件第 4/6 行（见 §6 表） |
| 唯一正确样本 | `development-workflows/rpi/.claude/agents/time-agent.md:4`（`tools:`） |
| `Bash(*)` | `.claude/settings.json:7`；ask 列表 30-52 行 |
| sandbox 未启用 | `settings.json` 中 `sandbox` 命中 0 |
| sandbox 文档密度 | `best-practice/claude-settings.md:482-548` |
| autocompact 80% | `.claude/settings.json:81`；对照 `CLAUDE.md:98` |
| 无 CI | `.github/` 仅 `FUNDING.yml` |
| subagents 字段缺口 | `claude-subagents.md:17` "Frontmatter Fields (16)"；`autoCompactWindow`/`omitClaudeMd`/`experimental` 命中 0 |
| verification checklist 5 级 | `changelog/best-practice/claude-subagents/verification-checklist.md:5-13` |
| weather 契约与 fail-closed | `.claude/commands/weather-orchestrator.md:13-22, 37` |
| rules 懒加载 | `.claude/rules/presentation.md:1-5`、`markdown-docs.md:1-5` |

## 附录 B：复现命令

```powershell
$p="D:\github\claude-code-best-practice"

# 规模与构成
(Get-ChildItem $p -Recurse -File -Force | ? { $_.FullName -notmatch '\\\.git\\' }).Count
git -C $p shortlog -sn --all
git -C $p log --format='%s' | % { if($_ -match '^(\w+)(\(|:)'){$matches[1]}else{'other'} } | Group-Object | Sort-Object Count -Desc

# 字段错误取证
Get-ChildItem $p -Recurse -Filter *.md | ? { $_.FullName -match '\\agents\\' } |
  % { $m=Select-String $_.FullName -Pattern '^allowedTools:'; if($m){ "$($_.Name):$($m.LineNumber)" } }

# 配置面
Select-String "$p\.claude\settings.json" -Pattern 'Bash\(\*\)|sandbox|AUTOCOMPACT'

# 字段缺口
foreach($k in @('autoCompactWindow','omitClaudeMd','experimental')){
  "$k = " + (Select-String "$p\best-practice\claude-subagents.md" -Pattern $k -SimpleMatch | Measure-Object).Count
}
```