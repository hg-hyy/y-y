# 抓取实验与资料库：fetch_url vs curl，以及 library 四工具落地

> 日期 2026-12-22 ｜ 基线 `ce3a934` ｜ 本轮回答「1、2、3」：① 真实抓取对照 ② 只读 crawl/download 工具 ③ 接入 library 方案。

## §0 结论

1. **`fetch_url` 曾有一个致命 bug**：`HTMLText` 把 `</script>` 这类闭合标签的名字解析成空串，`skip` 计数永不回落，**任何带 `<script>` 的页面都只返回“The page had no text.”**。本轮已修复（`internal/runtime/tools.go` 的 `HTMLText` 改为按闭合标签整块跳过 `script/style/noscript/head` 并丢弃注释），补了 `internal/runtime/htmltext_test.go`。
2. **修好之后 `fetch_url` 仍只覆盖“静态文章”**：SPA 与登录墙页面，抓到的文本和 `curl` 原文一样是空壳或登录页——这不是实现问题，是纯 HTTP 抓取的边界。
3. **新增 `internal/library` + 四个默认关闭的 `library_*` 工具**：`library_add`（URL 单页/同站爬取或本地文件，落盘、去重、限速、深度、robots）、`library_search`、`library_open`（带行号，供 `lib:<id> #L12-L20` 引用）、`library_index`。存储在工作区 `.yy/library/`，被快照与 ripgrep 默认忽略。

## §1 实验：fetch_url vs curl（3 类页面，实测）

方法：`runtime.FetchText`（`fetch_url` 的内核）与 `curl.exe -sS -L` 抓同一 URL，各 1 次；探针测试跑完已删除。

| 类型 | URL | curl 结果 | 修复前 FetchText | 修复后 FetchText | 判定 |
|---|---|---|---|---|---|
| 静态博客 | `https://go.dev/blog/slog` | 200 / 47,386 B / 2.9 s | **21 字符**“The page had no text.” | 6,015 字符（原文 13,592，截 44%）/ 3.6 s | 修复后可用；6000 字符上限会截掉一半 |
| SPA（客户端渲染） | `https://excalidraw.com/` | 200 / 6,930 B / 2.6 s | 21 字符 | 32 字符（仅 `Excalidraw Whiteboard Excalidraw`） | **不可用**：正文要 JS 渲染，原生 `HTMLText` 同样只有 32 字符 |
| 登录墙 | `https://github.com/settings/profile` | 200 / 46,025 B → 实际落到 `/login?return_to=…` | 21 字符 | 630 字符（GitHub 登录页文案） | **不可用**：纯 HTTP 拿不到登录态 |
| 登录墙 + 纯 JS 壳 | `https://x.com/home` | 200 / 14,868 B | 1 字符 | 1 字符（`X`） | **不可用** |

修复点的实测：同一份 go.dev HTML，旧 `HTMLText` 得 `0` 字符，新实现得 `13,592` 字符；curl 原文 47,386 B。旧实现里 `</script>` 的 `name` 因 `IndexAny(name, " \t\r\n/")` 在位置 0 命中 `/` 变成空串，`skip--` 永远不执行——页面里只要出现一个 `<script>`，`skip` 就停在 ≥1。

## §2 落地：`internal/library`

```
<workspace>/.yy/library/
  index.jsonl          # 一行一条 Item：id/title/source/origin/fetched_at/tags/summary/lines/path/raw/chars
  items/<short>.md     # front matter + 正文（一行一个段落，便于按行引用）
  raw/<short><ext>     # 原始字节，去重的依据
  INDEX.md             # 人读目录（每条带 `lib:<id>` 与行数）
```

| 能力 | 实现 | 上限/规则 |
|---|---|---|
| 去重 | `sha256(raw)` 前 12 位为 id；同字节第二次只合并 tags/summary，不改 `fetched_at` 与正文 | `Short()` 即 `lib:` 后面那段 |
| 本地文件 | HTML 抽正文+标题、文本/Markdown 原样、其它按二进制存 raw 并留一行注记 | 单文件 ≤ 4 MiB |
| URL + 爬取 | 同站 BFS；`depth` 0–2（默认 0 仅本页）；`max_pages` 默认 1（depth>0 时 5，上限 20）；同 host 请求间隔默认 1 s；按 `robots.txt` 的 `*` / `yy` 组判断 Allow/Disallow（最长前缀胜） | 响应 ≤ 4 MiB、单请求 20 s、重定向 ≤ 5；非回环一律 https、拒绝 `file:`/`ftp:`；链接过滤资源后缀与跨站 |
| 搜索 | 全部词都命中（title 8、tags 4、summary 3、body 1 加权，大小写不敏感）；`tags` 过滤；空查询按时间倒序列出；片段取首个命中词前后 | 默认 10 条，上限 50 |
| 打开 | `lib:`/`sha256:` 前缀可省，支持 ≥4 位唯一短前缀；按行返回编号 | 默认 120 行，上限 400；单行显示最多 500 字符 |
| 配额 | 新条目达到 `MaxItems=500` 拒绝并要求清理；正文超 400,000 字节截断并在文末注明 raw 路径 | 无自动删除（工作区文件归人管） |
| 索引 | 缺失/损坏时从 `items/*.md` 自动重建；`library_index` 强制重建并回报条数 | `index.jsonl` 为派生数据 |

## §3 工具面与审批（实测）

| 项 | 结果 |
|---|---|
| 工具 | `library_add`、`library_search`、`library_open`、`library_index`，属新组 `library`（`internal/toolsurface`，`DefaultOn=false`） |
| 默认面 | 不变：默认仍是 14 工具；组合全开 45 → **49**，schema 13,676 → **15,079** 字符（`tools_schema_test.go` / `toolsurface_test.go` 预算已按实测更新） |
| 审批分类 | `library_add` RequiresApproval=true、CapFSWrite\|CapNet、不可记住；`library_index` true、CapFSWrite、不可记住；`library_search`/`library_open` false、CapFSRead、可记住 |
| 判定（`TestLibrarySurface`） | Auto：`library_add` Allow；AskAll：`library_add` Ask、`library_search`/`library_open` Allow、`library_index` Ask；Unsafe：Allow；URL 带 `token=` → Auto 也 Ask |
| 网络规则 | `library_add.url` 进入 `policy.NetworkHosts` 与 `PlaintextHTTP`（`internal/policy/network.go`），`AllowHost` 在抓取与每次重定向时查 `guard.DecideHost`，ask/deny 一律拒绝（爬取无人值守，不猜） |
| 沙箱 | 写之前用 `sandbox.Guard.CheckWrite` 校验 `.yy/library/index.jsonl`，工作区若落在 `~/.yy` 保护区则拒绝；本地 path 走 `CheckRead`；`.yy` 已在 `snapshot` 的 `ignoredDirs` 与 ripgrep 的隐藏目录规则内 |

## §4 测试与门禁

| 命令 | 结果 |
|---|---|
| `go test ./internal/library -count=1` | ok（去重/front matter/重建、HTML/二进制、爬取 depth+robots+delay、refuse 分支、搜索/打开） |
| `go test ./internal/app -run "TestLibrary\|TestTool\|TestSettings\|TestConfig" -count=1` | ok |
| `go test ./internal/approval ./internal/policy ./internal/runtime ./internal/toolsurface -count=1` | ok |
| `go test ./internal/archtest -run "TestPackageLineBudget\|TestBudgetRaisesCarryNote\|TestProductionFileSize\|TestProductCoreGate\|TestImports" -count=1` | ok（`budget.txt` 新增 `internal/library 1412 331` 并给 app/runtime/approval/policy/tools/toolsurface 加了带原因的 raise 注记） |

## §5 证据等级与未验证

- 实验表：**实测**（curl 与 Go `FetchText` 各跑一次；探针已删除）。
- `HTMLText` 根因：**读码 + 实测**（修复前后 0 vs 13,592 字符）。
- 库行为与审批：**单测覆盖**；`TestLibrary*` 3 个用例全绿。
- **未验证**：① `library_add` 抓真实大型站点（>4 MiB / 需 Cookie / 反爬）的成功率；② 中文长查询的召回质量（当前是子串 AND，无分词）；③ 20 页爬取对响应速度与上下文输出的实际影响；④ 并行会话正在改 `internal/app`，`facts.md` 需在改动落定后重生成一次（`YY_FACTS_UPDATE=1 go test ./internal/archtest -run TestDocsFacts -count=1`）。

## §6 下一步

1. 按 §5① 做一轮真站抓取抽测（5 个站点），把失败模式（Cookie/JS/分页/编码）记录成案例。
2. HTML 正文抽得更干净：去掉导航/页脚、保留 `<h1..h3>` 作为 `library_open` 的 outline。
3. `library_add` 支持 GitHub URL 与 `raw/` 去重清理命令（删除条目 = 删 items+raw 后 `library_index`）。
4. `library_tag`（改 tags）与 P1 的 `problems` 清单（重复/孤岛/过期）按原调研报告排期。
