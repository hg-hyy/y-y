// Plan artifacts (G-04): a plan-mode reply is written to the chat's workspace
// under .yy/plans and shown under the answer as a card with the proposed
// change inline. Approving the card turns plan mode off and starts a turn
// that carries the plan out; keeping it leaves plan mode on.
package app

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"yy/internal/applog"
	"yy/internal/shown"
	"yy/internal/ui/kit"
)

// The plan card's states.
const (
	planPending   = "pending"
	planApproved  = "approved"
	planDismissed = "dismissed"
)

// planDiffMaxLines is how many lines of a plan's diff block the card shows.
const planDiffMaxLines = 12

// planNote is the card a plan-mode reply carries: the plan file it was saved
// to, a short preview or the proposed diff, and whether it was approved.
type planNote struct {
	path    string
	title   string
	preview string
	diff    []previewLine
	more    int
	state   *ui.Signal[string]
}

// attachPlan writes a plan-mode reply to the chat's workspace as a plan file
// and gives the turn its card. It does nothing outside plan mode, for a turn
// that failed, or with no answer text.
func (a *app) attachPlan(t *turn) {
	if t == nil || t.mine || !a.planOn() || t.err.Peek() != "" {
		return
	}
	text := strings.TrimSpace(shown.StripFollowUps(t.text.Peek()))
	if text == "" {
		return
	}
	c := a.conversationByID(t.conv)
	if c == nil {
		return
	}
	root := strings.TrimSpace(a.folderFor(c).cwd)
	if root == "" {
		return
	}
	n := t.num
	if n <= 0 {
		n = t.id
	}
	dir := filepath.Join(root, ".yy", "plans")
	path := filepath.Join(dir, fmt.Sprintf("plan-%d-%d.md", c.id, n))
	body := "# Plan: " + convTitle(c.title.Peek()) + "\n\n" + text + "\n"
	if err := os.MkdirAll(dir, 0o755); err != nil {
		applog.Printf("plan file skipped: %v", err)
		return
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		applog.Printf("plan file skipped: %v", err)
		return
	}
	diff, more := planDiff(text)
	t.plan = &planNote{
		path:    path,
		title:   tr("Plan ready", "计划已就绪"),
		preview: previewOf(text),
		diff:    diff,
		more:    more,
		state:   ui.NewSignal(planPending),
	}
}

// planDiff pulls the proposed change out of a plan: the first fenced diff or
// patch block becomes preview lines marked + and -, and lines past the card's
// limit are counted in more.
func planDiff(text string) (lines []previewLine, more int) {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	inBlock, lang := false, ""
	for _, raw := range strings.Split(text, "\n") {
		line := strings.TrimRight(raw, " \t")
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "```") {
			if !inBlock {
				inBlock, lang = true, strings.ToLower(strings.TrimSpace(strings.TrimPrefix(trimmed, "```")))
				continue
			}
			if lang == "diff" || lang == "patch" {
				break
			}
			inBlock, lang = false, ""
			continue
		}
		if !inBlock || (lang != "diff" && lang != "patch") {
			continue
		}
		pl := previewLine{Op: " ", Text: line}
		if strings.HasPrefix(line, "--- ") || strings.HasPrefix(line, "+++ ") {
			// The file headers of a unified diff are context, not removed
			// and added lines.
			pl = previewLine{Op: "·", Text: line}
		} else if line != "" {
			switch line[0] {
			case '+':
				pl = previewLine{Op: "+", Text: line[1:]}
			case '-':
				pl = previewLine{Op: "-", Text: line[1:]}
			case '@':
				pl = previewLine{Op: "·", Text: line}
			}
		}
		if pl.Text == "" && pl.Op == " " {
			continue
		}
		if len(lines) >= planDiffMaxLines {
			more++
			continue
		}
		pl.Text = clipPreviewLine(pl.Text)
		lines = append(lines, pl)
	}
	return lines, more
}

// planStateName is how the card names a plan's state.
func planStateName(state string) string {
	switch state {
	case planApproved:
		return tr("Approved", "已批准")
	case planDismissed:
		return tr("Kept", "已保留")
	}
	return tr("Awaiting approval", "待批准")
}

// planCard is the card under a plan-mode reply: the plan file, the proposed
// change as an inline diff when the plan carries one, and the buttons to
// approve it or keep planning.
func (a *app) planCard(t *turn, p *planNote) {
	ui.Column().Style(s.Width(s.Fill), s.Radius(12), s.Background(bgCard), s.BorderWidth(1),
		s.BorderColor(fgBorder), s.Padding(11, 12), s.Gap(8)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Icon(kit.FileIcon).Style(s.FontSize(15), s.TextColor(fgAccent))
			ui.Text(p.title).Style(s.FontSize(13), s.FontWeight(s.Medium), s.TextColor(fgText), s.Shrink(1))
			ui.Text(func() string { return planStateName(p.state.Get()) }).
				Style(s.FontSize(10), s.Padding(2, 7), s.Radius(999), s.Background(bgField),
					s.TextColor(func() s.Color {
						if p.state.Get() == planApproved {
							return fgAccent
						}
						return fgMuted
					}))
			ui.Spacer()
		})
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6)).Children(func() {
			ui.Text(filepath.Base(p.path)).Style(s.FontSize(11.5), s.TextColor(fgMuted), s.MaxLines(1))
			ui.Text(shortPath(p.path)).Style(s.FontSize(10.5), s.TextColor(fgFaint), s.MaxLines(1),
				s.Ellipsis("…"), s.Grow(1), s.MinWidth(0))
		})
		ui.Show(func() bool { return len(p.diff) > 0 }, func() {
			ui.Column().Style(s.Width(s.Fill), s.Background(bgField), s.BorderWidth(1),
				s.BorderColor(fgBorder), s.Radius(8), s.Padding(7, 9), s.Gap(1)).Children(func() {
				ui.ScrollView().Style(s.MaxHeight(132)).Children(func() {
					ui.Column().Style(s.Width(s.Fill), s.Gap(1)).Children(func() {
						for _, l := range p.diff {
							ui.Text(l.Op+" "+l.Text).Style(s.Font("monospace"), s.FontSize(11.5),
								s.TextColor(func() s.Color {
									switch l.Op {
									case "-":
										return fgDanger
									case "+":
										return fgAccent
									}
									return fgText
								}), s.NoWrap(true), s.MaxLines(1))
						}
					})
				})
				ui.Show(func() bool { return p.more > 0 }, func() {
					ui.Text(fmt.Sprintf(tr("… %d more lines not shown", "…… 另有 %d 行未显示"), p.more)).
						Style(s.FontSize(11), s.TextColor(fgFaint), s.MaxLines(1))
				}, nil)
			})
		}, func() {
			ui.Show(func() bool { return p.preview != "" }, func() {
				ui.Text(p.preview).Style(s.Width(s.Fill), s.Padding(8, 10), s.Radius(8),
					s.Background(bgField), s.Font("monospace"), s.FontSize(11),
					s.TextColor(fgMuted), s.MaxLines(4))
			}, nil)
		})
		ui.Show(func() bool { return p.state.Get() == planPending }, func() {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6)).Children(func() {
				ui.PrimaryButton(tr("Approve and run", "批准并执行")).OnClick(func() { a.approvePlan(t, p) })
				ui.Button(tr("Keep planning", "继续规划")).OnClick(func() { a.dismissPlan(p) })
				ui.Button(tr("Open plan", "打开计划")).OnClick(func() { a.showInPanel(p.path) })
			})
		}, func() {
			ui.Text(func() string {
				if p.state.Get() == planApproved {
					return tr("Approved: plan mode is off and yy is carrying the plan out.",
						"已批准：规划模式已关闭，yy 正在执行该计划。")
				}
				return tr("Kept for later: plan mode stays on. Approve it here when ready, or turn plan mode off with /plan off.",
					"已保留：规划模式保持开启。准备好后在此批准，或用 /plan off 关闭规划模式。")
			}).Style(s.FontSize(11.5), s.TextColor(fgMuted), s.MaxLines(2))
		})
	})
}

// approvePlan turns plan mode off, dismisses the chat's other waiting plan
// cards and starts the turn that carries the plan out.
func (a *app) approvePlan(t *turn, p *planNote) {
	if t == nil || p == nil || p.state.Peek() != planPending {
		return
	}
	if a.busy.Peek() {
		a.toast(tr("A run is in flight: wait for it to finish, then approve the plan.",
			"有任务正在进行：请等待完成后再批准计划。"))
		return
	}
	c := a.conversationByID(t.conv)
	if c == nil {
		return
	}
	p.state.Set(planApproved)
	a.dismissOtherPlans(c, p)
	if a.planMode.Peek() {
		a.planMode.Set(false)
		a.rebuildChatModels()
	}
	if a.cur != c {
		a.openConversation(c)
	}
	a.beginSendIn(c, planRunPrompt(p.path))
}

// dismissPlan keeps the plan card without running it: plan mode stays on.
func (a *app) dismissPlan(p *planNote) {
	if p == nil || p.state.Peek() != planPending {
		return
	}
	p.state.Set(planDismissed)
	a.toast(tr("Plan kept; plan mode stays on.", "已保留计划；规划模式保持开启。"))
}

// dismissOtherPlans marks the chat's other waiting plan cards as kept, so an
// older plan cannot be approved after plan mode is gone.
func (a *app) dismissOtherPlans(c *conversation, keep *planNote) {
	seen := map[*turn]bool{}
	mark := func(turns []*turn) {
		for _, t := range turns {
			if seen[t] {
				continue
			}
			seen[t] = true
			if t.plan != nil && t.plan != keep && t.plan.state.Peek() == planPending {
				t.plan.state.Set(planDismissed)
			}
		}
	}
	mark(a.turns.Peek())
	if c != nil {
		mark(c.turns)
	}
}

// planRunPrompt is the message the approved plan runs with: it names the
// plan file so the model reads it with the normal tools now mounted.
func planRunPrompt(path string) string {
	return tr("The plan is approved. Carry it out now, following the plan file ", "计划已批准，请现在开始执行。计划文件：") + path +
		tr(". Read the plan first if you need to, verify each step as the plan says, and report what changed.",
			"。如需可先读取该文件；请按计划中写明的方式验证每一步，并汇报改动。")
}
