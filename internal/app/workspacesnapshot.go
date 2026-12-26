package app

import (
	"context"
	"fmt"

	"yy/internal/applog"
	"yy/internal/snapshot"
)

// takeSnapshot copies the workspace before the turn runs, so /undo can put
// back what a shell command changed too. A failure is logged, recorded as a
// skip marker for the turn and shown to the person, and never stops the
// turn; /undo then refuses to cross that turn instead of falling back to an
// older snapshot that would delete files the turn created.
func (a *app) takeSnapshot(ctx context.Context, root string) {
	rc := runFrom(ctx)
	if rc == nil || rc.sessionID == "" || rc.turn <= 0 {
		return
	}
	dir := snapshot.DefaultDir()
	if dir == "" {
		err := fmt.Errorf("no snapshot folder")
		applog.Printf("workspace snapshot for turn %d skipped: %v", rc.turn, err)
		a.snapshotSkipped(rc.turn, err)
		return
	}
	if meta, err := snapshot.New(dir).WithKeep(a.cfgCopy().snapshotKeep()).Take(rc.sessionID, rc.turn, root); err != nil {
		applog.Printf("workspace snapshot for turn %d skipped: %v", rc.turn, err)
		a.snapshotSkipped(rc.turn, err)
	} else {
		// The message remembers which snapshot was its own, so a rewind to it
		// takes back exactly from there.
		if ut := rc.owner; ut != nil {
			turn, attempt := meta.Turn, meta.Attempt
			a.post(func() { ut.snapTurn, ut.snapAttempt = turn, attempt })
		}
		if rc.conv != 0 {
			// The new snapshot may hold a version the cards on screen lack.
			a.post(func() { a.refreshArtifactVersions(rc.conv) })
		}
	}
}

// snapshotSkipped tells the person in the window that this turn has no
// snapshot, so /undo will not cross it. Headless runs have no window.
func (a *app) snapshotSkipped(turn int, err error) {
	msg := fmt.Sprintf(tr("Turn %d has no workspace snapshot (%v): /undo will not cross this turn.",
		"第 %d 轮没有工作区快照（%v）：/undo 不会越过这一轮。"), turn, err)
	a.post(func() {
		if a.c != nil {
			a.c.Toast(msg)
		}
	})
}
