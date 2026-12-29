# scripts

Offline helpers that support development and CI. They are not part of the yy
binary. Everything here uses only the Python 3 standard library.

| Script | Purpose |
|---|---|
| `verify_fast.py` | Local fast gate: gofmt, `go vet`, archtest, eval, the scripts' Python self-tests (see `SELF_TESTS`) and (for app changes) the app smoke tests. Run `python -B scripts/verify_fast.py` before committing; its tests live in `test_verify.py`. |
| `verify_full.py` | Full gate wrapper for release-style checks. |
| `test_all.py` | Whole test suite with the app package sharded across processes; used by the CI `test` job. Tests live in `test_test_all.py`. |
| `coverage_ratchet.py` | Coverage floor check on the merged profile (`coverage_baseline.json`); tests in `test_coverage_ratchet.py`. |
| `flaky_rerun.py` | Re-runs failed tests to tell flakes from real failures; tests in `test_flaky_rerun.py`. |
| `mutation_probe.py` | Line-level mutation probe for `internal/dsv` and `internal/xlsx`; tests in `test_mutation_probe.py`. |
| `release_smoke.py` | Smoke test on the built binary: version, CSV open, xlsx preview; tests in `test_release_smoke.py`. |
| `audit_slow_nodes.py` | Read-only slow-node audit over `~/.yy/audit.jsonl` and session journals; tests in `test_audit_slow_nodes.py`. |
| `frame_stats_check.py` | Checks `MYGO_FRAME_STATS=1` frame lines against the 120Hz frame budget (default 8.333 ms, `--skip-first` for startup, `--min-frames` so an empty log cannot pass); acceptance gate for `docs/2026-12-29-120hz-optimization-plan.md`; tests in `test_frame_stats_check.py`. |
| `suite_inventory.py` | Read-only inventory of tests and gates: assertion styles classified by an embedded Go AST scan (substring-only / nil-only / noassert), skips, sleeps, coverage gaps and baseline age, golden oracle fields/splits, fuzz/bench, mutation scope; companion to `docs/2026-12-29-test-gate-effectiveness-audit.md`. |
| `check_action_pins.py` | Verifies every GitHub Actions `uses:` is pinned to a full commit SHA. |
| `pack_native.py`, `pack_text.py` | Packaging helpers for the release build. |
| `auto-pr/` | PR evidence gate and its self-tests. |
| `precommit.py` | Optional light pre-commit hook (gofmt + archtest). Tests in `test_precommit.py`. |

## Optional pre-commit hook

The hook only checks; it never edits files, stages changes or creates a commit.
It runs `gofmt -l cmd internal` and `go test ./internal/archtest -count=1`, and
on failure prints a hint to run `python -B scripts/verify_fast.py`.

```sh
python -B scripts/precommit.py --install     # write .git/hooks/pre-commit
python -B scripts/precommit.py --uninstall   # remove the hook again
python -B scripts/precommit.py               # run the same checks by hand
python -B scripts/precommit.py --skip-archtest   # gofmt only
```

- Installation refuses to overwrite a hook not written by this script unless
  `--force` is given; uninstall removes only a hook carrying the `yy-precommit`
  marker.
- Skip a single commit with `git commit --no-verify` or `YY_SKIP_PRECOMMIT=1`.
- Self-tests: `python -B scripts/test_precommit.py` (run from `scripts/`).
