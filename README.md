# yy

<img src="internal/app/resources/icon.png" width="88" alt="yy">

**一个用 Go 写的 Windows 桌面 Agent。** 原生 UI（[mygo](https://github.com/egoist/mygo) 自绘，不是 WebView），
对话与工具调用由 [Microsoft Agent Framework for Go](https://github.com/microsoft/agent-framework-go) 驱动，
模型走任意 OpenAI 兼容接口；也可以不开窗口，用 `yy -p` 在命令行里问一次。

![yy 主界面：左侧会话列表，中间对话与文件改动，右侧产物预览](assets/screenshot.png)

## 下载与安装

从 [Releases](https://github.com/hg-hyy/y-y/releases) 下载最新版本：

| 方式 | 文件 | 说明 |
|---|---|---|
| 安装包（推荐） | `yy-setup-<版本>-amd64.exe` | 装到本机，支持应用内自动更新（设置 › 通用 › 更新） |
| 免安装版 | `yy-<版本>-windows-amd64-portable.zip` | 解压即用，只要 `yy.exe` 一个文件 |
| 一行命令 | `install.ps1` | `irm https://github.com/hg-hyy/y-y/releases/latest/download/install.ps1 \| iex` |
| 更新归档 | `yy-<版本>-windows-amd64.tar.gz`、`update-windows-amd64.json` | 供应用内自动更新使用，一般无需手动下载 |

运行要求 Windows 10/11 x64，网页面板依赖系统 WebView2（Win11 自带）；终端库 `ghostty-vt.dll` 已内嵌进 `yy.exe`，
免安装版不需要任何附带文件。`SHA256SUMS` 可校验下载完整性，更新包另有 Ed25519 签名（公钥在 `mygo.json`）。
安装包与免安装版是同一个 `yy.exe`：自动更新按安装目录原地替换，免安装版建议手动下载新版本替换。

## 快速开始

1. 启动 yy，点侧栏底部的 yy 图标 → **设置 › 模型**，填写 Base URL、API key 与 Model（任意 OpenAI 兼容端点，
   如 `https://api.deepseek.com/v1` + `deepseek-chat`）。新增模型弹窗提供 7 个服务商预设（OpenAI / DeepSeek / Qwen /
   Kimi / GLM / SiliconFlow / OpenRouter），「测试连接」请求 `<Base URL>/models` 并报告可用模型数或打码后的错误。
2. 点会话栏 `PROJECTS` 右侧的 `+` 选择项目文件夹并确认信任。没有项目时，每个新聊天在首次发送消息时于
   `%USERPROFILE%\.yy\workspaces\<日期>-<标题>-<短id>` 得到自己的目录，聊天产生的文件互不混在一起；
   旧聊天仍在 `%USERPROFILE%\.yy\workspace`。聊天右键菜单可「打开工作目录」「复制路径」，聊天头部显示当前目录（点击打开），
   删除聊天时含文件的目录保留并提示路径；设置 › 通用 › 外观 的「每个聊天独立工作目录」关闭后新聊天回退共享根目录（默认开启）。
3. 输入问题，`Enter` 发送。生成的文件以产物卡片显示在回答下方，网页 / SVG 在右侧面板 Artifacts 页签的不受信任预览里打开，图片 / 文件在编辑器打开。

首次运行也可以用环境变量给初值：`OPENAI_BASE_URL`、`OPENAI_API_KEY`、`OPENAI_MODEL`。

## 功能

| 模块 | 能力 |
|---|---|
| 对话 | 流式 Markdown、步骤与耗时、可停止、运行中发送自动排队为下一轮（队列卡片可展开折叠，支持插话 / 编辑 / 删除）、产物卡片、每轮 meter（上下文 / token / 成本 / 耗时 / 工具 已用/上限） |
| 上下文 | 输入框底部上下文看板（分项占比、压缩开关与 50–95% 阈值滑杆）；超水位自动摘要较早历史，`compaction.tiers` 默认启用 50/70/90% 三层压缩（剪枝 → 摘要 → 硬收敛）；摘要分七段并保留归档指针；模型报出最大上下文长度时按学到的真实窗口收紧阈值；点开图例分项可看只读明细（系统提示词、工具与 schema、窗口内消息、压缩摘要、`<context>` 组成、MCP 与技能），消息明细里的压缩摘要可点「编辑摘要」修改正文；`/compact` 手动压缩 |
| 工具 | 默认只挂核心组（文件读写改、shell 与后台任务、ripgrep、网页抓取与搜索、算术、时间、`ask_user`）；浏览器、桌面、记忆、远端、脚本、安装、调研、资料库与 MCP 按组开关（见下表） |
| 护栏 | 每轮工具预算默认 60 次（可选 30 / 60 / 120 / 不限，随上下文或成本占用从 70% 起收紧到 10 次；耗尽时回复下方提供「继续」开始新一轮）、同参同结果熔断、只读工具退避重试、副作用账本防重放、单轮费用上限、输出截断自动续写、要求改完代码先跑验证命令、bash 超长输出保尾截断、同命令退出码不一致标注疑似 flaky |
| 审批与红线 | `auto` / `ask`（默认）/ `unsafe` 三种模式；审批可本会话记住或始终允许（带理由拒绝、回执、风险与依据）；四层路径规则表；112 条红线硬拒；`CONFIG_TAMPER` / `SECRET_EXFIL` 防篡改与外泄 |
| 界面 | 深色 / 浅色 / 跟随系统；中文 / English；可拖宽的会话栏与右侧面板（Web page / Files / Editor / Changes / Artifacts / Terminal）；全局快捷键；托盘与系统通知 |
| 扩展 | Skills（`SKILL.md`）、自定义命令、MCP（按组解锁与网关）、`@` 引用工作区文件、粘贴图片、语音输入（录音中实时转写） |
| 其他入口 | Headless `yy -p`（含 `--json` NDJSON）、`yy mcp` / `yy skill` CLI、`yy mcp serve`、只读 `yy eval` |

### 工具一览

工具按组挂载，组表是唯一真源（`internal/toolsurface`，完整清单见 [`docs/generated/facts.md`](docs/generated/facts.md#tools)）。
**核心组始终开启**，其余各组默认关闭，在 设置 › 模型 › 工具（或 `config.json` 的 `tools.<组>`）打开后生效：

| 组（开关） | 工具 | 说明 |
|---|---|---|
| 核心（始终开启） | `read_file` `write_file` `edit_file` `bash` `open_artifact` `calculate` `rg` `search_chats` `fetch_url` `web_search` `now` `ask_user` `bash_async` `task_status` `task_stop` | 文件读写改限制在工作区内（`workspace_write` 默认）；`rg` 调本机 ripgrep；`open_artifact` 在右侧预览面板打开产物；`search_chats` 跨会话搜索历史聊天与归档；`bash_async` 后台运行、结束落盘并通知；`fetch_url` 抓整页（遵守 robots.txt），`web_search` 查 DuckDuckGo，两者同受 `tools.web` 控制；`ask_user` 弹窗提问（选项说明、悬停预览、推荐标记、多选） |
| 浏览器（`tools.browser`） | `browser_open` `browser_snapshot` `browser_screenshot` `browser_click` `browser_type` `browser_eval` | 驱动右侧面板的 WebView2（同一页面同一标签），截图作为图片交给模型 |
| 桌面（`tools.desktop`，仅 Windows） | `desktop_screenshot` `desktop_windows` `desktop_focus` `desktop_mouse` `desktop_keyboard` `desktop_uia` `desktop_window` `desktop_clipboard` `desktop_procs` | 截屏、列窗口、置前、鼠标键盘、UIA 控件树、窗口控制、剪贴板、进程；每次都审批且不可记住；`Ctrl+Alt+Esc` 急停 |
| 记忆（`tools.memory`，兼容旧 `memory.enabled`） | `memory_read` `memory_search` `memory_list` `memory_write` `memory_delete` `worklog_search` `worklog_read` `worklog_write` | 长期记忆（`~/.yy/memories/`，global + project 两个作用域）与工作记忆；写全局作用域在任何模式都询问 |
| 远端（`tools.remote`） | `ssh` `ssh_file` | 密钥 / ssh-agent、`~/.ssh/config` 别名、`known_hosts` 校验；`ssh_file` 走 SFTP `read` / `write` / `list`，每次新建连接且不可记住 |
| 脚本（`tools.script`） | `run_script` | goja 只读 JS（`read` / `search` / `fetch` / `store` / `load` / `print`），把多次小调用折成一次，中间内容不进会话 |
| 安装（`tools.install`） | `skill_install` `mcp_add` | 安装 Skill、写入 MCP 配置（每次都审批且不可记住；`unsafe` 与 `/plan` 下不挂载） |
| 调研（`tools.research`） | `research` `fanout` | 只读研究子代理：`research` 单问题（独立上下文，只回 ≤8000 字符报告）；`fanout` 并行 1–3 个互不依赖的问题（各支独立预算与超时，单项 90 s、整体 200 s，合并正文 ≤12000 字符）。每次都审批且不可记住 |
| 资料库（`tools.library`） | `library_add` `library_search` `library_open` `library_index` | 本地资料库（`<工作区>/.yy/library/`）：存 URL 或工作区文件、全词搜索、带行号读取、重建索引；`library_add` / `library_index` 需审批且不可记住 |
| MCP 网关（随 `mcp.mount_tools`） | `request_tools` | 按组解锁 `mcp__<server>__<tool>`（单 server 工具数超过 `gateway_threshold`（默认 15）改为 `list_tools` / `call_tool` 网关）；`enabled=false` 的 server 不挂载、也不进 `<mcp>` 上下文 |
| Skills provider（`skills.provider`） | `load_skill` `read_skill_resource` `run_skill_script` | 开启后由框架提供：加载技能与执行技能脚本（`run_skill_script` 按外部工具审批且不可记住） |

- `tools.web=false` 只关闭 `fetch_url` / `web_search`；浏览器工具是独立组（`tools.browser`），不受它影响。
- `/plan`、`/grill-me` 按只读工具集裁剪挂载；`/tools off` 与 `unsafe` 只挂基础工具（`read_file` `write_file` `edit_file` `bash` `rg`）。
- 旧版本写下的 `config.json` 没有 `tools.migrated` 标记时，首次启动迁到默认核心面并提示一次；要用的组到 设置 › 模型 › 工具 重新打开即可。

### 审批、沙箱与红线

- **模式**：`auto` 只对危险调用与外部工具询问；`ask`（默认）工作区只读放行，写文件 / 执行命令 / 联网 / 截屏 / 外部工具先询问；`unsafe` 全部放行（红线与 `meta` 除外，仅会话级、不落盘）。
- **记住**：审批弹窗可选「本会话记住这类调用」，或从「更多审批选项」点「始终允许这类调用」（写入带签名的规则文件，跨会话生效）；动态执行 / 远端 / 桌面 / 安装 / 研究 / MCP 类工具（`run_script`、`browser_eval`、`ssh_file`、`desktop_*`、`skill_install`、`mcp_add`、`request_tools`、`research`、`fanout`、`library_add`、`library_index`、`mcp__*` 等）每次都询问且不可记住。
- **路径规则表**：`floor`（内置、不可放宽）→ 用户 `%USERPROFILE%\.yy\sandbox_rules.json` → `preset` → 默认，按路径 × read/write/delete 裁决；用户规则一条路径同时设三档，从上到下首条命中、新规则置顶，带 yy 签名，可在设置 › 安全 管理并预览裁决结果。
- **红线**：112 条在所有模式下硬拒（不弹窗、不可批准、工具不执行）；`CONFIG_TAMPER` 拒绝 shell 改写 `~/.yy` 配置，`SECRET_EXFIL` 拒绝把凭据发往网络。外挂面同样过红线：`mcp__*` 先解包网关与 compact 参数再判定，`bash` 里 `dbx` / `playwright-cli` / `agent-desktop` 的只读子命令放行、敏感子命令在 `unsafe` 之外询问、`dbx --allow-dangerous-sql` 硬拒。
- **改动预览**：审批弹窗在回答前显示 `edit_file` / `write_file` 的改动行（`-` 删除、`+` 新增，脱敏、展平制表符、截到 96 字符、最多 8 行），目标文件已存在时提示会先存入文件历史（`/undo` 可恢复）；删除类命令逐行列出删除目标。
- **批量删除确认**：一条 shell 命令会删除 50 个及以上已有文件时，即使 `auto` 也弹审批（`unsafe` 不询问，红线仍先拒绝）。
- **回收站式删除**：纯删除命令（`rm`、`del`、`rd`、`Remove-Item` 等，只含已知删除开关与字面工作区路径）把目标移入 `<工作区>/.yy/trash/<时间戳>/` 并写清单，`/trash [list|restore <id|latest>|empty]` 查看、恢复或清空；含管道、重定向、通配符、变量、命令替换或目标越界的命令整体不接管、交回 shell。回收站是执行面增强，不构成隔离边界，`.yy/trash` 不进快照与 `/undo`。
- **项目级忽略文件**：工作区根的 `.yyignore`（`.gitignore` 子集）把额外路径排除在只读遍历之外（快照、差异、`/undo`、`rg`、`@` 列表）；它**不是安全边界**，点名时仍可读写执行。
- **脱敏与信任目录**：审批标签不显示输入文本与凭据；未信任目录不读 `AGENTS.md`、不加载项目 skills 与 `.yy/commands`、不注入长期记忆。
- 完整安全边界（shell 无沙箱、审批不是隔离边界、明文数据）见 [`docs/security.md`](docs/security.md)。

### 长期记忆与定时任务

- **长期记忆**：`%USERPROFILE%\.yy\memories\` 下 `global\` 与 `projects\<slug>-<sha8>\` 两个作用域，各一份 `MEMORY.md` 索引加若干笔记；首条消息与压缩摘要后注入索引，模型需要细节再读取。作用域按工作文件夹自动归属：绑定项目的聊天用项目目录，其余聊天用工作文件夹的 git 根（默认工作区自成一个 `workspace-<sha8>` 作用域，使用独立工作目录的聊天也归到这个作用域），同一工作区的多个聊天共享记忆。`/remember <内容> [global|project]` 与回复菜单「记住这条」不经过模型直接写入；设置 › 模型 › 长期记忆 列出各作用域笔记并可逐条「忘记」。模型漏写工作日志时，改过文件或调用 ≥2 次工具的回合在聊天空闲约 45 秒后由程序自动补一条（不额外调用模型）。
- **记忆规则层**：每条笔记带来源 `source`（`user` / `tool` / `assistant`），模型写入只能写 `assistant` 或 `tool`，永远不能覆盖 `source: user` 的笔记；笔记里的硬字面量（路径、端口、错误码、版本号等）必须出现在写入它的对话里，否则拒绝并指出缺失值；每次改写前先把旧版归档到 `_archive/versions/`；`<memory>` 只注入与当前消息相关的笔记。`/memory [list|forget|tidy]` 管理；记忆组默认关闭，在 设置 › 模型 › 工具 打开（`tools.memory`）。
- **定时任务**：`/schedule add every 30m|daily 09:00 [--same] <提示词>`，到点在项目里新建（或复用）聊天并发出提示词；排期存在 `%USERPROFILE%\.yy\schedules.json`（带签名），只在 yy 运行时触发。

### 界面与快捷键

- **布局**：左侧会话栏（`PROJECTS` / `CHATS`，可折叠、可拖宽 200–420）；中间对话流；右侧面板（Web page / Files / Editor / Changes / Artifacts / Terminal，可拖宽 320–720，`Ctrl+J` 开合）；设置面板两栏（General / Model / Security / Usage）。
- **输入框**：默认单行并随文本增高到最多八行，拖动上沿把手可在 32 DIP 到 min(320 DIP, 窗口高度 45%) 间调整高度，双击恢复自动增高；`↑` 回看最近 20 条已发送消息、`↓` 前进；每个聊天各自保留未发送的草稿；粘贴超过 1500 字的文本折叠为「已粘贴长文本 · N 字」胶囊；语音输入在录音期间约每 1.2 秒实时转写写入输入框，停止后用最终结果替换。运行中且输入框没有待发内容（草稿、折叠长文、附件皆空）时发送键显示为停止，一旦有内容就显示为发送，点击把消息排入队列（450 毫秒内忽略对停止的点击，避免双击误停本轮）；停止（按钮、`Esc` 或 `/stop`）只结束当前一轮，队列继续。
- **任务队列**：运行中发送的消息排入队列，在本轮结束后作为新的一轮发送（新卡片、新预算、回答归属正确）；输入框上方的队列卡片显示计数标题与每条状态，点击展开或折叠，每条可「插话」（注入当前轮，在下一个模型调用边界生效；本轮先结束则自动降级为下一轮任务）、「编辑」（移出队列并回填输入框：草稿为空直接填入，非空时空行追加到末尾，不覆盖）或删除；队列仅保存在内存中，不跨重启。
- **对话流**：向上离开末尾时底部浮出向下箭头按钮回到最新消息；消息中超出气泡宽度的连续串（密钥、长 URL、无空格路径）在任意字符处断行；运行中压缩完成后上下文计量立即刷新为压缩后的计数。
- **变更与 diff**：文件调用的步骤下方直接显示内联 diff（行号与语法着色、保留前后 2 行、最多 20 行 / 360 px），点击一行把 `> 路径:行号 文本` 引用追加到输入框；回复下方的变更清单按类型标签（代码 / 测试 / mock / 生成 / 文档 / 其他）列出本轮改动，点击打开该文件的 diff。
- **审批回执与依据**：每次回答在工具调用步骤下方留一行回执（`✓ 已允许 · 等待 N 秒 · 仅本次 / 本会话内记住 / 已始终允许 / 已在手机端处理`，或 `⊘ 已拒绝 · 理由`）；弹窗顶部显示风险等级与询问依据；带理由拒绝的原话随拒绝回给模型并记入 `approvals.json`。
- **问答（ask_user）**：选项可为对象（`label`、`description`、`preview`、`recommended`），默认单选、`multi_select` 多选；`Later` 折叠保留草稿；停止或超时后草稿回到输入框；回答后显示问答总结卡。
- **回复链接与产物**：回复里指向工作区文件的行内代码 / 链接点击在侧面板打开，指向文件夹的点击直接弹出系统文件管理器（右键可「在面板中显示」「复制路径」）；产物卡片与文件链接菜单同样可「打开文件夹」；HTML / SVG 在独立的 Artifacts 页签以 `yyart://` + `Untrusted` WebView + CSP 打开，调不到 Go 方法、不能联网、不能跨源导航。
- **全局快捷键**：`Ctrl+Alt+Space` 显示/隐藏窗口、`Ctrl+Alt+N` 新建聊天、`Ctrl+Shift+Space` 语音输入、`Ctrl+Alt+Esc` 急停；发送键与语音键在设置 › 通用 选择。
- **终端**：右侧面板 Terminal 标签，ConPTY 本机 shell 与 SSH 标签（多标签、跟随会话目录、自动选 Nerd Font）；由你手动操作，不经 Agent 审批，也不在文件沙箱内。
- 窗口后台或最小化时，回复完成 / 等待审批 / `ask_user` 提问发系统通知；关闭窗口留在托盘，单实例。
- **手机远程接管（Android）**：设置 › 安全 › 信任与记录 ›「远程接管」默认关闭；启用并保存后在监听地址上提供服务（默认 `127.0.0.1:8765` 仅本机，非环回需 TLS，未填证书自动生成自签），卡片显示 6 位配对码、地址与证书指纹。手机端是 `mobile/` 下的原生 Android 应用「yy 远程」。

### 手机远程接管与外网访问

- **构建**：`build-mobile.cmd`（先跑 `mobile` 测试，再 `go tool mygo build -platform android/arm64 mobile` 并复制到 `dist/yy-remote-<版本>-android-arm64.apk`；`-universal` 全 ABI，`-all` 两个都打，`-notest` 跳过测试）。
- **同 Wi-Fi**：桌面「远程接管」监听地址改成局域网 IP 或 `0.0.0.0:8765` 并用卡片按钮放行 8765 防火墙；手机配对页填桌面地址与 6 位配对码，核对证书指纹；之后启动自动按保存的地址与指纹重连。
- **外网**：三种方案——Tailscale 直连（推荐，电脑和手机登录同一 tailnet，桌面监听填 `100.x.y.z:8765`，不经中继）、Cloudflare Tunnel + 本机 `yyrelay`（零公网 IP，反代目标是中继 8787 而不是桌面 8765）、自建 VPS 中继。完整步骤、协议 `yy-relay/1`、错误码与安全模型见 [`docs/remote-relay.md`](docs/remote-relay.md)，安全边界见 [`docs/security.md`](docs/security.md) §8.1。

## 命令

输入框输入 `/` 弹出候选菜单（技能与自定义命令在前），`↑`/`↓` 选择，`Tab`/`Enter` 补全。

自定义命令是 `.yy/commands/*.md`（用户级 `~/.yy/commands` 或项目级 `<工作区>/.yy/commands`，目录受信任时读取）：front matter 的 `description` 显示在 `/` 菜单，正文是发给模型的提示词，`$ARGUMENTS` 替换为命令后的参数。本仓库自带四个示例：`/wbs`、`/retro`、`/adversarial-review`、`/newcomer-review`。空状态的三张能力卡下有三枚命令胶囊（`/grill-me`、`/plan`、`/handover`），点击只填入输入框；工作文件夹里有 `handover.md` 时，空状态还显示交接文档卡片（「带入本次对话」填入 `@handover.md`、「打开」在面板渲染、「忽略」隐藏该版本直到文件更新）。

| 命令 | 作用 |
|---|---|
| `/new` `/clear` `/resume [name\|id]` `/fork` `/rename <name>` | 会话：新建 / 清空 / 继续 / 分叉 / 重命名 |
| `/undo` `/rewind-files` | 撤销上一轮文件改动（优先每轮目录快照，退回文件留底） |
| `/trash [list\|restore <id\|latest>\|empty]` | 查看 `.yy/trash` 回收站、恢复或清空 |
| `/diff` `/export` | 列出本会话文件改动与快照 / 导出 Markdown |
| `/handover` | 生成交接文档 `handover.md`（一次模型调用整理为五段：Objective / Important Details / Work State / Next Move / Relevant Files，附会话事实；写盘前脱敏，缺小节或失败不覆盖已有文件；有任务运行、侧栏聊天、未设密钥或空聊天时拒绝）；聊天使用独立工作目录时同一份内容也写到共享根目录 `%USERPROFILE%\.yy\workspace\handover.md` |
| `/review [risk\|tests\|simplify] [关注点]` | 只读代码审查：在主聊天空闲时打开（或复用）只读侧栏对话发送审查提示，不改文件不跑命令 |
| `/recap` | 本地会话回顾：提问与回复数、首个与最近问题、本聊天改动的文件；不调用模型 |
| `/side [问题\|off]` | 只读侧栏对话：带当前聊天的简报，独立会话、不进聊天列表、只读工具、5 分钟墙钟、关闭或下次启动即删 |
| `/worktree [分支名 [基线]\|off [--force]\|list]` | 独立 git 工作树：在项目的新分支上建树（默认从 `HEAD` 切出）；`off` 前检查未合并提交与未提交改动，`off --force` 才丢弃；yy 不负责合并 |
| `/context` `/compact` | 上下文占比与用量 / 手动摘要压缩（摘要可在上下文弹窗的消息明细里编辑） |
| `/model [name]` | 查看或切换模型（切换后上下文重开；运行中排队到当前回合结束后生效） |
| `/skills` `/init` `/mcp` | 列出技能 / 生成项目 `AGENTS.md` / 列出 MCP server |
| `/memory [list\|forget\|tidy] [global\|project]` | 查看、删除、整理长期记忆 |
| `/remember <内容> [global\|project]` | 不经过模型，直接把一段话记入长期记忆（拒绝疑似密钥） |
| `/schedule [list\|add\|remove\|on\|off\|run]` | 定时任务 |
| `/plan [on\|off]` | 只读规划模式：只挂只读工具，回合结束把计划写入 `.yy/plans/` 并显示计划卡片（「Approve and run」立即执行，「Keep planning」保持规划） |
| `/grill-me [on\|off\|主题]` | 追问模式：逐轮提问并附推荐答案，与 `/plan` 互斥 |
| `/unsafe [on\|off]` `/tools [on\|off]` | 会话级 unsafe / 只挂基础工具（互斥） |
| `/doctor` | 诊断：配置路径、模型、审批、沙箱、压缩、扩展、记忆、定时任务等 |
| `/stop` `/help` `/exit` | 停止当前运行 / 命令列表 / 退出 |

## Headless 与 CLI

```bash
yy -p "解释一下这个项目"          # 问一次，回答写到 stdout
yy -p - < prompt.txt             # 从 stdin 读 prompt
yy -c -p "继续刚才的话题"         # 续最近一个有 transcript 的会话
yy -p "列出文件" --json           # NDJSON：text / step / step_end / approval / result / error
```

退出码：`0` 成功；`1` 运行失败；`2` 用法错误或空 prompt。headless 下审批一律拒绝并记录。

```bash
yy mcp list|add|enable|disable|tools|call|remove     # 管理 stdio / HTTP MCP server
yy skill list|add|remove              # 安装本地文件夹或 git 仓库里的 Skill
yy mcp serve [--workspace <dir>]      # 反向把工作区工具以 MCP stdio 提供给其他客户端
yy eval [-cases dir] [-baseline f]    # 只读重放 golden 行为用例：JSON 报告写到 stdout，摘要写到 stderr
```

`yy eval` 与 `go test ./internal/app -run TestGoldenEval` 共用同一套脚本化运行器与 golden 用例，不写 baseline、不碰用户 profile；退出码：`0` 全部通过且无回归；`1` 有用例失败/回归；`2` 用法、加载或编码错误。

## 配置

数据目录在 `%USERPROFILE%\.yy\`（目录 0700、文件 0600）：

| 路径 | 内容 |
|---|---|
| `config.json` | 主配置（带 `.sig` 签名；未签名或被改动按默认读取） |
| `auth.json` | API key（DPAPI 加密，仅当前 Windows 账户可解） |
| `sessions/` | 会话 transcript、meta、journal、`outputs/`、`sideeffects.jsonl` |
| `memories/` `skills/` `commands/` `AGENTS.md` | 长期记忆、用户级技能、自定义命令、用户级指令 |
| `sandbox_rules.json` `standing_rules.json` `hooks.json` `schedules.json` | 路径规则 / 始终允许 / 生命周期 hooks / 定时任务（均带签名） |
| `approvals.json` `audit.jsonl` `logs/yy.log` | 审批记录 / 哈希链审计日志 / 运行日志 |
| `%LOCALAPPDATA%\yy\` | 签名密钥、审计密钥与锚点、锁文件、`natives/` 终端库缓存 |

`config.json` 主要字段（未写即默认）：

```json
{
  "provider": "openai",
  "api": "chat",
  "baseURL": "https://api.openai.com/v1",
  "model": "gpt-4.1-mini",
  "approval": "ask",
  "sandbox": "workspace_write",
  "language": "en",
  "theme": "system",
  "checkUpdates": true,
  "tools": { "web": true, "browser": false, "desktop": false, "memory": false, "remote": false, "script": false, "install": false, "research": false, "library": false, "max_calls_per_turn": 60, "migrated": true },
  "cost": { "max_per_turn_usd": 0 },
  "memory": { "enabled": true },
  "compaction": { "enabled": true, "percent": 75, "reserve_tokens": 0, "keep_recent_tokens": 20000 },
  "mcp": { "mount_tools": false, "gateway_threshold": 15 },
  "mcp_servers": {},
  "skills": { "provider": false },
  "shortcuts": { "send": "enter", "voice": "ctrl+shift+space" }
}
```

- `api`：`chat`（Chat Completions，默认）或 `responses`（Responses API）。
- `reply_style`：回复语气，可选 `cute` / `lively` / `strict`；只改语气，不改变结论、命令和路径的准确性。
- `checkUpdates`：启动时检查一次更新，默认开启。
- `compaction.percent` 有效范围 50–95；`compaction.tiers` 默认开启（50% 剪枝、70% 摘要、90% 硬收敛），设 `false` 回到单阈值摘要；阈值可用 `prune_percent` / `summary_percent` / `collapse_percent` 覆盖，`protect_turns` 指定剪枝时保留最近几轮（默认 2）；剪枝时被缩短的工具结果全文写入该聊天的 `outputs/pruned-<callID>.txt`。
- `retry_model`：主模型请求遇到瞬时失败时只把这一条请求用 `retry_model` 重发一次；未配置时同模型最多重试 4 次（优先按 `Retry-After` 封顶 30 秒，否则指数退避封顶 20 秒），配额 429、401/403 与规范错误对象的 4xx 不重试。
- `tools.max_turn_seconds`：单回合墙钟上限（秒，默认不设）；到点停止本回合，保留已完成工作并留下「已做 / 未做」小结。
- `tools.max_calls_per_turn`：每轮工具调用上限，默认 60；设置 › 模型页提供 30 / 60 / 120 / 不限（`-1`）四档，配置文件中可写任意正整数；`-1` 不按次数限制（仍受单轮费用上限、墙钟上限与循环守卫约束）；有效预算随上下文或成本占用从 70% 起收紧到 10 次；耗尽后回复下方提供「继续」按钮，点击开始新一轮并重新计算预算（不自动续跑）。
- `bash.cwd_tracking=true` 时同回合里 `cd` 的结果带到下一条命令（仅限工作区内），默认关。
- `tools.<组>`：可选工具组开关（`browser` / `desktop` / `memory` / `remote` / `script` / `install` / `research` / `library`），不写按默认关闭；核心组始终挂载；`desktop` 仅在 Windows 生效。
- `mcp.gateway_threshold`：单 server 工具数超过该值改用 `list_tools` / `call_tool` 网关；写 0 关闭网关。`mcp_servers.<name>.enabled=false` 关闭该 server（不挂载工具、不进 `<mcp>` 上下文）。
- 模型价格与上下文窗口内置在 `internal/models`，可用 `%USERPROFILE%\.yy\models.json` 覆盖；其余字段缺省值见 `internal/app/config.go` 等。

### 可选：RustXNG 自托管检索（外部 MCP，不内置）

想补充 `web_search` 时可自行安装 RustXNG（SearXNG 的 Rust 重写，自托管元搜索 + 网页抽取，AGPL-3.0-or-later，yy 不内置不打包），以常驻 MCP 接入：
`yy mcp add rustxng --persistent -- <rustxng.exe> mcp`，再在 设置 › 模型 打开 MCP 挂载。中文查询基本不可用、设了代理则页读失效，实测与注意事项见 [`docs/2026-12-20-rustxng-integration.md`](docs/2026-12-20-rustxng-integration.md)。

## 构建与测试

需要 Go 1.27+（mygo 要求 `go 1.27.3`）：

```bash
go run ./cmd/yy          # 直接运行（带控制台，方便看日志）
build.cmd                # 正式构建：go build -trimpath -ldflags "-s -w -H=windowsgui" -o yy.exe ./cmd/yy
release.cmd              # 一键发布：测试 → go tool mygo build → 打包 dist/（安装包 + 签名更新 + 免安装 zip）
build-mobile.cmd         # 手机端一键构建（见上）
go test ./... -count=1 -timeout 30m   # 全量测试（假 SSE，不调真实模型；本机约 10 分钟）
go test ./internal/archtest   # 架构门禁：文件 ≤500 行、包行数预算、依赖方向、docs 注册表、facts 一致
python scripts/verify_fast.py          # 快验证：gofmt、go vet ./...、架构门禁与改动包的测试
python scripts/verify_full.py          # 全验证：快验证 + go test ./... + mobile 测试与构建
python scripts/test_verify.py          # 上面两个脚本的自测
```

后续任何需求（含调研落地）必须先按 [`docs/product-discipline.md`](docs/product-discipline.md) 审计：是否导致产品目标漂移、是否带来安全风险；结论填进 PR 的 `Product discipline audit` 段。`-H=windowsgui` 让 exe 是 GUI 子系统，双击不弹控制台；headless 模式需要时附着父控制台，管道重定向仍可用。

- **CI**（`.github/workflows/ci.yml`）：windows-latest 上 `gofmt` / `go vet` / `go test ./...` / `-race ./internal/...` / `build.cmd`，ubuntu 上交叉编译；必需门禁作业 `Gates` 另跑 `internal/archtest`、`internal/eval`、`internal/approval`、`internal/toolsurface` 等，视觉基线只在手动触发时运行。
- **视觉基线**：`YY_GOLDEN=1 go test -run TestGolden ./internal/app`；重写基线用 `MYGO_UPDATE_GOLDEN=1`。
- **评测**：`internal/eval` 的 golden 行为用例，基线在 `internal/eval/testdata/baseline.json`；改提示词或增改用例后用 `YY_EVAL_UPDATE=1 go test ./internal/app -run '^TestGoldenEval$' -count=1` 刷新。
- **发布**：改 `mygo.json` 的 `version` 与 `CHANGELOG.md` 对应小节 → 推送 `main` 等 CI 绿 → 打 `v*` 标签触发 `release.yml`；细节见 [`docs/release.md`](docs/release.md)。

## 文档

| 文档 | 内容 |
|---|---|
| [`docs/README.md`](docs/README.md) | 文档总索引（机器可读注册表 `docs/registry.json`） |
| [`docs/security.md`](docs/security.md) | 安全模型与边界 |
| [`docs/remote-relay.md`](docs/remote-relay.md) | 盲中继 `yy-relay/1` 与三种外网接入方案 |
| [`docs/product-discipline.md`](docs/product-discipline.md) | 产品纪律：目标、漂移轴与需求准入审计 |
| [`docs/release.md`](docs/release.md) | 发布、签名与自动更新 |
| [`docs/handover.md`](docs/handover.md) | 交接日志 |

## 已知边界

- **shell 无沙箱**：`bash` 以当前用户权限运行；文件沙箱与路径规则只管文件工具（含 `run_script` 的读），审批与红线是防误操作，不是隔离边界。
- **回收站**：只接管纯删除命令的字面工作区路径；其余命令仍由 shell 直接执行；`.yy/trash` 不进快照与 `/undo`。
- **明文数据**：API key 经 DPAPI 加密，但 transcript、目录快照、导出与文件留底为明文。
- **模型接口**：OpenAI 兼容 Chat Completions / Responses API；Azure/Foundry、Anthropic 需另接 provider。
- **SSH / 桌面**：`ssh` 与 `ssh_file` 不支持密码交互与持久会话；`desktop_*` 只支持 Windows，批准后仍可能点到或输入到预期之外的窗口。
- **后台与定时任务**：只在 yy 进程运行时存在或触发；退出即停止全部后台任务，错过的定时点下次启动补跑一次。
- **浏览器工具**：只驱动右侧面板 WebView2（headless 不可用）；需要完整 Chromium 自动化时用外部 Playwright/CDP。
- 更多细节见 [`docs/security.md`](docs/security.md) 与 [`docs/handover.md`](docs/handover.md)。

## License

MIT — see [LICENSE](LICENSE). Third-party notices are in [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md).
