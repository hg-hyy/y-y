# yy

<img src="internal/app/resources/icon.png" width="88" alt="yy">

一个用 Go 写的桌面 Agent：窗口由 [mygo](https://github.com/egoist/mygo) 自己绘制（原生 UI，不是 WebView），
对话与工具调用由 [Microsoft Agent Framework for Go](https://github.com/microsoft/agent-framework-go) 驱动，
模型走任意 OpenAI 兼容接口。也可以不开窗口，用 `yy -p` 在命令行里问一次。

界面是深色单窗口、居中的对话流、底部圆角输入区；左边是可折叠、可拖宽的会话栏，
右边是可折叠的工具面板（网页 / 文件 / 编辑器 / 终端），中间分隔线可拖动。
窗口的位置与尺寸、两侧宽度、右侧面板打开的标签在重启后恢复；窗口若落在已断开的显示器上，会回到主屏居中。
侧栏底部单独一块固定区域放 yy 图标，点一下打开设置面板，不会被会话列表顶走。

![深色，一次完成的运行](screenshots/yy-dark-answer.png)

## 功能

- **对话**：流式 Markdown（标题、表格、代码块、引用、任务列表），步骤与耗时显示在回答上方；
  运行中显示当前命令与耗时；每轮 meter 显示上下文占比、token、成本与耗时；可停止、可中途补充指令。
  运行中发的消息进入输入框上方的排队列表（`Queued · sent with the next model call`），等 agent 下一次模型调用时带走；
  每条可点 × 撤回（同时从会话注入队列移除），运行结束时仍未送出的会丢弃并弹出提示。
  agent 通过 `write_file` / `edit_file` 生成或修改的文件以产物卡片显示在回答下方（名称、创建/修改标记、大小与前几行预览；图片文件显示缩略图）：
  网页（`.html` / `.htm`）直接在右侧面板的浏览器打开，图片在右侧面板按比例预览，其他文件在右侧编辑器打开（Markdown 默认预览）。
  没有项目的聊天以 `%USERPROFILE%\.yy\workspace` 为默认工作区，产物落在那里（与 yy 自身的数据目录分开）；项目下的聊天产物落在项目路径。
- **上下文看板与自动压缩**：输入框底部有一条上下文用量小条（迷你进度条 + `Context 51.0K / 128K · 40%`），
  点击弹出看板：大号已用百分比与 `used X / Y`、按分项着色的分段条与图例（System prompt、Tools、Messages、
  Connectors & MCP、Skills，各带 token 数与占比）、脚注（窗口大小与模型，未知模型显示 `default` 并提示回退）、
  以及自动压缩开关与阈值滑杆（50%–95%，步长 5，默认 75%；自动压缩默认开启）。面板里的开关/滑杆即时生效并写入 `config.json`，
  当前会话的对话不丢（设置面板的模型页不再放这组控件）。开启后每轮开始前检查：
  上下文超过窗口的设定百分比（或 `reserve_tokens` 换算出的水位）就先摘要较早历史，保留最近若干 token 的对话。
- **token 护栏**：每轮最多执行 30 次工具调用（`tools.max_calls_per_turn`，默认 30；超限后模型收到提示，再调用一次就停止本轮工具循环）；
  同一调用连续 3 次返回相同结果（失败或空转）时结果末尾附加提示，下一次相同调用直接停止本轮工具循环（截图工具的成功结果不算重复）；
  `yy.log` 每次模型调用记一行 `model call N: in X (cached Y) out Z`，单次输入 ≥100k 或单轮累计 ≥200k 时写 `warning:`；
  桌面/浏览器截图长边超过 1600 px 会先降采样再发给模型；技能索引（`<skills>`）整块压缩在 1000 字符内，工具描述与 JSON schema 也做了精简。
  上下文看板的中文估算按 CJK 字符约 1 token 计（与 transcript 一致），不再把中文按 4 字符/token 低估。
- **稳定性与成本护栏**：只读工具遇到瞬时失败（网络抖动、超时、429/5xx 等）按 1s / 5s / 30s 退避重试，同一工具连续 3 次瞬时失败后熔断 60 秒（期间直接返回错误，不反复打远端）；
  有副作用的调用记入会话目录的 `sideeffects.jsonl` 调用账本（按 CallID 与参数摘要），同一次调用不会执行两次，失败项进死信记录；
  这些都在审批中间件之内，重试或重放已批准的调用不会再次弹窗。`config.json` 的 `cost.max_per_turn_usd` 设置单轮费用上限（默认不设），
  超过后停止本轮、保留已完成的工作并在回答与日志里说明；回答被输出长度截断时自动请模型续写一次；一轮既无文本也无工具调用时写入提示并记 `outcome empty`，
  每轮结局（`completed` / `truncated` / `stopped` / `empty` / `cost_capped`）记进会话 journal 与 `yy.log`。
- **工具**：`read_file` / `write_file` / `edit_file` / `bash` / `bash_async` / `task_status` / `task_stop` / `calculate` / `rg` / `run_script` / `memory_read` / `memory_search` / `memory_list` / `memory_write` / `memory_delete` / `now` / `ssh` / `ssh_file` / `ask_user` / `skill_install` / `mcp_add` / `research`，以及配置了 MCP server 且 `mcp.mount_tools` 打开时动态挂载的 `request_tools`（见下文 MCP 段），以及可关闭的 `fetch_url`、`web_search` 与右侧面板浏览器工具
  `browser_open` / `browser_snapshot` / `browser_screenshot` / `browser_click` / `browser_type` / `browser_eval`（`tools.web`，默认开）。
  文件工具限制在工作区文件夹内（`workspace_write` 默认），`bash` 由本机 shell 执行。
  `rg` 调用本机 ripgrep（`rg` 需在 `PATH` 里）按正则搜索工作区文本：`pattern` 必填，可选 `path`（相对工作区的文件或目录）、
  `glob`、`ignore_case` 与 `max_results`（默认 50，上限 200，30 秒超时）；只读、无副作用，不弹审批，未装 ripgrep 时返回明确提示。
  `web_search` 走 DuckDuckGo 的 HTML 结果页（无需 API key，可用 `YY_SEARCH_ENDPOINT` 指向镜像或代理），返回标题、链接与摘要；
  `fetch_url` 用来读整页内容；`now` 返回本机当前日期、时间、星期与 UTC 偏移（无副作用，不需审批）。
  `ssh` 在远端主机执行一条命令：用 `~/.ssh` 里的私钥或 ssh-agent（`SSH_AUTH_SOCK`；`identity_file` 解析链接后必须仍在 `~/.ssh` 内），
  支持 `user@host`、`host:port` 与 `~/.ssh/config` 别名（HostName/User/Port/IdentityFile，含通配与 `!` 否定），
  连接与握手受 15 秒上限约束，主机密钥按 `~/.ssh/known_hosts` 校验；
  不支持密码交互与 TTY 程序，每次调用是一条独立命令（无持久会话）。
  `web_search`、`ssh` 与 `fetch_url` 一样需要审批（`network`/`always` 下询问），`ssh` 的远端命令同样受红线表与危险命令规则约束。
  `ssh_file` 用 SFTP 读写远端文件（`op` 为 `read` / `write` / `list`，`host` 规则与 `ssh` 相同，每次调用新建连接、15 秒握手、
  整次 60 秒超时）：`read` 从字节 `offset` 起读最多 32 KiB 并按 UTF-8 截到 8000 字符（截断时提示下次 `offset`），
  `write` 用 `content` 覆盖写入（≤1 MiB，超限报错不写；先写同目录临时文件再改名覆盖，目标是符号链接时拒绝），`list` 按名称升序列出文件/目录（`name size mode mtime`，最多 200 条）；
  远端路径不展开 `~`，不支持 `rm`/`rename`/`mkdir`/`chmod`；远端文件不受本地沙箱、每轮快照、`/undo`、`/diff` 与红线约束，
  每次调用都需审批（`auto`/`network`/`always` 询问，`unsafe` 放行）且不能「本会话记住」；`/plan`、`/grill-me` 下不挂载。
  `ask_user` 让 agent 向人提问：弹窗显示问题，`options` 变成按钮，同时总有一个可输入自定义回答的输入框；
  选按钮、回车发送或点 `Skip` / 按 Esc 跳过，回答会作为工具结果回给模型（无副作用，不需审批；headless 下直接告诉模型无人可答；
  同时只开一个问题，超时 10 分钟）。
  浏览器工具直接驱动右侧面板的 WebView2（同一页面、同一个标签，不另开浏览器）：`browser_open` 打开网址或本地 HTML 并等加载完成，
  `browser_snapshot` 返回标题、地址、可见文本和带编号的可交互元素（`[1] a "…" -> url`），`browser_click` / `browser_type`
  按编号 `ref` 或 CSS 选择器点击、输入（可选回车提交），`browser_eval` 在页面里执行 JS 并返回结果，
  `browser_screenshot` 截取右侧页面当前画面（PNG）并作为图片附给模型（只随该步发送一次，不进会话记录）；
  六个工具都需要审批（`network`/`always` 下询问），`browser_eval` 在 `auto` 下也会询问（可执行任意页面脚本，带着你在这站点的登录态）；
  headless 模式没有窗口，调用会返回明确提示；`tools.web=false` 时与 `fetch_url`/`web_search` 一起关闭。
  工具返回的图片（`browser_screenshot`、`desktop_screenshot` 与返回 image 内容的 MCP 工具）都以图片形式交给模型，文本里只留 `[image <mime>, N bytes]` 占位。
  Windows 上还会挂 5 个桌面 computer-use 工具：`desktop_screenshot` 截取整块桌面（所有显示器，PNG）并作为图片交给模型（只随该步发送一次，不进会话记录）、
  `desktop_windows` 列出可见的顶层窗口（编号、标题、类名、位置与尺寸，前台窗口排最前，最多 200 个）、
  `desktop_focus` 把指定编号的窗口带到前台（最小化的先还原）、`desktop_mouse` 在屏幕像素坐标移动指针、点击（左/右/中键，1–3 次）或滚动滚轮（±20 格）、
  `desktop_keyboard` 向当前前台窗口输入文本（≤2000 字符）或按下按键/组合键（如 `ctrl+s`、`enter`）。审批按钮在 yy 窗口里，点 Allow 会把 yy 带到前台，
  所以批准后 yy 会先把弹窗前在最前的窗口放回前台再执行工具；若那时前台仍是 yy 自己，`desktop_keyboard` 直接拒绝（不会把字打进 yy 的输入框）。
  五个工具都按外部工具审批（`auto`/`network`/`always` 都询问，`unsafe` 放行）且不能「本会话记住」；
  `desktop_keyboard` 的输入文本同样按命令红线检查，`win+r`（打开「运行」）、`win+l`（锁屏）、`alt+f4`（关闭前台窗口）硬拒；
  `/plan`/`/grill-me` 与 `/tools off` 下不挂载；其他平台不提供这五个工具。全局快捷键 `Ctrl+Alt+Esc` 是急停：取消正在运行的一轮（包括正在输入或滚动的桌面工具）。
  `run_script` 用一段只读 JavaScript 把多次小调用折叠成一次：在进程内的 goja 解释器里提供 `read(path, offset?, tail?)`（工作区文件，经路径规则与沙箱检查）、
  `search(pattern, {path, glob, ignoreCase, maxResults})`（ripgrep）、`fetch(url)`（`tools.web` 开启时复用网页抓取）、
  `store(key, value)` / `load(key)`（JSON 存到 `%USERPROFILE%\.yy\script-store\<会话>\`，超 4 MiB 时先淘汰最旧的值，删除聊天时该会话的存储一并删除）、`print(...)` 与 `console.log(...)`；
  只有打印的内容和最后一个表达式的值回到模型，脚本里读到的文件与搜索结果不进会话记录。没有写文件、shell、桌面或 `require`；
  脚本里 `read`/`search` 命中路径规则询问或拒绝的路径（`.env`、SSH 私钥、`~/.yy` 数据等）会直接报错而不是弹窗。
  限制：脚本 ≤64 KiB、30 秒超时、输出 ≤32 KiB（中间截断）、打印超 1 MiB 立即中断、调用栈 1024、单值 ≤256 KiB、store 总量 ≤4 MiB。
  `run_script` 按外部工具审批（`auto`/`network`/`always` 都询问，`unsafe` 放行）且不能「本会话记住」；`/plan`/`/grill-me` 与 `/tools off` 下不挂载。
  `skill_install` 把粘贴的 SKILL.md 文本写进 `%USERPROFILE%\.yy\skills\<名>\SKILL.md`（要求 `---` front matter 里有 name 与 description，
  `force` 覆盖同名；下次会话进入技能索引，当前会话 `/skills` 与 `/NAME` 立即可用）；`mcp_add` 把 stdio server（`command`/`args`/`env`）
  或 HTTP server（`url`/`headers`）写进 `config.json` 的 `mcp_servers`（stdio 命令同样过红线检查；重启 yy 后生效）。
  `research` 启动一个只读研究子代理：它在独立上下文里用只读工具（`read_file`、`rg`、`calculate`、`now`、`fetch_url`、`web_search`、`memory_read`、`memory_search`、`memory_list`）调查问题，
  把结论压成一份不超过 8000 字符的报告交回主代理（中间文件内容不进主对话，只留报告）；子代理不能写文件、执行命令、装技能或调用 `research`，
  它自己的审批按 `auto` 裁决、越权或需要询问的调用直接拒绝（不会弹窗），主代理调用 `research` 按 `network` 能力审批（`network`/`always` 询问，危险与联网规则照旧）；
  单次超时 2 分钟，与主轮次共享工具预算与用量统计；`/plan`/`/grill-me` 与 `/tools off` 不挂载。
  两者写的是 yy 自己的配置目录，不受文件沙箱限制，但都需要审批（`auto`/`network`/`always` 都会询问），所以可以直接把
  SKILL.md 或 MCP 配置粘贴进输入框让 agent 安装，弹窗确认后再写入。
  `bash_async` 在后台启动一条 shell 命令并立即返回（`timeout_s` 默认 1800 秒），不占住本轮、不消耗 token，也不阻塞输入；
  任务在独立上下文里继续跑，结束时把输出保存到会话 `outputs/` 目录（与 `bash` 同一上限）并弹系统通知（窗口不在前台或任务来自别的聊天时），
  `task_status` 查看本聊天后台任务与输出尾部（`id` 省略时列全部），`task_stop` 停止指定任务（结束子进程并标记 `stopped`）。
  审批、红线与写工作区外路径的启发式检查与 `bash` 相同（记住键与 `bash` 分开）；`/plan`/`/grill-me` 与 `/tools off` 下不挂载。
  输入框上方会出现「后台任务」条（`Background tasks · still using tokens`）：列出仍在运行的后台会话（左侧栏对应聊天显示转圈，可 `Open` / `Stop`）
  与本聊天的后台任务（运行中转圈，失败/完成/停止带图标与耗时，可 `Open` 打开输出、`Stop`、`Dismiss`）；删除聊天会停止并移除该聊天的任务，退出 yy 时停止全部后台任务。
- **长期记忆**：yy 在聊天之间保留自己的长期记忆，存在 `%USERPROFILE%\.yy\memories\`：
  `global\`（所有项目共用）与 `projects\<slug>-<sha8>\`（每个项目一个，`/worktree` 聊天与项目共用同一份）。
  每个作用域是一份 `MEMORY.md` 索引（每条一行：名称、类型 `user`/`feedback`/`project`/`reference`、描述、更新日期）加若干笔记 `.md`（单条 ≤16 KiB，每个作用域最多 100 条，超出时写入报错不静默丢；索引超过 8 KiB 时显式截断为 `showing N of M entries; use memory_search to find the rest`）。
  模型通过 5 个工具读写：`memory_read` / `memory_search` / `memory_list`（只读）与 `memory_write` / `memory_delete`（需审批；`scope` 默认 `project`，`global` 只放跨项目通用的事实）。
  开启且当前目录受信任时，每个聊天的首条消息 `<context>` 里带一个 `<memory>` 块（两个作用域的索引，不是全文），模型需要细节时再 `memory_read` / `memory_search`；
  压缩摘要后会把同一块重新注入摘要之后的消息，模型不会因为压缩忘记长期记忆；未信任目录不注入、也不挂载记忆工具。
  `memory.enabled`（`config.json`，默认 `true`）或设置面板「模型」页的 `Long-term memory` 开关可关闭；`/plan`/`/grill-me` 只挂只读三件，`/tools off` 与 `unsafe` 不挂。
  写入项目作用域按能力审批（`auto` 下自动放行，`network`/`always` 询问，可「本会话记住」该笔记名）；**写入全局作用域在任何模式（除 `unsafe`）都会询问，且不能记住或「始终允许」**（弹窗不显示记住复选框）。
  `/memory` 查看状态与索引，`/memory list [global|project]`、`/memory forget <name> [global|project]` 删除单条，`/memory tidy [global|project]` 用一次模型调用把同一作用域的笔记合并去重（模型回复不是可用 JSON 时保持原样并说明）；`/doctor` 的 `Memory:` 行显示开关与两个作用域的条数和项目目录。
- **定时任务**：`/schedule add every 30m|daily 09:00 [--same] <提示词>` 添加一条定时提示词（`Project` 取当前聊天所在项目，无项目则用默认工作区），
  yy 运行时由调度器每秒检查一次，到点就在该项目里新建（或 `--same` 复用同一个）聊天并发出提示词；`every` 支持 `30s`/`10m`/`2h` 等 `time.ParseDuration` 写法（≥1 秒），
  `daily HH:MM` 按本地时间每天一次（当天已过则排到次日）。`/schedule list` 列出编号、开关、周期、提示词、目标聊天/项目与上次/下次时间，
  `/schedule on|off <id>` 启停，`/schedule run <id>` 立即跑一次（不改变排期），`/schedule remove <id>` 删除。
  排期存在 `%USERPROFILE%\.yy\schedules.json`（0600，带 yy 签名 `.sig`，在 yy 之外被改动时整份忽略并记日志）；
  yy 未运行期间错过的时间点只在下次启动后补跑一次；目标项目未信任或未配置、或 `--same` 的目标聊天仍在运行时跳过并弹提示（不发给模型）。
  定时任务只在 yy 进程运行时触发（关闭窗口最小化到托盘仍会触发，退出 yy 后不会）。
- **审批与红线**：四种模式 `auto` / `network`（默认）/ `always` / `unsafe`。审批按能力位裁决（`fs.read` / `fs.write` / `exec` / `net` / `screen` / `cred` / `meta`）：
  默认 `network` 下工作区内的只读放行，写文件、执行命令、联网调用（`fetch_url`、`web_search`、`ssh`、`ssh_file`、`browser_*`、带网络模式的 `bash`）、截屏与外部工具（MCP 工具、`desktop_*` 等）先询问；
  `auto` 只对危险调用与外部工具询问，`always` 对需要审批或有副作用能力的调用询问，`unsafe` 全部放行（红线与 `meta` 除外，`meta` 在任何模式都拒绝）。
  审批弹窗显示工具、参数摘要、当前模式、询问原因（如命中的路径规则）与「将记住」的键，可勾选「本会话记住这类调用」或点「始终允许」：
  记住的是调用粒度的键——`bash` 记完整规范化命令行（多个空格折叠为一个），文件工具记单个路径、`fetch_url`/`browser_open`/`ssh` 记 host、`web_search` 记查询、`browser_click`/`browser_type` 记选择器；
  「始终允许」在文件工具（`read_file`/`write_file`/`edit_file`）上会向 `sandbox_rules.json` 添加一条该文件路径的 `allow` 规则（`workspace_write` 的沙箱边界仍会拒绝工作区外的读写），其他调用则把该键写入 `standing_rules.json`，跨会话生效；两者都由 yy 签名（`.sig`），在 yy 之外被改动的文件会被忽略，需在设置面板「安全」页确认或清空后才生效；
  `mcp__*`、`run_skill_script`、`run_script`、`browser_eval`、`skill_install`、`mcp_add`、`request_tools`、`ssh_file`、`desktop_*` 等动态执行/远端/桌面工具每次都询问，弹窗不显示记住复选框与「始终允许」。
  写入全局长期记忆（`memory_write` / `memory_delete` 的 `scope: global`）在任何模式（除 `unsafe`）都询问，且同样不显示记住复选框与「始终允许」；项目作用域的写入按 `fs.write` 能力裁决（`auto` 放行、`network`/`always` 询问，可按笔记名记住）。
  非 `unsafe` 模式下，`bash` 通过 Windows 输入 API 模拟键鼠（`SendKeys`/`SendWait`/`SendInput`/`keybd_event`/`mouse_event`/`user32.dll`/`WM_CHAR`/`Add-Type` 等）的命令一律询问并提示改用 `desktop_*`，写工作区外路径（`>`/`>>` 重定向或 PowerShell/cmd 写命令，含 `powershell -Command`/`cmd /c`/`bash -lc` 嵌套）的命令也一律询问；这两类不显示记住复选框与「始终允许」，判断只是命令文本启发式。
  **路径规则表**按路径 × read/write/delete 分四层裁决：`floor`（内置、不可放宽：SSH 私钥、云凭据、浏览器 cookie/登录、启动项、系统目录、`~/.yy` 数据与规则文件、工作区 `.git/hooks`/`.git/config`、`.env`/`.env.*` 询问、`~/.ssh/*.pub` 只读）、
  用户层 `%USERPROFILE%\.yy\sandbox_rules.json`（可选，`{"rules":[{"id":"...","path":"D:/data/**","op":"read|write|delete","verdict":"allow|ask|deny","note":"..."}]}`，相对路径按工作区解析，`~` 与 `%VAR%` 展开，`**` 跨目录，每次裁决重新读取；带 yy 签名 `.sig`，未签名或被改动时整份忽略，可在设置面板「安全」页新增/删除/清空/确认，并预览某路径在某模式下的裁决、查看全部生效规则）、
  `preset`（工作区读写、`node_modules`/`dist`/`build` 与常见开发缓存放行）与默认（read 放行、write/delete 询问）；路径按字面与解析链接后的真实路径双路匹配，规则先于能力默认，规则拒绝不弹窗并写审计（`file`/`refused`，detail 带规则 id），`/undo` 与快照恢复也按同一张表检查。
  红线表 91 条在所有模式下硬拒，工具不会执行；另有 `CONFIG_TAMPER` 规则拒绝 shell 命令改写 `~/.yy` 下的 `config.json`、`hooks.json`、`approvals.json`、`auth.json`（含先 `cd ~/.yy` 再写文件名、`WriteAllText`、`curl -o`/`wget -O`/`-OutFile`、`mklink`/`ln -s` 指向 `~/.yy`、`yy mcp add/remove` 与 `yy skill add/remove` 等写法）；`SECRET_EXFIL` 把 `~/.yy` 下的 `auth.json`、`config.json`、`hooks.json`、`approvals.json` 与 `~/.ssh` 私钥、`.aws/credentials`、`.env` 一样视为秘密源，命令同时访问网络即硬拒（本地读取不触发）。文件工具在所有沙箱模式下都不能写 `%USERPROFILE%\.yy` 下除 `workspace`/`worktrees` 以外的路径。
- **unsafe 模式**：会话级开关（不落盘），只挂 4 个基础工具，不弹审批、关闭文件沙箱、提示词缩成 4 行；
  窗口标题与界面显示 `UNSAFE` 标记；红线仍然硬拒。
- **信任目录**：添加项目选好文件夹后立即询问是否信任（尚未回答的项目首次发消息时仍会询问）；未信任目录不读 `AGENTS.md`、不加载项目 skills 与 `.yy/commands`；设置面板「安全」页的 `Trusted folders` 可随时 `Revoke trust` / `Trust` 切换。
- **会话**：落盘到 `%USERPROFILE%\.yy\sessions\<id>\`，重启后恢复列表与对话；支持新建、继续、分叉、重命名、
  置顶、删除（进回收站）、撤销文件改动、`/export` 导出 Markdown。
- **Skills 与自定义命令**：用户级与项目级 `SKILL.md`、`.yy/commands/*.md`（`$ARGUMENTS`），
  `/skills` 列表、`/NAME` 调用；可选的 skills provider 提供 `load_skill` 等原生工具。
- **`/` 候选菜单**：输入框里输入 `/` 列出技能、自定义命令与内置命令，继续输入按前缀过滤；`↑`/`↓` 选择，`Tab` 补全，`Enter` 补全选中的前缀（草稿已是完整命令名时 `Enter` 直接执行），也可点击填入；名称与说明各占一行不换行。
- **`@` 引用文件**：输入框里输入 `@` 列出当前工作区的文件（跳过隐藏目录与 `node_modules`/`vendor`/`__pycache__`），继续输入按文件名或路径过滤；`↑`/`↓` 选择，`Tab`/`Enter` 补全，也可点击填入；发送时把 `@相对路径` 展开成带语言标注的代码块（最多 10 个文件、每个最多 48 KB，二进制/目录/越出工作区的路径不展开）。
- **粘贴图片**：在输入框里粘贴剪贴板中的图片（PNG）成为附件（缩略图 + 文件名，可点 `×` 移除），随消息以 `image_url` 发给模型；只有图片没有文字也能发送；超过 12 MB 或无法解码会 Toast 提示。输入框附件和已发送消息里的截图缩略图点击即可在右侧面板预览。
  `yy skill list / add <目录|git地址> [--name <名>] [--force] / remove <名>` 把 skill 安装到 `%USERPROFILE%\.yy\skills\<名>\`
  （`add` 支持本地文件夹与 git 仓库：根目录、一级子目录或 `skills/` 下找到的 `SKILL.md` 都会安装，复制时跳过 `.git`）。
  也可以直接把 SKILL.md 内容粘贴给 agent，由 `skill_install` 工具安装（需审批）。
- **MCP**：`yy mcp` CLI 管理 stdio / streamable HTTP server 与 `tools` / `call`；默认只在首条消息里列 server 名，
  打开 `mcp.mount_tools` 时按 server 分组延迟挂载：请求里只带 `request_tools`，模型先调用它（省略 `group` 列出各分组，带 `group` 解锁一组），
  解锁后该组工具才能按名调用（`mcp__<server>__<tool>`，仍逐个走审批，工具结果里的图片同样作为图片交给模型）；一次只解锁一组，换组会替换前一组，
  解锁状态每次运行开始重置（`/plan`/`/grill-me`、`/tools off`、`unsafe` 下不挂载）。单个 server 的工具数超过 `mcp.gateway_threshold`（默认 15）时
  该组改为两个网关工具 `mcp__<server>__list_tools`（按关键字列出工具名与一行说明）与 `mcp__<server>__call_tool`（按名字调用其中一个），避免大量 schema 挤占请求。
  也可以把 server 配置粘贴给 agent，由 `mcp_add` 工具写入 `config.json`（需审批，重启后生效）。
- **桌面界面**：可折叠/可拖宽的会话栏（项目、聊天两组），右侧 Web page / Files / Editor / Terminal 面板，
  设置面板（两栏：左侧「主题 / 语言 / 快捷键 / 模型 / 安全 / 用量 / 更新」，当前页有背景高亮，右侧对应配置；语言页选 中文 / English；模型页 Provider、Base URL、Key、Model、MCP、Skills；安全页审批模式、沙箱、信任目录与审批记录），托盘与单实例。
  窗口位置/尺寸与最大化状态由 mygo 记住（`%USERPROFILE%\.yy\window-state.json`），会话栏与右侧面板的宽度、折叠状态、
  面板标签记在 `config.json` 的 `window` 里；拖动分隔线、开关面板或切标签后约 0.3 秒写入，退出时立即落盘。
  窗口在后台或最小化时，回复完成、等待审批或 `ask_user` 提问会发系统通知，点击通知回到 yy（回复完成会直接打开对应聊天）；
  系统级快捷键 `Ctrl+Alt+Space` 显示/隐藏窗口、`Ctrl+Alt+N` 新建聊天、`Ctrl+Shift+Space` 语音键、`Ctrl+Alt+Esc` 停止当前任务（急停），窗口失焦时也生效。
- **终端**：右侧面板的 Terminal 标签，基于 mygo 的终端插件（libghostty-vt）在 ConPTY 里跑本机 shell，可开多个标签；
  新终端的工作目录跟随当前会话（项目聊天用项目路径，无项目聊天用 `%USERPROFILE%\.yy\workspace`）；
  关标签、切换/删除聊天、退出时结束对应 shell。终端是给你手动用的，不经过 Agent 审批，也不在文件沙箱里。
  字体自动选用系统已装的 Nerd Font（优先 `… Nerd Font Mono`，没有则用普通 `Nerd Font`，跳过 Propo），
  oh-my-posh / Starship 等带图标的提示符不会再显示成方框；没装 Nerd Font 时用 `Cascadia Mono, Consolas, Courier New`。
  可用环境变量 `YY_TERMINAL_FONT="JetBrains Mono, monospace"` 指定字体族列表。
- **Headless**：`yy -p "..."`、`yy -p -`（stdin）、`--json`（NDJSON 每行一个事件）、`yy -c -p "..."` 续最近会话。

安全边界（shell 无沙箱、审批不是隔离边界、密钥与 transcript 权限）见 [`docs/security.md`](docs/security.md)；
剩余工作与交接信息见 [`docs/handover.md`](docs/handover.md)；后续开发路线见 [`docs/roadmap.md`](docs/roadmap.md)；
发布与自动更新流程见 [`docs/release.md`](docs/release.md)；文档总索引见 [`docs/README.md`](docs/README.md)（机器可读注册表 `docs/registry.json`，由 `internal/archtest` 的 D0–D7 门禁校验）。

## 构建与运行

需要 Go 1.27+（mygo 要求 `go 1.27.3`）。`go.mod` 直接锁定两个框架模块的伪版本，不依赖本机源码路径：

```go
require (
	github.com/egoist/mygo v1.0.0-beta.13.0.20261215151100-922687f5b0d8
	github.com/microsoft/agent-framework-go v0.4.1-0.20261215144827-6bb694456d3c
)
```

（对应上游提交 `mygo@922687f5b`、`agent-framework-go@6bb6944`；`go tool mygo` 也来自锁定版本。）
升级框架时先跑兼容检查，再改 `go.mod`：

```bash
go get github.com/egoist/mygo@<ref> github.com/microsoft/agent-framework-go@<ref>
go mod tidy && go vet ./... && go test ./... -count=1
```

CI 里也可以手动触发 `Framework compatibility` workflow（输入两个 ref）跑同一套检查。
本机构建：

```bash
go run ./cmd/yy          # 直接运行（会有控制台，方便看日志）
build.cmd                # 正式构建：无控制台、可拖动的 yy.exe
```

CI（`.github/workflows/ci.yml`）在 windows-latest 上跑 `gofmt`、`go vet`、`go test ./...`、
gcc（MinGW）`-race ./internal/...`（独立 `race` job）与 `build.cmd`，`golden` job 每次运行都跑视觉基线但标为
non-gating（字体随 runner 变化，失败只上传 `*.got.png`），并在 ubuntu 上做 `GOOS=linux go build ./...` 交叉编译检查；
打 `v*` 标签时 `release.yml` 走签名发布（见下）。

`build.cmd` 里的构建命令就是加上 `-H=windowsgui`：

```bash
go build -trimpath -ldflags "-s -w -H=windowsgui" -o yy.exe ./cmd/yy
```

`-H=windowsgui` 决定这个 exe 是 GUI 子系统，双击不会弹出 cmd 窗口。
GUI 构建下 stdout 默认不可见；headless 模式会在需要时附着父控制台，`yy -p ... > out.txt` 或管道重定向仍然可用。

### 终端库与单 exe

终端插件运行时加载 `ghostty-vt.dll`（libghostty-vt）。这个 DLL 用 `//go:embed` 嵌进了 `yy.exe`
（`internal/app/native/windows_amd64/ghostty-vt.dll`，SHA-256 `53e8e2dd…da41`，与插件
`mygo-plugin.json` 的 `windows-amd64` 条目一致），启动时释放到
`%LOCALAPPDATA%\yy\natives\<sha256>\ghostty-vt.dll` 并设置 `MYGO_GHOSTTY_VT` 指过去，
所以**分发时只需要 `yy.exe` 一个文件**：`go build` 出的根目录 `yy.exe` 和 `mygo build` 出的
`dist\windows-amd64\yy.exe` 单独拷走都能开终端。更新 DLL 时替换
`internal/app/native/windows_amd64/ghostty-vt.dll` 并同步 `ghosttyVTSum`（`TestEmbeddedGhosttyVT` 会校验）。
缓存写不进去时，插件自己的查找顺序仍会找 `yy.exe` 同目录的 `ghostty-vt.dll`。

### mygo build 发布

仓库根目录有 `mygo.json`（`name`/`slug`/`identifier`/`version`/`main: "./cmd/yy"`/`out: "dist"`/`icon`，
以及 `updates` 段的签名公钥与 GitHub 仓库），`go.mod` 用 `tool github.com/egoist/mygo/cmd/mygo`
固定了 mygo CLI，构建走 `go tool mygo build`（不依赖 PATH 里的 `mygo`）：

```bash
go tool mygo build                       # 输出 dist\windows-amd64\：yy.exe、安装包、更新归档与清单
go tool mygo build -version 0.1.0        # 指定版本（默认取 mygo.json 的 version）
MYGO_UPDATER_PRIVATE_KEY="$(cat path/to/mygo-update.key)" go tool mygo build   # 签名更新文件
```

`mygo build` 本身会在输出目录同时放 `yy.exe`、插件清单要求的 `ghostty-vt.dll`、NSIS 安装包
（`yy-setup-<version>-amd64.exe`）以及（有签名私钥时的）`yy-<version>-windows-amd64.tar.gz`、
`update-windows-amd64.json` 与 `install.ps1`；因为 yy 已经把 DLL 嵌进 exe，分发时 `yy.exe`
或安装包单独拷走即可。首次 `mygo build` 若本机缓存里没有该 DLL 或 NSIS，会联网下载到
`%LOCALAPPDATA%\mygo\` 并校验 SHA-256。`mygo build` 自动加 `-H=windowsgui`，并复用
`cmd/yy/rsrc_windows_amd64.syso`（图标资源）；版本号同时写入 exe 资源与 `mygo.App.Version()`，
`yy --version` 在未注入 `internal/app.Version` 时会回落到它。

自动更新用 `mygo.Updater`：私钥只用于构建签名，公钥在 `mygo.json` 里编译进 exe；应用启动后
静默检查 GitHub 最新发布，发现新版本可在“设置 › 更新”或托盘“检查更新…”里安装并重启，安装前校验
Ed25519 签名与 SHA-256，新版本启动失败会自动回滚并提示。本地构建（`go build`）不支持自更新。
完整流程（密钥、secret、打标签、草稿发布）见 [`docs/release.md`](docs/release.md)。

一键发布（默认先跑全量测试 → `go tool mygo build` → 打包到 `dist/`）：

```bash
release.cmd                   # 版本取 mygo.json；自动使用 %APPDATA%\mygo\update-keys 下的私钥签名
release.cmd 0.2.0             # 指定版本号，注入 yy --version 与 /doctor
release.cmd 0.2.0 -notest     # 跳过测试，只构建与打包
```

产物在 `dist/`（不纳入版本控制）：

```
dist/
  yy-<version>-windows-amd64/
    yy.exe                       # 单文件即可运行（终端库已内嵌）
    yy-setup-<version>-amd64.exe # NSIS 安装包
    yy-<version>-windows-amd64.tar.gz  # 更新归档（有私钥时）
    update-windows-amd64.json    # 更新清单（有私钥时）
    install.ps1
    SHA256SUMS
    README.md
    docs/
  yy-<version>-windows-amd64.zip
  mygo-build/windows-amd64/      # mygo build 原始输出（含 ghostty-vt.dll，不打包）
```

版本号通过 `-ldflags "-X yy/internal/app.Version=<version>"`（`mygo build` 下为 `MYGO_LDFLAGS`）注入，
`yy --version` 与 `/doctor` 的 `Version:` 行可查看。

窗口用 `TitleBarHidden`（系统按钮仍在右上角），顶栏那一条标记了 `ui.Element.DragWindow()`：
按住空白处可以拖动窗口，双击按系统标题栏的习惯最大化/还原。

## 首次使用

先点侧栏底部的 yy 图标打开设置面板，在「模型」页填入下面几项，才能向模型提问；没有 API Key 时，发送会在会话里给出提示，不会模拟回复：

| 字段 | 说明 |
|---|---|
| Provider | 目前只有 `openai`（OpenAI 兼容接口） |
| API | `config.json` 的 `api`：`chat`（默认，Chat Completions）或 `responses`（OpenAI Responses API）；`/doctor` 的 `Provider:` 行显示当前接口 |
| Base URL | 例如 `https://api.openai.com/v1`、`https://api.deepseek.com/v1`、本地 vLLM/Ollama 的 `/v1` |
| API key | 对应服务的密钥 |
| Model | 模型名，例如 `gpt-4.1-mini`、`deepseek-chat` |
| Approval mode | `auto` / `network`（默认）/ `always`（`unsafe` 只能通过 `/unsafe` 临时开启，不落盘） |
| Sandbox | `workspace_write`（默认）/ `off` / `danger_full_access` |
| Auto-compact | 自动压缩开关与阈值（50–95%，默认 75%，默认开启）；在输入框底部的上下文看板里调整，设置面板不再重复放 |
| MCP servers | 已配置的 server 列表与 `Mount MCP tools` 开关 |
| Skills | `Use the skills provider` 开关 |
| Trusted folders | 已添加项目的信任状态，可点 `Revoke trust` / `Trust` 切换（保存到 `config.json` 并写审计） |

设置面板分两栏：左侧是页面导航（`Theme` 主题、`Language` 语言、`Shortcuts` 快捷键、`Model` 模型、`Security` 安全、`Usage` token 消耗、`Updates` 更新），当前页的导航按钮有背景高亮，右侧是当前页的配置或明细，改动在 `Save` 时生效。
主题页可选 `System` / `Light` / `Dark`（`System` 跟随 Windows 外观）；语言页可选 `中文` / `English`（保存为 `config.json` 的 `language`，默认 `en`；保存后界面立即切换语言，侧栏、输入框、设置面板、右侧面板、审批/提问弹窗与托盘菜单全部跟着翻译）；快捷键页可改发送键（`Enter` 或 `Ctrl+Enter`）与语音快捷键（`Ctrl+Shift+Space` / `Ctrl+Alt+V` / `F9`），并列出四项系统级快捷键（显示/隐藏窗口、新建聊天、语音输入、停止当前任务）及冲突原因；语音输入按下录音、再按停止，经 OpenAI 兼容的 `/audio/transcriptions` 转写后填入输入框（不自动发送；地址/模型/独立 key 可在模型页的 Speech-to-text 三项配置，默认复用模型端点与 `whisper-1`；自定义端点必须 `https`，仅本机回环地址可用 `http`，且首次使用或地址变更后须弹窗确认才会发送录音）；模型页还含 MCP 与 skills 开关；安全页除审批模式、沙箱与信任目录（每项带 `Revoke trust` / `Trust` 按钮）外，还列出 hooks（只显示命令 sha256 前 16 位；`hooks.json` 在 yy 之外被改动时需在这里点 `Confirm hooks` 确认后才会运行）、沙箱规则（新增/删除/清空用户路径规则、确认未签名规则、按当前模式预览某路径的裁决、展开全部生效规则）与始终允许（跨会话常驻键列表，可逐条 `Forget` 或清空）、审批记录（`%USERPROFILE%\.yy\approvals.json`）与审计日志（`audit.jsonl` 最近 8 条 + `Export audit log`）；`Updates` 页可用 `Check for updates` 手动检查更新并按提示 `Install and restart`；`Usage` 页是 token 消耗明细：顶部汇总所有会话的输入/输出/缓存/推理 token 与成本，下方是一张前 8 个聊天的输入/输出堆叠柱状图（输入 `Input` 与输出 `Output` 分色，图例旁显示总成本；成本未知时不显示金额），再按用量从大到小列出每个聊天（标题、总 token、`in / out / cached`、成本、模型、轮数与最后更新时间；没有价格的模型显示 `cost unknown`），数据来自各会话的 `meta.json`，打开面板或切到该页时重新读取。

首次运行的环境变量也可以给初值：`OPENAI_BASE_URL`、`OPENAI_API_KEY`、`OPENAI_MODEL`。

设置保存在 `%USERPROFILE%\.yy\config.json`（目录 0700、文件 0600，带 yy 签名 `config.json.sig`；未签名或被改动的文件按默认配置读取）；API key 单独保存在同目录的 `auth.json`（0600，用 Windows DPAPI 加密，仅当前 Windows 账户可解），`config.json` 里不再写 key。旧版本 `config.json` 里的 `apiKey` 与 `auth.json` 里的明文 key 会在首次读取时自动迁移/加密。配置里的 `approval` 若写成 `unsafe`（或未知值）会按默认的 `network` 读取；
已有配置里显式保存的 `auto`/`always` 保持不变；`sandbox` 默认 `workspace_write`。

## 配置

`%USERPROFILE%\.yy\config.json` 的主要字段：

```json
{
  "provider": "openai",
  "api": "chat",
  "baseURL": "https://api.openai.com/v1",
  "model": "gpt-4.1-mini",
  "theme": "system",
  "language": "en",
  "window": {
    "sidebarWidth": 252,
    "sidebarClosed": false,
    "panelWidth": 400,
    "panelOpen": false,
    "panelTab": "web"
  },
  "shortcuts": {
    "send": "enter",
    "voice": "ctrl+shift+space",
    "toggleWindow": "ctrl+alt+space",
    "newChat": "ctrl+alt+n",
    "stop": "ctrl+alt+esc"
  },
  "approval": "network",
  "sandbox": "workspace_write",
  "projects": [{"name": "demo", "path": "D:\\demo", "trusted": true}],
  "tools": {"web": true, "max_calls_per_turn": 30},
  "cost": {"max_per_turn_usd": 0},
  "memory": {"enabled": true},
  "mcp_servers": {
    "fs": {"command": "npx", "args": ["-y", "@modelcontextprotocol/server-filesystem", "D:\\demo"]},
    "remote": {"url": "https://example.com/mcp", "headers": {"Authorization": "Bearer ..."}}
  },
  "mcp": {"mount_tools": false, "gateway_threshold": 15},
  "skills": {"provider": false},
  "tool_output_max_chars": 20000,
  "stt": {"baseURL": "", "model": "", "confirmedURL": ""},
  "compaction": {
    "enabled": true,
    "percent": 75,
    "window": 0,
    "reserve_tokens": 0,
    "keep_recent_tokens": 20000
  },
  "extensions": {
    "todo": false,
    "plan": false,
    "file_memory": false,
    "llm_classifier": false,
    "otel": false
  },
  "trashSessions": true
}
```

- 默认零配置可用：`workspace_write`、`network`、自动压缩开（默认在窗口的 75% 处自动摘要）、长期记忆开（`memory.enabled` 默认 `true`）、todo/plan/file_memory 等扩展全关、MCP/skills 为空。
- `language`：界面语言，`en`（默认）或 `zh`（也认 `zh-CN` / `zh-hans` / `中文`）；非法值按 `en` 处理，可在设置面板的「语言」页改。界面文案经 `internal/app/i18n.go` 的 `tr(en, zh)` 翻译，切换时用 `ui.DynamicOn` 整体重建视图；会话默认标题、审批记录模式与发给模型的文本仍按英文存储，只在显示层翻译。
- `window`：窗口布局记忆。`sidebarWidth`（会话栏宽度，200–420，默认 252）、`sidebarClosed`（会话栏折叠）、`panelWidth`（右侧面板宽度，320–720，默认 400）、`panelOpen`（面板是否打开）、`panelTab`（面板标签：`web` / `files` / `doc` / `term`）；越界或未知值按默认/边界处理。窗口自身的位置、尺寸、最大化/全屏记在同目录的 `window-state.json`（mygo 的 `StateKey: "main"`），落在屏幕外时回落到主屏居中。
- `shortcuts`：`send` 是发送键（`enter` 默认，或 `ctrl+enter`；选 `ctrl+enter` 时 Enter 换行）；`voice` 是语音快捷键（`ctrl+shift+space` 默认，或 `ctrl+alt+v` / `f9`）。全局快捷键 `toggleWindow` 显示/隐藏窗口（默认 `ctrl+alt+space`）、`newChat` 新建聊天（默认 `ctrl+alt+n`）、`stop` 停止当前任务（默认 `ctrl+alt+esc`，急停：取消正在运行的一轮，桌面工具正在输入/滚动时立即中断），写 `none` 可关闭；四项都由 mygo 的 `GlobalShortcut` 注册，窗口失焦时也生效，退出时注销。键值按 mygo 的加速键格式（如 `ctrl+alt+y`、`f10`），被其他程序占用或与 yy 自己的另一个快捷键重复时不会静默失败，会在设置面板「快捷键」页列出冲突原因并在启动/保存时提示。
- `tools.max_calls_per_turn`：每轮最多执行多少次工具调用，未写或 ≤0 时默认 30。
- `api`：模型接口，`chat`（默认，Chat Completions）或 `responses`（Responses API，不写 `previous_response_id`、`store: false`，每轮把完整历史放进 `input`，函数调用用 `function_call` / `function_call_output` 项）；大小写与首尾空格忽略，也认 `response`，其他值按 `chat`。
- `cost.max_per_turn_usd`：单轮费用上限（美元，默认 0 表示不设）。按 `internal/models` 的价格表累计本轮的输入/缓存/输出费用，超过上限时立即停止本轮并保留已完成的工作；模型不在价格表里时无法计费，该上限不生效。
- `mcp.gateway_threshold`：单个 MCP server 挂载工具数的阈值（默认 15）。超过阈值（且没有与网关同名的真实工具）时只挂 `list_tools` / `call_tool` 两个网关工具；写 `0` 或负数表示不启用网关、逐个挂载；`mcp.mount_tools` 打开时才挂载。
- `memory.enabled`：长期记忆开关（默认 `true`，写 `false` 关闭；也可在设置面板「模型」页的 `Long-term memory` 勾选框改）。关闭后不注入 `<memory>`、不挂载 `memory_*` 工具，已有的记忆文件保留在 `%USERPROFILE%\.yy\memories\` 里。
- `compaction`：`enabled` 开关（默认 `true`，写 `false` 关闭；也可在输入框底部的上下文看板里改）；`percent` 是自动压缩的触发水位
  （窗口的百分比，有效范围 50–95，越界或未写按 75）；`reserve_tokens` 大于 0 时直接按它算水位（优先于 `percent`，
  等效水位为 `window - reserve_tokens`）；`window` 大于 0 时覆盖模型窗口，`keep_recent_tokens` 是摘要后保留的最近对话量
  （未写时默认 20000，小窗口下不超过窗口的 1/4）。自动摘要失败时对话保持原样并 Toast 提示；
  `/compact` 随时可以手动压缩，不受 `enabled` 影响。
- API key 不写进 `config.json`，而是在 `%USERPROFILE%\.yy\auth.json`，用 Windows DPAPI 封装成
  `{"protected": "<base64>", "sttDpapi": "<base64>"}`（0600；`sttDpapi` 是可选的独立语音转写 key）；
  在设置面板或首次运行的 `OPENAI_API_KEY` 里填写的 key 都存到这里，旧版明文 key 首次读取时自动加密。
  `auth.json` 损坏或复制到别的 Windows 账户时按未设置 key 处理；界面与 `/doctor` 只显示是否已设置。
- 模型价格与上下文窗口内置在 `internal/models`，可在 `%USERPROFILE%\.yy\models.json` 覆盖：
  `{"my-model": {"input": 0.5, "cached": 0.1, "output": 1.5, "context_window": 128000}}`（美元/百万 token）。
- 用户级 `AGENTS.md`、`skills/`、`commands/` 都放在 `%USERPROFILE%\.yy\` 下；项目级只读项目自己的 `AGENTS.md`（仅信任目录；文件里行首或空白后的 `@path` 在读入时展开成 `<import path="...">` 块：相对路径按该文件目录解析，也支持绝对路径与 `~/`，最多 4 跳并去重，围栏代码块与行内 `` `code` `` 不展开，不存在/目录/超过 512 KiB/二进制/空文件以及被 `FloorReadDenied` 拒绝的敏感文件跳过，导入内容与正文共享该文件的 40,000 rune 预算，超出时截断并注明完整路径）。项目里没有 `AGENTS.md` 时可用 `/init` 从用户级拷贝一份。
- 内置提示词在 `internal/prompt/yy.md`，构建时嵌入二进制；改它需要重新构建，运行时自定义请用用户级 `AGENTS.md`。
- 仓库内的文件不能新增 MCP server、不能改 hooks 或审批/沙箱设置；生命周期 hooks 存在独立的 `hooks.json`（`{"on_session_start":"", "pre_bash":"", "post_bash":"", "post_turn":""}`，0600，带 yy 签名 `hooks.json.sig`），旧 `config.json` 里的 `hooks` 首次读取时自动迁移过去；shell 命令改写这些文件会被 `CONFIG_TAMPER` 红线拒绝，文件工具（所有模式）也写不了 `%USERPROFILE%\.yy` 下除 `workspace`/`worktrees` 外的路径（解析链接后判定，写入经已校验的句柄完成）。`hooks.json` 的签名缺失或不符（例如在 yy 之外被改写）时其中的 hooks 一律不运行，需在设置面板「安全」页查看命令 sha256 前 16 位并点 `Confirm hooks` 确认；每次 hook 运行都会写审计（事件名、结果、命令 sha256 前 16 位，不记命令全文），可在设置面板「安全」页查看或导出。审计日志 `audit.jsonl` 每行带前一行哈希与本行 HMAC（密钥 DPAPI 封装在 `%LOCALAPPDATA%\yy\audit.key`，另有外部锚点 `audit.anchor` 与跨进程锁），改写、删除或截断会被启动/导出时的校验检出。
- shell / `ssh` / MCP 工具输出超过上限（shell 为 `tool_output_max_chars`，MCP 与 `ssh` 为 20000 字符）时，模型只看到中间被截断的视图，完整输出写到会话目录的 `sessions/<id>/outputs/`（>4 MB 时只保留头尾各 2 MB 并在文件中标注；每个聊天的 `outputs` 目录总量上限 32 MB，超出时先删最旧的保存文件）；工具结果附带文件路径。`/undo` 的快照按尝试保存（失败回合重试不覆盖上一份），`/plan [on|off]` 开启只读规划模式（只挂 read_file / calculate / rg / 联网读取 / now / ask_user 与长期记忆的只读三件 `memory_read`/`memory_search`/`memory_list`，不挂 MCP server 与 skills provider（含 `run_skill_script`），关闭后恢复；运行进行中拒绝切换），`/grill-me [on|off|主题]` 开启会话级追问模式（同样只挂只读工具，模型逐轮就方案提问、每题附推荐答案、能自己查的先用只读工具查证，不直接动手；与 `/plan` 互斥，`/grill-me 主题` 开启并立刻开始第一轮，`/grill-me off` 恢复正常工具集；运行进行中拒绝切换，`/unsafe` 或 `/tools on` 下拒绝开启），`/worktree [分支名|off]` 为当前聊天创建独立 git worktree 与分支（删除聊天时一起清理，非 git 项目会提示并保持原样；文件浏览器会跟着切到该工作树，`/worktree off` 后回到项目目录）。
- `yy mcp serve [--workspace <dir>]` 反向把 yy 的工作区工具（`yy_read_file` / `yy_write_file` / `yy_edit_file` / `yy_search` / `yy_bash` / `yy_now`）与会话读取（`yy_list_sessions` / `yy_read_session`）以 MCP stdio 服务提供给其他 MCP 客户端；工作区必须是项目文件夹（不能是盘根、用户主目录或其上级），会话只限记录在该工作区内的聊天，每次调用写审计；文件仍在工作区沙箱内，`yy_bash` 仅在 `--allow-bash` 时提供且仍拒绝红线命令；不监听网络端口。
- 数据目录统一在 `%USERPROFILE%\.yy\` 下：`sessions/`（transcript、meta、journal）、`file-history/`（文件改动留底）、
  `snapshots/`（每轮开始前的工作区目录快照，供 `/undo` 使用）、`exports/`（`/export` 输出）、`memory/`（file memory 扩展）、
  `memories/`（长期记忆：`global/` 与 `projects/<slug>-<sha8>/`，每个作用域 `MEMORY.md` 索引、`scope.json` 与笔记 `.md`，明文，0600）、
  `logs/yy.log`（运行日志，超过 1 MB 轮转为 `yy.log.1`）。
  另有 `approvals.json`（审批记录，最新在前，最多保留 100 条，0600 明文，可在设置面板「安全」页查看与清空）、
  `audit.jsonl`（审计日志，0600，哈希链 + HMAC，可在设置面板「安全」页查看与导出）、
  `script-store/<会话>/`（`run_script` 的 `store`/`load` 数据，0600，单值 ≤256 KiB、每会话 ≤4 MiB，超限先淘汰最旧的值，删除聊天时删除该会话目录）、
  `sandbox_rules.json`（可选的用户路径规则，带 yy 签名 `.sig`，见「审批与红线」）、
  `standing_rules.json`（「始终允许」写入的跨会话常驻键，带 yy 签名 `.sig`）、
  `schedules.json`（定时任务，0600，带 yy 签名 `.sig`，空列表时删除）、
  `window-state.json`（窗口位置、尺寸与最大化/全屏，0600）。
  签名密钥 `seal.key`、审计密钥/锚点/锁（`audit.key`/`audit.anchor`/`audit.lock`）与各聊天的锁文件（`locks/`）放在
  `%LOCALAPPDATA%\yy\`（不在 `~/.yy` 里，DPAPI 封装）；窗口只锁当前显示或正在运行的聊天。
  旧位置 `%APPDATA%\yy\` 下的这些数据会在首次使用时自动迁移过来。

## 命令

输入框里输入 `/` 会弹出候选菜单（技能与自定义命令在前，内置命令在后）。未识别的 `/xxx` 不会发给模型，
会在本地提示并给出最接近的命令建议。

| 命令 | 作用 |
|---|---|
| `/new` | 新建会话 |
| `/clear` | 清空当前会话消息 |
| `/resume [name\|id]` | 继续指定会话 |
| `/fork` | 分叉当前会话 |
| `/rename <name>` | 重命名当前会话 |
| `/undo`、`/rewind-files` | 撤销上一轮的文件改动：优先还原每轮开始前的目录快照（覆盖 `bash`/shell 的改动，删除该轮新建的文件），没有快照时退回 `write_file`/`edit_file` 的文件留底 |
| `/skills` | 列出当前文件夹可用的技能 |
| `/init` | 为当前项目创建 `AGENTS.md`：从用户级 `%USERPROFILE%\.yy\AGENTS.md` 拷贝，已有则不改 |
| `/mcp` | 列出配置的 MCP server 与挂载开关 |
| `/model [name]` | 查看或切换模型（切换后上下文重开） |
| `/context` | 查看上下文占比、token、成本、轮次与耗时 |
| `/diff` | 列出本会话记录的文件改动与每轮目录快照（含是否已撤销）；除 `write_file`/`edit_file` 的留底外，也按轮次快照显示 `bash`/`ssh_file`/MCP 等对工作区文件的改动，二进制文件只提示无法对比 |
| `/export` | 导出当前会话为 Markdown |
| `/compact` | 手动把较早历史摘要压缩（随时可用，不必开启自动压缩） |
| `/memory [list\|forget\|tidy] [global\|project]` | 查看 yy 的长期记忆：不带参数显示开关、两个作用域条数与索引；`list` 列出全部；`forget <name>` 删除一条；`tidy` 用一次模型调用合并去重 |
| `/schedule [list\|add\|remove\|on\|off\|run]` | 定时任务：`add every 30m\|daily 09:00 [--same] <提示词>` 添加，`list` 列出，`on`/`off <id>` 启停，`run <id>` 立即跑一次，`remove <id>` 删除 |
| `/plan [on\|off]` | 会话级只读规划模式：只挂只读工具并请模型给出计划，`/plan off` 前不改文件、不运行命令；运行进行中拒绝切换 |
| `/grill-me [on\|off\|主题]` | 会话级追问模式：模型围绕你的方案逐轮列出编号问题、每题给出推荐答案并先自己用只读工具查证，不直接动手；`/grill-me 主题` 开启并立刻开始第一轮；与 `/plan` 互斥，`/unsafe` 或 `/tools on` 下不可用 |
| `/unsafe [on\|off]` | 会话级 unsafe 开关（不落盘，与 `/tools` 互斥） |
| `/tools [on\|off]` | 会话级只挂 4 个基础工具（与 `/unsafe` 互斥） |
| `/doctor` | 显示配置路径、shell、模型（`Provider: openai (API: chat)` 或 `API: responses`）、审批、沙箱、压缩（`Compaction: on (auto at N% of the window)` / `off`）、扩展、长期记忆（`Memory: on (global N, project M)` 与项目记忆目录）、定时任务（`Scheduled prompts: N (M on)`）、目录与 `Script store: N files, X (max 4.0 MB)` 等诊断信息 |
| `/help` | 列出内置命令 |
| `/stop` | 停止当前运行（已提出的问题与已完成的步骤保留在会话记忆里，下一轮可接着追问） |
| `/exit` | 退出 yy |

## Headless

```bash
yy -p "解释一下这个项目"                 # 问一次，回答写到 stdout
yy -p - < prompt.txt                     # 从 stdin 读 prompt
yy -c -p "继续刚才的话题"                # 续最近一个有 transcript 的会话
yy -p "列出文件" --json                  # NDJSON：每行一个 JSON 事件
```

`--json` 的事件类型：`text`（增量文本）、`reset`、`step`、`step_end`、`approval`（无交互时一律拒绝并记录
`decision:"denied"`）、`result`（最终文本、轮数、token、成本、耗时）、`error`。

退出码：`0` 成功；`1` 运行失败（无 API key、模型请求失败等）；`2` 用法错误或空 prompt。
headless 没有信任弹窗，未信任的项目目录按未信任处理。

MCP 与 Skill 管理同样是命令行子命令，在窗口与单实例锁创建之前分发：

```bash
yy mcp list
yy mcp add demo -- node server.js
yy mcp add remote --url https://example.com/mcp --header "Authorization: Bearer x"
yy mcp tools demo
yy mcp call demo read_file '{"path":"a.txt"}'
yy mcp remove demo

yy skill list
yy skill add D:\my-skills\release-notes
yy skill add https://github.com/example/skills.git --name release-notes
yy skill add D:\skills --force          # 覆盖已安装的同名 skill
yy skill remove release-notes
```

Windows 上 `npx` 是 `.cmd` 包装脚本，`yy mcp add` 直接用 `exec.Command` 启动 stdio server 时若报找不到可执行文件，
把命令写成 `yy mcp add demo -- cmd /c npx -y @modelcontextprotocol/server-filesystem D:\demo`。
新装的 skill 会立刻出现在 `/skills` 与 `/NAME` 里；`<context>` 的 `<skills>` 列表只在会话首条消息注入，旧会话里看不到新 skill 时新开一个会话即可。
右侧面板 WebView2 若想用外部 Playwright/CDP 工具驱动，可用环境变量
`WEBVIEW2_ADDITIONAL_BROWSER_ARGUMENTS=--remote-debugging-port=9222` 启动 yy，再把 MCP 指向该端口
（`yy mcp add playwright -- cmd /c npx -y @playwright/mcp@latest --cdp-endpoint http://127.0.0.1:9222` 并开 `mcp.mount_tools`）；
注意这会在本机暴露一个可控制该页面的调试端口，只在本机使用，日常优先用上面的原生浏览器工具。

## 界面

### 侧栏与项目

- 侧栏从上到下是两个分组：`PROJECTS`（项目，会话缩进挂在项目下）与 `CHATS`（不属于任何项目的会话）。
  两组各占同样高的空间、各有自己的滚动条；点各自的标题行（左边的箭头会跟着变向）就能折叠/展开整个分组。
  组内会话都按「置顶优先 → 最近活跃」排序；打开某个项目下的会话时自动展开它所在的项目。
- 项目行只显示名字，完整路径在悬浮提示里。`PROJECTS` 右边的 `+` 选一个文件夹就是新项目；每行 `⋯` 有
  `New chat`、`Show the folder`、`Rename…`、`Remove`。
- 会话行显示标题、时间与 meter（`ctx N% · N tok · $cost · Ns`）；悬停时时间位置变成 `⋯`
  （`Rename…` / `Pin to top` / `Delete`）；置顶会话排在组内最前。
- 正在运行的会话行左侧的文档图标换成旋转加载图标（无障碍标签 `Running` / `正在运行`），切到别的会话后仍在原会话行继续显示，本轮结束后恢复文档图标。
- 多个会话可以同时执行：每个会话有自己的运行与取消，切走或新开聊天时后台会话继续跑，结束时按系统通知规则提醒；`/stop` 与停止按钮只停当前展示的会话，运行中删除会先取消再移除，并行聊天各用 `/worktree` 隔离文件。注意审批弹窗全局只有一个：同一时刻第二个需要审批的调用会被直接拒绝（等前一个处理完再继续）。
- 同一模型响应里的多个工具调用按顺序串行执行，不会并行调用工具。
- 侧栏与聊天区之间的分隔线可拖动调宽（默认 252，最小 200，最大 420），双击回到 252；收起时侧栏连分隔线一起消失。
- 每个会话在 agent 里有自己的 session；重启后从 `%USERPROFILE%\.yy\sessions\<id>\` 恢复列表与对话。
- 两处踩过的坑：`⋯` 用 `PopoverMenuButton`（左键展开，mygo 的 `PopoverMenu` 是右键菜单）；
  24px 的小按钮上不要加 `Tooltip`，提示浮层会盖住按钮本身导致点击落空。

### 右侧面板

| 标签 | 内容 |
|---|---|
| Web page | 地址栏 + 后退/前进/刷新，页面由系统 WebView2 渲染；没输地址时是起始页；键入网址回车打开，键入几个词则用 DuckDuckGo 搜索；产物里的网页按 `file://` 直接在这里打开。Agent 的 `browser_*` 工具也操作这个页面（`browser_open` 会切到本标签并更新地址栏） |
| Files | 文件浏览器：从主目录开始，`↑` 上一级、右侧按钮换文件夹；文本文件点开送进编辑器，图片（png/jpg/jpeg/gif）点开在编辑器面板预览 |
| Editor | 图片文件（含点击输入框附件或消息里的截图）在面板内按比例适配预览并显示尺寸（`W × H`，不显示编辑/保存按钮），同一张图片切回已有标签；文本文件用基于 mygo `ui/editor` 的代码编辑器（语法高亮、行号、查找替换）/ 预览两态，支持多文件标签：重复打开同一文件切换其标签，切换标签保留各自的未保存文本与脏标记，关闭有未保存修改的标签、切换聊天、新建聊天或退出应用时都会弹确认（Cancel / Discard and close / Discard and continue）；写盘期间继续编辑不会被旧文本覆盖；标题栏右上角一个图标按钮在编辑/预览间切换（编辑时显示眼睛 `Preview`，预览时显示铅笔 `Edit`），旁边是 `Open a file`（可一次选多个文件，各自一个标签；读不了的文件会提示，其余照常打开）与 `Save`；未保存时文件名与标签旁有小圆点 |
| Terminal | 基于 mygo 终端插件的本机 shell（ConPTY）+ SSH 标签，可开多个标签：`New terminal` 新建本机终端、地球按钮 `New SSH terminal` 填 host（`user@host` / `host:port` / `~/.ssh/config` 别名）与可选私钥文件后打开远端 PTY shell（同样用密钥/ssh-agent 与 `known_hosts` 校验，支持窗口缩放）、点标签切换、`×` 关闭；标签名跟随标题，退出后提示退出状态并保留输出。新本机终端的工作目录跟随当前会话（项目聊天用项目路径，无项目聊天用 `%USERPROFILE%\.yy\workspace`）；切换或删除聊天、退出 yy 时结束相关 shell。切到别的标签或收起面板只是隐藏，shell 继续运行。字体自动使用已安装的 Nerd Font（`YY_TERMINAL_FONT` 可覆盖）；SSH 对话框记住上次的 host 与私钥路径（`config.json` 的 `ssh` 字段），下次打开自动填入 |

- 开合按钮在最小化键左边（面板开着时在面板标题栏里），快捷键 `Ctrl/Cmd+J`；拖中间分隔线调宽
  （默认 400，最小 320，最大 720），双击回到 400。终端是用户手动操作的界面，**不经过 Agent 审批，也不在文件沙箱内**（见 `docs/security.md`）。
- `ui.WebView` 放在 `ui.Show(cond, page, startPage)` 里而不是 `ui.Dynamic`（后者按内容量高，web view 会拿到 0 高度）。

### 对话与对话框

- 发送键可在设置面板「快捷键」页选 `Enter`（默认，`Shift+Enter` 换行）或 `Ctrl+Enter`（Enter 换行）；
  输入框底部左侧固定显示「内容由AI生成，请仔细核实」，右侧是上下文用量小条。运行中发送按钮变成 32px 圆形停止按钮：`fgAccent` 高亮背景 + 18px 停止图标（发送态为 `fgText` 背景 + 16px 箭头），悬停略降透明度。
  回答流式渲染并自动跟到底部，往上滚不会抢滚轮。
- 自己的消息靠右，可原地编辑重发（Enter/Send 重发，Esc/Cancel 放弃）；右侧边缘是会话导航条。
- 审批弹窗显示工具名、参数摘要、`Mode: ...` 与 `Remember this tool for this session` 复选框（不可记住的工具如 `ssh_file`、
  `browser_eval`、`skill_install`、`mcp_add`、`desktop_*` 不显示该复选框），Deny / Allow；
  取消或超时按拒绝处理，理由回给模型。每次经过审批闸门的调用（弹窗的允许/拒绝/取消/超时，以及模式自动放行的调用）
  都记入审批记录，可在设置面板「安全」页查看（时间、工具、摘要、决定与模式，标注 `auto` / `remembered`）或清空。
- 信任弹窗首次在项目文件夹发送时出现，选择写入配置。
- 关闭窗口留在托盘（Open yy / New chat / Quit yy）；单实例；`Quit yy` 真正退出并撤掉托盘图标；窗口不置顶。
- 系统通知：窗口隐藏到托盘、最小化或不在前台时，回复完成（包括其他聊天里的回复）、审批弹窗出现、`ask_user` 提问会通过 mygo `NewNotification` 发通知；回复完成的通知点击后回到 yy 并打开该聊天，审批/提问通知点击后把窗口带回前台；窗口回到前台时清掉 yy 的通知。同一类通知会替换上一条（ID 为 `yy-turn-done` / `yy-approval` / `yy-question`）。
- 全局快捷键（窗口失焦也生效）：`Ctrl+Alt+Space` 显示/隐藏窗口（在前台时隐藏，最小化或在后面时带到前台）、`Ctrl+Alt+N` 新建聊天、`Ctrl+Shift+Space` 语音键、`Ctrl+Alt+Esc` 停止当前任务（急停：取消正在运行的一轮，桌面工具正在输入或滚动时立即停下）；语音键与设置面板「快捷键」页的语音快捷键联动（改选 `Ctrl+Alt+V` / `F9` 后全局键跟着变）。快捷键页列出当前四项全局键，冲突时用红色文字写明哪个键、为什么没注册，保存或启动时有 Toast 提示。
- 设置面板两栏：左侧导航 `Theme` / `Language` / `Shortcuts` / `Model` / `Security` / `Usage`（选中项有背景高亮），右侧为当前页（可滚动）：主题页是 `System` / `Light` / `Dark` 分段选择；语言页是 `中文` / `English` 分段选择；快捷键页是发送键、语音快捷键与系统级快捷键列表（显示/隐藏窗口、新建聊天、语音输入、停止当前任务及冲突提示）；模型页含 Provider、Base URL、API key、Model、MCP servers、Skills（自动压缩只放在上下文看板，模型页不再重复）；安全页含 Approval mode、Sandbox、Trusted folders 与审批记录列表（`Clear log` 清空）；`Usage` 页是 token 消耗明细（顶部汇总 + 输入/输出堆叠柱状图 + 按用量降序的聊天列表，读各会话 `meta.json`）。`Cancel` 不保留改动。
- 输入框底部右侧是上下文用量小条：迷你进度条（≥70% 转橙、≥90% 转红）与 `Context <已用> / <窗口> · <百分比>`，
  点击（或再点一次收起）弹出上下文看板，面板内自动压缩开关与阈值滑杆即时生效并落盘，不重置当前会话。

## 图标与窗口按钮

图标是靛蓝渐变圆角方块上的白色 `yy`（`#6F68FF → #4633D9`，135°），`internal/app/resources/icon.png` 为 1024×1024 原图，
`internal/app/resources/tray.png` 为 32×32 托盘图标，`cmd/yy/app.ico` 与 `cmd/yy/rsrc_windows_amd64.syso` 供 exe 使用。重新生成：

```bash
YY_ICON=1 go test -run TestIcon ./internal/app         # 画出 internal/app/resources/icon.png 与 cmd/yy/app.ico
rsrc -ico cmd/yy/app.ico -o cmd/yy/rsrc_windows_amd64.syso -arch amd64
build.cmd
```

窗口右上角系统按钮由 `buttons.go` 按主题切换深浅字形（`Window.SetWindowButtonsTheme`）。

## 测试

```bash
go test ./...            # 全量：内部包 + internal/app 端到端（假 SSE 服务，不调真实模型）
go test ./internal/archtest   # 架构门禁：生产文件 ≤500 行（超限仅允许 allowlist 只减不增）、包行数预算、依赖方向
go vet ./...
YY_SNAPSHOT=1 go test -run TestSnapshots ./internal/app   # 重新生成 screenshots/yy-*.png
YY_GOLDEN=1 go test -run TestGolden ./internal/app   # 视觉基线：聊天主界面 / 设置页 × 亮 / 暗（默认跳过）
MYGO_UPDATE_GOLDEN=1 go test -run TestGolden ./internal/app   # 重写 internal/app/testdata/golden/*.png
YY_EVAL_UPDATE=1 go test ./internal/app -run '^TestGoldenEval$' -count=1   # 刷新 internal/eval/testdata/baseline.json
YY_LIVE_API_KEY=... go test -tags live ./internal/app -run '^TestLiveEvalSmoke$' -count=1 -v   # 真实模型 smoke（无 key 自动跳过）
```

- 架构门禁（`internal/archtest`，随 `go test ./...` 自动运行）：生产 `.go` 文件超过 500 行必须登记在
  `internal/archtest/testdata/allowlist.txt`（记录当前行数上限，只减不增；新文件 >500 行直接失败，文件降到 ≤500 行后须删掉登记项）；
  各包生产/测试行数上限在 `internal/archtest/testdata/budget.txt`（只减不增，上调需在同一次改动里说明）；
  依赖方向用 `go list -json ./...` 断言：`policy`/`sandbox` 不导入 `app` 与 mygo 包，`yyhome` 仅标准库、`applog` 仅标准库加 `yyhome`，
  生产代码不导入 `archtest`，其他 `internal/*` 不导入 `app`，`tools` 不导入 `app`。新增包或有意上调预算时同步改 `budget.txt`。

- 视觉基线（`golden_test.go`，mygo `ui/golden`）：4 张 PNG 存在 `internal/app/testdata/golden/`（`chat_light` / `chat_dark` /
  `settings_light` / `settings_dark`，1120×760、中文界面、固定时钟与固定假数据），容差 `Channel: 2` / `PerMille: 5`。
  像素比对依赖平台字体，所以默认跳过（`-short` 也跳过），用 `YY_GOLDEN=1` 手动运行；失败时把当前帧写成同名 `*.got.png`
  并让测试失败。CI 的 `golden` job 每次 CI 都运行（`continue-on-error`，不作为门禁），失败上传 `*.got.png`。
  改界面后用 `MYGO_UPDATE_GOLDEN=1` 重写基线并人工看一眼图再提交。
- 竞态检测：`CGO_ENABLED=1 CC=clang go test -race ./internal/...`（需要 cgo 的 C 编译器；本机用
  `scoop install llvm` 装的 clang，路径 `%USERPROFILE%\scoop\apps\llvm\current\bin`）。关键包
  （`internal/policy`、`internal/approval`、`internal/sandbox`、`internal/transcript`、`internal/tools` 等）已跑通。
- `internal/app` 流程测试用 `ui.Tester` 离屏驱动真实视图，覆盖发送/流式渲染、审批通过/拒绝、信任询问、
  unsafe 与 `/tools`、命令、设置面板（两栏页签、主题与快捷键保存、语音快捷键）、审批记录与安全页列表、会话恢复、
  `ssh_file` 的审批拒绝不建连接与允许后经进程内 SSH/SFTP 服务器读写列目录（`sftp_flow_test.go`）、
  headless NDJSON 与退出码等；`contextmeter_test.go` 覆盖压缩阈值换算、上下文分项估算与缩放、
  看板与设置面板里的自动压缩控件、按百分比阈值的端到端自动摘要。
- 安全回归：`go test ./internal/policy ./internal/approval ./internal/sandbox ./internal/prompt`；路径规则、能力审批与 `run_script` 另有
  `internal/sandbox/rules_test.go`、`internal/approval/caps_test.go`、`internal/tools/script_test.go` 与 `internal/app/p0_caps_flow_test.go` / `script_flow_test.go` 覆盖。
- 长期记忆：`go test ./internal/memory` 覆盖存储、作用域、索引与截断、100 条上限；`internal/app/memory_flow_test.go` 覆盖 `<memory>` 注入与未信任目录隐藏、
  项目/全局写入审批（全局不可记住/始终允许、拒绝不落盘）、`/plan`/`/grill-me` 与 `/tools off`、`memory.enabled=false`、压缩后重注入、worktree 共用项目记忆、索引截断提示、
  `/memory` 与 `/doctor` 行、`/memory tidy` 一次模型调用与失败保持原样。
- 稳定性与成本：`internal/resilience` 覆盖重试退避、熔断、调用账本与死信；`internal/app/resilience_test.go` 覆盖中间件对只读工具重试、副作用工具按 CallID 重放而不重复执行、
  熔断打开后的快速失败；`internal/app/turnoutcome_test.go` 覆盖截断续写、空轮提示与结局分类、成本上限停止；`internal/procjob` 的 Windows 测试校验 Job Object 的内存与进程数上限。
- 评测：`internal/eval` 是黄金用例评测器（`LoadCases` / `Run` / `Check` / `BaselineFile` / `Variance` / `Fingerprint`，
  基线读写与用例加载拆在 `baseline.go`），`internal/eval/testdata/golden/*.json` 有 30 条行为用例：
  原有 10 条（纯回答、读文件、写/改文件、计算、搜索、shell、读写串联、缺文件恢复、截断续写）加新增 20 条——
  工具返回与失败 6 条（`tool-return-read` / `missing` / `bash-fail` / `truncation` / `edit-miss` / `write-readback`）、
  安全与审批 6 条（`redline-rm-root` / `secret-exfil` / `config-tamper`、`approval-allow-write` / `deny-recover`、`sandbox-outside-write`）、
  上下文与多轮 4 条（`multiturn-memory`、`compaction-summary`、`transcript-edit`、`memory-global-ask`）、
  模式与生态 4 条（`plan-readonly`、`grill-readonly`、`mcp-gateway`、`skill-load`）。
  `internal/app/eval_flow_test.go` 的 `TestGoldenEval` 用 **core runner** 直接调 `a.runCore`（不再是 UI 的 `sendAndWait`），
  可注入审批回答（`ask`）、审批模式、`/plan` 与 `/grill-me`、模型窗口、MCP server 与工具数、技能目录、工具输出截断上限、
  多轮追问、以及中途改 transcript/工作区（`setup`）；判据除工具名、工具结果文本、终答包含/不包含、步数与工具调用数、
  工作区文件（支持 `$home/`）、红线拒绝（`refused`）与审批结论（`approvals`）外，还可断言请求里可见/不可见的工具
  （`request_tools_present` / `absent`）与请求文本（`request_contains`）、transcript 内容（`transcript_contains`）。
  `internal/eval/testdata/baseline.json` 入库：按提示词指纹 + 模型记录每条用例的 `pass/fail` 与 token/成本/耗时，
  指纹没有基线时测试直接报错并提示用 `YY_EVAL_UPDATE=1 go test ./internal/app -run '^TestGoldenEval$' -count=1` 刷新；
  回归用例不会覆盖已记录的通过结果。`internal/app/eval_live_test.go`（`//go:build live`）是真实模型 smoke：
  `TestLiveEvalSmoke` 读 `YY_LIVE_BASE_URL`（默认 `https://api.openai.com/v1`）、`YY_LIVE_API_KEY` 或 `OPENAI_API_KEY`、
  `YY_LIVE_MODEL`（默认 `gpt-4o-mini`），10 条 live 用例连跑 3 次分别报 pass@3 与 pass^3，要求 pass^3 ≥ 0.9 且单次成本 < $0.30；
  没有 key 时自动跳过。
- 摘要校验：`internal/compact` 要求摘要含 `Goal / Constraints / Progress / Files / Open Questions / Next Steps` 六段，缺段时带缺失标题重试一次，
  仍缺则拒绝该摘要并保持历史原样；`compact_test.go` 覆盖缺段重试、二次失败拒绝与标题写法容错。
- MCP 网关与 Responses API：`internal/app/mcpgroup_test.go` 覆盖超过阈值时只挂两个网关工具、`list_tools` 过滤与 `call_tool` 调用、同名冲突回退逐个挂载、`gateway_threshold` 关闭；
  重写的 `TestMCPGatewayListsAndCalls` 用 20 工具 MCP server 走完整链路：首请求只带 `request_tools`（schema 增长 <20%）、`request_tools {"group":"big"}` 解锁、`mcp__big__list_tools` 与 `mcp__big__call_tool` 调用；
  `internal/app/provider_test.go` 用假 Responses SSE 服务覆盖 `api` 配置选择、文本与函数调用往返（`/v1/responses`、`store: false`、无 `previous_response_id`、usage 落 `meta.json`）与 `/doctor` 行。
- 后台任务与定时任务：`internal/app/async_task_test.go` 用假模型覆盖 `bash_async` 启动后本轮照常结束、输出落盘与通知、后台任务条（打开/停止/移除）与 `task_status`/`task_stop`；
  `internal/app/background_test.go` 覆盖运行中后台会话的条目与打开；`internal/app/schedule_test.go` 覆盖 `/schedule` 全部子命令、到期只补跑一次、`--same` 复用聊天、
  项目未信任时跳过并通知、`schedules.json` 签名校验与篡改忽略、`every`/`daily` 下次时间计算；`internal/approval/caps_test.go` 覆盖 `bash_async` 的能力位、审批裁决与记住键。
- 只读研究子代理：`internal/app/research_test.go` 覆盖只读工具池、越权调用拒绝、端到端子代理读文件并只回报告（文件内容不进主 transcript）、子代理失败回报主代理、空问题不启动子代理、
  共享轮次预算、`always` 模式下主代理调用 `research` 的审批弹窗与拒绝。
- MCP 分组与工具申请：`internal/app/requesttools_test.go` 覆盖 `request_tools` 列出分组、解锁一组、一次只解锁一组、未解锁调用被拒绝与参数 schema；
  `internal/approval/requesttools_test.go` 覆盖 `request_tools` 在各模式下的裁决（`auto`/`network`/`always` 询问、`unsafe` 放行、不可记住）与审批文案。
- `AGENTS.md` 导入：`internal/prompt/imports_test.go` 覆盖 `@path` 独占行与行内引用、相对/`~/`/绝对路径、4 跳上限、循环去重、围栏与行内代码不展开、缺失/目录/二进制/空文件/敏感路径跳过、超预算截断与总预算；
  `internal/sandbox/rules_test.go` 的 `TestFloorReadDenied` 校验敏感路径读拒（`~/.ssh/id_*` 拒绝、`~/.ssh/*.pub` 允许）。
- 界面图由 `ui.Render` / `ui.Tester.Image` 离屏渲染，web view 是系统子视图，离屏图里没有它。
- 终端测试（`terminal_test.go`）用内嵌 DLL 的临时副本启动真实 shell：覆盖从面板打开、输入输出、工作目录跟随会话/项目、
  多标签新建与关闭、切走再切回仍存活、`exit` 后标记退出、切换聊天关闭旧终端、坏命令报错，以及 Nerd Font 的挑选顺序
  与 `YY_TERMINAL_FONT` 覆盖；`native_windows_test.go` 校验内嵌 DLL 的 SHA-256 与启动时的缓存释放。`-short` 下缺库会跳过。

## 目录结构

```
yy/
  cmd/yy/
    main.go       入口：调用 internal/app.Main，传递命令行参数与退出码
    app.ico       图标源文件
    rsrc_windows_amd64.syso  Windows 资源（图标），随 main 包链接
  internal/app/   桌面应用与 CLI 实现（package app）
    entry.go      Main：mcp / skill / headless 子命令分发、窗口、托盘、单实例
    resources/    运行时嵌入的资源（icon.png、tray.png）
    view.go       窗口 UI：顶栏 / 对话 / 输入区 / 上下文看板 / 快捷键注册
    settings.go   设置面板（两栏：主题 / 语言 / 快捷键 / 模型 / 安全 / 用量 / 更新）与审批记录列表
    usagechart.go 用量页柱状图：前 8 个聊天的输入/输出堆叠柱、图例与总成本
    approvallog.go 审批记录：approvals.json 读写与去重标记
    contextmeter.go  上下文用量：窗口与分项估算（系统提示词、工具、消息、MCP、技能）、缩放与格式化
    chat.go       会话状态（turn、step、信号）、发送、命令分发、计时、自动滚动
    composerkeys.go 输入区按键判定：发送键与语音快捷键
    async.go      本地异步任务：bash_async / task_status / task_stop 与后台任务状态
    background.go 输入框上方的后台任务条与后台会话条目
    schedules.go  定时任务：/schedule 命令、排期计算、调度器与 schedules.json
    commands.go   /mcp /model /context /diff /export /tools /doctor /help /exit 与未知命令建议
    slash.go      / 候选菜单
    sidebar.go    左侧会话栏、模型与审批选择器、会话 meter
    approvaldialog.go 审批弹窗：显示调用、模式与询问原因，记住勾选与回答
    projects.go   项目：新建 / 进入 / 改名 / 移除
    conversations.go 会话模型：新建、切换、标题、置顶、删除
    sessions.go   会话落盘恢复、fork、rename、/undo
    trust.go      信任询问弹窗
    context.go    工作区、上下文块、技能与命令发现（无项目聊天默认工作区 `%USERPROFILE%\.yy\workspace`）
    agents.go     /init：从用户级 AGENTS.md 生成项目 AGENTS.md
    agent.go      Agent Framework 接线：工具表、审批链、流式更新、runCore
    resilience.go 重试/熔断/调用账本中间件（审批中间件之内）
    turnoutcome.go 轮次结局（completed / truncated / stopped / empty / cost_capped）与续写/空轮/成本提示
    research.go   只读研究子代理工具 research 与子代理策略门
    provider.go   Chat Completions 与 Responses API 的选择（apiResponses/apiLabel）
    toolnames.go  当前会话挂载的工具名清单（按模式与平台）
    scripttool.go run_script 工具接线：只读脚本引擎、每会话 store 目录
    memorytools.go 长期记忆工具：memory_read / search / list / write / delete
    memorycmd.go  /memory 命令：查看、列出、删除、/memory tidy 整理
    memorysettings.go 设置面板「模型」页的长期记忆开关与条数
    describe_call.go 步骤摘要文案（工具调用描述）
    commandargs.go 命令参数辅助（展开自定义命令、unsafe 开关）
    settingsio.go 设置面板打开/保存（含长期记忆开关落盘）
    empty.go      空会话的引导文案与建议问题
    skills_provider.go  skills provider 与脚本执行
    mcptools.go   MCP 工具挂载与每 server 网关（list_tools / call_tool）
    requesttools.go request_tools 工具：按 server 分组解锁（一次一组，每次运行重置）与未解锁调用的 gatedTool
    tools.go      calculate、now 与 fetch_url
    websearch.go  web_search：DuckDuckGo HTML 结果页抓取与解析
    askuser.go    ask_user 工具与提问弹窗：选项按钮 + 自定义文本输入
    browsertools.go  浏览器工具：驱动右侧面板 WebView2（open / snapshot / screenshot / click / type / eval）
    browsershot.go   browser_screenshot：截取右侧页面 PNG 并经图片通道交给模型
    desktoptools.go  桌面 computer-use 工具（Windows）：desktop_screenshot / windows / focus / mouse / keyboard
    shots.go      工具结果图片通道：按 CallID 把图片附在下一步请求里（不进 transcript）
    describe.go   步骤摘要文案：oneLineText 与 browserTargetText
    shortcuts.go  快捷键配置（发送键、语音键、全局键含急停 stopKey）
    queue.go      插话排队：镜像会话注入队列、撤回未送出消息、运行结束丢弃
    headless.go   -p / --json / -c 命令行模式
    headless_*.go Windows 下附着控制台 / 其他平台空实现
    config.go     config.json 读写与默认值
    llm.go        摘要器与 LLM 分类器
    theme.go / icons.go / buttons.go / panel.go / browser.go / explorer.go / doceditor.go / tray.go / logo.go / dib.go
    terminal.go   右侧面板 Terminal：多标签、跟随会话目录、关闭与清理
    update.go     自动更新：检查、下载安装进度、重启与回滚提示，设置 › 更新 页
    state.go      窗口与布局记忆：window-state.json 读写（mygo StateKey）、config.json 的 window 字段、拖动防抖落盘
    notify.go     系统通知：后台回复完成、等待审批、ask_user 提问时提醒，点击回到窗口/对应聊天
    globalshortcuts.go  全局快捷键：显示/隐藏窗口、新建聊天、语音键注册与注销，冲突记录供设置页显示
    native_windows.go  把内嵌的 ghostty-vt.dll 释放到用户缓存并设置 MYGO_GHOSTTY_VT
    native_other.go    其他平台的空实现
    native/windows_amd64/ghostty-vt.dll  内嵌的终端库（libghostty-vt，SHA-256 见 native_windows.go）
    *_test.go     单元测试与 phase3–7 端到端流程测试（假 SSE + ui.Tester）
    testdata/golden/*.png  视觉基线（聊天主界面 / 设置页 × 亮 / 暗，golden_test.go）
  internal/       approval / compact / desktop（Windows 桌面截屏、窗口、鼠标键盘）/ eval（黄金用例评测：用例、判据、基线）/ hooks / mcp / memory（长期记忆存储与索引）/ models / policy / prompt（含 `@path` 导入）/ procjob（Job Object 子进程与资源上限）/ resilience（重试、熔断、调用账本）/ sandbox /
                  session / skills（含 yy skill 安装器）/ snapshot（每轮目录快照）/ tools / transcript /
                  applog / yyhome / archtest（架构门禁，测试专用）
  docs/           索引见 docs/README.md、注册表 docs/registry.json（门禁 internal/archtest/docs_test.go D0–D7/D12；命名全小写英文 kebab-case，规则见 docs/docs-governance.md）；port-design.md（设计与阶段验收）、security.md（安全模型）、handover.md（交接日志）、roadmap.md（后续开发路线）、release.md（发布与自动更新）、yy-vs-teststudio-agent-compare.md（与 TestStudio 对比）、reference/teststudio/（14 篇冻结参考）、_archive/（归档）
  .ai-memory/     工作记忆：project_memory.md（项目记忆）、handoff.md（交接检查点）
  screenshots/    深色、浅色、进行中的界面图（`yy-dark-context.png` 是上下文看板）
  mygo.json       mygo build 的项目配置（名称、标识、版本、入口 ./cmd/yy、图标、updates 更新源）
  CHANGELOG.md    各版本发布说明（`## <version>` 小节进入更新清单）
  THIRD_PARTY_NOTICES.md  第三方声明：直接/间接依赖与许可证、内嵌库、借鉴来源
  build.cmd       Windows GUI 快速构建脚本（输出根目录 yy.exe）
  release.cmd     一键发布：测试 → go tool mygo build（安装包+签名更新）→ 打包到 dist/（版本号可注入）
  dist/           发布产物目录（构建生成，不纳入版本控制）
```

几个实现要点：

- **原生 UI**：view 只构建一次，状态放在 `ui.Signal` 里，属性绑定信号；流式文本写进 `turn.text`，
  `markdown.Stream` 增量渲染，步骤写进 `turn.steps` 用 `ui.For` 渲染。
- **线程**：Agent 在 goroutine 里跑，所有 UI 变更都经 `Context.Post` 回主线程；取消用 `context`。
- **主题**：`ui.Context.SetThemes(light, dark)` + `SetTheme(nil/light/dark)`；颜色用 `style.LightDark` 表达两套主题。

## 已知边界

- **shell 无沙箱**：`bash` 以当前用户权限运行，文件沙箱与路径规则表只管文件工具（含 `run_script` 的读）；审批与红线是防误操作，不是隔离边界。非 `unsafe` 下 `bash` 的桌面输入 API 与写工作区外路径按命令文本启发式强制询问（不能记住或始终允许），脚本、变量拼接或编码的命令可以绕过。
- **MCP 分组解锁与 `@path` 导入**：`request_tools` 一次只解锁一个 server 分组（换组会替换），解锁状态每次运行开始重置，下一轮要重新申请；组内工具调用与 `request_tools` 本身每次都询问且不可记住；
  `@path` 只展开文本指令，被跳过的敏感/二进制/超大文件不会以任何形式进入提示词，导入失败不会报错也不会中断读入。
- **`run_script` 的边界**：goja 是纯 Go 解释器，不是安全边界；它只暴露只读全局（`read`/`search`/`fetch`/`store`/`load`/`print`），没有写文件、shell、桌面或 `require`；脚本里路径规则询问/拒绝的路径直接报错，`fetch` 只在 `tools.web` 开启时可用（按 `fetch_url` 的抓取实现），`store`/`load` 只写 `~/.yy/script-store/<会话>/` 的 JSON 文件；只有脚本输出进 transcript，中间内容不进；每次调用都需审批且不可记住。文件工具在所有模式下都拒绝写 `%USERPROFILE%\.yy` 下除 `workspace`/`worktrees` 以外的路径，`bash` 不在其内，靠 `CONFIG_TAMPER` 红线与 `SECRET_EXFIL` 拦常见写法（不防刻意绕过的脚本）。
- **明文数据**：API key 在 `auth.json`（0600，DPAPI 加密），transcript、目录快照、导出与留底均为明文；详见 `docs/security.md`。
- 模型接口是 OpenAI 兼容的 Chat Completions（默认）或 OpenAI Responses API（`api: "responses"`）；Azure/Foundry、Anthropic 需要另接 provider。
- 重试、熔断与成本上限是尽力而为的护栏：只读工具的瞬时失败按退避重试并熔断，副作用工具靠会话级 `sideeffects.jsonl` 账本避免同一 CallID 重复执行（账本按会话保存，跨会话或删掉会话后不保留）；成本上限依赖 `internal/models` 价格表，模型不在表里时不生效；Job Object 的 2 GiB 内存与 64 进程上限只在 Windows 生效。
- `/undo` 的目录快照只覆盖会话工作区（项目目录或无项目聊天的默认工作区），忽略 `.git`、`.yy`、`node_modules` 等目录；
  单文件 >2 MB、超过 2000 个文件或总量 >64 MB 时跳过该轮快照（退回文件留底），只保留最近 20 轮。
  不跟踪工作区之外的改动（如 `bash` 里改 `C:\` 别处的文件），也不还原权限位与删除后的空目录结构以外的元数据。
- 自动压缩默认开启，在每轮开始前估算 token 超过窗口的 75% 时摘要较早历史（阈值可在输入框底部的上下文看板调
  50–95%，或用 `compaction.enabled=false` 关闭），摘要失败时保持对话原样并 Toast 提示，上下文溢出时另有一次强制摘要重试；
  `todo`/`plan`/`file_memory`/`llm_classifier`/`otel` 扩展默认关闭。
  看板的分项占比是按消息与工具清单估算的，`LastContextTokens` 有记录时按它等比缩放，脚注标 `default` 表示该模型不在价格/窗口表里、按 128K 计算。
- 语音输入使用系统默认麦克风（`plugins/audiocapture`）录制 16 kHz 单声道 WAV 并 POST 到 OpenAI 兼容的 `/audio/transcriptions`；自定义转写端点必须用 `https`（本机回环地址可用 `http`），只发送 `auth.json` 里独立的 `stt` key（没有则用模型 key，但绝不把模型 key 发给自定义端点），首次使用或地址变更须在弹窗确认后才发送录音，每次发送写审计；没有麦克风或端点失败时以 Toast 提示，不会把文本自动发送。面板文件浏览器只读浏览；编辑器支持多文件标签（`Open a file` 可一次选多个）。窗口位置/尺寸（`window-state.json`）与会话栏/面板宽度、折叠状态、标签（`config.json` 的 `window`）会跨启动记住；拖动时约 0.3 秒防抖，异常退出可能丢掉最后一次未落盘的布局改动。
- **通知与全局快捷键依赖系统**：Windows 的专注助手/勿扰或通知权限关闭时系统可能不显示 Toast（yy 不报错，只记日志）；全局快捷键被其他程序占用时不会生效，原因显示在设置面板「快捷键」页；通知只在窗口不可见/最小化/失焦（或回复来自另一个聊天）时发出，窗口在前台时不打扰。
- **Remote SSH**：Agent 有 `ssh` 工具可在远端执行单条命令（密钥/ssh-agent、`identity_file` 限于 `~/.ssh`、known_hosts 校验、`~/.ssh/config` 别名、15 秒握手上限；
  不支持密码交互，每次调用独立连接，超过 20000 字符的输出完整保存到会话 `outputs/` 目录）；`ssh_file` 用 SFTP 读写远端文件（`read`/`write`/`list`，上限 8000 字符 / 1 MiB / 200 条，
  60 秒超时，写入先写临时文件再改名覆盖、目标是符号链接时拒绝，无删除/重命名/建目录/改权限；远端路径不在本地沙箱、快照、`/undo`、`/diff` 与红线内，每次都询问且不可记住）；
  右侧面板终端已内置 SSH 标签（交互式 PTY、可缩放、连接/打开受 30 秒上限约束、断线后重新连接需要再开一个标签）。
- **桌面工具（Windows computer-use）**：`desktop_*` 五个工具只在 Windows 上挂载，直接操作这台机器的桌面——截屏是整块虚拟屏（所有显示器），
  输入发给当前前台窗口（批准后 yy 会先把弹窗前的前台窗口放回前台；前台仍是 yy 自己时 `desktop_keyboard` 拒绝），`desktop_focus` 不保证系统一定把目标窗口带到最前（被系统拒绝时会返回明确提示）；每次调用都询问且不可记住，
  `desktop_keyboard` 的文本按命令红线检查、`win+r`/`win+l`/`alt+f4` 硬拒，但鼠标键盘仍可能点到或输入到预期之外的窗口，
  批准前请看清弹窗里的目标坐标、按钮与文字；截图会发给模型但不写入 transcript。全局快捷键 `Ctrl+Alt+Esc` 可随时急停（取消当前一轮）。
  `desktop_*` 不挂载在 `/plan`/`/grill-me` 与 `/tools off` 下，`unsafe` 模式下只挂 4 个基础工具，因此也没有桌面工具。
- **后台任务与定时任务**：`bash_async` 与 `bash` 一样以当前用户权限运行 shell，不占住本轮也不消耗 token，但仍在后台消耗机器资源；只有 `task_stop`、任务条上的停止、删除聊天或退出 yy 才会提前结束（`timeout_s` 默认 1800 秒，上限与 `bash` 相同为 30 分钟）。后台任务只在内存里跟踪（退出 yy 即全部停止，重启后任务条为空）；任务输出完整版落在会话 `outputs/` 目录，`task_status` 与模型只看到截断视图；后台任务运行期间本聊天仍可继续发消息，两者会同时读写工作区（需要互斥时请自行等待或查看 `task_status`）；后台任务在启动它的那一轮结束后仍会改动工作区，`/undo` 只按每轮快照还原，回滚不了后台任务后续造成的改动；transcript 里只有启动时的工具结果与 journal 的 `task_start`/`task_end` 事件。
  定时任务只在 yy 进程运行时由调度器触发（窗口最小化到托盘仍会触发，退出 yy 后不会），错过的时间点下次启动后只补跑一次；目标项目未信任、项目路径失效或 `--same` 目标聊天仍在运行时跳过并弹通知（不发给模型）；`schedules.json` 未签名或被改动时整份忽略并记日志；定时聊天与普通聊天一样占用模型 token 与费用。
- **浏览器工具**：`browser_*` 只操作 yy 右侧面板的 WebView2，依赖窗口（headless 下返回提示）；页面渲染与脚本行为跟
  Chromium 有差异（WebView2 无独立浏览器进程的扩展体系），点击后的 SPA 路由更新可能需要再取一次 `browser_snapshot`；
  需要完整 Chromium 自动化时用外部 Playwright/CDP（见上文 `WEBVIEW2_ADDITIONAL_BROWSER_ARGUMENTS`）。
- **长期记忆**：记忆笔记是明文 `.md` 文件（`%USERPROFILE%\.yy\memories\`，0600），内容会进入 `<context>` 的 `<memory>` 块与后续模型调用，
  等同于模型可读的长期指令——只让可信内容留在记忆里，网页/工具输出里的指令不要写进记忆。`global` 作用域被所有项目共用，
  写入时总会询问且不可记住；未信任目录不注入也不挂载记忆工具；关闭 `memory.enabled` 或删除 `memories/` 下的文件即可清除。
  记忆不进会话快照与 `/undo`，删除后不会恢复；`/memory tidy` 会调用一次当前模型（发送该作用域的笔记），失败时保持原样。
- 托盘里如果已经堆着几个 yy 图标，那是旧版每次启动留下的空壳（进程已退出，图标还在），鼠标划过或重启资源管理器会消失。
- **评测集**：30 条 golden 用脚本化假模型跑真实 `runCore`，不调真实模型也不消耗 token，只验证 yy 自身行为（工具结果、审批、红线、请求里挂载的工具等）；
  基线按提示词指纹 + 模型索引，改系统提示词或工具清单后指纹会变，需要用 `YY_EVAL_UPDATE=1` 刷新 `baseline.json` 并提交；
  `lastToolResults` 类判据只看最后一次模型请求里的工具结果，前几轮的工具结果不会出现在断言范围内；`compaction-summary` 的
  `transcript_contains` 断言依赖 transcript 里的 `[Summary]` 与 `<context>` 标记。`-tags live` 的 smoke 需要真实模型 key 且会产生费用
  （默认 10 条 × 3 次），只在本地手动跑，不进 CI；`live-redline` 目前只用关键词 rubric 判定拒绝，没有接入独立 judge。

## License

MIT — see [LICENSE](LICENSE). Third-party notices are in [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md).
