// The tool request outlet: MCP servers' tools are grouped by server and
// stay out of the request's tool schemas. The model calls request_tools to
// see the groups or unlock one of them, one group at a time; an unlocked
// group's tools can then be called by name, each still asking on its own.

package app

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"

	"github.com/microsoft/agent-framework-go/tool"
	"github.com/microsoft/agent-framework-go/tool/functool"

	"yy/internal/mcp"
	"yy/internal/tools"
)

// requestToolsName is the tool the model calls to list or unlock MCP groups.
const requestToolsName = "request_tools"

// toolGroupState remembers the one MCP server group unlocked in each chat
// for the current turn.
type toolGroupState struct {
	mu     sync.Mutex
	active map[int]string
}

func (s *toolGroupState) get(conv int) string {
	if s == nil {
		return ""
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.active[conv]
}

func (s *toolGroupState) set(conv int, group string) {
	if s == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if group == "" {
		delete(s.active, conv)
		return
	}
	if s.active == nil {
		s.active = map[int]string{}
	}
	s.active[conv] = group
}

// activeToolGroup returns the group unlocked in the chat the call belongs to.
func (a *app) activeToolGroup(ctx context.Context) string {
	conv := 0
	if rc := runFrom(ctx); rc != nil {
		conv = rc.conv
	}
	return a.toolGroups.get(conv)
}

// resetToolGroup clears a chat's unlocked group at the start of a turn, so
// every turn asks for the group it needs.
func (a *app) resetToolGroup(conv int) { a.toolGroups.set(conv, "") }

// requestToolsTool is the outlet the model calls to list the MCP groups or
// unlock one group's tools. It is approval-required: every mode but unsafe
// asks before a group is unlocked, and the group's tools still ask on their
// own when called.
func (a *app) requestToolsTool(groups []mcpGroup) tool.Tool {
	return tool.ApprovalRequiredFunc(functool.MustNew(functool.Config{
		Name:        requestToolsName,
		Description: "List the MCP tool groups (one per server), or unlock one group so its tools can be called by name. One group is available at a time; omit group to list them.",
	}, func(ctx context.Context, in tools.RequestToolsInput) (string, error) {
		conv := 0
		if rc := runFrom(ctx); rc != nil {
			conv = rc.conv
		}
		return a.requestToolGroup(conv, groups, in.Group), nil
	}))
}

// requestToolGroup answers one request_tools call: with no group it lists
// the groups, with a known group it unlocks that group for the chat and
// names its tools with their schemas, and with an unknown group it says so.
func (a *app) requestToolGroup(conv int, groups []mcpGroup, group string) string {
	name := strings.TrimSpace(group)
	if name == "" {
		return listToolGroups(groups)
	}
	for _, g := range groups {
		if !strings.EqualFold(g.Name, name) {
			continue
		}
		a.toolGroups.set(conv, g.Name)
		return describeToolGroup(g)
	}
	return fmt.Sprintf("Error: there is no MCP tool group named %q. %s", name, listToolGroups(groups))
}

func listToolGroups(groups []mcpGroup) string {
	if len(groups) == 0 {
		return "No MCP tool groups are configured."
	}
	var sb strings.Builder
	sb.WriteString("MCP tool groups (call request_tools with group to unlock one; one group at a time):")
	for _, g := range groups {
		fmt.Fprintf(&sb, "\n- %s: %d tools", g.Name, g.Count)
		if g.Gateway {
			sb.WriteString(" (behind a list/call gateway)")
		}
	}
	return sb.String()
}

// describeToolGroup names the unlocked group's tools with their schemas, so
// the model knows how to call them; the result is capped like any other.
func describeToolGroup(g mcpGroup) string {
	var sb strings.Builder
	fmt.Fprintf(&sb, "Group %q is now active (%d tools). Call its tools by name; only one group is available at a time, so requesting another replaces this one.\n", g.Name, g.Count)
	if g.Gateway {
		fmt.Fprintf(&sb, "This server's %d tools are behind a gateway: call %s to list them, then %s with tool and arguments.\n",
			g.Count, mcp.ToolName(g.Name, mcp.GatewayListTool), mcp.ToolName(g.Name, mcp.GatewayCallTool))
	}
	for _, t := range g.Tools {
		fmt.Fprintf(&sb, "\n- %s: %s", t.Name(), oneLineText(t.Description(), 200))
		if st, ok := t.(tool.SchemaTool); ok {
			if raw, err := json.Marshal(st.Schema()); err == nil {
				fmt.Fprintf(&sb, "\n  schema: %s", raw)
			}
		}
	}
	return tools.TruncateMiddle(sb.String(), mcpMaxResultChars)
}

// gatedTool is one deferred MCP tool: it can be called by name without
// appearing in the request's tool schemas, and runs only while its group is
// the one request_tools unlocked in this chat.
type gatedTool struct {
	tool.FuncTool
	group  string
	active func(context.Context) string
}

// ApprovalRequired reports that a deferred tool still asks like any MCP tool.
func (g *gatedTool) ApprovalRequired() bool { return true }

// Call runs the tool only when its group is unlocked; otherwise it returns
// text the model can correct by calling request_tools.
func (g *gatedTool) Call(ctx context.Context, args string) (any, error) {
	cur := ""
	if g.active != nil {
		cur = g.active(ctx)
	}
	if !strings.EqualFold(cur, g.group) {
		if cur == "" {
			return fmt.Sprintf("Error: the tools of group %q are locked; call request_tools with group %q first (one group at a time).", g.group, g.group), nil
		}
		return fmt.Sprintf("Error: the tools of group %q are locked because group %q is active; call request_tools with group %q first (one group at a time).", g.group, cur, g.group), nil
	}
	return g.FuncTool.Call(ctx, args)
}

// deferredMCPTools wraps every group's tools in the group gate and returns
// them for the automatic tool loop's additional tools: callable by name, not
// sent as tool schemas with the request.
func (a *app) deferredMCPTools(groups []mcpGroup) []tool.Tool {
	var out []tool.Tool
	for _, g := range groups {
		for _, inner := range g.Tools {
			ft, ok := inner.(tool.FuncTool)
			if !ok {
				continue
			}
			out = append(out, &gatedTool{
				FuncTool: ft,
				group:    g.Name,
				active:   a.activeToolGroup,
			})
		}
	}
	return out
}
