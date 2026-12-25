package memory

import (
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"
)

// validate checks and normalizes an entry for writing.
func validate(e Entry) (Entry, error) {
	e.Name = NormalizeName(e.Name)
	if e.Name == "" {
		return Entry{}, errors.New("memory name must contain letters or digits (at most 64 characters, not \"memory\")")
	}
	e.Type = strings.ToLower(strings.TrimSpace(e.Type))
	if e.Type == "" {
		e.Type = "project"
	}
	if !ValidType(e.Type) {
		return Entry{}, fmt.Errorf("memory type %q is not one of %s", e.Type, strings.Join(Types, ", "))
	}
	e.Source = strings.ToLower(strings.TrimSpace(e.Source))
	if e.Source == "" {
		e.Source = SourceAssistant
	}
	if !ValidSource(e.Source) {
		return Entry{}, fmt.Errorf("memory source %q is not one of %s", e.Source, strings.Join(Sources, ", "))
	}
	e.Description = strings.Join(strings.Fields(e.Description), " ")
	if e.Description == "" {
		return Entry{}, errors.New("memory description is required: one short line saying what the note holds")
	}
	if utf8.RuneCountInString(e.Description) > 200 {
		e.Description = string([]rune(e.Description)[:199]) + "…"
	}
	e.Content = strings.TrimSpace(e.Content)
	if e.Content == "" {
		return Entry{}, errors.New("memory content is required")
	}
	return e, nil
}

// render writes an entry as a Markdown file with frontmatter.
func render(e Entry) string {
	var b strings.Builder
	b.WriteString("---\n")
	fmt.Fprintf(&b, "type: %s\n", e.Type)
	fmt.Fprintf(&b, "description: %s\n", e.Description)
	fmt.Fprintf(&b, "created: %s\n", e.Created)
	fmt.Fprintf(&b, "updated: %s\n", e.Updated)
	if e.Source != "" {
		fmt.Fprintf(&b, "source: %s\n", e.Source)
	}
	if e.Supersedes != "" {
		fmt.Fprintf(&b, "supersedes: %s\n", e.Supersedes)
	}
	b.WriteString("---\n\n")
	b.WriteString(e.Content)
	b.WriteString("\n")
	return b.String()
}

// parseEntry reads a note file; a file without frontmatter is kept as body
// with the defaults, so a hand-written note still works. A file without a
// source line is read as an assistant note, except a hand-written one with
// no frontmatter at all, which is read as the person's own (user).
func parseEntry(name, data string) Entry {
	e := Entry{Name: name, Type: "project", Source: SourceAssistant}
	text := strings.ReplaceAll(data, "\r\n", "\n")
	if !strings.HasPrefix(text, "---\n") {
		e.Content = strings.TrimSpace(text)
		e.Source = SourceUser
		return e
	}
	rest := text[len("---\n"):]
	end := strings.Index(rest, "\n---")
	if end < 0 {
		e.Content = strings.TrimSpace(text)
		e.Source = SourceUser
		return e
	}
	head := rest[:end]
	e.Content = strings.TrimSpace(strings.TrimPrefix(rest[end+len("\n---"):], "\n"))
	for _, line := range strings.Split(head, "\n") {
		key, val, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		val = strings.TrimSpace(val)
		switch strings.TrimSpace(key) {
		case "type":
			if ValidType(strings.ToLower(val)) {
				e.Type = strings.ToLower(val)
			}
		case "description":
			e.Description = val
		case "created":
			e.Created = val
		case "updated":
			e.Updated = val
		case "source":
			if ValidSource(strings.ToLower(val)) {
				e.Source = strings.ToLower(val)
			}
		case "supersedes":
			e.Supersedes = val
		}
	}
	return e
}
