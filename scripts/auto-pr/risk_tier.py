#!/usr/bin/env python3
"""Classify the files a branch changes into a risk tier.

The auto-pr workflow lets the agent merge its own PRs only when the change is
low or medium risk. Anything that can change the rules themselves (CI, hooks,
approval, the sandbox, the gates, dependencies, release config, the workflow's
own scripts and skills) is high risk and waits for a person.

Usage:
  python scripts/auto-pr/risk_tier.py                 # diff of the branch vs its base
  python scripts/auto-pr/risk_tier.py --worktree      # also uncommitted and untracked files
  python scripts/auto-pr/risk_tier.py --base origin/main
  python scripts/auto-pr/risk_tier.py --files a b c   # classify explicit paths
  python scripts/auto-pr/risk_tier.py --json          # machine readable
  python scripts/auto-pr/risk_tier.py --gate high     # exit 1 when the tier is high

Exit codes: 0 ok, 1 refused by --gate or git failed, 2 usage error.
"""

import argparse
import json
import os
import subprocess
import sys

LOW = "low"
MEDIUM = "medium"
HIGH = "high"
ORDER = {LOW: 0, MEDIUM: 1, HIGH: 2}

# A PR that touches any of these can weaken the referee: it must not merge
# itself. Paths are prefixes (directories end with /) or exact files.
HIGH_RULES = (
    # CI, release and repo automation
    ".github/",
    "scripts/auto-pr/",
    # Agent instructions and skills are prompts that drive every run
    ".agents/",
    ".yy/",
    "AGENTS.md",
    "CLAUDE.md",
    # Hooks, approval, policy, guard and sandbox: the referee itself
    "internal/hooks/",
    "internal/approval/",
    "internal/policy/",
    "internal/guard/",
    "internal/sandbox/",
    "internal/ossandbox/",
    "internal/procjob/",
    "internal/seal/",
    "internal/dpapi/",
    "internal/app/hooksettings.go",
    "internal/app/hookaudit.go",
    "internal/app/auditlog.go",
    "internal/app/auditlog_test.go",
    # Gates, budgets and docs registry: changing a check is high risk
    "internal/archtest/",
    "docs/registry.json",
    # Dependencies and release config
    "go.mod",
    "go.sum",
    "mygo.json",
    "build.cmd",
    "release.cmd",
)

# Docs and static assets: low risk.
LOW_RULES = (
    "docs/",
    "screenshots/",
    ".ai-memory/",
    "CHANGELOG.md",
    "README.md",
    "LICENSE",
    "THIRD_PARTY_NOTICES.md",
)

# Everything else (app code, cmd, scripts, tests) is medium.


def tier_for(path):
    """Return the risk tier of one repository-relative path (forward slashes)."""
    p = path.replace("\\", "/")
    while p.startswith("./"):
        p = p[2:]
    p = p.lstrip("/")
    for rule in HIGH_RULES:
        if rule.endswith("/"):
            if p.startswith(rule):
                return HIGH
        elif p == rule:
            return HIGH
    for rule in LOW_RULES:
        if rule.endswith("/"):
            if p.startswith(rule):
                return LOW
        elif p == rule:
            return LOW
    return MEDIUM


def classify(files):
    """Return (tier, [(path, tier), ...]) with the highest tier winning."""
    rows = [(f.replace("\\", "/"), tier_for(f)) for f in files]
    tier = LOW
    for _, t in rows:
        if ORDER[t] > ORDER[tier]:
            tier = t
    if not rows:
        tier = LOW
    return tier, rows


def _git(args, cwd=None):
    proc = subprocess.run(
        ["git"] + args,
        cwd=cwd or os.getcwd(),
        stdout=subprocess.PIPE,
        stderr=subprocess.PIPE,
        text=True,
        encoding="utf-8",
        errors="replace",
    )
    if proc.returncode != 0:
        raise RuntimeError((proc.stderr or proc.stdout or "git failed").strip())
    return proc.stdout


def default_base(cwd=None):
    """Pick the branch a PR targets: the remote main that exists locally."""
    for ref in ("github/main", "origin/main", "refs/remotes/github/main", "refs/remotes/origin/main", "main"):
        try:
            _git(["rev-parse", "--verify", "--quiet", ref + "^{commit}"], cwd)
            return ref
        except RuntimeError:
            continue
    raise RuntimeError("no main branch found (tried github/main, origin/main, main); pass --base")


def git_changed_files(base=None, worktree=False, cwd=None):
    """Files changed on this branch vs base, optionally plus uncommitted ones."""
    base = base or default_base(cwd)
    files = []
    try:
        out = _git(["diff", "--name-only", base + "...HEAD"], cwd)
        files.extend(line.strip() for line in out.splitlines() if line.strip())
    except RuntimeError:
        # No common ancestor yet (e.g. an orphan branch): compare trees.
        out = _git(["diff", "--name-only", base, "HEAD"], cwd)
        files.extend(line.strip() for line in out.splitlines() if line.strip())
    if worktree:
        out = _git(["diff", "--name-only"], cwd)
        files.extend(line.strip() for line in out.splitlines() if line.strip())
        out = _git(["diff", "--name-only", "--cached"], cwd)
        files.extend(line.strip() for line in out.splitlines() if line.strip())
        out = _git(["ls-files", "--others", "--exclude-standard"], cwd)
        files.extend(line.strip() for line in out.splitlines() if line.strip())
    seen = set()
    unique = []
    for f in files:
        if f not in seen:
            seen.add(f)
            unique.append(f)
    return unique, base


def main(argv=None):
    parser = argparse.ArgumentParser(description="Classify changed files into a risk tier.")
    parser.add_argument("--files", nargs="*", help="classify these paths instead of a git diff")
    parser.add_argument("--base", help="branch to compare against (default: github/main, origin/main or main)")
    parser.add_argument("--worktree", action="store_true", help="also include uncommitted and untracked files")
    parser.add_argument("--json", action="store_true", help="print JSON")
    parser.add_argument("--gate", choices=(LOW, MEDIUM, HIGH), help="exit 1 when the tier is at least this")
    args = parser.parse_args(argv)

    base = None
    if args.files is not None:
        files = args.files
    else:
        try:
            files, base = git_changed_files(args.base, args.worktree)
        except RuntimeError as err:
            print("risk_tier: " + str(err), file=sys.stderr)
            return 1

    tier, rows = classify(files)
    if args.json:
        print(json.dumps({"tier": tier, "base": base, "files": [{"path": p, "tier": t} for p, t in rows]}, indent=2))
    else:
        print("risk: " + tier)
        for path, t in sorted(rows, key=lambda r: (-ORDER[r[1]], r[0])):
            print("  %-6s %s" % (t, path))
        if not rows:
            print("  (no changed files)")

    if args.gate and ORDER[tier] >= ORDER[args.gate]:
        print("risk_tier: the change is %s risk, which needs a person to merge" % tier, file=sys.stderr)
        return 1
    return 0


if __name__ == "__main__":
    sys.exit(main())
