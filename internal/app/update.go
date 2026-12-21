package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"strings"
	"time"
	"yy/internal/ui/kit"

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
		ctx, cancel := context.WithTimeout(context.Background(), updateCheckTimeout)
		defer cancel()
		up, err := checkUpdates(ctx, updatesCheck)
		a.post(func() { a.updateChecked(manual, up, err) })
	}()
}

// updateCheckTimeout bounds one check, its retries included.
const updateCheckTimeout = 60 * time.Second

// updateRetryDelays is how long a failed check waits before trying again.
// mygo's own retries are quick (1s and 3s); a flaky route to GitHub's
// release store can drop a connection for longer, so a check tries a few
// more times before it reports a failure.
var updateRetryDelays = []time.Duration{2 * time.Second, 5 * time.Second, 10 * time.Second}

// checkUpdates calls check for an update, trying again after a failure
// that a moment may mend: a dropped connection, a timeout or a gateway
// error. Any other failure, and running out of tries, returns the error.
func checkUpdates(ctx context.Context, check func(context.Context) (*pendingUpdate, error)) (*pendingUpdate, error) {
	for try := 0; ; try++ {
		up, err := check(ctx)
		if err == nil {
			return up, nil
		}
		if ctx.Err() != nil || try >= len(updateRetryDelays) || !updateCheckTransient(err) {
			return nil, err
		}
		select {
		case <-ctx.Done():
			return nil, err
		case <-time.After(updateRetryDelays[try]):
		}
	}
}

// updateCheckTransient reports whether err is a check failure a later try
// may get past: the connection dropped or timed out, or the feed answered
// with a server error.
func updateCheckTransient(err error) bool {
	if err == nil || errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return false
	}
	if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
		return true
	}
	var ne net.Error
	if errors.As(err, &ne) && ne.Timeout() {
		return true
	}
	msg := strings.ToLower(err.Error())
	for _, part := range []string{
		"eof", "connection reset", "connection refused", "connection closed", "broken pipe",
		"i/o timeout", "tls handshake timeout", "server misbehaving", "temporary failure",
		"no such host", "no response within", "too many requests", "bad gateway",
		"service unavailable", "gateway timeout", "internal server error",
		"status 429", "status 500", "status 502", "status 503", "status 504",
	} {
		if strings.Contains(msg, part) {
			return true
		}
	}
	return false
}

// updateCheckFailure is what the page says about a failed check: a dropped
// connection gets a plain explanation, anything else its reason.
func updateCheckFailure(err error) string {
	if updateCheckTransient(err) {
		return tr("Could not check for updates: the connection to the update feed dropped. Try again later.",
			"检查更新失败：与更新服务器的连接中断，请稍后重试。")
	}
	return tr("Could not check for updates: ", "检查更新失败：") + err.Error()
}

// updateChecked takes the result of a check: it records the update it
// found, and tells the person.
func (a *app) updateChecked(manual bool, up *pendingUpdate, err error) {
	a.updateBusy.Set(false)
	if err != nil {
		applog.Printf("update check failed: %v", err)
		if manual {
			a.updateNote.Set(updateCheckFailure(err))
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

// reportToolsTrimmed tells the person once, at startup, that an older config
// moved to the trimmed default tool surface, and where to turn groups back
// on.
func (a *app) reportToolsTrimmed() {
	if !a.cfg.toolsTrimmed {
		return
	}
	a.cfg.toolsTrimmed = false
	applog.Printf("config.json migrated to the trimmed default tool surface")
	a.toast(tr("Tools were trimmed to the core set; turn groups on in Settings › Tools.",
		"工具已精简为默认核心集，可在 设置 › 工具 中开启。"))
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

// settingsUpdateSection is the updates area of the general page: three
// items in cards, the update check with this build's version and its
// buttons, the switch that checks at startup, and the release notes of
// the update a check found, folded until opened.
func (a *app) settingsUpdateSection() {
	a.updateCheckItem()
	a.updateAutoCheckItem()
	a.updateNotesItem()
}

// updateCheckItem is the update check: the state of the last check, the
// version of this build, and the buttons that check and install.
func (a *app) updateCheckItem() {
	ui.Column().Style(cardFrame()).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(12)).Children(func() {
			ui.Icon(kit.RefreshIcon).Style(s.FontSize(16), s.TextColor(fgMuted))
			ui.Column().Style(s.Grow(1), s.Gap(3), s.MinWidth(0)).Children(func() {
				ui.Text(func() string {
					if note := a.updateNote.Get(); note != "" {
						return note
					}
					return tr("Not checked yet", "尚未检查更新")
				}).Style(s.FontSize(12.5), s.FontWeight(s.Medium), s.TextColor(fgText), s.MaxLines(2))
				ui.Text(tr("Version ", "当前版本 ")+"yy v"+Version).
					Style(s.FontSize(11.5), s.TextColor(fgMuted))
			})
			ui.Button(tr("Check for updates", "检查更新")).OnClick(func() { a.checkForUpdates(true) })
			ui.Show(func() bool { return a.updateVer.Get() != "" && !a.updateBusy.Get() }, func() {
				ui.PrimaryButton(tr("Install and restart", "安装并重启")).OnClick(a.installUpdate)
			}, nil)
		})
	})
}

// updateAutoCheckItem is the switch for checking for updates when yy
// starts.
func (a *app) updateAutoCheckItem() {
	label := tr("Check for updates automatically", "自动检查更新")
	ui.Column().Style(cardFrame()).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(12)).Children(func() {
			ui.Icon(kit.ClockIcon).Style(s.FontSize(16), s.TextColor(fgMuted))
			ui.Column().Style(s.Grow(1), s.Gap(3), s.MinWidth(0)).Children(func() {
				ui.Text(label).Style(s.FontSize(12.5), s.FontWeight(s.Medium), s.TextColor(fgText))
				ui.Text(tr("Checks once when yy starts", "启动时检查一次")).
					Style(s.FontSize(11.5), s.TextColor(fgMuted))
			})
			settingsSwitch(a.fAutoCheck, label)
		})
	})
}

// updateNotesItem is the release notes of the update a check found, in a
// card that starts folded: a click on its heading opens it to the list.
func (a *app) updateNotesItem() {
	open := ui.NewSignal(false)
	title := tr("Release notes", "更新内容")
	ui.Column().Style(cardFrame()).Children(func() {
		var card *ui.CollapsibleParts
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(12)).Children(func() {
			// The trigger joins the row it is made in, so make it here.
			card = ui.CollapsibleBase(open)
			card.Trigger.Label(title).
				Style(s.Grow(1), s.Align(s.Center), s.Gap(12), s.Cursor(s.CursorPointer)).
				Children(func() {
					ui.Icon(kit.FileIcon).Style(s.FontSize(16), s.TextColor(fgMuted))
					ui.Column().Style(s.Grow(1), s.Gap(3), s.MinWidth(0)).Children(func() {
						ui.Text(title).Style(s.FontSize(12.5), s.FontWeight(s.Medium), s.TextColor(fgText))
						ui.Text(func() string {
							if v := a.updateVer.Get(); v != "" {
								return "yy v" + v
							}
							return "yy v" + Version
						}).Style(s.FontSize(11.5), s.TextColor(fgMuted))
					})
					ui.Icon(func() *ui.SVG {
						if open.Get() {
							return kit.ChevronUpIcon
						}
						return kit.ChevronDownIcon
					}).Style(s.FontSize(12), s.TextColor(fgMuted))
				})
		})
		// The panel joins the card column below the heading row.
		card.Panel(func(panel ui.Element) {
			panel.Style(s.Width(s.Fill), s.Gap(6), s.PaddingTop(8), s.PaddingLeft(28))
			ui.Dynamic(func() {
				notes := a.updateNotes.Get()
				if notes == "" && a.updateVer.Get() == "" {
					// No update is pending: show what the running version
					// changed, so the card is never empty on a release build
					// (a development build shows the newest release).
					notes = releaseNotesFor(changelogMD, Version)
					if notes == "" {
						notes = latestReleaseNotes(changelogMD)
					}
				}
				items := updateNoteItems(notes)
				if len(items) == 0 {
					ui.Text(tr("No release notes yet.", "暂无更新内容。")).
						Style(s.FontSize(11.5), s.TextColor(fgFaint))
					return
				}
				for _, item := range items {
					ui.Text("• "+item).Style(s.FontSize(12), s.TextColor(fgText), s.MaxLines(2))
				}
			})
		})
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
