package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
	"sync"

	"github.com/microsoft/agent-framework-go/agent"
	"github.com/microsoft/agent-framework-go/message"
	"github.com/microsoft/agent-framework-go/provider/openaiprovider"
	"github.com/microsoft/agent-framework-go/tool"
	"github.com/microsoft/agent-framework-go/tool/functool"
	"github.com/openai/openai-go/v3"
	"github.com/openai/openai-go/v3/option"

	"yy/internal/approval"
)

// model is the agent yy talks to: one agent, and a session per chat, so that
// opening another chat keeps the agent's memory of this one.
type model struct {
	mu       sync.Mutex
	cfg      config
	agent    *agent.Agent
	sessions map[int]*agent.Session
}

// prepare returns the agent, making it on first use and after the settings
// change.
func (m *model) prepare(a *app) *agent.Agent {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.agent != nil {
		return m.agent
	}
	client := openai.NewClient(
		option.WithAPIKey(m.cfg.APIKey),
		option.WithBaseURL(m.cfg.BaseURL),
	)
	m.agent = openaiprovider.NewChatCompletionsAgent(client, openaiprovider.AgentConfig{
		Model:        m.cfg.Model,
		Instructions: instructions(),
		Config: agent.Config{
			Name:        "yy",
			Description: "a desktop research assistant",
			Tools:       a.tools(),
			Middlewares: []agent.Middleware{
				// The guard runs before a tool: a red line is refused there
				// even if it somehow got past the approval flow.
				approval.Guard(approval.GuardConfig{OnInvoke: a.toolInvoked}),
				// The approval middleware asks the mode whether a call may run
				// on its own, and surfaces the rest to the Bridge.
				approval.ToolApproval(a.mode),
			},
		},
	})
	return m.agent
}

// session returns the chat's session, making it on first use.
func (m *model) session(ctx context.Context, ag *agent.Agent, conv int) (*agent.Session, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if sess, ok := m.sessions[conv]; ok {
		return sess, nil
	}
	sess, err := ag.CreateSession(ctx)
	if err != nil {
		return nil, err
	}
	if m.sessions == nil {
		m.sessions = make(map[int]*agent.Session)
	}
	m.sessions[conv] = sess
	return sess, nil
}

// rebuild forgets the agent so the next run builds it again, keeping the
// chats' sessions: a mode switch changes what the agent may do without losing
// what it remembers.
func (m *model) rebuild() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.agent = nil
}

// forgetSessions forgets every chat's session, as a new agent wants.
func (m *model) forgetSessions() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.sessions = nil
}

// reset forgets the agent and the conversations: the next run starts anew.
func (m *model) reset(cfg config) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.cfg = cfg
	m.agent = nil
	m.sessions = nil
}

// forgetSession drops the agent's memory of one chat, so a resent message
// starts a fresh answer without the old exchange still in its context.
func (m *model) forgetSession(conv int) {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.sessions, conv)
}

// instructions is what the agent is told to be.
func instructions() string {
	return strings.Join([]string{
		"You are yy, a desktop research assistant running on the user's own computer.",
		"Answer in Markdown, briefly and concretely: short paragraphs, lists and tables rather than long prose.",
		"Say when you do not know something instead of inventing it, and name the tool you would need.",
		"You have two tools: `calculate`, which evaluates an arithmetic expression, and `fetch_url`, which reads a web page or a text file given an http(s) address.",
		"Use a tool when the answer depends on what it returns, and not otherwise.",
	}, "\n")
}

// extraInstructions are the run's instructions on top of the agent's, when the
// user picked Deep mode or Web.
func (a *app) extraInstructions() string {
	var parts []string
	if a.deep.Peek() {
		parts = append(parts, "Deep mode: think the question through before answering, weigh two or three alternatives, and end with a short recommendation.")
	}
	if a.web.Peek() {
		parts = append(parts, "Web is on: when a URL would settle the question, read it with fetch_url and cite it.")
	}
	return strings.Join(parts, "\n")
}

// tools are the functions the model may call. Tools that write, execute or
// reach the network are marked approval-required: the approval middleware
// decides from the mode whether they run on their own or ask the user first.
// The tools themselves do no policy checks; the guard and the approval flow
// stand in front of them.
func (a *app) tools() []tool.Tool {
	return []tool.Tool{
		functool.MustNew(functool.Config{
			Name:        "calculate",
			Description: "Evaluate an arithmetic expression with +, -, *, /, % and parentheses, and return the number.",
			ArgName:     "expression",
		}, func(ctx context.Context, expression string) (string, error) {
			v, err := eval(expression)
			if err != nil {
				return "", err
			}
			return fmt.Sprintf("%s = %s", strings.TrimSpace(expression), formatNumber(v)), nil
		}),
		tool.ApprovalRequiredFunc(functool.MustNew(functool.Config{
			Name:        "fetch_url",
			Description: "Read the text of a web page or a text file at an http or https address.",
			ArgName:     "url",
		}, func(ctx context.Context, url string) (string, error) {
			return fetchText(ctx, url)
		})),
	}
}

// turnKey carries the turn through the context, so a function middleware
// running on the agent's goroutine adds its step to the right turn.
type turnKey struct{}

// turnFrom returns the turn the run belongs to.
func turnFrom(ctx context.Context) *turn {
	t, _ := ctx.Value(turnKey{}).(*turn)
	return t
}

// toolInvoked adds the step of a call that is about to run. A call the mode
// approved on its own never showed up as a function call update, so the guard
// reports it here.
func (a *app) toolInvoked(ctx context.Context, call approval.Call) {
	t := turnFrom(ctx)
	if t == nil {
		return
	}
	lead, strong, tail := describeCall(call.Name, call.Arguments)
	callID := call.CallID
	a.post(func() { a.addStep(t, callID, lead, strong, tail) })
}

// ask runs the agent for the turn, streaming its text and its tool calls back
// to the window, and answers any tool-approval request through the dialog.
// It runs in a goroutine.
func (a *app) ask(ctx context.Context, t *turn, prompt string) error {
	ag := a.model.prepare(a)
	sess, err := a.model.session(ctx, ag, t.conv)
	if err != nil {
		return err
	}
	opts := []agent.Option{agent.WithSession(sess), agent.Stream(true)}
	if extra := a.extraInstructions(); extra != "" {
		opts = append(opts, agent.WithInstructions(extra))
	}
	ctx = context.WithValue(ctx, turnKey{}, t)
	bridge := &approval.Bridge{Mode: a.mode, Ask: a.askApproval}
	var full strings.Builder
	return bridge.Run(ctx, ag, opts, []*message.Message{message.NewText(prompt)}, func(update *agent.ResponseUpdate) {
		for _, ct := range update.Contents {
			switch c := ct.(type) {
			case *message.TextContent:
				if c.Text == "" {
					continue
				}
				full.WriteString(c.Text)
				text := full.String()
				a.post(func() {
					t.text.Set(text)
					a.pinToEnd()
				})
			case *message.FunctionCallContent:
				callID := c.CallID
				lead, strong, tail := describeCall(c.Name, c.Arguments)
				a.post(func() { a.addStep(t, callID, lead, strong, tail) })
			case *message.FunctionResultContent:
				callID := c.CallID
				a.post(func() { a.endStep(t, callID) })
			}
		}
	})
}

// describeCall says a tool call the way a step reads: "Read example.com", with
// the argument in bold.
func describeCall(name, args string) (lead, strong, tail string) {
	var in struct {
		URL        string `json:"url"`
		Expression string `json:"expression"`
		Command    string `json:"command"`
		Path       string `json:"path"`
	}
	_ = json.Unmarshal([]byte(args), &in)
	switch name {
	case "bash":
		if cmd := oneLineText(in.Command, 90); cmd != "" {
			return "Ran ", cmd, ""
		}
		return "Ran", " a command", ""
	case "read_file":
		if in.Path == "" {
			return "Read", " a file", ""
		}
		return "Read ", in.Path, ""
	case "write_file":
		if in.Path == "" {
			return "Wrote", " a file", ""
		}
		return "Wrote ", in.Path, ""
	case "edit_file":
		if in.Path == "" {
			return "Edited", " a file", ""
		}
		return "Edited ", in.Path, ""
	case "fetch_url":
		host := in.URL
		if u, err := url.Parse(in.URL); err == nil {
			host = u.Host
			if p := strings.Trim(u.Path, "/"); p != "" {
				if i := strings.IndexByte(p, '/'); i > 0 {
					p = p[:i]
				}
				host += "/" + p
			}
		}
		if host == "" {
			host = "a page"
		}
		return "Read ", host, ""
	case "calculate":
		if in.Expression == "" {
			return "Calculated", " an expression", ""
		}
		return "Calculated ", in.Expression, ""
	}
	return "Called ", name, ""
}

// oneLineText squashes whitespace and cuts a long argument to max runes.
func oneLineText(s string, max int) string {
	s = strings.Join(strings.Fields(s), " ")
	if r := []rune(s); len(r) > max {
		return string(r[:max]) + "…"
	}
	return s
}
