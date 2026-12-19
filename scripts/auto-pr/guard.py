#!/usr/bin/env python3
"""Pre-tool / pre-bash guard for the auto-pr workflow.

Wire it as the user's `pre_tool` hook (yy 0.1.5+) so every tool call passes
through it, or as `pre_bash` on older yy versions. It reads:

  YY_TOOL, YY_TOOL_ARGS   the tool name and its JSON arguments (pre_tool hook)
  YY_BASH_COMMAND         the command (pre_bash hook)

It refuses (non-zero exit, reason on stderr, which the model sees):
  * reading the GitHub token file directly (only gh.py should touch it);
  * pushing straight to main/master (open a PR instead);
  * merging a PR whose branch changes high-risk paths (see risk_tier.py).

Everything else exits 0. It never prints or logs the token.
"""

import json
import os
import re
import sys

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import risk_tier  # noqa: E402


def refuse(reason):
    print("auto-pr guard: " + reason, file=sys.stderr)
    return 1


def command_of():
    tool = os.environ.get("YY_TOOL", "").strip()
    if tool:
        if tool != "bash":
            return ""
        raw = os.environ.get("YY_TOOL_ARGS", "")
        try:
            args = json.loads(raw) if raw.strip() else {}
        except Exception:
            return ""
        return args.get("command", "") if isinstance(args, dict) else ""
    return os.environ.get("YY_BASH_COMMAND", "")


TOKEN_READ = re.compile(r"github-token|\.yy[/\\]github-token|\bYY_GITHUB_TOKEN\b", re.IGNORECASE)
PUSH = re.compile(r"\bgit\s+push\b")
PUSH_MAIN = re.compile(r"(^|[\s\"'])(?::|HEAD:)?(main|master)([\s\"']|$)")
MERGE = re.compile(r"\bgh\s+pr\s+merge\b|/pulls/\d+/merge\b|\bgh\s+api\b[^\n]*\bpulls/\d+/merge\b")


def check(command):
    if TOKEN_READ.search(command):
        return "refusing to touch the GitHub token file directly; use scripts/auto-pr/gh.py (it reads the token itself)"
    if PUSH.search(command) and PUSH_MAIN.search(command):
        return "refusing to push directly to main/master; push a branch and open a PR with scripts/auto-pr/gh.py"
    if MERGE.search(command):
        try:
            files, base = risk_tier.git_changed_files()
        except RuntimeError as err:
            return "cannot check the risk tier of this branch (%s); a person must merge this PR" % err
        tier, rows = risk_tier.classify(files)
        if tier == risk_tier.HIGH:
            high = ", ".join(p for p, t in rows if t == risk_tier.HIGH)
            return (
                "refusing to merge: this branch (vs %s) touches high-risk paths (%s). "
                "A PR that changes CI, hooks, approval, the sandbox, gates, dependencies or the "
                "auto-pr workflow must be merged by a person." % (base, high)
            )
    return ""


def main():
    command = command_of()
    if not command.strip():
        return 0
    reason = check(command)
    if reason:
        return refuse(reason)
    return 0


if __name__ == "__main__":
    sys.exit(main())
