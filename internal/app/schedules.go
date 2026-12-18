// Scheduled prompts: /schedule keeps a list of prompts yy runs on a timer, in
// a chat of their own, whether or not the window is in front of the person.
// The list lives in ~/.yy/schedules.json, signed with yy's seal key like
// hooks.json: a shell that rewrites it cannot turn it into a timed backdoor,
// and the tools cannot write it at all (the sandbox refuses ~/.yy).
package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"yy/internal/applog"
	"yy/internal/seal"
	"yy/internal/yyhome"
)

// scheduleFileName is the schedules file in the person's yy folder.
const scheduleFileName = "schedules.json"

// schedulePoll is how often the scheduler looks for a due prompt. A variable
// so tests can shorten it.
var schedulePoll = time.Second

// schedule is one timed prompt: every interval (Every, e.g. "30m"), or once a
// day at a local time (Daily, "09:00").
type schedule struct {
	ID      int    `json:"id"`
	Prompt  string `json:"prompt"`
	Every   string `json:"every,omitempty"`
	Daily   string `json:"daily,omitempty"`
	Project string `json:"project,omitempty"`
	// SameChat continues one chat across runs instead of starting a new one
	// each time; the chat is kept in app.schedChats for this session.
	SameChat bool      `json:"same_chat,omitempty"`
	Enabled  bool      `json:"enabled"`
	LastRun  time.Time `json:"last_run,omitempty"`
	NextRun  time.Time `json:"next_run,omitempty"`
}

type scheduleFile struct {
	Schedules []schedule `json:"schedules"`
}

// loadSchedules reads schedules.json, only when yy signed it. A missing,
// unreadable, broken or unsigned file has no schedules.
func loadSchedules() []schedule {
	path, err := yyhome.Path(scheduleFileName)
	if err != nil {
		return nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		if !errors.Is(err, fs.ErrNotExist) {
			applog.Printf("schedules.json unreadable, ignoring it: %v", err)
		}
		return nil
	}
	if !seal.VerifyFile(path, data) {
		applog.Printf("schedules.json is not signed by yy, ignoring it; add schedules again with /schedule add")
		return nil
	}
	var f scheduleFile
	if err := json.Unmarshal(data, &f); err != nil {
		applog.Printf("schedules.json is not valid JSON, ignoring it: %v", err)
		return nil
	}
	return f.Schedules
}

// saveSchedules writes schedules.json (0600 in a 0700 folder) and its
// signature. An empty list removes the file and its signature.
func saveSchedules(list []schedule) error {
	path, err := yyhome.Path(scheduleFileName)
	if err != nil {
		return err
	}
	if len(list) == 0 {
		return seal.RemoveFile(path)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(scheduleFile{Schedules: list}, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	if err := os.WriteFile(path, data, 0o600); err != nil {
		return err
	}
	return seal.SignFile(path, data)
}

// nextRun is the first time s comes due after after.
func (s schedule) nextRun(after time.Time) (time.Time, error) {
	if s.Every != "" {
		d, err := time.ParseDuration(s.Every)
		if err != nil || d < time.Second {
			return time.Time{}, fmt.Errorf("bad interval %q: use 30m, 2h, 1s ...", s.Every)
		}
		return after.Add(d), nil
	}
	if s.Daily != "" {
		t, err := time.Parse("15:04", s.Daily)
		if err != nil {
			return time.Time{}, fmt.Errorf("bad daily time %q: use HH:MM, e.g. 09:00", s.Daily)
		}
		next := time.Date(after.Year(), after.Month(), after.Day(), t.Hour(), t.Minute(), 0, 0, after.Location())
		if !next.After(after) {
			next = next.AddDate(0, 0, 1)
		}
		return next, nil
	}
	return time.Time{}, errors.New("schedule has neither an interval nor a daily time")
}

// whenText is the schedule's timing as the list shows it.
func (s schedule) whenText() string {
	if s.Every != "" {
		return tr("every ", "每 ") + s.Every
	}
	return tr("daily at ", "每天 ") + s.Daily
}

// scheduleTime formats a run time for the list and the notices.
func scheduleTime(t time.Time) string {
	if t.IsZero() {
		return "-"
	}
	return t.Format("2006-01-02 15:04")
}

// loadSchedulesAtStart reads the saved schedules; the window's first render
// starts the scheduler when there are any (a headless run does not).
func (a *app) loadSchedulesAtStart() {
	a.schedules = loadSchedules()
	a.schedChats = map[int]int{}
}

// ensureScheduler starts the poll goroutine when it is not running and there
// is a schedule to watch. Main thread.
func (a *app) ensureScheduler() {
	if a.schedStop != nil || len(a.schedules) == 0 {
		return
	}
	stop := make(chan struct{})
	a.schedStop = stop
	// A prompt that came due while yy was closed runs once now.
	a.post(a.checkSchedules)
	go func() {
		t := time.NewTicker(schedulePoll)
		defer t.Stop()
		for {
			select {
			case <-stop:
				return
			case <-t.C:
				a.post(a.checkSchedules)
			}
		}
	}()
}

// stopScheduler stops the poll goroutine. Main thread.
func (a *app) stopScheduler() {
	if a.schedStop == nil {
		return
	}
	close(a.schedStop)
	a.schedStop = nil
}

// persistSchedules writes the list to schedules.json, logging a failed write.
func (a *app) persistSchedules() {
	if err := saveSchedules(a.schedules); err != nil {
		applog.Printf("could not save schedules.json: %v", err)
	}
}

// checkSchedules runs every enabled schedule that has come due. Each one is
// advanced before it runs, so a missed run happens once, not once per tick.
// Main thread.
func (a *app) checkSchedules() {
	now := time.Now()
	changed := false
	for i := range a.schedules {
		s := &a.schedules[i]
		if !s.Enabled || s.NextRun.IsZero() || s.NextRun.After(now) {
			continue
		}
		next, err := s.nextRun(now)
		if err != nil {
			s.Enabled = false
			changed = true
			continue
		}
		s.LastRun = now
		s.NextRun = next
		changed = true
		a.runSchedule(*s)
	}
	if changed {
		a.persistSchedules()
	}
}

// runSchedule starts a scheduled prompt in its own chat. Every run gets a new
// chat unless the schedule reuses one. A project that is gone or not trusted,
// or a reused chat that is still busy, skips the run with a notice.
func (a *app) runSchedule(s schedule) {
	proj := 0
	if strings.TrimSpace(s.Project) != "" {
		p := a.projectByPath(s.Project)
		if p == nil {
			a.scheduleSkip(s, tr("its project is not configured: ", "项目未配置：")+s.Project)
			return
		}
		if !p.trusted {
			a.scheduleSkip(s, tr("its project is not trusted: ", "项目未受信任：")+s.Project)
			return
		}
		proj = p.id
	}
	var c *conversation
	if s.SameChat {
		c = a.conversationByID(a.schedChats[s.ID])
		if c != nil && c.busy {
			a.scheduleSkip(s, tr("its chat is still busy", "它的聊天仍在运行"))
			return
		}
	}
	if c == nil {
		c = a.newConversationIn(proj)
		c.title.Set(tr("Scheduled: ", "定时：") + oneLineText(s.Prompt, 36))
		// The chat is made here, so there is nothing on disk to reload.
		c.hydrated = true
		if s.SameChat {
			if a.schedChats == nil {
				a.schedChats = map[int]int{}
			}
			a.schedChats[s.ID] = c.id
		}
	}
	a.beginSendIn(c, s.Prompt)
}

// scheduleSkip tells the person a scheduled prompt did not run, in the log
// and as a notification.
func (a *app) scheduleSkip(s schedule, why string) {
	msg := fmt.Sprintf(tr("Schedule #%d skipped: %s", "定时任务 #%d 已跳过：%s"), s.ID, why)
	applog.Printf("%s", msg)
	a.raiseNotice(notice{ID: noticeSchedule, Title: tr("Scheduled prompt skipped", "定时任务已跳过"), Body: truncateNotice(msg)}, a.showWindow)
}

// scheduleUsage is the help /schedule prints for a bad or missing argument.
func scheduleUsage() string {
	return tr("Usage:\n/schedule — list scheduled prompts\n/schedule add every 30m [--same] <prompt>\n/schedule add daily 09:00 [--same] <prompt>\n/schedule remove <id>\n/schedule on|off <id>\n/schedule run <id>",
		"用法：\n/schedule — 列出定时任务\n/schedule add every 30m [--same] <提示词>\n/schedule add daily 09:00 [--same] <提示词>\n/schedule remove <id>\n/schedule on|off <id>\n/schedule run <id>")
}

// cutWord splits the first whitespace-separated word off s, with what follows.
func cutWord(s string) (word, rest string) {
	s = strings.TrimLeft(s, " \t\r\n")
	if s == "" {
		return "", ""
	}
	if i := strings.IndexAny(s, " \t\r\n"); i >= 0 {
		return s[:i], strings.TrimLeft(s[i:], " \t\r\n")
	}
	return s, ""
}

// restAfterWords drops the first n words of s and returns what is left.
func restAfterWords(s string, n int) string {
	for i := 0; i < n; i++ {
		_, s = cutWord(s)
	}
	return s
}

// scheduleCommand answers /schedule [list|add|remove|on|off|run]; cmd is the
// whole line.
func (a *app) scheduleCommand(cmd string, fields []string) {
	sub := "list"
	if len(fields) > 1 {
		sub = strings.ToLower(fields[1])
	}
	switch sub {
	case "list":
		a.scheduleList(cmd)
	case "add":
		a.scheduleAdd(cmd, fields)
	case "remove", "rm", "delete":
		a.scheduleRemove(cmd, fields)
	case "on", "off":
		a.scheduleToggle(cmd, fields, sub == "on")
	case "run":
		a.scheduleRunNow(cmd, fields)
	default:
		a.notice(cmd, scheduleUsage())
	}
}

// scheduleID finds a schedule by the id given after a subcommand, and the
// reply to print when it is missing or malformed.
func (a *app) scheduleID(cmd string, fields []string) (int, bool) {
	if len(fields) < 3 {
		a.notice(cmd, scheduleUsage())
		return 0, false
	}
	id, err := strconv.Atoi(fields[2])
	if err != nil || id <= 0 {
		a.notice(cmd, tr("Give a schedule id: /schedule list shows them.", "请给出定时任务编号：/schedule list 可查看。"))
		return 0, false
	}
	for i := range a.schedules {
		if a.schedules[i].ID == id {
			return i, true
		}
	}
	a.notice(cmd, fmt.Sprintf(tr("No schedule #%d.", "没有定时任务 #%d。"), id))
	return 0, false
}

func (a *app) scheduleList(cmd string) {
	if len(a.schedules) == 0 {
		a.notice(cmd, tr("No scheduled prompts. Add one with /schedule add every 30m <prompt> or /schedule add daily 09:00 <prompt>.",
			"还没有定时任务。用 /schedule add every 30m <提示词> 或 /schedule add daily 09:00 <提示词> 添加。"))
		return
	}
	now := time.Now()
	var b strings.Builder
	b.WriteString(tr("Scheduled prompts:", "定时任务："))
	for _, s := range a.schedules {
		fmt.Fprintf(&b, "\n#%d [%s] %s · %s", s.ID, onOff(s.Enabled), s.whenText(), oneLineText(s.Prompt, 60))
		if s.SameChat {
			b.WriteString(tr(" · same chat", " · 同一聊天"))
		}
		if s.Project != "" {
			b.WriteString(" · " + s.Project)
		}
		if s.Enabled {
			if s.NextRun.After(now) {
				b.WriteString(tr(" · next ", " · 下次 ") + scheduleTime(s.NextRun))
			} else {
				b.WriteString(tr(" · due now", " · 即将运行"))
			}
		}
		if !s.LastRun.IsZero() {
			b.WriteString(tr(" · last ", " · 上次 ") + scheduleTime(s.LastRun))
		}
	}
	a.notice(cmd, b.String())
}

func (a *app) scheduleAdd(cmd string, fields []string) {
	if len(fields) < 4 {
		a.notice(cmd, scheduleUsage())
		return
	}
	kind := strings.ToLower(fields[2])
	spec := fields[3]
	if kind != "every" && kind != "daily" {
		a.notice(cmd, scheduleUsage())
		return
	}
	// Flags sit between the time and the prompt.
	rest := restAfterWords(cmd, 4)
	same := false
	for strings.HasPrefix(rest, "--") {
		word, tail := cutWord(rest)
		if strings.ToLower(word) != "--same" {
			a.notice(cmd, tr("Unknown option ", "未知选项 ")+word+".\n"+scheduleUsage())
			return
		}
		same = true
		rest = tail
	}
	prompt := strings.TrimSpace(rest)
	if prompt == "" {
		a.notice(cmd, scheduleUsage())
		return
	}
	s := schedule{
		ID:       a.nextScheduleID(),
		Prompt:   prompt,
		Project:  a.scheduleProject(),
		SameChat: same,
		Enabled:  true,
	}
	if kind == "every" {
		s.Every = spec
	} else {
		s.Daily = spec
	}
	next, err := s.nextRun(time.Now())
	if err != nil {
		a.notice(cmd, err.Error())
		return
	}
	s.NextRun = next
	a.schedules = append(a.schedules, s)
	a.persistSchedules()
	a.ensureScheduler()
	a.notice(cmd, fmt.Sprintf(tr("Added schedule #%d: %s, next run %s — %s",
		"已添加定时任务 #%d：%s，下次运行 %s — %s"), s.ID, s.whenText(), scheduleTime(next), oneLineText(s.Prompt, 80)))
}

// nextScheduleID is one more than the largest id kept.
func (a *app) nextScheduleID() int {
	maxID := 0
	for _, s := range a.schedules {
		if s.ID > maxID {
			maxID = s.ID
		}
	}
	return maxID + 1
}

// scheduleProject is the folder of the project the chat on show belongs to,
// which a new schedule runs in; "" runs in the default workspace.
func (a *app) scheduleProject() string {
	if a.cur == nil {
		return ""
	}
	if p := a.projectByID(a.cur.proj); p != nil {
		return p.path
	}
	return ""
}

func (a *app) scheduleRemove(cmd string, fields []string) {
	i, ok := a.scheduleID(cmd, fields)
	if !ok {
		return
	}
	id := a.schedules[i].ID
	a.schedules = append(a.schedules[:i], a.schedules[i+1:]...)
	delete(a.schedChats, id)
	a.persistSchedules()
	if len(a.schedules) == 0 {
		a.stopScheduler()
	}
	a.notice(cmd, fmt.Sprintf(tr("Removed schedule #%d.", "已删除定时任务 #%d。"), id))
}

func (a *app) scheduleToggle(cmd string, fields []string, on bool) {
	i, ok := a.scheduleID(cmd, fields)
	if !ok {
		return
	}
	s := &a.schedules[i]
	if on {
		next, err := s.nextRun(time.Now())
		if err != nil {
			a.notice(cmd, err.Error())
			return
		}
		s.Enabled = true
		s.NextRun = next
	} else {
		s.Enabled = false
	}
	a.persistSchedules()
	a.ensureScheduler()
	if on {
		a.notice(cmd, fmt.Sprintf(tr("Schedule #%d is on, next run %s.", "定时任务 #%d 已开启，下次运行 %s。"), s.ID, scheduleTime(s.NextRun)))
		return
	}
	a.notice(cmd, fmt.Sprintf(tr("Schedule #%d is off.", "定时任务 #%d 已关闭。"), s.ID))
}

func (a *app) scheduleRunNow(cmd string, fields []string) {
	i, ok := a.scheduleID(cmd, fields)
	if !ok {
		return
	}
	s := &a.schedules[i]
	s.LastRun = time.Now()
	a.persistSchedules()
	a.notice(cmd, fmt.Sprintf(tr("Running schedule #%d now: %s", "正在运行定时任务 #%d：%s"), s.ID, oneLineText(s.Prompt, 80)))
	a.runSchedule(*s)
}
