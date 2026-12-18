// Runtime program blocking: the approval layer refuses a command whose text
// names a blacklisted program, and the job monitor stops a program a script
// starts indirectly. This file holds the app side of that check and the
// audit line it writes.
package app

import (
	"context"

	"yy/internal/audit"
	"yy/internal/guard"
)

// programBlocker is the runtime check a command's job uses: given the
// executable path of a process the command starts, it returns the blocked
// program name or "".
func programBlocker() func(exePath string) string {
	return guard.ProgramBlocker()
}

// programBlockedReason is the refusal for a program the blacklist stopped; it
// matches the approval layer's wording.
func programBlockedReason(program string) string {
	return "the program " + program + " is blocked by the program blacklist"
}

// auditBlockedPrograms writes one refusal per program the runtime check
// stopped while a command ran.
func (a *app) auditBlockedPrograms(ctx context.Context, tool string, blocked []string) {
	for _, program := range blocked {
		a.auditEvent(ctx, audit.TypeFile, tool, "refused", programBlockedReason(program))
	}
}
