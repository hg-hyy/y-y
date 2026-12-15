package skills

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeCommand(t *testing.T, dir, name, content string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestDiscoverCommands(t *testing.T) {
	user := t.TempDir()
	project := t.TempDir()
	writeCommand(t, user, "Review.md", "---\ndescription: Review a change\n---\nReview this:\n\n$ARGUMENTS\n")
	writeCommand(t, user, "deploy.md", "Deploy the app.\n")
	writeCommand(t, user, "notes.txt", "not a command\n")
	writeCommand(t, filepath.Join(user, "sub"), "nested.md", "nested\n")
	writeCommand(t, project, "review.md", "---\ndescription: Project review\n---\nProject review: $ARGUMENTS\n")

	got := DiscoverCommands([]string{user, project})
	if len(got) != 2 {
		t.Fatalf("found %d commands, want 2: %+v", len(got), got)
	}
	// Sorted case-insensitively: deploy, review.
	if got[0].Name != "deploy" || got[1].Name != "review" {
		t.Fatalf("order = %q, %q", got[0].Name, got[1].Name)
	}
	if got[0].Description != "" || got[0].Template != "Deploy the app." {
		t.Fatalf("deploy = %+v", got[0])
	}
	// The project's file replaced the person's: its description and template.
	if got[1].Description != "Project review" {
		t.Fatalf("review description = %q", got[1].Description)
	}
	if got[1].Template != "Project review: $ARGUMENTS" {
		t.Fatalf("review template = %q", got[1].Template)
	}
	if !strings.HasSuffix(got[1].Path, filepath.Join(project, "review.md")) {
		t.Fatalf("review path = %q", got[1].Path)
	}
}

func TestDiscoverCommandsMissingDirs(t *testing.T) {
	if got := DiscoverCommands([]string{filepath.Join(t.TempDir(), "nope"), ""}); len(got) != 0 {
		t.Fatalf("found %+v in missing dirs", got)
	}
}

func TestCommandExpand(t *testing.T) {
	cases := []struct {
		name     string
		template string
		args     string
		want     string
	}{
		{"placeholder replaced", "Review $ARGUMENTS now", "main.go", "Review main.go now"},
		{"every placeholder", "$ARGUMENTS and $ARGUMENTS", "x", "x and x"},
		{"placeholder with empty args", "Review: $ARGUMENTS", "", "Review:"},
		{"no placeholder appends args", "Deploy the app.", "prod", "Deploy the app.\n\nprod"},
		{"no placeholder no args", "Deploy the app.", "  ", "Deploy the app."},
		{"args are trimmed", "Say $ARGUMENTS", "  hello  ", "Say hello"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c := Command{Name: "x", Template: tc.template}
			if got := c.Expand(tc.args); got != tc.want {
				t.Fatalf("Expand(%q) = %q, want %q", tc.args, got, tc.want)
			}
		})
	}
}

func TestAllowsModel(t *testing.T) {
	cases := []struct {
		text string
		want bool
	}{
		{"---\nname: a\ndescription: d\n---\nbody", true},
		{"---\nname: a\ndescription: d\ndisable-model-invocation: true\n---\nbody", false},
		{"---\nname: a\ndescription: d\ndisable-model-invocation: yes\n---\nbody", false},
		{"---\nname: a\ndescription: d\ndisable-model-invocation: 1\n---\nbody", false},
		{"---\nname: a\ndescription: d\ndisable-model-invocation: false\n---\nbody", true},
		{"no frontmatter", true},
	}
	for _, tc := range cases {
		if got := AllowsModel(tc.text); got != tc.want {
			t.Errorf("AllowsModel(%q) = %v, want %v", tc.text, got, tc.want)
		}
	}
}
