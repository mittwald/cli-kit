package ai

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"time"
)

// Reasoning controls thinking time and recovery. Zero leaves the provider in control.
type Reasoning struct {
	Effort      string
	MaxDuration time.Duration
	DetectLoops bool
	Fallback    bool
}

// Client binds a provider to a model.
type Client struct{ Binding }

// Option customizes a client.
type Option func(*Config)

// WithPreset selects an endpoint by name.
func WithPreset(name string) Option { return func(c *Config) { c.Preset = name } }

// WithAPIKey supplies the provider credential.
func WithAPIKey(key string) Option { return func(c *Config) { c.APIKey = key } }

// WithModel sets the default model.
func WithModel(id string) Option { return func(c *Config) { c.Model = id } }

// WithBaseURL overrides the endpoint URL.
func WithBaseURL(url string) Option { return func(c *Config) { c.BaseURL = url } }

// WithConfig replaces all options so far.
func WithConfig(cfg Config) Option { return func(c *Config) { *c = cfg } }

// FromEnv reads generic LLM settings. Provider credentials are resolved
// after all options, so changing the endpoint cannot forward a preset's key.
func FromEnv(get func(string) string) Option {
	return func(c *Config) {
		c.Preset = get("LLM_PROVIDER")
		c.Model = get("LLM_MODEL")
		c.BaseURL = get("LLM_BASE_URL")
		c.APIKey = get("LLM_API_KEY")
		c.lookup = get
	}
}

func (c *Config) resolveCredentials() {
	get := c.lookup
	c.lookup = nil
	if get == nil || c.APIKey != "" || c.BaseURL != "" {
		return
	}
	if c.Preset == "" {
		if get("ANTHROPIC_API_KEY") != "" {
			c.Preset = "anthropic"
		} else {
			for _, p := range presets {
				if p.Local || p.BaseURL == "" {
					continue
				}
				for _, key := range p.KeyEnv {
					if v := get(key); v != "" {
						c.Preset, c.APIKey = p.Name, v
						return
					}
				}
			}
		}
	}
	if c.Preset == "anthropic" {
		c.APIKey = get("ANTHROPIC_API_KEY")
		c.BaseURL = get("ANTHROPIC_BASE_URL")
	} else if p, ok := LookupPreset(c.Preset); ok {
		for _, key := range p.KeyEnv {
			if v := get(key); v != "" {
				c.APIKey = v
				break
			}
		}
	}
}

// New builds a client from explicit settings. No environment is read implicitly.
func New(opts ...Option) (*Client, error) {
	var cfg Config
	for _, opt := range opts {
		opt(&cfg)
	}
	cfg.resolveCredentials()
	if cfg.Model == "" {
		return nil, errors.New("ai: missing model")
	}
	info := ModelInfo{ID: cfg.Model, Caps: Caps{JSONSchema: true, JSONMode: true}}
	var p Provider
	if cfg.Preset == "anthropic" {
		p = NewAnthropic(cfg)
		info.Caps = Caps{JSONSchema: true, Reasoning: true, Tools: true}
	} else {
		if cfg.Preset != "" {
			preset, ok := LookupPreset(cfg.Preset)
			if !ok {
				return nil, fmt.Errorf("ai: unknown preset %q", cfg.Preset)
			}
			cfg.Name = cmp.Or(cfg.Name, preset.Name)
			cfg.BaseURL = cmp.Or(cfg.BaseURL, preset.BaseURL)
			cfg.MaxTokensField = cmp.Or(cfg.MaxTokensField, preset.MaxTokensField)
			cfg.AuthStyle = cmp.Or(cfg.AuthStyle, preset.AuthStyle)
			if cfg.BaseURL == "" {
				return nil, errors.New("ai: preset requires a base URL")
			}
			info.Caps = Caps{JSONSchema: preset.JSONSchema, JSONMode: preset.JSONMode}
			if m, ok := preset.Model(cfg.Model); ok {
				info = m
			}
		}
		p = NewOpenAI(cfg)
	}
	return Bind(p, info), nil
}

// Bind wraps a provider, including a custom or test implementation.
func Bind(p Provider, model ModelInfo) *Client {
	return &Client{Binding{Provider: p, Model: model, reg: NewRegistry()}}
}

// Text sends a single user message.
func (c *Client) Text(ctx context.Context, prompt string) (string, error) {
	out, err := c.Complete(ctx, &Request{Messages: []Message{User(prompt)}})
	if err != nil {
		return "", err
	}
	return StripThinking(out.Text), nil
}

// JSON returns a validated result and usage across all correction attempts.
func JSON[T any](ctx context.Context, c *Client, r Request, validate ...func(*T) error) (T, Usage, error) {
	var out T
	u, err := CompleteJSON(ctx, c.binding(r.Model), r, &out, validate...)
	return out, u, err
}

func (c *Client) binding(model string) Binding {
	b := c.Binding
	if model != "" && model != b.Model.ID {
		m, ok := KnownModel(model)
		if !ok {
			m = ModelInfo{ID: model, Caps: b.Model.Caps}
		}
		b.Model = m
	}
	return b
}

// Name identifies the underlying provider.
func (c *Client) Name() string { return c.Provider.Name() }

// Complete returns the full response.
func (c *Client) Complete(ctx context.Context, r *Request) (*Response, error) {
	return c.Stream(ctx, r, nil)
}

// Stream delivers chunks synchronously. An error from on aborts the call.
func (c *Client) Stream(ctx context.Context, r *Request, on func(Chunk) error) (*Response, error) {
	if r == nil {
		return nil, errors.New("ai: nil request")
	}
	return c.binding(r.Model).run(ctx, *r, on)
}

var errReasoningBudget = errors.New("ai: reasoning time exhausted")

func (b Binding) run(ctx context.Context, req Request, on func(Chunk) error) (*Response, error) {
	effort := cmp.Or(req.Reasoning.Effort, req.ReasoningEffort, b.Model.Params.ReasoningEffort)
	attempts := []string{effort}
	if req.Reasoning.Fallback {
		order := b.Model.Efforts
		if len(order) == 0 {
			order = Efforts()
		}
		if i := slices.Index(order, effort); i >= 0 {
			attempts = append(attempts, order[i+1:]...)
		}
	}
	var total Usage
	for i, e := range attempts {
		r := req
		r.ReasoningEffort = e
		r.Reasoning.Effort = e
		b.Prepare(&r)
		delivered := false
		var callbackErr error
		fn := func(ch Chunk) error {
			if on != nil {
				delivered = true
				callbackErr = on(ch)
			}
			return callbackErr
		}
		out, err := b.attempt(ctx, &r, fn)
		if err == nil && out == nil {
			err = errors.New("ai: provider returned no response")
		}
		if out != nil {
			total.Add(out.Usage)
			out.Usage = total
		} else if total != (Usage{}) {
			// A later failure must not erase the cost of earlier attempts.
			out = &Response{Usage: total}
		}
		if callbackErr != nil {
			return out, callbackErr
		}
		if err == nil && out != nil && req.Reasoning.Fallback && out.Text == "" && len(out.ToolCalls) == 0 && out.Reasoning != "" {
			err = errReasoningBudget
		}
		var loop *ReasoningLoopDetectedError
		var le *Error
		recoverable := (errors.Is(err, errReasoningBudget) || errors.As(err, &loop) || errors.As(err, &le) && le.parameterRejection() && mentions(le.Message, "effort"))
		if i == len(attempts)-1 || delivered || ctx.Err() != nil || !recoverable {
			return out, err
		}
		emit(ctx, Event{Kind: "reasoning_fallback", Tag: r.Tag, Attempt: i + 1, Usage: total})
	}
	panic("unreachable")
}

func (b Binding) attempt(ctx context.Context, r *Request, on func(Chunk) error) (*Response, error) {
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	var detector *reasoningLoopDetector
	if r.Reasoning.DetectLoops {
		detector = newReasoningLoopDetector(func() { cancel(errReasoningBudget) }, r.Reasoning.MaxDuration)
	}
	var timer *time.Timer
	out, err := b.Provider.Stream(ctx, r, func(ch Chunk) error {
		if ch.Reasoning != "" {
			if timer == nil && r.Reasoning.MaxDuration > 0 {
				timer = time.AfterFunc(r.Reasoning.MaxDuration, func() { cancel(errReasoningBudget) })
			}
			if detector != nil {
				detector.onDelta(ch.Reasoning)
			}
		}
		if timer != nil && ch.Text != "" {
			timer.Stop()
		}
		return on(ch)
	})
	if timer != nil {
		timer.Stop()
	}
	if detector != nil && detector.Detected() {
		return out, detector.MakeError()
	}
	if cause := context.Cause(ctx); cause != nil {
		return out, cause
	}
	return out, err
}
