// The startup and notification preferences: whether yy starts when the
// user logs in, and whether it raises desktop notifications and plays
// their sound.
package app

import "yy/internal/applog"

// openAtLogin reports whether yy starts when the user logs in.
func (c config) openAtLogin() bool { return c.OpenAtLogin != nil && *c.OpenAtLogin }

// notify reports whether yy raises desktop notifications: on by default,
// so only an explicit false turns them off.
func (c config) notify() bool { return c.Notify == nil || *c.Notify }

// sound reports whether a notification plays the system sound: on by
// default.
func (c config) sound() bool { return c.Sound == nil || *c.Sound }

// openAtLoginState is whether the system starts yy at login: what the
// system reports when there is a login item, else the saved setting.
func (a *app) openAtLoginState() bool {
	if a.openAtLogin != nil {
		return a.openAtLogin()
	}
	return a.cfg.openAtLogin()
}

// applyOpenAtLogin tells the system whether yy starts at login, following
// the saved setting.
func (a *app) applyOpenAtLogin() error {
	if a.setOpenAtLogin == nil {
		return nil
	}
	return a.setOpenAtLogin(a.cfg.openAtLogin())
}

// syncOpenAtLogin writes the login entry again when the setting is on but
// the system no longer starts yy at login: the entry names the executable
// by its path, so a moved copy or an entry switched off in Task Manager
// is put back.
func (a *app) syncOpenAtLogin() {
	if a.openAtLogin == nil || a.setOpenAtLogin == nil || !a.cfg.openAtLogin() || a.openAtLogin() {
		return
	}
	if err := a.setOpenAtLogin(true); err != nil {
		applog.Printf("open at login not set: %v", err)
	}
}
