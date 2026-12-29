#!/usr/bin/env python3
"""verify_fast: the checks a change must pass before it is called done.

Format, vet, the architecture and documentation gates, the eval cases
(golden and generated replay fixtures), the golden behavior eval against its
baseline, the Python gate scripts' own tests and the tests of the packages
the working tree changed. When
internal/app changed it runs that package's gate tests rather than its whole
suite (which takes minutes); verify_full.py runs the whole suite and the
mobile module before a wide change or a release.

    python scripts/verify_fast.py            # run the checks
    python scripts/verify_fast.py --list     # print the commands only
"""

import argparse
import subprocess
import sys
import time
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent

# SELF_TESTS are the Python gate scripts' own unit tests: the fast and full
# gates, the full-suite sharding (test_all.py is the runner; test_test_all.py
# holds its tests, so a test_* glob must skip test_all.py), the coverage
# ratchet, flake rerun, mutation probe, pre-commit hook, slow-node audit,
# release smoke and the PR-evidence gate. Each is a stdlib unittest file that
# exits 0 only when all its cases pass. A new scripts test that is not listed
# here is caught by scripts/test_verify.py.
SELF_TESTS = [
    ("scripts/test_verify.py", "the fast and full gate plans pass their tests"),
    ("scripts/test_test_all.py", "test_all's sharding and failure parsing pass their tests"),
    ("scripts/test_coverage_ratchet.py", "the coverage ratchet passes its tests"),
    ("scripts/test_flaky_rerun.py", "flake rerun passes its tests"),
    ("scripts/test_mutation_probe.py", "the mutation probe passes its tests"),
    ("scripts/test_precommit.py", "the pre-commit hook passes its tests"),
    ("scripts/test_audit_slow_nodes.py", "the slow-node audit passes its tests"),
    ("scripts/test_frame_stats_check.py", "the 120Hz frame stats check passes its tests"),
    ("scripts/test_release_smoke.py", "the release smoke check passes its tests"),
    ("scripts/auto-pr/test_check_pr.py", "the PR evidence gate passes its tests"),
    ("scripts/auto-pr/test_scripts.py", "the auto-pr helpers pass their tests"),
]

# GATE_CHECKS run on every change, whatever it touched: the command, the
# folder it runs in ("" is the repository root) and what it proves.
GATE_CHECKS = [
    (["gofmt", "-l", "cmd", "internal"], "", "no Go file needs gofmt"),
    (["go", "vet", "./..."], "", "vet is clean"),
    (["go", "test", "./internal/archtest", "-count=1"], "", "architecture, docs and budget gates pass"),
    (["go", "test", "./internal/eval", "-count=1"], "", "the eval golden and generated replay cases pass"),
    (["go", "test", "./internal/app", "-run", "^TestGoldenEval$", "-count=1"], "",
     "the golden behavior eval passes against its baseline"),
] + [([sys.executable, "-B", script], "", what) for script, what in SELF_TESTS]

APP_PKG = "./internal/app"

# APP_SMOKE runs instead of the whole app suite when internal/app changed: the
# gate tests CI requires finish in seconds, while the full suite takes
# minutes and belongs to verify_full.
APP_SMOKE = [
    "go", "test", APP_PKG,
    "-run", "^(TestDefaultSurfaceBudget|TestToolSurfaceMatrix|TestSecurityCommitments)$",
    "-count=1",
]


def parse_status(text):
    """The paths git status --porcelain reports, one per line."""
    paths = []
    for line in text.splitlines():
        if len(line) < 4:
            continue
        path = line[3:].strip().strip('"')
        if " -> " in path:  # a rename: the new name is the one that counts
            path = path.split(" -> ", 1)[1].strip().strip('"')
        if path:
            paths.append(path)
    return paths


def packages_of(paths):
    """Go import paths of the packages those changed files belong to; the
    paths are relative to the repository root, as git status reports them."""
    pkgs = []
    for path in paths:
        p = path.replace("\\", "/")
        if not p.endswith(".go"):
            continue
        if "/testdata/" in "/" + p:
            continue  # fixtures, not packages
        rel = Path(p).parent.as_posix()
        if rel.startswith("./"):
            rel = rel[2:]
        if not (rel == "internal" or rel.startswith("internal/") or rel == "cmd" or rel.startswith("cmd/")):
            continue
        pkg = "./" + rel
        if pkg not in pkgs:
            pkgs.append(pkg)
    return sorted(pkgs)


def changed_packages(root):
    """Go import paths of the packages the working tree changed, untracked files included."""
    try:
        r = subprocess.run(
            ["git", "-C", str(root), "status", "--porcelain", "--untracked-files=all"],
            capture_output=True, text=True, check=True,
        )
    except (OSError, subprocess.CalledProcessError):
        return []
    return packages_of(parse_status(r.stdout))


def steps(root):
    """The checks verify_fast runs, in order: (command, folder, what it proves)."""
    out = list(GATE_CHECKS)
    pkgs = changed_packages(root)
    if APP_PKG in pkgs:
        pkgs.remove(APP_PKG)
        out.append((list(APP_SMOKE), "", "the app gate tests pass"))
    if pkgs:
        out.append((["go", "test", *pkgs, "-count=1"], "", "the changed packages pass"))
    return out


def show(todo):
    """Print the commands of a plan, one per line."""
    for cmd, cwd, _ in todo:
        print(" ".join(cmd) + (f"   (in {cwd})" if cwd else ""))


def run(todo, name, root=ROOT):
    """Run the commands of a plan in order; the first failure stops it."""
    for cmd, cwd, what in todo:
        print("$ " + " ".join(cmd) + (f"   (in {cwd})" if cwd else ""), flush=True)
        began = time.monotonic()
        if cmd[0] == "gofmt":
            # gofmt exits 0 and lists the files: the empty list is the pass.
            r = subprocess.run(cmd, cwd=Path(root) / cwd, capture_output=True, text=True)
            if r.returncode != 0 or r.stdout.strip():
                print(r.stdout.rstrip())
                print(f"{name}: failed ({what}): gofmt needed for the files above")
                return r.returncode or 1
            continue
        r = subprocess.run(cmd, cwd=Path(root) / cwd)
        print(f"  {time.monotonic() - began:.1f}s", flush=True)
        if r.returncode != 0:
            print(f"{name}: failed ({what}): {' '.join(cmd)}")
            return r.returncode
    print(f"{name}: ok ({len(todo)} checks)")
    return 0


def main(argv=None):
    ap = argparse.ArgumentParser(description="Run the fast checks of this repository.")
    ap.add_argument("--list", action="store_true", help="print the commands without running them")
    args = ap.parse_args(argv)
    todo = steps(ROOT)
    if args.list:
        show(todo)
        return 0
    return run(todo, "verify_fast")


if __name__ == "__main__":
    sys.exit(main())
