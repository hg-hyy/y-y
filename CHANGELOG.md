# Changelog

What each release of yy changed. The section of a version becomes the
release notes the update window shows (see `docs/roadmap.md` P0-2).

## 0.1.0

First release with signed updates.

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
  page, Chinese and English interface. The default approval mode is `network`:
  writes inside the workspace still run without asking, while network calls
  (`fetch_url`, `web_search`, `ssh`, `ssh_file`, `browser_*`, network shell
  commands) and external tools ask first. Configs that already saved `auto` or
  `always` keep their mode; `unsafe` or unknown values fall back to `network`.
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
