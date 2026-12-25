// Deterministic edit_file failures: the kinds the write self-correction
// layer turns into a next step for the model.
package tools

import "errors"

// ErrEditFileMissing is returned by Edit when the target file does not exist:
// edit_file changes existing files, write_file creates them.
var ErrEditFileMissing = errors.New("file not found")

// ErrEditTargetFolder is returned by Edit when the path names a folder.
var ErrEditTargetFolder = errors.New("is a folder, not a file")

// ErrEditTooLarge is returned by Edit when the file is beyond MaxEditBytes.
var ErrEditTooLarge = errors.New("the file is too large")

// EditFailureKind names a deterministic edit_file failure the model can fix
// on its next call.
type EditFailureKind string

const (
	// EditEmpty: old_text was empty (or only control characters).
	EditEmpty EditFailureKind = "empty"
	// EditNoChange: old_text and new_text are identical.
	EditNoChange EditFailureKind = "no_change"
	// EditNotFound: old_text does not occur in the file.
	EditNotFound EditFailureKind = "not_found"
	// EditAmbiguous: old_text matches several places and replace_all is false.
	EditAmbiguous EditFailureKind = "ambiguous"
)

// EditFailure is a deterministic edit failure. Kind names the cause so the
// write self-correction layer can give the model the next step without
// matching message text; Error keeps the message the model already sees.
type EditFailure struct {
	Kind EditFailureKind
	Msg  string
}

func (e *EditFailure) Error() string { return e.Msg }
