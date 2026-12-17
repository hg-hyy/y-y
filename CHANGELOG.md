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
