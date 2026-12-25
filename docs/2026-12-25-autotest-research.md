# 自动化测试仓库调研：MeterSphere / Midscene.js / Hercules / qa-agent / Auto Inspector

- **日期**：2026-12-25 · **yy 基线**：`cd0d7ad`（工作树含并行会话改动；facts：生产 514 文件/98,365 行、测试 390/82,391、50 工具、1,694 Test）
- **对象**：来自截图 5 个仓库，已克隆到 `D:\github\autotest\`（`midscene`、`testzeus-hercules`、`qa-agent`、`auto-inspector`、`metersphere`）
- **获取方式**：`qa-agent`、`auto-inspector` 全量 clone；`midscene`、`testzeus-hercules` `--depth 1 --single-branch`；`metersphere` 两次 `git clone --depth 1` 失败（8 min `early EOF` / 15 min 超时）后改用 `codeload` `v3.x` zip 快照解压（146.3 MB / 4,742 文件，**无 `.git`**，历史数据取自 GitHub API）
- **证据等级**：所有规模/star/许可为**实测**（本机脚本 + GitHub API + 计划内命令）；file:line 为**代码审读**（本轮主会话复核了关键项，其余来自并行只读子审查）；README 宣称与 benchmark 均标注来源。**5 个项目均未安装依赖、未运行任何测试或真实模型**。

---

## §0 结论先行

| 仓库 | 定位（读码核实） | 许可 | 热度/活跃（2026-12-25 API） | 一句话结论 |
|---|---|---|---|---|
| **Midscene.js** | 视觉驱动（截图优先，DOM 可选）多端 E2E：Web/Playwright/Puppeteer、Android、iOS、Harmony、桌面 | MIT（ByteDance） | 16,079★ / 1,265 fork / 32 issue；v1.21.2（12-22）；最新提交 12-25 | **5 个里最值得直接评估采用**：活跃、MIT、测试最厚、跨端最全；代价是强依赖 VL 模型与 token 成本 |
| **Hercules**（testzeus-hercules） | 自然语言 E2E QA 引擎：LangGraph 双层状态机 + Set-of-Mark 定位 + 置信门 + 证据链 + MCP/daemon/CLI/UI | Apache-2.0 | 1,297★ / 225 fork / 11 issue；v2.3.2（12-22）；最新提交 12-22 | **架构最完整、最像「测试产品」**，但官方只支持 macOS/Linux，Windows 多处 POSIX-only；遥测默认开 |
| **qa-agent**（Bug0 AI） | Playwright 之上的 AI 回归库：`runSteps` + Redis 缓存回放 + 失败回退 AI + 双模型断言 + CUA | FSL-1.1-ALv2（2 年后转 Apache-2.0，禁止竞争性使用） | 1,362★ / 194 fork / 39 issue；无 release；最后 push 2026-09-25；最后一次代码改动 2026-06-16 | **点子多、工程质量弱**：包名 `passmark` 与文档 `@bug0/ai` 不一致、无 CI、测试全 mock、`new Function` 执行缓存、缓存键有 bug |
| **Auto Inspector** | 自治 Web 测试 Agent：Manager/Evaluation 两个手写 Agent + SoM DOM 标注 + VNC 浏览器容器 | 根 Apache-2.0；`backend/package.json` 为 UNLICENSED（冲突） | 261★ / 23 fork / 4 issue；无 release；44 提交全部在 2025-02-04..14，**停更近 2 年** | **只适合当参考骨架**：76 行脚手架测试、gpt-4o 硬编码、无鉴权/无持久化/无报告、评测器偏判通过 |
| **MeterSphere**（v3.x） | Java 测试管理平台（用例/评审/测试计划/缺陷/API 测试），AI 仅「对话助手 + 模板式用例生成」 | GPLv3 + 附加条款（不得改 Logo、维护者可再许可、贡献可商用） | 13,697★ / 2,853 fork / 1 issue；v3.6.11-lts（12-11）；最新提交 12-17 | **与其余四个不同赛道**：重型 Java 单体 + 多中间件，AI 无 agent/MCP/视觉；小团队/嵌入式不划算，可借流程模型 |

**截图推荐语 vs 实况**：截图写 MeterSphere「团队级平台升级」——成立但仅企业/团队级，CE 无性能/UI 测试视图；Midscene「UI 多变的 Web/多端」——成立；Hercules「零代码全类型覆盖」——Web/API/DB 文案成立但强依赖模型、Windows 不稳；qa-agent「已有自动化资产」——Playwright 资产可复用但需 Anthropic+Google 双付费 key 与 Redis；Auto Inspector「小团队快速回归」——**不成立**（停更、无报告、无持久化）。

---

## §1 获取与规模实测

计数口径：脚本按扩展名统计 `.ts/.tsx/.js/.mjs/.vue/.java/.py` 等代码文件，跳过 `.git/node_modules/dist/build/target/.venv` 等；测试按文件名/目录（`tests/`、`__tests__`、`*.test.*`、`*_test.py`、`Test.java` 等）归类；**含注释与空行**。

| 仓库 | HEAD / 版本 | 语言 | 生产文件 / 行 | 测试文件 / 行 | 测试/生产 | 备注 |
|---|---|---|---:|---:|---:|---|
| midscene | `4f30de74`（2026-12-25）；v1.21.2 | TS/TSX | 1,139 文件 / **213,036** 行 | 1,039 文件 / **246,066** 行 | 1.16 | 23 packages + 9 apps；测试含 881 文件/约 6,724 个 `it()/test()`（子审查计数） |
| testzeus-hercules | `33a3d956`（2026-12-22）；v2.3.2 | Python + React UI | 345 文件 / **85,724** 行 | 266 文件 / **50,125** 行 | 0.58 | Python 243 文件/65,165 行；UI TS/TSX 26,146 行；175 个 `test_*.py`/约 2,295 测试函数 |
| qa-agent | `891f5df1`（2026-09-25）；package 1.0.16 | TS | 28 文件 / **7,917** 行 | 13 文件 / **2,075** 行 | 0.26 | 13 个测试文件/166 个 `it`；无 CI、无 release |
| auto-inspector | `fce1b355`（2025-02-14） | TS（NestJS） | 46 文件 / **2,905** 行 | 6 文件 / **95** 行 | 0.03 | 测试全为脚手架模板，e2e 必挂（导入路径错） |
| metersphere | v3.x 快照（无 `.git`）；最新 release v3.6.11-lts | Java 21 + Vue 3 | 3,247 文件 / **552,471** 行 | 246 文件 / **68,756** 行 | 0.12 | Java 309,794 + Vue 185,189 + TS 54,864 + TSX 1,438 + JS 等 |

> 注：metersphere 的 `git clone` 失败原因未定位（`early EOF` + 15 min 无输出，同网络下载 codeload zip 23 s 完成），故其提交历史、CI 历史未核；仓库规模与文件列表以 v3.x 快照为准。

---

## §2 逐仓库深度审读

### 2.1 Midscene.js（`web-infra-dev/midscene`，MIT，v1.21.2）

- **技术栈**：pnpm 9.3 + Nx 24，Node `^20.19 || ^22.12 || >=24`；`packages/core/package.json` 依赖 `openai@6.3.0`、`@ui-tars/action-parser`、`zod`、`sharp`、`undici`；无 LangChain 类重框架。23 packages（`core`、`web-integration`、`android`、`ios`、`harmony`、`computer*`、`cli`、`test`、`shared`、`visualizer`、`playground*`、`recorder`、`connect`、`webdriver`、`benchmark-grounding`）+ 9 apps（`studio` Electron、`report`、`chrome-extension`、`site` 等）。
- **Agent 内核**：**截图优先的 VLM**。`packages/core/src/ai-model/workflows/planning/standard-planning.ts:251` 发送 base64 截图；`insight.ts:19-22` 默认 `domIncluded:false`，仅显式开启才把元素树转文本追加（`tasks.ts:1117-1125`）。主循环 `executeAiAct`（`agent.ts:1337`）→ `runAction`（`tasks.ts:560`）→ `while(true)`（`tasks.ts:695`）每轮 Planning → 规划转可执行任务（`tasks.ts:929`，先试 xpath 缓存 `task-builder.ts:549-557`）→ 执行 → 反馈，规划轮上限默认 20（`model-adapter/planning.ts:15`）。
- **模型**：15 组适配器覆盖 26 family（`models/registry.ts:25`），协议仅 `openai-chat | openai-responses`；未设 family 走默认 OpenAI 兼容适配器（`models/default.ts:3`），配 `MIDSCENE_MODEL_{BASE_URL,API_KEY,NAME}`；**locate 强制要求 VL family**（`model-config-manager.ts:151-155`），planning/locate/insight 可分别配模型。
- **动作/缓存/容错**：各端 `defineAction` 注入（`device/index.ts:348`）：tap/hover/input/keyboardPress/scroll/拖拽/longPress/swipe/pinch/clearInput/sleep；Web 另有 Navigate/Reload、Android 有 RunAdbShell；高层 `act/waitFor/assert/query/locate`；YAML 项 `aiAct/aiAssert/aiWaitFor/javascript/sleep`。`TaskCache`（`task-cache.ts:89`）按 prompt 存 plan 与 Web xpath，策略 read-only/read-write/write-only，落 `midscene_run/cache`，**命中后执行失败会失效重规划**；query/assert 不缓存；**无录制回放**（Studio/recorder 录制后由 LLM 生成 Playwright/YAML/Markdown）。请求重试、解析失败语义重试、上下文重试 3 次。
- **测试与评测**：17 个 workflow；`ci.yml` 单测不带 API key，`ai.yml`/`ai-unit-test.yml`/`android-emulator`/`ios-simulator`/`windows-desktop` 跑真模型。Benchmark 200 题（100 Web + 100 移动，167 题改编 + 33 题自编；文档称 2026-11-23~12-22 团队自测 35 个模型），**只评定位 grounding，不评端到端成功率**；README 成本表按截图 token 与公开单价估算。
- **限制**：必须视觉模型；多轮 act 重复发图无预算护栏；Android 需 adb + prebuild 从 GitHub 下 scrcpy-server/yadb；iOS 需 macOS + Xcode（`ios/src/utils.ts:41-47`）；桌面需原生 helper；`scripts/dev-prepare.js` 用 `fs.symlinkSync` 非 junction，Windows 非管理员可能失败；全仓未见 posthog/sentry 等遥测引用（子审查 grep 0 命中）。
- **Windows 判断（代码审读，未跑）**：有 `windows-desktop.yml`（windows-2022）与 win32 原生构建目标，理论可跑；首装需全量 Nx 构建 + 外网下载，耗时与软链权限是主要风险。

### 2.2 Hercules（`test-zeus-ai/testzeus-hercules`，Apache-2.0，v2.3.2）

- **技术栈**：Python `>=3.13,<3.16`；Playwright 1.65–1.67、LangGraph ≥1.2、pydantic v2、Starlette/uvicorn、`mcp>=2.3`、SQLAlchemy、httpx、pillow；LLM 走自写 httpx 客户端调 OpenAI chat-completions（`llm/providers.py:1-6`）。UI = React 19.3 + Vite 8 + TanStack Query + wouter（63 个 vitest 文件）；UI 需 `scripts/build_ui.sh` 构建（`pyproject.toml:105`）。
- **内核（双层 LangGraph 状态机）**：`engine/run_graph.py:435-444` prepare→step→finalize，步骤串行（`:809`），finalize 写 `run.json/junit.xml`（`:1019-1083`），`_run_status` 仅全 passed 才 passed（`:1191-1198`）。步图 `engine/step_graph.py:457-496`：interpret → direct 或 perceive → decide → gate → act → verify/service/quality/mobile → recover/reread → END；interpret 把自然语言步解析为 27 种 StepIntent（`engine/intent.py:64-91`，`LLMInterpreter` `:862`）。
- **定位与验证**：Set-of-Mark —— `perceive/snapshot.py:429` DOM 扫描（`walker.js` 穿 iframe/shadow）+ 截图贴编号，decider 从候选文本选（`decide/locate.py:1-26`）；**置信门** `decide/gate.py:19-20`（JEV 0.5 / Clef 0.6 / 本地 0.6），不足则 recover 重拍/换候选，耗尽 reread 或 fail。字面/URL/可见/文件检查由**代码判**（`verify.py:26`）；语义/视觉由模型打分，阈值 0.7（`judge.py:23`）与 0.6（`step_graph.py:140`），**灰区 unverified 不算过**（`step_graph.py:1970-1977`）。证据目录 `evidence.py:1-20`（`steps/<n>/plain.jpg、som.jpg、observation.txt、decisions.jsonl`，截图前遮密钥 `screen_guard.py:324`）。
- **对外协议**：`hercules mcp`（stdio shim，`mcp/shim.py:58-150`）共 **39 个 MCP 工具**（`mcp/specs.py:186` 起 29 个 + `explore_specs.py:91` 起 10 个），全部转发本地 daemon HTTP；daemon（`daemon/app.py:1139-1235`）提供 `/api/runs`、SSE、`/screencast` WS、`/approve`、`/api/cases`、`/api/plans`、`/openapi.json`，默认 `127.0.0.1:7373` 并校验 Host/Origin/Bearer/session（`security.py:1-17`）。`hercules init --agent claude|codex|cursor|copilot|gemini|generic` 直接写 `.mcp.json`、`.cursor/mcp.json`、`.vscode/mcp.json`、`.gemini/settings.json`、skills、`AGENTS.md`（`cli/init.py:1-11`）。CLI：setup/doctor/run/plan/ui/import(v1|openapi|doc)/export/scan/explore/cloud/serve/worker/mcp/init。
- **执行环境/质量**：Playwright 异步，支持 chromium/chrome/msedge/firefox/webkit（`browser_options.py:40-42`）、远程 `HERCULES_CDP_ENDPOINT`、远程农场以导出 pytest/saucectl 接 Hearth/BrowserStack/TestMu/WebRouter（本仓仅客户端）。Dockerfile（node+py3.13+uv+Chromium+nuclei 3.11.1，非 root）；compose 绑 `127.0.0.1:7373`。`bench/`：30 场景离线 Demo Shop（manifest 标 expected_status/fail_step）+ 78 场景公开站 + seeded bugs 演示站，结果目录被 gitignore，**无已提交评测结果**。
- **坑**：无模型不退化为规则模式（`cli/run.py:14-21`）；16 GB 内存起、Ollama 默认 4k context 不够（`MANUAL_TESTING_FINDINGS.md`）；每步至少 1 次模型调用；daemon 默认并行 1、上限 8；**遥测默认开 PostHog**（`kernel/telemetry.py:36-49`，`--no-telemetry`/`DO_NOT_TRACK`/config 可关）；`pyproject` classifier 仅 macOS/Linux；Windows 已做 guard 的有 nuclei/cloud runner/browser process，但 `explore/ledger.py:15` 顶层 `import fcntl`、`daemon/manager.py:435,437,495`（`start_new_session=True`/`pass_fds`/`os.killpg`）、`mcp/daemon_client.py:94`、`cli/keys.py:148`（`os.fchmod`）等会失败。

### 2.3 qa-agent（`bug0inc/qa-agent`，FSL-1.1-ALv2，package `passmark` 1.0.16）

- **身份漂移（实测）**：README 让你 `npm install @bug0/ai`，但 `package.json:2` 的 name 是 `passmark`，错误信息用 `passmark`（`config.ts:151`），`PASSMARK_LOG_LEVEL` 才是真环境变量（`logger.ts:5`）；`CHANGELOG` 宣称的 `generatePlaywrightTest` 在源码中不存在（rg 0 命中）。113 commits、首次 2026-03-29、最后一次代码改动 2026-06-16、9 月只改 README；**无 CI、无 release**。
- **许可**：`LICENSE.md` FSL-1.1-ALv2（`LinearBytes Inc.`）：允许内部使用/非商业/对客专业服务，**禁止竞争性使用**（替代本软件或同功能产品），每版本发布两年后转 Apache-2.0。
- **机制**：不用 `ai` fixture；`runSteps` 显式收 `page/test/expect`（`src/index.ts:91`），主流程 `index.ts:165-577`：占位符 → 脚本步 → CUA → Redis 缓存 → AI。AI 只读 `ariaSnapshot(mode:"ai")`（`tools.ts:284-287`），20+ zod 工具（aria-ref）执行动作，单步最多 25 次/180 s（`constants.ts:10,18`）。缓存 key `step:{userFlow}:{step.description}`（`index.ts:356,538`），仅单工具调用写入；命中后拼代码字符串用 `new Function` 执行（`index.ts:373-414`），再 `verifyActionEffect` 比对前后快照（`utils:370-390`），无变化/异常则回退 AI（`index.ts:451`）= 自愈。**缓存键不含 URL/模型、无 TTL**；写入名 `selectOption`（`tools.ts:480`）读取名 `select-option`（`index.ts:385`）不匹配；缓存拼接仅转义单引号（`index.ts:369`）→ 污染缓存可致 Node 内代码执行。
- **断言/CUA/脚本**：Claude 与 Gemini 并行（`assertion.ts:308`），一致取 AND，分歧默认调 arbiter（`gemini-3.1-pro`，`:317-345`），Claude 结果另需一次结构化调用（`:174-198`）→ **每次断言 ≥3 次模型调用**，失败重试 1 次（`:378`）；`waitUntil` 每 1–10 s 截图调模型。CUA 用 OpenAI Responses `{type:"computer"}`（`cua/loop.ts:89-176`），模型锁 `gpt-5.5`（`config.ts:149`）。`utils/secure-script-runner.ts` 2,521 行是 **acorn AST 白名单解释器**（不是 vm 沙箱），禁 `constructor/__proto__`，fetch 拦 localhost/私网（`:560-595`）但未拦 `169.254.169.254` 且不校验重定向（代码审读）。
- **测试**：13 个 vitest 文件/166 个 `it`，集成测试全部 `vi.mock`（`run-steps.test.ts:1-99`），无真实模型/浏览器用例。

### 2.4 Auto Inspector（`agentlabs-dev/auto-inspector`，根 Apache-2.0 / backend UNLICENSED）

- **现状**：44 commits 全部在 2025-02-04 至 02-14 十天内，之后无提交；唯一未合并分支 `origin/feat/gui-reporting` 停在 2025-02-11（"wip - Socket reporting working"）。Node 20 + NestJS 10 + LangChain 0.3.15 + Playwright 1.50.1；无 agent 框架，`ManagerAgent`/`EvaluationAgent` 手写，只用 `ChatOpenAI` + `JsonOutputParser`（`openai4o.ts:11-24`）。
- **机制**：Manager `manager-agent.ts:112-161` `while(!isCompleted)` → `defineNextTask()`（188-231）把截图 + DOM 文本发给 LLM，解析 `{currentState:{memory,nextGoal}, actions[]}`（`manager-agent.types.ts:96-103`）→ `executeTask()`（233-273）逐动作执行（间隔 1 s，比对 DOM 指纹 `dom-service.ts:93-128`）；动作仅 click/fill/scroll/goToUrl/triggerSuccess/triggerFailure（`manager-agent.prompt.ts:169-175`），`maxActionsPerTask=4`、`maxRetries=3`（`manager-agent.config.ts:1-2`）。Evaluation（`evaluation-agent.ts:20-53`）只把最终截图 + 历史 + user story 给 LLM，输出 `{status, reason}`，prompt **明说信息不足默认 completed**（`evaluation-agent.prompt.ts:37-39`）→ 偏判通过。所谓「规格驱动」只有 `start_url` + `user_story` 字符串（`run-from-file.ts:17-31`），无 spec/断言/报告文件。
- **SoM 实现**：`dom-service.ts`（901 行）页面内注入标注：可见/顶层/可交互元素 → `highlightIndex` → 彩色框编号（320-429）→ 序列化 `[index]__<tag 属性>text</tag>`（45-61 属性白名单含 `value`）；支持 shadow DOM 与同源 iframe；稳定等待仅 `waitForTimeout(1500)`。点击/输入全按坐标 `mouse.click/keyboard.type`；`PLAYWRIGHT_WS_ENDPOINT` 可连独立 `playwright-server`（Playwright 1.50.1 + Xvfb + x11vnc + noVNC）。
- **部署/质量**：`docker-compose.yml` 3 服务（playwright 5900/6080/9222、backend 3000、frontend 80），**无 DB/Redis/volume**，均以 dev 模式启动；仅 `OPENAI_API_KEY` + `PLAYWRIGHT_WS_ENDPOINT`，模型硬编码 `gpt-4o`（`openai4o.ts:12`）；`@langchain/openai` 未列入 `backend/package.json` 依赖；无持久化（`InMemoryFileSystem`、`JobsService` 空类）；`POST /jobs/test.run` fire-and-forget；`run-from-file` 每例新建浏览器+LLM 但从不 close；API 无鉴权 + `cors:true`，VNC 密码硬编码。测试仅 76 行脚手架（e2e 导入不存在路径），无 `.github`。

### 2.5 MeterSphere（`metersphere/metersphere`，v3.x，GPLv3 + 附加条款）

- **版本/许可**：`pom.xml` Spring Boot 3.5.16、revision 3.x、Java 21、Spring AI 1.1.8、Node v20.8.1 + pnpm 8.4.0；前端 `frontend/package.json` version 3.1.0 与 revision 3.x 不一致。`LICENSE` 为 GPLv3 + 附加条款（不得移除/修改 Logo 与版权；维护者可改许可；贡献可被 FIT2CLOUD 商用）；`README-EN.md` 只写 GPLv3，口径不一致。仓库无商业授权校验实现。
- **模块**：单体 Spring Boot 多模块：`backend/services/` = api-test（542 文件/44.5k 行）、system-setting（485/31.6k，含 AI 配置）、case-management（238/19.6k，功能用例/评审/XMind）、project-management（234/14.2k）、test-plan（214/18k）、bug-management（73/7k）、dashboard（20/2.6k）；`framework/` = ai-engine（18 main java + 1 test）、domain（444，MyBatis + Flyway）、plugin（61，pf4j SPI）、sdk（128）、provider（17）。依赖 MySQL + Redis + MinIO + Kafka + JMeter；Shiro + MyBatis + Flyway + Quartz；前端 Vue 3.4.31/Vite 6/TS 5.4/Arco+ElementPlus。
- **AI 实况（重点）**：`framework/ai-engine` 基于 Spring AI，`AIModelType` 枚举 DeepSeek/OpenAI/ZhiPu/QianFan/Ollama，但 `models/` 只有 DeepSeek、OpenAI、智谱 3 个实现；管理员在 `/ai/config`（`SystemAIConfigController.java:23`）填 key/url/模型名存 `ai_model_source`（`V3.6.4_1__ga_ddl.sql:4-22`）→ **必须外部模型付费 key**。能力只有：① 通用对话助手抽屉（`navbar/index.vue:59-60`，仅配模型时显示）+ `/ai/conversation/chat`（`AiConversationController.java:23`）；② 功能用例生成 `/functional/case/ai/chat|transform|batch/save`（`FunctionalCaseAIController.java:23-57`，两次 LLM 调用 + 模板 `prompts/generate_step.st`、`generate_text.st`，用户配置存 `ai_user_prompt_config`）与接口用例生成 `/api/case/ai/*`（`ApiTestCaseAIController.java:20-57`，`apiCaseAiTemplate.vm` 125 行）。**有 `@Tool` 与 `ChatToolEngine` 但业务层未注入 tools；全仓 `mcp` 0 命中；`VISION/AUDIO` 仅枚举无实现；无 RAG/向量库/agent 循环。**
- **功能面**：测试管理全流程（用例/评审/计划/报告/缺陷/仪表盘）+ API 测试（定义/用例/场景/Mock/报告/JMeter/HAR）+ 插件 SPI 平台集成 + 钉钉/企微/飞书/邮件/Webhook 通知 + 项目级权限隔离。**前端无性能测试、UI 测试视图**；`LicenseService`/`UserXpackService` 在仓库无实现（仅测试 mock），`/license/validate` 返回空 DTO → 企业能力由运行时插件/商业版提供；CE 的 API 执行依赖仓库外 `task-runner`、`result-hub`（经 Kafka 回传）。
- **质量/部署**：后端 `src/test` 245 文件/60,118 行（Testcontainers 起 MySQL/Redis/MinIO/Kafka），前端 0 spec；CI 仅 codecov + frontend-build，正式构建在 Jenkinsfile；`commons.properties` 硬编码 `/opt/metersphere/...`、`/opt/jmeter`；仓库无 docker-compose，安装靠 1Panel/离线包；README-EN 称 64 位 Linux ≥8 GB 内存（未实测）。

---

## §3 横向对照矩阵

| 维度 | Midscene | Hercules | qa-agent | Auto Inspector | MeterSphere |
|---|---|---|---|---|---|
| 类型 | 视觉 E2E 框架/工具链 | 自然语言 QA 引擎（CLI/UI/MCP） | Playwright 回归库 | 自治理 Web 测试 Agent（演示级） | 测试管理平台 |
| 许可 | MIT | Apache-2.0 | FSL-1.1-ALv2（限竞争） | Apache-2.0（backend 标 UNLICENSED） | GPLv3 + 附加条款 |
| 运行时 | Node + pnpm/Nx | Python 3.13 + React UI | Node + Playwright | Node 20 NestJS + Docker + VNC | Java 21 + MySQL/Redis/MinIO/Kafka/JMeter |
| 模型接入 | 26 family / 自定义 OpenAI 兼容；**必须 VL** | OpenAI 兼容 / OpenRouter(JEV) / 本地 Ollama；按 egress 决定发不发图 | Anthropic + Google 双 key；另支持 Vercel/OpenRouter/OpenCodeZen/Cloudflare 网关 | 硬编码 gpt-4o | Spring AI：DeepSeek/OpenAI/智谱（枚举还有 2 个无实现） |
| 规格/输入 | YAML/JS/Playwright + `aiAct/aiAssert/aiWaitFor` + Gherkin(Beta) | `hercules plan` + lint(strict) + approve + cases/plans 存储 + import(v1/openapi/doc) | `runSteps`/`runUserFlow` 步骤数组 | `start_url` + `user_story` 字符串 | 用例库/评审/计划/缺陷 |
| 定位方式 | 截图 + VLM 坐标（可选 DOM） | Set-of-Mark（DOM 编号 + 截图） | ariaSnapshot + aria-ref 工具 | Set-of-Mark（DOM 高亮编号 + 坐标点击） | —（不执行 UI） |
| 判定方式 | 自然语言 `aiAssert`（模型判定） | 代码判定优先 + 模型阈值 0.6/0.7，灰区 unverified≠pass | Claude+Gemini 并行 + arbiter（prompt 从宽） | 单次 LLM 评判，默认偏 completed | —（仅报告） |
| 缓存/自愈 | plan + xpath 缓存，失败失效重规划；无回放 | 置信门 → recover/reread | Redis 缓存 `new Function` 回放 + 快照校验；失败回退 AI | 无 | 无 |
| 证据/报告 | `midscene_run` 含截图、report app、Studio | 每步截图/som/observation/decisions.jsonl（脱敏）+ junit.xml + run.json | 依赖 Playwright 报告/视频断言 | 仅 `{status, reason}`，无落盘 | 完整测试报告/仪表盘 |
| 对外接口 | CLI/Playwright/Vitest/Rstest/Chrome 扩展 | 39 MCP 工具 + daemon HTTP/SSE/WS + openapi + 为 6 种 coding agent 写配置 | 库 API（无 CLI/MCP） | HTTP API（无鉴权） | REST API + 插件 SPI |
| 自身测试 | 881 测试文件/约 6,724 用例，17 workflow | 175 文件/约 2,295 函数 + 63 vitest 文件 | 13 文件/166 用例，全 mock，无 CI | 76 行模板测试 | 245 文件/60k 行（Testcontainers） |
| Windows 可跑（代码审读） | 理论可跑（有 Windows CI，安装风险） | 仅 `hercules run` 主链路可能；daemon/MCP 踩 `fcntl`/POSIX 调用 | 库代码无平台分支；需 Redis + Playwright；`/tmp` 默认路径 | Docker Desktop 下勉强可用（大镜像、硬编码 localhost） | 前端可；后端原生需改配置，完整需 WSL2/Docker + 外置 runner |
| 活跃度 | 高（当日提交、周级 release） | 高（v2.3.2 12-22） | 停滞 3 个月+ | 停更近 2 年 | 高（LTS 月更） |

---

## §4 与 yy 的对照与可借鉴清单

yy 现状（`docs/generated/facts.md`：生产 514 文件/98,365 行、测试 390/82,391、50 工具、1,694 Test）：自带 `browser` 工具组 6 个（`browser_open`/`browser_snapshot`/`browser_click`/`browser_type`/`browser_eval`/`browser_screenshot`，`internal/tools/agent_tools.go:252-277`、`browsertools` 相关 `browsershot.go:19`），**没有**视觉定位、置信门、结构化的测试 spec/证据链/报告，也没有浏览器测试专用的缓存与判定层。这 5 个仓库正好把这块的坑都踩过一遍。

| 编号 | yy 可借 | 来源（证据） | 落点建议 |
|---|---|---|---|
| **P0-1** | **SoM + 置信门作为 browser 工具的 AI 定位层**：`browser_snapshot` 产出「元素编号 + 坐标 + 文本」SoM 列表，模型只选编号；定位/判定低置信时重拍或换候选，耗尽才失败 | Hercules `step_graph.py:457-496`、`gate.py:19-20`；Midscene `standard-planning.ts:251`、`agent.ts:1337` | `internal/tools` browser 组 + 新 `internal/webtest`（Go）；不新建浏览器引擎，复用现有 WebView2/浏览器工具 |
| **P0-2** | **判定分层 + 证据链**：字面/URL/文件/可见性由代码判；语义/视觉才交给模型并设阈值；**灰区 `unverified` 不算通过**；每步留脱敏截图/DOM/决策日志 + junit.xml | Hercules `verify.py:26`、`judge.py:23`、`evidence.py:1-20`、`screen_guard.py:324` | 新 `internal/webtest/evidence`；报告写入会话目录 + 归档；截图前对密码/OTP/卡号遮蔽 |
| **P0-3** | **规格驱动最小闭环**：`plan → lint(strict) → approve → run → export`；用例/计划可持久化，结果落 `junit.xml`；导入 OpenAPI/文档生成用例 | Hercules `cli/main.py:302-405`、`daemon/app.py:1139-1235`、`self_spec` 29 工具 | `internal/webtest/spec`（YAML/JSON schema + lint）；接现有 `/plan` 审批与会话 |
| **P0-4** | **把测试能力作为 MCP/CLI 暴露给其他 agent**：本地 daemon 绑 `127.0.0.1` + Host/Origin/Bearer/session 校验，`openapi.json`，并以 `init --agent` 写 `.mcp.json`/`AGENTS.md` | Hercules `security.py:1-17`、`cli/init.py:1-11` | yy 已有 MCP 客户端（`internal/mcp`）；可新增 `yy webtest` 子命令/MCP server 或将 spec 执行做成 skill |
| **P1-1** | **缓存回放的正确做法**：key 必含 `URL + 页面版本 + 模型 + 步骤`、TTL、沙箱解释执行（不用 `new Function`）、命中后必须做前后快照校验，失败/漂移回退 AI，不缓存 assert/query | qa-agent `index.ts:356,373-414,451`、`utils:370-390`（含反例：键不含 URL、无 TTL、`selectOption` 键名不匹配、单引号转义不完整） | `internal/webtest/cache`（若做）；与 yy 审批/审计绑定 |
| **P1-2** | **断言共识按需启用**：只在「模糊/高风险断言」时并行第二模型 + 仅分歧时仲裁，避免每次 3–4 次调用；仲裁模型不能与被仲裁模型同源；prompt 不得从宽 | qa-agent `assertion.ts:308,317-345,174-198`（反例：arbiter 也是 Gemini、prompt 从宽、每次 ≥3 次调用） | `internal/webtest/judge`；默认代码判定优先 |
| **P1-3** | **模型外发边界**：按 egress 决定是否发图；本地模型优先；DOM 序列化不要带 `value`（auto-inspector `dom-service.ts:45-61` 含 value）；遥测默认关 | Hercules `factory.py:1-18`、`settings.py:141`；auto-inspector `dom-service.ts:45-61`；hercules `kernel/telemetry.py:36-49`（默认开 PostHog，反例） | yy 已有审批/PII 外发；新增「测试截图/ DOM 外发前脱敏 + 清单」 |
| **P2-1** | **浏览器容器边界**：Playwright 独立容器 + WS 端点，可减少对主进程污染；但不是 yy 当前问题（yy 用 WebView2 + 系统浏览器） | auto-inspector `chromium-browser.ts:23-53`、`docker-compose.yml:1-34` | 仅作隔离设计参考 |
| **P2-2** | **产品化流程模型**：AI 生成用例带 `aiCreate` 标记、用户提示词配置存表可编辑、插件 SPI、系统-组织-项目三级权限 | metersphere `ai_user_prompt_config` 迁移、`FunctionalCaseAIService.java:160-227`、`framework/plugin` | 若 yy 未来做「测试用例工作台」再取，不进近期路线 |

**明确不借**：
- 不引入 5 个仓库的运行时（Node/Java/Python/Electron/NestJS/Docker 多容器）——yy 是 Go 单二进制，走「Go 原生实现 + 可选调用外部 CLI」。
- 不借 qa-agent 的 FSL 许可（竞争性使用限制）、`new Function` 执行缓存、mock-only 测试与无 CI 流程。
- 不借 auto-inspector 整体（停更、无鉴权、SSRF、VNC 硬编码密码、无持久化、评测偏通过、gpt-4o 硬编码）。
- 不借 MeterSphere（GPLv3 + 附加条款、5 个中间件 + `/opt` 硬编码 + 需外置 task-runner/result-hub + 企业版封锁 + AI 无 agent）。
- 不抄 Hercules 的 PostHog 默认遥测与 POSIX-only daemon（要抄只抄其协议设计，代码需重写）。
- 不抄 Midscene 的 Android/iOS/Harmony/桌面全套跨端实现（yy 只做 Windows + WebView2）。

---

## §5 未验证项

1. **所有 5 个项目均未安装依赖、未运行**（未 `pnpm i`/`uv sync`/`pip install`/`docker compose up`/`mvn`），无任何实测通过率、构建耗时、模型调用成本与质量数据。
2. `metersphere` 为 zip 快照，**无 `.git`**；其提交历史、CI 历史、release 与源码一致性未核；`git clone` 两次失败原因（网络/仓库侧）未定位。
3. Midscene benchmark（200 题/35 模型/成本表）来自文档宣称与团队自测，**未复现、未验证**；只评 grounding 不代表端到端通过率。
4. Hercules `bench/` 无已提交结果、Windows 结论来自静态代码审读（`import fcntl` 等），未实跑；MCP 39 工具列表来自 specs 计数，未逐个调用。
5. qa-agent 的 `@bug0/ai` npm 包是否存在/版本与源码一致未核；`page.screencast` 在 Playwright 1.59.1 可用性未核；真实缓存命中率与断言误判率未知。
6. Auto Inspector 的 `origin/feat/gui-reporting` 仅看提交信息与 diffstat，未读全量；Docker 镜像可达性未测。
7. 子审查给出的 file:line 与规模口径（如 midscene 881 测试文件/6,724 用例、hercules 39 MCP 工具）由并行只读审查统计，主会话只复核了许可、版本、包名、`fcntl`、测试统计与关键路径；未逐行复核所有行号。

---

## §6 下一步（回数字即可）

1. 出「yy 视觉 E2E 最小闭环」设计（SoM 快照 + 置信门 + 代码判定 & 模型判定分层 + 证据链 + junit.xml），对照 `internal/tools` browser 组，先设计不改生产代码。
2. 出「yy Web 测试 spec + lint + approve + report」设计与 schema（对照 Hercules plan/lint/approve/export 与 `daemon/app.py` API），给出门禁与测试清单。
3. 评估 yy 引入 Midscene 作为外部引擎的可行性（Node 依赖、`MIDSCENE_MODEL_*`、MIT 合规、Windows 安装成本）vs Go 原生 SoM 实现，给对比与推荐。
4. 出「测试缓存/断言共识/模型外发」三条规则设计（P1-1..P1-3），含反例清单：不得 `new Function` 执行缓存、缓存键含 URL+模型+TTL、仲裁模型异源、DOM 不带 value、遥测默认关。
5. 评估「测试能力作为 MCP server / CLI 子命令」给 yy 自身及其他 agent 调用（对照 hercules 39 MCP 工具 + `init --agent`），列最小工具集与审批面。
