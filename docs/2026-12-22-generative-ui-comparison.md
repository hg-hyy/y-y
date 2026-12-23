# 生成式界面三列对照：OpenAI Intelligent UI / Google A2UI 1.0 / yy

- 日期：2026-12-22
- yy 基线：`cace0ce`
- 对照对象：
  - OpenAI《How we built Intelligent UI in ChatGPT》（2026-12-18，Andrew Chen / Ethan Kay，官方博客原文）
  - Google A2UI 1.0（Apache 2.0，2026-11 发布；本文依据第三方解读页与其转述的官方基准，未装 SDK）
- 证据等级：**原文**（OpenAI 博客全文）、**转述**（A2UI 经由 xiaohu.ai 解读，未跑 Playground）、**代码**（yy，file:line）、**实测**（本次执行的命令）。

## 0. 结论

1. 两条路线不是同一件事：**A2UI 是声明式协议，应用掌握组件**；**Intelligent UI 是可执行代码，模型掌握自由度、平台靠默认值兜底观感**。
2. yy 应当走 A2UI 式声明式路线，不应学 Intelligent UI 的"模型写 JS + 沙箱执行"——yy 没有 JS 引擎，且声明式数据能进现有的审批与审计链。
3. yy 的落地入口**已经存在但未接通**：mygo 的 markdown 渲染器提供 `Block` / `Code` / `HTML` / `Math` 钩子，而 `markdownOptions()` 只用了主题、换行、折行三个字段。
4. 一个必须记下的事实：**手机端不渲染 Markdown**，富回答在桌面与 Android 是两套工作量，不存在"一套渲染栈天然跨端"。

## 1. 两种范式的分野

| 问题 | OpenAI Intelligent UI | Google A2UI 1.0 |
|---|---|---|
| 模型产出的是什么 | MDX 式源码：Markdown + JSX（`box`/`text` 等底层原语）+ JavaScript | 声明式消息：`createSurface` / `updateComponents` / `updateDataModel` |
| 观感由谁保证 | 组件默认值（零属性也好看） | 应用自己的 `catalog.json` 组件 |
| 安全前提 | 沙箱执行 + 只能发"安全 UI 更新" + 受限 API + 大规模红队 | 模型不能写脚本或原始 CSS，只能引用目录内组件与白名单函数 |
| 自由度 | 最高，可写任意交互 | 中，受目录限制 |
| 典型代价 | 需要编译器、运行时、原生渲染器三件套 | 组件目录要人维护，表达受目录边界约束 |

## 2. 三列对照

| 维度 | OpenAI Intelligent UI | Google A2UI 1.0 | yy 现状 |
|---|---|---|---|
| 定位 | ChatGPT 内部回答格式，非公开协议 | 开源协议，Apache 2.0，1.0 为稳定版（2026-11） | 无此能力 |
| 模型输出什么 | Markdown + JSX + JavaScript | 声明式 JSON/JSONL；Express 为紧凑推理格式 | 纯 Markdown 文本（`internal/app/chat.go:443-463`） |
| 组件由谁定义 | OpenAI 自研一套原语，模型自由组合 | 应用 `catalog.json`，外观/行为/无障碍归应用 | 无组件目录；只有 artifact 文件卡片（`internal/app/artifacts.go:18-28`、`309-319`） |
| 表达自由度 | 最高（完整 JS） | 中（目录内组合，禁脚本与原始 CSS） | 最低（文本、表格、代码块） |
| 观感兜底 | 组件默认值 | 应用组件（复用设计系统、暗色、本地化、无障碍） | mygo markdown 主题（`chat.go:445-457`） |
| 跨端 | 各平台原生渲染器，移动端画成原生视图 | 一份描述多端渲染；版本不齐：Web（React/Angular/Lit）、Flutter、SwiftUI 已有，Compose 仍 0.9.1、Lynx 0.9 | 桌面 mygo markdown 流式；**手机端纯文本**（`mobile/view.go` 全为 `ui.Text`，`rg markdown mobile` 零命中，实测） |
| 流式 | 边收边编、自动补闭合标签；JS 就近写，上半截可点下半截还在流 | 消息分片：先 `createSurface`，再逐步 `updateComponents` / `updateDataModel` | `markdown.Stream` 增量渲染（`internal/app/view.go:913`），无任何可交互控件 |
| 交互回写 | 运行时跨更新保持组件 identity 与 state，滑块不弹回 | 数据模型按 JSON Pointer 更新，改一个值不重生成整卡；1.0 加双向函数与 `allowedCallers` / `requiresUserActivation` | 无，用户只能发下一条消息 |
| 安全模型 | 沙箱 + 受限 API + Daybreak 模型红队打 honeypot | 声明式数据 + 应用验证 + 目录与函数白名单 | 工具审批 + 红线 + OS 沙箱；缺"界面描述"这一层 |
| 成本控制 | 默认值省 token，Markdown 本身省 | Express 基准（官方 54 样本、gemini-3.8-flash、temperature 0）：输入 token 中位数 10,980 → 6,000（−45.4%）；UI 代码输出 −63.2%（关思考）/ −67.3%（不设上限） | 纯文本，token 最省，表达力最低 |
| 成熟度 | ChatGPT 生产环境（2026-10 随 GPT-6 上线） | 1.0 稳定；已有 Jira、Alation、Lynx、Gemini Notebook 等案例 | 未开始 |

## 3. 三个关键分歧与 yy 的选择

| 分歧 | OpenAI | A2UI | yy 该选 | 理由 |
|---|---|---|---|---|
| 模型能不能"执行" | 能，跑完整 JS | 不能，只有声明式数据 | **A2UI** | yy 无 JS 引擎；为一个回答格式引入 V8 的代价远大于收益 |
| 谁掌握观感 | 平台默认值 | 应用组件 | **A2UI** | yy 的观感就是 MyGo 主题，天然属应用侧 |
| 谁保证安全 | 运行时沙箱 + 红队 | 目录与函数白名单，静态可审 | **A2UI** | 静态白名单能进审批与审计链；沙箱里跑模型代码无法逐条审计 |

## 4. yy 现状的证据

| 事实 | 证据 |
|---|---|
| 回答是 Markdown 流式渲染 | `internal/app/view.go:913` 调用 `markdown.Stream(...)` |
| 渲染选项只用了三个字段 | `internal/app/chat.go:443-463`：`Theme`、`PreserveLineBreaks`、`WrapCode` |
| 渲染器本身有组件扩展钩子 | mygo `ui/markdown/view.go:122-151`：`Code`、`CodeBlock`、`HTML`、`Math`、`InlineMath`、`Block` |
| artifact 是文件卡片，不是组件 | `internal/app/artifacts.go:18-28`（path/name/action/size/preview/img/versions） |
| 卡片种类按扩展名判定 | `internal/app/artifacts.go:309-319`（网页/SVG/Markdown） |
| 手机端不渲染 Markdown | `mobile/view.go` 全部 `ui.Text`；`rg markdown mobile` 零命中（实测） |

## 5. yy 的最短路径

四步，不需要改 mygo：

| 步 | 做什么 | 落点 |
|---|---|---|
| 1 | 定义 ```` ```ui ```` 围栏块，内容为 JSON 组件树 | `markdownOptions()` 增加 `Code["ui"]`（`chat.go:443-463`） |
| 2 | 定 6–8 个组件（选择器、表格、清单、滑块、对比、确认按钮），零配置即好看 | 新包 `internal/richui` |
| 3 | 组件树 → MyGo 元素树；交互事件转成一条用户消息或一次工具结果 | 同包 + `internal/app/send.go` |
| 4 | 纯本地交互不弹审批；提交外部动作仍走现有工具审批 | 复用 `internal/approval`、`internal/policy` |

第 2 步决定成败，也是 Intelligent UI 最值得抄的一条：**要让模型一遍写对，就别让它做那么多决定**——布局、间距、暗色、字号全部由组件默认值兜住，模型只填数据与绑定点。

## 6. 两个必须纠正的假设

1. **"同一套 Go+MyGo 天然跨端"对富 UI 不成立**：桌面是 mygo markdown，手机是纯 `ui.Text`。做声明式组件等于桌面、Android 两套渲染实现。
2. **"Markdown 够用"只在纯文字回答上成立**：一旦要"能拖的滑块""并排对比""可确认的卡片"，Markdown 表达不了，而 artifact 卡片只覆盖"文件产出"这一类。

## 7. 证据等级

| 内容 | 等级 |
|---|---|
| OpenAI 的设计取舍、三段架构、CPU 与红队结论 | 原文全文（官方博客） |
| A2UI 的协议消息、`catalog.json`、Express 基准、各端版本 | 第三方解读 + 其转述的官方数据，**未装 SDK、未跑 Playground** |
| yy 的渲染链、卡片结构、手机端行为 | 代码审读 + 实测（rg / 读文件） |

## 8. 未验证

1. mygo `Block` 钩子的确切语义（只读了字段与首行注释，未读实现），流式下未闭合围栏是否安全触发未知。
2. A2UI 的 Express 基准未第三方复现，54 样本的代表性未评估。
3. yy 若接声明式组件，Android 端另写一套的工作量未估算。
4. 桌面 `markdown.Stream` 在超高频率 token 下的重排开销未测。

## 9. 下一步

1. 先读 mygo `Block`/`Code` 钩子的实现，确认流式行为，再定围栏块方案是否可行。
2. 做一个组件的竖切验证：```` ```ui ```` + 一个选择器，跑通"模型输出 → 桌面原生组件 → 点选回写"。
3. 组件目录定型：先写 6–8 个的默认值规范（间距、字号、暗色、禁用态），不写代码也能评审。
4. 评估 Android 端：复用同一份 JSON 描述，另写一套 MyGo 渲染的最小工作量。