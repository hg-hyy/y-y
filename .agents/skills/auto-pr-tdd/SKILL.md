---
name: auto-pr-tdd
description: Implement one auto-pr issue in its own git worktree - read the issue, write the failing test first, implement, keep the change inside the issue, commit on the branch.
---

# auto-pr-tdd: one issue, one worktree, tests first

## 1. Take one issue

```bash
python scripts/auto-pr/gh.py issue list --state open
python scripts/auto-pr/gh.py issue show <n>
```

Prefer issues labelled `auto-pr` when labels are present (`--label auto-pr`);
a fine-grained token may not be allowed to apply labels, so fall back to the
open issues that carry a spec (`## Goal` / `## Acceptance criteria`).

Read the issue, its acceptance criteria and the recorded decisions. Only ask
the person about something the issue does not answer; otherwise pick the
documented default and note it in the PR.

## 2. Work in its own worktree

```
/worktree feat/issue-<n>
```

This creates a git worktree for the chat under `~/.yy/worktrees/<session>` on
the new branch, so other chats and the main checkout are untouched. Confirm
with `/worktree` (it prints the folder and branch). Do not edit files outside
the worktree.

## 3. Write the failing test first

Add or extend a test that fails for the missing behavior and run it to see it
fail (the real failure, not a compile error if avoidable):

```bash
go test ./internal/<pkg> -run TestName -count=1
```

For gates and rules, add the check to `internal/archtest` only when the issue
asks for it (that package is high risk). For UI changes, note which golden or
screenshot will prove the result in the verify step.

## 4. Implement

- Smallest change that satisfies the issue; do not refactor unrelated code.
- Follow the package's existing patterns (see `docs/2026-12-17-port-design.md` and
  `docs/2026-12-24-handover.md` section 4 for the gates).
- Keep `gofmt` clean as you go: `gofmt -l internal/ cmd/` must print nothing.
- If the issue turns out wrong or needs a product decision, comment on the
  issue with `python scripts/auto-pr/gh.py issue comment <n> --body "..."` and
  stop instead of widening the scope.

## 5. Commit on the branch

```bash
git status --short
git add <changed files>
git commit -m "<type>: <what> (#<n>)"
```

One issue, one branch, one PR. Never commit on `main`, never push `main`.
If the change touches a high-risk path (see `scripts/auto-pr/risk_tier.py`),
say so in the commit body and in the PR: a person merges it.

## 6. Next

Run `/auto-pr-verify` before pushing anything.
