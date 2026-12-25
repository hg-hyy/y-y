---
description: Break a task into work packages with dependencies, an acceptance command and the files each one touches
---

Turn this task into work packages:

$ARGUMENTS

Write one section per package with exactly these four fields:

### <package name>
- Goal: one sentence on the outcome.
- Depends on: the names of earlier packages, or "none".
- Verify: the exact command that must exit 0, or the test name, and how its result is judged.
- Files: the files or folders the package touches.

Rules:

- One package is one deliverable that can be verified on its own: a single commit or a single passing check. Split anything bigger; merge anything that cannot be checked alone.
- Order the packages so every dependency comes before the package that needs it.
- If a package cannot be verified by a command, say so and name what a person has to check instead.
- Do not write code in this command. It only produces the breakdown.
