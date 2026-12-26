---
description: Review recent bugs, rework and reverts, find shared root causes, and turn each into a test, gate or rule
---

Review recent failures in this repository. Scope: $ARGUMENTS

If no scope is given, use the last 30 commits and the newest entries of docs/2026-12-24-handover-log.md.

1. List the real record: bugs, reverts, rework and repeated fixes. Cite each one with a commit hash or a log entry.
2. Group them by shared root cause. One occurrence is noise; two or more is a pattern.
3. For each pattern, pick the cheapest check that would have caught it, in this order: a test or an archtest gate, a line in AGENTS.md, a custom command or skill, and only last a change to the system prompt.
4. For every proposal give the check, the file it goes in, and the command that proves it fails before the fix and passes after it.

Do not change source code in this command. Output the proposals only.
This is the general retro; .agents/skills/auto-pr-retro is the auto-pr loop's own retro after a merged issue PR.
