# Pull request checklist

Every PR in this repository carries its evidence. A PR without the acceptance
table and verification evidence is not ready to merge (and the auto-pr workflow
does not merge it).

## Summary

What changed and why, in two or three sentences.

## Linked issue

Closes #<number>

## Risk tier

Output of `python scripts/auto-pr/risk_tier.py`:

```
risk: <low|medium|high>
```

- **low** / **medium**: the agent may merge once every check is green.
- **high** (CI, hooks, approval, sandbox, gates, dependencies, release config,
  `.agents/`, `scripts/auto-pr/`): a person merges. Do not self-merge.

## Product discipline audit

Required for every PR (see `docs/2026-12-19-product-discipline.md`). Replace every
placeholder; an empty line or a `<...>` placeholder fails the PR evidence gate.

- Goal drift: <does this change the model-visible surface, default surface, storage, UI shell or dependencies? if yes, which drift axis and why is it justified?>
- Security risk: <does this add a new input/render/exec/network surface or weaken an existing boundary? which tests pin it?>
- Delete/merge/retire list: <what this change or its source research retires, or "none">
- Verdict: <admit | admit trimmed | reject>

## Acceptance criteria

| # | Criterion from the issue | Met | Evidence |
|---|---|---|---|
| 1 | | [ ] | |
| 2 | | [ ] | |

## Verification evidence

Paste the commands and their results (or the path to the saved output):

- [ ] `gofmt -l internal/ cmd/` (empty output)
- [ ] `go vet ./internal/... ./cmd/...`
- [ ] `go build ./...` and `GOOS=linux go build ./...`
- [ ] `go test ./internal/archtest -count=1`
- [ ] targeted tests: `go test ./internal/<pkg> -count=1`
- [ ] `go test ./... -count=1 -timeout 20m` (or say why it was not run)
- [ ] docs facts regenerated when code/test counts changed:
      `YY_FACTS_UPDATE=1 go test ./internal/archtest -run TestDocsFacts -count=1`
- [ ] visual baseline or screenshot when the window changed:
      `YY_GOLDEN=1 go test ./internal/app -run '^TestGolden$' -count=1`

## Notes for review

Risks, follow-ups, anything a person should look at first.
