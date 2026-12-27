package app

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"yy/internal/xlsx"
)

// smokeFiles writes the CSV and xlsx fixtures the smoke command expects.
func smokeFiles(t *testing.T) (string, string) {
	t.Helper()
	dir := t.TempDir()
	csvPath := filepath.Join(dir, "sample.csv")
	if err := os.WriteFile(csvPath, []byte("name,value\nalpha,1\nbeta,2\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	data, err := xlsx.Build([]string{"name", "value"}, [][]string{{"alpha", "1"}, {"beta", "2"}}, "Sheet1")
	if err != nil {
		t.Fatal(err)
	}
	xlsxPath := filepath.Join(dir, "sample.xlsx")
	if err := os.WriteFile(xlsxPath, data, 0o600); err != nil {
		t.Fatal(err)
	}
	return csvPath, xlsxPath
}

// TestSmokeCLIOpensCSVAndXLSX checks the smoke command opens the CSV table
// read-write, previews the workbook read-only and reports both checks.
func TestSmokeCLIOpensCSVAndXLSX(t *testing.T) {
	isolateProfile(t)
	csvPath, xlsxPath := smokeFiles(t)
	var out, errOut bytes.Buffer
	code := runSmokeCLI([]string{"--csv", csvPath, "--xlsx", xlsxPath}, plainChatConfig("http://127.0.0.1:1"), &out, &errOut)
	if code != 0 {
		t.Fatalf("smoke exit = %d, want 0; stdout %q stderr %q", code, out.String(), errOut.String())
	}
	text := out.String()
	for _, want := range []string{"PASS csv table:", "PASS xlsx preview:", "smoke: ok (2 checks)"} {
		if !strings.Contains(text, want) {
			t.Errorf("smoke output lacks %q: %q", want, text)
		}
	}
}

// TestSmokeCLIFailsOnWrongCells checks a CSV whose grid is not the fixture
// fails the check and exits 1, and that missing flags are a usage error.
func TestSmokeCLIFailsOnWrongCells(t *testing.T) {
	isolateProfile(t)
	_, xlsxPath := smokeFiles(t)
	bad := filepath.Join(t.TempDir(), "bad.csv")
	if err := os.WriteFile(bad, []byte("other,columns\nx,y\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	var out, errOut bytes.Buffer
	code := runSmokeCLI([]string{"--csv", bad, "--xlsx", xlsxPath}, plainChatConfig("http://127.0.0.1:1"), &out, &errOut)
	if code != 1 {
		t.Fatalf("smoke exit with a wrong grid = %d, want 1; stdout %q", code, out.String())
	}
	if !strings.Contains(out.String(), "FAIL csv table:") || !strings.Contains(out.String(), "smoke: failed (1 of 2 checks)") {
		t.Errorf("smoke failure output = %q", out.String())
	}
	out.Reset()
	code = runSmokeCLI([]string{"--csv", bad}, plainChatConfig("http://127.0.0.1:1"), &out, &errOut)
	if code != 2 {
		t.Fatalf("smoke without --xlsx exit = %d, want 2", code)
	}
}
