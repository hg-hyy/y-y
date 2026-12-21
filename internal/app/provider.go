// Which OpenAI API the agent talks: Chat Completions by default, or the
// Responses API when the config asks for it. Both use the same BaseURL, key
// and model; the Responses agent runs stateless because yy's own transcript is
// the history, so no service-side response id is kept and every call carries
// the full transcript.

package app

import (
	"strings"

	"github.com/microsoft/agent-framework-go/agent"
	"github.com/microsoft/agent-framework-go/provider/openaiprovider"
	"github.com/openai/openai-go/v3"
	"github.com/openai/openai-go/v3/responses"
	"github.com/openai/openai-go/v3/shared"
)

// effortRunOptions makes the run options that ask the provider for a
// reasoning effort: reasoning_effort on Chat Completions, reasoning.effort
// on the Responses API. An empty effort adds nothing, so the request carries
// no field an endpoint that does not know it might reject.
func effortRunOptions(cfg config, effort string) []agent.Option {
	effort = normalizeEffort(effort)
	if effort == "" {
		return nil
	}
	if cfg.apiResponses() {
		return []agent.Option{openaiprovider.ResponsesNewParams(responses.ResponseNewParams{
			Reasoning: shared.ReasoningParam{Effort: shared.ReasoningEffort(effort)},
		})}
	}
	return []agent.Option{openaiprovider.ChatCompletionNewParams(openai.ChatCompletionNewParams{
		ReasoningEffort: openai.ReasoningEffort(effort),
	})}
}

// apiResponses reports whether yy talks the OpenAI Responses API instead of
// Chat Completions.
func (c config) apiResponses() bool {
	switch strings.ToLower(strings.TrimSpace(c.API)) {
	case "responses", "response":
		return true
	}
	return false
}

// apiLabel names the API for /doctor.
func (c config) apiLabel() string {
	if c.apiResponses() {
		return "responses"
	}
	return "chat"
}

// newProviderAgent builds the agent with the API the config names.
func newProviderAgent(client openai.Client, cfg config, ac openaiprovider.AgentConfig) *agent.Agent {
	if cfg.apiResponses() {
		ac.DisableStoreOutput = true
		return openaiprovider.NewResponsesAgent(client, ac)
	}
	return openaiprovider.NewChatCompletionsAgent(client, ac)
}
