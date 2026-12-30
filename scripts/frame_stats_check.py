#!/usr/bin/env python3
"""frame_stats_check: check a run's mygo frame statistics against a budget.

Usage:
  MYGO_FRAME_STATS=1 ./yy.exe 2> frame.log    # play the scenario, then quit
  python -B scripts/frame_stats_check.py frame.log
  python -B scripts/frame_stats_check.py frame.log --budget-ms 8.333 --skip-first 1 --min-frames 50

With MYGO_FRAME_STATS set, mygo logs every frame slower than its threshold:

  mygo: frame 412 took 12.3 ms: animation 0.0, layout 4.2 (18 measured, 0
  arranged, 9 shaped), paint 5.1 (21 painted, 3 reused, 0 moved), present 2.9
  (paced, ...), other 0.1; 3 bindings ran since the frame before; meanwhile
  the process made 120 allocations, 48.2 KB, 2 text layouts; no GC

This script is the acceptance gate for the 120Hz work (docs/
2026-12-29-120hz-optimization-plan.md): it parses those lines and fails when
any frame after the warm-up exceeds the budget (default 8.333 ms, one refresh
at 120Hz), or when fewer frames than --min-frames were logged (an empty log
must not pass silently). It is read-only: it reads a log and prints a report;
it never starts yy or touches the user's data.

The frame number in the line is mygo's own count since the window started.
--skip-first drops the first N logged frames from the check, because the very
first frame lays out the whole window and startup is allowed up to 16.7 ms.
"""

import argparse
import os
import re
import sys

FRAME_RE = re.compile(r"mygo: frame (\d+) took ([0-9]+(?:\.[0-9]+)?) ms: (.*)$")
PART_RE = {
    "animation": re.compile(r"animation ([0-9.]+),"),
    "layout": re.compile(r"layout ([0-9.]+) \("),
    "paint": re.compile(r"paint ([0-9.]+) \("),
    "present": re.compile(r"present ([0-9.]+) \("),
    "other": re.compile(r"other ([0-9.]+);"),
}
DEFAULT_BUDGET_MS = 8.333  # one refresh at 120Hz


def parse_frames(text):
    """Return the frame records found in text, in log order.

    Each record is a dict: frame (int), ms (float), path (str), parts (dict
    of animation/layout/paint/present/other floats when present).
    """
    frames = []
    for line in text.splitlines():
        m = FRAME_RE.search(line)
        if not m:
            continue
        rest = m.group(3)
        path = "paced"
        if ", uncapped" in rest:
            path = "uncapped"
        parts = {}
        for name, rx in PART_RE.items():
            pm = rx.search(rest)
            if pm:
                parts[name] = float(pm.group(1))
        frames.append({
            "frame": int(m.group(1)),
            "ms": float(m.group(2)),
            "path": path,
            "parts": parts,
        })
    return frames


def percentile(values, pct):
    """Nearest-rank percentile of a non-empty list."""
    if not values:
        return 0.0
    ordered = sorted(values)
    idx = max(0, min(len(ordered) - 1, (len(ordered) * pct + 99) // 100 - 1))
    return ordered[idx]


def evaluate(frames, budget_ms=DEFAULT_BUDGET_MS, skip_first=1, min_frames=1):
    """Check frames against budget.

    Returns (code, report): code 0 pass, 1 over budget, 2 not enough frames.
    """
    if len(frames) < min_frames:
        return 2, (
            f"frame_stats_check: only {len(frames)} frame lines found, want at least {min_frames}; "
            "run yy with MYGO_FRAME_STATS=1 while a scenario plays\n"
        )
    checked = frames[skip_first:]
    if not checked:
        return 2, (
            f"frame_stats_check: {len(frames)} frame lines found but --skip-first {skip_first} "
            "leaves none to check\n"
        )
    over = [f for f in checked if f["ms"] > budget_ms]
    times = [f["ms"] for f in checked]
    lines = []
    lines.append(
        f"frame_stats_check: {len(checked)} frames checked "
        f"({len(frames) - len(checked)} startup frames skipped), budget {budget_ms:.3f} ms"
    )
    lines.append(
        f"  p50 {percentile(times, 50):.2f} ms, p95 {percentile(times, 95):.2f} ms, "
        f"max {max(times):.2f} ms, over budget {len(over)}"
    )
    totals = {}
    for f in over:
        for name, value in f["parts"].items():
            totals[name] = totals.get(name, 0.0) + value
    if over:
        lines.append("  over budget (worst first):")
        for f in sorted(over, key=lambda x: x["ms"], reverse=True)[:10]:
            parts = ", ".join(f"{k} {v:.1f}" for k, v in f["parts"].items())
            lines.append(f"    frame {f['frame']}: {f['ms']:.2f} ms ({f['path']})" + (f" [{parts}]" if parts else ""))
        if totals:
            parts = ", ".join(f"{k} {v:.1f}" for k, v in sorted(totals.items()))
            lines.append(f"  time over budget by phase: {parts} ms")
        lines.append("frame_stats_check: FAIL")
        return 1, "\n".join(lines) + "\n"
    lines.append("frame_stats_check: ok")
    return 0, "\n".join(lines) + "\n"


def main(argv=None):
    ap = argparse.ArgumentParser(
        description="Check mygo MYGO_FRAME_STATS frame lines against a 120Hz frame budget.")
    ap.add_argument("log", nargs="?", default="-", help="log file with frame lines, or - for stdin")
    ap.add_argument("--budget-ms", type=float, default=DEFAULT_BUDGET_MS,
                    help=f"frames slower than this fail (default {DEFAULT_BUDGET_MS})")
    ap.add_argument("--skip-first", type=int, default=1,
                    help="skip the first N logged frames (startup, default 1)")
    ap.add_argument("--min-frames", type=int, default=1,
                    help="fail when fewer frame lines than this were found (default 1)")
    args = ap.parse_args(argv)
    if args.log == "-":
        text = sys.stdin.read()
    else:
        if not os.path.isfile(args.log):
            sys.stderr.write(f"frame_stats_check: no such log file: {args.log}\n")
            return 2
        with open(args.log, encoding="utf-8", errors="replace") as f:
            text = f.read()
    frames = parse_frames(text)
    code, report = evaluate(frames, args.budget_ms, args.skip_first, args.min_frames)
    sys.stdout.write(report)
    return code


if __name__ == "__main__":
    sys.exit(main())
