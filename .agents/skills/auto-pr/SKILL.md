---
name: auto-pr
description: Run the auto-pr loop in yy - spec, one issue per PR, isolated worktree, tests first, real verification, evidence in the PR, CI babysitting, risk-tiered merge, retro. Use when asked to work through issues or tickets end to end without a person in the loop.
---

# auto-pr: the loop

This repository ships a small auto-pr workflow: the agent takes one GitHub
issue at a time, implements it in its own git worktree, proves it with real
checks, opens a PR with evidence, watches CI, merges only low/medium risk
changes itself, and turns repeated mistakes into automated checks.

The pieces live in the repository, not in this prompt:

| Piece | Where |
|---|---|
| Spec / implement / verify / PR / retro skills | `.agents/skills/auto-pr-*/SKILL.md` |
| GitHub REST helper (issues, PRs, checks, merge) | `scripts/auto-pr/gh.py` |
| Risk tier by changed paths | `scripts/auto-pr/risk_tier.py` |
| Merge / push / token guard (hook) | `scripts/auto-pr/guard.py` |
| PR evidence gate (CI job `PR evidence (pull_request)`) | `scripts/auto-pr/check_pr.py` |
| PR evidence template | `.github/pull_request_template.md` |
| Setup and token notes | `scripts/auto-pr/README.md` |

## The loop

1. **Spec** (`/auto-pr-spec`): settle the spec with the person, split it into
   GitHub issues, get the decisions that need the person once, record them in
   the issue. One issue = one PR.
2. **Implement** (`/auto-pr-tdd`): pick one issue, `/worktree feat/issue-<n>`,
   write the failing test first, implement, keep the change inside the issue.
3. **Verify** (`/auto-pr-verify`): run the real checks (tests, gates, build,
   visual baseline, desktop screenshot when the window changed) and write the
   acceptance table with evidence.
4. **PR** (`/auto-pr-pr`): push the branch, open the PR with the template and
   evidence, `pr checks --wait`, fix failures at most twice.
5. **Merge**: run `python scripts/auto-pr/risk_tier.py`. Low or medium risk and
   every check green: `python scripts/auto-pr/gh.py pr merge <n> --method squash`.
   High risk: leave the PR for a person and say why.
6. **Retro** (`/auto-pr-retro`): after the merge, turn any repeated failure into
   a check (archtest rule, golden case, docs gate, CI step) in a follow-up PR.

## Hard rules

- **One issue, one PR, one branch.** Do not mix unrelated changes.
- **Never push to `main`/`master`.** Always a branch + PR.
- **A PR cannot loosen its own referee.** Changes under `.github/`,
  `internal/hooks/`, `internal/approval/`, `internal/policy/`,
  `internal/guard/`, `internal/sandbox/`, `internal/ossandbox/`,
  `internal/archtest/`, `go.mod`/`go.sum`, `mygo.json`, `build.cmd`,
  `release.cmd`, `.agents/`, `scripts/auto-pr/`, `docs/registry.json` are high
  risk: a person merges them, even if every check is green.
- **Evidence or it did not happen.** The PR body carries the acceptance table
  and the commands with their results (see `.github/pull_request_template.md`).
- **Fail closed.** A check that cannot run is a failure, not a pass. If the
  risk tier cannot be computed, do not merge.
- **Stop after two failed fixes** on the same step (verify, CI, review): make
  the PR a draft, comment what failed, and tell the person.
- **The GitHub token is not yours to read.** Use `scripts/auto-pr/gh.py`; never
  `cat` the token file, never echo the token. The hook refuses both that and a
  high-risk merge.

## GitHub access

`python scripts/auto-pr/gh.py --help`. Token: `GH_TOKEN`/`GITHUB_TOKEN` if set,
otherwise `~/.yy/github-token` (yy scrubs credential environment variables from
shell commands, so the file is the reliable route inside yy). Repo: the
`github` git remote, or `--repo owner/name`. Subcommands: `whoami`,
`issue list|show|create|comment|close`, `pr create|view|files|checks|merge`.

`pr merge` itself refuses a high-risk PR and a PR whose checks are not green,
so the rule does not depend on the caller remembering it.

## Failure handling

A failure in verify, CI or review gets one fix and re-run, a second fix and
re-run, and on the third failure the loop stops: push what exists as a draft
PR, comment the failing output on the PR and the issue, and tell the person.

## When not to use this

- Exploratory work, research notes or questions: just answer, do not open PRs.
- Anything the person has not approved as an issue: settle the spec first.
- High-risk changes still go through this loop, but the merge is the person's.
