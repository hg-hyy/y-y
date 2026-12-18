package app

import (
	"strings"
	"time"

	"github.com/egoist/mygo"

	"yy/internal/applog"
	"yy/internal/approval"
)

// notice is one desktop notification yy raises.
type notice struct {
	// ID names the kind of notice: a second notice of the same kind
	// replaces the one still on screen.
	ID    string
	Title string
	Body  string
	// Silent keeps the notification's sound quiet: the sound setting is
	// off, so the banner shows without its chime.
	Silent bool
}

// The kinds of notification yy raises.
const (
	noticeTurnDone = "yy-turn-done"
	noticeApproval = "yy-approval"
	noticeQuestion = "yy-question"
	noticeAudit    = "yy-audit"
	noticeTaskDone = "yy-task-done"
	noticeSchedule = "yy-schedule"
	noticeTest     = "yy-test"
)

// noticeBodyMax is how long a notification body is before it is cut short.
const noticeBodyMax = 120

// showNotification puts a notification on screen through mygo and runs
// onClick when the person clicks it.
func showNotification(n notice, onClick func()) {
	note := mygo.NewNotification(mygo.NotificationOptions{
		ID:     n.ID,
		Title:  n.Title,
		Body:   n.Body,
		Group:  "yy",
		Silent: n.Silent,
	})
	if onClick != nil {
		note.OnClick(onClick)
	}
	if err := note.Show(); err != nil {
		applog.Printf("notification not shown: %v", err)
	}
}

// raiseNotice hands a notification to the notifier, if there is one: an app
// without a window (a test's, a headless run) has none and raises nothing.
// The notification and sound switches decide what is shown: with banners
// off a sound that is on still beeps, and with sound off the banner shows
// without its chime.
func (a *app) raiseNotice(n notice, onClick func()) {
	a.deliverNotice(n, a.cfg.notify(), a.cfg.sound(), onClick)
}

// deliverNotice raises a notice under the given switches: the sound switch
// plays yy's own alert sound, and the banner always shows without the
// system chime so the two never sound together; banners off leaves only
// the sound.
func (a *app) deliverNotice(n notice, notifyOn, soundOn bool, onClick func()) {
	if a.notifier == nil {
		return
	}
	if soundOn && a.beep != nil {
		a.beep()
	}
	if !notifyOn {
		return
	}
	n.Silent = true
	a.notifier(n, onClick)
}

// testNotice raises a sample notification with the switches as the form has
// them, so the person sees and hears what the settings do before saving.
func (a *app) testNotice() {
	notifyOn, soundOn := a.fNotify.Peek(), a.fSound.Peek()
	if !notifyOn && !soundOn {
		a.toast(tr("Desktop notifications and sound are both off", "桌面通知和提示音都已关闭"))
		return
	}
	a.deliverNotice(notice{
		ID:    noticeTest,
		Title: tr("yy notifications", "yy 通知"),
		Body:  tr("This is a test notification.", "这是一条测试通知。"),
	}, notifyOn, soundOn, nil)
}

// inForeground reports whether the window is on screen with the focus.
// Unknown counts as in the foreground, so a notification is never raised
// without knowing the person is looking elsewhere.
func (a *app) inForeground() bool {
	if a.isForeground == nil {
		return true
	}
	return a.isForeground()
}

// notifyTurnDone tells the person a reply is ready when the window is out of
// sight or showing another chat. Clicking the notification brings yy forward
// on that chat.
func (a *app) notifyTurnDone(c *conversation, failed string) {
	if a.notifier == nil || c == nil {
		return
	}
	if c == a.cur && a.inForeground() {
		return
	}
	title := tr("Reply ready", "回复完成")
	body := convTitle(c.title.Peek())
	if failed != "" {
		title = tr("Turn failed", "运行失败")
		body += " · " + failed
	}
	a.raiseNotice(notice{ID: noticeTurnDone, Title: title, Body: truncateNotice(body)}, func() {
		a.revealConversation(c)
	})
}

// notifyTaskDone tells the person a local background command ended. It is
// raised unless the window is in front of them on the chat that started the
// task. Clicking opens the saved output, or that chat when there is none.
func (a *app) notifyTaskDone(t bgTask) {
	if a.notifier == nil {
		return
	}
	if a.cur != nil && t.convID == a.cur.id && a.inForeground() {
		return
	}
	title := tr("Background task finished", "后台任务完成")
	if taskFailed(t) {
		title = tr("Background task failed", "后台任务失败")
	}
	a.raiseNotice(notice{ID: noticeTaskDone, Title: title, Body: truncateNotice(t.title + " · " + taskState(t, time.Now()))}, func() {
		a.revealTask(t)
	})
}

// revealTask brings the window forward and shows a finished background
// task: its saved output when there is one, else the chat that started it.
func (a *app) revealTask(t bgTask) {
	a.showWindow()
	if a.c == nil {
		return
	}
	a.c.Post(func() {
		if t.output != "" {
			a.openFile(t.output)
			return
		}
		if c := a.conversationByID(t.convID); c != nil {
			a.openConversation(c)
		}
	})
}

// notifyApproval tells the person a tool call waits for their answer when
// the window is not in front of them. Clicking brings the window back.
func (a *app) notifyApproval(call approval.Call) {
	if a.notifier == nil || a.inForeground() {
		return
	}
	a.raiseNotice(notice{ID: noticeApproval, Title: tr("Approval needed", "需要审批"), Body: truncateNotice(call.Label())}, a.showWindow)
}

// notifyQuestion tells the person the model asked a question while the
// window is not in front of them. Clicking brings the window back.
func (a *app) notifyQuestion(q string) {
	if a.notifier == nil || a.inForeground() {
		return
	}
	a.raiseNotice(notice{ID: noticeQuestion, Title: tr("yy has a question", "yy 有问题"), Body: truncateNotice(q)}, a.showWindow)
}

// revealConversation brings the window forward and opens a chat in it: what
// a notification's click does.
func (a *app) revealConversation(c *conversation) {
	a.showWindow()
	if c == nil || a.c == nil {
		return
	}
	a.c.Post(func() { a.openConversation(c) })
}

// truncateNotice folds a text into one line a notification body can show,
// cut short at noticeBodyMax runes.
func truncateNotice(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	r := []rune(s)
	if len(r) <= noticeBodyMax {
		return s
	}
	return string(r[:noticeBodyMax-1]) + "…"
}
