package app

import (
	"context"
	"strings"

	"yy/internal/remote"
	"yy/internal/session"
	"yy/internal/transcript"
)

// Sessions lists the desktop chats a paired phone may see: every open chat
// except side chats, in the same order and with the same fields as
// yy_list_sessions (which reads the session folders). Each row's preview and
// failed-turn count come from session.RowOf, the shared assembly the MCP
// tool also uses, so the two paths cannot drift apart.
func (h *appRemoteHost) Sessions(context.Context) ([]remote.SessionInfo, error) {
	a := h.a
	var out []remote.SessionInfo
	a.onUI(func() {
		for _, c := range a.convs.Peek() {
			if c == nil || c.side || c.sid == "" {
				continue
			}
			info := remote.SessionInfo{ID: c.sid, Title: c.title.Peek()}
			dir, err := transcript.SessionDir(c.sid)
			if err == nil {
				meta, _ := session.Read(dir)
				row := session.RowOf(session.Info{ID: c.sid, Dir: dir, Meta: meta})
				if strings.TrimSpace(info.Title) == "" {
					info.Title = meta.Title
				}
				updated := meta.UpdatedAt
				if updated.IsZero() {
					updated = meta.CreatedAt
				}
				if !updated.IsZero() {
					info.Updated = updated.Format("2006-01-02 15:04")
				}
				info.Turns = meta.Turn
				info.Preview = row.Preview
				info.FailedTurns = row.FailedTurns
			}
			out = append(out, info)
		}
	})
	return out, nil
}
