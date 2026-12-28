#!/usr/bin/env python3
"""Unit tests for mutation_probe.py: mutant generation, classification,
scoring and the threshold exit codes."""

import os
import sys
import tempfile
import unittest

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import mutation_probe  # noqa: E402


class MutantGenerationTest(unittest.TestCase):
    def test_line_mutants_skip_strings_and_comments(self):
        line = 'if a == b && s != "x == y" { // c || d\n'
        got = [(col, length, repl) for col, length, repl, _ in mutation_probe.line_mutants(line)]
        self.assertEqual(got, [
            (5, 2, "!="),
            (10, 2, "||"),
            (15, 2, "=="),
        ])

    def test_line_mutants_flip_comparisons_and_booleans(self):
        line = "if x >= 1 && ok || done == false { return y < 2 }"
        got = [repl for _, _, repl, _ in mutation_probe.line_mutants(line)]
        self.assertEqual(got, [">", "||", "&&", "!=", "true", "<="])

    def test_line_mutants_leave_channel_and_shift_ops(self):
        line = "ch <- x; y := a >> 1; z := w << 2"
        got = [repl for _, _, repl, _ in mutation_probe.line_mutants(line)]
        self.assertEqual(got, [])

    def test_generate_mutants_only_touches_package_sources(self):
        with tempfile.TemporaryDirectory() as root:
            pkg = os.path.join(root, "internal", "demo")
            os.makedirs(pkg)
            with open(os.path.join(pkg, "demo.go"), "w", encoding="utf-8") as f:
                f.write("package demo\n\n// a == b\nfunc F(a, b int) bool {\n\tif a == b {\n\t\treturn true\n\t}\n\treturn false\n}\n")
            with open(os.path.join(pkg, "demo_test.go"), "w", encoding="utf-8") as f:
                f.write("package demo\n\nfunc TestF(t *testing.T) { if F(1, 1) == false { t.Fail() } }\n")
            mutants = mutation_probe.generate_mutants(root, "internal/demo")
            self.assertEqual([(m["line"], m["op"]) for m in mutants], [
                (5, "== -> !="),
                (6, "true -> false"),
                (8, "false -> true"),
            ])
            self.assertTrue(all(m["file"] == "internal/demo/demo.go" for m in mutants))

    def test_apply_mutant_changes_one_span(self):
        source = "a := 1\nif a == 2 {\n}\n"
        mutant = {"index": 1, "start": 5, "length": 2, "after": "!="}
        self.assertEqual(mutation_probe.apply_mutant(source, mutant),
                         "a := 1\nif a != 2 {\n}\n")


class ClassifyTest(unittest.TestCase):
    def test_zero_exit_is_survived(self):
        self.assertEqual(mutation_probe.classify(0, "ok yy/internal/dsv"), "survived")

    def test_failing_test_is_killed(self):
        self.assertEqual(mutation_probe.classify(1, "--- FAIL: TestParse\nFAIL\tyy/internal/dsv"), "killed")

    def test_compile_error_is_invalid(self):
        self.assertEqual(mutation_probe.classify(1, "# yy/internal/dsv\n./x.go:3:2: undefined: foo\nFAIL\tyy/internal/dsv [build failed]"), "invalid")


class ScoreAndExitTest(unittest.TestCase):
    def test_summarize_counts_and_percent(self):
        results = [
            {"status": "killed"}, {"status": "killed"}, {"status": "killed"},
            {"status": "survived"}, {"status": "invalid"}, {"status": "skipped"},
        ]
        counts, pct = mutation_probe.summarize(results)
        self.assertEqual(counts, {"killed": 3, "survived": 1, "invalid": 1, "skipped": 1})
        self.assertAlmostEqual(pct, 75.0)

    def test_empty_run_scores_zero(self):
        counts, pct = mutation_probe.summarize([])
        self.assertEqual(counts, {"killed": 0, "survived": 0, "invalid": 0, "skipped": 0})
        self.assertEqual(pct, 0.0)

    def test_verdict_uses_threshold(self):
        self.assertEqual(mutation_probe.verdict(70.0, 70.0), 0)
        self.assertEqual(mutation_probe.verdict(69.9, 70.0), 1)
        self.assertEqual(mutation_probe.verdict(100.0, 70.0), 0)

    def test_verdict_fails_incomplete_or_empty_runs(self):
        # A partial run that skipped most mutants must never pass, even at 100%.
        skipped = {"killed": 1, "survived": 0, "invalid": 0, "skipped": 171}
        self.assertEqual(mutation_probe.verdict(100.0, 45.0, skipped), 1)
        lines = []
        result = {"package": "internal/dsv", "counts": skipped, "score": 100.0}
        self.assertEqual(mutation_probe.report(result, 45.0, log=lines.append), 1)
        self.assertIn("FAIL (incomplete: 171 skipped)", lines[0])
        empty = {"killed": 0, "survived": 0, "invalid": 0, "skipped": 0}
        self.assertEqual(mutation_probe.verdict(100.0, 45.0, empty), 1)
        self.assertEqual(
            mutation_probe.report({"package": "internal/xlsx", "counts": empty, "score": 100.0},
                                  45.0, log=lambda _: None),
            1,
        )
        complete = {"killed": 2, "survived": 2, "invalid": 0, "skipped": 0}
        self.assertEqual(mutation_probe.verdict(50.0, 45.0, complete), 0)
        self.assertEqual(mutation_probe.verdict(40.0, 45.0, complete), 1)

    def test_probe_package_with_fake_runner(self):
        with tempfile.TemporaryDirectory() as root:
            pkg = os.path.join(root, "internal", "demo")
            os.makedirs(pkg)
            with open(os.path.join(pkg, "demo.go"), "w", encoding="utf-8") as f:
                f.write("package demo\n\nfunc F(a, b int) bool {\n\tif a == b && a > 0 {\n\t\treturn true\n\t}\n\treturn false\n}\n")

            def runner(cmd, timeout):
                # Kill the first mutant, let the others survive.
                self.assertIn("-overlay", cmd)
                if not runner.seen:
                    runner.seen = True
                    return 1, "--- FAIL: TestF\nFAIL\tyy/internal/demo"
                return 0, "ok\tyy/internal/demo"

            runner.seen = False
            result = mutation_probe.probe_package("internal/demo", root=root, runner=runner, log=lambda _: None)
            self.assertEqual(result["counts"]["killed"], 1)
            self.assertEqual(result["counts"]["survived"], len(result["mutants"]) - 1)
            self.assertLess(result["score"], 70.0)
            self.assertEqual(mutation_probe.report(result, 70.0, log=lambda _: None), 1)
            self.assertEqual(mutation_probe.report(result, 0.0, log=lambda _: None), 0)

    def test_main_rejects_bad_input(self):
        self.assertEqual(mutation_probe.main(["--threshold", "0"], log=lambda _: None), 2)
        self.assertEqual(mutation_probe.main(["--threshold", "150"], log=lambda _: None), 2)
        self.assertEqual(mutation_probe.main(["internal/does-not-exist"], log=lambda _: None), 2)
        self.assertEqual(mutation_probe.main(["--time-budget", "0"], log=lambda _: None), 2)


if __name__ == "__main__":
    unittest.main()
