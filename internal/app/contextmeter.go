package app

import (
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"strings"
	"sync"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/microsoft/agent-framework-go/message"
	"github.com/microsoft/agent-framework-go/tool"

	"yy/internal/applog"
	"yy/internal/compact"
	"yy/internal/transcript"
	"yy/internal/ui/kit"
)

// contextColors are the colors of the meter's parts, in the order the parts
// are listed: system prompt, tools, messages, MCP, skills.
var contextColors = []style.Color{
	style.Hex("#6366F1"),
	style.Hex("#22C55E"),
	style.Hex("#F59E0B"),
	style.Hex("#A855F7"),
	style.Hex("#EC4899"),
}

// contextPart is one slice of the context meter: what it is and how many
// tokens it takes.
type contextPart struct {
	// Key names the part for the drill-down under the legend.
	Key    string
	Name   string
	Tokens int64
	Color  style.Color
}

// contextUsage is how full the current chat's context is and what fills it:
// the window it is measured against, the tokens used, and the parts of the
// model's input.
type contextUsage struct {
	Window int
	// WindowDefault is true when the window is yy's fallback rather than the
	// model's own from the price table.
	WindowDefault bool
	// Custom is true when the window is the person's override rather than
	// the model table's.
	Custom bool
	Model  string
	Used   int64
	// Estimated is true when no service count exists yet and Used is the
	// estimate from the text.
	Estimated bool
	Parts     []contextPart
}

// Percent is how much of the window is used, 0-100.
func (u contextUsage) Percent() float64 {
	if u.Window <= 0 {
		return 0
	}
	return float64(u.Used) / float64(u.Window) * 100
}

// Share is a part's share of the window in percent.
func (p contextPart) Share(window int) float64 {
	if window <= 0 {
		return 0
	}
	return float64(p.Tokens) / float64(window) * 100
}

// contextWindow is the window the meter measures against: the configured
// override, the model's own from the price table, else the fallback 128K.
func (a *app) contextWindow() (window int, fallback bool) {
	if md := a.chatModel(a.cur); md != nil {
		if w := md.getWindow(); w > 0 {
			return w, false
		}
	}
	return compact.DefaultWindowTokens, true
}

// equalContextUsage reports whether two measurements show the same numbers,
// so the meter's memo only wakes its bindings when something changed.
func equalContextUsage(a, b contextUsage) bool {
	if a.Window != b.Window || a.WindowDefault != b.WindowDefault || a.Custom != b.Custom || a.Model != b.Model ||
		a.Used != b.Used || a.Estimated != b.Estimated || len(a.Parts) != len(b.Parts) {
		return false
	}
	for i := range a.Parts {
		if a.Parts[i].Key != b.Parts[i].Key || a.Parts[i].Name != b.Parts[i].Name || a.Parts[i].Tokens != b.Parts[i].Tokens {
			return false
		}
	}
	return true
}

// The tool schemas' token estimate is remembered per tool set: building
// every tool to measure its schema is too slow to repeat as text streams in.
var (
	toolTokenMu    sync.Mutex
	toolTokenCache = map[string]int64{}
)

// toolTokens estimates the tool schemas' share of the request.
func (a *app) toolTokens() int64 {
	key := strings.Join(a.toolNames(), ",")
	toolTokenMu.Lock()
	n, ok := toolTokenCache[key]
	toolTokenMu.Unlock()
	if ok {
		return n
	}
	n = 0
	for _, tl := range a.tools() {
		n += toolSchemaTokens(tl)
	}
	toolTokenMu.Lock()
	toolTokenCache[key] = n
	toolTokenMu.Unlock()
	return n
}

// contextUsage measures the chat on show. It reads the signals that change
// as chats switch and runs start and end, so the meter follows them; it
// leaves the clock alone, as every read of it recomputes the estimate.
func (a *app) contextUsage() contextUsage {
	_ = a.active.Get()
	_ = a.turns.Get()
	_ = a.busy.Get()
	_ = a.ctxRev.Get()
	if a.modelName != nil {
		_ = a.modelName.Get()
	}
	if a.ctxWin != nil {
		// The chosen context size changes the window the meter divides by.
		_ = a.ctxWin.Get()
	}
	window, fallback := a.contextWindow()
	cfg := a.chatConfig(a.cur)
	u := contextUsage{Window: window, WindowDefault: fallback, Custom: cfg.ContextWindow > 0, Model: cfg.Model}
	var store *transcript.Store
	if a.cur != nil {
		store = a.cur.store
	}
	path := ""
	var items []*message.Message
	if store != nil {
		path = store.Path()
		items = store.ItemsCopy()
	}
	// The system prompt: the runtime instructions plus the AGENTS.md files
	// the context block carries.
	sys := int64(textTokens(a.instructions(path)))
	// The tool schemas: yy's own tools, descriptions and JSON schemas.
	toolTokens := a.toolTokens()
	// The skills index and the MCP note live in the context block inside
	// the first user message.
	ctx := ""
	if len(items) > 0 {
		ctx = contextMessageText(items)
	} else if a.cur != nil {
		ctx = a.contextBlock(a.cur)
	}
	skills := blockTokens(ctx, "<skills>", "</skills>")
	mcp := blockTokens(ctx, "<mcp>", "</mcp>")
	sys += blockTokens(ctx, "<user_instructions", "</user_instructions>")
	sys += blockTokens(ctx, "<project_instructions", "</project_instructions>")
	var msgs int64
	if len(items) > 0 {
		if store != nil {
			msgs = store.EstimateTokens() - skills - mcp
		} else {
			msgs = transcript.EstimateTokens(items) - skills - mcp
		}
		if msgs < 0 {
			msgs = 0
		}
	}
	var used int64
	if store != nil {
		if m := store.MetaCopy(); m.LastContextTokens > 0 {
			used = m.LastContextTokens
		}
	}
	parts := []contextPart{
		{Key: ctxDetailSystem, Name: tr("System prompt", "系统提示词"), Tokens: sys, Color: contextColors[0]},
		{Key: ctxDetailTools, Name: tr("Tools", "工具"), Tokens: toolTokens, Color: contextColors[1]},
		{Key: ctxDetailMessages, Name: tr("Messages", "消息"), Tokens: msgs, Color: contextColors[2]},
		{Key: ctxDetailMCP, Name: tr("Connectors & MCP", "连接器与 MCP"), Tokens: mcp, Color: contextColors[3]},
		{Key: ctxDetailSkills, Name: tr("Skills", "技能"), Tokens: skills, Color: contextColors[4]},
	}
	sum := sys + toolTokens + msgs + mcp + skills
	if used <= 0 {
		used = sum
		u.Estimated = true
	}
	// The service counts system, tools and messages with its own tokenizer:
	// scale the estimated parts so they add up to its count.
	if sum > 0 && used != sum {
		scaleParts(parts, used)
	}
	u.Used = used
	u.Parts = parts
	return u
}

// scaleParts scales the parts so they add up to total, giving the rounding
// remainder to the largest part.
func scaleParts(parts []contextPart, total int64) {
	var sum int64
	for _, p := range parts {
		sum += p.Tokens
	}
	if sum <= 0 {
		return
	}
	var scaled int64
	big := 0
	for i := range parts {
		parts[i].Tokens = int64(math.Round(float64(parts[i].Tokens) * float64(total) / float64(sum)))
		scaled += parts[i].Tokens
		if parts[i].Tokens > parts[big].Tokens {
			big = i
		}
	}
	if d := total - scaled; d != 0 {
		parts[big].Tokens += d
		if parts[big].Tokens < 0 {
			parts[big].Tokens = 0
		}
	}
}

// textTokens estimates a text's tokens the way the transcript store does: CJK
// characters count about one token each and other text about four characters
// to a token, so Chinese history is not undercounted fourfold.
func textTokens(s string) int {
	if s == "" {
		return 0
	}
	n := int(transcript.EstimateTextTokens(s))
	if n == 0 {
		n = 1
	}
	return n
}

// toolSchemaTokens estimates one tool's share of the request: its name, its
// description and its JSON schema, with the same CJK-aware estimate.
func toolSchemaTokens(tl tool.Tool) int64 {
	text := tl.Name() + " " + tl.Description()
	if st, ok := tl.(tool.SchemaTool); ok {
		if data, err := json.Marshal(st.Schema()); err == nil {
			text += string(data)
		}
	}
	return transcript.EstimateTextTokens(text)
}

// contextMessageText is the <context> block in the transcript's first user
// message, "" when there is none.
func contextMessageText(items []*message.Message) string {
	for _, m := range items {
		if m == nil || m.Role != message.RoleUser {
			continue
		}
		for _, c := range m.Contents {
			t, ok := c.(*message.TextContent)
			if !ok || t == nil || !strings.Contains(t.Text, "<context>") {
				continue
			}
			if i := strings.Index(t.Text, "</context>"); i >= 0 {
				return t.Text[:i+len("</context>")]
			}
			return t.Text
		}
	}
	return ""
}

// blockTokens estimates the tokens of the block from open to close, zero
// when the block is not there.
func blockTokens(text, open, close string) int64 {
	i := strings.Index(text, open)
	if i < 0 {
		return 0
	}
	j := strings.Index(text[i:], close)
	if j < 0 {
		return 0
	}
	return int64(textTokens(text[i : i+j+len(close)]))
}

// fmtTokens formats a token count as the meter and the usage pages show
// it: 999, 8.4K, 43K, 500K, 1.05M.
func fmtTokens(n int64) string { return kit.FormatTokens(n) }

// contextToneColor is the meter's band color: accent under 60%, warning up
// to 85%, danger above.
func contextToneColor(percent float64) style.Color {
	switch kit.ContextTone(percent) {
	case kit.ContextDanger:
		return fgDanger
	case kit.ContextWarn:
		return kit.FgWarning
	default:
		return fgAccent
	}
}

// fmtPercent formats a share of the window as the legend shows it: at most
// one decimal, 3% rather than 3.0%, and <0.1% for a sliver.
func fmtPercent(p float64) string {
	switch {
	case p <= 0:
		return "0%"
	case p < 0.05:
		return "<0.1%"
	}
	return strconv.FormatFloat(math.Round(p*10)/10, 'f', -1, 64) + "%"
}

// fmtWindow formats a context window as the panel's footer shows it: 128K,
// 200K, 1M.
func fmtWindow(n int) string {
	if n >= 1_000_000 {
		v := float64(n) / 1e6
		if v == math.Trunc(v) {
			return fmt.Sprintf("%.0fM", v)
		}
		return fmt.Sprintf("%.1fM", v)
	}
	v := float64(n) / 1e3
	if v == math.Trunc(v) {
		return fmt.Sprintf("%.0fK", v)
	}
	return fmt.Sprintf("%.1fK", v)
}

// compactionForm is the auto-compact switch and threshold the context panel
// and the settings dialog both edit.
type compactionForm struct {
	on  bool
	pct int
}

// bumpContext wakes the usage memo after the transcript's token count
// changed outside a chat switch or a turn's start and end, as compaction
// does while the run that triggered it is still in flight.
func (a *app) bumpContext() {
	a.ctxRev.Set(a.ctxRev.Peek() + 1)
}

// contextMeter is the strip at the bottom of the composer: how much of the
// context window the chat uses, opening the context panel when clicked.
func (a *app) contextMeter() {
	anchor := ui.ButtonBase().Label(tr("Context usage", "上下文用量")).Tooltip(tr("Context usage", "上下文用量")).
		OnClick(a.toggleContextPanel).
		Style(style.Padding(3, 7), style.Gap(6), style.Radius(8), style.Cursor(style.CursorPointer), style.Align(style.Center),
			style.Hover(style.Background(bgFieldHover))).
		Children(func() {
			ui.Row().Style(style.Width(44), style.Height(4), style.Radius(2), style.Background(fgLine), style.Overflow(style.Clip)).Children(func() {
				ui.Box().Style(style.Height(4), style.Radius(2),
					style.Background(func() style.Color {
						return contextToneColor(a.ctxUsage.Get().Percent())
					}),
					style.Width(func() float32 {
						p := a.ctxUsage.Get().Percent()
						if p > 100 {
							p = 100
						}
						if p < 0 {
							p = 0
						}
						return float32(p) / 100 * 44
					}))
			})
			ui.Text(func() string {
				u := a.ctxUsage.Get()
				return fmt.Sprintf(tr("Context %s / %s · %.0f%%", "上下文 %s / %s · %.0f%%"), fmtTokens(u.Used), fmtWindow(u.Window), math.Round(u.Percent()))
			}).Style(style.FontSize(11), style.TextColor(fgMuted), style.MaxLines(1))
		})
	a.contextPanel(anchor)
}

// toggleContextPanel opens or closes the context panel, seeding its
// auto-compact controls from the config.
func (a *app) toggleContextPanel() {
	if a.ctxOpen.Peek() {
		a.ctxOpen.Set(false)
		return
	}
	a.ctxDetail.Set("")
	a.syncCompactForm()
	a.ctxOpen.Set(true)
}

// syncCompactForm seeds the auto-compact, context size and reasoning effort
// controls from the config.
func (a *app) syncCompactForm() {
	a.fCompactOn.Set(a.cfg.Compaction.enabled())
	a.fCompactPct.Set(float64(a.cfg.Compaction.threshold()))
	a.syncContextStop()
	a.fEffort.Set(a.cfg.ReasoningEffort)
}

// applyCompaction turns automatic compaction on or off at pct% of the
// window, as the context panel does: the next run uses the new threshold,
// the chats keep their sessions, and the config is saved.
func (a *app) applyCompaction(on bool, pct int) {
	pct = clampCompactPercent(pct)
	if a.cfg.Compaction.enabled() == on && a.cfg.Compaction.threshold() == pct {
		return
	}
	a.cfg.Compaction.Enabled = &on
	a.cfg.Compaction.Percent = pct
	a.setCompactionAll(a.cfg.Compaction)
	if err := a.cfg.save(); err != nil {
		applog.Printf("settings not saved: %v", err)
		if a.c != nil {
			a.c.Toast(tr("Could not save the settings: ", "无法保存设置：") + err.Error())
		}
		return
	}
	if a.c == nil {
		return
	}
	if on {
		a.c.Toast(fmt.Sprintf(tr("Auto-compact on · summarizes at %d%% of the window", "自动压缩已开启 · 上下文达到 %d%% 时总结"), pct))
	} else {
		a.c.Toast(tr("Auto-compact off", "自动压缩已关闭"))
	}
}
