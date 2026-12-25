// The agent's HistoryProvider over per-session Stores: each chat has its own
// agent.Session, and Bind ties the session to the chat's Store before the
// chat runs. Before each model call the provider can hand the store to a
// hook, which the app uses to compact a long turn's history mid-turn.

package transcript

import (
	"context"
	"sync"

	"github.com/microsoft/agent-framework-go/agent"
	"github.com/microsoft/agent-framework-go/message"
)

// Provider is the agent's HistoryProvider over per-session Stores. Each chat
// has its own agent.Session; Bind ties the session to the chat's Store before
// the chat runs.
type Provider struct {
	mu     sync.Mutex
	stores map[*agent.Session]*Store
	// BeforeInvoke, when set, runs before each model call's history is
	// assembled, with the store the call belongs to. The app uses it to
	// compact a long turn's history between calls instead of waiting for
	// the next turn.
	BeforeInvoke func(ctx context.Context, s *Store)
}

// NewProvider makes an empty provider.
func NewProvider() *Provider {
	return &Provider{stores: map[*agent.Session]*Store{}}
}

// Bind ties a session to a store.
func (p *Provider) Bind(sess *agent.Session, s *Store) {
	if sess == nil || s == nil {
		return
	}
	p.mu.Lock()
	p.stores[sess] = s
	p.mu.Unlock()
}

// Unbind forgets a session's store.
func (p *Provider) Unbind(sess *agent.Session) {
	if sess == nil {
		return
	}
	p.mu.Lock()
	delete(p.stores, sess)
	p.mu.Unlock()
}

func (p *Provider) storeFor(opts []agent.Option) *Store {
	sess, ok := agent.GetOption(opts, agent.WithSession)
	if !ok || sess == nil {
		return nil
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.stores[sess]
}

// Invoking returns the session's history followed by the messages to send.
func (p *Provider) Invoking(ctx context.Context, in agent.InvokingContext) ([]*message.Message, error) {
	if s := p.storeFor(in.Options); s != nil {
		if p.BeforeInvoke != nil {
			p.BeforeInvoke(ctx, s)
		}
		return s.Invoking(ctx, in)
	}
	return in.Messages, nil
}

// Invoked stores the call's messages in the session's transcript.
func (p *Provider) Invoked(ctx context.Context, in agent.InvokedContext) error {
	if s := p.storeFor(in.Options); s != nil {
		return s.Invoked(ctx, in)
	}
	return nil
}
