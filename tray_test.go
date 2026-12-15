package main

import "testing"

// TestCloseToTray keeps the rule that decides whether closing the window
// hides it or quits. A quit in progress always closes the window for good, so
// the icon can be taken down and no ghost is left in the notification area.
func TestCloseToTray(t *testing.T) {
	for _, tc := range []struct {
		name     string
		tray     bool
		quitting bool
		want     bool
	}{
		{"no tray quits", false, false, false},
		{"tray hides", true, false, true},
		{"quitting closes", true, true, false},
		{"no tray quitting", false, true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := staysInTray(tc.tray, tc.quitting); got != tc.want {
				t.Fatalf("staysInTray(%v, %v) = %v, want %v", tc.tray, tc.quitting, got, tc.want)
			}
		})
	}
}
