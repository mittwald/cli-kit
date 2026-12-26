package ai

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"mime"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/mittwald/cli-kit/ai/internal/provider"
	events "github.com/mittwald/cli-kit/ai/internal/sse"
	"github.com/mittwald/cli-kit/ai/openai"
)

// DefaultBaseURL is OpenAI's own API.
const DefaultBaseURL = "https://api.openai.com/v1"

// Config configures one endpoint. OpenAI-compatible services and native Anthropic share HTTP and retry settings.
type Config struct {
	lookup       func(string) string
	Preset       string
	Model        string
	Quota        *Quota
	NoFallbacks  bool
	NonStreaming bool
	MaxRetries   int

	// Name is the provider's name in errors and logs.
	Name string
	// BaseURL is the API root. NewOpenAI uses DefaultBaseURL when empty.
	// Callers requiring an explicit destination should validate it first.
	BaseURL string
	APIKey  string
	// AuthStyle is "bearer" (default), "api-key" (Azure) or "none".
	AuthStyle string
	// APIVersion is sent as ?api-version= (Azure).
	APIVersion string
	Headers    map[string]string
	// Extra is merged into every request body.
	Extra map[string]any
	// MaxTokensField is "max_tokens" or "max_completion_tokens" (default
	// for api.openai.com, which wants it for reasoning models; others
	// default to "max_tokens").
	MaxTokensField string
	// NoStreamUsage omits stream_options for servers that reject it.
	NoStreamUsage bool
	// Timeout bounds one attempt of a request (default 2 minutes).
	Timeout time.Duration
	// IdleTimeout aborts a stream that sends nothing for this long
	// (default 1 minute).
	IdleTimeout time.Duration
	HTTPClient  *http.Client
	Retrier     *Retrier
}

// Endpoint is an OpenAI-compatible provider.
type Endpoint struct {
	anthropic bool
	rejected  sync.Map

	cfg Config
	hc  *http.Client
}

// NewOpenAI returns a client for cfg.
func NewOpenAI(cfg Config) *Endpoint {
	if cfg.AuthStyle == "" {
		cfg.AuthStyle = "bearer"
	}
	if cfg.Name == "" {
		cfg.Name = "openai"
	}
	if cfg.BaseURL == "" {
		cfg.BaseURL = DefaultBaseURL
	}
	cfg.BaseURL = strings.TrimRight(cfg.BaseURL, "/")
	if cfg.MaxTokensField == "" {
		cfg.MaxTokensField = "max_tokens"
		if strings.Contains(cfg.BaseURL, "api.openai.com") {
			cfg.MaxTokensField = "max_completion_tokens"
		}
	}
	if cfg.Timeout <= 0 {
		cfg.Timeout = 2 * time.Minute
	}
	if cfg.IdleTimeout <= 0 {
		cfg.IdleTimeout = time.Minute
	}
	if cfg.Retrier == nil {
		cfg.Retrier = DefaultRetrier()
		if cfg.MaxRetries > 0 {
			cfg.Retrier.MaxRetries = cfg.MaxRetries
		}
	}
	hc := cfg.HTTPClient
	if hc == nil {
		hc = &http.Client{Transport: &http.Transport{
			Proxy:                 http.ProxyFromEnvironment,
			ResponseHeaderTimeout: 2 * time.Minute,
			IdleConnTimeout:       90 * time.Second,
			MaxIdleConnsPerHost:   16,
		}}
	}
	if cfg.HTTPClient != nil && cfg.HTTPClient.CheckRedirect != nil {
		return &Endpoint{cfg: cfg, hc: hc}
	}
	client := *hc
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return &Endpoint{cfg: cfg, hc: &client}
}

// Name returns the configured provider name.
func (c *Endpoint) Name() string { return c.cfg.Name }

// Complete returns the full reply. It streams under the hood, which keeps
// long generations clear of proxy and server timeouts.
func (c *Endpoint) Complete(ctx context.Context, req *Request) (*Response, error) {
	return c.Stream(ctx, req, nil)
}

// Stream sends the request and calls on for every chunk. Each attempt has
// the client's timeout; waiting out a rate limit between attempts does not
// count against it.
func (c *Endpoint) Stream(ctx context.Context, req *Request, on func(Chunk) error) (*Response, error) {
	if req == nil {
		return nil, errors.New("ai: nil request")
	}
	if err := ValidateMessages(req.Messages); err != nil {
		return nil, err
	}
	rt := c.cfg.Retrier
	r := *req
	r.Extra = maps.Clone(c.cfg.Extra)
	if r.Extra == nil {
		r.Extra = maps.Clone(req.Extra)
	} else {
		maps.Copy(r.Extra, req.Extra)
	}
	if req.Reasoning.Effort != "" {
		r.ReasoningEffort = req.Reasoning.Effort
	}
	if !r.Probe {
		c.applyRejections(&r)
	}
	retries, limited := 0, 0 // failures retried, rate limits waited out
	var waited time.Duration
	for {
		resp, err := c.attempt(ctx, &r, on)
		if err == nil {
			return resp, nil
		}
		if cb, ok := errors.AsType[*callbackError](err); ok {
			return nil, cb.err // the caller aborted: never retried
		}
		if le, ok := errors.AsType[*Error](err); ok {
			// a server that rejects reasoning_effort gets the request without it
			if !r.Reasoning.Fallback && !r.Probe && le.parameterRejection() && c.reject(&r, le.Message) {
				emit(ctx, Event{Kind: "reasoning_fallback", Tag: req.Tag})

				continue
			}
			if le.Status == http.StatusTooManyRequests {
				wait := rt.RateLimitBackoff(limited, le)
				if !rt.KeepWaiting(limited, waited, wait) {
					if waited > 0 {
						return nil, fmt.Errorf("%w (still rate limited after waiting %s)", err, waited.Round(time.Second))
					}
					return nil, err
				}
				limited++
				waited += wait
				if werr := WaitRateLimit(ctx, RateLimit{Provider: c.cfg.Name, Wait: wait}); werr != nil {
					return nil, fmt.Errorf("%w (while waiting to retry after: %w)", werr, err)
				}
				continue
			}
			if Retryable(le.Status) && retries < rt.MaxRetries {
				wait := rt.Backoff(retries, le.Response())
				emit(ctx, Event{Kind: "retry", Tag: req.Tag, Attempt: retries + 1, Wait: wait})
				if werr := Wait(ctx, wait); werr != nil {
					return nil, fmt.Errorf("%w (while waiting to retry after: %w)", werr, err)
				}
				retries++
				continue
			}
		}
		var se *streamError
		if errors.As(err, &se) && !se.started && retries < rt.MaxRetries && ctx.Err() == nil {
			// the connection failed before any output: safe to retry
			wait := rt.Backoff(retries, nil)
			emit(ctx, Event{Kind: "retry", Tag: req.Tag, Attempt: retries + 1, Wait: wait})
			if werr := Wait(ctx, wait); werr != nil {
				return nil, fmt.Errorf("%w (while waiting to retry after: %w)", werr, err)
			}
			retries++
			continue
		}
		return resp, err
	}
}

func (c *Endpoint) attempt(ctx context.Context, req *Request, on func(Chunk) error) (*Response, error) {
	ctx, cancel := context.WithTimeout(ctx, c.cfg.Timeout)
	defer cancel()
	if c.anthropic {
		return c.claude(ctx, req, on)
	}
	return c.streamOnce(ctx, req, on)
}

// callbackError carries an error returned by the caller's chunk callback,
// which aborts the request without a retry.
type callbackError struct{ err error }

func (e *callbackError) Error() string { return e.err.Error() }
func (e *callbackError) Unwrap() error { return e.err }

// streamError is a transport failure; started tells whether any chunk had
// already been delivered (then a retry would duplicate output).
type streamError struct {
	err     error
	started bool
}

func (e *streamError) Error() string { return e.err.Error() }
func (e *streamError) Unwrap() error { return e.err }

func (c *Endpoint) streamOnce(ctx context.Context, req *Request, on func(Chunk) error) (*Response, error) {
	body, err := c.body(req)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	hreq, err := http.NewRequestWithContext(ctx, http.MethodPost, c.endpoint("/chat/completions"), bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	c.headers(hreq)
	hreq.Header.Set("Content-Type", "application/json")
	if c.cfg.NonStreaming {
		hreq.Header.Set("Accept", "application/json")
	} else {
		hreq.Header.Set("Accept", "text/event-stream")
	}
	hresp, err := c.send(hreq)
	if err != nil {
		return nil, &streamError{err: fmt.Errorf("%s: %w", c.cfg.Name, err)}
	}
	defer hresp.Body.Close()
	if hresp.StatusCode/100 != 2 {
		return nil, c.chatHTTPError(hresp, req.ReasoningEffort, req.Extra)
	}
	mt, _, _ := mime.ParseMediaType(hresp.Header.Get("Content-Type"))
	if mt == "application/json" || c.cfg.NonStreaming {
		// the server ignored stream:true
		resp, err := c.decodeWhole(hresp.Body, on)
		if resp != nil {
			resp.RequestBytes = len(body)
		}
		return resp, err
	}

	idle := time.AfterFunc(c.cfg.IdleTimeout, func() {
		cancel(fmt.Errorf("%s: no data for %s", c.cfg.Name, c.cfg.IdleTimeout))
	})
	defer idle.Stop()

	var (
		out     Response
		text    strings.Builder
		reason  strings.Builder
		split   thinkSplitter
		started bool
		done    bool // received [DONE] or lost only the trailer
	)
	emit := func(ch Chunk) error {
		if ch.Text == "" && ch.Reasoning == "" {
			return nil
		}
		started = true
		text.WriteString(ch.Text)
		reason.WriteString(ch.Reasoning)
		if on != nil {
			if err := on(ch); err != nil {
				return &callbackError{err}
			}
		}
		return nil
	}
	// Keep received fragments available for diagnostics, always alongside
	// an error. A partial reply must never be treated as a finished batch.
	failed := func(err error) (*Response, error) {
		se := &streamError{err: err, started: started}
		if !started {
			return nil, se
		}
		t, tr := split.flush()
		out.Text = text.String() + t
		out.Reasoning = reason.String() + tr
		out.RequestBytes = len(body)
		out.Usage.Calls = 1
		return &out, se
	}
	expectUsage := singleChoiceUsage(!c.cfg.NoStreamUsage, req.Extra)
	sc := events.NewScanner(hresp.Body)
	for sc.Scan() {
		idle.Reset(c.cfg.IdleTimeout)
		data, ok := sc.Data()
		if !ok {
			if msg, ok := sc.BareError(); ok {
				return nil, &Error{Provider: c.Name(), Message: msg, Unsupported: unsupported(msg)}
			}
			continue // comments (": keep-alive"), event: lines, blank separators
		}
		if data == "" || data == ": keep-alive" || data == ": keepalive" {
			continue
		}
		if data == "[DONE]" {
			done = true
			break
		}
		var ev chunkEvent
		if err := sc.Decode(data, &ev); err != nil {
			if out.Finish != "" && sc.TruncatedTrailer(data, expectUsage) {
				done = true
				break
			}
			return failed(fmt.Errorf("%s: reading stream event: %w", c.cfg.Name, err))
		}
		if ev.Error != nil {
			msg := ev.Error.Diagnostic()
			return nil, &Error{Provider: c.cfg.Name, Message: msg, Unsupported: unsupported(msg)}
		}
		if ev.Model != "" {
			out.Model = ev.Model
		}
		if ev.Usage != nil {
			out.Usage = toUsage(ev.Usage)
		}
		for _, ch := range ev.Choices {
			if ch.Index != 0 {
				expectUsage = false
				continue
			}
			if ch.Delta.Refusal != "" {
				return nil, c.refusal()
			}
			if ch.FinishReason != "" {
				out.Finish = ch.FinishReason
			}
			out.ToolCalls = mergeCalls(out.ToolCalls, ch.Delta.ToolCalls)
			if len(ch.Delta.ToolCalls) > 0 || ch.Delta.Content != "" {
				started = true
			}
			r := ch.Delta.ReasoningContent + ch.Delta.Reasoning
			t, tr := split.feed(ch.Delta.Content)
			if err := emit(Chunk{Text: t, Reasoning: r + tr}); err != nil {
				return nil, err
			}
		}
	}
	if err := sc.Err(); !done && err != nil {
		if cause := context.Cause(ctx); cause != nil && !errors.Is(cause, context.Canceled) {
			err = cause
		}
		return failed(fmt.Errorf("%s: stream: %w", c.cfg.Name, err))
	}
	if ctx.Err() != nil {
		return failed(context.Cause(ctx))
	}
	if !done && out.Finish == "" {
		return failed(fmt.Errorf("%s: stream ended before the reply was complete", c.cfg.Name))
	}
	t, tr := split.flush()
	if err := emit(Chunk{Text: t, Reasoning: tr}); err != nil {
		return nil, err
	}
	out.RequestBytes = len(body)
	out.Text = strings.TrimSpace(text.String())
	out.Reasoning = strings.TrimSpace(reason.String())
	out.Usage.Calls = 1
	if out.Model == "" {
		out.Model = req.Model
	}
	return &out, nil
}

func (c *Endpoint) decodeWhole(r io.Reader, on func(Chunk) error) (*Response, error) {
	var whole struct {
		provider.ErrorFields
		Model   string `json:"model"`
		Choices []struct {
			Message struct {
				ToolCalls        []wireCall `json:"tool_calls"`
				Content          string     `json:"content"`
				Refusal          string     `json:"refusal"`
				ReasoningContent string     `json:"reasoning_content"`
				Reasoning        string     `json:"reasoning"`
			} `json:"message"`
			FinishReason string `json:"finish_reason"`
		} `json:"choices"`
		Usage *usage `json:"usage"`
	}
	if err := json.NewDecoder(io.LimitReader(r, 64<<20)).Decode(&whole); err != nil {
		return nil, fmt.Errorf("%s: decode response: %w", c.cfg.Name, err)
	}
	if whole.Error != nil {
		msg := whole.Diagnostic()
		return nil, &Error{Provider: c.Name(), Message: msg, Unsupported: unsupported(msg)}
	}
	if len(whole.Choices) == 0 {
		return nil, &Error{Provider: c.cfg.Name, Message: "response has no choices", Internal: true}
	}
	ch := whole.Choices[0]
	if ch.Message.Refusal != "" {
		return nil, c.refusal()
	}
	var split thinkSplitter
	t, tr := split.feed(ch.Message.Content)
	t2, tr2 := split.flush()
	out := &Response{
		Text:      strings.TrimSpace(t + t2),
		Reasoning: strings.TrimSpace(ch.Message.ReasoningContent + ch.Message.Reasoning + tr + tr2),
		Finish:    ch.FinishReason,
		ToolCalls: mergeCalls(nil, ch.Message.ToolCalls),
		Model:     whole.Model,
	}
	if whole.Usage != nil {
		out.Usage = toUsage(whole.Usage)
	}
	out.Usage.Calls = 1
	if on != nil {
		if err := on(Chunk{Text: out.Text, Reasoning: out.Reasoning}); err != nil {
			return nil, &callbackError{err}
		}
	}
	return out, nil
}

func (c *Endpoint) body(req *Request) ([]byte, error) {
	msgs := make([]map[string]any, 0, len(req.Messages)+1)
	if req.System != "" {
		msgs = append(msgs, map[string]any{"role": "system", "content": req.System})
	}
	for i, m := range req.Messages {
		content, err := messageContent(m)
		if err != nil {
			return nil, fmt.Errorf("%s: message %d: %w", c.cfg.Name, i, err)
		}
		msg := map[string]any{"role": m.Role, "content": content}
		addCalls(msg, m)
		msgs = append(msgs, msg)
	}
	b := map[string]any{"model": req.Model, "messages": msgs, "stream": true}
	if c.cfg.NonStreaming {
		delete(b, "stream")
	} else if !c.cfg.NoStreamUsage {
		b["stream_options"] = map[string]any{"include_usage": true}
	}
	if req.MaxTokens > 0 {
		b[c.cfg.MaxTokensField] = req.MaxTokens
	}
	if req.Temperature != nil {
		b["temperature"] = *req.Temperature
	}
	if req.ReasoningEffort != "" {
		b["reasoning_effort"] = req.ReasoningEffort
	}
	switch {
	case req.Schema != nil:
		b["response_format"] = map[string]any{
			"type": "json_schema",
			"json_schema": map[string]any{
				"name":   schemaName(req.Schema.Name),
				"schema": req.Schema.JSON,
				// strict mode demands every property be required; our schemas
				// have optional fields, so validation happens on our side
				"strict": false,
			},
		}
	case req.JSONMode:
		b["response_format"] = map[string]any{"type": "json_object"}
	}
	addTools(b, req)
	maps.Copy(b, req.Extra)
	return marshalRequest(b, msgs, req.MaxRequestBytes)
}

// messageContent is a message's content on the wire: a plain string for a
// text-only message, else a list of typed parts (text, image_url with a
// data URL, file with a base64 PDF).
func messageContent(m Message) (any, error) {
	if len(m.Parts) == 0 {
		return m.Content, nil
	}
	parts := make([]map[string]any, 0, len(m.Parts)+1)
	for _, p := range m.AllParts() {
		if err := p.Validate(); err != nil {
			return nil, err
		}
		switch p.Type {
		case PartText:
			parts = append(parts, map[string]any{"type": "text", "text": p.Text})
		case PartImage:
			parts = append(parts, map[string]any{"type": "image_url", "image_url": map[string]any{"url": p.DataURL()}})
		case PartVideo:
			parts = append(parts, map[string]any{"type": "video_url", "video_url": map[string]string{"url": p.DataURL()}})
		case PartPDF:
			name := p.Filename
			if name == "" {
				name = "document.pdf"
			}
			parts = append(parts, map[string]any{"type": "file", "file": map[string]any{"filename": name, "file_data": p.DataURL()}})
		}
	}
	return parts, nil
}

var schemaNameRe = regexp.MustCompile(`[^a-zA-Z0-9_-]`)

func schemaName(n string) string {
	n = schemaNameRe.ReplaceAllString(n, "_")
	if n == "" {
		return "response"
	}
	return n
}

func (c *Endpoint) endpoint(path string) string {
	u := c.cfg.BaseURL + path
	if c.cfg.APIVersion != "" {
		sep := "?"
		if strings.Contains(u, "?") {
			sep = "&"
		}
		u += sep + "api-version=" + url.QueryEscape(c.cfg.APIVersion)
	}
	return u
}

func (c *Endpoint) headers(r *http.Request) {
	if c.anthropic {
		r.Header.Set("anthropic-version", "2023-06-01")
		r.Header.Set("x-api-key", c.cfg.APIKey)
	}
	switch c.cfg.AuthStyle {
	case "bearer":
		if c.cfg.APIKey != "" {
			r.Header.Set("Authorization", "Bearer "+c.cfg.APIKey)
		}
	case "api-key":
		r.Header.Set("api-key", c.cfg.APIKey)
	}
	for k, v := range c.cfg.Headers {
		r.Header.Set(k, v)
	}
}

func (e *Error) parameterRejection() bool {
	return e.Status == http.StatusBadRequest || e.Status == http.StatusUnprocessableEntity
}

func (c *Endpoint) httpError(resp *http.Response) error {
	return c.chatHTTPError(resp, "", nil)
}

func (c *Endpoint) chatHTTPError(resp *http.Response, effort string, extra map[string]any) error {
	// Extra fields override the typed payload on the wire.
	if override, ok := extra["reasoning_effort"]; ok {
		effort, _ = override.(string)
	}
	e := &Error{Provider: c.cfg.Name, Status: resp.StatusCode}
	if !e.parameterRejection() {
		effort = ""
	}
	e.Message = provider.ReadErrorMessage(resp.Body, effort)
	if e.parameterRejection() {
		e.Unsupported = unsupported(e.Message)
	}
	e.SetResponse(resp)
	return e
}

// Cache only a rejection of the output mode itself. A bad schema or a
// rejected keyword in one schema says nothing about the next request.
const outputModeName = `(?:response_format|json_schema|json_object|structured outputs?|output_config\.format|json mode)\b`

var outputModeRejection = regexp.MustCompile(`(?i)\b(?:` +
	outputModeName + `['"]?(?:\s+type\s+['"]?json_(?:schema|object)['"]?)?\s*:?\s*` +
	`(?:(?:is|are)\s+)?(?:unsupported|not supported|not available|not implemented|schema feature not supported)\b` +
	`|(?:does not support|doesn't support|unsupported|unknown (?:parameter|field)|unrecognized (?:parameter|field))[:\s]+['"]?` +
	outputModeName + `)`)

func unsupported(msg string) bool {
	if mentions(msg, "invalid schema", "invalid json schema", "invalid json_schema", "schema validation",
		"input_schema", "tools[", "tools.", "tool schema", "tool input", "unsupported keyword", "unsupported schema") {
		return false
	}
	return outputModeRejection.MatchString(msg)
}

func mentions(msg string, words ...string) bool {
	m := strings.ToLower(msg)
	for _, w := range words {
		if strings.Contains(m, w) {
			return true
		}
	}
	return false
}

// Models lists the endpoint's models (GET /models).
func (c *Endpoint) Models(ctx context.Context) ([]ModelInfo, error) {
	if c.anthropic {
		return c.anthropicModels(ctx)
	}
	var list struct {
		Data []struct {
			ID            string `json:"id"`
			ContextLength int    `json:"context_length"`
			MaxModelLen   int    `json:"max_model_len"` // vLLM
			TopProvider   struct {
				MaxCompletionTokens int `json:"max_completion_tokens"`
			} `json:"top_provider"`
			SupportedParameters []string `json:"supported_parameters"`
		} `json:"data"`
		Models []struct { // Ollama's native shape, returned by some proxies
			Name string `json:"name"`
		} `json:"models"`
	}
	if err := c.DoJSON(ctx, http.MethodGet, "/models", "", nil, &list); err != nil {
		return nil, fmt.Errorf("%s: decode models: %w", c.cfg.Name, err)
	}
	out := make([]ModelInfo, 0, len(list.Data))
	for _, m := range list.Data {
		info := ModelInfo{ID: m.ID, Context: cmp.Or(m.ContextLength, m.MaxModelLen), MaxOutput: m.TopProvider.MaxCompletionTokens}
		for _, p := range m.SupportedParameters {
			switch p {
			case "tools":
				info.Caps.Tools = true
			case "structured_outputs":
				info.Caps.JSONSchema = true
			case "response_format":
				info.Caps.JSONMode = true
			case "reasoning", "include_reasoning":
				info.Caps.Reasoning = true
			}
		}
		out = append(out, info)
	}
	for _, m := range list.Models {
		out = append(out, ModelInfo{ID: m.Name})
	}
	return out, nil
}

type chunkEvent struct {
	openai.Event
	Error *provider.ErrorFields `json:"error"`
}

type usage = openai.Usage

func toUsage(u *usage) Usage {
	return Usage{
		TotalTokens:       u.TotalTokens,
		InputTokens:       u.PromptTokens,
		OutputTokens:      u.CompletionTokens,
		CachedInputTokens: u.PromptTokensDetails.CachedTokens,
		ReasoningTokens:   u.CompletionTokensDetails.ReasoningTokens,
	}
}

// thinkSplitter routes <think>…</think> spans in streamed content to the
// reasoning channel, coping with tags split across chunks.
type thinkSplitter struct {
	inThink bool
	// seenText is set once answer text came; later tags are answer content
	seenText bool
	pending  string // a possible partial tag held back from the last chunk
}

const (
	openTag  = "<think>"
	closeTag = "</think>"
)

func (s *thinkSplitter) feed(in string) (text, reasoning string) {
	buf := s.pending + in
	s.pending = ""
	var t, r strings.Builder
	for buf != "" {
		if s.inThink {
			if i := strings.Index(buf, closeTag); i >= 0 {
				r.WriteString(buf[:i])
				buf = buf[i+len(closeTag):]
				s.inThink = false
				continue
			}
			// hold back a suffix that could be the start of the tag
			keep := partialSuffix(buf, closeTag)
			r.WriteString(buf[:len(buf)-keep])
			s.pending = buf[len(buf)-keep:]
			break
		}
		if s.seenText {
			t.WriteString(buf)
			break
		}
		// before any answer text, a think block may open
		trimmed := strings.TrimLeft(buf, " \t\r\n")
		if strings.HasPrefix(trimmed, openTag) {
			buf = trimmed[len(openTag):]
			s.inThink = true
			continue
		}
		if strings.HasPrefix(openTag, trimmed) {
			s.pending = buf // whitespace or a partial tag: wait for more
			break
		}
		s.seenText = true
		t.WriteString(buf)
		break
	}
	return t.String(), r.String()
}

func (s *thinkSplitter) flush() (text, reasoning string) {
	var t, r strings.Builder
	s.write(&t, &r, s.pending)
	s.pending = ""
	return t.String(), r.String()
}

func (s *thinkSplitter) write(t, r *strings.Builder, part string) {
	if s.inThink {
		r.WriteString(part)
	} else {
		t.WriteString(part)
	}
}

func partialSuffix(s, tag string) int {
	for n := min(len(tag)-1, len(s)); n > 0; n-- {
		if strings.HasSuffix(s, tag[:n]) {
			return n
		}
	}
	return 0
}

// OpenStream starts one raw streaming attempt without retries or fallbacks.
// The caller owns cancellation, idle timeouts and closing the returned stream.
func (c *Endpoint) OpenStream(ctx context.Context, payload openai.ChatCompletionRequest) (*openai.Stream, error) {
	return c.OpenStreamWith(ctx, payload, nil)
}

// OpenStreamWith merges per-call parameters over the endpoint's defaults.
func (c *Endpoint) OpenStreamWith(ctx context.Context, payload openai.ChatCompletionRequest, extra map[string]any) (*openai.Stream, error) {
	if c.anthropic {
		return nil, errors.New("ai: expected OpenAI compatible endpoint")
	}
	payload.Stream = true
	if len(c.cfg.Extra) > 0 {
		merged := maps.Clone(c.cfg.Extra)
		maps.Copy(merged, extra)
		extra = merged
	}
	data, err := payload.Encode(extra)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.endpoint("/chat/completions"), bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	c.headers(req)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "text/event-stream")
	res, err := c.send(req)
	if err != nil {
		return nil, err
	}
	if res.StatusCode/100 != 2 {
		defer res.Body.Close()
		return nil, c.chatHTTPError(res, payload.ReasoningEffort, extra)
	}
	if singleChoiceUsage(payload.StreamOptions != nil && payload.StreamOptions.IncludeUsage, extra) {
		return openai.NewStreamWithUsage(res.Body), nil
	}
	return openai.NewStream(res.Body), nil
}

// Extra parameters override request defaults. Require explicit trailer
// evidence if the effective options are unknown or request multiple choices.
func singleChoiceUsage(include bool, extra map[string]any) bool {
	if n, ok := extra["n"]; ok && n != 1 && n != float64(1) {
		return false
	}
	if options, ok := extra["stream_options"]; ok {
		fields, _ := options.(map[string]any)
		include, _ = fields["include_usage"].(bool)
	}
	return include
}
