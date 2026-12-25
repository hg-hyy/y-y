#!/usr/bin/env python3
"""Unit tests for flaky_rerun.py."""

import contextlib
import io
import os
import sys
import unittest

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import flaky_rerun  # noqa: E402


class FlakyRerunTest(unittest.TestCase):
    def run_cli(self, args):
        out, err = io.StringIO(), io.StringIO()
        with contextlib.redirect_stdout(out), contextlib.redirect_stderr(err):
            code = flaky_rerun.main(args)
        return code, out.getvalue(), err.getvalue()

    def test_first_fail_rerun_pass_marks_flaky(self):
        code, out, _ = self.run_cli(["--first-exit", "1", "--rerun-exit", "0"])
        self.assertEqual(code, 0)
        self.assertIn("FLAKY", out)
        self.assertIn("stays red", out)

    def test_both_fail_marks_still_failing_with_codes(self):
        code, out, _ = self.run_cli(["--first-exit", "1", "--rerun-exit", "2"])
        self.assertEqual(code, 0)
        self.assertIn("STILL FAILING", out)
        self.assertIn("exit 2", out)

    def test_first_pass_branch_and_bad_args(self):
        code, out, _ = self.run_cli(["--first-exit", "0", "--rerun-exit", "0"])
        self.assertEqual(code, 0)
        self.assertIn("PASSED", out)
        with self.assertRaises(SystemExit) as ctx:
            with contextlib.redirect_stderr(io.StringIO()):
                flaky_rerun.main(["--first-exit", "1"])
        self.assertNotEqual(ctx.exception.code, 0)


if __name__ == "__main__":
    unittest.main()
