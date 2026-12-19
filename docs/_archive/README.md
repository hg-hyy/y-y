# docs/_archive

归档文档：**只读、不登记进 `docs/registry.json`**（门禁 D5 禁止登记 `_archive/` 下文件）。需要时按文件名日期与 git 历史读；不要修改正文。

| 文件 | 归档日期 | 原因 |
|---|---|---|
| [`yy-research-report-2026-12-16.md`](yy-research-report-2026-12-16.md) | 2026-12-18 | 2026-12-16 的 yy 现状调研（18 工具 / 62.6 MB 等数字已过时），结论已被 `roadmap.md` 与 `adoption-plan.md` 取代 |
| [`rethinking-claude-code-best-practices.md`](rethinking-claude-code-best-practices.md) | 2026-12-18 | 外部文章原文摘录（860 行），非结论，零入链；结论性内容见 `claude-code-best-practice-research.md` |
| [`agent-context-notes.md`](agent-context-notes.md) | 2026-12-18 | 推文合集素材（601 行），零入链；结论性内容见 `agent-memory-context-research.md` |
| [`rsi-paper-landscape-2026-12-19.md`](rsi-paper-landscape-2026-12-19.md) | 2026-12-19 | Awesome RSI 论文梳理（34 benchmark / 172 method），已完整并入 `rsi.md` §2，避免同主题两份重复 |

归档方式：`git mv docs/<file> docs/_archive/<stem>-<日期>.md`（已跟踪文件）或直接移动（未跟踪文件），随后从 `registry.json` 删除并更新 `docs/README.md` 的归档表。
