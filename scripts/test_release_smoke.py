#!/usr/bin/env python3
"""Unit tests for release_smoke.py: the fixtures, the three checks, the
summary and the exit codes."""

import os
import sys
import tempfile
import unittest
import zipfile

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import release_smoke  # noqa: E402


class FixtureTest(unittest.TestCase):
    def test_xlsx_fixture_has_workbook_rels_and_inline_cells(self):
        with tempfile.TemporaryDirectory() as d:
            path = release_smoke.build_xlsx(os.path.join(d, "sample.xlsx"))
            with zipfile.ZipFile(path) as z:
                names = set(z.namelist())
                self.assertEqual(names, {"xl/workbook.xml", "xl/_rels/workbook.xml.rels", "xl/worksheets/sheet1.xml"})
                sheet = z.read("xl/worksheets/sheet1.xml").decode("utf-8")
                for cell in ("name", "value", "alpha", "1", "beta", "2"):
                    self.assertIn(">%s<" % cell, sheet)
                self.assertIn('t="inlineStr"', sheet)
                self.assertIn('r:id="rId1"', z.read("xl/workbook.xml").decode("utf-8"))

    def test_csv_fixture_has_header_and_two_rows(self):
        with tempfile.TemporaryDirectory() as d:
            csv_path, xlsx_path = release_smoke.write_fixtures(d)
            with open(csv_path, encoding="utf-8") as f:
                self.assertEqual(f.read(), "name,value\nalpha,1\nbeta,2\n")
            self.assertTrue(os.path.isfile(xlsx_path))


class StepsTest(unittest.TestCase):
    def test_all_three_checks_pass(self):
        calls = []

        def runner(cmd, timeout):
            calls.append(cmd)
            if cmd[1:] == ["--version"]:
                return 0, "yy v1.2.3\n"
            return 0, "PASS csv table: sample.csv opened read-write (2 rows)\nPASS xlsx preview: sample.xlsx previewed read-only (1 sheet)\nsmoke: ok (2 checks)\n"

        results, log = release_smoke.smoke_steps("yy.exe", runner=runner)
        self.assertEqual([r["name"] for r in results],
                         ["start yy.exe", "open CSV table", "open xlsx read-only preview"])
        self.assertTrue(all(r["ok"] for r in results))
        passed, failed, lines = release_smoke.summarize(results)
        self.assertEqual((passed, failed), (3, 0))
        self.assertEqual(lines[-1], "release smoke: ok (3 checks)")
        self.assertIn("PASS open xlsx read-only preview", log)
        self.assertEqual(len(calls), 2)

    def test_failed_start_fails_the_run(self):
        def runner(cmd, timeout):
            if cmd[1:] == ["--version"]:
                return 1, "crash: panic: boom\n"
            return 0, "PASS csv table: x\nPASS xlsx preview: y\nsmoke: ok (2 checks)\n"

        results, _ = release_smoke.smoke_steps("yy.exe", runner=runner)
        self.assertFalse(results[0]["ok"])
        passed, failed, lines = release_smoke.summarize(results)
        self.assertEqual((passed, failed), (2, 1))
        self.assertEqual(lines[-1], "release smoke: failed (1 of 3 checks)")

    def test_failed_smoke_command_fails_csv_and_xlsx(self):
        def runner(cmd, timeout):
            if cmd[1:] == ["--version"]:
                return 0, "yy v1\n"
            return 1, "PASS csv table: x\nFAIL xlsx preview: broken\nsmoke: failed (1 of 2 checks)\n"

        results, _ = release_smoke.smoke_steps("yy.exe", runner=runner)
        self.assertTrue(results[0]["ok"])
        self.assertTrue(results[1]["ok"])
        self.assertFalse(results[2]["ok"])
        self.assertIn("xlsx preview", results[2]["detail"])


class MainTest(unittest.TestCase):
    def test_missing_exe_is_bad_input(self):
        with tempfile.TemporaryDirectory() as d:
            code = release_smoke.main(["--exe", os.path.join(d, "nope.exe"), "--log", os.path.join(d, "log.txt")],
                                      log_out=lambda _: None)
            self.assertEqual(code, 2)

    def test_failing_check_exits_one_and_writes_log(self):
        with tempfile.TemporaryDirectory() as d:
            exe = os.path.join(d, "yy.exe")
            with open(exe, "wb") as f:
                f.write(b"stub")
            log = os.path.join(d, "smoke.log")

            def runner(cmd, timeout):
                if cmd[1:] == ["--version"]:
                    return 0, "yy v1\n"
                return 0, "PASS csv table: x\nFAIL xlsx preview: broken\nsmoke: failed (1 of 2 checks)\n"

            out = []
            code = release_smoke.main(["--exe", exe, "--log", log], runner=runner, log_out=out.append)
            self.assertEqual(code, 1)
            self.assertTrue(any("FAIL open xlsx read-only preview" in line for line in out))
            self.assertTrue(os.path.isfile(log))
            with open(log, encoding="utf-8") as f:
                text = f.read()
            self.assertIn("release smoke: failed (1 of 3 checks)", text)
            self.assertIn("FAIL xlsx preview: broken", text)


if __name__ == "__main__":
    unittest.main()
