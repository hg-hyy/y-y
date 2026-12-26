#!/usr/bin/env python3
"""Self-test for check_pr.py; run in CI before the gate itself."""

import os
import sys
import unittest

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import check_pr  # noqa: E402

VALID = """# Pull request checklist

## Summary

Add the auto-pr quickstart to the docs.

## Linked issue

Closes #12

## Risk tier

Output of `python scripts/auto-pr/risk_tier.py`:

```
risk: low
```

## Product discipline audit

- Goal drift: none; docs-only change, no model-visible or default surface change.
- Security risk: none; no new input, render, exec or network surface.
- Delete/merge/retire list: none.
- Verdict: admit

## Acceptance criteria

| # | Criterion from the issue | Met | Evidence |
|---|---|---|---|
| 1 | The docs page has a quickstart | [x] | docs/auto-pr.md section 1 |
| 2 | Links resolve | [X] | go test ./internal/archtest -run TestDocsLinks |

## Verification evidence

- [x] `gofmt -l internal/ cmd/` (empty output)
- [x] `go vet ./internal/... ./cmd/...`
- [x] `go build ./...` and `GOOS=linux go build ./...`
- [x] `go test ./internal/archtest -count=1`
- [x] targeted tests: `go test ./internal/archtest -count=1`
- [x] `go test ./... -count=1 -timeout 20m` (or say why it was not run)
- [ ] docs facts regenerated when code/test counts changed
- [ ] visual baseline or screenshot when the window changed

## Notes for review

None.
"""

LOW_FILES = ["docs/2026-12-17-roadmap.md"]
HIGH_FILES = ["docs/2026-12-17-roadmap.md", ".github/workflows/ci.yml"]


class FakeClient:
    def __init__(self, reviews):
        self.reviews = reviews

    def paged(self, path):
        return self.reviews


class CheckBodyTest(unittest.TestCase):
    def test_valid_low_pr_passes(self):
        self.assertEqual(check_pr.check_body(VALID, LOW_FILES), [])

    def test_unfilled_template_fails(self):
        problems = check_pr.check_body(VALID, LOW_FILES, template_text=VALID)
        self.assertEqual(problems, ["the PR body is the unfilled template"])

    def test_missing_issue_link_fails(self):
        body = VALID.replace("Closes #12", "Closes #<number>")
        self.assertTrue(any("linked issue" in p for p in check_pr.check_body(body, LOW_FILES)))

    def test_risk_mismatch_fails(self):
        problems = check_pr.check_body(VALID, HIGH_FILES)
        self.assertTrue(any("risk tier says low but the changed files are high" in p for p in problems), problems)

    def test_unticked_acceptance_row_fails(self):
        body = VALID.replace("| 2 | Links resolve | [X] |", "| 2 | Links resolve | [ ] |")
        problems = check_pr.check_body(body, LOW_FILES)
        self.assertTrue(any("row 2 is not marked met" in p for p in problems), problems)

    def test_missing_evidence_fails(self):
        body = VALID.replace("- [x] `go test ./internal/archtest -count=1`", "- [ ] `go test ./internal/archtest -count=1`")
        problems = check_pr.check_body(body, LOW_FILES)
        self.assertTrue(any("not ticked: archtest" in p for p in problems), problems)

    def test_missing_full_test_line_fails(self):
        body = VALID.replace("- [x] `go test ./... -count=1 -timeout 20m` (or say why it was not run)\n", "")
        problems = check_pr.check_body(body, LOW_FILES)
        self.assertTrue(any("missing verification evidence line for full tests" in p for p in problems), problems)

    def test_missing_product_audit_fails(self):
        body = VALID.replace("## Product discipline audit", "## Notes")
        problems = check_pr.check_body(body, LOW_FILES)
        self.assertTrue(any("missing '## Product discipline audit' section" in p for p in problems), problems)

    def test_placeholder_product_audit_fails(self):
        body = VALID.replace("- Verdict: admit", "- Verdict: <admit | admit trimmed | reject>")
        problems = check_pr.check_body(body, LOW_FILES)
        self.assertTrue(any("still the template placeholder" in p for p in problems), problems)

    def test_blank_product_audit_field_fails(self):
        body = VALID.replace("- Security risk: none; no new input, render, exec or network surface.\n", "- Security risk:\n")
        problems = check_pr.check_body(body, LOW_FILES)
        self.assertTrue(any("missing 'security risk:'" in p for p in problems), problems)

    def test_bad_product_audit_verdict_fails(self):
        body = VALID.replace("- Verdict: admit", "- Verdict: maybe")
        problems = check_pr.check_body(body, LOW_FILES)
        self.assertTrue(any("verdict must be admit" in p for p in problems), problems)

    def test_high_risk_pr_needs_another_approver(self):
        reviews = [
            {"state": "APPROVED", "user": {"login": "bot"}},
            {"state": "APPROVED", "user": {"login": "bot"}},  # latest still APPROVED
        ]
        self.assertIsNone(check_pr.review_problem(FakeClient(reviews), "o/r", 3, "human"))

    def test_high_risk_pr_rejects_self_approval(self):
        reviews = [{"state": "APPROVED", "user": {"login": "bot"}}]
        problem = check_pr.review_problem(FakeClient(reviews), "o/r", 3, "bot")
        self.assertIn("someone other than its author", problem)

    def test_high_risk_pr_rejects_dismissed_or_changed(self):
        reviews = [
            {"state": "APPROVED", "user": {"login": "human"}},
            {"state": "CHANGES_REQUESTED", "user": {"login": "human"}},
        ]
        self.assertIsNotNone(check_pr.review_problem(FakeClient(reviews), "o/r", 3, "bot"))

    def test_review_api_error_fails_closed(self):
        class Broken:
            def paged(self, path):
                raise RuntimeError("boom")

        problem = check_pr.review_problem(Broken(), "o/r", 3, "bot")
        self.assertIn("cannot verify reviews", problem)


if __name__ == "__main__":
    unittest.main(verbosity=2)
