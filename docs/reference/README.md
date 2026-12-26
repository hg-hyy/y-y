# 外部参考文档（reference）

> 来源：`C:\Users\Administrator\Desktop\TestStudio\docs`（2026-12-18 复制；原仓库 `master` / `f271b83c`）
> 性质：**冻结的参考资料**，不是 yy 的设计或规范。文中代码路径（`src/Agent/...`）、工具数、门禁名、测试数均属 TestStudio，**不适用于 yy**；只借方法与判据。
> 处理：仅去掉 BOM 并把 CRLF 统一为 LF，正文未改；两篇含中文的源文件按 yy 命名规则改为英文名，原文件名见下表"原文件名"列。

## teststudio/（14 篇）

| 文档 | 原文件名（仅改名者） | 行数 | 主题 | 对 yy 的用途 |
|---|---|---:|---|---|
| `agent-harness-cross-validation.md` | `Agent-Harness横向交叉验证-8个主流Agent×五层质量闸门.md` | 927 | 8 个主流 harness 的五层质量闸门横向对照 | 对照 yy 自己的质量门禁（`archtest` / golden / 视觉基线）缺哪一层 |
| `agent-eval-metrics-2026-11-30.md` | — | 182 | 10 个 Agent 评测指标口径 + 46 条工程纪律落点 | 扩 `internal/eval` 的指标与判定器（LLM Judge、工具调用准确率、步数效率） |
| `agent-discipline-2026-11-16.md` | — | 82 | 对话纪律：哪些判据必须写进提示词、哪些能靠代码硬拦 | 改 `internal/prompt` 前先读；每条纪律都要有代码看门人 |
| `agent-budget-2026-11-17.md` | — | 284 | 分段 token 估算 + 按模型自校准、输出预算联动、卡住检测、SOP 段落兜底 | yy 的上下文估算、每轮预算与卡死检测 |
| `system-prompts-leaks-research.md` | `system-prompts-leaks-深度调研.md` | 240 | 系统提示词语料库：9 条可复用的行为规约写法与提示词膨胀测量 | 写/精简 yy 系统提示词的判据 |
| `skills-over-mcp-2026-12-13.md` | — | 282 | MCP Skills 官方扩展（SEP-2640）：`skills/list`、`skills/get`、发布与消费 | yy 的 skills + MCP 路线（先发布、后消费） |
| `agent-skills-deep-research-2026-12-12.md` | — | 447 | addyosmani/agent-skills：技能六部件、四原则、CI 级触发度量 | yy `internal/skills` 的设计与"技能是否真的被触发"的评测 |
| `cross-agent-shared-memory-2026-12-13.md` | — | 203 | 跨 agent 共享记忆本机实测（basic-memory / ai-memory） | yy 全局记忆（`memory_write scope=global`）的存储与写入口选型 |
| `compaction-enhancement-2026-12-08.md` | — | 163 | 压缩链路诊断：缺的是"摘要里保留什么" | yy `internal/compact` 的摘要提示词与结构校验 |
| `tool-boundaries-research-2026-12-08.md` | — | 120 | 工具边界五层：模型可见面 / 执行权限 / 数据路径 / 跨 Agent 授权 / 会话归属 | yy 的工具装载、`request_tools`、MCP 网关与审批边界 |
| `prompt-injection-and-permission-isolation-2026-12-08.md` | — | 117 | 提示词注入与权限隔离：OWASP LLM01 / NIST / Rule of Two | yy 安全模型（`docs/2026-12-19-security.md`）的补充判据 |
| `agent-form-assessment-2026-12-14.md` | — | 263 | Agent 形态评估：薄内核 + 厚产品 + 开放生态三分法 | yy 的形态定位与"不要长成单体"的约束 |
| `claude-code-tool-coverage-check-2026-12-08.md` | — | 101 | Claude Code 13 项内置工具覆盖核对 | yy 35 工具的对标清单（看能力不只看名字） |
| `mcp-cli-2026-12-07.md` | — | 102 | `mcp add/list/get/remove` 命令行、两个 scope、用户级技能根 | yy `yy mcp` / `yy skill` CLI 的交互与落盘 |

## 使用约定

- 引用时写 `docs/reference/teststudio/<file>.md`，并注明"TestStudio 口径，2026-12-18 复制"。
- 不把这里的数字抄进 yy 的正文；yy 自己的数字见 `docs/generated/facts.md`（规划中）。
- 与 yy 已有文档重叠的主题（Pi / FreeHand / 内存仓库 / 审计）不重复收录，见 `docs/2026-12-18-docs-governance.md` §3。
