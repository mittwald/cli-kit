package mock

import (
	"context"
	"sync"
	"time"

	"github.com/mittwald/cli-kit/ai"
)

// Scripted is the mock.
type Scripted struct {
	name     string
	fallback func(*ai.Request) string
	// Delay is waited before each reply (demo realism).
	Delay time.Duration
	// ChunkDelay is waited between streamed chunks.
	ChunkDelay time.Duration

	mu      sync.Mutex
	scripts map[string][]string
	// handlers answer requests with a tag by their content
	handlers map[string]func(user string) (string, bool)
	calls    []ai.Request
	// Err, when set for a tag, is returned for calls with that tag.
	errs map[string]error
	// limits are the rate limits calls with a tag wait out first, in order
	limits map[string][]time.Duration
}

// NewScripted returns a tag-based mock with an optional application fallback.
func NewScripted(name string, fallback func(*ai.Request) string) *Scripted {
	return &Scripted{name: name, fallback: fallback, scripts: map[string][]string{}, handlers: map[string]func(string) (string, bool){},
		errs: map[string]error{}, limits: map[string][]time.Duration{}}
}

// Name implements ai.Provider.
func (p *Scripted) Name() string { return p.name }

// Script queues replies for requests tagged tag, used in order before echo
// mode takes over again.
func (p *Scripted) Script(tag string, replies ...string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.scripts[tag] = append(p.scripts[tag], replies...)
}

// Handle answers requests tagged tag with fn, given the request's last
// user message, before scripts and echo mode; fn returns false to leave a
// request to them. Requests made at the same time come in no fixed order,
// so they are answered by what they ask, not by when.
func (p *Scripted) Handle(tag string, fn func(user string) (string, bool)) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.handlers[tag] = fn
}

// FailWith makes every request tagged tag fail with err.
func (p *Scripted) FailWith(tag string, err error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.errs[tag] = err
}

// RateLimit makes the next calls tagged tag wait out a rate limit first, one
// wait per call, as a provider's client does when it gets a 429.
func (p *Scripted) RateLimit(tag string, waits ...time.Duration) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.limits[tag] = append(p.limits[tag], waits...)
}

// Calls returns the requests received so far.
func (p *Scripted) Calls() []ai.Request {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]ai.Request(nil), p.calls...)
}

// Models implements ai.ModelLister.
func (p *Scripted) Models(context.Context) ([]ai.ModelInfo, error) {
	return []ai.ModelInfo{{ID: "echo", Context: 200000, MaxOutput: 8192, Caps: ai.Caps{JSONSchema: true, JSONMode: true}}}, nil
}

// Complete implements ai.Provider.
func (p *Scripted) Complete(ctx context.Context, req *ai.Request) (*ai.Response, error) {
	return p.Stream(ctx, req, nil)
}

// Stream implements ai.Provider.
func (p *Scripted) Stream(ctx context.Context, req *ai.Request, on func(ai.Chunk) error) (*ai.Response, error) {
	p.mu.Lock()
	p.calls = append(p.calls, *req)
	err := p.errs[req.Tag]
	var scripted string
	var ok bool
	h := p.handlers[req.Tag]
	if h != nil {
		p.mu.Unlock()
		scripted, ok = h(LastUser(req))
		p.mu.Lock()
	}
	if q := p.scripts[req.Tag]; !ok && len(q) > 0 {
		scripted, ok = q[0], true
		p.scripts[req.Tag] = q[1:]
	}
	var limit time.Duration
	if q := p.limits[req.Tag]; len(q) > 0 {
		limit, p.limits[req.Tag] = q[0], q[1:]
	}
	p.mu.Unlock()
	if err != nil {
		return nil, err
	}
	if limit > 0 {
		if err := ai.WaitRateLimit(ctx, ai.RateLimit{Provider: p.name, Wait: limit}); err != nil {
			return nil, err
		}
	}
	if p.Delay > 0 {
		select {
		case <-time.After(p.Delay):
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	text := scripted
	if !ok {
		if p.fallback != nil {
			text = p.fallback(req)
		} else {
			text = defaultReply(req)
		}
	}
	if on != nil {
		for _, part := range splitChunks(text, 24) {
			if err := on(ai.Chunk{Text: part}); err != nil {
				return nil, err
			}
			if p.ChunkDelay > 0 {
				select {
				case <-time.After(p.ChunkDelay):
				case <-ctx.Done():
					return nil, ctx.Err()
				}
			}
		}
	}
	in := 0
	for _, m := range req.Messages {
		in += len(m.Content) / 4
	}
	return &ai.Response{Text: text, Finish: "stop", Model: req.Model,
		Usage: ai.Usage{InputTokens: in + len(req.System)/4, OutputTokens: len(text) / 4, Calls: 1}}, nil
}

func splitChunks(s string, n int) []string {
	var out []string
	r := []rune(s)
	for i := 0; i < len(r); i += n {
		out = append(out, string(r[i:min(i+n, len(r))]))
	}
	return out
}
