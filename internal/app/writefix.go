// Write self-correction (G-05): a failed write_file or edit_file gets one
// deterministic next step, and the same failure again tells the model to stop
// retrying. The correction never bypasses the approval flow, the sandbox or
// the read set: the model still has to make a new, valid call.
package app

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"sync"

	"yy/internal/sandbox"
	"yy/internal/tools"
)

// writeFails counts failed write calls of one turn per failure class, so the
// hint is given once and a repeated failure stops the retry loop.
type writeFails struct {
	mu    sync.Mutex
	count map[string]int
}

// note records one more failure for key and returns how many times it failed.
func (w *writeFails) note(key string) int {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.count == nil {
		w.count = map[string]int{}
	}
	w.count[key]++
	return w.count[key]
}

// writeFailureKey groups retries of the same failure class for one tool and
// path within a turn.
func writeFailureKey(tool, path, class string) string {
	return tool + "\x00" + path + "\x00" + class
}

// writeFix is the deterministic reading of a write failure: the class that
// groups retries and the single next step the model is given.
type writeFix struct {
	class string
	hint  string
}

// classifyWriteFailure maps a failed write_file or edit_file call to the
// reason the model can act on. It reports false for failures changing the
// call cannot fix (a disk error, an unavailable workspace), which pass
// through unchanged.
func classifyWriteFailure(tool, path string, err error) (writeFix, bool) {
	if err == nil {
		return writeFix{}, false
	}
	target := path
	if target == "" {
		target = "the target"
	}
	switch {
	case errors.Is(err, tools.ErrUnreadOverwrite):
		return writeFix{class: "unread", hint: fmt.Sprintf(
			"call read_file on %q first: a successful read marks the file safe to overwrite, then call write_file again with the complete content. Do not retry write_file before reading.", path)}, true
	case errors.Is(err, tools.ErrEditFileMissing):
		return writeFix{class: "missing", hint: fmt.Sprintf(
			"the file does not exist: call write_file with %q to create it, or check the path with read_file or rg first.", path)}, true
	case errors.Is(err, tools.ErrEditTargetFolder):
		return writeFix{class: "folder", hint: fmt.Sprintf(
			"%q is a folder: name a file inside it.", target)}, true
	case errors.Is(err, tools.ErrEditTooLarge):
		return writeFix{class: "large", hint: "the file is too large for edit_file: make a smaller targeted edit, or use bash with a script to change it."}, true
	}
	var denied *sandbox.Denied
	if errors.As(err, &denied) {
		return writeFix{class: "sandbox", hint: fmt.Sprintf(
			"the path is outside the workspace folder: use a path inside it, or tell the user to open that folder as a project (or switch Sandbox mode in Settings › Security › Sandbox) to work there. Do not retry the same path.")}, true
	}
	var protected *sandbox.Protected
	if errors.As(err, &protected) {
		return writeFix{class: "protected", hint: "yy's own data folder (~/.yy) is never writable by tools: choose a path inside the workspace."}, true
	}
	var ruled *sandbox.RuleDenied
	if errors.As(err, &ruled) {
		return writeFix{class: "rule", hint: "a path rule blocks writes here: do not retry this path; tell the user which rule refused and how to proceed."}, true
	}
	var ef *tools.EditFailure
	if errors.As(err, &ef) {
		switch ef.Kind {
		case tools.EditEmpty:
			return writeFix{class: "edit-empty", hint: fmt.Sprintf(
				"old_text was empty: call write_file with %q and the complete content to create or rewrite the file.", path)}, true
		case tools.EditNoChange:
			return writeFix{class: "edit-same", hint: "old_text and new_text are identical: change new_text, or skip this edit_file call when nothing needs to change."}, true
		case tools.EditNotFound:
			return writeFix{class: "edit-notfound", hint: fmt.Sprintf(
				"call read_file on %q, copy old_text exactly from what it returns (indentation, blank lines, punctuation), then call edit_file once with that text.", path)}, true
		case tools.EditAmbiguous:
			return writeFix{class: "edit-multi", hint: "include more surrounding lines in old_text so it matches exactly once, or set replace_all=true when every match should change."}, true
		}
	}
	return writeFix{}, false
}

// writeResult is toolText for write_file and edit_file. A failed call the
// model can correct gets one deterministic next step; the same failure again
// in the same turn tells the model to stop retrying and report to the user.
func (a *app) writeResult(ctx context.Context, tool, path, out string, err error) (string, error) {
	return a.fixResult(ctx, tool, path, out, err, classifyWriteFailure)
}

// readResult is toolText for read_file. A refusal the model cannot fix by
// retrying (a path outside the workspace, or a path rule) gets the same
// one-time next step and stop-retrying handling as a failed write, so the
// model tells the person how to move the workspace instead of reading the
// file through bash around the boundary.
func (a *app) readResult(ctx context.Context, path, out string, err error) (string, error) {
	return a.fixResult(ctx, "read_file", path, out, err, classifyReadFailure)
}

// classifyReadFailure maps a failed read_file call to the reason the model
// can act on. Other failures (a missing file, a binary type) already carry
// their own message and pass through unchanged.
func classifyReadFailure(tool, path string, err error) (writeFix, bool) {
	if err == nil {
		return writeFix{}, false
	}
	var denied *sandbox.Denied
	if errors.As(err, &denied) {
		return writeFix{class: "sandbox", hint: fmt.Sprintf(
			"%s is outside the workspace folder (%s): read a path inside it, or tell the user to open that folder as a project (or switch Sandbox mode in Settings › Security › Sandbox) to work there. Do not retry the same path and do not read it through bash around the boundary.",
			denied.Path, denied.Root)}, true
	}
	var ruled *sandbox.RuleDenied
	if errors.As(err, &ruled) {
		return writeFix{class: "rule", hint: "a path rule blocks reading here: do not retry this path; tell the user which rule refused and how to proceed."}, true
	}
	return writeFix{}, false
}

// fixResult is the shared tool-result fix-up of the file tools: a failed
// call the classifier recognises gets one deterministic next step, and the
// same failure again in the same turn tells the model to stop retrying and
// report to the user.
func (a *app) fixResult(ctx context.Context, tool, path, out string, err error, classify func(tool, path string, err error) (writeFix, bool)) (string, error) {
	text, _ := toolText(out, err)
	if err == nil {
		return text, nil
	}
	fix, ok := classify(tool, path, err)
	if !ok {
		return text, nil
	}
	rc := runFrom(ctx)
	if rc == nil {
		return text + "\nNext step: " + fix.hint, nil
	}
	n := rc.writeFails.note(writeFailureKey(tool, path, fix.class))
	if n <= 1 {
		return text + "\nNext step: " + fix.hint, nil
	}
	return text + "\nThis " + tool + " call has already failed the same way " + strconv.Itoa(n) +
		" times in this turn. Stop retrying it: tell the user what failed and wait for their direction.", nil
}
