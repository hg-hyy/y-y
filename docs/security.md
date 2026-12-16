# yy 安全模型

本文说明 yy 在安全上**做什么、不做什么**，以及使用时应守住的边界。yy 是一个本地桌面 Agent：
模型只能通过下面列出的工具影响这台机器，而每个工具都跑在当前登录用户的权限里。

## 一句话结论

- **shell 没有沙箱**：`bash` 命令由本机 shell 以当前用户权限直接执行，能做的事和你在终端里手敲一样。
- **审批是防误操作，不是隔离边界**：审批弹窗和红线表用来拦住手滑和常见危险命令，不构成安全沙箱，也不能替代系统权限或虚拟机隔离。
- **文件沙箱只管文件工具**：`workspace_write` 限制 `read_file` / `write_file` / `edit_file` 的路径，不管 `bash`。
- **未信任目录不加载 AGENTS.md 与项目 skills**：项目里的 `.yy/commands`、`.agents/skills`、`.yy/skills`、`AGENTS.md` 只在信任后读取。
- **密钥文件权限 0600**：API key 存在用户配置目录的 `config.json`（0600，明文）；会话 transcript 也是明文。
- **红线永不越过**：所有模式（含 `unsafe`）下，命中红线表的命令都在进入审批前被硬拒，工具不会执行。

## 1. shell 没有沙箱

`bash` 工具通过本机可用的 shell 执行模型给出的命令：

- Windows 上依次探测 `pwsh`、`powershell.exe`、Git Bash；
- 其他系统使用 `bash -lc`（或本机可用的 shell）。

命令**以当前用户权限运行**，工作目录是会话项目文件夹（无项目时是主目录）。它可以读写你有权限的
任何文件、访问网络、启动子进程。yy 没有容器、没有低权限账户、没有系统调用过滤，也没有把命令放进
虚拟机。想获得真正的隔离，请自行在受限账户、容器或虚拟机里运行 yy。

`workspace_write` 沙箱只作用于文件工具（`read_file` / `write_file` / `edit_file`），阻止通过 `..`
或绝对路径走出工作区；它不限制 shell，也不限制 `bash` 里执行的 `rm`、`mv`、重定向等操作。

## 2. 审批是防误操作，不是隔离边界

每次工具调用先经过两层：

1. **红线 Guard（硬拒）**：`internal/policy` 的纯规则表检查命令，命中红线（格式化/分区、`rm -rf /`
   一类无界删除、关机重启、凭据外发等，回归表 ≥50 条）时直接返回拒绝，**不弹窗、不可被批准、工具不执行**，
   并告诉模型不要换个写法重试。
2. **审批模式**：
   - `auto`：只读与安全调用自动放行，危险或联网调用询问；
   - `network`：联网调用也询问；
   - `always`：每个需要审批的工具都询问；
   - `unsafe`：不询问、沙箱关闭、只挂 4 个基础工具，但红线 Guard 仍然硬拒。

审批弹窗显示工具名、参数摘要与当前模式，可以选「本会话记住此工具」（只记住工具名，红线仍硬拒）。
`unsafe` 只对当前会话生效，不写配置，窗口标题与界面显示 `UNSAFE` 标记。

**为什么说审批不是隔离边界**：红线表基于命令文本匹配，可以被编码、脚本、别名或自写程序绕过；
审批依赖用户看懂参数后做判断，也可能被误导点击允许；`unsafe` 模式更是主动放弃了询问。
因此审批解决的是「模型手滑」与「常见危险命令」，不能用来防御恶意模型或被提示词注入控制的模型。

## 3. 信任边界

yy 把「用户级配置」与「项目文件夹」分开：

- **用户级（始终加载）**：`%APPDATA%\yy\AGENTS.md`、`%APPDATA%\yy\skills\`、`%APPDATA%\yy\commands\`、
  用户 `config.json` 里的 MCP servers、hooks、审批/沙箱设置。这些只有你本人能改。
- **项目级（仅信任目录加载）**：项目的 `AGENTS.md`（`CLAUDE.md` 兜底）、`.agents/skills/`、`.yy/skills/`、
  `.yy/commands/`。

首次在某个项目文件夹发消息时，yy 弹出「Trust this folder?」询问，答案写入 `config.json` 的
`projects[].trusted`，之后不再重复询问。选择 **Don't trust** 后：

- 不读取该目录的 `AGENTS.md` / `CLAUDE.md`；
- 不发现该目录的项目 skills 与自定义命令（`/NAME` 不展开，未识别命令只在本地提示）；
- 工具仍然可以在该文件夹里工作（文件沙箱仍生效），但模型看不到项目指令与项目技能。

仓库里的文件**不能**新增 MCP server、不能修改 hooks、不能改审批或沙箱设置：`mcp_servers`、`hooks`、
审批模式、沙箱、扩展开关只从用户 `config.json` 读取；`yy mcp add` 也只写用户配置。

headless 模式（`yy -p ...`）没有信任弹窗：未信任的项目目录按未信任处理，跳过项目指令与项目技能。

## 4. 密钥、文件权限与明文数据

| 数据 | 位置 | 权限 |
|---|---|---|
| 用户配置（含 API key、审批/沙箱、MCP servers、hooks、信任目录） | `%APPDATA%\yy\config.json` | 目录 0700，文件 0600 |
| 会话 transcript / meta / journal | `%APPDATA%\yy\sessions\<id>\` | 目录 0700，文件 0600 |
| 文件工具修改前的留底 | `%APPDATA%\yy\file-history\` | 目录 0700，备份 0600 |
| `/export` 导出的 Markdown | `%APPDATA%\yy\exports\<sid>.md` | 目录 0700，文件 0600 |
| 模型价格/窗口覆盖表 | `%APPDATA%\yy\models.json` | 只读，用户自建 |

- **API key**：与配置一起以明文保存在 `config.json`（0600）。设计稿预留了独立的 `auth.json` 用来把
  key 从配置中拆出；当前版本尚未拆分，key 仍随 `config.json` 写入。若后续拆分，`auth.json` 同样必须
  以 0600 写入，且不能进版本库。界面与 `/doctor` 只显示「是否已设置」，不打印 key。
- **明文 transcript**：`sessions/<id>/transcript.json`、`meta.json`、`journal.jsonl` 以明文 JSON/JSONL
  保存完整对话与工具结果（含文件内容、shell 输出、网页抓取文本）。它们不加密，靠目录/文件权限保护；
  在共享电脑或同步盘上使用时请自行评估，或用 `/export` 后自行清理。
- 权限位在 Windows 上依赖 ACL/继承，`0600` 在类 Unix 系统上由 `os.WriteFile`/临时文件创建模式生效。
  Windows 上请确认 `%APPDATA%\yy` 只对你的账户可读。

## 5. 各类执行面

| 能力 | 运行方式 | 审批/限制 |
|---|---|---|
| `read_file` / `write_file` / `edit_file` | 进程内读写工作区文件 | 受沙箱（`workspace_write`/`off`/`danger_full_access`）限制；写/改需审批（`auto` 下写/改视为危险） |
| `bash` | 本机 shell，当前用户权限 | 危险命令按模式审批；红线硬拒；**无 OS 沙箱** |
| `fetch_url` | 进程内 HTTP 抓取网页/文本 | 联网工具；`network`/`always` 下询问 |
| MCP tools | `yy mcp` 配置的 stdio 子进程或 HTTP 服务 | 原生挂载时一律按外部工具审批（`unsafe` 外）；stdio server 以当前用户权限运行 |
| Skills 脚本 | 复制到临时目录后用 python/node/bash/pwsh 执行 | 仅在开启 skills provider 时可用；`run_skill_script` 需审批（`unsafe` 外） |
| Hooks | 用户配置里的 shell 命令，在本机执行 | 只来自用户配置；`pre_bash` 失败会拒绝命令，其它 hook 失败只忽略 |
| 右侧面板浏览器 | 系统 WebView2 | 显示网页；网页内容同样可能含提示词注入 |

MCP server、技能脚本与 hooks 都是**你主动配置的可执行内容**，它们拥有和当前用户相同的权限；
只添加你信任的来源。从网页、项目文件、AGENTS.md 或工具输出里读到的文字都可能包含诱导模型的指令，
审批弹窗是最后一道人工确认。

## 6. 检查与回归

安全相关行为由测试锁定：

```bash
go test ./internal/policy        # 红线表 ≥50 条，全部有 code/reason/alternative
go test ./internal/approval      # 四模式矩阵、拒绝理由、红线在四模式全部拒绝且工具零执行、审批桥
go test ./internal/sandbox       # 路径穿越/越界/模式解析
go test ./internal/prompt        # 提示词预算、unsafe 四行 ≤78 列、信任边界
go test ./...                    # 含主包端到端流程（假 SSE 服务）
```

验收口径见 `docs/port-design.md` 的 Phase 8 与总 DoD。
