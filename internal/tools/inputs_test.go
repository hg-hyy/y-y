package tools

import (
	"encoding/json"
	"strings"
	"testing"
)

// TestAskOptionJSON checks an ask_user option reads both a plain label and
// an object with its description, preview and recommended mark, and writes
// a plain label back as a string so calls and stored transcripts in the old
// shape keep working.
func TestAskOptionJSON(t *testing.T) {
	cases := []struct {
		in   string
		want AskOption
	}{
		{`"red"`, AskOption{Label: "red"}},
		{`{"label":"blue","description":"the sky","preview":"a long blue note","recommended":true}`,
			AskOption{Label: "blue", Description: "the sky", Preview: "a long blue note", Recommended: true}},
		{`{"label":"green"}`, AskOption{Label: "green"}},
		{`42`, AskOption{}},
		{`null`, AskOption{}},
	}
	for _, tc := range cases {
		var got AskOption
		if err := json.Unmarshal([]byte(tc.in), &got); err != nil {
			t.Errorf("Unmarshal(%s) failed: %v", tc.in, err)
			continue
		}
		if got != tc.want {
			t.Errorf("Unmarshal(%s) = %+v, want %+v", tc.in, got, tc.want)
		}
	}

	plain, err := json.Marshal(AskOption{Label: "red"})
	if err != nil || string(plain) != `"red"` {
		t.Errorf("plain option marshals to %s, %v; want %q", plain, err, `"red"`)
	}
	detailed, err := json.Marshal(AskOption{Label: "blue", Description: "the sky", Recommended: true})
	if err != nil {
		t.Fatal(err)
	}
	var back AskOption
	if err := json.Unmarshal(detailed, &back); err != nil {
		t.Fatal(err)
	}
	if back.Label != "blue" || back.Description != "the sky" || !back.Recommended {
		t.Errorf("detailed option round trip = %+v", back)
	}
}

// TestAskUserInputOldAndNewJSON checks an ask_user call in the old shape
// (options as plain strings) and in the new one (option objects and
// multi_select) both decode, and that a plain call writes back in the old
// shape.
func TestAskUserInputOldAndNewJSON(t *testing.T) {
	var old AskUserInput
	if err := json.Unmarshal([]byte(`{"question":"Which color?","options":["red","blue"]}`), &old); err != nil {
		t.Fatal(err)
	}
	if old.Question != "Which color?" || len(old.Options) != 2 || old.Options[0].Label != "red" || old.Options[1].Label != "blue" {
		t.Fatalf("old call decoded to %+v", old)
	}
	if old.MultiSelect {
		t.Fatal("an old call defaults to multi-select")
	}
	raw, err := json.Marshal(old)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), `"options":["red","blue"]`) {
		t.Errorf("plain options did not marshal back as strings: %s", raw)
	}

	var next AskUserInput
	if err := json.Unmarshal([]byte(`{"question":"Which color?","multi_select":true,"options":[{"label":"red","description":"warm","preview":"a long red note","recommended":true},"blue"]}`), &next); err != nil {
		t.Fatal(err)
	}
	if !next.MultiSelect || len(next.Options) != 2 {
		t.Fatalf("new call decoded to %+v", next)
	}
	if next.Options[0].Label != "red" || next.Options[0].Description != "warm" || next.Options[0].Preview != "a long red note" || !next.Options[0].Recommended {
		t.Errorf("detailed option decoded to %+v", next.Options[0])
	}
	if next.Options[1].Label != "blue" || next.Options[1].Description != "" {
		t.Errorf("plain option decoded to %+v", next.Options[1])
	}

	var steps AskUserInput
	if err := json.Unmarshal([]byte(`{"questions":[{"question":"First?","options":["a"],"multi_select":true},{"question":"Second?","options":[{"label":"b","recommended":true}]}]}`), &steps); err != nil {
		t.Fatal(err)
	}
	if len(steps.Questions) != 2 || !steps.Questions[0].MultiSelect || steps.Questions[0].Options[0].Label != "a" ||
		!steps.Questions[1].Options[0].Recommended {
		t.Fatalf("steps decoded to %+v", steps.Questions)
	}
}
