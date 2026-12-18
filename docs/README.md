# yy docs 索引

> 本目录的**唯一人读索引**。机器可读元数据在 [`registry.json`](registry.json)；门禁由 `internal/archtest/docs_test.go`（D0–D7）检查；维护约定见 [`2026-12-18-docs-治理方案.md`](2026-12-18-docs-治理方案.md)。

## 状态图例

- 🟢 **active** — 当前有效，改代码前先读
- ✅ **implemented** — 已实现的设计，追溯用
- 🟡 **todo** — 计划中（当前无）
- 🔵 **reference** — 调研 / 审计 / 冻结参考（按 `as_of` 读，不要求最新）
- 📜 **log** — 只追加日志

## 宪法与路线（active）

| 文档 | 说明 |
|---|---|
| [`port-design.md`](port-design.md) | 🟢 移植设计方案 · 阶段目标 · 验收标准 |
| [`security.md`](security.md) | 🟢 安全模型与边界（shell 无沙箱、审批不是隔离边界） |
| [`release.md`](release.md) | 🟢 发布与自动更新（构建、签名、回滚） |
| [`roadmap.md`](roadmap.md) | 🟢 后续开发路线图 |
| [`2026-12-18-docs-治理方案.md`](2026-12-18-docs-治理方案.md) | 🟢 docs 治理方案 v2（门禁 D0–D11、registry schema、维护约定） |

## 对比与设计（active / implemented）

| 文档 | 说明 |
|---|---|
| [`yy-vs-TestStudio-agent-差异比对.md`](yy-vs-TestStudio-agent-差异比对.md) | 🟢 yy × TestStudio Agent 层交叉比对（唯一权威；§19 含已合并的原对比文档独有内容） |
| [`2026-12-18-yy-agent-评测集设计.md`](2026-12-18-yy-agent-评测集设计.md) | ✅ 评测集设计（S1–S4 已落地 `internal/eval`） |
| [`yy-sandbox-rules-设计.md`](yy-sandbox-rules-设计.md) | ✅ 沙箱路径规则表设计（已落地） |

## 调研与审计（reference）

| 文档 | 说明 |
|---|---|
| [`yy-审计报告.md`](yy-审计报告.md) | 🔵 安全与质量审计报告（`as_of 5319a8d`，N1–N12 已修复） |
| [`yy-借鉴方案.md`](yy-借鉴方案.md) | 🔵 从 Pi / ConeCode / FreeHand / cove 取什么、怎么落 |
| [`yy-internal-app-优化方案.md`](yy-internal-app-优化方案.md) | 🔵 `internal/app` 优化方案（`as_of 6080193`） |
| [`mygo-调研报告.md`](mygo-调研报告.md) | 🔵 MyGo 生态调研 |
| [`harness-调研报告.md`](harness-调研报告.md) | 🔵 最小 harness vs 重 harness 对照 |
| [`pi-调研报告.md`](pi-调研报告.md) | 🔵 Pi 深度调研 |
| [`conecode-调研报告.md`](conecode-调研报告.md) | 🔵 ConeCode 深度调研 |
| [`antigravity-调研报告.md`](antigravity-调研报告.md) | 🔵 Google Antigravity 深度调研 |
| [`claude-code-best-practice-调研报告.md`](claude-code-best-practice-调研报告.md) | 🔵 claude-code-best-practice 深度调研 |
| [`agent-memory-context-仓库调研.md`](agent-memory-context-仓库调研.md) | 🔵 Agent 记忆与上下文仓库调研（长期记忆依据） |
| [`reference/README.md`](reference/README.md) | 🔵 TestStudio 参考文档索引（14 篇，`reference/teststudio/`） |

## 日志（log，只追加）

| 文档 | 说明 |
|---|---|
| [`handover.md`](handover.md) | 📜 yy 交接日志（最新批次在文末） |

## 归档（`_archive/`，不登记、只读）

| 文档 | 归档原因 |
|---|---|
| [`_archive/yy-调研报告-2026-12-16.md`](_archive/yy-调研报告-2026-12-16.md) | 结论已被 roadmap / 借鉴方案取代 |
| [`_archive/Rethinking-Claude-Code-best-practices.md`](_archive/Rethinking-Claude-Code-best-practices.md) | 原文摘录，非结论 |
| [`_archive/agent-上下文.md`](_archive/agent-上下文.md) | 推文合集素材 |

## 维护约定

1. **新增文档**：放进 `docs/`（外部冻结参考放 `docs/reference/<来源>/`），在 `registry.json` 加一条，并在本文件对应分区加一行。
2. **改状态**：只改 `registry.json` 的 `status` / `as_of` / `note`，正文不用动。
3. **同主题只留一篇 active**（`topic` 相同）；被取代的改 `reference` 并在 `note` 写"被 `<file>` 取代"。
4. **归档**：用 `git mv docs/<file> docs/_archive/<file>-<日期>.md`，从 `registry.json` 删除，在本文件"归档"表加一行；不要 `rm`。
5. **数字不手写**：代码量 / 工具数 / 测试数引用 `docs/generated/facts.md`（P2 落地）。
6. **不写"最终版 / v2 / 最新"**：用 `status` + `as_of` 表达。
7. 门禁：`go test ./internal/archtest -count=1`（D0–D7 当前生效；D8–D11 见治理方案 §6）。
