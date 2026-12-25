# Wails 调研报告：Go + WebView 桌面框架 v3 的能力面、FluidUI 与 Agent 化接口

- 日期：2026-12-24
- 调研对象：`D:\github\wails`（origin `https://github.com/wailsapp/wails`，本地 HEAD `00d01f592`，`git describe` `v2.17.4-355-g00d01f592`；最新标签 `v3.2.0`（2026-12-23）、`v2.17.4`）
- yy 基线：`HEAD da0178f`（`docs/generated/facts.md`：生产 453 文件/87,922 行、测试 319 文件/70,694 行、50 工具、1,452 Test；Go 1.27.5；`github.com/egoist/mygo v1.0.0-beta.13` 伪版本）
- 证据等级：**实测**（本机命令输出）、**代码审读**（file:line）、**文档**（README/release notes/docs 声明）、**推算**（估算）

## §0 结论（先看表）

| # | 问题 | 结论 | 证据等级 |
|---|---|---|---|
| 1 | Wails 是什么 | MIT 的 Go 桌面应用框架：**Go 后端 + 系统原生 WebView 前端**（Windows WebView2 / macOS WebKit / Linux WebKitGTK），v2/v3 双线维护；v3 是重写版（应用/窗口/服务/事件显式对象、多窗口、托盘、绑定生成、打包签名、Updater、服务端构建） | 文档 + 代码审读 |
| 2 | 社区与版本 | **37,417★ / 1,979 fork / 445 open issues**，2018-12-15 创建，MIT，仓库 771,793 KB；`v3.2.0` 2026-12-23 刚发布（v3.0.0 起为 stable），`v2.17.4` 仍在维护 | 实测（GitHub API） |
| 3 | 体量（真实数字） | v2：441 个 .go（382 生产 50,236 行 + 59 测试 5,743 行）。v3：**5,894 个 .go**（3,620 生产 / 748,888 行 + 2,274 测试 / 411,512 行）；其中 **FluidUI 占大头**：`pkg/fluidui` 442 文件/127,907 行 + `internal/fluidui` 1,435 文件/346,320 行；`pkg/application` 331 文件/71,476 行；`internal/webview2` 465 文件/42,470 行；`internal/commands` 126 文件/24,345 行；`examples` 147 文件/11,497 行 | 实测（PowerShell 统计） |
| 4 | v3.2 最大新闻 | **FluidUI**：GPU 绘制的 **Go UI 工具包**（无 HTML/JS/WebView，100+ 组件，115 篇 reference 文档；含 `approval-request` `plan-card` `reasoning` `tool-call` `prompt-input` `message-scroller` `diff-view` `markdown-view` `terminal` 等 Agent 风格组件）；配套 **Constructor** 可视化 IDE 与 `fluid-*` 模板。但官方文档仍在 `experimental/fluidui/`，自述「file formats may change」、Android 未实跑、iPhone 未验证启动 | 文档 + 实测（文件数） |
| 5 | Agent 化接口（对 yy 最有借鉴） | v3 内置**两个 MCP server**：① `wails3 mcp --stdio --root <abs>` 项目生命周期（inspect/doctor/task list/build/dev start/generate bindings/task run + job status/stop，限根目录、变更需会话 token）；② 应用内 `WAILS_MCP=1`/`-tags mcp`，监听 `127.0.0.1:9099/mcp`，可列窗/控窗、查 DOM/结构快照、eval JS、模拟输入（带屏幕动效光标）、调用 Go 绑定方法、收发事件；不加 tag 则编译期完全移除。另有 `wails3 shot` 无屏渲染 PNG | 文档 + 代码审读 |
| 6 | 本机实测 | Go 自动切到 toolchain `go1.26.10`（v3 go.mod `go 1.26.0`）；`go build ./cmd/wails3` 通过，产出 72,413,184 B exe；`--help` 列出约 25 个命令（init/dev/build/run/mcp/package/doctor/doctor-ng/generate/task/update/service/setup/signing/entitlements/sign/updater/ios/android/tool/constructor…）；`init -l` 列出 9 个模板（vanilla/react/vue/svelte × TS/JS + ios）；68 个 examples、21 个 CI workflow | 实测 |
| 7 | yy 要不要上 Wails | **不建议把 yy 迁到 Wails/FluidUI**：yy 已用 MyGo（Go 原生 UI 框架，240 个 .go import；MyGo 自述含 UI + WebView/Vite 选项），迁移等于重写桌面层；FluidUI 仍实验、体量 ~47 万行、限制不少。**值得借的是四块**：FluidUI 的 Agent 组件清单（UI 设计对标）、应用内 MCP 控制面设计（可作为 yy 对外暴露自身窗口/状态的参考）、`wails3 shot`/`doctor`/setup 等 CLI 体验、文件关联/自定义协议 + 每窗权限表 + 多平台安装包与签名清单 | 代码审读 + 推算 |
| 8 | 风险 | FluidUI/Constructor/Wake 均标实验；445 open issues；release notes 自述 GHSA-2p5f-2gx8-mh8m 仅部分修复（Linux 同源子 frame）；v3 要求 Go 1.26+（本机由 toolchain 自动下载 1.26.10，离线环境需预置）；仓库 ~753 MB（含 website/docs/history/assets） | 实测 + 文档 |

## §1 仓库与版本

| 项 | 值 | 证据等级 |
|---|---|---|
| GitHub | `wailsapp/wails`：37,417★、1,979 fork、445 open issues、MIT、Go、创建 2018-12-15、最近 push 2026-12-24、size 771,793 KB、homepage `wails.io` | 实测 |
| 双版本线 | v2 = 稳定线（`v2.17.4`，文档 v2.wails.io）；v3 = 当前主线（`v3.2.0` 2026-12-23，文档 v3.wails.io / wails.io）；README 明说两个 CLI（`wails` / `wails3`）互不替代 | 文档 |
| 目录 | `v2/`、`v3/`（`cmd/`、`pkg/`、`internal/`、`examples/`、`test/`、`tests/`、`wep/`）、`docs/`（M-Press 源：concepts/guides/features/experimental/tutorials/reference 等 14 个栏目 + 多语言）、`website/`（v2 Docusaurus）、`assets/`、`history/`、`scripts/`、`tools/` | 实测 |
| Go 要求 | `v3/go.mod`：`go 1.26.0`、`toolchain go1.26.10`；release notes 建议 Go 1.26.10 / 1.27.3+（含 crypto/x509 修复） | 代码审读 + 文档 |
| CI | `.github/workflows` 21 个文件：build-and-test v2/v3、cross-compile-v3、linux-purego-v3、gtk3-menu-test、webview2-bindings、msix-smoke、nightly-release、docs-mpress、semgrep 等 | 实测 |
| 示例/模板 | `v3/examples` 68 目录；`wails3 init -l` 9 模板（含 ios）；FluidUI 另有 `fluid-sidebar/tray/navbar/list-detail/wizard/...` 模板（release blog） | 实测 + 文档 |
| 许可 | MIT（根 `LICENSE`） | 代码审读 |

## §2 v3 能力面

### 2.1 应用模型 / 绑定 / 原生 UI（release notes 与 docs）

| 类别 | 能力 | 证据等级 |
|---|---|---|
| 应用模型 | 多窗口（运行时创建/显示/隐藏/关闭，独立 options/events/lifecycle）；**Services**（注册 Go 服务，导出方法自动可被前端调用，含 startup/shutdown 钩子与 HTTP 路由）；**Manager API**（`app.Window/Menu/Dialog/Event/Clipboard/Screen` 等）；应用/窗口/自定义/系统事件 + 类型化 payload（Go↔JS） | 文档（`v3/release_notes.md`） |
| 绑定 | `wails3 generate bindings` 用 Go 静态分析生成 TS/JS 定义（保留注释与真实参数名），struct→TS 类/接口、enum→TS enum；Streams（Go↔前端流式）与 raw messages/自定义 transport | 文档 |
| 原生 UI | 系统托盘（亮/暗图标、macOS template、托盘挂窗）、应用/右键/托盘菜单、原生对话框、无边框/自定义标题栏、Liquid Glass(macOS 26)、原生通知（带动作）、窗口/应用快捷键与全局快捷键、剪贴板、文件/HTML 拖放、屏幕/环境信息、dock badge、开机启动、打开 URL/文件、macOS notch、**每窗权限表（相机/麦克风/定位/通知）** | 文档 |
| 平台 | Windows(amd64/arm64)、macOS(Intel/Apple Silicon)、Linux(amd64/arm64；默认 GTK4+WebKitGTK 6.0，`-tags gtk3` 保留到 v3.1)；iOS/Android 实验；**Server builds**（同一应用作为 HTTP 服务跑，无原生窗）；Linux `purego` 实验（`CGO_ENABLED=0`，GTK4/gtk3 两套） | 文档 + `TESTING.md` |
| 构建/发布 | Taskfile 可见构建、跨平台编译指南、各平台签名、Windows NSIS+MSIX、macOS DMG/app bundle、Linux AppImage/deb/rpm/Arch、**内置 Updater**（可插拔 provider 含 GitHub Releases、加密校验、原子替换+回滚、默认可换皮肤 UI）、单实例、文件关联、自定义 URL 协议、混淆构建 | 文档 |
| 开发体验 | `wails3 setup` 引导向导、`wails3 dev` 热重载+退出清理、模板（vanilla/react/vue/svelte × TS/JS + 自定义）、e2e 测试指南、**MCP service**、多语言文档（9 语） | 文档 |
| 实验区 | **FluidUI**（GPU Go UI，100+ 组件；见 §2.2）、**Constructor**（FluidUI 可视化 IDE，画 UI 生成/编辑 Go）、**Wake**（`wails.yaml` 声明式构建+缓存+报告，`internal/wake` 54 文件/12,987 行）、Pure Go（Linux 无 cgo，`purego` tag） | 文档 + 实测（文件数） |

### 2.2 FluidUI（v3.2.0 新特性，实验）

- 定位：Go 描述窗口（`fluidui.FlexColumn(...)` 树 + `Property` 绑定），**GPU 每像素自绘**，无 HTML/JS/WebView；「A FluidUI window is a Wails window」，菜单/托盘/对话框/事件/服务照常（release blog）。
- 组件面：`pkg/fluidui` 目录含 `accessibility*.go`、`animations/`(26)、`flow/`(10)、`maps/`(16)、`media/`(16)、`skins/`(4)、`syntax/`(2)、`view/`(56)、`window/`(36) + 顶层 100+ 组件文件（`terminal.go` 169 KB、`markdown.go` 43 KB、`rich_text_editor.go`、`data_grid`…）；文档 reference 115 篇，含 **`approval-request`、`plan-card`、`reasoning`、`tool-call`、`prompt-input`、`message-scroller`、`message`、`conversation`、`composer`、`diff-view`、`markdown-view`、`terminal`、`pdf-viewer`、`dock-workspace`、`data-grid`、`virtual-list`、`force-graph`、`map`** —— 明显按「AI Agent 桌面应用」场景铺的一套组件。
- 渲染实现：`internal/fluidui` 1,435 文件/346,320 行（`gpu`、`gpudraw`、`nanoui`、`borealis` 皮肤、`constructor`、`gallery`、`accessibility`、`automation`、`bench`…）；Kage 着色器；跨 macOS/Windows/Linux + 手机（实验）。
- 已知限制（官方 `what-to-expect.md`）：文件格式可能变；`List/TableOf` 行高统一；自定义绘制 `Widget/Renderer` 不稳定；新状态要改 Go 重编译；Linux 无桌面会话 GTK 门户等 ~25 s；GNOME 托盘需扩展；Wayland 全局快捷键可能被拒；NVIDIA 下 GTK Vulkan 降帧；**Android 未有设备实跑、iPhone 仅试过输入安装、未见启动**；`dropzone`/`database-form` 不能在 view 运行。
- 面向 Agent：`wails3 shot` 无屏把窗口画成 PNG；`experimental/constructor/agents.md`、`experimental/fluidui/agents.md`、`agent-tutorial.md` 专给编码 Agent 写。

### 2.3 两套 MCP（与 yy 最相关）

| server | 启动方式 | 工具/能力 | 安全边界 | 证据等级 |
|---|---|---|---|---|
| 项目生命周期 | `wails3 mcp --stdio --root /abs/path`（或 HTTP + bearer token） | `wails_project_inspect / doctor / task_list / build / dev_start / generate_bindings / task_run`，`wails_job_status`（job id 轮询完成/输出/退出码），`wails_job_stop` | 限 root 内；变更/进程控制需 MCP 初始化下发的 session token；**不暴露任意 shell** | 文档（AGENTS.md、guides/cli.md#mcp）+ `v3/internal/commands/mcp.go` 存在 |
| 运行中应用 | `WAILS_MCP=1 wails3 dev/build` 或 `-tags mcp`；`http://127.0.0.1:9099/mcp`（streamable HTTP） | 列窗/控窗（大小/位置/焦点/全屏/devtools/重载）、DOM 查询/HTML/**结构快照（非像素）**、eval JS、模拟鼠标移动/点击/拖拽/滚动（带**屏幕动效光标**）、逐字符键入/按键（兼容 React 受控输入）、**调用绑定的 Go 方法**、emit/await 事件 | 编译期 `mcp` build tag 才编入，发布构建不带 tag 则「无端口无攻击面」；文档提醒 shipped builds 保持不带 `mcp` | 文档（guides/mcp-service.md） |

## §3 本机实测（2026-12-24，Windows 10，Go 1.27.5）

| 测试 | 命令 | 结果 | 证据等级 |
|---|---|---|---|
| Go toolchain | `cd v3; go version` | 自动切到 `go1.26.10 windows/amd64`（由 go.mod `toolchain` 触发下载） | 实测 |
| 构建 CLI | `go build -o %TEMP%\wails3.exe ./cmd/wails3` | 成功；产物 **72,413,184 B**；`version` 打印 `v3.0.0-dev`（源码构建未注入 ldflags） | 实测 |
| 命令面 | `wails3 --help` | docs/init/constructor/run/build/dev/mcp/package/doctor/doctor-ng/releasenotes/task/generate/update/service/tool/setup/signing/entitlements/sign/updater/ios/android/version/sponsor | 实测 |
| 模板 | `wails3 init -l` | 9 个：ios、react、react-js、svelte、svelte-js、vanilla、vanilla-js、vue、vue-js | 实测 |
| doctor | `wails3 doctor` | 启动大量 ANSI 重绘扫描输出，本终端不适配，**未等完**（不据此下结论） | 未完成 |
| 源码统计 | PowerShell 遍历 `.go`（排除 testdata/vendor/node_modules） | §0 第 3 行全部数字；`v3/internal/fluidui`（1,435 文件/346,320 行）为最大单目录，`pkg/fluidui`（442/127,907）次之 | 实测 |
| 未做 | 未 `wails3 init` 新建工程、未构建/启动任何 Wails 窗口（WebView2 或 FluidUI）、未连两套 MCP、未测打包/签名/Updater/移动端/Server build、未测启动时间/内存（文档宣称 bundle ~15 MB / memory ~10 MB / 启动 <0.5 s 对 Electron，均未复核） | 未验证 |

## §4 yy 现状 × Wails 对照

| 维度 | Wails v3 | yy 现状（file:line / 文档） | 评价 |
|---|---|---|---|
| 层次 | 桌面应用框架（给开发者做 Go 桌面应用） | 面向最终用户的单用户桌面 Agent 产品（Go + MyGo） | 不同层：不是替代关系，Wails 可作参照/备选 UI 底座 |
| UI 技术 | 传统 Wails：系统 WebView（前端框架自由）；新 FluidUI：Go 写 UI + GPU 自绘（实验） | MyGo `v1.0.0-beta.13`：240 个 `.go` import；`docs/mygo-research.md` 述 MyGo 为「Go 原生 GPU 渲染 UI 框架」并含 TS/Vite WebView 选项；yy 右面板浏览器/预览用 WebView（`internal/app/browser.go`、`view.go`、`artifactpreview.go`） | yy 的 UI 路线与 MyGo 深度绑定，换 FluidUI 成本极高（全量重写桌面层，推算） |
| 规模 | v3 3,620 生产文件 / 748,888 行；非 FluidUI 约 250k 行；FluidUI 两处合计约 474k 行 | 生产 453 文件 / 87,922 行 + 测试 319 / 70,694（HEAD `da0178f` facts） | yy 体量小一个量级，维护面更可控 |
| Agent UI 组件 | FluidUI 内置 `approval-request` `plan-card` `tool-call` `reasoning` `diff-view` `prompt-input` `message-scroller` `terminal` 等 115 篇文档 | yy UI 自研审批弹窗、diff 面板、消息流等（`internal/app/approvaldialog_view.go`、diff 面板等） | **可借清单**：对照 FluidUI 组件语义补齐 yy 的「计划卡/推理块/工具调用卡/审批请求卡」形态与无障碍字段 |
| 对外 Agent 控制面 | 两套 MCP（项目生命周期 + 运行中应用控制/结构快照/动效光标/调用方法） | yy 有 MCP 客户端（`internal/mcp`、gateway `request_tools`、`mcp_add`）和手机遥控 relay，但没有「把 yy 自身暴露给外部 Agent」的 MCP server | 可借「编译期 tag 关闭、仅回环、token、root 限定、job_status 轮询」设计；是「让外部 agent 驱动 yy」的入口模板 |
| 应用生命周期 | 多窗口/Services/Manager API/事件/每窗权限表 | MyGo：托盘（`internal/app/tray.go:28`）、全局快捷键（`entry.go:151-152`）、通知（`internal/platform/notify.go:39`）、更新器（`internal/app/update.go:39-43`，`mygo.Updater`）、单实例锁（`internal/app/entry.go:105`）、NSIS 打包（`docs/release.md`） | yy 已覆盖大部分；缺口：**文件关联/自定义 URL 协议**（Go 源码 0 命中）、每窗权限表、macOS/Linux 安装包 |
| 构建/发布 | Taskfile 可见构建、Wake YAML 声明式缓存构建（实验）、`setup`/`doctor`、跨平台编译、MSIX/DMG/AppImage/deb/rpm、签名/公证 | `go tool mygo build` + NSIS + `update-windows-amd64.json` 更新清单（`docs/release.md`）；Windows-first（Win10），mobile Android 遥控端 | 若 yy 要做多平台或 CI 发布体验，可借 Wails 的构建/签名/打包矩阵与 setup/doctor 向导设计 |
| 测试 | 21 workflow；`v3/test`（Docker 交叉构建）、`tests/purego` 原生探针、e2e 测试指南 | yy 自有 10 作业 CI、D0–D13 文档门禁、golden、1,452 Test | yy 测试/门禁更贴合自身；Wails 的可借点为「probe 程序 + xvfb + 对话框/剪贴板/桥接实测」清单 |
| 安全文档 | 每窗权限、`wails:` 保留消息、跨源子 frame 防护、`mcp` tag 隔离、已知 GHSA 限制 | yy 有 `docs/security.md`、`internal/app/securitycommitments_test.go`、artifact 预览 `yyart://`+CSP | 可对照补「外来页面 iframe 跨源消息/子 frame 守卫」检查项 |

## §5 可借清单（推算，未实施）

| 级别 | 借什么 | 出处 | 怎么用到 yy | 估算 |
|---|---|---|---|---|
| **P0** | Agent UI 组件语义清单 | `docs/.../fluidui/reference/components/` 115 篇（重点 `approval-request`、`plan-card`、`reasoning`、`tool-call`、`diff-view`、`prompt-input`、`message-scroller`） | 只做对标清单，不改框架：逐条对照 yy 现有 UI 缺哪些状态/字段（如 plan 的步骤态、tool-call 的输入/输出折叠、reasoning 的折叠、审批的选择回写） | 0 行代码（先出对照表） |
| **P1** | 应用内 MCP 控制面设计 | `guides/mcp-service.md` + `internal/commands/mcp.go` | 设计 `yy mcp --serve`（仅回环 + token + spawn 独立 build tag），让外部 Agent/测试脚本列/控 yy 窗口、取结构快照、调用内部动作；默认不编入发布构建 | 300–600 行 Go（推算） |
| **P1** | 外部文件/协议入口 | `file-associations`、custom URL protocols、single instance | 给 yy 加 `.yyproj`/`yy://` 打开会话/项目（补齐 `entry.go` 单实例已有能力）；需先确认产品需求 | 150–300 行 |
| **P2** | CLI 体验 | `wails3 setup`、`doctor`（TUI 新版 `doctor-ng`）、`shot` 无屏 PNG | yy 若已有 `yy` 子命令体系，可补 `yy doctor`（环境自检表）与无头截图/渲染对比工具 | 100–200 行 |
| **P2** | 发布矩阵 | NSIS+MSIX、DMG、AppImage/deb/rpm、签名/公证、Updater 原子替换回滚 | yy 目前 NSIS + mygo.Updater；若做 macOS/Linux 发行可照抄清单 | 视平台计划 |
| **不借** | 迁移到 Wails/FluidUI、v2 旧线、Wake、Constructor | FluidUI 实验状态 + 约 47 万行体量 + yy 240 文件 MyGo 绑定 | 重写成本远超收益 | — |

## §6 风险与边界

| 风险 | 说明 | 证据等级 |
|---|---|---|
| FluidUI 尚非稳定契约 | 官方文档位于 `experimental/`，`what-to-expect` 自述文件格式可变、自定义绘制不稳定、手机未验证；GitHub milestone 仍滚动修 bug | 文档 + 实测 |
| Go 版本门槛 | v3 要求 Go ≥1.26；本机 `go` 自动下载 `go1.26.10`（离线/内网构建需预置 toolchain） | 实测 |
| 仓库巨大 | 771,793 KB（GitHub size）；`v3` 光 FluidUI 就 ~47 万行；clone、索引、CI 成本高 | 实测 |
| 开放 issue 多 | 445 open issues；435 个 fork 活跃；release notes 提及多个安全问题与 GHSA-2p5f-2gx8-mh8m 部分修复 | 实测 + 文档 |
| 平台依赖 | Windows 依赖 WebView2 runtime（Win10/11 通常预装但未在本机验证）；Linux 依赖 GTK4+WebKitGTK 6.0（或 `-tags gtk3`）；Linux purego 实验；iOS/Android 实验 | 文档 |
| 数字来自作者文档 | bundle ~15 MB、内存 ~10 MB、启动 <0.5 s（对比 Electron ~150 MB / 100 MB+ / 2–3 s）均为架构文档声明，本机未做对照测量 | 文档（未复核） |

## §7 未验证项

1. 未 `wails3 init`/构建/运行任何 Wails 应用（WebView 路径与 FluidUI 路径均未启动窗口）。
2. 未完成 `wails3 doctor`（TUI 扫描输出未在本终端读完）。
3. 未连接两套 MCP server，未核对其工具清单与安全边界实现（只读 AGENTS.md/docs 与 `mcp.go` 文件存在）。
4. 未验证打包/签名/Updater/单实例/权限表/文件关联/移动端/Server build/纯 go 无 cgo 构建。
5. 未做启动时间、内存、安装包体积的 A/B 对照（与 yy/MyGo 或 Electron 都未测）。
6. 未审计 Wails v3 全部 3,620 个生产 Go 文件（只读文档、release notes、关键目录规模、`go.mod`、部分 application 文件清单）。

## §8 下一步（回数字继续）

1. 产出「FluidUI 组件 × yy 现有 UI」对照表（重点审批、计划、推理、工具调用、diff、输入框的可访问性与状态设计），决定 yy UI 缺项优先级。
2. 设计并评审 `yy` 运行中控制面 MCP server（build tag 隔离 + 回环 + token + 窗口/结构快照/动作调用），先写规格不动代码。
3. 给 yy 补外部打开入口：文件关联（`.yyproj`/会话文件）+ `yy://` 协议 + 单实例转交参数。
4. 评估 `yy doctor` 环境自检与无头截图工具（用于 UI 回归/golden）。
5. 持续跟踪 FluidUI 从 experimental 转正、v3.3/v3.4 变化与 Constructor 的 Agent 工作流（`experimental/constructor/agents.md`）。
