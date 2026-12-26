# Hey Momo 调研报告：消费级个人 Agent 的「可编辑动作卡 + 亲友 Momo 社交层」

- 日期：2026-12-25
- 调研对象：`https://hey-momo.com/#cases`（首页「What Momo does」案例区）及其站点公开页：`/waitlist`、`/privacy.html`（Last updated **2026-12-23**）、`/terms.html`（**2026-12-17**）、`/support.html`、`/bot`、`/sitemap.xml`、`/.well-known/apple-app-site-association`、`/app` 及其公开前端 bundle、响应头与 DNS
- yy 基线：`HEAD 031e4a7`（工作树有并行会话未提交改动，本报告只读核对，未触碰其文件）；数字取自 `docs/generated/facts.md`
- 证据等级：**实测**（本机 HTTP/文件/命令原始输出）、**站点声明**（首页/隐私政策/条款/支持页/bot 页原文）、**前端审读**（公开 JS chunk 名称与 API 路径）、**推算**（推断，明确标注）
- 说明：Hey Momo 是**闭源商业产品**，没有可读源码；产品内部实现只能依据公开页面与隐私政策声明，未经登录实测。

## §0 结论（先看表）

| # | 问题 | 结论 | 证据等级 |
|---|---|---|---|
| 1 | 这是什么 | 独立开发者的**消费级个人 AI Agent**：iPhone/iPad/Mac App + `hey-momo.com` Web + Chrome 扩展。Slogan「Your personal agent. But not only you.」核心差异化不是写代码，而是**把 Momo 变成社交对象**：问朋友的 Momo、把几个 Momo 拉进群、一起规划旅行、AA 分账；外加 **Momo 代打电话**（仅 +1 美加号码） | 站点声明 |
| 2 | `#cases` 讲了什么 | 三组 9 个案例：**You**（Steps / Memory / Approvals / Diary）、**Connect with your people**（Ask a friend's Momo / Time / Posts）、**Do more together**（Group chat / Trip / Split）；再加「Not only you」的 **Momo makes the call**（审批卡 → 声明 AI+录音的开场白 → 通话中界面 → outcome / summary / recording / transcript） | 站点声明（实测抓取） |
| 3 | 成熟度 / 状态 | 2026-12 刚上线的新品：首页写 App Store「Coming soon」、waitlist 页写「waitlist is closed for now」；隐私政策同日仍写「Momo Town **isn't available for now**」而其下 asks/follow-ups/intros/Keep an eye out/answering first 一并下线；首页仍在展示「Ask a friend's Momo」——**营销展示与现行政策存在口径差**（未登录实测，无法判断哪边是当前真实状态） | 站点声明 + 实测 |
| 4 | 主体与技术线索 | 未披露公司名，仅「independent developer of Hey Momo」、`support@hey-momo.com`、加州法、16+、服务器在美国；站点 `Server: nginx`、单 A 记录 `104.238.222.194`、NS 为 GoDaddy `domaincontrol.com`；AASA 显示 App ID `KZ526NCHQ5.com.hey-momo.app`（仅 `/f/*` friend links + webcredentials）；首页挂 OpenAI 广告像素（`bzrcdn.openai.com`）；前端为 Vite/rolldown 风格 chunk（77 个懒加载 chunk、13 种语言包） | 实测（HTTP/JS/AASA）+ 站点声明 |
| 5 | 隐私政策暴露的真实架构 | 第三方分工明确：**Anthropic Claude**（主对话 + 代打电话的决策 + 每日滥用审查）、**Azure OpenAI**（主回复）、**OpenAI**（仅电话语音，听通话双方声音）、**Google Gemini on Vertex**（仅图片生成/编辑）、**Microsoft STT**（听写，不保存录音）；连接器 **Composio**（Gmail/Calendar/Drive/Docs/Sheets/Slides 的 OAuth 令牌托管）；**Twilio + LiveKit**（电话/短信/应用内通话）；**Resend**（邮件）；**Stripe Link** 一次性卡号；Google/Apple Maps、Wikimedia/Wikidata、Internet Archive；每人独立沙箱、token 加密、**AI 模型拿不到 token** | 站点声明（隐私政策） |
| 6 | 最值得 yy 借的三样 | ① **可编辑动作卡 + 回执卡**：审批前可改收件人/主题/正文/日历/群消息文字，改后 7 天回显，只留「改了哪张卡哪个字段 + 哈希后的新值」不存明文；执行后给 outcome/summary/录音/转录；② **三层执行位置模型**：服务器沙箱浏览器（不碰密码、一次性卡号直通、只知后四位）/ 设备 WebView 以你身份（截图前密码·卡·OTP 与支付框涂黑、下单按钮你批准后 App 按一次）/ Chrome 扩展独立标签页（只读该 tab、永不输入密码·卡·OTP、永不按 checkout/pay/place order/tip/book）；③ **`/bot` 透明页 + Web Bot Auth**：公开 UA、单 IP、无 IPv6、读 robots、每页 1 请求+≤3 重定向、≤2 并发/站/人、≤1 MB、15 s、headless Chrome 回退、失败回退 Wayback、Ed25519 签名公钥目录 | 站点声明 + 实测（/bot 页） |
| 7 | 与 yy 的关系 | **定位不同、不构成直接竞品**（消费级社交助理 vs Windows 开发者 coding/computer-use agent）；但它的**审批卡、凭证隔离、记忆分域、bot 身份透明**四件事对 yy 有直接参照价值；yy 的强项（OS 沙箱、12 类红线（112 条用例）、签名规则、审批 diff 预览、本地优先、开源）恰是 Hey Momo 不公开/无法核验的部分 | 对照（§4） |

## §1 站点速览（实测 2026-12-25）

| 项 | 值 | 证据等级 |
|---|---|---|
| 首页 HTML | 41,992 B 静态 HTML（SSR，`lang="en" data-period="day" data-theme="light"`）；`/assets/home-MczCZU21.js` 93,124 B；`/assets/home-Dwjy7cWy.css` | 实测 |
| 宣传片 | 首页「The Hey Momo film / Watch the film 1:23」，`/assets/day0-16x9-Dy6CFeht.mp4` HEAD `Content-Length: 25,949,537`、`video/mp4`（**未观看**） | 实测（HEAD） |
| Web App 壳 | `/app`、`/zh/` 均 8,953 B「Hey Momo」壳；引用 `main-msHUB4_-.js` 1,107,158 B + 77 个懒加载 chunk（`api`、`routes`、`pages`、`SocialPage`、`TownSettings`、`Safety`、`Room`、`RoomTravel`、`RoomExpenseCard`、`Archive`、`Quiz`、`SharedLinks`、`livekit-client`、`work-client`、`companion-catalog` 等）；13 个语言包 `words-{de,es,fr,id,it,ja,ko,pt-BR,ru,th,vi,zh-Hans,zh-Hant}.js`（zh-Hans 275,171 B） | 实测（静态文件） |
| 页面 sitemap | `sitemap.xml` 5 条：`/`、`/support.html`、`/privacy.html`、`/terms.html`、`/bot` | 实测 |
| 响应头 | `Server: nginx`；`Strict-Transport-Security: max-age=15552000`；`X-Frame-Options: DENY`；`Cross-Origin-Opener-Policy: same-origin`；`Referrer-Policy: no-referrer`；`Permissions-Policy: camera=(self), microphone=(self), geolocation=(self), payment=(), usb=(), serial=(), bluetooth=(), hid=()`；`Content-Security-Policy-Report-Only` 白名单含 `appleid.cdn-apple.com`、`cdn.apple-mapkit.com`、`maps.googleapis.com`、`bzrcdn.openai.com`；`reporting-endpoints: csp="/csp-report"` | 实测 |
| DNS | A `104.238.222.194`（IPv4 单地址）；NS `ns07/ns08.domaincontrol.com`（GoDaddy）；`/bot` 自述不发送 IPv6 流量 | 实测 + 站点声明 |
| AASA | `{"applinks":{"details":[{"appIDs":["KZ526NCHQ5.com.hey-momo.app"],"components":[{"\/":"/f\/*","comment":"friend links"}]}]},"webcredentials":{"apps":["KZ526NCHQ5.com.hey-momo.app"]}}` | 实测 |
| 首页广告/统计 | 首页与 `/app` 注入 OpenAI 广告测量脚本（`oaiq.init({pixelId:"…"})`）；隐私政策说明只在首页与 web app、不在登录/邀请链接触发；iOS/Mac 端只上报「App 被打开+时间」 | 实测 + 站点声明 |
| `/bot` | 标题「HeyMomo, the page reader」：UA `HeyMomo/1.0 (+https://hey-momo.com/bot)`；单 IP `104.238.222.194`、无 IPv6；读 `robots.txt`（按 `HeyMomo` 组，否则 `*`）；每页 1 请求 + ≤3 重定向、每站每人 ≤2 并发、每页 ≤1 MB、15 s 超时；JS 站点可用**同一 UA 的无签名 headless Chrome** 再读一次；遇 bot check/拒绝页不重试不绕过；读不了可回退 Internet Archive；请求以 **Web Bot Auth（HTTP Message Signatures, Ed25519）** 签名，公钥目录 `/.well-known/http-message-signatures-directory`，`Signature-Agent` 指回该页 | 实测（原文）+ 站点声明 |

## §2 `#cases` 逐项拆解（站点声明）

### 2.1 You — Starts with you

| Case | 站点展示 | 政策/条款里的对应规则 |
|---|---|---|
| **Steps** | 「See every step」：任务拆成带耗时的步骤列表（示例：Checked your calendar 2 s / Searched your email 2 s / Opened the dentist's booking page 2 s / Moved "Dentist" to Friday 9:00 AM — You approved） | 未单独披露工具清单；运营日志只记「哪个工具、何时、多久、是否成功」，不含消息/邮件/页面内容 |
| **Memory** | 「Remember what matters」：按人/关系存卡片（Ana · a friend — Prefers the aisle seat on long flights；Sam · tennis partner — Plays on Saturdays at 9），带 **Edit / Delete** | 自动保存发生在对话后，来源含你所说内容 + 日历/联系人/邮件为该请求返回的内容（如姓名、生日、城市、日期）；可在 Memory 查看/编辑/删除；通话学到的东西留在 memory 直至你移除或要求忘记 |
| **Approvals** | 「Stay in control / It asks first」：发送邮件前给卡片（To / Subject / 正文 / ✕Send），默认「先问再做」；卡片上可改细节 | 默认任何 send / post / book / buy / pay / change / delete 都先出卡等 yes；**Actions=High** 时仅「存邮件草稿、加日历事件」可免问但仍列出，**发送/发帖/购买/支付/删除仍等 yes**；卡片可编辑字段：邮件（发件账号/收件人/主题/正文）、日历（账号/日历/标题/时间/地点）、群消息文字；改动保留到执行后 7 天，被拒绝或卡片过期即删；系统只记「哪张卡哪个字段 + 哈希后的新值」，不存明文；群消息记录保留 90 天 |
| **Diary** | 「Look back on your day」：私人日记（Today） | 由 memory 每日笔记、你对 Momo 的消息、你们一起做的事、你发的照片、计划与群组、已连接账号（当日邮件发件人/主题/短摘要、日历事件、当日自己的 Slack 消息）写成短句；**只你可见，不共享给朋友或其 Momo，不会转成 memory，也不会自动变 post**；连接账号各有 Today's sources 开关，不用的日子保持空白 |

### 2.2 Connect with your people

| Case | 站点展示 | 政策/条款里的对应规则 |
|---|---|---|
| **Ask a friend's Momo** | 输入「Is Ana around Thursday?」→「Ana's Coco · AI：Ana looks free Thursday after 7. Ask her to be sure.」AI 回答带 **AI 标签** | 朋友关系/好友 Momo 间通信属 Friends & Momos 机制；但隐私政策写明 **Momo Town 当前下线**，其「asks to friends / friends of friends、follow-ups and intros、Keep an eye out、Momos I've met、answering first」全部暂停（不收集、不展示、不发送）；在线保留的是 Friends、Posts、好友间消息。**营销页展示的该案例当前是否可用未实测** |
| **Time** | 「Find a time and place」 | Availability 只读所选日历的**忙闲**，永不带标题、来宾、地点；朋友 Momo 只知道「是否有空」 |
| **Posts** | 「Catch up with friends」：照片+文字+心情，选择可见范围（仅自己 / 若干圈子 / 全部好友），有 reaction 与 reply；Momo 可帮起草 | 帖子只到所选好友；好友解除/拉黑立即不可见；Momo 起草只读你当天对它的消息与发过的照片，不读连接账号或日记；发帖前图片经模型做内容审核（裸露/性/血腥/仇恨符号）；好友动态保留 30 天、回复 ≤90 天 |

### 2.3 Do more together

| Case | 站点展示 | 政策/条款里的对应规则 |
|---|---|---|
| **Group chat** | 「Bring your Momos together」：把多个 Momo 拉进一个群（你/Ana/Sam/Mei） | Group 是小圈子、只能邀请加入、绝不对外推荐；成员 Momo 只知道你**逐项开关**允许的：兴趣、近况、语言、工作、城市、某时段是否有空（**永不**日历内容）+ 你为该群写的话；你在群里写的字/照片/收据/文件与板上内容成员可见（新成员只看加入后的）；**永不进群**（除非你自己写）：memory、聊天、连接账号、邮件、联系人、Apple 数据、日历细节、位置、健康、家庭、关系、金钱；群里向某人 Momo 提问保留 30 天 |
| **Trip** | 「Plan a trip together」：旅行板（地点/笔记/点赞/待办/导入内容/住宿与航班选项/订单行/投票/清单），地图用 Google Maps / Apple Maps / OpenStreetMap 系 | Trip places 是群内容不是你的位置；封面图向 Wikimedia Commons/Wikidata 只发地名；搜索记录保留 ≤1 天且不存 Google 详情，只留 Google place id；Momo 在板上给你的建议（挑选/时间/投票/分账话术/清单项）只给你看，直到你采纳；可关「Momo suggests for me」 |
| **Split** | 「Split costs together」：费用与分摊（你应付/你欠谁） | **只记账，不过钱**（条款：不移动资金，结算在用户之间）；费用条目带你的名字时，删除账号会从群分摊移除并改变他人余额；「Momo 说的」仅是建议，需你采纳 |

### 2.4 Not only you — Momo makes the call

- 页面演示：用户说「打给 Lucky's Hardware 问有没有 3/4 英寸管钳，有的话留一个到 6 点」→ 出现审批卡（号码 `+1 (415) 555-0123`、开场白、目标、可查日历）→ 用户点 **Approve / Yes, place** → 通话中面板（Calling… / On the call · 0:01 / Ended · 1:12 / Hang up）→ 结果（Answered；有货、$24.99、留到 6 点）→ **Play the recording**、**Transcript (8 lines)** → 追问「Want a reminder at 5?」。
- 条款/政策规则：**每次先审批**（卡片显示号码、找谁、Momo 可说什么/同意什么、可查哪个日历，其余一律不开放）；开场白必须声明「Momo 是你的个人助理、代为致电、本次通话录音」，被问是否 AI 必须承认，**永不伪装人类**；对方反对即挂断，只保留「如何结束」；可保留号码、已批 brief、进展、摘要、双方转录、录音，用户可删；只支持 **+1（美/加等）**，**每人每天最多 20 通**，**不可拨打 911/紧急号码**，录音合法性由用户负责；电话由 Anthropic 决策、OpenAI 语音模型听说通话、Twilio 承载并录音（Alma 下载后删 Twilio 副本）、应用内通话走 LiveKit 且不录音；问 Momo 号码/应用内通话时，Momo 可获「通话笔记」（姓名、已连应用名、记忆、待处理卡标题、最近消息，**不含读过 Apple Health 的消息**），笔记用完不保存。

## §3 信任与治理面（`#trust` 与隐私政策/条款）

| 主题 | 规则（站点声明） | 对 yy 的参考点 |
|---|---|---|
| AI 同意与模型分工 | 首次回答前需同意 AI 条款；提现同意可撤（撤后 Momo 不能回答）；电话需单独同意（点名 OpenAI）；图片同意点名 Gemini/Vertex | yy 多模型配置可参考「按能力类型（聊天/语音/图片）分别披露与同意」 |
| 「Help improve Momo」 | 默认关，只问一次（最多再问两次）；开着时也只覆盖你自己对 Momo 的消息、Momo 回复与任务执行记录；**永不覆盖** Google 等连接账号、Apple Health、他人话语、支付详情、附件；**碰到任一即整轮排除**；关掉后立即停止使用；保留 ≤1 年 | 「按轮排除」的同意边界很干净，可借到 yy 的遥测/评测数据采集（yy 当前无遥测） |
| 每日滥用审查 | 每天一次由 **Anthropic Claude** 读你前一天发给 Momo 的消息（只读你的话，长消息截短），按主题归类并识别滥用（越狱、自动发消息、违法有害、刷奖励）；命中后人工只看脱敏摘录（去姓名/邮箱/电话/链接）；主题/标记/摘录留 90 天；不用于训练 | 平台型产品的「模型审模型」运营流程；yy 本地单用户不适用 |
| 误答调查 | 点踩那一刻的对话（模型+人工）最多留 180 天；其余对话只有开了 Help improve 才看；连接账号返回内容永不纳入 | yy 的 eval/反馈可把「点踩片段」与「常规数据」隔离 |
| 沙箱与数据隔离 | 每人 Momo 独立沙箱，互相不可读；连接 token 与共享 Apple 数据加密；**token 绝不给 AI 模型**；服务器在美国，跨境处理明示 | yy 本地单用户但可借「token 不进模型上下文」的硬规则（yy 已有红线 SECRET_EXFIL） |
| 三层执行位置 | ① **服务器沙箱浏览器**：网站看到服务器访问；**永不输密码/登录码**；一次性支付卡由服务端直通已批准 checkout，AI 只知后四位；可留登录态在沙箱；② **设备 Accounts WebView**：以你身份打开已登录站点；发给 Momo 的只有地址/可见文本/截图，**密码、卡、OTP 字段与支付框涂黑**；你批准订单卡后 App 按一次下单按钮；**登录态留设备**；③ **Chrome 扩展**：在「Hey Momo」标签组里开独立 tab，用 Chrome debugger 驱动**只读该 tab**；不看其他标签/历史/cookie；**永不输入密码/卡/OTP，永不按 checkout/pay/place order/tip/book**；站点可设 allow/deny 清单；配对用一次性码，device token 只存 hash、可单方失效 | 与 yy「WebView2 6 工具 + 桌面 9 工具 + 审批」对照：yy 缺「按执行位置分权」「敏感字段涂黑」「最后一次提交永远归用户」「device token 仅存 hash」 |
| 记忆与日记边界 | Memory 可看/改/删；Diary 不进 memory、不共享、不自动成帖；通话记忆可开/关；群内分享按类别开关；朋友 Momo 只从允许话术与卡片回答 | yy 的记忆只有 global/project 两域 + worklog；可加「仅自己、永不外传、不进记忆」的日记类数据域 |
| 用户安全 | 16+；举报 24 小时内处理、零容忍、删内容+封号；举报人匿名；拉黑即断；紧急情况走本地紧急服务 | yy 单用户/本地，不适用 |
| 免费与额度 | 完全免费、无内购、无广告；**Momo tokens** 是每周免费额度，不能买卖兑换，平台可改 | 与 yy 无关（yy 自备 API key） |
| 测试反馈奖励 | waitlist 页：每错 1 个任务 **$5**、每个 App bug **$2**、连续 7 天 +$5（至多 $30）、连续 30 天 +$30、邀请（首个报告通过后双方各 $10，最多 10 人）；$25 礼品卡起兑；仅**经确认**的发现才付；周上限 $150、总上限 $400；参与即须开 Help improve Momo | 若 yy 要做外部测试众包，可借「仅确认才付 + 上限/反刷 + 与同意条款绑定」；当前不立项 |

## §4 yy 现状 × Hey Momo 对照

yy 数字来自 `docs/generated/facts.md`（`commit.head a0fc645`：生产 477 文件 / 91,701 行、测试 357 文件 / 76,544 行、50 工具、1,570 Test 函数）；yy 能力来自 `README.md` 与 `internal/` 代码。

| # | 能力面 | Hey Momo（站点声明/前端） | yy（`031e4a7`） | 判定 / 差距 |
|---|---|---|---|---|
| 1 | 定位 | 消费级个人生活助理（日历/邮件/旅行/分账/电话）+ 社交层；iPhone/iPad/Mac + Web + Chrome 扩展 | Windows 桌面开发者 agent（coding / computer-use / 远程接管 Android） | **不同赛道**，不是竞品；只借机制 |
| 2 | 形态/平台 | iOS/iPadOS/macOS（App Store「Coming soon」）+ Web App（`/app`）+ Chrome 扩展 + 电话通道；13 种语言包（实测 chunk） | Windows 桌面（Go+MyGo）+ Android 遥控端 + `yy -p` headless + `yyrelay`；zh/en | yy 无 Web 版/浏览器扩展/iOS/macOS；yy 的目录与单 Go 更简单 |
| 3 | 账号与多用户 | 完整账号（Apple/Google/邮箱码）、朋友/圈子/群/版/举报/封禁/管理员 API（`/admin/people`、`/admin/invites`、`/admin/people/suspend`） | 单用户本地，无账号、无云端 | **不做**（yy 是本地优先单用户） |
| 4 | 审批 UX | **结构化动作卡**：发送/下单/日历/群消息卡，可改字段；改后 7 天回显；变更只存哈希；执行后给 outcome/summary/转录/录音 | 审批弹窗（`approvaldialog.go`）：允许/拒绝 + 本会话记住 + 始终允许 + 写文件 diff 预览（`approvalpreview.go`）+ 删除目标计数；`ask_user` 弹窗 | yy 在**命令级安全裁决**更强（能力位/红线/签名规则）；缺「**审批前可编辑目标参数**」「**结构化执行回执卡**」「**改动哈希审计**」 |
| 5 | 凭证与执行位置 | 三层分权 + 一次性卡号直通 + 敏感字段涂黑 + device token 只存 hash +「最后提交永远归用户」 | WebView2 6 工具直接驱动右面板（同一页面同一标签）+ 桌面 9 工具逐次审批 + OS 沙箱 + 12 类红线（112 条用例）和 SECRET_EXFIL | 差距大：yy 无「以你身份但涂黑敏感字段」的设备态规则、无一次性支付凭证、无浏览器扩展独立 tab、无 device token 模型 |
| 6 | 外部账号连接 | Google（Gmail/Calendar/Drive/Docs/Sheets/Slides，经 Composio）、Outlook、Slack、Notion、Todoist、GitHub、支付钱包；每产品可多账号、各有默认 | 无内置 OAuth 连接器；只能通过 MCP server / skill / bash CLI（如 `gh`） | yy 缺「内置连接器 + 每产品默认账号」；但对开发者用户，MCP/CLI 已能覆盖大半 |
| 7 | 记忆 | 自动记忆（人/关系/偏好/生日/城市/日期）+ Memory 页可编辑删除 + Diary 独立域（不进 memory 不外传）+ call memory 开关 + Help improve 整轮排除边界 | `~/.yy/memories/` Markdown（global/project 两域）+ 4 KB 索引 + `worklog` + `search_chats` 全词 AND；`/memory tidy`；明确不建向量库 | yy 缺「**记忆来源分域与不可变域**」「**自动从连接源抽取**」；yy 的原始记录+索引方向保留 |
| 8 | 多 Agent / 社交 | 朋友 Momo 互问、群 Momo、Momo-to-Momo 对话双方可读、intros 双向同意、只读忙闲；Momo Town（含 asks/follow-ups/Keep an eye out/answering first）**当前下线** | 无（单用户；`research`/`fanout` 只读子代理 + `orchestrator`） | 不借社交；可借「**Momo 代答只从白名单话术/卡片回答、永不替本人承诺**」这一约束写法（将来做多端/多人时有用） |
| 9 | 网络取数透明 | `/bot` 公开页：UA `HeyMomo/1.0 (+…/bot)`、单 IP、无 IPv6、读 robots、1 请求/页+≤3 重定向、≤2 并发/站、≤1 MB、15 s、headless 回退、遇拒即停、Wayback 回退、**Web Bot Auth Ed25519 签名 + 公钥目录** | `fetch_url` UA `yy/0.1 (desktop agent)`、512 KiB 上限、返回 6,000 字符截断、不读 robots；`library_add` UA `yy-library/0.1 (desktop agent)` 且遵守 robots.txt | **可借**：yy 缺公开的 bot 身份页、机器人签名、全链路 UA/限速披露；抓取限流也弱于 Hey Momo 的自述 |
| 10 | 语音 / 电话 | Whisper 系 STT（经 Microsoft，录音不存）；TTS/语音通话（OpenAI 语音模型）；**代打电话**（Twilio + Anthropic 决策 + +1 限定 20 通/天 + 录音披露） | `voice.go`：OpenAI 兼容 `stt.baseURL`、默认 `whisper-1`；无 TTS、无电话 | 电话不借（合规/地域）；本地 STT/TTS 可在后续评估 |
| 11 | 同意与数据治理 | AI 同意分类型、提现即停；Help improve 默认关、整轮排除敏感源；每日滥用审查；误答调查 180 天；账号删除即时生效（含 Composio 删除、token 撤销、备份 1 年过期） | 无遥测/无云端账号；本地数据由用户直接持有；红线拒绝 SECRET_EXFIL、配置防篡改 | yy 天然隐私更强；可借「**整轮排除**」的边界表达，供未来任何数据外发/评测功能引用 |
| 12 | 工程线索 | 闭源；公开前端 77 chunk / 13 语言包 / API 前缀含 `/auth/login`、`/onboarding`、`/connections`、`/agents`、`/beta`、`/quiz`、`/feedback`、`/team-feedback`、`/admin/*`；nginx 单机、无 Cloudflare | 开源 Go 单仓；`internal/archtest` 文档/预算门禁、golden eval、跨平台发布 | 无直接工程可比性；Hey Momo 是「小团队/独立开发者产品」的运营与隐私文档样板 |

## §5 可借项与不借项

### P0（与 yy 现有审批/浏览器/记忆直接相关，先出设计再写码）

1. **审批卡升级为「可编辑动作卡 + 回执卡」**：在现有 `approvaldialog.go` / `approvalpreview.go` 之上，对结构化动作（写文件、发消息/邮件、`ask_user`、未来浏览器提交）允许在批准前编辑目标参数；执行后给「结果/摘要/产物位置」回执；改动只记「字段 + 哈希后的新值」不存明文（对齐 yy 的哈希链审计 `internal/audit`）。
2. **给浏览器/桌面工具立「三层执行位置」规则**：明确哪些操作在沙箱/面板/用户身份下执行；统一「密码/卡/OTP 字段永不代填」「最后一次提交（checkout/pay/book）永远归用户」「敏感截图涂黑」「device token 只存 hash、可单方失效」——先把规则写进 `docs/2026-12-19-security.md` 与工具描述，再决定是否改代码。
3. **`fetch_url`/`library_add` 的 bot 透明化**：为 yy 写一个 `/bot` 等价说明（UA、限速、robots 策略、headless 回退、失败处理），`fetch_url` 也读 robots.txt 并加并发/体积/超时上限；可选 Web Bot Auth（Ed25519）签名与公钥目录。与上一份抓取审计（webxtract / crawl-site）结论互补。

### P1（评估后再定）

4. **记忆分域**：在现有 global/project + worklog 之外评估「只自己可见、永不进 memory、不外传」的日记/草稿域，以及「来源开关 + 碰到敏感源整轮排除」的采集边界（不引入向量库）。
5. **Ask-friend 类约束的可复用写法**：若 yy 未来做多端/多人或子代理对外发言，直接采用「只从白名单话术/卡片回答、永不替本人说是/承诺/付款/决定、回答带 AI 标识」三条。

### 不借（明确不做）

- **代打电话**（+1 限定、录音法规、Twilio/OpenAI 语音依赖、20 通/天限额）——与 yy 定位和合规面不符。
- **社交层/账号体系/支付代下单**（朋友/群/帖子/Momo Town/一次性卡支付）——yy 本地单用户，且涉及资金与平台责任。
- **每日模型审查、广告像素、测试付费奖励**——无云端用户数据，不适用。
- **闭源产品的实现细节推断**：不把隐私政策里的服务名当作已验证架构。

## §6 未验证项

1. 未注册/未登录 `/app`，未实测任何功能；全部产品能力来自公开页面文案、隐私政策/条款与公开 JS chunk 名称。
2. 未安装 iOS/iPadOS/macOS App（首页称 App Store「Coming soon」，waitlist 页称「closed for now」）。
3. 首页展示「Ask a friend's Momo / Time」，而隐私政策写 Momo Town（含 asks/follow-ups/intros/Keep an eye out/answering first）当前下线——**现状口径冲突**未验证哪边为准。
4. 未观看 1:23 宣传片（仅 HEAD 到 25,949,537 B `video/mp4`）。
5. 未核实第三方服务实际调用（Anthropic/Azure OpenAI/OpenAI/Gemini/Composio/Twilio/LiveKit/Resend/Stripe Link/Maps/Wikimedia/Internet Archive 均为政策自述）。
6. 未查 WHOIS/主体注册信息（站点只称「independent developer」，未披露公司名/地址）；未核实 `104.238.222.194` 的托管商。
7. 未验证 `/bot` 的 Web Bot Auth 实际签名与 `/.well-known/http-message-signatures-directory` 内容（只读了 `/bot` 文字）。
8. 未核实前端 `api` chunk 列出的 `/admin/*` 等接口权限与真实行为（未发任何认证/写请求）。

## §7 下一步（编号选一个，可连续做）

1. 出「审批卡可编辑 + 执行回执 + 改动哈希审计」设计文档（对齐 `internal/app/approvaldialog.go`、`internal/audit`），先评审不改码。
2. 给 `docs/2026-12-19-security.md` 增「三层执行位置与凭证隔离」章节（沙箱/面板/用户身份；密码·卡·OTP 永不代填；最后提交归用户；涂黑与 device token），并标出 yy 现有 9 个桌面工具/6 个浏览器工具的逐项裁决。
3. 出 `fetch_url`/`library_add` bot 透明化改造方案（robots 全链路、并发/体积/超时、`/bot` 说明页、可选 Web Bot Auth 签名）。
4. 评估 yy 记忆「日记/草稿」不可变域与「来源开关 + 整轮排除」的落点（不引入向量库）。
5. 把 Hey Momo 与上一份 alma 报告的可借项合并成一份 P0/P1 清单（审批可编辑卡、三层执行位置、Chrome Relay、bot 透明化、skill bundle），给出优先级与依赖。
