package remote

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestScopeDowngradeAppliesToExistingSession pins live scope checks on the
// handlers of an already-connected MCP session, not only on a fresh connect.
func TestScopeDowngradeAppliesToExistingSession(t *testing.T) {
	s, _, rt := newTestServer(t, &fakeHost{}, nil)
	addr := s.Listening()
	dev, token, _ := pairDevice(t, s, rt, addr, "phone")
	if ok, err := s.SetScopes(dev.ID, []string{ScopeRead, ScopeChat, ScopeWrite}); err != nil || !ok {
		t.Fatalf("grant write: %v %v", ok, err)
	}
	cs := connect(t, addr, rt, dev.ID, token)
	if _, err := callText(t, cs, "yy_write_file", map[string]any{"path": "before.txt", "content": "before"}); err != nil {
		t.Fatalf("write before downgrade: %v", err)
	}
	if ok, err := s.SetScopes(dev.ID, []string{}); err != nil || !ok {
		t.Fatalf("clear scopes: %v", err)
	}
	if out, err := callText(t, cs, "yy_write_file", map[string]any{"path": "after.txt", "content": "after"}); err == nil {
		t.Fatalf("old session wrote after scopes cleared: %q", out)
	}
	if _, err := os.Stat(filepath.Join(s.opts.Workspace, "after.txt")); !os.IsNotExist(err) {
		t.Fatalf("after.txt exists after denied write: %v", err)
	}
	if out, err := callText(t, cs, "yy_read_file", map[string]any{"path": "before.txt"}); err == nil {
		t.Fatalf("old session read after scopes cleared: %q", out)
	}
	if out, err := callText(t, cs, "yy_bash", map[string]any{"command": "Set-Content -Path bash-after.txt -Value x"}); err == nil {
		t.Fatalf("old session ran bash after scopes cleared: %q", out)
	}
	if _, err := os.Stat(filepath.Join(s.opts.Workspace, "bash-after.txt")); !os.IsNotExist(err) {
		t.Fatalf("bash-after.txt exists after denied bash: %v", err)
	}
}

type bashApproverHost struct {
	fakeHost
	allow bool
	calls int
}

func (h *bashApproverHost) ApproveDirectBash(context.Context, TurnIO, string) (bool, error) {
	h.calls++
	return h.allow, nil
}

func TestRemoteBashNeedsApprovalAndSandbox(t *testing.T) {
	host := &bashApproverHost{allow: false}
	s, _, rt := newTestServer(t, host, nil)
	addr := s.Listening()
	dev, token, _ := pairDevice(t, s, rt, addr, "phone")
	if ok, err := s.SetScopes(dev.ID, []string{ScopeWrite}); err != nil || !ok {
		t.Fatalf("grant write: %v", err)
	}
	cs := connect(t, addr, rt, dev.ID, token)

	if out, err := callText(t, cs, "yy_bash", map[string]any{"command": "Set-Content -Path denied.txt -Value x"}); err == nil {
		t.Fatalf("unapproved bash ran: %q", out)
	}
	if host.calls != 1 {
		t.Fatalf("approval calls = %d, want 1", host.calls)
	}
	if _, err := os.Stat(filepath.Join(s.opts.Workspace, "denied.txt")); !os.IsNotExist(err) {
		t.Fatalf("denied.txt written after refusal: %v", err)
	}

	host.allow = true
	outsidePath := filepath.Join(t.TempDir(), "escaped.txt")
	t.Setenv("YY_AUDIT_OUTSIDE", outsidePath)
	// The path is passed through an env var, so only the kernel sandbox can
	// stop the write; the command must also ask again despite the earlier allow.
	if out, err := callText(t, cs, "yy_bash", map[string]any{"command": "[IO.File]::WriteAllText($env:YY_AUDIT_OUTSIDE, 'escape')"}); err != nil {
		t.Logf("sandboxed outside write returned error (expected): %v (%s)", err, out)
	}
	if _, err := os.Stat(outsidePath); !os.IsNotExist(err) {
		t.Fatalf("sandboxed remote bash wrote outside the workspace: %v", err)
	}
	if host.calls != 2 {
		t.Fatalf("approval calls after second bash = %d, want 2 (no remembered approval)", host.calls)
	}

	out, err := callText(t, cs, "yy_bash", map[string]any{"command": "Set-Content -Path inside-ok.txt -Value OK"})
	if err != nil {
		t.Fatalf("sandboxed inside write failed: %v (%s)", err, out)
	}
	b, rerr := os.ReadFile(filepath.Join(s.opts.Workspace, "inside-ok.txt"))
	if rerr != nil || strings.TrimSpace(string(b)) != "OK" {
		t.Fatalf("inside-ok.txt = %q, err %v", string(b), rerr)
	}
}

func TestEventsRequiresChatScopeAndFreshSelfDeleteAuth(t *testing.T) {
	s, clk, rt := newTestServer(t, &fakeHost{}, nil)
	addr := s.Listening()
	dev, token, _ := pairDevice(t, s, rt, addr, "phone")
	if ok, err := s.SetScopes(dev.ID, []string{ScopeRead}); err != nil || !ok {
		t.Fatal(err)
	}
	hc := &http.Client{Transport: &headerRT{devID: dev.ID, token: token, now: rt.now}, Timeout: 3 * time.Second}
	req, _ := http.NewRequest(http.MethodGet, "http://"+addr+"/events", nil)
	res, err := hc.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = res.Body.Close()
	if res.StatusCode != http.StatusForbidden {
		t.Fatalf("read-only device GET /events = %d, want 403", res.StatusCode)
	}

	fresh := func(nonce string) *http.Request {
		r := httptest.NewRequest(http.MethodDelete, "/devices/"+dev.ID, nil)
		r.Header.Set("Authorization", "Bearer "+token)
		r.Header.Set("X-YY-Device", dev.ID)
		r.Header.Set("X-YY-Time", itoa(clk.now().Unix()))
		r.Header.Set("X-YY-Nonce", nonce)
		return r
	}
	if _, ok := s.authDevice(fresh("self-a")); !ok {
		t.Fatal("fresh self-delete headers rejected")
	}
	if _, ok := s.authDevice(fresh("self-a")); ok {
		t.Fatal("replayed nonce accepted for self-delete")
	}
	stale := fresh("self-stale")
	stale.Header.Set("X-YY-Time", "1")
	if _, ok := s.authDevice(stale); ok {
		t.Fatal("1970 timestamp accepted for self-delete")
	}

	// Filling one device's nonce bucket does not block another device.
	s.nonces[dev.ID] = make(map[string]time.Time, nonceBucketLimit)
	for i := 0; i < nonceBucketLimit; i++ {
		s.nonces[dev.ID]["fill-"+itoa(int64(i))] = clk.now().Add(time.Minute)
	}
	if _, ok := s.authDevice(fresh("self-overflow")); ok {
		t.Fatal("full device bucket accepted another nonce")
	}
	if !s.checkDeviceReplay(fresh("other-device"), "dev_other") {
		t.Fatal("one full device bucket blocked another device's fresh nonce")
	}
}
