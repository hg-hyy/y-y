// TestSecurityCommitments ties the key promises of docs/security.md to code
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
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/microsoft/agent-framework-go/agent"
	"github.com/microsoft/agent-framework-go/agent/harness/toolapproval"
	"github.com/microsoft/agent-framework-go/message"
	"github.com/microsoft/agent-framework-go/tool/functool"

	"yy/internal/approval"
	"yy/internal/hooks"
	"yy/internal/mcp"
	"yy/internal/ossandbox"
	"yy/internal/policy"
	"yy/internal/remote"
	"yy/internal/sandbox"
	"yy/internal/seal"
	"yy/internal/toolsurface"
	"yy/internal/transcript"
)

var commitmentAnchorRe = regexp.MustCompile(`<!--\s*commitment:([a-z0-9-]+)\s*-->`)

// TestSecurityCommitments parses the anchors in docs/security.md and runs the
// check of each one. Anchors without a check and checks without an anchor both
// fail, so the doc and the tests cannot drift apart.
func TestSecurityCommitments(t *testing.T) {
	raw, err := os.ReadFile("../../docs/security.md")
	if err != nil {
		t.Fatalf("read docs/security.md: %v", err)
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
	}
	for id := range checks {
		if !found[id] {
			t.Errorf("docs/security.md is missing the anchor <!-- commitment:%s -->", id)
		}
	}
	for id := range found {
		if _, ok := checks[id]; !ok {
			t.Errorf("docs/security.md has <!-- commitment:%s --> with no check in TestSecurityCommitments", id)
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
		"ssh_file", "run_skill_script", "run_script", "browser_eval",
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
// not.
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
	if got := zero.listen(); got != "127.0.0.1:8765" {
		t.Fatalf("default listen = %q, want 127.0.0.1:8765", got)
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
// is refused before git runs.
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
	src, err := os.ReadFile("gitdiff.go")
	if err != nil {
		t.Fatal(err)
	}
	text := string(src)
	for _, bad := range []string{`"sh"`, `"/bin/sh"`, `"bash"`, `"cmd"`, `"cmd.exe"`, `"powershell"`, `"pwsh"`} {
		if strings.Contains(text, bad) {
			t.Errorf("gitdiff.go mentions a shell %s: git must run from an argument list, never a shell", bad)
		}
	}
	if !strings.Contains(text, `exec.CommandContext(ctx, "git", full...)`) {
		t.Error(`gitdiff.go no longer runs git from an argument list (exec.CommandContext(ctx, "git", full...))`)
	}
	// A ref that is not a plain name is refused before git is asked: with
	// PATH emptied of git, an invalid ref still gives errGitBadRef.
	empty := t.TempDir()
	t.Setenv("PATH", empty)
	for _, ref := range []string{"--output=evil", "a..b", "-x", "a b", "ref@{0}"} {
		if _, err := resolveGitDiffRef(t.TempDir(), ref); !errors.Is(err, errGitBadRef) {
			t.Errorf("resolveGitDiffRef(%q) = %v, want errGitBadRef without running git", ref, err)
		}
	}
}

// commitmentWorktreeMerge: merging a worktree branch and discarding a
// worktree run only from the interface, never as model tools; each asks
// for confirmation first, holds the project folder's workspace lock, and
// leaves a line in the audit trail; a conflicting merge is aborted so the
// project folder is left as it was.
func commitmentWorktreeMerge(t *testing.T) {
	for _, name := range toolsurface.Names() {
		for _, bad := range []string{"worktree", "merge", "discard"} {
			if strings.Contains(name, bad) {
				t.Errorf("toolsurface offers the model tool %q: worktree merge and discard stay out of the model's tools", name)
			}
		}
	}
	src, err := os.ReadFile("worktreeflow.go")
	if err != nil {
		t.Fatal(err)
	}
	text := string(src)
	for _, want := range []string{
		"workspacelock.Acquire(mainRoot)",
		`runGit(mainRoot, "merge", "--no-ff", "--no-edit", c.worktreeBranch)`,
		`runGit(mainRoot, "merge", "--abort")`,
		"ui.Dialog(d.flowOpen",
		`a.auditCurrent(audit.TypeFile, "worktree", "merge", c.worktreeBranch+" -> "+target)`,
		`a.auditCurrent(audit.TypeFile, "worktree", "discard", branch)`,
	} {
		if !strings.Contains(text, want) {
			t.Errorf("worktreeflow.go no longer has %s", want)
		}
	}
}

// commitmentHunkUndo: undoing one hunk from the Diff tab is an interface
// action only, never a model tool and never through the approval queue; it
// works only on the chat's own changes, refuses while the chat runs or the
// diff is still being compared, keeps a copy in the file history before
// writing, writes through the sandbox's checked open, audits the undo, and
// puts the viewer back without leaving a copy when the write fails.
func commitmentHunkUndo(t *testing.T) {
	for _, name := range toolsurface.Names() {
		for _, bad := range []string{"hunk", "revert", "undo"} {
			if strings.Contains(name, bad) {
				t.Errorf("toolsurface offers the model tool %q: hunk undo stays out of the model's tools", name)
			}
		}
	}
	src, err := os.ReadFile("diffundo.go")
	if err != nil {
		t.Fatal(err)
	}
	text := string(src)
	for _, want := range []string{
		`if a.diffGitSig().Peek().src != srcChat {`,
		`if c.busy {`,
		`if d.Comparing() {`,
		`g.CheckWrite(ch.Path)`,
		`h.CaptureTurn(abs, c.sid, turn, "diff undo")`,
		`d.Revert(idx)`,
		`g.OpenWrite(abs, perm, true)`,
		`a.auditCurrent(audit.TypeFile, "diff", "undo", ch.Path)`,
		`d.New.Set(orig)`,
		`h.Discard(e.ID)`,
		`a.refreshDiff()`,
	} {
		if !strings.Contains(text, want) {
			t.Errorf("diffundo.go no longer has %s", want)
		}
	}
	// The order is fixed: the guards first, then the saved copy, the revert
	// in the viewer, the checked write and the audit entry.
	order := []string{
		`if a.diffGitSig().Peek().src != srcChat {`,
		`if c.busy {`,
		`if d.Comparing() {`,
		`h.CaptureTurn(abs, c.sid, turn, "diff undo")`,
		`d.Revert(idx)`,
		`g.OpenWrite(abs, perm, true)`,
		`a.auditCurrent(audit.TypeFile, "diff", "undo", ch.Path)`,
	}
	last := -1
	for _, want := range order {
		i := strings.Index(text, want)
		if i < 0 {
			t.Fatalf("diffundo.go lacks %s", want)
		}
		if i <= last {
			t.Errorf("diffundo.go has %s out of order: the guards, the saved copy, the revert, the write and the audit come in that order", want)
		}
		last = i
	}
	// The viewer asks for the app's own hunk actions, not mygo's default
	// ones, which only edit the buffer in memory and never write the file.
	if strings.Contains(text, "DefaultHunkActions") {
		t.Error("diffundo.go uses mygo's default hunk actions, which never write the file")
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
