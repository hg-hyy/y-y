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
