---
name: auto-pr-verify
description: Prove an auto-pr change with the real checks of this repository - gofmt, vet, build, archtest gates, targeted and full tests, docs facts, visual baseline and a screenshot when the window changed - and write the acceptance table with evidence.
---

# auto-pr-verify: prove it, do not claim it

Run the checks in the worktree and keep the real output. A check that could
not run is a failure, not a pass. Never paste a result you did not see.

## Checks (fast to slow)

Run the repository gates from `AGENTS.md` (single authority for the command
list): first `python -B scripts/verify_fast.py` (gofmt, vet, archtest and the
changed packages), then the builds and the full suite:

```bash
go build ./...
GOOS=linux go build ./...
go test ./... -count=1 -timeout 30m
```

Conditional checks:

- **Code or test line counts changed** (any `internal/**/*.go` edit):
  ```bash
  YY_FACTS_UPDATE=1 go test ./internal/archtest -run TestDocsFacts -count=1
  ```
- **Docs changed** (`docs/`): registration, README listing, `as_of` and
  append-only are enforced by `internal/archtest` (already in
  `verify_fast.py`).
- **Window/UI changed**:
  ```bash
  YY_GOLDEN=1 go test ./internal/app -run '^TestGolden$' -count=1
  ```
  plus build `build.cmd` and open the changed screen in the built `yy.exe`,
  take a screenshot and keep its path as evidence.
- **Security, sandbox or approval changed**: run
  `go test ./internal/ossandbox ./internal/approval ./internal/hooks ./internal/app -count=1`
  and state in the PR that the change is high risk.

## On failure

Follow the failure rule in the auto-pr skill: fix the cause and rerun the
failed check and the ones after it; never claim a check passed without its
output.

## Evidence table

Write the acceptance table for the PR body, using the issue's criteria:

```markdown
| # | Criterion | Met | Evidence |
|---|---|---|---|
| 1 | <criterion> | yes | `go test ./internal/x -run TestY` ok (0.8s) |
| 2 | <criterion> | yes | screenshot: <path> |
```

Paste the exact commands and their last meaningful lines (pass/fail counts,
ok lines, empty `gofmt` output). This table goes into the PR body, not just
the chat.

## Next

`/auto-pr-pr`.
