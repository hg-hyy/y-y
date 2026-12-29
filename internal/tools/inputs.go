// The argument shapes of the built-in tools. A field with omitempty is
// optional in the JSON schema; the jsonschema tag is the description the
// model reads, so keep them short: every description rides in every request.
package tools

import (
	"bytes"
	"encoding/json"
)

// ReadInput is read_file's arguments.
type ReadInput struct {
	Path   string `json:"path"`
	Offset int    `json:"offset,omitempty" jsonschema:"start character offset"`
	Tail   int    `json:"tail,omitempty" jsonschema:"show the last N lines"`
}

// WriteInput is write_file's arguments.
type WriteInput struct {
	Path    string `json:"path"`
	Content string `json:"content"`
}

// EditInput is edit_file's arguments.
type EditInput struct {
	Path       string `json:"path"`
	OldText    string `json:"old_text" jsonschema:"exact text to replace"`
	NewText    string `json:"new_text" jsonschema:"replacement text"`
	ReplaceAll bool   `json:"replace_all,omitempty" jsonschema:"replace every match"`
}

// OpenArtifactInput is open_artifact's arguments.
type OpenArtifactInput struct {
	Path string `json:"path"`
}

// BashInput is bash's arguments.
type BashInput struct {
	Command     string `json:"command"`
	TimeoutS    int    `json:"timeout_s,omitempty" jsonschema:"timeout in seconds"`
	Description string `json:"description,omitempty" jsonschema:"short note on what it does"`
}

// RGInput is rg's arguments: a ripgrep pattern and where to look for it.
type RGInput struct {
	Pattern    string `json:"pattern" jsonschema:"ripgrep regular expression"`
	Path       string `json:"path,omitempty" jsonschema:"file or folder (default: workspace)"`
	Glob       string `json:"glob,omitempty" jsonschema:"e.g. *.go"`
	IgnoreCase bool   `json:"ignore_case,omitempty" jsonschema:"case-insensitive"`
	MaxResults int    `json:"max_results,omitempty" jsonschema:"1-200 (default 50)"`
}

// AskOption is one suggested answer of ask_user: a plain label, or an object
// that also says what the choice means, shows longer text on hover and marks
// itself as the suggested one. In JSON a plain string is accepted as the
// label alone, and a plain label is written back as a string, so calls and
// stored transcripts written before options were objects still work.
type AskOption struct {
	Label       string `json:"label" jsonschema:"the choice shown as a button"`
	Description string `json:"description,omitempty" jsonschema:"a line under the label saying what the choice means"`
	Preview     string `json:"preview,omitempty" jsonschema:"longer text shown when hovering the option"`
	Recommended bool   `json:"recommended,omitempty" jsonschema:"mark this as the suggested choice"`
}

// UnmarshalJSON reads a plain string as the option's label, or an object
// with a label and its details. Anything else leaves the option empty, so a
// malformed entry is dropped rather than failing the whole call.
func (o *AskOption) UnmarshalJSON(data []byte) error {
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 {
		*o = AskOption{}
		return nil
	}
	switch trimmed[0] {
	case '"':
		var label string
		if err := json.Unmarshal(trimmed, &label); err != nil {
			return err
		}
		*o = AskOption{Label: label}
	case '{':
		type plain AskOption
		var p plain
		if err := json.Unmarshal(trimmed, &p); err != nil {
			return err
		}
		*o = AskOption(p)
	default:
		*o = AskOption{}
	}
	return nil
}

// MarshalJSON writes an option that carries only a label as that plain
// string, and one with details as an object.
func (o AskOption) MarshalJSON() ([]byte, error) {
	if o.Description == "" && o.Preview == "" && !o.Recommended {
		return json.Marshal(o.Label)
	}
	type plain AskOption
	return json.Marshal(plain(o))
}

// AskStepInput is one question of ask_user when the model asks several:
// shown one step at a time with back and next navigation.
type AskStepInput struct {
	Question    string      `json:"question" jsonschema:"the question for the person"`
	Options     []AskOption `json:"options,omitempty" jsonschema:"suggested answers as buttons: a string, or an object with label, description, preview and recommended"`
	MultiSelect bool        `json:"multi_select,omitempty" jsonschema:"let several options be picked together (default: one)"`
}

// UnmarshalJSON reads a plain string as a question with no options, or an
// object with the question and its details, so a model that writes the
// questions as strings still asks them.
func (s *AskStepInput) UnmarshalJSON(data []byte) error {
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 {
		*s = AskStepInput{}
		return nil
	}
	switch trimmed[0] {
	case '"':
		var q string
		if err := json.Unmarshal(trimmed, &q); err != nil {
			return err
		}
		*s = AskStepInput{Question: q}
	case '{':
		type plain AskStepInput
		var p plain
		if err := json.Unmarshal(trimmed, &p); err != nil {
			return err
		}
		*s = AskStepInput(p)
	default:
		*s = AskStepInput{}
	}
	return nil
}

// AskUserInput is ask_user's arguments: a question for the person, and the
// choices the dialog offers beside the field for an answer of their own; or
// several questions shown one at a time.
type AskUserInput struct {
	Question    string         `json:"question,omitempty" jsonschema:"the question for the person"`
	Options     []AskOption    `json:"options,omitempty" jsonschema:"suggested answers as buttons: a string, or an object with label, description, preview and recommended"`
	MultiSelect bool           `json:"multi_select,omitempty" jsonschema:"let several options be picked together (default: one)"`
	Questions   []AskStepInput `json:"questions,omitempty" jsonschema:"several questions shown one at a time with back and next navigation (up to 6 in all)"`
}

// UnmarshalJSON reads ask_user's arguments, also accepting questions written
// as a string or an object instead of an array: a model that sends one
// question under questions, or the questions as a JSON-encoded string, still
// asks them instead of failing the call. A single question object under
// questions takes the top-level options and multi_select when it has none of
// its own, as question does.
func (in *AskUserInput) UnmarshalJSON(data []byte) error {
	type plain AskUserInput
	aux := struct {
		*plain
		Questions json.RawMessage `json:"questions,omitempty"`
	}{plain: (*plain)(in)}
	if err := json.Unmarshal(data, &aux); err != nil {
		return err
	}
	in.Questions = nil
	raw := bytes.TrimSpace(aux.Questions)
	if len(raw) == 0 || bytes.Equal(raw, []byte("null")) {
		return nil
	}
	switch raw[0] {
	case '[':
		return json.Unmarshal(raw, &in.Questions)
	case '{':
		var one AskStepInput
		if err := json.Unmarshal(raw, &one); err != nil {
			return err
		}
		if len(one.Options) == 0 && len(in.Options) > 0 {
			one.Options = in.Options
		}
		if in.MultiSelect {
			one.MultiSelect = true
		}
		in.Questions = []AskStepInput{one}
	case '"':
		var text string
		if err := json.Unmarshal(raw, &text); err != nil {
			return err
		}
		if inner := bytes.TrimSpace([]byte(text)); len(inner) > 0 && (inner[0] == '[' || inner[0] == '{') {
			var steps []AskStepInput
			if err := json.Unmarshal(inner, &steps); err == nil {
				in.Questions = steps
				return nil
			}
			var one AskStepInput
			if err := json.Unmarshal(inner, &one); err == nil {
				in.Questions = []AskStepInput{one}
				return nil
			}
		}
		if in.Question == "" {
			in.Question = text
			return nil
		}
		in.Questions = []AskStepInput{{Question: text}}
	}
	return nil
}

// FanoutInput is fanout's arguments: up to three independent research
// questions to run in parallel, each in its own read-only subagent context,
// and the report cap per question.
type FanoutInput struct {
	Questions   []string `json:"questions" jsonschema:"1-3 independent self-contained questions to research in parallel"`
	MaxCharsPer int      `json:"max_chars_per,omitempty" jsonschema:"report cap per question in characters (default 4000, max 8000)"`
}

// LibraryAddInput is library_add's arguments: a URL to fetch (crawling the
// same host a little when depth is above zero) or a workspace file to store.
type LibraryAddInput struct {
	URL      string   `json:"url,omitempty" jsonschema:"http(s) page to fetch"`
	Path     string   `json:"path,omitempty" jsonschema:"workspace file instead of a URL"`
	Tags     []string `json:"tags,omitempty" jsonschema:"up to 8 labels"`
	Summary  string   `json:"summary,omitempty" jsonschema:"one-line note"`
	Depth    int      `json:"depth,omitempty" jsonschema:"same-host hops 0-2 (default 0)"`
	MaxPages int      `json:"max_pages,omitempty" jsonschema:"pages to fetch (default 5, max 20)"`
}

// LibrarySearchInput is library_search's arguments.
type LibrarySearchInput struct {
	Query string   `json:"query,omitempty" jsonschema:"words that must all appear"`
	Tags  []string `json:"tags,omitempty" jsonschema:"items with all these tags"`
	Limit int      `json:"limit,omitempty" jsonschema:"1-50 (default 10)"`
}

// LibraryOpenInput is library_open's arguments: an item and a line window.
type LibraryOpenInput struct {
	ID    string `json:"id" jsonschema:"item id, like lib:8f3c1a2b9d0e"`
	From  int    `json:"from,omitempty" jsonschema:"first line (default 1)"`
	Lines int    `json:"lines,omitempty" jsonschema:"lines (default 120, max 400)"`
}

// ChatSearchInput is search_chats' arguments: words to find in past chats,
// or a chat id with a turn range to read those turns in full, plus the
// optional switches for tool data, context blocks, side chats and the limit.
type ChatSearchInput struct {
	Query          string `json:"query,omitempty" jsonschema:"words to find; every word must match, quote a phrase with double quotes; required unless chat_id is given"`
	ChatID         string `json:"chat_id,omitempty" jsonschema:"chat id from a search hit; read this chat's turns instead of searching"`
	FromTurn       int    `json:"from_turn,omitempty" jsonschema:"first turn to read with chat_id (default 1)"`
	ToTurn         int    `json:"to_turn,omitempty" jsonschema:"last turn to read with chat_id (default from_turn+2, at most 10 turns)"`
	IncludeContext bool   `json:"include_context,omitempty" jsonschema:"keep the <context> block at the start of a user turn"`
	IncludeTools   bool   `json:"include_tools,omitempty" jsonschema:"with chat_id, add tool call and result summaries to the turns read; searching never matches tool calls or outputs"`
	IncludeSide    bool   `json:"include_side,omitempty" jsonschema:"also search side chats; with chat_id, allow reading a side chat"`
	Limit          int    `json:"limit,omitempty" jsonschema:"1-20 (default 10)"`
}

// SearchInput is web_search's arguments.
type SearchInput struct {
	Query      string `json:"query"`
	MaxResults int    `json:"max_results,omitempty" jsonschema:"1-10 (default 5)"`
}

// SSHInput is ssh's arguments: one command run on a remote host.
type SSHInput struct {
	Host         string `json:"host" jsonschema:"user@host or ~/.ssh/config alias"`
	Command      string `json:"command"`
	Port         int    `json:"port,omitempty" jsonschema:"default from ssh config, else 22"`
	IdentityFile string `json:"identity_file,omitempty" jsonschema:"private key path"`
	TimeoutS     int    `json:"timeout_s,omitempty" jsonschema:"timeout in seconds"`
}

// SSHFileInput is ssh_file's arguments: read, write or list one file or
// folder on a remote host over SFTP.
type SSHFileInput struct {
	Host         string `json:"host" jsonschema:"user@host, host:port or ~/.ssh/config alias"`
	Op           string `json:"op" jsonschema:"read, write or list"`
	Path         string `json:"path" jsonschema:"remote file or folder path"`
	Content      string `json:"content,omitempty" jsonschema:"text for write, max 1 MiB"`
	Offset       int    `json:"offset,omitempty" jsonschema:"read start byte"`
	IdentityFile string `json:"identity_file,omitempty" jsonschema:"private key path"`
}

// BrowserOpenInput is browser_open's arguments.
type BrowserOpenInput struct {
	URL string `json:"url"`
}

// BrowserSnapshotInput is browser_snapshot's arguments.
type BrowserSnapshotInput struct {
	MaxChars int `json:"max_chars,omitempty" jsonschema:"500-20000 (default 4000)"`
}

// BrowserScreenshotInput is browser_screenshot's arguments: none, it captures
// the page as it is.
type BrowserScreenshotInput struct{}

// BrowserClickInput is browser_click's arguments: the element to click, named
// by its browser_snapshot ref or by a CSS selector.
type BrowserClickInput struct {
	Ref      int    `json:"ref,omitempty" jsonschema:"element number from browser_snapshot"`
	Selector string `json:"selector,omitempty" jsonschema:"CSS selector"`
}

// BrowserTypeInput is browser_type's arguments: text typed into an input,
// optionally followed by Enter to submit.
type BrowserTypeInput struct {
	Text     string `json:"text"`
	Ref      int    `json:"ref,omitempty" jsonschema:"element number from browser_snapshot"`
	Selector string `json:"selector,omitempty" jsonschema:"CSS selector"`
	Submit   bool   `json:"submit,omitempty" jsonschema:"press Enter after typing"`
}

// BrowserEvalInput is browser_eval's arguments.
type BrowserEvalInput struct {
	Script string `json:"script" jsonschema:"JavaScript; use return for the result"`
}

// DesktopScreenshotInput is desktop_screenshot's arguments: none, it captures
// the whole desktop as it is.
type DesktopScreenshotInput struct{}

// DesktopWindowsInput is desktop_windows' arguments: none.
type DesktopWindowsInput struct{}

// DesktopFocusInput is desktop_focus' arguments: a window id from
// desktop_windows.
type DesktopFocusInput struct {
	ID uint64 `json:"id"`
}

// DesktopMouseInput is desktop_mouse's arguments: one pointer action at a
// screen position in virtual-screen pixels.
type DesktopMouseInput struct {
	Action string `json:"action" jsonschema:"move, click or scroll"`
	X      int    `json:"x,omitempty" jsonschema:"screen x in pixels"`
	Y      int    `json:"y,omitempty" jsonschema:"screen y in pixels"`
	Button string `json:"button,omitempty" jsonschema:"left (default), right or middle"`
	Count  int    `json:"count,omitempty" jsonschema:"1-3 (default 1)"`
	Amount int    `json:"amount,omitempty" jsonschema:"notches, -20..20, up positive"`
}

// DesktopKeyboardInput is desktop_keyboard's arguments: text typed as
// keystrokes, or one key chord such as ctrl+s.
type DesktopKeyboardInput struct {
	Action string `json:"action" jsonschema:"type or key"`
	Text   string `json:"text,omitempty" jsonschema:"text to type (action=type, max 2000)"`
	Keys   string `json:"keys,omitempty" jsonschema:"chord like ctrl+s (action=key)"`
}

// DesktopUIAInput is desktop_uia's arguments: read a window's control tree
// or act on one control by its ref.
type DesktopUIAInput struct {
	Action      string `json:"action" jsonschema:"snapshot, find, invoke, set_value, get_value or wait_for"`
	Window      uint64 `json:"window,omitempty" jsonschema:"window id from desktop_windows (default: foreground)"`
	Ref         string `json:"ref,omitempty" jsonschema:"control ref from snapshot or find"`
	Name        string `json:"name,omitempty" jsonschema:"control name substring for find or wait_for"`
	Text        string `json:"text,omitempty" jsonschema:"text for set_value (max 4000)"`
	MaxElements int    `json:"max_elements,omitempty" jsonschema:"snapshot 1-300 (default 80); find 1-100 (default 20)"`
	Depth       int    `json:"depth,omitempty" jsonschema:"tree depth 1-8"`
	TimeoutMS   int    `json:"timeout_ms,omitempty" jsonschema:"wait_for 100-30000 ms (default 5000)"`
}

// DesktopWindowInput is desktop_window's arguments: change a window or list
// the monitors.
type DesktopWindowInput struct {
	Action string `json:"action" jsonschema:"move, resize, close, minimize, maximize, restore or monitors"`
	ID     uint64 `json:"id,omitempty" jsonschema:"window id from desktop_windows"`
	X      int    `json:"x,omitempty" jsonschema:"screen x for move"`
	Y      int    `json:"y,omitempty" jsonschema:"screen y for move"`
	W      int    `json:"w,omitempty" jsonschema:"width for resize, 120-8000"`
	H      int    `json:"h,omitempty" jsonschema:"height for resize, 80-8000"`
}

// DesktopClipboardInput is desktop_clipboard's arguments: read, replace or
// clear the clipboard text.
type DesktopClipboardInput struct {
	Action string `json:"action" jsonschema:"get, set or clear"`
	Text   string `json:"text,omitempty" jsonschema:"text for set (max 20000)"`
}

// DesktopProcsInput is desktop_procs' arguments: list running processes or
// end one.
type DesktopProcsInput struct {
	Action string `json:"action" jsonschema:"list or kill"`
	PID    uint64 `json:"pid,omitempty" jsonschema:"process id for kill"`
	Name   string `json:"name,omitempty" jsonschema:"image name substring for list"`
	Limit  int    `json:"limit,omitempty" jsonschema:"1-200 (default 30)"`
}

// SkillInstallInput is skill_install's arguments: a SKILL.md given as text,
// written into the person's skills folder.
type SkillInstallInput struct {
	Name    string `json:"name,omitempty" jsonschema:"folder name; default from front matter"`
	Content string `json:"content" jsonschema:"full SKILL.md with front matter"`
	Force   bool   `json:"force,omitempty" jsonschema:"replace an existing skill"`
}

// MCPAddInput is mcp_add's arguments: a stdio server (command, args, env) or
// an HTTP server (url, headers).
type MCPAddInput struct {
	Name    string            `json:"name" jsonschema:"letters, digits, . _ -"`
	Command string            `json:"command,omitempty" jsonschema:"stdio program"`
	Args    []string          `json:"args,omitempty" jsonschema:"command arguments"`
	Env     map[string]string `json:"env,omitempty" jsonschema:"extra environment variables"`
	URL     string            `json:"url,omitempty" jsonschema:"HTTP endpoint instead of a command"`
	Headers map[string]string `json:"headers,omitempty" jsonschema:"e.g. Authorization"`
}

// TaskStatusInput is task_status' arguments: one background task's id, or
// zero to list this chat's background tasks.
type TaskStatusInput struct {
	ID int `json:"id,omitempty" jsonschema:"task id; omit to list this chat's tasks"`
}

// TaskStopInput is task_stop's arguments: the background task to stop.
type TaskStopInput struct {
	ID int `json:"id" jsonschema:"id of the running background task"`
}

// RequestToolsInput is request_tools' arguments: an MCP server group to
// unlock, or empty to list the groups.
type RequestToolsInput struct {
	Group string `json:"group,omitempty" jsonschema:"MCP server group to unlock; omit to list groups"`
}
