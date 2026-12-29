package main

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"yy/internal/remoteclient"
)

// usageTimeout and wsTimeout bound one remote settings read so a slow desktop
// answers a short error instead of leaving the pane loading forever.
const (
	usageTimeout = 15 * time.Second
	wsTimeout    = 15 * time.Second
)

// resetUsage drops the usage summary and invalidates requests in flight.
func (a *app) resetUsage() {
	a.usageSeq++
	a.usage.Set(nil)
	a.usageErr.Set("")
}

// scheduleUsage asks the desktop for the remote workspace usage summary when
// it offers yy_usage; an older desktop keeps the pane's fallback text.
func (a *app) scheduleUsage() {
	c := a.client()
	if c == nil || !a.hasTool("yy_usage") {
		return
	}
	a.usageSeq++
	seq := a.usageSeq
	a.usageErr.Set("")
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), usageTimeout)
		defer cancel()
		res, err := c.Usage(ctx, "")
		a.post(func() {
			if seq != a.usageSeq || a.client() != c {
				return
			}
			if err != nil {
				a.usage.Set(nil)
				a.usageErr.Set("读取用量失败：" + err.Error())
				return
			}
			a.usageErr.Set("")
			a.usage.Set(&res)
		})
	}()
}

// resetWS drops the read-only workspace view and invalidates requests in
// flight.
func (a *app) resetWS() {
	a.wsSeq++
	a.wsGit.Set(nil)
	a.wsTree.Set(nil)
	a.wsErr.Set("")
}

// scheduleWS asks the desktop for the read-only git summary and top-level
// tree when it offers yy_ws_git / yy_ws_tree; an older desktop keeps the
// pane's read-only note.
func (a *app) scheduleWS() {
	c := a.client()
	if c == nil {
		return
	}
	wantGit := a.hasTool("yy_ws_git")
	wantTree := a.hasTool("yy_ws_tree")
	if !wantGit && !wantTree {
		return
	}
	a.wsSeq++
	seq := a.wsSeq
	a.wsErr.Set("")
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), wsTimeout)
		defer cancel()
		var git *remoteclient.WSGitResult
		var tree *remoteclient.WSTreeResult
		var errMsg string
		if wantGit {
			if g, err := c.WSGit(ctx); err != nil {
				errMsg = err.Error()
			} else {
				git = &g
			}
		}
		if wantTree {
			if t, err := c.WSTree(ctx, "", 1); err != nil {
				if errMsg == "" {
					errMsg = err.Error()
				}
			} else {
				tree = &t
			}
		}
		a.post(func() {
			if seq != a.wsSeq || a.client() != c {
				return
			}
			a.wsGit.Set(git)
			a.wsTree.Set(tree)
			a.wsErr.Set(errMsg)
		})
	}()
}

// formatCount writes a non-negative integer with a comma every three digits:
// 1234567 -> 1,234,567.
func formatCount(n int64) string {
	if n < 0 {
		n = 0
	}
	s := strconv.FormatInt(n, 10)
	if len(s) <= 3 {
		return s
	}
	var b strings.Builder
	pre := len(s) % 3
	if pre > 0 {
		b.WriteString(s[:pre])
	}
	for i := pre; i < len(s); i += 3 {
		if b.Len() > 0 {
			b.WriteByte(',')
		}
		b.WriteString(s[i : i+3])
	}
	return b.String()
}

// formatUsageCost formats micro-dollars the same way as the desktop usage
// page: four decimals below one cent, two decimals otherwise.
func formatUsageCost(micros int64) string {
	if micros < 0 {
		micros = 0
	}
	usd := float64(micros) / 1e6
	if usd > 0 && usd < 0.01 {
		return fmt.Sprintf("$%.4f", usd)
	}
	return fmt.Sprintf("$%.2f", usd)
}

// formatUsageElapsed formats a duration in ms: 12s, 1m 05s, 1h 05m.
func formatUsageElapsed(ms int64) string {
	if ms < 0 {
		ms = 0
	}
	sec := (ms + 500) / 1000
	if sec < 60 {
		return strconv.FormatInt(sec, 10) + "s"
	}
	min := sec / 60
	rem := sec % 60
	if min < 60 {
		return fmt.Sprintf("%dm %02ds", min, rem)
	}
	return fmt.Sprintf("%dh %02dm", min/60, min%60)
}

// usageHasData reports whether a usage answer holds any real use.
func usageHasData(u *remoteclient.UsageResult) bool {
	if u == nil {
		return false
	}
	return u.Sessions > 0 || u.Turns > 0 || u.InputTokens > 0 || u.OutputTokens > 0 ||
		u.CachedTokens > 0 || u.ReasoningTokens > 0
}

// usageCostText names a cost without inventing a total: a mixed answer marks
// the unpriced part as 部分未知 and an all-unpriced one says 费用未知.
func usageCostText(u *remoteclient.UsageResult) string {
	if u == nil {
		return ""
	}
	if u.CostKnown {
		return formatUsageCost(u.CostMicros)
	}
	if u.CostMicros > 0 {
		return formatUsageCost(u.CostMicros) + " + 部分未知"
	}
	return "费用未知"
}

// usageRows builds the label/value rows of the usage summary.
func usageRows(u *remoteclient.UsageResult) [][2]string {
	if !usageHasData(u) {
		return nil
	}
	rows := [][2]string{
		{"总 Token", formatCount(u.InputTokens + u.OutputTokens)},
		{"输入 / 输出", formatCount(u.InputTokens) + " / " + formatCount(u.OutputTokens)},
	}
	if u.ReasoningTokens > 0 {
		rows = append(rows, [2]string{"缓存 / 推理", formatCount(u.CachedTokens) + " / " + formatCount(u.ReasoningTokens)})
	} else {
		rows = append(rows, [2]string{"缓存", formatCount(u.CachedTokens)})
	}
	rows = append(rows,
		[2]string{"费用", usageCostText(u)},
		[2]string{"会话 / 回合", formatCount(int64(u.Sessions)) + " 个会话 · " + formatCount(int64(u.Turns)) + " 轮"},
	)
	if u.ElapsedMS > 0 {
		rows = append(rows, [2]string{"耗时", formatUsageElapsed(u.ElapsedMS)})
	}
	return rows
}

// wsGitLines builds the label/value rows of the read-only git summary.
func wsGitLines(g *remoteclient.WSGitResult) [][2]string {
	if g == nil || !g.IsRepo {
		return nil
	}
	branch := g.Branch
	if branch == "" {
		branch = "—"
	}
	if g.Detached {
		branch = "分离 HEAD"
	}
	status := "工作区干净"
	if g.Dirty > 0 {
		status = strconv.Itoa(g.Dirty) + " 个未提交改动"
	}
	rows := [][2]string{{"分支", branch}, {"状态", status}}
	if g.Upstream {
		rows = append(rows, [2]string{"同步", "领先 " + strconv.Itoa(g.Ahead) + " · 落后 " + strconv.Itoa(g.Behind)})
	}
	if g.Commit != "" {
		commit := g.Commit
		if g.Subject != "" {
			commit += " · " + g.Subject
		}
		if len(g.At) >= 10 {
			commit += " · " + g.At[:10]
		}
		rows = append(rows, [2]string{"最近提交", commit})
	}
	return rows
}

// wsTreeNames lists the top-level entry names of the read-only tree, with a
// trailing slash for folders and at most max items.
func wsTreeNames(entries []remoteclient.WSTreeEntry, max int) []string {
	var out []string
	for _, e := range entries {
		if max > 0 && len(out) >= max {
			break
		}
		name := e.Path
		if e.Dir {
			name += "/"
		}
		out = append(out, name)
	}
	return out
}
