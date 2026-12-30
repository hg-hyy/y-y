package app

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui/editor"
)

// TestDiffTextStatsMatchesViewer checks the Diff list's +N -M uses the same
// line comparison as the diff viewer (editor.DiffState) for typical edits,
// including files gaining or losing a final newline.
func TestDiffTextStatsMatchesViewer(t *testing.T) {
	cases := [][2]string{
		{"", "a\n"},
		{"a\n", ""},
		{"a\nb\nc\n", "a\nc\nb\n"},
		{"a\nb\nc\n", "a\nB\nc\n"},
		{"a\nb", "a\nb\n"},
		{"a\nb\n", "a\nb"},
		{"x\n", "y\n"},
		{"one\ntwo\nthree\n", "one\n2\nthree\nfour\n"},
		{strings.Repeat("same\n", 50), strings.Repeat("same\n", 40) + "new\n" + strings.Repeat("same\n", 10)},
	}
	for i, c := range cases {
		d := &editor.DiffState{Old: editor.NewBuffer(c[0]), New: editor.NewBuffer(c[1])}
		wantAdd, wantDel := d.Stats()
		gotAdd, gotDel := diffTextStats(c[0], c[1])
		if gotAdd != wantAdd || gotDel != wantDel {
			t.Errorf("case %d: diffTextStats = +%d -%d, viewer = +%d -%d", i, gotAdd, gotDel, wantAdd, wantDel)
		}
	}
}
