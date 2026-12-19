---
name: auto-pr-pr
description: Open the PR for an auto-pr issue with its evidence, watch CI, fix failures at most twice, then merge only low or medium risk changes whose checks are green and leave high risk ones for a person.
---

# auto-pr-pr: evidence, CI, risk-tiered merge

## 1. Risk first

From the worktree, with the branch committed and the tree clean:

```bash
python scripts/auto-pr/risk_tier.py
```

`low` or `medium` may be merged by the agent once checks are green. `high`
(CI, hooks, approval, policy, sandbox, gates, dependencies, release config,
`.agents/`, `scripts/auto-pr/`, `docs/registry.json`) is merged by a person.

## 2. Push the branch

```bash
git push -u github HEAD
```

Use the `github` remote (this repo's `origin` is Gitee; the PR and CI live on
GitHub). Never push `main` or `master`; the guard refuses it.

## 3. Open the PR

Fill in `.github/pull_request_template.md` and write it to `.git/pr-body.md`
(not tracked): summary, `Closes #<n>`, risk tier block, the acceptance table
with evidence from `/auto-pr-verify`, and the verification commands.

```bash
python scripts/auto-pr/gh.py pr create --title "<type>: <what> (#<n>)" --head <branch> --base main --body-file .git/pr-body.md
```

CI runs `PR evidence (pull_request)` (`scripts/auto-pr/check_pr.py`) on the
PR: it fails until the body links the issue, states the risk tier that
`risk_tier.py` computes, marks every acceptance row met with evidence, ticks
the required evidence lines, and (for high risk) has an approving review from
someone other than the author. Check locally before pushing if unsure:
`python scripts/auto-pr/check_pr.py --body-file .git/pr-body.md --title "..." --files <(git diff --name-only github/main...HEAD)`.

A high-risk PR is still opened normally; the merge stays with the person.

## 4. Babysit the checks

```bash
python scripts/auto-pr/gh.py pr checks <n> --wait 1800
```

`--wait` polls until checks finish (exit 0 green, 2 still pending after the
timeout, 1 failed). On failure read the failing jobs:

```bash
python scripts/auto-pr/gh.py pr logs <n>
```

Fix the cause on the branch, commit, push, and wait again. At most two fix
rounds; on the third failure mark the PR as draft (comment on it), tell the
person what failed, and stop.

## 5. Merge or hand over

Low or medium risk and checks green:

```bash
python scripts/auto-pr/gh.py pr merge <n> --method squash
```

`pr merge` itself re-checks the PR's files and checks and refuses a high-risk
PR or non-green checks. If it refuses, do not work around it (no direct API
call, no `gh pr merge`): report the refusal.

High risk, or checks that will not go green:

```bash
python scripts/auto-pr/gh.py issue comment <n> --body "PR #<n> is ready for a person to merge: risk high (<files>). All checks green: <summary>."
```

Then stop and tell the person which PR needs them.

## 6. Close out

- The PR body's `Closes #<n>` closes the issue when merged; if the issue is
  still open after the merge, close it:
  `python scripts/auto-pr/gh.py issue close <n> --comment "Merged in PR #<n>."`
- Remove the chat's worktree: `/worktree off`.
- Run `/auto-pr-retro` for the issue.
