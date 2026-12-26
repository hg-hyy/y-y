package app

import (
	"os"
	"testing"
	"time"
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
	dir, err := os.MkdirTemp("", "yy-test-profile-")
	if err != nil {
		t.Fatal(err)
	}
	// Registered before t.Setenv and before newTestApp's cleanups so it runs
	// last (LIFO): goroutines and locks are already released when it runs.
	// Windows handles may still lag briefly, so retry RemoveAll rather than
	// failing the whole suite on a transient non-empty directory error.
	t.Cleanup(func() {
		deadline := time.Now().Add(10 * time.Second)
		for {
			err := os.RemoveAll(dir)
			if err == nil {
				return
			}
			if time.Now().After(deadline) {
				t.Errorf("profile temp dir cleanup failed: %v", err)
				return
			}
			time.Sleep(50 * time.Millisecond)
		}
	})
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
	t.Cleanup(func() {
		a.stopAutoWorklogs(false)
		a.stopScheduler()
		a.closeTerminalsOnly()
		a.releaseSessionLocks()
	})
	return a
}
