# yy 安全模型

本文说明 yy 在安全上**做什么、不做什么**，以及使用时应守住的边界。yy 是一个本地桌面 Agent：
模型只能通过下面列出的工具影响这台机器，而每个工具都跑在当前登录用户的权限里。

## 一句话结论

- **shell 在 Windows 与 Linux 上有 OS 级沙箱**：`workspace_write`（默认）模式下，`bash`/`bash_async` 与 hooks 的命令以**低完整性、去特权的受限令牌**（Windows）或 **Landlock**（Linux）运行，内核只允许写会话工作区与 yy 每条命令的临时文件夹，其他位置只读；Windows 上 `~/.ssh`、`~/.aws` 等凭据目录对命令隐藏（细节与边界见第 1 节）。macOS 与其他系统上 shell 仍以当前用户权限直接执行，没有 OS 沙箱。<!-- commitment:sandbox-bash -->
- **子进程环境已清洗**：`bash`/`bash_async` 与 MCP stdio 子进程不整表继承父进程环境，启动前先经 `ScrubEnv`（`internal/tools/env.go`）去掉名字带 `KEY`/`APIKEY`/`TOKEN`/`SECRET`/`PASSWORD`/`PASSWD`/`CREDENTIAL`/`AUTH`/`COOKIE` 的变量（如 `OPENAI_API_KEY`、`GITHUB_TOKEN`、`DB_PASSWORD`、`GOOGLE_APPLICATION_CREDENTIALS`），只保留 `PATH`/`USERPROFILE`/`SystemRoot`/`TEMP` 等常规变量与 `SSH_AUTH_SOCK`（agent 管道句柄）；MCP server 在 `env` 里显式配置的变量照常传入。只按变量名匹配：值里带口令的连接串（如 `DATABASE_URL`）不会被识别，也不构成隔离。
- **审批是防误操作，不是隔离边界**：审批弹窗和红线表用来拦住手滑和常见危险命令，不构成安全沙箱，也不能替代系统权限或虚拟机隔离。
- **`bash` 驱动桌面输入与写工作区外单独询问**：非 `unsafe` 模式下，`bash` 命令若通过 Windows 输入 API（PowerShell `SendKeys`/`SendWait`、`SendInput`、`keybd_event`、`mouse_event`、`user32.dll`、`WM_CHAR`/`WM_KEYDOWN`/`WM_KEYUP`、`Add-Type`）模拟键鼠，一律询问并提示改用 `desktop_*`；若命令会写工作区之外的路径（`>`/`>>` 重定向或 `Out-File`/`Set-Content`/`Add-Content`/`New-Item`/`Remove-Item`/`Tee-Object`/`cp`/`rm`/`mkdir`/`tee` 等写命令，含经 `powershell -Command`、`cmd /c`、`bash -lc` 嵌套），也一律询问（原因显示工作区根）。这两类调用不能被「本会话记住」，弹窗也不出现「始终允许」；判断只是命令文本启发式，脚本或拼接路径可以绕过。
- **默认审批模式是 `ask`**（旧的 `network` 与 `always` 两种询问模式已合并为它，行为一致）：按能力裁决——工作区内的只读自动放行，写文件、执行命令、联网调用（`fetch_url`、`web_search`、`ssh`、`ssh_file`、`browser_*`、`bash`）与截屏/外部工具（MCP 工具、`desktop_*` 等）先弹窗询问；
  可切到 `auto`（只对危险调用与外部工具询问）或 `unsafe`（仅本次会话）。`unsafe` 是会话开关，不写入 `config.json`；在设置 › 安全里改选其他审批或沙箱模式并保存会立即退出 `unsafe` 并按所选模式生效（设置页会提示当前处于无限制模式）。审批弹窗打开时输入框下方的审批菜单被弹窗遮罩挡住，弹窗内「审批模式」一行可直接切换自动/询问/无限制：切换立即作用于当前回合的后续调用与之后的回合，当前这次调用仍由允许或拒绝决定，审批记录按切换后的模式记。<!-- commitment:default-network -->
- **默认只挂核心工具组**：新配置只挂载核心组（`read_file`/`write_file`/`edit_file`/`bash`/`rg`/`calculate`/`fetch_url`/`web_search`/`now`/`ask_user`/`bash_async`/`task_status`/`task_stop`，实测 13 个工具）；浏览器、桌面、长期记忆、SSH、脚本、安装、调研、资料库与 MCP 网关各组默认关闭，在 设置 › 模型 › 工具 或 `config.json` 的 `tools.<group>` 打开后才挂载（组表是唯一真源 `internal/toolsurface`，挂载、提示词工具行、审批分类与设置开关都读它）。下文各工具的安全约束在对应组开启时适用，关闭的组既不挂载也不出现在提示词里。旧配置没有 `tools.migrated` 标记时首次启动迁到核心面（写回 `"migrated": true`）并提示一次。
- **审批按能力裁决**：每个工具声明能力位（`fs.read` / `fs.write` / `exec` / `net` / `screen` / `cred` / `meta`），
  再按「能力 × 模式」决定放行或询问；`meta`（改 yy 自己的配置、规则、审批记录）在任何模式都硬拒。
  默认模式 `ask` 下，写文件、执行命令、联网、截屏/桌面操作与外部工具先弹窗询问，工作区内的只读放行；
  `auto` 只对危险调用与外部工具询问；`unsafe` 全部放行（红线与 `meta` 除外，仅本次会话）。
- **文件沙箱只管文件工具**：`workspace_write` 限制 `read_file` / `write_file` / `edit_file` / `rg` 的路径（解析 symlink/junction 后判定，链接指向工作区外一律拒绝），不管 `ssh_file` 的远端路径；`bash` 在 Windows 与 Linux 上由第 1 节的 OS 级沙箱约束（可写范围同为工作区 + 每命令临时文件夹），其他系统上不受限。**所有模式**（含 `off` 与 `danger_full_access`）下，文件工具都不能写 `%USERPROFILE%\.yy` 下除 `workspace`/`worktrees` 以外的路径（`config.json`、`hooks.json`、`approvals.json`、`auth.json`、`sessions/` 等），同样解析 symlink/junction 后判定。
- **路径规则表（按路径 × read/write/delete）**：文件工具与 `run_script` 的 `read`/`search` 在沙箱边界之外还过一张规则表，分四层：`floor`（代码内置、用户规则不能放宽：SSH 私钥拒绝、`~/.ssh/*.pub` 只读、`~/.gnupg`/`~/.aws`/`~/.azure`/gcloud 拒绝、浏览器 cookie 与保存的登录拒绝、启动目录拒绝、Windows/Program Files/ProgramData 只读、`~/.yy` 数据目录与规则文件拒绝、工作区内 `.git/hooks` 与 `.git/config` 只读、`.env`/`.env.*` 询问）、用户层（`%USERPROFILE%\.yy\sandbox_rules.json`）、`preset`（工作区读写、`node_modules`/`dist`/`build` 与各类开发缓存目录放行）、默认（read 放行，write/delete 询问）。路径按字面与解析链接后的真实路径双路匹配，规则先于能力默认；规则拒绝不弹窗、直接拒绝并写审计（`file`/`refused`，detail 带规则 id 与说明），规则询问在弹窗里显示规则 id 与原因；`/undo` 与快照恢复也按同一张表检查写/删。
- **默认工作区失败即关闭**：无项目聊天的默认工作区 `%USERPROFILE%\.yy\workspace` 创建失败时不回落用户主目录或当前目录，文件/命令工具直接报错（不会把 `.ssh` 等当成“工作区内”）。
- **hooks 在独立文件且带签名**：生命周期钩子存 `%USERPROFILE%\.yy\hooks.json`，不在 `config.json` 里；shell 命令改写 `~/.yy/config.json`、`hooks.json`、`approvals.json`、`auth.json` 命中 `CONFIG_TAMPER` 红线，任何模式都硬拒——除完整路径与常见写命令外，也覆盖“先 `cd` 进 `~/.yy` 再只写文件名”、`[IO.File]::WriteAllText`、`curl -o` / `wget -O` / `Invoke-WebRequest -OutFile`、`mklink`/`ln -s` 指向 `~/.yy`，以及经 shell 调用 `yy mcp add/remove`、`yy skill add/install/remove`。文件工具一侧由沙箱兜底；shell 一侧在 Windows 上由 OS 级沙箱兜底（Low 完整性写不了 Medium 文件，见第 1 节），Linux 上由 Landlock 写限制兜底，其余系统仍无沙箱。`hooks.json` 由 yy 用 `%LOCALAPPDATA%\yy\seal.key`（DPAPI 封装的 HMAC 密钥，在 `~/.yy` 之外）签名：签名缺失或不符时其中的 hooks 一律不运行，设置面板「安全」页只列出各命令的 sha256 前 16 位，确认（`Confirm hooks`）后才重新签名生效。`config.json`、会话/快照/留底的 `meta.json` 同样签名，未签名的 `config.json` 按默认配置读取。每次 hook 运行都会写审计（事件名、结果、命令 sha256 前 16 位，不记命令全文）。`pre_bash` 在每条 `bash`/`bash_async` 前运行，`pre_tool` 在**每个**工具调用执行前运行（工具名在 `YY_TOOL`、参数 JSON 在 `YY_TOOL_ARGS`，排在审批弹窗之前）；两者非零退出、超时或启动失败都会拒绝该命令/调用并把 stderr 作为理由回给模型，其余五个事件失败只忽略。`post_tool` 在工具执行后运行，只观察不阻断（结果摘要经 `YY_TOOL_RESULT` 传入、截断到 2000 字符，`YY_TOOL_OK` 为 `1`/`0`）；`pre_compact` 在自动或溢出强制压缩前运行，同样只观察。每条 hook 可设 `matcher`（空或 `*` 匹配全部，`mcp__*` 这类尾部通配按前缀匹配，否则按工具名精确匹配）与 `timeout_seconds`（默认 30 秒），不匹配的 hook 不启动子进程。<!-- commitment:pre-tool-block --><!-- commitment:unsigned-hooks -->
- **审计日志带密钥哈希链**：`audit.jsonl` 每行记录前一行哈希与本行 HMAC（密钥 DPAPI 封装在 `%LOCALAPPDATA%\yy\audit.key`），外部锚点 `audit.anchor` 记住最后一行，写入经跨进程锁串行化；改写、删除或截断都会被 `Verify` 检出。窗口启动与 headless 启动都会校验（不通过时 Toast/系统通知或 stderr 警告），导出前也会校验。
- **会话文件夹有进程锁**：锁文件在 `%LOCALAPPDATA%\yy\locks`（按会话目录真实路径的小写哈希命名），不在聊天文件夹里；窗口只锁当前显示或正在运行的聊天（后台聊天结束后释放，其他聊天 `yy -c` 仍可继续），同一时刻只有一个 yy 进程能写同一聊天（GUI、`yy -c` 或两个 headless 互斥），第二个进程收到“在另一个 yy 进程中打开”的明确提示。
- **同一文件夹同时只有一个聊天在写**：每个聊天回合运行期间按工作区文件夹取一把非阻塞独占锁（`%LOCALAPPDATA%\yy\locks\ws-<hash>.lock`，同进程与跨进程都互斥；只读侧栏对话不取锁，用 `/worktree` 单独开工作树的聊天因根目录不同互不阻塞）。同一文件夹的第二个聊天（窗口、远程、定时任务或 `yy -c`）在该回合结束前会收到“另一个聊天正在这个文件夹里运行”的错误，不会排队；`/undo` 取同一把锁，并且当快照之后另一个聊天在同一文件夹写过文件（快照或跳过标记记录了文件夹）时拒绝恢复，不删不改任何文件。这只是互斥，不是版本号合并。
- **未信任目录不加载 AGENTS.md 与项目 skills**：项目里的 `.yy/commands`、`.agents/skills`、`.yy/skills`、`AGENTS.md` 只在信任后读取。
- **密钥文件 0600 且 DPAPI 封装**：模型 API key 与可选的独立语音转写 key 单独存在用户配置目录的 `auth.json`，用 Windows DPAPI 加密（只有当前 Windows 账户能解开），不写进 `config.json`；旧版本留下的明文 key 首次读取时自动封装。会话 transcript 仍是明文。
- **红线永不越过**：所有模式（含 `unsafe`）下，命中红线表的命令都在进入审批前被硬拒，工具不会执行；每次硬拒都写审计（`redline`，含规则代码）。
- **`ssh` 是在另一台机器上以你的密钥执行命令**：`ssh` 工具经 SSH 协议在远端主机运行一条命令，认证只用
  `~/.ssh` 私钥或 ssh-agent（`identity_file` 解析链接后必须仍在 `~/.ssh` 内），TCP 连接与握手受 15 秒上限约束，
  主机密钥按 `~/.ssh/known_hosts` 校验；它同样受审批与红线/危险命令规则约束，
  但远端主机上的权限与文件不受本机沙箱保护（见第 5 节）。
- **`ssh_file` 用你的密钥读写另一台机器上的文件**：`ssh_file` 经 SFTP 在远端主机读/写/列目录（`read`/`write`/`list`），
  认证与主机密钥校验同 `ssh`；每次调用都需审批（`auto`/`ask` 询问，`unsafe` 放行）且**不可「本会话记住」**；
  远端路径不受本地沙箱、每轮快照、`/undo`、`/diff` 与红线约束（不是命令工具，不执行远端命令）；`read` 最多 8000 字符、
  `write` 最多 1 MiB、`list` 最多 200 条，单次调用 60 秒超时（握手 15 秒）；`write` 先写同目录临时文件再改名覆盖
  （优先 OpenSSH `posix-rename`），目标是符号链接时拒绝；不提供删除/重命名/建目录/改权限（见第 5 节）。
- **语音输入只把录音发给你确认过的端点**：语音转写默认复用模型端点与 `whisper-1`，也可在设置里单独配置
  `stt.baseURL`/`stt.model` 与独立的 `stt` key；自定义端点必须用 `https`（本机回环地址可用 `http`），只发送
  `auth.json` 里它自己的 key（绝不发送模型 key），首次使用或地址变更后须在弹窗里确认才发送录音，每次发送都写审计（见第 5 节）。
- **右侧面板终端是用户手动操作**：不经过模型、不经过审批、不受红线表与文件沙箱限制，以当前用户权限运行本机 shell；
  终端库 `ghostty-vt.dll` 内嵌在 `yy.exe` 里，启动时校验并释放到用户缓存（见第 6 节）。
- **浏览器工具在页面里以你的登录态行动**：`browser_open` / `browser_snapshot` / `browser_screenshot` / `browser_click` /
  `browser_type` / `browser_eval` 操作右侧面板的 WebView2 页面；它们都需审批，`browser_eval` 可执行任意页面脚本（带着你在这站点的
  cookie/会话），在 `auto` 模式下也会询问；`browser_screenshot` 把页面画面（PNG）作为图片发给模型（随该步一次，不进 transcript）；
  网页内容本身可能包含提示词注入（见第 5 节）。返回图片的 MCP 工具结果同样以图片交给模型。
- **`run_script` 用只读脚本折叠多次工具调用**：`run_script` 在进程内的 goja（纯 Go JavaScript 解释器）里跑一段只读脚本，
  全局只有 `read` / `search` / `fetch` / `store` / `load` / `print`（`console.log`），没有写文件、shell、桌面或 require；
  只有脚本打印的内容（及最后一个表达式的值）回到模型，中间读到的文件与搜索结果不进 transcript。
  脚本里 `read`/`search` 的路径按路径规则表检查：规则拒绝**或询问**的路径（`.env`、SSH 私钥、`~/.yy` 数据等）在脚本里直接失败，不会弹窗；
  `store`/`load` 的键限 `[A-Za-z0-9][A-Za-z0-9._-]{0,63}`，数据存在 `%USERPROFILE%\.yy\script-store\<会话>\`（工作区外，不进快照；每会话 4 MiB 上限，写入超限时按修改时间淘汰最旧的值；删除聊天时删除该会话目录）。
  限制：脚本 ≤64 KiB、墙钟 30 秒、输出 ≤32 KiB（打印超 1 MiB 立即中断）、调用栈 1024、单个值 ≤256 KiB、store 总量 ≤4 MiB；
  `run_script` 按外部工具审批（`auto`/`ask` 每次询问，`unsafe` 放行）且**不可「本会话记住」**，`/plan` 与 `/tools off` 下不挂载。
  goja 不是安全边界：这些限制只防失控与误读，不构成隔离（见第 5 节）。
- **token 与循环护栏**：每轮工具调用预算从 `tools.max_calls_per_turn`（默认 60；设置提供 30 / 60 / 120 / 不限四档，`-1` 表示不限次数）起步，并按本回合的上下文占用与成本进度动态收紧：两者都不超过 70% 时用满额度，之后线性缩小，到 100% 时降到 10 次（下限，不会低于 1）；「不限」（`-1`）不随占用收紧、也不按次数拒绝调用，但仍受单轮费用上限、墙钟上限与循环守卫约束；用掉有效额度的 70% 时在工具结果末尾附一句提醒让模型收尾，超限调用不执行并提示模型回答，再次超限停止本轮工具循环；预算耗尽导致的停轮记为 `tool_budget`，回复下方提供「继续」按钮，点击开始新一轮并重新计算预算（不自动续跑）；`fanout` 分支预算为 20 次；运行中的任务队列（排队消息、插话标记与展开状态）只保存在进程内存中，不写入磁盘、不跨重启；循环守卫看最近 6 次已完成调用：同参同结果的第 2 次附加提示，第 3 次直接停止本轮工具循环（覆盖 A,B,A,B 交错重复；成功截图不算重复）；`tools.max_turn_seconds` 可设单回合墙钟上限，到点停止本回合并保留进度；`yy.log` 只记录每次模型调用的 token 数与 `warning:`（不含提示词与消息文本）；截图长边超过 1600 px 先降采样，`<skills>` 索引 ≤1000 字符。护栏只减少失控开销，不改变审批、红线与沙箱的判定。
- **判定只走确定性代码，模型不参与判定**：红线表（`internal/policy`）、路径与沙箱规则（`internal/sandbox`）、审批能力表（`approval.DecideCall`/`CapMeta`）、幂等台账（`internal/resilience`）都是可测试的确定性代码；模型只提出工具调用与参数，不能改判规则，也不能用自然语言解释绕过它们。台账按 `(tool, args digest)` 时间窗拦截疑似重复副作用（成功 `write_file`/`edit_file` 之后的同一调用算新动作，不再拦）；模型请求的瞬时失败（传输错误、5xx、限流 429（非配额/计费类），或 4xx 但响应体不是 API 错误对象——网关或代理返回的页面）由传输层重试：配了 `retry_model` 时换到备用模型重发一次（只换那一次请求的模型名，后续请求仍钉主模型），没配时在同一模型上重试，最多 4 次（连同首次共 5 个请求）。等待时间取 `Retry-After`（整数秒，封顶 30 秒），没有则用抖动退避：第 1 次 0.8–2 秒，之后每次翻倍，封顶 20 秒；配额/计费类 429、401/403 与响应体是规范错误对象的其他 4xx 不重试；等待期间对话状态行显示「模型请求失败（原因），x 后重试（第 n/m 次）」，成功后清除。
- **侧栏对话只读**：`/side` 打开的旁支会话跑在独立只读代理上（`researchTools` 白名单 + `readOnlyGate` 失败即拒，不弹审批，不挂写文件、命令、桌面、MCP 或 `ask_user` 工具），不写主线 transcript（主线只多一条 `side` journal 事件），`meta.side` 标记使其在关闭或下次启动时被删除、不参与恢复，`/fork` 与 `/worktree` 拒绝侧栏对话。<!-- commitment:side-readonly -->
- **桌面工具直接操作这台 Windows 机器的桌面**：`desktop_screenshot` / `desktop_windows` / `desktop_focus` / `desktop_mouse` /
  `desktop_keyboard` 与 v1 的 `desktop_uia` / `desktop_window` / `desktop_clipboard` / `desktop_procs` 只在 Windows 上挂载：
  截取整块虚拟屏（所有显示器）、列出并聚焦顶层窗口、移动/点击/滚动鼠标、向当前前台窗口输入文本或按键；
  `desktop_uia` 通过 UI Automation 读窗口控件树并按 ref 执行 invoke/set_value/get_value/wait_for（单次最多 300 个控件、深度 ≤8），
  `desktop_window` 移动/缩放/关闭/最小化/最大化/还原窗口或列出显示器，`desktop_clipboard` 读写/清空剪贴板文本（≤20000 字符），
  `desktop_procs` 列出进程或结束一个进程（拒绝 PID 4 与 yy 自身）。
  九个工具都按外部工具审批（`auto`/`ask` 每次询问，`unsafe` 放行）且**不可「本会话记住」**；`/plan` 与 `/tools off` 下不挂载；
  `desktop_keyboard` 的 `type` 文本按命令红线检查（`explainText`），`win+r`（打开「运行」）、`win+l`（锁屏）、`alt+f4`（关闭前台窗口）
  三个组合键硬拒；`desktop_procs` 结束 PID 4（系统内核进程）硬拒（`DESKTOP_PROTECTED_PROCESS`）；`desktop_screenshot` 的画面（PNG）作为图片随该步发给模型，不进 transcript。鼠标键盘输入发给当时的前台窗口，
  可能落到预期之外的窗口（见第 5 节）。审批按钮在 yy 窗口里，点 Allow 会让 yy 成为前台，所以批准后 yy 先把弹窗前的前台窗口
  放回前台再执行工具；若那时前台仍是 yy 自己，`desktop_keyboard` 直接拒绝而不是把字打进 yy 的输入框。桌面红线只约束
  `desktop_keyboard`；`bash` 里通过 PowerShell `SendKeys`/`SendWait`、`SendInput`、`keybd_event`、`mouse_event`、`user32.dll`、
  `WM_CHAR`/`WM_KEYDOWN`/`WM_KEYUP`、`Add-Type` 等 Windows 输入 API 模拟键鼠的命令在 `unsafe` 之外一律询问（提示改用 `desktop_*`），
  且不能记住或始终允许（见第 2 节）；文本匹配可被脚本或编码绕过，需要严格把关时请切到 `ask`（写入、命令与联网都问）或 `/plan`（只读）。
- **安装类工具写入 `.yy` 配置目录**：`skill_install` 把粘贴的 SKILL.md 写进 `%USERPROFILE%\.yy\skills\<名>\SKILL.md`，
  `mcp_add` 把 server 写进 `config.json` 的 `mcp_servers`；两者在文件沙箱之外，属 `install` 工具组、默认不挂载，
  在 设置 › 模型 › 工具（或 `config.json` 的 `tools.install`）打开后也只在正常模式下挂载，每次调用都按外部工具审批
  （`auto`/`ask` 询问，且不可「本会话记住」或「始终允许」；`unsafe` 模式只挂基础工具，不含这两个工具；
  `/plan` 与 `/tools off` 下同样不挂载），`mcp_add` 的 stdio 命令还过红线检查；安装的 skill 会成为后续会话的指令、
  MCP server 之后以当前用户权限运行（见第 5 节）。
- **长期记忆是模型可读写的明文文件**：`memory_read` / `memory_search` / `memory_list` / `memory_write` / `memory_delete` 读写
  `%USERPROFILE%\.yy\memories\` 下的 `global\`（所有项目共用）与 `projects\<slug>-<sha8>\`（每个项目一份，`/worktree` 共用项目目录）。
  记忆开启且目录受信任时，每个聊天的首条消息 `<context>` 注入 `<memory>`（两个作用域的索引，不含全文），压缩摘要后重新注入；
  未信任目录不注入、不挂载记忆工具。项目作用域的写入按 `fs.write` 能力审批（`auto` 放行、`ask` 询问，可按笔记名记住）；
  **写入全局作用域在任何模式（除 `unsafe`）都询问，且不能记住或「始终允许」**（弹窗不显示授权方式选项）。记忆文件是明文、
  会进入后续模型调用，等同于模型可读的长期指令，只让可信内容留在里面；`/memory` 可查看、删除或整理（`/memory tidy` 会调用一次模型）。

## 1. shell：Windows 与 Linux 有 OS 级沙箱，其他系统没有

`bash` 工具通过本机可用的 shell 执行模型给出的命令：

- Windows 上依次探测 `pwsh`、`powershell.exe`、Git Bash；
- 其他系统使用 `bash -lc`（或本机可用的 shell）。

**Windows（`workspace_write` 模式，默认）**：`bash`/`bash_async` 与 hooks 的命令在 `internal/ossandbox` 的 OS 级沙箱里运行。
子进程用 `CreateRestrictedToken` 从 yy 自己的令牌派生（去掉除 `SeChangeNotifyPrivilege` 以外的全部特权、
禁用 Administrators 组的允许检查），再把完整性级别降到 **Low**。内核的强制完整性控制（MIC）因此拒绝对任何
Medium 对象（用户文件与目录的默认标签）的写入、改名与删除，无论命令调用的是哪个 API、是脚本还是编译出来的
程序；读取仍按你的权限放行，所以程序照常加载。可写范围只有两处：会话工作区文件夹与 yy 每条命令新建的临时
文件夹（`TMP`/`TEMP`/`TMPDIR` 指向它，命令结束后删除）。yy 给这两个文件夹打上可继承的 Low 标签
（`icacls <文件夹>` 里显示 `Mandatory Label\Low Mandatory Level:(OI)(CI)(NW)`，已有文件会被继承更新），
普通程序不受影响。

**含 yy 自身程序的文件夹不会被标 Low**：Windows 按可执行文件的标签决定进程完整性，被标 Low 的文件夹里的
`yy.exe` 会继承 Low，下次启动时 yy 就以低完整性运行，设置档案随之切到 `%USERPROFILE%\AppData\LocalLow\yy`
（`internal/yyhome`；那里的旧副本封签对不上时会报 `... is not signed by yy`）。所以 `checkWritable` 在打标签前
拒绝任何包含运行中程序所在目录的可写文件夹（`ownProgramDirs`，跟随链接解析；报错含 `holds yy's own program folder`，
提示从项目外的文件夹运行 yy 或把构建产物放到独立目录）。若目录已被标 Low（旧版本或手动 `icacls` 所致），
对它执行 `icacls <文件夹> /setintegritylevel (OI)(CI)M` 可让目录与其中的文件回到 Medium。

**凭据目录对命令隐藏**：`~/.ssh`、`~/.aws`、`~/.gnupg`、`~/.kube`、`~/.azure`、`~/.docker`、`~/.netrc`、
`~/.git-credentials`、`~/.config/gh`、`~/.config/gcloud` 与 `~/.yy/auth.json`（存在才处理）会打上比 Low 高一档的
可继承标签（`S-1-16-4097`，`NO_READ_UP | NO_WRITE_UP`）：Low 子进程既读不了也改不了，而你自己（Medium）的
`ssh`、`git`、编辑器照常读写，目录里新生成的文件（如 `ssh-keygen` 写出的密钥）也自动继承。想恢复原状可对目录执行
`icacls <目录> /setintegritylevel (OI)(CI)M`。这只覆盖上面这些固定位置，其他敏感文件（如 `~/.config/…` 里自建的
凭据）仍按第 1 节的「只拦写、不拦读」边界处理。

**网络（默认允许）**：OS 沙箱本身不拦网络。在设置「安全 › 沙箱」把「命令网络」设为**阻断（代理）**（或
`config.json` 里 `"sandbox_network": "block"`）后，沙箱内命令的 `HTTP_PROXY`/`HTTPS_PROXY`/`ALL_PROXY`（含小写与
`NO_PROXY`）被指向死端口 `http://127.0.0.1:1`，遵守代理变量的 HTTP 客户端会立刻失败。这是**软约束**：不读代理
变量的程序（裸 socket、`curl --noproxy`、git over SSH 等）仍可联网，真正的断网需要防火墙或过滤驱动。

第一次执行前 yy 会跑一次**探针**（`Probe`）：用同一个令牌起一个子进程，确认它能运行、能写可写文件夹、写不了
用户主目录里的哨兵文件、还能读它、并且读不了打了隐藏标签的文件；探针失败则**拒绝执行命令（Fail-Closed）**，
绝不悄悄退回裸跑。探针结果按可写与隐藏路径集合缓存（`Check`）。`off`、`danger_full_access` 与 `unsafe` 模式
不套 OS 沙箱（与文件工具的沙箱模式一致）。

诚实的边界：

- **只拦写、不拦读（凭据目录除外）**：除上面列出的凭据目录外，模型仍可让命令读取你账号能读的文件
  （其他敏感路径靠红线 `SECRET_EXFIL`、审批与路径规则，不是 OS 沙箱）。
- **网络默认不拦**：见上，`sandbox_network: "block"` 只是代理软约束，不是防火墙。
- **已标 Low 的位置仍可写**：例如 `%USERPROFILE%\AppData\LocalLow`，内核分不清 yy 的 Low 子进程与其他 Low 进程。
- **工作区里的程序会被标 Low**：可写文件夹本身带可继承的 Low 标签，放在工作区里的程序（模型生成或别人给的 exe）之后启动时以低完整性运行；yy 只拒绝包含自己程序目录的文件夹，其他程序被标 Low 是这套机制的副作用，恢复用 `icacls <文件夹> /setintegritylevel (OI)(CI)M`。
- **环回控制面不信任本机来源**：远程接管开启后，`GET /devices` 与环回 `DELETE /devices/<id>` 需要进程内随机管理令牌（`X-YY-Admin`），Low 子进程连上 127.0.0.1 也拿不到；手机删除自己走设备令牌（`DELETE /devices/<自身 id>`），中继隧道来的请求仍一律不按环回处理。
- **不保护命名管道与 COM**：文件与注册表写入受 MIC 约束（Low 写 HKCU/HKLM 被拒绝），命名管道与 COM 对象不在其列。
- **hooks 与 bash 用同一套沙箱**：`workspace_write` 模式下 `hooks.json` 的命令同样走 OS 沙箱（工作区与临时文件夹
  可写、凭据目录隐藏），仍受运行时程序黑名单与审计约束；`pre_bash` 钩子失败照样拒绝命令，`pre_tool` 钩子失败照样拒绝工具调用。
- **Git Bash 与另一个 MSYS2 程序同开时沙箱内起不来**：MSYS2 运行时把共享内存放在 `\BaseNamedObjects` 下的目录对象里，
  普通（Medium）MSYS2 进程先创建它时带 Medium 标签，Low 沙箱令牌打不开（`NtCreateDirectoryObject ... 0xC0000022`）。
  此时沙箱内 Git Bash 启动失败，yy 会返回明确错误提示：关掉其他 Git Bash/MSYS2 窗口、改用 PowerShell，或关掉 OS 沙箱；
  没有其他 MSYS2 进程时沙箱内 Git Bash 自己创建该对象并正常运行。
- **Linux 只拦写、不隐藏**：Linux 后端用内核 Landlock（需 5.13+，`ossandbox.Supported()` 在无 Landlock 的内核上为
  false，命令按原样运行）：子进程只能写工作区与临时文件夹，读不受限，凭据目录不隐藏（Landlock 是白名单，无法
  在不隐藏整个主目录的前提下单独排除子目录）。实现方式是 yy 把自己作为辅助进程重新拉起（`YY_OS_SANDBOX_EXEC`），
  由它在 exec 真正命令前给自己套上 Landlock。探针同样 Fail-Closed。
- **macOS 与其他系统没有实现**：`internal/ossandbox` 返回 `ErrNotSupported`，`bash` 仍以当前用户权限运行，
  只有路径规则与审批。

**macOS 与其他系统**：命令以当前用户权限运行，工作目录是会话项目文件夹（无项目时是主目录）。它可以读写你有权限的
任何文件、访问网络、启动子进程。yy 没有容器、没有低权限账户、没有系统调用过滤，也没有把命令放进
虚拟机。想获得真正的隔离，请自行在受限账户、容器或虚拟机里运行 yy。

子进程启动前，yy 会把继承的环境变量清洗一遍（`internal/tools/env.go` 的 `ScrubEnv`）：名字带凭据含义的变量
（`*_API_KEY`、`*_TOKEN`、`*_SECRET`、`*_PASSWORD`、`GOOGLE_APPLICATION_CREDENTIALS` 等）不会传给 `bash`/`bash_async`
与 MCP stdio 子进程，只留常规路径变量和 `SSH_AUTH_SOCK`，所以模型执行 `env` 看不到你在自己 shell 里导出的 key。
这是按变量名过滤：值里带凭据的变量（如带口令的连接串）仍会传下去；MCP server 自己 `env` 里配的变量也照常传入。

`workspace_write` 对文件工具（`read_file` / `write_file` / `edit_file` / `rg`）是路径规则 + 沙箱边界，阻止通过 `..`
或绝对路径走出工作区；Windows 上 shell 另有上面的 OS 级沙箱，其他系统上 shell 不受限。
无论沙箱是 `workspace_write`、`off` 还是 `danger_full_access`，文件工具都写不了 `%USERPROFILE%\.yy`
下除 `workspace`/`worktrees` 以外的文件（配置、hooks、审批记录、`auth.json`、会话记录）；这条限制在文件层，
Windows 上 shell 因 Low 完整性同样写不了这些 Medium 文件（另有红线 `CONFIG_TAMPER` 拦常见写法），其他系统上只靠红线与 `CONFIG_TAMPER`。

## 2. 审批是防误操作，不是隔离边界

每次工具调用先经过两层：

1. **红线 Guard（硬拒）**：`internal/policy` 的纯规则表检查命令，命中红线（格式化/分区、`rm -rf /` 与
   PowerShell `Remove-Item -Recurse C:\` / `$env:USERPROFILE` 一类无界删除、关机重启、凭据外发等，
   回归表 112 条，另有配置保护 `CONFIG_TAMPER`）时直接返回拒绝，**不弹窗、不可被批准、工具不执行**，
   并告诉模型不要换个写法重试。<!-- commitment:red-line -->
   红线按动作归一化（`internal/policy/normalize.go`）：命令名去 `.exe`/`.com`/`.cmd`/`.bat` 后缀（`shutdown.exe`、`format.com` 与 `shutdown`、`format` 同判）、
   `$IFS`/`${IFS}` 变量展开与反斜杠续行（`rm${IFS}-rf${IFS}/`、`rm -rf \` 换行 `/` 与 `rm -rf /` 同判）、
   PowerShell `Stop-Computer`/`Restart-Computer` 与 `Clear-Content`（对用户/系统路径）、`vssadmin delete shadows`/`wmic shadowcopy delete`/`cipher /w`/`fsutil usn deletejournal`、
   `Get-ChildItem … -Recurse | Remove-Item`（`gci … | ri` 一类管道上游递归）与 `[System.IO.File|Directory]::Delete(...)`（对用户/系统路径）同样硬拒；
   `Start-Process`/`saps` 的内层命令（`-FilePath`/`-ArgumentList`，含 `cmd /c`、`powershell -Command`）递归过同一张表，`Start-Process cmd -ArgumentList '/c','shutdown','/s'` 与直接 `shutdown` 同判；
   有界目录上的 `Clear-Content` 与 `.NET` 删除只进入危险命令询问档。`shellwrite.go` 的写越界检查同样做上述归一化与 `Start-Process` 展开，并识别
   `[System.IO.File|Directory]::WriteAllText/WriteAllBytes/Create/Copy/Move/...` 与 `-Path:`/`-LiteralPath:`/`-Destination:` 一类冒号或等号取值的目标路径。
   `desktop_keyboard` 也过红线：`type` 的文本按 `explainText` 检查，`win+r`（`DESKTOP_RUN_DIALOG`）、
   `win+l`（`DESKTOP_LOCK_SESSION`）、`alt+f4`（`DESKTOP_CLOSE_WINDOW`）三个组合键硬拒。`SECRET_EXFIL` 把 `~/.yy` 下的 `auth.json`、`config.json`、`hooks.json`、`approvals.json`
   与 `~/.ssh` 私钥、`.aws/credentials`、`.env` 等一样视为秘密源：只要命令同时访问网络（`curl`/`wget`/`scp`/`Invoke-WebRequest` 等）就硬拒；
   本地读取这些文件不触发该红线（读到的内容仍受审批与文件沙箱约束；Windows 上 shell 另有 Low 完整性沙箱与凭据目录隐藏，Linux 上 shell 另有 Landlock 写限制，其他系统上 shell 无沙箱）。
   **程序黑名单（硬拒 + 运行时拦截）**：`%USERPROFILE%\.yy\program_blacklist.json`（签名）列出禁止运行的程序名或通配模式（如 `curl`、`python*`），
   从 `bash`/`bash_async` 的命令文本解析程序名（含 `powershell -Command`、`cmd /c`、`bash -c` 嵌套命令与 `sudo`/`env` 等前缀），
   命中即拒绝（所有模式包括 `unsafe`，不弹窗、写审计 `file`/`refused`）；设置面板「安全」页的「程序黑名单」卡片可增删、禁用/启用、清空、确认未签名文件。
   命令文本看不到的间接启动（脚本、变量、`start`/`Start-Process`）由**运行时检查**兜底：`bash`/`bash_async`/`run_skill_script`/MCP `yy_bash` 执行的进程
   在 Windows Job Object 内启动，Job 的完成端口报告每个加入的进程，并按可执行文件路径交给黑名单判定，命中立即 `TerminateProcess`；
   对打包应用（如 Microsoft Store 版 PowerShell 7）把子进程启动在 Job 之外的情况，另有约每 250ms 一次的后代进程树扫描兜底。
   被拦截的程序名追加在命令结果末尾（`[blocked] the program blacklist stopped: <names>`），每次拦截写审计 `file`/`refused`（工具名为 `bash`/`bash_async`/`run_skill_script`/`yy_bash`），
   `run_skill_script` 还会直接报错终止脚本。检测到拦截前已产生的副作用无法撤销；用户自配置的 hooks 命令（`hooks.json` 里的 `on_session_start`/`pre_bash`/`pre_tool`/`post_tool`/`post_bash`/`pre_compact`/`post_turn`）也走同一运行时检查，被拦截的程序名记在 `Outcome.Blocked`、审计结果为 `blocked`，`pre_bash`/`pre_tool` 里被拦截时按失败处理并拒绝该条命令/调用。
   **命令规则**：`%USERPROFILE%\.yy\command_rules.json`（签名）按顺序保存 `allow`/`ask`/`deny` 命令模式（如 `git status*`、`curl *`、`rm -rf *`，`*` 匹配任意字符含空格与斜杠、`?` 匹配单字符、忽略大小写），
   对 `bash`/`bash_async` 的每条简单命令（含嵌套 wrapper 内命令）匹配，**首条命中生效**：`deny` 在所有模式（含 `unsafe`）硬拒并写审计 `file`/`refused`；
   `ask` 除 `unsafe` 外弹窗询问；`allow` 直接放行该命令（跳过能力审批与 shell 写检查，但红线与程序黑名单仍先判）。设置面板「安全」页的「命令规则」卡片可添加、修改、上移/下移、禁用/启用、删除、清空、确认未签名文件。
   **网络域名规则与明文 HTTP**：`%USERPROFILE%\.yy\network_rules.json`（签名）按顺序保存域名模式（如 `example.com`、`*.example.com`、`*`）与 `allow`/`ask`/`deny` 裁决，**首条命中生效**；
   匹配 `fetch_url`/`browser_open`/`library_add` 的 URL 主机、`ssh`/`ssh_file` 的远端主机（IPv6 字面量、`user@host:port`、`[v6]:port` 与 `~/.ssh/config` 的 `Host` 别名按规范化主机和解析后的 `HostName` 一并匹配），以及 `bash`/`bash_async` 命令中按简单命令段解析出的目标程序目的地主机：`curl`/`wget`/`Invoke-WebRequest`/`Invoke-RestMethod`（含 `iwr`/`irm`）/`nc`/`netcat`/`ftp`/`scp`/`sftp` 的传输目标（含裸主机/端口与 `-Uri`/`-Uri=`/`-Uri:`）、`git` 参数里的显式 `http(s)://` URL、shell `ssh` 客户端的目标主机（经 `sshHosts` 归一化并解析 `~/.ssh/config` 的 `HostName`），以及解释器/脚本程序段内的字面 `http(s)://` 地址；代理由 `-x`/`--proxy`/`-Proxy` 指定的地址、请求头或 `-d`/`-Body` 正文里的 URL 不再被当作传输目的地计入；语义同命令规则（`deny` 全模式硬拒、`ask` 除 `unsafe` 外询问、`allow` 放行）。
   内置明文策略：任何非回环地址的 `http://`（`fetch_url`/`browser_open`/`library_add`/联网 shell 命令，含 curl/wget 省略 scheme、PowerShell Web cmdlet 位置参数/`-Uri` 省略 scheme 与 `git` 参数中的显式 `http://` URL；仅按目的地参数判定，`-x`/`-Proxy` 代理值或请求正文里附带的 `http://` 字符串不触发明文拒绝）在所有模式（含 `unsafe`）硬拒，提示改用 https；`https://` 与 `localhost`/`127.0.0.1`/`::1` 的 http 允许；`fetchText` 首跳与每次重定向都查 `guard.DecideHost`：首跳遇 `deny` 一律拒绝，遇 `ask` 在弹窗批准本次 `fetch_url` 后（`PersonApproved`）或 `unsafe` 模式下放行，在无逐 URL 弹窗的路径（直接裸上下文调用、`run_script` 内部 `fetch`）拒绝 `ask`；每次重定向换主机跳不弹窗，`ask`/`deny` 一律拒绝；`run_script` 的 `fetch` 不继承外层 `run_script` 调用的弹窗批准；`library_add` 与浏览器工具执行前还会再做一次检查。`fetchText` 与 `library_add` 同样遵守站点 `robots.txt`（按 `*`/`yy` 组、最长前缀胜，每 host 缓存一次，缺失、非 200 或读取失败一律放行；被 `Disallow` 的路径返回 `… is blocked by robots.txt` 且不请求页面），同一 host 两次页面抓取至少间隔 1 秒（新包 `internal/webrobots` 供两者共用解析与限速）；robots.txt 只约束页面路径，不改变网络规则与明文策略。设置面板「安全」页的「网络规则」卡片可添加、修改、上移/下移、禁用/启用、删除、清空、确认未签名文件。
   **外挂 MCP 与外部 CLI**：`mcp__<server>__<tool>` 与内置工具过同一张红线表——先解包网关（`call_tool` 的 `tool` + `arguments`）与 agent-desktop 的 compact 参数（`desktop_act`/`desktop_observe` 的 `command` + `arguments`、`desktop_batch` 的 `steps`），再按对应 `desktop_*` 规则判定：
   `desktop_type`/`desktop_set-value`/`desktop_clipboard-set` 的文本按 `explainText` 检查，`desktop_press`/`desktop_key-down`/`desktop_key-up` 的组合键按 `desktopChordRefusal`（含 `ctrl`/`alt`/`shift`/`win` 别名）判定；带 `force:true` 硬拒（`DESKTOP_FORCE_CHORD`），带 `headed:true` 硬拒（`MCP_HEADED_SESSION`），`desktop_sandbox-exec` 硬拒（`DESKTOP_SANDBOX_EXEC`）。
   `bash`/`bash_async` 命令行里调用外挂 CLI（`dbx`、`playwright-cli`、`agent-desktop`，含 `powershell -Command`/`cmd /c`/`bash -c` 包装内）按子命令分档：只读子命令放行（`dbx doctor|capabilities|context|version|connections list|schema list|schema describe|query`（不带 `--allow-writes`）、`playwright-cli snapshot|screenshot|console|network|list|tabs|status`、`agent-desktop version|status|permissions`，以及带 `--help`/`-h` 的调用），写库/点击/输入/安装/删除等其余子命令在 `unsafe` 之外询问（`auto` 也询问）；`dbx --allow-dangerous-sql` 硬拒（`DBX_DANGEROUS_SQL`，通用兜底码 `EXTERNAL_CLI_RED_LINE`）。
   只看每段命令的首个程序名（跳过环境变量赋值、`env`/`sudo` 一类前缀与选项），普通命令不受影响；这是命令文本层面的启发式，红线虽做了命令名后缀归一化、`$IFS`/续行展开、`Start-Process` 内层递归、PowerShell 别名/管道与 `.NET` 删除/写入识别，编码、脚本或运行时拼出的路径仍可绕过，真正的隔离边界仍是上面的沙箱与审批。
2. **路径规则与能力审批**：
   - `bash` 在非 `unsafe` 模式下先过两条命令文本检查：通过 Windows 输入 API 模拟键鼠 → 询问并提示改用 `desktop_*`；
     写工作区外的路径 → 询问（原因显示工作区根；PowerShell 的 Set-Content/Add-Content/Clear-Content/New-Item/Copy-Item/Move-Item/Rename-Item/Remove-Item 及其内置别名 `sc`/`ac`/`clc`/`ni`/`cpi`/`mi`/`rni`/`ri` 与全名同判）。命中时不走后面的能力默认放行，也不能被记住或始终允许。
   - 先看路径规则（只对带本地路径的调用：`read_file`/`rg`/`write_file`/`edit_file`）：规则拒绝直接硬拒（不弹窗，写审计）；规则询问则弹窗并显示规则 id 与原因（`unsafe` 不弹）；用户规则允许的路径直接放行；仅由默认规则放行的读（工作区外）在 `ask` 下询问。路径规则不依赖工作区根是否为空：未提供根（`Root == ""`）时 floor 规则照常判定，写系统路径仍硬拒（`floor-windows` 等）。
   - `fetch_url` 与 `library_add` 的 URL 带凭据形态（`token=`/`password=`/`key=`/`secret=`、`.env`、`id_rsa` 等，`policy.MentionsSecrets`）时在 `unsafe` 之外一律询问，不能被「本会话记住」或「始终允许」。
   - 高置信 PII 外发：只在**明确外发目标**的调用里检测（联网的 `bash`/`bash_async` 命令、带主机的 `fetch_url`/`browser_open`/`library_add`、`web_search`、`research`/`fanout`、`ssh`/`ssh_file`、`mcp__*`），识别 18 位大陆身份证号（ISO 7064 MOD 11-2 校验位 + 真实出生日期）、16–19 位银行卡号（Luhn 校验）与 11 位大陆手机号（`1[3-9]` 号段，含 `86` 前缀）；本地写入与不访问网络的本地命令里的号码不算外发。命中时在 `unsafe` 之外一律询问（`auto` 也询问，命中后不静默改写参数、不阻止用户明确允许），询问原因列出数据类别与脱敏片段（前后各 2 位），不能「本会话记住」或「始终允许」，也不交给 classifier 自动放行，弹窗按高风险档只保留「仅允许本次」与拒绝/允许；`config.json` 的 `pii_guard`（`*bool`，不写默认开启，`false` 关闭，需 yy 签名）可关闭该检查。<!-- commitment:pii-egress -->
   - 资料库工具：`library_add`（写 + 联网）与 `library_index`（写）需审批且不能被记住，`library_search`/`library_open` 只读（工作区内）；`library_add` 写入前经沙箱写检查（工作区落在 yy 数据目录时拒绝），抓取与每次重定向都查 `guard.DecideHost`（`ask`/`deny` 直接拒绝）；网页内容按不可信文本存入工作区 `.yy/library/`（不注入提示词，只有 `library_open`/`library_search` 的结果进入对话）。
   - 其余按能力位裁决：`meta` 在任何模式都拒绝；危险调用与外部工具（MCP 工具、`request_tools`、`run_skill_script`、`run_script`、`browser_eval`、`skill_install`、`mcp_add`、`ssh_file`、`desktop_*`、`research`、`fanout`）在 `unsafe` 之外都询问；`research`/`fanout` 还计为联网工具（`ask` 下询问）；
     `research` 启动的只读子代理有自己的工具白名单（`read_file`/`rg`/`calculate`/`now`/`fetch_url`/`web_search`/`memory_read`/`memory_search`/`memory_list`），`fanout` 对每个问题各启动一个同样的子代理（最多 3 个并行，每支独立上下文、独立 10 次工具预算与循环守卫、单项 90 秒与整体 200 秒超时，用量并入主回合计量），子代理内的每次调用再过同一张红线表与 `auto` 模式裁决，需要询问或越权的调用直接拒绝、不会弹窗，也不能再启动子代理；子代理的模型与工具按角色注册表（`researcher`/`verifier`/`synthesizer`）取，`config.json` 的 `roles.<name>` 只能覆盖模型与收窄工具白名单（不能扩权），并再与任务契约的 `allowed_tools` 取交集；`research`/`fanout` 以可判定计划（`single_research`/`parallel_research`）经 `internal/orchestrator` 调度器执行，任务表、事件、消息与 span 写进 `sessions/<id>/orchestration/`（只含任务元数据与报告，不含子代理原始工具结果），子代理仍是只读、不能升级审批；
     `memory_write` / `memory_delete` 的全局作用域写入在 `unsafe` 之外一律询问（不能被记住或始终允许），项目作用域按 `fs.write` 裁决；
     上述工具按组挂载：浏览器、桌面、记忆、远端、脚本、安装、调研、资料库与 MCP 网关默认关闭（`tools.<group>`，见第 5 节），关闭时调用不会出现；`tools.web=false` 只关闭 `fetch_url` / `web_search`，不影响浏览器组；
     - `ask`（默认；旧的 `network` 与 `always` 合并而来）：需要审批的工具或有副作用能力（写、执行、联网、截屏、凭据）的调用都询问，纯读放行；
     - `auto`：只对危险调用与外部工具询问；
     - `unsafe`：不询问、沙箱关闭、只挂基础工具（`read_file`、`write_file`、`edit_file`、`bash`、`rg`），但红线 Guard 仍然硬拒。

配置里 `approval` 的默认值是 `ask`；旧的 `network` 与 `always` 都按 `ask` 读取；
写成 `unsafe` 或未知值时按默认的 `ask` 读取。

工具组开关在 `config.json` 的 `tools` 下：`browser`/`desktop`/`memory`/`remote`/`script`/`install`/`research`/`library`
（`*bool`，不写按默认关闭；核心组始终开启；`desktop` 仅 Windows 生效），`tools.web` 只管 `fetch_url`/`web_search`；
旧字段 `memory.enabled` 仍兼容（`tools.memory` 优先）。旧配置没有 `tools.migrated` 时首次启动迁到核心面并在界面提示一次。
设置 › 模型 › 工具 的开关保存后写回 `config.json`，下一轮组装工具时按新开关挂载；组开关只决定挂不挂工具，不改变审批模式、红线与沙箱。

审批弹窗显示工具名、参数摘要、当前模式、询问原因（如命中的沙箱规则）与将记住的键，并标出风险等级（高风险 / 中风险）与询问依据（`Basis`：规则命中及规则理由、当前审批模式要求、或没有规则识别所以先询问），可以选「本会话记住这类调用」，或从「更多审批选项」菜单点「始终允许这类调用」（菜单项下方写明会保存的路径规则或调用键）：
记住的是**调用粒度**的键而不是整个工具名——`bash` 记住完整规范化命令行（多个空格折叠为一个），
文件工具记住单个路径，`fetch_url`/`browser_open`/`ssh` 记住单个 host（`fetch_url` 的 URL 带凭据形态时不可记住），`web_search` 记住查询，
`browser_click`/`browser_type` 记住选择器；红线、危险命令与动态执行/远端/桌面工具——`mcp__*`、`run_skill_script`、`run_script`、
`browser_eval`、`skill_install`、`mcp_add`、`request_tools`、`ssh_file`、`desktop_*`、`research`、`fanout`、`library_add`、`library_index`——每次都会询问，不能被记住，弹窗也不显示授权方式选项。<!-- commitment:remember-research --><!-- commitment:remember-external-tools -->
`bash` 写工作区外的调用同样不显示授权方式选项（仅保留「仅允许本次」与拒绝/允许）；`bash` 通过 Windows 输入 API 驱动桌面的命令按危险命令处理（每次询问、不能记住、无「始终允许」）。
弹窗标签与摘要做了脱敏：MCP 调用只显示 `mcp <server> <tool>`，不拼参数；`desktop_keyboard` 的 `type`、`desktop_uia` 的 `set_value`、`desktop_clipboard` 的 `set` 与 `browser_type` 的标签只显示目标（按键/窗口/ref/选择器）不显示输入文本，`research` 与 `fanout` 的标签固定为工具名（`fanout` 只显示工具名，详情行写明并行子代理数量与第一个问题）；输入文本与问题放在详情行里，仍显示在弹窗上供你判断。高置信 PII（身份证号、银行卡号、手机号）在标签、详情、影响摘要、审批记录、`approvals.json`、远程审批请求与通知里一律替换为 `[<类别> <前后各 2 位>]` 形式（如 `[phone number 13****00]`），不落完整明文。
「始终允许」只在非红线、非危险的调用上出现：文件工具（`read_file`/`write_file`/`edit_file`）会向 `sandbox_rules.json` 添加一条该文件的 `allow` 路径规则
（`workspace_write` 的沙箱边界仍会拒绝工作区外的读写），其他可记住的调用则把键写入 `%USERPROFILE%\.yy\standing_rules.json`
（`{"keys":["bash echo hi"]}`，0600，带 yy 签名 `standing_rules.json.sig`），之后的会话也免询问；写文件失败时该次调用仍按允许放行一次并提示原因。
`standing_rules.json` 与 `sandbox_rules.json` 在 yy 之外被改动或缺少签名时整份忽略（设置面板「安全」页会提示并可清空/确认）。
每次经过审批闸门的调用（弹窗的允许/拒绝/带理由拒绝/取消/超时，以及模式自动放行的调用）都写入
`%USERPROFILE%\.yy\approvals.json`（0600 明文，最新在前，最多 100 条；`standing` 标记经「始终允许」放行的调用；`reason` 记录带理由拒绝时用户的原话，其他情况省略；每条带 `args_hash`，绑定工具名与规范化后的参数），可在设置面板「安全」页查看或清空。
弹窗的每次回答会在聊天里该工具调用的步骤下方留一行回执：允许写明授权范围（仅本次 / 本会话内记住 / 已始终允许 / 已在手机端处理）与等待时长（满 1 秒才显示），带理由拒绝写明理由原话（折叠为一行、截到 200 字，不改写），取消或超时不留回执；「带理由拒绝」的理由框原话随拒绝一起回给模型（`the user denied this tool call: <理由>`，截到 300 字），模型下一轮可据此换做法而不是重试同一调用。弹窗打开后的短暂静默窗（`approvalQuietWindow`，300 ms）内忽略 Escape，避免误触关掉调用；理由框打开时 Escape 先关闭并清空理由框。
弹窗的答案只对**它当时显示的那一次调用**有效：主回合为每轮建一张进程内审批凭证表，按调用 ID 记录工具名与参数的 SHA-256（JSON 参数按 key 排序、去空白后规范化），
点允许后凭证只在 `approval.GrantTTL`（2 分钟）内有效，调用执行前由 `approval.Guard` 核对凭证并**一次性消费**——参数或工具被换掉、凭证已用过或已过期，该调用都不会执行
（结果以 `approval refused: ...` 回给模型并写一条规则拒绝审计），换参探测还会烧掉该凭证；拒绝、取消或超时的调用同样被拒绝，不会被当作「无需审批」放行。
模式或已记住规则自动放行的调用没有凭证条目，不受影响；凭证表只在进程内、单个回合内有效，不跨回合或跨进程持久化。<!-- commitment:approval-binding -->
`unsafe` 只对当前会话生效，不写配置，窗口标题与界面显示 `UNSAFE` 标记。

路径规则表由 `internal/sandbox` 提供（`rules.go` / `ruletables.go` / `userrules.go`）：`floor` 与 `preset` 层固定在代码里；
用户层在 `%USERPROFILE%\.yy\sandbox_rules.json`（可选，格式 `{"rules":[{"id":"...","path":"D:/data/**","read":"allow|ask|deny","write":"allow|ask|deny","delete":"allow|ask|deny","note":"..."}]}`，
一条规则同时给出读取、写入、删除三个动作的裁决（旧版 `op` + `verdict` 单动作格式仍可读，保存时自动改写为新格式；某动作留空表示交给下一条规则），
规则从上到下匹配、首条命中生效，新增规则放在最顶部，可在设置页上移/下移排序；
相对路径按工作区解析，`~` 与 `%VAR%` 会展开，`**` 跨目录，非法条目被忽略，每次裁决重新读取；文件带 yy 签名 `.sig`，缺失或不符时整份忽略，
需在设置面板「安全」页点 `Confirm rules` 确认（或重新保存）后才生效）。
用户规则可以收紧路径（`ask`/`deny`），或放宽工作区外路径的审批（`allow`；`workspace_write` 沙箱边界仍会拒绝工作区外的读写，
`off` / `danger_full_access` 下才实际生效）；用户规则不能放宽 `floor` 层（`floor` 先匹配，且取更严的一档）。
设置面板「安全」页把只读的「系统规则」（`floor` + `preset`）与可编辑的「自定义规则」（增、删、改、禁用/启用、上移/下移、清空）分成两个折叠区，新增/编辑表单分别设置读取、写入、删除三个动作的裁决，并可按当前模式预览某路径三项操作的裁决结果。
设置面板「安全」页顶部有四个分组导航：**审批**（审批模式、审批记录、始终允许）、**沙箱**（沙箱模式、沙箱规则）、**拦截规则**（程序黑名单、命令规则、网络规则）、**信任与记录**（信任目录、Hooks、审计日志、快照配额），每次进入安全页默认显示「审批」组。

**为什么说审批不是隔离边界**：红线表基于命令文本匹配，可以被编码、脚本、别名或自写程序绕过；
`bash` 的桌面输入与写工作区外检查同样只匹配命令文本（变量拼接、脚本文件或编码的命令看不到），
审批依赖用户看懂参数后做判断，也可能被误导点击允许；`unsafe` 模式更是主动放弃了询问。
因此审批解决的是「模型手滑」与「常见危险命令」，不能用来防御恶意模型或被提示词注入控制的模型。

## 3. 信任边界

yy 把「用户级配置」与「项目文件夹」分开：

- **用户级（始终加载）**：`%USERPROFILE%\.yy\AGENTS.md`、`%USERPROFILE%\.yy\skills\`、`%USERPROFILE%\.yy\commands\`、
  用户 `config.json` 里的 MCP servers、`hooks.json` 里的 hooks、审批/沙箱设置。这些只有你本人能改。
- **项目级（仅信任目录加载）**：项目的 `AGENTS.md`、`.agents/skills/`、`.yy/skills/`、
  `.yy/commands/`。`/init` 是显式命令：项目没有 `AGENTS.md` 时，从用户级 `AGENTS.md` 拷贝一份到项目根目录。
  `/handover` 也是显式命令：它把当前主聊天的记录与会话事实（工作文件夹、项目与信任状态、工作树分支、模型、审批模式、会话模式、已挂载工具、日期）发给模型一次，整理成五段交接文档后写入聊天工作文件夹（项目、工作树或默认工作区）的 `handover.md`，同名文件会被原子替换，写入前按令牌与 URL 凭据的形状脱敏（`audit.RedactSecrets`）；回答缺少五个小节或模型调用失败时不写文件、保留已有 `handover.md`。它不新增工具、存储目录或提示词内容，这一次模型调用不进聊天记录也不计入用量。聊天使用独立工作目录时，同一份内容还会写到共享根目录 `%USERPROFILE%\.yy\workspace\handover.md`（新聊天首次发送前还没有自己的目录，它的交接卡片从共享根读取）。
  读入 `AGENTS.md` 时行首或空白后的 `@path` 会展开为 `<import path="...">` 块（相对该文件目录，支持绝对路径与 `~/`，最多 4 跳并去重，围栏/行内代码不展开）；不存在、目录、>512 KiB、二进制、空文件以及被沙箱 floor 读规则拒绝的敏感路径（`~/.ssh/id_*`、`~/.aws/**` 等）直接跳过，导入内容与正文共享 40,000 rune 预算，超出截断并注明完整路径。

添加项目选好文件夹后立即弹出「Trust this folder?」询问（尚未回答的项目在首次发消息时仍会询问），答案写入 `config.json` 的
`projects[].trusted`，之后不再重复询问。设置面板「安全」页的 `Trusted folders` 列出每个项目，
可随时点 `Revoke trust` 取消信任或 `Trust` 重新信任（写入 `projects[].trusted` 并记入审计，下一次对话起生效）。
选择 **Don't trust**（或取消信任）后：

- 不读取该目录的 `AGENTS.md`；
- 不发现该目录的项目 skills 与自定义命令（`/NAME` 不展开，未识别命令只在本地提示）；
- 工具仍然可以在该文件夹里工作（文件沙箱仍生效），但模型看不到项目指令与项目技能。

仓库里的文件**不能**新增 MCP server、不能修改 hooks、不能改审批或沙箱设置：`mcp_servers`、
审批模式、沙箱、扩展开关只从用户 `config.json` 读取，hooks 只从用户 `hooks.json` 读取；`yy mcp add` 也只写用户配置。
旧版放在 `config.json` 里的 `hooks` 首次读取时迁到 `hooks.json` 并从 `config.json` 去掉。

headless 模式（`yy -p ...`）没有信任弹窗：未信任的项目目录按未信任处理，跳过项目指令与项目技能。

### 3.1 模型产物的预览（不受信任渲染面）

模型写的 HTML / SVG 产物不在可信 WebView 里打开：<!-- commitment:artifact-untrusted-preview -->

- 独立 WebView：`PageOptions{Untrusted: true, DevTools: DevToolsDisabled, PreloadScript: artifactPreloadScript}`（`internal/app/artifactpreview.go`），页面调不到任何 Go 方法、开不了窗口、下载不了、跨不了源；
- `yyart://` 自定义 scheme 只按登记过的 id 取文件（不接受任意路径）：页面地址是 `yyart://localhost/a/<id>/`，页面可用相对路径加载与它同一文件夹（含子文件夹）里的图片、样式、脚本与字体（`/a/<id>/<相对路径>`，逐段校验并拒绝 `..`、反斜杠、符号链接与目录 junction，且按链接解析后的真实路径仍须位于产物目录内（`TestArtifactPreviewRejectsLinkedDirectories`），同样受 2 MiB 单文件上限约束），文件夹之外一律 404；响应带 `Content-Type`、`X-Content-Type-Options: nosniff`、`Cache-Control: no-store` 与 CSP（`default-src 'none'`、`connect-src 'self'`、`img-src 'self' data:`、`style-src 'self' 'unsafe-inline'`、`font-src 'self' data:`、`script-src 'self' 'unsafe-inline'`、`media-src 'self' data:`、`frame-ancestors 'none'`），单文件上限 2 MiB；
- 页面唯一能向外做的是把一条文本发回打开它的聊天：预加载脚本定义 `window.yy.send(text)`，向自己的来源 `POST /a/<id>/act`；handler 只接受**正在显示该产物的预览页**发来的请求（`mygo.CallerPage` 与预览页比对，其他页面、无调用者 403，未打开过的 id 404），请求体只认一个 JSON 对象 `{"text":"..."}`（≤4 KB、≤2000 字符，未知字段与多余内容拒绝），同一产物 1 秒最多一条（429）；文本作为**用户消息**进入打开该产物的聊天（只在那个聊天仍显示时；切换聊天即作废，403 或丢弃），走与输入框相同的发送路径（运行中排队为 steer、未信任文件夹先问信任），但以 `/` 开头的行只当普通文本，不解析成 yy 命令；页面不能指定工具名或参数、不能调用 Go 方法，响应 204 无内容，页面不渲染任何返回（`internal/app/artifactaction.go`）；
- 浏览器页签仍是可信视图（运行真实网页与 `browser_*` 工具）；地址栏只把本地 HTML 文件当 `file://` 页面打开，本地 SVG 不算；模型产物只走不受信任预览，两条路径不共用 WebView；
- 回复里的文件 / 目录链接与产物卡片只指向聊天工作区内存在的文件或目录：行内代码与 Markdown 链接中的路径经 `artifactPanelPath` / `artifactDirPath` 解析并校验仍在工作区内（越界或不存在时保持普通文本）；点击文件链接在面板预览或编辑器打开，点击目录链接（`yyfolder:`）、产物卡片右键的「打开文件夹」或文件链接菜单的「打开文件夹」经 `openFolderExternally`（`internal/app/openfolder.go`）校验目录存在后，以固定启动器（Windows `explorer.exe`、macOS `open`、其他系统 `xdg-open`）并只把目录作为单个参数启动，弹出系统文件管理器窗口，不经过 shell、不拼接命令文本；目录链接菜单的「在面板中显示」仍在面板 Files 页签显示该目录（`loadDir`）；
- 新会话的交接文档卡片（`internal/app/handovercard.go`）只读展示聊天工作文件夹里的 `handover.md`（上限 64 KiB、预览 1500 字符）：不发送消息、不静默注入上下文，「带入本次对话」只把 `@handover.md` 填入输入框，内容要等用户自己发送时经 `@` 引用展开才进入消息；「打开」只走面板的 Markdown 渲染视图；「忽略」只记在进程内存（按文件夹路径与 mtime），文件更新后重新显示；侧边聊天不显示；
- 上下文用量弹窗的分项下钻（`internal/app/contextdetail.go`）只读展示：系统提示词预览（≤1200 字符）、挂载工具名与 schema token、窗口内消息与轮数、压缩摘要预览（≤500 字符）、`<context>` 组成块、MCP 服务与技能来源；不提供系统提示词自由编辑或中间轮次消息删改的界面入口，明细不写盘、不改草稿、不发起回合；「打开 AGENTS.md」只把文件交给面板（Markdown 渲染视图），「打开设置」关闭弹窗并切到设置 › 模型页；
- 压缩摘要编辑（`internal/app/summaryedit.go`）是窗口里唯一允许的消息编辑：只改聊天记录首条压缩摘要的正文，`<compaction_archives>` 归档指针不进入编辑器、保存时写回（正文已有则不重复）；保存前校验非空、至多 20000 个字符、七个标题（Goal、Constraints、Hard Facts、Progress、Files、Open Questions、Next Steps）齐全，运行中拒绝保存，打开后摘要被外部改动时拒绝覆盖；保存走 `store.ReplaceItems` 只替换该条摘要消息并按其 token 差调整记录的上下文计数，刷新用量并追加一条本地提示；若 `transcript.json` 写盘失败，`ReplaceItems` 回滚内存与元数据并返回错误，弹窗保持打开并显示失败原因，不误报已保存（不改草稿、不发起回合）；系统提示词、工具列表、`<context>` 块与其他轮次消息仍不可编辑；
- 每个聊天的工作目录（`internal/app/chatworkspace.go`）：无项目的新聊天在首次发送消息时于 `%USERPROFILE%\.yy\workspaces\<日期>-<标题>-<短id>` 建立自己的工作目录（标题部分只保留任意语言的字母数字、截 32 字符、Windows 保留名加 `chat-` 前缀，短 id 为会话 id 的 SHA-256 前 6 位），文件工具、终端、产物卡片与 `/handover` 都以它作为工作区；设置 › 通用 › 外观 的「每个聊天独立工作目录」关闭后回退共享根 `%USERPROFILE%\.yy\workspace`。边界：重启恢复时只有位于 `workspaces\` 直接子目录且目录名以 `-<短id>` 结尾的路径才被当作聊天目录（`restoredWorkspaceDir`），指向共享根、项目、其他聊天或嵌套目录的 `meta.json` 一律回到共享根；项目聊天与工作树聊天仍用项目 / 工作树目录，远程聊天保持远程共享根，侧栏聊天只读主聊天的目录，旧会话留在共享根不迁移；删除聊天时只移除空目录，含用户文件的目录保留并提示路径，不删用户文件；长期记忆的作用域仍归默认工作区（`workspace-<sha8>`），聊天之间共享；沙箱内置规则新增 `floor-yy-workspaces`（读允许、写允许、删询问），快照与文件留底的 `yyDataPath` 也放行 `workspaces`，`~/.yy` 其余目录的拒绝不变；
- `TestPreviewViewIsUntrusted` 钉住 `Untrusted` 与禁用 DevTools，`TestPreviewNeverUsesTrustedBrowser` 钉住产物不进可信浏览器、本地 SVG 不进地址栏路径，`TestServeArtifactBoundaries` 钉住 404/405/HEAD/超限/`frame-ancestors`，`TestArtifactPreviewServesSiblingFiles` 钉住同目录资源可加载与 `..` 越界 404，`TestArtifactPreviewRejectsLinkedDirectories` 与承诺检查共同钉住链接/junction 目录与外部文件一律 404，`TestArtifactAction*` 钉住回写端点的调用者、请求体、限频与聊天归属，`TestSecurityCommitments` 的 `artifact-untrusted-preview` 检查预加载脚本、CSP `connect-src 'self'` 与 `img-src 'self' data:`、同目录资源的边界与无预览页调用者的 POST 被拒。

## 4. 密钥、文件权限与明文数据

| 数据 | 位置 | 权限 |
|---|---|---|
| 用户配置（审批/沙箱、MCP servers、信任目录、模型名与端点，**不含 API key 与 hooks**；带 yy 签名 `.sig`） | `%USERPROFILE%\.yy\config.json` | 目录 0700，文件 0600 |
| 生命周期钩子（`on_session_start`/`pre_bash`/`pre_tool`/`post_tool`/`post_bash`/`pre_compact`/`post_turn` 的 shell 命令；带 yy 签名 `.sig`） | `%USERPROFILE%\.yy\hooks.json` | 目录 0700，文件 0600 |
| shell / `ssh` / MCP 工具完整输出（超过模型上限时保存，>4 MB 保留头尾各 2 MB 并标注；每个聊天的 `outputs` 目录总量上限 32 MB，超出时先删最旧的保存文件） | `%USERPROFILE%\.yy\sessions\<id>\outputs\` | 目录 0700，文件 0600 |
| 模型 API key 与可选的独立语音转写 key（DPAPI 封装，`protected`/`sttDpapi`） | `%USERPROFILE%\.yy\auth.json` | 目录 0700，文件 0600 |
| 审计日志（哈希链 + HMAC，详见下文） | `%USERPROFILE%\.yy\audit.jsonl` | 目录 0700，文件 0600 |
| 会话 transcript / meta / journal（`meta.json` 带 yy 签名） | `%USERPROFILE%\.yy\sessions\<id>\` | 目录 0700，文件 0600 |
| 从模型拒答学到的上下文窗口（每个端点与模型一个 token 数） | `%USERPROFILE%\.yy\context-limits.json` | 目录 0700，文件 0600 |
| 文件工具修改前的留底（`meta.json` 带 yy 签名） | `%USERPROFILE%\.yy\file-history\` | 目录 0700，备份 0600 |
| 每轮开始前的目录快照（工作区文件副本 + `meta.json`，带 yy 签名） | `%USERPROFILE%\.yy\snapshots\<id>\turn-NNNN\` | 目录 0700，文件 0600；默认保留最近 20 轮，可在设置面板「安全」页配置 1–100 轮 |
| `run_script` 的 `store`/`load` 数据（每个会话一个文件夹，JSON 文件） | `%USERPROFILE%\.yy\script-store\<会话>\` | 目录 0700，文件 0600；单个值 ≤256 KiB，每会话 ≤4 MiB（超限先淘汰最旧的值）；删除聊天时一并删除；`/doctor` 显示总用量 |
| 长期记忆（模型通过 `memory_*` 工具读写的明文 Markdown 笔记与 `MEMORY.md` 索引、`scope.json`） | `%USERPROFILE%\.yy\memories\global\` 与 `projects\<slug>-<sha8>\` | 目录 0700，文件 0600；单条 ≤16 KiB，每个作用域 ≤100 条；明文，内容会进入 `<context>` 与后续模型调用；`/memory` 查看/删除；记忆组默认关闭，`tools.memory=false` 关闭（旧字段 `memory.enabled` 兼容）。笔记带来源 `source`（`user`/`tool`/`assistant`，手写无 frontmatter 或 `source: user` 视为用户）：模型写入（只允许 `assistant`/`tool`）不能覆盖或合并 `source: user` 的笔记，被拒绝的写入计数并在 `/memory` 显示；笔记里的路径、端口、错误码、版本号与多位数字必须出现在来源对话（用户消息与工具结果，不含模型回复）里，否则拒绝；每次覆盖、删除或整理改写前旧版归档到 `_archive/versions/<名称>@<时间>-<序号>.md` 并用 `supersedes:` 链接；`<memory>` 只注入与当前消息相关的笔记；`/memory versions <名称>` 列出归档 |
| 资料库条目与原始字节（`library_*` 工具写入） | `<工作区>/.yy/library/`（`index.jsonl`、`items/`、`raw/`、`INDEX.md`） | 工作区内普通文件（随工作区权限）；正文与原始网页均可能含提示词注入；`.yy` 被快照与 ripgrep 忽略；配额 500 条、正文 400 KB |
| 用户路径规则（可选，可在设置面板「安全」页或审批弹窗「始终允许」编辑；带 yy 签名 `.sig`） | `%USERPROFILE%\.yy\sandbox_rules.json` | 目录 0700，文件 0600；未签名/被改动时整份忽略；文件工具与 shell 都不能写（`floor-yy-rules` 拒绝） |
| 跨会话始终允许键（「始终允许」写入；带 yy 签名 `.sig`） | `%USERPROFILE%\.yy\standing_rules.json` | 目录 0700，文件 0600；未签名/被改动时整份忽略 |
| 程序黑名单（设置面板「安全」页编辑；带 yy 签名 `.sig`） | `%USERPROFILE%\.yy\program_blacklist.json` | 目录 0700，文件 0600；未签名/被改动时整份忽略 |
| 命令规则（设置面板「安全」页编辑；带 yy 签名 `.sig`） | `%USERPROFILE%\.yy\command_rules.json` | 目录 0700，文件 0600；未签名/被改动时整份忽略；首条命中生效 |
| 网络域名规则（设置面板「安全」页编辑；带 yy 签名 `.sig`） | `%USERPROFILE%\.yy\network_rules.json` | 目录 0700，文件 0600；未签名/被改动时整份忽略；首条命中生效 |
| 签名密钥、审计密钥/锚点/锁、会话锁文件 | `%LOCALAPPDATA%\yy\`（`seal.key`、`audit.key`、`audit.anchor`、`audit.lock`、`locks/`） | 目录 0700，密钥 0600；DPAPI 封装，在 `~/.yy` 之外 |
| `/export` 导出的 Markdown | `%USERPROFILE%\.yy\exports\<sid>.md` | 目录 0700，文件 0600 |
| 运行日志（启动、轮次、错误、崩溃堆栈，不含对话内容） | `%USERPROFILE%\.yy\logs\yy.log` | 目录 0700，文件 0600 |
| 审批记录（经过审批闸门的调用：时间、工具、摘要、决定、模式与参数哈希 `args_hash`，不含完整参数与输出） | `%USERPROFILE%\.yy\approvals.json` | 目录 0700，文件 0600；最新在前，最多 100 条 |
| 模型价格/窗口覆盖表 | `%USERPROFILE%\.yy\models.json` | 只读，用户自建 |
| 无项目聊天的默认工作区（agent 产出的文件） | `%USERPROFILE%\.yy\workspace\` | 与数据目录分开 |
| 每个聊天独立工作目录（默认开启；`<日期>-<标题>-<短id>`） | `%USERPROFILE%\.yy\workspaces\<目录>\` | 与数据目录分开；删除聊天时非空目录保留 |

旧位置 `%APPDATA%\yy\` 下的 `config.json`、`models.json`、`sessions/`、`file-history/`、`exports/`、
`memory/` 在首次读取/使用时自动移动到 `%USERPROFILE%\.yy\`；新旧两处同时存在时不合并、不删除旧目录。
用户级 `AGENTS.md`、`skills/`、`commands/` 也都在这个目录下。

- **低完整性启动使用独立配置档**：yy 以低完整性令牌运行时（例如从受限 shell 或沙箱宿主启动，完整性级别低于 Medium，
  Windows 不允许它写 `%USERPROFILE%\.yy` 与 `%LOCALAPPDATA%\yy`），会把用户数据目录与状态目录都切到
  `%USERPROFILE%\AppData\LocalLow\yy\`：首次进入时从 `~/.yy` 复制设置类文件（`config.json`、`hooks.json` 及其 `.sig`、
  `approvals.json`、`standing_rules.json`、`models.json`、`auth.json`、`AGENTS.md` 等）与 `skills/`、`commands/`、`memory/`、`memories/`；
  会话、快照、工作区、留底与审计链不复制，在该配置档下从空开始（`sessions/`、`snapshots/`、`workspace/`、`audit.jsonl`、
  `seal.key`、`audit.key`、`audit.anchor`、`audit.lock`、`locks/` 都在 `AppData\LocalLow\yy\` 下，签名与审计校验针对该目录）。首次播种时会把 `%LOCALAPPDATA%\yy\seal.key` 复制进低完整性配置档，让随设置一起复制的 `.sig` 仍能验签（DPAPI 在同一账户的低完整性令牌下可解开同一把密钥），避免复制来的 `config.json`/`hooks.json`/`standing_rules.json` 验签失败而静默回退默认配置、停用原有 hooks；`auth.json` 也复制（DPAPI 封装，只影响该独立配置档）。
  mygo 自己的数据/缓存/日志目录（`mygo/`、`logs/`）同样指到该配置档。这是独立的聊天空间：`~/.yy` 里原有聊天与项目不会出现，
  项目目录若仍在普通位置则对该进程只读（文件工具写入会失败）；从普通桌面或终端启动 yy 仍使用 `~/.yy`。
  默认工作区失败即关闭的规则不变，低完整性下默认工作区是 `AppData\LocalLow\yy\workspace`。

- **API key**：模型 API key 与可选的独立语音转写 key 保存在 `auth.json`，用 Windows DPAPI 封装成
  `{"protected":"<base64>","sttDpapi":"<base64>"}`（0600；只有当前 Windows 账户能解开，复制到别的账户无效）。
  `config.json` 不再写 key，可放心把配置发给别人排查问题。旧版本把 `apiKey` 写在 `config.json` 或明文写在
  `auth.json` 里：首次读取时自动迁移/封装并重写。`auth.json` 损坏时按未设置 key 处理，不会回退去读 `config.json`。
  `auth.json` 不能进版本库。界面与 `/doctor` 只显示「是否已设置」，不打印 key。清空设置里的 API key 会删除 `auth.json`
  （若同时配置了语音转写 key 则保留后者）。
- **签名与未签名文件**：`seal.key` 是 yy 自己的 32 字节 HMAC 密钥（DPAPI 封装，存在 `%LOCALAPPDATA%\yy\seal.key`）。
  `config.json`、`hooks.json` 用同名 `.sig` 旁路签名；会话/快照/留底的 `meta.json` 把签名写在 `sig` 字段里。
  签名缺失或不符时：`config.json` 按默认配置读取（改过的审批模式、沙箱、信任目录、MCP server 不生效），
  `hooks.json` 里的 hooks 不运行（设置页可看命令哈希并确认），被改过的会话元数据（工作目录、worktree、信任标记等）不被采信。<!-- commitment:unsigned-config -->
- **审计日志**：`audit.jsonl` 每行是一条 JSON 事件（`seq`、`time`、`type`、`session`、`tool`、`action`、`detail`、
  `prev`、`hash`），`hash` 是带密钥的 HMAC-SHA256（覆盖 `prev` 与整行内容），密钥 `audit.key` 由 DPAPI 封装在
  `%LOCALAPPDATA%\yy\`；外部锚点 `audit.anchor` 记录最后一条的序号与哈希。只改写、删除、插入或截断 `audit.jsonl`
  都会与锚点或链不一致而被 `Verify` 检出；写入与校验经跨进程锁 `audit.lock` 串行化，`detail` 先经 `Sanitize`
  折叠空白、把 URL 里的 `user:pass@` 与密钥形态（`sk-`、`ghp_`/`github_pat_`、`xox?-`、`AKIA`、JWT、`Bearer`、`Authorization`、`api_key=`/`password=` 等）打码为 `[redacted]` 并截到 300 字符（不记完整输出与文件内容）。窗口启动、headless 启动与导出前都会校验，
  不通过时明确提示（窗口 Toast + 系统通知、headless 写 stderr），不会静默忽略。低完整性启动时这些文件都在
  `%USERPROFILE%\AppData\LocalLow\yy\`，校验的是该配置档自己的审计链，`~/.yy\audit.jsonl` 不被该进程校验或追加。
- **明文 transcript**：`sessions/<id>/transcript.json`、`meta.json`、`journal.jsonl` 以明文 JSON/JSONL
  保存完整对话与工具结果（含文件内容、shell 输出、网页抓取文本、`web_search` 查询与结果、`ssh` 远端命令
  及其输出、`ssh_file` 读到的远端文件内容、浏览器工具读到的页面文本与 `browser_eval` 结果、`desktop_windows` 的窗口列表与
  `desktop_mouse`/`desktop_keyboard` 的参数摘要）。它们不加密，靠目录/文件权限保护
  （`meta.json` 带签名防篡改，但内容仍是明文）；工具返回的图片（`browser_screenshot`、`desktop_screenshot` 与 MCP 图片）只随该步发给模型，
  不写入 transcript，`browser_screenshot` / `desktop_screenshot` 的文本结果只记尺寸与摘要；
  `transcript.json` 读不出时启动会从 `transcript.last_good.json` 恢复（没有可用好副本时把坏文件另存为 `transcript.corrupt.json`），并在聊天里提示一次；写入先 `fsync` 文件、改名后再 `fsync` 目录；写入失败只记 `yy.log`（`applog`），聊天里不弹提示，下次启动读到的是上一次成功保存的版本；
  在共享电脑或同步盘上使用时请自行评估，或用 `/export` 后自行清理。
- **明文审批记录**：`approvals.json` 以明文 JSON 记录每次经过审批闸门的调用（弹窗的允许/拒绝/取消/超时，
  以及模式自动放行的调用）：时间、工具名、摘要、决定、模式与 `auto`/`remembered` 标记，不保存完整参数与工具输出。
  在设置面板「安全」页可查看与清空（清空会重写为空数组）。它同样靠 0700/0600 权限保护。
- **明文目录快照**：每轮开始前把工作区文件复制到 `snapshots/<id>/turn-NNNN/files/`（用于 `/undo` 覆盖
  shell 改动，也用于 `/diff` 显示 `bash`/`ssh_file`/MCP 等不经过文件工具的工作区改动），同样是明文，内容与工作区当时一致
  （忽略 `.git`、`.yy`、`node_modules` 等目录；单文件 >2 MB、超过 2000 个文件或总量 >64 MB 时跳过该轮快照；
  默认只保留最近 20 轮，可在设置面板「安全」页「快照」卡片配置 1–100 轮，写入 `config.json` 的 `snapshot.keep_turns`）。`meta.json` 还记录每个文件的字节数与 sha256（用于快速比较轮次间改动）。`/undo` 不删除快照里没有的文件：这类文件被移入 `~/.yy/undo-trash/<会话>/turn-NNNN/`（重名加 `-2`/`-3` 后缀），并在回复与 harness 备注里给出回收目录路径。
  `/diff` 对二进制文件（含 NUL 字节）只提示无法对比，不按文本显示。这些副本不加密，靠 0700/0600 权限保护。
- 权限位在 Windows 上依赖 ACL/继承，`0600` 在类 Unix 系统上由 `os.WriteFile`/临时文件创建模式生效。
  Windows 上请确认 `%USERPROFILE%\.yy` 只对你的账户可读。

## 5. 各类执行面

| 能力 | 运行方式 | 审批/限制 |
|---|---|---|
| `read_file` / `write_file` / `edit_file` | 进程内读写工作区文件 | 受沙箱（`workspace_write`/`off`/`danger_full_access`）与路径规则表限制（`floor`/用户/`preset`/默认；规则拒绝直接拒绝并写审计，规则询问弹窗显示规则 id）；`ask` 下写/改询问，`auto` 下工作区内自动放行；工作区外的读在 `ask` 下询问；写入通过已校验的句柄完成（`sandbox.OpenWrite`：不跟随重解析点打开，核对句柄最终路径仍在工作区内且不在 `~/.yy` 数据目录），防止检查后被换成链接（见第 1 节）；`write_file` 另有写前先读护栏：目标已存在且本会话既未 `read_file` 过也不是本会话自己写过/改过的文件时，首次拒绝写入（不落盘）并记 `file/write_file/refused` 审计（detail 为路径），模型需先 `read_file` 再写；审批弹窗中人工显式允许本次覆盖可放行（审批按调用参数哈希绑定）。已读集合按会话隔离、仅进程内保存，重启后为空；该护栏只管 `write_file`（`edit_file` 靠精确 `old_text` 匹配，`bash` 重定向与脚本不在范围内），是防盲覆盖的护栏而非安全边界 |
| `bash` | 本机 shell，当前用户权限；子进程在 Windows 上以挂起方式创建并加入 kill-on-close 的 Job Object（另设 2 GiB 内存与 64 进程上限，限制整棵进程树），其他系统放入独立进程组 | 危险命令与联网命令按模式审批（默认 `ask` 下写入、命令与联网都询问）；红线硬拒；`workspace_write` 下走 OS 级沙箱（Windows Low 完整性 / Linux Landlock，见第 1 节；其他系统以当前用户权限运行）；`unsafe` 之外，通过 Windows 输入 API 模拟键鼠的命令一律询问（提示改用 `desktop_*`），写工作区外路径的命令一律询问（`>`/`>>`、PowerShell/cmd 写命令、嵌套 shell），这两类不能记住或始终允许；超时/取消/结束时结束整棵子进程树（`internal/procjob`）；子进程环境经 `ScrubEnv` 去掉凭据变量（见第 1 节）；输出超过上限（默认 20000 字符）时保尾截断：保留至多 400 字符的头部（状态行与开头）与其余预算的尾部（测试失败摘要/报错在末尾），中间以省略标记替代，全文另存 `outputs/` |
| `rg` | 调用本机 ripgrep 进程按正则搜索工作区文本（`path`/`glob`/`ignore_case`/`max_results`，30 秒超时） | 只读、不弹审批；路径经文件沙箱读检查（不能搜工作区之外）；本机需已安装 ripgrep |
| `search_chats` | 进程内只读检索 `~/.yy/sessions` 下的会话：`query` 按全词 AND 搜索标题、消息与压缩归档（`include_tools` 含工具调用与结果，`include_side` 含侧栏会话，`limit` 1–20 默认 10），返回会话 id、轮次与 ≤160 字符片段；给出 `chat_id`（来自命中）与 `from_turn`/`to_turn` 时改为读取该会话轮次原文（默认从 `from_turn` 起 3 轮、单次最多 10 轮，合并 `transcript.json` 与 `transcript.archive.jsonl` 并标注每轮来源，默认剥离用户消息开头的 `<context>` 块，`include_context` 保留，`include_tools` 才附工具调用/结果摘要） | 只读、不弹审批；`chat_id` 必须是 `ValidSessionID` 认可的单一目录名（拒绝 `..`、路径分隔符与盘符冒号，不越出 sessions 目录），会话须存在（已删除按不存在拒绝），侧栏会话需 `include_side`；返回上限 8000 字符（同 `read_file`），超限保尾截断并把完整区间写到当前会话 `outputs/search-chats-<ts>.txt` 返回路径；读回的原文不加二次外部内容定界标签 |
| `fetch_url` | 进程内 HTTP 抓取网页/文本（响应 ≤512 KiB、正文截断 6000 字符）；抓取前先读该 host 的 `robots.txt`（按 `*`/`yy` 组、最长前缀胜，每 host 缓存一次，缺失/非 200/读取失败一律放行），被 `Disallow` 的路径返回 `… is blocked by robots.txt` 且不请求页面；同一 host 两次页面抓取至少间隔 1 秒 | 联网工具；`ask` 下询问；robots.txt 不改变网络规则与明文策略 |
| `library_add` / `library_search` / `library_open` / `library_index` | 进程内维护工作区 `.yy/library/` 的本地资料库（`index.jsonl` + `items/*.md` + `raw/*` + `INDEX.md`）：`library_add` 存一个 URL（`depth` 0–2 同站 BFS、`max_pages` ≤20、默认 1 s 间隔、遵守 robots.txt、响应 ≤4 MiB、重定向 ≤5、非回环仅 https）或一个工作区文件（≤4 MiB），按内容与按 URL 去重并返回 `lib:<id>`；`library_search` 全词匹配标题/标签/摘要/正文（默认 10 条、上限 50）；`library_open` 按 `lib:<id>` 带行号返回（默认 120 行、上限 400，单行 500 字符）；`library_index` 从 `items/*.md` 重建索引；配额 500 条、正文 400 KB（超出截断并注明 raw 路径）；网页按 `Content-Type` 或 `<meta charset>` 解码 GB2312/GBK/GB18030，去掉脚本/样式/注释与导航、隐藏块 | 按能力位：`library_add` 写 + 联网（`ask` 下询问、`auto`/`unsafe` 放行）、`library_index` 写（`ask` 下询问），两者**不可「本会话记住」或「始终允许」**；`library_search`/`library_open` 只读、`ask` 下放行（可记住）；`library_add` 的 URL 受网络域名规则、明文 HTTP 策略与 `guard.DecideHost` 约束，带凭据形态时 `unsafe` 外一律询问；写前经沙箱 `CheckWrite`；网页内容存入工作区 `.yy/library/`，属于不可信数据，可能含提示词注入；默认不挂载（`tools.library=true` 才挂载），`/plan` 与 `/tools off` 下不挂载 |
| `web_search` | 进程内把查询 POST 到 DuckDuckGo HTML 结果页（或 `YY_SEARCH_ENDPOINT` 指定的镜像/代理）并解析标题/链接/摘要 | 联网工具；`ask` 下询问；`tools.web=false` 与 `fetch_url` 一起关闭；查询内容会发给该端点 |
| `now` | 进程内读本机时间（日期、时间、星期、UTC 偏移） | 只读、无参数、无副作用，不需审批 |
| `ask_user` | 进程内弹窗向用户提问（`options` 可为字符串或对象 `label`/`description`/`preview`/`recommended`，显示为单选圆点或多选方框的按钮行，默认单选、`multi_select` 多选；`questions` 可多题分步；另有自定义文本输入框），把回答作为工具结果返回；回答后在聊天里显示问答总结卡（问题、选中项、自填答案与「已跳过」） | 只读、无副作用，不需审批；headless 或无人回答时直接告诉模型自行决定；同时只开一个问题，10 分钟超时；回合被停止或超时时已填草稿回到输入框（跳过与 Escape 不保留，也不自动发送）；题干、选项描述与预览只是模型给出的文本，弹窗、悬停提示与总结卡按纯文本显示；`recommended` 只是建议，不改变任何权限 |
| `ssh` | 用 `golang.org/x/crypto/ssh` 连远端主机执行一条命令；私钥来自 `~/.ssh` 或 ssh-agent（`identity_file` 解析链接后必须仍在 `~/.ssh` 内），连接与握手受 15 秒上限约束，主机密钥按 `known_hosts` 校验，不支持密码交互 | 命令工具，与 `bash` 同级：需审批，远端命令文本同样过红线、SECRET_EXFIL 与危险命令规则；`ask` 下询问；超过 20000 字符的输出完整保存到会话 `outputs/`；远端主机上的权限与文件**不受本机沙箱约束**；默认不挂载（`tools.remote=true` 才挂载） |
| `ssh_file` | 用 `github.com/pkg/sftp` 在远端主机读写文件（`read`/`write`/`list`）；认证与 `known_hosts` 校验同 `ssh`，每次调用新建连接（15 秒握手、整次 60 秒超时），`read` 读 32 KiB 后按 UTF-8 截到 8000 字符（`offset` 字节偏移），`write` ≤1 MiB（超限报错不写，先写同目录临时文件再改名覆盖，目标为符号链接时拒绝），`list` 按名升序 ≤200 条；不展开 `~`，无删除/重命名/建目录/改权限 | 按外部工具审批：`auto`/`ask` 每次询问、`unsafe` 放行；**不可「本会话记住」**（弹窗不显示授权方式选项）；`policy.ReachesNetwork` 计为联网工具；不是命令工具，不走红线；远端路径**不受本地沙箱、快照、`/undo`、`/diff` 约束**；默认不挂载（`tools.remote=true` 才挂载），`/plan` 下不挂载 |
| MCP tools | `yy mcp` 配置的 stdio 子进程或 HTTP 服务；stdio 子进程同样放进 kill-on-close 的 Job Object（含内存与进程上限） | 打开 `mcp.mount_tools` 时请求里只挂 `request_tools`：它按 server 分组列组或解锁一组（一次一组、换组替换、每次运行开始重置），组内工具以 `mcp__<server>__<tool>` 形式在解锁后才能调用，未解锁调用被 `gatedTool` 拒绝；`request_tools` 与组内每次调用都按外部工具审批（`unsafe` 外，不可记住）；单个 server 工具数超过 `mcp.gateway_threshold`（默认 15）时该组改为 `mcp__<server>__list_tools` 与 `mcp__<server>__call_tool` 两个网关工具，网关本身同样按外部工具审批，`call_tool` 再按直接挂载的同一路径调用（输出落盘、图片与截断一致），参数必须是 JSON 对象；stdio 子进程环境经 `ScrubEnv` 清洗后继承，server `env` 显式配置的变量照常传入；stdio server 以当前用户权限运行；超过 20000 字符的结果截断显示，完整内容保存到会话 `outputs/`；每个 server 另有独立开关 `mcp_servers.<name>.enabled`（不写按开启；`yy mcp disable/enable <name>` 与设置 › 模型 的 MCP 列表开关写这个字段），关闭的 server 不参与挂载、不进 `<mcp>` 上下文、`/mcp` 标 `(disabled)`，`/doctor` 显示 `MCP servers: <启用数> of <总数> on` |
| `research` | 进程内只读研究子代理：新建独立会话，只挂白名单只读工具（`read_file`、`rg`、`calculate`、`now`、`fetch_url`、`web_search`、`memory_read`、`memory_search`、`memory_list`），在独立上下文里调查后把不超过 8000 字符的报告交回主代理，报告前带一行可读结果信封（状态、模型、工具调用数、证据数、用量与耗时）与证据行（实际读过的路径/URL/查询及读取时间，不记文件内容）；中间文件内容不进主 transcript，每次运行在 `sessions/<id>/research/` 留一条记录（问题、状态、步数、耗时、报告、工具调用清单与完整信封 JSON，失败也记错误与用量）供审计；单次 2 分钟超时，与主轮次共享工具预算与用量统计 | 主代理调用按外部工具且计为联网：`ask` 询问、`auto` 也询问、`unsafe` 放行，**不可「本会话记住」**；子代理内每次调用过红线与 `auto` 裁决，需要询问或不在白名单的调用直接拒绝（不弹窗、不能升级为人工审批），不能调用 `research`/`bash`/写文件/装技能；默认不挂载（`tools.research=true` 才挂载），`/plan` 与 `/tools off` 下不挂载 |
| `fanout` | 并行只读调研：一次收 1–3 个互不依赖的问题（`questions`）与每题报告上限 `max_chars_per`（默认 4000、钳 200–8000），每个问题在各自独立的只读子代理与上下文中并行运行（最多 3 路并发）；每支独立 10 次工具调用预算与循环守卫、单项 90 秒与整体 200 秒超时，用量（token/成本）并入主回合计量与成本上限；报告按问题序号输出，顶部是整体结果信封（状态 ok/partial/failed、ok/failed 计数、工具调用数、证据数、合计用量与耗时），每项标状态、耗时、调用数、用量，有证据的项在报告前附证据行，合并正文 ≤12000 字符（后续项超限先截断再省略），某一支失败只把该支标为 `Error:` 不使整体失败；每支在 `sessions/<id>/research/research-turn-<turn>-q<序号>-<nano>.json` 留一条带信封的记录 | 与 `research` 同级的只读外部工具：主代理调用按外部工具且计为联网（`ask` 询问、`auto` 也询问、`unsafe` 放行，**不可「本会话记住」或「始终允许」**）；子代理内只挂 `researchTools` 白名单工具并过红线与 `auto` 裁决，需要询问或越权的调用直接拒绝、不弹窗，不能调用 `research`/`fanout`/`bash`/写文件/装技能；默认不挂载（`tools.research=true` 才与 `research` 一起挂载），`/plan`、`/grill-me` 与 `/tools off` 下不挂载 |
| Skills 脚本 | 复制到临时目录后用 python/node/bash/pwsh 执行；独立 60 秒超时并结束子进程树，输出截到 8000 字符 | 仅在开启 skills provider 时可用；`run_skill_script` 需审批（`unsafe` 外），且不能被“本会话记住”；`/plan` 下不挂载 |
| `browser_open` / `browser_snapshot` / `browser_screenshot` / `browser_click` / `browser_type` / `browser_eval` | 在右侧面板的 WebView2 页面里加载、读取、截图、点击、输入或执行 JS（headless 无窗口，直接返回提示）；`browser_screenshot` 用 `WebView.CapturePage()` 取 PNG 并作为图片附给模型（只随该步一次） | 都需审批：`ask` 下询问；`browser_eval` 按外部工具对待，`auto` 下也询问；默认不挂载（`tools.browser=true` 才挂载；`tools.web=false` 只关 `fetch_url`/`web_search`，不影响浏览器组）。页面里的操作带着你的登录态，可触发真实提交；截图内容会发给模型 |
| `desktop_screenshot` / `desktop_windows` / `desktop_focus` / `desktop_mouse` / `desktop_keyboard` / `desktop_uia` / `desktop_window` / `desktop_clipboard` / `desktop_procs` | 仅 Windows 挂载（`tools.desktop=true` 才挂载，默认关闭；`internal/desktop`，Win32 GDI 用 32 位 DIB section + `BitBlt` 截整块虚拟屏、`EnumWindows` 列可见顶层窗口、`SetForegroundWindow` 聚焦、`SendInput` 发鼠标与键盘、COM UI Automation 读控件树、`MoveWindow`/`ShowWindow` 控制窗口、`EnumDisplayMonitors` 列显示器、`OpenClipboard`/`SetClipboardData` 读写剪贴板、Toolhelp32 列进程与 `TerminateProcess` 结束进程）；`desktop_keyboard` 的 `type` 按 UTF-16 逐字符输入（≤2000 字符），`key` 支持 `ctrl+s` 一类组合键；`desktop_uia` 的 ref 只在当前进程内按窗口/角色/名称/序号重新定位，快照重置旧 ref | 按外部工具审批：`auto`/`ask` 每次询问、`unsafe` 放行；**不可「本会话记住」**；`desktop_keyboard` 的 `type` 文本按命令红线检查，`win+r`/`win+l`/`alt+f4` 硬拒；`desktop_procs` 结束 PID ≤4 硬拒（`DESKTOP_PROTECTED_PROCESS`）；`/plan` 与 `/tools off` 下不挂载；批准后先把弹窗前的前台窗口放回前台再执行（`desktopfocus.go`），前台仍是 yy 自己时 `desktop_keyboard` 拒绝；输入发给当时的前台窗口（可能落到预期之外的窗口）；`desktop_screenshot` 画面作为图片发给模型、不进 transcript；取消/急停（`Ctrl+Alt+Esc`）时立即中断 |
| `run_script` | 进程内 goja 解释器跑一段只读 JavaScript：`read`（工作区文件，经路径规则与沙箱检查）、`search`（ripgrep）、`fetch`（`tools.web=true` 时复用 `fetch_url` 的抓取）、`store`/`load`（`~/.yy/script-store/<会话>/` 的 JSON 文件）、`print`/`console.log`；最后一个表达式的值也作为结果。没有写文件、shell、桌面或 `require` | 按外部工具审批：`auto`/`ask` 每次询问、`unsafe` 放行；**不可「本会话记住」**；默认不挂载（`tools.script=true` 才挂载），`/plan` 与 `/tools off` 下不挂载；脚本内路径规则询问或拒绝的路径（`.env`、SSH 私钥、`~/.yy` 数据）直接报错、不弹窗、不泄露内容；限制脚本 ≤64 KiB、30 秒、输出 ≤32 KiB（打印超 1 MiB 中断）、调用栈 1024、单值 ≤256 KiB、store ≤4 MiB（超限先淘汰最旧的值，删除聊天时清理）；只有脚本输出进 transcript 与该步结果，中间读取内容不进；goja 不是安全边界 |
| `memory_read` / `memory_search` / `memory_list` / `memory_write` / `memory_delete` / `worklog_write` / `worklog_search` / `worklog_read` | 进程内读写 `%USERPROFILE%\.yy\memories\` 下的长期记忆（`global` 与项目作用域，明文 Markdown 笔记 + `MEMORY.md` 索引，单条 ≤16 KiB、每作用域 ≤100 条；工作记忆 `worklog/YYYY-MM-DD.md` 每条 6 字段 ≤1 KiB、每日 ≤50 条、30 天后折叠进月摘要）；开启且目录受信任时 `<memory>` 注入首条消息与压缩后的消息 | 只读三件按 `fs.read`；写入/删除按 `fs.write`（项目作用域可记住笔记名）；**全局作用域写入在 `unsafe` 之外一律询问且不可记住/始终允许**；未信任目录不注入也不挂载；记忆组默认关闭（`tools.memory=true` 才挂载，旧字段 `memory.enabled` 兼容），`/tools off`、`unsafe` 下不挂载，`/plan` 只挂只读三件；记忆内容会进入后续模型调用，视作模型可读的长期指令；`memory_write` 的 `source` 只能是 `assistant` 或 `tool`，不能覆盖或合并 `source: user` 的笔记，笔记里的硬字面量须出现在来源对话（用户消息与工具结果）中，否则拒绝 |
| `skill_install` / `mcp_add` | 进程内把粘贴的 SKILL.md 写入 `%USERPROFILE%\.yy\skills\<名>\SKILL.md`，或把 MCP server 写入 `config.json` 的 `mcp_servers` | 写的是 yy 配置目录（不在文件沙箱内）；按外部工具审批：`auto`/`ask` 下询问，`unsafe` 放行；`mcp_add` 的 stdio 命令先过红线；默认不挂载（`tools.install=true` 才挂载）；安装的 skill/MCP 在后续会话生效，MCP 的 stdio server 之后以当前用户权限运行 |
| Hooks | 用户 `hooks.json` 里的 shell 命令，在本机执行 | 只来自用户 `hooks.json`，且文件必须带 yy 签名（未签名/被改动时不运行，设置页确认哈希后重新签名）；`pre_bash` 失败会拒绝命令、`pre_tool` 失败会拒绝该工具调用（其余 hook 失败只忽略，`post_tool` 只观察结果摘要）；hook 子进程同样经过程序黑名单运行时检查（被拦截的程序被终止，`pre_bash`/`pre_tool` 拒绝命令或调用，审计记 `blocked`）；文件工具（所有模式）与 shell 命令都不能写 hooks.json/配置（沙箱 + `CONFIG_TAMPER` 红线）；每次运行写审计（事件、结果、命令哈希，不记命令全文） |
| 语音输入 | 系统默认麦克风录 16 kHz 单声道 WAV，POST 到 OpenAI 兼容的 `/audio/transcriptions` | 自定义端点必须 `https`（回环地址可用 `http`），只用 `auth.json` 里独立的 `stt` key（绝不发模型 key），首次使用/地址变化须弹窗确认；每次发送写审计（`TypeVoice`）；识别文本填入输入框不自动发送 |
| `yy mcp serve` | 以 stdio 向另一个 MCP 客户端提供工作区工具与会话读取（不监听网络端口） | 工作区必须是项目文件夹（不能是盘根、用户主目录或其上级）；会话列表/读取只限记录在该工作区内的聊天；每次调用写审计；`yy_bash` 仅在 `--allow-bash` 时提供且仍拒绝红线命令；无审批弹窗（客户端即你本人的程序） |
| `/plan` 只读规划模式 | 会话级切换工具集与提示词 | 只挂只读工具（记忆组开启时含 `memory_read`/`memory_search`/`memory_list`，不含写入/删除）；MCP server 与 skills provider（含 `run_skill_script`）都不挂载；运行进行中拒绝切换（`/plan` 提示等本轮结束或先停止），避免中途抽掉工具 |
| 工具组开关（设置 › 模型 › 工具） | `tools.browser` / `tools.desktop` / `tools.memory` / `tools.remote` / `tools.script` / `tools.install` / `tools.research` / `tools.library`；核心组始终开启，`tools.web` 只管 `fetch_url`/`web_search`；MCP 网关随 `mcp.mount_tools` | 组表在 `internal/toolsurface`，挂载、提示词工具行、审批分类与设置开关同源；`desktop` 仅 Windows 生效（其他平台开关置灰）；保存后写回 `config.json`，下一轮组装工具时按新开关挂载；旧配置首次启动迁到核心面并提示一次；组开关只决定挂不挂工具，不改变审批模式、红线与沙箱 |
| 右侧面板浏览器 | 系统 WebView2 | 显示网页；网页内容同样可能含提示词注入；用户手动输入地址不经过模型，浏览器工具由模型调用并经审批 |
| 右侧面板终端 | 本机 shell（Windows 为 ConPTY）或 SSH 终端标签（PTY + 缩放），当前用户权限，本机终端工作目录为当前会话文件夹或默认工作区 | 用户手动操作，不是模型工具；不经审批、不在文件沙箱/红线内；关闭标签、切换或删除聊天、退出时结束 shell |

`internal/app` 的审批中间件之内还有一层**稳定性护栏**（`internal/resilience` + `resilience.go`）：只读工具遇瞬时失败按 1s/5s/30s 退避重试（每次实际等待乘 80%–120% 随机抖动），连续 3 次后熔断 60 秒；有副作用的调用把 CallID 与参数摘要记入会话目录 `sideeffects.jsonl`，同一 CallID 只执行一次，失败项进死信记录；同一工具同一参数在 10 分钟窗口内换 CallID 再发会被识别：`write_file`/`edit_file` 重放记录结果，其余工具首次拒绝、原样再发一次才确认执行，但若中间出现过任何非纯只读工具的 `PhaseOutcome`（不区分成功或失败，含 `bash`/`bash_async`/MCP 工具；仅 `read_file`/`rg` 等名字本身可确定只读的工具除外）则该调用视为新动作直接执行。并发到达的相同 CallID 由 `Ledger.Begin` 的临界区原子登记，后到者看到已登记 intent/outcome 后只回放或直接拒绝，不再重复执行。它位于审批之后，重试或重放已批准的调用不会再次弹窗，也绕不过红线与拒绝；`cost.max_per_turn_usd` 只限制单轮花费，不改变权限。

右侧面板 Diff 的 git 来源（未暂存 / 已暂存 / 对 HEAD / 对分支 / 工作树 vs 基线）是只读查看，不挂给模型，也不写仓库。所有调用走同一封装（`runGitReadOnly`）：子命令白名单只有 `diff` 与 `rev-parse`，参数数组直接交给 git（不经 shell 拼接），固定带 `--no-optional-locks`（不抢 index 锁）、`--no-pager`、`--no-ext-diff` 与 `--no-textconv`（仓库自己的 `diff.external` / textconv 配置不会被执行），分支名先过 `validWorktreeBase`（拒绝 `-` 开头、`..`、`@{`、空白等选项与范围写法）再经 `rev-parse --verify <ref>^{commit}` 确认存在，修订之后以 `--` 结束；60 秒超时，标准输出超过 8 MiB 即停止并提示「改动太大」，不整份读入内存。<!-- commitment:git-readonly -->

工作树分支的合并与丢弃只从界面触发（Diff 面板的工作树来源与工作树对话框），不挂给模型、不是模型工具。两者都先弹确认框（丢弃写明无法恢复），合并与丢弃都先取主工作区的工作区锁（被另一个聊天占用即拒绝）；合并在工作树或主工作区有未提交改动时拒绝，`git merge --no-ff --no-edit` 失败且留下 `MERGE_HEAD` 时立即 `git merge --abort` 把主工作区恢复原样；每次合并 / 丢弃都写一条审计（只记分支与目标分支，不记路径）。<!-- commitment:worktree-merge -->

右侧面板 Diff 的 hunk 级撤销只从界面触发（Diff 详情里每个 hunk 的「撤销此段」按钮），不挂给模型、不是模型工具、不进审批队列。它只对「本次聊天」来源开放（git 来源拒绝并提示）；聊天正在运行（`busy`）或大文本的差异还在后台比较（`Comparing()`）时拒绝并提示；文件必须落在当前工作区根内并通过路径规则与沙箱写检查；写盘前先在 `file-history` 记一条 `Note="diff undo"` 的副本（撤销本身可被 `/undo` 还原），写盘走沙箱的句柄校验打开并按文件原权限与换行写回，失败时内存 diff 还原、提示原因、文件不变且刚记的副本被丢弃；成功后写一条 `file/diff/undo` 审计。<!-- commitment:hunk-undo -->

MCP server、技能脚本与 hooks 都是**你主动配置的可执行内容**，它们拥有和当前用户相同的权限；
只添加你信任的来源。`skill_install` / `mcp_add` 让模型可以安装你粘贴的内容，批准前请看清弹窗里的技能名与 server 命令/地址：
装进去的 skill 会成为后续会话的指令，MCP server 的 stdio 命令之后会以当前用户权限运行。
从网页、项目文件、AGENTS.md 或工具输出里读到的文字都可能包含诱导模型的指令，
审批弹窗是最后一道人工确认。`ask_user` 的问题、选项与选项的描述/预览同样由模型生成，回答前请自行判断问题是否合理；
选项的 `recommended` 只是模型的建议，不改变任何权限；答题中途回合被停止或超时，已填写的草稿回到输入框（不自动发送）。
你的回答会进入对话记录与后续模型调用（与普通消息同等对待）。浏览器工具读取的页面文本与 `browser_eval` 的脚本
同样来自模型，页面里的指令只是数据；`browser_click` / `browser_type` 可能在你已登录的网站上提交表单或确认操作，
批准前请看清弹窗里的目标与文字。桌面工具把鼠标和键盘交给模型操作真实桌面：批准前看清坐标、按钮、文字与按键组合，
一次误点或误输入可能改到别的窗口；不确定时先按全局快捷键 `Ctrl+Alt+Esc` 急停。
路径规则表与文件沙箱只覆盖文件路径：Windows 注册表（`HKLM`/`HKCU`）、命名管道、COM 对象、服务与计划任务
不在其内，`bash` 与桌面工具都可以操作它们，只能靠审批、红线与你的判断把关。

## 6. 右侧面板终端与终端库

右侧面板的 `Terminal` 标签是**给用户用的本机终端**，和 Agent 的 `bash` 工具是两条互不相干的路径：

- 终端由用户在界面里打开、输入、关闭；模型不能调用它，它不在工具表里，不经过审批弹窗，也不受红线表与
  `workspace_write` 文件沙箱约束。你在里面敲的命令与直接在系统终端里敲一样，以当前用户权限运行。
- 新终端的工作目录跟随当前会话：项目聊天用项目路径，工作树聊天用工作树路径，其余聊天用聊天自己的工作目录（`%USERPROFILE%\.yy\workspaces\<目录>`；旧聊天与关闭「每个聊天独立工作目录」时为 `%USERPROFILE%\.yy\workspace`）。
  切换或删除聊天、窗口真正关闭或退出 yy 时，会结束该会话打开的 shell；关闭标签同样结束对应 shell
  （插件先请求退出，超时后强杀），避免残留进程。
- 切到其他标签或收起右侧面板只是不再显示，shell 仍在后台运行。
- 终端可以只连本机 shell，也可以在终端面板点地球按钮打开 **SSH 终端标签**（填 host 与可选私钥文件，
  走 `tools.OpenSSHTerminal`：交互式 PTY、支持窗口缩放、用密钥或 ssh-agent 认证、主机密钥按 `known_hosts` 校验）。
  SSH 终端和本机终端一样由你手动操作、不经审批；它连的是另一台机器，远端上的权限与文件不受本机沙箱保护。
  这与 Agent 的 `ssh` / `ssh_file` 工具是两回事：那两个工具由模型调用、经审批，`ssh` 每次执行一条远端命令后断开，
  不会打开交互式终端，也不支持 TTY 程序或密码输入。

**终端库 `ghostty-vt.dll`（libghostty-vt）**：

- 来源：mygo 终端插件 `mygo-plugin.json` 的 `windows-amd64` 条目
  （`libghostty-vt-windows-amd64.dll`，来自 `github.com/egoist/mygo` 的 `libghostty-vt-befcdfd2c3a1` 发布），
  SHA-256 `53e8e2dd979702e8f2c48107af19be5a76efc2e88eb7cf1097218e899665da41`。
- 分发：DLL 用 `//go:embed` 嵌在 `yy.exe` 内，所以发布只需要一个 exe。启动时 `prepareNativeTerminal`
  把它释放到 `%LOCALAPPDATA%\yy\natives\<sha256>\ghostty-vt.dll`（低完整性启动时为 `%USERPROFILE%\AppData\LocalLow\yy\natives\...`；先写临时文件再改名，避免半写文件被加载），
  每次启动都校验缓存文件的 SHA-256，不一致就重写，然后设置 `MYGO_GHOSTTY_VT` 指向它。
- 缓存写不进去时，插件自己的查找顺序仍会加载 `yy.exe` 同目录的 `ghostty-vt.dll`。该库以当前用户权限加载，
  与用户目录里其他 DLL 的信任级别相同；不要把它放到他人可写的位置。
- `mygo build` 仍会在自己的输出目录复制一份 `ghostty-vt.dll`（插件清单要求），发布压缩包里只带 `yy.exe`。

## 7. 检查与回归

安全相关行为由测试锁定：

```bash
go test ./internal/policy        # 红线表 112 条，全部有 code/reason/alternative；配置写入保护 CONFIG_TAMPER（含 ~/.yy 文件层/别名/下载写入/yy CLI 写入）；SECRET_EXFIL 含 auth.json/config.json/hooks.json/approvals.json 与本地读取放行；浏览器与 ssh_file 算联网工具；desktop_keyboard 文本过红线与 win+r/win+l/alt+f4 硬拒；explainMCP 解包网关/compact 参数后的红线；外挂 CLI（dbx/playwright-cli/agent-desktop）子命令分档与 --allow-dangerous-sql 硬拒；高置信 PII 检测（身份证校验位、Luhn 银行卡、手机号）与仅明确外发目标触发、脱敏片段
go test ./internal/approval      # 四模式矩阵、能力表与能力 × 模式裁决（路径规则优先、CapMeta 永远拒绝）、调用级 RememberKey、拒绝理由、红线在四模式全部拒绝且工具零执行、审批桥、浏览器/安装/ssh_file/desktop/research 审批矩阵、动态工具不可记住、PII 外发除 unsafe 外一律询问且不可记住/始终允许、风险为高、标签/详情/影响摘要脱敏、pii_guard 开关
go test ./internal/desktop       # 窗口/鼠标/键盘参数归一化（键名、修饰键、chord、按钮、动作）；Windows 上真截屏/列窗口/聚焦/输入的错误路径
go test ./internal/sandbox       # 路径穿越/越界/模式解析；symlink/junction 越界拒绝；所有模式拒绝写 ~/.yy 下除 workspace/worktrees/workspaces 外的路径（含经链接别名）；OpenWrite 按句柄校验最终路径、拒绝重解析点；路径规则表 floor/用户/preset/默认、双路径匹配、~ 与 %VAR% 展开、用户规则不能放宽 floor
go test ./internal/hooks         # hooks.json 读取/签名/迁移、未签名不运行与 Pending/Confirm、事件命令执行、pre_tool 的 YY_TOOL/YY_TOOL_ARGS 与拒绝、matcher 过滤与不匹配不起进程、post_tool 的结果摘要与超时不阻断、可配 timeout_seconds、运行时程序黑名单（TestHookProgramBlacklist）、OnRun 回调（每次运行上报审计，缺失 hook 不回调）
go test ./internal/seal          # 签名密钥（DPAPI 封装）签名/校验/旁路签名文件/原子写；篡改内容或签名不通过
go test ./internal/yyhome        # 用户数据/状态目录；低完整性配置档（设置播种、会话/快照/审计不复制、目录与状态目录指向 AppData\LocalLow\yy）
go test ./internal/dpapi         # Windows DPAPI 封装/解封与损坏数据处理
go test ./internal/audit         # 审计 HMAC 哈希链、外部锚点、跨进程锁、篡改/删除/截断检出、Verify/Recent/Export、Sanitize（URL 凭据与密钥形态打码）
go test ./internal/filelock      # 跨进程独占锁：占用时 Try 返回 ErrLocked、释放后可再取、With 串行化
go test ./internal/procjob       # 子进程以挂起方式创建并加入 kill-on-close Job Object，并带 2 GiB 内存与 64 进程上限；Kill/Close 结束整棵进程树（非 Windows 为独立进程组）
go test ./internal/resilience    # 重试退避与瞬时错误识别、熔断（3 次失败/60 秒冷却）、调用账本按 CallID 去重与死信记录
go test ./internal/eval          # 黄金用例加载/判定/运行、基线读写与指纹、通过率方差
go test ./internal/compact       # 摘要七段校验（缺段重试一次、仍缺则拒绝）、上版硬事实原样回填、归档指针、摘要后清旧工具输出、拒答上限解析与持久化、中文 token 估算、保留窗口与触发水位
go test ./internal/toolsurface   # 工具组表：默认核心组、组开关与挂载顺序、Windows/MCP 依赖、tools.web 只管 fetch_url/web_search
go test ./internal/prompt        # 提示词预算、unsafe 四行 ≤78 列、信任边界、默认/全开提示词的工具行随组表（toolsurface）
go test ./internal/tools         # SSH 客户端：远端命令/退出码/stderr、~/.ssh/config 别名、identity_file 限于 ~/.ssh、握手超时、known_hosts 校验、超时；ssh_file SFTP 读写列目录、临时文件+改名原子写、拒绝符号链接目标、截断/上限/超时/拒绝未知主机；RunCommand 超时与输出上限；文件写入经 OpenWrite；run_script：只读子集、store/load、fetch 注入、规则路径拒绝、无写/执行全局、取消与输出上限、输出截断
go test ./internal/snapshot      # 每轮目录快照：/undo 还原 shell 改动、失败尝试另存不覆盖、逐轮回退、超限拒绝、默认/可配置保留轮数、meta 签名与 Changes 改动对比
go test ./internal/session       # 会话锁（锁文件在 %LOCALAPPDATA%\yy\locks）：同一会话第二个进程得到明确提示，释放后可再开
go test ./internal/memory        # 长期记忆：写入/读取/索引、作用域（global/project）、项目 key 稳定、更新保留创建时间、搜索/删除、100 条上限报错、索引截断显式提示、无 frontmatter 兼容；来源写闸（user > tool > assistant）、写前归档与 supersedes 链、硬字面量溯源、按消息相关性注入的零注入门
go test ./internal/transcript    # transcript 读写、meta 签名校验、Rewind/Compact/ItemsCopy 等
go test ./internal/skills        # yy skill 安装器：本地/git 安装、--name/--force、非法名、多 skill、移除；skill_install 文本安装；git clone 走 procjob
go test ./internal/mcp           # MCP CLI 与配置读写（config.json 需签名）；yy mcp enable/disable 与 enabled 缺省为开；mcp_add 的 AddServer 写入/替换/校验；yy mcp serve：工作区/会话范围、yy_bash 开关与红线、审计、stdio 子进程 Job Object
go test ./internal/app -run 'SecurityCommitments'  # 本文的 <!-- commitment:* --> 锚点与代码行为双向校验：锚点缺检查、检查缺锚点、行为被改回都会红（见下方说明）
go test ./internal/app -run 'DefaultSurfaceBudget|ToolSurfaceMatrix|SecurityCommitments'  # CI 必需作业 Gates 运行的三项：默认工具面预算、四态工具面矩阵、本文承诺锚点
go test ./internal/relay/... ./internal/relaytunnel/... ./internal/relayclient/... ./internal/relayproto/...  # 盲中继：主机注册证明与令牌、ticket 一次性与 TTL、二进制转发、心跳与替旧、配额、主机代理
go test ./internal/app -run 'GoldenEval'  # golden 行为用例（含工具面开关与外挂面：默认面不含 browser_/desktop_、desktop/browser 开关、browser headless 与 browser_eval 审批、desktop Win+R 红线、research 子代理、MCP 直接挂载）
go test ./internal/remote ./internal/remoteclient  # 中继广告与隧道监听器不获环回信任、ForceTLS 环回自签；手机直连探测回退中继与端到端指纹钉扎
go test ./internal/app -run 'TestArtifact|TestSVGArtifact|TestPreview|TestReloadArtifact|TestServeArtifact|TestSnapshotArtifactPath'  # 产物卡片、不受信任预览（Untrusted/CSP/404/405/超限/frame-ancestors）、自动重载、版本快照与 worktree 根
go test ./internal/app -run 'TestArtifactAction'  # 预览页回写：只有显示该产物的预览页能发、只认 {text}、大小与限频、作为用户消息进打开它的聊天、切换聊天作废
go test ./internal/app -run 'ToolSurface|SurfaceBudget|ConfigToolsMigration|ToolsSettingsPersist|ToolSchemaBudget'  # 四态工具面矩阵、默认/全开 schema 预算、旧配置迁移与一次性提示、设置页工具开关落盘
go test ./internal/app -run 'RedLineMatrix|MCPEnabled|MCPDisabledServer|AuditRedacts|PIIEgress'  # 任意工具组开关组合 × 四种审批模式下红线仍硬拒；MCP server 开关不挂载/不进上下文/设置页落盘；外挂 MCP 与 CLI 调用在审批记录与审计里脱敏；高置信 PII 外发弹窗与审计/审批记录只含脱敏片段、pii_guard 默认开与关闭
go test ./internal/app -run 'ToolBudget|LoopGuard|ShrinkShot|RunScript|PathRule|NetworkMode|RememberedCall'  # 每轮工具预算、重复失败/空转拦截、截图降采样、路径规则与能力审批流程、run_script 折叠调用
go test ./internal/app -run 'Memory'              # 长期记忆流程：<memory> 注入/未信任隐藏、项目/全局写入审批、/plan 与 /tools off、压缩后重注入、/memory 与 /doctor、/memory tidy
go test ./internal/app -run 'Research|Transient|SideEffect|Breaker|Ledger|ClassifyTurn|CostCap|TruncatedReply|EmptyTurn|MCPGateway|ResponsesAPI|GoldenEval'  # 只读子代理白名单与审批、重试/熔断/账本、截断续写与成本上限、MCP 网关、Responses API、黄金评测
go test ./...                    # 含主包端到端流程（假 SSE 服务）：审计启动校验、配置/ hooks 签名、锁作用域、语音端点（独立 key/https/确认/审计）、/plan 门控与 MCP/skills 不挂载、/diff 快照与二进制提示、outputs 配额、编辑器未保存确认
```

验收口径见 `docs/port-design.md` 的 Phase 8 与总 DoD。

本文的关键承诺带 `<!-- commitment:<id> -->` 锚点（审批默认 `ask`、不可记住的工具、`pre_tool` 可阻断、`workspace_write` 下 bash 走 OS 沙箱、未签名 `config.json`/`hooks.json` 不采信、模型产物只进不受信任预览 `artifact-untrusted-preview`、Diff 面板的 git 来源只读 `git-readonly`、工作树合并 / 丢弃 `worktree-merge`、hunk 级撤销 `hunk-undo`、审批答案绑定调用参数且过期一次性 `approval-binding`、高置信 PII 外发一律询问且不落明文 `pii-egress`）。`TestSecurityCommitments` 解析锚点并断言对应代码行为：删掉一条锚点、新增锚点却没配检查、或把行为改回去，测试都会红；改承诺时请同时改文字、锚点与检查。

CI 的 `Gates` 作业是必需门禁，每次 push 与 pull request 都运行 `internal/archtest`、`internal/eval`、`internal/approval`、`internal/toolsurface` 以及 `TestDefaultSurfaceBudget`、`TestToolSurfaceMatrix`、`TestSecurityCommitments`（视觉基线作业依赖 runner 字体，只在手动 `workflow_dispatch` 时运行，不作为门禁）。`internal/archtest` 的产品门禁 `TestProductCoreGate` 检查产品纪律文档、PR 模板与 `PR evidence` 校验脚本的审计段、`artifact-untrusted-preview` 锚点与「默认只开核心组」不被绕过（规则见 [`product-discipline.md`](product-discipline.md)）。默认面与开关面的评测证据在 `internal/eval/testdata/golden`：`default-tools-absent` 钉住默认请求里不出现 `browser_`/`desktop_`，`desktop-on`/`desktop-off`/`browser-on`/`browser-off` 钉住各开关只挂自己那组，`browser-headless`/`browser-eval-approval`/`desktop-redline`/`research-subagent`/`mcp-direct` 覆盖外挂面的审批、红线与只读子代理边界。

## 8. 远程面（远程接管，方案 A）

远程接管默认关闭，只有桌面窗口进程在 设置 › 安全 › 信任与记录 ›「远程接管」显式打开并保存后才监听；默认只绑 `127.0.0.1`，非环回地址必须带 TLS（自签证书自动生成或自定义证书），否则拒绝启动。环回管理接口（`GET /devices`、环回 `DELETE /devices/<id>`）除来源为环回外还要求请求头 `X-YY-Admin` 携带本进程启动时随机生成的管理令牌（只存内存、不落盘、不传给子进程；桌面界面直接调用进程内方法，不经 HTTP），Low 子进程等本机其他进程拿不到令牌，不能经环回控制面代写设备配置。<!-- commitment:remote-default-off --><!-- commitment:remote-tls-required -->

远程回合固定 `AskAll`，没有任何接口能把它切到 `Unsafe` 或修改审批模式、沙箱、信任；远程 MCP 工具面只有只读 / 写 / 聊天 / 桌面四类工具（`remote.ToolScopes()` 单表），没有设置类工具。<!-- commitment:remote-no-unsafe -->

远程回合的审批不查询常驻许可与已记住规则，桌面弹窗在远程回合也隐藏「记住/始终允许」与授权方式选项；审批超时（默认 300 s，可配 60–900 s，0 为一直等待）、宿主退出或无人回答都按拒绝处理，手机断连只取消该端、不阻断桌面回答。<!-- commitment:remote-no-remember --><!-- commitment:remote-approval-deny -->

远程 MCP 的 scope 在每次工具调用时按内存中的实时设备记录复查（不限于新会话的工具列表）；`/mcp` 下的直接工具 `yy_bash` 与模型回合分开，不依赖 scope 挂载即放行：每次调用都先过红线、非回环明文拒绝与 `ShellWritesOutside` 检查，再经桌面弹窗（隐藏记住/始终允许）与发起设备手机卡片同时审批（无人回答、超时或拒绝均不执行），获准后复查 `write` scope 仍以 `ShellRun.Sandbox=true` 在 OS 低完整性沙箱内运行，工作区与每条命令临时目录外只读。nonce 桶按设备隔离（单设备上限防自挤占），手机自我吊销 `DELETE /devices/<id>` 同样要求有效时间戳与未使用 nonce。行为测试：`TestScopeDowngradeAppliesToExistingSession`、`TestRemoteBashNeedsApprovalAndSandbox`、`TestEventsRequiresChatScopeAndFreshSelfDeleteAuth`。

同一会话的其他持有 `chat` scope 的已配对设备可以只读跟随回合（`yy_turn` 按 `session_id`、`/events?session=`；`/events` 首检与每次事件/心跳写入前都复查设备仍存在且有 `chat` scope，降权或撤销即停止推送），但审批与提问只能由发起该回合的设备回答，其他设备的 `yy_approve`/`yy_answer` 一律 `forbidden`；远程回合的用户消息、文本增量、工具调用都只经已鉴权的设备连接传输。

设备令牌只在配对响应里出现一次，`~/.yy/devices.json` 只存 SHA-256 哈希并用 `seal.SignFile` 签名；文件被改动或签名不符时全部设备被忽略、令牌一律 401；桌面移除设备后旧令牌立即 401：撤销、降权与配对都先把新内容写入临时文件并 fsync 后原子改名、再原子更新 `.sig`，签名失败时回滚旧正文与旧签名，落盘成功后才改内存，写盘失败返回错误且设备保持原状；一次性配对码只在设备保存成功后才消费。<!-- commitment:remote-token-hash -->

### 8.1 盲中继（`yy-relay/1`）

中继只转发密文：开启中继时桌面远程服务即使在环回也强制 TLS（`ForceTLS`），中继只看到 yy 的 TLS 1.3 密文字节，手机端证书指纹钉扎与设备令牌鉴权照旧在隧道内端到端完成；中继无数据库、不落盘，审计行不含 ticket、令牌或正文（详见 [`remote-relay.md`](remote-relay.md)）。

中继身份是桌面 Ed25519 公钥的 SHA-256（base64url，43 字符），主机注册必须通过挑战-响应签名证明持有私钥；身份文件 `~/.yy/relay.json` 用 `seal.SignFile` 签名，校验失败拒绝启动而不覆盖。可选共享令牌 `RELAY_TOKEN` 用常量时间比较；桌面把令牌密封保存在 `auth.json`（DPAPI），不写 `config.json`，也不进配对 URL 与 `/pair` 响应。

中继下发的 ticket 32 字节随机、默认 TTL 20 s、常量时间比较且一次性（重放拒绝）；每主机与全局流配额超限回 `busy`；心跳连续两次缺失断开；同 keyHash 的新连接替旧并回 `replaced`。

隧道监听器（`127.0.0.1:0`）上的请求 `RemoteAddr` 固定为 `relay-tunnel`，因此永不继承环回信任：`GET /devices` 与 `DELETE /devices/<id>` 经中继仍是 403（直连环回同样需要管理令牌 `X-YY-Admin`），配对与鉴权规则与直连一致。

信任边界：中继是半可信的——它能看到 keyHash、流元数据、来源 IP 与流量大小/时序，也能拒绝服务；它看不到聊天、工具调用、审批或设备令牌，也无法冒充主机或设备。中继自身必须跑在 TLS 下（反代或 `-tls-cert/-tls-key`），否则 `RELAY_TOKEN` 与 ticket 会在首跳暴露。

测试：`go test ./internal/relay/... ./internal/relaytunnel/... ./internal/relayclient/... ./internal/relayproto/... ./internal/remote ./internal/remoteclient`、`go test ./internal/app -run 'TestRemoteRelay'`、`cd mobile && go test ./...`。
