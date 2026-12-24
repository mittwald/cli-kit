package ai

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	events "github.com/mittwald/cli-kit/ai/internal/sse"
)

// NewAnthropic builds a native Messages API endpoint.
func NewAnthropic(cfg Config) *Endpoint {
	cfg.Name = cmp.Or(cfg.Name, "anthropic")
	cfg.BaseURL = strings.TrimSuffix(strings.TrimRight(cmp.Or(cfg.BaseURL, "https://api.anthropic.com"), "/"), "/v1") + "/v1"
	cfg.AuthStyle = "none"
	c := NewOpenAI(cfg)
	c.anthropic = true
	return c
}

func (c *Endpoint) claude(ctx context.Context, r *Request, on func(Chunk) error) (*Response, error) {
	if r.Probe && r.JSONMode {
		return nil, &Error{Provider: c.Name(), Unsupported: true, Internal: true, Message: "JSON object mode is unavailable"}
	}
	if err := ValidateMessages(r.Messages); err != nil {
		return nil, err
	}
	var messages []map[string]any
	for _, m := range r.Messages {
		role := m.Role
		var blocks []map[string]any
		if role == "tool" {
			role = "user"
			blocks = append(blocks, map[string]any{"type": "tool_result", "tool_use_id": m.ToolCallID, "content": m.Content})
		} else {
			for _, p := range m.AllParts() {
				switch p.Type {
				case PartText:
					blocks = append(blocks, map[string]any{"type": "text", "text": p.Text})
				case PartPDF, PartImage:
					kind := "image"
					if p.Type == PartPDF {
						kind = "document"
						p.MediaType = MediaPDF
					}
					block := map[string]any{"type": kind, "source": map[string]string{"type": "base64", "media_type": p.MediaType, "data": p.Base64()}}
					if p.Filename != "" {
						block["title"] = p.Filename
					}
					blocks = append(blocks, block)
				default:
					return nil, errors.New("ai: unsupported Anthropic media type")
				}
			}
			for _, t := range m.ToolCalls {
				blocks = append(blocks, map[string]any{"type": "tool_use", "id": t.ID, "name": t.Name, "input": json.RawMessage(t.Arguments)})
			}
		}
		messages = append(messages, map[string]any{"role": role, "content": blocks})
	}
	b := map[string]any{"model": r.Model, "max_tokens": cmp.Or(r.MaxTokens, 16000), "messages": messages, "stream": true}
	if r.Temperature != nil {
		b["temperature"] = *r.Temperature
	}
	if r.System != "" {
		b["system"] = []map[string]any{{"type": "text", "text": r.System, "cache_control": map[string]string{"type": "ephemeral"}}}
	}
	var tools []any
	for _, t := range r.Tools {
		tools = append(tools, map[string]any{"name": t.Name, "description": t.Description, "input_schema": t.Parameters})
	}
	if len(tools) > 0 {
		b["tools"] = tools
		b["tool_choice"] = map[string]any{"type": "auto", "disable_parallel_tool_use": !r.ParallelToolCalls}
	}
	output := map[string]any{}
	if r.ReasoningEffort != "" {
		output["effort"] = r.ReasoningEffort
	}
	if r.Schema != nil {
		var schema map[string]any
		if err := json.Unmarshal(r.Schema.JSON, &schema); err != nil {
			return nil, err
		}
		output["format"] = map[string]any{"type": "json_schema", "schema": strictSchema(schema)}
	}
	if len(output) > 0 {
		b["output_config"] = output
	}
	if c.fallbacks(r.Model) {
		b["fallbacks"] = "default"
	}
	body, err := marshalRequest(b, messages, r.MaxRequestBytes)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.endpoint("/messages"), bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	c.headers(req)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "text/event-stream")
	if c.fallbacks(r.Model) {
		req.Header.Add("anthropic-beta", "server-side-fallback-2026-07-01")
	}
	res, err := c.send(req)
	if err != nil {
		return nil, &streamError{err: err}
	}
	defer res.Body.Close()
	if res.StatusCode/100 != 2 {
		return nil, c.httpError(res)
	}
	idle := time.AfterFunc(c.cfg.IdleTimeout, cancel)
	defer idle.Stop()
	sc := events.NewScanner(res.Body)
	out := Response{Model: r.Model, RequestBytes: len(body)}
	var text, thinking strings.Builder
	started := false
	for sc.Scan() {
		idle.Reset(c.cfg.IdleTimeout)
		data, ok := strings.CutPrefix(sc.Text(), "data:")
		if !ok {
			if msg, ok := sc.BareError(); ok {
				return nil, &Error{Provider: c.Name(), Message: msg}
			}
			continue
		}
		var e struct {
			Type    string
			Message struct {
				Model string
				Usage struct {
					Input int `json:"input_tokens"`
					Read  int `json:"cache_read_input_tokens"`
					Write int `json:"cache_creation_input_tokens"`
				}
			}
			Block struct{ Type, ID, Name string } `json:"content_block"`
			Delta struct {
				Text, Thinking string
				Input          string `json:"partial_json"`
				Stop           string `json:"stop_reason"`
			}
			Usage struct {
				Output  int `json:"output_tokens"`
				Details struct {
					Thinking int `json:"thinking_tokens"`
				} `json:"output_tokens_details"`
			}
			Error struct{ Message string }
		}
		if err := sc.Decode(data, &e); err != nil {
			if errors.Is(err, io.ErrUnexpectedEOF) || errors.Is(err, sc.Err()) {
				return nil, &streamError{err: err, started: started}
			}
			return nil, err
		}
		switch e.Type {
		case "error":
			return nil, &Error{Provider: c.Name(), Message: e.Error.Message}
		case "message_start":
			u := e.Message.Usage
			out.Model = e.Message.Model
			out.Usage = Usage{InputTokens: u.Input + u.Read + u.Write, CachedInputTokens: u.Read, Calls: 1}
		case "content_block_start":
			if e.Block.Type == "tool_use" {
				started = true
				out.ToolCalls = append(out.ToolCalls, ToolCall{ID: e.Block.ID, Name: e.Block.Name})
			}
		case "content_block_delta":
			started = true
			if e.Delta.Input != "" && len(out.ToolCalls) > 0 {
				out.ToolCalls[len(out.ToolCalls)-1].Arguments += e.Delta.Input
			}
			text.WriteString(e.Delta.Text)
			thinking.WriteString(e.Delta.Thinking)
			if on != nil && (e.Delta.Text != "" || e.Delta.Thinking != "") {
				if err := on(Chunk{Text: e.Delta.Text, Reasoning: e.Delta.Thinking}); err != nil {
					return nil, &callbackError{err}
				}
			}
		case "message_delta":
			out.Finish = e.Delta.Stop
			out.Usage.OutputTokens = e.Usage.Output
			out.Usage.ReasoningTokens = e.Usage.Details.Thinking
		case "message_stop":
			if out.Finish == "refusal" {
				return nil, c.refusal()
			}
			if out.Finish == "" {
				return nil, errors.New("ai: missing finish reason")
			}
			out.Text = strings.TrimSpace(text.String())
			out.Reasoning = strings.TrimSpace(thinking.String())
			return &out, nil
		}
	}
	if err := sc.Err(); err != nil {
		return nil, &streamError{err: err, started: started}
	}
	return nil, &streamError{err: errors.New("ai: stream ended before the reply was complete"), started: started}
}

// fallbacks reports whether to request server-side refusal fallbacks: on
// the first-party API for the models that accept the "default" form.
func (c *Endpoint) fallbacks(model string) bool {
	if c.cfg.NoFallbacks || (c.cfg.BaseURL != "" && c.cfg.BaseURL != "https://api.anthropic.com/v1") {
		return false
	}
	for _, prefix := range []string{"claude-opus-5", "claude-sonnet-5-5", "claude-fable-5"} {
		if strings.HasPrefix(model, prefix) {
			return true
		}
	}
	return false
}

// strictSchema adapts a JSON schema to structured outputs: every object
// without its own additionalProperties gets additionalProperties:false, and length/count constraints the
// grammar compiler does not support are dropped (the caller's validator
// checks those).
func strictSchema(v map[string]any) map[string]any {
	out := map[string]any{}
	for k, val := range v {
		switch k {
		case "minItems", "maxItems", "minLength", "maxLength", "pattern", "format", "minimum", "maximum":
			continue
		case "enum", "const", "default", "examples":
			// literal values, not schemas
			out[k] = val
			continue
		case "properties", "$defs", "definitions", "patternProperties":
			// maps of name to schema: the names are not keywords
			if m, ok := val.(map[string]any); ok {
				named := map[string]any{}
				for name, sub := range m {
					named[name] = strictValue(sub)
				}
				out[k] = named
				continue
			}
		}
		out[k] = strictValue(val)
	}
	if _, set := out["additionalProperties"]; !set && out["type"] == "object" {
		// a schema that sets it (a dictionary) keeps its meaning; should
		// the API reject that, the call falls back to the prompt
		out["additionalProperties"] = false
	}
	return out
}

// strictValue adapts a schema-bearing value: a nested schema, or a list of
// them (anyOf, oneOf, allOf, prefixItems).
func strictValue(val any) any {
	switch x := val.(type) {
	case map[string]any:
		return strictSchema(x)
	case []any:
		items := make([]any, len(x))
		for i, item := range x {
			items[i] = strictValue(item)
		}
		return items
	}
	return val
}

// anthropicModels follows cursor pagination under the caller's context.
func (c *Endpoint) anthropicModels(ctx context.Context) ([]ModelInfo, error) {
	var models []ModelInfo
	seen := map[string]bool{}
	path := "/models"
	for {
		var page struct {
			HasMore bool   `json:"has_more"`
			LastID  string `json:"last_id"`
			Data    []struct {
				ID     string `json:"id"`
				Input  int    `json:"max_input_tokens"`
				Output int    `json:"max_tokens"`
			} `json:"data"`
		}
		if err := c.DoJSON(ctx, http.MethodGet, path, "", nil, &page); err != nil {
			return nil, err
		}
		for _, m := range page.Data {
			models = append(models, ModelInfo{ID: m.ID, Context: m.Input, MaxOutput: m.Output, Caps: Caps{JSONSchema: true, Reasoning: true, Tools: true}})
		}
		if !page.HasMore {
			return models, nil
		}
		if page.LastID == "" || seen[page.LastID] {
			return nil, errors.New("ai: invalid model listing cursor")
		}
		seen[page.LastID] = true
		path = "/models?after_id=" + url.QueryEscape(page.LastID)
	}
}
