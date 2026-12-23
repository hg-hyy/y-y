package app

import (
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"yy/internal/yyhome"
)

// schedulesPageApp makes an app whose schedules are list, with the window
// showing it.
func schedulesPageApp(t *testing.T, list []schedule) (*app, *ui.Tester) {
	t.Helper()
	isolateProfile(t)
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "m", Theme: "dark", Language: "en"})
	a.schedules = list
	a.schedChats = map[int]int{}
	tt := ui.NewTester(a.view, 1120, 760)
	t.Cleanup(tt.Close)
	tt.Frame()
	return a, tt
}

// focusField clicks the text field named name, which takes the focus
// and the typing after it.
func focusField(tt *ui.Tester, name string) error {
	info, ok := tt.AccessByRole(ui.RoleTextField, name)
	if !ok {
		return fmt.Errorf("no text field named %q", name)
	}
	tt.ClickAt(info.Bounds.Center())
	tt.Frame()
	return nil
}

// openSchedulesPageFromSidebar presses the sidebar's schedules button.
func openSchedulesPageFromSidebar(t *testing.T, tt *ui.Tester) {
	t.Helper()
	if err := tt.Click("Scheduled tasks"); err != nil {
		t.Fatalf("click the schedules button: %v", err)
	}
	tt.Frame()
}

// TestSchedulesPageListsAndFilters checks the schedules page shows a card
// per schedule with its timing and state, counts them by filter, and
// switches between the list and the run history.
func TestSchedulesPageListsAndFilters(t *testing.T) {
	a, tt := schedulesPageApp(t, []schedule{
		{ID: 1, Prompt: "Check the build\nRun tests and report", Every: "30m", Enabled: true, NextRun: time.Now().Add(time.Hour)},
		{ID: 2, Prompt: "Daily summary", Daily: "08:30", Enabled: false},
	})
	openSchedulesPageFromSidebar(t, tt)
	if !a.schedUI.openSignal().Peek() {
		t.Fatal("the schedules page did not open")
	}
	for _, want := range []string{
		"Schedules", "Run history", "All (2)", "Active (1)", "Paused (1)", "New",
		"Check the build", "Run tests and report", "every 30m", "Active",
		"Daily summary", "daily at 08:30", "Paused",
	} {
		if !tt.HasText(want) {
			t.Fatalf("the schedules page lacks %q: %q", want, tt.Texts())
		}
	}

	if err := tt.Click("Paused (1)"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("Daily summary") || tt.HasText("Check the build") {
		t.Fatalf("the Paused filter shows %q", tt.Texts())
	}
	if err := tt.Click("Active (1)"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("Check the build") || tt.HasText("Daily summary") {
		t.Fatalf("the Active filter shows %q", tt.Texts())
	}
	if err := tt.Click("All (2)"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("Check the build") || !tt.HasText("Daily summary") {
		t.Fatalf("the All filter shows %q", tt.Texts())
	}

	if err := tt.Click("Run history"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("No runs yet") {
		t.Fatalf("the empty run history shows %q", tt.Texts())
	}
	if err := tt.Click("Schedules"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("Check the build") {
		t.Fatalf("switching back to Schedules shows %q", tt.Texts())
	}
}

// TestSchedulesPageToggleAndRun switches a schedule off and on from its
// card, runs it now, and checks the run history records the run.
func TestSchedulesPageToggleAndRun(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	_, baseURL := newFakeModel(t, modelTurn{text: "ran ok"})
	yes := true
	a, tt := appInProject(t, dir, baseURL, &yes, nil)
	a.schedules = []schedule{{ID: 1, Prompt: "check build", Every: "1h", Project: dir, Enabled: true, NextRun: time.Now().Add(time.Hour)}}
	a.persistSchedules()
	tt.Frame()
	openSchedulesPageFromSidebar(t, tt)

	if err := tt.Click("Pause schedule: check build"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.schedules[0].Enabled {
		t.Fatal("the switch did not pause the schedule")
	}
	if got := loadSchedules(); len(got) != 1 || got[0].Enabled {
		t.Fatalf("saved schedules after pause = %+v, want paused", got)
	}
	if !tt.HasText("Paused (1)") || !tt.HasText("Active (0)") {
		t.Fatalf("counts after pause: %q", tt.Texts())
	}
	if err := tt.Click("Start schedule: check build"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !a.schedules[0].Enabled || !a.schedules[0].NextRun.After(time.Now()) {
		t.Fatalf("after the switch on: %+v", a.schedules[0])
	}
	if got := loadSchedules(); len(got) != 1 || !got[0].Enabled {
		t.Fatalf("saved schedules after start = %+v, want enabled", got)
	}

	if err := tt.Click("Run now"); err != nil {
		t.Fatal(err)
	}
	waitScheduledDone(t, tt, a, 2)
	if len(a.schedRuns) != 1 || a.schedRuns[0].Status != "ok" || a.schedRuns[0].Prompt != "check build" {
		t.Fatalf("runs after Run now = %+v", a.schedRuns)
	}
	if f := loadScheduleFile(); len(f.Runs) != 1 || f.Runs[0].Status != "ok" {
		t.Fatalf("saved runs = %+v", f.Runs)
	}
	if err := tt.Click("Run history"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("check build") || !tt.HasText("ran") {
		t.Fatalf("the run history shows %q", tt.Texts())
	}
}

// TestSchedulesPageRunSkipped checks a run skipped for an untrusted project
// is listed in the history with the reason.
func TestSchedulesPageRunSkipped(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	_, baseURL := newFakeModel(t, modelTurn{text: "should not run"})
	no := false
	a, tt := appInProject(t, dir, baseURL, &no, nil)
	a.schedules = []schedule{{ID: 1, Prompt: "secret task", Every: "1h", Project: dir, Enabled: true, NextRun: time.Now().Add(time.Hour)}}
	a.persistSchedules()
	tt.Frame()
	openSchedulesPageFromSidebar(t, tt)

	if err := tt.Click("Run now"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if len(a.schedRuns) != 1 || a.schedRuns[0].Status != "skipped" || !strings.Contains(a.schedRuns[0].Detail, "not trusted") {
		t.Fatalf("runs after a skipped Run now = %+v", a.schedRuns)
	}
	if err := tt.Click("Run history"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("secret task") || !tt.HasText("skipped: ") || !tt.HasText("not trusted") {
		t.Fatalf("the run history shows %q", tt.Texts())
	}
}

// TestSchedulesPageNewEditDelete fills the new-schedule form, checks the
// prompt and time are required, edits the schedule to a daily one, checks
// a bad time is refused, and deletes it.
func TestSchedulesPageNewEditDelete(t *testing.T) {
	a, tt := schedulesPageApp(t, nil)
	openSchedulesPageFromSidebar(t, tt)
	if !tt.HasText("No scheduled prompts yet") {
		t.Fatalf("the empty page shows %q", tt.Texts())
	}

	if err := tt.Click("New"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	for _, want := range []string{"New schedule", "Prompt", "Repeat", "Time", "Continue the same chat", "Save", "Cancel"} {
		if !tt.HasText(want) {
			t.Fatalf("the new-schedule form lacks %q: %q", want, tt.Texts())
		}
	}
	if err := tt.Click("Save"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("Write the prompt to run.") || len(a.schedules) != 0 {
		t.Fatalf("saving an empty form: schedules=%+v texts=%q", a.schedules, tt.Texts())
	}
	if err := focusField(tt, "Prompt"); err != nil {
		t.Fatalf("focus Prompt: %v", err)
	}
	tt.Type("check the build")
	if err := focusField(tt, "Time"); err != nil {
		t.Fatalf("focus Time: %v", err)
	}
	tt.Type("30m")
	if err := tt.Click("Save"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if len(a.schedules) != 1 {
		t.Fatalf("schedules after save = %+v", a.schedules)
	}
	s := a.schedules[0]
	if s.Prompt != "check the build" || s.Every != "30m" || s.Daily != "" || !s.Enabled || !s.NextRun.After(time.Now()) {
		t.Fatalf("saved schedule = %+v", s)
	}
	if got := loadSchedules(); len(got) != 1 || got[0].Prompt != "check the build" || got[0].Every != "30m" {
		t.Fatalf("schedules.json = %+v", got)
	}
	if tt.HasText("New schedule") || !tt.HasText("check the build") || !tt.HasText("every 30m") {
		t.Fatalf("after saving the form the page shows %q", tt.Texts())
	}

	// Edit it into a daily schedule.
	if err := tt.Click("Edit"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("Edit schedule") {
		t.Fatalf("the edit form did not open: %q", tt.Texts())
	}
	foundTime := false
	for _, ai := range tt.AccessAll() {
		if ai.Name == "Time" && ai.Value == "30m" {
			foundTime = true
		}
	}
	if !foundTime {
		t.Fatalf("the edit form does not show the saved time: %+v", tt.AccessAll())
	}
	a.schedUI.formKindSignal().Set("daily")
	a.schedUI.formWhenSignal().Set("08:30")
	a.schedUI.formTextSignal().Set("morning report")
	tt.Frame()
	if err := tt.Click("Save"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if len(a.schedules) != 1 {
		t.Fatalf("schedules after edit = %+v", a.schedules)
	}
	s = a.schedules[0]
	if s.ID != 1 || s.Prompt != "morning report" || s.Daily != "08:30" || s.Every != "" || !s.Enabled {
		t.Fatalf("edited schedule = %+v", s)
	}
	if s.NextRun.Hour() != 8 || s.NextRun.Minute() != 30 || !s.NextRun.After(time.Now()) {
		t.Fatalf("edited NextRun = %v, want the next 08:30", s.NextRun)
	}

	// A bad time is refused and the form stays open.
	if err := tt.Click("Edit"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	a.schedUI.formWhenSignal().Set("9am")
	tt.Frame()
	if err := tt.Click("Save"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("bad daily time") || !tt.HasText("Edit schedule") {
		t.Fatalf("a bad time was not refused: %q", tt.Texts())
	}
	if got := a.schedules[0]; got.Daily != "08:30" || got.Prompt != "morning report" {
		t.Fatalf("the refused edit changed the schedule: %+v", got)
	}
	if err := tt.Click("Cancel"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if tt.HasText("Edit schedule") || !tt.HasText("morning report") || !tt.HasText("daily at 08:30") {
		t.Fatalf("after Cancel the page shows %q", tt.Texts())
	}

	if err := tt.Click("Delete"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if len(a.schedules) != 0 {
		t.Fatalf("schedules after delete = %+v", a.schedules)
	}
	path, err := yyhome.Path(scheduleFileName)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("deleting the last schedule left schedules.json behind: %v", err)
	}
	if !tt.HasText("No scheduled prompts yet") {
		t.Fatalf("after Delete the page shows %q", tt.Texts())
	}
}

// TestScheduleRunsRoundTrip checks the run history is saved beside the
// schedules, a file without runs still loads, and the history is capped.
func TestScheduleRunsRoundTrip(t *testing.T) {
	isolateProfile(t)
	// An old file without runs loads with an empty history.
	if err := saveSchedules([]schedule{{ID: 1, Prompt: "p", Every: "1h", Enabled: true}}); err != nil {
		t.Fatal(err)
	}
	if f := loadScheduleFile(); len(f.Schedules) != 1 || len(f.Runs) != 0 {
		t.Fatalf("old schedules.json loaded as %+v", f)
	}
	a := newTestApp(t, config{})
	a.schedules = []schedule{{ID: 1, Prompt: "p", Every: "1h", Enabled: true}}
	for i := 0; i < scheduleMaxRuns+5; i++ {
		a.recordScheduleRun(a.schedules[0], "ok", "")
	}
	if len(a.schedRuns) != scheduleMaxRuns {
		t.Fatalf("history holds %d runs, want %d", len(a.schedRuns), scheduleMaxRuns)
	}
	f := loadScheduleFile()
	if len(f.Runs) != scheduleMaxRuns {
		t.Fatalf("saved history holds %d runs, want %d", len(f.Runs), scheduleMaxRuns)
	}
	if f.Runs[0].ScheduleID != 1 || f.Runs[0].Prompt != "p" || f.Runs[0].Status != "ok" || f.Runs[0].At.IsZero() {
		t.Fatalf("newest saved run = %+v", f.Runs[0])
	}
}
