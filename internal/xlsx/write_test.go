package xlsx

import (
	"archive/zip"
	"bytes"
	"errors"
	"io"
	"slices"
	"strings"
	"testing"
)

func TestBuildRoundTrip(t *testing.T) {
	header := []string{"名称", "备注", "qty"}
	rows := [][]string{
		{"苹果", "line1\nline2", "3"},
		{`带"引号"`, "  padded ", ""},
		{"", "plain", "42"},
	}
	data, err := Build(header, rows, "销售 2026")
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	book, err := Open(data)
	if err != nil {
		t.Fatalf("Open exported workbook: %v", err)
	}
	if len(book.Sheets) != 1 || book.Sheets[0].Name != "销售 2026" {
		t.Fatalf("sheets = %+v, want one named 销售 2026", book.Sheets)
	}
	got := book.Sheets[0].Rows
	want := append([][]string{header}, rows...)
	if len(got) != len(want) {
		t.Fatalf("rows = %d, want %d: %v", len(got), len(want), got)
	}
	for i := range want {
		if !slices.Equal(got[i], want[i]) {
			t.Fatalf("row %d = %q, want %q", i, got[i], want[i])
		}
	}
}

// TestBuildKeepsInlineTextVerbatim pins that an inline string cell reads
// back exactly as written: numeric-looking text such as "00123", "3.50",
// "1e5" or "+7" must not be re-read as a number and normalized.
func TestBuildKeepsInlineTextVerbatim(t *testing.T) {
	values := []string{"00123", "3.50", "1e5", "+7", "0123.4500", "1E+5", "-0", "0x10", "3", "  padded "}
	header := []string{"00123", "3.50"}
	rows := make([][]string, len(values))
	for i, v := range values {
		rows[i] = []string{v, v}
	}
	data, err := Build(header, rows, "sheet")
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	book, err := Open(data)
	if err != nil {
		t.Fatalf("Open exported workbook: %v", err)
	}
	got := book.Sheets[0].Rows
	if len(got) != len(rows)+1 {
		t.Fatalf("rows = %d, want %d: %q", len(got), len(rows)+1, got)
	}
	if !slices.Equal(got[0], header) {
		t.Errorf("header = %q, want %q", got[0], header)
	}
	for i, v := range values {
		want := []string{v, v}
		if !slices.Equal(got[i+1], want) {
			t.Errorf("row %d = %q, want %q", i+1, got[i+1], want)
		}
	}
}

// TestSanitizeXMLText pins the export policy for text XML 1.0 cannot carry:
// controls other than tab, newline and carriage return, U+FFFE, U+FFFF and
// invalid UTF-8 bytes become U+FFFD, while tab/newline/CR and an existing
// U+FFFD stay as they are.
func TestSanitizeXMLText(t *testing.T) {
	cases := []struct {
		in       string
		want     string
		replaced int
	}{
		{"plain", "plain", 0},
		{"tab\there\nline\r", "tab\there\nline\r", 0},
		{"a\x0bb", "a\uFFFDb", 1},
		{"x\x01y", "x\uFFFDy", 1},
		{"\x00\x1f\x7f", "\uFFFD\uFFFD\x7f", 2},
		{"\uFFFE\uFFFF", "\uFFFD\uFFFD", 2},
		{"ok \uFFFD", "ok \uFFFD", 0},
		{string([]byte{'a', 0xff, 'b'}), "a\uFFFDb", 1},
	}
	for _, c := range cases {
		got, n := sanitizeXMLText(c.in)
		if got != c.want || n != c.replaced {
			t.Errorf("sanitizeXMLText(%q) = %q, %d; want %q, %d", c.in, got, n, c.want, c.replaced)
		}
	}
}

// TestBuildReplacesXMLIllegalCharacters pins the export path: illegal
// characters in cells and in the sheet name are replaced with U+FFFD, the
// exported XML holds no illegal byte, BuildChecked reports how many were
// replaced, and the workbook still opens with the replaced text.
func TestBuildReplacesXMLIllegalCharacters(t *testing.T) {
	header := []string{"h\x00h"}
	rows := [][]string{
		{"a\x0bb", "x\x01y"},
		{"tab\there", "line\nbreak"},
		{"cr\rhere", string([]byte{'a', 0xff, 'b'})},
		{"\uFFFE\uFFFF", "ok"},
	}
	data, replaced, err := BuildChecked(header, rows, "S\x01T")
	if err != nil {
		t.Fatalf("BuildChecked: %v", err)
	}
	// 1 in the sheet name, 1 in the header, 2 in row 1, 1 in row 3, 2 in row 4.
	if replaced != 7 {
		t.Errorf("replaced = %d, want 7", replaced)
	}
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatalf("zip: %v", err)
	}
	for _, f := range zr.File {
		if f.Name != "xl/worksheets/sheet1.xml" && f.Name != "xl/workbook.xml" {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		body, err := io.ReadAll(rc)
		rc.Close()
		if err != nil {
			t.Fatal(err)
		}
		for _, bad := range []byte{0x00, 0x01, 0x0b, 0x0c, 0x1f, 0xff} {
			if bytes.Contains(body, []byte{bad}) {
				t.Errorf("%s holds raw 0x%02x, want it replaced", f.Name, bad)
			}
		}
		if !bytes.Contains(body, []byte("\uFFFD")) {
			t.Errorf("%s holds no U+FFFD replacement", f.Name)
		}
	}
	book, err := Open(data)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	if book.Sheets[0].Name != "S\uFFFDT" {
		t.Errorf("sheet name = %q, want S\\uFFFDT", book.Sheets[0].Name)
	}
	got := book.Sheets[0].Rows
	want := [][]string{
		{"h\uFFFDh", ""},
		{"a\uFFFDb", "x\uFFFDy"},
		{"tab\there", "line\nbreak"},
		{"cr\rhere", "a\uFFFDb"},
		{"\uFFFD\uFFFD", "ok"},
	}
	if len(got) != len(want) {
		t.Fatalf("rows = %d, want %d: %q", len(got), len(want), got)
	}
	for i := range want {
		if !slices.Equal(got[i], want[i]) {
			t.Errorf("row %d = %q, want %q", i, got[i], want[i])
		}
	}
}

func TestBuildSanitizesSheetName(t *testing.T) {
	cases := map[string]string{
		"Sales":                 "Sales",
		`a[b]:c*d?e/f\g`:        "a_b__c_d_e_f_g",
		"":                      "Sheet1",
		"   ":                   "Sheet1",
		"  padded  ":            "padded",
		"'quoted'":              "quoted",
		strings.Repeat("x", 40): strings.Repeat("x", 31),
	}
	for in, want := range cases {
		if got := sanitizeSheetName(in); got != want {
			t.Errorf("sanitizeSheetName(%q) = %q, want %q", in, got, want)
		}
	}
	data, err := Build([]string{"h"}, [][]string{{"v"}}, "a/b:c")
	if err != nil {
		t.Fatal(err)
	}
	book, err := Open(data)
	if err != nil {
		t.Fatal(err)
	}
	if book.Sheets[0].Name != "a_b_c" {
		t.Fatalf("exported sheet name = %q, want a_b_c", book.Sheets[0].Name)
	}
}

func TestBuildEmptyTable(t *testing.T) {
	data, err := Build(nil, nil, "")
	if err != nil {
		t.Fatalf("Build empty: %v", err)
	}
	book, err := Open(data)
	if err != nil {
		t.Fatalf("Open empty workbook: %v", err)
	}
	if len(book.Sheets) != 1 || book.Sheets[0].Name != "Sheet1" || len(book.Sheets[0].Rows) != 0 {
		t.Fatalf("empty workbook = %+v, want one empty Sheet1", book.Sheets)
	}
}

func TestBuildRejectsTablesPastLimits(t *testing.T) {
	wide := make([]string, MaxCols+1)
	if _, err := Build(wide, nil, "wide"); !errors.Is(err, ErrTooLarge) {
		t.Fatalf("wide table err = %v, want ErrTooLarge", err)
	}
	cols := make([]string, MaxCols)
	rows := make([][]string, MaxCellsPerSheet/MaxCols+1)
	if _, err := Build(cols, rows, "big"); !errors.Is(err, ErrTooLarge) {
		t.Fatalf("oversized table err = %v, want ErrTooLarge", err)
	}
	tall := make([][]string, MaxRows)
	if _, err := Build([]string{"h"}, tall, "tall"); !errors.Is(err, ErrTooLarge) {
		t.Fatalf("tall table err = %v, want ErrTooLarge", err)
	}
}
