#!/usr/bin/env python3
"""Unit tests for the auto-pr helpers: risk_tier.py, guard.py and gh.py."""

import contextlib
import http.server
import io
import json
import os
import sys
import tempfile
import threading
import unittest
from unittest import mock

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import gh  # noqa: E402
import guard  # noqa: E402
import risk_tier  # noqa: E402

SCRIPTS_DIR = os.path.normpath(os.path.join(os.path.dirname(os.path.abspath(__file__)), ".."))
sys.path.insert(0, SCRIPTS_DIR)
import check_action_pins  # noqa: E402


class RiskTierTest(unittest.TestCase):
    def test_tier_for_paths(self):
        self.assertEqual(risk_tier.tier_for(".github/workflows/ci.yml"), risk_tier.HIGH)
        self.assertEqual(risk_tier.tier_for("internal/policy/explain.go"), risk_tier.HIGH)
        self.assertEqual(risk_tier.tier_for("go.mod"), risk_tier.HIGH)
        self.assertEqual(risk_tier.tier_for("docs/2026-12-19-security.md"), risk_tier.LOW)
        self.assertEqual(risk_tier.tier_for("CHANGELOG.md"), risk_tier.LOW)
        self.assertEqual(risk_tier.tier_for("internal/app/chatsearch.go"), risk_tier.MEDIUM)
        self.assertEqual(risk_tier.tier_for("./internal/app/view.go"), risk_tier.MEDIUM)
        self.assertEqual(risk_tier.tier_for("internal\\policy\\explain.go"), risk_tier.HIGH)
        self.assertEqual(risk_tier.tier_for("go.mod.bak"), risk_tier.MEDIUM)

    def test_classify_highest_wins_and_empty_is_low(self):
        tier, rows = risk_tier.classify(["docs/a.md", "internal/app/view.go", "go.mod"])
        self.assertEqual(tier, risk_tier.HIGH)
        self.assertEqual(rows[0], ("docs/a.md", risk_tier.LOW))
        self.assertEqual(risk_tier.classify([])[0], risk_tier.LOW)

    def test_cli_gate_and_json(self):
        with contextlib.redirect_stdout(io.StringIO()):
            self.assertEqual(risk_tier.main(["--files", "docs/a.md", "--gate", "high"]), 0)
            self.assertEqual(risk_tier.main(["--files", "go.mod", "--gate", "high"]), 1)
            self.assertEqual(risk_tier.main(["--files", "internal/app/view.go", "--gate", "medium"]), 1)
        out = io.StringIO()
        with contextlib.redirect_stdout(out):
            self.assertEqual(risk_tier.main(["--files", "internal/app/view.go", "--json"]), 0)
        data = json.loads(out.getvalue())
        self.assertEqual(data["tier"], "medium")
        self.assertEqual(data["files"], [{"path": "internal/app/view.go", "tier": "medium"}])


class GuardTest(unittest.TestCase):
    def test_check_blocks_token_and_push_main(self):
        self.assertIn("token", guard.check("cat ~/.yy/github-token"))
        self.assertIn("push directly", guard.check("git push origin main"))
        self.assertIn("push directly", guard.check("git push github HEAD:master"))
        self.assertEqual(guard.check("git push github feature:refs/heads/feature"), "")
        self.assertEqual(guard.check("git status"), "")

    def test_check_merge_reads_branch_risk(self):
        with mock.patch.object(risk_tier, "git_changed_files", return_value=(["docs/a.md"], "github/main")):
            self.assertEqual(guard.check("gh pr merge 7 --squash"), "")
        with mock.patch.object(risk_tier, "git_changed_files", return_value=(["go.mod"], "github/main")):
            reason = guard.check("gh pr merge 7 --squash")
            self.assertIn("high-risk", reason)
            self.assertIn("go.mod", reason)
        with mock.patch.object(risk_tier, "git_changed_files", side_effect=RuntimeError("no main")):
            self.assertIn("a person must merge", guard.check("gh pr merge 7"))

    def test_command_of_prefers_tool_args(self):
        env = {"YY_TOOL": "bash", "YY_TOOL_ARGS": json.dumps({"command": "git status"}), "YY_BASH_COMMAND": "other"}
        with mock.patch.dict(os.environ, env, clear=True):
            self.assertEqual(guard.command_of(), "git status")
        with mock.patch.dict(os.environ, {"YY_TOOL": "read_file", "YY_TOOL_ARGS": "{}"}, clear=True):
            self.assertEqual(guard.command_of(), "")
        with mock.patch.dict(os.environ, {"YY_BASH_COMMAND": "git status"}, clear=True):
            self.assertEqual(guard.command_of(), "git status")

    def test_main_exit_codes(self):
        err = io.StringIO()
        with mock.patch.dict(os.environ, {"YY_BASH_COMMAND": "cat ~/.yy/github-token"}, clear=True):
            with contextlib.redirect_stderr(err):
                self.assertEqual(guard.main(), 1)
        self.assertIn("auto-pr guard:", err.getvalue())
        with mock.patch.dict(os.environ, {"YY_BASH_COMMAND": "git status"}, clear=True):
            self.assertEqual(guard.main(), 0)


class FakeGitHub(http.server.BaseHTTPRequestHandler):
    """A tiny GitHub stand-in: /fail returns 500 naming the token, /ok JSON."""

    seen_auth = []

    def log_message(self, *args):
        pass

    def do_GET(self):
        FakeGitHub.seen_auth.append(self.headers.get("Authorization"))
        if self.path.startswith("/fail"):
            body = json.dumps({"message": "bad token " + self.headers.get("Authorization", "").split()[-1]}).encode()
            self.send_response(500)
            self.send_header("Content-Type", "application/json")
            self.end_headers()
            self.wfile.write(body)
            return
        if self.path.startswith("/ok"):
            body = json.dumps({"hello": "world"}).encode()
        elif "page=2" in self.path:
            body = json.dumps([{"n": 2}]).encode()
        else:
            body = json.dumps([{"n": i} for i in range(100)]).encode()
        self.send_response(200)
        self.send_header("Content-Type", "application/json")
        self.end_headers()
        self.wfile.write(body)


class GhTest(unittest.TestCase):
    def setUp(self):
        self.server = http.server.HTTPServer(("127.0.0.1", 0), FakeGitHub)
        self.base = "http://127.0.0.1:%d" % self.server.server_address[1]
        self.thread = threading.Thread(target=self.server.serve_forever, daemon=True)
        self.thread.start()

    def tearDown(self):
        self.server.shutdown()
        self.server.server_close()

    def test_read_token_file_env_and_empty(self):
        with tempfile.TemporaryDirectory() as tmp:
            path = os.path.join(tmp, "tok")
            with open(path, "w", encoding="utf-8") as f:
                f.write("  file-token \n")
            self.assertEqual(gh.read_token(path), "file-token")
            with open(path, "w", encoding="utf-8") as f:
                f.write("\n")
            with self.assertRaises(SystemExit):
                gh.read_token(path)
            with mock.patch.dict(os.environ, {"GH_TOKEN": " env-token "}, clear=True):
                self.assertEqual(gh.read_token(), "env-token")
            with mock.patch.dict(os.environ, {}, clear=True):
                with mock.patch.object(gh.os.path, "expanduser", return_value=tmp):
                    with self.assertRaises(SystemExit):
                        gh.read_token()

    def test_resolve_repo_explicit_env_and_remote(self):
        self.assertEqual(gh.resolve_repo("a/b"), "a/b")
        with mock.patch.dict(os.environ, {"AUTOPR_REPO": "env/repo"}, clear=True):
            self.assertEqual(gh.resolve_repo(), "env/repo")
        remotes = (
            "origin https://gitee.com/x/y.git (fetch)\n"
            "github https://github.com/hg-hyy/y-y.git (fetch)\n"
            "github https://github.com/hg-hyy/y-y.git (push)\n"
        )
        proc = mock.Mock(stdout=remotes)
        with mock.patch.dict(os.environ, {}, clear=True), mock.patch.object(gh.subprocess, "run", return_value=proc):
            self.assertEqual(gh.resolve_repo(), "hg-hyy/y-y")
        with mock.patch.dict(os.environ, {}, clear=True), mock.patch.object(gh.subprocess, "run", return_value=mock.Mock(stdout="")):
            with self.assertRaises(SystemExit):
                gh.resolve_repo()

    def test_request_headers_success_and_token_redaction(self):
        client = gh.Client("secret-token", "o/r")
        self.assertEqual(client.get(self.base + "/ok"), {"hello": "world"})
        self.assertEqual(FakeGitHub.seen_auth[-1], "Bearer secret-token")
        with self.assertRaises(gh.ApiError) as ctx:
            client.get(self.base + "/fail")
        self.assertEqual(ctx.exception.status, 500)
        self.assertIn("HTTP 500", ctx.exception.message)
        self.assertNotIn("secret-token", ctx.exception.message)
        self.assertIn("***", ctx.exception.message)

    def test_paged_reads_until_short_page(self):
        client = gh.Client("t", "o/r")
        items = client.paged(self.base + "/list?x=1")
        self.assertEqual(len(items), 101)
        self.assertEqual(items[-1], {"n": 2})
        self.assertEqual(FakeGitHub.seen_auth[-1], "Bearer t")

    def test_body_arg(self):
        with tempfile.TemporaryDirectory() as tmp:
            path = os.path.join(tmp, "body.md")
            with open(path, "w", encoding="utf-8") as f:
                f.write("from file")
            args = mock.Mock(body_file=path, body="ignored")
            self.assertEqual(gh.body_arg(args), "from file")
        args = mock.Mock(body_file=None, body="inline")
        self.assertEqual(gh.body_arg(args), "inline")
        with self.assertRaises(SystemExit):
            gh.body_arg(mock.Mock(body_file=None, body=None))


class ActionPinsTest(unittest.TestCase):
    GOOD_SHA = "11d5960a326750d5838078e36cf38b85af677262"

    def write_wf(self, tmp, text):
        path = os.path.join(tmp, "sample.yml")
        with open(path, "w", encoding="utf-8") as f:
            f.write(text)
        return path

    def test_valid_sha_and_local_action_pass(self):
        text = (
            f"steps:\n  - uses: actions/checkout@{self.GOOD_SHA} # v4\n"
            "  - uses: ./.github/actions/local\n  # uses: actions/fake@v1\n"
        )
        pinned, errors = check_action_pins.scan_text(text, "ok.yml")
        self.assertEqual((pinned, errors), (2, []))

    def test_tag_short_sha_and_missing_ref_fail_with_line(self):
        with tempfile.TemporaryDirectory() as tmp:
            wf_dir = tmp
            self.write_wf(wf_dir, "steps:\n  - uses: actions/checkout@v4\n")
            with contextlib.redirect_stderr(io.StringIO()):
                self.assertEqual(check_action_pins.main(["--dir", wf_dir]), 1)
            with open(os.path.join(wf_dir, "sample.yml"), "w", encoding="utf-8") as f:
                f.write(f"steps:\n  - uses: actions/checkout@{self.GOOD_SHA[:39]}\n")
            with contextlib.redirect_stderr(io.StringIO()):
                self.assertEqual(check_action_pins.main(["--dir", wf_dir]), 1)
            with open(os.path.join(wf_dir, "sample.yml"), "w", encoding="utf-8") as f:
                f.write("steps:\n  - uses: actions/checkout\n")
            with contextlib.redirect_stderr(io.StringIO()):
                self.assertEqual(check_action_pins.main(["--dir", wf_dir]), 1)

    def test_cli_output_and_real_workflows(self):
        with tempfile.TemporaryDirectory() as tmp:
            self.write_wf(tmp, f"steps:\n  - uses: a/b@{self.GOOD_SHA}\n")
            out = io.StringIO()
            with contextlib.redirect_stdout(out):
                rc = check_action_pins.main(["--dir", tmp])
            self.assertEqual(rc, 0)
            self.assertIn("pinned 1", out.getvalue())
        repo_wf = os.path.normpath(os.path.join(SCRIPTS_DIR, "..", ".github", "workflows"))
        total, errors = check_action_pins.check_dir(repo_wf)
        self.assertEqual(errors, [])
        self.assertGreater(total, 0)


if __name__ == "__main__":
    unittest.main()
