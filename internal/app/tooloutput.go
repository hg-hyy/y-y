package app

import (
	"context"
	"fmt"

	"yy/internal/tools"
)

// runSSH runs the ssh tool: the model sees the output capped at the same
// limit as before, and a longer output is saved whole under the chat's
// outputs folder with its path in the result.
func (a *app) runSSH(ctx context.Context, in tools.SSHInput) (string, error) {
	full, err := tools.RunSSHOutput(ctx, in)
	if err != nil {
		return toolText("", err)
	}
	out := tools.TruncateMiddle(full, tools.DefaultOutputMaxChars)
	return a.saveLongOutput(ctx, "ssh", full, out, tools.DefaultOutputMaxChars), nil
}

// saveLongOutput appends the saved file's path to a capped tool result when
// the complete output is longer than max characters. The model sees the
// capped view; the complete output is kept under the chat's outputs folder so
// the person (or a later read) can get the omitted middle.
func (a *app) saveLongOutput(ctx context.Context, kind, full, out string, max int) string {
	if len([]rune(full)) <= max {
		return out
	}
	if path, note := a.saveOutputFile(ctx, kind, full); path != "" {
		return out + fmt.Sprintf("\n[full output saved to %s]%s", path, note)
	}
	return out
}
