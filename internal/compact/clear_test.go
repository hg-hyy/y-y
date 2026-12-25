package compact

import (
	"context"
	"strings"
	"testing"

	"github.com/microsoft/agent-framework-go/message"
)

// TestSummarizeClearsOldToolOutputs checks that the summary path clears the
// tool results older than the newest budget to one-line markers, saving the
// full text through the context's saver.
func TestSummarizeClearsOldToolOutputs(t *testing.T) {
	sum := &countingSummarizer{}
	c := New(Config{WindowTokens: 100000, KeepRecentTokens: 10000}, sum)
	items := toolHistory(8, 0, 6000)
	ctx := WithPrunedSaver(context.Background(), func(callID, full string) string {
		return "/chat/outputs/" + callID + ".txt"
	})
	out, res, err := c.Compact(ctx, items, true)
	if err != nil {
		t.Fatal(err)
	}
	if !res.Compacted || len(out) == 0 || !strings.HasPrefix(out[0].String(), "[Summary]\n") {
		t.Fatalf("result = %+v, want a summary first", res)
	}
	cleared := 0
	for _, m := range out {
		for _, c := range m.Contents {
			fr, ok := c.(*message.FunctionResultContent)
			if !ok {
				continue
			}
			s, _ := fr.Result.(string)
			if strings.Contains(s, "[tool output cleared") {
				cleared++
				if !strings.Contains(s, "full result saved to /chat/outputs/") {
					t.Fatalf("cleared marker has no saved path: %q", s)
				}
			}
		}
	}
	if cleared == 0 {
		t.Fatalf("no old tool output was cleared after the summary (%d items left)", len(out))
	}
}
