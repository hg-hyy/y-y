// The optional framework extensions are switches in config.json under
// "extensions"; every one of them is off unless explicitly turned on.
package app

// extensionConfig switches the optional framework extensions on. Every switch
// is off by default.
type extensionConfig struct {
	Todo          *bool `json:"todo,omitempty"`
	Plan          *bool `json:"plan,omitempty"`
	FileMemory    *bool `json:"file_memory,omitempty"`
	LLMClassifier *bool `json:"llm_classifier,omitempty"`
	OTel          *bool `json:"otel,omitempty"`
}

func on(v *bool) bool { return v != nil && *v }

func (e extensionConfig) todo() bool          { return on(e.Todo) }
func (e extensionConfig) plan() bool          { return on(e.Plan) }
func (e extensionConfig) fileMemory() bool    { return on(e.FileMemory) }
func (e extensionConfig) llmClassifier() bool { return on(e.LLMClassifier) }
func (e extensionConfig) otel() bool          { return on(e.OTel) }
