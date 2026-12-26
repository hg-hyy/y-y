package xlsx

import (
	"archive/zip"
	"bytes"
	"errors"
	"strings"
	"testing"
)

// zipOf builds a zip archive holding the given entries, for tests.
func zipOf(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, body := range files {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(body)); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

const testWorkbook = `<?xml version="1.0"?>
<workbook xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships">
<sheets>
<sheet name="Sales" sheetId="1" r:id="rId1"/>
<sheet name="Notes" sheetId="2" r:id="rId2"/>
<sheet name="Empty" sheetId="3" r:id="rId3"/>
<sheet sheetId="4" r:id="rId4"/>
</sheets>
</workbook>`

const testRels = `<?xml version="1.0"?>
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
<Relationship Id="rId1" Type="worksheet" Target="worksheets/sheet1.xml"/>
<Relationship Id="rId2" Type="worksheet" Target="/xl/worksheets/sheet2.xml"/>
<Relationship Id="rId3" Type="worksheet" Target="worksheets/sheet3.xml"/>
</Relationships>`

// rId4 is absent from the rels, so its sheet falls back to
// xl/worksheets/sheet4.xml.
const testSheet1 = `<?xml version="1.0"?>
<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main">
<dimension ref="A1:D4"/>
<sheetData>
<row r="1"><c r="A1" t="s"><v>0</v></c><c r="B1" t="s"><v>1</v></c></row>
<row r="2"><c r="A2"><v>42</v></c><c r="B2"><v>3.50</v></c><c r="C2" t="b"><v>1</v></c><c r="D2" t="b"><v>0</v></c></row>
<row r="3"><c r="A3" t="str"><v>cached text</v></c><c r="B3" t="inlineStr"><is><t>inline </t><t>value</t></is></c><c r="C3" t="e"><v>#DIV/0!</v></c></row>
<row r="4"><c r="A4"><f>SUM(A2:B2)</f><v>45.5</v></c><c><v>7</v></c></row>
</sheetData>
</worksheet>`

const testSheet2 = `<?xml version="1.0"?>
<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main">
<sheetData><row r="1"><c r="A1" t="inlineStr"><is><t>notes</t></is></c></row></sheetData>
</worksheet>`

const testShared = `<?xml version="1.0"?>
<sst xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main">
<si><t>plain</t></si>
<si><r><t>rich </t></r><r><t>text</t></r><rPh sb="0" eb="1"><t>PHONETIC</t></rPh></si>
</sst>`

func TestOpenReadsSheetsCellsAndTypes(t *testing.T) {
	data := zipOf(t, map[string]string{
		"xl/workbook.xml":            testWorkbook,
		"xl/_rels/workbook.xml.rels": testRels,
		"xl/sharedStrings.xml":       testShared,
		"xl/worksheets/sheet1.xml":   testSheet1,
		"xl/worksheets/sheet2.xml":   testSheet2,
		"xl/worksheets/sheet3.xml":   `<worksheet><sheetData/></worksheet>`,
		"xl/worksheets/sheet4.xml":   `<worksheet><sheetData><row><c t="inlineStr"><is><t>fallback</t></is></c></row></sheetData></worksheet>`,
	})
	book, err := Open(data)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	if len(book.Sheets) != 4 {
		t.Fatalf("sheets = %d, want 4", len(book.Sheets))
	}
	wantNames := []string{"Sales", "Notes", "Empty", "Sheet4"}
	for i, w := range wantNames {
		if book.Sheets[i].Name != w {
			t.Errorf("sheet %d name = %q, want %q", i, book.Sheets[i].Name, w)
		}
	}
	s := book.Sheets[0].Rows
	// dimension A1:D4 keeps the grid 4x4 even though row 4 has no D cell.
	if len(s) != 4 || len(s[0]) != 4 {
		t.Fatalf("grid = %dx%d, want 4x4", len(s), len(s[0]))
	}
	want := [][]string{
		{"plain", "rich text", "", ""},
		{"42", "3.5", "true", "false"},
		{"cached text", "inline value", "#DIV/0!", ""},
		{"45.5", "7", "", ""},
	}
	for r := range want {
		for c := range want[r] {
			if s[r][c] != want[r][c] {
				t.Errorf("cell %d,%d = %q, want %q", r, c, s[r][c], want[r][c])
			}
		}
	}
	if got := book.Sheets[1].Rows; len(got) != 1 || len(got[0]) != 1 || got[0][0] != "notes" {
		t.Errorf("Notes = %#v", got)
	}
	if got := book.Sheets[2].Rows; len(got) != 0 {
		t.Errorf("Empty = %#v, want no rows", got)
	}
	if got := book.Sheets[3].Rows; len(got) != 1 || got[0][0] != "fallback" {
		t.Errorf("Sheet4 fallback = %#v", got)
	}
}

func TestOpenRejectsNonWorkbooks(t *testing.T) {
	if _, err := Open([]byte("just text")); !errors.Is(err, ErrNotXLSX) {
		t.Errorf("plain text err = %v, want ErrNotXLSX", err)
	}
	noWB := zipOf(t, map[string]string{"xl/worksheets/sheet1.xml": testSheet2})
	if _, err := Open(noWB); !errors.Is(err, ErrNotXLSX) {
		t.Errorf("missing workbook err = %v, want ErrNotXLSX", err)
	}
	noSheets := zipOf(t, map[string]string{"xl/workbook.xml": `<workbook><sheets/></workbook>`})
	if _, err := Open(noSheets); !errors.Is(err, ErrNotXLSX) {
		t.Errorf("no sheets err = %v, want ErrNotXLSX", err)
	}
	badXML := zipOf(t, map[string]string{"xl/workbook.xml": `<workbook><sheets>`})
	if _, err := Open(badXML); !errors.Is(err, ErrNotXLSX) {
		t.Errorf("bad xml err = %v, want ErrNotXLSX", err)
	}
}

func TestOpenRefusesOversizedInput(t *testing.T) {
	if _, err := Open(make([]byte, MaxBytes+1)); !errors.Is(err, ErrTooLarge) {
		t.Errorf("big file err = %v, want ErrTooLarge", err)
	}
	// A dimension far beyond the grid must stop before any grid is built.
	huge := zipOf(t, map[string]string{
		"xl/workbook.xml":          `<workbook><sheets><sheet name="S" sheetId="1"/></sheets></workbook>`,
		"xl/worksheets/sheet1.xml": `<worksheet><dimension ref="A1:XFD1048576"/><sheetData/></worksheet>`,
	})
	if _, err := Open(huge); !errors.Is(err, ErrTooLarge) {
		t.Errorf("huge dimension err = %v, want ErrTooLarge", err)
	}
	manyCols := zipOf(t, map[string]string{
		"xl/workbook.xml":          `<workbook><sheets><sheet name="S" sheetId="1"/></sheets></workbook>`,
		"xl/worksheets/sheet1.xml": `<worksheet><sheetData><row r="1"><c r="ZZZ1"><v>1</v></c></row></sheetData></worksheet>`,
	})
	if _, err := Open(manyCols); !errors.Is(err, ErrTooLarge) {
		t.Errorf("column past limit err = %v, want ErrTooLarge", err)
	}
	tooManySheets := zipOf(t, map[string]string{
		"xl/workbook.xml": `<workbook><sheets>` + strings.Repeat(`<sheet name="S" sheetId="1"/>`, MaxSheets+1) + `</sheets></workbook>`,
	})
	if _, err := Open(tooManySheets); !errors.Is(err, ErrTooLarge) {
		t.Errorf("too many sheets err = %v, want ErrTooLarge", err)
	}
}

func TestParseRefAndDim(t *testing.T) {
	cases := []struct {
		ref      string
		row, col int
		ok       bool
	}{
		{"A1", 1, 0, true},
		{"B2", 2, 1, true},
		{"aa10", 10, 26, true},
		{"A", 0, 0, false},
		{"1", 0, 0, false},
		{"A0", 0, 0, false},
		{"", 0, 0, false},
	}
	for _, c := range cases {
		r, col, ok := parseRef(c.ref)
		if r != c.row || col != c.col || ok != c.ok {
			t.Errorf("parseRef(%q) = %d,%d,%v want %d,%d,%v", c.ref, r, col, ok, c.row, c.col, c.ok)
		}
	}
	if r, c := dimOf("B2:C5"); r != 5 || c != 3 {
		t.Errorf("dimOf(B2:C5) = %d,%d want 5,3", r, c)
	}
	if r, c := dimOf("C5:B2"); r != 5 || c != 3 {
		t.Errorf("dimOf(C5:B2) = %d,%d want 5,3", r, c)
	}
	if r, c := dimOf("D4"); r != 4 || c != 4 {
		t.Errorf("dimOf(D4) = %d,%d want 4,4", r, c)
	}
}

func TestIsSheetFile(t *testing.T) {
	for name, want := range map[string]bool{"a.xlsx": true, "A.XLSX": true, "a.csv": false, "xlsx": false} {
		if got := IsSheetFile(name); got != want {
			t.Errorf("IsSheetFile(%q) = %v, want %v", name, got, want)
		}
	}
}
