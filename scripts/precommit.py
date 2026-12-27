#!/usr/bin/env python3
"""precommit: a light pre-commit check that never edits or commits anything.

The hook runs `gofmt -l cmd internal` and `go test ./internal/archtest -count=1`
and stops the commit with a hint to run `python -B scripts/verify_fast.py` when
either fails. It does not modify files, stage anything or create a commit
(AGENTS.md forbids automatic commits); `git commit --no-verify` or
`YY_SKIP_PRECOMMIT=1` skips it.

    python -B scripts/precommit.py             # run the checks once
    python -B scripts/precommit.py --install   # write .git/hooks/pre-commit
    python -B scripts/precommit.py --uninstall # remove our hook
    python -B scripts/precommit.py --skip-archtest  # gofmt only

Installation refuses to overwrite a hook that was not written by this script
unless --force is given; uninstall removes only a hook carrying our marker.
"""

import argparse
import os
import stat
import subprocess
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
MARKER = "yy-precommit"
HOOK_REL = Path(".git") / "hooks" / "pre-commit"


def hook_text():
    """The hook body: a POSIX sh shim that calls this script in --hook mode."""
    return (
        "#!/bin/sh\n"
        "# " + MARKER + ": installed by scripts/precommit.py; remove with --uninstall\n"
        "exec python -B scripts/precommit.py --hook \"$@\"\n"
    )


def gofmt_files(root):
    """Run gofmt -l over the Go sources and return the files it lists.

    A missing gofmt is reported as a check failure rather than ignored, so a
    machine without the Go toolchain does not silently skip the check.
    """
    try:
        r = subprocess.run(
            ["gofmt", "-l", "cmd", "internal"],
            cwd=Path(root), capture_output=True, text=True,
        )
    except OSError as exc:
        return None, "gofmt not runnable: %s" % exc
    if r.returncode != 0:
        return None, (r.stderr or r.stdout).strip() or "gofmt exited %d" % r.returncode
    files = [line.strip() for line in r.stdout.splitlines() if line.strip()]
    return files, ""


def run_archtest(root):
    """Run the archtest package; return (ok, tail of its output)."""
    try:
        r = subprocess.run(
            ["go", "test", "./internal/archtest", "-count=1"],
            cwd=Path(root), capture_output=True, text=True,
        )
    except OSError as exc:
        return False, "go test not runnable: %s" % exc
    out = (r.stdout + r.stderr).strip()
    return r.returncode == 0, "\n".join(out.splitlines()[-20:])


def run_checks(root, skip_archtest=False, gofmt_fn=gofmt_files, archtest_fn=run_archtest):
    """Run the pre-commit checks and return a list of failure messages.

    An empty list means the commit may proceed. The functions are injectable
    so the tests do not need a Go toolchain.
    """
    problems = []
    files, err = gofmt_fn(root)
    if err:
        problems.append("gofmt failed: " + err)
    elif files:
        problems.append("gofmt needed for:\n  " + "\n  ".join(files))
    if not skip_archtest:
        ok, out = archtest_fn(root)
        if not ok:
            problems.append("archtest failed:\n" + out)
    return problems


def install(root, force=False):
    """Install the hook under root; return (status, message)."""
    path = Path(root) / HOOK_REL
    if path.exists():
        existing = path.read_text(encoding="utf-8", errors="replace")
        if MARKER not in existing and not force:
            return False, "%s exists and was not installed by this script; use --force to replace it" % path
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_text(hook_text(), encoding="utf-8", newline="\n")
    try:
        path.chmod(path.stat().st_mode | stat.S_IXUSR | stat.S_IXGRP | stat.S_IXOTH)
    except OSError:
        pass
    return True, "installed %s" % path


def uninstall(root):
    """Remove our hook under root; leave any other hook alone."""
    path = Path(root) / HOOK_REL
    if not path.exists():
        return True, "no pre-commit hook to remove"
    existing = path.read_text(encoding="utf-8", errors="replace")
    if MARKER not in existing:
        return False, "%s was not installed by this script; left untouched" % path
    path.unlink()
    return True, "removed %s" % path


def main(argv=None):
    ap = argparse.ArgumentParser(description="yy pre-commit checks (check only, never commits)")
    ap.add_argument("--install", action="store_true", help="install .git/hooks/pre-commit")
    ap.add_argument("--uninstall", action="store_true", help="remove the installed hook")
    ap.add_argument("--force", action="store_true", help="with --install, replace an existing hook")
    ap.add_argument("--hook", action="store_true", help="run as a git hook (same checks, hook wording)")
    ap.add_argument("--skip-archtest", action="store_true", help="run gofmt only")
    args = ap.parse_args(argv)

    if args.install:
        ok, msg = install(ROOT, force=args.force)
        print(msg)
        return 0 if ok else 1
    if args.uninstall:
        ok, msg = uninstall(ROOT)
        print(msg)
        return 0 if ok else 1

    if args.hook and os.environ.get("YY_SKIP_PRECOMMIT"):
        print("precommit: skipped by YY_SKIP_PRECOMMIT")
        return 0

    problems = run_checks(ROOT, skip_archtest=args.skip_archtest)
    if not problems:
        return 0
    for p in problems:
        print(p, file=sys.stderr)
    print("precommit: commit blocked; run `python -B scripts/verify_fast.py` for the full fast gate, "
          "or skip this check with `git commit --no-verify` (or YY_SKIP_PRECOMMIT=1).", file=sys.stderr)
    return 1


if __name__ == "__main__":
    sys.exit(main())
