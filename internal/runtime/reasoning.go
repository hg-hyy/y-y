// Reasoning text from OpenAI-compatible chat streams: providers that think
// out loud send it in a non-standard delta field (reasoning_content, or
// reasoning), which the official SDK keeps under ExtraFields instead of a
// typed field. The framework's Chat Completions provider drops that field,
// so the core reads it from the raw streamed chunk.
package runtime

import (
	"encoding/json"

	"github.com/openai/openai-go/v3"
)

// chatReasoningDelta returns the reasoning text a streamed chat chunk
// carries, or "" when it carries none.
func chatReasoningDelta(raw any) string {
	switch chunk := raw.(type) {
	case openai.ChatCompletionChunk:
		return chunkReasoningDelta(&chunk)
	case *openai.ChatCompletionChunk:
		if chunk != nil {
			return chunkReasoningDelta(chunk)
		}
	}
	return ""
}

// chunkReasoningDelta reads the reasoning field of the first choice's delta.
func chunkReasoningDelta(chunk *openai.ChatCompletionChunk) string {
	for i := range chunk.Choices {
		if chunk.Choices[i].Index != 0 {
			continue
		}
		extra := chunk.Choices[i].Delta.JSON.ExtraFields
		for _, key := range []string{"reasoning_content", "reasoning"} {
			field, ok := extra[key]
			if !ok {
				continue
			}
			// An extra field is kept untyped (Valid is false); its raw JSON
			// is still there to decode.
			raw := field.Raw()
			if raw == "" || raw == "null" {
				continue
			}
			var text string
			if json.Unmarshal([]byte(raw), &text) == nil && text != "" {
				return text
			}
		}
		break
	}
	return ""
}
