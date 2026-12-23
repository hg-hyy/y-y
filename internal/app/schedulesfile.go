// The schedules file: schedules.json holds the scheduled prompts and their
// recent run history, signed with yy's seal key.
package app

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"yy/internal/applog"
	"yy/internal/seal"
	"yy/internal/yyhome"
)

type scheduleFile struct {
	Schedules []schedule    `json:"schedules"`
	Runs      []scheduleRun `json:"runs,omitempty"`
}

// scheduleRun is one run of a scheduled prompt, as the schedules page's
// history lists it: when it ran, which schedule, its prompt, and whether it
// ran or was skipped and why.
type scheduleRun struct {
	ScheduleID int       `json:"schedule_id"`
	Prompt     string    `json:"prompt"`
	At         time.Time `json:"at"`
	Status     string    `json:"status"` // "ok" or "skipped"
	Detail     string    `json:"detail,omitempty"`
}

// scheduleMaxRuns caps the run history kept in schedules.json.
const scheduleMaxRuns = 100

// loadScheduleFile reads schedules.json, only when yy signed it. A missing,
// unreadable, broken or unsigned file has no schedules.
func loadScheduleFile() scheduleFile {
	path, err := yyhome.Path(scheduleFileName)
	if err != nil {
		return scheduleFile{}
	}
	data, err := os.ReadFile(path)
	if err != nil {
		if !errors.Is(err, fs.ErrNotExist) {
			applog.Printf("schedules.json unreadable, ignoring it: %v", err)
		}
		return scheduleFile{}
	}
	if !seal.VerifyFile(path, data) {
		applog.Printf("schedules.json is not signed by yy, ignoring it; add schedules again with /schedule add")
		return scheduleFile{}
	}
	var f scheduleFile
	if err := json.Unmarshal(data, &f); err != nil {
		applog.Printf("schedules.json is not valid JSON, ignoring it: %v", err)
		return scheduleFile{}
	}
	return f
}

// loadSchedules reads schedules.json's schedules.
func loadSchedules() []schedule {
	return loadScheduleFile().Schedules
}

// saveSchedules writes schedules.json (0600 in a 0700 folder) and its
// signature, with no run history. An empty list removes the file and its
// signature.
func saveSchedules(list []schedule) error {
	return saveScheduleState(list, nil)
}

// saveScheduleState writes schedules.json with the schedules and their run
// history. An empty schedule list removes the file and its signature.
func saveScheduleState(list []schedule, runs []scheduleRun) error {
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
	data, err := json.MarshalIndent(scheduleFile{Schedules: list, Runs: runs}, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	if err := os.WriteFile(path, data, 0o600); err != nil {
		return err
	}
	return seal.SignFile(path, data)
}
