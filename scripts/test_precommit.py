#!/usr/bin/env python3
"""Tests for scripts/precommit.py: check logic, hook install/uninstall."""

import tempfile
import unittest
from pathlib import Path

import precommit


class RunChecksTest(unittest.TestCase):
    def test_clean_checks_pass(self):
        problems = precommit.run_checks(
            ".", gofmt_fn=lambda root: ([], ""), archtest_fn=lambda root: (True, "ok"),
        )
        self.assertEqual(problems, [])

    def test_gofmt_failure_names_files(self):
        problems = precommit.run_checks(
            ".", gofmt_fn=lambda root: (["internal/app/a.go"], ""), archtest_fn=lambda root: (True, "ok"),
        )
        self.assertEqual(len(problems), 1)
        self.assertIn("internal/app/a.go", problems[0])

    def test_gofmt_error_is_a_failure(self):
        problems = precommit.run_checks(
            ".", gofmt_fn=lambda root: (None, "gofmt not runnable"), archtest_fn=lambda root: (True, "ok"),
        )
        self.assertEqual(len(problems), 1)
        self.assertIn("gofmt not runnable", problems[0])

    def test_archtest_failure_reported(self):
        problems = precommit.run_checks(
            ".", gofmt_fn=lambda root: ([], ""), archtest_fn=lambda root: (False, "FAIL yy/internal/archtest"),
        )
        self.assertEqual(len(problems), 1)
        self.assertIn("FAIL yy/internal/archtest", problems[0])

    def test_skip_archtest_runs_only_gofmt(self):
        called = []
        problems = precommit.run_checks(
            ".", skip_archtest=True,
            gofmt_fn=lambda root: ([], ""),
            archtest_fn=lambda root: called.append(1) or (True, "ok"),
        )
        self.assertEqual(problems, [])
        self.assertEqual(called, [])


class HookInstallTest(unittest.TestCase):
    def test_install_writes_marked_hook_and_uninstall_removes_it(self):
        with tempfile.TemporaryDirectory() as tmp:
            ok, msg = precommit.install(tmp)
            self.assertTrue(ok, msg)
            hook = Path(tmp) / ".git" / "hooks" / "pre-commit"
            text = hook.read_text(encoding="utf-8")
            self.assertIn(precommit.MARKER, text)
            self.assertIn("scripts/precommit.py", text)
            ok, msg = precommit.uninstall(tmp)
            self.assertTrue(ok, msg)
            self.assertFalse(hook.exists())

    def test_install_refuses_foreign_hook_unless_forced(self):
        with tempfile.TemporaryDirectory() as tmp:
            hook = Path(tmp) / ".git" / "hooks" / "pre-commit"
            hook.parent.mkdir(parents=True)
            hook.write_text("#!/bin/sh\necho mine\n", encoding="utf-8")
            ok, msg = precommit.install(tmp)
            self.assertFalse(ok)
            self.assertIn("--force", msg)
            self.assertEqual(hook.read_text(encoding="utf-8"), "#!/bin/sh\necho mine\n")
            ok, msg = precommit.install(tmp, force=True)
            self.assertTrue(ok, msg)
            self.assertIn(precommit.MARKER, hook.read_text(encoding="utf-8"))

    def test_uninstall_leaves_foreign_hook(self):
        with tempfile.TemporaryDirectory() as tmp:
            hook = Path(tmp) / ".git" / "hooks" / "pre-commit"
            hook.parent.mkdir(parents=True)
            hook.write_text("#!/bin/sh\necho mine\n", encoding="utf-8")
            ok, msg = precommit.uninstall(tmp)
            self.assertFalse(ok)
            self.assertTrue(hook.exists())

    def test_uninstall_without_hook_is_ok(self):
        with tempfile.TemporaryDirectory() as tmp:
            ok, _ = precommit.uninstall(tmp)
            self.assertTrue(ok)

    def test_repo_gofmt_is_clean(self):
        files, err = precommit.gofmt_files(precommit.ROOT)
        self.assertEqual(err, "")
        self.assertEqual(files, [])


if __name__ == "__main__":
    unittest.main()
