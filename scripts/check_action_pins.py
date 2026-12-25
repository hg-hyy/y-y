#!/usr/bin/env python3
"""Check that every GitHub Actions `uses:` entry is pinned to a 40-hex commit SHA.

Local actions (`./...`) are allowed without a SHA. Unpinned or tag-pinned
entries (for example `@v4`) fail with a `file:line` diagnostic.

Usage:
  python scripts/check_action_pins.py
  python scripts/check_action_pins.py --dir path/to/workflows
"""

import argparse
import os
import re
import sys

USES_RE = re.compile(r"^\s*(?:-\s+)?uses:\s*([^\s#]+)")
HEX40_RE = re.compile(r"^[0-9a-fA-F]{40}$")

HERE = os.path.dirname(os.path.abspath(__file__))
DEFAULT_DIR = os.path.normpath(os.path.join(HERE, "..", ".github", "workflows"))


def scan_text(text, label):
    """Return (pinned_count, [diagnostics]) for YAML workflow text."""
    pinned = 0
    errors = []
    for lineno, line in enumerate(text.splitlines(), 1):
        stripped = line.lstrip()
        if not stripped or stripped.startswith("#"):
            continue
        m = USES_RE.match(line)
        if not m:
            continue
        target = m.group(1).strip("'\"")
        if target.startswith("./"):
            pinned += 1
            continue
        _, sep, ref = target.partition("@")
        if sep and HEX40_RE.match(ref):
            pinned += 1
            continue
        errors.append(f"{label}:{lineno}: action must be pinned to a 40-character SHA: {target}")
    return pinned, errors


def check_dir(wf_dir):
    """Scan *.yml and *.yaml files in wf_dir; return (total_pinned, [errors])."""
    total = 0
    errors = []
    names = sorted(n for n in os.listdir(wf_dir) if n.endswith((".yml", ".yaml")))
    for name in names:
        path = os.path.join(wf_dir, name)
        with open(path, "r", encoding="utf-8") as f:
            pinned, errs = scan_text(f.read(), name)
        total += pinned
        errors.extend(errs)
    return total, errors


def main(argv=None):
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--dir", default=DEFAULT_DIR, help="workflow directory to scan")
    args = parser.parse_args(argv)
    try:
        total, errors = check_dir(args.dir)
    except OSError as exc:
        print(f"check_action_pins: {exc}", file=sys.stderr)
        return 2
    if errors:
        for err in errors:
            print(err, file=sys.stderr)
        return 1
    print(f"pinned {total}")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
