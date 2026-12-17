// The sandbox rules part of the security page: the person's own rules in
// ~/.yy/sandbox_rules.json (add, remove, clear, confirm a file changed
// outside yy), a preview of what the rules say about a path, the full
// effective table behind a checkbox, and the standing allows that keep a call
// allowed across sessions.
package app

import (
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"yy/internal/applog"
	"yy/internal/approval"
	"yy/internal/audit"
	"yy/internal/sandbox"
)

// ruleForm is the form state and refresh counter of the rules section.
type ruleForm struct {
	path    *ui.Signal[string]
	op      *ui.Signal[string]
	verdict *ui.Signal[string]
	check   *ui.Signal[string]
	rev     *ui.Signal[int]
	showAll *ui.Signal[bool]
}

func newRuleForm() ruleForm {
	return ruleForm{
		path:    ui.NewSignal(""),
		op:      ui.NewSignal("read"),
		verdict: ui.NewSignal("ask"),
		check:   ui.NewSignal(""),
		rev:     ui.NewSignal(0),
		showAll: ui.NewSignal(false),
	}
}

// activeRoot is the workspace folder of the chat on show, or the default
// workspace folder; the rules section judges a path against it.
func (a *app) activeRoot() string {
	if a.cur != nil {
		if p := a.projectByID(a.cur.proj); p != nil && p.path != "" {
			if a.cur.worktree != "" {
				return a.cur.worktree
			}
			return p.path
		}
	}
	return defaultWorkspace()
}

func ruleOp(s string) sandbox.Op {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "write":
		return sandbox.OpWrite
	case "delete":
		return sandbox.OpDelete
	}
	return sandbox.OpRead
}

func userRuleLine(r sandbox.UserRule) string {
	line := r.ID + "  " + r.Op + " " + r.Verdict + "  " + r.Path
	if r.Note != "" {
		line += "  (" + r.Note + ")"
	}
	return line
}

func effectiveRuleLine(r sandbox.Rule) string {
	line := "[" + r.Source + "] " + r.ID + "  " + r.Op.String() + " " + r.Verdict.String() + "  " + r.Path
	if r.Note != "" {
		line += "  (" + r.Note + ")"
	}
	return line
}

// settingsRules is the sandbox rules section of the security page.
func (a *app) settingsRules() {
	ui.Text(tr("Sandbox rules", "沙箱规则")).Style(s.FontSize(12), s.TextColor(fgMuted))
	ui.Text(tr("Every file operation is checked against the rule table: floor rules (built in, never loosened), your rules in ~/.yy/sandbox_rules.json (signed by yy) and presets. A rule file yy did not sign is ignored until you confirm it.",
		"每个文件操作都会查规则表：floor 规则（内置，不可放宽）、~/.yy/sandbox_rules.json 中你自己的规则（由 yy 签名）与预设。在 yy 之外改动的规则文件不会生效，直到你确认。")).
		Style(s.FontSize(11.5), s.TextColor(fgFaint))
	ui.Dynamic(func() {
		_ = a.rules.rev.Get()
		rules, signed, err := sandbox.UserRules()
		if err != nil {
			ui.Text(err.Error()).Style(s.FontSize(11.5), s.TextColor(fgDanger), s.MaxLines(2))
		}
		if !signed {
			ui.Text(tr("sandbox_rules.json was changed outside yy and is ignored. Confirm these rules to let them apply:",
				"sandbox_rules.json 在 yy 之外被改动，目前不会生效。确认以下规则后才会生效：")).
				Style(s.FontSize(11.5), s.TextColor(fgDanger))
			for _, r := range rules {
				ui.Text(userRuleLine(r)).Style(s.FontSize(11), s.TextColor(fgMuted), s.MaxLines(1))
			}
			ui.Button(tr("Confirm rules", "确认规则")).OnClick(a.confirmRules)
		} else if len(rules) == 0 {
			ui.Text(tr("No rules of your own yet.", "还没有自定义规则。")).Style(s.FontSize(11.5), s.TextColor(fgFaint))
		} else {
			for _, r := range rules {
				rule := r
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
					ui.Text("· "+userRuleLine(rule)).Style(s.FontSize(11.5), s.TextColor(fgMuted),
						s.MaxLines(1), s.MinWidth(0), s.Grow(1))
					ui.Button(tr("Delete", "删除")).OnClick(func() { a.removeRule(rule.ID) })
				})
			}
			ui.Button(tr("Clear rules", "清空规则")).OnClick(a.clearRules)
		}
		// Add form: the path, the operation and the verdict.
		ui.Row().Style(s.Width(s.Fill), s.Align(s.End), s.Gap(8), s.PaddingTop(4)).Children(func() {
			ui.Column().Style(s.Gap(4), s.Grow(1), s.MinWidth(0)).Children(func() {
				ui.Text(tr("Path pattern", "路径模式")).Style(s.FontSize(11), s.TextColor(fgFaint))
				ui.TextInput(a.rules.path).Placeholder(`C:/data/**`).Style(s.Height(30), s.Padding(4, 9), s.Radius(9),
					s.Background(bgField), s.BorderWidth(1), s.BorderColor(fgBorder), s.FontSize(12), s.TextColor(fgText))
			})
			ui.Column().Style(s.Gap(4), s.Width(96)).Children(func() {
				ui.Text(tr("Operation", "操作")).Style(s.FontSize(11), s.TextColor(fgFaint))
				ui.SelectNamed(a.rules.op, []string{"read", "write", "delete"}, func(v string) string { return v }).
					Style(s.Height(30), s.Radius(9), s.Padding(4, 9), s.Background(bgField),
						s.BorderWidth(1), s.BorderColor(fgBorder), s.FontSize(12))
			})
			ui.Column().Style(s.Gap(4), s.Width(96)).Children(func() {
				ui.Text(tr("Verdict", "裁决")).Style(s.FontSize(11), s.TextColor(fgFaint))
				ui.SelectNamed(a.rules.verdict, []string{"allow", "ask", "deny"}, func(v string) string { return v }).
					Style(s.Height(30), s.Radius(9), s.Padding(4, 9), s.Background(bgField),
						s.BorderWidth(1), s.BorderColor(fgBorder), s.FontSize(12))
			})
			ui.Button(tr("Add rule", "添加规则")).OnClick(a.addRule)
			ui.Button(tr("Check path", "检查路径")).OnClick(a.checkRulePath)
		})
		ui.Show(func() bool { return a.rules.check.Get() != "" }, func() {
			ui.Text(func() string { return a.rules.check.Get() }).
				Style(s.FontSize(11.5), s.TextColor(fgMuted), s.MaxLines(3))
		})
		ui.Text(tr("Patterns accept ~, %VARS%, * and **; a relative path is inside the workspace folder. Check path runs the rules for the mode on show.",
			"模式支持 ~、%VARS%、* 与 **；相对路径位于工作区目录内。检查路径按当前模式运行规则表。")).
			Style(s.FontSize(11), s.TextColor(fgFaint))
		ui.Checkbox(a.rules.showAll, tr("Show all effective rules", "显示全部生效规则"))
		ui.Show(func() bool { return a.rules.showAll.Get() }, func() {
			root := a.activeRoot()
			for _, r := range sandbox.EffectiveRules(root) {
				ui.Text(effectiveRuleLine(r)).Style(s.FontSize(10.5), s.TextColor(fgMuted), s.MaxLines(1))
			}
		})
	})
	ui.Text(tr("Standing allows", "始终允许（跨会话）")).Style(s.FontSize(12), s.TextColor(fgMuted), s.PaddingTop(6))
	ui.Text(tr("Calls you chose to always allow outside the file tools, kept in ~/.yy/standing_rules.json (signed by yy). Red lines and dangerous calls still always ask.",
		"你在文件工具之外选择始终允许的调用，保存在 ~/.yy/standing_rules.json（由 yy 签名）。红线与危险调用仍会询问。")).
		Style(s.FontSize(11.5), s.TextColor(fgFaint))
	ui.Dynamic(func() {
		_ = a.rules.rev.Get()
		keys, signed, err := approval.StandingKeys()
		if err != nil {
			ui.Text(err.Error()).Style(s.FontSize(11.5), s.TextColor(fgDanger), s.MaxLines(2))
		}
		if !signed {
			ui.Text(tr("standing_rules.json was changed outside yy and is ignored.", "standing_rules.json 在 yy 之外被改动，目前不会生效。")).
				Style(s.FontSize(11.5), s.TextColor(fgDanger))
			ui.Button(tr("Clear standing allows", "清空始终允许")).OnClick(a.clearStanding)
			return
		}
		if len(keys) == 0 {
			ui.Text(tr("Nothing is allowed across sessions.", "没有跨会话允许的调用。")).Style(s.FontSize(11.5), s.TextColor(fgFaint))
			return
		}
		for _, k := range keys {
			key := k
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
				ui.Text("· "+key).Style(s.FontSize(11.5), s.TextColor(fgMuted), s.MaxLines(1), s.MinWidth(0), s.Grow(1))
				ui.Button(tr("Forget", "取消允许")).OnClick(func() { a.removeStanding(key) })
			})
		}
		ui.Button(tr("Clear standing allows", "清空始终允许")).OnClick(a.clearStanding)
	})
}

func (a *app) rulesChanged() {
	a.rules.rev.Set(a.rules.rev.Get() + 1)
}

func (a *app) addRule() {
	rule := sandbox.UserRule{
		Path:    strings.TrimSpace(a.rules.path.Peek()),
		Op:      strings.ToLower(strings.TrimSpace(a.rules.op.Peek())),
		Verdict: strings.ToLower(strings.TrimSpace(a.rules.verdict.Peek())),
	}
	if err := sandbox.AddUserRule(rule); err != nil {
		applog.Printf("sandbox rule not added: %v", err)
		a.toast(tr("Could not add the rule: ", "无法添加规则：") + err.Error())
		return
	}
	a.rules.path.Set("")
	a.rules.check.Set("")
	a.rulesChanged()
	a.auditCurrent(audit.TypeApproval, "rule", "added", rule.Op+" "+rule.Verdict+" "+rule.Path)
	a.toast(tr("Added rule: ", "已添加规则：") + rule.Op + " " + rule.Verdict + " " + rule.Path)
}

func (a *app) removeRule(id string) {
	if err := sandbox.RemoveUserRule(id); err != nil {
		applog.Printf("sandbox rule not removed: %v", err)
		a.toast(tr("Could not remove the rule: ", "无法删除规则：") + err.Error())
		return
	}
	a.rulesChanged()
	a.auditCurrent(audit.TypeApproval, "rule", "removed", id)
	a.toast(tr("Removed rule ", "已删除规则 ") + id)
}

func (a *app) clearRules() {
	if err := sandbox.ClearUserRules(); err != nil {
		applog.Printf("sandbox rules not cleared: %v", err)
		a.toast(tr("Could not clear the rules: ", "无法清空规则：") + err.Error())
		return
	}
	a.rulesChanged()
	a.auditCurrent(audit.TypeApproval, "rule", "cleared", "")
	a.toast(tr("Cleared your sandbox rules.", "已清空自定义沙箱规则。"))
}

func (a *app) confirmRules() {
	if err := sandbox.ConfirmUserRules(); err != nil {
		applog.Printf("sandbox rules not confirmed: %v", err)
		a.toast(tr("Could not confirm the rules: ", "无法确认规则：") + err.Error())
		return
	}
	a.rulesChanged()
	a.auditCurrent(audit.TypeApproval, "rule", "confirmed", "")
	a.toast(tr("Sandbox rules confirmed.", "已确认沙箱规则。"))
}

func (a *app) checkRulePath() {
	p := strings.TrimSpace(a.rules.path.Peek())
	if p == "" {
		a.rules.check.Set(tr("Type a path first.", "请先输入路径。"))
		return
	}
	root := a.activeRoot()
	mode := a.cfg.sandboxMode()
	if a.mode() == approval.Unsafe {
		mode = sandbox.Off
	}
	d := sandbox.NewRuleset(root).DecideForMode(mode, ruleOp(a.rules.op.Peek()), p)
	line := d.Verdict.String() + " · " + d.RuleID
	if d.Reason != "" {
		line += " · " + d.Reason
	}
	if root != "" {
		line = tr("Mode ", "模式 ") + mode.String() + " · " + line
	}
	a.rules.check.Set(line)
}

func (a *app) removeStanding(key string) {
	if err := approval.RemoveStanding(key); err != nil {
		applog.Printf("standing allow not removed: %v", err)
		a.toast(tr("Could not remove the standing allow: ", "无法删除始终允许：") + err.Error())
		return
	}
	a.rulesChanged()
	a.auditCurrent(audit.TypeApproval, "standing", "removed", key)
	a.toast(tr("Removed standing allow: ", "已删除始终允许：") + key)
}

func (a *app) clearStanding() {
	if err := approval.ClearStanding(); err != nil {
		applog.Printf("standing allows not cleared: %v", err)
		a.toast(tr("Could not clear the standing allows: ", "无法清空始终允许：") + err.Error())
		return
	}
	a.rulesChanged()
	a.auditCurrent(audit.TypeApproval, "standing", "cleared", "")
	a.toast(tr("Cleared the standing allows.", "已清空始终允许。"))
}
