package memory

import (
	"fmt"
	"strings"
	"testing"
)

func seedNote(t *testing.T, s *Store, name, desc, content string) {
	t.Helper()
	_, err := s.Write(Global, "", Entry{
		Name: name, Type: "reference", Description: desc, Content: content, Source: "assistant",
	})
	if err != nil {
		t.Fatalf("seed note %s: %v", name, err)
	}
}

func TestSearchMultiWordOrderAndChineseRecall(t *testing.T) {
	s := New(t.TempDir())
	seedNote(t, s, "build-cache-setup", "Go build cache location", "The local GOCACHE directory sits on drive D for faster builds.")
	seedNote(t, s, "cache-cleanup", "Cleanup steps", "Clean temporary build files weekly.")
	seedNote(t, s, "cjk-lexical-weight", "中文记忆检索说明", "使用字对权重与逆文档频率改进中文检索召回。")

	// Reordered multi-word query still finds the note even without contiguous phrase.
	hits, err := s.Search(Global, "", "directory GOCACHE")
	if err != nil {
		t.Fatal(err)
	}
	if len(hits) == 0 || hits[0].Name != "build-cache-setup" {
		t.Fatalf("reordered query missed target note: %+v", hits)
	}
	// Chinese bigram query matches relevant Chinese note.
	zh, err := s.Search(Global, "", "中文检索")
	if err != nil {
		t.Fatal(err)
	}
	if len(zh) == 0 || zh[0].Name != "cjk-lexical-weight" {
		t.Fatalf("Chinese query missed relevant note: %+v", zh)
	}
	// Exact phrase still wins and unrelated query still returns nothing.
	if hits, _ := s.Search(Global, "", "GOCACHE directory sits"); len(hits) == 0 || hits[0].Name != "build-cache-setup" {
		t.Fatalf("exact phrase lost priority: %+v", hits)
	}
	if none, _ := s.Search(Global, "", "zzqq-unrelated-9000"); len(none) != 0 {
		t.Fatalf("unrelated query returned hits: %+v", none)
	}
}

func TestIndexForSortsByScoreBeforeBudget(t *testing.T) {
	s := New(t.TempDir())
	// Weak matches (score 2 via description) sort before the strong match by name.
	for i := 0; i < 12; i++ {
		seedNote(t, s, fmt.Sprintf("aaa-weak-%02d", i), "keyword note", "other content")
	}
	// Strong note matches both terms in its name (score 6).
	seedNote(t, s, "zz-keyword-ranking", "other desc", "other body")
	terms := []string{"keyword", "ranking"}
	full, err := s.indexFor(Global, "", MaxIndexBytes, terms)
	if err != nil || full.Shown != 13 {
		t.Fatalf("expected all 13 candidates to fit full budget: %+v err=%v", full, err)
	}
	// Budget fitting only one line (plus reserve): strongest must come first.
	firstStrongLine := ""
	for _, l := range full.Lines {
		if strings.Contains(l, "zz-keyword-ranking") {
			firstStrongLine = l
			break
		}
	}
	if firstStrongLine == "" {
		t.Fatalf("strongest note missing from full index: %+v", full.Lines)
	}
	// Budget reserve in indexFor is 120 bytes, so give room for 1 line plus reserve.
	limit := len(firstStrongLine) + 1 + 120 + 20
	small, err := s.indexFor(Global, "", limit, terms)
	if err != nil {
		t.Fatal(err)
	}
	if small.Shown == 0 || !strings.Contains(small.Lines[0], "zz-keyword-ranking") {
		t.Fatalf("budget cut off strongest note; lines=%v", small.Lines)
	}
}
