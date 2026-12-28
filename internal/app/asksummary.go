// The ask_user summary card: under the step the chat keeps what the
// question offered and what the person answered — the options with the
// chosen ones marked, words of their own, or that the question was
// dismissed. It is built from the call's arguments and result, so a
// restored chat shows the same card as the live one.
package app

import (
	"encoding/json"
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"yy/internal/audit"
	"yy/internal/tools"
	"yy/internal/ui/kit"
)

// askCardStep is one question of the summary card with the answer given to
// it: the options picked and the person's own words, or skipped.
type askCardStep struct {
	question string
	options  []askOption
	picked   []int
	custom   string
	multi    bool
	skipped  bool
}

// askCard is the summary card of one ask_user call.
type askCard struct {
	steps     []askCardStep
	note      string
	dismissed bool
}

// buildAskCard reads the summary card out of an ask_user step's detail:
// its arguments say what was asked, its result what was answered. It
// reports false when the result is not an answer (a stopped run, a timeout,
// a headless call) or the arguments cannot be read, so the step keeps its
// plain note line.
func buildAskCard(d stepDetail) (askCard, bool) {
	result := strings.TrimSpace(d.Result)
	dismissed := result == userAskDismissed
	if !dismissed && !strings.HasPrefix(result, userAskAnswered) {
		return askCard{}, false
	}
	var in tools.AskUserInput
	if err := json.Unmarshal([]byte(d.args()), &in); err != nil {
		return askCard{}, false
	}
	steps, err := askUserSteps(in)
	if err != nil {
		return askCard{}, false
	}
	card := askCard{dismissed: dismissed, note: askChoiceNote(result)}
	if dismissed {
		for _, st := range steps {
			card.steps = append(card.steps, askCardStep{question: st.question, options: st.options, multi: st.multiSelect})
		}
		return card, true
	}
	answers, ok := askStepAnswers(steps, strings.TrimPrefix(result, userAskAnswered))
	if !ok {
		return askCard{}, false
	}
	for i, st := range steps {
		picked, custom := splitAskAnswer(st.options, answers[i])
		card.steps = append(card.steps, askCardStep{
			question: st.question,
			options:  st.options,
			picked:   picked,
			custom:   custom,
			multi:    st.multiSelect,
			skipped:  strings.TrimSpace(answers[i]) == "",
		})
	}
	// A single question carries the line saying what was chosen; several
	// questions show each answer beside its own question, so the line would
	// only repeat them.
	if len(steps) > 1 {
		card.note = ""
	}
	return card, true
}

// askStepAnswers splits an answer into one piece per question: a single
// question is the answer itself, several are the "N) question => answer"
// lines userAskCombined wrote.
func askStepAnswers(steps []askStep, answer string) ([]string, bool) {
	if len(steps) == 1 {
		return []string{answer}, true
	}
	lines := strings.Split(answer, "\n")
	if len(lines) != len(steps) {
		return nil, false
	}
	out := make([]string, len(steps))
	for i, ln := range lines {
		_, a, ok := splitAskStepLine(ln)
		if !ok {
			return nil, false
		}
		if a == "(skipped)" {
			a = ""
		}
		out[i] = a
	}
	return out, true
}

// splitAskAnswer reads one step's answer back into the options picked and
// the person's own words: the picked labels come first in the options'
// order, joined by the separator, and the typed words last.
func splitAskAnswer(opts []askOption, answer string) (picked []int, custom string) {
	rest := strings.TrimSpace(answer)
	if rest == "" {
		return nil, ""
	}
	sep := tr(", ", "、")
	for i, o := range opts {
		if o.label == "" || !strings.HasPrefix(rest, o.label) {
			continue
		}
		after := rest[len(o.label):]
		if after == "" {
			picked = append(picked, i)
			return picked, ""
		}
		if strings.HasPrefix(after, sep) {
			picked = append(picked, i)
			rest = strings.TrimSpace(after[len(sep):])
			if rest == "" {
				return picked, ""
			}
		}
	}
	return picked, rest
}

// stepAskSummary is the card under an ask_user step. Until the call's
// result arrives — or when the call was stopped, timed out or asked
// without anyone to answer — the step keeps its plain note line.
func (a *app) stepAskSummary(st *step) {
	ui.DynamicOn(func() stepDetail {
		if st.detail == nil {
			return stepDetail{}
		}
		return st.detail.Get()
	}, func(d stepDetail) {
		if st.tool == "ask_user" {
			if card, ok := buildAskCard(d); ok {
				a.askSummaryView(card)
				return
			}
		}
		ui.Show(func() bool { return st.note != nil && st.note.Get() != "" }, func() {
			ui.Text(func() string { return audit.MaskSecrets(st.note.Get(), false) }).
				Style(s.FontSize(12), s.TextColor(fgMuted), s.PaddingLeft(streamMarkCol+streamRowGap),
					s.MaxLines(maxAskSteps*2))
		})
	})
}

// askSummaryView is the card itself: each question with its options, the
// picked ones marked, typed words, and the line saying what was chosen or
// that the question was dismissed.
func (a *app) askSummaryView(c askCard) {
	ui.Column().Style(s.Width(s.Fill), s.PaddingLeft(streamMarkCol+streamRowGap)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Padding(10, 12), s.Radius(10), s.Background(bgField),
			s.BorderWidth(1), s.BorderColor(fgBorder), s.Gap(8)).Children(func() {
			for _, st := range c.steps {
				st := st
				ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
					ui.Text(audit.MaskSecrets(st.question, false)).
						Style(s.FontSize(12.5), s.FontWeight(s.Semibold), s.TextColor(fgText), s.TextAlign(s.Start))
					for i, opt := range st.options {
						askSummaryOption(i, opt, st)
					}
					if st.custom != "" {
						askSummaryCustom(st.custom)
					}
					if st.skipped {
						ui.Text(tr("(skipped)", "（未回答）")).
							Style(s.FontSize(11.5), s.TextColor(fgMuted), s.TextAlign(s.Start))
					}
				})
			}
			if c.note != "" {
				ui.Text(c.note).Style(s.FontSize(12), s.TextColor(fgMuted), s.MaxLines(maxAskSteps*2))
			}
		})
	})
}

// askSummaryOption is one option on the summary card: a radio or checkbox
// marker that is checked when the option was picked, the label, and the
// Recommended badge when the model suggested it.
func askSummaryOption(i int, opt askOption, st askCardStep) {
	picked := slices.Contains(st.picked, i)
	role := ui.RoleRadio
	if st.multi {
		role = ui.RoleCheckBox
	}
	ui.Row().Role(role).Checked(picked).Label(opt.label).
		Style(s.Align(s.Center), s.Gap(7), s.Width(s.Fill), s.Padding(3, 6), s.Radius(7),
			s.Background(func() s.Color {
				if picked {
					return bgFieldHover
				}
				return s.Transparent
			})).Children(func() {
		ui.Row().Style(s.Width(15), s.Height(15), s.Shrink(0), s.BorderWidth(1.5), s.Align(s.Center),
			s.Justify(s.Center), s.Background(bgCard),
			s.Radius(func() float32 {
				if st.multi {
					return 4
				}
				return 8
			}),
			s.BorderColor(func() s.Color {
				if picked {
					return fgAccent
				}
				return fgFaint
			})).Children(func() {
			if picked {
				ui.Icon(kit.DoneIcon).Style(s.FontSize(9), s.TextColor(fgAccent))
			}
		})
		ui.Text(opt.label).Style(s.FontSize(12.5), s.TextColor(func() s.Color {
			if picked {
				return fgText
			}
			return fgMuted
		}), s.MaxLines(1))
		if opt.recommended {
			askRecommendedBadge()
		}
	})
}

// askSummaryCustom is the person's own answer on the summary card.
func askSummaryCustom(text string) {
	label := tr("Your answer: ", "你的回答：") + text
	ui.Row().Role(ui.RoleText).Label(label).
		Style(s.Align(s.Center), s.Gap(7), s.Width(s.Fill), s.Padding(3, 6), s.Radius(7),
			s.Background(bgFieldHover)).Children(func() {
		ui.Icon(kit.DoneIcon).Style(s.FontSize(10), s.TextColor(fgAccent))
		ui.Text(label).Style(s.FontSize(12.5), s.TextColor(fgText), s.MaxLines(2))
	})
}
