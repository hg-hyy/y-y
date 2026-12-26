# Webxtract 调研报告：本地 GBDT 文章抽取器与 yy 的 HTML 抽取差距

- 日期：2026-12-24
- 调研对象：`D:\github\webxtract`（origin `https://github.com/taehnkim/webxtract.git`，本地 HEAD `69222b9`，80 commits；npm `webxtract@0.0.6`，pyproject `webxtract@0.0.2`）
- yy 基线：`HEAD da0178f`（facts：生产 453 文件/87,922 行、测试 319 文件/70,694 行、50 工具、1,452 Test；工作树有其他并行会话改动，本报告未触碰）
- 证据等级：**实测**（本机命令/探针原始输出）、**代码审读**（file:line）、**文档**（README/benchmark 声明）、**推算**（估算）

## §0 结论（先看表）

| # | 问题 | 结论 | 证据等级 |
|---|---|---|---|
| 1 | Webxtract 是什么 | MIT 许可的**本地小模型 HTML 文章抽取器**：给原始 HTML 返回 `title / authors / publishedAt / bodyText`，可选 `markdown / html` 与结构化字段（images、codeBlocks、equations、footnotes、charts、JSON-LD、meta）；JS 零运行时依赖，Node+browser bundle 各 92.6/94.2 KB gzip；输入上限 10 MiB；不联网、不执行 JS | 文档 + 实测 |
| 2 | 项目新鲜度 | **2026-12-21 创建，3 天 80 提交**；GitHub 634★ / 42 fork / 4 open issues；单作者 `taehnkim` 79 commits；CI 有（`.github/workflows/ci.yml`：Node 22 build+test、Python uv+pytest） | 实测（GitHub API）+ 代码审读 |
| 3 | 模型是什么 | 8 个直方图 GBDT 分类器（1 页面检测 + 7 新分类器：title/date/byline/2 个 block 投票/非文章信号/根区域排序）；权重以 **brotli+base64 内嵌** 在 dist bundle（Node 用 `node:zlib.brotliDecompressSync`，浏览器用 `DecompressionStream`）；训练脚本公开但**训练语料与 `weights.js` 私有** | 代码审读（`research/v10/README.md`） |
| 4 | 作者基准（710 页 holdout） | Markdown：Title **98.17** / Author 83.39 / Date 96.47 / Body 93.80 / All-four **75.67**；Text：97.04 / 81.73 / 95.00 / 90.85 / 73.49；对照 Defuddle All-four 50.67、Trafilatura 48.32、Readability 31.54、Firecrawl 8.05/2.85 | 文档（`docs/benchmarks-v0.0.5.md`，作者自测未复核） |
| 5 | 本机实测（Windows 10，Node 24.16.0） | `packages/dom-extractor`：`npm install` 26 包 47 s；`npm run build` 生成 index 92,568 B gzip + browser 94,217 B gzip；**`npm test` 76/76 PASS**；Python 示例经 `PYTHONPATH` 跑通（numpy 2.5.5）；延迟：Go docs 143 KB Text 65–90 ms（冷 270 ms）、Markdown 149–164 ms（与文档 p50 4.02/7.38 ms 差一个数量级，原因未查）；3 页 A/B 见 §3 | 实测 |
| 6 | yy 能不能直接用 | **不能直接内嵌**：yy 是 Go 单二进制，bundle 是 ESM + `node:zlib`/`DecompressionStream`/`Buffer`（`goja` 不支持），官方 Python 端仍是旧 v9 模型且未发布 | 代码审读 + 推算 |
| 7 | 对 yy 最值得做的 | ① **借设计/算法**做 `internal/htmlextract` 最小版：JSON-LD/meta 元数据 + 标题/作者/日期候选 + 正文区域选择 + 代码块/表格保留的 Markdown（yy 现在只有 60 行剥标签 + 6,000 字符截断）；② 完整 GBDT 移植（6,249 行 JS 源 + 521 行特征定义 → 估算 4,000–7,000 行 Go，**推算**）先不启动，先做 A/B 证明收益 | 实测 + 推算 |
| 8 | 风险 | 极新项目（3 天 634★）、0.0.x API 三天两次破坏性变更（v0.0.4→0.0.5 移除 `mode`）、模型训练不可复现（私有语料/权重）、本机延迟与作者基准差异大、browser bundle gitignore 不随 clone 分发 | 实测 |

## §1 仓库速览

| 项 | 值 | 证据等级 |
|---|---|---|
| GitHub | `taehnkim/webxtract`：634★、42 fork、4 open issues、MIT、language JavaScript、创建 `2026-12-21T00:55:36Z`、最近 push `2026-12-24T03:56:13Z`、size 6,999 KB、homepage `webxtract.taekim.dev` | 实测（GitHub API） |
| 版本 | npm 包 `webxtract@0.0.6`（`packages/dom-extractor/package.json`）；Python `pyproject.toml` 0.0.2（README 明说 Python unreleased） | 代码审读 |
| 提交 | 80 commits，全部在 2026-12-21..23 三天内（`69222b9` 2026-12-23）；含多次 `Release webxtract v0.0.4/5/6`、`Retrain v10.4 extraction heads`、`Prune dead v9/legacy code…` | 实测 |
| 目录 | `packages/dom-extractor/`（npm 包：`src/` 19 个 JS 6,249 行、`dist/` 预构建 bundle、`test/` 6 文件、`research/v10/` 训练与基准）、`webxtract/`（Python：`_tiny.py` 31 KB、`tiny.bin` 33,894 B、`__init__.py` 4 KB）、`eng_universe/extraction/v2/`（Python 训练/特征 9 文件 345 KB）、`tests/extraction/` 3 文件、`docs/` 13 文件（benchmark 图表与 md）、`site/` Playground（VitePress 风格静态站，含 `vendor/marked`、`purify`） | 实测 |
| JS 源规模 | 19 文件 6,249 行：`document.js` 1,585、`html-tree.js` 1,204、`metadata.js` 502、`discussions.js` 445、`notes.js` 298、`equations.js` 295、`document-table.js` 292、`dates.js` 242、`document-diagram.js`… ；`dist/index.js` 单文件 234 KB（246 行 minified） | 实测 |
| 三方代码 | `THIRD_PARTY_LICENSES.txt`：htmlparser2 10.1.0、entities 7.0.1、Marked 18.4.2（site）；devDeps 还含 linkedom、acorn、esbuild（打包时用 Acorn 识别 htmlparser2 分词器的热路径） | 代码审读 |
| CI | `ci.yml`：ubuntu，Node 22 → `npm install && npm run build && npm test` + `node examples/extract.mjs`；Python → `uv sync --extra test` + `uv run pytest tests/extraction` | 代码审读 |
| 许可 | MIT（根 `LICENSE`、包 `LICENSE`）；Python 依赖仅 `numpy>=1.26` | 代码审读 |

## §2 工作原理

### 2.1 模型与流水线

- **模型**：v10.4 = 原始页面检测器 + 7 个直方图 GBDT 分类器（title、date、byline 各一；两个 block 分类器投票文章归属；一个「非文章」信号保留完整区域；根候选排序森林）。特征来自元数据、标题、microdata、URL 路径、资料/联系链接、可见署名等，**树输入不用 hostname 和原始 class 名**（`research/v10/README.md`）。
- **候选与清理**：候选生成、HTML 清理、表格/公式/脚注/讨论渲染、部分路由仍是手写逻辑（`document.js`、`html-tree.js`、`notes.js`、`equations.js`、`discussions.js`）。
- **推理优化**：build 用森林 split 索引反推需要算的特征；各森林权重与 parser/renderer/实体表一起压在 bundle 里（Node Brotli / 浏览器 deflate stream）；224 KB 源 → 92 KB gzip。
- **公开/私有边界**：公开仓库带**推理 bundle** 与训练脚本（`research/v10/*.py|mjs`、`features.js` 521 行、`train.py`、`synth.py`、`augment.py`），但**语料、标注、`weights.js` 检查点在私处**；`research/v10/README.md`「Keep raw pages, generated labels, fitted weights and builds outside Git」。
- **Python 端**：`webxtract/__init__.py` 的 `extract(html, url=…)` 用 `tiny.bin`（Tiny v9，33,894 B）+ `_tiny.py` 纯 NumPy 推理 + `eng_universe` 特征；比 JS v10.4 旧一代，README 标注未发布。

### 2.2 API（JS v0.0.6）

```js
import { extract, extractMany } from 'webxtract'
const art = await extract(html, { url })                    // 默认 formats ['text']
const md  = await extract(html, { url, formats: ['markdown'] })
const all = await extract(html, { url, formats: ['text','markdown','html'] })
const batch = await extractMany([html1, html2], { formats: ['markdown'] })
```

- 返回：`isArticle`、`isArticleConfidence`、`title`、`titleConfidence`、`publishedAt`/`publishedAtRaw`/`publishedAtConfidence`、`authors`、`authorConfidences`、`authorPresence`、`bylineConfidence`、`bodyBlockIds`、`bodyText`、`bodyConfidence`；富模式加 `markdown/html/images/embeds/charts/codeBlocks/equations/footnotes/site/domain/language/description/favicon/schemaOrgData/metaTags/wordCount/parseTime/extractorType`。
- 月/年日期归一（`January 2012` → `2012-01-01` + `publishedAtRaw` 保留原文，v0.0.6）。
- `extractMany` 保序 + 一次 `modelVersion`；`webxtract/batch` 是 Node worker 池并行版。
- 文档明确警告：富提取会改变选区，`bodyText` 可能与只取 Text 时不同；**不可信 HTML 渲染前要消毒**。

## §3 本机实测（2026-12-24）

环境：Windows 10 zh-CN，Node v24.16.0，Python 3.13.11 + numpy 2.5.5；调研仓库 `D:\github\webxtract` 为只读复用（运行 `npm install --ignore-scripts`/build 后已 `git checkout` 复原被改的 `dist/batch.js`，并回收站删除 `package-lock.json`，工作树干净）。

| 测试 | 命令/方式 | 结果 | 证据等级 |
|---|---|---|---|
| JS 依赖安装 | `npm install --no-audit --no-fund`（`packages/dom-extractor`） | 26 包 47 s | 实测 |
| 构建 | `npm run build` | `dist/index.js 92568 bytes gzipped`、`dist/browser.js 94217 bytes gzipped`（browser.js 被 `.gitignore:37` 忽略，clone 后必须 build 才有） | 实测 |
| JS 测试 | `npm test`（`node --test test/*.test.js`） | **76 tests / 76 pass / 0 fail**（Windows，Node 24） | 实测 |
| Python 示例 | `PYTHONPATH=. python examples/extract.py examples/article.html` | 输出 title `Why we batched our writes`、authors `['Tae Kim']`、published_at `2026-05-04`、body_text 正常 | 实测 |
| Python 测试 | `python -m pytest tests/extraction` | 未跑（环境无 pytest）；仅证明示例可运行 | 未验证 |
| 延迟（Go docs 143 KB） | 同进程 8 次 Text：269.6, 88.1, 84, 91.2, 113, 75.9, 69.6, 65.3 ms；4 次 Markdown：352, 164.2, 161, 148.9 ms | 稳态 Text ~65–90 ms、Markdown ~150 ms；**与文档 p50 4.02/7.38 ms 差一个数量级**（未排查：机器/Node 构建/杀软/杀毒现场） | 实测 |
| 三页 A/B 环境 | 抓取三个真实页面（curl 保存）分别喂 Node bundle 与 yy `runtime.HTMLText`（临时探针已删） | 见下表 | 实测 |

### 3.1 三页 A/B：webxtract vs yy `HTMLText`

| 页面（原始大小） | webxtract 结果 | yy `HTMLText`（`internal/runtime/tools.go`） | 差异 |
|---|---|---|---|
| `paulgraham.com/schlep.html`（11,380 B） | `isArticle=true` conf 0.983；title `Schlep Blindness`；date `2012-01-01`；body **4,897** 字符；md 4,991 | 4,970 字符（含站头「Want to start a startup?…」） | 简单静态页两者接近；webxtract 多出标题/日期 |
| `go.dev/doc/effective_go`（142,916 B） | conf 0.941；title `Effective Go`；date null；body **89,952**；md 98,145（**153 个 codeBlocks**）；Text 198 ms / rich 523 ms（冷） | **98,085** 字符，开头含 `Skip to Main Content Why Go … Press Enter to activate/deactivate dropdown …`；`cookie=true` | 去掉导航/菜单约 8 KB；结构化产出 153 段代码，yy 只能平文本 |
| `platform.claude.com/cookbook/capabilities-knowledge-graph-guide`（142,640 B） | conf 0.983；title 正确；date 2026-03-23；body **23,562**；md 24,620（8 codeBlocks、1 image）；Text 136.9 ms | **34,877** 字符，开头混 `Claude Cookbook RAG & Retrieval Tools View on GitHub …` | 剥离站点 chrome 约 **33%**；yy 无 title/date/Markdown，且 `fetch_url` 还会 6,000 字符截断（实测 6,015） |

> 注：webxtract 对第三页返回了 23.5 KB 正文（该页是 Next.js/VitePress 预渲染 + 文本状态，并非纯空壳），说明其富文本/元数据路径可用；与 `docs/_archive/implemented/2026-12-22-crawl-site-test.md` 的 yy 抽样结论（导航混正文 23%–52%）方向一致。

### 3.2 作者基准数字（文档声明，未在本机复现语料）

| 解析器 | Title | Author | Date | Body | All four |
|---|---:|---:|---:|---:|---:|
| Webxtract Markdown | 98.17 | 83.39 | 96.47 | 93.80 | 75.67 |
| Webxtract Text | 97.04 | 81.73 | 95.00 | 90.85 | 73.49 |
| Defuddle | 87.32 | 65.45 | 85.00 | 91.41 | 50.67 |
| Trafilatura | 78.59 | 71.43 | 93.09 | 91.97 | 48.32 |
| Readability + jsdom | 80.70 | 44.02 | 71.18 | 92.25 | 31.54 |
| Firecrawl HTML (Rust) | 30.42 | 30.40 | 71.03 | 78.03 | 8.05 |

- 710 页、270 个发布者分组、模型冻结后盲测（作者自报，`docs/benchmarks-v0.0.5.md`）；作者也承认 v10.4 document mode 相对 Defuddle 的 body 领先只有 2 页/746，未达自定 p50 3 ms 目标（`research/v10/BENCHMARK.md`）。

## §4 yy 现状 × Webxtract 对照

| 维度 | Webxtract | yy 现状（file:line） | 差距 |
|---|---|---|---|
| HTML 解析 | 自有 `html-tree.js`（1,204 行）+ 私有分词优化（Acorn 标出 htmlparser2 热路径） | `golang.org/x/net/html` 分词器（`internal/runtime/search.go`、`internal/library`） | yy 已有等价底层库，不需换 |
| 正文定位 | GBDT 8 分类器 + 候选生成（段落投票/landmark 约束/根区域排序），Markdown 93.8% body 通过（作者基准） | `HTMLText`（`tools.go:300-358`，约 60 行）只剥 `script/style/noscript` 并按 p/div/br/li/tr/h1-h3/section/article 换行；`library` 的 `htmlTextFor`/`hasContentRegion` 仅看 `<main>/<article>` 限域与 list path 保留链接 | **核心差距**：yy 无正文区域打分、无导航/页脚剥离；实测混入 23%–52% 导航文本（既有 crawl-site-test） |
| 元数据 | title/author/date + JSON-LD/meta/og/favicon/site/language/schemaOrgData/metaTags | `htmlTitle` 只取 `<title>`；无作者/日期/schema.org | **空白**：yy 的 library 条目只有 title+抓取时间 |
| 输出格式 | `bodyText` + `markdown`（标题/列表/表格/代码/公式/脚注/图片/embed/charts）+ 清洗后 `html` | 纯文本（`HTMLText`），library 存 raw + text | yy 无 Markdown/结构化；`fetch_url` 还会压空白+6,000 字符截断（`tools.go:296-300`） |
| 速度 | 文档 p50 Text 4.02 ms / MD 7.38 ms；本机实测 65–160 ms（143 KB，含首次冷启动 270 ms） | Go 剥标签微秒-毫秒级（未计时） | 本机 webxtract 明显更慢但仍 < 0.2 s；需真实基准复测 |
| 运行环境 | Node 20+/浏览器 ESM + `DecompressionStream`，Node 用 `node:zlib.brotliDecompressSync`；权重 brotli+base64 内嵌 | Go 单二进制；嵌入式 JS 为 goja（`run_script`），无 Node 运行时 | **不能直接内嵌**；引入 Node/Python 与 yy 单二进制定位冲突 |
| 许可/维护 | MIT；但仅 3 天历史、0.0.x 频繁破坏性变更、训练权重私有、CI 有 | yy 有 D0–D13 文档门禁、golden、CI 10 作业 | yy 自研可控性更强；外部依赖仅适合借鉴或可选插件 |

## §5 接入方案对比（均**推算**未实施）

| 方案 | 做法 | 工作量 | 优点 | 缺点 | 建议 |
|---|---|---|---|---|---|
| **A 借鉴设计做最小 Go 版**（推荐） | 新包 `internal/htmlextract`：JSON-LD/meta/og 抽 title/author/date；候选段落/链接密度/标签先验的区域打分（确定性启发式，不搬 GBDT）；保留 pre/code/table/列表输出 Markdown；接 `fetch_url` 与 `library.page` | 600–1,000 行 Go + 测试（推算） | 零外部运行时；立刻改善 6,000 字符截断与导航噪声；覆盖 yy 最常用场景 | 精度达不到 GBDT（作者 Text/T 标题 97% vs 启发式 ~85–90%） | **先做**，用 A/B 表验收 |
| **B 移植 v10.4 GBDT 到 Go** | 从 dist/index.js 解出 brotli 权重 → JSON；用 `x/net/html` 建树实现 `features.js` 521 行特征 + 森林推理 + 选区/清理/渲染 | 4,000–7,000 行 Go（19 篇 JS 6,249 行里的 parser/选区/渲染是主体）；**推算** 2–4 人周 | 得到接近作者的正文/元数据质量；纯 Go 无外部依赖 | 需要复刻大量手写渲染逻辑与调试；特征与阈值细节易偏差；上游 API 仍在变 | 做 A/B 证明价值后再立里程碑 |
| **C Node sidecar（可选插件）** | 检测到用户机器有 Node 时，在 `library`/`fetch_url` 里调用 `node` 跑 webxtract（或 `run_script` 不支持时由 bash 调）；无 Node 回退现有 HTMLText | 200–400 行 Go + 打包 node 依赖（推算） | 精度最高、落地最快 | 桌面用户不保证有 Node；调用子进程需审批/沙箱/超时；与单二进制违背 | 仅作开发机/高级开关；默认关 |
| **D goja 直接跑 browser bundle** | 用现成 goja 执行 `dist/browser.js` | 0（但不可行） | 复用现成包 | bundle 是 ESM + top-level await + `DecompressionStream` + 浏览器条件导出；goja 无这些宿主 API（代码审读判断，未实测） | **否定** |
| **E 不接入** | 只跟踪上游 | 0 | 无 | yy 的 HTML 抽取仍停在 60 行剥标签 | 至少要 A |

## §6 风险与边界

| 风险 | 说明 | 证据等级 |
|---|---|---|
| 项目极新 | 创建 2026-12-21，三天 80 commits、634★；定位与数值可能继续漂移；0.0.x 已两次破坏性变更 | 实测 |
| 上游可复现性 | 训练语料/标注/权重私有；公开训练脚本无法复现 v10.4 权重；MIT 允许用 dist 内权重做推理/移植，但需保留许可与第三方声明 | 代码审读 |
| 基准主观性 | 710 页语料是作者自建、作者自测；body 对 Defuddle 仅 +2 页；测试语料与真实中文站点分布未知 | 文档 + 实测 |
| 延迟落差 | 作者 p50 4 ms vs 本机 65–160 ms；未验证是否我们的 Node 构建/环境导致 | 实测（未查因） |
| 富模式行为差异 | README 自述富模式会换选区、`bodyText` 可能变；不可信 HTML/Markdown 需在 yy 侧消毒；`html` 输出只含受限标签 | 文档 |
| clone 可用性 | `dist/browser.js` 被 gitignore 不进仓库；需装 devDeps + build 才生成（CI 覆盖）；`dist/index.js` 预构建直接可用 | 实测 |
| Python 端 | 旧 v9 模型、README 标 unreleased、`examples/extract.py` 需 `PYTHONPATH`/安装；不应作为首个接入面 | 实测 |
| 中文/SPA | 本机只测 3 个英文/静态页 + 1 个带预渲染的 JS 站点；中文新闻/论坛/SPA 空壳未测 | 未验证 |

## §7 未验证项

1. 未实测 goja 运行 `dist/browser.js`（仅按 ESM/top-level await/`DecompressionStream`/`node:zlib` 依赖判定不可行）。
2. 未解包 `dist/index.js` 的 brotli 权重，未统计树数/特征维度/推理耗时构成。
3. 未跑 Python `pytest tests/extraction`（环境无 pytest；示例已跑通）。
4. 未复现作者 710 页基准；未解释本机延迟与文档差 15–35 倍的原因（未做 48 warmup 专用基准/排除杀软）。
5. 未测 10 MiB 上限、空/畸形 HTML、中文站点、SPA 空壳、论坛/文档站点等边界。
6. 未逐行审读 19 个 JS 源文件（读了 README/docs/关键文件与规模，重点看了 benchmark 与 `research/v10/README.md`）。
7. 未确认 `v0.0.6` npm 包与本地 HEAD `69222b9` 完全一致（本地 dist 由 `npm run build` 重新生成，测试 76/76 通过）。

## §8 下一步（回数字继续）

1. **A/B 基线实验**：用 webxtract 对 yy 既有 5 个抽样站点（`docs/_archive/implemented/2026-12-22-crawl-site-test.md`）跑一遍，产「字数/导航占比/元数据/耗时」对照表，作为 `internal/htmlextract` 的验收基线。
2. **落方案 A**：新建 `internal/htmlextract`（JSON-LD/meta 元数据 + 确定性正文区域选择 + 保留代码块/表格的 Markdown），接入 `library.page` 与 `runtime.FetchText`，配单测。
3. **评估方案 B**：写一个解包脚本把 `dist/index.js` 内 brotli+base64 权重导出为 JSON，统计森林/树/特征数与体积，估 Go 移植的真实工作量后再决定是否立项。
4. **可选方案 C**：在设置里加「外部抽取器：node + webxtract（路径）」开关，仅检测到 node 时启用，失败回退现有 HTMLText。
5. **跟踪上游**：观望 0.0.x API 稳定度、Python 发布、许可证/权重说明变化，3 个月后再评估是否直接采用或移植。
