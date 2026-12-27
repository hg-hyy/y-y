# docs/_archive

归档文档：**只读、不登记进 `docs/registry.json`**（门禁 D5 禁止登记 `_archive/` 下文件）。需要时按分类目录读；不要修改正文。

分类目录（门禁 D14 强制：归档文件必须在三目录之一，且在本文件列出）：

- `outdated/` — 过时：已被后续文档取代、早期调研、未推进草案
- `implemented/` — 已实现：计划 / 设计 / 审计 / 差距清单已全部收口
- `not-doing/` — 明确不做：评估结论为否决 / 不迁移 / 不采纳

归档文件名保持归档时的原名（不加日期前缀）。归档时同步：`git mv` 进对应分类目录 → 从 `registry.json` 删除 → 在本文件与 `docs/README.md` 归档表加一行 → 正文入链改为 `_archive/<分类>/<file>`。

## outdated（过时）

| 文件 | 归档日期 | 原因 |
|---|---|---|
| [`outdated/yy-research-report-2026-12-16.md`](outdated/yy-research-report-2026-12-16.md) | 2026-12-18 | 2026-12-16 的 yy 现状调研（18 工具 / 62.6 MB 等数字已过时），结论已被 `2026-12-17-roadmap.md` 与 `adoption-plan.md` 取代 |
| [`outdated/rethinking-claude-code-best-practices.md`](outdated/rethinking-claude-code-best-practices.md) | 2026-12-18 | 外部文章原文摘录（860 行），非结论，零入链 |
| [`outdated/agent-context-notes.md`](outdated/agent-context-notes.md) | 2026-12-18 | 推文合集素材（601 行），零入链 |
| [`outdated/rsi-paper-landscape-2026-12-19.md`](outdated/rsi-paper-landscape-2026-12-19.md) | 2026-12-19 | Awesome RSI 论文梳理，已完整并入 `2026-12-19-rsi.md` §2，避免同主题两份重复 |
| [`outdated/adoption-plan.md`](outdated/adoption-plan.md) | 2026-12-26 | 2026-12-17 早期借鉴方案（Pi / ConeCode / FreeHand / cove），已被 roadmap / next-phase-plan 与落地取代 |
| [`outdated/pi-research.md`](outdated/pi-research.md) | 2026-12-26 | 2026-12-17 早期调研，借鉴项已落地或否决 |
| [`outdated/conecode-research.md`](outdated/conecode-research.md) | 2026-12-26 | 2026-12-17 早期调研，借鉴项已落地或否决 |
| [`outdated/antigravity-research.md`](outdated/antigravity-research.md) | 2026-12-26 | 2026-12-17 早期调研，借鉴项已落地或否决 |
| [`outdated/claude-code-best-practice-research.md`](outdated/claude-code-best-practice-research.md) | 2026-12-26 | 2026-12-17 早期调研，借鉴项已落地或否决 |
| [`outdated/agent-memory-context-research.md`](outdated/agent-memory-context-research.md) | 2026-12-26 | 早期调研，结论已并入 `2026-12-24-memory-retrieval-evaluation.md` |
| [`outdated/windows-agent-toolkit-spec.md`](outdated/windows-agent-toolkit-spec.md) | 2026-12-26 | 2026-12-18 规格草案 v0.3.0，评审指出结构性错误后未推进，无落地记录 |
| [`outdated/windows-agent-toolkit-spec-review.md`](outdated/windows-agent-toolkit-spec-review.md) | 2026-12-26 | 上述草案的评审，随草案归档 |

## implemented（已实现）

| 文件 | 归档日期 | 原因 |
|---|---|---|
| [`implemented/eval-set-design.md`](implemented/eval-set-design.md) | 2026-12-26 | 评测集设计，S1–S5 已落地 `internal/eval` |
| [`implemented/sandbox-rules-design.md`](implemented/sandbox-rules-design.md) | 2026-12-26 | 沙箱路径规则表设计，已落地 |
| [`implemented/artifact-preview-design.md`](implemented/artifact-preview-design.md) | 2026-12-26 | Artifact 预览与安全渲染面，P0/P1 已落地（P2 不做） |
| [`implemented/remote-control-plan.md`](implemented/remote-control-plan.md) | 2026-12-26 | 远程接管方案 A，P0–P3 已落地 |
| [`implemented/remote-relay.md`](implemented/remote-relay.md) | 2026-12-26 | 盲中继 `yy-relay/1` 最小版已落地 |
| [`implemented/2026-12-20-side-chat-design.md`](implemented/2026-12-20-side-chat-design.md) | 2026-12-26 | `/side` 裁剪版 v1 已落地 |
| [`implemented/2026-12-24-teststudio-hardening-plan.md`](implemented/2026-12-24-teststudio-hardening-plan.md) | 2026-12-26 | 运行时加固 B0–B6 全部完成 |
| [`implemented/2026-12-26-gains-development-plan.md`](implemented/2026-12-26-gains-development-plan.md) | 2026-12-27 | 真收益开发计划 P0–P8 全部完成 |
| [`implemented/round2-review-fix-plan.md`](implemented/round2-review-fix-plan.md) | 2026-12-26 | 第二轮复审问题修复计划，已全部完成 |
| [`implemented/round2-review-report.md`](implemented/round2-review-report.md) | 2026-12-26 | 第二轮复审报告，问题已全部修复 |
| [`implemented/audit-report.md`](implemented/audit-report.md) | 2026-12-26 | 安全与质量审计报告，N1–N12 已修复 |
| [`implemented/docs-code-gap-audit.md`](implemented/docs-code-gap-audit.md) | 2026-12-26 | docs × 源码交叉验证，G1–G7 全部修复/勘误 |
| [`implemented/2026-12-20-adversarial-review.md`](implemented/2026-12-20-adversarial-review.md) | 2026-12-26 | 对抗性审查 F1–F10，修复于 `27a7886` |
| [`implemented/2026-12-20-adversarial-review-2.md`](implemented/2026-12-20-adversarial-review-2.md) | 2026-12-26 | 对抗性审查第二轮 A1–A7，修复于 `27a7886` |
| [`implemented/2026-12-21-third-party-audit.md`](implemented/2026-12-21-third-party-audit.md) | 2026-12-26 | 第三方挑剔审查，问题修复于 `1966603` |
| [`implemented/2026-12-23-test-ci-audit.md`](implemented/2026-12-23-test-ci-audit.md) | 2026-12-26 | 测试与 CI 完整性审计，T1–T24 已收口 |
| [`implemented/2026-12-24-mainstream-agent-gap-review.md`](implemented/2026-12-24-mainstream-agent-gap-review.md) | 2026-12-26 | 与主流 Agent 差距检查，G-01..G-10 全部落地，清单已清空 |
| [`implemented/2026-12-20-long-running-harness-gap.md`](implemented/2026-12-20-long-running-harness-gap.md) | 2026-12-26 | 长程 Harness 差距清单，S1–S4 已实现 |
| [`implemented/2026-12-20-multi-agent-gap-matrix.md`](implemented/2026-12-20-multi-agent-gap-matrix.md) | 2026-12-26 | Multi-Agent 40 要点缺口矩阵，机制层已落地（完全缺失 0 项） |
| [`implemented/2026-12-20-multi-agent-cost-benefit.md`](implemented/2026-12-20-multi-agent-cost-benefit.md) | 2026-12-26 | 多 Agent 收益评估，T1 `fanout` 已落地（T2 暂缓） |
| [`implemented/2026-12-20-eval-verification-gap.md`](implemented/2026-12-20-eval-verification-gap.md) | 2026-12-26 | 五条验证判据差距，已闭环（§8 落地记录） |
| [`implemented/2026-12-22-worktree-task-gap.md`](implemented/2026-12-22-worktree-task-gap.md) | 2026-12-26 | Worktree Task 差距，G1–G4 已实现（G5 不做） |
| [`implemented/2026-12-22-diff-capability.md`](implemented/2026-12-22-diff-capability.md) | 2026-12-26 | diff 能力评估，D1–D4/D6 已实现（D5/D7/D8 搁置） |
| [`implemented/2026-12-22-chat-search-gap.md`](implemented/2026-12-22-chat-search-gap.md) | 2026-12-26 | 聊天搜索缺口，L1/L2 已落地（L3 暂不做） |
| [`implemented/2026-12-22-fetch-crawl-library.md`](implemented/2026-12-22-fetch-crawl-library.md) | 2026-12-26 | `fetch_url` 缺陷修复 + library 四工具落地 |
| [`implemented/2026-12-22-crawl-site-test.md`](implemented/2026-12-22-crawl-site-test.md) | 2026-12-26 | 抓取抽测缺陷修复后复跑通过 |
| [`implemented/2026-12-23-powershell-agent-pitfalls.md`](implemented/2026-12-23-powershell-agent-pitfalls.md) | 2026-12-26 | PowerShell 坑规则已合并进 `prompt.ShellNote`（T15 不做） |

## not-doing（明确不做）

| 文件 | 归档日期 | 原因 |
|---|---|---|
| [`not-doing/provider-breadth-evaluation.md`](not-doing/provider-breadth-evaluation.md) | 2026-12-26 | 非 OpenAI 兼容接口本阶段不做（`reject`），仅保留评估结论 |
| [`not-doing/2026-12-24-framework-removal-evaluation.md`](not-doing/2026-12-24-framework-removal-evaluation.md) | 2026-12-26 | 现阶段不做全量去框架重写 |
| [`not-doing/2026-12-24-wails-research.md`](not-doing/2026-12-24-wails-research.md) | 2026-12-26 | 不建议迁移 Wails / FluidUI（只借四块设计） |
| [`not-doing/2026-12-24-horizon-research.md`](not-doing/2026-12-24-horizon-research.md) | 2026-12-26 | 不搬 Python 采集/LLM 流水线进内核、不重写 |
| [`not-doing/2026-12-24-nsgo-nsh-ecosystem.md`](not-doing/2026-12-24-nsgo-nsh-ecosystem.md) | 2026-12-26 | 不替换 MyGo，只定向取经 |
| [`not-doing/2026-12-21-tern-research.md`](not-doing/2026-12-21-tern-research.md) | 2026-12-26 | 不迁移，只借决策不借结构 |
| [`not-doing/kubai-icons-usage-report.md`](not-doing/kubai-icons-usage-report.md) | 2026-12-26 | 不建议整套入仓（按需 20–50 个另议） |
