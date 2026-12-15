package skills

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Command is a custom slash command: a Markdown file whose text yy sends to
// the model, with $ARGUMENTS replaced by what the person typed after the
// command's name.
type Command struct {
	Name string
	// Description is the frontmatter description, shown in the / menu.
	Description string
	// Path is the Markdown file itself.
	Path string
	// Template is the file's text without its frontmatter.
	Template string
}

// DiscoverCommands scans dirs in order for <dir>/*.md. A later command with
// the same name (ignoring case) replaces an earlier one (a project's command
// wins over the person's); the result is sorted by name.
func DiscoverCommands(dirs []string) []Command {
	found := map[string]Command{}
	var order []string
	for _, root := range dirs {
		entries, err := os.ReadDir(root)
		if err != nil {
			continue
		}
		for _, e := range entries {
			if e.IsDir() {
				continue
			}
			ext := filepath.Ext(e.Name())
			if !strings.EqualFold(ext, ".md") {
				continue
			}
			name := strings.TrimSuffix(e.Name(), ext)
			if name == "" {
				continue
			}
			key := strings.ToLower(name)
			f := filepath.Join(root, e.Name())
			data, err := os.ReadFile(f)
			if err != nil {
				continue
			}
			text := strings.ReplaceAll(string(data), "\r\n", "\n")
			meta := FrontMatter(text)
			if _, seen := found[key]; !seen {
				order = append(order, key)
			}
			found[key] = Command{
				Name:        name,
				Description: oneLine(meta["description"], 500),
				Path:        f,
				Template:    strings.TrimSpace(body(text)),
			}
		}
	}
	out := make([]Command, 0, len(found))
	for _, name := range order {
		out = append(out, found[name])
	}
	sort.SliceStable(out, func(i, j int) bool {
		a, b := strings.ToLower(out[i].Name), strings.ToLower(out[j].Name)
		if a != b {
			return a < b
		}
		return out[i].Name < out[j].Name
	})
	return out
}

// body returns the text after the frontmatter block, or text itself when
// there is none.
func body(text string) string {
	lines := strings.Split(text, "\n")
	if len(lines) == 0 || strings.TrimSpace(lines[0]) != "---" {
		return text
	}
	for i := 1; i < len(lines); i++ {
		if strings.TrimSpace(lines[i]) == "---" {
			return strings.Join(lines[i+1:], "\n")
		}
	}
	return text
}

// Expand fills the command's template with the arguments typed after its
// name: every $ARGUMENTS becomes args. A template without the placeholder
// gets the arguments appended on a line of its own.
func (c Command) Expand(args string) string {
	args = strings.TrimSpace(args)
	t := c.Template
	if strings.Contains(t, "$ARGUMENTS") {
		return strings.TrimSpace(strings.ReplaceAll(t, "$ARGUMENTS", args))
	}
	if args == "" {
		return strings.TrimSpace(t)
	}
	return strings.TrimSpace(t + "\n\n" + args)
}
