package app

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"yy/internal/applog"
)

// toast shows a short message over the chat, when there is a window.
func (a *app) toast(msg string) {
	if a.c != nil {
		a.c.Toast(msg)
	}
}

// pendingUpdate is an update that a check found, with the call that
// installs it: the updater's Update has its fields unexported, so the app
// keeps only what it shows and the function it calls.
type pendingUpdate struct {
	version string
	notes   string
	install func(ctx context.Context, progress func(downloaded, total int64)) error
}

// The updater is reached through these, so tests can stand in for the
// network, the installer and the restart.
var (
	updatesEnabled    = mygo.Updater.Enabled
	updatesRolledBack = mygo.Updater.RolledBack
	updatesRelaunch   = func() { mygo.App.Relaunch() }
	updatesCheck      = func(ctx context.Context) (*pendingUpdate, error) {
		up, err := mygo.Updater.Check(ctx)
		if err != nil || up == nil {
			return nil, err
		}
		return &pendingUpdate{version: up.Version, notes: up.Notes, install: up.Install}, nil
	}
)

// checkForUpdates asks the update feed for a newer version in the
// background. manual is whether the person asked: a manual check says it
// is up to date or why it failed, while an automatic one speaks up only
// when there is an update.
func (a *app) checkForUpdates(manual bool) {
	if a.updateBusy.Peek() {
		return
	}
	if !updatesEnabled() {
		if manual {
			a.updateNote.Set(tr("This build cannot update itself. Install a release build to get updates.",
				"此版本无法自动更新；安装发布版后即可接收更新。"))
		}
		return
	}
	a.updateBusy.Set(true)
	a.updateNote.Set(tr("Checking for updates…", "正在检查更新…"))
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		up, err := updatesCheck(ctx)
		a.post(func() { a.updateChecked(manual, up, err) })
	}()
}

// updateChecked takes the result of a check: it records the update it
// found, and tells the person.
func (a *app) updateChecked(manual bool, up *pendingUpdate, err error) {
	a.updateBusy.Set(false)
	if err != nil {
		applog.Printf("update check failed: %v", err)
		if manual {
			a.updateNote.Set(tr("Could not check for updates: ", "检查更新失败：") + err.Error())
			a.toast(tr("Could not check for updates", "检查更新失败"))
		} else {
			a.updateNote.Set("")
		}
		return
	}
	if up == nil {
		if manual {
			a.updateNote.Set(tr("yy is up to date.", "yy 已是最新版本。"))
		} else {
			a.updateNote.Set("")
		}
		return
	}
	a.updateMu.Lock()
	a.updatePending = up
	a.updateMu.Unlock()
	a.updateVer.Set(up.version)
	a.updateNotes.Set(up.notes)
	a.updateNote.Set(tr("Version "+up.version+" is available.", "发现新版本 "+up.version+"。"))
	if !manual {
		a.toast(tr("yy "+up.version+" is available: Settings › General installs it.",
			"yy "+up.version+" 可用：在 设置 › 通用 中安装。"))
	}
}

// installUpdate downloads and installs the update a check found, then
// restarts yy into it. Its progress is the status line of the updates
// page.
func (a *app) installUpdate() {
	a.updateMu.Lock()
	up := a.updatePending
	a.updateMu.Unlock()
	if up == nil || a.updateBusy.Peek() {
		return
	}
	a.updateBusy.Set(true)
	a.updateNote.Set(tr("Downloading the update… 0%", "正在下载更新… 0%"))
	go func() {
		// An update can be a large download on a slow line: no short
		// deadline, only one that keeps a stuck transfer from hanging.
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
		defer cancel()
		last := -1
		err := up.install(ctx, func(downloaded, total int64) {
			if total <= 0 {
				return
			}
			pct := int(downloaded * 100 / total)
			if pct == last {
				return
			}
			last = pct
			a.post(func() {
				a.updateNote.Set(fmt.Sprintf(tr("Downloading the update… %d%%", "正在下载更新… %d%%"), pct))
			})
		})
		a.post(func() { a.updateInstalled(up, err) })
	}()
}

// updateInstalled takes the result of an install: on success yy restarts
// into the new version, and on failure the old one stays, with the reason
// on the page.
func (a *app) updateInstalled(up *pendingUpdate, err error) {
	a.updateBusy.Set(false)
	if err != nil {
		applog.Printf("update install failed: %v", err)
		a.updateNote.Set(tr("The update could not be installed: ", "更新安装失败：") + err.Error())
		a.toast(tr("The update could not be installed", "更新安装失败"))
		return
	}
	applog.Printf("update to %s installed, restarting", up.version)
	a.updateNote.Set(tr("Update "+up.version+" installed. Restarting…", "已安装更新 "+up.version+"，正在重启…"))
	updatesRelaunch()
}

// reportRolledBack tells the person once about an update that failed to
// start: mygo put the version before back and remembers which one it was.
func (a *app) reportRolledBack() {
	v := updatesRolledBack()
	if v == "" {
		return
	}
	applog.Printf("update to %s did not start; rolled back to %s", v, Version)
	msg := tr("The update to "+v+" did not start, so yy went back to "+Version+".",
		"更新到 "+v+" 后未能启动，yy 已回滚到 "+Version+"。")
	a.updateNote.Set(msg)
	a.toast(msg)
}

// autoCheckUpdates checks for updates once the window has opened, a few
// seconds in so the first frame is not held up: quietly, since the
// settings page and a toast carry the news.
func (a *app) autoCheckUpdates() {
	go func() {
		time.Sleep(4 * time.Second)
		a.post(func() { a.checkForUpdates(false) })
	}()
}

// settingsUpdateSection is the updates area of the general page: the
// version this build is, the buttons that check and install, and the
// release notes in a short list.
func (a *app) settingsUpdateSection() {
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
		ui.Text(tr("Version", "版本")).Style(s.FontSize(12.5), s.TextColor(fgText), s.Width(120), s.NoShrink(true))
		ui.Text("yy v"+Version).Style(s.FontSize(13), s.TextColor(fgMuted))
		ui.Spacer()
		ui.Button(tr("Check for updates", "检查更新")).OnClick(func() { a.checkForUpdates(true) })
		ui.Show(func() bool { return a.updateVer.Get() != "" && !a.updateBusy.Get() }, func() {
			ui.PrimaryButton(tr("Install and restart", "安装并重启")).OnClick(a.installUpdate)
		}, nil)
	})
	ui.Dynamic(func() {
		if note := a.updateNote.Get(); note != "" {
			ui.Text(note).Style(s.FontSize(12), s.TextColor(fgMuted))
		}
		if a.updateVer.Get() == "" || a.updateBusy.Get() {
			return
		}
		items := updateNoteItems(a.updateNotes.Get())
		if len(items) == 0 {
			return
		}
		ui.Text(tr("Release notes", "更新说明")).Style(s.FontSize(12), s.TextColor(fgMuted))
		for _, item := range items {
			ui.Text("• "+item).Style(s.FontSize(12), s.TextColor(fgText))
		}
	})
}

// updateNotesLimit is the most text of the release notes the settings
// show, in characters.
const updateNotesLimit = 100

// updateNoteItems turns release notes, Markdown lines from the release,
// into at most updateNotesLimit characters of list items: headings are
// skipped and the last item is cut with an ellipsis when the notes run
// longer.
func updateNoteItems(notes string) []string {
	var items []string
	used := 0
	for _, raw := range strings.Split(notes, "\n") {
		line := strings.TrimSpace(raw)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		line = strings.TrimSpace(strings.TrimLeft(line, "-*• "))
		if line == "" {
			continue
		}
		remain := updateNotesLimit - used
		if remain <= 0 {
			break
		}
		r := []rune(line)
		if len(r) > remain {
			if remain == 1 {
				r = []rune("…")
			} else {
				r = append(r[:remain-1], '…')
			}
		}
		items = append(items, string(r))
		used += len(r)
	}
	return items
}
