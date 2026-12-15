# yy

<img src="resources/icon.png" width="88" alt="yy">

一个用 Go 写的桌面 Agent：窗口由 [mygo](https://github.com/egoist/mygo) 自己绘制（原生 UI，不是 WebView），
对话与工具调用由 [Microsoft Agent Framework for Go](https://github.com/microsoft/agent-framework-go) 驱动，
模型走任意 OpenAI 兼容接口。

界面按给定设计稿还原：深色单窗口、居中的对话流、底部圆角输入区；左边是可折叠、可拖宽窄的会话栏，
右边是可折叠的工具面板（网页 / 文件 / Markdown 编辑器），中间那条分隔线可以拖动改变宽度。
侧栏底部单独一块固定区域放 yy 主题按钮和设置齿轮，不会被会话列表顶走。
对话消息与输入框同宽（对齐 WorkBuddy）：常规 848px，窗口宽 ≥1681px 时 1008px，随窗口缩放切换；窗口窄时自动收缩。

![深色，一次完成的运行](screenshots/yy-dark-answer.png)

## 运行

需要 Go 1.27+（mygo 要求 `go 1.27.3`）。仓库里 `go.mod` 用 `replace` 指向本机的两个框架源码：

```go
replace github.com/egoist/mygo => D:/mygo
replace github.com/microsoft/agent-framework-go => D:/agent-framework-go
```

```bash
cd D:\yy\yy
go run .                 # 直接运行（会有控制台，方便看日志）
build.cmd                # 正式构建：无控制台、可拖动的 yy.exe
```

`build.cmd` 里的构建命令就是加上 `-H=windowsgui`：

```bash
go build -trimpath -ldflags "-s -w -H=windowsgui" -o yy.exe .
```

`-H=windowsgui` 决定这个 exe 是 GUI 子系统，双击不会弹出 cmd 窗口；
少了它，Go 默认按控制台程序链接，就会带一个黑框。

窗口用 `TitleBarHidden`（系统按钮仍在右上角），顶栏那一条标记了 `ui.Element.DragWindow()`：
按住空白处可以拖动窗口，双击按系统标题栏的习惯最大化/还原。

## 图标与窗口按钮

图标是靛蓝渐变圆角方块上的白色 `yy`（`#6F68FF → #4633D9`，135°）：块面在浅色任务栏和深色任务栏上都能立住，
白字保证 16/32px 下仍能读出两个字母。圆角是画完之后按 alpha 抠出来的（所以四角是真的透明，不是白块），
字母位置每次渲染先量一遍笔画范围再平移，保证在方块正中。

| 文件 | 用途 |
|---|---|
| `resources/icon.png` | 1024×1024 原图，`mygo build` 认的图标位置，也用于文档 |
| `resources/tray.png` | 32×32 托盘图标，`//go:embed` 进程序 |
| `app.ico` | 16/32/48/64/128/256 六档：小的用位图+掩码（老式外壳也认透明），大的用 PNG |
| `rsrc_windows_amd64.syso` | 由 `app.ico` 生成的 Windows 资源，`go build` 会自动链接进 exe |

重新生成（改了配色或字形后）：

```bash
YY_ICON=1 go test -run TestIcon .                      # 画出 resources/icon.png 与 app.ico
rsrc -ico app.ico -o rsrc_windows_amd64.syso -arch amd64   # 装一次：go install github.com/akavel/rsrc@latest
build.cmd
```

窗口右上角的最小化/最大化/关闭是系统画的，深色背景上系统默认会画深色字形（看不见）。
`buttons.go` 用 `Window.SetWindowButtonsTheme` 跟着主题走：深色主题给 `mygo.ThemeDark`（浅色字形），
浅色主题给 `mygo.ThemeLight`（深色字形）；它挂在一个读 `Context.Theme()` 的 `ui.Effect` 上，
所以在设置里切换主题、或系统外观变了，按钮颜色都会跟着换。

## 项目

左侧栏上半部分是项目列表：一个项目就是一个文件夹，用来把会话按目录归类。

- 侧栏从上到下是三个分组：`RECENT`（最近 5 条会话，跨所有项目）、`PROJECTS`、`CHATS`（不属于任何项目的会话）。三个分组各占同样高的空间、各有自己的滚动条；点各自的标题行（左边的箭头会跟着变向）就能折叠/展开整个分组。项目行只显示名字，完整路径在悬浮提示里。
- `RECENT` 里点一条会话会跳到它本来的位置：属于项目的就进入并展开那个项目，属于 `CHATS` 的就在 `CHATS` 组里打开，并滚动到可见。
- `PROJECTS` 右边的 `+` 选一个文件夹，就是一个新项目（名字取文件夹名，可改）。点项目行进入项目并展开/折叠它下面的会话；每个项目各自记着展开状态。
- 每个项目的会话直接列在它那一行的下方（缩进显示）；`CHATS` 分区只放不属于任何项目的会话。项目里新开的会话出现在自己的项目下面，不会跑到 `CHATS` 里。
- 点一行进入项目：右侧面板切到文件页、目录就是这个文件夹，新开的会话也归到它下面。
- 新建项目是空的：进入它不会自动造一个会话。点 `New chat` 时才把当前这个空白会话移到该项目下复用，不会留下并排的两个 `New chat`。
- 每行右边的 `⋯`：`New chat`（在这个项目里开一个）、`Show the folder`（把资源管理器叫到它的目录）、`Rename…`、`Remove`（只是不再是项目，会话和文件夹都留着）。
- 离开项目：`CHATS` 右边的 `All chats`（之后的会话不属于任何项目）。会话行之间留了固定的垂直间距。
- 每条会话只占一行：标题在左，时间在右（不再另起一行写 `just now`）；鼠标停在行上，时间的位置变成 `⋯`，点开是 `Rename…`、`Pin to top`、`Delete`。置顶的会话排在这一组的最前面。
- 侧栏与聊天区之间的分隔线可以拖动调宽（默认 252，最小 200，最大 420），双击回到 252；用 `ui.Split` 实现，收起时侧栏连分隔线一起消失。
- 点一个属于某项目的旧会话，窗口就回到那个项目：列表跟着过滤，资源管理器同步到它的文件夹。
- 项目记在 `%APPDATA%\yy\config.json` 的 `projects` 里（名字 + 路径）；会话仍然只在内存，关窗口就没了。

两处踩过的坑，记下来免得再犯：

- `⋯` 用 `PopoverMenuButton`（左键展开）。mygo 的 `PopoverMenu` 是**右键**菜单（给行加 `.PopoverMenu` 后左键只聚焦，什么都不弹）；输入框里的模型、审批两个选择器原来也挂错了，这次一起改过来。
- 24px 的小按钮上不要加 `Tooltip`：提示浮层会盖住按钮本身，点击落在浮层上，看着就是「点了没反应」。

## 右侧面板

窗口右边是一条可展开的面板，三个工具共用它：

| 标签 | 内容 |
|---|---|
| Web page | 地址栏 + 后退/前进/刷新，页面本身就是系统 WebView2 渲染的网页。没输地址时是起始页（几个现成站点）。键入网址回车即打开，键入几个词则用 DuckDuckGo 搜索。web view 第一次打开时才创建，之后一直留着，来回切标签不用重载 |
| Files | 文件浏览器：从主目录开始，`↑` 上一级、右侧按钮换个文件夹；文件夹点进去，文本文件点开就送进 Markdown 编辑器 |
| Markdown | 编辑器 / 预览两态，`Open a file` 选文件、`Save` 存回原路径（新文件弹保存框）；未保存时文件名旁有一个小圆点 |

![右侧面板：文件浏览器](screenshots/yy-dark-panel.png)

- 开合：按钮在**最小化键左边**（顶栏右端，按系统窗口按钮的位置留了 150 DIP），面板开着时按钮就在面板自己的标题栏里，
  位置不动；快捷键 `Ctrl/Cmd+J`。
- 宽度：拖中间那条分隔线（默认 400，最小 280，最大 720）；双击分隔线回到 400。聊天区保底 500 DIPs——低于这个宽度，输入框右侧的模型、Voice、发送就放不下了，所以拖到头也是先压窄面板；窗口最小 1040（侧栏 252 + 聊天 500 + 面板 280 + 分隔线 1）。
- 实现用的是 mygo 的 `ui.Split(..., room, panel).Second().Collapsed(...)`：`Second` 表示信号量的是右栏宽度，
  `Collapsed` 收起时整条栏和分隔线一起消失，宽度留给下次。

关于「打开网页要不要 webview」：需要，但**不用自己带引擎**。mygo 的 `Window.NewWebView` 把系统 WebView2
（Windows 上由 Edge 运行时提供）作为子视图挂进原生 UI 窗口，`ui.WebView(v)` 决定它放在界面的哪块区域；
所以页面是真正的浏览器渲染，而不是把 HTML 简化后自己画。代价是这条路径依赖机器上有 WebView2 运行时
（Win10/11 默认随 Edge 安装）；创建失败会在起始页显示原因，面板其余部分照常可用。

一个坑：`ui.Dynamic` 里放 `ui.WebView` 会撑不开（Dynamic 的节点按内容量高，web view 拿到 0 高度，画不出来）。
这里改用 `ui.Show(cond, page, startPage)`：条件翻转时 mygo 会重建这一支，web view 一建好就顶替起始页，
并且按 `Width(Fill)` / `Height(Fill)` 铺满工具栏以下。

## 首次使用

先点侧栏底部的齿轮打开设置，填入下面三项，才能向模型提问；没有 API Key 时，发送会在会话里给出提示，不会模拟回复：

| 字段 | 说明 |
|---|---|
| Base URL | OpenAI 兼容接口，例如 `https://api.openai.com/v1`、`https://api.deepseek.com/v1`、本地 vLLM/Ollama 的 `/v1` |
| API key | 对应服务的密钥 |
| Model | 模型名，例如 `gpt-4.1-mini`、`deepseek-chat` |

主题不在这里：侧栏左下角的 yy 图标点一下就在深色/浅色之间切换。

首次运行的环境变量也可以给初值：`OPENAI_BASE_URL`、`OPENAI_API_KEY`、`OPENAI_MODEL`。

设置保存在 `%APPDATA%\yy\config.json`（权限 0600，Key 以明文存放，仅本机使用）。

## 交互

- `Enter` 发送，`Shift+Enter` 换行；运行中可以点发送键变成的方钮停止。
- 左侧栏列出所有会话，可折叠（`Ctrl/Cmd+B`，或侧栏/顶栏左上角同一个按钮；展开与收起时按钮都停在左边）；`New chat` 开一个新会话，
  旧会话连同它的上下文留在列表里，点回去继续。每个会话在 agent 里有自己的 session。
- 右边缘是会话导航条：每个提问一条短横线，鼠标停上去弹出问题面板，点一条跳到那条提问。
- 右侧面板：按钮在最小化键左边（或 `Ctrl/Cmd+J`）；Web page / Files / Markdown 三个标签，拖分隔线改宽度。
- 自己的消息靠右，右下角是直角；消息下方一行是发送时间，时间后面（鼠标停上时）跟着复制与编辑两个小按钮。点编辑就在消息原地改：Enter 或 `Send` 把这条消息重发（它之后的旧回复会被丢掉，重新向模型提问），`Esc` 或 `Cancel` 放弃，不占用底部输入框。回复内容与输入框左右对齐。
- 关闭窗口不会退出：yy 留在通知区（托盘），左键图标可以 `Open yy` / `New chat` / `Quit yy`，点 `Open yy` 把窗口叫回来。
- 只能有一个 yy 在跑：再双击一次 exe 只是把已经在跑的那个窗口叫到前面，不会多开一个进程、也不会在托盘区再挂一个图标。
- `Quit yy` 是真的退出：窗口照常关闭（不再被拦截成「隐藏」），托盘图标一并撤掉；从系统那里退出（注销、任务管理器结束）也走同一条清理路径。
- yy 不会置顶：窗口和其他应用一样分层，被点到后面就让开。
- 输入框里：`Attach` 附文本文件、`Web` 允许联网；`Auto` 是审批规则（自动 / 联网需确认 / 每次确认；
  需要确认时弹出对话框，允许才执行工具，拒绝会把「用户拒绝」作为工具结果回给模型）；
  `gpt-4.1-mini` 是模型选择（换模型会重置当前会话的上下文）。
- `Web`：开启后允许模型用 `fetch_url` 读网页；`Attach` 选一个文本文件，把内容作为代码块附进输入框。
- 回答是流式 Markdown（标题、表格、代码块、引用、任务列表）；本次运行用了几步、每步多久都留在回答上方。
- 侧栏底部：左边是 yy 图标（点一下切换深色/浅色主题），右边是齿轮（打开设置，里面配 Base URL、Key、模型与主题）。
- 对话自动跟到底部，但不会抢走滚轮：app 自己维护一个 `pinned` 标记——
  行里的 `OnScroll` 先于列表收到滚轮，往上滚就把 `pinned` 清掉，正在变长的回答不再把人拽回底部；
  滚回末尾（`AtEnd`）再恢复跟随；发送时无论在哪都跳到底部。
  没用 `FollowEnd`/`FollowAnimation`：前者会在增长时重新钉住，后者会让滚轮失效。
  代码块用 `WrapCode`（自动换行）而不是横向滚动——横向滚动容器会吃掉竖向滚轮，鼠标停在代码上就滚不动了。

## 结构

```
yy/
  main.go        mygo 应用与窗口（单实例、无边框标题栏、1200×760、深色背景、最小 1040 宽）
  view.go        整个窗口的 UI：顶栏 / 对话 / 输入区 / 设置与审批对话框
  projects.go    项目：新建 / 进入 / 改名 / 移除，把文件夹交给资源管理器
  conversations.go  会话模型：新建、切换、会话标题与时间
  sidebar.go     左侧会话栏（项目与会话）、右边缘问题导航条、模型与审批下拉框、审批对话框
  panel.go       右侧面板：三个标签、开合按钮、宽度与折叠
  browser.go     面板里的浏览器：地址栏、前后退、懒创建 web view、地址规范化
  explorer.go    文件浏览器：列目录、进目录、把文本文件交给编辑器
  doceditor.go   Markdown 编辑器：编辑 / 预览 / 打开 / 保存
  chat.go        会话状态（turn、step、信号）、发送、计时、自动滚动
  agent.go       Agent Framework 接线：agent、session、流式更新、工具调用 → 步骤
  tools.go       两个工具：calculate（四则运算求值器）、fetch_url（抓网页转文本）
  theme.go       深/浅两套主题与调色板
  config.go      config.json 读写
  icons.go       SVG 图标
  snapshot_test.go / view_test.go / settings_test.go / projects_test.go   离线快照与交互测试
  screenshots/   深色、浅色、进行中的界面图
```

几个实现要点：

- **原生 UI 的更新方式**：view 只构建一次，状态放在 `ui.Signal` 里，属性绑定信号；
  流式文本写进 `turn.text` 信号，`markdown.Stream` 负责增量渲染，步骤写进 `turn.steps` 用 `ui.For` 渲染。
- **线程**：Agent 在 goroutine 里跑，所有 UI 变更都经 `Context.Post` 回主线程；取消用 `context`。
- **步骤即工具调用**：`FunctionCallContent` 到达时加一行步骤并开始计时，
  `FunctionResultContent` 到达时结束该行；秒数由 250ms 的 ticker 驱动，仅在运行期间跳。
- **主题**：`ui.Context.SetThemes(light, dark)` + `SetTheme(nil/light/dark)`；
  颜色统一用 `style.LightDark(浅, 深)` 表达，一次书写两套主题。

## 测试与截图

```bash
go test ./...            # 含：发送→本地假服务流式→完成、停止、就地编辑重发、设置面板、主题保存、右侧面板开合/拖宽/文件/编辑保存
YY_SNAPSHOT=1 go test -run TestSnapshots .   # 重新生成 screenshots/yy-*.png（离屏 CPU 渲染）
```

界面图由 `ui.Render` / `ui.Tester.Image` 离屏渲染，不依赖窗口，方便比对改动。
web view 是系统子视图，离屏渲染里没有它（那几张图里右栏是起始页或文件列表）；
页面的真实渲染要在窗口里看：`build.cmd` 后打开面板，在地址栏敲一个地址回车。

## 这一版的边界

- 会话只存在内存里，关闭窗口即丢失；项目（名字 + 文件夹）存在 config.json 里，重启还在。没有历史列表与多窗口。
- 只接了 OpenAI 兼容的 Chat Completions；Azure/Foundry、Anthropic 需要另接 provider。
- 光晕、毛玻璃、窗口圆角按约定留到后续版本；`Voice` 按钮置灰未实现。
- 工具只有 `calculate` 与 `fetch_url`，没有本地文件检索、代码执行等能力。
- 窗口最小 1040 宽：再窄，输入框右侧的模型 / Voice / 发送就排不下了。窗口大小与面板宽度都只在本次运行里有效，重启回到 1200×760、面板 400。
- 托盘里如果已经堆着几个 yy 图标，那是旧版每次启动留下的空壳（进程早退出了，图标还在）。鼠标划过去、或重启「资源管理器」就会消失；这一版起单实例 + 退出时撤销图标，不再新增。
- 面板：文件浏览器是只读浏览（点开就是编辑，不提供新建/删除/重命名）；编辑器一次一个文件，不提示未保存就切换；
  页面下载、多标签页都还没做。