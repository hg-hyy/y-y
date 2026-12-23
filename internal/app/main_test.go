package app

import (
	"os"
	"testing"
)

// TestMain keeps the suite off the real profile: the app reads its config,
// its sessions and its file history from the home and config folders, and a
// test must not see (or write) the ones of whoever runs it. A helper process
// started by a test keeps the profile it inherited, so the two processes
// share one lock folder.
func TestMain(m *testing.M) {
	if os.Getenv("YY_LOCK_CHILD") == "" {
		home, err := os.MkdirTemp("", "yy-test-home-")
		if err != nil {
			panic(err)
		}
		appdata, err := os.MkdirTemp("", "yy-test-appdata-")
		if err != nil {
			panic(err)
		}
		os.Setenv("USERPROFILE", home)
		os.Setenv("HOME", home)
		os.Setenv("APPDATA", appdata)
		os.Setenv("XDG_CONFIG_HOME", appdata)
		os.Setenv("LOCALAPPDATA", appdata)
		os.Setenv("XDG_CACHE_HOME", appdata)
		code := m.Run()
		os.RemoveAll(home)
		os.RemoveAll(appdata)
		os.Exit(code)
	}
	os.Exit(m.Run())
}

// isolateProfile points the config, sessions, file history and cache folders
// at a fresh temp dir, so a test neither sees nor leaves anything in the
// real profile.
func isolateProfile(t *testing.T) {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("APPDATA", dir)
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("USERPROFILE", dir)
	t.Setenv("HOME", dir)
	t.Setenv("LOCALAPPDATA", dir)
	t.Setenv("XDG_CACHE_HOME", dir)
	// The interface language lives in a process-wide kit value; a test that
	// switches to Chinese must not change what the next one sees.
	t.Cleanup(func() { setInterfaceLanguage("en") })
}

// newTestApp makes an app for a test and lets go of its chat folder locks when
// the test ends, so a temporary profile folder can be removed on Windows.
func newTestApp(t *testing.T, cfg config) *app {
	t.Helper()
	a := newApp(cfg)
	t.Cleanup(a.releaseSessionLocks)
	t.Cleanup(a.stopScheduler)
	return a
}
