#!/usr/bin/env python3
"""Ratchet package coverage from a Go coverprofile against a stored baseline.

Usage:
  python scripts/coverage_ratchet.py coverage.txt
  python scripts/coverage_ratchet.py coverage.txt --update   # rewrite baseline

The profile is the one `go test ./... -coverprofile=coverage.txt -covermode=set`
writes. For every package listed in scripts/coverage_baseline.json the script
computes statement coverage (covered / total blocks) and fails (exit 1) when a
package drops more than TOLERANCE percentage points below its baseline, or when
a baseline package is missing from the profile altogether (a missing package
means the profile is incomplete, not that the package is covered). Only the
packages named in MISSING_ALLOWED, each with a reason, may be absent. Packages
not in the baseline are ignored, so adding a package never fails the gate until
its baseline is recorded. internal/app is listed separately with its measured
value.

Exit codes: 0 ok, 1 a package dropped or is missing, 2 bad input.
"""

import json
import os
import sys

TOLERANCE = 1.0
HERE = os.path.dirname(os.path.abspath(__file__))
BASELINE = os.path.join(HERE, "coverage_baseline.json")

# Baseline packages that may be absent from the profile. Every entry needs a
# reason; anything else missing fails the gate instead of being skipped.
MISSING_ALLOWED = {
    # Black-box tests build and run yy.exe as a subprocess; its os.Exit child
    # blocks are not recorded in the parent's coverprofile (floor stays 0.0).
    "yy/cmd/yy",
}


def parse_profile(path):
    """Return {package: (covered, total)} from a Go coverprofile."""
    stats = {}
    with open(path, "r", encoding="utf-8") as f:
        for line in f:
            line = line.strip()
            if not line or line.startswith("mode:"):
                continue
            try:
                location, stmts, count = line.rsplit(" ", 2)
                file_part = location.split(":", 1)[0]
                stmts = int(stmts)
                count = int(count)
            except ValueError:
                raise SystemExit("coverage_ratchet: bad profile line: " + line)
            pkg = os.path.dirname(file_part).replace("\\", "/")
            covered, total = stats.get(pkg, (0, 0))
            total += stmts
            if count > 0:
                covered += stmts
            stats[pkg] = (covered, total)
    return stats


def percent(covered, total):
    if total == 0:
        return 0.0
    return 100.0 * covered / total


def load_baseline(path=None):
    if path is None:
        path = BASELINE
    if not os.path.isfile(path):
        return {}
    with open(path, "r", encoding="utf-8") as f:
        return json.load(f)


def check(stats, baseline, tolerance=TOLERANCE, allowed=None):
    """Return (failures, rows) comparing stats against baseline.

    A baseline package missing from stats is a failure unless it is named in
    allowed; its row has got=None and status "absent" (allowed) or "MISSING".
    A failure is (pkg, got, floor) with got=None for a missing package.
    """
    if allowed is None:
        allowed = MISSING_ALLOWED
    failures = []
    rows = []
    for pkg, floor in sorted(baseline.items()):
        if pkg not in stats:
            if pkg in allowed:
                rows.append((pkg, None, floor, "absent"))
            else:
                rows.append((pkg, None, floor, "MISSING"))
                failures.append((pkg, None, floor))
            continue
        got = percent(*stats[pkg])
        status = "ok"
        if got + tolerance < floor:
            status = "DROP"
            failures.append((pkg, got, floor))
        rows.append((pkg, got, floor, status))
    return failures, rows


def main(argv=None):
    argv = list(sys.argv[1:] if argv is None else argv)
    update = "--update" in argv
    argv = [a for a in argv if a != "--update"]
    if len(argv) != 1:
        print("usage: coverage_ratchet.py coverage.txt [--update]", file=sys.stderr)
        return 2
    if not os.path.isfile(argv[0]):
        print("coverage_ratchet: profile not found: " + argv[0], file=sys.stderr)
        return 2
    stats = parse_profile(argv[0])
    if not stats:
        print("coverage_ratchet: profile has no statements", file=sys.stderr)
        return 2
    baseline = load_baseline()
    if update:
        new = {}
        for pkg in sorted(set(baseline) | set(stats)):
            if pkg in stats:
                new[pkg] = round(percent(*stats[pkg]), 1)
            elif pkg in MISSING_ALLOWED and pkg in baseline:
                # Keep the recorded floor for a package that is never in the
                # profile (see MISSING_ALLOWED) instead of dropping it.
                new[pkg] = baseline[pkg]
        with open(BASELINE, "w", encoding="utf-8", newline="\n") as f:
            json.dump(new, f, indent=2, sort_keys=True)
            f.write("\n")
        print("coverage_ratchet: wrote %d packages to %s" % (len(new), BASELINE))
        return 0
    failures, rows = check(stats, baseline)
    for pkg, got, floor, status in rows:
        if got is None:
            print("  %-6s %s (baseline %.1f%%)" % (status.lower(), pkg, floor))
        else:
            print("  %-6s %-42s %6.1f%% (baseline %.1f%%)" % (status, pkg, got, floor))
    if failures:
        dropped = [f for f in failures if f[1] is not None]
        missing = [f[0] for f in failures if f[1] is None]
        if dropped:
            print("coverage dropped by more than %.1f points:" % TOLERANCE, file=sys.stderr)
            for pkg, got, floor in dropped:
                print("  %s: %.1f%% < %.1f%%" % (pkg, got, floor), file=sys.stderr)
        if missing:
            print("baseline packages missing from the profile:", file=sys.stderr)
            for pkg in missing:
                print("  %s" % pkg, file=sys.stderr)
            print("if the package is not built on this platform, add it to MISSING_ALLOWED with a reason", file=sys.stderr)
        return 1
    print("coverage ratchet ok (%d packages)" % sum(1 for r in rows if r[1] is not None))
    return 0


if __name__ == "__main__":
    sys.exit(main())
