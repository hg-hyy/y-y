package platform

import (
	"strings"

	"github.com/egoist/mygo"

	"yy/internal/applog"
)

// Notice is one desktop notification yy raises.
type Notice struct {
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
	NoticeTurnDone = "yy-turn-done"
	NoticeApproval = "yy-approval"
	NoticeQuestion = "yy-question"
	NoticeAudit    = "yy-audit"
	NoticeTaskDone = "yy-task-done"
	NoticeSchedule = "yy-schedule"
	NoticeTest     = "yy-test"
)

// NoticeBodyMax is how long a notification body is before it is cut short.
const NoticeBodyMax = 120

// ShowNotification puts a notification on screen through mygo and runs
// onClick when the person clicks it.
func ShowNotification(n Notice, onClick func()) {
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

// Deliver raises a notice under the given switches: the sound switch plays
// yy's own alert sound, and the banner always shows without the system
// chime so the two never sound together; banners off leaves only the
// sound. A nil notify means an app without a window (a test's, a headless
// run), which raises nothing.
func Deliver(n Notice, notifyOn, soundOn bool, beep func(), notify func(Notice, func()), onClick func()) {
	if notify == nil {
		return
	}
	if soundOn && beep != nil {
		beep()
	}
	if !notifyOn {
		return
	}
	n.Silent = true
	notify(n, onClick)
}

// TruncateNotice folds a text into one line a notification body can show,
// cut short at NoticeBodyMax runes.
func TruncateNotice(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	r := []rune(s)
	if len(r) <= NoticeBodyMax {
		return s
	}
	return string(r[:NoticeBodyMax-1]) + "…"
}
