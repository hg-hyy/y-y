// The app side of the audit trail: a small helper that appends one event and
// logs a failure instead of failing the tool call or the turn.
package app

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"yy/internal/audit"
	"yy/internal/hooks"
	"yy/internal/yyhome"
)

// hookedEvents lists the hook event names a config enables.
func hookedEvents(c hooks.Config) []string {
	return hookEventNames(
		namedHook("on_session_start", c.OnSessionStart),
		namedHook("pre_bash", c.PreBash),
		namedHook("post_bash", c.PostBash),
		namedHook("post_turn", c.PostTurn),
	)
}

func namedHook(name, cmd string) string {
	if strings.TrimSpace(cmd) == "" {
		return ""
	}
	return name
}

// auditEvent appends one event to audit.jsonl. The session id comes from the
// run context, so a call from a tool goroutine never touches window state.
func (a *app) auditEvent(ctx context.Context, typ, tool, action, detail string) {
	sid := ""
	if rc := runFrom(ctx); rc != nil {
		sid = rc.sessionID
	}
	a.auditWithSession(sid, typ, tool, action, detail)
}

// auditCurrent appends one event for the chat on show; call it on the main
// thread only.
func (a *app) auditCurrent(typ, tool, action, detail string) {
	sid := ""
	if a.cur != nil {
		sid = a.cur.sid
	}
	a.auditWithSession(sid, typ, tool, action, detail)
}

func (a *app) auditWithSession(sid, typ, tool, action, detail string) {
	err := audit.Append(audit.Entry{
		Time:    time.Now(),
		Type:    typ,
		Session: sid,
		Tool:    tool,
		Action:  action,
		Detail:  detail,
	})
	if err != nil {
		audit.Logf("%v", err)
	}
}

// auditHookLine describes the enabled hooks by event name (never their
// commands, which may contain secrets).
func auditHookLine(events []string) string {
	return "hooks enabled: " + strings.Join(events, ", ")
}

// hookEventNames lists the hook events a config turns on.
func hookEventNames(names ...string) []string {
	var out []string
	for _, n := range names {
		if strings.TrimSpace(n) != "" {
			out = append(out, strings.TrimSpace(n))
		}
	}
	return out
}

// exportAuditLog copies audit.jsonl into the exports folder and returns the
// destination path.
func exportAuditLog() (string, error) {
	dir, err := yyhome.ResolveDir("exports")
	if err != nil {
		return "", err
	}
	dst := filepath.Join(dir, fmt.Sprintf("audit-%s.jsonl", time.Now().Format("20060102-150405")))
	if err := audit.Export(dst); err != nil {
		return "", err
	}
	return dst, nil
}

// auditSelfCheck verifies the audit chain at startup and before export; a
// break is logged and returned, never swallowed.
func auditSelfCheck() error {
	n, err := audit.Verify()
	if err != nil {
		audit.Logf("integrity check failed after %d entries: %v", n, err)
		return err
	}
	return nil
}

// reportAuditBreak tells the person at startup when the audit trail does not
// verify, so a broken chain is never silent.
func (a *app) reportAuditBreak() {
	err := auditSelfCheck()
	if err == nil {
		return
	}
	msg := tr("The audit log failed its integrity check: ", "审计日志完整性校验失败：") + err.Error()
	a.toast(msg)
	a.raiseNotice(notice{ID: noticeAudit, Title: tr("Audit log problem", "审计日志异常"), Body: truncateNotice(msg)}, a.showWindow)
}

// auditRecentTexts gives the recent audit entries as display lines for the
// security page: time, type, tool and action summary.
func auditRecentTexts(n int) []string {
	entries := audit.Recent(n)
	out := make([]string, 0, len(entries))
	for i := len(entries) - 1; i >= 0; i-- {
		e := entries[i]
		line := e.Time.Format("15:04:05") + " · " + e.Type
		if e.Tool != "" {
			line += " · " + e.Tool
		}
		if e.Action != "" {
			line += " · " + e.Action
		}
		if e.Detail != "" {
			line += " · " + e.Detail
		}
		out = append(out, line)
	}
	return out
}

var _ = os.Getenv
