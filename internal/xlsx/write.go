package xlsx

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"fmt"
	"strings"
)

// Build writes a minimal single-sheet .xlsx workbook holding the header and
// rows as inline text cells, with the header row bold and frozen. It uses
// only the standard library, and the result is readable by Open.
func Build(header []string, rows [][]string, sheetName string) ([]byte, error) {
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
		return nil, fmt.Errorf("%w: the table is too large to export", ErrTooLarge)
	}
	name := sanitizeSheetName(sheetName)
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
		writeSheetRow(&sheet, rowNum, header, cols, true)
		rowNum++
	}
	for _, r := range rows {
		writeSheetRow(&sheet, rowNum, r, cols, false)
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
			return nil, err
		}
		if _, err := w.Write([]byte(e.body)); err != nil {
			return nil, err
		}
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// writeSheetRow writes one row of cells padded to cols. A header row uses
// the bold style (s="1"); every value is an inline string.
func writeSheetRow(buf *bytes.Buffer, rowNum int, cells []string, cols int, bold bool) {
	fmt.Fprintf(buf, `<row r="%d">`, rowNum)
	style := ""
	if bold {
		style = ` s="1"`
	}
	for c := 0; c < cols; c++ {
		v := ""
		if c < len(cells) {
			v = cells[c]
		}
		fmt.Fprintf(buf, `<c r="%s%d" t="inlineStr"%s><is><t xml:space="preserve">`, colName(c), rowNum, style)
		xmlEscapeTo(buf, v)
		buf.WriteString(`</t></is></c>`)
	}
	buf.WriteString(`</row>`)
}

// colName is the spreadsheet name of column i: A to Z, then AA, AB, ...
func colName(i int) string {
	name := ""
	for n := i + 1; n > 0; n = (n - 1) / 26 {
		name = string(rune('A'+(n-1)%26)) + name
	}
	return name
}

// sanitizeSheetName makes a valid Excel sheet name: the characters
// []:*?/\ are replaced with '_', the name is trimmed and cut to 31
// characters, and an empty result becomes Sheet1.
func sanitizeSheetName(name string) string {
	name = strings.TrimSpace(name)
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
		return "Sheet1"
	}
	return name
}

func xmlEscape(s string) string {
	var b bytes.Buffer
	xmlEscapeTo(&b, s)
	return b.String()
}

func xmlEscapeTo(b *bytes.Buffer, s string) {
	_ = xml.EscapeText(b, []byte(s))
}
