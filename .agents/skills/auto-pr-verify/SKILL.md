---
name: auto-pr-verify
description: Prove an auto-pr change with the real checks of this repository - gofmt, vet, build, archtest gates, targeted and full tests, docs facts, visual baseline and a screenshot when the window changed - and write the acceptance table with evidence.
---

# auto-pr-verify: prove it, do not claim it

Run the checks in the worktree and keep the real output. A check that could
not run is a failure, not a pass. Never paste a result you did not see.

## Checks (fast to slow)

```bash
gofmt -l internal/ cmd/                                  # must print nothing
go vet ./internal/... ./cmd/...
go build ./...
GOOS=linux go build ./...
go test ./internal/archtest -count=1                      # D0-D12, budgets, facts, deps
go test ./internal/<changed pkg> -count=1                 # targeted
```

Then the full suite (internal/app takes 3-6 minutes; run it in the background
if the tool supports it and wait for the result):

```bash
go test ./... -count=1 -timeout 20m
```

Conditional checks:

- **Code or test line counts changed** (any `internal/**/*.go` edit):
  ```bash
  YY_FACTS_UPDATE=1 go test ./internal/archtest -run TestDocsFacts -count=1
  go test ./internal/archtest -count=1
  ```
- **Docs changed** (`docs/`): registry `as_of` must be a commit in this repo,
  the doc must be registered and listed in `docs/README.md`, `handover-log.md`
  is append-only. `go test ./internal/archtest -count=1` enforces all of it.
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

Fix the cause, rerun the failed check and the ones after it. At most two
fix rounds per failure; on the third failure stop: leave the branch as it is
(or a draft PR), report the exact failing output to the person, and do not
claim the work is done.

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
