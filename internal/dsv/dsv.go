// Package dsv reads and writes local CSV/TSV tables and edits their model.
// It is pure stdlib data logic: callers handle files, timers and UI.
package dsv

import (
	"bytes"
	"encoding/csv"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"unicode/utf8"
)

const (
	// MaxBytes and MaxRows bound a single table opened in memory.
	MaxBytes = 2 << 20
	MaxRows  = 20000
)

var ErrTooLarge = errors.New("table exceeds the 2 MiB or 20,000 row limit")

// Row is one data row with a stable identity across view sorting and edits.
type Row struct {
	ID    uint64
	Cells []string
}

// Document is an in-memory CSV/TSV table. Header always has at least one
// column and every row is padded to len(Header).
type Document struct {
	Delimiter byte
	Header    []string
	Rows      []Row
	HasBOM    bool
	Newline   string
	noFinalNL bool

	nextID uint64
}

// IsTableFile reports whether a file name has a table extension.
func IsTableFile(name string) bool {
	ext := strings.ToLower(filepath.Ext(name))
	return ext == ".csv" || ext == ".tsv"
}

// Parse decodes UTF-8 CSV/TSV bytes. ext selects the delimiter hint (".tsv"
// forces tab); CSV sniffs the first record among comma, tab and semicolon.
func Parse(data []byte, ext string) (*Document, error) {
	if len(data) > MaxBytes {
		return nil, ErrTooLarge
	}
	doc := &Document{Delimiter: ',', Newline: "\n"}
	if bytes.HasPrefix(data, []byte{0xEF, 0xBB, 0xBF}) {
		doc.HasBOM = true
		data = data[3:]
	}
	if bytes.IndexByte(data, 0) >= 0 || !utf8.Valid(data) {
		return nil, errors.New("not a UTF-8 text file (it may be GBK or binary)")
	}
	doc.Newline = sniffNewline(data)
	doc.noFinalNL = !bytes.HasSuffix(data, []byte("\n"))
	if strings.EqualFold(ext, ".tsv") {
		doc.Delimiter = '\t'
	} else {
		doc.Delimiter = sniffDelimiter(data)
	}
	if len(bytes.TrimSpace(data)) == 0 {
		doc.Header = []string{"A"}
		doc.nextID = 1
		return doc, nil
	}
	r := csv.NewReader(bytes.NewReader(data))
	r.Comma = rune(doc.Delimiter)
	r.FieldsPerRecord = -1
	records, err := r.ReadAll()
	if err != nil {
		return nil, fmt.Errorf("CSV parse: %w", err)
	}
	if len(records) == 0 {
		doc.Header = []string{"A"}
		doc.nextID = 1
		return doc, nil
	}
	cols := len(records[0])
	for _, rec := range records[1:] {
		if len(rec) > cols {
			cols = len(rec)
		}
	}
	if cols == 0 {
		cols = 1
	}
	doc.Header = padHeader(records[0], cols)
	doc.Rows = make([]Row, 0, len(records)-1)
	for i, rec := range records[1:] {
		doc.Rows = append(doc.Rows, Row{ID: uint64(i + 1), Cells: padRow(rec, cols)})
	}
	if len(doc.Rows) > MaxRows {
		return nil, ErrTooLarge
	}
	doc.nextID = uint64(len(doc.Rows) + 1)
	return doc, nil
}

func padHeader(rec []string, cols int) []string {
	out := padRow(rec, cols)
	for i := len(rec); i < cols; i++ {
		out[i] = ColLabel(i)
	}
	return out
}

func padRow(rec []string, cols int) []string {
	out := make([]string, cols)
	copy(out, rec)
	return out
}

// sniffNewline finds the first line ending outside quotes.
func sniffNewline(data []byte) string {
	inQuote := false
	for i := 0; i < len(data); i++ {
		switch data[i] {
		case '"':
			if inQuote && i+1 < len(data) && data[i+1] == '"' {
				i++
			} else {
				inQuote = !inQuote
			}
		case '\r':
			if !inQuote && i+1 < len(data) && data[i+1] == '\n' {
				return "\r\n"
			}
		case '\n':
			if !inQuote {
				return "\n"
			}
		}
	}
	return "\n"
}

func sniffDelimiter(data []byte) byte {
	line := data
	inQuote := false
	for i := 0; i < len(data); i++ {
		c := data[i]
		if c == '"' {
			if inQuote && i+1 < len(data) && data[i+1] == '"' {
				i++
				continue
			}
			inQuote = !inQuote
		}
		if !inQuote && (c == '\n' || c == '\r') {
			line = data[:i]
			break
		}
	}
	counts := map[byte]int{',': 0, '\t': 0, ';': 0}
	inQuote = false
	for i := 0; i < len(line); i++ {
		c := line[i]
		if c == '"' {
			if inQuote && i+1 < len(line) && line[i+1] == '"' {
				i++
				continue
			}
			inQuote = !inQuote
			continue
		}
		if !inQuote {
			if _, ok := counts[c]; ok {
				counts[c]++
			}
		}
	}
	best := byte(',')
	bestN := -1
	for _, cand := range []byte{',', '\t', ';'} {
		if counts[cand] > bestN {
			best, bestN = cand, counts[cand]
		}
	}
	return best
}

// ColLabel names a spreadsheet column index (0 -> A, 25 -> Z, 26 -> AA).
func ColLabel(index int) string {
	if index < 0 {
		return "A"
	}
	var buf [8]byte
	n := len(buf)
	index++
	for index > 0 {
		index--
		n--
		buf[n] = byte('A' + index%26)
		index /= 26
	}
	return string(buf[n:])
}

// Format serializes the table keeping delimiter, BOM and newline style.
func Format(doc *Document) []byte {
	var buf bytes.Buffer
	if doc.HasBOM {
		buf.Write([]byte{0xEF, 0xBB, 0xBF})
	}
	w := csv.NewWriter(&buf)
	if doc.Delimiter == '\t' || doc.Delimiter == ';' || doc.Delimiter == ',' {
		w.Comma = rune(doc.Delimiter)
	}
	w.UseCRLF = doc.Newline == "\r\n"
	_ = w.Write(padRow(doc.Header, max(1, len(doc.Header))))
	for _, row := range doc.Rows {
		_ = w.Write(padRow(row.Cells, max(1, len(doc.Header))))
	}
	w.Flush()
	out := buf.Bytes()
	if doc.noFinalNL && len(out) > 0 && out[len(out)-1] == '\n' {
		out = out[:len(out)-1]
		if len(out) > 0 && out[len(out)-1] == '\r' {
			out = out[:len(out)-1]
		}
	}
	return out
}

// RowIndex returns the underlying row index for a stable row ID, or -1.
func (d *Document) RowIndex(id uint64) int {
	for i := range d.Rows {
		if d.Rows[i].ID == id {
			return i
		}
	}
	return -1
}

// Clone returns a deep copy preserving row identities and nextID.
func (d *Document) Clone() *Document {
	c := *d
	c.Header = append([]string(nil), d.Header...)
	c.Rows = make([]Row, len(d.Rows))
	for i, r := range d.Rows {
		c.Rows[i] = Row{ID: r.ID, Cells: append([]string(nil), r.Cells...)}
	}
	return &c
}

// NextID advances and returns a fresh row ID.
func (d *Document) NextID() uint64 {
	if d.nextID == 0 {
		d.nextID = 1
		for _, r := range d.Rows {
			if r.ID >= d.nextID {
				d.nextID = r.ID + 1
			}
		}
	}
	id := d.nextID
	d.nextID++
	return id
}
