// The app side of the audit trail: a small helper that appends one event and
// logs a failure instead of failing the tool call or the turn.
package app

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"yy/internal/audit"
	"yy/internal/hooks"
	"yy/internal/trace"
	"yy/internal/yyhome"
)

// hookedEvents lists the hook event names a config enables.
func hookedEvents(c hooks.Config) []string {
	return hookEventNames(
		namedHook("on_session_start", c.OnSessionStart),
		namedHook("pre_bash", c.PreBash),
		namedHook("pre_tool", c.PreTool),
		namedHook("post_tool", c.PostTool),
		namedHook("post_bash", c.PostBash),
		namedHook("pre_compact", c.PreCompact),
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
	tid := ""
	if tr := trace.From(ctx); tr != nil {
		tid = tr.ID()
	}
	appendAudit(sid, tid, typ, tool, action, detail)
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
	appendAudit(sid, "", typ, tool, action, detail)
}

// auditEventFor appends one event with the session taken from ctx; it is the
// form code without an app (a skill script runner) uses.
func auditEventFor(ctx context.Context, typ, tool, action, detail string) {
	sid := ""
	if rc := runFrom(ctx); rc != nil {
		sid = rc.sessionID
	}
	tid := ""
	if tr := trace.From(ctx); tr != nil {
		tid = tr.ID()
	}
	appendAudit(sid, tid, typ, tool, action, detail)
}

// appendAudit writes one entry and logs a failure instead of failing the
// tool call or the turn.
func appendAudit(sid, traceID, typ, tool, action, detail string) {
	err := audit.Append(audit.Entry{
		Time:    time.Now(),
		Type:    typ,
		Session: sid,
		TraceID: traceID,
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
		audit.Logf("audit check failed after %d entries: %v", n, err)
		return err
	}
	return nil
}

// auditProblemText names an audit check failure for the person: an
// unreachable trail (permissions, another program holding it) is not the same
// as a chain that does not verify.
func auditProblemText(err error) (title, prefix string) {
	if errors.Is(err, audit.ErrUnavailable) {
		return tr("Audit log unavailable", "审计日志暂不可用"),
			tr("The audit log could not be reached: ", "无法访问审计日志：")
	}
	return tr("Audit log problem", "审计日志异常"),
		tr("The audit log failed its integrity check: ", "审计日志完整性校验失败：")
}

// reportAuditBreak tells the person at startup when the audit trail does not
// verify, so a broken chain is never silent.
func (a *app) reportAuditBreak() {
	err := auditSelfCheck()
	if err == nil {
		return
	}
	title, prefix := auditProblemText(err)
	msg := prefix + err.Error()
	a.toast(msg)
	a.raiseNotice(notice{ID: noticeAudit, Title: title, Body: truncateNotice(msg)}, a.showWindow)
}

// auditItem is one recent audit entry as the security page shows it: the
// time and the tool on the first line, what happened on the second.
type auditItem struct {
	Time   string
	Tool   string
	Detail string
}

// auditRecentItems gives the recent audit entries, newest first.
func auditRecentItems(n int) []auditItem {
	entries := audit.Recent(n)
	out := make([]auditItem, 0, len(entries))
	for i := len(entries) - 1; i >= 0; i-- {
		e := entries[i]
		it := auditItem{Time: e.Time.Local().Format("15:04:05"), Tool: e.Tool}
		if it.Tool == "" {
			it.Tool = e.Type
		}
		var parts []string
		if e.Action != "" {
			parts = append(parts, e.Action)
		}
		if e.Detail != "" {
			parts = append(parts, e.Detail)
		}
		it.Detail = strings.Join(parts, " · ")
		out = append(out, it)
	}
	return out
}

var _ = os.Getenv
