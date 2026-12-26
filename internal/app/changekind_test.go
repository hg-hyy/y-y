// Change kinds told by a file's path, the composition of a turn's changes,
// and the folder shown beside each changed file.
package app

import (
	"strings"
	"testing"
)

// TestChangeKindOf checks the path rules: generated, mock, test, docs, code
// and other, in that order of precedence.
func TestChangeKindOf(t *testing.T) {
	cases := []struct {
		path string
		want changeKind
	}{
		{"internal/app/agent.go", changeCode},
		{"internal/app/agent_test.go", changeTest},
		{"web/src/App.tsx", changeCode},
		{"web/src/App.test.tsx", changeTest},
		{"web/src/App.spec.ts", changeTest},
		{"tests/test_parser.py", changeTest},
		{"internal/app/mocks/client.go", changeMock},
		{"internal/app/__mocks__/api.js", changeMock},
		{"internal/app/fixtures/sample.json", changeMock},
		{"internal/app/mock_client.go", changeMock},
		{"api/user.pb.go", changeGenerated},
		{"api/zz_generated.deepcopy.go", changeGenerated},
		{"vendor/github.com/x/y/z.go", changeGenerated},
		{"web/dist/app.js", changeGenerated},
		{"web/static/app.min.js", changeGenerated},
		{"go.sum", changeGenerated},
		{"docs/2026-12-19-security.md", changeDocs},
		{"README.md", changeDocs},
		{"notes/plan.txt", changeDocs},
		{"internal/app/mocks/mock_test.go", changeMock}, // mock wins over test
		{"docs/README.md", changeDocs},
		{"config/settings.json", changeOther},
		{"Makefile", changeOther},
	}
	for _, c := range cases {
		if got := changeKindOf(c.path); got != c.want {
			t.Errorf("changeKindOf(%q) = %v, want %v", c.path, got, c.want)
		}
	}
}

// TestTurnChangeComposition checks a turn's changed files are summed by
// kind in the fixed order, skipping kinds with no files.
func TestTurnChangeComposition(t *testing.T) {
	changes := []fileChange{
		{Path: "a.go", Kind: changeKindOf("a.go")},
		{Path: "a_test.go", Kind: changeKindOf("a_test.go")},
		{Path: "b.go", Kind: changeKindOf("b.go")},
		{Path: "docs/x.md", Kind: changeKindOf("docs/x.md")},
	}
	got := turnChangeComposition(changes)
	want := strings.Join([]string{
		changeCode.label() + " 2",
		changeTest.label() + " 1",
		changeDocs.label() + " 1",
	}, " · ")
	if got != want {
		t.Fatalf("composition = %q, want %q", got, want)
	}
	if got := turnChangeComposition(nil); got != "" {
		t.Fatalf("empty composition = %q, want empty", got)
	}
}

// TestChangeDirText checks the folder shown beside a changed file is
// relative to the chat's root when inside it, shortened from home when
// outside, and empty for a file at the root.
func TestChangeDirText(t *testing.T) {
	root := "/work/project"
	if got := changeDirText(root, "/work/project/internal/app/agent.go"); got != "internal/app" {
		t.Fatalf("inside root = %q, want internal/app", got)
	}
	if got := changeDirText(root, "/work/project/main.go"); got != "" {
		t.Fatalf("at root = %q, want empty", got)
	}
	if got := changeDirText("", "/other/place/x.go"); got != "/other/place" {
		t.Fatalf("outside with no root = %q", got)
	}
}

// TestTurnFileChangesKind checks the change list labels each file by its
// path kind.
func TestTurnFileChangesKind(t *testing.T) {
	steps := []*step{
		changeStep(1, "/work/a.go", 1, 0, true),
		changeStep(2, "/work/a_test.go", 2, 0, true),
	}
	changes := turnFileChanges(steps)
	if len(changes) != 2 || changes[0].Kind != changeCode || changes[1].Kind != changeTest {
		t.Fatalf("changes = %+v, want code then test", changes)
	}
}
