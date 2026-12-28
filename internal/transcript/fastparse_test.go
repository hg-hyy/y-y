package transcript

import (
	"bytes"
	"encoding/json"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/microsoft/agent-framework-go/message"
)

// sampleMessages builds messages of the shapes transcript.json is written
// with, including escapes, non-ASCII text and nested results.
func sampleMessages() []*message.Message {
	created := time.Date(2026, 12, 25, 21, 0, 12, 0, time.FixedZone("", 8*3600))
	user := message.NewText("<context>\nline & \"quoted\" \\ tab\t\u4e2d\u6587 \U0001F600\n</context>")
	user.ID = "u1"
	user.Role = message.RoleUser

	call := message.New(
		&message.FunctionCallContent{CallID: "c1", Name: "read_file", Arguments: `{"path":"C:\\Users\\a\\b.txt"}`},
		&message.FunctionCallContent{CallID: "c2", Name: "now", Arguments: "{}", InformationalOnly: true},
	)
	call.ID = "a1"
	call.Role = message.RoleAssistant
	call.AuthorName = "agent"
	call.Source = message.Source{ID: "mw", Type: "middleware"}
	call.CreatedAt = created

	objResult := message.New(&message.FunctionResultContent{
		CallID: "c1",
		Result: map[string]any{"ok": true, "n": float64(3), "items": []any{"a", float64(1)}},
	})
	objResult.Role = message.RoleTool
	plainResult := message.New(&message.FunctionResultContent{CallID: "c2", Result: "plain text\nwith \u003c escapes"})
	plainResult.Role = message.RoleTool
	emptyResult := message.New(&message.FunctionResultContent{CallID: "c3"})
	emptyResult.Role = message.RoleTool
	nilResult := message.New(&message.FunctionResultContent{CallID: "c4", Result: nil})
	nilResult.Role = message.RoleTool

	return []*message.Message{user, call, objResult, plainResult, emptyResult, nilResult}
}

// TestFastItemsMatchesJSON checks the fast decoder produces the same messages
// as encoding/json for the shapes the framework writes, and falls back
// cleanly for the shapes it does not handle.
func TestFastItemsMatchesJSON(t *testing.T) {
	samples := sampleMessages()
	raw, err := json.MarshalIndent(map[string]any{"items": samples}, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	got, err := parseItems(raw)
	if err != nil {
		t.Fatalf("parseItems: %v", err)
	}
	var want []*message.Message
	if err := json.Unmarshal(raw, &struct {
		Items *[]*message.Message `json:"items"`
	}{Items: &want}); err != nil {
		t.Fatal(err)
	}
	gotJSON, _ := json.Marshal(got)
	wantJSON, _ := json.Marshal(want)
	if !bytes.Equal(gotJSON, wantJSON) {
		t.Fatalf("fast decode differs:\n got %s\nwant %s", gotJSON, wantJSON)
	}
	if !reflect.DeepEqual(texts(got), texts(want)) {
		t.Fatalf("texts = %v, want %v", texts(got), texts(want))
	}

	// The common messages take the fast path; the others fall back per message.
	for _, m := range samples[:2] {
		span, err := json.Marshal(m)
		if err != nil {
			t.Fatal(err)
		}
		if _, ok := fastMessage(span); !ok {
			t.Errorf("fastMessage declined %s", span)
		}
	}

	// A message with content kinds fastContent does not decode, an extra
	// message field, annotations and a reasoning content still decode the
	// same as encoding/json.
	usage := message.NewText("with usage")
	usage.Role = message.RoleAssistant
	usage.Contents = append(usage.Contents, &message.UsageContent{Details: message.UsageDetails{
		InputTokenCount: 10, OutputTokenCount: 2, TotalTokenCount: 12,
	}})
	reasoning := message.New(&message.TextReasoningContent{Text: "thinking..."})
	reasoning.Role = message.RoleAssistant
	extra := message.NewText("extra")
	extra.Role = message.RoleUser
	extra.AdditionalProperties = map[string]any{"custom": "x"}
	annotated := message.New(&message.TextContent{Text: "annotated"})
	annotated.Role = message.RoleAssistant
	annotated.Contents[0].Header().Annotations = message.Annotations{&message.RawAnnotation{RawRepresentation: json.RawMessage(`{"kind":"x"}`)}}

	for i, m := range []*message.Message{usage, reasoning, extra, annotated} {
		span, err := json.Marshal(m)
		if err != nil {
			t.Fatalf("case %d: %v", i, err)
		}
		if i != 2 {
			// The message itself is covered, its unusual content falls back
			// to the framework's content decoder one item at a time.
			cs, err := json.Marshal(m.Contents[len(m.Contents)-1])
			if err != nil {
				t.Fatal(err)
			}
			if _, ok := fastContent(cs); ok {
				t.Errorf("case %d: fastContent accepted %s, want fallback", i, cs)
			}
		} else if _, ok := fastMessage(span); ok {
			t.Errorf("case %d: fastMessage accepted %s, want fallback", i, span)
		}
		list, err := json.Marshal([]*message.Message{m})
		if err != nil {
			t.Fatal(err)
		}
		got, err := parseItems(list)
		if err != nil {
			t.Fatalf("case %d: parseItems: %v", i, err)
		}
		var want []*message.Message
		if err := json.Unmarshal(list, &want); err != nil {
			t.Fatal(err)
		}
		gotJSON, _ := json.Marshal(got)
		wantJSON, _ := json.Marshal(want)
		if !bytes.Equal(gotJSON, wantJSON) {
			t.Errorf("case %d: got %s, want %s", i, gotJSON, wantJSON)
		}
	}
}

// TestFastItemsLowercaseAndEdgeShapes checks lowercase keys (hand-written
// transcripts), surrogate pairs and invalid escapes.
func TestFastItemsLowercaseAndEdgeShapes(t *testing.T) {
	lower := `[{"role":"user","contents":[{"type":"text","text":"hi"}]},{"role":"assistant","contents":[{"type":"functionCall","arguments":"{}","callID":"x","name":"now","informationalOnly":false}]}]`
	items, err := parseItems([]byte(lower))
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 2 || items[0].String() != "hi" {
		t.Fatalf("items = %v", texts(items))
	}
	fc, ok := items[1].Contents[0].(*message.FunctionCallContent)
	if !ok || fc.Name != "now" || fc.CallID != "x" {
		t.Fatalf("function call = %#v", items[1].Contents[0])
	}

	// Surrogate pairs decode to one rune, lone surrogates to U+FFFD, both as
	// encoding/json does.
	for _, esc := range []string{`"\ud83d\ude00"`, `"\ud83d"`, `"\ude00x"`, `"\ud83d\u0041"`, `"a\u0000b"`} {
		raw := `{"Contents":[{"Type":"text","Text":` + esc + `}],"Role":"assistant","ID":""}`
		var m message.Message
		if err := json.Unmarshal([]byte(raw), &m); err != nil {
			t.Fatal(err)
		}
		span, _ := json.Marshal(&m)
		fast, ok := fastMessage(span)
		if !ok {
			t.Fatalf("fastMessage declined %s", span)
		}
		var want message.Message
		if err := json.Unmarshal(span, &want); err != nil {
			t.Fatal(err)
		}
		if fast.String() != want.String() {
			t.Errorf("escape %s: fast %q, want %q", esc, fast.String(), want.String())
		}
	}

	// An invalid escape or malformed object falls back and still errors.
	for _, bad := range []string{
		`[{"Contents":[{"Type":"text","Text":"\q"}],"Role":"user"}]`,
		`[{"Contents":[{"Type":"text","Text":"unterminated}],"Role":"user"}]`,
		`[{"Contents":[{"Type":"text","Text":"a"}],"Role":}]`,
		`[{"Contents":[],"Role":"user"},]`,
	} {
		if _, err := parseItems([]byte(bad)); err == nil {
			t.Errorf("parseItems(%s) succeeded, want error", bad)
		}
	}
}

// TestFastItemsDuplicatesMatchJSON checks a duplicate field falls back to
// encoding/json instead of silently keeping one value.
func TestFastItemsDuplicatesMatchJSON(t *testing.T) {
	for _, raw := range []string{
		`[{"Contents":[{"Type":"text","Text":"a","Text":"b"}],"Role":"user"}]`,
		`[{"Role":"user","Role":"assistant","Contents":[]}]`,
	} {
		got, err := parseItems([]byte(raw))
		if err != nil {
			t.Fatalf("parseItems(%s): %v", raw, err)
		}
		var want []*message.Message
		if err := json.Unmarshal([]byte(raw), &want); err != nil {
			t.Fatalf("reference(%s): %v", raw, err)
		}
		gotJSON, _ := json.Marshal(got)
		wantJSON, _ := json.Marshal(want)
		if !bytes.Equal(gotJSON, wantJSON) {
			t.Errorf("%s: got %s, want %s", raw, gotJSON, wantJSON)
		}
	}
}

func BenchmarkParseItems(b *testing.B) {
	var sb strings.Builder
	sb.WriteString(`{"items":[`)
	for i := 0; i < 150; i++ {
		if i > 0 {
			sb.WriteString(",")
		}
		sb.WriteString(`{"Contents":[{"Arguments":"{\"path\":\"C:\\\\a\\\\b.go\"}","CallID":"c","Name":"read_file","InformationalOnly":false,"Type":"functionCall"}],"Role":"assistant","ID":"a","CreatedAt":"2026-12-25T21:00:12+08:00"},`)
		sb.WriteString(`{"Contents":[{"CallID":"c","Result":"\u003cdiv\u003e line\nline\nline\u003c/div\u003e","Type":"functionResult"}],"Role":"tool","ID":""}`)
	}
	sb.WriteString(`]}`)
	raw := []byte(sb.String())
	b.SetBytes(int64(len(raw)))
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		items, err := parseItems(raw)
		if err != nil {
			b.Fatal(err)
		}
		if len(items) != 300 {
			b.Fatal(len(items))
		}
	}
}
