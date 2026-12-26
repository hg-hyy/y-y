# scripts/auto-pr

The tooling behind the auto-pr workflow (`.agents/skills/auto-pr*/SKILL.md`):
one issue per PR, evidence in the PR, CI babysitting, risk-tiered merge and a
guard hook so the agent cannot merge a change that loosens its own rules.

All scripts are Python 3 (stdlib only), cross-platform, and read no
configuration from the repository except the git remotes.

| Script | Purpose |
|---|---|
| `risk_tier.py` | Classify changed paths into `low` / `medium` / `high` risk. |
| `gh.py` | GitHub REST helper: issues, PRs, checks, failing logs, merge. |
| `guard.py` | `pre_tool` (or `pre_bash`) hook: refuses token-file reads, pushes to `main`, and high-risk merges. |
| `check_pr.py` | CI gate: the PR body has a linked issue, the right risk tier, a filled product discipline audit (goal drift, security risk, delete/merge/retire list, verdict), a met acceptance table, ticked evidence, and a human approval for high-risk paths (`test_check_pr.py` self-tests it). |

## One-time setup

1. **Token.** Create a fine-grained personal access token for the repository
   (`hg-hyy/y-y`) with *Contents*, *Pull requests*, *Issues* read/write and
   *Actions* read (for job logs). Write it to `~/.yy/github-token`:

   ```powershell
   New-Item -ItemType Directory -Force "$env:USERPROFILE\.yy" | Out-Null
   Set-Content -NoNewline "$env:USERPROFILE\.yy\github-token" "<token>"
   icacls "$env:USERPROFILE\.yy\github-token" /inheritance:r /grant:r "$env:USERNAME:(R,W)"
   ```

   yy scrubs credential-looking environment variables (`*_TOKEN`, `*_KEY`, ...)
   from the shell commands it runs, so `GH_TOKEN` exported in your terminal
   will not reach `gh.py` inside yy; the file is the reliable route. `gh.py`
   reads `GH_TOKEN` / `GITHUB_TOKEN` / `AUTOPR_TOKEN` first when they are set
   (outside yy), then the file. Never print or copy the token into a prompt.

   The guard refuses a shell command that mentions the token file or
   `YY_GITHUB_TOKEN`, so the agent can only reach GitHub through `gh.py`.

2. **Repository.** `gh.py` uses the `github` git remote (or the first remote
   pointing at github.com); this repository's `origin` is Gitee, so keep the
   `github` remote:

   ```bash
   git remote -v          # github -> https://github.com/hg-hyy/y-y.git
   ```

   Override with `--repo owner/name` or `AUTOPR_REPO`.

3. **Guard hook.** Add the guard as the `pre_tool` hook: it runs before every
   tool call (`bash`, `write_file`, `gh` through bash, ...) and gets the tool
   name in `YY_TOOL` and its arguments JSON in `YY_TOOL_ARGS`. On older yy
   builds without `pre_tool`, `pre_bash` is a bash-only fallback (it sees
   `YY_BASH_COMMAND`). Edit `~/.yy/hooks.json`:

   ```json
   {
     "pre_tool": "if (Test-Path -LiteralPath scripts/auto-pr/guard.py) { python scripts/auto-pr/guard.py; exit $LASTEXITCODE } else { exit 0 }"
   }
   ```

   (PowerShell syntax, the default shell on Windows. On POSIX shells:
   `if [ -f scripts/auto-pr/guard.py ]; then python3 scripts/auto-pr/guard.py; else exit 0; fi`.)

   The file is signed by yy: after editing, open Settings › Security › Hooks,
   check the command hash and click **Confirm hooks**. The `Test-Path` keeps
   the hook harmless in workspaces that do not have this repository.

   What the guard refuses (exit 1, reason goes back to the model):

   - commands that read `~/.yy/github-token` (only `gh.py` touches it);
   - `git push` to `main`/`master` (push a branch, open a PR);
   - `gh pr merge` / `PUT .../pulls/<n>/merge` when the current branch changes
     high-risk paths (see `risk_tier.py`); if the risk tier cannot be computed
     it refuses (fail closed).

   `gh.py pr merge` repeats both checks against the PR's actual files and
   checks, so the rule holds even when the hook is not wired.

4. **Optional: periodic ticket scan.** In yy:

   ```
   /schedule add every 30m Check GitHub for open issues (python scripts/auto-pr/gh.py issue list --state open). Prefer issues labelled auto-pr when labels are present; if one has a spec (## Goal / ## Acceptance criteria) and no chat is working on it, run /auto-pr-tdd for the lowest-numbered issue; otherwise report "nothing to do".
   ```

   Labels are optional: a fine-grained token may not be allowed to create or
   apply them (`gh.py` prints a note when a requested label was not applied),
   so the loop also works on plain open issues that carry a spec.

## Risk tiers

`risk_tier.py` looks only at changed paths and takes the highest tier:

- **high** (a person merges, even with green checks): `.github/`,
  `scripts/auto-pr/`, `.agents/`, `.yy/`, `AGENTS.md`, `CLAUDE.md`,
  `internal/hooks/`, `internal/approval/`, `internal/policy/`,
  `internal/guard/`, `internal/sandbox/`, `internal/ossandbox/`,
  `internal/procjob/`, `internal/seal/`, `internal/dpapi/`,
  `internal/app/hooksettings.go`, `internal/app/hookaudit.go`,
  `internal/app/auditlog.go`, `internal/archtest/`, `docs/registry.json`,
  `go.mod`, `go.sum`, `mygo.json`, `build.cmd`, `release.cmd`.
- **low**: `docs/`, `screenshots/`, `.ai-memory/`, `CHANGELOG.md`,
  `README.md`, `LICENSE`, `THIRD_PARTY_NOTICES.md`.
- **medium**: everything else (app code, cmd, tests, other scripts).

Why high must wait for a person: a PR must not loosen its own referee. CI,
hooks, approval, the sandbox, the gates and the workflow scripts are the
referee.

## PR evidence gate (CI)

`.github/workflows/ci.yml` has a `PR evidence (pull_request)` job that runs
`check_pr.py` on every pull request (and `test_check_pr.py` first, so the gate
itself stays honest). It fails the PR until:

- the body is not the unfilled template, the Summary is filled, and it links
  an issue with `Closes #<number>`;
- the `risk: <tier>` line matches `risk_tier.py` on the PR's changed files;
- the `Product discipline audit` section answers all four questions from
  `docs/2026-12-19-product-discipline.md` (goal drift, security risk, delete/merge/retire
  list, verdict `admit` / `admit trimmed` / `reject`) with no blank or `<...>`
  placeholder;
- every acceptance-criteria row is marked met (`[x]`) and has evidence;
- the required evidence lines are ticked: gofmt, go vet, go build, archtest,
  targeted tests, full tests (the conditional facts and visual lines may stay
  unticked);
- a high-risk PR has an approving review from someone other than its author
  (fail closed when the reviews cannot be fetched).

Run it locally before pushing:

```bash
python scripts/auto-pr/check_pr.py --body-file .git/pr-body.md --title "..." \
  --files <(git diff --name-only origin/main...HEAD) --number <n> --author <login> --check-reviews
```

## Quick use

```bash
python scripts/auto-pr/risk_tier.py                 # this branch vs main
python scripts/auto-pr/risk_tier.py --worktree      # include uncommitted files
python scripts/auto-pr/gh.py whoami
python scripts/auto-pr/gh.py issue list --state open
python scripts/auto-pr/gh.py issue show 123
python scripts/auto-pr/gh.py pr checks 45 --wait 1800
python scripts/auto-pr/gh.py pr logs 45
python scripts/auto-pr/gh.py pr merge 45 --method squash
```

`pr merge` exits non-zero when the PR is high risk, already closed, or its
checks are not green; a person merging a high-risk PR by hand can add
`--allow-high`.

## Failure handling

Verify, CI and review each get one fix and re-run, a second fix and re-run,
and on the third failure the loop stops: push what exists as a draft PR,
comment the failing output, and hand it back to the person.
