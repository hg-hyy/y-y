# RustXNG 调研：是什么 · yy 能不能用 · 怎么接

日期：2026-12-20 ｜ yy `as_of 4131552` ｜ 状态：reference（调研 + 实测）
被测对象：`D:\github\RustXNG`（git `v1.0.2-1-g646467c`，HEAD 2026-12-20）
实测环境：Windows 10 x64 / rustc 1.98.1 / 本机带 HTTP 代理 `127.0.0.1:10808`

---

## 0. 结论

| 问题 | 结论 |
|---|---|
| 它是什么 | SearXNG 的 Rust 重写：**自托管元搜索 + 网页抽取服务器**，HTTP API / Web UI / MCP 在同一个二进制里，不需要任何 API Key |
| yy 能不能用 | **能**，但只能当"补充检索层"，不能顶替 `web_search` |
| 最省事的接法 | MCP stdio，零代码：`yy mcp add rustxng --persistent -- <绝对路径>\rustxng.exe mcp` |
| 最适合 yy 的地方 | 英文/开发者向检索（GitHub、Stack Overflow、crates.io、arXiv、Wikipedia 等 38 个 keyless 源）+ 页面转 markdown |
| 明确不适合 | ① 中文泛化查询（源里**没有百度/必应/谷歌**，实测中文结果不相关）；② 有代理的网络下**页面读取被禁用**（实测原文见 §2） |
| 分发风险 | **AGPL-3.0-or-later**：随 yy 打包分发要连带源码义务，详见 §5 |

---

## 1. 项目事实

| 项 | 值 | 来源 |
|---|---|---|
| 版本 / 仓库 | v1.0.2，HEAD `v1.0.2-1-g646467c`（2026-12-20） | `git describe` |
| 语言 / 构建 | Rust edition 2024，MSRV 1.89 | `Cargo.toml:4-5` |
| 许可证 | AGPL-3.0-or-later（基于 SearXNG 的设计与引擎行为） | `Cargo.toml:6`、`README.md:314-316` |
| 形态 | 单二进制：HTTP API + Web UI + MCP（stdio 与 Streamable HTTP） | `README.md:9,153-166` |
| 默认监听 | `127.0.0.1:29483` | `settings.toml` `[server]` |
| 引擎数 | **38**（standard profile，实测 `/config`） | 见 §2 |
| 关键端点 | `/search` `/scrape` `/crawl` `/map` `/extract` `/research` `/mcp` `/healthz` `/readyz` `/stats` `/metrics` | `README.md:234-246` |
| 主要依赖 | axum、tokio、reqwest、tantivy（本地索引）、rmcp、tiktoken、scraper | `Cargo.toml:42-79` |
| 代码体量 | 720 个文件 / 17.3 MB（含 docs、bench、sdk、site） | 目录统计 |

**引擎清单（实测 38 个）**：mwmbl、wikipedia（含实体/任意词/多语言）、wikidata、hackernews、github、stack overflow、crates.io、npm、arxiv、crossref、semantic scholar、openstreetmap、photon、dailymotion、openverse、wikicommons、mdn、packagist、e-gov laws、wiby、wikibooks/news/quotes/source/species/tionary/versity/voyage、rubygems、mixcloud、artic、europepmc、hex、iconify、repology、open_meteo。

> 注意：**没有百度、必应、谷歌、搜狗、DuckDuckGo**。它走的是"无需密钥的官方 API/RSS/JSON 端点 + 本地索引"路线，天生偏英文与开发者内容。

---

## 2. 本机实测（全部为本次运行所得）

| 项 | 实测结果 | 备注 |
|---|---|---|
| Release 构建 | **通过**；18:05:07 开始，产物 mtime 18:20:39 → **15 分 32 秒** | 无缓存，`lto="thin"` + `codegen-units=1`；`cargo fetch` 走 rsproxy 镜像 |
| 产物体积 | **28.1 MB**（`rustxng.exe`，strip debuginfo） | 对比 yy 自身 exe 66.6 MB（`docs/generated/facts.md` 之外的既有测量） |
| 启动到可用 | `/healthz` **203 ms**，`/readyz` **222 ms** | 冷启动，无索引 |
| 常驻内存 | **RSS 11 MB**，13 线程 | 空闲态，`/search` 之后 |
| 英文检索 | `rust async runtime` → **3.0 s / 3 条**（wikipedia、docs.rs），`wiby` 超时 | `format=json&max_results=3` |
| 中文检索 | `北京 天气 预报` → **3.1 s / 3 条但完全不相关**（GRIB、Wuhai、Anqiu），`e-gov laws`/`wiby`/`wikipedia` 掉线 | 中文覆盖差的直接证据 |
| `/scrape`（带代理） | **502**；`include_raw_content=1` 返回 `raw_content_status=unknown`，错误原文：`page reads are unavailable with configured proxies: destination validation requires direct connections` | 代理环境下的硬限制 |
| `/scrape`（无代理） | **ok**，`example.com` 5.3 s，返回 markdown | 清空 `HTTP_PROXY/HTTPS_PROXY` 后重启 |
| MCP stdio | `initialize` 成功：protocol `2025-06-18`，serverInfo `rustxng 1.0.2`；`tools/list` 返回 **4 个工具** | 见下表 |
| MCP 工具 | `search`（≤10 条）、`read_page`（默认 4000 字符，上限 20000，可 `query` 选段）、`scrape_page`、`research` | 均只读；只允许读本次 `search` 返回过的 URL |

构建过程的一个插曲：产物在 18:20:39 已写入，但我的轮询在 18:26/18:30 仍读不到该路径，直到 18:37 才成功调用。构建耗时以 mtime 为准，调用延迟原因未查明（可能是杀软扫描）。

---

## 3. yy 侧现状（能不能接进去）

| yy 能力 | 现状 | 证据 |
|---|---|---|
| `web_search` | **只认 DuckDuckGo HTML**：POST 表单 → 解析 `result__a` / `result__snippet`，上限 10 条 | `internal/runtime/search.go:1-3,25-37,96-145,22-28` |
| 换搜索后端 | 只有 `YY_SEARCH_ENDPOINT`，且必须返回 **DDG 形状的 HTML** | `runtime/search.go:30-37` |
| 与 RustXNG 的 HTML 差异 | RustXNG 的 `format=html` 是 **SearXNG 模板**（`article.result` 一类），不是 DDG 的 `result__a` | RustXNG `docs/COMPATIBILITY.md`（声称与 SearXNG 的 `/search` 参数与格式兼容） |
| MCP 客户端 | 支持 stdio：`command/args/env/persistent/idle_timeout_s/timeout_s`，配置只在用户级 `config.json` | `internal/mcp/config.go:25-39,177,201` |
| MCP 工具规模控制 | 单 server 工具数 > 15 才收成 `list_tools`+`call_tool` 网关；RustXNG 只有 4 个 → 4 个工具直接挂 | `internal/app/config.go`（GatewayThreshold 注释）、`docs/generated/facts.md:25` |
| MCP 审批 | `mcp__*` 属动态执行面，**不能"记住允许"**，每次调用都会问 | `internal/approval/allow.go:15-19` |
| 研究子代理 | 只读白名单里**没有** MCP 工具 → 子代理用不到 RustXNG | `internal/app/research.go:59-68` |
| 子进程生命周期 | yy 的 bash 用 Job Object，关闭即杀子进程 → 常驻服务必须由 MCP `--persistent` 托管或走系统服务 | 既有调研结论（browser-use 篇），本次未复测 |

---

## 4. 三条接入路线

| 路线 | 改动量 | 做法 | 优点 | 代价 |
|---|---|---|---|---|
| **A. MCP stdio（推荐起步）** | **0 行代码** | `yy mcp add rustxng --persistent -- "C:\tools\rustxng.exe" mcp` | 4 个只读工具、自带 token 预算、窗口/沙箱之外 | 每次调用弹审批；4 个工具 schema 常驻 prompt；页读在代理下不可用 |
| **B. HTTP 边车 + yy 新工具** | ~150–250 行（`search_web_json` + 配置开关） | 起 `rustxng --bind 127.0.0.1 --port 29483`，工具 GET `/search?format=json` | 无审批打断、可批量/缓存、可做域过滤与 `explain` | 要自己管进程与端口；多一个常驻进程 |
| **B′. DDG-HTML 适配 shim** | ~60 行（一个本地 HTTP 壳） | 壳对外说 DDG HTML，对内调 RustXNG JSON；`YY_SEARCH_ENDPOINT` 指过去 | 对 yy 完全零改动，最适合先试水 | 多一跳进程，延迟 +1 次 HTTP |
| **C. 直接把 `YY_SEARCH_ENDPOINT` 指向 RustXNG** | 0 | —— | —— | **不可行**：HTML 结构不同（SearXNG vs DDG），解析器拿不到结果 |

推荐顺序：**A 先验证价值 → B′ 解决审批打断 → 有价值再考虑 B 长期化**。

---

## 5. 许可证（事实 + 工程建议，非法律意见）

| 事实 | 含义 |
|---|---|
| `AGPL-3.0-or-later`（`Cargo.toml:6`、`README.md:314-316`） | 比 GPL 多一条 §13：**修改版对外提供网络服务**也要提供源码 |
| 独立进程 + HTTP/MCP 边界 | 按通行理解不构成对 yy 的"衍生作品"，yy 自身不必改成 AGPL（**这是工程口径判断，需法务确认**） |
| 随安装包分发 `rustxng.exe` | 触发 AGPL §6 的分发义务：提供完整对应源码、保留 `LICENSE`/`NOTICE`、标注修改 |
| 只让用户自己装 | 义务留在用户与上游之间，yy 只需在文档里写清楚 |

建议：**默认不打包**；若要做成"可选组件下载"，则同时提供源码获取入口与 NOTICE，并在设置页明示许可证。

---

## 6. 已知坑（上线前必须知道）

1. **代理即断页读**：只要检测到系统/环境代理，`/scrape`、`read_page`、`scrape_page`、`include_raw_content` 全部失效（实测错误原文在 §2）。国内网络几乎必然命中。
2. **中文覆盖差**：38 个源里没有中文通用搜索引擎，中文查询实测不相关。想改善只能自建 local index（`rustxng-index`）或加有授权的 HTML provider。
3. **进程生命周期**：常驻服务要么 MCP `--persistent` 交给 yy，要么注册成 Windows 服务；用 bash 起后台必被 Job Object 带走。
4. **审批噪音**：`mcp__*` 每次调用都要批（`approval/allow.go:15-19`），4 个工具 × 高频检索会打断节奏。
5. **端口固定**：默认 29483，多实例/多用户会冲突，需要显式 `--port`。
6. **内容是外部不可信数据**：README 明说页面文本是不可信数据；yy 侧仍应按 untrusted 处理（这一点与 yy 的 artifact 渲染口径一致）。

---

## 7. 未验证项

1. `/research` 多阶段证据包（SSE/NDJSON）未跑；只确认路由存在。
2. `/crawl`、`/map`、`/extract` 未测。
3. `clean` profile + 本地索引（`rustxng-index`、Wikipedia dump）未测——**这才是绕开"没有百度"的正路**，但需要自建抓取与索引盘占用。
4. 中文 local index 的召回质量未测。
5. 打包体积影响未算：28.1 MB exe + 索引目录，对 NSIS 安装包的增量。
6. 构建延迟之谜（mtime 18:20 vs 可调用 18:37）未归因。
7. `docs/AUDIT-2026-11-02.md` 的未决安全发现未逐条核对。

---

## 8. 下一步

1. 按 A 路线接一次真实使用：`yy mcp add rustxng --persistent -- "C:\tools\rustxng.exe" mcp`，跑 3 个英文查询 + 1 个中文查询，记录审批弹窗次数。
2. 若要免审批：写 B′ 的 DDG-HTML 适配壳（~60 行）或 yy 内 JSON 工具，二选一先做。
3. 验证离线路线：`--profile clean` + 自建 local index，评估中文召回能否补上（含索引体积）。
4. 决定分发形态：外部依赖 / 可选组件 / 不引入——若选前两者，先落实 AGPL 义务清单。
5. 把 §6 的代理限制写进 yy 的搜索配置文档，避免用户开了代理却以为页面读坏了。

---

## 附：本次构建产物位置

`C:\Users\Administrator\AppData\Local\Temp\qwenwork\rustxng-target\release\rustxng.exe`（28.1 MB，临时目录，重启后可能被清理；需要长期使用请自行复制到 `%USERPROFILE%\tools\`）。