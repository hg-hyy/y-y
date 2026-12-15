package skills

import (
	"os"
	"path/filepath"
	"testing"
)

func writeSkill(t *testing.T, dir, name, body string) string {
	t.Helper()
	d := filepath.Join(dir, name)
	if err := os.MkdirAll(d, 0o755); err != nil {
		t.Fatal(err)
	}
	f := filepath.Join(d, "SKILL.md")
	if err := os.WriteFile(f, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return f
}

func TestFrontMatter(t *testing.T) {
	cases := []struct {
		name string
		text string
		want map[string]string
	}{
		{
			name: "name and description",
			text: "---\nname: release\ndescription: Cut a release.\n---\n# body\n",
			want: map[string]string{"name": "release", "description": "Cut a release."},
		},
		{
			name: "quoted values and comments",
			text: "---\n# a comment\nname: \"deploy\"\ndescription: 'Ship it'\n---\n",
			want: map[string]string{"name": "deploy", "description": "Ship it"},
		},
		{
			name: "folded value over indented lines",
			text: "---\nname: release\ndescription: >\n  Cut a release:\n  bump, tag, publish.\n---\n",
			want: map[string]string{"name": "release", "description": "Cut a release: bump, tag, publish."},
		},
		{
			name: "no front matter",
			text: "# just a heading\n",
			want: map[string]string{},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := FrontMatter(tc.text)
			for k, v := range tc.want {
				if got[k] != v {
					t.Errorf("%s = %q, want %q", k, got[k], v)
				}
			}
			if len(got) != len(tc.want) {
				t.Errorf("got %v, want %v", got, tc.want)
			}
		})
	}
}

func TestDiscover(t *testing.T) {
	user := t.TempDir()
	project := t.TempDir()
	writeSkill(t, user, "release", "---\nname: release\ndescription: Cut a release.\n---\n")
	writeSkill(t, user, "notes", "---\ndescription: Take notes.\n---\n")
	writeSkill(t, user, "hidden", "---\nname: hidden\ndescription: Only for slash.\ndisable-model-invocation: true\n---\n")
	// The project replaces the person's release skill.
	projPath := writeSkill(t, project, "release", "---\nname: release\ndescription: Project release.\n---\n")

	got := Discover([]string{user, project})
	byName := map[string]Skill{}
	for _, s := range got {
		byName[s.Name] = s
	}
	if s := byName["release"]; s.Path != projPath || s.Description != "Project release." {
		t.Errorf("release = %+v, want the project's", s)
	}
	if s := byName["notes"]; s.Name != "notes" || s.Description != "Take notes." || !s.ModelInvocation {
		t.Errorf("notes = %+v, want the directory name and its description", s)
	}
	if s := byName["hidden"]; s.ModelInvocation {
		t.Errorf("hidden = %+v, want model invocation off", s)
	}
	if len(got) != 3 {
		t.Errorf("got %d skills, want 3: %+v", len(got), got)
	}
	// Names come out sorted.
	for i := 1; i < len(got); i++ {
		if got[i-1].Name > got[i].Name {
			t.Errorf("not sorted: %v", got)
		}
	}
}
