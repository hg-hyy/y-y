package xlsx

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"fmt"
	"strings"
	"unicode/utf8"
)

// Build writes a minimal single-sheet .xlsx workbook holding the header and
// rows as inline text cells, with the header row bold and frozen. It uses
// only the standard library, and the result is readable by Open. Characters
// XML 1.0 cannot carry are replaced with U+FFFD; use BuildChecked to learn
// how many were changed.
func Build(header []string, rows [][]string, sheetName string) ([]byte, error) {
	data, _, err := BuildChecked(header, rows, sheetName)
	return data, err
}

// BuildChecked is Build and also reports how many characters were replaced
// with U+FFFD because XML 1.0 cannot carry them (C0 controls other than tab,
// newline and carriage return, U+FFFE, U+FFFF and invalid UTF-8 bytes). A
// caller can warn that the export changed the text instead of losing it
// silently.
func BuildChecked(header []string, rows [][]string, sheetName string) ([]byte, int, error) {
	cols := len(header)
	for _, r := range rows {
		if len(r) > cols {
			cols = len(r)
		}
	}
	totalRows := len(rows)
	if len(header) > 0 {
		totalRows++
	}
	if totalRows > MaxRows || cols > MaxCols || totalRows*cols > MaxCellsPerSheet || totalRows*cols > MaxTotalCells {
		return nil, 0, fmt.Errorf("%w: the table is too large to export", ErrTooLarge)
	}
	name, replaced := sanitizeSheetNameChecked(sheetName)
	var sheet bytes.Buffer
	sheet.WriteString(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` + "\n")
	sheet.WriteString(`<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main">`)
	if totalRows > 0 && cols > 0 {
		fmt.Fprintf(&sheet, `<dimension ref="A1:%s%d"/>`, colName(cols-1), totalRows)
	} else {
		sheet.WriteString(`<dimension ref="A1"/>`)
	}
	sheet.WriteString(`<sheetViews><sheetView workbookViewId="0"><pane ySplit="1" topLeftCell="A2" activePane="bottomLeft" state="frozen"/></sheetView></sheetViews>`)
	sheet.WriteString(`<sheetData>`)
	rowNum := 1
	if len(header) > 0 {
		replaced += writeSheetRow(&sheet, rowNum, header, cols, true)
		rowNum++
	}
	for _, r := range rows {
		replaced += writeSheetRow(&sheet, rowNum, r, cols, false)
		rowNum++
	}
	sheet.WriteString(`</sheetData></worksheet>`)

	book := `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` + "\n" +
		`<workbook xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"><sheets><sheet name="` +
		xmlEscape(name) + `" sheetId="1" r:id="rId1"/></sheets></workbook>`
	rels := `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` + "\n" +
		`<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet" Target="worksheets/sheet1.xml"/><Relationship Id="rId2" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/styles" Target="styles.xml"/></Relationships>`
	rootRels := `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` + "\n" +
		`<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="xl/workbook.xml"/></Relationships>`
	types := `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` + "\n" +
		`<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"><Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/><Default Extension="xml" ContentType="application/xml"/><Override PartName="/xl/workbook.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.sheet.main+xml"/><Override PartName="/xl/worksheets/sheet1.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.worksheet+xml"/><Override PartName="/xl/styles.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.styles+xml"/></Types>`
	styles := `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` + "\n" +
		`<styleSheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><fonts count="2"><font><sz val="11"/><name val="Calibri"/></font><font><b/><sz val="11"/><name val="Calibri"/></font></fonts><fills count="2"><fill><patternFill patternType="none"/></fill><fill><patternFill patternType="gray125"/></fill></fills><borders count="1"><border><left/><right/><top/><bottom/><diagonal/></border></borders><cellStyleXfs count="1"><xf numFmtId="0" fontId="0" fillId="0" borderId="0"/></cellStyleXfs><cellXfs count="2"><xf numFmtId="0" fontId="0" fillId="0" borderId="0" xfId="0"/><xf numFmtId="0" fontId="1" fillId="0" borderId="0" xfId="0" applyFont="1"/></cellXfs><cellStyles count="1"><cellStyle name="Normal" xfId="0" builtinId="0"/></cellStyles></styleSheet>`

	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	entries := []struct {
		name string
		body string
	}{
		{"[Content_Types].xml", types},
		{"_rels/.rels", rootRels},
		{"xl/workbook.xml", book},
		{"xl/_rels/workbook.xml.rels", rels},
		{"xl/styles.xml", styles},
		{"xl/worksheets/sheet1.xml", sheet.String()},
	}
	for _, e := range entries {
		w, err := zw.Create(e.name)
		if err != nil {
			return nil, 0, err
		}
		if _, err := w.Write([]byte(e.body)); err != nil {
			return nil, 0, err
		}
	}
	if err := zw.Close(); err != nil {
		return nil, 0, err
	}
	return buf.Bytes(), replaced, nil
}

// writeSheetRow writes one row of cells padded to cols. A header row uses
// the bold style (s="1"); every value is an inline string. It returns how
// many characters had to be replaced because XML 1.0 cannot carry them.
func writeSheetRow(buf *bytes.Buffer, rowNum int, cells []string, cols int, bold bool) int {
	fmt.Fprintf(buf, `<row r="%d">`, rowNum)
	style := ""
	if bold {
		style = ` s="1"`
	}
	replaced := 0
	for c := 0; c < cols; c++ {
		v := ""
		if c < len(cells) {
			v = cells[c]
		}
		clean, n := sanitizeXMLText(v)
		replaced += n
		fmt.Fprintf(buf, `<c r="%s%d" t="inlineStr"%s><is><t xml:space="preserve">`, colName(c), rowNum, style)
		xmlEscapeTo(buf, clean)
		buf.WriteString(`</t></is></c>`)
	}
	buf.WriteString(`</row>`)
	return replaced
}

// colName is the spreadsheet name of column i: A to Z, then AA, AB, ...
func colName(i int) string {
	name := ""
	for n := i + 1; n > 0; n = (n - 1) / 26 {
		name = string(rune('A'+(n-1)%26)) + name
	}
	return name
}

// sanitizeSheetName makes a valid Excel sheet name: characters XML 1.0
// cannot carry become U+FFFD, the characters []:*?/\ are replaced with '_',
// the name is trimmed and cut to 31 characters, and an empty result becomes
// Sheet1.
func sanitizeSheetName(name string) string {
	clean, _ := sanitizeSheetNameChecked(name)
	return clean
}

// sanitizeSheetNameChecked is sanitizeSheetName and also reports how many
// characters were replaced with U+FFFD.
func sanitizeSheetNameChecked(name string) (string, int) {
	name = strings.TrimSpace(name)
	name, replaced := sanitizeXMLText(name)
	name = strings.Map(func(r rune) rune {
		if strings.ContainsRune(`[]:*?/\`, r) {
			return '_'
		}
		return r
	}, name)
	name = strings.Trim(name, "'")
	if runes := []rune(name); len(runes) > 31 {
		name = string(runes[:31])
	}
	if strings.TrimSpace(name) == "" {
		return "Sheet1", replaced
	}
	return name, replaced
}

// xmlValidRune reports whether r may appear in an XML 1.0 document: tab,
// line feed, carriage return, the printable ranges up to U+FFFD and the
// supplementary planes.
func xmlValidRune(r rune) bool {
	return r == '\t' || r == '\n' || r == '\r' ||
		(r >= 0x20 && r <= 0xD7FF) || (r >= 0xE000 && r <= 0xFFFD) ||
		(r >= 0x10000 && r <= 0x10FFFF)
}

// sanitizeXMLText replaces every character XML 1.0 cannot carry (C0 controls
// other than tab, newline and carriage return, U+FFFE, U+FFFF and invalid
// UTF-8 bytes) with U+FFFD and reports how many were replaced. It is the one
// policy for cells and sheet names: an export never writes a character the
// format cannot represent, and the caller learns when text had to change.
func sanitizeXMLText(s string) (string, int) {
	var b strings.Builder
	b.Grow(len(s))
	replaced := 0
	for i := 0; i < len(s); {
		r, size := utf8.DecodeRuneInString(s[i:])
		if (r == utf8.RuneError && size == 1) || !xmlValidRune(r) {
			b.WriteRune(utf8.RuneError)
			replaced++
		} else {
			b.WriteRune(r)
		}
		i += size
	}
	if replaced == 0 {
		return s, 0
	}
	return b.String(), replaced
}

func xmlEscape(s string) string {
	var b bytes.Buffer
	xmlEscapeTo(&b, s)
	return b.String()
}

// xmlEscapeTo escapes text already cleaned by sanitizeXMLText for XML markup.
func xmlEscapeTo(b *bytes.Buffer, s string) {
	_ = xml.EscapeText(b, []byte(s))
}
