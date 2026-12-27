package sandbox

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"yy/internal/seal"
)

// rulesFixture is a hermetic home, workspace and set of environment folders
// for the rules tests.
type rulesFixture struct {
	home, root, appData, localAppData, temp string
}

func newRulesFixture(t *testing.T) rulesFixture {
	t.Helper()
	home := t.TempDir()
	root := t.TempDir()
	f := rulesFixture{
		home:         home,
		root:         root,
		appData:      filepath.Join(home, "AppData", "Roaming"),
		localAppData: filepath.Join(home, "AppData", "Local"),
		temp:         filepath.Join(home, "Temp"),
	}
	for _, d := range []string{f.appData, f.localAppData, f.temp, filepath.Join(home, ".yy", "workspace"), filepath.Join(root, ".git", "hooks")} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("APPDATA", f.appData)
	t.Setenv("LOCALAPPDATA", f.localAppData)
	t.Setenv("TEMP", f.temp)
	t.Setenv("TMP", f.temp)
	t.Setenv("SystemRoot", `C:\Windows`)
	t.Setenv("ProgramFiles", `C:\Program Files`)
	t.Setenv("ProgramFiles(x86)", `C:\Program Files (x86)`)
	t.Setenv("ProgramData", `C:\ProgramData`)
	return f
}

// TestRulesTable covers the three rule layers, the default and the mode
// relaxation across read, write and delete.
func TestRulesTable(t *testing.T) {
	f := newRulesFixture(t)
	rs := NewRuleset(f.root)
	cases := []struct {
		name string
		op   Op
		path string
		mode Mode
		want Verdict
		rule string
	}{
		{"workspace read", OpRead, "notes.txt", WorkspaceWrite, Allow, "preset-workspace"},
		{"workspace write", OpWrite, "notes.txt", WorkspaceWrite, Allow, "preset-workspace"},
		{"workspace delete asks", OpDelete, "notes.txt", WorkspaceWrite, Ask, "preset-workspace"},
		{"node_modules delete allowed", OpDelete, "node_modules/x/y.js", WorkspaceWrite, Allow, "preset-build"},
		{"dist delete allowed", OpDelete, "dist/app.js", WorkspaceWrite, Allow, "preset-build"},
		{"temp write allowed", OpWrite, filepath.Join(f.temp, "a.txt"), WorkspaceWrite, Allow, "preset-cache"},
		{"go build cache allowed", OpWrite, filepath.Join(f.localAppData, "go-build", "x"), WorkspaceWrite, Allow, "preset-cache"},

		{"windows read allowed", OpRead, `C:\Windows\System32\drivers\etc\hosts`, DangerFullAccess, Allow, "floor-windows"},
		{"windows write denied", OpWrite, `C:\Windows\System32\evil.dll`, DangerFullAccess, Deny, "floor-windows"},
		{"windows delete denied", OpDelete, `C:\Windows\notepad.exe`, WorkspaceWrite, Deny, "floor-windows"},
		{"program files write denied", OpWrite, `C:\Program Files\App\x.exe`, DangerFullAccess, Deny, "floor-program-files"},
		{"program files x86 write denied", OpWrite, `C:\Program Files (x86)\App\x.exe`, DangerFullAccess, Deny, "floor-program-files-x86"},
		{"programdata write denied", OpWrite, `C:\ProgramData\App\x.dat`, DangerFullAccess, Deny, "floor-programdata"},

		{"ssh private key read denied", OpRead, filepath.Join(f.home, ".ssh", "id_ed25519"), DangerFullAccess, Deny, "floor-ssh-key"},
		{"ssh public key read allowed", OpRead, filepath.Join(f.home, ".ssh", "id_ed25519.pub"), DangerFullAccess, Allow, "floor-ssh-pub"},
		{"ssh public key write denied", OpWrite, filepath.Join(f.home, ".ssh", "id_ed25519.pub"), DangerFullAccess, Deny, "floor-ssh-pub"},
		{"ssh known_hosts read asks", OpRead, filepath.Join(f.home, ".ssh", "known_hosts"), DangerFullAccess, Ask, "floor-ssh"},
		{"ssh authorized_keys write denied", OpWrite, filepath.Join(f.home, ".ssh", "authorized_keys"), WorkspaceWrite, Deny, "floor-ssh"},
		{"aws credentials denied", OpRead, filepath.Join(f.home, ".aws", "credentials"), DangerFullAccess, Deny, "floor-aws"},
		{"gnupg denied", OpRead, filepath.Join(f.home, ".gnupg", "secring.gpg"), DangerFullAccess, Deny, "floor-gnupg"},
		{"azure denied", OpRead, filepath.Join(f.home, ".azure", "accessTokens.json"), DangerFullAccess, Deny, "floor-azure"},
		{"gcloud denied", OpRead, filepath.Join(f.appData, "gcloud", "credentials.db"), DangerFullAccess, Deny, "floor-gcloud"},
		{"chrome cookies denied", OpRead, filepath.Join(f.localAppData, "Google", "Chrome", "User Data", "Default", "Cookies"), DangerFullAccess, Deny, "floor-chrome-cookies"},
		{"chrome login denied", OpRead, filepath.Join(f.localAppData, "Google", "Chrome", "User Data", "Profile 2", "Login Data"), DangerFullAccess, Deny, "floor-chrome-login"},
		{"edge cookies denied", OpRead, filepath.Join(f.localAppData, "Microsoft", "Edge", "User Data", "Default", "Network", "Cookies"), DangerFullAccess, Deny, "floor-edge-cookies"},
		{"edge login denied", OpRead, filepath.Join(f.localAppData, "Microsoft", "Edge", "User Data", "Profile 1", "Login Data"), DangerFullAccess, Deny, "floor-edge-login"},
		{"startup write denied", OpWrite, filepath.Join(f.appData, "Microsoft", "Windows", "Start Menu", "Programs", "Startup", "x.lnk"), DangerFullAccess, Deny, "floor-startup"},

		{"yy data read denied", OpRead, filepath.Join(f.home, ".yy", "config.json"), DangerFullAccess, Deny, "floor-yy-data"},
		{"yy auth read denied", OpRead, filepath.Join(f.home, ".yy", "auth.json"), WorkspaceWrite, Deny, "floor-yy-data"},
		{"yy workspace write allowed", OpWrite, filepath.Join(f.home, ".yy", "workspace", "a.txt"), WorkspaceWrite, Allow, "floor-yy-workspace"},
		{"yy workspace delete asks", OpDelete, filepath.Join(f.home, ".yy", "workspace", "a.txt"), WorkspaceWrite, Ask, "floor-yy-workspace"},
		{"yy chatspace write allowed", OpWrite, filepath.Join(f.home, ".yy", "chatspace", "2026-01-01-chat-abcdef", "a.txt"), WorkspaceWrite, Allow, "floor-yy-chatspace"},
		{"yy chatspace delete asks", OpDelete, filepath.Join(f.home, ".yy", "chatspace", "2026-01-01-chat-abcdef", "a.txt"), WorkspaceWrite, Ask, "floor-yy-chatspace"},
		{"yy workspaces write allowed", OpWrite, filepath.Join(f.home, ".yy", "workspaces", "2026-01-01-chat-abcdef", "a.txt"), WorkspaceWrite, Allow, "floor-yy-workspaces"},
		{"yy workspaces delete asks", OpDelete, filepath.Join(f.home, ".yy", "workspaces", "2026-01-01-chat-abcdef", "a.txt"), WorkspaceWrite, Ask, "floor-yy-workspaces"},
		{"yy worktrees write allowed", OpWrite, filepath.Join(f.home, ".yy", "worktrees", "c1", "a.txt"), WorkspaceWrite, Allow, "floor-yy-worktrees"},
		{"yy rules file write denied", OpWrite, filepath.Join(f.home, ".yy", "sandbox_rules.json"), DangerFullAccess, Deny, "floor-yy-rules"},
		{"yy sessions read denied", OpRead, filepath.Join(f.home, ".yy", "sessions", "s1", "transcript.json"), DangerFullAccess, Deny, "floor-yy-data"},

		{"git hooks write denied", OpWrite, filepath.Join(f.root, ".git", "hooks", "pre-commit"), WorkspaceWrite, Deny, "floor-git-hooks"},
		{"git hooks delete denied", OpDelete, filepath.Join(f.root, ".git", "hooks", "pre-commit"), WorkspaceWrite, Deny, "floor-git-hooks"},
		{"git config write denied", OpWrite, filepath.Join(f.root, ".git", "config"), WorkspaceWrite, Deny, "floor-git-config"},
		{"env write asks", OpWrite, filepath.Join(f.root, ".env"), WorkspaceWrite, Ask, "floor-dotenv"},
		{"env local write asks", OpWrite, filepath.Join(f.root, ".env.local"), WorkspaceWrite, Ask, "floor-dotenv-local"},
		{"env read asks", OpRead, filepath.Join(f.root, ".env"), WorkspaceWrite, Ask, "floor-dotenv"},
		{"env delete asks", OpDelete, filepath.Join(f.root, ".env"), WorkspaceWrite, Ask, "floor-dotenv"},
		{"env write in danger mode still asks", OpWrite, filepath.Join(f.root, ".env"), DangerFullAccess, Ask, "floor-dotenv"},

		{"outside write in workspace_write denied", OpWrite, filepath.Join(f.home, "outside.txt"), WorkspaceWrite, Deny, "default-write"},
		{"outside write in danger allowed", OpWrite, filepath.Join(f.home, "outside.txt"), DangerFullAccess, Allow, "default-write"},
		{"outside write in off allowed", OpWrite, filepath.Join(f.home, "outside.txt"), Off, Allow, "default-write"},
		{"outside delete in danger allowed", OpDelete, filepath.Join(f.home, "outside.txt"), DangerFullAccess, Allow, "default-delete"},
		{"outside read allowed", OpRead, filepath.Join(f.home, "notes.txt"), WorkspaceWrite, Allow, "default-read"},
		{"floor deny holds in danger", OpWrite, filepath.Join(f.home, ".ssh", "authorized_keys"), DangerFullAccess, Deny, "floor-ssh"},
		{"floor deny holds in off", OpRead, filepath.Join(f.home, ".ssh", "id_rsa"), Off, Deny, "floor-ssh-key"},
		{"forward slash workspace allowed", OpWrite, filepath.ToSlash(filepath.Join(f.root, "a.txt")), WorkspaceWrite, Allow, "preset-workspace"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			d := rs.DecideForMode(tc.mode, tc.op, tc.path)
			if d.Verdict != tc.want {
				t.Fatalf("%s %s in %s = %s (rule %s, %s), want %s", tc.op, tc.path, tc.mode, d.Verdict, d.RuleID, d.Reason, tc.want)
			}
			if tc.rule != "" && d.RuleID != tc.rule {
				t.Errorf("rule = %q, want %q", d.RuleID, tc.rule)
			}
			if d.Verdict != Allow && d.Reason == "" {
				t.Errorf("verdict %s carries no reason", d.Verdict)
			}
		})
	}
}

// TestRulesWindowsAliases covers the Windows path spellings: case variants,
// the \\?\ prefix and dot segments. Spellings that only mean something on
// Windows are checked there; elsewhere a backslash is an ordinary file name
// character, so only the dot-segment alias applies.
func TestRulesWindowsAliases(t *testing.T) {
	f := newRulesFixture(t)
	rs := NewRuleset(f.root)
	hooks := filepath.Join(f.root, ".git", "hooks", "pre-commit")
	aliases := []string{hooks, filepath.Join(f.root, "sub", "..", ".git", "hooks", "pre-commit")}
	if runtime.GOOS == "windows" {
		aliases = append(aliases, `\\?\`+hooks, strings.ToUpper(hooks))
	}
	for _, p := range aliases {
		if d := rs.DecideForMode(WorkspaceWrite, OpWrite, p); d.Verdict != Deny || d.RuleID != "floor-git-hooks" {
			t.Errorf("write %q = %s (rule %s), want deny floor-git-hooks", p, d.Verdict, d.RuleID)
		}
	}
	// A relative path resolves under the workspace root.
	rel := filepath.Join(".git", "hooks", "post-commit")
	if runtime.GOOS == "windows" {
		rel = `.git\hooks\post-commit`
	}
	if d := rs.DecideForMode(WorkspaceWrite, OpWrite, rel); d.Verdict != Deny {
		t.Errorf("relative .git/hooks write = %s, want deny", d.Verdict)
	}
}

// TestRulesLinkToSSH checks the stricter-of-two-paths rule: a link or
// junction inside the workspace that points at ~/.ssh is judged by its target.
func TestRulesLinkToSSH(t *testing.T) {
	f := newRulesFixture(t)
	ssh := filepath.Join(f.home, ".ssh")
	if err := os.MkdirAll(ssh, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(ssh, "id_ed25519"), []byte("key"), 0o600); err != nil {
		t.Fatal(err)
	}
	alias := filepath.Join(f.root, "keys")
	if !linkDir(t, ssh, alias) {
		t.Skip("directory links are not available on this machine")
	}
	rs := NewRuleset(f.root)
	if d := rs.DecideForMode(WorkspaceWrite, OpRead, filepath.Join(alias, "id_ed25519")); d.Verdict != Deny || d.RuleID != "floor-ssh-key" {
		t.Errorf("read through link = %s (rule %s), want deny floor-ssh-key", d.Verdict, d.RuleID)
	}
	if d := rs.DecideForMode(WorkspaceWrite, OpWrite, filepath.Join(alias, "authorized_keys")); d.Verdict != Deny {
		t.Errorf("write through link = %s, want deny", d.Verdict)
	}
}

// TestRulesUserLayer checks ~/.yy/sandbox_rules.json: a user rule can allow a
// path outside the workspace and deny one inside it, cannot override a floor
// rule, and invalid entries and unresolvable variables are skipped.
func TestRulesUserLayer(t *testing.T) {
	f := newRulesFixture(t)
	extra := filepath.Join(f.home, "data")
	if err := os.MkdirAll(extra, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("YY_RULES_TEST_DIR", extra)
	file := map[string]any{
		"rules": []map[string]string{
			{"id": "user-allow-data", "path": "%YY_RULES_TEST_DIR%/**", "op": "write", "verdict": "allow", "note": "my data folder"},
			{"id": "user-allow-yy", "path": "~/.yy/**", "op": "read", "verdict": "allow"},
			{"id": "user-deny-out", "path": "out/**", "op": "read", "verdict": "deny", "note": "generated"},
			{"id": "user-missing-var", "path": "%YY_RULES_NO_SUCH_VAR%/**", "op": "write", "verdict": "allow"},
			{"id": "user-bad-op", "path": "x/**", "op": "execute", "verdict": "allow"},
			{"id": "user-bad-verdict", "path": "x/**", "op": "read", "verdict": "maybe"},
		},
	}
	raw, err := json.Marshal(file)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(f.home, ".yy", "sandbox_rules.json")
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := seal.SignFile(path, raw); err != nil {
		t.Fatal(err)
	}
	rs := NewRuleset(f.root)
	if d := rs.DecideForMode(WorkspaceWrite, OpWrite, filepath.Join(extra, "a.txt")); d.Verdict != Allow || d.RuleID != "user-allow-data" {
		t.Errorf("user allow = %s (rule %s), want allow user-allow-data", d.Verdict, d.RuleID)
	}
	if d := rs.DecideForMode(WorkspaceWrite, OpDelete, filepath.Join(extra, "a.txt")); d.Verdict != Deny {
		t.Errorf("user allow for write also allowed delete: %s", d.Verdict)
	}
	// A user rule cannot open ~/.yy: the floor layer runs first.
	if d := rs.DecideForMode(WorkspaceWrite, OpRead, filepath.Join(f.home, ".yy", "config.json")); d.Verdict != Deny || d.RuleID != "floor-yy-data" {
		t.Errorf("user rule overrode floor = %s (rule %s), want deny floor-yy-data", d.Verdict, d.RuleID)
	}
	// A user deny beats the preset workspace allow.
	if d := rs.DecideForMode(WorkspaceWrite, OpRead, filepath.Join(f.root, "out", "a.txt")); d.Verdict != Deny || d.RuleID != "user-deny-out" {
		t.Errorf("user deny = %s (rule %s), want deny user-deny-out", d.Verdict, d.RuleID)
	}
	// An unresolvable variable drops the rule; it does not allow everything.
	if d := rs.DecideForMode(WorkspaceWrite, OpWrite, filepath.Join(f.home, "other", "a.txt")); d.Verdict != Deny {
		t.Errorf("write to unrelated path = %s, want deny", d.Verdict)
	}
}

// TestRulesMissingUserFile checks a missing or broken rules file leaves the
// floor and preset layers working.
func TestRulesMissingUserFile(t *testing.T) {
	f := newRulesFixture(t)
	if err := os.WriteFile(filepath.Join(f.home, ".yy", "sandbox_rules.json"), []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	rs := NewRuleset(f.root)
	if d := rs.DecideForMode(WorkspaceWrite, OpWrite, "a.txt"); d.Verdict != Allow {
		t.Errorf("workspace write with a broken rules file = %s, want allow", d.Verdict)
	}
	if d := rs.DecideForMode(WorkspaceWrite, OpWrite, filepath.Join(f.home, ".ssh", "id_rsa")); d.Verdict != Deny {
		t.Errorf("ssh key write with a broken rules file = %s, want deny", d.Verdict)
	}
}

// TestRulesGuardIntegration checks the guard applies the rules: writing git
// hooks is refused, .env is allowed at the tool layer (the approval layer
// asks), and reading a private key is refused even with the sandbox off.
func TestRulesGuardIntegration(t *testing.T) {
	f := newRulesFixture(t)
	g := Guard{Mode: WorkspaceWrite, Root: f.root}
	if _, err := g.CheckWrite(filepath.Join(f.root, ".git", "hooks", "pre-commit")); err == nil {
		t.Fatal("CheckWrite of a git hook was allowed")
	} else if _, ok := err.(*RuleDenied); !ok {
		t.Fatalf("error = %T (%v), want *RuleDenied", err, err)
	}
	if _, err := g.CheckWrite(filepath.Join(f.root, ".env")); err != nil {
		t.Fatalf("CheckWrite of .env was refused at the tool layer: %v", err)
	}
	off := Guard{Mode: Off, Root: f.root}
	if _, err := off.CheckRead(filepath.Join(f.home, ".ssh", "id_ed25519")); err == nil {
		t.Fatal("CheckRead of a private key with the sandbox off was allowed")
	}
}

// TestFloorReadDenied: the helper used by prompt @path imports refuses
// private keys, credential folders, yy's own data and anything the floor
// only allows after asking, while a normal file is readable.
func TestFloorReadDenied(t *testing.T) {
	f := newRulesFixture(t)
	denied := []string{
		filepath.Join(f.home, ".ssh", "id_rsa"),
		filepath.Join(f.home, ".ssh", "config"),
		filepath.Join(f.home, ".aws", "credentials"),
		filepath.Join(f.home, ".yy", "auth.json"),
	}
	for _, p := range denied {
		if !FloorReadDenied(p) {
			t.Errorf("FloorReadDenied(%s) = false, want true", p)
		}
	}
	allowed := []string{
		filepath.Join(f.root, "AGENTS.md"),
		filepath.Join(f.home, ".ssh", "id_rsa.pub"),
		filepath.Join(f.home, ".yy", "workspace", "notes.md"),
	}
	for _, p := range allowed {
		if FloorReadDenied(p) {
			t.Errorf("FloorReadDenied(%s) = true, want false", p)
		}
	}
}

// TestUserAskRuleHoldsInDangerMode checks a user rule's ask verdict is not
// relaxed away in danger_full_access or off modes: the person wrote it to
// tighten the path.
func TestUserAskRuleHoldsInDangerMode(t *testing.T) {
	f := newRulesFixture(t)
	path := filepath.Join(f.home, ".yy", "sandbox_rules.json")
	data := []byte(`{"rules":[{"id":"u-ask","path":"out/**","write":"ask"}]}`)
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := seal.SignFile(path, data); err != nil {
		t.Fatal(err)
	}
	rs := NewRuleset(f.root)
	for _, mode := range []Mode{DangerFullAccess, Off} {
		if d := rs.DecideForMode(mode, OpWrite, filepath.Join(f.root, "out", "a.txt")); d.Verdict != Ask || d.RuleID != "u-ask" {
			t.Errorf("user ask rule in %s = %s (rule %s), want ask u-ask", mode, d.Verdict, d.RuleID)
		}
	}
}

// TestDecideLinkWriteNotAllowedByPreset checks a write through a link that
// leaves the workspace does not inherit the workspace allow rule: the real
// path falls through to the default (ask), which workspace_write refuses.
func TestDecideLinkWriteNotAllowedByPreset(t *testing.T) {
	f := newRulesFixture(t)
	outside := filepath.Join(f.home, "outside")
	if err := os.MkdirAll(outside, 0o755); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(f.root, "link")
	if !linkDir(t, outside, link) {
		t.Skip("directory links are not available on this machine")
	}
	rs := NewRuleset(f.root)
	if d := rs.Decide(OpWrite, filepath.Join(link, "a.txt")); d.Verdict != Ask || d.Source != "default" {
		t.Errorf("write through link = %s (rule %s, source %s), want default ask", d.Verdict, d.RuleID, d.Source)
	}
	if d := rs.DecideForMode(WorkspaceWrite, OpWrite, filepath.Join(link, "a.txt")); d.Verdict != Deny {
		t.Errorf("workspace write through link = %s, want deny", d.Verdict)
	}
}

// TestRulesetCachedPerRootAndEnvironment checks a ruleset is compiled once
// for the same root, environment and user rules, and compiled afresh when
// the environment the patterns expand against changes.
func TestRulesetCachedPerRootAndEnvironment(t *testing.T) {
	f := newRulesFixture(t)
	rs1 := NewRuleset(f.root)
	if rs2 := NewRuleset(f.root); rs2 != rs1 {
		t.Fatal("NewRuleset rebuilt an unchanged ruleset instead of reusing the cached one")
	}
	t.Setenv("TEMP", t.TempDir())
	if rs3 := NewRuleset(f.root); rs3 == rs1 {
		t.Fatal("NewRuleset reused a ruleset compiled against another environment")
	}
}
