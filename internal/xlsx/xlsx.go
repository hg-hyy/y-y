// Package xlsx reads the cell text of .xlsx workbooks with the standard
// library alone: no styles, no formula evaluation, no merged cells. It is a
// read-only preview parser, bounded so a small file cannot make it allocate
// an enormous grid: files, zip entries, sheets, rows, columns and cells all
// have limits, and parsing stops with ErrTooLarge as soon as one is passed.
package xlsx

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"path"
	"strings"
)

// Limits of a workbook Open accepts. They are deliberately stricter than a
// spreadsheet viewer's: the whole grid of a sheet is padded dense for the
// table view, so a hostile file must not be able to ask for hundreds of
// millions of cells.
const (
	MaxBytes         = 32 << 20 // 32 MiB of file
	maxEntryBytes    = 64 << 20 // 64 MiB decompressed per zip entry
	MaxRows          = 200000
	MaxCols          = 1024
	MaxCellsPerSheet = 2000000
	MaxSheets        = 64
	MaxTotalCells    = 5000000
)

var (
	// ErrNotXLSX marks bytes that are not a readable xlsx workbook.
	ErrNotXLSX = errors.New("not an xlsx workbook")
	// ErrTooLarge marks a workbook past the preview limits.
	ErrTooLarge = errors.New("xlsx workbook exceeds the preview limits")
	errNotFound = errors.New("zip entry not found")
)

// Sheet is one worksheet: its name and its rows, each padded to the same
// number of columns, as the raw stored values (formulas show their cached
// result, dates their serial number).
type Sheet struct {
	Name string
	Rows [][]string
}

// Book is the sheets of a workbook in workbook order.
type Book struct {
	Sheets []Sheet
}

// IsSheetFile reports whether a file name is a workbook this package reads.
func IsSheetFile(name string) bool {
	return strings.EqualFold(path.Ext(name), ".xlsx")
}

// Open parses an .xlsx file held in memory.
func Open(data []byte) (*Book, error) {
	if len(data) > MaxBytes {
		return nil, fmt.Errorf("%w: the file is larger than %d MiB", ErrTooLarge, MaxBytes>>20)
	}
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrNotXLSX, err)
	}
	wb, err := entryData(zr, "xl/workbook.xml")
	if err != nil {
		if errors.Is(err, errNotFound) {
			return nil, fmt.Errorf("%w: missing xl/workbook.xml", ErrNotXLSX)
		}
		return nil, err
	}
	names, rids, err := parseWorkbook(wb)
	if err != nil {
		return nil, err
	}
	if len(names) == 0 {
		return nil, fmt.Errorf("%w: the workbook has no sheets", ErrNotXLSX)
	}
	if len(names) > MaxSheets {
		return nil, fmt.Errorf("%w: %d sheets (limit %d)", ErrTooLarge, len(names), MaxSheets)
	}
	rels := map[string]string{}
	if rd, err := entryData(zr, "xl/_rels/workbook.xml.rels"); err == nil {
		rels = parseRels(rd)
	} else if !errors.Is(err, errNotFound) {
		return nil, err
	}
	var shared []string
	if sd, err := entryData(zr, "xl/sharedStrings.xml"); err == nil {
		if shared, err = parseSharedStrings(sd); err != nil {
			return nil, err
		}
	} else if !errors.Is(err, errNotFound) {
		return nil, err
	}
	book := &Book{Sheets: make([]Sheet, 0, len(names))}
	total := 0
	for i, name := range names {
		part := sheetPart(rels[rids[i]], i)
		sd, err := entryData(zr, part)
		if err != nil {
			if errors.Is(err, errNotFound) {
				return nil, fmt.Errorf("%w: missing %s", ErrNotXLSX, part)
			}
			return nil, err
		}
		rows, err := parseSheet(sd, shared)
		if err != nil {
			return nil, err
		}
		cells := 0
		if len(rows) > 0 {
			cells = len(rows) * len(rows[0])
		}
		total += cells
		if total > MaxTotalCells {
			return nil, fmt.Errorf("%w: the workbook has more than %d cells", ErrTooLarge, MaxTotalCells)
		}
		book.Sheets = append(book.Sheets, Sheet{Name: name, Rows: rows})
	}
	return book, nil
}

// entryData reads one zip entry, refusing to decompress past the entry
// limit even when the header lies about its size.
func entryData(zr *zip.Reader, name string) ([]byte, error) {
	var f *zip.File
	for _, e := range zr.File {
		if e.Name == name {
			f = e
			break
		}
		if f == nil && strings.EqualFold(e.Name, name) {
			f = e
		}
	}
	if f == nil {
		return nil, errNotFound
	}
	if f.UncompressedSize64 > maxEntryBytes {
		return nil, fmt.Errorf("%w: %s decompresses past %d MiB", ErrTooLarge, f.Name, maxEntryBytes>>20)
	}
	rc, err := f.Open()
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrNotXLSX, err)
	}
	defer rc.Close()
	data, err := io.ReadAll(io.LimitReader(rc, maxEntryBytes+1))
	if err != nil {
		return nil, fmt.Errorf("%w: %s: %v", ErrNotXLSX, f.Name, err)
	}
	if len(data) > maxEntryBytes {
		return nil, fmt.Errorf("%w: %s decompresses past %d MiB", ErrTooLarge, f.Name, maxEntryBytes>>20)
	}
	return data, nil
}

func attr(se xml.StartElement, local string) string {
	for _, a := range se.Attr {
		if a.Name.Local == local && a.Name.Space == "" {
			return a.Value
		}
	}
	return ""
}

// parseWorkbook reads the sheet names and relationship ids of workbook.xml.
func parseWorkbook(data []byte) (names, rids []string, err error) {
	dec := xml.NewDecoder(bytes.NewReader(data))
	for {
		tok, e := dec.Token()
		if e == io.EOF {
			break
		}
		if e != nil {
			return nil, nil, fmt.Errorf("%w: xl/workbook.xml: %v", ErrNotXLSX, e)
		}
		se, ok := tok.(xml.StartElement)
		if !ok || se.Name.Local != "sheet" {
			continue
		}
		name, rid := attr(se, "name"), ""
		for _, a := range se.Attr {
			if a.Name.Local == "id" && a.Name.Space != "" {
				rid = a.Value
			}
		}
		if name == "" {
			name = fmt.Sprintf("Sheet%d", len(names)+1)
		}
		names = append(names, name)
		rids = append(rids, rid)
	}
	return names, rids, nil
}

// parseRels maps each relationship id of workbook.xml.rels to its target.
func parseRels(data []byte) map[string]string {
	out := map[string]string{}
	dec := xml.NewDecoder(bytes.NewReader(data))
	for {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		se, ok := tok.(xml.StartElement)
		if !ok || se.Name.Local != "Relationship" {
			continue
		}
		id, target := attr(se, "Id"), attr(se, "Target")
		if id != "" && target != "" {
			out[id] = target
		}
	}
	return out
}

// sheetPart turns a relationship target into the zip entry of the sheet,
// falling back to xl/worksheets/sheetN.xml when the relationship is absent.
func sheetPart(target string, idx int) string {
	target = strings.TrimSpace(strings.ReplaceAll(target, "\\", "/"))
	if target == "" {
		return fmt.Sprintf("xl/worksheets/sheet%d.xml", idx+1)
	}
	if strings.HasPrefix(target, "/") {
		return path.Clean(strings.TrimPrefix(target, "/"))
	}
	return path.Clean(path.Join("xl", target))
}

// parseSharedStrings reads the shared string table: the text of every <t>
// under a <si>, skipping phonetic runs (<rPh>).
func parseSharedStrings(data []byte) ([]string, error) {
	dec := xml.NewDecoder(bytes.NewReader(data))
	var out []string
	var cur strings.Builder
	inSI, inRPh, inT := false, 0, false
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("%w: xl/sharedStrings.xml: %v", ErrNotXLSX, err)
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "si":
				inSI = true
				cur.Reset()
			case "rPh":
				if inSI {
					inRPh++
				}
			case "t":
				if inSI && inRPh == 0 {
					inT = true
				}
			}
		case xml.EndElement:
			switch t.Name.Local {
			case "si":
				inSI = false
				out = append(out, cur.String())
				if len(out) > MaxTotalCells {
					return nil, fmt.Errorf("%w: too many shared strings", ErrTooLarge)
				}
			case "rPh":
				if inRPh > 0 {
					inRPh--
				}
			case "t":
				inT = false
			}
		case xml.CharData:
			if inSI && inT && inRPh == 0 {
				cur.Write(t)
			}
		}
	}
	return out, nil
}
