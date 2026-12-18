package prompt

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"unicode/utf8"

	"yy/internal/sandbox"
)

// maxImportDepth is how many @path hops an instruction file may follow:
// AGENTS.md can import a file, which can import another, up to four hops
// deep. Deeper references stay as plain text.
const maxImportDepth = 4

// maxImportBytes skips imports larger than this before reading them; the
// rune budget (DefaultMaxChars) still bounds what is actually injected.
const maxImportBytes = 512 * 1024

// importer expands @path references in instruction files. It shares one
// rune budget across the file and everything it imports, and remembers
// every file it has imported so a reference loop ends and a file is never
// injected twice.
type importer struct {
	seen map[string]bool
	left int
}

// expandImports replaces @path references in text (the content of the
// instruction file at path) with the referenced files' contents, wrapped in
// <import path="..."> blocks. A line that is only @path is replaced by the
// block; an inline mention keeps its line and the block follows it.
// References inside fenced or inline code stay as written, and so do
// references to missing files, folders, binary or oversized files, files the
// sandbox floor refuses to read (private keys, credential folders, yy's own
// data folder) and files already imported or currently being imported.
// At most max runes (file plus imports) are produced.
func expandImports(text, path string, max int) string {
	left := max - utf8.RuneCountInString(text)
	if left <= 0 {
		return text
	}
	im := &importer{seen: map[string]bool{pathKey(path): true}, left: left}
	return im.expand(text, path, 0)
}

func (im *importer) expand(text, file string, depth int) string {
	dir := filepath.Dir(file)
	lines := strings.Split(text, "\n")
	out := make([]string, 0, len(lines))
	fence := byte(0)
	for _, line := range lines {
		trim := strings.TrimSpace(line)
		if fence != 0 {
			out = append(out, line)
			if fenceClose(trim, fence) {
				fence = 0
			}
			continue
		}
		if f := fenceOpen(trim); f != 0 {
			fence = f
			out = append(out, line)
			continue
		}
		if depth >= maxImportDepth || im.left <= 0 {
			out = append(out, line)
			continue
		}
		refs := importRefs(line)
		if len(refs) == 0 {
			out = append(out, line)
			continue
		}
		only := len(refs) == 1 && trim == "@"+refs[0]
		if !only {
			out = append(out, line)
		}
		replaced := false
		for _, ref := range refs {
			block, ok := im.load(ref, dir, depth)
			if !ok {
				continue
			}
			out = append(out, block)
			if only {
				replaced = true
				break
			}
		}
		if only && !replaced {
			out = append(out, line)
		}
	}
	return strings.Join(out, "\n")
}

// load reads one @path reference relative to dir, expands it in turn and
// returns its <import> block. It returns false when the reference is skipped.
func (im *importer) load(ref, dir string, depth int) (string, bool) {
	ref = strings.TrimSpace(ref)
	if ref == "" || strings.HasPrefix(ref, "//") {
		return "", false
	}
	p := ref
	if p == "~" || strings.HasPrefix(p, "~/") || strings.HasPrefix(p, `~\`) {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", false
		}
		p = filepath.Join(home, p[1:])
	}
	if !filepath.IsAbs(p) {
		p = filepath.Join(dir, p)
	}
	abs, err := filepath.Abs(p)
	if err != nil {
		return "", false
	}
	abs = filepath.Clean(abs)
	key := pathKey(abs)
	if im.seen[key] {
		return "", false
	}
	info, err := os.Stat(abs)
	if err != nil || info.IsDir() || info.Size() > maxImportBytes {
		return "", false
	}
	if sandbox.FloorReadDenied(abs) {
		return "", false
	}
	data, err := os.ReadFile(abs)
	if err != nil || isBinary(data) {
		return "", false
	}
	body := strings.TrimSpace(string(data))
	if body == "" {
		return "", false
	}
	header := `<import path="` + abs + `">`
	footer := `</import>`
	overhead := utf8.RuneCountInString(header) + utf8.RuneCountInString(footer) + 2
	if im.left <= overhead+16 {
		return "", false
	}
	im.seen[key] = true
	im.left -= overhead
	if depth+1 < maxImportDepth {
		body = im.expand(body, abs, depth+1)
	}
	body = strings.TrimSpace(body)
	if body == "" {
		return "", false
	}
	if n := utf8.RuneCountInString(body); n > im.left {
		marker := fmt.Sprintf("\n…[truncated; full file: %s]", abs)
		keep := im.left - utf8.RuneCountInString(marker)
		if keep < 0 {
			keep = 0
		}
		body = truncateRunes(body, keep) + marker
		im.left = 0
	} else {
		im.left -= n
	}
	return header + "\n" + body + "\n" + footer, true
}

// importRefs lists the @path references on one line. A reference starts at
// an @ at the start of the line or after whitespace, and runs to the next
// whitespace or closing punctuation; trailing sentence punctuation is not
// part of the path. Mentions inside inline `code` are ignored.
func importRefs(line string) []string {
	var refs []string
	inCode := false
	for i := 0; i < len(line); i++ {
		c := line[i]
		if c == '`' {
			inCode = !inCode
			continue
		}
		if inCode || c != '@' || (i > 0 && !isSpaceByte(line[i-1])) {
			continue
		}
		j := i + 1
		for j < len(line) && !isSpaceByte(line[j]) && !strings.ContainsRune(")]}>\"',;", rune(line[j])) {
			j++
		}
		raw := strings.TrimRight(line[i+1:j], ".,;:!?")
		if raw != "" {
			refs = append(refs, raw)
		}
	}
	return refs
}

func isSpaceByte(c byte) bool {
	return c == ' ' || c == '\t' || c == '\r'
}

// fenceOpen reports the fence byte when a trimmed line opens a fenced code
// block (three or more backticks or tildes).
func fenceOpen(trim string) byte {
	for _, f := range []byte{'`', '~'} {
		if len(trim) >= 3 && trim[0] == f && trim[1] == f && trim[2] == f {
			return f
		}
	}
	return 0
}

// fenceClose reports whether a trimmed line closes the fence opened with f:
// the same fence byte repeated and nothing else.
func fenceClose(trim string, f byte) bool {
	if len(trim) < 3 || trim[0] != f {
		return false
	}
	for i := 0; i < len(trim); i++ {
		if trim[i] != f {
			return false
		}
	}
	return true
}

// isBinary reports whether data looks like a binary file: a NUL byte in the
// first 512 bytes.
func isBinary(data []byte) bool {
	if len(data) > 512 {
		data = data[:512]
	}
	for _, b := range data {
		if b == 0 {
			return true
		}
	}
	return false
}

// pathKey is the map key used to detect loops and repeated imports; on
// Windows paths compare without case.
func pathKey(p string) string {
	p = filepath.Clean(p)
	if runtime.GOOS == "windows" {
		return strings.ToLower(p)
	}
	return p
}
