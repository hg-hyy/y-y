// Index, search and the <context> block of the memory store.
package memory

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Index is the scope's list of notes: one line per note, bounded by
// MaxIndexBytes; Shown is less than Total when the rest did not fit.
func (s *Store) Index(scope Scope, projectPath string) (Index, error) {
	entries, err := s.List(scope, projectPath)
	if err != nil {
		return Index{}, err
	}
	idx := Index{Total: len(entries)}
	for _, e := range entries {
		line := fmt.Sprintf("- [%s] %s — %s (updated %s)", e.Type, e.Name, e.Description, e.Updated)
		if len(line) > 240 {
			line = string([]rune(line)[:239]) + "…"
		}
		// Leave room for a final "showing N of M" line.
		if idx.Shown > 0 && usedBytes(idx.Lines)+len(line)+1+120 > MaxIndexBytes {
			break
		}
		if idx.Shown == 0 && len(line) > MaxIndexBytes {
			line = line[:MaxIndexBytes]
		}
		idx.Lines = append(idx.Lines, line)
		idx.Shown++
	}
	return idx, nil
}

func usedBytes(lines []string) int {
	n := 0
	for _, l := range lines {
		n += len(l) + 1
	}
	return n
}

// rebuildIndex writes MEMORY.md from the notes.
func (s *Store) rebuildIndex(scope Scope, projectPath string) error {
	dir, err := s.Dir(scope, projectPath)
	if err != nil {
		return err
	}
	idx, err := s.Index(scope, projectPath)
	if err != nil {
		return err
	}
	var b strings.Builder
	b.WriteString("# Memory\n\n")
	if idx.Total == 0 {
		b.WriteString("(no notes yet)\n")
	}
	for _, line := range idx.Lines {
		b.WriteString(line + "\n")
	}
	if idx.Shown < idx.Total {
		fmt.Fprintf(&b, "showing %d of %d entries; use memory_search to find the rest\n", idx.Shown, idx.Total)
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, indexFile), []byte(b.String()), 0o600)
}

// Search finds notes whose name, description or content contains the query,
// ignoring case. An empty query returns nothing.
func (s *Store) Search(scope Scope, projectPath, query string) ([]Hit, error) {
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		return nil, nil
	}
	entries, err := s.List(scope, projectPath)
	if err != nil {
		return nil, err
	}
	var hits []Hit
	for _, e := range entries {
		hay := strings.ToLower(e.Name + "\n" + e.Description + "\n" + e.Content)
		if !strings.Contains(hay, q) {
			continue
		}
		hits = append(hits, Hit{Name: e.Name, Type: e.Type, Description: e.Description, Snippet: snippet(e.Content, q)})
		if len(hits) >= 20 {
			break
		}
	}
	return hits, nil
}

// snippet is the first line of content that matches q, shortened.
func snippet(content, q string) string {
	for _, line := range strings.Split(content, "\n") {
		if strings.Contains(strings.ToLower(line), q) {
			line = strings.TrimSpace(line)
			if r := []rune(line); len(r) > 160 {
				line = string(r[:159]) + "…"
			}
			return line
		}
	}
	line := strings.Join(strings.Fields(content), " ")
	if r := []rune(line); len(r) > 160 {
		line = string(r[:159]) + "…"
	}
	return line
}

// Block is the <memory> block the <context> of a chat's first message
// carries: how to use the memory tools, then the global index and, when the
// chat has a project, the project index. A scope with no notes shows
// "(empty)" so the model knows it can start it.
func (s *Store) Block(projectPath string) string {
	var b strings.Builder
	b.WriteString("<memory>\n")
	b.WriteString("Long-term notes kept between chats. Read one with memory_read, search with memory_search, list with memory_list, add or update with memory_write, remove with memory_delete. Store only what code and AGENTS.md cannot tell: user preferences, corrections, project decisions and gotchas. Never store secrets. One fact per file; update instead of duplicating. Use project scope by default; global scope is for facts that apply to every project.\n")
	writeScope := func(scope Scope, dir string) {
		fmt.Fprintf(&b, "<%s path=\"%s\">\n", scope, dir)
		idx, err := s.Index(scope, projectPath)
		switch {
		case err != nil || idx.Total == 0:
			b.WriteString("(empty)\n")
		default:
			for _, line := range idx.Lines {
				b.WriteString(line + "\n")
			}
			if idx.Shown < idx.Total {
				fmt.Fprintf(&b, "showing %d of %d entries; use memory_search to find the rest\n", idx.Shown, idx.Total)
			}
		}
		fmt.Fprintf(&b, "</%s>\n", scope)
	}
	writeScope(Global, s.GlobalDir())
	if strings.TrimSpace(projectPath) != "" {
		writeScope(Project, s.ProjectDir(projectPath))
	}
	b.WriteString("</memory>")
	return b.String()
}

// Counts is how many notes each scope holds, for /memory and /doctor.
func (s *Store) Counts(projectPath string) (global, project int) {
	if g, err := s.List(Global, ""); err == nil {
		global = len(g)
	}
	if strings.TrimSpace(projectPath) != "" {
		if p, err := s.List(Project, projectPath); err == nil {
			project = len(p)
		}
	}
	return global, project
}
