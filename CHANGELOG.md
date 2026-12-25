# Changelog

What each release of yy changed. The section of a version becomes the
release notes the update window shows (see `docs/roadmap.md` P0-2).

## 0.2.2

Worktree tasks, git diffs, chat search, artifact versions, background tasks and a local research library, with configurable window shortcuts.

- Worktree tasks: the composer offers Local or a new worktree (branch named automatically as `yy/<base>-<8hex>`, base branch picker, rollback when creation fails); the chat header shows the branch badge; the Diff panel merges or discards the worktree behind a lock, confirmation, conflict abort and audit; the worktree dialog cleans up old worktrees by 7 days or all, skipping risky and unknown-age ones with reasons, and warns at 25.
- Git diffs and file history: the Diff panel reads `git diff` (working tree, staged or a commit) next to the conversation changes and shows +N/-M totals; the text limit is 2 MiB everywhere; each file has a version timeline where any two versions can be compared, and a single hunk can be undone (sandboxed write, `/undo`, audit).
- Chat search: the sidebar has a filter box (case-insensitive and Chinese substrings, no-match note, `Esc` clears it and leaves focus, no disk reads); `/search <words>` scans transcripts read-only, groups hits by chat and turn with snippets, skips side chats and tool output unless asked, skips bad files with a note and jumps to the turn on Enter.
- Artifact previews: HTML artifacts send a message back to their chat with `window.yy.send(text)`; cards show version buttons from the first change (`v1`, `v2`, ...), mark the version on screen, merge cards reopened in the same turn, reload when the file changes and resolve relative paths against the page's folder for old versions too.
- Background tasks: stopping a task ends its whole process tree, local servers a task starts open in the browser, and the panel gains a Tasks tab and a minimum width of 400.
- Settings: a mode picked in Settings applies at once even while unsafe is on; release notes list every item in the interface language; the long-term memory card groups notes into one card per scope.
- Window shortcuts and preferences: the General page's Shortcuts card holds the window shortcuts under a filter with Reset to defaults, its drop-downs and shortcut fields sharing one width — Stop generating (`Esc`), Search in chats (`Ctrl+F`), Open settings (`Ctrl+,`), Toggle sidebar (`Ctrl+B`), Toggle panel (`Ctrl+J`), Full screen (`F11`), Screenshot (`Ctrl+Alt+Q`), Previous/Next chat (`Ctrl+Alt+Up`/`Down`), Locate current chat (`Ctrl+Alt+L`) and Voice input toggle (`Ctrl+D`) — saved to `config.json` and applied without a restart. Four optional settings sit below Notifications: Persona (free text appended to the system prompt, empty by default), Instructions (edits the user AGENTS.md from Settings), Follow-ups (off by default; asks the model for 2–3 next steps shown as buttons under the reply) and Show file changes in steps (on by default); long-term memory notes can now be added, edited and forgotten in Settings › Model. With the defaults the prompt and the reply rendering are unchanged.
- Library: a new optional tool group `library` (off by default, `tools.library`) adds four tools. `library_add` stores a URL (optionally crawling the same site within a page limit and delay), or a workspace file, under `.yy/library/`, deduplicated by content and by URL, and returns a `lib:<id>`; `library_search` matches every word across titles, tags, summaries and bodies with an optional tag filter; `library_open` reads an item by `lib:<id>` with line numbers (default 120 lines, up to 400) for citations; `library_index` rebuilds the index from the saved entries. `library_add` and `library_index` ask for approval and cannot be remembered; `library_add` URLs follow the same host and plaintext rules as `fetch_url`. `fetch_url` and `library_add` share a web client that retries once with classical TLS curves when a server stalls the handshake (and remembers that host for the rest of the process), and decode GB2312/GBK/GB18030 pages named in the response header or `<meta charset>`; `fetch_url` no longer returns empty text for pages that contain `<script>`, `<style>` or comments. The full tool surface grows to 49 tools / 15,601 schema characters while the default surface stays 14.
- Approval binding: a dialog answer now covers only the call it was shown for. Each turn keeps an in-process table keyed by the tool call id that records the tool name and the SHA-256 of its arguments (JSON arguments are canonicalized with sorted keys and no extra whitespace); an Allow answer signs a grant valid for 2 minutes, and the guard checks and consumes it once just before the call runs. A call whose tool or arguments changed, a replayed or expired grant, or a call the person denied or let time out is refused (`approval refused: ...` returned to the model and a rule-refusal audit entry written), and a changed-arguments probe burns the grant. Calls allowed by the mode or a remembered rule have no grant and run as before; grants live only in process memory for one turn. Each `approvals.json` record now carries `args_hash`.

- Model endpoints and the settings window: the Model page now lists every configured model (name, model and endpoint host, the active one marked, Add model / Edit / Delete on each row, the list scrolls when long) and clicking a row makes it active; Add model and Edit open a dialog of their own that saves on its own (the address must start with http:// or https://, the model is required, the context window is checked, a duplicate name or address with model is refused, the saved key is masked and an empty key field keeps it), a changed form refuses Escape and a press outside while Cancel discards it, Delete asks first, the last model cannot be deleted, and deleting the active one falls back to another model; each model keeps its own endpoint address, API style, model, context window, reasoning effort, retry model and DPAPI-sealed key (in auth.json under its entry ID; config.json holds the list and the active mark, never a key), an older single-model config migrates to the list on first read, the composer's model menu lists the models and switches endpoint and key, `/model` lists them, and the settings sheet moves by its title bar and resizes from its corner grip (880×620 at first, at least 720×520, kept inside the window, centered again when reopened), dragging by the title bar keeps the plain arrow pointer and the corner grip draws nothing (only the resize pointer shows when the pointer is over it); the change summary under a reply starts open and lists every changed file, its taller title folds it to the title row alone and opens it again, and its bottom-right button Open in panel opens the Changes tab; ask_user accepts several questions shown one at a time with back and next arrows and a step counter at the top right, keeps each step's answer, and returns every answer to the model together, one `N) question => answer` line each; the answer under the step shows each question on its own line with its answer on the next line, and the step names how many questions were asked; turn snapshots, change lists and undo skip dependency, cache and build output folders (`.npm-cache`, `.yarn`, `.pnpm-store`, `.venv`, `__pycache__`, hidden folders named like a cache, `dist`, `build`, `out`, `coverage`, `target`), while older snapshots that listed them still restore; the question rail no longer sits over messages on a narrow chat (the thread and composer keep room on their right for it), the diff viewer's own vertical scroll bar (with the green hunk marks it drew beside the code) is covered by the app's own column, while its horizontal bar stays along the bottom for lines wider than the viewer, the Compare versions… button picks any two versions of a file to compare, picking the split diff view widens the panel toward 720 where the window allows and the divider between the two sides keeps the share it was dragged to when the viewer is made anew, and the chat column can shrink to 420 (down from 500): under 536 DIPs the composer drops the labels of its icon buttons so Attach, Voice and the worktree picker stay inside the narrow column and the send button never slides under the panel or the question rail, and the background task strip above the composer starts folded to a pill showing its title and running count: clicking it opens the card that lists every background task (a chat turn still in flight or a local command) with its stop button, and the header's × folds it back to the pill. Quitting yy or closing the window while documents in the editor have unsaved changes asks first: Discard and continue drops the edits and quits, Cancel stays (a file saved with CRLF line endings no longer looks edited). The diff viewer draws its own scroll bar beside the code (a rounded thumb you can drag, a click on the track jumps there and keeps dragging, the wheel scrolls over it too, and the thumb follows wheel and key scrolling) without bringing back the green hunk marks; the changed-files list and the diff below it are split by a draggable divider (the list starts at 172, can shrink to 58, the diff keeps at least 120, the list never grows past the rows it holds, and a double-click on the divider puts it back), and expanding or folding a file's timeline in the list leaves the diff and its scroll position where they were. A Minimap switch on the General page (off by default) trades the scroll bars of the editor and the diff viewer for minimaps, one at a time: when on, the editor hides its own scroll bar and shows a minimap beside the text (syntax colors, the viewport marked, click, drag and wheel scroll the text), and the diff shows a minimap of the file's lines with the change marks over them and a draggable viewport frame in place of its scroll bar; when off, both show their scroll bars and no minimap.
- Scheduled tasks page: two new sidebar buttons at the bottom open the Schedules and Library pages. The Schedules page (Schedules / Run history tabs) shows each schedule as a card with its prompt, its timing (`every 30m`, `daily at 08:30`), Active/Paused state and a switch that pauses or resumes it, plus Run now, Edit and Delete; filter chips count All / Active / Paused; New and Edit open a form (prompt, every interval or daily at HH:MM, continue the same chat) that refuses an empty prompt or a bad time; each run, ok or skipped with its reason, is recorded in `schedules.json` (the latest 100) and listed in Run history; `/schedule` and existing `schedules.json` files keep working.
- Library page: groups Recent / My items, a type filter (all types, web page, file), a search box and New (add a web address or pick files) list the chat folder's `.yy/library` items with name, type, location and fetch time, open an item's Markdown in the panel, and leave a folder without a library untouched until something is added.
- Artifacts and reply links: artifact cards for `.ps1`, `.bat` and `.cmd` files offer Run in terminal in their context menu, starting a terminal tab in the script's folder (`cmd /c` for batch files; `.ps1` scripts use PowerShell 7 when installed - found on PATH or in its default install folders - and Windows PowerShell otherwise, with `-ExecutionPolicy Bypass -NoExit -File` so the shell stays open after the script to read errors); a file's path sits on its own tinted strip so it stays readable beside the badges, and resting on a file link in a reply shows the file's full path, with a context menu offering Open, Open folder, Save as..., Share (copies the path) and Add to chat; web links offer Open in browser and Copy link; an attached file joins the composer as a pill showing its name (its folder as the tip) with a × to drop it and a click to open it in the panel, the send button works with attachments alone, and the file's text is sent with the message; the settings drop-downs are narrower (160 DIPs, the Library type filter 132) so they leave room beside them.

- Chat search v2: `/search` now requires every unquoted word (AND) and keeps `"quoted phrases"` as one phrase, also matches chat titles (marked `title`), reports up to three snippets per message with every matched word highlighted, keeps at most 200 hits with a `Showing first N of M matches.` footer, groups hits by chat with foldable headers and clears the panel on close; the scan runs in the background and `Esc` cancels it (`Search cancelled.`); compaction archives the turns that leave the window to `transcript.archive.jsonl` (deduplicated by message hash) so they stay searchable, a hit from the archive says the turn was compacted out of the window, and `--tools` also searches saved outputs (`outputs/pruned-*.txt`) while skipping `journal.jsonl` and `transcript.last_good.json` so one match is not counted twice.
- In-chat find and `search_chats`: `Ctrl+F` opens a find bar above the composer for the current chat (case-insensitive, `n/m` count and snippet, `Enter` / `Shift+Enter` step, `Esc` closes and returns focus, the matched turn is highlighted and scrolled to) while `Ctrl+Shift+F` still fills `/search ` into the composer; the new read-only `search_chats` tool (core group, also listed in `/plan`) searches past chats by words (every word must match, quoted phrases allowed) across titles, messages, archived turns and optionally tool data (`include_tools`, `include_side`, `limit` 1–20, default 10) and returns the chat id, turn and a one-line snippet of at most 160 characters. The full tool surface grows to 50 tools and the default surface to 15.
- Shell rules on Windows: when the detected shell is PowerShell 5.1 or pwsh 7, the instructions end with a compact block of rules measured on Windows 10 (no `&&`/`||` in 5.1, `curl`/`wget`/`sc` aliases, `>` and `Out-File` encoding, `-LiteralPath`, `-eq` on arrays, `ConvertTo-Json -Depth`, `$LASTEXITCODE`, `Start-Process`, `Invoke-WebRequest -UseBasicParsing` in 5.1, `$ErrorActionPreference` with native stderr); bash sessions get the same prompt as before, and the golden prompt fingerprint stays shell-free.
- Prompt and working rules: `/plan` now asks for assumptions, ambiguities, trade-offs and how each step will be verified; the `/init` AGENTS.md starter template adds four working rules (state assumptions before acting, prefer the smallest change that works, verify before claiming done, keep the user's language and format); the prompt tests pin the `Library` group, the instruction budgets and the 50-tool full-open line.
- CI and tests: CI adds a `mobile` job that runs `go test ./mobile` in the separate `mobile/` module, a `Test (linux-amd64)` job for the platform-neutral packages, a coverage profile with a per-package ratchet (`scripts/coverage_ratchet.py`, baseline `scripts/coverage_baseline.json`, 1.0 point tolerance), an advisory static-analysis job (`staticcheck`, `govulncheck`), a PR-triggered advisory visual-baseline job and a `darwin/arm64` cross-build; the race job locates `gcc.exe` before running and covers `./cmd/...`; a nightly workflow runs race, short fuzz targets (`FuzzExplain`, `FuzzShellSegments`, `FuzzDecode`) and `govulncheck`; dependabot watches the root and `mobile` modules and GitHub Actions; `cmd/yyrelay` gains its first tests (`main_test.go`) and `scripts/auto-pr/test_scripts.py` covers `risk_tier.py`, `guard.py` and `gh.py`; prompt and transcript gain benchmarks.
- Side-effect repeats: the duplicate check compares the write against the earlier call in ledger order instead of by timestamp, so an edit finishing in the same clock tick as the bash call before it still counts as a write and the edit-then-rerun loop runs again.
- Diff panel and interface polish: the full-path tip on a file link in a reply now brings its own card (background, border, rounded corners and shadow) so the path stays readable in both themes; the diff minimap no longer paints a change as a solid block across its column - each change gets a faint tint over its lines with a narrow solid bar at the column's left edge (green for added lines, red for removed ones); the activity strip above the composer shows only the spinner, the running step's name and the turn meter (its rotating self-descriptions are gone); and picking the split diff view folds the sidebar away for as long as the split view shows and widens the panel to 720 where the window allows, so the divider can be dragged across a wide range, and restores the sidebar (with the panel kept inside the remaining room) when the view returns to unified, another panel tab opens or the panel closes.
- PowerShell 7 default, one terminal menu entry and `.pydeps` snapshots: script artifact cards offer a single Run in terminal item (the separate Open in terminal item is removed), running `.ps1` scripts with PowerShell 7 by preference (`-NoExit` keeps the shell open afterwards so errors stay on screen); PowerShell 7 is found in its default install folders (the Store `WindowsApps` alias folder and `Program Files\PowerShell\7`) even when the process PATH omits them, and panel terminal tabs opened without a command prefer PowerShell 7 too; turn snapshots skip the `.pydeps` folder (`pip install --target .pydeps` dependencies) so an oversized native `.pyd` there no longer fails the snapshot, stops recording skip markers and stops the every-turn "no workspace snapshot" toast, while `/undo` leaves `.pydeps` files alone.

- Review fixes, network and tooling: network rules normalize hosts the same way everywhere (`policy.NormalizeHost`: lower case, no trailing dot, no IPv6 brackets, canonical IP form), so `2001:0db8::1`, `[2001:db8::1]` and `2001:db8::1` match one another, a bracketed IPv6 URL in a shell command is matched as a whole (its port and path survive), and the ssh tool and the network policy share one `~/.ssh/config` resolver (`policy.SSHConfigFor`), so an alias's `HostName` is judged along with the alias. Shell network targets now include the scheme-less targets of `curl`, `wget`, `nc`/`netcat`, `ftp`, `scp` and `sftp` (`user@host:port` and `[v6]:port` understood), and a scheme-less target is treated as plain http. Shell write detection now also counts the PowerShell aliases `sc`, `ac`, `clc`, `ni`, `cpi`, `mi`, `rni` and `ri` as writes. `FetchText` checks the first hop against `guard.DecideHost` as well as every redirect (so `fetch_url`, `browser_open` and `run_script`'s `fetch` refuse a denied host even when no approval dialog ran) and truncates on a rune boundary; the calculator's `%` operator uses `math.Mod` so fractional operands keep meaning (`5.5 % 2 = 1.5`). `tools.TimeoutFromSeconds` bounds `timeout_s` as an integer before multiplying so a huge value cannot overflow into a negative or tiny timeout (used by bash, ssh, background tasks and `yy mcp`), and `transcript.ValidSessionID` rejects a session id that is not one safe path element at the storage entry points (`SessionDir`, script output folders). `seal.writeAtomic` now fsyncs before renaming.
- Review fixes, durability and remote control: the device store writes `devices.json` atomically (temp file, fsync, rename) and signs it after the write; a write or signature failure restores the previous file and its signature and leaves memory untouched, `Revoke`/`SetScopes` return `(bool, error)` and only audit or notify after the write succeeded (the settings page shows a toast on failure), and a pairing code is reserved before the device is written and consumed only after that succeeded, so a failed write no longer burns the code and a concurrent pairing gets 409 (`ErrPairBusy`). The circuit breaker lets only one trial call through when the cooldown expires (further calls wait out the remaining cooldown, and a trial that never reports back expires after one more cooldown), and `WrittenSince` counts a successful `bash` call as a write. The low-integrity profile seeds `seal.key` from the normal profile so files it signs still verify after a switch. Management endpoints reached over loopback now also require the per-process admin token (`X-YY-Admin`, compared in constant time), so a sandboxed child process on this machine can no longer list or revoke devices; the phone keeps using its device token. README states 112 red lines and `TestRedlineTableCountMatchesDocs` pins the table to that number; `docs/security.md` describes the new rules and the admin token, and `budget.txt`/`facts.md` are updated. Tests: `TestDeviceStoreWriteFailureKeepsState`, `TestDeviceStoreSignatureFailureRollsBack`, `TestPairWriteFailureDoesNotBurnCode`, `TestPairStateSingleFlight`, `TestLoopbackManagementNeedsAdminToken`, `TestBreakerOpensAndRecovers`, `TestWrittenSinceBashRewrite`, `TestCopiedSealKeyVerifiesSeed`, `TestRedlineTableCountMatchesDocs`.

- Handover: the new `/handover` slash command asks the model once to turn the current main chat into a handover document another session or person can take over from: it writes `handover.md` into the chat's working folder (project, worktree or default workspace) with five sections — Objective; Important Details (角色边界 / 环境约定 / 可用工具链); Work State (Completed / Active / Blocked); Next Move; Relevant Files — and sends the model the chat transcript (messages older than 100,000 runes are dropped from the middle) plus deterministic session facts (working folder, project trust, worktree branch, model, approval mode, session modes, mounted tools, date). The answer is written only when all five sections are present (heading depth and case ignored, one outer code fence stripped); a failed call or a missing section leaves an existing `handover.md` untouched, and a new one replaces it atomically after token-like secrets and URL credentials are masked. It refuses while a run is in flight, in a side chat, without an API key or in an empty chat; it adds no tool, storage or prompt change, and its one model call stays out of the transcript and its meter.

- Custom commands and in-chat tips: the repository ships four project commands in `.yy/commands` (`/wbs`, `/retro`, `/adversarial-review`, `/newcomer-review`) that expand `$ARGUMENTS` and show their description in the `/` menu when the folder is trusted; the empty chat lists three command pills under the capability cards that fill the composer without starting a turn, and the composer placeholder turns over with the chat while its accessible name stays `Ask a follow up`.
- Verification loop and flaky commands: `scripts/verify_fast.py` runs gofmt, `go vet ./...`, the architecture gates and the tests of the changed packages (a changed `internal/app` runs its three CI gate tests instead of its whole suite; the first failure stops the run; `--list` prints the commands), `scripts/verify_full.py` adds `go test ./...` with a 30-minute timeout plus the mobile tests and build, and the `/init` AGENTS.md starter asks for the fast and full commands to be written down; a bash command whose exit code changes within one run (same folder, same words) gets a note on its result that it looks flaky and should be reported instead of retried for a pass, while timeouts are not compared.
- Chat controls: the thread floats a round down-arrow button at its bottom while the reader is scrolled away from the end; clicking it returns to the latest message and follows the end again, and it hides once the end is back in view. The composer's top edge is a drag handle (a short grip mark with the vertical resize pointer): dragging it up or down resizes the input between one line (32 DIP) and the smaller of 320 DIP and 45% of the window, double-clicking it lets the field follow its text again; the field starts one line high and still grows with its text up to eight lines while it was not dragged, and a dragged height stops at the limit when the window shrinks.
- Approval preview and same-model retry: the approval dialog now shows the changed lines of an `edit_file` or `write_file` call before you answer — `-` lines for removed text and `+` lines for added text, secrets masked, tabs flattened, each line cut at 96 characters and at most 8 lines with a note when more were left out (other tools show no preview). When no separate `retry_model` is set, a model request that fails with a transport error, a 5xx or a non-quota 429 is retried on the same model up to twice (waiting for `Retry-After` up to 10 seconds, otherwise 800 ms to 2 s jitter), stops at once when the turn is cancelled, and never retries quota 429s or 400/401/403; a configured `retry_model` keeps working as before and the two do not stack.
- Composer history and model presets: pressing `Up` in the composer walks back through the last 20 sent messages and `Down` walks forward, the draft you were typing is restored when you pass the newest one, the `/` and `@` menus keep their own arrow keys, and any other key ends the walk. The model editor lists seven provider presets (OpenAI, DeepSeek, Qwen, Kimi, GLM, SiliconFlow, OpenRouter) that fill in the address and API style on click, and a Test connection button asks the endpoint's `/models` with the key (the saved key when editing and the field is empty), reporting how many models it lists or the HTTP status with a masked error message.
- Batch-delete protection, review and recap: a shell command that would delete 50 or more existing files now asks for confirmation even in auto mode (unsafe mode does not ask, red lines still refuse first), the approval preview names the files a deleting command targets and notes that an existing file is saved to the file history before it changes, each chat keeps its own unsent composer draft across switches, `/review [risk|tests|simplify] [focus]` opens the read-only side chat with a review brief, and `/recap` summarizes the chat's questions, replies and changed files locally without calling the model.
- Project ignore file and long paste folding: a workspace can drop a `.yyignore` (at most 64 KiB, a predictable subset of `.gitignore`: `#` comments, a trailing `/` for folders only, a leading or middle `/` anchored at the workspace root, `*` and `?` within one segment, `**` across segments, `!` to re-include with the later rule winning) and the ignored paths stay out of turn snapshots, change lists and `/undo`, `rg` searches (passed to ripgrep as an extra ignore file on top of its own `.gitignore` and hidden-file rules) and the `@` file list (re-read when the file changes); ignoring only narrows read-only traversal and is not a security boundary — a path named directly can still be read, written or run through the usual approval rules; pasting more than 1500 characters into the composer folds the text into a pill above the input showing its character count, which can be expanded back into the input (merged with the draft), removed, or sent with the message — a message carrying folded text is never read as a slash command, while short and image pastes work as before.
- Plan cards: a `/plan` turn now saves its plan to `.yy/plans/plan-<chat>-<turn>.md` in the chat's workspace and shows a plan card under the reply with a state pill, the plan path, an inline preview of the first fenced diff block (`-` removed lines, `+` added lines, file headers and hunk markers as context, at most 12 lines with a note when more were left out) or the text preview, and Approve and run / Keep planning / Open plan buttons. Approving turns plan mode off, marks other pending plans as kept, sends the plan path to the model and runs it with the full tool set; Keep planning leaves plan mode on; the plan-mode instructions now ask for a fenced diff block.
- Write self-correction: a failed `write_file` or `edit_file` the model can fix on its own — an unread overwrite, a missing file, a folder target, a file too large, a sandbox denial or protected `~/.yy` or path-rule refusal, and an empty, unchanged, missing or ambiguous `old_text` — now returns the error with one deterministic `Next step:` hint; the same failure again in the same turn tells the model to stop retrying and report to you. The correction never bypasses approval, the sandbox or the read set: the model still makes a new call.
- Model switch while running: `/model` and the composer's model menu now queue a switch while a run is in flight and apply it once the last run finishes (a toast says it switches when the current run finishes), so the streaming turn and the approvals it already bound stay on the old model.
- Live voice transcription: while recording, the composer updates about every 1.2 seconds with a transcription of the last 30 seconds of audio, keeping the draft typed before recording and stopping once you edit it; the final transcription replaces the live text when recording stops, and nothing is sent to a custom endpoint before its confirmation.
- Trash-style delete interception: a plain delete command (`rm`, `del`, `erase`, `rd`, `rmdir`, `Remove-Item`, `ri` with known delete flags and literal workspace paths) now moves its targets to `.yy/trash/<timestamp>/` with relative paths and a manifest instead of deleting them, reports the entry id and how to restore it, and moves everything back if any move fails; `/trash [list|restore <id|latest>|empty]` lists, restores or empties the trash (refused while a run is in flight, and a restore is refused as a whole when a target exists again). Commands with pipes, redirection, separators, wildcards, variables or command substitution, paths outside the workspace, `.yy` itself, missing targets and `find -delete` go to the shell as before; approval, sandbox and red lines still judge the original command first, and the trash is an execution-layer improvement, not an isolation boundary, with `.yy/trash` kept out of snapshots and `/undo`.
- Long tokens in bubbles: a message holding a token too long for the bubble — an API key, a long URL or a path with no spaces — now breaks between any characters and stays inside the bubble's width (only messages with such a token change; ordinary words and CJK text keep word-boundary wrapping).
- Thread and composer height: when the composer is dragged taller or the thread gets shorter for any other reason, a reader who was at the end stays at the latest message, and one who scrolled up stays where they were (the down-arrow button returns to the end and follows it again).
- Context meter after compaction: the meter under the composer now shows the compacted count as soon as compaction finishes in the middle of a run, together with the note above the reply, instead of waiting for the turn to end; the count is the local estimate until the next reply reports the provider's input tokens.
- Thread back to the start of a message: while the message at the top of the thread starts above the view (a long reply at its end, or one scrolled part way through), a pill with an up arrow appears at the top of the thread — Back to the start of this message — and clicking it scrolls that message's start to the top and stops following the end; it hides once the message starts the view.
- Dangerous permission commands: ACL, ownership and integrity-label changes (`icacls` with `/grant`, `/deny`, `/remove`, `/reset`, `/setowner`, `/setintegritylevel`, `/inheritance` or `/restore`, plus `takeown`, `cacls`, `Set-Acl`, `chown`, `chgrp`, `setfacl`, and recursive or setuid or broad-write `chmod`) now count as dangerous commands: outside `unsafe` they ask and cannot be remembered for the session, and in `unsafe` the step notes them; a plain `chmod +x` or `755` on a work file stays ordinary.
- A failed turn keeps its progress: when a model request fails for good, the turn stops with a failed-turn note and its tool results stay in the history for the next message, instead of discarding what the turn already did.
- Mid-turn compaction: a long turn compacts its history between model calls once it nears the context threshold (the same tiers as the turn-start compaction, a pass that still leaves the history over the threshold is not retried that turn), so the turn does not run out of context mid-task; the swap is noted above the reply and the context meter updates at once.
- Cost and prices: the built-in price table now carries DeepSeek V4.1 Flash (and the retired v4-flash alias names, 1M context) plus DeepSeek V4 Pro, so the per-turn cost cap and the context window apply to the default model; a model without a price logs one warning per turn that its cost is unknown and the cap cannot trigger.
- Model log: each model-call log line names the endpoint host and a fingerprint of the request's first message (hash, byte length and message count) so a prompt-cache drop can be traced to an endpoint or prefix change; the turn-done line reports the turn's own input, cached share and output tokens instead of the chat totals.
- Gateway errors and retries: a failed answer whose body is not the API's error object (an HTML page from a gateway or proxy) is decoded into a readable error and counts as a transient failure; a transient failure is retried on `retry_model` once when configured, otherwise on the same model up to 4 times (5 requests), waiting for `Retry-After` (capped at 30s) or a jittered backoff of 0.8–2s doubling per attempt up to 20s; the chat shows "Model request failed (...); retrying in ... (attempt n/m)" while it waits and clears it on success.
- Tool budget: the per-turn tool budget now starts from `tools.max_calls_per_turn` and shrinks as the context window or the turn's cost cap fills (full up to 50%, down to 6 calls at 100%); at 70% of the effective budget the harness appends a wrap-up note to the tool result so the model finishes and answers.
- Refused reads: a `read_file` refused because the path is outside the workspace now says how to move forward (read a path inside the workspace, or open that folder as a project or switch the sandbox mode), and a repeated identical failure tells the model to stop retrying.
- OS sandbox and yy's own folder: the sandbox refuses a writable folder that contains the folder holding the running `yy.exe`, because the inherited Low label would make the next launch of yy run at low integrity and switch to the `LocalLow` profile; a folder already labeled Low is restored with `icacls <folder> /setintegritylevel (OI)(CI)M`.
- Page fetch etiquette: `fetch_url` now reads the site's `robots.txt` before fetching (the `*`/`yy` groups, longest prefix wins; fetched once per host and cached for the process, with a missing or non-200 `robots.txt` allowing every path). A disallowed path is refused with `<url> is blocked by robots.txt` and the page is never requested. Two page fetches to the same host are kept at least one second apart, and `run_script`'s `fetch` follows the same rules; the parser, cache and limiter live in the new `internal/webrobots` package shared with `library_add`.
- Compaction memory and limits: the summary now carries seven sections — a new Hard Facts section keeps exact values such as paths, commands, error texts and numbers, and a value in the previous summary's Constraints or Hard Facts that the new summary drops is copied back verbatim (a label that is still present counts as an update), with line and character caps per section; the summary ends with a `<compaction_archives>` block naming the chat's `transcript.archive.jsonl` and saying the summary is lossy so exact paths, commands, errors and tool outputs should be grepped or read from the archive; after a summary older tool results become one-line markers (the newest tool output stays whole and the newest turns are never touched), reusing the file the prune layer already saved; and a provider refusal that names its maximum context length (or only the refused request size, taken at 85%) clamps the compaction window before the forced summary, keeps the bound per endpoint and model in `~/.yy/context-limits.json`, and applies it from the next agent build on.
- Memory rules: each memory note now records a `source` (user, tool or assistant), and a model write can never overwrite or merge a note the person stated (a `source: user` write is refused and counted, and `/memory` reports how many model writes were refused this session); hard literals in a note — paths, ports, error codes, version numbers and multi-digit numbers other than recent years — must appear in the conversation the note was written from, otherwise `memory_write` refuses it and names the missing value (the person's messages and tool results count, the model's own replies do not); every overwrite, delete or tidy rewrite first archives the previous copy under `_archive/versions/` and links it with a `supersedes:` line, and `/memory versions <name>` lists the archived copies; the `<memory>` block lists only notes relevant to the current message (a term in the name, description or body) and says so when nothing matched instead of filling the 4 KB index, and `/memory tidy` merges only model-written notes and checks the merged text against the notes it came from.
- Change and diff experience: a file call in the chat (write_file or edit_file) shows an inline diff right under the step — the changed lines with line numbers and syntax colour, two unchanged lines around each change, at most 20 lines in a block at most 360 px tall that scrolls inside itself and points at the Diff panel for the rest; its header names the file with `+N`/`-N` counts and folds the diff away and open again, and clicking a line quotes it into the composer as `> path:line text` (the old draft is kept above, a new line follows for the comment); the change list under a reply now shows each file's folder relative to the chat, its own `+N`/`-N` counts and a kind pill (code, test, mock, generated, docs, other, by path conventions), and hovering the title lists the turn's composition (`code 2 · test 1 · docs 1`).

## 0.2.1

Hardened red lines, approvals and compaction, with a faster, more honest test gate.

- Red-line bypasses: command text is normalized before matching red lines, so `$IFS`/`${IFS}` word splitting and backslash line continuations no longer hide a destructive command, and `Start-Process`/`saps` inner commands are unpacked and checked recursively (for example `Start-Process cmd -ArgumentList '/c','shutdown','/s'` is refused like `shutdown` itself). The red-line table grows from 106 to 112 cases and `TestSecurityCommitments` adds the new spellings.
- Shell writes outside the workspace: `.NET` write calls (`[System.IO.File|Directory]::WriteAllText/WriteAllBytes/Create/Copy/Move/...`) and PowerShell `-Path:`/`-LiteralPath:`/`-Destination:` values now count as shell writes outside the workspace and ask, naming the target; bounded writes stay in the ask tier.
- `fetch_url` credentials: a URL that looks like it carries a credential (`token=`, `password=`, `key=`, `secret=`, `.env`, `id_rsa`, ...) asks in every mode but `unsafe`, even in `auto`, and cannot be remembered for the session or always allowed.
- Path rules fail closed without a root: `approval.DecideCall` runs the path rules even when the workspace root is empty, so floor rules (system folders, keys, yy's own data) still refuse and an unmatched write asks instead of silently passing.
- Compaction: a prune-only pass keeps the original `<context>` message instead of stacking a fresh copy after it; a hard collapse without a summary no longer silently does nothing — it keeps the system groups and the newest messages and inserts a `[Summary]` notice that the older history was dropped without a summary; a forced compaction now collapses when a summary is present instead of stopping at the summary tier.
- Gates: `internal/archtest` counts only git-tracked files under `internal/` and `cmd/` (with a tree-walk fallback outside a checkout), so untracked probes no longer move budgets or facts; raising a line budget requires a note in the comment block above the entry and `TestBudgetRaisesCarryNote` checks that the last arrow matches the entry and carries a reason.
- Test gate: `TestGoldenEval` runs the three real `go test` verification cases only in the first pass and replays their recorded outcome in the other two variance passes and the regression pass (7 real subprocesses instead of 28); `TestHookRunsAreAudited` waits for the reply text with a deadline and `waitTurnDone` requires the visible text to hold still for several frames; CI, framework-check and release workflows raise `go test` to `-timeout 30m`.
- Docs: `docs/security.md` records the new red-line and approval behavior, and that a failed transcript save is logged to `yy.log` without an in-chat alert (the next start reads the last saved version).

## 0.2.0

A minimal default tool surface driven by one group table, with switches for the optional groups.

- Tool groups: a new leaf package `internal/toolsurface` is the single source of truth for the tools yy offers — the core group (files, `bash`, `rg`, `calculate`, `fetch_url`/`web_search`, `now`, `ask_user`, background tasks) is always on, and browser, desktop (Windows only), memory, remote (SSH), script, install and research are optional groups. Tool mounting, the prompt's tool line, the settings switches, the approval tests and `docs/generated/facts.md` all read the same table.
- New defaults: a fresh config mounts only the core group (measured 13 tools and 3,424 schema characters, down from 43 tools and 12,716 characters with every group on). Turn a group on in Settings › Model › Tools or with `tools.<group>` in `config.json`; `tools.web` now only switches `fetch_url` and `web_search` (the browser group is independent), and `tools.memory` takes priority over the old `memory.enabled`, which is still read.
- One-time migration: a `config.json` without `tools.migrated` moves to the core surface once, writes `"migrated": true` back (in the same write as the legacy API-key and hooks rewrites) and says so once in a toast; groups you want back can be turned on in Settings › Model › Tools.
- Settings: the Model page has a Tools card with one foldable card per group — a click on the group title opens and closes the list of its tools (each with its name and description in the interface language; desktop is greyed out and marked Windows only outside Windows) and the switch sits at the right of the title; saving writes `tools.<group>` to `config.json` and the next run mounts the new groups. The schema-size hint under the card is gone; the schema budget stays in `tools_schema_test.go`.
- Eval: golden cases can declare the tool groups they need (`tool_groups`); `26-memory-global-ask` declares `memory`. Its cases hash changed, so the baseline has a new fingerprint (`885284dff9c87746`); the prompt version is unchanged and all 30 cases pass. The previous fingerprint stays in the baseline.
- Docs: README's tool table is grouped by switch, `docs/security.md` states the default core surface and the group switches per tool and approval path, and `docs/port-design.md`'s scope note and package layout follow the group table.
- External tools under the same red lines: `policy.Explain` now unwraps MCP gateway (`call_tool`) and agent-desktop compact arguments (`desktop_act`/`desktop_observe`/`desktop_batch`) before checking yy's red-line table, so `mcp__<server>__desktop_type {"text":"rm -rf /"}` or a forced shell chord is refused like the built-in tool; `headed:true`, `desktop_sandbox-exec` and `force:true` chords are hard refusals. A `bash` command that runs `dbx`, `playwright-cli` or `agent-desktop` is graded by subcommand: read-only forms run, database writes, clicks, typing, installs and deletes ask outside `unsafe` (also in `auto`), and `dbx --allow-dangerous-sql` is refused (`DBX_DANGEROUS_SQL`); ordinary commands are untouched.
- Approval labels and audit redaction: MCP approvals show `mcp <server> <tool>` without the arguments, the `desktop_keyboard type`, `desktop_uia set_value`, `desktop_clipboard set` and `browser_type` labels name only the target (the typed text stays in the detail line), and `research` shows just `research`; `audit.Sanitize` masks `user:pass@` URL credentials and more key shapes (`sk-`, `ghp_`/`github_pat_`, `xox?-`, `AKIA`, JWT, `Bearer`, `Authorization`, `api_key=`, `password=`) before the 300-character cut.
- MCP servers can be switched off one at a time: `mcp_servers.<name>.enabled: false` (missing means on) hides that server from tool mounting and from the `<mcp>` context block, `/mcp` marks it `(disabled)`, `/doctor` shows how many are on, and `yy mcp enable|disable <name>` plus a per-server switch in Settings › Model write the field; `mcp.mount_tools` stays off by default.
- `docs/security.md` carries `<!-- commitment:* -->` anchors on its key promises, and `TestSecurityCommitments` checks each anchor against the code (default `network`, tools that can never be remembered, `pre_tool` refusal, the OS sandbox for `bash` under `workspace_write`, unsigned `config.json`/`hooks.json` being ignored); deleting an anchor or changing the behaviour fails the test. `TestRedLineMatrixAcrossToolGroups` checks that red lines still refuse under every combination of tool groups and approval modes.
- Golden eval now covers the tool surface and the external surfaces: a new `request_not_contains` expectation lets a case pin text that must stay off the wire, so `default-tools-absent` proves the default request carries no `browser_`/`desktop_` names; `desktop-on`, `desktop-off`, `browser-on` and `browser-off` prove each switch mounts only its own group; and `browser-headless`, `browser-eval-approval`, `desktop-redline` (Win+R refused), `research-subagent` (read-only report back) and `mcp-direct` (small server unlocked through `request_tools`) cover the external surfaces offline. The baseline has a new fingerprint; the earlier ones stay.
- CI: a required `Gates` job runs `internal/archtest`, `internal/eval`, `internal/approval`, `internal/toolsurface` and the `TestDefaultSurfaceBudget` / `TestToolSurfaceMatrix` / `TestSecurityCommitments` app invariants on every push and pull request; the visual baseline job now runs only when dispatched by hand (`workflow_dispatch`).
- `docs/generated/facts.md#tools` now reports both surfaces: `tools.default` / `tools.default_list` for the trimmed default and `tools.all` / `tools.all_list` for every optional group on, next to `tools.native` / `tools.list`.
- Artifact preview is now an untrusted surface: a model-written HTML or SVG file opens in its own Artifacts panel tab inside a separate WebView with `PageOptions{Untrusted: true, DevTools: disabled}` and is served from the `yyart://` scheme by a handler that only resolves registered ids, caps a file at 2 MiB and sends a CSP (`default-src 'none'`, `connect-src 'none'`, `frame-ancestors 'none'`), so the page can draw but cannot call Go methods, fetch, frame or navigate cross-origin. Before, an HTML artifact opened as a `file://` page in the trusted browser panel, where its scripts could reach Go methods; the browser's address bar still opens local HTML files, but never local SVG. Editing the file the preview is showing reloads it in place, cards carry a kind badge (Web page / SVG / Markdown) and, when the chat's turn snapshots kept the file, a version row (`v1`..`vN`, oldest first: one version per distinct content kept in a snapshot, plus the file as it stands now when it changed since the last snapshot, last six shown, undone snapshots skipped, worktree chats included) that refreshes on every edit, new snapshot and `/undo`, marks the version the preview panel is showing, and a chat reopened from its transcript keeps one card per file per turn.
- Artifact preview fixes: preview pages now load at `yyart://localhost/a/<id>/` and load the files beside the page by relative path (`/a/<id>/<rel>`, checked segment by segment, rejecting `..`, backslashes and symlinks, same 2 MiB cap, nothing outside the artifact's own folder); the CSP opens only `'self'` for images, styles, scripts, fonts and media (plus `data:` for images, fonts and media), so a snapshot version that references `logo.png` by relative path shows its logo like the current file. The preview reloads when a turn ends (including files changed through `bash`) or `/undo` restores files, when the same version button is pressed again, or with the new Reload button in the preview header, and card versions refresh at turn end; tests add `TestArtifactPreviewServesSiblingFiles`, `TestReloadOpenPreviewOnlyWhenShown` and `TestTurnEndRefreshesShellEditedArtifact`.
- Tests pin the preview boundary: `TestPreviewViewIsUntrusted` (Untrusted + DevTools disabled), `TestPreviewNeverUsesTrustedBrowser` (artifacts never load the trusted browser; local SVG is not an address-bar page), `TestServeArtifactBoundaries` (unknown id and oversized file 404, non-GET/HEAD 405, HEAD has no body, `frame-ancestors 'none'`), plus `TestReloadArtifactReloadsOnlyShownPage`, `TestArtifactVersionsFromSnapshots` and `TestArtifactVersionsWorktreeRoot`.
- Product discipline gate: `docs/product-discipline.md` states the product goals, the drift axes and the admission audit every change must answer — goal drift, security risk, cost, a delete/merge/retire list and a verdict (`admit`, `admit trimmed` or `reject`). The PR template gains a `Product discipline audit` section that `scripts/auto-pr/check_pr.py` requires to be filled in (missing, blank or placeholder answers fail the `PR evidence` job), and `internal/archtest`'s `TestProductCoreGate` locks the doc as active and indexed, the template and gate section, the `artifact-untrusted-preview` anchor in `docs/security.md`, and that only the core tool group is on by default.
- The artifact preview promise is now a security commitment: `docs/security.md` §3.1 carries `<!-- commitment:artifact-untrusted-preview -->` and `TestSecurityCommitments` checks that the preview WebView stays untrusted with DevTools disabled and that a local SVG never takes the trusted address-bar path.
- Remote control (plan A, off by default): Settings › Security › Trust & records gains a Remote access card that starts an HTTPS server inside the window process (loopback `127.0.0.1:8765` by default; any non-loopback address needs TLS, with an auto-generated self-signed certificate under `~/.yy/remote` when no certificate is given). Phones pair with a 6-digit one-time code and an Ed25519 key; `~/.yy/devices.json` stores only SHA-256 token hashes and is signed, and a tampered file ignores every device. Paired devices start with read+chat scopes, write and desktop control are switched on per device, and the remote MCP face exposes `yy_ask`/`yy_turn`/`yy_approve`/`yy_answer`/`yy_screen` plus the scoped workspace tools. Remote turns always run as AskAll (never Unsafe, never remembered/standing allows), the desktop dialog hides remember/always for them, the phone and desktop answer the same approval or question with the first answer winning, one prompt per busy chat waits in a queue, and `yy_screen` caps a capture at 200 KB while reporting the original screen size. A second device can follow a chat read-only. The embedded phone page uses a strict CSP, reads events with `fetch` SSE (polling fallback), and the card offers certificate paths, local IPv4 hints and a private-subnet-only firewall button.

- Optional context compaction tiers (`compaction.tiers`, off by default): instead of a single summary threshold, history is handled in three layers — at 50% of the window old tool results are pruned (the last two turns stay whole; older results keep their first and last three lines plus `…[N chars pruned]`), at 70% a six-section summary replaces the older turns, and at 90% the history hard-collapses to the summary, the system prompt and the newest four non-system messages. If the summary call fails the original history is returned untouched. `/doctor` reports the tier state; the config lives in `internal/app/compactconfig.go`.
- Optional bash working-directory tracking (`bash.cwd_tracking`, off by default): a `cd` in one `bash` command carries over to the next command of the same turn, as long as the directory stays inside the workspace; a `cd` that would leave the workspace (`~`, variables, globs, `..` past the root) refuses the whole command and leaves the directory alone, and the change applies only when the command exits 0.
- Hooks gained two events and per-hook controls: lifecycle events now include `post_tool` (runs after a tool, observe-only, with `YY_TOOL`/`YY_TOOL_ARGS`/`YY_TOOL_RESULT` truncated to 2,000 characters and `YY_TOOL_OK` = `1`/`0`) and `pre_compact` (before automatic or overflow compaction); each hook entry can set `matcher` (empty or `*` matches everything, a trailing `*` like `mcp__*` matches by prefix, otherwise an exact tool name; a hook that does not match never starts a process) and `timeout_seconds` (default 30 seconds). `post_tool` runs through the same OS sandbox, program blacklist and audit as `bash`; the settings hash list, `/doctor` and the audit event list cover all seven events.
- The read-only `research` subagent is confirmed off by default (`tools.research`) and its timeout is now covered by a test that shortens it and checks the run stops with an error report; the todo extension's per-turn list injection is pinned by a test (enabled: each turn carries the current list, disabled: unchanged).
- `docs/provider-breadth-evaluation.md` evaluates non-OpenAI-compatible providers (G8) and concludes to reject the work in this phase, with trigger conditions and a minimal path for later.
- The default tool surface is unchanged (same 13 tools and schema size); every P5 capability is behind its own switch and off by default.
- Settings › Security order and the audit startup check: the approval records now sit at the bottom of Approval and the audit log at the bottom of Trust & records. A startup check that cannot reach the audit state (its lock, key or trail file is denied or unreadable, e.g. a restricted folder) is reported as `Audit log unavailable` / `The audit log could not be reached` (审计日志暂不可用 / 无法访问审计日志) instead of claiming the chain failed its integrity check, while a chain that does not verify still says so; `audit.ErrUnavailable` separates the two and the headless warning follows it.
- Switching chats and starting yy no longer stall for seconds: the Diff tab's snapshot comparison rebuilt the sandbox path rules for every file of every turn (about 0.8 s per turn); the rules are now compiled once per workspace root for the whole comparison and for undo. The explorer, the terminal and the @ menu also read the chat's folder without asking git for the repository root on every switch.
- The sidebar hover highlight is visible again in the light theme: the hover color of the new chat button and of the PROJECTS and CHATS group titles was the same color as the sidebar itself. It is now one step darker than the sidebar (and stays apart from the field background in both themes), pinned by `TestHoverIsVisible` in `internal/ui/kit`.
- yy started at low integrity (for example from a restricted shell or sandbox host, where Windows denies writes to `%USERPROFILE%\.yy` and `%LOCALAPPDATA%\yy`) now uses its own profile under `%USERPROFILE%\AppData\LocalLow\yy`: the first launch copies the settings files (config, hooks and their signatures, approvals, standing rules, models, auth, `AGENTS.md`), `skills/`, `commands/`, `memory/` and `memories/` from `~/.yy`, while chats, snapshots, workspace, file history and the audit trail start fresh there; the signature and audit keys, session locks, native cache and mygo's data/cache/log folders follow the same profile. A normal launch still uses `~/.yy`; the low profile is a separate chat space and project folders outside it stay read-only for that process (`docs/security.md` §4).

- Side chat (`/side`), git worktrees and parallel research: `/side` opens a hidden, ephemeral, read-only conversation seeded with a compact brief, with its own read-only agent, a banner above the composer and cleanup on close or restart; `/worktree list`, `/worktree <branch> [base]` and an explorer toolbar dialog run a chat in a git worktree, and turning worktrees off is refused while any worktree is unmerged, dirty or in an unknown state; the `fanout` tool runs one to three read-only research questions in parallel with per-branch budgets, caps and approvals like `research`; reply style setting, reply actions and links, the selection bar, chat details and `open_artifact` round out the chat UI.
- Long-running harness S1–S4 and the verification loop: compaction tiers are on by default; the task ledger gains a digest index with a confirm protocol, `run_script` and pruned output spill full text to files, journal tool events, `state.json` and a recovery note; a ring-window loop guard stops repeated identical tool calls; a turn-level wall-clock budget, the unfinished-actions panel, incremental summary and `retry_model` keep long runs recoverable. After code changes the prompt asks for a verification run, `bash` output truncation keeps the tail, the ledger tracks files written since the last test run, three verification golden cases pin the loop and `yy eval` becomes a read-only subcommand.
- Adversarial review fixes (F1–F10, A1–A7): `policy` folds every spelling of the profile root variables (`$USERPROFILE`, `${USERPROFILE}`, `$env:`, `%VAR%`) before red-line checks, covers PowerShell storage cmdlets, `find -delete`, `xargs rm` and `truncate`, and fails closed on unresolved variables, `dd of=` and interpreter writes from heredocs or stdin; the sandbox resolves Windows directory junctions through `GetFinalPathNameByHandle`; `TruncateMiddle` hard-truncates at tiny budgets and prune markers count runes; snapshot skip markers are signed and `/undo` refuses across skipped or stale turns, lists removed files and shows skipped turns in the toast and `/diff`; the eval fingerprint includes Go version, platform, tool surface and module dependencies plus the judge model, and `yy eval -repeat N` applies the variance gate; the guard falls back to the last signed program blacklist copy when the live file is missing, unsigned or corrupt; worktree checks fail closed on git errors and deleting a chat keeps unmerged, dirty or unknown worktrees and branches.
- Eval hardening: `Check` reports every broken expectation (up to eight, joined, with a `…(+N more)` tail), `Run` bounds each case (180 s, raised from 60 s so a verify case's `go test` subprocess is not cut short on a loaded machine) and the whole run (10 min), cases can assert `transcript_not_contains`, and `44-tiers-prune` pins the prune tier end to end (a 20k tool output shrinks from 5,871 to 822 estimated tokens).
- One writer per workspace: a second chat in the same folder is refused with a message pointing at `/worktree` while another chat holds the folder's non-blocking exclusive lock (`internal/workspacelock`); read-only side chats take no lock and worktree chats use their own root; `/undo` is refused when another chat took or skipped a snapshot in the same folder after this snapshot.
- Result envelopes: `research` and `fanout` results start with a one-line header (status, model, tool calls, evidence count, usage, time), an evidence line naming what the subagent actually read, then the report; every run's record stores the full envelope JSON (including failed, stopped and empty runs), and usage that the provider did not report says so instead of zero.
- Multi-agent orchestration (`internal/orchestrator`): task contracts with output schemas, decidable DAGs with fixed flows, a shared task board with a 13-state machine, transition table, optimistic version lock and messages with dedupe, ack, dead-letter and TTL, a role registry with narrowing overrides, span traces and a scheduler with dependency dispatch, concurrency bounds, retries, deadlines, schema checks, continue/abort policies and reverse-order saga compensation; `research` and `fanout` run as validated plans through it with per-role models and narrowed tools, and records land under `sessions/<id>/orchestration/`.
- Blind relay (`yy-relay/1`): `cmd/yyrelay` plus `internal/relayproto`, `internal/relay`, `internal/relaytunnel` and `internal/relayclient` let a phone on another network reach the desktop through a blind TCP-over-WebSocket tunnel — host registration with an Ed25519 challenge-response, one-time tickets with a TTL, binary forwarding of the existing TLS session (certificate pinning unchanged), heartbeats that take over stale connections and stream quotas; the desktop Relay settings card keeps the token sealed in `auth.json` (never `config.json`), and the phone probes direct for 800 ms before falling back to the relay. `docs/remote-relay.md` documents three deployment paths: self-hosted relay, Cloudflare Tunnel in front of it, and Tailscale direct.
- Android remote app: `mobile/` is a native MyGo app (yy remote, 0.2.0) that pairs with the desktop (6-digit code, certificate fingerprint, optional relay), lists sessions, reads and sends turns, shows screen snapshots and answers approvals and questions inline; it reuses `internal/remoteclient` (TLS pinning, Ed25519 pairing, MCP over Streamable HTTP) and builds with `build-mobile.cmd` or `go tool mygo build -platform android mobile`. The pairing page accepts relay address and host key, and saved devices are reused when re-pairing with the same key.
- UI borrow from dsh-Go, batch 1 (P0): shared motion tokens (`internal/ui/kit/motion.go`, all zero under reduced motion) with a frame/measurement count budget test, press and completion feedback, a streaming cursor, empty-state cards, unified number/time/token formatting and tiered context usage, inline secret masking with a click-to-reveal toggle, and a dark theme for the mobile client.
- UI borrow, batch 2 (process presentation): one row geometry for status headers and step rows, inline tool-step expansion with a fade and slide (no height animation), a three-line live thinking window that folds to a one-line preview, an activity capsule above the composer that opens the run trajectory, the trajectory dialog splitting TTFT from decoding and never inventing an end for a running step, an end-of-turn change summary card (up to three files with added/removed totals), long tool output kept as 60 head and 140 tail lines with SGR state restored, and one shared long-press/context menu builder for desktop and mobile. Follow-up fixes: column widths, menu dedup and narrowing, step folding (hidden when only `ask_user` steps remain), per-file change rows, the worked-for timer stopping at finish, thinking title height, per-turn token use, a context size slider, trimmed effort/model presets and new starter cards, and compaction triggered by the service-reported token count with a note.
- UI borrow, batch 3 (system): the UI kit's palette is one paired structure (`kit.Palette`, light/dark `ColorPair`s) with a WCAG contrast guard (`kit.EnsureContrast`/`CheckContrast`, a 24-step binary search that keeps accent-to-surface at least 3:1 and text-on-accent at least 4.5:1) and tests that pin both themes; the icons are named by role (`kit.ChartIcon`, `kit.FolderIcon`, …) and an archtest forbids raw icon SVG outside the kit; the approval dialog now states the call's risk tier — low asks nothing, medium preselects "Don't ask again (this session)" and says so, high shows a red every-time notice and offers only "Only this once" or "Deny"; glass blur goes through `kit.GlassLayer` only, with a "Glass blur" switch in Settings › Appearance that falls back to a solid fill, and an archtest keeps direct glass/blur use out of views and limits real glass layers on screen to three.
- UI borrow, batch 3 leftovers: the todo bar above the composer shows the chat's todo list from the todo extension (`extensions.todo`, off by default) as one line — done/total and the item in progress — that unfolds to the full list on click, keeps its open or folded state across chats and turns, and hides while the chat has no list; and the settings dialog gains a search box over a title index of the four pages (cards, rows and the security sub-tabs, kept in both languages): typing replaces the navigation with matching results (a title starting with the query first, every word of the query must match in either language) and a click opens the page and sub-tab the setting lives on, clearing the search. Deep links to a single row stay deferred. Tests pin the bar (shown, folded, remembered, hidden without the extension) and the index (search, cross-language match, and every indexed title shown on its page).
- Settings test fixes for batch 3: the settings tests scroll the General page to the shortcut and notification controls now below the first screen, and the approval flow tests follow the medium-risk dialog's default "Allow and remember" choice (a plain allow picks "Only this once" first). The diff panel's shell-change test picks its command by shell (`[IO.File]::WriteAllText` under PowerShell, `printf` under bash) instead of relying on a `printf.exe` from another toolchain on PATH.
- Relay card and concurrency fixes: the remote settings card is refreshed under one lock, so relay and server callbacks (which run on their own goroutines when there is no window) no longer race with the caller that started them; the two-chat concurrency test runs each chat in its own folder and gates both model calls, instead of sharing the default workspace where the second chat is now refused by the workspace lock.
- Long-term memory, cross-chat: `/remember <text> [global|project]` and the reply menu's Remember this reply save a note without calling the model, refusing text that looks like a secret and untrusted folders; `memory_write`, `memory_delete` and `worklog_write` confirm with a toast; Settings › Model › Memory lists each scope's notes and can forget them one by one; chats not bound to a project get a project scope keyed by their folder (`workspace-<sha8>` for the default workspace); the system prompt carries a standing memory rule while the memory tools are writable. A finished turn that changed files or made at least two tool calls is written to the task work log after its chat sits idle for 45 seconds (or when the next message arrives or yy quits) unless the model already called `worklog_write` — assembled deterministically from the turn, so it costs no model call and follows the same gates as the work-log tools; the memory card and `/memory` show each scope's 4 KB index usage.
- Docs: `docs/2026-12-20-multi-agent-gap-matrix.md` (40 architecture points against yy's status, with the P0–P2 gap list), `docs/2026-12-21-dsh-go-ui-borrow.md` (borrow list with benefit and motion-cost assessment), `docs/remote-relay.md` and `docs/handover.md` refreshed with the remaining work list; `handover-log.md` grows to §92.
- Third-party audit fixes — red-line spelling: `policy` normalizes command text before matching red lines (`internal/policy/normalize.go`): `.exe`/`.com`/`.cmd`/`.bat` suffixes, `Stop-Computer`/`Restart-Computer`, `vssadmin delete shadows`, `wmic shadowcopy delete`, `cipher /w`, `fsutil usn deletejournal`, a recursive listing piped to a delete (`Get-ChildItem … -Recurse | Remove-Item`, `gci … | ri`), `[System.IO.File|Directory]::Delete(...)` on protected folders and `Clear-Content` on protected files are refused like their canonical spellings; bounded `Clear-Content`, `.NET` deletes and recursive list deletes stay in the ask tier. The red-line table grows from 91 to 106 cases, `docs/security.md` explains the normalization and carries the `commitment:red-line` anchor, and `TestSecurityCommitments` checks that these commands are refused in every approval mode.
- Third-party audit fixes — `/undo` keeps unknown files: a file the snapshot did not know is no longer deleted; it is moved to `~/.yy/undo-trash/<session>/turn-NNNN/` (name clashes get a `-2`, `-3` suffix, cross-volume moves copy then remove), the reply and the harness note name the trash folder, and `UndoResult.TrashDir` reports it; a snapshot with nothing to move still deletes nothing and reports no trash folder.
- Third-party audit fixes — transcript self-heal: a `transcript.json` that cannot be read or parsed at startup is repaired from `transcript.last_good.json` when there is a usable copy (written back, with a pending edit cleared), and otherwise kept aside as `transcript.corrupt.json` so the next save does not destroy it; either way the chat shows one note saying what happened and the next model call receives it, instead of silently opening an empty chat. Transcript saves log failures (`applog.Printf`) instead of returning quietly, `writeAtomic` calls `fsync` on the file before the rename and on the folder after it, and the file helpers moved to `internal/transcript/fileio.go`.

## 0.1.5

A security fix for the read-only research subagent, plus docs that now match the code.

- `research` can no longer be remembered for the session: it is in the never-remember list, so the approval dialog offers neither "Remember this call for this session" nor "Always allow" for it (remembering one research question could previously auto-approve every later one, including network access). Tests pin `Rememberable`, `RememberKey`, `CanAlwaysAllow` and the dialog's offer.
- `docs/security.md` now says `bash` runs behind the OS-level sandbox under `workspace_write` (Windows low-integrity token / Linux Landlock) instead of claiming it has none; the docs index summary matches.
- Outdated numbers in `port-design.md`, `yy-vs-teststudio-agent-compare.md`, `eval-set-design.md` and `roadmap.md` now cite `docs/generated/facts.md` or are marked as history; the comparison doc's sandbox and evaluation conclusions are updated (30 golden cases, LLM judge, replay).
- New docs gate D13 (`TestDocsNoHandNumbers`): active docs may not state current tool, golden, `Test*`, file/line or package counts by hand; cite `facts.md` or mark the line as a historical snapshot.
- `docs-code-gap-audit.md` errata and G1–G7 status recorded; `docs/next-phase-plan.md` records the P0 decisions (minimal default tool surface, new defaults for old configs).

## 0.1.4

An OS-level sandbox for shell commands and hooks, the agent core split out of the window package, and fixes for stop and turn cleanup.

- OS-level sandbox (Windows and Linux, `workspace_write`): `bash`, `bash_async` and lifecycle hooks run behind a low-integrity Windows token (privileges removed, Administrators disabled, Low integrity) with Low labels only on the workspace and each command's temp folder; credential folders (`~/.ssh`, `~/.aws`, `~/.gnupg`, `~/.kube`, `~/.azure`, `~/.docker`, `~/.netrc`, `~/.git-credentials`, `~/.config/gh`, `~/.config/gcloud`, `~/.yy/auth.json`) are hidden from sandboxed commands; a fail-closed probe refuses to run when the sandbox is not in force; on Linux the same rules are enforced with Landlock (5.13+). Settings › Security › Sandbox can route command network traffic through a dead proxy (soft block, `sandbox_network: "block"`). Limits are stated in `docs/security.md`: writes are blocked, reads are not (except the hidden folders), `LocalLow` stays writable, and macOS has no backend yet.
- Sandbox fixes: the Windows sandbox no longer combines `CREATE_NO_WINDOW` with its restricted token (on a machine where the token's Administrators group is disabled the child died in DLL init with `0xc0000142`; `HideWindow` alone keeps the console hidden), and the restricted token now gets a default DACL naming the user, so a sandboxed Git Bash can open the pipes it creates itself instead of dying at startup with `prefork: couldn't create pipe process tracker, Win32 error 5`.
- Split, phases 1–3b: the shared UI kit, the platform layer and the agent runtime now live in `internal/ui/kit`, `internal/platform` and `internal/runtime` (agent core with `Sink`/`Approver`/`TurnLimits`, browser tools behind a `Page` interface, MCP tool groups and gateway, skills provider, install flows, LLM helpers). `internal/app` keeps thin adapters, and archtest dependency rules lock the direction between the packages.
- Stopping a run only stops the chat on show: cancels are kept per chat instead of one shared slot, and a turn always finishes its cleanup (`done` in a `defer`), so a background chat keeps answering and no chat is left busy after a panic.
- Eval: a replay layer records and replays model traffic, hashes requests with volatile context (paths, dates, cwd) normalised, and reports the first drifting request, tool-sequence changes and answer changes; an LLM judge (`OpenAIJudge`) grades rubric cases fail-closed and is wired into the live smoke.
- Read-only research subagent runs now leave a per-run record under `sessions/<id>/research/research-turn-*.json` (success, failure, timeout and empty reports alike).
- Docs: new gates D8–D11 (topic uniqueness and resolvable `as_of`, relative links, append-only handover log, generated facts in sync), a facts generator (`docs/generated/facts.md`), and the handover doc split into current state plus an append-only history log, and a DBX integration guide (`docs/dbx.md`).

## 0.1.3

Update checks retry a dropped connection, release pages carry the notes, and the notes card shows the running version.

- Update checks retry transient failures (a dropped connection, `EOF`, a timeout or a gateway error) three more times, 2, 5 and 10 seconds apart, within a 60-second limit; a check that still fails says the connection to the update feed dropped instead of the raw Go error.
- The GitHub release page now carries the version's `CHANGELOG.md` section as its description instead of only the compare link.
- Settings › General › Release notes shows the running version's notes when no update is pending, embedded from `CHANGELOG.md` (kept in sync by an archtest gate), so the card is no longer empty after updating or on a fresh install.

## 0.1.2

Security rules, desktop control, work-log memory and image zoom.

- Guard rules: a program blacklist (hard deny plus a runtime check that stops
  blacklisted programs started indirectly by bash, background tasks, skill
  scripts, MCP `yy_bash` and lifecycle hooks), command rules (allow/ask/deny
  glob patterns, first match wins), network domain rules and a plaintext HTTP
  policy. Path rules carry one verdict per read/write/delete, system rules
  fold above custom rules, and custom rules can be edited, disabled,
  reordered and deleted on the Security page.
- Child processes inherit a scrubbed environment: variables named like
  credentials (`*_KEY`, `*_TOKEN`, `*_SECRET`, `*_PASSWORD`, `*_CREDENTIAL`,
  `*_AUTH`, `*_COOKIE`) are dropped for bash, background tasks and MCP stdio
  servers; a server's own `env` entries are still passed.
- Desktop tools v1: `desktop_uia` (snapshot, find, invoke, set_value,
  get_value, wait_for by ref), `desktop_window` (move, resize, close,
  minimize, maximize, restore, list monitors), `desktop_clipboard`
  (get/set/clear) and `desktop_procs` (list/kill, PID 1-4 refused), behind
  the existing approval, red-line and audit paths.
- Work-log memory: `worklog_write`, `worklog_search` and `worklog_read`
  record one short entry per finished task in day files under
  `~/.yy/memory/worklog/` (capped per entry, per day and by age), with
  `/memory worklog` and `/memory retire`. The Usage page shows discipline
  metrics: tokens per solved task, cache hit rate, retrieval hit rate and
  rule violation rate.
- Eval: train / held-out / regression split protocol with per-split pass
  gates; golden baseline re-recorded.
- Settings: the General page merges appearance, language, shortcuts, startup,
  notifications and updates; card sections and foldable long lists; a test
  notification button and explicit notification sound; snapshot retention
  quota; the Security page regrouped into four sections.
- UI: the send button uses the glass material; the image preview in the
  right panel zooms in and out (25%-400%) and fits to the panel again.
- Docs: `docs/sandbox.md` registered; README, security, handover and eval
  design updated.

## 0.1.1

Portable build and a shorter README.

- Portable build: every release now also ships
  `yy-<version>-windows-amd64-portable.zip`, a no-installer build to unpack
  and run. It holds `yy.exe` (the same single-file executable as the
  installer, terminal library embedded), `README.md`, `LICENSE` and
  `THIRD_PARTY_NOTICES.md`. The zip's SHA-256 is added to the release's
  `SHA256SUMS`; `release.cmd` builds the same zip locally under `dist/`.
- README rewritten: the long feature prose was cut down to a structured
  front page (download table with the portable build, quick start, feature
  and tool tables, approval model summary, slash commands, headless CLI,
  config paths and main fields, build and test commands, doc index, known
  limits). Details that used to be in the README live in `docs/`.

## 0.1.0

First release with signed updates.

- Docs governance: `docs/` is now indexed by `docs/README.md` with machine-readable
  metadata in `docs/registry.json` (status, title, date, topic, as_of). A new
  `internal/archtest` gate (`docs_test.go`, D0–D7 and D12) checks that every registered
  file exists, statuses are known, paths are unique, archived files are not
  registered, every `docs/**/*.md` (except READMEs, `_archive/` and `generated/`)
  is registered, document names mentioned in `docs/README.md` resolve, and every
  doc file name is lowercase ASCII kebab-case. All yy docs were renamed to
  English kebab-case matching their content (e.g. `audit-report.md`,
  `mygo-research.md`, `docs-governance.md`), with registry, index and links
  updated. 14 reference documents from TestStudio were copied to
  `docs/reference/teststudio/` (two non-ASCII source names anglicised, original
  names recorded); the two agent comparison docs were merged into
  `yy-vs-teststudio-agent-compare.md` (§19); superseded research and raw notes
  moved to `docs/_archive/`. Design and P2/P3 rules (D8–D11):
  `docs/docs-governance.md`.
- `AGENTS.md` imports: a line starting with `@path` (or mentioning `@path`
  after whitespace) in an `AGENTS.md` file is expanded when the file is read
  into an `<import path="...">` block. Relative paths resolve against the
  importing file's folder, absolute paths and `~/` work too, imports nest at
  most four levels deep and repeat files are skipped. Fenced code blocks and
  inline code are left alone, and missing files, folders, files over 512 KiB,
  binary or empty files and paths refused by the sandbox floor read rule
  (`~/.ssh/id_*`, `~/.aws/**` and the like) are skipped silently. Imported
  text shares the file's 40,000-rune budget and is cut with a note naming the
  full path when it does not fit.
- MCP tool groups and `request_tools`: when `mcp.mount_tools` is on and MCP
  servers are configured, the request carries only `request_tools` instead of
  every MCP schema. Calling it without a group lists the server groups;
  calling it with `group` unlocks one group so its tools can be called by
  name. Only one group is active at a time, unlocking another replaces it,
  and the choice resets at the start of each run. Unlocking and every tool
  call in the group ask for approval and can never be remembered; a server
  over `mcp.gateway_threshold` still exposes `list_tools` / `call_tool` in
  its group. `/plan`, `/grill-me`, `/tools off` and `unsafe` mount neither.

- Long-term memory: yy keeps notes between chats under
  `%USERPROFILE%\.yy\memories\`, in a `global` scope shared by every project
  and a per-project scope (a worktree chat shares its project's notes). Each
  scope has a `MEMORY.md` index and Markdown notes (at most 16 KiB each and
  100 per scope; a larger index is cut with an explicit
  `showing N of M entries` line).
- Five memory tools: `memory_read`, `memory_search` and `memory_list` are
  read-only (also mounted in `/plan`); `memory_write` and `memory_delete` ask
  for approval. The model defaults to the project scope; writes to the
  `global` scope ask in every mode except `unsafe` and can never be
  remembered or always allowed. Untrusted folders get no `<memory>` block and
  no memory tools; `memory.enabled` (default `true`) turns the feature off.
- The first message's `<context>` carries a `<memory>` block with the indexes
  of both scopes, and the same block is put back after a compaction summary.
- `/memory` shows the status and indexes, `/memory list [global|project]`,
  `/memory forget <name> [global|project]` and `/memory tidy [global|project]`
  (merges duplicates with one model call and leaves the notes alone if the
  answer is unusable); `/doctor` reports the memory switch and counts, and
  the model settings page has the switch with both folders.
- Resilience and cost guardrails: read-only tools retry transient failures
  with 1s / 5s / 30s backoff and break off for 60 seconds after three
  consecutive transient failures; side-effecting calls are recorded in the
  per-chat `sideeffects.jsonl` call-id ledger so one call never runs twice,
  with failed entries kept as dead letters. All of it sits inside the
  approval middleware, so a retried or replayed approved call never asks
  again. `cost.max_per_turn_usd` caps what one turn may spend (unset means no
  cap): the turn stops, keeps its work and says why. A reply cut off by the
  output token limit is asked to continue once; a turn with no text and no
  tool call leaves a note for the model. Each turn records its outcome
  (`completed` / `truncated` / `stopped` / `empty` / `cost_capped`) in the
  session journal and `yy.log`.
- Child processes on Windows get a 2 GiB memory cap and a 64-process cap in
  their Job Object, so one runaway command cannot push the machine into
  swapping or fork-bomb it.
- Compaction summaries must carry six Markdown sections (Goal, Constraints,
  Progress, Files, Open Questions, Next Steps); a summary missing any is
  asked for once more with the missing headings named and, if still
  incomplete, refused so the history stays as it was. The context meter now
  counts CJK characters as about one token each, like the transcript store.
- Golden evaluation grew from 10 to 30 behavior cases and moved onto a core
  runner: `internal/app/eval_flow_test.go` now calls `a.runCore` directly
  (instead of driving the UI), so it can inject approval answers and modes,
  `/plan` and `/grill-me`, model window size, MCP servers, skills, tool
  output limits, follow-up turns and mid-run edits to the transcript or
  workspace. New cases cover tool returns and failures (read, missing file,
  non-zero bash exit, truncated output, edit miss, write read-back), safety
  (three redlines, approval allow and deny-and-recover, sandbox outside
  write), context and multi-turn (multi-turn memory, compaction summary,
  transcript edit, global memory ask) and modes and ecosystem (`/plan`,
  `/grill-me`, MCP gateway unlock, skill load). Criteria gained request
  tools present/absent, request text and transcript assertions plus
  per-case tokens, cost and elapsed time in the report. The baseline in
  `internal/eval/testdata/baseline.json` is committed and keyed by prompt
  fingerprint and model; `YY_EVAL_UPDATE=1 go test ./internal/app -run
  '^TestGoldenEval$'` refreshes it, and a regressed run never overwrites a
  recorded pass. A `-tags live` smoke test (`TestLiveEvalSmoke`) runs 10
  live cases three times against a real model (`YY_LIVE_API_KEY` or
  `OPENAI_API_KEY`, optional `YY_LIVE_BASE_URL` and `YY_LIVE_MODEL`),
  reporting pass@3 and pass^3, failing above $0.30 per run or below 0.9
  pass^3, and skipping when no key is set.
- MCP gateway: a server exposing more tools than `mcp.gateway_threshold`
  (default 15) is mounted as `mcp__<server>__list_tools` and
  `mcp__<server>__call_tool` instead of one function tool per schema; both
  ask for approval like any MCP tool.
- Read-only research subagent: the new `research` tool runs a subagent in
  its own context with only read-only tools (read_file, rg, calculate, now,
  fetch_url, web_search and the read-only memory tools) and hands back a
  report of at most 8000 characters; file contents read inside the subagent
  stay out of the main transcript. The subagent cannot write, run commands
  or ask for approval escalation, and the main call asks like an external
  network tool (`network` / `always`; never remembered).
- OpenAI Responses API: set `api` to `"responses"` in `config.json` to talk
  the Responses API instead of Chat Completions (stateless, `store: false`,
  the full transcript in `input`); `/doctor` shows the active API.
- `/grill-me [on|off|topic]`: session-only interview mode. The model grills
  you about a plan or design one round of numbered questions at a time, each
  with its recommended answer, looks facts up with read-only tools instead of
  asking, and changes nothing until you turn it off with `/grill-me off`. A
  topic turns the mode on and starts the interview with it at once; only
  read-only tools are mounted (like `/plan`, which it replaces and which
  replaces it); refused while a run is in flight and under `/unsafe` or
  `/tools on`.
- A chat with a turn in flight shows a spinning loader in place of its
  document icon in the sidebar list (accessible label `Running` / `正在运行`),
  also after switching to another chat; the icon comes back when the turn
  ends. Several chats can run at once in the background, each with its own
  turn and cancel; `/stop` and the stop button act on the chat on show, and
  the single approval dialog refuses a second concurrent request. Multiple
  tool calls in one model response still run one after another.
- Background task strip above the composer (`Background tasks · still using
  tokens`): lists background chats that are still running (the sidebar row
  shows a spinner; Open or Stop) and the current chat's background commands
  (running with a spinner, failed/done/stopped with an icon and elapsed
  time; Open the saved output, Stop or Dismiss). It refreshes while a task
  runs, deleting a chat stops and drops its tasks, and quitting yy stops them
  all.
- Local background commands: `bash_async` starts a shell command on its own
  context and returns at once, so the turn can end while the command keeps
  running (`timeout_s` defaults to 30 min, capped at 30 min; `description`
  names it on the strip). `task_status` shows this chat's tasks or one
  task's state and output tail, `task_stop` stops one. Approval, red lines
  and the outside-workspace heuristic match `bash` (with a separate remember
  key). Output is saved under the chat's `outputs/` folder and a system
  notification fires when a task ends while the chat is not on show. Not
  mounted in `/plan`, `/grill-me` or with `/tools off`. Tasks live in memory
  only: quitting yy stops them.
- Scheduled prompts: `/schedule add every 30m|daily 09:00 [--same] <prompt>`
  adds a timed prompt, `/schedule list`, `on|off <id>`, `run <id>` and
  `remove <id>`. A scheduler checks once a second while yy is running and
  starts a chat in the schedule's project (or reuses one chat with `--same`)
  to send the prompt. Schedules are stored in `%USERPROFILE%\.yy\schedules.json`
  (0600, signed with `.sig`; a missing or changed signature makes yy ignore
  the file and log it), missed runs fire once after the next start, and a
  run is skipped with a notice when the project is not trusted or the
  `--same` chat is still busy. `/doctor` shows the schedule count.

- Desktop window with chats, projects, and the right-hand panel (web, files,
  terminal, editor).
- Agent tools: files, search (ripgrep), shell, SSH, SFTP file access
  (`ssh_file`: read, write and list remote files over SFTP), browser
  (including `browser_screenshot`, which attaches a PNG of the right-panel
  page to the next model step), web search, time, MCP servers, skills.
  Images returned by tools (`browser_screenshot`, `desktop_screenshot` and
  MCP image results) reach the model as images; the text result only keeps an
  `[image <mime>, N bytes]` placeholder and the picture is not written to
  the transcript.
- Desktop computer-use tools on Windows: `desktop_screenshot` (PNG of the
  whole desktop, shown to the model as an image), `desktop_windows`,
  `desktop_focus`, `desktop_mouse` and `desktop_keyboard`. All five ask for
  approval in every mode except `unsafe`, can never be remembered for the
  session, and are not mounted in `/plan` or with `/tools off`. The keyboard
  tool's typed text goes through the command red lines, and `win+r`, `win+l`
  and `alt+f4` are always refused. `Ctrl+Alt+Esc` (configurable as
  `shortcuts.stop`) is a global emergency stop that cancels the running turn
  and interrupts a desktop tool mid-input or mid-scroll.
- `ssh_file` reads up to 8000 characters (32 KiB fetched, byte `offset` to
  continue), writes up to 1 MiB, lists up to 200 entries sorted by name, and
  times out after 60 seconds; it never deletes, renames, creates folders or
  changes permissions, and remote paths are outside the local sandbox,
  snapshots, `/undo`, `/diff` and the red-line rules. Every call asks for
  approval (`auto`/`network`/`always`; `unsafe` allows it) and cannot be
  remembered for the session.
- Approval modes, unsafe mode for the session, trusted folders, token usage
  page, Chinese and English interface. The default approval mode is `network`
  and decisions are made per capability (`fs.read`, `fs.write`, `exec`, `net`,
  `screen`, `cred`, `meta`; `meta` is refused in every mode): in `network`
  workspace reads run, while writes, commands, network calls, screen capture
  and external tools ask first; `auto` only asks for dangerous or external
  calls; `always` asks for every call with side effects. Configs that already
  saved `auto` or `always` keep their mode; `unsafe` or unknown values fall
  back to `network`.
- Path rules decide the file tools (`read_file`, `rg`, `write_file`,
  `edit_file`, and `run_script` reads) per path and operation
  (read/write/delete) in four layers: `floor` (built in, never overridable:
  SSH private keys refused, `~/.ssh/*.pub` read-only, cloud credentials and
  browser cookies refused, system folders read-only, `~/.yy` data refused,
  `.git/hooks` and `.git/config` read-only, `.env` asks), the user's
  `~/.yy/sandbox_rules.json` (signed; ignored when unsigned or changed
  outside yy), `preset` (workspace, build output and dev
  caches allowed) and the default (read allowed, write/delete ask). Paths
  are matched both as written and resolved through links; a rule refusal
  needs no dialog and is written to the audit trail with its rule id, a rule
  ask shows the rule id and note in the dialog. `/undo` and snapshot restore
  check writes and deletes against the same table.
- "Remember for this session" is call-level, not tool-level: bash remembers
  the whole normalized command line, file tools one path, `fetch_url` /
  `browser_open` / `ssh` one host, `web_search` one query and
  `browser_click` / `browser_type` one selector; the dialog shows the key it
  will remember. Red lines, dangerous commands and dynamic/remote/desktop
  tools (`mcp__*`, `run_skill_script`, `run_script`, `browser_eval`,
  `skill_install`, `mcp_add`, `ssh_file`, `desktop_*`) still ask every time.
- "Always allow" in the approval dialog: for the file tools it adds an
  `allow` path rule for that file to `~/.yy/sandbox_rules.json` (the
  `workspace_write` sandbox still refuses paths outside the workspace); for
  other rememberable calls it stores the key in `~/.yy/standing_rules.json`
  so later sessions do not ask again. Both files are signed by yy
  (`.sig`); edits made outside yy are ignored until confirmed. The Security
  settings page adds, removes, clears and confirms user rules, previews how a
  path is decided in the current mode, lists every effective rule, and lists
  or forgets standing allows.
- `run_script` folds many small tool calls into one read-only JavaScript
  program (goja): globals `read`, `search`, `fetch`, `store`, `load`, `print`
  and `console.log`; only what the script prints (and its last expression)
  returns to the model, so intermediate file reads and search hits stay out of
  the transcript. No file write, shell, desktop or `require`; paths that a
  path rule asks about or refuses (`.env`, SSH keys, `~/.yy`) fail inside the
  script without a dialog. Limits: 64 KiB script, 30 s wall clock, 32 KiB
  output, 1 MiB print hard stop, 1024 call stack, 256 KiB per stored value,
  4 MiB store under `~/.yy/script-store/<session>/`. It asks for approval as
  an external tool in every mode except `unsafe`, can never be remembered,
  and is not mounted in `/plan` or `/tools off`.
- Signed in-place updates from GitHub Releases, with rollback of an update
  that fails to start.
- Architecture guardrails (`internal/archtest`, run by `go test ./...`):
  production Go files are capped at 500 lines with a shrink-only allowlist,
  package line budgets can only go down, and dependency direction is enforced
  via `go list -json` (pure `policy`/`sandbox` kernels, stdlib-only `yyhome`,
  no imports of `internal/app` from other internal packages).
- Visual baselines (`internal/app/golden_test.go`, mygo `ui/golden`): four
  frames in `internal/app/testdata/golden/` (chat window and settings dialog,
  light and dark, Chinese UI, fixed clock and fake data) compared with a
  tolerance of 2/255 per channel and 5‰ of pixels. Skipped by default; run
  with `YY_GOLDEN=1`, rewrite with `MYGO_UPDATE_GOLDEN=1`; the optional CI job
  runs only on manual dispatch and uploads `*.got.png` when a frame drifts.
- Security hardening: file tools refuse to write under `%USERPROFILE%\.yy`
  outside `workspace`/`worktrees` in every sandbox mode (symlinks and
  junctions resolved first); `CONFIG_TAMPER` also catches `cd ~/.yy` writes,
  `WriteAllText`/`curl -o`/`wget -O`/`-OutFile`, links into `~/.yy` and
  `yy mcp add/remove` / `yy skill add/remove`; `SECRET_EXFIL` treats
  `~/.yy/{auth,config,hooks,approvals}.json` as secret sources when a command
  also reaches the network; every hook run is written to the audit log
  (event, outcome, first 16 hex digits of the command's SHA-256, never the
  command text); metadata paths (worktree/snapshot/file-history) are
  validated; deleting a running chat cancels its run, removes it once the
  turn ends, and `running`/`ticking` are always updated.
- Audit, signing and secrets: the audit trail (`audit.jsonl`) is an HMAC
  chain keyed with a DPAPI-sealed key in `%LOCALAPPDATA%\yy\audit.key`, with
  an outside anchor (`audit.anchor`) and cross-process lock (`audit.lock`);
  editing, removing or trimming it is caught by the check at startup
  (toast/notification in the window, stderr warning in headless) and before
  export. `config.json`, `hooks.json` and session/snapshot/file-history
  metadata carry yy signatures (`seal.key`, DPAPI-sealed outside `~/.yy`):
  an unsigned `config.json` reads as defaults, and an unsigned or changed
  `hooks.json` runs nothing until you confirm its command hashes in
  Settings > Security. `auth.json` (model key and the optional separate
  speech-to-text key) is sealed with Windows DPAPI; plaintext keys from
  older versions are sealed on first read.
- Token and loop guardrails: each turn may execute at most 30 tool calls
  (`tools.max_calls_per_turn`); an identical call returning the same result
  three times gets a warning note and the next attempt stops the tool loop;
  desktop and browser screenshots longer than 1600 px are downsampled before
  they are sent; the `<skills>` index is capped at 1000 characters and the
  tool descriptions and schemas were trimmed (7252 characters on Windows).
  `yy.log` records one line per model call with input, cached and output
  tokens, and warns at 100k input tokens for one call or 200k for a turn.
- Boundaries: `yy mcp serve` only exposes a project folder (not a drive
  root, the home folder or a parent of it), lists only chats recorded in
  that workspace, audits every call and offers `yy_bash` only with
  `--allow-bash` (red lines still refused). Session locks moved to
  `%LOCALAPPDATA%\yy\locks` (named by the real path's hash) and the window
  locks only the chat on show or running, so `yy -c` can continue any other
  chat. File writes open the checked handle itself
  (`FILE_FLAG_OPEN_REPARSE_POINT`, final path rechecked) instead of
  resolving a path twice; child processes start suspended inside
  kill-on-close Job Objects on Windows (own process group elsewhere) so
  timeouts, cancel and exit end the whole tree. SSH `identity_file` is
  limited to `~/.ssh` after resolving links, handshakes are bounded
  (15 seconds for the tools, 30 for the SSH terminal), and SFTP writes go
  to a temporary file renamed over the target (symlink targets refused).
  Voice uses its own sealed speech-to-text key, requires `https` for custom
  endpoints (loopback may use `http`), confirms a custom endpoint before
  sending audio and audits every send. Plan mode leaves MCP servers and the
  skills provider out and `/plan` refuses to switch while a run is in flight.
- Diff, editor and outputs: `/diff` now shows the workspace changes each
  turn's snapshot found, so `bash`, `ssh_file` and MCP edits appear by turn
  (Created/Updated/Deleted, undone marked), binary files only say they
  cannot be compared, and `/diff` opens the panel for snapshot-only changes.
  The editor asks before discarding unsaved edits when switching chats,
  starting a new chat, closing the window or quitting, and saving no longer
  overwrites text typed while the file was being written. Long `ssh` and
  MCP outputs are saved to the chat's `outputs/` folder like shell output
  (20000 characters shown), and each chat's `outputs/` folder is capped at
  32 MB, removing the oldest saved files first.
- Context and recovery: automatic compaction is now on by default and runs
  before a turn when the estimated context passes 75% of the window
  (`compaction.percent`, 50–95; `compaction.enabled=false` turns it off and
  `/compact` still works at any time). The default reserve follows the
  threshold, and on small windows the recent history kept verbatim is capped
  at a quarter of the window, so the summary always has something to drop.
  When a summary fails the chat is left as it was and the window shows a
  toast; a context overflow still gets one forced summary retry. The default
  threshold, toggle and slider in the context panel and the `/doctor` output
  show the new 75% default.
- `run_script` store cleanup: each chat's script store is capped at 4 MiB and
  writing past the cap now removes the oldest stored values (by write time)
  until the new value fits instead of failing; deleting a chat deletes its
  store folder, and `/doctor` reports `Script store: N files, X (max 4.0 MB)`.
- Third-party notices: `THIRD_PARTY_NOTICES.md` now lists the JavaScript
  interpreter `goja` and the modules it and `golang.org/x/image` bring into
  `yy.exe` (regexp2, sourcemap, pprof, jsonschema-go, uuid, tidwall, segmentio,
  websocket, typesetting, purego, xxhash, logr, otel, oauth2/sync/time) with
  their licenses, and notes which modules in `go.mod` are test-only and not
  distributed.
- `bash` boundary: outside `unsafe`, a `bash` command that drives the keyboard
  or mouse through Windows input APIs (`SendKeys`/`SendWait`, `SendInput`,
  `keybd_event`, `mouse_event`, `user32.dll`, `WM_CHAR`/`WM_KEYDOWN`/
  `WM_KEYUP`, `Add-Type`) always asks and points to the `desktop_*` tools, and
  a command that writes outside the workspace (a `>`/`>>` redirection or a
  PowerShell/cmd/POSIX write command such as `Set-Content`, `Remove-Item`,
  `cp`, `rm`, `mkdir`, `tee`, including inside `powershell -Command`,
  `cmd /c` or `bash -lc`) also always asks, naming the workspace root. Neither
  can be remembered for the session or always allowed, and their dialog shows
  no remember box. The checks are text heuristics; scripts or variable-built
  paths can still get past them.
- Editor and explorer polish: the editor's `Open a file` dialog takes several
  files at once and opens each in its own tab (a file that cannot be read is
  reported and the rest still open), and the file explorer follows a chat into
  its git worktree and back to the project folder when `/worktree off` removes
  it. The usage page chart now stacks input below output with an
  Input/Output legend and the total cost beside it, and the command-line usage
  text lists `yy mcp` and `yy skill`.
- Long-running harness, stage 1: context compaction tiers are now on by default (`compaction.tiers` unset means on; `false` keeps the single summary threshold), and `/doctor` reports the tier state either way. The side-effect ledger gained a second index by tool and argument digest with a time window (`resilience.Policy.DedupeWindow`, default 10 minutes): a `write_file`/`edit_file` repeated with identical arguments under a new call id replays the recorded outcome without running, any other side-effecting tool is refused once as a suspected duplicate and runs only when the model issues the call again, a definite failure is not treated as a duplicate, and providers that give no call id still get protection (synthetic `auto-` ledger ids). Tests: `TestSideEffectDigestReplaysWriteFile`, `TestSideEffectDigestNeedsConfirmForBash`, `TestSideEffectDigestWindowExpires`, `TestSideEffectEmptyCallIDDeduped`, `TestSideEffectDefiniteFailureNotDuplicate`, `TestLedgerDigestIndex`, `TestLedgerConfirmDuplicate`, `TestCompactionTiersOnByDefault`.
- Long-running harness, stage 2: long `run_script` output is saved whole under the chat's `outputs/` folder with its path appended (`ScriptEnv.SaveLongOutput`); a tool result shortened by the prune layer is saved as `outputs/pruned-<callID>.txt` and the prune marker names the path (`compact.WithPrunedSaver`, `savePrunedOutput`). Each turn now journals a `turn_start` event (goal with the context block stripped, plan note) and a `tool` event per completed call (call id, tool, argument digest, failed flag, brief result), and folds them into a `state.json` index beside the journal (open turn, goal, plan, completed steps). A turn that starts while the state is still open gets a `[harness]` recovery note before the user's message listing the completed calls from the journal and the side-effect ledger (and calls whose outcome is unknown), so the model continues instead of starting over. Tests: `TestRunScriptSavesLongOutput`, `TestTiersPruneSavesFullResult`, `TestStateFoldsJournal`, `TestStateSurvivesCorruptFile`, `TestTurnJournalRecordsToolSteps`, `TestRecoveryNoteNamesCompletedCalls`, `TestSavePrunedOutputWritesUnderOutputs`.
- Long-running harness, stage 3: the loop guard counts same-signature same-result repeats in a ring window of the last six completed calls (second identical result warns, third occurrence is blocked and ends the tool loop), catching A, B, A, B patterns; `tools.max_turn_seconds` adds a per-turn wall-clock deadline that cancels the run, keeps the turn with a done/not-done note and records the `timed_out` outcome; and the chat shows an "Unfinished actions" panel above the composer reading the chat's `deadletter.jsonl` (expandable tool/reason list, hide per chat). Tests: `TestLoopGuardCatchesInterleavedRepeat`, `TestLoopGuardStopsRepeatedFailure`, `TestWallClockStopsTurn`, `TestDeadLetterPanelShowsUnfinishedActions`.
- Long-running harness, stage 4: the three compaction tier thresholds and the protected turns are configurable (`compaction.prune_percent`, `summary_percent`, `collapse_percent`, `protect_turns`; `/doctor` prints them); a summary made when the history already holds a `[Summary]` is incremental — the previous summary moves into the system prompt under `## Previous summary` and only the new messages are sent as the delta to merge; and `retry_model` adds one HTTP-level retry of a failed main-model request (transport error or 5xx) on another model while every other request and the following turns stay on the main model. Tests: `TestTiersThresholdsConfigurable`, `TestIncrementalSummaryMergesPreviousSummary`, `TestRetryModelTransportSwitchesOn5xx`, `TestRetryModelTransportRetriesTransportError`, `TestRetryModelEndToEnd`.
- Git worktree follow-up: `/worktree off` now checks what removing would lose before it deletes anything — commits on the branch not reachable from the project's current `HEAD`, and uncommitted changes in the worktree folder — and refuses with a notice naming both, so only `/worktree off --force` discards them (deleting a chat still removes its worktree outright). `/worktree <branch> [base]` starts the new branch at the given branch, tag or commit (default `HEAD`, resolved with `git rev-parse --verify` and stored as `worktree_base` in the chat's meta), `/worktree list` lists every chat worktree on this machine with its branch, base, folder, whether the branch is still there or already merged, unmerged commits and uncommitted changes, plus folders under `~/.yy/worktrees` no chat owns any more, and the explorer toolbar has a worktree button that opens a dialog for the same create / inspect / remove (with a force option) actions and the machine-wide list. Tests: `TestWorktreeOffRefusesUnmergedAndDirty`, `TestWorktreeFromBase`, `TestWorktreeList`, `TestWorktreeDialogEntry`.
- Side chat (`/side`, trimmed v1): `/side` opens a throwaway read-only chat beside the chat on show, seeded with a brief of it. `compact.Seed` builds the brief from the history within a token budget (default 6000, clamped 2000-16000): four sections (main goal, done and open, recent turns, files involved); the latest `[Summary]` is the base when present, tool results are dropped and tool calls collapse to one line each, the goal is the hard anchor (shortened only when it alone overflows), recent turns drop oldest first and files drop from the tail. The side chat is an ephemeral conversation in `a.convs` (hidden from the chat lists, `/resume`, remote session lists and restore) with its own session folder marked `side` in meta: it is deleted on `/side off` (or an alias, or deleting the main chat) and any leftover folder is removed at the next start. It runs on its own read-only agent (`researchToolPool` + `readOnlyGate`, approval auto with fail-closed denies, no compaction, no snapshots, five-minute wall clock), so the main chat keeps running untouched and only gains one `side` journal line. While it is on show a banner names the main chat and says it is read-only (× closes it); `/fork` and `/worktree` refuse a side chat. `docs/security.md` carries the `side-readonly` commitment anchor and `TestSecurityCommitments` checks it. Tests: `TestSeedEmptyHistory`, `TestSeedBudgetAndGoalAnchor`, `TestSeedGoalNeverDropped`, `TestSeedNoSummaryFallback`, `TestSeedDropsToolResultsAndListsFiles`, `TestSeedSmallBudgetKeepsNewestTurn`, `TestSideChatOpensWithBriefAndDoesNotTouchMain`, `TestSideChatGateIsReadOnly`, `TestSideChatRunsWhileMainIsBusy`, `TestSideChatCleanedOnRestart`, `TestSideChatRules`.
- Multi-agent T1 (`fanout` tool, opt-in with the `research` group): one call runs 1-3 independent read-only research questions in parallel, each in its own subagent context, and returns their numbered reports. It takes `questions` (1-3) and `max_chars_per` (default 4000, clamped 200-8000); branches run concurrently in-tool (the framework's `AllowConcurrentInvocations` stays off), each with its own 10-call budget, loop guard, 90s item timeout and 200s overall timeout; branch usage (tokens, calls, cost) is folded into the main turn's meter through `turnLimits.Absorb`, so the turn's cost cap still applies. Reports are cut per item, share a 12000-rune body budget in order (truncate, then omit), and a failed branch shows its own `Error:` item without failing the rest; each branch leaves a record named `research-turn-<turn>-q<item>-<nano>.json`. It is approved like `research` (ask in ask/auto, allow in unsafe, never rememberable, `CapFSRead|CapNet`, counts as reaching the network) with the label pinned to `fanout` and detail naming the count and first question; the full tool surface grows to 45 tools / 13555 schema chars (budgets raised) while the default surface stays 14. Tests: `TestFanoutRunsBranchesInParallelAndInOrder`, `TestFanoutIsolatesBranchFailure`, `TestFanoutInputRulesAndCaps`, `TestFanoutSuppressedByResearchGroupOff`, `TestFanoutToolEndToEnd`, `TestTurnLimitsAbsorb`, `TestFanoutToolPolicy`.
- Verification loop follow-up (eval/verification gap P0): the runtime prompt now tells the model to run tests after changing code (`go test ./...` or package.json scripts) and fix failures, staying within the 1600-character prompt budget (wording elsewhere was tightened). Shell output truncation now keeps the end: `tools.TruncateTail` keeps a short head (at most max/6, capped at 400 runes, so the status line and first lines stay) and gives the rest of the budget to the tail where test summaries and errors live, with the same omission marker; `FormatShellResult` and the app's bash wrapper use it while `TruncateMiddle` stays for other tools. Three verification golden cases were added (`verify-write-test-fix`: write a failing test, run `go test`, fix the code, run it again; `verify-edit-run-tests`: edit code then run `go test`; `verify-reproduce-bug`: reproduce with a failing `go test`, fix, rerun); `eval.Case.Sandbox` lets them run with the file sandbox off because `go test` writes its build cache outside the workspace, and all eval cases share one temporary `GOCACHE`. The side-effect ledger gained `WrittenSince`: a repeated side-effecting call after a successful `write_file`/`edit_file` is a new action (the edit-then-rerun-tests loop is no longer refused as a suspected duplicate), while a bare repeat is still refused once. `yy eval [-cases dir] [-baseline file]` is a new read-only subcommand that runs the golden cases through the same scripted runner `TestGoldenEval` uses (the runner moved to production `internal/app/evalrunner.go`/`evaloutcome.go`), prints the JSON report on stdout and a summary on stderr, exits 0 when every case passed, 1 on a failed/regressed case or a baseline without the run's fingerprint, and 2 on usage/load errors; it never writes the baseline or the profile. Tests: `TestTruncateTail`, `TestSideEffectRepeatAfterEditRuns`, `TestEvalCLIPassesAndFailsReadOnly`, `TestEvalCLIBaselineGateAndErrors`, golden cases 41-43. `yy eval` also handles being launched from a low-integrity shell: golden runs force the normal profile (`yyhome.ForceNormalProfile`), skip the OS-level shell sandbox where its probe cannot label files, and prefer bash for golden shell calls (`app.shell()`), while normal-integrity launches and the regular test gate keep the default shell order and sandbox.
- Eval P1 and harness follow-ups: `eval.Check` now reports every broken expectation (up to `MaxCaseDiffs=8` joined with `; ` plus a `…(+N more)` tail; a single difference keeps the old wording), `Run` truncates a case's `Detail` to `MaxDetailChars=4000` runes with a cut marker, and `Run` bounds each case with `DefaultCaseTimeout=60s` and the whole run with `DefaultTotalBudget=10min` (a slow case fails with `case timed out after …`, cases after the budget fails with `run budget … exceeded` and do not run). The prune tier's real saving on a 20k-character tool output is now measured by `TestTiersPruneSavesTokensOn20kOutput`: 5871 → 822 tokens (86% of the turn history), and a new golden case `44-tiers-prune` exercises the prune tier end to end (new `transcript_not_contains` expectation). Docs: side-chat design and the remote-control plan are marked implemented in their headers and in the registry. Tests: `TestCheckAggregatesAllDiffs`, `TestRunTruncatesDetail`, `TestRunCaseTimeoutAndBudget`, `TestCheckTranscriptNotContains`, `TestTiersPruneSavesTokensOn20kOutput`, golden `tiers-prune`.
- Background tasks, local pages and the panel's narrowest width: the panel gains a seventh tab, Tasks, that lists every background command with its full command line, state, output file and a labelled Stop or Dismiss button (clicking a task card in the chat's background strip opens it there), and the strip's title is now "Background tasks" with a "Still using tokens · …" line on a running background chat, a labelled 28px Stop button and a chevron that folds the command line open and shut. A background command that names a local port (`http://127.0.0.1:5173/...`, `localhost:5173`, `--port 5173`, `--port=5173`, `-p 5173`, `PORT=5173`) opens that page in the web tab once a TCP probe answers (polled up to 60s, and never after the task is stopped). Stopping a background task now ends its whole process tree, including children a packaged shell (`pwsh.exe` from WindowsApps) starts outside the job object: the poll records descendants from a process snapshot and `Kill` terminates them before and after closing the job, so a dev server no longer keeps serving after Stop. The panel's minimum width is 400 so all seven tabs stay whole beside the window controls, and the web tab's Reload button logs each press, reopens the address when the view is missing, and runs the reload off the click handler. Tests: `TestPanelTabsFitAtMinWidth`, `TestLocalServiceOf`, `TestWatchLocalServiceOpensPage`, `TestWatchLocalServiceStaysClosedAfterStop`, `TestProbeLocalServiceFindsNothingOnAClosedPort`, `TestTasksTabShowsTaskDetail`, `TestTasksTabIsEmptyWithoutTasks`, `TestBackgroundTaskCardOpensPanelAndFolds`, `TestTasksTabDismissesFinishedTask`, `TestWebReloadReopensAddressWithoutView`, `TestKillEndsTreeOfPackagedShell`.
