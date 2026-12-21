package app

import (
	"fmt"
	"strings"

	"yy/internal/approval"
	"yy/internal/compact"
	"yy/internal/memory"
	"yy/internal/tools"
)

// doctorCommand prints the configuration and environment yy is running in,
// without ever printing the API key. Each fact is one Markdown list item, so
// the chat view shows them as separate lines instead of one paragraph.
func (a *app) doctorCommand(cmd string) {
	var lines []string
	add := func(line string) { lines = append(lines, "- "+line) }
	cfgPath, err := configPath()
	if err != nil {
		cfgPath = "(unavailable: " + err.Error() + ")"
	}
	add(tr("Version: ", "版本：") + Version)
	add(tr("Config: ", "配置：") + cfgPath)
	if sh, err := a.shell(); err != nil {
		add(tr("Shell: none (", "Shell：无（") + err.Error() + ")")
	} else {
		add(tr("Shell: ", "Shell：") + sh.Label())
	}
	add(tr("Provider: ", "服务商：") + a.cfg.provider() + " (" + tr("API: ", "接口：") + a.cfg.apiLabel() + ")")
	window := a.cfg.contextWindow()
	if window <= 0 {
		window = compact.DefaultWindowTokens
	}
	add(fmt.Sprintf(tr("Model: %s (context window %d)", "模型：%s（上下文窗口 %d）"), a.cfg.Model, window))
	if a.cfg.ReasoningEffort != "" {
		add(tr("Reasoning effort: ", "思考强度：") + a.cfg.ReasoningEffort)
	}
	if strings.TrimSpace(a.cfg.APIKey) == "" {
		add(tr("API key: not set", "API 密钥：未设置"))
	} else {
		add(tr("API key: set", "API 密钥：已设置"))
	}
	add(fmt.Sprintf(tr("Approval: %s (%s)", "审批：%s（%s）"), modeTitle(a.mode()), a.mode().String()))
	sandbox := tr("Sandbox: ", "沙箱：") + sandboxName(a.cfg.sandboxMode().String())
	if a.mode() == approval.Unsafe {
		sandbox += tr(" (lifted by unsafe mode)", "（无限制模式下已解除）")
	}
	add(sandbox)
	if a.toolsMinimal() {
		add(tr("Tools: basic (", "工具：基础（") + strings.Join(a.toolNames(), ", ") + ")")
	} else {
		add(tr("Tools: full (", "工具：完整（") + strings.Join(a.toolNames(), ", ") + ")")
	}
	add(fmt.Sprintf(tr("MCP servers: %d of %d on (mount tools: %s)", "MCP 服务器：%d/%d 启用（挂载工具：%s）"), len(enabledMCPServers(a.cfg.MCPServers)), len(a.cfg.MCPServers), onOff(a.cfg.MCP.mountTools())))
	add(tr("Skills provider: ", "技能来源：") + onOff(a.cfg.Skills.provider()))
	if a.cfg.Compaction.enabled() {
		add(fmt.Sprintf(tr("Compaction: on (auto at %d%% of the window)", "上下文压缩：开（达到窗口 %d%% 时自动压缩）"), a.cfg.Compaction.threshold()))
		if a.cfg.Compaction.tiers() {
			add(fmt.Sprintf(tr("Compaction tiers: on (prune %d%% / summarize %d%% / collapse %d%%, protect %d turns)",
				"上下文压缩分层：开（%d%% 剪枝 / %d%% 总结 / %d%% 硬收敛，保护 %d 轮）"),
				a.cfg.Compaction.prunePercent(), a.cfg.Compaction.summaryPercent(),
				a.cfg.Compaction.collapsePercent(), a.cfg.Compaction.protectTurns()))
		} else {
			add(tr("Compaction tiers: off (single summary threshold)", "上下文压缩分层：关（单阈值摘要）"))
		}
	} else {
		add(tr("Compaction: off", "上下文压缩：关"))
	}
	ext := a.cfg.Extensions
	add(fmt.Sprintf(tr("Extensions: todo=%s plan=%s file_memory=%s llm_classifier=%s otel=%s", "扩展：todo=%s plan=%s file_memory=%s llm_classifier=%s otel=%s"),
		onOff(ext.todo()), onOff(ext.plan()), onOff(ext.fileMemory()), onOff(ext.llmClassifier()), onOff(ext.otel())))
	if root, err := memoryRoot(); err != nil {
		add(tr("Memory: unavailable (", "长期记忆：不可用（") + err.Error() + ")")
	} else {
		store := memory.New(root)
		project := ""
		if f := a.folderFor(a.cur); f.project != "" {
			project = f.project
		}
		global, proj := store.Counts(project)
		line := fmt.Sprintf(tr("Memory: %s (global %d, project %d)", "长期记忆：%s（全局 %d，项目 %d）"), onOff(a.cfg.memoryOn()), global, proj)
		if project != "" {
			line += " " + memoryDirPath(store, memory.Project, project)
		}
		add(line)
	}
	h := a.cfg.Hooks
	add(fmt.Sprintf(tr("Hooks: on_session_start=%s pre_bash=%s pre_tool=%s post_tool=%s post_bash=%s pre_compact=%s post_turn=%s", "钩子：on_session_start=%s pre_bash=%s pre_tool=%s post_tool=%s post_bash=%s pre_compact=%s post_turn=%s"),
		onOff(h.OnSessionStart != ""), onOff(h.PreBash != ""), onOff(h.PreTool != ""), onOff(h.PostTool != ""),
		onOff(h.PostBash != ""), onOff(h.PreCompact != ""), onOff(h.PostTurn != "")))
	enabled := 0
	for _, s := range a.schedules {
		if s.Enabled {
			enabled++
		}
	}
	add(fmt.Sprintf(tr("Scheduled prompts: %d (%d on)", "定时任务：%d（启用 %d）"), len(a.schedules), enabled))
	add(tr("Sessions: ", "会话目录：") + a.sessionRoot())
	add(tr("File history: ", "文件历史：") + tools.DefaultHistoryDir())
	files, bytes := tools.ScriptStoreUsage(scriptStoreRoot())
	add(fmt.Sprintf(tr("Script store: %d files, %s (max %s)", "脚本存储：%d 个文件，%s（上限 %s）"),
		files, humanSize(bytes), humanSize(tools.ScriptMaxStoreBytes)))
	trusted, total := 0, 0
	if a.projects != nil {
		for _, p := range a.projects.Peek() {
			total++
			if p.trusted {
				trusted++
			}
		}
	}
	add(fmt.Sprintf(tr("Trusted folders: %d of %d", "受信任目录：%d / %d"), trusted, total))
	a.notice(cmd, strings.Join(lines, "\n"))
}
