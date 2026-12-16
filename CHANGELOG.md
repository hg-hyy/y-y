# Changelog

What each release of yy changed. The section of a version becomes the
release notes the update window shows (see `docs/roadmap.md` P0-2).

## 0.1.0

First release with signed updates.

- Desktop window with chats, projects, and the right-hand panel (web, files,
  terminal, editor).
- Agent tools: files, search (ripgrep), shell, SSH, browser, web search,
  time, MCP servers, skills.
- Approval modes, unsafe mode for the session, trusted folders, token usage
  page, Chinese and English interface. The default approval mode is `network`:
  writes inside the workspace still run without asking, while network calls
  (`fetch_url`, `web_search`, `ssh`, `browser_*`, network shell commands) and
  external tools ask first. Configs that already saved `auto` or `always` keep
  their mode; `unsafe` or unknown values fall back to `network`.
- Signed in-place updates from GitHub Releases, with rollback of an update
  that fails to start.
