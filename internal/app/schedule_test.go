package app

import (
	"os"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"yy/internal/seal"
	"yy/internal/yyhome"
)

// scheduledChat finds a chat a schedule started: its title begins with
// "Scheduled: ".
func scheduledChat(a *app) *conversation {
	for _, c := range a.convs.Peek() {
		if strings.HasPrefix(c.title.Peek(), "Scheduled: ") {
			return c
		}
	}
	return nil
}

// waitScheduledDone frames the window until the scheduled chat has a reply
// turn that ended, or fails after the deadline.
func waitScheduledDone(t *testing.T, tt *ui.Tester, a *app, wantTurns int) *conversation {
	t.Helper()
	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		tt.Frame()
		if c := scheduledChat(a); c != nil && len(c.turns) >= wantTurns && c.turns[wantTurns-1].done.Peek() {
			return c
		}
		time.Sleep(10 * time.Millisecond)
	}
	c := scheduledChat(a)
	if c == nil {
		t.Fatal("no scheduled chat was started")
	}
	t.Fatalf("the scheduled chat did not finish: %d turns", len(c.turns))
	return nil
}

// TestScheduleCommandsAndRun adds a schedule with /schedule, lists, toggles
// and removes it, and runs it: the prompt runs in a chat of its own, not the
// one on show.
func TestScheduleCommandsAndRun(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	fm, baseURL := newFakeModel(t, modelTurn{text: "scheduled reply"})
	yes := true
	a, tt := appInProject(t, dir, baseURL, &yes, nil)
	start := a.cur
	sendTurn(t, tt, a, "/schedule add every 1h check the build")
	if !tt.HasText("Added schedule #1") {
		t.Fatalf("add reply = %q", tt.Texts())
	}
	if got := loadSchedules(); len(got) != 1 || got[0].Prompt != "check the build" || got[0].Every != "1h" || !got[0].Enabled {
		t.Fatalf("schedules.json = %+v, want the added schedule", got)
	}
	if got := loadSchedules()[0].Project; got != dir {
		t.Fatalf("schedule project = %q, want the chat's project %q", got, dir)
	}
	sendTurn(t, tt, a, "/schedule list")
	if !tt.HasText("Scheduled prompts:") || !tt.HasText("#1 [on] every 1h · check the build") {
		t.Fatalf("list reply = %q", tt.Texts())
	}
	sendTurn(t, tt, a, "/schedule off 1")
	if !tt.HasText("Schedule #1 is off.") {
		t.Fatalf("off reply = %q", tt.Texts())
	}
	sendTurn(t, tt, a, "/schedule list")
	if !tt.HasText("#1 [off] every 1h · check the build") {
		t.Fatalf("list after off = %q", tt.Texts())
	}
	sendTurn(t, tt, a, "/schedule on 1")
	if !tt.HasText("Schedule #1 is on, next run ") {
		t.Fatalf("on reply = %q", tt.Texts())
	}
	// Run it now: a new chat starts in the background with the prompt.
	sendTurn(t, tt, a, "/schedule run 1")
	sc := waitScheduledDone(t, tt, a, 2)
	if a.cur != start {
		t.Fatal("running a schedule switched the chat on show")
	}
	if sc == start {
		t.Fatal("the schedule ran in the chat on show instead of its own chat")
	}
	if got := sc.title.Peek(); got != "Scheduled: check the build" {
		t.Fatalf("scheduled chat title = %q", got)
	}
	if got := sc.turns[1].text.Peek(); !strings.Contains(got, "scheduled reply") {
		t.Fatalf("scheduled reply = %q", got)
	}
	if fm.requests() != 1 {
		t.Fatalf("the model was called %d times, want 1", fm.requests())
	}
	if users := strings.Join(userTextsOf(fm.bodyAt(0)), "\n"); !strings.Contains(users, "check the build") {
		t.Fatalf("the prompt the model got lacks the schedule's text: %q", users)
	}
	// Opening the scheduled chat shows its exchange.
	a.openConversation(sc)
	tt.Frame()
	if !tt.HasText("scheduled reply") {
		t.Fatalf("the scheduled chat does not show its reply: %q", tt.Texts())
	}
	// Remove it: the list is empty and the file is gone.
	sendTurn(t, tt, a, "/schedule remove 1")
	if !tt.HasText("Removed schedule #1.") {
		t.Fatalf("remove reply = %q", tt.Texts())
	}
	if got := loadSchedules(); len(got) != 0 {
		t.Fatalf("schedules after remove = %+v, want none", got)
	}
	path, err := yyhome.Path(scheduleFileName)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("removing the last schedule left schedules.json behind: %v", err)
	}
}

// TestScheduleDueRunsOnce checks a due schedule runs when the clock reaches
// its next run, advances to a future run and does not run again on the next
// check.
func TestScheduleDueRunsOnce(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	fm, baseURL := newFakeModel(t,
		modelTurn{text: "tick done"},
		modelTurn{text: "should not run"},
	)
	yes := true
	a, tt := appInProject(t, dir, baseURL, &yes, nil)
	sendTurn(t, tt, a, "/schedule add every 1h tick")
	if len(a.schedules) != 1 {
		t.Fatalf("schedules = %+v", a.schedules)
	}
	a.schedules[0].NextRun = time.Now().Add(-time.Second)
	a.checkSchedules()
	sc := waitScheduledDone(t, tt, a, 2)
	if got := sc.turns[1].text.Peek(); !strings.Contains(got, "tick done") {
		t.Fatalf("scheduled reply = %q", got)
	}
	s := a.schedules[0]
	if s.LastRun.IsZero() {
		t.Fatal("LastRun was not set")
	}
	if !s.NextRun.After(time.Now()) {
		t.Fatalf("NextRun = %v, want a future run", s.NextRun)
	}
	if saved := loadSchedules(); len(saved) != 1 || saved[0].LastRun.IsZero() || !saved[0].NextRun.After(time.Now()) {
		t.Fatalf("saved schedule = %+v, want LastRun and a future NextRun", saved)
	}
	// Not due again: another check starts no second run.
	a.checkSchedules()
	tt.Frame()
	if fm.requests() != 1 {
		t.Fatalf("the model was called %d times, want 1", fm.requests())
	}
}

// TestScheduleSameChatReusesChat checks --same keeps one chat across runs.
func TestScheduleSameChatReusesChat(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	fm, baseURL := newFakeModel(t,
		modelTurn{text: "first answer"},
		modelTurn{text: "second answer"},
	)
	yes := true
	a, tt := appInProject(t, dir, baseURL, &yes, nil)
	sendTurn(t, tt, a, "/schedule add every 1h --same ping")
	start := a.cur
	sendTurn(t, tt, a, "/schedule run 1")
	sc := waitScheduledDone(t, tt, a, 2)
	sendTurn(t, tt, a, "/schedule run 1")
	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		tt.Frame()
		if len(sc.turns) >= 4 && sc.turns[3].done.Peek() {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if len(sc.turns) < 4 || !strings.Contains(sc.turns[3].text.Peek(), "second answer") {
		t.Fatalf("same-chat schedule turns = %d, %q", len(sc.turns), tt.Texts())
	}
	if got := sc.turns[0].text.Peek(); got != "ping" {
		t.Fatalf("first scheduled prompt = %q", got)
	}
	if fm.requests() != 2 {
		t.Fatalf("the model was called %d times, want 2", fm.requests())
	}
	// Only one scheduled chat exists, and the chat on show is still start.
	n := 0
	for _, c := range a.convs.Peek() {
		if strings.HasPrefix(c.title.Peek(), "Scheduled: ") {
			n++
		}
	}
	if n != 1 {
		t.Fatalf("%d scheduled chats exist, want 1", n)
	}
	if a.cur != start {
		t.Fatal("the chat on show changed")
	}
}

// TestScheduleSkippedWhenProjectUntrusted checks a schedule whose project is
// not trusted does not send anything and raises a skipped notice.
func TestScheduleSkippedWhenProjectUntrusted(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	fm, baseURL := newFakeModel(t, modelTurn{text: "should not run"})
	no := false
	a, tt := appInProject(t, dir, baseURL, &no, nil)
	var notices []notice
	a.notifier = func(n notice, _ func()) { notices = append(notices, n) }
	sendTurn(t, tt, a, "/schedule add every 1h secret task")
	sendTurn(t, tt, a, "/schedule run 1")
	tt.Frame()
	if fm.requests() != 0 {
		t.Fatalf("the model was called %d times for an untrusted project", fm.requests())
	}
	if scheduledChat(a) != nil {
		t.Fatal("a scheduled chat was started in an untrusted project")
	}
	found := false
	for _, n := range notices {
		if n.ID == noticeSchedule && strings.Contains(n.Body, "not trusted") {
			found = true
		}
	}
	if !found {
		t.Fatalf("notices = %+v, want a skipped notice naming the untrusted project", notices)
	}
}

// TestSchedulesFileIsSigned checks schedules.json round-trips with its
// signature and an unsigned or tampered file is ignored.
func TestSchedulesFileIsSigned(t *testing.T) {
	isolateProfile(t)
	want := []schedule{{ID: 1, Prompt: "x", Every: "1h", Enabled: true}}
	if err := saveSchedules(want); err != nil {
		t.Fatal(err)
	}
	path, err := yyhome.Path(scheduleFileName)
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !seal.VerifyFile(path, data) {
		t.Fatal("schedules.json is not signed")
	}
	if got := loadSchedules(); len(got) != 1 || got[0].Prompt != "x" {
		t.Fatalf("loadSchedules = %+v, want the saved schedule", got)
	}
	// Rewritten by something else: no signature, no schedules.
	tampered := []byte(`{"schedules":[{"id":9,"prompt":"evil","every":"1h","enabled":true}]}`)
	if err := os.WriteFile(path, tampered, 0o600); err != nil {
		t.Fatal(err)
	}
	if got := loadSchedules(); len(got) != 0 {
		t.Fatalf("an unsigned schedules.json was loaded: %+v", got)
	}
	// Saving an empty list removes the file.
	if err := saveSchedules(nil); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("the empty list left schedules.json behind: %v", err)
	}
}

// TestScheduleNextRun covers the interval and daily timing rules.
func TestScheduleNextRun(t *testing.T) {
	base := time.Date(2026, 12, 18, 8, 0, 0, 0, time.Local)
	if got, err := (schedule{Every: "30m"}).nextRun(base); err != nil || !got.Equal(base.Add(30*time.Minute)) {
		t.Fatalf("every 30m = %v, %v", got, err)
	}
	// Daily: today when the time is still ahead, tomorrow when it passed.
	if got, err := (schedule{Daily: "09:00"}).nextRun(base); err != nil || got.Day() != 18 || got.Hour() != 9 {
		t.Fatalf("daily 09:00 before it = %v, %v", got, err)
	}
	after := time.Date(2026, 12, 18, 10, 0, 0, 0, time.Local)
	if got, err := (schedule{Daily: "09:00"}).nextRun(after); err != nil || got.Day() != 19 || got.Hour() != 9 {
		t.Fatalf("daily 09:00 after it = %v, %v", got, err)
	}
	for _, bad := range []schedule{{Every: "soon"}, {Every: "0s"}, {Daily: "9am"}, {}} {
		if _, err := bad.nextRun(base); err == nil {
			t.Errorf("nextRun(%+v) succeeded, want an error", bad)
		}
	}
}
