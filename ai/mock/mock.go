// Package mock is a scriptable LLM provider for tests and local
// development without a model.
//
// A request is answered by, in order: the next queued reply or error
// (Reply, Fail), the handler (Handle), or a default reply: "{}" for JSON
// requests and an echo of the last user text otherwise. Every request is
// recorded (Calls), images and PDFs included.
package mock

import (
	"context"
	"slices"
	"sync"

	"github.com/mittwald/cli-kit/ai"
)

// Model is the model ID the mock reports.
const Model = "mock"

type reply struct {
	text string
	err  error
}

// Provider is the mock.
type Provider struct {
	name string

	mu      sync.Mutex
	queue   []reply
	handler func(req *ai.Request) (string, error)
	calls   []ai.Request
}

// New returns a mock named name.
func New(name string) *Provider {
	if name == "" {
		name = "mock"
	}
	return &Provider{name: name}
}

// Name implements ai.Provider.
func (p *Provider) Name() string { return p.name }

// Reply queues text replies, used one per request in order.
func (p *Provider) Reply(texts ...string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, t := range texts {
		p.queue = append(p.queue, reply{text: t})
	}
}

// Fail queues an error as the reply to one request.
func (p *Provider) Fail(err error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.queue = append(p.queue, reply{err: err})
}

// Handle answers requests the queue does not serve with fn. A nil fn
// restores the default replies.
func (p *Provider) Handle(fn func(req *ai.Request) (string, error)) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.handler = fn
}

// Calls returns the requests received so far.
func (p *Provider) Calls() []ai.Request {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]ai.Request(nil), p.calls...)
}

// Reset drops queued replies, the handler and recorded calls.
func (p *Provider) Reset() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.queue, p.handler, p.calls = nil, nil, nil
}

// Client binds the mock to a schema-capable model.
func (p *Provider) Client() *ai.Client {
	return ai.Bind(p, ai.ModelInfo{ID: Model, Caps: ai.Caps{JSONSchema: true, JSONMode: true}})
}

// Complete implements ai.Provider.
func (p *Provider) Complete(ctx context.Context, req *ai.Request) (*ai.Response, error) {
	return p.Stream(ctx, req, nil)
}

// Stream implements ai.Provider. The reply comes as a single chunk.
func (p *Provider) Stream(ctx context.Context, req *ai.Request, on func(ai.Chunk) error) (*ai.Response, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	p.mu.Lock()
	p.calls = append(p.calls, *req)
	var (
		next   reply
		queued bool
	)
	if len(p.queue) > 0 {
		next, queued = p.queue[0], true
		p.queue = p.queue[1:]
	}
	handler := p.handler
	p.mu.Unlock()

	switch {
	case queued:
	case handler != nil:
		next.text, next.err = handler(req)
	default:
		next.text = defaultReply(req)
	}
	if next.err != nil {
		return nil, next.err
	}
	if on != nil && next.text != "" {
		if err := on(ai.Chunk{Text: next.text}); err != nil {
			return nil, err
		}
	}
	return &ai.Response{
		Text: next.text, Finish: "stop", Model: req.Model,
		Usage: ai.Usage{InputTokens: inputTokens(req), OutputTokens: len(next.text) / 4, Calls: 1},
	}, nil
}

// LastUser returns the text of the request's last user message.
func LastUser(req *ai.Request) string {
	for _, v := range slices.Backward(req.Messages) {
		if v.Role == "user" {
			return v.Text()
		}
	}
	return ""
}

func defaultReply(req *ai.Request) string {
	if req.Schema != nil || req.JSONMode {
		return "{}"
	}
	return "mock reply: " + LastUser(req)
}

// inputTokens roughly estimates the request's input size.
func inputTokens(req *ai.Request) int {
	n := len(req.System)
	for _, m := range req.Messages {
		n += len(m.Text())
	}
	return n / 4
}
