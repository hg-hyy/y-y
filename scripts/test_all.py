#!/usr/bin/env python3
"""test_all: the whole test suite with the app package sharded across processes.

`go test ./internal/app` runs its tests one at a time in one process: the
suite is about a dozen minutes on a laptop, and most of that time is the app
package. This runner lists the app package's top-level tests, deals them into
N shards by estimated duration (longest first, each to the shard with the
least work so far), and runs the shards in parallel processes (each gets its
own
TestMain profile directory), the golden eval in a process of its own; the
other packages and the mobile module run beside each other in the next
phase, the mobile build follows in a phase of its own (compiling the same
packages beside `go test ./...` fails on Windows with a locked build cache),
and the wall-clock tests run last on their own. The app phase already keeps
six threads busy (five shards and the golden eval); adding the other
packages' compiles and tests to it inflates every app test by more than the
phase it saves (a measured run took 518s for the merged phase against 375s
for the app phase and 132s for the other packages on their own). Test
binaries are built up front so the parallel phase does not fight over the
compiler.

    python -B scripts/test_all.py                 # root packages + mobile
    python -B scripts/test_all.py --shards 6      # more app processes
    python -B scripts/test_all.py --no-mobile     # root packages only
    python -B scripts/test_all.py --coverprofile coverage.txt
    python -B scripts/test_all.py --list          # print the plan only

`--coverprofile` instruments the app test binary (`go test -c -cover`) and
the other packages, then merges the per-job profiles into one file: the union
of the blocks, so a block covered by any shard counts once. The result has the
same shape as `go test ./... -coverprofile` and feeds coverage_ratchet.py.
"""

import argparse
import json
import os
import subprocess
import sys
import tempfile
import time
from concurrent.futures import ThreadPoolExecutor
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent

APP_PKG = "./internal/app"


def default_shards():
    """Three fewer shards than CPUs (at least 2), capped at 6: the app shards
    and the golden eval run side by side, one process each, and on a 4-core
    laptop with hyper-threading eight threads of work slow each other down
    more than they add (runs 8-10: six shards beside the golden eval took
    400-500s where six shards alone took 260-300s). Five shards plus the
    golden eval keep six threads busy, which measured fastest. Each shard is
    a full test binary with its own profile and can use a few hundred MB."""
    cpus = os.cpu_count() or 4
    return max(2, min(6, cpus - 3))


def list_app_tests(root, binary=None):
    """Top-level Test* functions in the app package, sorted.

    With a built test binary the list comes straight from it; otherwise
    `go test -list` builds the binary just to print the names.
    """
    if binary is not None:
        cmd, cwd = [str(binary), "-test.list", "^Test"], Path(root)
    else:
        cmd, cwd = ["go", "test", APP_PKG, "-list", "^Test"], Path(root)
    r = subprocess.run(cmd, cwd=cwd, capture_output=True, text=True)
    if r.returncode != 0:
        raise RuntimeError("go test -list failed:\n" + r.stdout + r.stderr)
    return sorted(line.strip() for line in r.stdout.splitlines() if line.strip().startswith("Test"))


# Wall-clock seconds of the slowest app tests, measured on the reference
# machine (a 5-shard run; see docs/2026-12-24-handover-log.md section 206).
# Dealing the sorted test list round-robin left the shards uneven by up to
# 42s (334s on the lightest against 376s on the heaviest, where the ideal is
# 355s): the handful of 9-40s tests landed on the same shards as the heavier
# halves of the alphabet. Weighting the slow tests and dealing longest first
# to the lightest shard brings every shard within a couple of seconds of the
# mean. A test missing from the table is assumed to take the average of the
# rest, so a new or renamed slow test only costs some balance until the
# table is refreshed.
SLOW_TESTS = {
    "TestSecurityCommitments": 40.72,
    "TestWorktreeCleanupConfirmList": 25.1,
    "TestApprovalReceiptUnderStep": 17.99,
    "TestDiffHunkRevertRefused": 14.8,
    "TestUndoAfterFailedTurn": 13.72,
    "TestWorktreeList": 13.1,
    "TestWorktreeCleanupSkipsRiskyAndUnknownAge": 13.04,
    "TestPostHooksBestEffort": 11.52,
    "TestWriteBeforeReadEndToEnd": 11.52,
    "TestWorktreeFromBase": 11.2,
    "TestRememberedCallIsCallLevel": 10.81,
    "TestFileAndShellToolsEndToEnd": 10.06,
    "TestParseUnifiedDiff": 9.75,
    "TestDiffPanelShowsShellChanges": 9.62,
    "TestTrustPromptAndContextBlock": 9.6,
    "TestBashCwdTrackingCarriesBetweenCommands": 9.35,
    "TestWorktreeMergeConflictAborts": 9.33,
    "TestDeleteChatKeepsRiskyWorktree": 9.13,
    "TestWorktreeDiscardConfirm": 8.82,
    "TestUndoRestoresFiles": 8.8,
}
DEFAULT_TEST_SECONDS = 1.4


def assign_shards(tests, shards, weights=None):
    """Deal the tests into shards by estimated duration: longest first, each
    to the shard with the least work so far (longest-processing-time first),
    so every shard finishes at about the same time. Names within a shard are
    sorted so the -run pattern does not depend on the dealing order."""
    if weights is None:
        weights = SLOW_TESTS
    out = [[] for _ in range(max(1, shards))]
    load = [0.0] * len(out)
    # Ties are broken by name so the same plan comes out on every run.
    for name in sorted(tests, key=lambda n: (-weights.get(n, DEFAULT_TEST_SECONDS), n)):
        i = min(range(len(out)), key=lambda k: (load[k], k))
        out[i].append(name)
        load[i] += weights.get(name, DEFAULT_TEST_SECONDS)
    return [sorted(s) for s in out if s]


def shard_pattern(names):
    """The -run regex matching exactly these tests (and their subtests)."""
    return "^(" + "|".join(names) + ")$"


def other_packages(root):
    """All root packages except the app package, in go list order."""
    r = subprocess.run(["go", "list", "./..."], cwd=Path(root), capture_output=True, text=True)
    if r.returncode != 0:
        raise RuntimeError("go list failed:\n" + r.stdout + r.stderr)
    return [p for p in r.stdout.split() if p != "yy/internal/app"]


GOLDEN_TEST = "TestGoldenEval"

# The app tests that assert wall-clock budgets or finish a background step
# within a few seconds (a search under 200ms or done within 5s, a frame under
# 500ms, a hook timeout under 8s, a turn cancelled on its wall clock). They
# pass on a quiet machine and fail while other test processes keep the CPUs
# busy (run 8 saw the search and wall-clock tests fail beside the golden
# eval), so they run in a job of their own after everything else.
TIMING_TESTS = (
    "TestChatSearchIsFast",
    "TestSearchManyChatsCost",
    "TestSearchCapsFooterAndCloseClears",
    "TestLongConversationFrameTime",
    "TestLongConversationSwitchIsFast",
    "TestChatSwitchIsFastWithManyChats",
    "TestChatSwitchFrame120Hz",
    "TestLongChatScrollFramesUnder120Hz",
    "TestStreamingFramesUnder120Hz",
    "TestColdOpenLongChatDoesNotBlockWindow",
    "TestOpenChatDoesNotBlockOnSlowExplorerScan",
    "TestOpenChatWithDiffTabDoesNotBlockOnDiffRead",
    "TestOpenFileDoesNotBlockOnSlowRead",
    "TestDiffSourceMenuDoesNotBlockOnGit",
    "TestSetDiffSourceDoesNotBlockOnGit",
    "TestWorktreeMenuDoesNotBlockOnGit",
    "TestOpenXlsxDoesNotBlockOnSlowRead",
    "TestOpenDocPathsDoesNotBlockOnSlowRead",
    "TestExplorerClicksDoNotBlockOnSlowScan",
    "TestPendingWorktreeSendDoesNotBlockOnSlowGit",
    "TestWorktreeCommandDoesNotBlockOnSlowGit",
    "TestRefreshDiffDoesNotBlockOnSlowLoader",
    "TestStartupFirstFrameBudget",
    "TestTurnsFromStoreIsFast",
    "TestMiddlewareOverhead",
    "TestFanoutRunsBranchesInParallelAndInOrder",
    "TestPostToolHookTimeoutDoesNotBlockTurn",
    "TestResearchTimeoutBoundsRun",
    "TestWallClockStopsTurn",
)


def prewarm(root, out, pkgs=None, cover=False):
    """Build the app test binary once, into out, and build the other
    packages' test binaries so the parallel phase only runs tests.

    The test binary is ~110MB and `go test ./internal/app` links it again on
    every invocation; four of those links running side by side, next to the
    other packages' links, exhausts the machine's commit charge (VirtualAlloc
    fails with errno 1455). Building it once and running the binary in
    each shard keeps one link and lets every shard start immediately. The other packages
    are linked here too: compiling and linking ~50 test binaries while the
    shards run starves them of CPU and makes timing-sensitive app tests fail.
    """
    cmd = ["go", "test", "-c", "-o", str(out)]
    if cover:
        cmd += ["-cover", "-covermode=set"]
    r = subprocess.run(
        cmd + [APP_PKG],
        cwd=Path(root), capture_output=True, text=True,
    )
    if r.returncode != 0:
        raise RuntimeError("prewarm failed:\n" + r.stdout + r.stderr)
    if pkgs is None:
        pkgs = other_packages(root)
    if pkgs:
        r = subprocess.run(
            ["go", "test", "-run", "^$", *pkgs],
            cwd=Path(root), capture_output=True, text=True,
        )
        if r.returncode != 0:
            raise RuntimeError("prewarm packages failed:\n" + r.stdout + r.stderr)


def shard_command(app_binary, names, cover_file=None):
    """Run the app test binary for these tests, verbose so failures parse.

    The binary runs directly rather than under `go tool test2json`: that
    wrapper sets GOROOT to the go toolchain that built it, and the eval
    cases shell out to `go test` in a scratch module pinned to an older Go
    (go 1.21), which then picks the wrong compiler and fails every verify
    case with a version mismatch.
    """
    cmd = [
        str(app_binary), "-test.v", "-test.count=1", "-test.timeout", "20m",
        "-test.run", shard_pattern(names),
    ]
    if cover_file is not None:
        cmd += [f"-test.coverprofile={cover_file}"]
    return cmd


def plan(root, shards, mobile=True, app_binary=None, cover_dir=None):
    """The jobs to run: (name, command, cwd)."""
    tests = list_app_tests(root, app_binary)
    # `go test ./internal/app` runs the test binary with the package folder as
    # its working directory; running it from the repo root breaks tests that
    # read repository files by a relative path (../../mygo.json).
    app_dir = str(Path(root) / "internal" / "app")
    jobs = []

    def cov(name):
        if cover_dir is None:
            return None
        return str(Path(cover_dir) / (name.replace(" ", "_") + ".cov"))

    # The golden eval is the slowest test by far (three passes over 45
    # cases, several of them running `go test` in a scratch module), so it
    # gets a process of its own instead of stretching one shard.
    golden = [t for t in tests if t == GOLDEN_TEST]
    timing = [t for t in tests if t in TIMING_TESTS]
    rest = [t for t in tests if t != GOLDEN_TEST and t not in TIMING_TESTS]
    for i, names in enumerate(assign_shards(rest, shards), 1):
        name = f"app shard {i}"
        jobs.append((name, shard_command(app_binary or "app.test.exe", names, cov(name)), app_dir))
    if golden:
        jobs.append(("app golden eval", shard_command(app_binary or "app.test.exe", golden, cov("app golden eval")), app_dir))
    if timing:
        jobs.append(("app timing", shard_command(app_binary or "app.test.exe", timing, cov("app timing")), app_dir))
    pkgs = other_packages(root)
    if pkgs:
        cmd = ["go", "test", *pkgs, "-count=1", "-timeout", "30m", "-json"]
        if cover_dir is not None:
            cmd += ["-covermode=set", f"-coverprofile={cov('other packages')}"]
        jobs.append(("other packages", cmd, str(root)))
    if mobile:
        mobile_dir = str(Path(root) / "mobile")
        jobs.append(("mobile", ["go", "test", "./...", "-count=1", "-timeout", "10m"], mobile_dir))
        jobs.append(("mobile build", ["go", "build", "./..."], mobile_dir))
    return jobs


def merge_cover_profiles(paths, out):
    """Write the union of the cover profiles at paths to out.

    Each shard writes the blocks of the whole package it linked, mostly with
    count 0, so concatenating the files would count every block once per
    shard and understate coverage. Keep one line per block: the highest count
    in `set` mode (covered if any shard covered it) and the sum otherwise.
    Returns the number of blocks written.
    """
    blocks = {}
    mode = "set"
    for path in paths:
        try:
            f = open(path, encoding="utf-8", errors="replace")
        except OSError:
            continue
        with f:
            for line in f:
                line = line.strip()
                if not line:
                    continue
                if line.startswith("mode:"):
                    mode = line.split(":", 1)[1].strip()
                    continue
                try:
                    location, stmts, count = line.rsplit(" ", 2)
                    stmts, count = int(stmts), int(count)
                except ValueError:
                    continue
                prev = blocks.get(location)
                if prev is None:
                    blocks[location] = (stmts, count)
                else:
                    merged = max(prev[1], count) if mode == "set" else prev[1] + count
                    blocks[location] = (stmts, merged)
    with open(out, "w", encoding="utf-8", newline="\n") as f:
        f.write("mode: " + mode + "\n")
        for location in sorted(blocks):
            stmts, count = blocks[location]
            f.write(f"{location} {stmts} {count}\n")
    return len(blocks)


def failed_tests(log_path):
    """(test, output) for every failing test in a `go test -json` or `go
    test -v` log."""
    try:
        f = open(log_path, encoding="utf-8", errors="replace")
    except OSError:
        return []
    with f:
        lines = f.read().splitlines()
    if any(line.startswith("{") for line in lines[:5]):
        return failed_json_tests(lines)
    return failed_verbose_tests(lines)


def failed_json_tests(lines):
    fails = {}
    outputs = {}
    for line in lines:
        try:
            e = json.loads(line)
        except ValueError:
            continue
        test = e.get("Test", "")
        pkg = e.get("Package", "")
        key = f"{pkg} {test}".strip()
        if e.get("Action") == "output" and test:
            outputs.setdefault(key, []).append(e.get("Output", ""))
        elif e.get("Action") == "fail" and test:
            fails[key] = "".join(outputs.get(key, []))
    return sorted(fails.items())


def failed_verbose_tests(lines):
    """Failing top-level tests of a test binary run with -test.v."""
    fails = {}
    current = None
    buf = []
    for line in lines:
        if line.startswith("=== RUN "):
            name = line.split()[-1]
            if "/" not in name:
                current, buf = name, []
        elif line.startswith("--- FAIL: "):
            name = line.split()[2]
            if "/" not in name:
                fails[name] = "\n".join(buf) + "\n"
                current = None
        elif line.startswith("--- PASS: ") or line.startswith("--- SKIP: "):
            if "/" not in line.split()[2]:
                current = None
        elif current is not None:
            buf.append(line)
    return sorted((f"yy/internal/app {name}", out) for name, out in fails.items())


def job_phase(name):
    """The order the phases run in.

    Phase 0 is the app package's shards and golden eval, one process each,
    so six threads are busy without over-subscribing the cores (see
    default_shards). Phase 1 is the other packages beside the mobile tests:
    they compile and run their own binaries, and putting them in phase 0
    inflates every app test by more than the phase they save. `mobile build`
    follows in a phase of its own: it compiles the same packages as the
    mobile tests, and two `go` commands compiling the same package at once
    on Windows fail with "Access is denied" on the build cache. The timing
    tests run last on their own, so the wall-clock budgets they assert hold.
    """
    if name.startswith("app timing"):
        return 3
    if name == "mobile build":
        return 2
    if name == "other packages" or name == "mobile":
        return 1
    return 0


def run_job(job, tmpdir):
    """Run one job, writing its output to a log; (name, code, seconds, log, fails)."""
    name, cmd, cwd = job
    log = Path(tmpdir) / (name.replace(" ", "_") + ".log")
    began = time.monotonic()
    with open(log, "wb") as out:
        code = subprocess.run(cmd, cwd=cwd, stdout=out, stderr=subprocess.STDOUT).returncode
    took = time.monotonic() - began
    fails = []
    if code != 0 and ("-json" in cmd or "-test.v" in cmd):
        fails = failed_tests(log)
    return name, code, took, log, fails


def run_suite(root=ROOT, shards=None, mobile=True, jobs_count=None, coverprofile=None):
    """Run every job concurrently; print a summary; return 0 only if all pass.

    With coverprofile, the jobs' coverage profiles are merged into that file
    (written even when a job fails, so CI can upload what ran).
    """
    root = Path(root)
    if shards is None:
        shards = default_shards()
    tmpdir = tempfile.mkdtemp(prefix="yy-test-all-")
    app_binary = Path(tmpdir) / "app.test.exe"
    cover_dir = None
    if coverprofile is not None:
        cover_dir = Path(tmpdir) / "cover"
        cover_dir.mkdir()
    began = time.monotonic()
    prewarm(root, app_binary, cover=cover_dir is not None)
    print(f"test_all: app test binary built in {time.monotonic() - began:.1f}s", flush=True)
    todo = plan(root, shards, mobile, app_binary, cover_dir)
    phases = {}
    for job in todo:
        phases.setdefault(job_phase(job[0]), []).append(job)
    print(f"test_all: {len(todo)} jobs in {len(phases)} phases, {shards} app shards (logs in {tmpdir})", flush=True)
    results = []
    for phase in sorted(phases):
        jobs = phases[phase]
        workers = jobs_count or len(jobs)
        with ThreadPoolExecutor(max_workers=workers) as pool:
            futs = [(job[0], pool.submit(run_job, job, tmpdir)) for job in jobs]
            for name, fut in futs:
                results.append(fut.result())
    failed = 0
    for name, code, took, log, fails in results:
        state = "ok" if code == 0 else f"FAILED ({code})"
        print(f"  {name:16s} {took:7.1f}s  {state}", flush=True)
        if code != 0:
            failed += 1
            for test, output in fails:
                print(f"    --- {test}", flush=True)
                tail = "".join(output.splitlines(keepends=True)[-40:])
                print("    " + tail.replace("\n", "\n    "), flush=True)
            if not fails:
                print(f"    see {log}", flush=True)
    if cover_dir is not None:
        blocks = merge_cover_profiles(sorted(cover_dir.glob("*.cov")), coverprofile)
        print(f"test_all: coverage profile written to {coverprofile} ({blocks} blocks)", flush=True)
    if failed:
        print(f"test_all: {failed} job(s) failed", flush=True)
        return 1
    print(f"test_all: ok ({len(results)} jobs)", flush=True)
    return 0


def main(argv=None):
    ap = argparse.ArgumentParser(description="Run the whole test suite with the app package sharded.")
    ap.add_argument("--shards", type=int, default=None, help="app test processes (default: CPUs-3, 2..6)")
    ap.add_argument("--no-mobile", action="store_true", help="skip the mobile module")
    ap.add_argument("--coverprofile", default=None, help="merge every job's coverage into this file")
    ap.add_argument("--list", action="store_true", help="print the jobs without running them")
    args = ap.parse_args(argv)
    shards = args.shards or default_shards()
    if args.list:
        for name, cmd, cwd in plan(ROOT, shards, not args.no_mobile):
            print(f"{name}: {' '.join(cmd)}" + (f"   (in {cwd})" if cwd != str(ROOT) else ""))
        return 0
    return run_suite(ROOT, shards=shards, mobile=not args.no_mobile, coverprofile=args.coverprofile)


if __name__ == "__main__":
    sys.exit(main())
