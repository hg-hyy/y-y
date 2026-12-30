package linediff

import "testing"

func TestStats(t *testing.T) {
	cases := []struct {
		a, b           string
		added, deleted int
	}{
		{"", "a\n", 1, 0},
		{"a\n", "", 0, 1},
		{"a\nb\n", "a\nb\n", 0, 0},
		{"a\nb\n", "a\nc\nb\n", 1, 0},
		{"a\nb\n", "a\n", 0, 1},
		{"a\nb\nc\n", "a\nx\ny\nc\n", 2, 1},
	}
	for _, c := range cases {
		add, del := Stats(diffLines(c.a), diffLines(c.b))
		if add != c.added || del != c.deleted {
			t.Errorf("Stats(%q, %q) = +%d -%d, want +%d -%d", c.a, c.b, add, del, c.added, c.deleted)
		}
	}
}

func diffLines(text string) []string {
	if text == "" {
		return nil
	}
	out := []string{}
	start := 0
	for i := 0; i < len(text); i++ {
		if text[i] == '\n' {
			out = append(out, text[start:i+1])
			start = i + 1
		}
	}
	if start < len(text) {
		out = append(out, text[start:])
	}
	return out
}
