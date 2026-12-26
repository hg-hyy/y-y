package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestApprovalPreviewEditShowsChangedLines checks an edit_file preview keeps
// only the lines that change: old lines as "-", new lines as "+", with the
// common context above and below dropped.
func TestApprovalPreviewEditShowsChangedLines(t *testing.T) {
	args, _ := json.Marshal(map[string]string{
		"path":     "note.txt",
		"old_text": "alpha\nbeta\ngamma\n",
		"new_text": "alpha\nBETA\ngamma\n",
	})
	lines, more := approvalPreview("edit_file", string(args), "")
	if more != 0 || len(lines) != 2 {
		t.Fatalf("preview = %+v, more %d; want two lines and no overflow", lines, more)
	}
	if lines[0].Op != "-" || lines[0].Text != "beta" || lines[1].Op != "+" || lines[1].Text != "BETA" {
		t.Fatalf("preview = %+v, want - beta then + BETA", lines)
	}
}

// TestApprovalPreviewMasksSecrets checks a credential in the new text never
// reaches the dialog: it is masked like every other plain text place.
func TestApprovalPreviewMasksSecrets(t *testing.T) {
	args, _ := json.Marshal(map[string]string{
		"path":     "config.env",
		"old_text": "token=old",
		"new_text": "token=sk-abcdefgh12345678",
	})
	lines, _ := approvalPreview("edit_file", string(args), "")
	joined := ""
	for _, l := range lines {
		joined += l.Op + l.Text + "\n"
	}
	if strings.Contains(joined, "sk-abcdefgh") {
		t.Fatalf("the preview leaks the secret: %q", joined)
	}
	if !strings.Contains(joined, "••••••") {
		t.Fatalf("the preview does not mask the secret: %q", joined)
	}
}

// TestApprovalPreviewWriteCapsLines checks a long write_file preview is cut
// to previewMaxLines, reports the rest in more, and clips a long line.
func TestApprovalPreviewWriteCapsLines(t *testing.T) {
	var b strings.Builder
	for i := 0; i < 20; i++ {
		b.WriteString("line ")
		b.WriteString(strings.Repeat("x", 120))
		b.WriteString("\n")
	}
	args, _ := json.Marshal(map[string]string{"path": "big.txt", "content": b.String()})
	lines, more := approvalPreview("write_file", string(args), "")
	if len(lines) != previewMaxLines || more != 20-previewMaxLines {
		t.Fatalf("preview = %d lines, more %d; want %d and %d", len(lines), more, previewMaxLines, 20-previewMaxLines)
	}
	if lines[0].Op != "+" {
		t.Fatalf("write preview op = %q, want +", lines[0].Op)
	}
	if got := len([]rune(lines[0].Text)); got != previewMaxWidth {
		t.Fatalf("clipped line = %d runes, want %d", got, previewMaxWidth)
	}
	if !strings.HasSuffix(lines[0].Text, "…") {
		t.Fatalf("clipped line does not end with an ellipsis: %q", lines[0].Text)
	}
}

// TestApprovalCommandKeepsWholeScript checks the command the dialog shows is
// the whole shell script, line breaks included and credentials masked, rather
// than the clipped one-line excerpt the impact summary carries.
func TestApprovalCommandKeepsWholeScript(t *testing.T) {
	script := "cd /work/dl\n$dest = Join-Path (Get-Location) \"minitool-zip-builder\"\n" +
		"$env:TOKEN = \"sk-abcdefgh12345678\"\n" +
		"if (Test-Path $dest) { Remove-Item -Recurse -Force $dest }\n" +
		strings.Repeat("Write-Output \"building the archive\"\n", 11) +
		"Write-Output \"building the archive\""
	args, _ := json.Marshal(map[string]string{"command": script})
	got := approvalCommand("bash", string(args))
	if !strings.Contains(got, "if (Test-Path $dest) { Remove-Item -Recurse -Force $dest }") ||
		!strings.Contains(got, "Write-Output \"building the archive\"") {
		t.Fatalf("command = %q, want the whole script", got)
	}
	if strings.Count(got, "\n") != strings.Count(script, "\n") {
		t.Fatalf("command = %q, want %d lines kept", got, strings.Count(script, "\n")+1)
	}
	if strings.Contains(got, "sk-abcdefgh") || !strings.Contains(got, "••••••") {
		t.Fatalf("command does not mask the secret: %q", got)
	}
	other, _ := json.Marshal(map[string]string{"path": "a.txt"})
	if got := approvalCommand("read_file", string(other)); got != "" {
		t.Fatalf("read_file command = %q, want none", got)
	}
}

// TestApprovalPreviewOtherToolsHaveNone checks tools other than edit_file and
// write_file get no preview, and an edit that changes nothing is empty.
func TestApprovalPreviewOtherToolsHaveNone(t *testing.T) {
	bash, _ := json.Marshal(map[string]string{"command": "echo hi"})
	if lines, more := approvalPreview("bash", string(bash), ""); lines != nil || more != 0 {
		t.Fatalf("bash preview = %+v, %d; want none", lines, more)
	}
	same, _ := json.Marshal(map[string]string{"path": "a.txt", "old_text": "a\n", "new_text": "a"})
	if lines, _ := approvalPreview("edit_file", string(same), ""); len(lines) != 0 {
		t.Fatalf("unchanged edit preview = %+v, want none", lines)
	}
}

// TestApprovalDialogShowsEditPreview checks the approval dialog shows the
// redacted diff of an edit_file call before the person answers, and a denied
// edit leaves the file as it was.
func TestApprovalDialogShowsEditPreview(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	path := filepath.Join(dir, "note.txt")
	if err := os.WriteFile(path, []byte("alpha\nbeta\ngamma\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	readArgs, _ := json.Marshal(map[string]string{"path": "note.txt"})
	editArgs, _ := json.Marshal(map[string]string{
		"path": "note.txt", "old_text": "alpha\nbeta\ngamma\n", "new_text": "alpha\nBETA\ngamma\n",
	})
	_, baseURL := newFakeModel(t,
		modelTurn{call: &modelCall{id: "call-1", name: "read_file", args: string(readArgs)}},
		modelTurn{call: &modelCall{id: "call-2", name: "edit_file", args: string(editArgs)}},
		modelTurn{text: "done"},
	)
	a, tt := appInProject(t, dir, baseURL, boolPtr(true), func(c *config) { c.Approval = "ask" })
	sendPrompt(t, tt, "edit note.txt")
	waitDialog(t, tt, a)

	if !tt.HasText("- beta") || !tt.HasText("+ BETA") {
		t.Fatalf("the dialog does not preview the edit diff: %q", tt.Texts())
	}
	if tt.HasText("- alpha") || tt.HasText("+ alpha") {
		t.Fatalf("the preview shows unchanged context lines: %q", tt.Texts())
	}
	if err := tt.Click("Deny"); err != nil {
		t.Fatal(err)
	}
	waitTurnDone(t, tt, a, 2)
	if data, _ := os.ReadFile(path); string(data) != "alpha\nbeta\ngamma\n" {
		t.Fatalf("a denied edit changed the file: %q", data)
	}
}

// TestApprovalPreviewNotesBackup checks the preview tells the person that an
// existing file is saved to the file history before it changes, and stays
// quiet about a file that does not exist yet.
func TestApprovalPreviewNotesBackup(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "note.txt"), []byte("alpha\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	existing, _ := json.Marshal(map[string]string{
		"path": "note.txt", "old_text": "alpha", "new_text": "beta",
	})
	lines, _ := approvalPreview("edit_file", string(existing), dir)
	if len(lines) != 3 || lines[0].Op != "·" {
		t.Fatalf("preview = %+v, want a note line then - alpha and + beta", lines)
	}
	wantNote := tr("The current file is saved to the file history before it changes, so /undo can restore it.",
		"修改前会把当前文件存入文件历史，可用 /undo 恢复。")
	if lines[0].Text != wantNote {
		t.Fatalf("note = %q, want %q", lines[0].Text, wantNote)
	}
	fresh, _ := json.Marshal(map[string]string{"path": "new.txt", "content": "hello\n"})
	lines, _ = approvalPreview("write_file", string(fresh), dir)
	if len(lines) != 1 || lines[0].Op != "+" {
		t.Fatalf("new file preview = %+v, want just the added line with no backup note", lines)
	}
}

// TestApprovalPreviewDeleteShowsTargets checks a shell command that deletes
// files previews the paths it names, with how many files a folder holds.
func TestApprovalPreviewDeleteShowsTargets(t *testing.T) {
	dir := t.TempDir()
	build := filepath.Join(dir, "build")
	if err := os.MkdirAll(filepath.Join(build, "sub"), 0o700); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"a.o", "b.o", filepath.Join("sub", "c.o")} {
		if err := os.WriteFile(filepath.Join(build, name), []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	rm, _ := json.Marshal(map[string]string{"command": "rm -rf build"})
	lines, more := approvalPreview("bash", string(rm), dir)
	if more != 0 || len(lines) != 1 || lines[0].Op != "-" {
		t.Fatalf("preview = %+v, more %d; want one removed line", lines, more)
	}
	if !strings.Contains(lines[0].Text, "build") || !strings.Contains(lines[0].Text, "3") {
		t.Fatalf("delete preview = %q, want the target and its file count", lines[0].Text)
	}
	if lines, _ := approvalPreview("bash", string(rm), ""); len(lines) != 1 || strings.Contains(lines[0].Text, "3") {
		t.Fatalf("preview with no workspace = %+v, want just the target", lines)
	}
}

// TestApprovalDialogShowsDeletePreview checks the approval dialog shows the
// targets of a deleting shell command before the person answers.
func TestApprovalDialogShowsDeletePreview(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	build := filepath.Join(dir, "build")
	if err := os.MkdirAll(build, 0o700); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"a.o", "b.o"} {
		if err := os.WriteFile(filepath.Join(build, name), []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	rmArgs, _ := json.Marshal(map[string]string{"command": "rm -rf build"})
	_, baseURL := newFakeModel(t,
		modelTurn{call: &modelCall{id: "call-1", name: "bash", args: string(rmArgs)}},
		modelTurn{text: "done"},
	)
	a, tt := appInProject(t, dir, baseURL, boolPtr(true), func(c *config) { c.Approval = "ask" })
	sendPrompt(t, tt, "clean the build folder")
	waitDialog(t, tt, a)
	if !tt.HasText("- build (2 files)") && !tt.HasText("- build （2 个文件）") {
		t.Fatalf("the dialog does not preview the delete target: %q", tt.Texts())
	}
	if err := tt.Click("Deny"); err != nil {
		t.Fatal(err)
	}
	waitTurnDone(t, tt, a, 2)
	if _, err := os.Stat(filepath.Join(build, "a.o")); err != nil {
		t.Fatalf("a denied delete removed a file: %v", err)
	}
}
