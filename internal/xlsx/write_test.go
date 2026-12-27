package xlsx

import (
	"errors"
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
