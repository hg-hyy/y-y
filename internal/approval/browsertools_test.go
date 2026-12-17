package approval

import (
	"strings"
	"testing"
)

// TestBrowserToolsApproval checks how the browser tools are gated: every one
// needs approval, network mode asks before them all, auto mode asks before
// browser_eval (arbitrary page script) but lets the other four run, and
// unsafe mode lets them all run.
func TestBrowserToolsApproval(t *testing.T) {
	for _, name := range []string{"browser_open", "browser_snapshot", "browser_screenshot", "browser_click", "browser_type", "browser_eval"} {
		if !RequiresApproval(name) {
			t.Errorf("RequiresApproval(%q) = false, want true", name)
		}
	}
	cases := []struct {
		mode Mode
		name string
		args string
		want Verdict
	}{
		{Auto, "browser_open", `{"url":"https://example.com"}`, Allow},
		{Network, "browser_open", `{"url":"https://example.com"}`, Ask},
		{Always, "browser_open", `{"url":"https://example.com"}`, Ask},
		{Unsafe, "browser_open", `{"url":"https://example.com"}`, Allow},
		{Auto, "browser_snapshot", `{}`, Allow},
		{Network, "browser_snapshot", `{}`, Ask},
		{Always, "browser_snapshot", `{}`, Ask},
		{Auto, "browser_screenshot", `{}`, Allow},
		{Network, "browser_screenshot", `{}`, Ask},
		{Always, "browser_screenshot", `{}`, Ask},
		{Auto, "browser_click", `{"ref":1}`, Allow},
		{Network, "browser_click", `{"selector":"#go"}`, Ask},
		{Auto, "browser_type", `{"ref":2,"text":"yy","submit":true}`, Allow},
		{Network, "browser_type", `{"ref":2,"text":"yy"}`, Ask},
		{Auto, "browser_eval", `{"script":"document.title"}`, Ask},
		{Network, "browser_eval", `{"script":"document.title"}`, Ask},
		{Always, "browser_eval", `{"script":"document.title"}`, Ask},
		{Unsafe, "browser_eval", `{"script":"document.title"}`, Allow},
	}
	for _, tc := range cases {
		if got := tc.mode.Decide(tc.name, tc.args).Verdict; got != tc.want {
			t.Errorf("%s %s in %s = %v, want %v", tc.mode, tc.name, tc.args, got, tc.want)
		}
	}
}

// TestBrowserToolLabels checks the approval dialog names the address, the
// target element and the script instead of raw JSON.
func TestBrowserToolLabels(t *testing.T) {
	call := Call{Name: "browser_open", Arguments: `{"url":"https://example.com/docs"}`}
	if got := call.Label(); got != "browser_open example.com" {
		t.Errorf("browser_open Label = %q", got)
	}
	if got := call.Detail(); !strings.Contains(got, "https://example.com/docs") || !strings.Contains(got, "right-panel browser") {
		t.Errorf("browser_open Detail = %q, want the address and the right-panel browser", got)
	}
	call = Call{Name: "browser_snapshot", Arguments: `{}`}
	if got := call.Label(); got != "browser_snapshot" {
		t.Errorf("browser_snapshot Label = %q", got)
	}
	if got := call.Detail(); !strings.Contains(got, "right-panel browser") {
		t.Errorf("browser_snapshot Detail = %q", got)
	}
	call = Call{Name: "browser_screenshot", Arguments: `{}`}
	if got := call.Label(); got != "browser_screenshot" {
		t.Errorf("browser_screenshot Label = %q", got)
	}
	if got := call.Detail(); !strings.Contains(got, "right-panel browser") {
		t.Errorf("browser_screenshot Detail = %q", got)
	}
	call = Call{Name: "browser_click", Arguments: `{"ref":3}`}
	if got := call.Label(); got != "browser_click #3" {
		t.Errorf("browser_click ref Label = %q", got)
	}
	if got := call.Detail(); !strings.Contains(got, "#3") {
		t.Errorf("browser_click ref Detail = %q, want #3", got)
	}
	call = Call{Name: "browser_click", Arguments: `{"selector":"#signin"}`}
	if got := call.Label(); got != "browser_click #signin" {
		t.Errorf("browser_click selector Label = %q", got)
	}
	call = Call{Name: "browser_type", Arguments: `{"ref":2,"text":"yy agent"}`}
	if got := call.Label(); got != "browser_type yy agent" {
		t.Errorf("browser_type Label = %q", got)
	}
	if got := call.Detail(); !strings.Contains(got, "yy agent") || !strings.Contains(got, "right-panel browser") {
		t.Errorf("browser_type Detail = %q", got)
	}
	call = Call{Name: "browser_eval", Arguments: `{"script":"return document.title"}`}
	if got := call.Label(); got != "browser_eval return document.title" {
		t.Errorf("browser_eval Label = %q", got)
	}
	if got := call.Detail(); !strings.Contains(got, "return document.title") {
		t.Errorf("browser_eval Detail = %q, want the script", got)
	}
}
