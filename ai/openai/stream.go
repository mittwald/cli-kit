// Package openai exposes the OpenAI Chat Completions wire format for callers
// that need control of partial replies and transport retries.
package openai

import (
	"encoding/json"
	"errors"
	"io"

	"github.com/mittwald/cli-kit/ai/internal/provider"
	"github.com/mittwald/cli-kit/ai/internal/sse"
)

// Message roles and finish reasons.
const (
	ChatMessageRoleAssistant                   = "assistant"
	ChatMessageRoleSystem                      = "system"
	ChatMessageRoleUser                        = "user"
	ChatMessageRoleTool                        = "tool"
	FinishReasonLength                         = "length"
	FinishReasonStop                           = "stop"
	FinishReasonNull                           = "null"
	ToolTypeFunction                           = "function"
	ChatCompletionResponseFormatTypeJSONSchema = "json_schema"
)

// ChatCompletionRequest preserves field order for request logging and byte budgeting.
type ChatCompletionRequest struct {
	Model             string                        `json:"model"`
	Messages          []ChatCompletionMessage       `json:"messages"`
	MaxTokens         int                           `json:"max_tokens,omitempty"`
	Temperature       float32                       `json:"temperature,omitempty"`
	TopP              float32                       `json:"top_p,omitempty"`
	Stream            bool                          `json:"stream,omitempty"`
	PresencePenalty   float32                       `json:"presence_penalty,omitempty"`
	ResponseFormat    *ChatCompletionResponseFormat `json:"response_format,omitempty"`
	Tools             []Tool                        `json:"tools,omitempty"`
	StreamOptions     *StreamOptions                `json:"stream_options,omitempty"`
	ParallelToolCalls any                           `json:"parallel_tool_calls,omitempty"`
	ReasoningEffort   string                        `json:"reasoning_effort,omitempty"`
}

// ChatCompletionMessage is a text or tool history entry.
type ChatCompletionMessage struct {
	Role       string     `json:"role"`
	Content    string     `json:"content"`
	Name       string     `json:"name,omitempty"`
	ToolCallID string     `json:"tool_call_id,omitempty"`
	ToolCalls  []ToolCall `json:"tool_calls,omitempty"`
}

// StreamOptions requests final token counts.
type StreamOptions struct {
	IncludeUsage bool `json:"include_usage"`
}

// ChatCompletionResponseFormat selects an output mode.
type ChatCompletionResponseFormat struct {
	Type       string                                  `json:"type"`
	JSONSchema *ChatCompletionResponseFormatJSONSchema `json:"json_schema,omitempty"`
}

// ChatCompletionResponseFormatJSONSchema names the output schema.
type ChatCompletionResponseFormatJSONSchema struct {
	Name   string          `json:"name"`
	Schema json.RawMessage `json:"schema"`
	Strict bool            `json:"strict"`
}

// Tool advertises a callable function.
type Tool struct {
	Type     string              `json:"type"`
	Function *FunctionDefinition `json:"function"`
}

// FunctionDefinition describes arguments using JSON Schema.
type FunctionDefinition struct {
	Name        string          `json:"name"`
	Description string          `json:"description,omitempty"`
	Parameters  json.RawMessage `json:"parameters,omitempty"`
}

// FunctionCall may contain only part of the arguments while streaming.
type FunctionCall struct {
	Name      string `json:"name"`
	Arguments string `json:"arguments"`
}

// ToolCall identifies an invocation or a streamed fragment of one.
type ToolCall struct {
	Index    *int         `json:"index,omitempty"`
	ID       string       `json:"id"`
	Type     string       `json:"type"`
	Function FunctionCall `json:"function"`
}

// Event carries one streamed chat update.
type Event struct {
	Model   string `json:"model"`
	Choices []struct {
		Index int `json:"index"`
		Delta struct {
			ToolCalls        []ToolCall `json:"tool_calls"`
			Content          string     `json:"content"`
			Refusal          string     `json:"refusal"`
			ReasoningContent string     `json:"reasoning_content"`
			Reasoning        string     `json:"reasoning"`
		} `json:"delta"`
		FinishReason string `json:"finish_reason"`
	} `json:"choices"`
	Usage *Usage      `json:"usage"`
	Error *eventError `json:"error"`
}

type eventError = struct {
	Message string `json:"message"`
}

// Usage carries provider token counts.
type Usage struct {
	TotalTokens         int `json:"total_tokens"`
	PromptTokens        int `json:"prompt_tokens"`
	CompletionTokens    int `json:"completion_tokens"`
	PromptTokensDetails struct {
		CachedTokens int `json:"cached_tokens"`
	} `json:"prompt_tokens_details"`
	CompletionTokensDetails struct {
		ReasoningTokens int `json:"reasoning_tokens"`
	} `json:"completion_tokens_details"`
}

// ErrRefusal reports a model refusal. The event retains the original text.
var ErrRefusal = errors.New("openai: model declined to answer (refusal)")

// StreamError keeps the provider message available for inspection without
// exposing potentially sensitive content in logs.
type StreamError struct{ Message string }

func (*StreamError) Error() string { return "openai: provider stream failed" }

// Stream reads a bounded sequence of chat events. Close releases the body.
type Stream struct {
	body        io.ReadCloser
	sc          *sse.Scanner
	done        bool
	finished    bool // choice zero has a finish reason, usage can still follow
	expectUsage bool
}

// NewStream takes ownership of an SSE response body.
func NewStream(body io.ReadCloser) *Stream {
	return &Stream{body: body, sc: sse.NewScanner(body)}
}

// NewStreamWithUsage takes ownership of a single-choice SSE response
// requested with include_usage. After the choice finishes, a truncated
// chat chunk header can only affect the expected usage trailer.
func NewStreamWithUsage(body io.ReadCloser) *Stream {
	s := NewStream(body)
	s.expectUsage = true
	return s
}

// Close releases the response.
func (s *Stream) Close() error { return s.body.Close() }

// Recv reads the next delta or returns io.EOF after the last event.
func (s *Stream) Recv() (Event, error) {
	for !s.done && s.sc.Scan() {
		data, ok := s.sc.Data()
		if !ok {
			if msg, ok := s.sc.BareError(); ok {
				s.done = true
				return Event{}, &StreamError{Message: msg}
			}
			continue
		}
		if data == "" || data == ": keep-alive" || data == ": keepalive" {
			continue
		}
		if data == "[DONE]" {
			s.done = true
			break
		}
		// Decode flexible provider errors without changing Event's public
		// string message or how callers unmarshal their own embedded events.
		var wire struct {
			Event
			Error *provider.ErrorFields `json:"error"`
		}
		if err := s.sc.Decode(data, &wire); err != nil {
			if s.finished && s.sc.TruncatedTrailer(data, s.expectUsage) {
				s.done = true
				break
			}
			return wire.Event, err
		}
		ev := wire.Event
		if wire.Error != nil {
			ev.Error = &eventError{Message: wire.Error.Diagnostic()}
			return ev, &StreamError{Message: ev.Error.Message}
		}
		for _, ch := range ev.Choices {
			if ch.Index != 0 {
				s.expectUsage = false
				continue
			}
			if ch.Delta.Refusal != "" {
				return ev, ErrRefusal
			}
			if ch.FinishReason != "" {
				s.finished = true
			}
		}
		return ev, nil
	}
	// A read error accompanying [DONE] or a truncated trailer
	// does not invalidate a completed response.
	if err := s.sc.Err(); !s.done && err != nil {
		return Event{}, err
	}
	return Event{}, io.EOF
}
