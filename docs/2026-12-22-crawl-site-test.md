# 资料库抓取抽测：5 个真实站点与失败模式

> 日期 2026-12-22 ｜ 基线 `a743dc4` ｜ 对象：`internal/library` 的 `AddURL`（= `library_add` 的工具内核）与 `runtime.FetchText`（= `fetch_url`）。探针测试已删除，`git status` 无残留。

## §0 结论

**5 个站点里 1 个纯 SPA 正文为空、1 个因 Go 默认后量子 TLS 握手超时抓不到、其余 3 个能抓到正文但噪音与重复条目明显；测出两个需要先修的库缺陷（按 URL 去重失效、TLS 兼容）。**

| # | 站点 | 默认结果 | 判定 | 主要失败模式 |
|---|---|---|---|---|
| 1 | workbuddy.cn/docs | 0 行 / 0 字符，title 正常 | ❌ 失败 | **SPA（VitePress）**：3.8 KB 壳 + 5 个 script，正文靠 JS |
| 2 | docs.qwenwork.ai/getting-started/general-settings | 145 行 / 4,253 字符 | ⚠️ 可用但噪音大 | 正文仅 34/145 行（23%）；depth 1 先去抓 `llms.txt`（63,883 字符） |
| 3 | playwright.net.cn/agent-cli/introduction | 默认 `TLS handshake timeout`（10.06 s） | ❌ 默认失败，绕过后 ✅ | **Go 1.27 默认 ClientHello 带 X25519MLKEM768**；`GODEBUG=tlsmlkem=0` 后 338 ms、141 行 / 2,710 字符 |
| 4 | claude.com/resources/articles/skills-over-mcp-tasks-and-more | 388 行 / 11,470 字符 | ⚠️ 正文在、噪音大 | 正文约 175/389 行（45%）；depth 1 抓成首页/产品页；**同 URL 二次抓取重复入库**（388 与 406 行两条） |
| 5 | www.ad.siemens.com.cn/club/bbs/ | 603 行 / 5,855 字符 | ⚠️ 正文在、噪音大 | 论坛帖列表在 224–401 行，其余导航/页脚/隐藏弹层；**同 URL 重复入库**；`aixiaoxi/` 0 行条目也入库 |

## §1 逐站实测

方法：curl 与 curl -o / `library.AddURL`（默认深度 0）各抓一次；随后用同一 store 再跑 `Depth:1, MaxPages:3, Delay:1s`；curl 用 `-A "yy-library/0.1 (desktop agent)"`。

| 站点 | curl（状态 / 字节 / 耗时） | AddURL D0（耗时 / 行数 / 字符） | D1（页数 / 新条目） |
|---|---|---|---|
| workbuddy.cn/docs | 200 / 4,042 B / 0.33 s，落到 `/docs/` | 0.27 s / 0 行 / 0 | 1 页 / 0（无链接可跟，根页面仍因字节变了重复入库成第 2 条） |
| docs.qwenwork.ai 设置页 | 200 / 219,535 B / 8.78 s | 2.52 s / 145 行 / 4,253 | 3 页 / `llms.txt`（342 行）+ `product-introduction`（139 行）；根命中已有（new=false） |
| playwright.net.cn CLI 页 | 200 / 52,759 B / 2.73 s（后续 0.6–0.7 s） | ❌ 10.06 s TLS 握手超时；`tlsmlkem=0` 下 0.34 s / 141 行 / 2,710 | 默认失败；绕过 TLS 后未再跑 D1 |
| claude.com 长文 | 200 / 504,453 B / 7.83 s | 2.4–3.1 s / 388 行 / 11,470 | 3 页：根重复 1 条（406 行）+ 首页 401 行 + `product/overview` 720 行 |
| ad.siemens.com.cn/club/bbs/ | 200 / 247,577 B / 13.03 s | 0.27–0.96 s / 603 行 / 5,855 | 3 页：根重复 1 条（603 行）+ `home/` 336 行 + `aixiaoxi/` **0 行** |

正文分布（逐行检查）：

- **qwenwork**：正文第 55–88 行（34 行），前后是文档索引提示、顶部导航（第 1–54 行）、页内目录（89–102 行）与侧栏目录树（103–145 行）。
- **playwright**：正文第 37–110 行（74 行），顶部 36 行是跳转/文档/语言/版本切换，尾部 31 行是目录与 Microsoft 页脚。
- **claude**：正文从第 98 行的面包屑/标题开始，相关推荐延续到约 273 行；274 行起是法务/页脚（共 389 行）。
- **siemens**：论坛内容区约 224–401 行（`帖子` 命中 23 次），其余为热门搜索/入口条/页脚/“页面不存在”隐藏弹层与调查弹窗文案（582–603 行）。

## §2 失败模式（可复现证据）

### F1（高）同 URL 二次抓取重复入库

`store()` 只按 `sha256(raw)` 判重，`origin` 不参与。动态页第二次抓到的 HTML 即使只差一个 nonce/推荐位，也会得到新 id、新条目：

| 站点 | 第一次 | 第二次（同 URL） | 结果 |
|---|---|---|---|
| claude 长文 | 388 行 / 11,470 字符 | 406 行 / 12,161 字符 | 两条同 `origin` 条目 |
| siemens 论坛 | 603 行 / 5,855 字符 | 603 行 / 5,858 字符 | 两条同 `origin` 条目 |
| workbuddy | 0 行（壳 A） | 0 行（壳 B） | 两条 0 行条目 |

qwenwork 两次字节一致（new=false），说明去重逻辑本身能命中，问题是“按内容而非按 URL”。对资料库这是直接的重复噪音：同一页面检索出两条 `lib:`。

### F2（高）Go 默认 TLS 在部分站点握手超时（影响 `fetch_url`）

- 现象：`playwright.net.cn`（A 记录 `189.105.79.3`）在 Go 默认客户端下 3 次全部 `net/http: TLS handshake timeout`，约 10.0 s 失败；`library.AddURL` 与 `runtime.FetchText` 都复现（FetchText 10.031 s）。
- 对照：curl 0.61–2.73 s、`Invoke-WebRequest` 200/52,759 B，均正常；Go 加了 `GODEBUG=tlsmlkem=0` 后 TLS 拨号 198 ms 完成（TLS 1.3），FetchText 373 ms 拿到 3,975 字符。
- 根因指向 Go 1.27 默认 ClientHello 携带 X25519MLKEM768 后量子混合 key share，该站点/中间设备不回应；是否所有同类 CDN 都如此未验证，但本机对同一 URL 是可重复的 A/B 对照。
- 影响面：不是 library 特有，yy 全部走默认 `http.Transport` 的抓取（`fetch_url`）都会命中。

### F3（中）SPA 与空页面不做区分

- workbuddy 的 HTML 3.8–4.0 KB、5 个 `<script>`、有 `id="root"` 类挂载点，去脚本后文字约 28 字符（仅 title）→ 抓取器保存了 0 行条目。
- siemens `aixiaoxi/` 同样 0 行，并被当作一条正常结果入库（new=true）。
- 库没有“页面无正文”的提示或跳过策略；需要 JS 的场景只有右侧浏览器工具能覆盖（且必须有窗口）。

### F4（中）depth=1 按 DOM 顺序取链接，吃满配额在导航上

| 站点 | depth 1 实际抓到的页 | 期望的“下一页/正文相关” |
|---|---|---|
| claude 长文 | `claude.com/`、`claude.com/product/overview` | 同文章系列链接或正文内引用 |
| siemens 论坛 | `home/`、`aixiaoxi/`（0 行） | 帖子列表分页/版块 |
| qwenwork 文档 | `llms.txt`、`product-introduction` | 下一篇文档或同章节页面 |

`max_pages=3` 时，页头/侧栏/页脚链接排在前，正文或分页链接还没轮到就截断；没有 main-content 作用域、`rel=next` 或分页参数优先，也不支持排除路径模板。

### F5（中）正文与导航/隐藏弹层混在同一份文本，正文占比 23%–52%

`htmlText` 把所有可见块标签换行拼接，导航每项一行，隐藏的模态框/调查文案也进入条目（siemens 末尾有“页面不存在 / 确定”与调查弹窗）。行号引用因此指向噪音行；`library_search` 的 body 词频也被导航词抬高（如 siemens 的 `论坛`、`发帖`）。

### F6（低/待验证）编码、分页、Cookie

- 5 个站点 curl 都返回 `charset=utf-8`，未出现 GBK；库代码也未解析 `Content-Type` 的 charset，本次没有暴露问题，但 GBK/GB2312 站点会乱码（未验证）。
- 分页：本次只测到 depth 1；论坛/文档分页均未覆盖，也没有任何分页策略。
- 登录墙/Cookie：这 5 个 URL 纯 GET 都 200（未遇到强制登录）；siemens 的调查/签到文案只是隐藏弹层，未做去弹层处理。

## §3 确认没问题的部分

- 4 个静态/半静态站点在加 TLS 绕过或免 TLS 的 3 个站点上，标题、中文正文与行号稳定；UTF-8 中文无乱码。
- library 落盘结构、`index.jsonl`、`INDEX.md`、按行 `lib:` 查找在真实抓取上工作正常；`llms.txt` 作为纯文本 342 行正确入库。
- `max_pages`/depth 限流按预期截断（D1 两次都是 3 页）；默认 1 s 间隔下整轮 27.8 s 完成，无超时累积。
- 与大页的对照：claude 504 KB HTML → 11,470 字符正文完整入条；`fetch_url` 同页只回 6,000 字符（截断）。

## §4 证据等级与未验证

- 站点状态/字节/耗时、D0/D1 页数与行数：**实测**（2026-12-22 本机，探针测试 + curl，原始输出见上表）。
- TLS 根因：**实测 A/B**（同 URL：默认超时 / `GODEBUG=tlsmlkem=0` 198 ms 成功；curl 与 .NET 均成功）；“X25519MLKEM768 被中间设备丢弃”是**推断**，未抓包验证。
- 正文占比、界面噪音：**实测**（逐行统计 item 正文行号区间）。
- **未验证**：① 其他 CDN 是否也有 ML-KEM 兼容问题；② GBK/GB2312 站点（库未处理 charset）；③ depth 2 与 20 页上限的耗时；④ siemens 分页/帖子详情页的真实抓取路径；⑤ robots.txt 在这些站点的实际生效情况（本次 D1 未记录 robots 跳过项，不能据此判断它们没有规则）。

## §5 下一步（选一个）

1. 修 **F1**：`store()` 对 `source=url` 按规范化 `origin` 先去重（同 URL 第二次只合并 tags/summary，不新建条目），加测试（动态内容 httptest）。
2. 修 **F3/F4**：0 行页面写入明确注记；depth 1 只跟 `<main>/<article>` 内与 `rel=next` 链接，或支持 `include/exclude` 前缀。
3. 修 **F2**：给 `fetch_url` 与 `library` 的默认 transport 做握手超时回退（经典曲线重试一次），并补 playwright.net.cn 的回归记录。
4. 只做 **F5**：正文抽取去导航/页脚/隐藏元素（`hidden`/`aria-hidden`/`display:none`），重测 5 站正文占比。
5. 不改代码，把本次 5 站固化成 `internal/library` 的样例夹具（保存 HTML 到 testdata）做离线回归。

## §6 本轮修复（F1–F4）

| 项 | 改动 | 测试/实测 |
|---|---|---|
| F1 重复条目 | `internal/library/store.go` 的 `store()`：`source=url` 时按 `normalizeOrigin`（scheme/host 小写、空路径记 `/`、去 fragment）匹配已有条目；命中则只合并 tags/summary，保留第一次的正文（动态页二次抓取不再新建条目） | `TestAddURLDedupesSameOrigin`（httptest 每次返回不同 nonce：两条 add 得同一 id、1 个 item、正文为第一次的 `body 1`、tags 合并）；`TestNormalizeOrigin` |
| F3 空页面 | `internal/library/fetch.go`：正文为空时写入 `[no readable text: the page may be a JavaScript app or need a login]`，不再落 0 行条 | `TestAddURLNotesAnEmptyPage`（script-only 壳：1 行注记） |
| F4 链接范围 | `internal/library/html.go` 新增 `htmlLinks`：有 `<main>` 只取 main 内锚点，无 main 取 `<article>` 内锚点，`rel="next"` 全页保留；两者都没有时退回全部锚点（保持原行为） | `TestHTMLLinksStayInContent`（nav/foot 丢弃，`/page2,/inside,/inside2` 按文档序；纯页面退回全部） |
| F2 TLS | 新包 `internal/webclient`：`New(timeout, checkRedirect)` 主 transport 走默认；仅当错误是 `tls handshake timeout` 时用克隆 transport（`CurvePreferences = X25519, P-256, P-384`，不含 X25519MLKEM768）重试一次；`runtime.FetchText` 与 `library.AddURL` 都用它，其它错误不重试 | `TestFallbackRetriesOnceOnTLSHandshakeTimeout` / `TestNoFallbackOnOtherErrors` / `TestClassicalTransportOffersNoMLKEM`；真实站点：`library.AddURL(playwright.net.cn)` 从 10.06 s 超时变为 **10.537 s 成功 / 141 行**（前 10 s 是主握手超时，回退后完成）；同轮 `FetchText` 直连成功 329 ms / 3,975 字符 |

代价：遇到这类站点首次抓取要等满 10 s 握手超时才回退（之后每次仍从主 transport 开始）；是否按 host 记住回退或缩短主握手超时留作后续优化。

## §7 修复后 5 站复测（F1/F3/F4 在真实站点上生效了吗）

2026-12-22 修复后同法复跑：每站 D0（单页）→ D1（`Depth:1, MaxPages:3, Delay:1s`），同一 store。探针已删除。

| 站点 | D0（耗时 / 行数 / 字符） | D1（耗时 / 页数） | D1 抓到的新条目 | 同 origin 重复条目 | 结论 |
|---|---|---|---|---|---|
| workbuddy | 0.34 s / **1 行** / 68（注记） | 0.10 s / 1 页 | 无（root new=false、同 id） | 0 | F1、F3 生效；SPA 仍无链接可跟 |
| qwenwork | 3.20 s / 145 行 / 4,252 | 3.79 s / 3 页 | `quick-start`（120 行）+ `install/macos`（186 行） | 0 | **F4 生效**：不再抓 `llms.txt`，改为正文内的文档页 |
| playwright | **12.21 s** / 141 行 / 2,710（含 ~10 s 握手回退） | **21.80 s** / 3 页 | `/`（67 行）+ `/mcp/introduction`（162 行） | 0 | F1、F2 生效；F4 部分（main 内含首页链接，仍抓 `/`）；**回退代价：D1 每请求先等 10 s** |
| claude | 2.67 s / 406 行 / 12,160 | 3.44 s / 3 页 | `resources/product-updates`（392 行）+ `changelog/skills-from-mcp-servers-are-generally-available`（361 行） | 0 | **F1、F4 生效**：不再抓首页/产品页，不再因动态字节重复入库 |
| siemens | 0.34 s / 603 行 / 5,836 | 3.05 s / 3 页 | `home/`（336 行）+ `aixiaoxi/`（**1 行注记**） | 0 | F1、F3 生效；**F4 未生效**：页面既无 `<main>` 也无 `<article>`（实测 raw），按设计退回全部锚点 |

关键观察：

- **F1 修复后 5 站 D1 全部 `itemsWithDupOrigin=0`，root 全部 `new=false` 且 id 与 D0 一致**（上一轮 5 站里有 3 站重复入库）。
- **F4 只对有语义容器的站点有效**：实测 raw HTML 中，qwenwork = `article`（无 main）、playwright & claude = `main`+`article`、siemens & workbuddy = 两者都没有。siemens 因此仍走“无容器退回全部链接”；playwright 的 `<main>` 里含指向 `/` 的链接（实测抓到 67 行首页），说明 main 作用域还不够窄。
- **F2 的代价被放大**：playwright D1 3 页用了 21.8 s（≈ 每请求 10 s 主握手超时后才回退），其它站 D1 只需 3.0–3.8 s。按 host 记住“该站需经典曲线”或把主握手超时降到 3–5 s 是下一步收益最高的小改动。
- 本轮全程 51.2 s，D0 的 claude 这次首抓即为 406 行 / 12,160 字符（上轮首抓 388 行 / 11,470），与“动态页不同批次字节不同”一致；但 F1 的 origin 去重保证不会再生成第二条。

## §8 完成 1–4：按 host 记住回退、链接收窄、正文去噪、GBK 解码与 5 站复测

| 项 | 改动 | 单测 |
|---|---|---|
| 1 · F2 host 记忆 | `internal/webclient/webclient.go`：新增 `hostSet`，`fallback` 在握手超时后把 host 记入**进程级共享**的 `defaultHosts`；之后任何 `webclient.New` 对该 host 直接走经典曲线 transport，不再先撞 10 s 主握手 | `TestFallbackRemembersHost`：同 client 第二次、共享 hostSet 的另一 client 都只走 fallback；其它 host 仍先试 primary |
| 2 · F4 收窄 | `html.go` 的 `htmlLinks`：`href="/"` 与 `rel="home"` 一律丢弃；`fetch.go` 的 `AddURL`：页面没有 `<main>/<article>` 时，只跟**起始页所在目录前缀**（`dirPrefix`，如 `/club/bbs/`）内的链接，前缀为 `/` 时不限 | `TestMainLinksSkipRootAndHome`、`TestUnscopedCrawlStaysInFolder`（`/sub/` 起始不抓 `/other/b`） |
| 3 · F5 去噪 | `html.go`：`readableHTML` 只取 `<main>`（无则 `<article>`）区间；两种情况下都整块跳过 `nav/header/footer/aside` 与隐藏元素（`hidden`、`aria-hidden="true"`、`display:none`/`visibility:hidden`，含嵌套同名标签计数） | `TestHTMLTextDropsChromeAndHidden`（main 页只剩正文；无 main 页也去掉 chrome 与隐藏块） |
| 4 · F6 charset | 新文件 `internal/library/charset.go`：`decodePage` 先读 `Content-Type` 的 charset，再读前 2 KB 的 `<meta charset>` / `http-equiv`，GBK/GB2312/GB18030 经 `simplifiedchinese.GB18030` 解码为 UTF-8，其它按 UTF-8 | `TestGBKPagesDecode`：仅响应头 `charset=gbk` 与仅 `<meta charset="gbk">` 两种，标题与正文中文均正确 |

### 5 站复测（同一探针，D0 → D1 `Depth:1, MaxPages:3, Delay:1s`）

| 站点 | D0（耗时 / 行数 / 字符） | 对比 §7 | D1（耗时 / 页数 / 新条目） | 对比 §7 |
|---|---|---|---|---|
| workbuddy | 0.36 s / 1 行 / 68 | 持平（空页注记） | 0.13 s / 1 页 / 无新条目 | 持平 |
| qwenwork | 9.54 s / **23 行** / 2,280 | 145 行 / 4,252 → 只留正文 | 4.66 s / 3 页：`quick-start`（10 行）+ `install/macos`（61 行） | 同 `quick-start`、`install/macos`，正文页更干净 |
| playwright | 10.74 s / **84 行** / 2,349 | 141 行 / 2,710 → 去掉导航/页脚 | **3.42 s** / 3 页：`mcp/introduction`（102 行）+ `agent-cli/installation`（46 行），**不再抓 `/`** | 21.80 s → 3.42 s（host 记忆）；`/` 被根链接规则排除 |
| claude | 3.53 s / **61 行** / 6,594 | 388–406 行 / 11,470–12,160 → 只剩正文与相关推荐 | 3.84 s / 3 页：`product-updates`（46 行）+ `changelog/skills...`（47 行） | 同两页，行数瘦身 |
| siemens | 0.71 s / **276 行** / 2,558 | 603 行 / 5,855 → header/footer/隐藏弹层去掉 | 4.59 s / 3 页：`bbs_help.aspx`（379 行）+ `bbs_latest.aspx`（470 行），**不再抓 `home/`、`aixiaoxi/`** | 目录前缀生效，落到论坛内容页 |

- 复测 5 站 `dupOrigins=0`，root 全 `new=false`；全部 41.8 s（上一轮 51.2 s）。
- 内容抽查：qwenwork D0 命中 General Setting 1 / Language 3 / Appearance 3 / Usage 4；playwright 命中 Playwright CLI 3 / MCP 5 / 核心特性 2；claude 命中 skills 11 / MCP 22 / tasks 6；siemens `bbs_latest.aspx` 命中 PLC 42 / S7-1200 12。
- 仍存在的噪音：siemens 页面头部不是语义标签（无 `nav/header`，全是 div），所以正文前几行仍是「热门搜索 / 签到有奖 / 移动端入口」；未做 div 级启发式。claude 的标题外提示行与产品更新页仍需按需筛选。
- 代价说明：playwright 的 host 记忆是**进程级**——同一进程内 D0 付一次 ~10 s 后 D1 只需 3.4 s；若重启进程后直接抓该站，首次仍要等满 10 s 握手超时再回退。GBK 解码本轮只有单测（5 个站点均为 UTF-8，未触发）。

## §9 完成 2、3：div 级链接密度启发式 + fetch_url 接 charset 解码

| 项 | 改动 | 测试 |
|---|---|---|
| 2 · div 级正文启发式 | 新文件 `internal/library/content.go`：无 `<main>/<article>` 的页面先做一次 `stripLinkBlocks` —— 扫描 `div/section/table/ul/ol` 块，可见文本 ≥ 80 rune 且**链接文本占比 ≥ 72%** 的块视为菜单/链接列表整块剔除；若剔除后可见文本不足原文 25%（纯链接索引页）则原样返回。同时把标签扫描的 `>` 查找升级为 `tagEnd`（引号内的 `>` 不算结束；未闭合引号在下一个 `<` 前回退到首个 `>`），修掉了带 `onclick="a>b"` 的页面把整块标签吞掉的问题 | `TestStripLinkBlocksDropsMenus`（菜单块被剔除、正文保留、纯链接页原样）✅；现有 HTML/链接/爬取测试全部通过 |
| 3 · fetch_url 接入 charset | 新包 `internal/charset`（`Decode`：Content-Type → 前 2 KB `<meta charset>`/`http-equiv` → UTF-8；GBK/GB2312/GB18030 经 `simplifiedchinese.GB18030` 解码）；`library.decodePage` 改为薄封装调用它；`runtime.FetchText` 改为 `charset.Decode(body, resp.Header.Get("Content-Type"))` | `charset_test.go`（header / meta / http-equiv 三种）、`TestFetchTextDecodesGBK`、library `TestGBKPagesDecode` ✅ |

### 5 站 D0 复测（本轮只跑 D0，siemens 加跑 D1）

| 站点 | 耗时 | 行数 / 字符 | 变化 |
|---|---|---|---|
| workbuddy | 0.26 s | 1 行 / 68（空页注记） | 不变 |
| qwenwork | 2.83 s | 23 行 / 2,280 | 不变（有 `<article>`，不走启发式） |
| playwright | 10.30 s | 84 行 / 2,349（首抓 10 s 握手回退） | 不变 |
| claude | 2.83 s | 62 行 / 6,775 | 不变（动态页略有波动） |
| siemens | 0.29 s | **38 行 / 342 字符** | §8 的 276 行 / 2,558 → 菜单、面包屑、热门栏、页脚菜单整块剔除；剩下的是「技术论坛——技有所长」文案、公告、统计数字与发帖入口 |

- siemens D1（`Depth:1, MaxPages:3, Delay:1s`）：3.11 s / 3 页，新条目为论坛活动帖 `post_2043972_25_0_0.html`（125 行，正文为征文规则）与 `bbs_help.aspx`（208 行）；仍不抓 `home/`、`aixiaoxi/`。
- **取舍（重要）**：siemens 论坛首页的版块/帖子列表本身就是「链接为主的块」，同样会被 ≥72% 规则剔除，所以 D0 的首页条目只剩门户文案；能从它走到帖子详情靠的是未被剔除的残余链接。若要把「列表页」当正文，需要把列表页识别成独立类型或放宽阈值（当前按“正文=散文”取舍）。
- GBK 真实站点仍未抽测（5 站全 UTF-8），解码只有单测与本地 httptest 实测；`fetch_url` 现在同样会解 GBK/GB2312。
- 门禁：`go test ./internal/charset ./internal/library ./internal/runtime ./internal/webclient` ok；`go test ./internal/app -run TestLibrary` ok；`go test ./internal/archtest` 全绿（`internal/library 1902 560`、`internal/charset 45 38`，facts 已刷新）。

## §10 列表页单独策略 + x.com 帖子抓取测试

### 列表页策略（无 main/article）

- `internal/library/urls.go` 新增 `isListPath`：路径段名为 `bbs/forum/forums/board/boards/thread/threads/topic/topics/list`，或文件名以 `bbs_/post_/thread_/topic_/list_` 开头（覆盖 `/club/bbs/`、`bbs_64.html`、`post_2043...html`、`bbs_help.aspx`）。
- 列表页走 `stripChromeBlocks`（`content.go`）：只按 class/id 词元剔除 `header* / footer* / nav* / menu* / submenu* / crumb* / sidebar* / banner* / copyright* / topbar* / login` 的块；**不再按链接密度剔除**，于是版块/帖子列表保留。
- 非列表页且无 main/article 的仍用原 `stripLinkBlocks`（≥80 rune 且链接占比 ≥72% 才剔除）；两者共用 `stripBlocks` 与 25% 可见文本保底。

| 测试 | 结果 |
|---|---|
| `TestIsListPath` | `/club/bbs/`、`bbs_64.html`、`post_2043972_25_0_0.html`、`/forum/`、`/thread/12`、`/topic/5`、`/list/2` → true；`/docs/intro`、`/user/profile`、`/club/bbs-news` → false ✅ |
| `TestListPageRemovesChromeKeepsList` | 列表页：header/Crumbs/footer 被剔、10 条 thread 链接与正文保留；同页非列表模式：thread 列表（链接块）被剔、只剩正文 ✅ |

siemens 实测（同一探针，D0 → D1 `Depth:1, MaxPages:3, Delay:1s`）：

| 指标 | §8（无策略） | §9（密度启发式） | §10（列表页策略） |
|---|---|---|---|
| D0 行数 / 字符 | 276 行 / 2,558 | 38 行 / 342 | **131 行 / 1,219** |
| D0 首行 | 热门搜索… | 技术论坛——技有所长… | **技术论坛——技有所长…**（头部菜单已剔） |
| D1 新条目 | bbs_help.aspx + bbs_latest.aspx | 活动帖 post_2043972… + bbs_help.aspx | 活动帖 `post_2043972_25_0_0.html`（120 行）+ `user_disp.aspx?u_id=1862707`（1 行空页注记） |
| 仍抓 home/、aixiaoxi/？ | 否 | 否 | 否 |

说明：D1 第二条落到用户资料页 `user_disp.aspx`（列表里成片的作者链接），该页需登录/JS → 1 行空页注记；属于列表内容链接，不是导航。

### x.com 帖子抓取测试（`https://x.com/cu30rry_/status/2134621085224095788`）

- `library.AddURL` D0：**3.75 s，1 行 / 68 字符**，title `X`，正文为空页注记。原因：curl 原页 15,155 B，可见文本仅 324 字符「X / JavaScript is not available…」，X 对纯 HTTP 返回 JS 壳（`noscript` 提示被剥掉后无正文）。
- 正文改由第三方 `api.fxtwitter.com/status/2134621085224095788`（6,041 B JSON，实测）取得：作者 kaito（@cu30rry_），2026-12-20 12:05 UTC，日文，30,594 浏览 / 475 赞 / 45 转发 / 15 回复 / 782 收藏；内容为「2027 年個人開発向け Vibe Coding Stack」（AEL、TanStack Start+SolidJS、Effect、Vite+、Turso+TanStack DB、Drizzle、Formish、Valibot、ui-sdk、StyleX、TanStack Oracles、tla-ts、TanStack Source、Clerk/WorkOS、Stripe、Cloudflare、pstack//grill-with-docs//thermos）。
- 存档：`tweets/2134621085224095788/2134621085224095788.md`（日文原文 + 中文要点 + 证据等级）。
- 结论：X 这类 JS/登录墙站点不在纯 HTTP 抓取能力内；要抓推文需要走官方/第三方 API（本次用 fxtwitter）或带窗口的 `browser_*`。
