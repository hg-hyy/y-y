#!/usr/bin/env python3
"""PR evidence gate for the auto-pr workflow (stdlib only).

Checks a pull request body against .github/pull_request_template.md and the
changed files:

  * summary filled in (not the empty template);
  * a linked issue (Closes #N);
  * the stated risk tier matches risk_tier.py on the changed files;
  * every acceptance-criteria row is marked met and carries evidence;
  * the required verification evidence lines are ticked;
  * the product discipline audit is filled in (goal drift, security risk, a
    delete/merge/retire list and a verdict of admit/admit trimmed/reject);
  * with --check-reviews, a high-risk PR has an approving review from someone
    other than its author (the judge may not approve its own case).

Usage:
  check_pr.py --event EVENT.json --files changed.txt [--check-reviews]
  check_pr.py --body-file body.md --title T --files changed.txt [--number N --author LOGIN --check-reviews]

Exit code 0 when the PR carries its evidence, 1 otherwise. Each problem is
printed on its own line so the CI log says exactly what is missing.
"""

import argparse
import json
import os
import re
import sys

HERE = os.path.dirname(os.path.abspath(__file__))
sys.path.insert(0, HERE)
import risk_tier  # noqa: E402

TEMPLATE = os.path.join(HERE, "..", "..", ".github", "pull_request_template.md")

ISSUE_LINK = re.compile(r"(?im)^\s*(?:close[sd]?|fix(?:es|ed)?|resolve[sd]?)\s*:?\s*#(\d+)\b")
RISK_LINE = re.compile(r"(?im)^\s*risk:\s*(low|medium|high)\s*$")
CHECKBOX = re.compile(r"^\s*[-*]\s*\[([ xX])\]\s*(.+?)\s*$")
MET = re.compile(r"\[[xX]\]|✅|✔")

# Evidence lines every PR must tick: (label, regex matched at the start of the
# checkbox text, after any leading backtick). Anchored so one line cannot
# satisfy another line's requirement.
REQUIRED_EVIDENCE = (
    ("gofmt", r"gofmt\s+-l\b"),
    ("go vet", r"go\s+vet\b"),
    ("go build", r"go\s+build\s+\./\.\.\."),
    ("archtest", r"go\s+test\s+\./internal/archtest\b"),
    ("targeted tests", r"targeted tests\b"),
    ("full tests", r"go\s+test\s+\./\.\.\."),
)


# The product discipline audit (docs/2026-12-19-product-discipline.md): every PR answers
# both questions plus the delete/merge/retire list and a verdict.
PRODUCT_AUDIT_SECTION = "Product discipline audit"
PRODUCT_AUDIT_FIELDS = (
    ("goal drift", r"^goal drift\s*:\s*(.+)$"),
    ("security risk", r"^security risk\s*:\s*(.+)$"),
    ("delete/merge/retire list", r"^delete/merge/retire list\s*:\s*(.+)$"),
    ("verdict", r"^verdict\s*:\s*(.+)$"),
)
VERDICT = re.compile(r"^(admit trimmed|admit|reject)\b", re.IGNORECASE)


def section(body, name):
    """Return the text under '## <name>' up to the next level-2 heading."""
    m = re.search(r"(?im)^##\s+" + re.escape(name) + r"\s*$", body)
    if not m:
        return None
    rest = body[m.end():]
    nxt = re.search(r"(?m)^##\s+", rest)
    return rest[:nxt.start()] if nxt else rest


def check_body(body, files, template_text=""):
    """Return the list of problems with the PR body for the changed files."""
    problems = []
    body = body or ""
    stripped = body.strip()

    if template_text and stripped == template_text.strip():
        return ["the PR body is the unfilled template"]

    summary = section(body, "Summary")
    if summary is None:
        problems.append("missing '## Summary' section")
    else:
        text = summary.strip()
        if not text or text == "What changed and why, in two or three sentences.":
            problems.append("the Summary section is empty")

    if not ISSUE_LINK.search(body):
        problems.append("no linked issue: add 'Closes #<number>' under '## Linked issue'")

    stated = ""
    risk_sec = section(body, "Risk tier")
    if risk_sec is None:
        problems.append("missing '## Risk tier' section")
    else:
        m = RISK_LINE.search(risk_sec)
        if not m:
            problems.append("the Risk tier section has no 'risk: low|medium|high' line")
        else:
            stated = m.group(1)

    computed, rows = risk_tier.classify(files)
    if stated and stated != computed:
        high = [p for p, t in rows if t == risk_tier.HIGH]
        detail = (" (" + ", ".join(high) + ")") if high else ""
        problems.append("risk tier says %s but the changed files are %s%s" % (stated, computed, detail))

    acceptance = section(body, "Acceptance criteria")
    if acceptance is None:
        problems.append("missing '## Acceptance criteria' section")
    else:
        data_rows = []
        for line in acceptance.splitlines():
            line = line.strip()
            if not line.startswith("|"):
                continue
            cells = [c.strip() for c in line.strip("|").split("|")]
            if not cells:
                continue
            if all(re.fullmatch(r":?-{3,}:?", c) or c == "" for c in cells):
                continue
            if cells[0].lower() == "#":
                continue
            data_rows.append(cells)
        if not data_rows:
            problems.append("the acceptance criteria table has no rows")
        for cells in data_rows:
            num = cells[0] or "?"
            criterion = cells[1] if len(cells) > 1 else ""
            met = cells[2] if len(cells) > 2 else ""
            evidence = cells[3] if len(cells) > 3 else ""
            if not criterion:
                problems.append("acceptance row %s has no criterion" % num)
            if not MET.search(met):
                problems.append("acceptance row %s is not marked met" % num)
            if not evidence:
                problems.append("acceptance row %s has no evidence" % num)

    audit = section(body, PRODUCT_AUDIT_SECTION)
    if audit is None:
        problems.append("missing '## %s' section" % PRODUCT_AUDIT_SECTION)
    else:
        lines = [line.strip().lstrip("-*").strip() for line in audit.splitlines() if line.strip()]
        for label, pattern in PRODUCT_AUDIT_FIELDS:
            rx = re.compile(pattern, re.IGNORECASE)
            value = ""
            for line in lines:
                m = rx.match(line)
                if m:
                    value = m.group(1).strip()
                    break
            if not value:
                problems.append("product discipline audit is missing '%s:'" % label)
                continue
            if value.startswith("<") and value.endswith(">"):
                problems.append("product discipline audit '%s' is still the template placeholder" % label)
                continue
            if label == "verdict" and not VERDICT.match(value):
                problems.append("product discipline audit verdict must be admit, admit trimmed or reject (got %r)" % value)

    evidence_sec = section(body, "Verification evidence")
    if evidence_sec is None:
        problems.append("missing '## Verification evidence' section")
    else:
        boxes = []
        for line in evidence_sec.splitlines():
            m = CHECKBOX.match(line)
            if m:
                boxes.append((m.group(1) != " ", m.group(2)))
        for label, pattern in REQUIRED_EVIDENCE:
            rx = re.compile(pattern)
            hits = [ticked for ticked, text in boxes if rx.match(text.lstrip("` "))]
            if not hits:
                problems.append("missing verification evidence line for %s" % label)
            elif not any(hits):
                problems.append("verification evidence not ticked: %s" % label)

    return problems


def review_problem(client, repo, number, author):
    """Return why a high-risk PR has no valid human approval, or None."""
    try:
        reviews = client.paged("/repos/%s/pulls/%d/reviews" % (repo, number))
    except Exception as err:  # fail closed: an unverifiable PR is not approved
        return "cannot verify reviews for high-risk PR #%s: %s" % (number, err)
    latest = {}
    for r in reviews:
        state = (r.get("state") or "").upper()
        user = ((r.get("user") or {}).get("login") or "")
        if state in ("APPROVED", "CHANGES_REQUESTED", "DISMISSED") and user:
            latest[user] = state
    approvers = sorted(u for u, s in latest.items() if s == "APPROVED" and u.lower() != (author or "").lower())
    if approvers:
        return None
    who = ", ".join("%s=%s" % (u, s) for u, s in sorted(latest.items())) or "no reviews"
    return (
        "high-risk PR #%s needs an approving review from someone other than its author (%s); current: %s"
        % (number, author or "?", who)
    )


def read_files(path):
    with open(path, "r", encoding="utf-8") as f:
        return [line.strip() for line in f if line.strip()]


def main(argv=None):
    ap = argparse.ArgumentParser(description="Check a PR body against the auto-pr evidence rules.")
    ap.add_argument("--event", help="GitHub pull_request event JSON (GITHUB_EVENT_PATH)")
    ap.add_argument("--body-file", help="PR body file (instead of --event)")
    ap.add_argument("--title", default="", help="PR title (with --body-file)")
    ap.add_argument("--files", help="file with changed paths, one per line (git diff --name-only)")
    ap.add_argument("--base", help="base ref for git diff when --files is not given")
    ap.add_argument("--number", type=int, help="PR number (with --body-file and --check-reviews)")
    ap.add_argument("--author", default="", help="PR author login (with --body-file and --check-reviews)")
    ap.add_argument("--repo", help="owner/name for the reviews API")
    ap.add_argument("--token-file", help="GitHub token file (see gh.py)")
    ap.add_argument("--check-reviews", action="store_true", help="require a human approval for high-risk PRs")
    args = ap.parse_args(argv)

    body, title, draft, number, author = "", args.title, False, args.number, args.author
    if args.event:
        with open(args.event, "r", encoding="utf-8") as f:
            event = json.load(f)
        pr = event.get("pull_request") or {}
        body = pr.get("body") or ""
        title = pr.get("title") or ""
        draft = bool(pr.get("draft"))
        number = pr.get("number") or number
        author = ((pr.get("user") or {}).get("login")) or author
    elif args.body_file:
        with open(args.body_file, "r", encoding="utf-8") as f:
            body = f.read()
    else:
        ap.error("pass --event or --body-file")

    template_text = ""
    if os.path.isfile(TEMPLATE):
        with open(TEMPLATE, "r", encoding="utf-8") as f:
            template_text = f.read()

    problems = []
    if draft:
        problems.append("the PR is a draft: mark it ready for review once the evidence is complete")
    if not title.strip():
        problems.append("the PR has no title")

    files = None
    if args.files:
        files = read_files(args.files)
    else:
        try:
            files, _ = risk_tier.git_changed_files(base=args.base)
        except Exception as err:
            problems.append("cannot list the changed files (%s); pass --files" % err)
    if files is not None:
        if not files:
            problems.append("the PR changes no files")
        problems.extend(check_body(body, files, template_text))

    computed = risk_tier.classify(files)[0] if files else ""
    if args.check_reviews and computed == risk_tier.HIGH:
        if not number:
            problems.append("high-risk PR needs an approving review, but no PR number was given")
        else:
            import gh  # imported lazily: only needed for the reviews API

            try:
                client = gh.Client(gh.read_token(args.token_file), gh.resolve_repo(args.repo))
            except SystemExit as err:
                problems.append("cannot verify reviews for high-risk PR #%s: %s" % (number, err))
            else:
                repo = args.repo or os.environ.get("AUTOPR_REPO", "").strip() or gh.resolve_repo(args.repo)
                problem = review_problem(client, repo, number, author)
                if problem:
                    problems.append(problem)

    if problems:
        print("PR evidence: NOT READY")
        for p in problems:
            print("- " + p)
        return 1
    print("PR evidence: OK (risk=%s, %d changed file(s))" % (computed, len(files or [])))
    return 0


if __name__ == "__main__":
    sys.exit(main())
