#!/usr/bin/env python3
"""Unit tests for audit_slow_nodes.py: percentiles, journal aggregation,
audit aggregation and the markdown report."""

import contextlib
import io
import json
import os
import sys
import tempfile
import unittest

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import audit_slow_nodes  # noqa: E402


def write_jsonl(path, rows):
    os.makedirs(os.path.dirname(path), exist_ok=True)
    with open(path, "w", encoding="utf-8") as f:
        for r in rows:
            f.write(json.dumps(r) + "\n")


class PercentileTest(unittest.TestCase):
    def test_nearest_rank(self):
        vals = [400, 100, 300, 200]
        self.assertEqual(audit_slow_nodes.percentile(vals, 50), 200)
        self.assertEqual(audit_slow_nodes.percentile(vals, 95), 400)
        self.assertEqual(audit_slow_nodes.percentile(vals, 0), 100)
        self.assertEqual(audit_slow_nodes.percentile([50], 95), 50)
        self.assertEqual(audit_slow_nodes.percentile([], 50), 0)

    def test_parse_time_nanoseconds_and_zulu(self):
        t = audit_slow_nodes.parse_time("2026-12-27T10:00:01.123456789+08:00")
        self.assertIsNotNone(t)
        self.assertEqual(t.microsecond, 123456)
        self.assertEqual(audit_slow_nodes.parse_time("2026-12-27T10:00:01Z").utcoffset().total_seconds(), 0)
        self.assertIsNone(audit_slow_nodes.parse_time(""))
        self.assertIsNone(audit_slow_nodes.parse_time("not a time"))


class JournalSummaryTest(unittest.TestCase):
    def test_tool_model_and_turn_stats(self):
        with tempfile.TemporaryDirectory() as root:
            write_jsonl(os.path.join(root, "sess-1", "journal.jsonl"), [
                {"type": "tool", "turn": 1, "tool": "read_file", "duration_ms": 100, "text": "ok"},
                {"type": "tool", "turn": 1, "tool": "read_file", "duration_ms": 300, "failed": True, "call_id": "c2"},
                {"type": "tool", "turn": 2, "tool": "read_file", "text": "untimed"},
                {"type": "tool", "turn": 2, "tool": "bash", "duration_ms": 5000, "call_id": "c3", "text": "command"},
                {"type": "model", "turn": 1, "text": "api.example", "duration_ms": 2000},
                {"type": "model", "turn": 2, "text": "api.example", "duration_ms": 4000},
                {"type": "turn_stats", "turn": 1, "text": json.dumps({
                    "outcome": "done", "model": "m1", "elapsed_ms": 9000, "model_ms": 6000,
                    "tool_ms": 3000, "tools": 4})},
                {"type": "turn_stats", "turn": 2, "text": json.dumps({
                    "outcome": "timed_out", "model": "m1", "elapsed_ms": 20000, "model_ms": 10000,
                    "tool_ms": 5000, "tools": 1})},
            ])
            paths = audit_slow_nodes.session_journals(root)
            self.assertEqual(len(paths), 1)
            j = audit_slow_nodes.summarize_journals(paths)

        rf = j["tool"]["read_file"]
        self.assertEqual(rf["calls"], 3)
        self.assertEqual(rf["timed"], 2)
        self.assertEqual(rf["failed"], 1)
        self.assertEqual((rf["p50"], rf["p95"], rf["max"], rf["total"]), (100, 300, 300, 400))
        self.assertEqual(j["tool"]["bash"]["max"], 5000)
        m = j["model"]["api.example"]
        self.assertEqual((m["calls"], m["p50"], m["max"], m["total"]), (2, 2000, 4000, 6000))
        self.assertEqual(j["turns"]["count"], 2)
        self.assertEqual(j["turns"]["outcomes"], {"done": 1, "timed_out": 1})
        self.assertEqual((j["turns"]["model_ms"], j["turns"]["tool_ms"]), (16000, 8000))
        self.assertEqual(j["turns"]["elapsed_p50"], 9000)
        self.assertEqual(j["turns"]["elapsed_p95"], 20000)
        self.assertEqual([c["tool"] for c in j["slow_calls"]], ["bash", "read_file", "read_file"])
        self.assertEqual(j["turns"]["slowest"][0]["outcome"], "timed_out")

    def test_missing_journal_folder_is_empty(self):
        j = audit_slow_nodes.summarize_journals(audit_slow_nodes.session_journals("/no/such/dir"))
        self.assertEqual(j["tool"], {})
        self.assertEqual(j["model"], {})
        self.assertEqual(j["turns"]["count"], 0)


class AuditSummaryTest(unittest.TestCase):
    def test_counts_refusals_and_waits(self):
        entries = [
            {"seq": 1, "time": "2026-12-27T10:00:00.000000+08:00", "type": "tool", "session": "s1",
             "tool": "bash", "action": "invoked", "detail": "command: echo hi"},
            {"seq": 2, "time": "2026-12-27T10:00:02.000000+08:00", "type": "approval", "session": "s1",
             "tool": "bash", "action": "allowed", "detail": "bash echo hi"},
            {"seq": 3, "time": "2026-12-27T10:00:10.000000+08:00", "type": "tool", "session": "s1",
             "tool": "write_file", "action": "invoked", "detail": "write_file a.txt"},
            {"seq": 4, "time": "2026-12-27T10:00:11.000000+08:00", "type": "file", "session": "s1",
             "tool": "write_file", "action": "refused", "detail": "floor-yy-data"},
            {"seq": 5, "time": "2026-12-27T10:00:20.000000+08:00", "type": "tool", "session": "s1",
             "tool": "write_file", "action": "invoked", "detail": "write_file a.txt"},
            {"seq": 6, "time": "2026-12-27T10:00:21.000000+08:00", "type": "file", "session": "s1",
             "tool": "write_file", "action": "write", "detail": "a.txt"},
            {"seq": 7, "time": "2026-12-27T10:00:30.000000+08:00", "type": "tool", "session": "s2",
             "tool": "bash", "action": "invoked", "detail": "command: echo hi"},
            {"seq": 8, "time": "2026-12-27T10:00:31.000000+08:00", "type": "tool", "session": "s2",
             "tool": "bash", "action": "failed", "detail": "exit 1"},
            {"seq": 9, "time": "2026-12-27T10:00:40.000000+08:00", "type": "redline", "session": "s2",
             "tool": "bash", "action": "refused", "detail": "rm -rf /"},
            {"seq": 10, "time": "2026-12-27T10:00:50.000000+08:00", "type": "tool", "session": "s2",
             "tool": "read_file", "action": "invoked", "detail": "read_file b.txt"},
        ]
        a = audit_slow_nodes.summarize_audit(entries)
        self.assertEqual(a["entries"], 10)
        self.assertEqual(a["sessions"], 2)
        self.assertEqual(a["by_type"], {"tool": 6, "approval": 1, "file": 2, "redline": 1})
        bash = a["tools"]["bash"]
        self.assertEqual((bash["invoked"], bash["failed"], bash["refused"]), (2, 1, 1))
        self.assertEqual(bash["wait_n"], 2)
        self.assertEqual((bash["wait_p50"], bash["wait_p95"]), (1.0, 2.0))
        wf = a["tools"]["write_file"]
        self.assertEqual((wf["invoked"], wf["refused"]), (2, 1))
        self.assertEqual((wf["wait_p50"], wf["wait_p95"], wf["wait_n"]), (1.0, 1.0, 2))
        rf = a["tools"]["read_file"]
        self.assertEqual((rf["invoked"], rf["wait_n"]), (1, 0))
        self.assertEqual(a["labels"][0]["label"], "command: echo hi")
        self.assertEqual(a["labels"][0]["invoked"], 2)
        self.assertEqual([r["invoked"] for r in a["labels"] if r["tool"] == "write_file"], [2])


class RenderTest(unittest.TestCase):
    def test_report_sections_and_untimed_note(self):
        with tempfile.TemporaryDirectory() as root:
            write_jsonl(os.path.join(root, "sess-1", "journal.jsonl"), [
                {"type": "tool", "turn": 1, "tool": "bash", "duration_ms": 1200, "call_id": "c1",
                 "text": "command: echo hi"},
            ])
            journal = audit_slow_nodes.summarize_journals(audit_slow_nodes.session_journals(root))
        audit = audit_slow_nodes.summarize_audit([
            {"seq": 1, "time": "2026-12-27T10:00:00+08:00", "type": "tool", "session": "s1",
             "tool": "bash", "action": "invoked", "detail": "command: echo hi"},
            {"seq": 2, "time": "2026-12-27T10:00:01+08:00", "type": "approval", "session": "s1",
             "tool": "bash", "action": "allowed", "detail": "bash echo hi"},
        ])
        md = audit_slow_nodes.render_markdown(journal, audit, top=5)
        for want in [
            "# Slow node audit",
            "## Tools by call time (journals)",
            "| bash | 1 | 1 | 1.2s | 1.2s | 1.2s | 1.2s | 0 | 0.0% |",
            "## Model calls by host (journals)",
            "No model events in the journals.",
            "## Slowest tool calls (journals)",
            "command: echo hi",
            "## Turns (journals)",
            "No turn_stats events in the journals.",
            "## Tool invocations (audit)",
            "Wait is the audit-time gap",
            "## Most frequent invocations (audit)",
            "| bash | command: echo hi | 1 |",
        ]:
            self.assertIn(want, md)
        empty = audit_slow_nodes.render_markdown(
            audit_slow_nodes.summarize_journals([]),
            audit_slow_nodes.summarize_audit([]))
        self.assertIn("No timed tool calls recorded yet", empty)
        self.assertIn("No tool invocations in the audit trail.", empty)

    def test_main_writes_out_file_and_rejects_bad_top(self):
        with tempfile.TemporaryDirectory() as root:
            audit_path = os.path.join(root, "audit.jsonl")
            write_jsonl(audit_path, [
                {"seq": 1, "time": "2026-12-27T10:00:00+08:00", "type": "tool", "session": "s1",
                 "tool": "bash", "action": "invoked", "detail": "command: echo hi"},
            ])
            out_path = os.path.join(root, "report.md")
            buf = io.StringIO()
            with contextlib.redirect_stdout(buf):
                code = audit_slow_nodes.main([
                    "--audit", audit_path,
                    "--sessions", os.path.join(root, "sessions"),
                    "--out", out_path,
                ])
            self.assertEqual(code, 0)
            with open(out_path, encoding="utf-8") as f:
                self.assertEqual(f.read(), buf.getvalue())
            self.assertIn("command: echo hi", buf.getvalue())
            with contextlib.redirect_stderr(io.StringIO()):
                self.assertEqual(audit_slow_nodes.main(["--top", "0"]), 2)


if __name__ == "__main__":
    unittest.main()
