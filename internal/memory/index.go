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
	return s.indexLimited(scope, projectPath, MaxIndexBytes)
}

// indexLimited is Index with an explicit byte budget, so Block can bound the
// whole block when paths are long.
func (s *Store) indexLimited(scope Scope, projectPath string, limit int) (Index, error) {
	entries, err := s.List(scope, projectPath)
	if err != nil {
		return Index{}, err
	}
	idx := Index{Total: len(entries)}
	if limit <= 0 {
		return idx, nil
	}
	for _, e := range entries {
		line := indexLine(e)
		// Leave room for a final "showing N of M" line.
		if idx.Shown > 0 && usedBytes(idx.Lines)+len(line)+1+120 > limit {
			break
		}
		if idx.Shown == 0 && len(line) > limit {
			line = line[:limit]
		}
		idx.Lines = append(idx.Lines, line)
		idx.Shown++
	}
	return idx, nil
}

// indexLine is one note's line in the index and in the <memory> block:
// "- [type] name — description (updated date)", capped at 240 characters.
func indexLine(e Entry) string {
	line := fmt.Sprintf("- [%s] %s — %s (updated %s)", e.Type, e.Name, e.Description, e.Updated)
	if len(line) > 240 {
		line = string([]rune(line)[:239]) + "…"
	}
	return line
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
// "(empty)" so the model knows it can start it. The whole block never
// exceeds MaxBlockBytes. Every note is listed: Block is the ungated form,
// for a chat with no message to match against.
func (s *Store) Block(projectPath string) string {
	return s.BlockFor(projectPath, "")
}

// BlockFor is Block with the zero-injection gate: the block lists only the
// notes that match query, the message the chat starts with. A scope with no
// matching note says so instead of listing its whole index. A blank query
// turns the gate off and lists every note, as Block does.
func (s *Store) BlockFor(projectPath, query string) string {
	terms := gateTerms(query)
	if block := s.blockWith(projectPath, terms, MaxIndexBytes, MaxIndexBytes); len(block) <= MaxBlockBytes {
		return block
	}
	// Long folder paths or a huge intro ate the slack: split the remaining
	// room between the two scope indexes instead of growing past the cap.
	half := (MaxBlockBytes - 2<<10) / 2
	if half < 0 {
		half = 0
	}
	return s.blockWith(projectPath, terms, half, half)
}

// blockWith builds the <memory> block with explicit per-scope index budgets;
// nil terms lists every note, non-nil terms apply the zero-injection gate.
func (s *Store) blockWith(projectPath string, terms []string, globalLimit, projectLimit int) string {
	var b strings.Builder
	b.WriteString("<memory>\n")
	b.WriteString("Long-term notes kept between chats. Read one with memory_read, search with memory_search, list with memory_list, add or update with memory_write, remove with memory_delete. Store only what code and AGENTS.md cannot tell: user preferences, corrections, project decisions and gotchas. Never store secrets. One fact per file; update instead of duplicating. Use project scope by default; global scope is for facts that apply to every project. When a task changes files or takes several tool calls, write one short work-log entry with worklog_write (task, result, decisions, dead ends, environment, open, cost); search past entries with worklog_search before starting similar work. Skip both for plain questions.\n")
	writeScope := func(scope Scope, dir string, limit int) {
		fmt.Fprintf(&b, "<%s path=\"%s\">\n", scope, dir)
		idx, err := s.indexFor(scope, projectPath, limit, terms)
		switch {
		case err != nil || idx.Total == 0:
			if terms == nil {
				b.WriteString("(empty)\n")
			} else {
				b.WriteString("(no notes matched this message; use memory_search or memory_list to look)\n")
			}
		case idx.Shown == 0:
			b.WriteString("(no matching note fit the index budget; use memory_search to look)\n")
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
	writeScope(Global, s.GlobalDir(), globalLimit)
	if strings.TrimSpace(projectPath) != "" {
		writeScope(Project, s.ProjectDir(projectPath), projectLimit)
	}
	b.WriteString("</memory>")
	return b.String()
}

// InjectedNames returns the note names the <memory> block lists for a
// project: the global index lines then the project's, under the same budget
// Block uses. The metrics count how many of these a chat actually opened.
func (s *Store) InjectedNames(projectPath string) []string {
	return s.InjectedNamesFor(projectPath, "")
}

// InjectedNamesFor is InjectedNames for a gated block: only the notes that
// match query, as BlockFor lists them.
func (s *Store) InjectedNamesFor(projectPath, query string) []string {
	terms := gateTerms(query)
	limit := MaxIndexBytes
	if len(s.blockWith(projectPath, terms, limit, limit)) > MaxBlockBytes {
		limit = (MaxBlockBytes - 2<<10) / 2
		if limit < 0 {
			limit = 0
		}
	}
	var names []string
	collect := func(scope Scope, project string) {
		idx, err := s.indexFor(scope, project, limit, terms)
		if err != nil {
			return
		}
		for _, line := range idx.Lines {
			if n := indexLineName(line); n != "" {
				names = append(names, n)
			}
		}
	}
	collect(Global, "")
	if strings.TrimSpace(projectPath) != "" {
		collect(Project, projectPath)
	}
	return names
}

// indexLineName reads the note name out of one index line,
// "- [type] name — description (updated date)".
func indexLineName(line string) string {
	rest, ok := strings.CutPrefix(line, "- [")
	if !ok {
		return ""
	}
	i := strings.Index(rest, "] ")
	if i < 0 {
		return ""
	}
	rest = rest[i+2:]
	if j := strings.Index(rest, " — "); j >= 0 {
		rest = rest[:j]
	}
	return strings.TrimSpace(rest)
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
