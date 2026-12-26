---
name: auto-pr-spec
description: Turn a request into a settled spec and GitHub issues for the auto-pr workflow - interview the person, settle the decisions that need them once, then create one issue per PR-sized slice with verifiable acceptance criteria.
---

# auto-pr-spec: settle the spec, split into issues

Use this before writing any code for an auto-pr run. The goal is to remove
requirement uncertainty up front and leave the person out of the loop until
the PR is ready (or high risk).

## 1. Read the ground first

Read what the repository already says about the area: `AGENTS.md`,
`docs/2026-12-24-handover.md` (current state, gates, next steps), `docs/2026-12-17-port-design.md`
and `docs/2026-12-19-security.md` when the change touches security or architecture.
Do not ask the person what the repository answers.

## 2. Interview, then settle

Ask the person only what changes the outcome (copy, components, technical
decisions, scope boundaries). Ask in one short batch, numbered, each with a
recommended default, the way `/grill-me` does. For everything else pick a
reasonable default and say which default you picked.

When the answers are in, write the spec:

- **Goal**: one paragraph, what changes for the user.
- **Non-goals**: what this deliberately does not do.
- **Acceptance criteria**: verifiable statements (a command, a test, an
  observable behavior), not wishes.
- **Decisions**: what the person decided in this batch, recorded here so the
  implementation never has to ask again.
- **Risk hint**: low / medium / high per `scripts/auto-pr/risk_tier.py` rules
  (high when it touches CI, hooks, approval, sandbox, gates, dependencies,
  release config, `.agents/`, `scripts/auto-pr/`).

## 3. Split into issues

One issue = one PR. Split by vertical slice that can be verified on its own;
if a slice is high risk, say so in the issue so the merge stays with the
person. Keep the acceptance criteria small enough that the verify step can
paste evidence for each one.

Create each issue with the label `auto-pr` (best effort: a fine-grained token
that is not allowed to manage labels gets a note from `gh.py` and the issue is
created without it — the spec body is what matters):

```bash
python scripts/auto-pr/gh.py issue create --title "<area>: <what>" --body-file <file> --label auto-pr
```

Write the body to a file under `.git/` (not tracked), e.g.
`.git/issue-1.md`, with this shape:

```markdown
## Goal
...

## Non-goals
...

## Acceptance criteria
- [ ] <criterion with a command or observable result>
- [ ] ...

## Decisions (approved by the person)
- ...

## Risk
low | medium | high - <why>
```

## 4. Hand off

Print the issue numbers and titles, then continue with `/auto-pr-tdd` for the
first issue (or stop if the person asked for issues only). Do not start
implementing a slice the person has not approved.
