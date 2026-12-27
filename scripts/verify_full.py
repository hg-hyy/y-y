#!/usr/bin/env python3
"""verify_full: every check the repository has, before a wide change or a release.

The fast checks first (format, vet, the gates, the changed packages), then the
whole test suite through test_all.py, which runs the app package's tests in
parallel shards (the app package alone is most of the wall time) beside the
golden eval, then the other packages and the mobile module, then the
wall-clock tests on their own. The CI jobs run the same commands.

    python scripts/verify_full.py            # run the checks
    python scripts/verify_full.py --list     # print the commands only
"""

import argparse
import sys
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
import test_all  # noqa: E402
import verify_fast  # noqa: E402

# FULL_CHECKS is empty on purpose: the whole suite (including the mobile
# module, which lives in its own go.mod) is run by test_all.run_suite so its
# app package is sharded across processes.
FULL_CHECKS = []


def steps(root):
    """The fast checks verify_full runs before the sharded suite."""
    return verify_fast.steps(root) + list(FULL_CHECKS)


def main(argv=None):
    ap = argparse.ArgumentParser(description="Run every check of this repository.")
    ap.add_argument("--list", action="store_true", help="print the commands without running them")
    ap.add_argument("--shards", type=int, default=None, help="app test processes (default: CPUs-3, 2..6)")
    args = ap.parse_args(argv)
    todo = steps(verify_fast.ROOT)
    if args.list:
        verify_fast.show(todo)
        for name, cmd, cwd in test_all.plan(verify_fast.ROOT, args.shards or test_all.default_shards()):
            where = f"   (in {cwd})" if cwd != str(verify_fast.ROOT) else ""
            print(f"{name}: {' '.join(cmd)}{where}")
        return 0
    code = verify_fast.run(todo, "verify_full")
    if code != 0:
        return code
    return test_all.run_suite(verify_fast.ROOT, shards=args.shards)


if __name__ == "__main__":
    sys.exit(main())
