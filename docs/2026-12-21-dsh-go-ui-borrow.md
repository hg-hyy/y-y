# dsh-Go UI 可借鉴清单：对照、收益评估与动效性能

日期：2026-12-21 ｜ yy `as_of 3c08ad6` ｜ 状态：reference（对标调研）
对象：`D:\github\dsh-Go`（Flutter 多端客户端，AGPL-3.0）vs yy 的 UI（桌面 `internal/app` + `internal/ui/kit`，手机 `mobile/`，均基于 `github.com/egoist/mygo`）
证据等级：dsh-Go 列＝**读其文档与源码**（未编译、未运行）；yy 列＝**代码**（file:line）；MyGo 列＝**依赖版本源码与自带文档**（`docs-zh/ui/motion.md`、`performance.md`、`rendering.md`、`markdown.md`）；收益与性能结论＝**推算**，未验证项单列 §8。

---

## 0. 结论

| 问题 | 结论 |
|---|---|
| 能不能抄代码 | **不能**。dsh-Go 是 AGPL-3.0，代码、Dart 组件、图标字体子集、主题素材一律不搬；只借设计思想、度量常量、交互规范与数据结构（自写实现） |
| yy 最大的差距 | 不是组件数量，是两层：**① 动效与细节规范**（`internal/app` 对 MyGo 动效 API 零调用，见 §2）；**② 运行过程呈现**（状态只有两行纯文字，步骤信息在但层级弱） |
| 底层能力够不够 | **够，而且超出预期**。MyGo 当前锁定版本已有 `ui.Transition`/`Animate`、`LivePose`/`LiveOpacity`、`ContentTransition`、`OnFrame`、`RepaintAfter`、`SetMotion`、减少动效与脏区重绘；**流式 Markdown 的未闭合修复、只重渲尾块、代码块语言 + 复制键**也已内置（§3 P2 因此大幅缩水） |
| 收益最大的 | P0 六项（动效 token、按压/复制反馈、流式光标、空状态卡、数字格式、行内凭据遮挡）＋ P1 过程呈现四项（活动条、思考实时窗口、轨迹、改动卡） |
| 动效会不会拖性能 | **不会，前提是选对属性**。引擎保留式 + 分层脏标记 + GPU 局部重绘，空闲零帧；姿态/透明度动画不布局、不跑绑定（千个每帧移动盒子 0.23 ms/帧，M5 实测）；**布局类（height/width/font）动画每帧重排**才是坑（§5） |
| 不建议跟 | Live2D/盒庭/宠物/酒馆/蜂巢/多后端、`dsh-app` HTML 小应用沙箱、灵动档弹跳与换色揭开、移动端 360dp 折行检查（暂缓） |

---

## 1. 许可边界

- dsh-Go 仓库 `LICENSE` 为 **AGPL-3.0**。yy 是自有许可（见 `LICENSE`）。AGPL 的网络条款对「借鉴思想」不适用，对「复制表达」适用。
- **可以借**：交互模式与信息层级、度量与时长常量（90/160/240/280/340 ms 这类事实性数值）、规范的条文意思（用 yy 自己的话重写）、数据结构字段语义（如主题包 `theme.json` 的字段划分）。
- **不可以**：复制 `.dart` 源码或片段、整段抄它的规范文字、复制 `DshIcons.ttf` 子集或其他素材。图标若要用 Phosphor（MIT），须自行从官方引入并保留许可声明。
- 本文所有 dsh-Go 条目都只写「做法 + 位置」，不贴实现代码。

---

## 2. yy 现状基线（证据）

| 维度 | 现状（file:line） | 说明 |
|---|---|---|
| 动效 API | `internal/app` 中 `AnimateTo`/`NewAnimated`/`Spring`/`Loop`/`Transition` **零命中** | 已 grep。但并非全无动效：`markdown.Stream`（`view.go:822`）自带显现节奏与淡入，`ui.Spinner`、折叠箭头等内置控件也自带运动 |
| 动效能力 | MyGo 锁定版本已含：`ui/motion.go`（`Animation`/`Transition`/`Smooth`/`Snappy`/`Bouncy`）、`ui/live.go`（`LivePose`/`LiveOpacity`）、`ui/content.go`（`ContentTransition`）、`ui/frameclock.go`（`OnFrame`）、`ui/animate.go`（`AnimationFrame`/`RepaintAfter`/`ReduceMotion`）、`ui/material.go`（`SetMotion`）、`ui/transition.go`（`DisableAnimations`） | 即 yy 不是「没能力做」，是「还没用」 |
| 流式 Markdown | `chat.go:532 markdownOptions()`：`WrapCode: true`，`Reveal` 用默认 | MyGo `ui/markdown` 已按块首位置做键、追加只更新尾块、未闭合语法按将变成的样子显示、代码块带语言与 Copy 键（围栏未闭合时禁用）——**dsh-Go 的 `stream_repair`/`markdown_split`/`code_block` 标题条无需移植** |
| 主题 | `internal/ui/kit/theme.go:11-33` 十四组 `LightDark(Hex, Hex)`；`theme.go:38`/`:59` 两套 `ui.Theme`；`internal/app/theme.go:32 applyTheme` 仅 system/light/dark | 硬编码 hex，无对比度守卫、无主题包 |
| 状态区 | `view.go:904 status()`：17px Semibold「正在处理」+ `runningLine`（`:930`）+ `meterText`（`:952`）+ 步骤行 | 信息齐，但散在三行、无容器、无动效 |
| 步骤行 | `chatdetail.go:334 stepRow()`：15px 圆（完成打勾/未完成 Spinner）+ `ui.Spans` + `+N/-N` | 几何未统一（对照 dsh 的 24 图形列 + 8 间距） |
| 思考块 | `chatdetail.go:295 thinkingBlock()`：`ui.CollapsibleBase` + 滚动面板 `MaxWidth 560` | 流式中高度会跳，不固定窗口 |
| 消息操作 | `replyactions.go:33 replyActions()`、`:63 replyAction()`：24×24 图标，hover 才显 | 无按压/复制成功反馈；移动端无长按菜单 |
| 空状态 | `empty.go:19 empty()`、`:32 chip()`：标题 + 副标题 + 3 个建议 chip | 无图标、无卡片 |
| 上下文 | `contextpanel.go:16 contextPanel()`、`view.go:1128 contextMeter()` | 有 `%.1f%%` + 6px 分段条，无分档配色 |
| 凭据遮挡 | `internal/audit/audit.go` 的 `Sanitize` 只用于审计日志 | 聊天正文里的 key/token 裸奔 |
| 手机端 | `mobile/view.go`：`lineView()` 用 `ui.Text` 纯文本，无 Markdown；`approvalCard`/`askCard` 有基本解剖 | 桌面端先动，手机端跟随 |
| UI 测试 | `internal/app` 大量 `ui.NewTester`（132 个测试文件，如 `agents_test.go`、`contextmeter_test.go`）；**尚未用 `Tester.Stats()` 计数预算** | 动效验收可以直接写计数断言 |

---

## 3. 可借鉴清单（按梯队）

### P0 — 低成本、用户每次使用都感知（纯表现层，不动架构）

| # | 项 | dsh-Go 做法（位置） | yy 落法（MyGo） |
|---|---|---|---|
| 1 | 动效 token | `lib/ui/theme/motion.dart`：press 90 / quick 160 / standard 240 / collapse 280 / emphasized 340 / sheetIn 380 / sheetOut 260 / slow 480 ms；标准档不回弹；减少动态时全为 0 | 新建 `internal/ui/kit/motion.go`，用 `ui.Animation{Duration: …}` 定义 `Press/Quick/Standard/Collapse/Emphasized`；窗口起 `c.SetMotion(ui.MotionSystem)`；减少动效 MyGo 自动处理（姿态/尺寸/位置跳变，颜色/透明度/圆角/阴影仍平滑） |
| 2 | 按压与完成反馈 | `common/pressable.dart`：按压缩 0.97、滚动中延迟 90 ms 才显示、轻触震动；复制键原地变对勾 | `replyAction` 加 `ui.Animate(&ui.Transition{Animation: kit.Press})` + `s.Pressed(s.Scale(0.97))`；`copyReply` 成功后 1.2 s 内换 `kit.CheckIcon`（颜色切换走 Transition） |
| 3 | 流式光标 / 思考指示 | `common/streaming_cursor.dart`：呼吸竖线 1.0↔0.25 周期 1 s；`typing_indicator.dart`：思考光球 | `ui.Loop(1s, ui.Linear)` + `ui.LiveOpacity`（绘制期、不跑绑定）；或 `p.RepaintAfter` 只在变化时刻重绘该元素。**必须做成正文旁的独立元素**，不要嵌进 Markdown 文本节点（否则每帧重绘整段） |
| 4 | 空状态卡 | `chat/empty_state.dart`：带色底线性图标 + 标题 + 一行说明，点了填入输入条 | `empty()` 的 `chip` 换成 12 圆角卡片：28px 图标容器 + 标题 + 一行说明；点击仍走现有填输入条逻辑 |
| 5 | 数字/时间格式 | `chat/run_info.dart`：`formatSpan`/`formatClock`；`usage_sheet.dart`：`formatTokens`（999/1K/43K/500K/1.05M，全语言 K/M）；上下文 <60% 主色、≤85% 警告、>85% 危险 | 新建 `internal/ui/kit/format.go` 统一 K/M；`contextMeter` 按分档换色（颜色切换可加 Transition） |
| 6 | 行内凭据遮挡 | `chat/secret_mask.dart`：识别凭据的行内等宽块遮挡 + 眼睛切换，不挪动周围文字 | 复用 `internal/audit` 的密钥正则，在 `ui.Spans` 里把匹配段渲染为等宽底块 + 点按显隐 |

### P1 — 过程呈现（yy 主打长程任务，用户盯得最久的就是这里）

| # | 项 | dsh-Go 做法（位置） | yy 落法 |
|---|---|---|---|
| 7 | 统一过程行几何 | `widgets/stream_row.dart`：左 24 图形列 + 8 间距 + 文字列，单行最小 32，点按高亮两侧溢出 8 | 抽 `streamRow()` 作 `stepRow` 与状态区的唯一入口 |
| 8 | 工具行内联展开 | `widgets/tool_row.dart`：一次调用 32dp 单行，点开长出代码井详情（最大高 280） | 保留 `stepDetails` 弹窗，另加内联展开（见 §5：展开用 `s.Collapse` 或淡入位移，不做长高度动画） |
| 9 | 思考三行实时窗口 | `widgets/thinking_pill.dart`：流式时固定高度、跟最新字上滑、结束收起显示首行预览 | `thinkingBlock` 改为定高容器只显示末三行；收起用 `Transition` 淡入 + 位移，避免高度动画 |
| 10 | 活动条 | `widgets/activity_strip.dart`：输入条上方玻璃胶囊 = 当前步骤 + 本轮用时 + 待办进度 + 自述文案（`activity_copy.dart` 每 4 s 一窗、确定性 hash 轮换、稀有彩蛋 1/150） | 把 `runningLine` + `meterText` 合并成 composer 上方一条胶囊；文案池先做确定性轮换，不做彩蛋 |
| 11 | 运行信息三层 | 实时条 → `trajectory_sheet.dart`（本轮轨迹瀑布，模型条拆 TTFT 与解码、进行中不编造结束）→ `step_detail_page.dart`/`diff_page.dart` | `turn.steps` 已有起止与用量字段，补轨迹页；单步详情与 `diffview.go` 已有 |
| 12 | 改动汇总卡 | `widgets/change_card.dart`：一轮结束「改动了 N 个文件 +31 −6」，列最多 3 个，底栏「查看改动 ›」 | `fileStepChange`/`lineDelta` 已有，在 `turn()` 末尾汇总成卡 |
| 13 | 长文本截断 | `render/long_text.dart`：头 60 行 + 尾 140 行（尾多留因报错在末尾），保留尾部 ANSI SGR | 复用 yy bash 已有的保尾截断策略到工具输出展示 |
| 14 | 统一长按/更多菜单 | `widgets/message_menu.dart`：长按与 ⋯ 同一菜单（预览→操作→开新会话/分叉） | 桌面保留 hover 按钮并复用同一菜单构造；手机端补长按 |
| 15 | 待办/目标条 | `dock/dock_stack.dart`、`todo_bar.dart`：`3/7 · 正在：跑测试` 折叠成一条，点开全清单，记住折叠态 | 需先有 todo 数据源；有则照叠卡结构做，没有不硬造 |

### P2 — 体系与规范（中成本，长期收益）

| # | 项 | dsh-Go 做法（位置） | yy 落法 |
|---|---|---|---|
| 16 | 流式渲染 | `render/stream_repair.dart` + `markdown_split.dart` + `code_block.dart`（200 行分块高亮 + LRU、HTML/Mermaid 预览） | **已由 MyGo `ui/markdown` 覆盖**：未闭合补全、只更新尾块、32 行块高亮、语言 + Copy。yy 只需按需接 `CodeBlock` 钩子做 Mermaid/HTML 预览 |
| 17 | 主题体系 | `themes/accent.dart`：OKLCH 六预设 + 自定义色相；`theme_contrast_guard.dart`：强调色对底 ≥3:1、其上文字 ≥4.5:1，二分 24 步；`docs/design/theme-packs.md`：`theme.json`（schema 1，字段 `schema/id/name/extends/palette/surfaces/typography/shapes/components/emptyState`，严格校验，图片 8 MB/字体 16 MB/合计 32 MB/json 128 KB 上限） | 第一步：在 `kit/theme.go` 加对比度守卫 + 把色板收拢成一份结构体（浅/深成对）；第二步：主题包加载（先只收 `palette`，不收素材）；OKLCH 转换后置 |
| 18 | 角色化图标 | `theme/app_icons.dart`：`AppIcons.<角色>`，测试禁止散落 `Icons.*` | `kit/icons.go` 改角色命名，加一条 archtest 拦截散落 SVG |
| 19 | 设置索引 | `settings/index/spots.dart`：每个设置页与每行的标题、搜索、深链、条件同源 | 四 tab 设置加标题索引即可支撑搜索；深链后置 |
| 20 | 几何/计数测试 | `composer_geometry_test.dart`、`settings_geometry_test.dart`（量出来的常量写进测试） | 用已有 `ui.NewTester` + `Tester.Stats()`（`Frames/Made/Measured/Shaped/Painted/Bindings`）写计数预算：过渡期间绑定数与测量数不增 |
| 21 | 风险提示三档 | `common/risk_notice.dart`：high 每次确认 / medium 首次确认带默认勾选「不再提示」/ 就地说明；锁定 sheet 标题是问题、主键是动作名、下方「不确定？问 AI」 | 审批与红线已有，补 medium 档与文案规范（报错＝发生了什么＋怎么办；按钮动词 2–4 字；不用「请/您可以」） |
| 22 | 玻璃层 | `theme/glass.dart`：模糊→半透明→发丝描边→外投影；同屏真模糊 ≤3 处、共用一次采样、`blurEnabled=false` 降级 | MyGo 有 `s.Blur` 图层；**只在顶栏/弹层用，且图层内不放动画内容**（见 §5） |

### P3 — 重投入，先立项评估

| # | 项 | dsh-Go 做法（位置） | yy 判断 |
|---|---|---|---|
| 23 | 可视化回复 v1 | `docs/design/dsh-ui-live-cards.md`：模型写 ```` ```dsh-ui ```` JSON 卡，只读组件 options/confirm 点按即回复、图表；流式边写边出、宽松读到哪画到哪 | **可做最小版**：MyGo `ui.NewCanvas` 可画图表，skills 机制可写提示；先只做 3–4 种只读卡 |
| 24 | 交互卡 v2 | `dsh-ui-rich-replies.md`：`"v":2` + `data`/`calc` 公式本地重算、`bind` 双向绑定、form/tabs/plot/quiz/timer/checklist；上限源码 16 KiB、节点 80/层 8/子 24、calc 24、plot 4 曲线 200 点 | 成本 L（渲染器 + 校验 + 状态机 + 导出 CSV 防公式注入）；**独立立项**，不进本轮 UI 打磨 |
| 25 | HTML 小应用 | `dsh-app`：伪 origin + CSP + 无 JS 通道 + 离屏垫片 | **不做**：yy 无 WebView 沙箱宿主 |
| 26 | 触感与音效 | `lib/feel/feel.dart`：`Cue`（send/done/approval/question/error）+ 设置可关 | 桌面收益低；手机端先确认 MyGo 有无震动 API |
| 27 | 特效库规则 | `docs/design/libraries-fx.md`：等待 <2 s 不加、>2 s 思考光球 + 文字、>3 s 才加边框流光；一区域一种；减少动画静止 | **借规则，不借特效** |

### 手机端深色主题（2026-12-21 补充调研）

| 问题 | 结论（证据） |
|---|---|
| 跟随系统深色现在能用吗 | **链路已在 MyGo 里接通**：手机后端收到 `EventThemeChanged` 后 `themeChanged()`（`internal/mobile/events.go:74`）→ `e.systemTheme()`（`ui/window.go:129`）；窗口创建时 `IsDark` 取 `backend().Theme().IsDark()`（`content.go:53`、`ui/window.go:169`）。`mobile/` 没有硬编码颜色，颜色全部走 `s.Palette.*`，`mobile/view.go:13-17` 是公共样式；系统切深色时自动解析为深色调色板（`ui/theme.go:210`）。**未实测**，用 `ui.NewTester` + `tt.SetDark(true)`（`ui/tester_text.go:157`）补测试即可确认 |
| 应用内三选（跟随系统 / 浅色 / 深色） | `savedState` 加 `Theme string`（`mobile/app.go:43`），`applyTheme()` 调 `mygo.Theme.SetSource(mygo.ThemeSystem/ThemeLight/ThemeDark)`（`modules.go:535-537`、`:702`，手机后端 `internal/mobile/services.go:259` 已实现 `SetAppearance`）；`loadState()` 末尾调用；`sessionsView` 顶栏与配对页底部各放一个三态按钮 |
| 手机与桌面同色 | 手机现用 MyGo 默认配色（浅底 `#FFFFFF` / 深底 `#18181b` / 主色 `#3b82f6`），与桌面 `kit`（`#EFEFF2` / `#08080A`、`#4F46E5` / `#8B8BF8`）不同。`yy/mobile` 已能 import `yy/internal/remoteclient`，同样可 import `yy/internal/ui/kit`，在 `view()` 里 `c.SetThemes(kit.LightTheme(), kit.DarkTheme())` 一行统一；`SetSource` 决定当前是浅还是深，`SetThemes` 决定两套色板长什么样 |
| 注意 | `mygo.Theme.SetSource` 是整个 App 的外观（含状态栏、软键盘），不只是 yy 的窗口；`mobile/mygo.json` 的 `splash` 与 `splashDark` 同为 `#0F1115`，浅色下首屏会先深一下 |

**本批落地**：`mobile/view.go` 接入 `kit` 主题（`SetThemes`）与行内凭据遮挡、流式光标；`mobile/app.go` 加主题三态持久化；`mobile/app_test.go` 补深色渲染测试（`SetDark(true)`）与主题切换测试。

---

## 4. 收益评估

评分口径：**感知**＝用户每次使用是否看得到；**成本**＝新增/改动代码量级（S <100 行，M 100–300，L >300，均为估算）；**风险**＝回归面；**可验证**＝能否写成自动断言。

| 项 | 感知 | 成本 | 风险 | 可验证 | 决策 |
|---|---|---|---|---|---|
| 1 动效 token | 中（间接，统一所有后续项） | S | 低 | 计数断言（绑定/测量不增） | **先做**，后续项的前置 |
| 2 按压/复制反馈 | 高（每天点几十次） | S | 低 | 状态断言 | **先做** |
| 3 流式光标 | 高（生成时视线所在） | S | 中（放错位置会每帧重绘正文） | `Painted` 计数 | **先做**，注意独立元素 |
| 4 空状态卡 | 中（新对话首屏） | S | 低 | 文本/点击测试 | 做 |
| 5 数字格式 + 分档 | 中 | S | 低 | 纯函数测试 | 做 |
| 6 行内凭据遮挡 | 中高（安全观感，低频但刺眼） | M | 中（正则误伤正文） | 表驱动测试 | 做，先只遮挡已知前缀 |
| 7 过程行几何 | 中 | S | 低 | 几何断言 | 做 |
| 8 工具行内联展开 | 中 | M | 中（展开动画选错属性） | 计数断言 | 做，展开用淡入位移 |
| 9 思考三行窗口 | 高（长任务盯屏主体） | M | 中 | 高度断言 | 做 |
| 10 活动条 | 高（一条顶现在三行） | M | 中（改 composer 上方布局） | 快照/几何 | 做 |
| 11 轨迹瀑布 | 中（复盘/排查时高） | M | 低（新页面） | 数据测试 | 做 |
| 12 改动卡 | 中高（一轮结果一眼可见） | S | 低 | 纯函数 + 展示 | 做 |
| 13 长文本截断 | 低中 | S | 低 | 单测 | 顺手做 |
| 14 统一菜单 | 中 | S | 低 | 交互测试 | 做 |
| 15 待办条 | 中 | M | 中（缺数据源） | — | 视 todo 数据是否已有 |
| 16 流式渲染 | — | 0 | — | — | **已被 MyGo 覆盖，不做** |
| 17 对比度守卫 | 中（可达性 + 换色自由） | M | 低 | 纯函数测试（二分步数/阈值） | 下批，先只做守卫 |
| 18 角色化图标 | 低 | S | 低 | archtest | 顺手 |
| 19 设置索引 | 低 | M | 低 | — | 缓 |
| 20 计数预算测试 | 中（防动效回归的唯一手段） | S | 低 | 本身即测试 | **与 P0 同批做** |
| 21 风险三档 | 中（安全相关） | M | 中（审批流） | 流程测试 | 下批 |
| 22 玻璃层 | 中（观感） | M | 中（模糊成本） | 计数 | 下批，≤3 处 |
| 23 可视化回复 v1 | 高（差异化能力） | L | 中 | golden | 立项后做 |
| 24 交互卡 v2 | 高 | L | 高 | — | 立项评估 |
| 26 触感/音效 | 桌面低 | M | 低 | — | 手机端再说 |
| 27 特效规则 | 低 | 0 | 低 | — | 写成规范即可 |

**汇总判断**

- **P0 六项 + 项 20**：估算合计 250–400 行，集中在新文件 `kit/motion.go`、`kit/format.go` 与 `view.go`/`replyactions.go`/`empty.go`/`contextpanel.go` 的局部改动；不改数据流、不改存储、不动协议，回归面只有界面测试与 golden。**收益/风险比最高，建议第一批就做。**
- **P1 的 9/10/11/12** 是「长任务可信度」：yy 的长处是跑得久、能审批、能恢复，但屏幕上「正在干什么」现在只有三行字和若干步骤行；这四项把已有数据（`turn.steps`、`fileStepChange`、`meterText`）重新组织，不加新能力。
- **项 16 不该做**：原以为要移植的 `stream_repair`/`markdown_split`/代码块标题条，MyGo `ui/markdown` 已经实现且更完整（按块首键控、尾块更新、未闭合补全、32 行块高亮、Copy 键）。这是本轮调研里最大的一条「省下来的工作」。
- **项 23/24 不是 UI 打磨**：它是产品能力（模型产出可交互回复），要提示词 + 技能 + 渲染器 + 校验 + 导出四件套，收益大但成本 L，单独评估。
- 不可量化部分（品牌感、一致感）不纳入打分，只作为规范落地的副产品。

---

## 5. 动效性能评估

**一句话**：在 MyGo 上做动效不是「用性能换观感」的取舍，而是「选对属性几乎免费、选错属性每帧重排」。yy 现在担心的事（掉帧、发热、滚动卡）只会在三类写法上出现，见 §5.4 红线。

### 5.1 引擎层事实（来自依赖版本源码与自带文档）

| 事实 | 出处 |
|---|---|
| 保留式引擎：视图只构建一次，节点脏标记分「自身 + 子树并集」两层，干净子树一个 word 跳过 | `docs-zh/ui/performance.md` |
| 场景重放：未变化子树复制上一帧操作（`Reused`），整像素移动的子树复制并平移（`Moved`），`scene.Differ` 算受损矩形，GPU/CPU 渲染器只重绘变化部分 | `docs-zh/ui/rendering.md` |
| **空闲窗口零帧**：只有输入、信号更新、进行中的过渡、`Painter.AnimationFrame` 等把窗口标脏才画一帧；最小化/隐藏不画；动画按挂钟时间求解，回来接着走 | `rendering.md`、`motion.md` |
| Windows 走 Direct3D 11，无可用 GPU 驱动时回退 WARP；`MYGO_GPU=0` 可强制 CPU 渲染器 | `rendering.md` |
| 帧节奏跟显示器刷新率；`MYGO_FRAME_STATS=1` 记录每帧 >8 ms 的耗时拆分（animation/layout/paint/present 与节点计数）；`MYGO_UNCAPPED=1` 测余量 | `rendering.md` |
| **过渡**：只推进保留轨道并重绘，**只有 `Size` 动画才布局**，不运行绑定或组件；不用 `Transition`/`ContentTransition` 的视图不链接动效代码 | `motion.md` |
| **`LivePose`/`LiveOpacity`**：绘制期应用动画值，不跑绑定、不生成样式、不重新布局，只损坏原位置与新位置 | `motion.md`、`ui/live.go` |
| 基准（Apple M5，`GOMAXPROCS=1`）：1,000 个每帧移动的盒子 `LivePose` 0.23 ms/帧；函数式属性 0.27–0.28 ms/帧且各跑 1,000 个绑定 | `performance.md` |
| `ContentTransition`：内容变化时跑一次绑定，之后各帧只绘制、不跑绑定不布局；`Numeric` 数字逐位滚动、`Morph` 按字符变形；减少动效下退化为交叉淡化 | `motion.md` |
| 减少动效：系统设置自动生效（姿态/位置/尺寸跳变，颜色/透明度/圆角/阴影与文本交叉淡化仍平滑）；`c.SetMotion(ui.MotionSystem/MotionReduced/MotionFull)`；`c.DisableAnimations()` 用于恢复状态、跳搜索结果这类不该动的变化 | `motion.md` |
| 流式 Markdown：追加只解析未闭合尾块，之前块不重建、不重新塑形、不重绘；显现节奏 250 ms 追平、每单位 300 ms 淡入 | `docs-zh/ui/markdown.md` |

### 5.2 属性成本分级（yy 该用哪一类）

| 级别 | 属性 | 每帧代价 | yy 用在哪 |
|---|---|---|---|
| **最便宜**：绘制期姿态/透明度 | `ui.LivePose(ui.AnimatedPose{…})`、`ui.LiveOpacity` | 该节点重绘，不布局、不跑绑定、不比较样式 | 光标呼吸、按压 0.97、淡入上移 3dp |
| 便宜：重绘类 | `Background`、`BorderColor`、`Radius`、`Shadow`、`ClipInset`、`Blur` | 元素重绘，不布局；**在 `Blur`/`Cache`/`Effect` 图层内则整层重渲** | hover 变色、复制变对勾、状态点换色 |
| 中：姿态类 | `Pose`/`X`/`Y`/`Scale`/`Rotate`/`Opacity` | 元素及其内部按新姿态重绘，不布局；在图层内只移动位图 | `ui.Transition{Pose:true}`、Enter/Exit |
| 中：文本绘制类 | `TextColor`、下划线、`CaretColor` 等 | 继承文本重绘，保留已有塑形，不布局 | 链接 hover、错误文案变红 |
| **贵：布局类** | `Width`/`Height`/`Padding`/`Margin`/`Gap`/`Size`/`Position`/`Collapse` | 元素重布局，尺寸变化范围内祖先跟着重布局；文本宽度不变时不断行 | **只用于 ≤1 行或定高小容器**；大块展开不要用 |
| **最贵：文本布局类** | `FontSize`/`FontWeight`/`LineHeight`/`LetterSpacing` | 内部所有文本重新塑形再重布局 | **不要做动画**，直接切换 |

### 5.3 落到 yy 场景的估算

| 场景 | 每帧工作 | 结论 |
|---|---|---|
| 按下一个按钮 / hover 一行 | 1 个节点重绘（`LivePose`/Transition），持续 90–240 ms ≈ 6–29 帧（60–120 Hz） | 单帧远小于 1 ms（引擎基准里千个盒子才 0.23 ms），**不可感知** |
| 流式输出时的光标 | 光标做成独立元素 + `LiveOpacity`（无绑定）；`Loop` 的帧与流式 chunk 到达的帧合并 | 增量≈0；**若把光标放进 Markdown 正文节点，会每帧重绘整段回复**——这是必须避免的写法 |
| 长列表滚动 | `ui.List` 虚拟化，滚动行整像素平移（`Moved`），不重绘 | 不要给列表每行挂持续动画或每帧绑定的样式函数；按压只影响被按那一行 |
| 展开思考块 / 步骤详情 | 用高度动画＝每帧布局该 turn 及其在列表中的祖先；用淡入 + 上移 3dp＝只重绘 | **优先淡入位移**；必须高度动画时用 `s.Collapse` 且限短内容、短时长（≤280 ms） |
| 切主题 | `Transition` 颜色类，全窗口重绘但不布局 | 一次性成本，可接受 |
| 玻璃/模糊图层 | 图层内容变化即整层重渲；真模糊本身是着色器成本 | 同屏 ≤3 处、图层内不放动画、提供关闭开关 |

### 5.4 三条红线（写进规范，代码评审对照）

1. **持续动画只挂在独立小元素上**（光标、状态点、Spinner），用 `LiveOpacity`/`LivePose` 或 `RepaintAfter` 节拍；不挂在正文文本节点、列表行、整张卡片上。
2. **不对 `Width/Height/Size/FontSize/FontWeight` 做动画**（除 ≤1 行或定高小容器）；展开/收起优先淡入 + 上移，其次 `s.Collapse` 短时长。
3. **`Blur`/`Cache`/`Effect` 图层内不放动画内容**；同屏真模糊 ≤3 处，提供 `blurEnabled=false` 降级。

兜底：尊重系统减少动效（MyGo 自动）＋ 设置里给「动效：跟随系统 / 减少」两档；恢复状态、跳搜索结果等用 `c.DisableAnimations()`。

### 5.5 未实测项（见 §8）

本机 yy 帧耗时、WARP 回退下模糊成本、流式 markdown 在 yy 里的实际帧数都没有测过。P0 落地后建议用 `MYGO_FRAME_STATS=1` 采一次基线（空闲 / 流式输出 / 长列表滚动 / 按压各一段），把「>8 ms 帧」计数写进交接记录。

---

## 6. 不建议照搬

- **任何 dsh-Go 源码、素材、字体子集**（AGPL-3.0，见 §1）。
- **产品功能层**：Live2D、3D 盒庭、桌宠、酒馆角色扮演、蜂巢多设备、多后端 agent、语音与媒体生成——与 yy 定位无关。
- **装饰性动效**：灵动档弹跳（`Bounce` 0.3 以上）、换深浅色从手指处揭开 560 ms、按压轻触震动——桌面端应克制；yy 连基础动效都还没补，先补 §3 P0 再谈。
- **`dsh-app` 单文件 HTML 小应用**：需要 WebView 隔离、伪 origin、CSP 与离屏垫片，yy 没有这个宿主。
- **移动端 360dp 窄屏 / 大字号 1.3 折行检查**：yy 桌面优先，留到手机端打磨阶段。

---

## 7. 落地顺序与验收

| 批次 | 内容 | 验收 |
|---|---|---|
| 1 | 项 1–6（P0）＋ 项 20（计数预算测试）＋ 手机端深色主题与手机端跟随项（流式光标、行内凭据遮挡） | `gofmt -l`、`go vet ./...` 干净；`go test ./internal/app -count=1` 全绿；新增测试断言：过渡期间 `Tester.Stats()` 的 `Bindings`、`Measured` 不增，`Painted` 只增目标节点；`go test ./internal/archtest -count=1` 全绿；浅色 + 深色各看一遍 |
| 2 | 项 7–14（过程呈现） | 同上；展开类交互加计数断言（`Measured` 不增） |
| 3 | 项 17、18、21、22（体系） | 对比度守卫纯函数测试；图标拦截进 archtest；审批流程测试 |
| 4 | 项 23（可视化回复 v1） | 单独立项文档，不进本清单 |

**批次 3 落地记录（2026-12-21）**：

- 项 17：`kit/theme.go` 色板收拢为 `Palette`（浅/深 `ColorPair`），`kit/contrast.go` 提供 `ContrastRatio`/`EnsureContrast`/`CheckContrast`（24 步二分，强调色对底 ≥3:1、其上文字 ≥4.5:1），`contrast_test.go` 钉住两套主题；主题包加载与 OKLCH 后置。
- 项 18：`kit/icons.go` 改为角色命名（`ChatIcon`/`FolderIcon`/`ChartIcon` 等），`internal/archtest/icons_test.go` 禁止 kit 之外出现原始图标 SVG。
- 项 21：`internal/approval/risk.go` 三档 `RiskFor`（High=危险命令/外部工具/ssh/越界写/解释器写；Medium=写文件、命令类工具、联网/研究/记忆写入；其余 Low）；审批弹窗按档显示提示与默认勾选（Medium 预选「不再提示（本会话）」并可「允许并记住」，High 红字每次确认、只给「仅本次」/「拒绝」），`approvaldialog_test.go` 与 `TestApprovalRiskTiers` 钉住。
- 项 22：`kit/glass.go` 的 `GlassLayer` + `MaxGlassLayers=3`；配置 `glass` 与设置 › 外观「玻璃模糊」开关（`fGlass`/`glassOn()`），关闭时发送按钮等降级为实色；`archtest/glass_test.go` 禁止视图直接使用 glass/blur 并限制同屏真模糊层数；`appearance_test.go` 钉住开关持久化与降级。
- 项 15（待办条）与项 19（设置索引）已落地（2026-12-22）：
  - 项 15：`internal/app/todobar.go` 读 `extensions.todo` 的 `todo.Provider`（`agent.go` 的 `prepare` 挂载，默认关），聊天有清单时在输入框上方显示一行「已完成/总数 · 正在：当前项」，点击展开全清单并记住折叠态（状态存在窗口信号，跨聊天与回合保持），无清单或扩展关闭时不显示；工具步与回合结束、切换聊天、新建聊天、清空聊天、保存设置后刷新；`todobar_test.go` 钉住显示/折叠/记住/无扩展隐藏。待办状态仍只在框架 session 内存，重启即丢。
  - 项 19：`internal/app/settingsindex.go` 把四个设置页与安全子页的卡片、行标题收成一份双语索引（工具组标题与设置页同源 `toolGroupName`），设置导航顶部加搜索框，输入即把导航替换为结果（标题、路径如「Security › Sandbox」，标题以查询开头的排前，多词全部命中、两种语言任一命中）；点击跳到对应页与安全子组并清空搜索；深链到具体行仍后置；`settingsindex_test.go` 覆盖搜索跳转、跨语言匹配与逐条索引标题在对应页可见。

---

## 8. 未验证项

1. yy 本机帧耗时未测（`MYGO_FRAME_STATS=1` 未跑），§5.3 的估算全部来自 MyGo 自带基准（M5）与属性成本表，未在 yy 的 Windows 机器上复测。
2. WARP 回退（无可用 GPU 驱动）下的局部重绘与模糊成本未测。
3. yy 流式输出时 markdown 每 chunk 的实际重绘范围未测（MyGo 文档称只更新尾块，需用 `Tester.Stats().Painted` 核实）。
4. dsh-Go 全部为读码结论，未编译运行；其度量常量取自源码，未在真机验证观感。
5. 手机端 MyGo 是否有震动/触感 API 未查，项 26 的可行性待定。
6. 项 15（待办条）依赖 todo 数据源：已确认 `extensions.todo` 提供 `todo.Provider`，项 15 已落地（见 §7）；待办状态仍只在框架 session 内存，重启即丢。
7. 项 17 的 OKLCH 转换在 Go 里自实现的成本未评估（约百行量级，含色域裁剪）。
