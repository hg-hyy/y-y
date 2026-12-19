// The model calls that run beside the agent: the fallback summarizer, the
// optional approval classifier, and the plain chat-completions helper both
// use.

package runtime

import (
	"context"
	"fmt"
	"strings"

	"github.com/microsoft/agent-framework-go/agent/compaction"
	"github.com/microsoft/agent-framework-go/message"
	"github.com/openai/openai-go/v3"

	"yy/internal/approval"
)

// Summarizer turns the older messages of a chat into the summary that
// replaces them. It calls the chat model directly, not through the agent, so
// the summary request never enters the transcript or its meter.
func Summarizer(client openai.Client, modelName string) compaction.Summarizer {
	return compaction.SummarizerFunc(func(ctx context.Context, messages []*message.Message) (string, error) {
		var params []openai.ChatCompletionMessageParamUnion
		for _, m := range messages {
			if m == nil {
				continue
			}
			text := MessageText(m)
			if strings.TrimSpace(text) == "" {
				continue
			}
			switch m.Role {
			case message.RoleSystem:
				params = append(params, openai.SystemMessage(text))
			case message.RoleAssistant:
				params = append(params, openai.AssistantMessage(text))
			default:
				if m.Role != message.RoleUser && m.Role != "" {
					text = "[" + string(m.Role) + "]\n" + text
				}
				params = append(params, openai.UserMessage(text))
			}
		}
		if len(params) == 0 {
			return "", nil
		}
		return ChatText(ctx, client, modelName, params)
	})
}

// MessageText flattens one message's contents for the summarizer prompt.
func MessageText(m *message.Message) string {
	var b strings.Builder
	for _, c := range m.Contents {
		switch v := c.(type) {
		case *message.TextContent:
			if v != nil {
				b.WriteString(v.Text)
			}
		case *message.FunctionCallContent:
			if v != nil {
				fmt.Fprintf(&b, "\n[tool call %s(%s)]", v.Name, v.Arguments)
			}
		case *message.FunctionResultContent:
			if v != nil {
				fmt.Fprintf(&b, "\n[tool result: %v]", v.Result)
			}
		}
	}
	return b.String()
}

// ClassifierPrompt asks the approval classifier for one word: allow or deny.
const ClassifierPrompt = `You decide whether an AI assistant may run one tool call on the user's computer without asking them first.
Answer with exactly one word: "allow" when the call is an ordinary, low-risk step toward the user's request, or "deny" when it is risky, destructive or unrelated.
Do not explain.`

// Classifier asks the chat model whether a tool call may run on its own.
// Anything but a clear "allow" - a "deny", an empty answer or a failed call -
// is false, so the call falls back to the approval dialog: fail-closed.
func Classifier(client openai.Client, modelName string) approval.ClassifyFunc {
	return func(ctx context.Context, name, argsJSON string) bool {
		answer, err := ChatText(ctx, client, modelName, []openai.ChatCompletionMessageParamUnion{
			openai.SystemMessage(ClassifierPrompt),
			openai.UserMessage("Tool: " + name + "\nArguments: " + argsJSON),
		})
		if err != nil {
			return false
		}
		answer = strings.ToLower(strings.TrimSpace(answer))
		return strings.HasPrefix(answer, "allow")
	}
}

// ChatText sends a plain chat-completions request through the streaming API
// and returns the text it streamed: the same shape as the agent's own calls,
// so one client and one fake serve both.
func ChatText(ctx context.Context, client openai.Client, modelName string, messages []openai.ChatCompletionMessageParamUnion) (string, error) {
	stream := client.Chat.Completions.NewStreaming(ctx, openai.ChatCompletionNewParams{
		Model:    modelName,
		Messages: messages,
	})
	var b strings.Builder
	for stream.Next() {
		chunk := stream.Current()
		for _, choice := range chunk.Choices {
			b.WriteString(choice.Delta.Content)
		}
	}
	if err := stream.Err(); err != nil {
		return "", err
	}
	if err := stream.Close(); err != nil {
		return "", err
	}
	return b.String(), nil
}
