// Remote usage: yy_usage aggregates the real token, cost and elapsed use of
// the chats in the remote workspace from their meta.json. It reads nothing
// else, writes nothing and never returns endpoints, keys, accounts or model
// configuration text.
package app

import (
	"context"
	"errors"
	"math"
	"strings"
	"time"

	"yy/internal/mcp"
	"yy/internal/remote"
	"yy/internal/session"
)

// remoteUsageTimeout bounds one aggregate: the tool answers an explicit
// error instead of holding the phone's request open.
const remoteUsageTimeout = 5 * time.Second

// remoteUsageMaxSessions and remoteUsageMaxRangeDays are the scan limits
// shared with the protocol constants.
const (
	remoteUsageMaxSessions  = remote.UsageMaxSessions
	remoteUsageMaxRangeDays = remote.UsageMaxRangeDays
)

// Usage aggregates the real token, cost and elapsed use of the chats in the
// remote workspace (or of one chat when sessionID is not empty). Side chats
// and chats outside the remote workspace are not counted. Chats older than
// remote.UsageMaxRangeDays and beyond remote.UsageMaxSessions are left out
// and flagged as truncated.
func (h *appRemoteHost) Usage(ctx context.Context, sessionID string) (remote.UsageResult, error) {
	sessionID = strings.TrimSpace(sessionID)
	a := h.a
	var root, ws string
	a.onUI(func() {
		root = a.sessionRoot()
		ws = a.remoteWorkspaceRoot(a.cfgCopy())
	})
	if root == "" || ws == "" {
		return remote.UsageResult{}, errors.New("usage failed")
	}
	ctx, cancel := context.WithTimeout(ctx, remoteUsageTimeout)
	defer cancel()
	if err := ctx.Err(); err != nil {
		return remote.UsageResult{}, usageError(err)
	}
	infos, err := session.List(root)
	if err != nil {
		return remote.UsageResult{}, errors.New("usage failed")
	}
	cutoff := time.Now().AddDate(0, 0, -remoteUsageMaxRangeDays)
	res := remote.UsageResult{CostKnown: true}
	considered := 0
	found := sessionID == ""
	for _, info := range infos {
		if err := ctx.Err(); err != nil {
			return remote.UsageResult{}, usageError(err)
		}
		m := info.Meta
		if m.Side || !mcp.SessionInWorkspace(info.ID, m, ws) {
			continue
		}
		if sessionID != "" && info.ID != sessionID {
			continue
		}
		found = true
		if sessionID == "" {
			updated := m.UpdatedAt
			if updated.IsZero() {
				updated = m.CreatedAt
			}
			if !updated.IsZero() && updated.Before(cutoff) {
				res.Truncated = true
				continue
			}
			if considered >= remoteUsageMaxSessions {
				res.Truncated = true
				break
			}
			considered++
		}
		if m.InputTokens == 0 && m.OutputTokens == 0 && m.CachedTokens == 0 && m.ReasoningTokens == 0 {
			continue
		}
		res.Sessions++
		res.Turns += m.Turn
		res.InputTokens += m.InputTokens
		res.OutputTokens += m.OutputTokens
		res.CachedTokens += m.CachedTokens
		res.ReasoningTokens += m.ReasoningTokens
		cost := m.CostMicros
		if cost == 0 && m.CostKnown && m.CostUSD > 0 {
			cost = int64(math.Round(m.CostUSD * 1e6))
		}
		if m.CostKnown {
			res.CostMicros += cost
		} else {
			res.CostKnown = false
		}
		if m.ElapsedSeconds > 0 {
			res.ElapsedMS += int64(math.Round(m.ElapsedSeconds * 1000))
		}
	}
	if !found {
		return remote.UsageResult{}, errors.New("chat not found")
	}
	return res, nil
}

// usageError maps a canceled or timed-out aggregate to a short message that
// never carries a desktop path.
func usageError(err error) error {
	switch {
	case errors.Is(err, context.DeadlineExceeded):
		return errors.New("usage timed out")
	case errors.Is(err, context.Canceled):
		return errors.New("usage canceled")
	default:
		return errors.New("usage failed")
	}
}
