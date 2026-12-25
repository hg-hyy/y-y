package app

import (
	"encoding/json"
	"fmt"
	"net/url"
	"strings"

	"yy/internal/mcp"
)

// describeCall says a tool call the way a step reads: "Read example.com", with
// the argument in bold.
func describeCall(name, args string) (lead, strong, tail string) {
	if server, toolName, ok := mcp.ParseToolName(name); ok {
		if toolName == mcp.GatewayCallTool {
			// The call gateway names the real tool in its arguments, so the
			// step shows that tool rather than the gateway itself.
			var in struct {
				Tool string `json:"tool"`
			}
			if json.Unmarshal([]byte(args), &in) == nil && strings.TrimSpace(in.Tool) != "" {
				return tr("Called ", "调用 "), server + " " + strings.TrimSpace(in.Tool), ""
			}
		}
		return tr("Called ", "调用 "), server + " " + toolName, ""
	}
	if lead, strong, tail, ok := describeDesktopCall(name, args); ok {
		return lead, strong, tail
	}
	var in struct {
		URL          string   `json:"url"`
		Query        string   `json:"query"`
		ChatID       string   `json:"chat_id"`
		Host         string   `json:"host"`
		Expression   string   `json:"expression"`
		Command      string   `json:"command"`
		Path         string   `json:"path"`
		SkillName    string   `json:"skillName"`
		ResourceName string   `json:"resourceName"`
		ScriptName   string   `json:"scriptName"`
		Question     string   `json:"question"`
		Questions    []string `json:"questions"`
		Selector     string   `json:"selector"`
		Ref          int      `json:"ref"`
		Script       string   `json:"script"`
		Name         string   `json:"name"`
		Op           string   `json:"op"`
		Group        string   `json:"group"`
	}
	_ = json.Unmarshal([]byte(args), &in)
	switch name {
	case "bash":
		if cmd := oneLineText(in.Command, 90); cmd != "" {
			return tr("Ran ", "运行 "), cmd, ""
		}
		return tr("Ran", "运行"), tr(" a command", "命令"), ""
	case "bash_async":
		if cmd := oneLineText(in.Command, 90); cmd != "" {
			return tr("Started ", "启动 "), cmd, tr(" in the background", "（后台）")
		}
		return tr("Started", "启动"), tr(" a background command", "后台命令"), ""
	case "task_status":
		return tr("Checked", "查看"), tr(" the background tasks", "后台任务"), ""
	case "task_stop":
		return tr("Stopped", "停止"), tr(" a background task", "后台任务"), ""
	case "read_file":
		if in.Path == "" {
			return tr("Read", "读取"), tr(" a file", "文件"), ""
		}
		return tr("Read ", "读取 "), in.Path, ""
	case "write_file":
		if in.Path == "" {
			return tr("Wrote", "写入"), tr(" a file", "文件"), ""
		}
		return tr("Wrote ", "写入 "), in.Path, ""
	case "edit_file":
		if in.Path == "" {
			return tr("Edited", "编辑"), tr(" a file", "文件"), ""
		}
		return tr("Edited ", "编辑 "), in.Path, ""
	case "open_artifact":
		if in.Path == "" {
			return tr("Opened", "打开"), tr(" a file", "文件"), ""
		}
		return tr("Opened ", "打开 "), in.Path, ""
	case "fetch_url":
		host := in.URL
		if u, err := url.Parse(in.URL); err == nil {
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
		if in.Expression == "" {
			return tr("Calculated", "计算"), tr(" an expression", "表达式"), ""
		}
		return tr("Calculated ", "计算 "), in.Expression, ""
	case "search_chats":
		if id := oneLineText(in.ChatID, 80); id != "" {
			return tr("Read chat ", "读取会话 "), id, ""
		}
		if q := oneLineText(in.Query, 80); q != "" {
			return tr("Searched chats for ", "搜索聊天记录 "), q, ""
		}
		return tr("Searched", "搜索"), tr(" the chats", "聊天记录"), ""
	case "web_search":
		if q := oneLineText(in.Query, 80); q != "" {
			return tr("Searched for ", "搜索 "), q, ""
		}
		return tr("Searched", "搜索"), tr(" the web", "网络"), ""
	case "browser_open":
		host := in.URL
		if u, err := url.Parse(in.URL); err == nil && u.Host != "" {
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
		if t := browserTargetText(in.Ref, in.Selector); t != "" {
			return tr("Clicked ", "点击 "), t, ""
		}
		return tr("Clicked", "点击"), tr(" an element", "元素"), ""
	case "browser_type":
		if t := browserTargetText(in.Ref, in.Selector); t != "" {
			return tr("Typed into ", "输入到 "), t, ""
		}
		return tr("Typed", "输入"), tr(" into a field", "输入框"), ""
	case "browser_eval":
		if s := oneLineText(in.Script, 70); s != "" {
			return tr("Ran ", "运行 "), s, ""
		}
		return tr("Ran", "运行"), tr(" a script", "脚本"), ""
	case "now":
		return tr("Checked", "查看"), tr(" the time", "时间"), ""
	case "ssh":
		if in.Host != "" {
			if cmd := oneLineText(in.Command, 70); cmd != "" {
				return tr("Ran ", "运行 "), cmd, tr(" on ", " @ ") + in.Host
			}
			return tr("Connected to ", "连接到 "), in.Host, ""
		}
		return tr("Ran", "运行"), tr(" a remote command", "远程命令"), ""
	case "ssh_file":
		on := ""
		if in.Host != "" {
			on = tr(" on ", " @ ") + in.Host
		}
		switch strings.ToLower(strings.TrimSpace(in.Op)) {
		case "write":
			if in.Path != "" {
				return tr("Wrote ", "写入 "), in.Path, on
			}
			return tr("Wrote", "写入"), tr(" a remote file", "远程文件"), on
		case "list":
			if in.Path != "" {
				return tr("Listed ", "列出 "), in.Path, on
			}
			return tr("Listed", "列出"), tr(" a remote folder", "远程目录"), on
		default:
			if in.Path != "" {
				return tr("Read ", "读取 "), in.Path, on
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
		if n := oneLineText(in.Name, 60); n != "" {
			return tr("Installed skill ", "安装技能 "), n, ""
		}
		return tr("Installed", "安装"), tr(" a skill", "技能"), ""
	case "mcp_add":
		if n := oneLineText(in.Name, 60); n != "" {
			return tr("Added MCP server ", "添加 MCP 服务器 "), n, ""
		}
		return tr("Added", "添加"), tr(" an MCP server", "MCP 服务器"), ""
	case "research":
		if q := oneLineText(in.Question, 70); q != "" {
			return tr("Researched ", "研究 "), q, ""
		}
		return tr("Researched", "研究"), tr(" a question", "问题"), ""
	case "fanout":
		if n := len(in.Questions); n > 0 {
			return tr("Researched ", "并行研究 "), fmt.Sprintf(tr("%d questions", "%d 个问题"), n), tr(" in parallel", "")
		}
		return tr("Researched", "并行研究"), tr(" questions", "问题"), tr(" in parallel", "")
	case "request_tools":
		if g := oneLineText(in.Group, 60); g != "" {
			return tr("Unlocked MCP group ", "解锁 MCP 分组 "), g, ""
		}
		return tr("Listed", "查看"), tr(" the MCP tool groups", "MCP 工具分组"), ""
	case "load_skill":
		if in.SkillName == "" {
			return tr("Loaded", "加载"), tr(" a skill", "技能"), ""
		}
		return tr("Loaded ", "加载 "), in.SkillName, ""
	case "read_skill_resource":
		if in.ResourceName == "" {
			return tr("Read", "读取"), tr(" a skill resource", "技能资源"), ""
		}
		return tr("Read ", "读取 "), in.ResourceName, ""
	case "run_skill_script":
		if in.ScriptName == "" {
			return tr("Ran", "运行"), tr(" a skill script", "技能脚本"), ""
		}
		return tr("Ran ", "运行 "), in.ScriptName, ""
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
		if in.Name != "" {
			return tr("Read memory ", "读取记忆 "), in.Name, ""
		}
		return tr("Read", "读取"), tr(" a memory note", "记忆条目"), ""
	case "memory_search":
		if q := oneLineText(in.Query, 60); q != "" {
			return tr("Searched memory for ", "搜索记忆 "), q, ""
		}
		return tr("Searched", "搜索"), tr(" memory", "记忆"), ""
	case "memory_list":
		return tr("Listed", "列出"), tr(" memory notes", "记忆条目"), ""
	case "memory_write":
		if in.Name != "" {
			return tr("Saved memory ", "保存记忆 "), in.Name, ""
		}
		return tr("Saved", "保存"), tr(" a memory note", "记忆条目"), ""
	case "memory_delete":
		if in.Name != "" {
			return tr("Deleted memory ", "删除记忆 "), in.Name, ""
		}
		return tr("Deleted", "删除"), tr(" a memory note", "记忆条目"), ""
	}
	return "Called ", name, ""
}
