#!/usr/bin/env python3
"""Unit tests for frame_stats_check.py: line parsing, startup skipping,
budget verdicts, minimum frame counts and the CLI exit codes."""

import contextlib
import io
import os
import sys
import tempfile
import unittest

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import frame_stats_check  # noqa: E402


def frame_line(num, ms, path="paced", extra=""):
    return (
        f"2026/12/29 22:00:00 mygo: frame {num} took {ms:.1f} ms: animation 0.0, "
        f"layout 3.1 (12 measured, 0 arranged, 6 shaped), paint 2.0 (15 painted, 2 reused, 0 moved), "
        f"present 1.2 ({path}), other 0.4; 2 bindings ran since the frame before; "
        f"meanwhile the process made 40 allocations, 12.0 KB, 1 text layouts; no GC{extra}"
    )


class ParseTest(unittest.TestCase):
    def test_parses_frame_parts_and_path(self):
        frames = frame_stats_check.parse_frames(
            "booting...\n" + frame_line(7, 12.3) + "\nnot a frame line\n"
            + frame_line(8, 4.0, path="paced, uncapped", extra="")
        )
        self.assertEqual(len(frames), 2)
        f = frames[0]
        self.assertEqual(f["frame"], 7)
        self.assertEqual(f["ms"], 12.3)
        self.assertEqual(f["path"], "paced")
        self.assertEqual(f["parts"], {"animation": 0.0, "layout": 3.1, "paint": 2.0, "present": 1.2, "other": 0.4})
        self.assertEqual(frames[1]["path"], "uncapped")

    def test_ignores_lines_without_frame_prefix(self):
        self.assertEqual(frame_stats_check.parse_frames("mygo: frame took long\nframe 3 took 9.0 ms\n"), [])

    def test_percentile_nearest_rank(self):
        self.assertEqual(frame_stats_check.percentile([9, 1, 5, 3], 50), 3)
        self.assertEqual(frame_stats_check.percentile([9, 1, 5, 3], 95), 9)
        self.assertEqual(frame_stats_check.percentile([2], 50), 2)


class EvaluateTest(unittest.TestCase):
    def test_pass_under_budget(self):
        frames = frame_stats_check.parse_frames("\n".join(
            [frame_line(1, 26.0), frame_line(2, 3.0), frame_line(3, 8.0)]))
        code, report = frame_stats_check.evaluate(frames)
        self.assertEqual(code, 0, report)
        self.assertIn("2 frames checked", report)
        self.assertIn("1 startup frames skipped", report)
        self.assertIn("frame_stats_check: ok", report)

    def test_fail_over_budget(self):
        frames = frame_stats_check.parse_frames("\n".join(
            [frame_line(1, 20.0), frame_line(2, 4.0), frame_line(3, 9.5)]))
        code, report = frame_stats_check.evaluate(frames)
        self.assertEqual(code, 1, report)
        self.assertIn("frame 3: 9.50 ms", report)
        self.assertIn("layout 3.1", report)
        self.assertIn("over budget 1", report)
        self.assertIn("frame_stats_check: FAIL", report)

    def test_skip_first_exempts_startup(self):
        frames = frame_stats_check.parse_frames(frame_line(1, 26.5) + "\n" + frame_line(2, 3.0))
        code, report = frame_stats_check.evaluate(frames, skip_first=1)
        self.assertEqual(code, 0, report)
        code, report = frame_stats_check.evaluate(frames, skip_first=0)
        self.assertEqual(code, 1, report)
        self.assertIn("frame 1: 26.50 ms", report)

    def test_budget_is_strictly_greater(self):
        frames = frame_stats_check.parse_frames(frame_line(1, 3.0) + "\n" + frame_line(2, 8.333))
        code, report = frame_stats_check.evaluate(frames, budget_ms=8.333)
        self.assertEqual(code, 0, report)

    def test_not_enough_frames_fails(self):
        frames = frame_stats_check.parse_frames(frame_line(1, 2.0))
        code, report = frame_stats_check.evaluate(frames, min_frames=10)
        self.assertEqual(code, 2)
        self.assertIn("want at least 10", report)

    def test_nothing_left_after_skip_fails(self):
        frames = frame_stats_check.parse_frames(frame_line(1, 2.0))
        code, report = frame_stats_check.evaluate(frames, skip_first=1)
        self.assertEqual(code, 2)
        self.assertIn("leaves none to check", report)


class CLITest(unittest.TestCase):
    def test_file_pass_and_fail(self):
        with tempfile.TemporaryDirectory() as d:
            ok = os.path.join(d, "ok.log")
            with open(ok, "w", encoding="utf-8") as f:
                f.write(frame_line(1, 26.5) + "\n" + frame_line(2, 4.2) + "\n")
            buf = io.StringIO()
            with contextlib.redirect_stdout(buf):
                code = frame_stats_check.main([ok])
            self.assertEqual(code, 0)
            self.assertIn("ok", buf.getvalue())

            bad = os.path.join(d, "bad.log")
            with open(bad, "w", encoding="utf-8") as f:
                f.write(frame_line(1, 26.5) + "\n" + frame_line(2, 9.9) + "\n")
            buf = io.StringIO()
            with contextlib.redirect_stdout(buf):
                code = frame_stats_check.main([bad])
            self.assertEqual(code, 1)
            self.assertIn("FAIL", buf.getvalue())

    def test_missing_file(self):
        buf = io.StringIO()
        with contextlib.redirect_stderr(buf):
            code = frame_stats_check.main(["/nonexistent/frame.log"])
        self.assertEqual(code, 2)
        self.assertIn("no such log file", buf.getvalue())


if __name__ == "__main__":
    unittest.main()
