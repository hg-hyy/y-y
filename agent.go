package main

import (
	"context"
	"encoding/json"
	"errors"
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

// errDenied is what a tool returns when the user said no.
var errDenied = errors.New("the user denied this tool call")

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

// tools are the functions the model may call. A tool that the approval mode
// covers asks the user before it runs, and says so when the answer is no.
func (a *app) tools() []tool.Tool {
	return []tool.Tool{
		functool.MustNew(functool.Config{
			Name:        "calculate",
			Description: "Evaluate an arithmetic expression with +, -, *, /, % and parentheses, and return the number.",
			ArgName:     "expression",
		}, func(ctx context.Context, expression string) (string, error) {
			if !a.approvalFor("calculate "+expression, "Evaluates the expression on this computer.", false) {
				return "", errDenied
			}
			v, err := eval(expression)
			if err != nil {
				return "", err
			}
			return fmt.Sprintf("%s = %s", strings.TrimSpace(expression), formatNumber(v)), nil
		}),
		functool.MustNew(functool.Config{
			Name:        "fetch_url",
			Description: "Read the text of a web page or a text file at an http or https address.",
			ArgName:     "url",
		}, func(ctx context.Context, url string) (string, error) {
			if !a.approvalFor("fetch_url "+url, "Reads the page or file at that address through the network.", true) {
				return "", errDenied
			}
			return fetchText(ctx, url)
		}),
	}
}

// ask runs the agent for the turn, streaming its text and its tool calls back
// to the window. It runs in a goroutine.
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
	var full strings.Builder
	for update, err := range ag.RunText(ctx, prompt, opts...) {
		if err != nil {
			return err
		}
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
	}
	return nil
}

// describeCall says a tool call the way a step reads: "Read example.com", with
// the argument in bold.
func describeCall(name, args string) (lead, strong, tail string) {
	var in struct {
		URL        string `json:"url"`
		Expression string `json:"expression"`
	}
	_ = json.Unmarshal([]byte(args), &in)
	switch name {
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
