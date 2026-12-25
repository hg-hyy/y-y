---
description: Estimate what a strong newcomer must understand to change this code, and propose the smallest simplifications
---

Take the role of a strong engineer who has never seen this repository and has to change it tomorrow. Scope: $ARGUMENTS

If no scope is given, use the folders the last 30 commits touched most.

1. Name the entry points and the files a newcomer has to read first, in order.
2. List what costs understanding: confusing names, over-abstraction, unclear responsibilities, code that needs context only its authors have.
3. Back every claim with the repository's own numbers where they exist: the archtest 500-line file limit and its allowlist, the package line budgets in internal/archtest/testdata/budget.txt, dependency direction, and docs/generated/facts.md.
4. Propose the smallest simplification for each item, naming the files it touches and the check that proves behavior did not change.

Do not edit files in this command.
