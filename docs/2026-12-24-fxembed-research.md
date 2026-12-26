# FxEmbed 调研报告：它是什么、yy 怎么用

- 日期：2026-12-24
- 调研对象：`D:\github\FxEmbed`（origin `https://github.com/FxEmbed/FxEmbed.git`，本地 HEAD `7c3132df`，2026-12-24 拉取状态）
- yy 基线：`HEAD d880fad`（工作树有另一并行会话未提交改动：`internal/policy/network.go`、`internal/runtime/tools.go` 等 18 个文件；本报告未触碰）
- 证据等级：**实测**（本机命令/探针原始输出）、**代码审读**（给出 file:line）、**文档**（上游文档声明，未复核）、**推算**（估算，未实测）

## §0 结论（先看这张表）

| # | 问题 | 结论 | 证据等级 |
|---|---|---|---|
| 1 | FxEmbed 是什么 | 一个 MIT 许可的 TypeScript / Cloudflare Worker 项目（Hono + zod-openapi + i18next），做「社交帖子富嵌入 + 公开 JSON API」：FxTwitter（X）、FxBluesky、以及 TikTok / Instagram / Threads / Mastodon provider；GitHub 6,522★ / 352 fork / 活跃（2026-12-24 仍有提交） | 文档 + 实测（GitHub API） |
| 2 | 能不能直接当 yy 的库/组件 | **不能直接嵌入**：它是 TS + workerd 运行时（Dockerfile 用 `node:26.15.0-bookworm-slim` 跑 `npx wrangler dev --local`），不是普通 Node 包，也不是 Go；yy 是 Go 桌面单二进制 | 代码审读 |
| 3 | 对 yy 真正有用的入口 | 只有两处：① 公共 **FxTwitter API v2**（`https://api.fxtwitter.com/2/status/{id}`，必须带 `User-Agent`）；② 同形状的 FxBluesky（`https://api.fxbsky.app/2/...`）。embed 域（`fxtwitter.com`）对 yy 的 UA 只会 302 回 x.com，**没用** | 实测 |
| 4 | yy 现状 | x.com 链接走 `fetch_url` 只得到 **1 个字符 `X`**；直接把 `api.fxtwitter.com` 丢给 `fetch_url` 会被压成单行 JSON 并在 **6,000 字符**截断；`internal/` 里**零处** X/Twitter/Bluesky 特化代码；但 `tweets/` 下已有 4 条手工用 `api.fxtwitter.com` 抓的存档，说明需求真实存在 | 实测 + 代码审读 |
| 5 | 推荐怎么用 | **S1：在 `fetch_url`（阶段 B1）和 `library_add`（B2）里加「URL 识别 → 请求 FxTwitter v2 → 渲染成 Markdown 摘要」**，约 250–350 行 Go + 250–350 行测试，不新增工具、不动工具面与提示词预算；API 地址用环境变量可覆盖（仿 `YY_SEARCH_ENDPOINT`），默认关闭或显式开启 | 推算 + 代码审读 |
| 6 | 不要做什么 | ① 不要自托管 FxEmbed 给桌面版分发（Node/workerd + 需自备 X 账号 cookie 才拿满能力）；② 不要新增 `x_status` 工具（改 49 工具 golden + schema/预算，收益小于成本）；③ 不要把 `/2/search`、`/2/profile/{handle}/statuses` 当稳定数据源（前者实测 503，后者间歇 500） | 实测 + 推算 |

**确认没问题的部分**：`internal/prompt` 预算测试当前实测 PASS（`TestDefaultInstructionsBudget` / `TestUnsafeInstructionsBudget`）；`fetch_url` 现成的 TLS 回落（`internal/webclient`）、重定向守卫（`internal/runtime/tools.go:226`）、审批分级（`internal/approval/risk.go:47` Medium）都可直接复用；本机**不走代理也能直连** `api.fxtwitter.com`（200，2.2–6.4 s）；许可证 MIT 宽松。

---

## §1 仓库速览

| 项 | 值 | 证据等级 |
|---|---|---|
| 定位 | Home of FxTwitter / FixupX / FxBluesky：给 Discord/Telegram 等聊天平台生成社交帖子嵌入（视频、投票、引用、翻译等），并暴露公开 API | 文档（README） |
| 许可 | MIT（`LICENSE.md`） | 代码审读 |
| 语言/规模 | TypeScript；GitHub API：6,522★、352 fork、105 open issues、仓库 24,101 KB，`pushed_at 2026-12-24T03:26:42Z` | 实测 |
| 本地 HEAD | `7c3132df Update dependency wrangler to ^4.174.0 (#2889)`（最近提交几乎全是 renovate 依赖升级） | 实测 |
| 核心依赖 | `hono`、`@hono/zod-openapi`、`zod`、`i18next`、`@fxembed/atmosphere`（monorepo 包） | 代码审读（`package.json`） |
| 目录 | `src/realms/{api,twitter,bluesky,bluesky-api,tiktok,instagram,atmosphere}`、`src/embed/`、`src/render/`、`src/helpers/`、`packages/atmosphere/src/{providers,transports,cache,relay}` | 代码审读 |
| 运行形态 | Cloudflare Worker，按 `Host` 头分 realm（`src/worker.ts`）；本地/容器用 `wrangler dev --local`（workerd） | 代码审读（`Dockerfile`、`wrangler.example.toml`） |
| 域名表 | X：`fxtwitter.com,fixupx.com,twittpr.com`；Bluesky：`fxbsky.app`；TikTok：`dxtiktok.com` 等；Instagram：`67instagram.com`；API：`api.fxtwitter.com`、`api.fxbsky.app`、`api.atmosphere.tools`；（`.env.example`） | 代码审读 |
| X 数据怎么取 | guest token（`guest/activate.json`）+ GraphQL 查询编排（`packages/atmosphere/src/providers/twitter/graphql/` 5 个文件），带 `x-client-transaction-id` 生成器（`proxy/transaction/transaction.ts` 25,583 B）；可选账号 cookie 池 `credentials.json`（`twitter.accounts[].authToken/csrfToken`）提高限额与 NSFW | 代码审读 + 文档 |
| 缓存 | Worker 侧缓存**原始上游 JSON**；`status` TTL 60 s、`user` 5 min、`timeline` 30 s、`trends` 5 min 等（`packages/atmosphere/src/providers/twitter/cache-policy.ts`） | 代码审读 |

**对 yy 的含义**：FxEmbed 自己解决的是「X 的 guest token / GraphQL / transaction-id / 多账号轮换」这些最容易腐烂的活，而且它已经在持续维护；yy 重写这层不划算，直接消费它的 HTTP JSON 最省。

---

## §2 公开 API v2 能力面

### 2.1 端点

| 端点（`api.fxtwitter.com`） | 用途 | 本机实测 |
|---|---|---|
| `/2/status/{id}` | 单帖（`?lang=zh-cn` 带翻译、`?captions=1` 带字幕、`?about_account=1` 带账号元数据） | 200，7,778 B |
| `/2/thread/{id}` | 线程 | 200，12,980 B |
| `/2/conversation/{id}` | 会话/回复（`ranking_mode=likes\|recency\|relevance`） | 200，58,840 B |
| `/2/profile/{handle}` | 资料 | 200，785 B |
| `/2/profile/{handle}/statuses` | 时间线 | **间歇 500**（见 §3.3） |
| `/2/profile/{handle}/{articles,media,followers,following}` | 长文/媒体/关系 | 未测 |
| `/2/status/{id}/{reposts,quotes}` | 转帖/引用列表 | 未测 |
| `/2/search`、`/2/search/users`、`/2/typeahead`、`/2/trends` | 搜索/联想/趋势 | `search` **503**；`trends` 200 |
| `/status/{id}`（v1 legacy） | 单帖旧格式 `{code,message,tweet}` | 200，6,316 B |
| `/2/openapi.json` | OpenAPI 3.0 规范（FxTwitter / FxBluesky 都有） | 未拉取 |
| FxBluesky `api.fxbsky.app` | `/2/status/{handle}/{rkey}`、`/2/thread/...`、`/2/profile/{handle}` 等同形状 | profile 200（924 B）；帖子端点未用真实 rkey 实测 |
| Atmosphere `api.atmosphere.tools` | `/2/twitter/*`、`/2/bluesky/*` 转发 + `/2/instagram/*`、TikTok 等 | `/2/twitter/status/...` 实测 **404**（路由形态与预期不符，见 §8） |

（端点清单来源：`src/realms/api/routes.ts`、`src/realms/api/router.ts:78-110`、`src/realms/bluesky-api/routes.ts`、`src/realms/atmosphere/router.ts`）

### 2.2 约束

| 约束 | 内容 | 证据等级 |
|---|---|---|
| User-Agent | 必须带；不带返回 **401**，错误 JSON 明确要求「descriptive User-Agent」。yy 现有 UA `yy/0.1 (desktop agent)` 规格合规 | 实测（`router.ts:52-63`） |
| 限流 | 文档称 v2 **1000 请求/分钟/IP**（16.7 rps），未实测压测 | 文档（`docs/.../api/introduction.mdx:69`） |
| 错误约定 | 响应体总有 `code` 镜像 HTTP 状态；错误形态 `{code,message}` 或 `{status:null,thread:null,author:null,code:404}`；v2 非数字 id 直接 400 | 实测 |
| 内容缓存 | 上游原始数据 Worker 端缓存（status 60 s），二次请求更快 | 代码审读 |

### 2.3 实测到的数据结构（`/2/status/2134319194766455119` 等）

```
顶层: status, thread, author, code
status: type,url,id,text,raw_text,author,replies,reposts,likes,bookmarks,quotes,
        embed_card,created_at,created_timestamp,possibly_sensitive,views,
        is_note_tweet,community_note,lang,replying_to,media,provider,reposted_by
        + article（长文推文）, quote（引用嵌套）, translation（?lang= 时）
media:  all[] / photos[] / videos[]：type,url,thumbnail_url,duration,width,height,format,
        formats[]（m3u8 + 4 档 mp4: 320/480/720/1080，含 bitrate/codec）
```

| 场景 | 实测结果 | 证据等级 |
|---|---|---|
| 长文推文（X Article，`2133821323004760171`） | `status.text` 只是 `https://x.com/i/article/...` 链接，但 `status.article` 带完整正文：`title` 25 字符、`content.blocks` **24 块、文本合计 13,769 字符**；整包 25,879 B | 实测 |
| note tweet（`2135760240000065616`） | `is_note_tweet=true`，`text` 3,984 字符完整返回；视频 `formats` 5 项（4 个 mp4 + 1 个 m3u8），`duration=15.975`、`1080x1080`，主 URL 在 `video.twimg.com` | 实测 |
| 多图（8 图，`2134319194766455119`） | `media.all` 8 张 `pbs.twimg.com/media/...jpg?name=orig`，`3840x2160`，另有 `mosaic.fxtwitter.com` 拼图链接 | 实测 |
| 翻译 | `?lang=zh-cn`：200，7,911 B，3.60 s，`translation={text:"多智能体架构…",source_lang:"en",target_lang:"zh-cn",provider:"grok"}` | 实测 |
| 引用推文（`2135805341401329983`） | 200，4,393 B，`status.quote` 存在，`embed_card=summary_large_image` | 实测 |

---

## §3 本机实测

环境：Windows 10 zh-CN，本机有系统代理环境变量 `HTTP(S)_PROXY=http://127.0.0.1:10808`；**直连与走代理都能访问** `api.fxtwitter.com`（Cloudflare，解析到 104.21.87.14 / 172.67.139.37）。

### 3.1 yy 的 `fetch_url` 真实行为（走 `runtime.FetchText`）

在 `internal/runtime` 临时加了一个探针测试（调 `FetchText`，输出字符数/耗时/是否截断；**跑完已用回收站删除，`git status` 确认无残留**）：

| 输入 URL | 耗时 | 返回字符数 | 结果 | 证据等级 |
|---|---|---|---|---|
| `https://x.com/cu30rry_/status/2134621085224095788` | 4.03 s | **1** | 内容就是 `X`（JS 壳，HTMLText 丢光） | 实测 |
| `https://fxtwitter.com/i/status/2134621085224095788`（yy UA） | 4.97 s | **1** | 302 回 x.com → 同上 `X` | 实测 |
| `https://api.fxtwitter.com/2/status/2134621085224095788` | 7.75 s | 6,015 | `…(truncated)`，JSON 被 `strings.Fields` 压成单行，**6,000 字符截断** | 实测 |
| `https://api.fxtwitter.com/2/status/2133821323004760171`（Article） | 1.17 s（缓存命中） | 6,015 | 同上，Article 正文完全没进来 | 实测 |

对照源码：`internal/runtime/tools.go:254-300`（UA `yy/0.1 (desktop agent)`、20 s 超时、512 KB 读入上限、HTML 判定、`strings.Join(strings.Fields(text), " ")`、`limit = 6000` 截断）。这与既有文档 `docs/_archive/implemented/2026-12-22-crawl-site-test.md` §10（`x.com` 纯 HTTP 只得 `X`，正文靠第三方 fxtwitter）一致。

### 3.2 上游 API 侧测量（curl，2026-12-24）

| 测试 | 结果 | 证据等级 |
|---|---|---|
| 延迟 `/2/status/2134319194766455119`，直连 ×5 | min **2.19** / median **2.45** / max **6.44** s（6.44, 2.38, 3.05, 2.45, 2.19） | 实测 |
| 同 URL，走系统代理 ×5 | min **2.17** / median **4.00** / max **4.94** s | 实测 |
| x.com 原页（对比） | 200，17,112 B（服务端渲染的 JS 壳，无正文） | 实测 |
| `fxtwitter.com/i/status/{id}` + `Discordbot/2.0` UA | 200，HTML 3,294 B（embed 页） | 实测 |
| 同 URL + 浏览器 UA | **302 → x.com** | 实测 |
| 无 `User-Agent` 头 | **401** `{"error":"You must identify yourself with a User-Agent header..."}` | 实测 |
| 非数字 id（`/2/status/abc`） | 400 `id: tweet ID must be a numeric snowflake` | 实测 |
| 不存在的大 id（`.../2/status/9999999999999999999`） | 404 `{"status":null,"thread":null,"author":null,"code":404}` | 实测 |
| 媒体域 `pbs.twimg.com`（range 0-0） | 200/206，直连 3.4 s，走代理 HEAD 6.7 s | 实测 |
| 媒体域 `video.twimg.com`（range 0-0） | 206，走代理 14.2 s（冷连接，偏慢） | 实测 |

### 3.3 实测到的不稳定/不可用项

| 项 | 现象 | 证据等级 |
|---|---|---|
| `/2/search?q=agent&count=2` | **503** `{"code":503,"message":"X/Twitter search is unavailable due to current API limitations."}`；源码里由 `Experiment.TWITTER_SEARCH` 开关短路（`src/realms/api/routes/twitter.ts:45-54`），`/2/search` 与引用列表同受控 | 实测 + 代码审读 |
| `/2/profile/{handle}/statuses` | 同一时段 4 连败：SpaceX、nasa、elonmusk 各 500（61 B `{code:500,results:[],cursor:{...}}`）；稍后 elonmusk 又 200 返回 98,663 B（5 条，含嵌套 quote/视频）——**间歇性 500**，不宜当稳定源 | 实测 |
| `api.fixupx.com` | 两次 `schannel: failed to receive handshake`（curl 退出码 35）；`fixupx.com` 是 FxEmbed 的 X 域名别名，其 API 域不等于 api.fxtwitter.com | 实测 |
| `api.atmosphere.tools/2/twitter/status/{id}` | 404 `{"code":404,"message":"Not found"}`（按源码应转发到 `/2/twitter/*`；未继续排查是部署差异还是路径要求） | 实测 |

---

## §4 yy 现状 × FxEmbed 差距表

| 能力 | yy 现状（file:line） | 证据等级 | FxEmbed 能否补 | 补法 |
|---|---|---|---|---|
| 读 X 单帖正文 | `fetch_url` → 1 字符 `X`（`internal/runtime/tools.go:254-300`，本轮探针 + `docs/_archive/implemented/2026-12-22-crawl-site-test.md` §10） | 实测 | ✅ `/2/status/{id}` | S1 改写 + 摘要 |
| 读 X 长文（Article） | 同上不可用 | 实测 | ✅ `status.article.content.blocks`（24 块/13,769 字） | 摘要里拼出正文 |
| 读 X 线程/会话 | 无 | 代码审读（`internal/` rg `twitter\|x.com\|fxtwitter\|bsky` 仅 0 命中 Go 文件） | ✅ `/2/thread`（12,980 B）、`/2/conversation`（58,840 B） | 可选：URL 是帖链时先取 thread |
| 读 X 媒体（图/视频） | `fetch_url` 只回文本；`browser_screenshot` 仅右面板 | 代码审读 | ✅ `media.all[].url` / `videos[].formats[]` 直链（pbs/video.twimg.com 可下但慢：3.4 s / 14.2 s） | 摘要里列 URL，下载按需 |
| 推文翻译 | 无 | 代码审读 | ✅ `?lang=zh-cn`（`provider:"grok"`，仅部分帖有） | 摘要参数开关 |
| `library_add` 归档 X 链接 | JSON 当文本存；X 页面会落 `"[no readable text: the page may be a JavaScript app or need a login]"`（`internal/library/fetch.go:286-293`） | 代码审读 | ✅ 同一摘要文本可直接入库 | B2 复用 S1 |
| 搜索结果里的 X 链接 | `web_search` 走 DDG HTML（`internal/runtime/search.go`）可返回 URL，但点进去是 `X` | 实测 + 代码审读 | ✅ 同 S1 | S1 自动受益 |
| 已有手工兜底 | `tweets/` 下 4 条推文 md + 图片；`tweets/2134621085224095788/2134621085224095788.md:8` 写明「正文经第三方 `api.fxtwitter.com/status/...` 取得」 | 实测（读文件） | — | 说明该需求已被人工验证 |
| 工具面 | `fetch_url` / `web_search` 在 core 组，受 `tools.web` 开关（`internal/toolsurface/groups.go:52,140`）；新增工具要改 49 工具 golden（`internal/prompt/prompt_test.go:64`）、schema 预算（`internal/app/tools_schema_test.go:17`） | 代码审读 | — | **不新增工具**，走 S1 |
| 审批/风险 | `fetch_url` 属 Medium（`internal/approval/risk.go:47`） | 代码审读 | — | 复用 |
| 域名策略 | `policy.NetworkHosts` 只取参数里的 URL host（`internal/policy/network.go:30-36`）；`checkFetchRedirect` 对跨 host 跳转查 `guard.DecideHost`（`internal/runtime/tools.go:226-250`） | 代码审读 | ⚠️ 需注意 | 改写后真实 host 变成 `api.fxtwitter.com`：必须**同时**对 API host 过域名规则，审批文案显示真实目标 |
| 环境变量可覆盖先例 | `YY_SEARCH_ENDPOINT`（`internal/runtime/search.go:30-36`） | 代码审读 | — | 仿照做 `YY_FXEMBED_API`（默认 `https://api.fxtwitter.com`） |
| 提示词 | `internal/prompt/yy.md` 15 行无社媒说明；预算测试 1700 字符（`prompt_test.go:34,155`），本轮实测两个预算测试 PASS | 实测 | — | S1 不需要加提示词；必要时用 skill |

---

## §5 接入方案对比

| 方案 | 做法 | 改动量 | 优点 | 缺点 | 建议 |
|---|---|---|---|---|---|
| **S0 零代码提示/技能** | 在 skill 或用户指引里写「遇到 x.com/bsky 链接，改请求 `https://api.fxtwitter.com/2/status/<id>`」 | 0 行 Go | 当天可用；不改任何门禁 | 模型要自己拆 id、自己读单行 JSON；`fetch_url` 仍 6,000 字符截断（实测 6,015），Article 正文进不来；长 URL/多图/视频档位会丢字段 | 只作应急，不作终态 |
| **S1 fetch_url/library_add 改写 + 摘要**（推荐） | 新包 `internal/fxembed`：① URL 识别（`x.com`/`twitter.com`/`mobile.twitter.com`/`fxtwitter.com`/`fixupx.com`/`twittpr.com` 的 `/<user>/status/<id>`、`/i/status/<id>`、`/status/<id>`，id 必须纯数字）② 请求 `{YY_FXEMBED_API:-https://api.fxtwitter.com}/2/status/<id>`（UA 用现有 `yy/0.1 (desktop agent)`，复用 `webclient.New(20s, redirect)`）③ 渲染 ≤6,000 字符 Markdown：作者/时间/互动数/正文/引用/媒体 URL/Article 正文（截断）/可选翻译 ④ `runtime.FetchText` 与 `library/fetcher.page` 在发请求前调用（失败回退原 URL） | 生产 250–350 行 + 测试 250–350 行（推算）；不改工具数、不改 prompt | 一处实现两处受益；结构化字段直接给模型；X 链接不再返回 `X`；可归档 | 需要处理：改写后 host 的域名规则双校验、审批显示真实 URL、JSON→Markdown 的截断策略、错误码映射（400/401/404/500/503）、超时与回退 | **做**，分 B1（fetch_url）/ B2（library_add）两步 |
| **S2 新增工具 `x_status`** | 走 toolsurface 新增核心工具（如 `x_post`，参数 url） | 中：工具面 groups/order、`prompt_test.go:64` 49 工具 pin、`tools_schema_test.go` 预算、settings/docs facts | 语义显式、审批分类可独立设 | 改 golden/提示词/schema 四处预算；模型仍可能先调 `fetch_url`；`fetch_url` 拿到 X 链接依然坏 | 不做；除非 S1 的「隐式改写」被产品明确否决 |
| **S3 自建 FxEmbed** | `docker compose up -d --build`（`node:26.15.0-bookworm-slim` + `wrangler dev --local`，端口 8787，按 `Host` 头分 realm），或部署到自己的 Cloudflare Workers；配 `credentials.json` 的 X 账号 cookie 提高限额 | 大：桌面版多一个 Node/workerd 运行时依赖（镜像数百 MB 级，推算），需 Docker；要维护自己的 X cookie | 隐私可控、可调限流、可改域名/品牌 | 桌面单用户场景不划算；X cookie 会失效需运维；无 Docker 的 Windows 用户装不了 | 不做默认；保留 `YY_FXEMBED_API` 指向自建/镜像的口子（高级用户可选） |
| **S4 右面板 `browser_*`** | 用现有 6 个浏览器工具开 x.com 让其渲染 | 0 | 有 JS 渲染，真实浏览器行为 | 依赖右面板与页面登录态/反爬；慢；输出非结构化；未实测 | 不作默认路径；可留给「必须看回复区/交互」的场景 |

---

## §6 推荐落地细节（S1）

### 6.1 URL 识别规则

| 输入形态 | 解析结果 | 备注 |
|---|---|---|
| `https://x.com/<user>/status/<id>[/photo/1\|/video/1\|?s=20]` | X 帖 id | 忽略 query/fragment，取第一段 `status` 后纯数字 |
| `https://twitter.com/<user>/status/<id>`、`mobile.twitter.com` | 同上 | 仅 https（yy 禁非回环明文 http） |
| `https://x.com/i/status/<id>`、`https://x.com/i/web/status/<id>` | 同上 | `i/web` 常见于分享链接 |
| `https://fxtwitter.com/...`、`fixupx.com/...`、`twittpr.com/...` | 同上 | 用户从别处复制来的已改写链接 |
| 其他 host / 非数字 id / 含 userinfo 或 `x.com.evil.com` | 不改写，走原逻辑 | 防止改写引入 SSRF 面 |

Bluesky（阶段 C）：`https://bsky.app/profile/<handle>/post/<rkey>` → `https://api.fxbsky.app/2/status/<handle>/<rkey>`（端点按 `src/realms/bluesky-api/routes.ts:40` 定义，**未实测真实 rkey**）。

### 6.2 摘要应包含（按模型可读性排序）

1. 标题行：`@screen_name（name）· 2026-12-19 16:05 UTC · 来源 URL`
2. 互动数：浏览/赞/转/评/藏/引用
3. 正文：`status.text`（Article 帖则拼 `article.title` + `blocks[].text`；note tweet 直接全文）
4. 引用推文：`status.quote` 的作者+正文（一层）
5. 媒体：`media.all[]` 逐条 `type url[, WxH, 时长s]`；视频列出最好的 mp4 与 m3u8
6. 翻译：仅当调用带 `?lang=`（由配置/工具参数决定），`translation.text`
7. 截断：保持现有 6,000 字符上限，但截断前优先保证正文完整、媒体放后

### 6.3 必做的安全与治理动作（按 yy 既有约定）

| 动作 | 说明 | 依据 |
|---|---|---|
| 双 host 校验 | 用户给 `x.com/...`，实际连 `api.fxtwitter.com`：改写后把 API host 交给同一条 `guard.DecideHost` / `policy` 域名规则判定，被拒则回退原 URL 或直接报错 | `internal/policy/network.go:30-36`、`internal/runtime/tools.go:226-250` |
| 审批透明 | `describe_call` / 审批卡片应显示真实请求的 API URL（含 query），不能只显示用户原 URL | `internal/app/describe_call.go`（现有直链描述） |
| 开关与默认 | 建议默认开启（`fetch_url` 已 Medium 审批）；若要保守可加 `YY_FXEMBED=0/1`，未设时按保守策略 | 用户偏好「先落文档再决定动不动代码」 |
| 可替换端点 | `YY_FXEMBED_API` 指向自建/镜像；解析失败或非 2xx 记日志并回退原抓取 | 仿 `YY_SEARCH_ENDPOINT`（`runtime/search.go:30-36`） |
| 第三方声明 | 设置页/文档写明：阅读 X/Bluesky 链接会把该链接发往 `api.fxtwitter.com`（Cloudflare），该服务仅做匿名 UA 统计（上游文档声明） | 文档（`faq.mdx:47`） |
| 测试与门禁 | table-driven 单测覆盖 §6.1 各 URL 形态、§2.2/3.3 各错误码、Article/视频/多图/翻译/截断；真实网络只做手测脚本，不进 CI | 仓库既定约定 |

### 6.4 估算改动量（推算，未实施）

| 文件 | 内容 | 行数（推算） |
|---|---|---|
| `internal/fxembed/fxembed.go` | URL 解析、API 客户端、结构体、错误映射 | 150–220 |
| `internal/fxembed/format.go` | JSON→Markdown 摘要与截断 | 100–150 |
| `internal/fxembed/fxembed_test.go` | httptest 假服务 + 表驱动 | 250–350 |
| `internal/runtime/tools.go` | `FetchText` 前置 hook（约 10–15 行） | 10–15 |
| `internal/library/fetch.go` | `page()` 前置 hook（约 10–15 行） | 10–15 |

---

## §7 风险与边界

| 风险 | 说明 | 缓解 | 证据等级 |
|---|---|---|---|
| 公共实例是志愿者服务 | 6.5k★ 的 MIT 项目，2026-12-24 仍活跃，但无 SLA；停服/改路径/收紧 UA 会影响 yy | 开关 + 失败回退原抓取 + `YY_FXEMBED_API` 可换 | 实测（活跃度）+ 推算 |
| 能力缺口 | `/2/search` 503；`profile statuses` 间歇 500；`fixupx` API 域 TLS 失败；Atmosphere 路由 404 | 只承诺「按 URL 取单帖/线程/资料」，不承诺搜索/时间线 | 实测 |
| 翻译不稳 | `translation` 仅部分帖返回（provider `grok`） | 视为可选字段，不承诺必出 | 实测 |
| 隐私 | 用户看的链接会到第三方 API | 文档明示 + 开关 + 可自建 | 文档 |
| X 条款灰区 | FxEmbed 用 X 公开 GraphQL/访客令牌并带 transaction 生成（`proxy/transaction/`）；yy 只是 API 客户端 | 功能说明注明数据来自 FxEmbed，不内置 X 登录 | 代码审读 |
| 媒体下载慢 | 实测 `pbs` 3.4–6.7 s，`video` 14.2 s（冷连接） | 摘要只给 URL，不自动下媒体 | 实测 |
| 并发会话污染 | 调研期间另一会话在改 `internal/policy/network.go`、`internal/runtime/tools.go` 等 18 文件；行号以当前工作树为准 | 实施前重新 `git status` / `git diff` 核实 | 实测 |
| 上游类型漂移 | v2 字段可能增减（`socialproof`、`article` 为较新能力） | Go 结构体用 `json:"..."` 容错，缺失字段不报错 | 代码审读 |

---

## §8 未验证项

1. **限流**：`1000 请求/分钟/IP` 仅为上游文档声明，未做压测，也未触发过 429。
2. **FxBluesky 帖子端点**：只用 `api.fxbsky.app/2/profile/bsky.app` 测到 200（924 B）；`/2/status/{handle}/{rkey}` 未用真实 rkey 实测；bsky.app URL→API 的映射未验证。
3. **TikTok / Instagram / Threads / Mastodon**：只读了源码路由表与 AGENTS 说明；本机 `api.atmosphere.tools/2/twitter/status/...` 返回 404，未继续确认 Atmosphere 主机正确路径与可用性。
4. **自托管**：未装 Node 26 / Docker，未起 `wrangler dev --local`，未验证 `docker compose up` 与本机延迟。
5. **`library_add` 实际落盘 X URL**：仅按 `internal/library/fetch.go:286-293` 代码审读推断会存成 `"[no readable text...]"`，未跑 `library_add` 实测。
6. **`browser_*` 打开 x.com**：未测右面板 WebView 对 x.com 的渲染与登录墙表现。
7. **FxEmbed 是否保存请求内容**：仅据其 FAQ 文档（只做匿名 UA 统计）；未审计 Worker 日志/分析埋点代码。

---

## §9 下一步（回复数字即可继续）

1. **实施 S1-B1（最小代码）**：新建 `internal/fxembed`（URL 解析 + v2 客户端 + Markdown 摘要）并接入 `runtime.FetchText`，带 `YY_FXEMBED_API`、双 host 策略校验、表驱动单测；跑 `go test ./internal/fxembed ./internal/runtime ./internal/archtest -run TestDocs -count=1`。
2. **先零代码验证**：写一份 skill/使用指引（X/Bluesky 链接改请求 `api.fxtwitter.com/2/status/<id>`），用一个真实推文和一篇 Article 走一遍 `fetch_url`，看模型能否稳定自助取到正文，再决定是否写 B1。
3. **实施 S1-B2（library_add 复用）**：让 `library_add` 把 X/Bluesky 链接按同一摘要入库，输出格式对齐 `tweets/` 下现有手工存档（标题/作者/时间/互动/来源/抓取方式/原文）。
4. **补 Bluesky 实测**：取 1 条真实 `bsky.app/profile/<handle>/post/<rkey>`，实测 `api.fxbsky.app/2/status/<handle>/<rkey>` 的字段与延迟，确认后再把 Bluesky 纳入映射表。
5. **自建评估（可选）**：Docker 起 FxEmbed 本地实例，配测试用 X cookie，对比公共实例的延迟、成功率与资源占用，再决定是否把「高级选项：自建 FxEmbed」写进设置文档。
