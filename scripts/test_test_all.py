#!/usr/bin/env python3
"""Unit tests for test_all.py: shard dealing, the plan, failure parsing and
the exit code of a run."""

import json
import os
import sys
import tempfile
import unittest
from pathlib import Path
from unittest import mock

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import test_all  # noqa: E402


class ShardTest(unittest.TestCase):
    def test_assign_shards_puts_the_longest_tests_on_different_shards(self):
        weights = {"TestA": 10, "TestB": 9, "TestC": 1, "TestD": 1, "TestE": 1}
        got = test_all.assign_shards(["TestA", "TestB", "TestC", "TestD", "TestE"], 2, weights)
        self.assertEqual(got, [["TestA", "TestD"], ["TestB", "TestC", "TestE"]])

    def test_assign_shards_evens_out_the_estimated_work(self):
        weights = {f"Test{i}": 40 - i for i in range(12)}
        got = test_all.assign_shards(list(weights), 5, weights)
        loads = [sum(weights[n] for n in shard) for shard in got]
        self.assertEqual(len(got), 5)
        self.assertEqual(sorted(n for shard in got for n in shard), sorted(weights))
        self.assertLessEqual(max(loads) - min(loads), max(weights.values()))

    def test_assign_shards_keeps_each_shard_sorted_and_the_plan_stable(self):
        weights = {"TestC": 5, "TestA": 5, "TestB": 1}
        first = test_all.assign_shards(["TestC", "TestA", "TestB"], 2, weights)
        again = test_all.assign_shards(["TestA", "TestB", "TestC"], 2, weights)
        self.assertEqual(first, again)
        for shard in first:
            self.assertEqual(shard, sorted(shard))

    def test_assign_shards_drops_empty_shards(self):
        got = test_all.assign_shards(["TestA"], 4, {})
        self.assertEqual(got, [["TestA"]])

    def test_shard_pattern_is_anchored(self):
        self.assertEqual(test_all.shard_pattern(["TestA", "TestB"]), "^(TestA|TestB)$")

    def test_default_shards_leaves_three_cpus_and_caps_at_six(self):
        for cpus, want in ((2, 2), (4, 2), (6, 3), (8, 5), (16, 6)):
            with mock.patch.object(test_all.os, "cpu_count", return_value=cpus):
                self.assertEqual(test_all.default_shards(), want)


class PlanTest(unittest.TestCase):
    def test_plan_has_app_shards_other_packages_and_mobile(self):
        with mock.patch.object(test_all, "list_app_tests", return_value=["TestA", "TestB", "TestC"]), \
                mock.patch.object(test_all, "other_packages", return_value=["yy/internal/tools"]):
            jobs = test_all.plan("/repo", 2, app_binary="/tmp/app.test.exe")
        self.assertEqual([j[0] for j in jobs], ["app shard 1", "app shard 2", "other packages", "mobile", "mobile build"])
        shard = jobs[0][1]
        self.assertEqual(shard[0], "/tmp/app.test.exe")
        self.assertIn("-test.v", shard)
        self.assertIn("-test.run", shard)
        self.assertIn("^(TestA|TestC)$", shard)
        self.assertIn("^(TestB)$", jobs[1][1])
        self.assertEqual(jobs[2][1][:3], ["go", "test", "yy/internal/tools"])
        self.assertEqual(jobs[0][2], os.path.join(os.path.sep, "repo", "internal", "app"))
        self.assertEqual(jobs[3][2], os.path.join(os.path.sep, "repo", "mobile"))

    def test_plan_lists_tests_from_the_built_binary(self):
        calls = []

        def fake_list(root, binary=None):
            calls.append(binary)
            return ["TestA"]

        with mock.patch.object(test_all, "list_app_tests", side_effect=fake_list), \
                mock.patch.object(test_all, "other_packages", return_value=[]):
            test_all.plan("/repo", 1, mobile=False, app_binary="/tmp/app.test.exe")
        self.assertEqual(calls, ["/tmp/app.test.exe"])

    def test_plan_can_skip_mobile(self):
        with mock.patch.object(test_all, "list_app_tests", return_value=["TestA"]), \
                mock.patch.object(test_all, "other_packages", return_value=[]):
            jobs = test_all.plan("/repo", 1, mobile=False)
        self.assertEqual([j[0] for j in jobs], ["app shard 1"])

    def test_plan_runs_the_timing_tests_in_their_own_job(self):
        tests = ["TestA", "TestChatSearchIsFast", "TestB", "TestLongConversationFrameTime"]
        with mock.patch.object(test_all, "list_app_tests", return_value=tests), \
                mock.patch.object(test_all, "other_packages", return_value=[]):
            jobs = test_all.plan("/repo", 2, mobile=False, app_binary="/tmp/app.test.exe")
        self.assertEqual([j[0] for j in jobs], ["app shard 1", "app shard 2", "app timing"])
        self.assertIn("^(TestChatSearchIsFast|TestLongConversationFrameTime)$", jobs[2][1])
        for shard in jobs[:2]:
            self.assertNotIn("TestChatSearchIsFast", shard[1][-1])
            self.assertNotIn("TestLongConversationFrameTime", shard[1][-1])

    def test_plan_gives_the_golden_eval_its_own_job(self):
        with mock.patch.object(test_all, "list_app_tests", return_value=["TestA", "TestGoldenEval", "TestB"]), \
                mock.patch.object(test_all, "other_packages", return_value=[]):
            jobs = test_all.plan("/repo", 2, mobile=False, app_binary="/tmp/app.test.exe")
        self.assertEqual([j[0] for j in jobs], ["app shard 1", "app shard 2", "app golden eval"])
        self.assertIn("^(TestGoldenEval)$", jobs[2][1])
        for shard in jobs[:2]:
            self.assertNotIn("TestGoldenEval", shard[1][-1])


class PhaseTest(unittest.TestCase):
    def test_phases_run_app_batch_together_then_other_packages_then_mobile_build_then_timing(self):
        self.assertEqual(test_all.job_phase("app shard 1"), 0)
        self.assertEqual(test_all.job_phase("app golden eval"), 0)
        self.assertEqual(test_all.job_phase("other packages"), 1)
        self.assertEqual(test_all.job_phase("mobile"), 1)
        self.assertEqual(test_all.job_phase("mobile build"), 2)
        self.assertEqual(test_all.job_phase("app timing"), 3)

    def test_other_packages_and_mobile_are_not_capped_to_a_worker_count(self):
        # The app phase already owns six threads; phase 1 runs the other
        # packages at go test's own -p so they finish in the shortest window.
        with mock.patch.object(test_all, "list_app_tests", return_value=["TestA"]), \
                mock.patch.object(test_all, "other_packages", return_value=["yy/internal/tools"]):
            jobs = test_all.plan("/repo", 1, mobile=True, app_binary="/tmp/app.test.exe")
        by_name = {name: cmd for name, cmd, _ in jobs}
        self.assertNotIn("-p", by_name["other packages"])
        self.assertNotIn("-p", by_name["mobile"])

    def test_run_suite_prints_batch_jobs_before_shards(self):
        jobs = [
            ("app shard 1", [sys.executable, "-c", "print('shard')"], "."),
            ("other packages", [sys.executable, "-c", "print('batch')"], "."),
        ]
        with mock.patch.object(test_all, "prewarm"), mock.patch.object(test_all, "plan", return_value=jobs):
            code = test_all.run_suite(".", shards=1, mobile=False)
        self.assertEqual(code, 0)


class FailedTestsTest(unittest.TestCase):
    def test_failed_tests_reads_json_log(self):
        events = [
            {"Action": "output", "Package": "yy/internal/app", "Test": "TestA", "Output": "boom\n"},
            {"Action": "output", "Package": "yy/internal/app", "Test": "TestA", "Output": "detail\n"},
            {"Action": "fail", "Package": "yy/internal/app", "Test": "TestA", "Elapsed": 0.1},
            {"Action": "pass", "Package": "yy/internal/app", "Test": "TestB"},
        ]
        with tempfile.NamedTemporaryFile("w", suffix=".log", delete=False, encoding="utf-8") as f:
            for e in events:
                f.write(json.dumps(e) + "\n")
            path = f.name
        try:
            self.assertEqual(test_all.failed_tests(path), [("yy/internal/app TestA", "boom\ndetail\n")])
        finally:
            os.unlink(path)

    def test_failed_tests_reads_verbose_output(self):
        lines = [
            "=== RUN   TestA",
            "    a_test.go:10: boom",
            "--- FAIL: TestA (0.10s)",
            "=== RUN   TestB",
            "=== RUN   TestB/sub",
            "    b_test.go:2: detail",
            "--- FAIL: TestB/sub (0.01s)",
            "--- FAIL: TestB (0.02s)",
            "=== RUN   TestC",
            "--- PASS: TestC (0.00s)",
        ]
        with tempfile.NamedTemporaryFile("w", suffix=".log", delete=False, encoding="utf-8") as f:
            f.write("\n".join(lines) + "\n")
            path = f.name
        try:
            got = test_all.failed_tests(path)
        finally:
            os.unlink(path)
        self.assertEqual([t for t, _ in got], ["yy/internal/app TestA", "yy/internal/app TestB"])
        self.assertIn("a_test.go:10: boom", got[0][1])
        self.assertIn("b_test.go:2: detail", got[1][1])


class RunSuiteTest(unittest.TestCase):
    def test_run_suite_returns_nonzero_on_failure(self):
        jobs = [
            ("ok", [sys.executable, "-c", "print('fine')"], "."),
            ("bad", [sys.executable, "-c", "import sys; sys.exit(2)"], "."),
        ]
        with mock.patch.object(test_all, "prewarm"), mock.patch.object(test_all, "plan", return_value=jobs):
            code = test_all.run_suite(".", shards=1, mobile=False, jobs_count=2)
        self.assertEqual(code, 1)

    def test_run_suite_returns_zero_when_all_pass(self):
        jobs = [("ok", [sys.executable, "-c", "print('fine')"], ".")]
        with mock.patch.object(test_all, "prewarm"), mock.patch.object(test_all, "plan", return_value=jobs):
            code = test_all.run_suite(".", shards=1, mobile=False, jobs_count=1)
        self.assertEqual(code, 0)

    def test_run_suite_prewarms_before_planning(self):
        seen = {}

        def fake_plan(root, shards, mobile=True, app_binary=None, cover_dir=None):
            seen["binary"] = app_binary
            return [("ok", [sys.executable, "-c", "print('fine')"], ".")]

        with mock.patch.object(test_all, "prewarm") as warm, \
                mock.patch.object(test_all, "plan", side_effect=fake_plan):
            code = test_all.run_suite(".", shards=1, mobile=False, jobs_count=1)
        self.assertEqual(code, 0)
        self.assertEqual(warm.call_count, 1)
        self.assertEqual(warm.call_args[0][1], seen["binary"])
        self.assertTrue(str(seen["binary"]).endswith("app.test.exe"))


class PrewarmTest(unittest.TestCase):
    def test_prewarm_builds_the_app_binary_and_links_the_other_packages(self):
        cmds = []

        def fake_run(cmd, cwd=None, capture_output=None, text=None):
            cmds.append(cmd)
            return mock.Mock(returncode=0, stdout="", stderr="")

        with mock.patch.object(test_all.subprocess, "run", side_effect=fake_run):
            test_all.prewarm("/repo", "/tmp/app.test.exe", pkgs=["yy/internal/tools"])
        self.assertEqual(cmds[0], ["go", "test", "-c", "-o", "/tmp/app.test.exe", "./internal/app"])
        self.assertEqual(cmds[1], ["go", "test", "-run", "^$", "yy/internal/tools"])

    def test_prewarm_instruments_the_app_binary_for_coverage(self):
        cmds = []

        def fake_run(cmd, cwd=None, capture_output=None, text=None):
            cmds.append(cmd)
            return mock.Mock(returncode=0, stdout="", stderr="")

        with mock.patch.object(test_all.subprocess, "run", side_effect=fake_run):
            test_all.prewarm("/repo", "/tmp/app.test.exe", pkgs=[], cover=True)
        self.assertEqual(
            cmds[0],
            ["go", "test", "-c", "-o", "/tmp/app.test.exe", "-cover", "-covermode=set", "./internal/app"],
        )

    def test_prewarm_skips_the_package_warm_when_there_are_none(self):
        cmds = []

        def fake_run(cmd, cwd=None, capture_output=None, text=None):
            cmds.append(cmd)
            return mock.Mock(returncode=0, stdout="", stderr="")

        with mock.patch.object(test_all.subprocess, "run", side_effect=fake_run):
            test_all.prewarm("/repo", "/tmp/app.test.exe", pkgs=[])
        self.assertEqual(len(cmds), 1)


class CoverageTest(unittest.TestCase):
    def test_plan_gives_every_test_job_its_own_coverage_file(self):
        with mock.patch.object(test_all, "list_app_tests", return_value=["TestA", "TestB"]), \
                mock.patch.object(test_all, "other_packages", return_value=["yy/internal/tools"]):
            jobs = test_all.plan("/repo", 2, mobile=False, app_binary="/tmp/app.test.exe", cover_dir="/tmp/cover")
        by_name = {name: cmd for name, cmd, _ in jobs}
        cover = Path("/tmp/cover")
        self.assertIn("-test.coverprofile=" + str(cover / "app_shard_1.cov"), by_name["app shard 1"])
        self.assertIn("-test.coverprofile=" + str(cover / "app_shard_2.cov"), by_name["app shard 2"])
        self.assertIn("-covermode=set", by_name["other packages"])
        self.assertIn("-coverprofile=" + str(cover / "other_packages.cov"), by_name["other packages"])

    def test_plan_without_coverage_passes_no_cover_flags(self):
        with mock.patch.object(test_all, "list_app_tests", return_value=["TestA"]), \
                mock.patch.object(test_all, "other_packages", return_value=["yy/internal/tools"]):
            jobs = test_all.plan("/repo", 1, mobile=False, app_binary="/tmp/app.test.exe")
        for _, cmd, _ in jobs:
            self.assertFalse(any("cover" in arg for arg in cmd), cmd)

    def test_merge_cover_profiles_keeps_one_line_per_block_with_the_highest_count(self):
        with tempfile.TemporaryDirectory() as d:
            a = os.path.join(d, "a.cov")
            b = os.path.join(d, "b.cov")
            out = os.path.join(d, "merged.cov")
            with open(a, "w", encoding="utf-8", newline="\n") as f:
                f.write("mode: set\n")
                f.write("yy/internal/app/x.go:10.1,12.2 3 1\n")
                f.write("yy/internal/app/x.go:20.1,22.2 2 0\n")
            with open(b, "w", encoding="utf-8", newline="\n") as f:
                f.write("mode: set\n")
                f.write("yy/internal/app/x.go:10.1,12.2 3 0\n")
                f.write("yy/internal/app/x.go:20.1,22.2 2 1\n")
                f.write("yy/internal/app/y.go:1.1,2.2 1 1\n")
            blocks = test_all.merge_cover_profiles([a, b], out)
            with open(out, encoding="utf-8") as f:
                got = f.read().splitlines()
        self.assertEqual(blocks, 3)
        self.assertEqual(got, [
            "mode: set",
            "yy/internal/app/x.go:10.1,12.2 3 1",
            "yy/internal/app/x.go:20.1,22.2 2 1",
            "yy/internal/app/y.go:1.1,2.2 1 1",
        ])

    def test_merge_cover_profiles_ignores_missing_files(self):
        with tempfile.TemporaryDirectory() as d:
            out = os.path.join(d, "merged.cov")
            blocks = test_all.merge_cover_profiles([os.path.join(d, "nope.cov")], out)
            with open(out, encoding="utf-8") as f:
                self.assertEqual(f.read(), "mode: set\n")
        self.assertEqual(blocks, 0)

    def test_run_suite_writes_the_merged_coverage_profile(self):
        with tempfile.TemporaryDirectory() as d:
            cov = os.path.join(d, "coverage.txt")

            def fake_plan(root, shards, mobile=True, app_binary=None, cover_dir=None):
                self.assertIsNotNone(cover_dir)
                script = (
                    "import sys; open(sys.argv[1], 'w').write('mode: set\\nyy/a.go:1.1,2.2 1 1\\n')"
                )
                job = ("ok", [sys.executable, "-c", script, os.path.join(cover_dir, "ok.cov")], ".")
                return [job]

            with mock.patch.object(test_all, "prewarm") as warm, \
                    mock.patch.object(test_all, "plan", side_effect=fake_plan):
                code = test_all.run_suite(".", shards=1, mobile=False, jobs_count=1, coverprofile=cov)
            self.assertEqual(code, 0)
            self.assertTrue(warm.call_args[1]["cover"])
            with open(cov, encoding="utf-8") as f:
                self.assertEqual(f.read(), "mode: set\nyy/a.go:1.1,2.2 1 1\n")


if __name__ == "__main__":
    unittest.main()
