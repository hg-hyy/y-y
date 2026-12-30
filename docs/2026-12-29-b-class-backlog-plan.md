# yy 远程端 B 类待补项清单与开发计划（Web + 手机端）

- 日期：2026-12-29；`as_of add1e40` + 两端 UI 原型落地批次（工作树未提交）
- 范围：`outputs/prototype-2026-12-29/{mobile,web}.html` 中标注为 B 类、以及原型落地验收时因远程接口/能力缺口未实现的 5 项
- 依据：功能缺口、交互成本、实现成本、风险与参照产品行为；**不使用本机自测数据推断使用率或收益**（来源：项目指令）
- 约束：不新增模型可见工具或组（远程工具由设备 scope 门控，模型工具面不变）；不削弱审批、红线、OS 沙箱、Untrusted 预览、签名与审计；模型密钥只在桌面端；远程审批无「记住允许」；新增远程工具一律先过产品准入审计（`docs/2026-12-19-product-discipline.md`）与安全模型（`docs/2026-12-19-security.md`）

## 1. 待补清单总览

| 编号 | 待补项 | 缺口根因（证据） | 影响端 | 优先级 | 依赖 | 阶段 |
|---|---|---|---|---|---|---|
| B1 | 会话摘要预览 `.sprev` + 失败徽标 `stag2.fail` | `yy_list_sessions` 仅输出 `id/title/updated/turns`（`internal/mcp/server.go:223`）；`remoteclient.ParseSessions` 4 列（`internal/remoteclient/tools.go:130`）；`remote.SessionInfo` 仅 4 字段（`internal/remote/protocol.go:202`）；`appRemoteHost.Sessions` 只回 `ID/Title`（`internal/app/remotehost.go:430`） | Web 侧栏 + 手机 M0/M0b | P1 | 无（仅扩只读字段） | 阶段 1 |
| B2 | 消息内容全文检索（M0b「消息内容命中 N 处」） | 桌面已有 `/search` 扫描（`internal/app/chatsearch.go`，只读、无索引、可取消），但未暴露远程工具；原型已标注为 B 类，未接入时整组隐藏（`outputs/prototype-2026-12-29/mobile.html:1023`） | Web 侧栏 + 手机 M0b | P1 | 能力协商 helper（阶段 0） | 阶段 2 |
| B3 | 手机端/Web 端用量统计 | 桌面已有 `transcript.TurnUsage` 与 `usagesettings.go` 汇总，但远程无只读聚合端点；当前两端设置›用量仅说明文案、不显示数字 | Web 设置 + 手机设置 | P2 | 能力协商 helper | 阶段 3 |
| B4 | 工作区只读视图（文件树 + git 状态） | 远程 `ToolScopes` 只有文件读写/搜索/bash（`internal/remote/tools.go:351`），无目录树与 git 状态接口；两端仅只读说明（Web `#ws-pop`、手机设置›通用） | Web 工作区 popover + 手机设置›工作区 | P2 | 能力协商 helper | 阶段 3 |
| B5a | 运行中「停止本轮」按钮（`.send-circle.stop`） | 远程无 cancel 工具；`yy_ask` 发起回合、`yy_turn` 只读事件，发送键运行中仅禁用 | Web 发送键 + 手机胶囊坞 | P1 | 桌面 host 取消能力核对 | 阶段 1 |
| B5b | 加号附件按钮（`plus-btn`） | `yy_ask` 仅收 `prompt`（≤100000 字符），无上传通道；Web CSP 与手机端均无附件链路 | Web 输入区 + 手机胶囊坞 | P3（已裁决：不做） | 阶段 0–3；需单独威胁建模 | 阶段 4（已收口：选项 B） |

> 说明：B1、B2、B3、B4 为只读能力；B5a 为 `ScopeChat` 的回合控制；B5b 涉及远程写入面扩大，单列并默认建议改原型。

## 2. 阶段划分与阶段目标

### 阶段 0：远程能力协商与白名单门禁收口（底座）
- **目标**：客户端以服务端实际提供的工具清单（`tools/list` / 现有 `ensureMcp`）判断能力，未提供的 B 类功能保持隐藏或说明态，不出现空分组、空卡片或伪造数字；白名单门禁从「三处写死 9 项」改为与 `internal/remote.ToolScopes()` 单一来源对齐，新增工具时自动要求两端同步。
- **范围**：`internal/remote/web/app.js`、`internal/remote/web/session.js`、`mobile/*.go` 的能力检测 helper；`internal/archtest/web_ui_gate_test.go`、`internal/archtest/mobile_ui_gate_test.go` 的白名单断言；`mobile/settings.go` 的 `remoteToolWhitelist` 改为由同一份清单生成或由门禁强校验。
- **验收**（2026-12-29 已完成）：未新增任何远程工具时现有两端页面行为不变；白名单门禁在 `ToolScopes()` 新增键而两端未同步时失败；`verify_fast` 通过。
- **测试用例**：
  - TC-B0-01：`ToolScopes()` 与 Web 白名单、手机白名单集合完全相等（archtest）。
  - TC-B0-02：服务端工具清单缺少某 B 类工具时，Web/手机对应入口隐藏（node 纯函数 + `ui.NewTester`）。
  - TC-B0-03：能力检测失败（网络/旧服务端）时按「不支持」降级，不报错阻塞主流程。
- **门禁**：`go test ./internal/archtest -count=1`、`go test ./internal/remote -count=1`、`cd mobile && go test ./... -count=1`、`python -B scripts/verify_fast.py`；白名单测试变更需变异验证（删掉一项必须失败）。

### 阶段 1：会话列表数据补全（B1）+ 停止本轮（B5a）
- **目标**：会话卡片显示真实摘要与失败徽标；运行中可停止当前回合。两者均为「已有桌面能力 → 远程只读/归属受控暴露」，风险低、交互收益直接。
- **交付顺序**：B1 先于 B5a（B1 只改列表输出，B5a 新增一个工具并需同步白名单与安全文案）。
- **阶段出口**：B1、B5a 各自独立提交（`fix:`/`feat:` 说明含 `fail-before:` 或 `no-test:`）；B1 不新增工具，B5a 新增 `yy_cancel` 并按 §4 同步全部落点。

### 阶段 2：消息内容全文检索（B2）
- **目标**：复用桌面 `/search` 扫描逻辑暴露只读远程工具 `yy_search_sessions`；Web 与手机 M0b 在工具可用时显示「消息内容命中 N 处」分组与高亮片段，不可用时整组隐藏。
- **阶段出口**：新工具过准入审计；两端口径一致（分组、计数、无结果文案）；大查询/超时/越权用例全绿。

### 阶段 3：只读用量（B3）+ 只读工作区（B4）
- **目标**：两端设置›用量展示桌面端真实用量汇总（不估算、不伪造）；两端工作区只读视图展示受限文件树与 git 状态摘要（无写入口、敏感文件过滤）。
- **阶段出口**：脱敏断言与敏感文件过滤用例全绿；两端设置页与工作区视图有原型契约测试。

### 阶段 4：附件上传（B5b，已裁决：不做）
- **目标**：默认推荐**不做**——原型移除或置灰加号按钮并提示「请在桌面端添加附件」；若裁决要做，须单独提交威胁建模与准入审计后实施（受限 MIME/大小/数量、写入远程工作区隔离目录、路径穿越拒绝、审计与清理策略）。
- **阶段出口**：裁决记录写入本文件；不做则同步修改原型与两端门禁，禁止保留无响应的可点击按钮。
- **裁决记录（2026-12-30）**：采用**选项 B（不做）**。依据：远程协议没有上传通道，`yy_ask` 只接收文本 `prompt`；附件属于远程写入面扩大，需单独威胁建模与准入审计，而收益仅是减少「回桌面添加附件」一步；两端改为静态提示即可消除可点击但无响应的按钮。实施：Web 输入区 `.cfoot` 加 `#attach-note`「请在桌面端添加附件」、手机胶囊坞加同文案提示；原型 `outputs/prototype-2026-12-29/{mobile,web}.html` 移除全部 `plus-btn` 并加提示；未新增远程工具（`ToolScopes()` 仍 20 项、两端白名单与 CSP 不变）；门禁与变异验证见 B5b 实施记录。

## 3. 逐项计划

### B1 会话摘要预览与失败徽标
- **现状**：`yy_list_sessions` 输出 4 列；`SessionInfo`/`Session` 无摘要与状态；列表卡片无法渲染 `.sprev` 与 `stag2.fail`。
- **方案要点**：
  1. 协议向后兼容：在 `yy_list_sessions` 行尾追加列（`preview`、`state`、`failed_turns` 或 `last_failed`），旧客户端按 4 列解析不受影响；`ParseSessions` 扩展且保留旧格式测试。
  2. 摘要取会话末条**用户可见**文本并截断（按显示宽度，单行；复用 `shown`/`transcript.UserText` 规则，剥离 `<context>` 块、附件展开与 `[harness]` 注记；控制字符清洗）。
  3. 失败状态来自回合结果/错误标记（实现时核对 `internal/transcript` 与 `internal/app/chat.go` 的失败落盘字段），只对远程工作区会话计算；`appRemoteHost.Sessions` 与 `internal/mcp/server.go` 的 `yy_list_sessions` 共用同一装配函数，避免两套口径。
  4. 运行中/待批准仍以客户端本机实时状态（`turnBusy`/审批/提问信号）为准，列表返回的 `state` 只补充失败与静态信息。
  5. 两端渲染：Web 侧栏卡片与手机 `sessionCard` 增加 `.sprev` 单行省略与失败徽标（仅使用主题 token，无字面颜色）。
- **验收标准**：
  - [x] 有摘要的会话卡片显示一行摘要，超长省略，不换行、不撑高卡片。
  - [x] 失败会话显示「N 失败」danger 徽标；正常/运行中/待批准徽标不变。
  - [x] 摘要不包含 `<context>`、附件展开内容、harness 注记或控制字符。
  - [x] `side` 会话不出现在列表；跨工作区会话按 handover §228 的 `allSessions=true` 设计保留（见下方实施记录）。
  - [x] 旧服务端（仅 4 列）时客户端不显示摘要/失败徽标，其余功能正常。
- **实施记录（2026-12-29）**：
  - 协议取 6 列：`id\ttitle\tupdated\tN turns\tpreview\tfailed`（计划中的 `state` 未加入，运行中/待批准仍由客户端实时状态决定，失败计数只补充静态信息）；`ParseSessions`/`parseSessionsText` 对 4 列旧行给空预览与 0 失败。
  - 失败计数来源：runtime 失败路径只写带 `transcript.FailedTurnMarker` 前缀的注记、不写 `turn_end`/`turn_stats`，因此按 transcript 中该前缀的用户消息计数；`runtime.FailedTurnNote` 复用同一常量，`session.Summarize` 按 transcript size+mtime 缓存。
  - 装配单一来源：`internal/session/summary.go` 的 `RowOf`/`Row.Line`/`Summarize` 同时供 `yy_list_sessions` 与 `appRemoteHost.Sessions`（后者拆到 `internal/app/remotehost_sessions.go` 以保持 `remotehost.go` ≤ 500 行）。
  - 范围裁决：`yy_list_sessions` 新增跳过 `side` 会话；跨工作区会话仍出现在 `allSessions=true` 的远程列表中，与 handover §228（远程设备可列出全部非 `side` 桌面聊天）一致，本计划原「跨工作区不出现在列表」的表述据此修正。
- **测试用例**：
  - TC-B1-01 协议 4 列旧格式兼容解析；5–7 列新格式解析。
  - TC-B1-02 摘要选取末条用户可见文本并剥离 `<context>`/harness；全空文本时回退助手末条或省略。
  - TC-B1-03 截断与清洗（超长、换行、制表符、控制字符）。
  - TC-B1-04 失败徽标：回合失败计数 >0 显示，=0 不显示。
  - TC-B1-05 跨工作区/`side` 会话排除（host 与远程工具两条路径一致）。
  - TC-B1-06 Web `session.js` 摘要/徽标纯函数；手机 `ui.NewTester` 卡片渲染与 `splitHighlight` 不冲突。
- **门禁**：`internal/remoteclient` 解析单测；`internal/remote` 远程工具测试（新字段与 scope）；`internal/app` host 测试；`internal/archtest/web_ui_gate_test.go` 增 `.sprev`/失败徽标契约；`mobile/ui_proto_test.go`；变异验证；预算/facts 刷新。

### B2 消息内容全文检索
- **现状**：桌面 `/search` 已实现只读扫描与高亮（标题、用户消息、回复、产物名、归档回合）；远程无工具；原型 M0b 第二分组为 B 类，未接入时隐藏。
- **方案要点**：
  1. 抽取桌面扫描核心为可复用函数（输入会话目录/工作区范围、查询词、上限、context；输出命中列表），避免复制第二套逻辑；`/search` 与远程工具共用。
  2. 新增只读工具 `yy_search_sessions`（`ScopeRead`）：入参 `{query, limit?}`；出参逐会话命中与片段（含高亮 span 或由客户端按词高亮）；范围限远程工作区、非 `side`、已归档/不可读会话按桌面规则跳过并计数。
  3. 资源边界：查询词去空白后长度上下限、命中总数与每会话上限、片段长度上限、总超时与取消；只读不落盘、不建索引。
  4. 客户端：能力可用时 M0b 显示「消息内容命中 N 处」分组（标题组保留「匹配 N 个会话」），点击命中打开对应会话（阶段 2 首版只跳到会话；定位到具体回合需回合锚点，列为 2b 可选项）。
  5. 文案与样式沿用原型：B 类徽标仅原型标注，产品界面不显示「B」标记。
- **验收标准**：
  - [x] 标题命中与内容命中分两组展示，计数正确，片段命中词高亮。
  - [x] 无内容命中时不渲染内容分组；工具不可用时整组隐藏（与现状一致）。
  - [x] 无结果时显示「没有匹配的会话」。
  - [x] 只读设备可调用；无 `ScopeRead` 设备被拒并写审计 `remote.call`。
  - [x] 越权范围（非远程工作区、`side`、路径穿越）不返回任何内容。
  - [x] 超长查询、超时、取消均返回明确错误/空结果，不挂起 UI。
- **测试用例**：
  - TC-B2-01 scope 表与拒绝路径（有/无 read scope）。
  - TC-B2-02 仅标题命中不入内容组；仅内容命中计入内容组。
  - TC-B2-03 命中上限、片段截断、高亮 span 边界（大小写不敏感、多词、重叠词）。
  - TC-B2-04 超时/取消后 goroutine 退出、无泄漏。
  - TC-B2-05 排除非远程工作区/`side`/harness 注记/`<context>` 块。
  - TC-B2-06 客户端能力缺失时隐藏内容分组；可用时渲染计数与片段。
  - TC-B2-07 Web `session.js` 分组/过滤/高亮；手机 `ui.NewTester` 搜索态与分组。
- **门禁**：§4 全部落点；`internal/archtest/web_ui_gate_test.go` 与 `mobile_ui_gate_test.go` 白名单/安全页更新；`internal/remote/web_session_test.go`；`mobile/ui_proto_test.go`；变异验证；预算/facts 刷新。
- **实施记录（2026-12-29）**：
  - 服务端：`internal/app/chatsearch_scan.go` 的 `runSearch` 扩展 `searchOptions`（`scope` / `skipTitle` / `maxHits` / `maxPerConv`）与 `searchResult.truncated`，`/search` 零值行为不变；`internal/app/remotesearch.go` 的 `appRemoteHost.SearchSessions` 复用该核心，按 `mcp.SessionInWorkspace` 限远程工作区、`skipTitle`、每会话 5 条、总超时 5 s，limit 默认 50 / 上限 100、查询词 trim 后 ≤120 rune（`remote.SearchMaxQueryRunes` / `SearchDefaultLimit` / `SearchMaxLimit`）。
  - 工具与客户端：`yy_search_sessions` 登记 `ScopeRead`（`ToolScopes()` 17 项），`addRemoteTools` 做参数校验与 limit 夹取，审计沿用 `remote.call`；`remoteclient.SearchSessions` / `ParseSearchResult` 与手机、Web `session.js` 的 `parseSearchResult` 口径一致（丢弃空 id/空片段、过滤非法 span、total 缺失回退为保留命中数）。
  - 客户端：Web `app.js` 与手机 `sessions.go`/`sessionlist.go` 在能力可用时渲染「匹配 N 个会话」+「消息内容命中 N 处 / 全文检索」两组，片段按 rune span 高亮（`searchSpansParts` / `spanHighlight`），点击打开对应会话；无内容命中、能力缺失或请求失败时整组隐藏；无结果文案两端统一为「没有匹配的会话」；B 徽标不进入产品界面。
  - 测试：`internal/app/remotesearch_test.go`（范围/排除/上限/校验/取消/只读不落盘）、`internal/remote/search_test.go`（scope 拒绝与审计、limit 夹取、输出 JSON、错误透传）、`internal/remoteclient/client_test.go`（解析与调用）、`internal/remote/web_session_test.go`（node 解析/span/分组辅助）、`mobile/ui_proto_test.go`（高亮、可用/不可用两态与清除恢复）、`mobile/search_test.go`（真实服务端配对后的搜索调用与隐藏态）。
  - 范围口径：B1 列表按 handover 保留跨工作区非 `side` 会话；B2 搜索按本计划仅限远程工作区（`SessionInWorkspace`），与桌面 `/search` 的当前工作区口径一致。

### B3 用量统计（只读）
- **现状**：桌面 `TurnUsage` 记录 input/output/cached/reasoning/cost_micros/cost_known/elapsed/model_ms/tool_ms，`usagesettings.go` 已有汇总；远程无端点；两端设置›用量仅说明文案。
- **方案要点**：
  1. 新增只读工具 `yy_usage`（`ScopeRead`）：入参 `{session_id?}`；出参仅含真实聚合：回合数、token 分类合计、已知费用合计与 `cost_known` 标记（存在未知价格模型时明确标记，不把未知当 0）、耗时；**不返回**端点、密钥、账户、模型配置原文。
  2. 扫描限远程工作区会话，设会话数与时间范围上限、可取消；按需短 TTL 缓存可选，先不做写盘缓存。
  3. 两端设置›用量：工具可用时展示汇总（含「部分模型未配置价格」提示）；不可用/无数据时保留现有说明或空态，不显示估算数字。
- **验收标准**：
  - [x] 手机与 Web 设置›用量显示桌面端真实汇总；无数据时显示空态文案。
  - [x] 费用未知时不显示伪造总额，标记「部分未知」。
  - [x] 响应字段无端点/密钥/模型配置原文（脱敏断言）。
  - [x] 旧服务端未提供工具时两端保持原说明文案。
- **实施记录（2026-12-30）**：
  - 服务端：`internal/remote/protocol.go` 新增 `UsageResult` 与 `UsageMaxSessions=200`/`UsageMaxRangeDays=90`；`Host` 新增 `Usage(ctx, sessionID)`；`internal/app/remoteusage.go` 的 `appRemoteHost.Usage` 只读 `session.List` 的 `meta.json` 聚合远程工作区内非 `side` 会话（`mcp.SessionInWorkspace`），`session_id` 限定单会话且必须在远程工作区内（否则 `chat not found`），排除最近 90 天外与超过 200 个会话并置 `truncated`，总超时 5 s（`usage timed out`/`usage canceled`/`usage failed`，不含桌面路径），不写盘不缓存；有任一未知价格模型时 `cost_known=false` 且 `cost_micros` 只累加已知部分。
  - 工具与客户端：`yy_usage` 登记 `ScopeRead`（`ToolScopes()` 20 项，含 B4 两工具），入参 `{session_id?}`，审计沿用 `remote.call`；`remoteclient.Usage`/`ParseUsage` 对空/畸形返回零值、负数归零；响应 JSON 只有聚合数值与 `cost_known`/`truncated`，不含端点、密钥、账户或模型配置键。
  - 客户端：Web 设置›用量（`#usage-body`，`app.js` `loadUsage`/`renderUsage`）与手机 `settingsUsagePane` 在能力可用时展示「总 Token / 输入 / 输出 / 缓存（/ 推理）/ 费用 / 会话 · 回合 / 耗时」与「部分模型未配置价格…」「仅统计最近 90 天…」提示；未知费用显示「费用未知」或「$x + 部分未知」；无数据显示空态；能力缺失/失败保留原说明，不显示估算数字或占位 0；千分位格式两端一致（`formatCount`）。
  - 测试：`internal/app/remoteusage_test.go`（多会话/多回合、已知+未知费用混合、非远程工作区与 side 不计入、会话上限与时间范围截断、单会话校验、取消/超时、只读不落盘）、`internal/remote/usage_test.go`（scope 拒绝与审计、输出字段、脱敏断言）、`internal/remoteclient/usage_test.go`、`internal/remote/web_session_test.go`（node 解析/格式/未知费用/提示）、`mobile/ui_proto_test.go`（`TestUsageFormatHelpers`、`TestProtoSettingsUsage`）、`mobile/usage_test.go`（真实服务端配对后的调用与重置）。
- **测试用例**：
  - TC-B3-01 多会话/多回合聚合正确（token 分类、耗时、费用已知与未知混合）。
  - TC-B3-02 无数据空态；非远程工作区会话不计入。
  - TC-B3-03 scope 拒绝与审计。
  - TC-B3-04 响应 JSON 不含 `base_url`/`api_key`/`endpoint`/`secret` 等键。
  - TC-B3-05 客户端能力缺失回退；设置页数字格式与千分位。
- **门禁**：§4 全部落点；Web/手机设置页契约测试；脱敏断言；变异验证；预算/facts 刷新。

### B4 工作区只读视图（文件树 + git 状态）
- **现状**：两端工作区仅只读说明；远程无目录树与 git 状态工具。
- **方案要点**：
  1. 新增只读工具 `yy_ws_tree`（`ScopeRead`）：相对路径、最大深度与条目数上限；排除 `.git` 内部、`.env*`、私钥与常见凭据文件；不跟随符号链接越界；所有路径解析后必须位于远程工作区根内。
  2. 新增只读工具 `yy_ws_git`（`ScopeRead`）：分支、dirty 文件计数、ahead/behind、最近提交摘要；只读命令（`rev-parse`/`status --porcelain`/`log -1`），超时上限；非 git 仓库返回空态而非报错。
  3. 两端渲染：Web `#ws-pop` 增加只读文件树（懒展开或限深）与分支/dirty 摘要；手机设置›工作区增加同样摘要与顶层目录；无任何写入口、无内联脚本/样式、无字面颜色。
- **验收标准**：
  - [x] 工作区视图只读，无重命名/删除/新建/编辑入口。
  - [x] 敏感文件与 `.git` 内部不出现；路径穿越与符号链接越界被拒。
  - [x] 深度/条目/输出大小超限时截断并提示。
  - [x] 非 git 仓库显示「不是 git 仓库」空态。
  - [x] 工具不可用时保持当前只读说明文案。
- **实施记录（2026-12-30）**：
  - 服务端：`internal/remote/protocol.go` 新增 `WSTreeEntry`/`WSTreeResult`/`WSGitResult` 与 `WSTreeMaxDepth=4`/`WSTreeMaxEntries=400`；`Host` 新增 `WSTree(ctx, path, depth)` 与 `WSGit(ctx)`；`internal/app/remotews.go` 实现：根为 `remoteWorkspaceRoot`，相对路径经 `wsCleanRel` 拒绝绝对路径/盘符/`..`/敏感名，再经 `wsResolvePath`（`EvalSymlinks`）确认解析结果仍在根内；遍历跳过 `.git`、`.env*`、`.ssh`/`.aws` 等凭据目录、`id_rsa*` 与 `.pem/.key/.p12/.pfx/.jks/.kdbx/.ppk/.gpg/.asc` 等后缀以及所有符号链接，深度 1–4、条目上限 400，超限置 `truncated`；`WSGit` 仅以 `GIT_OPTIONAL_LOCKS=0`、`GIT_TERMINAL_PROMPT=0` 运行 `rev-parse --show-toplevel`、`status --porcelain=v2 --branch`、`log -1`，非仓库返回 `is_repo:false` 而非错误，总超时 5 s，错误不含桌面路径。
  - 工具与客户端：`yy_ws_tree`/`yy_ws_git` 登记 `ScopeRead`（`ToolScopes()` 20 项），`yy_ws_tree` 校验并夹取 depth 1–4；`remoteclient.WSTree`/`WSGit`/`ParseWSTree`/`ParseWSGit` 丢弃不安全相对路径、负数归零；响应仅含相对路径与摘要字段，无写入口。
  - 客户端：Web `#ws-pop` 新增只读 Git 摘要（`#ws-git`）与文件树（`#ws-tree`，顶层懒展开、点击目录调用 `yy_ws_tree` 限深 1、截断提示「仅显示部分条目」）；手机设置›工作区新增同样的 git 摘要与「顶层目录」；非 git 显示「不是 git 仓库」；能力缺失时隐藏新区域并保留原只读说明；两端无任何写入口、无内联脚本/样式、无字面颜色。
  - 测试：`internal/app/remotews_test.go`（敏感文件与 `.git` 过滤、路径穿越/绝对路径/盘符/符号链接越界拒绝、深度与条目截断、git 干净/脏/无上游/ahead-behind/分离 HEAD/非仓库、只读不写盘）、`internal/remote/ws_test.go`（scope 拒绝与审计、参数校验与夹取、输出字段）、`internal/remoteclient/workspace_test.go`、`internal/remote/web_session_test.go`（node 树/git 解析与摘要行）、`mobile/ui_proto_test.go`（`TestProtoSettingsWorkspace`）、`mobile/usage_test.go`（真实服务端调用与重置）。
- **测试用例**：
  - TC-B4-01 路径穿越、绝对路径、符号链接越界拒绝。
  - TC-B4-02 敏感文件过滤（`.env`/`.pem`/私钥/凭据配置）与 `.git` 内部过滤。
  - TC-B4-03 深度/条目/输出上限截断。
  - TC-B4-04 git 状态解析（干净/脏/无上游/ahead-behind/非仓库）。
  - TC-B4-05 scope 拒绝与审计。
  - TC-B4-06 Web/手机只读渲染与能力缺失隐藏。
- **门禁**：§4 全部落点；Web CSP 无内联门禁与手机无字面颜色门禁；契约测试；变异验证；预算/facts 刷新。

### B5a 停止本轮
- **现状**：发送键运行中仅禁用；远程无 cancel；桌面端需核对已有取消入口并在 host 暴露。
- **方案要点**：
  1. 新增工具 `yy_cancel`（`ScopeChat`）：入参 `{turn_id?, session_id?}`；仅发起该回合的设备可取消（与 `yy_approve` 相同的归属规则）；幂等；触发 host 取消并发布带取消标记的 `EventTurnDone`。
  2. 不触碰审批模式、沙箱、信任、模型与工作树；不能取消其他设备或其他会话的回合。
  3. 两端：运行中发送键切换为停止样式（Web `.sendbtn.stop` 用 `--danger/--on-danger`；手机胶囊坞停止圆钮），点击调用 `yy_cancel`，结束后恢复发送态并提示「已停止本轮」。
- **验收标准**：
  - [x] 运行中可点击停止；回合在超时内结束，事件流收到 `turn_done` 且不再继续输出。
  - [x] 停止后挂起的审批/提问不可再被批准或回答。
  - [x] 非归属设备/无 chat scope 被拒并写审计；重复停止幂等不报错。
  - [x] 空闲状态不显示停止按钮。
- **实施记录（2026-12-29）**：
  - 服务端：`yy_cancel`（`ScopeChat`，`internal/remote/cancel.go`）按 `turn_id` 或会话最新回合解析目标；回合归属由 `hub.owner` 在 `yy_ask` 时按设备记录（与 `yy_approve`/`yy_answer` 同规则），无归属（桌面本地回合）或异设备返回 `forbidden`，未知回合返回 `unknown turn`，已完成/已取消幂等返回 `{ok:true,canceled:false}`，无归属或未知 `session_id` 的最新回合同样幂等返回 `canceled:false`。停止时先 `cancelWaiters` 摘除该回合挂起的审批/提问并发布 `approval_answer`（`deny`/`by:"canceled"`）与 `ask_user_answer`（空答案/`by:"canceled"`），迟到 `yy_approve`/`yy_answer` 得到 not found，再调用 `Host.Cancel(ctx, turnID)`。
  - 事件流：`turn_done` 之后 `hub.publish` 丢弃迟到事件（已结束的流不再增长）；`Event.Canceled`（`canceled`）标在 `turn_done` 上；`hub.owner` 随 `maxTurns` 淘汰清理。
  - 宿主与协议：`TurnIO.TurnID()`、`Host.Cancel`；`appRemoteHost` 以 `turns`（turn id → chat id，上限 512）与 `remoteTurns`/`remoteQueued.turn` 精确取消排队或运行中的回合，运行回合结束时发布 `Canceled: runCtx.Err() != nil` 的 `turn_done`（`internal/app/remotecancel.go`）。
  - 两端：Web 运行中发送键切为 `.sendbtn.stop`（`--danger/--on-danger`、图标 `#i-stop`、title/aria-label「停止」），仅当本设备自己的回合运行且 `hasCap("yy_cancel")` 时可停，`turn_done.canceled` 提示「已停止本轮」；手机端 `canStopTurn()` 同时要求 `turnBusy`、本机发起的 `turnID` 与 `hasTool("yy_cancel")`，满足时发送键换成 `kit.StopIcon` 停止圆钮（`Palette.Danger` 底、`Palette.Background` 图标，无字面颜色），`turn_done.canceled` 后状态栏显示「已停止本轮」且不发送完成通知。
  - 安全文档 §8 补充 `yy_cancel` 归属与失效语义；两端白名单（16 项）与安全页同步，archtest 契约与 `TestSecurityCommitments` 通过。
- **测试用例**：
  - TC-B5a-01 归属校验（同设备可停、异设备拒绝）。
  - TC-B5a-02 幂等（已完成/已取消再停）。
  - TC-B5a-03 事件流 `turn_done` 与后续事件终止。
  - TC-B5a-04 无 `ScopeChat` 拒绝与审计。
  - TC-B5a-05 两端按钮状态切换、点击调用与恢复。
  - TC-B5a-06 停止后挂起审批/提问失效。
- **门禁**：§4 全部落点；两端原型契约（按钮形态与文案）；变异验证；预算/facts 刷新。

### B5b 附件（加号）——已裁决：选项 B（不做）
- **现状**：`yy_ask` 仅 `prompt`；无上传通道；远程写入面扩大需单独威胁建模。
- **方案选项**：
  - **选项 B（推荐，默认）**：远程不提供附件；原型移除加号按钮或置灰并提示「请在桌面端添加附件」；同步两端实现与门禁，禁止保留可点击但无响应的按钮。
  - **选项 A（仅在裁决要做时）**：新增受限上传工具（`ScopeWrite`），仅白名单 MIME/扩展名、大小与数量上限、写入远程工作区隔离目录、路径穿越拒绝、不覆盖已有文件、审计 `remote.call`、回合结束清理与配额；Web 需同步 CSP 适配与上传交互；手机需接入文件选择并确认 mygo 能力。
- **验收标准（选项 A，未实施，不适用）**：
  - [ ] 仅白名单类型/大小/数量通过；其余明确拒绝。
  - [ ] 路径穿越与覆盖已有文件被拒；写入与清理均有审计。
  - [ ] 回合引用附件路径，不把二进制内容塞进 `prompt`。
- **测试用例**：TC-B5b-01 类型/大小/数量边界；TC-B5b-02 路径穿越与覆盖拒绝；TC-B5b-03 配额与清理；TC-B5b-04 越权 scope 拒绝与审计；TC-B5b-05 两端 UI 上传/禁用态；TC-B5b-06 CSP 与无内联门禁。
- **门禁**：§4 全部落点；选项 B 则更新两端原型契约门禁（无加号或禁用态）与原型文件说明。
- **裁决（2026-12-30）：选项 B（不做）**。TC-B5b-01～04 属选项 A 的上传通道测试，不适用（未实施上传工具）；TC-B5b-05 改为断言两端提示态且无加号/文件输入；TC-B5b-06 维持现有 CSP 与无内联门禁（未新增内联脚本/样式）。
- **实施记录（2026-12-30）**：
  - [x] Web：`internal/remote/web/index.html` 的 `.cfoot` 开头新增 `#attach-note` 静态提示「请在桌面端添加附件」（无按钮、无文件输入）；`app.css` 新增 `.ctx-note` 样式（仅主题 token）；`app.js` 无上传调用。
  - [x] 手机：`mobile/view_chat.go` 胶囊坞状态栏下新增同文案静态提示；未新增附件按钮或文件选择入口。
  - [x] 原型：`outputs/prototype-2026-12-29/mobile.html` 删除 8 个 `plus-btn` 按钮与对应 CSS，8 处胶囊坞加 `.dock-note` 提示；`web.html` 5 处输入区加 `.ctx-note` 提示。
  - [x] 门禁：`internal/archtest/web_ui_gate_test.go` 要求 `id="attach-note"` 与提示文案，并禁止 `index.html`/`app.js` 出现 `plus-btn` 或 `type="file"`；`internal/archtest/mobile_ui_gate_test.go` 要求 `view_chat.go` 含提示文案且 `mobile/*.go` 不含 `plus-btn`；`mobile/ui_proto_test.go` 的 `TestProtoChatDockModelPill` 断言提示存在且无「+」「添加附件」按钮。
  - [x] 文档与预算：安全文档 §8 `commitment:remote-no-unsafe` 补「远程端不提供附件上传通道」；预算/facts 随本批刷新；`ToolScopes()` 未变（仍 20 项），无新增工具、无 CSP 变更。

## 4. 新增远程工具的准入与门禁同步清单（B2/B3/B4/B5 通用）

每新增一个远程工具，必须同时完成以下落点，缺一即视为门禁未过：
1. `internal/remote/tools.go`：`ToolScopes()` 登记 scope；`addRemoteTools` 注册工具与参数校验；调用写审计 `remote.call`；错误返回不泄露桌面路径/密钥。
2. 安全文档：如触及 `docs/2026-12-19-security.md` 的 `commitment:*` 锚点，必须同步文字与 `TestSecurityCommitments`。
3. 两端白名单：`internal/archtest/web_ui_gate_test.go`、`internal/remote/web/index.html` 安全页、`internal/archtest/mobile_ui_gate_test.go`、`mobile/settings.go` 的 `remoteToolWhitelist`（阶段 0 起改为与 `ToolScopes()` 对齐校验）。
4. 产品准入：PR 按 `docs/2026-12-19-product-discipline.md` 审计格式填写（目标、风险、回滚、删/并/下线评估）。
5. 测试：工具级单测（参数校验、scope、归属、边界）+ 客户端解析单测 + Web node 测试/手机 `ui.NewTester` + 变异验证（新回归测试在旧实现下必须失败）。
6. 文档与预算：新 `.go` 文件先 `git add -N`；`internal/archtest/testdata/budget.txt` 上调带 `prod/test A -> B: 原因` 注释；`YY_FACTS_UPDATE=1 go test ./internal/archtest -run TestDocsFacts -count=1` 刷新 `docs/generated/facts.md`。
7. 验收命令：`gofmt -l cmd internal mobile` 空；`go vet ./...`；`go test ./internal/archtest -count=1`；`go test ./internal/remote -count=1`；`cd mobile && go test ./... -count=1`；`python -B scripts/verify_fast.py`；涉及模型工具面时额外确认 `TestDefaultSurfaceBudget`/`TestToolSurfaceMatrix` 不受影响。

## 5. 里程碑与依赖

| 里程碑 | 内容 | 前置 | 出口检查 |
|---|---|---|---|
| M0 | 阶段 0 能力协商 + 白名单门禁单一来源 | 无 | 现有行为不变；白名单门禁变异验证通过 |
| M1 | B1 摘要/失败徽标 + B5a 停止本轮 | M0（B5a 白名单同步） | B1、B5a 分两提交；两端契约测试；全量验收 |
| M2 | B2 内容全文检索 | M0 | 准入审计通过；两端 M0b 分组可用/隐藏两态均有测试 |
| M3 | B3 用量 + B4 只读工作区 | M0 | 脱敏与敏感文件过滤用例通过；两端设置页更新 |
| M4 | B5b 附件裁决与收口 | M3 | 已按选项 B 收口：原型与两端移除加号并改为提示，两端门禁通过（2026-12-30）；选项 A 未实施 |

> 以上为相对顺序与里程碑，不写日历工期；实际排期按仓库批次节奏与评审结果确定。

## 6. 明确不纳入
- 远程重命名/删除会话、审批模式切换、工作树/沙箱/信任切换（安全红线，原型已声明不提供）。
- 手机端本地估算用量或离线缓存用量（与 B3 真实数据口径冲突）。
- 向量/全文索引持久化（B2 保持只读扫描，不建索引、不落盘）。
