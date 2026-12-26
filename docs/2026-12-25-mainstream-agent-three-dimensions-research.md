# 主流 Agent 三维度横向调研报告

- **调研日期**：2026-12-25
- **调研对象**：WorkBuddy、QwenWork（阿里千问办公）、Claude Code、Google Antigravity（“反重力”）、OpenAI Codex、Pi（badlogic `pi-mono`）
- **调研问题**：
  1. **配置自知与代改**：Agent 是否知道设置中的配置项？用户问“如何设置快捷键 / 如何启用工具”时能否准确回答？能否直接帮用户改配置？
  2. **资料库读取与使用**：Agent 能否读取资料库/知识库文档？通过什么机制检索、引用与解析 PDF/Office 等文件？
  3. **定时任务与唤醒能力**：Agent 如何创建定时任务？定时任务能否唤醒当前会话或启动新会话？电脑睡眠、关机或退出应用后还能否执行？
- **资料依据**：以各产品官方文档、官方仓库 README/源码说明为主；Antigravity Sidecar 内部落盘细节辅以公开技术核对文章，并在正文标注置信边界。`yy` 对照基线来自本仓库当前工作区源码只读核查。
- **重要前提**：同一产品的不同形态（CLI / 桌面 App / Web 云端）在配置写入权限和定时调度能力上差异极大，不能混为一谈。

---

## 一、执行摘要

1. **配置自知与代改**
   - 行业主流不是把整本说明书塞进系统提示词，而是采用两种轻量机制：**系统提示词内嵌官方文档路径索引 + 强制先读后答**（Pi），或**内置专用文档问答子代理 / 斜杠命令**（Claude Code 的 `claude-code-guide`、Antigravity 的 `/antigravity-guide` 与 `/agy-customizations`）。
   - 支持深度自定义快捷键的产品（Claude Code、Antigravity、Codex、Pi）全部将快捷键存放在**纯文本 JSON/TOML 配置并支持热重载**，使 Agent 能通过文件工具直接代改并立即生效。
   - 但在**权限档位与自动化启用**上，行业普遍设置人工红线：Codex 沙箱将 `.codex` 配置目录设为只读以防自我提权；Antigravity 严禁 Agent 自行启用 Automation；WorkBuddy Code 明确 AI 无法替用户选择权限档。

2. **资料库读取与使用**
   - 分化为两条清晰路线：
     - **办公型（WorkBuddy、QwenWork）**：建设云端资料空间/个人网盘，由云端服务解析 PDF/Office/音视频，提供“添加到对话”“`@` 引用”“从资料空间选择”等**显式上下文注入**入口，外部知识（钉钉知识库、腾讯文档等）走 OAuth 授权的连接器/MCP。
     - **编程型（Claude Code、Antigravity、Codex、Pi）**：**几乎都不内置传统向量 RAG 资料库**，而是用分层指令文件（`CLAUDE.md` / `AGENTS.md`）+ Skills 渐进式披露（先元数据、按需读全文）+ MCP 外部知识源 + 本地文件工具/`@` 附件替代。

3. **定时任务与“唤醒”能力**
   - “唤醒”在主流产品中被严格拆为三层，**没有任何纯本地方案能在电脑关机或睡眠时真正自唤醒**：
     - **会话内定时器**（Claude Code `/loop` 与 `Cron*` 工具、Antigravity CLI `/schedule`）：保留当前对话上下文，唤醒当前回合，但宿主进程/会话关闭即失效。
     - **本地后台调度**（WorkBuddy 本地任务、QwenWork 桌面版、Claude Code Desktop 任务、Codex 桌面 Scheduled tasks、Antigravity App Automation）：要求应用运行且机器处于唤醒状态；各家配套“防休眠/保持唤醒/开机自启”开关，错过补跑策略不一。
     - **云端无人值守调度**（WorkBuddy 云端任务、QwenWork Web 版、Claude Code Cloud `/schedule`、Codex Cloud）：关机、退出登录也能运行，但默认在云端沙箱执行，**不能直接访问用户本机文件与本地登录态**。
   - 开源/极简路线（Pi）核心不内置 cron，由 OS `cron` / 任务计划程序调用无头模式 `pi -p`，或第三方扩展基于系统 `crontab` 实现免常驻守护进程的调度。

---

## 二、产品形态界定

| 调研对象 | 本报告覆盖的具体形态 | 容易混淆的边界 |
|---|---|---|
| **WorkBuddy** | 桌面办公版（本地/项目/云端定时任务、云端资料库）与 WorkBuddy Code（IDE/编程版自动化） | Code 版自动化要求保持应用运行；办公版另有云端沙箱任务 |
| **QwenWork** | 阿里千问办公的 **Web 云端版** 与 **桌面客户端版**，以及企业托管智能体配置 | 不是 Qwen Code CLI；Web 端与桌面客户端的定时任务和会话**相互独立、暂不同步** |
| **Claude Code** | CLI（`/loop`、`Cron*`、`keybindings.json`）、Desktop 定时任务、Cloud 排程任务（`/schedule`） | `/loop` 只在当前会话内循环，不等于云端或系统级 cron |
| **Google Antigravity** | Antigravity App / Web（`/automation` 后台排程）与 `agy` CLI（`/schedule` 会话内定时器） | **CLI 不运行 Sidecar 后台任务**；`/schedule` 与 `/automation` 是两套机制 |
| **OpenAI Codex** | CLI / IDE 扩展（共享 `config.toml`）、ChatGPT/Codex 桌面应用（Scheduled tasks）、Codex Cloud | 本地计划任务依赖桌面 App 与本机项目路径；Cloud 任务在已发布的云环境中执行 |
| **Pi** | badlogic（Mario Zechner）的开源终端编程 Agent（`pi-mono` 仓库 `packages/coding-agent`） | 不是 Inflection 的消费级聊天助手 Pi；核心无内置 MCP 与 cron |

---

## 三、维度 1：配置自知与代改能力对比

### 3.1 横向对比表

| 产品 | 快捷键自定义能力 | 模型如何知道配置方法（自知机制） | 模型能否直接代改配置 | 配置保护与权限红线 |
|---|---|---|---|---|
| **WorkBuddy** | 桌面办公版支持发送消息快捷键等有限选项及快捷键设置页；Code 版沿用编辑器快捷键体系 | 官方文档、内置技能与工具描述；设置索引主要服务 UI 搜索跳转 | **部分可改**：MCP JSON、技能文件、规则文件可直接写；通用设置开关与快捷键主要仍需用户在 UI 操作 | 连接器独立 OAuth 授权；敏感写入需明确指令确认 |
| **QwenWork** | 官方快捷键表为固定组合（如 `Ctrl+,`、`Ctrl+N`），未提供录制式自定义 | 托管智能体在控制台集中管理模型、系统提示词、内置工具、MCP 与技能 | **不能代改客户端 UI 设置**；可在对话中调用已授权连接器与技能 | 新增 MCP 工具**默认关闭需手动开启**；技能需显式绑定，不自动加入所有 Agent |
| **Claude Code** | **支持**：`~/.claude/keybindings.json`，按 context 绑定动作、支持组合键（chords）、设为 `null` 解绑，**热加载无需重启**；`Ctrl+C`/`Ctrl+D` 等少数键保留 | **内置 `claude-code-guide` 子代理**（默认使用 Haiku 以降低成本）专门回答 Claude Code 功能与配置问题；另有 `/config` 与 `WebFetch` | **可直接改**：`settings.json`、`keybindings.json`、MCP 配置均可用编辑工具修改，多数热生效 | 权限 `allow / ask / deny` 规则；企业托管 `managed-settings.json` 优先级最高；`bypassPermissions` 等高危模式不可由项目配置层擅自开启 |
| **Antigravity** | **支持**：CLI 为 `~/.gemini/antigravity-cli/keybindings.json`（设 `[]` 解绑），`/keybindings` 交互式编辑器并高亮冲突；App 在 Settings > Shortcuts | **双内置入口**：`/antigravity-guide`（向 Antigravity Guide 子代理提问，查官方文档作答）与 `/agy-customizations`（别名 `/customize`，加载参考文档创建/修复 rules、skills、hooks、MCP） | **可直接改**：CLI `settings.json`、全局/项目 `mcp_config.json`、`keybindings.json` 均可写；`--settings` 支持仅当前会话临时覆盖不落盘 | 分层权限规则如 `command(...)`、`mcp(...)`；项目级配置需信任工作区；**严禁 Agent 自行启用自动化任务** |
| **Codex** | **支持**：`config.toml` 的 `[tui.keymap]`（如 `[tui.keymap.composer] submit = ["enter","ctrl-m"]`，空数组解绑）；IDE 层另走 VS Code 快捷键 | 分层 `config.toml` 配置文档 + `/status`、`/debug-config` 查看生效配置层 + Skills 渐进式披露 | **受限代改**：工作区内 `.codex/` 在沙箱 `:workspace` 配置集中**默认只读**；用户级 `~/.codex/config.toml` 位于工作区外，写入需提权审批；CLI 可用 `-c` 或 `--enable` 临时覆盖 | OS 级沙箱将 `.codex`、`.git`、`.agents` 设为只读，防止 Agent 篡改自身审批/沙箱规则；管理员 `requirements.toml` 强制约束 |
| **Pi** | **高度支持**：`~/.pi/agent/keybindings.json` 以动作 ID 映射任意修饰键组合或 `"none"` 禁用默认键，修改后自动重载 | **系统提示词直接内嵌官方文档绝对路径清单**（`docs/keybindings.md`、`docs/settings.md`、`docs/extensions.md` 等），明确指示模型“遇到相关问题先 `read` 文档和示例，不要瞎猜（do not guess）” | **最直接**：`~/.pi/agent/settings.json`（全局）与 `.pi/settings.json`（项目覆盖，深合并）是普通 JSON，模型用内置 `edit` 工具即可修改自身配置与快捷键；扩展可调用 `pi.setActiveTools()` 动态启停工具 | 核心无内置权限弹窗，直接以启动用户权限运行（官方建议容器化/沙箱化）；项目 `.pi` 设置需信任后才加载 |

### 3.2 工具启用的认知差异

“启用工具”在各产品中指向不同机制，模型能否答对取决于工具描述是否说清了边界：

- **WorkBuddy**：区分内置能力、技能（Skills）与连接器（MCP/CLI）。连接器需用户在连接器管理中启用并完成 OAuth 授权；已连接的外部工具通过 `ToolSearch` 按需发现和加载，而非一次性全部塞进上下文。
- **QwenWork**：托管智能体的内置工具（`read`、`glob`、`grep`、`write`、`edit`、`bash`、`web_fetch`、`web_search`、`question`）在控制台勾选；MCP 服务接入后**新增工具默认关闭，必须按需手动开启**；技能通过 `SKILL.md` 或 ZIP 上传绑定（控制台页面有数量上限），也不自动下发到所有 Agent。
- **Claude Code / Codex / Antigravity**：内置工具由权限模式（如 plan / accept-edits / auto / bypass）与 `permissions` 规则共同决定可用性；外部工具主要通过 MCP Server 接入。MCP 服务器配置可直接写入 JSON/TOML 配置文件，但新服务器的信任与授权仍需用户确认。
- **Pi**：内置工具极简，仅有 `read`、`write`、`edit`、`bash`（可通过 `--tools` / `--exclude-tools` 过滤）。扩展（Extensions）是启停和新增工具的核心手段，TypeScript 扩展可注册工具并动态调用 `pi.setActiveTools()` 调整当前激活的工具集。

---

## 四、维度 2：资料库与知识库读取能力对比

### 4.1 横向对比表

| 产品 | 内置资料库形态 | 文档解析深度 | Agent 取用资料的路径 | 跨会话/跨任务复用 |
|---|---|---|---|---|
| **WorkBuddy** | **云端资料库**（个人空间 / 团队空间），支持上传文档、表格、图片、音视频、网页链接，或添加外部链接 | 由云端资料库管线解析 PDF/Word/PPT/Excel 等多格式内容 | ① 资料库右上角**“添加到对话”**显式加入当前任务上下文；② 输入框 `@` 引用；③ 开启“Agent 全应用检索”后跨资料库、腾讯文档、会议、网盘检索；外部连接器按需 `ToolSearch` | 云端空间跨设备、跨任务共享；Agent 产出可存回资料库或发布为 `workbuddy.link` 网页 |
| **QwenWork** | **个人网盘 / 资料空间**（云端文件树）+ **钉钉文档/知识库连接器**；桌面版可直接读本地磁盘 | 支持 Word/Excel/PPT/PDF/HTML/图片/音视频，结合多模态与长上下文做扫描件和表格提取；Office 文档支持在线编辑并自动存回 | ① 输入框 `+` →“从资料空间选择”显式附加到当前消息；② 桌面端直接按本地路径读取；③ 钉钉知识库/文档通过授权连接器读取 | 网盘跨端共享；Agent 生成的成果文件自动归入网盘指定工作目录 |
| **Claude Code** | **无内置云端资料库 / 向量 RAG**。依赖 `CLAUDE.md` 分层注入 + 自动记忆 `MEMORY.md` + Skills + `@文件` 引用 | 本地 `Read` 工具支持读取 PDF 与图片（受模型多模态能力约束）；Office 文档通常借助脚本转换或 MCP | 文件工具直接搜索/读取工作区与 `--add-dir` 目录；企业知识库、Confluence、网盘等通过 **MCP 连接器**接入（可提供 tools 与 resources） | 规则与记忆跨会话持久化；原始知识本体保存在文件系统或外部 MCP 服务中 |
| **Antigravity** | **无独立“资料库”标签页**，以 Rules（`AGENTS.md` / `GEMINI.md` / `.agents/rules`）+ Skills + MCP 为主 | 支持上传 PDF、Office、图片、音频、代码、zip 等附件；可通过插件连接 **Google Drive** 文件/文件夹 | 附件显式注入 + Rules 自动注入（与 Skills 分开的 token 预算约束）+ MCP 工具检索；`/learn` 可将本次会话中的纠正提炼为持久 rule/skill（需用户预览审核） | Rules/Skills/记忆持久化；云端知识依赖 MCP 或 Google Drive 插件 |
| **Codex** | **无内置云端资料库 / 向量 RAG**。采用分层 `AGENTS.md`（全局 `~/.codex/AGENTS.md`、仓库根目录、子目录及 `AGENTS.override.md`）+ Skills | 本地文件由读取工具或脚本处理；插件/Skills 可声明外部 MCP 依赖访问文档系统 | `AGENTS.md` 按目录层级自动注入（`project_doc_max_bytes` 默认限制大小）；Skills 先只注入 `name/description`，选中后才读 `SKILL.md` 与 references；外部知识库走 MCP / Plugins | 指令与技能文件跨会话复用；知识本体依赖代码仓库或外部连接器 |
| **Pi** | **无内置资料库/RAG，核心也不内置 MCP**（需第三方扩展实现） | `read` 工具支持文本和图片；PDF/Office 需通过 `bash` 调用外部解析工具或安装扩展 | ① `AGENTS.md` / `CLAUDE.md`（`~/.pi/agent/`、父目录、当前目录）自动注入；② Skills 遵循 Agent Skills 标准渐进式加载，`disable-model-invocation: true` 可限制仅手动 `/skill:name` 触发；③ 输入框 `@path` 模糊搜索附加文件；④ Prompt Templates（`/name` 展开模板） | 纯文件化存储（`.pi/` 与 `~/.pi/agent/`）；用户可自行编写扩展接入向量库或 RAG |

### 4.2 两条技术路线的取舍

- **办公路线（云端解析 + 显式注入）**解决了 PDF/Office/扫描件的解析难题，也避免模型盲目全库检索带来的上下文污染。代价是依赖云端服务与账号体系，文档需要上传到空间或由连接器拉取。
- **编程路线（指令文件 + Skills + MCP）**不追求“万物皆入库检索”，而是把稳定约束写进自动注入的 `AGENTS.md`/`CLAUDE.md`，把复杂流程与参考资料放进 Skills 按需加载，把实时/外部知识交给 MCP。其优势是透明、可 Git 版本管理、token 开销可控；短板是对非结构化二进制文档（未解析的 PDF/Word）不如云端资料库开箱即用。

---

## 五、维度 3：定时任务创建与唤醒能力对比

### 5.1 横向对比表

| 产品 | 创建方式 | 调度层级与运行机制 | 睡眠 / 关机 / 关闭应用后能否执行 | 错过补跑与权限安全设计 |
|---|---|---|---|---|
| **WorkBuddy** | 手动表单 + **“从任务新建”/对话描述让 AI 创建**（预填“帮我创建一个定时任务：”）+ 模板；支持间隔/单次/每天/每周/每双周/每月/每年，可推送企业微信 | **本地、项目、云端三种并存**：云端任务在云端沙箱执行 | 本地任务：需应用运行、系统未睡眠（提供“允许锁屏运行”“运行时防止系统休眠”“开机自启”，但不阻止主动关机或合盖睡眠）；**云端任务不受影响**，但不能直接访问本机文件 | WorkBuddy Code 中 AI 可发起创建但**无法替用户选择权限档**，需用户首次运行前检查权限；云端任务结果留在任务会话或按配置外发 |
| **QwenWork** | ① 页面表单；② **自然语言对话创建（生成任务卡片供检查修改）**，桌面端支持“把刚才这件事改成每天…”固化对话逻辑；③ 模板；支持自定义周期表达式与时区 | **Web 云端调度**与**桌面本地调度**分离，每次运行新建独立会话（不自动继承日常对话上下文），结果可推送钉钉 | **Web 端**：关机、关闭浏览器、退出登录均不影响；**桌面端**：电脑睡眠/关机时不触发 | 桌面端明确**错过不自动补跑**（记录标为“未执行”，可手动“立即运行”），官方建议开启“保持系统唤醒”；外发结果需提前授权连接器 |
| **Claude Code** | 对话直接要求 AI 调用 `CronCreate` / `CronList` / `CronDelete` 工具；`/loop` 设置循环；`/schedule` 或 Desktop UI 创建云端/桌面任务 | **三层**：① 会话内 `/loop` + Cron 工具（最小间隔 1 分钟，7 天过期，`CLAUDE_CODE_DISABLE_CRON=1` 可禁用）；② **Desktop 定时任务**（本机执行，最小 1 分钟起，支持独立 Git worktree）；③ **Cloud routines**（最小间隔 1 小时，可结合 API/GitHub 事件触发） | 会话内：终端关闭即停；Desktop：应用需开启且机器唤醒；**Cloud：关机也运行**（在云端克隆仓库，不能直接读本机文件） | Desktop 有补跑窗口机制；`/loop` 支持 `--resume` 恢复未过期任务；Channels 可将 CI 失败等外部事件推入会话 |
| **Antigravity** | `/schedule <when> <task>`（会话内定时器）与 `/automation`（对话式向导创建后台周期任务），或在 Automations 面板操作 | **双轨**：① `/schedule` 使用 `schedule` 工具（倒计时或 5 段 Cron，支持条件与最大迭代次数），存活于当前会话；② `/automation` 落盘 Sidecar 配置（如 `~/.gemini/config/sidecars/<id>/`），由 App 后台 Sidecar 引擎拉起新会话。**CLI 不运行 Sidecars** | `/schedule`：关会话即停；本地 Automation：需电脑开机、未睡眠且 **Antigravity App 在线**（提供 Keep computer awake 等开关）；Web 云端自动化在云端执行 | **最严格的启用红线**：新建任务默认处于 `Paused`；创建流程包含一次 Test Run，把所需最小权限写入授权配置；**Agent 严禁自行将任务改为启用**，必须由用户在 Automations Dashboard 手动开启；未预授权的命令/网络/MCP 在无人值守时一律拒绝 |
| **Codex** | 对话中直接说“什么时候做什么”（可指定回到当前聊天或新建独立任务）；侧边栏 **Scheduled** 面板管理；支持自定义周期与 `$skill-name` 调用 | ① **桌面应用本地 Scheduled tasks**：可选本地项目或独立 Git worktree（隔离未提交改动），也可在既有对话内调度以复用上下文；② **Codex Cloud**：在云端已发布的环境中运行 | 本地任务：**电脑须开机、桌面 App 须运行、项目路径须在磁盘可访问**；“Keep awake / Prevent sleep”只能防闲置睡眠，**不能阻止笔记本合盖睡眠**；Codex Cloud 任务不受本机睡眠影响 | 无人值守运行采用严格受限的审批与沙箱策略（如非交互模式下 `approval_policy = "never"`），写工作区外或联网默认失败，需通过 rules/白名单预先放行 |
| **Pi** | **核心无内置 cron 工具**。三条路径：① 第三方包如 `agents-cron`（`pi install npm:agents-cron`）；② OS `cron` / Windows 任务计划程序直接调 `pi -p "prompt"` 或 `--mode json`；③ 自写扩展用定时器配合 `pi.sendMessage()` 注入消息触发回合 | `agents-cron` 将任务存为本地 Markdown 文件，注册**系统 `crontab`** 触发 `pi -p`，**无常驻后台守护进程**；扩展内定时器则依赖当前进程存活 | 系统 cron + `pi -p`：**不需要 Pi 进程常驻**，Pi 关闭也能跑；但 OS 本身仍需处于运行状态（睡眠时系统 cron 默认也不触发）；会话内扩展定时器要求进程存活 | `agents-cron` 通过 `AGENTS_CRON_TASK_SESSION` 环境标记标识任务会话，防止定时任务内部再次递归创建定时任务 |

> **置信说明（Antigravity Sidecar）**：`/antigravity-guide`、`/agy-customizations`、`/keybindings`、`/schedule` 及 `keybindings.json` 路径已由 Antigravity 官方 CLI 文档核实；`/automation` 的 `sidecar.json` 落盘路径、`Paused` 默认态与“Agent 不得自行启用”的规则来自官方文档衍生说明及多篇公开核对资料，具体字段可能随版本演进调整，落地借鉴时应以其设计原则（试跑收集最小权限 + 人工启用）为主。

---

## 六、逐产品机制要点

### 6.1 WorkBuddy

- **配置自知与代改**
  - 桌面办公版提供系统设置、发送消息快捷键、快捷键页及“允许锁屏运行”“运行时防止系统休眠”“开机自启”“自动安装可信技能”等选项。
  - 通用 UI 设置没有开放成任意可写的模型工具；模型可代写的是规则文件、技能包以及 MCP 配置（JSON），连接器的账号授权必须用户在 OAuth 页面完成。
- **资料库**
  - 核心交互是“显式上下文管理”：用户在资料库选择文件点“添加到对话”，或在对话中 `@` 引用，也可在设置中开启 Agent 全应用检索。
  - 资料库同时是成果沉淀出口：生成文档、表格或 HTML 页面后可保存回资料库或发布为在线链接。
- **定时任务**
  - 支持间隔、单次、每天、每周、每双周、每月、每年，并可配置完成后推送企业微信（推送仅作通知，不等于把结果写回原聊天上下文）。
  - 云端沙箱任务解决了“关机也跑”的刚需，但代价是脱离本机文件系统与本地桌面环境。

### 6.2 QwenWork（千问办公）

- **配置自知与代改**
  - 快捷键以固定快捷键表为主。企业托管场景下，Agent 的配置（模型、提示词、工具、MCP、技能）集中在管理控制台，客户端对话中的模型不负责修改宿主设置。
  - 工具侧的安全收敛非常明确：MCP 新增工具默认关闭；技能绑定与自动批准重复工具操作均为显式开关。
- **资料库**
  - 个人网盘/资料空间与对话强绑定：用户从资料空间勾选文件附加到消息，Agent 产出自动写回网盘目录。
  - 依托阿里生态，钉钉文档与钉钉知识库主要通过连接器授权读取。
- **定时任务**
  - 对话创建体验突出：模型把用户自然语言整理成一张可检查、可修改的定时任务卡片，确认后生效。
  - 桌面端可以把当前已经跑通的一段对话逻辑“固化”为周期任务，降低 Prompt 编写门槛。
  - 明确告知用户“桌面任务错过不补跑”以及“Web 与桌面任务互不同步”，减少预期落差。

### 6.3 Claude Code

- **配置自知与代改**
  - `claude-code-guide` 子代理是行业标杆做法：将产品使用问题路由到隔离上下文，使用低成本模型检索官方文档后作答，既不占用主会话上下文，也不依赖主模型训练记忆。
  - `settings.json`（用户 `~/.claude/settings.json`、项目 `.claude/settings.json`、本地 `.claude/settings.local.json`）与 `keybindings.json` 支持模型编辑并热加载；权限规则决定模型执行命令和改文件是否需要用户批准。
- **资料库**
  - 不维护私有向量库，靠 `CLAUDE.md` 分层、`@` 文件引用、原生 `Read`（PDF/图片）、Skills 与 MCP 组合。
- **定时任务**
  - 把“定时”拆解为清晰的三层产品矩阵：会话内 cron（`/loop`、`Cron*`）、本机桌面后台任务（支持 worktree 隔离）、云端例程（`/schedule` Cloud routines），并在官方文档中给出最小间隔、存活条件和补跑规则的显式对比。

### 6.4 Google Antigravity

- **配置自知与代改**
  - 把“解释产品怎么用”（`/antigravity-guide`）与“帮你写自定义扩展”（`/agy-customizations` / `/customize`）分开。后者专门指导模型创建或修复 rules、skills、plugins、hooks、MCP 配置。
  - `/learn` 提供经验固化：把用户在本次会话里纠正 Agent 的内容整理成 rule/skill 草案，经用户预览后落盘。
  - `--settings` 支持会话级临时覆盖配置而不污染全局 `settings.json`。
- **资料库**
  - 附件支持 PDF、Office、图片、音频、zip 及 Google Drive 内容；Rules 与 Skills 的注入预算分开管理，防止长期规则膨胀挤占上下文。
- **定时任务**
  - 明确区分 `/schedule`（会话内倒计时/Cron 唤醒当前 Agent）和 `/automation`（跨会话的后台周期任务）。
  - 安全设计最值得借鉴：**AI 负责起草配置和试跑（Test Run），试跑过程中收集实际用到的最小工具/命令权限，最终启用开关严格留给人类在 Dashboard 操作**；无人值守运行时未预授权操作默认拒绝。

### 6.5 OpenAI Codex

- **配置自知与代改**
  - 配置层清晰：`~/.codex/config.toml`、项目 `.codex/config.toml`、profile 配置及 CLI `-c key=value` 临时覆盖；CLI、IDE 扩展与桌面应用共享底层配置概念。
  - `[tui.keymap]` 允许按作用域（如 `composer`）定制键位。
  - 沙箱把 `.codex` 列为只读保护目录，直接回应了“Agent 修改自己的配置文件来绕过审批”的安全风险。
- **资料库**
  - `AGENTS.md` 支持 `AGENTS.override.md` 覆盖与 `project_doc_fallback_filenames`、`project_doc_max_bytes` 配置。
  - Skills 遵循渐进式披露：`SKILL.md` 元数据常驻，正文与 references/scripts 按需读取，可通过 `$skill-name` 显式调用。
- **定时任务**
  - 本地 Scheduled tasks 支持在**既有对话内**按分钟级间隔跟进（复用上下文），也支持每次拉起新任务并在独立 Git worktree 中执行（避免污染用户未提交的工作区改动）。
  - 对笔记本合盖睡眠、App 未运行、项目目录不可用等边界在文档中说明清晰；跨关机运行交由 Codex Cloud。

### 6.6 Pi（badlogic `pi-mono`）

- **配置自知与代改**
  - 极简哲学：内置工具只有 `read`、`write`、`edit`、`bash` 四个，但系统提示词（`src/core/system-prompt.ts` 的 Documentation 段）列出了安装包内 README 与各主题文档的**绝对路径**（并适配 npm 全局安装、pnpm、Bun、独立二进制等不同分发路径），要求模型回答扩展、主题、技能、快捷键、设置、模型配置等问题时先读文档，不要凭记忆猜测。
  - 因为 `settings.json` 与 `keybindings.json` 就在 `~/.pi/agent/` 下且支持热重载，模型直接用 `edit` 工具就能完成“查文档 → 改快捷键 → 立即生效”的完整闭环。
- **资料库**
  - 零内置 RAG 和 MCP，完全依靠文件系统（`AGENTS.md`、Skills、`@path` 附件、Prompt Templates）与可编程的扩展系统。
- **定时任务**
  - 核心不做调度器，但 `pi -p`（非交互 print 模式）、`-c`（继续会话）、`--mode json`（结构化事件流）和扩展 API `pi.sendMessage()`（空闲时立即触发回合、流式中排队）为外部调度器提供了完备接口。第三方 `agents-cron` 证明：无需守护进程，借用操作系统 `crontab` 即可实现“Pi 关闭也能定时拉起”。

---

## 七、行业共性规律

1. **配置自知的标准范式是“索引/子代理 + 按需读取”**
   - 主系统提示词只放简短的路由信息（文档路径清单或“咨询 guide 子代理”），详细说明书放在文档文件里供模型用 `read` 按需加载。这比把几千行设置说明常驻上下文更省 token，也更不容易过时。
2. **“能代写普通配置”与“不能自我提权”并存**
   - 普通外观/快捷键/MCP 配置开放纯文本热重载，让 Agent 可以直接代劳。
   - 权限模式、沙箱边界、自动化启用开关设置硬红线：Codex 沙箱目录只读、Antigravity 人工启用 Automation、WorkBuddy Code 权限档由人选。行业共识是 **“AI 起草 → 试跑验证 → 最小权限预授权 → 人类扳下开关”**。
3. **资料库的本质差异在“解析管线”和“注入时机”，而非向量数据库**
   - PDF/Office 解析属于重工程与基础设施，办公产品将其放在云端管线统一处理。
   - 注入时机上，各产品都倾向给用户保留显式控制权（`@`、添加到对话、从网盘选择），再用按需检索作为补充，避免无差别 RAG 污染上下文。
4. **定时任务的核心难点是上下文自包含与权限预授权**
   - 持久后台任务每次触发通常拉起**全新无记忆会话**（QwenWork、Antigravity Sidecar）或在隔离 worktree 中执行（Codex、Claude Code Desktop）。这要求任务 Prompt 自包含，或显式读取落盘状态文件，不能写“继续刚才说的那个任务”。
   - 无人值守时不能弹窗等人点“允许”，因此必须在创建阶段确定沙箱级别和预授权白名单。

---

## 八、对 `yy` 的对照分析与改进建议

### 8.1 `yy` 当前基线（源码核查结论）

| 维度 | `yy` 当前实现 | 代码位置 |
|---|---|---|
| 系统提示词 | 极精简（约 15 行），不含设置项、快捷键、斜杠命令说明；`<context>` 仅注入环境、`AGENTS.md`、技能索引、记忆索引和 MCP 服务器名 | `internal/prompt/yy.md`、`internal/prompt/prompt.go` |
| 设置索引 | 有设置搜索索引，但仅供 UI 跳转，模型不可见 | `internal/app/settingsindex.go` |
| 快捷键配置 | `shortcuts.send`（`enter`/`ctrl+enter`）与 `shortcuts.voice`（3 个固定档位）受限，其余 14 项快捷键可自定义或设 `none`/`off`/`disabled` | `internal/app/shortcuts.go` |
| 配置写保护 | 文件工具禁读写 `~/.yy/**`（`floor-yy-data` 沙箱规则）；shell 禁写 `config.json`/`schedules.json`（`ProtectedConfigWrite` 红线），`schedules.json` 有 `seal` 签名校验 | `internal/policy/configwrite.go`、`internal/sandbox/ruletables.go` |
| 工具启用 | 仅 `core` 组默认开启，`library`/`browser`/`desktop` 默认关闭；`request_tools` **只解锁 MCP 组**；`/tools on` 实为把工具**限制**为基础 5 工具 | `internal/toolsurface/groups.go` |
| 资料库 | `library` 工具组默认关闭；文件存于 `<工作区>/.yy/library`（单文件默认上限 `4 MiB`），二进制文件正文只写占位符 `[binary file ...]`，不解析 PDF/DOCX | `internal/app/librarytools.go`、`internal/library/fetch.go` |
| 定时任务 | 仅 `/schedule` 或 UI 创建，支持 `Every`/`Daily`；进程退出不能自唤醒，关机期间漏跑在下次启动时补跑一次；支持 `yy -p` 无头模式 | `internal/app/schedules.go`、`internal/app/schedulesfile.go`、`internal/app/headless.go` |

### 8.2 差距与建议（按优先级）

#### P0：低成本消除“模型胡说配置与工具”的问题（不改安全红线）

1. **注入精简的“配置与工具边界说明”而非整本手册**
   - 借鉴 Pi 的文档索引思路，在 `yy.md` 或 `<context>` 增加一小段稳定说明（控制在 30~50 行）：列出设置分类、快捷键特殊取值（`shortcuts.send` / `shortcuts.voice` 与其他 14 项的区别）、`/schedule` 支持的周期与“不能唤醒关机电脑”的事实，以及配置详情文件或只读查询入口的位置。
2. **增加只读自查工具（如 `get_settings`）**
   - 让模型能查询当前生效的快捷键、已开启/未开启的内置工具组、MCP 连接状态，而不是只能让用户去 UI 里看或者凭路径猜。
3. **修正工具启用的语义误导**
   - 在 `request_tools` 的描述和系统提示词中明确写出：“仅解锁已配置的 MCP 工具组；不能开启 `library`/`browser` 等默认关闭的内置工具组；`/tools on` 是限制为基础工具而非开启全部工具”。把内置工具组开关、MCP 解锁、扩展安装三者的差异讲清楚（对齐 QwenWork/Antigravity 的分类透明度）。

#### P1：在保留 `ProtectedConfigWrite` 红线的前提下实现“受控代改”

1. **不要放开 `~/.yy` 文件写权限，改用受控后端工具**
   - Codex 将 `.codex` 设只读证明了“防止模型直接改配置文件给自己放权”的必要性。`yy` 可新增 `update_settings` 工具，由 Go 后端统一执行：schema 校验 → 快捷键冲突检测 → 配置写回与签名 → 热更新通知。
   - 借鉴 Antigravity 和 WorkBuddy 的权限分层：外观、发送键、普通快捷键可允许模型直接代改（可带一次确认）；**沙箱级别、权限模式、自动批准类设置拒绝由模型工具修改或强制要求人工确认**。
2. **定时任务补齐“AI 起草 + 预授权 + 人工启用”闭环**
   - 扩展 `/schedule`（或新增调度工具）支持自然语言解析、Cron 表达式与时区，保留现有 `seal` 签名落盘机制。
   - 借鉴 Antigravity：模型可创建任务草案和指定所需最小工具权限，但首次启用需用户确认；无人值守运行时未授权的高危操作按策略拒绝而非无限挂起。
   - 增加 **Prompt 自包含检查**：拦截“继续刚才的任务”这类依赖临时对话上下文且无落盘引用的指令，提示改写为自包含描述。

#### P2：资料库补齐解析能力与显式引用入口

1. **消除“存了二进制却只给占位符、模型假装读过”的虚假能力**
   - 短期：在 `library` 工具描述与系统提示词中说明该组默认关闭、如何开启、支持什么格式；读取到二进制占位符时要求模型明确告知用户“该文件未解析正文”，禁止假装已阅读。
   - 中期：为 PDF/DOCX 增加本地解析管线（文本提取优先，扫描件走多模态读取或明确提示不支持 OCR），或允许通过外部脚本/转换工具提取正文后再入库。
2. **提供显式上下文注入入口**
   - 借鉴 WorkBuddy 的“添加到对话”和 `@` 引用，让用户能把 `.yy/library` 中的指定文档直接附加到当前会话，而不是完全依赖关键词 `library_search` 碰运气。
3. **如实分层告知定时任务的“唤醒”边界**
   - 保留并宣传 `yy` 现有“下次启动补跑一次”的优势（优于 QwenWork 桌面版的错过不补），同时在创建界面和模型回答中明示：本地调度需进程运行 + 系统唤醒（可引导开启开机自启/防休眠）；若需关机可跑，引导用户使用外部 OS 任务计划程序调用 `yy -p`，或未来提供云端执行环境。

---

## 九、主要参考来源

### WorkBuddy
- 资料库：https://www.workbuddy.cn/docs/workbuddy/From-Beginner-to-Expert-Guide/Function-Description/Library
- 连接器：https://www.workbuddy.cn/docs/workbuddy/From-Beginner-to-Expert-Guide/Function-Description/Connector
- 定时任务（桌面办公版）：https://copilot.tencent.com/docs/workbuddy/From-Beginner-to-Expert-Guide/Function-Description/Automation-Guide
- 自动化（WorkBuddy Code）：https://www.workbuddy.cn/docs/ide/User-guide/Automation
- 系统设置：https://www.workbuddy.ai/docs/zh/workbuddy/From-Beginner-to-Expert-Guide/Function-Description/System-Settings
- 设置说明（备用文档站）：https://copilot.tencent.com/docs/workbuddy/From-Beginner-to-Expert-Guide/Function-Description/Setting

### QwenWork（千问办公）
- 产品简介：https://www.alibabacloud.com/help/zh/qwenwork/qwenwork-intro
- 系统设置：https://help.aliyun.com/zh/qwenwork/system-settings
- 定时任务（Web 云端）：https://www.alibabacloud.com/help/zh/qwenwork/scheduled-tasks-web
- 定时任务（桌面本地）：https://www.alibabacloud.com/help/tc/qwenwork/qwenwork-scheduled-tasks-desktop
- 托管智能体配置：https://help.aliyun.com/zh/qwenwork/cn-enterprise-managed-agent
- 常见问题（Web 与桌面任务独立性）：https://help.aliyun.com/zh/qwenwork/faq

### Claude Code
- 设置文件：https://code.claude.com/docs/en/settings
- 快捷键自定义：https://code.claude.com/docs/en/keybindings
- 子代理（含 `claude-code-guide`）：https://code.claude.com/docs/en/sub-agents
- 定时与循环任务：https://code.claude.com/docs/zh-TW/scheduled-tasks

### Google Antigravity
- 文档总站：https://antigravity.google/docs
- CLI 参考（`/antigravity-guide`、`/agy-customizations`、`/keybindings`、`--settings` 等）：https://antigravity.google/docs/cli/reference
- 产品页：https://www.antigravity.google/product/antigravity-2
- 注：`/automation` Sidecar 内部字段另参考了公开 Sidecar 配置解析资料，已在第 5.1 节单独标注置信边界。

### OpenAI Codex
- 最佳实践与配置自定义：https://developers.openai.com/codex/learn/best-practices
- 自定义概览：https://developers.openai.com/codex/customization/overview
- `AGENTS.md` 配置：https://developers.openai.com/codex/agent-configuration/agents-md
- 计划任务（Automations / Scheduled tasks）：https://developers.openai.com/codex/automations
- 权限配置：https://developers.openai.com/codex/permissions
- Cloud 环境：https://developers.openai.com/codex/environments/cloud-environments
- 沙箱设计（`.codex` 只读保护）：https://openai.com/zh-Hant-HK/index/inside-the-codex-sandbox

### Pi
- `pi-mono` 仓库 `packages/coding-agent` 官方 README 与内置文档（`docs/settings.md`、`docs/keybindings.md`、`docs/skills.md`、`docs/extensions.md`、`src/core/system-prompt.ts`）
- 第三方包 `agents-cron`（npm：`agents-cron`）公开说明
