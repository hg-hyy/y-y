package app

import (
	"encoding/json"
	"fmt"
	"net/url"
	"strings"

	"yy/internal/mcp"
)

// callArgs is a tool call's arguments, read one field at a time: a
// write_file call's content or an edit's old and new text can be large, and
// a step line names only a short field such as the path or the command.
// Each read scans the JSON object and skips other members without decoding
// them, so describing a call never parses the file it wrote.
type callArgs string

func (in callArgs) str(key string) string {
	s, _ := jsonStringField(string(in), key)
	return s
}

// describeCall says a tool call the way a step reads: "Read example.com", with
// the argument in bold.
func describeCall(name, args string) (lead, strong, tail string) {
	if server, toolName, ok := mcp.ParseToolName(name); ok {
		if toolName == mcp.GatewayCallTool {
			// The call gateway names the real tool in its arguments, so the
			// step shows that tool rather than the gateway itself.
			if tool := strings.TrimSpace(callArgs(args).str("tool")); tool != "" {
				return tr("Called ", "调用 "), server + " " + tool, ""
			}
		}
		return tr("Called ", "调用 "), server + " " + toolName, ""
	}
	if lead, strong, tail, ok := describeDesktopCall(name, args); ok {
		return lead, strong, tail
	}
	in := callArgs(args)
	switch name {
	case "bash":
		if cmd := oneLineText(in.str("command"), 90); cmd != "" {
			return tr("Ran ", "运行 "), cmd, ""
		}
		return tr("Ran", "运行"), tr(" a command", "命令"), ""
	case "bash_async":
		if cmd := oneLineText(in.str("command"), 90); cmd != "" {
			return tr("Started ", "启动 "), cmd, tr(" in the background", "（后台）")
		}
		return tr("Started", "启动"), tr(" a background command", "后台命令"), ""
	case "task_status":
		return tr("Checked", "查看"), tr(" the background tasks", "后台任务"), ""
	case "task_stop":
		return tr("Stopped", "停止"), tr(" a background task", "后台任务"), ""
	case "read_file":
		if p := in.str("path"); p != "" {
			return tr("Read ", "读取 "), p, ""
		}
		return tr("Read", "读取"), tr(" a file", "文件"), ""
	case "write_file":
		if p := in.str("path"); p != "" {
			return tr("Wrote ", "写入 "), p, ""
		}
		return tr("Wrote", "写入"), tr(" a file", "文件"), ""
	case "edit_file":
		if p := in.str("path"); p != "" {
			return tr("Edited ", "编辑 "), p, ""
		}
		return tr("Edited", "编辑"), tr(" a file", "文件"), ""
	case "open_artifact":
		if p := in.str("path"); p != "" {
			return tr("Opened ", "打开 "), p, ""
		}
		return tr("Opened", "打开"), tr(" a file", "文件"), ""
	case "fetch_url":
		host := in.str("url")
		if u, err := url.Parse(host); err == nil {
			host = u.Host
			if p := strings.Trim(u.Path, "/"); p != "" {
				if i := strings.IndexByte(p, '/'); i > 0 {
					p = p[:i]
				}
				host += "/" + p
			}
		}
		if host == "" {
			host = tr("a page", "页面")
		}
		return tr("Read ", "读取 "), host, ""
	case "calculate":
		if e := in.str("expression"); e != "" {
			return tr("Calculated ", "计算 "), e, ""
		}
		return tr("Calculated", "计算"), tr(" an expression", "表达式"), ""
	case "search_chats":
		if id := oneLineText(in.str("chat_id"), 80); id != "" {
			return tr("Read chat ", "读取会话 "), id, ""
		}
		if q := oneLineText(in.str("query"), 80); q != "" {
			return tr("Searched chats for ", "搜索聊天记录 "), q, ""
		}
		return tr("Searched", "搜索"), tr(" the chats", "聊天记录"), ""
	case "web_search":
		if q := oneLineText(in.str("query"), 80); q != "" {
			return tr("Searched for ", "搜索 "), q, ""
		}
		return tr("Searched", "搜索"), tr(" the web", "网络"), ""
	case "browser_open":
		host := in.str("url")
		if u, err := url.Parse(host); err == nil && u.Host != "" {
			host = u.Host
			if p := strings.Trim(u.Path, "/"); p != "" {
				if i := strings.IndexByte(p, '/'); i > 0 {
					p = p[:i]
				}
				host += "/" + p
			}
		}
		if host == "" {
			host = tr("a page", "页面")
		}
		return tr("Opened ", "打开 "), host, ""
	case "browser_snapshot":
		return tr("Read", "读取"), tr(" the browser page", "浏览器页面"), ""
	case "browser_screenshot":
		return tr("Took", "截取"), tr(" a browser screenshot", "浏览器截图"), ""
	case "browser_click":
		ref, selector := browserArgs(args)
		if t := browserTargetText(ref, selector); t != "" {
			return tr("Clicked ", "点击 "), t, ""
		}
		return tr("Clicked", "点击"), tr(" an element", "元素"), ""
	case "browser_type":
		ref, selector := browserArgs(args)
		if t := browserTargetText(ref, selector); t != "" {
			return tr("Typed into ", "输入到 "), t, ""
		}
		return tr("Typed", "输入"), tr(" into a field", "输入框"), ""
	case "browser_eval":
		if s := oneLineText(in.str("script"), 70); s != "" {
			return tr("Ran ", "运行 "), s, ""
		}
		return tr("Ran", "运行"), tr(" a script", "脚本"), ""
	case "now":
		return tr("Checked", "查看"), tr(" the time", "时间"), ""
	case "ssh":
		host := in.str("host")
		if host != "" {
			if cmd := oneLineText(in.str("command"), 70); cmd != "" {
				return tr("Ran ", "运行 "), cmd, tr(" on ", " @ ") + host
			}
			return tr("Connected to ", "连接到 "), host, ""
		}
		return tr("Ran", "运行"), tr(" a remote command", "远程命令"), ""
	case "ssh_file":
		host, path, op := in.str("host"), in.str("path"), in.str("op")
		on := ""
		if host != "" {
			on = tr(" on ", " @ ") + host
		}
		switch strings.ToLower(strings.TrimSpace(op)) {
		case "write":
			if path != "" {
				return tr("Wrote ", "写入 "), path, on
			}
			return tr("Wrote", "写入"), tr(" a remote file", "远程文件"), on
		case "list":
			if path != "" {
				return tr("Listed ", "列出 "), path, on
			}
			return tr("Listed", "列出"), tr(" a remote folder", "远程目录"), on
		default:
			if path != "" {
				return tr("Read ", "读取 "), path, on
			}
			return tr("Read", "读取"), tr(" a remote file", "远程文件"), on
		}
	case "ask_user":
		var ask struct {
			Question  string `json:"question"`
			Questions []struct {
				Question string `json:"question"`
			} `json:"questions"`
		}
		_ = json.Unmarshal([]byte(args), &ask)
		n := 0
		if strings.TrimSpace(ask.Question) != "" {
			n++
		}
		for _, q := range ask.Questions {
			if strings.TrimSpace(q.Question) != "" {
				n++
			}
		}
		if n > 1 {
			return tr("Asked the user ", "询问用户 "), fmt.Sprintf(tr("%d questions", "%d 个问题"), n), ""
		}
		q := oneLineText(ask.Question, 70)
		if q == "" {
			for _, s := range ask.Questions {
				if text := oneLineText(s.Question, 70); text != "" {
					q = text
					break
				}
			}
		}
		if q != "" {
			return tr("Asked the user ", "询问用户 "), q, ""
		}
		return tr("Asked", "询问"), tr(" the user", "用户"), ""
	case "skill_install":
		if n := oneLineText(in.str("name"), 60); n != "" {
			return tr("Installed skill ", "安装技能 "), n, ""
		}
		return tr("Installed", "安装"), tr(" a skill", "技能"), ""
	case "mcp_add":
		if n := oneLineText(in.str("name"), 60); n != "" {
			return tr("Added MCP server ", "添加 MCP 服务器 "), n, ""
		}
		return tr("Added", "添加"), tr(" an MCP server", "MCP 服务器"), ""
	case "research":
		if q := oneLineText(in.str("question"), 70); q != "" {
			return tr("Researched ", "研究 "), q, ""
		}
		return tr("Researched", "研究"), tr(" a question", "问题"), ""
	case "fanout":
		var fan struct {
			Questions []string `json:"questions"`
		}
		_ = json.Unmarshal([]byte(args), &fan)
		if n := len(fan.Questions); n > 0 {
			return tr("Researched ", "并行研究 "), fmt.Sprintf(tr("%d questions", "%d 个问题"), n), tr(" in parallel", "")
		}
		return tr("Researched", "并行研究"), tr(" questions", "问题"), tr(" in parallel", "")
	case "request_tools":
		if g := oneLineText(in.str("group"), 60); g != "" {
			return tr("Unlocked MCP group ", "解锁 MCP 分组 "), g, ""
		}
		return tr("Listed", "查看"), tr(" the MCP tool groups", "MCP 工具分组"), ""
	case "load_skill":
		if n := in.str("skillName"); n != "" {
			return tr("Loaded ", "加载 "), n, ""
		}
		return tr("Loaded", "加载"), tr(" a skill", "技能"), ""
	case "read_skill_resource":
		if n := in.str("resourceName"); n != "" {
			return tr("Read ", "读取 "), n, ""
		}
		return tr("Read", "读取"), tr(" a skill resource", "技能资源"), ""
	case "run_skill_script":
		if n := in.str("scriptName"); n != "" {
			return tr("Ran ", "运行 "), n, ""
		}
		return tr("Ran", "运行"), tr(" a skill script", "技能脚本"), ""
	case "todos_add":
		return tr("Added", "添加"), tr(" a todo", "待办"), ""
	case "todos_complete":
		return tr("Completed", "完成"), tr(" a todo", "待办"), ""
	case "todos_remove":
		return tr("Removed", "移除"), tr(" a todo", "待办"), ""
	case "todos_get_remaining":
		return tr("Read", "读取"), tr(" the remaining todos", "未完成待办"), ""
	case "todos_get_all":
		return tr("Read", "读取"), tr(" the todos", "待办列表"), ""
	case "mode_get":
		return tr("Read", "读取"), tr(" the agent mode", "Agent 模式"), ""
	case "mode_set":
		return tr("Changed", "切换"), tr(" the agent mode", "Agent 模式"), ""
	case "file_memory_read", "file_memory_write", "file_memory_delete",
		"file_memory_ls", "file_memory_grep", "file_memory_replace", "file_memory_replace_lines":
		return tr("Used", "使用"), tr(" file memory", "文件记忆"), ""
	case "memory_read":
		if n := in.str("name"); n != "" {
			return tr("Read memory ", "读取记忆 "), n, ""
		}
		return tr("Read", "读取"), tr(" a memory note", "记忆条目"), ""
	case "memory_search":
		if q := oneLineText(in.str("query"), 60); q != "" {
			return tr("Searched memory for ", "搜索记忆 "), q, ""
		}
		return tr("Searched", "搜索"), tr(" memory", "记忆"), ""
	case "memory_list":
		return tr("Listed", "列出"), tr(" memory notes", "记忆条目"), ""
	case "memory_write":
		if n := in.str("name"); n != "" {
			return tr("Saved memory ", "保存记忆 "), n, ""
		}
		return tr("Saved", "保存"), tr(" a memory note", "记忆条目"), ""
	case "memory_delete":
		if n := in.str("name"); n != "" {
			return tr("Deleted memory ", "删除记忆 "), n, ""
		}
		return tr("Deleted", "删除"), tr(" a memory note", "记忆条目"), ""
	}
	return "Called ", name, ""
}

// browserArgs reads the ref and selector of a browser_click or browser_type
// call. The arguments are short, so they are decoded whole.
func browserArgs(args string) (ref int, selector string) {
	var in struct {
		Ref      int    `json:"ref"`
		Selector string `json:"selector"`
	}
	_ = json.Unmarshal([]byte(args), &in)
	return in.Ref, in.Selector
}
