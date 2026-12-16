package skills

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestInstallText writes a pasted SKILL.md into the user's skills folder,
// finds it with Discover, and refuses unsafe or incomplete input.
func TestInstallText(t *testing.T) {
	home := isolateSkillsHome(t)
	content := "---\nname: pasted\ndescription: A pasted skill\n---\n\nDo the thing.\n"
	name, path, replaced, err := InstallText("", content, false)
	if err != nil {
		t.Fatalf("InstallText: %v", err)
	}
	if name != "pasted" || replaced {
		t.Fatalf("InstallText = (%q, %v), want (pasted, false)", name, replaced)
	}
	wantPath := filepath.Join(home, ".yy", "skills", "pasted", "SKILL.md")
	if path != wantPath {
		t.Fatalf("path = %q, want %q", path, wantPath)
	}
	data, err := os.ReadFile(wantPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != content {
		t.Errorf("written content = %q, want %q", data, content)
	}
	found := Discover([]string{filepath.Dir(filepath.Dir(wantPath))})
	if len(found) != 1 || found[0].Name != "pasted" || found[0].Description != "A pasted skill" {
		t.Fatalf("Discover = %+v, want the installed skill", found)
	}

	// Installing the same name again needs force.
	if _, _, _, err := InstallText("pasted", content, false); err == nil || !strings.Contains(err.Error(), "already installed") {
		t.Fatalf("second install error = %v, want already installed", err)
	}
	updated := "---\nname: pasted\ndescription: Updated\n---\n\nNew body.\n"
	if _, _, replaced, err := InstallText("pasted", updated, true); err != nil || !replaced {
		t.Fatalf("forced install = (replaced=%v, err=%v), want replaced", replaced, err)
	}
	data, _ = os.ReadFile(wantPath)
	if string(data) != updated {
		t.Errorf("content after force = %q, want %q", data, updated)
	}
}

func TestInstallTextRejectsBadInput(t *testing.T) {
	isolateSkillsHome(t)
	good := "---\nname: demo\ndescription: Demo\n---\n\nBody\n"
	cases := []struct {
		name    string
		content string
		want    string
	}{
		{"", "", "empty"},
		{"demo", "no front matter here", "front matter"},
		{"demo", "---\nname: demo\n---\n\nBody\n", "front matter"},
		{"other", good, "names the skill"},
		{"../escape", good, "not a safe folder name"},
		{"", "---\ndescription: No name\n---\n\nBody\n", "give a name"},
	}
	for _, tc := range cases {
		if _, _, _, err := InstallText(tc.name, tc.content, false); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("InstallText(%q, %q) error = %v, want containing %q", tc.name, tc.content, err, tc.want)
		}
	}
	// A CRLF paste is stored with LF line endings.
	home := isolateSkillsHome(t)
	crlf := strings.ReplaceAll("---\r\nname: crlf\r\ndescription: CRLF\r\n---\r\n\r\nBody\r\n", "\r\n", "\r\n")
	if _, _, _, err := InstallText("crlf", crlf, false); err != nil {
		t.Fatalf("CRLF install: %v", err)
	}
	data, err := os.ReadFile(filepath.Join(home, ".yy", "skills", "crlf", "SKILL.md"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "\r\n") {
		t.Error("CRLF content was stored with CRLF line endings")
	}
}
