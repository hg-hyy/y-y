package transcript

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/microsoft/agent-framework-go/message"
)

func usageAnswer(input, cached, output int64) *message.Message {
	m := textMsg(message.RoleAssistant, "answer")
	m.Contents = append(m.Contents, &message.UsageContent{Details: message.UsageDetails{
		InputTokenCount: input, CachedInputTokenCount: cached, OutputTokenCount: output,
		TotalTokenCount: input + output,
	}})
	return m
}

// TestCostFromPriceTable checks that a priced model's usage lands in meta
// exactly, and in the meter line.
func TestCostFromPriceTable(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	s.SetMeta(func(m *Meta) { m.Model = "gpt-4.1-mini" })
	user := textMsg(message.RoleUser, "hi")
	answer := usageAnswer(1000, 200, 500)
	if _, err := s.Invoking(context.Background(), invoking(user)); err != nil {
		t.Fatal(err)
	}
	if err := s.Invoked(context.Background(), invoked([]*message.Message{user}, []*message.Message{answer})); err != nil {
		t.Fatal(err)
	}
	line := s.EndTurn(time.Minute)
	meta := s.MetaCopy()
	if !meta.CostKnown {
		t.Fatal("cost is unknown for gpt-4.1-mini")
	}
	// 800 uncached * 0.40 + 200 cached * 0.10 + 500 out * 1.60 = 1140 micro-dollars.
	if meta.CostMicros != 1140 || meta.CostUSD != float64(1140)/1e6 {
		t.Fatalf("cost = %d micros / %v USD, want 1140 / 0.00114", meta.CostMicros, meta.CostUSD)
	}
	if !strings.Contains(line, "| $0.0011 |") {
		t.Fatalf("meter line = %q, want the cost in it", line)
	}

	// A second call adds to the totals.
	user2 := textMsg(message.RoleUser, "again")
	answer2 := usageAnswer(250000, 0, 62500)
	if _, err := s.Invoking(context.Background(), invoking(user2)); err != nil {
		t.Fatal(err)
	}
	if err := s.Invoked(context.Background(), invoked([]*message.Message{user2}, []*message.Message{answer2})); err != nil {
		t.Fatal(err)
	}
	meta = s.MetaCopy()
	// First 1140 micro + (250000*0.40 + 62500*1.60) = 1140 + 200000 = 201140.
	if meta.CostMicros != 201140 || meta.CostUSD != float64(201140)/1e6 {
		t.Fatalf("total cost = %d micros / %v USD, want 201140", meta.CostMicros, meta.CostUSD)
	}
}

func TestUnknownModelKeepsCostUnknown(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	s.SetMeta(func(m *Meta) { m.Model = "m" })
	user := textMsg(message.RoleUser, "hi")
	answer := usageAnswer(120, 40, 30)
	if _, err := s.Invoking(context.Background(), invoking(user)); err != nil {
		t.Fatal(err)
	}
	if err := s.Invoked(context.Background(), invoked([]*message.Message{user}, []*message.Message{answer})); err != nil {
		t.Fatal(err)
	}
	meta := s.MetaCopy()
	if meta.CostKnown || meta.CostUSD != 0 {
		t.Fatalf("unknown model got a cost: %+v", meta)
	}
	line := s.EndTurn(time.Minute)
	if line != "[harness] turn 1 | context 120 tokens | total in 120 (cached 40) out 30 | 1.0 min elapsed" {
		t.Fatalf("meter line = %q, want no cost", line)
	}
}

func TestModelsJSONOverrideInStore(t *testing.T) {
	profile := t.TempDir()
	t.Setenv("APPDATA", profile)
	t.Setenv("XDG_CONFIG_HOME", profile)
	t.Setenv("HOME", profile)
	t.Setenv("USERPROFILE", profile)
	dir := filepath.Join(profile, ".yy")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "models.json"),
		[]byte(`{"m": {"input": 1, "output": 2}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	s.SetMeta(func(m *Meta) { m.Model = "m" })
	user := textMsg(message.RoleUser, "hi")
	answer := usageAnswer(1_000_000, 0, 1_000_000)
	if _, err := s.Invoking(context.Background(), invoking(user)); err != nil {
		t.Fatal(err)
	}
	if err := s.Invoked(context.Background(), invoked([]*message.Message{user}, []*message.Message{answer})); err != nil {
		t.Fatal(err)
	}
	meta := s.MetaCopy()
	if !meta.CostKnown || meta.CostUSD != 3.0 {
		t.Fatalf("overridden model cost = %v (known=%v), want 3", meta.CostUSD, meta.CostKnown)
	}
}

func TestStoreCompactRewritesTranscript(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	old := []*message.Message{
		textMsg(message.RoleUser, strings.Repeat("old ", 1000)),
		textMsg(message.RoleAssistant, "old answer"),
		textMsg(message.RoleUser, "recent question"),
	}
	s.ReplaceItems(old)
	before := s.MetaCopy().LastContextTokens
	_ = before
	summary := textMsg(message.RoleAssistant, "[Summary]\n## Goal\nx")
	out := []*message.Message{summary, old[2]}
	est := s.Compact(out)
	if est <= 0 || est >= EstimateTokens(old) {
		t.Fatalf("compacted estimate = %d, want less than %d", est, EstimateTokens(old))
	}
	if got := s.MetaCopy().LastContextTokens; got != est {
		t.Fatalf("meta LastContextTokens = %d, want %d", got, est)
	}
	saved := readItems(t, dir)
	if len(saved) != 2 || !strings.HasPrefix(saved[0].String(), "[Summary]") || saved[1].String() != "recent question" {
		t.Fatalf("saved items = %v", texts(saved))
	}
	if s.SavedLen != 2 {
		t.Fatalf("SavedLen = %d, want 2", s.SavedLen)
	}
}
