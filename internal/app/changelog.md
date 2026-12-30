# Changelog

What each release of yy changed. The section of a version becomes the
release notes the update window shows (see `docs/2026-12-17-roadmap.md` P0-2).

## 0.2.2

Worktree tasks, git diffs, chat search, artifact versions, background tasks and a local research library, with configurable window shortcuts and a smaller build.

- Worktree tasks: the composer chooses Local or a new worktree (auto-named `yy/<base>-<8hex>`, base branch picker, rollback when creation fails); the header shows the branch badge; the Diff panel merges or discards a worktree behind a lock, confirmation, conflict abort and audit; cleanup removes old worktrees by 7 days or all and warns at 25.
- Git diffs and file history: the Diff panel reads `git diff` (working tree, staged or a commit) with +N/-M totals, keeps a version timeline per file to compare any two versions, and can undo a single hunk.
- Chat search: the sidebar gains a filter box (case-insensitive, Chinese substrings, `Esc` clears it); `/search <words>` scans transcripts read-only, supports quoted phrases and titles, groups hits by chat and turn, and searches only what the person saw — chat titles, their own messages (not the file blocks `@mentions` and attachments expand into), replies and artifact names, archived turns included — never thinking, tool calls, results or saved outputs; `Ctrl+F` opens an in-chat find bar and the read-only `search_chats` tool searches past chats with the same scope; a hit in a chat with interrupted turns now jumps to its turn instead of claiming it left the window.
- Artifact previews and links: HTML artifacts send messages back with `window.yy.send(text)`, show version buttons (`v1`, `v2`, ...), merge cards reopened in the same turn and reload on change; `.ps1`/`.bat`/`.cmd` cards offer Run in terminal (PowerShell 7 preferred); folder links open Explorer and file links show the full path with a context menu.
- Background tasks and schedules: stopping a task ends its process tree and local servers it started open in the browser; the panel gains a Tasks tab; the Schedules page shows cards, run history and filter chips, and `/schedule` keeps working.
- Window shortcuts and preferences: the General page's Shortcuts card holds the window shortcuts under a filter with Reset to defaults — Stop generating (`Esc`), Search in chats (`Ctrl+F`), Open settings (`Ctrl+,`), Toggle sidebar (`Ctrl+B`), Toggle panel (`Ctrl+J`), Full screen (`F11`), Screenshot (`Ctrl+Alt+Q`), Previous/Next chat (`Ctrl+Alt+Up`/`Down`), Locate current chat (`Ctrl+Alt+L`) and Voice input toggle (`Ctrl+D`) — saved to `config.json` and applied without a restart. Persona, Instructions, Follow-ups and Show file changes sit below Notifications; long-term memory notes can be added, edited and forgotten in Settings.
- Models and settings: the Model page lists every configured model with its own endpoint, API style, model, context window and DPAPI-sealed key; Add/Edit dialogs save on their own; seven provider presets and a Test connection button are included; the settings sheet moves by its title bar and resizes from its corner grip.
- Library: the optional `library` tool group (off by default) adds `library_add`, `library_search`, `library_open` and `library_index` under `.yy/library/`; the Library page lists recent and saved items with type filter, search and New; `fetch_url` honors `robots.txt`, spaces requests to one host by one second, retries stalled TLS handshakes with classical curves and decodes GB2312/GBK/GB18030 pages.
- Approval binding and receipts: an answer covers only the call it was shown for, keyed by tool name and arguments hash with a 2-minute single-use grant; changed arguments, replay or expiry are refused. The dialog names the risk tier and source, offers Deny with reason and marks the recommended answer; steps show approval receipts. ACL, ownership and broad chmod changes now ask and cannot be remembered.
- Long turns and memory: compaction runs mid-turn and keeps failed-turn progress; the compaction summary is editable and carries seven sections including Hard Facts; memory notes record their source and a model can no longer overwrite a user-stated note; archived versions are kept.
- Chat experience: chats without a project work in per-chat folders under `~/.yy/workspaces`; a message sent mid-run is queued with Steer, Edit and Delete; the composer has one Stop/Send button and Up/Down history; long pastes fold into a pill; the thread adds back-to-start and jump-to-end controls; model switches requested mid-run apply when the run ends; Ask-user shows multi-question steps with richer options; the phone renders Markdown replies, groups chats by day, syncs new chats with the desktop, keeps ask_user usable and shows the current task state above the composer (idle, running, queued, waiting for approval or answer, including turns started on another device); turns started on the desktop in a chat the phone follows also stream their status, text, tools and artifacts, compaction summaries, archive pointers and recommended follow-up blocks (`<!-- yy:follow-ups -->`) stay out of the phone chat, desktop exports, search and rebuilt chats, filtered in one place (internal/shown) — follow-ups never show in reply text and the Follow-ups switch only controls the suggestion buttons; the phone lists, reads and follows every desktop chat read-only (project and worktree chats included, so a turn started there on the desktop shows as running), while continuing a chat, file and shell tools stay in the remote workspace; reloading keeps the tool and artifact cards in place; `/handover` writes its handover document from a background model call with a timeout and an in-flight guard, so the window stays responsive while it runs; `/compact` and `/memory tidy` run their model calls the same way and hold back new messages and scheduled runs only in that chat — a summary that finishes after the chat was cleared or rewound is dropped instead of writing old history back, and a second tidy or a memory forget in the same folder waits for the first to finish; the right panel's minimum width is 430 DIPs; the right editor tab pads its top like its sides, and the Changes tab's compare action is an icon button with a tooltip left of the split/unified view switch.
- Safety and review fixes: remote MCP tools re-check device scopes on every call, `/events` requires a live chat scope, and remote `yy_bash` asks both devices and runs in the OS sandbox; artifact previews refuse symlinks and junctions; plain HTTP blocking covers git, ssh and proxies; device and relay stores write atomically; loopback management requires an admin token; red-line normalization and shell-write detection are hardened (112 red lines); PowerShell recursive deletes are refused through `.ForEach()`, `foreach` statements, call-operator blocks and nested `if`/`try` blocks, dynamic command names built from string concatenation or variables (`& $c`, `iex`) are folded back to plain command text and judged by the same rules while an invocation whose name cannot be resolved asks for approval, and the sandbox's protected home check resolves links and 8.3 short names; trash-style delete interception moves targets to `.yy/trash`, batch-delete protection asks at 50 files, and `.yyignore` narrows read-only traversal.
- Verification and CI: GitHub Actions pin every third-party action to a commit SHA; CI adds mobile and Linux jobs, a coverage ratchet, static analysis and nightly fuzz runs; `scripts/verify_fast.py` runs the local gates plus the gate scripts' own unit tests, and an architecture test requires every model call on a command path to run in a goroutine with its own timeout; new tools include plan cards, `/handover`, `/recap`, `/review` and project commands.
- Size, speed and cleanup: switching back to a long chat reuses the loaded transcript (fast decoder, lazy diffs and previews, cached token estimates) — a 24-turn chat opens in about 20–50 ms and switches back in about 1–3 ms; the release build keeps `-gcflags=all=-l` and `nethttpomithttp2` with compressed embedded assets; the unused OpenTelemetry export path was removed (about 0.7 MB) and release notes were shortened to concise summaries, putting `yy.exe` back under the 50 MiB gate.

- Responsive window at 120 Hz: chat switching and opening long chats no longer read files or run git on the window's thread — the sidebar keeps chat order in memory, a long chat's history loads in the background (first open 3 ms + 2 ms first frame, history ready in ~50–60 ms), branch badges, handover card, folder scans, Diff refresh, large file opens and the Diff/worktree source pickers run off the window's thread and read cached results (a 201-chat switch frame is ~2 ms); the thread list mounts one overscan row, the sidebar list fills in on the second frame, and new budget, watchdog and AST gates keep frames within the 8.333 ms 120 Hz budget.

## 0.2.1

Hardened red lines, approvals and compaction, with a faster, more honest test gate.

- Red-line bypasses: command text is normalized before matching, so `$IFS` splitting and backslash continuations no longer hide a destructive command; `Start-Process`/`saps` inner commands are checked recursively; the red-line table grows to 112 cases.
- Shell writes outside the workspace: `.NET` write calls and PowerShell `-Path:`/`-LiteralPath:`/`-Destination:` values now ask, naming the target.
- `fetch_url` credentials: URLs that look like they carry a credential ask in every mode but `unsafe` and cannot be remembered.
- Path rules fail closed without a workspace root, so floor rules still refuse and unmatched writes ask.
- Compaction: a prune-only pass keeps the original `<context>` message; a hard collapse without a summary inserts a `[Summary]` notice; forced compaction collapses when a summary is present.
- Gates and tests: architecture budgets count only git-tracked files and raising a line budget requires a note; the golden eval runs its real verification cases once and replays their outcome; CI and release workflows raise `go test` to `-timeout 30m`.

## 0.2.0

A minimal default tool surface driven by one group table, with switches for the optional groups.

- Tool groups: `internal/toolsurface` is the single source of truth; the core group (files, `bash`, `rg`, `calculate`, `fetch_url`/`web_search`, `now`, `ask_user`, background tasks) is always on, while browser, desktop, memory, remote, script, install and research are optional.
- New defaults: a fresh config mounts only the core group (13 tools, 3,424 schema characters); groups turn on in Settings › Model › Tools or with `tools.<group>`; a one-time migration moves old configs to the core surface and says so once.
- Settings: the Model page has a Tools card with one foldable card per group, descriptions in the interface language and switches that write `tools.<group>`.
- Artifact previews are untrusted: model-written HTML or SVG opens in its own sandboxed view with DevTools disabled and no access to the app's APIs.
- Remote control (off by default): a Remote access card pairs phones with a QR code; a blind relay (`cmd/yyrelay`) and the Android app in `mobile/` provide chat, live turn events, approvals and notifications.
- Long turns: optional compaction tiers, bash working-directory tracking, `post_tool` hooks and per-hook controls; side chats (`/side`) open in the right panel; one writer per workspace is enforced with `/worktree` guidance.
- Multi-agent: `research` and `fanout` subagents, task contracts and result envelopes; long-term memory works across chats (`/remember`, reply menu).
- UI polish: shared motion tokens, unified status and step rows, paired light/dark palettes, todo bar, scrollbar and minimap improvements; chat switching and startup no longer stall.
- Security and audit fixes: external MCP tools follow the same red lines, approval labels are concise and audit values redacted, MCP servers can be switched off individually, `/undo` keeps unknown files and a corrupt transcript self-heals.
- Eval and CI: golden cases declare tool groups, a required Gates job runs architecture, eval, approval and tool-surface tests, and docs carry commitment anchors checked by `TestSecurityCommitments`.

## 0.1.5

- `research` can no longer be remembered for the session; the approval dialog says so.
- Documentation accuracy: security, port design and eval docs were corrected, and a docs gate rejects hand-maintained numbers in active docs.

## 0.1.4

- OS-level sandbox on Windows and Linux (`workspace_write`): `bash`, `bash_async` and lifecycle hooks run behind the OS sandbox, with the workspace writable and the rest read-only.
- Split packages: the shared UI kit, platform layer and agent runtime live in `internal/ui/kit`, `internal/platform` and `internal/runtime`.
- Stopping a run only stops the chat on show; cancels are kept per chat.
- Eval: a replay layer records and replays model traffic; research runs leave a per-run record.
- Docs gates D8–D11 enforce topic uniqueness, resolvable `as_of`, relative links and an append-only handover log.

## 0.1.3

- Update checks retry transient failures three more times with backoff.
- The GitHub release page carries the version's changelog section as its description.
- Settings › General › Release notes shows the running version's notes when no update is pending.

## 0.1.2

- Guard rules: a program blacklist with a runtime check stops denied programs; child processes get a scrubbed environment.
- Desktop tools v1: `desktop_uia` (snapshot, find, invoke, set_value, ...) for Windows UI automation.
- Work-log memory: `worklog_write`, `worklog_search` and `worklog_read`.
- Eval: train/held-out/regression split with per-split pass rates.
- Settings: the General page merges appearance, language, shortcuts and startup; the send button uses the glass material.

## 0.1.1

- Portable build: every release also ships a portable archive.
- README rewritten into a structured reference.

## 0.1.0

First public release: a local desktop coding agent with an approval-gated tool surface, a right-hand panel and signed updates.

- Desktop window with chats, projects and a right-hand panel (web, files, editor, changes, artifacts, terminal, table); signed in-place updates from GitHub Releases with rollback.
- Agent tools: files, ripgrep search, shell, SSH and SFTP, Windows desktop screenshot and computer use, memory and MCP tools; optional `research` and `fanout` subagents; OpenAI-compatible and Responses API endpoints.
- Approvals and boundaries: approval modes (default `network`), per-call remember and always-allow, 112 red-line rules, path rules, workspace-scoped sandbox, scrubbed child environments and token/loop/cost guardrails.
- Long-running harness: automatic compaction with tiers, loop guard, snapshot and `/undo`, background tasks and local background commands, scheduled prompts and `/schedule`.
- Memory and work logs across chats, with `/memory`, `/remember` and an index in the prompt context.
- Audit, signing and secrets: HMAC-chained `audit.jsonl`, DPAPI-sealed keys, token masking and a security boundary documented in `docs/2026-12-19-security.md`.
- Architecture guardrails (`internal/archtest`), visual baselines, golden evaluation cases and docs governance under `docs/README.md`.
