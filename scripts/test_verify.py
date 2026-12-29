#!/usr/bin/env python3
"""Unit tests for verify_fast.py and verify_full.py: the command plans, the
changed-package mapping and the stop-at-first-failure runner."""

import os
import sys
import unittest
from pathlib import Path
from unittest import mock

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import verify_fast  # noqa: E402
import verify_full  # noqa: E402


class StatusTest(unittest.TestCase):
    def test_parse_status(self):
        text = (
            " M internal/app/chat.go\n"
            "?? internal/app/tips.go\n"
            "R  old.go -> internal/audit/audit.go\n"
            ' M "docs/中文.md"\n'
        )
        self.assertEqual(
            verify_fast.parse_status(text),
            ["internal/app/chat.go", "internal/app/tips.go", "internal/audit/audit.go", "docs/中文.md"],
        )

    def test_packages_of(self):
        paths = [
            "internal/app/chat.go",
            "internal/app/tips_test.go",
            "cmd/yy/main.go",
            "internal/archtest/testdata/x.go",
            "docs/notes.md",
            "README.md",
            "mobile/app.go",
            "internal/app/resources/icon.go",
        ]
        got = verify_fast.packages_of(paths)
        self.assertEqual(got, ["./cmd/yy", "./internal/app", "./internal/app/resources"])


def self_test_cmds():
    """The self-test commands of the fast gate, one string per script."""
    return [" ".join(c) for c, _, _ in verify_fast.GATE_CHECKS[len(verify_fast.GATE_CHECKS) - len(verify_fast.SELF_TESTS):]]


class StepsTest(unittest.TestCase):
    def test_fast_steps_run_the_app_gate_tests(self):
        with mock.patch.object(verify_fast, "changed_packages", return_value=["./internal/app"]):
            cmds = [" ".join(c) for c, _, _ in verify_fast.steps(".")]
        self.assertEqual(cmds[:5], [
            "gofmt -l cmd internal",
            "go vet ./...",
            "go test ./internal/archtest -count=1",
            "go test ./internal/eval -count=1",
            "go test ./internal/app -run ^TestGoldenEval$ -count=1",
        ])
        self.assertEqual(cmds[5:-1], self_test_cmds())
        self.assertEqual(cmds[-1], " ".join(verify_fast.APP_SMOKE))
        self.assertIn("TestDefaultSurfaceBudget", cmds[-1])
        self.assertNotIn("./internal/app -count=1", " ".join(cmds))

    def test_fast_steps_mix_app_and_other_packages(self):
        changed = ["./internal/app", "./internal/tools"]
        with mock.patch.object(verify_fast, "changed_packages", return_value=changed):
            cmds = [" ".join(c) for c, _, _ in verify_fast.steps(".")]
        self.assertEqual(cmds[-2], " ".join(verify_fast.APP_SMOKE))
        self.assertEqual(cmds[-1], "go test ./internal/tools -count=1")

    def test_fast_steps_without_changes(self):
        with mock.patch.object(verify_fast, "changed_packages", return_value=[]):
            cmds = [" ".join(c) for c, _, _ in verify_fast.steps(".")]
        self.assertEqual(len(cmds), len(verify_fast.GATE_CHECKS))
        self.assertIn("go test ./internal/app -run ^TestGoldenEval$ -count=1", cmds)
        self.assertFalse(any(c.startswith("go test ./internal/app -run ^TestDefaultSurfaceBudget") for c in cmds))
        self.assertIn("go test ./internal/eval -count=1", cmds)
        for cmd in self_test_cmds():
            self.assertIn(cmd, cmds)

    def test_gate_self_tests_cover_every_script_test(self):
        root = Path(verify_fast.ROOT)
        found = {p.relative_to(root).as_posix() for p in (root / "scripts").glob("test_*.py")
                 if p.name != "test_all.py"}
        found |= {p.relative_to(root).as_posix() for p in (root / "scripts" / "auto-pr").glob("test_*.py")}
        listed = {script for script, _ in verify_fast.SELF_TESTS}
        self.assertEqual(sorted(found - listed), [])
        self.assertEqual(sorted(listed - found), [])
        self.assertIn("scripts/test_verify.py", listed)
        for script in listed:
            self.assertTrue((root / script).is_file(), script)

    def test_full_steps_leave_the_suite_to_test_all(self):
        import test_all

        with mock.patch.object(verify_fast, "changed_packages", return_value=["./internal/app"]):
            todo = verify_full.steps(".")
        cmds = [(c, d) for c, d, _ in todo]
        self.assertEqual(cmds[0], (["gofmt", "-l", "cmd", "internal"], ""))
        # The whole suite is sharded by test_all, not run as one `go test ./...`.
        self.assertNotIn((["go", "test", "./...", "-count=1", "-timeout", "30m"], ""), cmds)
        with mock.patch.object(test_all, "list_app_tests", return_value=["TestA", "TestB", "TestC"]), \
                mock.patch.object(test_all, "other_packages", return_value=["yy/internal/tools"]):
            plan = test_all.plan(".", 2)
        names = [name for name, _, _ in plan]
        self.assertEqual(names, ["app shard 1", "app shard 2", "other packages", "mobile", "mobile build"])
        self.assertEqual(plan[0][1][0], "app.test.exe")
        self.assertIn("-test.v", plan[0][1])
        self.assertIn("-test.run", plan[0][1])
        self.assertEqual(plan[3][2], "mobile")


class RunTest(unittest.TestCase):
    def test_run_stops_at_first_failure(self):
        ok = [([sys.executable, "-c", "print('first')"], "", "first runs")]
        bad = [([sys.executable, "-c", "import sys; sys.exit(3)"], "", "second fails")]
        later = [([sys.executable, "-c", "raise SystemExit(9)"], "", "third never runs")]
        self.assertEqual(verify_fast.run(ok + bad + later, "verify_test"), 3)

    def test_run_passes_clean_plan(self):
        todo = [([sys.executable, "-c", "print('only')"], "", "only step")]
        self.assertEqual(verify_fast.run(todo, "verify_test"), 0)


if __name__ == "__main__":
    unittest.main()
