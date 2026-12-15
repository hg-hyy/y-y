// Package skills finds the Agent Skills a folder offers: a directory with a
// SKILL.md that opens with a name and a description. A later directory (the
// project's) replaces an earlier one (the person's) by name.
package skills

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Skill is one SKILL.md as the context block and the slash commands read it.
type Skill struct {
	Name        string
	Description string
	// Path is the SKILL.md file itself.
	Path string
	// ModelInvocation is false when the skill says disable-model-invocation,
	// which keeps it out of the model's context while leaving it available to
	// the person.
	ModelInvocation bool
}

// Discover scans dirs in order for <dir>/*/SKILL.md. A later skill with the
// same name replaces an earlier one; the result is sorted by name.
func Discover(dirs []string) []Skill {
	found := map[string]Skill{}
	var order []string
	for _, root := range dirs {
		entries, err := os.ReadDir(root)
		if err != nil {
			continue
		}
		for _, e := range entries {
			if !e.IsDir() {
				continue
			}
			f := filepath.Join(root, e.Name(), "SKILL.md")
			data, err := os.ReadFile(f)
			if err != nil {
				continue
			}
			head := string(data)
			if len(head) > 8000 {
				head = head[:8000]
			}
			meta := FrontMatter(head)
			name := strings.TrimSpace(meta["name"])
			if name == "" {
				name = e.Name()
			}
			if _, seen := found[name]; !seen {
				order = append(order, name)
			}
			found[name] = Skill{
				Name:            name,
				Description:     oneLine(meta["description"], 500),
				Path:            f,
				ModelInvocation: modelInvocation(meta["disable-model-invocation"]),
			}
		}
	}
	out := make([]Skill, 0, len(found))
	for _, name := range order {
		out = append(out, found[name])
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// FrontMatter reads the `key: value` lines between the two `---` lines that
// open a SKILL.md. A value may be quoted, or run over indented lines after
// `>` or `|`. Nothing else of YAML is read: a skill needs its name and
// description only.
func FrontMatter(text string) map[string]string {
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	if len(lines) == 0 || strings.TrimSpace(lines[0]) != "---" {
		return map[string]string{}
	}
	out := map[string]string{}
	key := ""
	for _, line := range lines[1:] {
		if strings.TrimSpace(line) == "---" {
			break
		}
		if key != "" && (strings.HasPrefix(line, " ") || strings.HasPrefix(line, "\t")) {
			out[key] = strings.TrimSpace(out[key] + " " + strings.TrimSpace(line))
			continue
		}
		name, value, ok := strings.Cut(line, ":")
		name = strings.TrimSpace(name)
		if !ok || name == "" || strings.HasPrefix(strings.TrimLeft(line, " \t"), "#") {
			continue
		}
		key = name
		value = strings.TrimSpace(value)
		switch value {
		case ">", "|", ">-", "|-":
			out[key] = ""
		default:
			out[key] = strings.Trim(value, `"'`)
		}
	}
	return out
}

// modelInvocation reports whether a skill may be offered to the model:
// disable-model-invocation: true (or yes, or 1) keeps it out of the context.
func modelInvocation(value string) bool {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "true", "yes", "1":
		return false
	}
	return true
}

// AllowsModel reports whether a SKILL.md's text lets the model see and invoke
// the skill; disable-model-invocation: true keeps it to its /NAME command.
func AllowsModel(text string) bool {
	return modelInvocation(FrontMatter(text)["disable-model-invocation"])
}

func oneLine(s string, max int) string {
	s = strings.Join(strings.Fields(s), " ")
	if r := []rune(s); len(r) > max {
		return string(r[:max])
	}
	return s
}
