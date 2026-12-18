// The task work log: one six-field entry per finished task, appended to a
// daily file under the memory root (worklog/YYYY-MM-DD.md). It is the "fast
// loop" of the discipline design: the result, the decisions, the dead ends
// (the most valuable line), the environment facts, what is still open and
// what it cost. Entries are never injected into every turn; the model
// searches them when starting similar work, so they cost nothing until hit.
//
// Daily files older than WorklogKeepDays are folded into a monthly summary
// that keeps only the headings, decisions and dead ends, so the log does not
// rot into a pile of raw transcripts.
package memory

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

const (
	// WorklogEntryBytes is the most one entry may take, heading and fields
	// included: a task summary is six short lines, not a transcript.
	WorklogEntryBytes = 1024
	// WorklogDayEntries caps how many entries one day's file holds.
	WorklogDayEntries = 50
	// WorklogKeepDays is how many days of raw daily files are kept before
	// they are folded into a monthly summary.
	WorklogKeepDays  = 30
	worklogFolder    = "worklog"
	worklogDayLayout = "2006-01-02"
)

// WorklogEntry is one task's closing note: the six fields the work log keeps
// so the next task starts from what was learned instead of from scratch.
type WorklogEntry struct {
	Task        string `json:"task"`
	Result      string `json:"result"`
	Decisions   string `json:"decisions,omitempty"`
	DeadEnds    string `json:"dead_ends,omitempty"`
	Environment string `json:"environment,omitempty"`
	Open        string `json:"open,omitempty"`
	Cost        string `json:"cost,omitempty"`
}

// WorklogHit is one matching line of a work log.
type WorklogHit struct {
	Day  string `json:"day"`
	Line string `json:"line"`
}

// WorklogDir is where the daily work-log files live.
func (s *Store) WorklogDir() string { return filepath.Join(s.Root, worklogFolder) }

// worklogField folds a field onto one line: newlines become spaces and runs
// of whitespace collapse, so one field is one readable line.
func worklogField(v string) string {
	return strings.Join(strings.Fields(v), " ")
}

// renderWorklogEntry writes one entry: a heading with the date, time and
// task, then the six fields that are not empty.
func renderWorklogEntry(now time.Time, e WorklogEntry) string {
	var b strings.Builder
	fmt.Fprintf(&b, "## %s %s\n", now.Format("2006-01-02 15:04"), e.Task)
	for _, f := range []struct{ label, value string }{
		{"result", e.Result},
		{"decisions", e.Decisions},
		{"dead ends", e.DeadEnds},
		{"environment", e.Environment},
		{"open", e.Open},
		{"cost", e.Cost},
	} {
		if f.value != "" {
			fmt.Fprintf(&b, "- %s: %s\n", f.label, f.value)
		}
	}
	return b.String()
}

// AppendWorklog adds one task entry to the day's file. A task and a result
// are required; an entry over WorklogEntryBytes is refused instead of
// silently cut, and a day past WorklogDayEntries is refused too. Old days
// are compacted as a side effect, so the log keeps itself bounded.
func (s *Store) AppendWorklog(now time.Time, e WorklogEntry) (WorklogEntry, error) {
	e.Task = worklogField(e.Task)
	e.Result = worklogField(e.Result)
	e.Decisions = worklogField(e.Decisions)
	e.DeadEnds = worklogField(e.DeadEnds)
	e.Environment = worklogField(e.Environment)
	e.Open = worklogField(e.Open)
	e.Cost = worklogField(e.Cost)
	if e.Task == "" {
		return WorklogEntry{}, errors.New("worklog needs a task: a short title of what was done")
	}
	if e.Result == "" {
		return WorklogEntry{}, errors.New("worklog needs a result: what came out of the task")
	}
	if now.IsZero() {
		now = time.Now()
	}
	now = now.Local()
	rendered := renderWorklogEntry(now, e)
	if len(rendered) > WorklogEntryBytes {
		return WorklogEntry{}, fmt.Errorf("the work-log entry would be %d bytes, over the %d-byte limit; keep it to six short lines and put long output in a file", len(rendered), WorklogEntryBytes)
	}
	dir := s.WorklogDir()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return WorklogEntry{}, err
	}
	path := filepath.Join(dir, now.Format(worklogDayLayout)+".md")
	if data, err := os.ReadFile(path); err == nil {
		n := strings.Count(string(data), "\n## ")
		if strings.HasPrefix(string(data), "## ") {
			n++
		}
		if n >= WorklogDayEntries {
			return WorklogEntry{}, fmt.Errorf("today's work log already has %d entries (limit %d); compact it or write fewer entries", n, WorklogDayEntries)
		}
	}
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return WorklogEntry{}, err
	}
	if _, err := f.WriteString(rendered); err != nil {
		f.Close()
		return WorklogEntry{}, err
	}
	if err := f.Close(); err != nil {
		return WorklogEntry{}, err
	}
	_, _ = s.CompactWorklog(now)
	return e, nil
}

// worklogDays returns the daily file dates (YYYY-MM-DD), oldest first.
func (s *Store) worklogDays() ([]string, error) {
	des, err := os.ReadDir(s.WorklogDir())
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	var days []string
	for _, de := range des {
		name := de.Name()
		if de.IsDir() || !strings.HasSuffix(name, ".md") {
			continue
		}
		day := strings.TrimSuffix(name, ".md")
		if _, err := time.Parse(worklogDayLayout, day); err != nil {
			continue
		}
		days = append(days, day)
	}
	sort.Strings(days)
	return days, nil
}

// WorklogDays lists the days that have a work-log file, newest first.
func (s *Store) WorklogDays() ([]string, error) {
	days, err := s.worklogDays()
	if err != nil {
		return nil, err
	}
	for i, j := 0, len(days)-1; i < j; i, j = i+1, j-1 {
		days[i], days[j] = days[j], days[i]
	}
	return days, nil
}

// ReadWorklog returns the raw text of one day's file.
func (s *Store) ReadWorklog(day string) (string, error) {
	if _, err := time.Parse(worklogDayLayout, day); err != nil {
		return "", fmt.Errorf("invalid work-log day %q: use YYYY-MM-DD", day)
	}
	data, err := os.ReadFile(filepath.Join(s.WorklogDir(), day+".md"))
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return "", fmt.Errorf("no work log for %s", day)
		}
		return "", err
	}
	return string(data), nil
}

// SearchWorklog finds lines of the work log that contain query (ignoring
// case), newest day first, up to limit hits (default 5). Each hit is one
// shortened line, so the model can then read the day it came from.
func (s *Store) SearchWorklog(query string, limit int) ([]WorklogHit, error) {
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		return nil, nil
	}
	if limit <= 0 {
		limit = 5
	}
	days, err := s.WorklogDays()
	if err != nil {
		return nil, err
	}
	var hits []WorklogHit
	for _, day := range days {
		data, err := os.ReadFile(filepath.Join(s.WorklogDir(), day+".md"))
		if err != nil {
			continue
		}
		for _, line := range strings.Split(string(data), "\n") {
			if !strings.Contains(strings.ToLower(line), q) {
				continue
			}
			line = strings.TrimSpace(line)
			if r := []rune(line); len(r) > 200 {
				line = string(r[:199]) + "…"
			}
			hits = append(hits, WorklogHit{Day: day, Line: line})
			if len(hits) >= limit {
				return hits, nil
			}
		}
	}
	return hits, nil
}

// worklogSection is one entry parsed back out of a daily file.
type worklogSection struct {
	Heading string
	Lines   []string
}

// parseWorklog splits a daily file into entries at each "## " heading.
func parseWorklog(content string) []worklogSection {
	var out []worklogSection
	for _, line := range strings.Split(strings.ReplaceAll(content, "\r\n", "\n"), "\n") {
		if strings.HasPrefix(line, "## ") {
			out = append(out, worklogSection{Heading: strings.TrimSpace(line)})
			continue
		}
		if len(out) == 0 {
			continue
		}
		if strings.TrimSpace(line) != "" {
			out[len(out)-1].Lines = append(out[len(out)-1].Lines, strings.TrimSpace(line))
		}
	}
	return out
}

// CompactWorklog folds daily files older than WorklogKeepDays into monthly
// summaries under worklog/YYYY-MM.md, keeping each entry's heading and its
// decisions and dead ends, then removes the old daily files. It returns how
// many days were folded.
func (s *Store) CompactWorklog(now time.Time) (int, error) {
	if now.IsZero() {
		now = time.Now()
	}
	cutoff := now.Local().AddDate(0, 0, -WorklogKeepDays).Format(worklogDayLayout)
	days, err := s.worklogDays()
	if err != nil {
		return 0, err
	}
	folded := 0
	for _, day := range days {
		if day >= cutoff {
			continue
		}
		path := filepath.Join(s.WorklogDir(), day+".md")
		data, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		var b strings.Builder
		fmt.Fprintf(&b, "## %s\n", day)
		for _, sec := range parseWorklog(string(data)) {
			b.WriteString(sec.Heading + "\n")
			for _, line := range sec.Lines {
				lower := strings.ToLower(line)
				if strings.HasPrefix(lower, "- decisions:") || strings.HasPrefix(lower, "- dead ends:") {
					b.WriteString(line + "\n")
				}
			}
		}
		monthPath := filepath.Join(s.WorklogDir(), day[:7]+".md")
		f, err := os.OpenFile(monthPath, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
		if err != nil {
			return folded, err
		}
		if _, err := f.WriteString(b.String()); err != nil {
			f.Close()
			return folded, err
		}
		if err := f.Close(); err != nil {
			return folded, err
		}
		if err := os.Remove(path); err != nil {
			return folded, err
		}
		folded++
	}
	return folded, nil
}

// WorklogCounts reports how many daily files and how many bytes the work log
// holds, for /memory and the settings page.
func (s *Store) WorklogCounts() (days, bytes int) {
	list, _ := s.worklogDays()
	days = len(list)
	des, err := os.ReadDir(s.WorklogDir())
	if err != nil {
		return days, 0
	}
	for _, de := range des {
		if de.IsDir() || !strings.HasSuffix(de.Name(), ".md") {
			continue
		}
		if info, err := de.Info(); err == nil {
			bytes += int(info.Size())
		}
	}
	return days, bytes
}
