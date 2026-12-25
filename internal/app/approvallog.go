package app

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"yy/internal/applog"
	"yy/internal/audit"
	"yy/internal/yyhome"
)

// How an approval record ends.
const (
	approvalDecisionAllowed   = "allowed"
	approvalDecisionDenied    = "denied"
	approvalDecisionCancelled = "cancelled"
	approvalDecisionExpired   = "expired"
)

// approvalLogLimit is how many records the log keeps: the newest ones win.
const approvalLogLimit = 100

// approvalRecord is one line of the approval log: a tool call that went
// through the approval gate, and what was decided about it.
type approvalRecord struct {
	Time     time.Time `json:"time"`
	Tool     string    `json:"tool"`
	Label    string    `json:"label"`
	Mode     string    `json:"mode"`
	Decision string    `json:"decision"`
	// Reason is the person's words when they denied with a reason; empty
	// for every other decision.
	Reason string `json:"reason,omitempty"`
	// ArgsHash binds the record to the exact tool and arguments the dialog
	// asked about (approval.ArgsHash); an allow covers only that call.
	ArgsHash string `json:"args_hash,omitempty"`
	// Auto is set when the mode let the call run without the dialog.
	Auto bool `json:"auto,omitempty"`
	// Remembered is set when the tool was remembered for the session, or the
	// answer remembered it.
	Remembered bool `json:"remembered,omitempty"`
	// Standing is set when the answer saved the call across sessions.
	Standing bool `json:"standing,omitempty"`
}

// approvalsPath is where the approval log lives: approvals.json in the
// person's yy folder, %USERPROFILE%\.yy\approvals.json.
func approvalsPath() (string, error) {
	return yyhome.Path("approvals.json")
}

// loadApprovalRecords reads the approval log, newest first. A missing,
// unreadable or broken file means no records.
func loadApprovalRecords() []approvalRecord {
	path, err := yyhome.Resolve("approvals.json")
	if err != nil {
		return nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		if !errors.Is(err, fs.ErrNotExist) {
			applog.Printf("approvals.json unreadable: %v", err)
		}
		return nil
	}
	var stored []approvalRecord
	if err := json.Unmarshal(data, &stored); err != nil {
		applog.Printf("approvals.json is not valid JSON, ignoring it: %v", err)
		return nil
	}
	return stored
}

// saveApprovalRecords writes the log readable by its owner alone: 0600 in a
// 0700 folder.
func saveApprovalRecords(recs []approvalRecord) error {
	path, err := approvalsPath()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	if recs == nil {
		recs = []approvalRecord{}
	}
	data, err := json.MarshalIndent(recs, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(data, '\n'), 0o600)
}

// recordApproval adds a record to the log, keeping the newest
// approvalLogLimit of them, and writes it down. It runs in the window.
func (a *app) recordApproval(rec approvalRecord) {
	if rec.Time.IsZero() {
		rec.Time = time.Now()
	}
	var cur []approvalRecord
	if a.approvals != nil {
		cur = a.approvals.Peek()
	}
	recs := append([]approvalRecord{rec}, cur...)
	if len(recs) > approvalLogLimit {
		recs = recs[:approvalLogLimit]
	}
	if a.approvals != nil {
		a.approvals.Set(recs)
	}
	if err := saveApprovalRecords(recs); err != nil {
		applog.Printf("approvals.json not saved: %v", err)
	}
	a.auditEvent(context.Background(), audit.TypeApproval, rec.Tool, rec.Decision, rec.Label+" · "+rec.Mode)
}

// clearApprovals empties the approval log, and the file with it.
func (a *app) clearApprovals() {
	if a.approvals != nil {
		a.approvals.Set(nil)
	}
	if err := saveApprovalRecords(nil); err != nil {
		applog.Printf("approvals.json not saved: %v", err)
	}
}

// markDialogCall remembers the call the approval dialog is asking about, so
// the log records it once, from the dialog's answer.
func (a *app) markDialogCall(id string) {
	a.dialogMu.Lock()
	a.dialogCallID = id
	a.dialogMu.Unlock()
}

// takeDialogCall reports whether id is the call the dialog answered, and
// forgets it.
func (a *app) takeDialogCall(id string) bool {
	a.dialogMu.Lock()
	defer a.dialogMu.Unlock()
	if id == "" || a.dialogCallID != id {
		return false
	}
	a.dialogCallID = ""
	return true
}

// clearDialogCall forgets the call the dialog asked about.
func (a *app) clearDialogCall() {
	a.dialogMu.Lock()
	a.dialogCallID = ""
	a.dialogMu.Unlock()
}
