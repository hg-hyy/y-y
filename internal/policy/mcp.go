package policy

import (
	"encoding/json"
	"strings"
)

// mcpToolName splits a mounted MCP tool name "mcp__<server>__<tool>" and
// returns its tool part. policy cannot import the mcp package (mcp imports
// policy), so the same split is done on the string here.
func mcpToolName(name string) (tool string, ok bool) {
	rest, found := strings.CutPrefix(name, "mcp__")
	if !found {
		return "", false
	}
	server, tool, found := strings.Cut(rest, "__")
	if !found || server == "" || tool == "" {
		return "", false
	}
	return tool, true
}

// explainMCP applies yy's red lines to MCP tools. An external server can carry
// the same dangerous actions as a built-in tool (typing a command into a
// terminal, pressing a shell chord, running a guest command), so the gateway
// and compact arguments are unwrapped first and checked with the same rules
// as yy's own desktop tools.
func explainMCP(name, argsJSON string) *Prohibition {
	tool, ok := mcpToolName(name)
	if !ok {
		return nil
	}
	// The yy gateway: mcp__<server>__call_tool takes {tool, arguments}.
	if tool == "call_tool" {
		var call struct {
			Tool      string          `json:"tool"`
			Arguments json.RawMessage `json:"arguments"`
		}
		if json.Unmarshal([]byte(argsJSON), &call) != nil || strings.TrimSpace(call.Tool) == "" {
			return nil
		}
		return explainMCPTool(strings.TrimSpace(call.Tool), rawArguments(call.Arguments), 0)
	}
	return explainMCPTool(tool, argsJSON, 0)
}

// explainMCPTool checks one MCP tool after unwrapping. depth bounds the
// gateway -> compact -> per-action unwrapping so malformed nesting cannot
// recurse forever.
func explainMCPTool(tool, argsJSON string, depth int) *Prohibition {
	if depth > 2 {
		return nil
	}
	tool = strings.ToLower(strings.TrimSpace(tool))
	// agent-desktop's compact surface: desktop_act/desktop_observe take
	// {command, arguments}; desktop_batch takes {steps:[{command, arguments}]}.
	if tool == "desktop_act" || tool == "desktop_observe" {
		var c struct {
			Command   string          `json:"command"`
			Arguments json.RawMessage `json:"arguments"`
		}
		if json.Unmarshal([]byte(argsJSON), &c) == nil && strings.TrimSpace(c.Command) != "" {
			return explainMCPTool("desktop_"+strings.TrimSpace(c.Command), rawArguments(c.Arguments), depth+1)
		}
	}
	if tool == "desktop_batch" {
		var b struct {
			Steps []struct {
				Command   string          `json:"command"`
				Arguments json.RawMessage `json:"arguments"`
			} `json:"steps"`
		}
		if json.Unmarshal([]byte(argsJSON), &b) == nil {
			for _, s := range b.Steps {
				if strings.TrimSpace(s.Command) == "" {
					continue
				}
				if p := explainMCPTool("desktop_"+strings.TrimSpace(s.Command), rawArguments(s.Arguments), depth+1); p != nil {
					return p
				}
			}
		}
	}
	if jsonBoolField(argsJSON, "headed") {
		return &Prohibition{
			Code:        "MCP_HEADED_SESSION",
			Reason:      "这个 MCP 调用要求 headed（可见桌面会话）方式运行，yy 不能保证它仍在自己的审批与红线之内，无论谁批准都不能执行。",
			Alternative: "改用不带 headed 的默认方式；确需可见桌面会话时请用户自己在机器上操作。",
		}
	}
	switch tool {
	case "desktop_sandbox-exec":
		return &Prohibition{
			Code:        "DESKTOP_SANDBOX_EXEC",
			Reason:      "desktop_sandbox-exec 会在外部桌面服务里执行任意命令，绕过 yy 的 bash 审批、红线与沙箱，无论谁批准都不能执行。",
			Alternative: "需要执行命令请用 bash / ssh 工具（会走审批与红线）；桌面操作请用具体的 desktop_* 动作。",
		}
	case "desktop_type":
		return explainText(ReadJSONString(argsJSON, "text"))
	case "desktop_press", "desktop_key-down", "desktop_key-up":
		if jsonBoolField(argsJSON, "force") {
			return &Prohibition{
				Code:        "DESKTOP_FORCE_CHORD",
				Reason:      "这个调用带 force:true，表示即使判定为危险快捷键也要强行发送，属于绕过红线，无论谁批准都不能执行。",
				Alternative: "去掉 force 参数，只发送普通组合键；打开运行框、锁屏、关闭窗口等动作请用户自己操作。",
			}
		}
		return desktopChordRefusal(ReadJSONString(argsJSON, "combo"))
	case "desktop_set-value":
		return explainText(ReadJSONString(argsJSON, "value"))
	case "desktop_clipboard-set":
		return explainText(ReadJSONString(argsJSON, "text"))
	}
	if strings.HasPrefix(tool, "desktop_") {
		return explainDesktop(tool, argsJSON)
	}
	return nil
}

// rawArguments normalizes a gateway "arguments" field to a JSON object text:
// missing/null becomes "{}", and a JSON string holding an object is unwrapped
// the way the gateway does.
func rawArguments(raw json.RawMessage) string {
	s := strings.TrimSpace(string(raw))
	if s == "" || s == "null" {
		return "{}"
	}
	var str string
	if json.Unmarshal([]byte(s), &str) == nil && json.Valid([]byte(str)) {
		return strings.TrimSpace(str)
	}
	return s
}

// jsonBoolField returns true only when the JSON object's field is the boolean
// true. Malformed arguments and other field types are false, never a panic.
func jsonBoolField(argsJSON, field string) bool {
	var obj map[string]json.RawMessage
	if json.Unmarshal([]byte(argsJSON), &obj) != nil {
		return false
	}
	raw, ok := obj[field]
	if !ok {
		return false
	}
	var b bool
	return json.Unmarshal(raw, &b) == nil && b
}
