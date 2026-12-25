package memory

import (
	"path/filepath"
	"strings"
	"testing"
)

// TestBlockForGatesOnRelevance checks the zero-injection gate: the block
// lists only the notes that match the opening message, and a message that
// matches nothing gets the instructions and an explicit "no notes matched"
// line instead of the whole index.
func TestBlockForGatesOnRelevance(t *testing.T) {
	s := New(t.TempDir())
	project := filepath.Join(t.TempDir(), "p")
	for _, e := range []Entry{
		{Name: "build-notes", Description: "How to build", Content: "Run go build."},
		{Name: "reply-style", Description: "How the person likes answers", Content: "Be brief."},
		{Name: "db-port", Description: "Database port", Content: "Postgres listens on port 5432."},
		{Name: "cn-deploy", Description: "数据库端口与部署说明", Content: "使用 5432 端口。"},
	} {
		if _, err := s.Write(Project, project, e); err != nil {
			t.Fatal(err)
		}
	}
	cases := []struct {
		query string
		want  []string
		deny  []string
	}{
		{"how do I build the project?", []string{"build-notes"}, []string{"reply-style", "db-port", "cn-deploy"}},
		{"remember my reply style", []string{"reply-style"}, []string{"build-notes", "db-port"}},
		{"hello there", nil, []string{"build-notes", "reply-style", "db-port", "cn-deploy"}},
		{"数据库端口是什么", []string{"cn-deploy"}, []string{"build-notes", "reply-style"}},
	}
	for _, tc := range cases {
		block := s.BlockFor(project, tc.query)
		if !strings.Contains(block, "<memory>") || !strings.Contains(block, "memory_search") {
			t.Errorf("query %q: block lacks the instructions:\n%s", tc.query, block)
		}
		for _, w := range tc.want {
			if !strings.Contains(block, "- [project] "+w+" ") {
				t.Errorf("query %q: block lacks %q:\n%s", tc.query, w, block)
			}
		}
		for _, d := range tc.deny {
			if strings.Contains(block, d) {
				t.Errorf("query %q: block lists irrelevant %q:\n%s", tc.query, d, block)
			}
		}
		if len(tc.want) == 0 && !strings.Contains(block, "no notes matched this message") {
			t.Errorf("query %q: block does not say nothing matched:\n%s", tc.query, block)
		}
	}
	// A blank query turns the gate off: every note is listed, as Block does.
	all := s.BlockFor(project, "")
	for _, name := range []string{"build-notes", "reply-style", "db-port", "cn-deploy"} {
		if !strings.Contains(all, name) {
			t.Errorf("blank query: ungated block lacks %q:\n%s", name, all)
		}
	}
	if all != s.Block(project) {
		t.Error("BlockFor with a blank query differs from Block")
	}
}

// TestInjectedNamesForMatchesGatedBlock checks the names the metrics record
// are the notes the gated block actually lists.
func TestInjectedNamesForMatchesGatedBlock(t *testing.T) {
	s := New(t.TempDir())
	project := filepath.Join(t.TempDir(), "p")
	for _, e := range []Entry{
		{Name: "build-notes", Description: "How to build", Content: "Run go build."},
		{Name: "reply-style", Description: "How the person likes answers", Content: "Be brief."},
	} {
		if _, err := s.Write(Project, project, e); err != nil {
			t.Fatal(err)
		}
	}
	if got := s.InjectedNamesFor(project, "how do I build?"); len(got) != 1 || got[0] != "build-notes" {
		t.Errorf("InjectedNamesFor(build) = %v, want [build-notes]", got)
	}
	if got := s.InjectedNamesFor(project, "hello there"); len(got) != 0 {
		t.Errorf("InjectedNamesFor(hello) = %v, want none", got)
	}
	if got := s.InjectedNamesFor(project, ""); len(got) != 2 {
		t.Errorf("InjectedNamesFor(blank) = %v, want both notes", got)
	}
}

// TestGateTerms checks the query splitter: ASCII words minus stop words and
// Chinese bigrams.
func TestGateTerms(t *testing.T) {
	got := gateTerms("How do I build the 构建?")
	joined := strings.Join(got, ",")
	for _, want := range []string{"build", "构建"} {
		if !strings.Contains(joined, want) {
			t.Errorf("terms %q lack %q", joined, want)
		}
	}
	for _, bad := range []string{"how", "the"} {
		if strings.Contains(","+joined+",", ","+bad+",") {
			t.Errorf("terms %q kept the stop word %q", joined, bad)
		}
	}
	if gateTerms("   ") != nil {
		t.Error("a blank query returned terms, want nil")
	}
}
