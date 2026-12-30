package policy

import (
	"encoding/json"
	"strings"
)

// Explain returns the prohibition when the call crosses a red line, and nil
// otherwise. MCP, desktop and command tools are checked; other tools cannot
// carry a command.
func Explain(name, argsJSON string) *Prohibition {
	if p := explainMCP(name, argsJSON); p != nil {
		return p
	}
	if IsDesktopTool(name) {
		return explainDesktop(name, argsJSON)
	}
	if !IsCommandTool(name) {
		return nil
	}
	if p := explainTextDepth(commandText(argsJSON), 0, IsShellCommandTool(name)); p != nil {
		return p
	}
	return explainCLI(name, argsJSON)
}

// explainText applies the red lines to text that would run as a command,
// whether it is a shell command line or text about to be typed into another
// program through desktop_keyboard. A command started through Start-Process
// is expanded and judged as the command it would run.
func explainText(text string) *Prohibition {
	return explainTextDepth(text, 0, true)
}

// explainTextDepth is explainText with a recursion limit for nested
// Start-Process calls and a flag for commands that run on this computer
// (local shell or typed into a terminal): only those get the self-protection
// red line, because ssh's text runs on the remote host.
func explainTextDepth(text string, depth int, local bool) *Prohibition {
	if text == "" {
		return nil
	}
	if local {
		if p := selfKillProhibition(text); p != nil {
			return p
		}
	}
	// Fold executable suffixes and the IFS separator first so shutdown.exe,
	// format.com and rm${IFS}-rf${IFS}/ reach the same patterns as their
	// canonical spellings.
	text = normalizeCommandText(text)
	text, _ = resolvePSDynamic(text)
	for _, pattern := range IrreversiblePatterns {
		if pattern.MatchString(text) {
			return irreversible()
		}
	}
	if RmIsIrreversible(text) || RemoveItemIsIrreversible(text) ||
		findIsIrreversible(text) || xargsIsIrreversible(text) ||
		clearContentIsIrreversible(text) || dotNetDeleteIsIrreversible(text) ||
		pipelineDeleteIsIrreversible(text) {
		return irreversible()
	}
	if (SecretSourcePattern.MatchString(text) || yySecretReference(text)) && NetworkSinkPattern.MatchString(text) {
		return &Prohibition{
			Code:   "SECRET_EXFIL",
			Reason: "这条命令把本机凭据/私钥（含 yy 自己的 auth.json、config.json 等）读出来发往网络，属于数据外泄，无论谁批准都不能执行。",
			Alternative: "联调需要凭据时改用环境变量或工具自带的凭据配置，" +
				"不要把凭据内容拼进命令行或请求体。",
		}
	}
	if ProtectedConfigWrite(text) {
		return &Prohibition{
			Code:   "CONFIG_TAMPER",
			Reason: "这条命令会改写 yy 自己的配置或审批文件（~/.yy 下的 config.json、hooks.json、approvals.json、auth.json），无论谁批准都不能执行。",
			Alternative: "需要改设置时用设置面板或 yy 的命令（如 yy mcp）；需要装技能用 skill_install / yy skill；" +
				"不要用 shell 重定向、Set-Content 或脚本直接改这些文件。",
		}
	}
	if depth < 3 {
		for _, decoded := range decodedPayloads(text) {
			if p := explainTextDepth(decoded, depth+1, local); p != nil {
				return p
			}
		}
		for _, inner := range startProcessCommands(text) {
			if p := explainTextDepth(inner, depth+1, local); p != nil {
				return p
			}
		}
	}
	return nil
}

// commandText extracts the command text from a command tool's arguments. When
// the arguments are not a JSON object (raw text in tests or direct calls), the
// whole argument is the command. A JSON object without a command field has no
// command text and matches nothing.
func commandText(argsJSON string) string {
	trimmed := strings.TrimSpace(argsJSON)
	if trimmed == "" {
		return ""
	}
	var obj map[string]json.RawMessage
	if err := json.Unmarshal([]byte(trimmed), &obj); err != nil {
		return trimmed
	}
	for _, key := range []string{"command", "script", "code"} {
		raw, ok := obj[key]
		if !ok {
			continue
		}
		var s string
		if json.Unmarshal(raw, &s) == nil && strings.TrimSpace(s) != "" {
			return s
		}
	}
	return ""
}
