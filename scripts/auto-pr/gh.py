#!/usr/bin/env python3
"""Minimal GitHub REST helper for the auto-pr workflow (stdlib only).

Token: --token-file, then GH_TOKEN / GITHUB_TOKEN / AUTOPR_TOKEN, then
~/.yy/github-token. yy scrubs credential-looking environment variables from
shell commands, so inside yy the token file is the reliable place; keep it
readable only by you and use a fine-grained token limited to this repository
(contents, pull requests and issues: read and write).

Repository: --repo owner/name, then AUTOPR_REPO, then the git remote named
"github" (or the first remote pointing at github.com).

Commands:
  whoami
  issue list [--state open|closed|all] [--label L] [--limit N]
  issue show NUMBER
  issue create --title T (--body B | --body-file F) [--label L ...]
  issue comment NUMBER (--body B | --body-file F)
  issue close NUMBER [--comment C]
  pr create --title T --head BRANCH [--base main] (--body B | --body-file F) [--draft]
  pr view NUMBER
  pr files NUMBER
  pr checks NUMBER [--wait SECONDS]
  pr logs NUMBER [--tail N] [--all]
  pr merge NUMBER [--method squash|merge|rebase] [--allow-high]

pr merge refuses a PR that touches high-risk paths (see risk_tier.py) or
whose checks are not green, so the rule does not depend on the caller.
"""

import argparse
import json
import os
import re
import shutil
import subprocess
import sys
import time
import urllib.error
import urllib.parse
import urllib.request

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import risk_tier  # noqa: E402

API = "https://api.github.com"
UA = "yy-auto-pr"


class ApiError(RuntimeError):
    def __init__(self, status, message):
        super().__init__(message)
        self.status = status
        self.message = message


def read_token(path=None):
    if path:
        with open(os.path.expanduser(path), "r", encoding="utf-8") as f:
            token = f.read().strip()
        if token:
            return token
        raise SystemExit("gh: the token file is empty: " + path)
    for name in ("GH_TOKEN", "GITHUB_TOKEN", "AUTOPR_TOKEN"):
        token = os.environ.get(name, "").strip()
        if token:
            return token
    home = os.path.expanduser("~")
    for candidate in (os.path.join(home, ".yy", "github-token"), os.path.join(home, ".github-token")):
        if os.path.isfile(candidate):
            with open(candidate, "r", encoding="utf-8") as f:
                token = f.read().strip()
            if token:
                return token
    raise SystemExit(
        "gh: no GitHub token found. Set GH_TOKEN or write a fine-grained token to ~/.yy/github-token "
        "(the file is read inside yy because credential environment variables are scrubbed)."
    )


def resolve_repo(explicit=None):
    if explicit:
        return explicit
    if os.environ.get("AUTOPR_REPO", "").strip():
        return os.environ["AUTOPR_REPO"].strip()
    try:
        out = subprocess.run(
            ["git", "remote", "-v"],
            stdout=subprocess.PIPE,
            stderr=subprocess.PIPE,
            text=True,
            encoding="utf-8",
            errors="replace",
            timeout=15,
        ).stdout
    except Exception:
        out = ""
    remotes = []
    for line in out.splitlines():
        parts = line.split()
        if len(parts) >= 2 and "(fetch)" in line:
            remotes.append((parts[0], parts[1]))
    ordered = [r for r in remotes if r[0] == "github"] + [r for r in remotes if r[0] != "github"]
    for _, url in ordered:
        m = re.search(r"github\.com[:/]([^/\s]+)/([^/\s]+?)(?:\.git)?$", url)
        if m:
            return m.group(1) + "/" + m.group(2)
    raise SystemExit("gh: no GitHub remote found; pass --repo owner/name or set AUTOPR_REPO")


class _NoRedirect(urllib.request.HTTPRedirectHandler):
    """Return the redirect as an error so its Location can be read."""

    def redirect_request(self, req, fp, code, msg, headers, newurl):
        return None


def _no_redirect_opener():
    return urllib.request.build_opener(_NoRedirect())


def _fetch_signed(url):
    """Download a signed storage URL; fall back to curl when urllib's TLS fails."""
    try:
        with urllib.request.urlopen(url, timeout=90) as resp:
            return resp.read().decode("utf-8", "replace")
    except Exception as first:
        curl = shutil.which("curl")
        if not curl:
            raise ApiError(0, "could not download the job log (%s) and curl is not installed" % first)
        proc = subprocess.run(
            [curl, "-sSL", "--max-time", "90", url],
            stdout=subprocess.PIPE,
            stderr=subprocess.PIPE,
            text=True,
            encoding="utf-8",
            errors="replace",
        )
        if proc.returncode != 0:
            raise ApiError(0, "could not download the job log: %s" % (proc.stderr.strip() or first))
        return proc.stdout


class Client:
    def __init__(self, token, repo):
        self.token = token
        self.repo = repo

    def _open(self, req, timeout=60):
        """urlopen with two retries on a dropped TLS connection."""
        last = None
        for attempt in range(3):
            try:
                return urllib.request.urlopen(req, timeout=timeout)
            except urllib.error.HTTPError:
                raise
            except (urllib.error.URLError, OSError) as err:
                last = err
                if attempt < 2:
                    time.sleep(1 + attempt)
        raise last

    def request(self, method, path, body=None):
        url = path if path.startswith("http") else API + path
        data = None
        headers = {
            "Accept": "application/vnd.github+json",
            "Authorization": "Bearer " + self.token,
            "X-GitHub-Api-Version": "2022-11-28",
            "User-Agent": UA,
        }
        if body is not None:
            data = json.dumps(body).encode("utf-8")
            headers["Content-Type"] = "application/json"
        req = urllib.request.Request(url, data=data, headers=headers, method=method)
        try:
            with self._open(req, timeout=60) as resp:
                raw = resp.read().decode("utf-8", "replace")
                return json.loads(raw) if raw.strip() else None
        except urllib.error.HTTPError as err:
            raw = err.read().decode("utf-8", "replace")
            try:
                parsed = json.loads(raw)
                message = parsed.get("message", raw)
                errors = parsed.get("errors")
                if errors:
                    message += " (" + json.dumps(errors) + ")"
            except Exception:
                message = raw or err.reason
            message = str(message).replace(self.token, "***")
            raise ApiError(err.code, "%s %s: HTTP %d: %s" % (method, path, err.code, message))
        except (urllib.error.URLError, OSError) as err:
            raise ApiError(0, "%s %s: %s" % (method, path, err))

    def get(self, path):
        return self.request("GET", path)

    def post(self, path, body):
        return self.request("POST", path, body)

    def put(self, path, body):
        return self.request("PUT", path, body)

    def patch(self, path, body):
        return self.request("PATCH", path, body)

    def paged(self, path):
        items = []
        sep = "&" if "?" in path else "?"
        page = 1
        while True:
            chunk = self.get(path + "%spage=%d&per_page=100" % (sep, page))
            if not chunk:
                break
            items.extend(chunk)
            if len(chunk) < 100:
                break
            page += 1
            if page > 30:
                break
        return items

    # --- issues ---------------------------------------------------------

    def issue_list(self, state="open", label=None, limit=20):
        path = "/repos/%s/issues?state=%s&per_page=%d" % (self.repo, state, limit)
        if label:
            path += "&labels=" + urllib.parse.quote(label)
        items = self.get(path)
        # The issues endpoint also returns pull requests; keep real issues.
        return [i for i in items if "pull_request" not in i]

    def issue_show(self, number):
        return self.get("/repos/%s/issues/%d" % (self.repo, number))

    def issue_create(self, title, body, labels):
        payload = {"title": title, "body": body}
        if labels:
            payload["labels"] = labels
        return self.post("/repos/%s/issues" % self.repo, payload)

    def issue_comment(self, number, body):
        return self.post("/repos/%s/issues/%d/comments" % (self.repo, number), {"body": body})

    # --- pull requests --------------------------------------------------

    def pr_create(self, title, head, base, body, draft=False):
        return self.post(
            "/repos/%s/pulls" % self.repo,
            {"title": title, "head": head, "base": base, "body": body, "draft": draft},
        )

    def pr_view(self, number):
        return self.get("/repos/%s/pulls/%d" % (self.repo, number))

    def pr_files(self, number):
        return self.paged("/repos/%s/pulls/%d/files" % (self.repo, number))

    def checks(self, sha):
        """Return (state, [(name, status, conclusion, url)]) for one commit."""
        runs = []
        try:
            data = self.get("/repos/%s/commits/%s/check-runs?per_page=100" % (self.repo, sha))
            runs = data.get("check_runs", []) if data else []
        except ApiError as err:
            if err.status != 404:
                raise
        statuses = []
        try:
            combined = self.get("/repos/%s/commits/%s/status" % (self.repo, sha))
            statuses = combined.get("statuses", []) if combined else []
        except ApiError as err:
            if err.status != 404:
                raise
        rows = []
        pending = False
        failed = False
        for run in runs:
            name = run.get("name", "")
            status = run.get("status", "")
            conclusion = run.get("conclusion") or ""
            url = run.get("details_url") or run.get("html_url", "")
            rows.append((name, status, conclusion, url))
            if status != "completed":
                pending = True
            elif conclusion not in ("success", "neutral", "skipped"):
                failed = True
        for st in statuses:
            state = st.get("state", "")
            rows.append((st.get("context", ""), "completed" if state != "pending" else "in_progress", state, st.get("target_url", "")))
            if state == "pending":
                pending = True
            elif state not in ("success",):
                failed = True
        if failed:
            return "failure", rows
        if pending or not rows:
            return "pending", rows
        return "success", rows

    def job_logs(self, job_id, tail=80):
        url = "/repos/%s/actions/jobs/%d/logs" % (self.repo, job_id)
        req = urllib.request.Request(
            API + url,
            headers={
                "Accept": "application/vnd.github+json",
                "Authorization": "Bearer " + self.token,
                "X-GitHub-Api-Version": "2022-11-28",
                "User-Agent": UA,
            },
        )
        text = ""
        for attempt in range(3):
            try:
                # The API answers with a redirect to a signed storage URL; read
                # the Location instead of forwarding the token to the storage host.
                with _no_redirect_opener().open(req, timeout=90) as resp:
                    text = resp.read().decode("utf-8", "replace")
                break
            except urllib.error.HTTPError as err:
                if err.code in (301, 302, 303, 307, 308) and err.headers.get("Location"):
                    text = _fetch_signed(err.headers["Location"])
                    break
                raw = err.read().decode("utf-8", "replace")
                raise ApiError(err.code, "GET %s: HTTP %d: %s" % (url, err.code, str(raw).replace(self.token, "***")[:300]))
            except (urllib.error.URLError, OSError):
                if attempt == 2:
                    raise ApiError(0, "GET %s: the connection dropped three times" % url)
                time.sleep(1 + attempt)
        lines = text.splitlines()
        if tail > 0:
            lines = lines[-tail:]
        return "\n".join(lines)

    def merge(self, number, method="squash"):
        return self.put("/repos/%s/pulls/%d/merge" % (self.repo, number), {"merge_method": method})


def print_checks(rows, state):
    if not rows:
        print("checks: none reported yet")
        return
    for name, status, conclusion, _ in rows:
        line = "  %-8s %s" % (conclusion or status, name)
        print(line)
    print("checks: " + state)


def cmd_checks(client, args):
    pr = client.pr_view(args.number)
    sha = pr["head"]["sha"]
    deadline = time.time() + max(0, args.wait)
    while True:
        state, rows = client.checks(sha)
        if not args.wait or state != "pending" or time.time() >= deadline:
            break
        time.sleep(20)
    if args.json:
        print(json.dumps({"state": state, "checks": [{"name": n, "status": s, "conclusion": c, "url": u} for n, s, c, u in rows]}, indent=2))
    else:
        print_checks(rows, state)
    return 0 if state == "success" else (2 if state == "pending" else 1)


def cmd_logs(client, args):
    pr = client.pr_view(args.number)
    state, rows = client.checks(pr["head"]["sha"])
    printed = 0
    for name, status, conclusion, url in rows:
        if conclusion in ("success", "neutral", "skipped") and not args.all:
            continue
        m = re.search(r"/actions/runs/\d+/job/(\d+)", url or "")
        print("== %s (%s) ==" % (name, conclusion or status))
        if not m:
            print("  no Actions job URL; open: " + (url or "(none)"))
            continue
        try:
            print(client.job_logs(int(m.group(1)), args.tail))
        except ApiError as err:
            print("  could not read the log: " + str(err))
        printed += 1
        if not args.all and printed >= args.max_jobs:
            break
    if not printed:
        print("no failing checks (state: %s)" % state)
    return 0


def cmd_merge(client, args):
    pr = client.pr_view(args.number)
    if pr.get("merged"):
        print("PR #%d is already merged: %s" % (args.number, pr.get("html_url", "")))
        return 0
    files = [f["filename"] for f in client.pr_files(args.number)]
    tier, rows = risk_tier.classify(files)
    if tier == risk_tier.HIGH and not args.allow_high:
        print("risk: high - refusing to merge PR #%d" % args.number, file=sys.stderr)
        for path, t in rows:
            if t == risk_tier.HIGH:
                print("  high   " + path, file=sys.stderr)
        print(
            "A PR that touches CI, hooks, approval, the sandbox, gates, dependencies or the auto-pr "
            "workflow must be merged by a person. A person can run with --allow-high.",
            file=sys.stderr,
        )
        return 1
    state, checks = client.checks(pr["head"]["sha"])
    if state != "success":
        print("checks are not green (%s); refusing to merge PR #%d" % (state, args.number), file=sys.stderr)
        for name, status, conclusion, _ in checks:
            if conclusion not in ("success", "neutral", "skipped"):
                print("  %s %s" % (conclusion or status, name), file=sys.stderr)
        return 1
    res = client.merge(args.number, args.method)
    if not (res or {}).get("merged"):
        print("merge failed: " + str((res or {}).get("message", "no answer")), file=sys.stderr)
        return 1
    print("merged PR #%d (%s, risk %s): %s" % (args.number, args.method, tier, (res or {}).get("sha", "")))
    return 0


def body_arg(args):
    if getattr(args, "body_file", None):
        with open(args.body_file, "r", encoding="utf-8") as f:
            return f.read()
    if getattr(args, "body", None) is not None:
        return args.body
    raise SystemExit("gh: pass --body or --body-file")


def build_parser():
    parser = argparse.ArgumentParser(description="GitHub REST helper for the auto-pr workflow.")
    parser.add_argument("--repo", help="owner/name (default: AUTOPR_REPO or the github git remote)")
    parser.add_argument("--token-file", help="read the token from this file")
    sub = parser.add_subparsers(dest="group", required=True)

    sub.add_parser("whoami")

    issue = sub.add_parser("issue")
    issue_sub = issue.add_subparsers(dest="action", required=True)
    p = issue_sub.add_parser("list")
    p.add_argument("--state", default="open", choices=("open", "closed", "all"))
    p.add_argument("--label")
    p.add_argument("--limit", type=int, default=20)
    p.add_argument("--json", action="store_true")
    p = issue_sub.add_parser("show")
    p.add_argument("number", type=int)
    p.add_argument("--json", action="store_true")
    p = issue_sub.add_parser("create")
    p.add_argument("--title", required=True)
    p.add_argument("--body")
    p.add_argument("--body-file")
    p.add_argument("--label", action="append", default=[])
    p = issue_sub.add_parser("comment")
    p.add_argument("number", type=int)
    p.add_argument("--body")
    p.add_argument("--body-file")
    p = issue_sub.add_parser("close")
    p.add_argument("number", type=int)
    p.add_argument("--comment")

    pr = sub.add_parser("pr")
    pr_sub = pr.add_subparsers(dest="action", required=True)
    p = pr_sub.add_parser("create")
    p.add_argument("--title", required=True)
    p.add_argument("--head", required=True)
    p.add_argument("--base", default="main")
    p.add_argument("--body")
    p.add_argument("--body-file")
    p.add_argument("--draft", action="store_true")
    p = pr_sub.add_parser("view")
    p.add_argument("number", type=int)
    p.add_argument("--json", action="store_true")
    p = pr_sub.add_parser("files")
    p.add_argument("number", type=int)
    p.add_argument("--json", action="store_true")
    p = pr_sub.add_parser("checks")
    p.add_argument("number", type=int)
    p.add_argument("--wait", type=int, default=0, help="wait up to this many seconds for checks to finish")
    p.add_argument("--json", action="store_true")
    p = pr_sub.add_parser("logs")
    p.add_argument("number", type=int)
    p.add_argument("--tail", type=int, default=80, help="last lines of each failing job's log")
    p.add_argument("--all", action="store_true", help="include checks that passed")
    p.add_argument("--max-jobs", type=int, default=3)
    p = pr_sub.add_parser("merge")
    p.add_argument("number", type=int)
    p.add_argument("--method", default="squash", choices=("squash", "merge", "rebase"))
    p.add_argument("--allow-high", action="store_true", help="a person merging a high-risk PR")
    return parser


def main(argv=None):
    args = build_parser().parse_args(argv)
    client = Client(read_token(args.token_file), resolve_repo(args.repo))
    try:
        if args.group == "whoami":
            user = client.get("/user")
            print("%s (%s)" % (user.get("login", ""), client.repo))
            return 0
        if args.group == "issue":
            if args.action == "list":
                items = client.issue_list(args.state, args.label, args.limit)
                if args.json:
                    print(json.dumps([{"number": i["number"], "title": i["title"], "labels": [l["name"] for l in i.get("labels", [])]} for i in items], indent=2))
                else:
                    for i in items:
                        labels = ",".join(l["name"] for l in i.get("labels", []))
                        print("#%d %s%s" % (i["number"], i["title"], (" [" + labels + "]") if labels else ""))
                    if not items:
                        print("(no open issues)")
                return 0
            if args.action == "show":
                i = client.issue_show(args.number)
                if args.json:
                    print(json.dumps({"number": i["number"], "title": i["title"], "state": i["state"], "body": i.get("body") or "", "labels": [l["name"] for l in i.get("labels", [])]}, indent=2))
                else:
                    print("#%d %s (%s)" % (i["number"], i["title"], i["state"]))
                    labels = ", ".join(l["name"] for l in i.get("labels", []))
                    if labels:
                        print("labels: " + labels)
                    print()
                    print(i.get("body") or "")
                return 0
            if args.action == "create":
                i = client.issue_create(args.title, body_arg(args), args.label)
                print("created issue #%d: %s" % (i["number"], i.get("html_url", "")))
                if args.label and not i.get("labels"):
                    print(
                        "note: the labels (%s) were not applied (a fine-grained token may lack label "
                        "permission or the label does not exist yet); list issues without --label" % ", ".join(args.label),
                        file=sys.stderr,
                    )
                return 0
            if args.action == "comment":
                c = client.issue_comment(args.number, body_arg(args))
                print("comment: " + c.get("html_url", ""))
                return 0
            if args.action == "close":
                if args.comment:
                    client.issue_comment(args.number, args.comment)
                i = client.patch("/repos/%s/issues/%d" % (client.repo, args.number), {"state": "closed"})
                print("closed issue #%d (%s)" % (args.number, i.get("html_url", "")))
                return 0
        if args.group == "pr":
            if args.action == "create":
                pr = client.pr_create(args.title, args.head, args.base, body_arg(args), args.draft)
                print("created PR #%d: %s" % (pr["number"], pr.get("html_url", "")))
                return 0
            if args.action == "view":
                pr = client.pr_view(args.number)
                if args.json:
                    print(json.dumps({"number": pr["number"], "title": pr["title"], "state": pr["state"], "merged": pr.get("merged"), "head": pr["head"]["sha"], "url": pr.get("html_url", "")}, indent=2))
                else:
                    print("#%d %s (%s, merged=%s) %s" % (pr["number"], pr["title"], pr["state"], pr.get("merged"), pr.get("html_url", "")))
                return 0
            if args.action == "files":
                rows = [f["filename"] for f in client.pr_files(args.number)]
                if args.json:
                    print(json.dumps(rows, indent=2))
                else:
                    for f in rows:
                        print(f)
                return 0
            if args.action == "checks":
                return cmd_checks(client, args)
            if args.action == "logs":
                return cmd_logs(client, args)
            if args.action == "merge":
                return cmd_merge(client, args)
    except ApiError as err:
        print("gh: " + str(err), file=sys.stderr)
        return 1
    return 2


if __name__ == "__main__":
    sys.exit(main())
