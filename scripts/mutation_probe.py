#!/usr/bin/env python3
"""mutation_probe: measure how many injected bugs the tests of a package catch.

Usage:
  python scripts/mutation_probe.py                    # both target packages
  python scripts/mutation_probe.py internal/dsv       # one package
  python scripts/mutation_probe.py --list             # list mutants, run nothing
  python scripts/mutation_probe.py --time-budget 600  # stop after 600 seconds
  python scripts/mutation_probe.py --json out.json    # write the results

Each mutant flips one operator or boolean constant in a non-test Go file of
the package (== to !=, && to ||, true to false, and so on; never inside a
string or a comment). The package's tests run against the mutant through
`go test -overlay`, so no source file is edited. A mutant is:

  killed    the tests failed (the bug was caught),
  survived  the tests passed (the bug slipped through),
  invalid   the mutant did not compile, so it says nothing either way,
  skipped   the time budget ran out before it ran.

The score is killed / (killed + survived), as a percentage. The script exits
0 when every package reaches the threshold (45% by default, calibrated from
the measured baselines in docs/2026-12-27-mutation-baseline.md) with no
skipped mutants and at least one mutant executed, 1 when a package is below
the threshold, skipped a mutant (the time budget ran out) or executed none,
2 on bad input. A partial run is never a pass, however high its score. It is
meant for the nightly and for manual runs, not for the blocking CI: one run
takes minutes.
"""

import argparse
import json
import os
import subprocess
import sys
import tempfile
import time

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))

# Packages probed when none is named on the command line.
DEFAULT_TARGETS = ["internal/dsv", "internal/xlsx"]

# Threshold the score must reach, in percent. The measured baselines are in
# docs/2026-12-27-mutation-baseline.md: internal/dsv 52.5%, internal/xlsx
# 49.4% when measured, so the gate sits at 45% to leave a margin against
# noise; raise it once the tests catch more. Lower it only with a note there.
DEFAULT_THRESHOLD = 45.0

# Whole run cap and per-mutant test cap, in seconds. Both packages together
# took about 21 minutes on a laptop, so the default leaves headroom.
DEFAULT_TIME_BUDGET = 1800
DEFAULT_TEST_TIMEOUT = 60

# Fewest killed+survived mutants a run must have to count as a result. Any
# skipped mutant already fails the run; this also refuses an empty run.
MIN_EXECUTED = 1

# Marker strings Go prints when a mutant does not compile.
BUILD_FAIL_MARKERS = (
    "[build failed]",
    "[setup failed]",
    "build failed",
    "syntax error:",
    "undefined:",
    "cannot use ",
    "declared and not used",
    "imported and not used",
    "missing return",
    "cannot assign",
    "cannot convert",
    "mismatched types",
    "unknown field",
    "not enough arguments",
    "too many arguments",
)

# Two-character operators flipped by the probe, then single-character ones.
TWO_CHAR_OPS = {
    "==": "!=",
    "!=": "==",
    "<=": "<",
    ">=": ">",
    "&&": "||",
    "||": "&&",
}
ONE_CHAR_OPS = {
    "<": "<=",
    ">": ">=",
}
WORD_OPS = {
    "true": "false",
    "false": "true",
}


def _is_ident_char(ch):
    return ch.isalnum() or ch == "_"


def line_mutants(line):
    """Yield (column, length, replacement, label) for each mutable token in
    one Go source line, skipping strings, runes and comments."""
    i = 0
    n = len(line)
    quote = None
    while i < n:
        ch = line[i]
        if quote is not None:
            if quote != "`" and ch == "\\":
                i += 2
                continue
            if ch == quote:
                quote = None
            i += 1
            continue
        if ch in ('"', "'", "`"):
            quote = ch
            i += 1
            continue
        if ch == "/" and i + 1 < n and line[i + 1] == "/":
            return
        pair = line[i:i + 2]
        if pair in TWO_CHAR_OPS:
            yield i, 2, TWO_CHAR_OPS[pair], "%s -> %s" % (pair, TWO_CHAR_OPS[pair])
            i += 2
            continue
        if ch in ONE_CHAR_OPS:
            nxt = line[i + 1] if i + 1 < n else ""
            prev = line[i - 1] if i > 0 else ""
            # <- is a channel op and >> / << are shifts: leave them alone.
            if ch == "<" and nxt in ("-", "<"):
                i += 1
                continue
            if ch == ">" and nxt == ">":
                i += 1
                continue
            if prev in ("<", ">"):
                i += 1
                continue
            yield i, 1, ONE_CHAR_OPS[ch], "%s -> %s" % (ch, ONE_CHAR_OPS[ch])
            i += 1
            continue
        if ch.isalpha() or ch == "_":
            j = i
            while j < n and _is_ident_char(line[j]):
                j += 1
            word = line[i:j]
            prev = line[i - 1] if i > 0 else ""
            nxt = line[j] if j < n else ""
            if word in WORD_OPS and not _is_ident_char(prev) and not _is_ident_char(nxt):
                yield i, len(word), WORD_OPS[word], "%s -> %s" % (word, WORD_OPS[word])
            i = j
            continue
        i += 1


def package_files(root, pkg):
    """The non-test Go files of a package, sorted, relative to root."""
    folder = os.path.join(root, pkg)
    out = []
    if not os.path.isdir(folder):
        return out
    for name in sorted(os.listdir(folder)):
        if name.endswith(".go") and not name.endswith("_test.go"):
            out.append(os.path.join(pkg, name).replace("\\", "/"))
    return out


def generate_mutants(root, pkg):
    """Return the mutants of a package as dicts: file, line (1-based), start,
    length, before, after, op."""
    mutants = []
    for rel in package_files(root, pkg):
        path = os.path.join(root, rel)
        with open(path, "r", encoding="utf-8") as f:
            lines = f.read().split("\n")
        for idx, line in enumerate(lines):
            stripped = line.strip()
            if not stripped or stripped.startswith("//"):
                continue
            for col, length, repl, label in line_mutants(line):
                mutants.append({
                    "file": rel,
                    "line": idx + 1,
                    "index": idx,
                    "start": col,
                    "length": length,
                    "before": line[col:col + length],
                    "after": repl,
                    "op": label,
                })
    return mutants


def apply_mutant(source, mutant):
    """Return source with one mutant applied to its line."""
    lines = source.split("\n")
    idx = mutant["index"]
    line = lines[idx]
    col = mutant["start"]
    lines[idx] = line[:col] + mutant["after"] + line[col + mutant["length"]:]
    return "\n".join(lines)


def classify(returncode, output):
    """Say what one test run of a mutant means: killed, survived or invalid."""
    if returncode == 0:
        return "survived"
    if any(marker in output for marker in BUILD_FAIL_MARKERS):
        return "invalid"
    return "killed"


def summarize(results):
    """Count the outcomes of a list of result dicts and return (counts, pct)."""
    counts = {"killed": 0, "survived": 0, "invalid": 0, "skipped": 0}
    for r in results:
        counts[r["status"]] = counts.get(r["status"], 0) + 1
    ran = counts["killed"] + counts["survived"]
    pct = 100.0 * counts["killed"] / ran if ran else 0.0
    return counts, pct


def verdict(pct, threshold, counts=None):
    """The exit code for a score against the threshold.

    With counts, a run that skipped any mutant or executed fewer than
    MIN_EXECUTED mutants fails even when the score of the ones that did run
    clears the threshold: a partial run is not a result.
    """
    if counts is not None:
        if counts.get("skipped", 0) > 0:
            return 1
        if counts.get("killed", 0) + counts.get("survived", 0) < MIN_EXECUTED:
            return 1
    return 0 if pct >= threshold else 1


def probe_package(pkg, root=ROOT, threshold=DEFAULT_THRESHOLD,
                  time_budget=DEFAULT_TIME_BUDGET,
                  test_timeout=DEFAULT_TEST_TIMEOUT,
                  runner=None, list_only=False, log=print):
    """Probe one package and return its result dict.

    runner(command, timeout) returns (returncode, output); the default runs
    the command with subprocess, so tests can inject a fake one.
    """
    mutants = generate_mutants(root, pkg)
    if list_only:
        for m in mutants:
            log("%s:%d %s -> %s (%s)" % (m["file"], m["line"], m["before"], m["after"], m["op"]))
        return {"package": pkg, "mutants": mutants, "results": [], "counts": {}, "score": 0.0}
    if not mutants:
        log("mutation_probe: no Go files to mutate in %s" % pkg)
        return {"package": pkg, "mutants": [], "results": [],
                "counts": {"killed": 0, "survived": 0, "invalid": 0, "skipped": 0},
                "score": 0.0}

    def default_runner(cmd, timeout):
        try:
            r = subprocess.run(cmd, cwd=root, capture_output=True, text=True,
                               timeout=timeout)
            return r.returncode, (r.stdout or "") + (r.stderr or "")
        except subprocess.TimeoutExpired as e:
            out = ""
            if e.stdout:
                out += e.stdout if isinstance(e.stdout, str) else e.stdout.decode("utf-8", "replace")
            return 124, out + "\ntest timed out after %ds" % timeout

    run = runner or default_runner
    began = time.monotonic()
    results = []
    with tempfile.TemporaryDirectory(prefix="mutation-probe-") as tmp:
        mutant_path = os.path.join(tmp, "mutant.go")
        overlay_path = os.path.join(tmp, "overlay.json")
        originals = {}
        for m in mutants:
            if time.monotonic() - began > time_budget:
                results.append({**m, "status": "skipped", "output": "time budget reached"})
                continue
            src_path = os.path.join(root, m["file"])
            if m["file"] not in originals:
                with open(src_path, "r", encoding="utf-8") as f:
                    originals[m["file"]] = f.read()
            mutated = apply_mutant(originals[m["file"]], m)
            with open(mutant_path, "w", encoding="utf-8", newline="\n") as f:
                f.write(mutated)
            with open(overlay_path, "w", encoding="utf-8") as f:
                json.dump({"Replace": {
                    os.path.abspath(src_path).replace("\\", "/"): mutant_path.replace("\\", "/"),
                }}, f)
            cmd = ["go", "test", "-overlay", overlay_path, "./" + pkg,
                   "-count=1", "-timeout", "%ds" % test_timeout]
            rc, out = run(cmd, test_timeout + 30)
            results.append({**m, "status": classify(rc, out), "output": out})
    counts, pct = summarize(results)
    return {"package": pkg, "mutants": mutants, "results": results,
            "counts": counts, "score": pct}


def report(result, threshold, log=print):
    """Print one package's line and return its exit code."""
    counts = result["counts"]
    total = sum(counts.values())
    skipped = counts.get("skipped", 0)
    ran = counts.get("killed", 0) + counts.get("survived", 0)
    code = verdict(result["score"], threshold, counts)
    status = "PASS" if code == 0 else "FAIL"
    if skipped > 0:
        status += " (incomplete: %d skipped)" % skipped
    elif ran < MIN_EXECUTED:
        status += " (no mutants executed)"
    line = ("%s: %d mutants, %d killed, %d survived, %d invalid, %d skipped, "
            "score %.1f%% (threshold %.1f%%) %s") % (
        result["package"], total, counts.get("killed", 0), counts.get("survived", 0),
        counts.get("invalid", 0), skipped, result["score"], threshold, status)
    log(line)
    return code


def main(argv=None, log=print):
    ap = argparse.ArgumentParser(description="Mutation probe for the table packages.")
    ap.add_argument("packages", nargs="*", default=None,
                    help="packages to probe (default: %s)" % " ".join(DEFAULT_TARGETS))
    ap.add_argument("--threshold", type=float, default=DEFAULT_THRESHOLD,
                    help="minimum score in percent (default %.0f)" % DEFAULT_THRESHOLD)
    ap.add_argument("--time-budget", type=int, default=DEFAULT_TIME_BUDGET,
                    help="whole run cap in seconds (default %d)" % DEFAULT_TIME_BUDGET)
    ap.add_argument("--test-timeout", type=int, default=DEFAULT_TEST_TIMEOUT,
                    help="per-mutant test timeout in seconds (default %d)" % DEFAULT_TEST_TIMEOUT)
    ap.add_argument("--root", default=ROOT, help="repository root (default: this checkout)")
    ap.add_argument("--list", action="store_true", help="list mutants without running them")
    ap.add_argument("--json", default="", help="write the full results to this JSON file")
    args = ap.parse_args(argv)
    packages = args.packages or list(DEFAULT_TARGETS)
    if args.threshold <= 0 or args.threshold > 100:
        log("mutation_probe: threshold must be in (0, 100]")
        return 2
    if args.time_budget <= 0 or args.test_timeout <= 0:
        log("mutation_probe: time budget and test timeout must be positive")
        return 2

    began = time.monotonic()
    results = []
    code = 0
    for pkg in packages:
        pkg = pkg.replace("\\", "/").strip("/")
        if not os.path.isdir(os.path.join(args.root, pkg)):
            log("mutation_probe: not a package folder: %s" % pkg)
            return 2
        remaining = max(1, args.time_budget - int(time.monotonic() - began))
        result = probe_package(pkg, root=args.root, threshold=args.threshold,
                               time_budget=remaining, test_timeout=args.test_timeout,
                               list_only=args.list, log=log)
        results.append(result)
        if not args.list:
            code = max(code, report(result, args.threshold, log=log))
    if args.json:
        with open(args.json, "w", encoding="utf-8") as f:
            json.dump({"threshold": args.threshold, "results": results}, f, indent=2)
    if not args.list:
        log("mutation_probe: %s (%.1fs)" % (
            "ok" if code == 0 else "failed (below threshold or incomplete)", time.monotonic() - began))
    return code


if __name__ == "__main__":
    sys.exit(main())
