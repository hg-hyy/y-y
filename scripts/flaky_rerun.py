#!/usr/bin/env python3
"""Format a CI summary for a failed-then-rerun test step without hiding red.

The script always exits 0 after formatting; the caller's CI job keeps the
first step's failure status so a rerun that passes never turns a red job green.
"""

import argparse
import sys


def format_summary(first_exit, rerun_exit, label="internal/app"):
    if first_exit == 0:
        return f"PASSED: {label} passed on the first run (exit 0); rerun not expected."
    if rerun_exit == 0:
        return f"FLAKY: {label} passed on rerun; the job stays red on the first failure."
    return (
        f"STILL FAILING: {label} failed on first run (exit {first_exit}) "
        f"and on rerun (exit {rerun_exit})."
    )


def main(argv=None):
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--first-exit", type=int, required=True)
    parser.add_argument("--rerun-exit", type=int, required=True)
    parser.add_argument("--label", default="internal/app")
    args = parser.parse_args(argv)
    print(format_summary(args.first_exit, args.rerun_exit, args.label))
    return 0


if __name__ == "__main__":
    sys.exit(main())
