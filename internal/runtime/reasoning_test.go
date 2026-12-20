package runtime

import (
	"encoding/json"
	"testing"

	"github.com/openai/openai-go/v3"
)

// TestChatReasoningDeltaReadsExtraFields checks reasoning text that a
// Chat Completions provider sends in reasoning_content or reasoning is read
// from the chunk's extra fields, and a chunk without it yields nothing.
func TestChatReasoningDeltaReadsExtraFields(t *testing.T) {
	cases := []struct {
		name string
		raw  string
		want string
	}{
		{
			name: "reasoning_content",
			raw:  `{"id":"c1","object":"chat.completion.chunk","created":1,"model":"m","choices":[{"index":0,"delta":{"content":"","reasoning_content":"step one "},"finish_reason":null}]}`,
			want: "step one ",
		},
		{
			name: "reasoning",
			raw:  `{"id":"c2","object":"chat.completion.chunk","created":1,"model":"m","choices":[{"index":0,"delta":{"reasoning":"thinking hard"},"finish_reason":null}]}`,
			want: "thinking hard",
		},
		{
			name: "plain content",
			raw:  `{"id":"c3","object":"chat.completion.chunk","created":1,"model":"m","choices":[{"index":0,"delta":{"content":"hello"},"finish_reason":null}]}`,
			want: "",
		},
	}
	for _, tc := range cases {
		var chunk openai.ChatCompletionChunk
		if err := json.Unmarshal([]byte(tc.raw), &chunk); err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		if got := chatReasoningDelta(chunk); got != tc.want {
			t.Errorf("%s: chatReasoningDelta = %q, want %q", tc.name, got, tc.want)
		}
		if got := chatReasoningDelta(&chunk); got != tc.want {
			t.Errorf("%s: pointer chatReasoningDelta = %q, want %q", tc.name, got, tc.want)
		}
	}
	if got := chatReasoningDelta("not a chunk"); got != "" {
		t.Errorf("unrelated raw representation = %q, want empty", got)
	}
}
