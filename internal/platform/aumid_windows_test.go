//go:build windows

package platform

import (
	"strings"
	"testing"
)

// TestSetAppUserModelID checks that SetAppUserModelID reaches the shell API
// and passes its verdict through: a plain id is accepted, while an id the
// API refuses (more than 128 characters, E_INVALIDARG) comes back as an
// error instead of a silent success. Windows does not hand the explicit id
// back through GetApplicationUserModelId, which only reports package
// identities, so the refusal is what a test can observe.
func TestSetAppUserModelID(t *testing.T) {
	if err := SetAppUserModelID("app.yy.desktop"); err != nil {
		t.Fatalf("SetAppUserModelID(valid): %v", err)
	}
	if err := SetAppUserModelID(strings.Repeat("a", 129)); err == nil {
		t.Fatal("SetAppUserModelID(129 characters) = nil, want an error")
	}
}
