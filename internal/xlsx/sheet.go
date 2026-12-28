package xlsx

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"io"
	"strconv"
	"strings"
)

// parseRef parses a cell reference such as "B2" into a 1-based row and a
// 0-based column.
func parseRef(ref string) (row, col int, ok bool) {
	i := 0
	for i < len(ref) {
		ch := ref[i]
		if ch >= 'a' && ch <= 'z' {
			ch -= 'a' - 'A'
		}
		if ch < 'A' || ch > 'Z' {
			break
		}
		col = col*26 + int(ch-'A') + 1
		i++
	}
	if i == 0 || i == len(ref) {
		return 0, 0, false
	}
	n, err := strconv.Atoi(ref[i:])
	if err != nil || n < 1 {
		return 0, 0, false
	}
	return n, col - 1, true
}

// dimOf reads a <dimension ref> into its row and column count.
func dimOf(ref string) (rows, cols int) {
	parts := strings.SplitN(ref, ":", 2)
	if len(parts) == 1 {
		r, c, ok := parseRef(parts[0])
		if !ok {
			return 0, 0
		}
		return r, c + 1
	}
	r1, c1, ok1 := parseRef(parts[0])
	r2, c2, ok2 := parseRef(parts[1])
	if !ok1 || !ok2 {
		return 0, 0
	}
	if r1 > r2 {
		r2 = r1
	}
	if c1 > c2 {
		c2 = c1
	}
	return r2, c2 + 1
}

// parseSheet reads one worksheet into a rectangular grid: rows padded to
// the widest row or the dimension, whichever is larger.
func parseSheet(data []byte, shared []string) ([][]string, error) {
	dec := xml.NewDecoder(bytes.NewReader(data))
	var rows [][]string
	dimRows, dimCols := 0, 0
	maxCols, cellCount := 0, 0
	curRow, curCol := 0, -1
	inSheetData, inRow, inCell := false, false, false
	cellType := ""
	cellRow, cellCol := 0, 0
	hasRef := false
	var val strings.Builder
	inV, inIs, inT, inInline, inRPh := false, false, false, false, 0

	place := func() error {
		if !inCell {
			return nil
		}
		r, c := cellRow, cellCol
		if !hasRef {
			r, c = curRow, curCol+1
		}
		if r < 1 || c < 0 {
			return nil
		}
		if r > MaxRows {
			return fmt.Errorf("%w: the sheet has more than %d rows", ErrTooLarge, MaxRows)
		}
		if c >= MaxCols {
			return fmt.Errorf("%w: the sheet has more than %d columns", ErrTooLarge, MaxCols)
		}
		for len(rows) < r {
			rows = append(rows, nil)
		}
		row := rows[r-1]
		if len(row) <= c {
			row = append(row, make([]string, c+1-len(row))...)
		}
		row[c] = cellText(cellType, val.String(), inInline, shared)
		rows[r-1] = row
		curRow, curCol = r, c
		if c+1 > maxCols {
			maxCols = c + 1
		}
		cellCount++
		if len(rows)*maxCols > MaxCellsPerSheet {
			return fmt.Errorf("%w: the sheet has more than %d cells", ErrTooLarge, MaxCellsPerSheet)
		}
		return nil
	}

	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("%w: worksheet: %v", ErrNotXLSX, err)
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "dimension":
				if ref := attr(t, "ref"); ref != "" {
					dr, dc := dimOf(ref)
					if dr > MaxRows || dc > MaxCols || dr*dc > MaxCellsPerSheet {
						return nil, fmt.Errorf("%w: the sheet dimension %s is too large", ErrTooLarge, ref)
					}
					dimRows, dimCols = dr, dc
				}
			case "sheetData":
				inSheetData = true
			case "row":
				if !inSheetData {
					break
				}
				inRow = true
				curCol = -1
				if r := attr(t, "r"); r != "" {
					if n, err := strconv.Atoi(r); err == nil && n > 0 {
						curRow = n
					}
				} else {
					curRow++
				}
			case "c":
				if !inRow {
					break
				}
				inCell = true
				cellType = attr(t, "t")
				hasRef = false
				val.Reset()
				inV, inIs, inT, inInline, inRPh = false, false, false, false, 0
				if ref := attr(t, "r"); ref != "" {
					if r, c, ok := parseRef(ref); ok {
						cellRow, cellCol, hasRef = r, c, true
					}
				}
			case "v":
				if inCell {
					inV = true
				}
			case "is":
				if inCell {
					inIs = true
					// inInline stays set until </c>: place() runs after
					// </is> has already cleared inIs.
					inInline = true
				}
			case "t":
				if inIs && inRPh == 0 {
					inT = true
				}
			case "rPh":
				if inIs {
					inRPh++
				}
			}
		case xml.EndElement:
			switch t.Name.Local {
			case "sheetData":
				inSheetData = false
			case "row":
				inRow = false
			case "c":
				if err := place(); err != nil {
					return nil, err
				}
				inCell = false
				inV, inIs, inT, inInline, inRPh = false, false, false, false, 0
			case "v":
				inV = false
			case "is":
				inIs = false
				inT = false
			case "t":
				inT = false
			case "rPh":
				if inRPh > 0 {
					inRPh--
				}
			}
		case xml.CharData:
			if inCell && inV {
				val.Write(t)
			} else if inCell && inIs && inT && inRPh == 0 {
				val.Write(t)
			}
		}
	}
	if cellCount == 0 {
		return nil, nil
	}
	rowsN := len(rows)
	if dimRows > rowsN {
		rowsN = dimRows
	}
	cols := maxCols
	if dimCols > cols {
		cols = dimCols
	}
	if rowsN > MaxRows || cols > MaxCols || rowsN*cols > MaxCellsPerSheet {
		return nil, fmt.Errorf("%w: the sheet has %d rows and %d columns", ErrTooLarge, rowsN, cols)
	}
	out := make([][]string, rowsN)
	for i := range out {
		row := make([]string, cols)
		if i < len(rows) {
			copy(row, rows[i])
		}
		out[i] = row
	}
	return out, nil
}

// cellText turns a cell's stored value into the text shown for it: inline
// strings keep their text exactly as stored, shared string indexes are looked
// up, booleans read true/false, numbers are written without a trailing ".0"
// or exponent, and everything else is kept as stored. inline is true for a
// cell that carried an <is> inline string block, whose text is already the
// displayed value and must not be re-read as a number ("00123" stays
// "00123").
func cellText(typ, raw string, inline bool, shared []string) string {
	if inline {
		return raw
	}
	switch typ {
	case "s":
		idx, err := strconv.Atoi(strings.TrimSpace(raw))
		if err != nil || idx < 0 || idx >= len(shared) {
			return ""
		}
		return shared[idx]
	case "b":
		switch strings.TrimSpace(raw) {
		case "1":
			return "true"
		case "0":
			return "false"
		}
		return strings.TrimSpace(raw)
	case "str", "e":
		return raw
	}
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	if f, err := strconv.ParseFloat(s, 64); err == nil {
		return strconv.FormatFloat(f, 'f', -1, 64)
	}
	return raw
}
