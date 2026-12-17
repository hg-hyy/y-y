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
)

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
