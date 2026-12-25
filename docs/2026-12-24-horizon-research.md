# Horizon 调研报告：Profile 驱动的 AI 新闻雷达，及其 MCP / Skill 与 yy 的接法

- 日期：2026-12-24
- 调研对象：`D:\github\Horizon`（origin `https://github.com/Thysrael/Horizon.git`，本地 HEAD `4791f6b` = `v2.0.0-2-g4791f6b`，456 commits，最新 release `v2.0.0` 2026-12-24）
- yy 基线：`HEAD da0178f`（`docs/generated/facts.md`：生产 453 文件/87,922 行、测试 319 文件/70,694 行、50 工具、1,452 Test）
- 证据等级：**实测**（本机命令输出）、**代码审读**（file:line）、**文档**（README/docs 声明）、**推算**（估算）

## §0 结论（先看表）

| # | 问题 | 结论 | 证据等级 |
|---|---|---|---|
| 1 | Horizon 是什么 | MIT、Python ≥3.11.5 的 **个人 AI 新闻雷达 / 日报生成器**：十类来源采集 → 按 **Profile**（可自定义的 Markdown 评分 rubric）打 0–10 分 → 阈值过滤 + 主题去重 + 配额均衡 → enrich（背景/历史检索/社区讨论）→ 生成中/英/日多语言 Markdown 简报 → 投递到 Markdown 归档 / GitHub Pages / Email / Webhook（飞书、钉钉、Slack、Discord、自定义）/ 微信 | 文档 + 代码审读 |
| 2 | 社区/成熟度 | **16,595★ / 2,432 fork / 1 open issue**，2026-02-20 创建（10 个月），456 commits，v2.0.0；CI 在跑（Python 3.12/3.13 × uv locked × pytest × `uv build`） | 实测（GitHub API + 本地 git） |
| 3 | 规模 | `src/` 76 个 `.py` / **14,747 行**（`ai` 19 文件 3,137、`scrapers` 12/3,060、`services` 6/2,064、`mcp` 6/1,798、`setup` 7/1,193、`processing` 7/847、`extractors` 7/316、`storage` 2/164 + 顶层 `orchestrator.py` 38 KB / `models.py` 25 KB）；`tests/` 75 文件 & **782 个 `test_`**；`docs/` 13 篇 md；5 个内置 Profile（tech-news / tech-blog / finance-news / ai-creator / flightsim-news，各 `profile.json`+`analysis.md`+`match.md`+`enrichment.md`） | 实测 |
| 4 | 两套对外接口 | ① **MCP server**（`horizon-mcp`，stdio）：12 个工具（`hz_validate_config` `hz_fetch_items` `hz_score_items` `hz_filter_items` `hz_enrich_items` `hz_generate_summary` `hz_run_pipeline` `hz_list_runs` `hz_get_run_meta` `hz_get_run_stage` `hz_get_run_summary` `hz_get_metrics` `hz_send_webhook`）+ 7 个只读 resource（`horizon://runs` 等）；② **Agent Skill 包** `skills/horizon/`（`SKILL.md` 14,955 B + `references/{pipeline,automation}.md` + `scripts/horizon_ops.py` + `evals/scenarios.json`），支持 `npx skills add`/ZIP/复制安装到 Claude Code、Codex、OpenCode、OpenClaw | 实测 + 文档 |
| 5 | 本机 Windows 实测 | `uv 0.5.4` 可用；`uv sync --locked --extra dev` 成功；`uv run horizon --version` → `Horizon 2.0.0`；全量 `pytest` 跑到 **91% 出现 4 个 F 后卡住**（>7 min 被中止，未拿到最终摘要，疑似浏览器/网络依赖用例未定位）；子集 `tests/test_mcp_server.py + test_models.py + test_profiles.py + test_url_security.py` **47 用例全过**；测试后已清理 `.venv`/`.pytest_cache`，`git status` 干净 | 实测 |
| 6 | yy 怎么用（最省事） | **零改动**：把 `horizon-mcp` 注册成 yy 的 stdio MCP 服务器（`uv run horizon-mcp`，cwd=`D:\github\Horizon`），yy 经 `mcp_add` + gateway `request_tools` 调它的 12 个工具（12 < yy 网关阈值 15）；或把 `skills/horizon` 整目录复制进 yy 的 skills 目录（yy `Discover` 扫 `<dir>/*/SKILL.md`，且已支持 `read_skill_resource`/`run_skill_script` 多文件）；**注意 yy `skill_install` 只写单文件 SKILL.md**（`internal/skills/install.go:10-67`），装不了 5 文件 bundle | 代码审读 |
| 7 | yy 值得借的设计 | ① **Profile = 4 个 Markdown prompt + json**（评分 rubric/匹配/补全全可配置，不改 Python）；② **阶段化 run store**（raw→scored→filtered→enriched→summary 每阶段可单独调、可重跑，MCP 以工具+只读 resource 双重暴露）；③ **Agent Skill 带 evals 场景 + references + ops 脚本**（yy skills 只有 SKILL.md，无 eval 场景）；④ 投递层模板化（Webhook 模板变量 + 钉钉/飞书/微信/Email 适配）；⑤ 敏感配置脱敏（MCP 返回里按名字 `*_KEY`/`*_TOKEN` 打码） | 代码审读 |
| 8 | 不建议 | 不要用 Python 重写 yy 的 Go 内核/采集；yy 与 Horizon 定位不同（桌面 agent vs 新闻雷达服务），按需接入即可 | 推算 |

## §1 仓库速览

| 项 | 值 | 证据等级 |
|---|---|---|
| GitHub | `Thysrael/Horizon`：16,595★、2,432 fork、1 open issue、MIT、Python、创建 2026-02-20、最近 push 2026-12-24、size 18,362 KB、homepage `horizon1123.top`、topics `aggregator, feishu-bot, llm, mcp, news, openclaw, personal-assistant, python, webhook` | 实测 |
| 版本 | `pyproject.toml` `horizon 2.0.0`（v2.0.0 特性：Custom Processing Profiles）；HEAD `4791f6b`（`fix(security): upgrade brotli and brotlicffi for CVE-2026-111497`，2026-12-24） | 实测 |
| 入口脚本 | `horizon`（主流水线 CLI）、`horizon-mcp`（MCP stdio server）、`horizon-wizard`（配置向导 TUI）、`horizon-chatgpt`（Sign in with ChatGPT 登录）、`horizon-webhook`、`horizon-wechat` | 代码审读 |
| 依赖 | `httpx feedparser anthropic openai PyJWT filelock google-genai pydantic python-dateutil rich tenacity python-dotenv ddgs beautifulsoup4 markdown mcp(<2) opencc-python-reimplemented trafilatura qrcode`；可选 extras：`openbb`、`twitter`（playwright+playwright-stealth）、`litellm`、`dev`（pytest/pytest-cov） | 代码审读 |
| 配置/数据 | `data/config.example.json`、`data/config.github.json`、`data/presets.json`；运行态 `data/summaries/`；`.env.example`（Anthropic/OpenAI/Azure/Google/MiniMax/DashScope/Doubao/DeepSeek/AtlasCloud 等 key、`HORIZON_WEBHOOK_URL`、`GITHUB_TOKEN`、`APIFY_TOKEN`、Firecrawl/Outcrawl/SpecStream key） | 实测 |
| CI | `.github/workflows/ci.yml`：ubuntu，matrix Python 3.12/3.13，uv 0.13.10，`uv lock --check` → `uv sync --locked --extra dev` → `horizon --version` → `pytest` → `uv build`；另有 `deploy-docs.yml`、`release.yml`、`daily-summary.yml.disabled`（用户启用后每日自动跑） | 代码审读 |
|  Docker | `Dockerfile` + `docker-compose.yml`（可传 `EXTRAS` 构建参数；默认不含 Playwright 浏览器） | 实测（文件存在） |

## §2 架构与流水线

**流水线**（`src/orchestrator.py` 38 KB；MCP `src/mcp/service.py` 复用同一套模块，不复制业务逻辑）：

| 阶段 | 干什么 | 证据等级 |
|---|---|---|
| fetch（raw） | 按来源并发抓取、统一模型、URL 安全校验（`src/url_security.py` 6.6 KB）、内容提取（trafilatura 默认 / firecrawl / outcrawl / specstream） | 代码审读 |
| score（scored） | Profile 解析（指定 / `"auto"` 由 AI 用 `match.md` 匹配 / candidate 数组）→ 按 `content.analysis_max_chars`、`sampling`、评论与互动元数据拼 prompt → `analysis.md` 出 `score(0–10)/reason/一句话摘要/tags`；JSON 解析失败重试+一次 repair | 文档（`docs/scoring.md`） |
| filter（filtered） | 按 Profile 阈值（0–10，`null` 为不过滤）、主题去重、类别/Profile 配额与总数上限 | 文档 |
| enrich（enriched） | 按 `enrichment.md` 生成背景/方案/takeaways；可用 `history_search`（往期简报上下文）、web 背景、社区讨论 | 文档 + 代码审读 |
| summarize / deliver | 生成多语言 Markdown（中/英/日…，opencc 简繁转换）、写入 `data/summaries/`；投递 Email（SMTP/IMAP 订阅管理）、Webhook（飞书/钉钉/Slack/Discord/自定义模板变量 `#{date}` `#{language}` `#{important_items}` …）、微信（iLink Bot 扫码）、GitHub Pages | 文档 + 代码审读 |

**来源与渠道**（README）：Hacker News（带评论）、RSS/Atom、Reddit（带评论）、Telegram 公开频道、Twitter/X（Apify 时间线+关键词搜索，带回复；另有 Playwright 可选 extra）、GitHub（用户事件+release）、OpenBB 财经（可选 extra）、GDELT、Google News。

**内置 Profile**：`tech-news`（0–10 rubric：9–10 突破、7–8 高价值、5–6 有趣、3–4 低优先、0–2 噪音）、`tech-blog`、`finance-news`、`ai-creator`、`flightsim-news`；每目录 4 文件（`profile.json` + `match.md` + `analysis.md` + `enrichment.md`），自定义 Profile 不改 Python（`docs/profiles.md`）。

**AI Provider**（`docs/configuration.md` + `.env.example`）：`anthropic`、`openai`、`openai-chatgpt`（ChatGPT 订阅登录，无需 API key）、`gemini`、`azure`、`deepseek`、`minimax`、`ali`、`doubao`、`atlascloud`、`ollama`；可选 extra `litellm`。带 AI 节流/并发（`ai.analysis_concurrency`/`enrichment_concurrency`）、`extra_body` 等。

## §3 两套对外接口（与 yy 最相关）

### 3.1 MCP server（`horizon-mcp`）

- 启动：`uv run horizon-mcp`（stdio；stdout 专供 MCP 协议，日志走 stderr；`-l` 日志级别）；客户端配置可给 `command: uv`, `args: ["run","horizon-mcp"]`, `cwd: <Horizon 绝对路径>`（`src/mcp/integration.md`）。
- 12 工具：`hz_validate_config`、`hz_fetch_items`、`hz_score_items`、`hz_filter_items`、`hz_enrich_items`、`hz_generate_summary`、`hz_run_pipeline`（一次跑全链）、`hz_list_runs`、`hz_get_run_meta`、`hz_get_run_stage`、`hz_get_run_summary`、`hz_get_metrics`、`hz_send_webhook`（`src/mcp/server.py:150-380`）。
- 7 只读资源：`horizon://server/info`、`horizon://metrics`、`horizon://runs`、`horizon://runs/{run_id}/meta`、`horizon://runs/{run_id}/items/{stage}`、`horizon://runs/{run_id}/summary/{language}`、`horizon://config/effective`（`server.py:383-438`）。
- `horizon_path`（或 `HORIZON_PATH`）选工作区（配置/Profile/凭据目录），不切换运行中的 Python 模块。
- secrets：支持 `.cursor/mcp.secrets*.json`、`config/mcp.secrets*.json`、`<horizon_path>/data/mcp.secrets*.json` 或环境变量；返回给 MCP 的配置按字段名 `*_KEY`/`*_TOKEN` 等脱敏（`src/mcp/service.py:49-77`）。
- 未实测：未在本机启动 server 或连客户端（需模型 key 才能跑真实 pipeline）。

### 3.2 Agent Skill（`skills/horizon/`）

- 结构：`SKILL.md`（14,955 B，frontmatter `name: horizon` + `description` + `license: MIT` + `compatibility`）→ 说明安装/配置/选题/Profile 调优/投递/排障/贡献流程；`references/pipeline.md`、`references/automation.md`；`scripts/horizon_ops.py`；`evals/scenarios.json`。
- 安装方式：`npx skills add Thysrael/Horizon --skill horizon -g`、下载 `horizon-skill.zip`、或整目录复制到 agent 的 skills 目录（Claude Code `~/.claude/skills/horizon/`、Codex `~/.agents/skills/horizon/`、OpenCode、OpenClaw）。
- 定位：skill 只负责「问清偏好→改配置→编排执行→验结果」，真正的抓取/评分/摘要仍由 Horizon 自己的进程与凭据完成。

## §4 本机实测（2026-12-24，Windows 10，Python 3.13.11，uv 0.5.4）

| 测试 | 命令 | 结果 | 证据等级 |
|---|---|---|---|
| 同步依赖 | `uv sync --locked --extra dev` | 成功（锁文件安装，含 uvloop/uvicorn/mcp/trafilatura 等） | 实测 |
| CLI 版本 | `uv run horizon --version` | `Horizon 2.0.0` | 实测 |
| 全量测试 | `uv run pytest -q` | 跑到 **91%**（约 700+ 用例通过），出现 **4 个 F**（`FFFF`），随后**卡住超过 7 分钟**被中止；未取得最终汇总；疑似依赖浏览器/网络的用例，未定位具体文件 | 实测（不完整） |
| 子集测试 | `uv run --locked --extra dev pytest -q tests/test_mcp_server.py tests/test_models.py tests/test_profiles.py tests/test_url_security.py` | **47 passed**，无失败（仅有 pydantic_settings 警告） | 实测 |
| 清理 | 回收站删除 `.venv` 与 `.pytest_cache` | `git status --short` 为空（工作树干净） | 实测 |
| 未做 | 未配置任何 AI key、未跑真实抓取/评分/摘要/投递、未起 `horizon-mcp`、未装 skill 到 yy、未测 Docker/向导/Webhook/Email/微信 | 未验证 |

## §5 yy 现状 × Horizon 对照与接法

yy 数字来自 `docs/generated/facts.md`（HEAD `da0178f`）：生产 453 文件/87,922 行、测试 319/70,694、50 工具、1,452 Test。

| 维度 | Horizon | yy 现状（file:line / 文档） | 接法/差距 |
|---|---|---|---|
| 定位 | 独立 Python 服务式「新闻雷达 + 日报」 | Go 桌面 Agent（单二进制；手机遥控） | 不替代；作为外部能力接入 |
| 多源抓取 | 10 类来源（HN/RSS/Reddit/Telegram/X/GitHub/OpenBB/GDELT/Google News）+ 4 种抽取器 | `fetch_url`/`web_search`/`library`（文档/网页）+ `research`/`fanout`；无 RSS/新闻聚合器 | 用 Horizon 补「定时多源聚合」；yy 可经 MCP 或 bash 调 |
| 定时任务 | GitHub Actions `daily-summary.yml.disabled` / 外部 cron | 无内置 cron；有 `bash_async` 等 | 用外部计划触发 Horizon，yy 按需拉结果 |
| 对外 MCP | 内置 `horizon-mcp`（12 工具 + 7 resource） | yy 是 MCP **客户端**（`internal/mcp`、`mcp_add`、gateway `request_tools`，阈值 15） | **可直接接**：把 `horizon-mcp` 作为 stdio server 添加；12 工具 < 阈值。注意每次调用仍需审批（mcp__ 前缀为 High 风险，见 `internal/approval` 约定） |
| Skill 机制 | 5 文件 bundle（SKILL.md + references + scripts + evals） | `internal/skills`：`Discover` 扫 `<dir>/*/SKILL.md`；runtime 有 `load_skill`、`read_skill_resource`、`run_skill_script`（`internal/runtime/skills.go`）；但 `skill_install` 仅写单文件 SKILL.md（`internal/skills/install.go:10-67`） | 可手动复制 `skills/horizon` 到 yy skills 目录；若要一键安装需给 `skill_install` 加目录/zip 包支持（小改，推算 100–200 行） |
| Profile 配置 | Markdown prompt + JSON 全部外置、不改代码 | yy 的角色/提示词在 `internal/prompt`、orchestrator role、skills | 可借「rubric 文件化」思路做 yy 的 `research`/报告评分模板 |
| 运行状态 | run store（stages 落盘）+ MCP 工具/只读 resource 双通道 | yy `orchestrator`（DAG/任务契约/span）、`transcript`、`library` | yy 可借「每阶段产物可单查、只读 resource」暴露给 agent |
| 投递 | Markdown/GitHub Pages/Email/Webhook（飞书钉钉 Slack Discord）/微信 | yy 无 IM 通道；有手机遥控 relay | 若 yy 需要 IM 推送可借 webhook 模板/适配层 |
| 配置脱敏 | MCP 返回按 `*_KEY`/`*_TOKEN` 打码 | yy 有 `internal/approval/secrets.go`、凭据审批 | 可对照补「配置导出/MCP 暴露时字段级脱敏」 |
| 许可/体量 | MIT；src 14.7k 行；Python 依赖多（20+ 包，含 trafilatura/opencc） | yy Go 单二进制 87.9k 行 | 不建议把 Python 依赖塞进 yy 发行包；用外部进程/MCP 即可 |

## §6 可借清单（推算，未实施）

| 级别 | 借什么 | Horizon 出处 | 怎么落到 yy |
|---|---|---|---|
| **P0** | **零代码接入**：Horizon MCP / 手动装 Horizon skill | `src/mcp/integration.md`、`docs/agent-skill.md` | 在 yy 里加 `horizon` MCP server（`uv run horizon-mcp`, cwd=`D:\github\Horizon`）；或把 `skills/horizon` 复制进 yy skills 目录，实测一次 `hz_validate_config` + `hz_run_pipeline`（需配 key） |
| **P1** | **skill_install 支持目录/ZIP 多文件包** | `skills/horizon`（5 文件） vs `internal/skills/install.go:10-67` 单文件 | 给 `skill_install` 增加 bundle 形式（zip/base64/目录遍历），保留现有校验（frontmatter name/description） |
| **P1** | **Skill 带 evals/scenarios** | `skills/horizon/evals/scenarios.json` | yy 的 skills 目录加可选 `evals/`，让 `TestGoldenEval`/eval 框架消费（对应 yy eval 包） |
| **P2** | **Profile 文件化评分 rubric** | `profiles/*/{profile.json,analysis.md,match.md,enrichment.md}` + `docs/scoring.md` | 给 yy `research`/`library` 摘要加可配置评分模板（Markdown prompt + json 阈值），不改 Go 代码即可调 |
| **P2** | **阶段化 run 产物 + 只读资源** | `src/mcp/service.py`、`run_store.py`、`horizon://runs/...` | yy 把 orchestrator 每阶段结果暴露为只读资源/查询工具，便于 agent 断点查证 |
| **P2** | **Webhook 投递模板/IM 适配** | `src/services/webhook.py`（模板变量）、feishu/wechat/email | 如 yy 要做通知推送，直接借适配层设计 |
| **不借** | Python 采集/LLM 流水线搬进 yy Go 内核、Playwright 抓推特（yy 已有 FxTwitter API 路线）、整套新闻产品 | — | 定位不同、依赖重 |

## §7 风险与边界

| 风险 | 说明 | 证据等级 |
|---|---|---|
| 依赖与密钥多 | Python 3.11.5+ + uv + 20+ 包；多来源需各自 key（Apify 抓 X、Firecrawl/Outcrawl/SpecStream 抽取、GitHub token、AI key）；Twitter Playwright extra 不在默认 Docker 镜像内 | 文档 + 实测（`.env.example`） |
| 全量测试未在本机跑绿 | 我们的全量 pytest 在 91% 处出现 4 F 并挂起 >7 min（无最终摘要）；子集 47 过；CI 仅在 ubuntu Python 3.12/3.13 跑，Windows 支持非官方重点 | 实测（不完整） |
| 外部服务/费用 | 评分/摘要/补全调 LLM（按量计费）；Apify/OpenBB/Firecrawl 等有付费/限额；Webhook/Email/微信投递有副作用 | 文档 |
| 项目年轻 | 2026-02 创建、单主力维护迹象（详见 contributors 未核）；1 open issue；v2.0.0 刚发布（2026-12-24） | 实测 |
| 安全面 | 已修 CVE-2026-111497（brotli）；`url_security.py` 有 URL 校验；webhook 模板与外部抓取内容进入 prompt，需注意 prompt injection（yy 侧调用时遵循「工具输出是数据」） | 代码审读 + 实测（commit） |
| yy 侧审批成本 | yy 的 `mcp__` 工具按既有策略属 High 风险、每次审批（`internal/approval`），Horizon MCP 12 工具每次调用都可能弹审批 | 代码审读 |

## §8 未验证项

1. 未配置 AI key 跑真实 Horizon 流水线（抓取→评分→过滤→补全→摘要→投递一步未实跑）。
2. 未启动 `horizon-mcp` 或被 yy 的 `mcp_add` 实际接入；未验证 12 工具在 yy 侧的 schema 体积/审批标签/超时。
3. 未把 `skills/horizon` 装进 yy 并触发 `load_skill`/`read_skill_resource`/`run_skill_script`。
4. 全量 `pytest` 未在本机跑完（91% 后卡住+4 F，未定位）。
5. 未测 Docker 构建、`horizon-wizard` 交互向导、Webhook/Email/微信 实际投递、Playwright Twitter 抓取。
6. 未审计 76 个 `src/*.py` 全部代码（读了入口、orchestrator 结构、MCP server 工具定义、配置/评分/技能文档、测试清单与部分测试）。

## §9 下一步（回数字继续）

1. 零代码验证：给 yy 加 `horizon-mcp` 的 stdio MCP 配置，跑 `hz_validate_config` → `hz_list_runs` →（有 key 时）`hz_run_pipeline`，记录工具耗时/审批体验/返回体。
2. 把 `skills/horizon` 复制到 yy skills 目录，验证 `load_skill` + `run_skill_script scripts/horizon_ops.py` 在 yy 沙箱/审批下可用。
3. 给 yy `skill_install` 增加多文件 bundle（zip/目录）安装支持（对应 `internal/skills/install.go`）。
4. 借 Profile 思路：为 yy 的 `research` 报告写一份文件化 rubric + 阈值配置 draft，先不动代码。
5. 排查全量 pytest 的 4 个失败与挂起用例（可能是 `test_twitter_playwright`/网络类），确认 Windows 上可稳定跑，再决定是否在 yy 侧以 MCP 方式长期依赖它。
