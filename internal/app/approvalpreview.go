// Approval preview: what an edit_file or write_file call will change, shown
// in the approval dialog as a short, redacted diff before the person answers.
package app

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"yy/internal/audit"
	"yy/internal/policy"
)

// previewLine is one line of the dialog's preview: op is "+" for an added
// line, "-" for a removed or deleted one, and "·" for a note about what yy
// keeps for the person.
type previewLine struct {
	Op   string
	Text string
}

// The preview's limits: the dialog stays readable and the whole diff never
// hides the approval choices under it.
const (
	previewMaxLines = 8
	previewMaxWidth = 96
)

// approvalPreview returns what the approval dialog shows about a call before
// the person answers, with credentials masked and long lines cut: the lines
// an edit_file or write_file call removes and adds (with a note that an
// existing file is saved to the file history first), or the paths a shell
// command names for deletion. more counts the lines that did not fit. Every
// other tool returns no preview. root is the workspace folder the call runs
// in; an empty root leaves relative paths unresolved.
func approvalPreview(name, argsJSON, root string) (lines []previewLine, more int) {
	var note string
	switch name {
	case "edit_file":
		var in struct {
			Path    string `json:"path"`
			OldText string `json:"old_text"`
			NewText string `json:"new_text"`
		}
		if json.Unmarshal([]byte(argsJSON), &in) != nil {
			return nil, 0
		}
		lines = editPreviewLines(in.OldText, in.NewText)
		if previewFileExists(root, in.Path) {
			note = tr("The current file is saved to the file history before it changes, so /undo can restore it.",
				"修改前会把当前文件存入文件历史，可用 /undo 恢复。")
		}
	case "write_file":
		var in struct {
			Path    string `json:"path"`
			Content string `json:"content"`
		}
		if json.Unmarshal([]byte(argsJSON), &in) != nil {
			return nil, 0
		}
		for _, l := range splitPreviewLines(in.Content) {
			lines = append(lines, previewLine{Op: "+", Text: l})
		}
		if previewFileExists(root, in.Path) {
			note = tr("The current file is saved to the file history before it changes, so /undo can restore it.",
				"修改前会把当前文件存入文件历史，可用 /undo 恢复。")
		}
	default:
		targets := policy.DeleteTargets(name, argsJSON)
		if len(targets) == 0 {
			return nil, 0
		}
		for _, t := range targets {
			text := t
			if n := policy.DeleteTargetFiles(t, root, policy.BulkDeleteThreshold); n > 0 {
				text = fmt.Sprintf("%s %s", t, tr(fmt.Sprintf("(%d files)", n), fmt.Sprintf("（%d 个文件）", n)))
			}
			lines = append(lines, previewLine{Op: "-", Text: text})
		}
	}
	if len(lines) > previewMaxLines {
		more = len(lines) - previewMaxLines
		lines = lines[:previewMaxLines]
	}
	for i := range lines {
		lines[i].Text = clipPreviewLine(lines[i].Text)
	}
	if note != "" {
		lines = append([]previewLine{{Op: "·", Text: note}}, lines...)
	}
	return lines, more
}

// approvalCommand returns the full command a shell call runs, with
// credentials masked and personal data redacted, keeping its line breaks so
// the approval dialog shows the whole script instead of a clipped one-line
// excerpt. Other tools return "".
func approvalCommand(name, argsJSON string) string {
	if name != "bash" && name != "bash_async" {
		return ""
	}
	var in struct {
		Command string `json:"command"`
	}
	if json.Unmarshal([]byte(argsJSON), &in) != nil {
		return ""
	}
	cmd := strings.TrimSpace(in.Command)
	if cmd == "" {
		return ""
	}
	cmd = strings.ReplaceAll(cmd, "\r\n", "\n")
	cmd = strings.ReplaceAll(cmd, "\r", "\n")
	return policy.RedactPII(audit.MaskSecrets(cmd, false))
}

// previewFileExists reports whether the path an edit or write call names is
// an existing file under root.
func previewFileExists(root, path string) bool {
	p := strings.TrimSpace(path)
	if p == "" {
		return false
	}
	if !filepath.IsAbs(p) {
		if root == "" {
			return false
		}
		p = filepath.Join(root, p)
	}
	info, err := os.Stat(p)
	return err == nil && !info.IsDir()
}

// editPreviewLines is the preview of an edit: the old and new text with their
// common leading and trailing lines dropped, the old lines marked "-" and the
// new lines marked "+". An edit that changes nothing returns nothing.
func editPreviewLines(oldText, newText string) []previewLine {
	oldLines, newLines := splitPreviewLines(oldText), splitPreviewLines(newText)
	if strings.Join(oldLines, "\n") == strings.Join(newLines, "\n") {
		return nil
	}
	start := 0
	for start < len(oldLines) && start < len(newLines) && oldLines[start] == newLines[start] {
		start++
	}
	oldEnd, newEnd := len(oldLines), len(newLines)
	for oldEnd > start && newEnd > start && oldLines[oldEnd-1] == newLines[newEnd-1] {
		oldEnd--
		newEnd--
	}
	var out []previewLine
	for _, l := range oldLines[start:oldEnd] {
		out = append(out, previewLine{Op: "-", Text: l})
	}
	for _, l := range newLines[start:newEnd] {
		out = append(out, previewLine{Op: "+", Text: l})
	}
	return out
}

// splitPreviewLines splits text into lines the way an editor counts them:
// CRLF and LF alike, with one trailing newline not making an empty line.
func splitPreviewLines(text string) []string {
	if text == "" {
		return nil
	}
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	text = strings.TrimSuffix(text, "\n")
	if text == "" {
		return []string{""}
	}
	return strings.Split(text, "\n")
}

// clipPreviewLine masks credentials, flattens tabs and cuts a line that is
// wider than the dialog shows to previewMaxWidth runes.
func clipPreviewLine(line string) string {
	line = audit.MaskSecrets(line, false)
	line = strings.ReplaceAll(line, "\t", "  ")
	if utf8.RuneCountInString(line) <= previewMaxWidth {
		return line
	}
	r := []rune(line)
	return string(r[:previewMaxWidth-1]) + "…"
}
