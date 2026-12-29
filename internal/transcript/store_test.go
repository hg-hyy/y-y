package transcript

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/microsoft/agent-framework-go/agent"
	"github.com/microsoft/agent-framework-go/message"
)

func textMsg(role message.Role, text string) *message.Message {
	m := message.NewText(text)
	m.Role = role
	return m
}

func callMsg(id, name, args string) *message.Message {
	m := message.New(&message.FunctionCallContent{CallID: id, Name: name, Arguments: args})
	m.Role = message.RoleAssistant
	return m
}

func resultMsg(id, result string) *message.Message {
	m := message.New(&message.FunctionResultContent{CallID: id, Result: result})
	m.Role = message.RoleTool
	return m
}

func invoking(items ...*message.Message) agent.InvokingContext {
	return agent.InvokingContext{Messages: items}
}

func invoked(req, resp []*message.Message) agent.InvokedContext {
	return agent.InvokedContext{RequestMessages: req, ResponseMessages: resp}
}

func readItems(t *testing.T, dir string) []*message.Message {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(dir, transcriptFile))
	if err != nil {
		t.Fatal(err)
	}
	items, err := parseItems(raw)
	if err != nil {
		t.Fatalf("transcript.json does not parse: %v\n%s", err, raw)
	}
	return items
}

func texts(items []*message.Message) []string {
	out := make([]string, 0, len(items))
	for _, m := range items {
		out = append(out, string(m.Role)+":"+m.String())
	}
	return out
}

var meterRE = regexp.MustCompile(`^\[harness\] turn \d+ \| context [\d,]+ tokens \| total in [\d,]+ \(cached [\d,]+\) out [\d,]+( \| \$[0-9.]+)? \| [0-9.]+ min elapsed$`)

// TestRoundTrip saves a turn, reads the files back and checks the meter line.
func TestRoundTrip(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	user := textMsg(message.RoleUser, "hi")
	answer := textMsg(message.RoleAssistant, "hello")
	answer.Contents = append(answer.Contents, &message.UsageContent{Details: message.UsageDetails{
		InputTokenCount: 120, OutputTokenCount: 30, TotalTokenCount: 150, CachedInputTokenCount: 40,
	}})

	got, err := s.Invoking(context.Background(), invoking(user))
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].String() != "hi" {
		t.Fatalf("first request = %v, want [hi]", texts(got))
	}
	if err := s.Invoked(context.Background(), invoked([]*message.Message{user}, []*message.Message{answer})); err != nil {
		t.Fatal(err)
	}
	line := s.EndTurn(90 * time.Second)
	if !meterRE.MatchString(line) {
		t.Fatalf("meter line %q does not match the fixed format", line)
	}
	if line != "[harness] turn 1 | context 120 tokens | total in 120 (cached 40) out 30 | 1.5 min elapsed" {
		t.Fatalf("meter line = %q", line)
	}

	items := readItems(t, dir)
	if len(items) != 3 {
		t.Fatalf("saved %d items, want user, assistant and meter: %v", len(items), texts(items))
	}
	if items[0].String() != "hi" || items[1].String() != "hello" || items[2].String() != line {
		t.Fatalf("saved items = %v", texts(items))
	}
	for _, c := range items[1].Contents {
		if _, ok := c.(*message.UsageContent); ok {
			t.Fatal("usage was kept in the transcript")
		}
	}

	metaRaw, err := os.ReadFile(filepath.Join(dir, metaFile))
	if err != nil {
		t.Fatal(err)
	}
	var meta Meta
	if err := json.Unmarshal(metaRaw, &meta); err != nil {
		t.Fatal(err)
	}
	if meta.Turn != 1 || meta.ModelCalls != 1 || meta.InputTokens != 120 || meta.OutputTokens != 30 ||
		meta.CachedTokens != 40 || meta.LastContextTokens != 120 || meta.TranscriptEdits != 0 {
		t.Fatalf("meta = %+v", meta)
	}

	// Reopening reads the same transcript and does not adopt it as an edit.
	reopened, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(reopened.Items) != 3 || reopened.SHA != s.SHA {
		t.Fatalf("reopened items=%d sha=%q, want 3 and %q", len(reopened.Items), reopened.SHA, s.SHA)
	}
	next := textMsg(message.RoleUser, "again")
	got, err = reopened.Invoking(context.Background(), invoking(next))
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 4 || got[0].String() != "hi" || got[3].String() != "again" {
		t.Fatalf("reopened request = %v", texts(got))
	}
	for _, m := range got {
		if strings.Contains(m.String(), "loaded your edited transcript") {
			t.Fatalf("unchanged file was adopted as an edit: %v", texts(got))
		}
	}
}

// TestEditAdoptedBetweenTurns replaces transcript.json between turns: the
// next request uses the edited items and the new message is not lost.
func TestEditAdoptedBetweenTurns(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	turn := func(user, answer string) {
		u := textMsg(message.RoleUser, user)
		a := textMsg(message.RoleAssistant, answer)
		if _, err := s.Invoking(context.Background(), invoking(u)); err != nil {
			t.Fatal(err)
		}
		if err := s.Invoked(context.Background(), invoked([]*message.Message{u}, []*message.Message{a})); err != nil {
			t.Fatal(err)
		}
		s.EndTurn(time.Second)
	}
	turn("first question", "first answer")

	// The model rewrites its context down to one short item.
	edited := []*message.Message{textMsg(message.RoleUser, "short context")}
	raw, _ := json.Marshal(struct {
		Items []*message.Message `json:"items"`
	}{Items: edited})
	if err := os.WriteFile(filepath.Join(dir, transcriptFile), raw, 0o600); err != nil {
		t.Fatal(err)
	}

	next := textMsg(message.RoleUser, "next question")
	got, err := s.Invoking(context.Background(), invoking(next))
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 3 {
		t.Fatalf("request = %v, want edited item, next question and the note", texts(got))
	}
	if got[0].String() != "short context" {
		t.Fatalf("request did not use the edited transcript: %v", texts(got))
	}
	if got[1].String() != "next question" {
		t.Fatalf("the new message was lost: %v", texts(got))
	}
	if !strings.Contains(got[2].String(), "loaded your edited transcript.json (3 -> 1 items)") {
		t.Fatalf("no adoption note in %v", texts(got))
	}
	if !s.EditedPending {
		t.Fatal("EditedPending is false after adopting an edit")
	}

	answer := textMsg(message.RoleAssistant, "second answer")
	if err := s.Invoked(context.Background(), invoked([]*message.Message{next}, []*message.Message{answer})); err != nil {
		t.Fatal(err)
	}
	if s.EditedPending {
		t.Fatal("EditedPending is still true after the call was accepted")
	}
	line := s.EndTurn(time.Second)
	items := readItems(t, dir)
	want := []string{"user:short context", "user:next question",
		`user:[harness] loaded your edited transcript.json (3 -> 1 items).`,
		"assistant:second answer", "user:" + line}
	if strings.Join(texts(items), "|") != strings.Join(want, "|") {
		t.Fatalf("saved = %v, want %v", texts(items), want)
	}
	if s.Meta.TranscriptEdits != 1 {
		t.Fatalf("TranscriptEdits = %d, want 1", s.Meta.TranscriptEdits)
	}
}

// TestEditMidTurnKeepsTail edits transcript.json during a turn, after the
// model called a tool: the turn's messages so far stay after the edited items.
func TestEditMidTurnKeepsTail(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	// Turn 1 is saved: [user1, assistant1, meter].
	u1 := textMsg(message.RoleUser, "turn one")
	a1 := textMsg(message.RoleAssistant, "answer one")
	if _, err := s.Invoking(context.Background(), invoking(u1)); err != nil {
		t.Fatal(err)
	}
	if err := s.Invoked(context.Background(), invoked([]*message.Message{u1}, []*message.Message{a1})); err != nil {
		t.Fatal(err)
	}
	s.EndTurn(time.Second)

	// Turn 2: the model is asked, calls a tool, and the tool edits the file.
	u2 := textMsg(message.RoleUser, "turn two")
	call := callMsg("call-1", "edit_file", `{"path":"transcript.json"}`)
	if _, err := s.Invoking(context.Background(), invoking(u2)); err != nil {
		t.Fatal(err)
	}
	if err := s.Invoked(context.Background(), invoked([]*message.Message{u2}, []*message.Message{call})); err != nil {
		t.Fatal(err)
	}
	edited := []*message.Message{textMsg(message.RoleUser, "trimmed history")}
	raw, _ := json.Marshal(struct {
		Items []*message.Message `json:"items"`
	}{Items: edited})
	if err := os.WriteFile(filepath.Join(dir, transcriptFile), raw, 0o600); err != nil {
		t.Fatal(err)
	}

	result := resultMsg("call-1", "Edited transcript.json")
	got, err := s.Invoking(context.Background(), invoking(result))
	if err != nil {
		t.Fatal(err)
	}
	// edited + tail(user2, call) + tool result + note.
	if len(got) != 5 {
		t.Fatalf("request = %v, want edited, tail, tool result and note", texts(got))
	}
	if got[0].String() != "trimmed history" {
		t.Fatalf("first item = %q, want the edited one", got[0].String())
	}
	if got[1].String() != "turn two" || got[2].String() != "" {
		t.Fatalf("tail = %v, want turn two and the tool call", texts(got[1:3]))
	}
	if fc, ok := got[2].Contents[0].(*message.FunctionCallContent); !ok || fc.CallID != "call-1" {
		t.Fatalf("the assistant tool call was lost: %v", texts(got))
	}
	if fr, ok := got[3].Contents[0].(*message.FunctionResultContent); !ok || fr.CallID != "call-1" {
		t.Fatalf("the tool result is not at the end: %v", texts(got))
	}
	if !strings.Contains(got[4].String(), "the 2 items of the current turn were appended after them") {
		t.Fatalf("note = %q", got[4].String())
	}

	final := textMsg(message.RoleAssistant, "done")
	if err := s.Invoked(context.Background(), invoked([]*message.Message{result}, []*message.Message{final})); err != nil {
		t.Fatal(err)
	}
	line := s.EndTurn(time.Second)
	items := readItems(t, dir)
	if len(items) != 7 {
		t.Fatalf("saved %d items: %v", len(items), texts(items))
	}
	fr, ok := items[3].Contents[0].(*message.FunctionResultContent)
	if items[0].String() != "trimmed history" || items[1].String() != "turn two" ||
		!ok || fr.Result != "Edited transcript.json" || items[5].String() != "done" || items[6].String() != line {
		t.Fatalf("saved = %v", texts(items))
	}
}

// TestBadEditFallsBackWithNote breaks transcript.json: the previous
// transcript stays in use and a note says so once.
func TestBadEditFallsBackWithNote(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	u1 := textMsg(message.RoleUser, "keep me")
	a1 := textMsg(message.RoleAssistant, "kept")
	if _, err := s.Invoking(context.Background(), invoking(u1)); err != nil {
		t.Fatal(err)
	}
	if err := s.Invoked(context.Background(), invoked([]*message.Message{u1}, []*message.Message{a1})); err != nil {
		t.Fatal(err)
	}
	s.EndTurn(time.Second)

	if err := os.WriteFile(filepath.Join(dir, transcriptFile), []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	u2 := textMsg(message.RoleUser, "next")
	got, err := s.Invoking(context.Background(), invoking(u2))
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 5 {
		t.Fatalf("request = %v, want previous 3 items, next and the note", texts(got))
	}
	if got[0].String() != "keep me" || got[1].String() != "kept" || got[3].String() != "next" {
		t.Fatalf("previous transcript was not kept: %v", texts(got))
	}
	if !strings.Contains(got[4].String(), "transcript.json was edited but could not be loaded") ||
		!strings.Contains(got[4].String(), "the previous transcript is used") {
		t.Fatalf("note = %q", got[4].String())
	}
	if s.EditedPending {
		t.Fatal("a bad edit should not set EditedPending")
	}

	// A second call without another edit does not repeat the note.
	got2, err := s.Invoking(context.Background(), invoking(u2))
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range got2 {
		if strings.Contains(m.String(), "could not be loaded") {
			t.Fatalf("the bad-edit note repeated: %v", texts(got2))
		}
	}

	// The turn still saves over the broken file.
	answer := textMsg(message.RoleAssistant, "fine")
	if err := s.Invoked(context.Background(), invoked([]*message.Message{u2}, []*message.Message{answer})); err != nil {
		t.Fatal(err)
	}
	s.EndTurn(time.Second)
	items := readItems(t, dir)
	if items[0].String() != "keep me" || items[len(items)-2].String() != "fine" {
		t.Fatalf("saved = %v", texts(items))
	}
}

// TestRevertRestoresLastGood checks that an edit the API rejects is rolled
// back to the last accepted transcript, with a note and a restored file.
func TestRevertRestoresLastGood(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	u1 := textMsg(message.RoleUser, "good question")
	a1 := textMsg(message.RoleAssistant, "good answer")
	if _, err := s.Invoking(context.Background(), invoking(u1)); err != nil {
		t.Fatal(err)
	}
	if err := s.Invoked(context.Background(), invoked([]*message.Message{u1}, []*message.Message{a1})); err != nil {
		t.Fatal(err)
	}
	s.EndTurn(time.Second)

	// A syntactically valid edit the API will reject.
	edited := []*message.Message{textMsg(message.RoleUser, "broken context")}
	raw, _ := json.Marshal(struct {
		Items []*message.Message `json:"items"`
	}{Items: edited})
	if err := os.WriteFile(filepath.Join(dir, transcriptFile), raw, 0o600); err != nil {
		t.Fatal(err)
	}
	u2 := textMsg(message.RoleUser, "second question")
	if _, err := s.Invoking(context.Background(), invoking(u2)); err != nil {
		t.Fatal(err)
	}
	if !s.EditedPending {
		t.Fatal("edit was not adopted")
	}
	retry := s.RetryMessages()
	if len(retry) != 1 || retry[0].String() != "second question" {
		t.Fatalf("retry messages = %v", texts(retry))
	}

	if !s.Revert("HTTP 400", `{"error":{"message":"bad messages"}}`) {
		t.Fatal("Revert returned false")
	}
	if s.EditedPending {
		t.Fatal("EditedPending is still true after Revert")
	}
	// The file is the restored transcript again, not the rejected edit.
	items := readItems(t, dir)
	if len(items) != 3 || items[0].String() != "good question" || items[1].String() != "good answer" {
		t.Fatalf("file after revert = %v", texts(items))
	}

	got, err := s.Invoking(context.Background(), invoking(retry...))
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 5 {
		t.Fatalf("retry request = %v", texts(got))
	}
	if got[0].String() != "good question" || got[3].String() != "second question" {
		t.Fatalf("retry request = %v", texts(got))
	}
	note := got[4].String()
	if !strings.Contains(note, "the API rejected your edited transcript (HTTP 400)") ||
		!strings.Contains(note, "bad messages") {
		t.Fatalf("revert note = %q", note)
	}

	// No last good file: Revert reports false.
	empty, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if empty.Revert("HTTP 400", "") {
		t.Fatal("Revert without a last good transcript should return false")
	}
}

// TestOpenRepairsCorruptTranscriptFromLastGood breaks transcript.json before
// opening the chat: the last good copy is put back, the store says so once
// and the next model call receives the note.
func TestOpenRepairsCorruptTranscriptFromLastGood(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	u1 := textMsg(message.RoleUser, "good question")
	a1 := textMsg(message.RoleAssistant, "good answer")
	if _, err := s.Invoking(context.Background(), invoking(u1)); err != nil {
		t.Fatal(err)
	}
	if err := s.Invoked(context.Background(), invoked([]*message.Message{u1}, []*message.Message{a1})); err != nil {
		t.Fatal(err)
	}
	s.EndTurn(time.Second)
	if s.Recovered() != "" {
		t.Fatalf("a healthy transcript reported %q", s.Recovered())
	}
	if err := os.WriteFile(filepath.Join(dir, transcriptFile), []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}

	reopened, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	note := reopened.Recovered()
	if !strings.Contains(note, "restored from the last good copy") || !strings.Contains(note, "(3 items)") {
		t.Fatalf("recovery note = %q", note)
	}
	if reopened.EditedPending || reopened.Meta.TranscriptEditPending {
		t.Fatal("a repaired transcript must not look like a pending external edit")
	}
	items := reopened.ItemsCopy()
	if len(items) != 3 || items[0].String() != "good question" || items[1].String() != "good answer" {
		t.Fatalf("repaired items = %v", texts(items))
	}
	// The repaired transcript is written back, so a second open is healthy.
	if onDisk := readItems(t, dir); len(onDisk) != 3 {
		t.Fatalf("transcript.json after repair = %v", texts(onDisk))
	}
	if again, err := Open(dir); err != nil || again.Recovered() != "" {
		t.Fatalf("second open recovered = %q, err = %v", again.Recovered(), err)
	}
	// The model is told once that the history came back from the last copy.
	got, err := reopened.Invoking(context.Background(), invoking(textMsg(message.RoleUser, "next")))
	if err != nil {
		t.Fatal(err)
	}
	last := got[len(got)-1].String()
	if !strings.Contains(last, "transcript.json could not be read") || !strings.Contains(last, "restored from the last good copy") {
		t.Fatalf("note to the model = %q", last)
	}
}

// TestOpenKeepsCorruptTranscriptWithoutLastGood breaks transcript.json with no
// last good copy: the unreadable file is kept as transcript.corrupt.json, the
// chat opens empty and the store says so.
func TestOpenKeepsCorruptTranscriptWithoutLastGood(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, transcriptFile), []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	note := s.Recovered()
	if !strings.Contains(note, "no last good copy") || !strings.Contains(note, "transcript.corrupt.json") {
		t.Fatalf("recovery note = %q", note)
	}
	if len(s.ItemsCopy()) != 0 {
		t.Fatalf("items = %v, want empty", texts(s.ItemsCopy()))
	}
	if _, err := os.Stat(filepath.Join(dir, transcriptFile)); !os.IsNotExist(err) {
		t.Fatalf("transcript.json should have been moved aside, stat err = %v", err)
	}
	kept, err := os.ReadFile(filepath.Join(dir, "transcript.corrupt.json"))
	if err != nil || string(kept) != "{not json" {
		t.Fatalf("transcript.corrupt.json = %q, err = %v", kept, err)
	}
	got, err := s.Invoking(context.Background(), invoking(textMsg(message.RoleUser, "hello")))
	if err != nil {
		t.Fatal(err)
	}
	last := got[len(got)-1].String()
	if !strings.Contains(last, "transcript.json could not be read") || !strings.Contains(last, "transcript.corrupt.json") {
		t.Fatalf("note to the model = %q", last)
	}
}

// TestOpenFreshChatHasNoRecoveryNote checks a new or missing transcript is
// not reported as recovered.
func TestOpenFreshChatHasNoRecoveryNote(t *testing.T) {
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if s.Recovered() != "" {
		t.Fatalf("fresh chat reported %q", s.Recovered())
	}
}

// TestEstimateWithoutUsage fills the context estimate when the service sends
// no usage.
func TestEstimateWithoutUsage(t *testing.T) {
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	u := textMsg(message.RoleUser, strings.Repeat("word ", 200))
	a := textMsg(message.RoleAssistant, "ok")
	if _, err := s.Invoking(context.Background(), invoking(u)); err != nil {
		t.Fatal(err)
	}
	if err := s.Invoked(context.Background(), invoked([]*message.Message{u}, []*message.Message{a})); err != nil {
		t.Fatal(err)
	}
	if s.Meta.LastContextTokens <= 0 {
		t.Fatalf("LastContextTokens = %d, want an estimate", s.Meta.LastContextTokens)
	}
	line := s.EndTurn(time.Second)
	if !meterRE.MatchString(line) || !strings.Contains(line, "context 259 tokens") {
		t.Fatalf("meter line = %q", line)
	}
}

// TestEstimateCJKTokens checks CJK text is not undercounted as a quarter
// token per character: a Chinese message of 100 characters costs about 100
// tokens, while 100 ASCII characters cost about 25.
func TestEstimateCJKTokens(t *testing.T) {
	zh := strings.Repeat("你好世界", 25) // 100 CJK runes
	en := strings.Repeat("abcd", 25) // 100 ASCII runes
	zhTokens := EstimateTokens([]*message.Message{textMsg(message.RoleUser, zh)})
	enTokens := EstimateTokens([]*message.Message{textMsg(message.RoleUser, en)})
	if zhTokens < 96 || zhTokens > 104 {
		t.Errorf("100 CJK characters estimate %d tokens, want about 100", zhTokens)
	}
	if enTokens < 20 || enTokens > 30 {
		t.Errorf("100 ASCII characters estimate %d tokens, want about 25", enTokens)
	}
	if zhTokens < enTokens*3 {
		t.Errorf("CJK estimate %d is not clearly higher than ASCII %d", zhTokens, enTokens)
	}
	// Mixed text adds both parts.
	mixed := EstimateTextTokens("abc你好")
	if mixed != 3 {
		t.Errorf("EstimateTextTokens(abc你好) = %d, want 3 (3/4 + 2 rounded up)", mixed)
	}
	if EstimateTextTokens("") != 0 {
		t.Errorf("empty text estimate = %d, want 0", EstimateTextTokens(""))
	}
}

// TestDiscardTurn drops a failed turn's unsaved messages.
func TestDiscardTurn(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	u1 := textMsg(message.RoleUser, "saved")
	a1 := textMsg(message.RoleAssistant, "answer")
	if _, err := s.Invoking(context.Background(), invoking(u1)); err != nil {
		t.Fatal(err)
	}
	if err := s.Invoked(context.Background(), invoked([]*message.Message{u1}, []*message.Message{a1})); err != nil {
		t.Fatal(err)
	}
	s.EndTurn(time.Second)

	u2 := textMsg(message.RoleUser, "stopped turn")
	call := callMsg("call-1", "bash", `{"command":"sleep 10"}`)
	if _, err := s.Invoking(context.Background(), invoking(u2)); err != nil {
		t.Fatal(err)
	}
	if err := s.Invoked(context.Background(), invoked([]*message.Message{u2}, []*message.Message{call})); err != nil {
		t.Fatal(err)
	}
	s.DiscardTurn()
	if len(s.Items) != 3 {
		t.Fatalf("items after discard = %v", texts(s.Items))
	}
	got, err := s.Invoking(context.Background(), invoking(textMsg(message.RoleUser, "fresh")))
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 4 || got[len(got)-1].String() != "fresh" {
		t.Fatalf("request after discard = %v", texts(got))
	}
	for _, m := range got {
		if m.String() == "stopped turn" || m.String() == "" && len(m.Contents) > 0 {
			t.Fatalf("the stopped turn leaked into the next request: %v", texts(got))
		}
	}
}

// TestStopTurn keeps a stopped turn's progress, adds the prompt when no
// model call recorded it, and notes the stop for the next request.
func TestStopTurn(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	u1 := textMsg(message.RoleUser, "saved")
	a1 := textMsg(message.RoleAssistant, "answer")
	if _, err := s.Invoking(context.Background(), invoking(u1)); err != nil {
		t.Fatal(err)
	}
	if err := s.Invoked(context.Background(), invoked([]*message.Message{u1}, []*message.Message{a1})); err != nil {
		t.Fatal(err)
	}
	s.EndTurn(time.Second)

	// Stopped before the first model call recorded the prompt: it is added
	// back, followed by the note.
	s.StopTurn("stopped before answer", "note one", nil)
	if len(s.Items) != 5 {
		t.Fatalf("items after a stop before answer = %v", texts(s.Items))
	}
	if got := s.Items[3].String(); got != "stopped before answer" {
		t.Fatalf("the prompt was not kept: %v", texts(s.Items))
	}
	if got := s.Items[4].String(); got != "note one" {
		t.Fatalf("the note was not appended: %v", texts(s.Items))
	}

	// Stopped after a call was recorded: repair pairs it and the prompt is
	// not added twice.
	u2 := textMsg(message.RoleUser, "run something")
	call := callMsg("call-1", "bash", `{"command":"sleep 10"}`)
	if _, err := s.Invoking(context.Background(), invoking(u2)); err != nil {
		t.Fatal(err)
	}
	if err := s.Invoked(context.Background(), invoked([]*message.Message{u2}, []*message.Message{call})); err != nil {
		t.Fatal(err)
	}
	repaired := false
	s.StopTurn("run something", "note two", func(items []*message.Message) []*message.Message {
		repaired = true
		out := append([]*message.Message(nil), items...)
		return append(out, &message.Message{
			Role:     message.RoleTool,
			Contents: message.Contents{&message.FunctionResultContent{CallID: "call-1", Result: "no result"}},
		})
	})
	if !repaired {
		t.Fatal("repair was not called")
	}
	prompts := 0
	for _, m := range s.Items {
		if m.Role == message.RoleUser && m.String() == "run something" {
			prompts++
		}
	}
	if prompts != 1 {
		t.Fatalf("the prompt appears %d times: %v", prompts, texts(s.Items))
	}
	if n := len(s.Items); n < 2 || s.Items[n-2].Role != message.RoleTool || s.Items[n-1].String() != "note two" {
		t.Fatalf("the kept turn ends with %v", texts(s.Items))
	}
	// The kept turn is saved: a reopened store and the next request see it.
	re, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(re.Items) != len(s.Items) || re.Items[len(re.Items)-1].String() != "note two" {
		t.Fatalf("reopened items = %v, want %v", texts(re.Items), texts(s.Items))
	}
	got, err := s.Invoking(context.Background(), invoking(textMsg(message.RoleUser, "next")))
	if err != nil {
		t.Fatal(err)
	}
	if got[len(got)-2].String() != "note two" || got[len(got)-1].String() != "next" {
		t.Fatalf("the next request after a stop = %v", texts(got))
	}
}

// TestProviderBindsPerSession checks that each agent session reads and writes
// its own store, and that an unbound session passes messages through.
func TestProviderBindsPerSession(t *testing.T) {
	p := NewProvider()
	sessA := &agent.Session{}
	sessB := &agent.Session{}
	storeA, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	p.Bind(sessA, storeA)

	u := textMsg(message.RoleUser, "hello")
	opts := []agent.Option{agent.WithSession(sessA)}
	got, err := p.Invoking(context.Background(), agent.InvokingContext{Messages: []*message.Message{u}, Options: opts})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 {
		t.Fatalf("bound session request = %v", texts(got))
	}
	if err := p.Invoked(context.Background(), agent.InvokedContext{
		RequestMessages:  []*message.Message{u},
		ResponseMessages: []*message.Message{textMsg(message.RoleAssistant, "hi")},
		Options:          opts,
	}); err != nil {
		t.Fatal(err)
	}
	if len(storeA.Items) != 2 {
		t.Fatalf("store A items = %v", texts(storeA.Items))
	}

	// Session B has no store: its messages pass through untouched.
	u2 := textMsg(message.RoleUser, "other")
	got, err = p.Invoking(context.Background(), agent.InvokingContext{
		Messages: []*message.Message{u2}, Options: []agent.Option{agent.WithSession(sessB)},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].String() != "other" {
		t.Fatalf("unbound session request = %v", texts(got))
	}
	// No session option at all also passes through.
	got, err = p.Invoking(context.Background(), invoking(u2))
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].String() != "other" {
		t.Fatalf("option-less request = %v", texts(got))
	}
}

// TestParseItems checks the shapes transcript.json may take.
func TestParseItems(t *testing.T) {
	good := []string{
		`{"items": []}`,
		`[]`,
		`{"items": [{"role":"user","contents":[{"type":"text","text":"hi"}]}]}`,
		`[{"role":"assistant","contents":[{"type":"text","text":"yo"}]}]`,
	}
	for _, raw := range good {
		if _, err := parseItems([]byte(raw)); err != nil {
			t.Errorf("parseItems(%s) failed: %v", raw, err)
		}
	}
	bad := []string{
		``,
		`{`,
		`{"items": 5}`,
		`{"items": [1]}`,
		`{"foo": 1}`,
		`null`,
		`"text"`,
		`{"items": [null]}`,
		`{"items": [{"role": 5}]}`,
	}
	for _, raw := range bad {
		if _, err := parseItems([]byte(raw)); err == nil {
			t.Errorf("parseItems(%s) succeeded, want an error", raw)
		}
	}
}

// TestReset clears a store's files and state.
func TestReset(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	u := textMsg(message.RoleUser, "hi")
	a := textMsg(message.RoleAssistant, "hello")
	if _, err := s.Invoking(context.Background(), invoking(u)); err != nil {
		t.Fatal(err)
	}
	if err := s.Invoked(context.Background(), invoked([]*message.Message{u}, []*message.Message{a})); err != nil {
		t.Fatal(err)
	}
	s.EndTurn(time.Second)
	s.Reset()
	if len(s.Items) != 0 || s.Meta.Turn != 0 || s.SHA != "" || s.EditedPending {
		t.Fatalf("store not empty after Reset: items=%d meta=%+v", len(s.Items), s.Meta)
	}
	for _, name := range []string{transcriptFile, lastGoodFile, metaFile} {
		if _, err := os.Stat(filepath.Join(dir, name)); !os.IsNotExist(err) {
			t.Errorf("%s still exists after Reset", name)
		}
	}
}

// TestSessionDirRejectsUnsafeID checks the storage entry point refuses an id
// that is not one safe path element, even though callers already validate it.
func TestSessionDirRejectsUnsafeID(t *testing.T) {
	for _, id := range []string{"", ".", "..", "../x", `a\b`, "a/b", "C:evil", "chat/../other"} {
		if _, err := SessionDir(id); err == nil {
			t.Errorf("SessionDir(%q) succeeded, want an error", id)
		}
		if ValidSessionID(id) {
			t.Errorf("ValidSessionID(%q) = true, want false", id)
		}
	}
	home := t.TempDir()
	for _, d := range []string{"AppData/Roaming", "AppData/Local", "Temp"} {
		if err := os.MkdirAll(filepath.Join(home, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("APPDATA", filepath.Join(home, "AppData", "Roaming"))
	t.Setenv("LOCALAPPDATA", filepath.Join(home, "AppData", "Local"))
	t.Setenv("TEMP", filepath.Join(home, "Temp"))
	t.Setenv("TMP", filepath.Join(home, "Temp"))
	dir, err := SessionDir("chat-1")
	if err != nil || filepath.Base(dir) != "chat-1" {
		t.Fatalf("SessionDir(chat-1) = %q, %v", dir, err)
	}
}

// TestStoreUnchangedFollowsTranscriptFile checks the disk fingerprint a
// reopened store is judged by: a freshly opened store is unchanged, its own
// writes keep it unchanged, and a transcript another process replaced makes
// it report changed.
func TestStoreUnchangedFollowsTranscriptFile(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if !s.Unchanged() {
		t.Fatal("a freshly opened store whose transcript does not exist yet should be unchanged")
	}
	if err := s.ReplaceItems([]*message.Message{textMsg(message.RoleUser, "hi")}); err != nil {
		t.Fatal(err)
	}
	if !s.Unchanged() {
		t.Fatal("a store that just wrote its transcript should be unchanged")
	}
	raw, err := os.ReadFile(s.Path())
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(s.Path(), append(raw, '\n'), 0o600); err != nil {
		t.Fatal(err)
	}
	if s.Unchanged() {
		t.Fatal("a transcript changed on disk should not read as unchanged")
	}
	again, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if !again.Unchanged() {
		t.Fatal("a store opened after the change should be unchanged again")
	}
}

// TestCompactIfRevSkipsWhenStoreChanged checks the guard a background
// compaction relies on: a summary built from an old snapshot is only written
// when the transcript's revision still matches, so clearing or rewinding the
// chat while the model is writing the summary does not bring the old history
// back.
func TestCompactIfRevSkipsWhenStoreChanged(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.ReplaceItems([]*message.Message{
		textMsg(message.RoleUser, "old question"),
		textMsg(message.RoleAssistant, "old answer"),
	}); err != nil {
		t.Fatal(err)
	}
	items, rev := s.Snapshot()
	if len(items) != 2 {
		t.Fatalf("Snapshot returned %d items, want 2", len(items))
	}
	built := 0
	if _, ok := s.CompactIfRev(rev, func() []*message.Message {
		built++
		return []*message.Message{textMsg(message.RoleUser, "[Summary]\n## Goal\nx")}
	}); !ok || built != 1 {
		t.Fatalf("CompactIfRev on an unchanged store = %v, build calls %d; want true, 1", ok, built)
	}
	if got := len(s.ItemsCopy()); got != 1 {
		t.Fatalf("after CompactIfRev the store has %d items, want 1", got)
	}

	_, rev = s.Snapshot()
	s.Reset()
	built = 0
	if _, ok := s.CompactIfRev(rev, func() []*message.Message {
		built++
		return []*message.Message{textMsg(message.RoleUser, "[Summary]\n## Goal\nstale")}
	}); ok {
		t.Fatal("CompactIfRev applied a summary after the chat was cleared")
	}
	if built != 0 {
		t.Fatalf("build was called %d times for a stale revision, want 0", built)
	}
	if got := s.ItemsCopy(); len(got) != 0 {
		t.Fatalf("a stale CompactIfRev resurrected %d items in a cleared chat", len(got))
	}

	if err := s.ReplaceItems([]*message.Message{
		textMsg(message.RoleUser, "q1"), textMsg(message.RoleAssistant, "a1"),
		textMsg(message.RoleUser, "q2"), textMsg(message.RoleAssistant, "a2"),
	}); err != nil {
		t.Fatal(err)
	}
	_, rev = s.Snapshot()
	s.Rewind(2)
	if _, ok := s.CompactIfRev(rev, func() []*message.Message {
		return []*message.Message{textMsg(message.RoleUser, "[Summary]\n## Goal\nstale")}
	}); ok {
		t.Fatal("CompactIfRev applied a summary after the chat was rewound")
	}
	if got := s.ItemsCopy(); len(got) != 2 {
		t.Fatalf("a stale CompactIfRev changed a rewound chat to %d items, want 2", len(got))
	}
}
