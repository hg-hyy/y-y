// The background task registry: tasks.json under a chat's folder lists the
// local background commands the chat started, so the next start can tell
// what was running when yy quit. A command cannot outlive the app (it runs
// in yy's process tree), so a task still marked running on the next start is
// marked interrupted instead of showing as a zombie pill.

package app

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"yy/internal/applog"
	"yy/internal/tools"
	"yy/internal/transcript"
)

// taskRegistryFile is the task list kept under a chat's session folder.
const taskRegistryFile = "tasks.json"

// taskRecord is one background task as saved in tasks.json.
type taskRecord struct {
	ID          int       `json:"id"`
	Title       string    `json:"title,omitempty"`
	Command     string    `json:"command,omitempty"`
	Started     time.Time `json:"started"`
	Done        bool      `json:"done,omitempty"`
	DoneAt      time.Time `json:"done_at,omitempty"`
	Code        int       `json:"code,omitempty"`
	TimedOut    bool      `json:"timed_out,omitempty"`
	Stopped     bool      `json:"stopped,omitempty"`
	Interrupted bool      `json:"interrupted,omitempty"`
	Noticed     bool      `json:"noticed,omitempty"`
	Err         string    `json:"err,omitempty"`
	Output      string    `json:"output,omitempty"`
	Text        string    `json:"text,omitempty"`
}

// taskToRecord turns a live task into its saved form.
func taskToRecord(t bgTask) taskRecord {
	return taskRecord{
		ID: t.id, Title: t.title, Command: t.command, Started: t.started,
		Done: t.done, DoneAt: t.doneAt, Code: t.code, TimedOut: t.timedOut,
		Stopped: t.stopped, Interrupted: t.interrupted, Err: t.err,
		Output: t.output, Text: tools.TruncateMiddle(t.text, 4000),
	}
}

// recordToTask turns a saved task back into a live task row. A restored
// task has no process and no cancel, so it is always done.
func recordToTask(r taskRecord, sid string, convID int) bgTask {
	t := bgTask{
		id: r.ID, convID: convID, sid: sid, title: r.Title, command: r.Command,
		started: r.Started, done: true, doneAt: r.DoneAt, code: r.Code,
		timedOut: r.TimedOut, stopped: r.Stopped, interrupted: r.Interrupted,
		err: r.Err, output: r.Output, text: r.Text,
	}
	if t.title == "" {
		t.title = oneLineText(r.Command, 60)
	}
	return t
}

// readTaskRegistry reads a chat's saved tasks. A missing file is an empty
// list; a corrupt one is reported and treated as empty.
func readTaskRegistry(dir string) ([]taskRecord, error) {
	data, err := os.ReadFile(filepath.Join(dir, taskRegistryFile))
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var recs []taskRecord
	if err := json.Unmarshal(data, &recs); err != nil {
		return nil, err
	}
	return recs, nil
}

// writeTaskRegistry saves a chat's tasks atomically; an empty list removes
// the file so a deleted chat leaves nothing behind.
func writeTaskRegistry(dir string, recs []taskRecord) error {
	path := filepath.Join(dir, taskRegistryFile)
	if len(recs) == 0 {
		if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
			return err
		}
		return nil
	}
	data, err := json.MarshalIndent(recs, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

// persistTasks rewrites a chat's tasks.json from the live task list.
func (a *app) persistTasks(sid string) {
	if sid == "" {
		return
	}
	dir, err := transcript.SessionDir(sid)
	if err != nil {
		return
	}
	a.taskMu.Lock()
	recs := make([]taskRecord, 0, len(a.taskList))
	for _, t := range a.taskList {
		if t.sid != sid {
			continue
		}
		recs = append(recs, taskToRecord(*t))
	}
	a.taskMu.Unlock()
	if err := writeTaskRegistry(dir, recs); err != nil {
		applog.Printf("could not save the background task registry of chat %s: %v", sid, err)
	}
}

// restoreTasks brings a chat's saved tasks back at startup. A task still
// marked running cannot be attached to (its process died with yy), so it is
// marked interrupted and saved that way; the chat then says so once.
func (a *app) restoreTasks(dir, sid string, convID int) {
	recs, err := readTaskRegistry(dir)
	if err != nil {
		applog.Printf("could not read the background task registry %s: %v", dir, err)
		return
	}
	if len(recs) == 0 {
		return
	}
	now := time.Now()
	changed := false
	a.taskMu.Lock()
	for i := range recs {
		r := &recs[i]
		if !r.Done {
			r.Done = true
			r.Interrupted = true
			r.DoneAt = now
			changed = true
		}
		if r.ID > a.taskSeq {
			a.taskSeq = r.ID
		}
		t := recordToTask(*r, sid, convID)
		a.taskList = append(a.taskList, &t)
	}
	a.taskMu.Unlock()
	if changed {
		if err := writeTaskRegistry(dir, recs); err != nil {
			applog.Printf("could not mark the interrupted background tasks: %v", err)
		}
	}
}

// taskInterruptionNotices marks the interrupted tasks of a chat as noticed
// and returns one line per task for the chat, so reopening the chat says
// once which commands the restart cut off. A task already noticed is left
// alone.
func taskInterruptionNotices(dir string) []string {
	recs, err := readTaskRegistry(dir)
	if err != nil || len(recs) == 0 {
		return nil
	}
	changed := false
	var notes []string
	for i := range recs {
		r := &recs[i]
		if !r.Interrupted || r.Noticed {
			continue
		}
		r.Noticed = true
		changed = true
		notes = append(notes, interruptedTaskNotice(*r))
	}
	if changed {
		if err := writeTaskRegistry(dir, recs); err != nil {
			applog.Printf("could not save the noticed background tasks: %v", err)
		}
	}
	return notes
}

// interruptedTaskNotice names one background command that a restart cut off.
func interruptedTaskNotice(r taskRecord) string {
	name := strings.TrimSpace(r.Title)
	if name == "" {
		name = oneLineText(r.Command, 60)
	}
	return fmt.Sprintf(tr("Background task %d (%s) was interrupted by a restart before it finished; it did not keep running.",
		"后台任务 %d（%s）在完成前被重启中断，没有继续运行。"), r.ID, name)
}
