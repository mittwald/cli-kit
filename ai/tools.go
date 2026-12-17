package ai

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/mittwald/cli-kit/ai/jsonx"
	"github.com/mittwald/cli-kit/ai/openai"
)

// Tool describes a function the model can request.
type Tool struct {
	Name        string          `json:"name"`
	Description string          `json:"description,omitempty"`
	Parameters  json.RawMessage `json:"parameters"`
}

// ToolCall contains an untrusted request for a function invocation.
type ToolCall struct {
	ID        string
	Name      string
	Arguments string
}
type wireCall = openai.ToolCall

func mergeCalls(out []ToolCall, parts []wireCall) []ToolCall {
	for i, p := range parts {
		if p.Index != nil {
			i = *p.Index
		} else if len(out) > 0 {
			i = len(out) - 1
			if p.ID != "" && out[i].ID != "" && p.ID != out[i].ID {
				i++
			}
		}
		if i < 0 || i > 1023 {
			continue
		}
		for len(out) <= i {
			out = append(out, ToolCall{})
		}
		c := &out[i]
		if p.ID != "" {
			c.ID = p.ID
		}
		c.Name += p.Function.Name
		c.Arguments += p.Function.Arguments
	}
	return out
}

func addCalls(msg map[string]any, m Message) {
	if m.Name != "" {
		msg["name"] = m.Name
	}
	if m.ToolCallID != "" {
		msg["tool_call_id"] = m.ToolCallID
	}
	if len(m.ToolCalls) == 0 {
		return
	}
	calls := make([]wireCall, len(m.ToolCalls))
	for i, c := range m.ToolCalls {
		w := &calls[i]
		w.ID = c.ID
		w.Type = "function"
		w.Function.Name = c.Name
		w.Function.Arguments = c.Arguments
	}
	msg["tool_calls"] = calls
}

func addTools(b map[string]any, r *Request) {
	if len(r.Tools) == 0 {
		return
	}
	var tools []any
	for _, t := range r.Tools {
		tools = append(tools, map[string]any{"type": "function", "function": t})
	}
	b["tools"] = tools
	b["parallel_tool_calls"] = r.ParallelToolCalls
}

// ErrRequestTooLarge means the request cannot fit without breaking its structure.
var ErrRequestTooLarge = errors.New("ai: request exceeds byte limit")

func marshalRequest(b map[string]any, msgs []map[string]any, limit int) ([]byte, error) {
	data, err := json.Marshal(b)
	if err != nil || limit <= 0 || len(data) <= limit {
		return data, err
	}
	// Only shorten text on the wire. Keep the original request, media,
	// tool-use IDs and structured arguments intact.
	type target struct {
		block map[string]any
		key   string
	}
	var text []openai.ChatCompletionMessage
	var targets []target
	add := func(role string, block map[string]any, key string) {
		if value, ok := block[key].(string); ok {
			text = append(text, openai.ChatCompletionMessage{Role: role, Content: value})
			targets = append(targets, target{block, key})
		}
	}
	system, _ := b["system"].([]map[string]any)
	for _, block := range system {
		add("system", block, "text")
	}
	for _, m := range msgs {
		role, _ := m["role"].(string)
		add(role, m, "content")
		blocks, _ := m["content"].([]map[string]any)
		for _, block := range blocks {
			switch block["type"] {
			case "text":
				add(role, block, "text")
			case "tool_result":
				// Anthropic carries tool results in a user message.
				add("tool", block, "content")
			}
		}
	}
	for len(data) > limit {
		i := trimNext(text, len(data)-limit)
		if i < 0 {
			return nil, fmt.Errorf("%w (%d > %d)", ErrRequestTooLarge, len(data), limit)
		}
		dst := targets[i]
		dst.block[dst.key] = text[i].Content
		data, err = json.Marshal(b)
		if err != nil {
			return nil, err
		}
	}
	return data, nil
}

// TrimOpenAIRequest shortens a copy of the message history to fit a serialized
// request budget, accounting for extra provider parameters. It returns the
// original and final byte counts. If the structure alone exceeds the budget,
// the final count remains above limit. A non-positive limit disables trimming.
func TrimOpenAIRequest(p openai.ChatCompletionRequest, extra map[string]any, limit int) (openai.ChatCompletionRequest, int, int, error) {
	data, err := p.Encode(extra)
	before := len(data)
	if err != nil || limit <= 0 || before <= limit {
		return p, before, before, err
	}
	p.Messages = slices.Clone(p.Messages)
	for len(data) > limit && trimNext(p.Messages, len(data)-limit) >= 0 {
		data, err = p.Encode(extra)
		if err != nil {
			return p, before, 0, err
		}
	}
	return p, before, len(data), nil
}

func trimNext(messages []openai.ChatCompletionMessage, excess int) int {
	latest := -1
	for i, m := range slices.Backward(messages) {
		if m.Role == "user" {
			latest = i
			break
		}
	}
	i, floor := requestTrimCandidate(messages, latest)
	if i < 0 {
		return -1
	}
	content := messages[i].Content
	target := max(floor, len(content)-max(excess+256, len(content)/4))
	shortened := compactRequestContent(content, target)
	if len(shortened) >= len(content) {
		shortened = RequestContentOmitted
	}
	messages[i].Content = shortened
	return i
}

// RequestContentOmitted marks text removed to fit the request budget.
const RequestContentOmitted = "[Content omitted to fit request byte limit.]"

func requestTrimCandidate(messages []openai.ChatCompletionMessage, latestUser int) (int, int) {
	bestIndex := -1
	bestPriority := 5
	bestReducible := 0
	bestMinimum := 0
	for i, msg := range messages {
		minimum := len(RequestContentOmitted)
		priority := 1
		switch {
		case msg.Role == "tool":
			priority = 0
		case msg.Role == "system":
			priority = 3
			minimum = 256
		case i == latestUser:
			priority = 2
			minimum = 256
		}
		content := msg.Content
		reducible := len(content) - minimum
		if reducible <= 0 {
			continue
		}
		if priority < bestPriority || priority == bestPriority && reducible > bestReducible {
			bestIndex = i
			bestPriority = priority
			bestReducible = reducible
			bestMinimum = minimum
		}
	}
	return bestIndex, bestMinimum
}

func compactRequestContent(content string, maxBytes int) string {
	if len(content) <= maxBytes {
		return content
	}
	if maxBytes <= len(RequestContentOmitted) {
		return RequestContentOmitted
	}
	remaining := maxBytes - len(RequestContentOmitted) - 2
	headBytes := remaining / 2
	tailBytes := remaining - headBytes
	head := utf8Prefix(content, headBytes)
	tail := utf8Suffix(content, tailBytes)
	return head + "\n" + RequestContentOmitted + "\n" + tail
}

func utf8Prefix(value string, maxBytes int) string {
	if maxBytes >= len(value) {
		return value
	}
	end := max(maxBytes, 0)
	for end > 0 && value[end]&0xc0 == 0x80 {
		end--
	}
	return value[:end]
}

func utf8Suffix(value string, maxBytes int) string {
	if maxBytes >= len(value) {
		return value
	}
	start := len(value) - max(maxBytes, 0)
	for start < len(value) && value[start]&0xc0 == 0x80 {
		start++
	}
	return value[start:]
}

// NormalizeToolCallArguments repairs an argument payload and treats empty arguments as an empty object.
func NormalizeToolCallArguments(arguments string) (string, bool) {
	// Models calling zero-parameter tools sometimes send empty arguments.
	// Normalize to an empty object instead of dropping the call, which would
	// also drop its paired tool-result message from the history.
	if strings.TrimSpace(arguments) == "" {
		return "{}", true
	}
	var raw json.RawMessage
	if err := jsonx.LenientUnmarshal(arguments, &raw); err != nil {
		return "", false
	}
	// Keep deterministic key ordering without rounding identifiers or
	// changing the spelling of decimal numbers in the recovered payload.
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var args any
	if err := dec.Decode(&args); err != nil {
		return "", false
	}
	normalized, err := json.Marshal(args)
	if err != nil {
		return "", false
	}
	return string(normalized), true
}
