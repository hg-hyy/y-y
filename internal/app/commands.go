package app

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/microsoft/agent-framework-go/message"

	"yy/internal/approval"
	"yy/internal/compact"
	"yy/internal/mcp"
	"yy/internal/sandbox"
	"yy/internal/session"
	"yy/internal/tools"
	"yy/internal/transcript"
)

// unknownCommand answers a /line that is neither a command of yy's nor a
// skill or a custom command: it stays local, and suggests the closest
// built-in command.
func (a *app) unknownCommand(text string) {
	fields := strings.Fields(text)
	if len(fields) == 0 {
		return
	}
	word := fields[0]
	lower := strings.ToLower(word)
	best, bestD := "", 1<<30
	for _, it := range builtinSlashItems() {
		if d := editDistance(lower, strings.ToLower(it.Name)); d < bestD {
			bestD, best = d, it.Name
		}
	}
	reply := "Unknown command " + word + "."
	if best != "" && bestD <= 3 {
		reply += " Did you mean " + best + "?"
	} else {
		reply += " Type /help for the list of commands."
	}
	a.notice(text, reply)
}

// editDistance is the Levenshtein distance between two short command names.
func editDistance(a, b string) int {
	ra, rb := []rune(a), []rune(b)
	prev := make([]int, len(rb)+1)
	cur := make([]int, len(rb)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(ra); i++ {
		cur[0] = i
		for j := 1; j <= len(rb); j++ {
			cost := 1
			if ra[i-1] == rb[j-1] {
				cost = 0
			}
			m := prev[j] + 1
			if cur[j-1]+1 < m {
				m = cur[j-1] + 1
			}
			if prev[j-1]+cost < m {
				m = prev[j-1] + cost
			}
			cur[j] = m
		}
		prev, cur = cur, prev
	}
	return prev[len(rb)]
}

// mcpCommand lists the MCP servers the config keeps and whether their tools
// are mounted.
func (a *app) mcpCommand(cmd string) {
	names := mcpServerNames(a.cfg.MCPServers)
	if len(names) == 0 {
		a.notice(cmd, "No MCP servers configured. Add one with: yy mcp add <name> -- <command> [args...]")
		return
	}
	var b strings.Builder
	b.WriteString("MCP servers:")
	for _, name := range names {
		srv := a.cfg.MCPServers[name]
		b.WriteString("\n- " + name + ": ")
		if srv.URL != "" {
			b.WriteString("http " + srv.URL)
		} else {
			b.WriteString(strings.Join(append([]string{srv.Command}, srv.Args...), " "))
		}
	}
	if a.cfg.MCP.mountTools() {
		b.WriteString("\nMount tools: on")
	} else {
		b.WriteString("\nMount tools: off (names only in the context block)")
	}
	a.notice(cmd, b.String())
}

// modelCommand shows the model and the presets, or switches to the one named.
func (a *app) modelCommand(text, arg string) {
	arg = strings.TrimSpace(arg)
	if arg == "" {
		cur := a.modelName.Peek()
		a.notice(text, "Model: "+cur+"\nAvailable: "+strings.Join(modelPresets(cur), ", ")+"\nChange it with: /model <name>")
		return
	}
	if arg == a.cfg.Model {
		a.notice(text, "Model is already "+arg+".")
		return
	}
	if !a.useModel(arg) {
		a.notice(text, "Could not change the model to "+arg+".")
		return
	}
	a.notice(text, "Model: "+arg+" — the context of this chat starts again.")
}

// contextCommand shows the chat's context use, tokens, cost and turns.
func (a *app) contextCommand(cmd string) {
	c := a.cur
	if c == nil {
		a.notice(cmd, "Nothing in this chat yet.")
		return
	}
	store := c.store
	if store == nil {
		if !a.hasTranscript(c) {
			a.notice(cmd, "Nothing in this chat yet.")
			return
		}
		store = a.ensureStore(c)
	}
	if store == nil || store.Empty() {
		a.notice(cmd, "Nothing in this chat yet.")
		return
	}
	m := store.MetaCopy()
	window := a.model.getWindow()
	if window <= 0 {
		window = modelWindow(a.cfg.Model)
	}
	if window <= 0 {
		window = compact.DefaultWindowTokens
	}
	share := 0.0
	if window > 0 {
		share = float64(m.LastContextTokens) / float64(window) * 100
	}
	var b strings.Builder
	fmt.Fprintf(&b, "Context: %d of %d tokens (%.0f%%)", m.LastContextTokens, window, math.Round(share))
	fmt.Fprintf(&b, "\nTokens: %d in, %d out, %d cached", m.InputTokens, m.OutputTokens, m.CachedTokens)
	if m.CostKnown {
		fmt.Fprintf(&b, "\nCost: $%.4f", m.CostUSD)
	} else {
		b.WriteString("\nCost: unknown (no price for this model)")
	}
	fmt.Fprintf(&b, "\nTurns: %d, model calls: %d", m.Turn, m.ModelCalls)
	if m.ElapsedSeconds > 0 {
		fmt.Fprintf(&b, "\nElapsed: %ds", int(m.ElapsedSeconds+0.5))
	}
	a.notice(cmd, b.String())
}

// diffCommand lists the file changes kept for this chat, newest first.
func (a *app) diffCommand(cmd string) {
	c := a.cur
	if c == nil || c.sid == "" {
		a.notice(cmd, "No file changes recorded in this chat yet.")
		return
	}
	entries := tools.NewHistory(tools.DefaultHistoryDir()).List("")
	var mine []tools.Entry
	for _, e := range entries {
		if e.Session == c.sid {
			mine = append(mine, e)
		}
	}
	if len(mine) == 0 {
		a.notice(cmd, "No file changes recorded in this chat yet.")
		return
	}
	var b strings.Builder
	b.WriteString("File changes in this chat:")
	for _, e := range mine {
		fmt.Fprintf(&b, "\n- %s (turn %d", e.Path, e.Turn)
		if !e.Existed {
			b.WriteString(", created")
		}
		if e.Undone {
			b.WriteString(", undone")
		}
		b.WriteString(")")
	}
	a.notice(cmd, b.String())
}

// exportCommand writes the chat's transcript as Markdown under the yy config
// folder and says where it went.
func (a *app) exportCommand(cmd string) {
	c := a.cur
	if c == nil || c.sid == "" {
		a.notice(cmd, "Nothing to export yet.")
		return
	}
	store := c.store
	if store == nil {
		if !a.hasTranscript(c) {
			a.notice(cmd, "Nothing to export yet.")
			return
		}
		store = a.ensureStore(c)
	}
	if store == nil || store.Empty() {
		a.notice(cmd, "Nothing to export yet.")
		return
	}
	dir, err := os.UserConfigDir()
	if err != nil {
		a.notice(cmd, "Could not export this chat: "+err.Error())
		return
	}
	outDir := filepath.Join(dir, "yy", "exports")
	if err := os.MkdirAll(outDir, 0o700); err != nil {
		a.notice(cmd, "Could not export this chat: "+err.Error())
		return
	}
	path := filepath.Join(outDir, c.sid+".md")
	body := exportMarkdown(c, store.MetaCopy(), store.ItemsCopy())
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		a.notice(cmd, "Could not export this chat: "+err.Error())
		return
	}
	a.notice(cmd, "Exported this chat to "+path)
}

// exportMarkdown turns a transcript into a readable Markdown file: the
// person's messages and the agent's answers, with the steps it took.
func exportMarkdown(c *conversation, m transcript.Meta, items []*message.Message) string {
	title := "Chat"
	if c != nil && c.title != nil {
		title = c.title.Peek()
	}
	var b strings.Builder
	fmt.Fprintf(&b, "# %s\n\n", title)
	if m.Model != "" {
		fmt.Fprintf(&b, "- Model: %s\n", m.Model)
	}
	if m.Turn > 0 {
		fmt.Fprintf(&b, "- Turns: %d\n", m.Turn)
	}
	if m.CostKnown {
		fmt.Fprintf(&b, "- Cost: $%.4f\n", m.CostUSD)
	}
	b.WriteString("\n")
	for _, msg := range items {
		if msg == nil {
			continue
		}
		switch msg.Role {
		case message.RoleUser:
			text := strings.TrimSpace(msg.Contents.Text())
			if text == "" || strings.HasPrefix(text, "[harness] ") {
				continue
			}
			text = stripContextBlock(text)
			if strings.TrimSpace(text) == "" {
				continue
			}
			b.WriteString("## You\n\n" + text + "\n\n")
		case message.RoleAssistant:
			var textParts, steps []string
			for _, ct := range msg.Contents {
				switch v := ct.(type) {
				case *message.TextContent:
					if v != nil && v.Text != "" {
						textParts = append(textParts, v.Text)
					}
				case *message.FunctionCallContent:
					if v != nil {
						lead, strong, tail := describeCall(v.Name, v.Arguments)
						steps = append(steps, "- "+lead+strong+tail)
					}
				}
			}
			if len(textParts) > 0 {
				b.WriteString("## yy\n\n" + strings.Join(textParts, "") + "\n\n")
			}
			if len(steps) > 0 {
				b.WriteString(strings.Join(steps, "\n") + "\n\n")
			}
		}
	}
	return b.String()
}

// toolsCommand switches the session-only four-tool mode: read_file,
// write_file, edit_file and bash. Unsafe mode already mounts exactly those,
// so /tools on is refused there.
func (a *app) toolsCommand(text, arg string) {
	if a.toolsOnly == nil {
		a.toolsOnly = ui.NewSignal(false)
	}
	on := !a.toolsOnly.Peek()
	if arg != "" {
		switch strings.ToLower(arg) {
		case "on":
			on = true
		case "off":
			on = false
		default:
			a.notice(text, "Usage: /tools [on|off] — mounts only read_file, write_file, edit_file and bash for this session.")
			return
		}
	}
	if on && a.mode() == approval.Unsafe {
		a.notice(text, "Unsafe mode is on: it already mounts only the four basic tools. /tools and /unsafe are mutually exclusive; turn /unsafe off to choose /tools yourself.")
		return
	}
	if on == a.toolsOnly.Peek() {
		if on {
			a.notice(text, "Tools: already limited to read_file, write_file, edit_file and bash for this session.")
		} else {
			a.notice(text, "Tools: already the full set.")
		}
		return
	}
	a.toolsOnly.Set(on)
	a.model.rebuild()
	if on {
		a.notice(text, "Tools: only read_file, write_file, edit_file and bash for this session. /tools off brings the rest back.")
	} else {
		a.notice(text, "Tools: back to the full set for this session.")
	}
}

// doctorCommand prints the configuration and environment yy is running in,
// without ever printing the API key.
func (a *app) doctorCommand(cmd string) {
	var b strings.Builder
	cfgPath, err := configPath()
	if err != nil {
		cfgPath = "(unavailable: " + err.Error() + ")"
	}
	b.WriteString("Version: " + Version)
	b.WriteString("\nConfig: " + cfgPath)
	if sh, err := tools.FindShell(""); err != nil {
		b.WriteString("\nShell: none (" + err.Error() + ")")
	} else {
		b.WriteString("\nShell: " + sh.Label())
	}
	b.WriteString("\nProvider: " + a.cfg.provider())
	window := a.model.getWindow()
	if window <= 0 {
		window = modelWindow(a.cfg.Model)
	}
	if window <= 0 {
		window = compact.DefaultWindowTokens
	}
	fmt.Fprintf(&b, "\nModel: %s (context window %d)", a.cfg.Model, window)
	if strings.TrimSpace(a.cfg.APIKey) == "" {
		b.WriteString("\nAPI key: not set")
	} else {
		b.WriteString("\nAPI key: set")
	}
	fmt.Fprintf(&b, "\nApproval: %s (%s)", a.mode().Title(), a.mode().String())
	b.WriteString("\nSandbox: " + a.cfg.sandboxMode().String())
	if a.mode() == approval.Unsafe {
		b.WriteString(" (lifted by unsafe mode)")
	}
	if a.toolsMinimal() {
		b.WriteString("\nTools: basic (read_file, write_file, edit_file, bash)")
	} else if a.cfg.Tools.web() {
		b.WriteString("\nTools: full (read_file, write_file, edit_file, bash, calculate, fetch_url)")
	} else {
		b.WriteString("\nTools: full without fetch_url (read_file, write_file, edit_file, bash, calculate)")
	}
	fmt.Fprintf(&b, "\nMCP servers: %d (mount tools: %s)", len(a.cfg.MCPServers), onOff(a.cfg.MCP.mountTools()))
	b.WriteString("\nSkills provider: " + onOff(a.cfg.Skills.provider()))
	b.WriteString("\nCompaction: " + onOff(a.cfg.Compaction.enabled()))
	ext := a.cfg.Extensions
	fmt.Fprintf(&b, "\nExtensions: todo=%s plan=%s file_memory=%s llm_classifier=%s otel=%s",
		onOff(ext.todo()), onOff(ext.plan()), onOff(ext.fileMemory()), onOff(ext.llmClassifier()), onOff(ext.otel()))
	h := a.cfg.Hooks
	fmt.Fprintf(&b, "\nHooks: on_session_start=%s pre_bash=%s post_bash=%s post_turn=%s",
		onOff(h.OnSessionStart != ""), onOff(h.PreBash != ""), onOff(h.PostBash != ""), onOff(h.PostTurn != ""))
	b.WriteString("\nSessions: " + a.sessionRoot())
	b.WriteString("\nFile history: " + tools.DefaultHistoryDir())
	trusted, total := 0, 0
	if a.projects != nil {
		for _, p := range a.projects.Peek() {
			total++
			if p.trusted {
				trusted++
			}
		}
	}
	fmt.Fprintf(&b, "\nTrusted folders: %d of %d", trusted, total)
	a.notice(cmd, b.String())
}

// helpCommand lists the commands of yy's own.
func (a *app) helpCommand(cmd string) {
	var b strings.Builder
	b.WriteString("Commands:")
	for _, it := range builtinSlashItems() {
		b.WriteString("\n" + it.Name + " — " + it.Description)
	}
	a.notice(cmd, b.String())
}

// exitCommand answers /exit and asks the app to quit.
func (a *app) exitCommand(cmd string) {
	a.notice(cmd, "Bye.")
	if a.quitter != nil {
		a.quitter()
	}
}

func onOff(v bool) string {
	if v {
		return "on"
	}
	return "off"
}

// sandboxName is the human name of a sandbox mode for the settings dialog.
func sandboxName(v string) string {
	switch sandbox.ParseMode(v) {
	case sandbox.Off:
		return "Off"
	case sandbox.DangerFullAccess:
		return "Full access"
	default:
		return "Workspace write"
	}
}

// approvalName is the human name of an approval mode for the settings dialog.
func approvalName(v string) string {
	m := approval.ParseMode(v)
	if m == approval.Unsafe {
		m = approval.Auto
	}
	return m.Title()
}

// convMeta reads the chat's transcript meta, from its open store or from
// disk, without making a store when there is none.
func (a *app) convMeta(c *conversation) (transcript.Meta, bool) {
	if c == nil {
		return transcript.Meta{}, false
	}
	if c.store != nil {
		return c.store.MetaCopy(), true
	}
	if c.sid == "" {
		return transcript.Meta{}, false
	}
	dir, err := transcript.SessionDir(c.sid)
	if err != nil {
		return transcript.Meta{}, false
	}
	m, err := session.Read(dir)
	if err != nil {
		return transcript.Meta{}, false
	}
	return m, true
}

// convMeter is the short meter a chat row shows: context share, tokens, cost
// and elapsed time, when the chat has any usage to report.
func (a *app) convMeter(c *conversation) string {
	// Reading the clock subscribes the view to it: the meter changes when a
	// turn finishes, and the clock is set then.
	if a.now != nil {
		_ = a.now.Get()
	}
	m, ok := a.convMeta(c)
	if !ok {
		return ""
	}
	if m.LastContextTokens == 0 && m.InputTokens == 0 && m.OutputTokens == 0 {
		return ""
	}
	var parts []string
	window := a.model.getWindow()
	if window <= 0 {
		window = modelWindow(a.cfg.Model)
	}
	if window <= 0 {
		window = compact.DefaultWindowTokens
	}
	if m.LastContextTokens > 0 && window > 0 {
		share := float64(m.LastContextTokens) / float64(window) * 100
		parts = append(parts, fmt.Sprintf("ctx %.0f%%", math.Round(share)))
	}
	parts = append(parts, fmt.Sprintf("%d tok", m.InputTokens+m.OutputTokens))
	if m.CostKnown {
		if m.CostUSD < 0.01 && m.CostUSD > 0 {
			parts = append(parts, fmt.Sprintf("$%.4f", m.CostUSD))
		} else {
			parts = append(parts, fmt.Sprintf("$%.2f", m.CostUSD))
		}
	}
	if m.ElapsedSeconds > 0 {
		parts = append(parts, fmt.Sprintf("%ds", int(m.ElapsedSeconds+0.5)))
	}
	return strings.Join(parts, " · ")
}

// mcpServerSummary is one server's line in /mcp and the settings dialog.
func mcpServerSummary(name string, srv mcp.Server) string {
	if srv.URL != "" {
		return name + ": http " + srv.URL
	}
	return name + ": " + strings.Join(append([]string{srv.Command}, srv.Args...), " ")
}
