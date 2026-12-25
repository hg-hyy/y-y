// The ask_user tool: a custom function tool because an option may be a
// plain string (its label alone) or an object that also says what the
// choice means, shows longer text on hover and marks itself as the
// suggested one; a schema inferred from a Go struct cannot say both.
package app

import (
	"context"
	"encoding/json"

	"github.com/google/jsonschema-go/jsonschema"
	"github.com/microsoft/agent-framework-go/tool"

	"yy/internal/tools"
)

// askUserDescription is the description the model reads for ask_user.
const askUserDescription = "Ask the user; options become buttons (a string, or an object with label, description, preview and recommended) and they can type their own answer. multi_select picks several (default: one); questions asks several in steps with back and next."

// askUserTool is ask_user as a tool.FuncTool: it takes the raw JSON
// arguments, reads them into tools.AskUserInput (where a plain string
// option and an object option are both accepted) and asks the person.
type askUserTool struct {
	a *app
}

// askUserTool returns ask_user mounted on the app.
func (a *app) askUserTool() tool.FuncTool { return askUserTool{a: a} }

func (t askUserTool) Name() string        { return "ask_user" }
func (t askUserTool) Description() string { return askUserDescription }

// ReturnSchema is unused: ask_user answers text.
func (t askUserTool) ReturnSchema() any { return nil }

// Schema is ask_user's input schema: one question with its options, or
// several questions shown as steps. An option is a string or an object.
func (t askUserTool) Schema() any { return askUserSchema() }

// Call reads the arguments and runs the question. Arguments that are not
// JSON come back as an error text for the model, as a missing question does.
func (t askUserTool) Call(ctx context.Context, args string) (any, error) {
	var in tools.AskUserInput
	if err := json.Unmarshal([]byte(args), &in); err != nil {
		return toolText("", err)
	}
	return t.a.askUser(ctx, in)
}

// askUserSchema builds ask_user's input schema.
func askUserSchema() *jsonschema.Schema {
	return &jsonschema.Schema{
		Type: "object",
		Properties: map[string]*jsonschema.Schema{
			"question":     {Type: "string", Description: "the question for the person"},
			"options":      askOptionsSchema(),
			"multi_select": {Type: "boolean", Description: "let several options be picked together (default: one)"},
			"questions": {
				Type:        "array",
				Description: "several questions shown one at a time with back and next navigation (up to 6 in all)",
				Items: &jsonschema.Schema{
					Type: "object",
					Properties: map[string]*jsonschema.Schema{
						"question":     {Type: "string", Description: "the question for the person"},
						"options":      askOptionsSchema(),
						"multi_select": {Type: "boolean", Description: "let several options be picked together (default: one)"},
					},
					Required: []string{"question"},
				},
			},
		},
	}
}

// askOptionsSchema is the schema of a question's options: an array whose
// items are a label string or an option object.
func askOptionsSchema() *jsonschema.Schema {
	return &jsonschema.Schema{
		Type:        "array",
		Description: "suggested answers as buttons: a string, or an object with label, description, preview and recommended",
		Items: &jsonschema.Schema{
			Description: "a choice: its label, or an object with its details",
			AnyOf: []*jsonschema.Schema{
				{Type: "string", Description: "the label shown as a button"},
				{
					Type: "object",
					Properties: map[string]*jsonschema.Schema{
						"label":       {Type: "string", Description: "the label shown as a button"},
						"description": {Type: "string", Description: "a line under the label saying what the choice means"},
						"preview":     {Type: "string", Description: "longer text shown on hover"},
						"recommended": {Type: "boolean", Description: "mark as the suggested choice"},
					},
					Required: []string{"label"},
				},
			},
		},
	}
}
