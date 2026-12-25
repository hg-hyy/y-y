#!/usr/bin/env python3
"""Tests for coverage_ratchet.py: the gate must fail on a missing package."""

import contextlib
import io
import json
import os
import sys
import tempfile
import unittest
from unittest import mock

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import coverage_ratchet  # noqa: E402


def profile_lines(blocks):
    """Build coverprofile text from {pkg: [(stmts, count), ...]}."""
    out = ["mode: set"]
    for pkg, rows in blocks.items():
        for i, (stmts, count) in enumerate(rows):
            path = pkg + "/file%d.go" % i
            out.append("%s:1.1,2.1 %d %d" % (path, stmts, count))
    return "\n".join(out) + "\n"


class RatchetTest(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.addCleanup(self.tmp.cleanup)
        self.baseline = os.path.join(self.tmp.name, "baseline.json")
        self.profile = os.path.join(self.tmp.name, "coverage.txt")

    def write(self, path, text):
        with open(path, "w", encoding="utf-8", newline="\n") as f:
            f.write(text)

    def run_main(self, baseline, blocks):
        self.write(self.baseline, json.dumps(baseline))
        if blocks is not None:
            self.write(self.profile, profile_lines(blocks))
        out, err = io.StringIO(), io.StringIO()
        with mock.patch.object(coverage_ratchet, "BASELINE", self.baseline), \
                contextlib.redirect_stdout(out), contextlib.redirect_stderr(err):
            code = coverage_ratchet.main([self.profile])
        return code, out.getvalue(), err.getvalue()

    def test_complete_profile_passes(self):
        code, out, err = self.run_main(
            {"yy/internal/a": 80.0, "yy/internal/b": 50.0},
            {"yy/internal/a": [(8, 1), (2, 0)], "yy/internal/b": [(1, 1), (1, 0)]},
        )
        self.assertEqual(code, 0, err)
        self.assertIn("coverage ratchet ok (2 packages)", out)

    def test_missing_package_fails(self):
        code, out, err = self.run_main(
            {"yy/internal/a": 80.0, "yy/internal/b": 50.0},
            {"yy/internal/a": [(10, 1)]},
        )
        self.assertEqual(code, 1)
        self.assertIn("missing yy/internal/b", out)
        self.assertIn("yy/internal/b", err)
        self.assertIn("missing from the profile", err)

    def test_allowed_missing_package_is_absent_not_failed(self):
        self.assertIn("yy/cmd/yy", coverage_ratchet.MISSING_ALLOWED)
        code, out, err = self.run_main(
            {"yy/cmd/yy": 0.0, "yy/internal/a": 80.0},
            {"yy/internal/a": [(10, 1)]},
        )
        self.assertEqual(code, 0, err)
        self.assertIn("absent yy/cmd/yy", out)
        self.assertIn("ok (1 packages)", out)

    def test_drop_fails(self):
        code, out, err = self.run_main(
            {"yy/internal/a": 80.0},
            {"yy/internal/a": [(7, 1), (3, 0)]},
        )
        self.assertEqual(code, 1)
        self.assertIn("DROP", out)
        self.assertIn("coverage dropped", err)

    def test_within_tolerance_passes(self):
        code, out, err = self.run_main(
            {"yy/internal/a": 80.0},
            {"yy/internal/a": [(80, 1), (20, 0)]},
        )
        self.assertEqual(code, 0, err)

    def test_unknown_package_is_ignored(self):
        code, out, err = self.run_main(
            {"yy/internal/a": 80.0},
            {"yy/internal/a": [(10, 1)], "yy/internal/new": [(1, 0)]},
        )
        self.assertEqual(code, 0, err)
        self.assertNotIn("yy/internal/new", out)

    def test_bad_input_exits_2(self):
        self.write(self.baseline, json.dumps({"yy/internal/a": 80.0}))
        with mock.patch.object(coverage_ratchet, "BASELINE", self.baseline), \
                contextlib.redirect_stdout(io.StringIO()), contextlib.redirect_stderr(io.StringIO()):
            self.assertEqual(coverage_ratchet.main([os.path.join(self.tmp.name, "nope.txt")]), 2)
            self.write(self.profile, "mode: set\n")
            self.assertEqual(coverage_ratchet.main([self.profile]), 2)

    def test_update_keeps_allowed_package_floor(self):
        self.write(self.baseline, json.dumps({"yy/cmd/yy": 0.0, "yy/internal/a": 80.0}))
        self.write(self.profile, profile_lines({"yy/internal/a": [(10, 1)]}))
        with mock.patch.object(coverage_ratchet, "BASELINE", self.baseline), \
                contextlib.redirect_stdout(io.StringIO()), contextlib.redirect_stderr(io.StringIO()):
            self.assertEqual(coverage_ratchet.main([self.profile, "--update"]), 0)
        with open(self.baseline, "r", encoding="utf-8") as f:
            got = json.load(f)
        self.assertEqual(got, {"yy/cmd/yy": 0.0, "yy/internal/a": 100.0})

    def test_parse_profile_groups_windows_and_unix_separators(self):
        self.write(self.profile, "mode: set\nyy\\internal\\a\\x.go:1.1,2.1 3 1\nyy/internal/a/y.go:1.1,2.1 2 0\n")
        stats = coverage_ratchet.parse_profile(self.profile)
        self.assertEqual(stats, {"yy/internal/a": (3, 5)})


if __name__ == "__main__":
    unittest.main()
