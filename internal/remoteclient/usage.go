package remoteclient

import (
	"context"
	"encoding/json"
	"strings"
)

// UsageResult is what Usage returns: real aggregated token, cost and elapsed
// use of the chats in the remote workspace (or of one chat). CostKnown is
// false when any counted chat used a model without a price; CostMicros then
// adds only the priced chats.
type UsageResult struct {
	Sessions        int
	Turns           int
	InputTokens     int64
	OutputTokens    int64
	CachedTokens    int64
	ReasoningTokens int64
	CostMicros      int64
	CostKnown       bool
	ElapsedMS       int64
	Truncated       bool
}

// Usage asks the desktop for the real usage aggregate of the remote
// workspace (or of sessionID when not empty). An older desktop that does
// not offer yy_usage answers an error and the caller keeps its fallback text.
func (c *Client) Usage(ctx context.Context, sessionID string) (UsageResult, error) {
	args := map[string]any{}
	if sessionID != "" {
		args["session_id"] = sessionID
	}
	text, err := c.Call(ctx, "yy_usage", args)
	if err != nil {
		return UsageResult{}, err
	}
	return ParseUsage(text), nil
}

// ParseUsage reads yy_usage's JSON answer. A malformed or empty answer
// yields the zero result (no chats) so the settings page shows its empty
// state instead of failing; negative counts are clamped to zero.
func ParseUsage(text string) UsageResult {
	text = strings.TrimSpace(text)
	if text == "" {
		return UsageResult{}
	}
	var raw struct {
		Sessions        int   `json:"sessions"`
		Turns           int   `json:"turns"`
		InputTokens     int64 `json:"input_tokens"`
		OutputTokens    int64 `json:"output_tokens"`
		CachedTokens    int64 `json:"cached_tokens"`
		ReasoningTokens int64 `json:"reasoning_tokens"`
		CostMicros      int64 `json:"cost_micros"`
		CostKnown       bool  `json:"cost_known"`
		ElapsedMS       int64 `json:"elapsed_ms"`
		Truncated       bool  `json:"truncated"`
	}
	if err := json.Unmarshal([]byte(text), &raw); err != nil {
		return UsageResult{}
	}
	clamp := func(n int64) int64 {
		if n < 0 {
			return 0
		}
		return n
	}
	out := UsageResult{
		Sessions:        raw.Sessions,
		Turns:           raw.Turns,
		InputTokens:     clamp(raw.InputTokens),
		OutputTokens:    clamp(raw.OutputTokens),
		CachedTokens:    clamp(raw.CachedTokens),
		ReasoningTokens: clamp(raw.ReasoningTokens),
		CostMicros:      clamp(raw.CostMicros),
		CostKnown:       raw.CostKnown,
		ElapsedMS:       clamp(raw.ElapsedMS),
		Truncated:       raw.Truncated,
	}
	if out.Sessions < 0 {
		out.Sessions = 0
	}
	if out.Turns < 0 {
		out.Turns = 0
	}
	return out
}
