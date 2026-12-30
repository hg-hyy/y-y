package policy

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestPSIdentAndVarEdges covers identifier and variable-reference edges.
func TestPSIdentAndVarEdges(t *testing.T) {
	for s, want := range map[string]bool{
		"": false, "1a": false, "a-b": false, "_": true, "Name_1": true, "x": true,
	} {
		if got := psIdent(s); got != want {
			t.Errorf("psIdent(%q) = %v, want %v", s, got, want)
		}
	}
	cases := []struct {
		text string
		i    int
		name string
		next int
		ok   bool
	}{
		{"", 0, "", 0, false},
		{"abc", 0, "", 0, false},
		{"$", 0, "", 0, false},
		{"$1", 0, "", 0, false},
		{"$Name_1 rest", 0, "name_1", 7, true},
		{"${a}", 0, "a", 4, true},
		{"${ Sp ace }", 0, "", 0, false},
		{"${a", 0, "", 0, false},
	}
	for _, c := range cases {
		name, next, ok := psVarName(c.text, psCodeMask(c.text), c.i)
		if ok != c.ok || name != c.name || next != c.next {
			t.Errorf("psVarName(%q) = (%q,%d,%v), want (%q,%d,%v)", c.text, name, next, ok, c.name, c.next, c.ok)
		}
	}
}

// TestPSQuotedHelpers covers stripPSQuoted, psCommentStart and psSkipString.
func TestPSQuotedHelpers(t *testing.T) {
	if got := stripPSQuoted("# hi\nx"); got != "    \nx" {
		t.Errorf("stripPSQuoted comment = %q", got)
	}
	if got := stripPSQuoted("a; # hi\nb"); got != "a;     \nb" {
		t.Errorf("stripPSQuoted trailing comment = %q", got)
	}
	if got := stripPSQuoted("a#b"); got != "a#b" {
		t.Errorf("stripPSQuoted mid-token hash changed: %q", got)
	}
	if got := stripPSQuoted("\"a`\"b\""); got != strings.Repeat(" ", 6) {
		t.Errorf("stripPSQuoted escaped quote = %q", got)
	}
	if got := stripPSQuoted("'it''s'"); got != strings.Repeat(" ", 7) {
		t.Errorf("stripPSQuoted doubled quote = %q", got)
	}
	if got := stripPSQuoted("\"abc"); got != strings.Repeat(" ", 4) {
		t.Errorf("stripPSQuoted unterminated = %q", got)
	}
	if psCommentStart("  #", 2) != true || psCommentStart("a #", 2) != false ||
		psCommentStart("a;#", 2) != true || psCommentStart("(#", 1) != true {
		t.Error("psCommentStart classification is off")
	}
	if got := psSkipString("\"a`\"b\"", 0); got != 6 {
		t.Errorf("psSkipString escaped quote = %d, want 6", got)
	}
	if got := psSkipString("'it''s'", 0); got != 7 {
		t.Errorf("psSkipString doubled quote = %d, want 7", got)
	}
	if got := psSkipString("\"abc", 0); got != 4 {
		t.Errorf("psSkipString unterminated = %d, want 4", got)
	}
}

// TestPSExpandDoubleQuotedEdges covers escapes, variable expansion and errors.
func TestPSExpandDoubleQuotedEdges(t *testing.T) {
	env := map[string]string{"x": "1", "y": "2"}
	if got, ok := psExpandDoubleQuoted("a`nb$x${y}", env); !ok || got != "anb12" {
		t.Errorf("psExpandDoubleQuoted = %q,%v want anb12,true", got, ok)
	}
	if _, ok := psExpandDoubleQuoted("$missing", env); ok {
		t.Error("a missing variable expanded")
	}
	if _, ok := psExpandDoubleQuoted("$", env); ok {
		t.Error("a bare $ expanded")
	}
	if _, ok := psExpandDoubleQuoted("${}", env); ok {
		t.Error("an empty ${} expanded")
	}
	if got, ok := psExpandDoubleQuoted("a`", env); !ok || got != "a`" {
		t.Errorf("trailing backtick = %q,%v", got, ok)
	}
	if got, ok := psTermValue("'it''s'", env); !ok || got != "it's" {
		t.Errorf("psTermValue single = %q,%v", got, ok)
	}
	if got, ok := psTermValue("\"$x\"", env); !ok || got != "1" {
		t.Errorf("psTermValue double = %q,%v", got, ok)
	}
	if got, ok := psTermValue("$y", env); !ok || got != "2" {
		t.Errorf("psTermValue var = %q,%v", got, ok)
	}
	if _, ok := psTermValue("'unterminated", env); ok {
		t.Error("unterminated single-quoted term accepted")
	}
	if _, ok := psTermValue("\"x\" + \"y\"", env); ok {
		t.Error("a concatenation accepted as one term")
	}
	if _, ok := psTermValue("$missing", env); ok {
		t.Error("unknown variable term accepted")
	}
	if _, ok := psTermValue("", env); ok {
		t.Error("empty term accepted")
	}
}

// TestPSDynamicExprEdges covers psDynamicExprEnd and psAssignmentEnd.
func TestPSDynamicExprEdges(t *testing.T) {
	for _, c := range []struct {
		text  string
		start int
		end   int
		ok    bool
	}{
		{"'a.ps1'", 0, 7, true},
		{"\"a\" + \"b\"", 0, 9, true},
		{"$a\\b.ps1 rest", 0, 8, true},
		{"(a+b) rest", 0, 5, true},
		{"(unclosed", 0, 0, false},
		{"$a+", 0, 3, false},
		{"$1", 0, 0, false},
		{"abc", 0, 0, false},
		{"", 0, 0, true},
	} {
		code := psCodeMask(c.text)
		gotEnd, gotOK := psDynamicExprEnd(c.text, code, stripPSQuoted(c.text), c.start)
		if gotOK != c.ok || gotEnd != c.end {
			t.Errorf("psDynamicExprEnd(%q) = %d,%v want %d,%v", c.text, gotEnd, gotOK, c.end, c.ok)
		}
	}
	endCases := []struct {
		text       string
		start      int
		wantSubstr string
	}{
		{"$x = 1; rest", 5, "1"},
		{"$x = (1 + (2)); y", 5, "(1 + (2))"},
		{"$x = \"a;b\"; y", 5, "\"a;b\""},
		{"$x = 1)", 5, "1"},
	}
	for _, c := range endCases {
		end := psAssignmentEnd(c.text, psCodeMask(c.text), c.start)
		if got := c.text[c.start:end]; got != c.wantSubstr {
			t.Errorf("psAssignmentEnd(%q) = %q, want %q", c.text, got, c.wantSubstr)
		}
	}
}

// TestListingArgsAndFlags covers psListingArgs and isCmdFlag.
func TestListingArgsAndFlags(t *testing.T) {
	cases := []struct {
		s    string
		i    int
		want string
	}{
		{"Get-ChildItem -Path 'a|b' | Select", len("Get-ChildItem "), "-Path 'a|b' "},
		{"ls (a;b) ; next", len("ls "), "(a;b) "},
		{"ls x && y", len("ls "), "x "},
	}
	for _, c := range cases {
		if got := psListingArgs(c.s, c.i); got != c.want {
			t.Errorf("psListingArgs(%q) = %q, want %q", c.s, got, c.want)
		}
	}
	for w, want := range map[string]bool{"/s": true, "/Q": true, "/?": true, "/": false, "/sw": false, "-/": false} {
		if got := isCmdFlag(w); got != want {
			t.Errorf("isCmdFlag(%q) = %v, want %v", w, got, want)
		}
	}
}

// TestSSHConfigParsingEdges covers the SSH config helpers and resolver.
func TestSSHConfigParsingEdges(t *testing.T) {
	if k, v := splitSSHConfigLine("Host example.com"); k != "Host" || v != "example.com" {
		t.Errorf("splitSSHConfigLine Host = %q,%q", k, v)
	}
	if k, v := splitSSHConfigLine("User=me"); k != "User" || v != "me" {
		t.Errorf("splitSSHConfigLine eq = %q,%q", k, v)
	}
	if k, v := splitSSHConfigLine("IdentityFile \"my key\""); k != "IdentityFile" || v != "my key" {
		t.Errorf("splitSSHConfigLine quotes = %q,%q", k, v)
	}
	if k, v := splitSSHConfigLine("OnlyKey"); k != "OnlyKey" || v != "" {
		t.Errorf("splitSSHConfigLine bare = %q,%q", k, v)
	}
	if sshFirstField("   ") != "" || sshFirstField(" a b ") != "a" {
		t.Error("sshFirstField is off")
	}
	if !SSHHostMatches("*.example.com !bad.example.com", "good.example.com") {
		t.Error("glob host did not match")
	}
	if SSHHostMatches("*.example.com !bad.example.com", "bad.example.com") {
		t.Error("negated host matched")
	}
	if SSHHostMatches("[bad", "anything") {
		t.Error("invalid pattern matched")
	}
	home := t.TempDir()
	t.Setenv("USERPROFILE", home)
	t.Setenv("HOME", home)
	sshDir := filepath.Join(home, ".ssh")
	if err := os.MkdirAll(sshDir, 0o700); err != nil {
		t.Fatal(err)
	}
	cfg := strings.Join([]string{
		"# comment",
		"Port 0",
		"Host ignored",
		"  HostName nope",
		"Host target *.example.com !bad.example.com",
		"  HostName real.example.com",
		"  User alice",
		"  Port 2222",
		"  IdentityFile ~/.ssh/id_test",
		"Host target",
		"  Port 0",
		"Match host x",
		"  User nobody",
	}, "\n")
	if err := os.WriteFile(filepath.Join(sshDir, "config"), []byte(cfg), 0o600); err != nil {
		t.Fatal(err)
	}
	got := SSHConfigFor("target")
	if got.HostName != "real.example.com" || got.User != "alice" || got.Port != 2222 || got.Identity != "~/.ssh/id_test" {
		t.Errorf("SSHConfigFor(target) = %+v", got)
	}
	if got := SSHConfigFor("bad.example.com"); got != (SSHConfig{}) {
		t.Errorf("SSHConfigFor(negated) = %+v, want zero", got)
	}
}
