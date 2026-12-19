package app

import (
	"context"

	"github.com/microsoft/agent-framework-go/agent/compaction"
	"github.com/openai/openai-go/v3"

	"yy/internal/approval"
	"yy/internal/runtime"
)

// The summarizer, the approval classifier and the plain chat call live in
// the runtime kernel; these wrappers keep the app's call sites unchanged.

func summarizer(client openai.Client, modelName string) compaction.Summarizer {
	return runtime.Summarizer(client, modelName)
}

func classifier(client openai.Client, modelName string) approval.ClassifyFunc {
	return runtime.Classifier(client, modelName)
}

func chatText(ctx context.Context, client openai.Client, modelName string, messages []openai.ChatCompletionMessageParamUnion) (string, error) {
	return runtime.ChatText(ctx, client, modelName, messages)
}
