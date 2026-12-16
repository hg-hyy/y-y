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
	"yy/internal/session"
	"yy/internal/snapshot"
	"yy/internal/tools"
	"yy/internal/transcript"
	"yy/internal/yyhome"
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
	reply := tr("Unknown command ", "未知命令 ") + word + tr(".", "。")
	if best != "" && bestD <= 3 {
		reply += tr(" Did you mean ", " 你是不是想输入 ") + best + tr("?", "？")
	} else {
		reply += tr(" Type /help for the list of commands.", " 输入 /help 查看命令列表。")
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
		a.notice(cmd, tr("No MCP servers configured. Add one with: yy mcp add <name> -- <command> [args...]", "尚未配置 MCP 服务器。可通过以下命令添加：yy mcp add <name> -- <command> [args...]"))
		return
	}
	var b strings.Builder
	b.WriteString(tr("MCP servers:", "MCP 服务器："))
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
		b.WriteString(tr("\nMount tools: on", "\n挂载工具：开"))
	} else {
		b.WriteString(tr("\nMount tools: off (names only in the context block)", "\n挂载工具：关（仅在上下文中列出名称）"))
	}
	a.notice(cmd, b.String())
}

// modelCommand shows the model and the presets, or switches to the one named.
func (a *app) modelCommand(text, arg string) {
	arg = strings.TrimSpace(arg)
	if arg == "" {
		cur := a.modelName.Peek()
		a.notice(text, tr("Model: ", "模型：")+cur+tr("\nAvailable: ", "\n可用：")+strings.Join(modelPresets(cur), ", ")+tr("\nChange it with: /model <name>", "\n切换命令：/model <name>"))
		return
	}
	if arg == a.cfg.Model {
		a.notice(text, tr("Model is already ", "当前已是模型 ")+arg+tr(".", "。"))
		return
	}
	if !a.useModel(arg) {
		a.notice(text, tr("Could not change the model to ", "无法切换到模型 ")+arg+tr(".", "。"))
		return
	}
	a.notice(text, tr("Model: ", "模型：")+arg+tr(" — the context of this chat starts again.", " — 当前聊天的上下文将重新开始。"))
}

// contextCommand shows the chat's context use, tokens, cost and turns.
func (a *app) contextCommand(cmd string) {
	c := a.cur
	if c == nil {
		a.notice(cmd, tr("Nothing in this chat yet.", "当前聊天还没有内容。"))
		return
	}
	store := c.store
	if store == nil {
		if !a.hasTranscript(c) {
			a.notice(cmd, tr("Nothing in this chat yet.", "当前聊天还没有内容。"))
			return
		}
		store = a.ensureStore(c)
	}
	if store == nil || store.Empty() {
		a.notice(cmd, tr("Nothing in this chat yet.", "当前聊天还没有内容。"))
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
	fmt.Fprintf(&b, tr("Context: %d of %d tokens (%.0f%%)", "上下文：%d / %d tokens（%.0f%%）"), m.LastContextTokens, window, math.Round(share))
	fmt.Fprintf(&b, tr("\nTokens: %d in, %d out, %d cached", "\nToken：输入 %d，输出 %d，缓存 %d"), m.InputTokens, m.OutputTokens, m.CachedTokens)
	if m.CostKnown {
		fmt.Fprintf(&b, tr("\nCost: $%.4f", "\n费用：$%.4f"), m.CostUSD)
	} else {
		b.WriteString(tr("\nCost: unknown (no price for this model)", "\n费用：未知（该模型暂无定价）"))
	}
	fmt.Fprintf(&b, tr("\nTurns: %d, model calls: %d", "\n轮次：%d，模型调用：%d"), m.Turn, m.ModelCalls)
	if m.ElapsedSeconds > 0 {
		fmt.Fprintf(&b, tr("\nElapsed: %ds", "\n耗时：%ds"), int(m.ElapsedSeconds+0.5))
	}
	a.notice(cmd, b.String())
}

// diffCommand lists the file changes kept for this chat, newest first.
func (a *app) diffCommand(cmd string) {
	c := a.cur
	if c == nil || c.sid == "" {
		a.notice(cmd, tr("No file changes recorded in this chat yet.", "当前聊天还没有文件修改记录。"))
		return
	}
	entries := tools.NewHistory(tools.DefaultHistoryDir()).List("")
	var mine []tools.Entry
	for _, e := range entries {
		if e.Session == c.sid {
			mine = append(mine, e)
		}
	}
	var snaps []snapshot.Meta
	if dir := snapshot.DefaultDir(); dir != "" {
		snaps = snapshot.New(dir).List(c.sid)
	}
	if len(mine) == 0 && len(snaps) == 0 {
		a.notice(cmd, tr("No file changes recorded in this chat yet.", "当前聊天还没有文件修改记录。"))
		return
	}
	// The kept file changes show in the panel's Diff tab as well, newest
	// first; a chat with only shell snapshots has no text diff to show
	// there.
	if len(mine) > 0 {
		a.showDiff()
		if list := a.diffChanges.Peek(); len(list) > 0 {
			a.diffSel.Set(list[0].ID)
		}
	}
	var b strings.Builder
	if len(mine) > 0 {
		b.WriteString(tr("File changes in this chat:", "当前聊天的文件修改："))
		for _, e := range mine {
			fmt.Fprintf(&b, "\n- %s (turn %d", e.Path, e.Turn)
			if !e.Existed {
				b.WriteString(tr(", created", "，新建"))
			}
			if e.Undone {
				b.WriteString(tr(", undone", "，已撤销"))
			}
			b.WriteString(")")
		}
	}
	if len(snaps) > 0 {
		if b.Len() > 0 {
			b.WriteString("\n")
		}
		b.WriteString(tr("Workspace snapshots:", "工作区快照："))
		for _, m := range snaps {
			fmt.Fprintf(&b, tr("\n- turn %d (%d file(s)", "\n- 第 %d 轮（%d 个文件"), m.Turn, len(m.Files))
			if m.Undone {
				b.WriteString(tr(", undone", "，已撤销"))
			}
			b.WriteString(")")
		}
	}
	a.notice(cmd, b.String())
}

// exportCommand writes the chat's transcript as Markdown under the yy
// folder's exports/ and says where it went.
func (a *app) exportCommand(cmd string) {
	c := a.cur
	if c == nil || c.sid == "" {
		a.notice(cmd, tr("Nothing to export yet.", "暂无可导出的内容。"))
		return
	}
	store := c.store
	if store == nil {
		if !a.hasTranscript(c) {
			a.notice(cmd, tr("Nothing to export yet.", "暂无可导出的内容。"))
			return
		}
		store = a.ensureStore(c)
	}
	if store == nil || store.Empty() {
		a.notice(cmd, tr("Nothing to export yet.", "暂无可导出的内容。"))
		return
	}
	outDir, err := yyhome.ResolveDir("exports")
	if err != nil {
		a.notice(cmd, tr("Could not export this chat: ", "无法导出当前聊天：")+err.Error())
		return
	}
	path := filepath.Join(outDir, c.sid+".md")
	body := exportMarkdown(c, store.MetaCopy(), store.ItemsCopy())
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		a.notice(cmd, tr("Could not export this chat: ", "无法导出当前聊天：")+err.Error())
		return
	}
	a.notice(cmd, tr("Exported this chat to ", "已导出当前聊天到 ")+path)
}

// exportMarkdown turns a transcript into a readable Markdown file: the
// person's messages and the agent's answers, with the steps it took.
func exportMarkdown(c *conversation, m transcript.Meta, items []*message.Message) string {
	title := tr("Chat", "聊天")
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
			b.WriteString("## " + tr("You", "你") + "\n\n" + text + "\n\n")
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
			a.notice(text, tr("Usage: /tools [on|off] — mounts only read_file, write_file, edit_file and bash for this session.", "用法：/tools [on|off] — 本次会话仅挂载 read_file、write_file、edit_file 和 bash。"))
			return
		}
	}
	if on && a.mode() == approval.Unsafe {
		a.notice(text, tr("Unsafe mode is on: it already mounts only the four basic tools. /tools and /unsafe are mutually exclusive; turn /unsafe off to choose /tools yourself.", "无限制模式已开启：它本身就只挂载四个基础工具。\n/tools 与 /unsafe 互斥，请先关闭 /unsafe 再单独选择 /tools。"))
		return
	}
	if on == a.toolsOnly.Peek() {
		if on {
			a.notice(text, tr("Tools: already limited to read_file, write_file, edit_file and bash for this session.", "工具：本次会话已限制为 read_file、write_file、edit_file 和 bash。"))
		} else {
			a.notice(text, tr("Tools: already the full set.", "工具：当前已是完整工具集。"))
		}
		return
	}
	a.toolsOnly.Set(on)
	a.model.rebuild()
	if on {
		a.notice(text, tr("Tools: only read_file, write_file, edit_file and bash for this session. /tools off brings the rest back.", "工具：本次会话仅使用 read_file、write_file、edit_file 和 bash。执行 /tools off 可恢复其余工具。"))
	} else {
		a.notice(text, tr("Tools: back to the full set for this session.", "工具：本次会话已恢复完整工具集。"))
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
	b.WriteString(tr("Version: ", "版本：") + Version)
	b.WriteString(tr("\nConfig: ", "\n配置：") + cfgPath)
	if sh, err := tools.FindShell(""); err != nil {
		b.WriteString(tr("\nShell: none (", "\nShell：无（") + err.Error() + ")")
	} else {
		b.WriteString(tr("\nShell: ", "\nShell：") + sh.Label())
	}
	b.WriteString(tr("\nProvider: ", "\n服务商：") + a.cfg.provider())
	window := a.model.getWindow()
	if window <= 0 {
		window = modelWindow(a.cfg.Model)
	}
	if window <= 0 {
		window = compact.DefaultWindowTokens
	}
	fmt.Fprintf(&b, tr("\nModel: %s (context window %d)", "\n模型：%s（上下文窗口 %d）"), a.cfg.Model, window)
	if strings.TrimSpace(a.cfg.APIKey) == "" {
		b.WriteString(tr("\nAPI key: not set", "\nAPI 密钥：未设置"))
	} else {
		b.WriteString(tr("\nAPI key: set", "\nAPI 密钥：已设置"))
	}
	fmt.Fprintf(&b, tr("\nApproval: %s (%s)", "\n审批：%s（%s）"), modeTitle(a.mode()), a.mode().String())
	b.WriteString(tr("\nSandbox: ", "\n沙箱：") + sandboxName(a.cfg.sandboxMode().String()))
	if a.mode() == approval.Unsafe {
		b.WriteString(tr(" (lifted by unsafe mode)", "（无限制模式下已解除）"))
	}
	if a.toolsMinimal() {
		b.WriteString(tr("\nTools: basic (", "\n工具：基础（") + strings.Join(a.toolNames(), ", ") + ")")
	} else {
		b.WriteString(tr("\nTools: full (", "\n工具：完整（") + strings.Join(a.toolNames(), ", ") + ")")
	}
	fmt.Fprintf(&b, tr("\nMCP servers: %d (mount tools: %s)", "\nMCP 服务器：%d（挂载工具：%s）"), len(a.cfg.MCPServers), onOff(a.cfg.MCP.mountTools()))
	b.WriteString(tr("\nSkills provider: ", "\n技能来源：") + onOff(a.cfg.Skills.provider()))
	if a.cfg.Compaction.enabled() {
		fmt.Fprintf(&b, tr("\nCompaction: on (auto at %d%% of the window)", "\n上下文压缩：开（达到窗口 %d%% 时自动压缩）"), a.cfg.Compaction.threshold())
	} else {
		b.WriteString(tr("\nCompaction: off", "\n上下文压缩：关"))
	}
	ext := a.cfg.Extensions
	fmt.Fprintf(&b, tr("\nExtensions: todo=%s plan=%s file_memory=%s llm_classifier=%s otel=%s", "\n扩展：todo=%s plan=%s file_memory=%s llm_classifier=%s otel=%s"),
		onOff(ext.todo()), onOff(ext.plan()), onOff(ext.fileMemory()), onOff(ext.llmClassifier()), onOff(ext.otel()))
	h := a.cfg.Hooks
	fmt.Fprintf(&b, tr("\nHooks: on_session_start=%s pre_bash=%s post_bash=%s post_turn=%s", "\n钩子：on_session_start=%s pre_bash=%s post_bash=%s post_turn=%s"),
		onOff(h.OnSessionStart != ""), onOff(h.PreBash != ""), onOff(h.PostBash != ""), onOff(h.PostTurn != ""))
	b.WriteString(tr("\nSessions: ", "\n会话目录：") + a.sessionRoot())
	b.WriteString(tr("\nFile history: ", "\n文件历史：") + tools.DefaultHistoryDir())
	trusted, total := 0, 0
	if a.projects != nil {
		for _, p := range a.projects.Peek() {
			total++
			if p.trusted {
				trusted++
			}
		}
	}
	fmt.Fprintf(&b, tr("\nTrusted folders: %d of %d", "\n受信任目录：%d / %d"), trusted, total)
	a.notice(cmd, b.String())
}

// helpCommand lists the commands of yy's own.
func (a *app) helpCommand(cmd string) {
	var b strings.Builder
	b.WriteString(tr("Commands:", "命令："))
	for _, it := range builtinSlashItems() {
		b.WriteString("\n" + it.Name + " — " + it.Description)
	}
	a.notice(cmd, b.String())
}

// exitCommand answers /exit and asks the app to quit.
func (a *app) exitCommand(cmd string) {
	a.notice(cmd, tr("Bye.", "再见。"))
	if a.quitter != nil {
		a.quitter()
	}
}

func onOff(v bool) string {
	if v {
		return tr("on", "开")
	}
	return tr("off", "关")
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
		parts = append(parts, fmt.Sprintf(tr("ctx %.0f%%", "上下文 %.0f%%"), math.Round(share)))
	}
	parts = append(parts, fmt.Sprintf(tr("%d tok", "%d tokens"), m.InputTokens+m.OutputTokens))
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
