package app

import (
	"strings"

	"yy/internal/approval"
)

// expandCommand turns a /NAME of a skill or of a custom command into the
// message the model gets: "Use the NAME skill." for a skill, the command's
// template with $ARGUMENTS filled for a custom command. It reports whether
// the line named a skill or a custom command; a line that names neither is
// not sent to the model.
func (a *app) expandCommand(text string) (string, bool) {
	fields := strings.Fields(text)
	if len(fields) == 0 || !strings.HasPrefix(fields[0], "/") {
		return text, true
	}
	name := strings.TrimPrefix(fields[0], "/")
	args := commandArg(text, fields[0])
	for _, s := range a.skillsFor(a.cur) {
		if !strings.EqualFold(s.Name, name) {
			continue
		}
		msg := "Use the " + s.Name + " skill."
		if args != "" {
			msg += "\n\n" + args
		}
		return msg, true
	}
	for _, c := range a.commandsFor(a.cur) {
		if !strings.EqualFold(c.Name, name) {
			continue
		}
		if out := c.Expand(args); out != "" {
			return out, true
		}
		return text, true
	}
	return text, false
}

// commandArg is what follows the command word, with the spaces between kept
// so a chat name can hold them.
func commandArg(text, word string) string {
	rest := strings.TrimPrefix(text, word)
	return strings.TrimSpace(rest)
}

// unsafeOn reports whether the session-only unsafe mode is on.
func (a *app) unsafeOn() bool {
	return a.mode() == approval.Unsafe
}
