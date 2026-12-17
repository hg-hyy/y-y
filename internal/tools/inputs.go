// The argument shapes of the built-in tools. A field with omitempty is
// optional in the JSON schema; the jsonschema tag is the description the
// model reads, so keep them short.
package tools

// ReadInput is read_file's arguments.
type ReadInput struct {
	Path   string `json:"path" jsonschema:"file path, relative to the workspace or absolute"`
	Offset int    `json:"offset,omitempty" jsonschema:"character offset to start from"`
	Tail   int    `json:"tail,omitempty" jsonschema:"show only the last N lines instead"`
}

// WriteInput is write_file's arguments.
type WriteInput struct {
	Path    string `json:"path" jsonschema:"file path, relative to the workspace or absolute"`
	Content string `json:"content" jsonschema:"the full new content of the file"`
}

// EditInput is edit_file's arguments.
type EditInput struct {
	Path       string `json:"path" jsonschema:"file path, relative to the workspace or absolute"`
	OldText    string `json:"old_text" jsonschema:"exact text to replace, copied from the file"`
	NewText    string `json:"new_text" jsonschema:"text that replaces it"`
	ReplaceAll bool   `json:"replace_all,omitempty" jsonschema:"replace every match instead of only one"`
}

// BashInput is bash's arguments.
type BashInput struct {
	Command     string `json:"command" jsonschema:"the command line to run"`
	TimeoutS    int    `json:"timeout_s,omitempty" jsonschema:"timeout in seconds"`
	Description string `json:"description,omitempty" jsonschema:"a short note on what the command does"`
}

// RGInput is rg's arguments: a ripgrep pattern and where to look for it.
type RGInput struct {
	Pattern    string `json:"pattern" jsonschema:"regular expression to search for (ripgrep syntax)"`
	Path       string `json:"path,omitempty" jsonschema:"file or folder to search, relative to the workspace (default: the workspace)"`
	Glob       string `json:"glob,omitempty" jsonschema:"only search files matching this glob, e.g. *.go"`
	IgnoreCase bool   `json:"ignore_case,omitempty" jsonschema:"match case-insensitively"`
	MaxResults int    `json:"max_results,omitempty" jsonschema:"maximum matching lines to return, 1-200 (default 50)"`
}

// AskUserInput is ask_user's arguments: a question for the person, and the
// choices the dialog offers beside the field for an answer of their own.
type AskUserInput struct {
	Question string   `json:"question" jsonschema:"the question to ask the user"`
	Options  []string `json:"options,omitempty" jsonschema:"suggested answers shown as buttons; the user can still type their own"`
}

// SearchInput is web_search's arguments.
type SearchInput struct {
	Query      string `json:"query" jsonschema:"what to search for"`
	MaxResults int    `json:"max_results,omitempty" jsonschema:"how many results to return, 1-10 (default 5)"`
}

// SSHInput is ssh's arguments: one command run on a remote host.
type SSHInput struct {
	Host         string `json:"host" jsonschema:"user@host, or a ~/.ssh/config alias"`
	Command      string `json:"command" jsonschema:"shell command to run on the remote host"`
	Port         int    `json:"port,omitempty" jsonschema:"SSH port (default from ssh config, else 22)"`
	IdentityFile string `json:"identity_file,omitempty" jsonschema:"private key path (default ~/.ssh keys or ssh-agent)"`
	TimeoutS     int    `json:"timeout_s,omitempty" jsonschema:"timeout in seconds"`
}

// SSHFileInput is ssh_file's arguments: read, write or list one file or
// folder on a remote host over SFTP.
type SSHFileInput struct {
	Host         string `json:"host" jsonschema:"user@host, host:port, or a ~/.ssh/config alias"`
	Op           string `json:"op" jsonschema:"read, write or list"`
	Path         string `json:"path" jsonschema:"remote file or folder path"`
	Content      string `json:"content,omitempty" jsonschema:"full text to write (op=write, max 1 MiB)"`
	Offset       int    `json:"offset,omitempty" jsonschema:"byte offset to start reading from (op=read)"`
	IdentityFile string `json:"identity_file,omitempty" jsonschema:"private key path (default ~/.ssh keys or ssh-agent)"`
}

// BrowserOpenInput is browser_open's arguments.
type BrowserOpenInput struct {
	URL string `json:"url" jsonschema:"web address, or a local HTML file path, to open in the right-panel browser"`
}

// BrowserSnapshotInput is browser_snapshot's arguments.
type BrowserSnapshotInput struct {
	MaxChars int `json:"max_chars,omitempty" jsonschema:"how much visible page text to return, 500-20000 (default 4000)"`
}

// BrowserScreenshotInput is browser_screenshot's arguments: none, it captures
// the page as it is.
type BrowserScreenshotInput struct{}

// BrowserClickInput is browser_click's arguments: the element to click, named
// by its browser_snapshot ref or by a CSS selector.
type BrowserClickInput struct {
	Ref      int    `json:"ref,omitempty" jsonschema:"element number from the last browser_snapshot"`
	Selector string `json:"selector,omitempty" jsonschema:"CSS selector of the element to click"`
}

// BrowserTypeInput is browser_type's arguments: text typed into an input,
// optionally followed by Enter to submit.
type BrowserTypeInput struct {
	Text     string `json:"text" jsonschema:"text to type into the field"`
	Ref      int    `json:"ref,omitempty" jsonschema:"element number from the last browser_snapshot"`
	Selector string `json:"selector,omitempty" jsonschema:"CSS selector of the input to type into"`
	Submit   bool   `json:"submit,omitempty" jsonschema:"press Enter or submit the form after typing"`
}

// BrowserEvalInput is browser_eval's arguments.
type BrowserEvalInput struct {
	Script string `json:"script" jsonschema:"JavaScript expression, or statements using return, run in the page"`
}

// DesktopScreenshotInput is desktop_screenshot's arguments: none, it captures
// the whole desktop as it is.
type DesktopScreenshotInput struct{}

// DesktopWindowsInput is desktop_windows' arguments: none.
type DesktopWindowsInput struct{}

// DesktopFocusInput is desktop_focus' arguments: a window id from
// desktop_windows.
type DesktopFocusInput struct {
	ID uint64 `json:"id" jsonschema:"window id from desktop_windows"`
}

// DesktopMouseInput is desktop_mouse's arguments: one pointer action at a
// screen position in virtual-screen pixels.
type DesktopMouseInput struct {
	Action string `json:"action" jsonschema:"move, click or scroll"`
	X      int    `json:"x,omitempty" jsonschema:"screen x in pixels"`
	Y      int    `json:"y,omitempty" jsonschema:"screen y in pixels"`
	Button string `json:"button,omitempty" jsonschema:"click button: left (default), right or middle"`
	Count  int    `json:"count,omitempty" jsonschema:"clicks, 1-3 (default 1)"`
	Amount int    `json:"amount,omitempty" jsonschema:"scroll notches, -20 to 20, positive is up"`
}

// DesktopKeyboardInput is desktop_keyboard's arguments: text typed as
// keystrokes, or one key chord such as ctrl+s.
type DesktopKeyboardInput struct {
	Action string `json:"action" jsonschema:"type or key"`
	Text   string `json:"text,omitempty" jsonschema:"text to type (action=type, max 2000 characters)"`
	Keys   string `json:"keys,omitempty" jsonschema:"key chord like ctrl+s or enter (action=key)"`
}

// SkillInstallInput is skill_install's arguments: a SKILL.md given as text,
// written into the person's skills folder.
type SkillInstallInput struct {
	Name    string `json:"name,omitempty" jsonschema:"skill folder name; defaults to name in the front matter"`
	Content string `json:"content" jsonschema:"full SKILL.md text with a --- front matter (name, description)"`
	Force   bool   `json:"force,omitempty" jsonschema:"replace an installed skill of the same name"`
}

// MCPAddInput is mcp_add's arguments: a stdio server (command, args, env) or
// an HTTP server (url, headers).
type MCPAddInput struct {
	Name    string            `json:"name" jsonschema:"server name: letters, digits, '.', '_' and '-'"`
	Command string            `json:"command,omitempty" jsonschema:"program to run (stdio)"`
	Args    []string          `json:"args,omitempty" jsonschema:"arguments for the command"`
	Env     map[string]string `json:"env,omitempty" jsonschema:"extra environment variables"`
	URL     string            `json:"url,omitempty" jsonschema:"HTTP endpoint (instead of a command)"`
	Headers map[string]string `json:"headers,omitempty" jsonschema:"HTTP headers, e.g. Authorization"`
}
