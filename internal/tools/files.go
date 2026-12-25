// The file tools: read_file, write_file and edit_file. The rules that decide
// whether a call may run at all live in package approval and package policy;
// this file does the work: path checks, encoding, exact replacement and the
// backup that makes a change undoable.
package tools

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"unicode/utf8"

	"golang.org/x/text/encoding/simplifiedchinese"

	"yy/internal/sandbox"
)

const (
	// MaxEditBytes is the largest file edit_file will touch: point edits on
	// anything bigger belong in a script.
	MaxEditBytes = 8 * 1024 * 1024
	// ReadLimitRunes is how much read_file shows at once.
	ReadLimitRunes = 8000
)

// textExtensions are the file types read_file accepts; a file without an
// extension is treated as text too, for Makefile, LICENSE and the like.
var textExtensions = map[string]bool{
	".txt": true, ".md": true, ".markdown": true, ".rst": true,
	".json": true, ".jsonl": true, ".yaml": true, ".yml": true, ".toml": true,
	".ini": true, ".cfg": true, ".conf": true, ".env": true,
	".csv": true, ".tsv": true, ".log": true,
	".xml": true, ".html": true, ".htm": true, ".css": true, ".scss": true,
	".js": true, ".mjs": true, ".cjs": true, ".jsx": true, ".ts": true, ".tsx": true,
	".vue": true, ".svelte": true,
	".py": true, ".rb": true, ".go": true, ".rs": true, ".java": true, ".kt": true,
	".cs": true, ".c": true, ".h": true, ".cpp": true, ".hpp": true,
	".sh": true, ".bash": true, ".zsh": true, ".ps1": true, ".psm1": true, ".bat": true, ".cmd": true,
	".sql": true, ".graphql": true, ".proto": true, ".gradle": true, ".mod": true, ".sum": true,
	".dockerfile": true, ".gitignore": true, ".gitattributes": true, ".editorconfig": true,
}

// Workspace is the folder a chat works in, with the sandbox and the history
// its file tools use.
type Workspace struct {
	// Root is the workspace folder; relative paths resolve under it.
	Root string
	// Sandbox is the write sandbox mode, linked to the approval mode.
	Sandbox sandbox.Mode
	// History keeps a copy of a file before a tool overwrites it; nil skips it.
	History *History
	// Session and Turn tag the copies with the chat and turn that made the
	// change, so /undo can restore one turn's files.
	Session string
	Turn    int
	// Unavailable is set when the workspace folder could not be resolved (the
	// default workspace could not be created): every file and shell call then
	// fails with this error instead of falling back to another folder.
	Unavailable error
	// Reads is the chat's set of files it has read (or written) in this
	// session; when set, Write refuses to overwrite an existing file that is
	// not in it (ErrUnreadOverwrite). nil disables the check.
	Reads *ReadSet
	// ExplicitOverwrite is set when the person explicitly approved this exact
	// call in the approval dialog: the overwrite then goes ahead even when
	// the chat has not read the file.
	ExplicitOverwrite bool
}

// ErrUnreadOverwrite is returned by Write when the target file already exists
// and this chat has not read it: the model should read it first and write
// again, or the person should explicitly confirm this overwrite in the
// approval dialog.
var ErrUnreadOverwrite = errors.New("file exists but was not read in this session; call read_file on it first, then write again (an overwrite the person explicitly confirms in the approval dialog is allowed)")

// Err returns the reason the workspace cannot be used, or nil.
func (w Workspace) Err() error { return w.Unavailable }

func (w Workspace) guard() sandbox.Guard {
	return sandbox.Guard{Mode: w.Sandbox, Root: w.Root}
}

// Read returns a text file the way the model sees it: LF line endings, no
// BOM, capped at ReadLimitRunes, or the last tail lines.
func (w Workspace) Read(path string, offset, tail int) (string, error) {
	if w.Unavailable != nil {
		return "", w.Unavailable
	}
	abs, err := w.guard().CheckRead(path)
	if err != nil {
		return "", fmt.Errorf("read refused: %w", err)
	}
	if !isTextFile(abs) {
		ext := strings.ToLower(filepath.Ext(abs))
		return "", fmt.Errorf("read_file only reads text files; %q is not a text type", ext)
	}
	info, err := os.Stat(abs)
	if errors.Is(err, fs.ErrNotExist) {
		return "", fmt.Errorf("file not found: %s. Check the name and folder first", path)
	}
	if err != nil {
		return "", fmt.Errorf("could not open %s: %v", path, err)
	}
	if info.IsDir() {
		return "", fmt.Errorf("%s is a folder, not a file", path)
	}
	if info.Size() > MaxEditBytes {
		return "", fmt.Errorf("the file is too large (%d KB > %d KB); read part of it with bash (head, tail, grep)",
			info.Size()/1024, MaxEditBytes/1024)
	}
	data, err := os.ReadFile(abs)
	if err != nil {
		return "", fmt.Errorf("could not read %s: %v", path, err)
	}
	text, _, err := decodeText(data)
	if err != nil {
		return "", fmt.Errorf("could not decode %s: %v", path, err)
	}
	text = normalizeText(text)
	name := filepath.Base(abs)
	if tail > 0 {
		return readTail(name, text, tail), nil
	}
	return readFrom(name, text, offset)
}

func readTail(name, text string, tail int) string {
	lines := strings.Split(text, "\n")
	end := len(lines)
	for end > 0 && strings.TrimSpace(lines[end-1]) == "" {
		end--
	}
	from := end - tail
	if from < 0 {
		from = 0
	}
	slice := strings.Join(lines[from:end], "\n")
	clipped := false
	if r := []rune(slice); len(r) > ReadLimitRunes {
		slice = string(r[len(r)-ReadLimitRunes:])
		clipped = true
	}
	head := fmt.Sprintf("[%s] (last %d of %d lines):", name, end-from, end)
	if clipped {
		return head + "\n…(too long; the newest part is kept)\n" + slice
	}
	return head + "\n" + slice
}

func readFrom(name, text string, offset int) (string, error) {
	runes := []rune(text)
	if offset < 0 {
		offset = 0
	}
	if offset > 0 && offset >= len(runes) {
		return "", fmt.Errorf("offset=%d is past the end of the file (%d characters); nothing left to read", offset, len(runes))
	}
	rest := runes[offset:]
	truncated := len(rest) > ReadLimitRunes
	if truncated {
		rest = rest[:ReadLimitRunes]
	}
	head := fmt.Sprintf("[%s] (%d characters):", name, len(runes))
	if offset > 0 {
		head = fmt.Sprintf("[%s] (from character %d of %d):", name, offset, len(runes))
	}
	out := head + "\n" + string(rest)
	if truncated {
		out += fmt.Sprintf("\n\n…(partial: %d of %d characters shown; call read_file with offset=%d to continue)",
			len(rest), len(runes), offset+len(rest))
	}
	return out, nil
}

// MarkRead records that this chat read path, so write_file may overwrite it.
// It does nothing when the workspace keeps no read set.
func (w Workspace) MarkRead(path string) {
	if w.Reads == nil {
		return
	}
	abs, err := w.guard().Resolve(path)
	if err != nil {
		return
	}
	w.Reads.Add(abs)
}

// Write writes content to a file in the workspace, creating its folders and
// keeping the old content in the history first. An existing file the chat
// has not read is refused with ErrUnreadOverwrite unless the person
// explicitly approved this overwrite in the approval dialog.
func (w Workspace) Write(path, content string) (string, error) {
	if w.Unavailable != nil {
		return "", w.Unavailable
	}
	abs, err := w.guard().CheckWrite(path)
	if err != nil {
		return "", fmt.Errorf("write refused: %w", err)
	}
	if w.Reads != nil && !w.ExplicitOverwrite && !w.Reads.Has(abs) {
		if info, serr := os.Stat(abs); serr == nil && !info.IsDir() {
			return "", fmt.Errorf("%w: %s", ErrUnreadOverwrite, path)
		}
	}
	if dir := filepath.Dir(abs); dir != "" && dir != "." {
		// Check the folder before making it: a link swapped into a parent
		// path must not make MkdirAll create folders outside the boundary.
		if _, derr := w.guard().CheckWrite(dir); derr != nil {
			return "", fmt.Errorf("write refused: %w", derr)
		}
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return "", fmt.Errorf("could not create the folder %s: %v", dir, err)
		}
	}
	entry, backed := w.capture(abs, "write_file")
	f, err := w.guard().OpenWrite(abs, 0o644, true)
	if err != nil {
		return "", fmt.Errorf("could not write %s: %v", abs, err)
	}
	if err := writeAndClose(f, []byte(content)); err != nil {
		return "", fmt.Errorf("could not write %s: %v", abs, err)
	}
	note := ""
	switch {
	case backed && entry.Existed:
		note = " The previous content is kept in the file history."
	case backed:
		note = " It is a new file."
	}
	return fmt.Sprintf("Wrote %s (%d characters).%s", abs, utf8.RuneCountInString(content), note), nil
}

// Edit replaces oldText with newText in an existing file in the workspace,
// keeping the old bytes in the history first. The file's encoding, BOM and
// line-ending style are kept as they were.
func (w Workspace) Edit(path, oldText, newText string, replaceAll bool) (string, error) {
	if w.Unavailable != nil {
		return "", w.Unavailable
	}
	abs, err := w.guard().CheckWrite(path)
	if err != nil {
		return "", fmt.Errorf("edit refused: %w", err)
	}
	info, err := os.Stat(abs)
	if errors.Is(err, fs.ErrNotExist) {
		return "", fmt.Errorf("%w: %s. edit_file changes an existing file; use write_file to create one", ErrEditFileMissing, path)
	}
	if err != nil {
		return "", fmt.Errorf("could not open %s: %v", path, err)
	}
	if info.IsDir() {
		return "", fmt.Errorf("%s %w", path, ErrEditTargetFolder)
	}
	if info.Size() > MaxEditBytes {
		return "", fmt.Errorf("%w (%d KB > %d KB). edit_file does point edits; use a script or split the file",
			ErrEditTooLarge, info.Size()/1024, MaxEditBytes/1024)
	}
	perm := info.Mode().Perm() | 0o600
	f, err := w.guard().OpenWrite(abs, perm, false)
	if err != nil {
		return "", fmt.Errorf("could not open %s: %v", path, err)
	}
	data, err := io.ReadAll(f)
	if err != nil {
		_ = f.Close()
		return "", fmt.Errorf("could not read %s: %v", path, err)
	}
	text, enc, err := decodeText(data)
	if err != nil {
		_ = f.Close()
		return "", fmt.Errorf("could not decode %s as UTF-8 or GB18030: %v", path, err)
	}
	out, err := ApplyTextEdit(text, oldText, newText, replaceAll)
	if err != nil {
		_ = f.Close()
		return "", err
	}
	newline := "\n"
	if detectNewline(text) == "\r\n" {
		newline = "\r\n"
	}
	final := out.Updated
	if newline != "\n" {
		final = strings.ReplaceAll(final, "\n", newline)
	}
	encoded, err := enc.encode(final)
	if err != nil {
		_ = f.Close()
		return "", fmt.Errorf("could not encode %s: %v", path, err)
	}
	entry, backed := w.capture(abs, "edit_file")
	if err := writeAndClose(f, encoded); err != nil {
		return "", fmt.Errorf("could not write %s: %v", abs, err)
	}
	note := ""
	if backed && entry.Existed {
		note = " The previous content is kept in the file history."
	}
	return fmt.Sprintf("Edited %s: replaced %d match(es), first at line %d (%d → %d characters).%s",
		abs, out.Count, out.Line, utf8.RuneCountInString(text), utf8.RuneCountInString(final), note), nil
}

// writeAndClose truncates the open file, writes data at its start and closes
// it, so the write lands in the very file the guard checked.
func writeAndClose(f *os.File, data []byte) error {
	if err := f.Truncate(0); err != nil {
		_ = f.Close()
		return err
	}
	if _, err := f.WriteAt(data, 0); err != nil {
		_ = f.Close()
		return err
	}
	return f.Close()
}

func (w Workspace) capture(abs, note string) (Entry, bool) {
	if w.History == nil {
		return Entry{}, false
	}
	e, err := w.History.CaptureTurn(abs, w.Session, w.Turn, note)
	if err != nil {
		return Entry{}, false
	}
	return e, true
}

// EditOutcome is the result of a successful ApplyTextEdit.
type EditOutcome struct {
	Updated string
	// Count is how many matches were replaced.
	Count int
	// Line is the 1-based line of the first match in the normalized text.
	Line int
}

// ApplyTextEdit replaces oldText with newText in content. It is pure logic:
// both sides are normalized to LF first, oldText must match exactly and,
// unless replaceAll is set, only once. Multiple matches without replaceAll
// are refused with their line numbers, so a model that meant the third match
// cannot silently change the first.
func ApplyTextEdit(content, oldText, newText string, replaceAll bool) (EditOutcome, error) {
	if oldText == "" {
		return EditOutcome{}, &EditFailure{Kind: EditEmpty, Msg: "old_text is empty. Use write_file to create a file or rewrite it whole"}
	}
	body := normalizeText(content)
	find := normalizeText(oldText)
	repl := normalizeText(newText)
	if find == "" {
		return EditOutcome{}, &EditFailure{Kind: EditEmpty, Msg: "old_text is empty after normalization (control characters only?), so it cannot be located"}
	}
	if find == repl {
		return EditOutcome{}, &EditFailure{Kind: EditNoChange, Msg: "old_text and new_text are the same; there is nothing to change"}
	}
	var hits []int
	for from := 0; ; {
		i := strings.Index(body[from:], find)
		if i < 0 {
			break
		}
		hits = append(hits, from+i)
		if len(hits) > 64 {
			break
		}
		from += i + len(find)
	}
	if len(hits) == 0 {
		return EditOutcome{}, &EditFailure{Kind: EditNotFound, Msg: fmt.Sprintf("old_text was not found in the file (the file has %d characters). "+
			"Check indentation, blank lines and punctuation, or re-read the file and copy the exact text.\nfirst line of old_text: %s",
			len([]rune(body)), firstLine(find))}
	}
	if len(hits) > 1 && !replaceAll {
		lines := make([]string, 0, 5)
		for _, i := range hits {
			if len(lines) == 5 {
				break
			}
			lines = append(lines, strconv.Itoa(lineOf(body, i)))
		}
		return EditOutcome{}, &EditFailure{Kind: EditAmbiguous, Msg: fmt.Sprintf("old_text matches %d places (lines %s). Make old_text unique by including more context, "+
			"or pass replace_all=true to change every match", len(hits), strings.Join(lines, "/"))}
	}
	count := 1
	updated := ""
	if replaceAll {
		count = strings.Count(body, find)
		updated = strings.ReplaceAll(body, find, repl)
	} else {
		updated = body[:hits[0]] + repl + body[hits[0]+len(find):]
	}
	return EditOutcome{Updated: updated, Count: count, Line: lineOf(body, hits[0])}, nil
}

// lineOf is the 1-based line of a byte index in text.
func lineOf(text string, index int) int {
	line := 1
	if index > len(text) {
		index = len(text)
	}
	for i := 0; i < index; i++ {
		if text[i] == '\n' {
			line++
		}
	}
	return line
}

func firstLine(text string) string {
	if nl := strings.IndexByte(text, '\n'); nl >= 0 {
		text = text[:nl]
	}
	if r := []rune(text); len(r) > 120 {
		return string(r[:120]) + "…"
	}
	return text
}

// detectNewline reports whether text mostly uses CRLF or LF.
func detectNewline(text string) string {
	crlf, lf := 0, 0
	for i := 0; i < len(text); i++ {
		if text[i] != '\n' {
			continue
		}
		if i > 0 && text[i-1] == '\r' {
			crlf++
		} else {
			lf++
		}
	}
	if crlf > 0 && crlf >= lf {
		return "\r\n"
	}
	return "\n"
}

// normalizeText makes text comparable and printable: a BOM is dropped, and
// CRLF and lone CR become LF.
func normalizeText(s string) string {
	s = strings.TrimPrefix(s, "\ufeff")
	if !strings.ContainsRune(s, '\r') {
		return s
	}
	s = strings.ReplaceAll(s, "\r\n", "\n")
	return strings.ReplaceAll(s, "\r", "\n")
}

// textEncoding is how a file's bytes are encoded, remembered so a write puts
// the same encoding back.
type textEncoding int

const (
	encUTF8 textEncoding = iota
	encUTF8BOM
	encGB18030
)

// decodeText decodes a file's bytes: strict UTF-8 first (a BOM is stripped and
// remembered), then GB18030 for older Chinese files. Decoding as UTF-8 when
// the bytes are not UTF-8 would turn a whole Chinese file into U+FFFD, which
// is an irreversible loss.
func decodeText(data []byte) (string, textEncoding, error) {
	if len(data) >= 3 && data[0] == 0xEF && data[1] == 0xBB && data[2] == 0xBF && utf8.Valid(data[3:]) {
		return string(data[3:]), encUTF8BOM, nil
	}
	if utf8.Valid(data) {
		return string(data), encUTF8, nil
	}
	out, err := simplifiedchinese.GB18030.NewDecoder().Bytes(data)
	if err != nil {
		return "", encUTF8, fmt.Errorf("neither UTF-8 nor GB18030: %w", err)
	}
	return string(out), encGB18030, nil
}

// encode turns text back into bytes in the encoding it was read in.
func (e textEncoding) encode(s string) ([]byte, error) {
	switch e {
	case encUTF8BOM:
		return append([]byte{0xEF, 0xBB, 0xBF}, []byte(s)...), nil
	case encGB18030:
		return simplifiedchinese.GB18030.NewEncoder().Bytes([]byte(s))
	default:
		return []byte(s), nil
	}
}

// isTextFile reports whether path has a text extension (or none).
func isTextFile(path string) bool {
	ext := strings.ToLower(filepath.Ext(path))
	return ext == "" || textExtensions[ext]
}
