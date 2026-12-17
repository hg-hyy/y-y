# Changelog

What each release of yy changed. The section of a version becomes the
release notes the update window shows (see `docs/roadmap.md` P0-2).

## 0.1.0

First release with signed updates.

- Desktop window with chats, projects, and the right-hand panel (web, files,
  terminal, editor).
- Agent tools: files, search (ripgrep), shell, SSH, SFTP file access
  (`ssh_file`: read, write and list remote files over SFTP), browser, web
  search, time, MCP servers, skills.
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
