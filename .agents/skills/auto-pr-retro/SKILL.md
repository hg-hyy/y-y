---
name: auto-pr-retro
description: After an auto-pr issue is merged, review what went wrong and turn a repeated mistake into an automated check (archtest rule, golden case, docs gate, CI step or guard rule) in its own PR.
---

# auto-pr-retro: a repeated mistake becomes a check

Run this after an issue's PR is merged (or when the loop stopped on a
failure). Keep it short and concrete.

## 1. Collect what happened

Look at the real record, not memory: the PR's CI failures and their logs
(`python scripts/auto-pr/gh.py pr logs <n>`), verify failures, review
comments, and anything the person corrected by hand. Name each failure in one
line: symptom, cause, how it was fixed.

## 2. Ask: has this happened before?

Search for the same mistake: `docs/2026-12-24-handover-log.md`, `.ai-memory/`,
`git log --oneline -30`, existing issues labeled `auto-pr` or `retro`. One
occurrence is noise; the second time is a check waiting to be written.

## 3. Turn it into a check

Pick the cheapest check that would have caught it:

- **Repository invariant** -> a rule in `internal/archtest` (like D0-D12,
  budget, dependency direction) with a test that fails without the fix.
- **Behavior** -> a table test or golden case (`internal/app` golden, eval
  case under `internal/eval`).
- **Process** -> a step in `.github/workflows/ci.yml`, or a rule in
  `scripts/auto-pr/guard.py` / `risk_tier.py`.
- **Documentation** -> a gate in `internal/archtest/docs_test.go`, or a line
  in `.agents/skills/auto-pr*/SKILL.md` when the agent itself needs the rule.

Open it as its own PR (`correct: <what the check prevents>`), containing the
check and, when practical, a test that shows the old behavior failing. These
paths are high risk (`internal/archtest/`, `.github/`, `.agents/`,
`scripts/auto-pr/`): a person merges.

```bash
/worktree fix/issue-<n>-correct
# ... add the check ...
python scripts/auto-pr/risk_tier.py
```

## 4. Record the retro

Comment three lines on the finished issue so the next run can find it:

```bash
python scripts/auto-pr/gh.py issue comment <n> --body "Retro: <what failed>. Cause: <why>. Prevented by: <check or PR #>."
```

If nothing repeated, say so in one line and stop; do not invent process.
