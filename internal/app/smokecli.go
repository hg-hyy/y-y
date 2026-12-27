// The `yy smoke` command: a headless check of the built app's table paths,
// used by the release smoke script. It opens a CSV table and previews an
// xlsx workbook through the same table hub the window uses, so a release
// candidate can be checked on the built executable without clicking.
package app

import (
	"flag"
	"fmt"
	"io"
	"path/filepath"
	"strings"

	"yy/internal/dsv"
	"yy/internal/xlsx"
)

// The smoke fixture both files hold: the header name,value and two rows.
var (
	smokeHeader = []string{"name", "value"}
	smokeRows   = [][]string{{"alpha", "1"}, {"beta", "2"}}
)

// runSmokeCLI runs `yy smoke --csv <file.csv> --xlsx <file.xlsx>`: it opens
// the CSV as a read-write table, previews the workbook read-only, checks
// their cells and prints one PASS/FAIL line per check. Exit 0 when both
// pass, 1 when one fails, 2 on bad arguments.
func runSmokeCLI(args []string, cfg config, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("smoke", flag.ContinueOnError)
	fs.SetOutput(stderr)
	csvPath := fs.String("csv", "", "CSV table to open")
	xlsxPath := fs.String("xlsx", "", "xlsx workbook to preview read-only")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if strings.TrimSpace(*csvPath) == "" || strings.TrimSpace(*xlsxPath) == "" {
		fmt.Fprintln(stderr, "usage: yy smoke --csv <file.csv> --xlsx <file.xlsx>")
		return 2
	}
	a := newApp(cfg)
	defer func() {
		a.stopAutoWorklogs(false)
		a.stopScheduler()
		a.closeTerminalsOnly()
		a.releaseSessionLocks()
	}()
	checks := 0
	failed := 0
	check := func(name string, fn func() (string, error)) {
		checks++
		detail, err := fn()
		if err != nil {
			failed++
			fmt.Fprintf(stdout, "FAIL %s: %v\n", name, err)
			return
		}
		fmt.Fprintf(stdout, "PASS %s: %s\n", name, detail)
	}
	check("csv table", func() (string, error) {
		if !a.tables.openTablePath(*csvPath) {
			return "", fmt.Errorf("openTablePath refused %s", filepath.Base(*csvPath))
		}
		tab := smokeTab(a.tables, *csvPath)
		if tab == nil {
			return "", fmt.Errorf("no table tab for %s", filepath.Base(*csvPath))
		}
		if tab.readOnly {
			return "", fmt.Errorf("CSV table opened read-only")
		}
		if err := smokeGrid(tab.doc); err != nil {
			return "", err
		}
		return fmt.Sprintf("%s opened read-write (%d rows)", filepath.Base(*csvPath), len(tab.doc.Rows)), nil
	})
	check("xlsx preview", func() (string, error) {
		if !a.tables.openTablePath(*xlsxPath) {
			return "", fmt.Errorf("openTablePath refused %s", filepath.Base(*xlsxPath))
		}
		tab := smokeTab(a.tables, *xlsxPath)
		if tab == nil {
			return "", fmt.Errorf("no table tab for %s", filepath.Base(*xlsxPath))
		}
		if !tab.readOnly || tab.book == nil {
			return "", fmt.Errorf("xlsx workbook did not open as a read-only preview")
		}
		if err := smokeSheet(tab.book.Sheets[0]); err != nil {
			return "", err
		}
		return fmt.Sprintf("%s previewed read-only (%d sheet(s))", filepath.Base(*xlsxPath), len(tab.book.Sheets)), nil
	})
	if failed > 0 {
		fmt.Fprintf(stdout, "smoke: failed (%d of %d checks)\n", failed, checks)
		return 1
	}
	fmt.Fprintf(stdout, "smoke: ok (%d checks)\n", checks)
	return 0
}

// smokeTab returns the table tab of path, or nil when none was opened.
func smokeTab(h *tableHub, path string) *tableTab {
	want := filepath.Clean(path)
	for _, t := range h.tabs.Peek() {
		if t != nil && t.path == want {
			return t
		}
	}
	return nil
}

// smokeSheet checks a workbook sheet holds the smoke fixture's grid, header
// row included.
func smokeSheet(sheet xlsx.Sheet) error {
	want := append([][]string{smokeHeader}, smokeRows...)
	if len(sheet.Rows) != len(want) {
		return fmt.Errorf("sheet has %d rows, want %d", len(sheet.Rows), len(want))
	}
	for r, wantRow := range want {
		for c, wantCell := range wantRow {
			if c >= len(sheet.Rows[r]) || sheet.Rows[r][c] != wantCell {
				return fmt.Errorf("cell %d,%d = %q, want %q", r+1, c+1, sheet.Rows[r][c], wantCell)
			}
		}
	}
	return nil
}

// smokeGrid checks a parsed table holds the smoke fixture's header and rows.
func smokeGrid(doc *dsv.Document) error {
	if doc == nil {
		return fmt.Errorf("the table has no parsed grid")
	}
	if len(doc.Header) != len(smokeHeader) {
		return fmt.Errorf("header has %d columns, want %d", len(doc.Header), len(smokeHeader))
	}
	for i, want := range smokeHeader {
		if doc.Header[i] != want {
			return fmt.Errorf("header column %d = %q, want %q", i+1, doc.Header[i], want)
		}
	}
	if len(doc.Rows) != len(smokeRows) {
		return fmt.Errorf("table has %d rows, want %d", len(doc.Rows), len(smokeRows))
	}
	for r, wantRow := range smokeRows {
		cells := doc.Rows[r].Cells
		for c, want := range wantRow {
			if c >= len(cells) || cells[c] != want {
				return fmt.Errorf("cell %d,%d = %q, want %q", r+1, c+1, cells[c], want)
			}
		}
	}
	return nil
}
