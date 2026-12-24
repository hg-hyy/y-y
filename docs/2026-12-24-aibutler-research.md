# aibutler 调研报告：命题图记忆 + 引擎强制治理的 Electron 长程 Agent

- 日期：2026-12-24
- 调研对象：`https://github.com/fantasyxxj/aibutler` → 本地克隆 `D:\github\aibutler`（`--depth 50`，HEAD `16f3379`，2026-12-23 22:55 +0900；最新 release `v1.2.9` 2026-12-13）
- yy 基线：`HEAD 09a3b53`（工作树有并行会话未提交改动，本报告未触碰）
- 证据等级：**实测**（本机命令/测试原始输出）、**代码审读**（file:line）、**文档**（README/注释声明）、**推算**（估算）
- 说明：仓库中文注释极多且带实测编号/日期，本报告引用的「作者实测」一律标 **文档**，不是本次复核。

## §0 结论（先看表）

| # | 问题 | 结论 | 证据等级 |
|---|---|---|---|
| 1 | aibutler 是什么 | 个人开发者的 Electron 桌面「全能管家」：多个人格（persona）各有身份/记忆/工具，长程运行；核心卖点是**命题级知识图谱记忆（SQLite 单文件 + 向量 + 扩散检索）**、**引擎强制的记忆治理**（保存先行、动作前先查、红线硬拒、纠错升级）、**agent 写插件**、**多 IM 通道 + 本地 HTTP 戳醒** | 文档 + 代码审读 |
| 2 | 成熟度/社区 | 单作者 128 提交、20★ / 3 fork / 0 issue；2026-07-07 创建，v1.2.9（含 macOS arm64/x64 dmg + Windows setup.exe 三个资产）；Apache-2.0，但子包 `agent-sdk` 标 **UNLICENSED** | 实测（GitHub API） |
| 3 | 体量 | JS/TS 约 **7.0 万行**：core 136 文件/24,371 行、personal 108 生产文件/18,534 行 + 159 测试/22,079 行、agent-sdk 70 .ts/4,360 行、scripts 50 文件/6,182 行；另有 **monologue 28.66 MB + docs-versions 21.93 MB**（历史文档/独白归档，仓库 40.8 MB 的大头） | 实测 |
| 4 | 技术栈 | Electron ^33.2.0 + electron-builder；SQLite 用 `node-sqlite3-wasm`；嵌入模型 `Xenova/multilingual-e5-small`（onnx 量化，约 118 MB，本地下载）；语音 whisper.cpp/sherpa-onnx；mermaid/katex；依赖 Node `>=20 <26`（.nvmrc=22） | 代码审读 + 实测（依赖） |
| 5 | 本机 Windows 实测 | Node 24.16：根 `npm install --ignore-scripts` 686 包 4 min 成功；`agent-sdk` tsc 构建通过；**agent-sdk 92 测试 87 过 / 3 败 / 2 超时**（`--test-timeout=20000`）；`npm test` 脚本 `node --test test/` 在 Node 24 直接报错；core 的 4 个脚本测试 2 过 2 败（store 18/18；engine 18/26、redline 28/30、tools 10/32），且脚本硬编码 `/tmp` | 实测 |
| 6 | 对 yy 最有价值的东西 | **三样机制**：① 命题/声明式记忆 + 反悔（supersedes）与只追加修订历史；② **纠错三级升级**（改正一次改写规则 → 二次动作前递上 → 三次硬拦）与红线 `trigger_pattern` 校验；③ 本地 `POST /v1/poke` 戳醒 + `idempotency_key` 去重的极简外部入口。**不建议**照搬 Electron 壳、整套图数据库、插件 JSON 包体系或 monologue 文档方式 | 代码审读 + 推算 |
| 7 | 生态定位（与 yy 的关系） | 不是替代品：aibutler 面向非程序员个人助理（家教/交易/备忘），yy 面向开发者桌面 coding/computer-use agent + 手机遥控；可直接借鉴的是**记忆治理与经验固化**那一套，YY 现有 `internal/memory` 是 Markdown 笔记 + 4 KB 索引，没有检索排序/冲突/修订/强制钩子 | 代码审读 |

## §1 仓库速览

| 项 | 值 | 证据等级 |
|---|---|---|
| 仓库/版本 | `fantasyxxj/aibutler`，`package.json` name `butler` v1.2.9，main `personal/main.js` | 实测 |
| 社区 | GitHub API：20★、3 fork、0 open issue、watchers 0、单贡献者 `fantasyxxj` 128 commits、创建 2026-07-07、最近 push 2026-12-23、size 40,825 KB、topics `agent, ai, claude, electron, graph-memory, mcp, multi-agent, personal-ai`、homepage `fantasyxxj.github.io/aibutler/site/` | 实测 |
| 许可 | 根 `LICENSE` Apache-2.0 + `NOTICE`；**`agent-sdk/package.json` `"license": "UNLICENSED"`、`"private": true`** | 代码审读 |
| 最近提交 | 近期大量 `AI monologue:` 提交与 `Add dataai posts …`（仓库同时是博客/独白仓库）；最新 `16f3379 AI monologue: Read from page one` | 实测（git log） |
| 目录规模（工作树） | `core/` 304 文件 3.35 MB；`personal/` 282 文件 2.65 MB；`agent-sdk/` 62 文件 0.35 MB；`scripts/` 58 文件 0.36 MB；`docs/` 112 文件 3.19 MB；`docs-versions/` 780 文件 21.93 MB；`monologue/` 169 文件 28.66 MB；`dataai/` 126 文件 3.05 MB；`assets` 27、`build` 3、`site` 5 | 实测 |
| 源码行数 | core 136 .js / 24,371 行；personal 267 .js / 40,613 行（其中 159 个 `test-*.js` / 22,079 行，生产 108 文件 / 18,534 行；`personal/main.js` 单文件 180,919 B / 2,636 行）；agent-sdk 70 .ts / 4,360 行 + 20 个 .mjs 测试 / 1,894 行；scripts 50 .js / 6,182 行 | 实测（PowerShell 统计） |
| 测试资产 | `personal/test-*.js` 159、`agent-sdk/test/*.mjs` 20、`scripts/*test*.js` 14；**无 `.github/`、无 CI 配置** | 实测 |
| 发布物 | v1.2.9（2026-12-13）：`aibutler-1.2.9-arm64.dmg`、`x64.dmg`、`setup.exe`；前序 v1.2.7 / v1.1.10 / v1.1.9 / v1.1.6 | 实测（GitHub Releases API） |
| 依赖（根） | `@anthropic-ai/claude-agent-sdk ^0.3.281`、`@butler/agent-sdk file:agent-sdk`、`@modelcontextprotocol/sdk`、`katex`、`mermaid`、`microsoft-cognitiveservices-speech-sdk`、`node-sqlite3-wasm`、`qrcode-generator`、`sherpa-onnx-node`、`undici`、`zod`；dev：`@huggingface/transformers`、`electron ^33.2.0`、`electron-builder`、`jsdom` | 代码审读 |
| 文档 | `docs/` 为构建后的 VitePress HTML（guide 10 篇：quickstart/persona/memory…，theory/memory-graph.html 55 KB）；`docs-versions/` 7 个版本目录；`docs/en` 1 篇；无设计稿源文件（`local-api.js` 注释提到的 `docs/design/local_api_v1.md` 不在仓库） | 实测 |

## §2 架构拆解

README 的四层划分 + 代码目录核对：

| 层 | 目录 | 职责 | 证据等级 |
|---|---|---|---|
| Kernel | `core/` | 图记忆引擎 v2（`memory-v2/` 17 文件、`store-v2/` 7 文件）、v1 遗留（`memory/` 7 文件）、`memory-tools-v2.js`（65 KB，记忆 MCP 工具）、治理（`redline-guard.js`、`rule-ledger.js`、`rule-registry.js`、`checkup-gate.js`、`compact-gate.js`、`query-first-guard.js`、`idle-watcher.js`、`memory-session-guard.js`）、`agent.js`（39 KB）、`commands.js`、`registry.js`、`bus.js`、`packages.js`、`embed/`（3 文件） | 代码审读 |
| Desktop | `personal/` | Electron main（`main.js` 2,636 行）、preload、renderer 50 文件（`renderer.js` 96 KB、`sandbox.js`、`widgets.js`、`md.js`…）、`channels/` 9 文件、`plugins/` 8 文件（tg/tg-native/line-relay/agent-bus/bothub/local-api）、i18n en/zh-CN/zh-TW/ja | 代码审读 |
| Reasoning | `agent-sdk/` | 原生 TS agent loop（`loop.ts` 27 KB、`session.ts`、`step.ts`、`tools/`、`providers/`、`node/`），公开面对齐 `@anthropic-ai/claude-agent-sdk` 子集（`query()/tool()/createSdkMcpServer()`） | 代码审读 |
| Tooling | `scripts/` | 打包/签名/UI 包、`mem-v2-*-test.js` 14 个脚本测试、embedding/语言实验 `lab-*`/`en-lab-*` | 实测 |

### 2.1 记忆引擎 v2（`core/memory-schema-v2.sql` + `core/memory-v2/` + `core/store-v2/`）

设计三条与 v1 的根本差异（文件头自述）：DB 唯一真源（无 .md 文件）；节点核心是 **claim（可判真假的命题）** 而非摘要；**数字主键** + 可改 slug 的人读别名。

| 表 | 作用（摘自 schema 注释） |
|---|---|
| `nodes` | id（数字 PK）、slug、title、**claim**、`claim_provisional`、keywords、**anchors**（`path:line`）、projects（多值）、body（冷正文）、`translations`（热，参与检索）/`body_i18n`（冷）、type（feedback/reference/project/user）、importance（high/med/low）、status（active/superseded/archived）、scope、provenance（platform/local/override）、`is_factory`、exit_criteria/review_due、created/last_used/use_count |
| `edges` | src/dst 数字外键、rel（**不做枚举**，约定 relates/supersedes/refines/supports/contradicts/part_of，只有 supersedes 带引擎硬动作）、`made_by`（human/engine 共现自动边）、weight、created |
| `pinned` | 最常查快查集（与「重要」正交），配额 30 由引擎管 |
| `redlines` | `trigger_pattern`（供 PreToolUse 硬过滤）、`correct_action`、level（block/warn）、violations/last_violated |
| `error_log` | 被打回/失败记录，count 聚合 |
| `history` | 只追加修订（op: upsert/append/set_importance/arbitrate/delete，before/after/actor） |
| `vectors` | node_id、dim、vec BLOB、model、src_hash；喂 embedder 的配方是 `title+claim+keywords`，不喂 body（防 hubness，作者实测） |
| `utterances` | 原话流水（一字不改的底片） |
| `recall_log` / `meta` / `chores` | 召回日志 / 元数据 / 后台杂务 |

**三信号融合检索**（`core/memory-v2/retrieval.js` 32 KB，`semantic.js` 8.5 KB）：词法（英文词干 + 中文子串，IDF 按全语言并集统计、伪 gram 剔除、段覆盖置信度、档位 high/med/weak）+ **本机句向量**（`core/embed/model.js`：`Xenova/multilingual-e5-small`，transformers.js，官方源 + hf-mirror 兜底）+ **图上扩散激活**（邻接表多跳传播，hop 衰减，`co_used` 自动边权重门槛）。多语言变体各自打分取最高。检索由 agent 主动发起（`memory_query`），被动注入只留轻量提示。

**冲突/健康**：`doctor.js`（22.6 KB）：冲突扫描、仲裁（`arbitrate` 记谁赢并写 supersedes 血缘）、僵尸项目/stale、provisional 补判；召回结果显式标 `⛔superseded`、`⚠️provisional`、`⚠️uncertain`、`📌pinned`、`👤owner-set`/`🏭factory-default`、`↳ verify: anchors`、`↳ 验于: projects`（`memory-tools-v2.js:56-95`）。

**工具面**：6 个常用工具独立注册（`memory_query` / `memory_upsert` / `memory_section` / `memory_write` / `memory_touch` / `memory_hot`），另 18 个冷门 op 并进 `memory_admin(op,…)`（`memory-tools-v2.js:30-43`）。

### 2.2 引擎强制的治理与「纠错升级」

| 机制 | 实现 | 证据等级 |
|---|---|---|
| 保存先行 / 动作前先查 | `query-first-guard.js`、`memory-session-guard.js`、`PRE_QUERY_THRESHOLD`（`memory-tools-v2.js:47`） | 代码审读 |
| 红线硬过滤 | `redline-guard.js`：`trigger_pattern` 语法 `工具名[,工具名…]:正则`（`*:secret`、`output:我是 Claude`）；命中由 PreToolUse 打回（非自动改），同时写 `error_log`；`validateTrigger` 当场校验写法，实测作者库里 3 条红线因写法错误静默失效（注释 2026-08-26） | 代码审读 |
| 纠错三级升级 | `rule-ledger.js`（1.2.0「错题账」）：`memory_upsert(corrected)` 记一笔 → 第 2 次把「动作那一刻递上」的钩子（工具名:正则）写进人格 hooks.json → 到 `redline_at` 次升为红线硬拒；「谁判纠正=助手，谁记账升级=程序」；账不进记忆图；`MAX_LINES=2000` 折半修剪；`countFor` 支持改名续账 | 代码审读 |
| 清点/体检/压缩闸 | `checkup-gate.js`、`compact-gate.js`、`idle-watcher.js`（36.8 KB）、`workflow.js`、`reminders.js`、`chores` 表 | 代码审读 |
| 规则登记 | `rule-registry.js`、`pinned.js`、`memory-v2/cheatsheets*.js`（任务识别→展开 cheatsheet 方面） | 代码审读 |

### 2.3 agent-sdk（原生推理层）

- **drop-in 兼容**：`query()/tool()/createSdkMcpServer()` 与 `@anthropic-ai/claude-agent-sdk` 子集同形，换一行 import 可切回；不 spawn CLI，进程内跑在 Vercel AI SDK 上（`agent-sdk/README.md`）。
- **多 provider**：Anthropic 协议/官方网关、OpenAI、DeepSeek、任意 OpenAI 兼容端点、`chatgpt/<slug>`（Responses API，记用户 ChatGPT 套餐）、`compat/<id>`。
- **内置工具**：core `ToolSearch`、`Agent`（子代理，前台/后台）、`SendMessage`、`TaskStop`、`WebFetch`/`WebSearch`；node `Read/Write/Edit/Glob/Grep/Bash/Skill/Workflow/Monitor`。
- **Workflow**：`node:vm` 沙箱脚本，`agent()/parallel()/pipeline()/phase()/log()`，`agent(prompt,{schema})` 结构化返回，`journal.jsonl` + `resumeFromRunId`，并发默认 4/上限 50；禁 `require`/`Date.now()`/`Math.random()`。
- **可移植核心**：主入口只用 `fetch` 与标准 JS（有测试强制），node-only 在 `@butler/agent-sdk/node`。

### 2.4 插件、通道、本地 API

| 面 | 内容 | 证据等级 |
|---|---|---|
| 插件包 | 单个 JSON（`type: ui\|workflow`、id/version/title、`commands` 映射到固定原语 `speak/save_file/state/message/db/mail/ai_access/web/secret/record/pron/asset/bus`、`html/css/js`）；放 `<data>/packages.local/`，热安装；自带的不需签名，外部投递须验签（`scripts/build-ui-package.js`、`scripts/sign-package.js`） | 文档 + 代码审读（`personal/renderer/sandbox.js` 存在） |
| 插件沙箱 | iframe sandbox，无 require/fs/fetch/eval/localStorage，仅一个宿主对象 `butlerUI`（onInit/onPush/call/setState/resize）；网络走 `web` 原语 + 顶层 `net` 白名单，表外 host 注册期拒；密钥进本地 vault，插件不见明文 | 文档 + 实测（文件存在） |
| 通道 | `channels/index.js` 注册类型：`dingtalk_hook`/`feishu_hook`/`wecom_hook`（群机器人**只发不收**）、`feishu_bot`/`dingtalk_bot`/`discord`/`slack`（双向）；另 `plugins/` 里 `tg`、`tg-native`、`line-relay`（长轮询**只收不发**，经 bus）、`agent-bus`、`bothub`、`local-api` | 代码审读 |
| 本地 API | `personal/plugins/local-api.js`（114 行）：进程级单例，`POST /v1/poke`，仅绑 `127.0.0.1`（默认 8787），body ≤64 KB，`persona`+`text` 必填、`from`、`idempotency_key`（10 min TTL、LRU 500 去重），投递即返回、后台处理；注释明说「外部调用前必须先补 token」 | 代码审读 |
| 数据目录 | macOS `~/Library/Application Support/butler`、Windows `%APPDATA%\butler`、开发 `~/.butler-dev`（`BUTLER_DATA_DIR` 可覆盖） | 文档 |

## §3 本机 Windows 实测（2026-12-24）

环境：Windows 10 zh-CN，Node v24.16.0（仓库 `engines: >=20 <26`，`.nvmrc=22`），npm 11.13.0；克隆在 `D:\github\aibutler`（只读调研用）。

| 测试 | 命令 | 结果 | 证据等级 |
|---|---|---|---|
| 克隆 | `git clone --depth 50` | 成功，1,942 文件签出 | 实测 |
| 根依赖安装 | `npm install --ignore-scripts --no-audit --no-fund` | 686 包，**4 min**，成功（跳过 electron postinstall 等脚本） | 实测 |
| agent-sdk 单包依赖 | `npm --prefix agent-sdk install` | 17 包 52 s OK；但 **`npm --prefix agent-sdk test` 单独跑不过**：缺 peer 依赖 `@modelcontextprotocol/sdk`/`zod`；用根 `node_modules` 补齐后 tsc 构建通过 | 实测 |
| agent-sdk 测试（Node 24） | `npm test` → `node --test test/` | **报错** `Cannot find module …\agent-sdk\test`（Node 24 不再接受目录参数）；改 `node --test test/*.mjs` 可跑 | 实测 |
| agent-sdk 92 用例 | `node --test --test-timeout=20000 test/*.mjs` | **pass 87 / fail 3 / cancelled 2**，38.2 s；失败：`test-cc-parity.mjs` 2 例（Bash 后台、Monitor）、`test-node-tools.mjs:64` 1 例（dist 顶层 index 不应 import `node:`）；2 例 20 s 超时（无 `--test-timeout` 时整体挂住） | 实测 |
| 记忆引擎脚本测试 | `node scripts/mem-v2-store-test.js` | **18/18 通过**（exit 0） | 实测 |
| 同 | `node scripts/mem-v2-engine-test.js` | 18/26（exit 1，`bodyHardChars is not a function`，导出与测试不同步） | 实测 |
| 同 | `node scripts/redline-guard-test.js` | 28/30（exit 1，warn 的 `additionalContext` 断言） | 实测 |
| 同 | `node scripts/mem-v2-tools-test.js` | 10/32（exit 1，`review_split` 等断言） | 实测 |
| POSIX 假设 | `scripts/mem-v2-engine-test.js:13` 等 | 测试硬编码 `/tmp/...`，Windows 下落到 `D:\tmp`，属非跨平台 | 代码审读 |
| 未做 | 未运行 Electron 桌面（需完整 install 脚本 + 原生模块 sherpa-onnx/whisper 模型下载）；未起 FxTwitter 式真实模型对话（无 API key） | 未验证 |

**结论**：仓库有测试资产但**无 CI、非全绿、测试脚本不跨平台**；在 Windows 上只能确认存储层（store）与新 agent-sdk 核心 loop（mock provider）可用。作者主环境推断为 macOS（`dist:mac` 优先、`brew install whisper-cpp`、`docs` 注释大量 macOS 路径），**推算**。

## §4 yy 现状 × aibutler 对照

yy 数字来自 `docs/generated/facts.md`（HEAD `09a3b53`：生产 451 文件/87,443 行、测试 318 文件/70,412 行、45 包、50 工具、1,447 Test）。

| 维度 | aibutler | yy 现状（file:line） | 差距/评价 |
|---|---|---|---|
| 形态 | Electron 33 + 原生 JS（300+ 文件），`main.js` 2,636 行单体 | Go + MyGo 原生桌面，单二进制；`internal/app` 等 45 包 | yy 部署/体积占优；aibutler 前端生态重、原生依赖多（Electron + onnx + whisper） |
| 记忆底座 | SQLite 单文件（node-sqlite3-wasm）+ 命题图 + 向量 + 扩散；`nodes/edges/pinned/redlines/history/vectors/utterances…` | Markdown 笔记（frontmatter：type/description/created/updated）+ `MEMORY.md` 索引，global/project 两域，无 DB/无向量（`internal/memory/memory.go:1-11,38-51`） | **结构性差距**：yy 无检索排序、无冲突/推翻、无修订史、无证据锚点；aibutler 有完整证据链 |
| 记忆预算 | 常驻内存 ∝ 节点数；body 冷读；多语言变体独立评分 | 单笔记 ≤16 KB、100 条/域、索引 ≤4 KB、整块 ≤10 KB（`memory.go:38-51`） | yy 用硬预算防膨胀（更朴素可控）；aibutler 用分档/冷热/FACT 治理；两条路线可混合 |
| 记忆工具 | 6 常用 + `memory_admin` 18 op（claim/锚点/判定标注/doctor） | `memory_read/search/list/write/delete` + `worklog_*`（`toolsurface/groups.go:64-67`） | yy 缺「按 claim 检索」「superseded 提示」「健康体检」 |
| 治理/规则 | 引擎强制：save-first、query-first、红线 PreToolUse（正则）+ 写法校验 + 纠错三级升级（账本→动作钩子→红线）+ 错误日志同批 | 审批分级（approval/policy/guard）+ 用户 shell hooks（`internal/hooks/hooks.go:1-30`：on_session_start/pre_bash/pre_tool/post_tool/…）+ sandbox/ossandbox | yy 强在 OS 级隔离与审批流；弱在「学习型规则」：没有纠错账本、没有规则改写/升级、没有动作时刻注入记忆 |
| 钩子 | 每人格 `hooks.json`（工具名:正则 → 注入/拦截），可热读 | 用户 hooks.json（shell 命令，matcher 按工具名） | yy 可把「规则→动作前注入」做成内置而非外部 shell |
| 推理层 | 自研 `@butler/agent-sdk`（Vercel AI SDK，drop-in claude-agent-sdk，多 provider，subagent/background/workflow vm/Monitor/Skill/MCP） | agent-framework-go（Chat/Responses 适配）+ 自研 orchestrator（DAG/任务契约/role/sched）+ research/fanout + run_script(goja) | 两者都有子代理/后台/工作流；aibutler 的 workflow `node:vm` + `journal.jsonl` 幂等重放可借；yy 已有自己的 orchestrator，不必换 |
| 插件/扩展 | 单 JSON 插件（UI+commands+原语）+ iframe 沙箱 + net 白名单 + vault + 投递验签 + 热装 | skills（SKILL.md 安装运行）+ MCP（gateway `request_tools`）+ `run_script`（goja） | aibutler「AI 写小工具即装即用、带 UI 与权限白名单」体验更强；yy 插件化弱，但沙箱/审批已有底座 |
| 通道 | 桌面 + Telegram/飞书/钉钉/企微/Discord/Slack/LINE(relay) + agent bus + 本地 HTTP API | 桌面 + 手机 Android 遥控（relay）+ SSH/远程；**无任何 IM 通道**（Go 源码 rg telegram/feishu/dingtalk/discord/slack 0 命中） | **产品缺口**：yy 不能从 IM 被戳醒；aibutler 的本地 `/v1/poke` 是低门槛替代（127.0.0.1 单接口） |
| 外部触发/自维护 | `/v1/poke` + `idempotency_key`；`idle-watcher.js`/`reminders.js`/`checkup-gate.js`/`compact-gate.js` 后台自维护与自压缩交接 | 无本地 HTTP 触发口；有 `internal/compact` 压缩、无心跳/空闲自维护 | 可借「poke + 幂等键」小入口（yy 定位可做成 CLI/本地 API 触发一次任务） |
| 上下文压缩/交接 | compact-gate + handoff 笔记 + 新会话续线程 + 后台 recycle | `internal/compact`；会话持久在 transcript/session | yy 可借「handoff 笔记格式 + pre_compact 钩子」 |
| 语音 | whisper.cpp/sherpa-onnx 本地语音输入 | 无 | 非 yy 重点 |
| 仓库卫生 | 40 MB：monologue 28.7 MB + docs-versions 21.9 MB 堆积；单作者、无 CI；agent-sdk UNLICENSED | 文档门禁 D0–D13、facts 自动生成、golden、CI 10 作业 | yy 治理明显更严；aibutler 不宜作为工程模板照抄 |

## §5 可借清单（按性价比排序，均为推算）

| 级别 | 借什么 | aibutler 出处 | 怎么落到 yy | 估算 |
|---|---|---|---|---|
| **P0** | **纠错三级升级（错题账）** | `core/rule-ledger.js`（136 行）+ `redline-guard.js`（246 行）+ `memory-tools-v2.js` 的 `corrected` 参数 | yy 在 `internal/memory` 加 `rule-ledger.jsonl` 同类账本：模型在 `memory_write` 标 `corrected`，达到 2 次把「动作前提醒」写入 hooks，3 次升为 pre_tool 硬拒；不改现有审批流，纯新增 | 300–500 行 Go + 测试（推算） |
| **P0** | **红线触发模式校验 + 错误日志同批** | `redline-guard.js:44-60`（`validateTrigger`、`ok/enforced` 三态）+ `error_log` 表 | yy 现有 `hooks.PreTool`/policy 是 shell 脚本；在记忆笔记加 `trigger: Tool:regex` 元数据，加载时校验并回显，命中打回同时落 `.yy/errors.jsonl` | 150–250 行（推算） |
| **P1** | **命题式条目 + supersedes/anchors** | `memory-schema-v2.sql` 注释、`memory-tools-v2.js:9-17` | 不引入 SQLite：给 yy 记忆 frontmatter 增 `claim`/`supersedes`/`anchors`/`status`/`projects` 字段，渲染 `MEMORY.md` 时标注 `⛔superseded` / `↳ verify: path:line`；检索仍用现有 `memory_search`（关键词）但加一句「先查后做」 | 200–350 行（推算） |
| **P1** | **本地 `POST /v1/poke` 触发口** | `personal/plugins/local-api.js`（114 行，64 KB 上限、10 min/500 LRU 幂等、仅 127.0.0.1） | yy 已有 HTTP/WS 经验（relay）；加一个仅回环的本地入口触发某个会话/任务，若对外必须先补 token（aibutler 注释自己承认） | 100–200 行（推算） |
| **P2** | **插件原语白名单 + 外部投递验签** | README 插件节、`scripts/sign-package.js`、`personal/renderer/sandbox.js` | yy 的 `run_script`（goja）如要开放第三方脚本，可借「固定原语列表 + net allowlist + 密钥由宿主代持 + 签名」四件套 | 视插件规划 |
| **P2** | **多语言记忆节点（同键挂译文）** | `nodes.translations`/`body_i18n`（schema:36-44） | yy 记忆条目可选加 `zh`/`en` 译文，索引按语言选显示 | 小 |
| **P2** | **背景自维护/压缩交接** | `idle-watcher.js`、`compact-gate.js`、`checkup-gate.js` | 在 yy `compact` 前后挂钩子：pre_compact 写 handoff，idle 时做记忆体检提示 | 中 |
| **不借** | Electron/JS 壳、SQLite 图数据库整套、monologue/docs-versions 仓库方式、`agent-sdk`（UNLICENSED）、IM 通道全家桶 | — | 许可与定位不符；yy 已有 Go 单二进制、orchestrator、sandbox | — |

## §6 风险与边界

| 风险 | 说明 | 证据等级 |
|---|---|---|
| 许可 | 根 Apache-2.0，但 `agent-sdk/package.json` 明确 `"license": "UNLICENSED"`、`private: true`；**不能直接复制 agent-sdk 代码**；借鉴思路/自研实现更稳 | 代码审读 |
| 单点维护 | 单作者 128 commits、20★、0 issue；无 CI、测试并非全绿；不宜作为长期依赖 | 实测 |
| Windows 可用性 | Node 24 下 `npm test` 脚本目录参数报错；脚本测试硬编码 `/tmp`；electron 原生模块（sherpa-onnx-node/onnx）未实测安装；打包 exe 未运行验证 | 实测 + 未验证 |
| 仓库体积 | 40.8 MB 里 monologue + docs-versions 约 50 MB（未压缩），clone 慢、噪声大；提取思想不需要它们 | 实测 |
| 设计偏个人 | 记忆 schema 注释里大量「对 AI 可见语义」「库里 1,450 节点/974 provisional」等作者私有库调参；照搬阈值可能水土不服 | 代码审读 |
| 安全模型简略 | `/v1/poke` 仅靠绑回环，无 token/来源校验（注释自认）；记忆/插件能开 `web`、`mail`、`db` 原语，若接 IM 通道攻面大 | 代码审读 |
| yy 并行改动 | 本次基线 `09a3b53`，工作树有他人改动；落地前须重新 `git status`/核实行号 | 实测 |

## §7 未验证项

1. 未跑 Electron 桌面本体（未装 electron 二进制与原生模块、未启动窗口、未验证 Windows 打包）。
2. 未用真实模型跑端到端对话（无 API key；agent-sdk 测试用 mock provider）。
3. 未复现作者注释里的检索命中率/置信度调参结论（只读代码与注释，未跑 `lab-*` 实验脚本）。
4. 未验证 159 个 `personal/test-*.js` 在 Windows 下的通过率（仅抽跑 4 个 scripts 测试）。
5. 未验证 SQLite（node-sqlite3-wasm）在 Windows 的并发/事务行为与向量 BLOB 体积。
6. 未验证插件沙箱的实际隔离强度（只读 `sandbox.js` 注释与 README）。
7. 未抓取 GitHub issue/PR 历史（0 open issue 不代表没有已关 issue）；未审计其 memory 引擎注释中引用的私有库数据。

## §8 下一步（回数字继续）

1. **落 P0-1**：在 yy 新增 `internal/memory/ledger.go`（错题账）+ pre_tool 注入/硬拒钩子 + 测试（不依赖外部项目，自研实现）。
2. **落 P0-2**：给 yy 记忆条目增 `claim/supersedes/anchors/status` 元数据字段与 `MEMORY.md` 渲染标注，补 `memory_write corrected` 标记。
3. **落 P1 本地触发口**：给 yy 加仅 127.0.0.1 的 `/v1/poke` 等价入口（或 CLI `yy poke`），带 `idempotency_key` 去重与 token（如对外）。
4. 写一份对比实验：用 yy 现有 `internal/memory` 搭 50–100 条模拟记忆，测「加 claim/anchors/superseded 元数据」前后的检索/冲突识别效果（对齐作者「先量再改」）。
5. 若要做插件化：先出「run_script/goja 原语白名单 + net allowlist + 外部脚本验签」设计稿，再决定是否采用 aibutler 的 JSON 插件包模型。
