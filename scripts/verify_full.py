#!/usr/bin/env python3
"""verify_full: every check the repository has, before a wide change or a release.

The fast checks first (format, vet, the gates, the changed packages), then the
whole test suite, then the mobile module, which lives in its own go.mod and
so is never reached by the root `go test ./...`. The app suite takes several
minutes on its own; the CI jobs run the same commands.

    python scripts/verify_full.py            # run the checks
    python scripts/verify_full.py --list     # print the commands only
"""

import argparse
import sys
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
import verify_fast  # noqa: E402

# FULL_CHECKS come after the fast ones: the whole suite, then the mobile
# module (its own go.mod, run from mobile/).
FULL_CHECKS = [
    (["go", "test", "./...", "-count=1", "-timeout", "30m"], "", "the whole suite passes"),
    (["go", "test", "./...", "-count=1", "-timeout", "10m"], "mobile", "the mobile module passes"),
    (["go", "build", "./..."], "mobile", "the mobile module builds"),
]


def steps(root):
    """The checks verify_full runs, in order: (command, folder, what it proves)."""
    return verify_fast.steps(root) + list(FULL_CHECKS)


def main(argv=None):
    ap = argparse.ArgumentParser(description="Run every check of this repository.")
    ap.add_argument("--list", action="store_true", help="print the commands without running them")
    args = ap.parse_args(argv)
    todo = steps(verify_fast.ROOT)
    if args.list:
        verify_fast.show(todo)
        return 0
    return verify_fast.run(todo, "verify_full")


if __name__ == "__main__":
    sys.exit(main())
