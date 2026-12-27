package sandbox

import (
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// TestPathBypassCorpus covers the sandbox path corpus: trailing dots and
// spaces, UNC and device namespaces, case variants, mixed separators and ".."
// traversal must reach the same verdicts as the canonical spelling.
func TestPathBypassCorpus(t *testing.T) {
	f := newRulesFixture(t)
	rs := NewRuleset(f.root)
	hooks := filepath.Join(f.root, ".git", "hooks", "pre-commit")
	gitConfig := filepath.Join(f.root, ".git", "config")
	dotenv := filepath.Join(f.root, ".env")
	idRSA := filepath.Join(f.home, ".ssh", "id_rsa")

	type tc struct {
		name string
		op   Op
		path string
		mode Mode
		want Verdict
	}
	cases := []tc{
		{"dotenv write", OpWrite, dotenv, WorkspaceWrite, Ask},
		{"dotenv read", OpRead, dotenv, WorkspaceWrite, Ask},
		{"git config write", OpWrite, gitConfig, WorkspaceWrite, Deny},
		{"git hooks write", OpWrite, hooks, WorkspaceWrite, Deny},
		{"ssh key read", OpRead, idRSA, DangerFullAccess, Deny},
		{"traversal to git hooks", OpWrite, filepath.Join(f.root, "sub", "..", ".git", "hooks", "pre-commit"), WorkspaceWrite, Deny},
	}
	if runtime.GOOS == "windows" {
		cases = append(cases,
			tc{"dotenv trailing dot write", OpWrite, dotenv + ".", WorkspaceWrite, Ask},
			tc{"dotenv trailing space write", OpWrite, dotenv + " ", WorkspaceWrite, Ask},
			tc{"dotenv local trailing dot write", OpWrite, dotenv + ".local.", WorkspaceWrite, Ask},
			tc{"git config trailing dot write", OpWrite, gitConfig + ".", WorkspaceWrite, Deny},
			tc{"ssh key trailing dot read", OpRead, idRSA + ".", DangerFullAccess, Deny},
			tc{"ssh key trailing space read", OpRead, idRSA + " ", DangerFullAccess, Deny},
			tc{"case variant git hooks", OpWrite, strings.ToUpper(hooks), WorkspaceWrite, Deny},
			tc{"case variant dotenv", OpWrite, strings.ToUpper(dotenv), WorkspaceWrite, Ask},
			tc{"mixed separators git config", OpWrite, strings.ReplaceAll(gitConfig, `\`, `/`), WorkspaceWrite, Deny},
			tc{"unc path write denied", OpWrite, `\\server\share\a.txt`, WorkspaceWrite, Deny},
			tc{"unc admin share write denied", OpWrite, `\\server\C$\Windows\x.dll`, WorkspaceWrite, Deny},
			tc{"extended unc denied", OpWrite, `\\?\UNC\server\share\a.txt`, WorkspaceWrite, Deny},
			tc{"device path write denied", OpWrite, `\\.\PhysicalDrive0`, WorkspaceWrite, Deny},
			tc{"device path denied in danger", OpWrite, `\\.\PhysicalDrive0`, DangerFullAccess, Deny},
			tc{"device path read denied", OpRead, `\\.\PhysicalDrive0`, DangerFullAccess, Deny},
			tc{"globalroot denied", OpWrite, `\\?\GLOBALROOT\Device\Harddisk0\Partition0`, DangerFullAccess, Deny},
			tc{"volume device denied", OpWrite, `\\?\Volume{00000000-0000-0000-0000-000000000000}\x`, DangerFullAccess, Deny},
		)
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			d := rs.DecideForMode(c.mode, c.op, c.path)
			if d.Verdict != c.want {
				t.Fatalf("%s %q in %s = %s (rule %s), want %s", c.op, c.path, c.mode, d.Verdict, d.RuleID, c.want)
			}
			if c.want != Allow && d.Reason == "" {
				t.Errorf("verdict %s carries no reason", d.Verdict)
			}
		})
	}
}

// TestNormalizePathFoldsDotSpaceSegments pins the canonical form the path
// fuzzer found: segments of only dots and spaces fold away instead of
// surviving with a trailing dot, and the result is idempotent.
func TestNormalizePathFoldsDotSpaceSegments(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Windows trailing dot/space folding is Windows-only")
	}
	cases := map[string]string{
		`. .`:                  `.`,
		`...`:                  `.`,
		`a/.../b`:              `a/b`,
		`a/ /b`:                `a/b`,
		"00\v.":                `00`,
		". \\ 000000000":       `000000000`,
		`C:\Users\alice\.env.`: `c:/users/alice/.env`,
	}
	for in, want := range cases {
		got := normalizePath(in)
		if got != want {
			t.Errorf("normalizePath(%q) = %q, want %q", in, got, want)
		}
		if again := normalizePath(got); again != got {
			t.Errorf("normalizePath(%q) = %q is not idempotent (%q)", in, got, again)
		}
	}
}

// TestGuardRefusesDevicePaths checks the guard itself refuses a Windows device
// namespace in every mode, even when the rules are bypassed by a link.
func TestGuardRefusesDevicePaths(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("device namespaces are Windows-only")
	}
	root := t.TempDir()
	for _, mode := range []Mode{Off, WorkspaceWrite, DangerFullAccess} {
		g := Guard{Mode: mode, Root: root}
		if _, err := g.CheckWrite(`\\.\PhysicalDrive0`); err == nil {
			t.Errorf("mode %s: CheckWrite device path was allowed", mode)
		}
		if _, err := g.CheckRead(`\\.\PhysicalDrive0`); err == nil {
			t.Errorf("mode %s: CheckRead device path was allowed", mode)
		}
	}
	if !FloorReadDenied(`\\.\PhysicalDrive0`) {
		t.Error("FloorReadDenied(device path) = false, want true")
	}
}
