# alma Agent 内核调研：Vercel AI SDK 之上的自研 turn 流水线（核心 / 上下文 / 记忆 / 工具）

- 日期：2026-12-25（接续 `2026-12-25-alma-research.md`、`2026-12-25-alma-ui-research.md`）
- 调研对象：`D:\github\alma`（HEAD `ffd0e5582` = 0.4.3041）——`electron/`（TS 后端，`server.ts` 47,274 行、`tools/` 109 个生产 `.ts` / 32,155 行、`agentExecutor.ts` 130 KB、`turn-prompt.ts` 68 KB、`context-compactor.ts` 114 KB、`memory-service.ts` 70 KB、`memory-sleep-service.ts` 46 KB）与 `server-go/`（Go 移植：`ai/` 95 文件 / 29,475 行、`internal/turns` 168 生产文件 / 55,531 行、`turnprep` 35 / 7,733、`compaction` 8 / 5,180、`memories` 20 / 7,773、`afterturn` 10 / 2,488）
- yy 基线：`HEAD 031e4a7`（facts 当前：生产 483 文件 / 92,896 行、测试 362 / 77,400、50 工具、1,585 Test）
- 证据等级：**代码审读**（file:line）、**实测**（文件/行数/关键字统计）、**文档**（注释/设计说明）；未运行 alma（Windows 未构建其桌面/Node 服务）。

## §0 结论（先看表）

| # | 问题 | 结论 | 证据等级 |
|---|---|---|---|
| 1 | **是否使用框架？** | **模型/工具调用底座 = Vercel AI SDK 7**（`ai` ^7.0.30 + `@ai-sdk/{anthropic,openai,google,azure,deepseek,openrouter,openai-compatible}` 等 + `@ai-sdk-tool/parser`）；`electron` 非测试 TS 中 **123 个文件 `from 'ai'`、49 个引用 `@ai-sdk/*`**；直接用 `streamText / generateText / stepCountIs / wrapLanguageModel / readUIMessageStream / toUIMessageStream / repairToolCall / stopWhen / prepareStep / activeTools` 等原语。**没用 LangChain / LangGraph / Mastra，也没用 Claude Agent SDK 作为主干**；编排层（turn 五阶段、重试壳、工具目录/ToolSearch/审批、压缩、记忆、skills、MCP、子代理）**全是自研**。外部 Claude Code / Codex / Kimi 等只作为 ACP/CLI **子代理或 provider** 接入（`acp-session-manager.ts`、`acpx`、`@mcpc-tech/acp-ai-provider`） | 实测（rg 计数）+ 代码审读 |
| 2 | **核心（kernel）** | `generateChatResponse` 是一个 retry 壳，包住 5 个显式阶段：`prepareTurn → prepareTurnRequest → streamTurn → finalizeTurn / finalizeTurnError`（`server-go/PLAN.md:425-470`；`electron/chat-turn-context.ts` 的 `TurnContext`/`TurnAttempt`）。`streamTurn` 调 `streamText({ model, instructions: systemWithCache, messages, tools: selectedTools, activeTools: initialActiveTools, stopWhen: [stopOnAutonomousStepLimit, stopOnPendingSteering(, hasToolCall('AttemptCompletion'))], repairToolCall, onStepEnd, onEnd })`；ACP provider 强制 `maxSteps: 1`（工具在 ACP 侧执行）。重试壳负责空流重试、可重试错误退避（换新 `AbortController`）、token-limit 压缩恢复、late-steering 后续 turn、still-generating 安全网 | 代码审读（`electron/server.ts:32880-32966`；`PLAN.md:425-470`） |
| 3 | **上下文** | 系统提示 = **静态头**（身份 / 系统信息 / SOUL.md/USER.md / skills-first / deep-link / **Context Recall 指南**等，`turn-prompt.ts:1-11`）+ `prepareTurnRequest` 追加（时间线索、工具、产物、skills、channels、project、refs）。**记忆自动注入到 messages 而非 system**（`turn-prompt.ts:525`「for better prompt caching」）；`applyCaching()` 在 `streamText` 前跑一次（`server.ts:2091`）。自动压缩默认 **enabled / threshold 80% / keepRecentMessages 4**（`shared/lib/autoCompactDefaults.ts:25-40`）；摘要固定四段 **Active work / Constraints / Decisions / Context**，`finalizeSummary` 用代码强制骨架与「硬事实不丢」（`compaction-checkpoint.ts:1-26`；Constraints ≤25 行/3000 字符、Hard facts ≤30 行/3600 字符）；压缩前把被替换原文写入本地 Markdown 归档（`compaction-archive.ts`，提示词 `<compaction_archives>` 列出）；压缩时清理旧工具输出（`tool-output-clearing.ts`）；`contextLimits.ts` 从 provider「prompt too long」拒答学习真实上限并 clamp 后续阈值 | 代码审读 |
| 4 | **记忆** | **双轨**：① 文件记忆 `~/.config/alma/`：`SOUL.md`（人格）、`USER.md`、`MEMORY.md`、`HEARTBEAT.md`、`memory/YYYY-MM-DD.md` 每日笔记、`people/`、`groups/`、`chats/`、`selfies/`、`skills/`、`plugins/`、`reports/`（`turn-prompt.ts:521-523`）；② SQLite `memories` + `memory_embeddings`（`sqlite-vec` 余弦，`memory-service.ts:813-912`），`addMemoryWithLLMDedup` 去重、`memory_archive` 归档、`memory_sleep_runs` 状态；**睡眠整合三层**：规则去重/TTL → 向量自相似聚类 → 边界簇 LLM 合并，按日定时触发（`memory-sleep-service.ts:1-25`）。自动检索把 `Relevant Memories` 注入 messages（`server.ts:225, 26540, 29433, 30659`）；另有静态 `contextRecallGuidance` 教模型用 `alma memory search/grep`、`alma thread search`、`alma messages search`、`alma activity` 主动翻原始记录（`turn-prompt.ts:819-858`）；activity memory 与对话记忆分开存储/开关（`server-go/internal/memories/activitymem.go`）。旧 `recallTool`/`operateMemoryTool` 已不在 `builtInTools` 目录中 | 代码审读 |
| 5 | **工具** | `rawBuiltInTools` **55 个**（实测从源码解析）：Bash/BashOutput/KillShell、Read/Write/Edit/Glob/Grep、Task/TaskOutput、Skill/ToolSearch、WebSearch/WebFetch、Browser 11、ChromeRelay 13、widgetReadme/widgetRenderer/pieChart/barChart、AttemptCompletion/SlashCommand/AskUserQuestion、Presentation 10；另加 MCP 工具（`server__tool`）与插件工具（`plugin--id--tool`）。**全目录常驻 `selectedTools`，只有 `activeTools` 上线**；`ToolSearch` 在 turn 中途激活任意工具（`activeToolSet.ts:1-31`：PM-011 曾把 ~145 工具全发导致 token 浪费并触发 Anthropic 工具数检查，PM-126 曾把 GenUI 工具从常亮集合漏掉）；常亮 = ToolSearch/AskUserQuestion/4 个 GenUI；`Task` 必带 `TaskOutput`、`Bash` 必带 `BashOutput/KillShell`。`run_script` = **PTC**（模型写 JS/TS，在 **Bun 沙箱**跑并通过回环 invoke 端点调用其他工具）；`repairToolCall` 自愈畸形调用（参数名/字符串数字/缺省）；工具包装 hooks（`tool.willExecute`/`tool.didExecute`/`tool.onError`）与超时；Bash 走 `bashApprovalGate` + `bash-analyzer` 风险分析；`rtkBridge` 给 Bash 加 `rtk` 前缀压缩输出；`hashline` 行号+哈希编辑；`toolResultCleaner` 清理结果 | 实测（工具键计数）+ 代码审读 |
| 6 | **最值得 yy 借的四样** | ① **工具目录与线缆分离 + ToolSearch 动态激活 + 常亮清单**（解决 50 工具与默认 15 的取舍，避免再一次「全目录上线」事故）；② **压缩的「代码强制硬事实不丢 + 原文归档可查 + 清理旧工具输出 + 从 provider 拒答学真实上下文上限」**——yy 已有三层阈值压缩，可补硬事实/归档/上限学习；③ **自动记忆注入 messages（不污染 system 缓存）+ 静态 Context Recall 指南让模型走 CLI 查原始记录**——与 yy 的 `search_chats` 原记录路线一致；④ **工具调用自愈 + 输出压缩 + hooks**（`repairToolCall`/RTK/`tool.willExecute`） | 代码审读 |
| 7 | **不借 / 注意** | 不借 47k 行单文件 `server.ts` + 130 KB `agentExecutor.ts` 的复杂度、Node/Go 双实现与 AI SDK 强绑定（yy 是 Go + `agent-framework-go`）；不把 ~145 工具目录直接照搬（alma 自己在治理）；`CLAUDE.md:35`「skill-first、永不新增内置工具」与 55 个内置工具+55 份工具文档之间的事实矛盾不要复制；`recallTool/operateMemoryTool` 属于遗留导出，不要当现行机制 | 代码审读 + 文档 |

## §1 事实速览

| 项 | 值 | 证据等级 |
|---|---|---|
| 版本 / 基线 | `0.4.3041`（HEAD `ffd0e5582`），14,984 commits / 4,020 tags；MIT | 实测（前一份报告已核） |
| TS 内核相关体量 | `electron/server.ts` 47,274 行（2.59 MB）；`electron/tools` 109 生产文件 / 32,155 行；`agentExecutor.ts` 130,279 B；`turn-prompt.ts` 68,358 B；`context-compactor.ts` 113,673 B；`compaction-checkpoint.ts` 55,530 B；`memory-service.ts` 70,206 B；`memory-sleep-service.ts` 45,919 B | 实测 |
| Go 移植体量 | `server-go/ai` 95 文件 / 29,475 行（`stream_text.go`、`generate_text.go`、`tool.go`、`process_ui_message_stream.go`、`retry.go`、SSE、UIMessage/parts、tool-call loop；provider 目录 anthropic/openai/google/deepseek/azure/openrouter/openaicompat/copilot/acp）；`internal/turns` 168 / 55,531（`runner.go` 150 KB、`native_bash.go`、`subagent.go`、`compaction*.go`、`task_*.go` 等）；`turnprep` 35 / 7,733；`compaction` 8 / 5,180；`memories` 20 / 7,773；`afterturn` 10 / 2,488 | 实测 |
| 框架依赖（根 package.json） | `ai` ^7.0.30、`@ai-sdk/anthropic|openai|google|azure|deepseek|openai-compatible|openrouter|provider`、`@ai-sdk-tool/parser`、`acpx`、`@mcpc-tech/acp-ai-provider`、`@modelcontextprotocol/sdk`、`openai` ^6.25.0、`zod` ^4.3.5；**无 langchain/langgraph/mastra/@anthropic-ai/claude-agent-sdk** | 代码审读 + 实测（rg） |
| 内置 skills | 52 个（前一份报告实测） | 实测 |

## §2 内核拆解

### 2.1 框架判定（`electron` 证据）

- `electron/tools/agentExecutor.ts:1-20`：直接 `import { streamText, stepCountIs, readUIMessageStream, toUIMessageStream, wrapLanguageModel, type LanguageModel, type LanguageModelMiddleware, type ModelMessage, type StepResult, type ToolSet, type UIMessage } from 'ai'`；子代理循环 `streamText({ ..., stopWhen: stepCountIs(remainingSteps), prepareStep: async (stepArgs) => ... })`（同文件 2168-2199），`repairToolCall`、`onStepEnd`、`onEnd` 亦为 AI SDK 回调。
- `electron/server.ts:92-93` 引入 `streamText, generateText`；主对话循环在 `server.ts:32880-32966`：`instructions: systemWithCache`、`messages: turnMessages`、`tools: selectedTools`、`activeTools: initialActiveTools`、`allowSystemInMessages: true`、`repairToolCall`、`stopWhen: [stopOnAutonomousStepLimit, stopOnPendingSteering]`（Gemini 文本模型再加 `hasToolCall('AttemptCompletion')`），ACP provider `maxSteps: 1`；`onError` 中 `isContextWindowError → parseRejectedTokens → recordRejection`（学习上下文上限）。
- **结论**：用框架（Vercel AI SDK）做「模型调用、流式协议、多步工具循环、UIMessage/SSE、provider 适配、工具修复回调」，**不用 agent 框架**——所有代理语义（turn 生命周期、工具目录与激活、审批、压缩、记忆、skills、子代理、MCP、hooks）都是 alma 自研。这也是为什么它有 `server-go/ai`（「Vercel AI SDK 子集」的 Go 移植，`server-go/PLAN.md:33`）与 `server-go/ai/retry.go` 之类同构代码。

### 2.2 Turn 五阶段与重试壳（`server-go/PLAN.md:425-470`）

| 阶段 | 职责（原文摘要） |
|---|---|
| `prepareTurn` | 每 turn 一次：supersede/停止上一次生成、保存用户消息、workspace、snapshot、`activeGenerations` 登记 |
| `prepareTurnRequest` | 每 attempt 一次：provider/model 解析、tools、memories、skills、system prompt、**请求前压缩**、vision 输入、model messages、provider options（返回 `null` 表示图片生成捷径已跑完整 attempt） |
| `streamTurn` | `streamText` 循环（本报告 §2.1）；返回 `StreamTurnOutcome \| null`（null=已中止，abort 路径已自行清理广播） |
| `finalizeTurn` | 最终行写入与 metadata、`saveUsageRecord`、压缩落库、tracing finalize、`isGenerating:false` 广播、标题调度、**记忆总结**、skill 提取 |
| `finalizeTurnError` | 错误行与广播；rethrow 交回重试壳 |

- 重试壳 `generateChatResponse`：`executeGeneration` 构造 `TurnAttempt` 并顺序调用五阶段；`executeWithRetry` 做空流重试、可重试错误退避（新 `AbortController`）、token-limit 压缩恢复（重写 `turn.messages`）；`finally` 做 late-steering follow-up turn 与 still-generating 安全网。`TurnContext`（threadId/model/opts/perf 只读；savedUserMessageId/workspacePath/snapshotPromise 固定；messages/abortController/capturedStreamError/hasAttemptedTokenLimitCompaction/systemPromptForRecovery/lastSentModelMessages 跨 attempt 可变）。
- 运行时状态与历史由 SQLite 线程/消息 + ledger 规则承载（见前份报告）；Go 侧 `internal/turns`（168 文件 / 55,531 行，`runner.go` 150 KB）与 `turnprep/afterturn/compaction` 是这一流水线的并行移植，`PLAN.md` B 方案为「Go 跑流，Node 提供 prepare/tool/finish 桥」。

### 2.3 上下文拼装与压缩

| 机制 | 细节（证据） |
|---|---|
| 系统提示 | `turn-prompt.ts:1-11`：头部含身份（有 SOUL.md 时用极简）、系统信息、persona 文件、父线程、skills-first、deep-link、通知、crew/setup、infographic、live-coding、context-recall、只读权威；`prepareTurnRequest` 追加 time clues/tools/artifacts/skills/channels/project/refs。`assembleBasePrompt` 是纯函数，`server-go/internal/turnprompt` 有孪生实现与共享 golden（`testdata/golden.json`） |
| Prompt caching | 「System prompt without memory context (memory context is injected into messages for better prompt caching)」（`turn-prompt.ts:525`）；`applyCaching()` 在 `streamText` 前一次（`server.ts:2091`） |
| 自动压缩默认 | `shared/lib/autoCompactDefaults.ts:25-40`：`enabled: true, threshold: 80, keepRecentMessages: 4`；注：该文件是为「服务端读 SQLite 无默认层 → headless/新配置把压缩当关闭 → 超过上下文直接失败」的 bug 而立，补齐缺省而不覆盖用户显式 `enabled:false` |
| 压缩算法面 | `context-compactor.ts` 导出：`getKeepIndexByTurns / getBudgetAwareKeepIndex / getClearingAwareKeepIndex / findWithinTurnPartSplit / findCarryOverReplySplit / shouldFoldEntireTail / compactContext / compactModelMessages / fallbackCompaction / generateSummaryText / capSummaryInput(wireSafe 图像 token 估算)`；`token-counter.ts` 估算；`wireToEstimateRatio` 校准实际/估算比 |
| 摘要硬约束 | `compaction-checkpoint.ts:1-26`：四段 `SUMMARY_SECTIONS = ['Active work','Constraints','Decisions','Context']`；缺段/乱序由代码补齐；上一版 Constraints/Hard facts 中的 verbatim 值（code spans/quotes）若在新摘要里消失则强制回填（同 label 更新视为合法）；`MAX_CONSTRAINTS_LINES=25/CHARS=3000`、`MAX_HARD_FACTS_LINES=30/CHARS=3600`；`server-go/internal/compaction/checkpoint.go` 为 Go 孪生（共享 `checkpoint_cases.json`） |
| 原文归档 | `compaction-archive.ts`：被压缩替换的原始消息（含工具输出）写入本地 Markdown 文件，摘要尾部 `<compaction_archives>` 列出；`contextRecallGuidance` 明说「摘要是有损的，查精确路径/命令/错误要用 grep/Read 归档文件」（`turn-prompt.ts:846-848`） |
| 旧工具输出 | `tool-output-clearing.ts`：压缩时清理旧的模型/UI 工具输出（保留受保护 token 预算），把「几百个小工具输出」从上下文里挪走 |
| 压缩缺口 | `compaction-gaps.ts`：GAP_SYSTEM + backstop + candidates + verdict（标识符名单 `compaction-identifiers.ts` / `identifierChecklist`） |
| 上下文上限学习 | `contextLimits.ts`：provider 拒答时 `parseRejectedTokens` + `recordRejection`，把该模型上下文窗口 clamp 到被拒值以下；`effectiveContextWindow`、`contextLimitKey` |
| 子代理压缩 | `subagentCompaction.ts`（子代理循环 step 级压缩） |

### 2.4 记忆

| 层 | 内容（证据） |
|---|---|
| 文件记忆（人格/画像/索引） | `~/.config/alma/`：`SOUL.md`（人格）、`USER.md`（用户画像）、`MEMORY.md`（长期精选记忆）、`HEARTBEAT.md`（周期任务清单）、`memory/YYYY-MM-DD.md`（每日笔记）、`people/<name>.md`（带 platform id YAML frontmatter）、`groups/`、`chats/`、`selfies/`、`skills/`（覆盖 bundled）、`plugins/`、`reports/`（`turn-prompt.ts:521-523`） |
| 结构化记忆（SQLite） | `memories` 表 + `memory_embeddings`（`sqlite-vec` 扩展 `vec0.dll/so/dylib`）；`searchMemories(queryEmbedding, {limit=10, threshold=0, userId/userIds/threadId/tags, onlyActivity/skipActivity})` 用 `1 - vec_distance_cosine(embedding, ?)` 排序并在单事务内更新 `lastAccessedAt/accessCount`（`memory-service.ts:813-912`）；`addMemoryWithLLMDedup`、`archiveMemory(ArchiveReason, mergedInto)`、`restoreFromArchive`、`findExactDuplicateGroups`、`findExpiredTemporary`、`createSleepRun` 等 |
| 睡眠整合（sleep） | `memory-sleep-service.ts:1-25`：三层逐级加价——L1 规则（同 namespace 内容完全相同去重、临时记忆 TTL 过期）；L2 向量自相似（cosine ≥ MERGE_THRESHOLD 的簇，按 importance/access/recency 选 survivor，归档近重复）；L3 边界簇（cosine 在 [LLM_LOW, LLM_HIGH]）用 memory tool model 小批量决定 keep/merge/drop；触发：每自然日 `dailyTime` 过后且当日无成功 run（错过则开机补跑），可手动触发 |
| 注入方式 | 自动检索 `retrieveMemoriesForContext` → `formatMemoriesForContext` → `freshTurnContext.memory` → 注入 messages（`server.ts:26540, 29433, 30659`）；**不是 system prompt**；activity 记忆与对话记忆分开（`server-go/internal/memories/activitymem.go`：`memory.activityInChats=false` 可不进 turn） |
| 主动检索指南 | `turn-prompt.ts:819-858` 静态 `contextRecallGuidance`：明确「context window 不是你拥有的全部」，教模型用 `alma memory search/grep`（语义/关键词）、`alma thread search/messages search`（原始对话，含 `--json/--since/--project`）、`alma activity …`、`alma group search/history`、`alma people show`、`alma calendar`；并要求「搜索结果只是预览，要读原文 `alma thread messages <id> 20 --full --offset 0`，跟完 next-offset 才可声称完整；引用 thread/message id；不要把压缩摘要当原文」 |
| 遗留 | `electron/tools/recall.ts`（`recallTool`，语义召回）与 `operateMemory.ts`（`operateMemoryTool`，增删）仅被 `memory-sleep-service.ts`/`activityAnalyzer.ts` 引用 `getEmbeddingProvider`，**不在 `builtInTools` 目录**——现行记忆工具面已让位给自动检索 + CLI/技能 |

### 2.5 工具系统

| 机制 | 内容（证据） |
|---|---|
| 工具目录 | `rawBuiltInTools` **55 键**（实测解析 `tools/builtInTools.ts`）：Bash/BashOutput/KillShell、Read/Write/Edit/Glob/Grep、Task/TaskOutput、Skill/ToolSearch、WebSearch/WebFetch、Browser×11、ChromeRelay×13、widgetReadme/widgetRenderer/pieChart/barChart、AttemptCompletion/SlashCommand/AskUserQuestion、Presentation×10；经 `wrapToolsWithHooks` 包一层；`Edit` 由 getter 在 `str_replace` 与 `hashlineEditTool` 间按设置切换 |
| 目录 vs 线缆 | `activeToolSet.ts:1-31`：完整目录始终载入 `selectedTools`（否则 AI SDK 中途无法加工具），`activeTools` 只决定**上线**子集；硬不变量：永不上全目录（PM-011：曾一次发 ~145 工具、浪费 token 并触发 Anthropic 工具数检查）、常亮工具永不掉（PM-126 掉了 GenUI 工具）；`ALWAYS_ACTIVE_TOOL_KEYS = ToolSearch, AskUserQuestion, widgetReadme, widgetRenderer, pieChart, barChart`；headless 仅 `ToolSearch`；`PTC_ACTIVE_TOOL_KEYS = run_script, Task, TaskOutput`；`TOOL_COMPANIONS`：Bash→{BashOutput,KillShell}、Task→{TaskOutput} |
| ToolSearch | `tools/toolSearch.ts`（15.8 KB）：搜索并激活目录中的工具，缓存结果；把 `activeTools` 扩到新激活项（`expandActiveToolCompanions`） |
| 工具来源 | `builtInTools` + MCP（`serverName__toolName`，`mcpClientManager.getMCPToolSet()`）+ 插件工具（`plugin--id--tool` / 内部 `pluginId.toolName`，API 名形如 `plugin--…`，绕过 MCP `__` 分类）；`resolveToolSelection(toolKeys)` 分派三类（`server.ts:15470-15560`）；MCP 资源工具一并合并 |
| 执行与审批 | 工具 `execute` 外层：超时保护（`afterActive(timeoutMs, …)`，超时 abort 并给模型返回终止说明）、`tool.willExecute` 可取消钩子 → 执行 → `tool.didExecute`、`tool.onError`（可改写错误输出）、`tool-result` 后处理（RTK 式压缩，`toolHooks.ts:360-480`）；Bash 过 `bashApprovalGate` + `bash-analyzer`（riskLevel/model|rule|unchecked/mightModifyFiles — 与审批卡 UI 同源） |
| 子代理 | `Task`（`tools/task.ts` 31.6 KB、`taskManager.ts`、`agentExecutor.ts:1707-2540`）：子类型 `general-purpose / statusline-setup / Explore / Plan / alma-guide / alma-operator / coder`；AI SDK `streamText` 循环（`stepCountIs(maxSteps)`、`prepareStep` 里做 step 预算、steering 合并、压缩）；也可以是外部 CLI/ACP（`executeWithClaudeCode`、`executeWithACPProvider`、`getAcpxPath` 找 bundled `acpx.cmd`）；`subagentControl.ts` 可向运行中的子代理发指令/停止/列出；`subagentCompaction.ts` 独立压缩；Go 侧 `runSubagentInGo` 与 `internal/turns/subagent*.go` |
| 自愈与质量 | `repairToolCall`（`toolCallRepair.ts`：数字参数被写成字符串、相近参数名 path→file_path、缺必填默认值等自愈，不把校验错误退回给模型重试）；`toolResultCleaner.ts`（清理工具结果）；`rtkBridge.ts`（给 Bash 前缀 bundled `rtk` 在**执行时**压缩输出，而不是 TS 侧重写）；`hashline.ts`（`LINE#ID` 行号+内容哈希做地址与 staleness 检查）；`missionHarness.ts`（Planner→Generator→Evaluator 的 GAN 式长程 harness，sprint contract/grading） |
| 外部 ACP/CLI | `acp-session-manager.ts`（91.7 KB）、`acp-launch.ts`、`acpx`、`@mcpc-tech/acp-ai-provider`；ACP provider 在主循环里 `maxSteps: 1`（工具循环在 ACP agent 内部），`acp-session-manager` 管理会话/模型/认证 |

## §3 yy 现状 × alma 对照

yy 数字来自 `docs/generated/facts.md`（生产 483 文件 / 92,896 行、测试 362 / 77,400、50 工具、1,585 Test）；yy 架构来自 `README.md`、`internal/` 与 `docs/_archive/not-doing/2026-12-24-framework-removal-evaluation.md`。

| # | 面 | alma（`ffd0e5582`） | yy（`031e4a7`） | 判定 |
|---|---|---|---|---|
| 1 | 模型/工具底座 | **Vercel AI SDK 7**（`streamText`/`generateText`/`stopWhen`/`prepareStep`/`repairToolCall`/UIMessage/SSE）+ 10 个 `@ai-sdk/*` + 自研编排；ACP/CLI 外部 agent 作为 provider/subagent | **Microsoft Agent Framework for Go**（`github.com/microsoft/agent-framework-go`），OpenAI 兼容 + 7 个预设；无 AI SDK 依赖 | 不同生态：yy 在 Go 里自持循环；alma 把循环交给 AI SDK 并在其上自研 turn 层 |
| 2 | Agent 循环 | turn 五阶段 + retry 壳（空流重试/退避换 AbortController/token-limit 压缩恢复/late-steering/still-generating 安全网）+ `stopWhen` 步数上限 + `AttemptCompletion` 显式完成工具（Gemini 文本模型） | 由框架驱动的对话循环 + 30 次工具调用上限 + 重复调用熔断 + 结束后处理；有「轮次结局分类」；无「显式完成工具」 | yy 可借**显式完成工具**（长任务早停）与**独立 retry 壳**（空流/429/压缩恢复分层） |
| 3 | 工具目录 | 55 内置 + MCP + 插件；全目录常驻、`activeTools` 上线、`ToolSearch` 中途激活；常亮清单 + 宠物工具随行（Bash→BashOutput/KillShell；Task→TaskOutput） | 50 工具按组开关（`toolsurface`，默认仅核心 15 个挂着），MCP 网关阈 15、`request_tools` 解锁 `mcp__*` | **yy 的按组挂载已是「线缆过滤」**；差距是「**目录常驻 + 中途搜索激活**」与「宠物工具随行」的显式规则；alma PM-011/PM-126 两个事故可直接当 yy 的反面用例 |
| 4 | 工具自愈/输出治理 | `repairToolCall` 自愈畸形参数；`toolResultCleaner`；RTK 前缀压缩 Bash 输出；`hashline` 行号+哈希编辑；`toolHooks`（willExecute/didExecute/onError + 超时） | 有 bash 输出保尾截断、输出落 `outputs/`、`run_script`（goja 只读 JS）、`/undo` 文件历史、重复调用熔断、副作用账本；无「参数自愈」与「执行期输出压缩」 | **P0 可借**：参数自愈、输出压缩、hook 取消点（yy 有 `internal/hooks` 可扩事件） |
| 5 | 上下文压缩 | 阈值 80% 默认 + keep 4；四段骨架 + 硬事实 verbatim 回填 + 上限；**原文归档** + `<compaction_archives>`；清理旧工具输出；`contextLimits` 从拒答学上限；子代理独立压缩 | `compaction.tiers` 默认 50/70/90% 三层 + 摘要 + `/compact` + 8/4k 截断；无硬事实回归校验、无原文归档引用（GAP-11）、无上限学习 | **P0 可借**：硬事实不丢校验、原文归档落盘+引用、从 provider 拒答 clamp 窗口、压缩时清旧工具输出 |
| 6 | 系统提示 | 静态头 + `prepareTurnRequest` 追加；`assembleBasePrompt` 纯函数 + Go 孪生 + 共享 golden；prompt caching 友好 | `internal/prompt` 构造 + golden PromptVersion；预算 hard cap（1600 字符） | 两者都有 golden；alma 的「静态/动态分层 + memory 不进 system」可直接对照 yy 的提示词预算 |
| 7 | 记忆 | 文件（SOUL/USER/MEMORY/每日笔记/people/groups/…）+ SQLite sqlite-vec 语义记忆 + LLM 去重 + archive + 三层 sleep；自动注入 messages + CLI 主动召回指南 | `~/.yy/memories/` Markdown（global/project）+ 4 KB 索引 + worklog；`search_chats` 全词 AND；`/memory tidy` 合并去重（已知丢版本）；无向量库（评估结论：触发阈值 >50 MB/>1000 会话） | 方向不同（alma 已有向量+睡眠；yy 坚持原记录+索引）；**可借**：memory 注入 messages（护缓存）、原文可查的召回指南、睡眠三层（供 `/memory tidy` 升级）、activity 与对话记忆分离、`SOUL.md/USER.md` 人格文件分层 |
| 8 | 主动召回 | `contextRecallGuidance` 教模型用 `alma memory search/grep`、`alma thread search/messages search`、`alma activity/group/people/calendar`；要求读原文、跟分页、引用 id | system prompt 有 `search_chats`/`memory_search`/`worklog_search` 工具；有 `search_chats` 区间读取（MEM-01 待做） | 同源理念；可借「**读原文/完整覆盖**」的措辞与「预览≠原文」约束写进 yy 提示/工具描述 |
| 9 | 子代理 | 7 种 `SubagentType`；AI SDK 循环 + maxSteps；运行中 steer/stop/list；外部 Claude Code/Codex via acpx；独立压缩；missionHarness P→G→E | `research`（单问只读）/`fanout`（1–3 并行只读）默认关；无写态子代理；`orchestrator` 有 DAG/状态机 | yy 暂不做写态子代理；可借**子代理类型分层**与**中途 stop/steer** 的接口设计、`Task` 专属压缩 |
| 10 | 技能 | Skill 工具 + 52 bundled（多文件/脚本/playbook）+ skill 自动推荐/提取（afterturn/skillextract） | Skills provider（load_skill/read_skill_resource/run_skill_script）+ `skill_install` 单文件；有自定义命令 | 前份报告已列：多文件 bundle、内置目录、自动提取可借 |
| 11 | PTC | `run_script` = Bun 沙箱 JS 调回环工具端点（provider 无关） | `run_script` = goja 只读 JS（read/search/fetch/store/load/print），把多次小调用折成一次 | yy 已有同类（更受限）；不需要 Bun 沙箱 |
| 12 | 工程体量/风险 | 单文件 47k 行 `server.ts` + 130 KB `agentExecutor.ts`；Node/Go 双实现；`CLAUDE.md`「skill-first 不增内置工具」vs 55 内置工具 | 单 Go、46 包、文件行数上限门禁（archtest） | **不借**双实现与单文件；alma 的 PM-011/PM-126 反例用于 yy 的自检清单 |

## §4 可借项与不借项

### P0（低风险、直接改规则/小模块）

1. **压缩硬事实回归 + 原文归档 + 旧工具输出清理 + 上限学习**（对齐 yy 现有 `internal/compact`）：① 摘要生成后跑「骨架检查 + 上版 Constraints/Hard facts verbatim 回填」；② 被压缩原文落本地归档并在摘要有 `<compaction_archives>` 指针（对应 yy GAP-11）；③ 压缩时清掉旧工具输出（保留最近 N token）；④ 从 provider 的 "prompt too long" 拒答里解析真实 token 上限并下调后续自动压缩阈值。
2. **工具参数自愈 + 执行期输出压缩 + hook 取消点**：在工具分发前修正常见畸形参数（字符串数字、近似参数名、缺省默认）；为长输出工具提供执行期压缩/截断（yy 已有保尾截断，可再加「先压缩再进上下文」的开关）；`internal/hooks` 扩 `tool.willExecute`（可取消）/`tool.didExecute`/`tool.onError` 三类事件。
3. **「目录常驻 + 线缆过滤 + 搜索激活」写成显式规则**：即使 yy 保持按组挂载，也应把「默认线缆集、常亮集、宠物工具随行、中途激活」写进 `toolsurface` 与测试，并加一条回归：「默认不得把全目录上线」。

### P1（需设计）

4. **记忆注入位置与召回指南**：新检索到的相关记忆放进 **messages** 而非 system index（护前缀缓存）；system 里只放静态的「你有这些存储 + 用哪个工具/CLI 查、读原文、跟分页、引用 id」指南；activity/worklog 与对话记忆分开开关。
5. **`SOUL.md / USER.md / MEMORY.md` 文件分层**：yy 只有 `MEMORY.md` 索引 + notes；可评估把「人格 / 用户画像 / 记忆」拆开（或至少把用户画像独立成 `USER.md`）。
6. **`/memory tidy` 升级为三层 sleep**：规则去重/TTL → 向量或词面近重复聚类 → 边界簇 LLM 合并；每次归档可恢复（archive 表/文件），替代当前直接 `Replace`/`os.Remove`（MEM-03）。
7. **子代理接口**：`stop/steer/list` 运行中子代理、按类型分层（Explore/Plan/general 等）、子代理独立压缩——等 yy 引入写态子代理时直接采用。
8. **显式完成工具（`AttemptCompletion`）**：为长任务/多步任务提供一个显式"我已完成"工具，配合 `stopWhen` 提前结束，减少空转轮次。

### P2 或不借

9. 不借：Vercel AI SDK 依赖与 Node/Go 双实现（yy 用 `agent-framework-go`）；47k 行 `server.ts` 式单文件；PTC 的 Bun 沙箱（yy 用 goja 已够）；`missionHarness` 的 Planner→Generator→Evaluator（yy 的 `orchestrator` 已有 DAG，等有真实需求再看）；`recallTool/operateMemoryTool` 遗留导出（不要照抄）。
10. 建议把 alma 的两个事故写进 yy 门禁/注释：PM-011（全工具目录上线 → token 浪费 + Anthropic 工具数上限）与 PM-126（重构建路径把 GenUI 工具从常亮集漏掉）。

## §5 未验证项

1. **未运行 alma**（Node/TS 服务与 Go 服务都未构建、未起）；以上全部来自源码/注释/`PLAN.md`；`streamText` 的真实行为（AI SDK 7）未在本机复现。
2. 未读 `electron/server.ts` 全文（47k 行，只读了主循环 32880-32966、工具分派 15470-15560、若干 import/回调位置）；`generateChatResponse`/`prepareTurnRequest` 的完整代码路径未逐行核对（阶段划分依据 `PLAN.md:425-470` 的权威描述）。
3. 工具数 55 为 `rawBuiltInTools` 源码键计数；运行时 `selectedTools` 还会加 MCP/插件工具，`activeToolSet.ts` 注释称全目录可到 ~145（PM-011），实际最大目录规模未实测。
4. 未验证 `server-go` 的 turn 移植当前是否已承接全部主流 provider 的流（`PLAN.md` B 方案仍按阶段推进，G 系列条目可见持续在迁）；未跑 `server-go` 测试。
5. 记忆检索的向量/LLM 去重/睡眠质量未实测（需要 embedding 模型与 API key）；`memory-service.ts` 的 SQL 只读到 `searchMemories` 主干。
6. 未核对 `recallTool/operateMemoryTool` 是否在别的动态目录里被引用（本机 `rg` 只在 `memory-sleep-service.ts`/`activityAnalyzer.ts` 看到 `getEmbeddingProvider` 引用）；「已不在 builtInTools 目录」为代码审读结论。
7. `52 个 bundled skills`、`7 个 SubagentType` 为文件/类型枚举计数；未逐一确认每个子代理类型是否在 UI 可用。

## §6 下一步（编号选一个，可连续做）

1. 出「yy 压缩增强」设计与实现清单：硬事实 verbatim 回填 + 原文归档 `<compaction_archives>` + 清旧工具输出 + 从 provider 拒答学上下文上限（落点 `internal/compact`、`internal/app/compactrun.go`、`internal/runtime`）。
2. 出「yy 工具治理规则」：工具参数自愈、执行期输出压缩开关、`tool.willExecute/didExecute/onError` hooks、宠物工具随行与 `toolsurface` 回归测试（默认不得全目录上线）。
3. 出「yy 记忆注入与召回指南」改造：相关记忆进 messages 而非 system、静态召回指南（读原文/跟分页/引用 id）、activity/worklog 与对话记忆分开开关。
4. 出「`/memory tidy` → 三层 sleep」方案：规则去重 → 近重复聚类 → 边界簇 LLM 合并 + 归档可恢复（对应 MEM-03）。
5. 出「显式完成工具 + 独立 retry 壳」评估：`AttemptCompletion` 类工具与 `stopWhen` 早停；空流/429/压缩恢复/steering 分层重试（对照 yy `resilience.go`/`retrymodel.go`）。
