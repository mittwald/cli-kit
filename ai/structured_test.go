package ai

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"
)

type structuredProvider struct {
	nameOnly
	calls  []Request
	answer func(context.Context, int, *Request) (*Response, error)
}

func (p *structuredProvider) Complete(ctx context.Context, req *Request) (*Response, error) {
	p.calls = append(p.calls, *req)
	return p.answer(ctx, len(p.calls)-1, req)
}

type structuredValue struct {
	Value int    `json:"value"`
	Note  string `json:"note"`
}

func (v *structuredValue) Validate() error {
	if v.Value <= 0 {
		return errors.New("value must be positive")
	}
	return nil
}

func structuredRequest() Request {
	return Request{Tag: "fixture", Messages: []Message{User("Return a positive value.")},
		Schema: &Schema{Name: "fixture", JSON: json.RawMessage(`{"type":"object","properties":{"value":{"type":"integer"}},"required":["value"]}`)}}
}

func TestJSONFourRepairRetries(t *testing.T) {
	replies := []string{"not JSON", `{"value":0,"note":"must not survive"}`, `{"value":"bad"}`, `{"value":0}`, `{"value":7}`}
	p := &structuredProvider{nameOnly: "fixture"}
	p.answer = func(_ context.Context, n int, _ *Request) (*Response, error) {
		return &Response{Text: replies[n], Usage: Usage{Calls: 1, InputTokens: 10, OutputTokens: 2}}, nil
	}
	b := Binding{Provider: p, Model: ModelInfo{ID: "model", Caps: Caps{JSONSchema: true}}}
	req := structuredRequest()
	var out structuredValue
	u, err := CompleteJSON(context.Background(), b, req, &out)
	if err != nil || out.Value != 7 || out.Note != "" || len(p.calls) != 5 || u.Calls != 5 || u.InputTokens != 50 || u.OutputTokens != 10 {
		t.Fatalf("out=%+v usage=%+v calls=%d err=%v", out, u, len(p.calls), err)
	}
	for i, c := range p.calls {
		if len(c.Messages) != 1+2*i {
			t.Fatalf("repair %d lost history: %+v", i, c.Messages)
		}
		if i > 0 && (c.Messages[len(c.Messages)-2].Role != "assistant" || c.Messages[len(c.Messages)-2].Content != replies[i-1] || c.Messages[len(c.Messages)-1].Role != "user") {
			t.Fatal("repair must include rejected answer and feedback")
		}
	}
	if !strings.Contains(p.calls[2].Messages[4].Content, "value must be positive") {
		t.Fatal("validation error missing from feedback")
	}
	if len(req.Messages) != 1 {
		t.Fatal("caller request mutated")
	}
}

func TestJSONExhaustionDoesNotReturnInvalidValue(t *testing.T) {
	p := &structuredProvider{nameOnly: "fixture"}
	p.answer = func(context.Context, int, *Request) (*Response, error) {
		return &Response{Text: `{"value":0,"note":"invalid"}`, Usage: Usage{Calls: 1}}, nil
	}
	out := structuredValue{Value: 9, Note: "original"}
	u, err := CompleteJSON(context.Background(), Binding{Provider: p}, structuredRequest(), &out)
	var parse *ParseError
	if !errors.As(err, &parse) || len(p.calls) != 5 || u.Calls != 5 || out.Value != 9 || out.Note != "original" {
		t.Fatalf("out=%+v usage=%+v calls=%d err=%v", out, u, len(p.calls), err)
	}
	if parse.Raw != `{"value":0,"note":"invalid"}` {
		t.Fatal("missing final rejected reply")
	}
}

func TestJSONLenientRepairDoesNotCallAgain(t *testing.T) {
	p := &structuredProvider{nameOnly: "fixture"}
	p.answer = func(context.Context, int, *Request) (*Response, error) {
		return &Response{Text: "```json\n{'value':7,}\n```", Usage: Usage{Calls: 1}}, nil
	}
	var out structuredValue
	_, err := CompleteJSON(context.Background(), Binding{Provider: p}, structuredRequest(), &out)
	if err != nil || out.Value != 7 || len(p.calls) != 1 {
		t.Fatalf("out=%+v calls=%d err=%v", out, len(p.calls), err)
	}
}

func TestJSONCancellationStopsRepair(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	p := &structuredProvider{nameOnly: "fixture"}
	p.answer = func(context.Context, int, *Request) (*Response, error) {
		cancel()
		return &Response{Text: "bad JSON", Usage: Usage{Calls: 1}}, nil
	}
	var out structuredValue
	_, err := CompleteJSON(ctx, Binding{Provider: p}, structuredRequest(), &out)
	if !errors.Is(err, context.Canceled) || len(p.calls) != 1 {
		t.Fatalf("calls=%d err=%v", len(p.calls), err)
	}
}

func TestJSONEmptyReplyKeepsAlternatingHistory(t *testing.T) {
	p := &structuredProvider{nameOnly: "fixture"}
	p.answer = func(_ context.Context, n int, _ *Request) (*Response, error) {
		if n == 0 {
			return &Response{}, nil
		}
		return &Response{Text: `{"value":1}`}, nil
	}
	var out structuredValue
	_, err := CompleteJSON(context.Background(), Binding{Provider: p}, structuredRequest(), &out)
	if err != nil || p.calls[1].Messages[1].Role != "assistant" || p.calls[1].Messages[1].Content != "[invalid response]" {
		t.Fatalf("calls=%+v err=%v", p.calls, err)
	}
}

func TestJSONModeFallbackPreservesRepairBudget(t *testing.T) {
	p := &structuredProvider{nameOnly: "fixture"}
	p.answer = func(_ context.Context, n int, req *Request) (*Response, error) {
		if n < 2 {
			return nil, &Error{Unsupported: true}
		}
		if req.Schema != nil || req.JSONMode {
			t.Fatal("plain fallback not used")
		}
		if n < 6 {
			return &Response{Text: "bad JSON", Usage: Usage{Calls: 1}}, nil
		}
		return &Response{Text: `{"value":1}`, Usage: Usage{Calls: 1}}, nil
	}
	var out structuredValue
	u, err := CompleteJSON(context.Background(), Binding{Provider: p, Model: ModelInfo{Caps: Caps{JSONSchema: true, JSONMode: true}}}, structuredRequest(), &out)
	if err != nil || len(p.calls) != 7 || u.Calls != 5 {
		t.Fatalf("calls=%d usage=%+v err=%v", len(p.calls), u, err)
	}
}

func TestJSONRequestValidationRepairsWithoutPublishingRejectedOutput(t *testing.T) {
	for _, repair := range []bool{true, false} {
		t.Run(fmt.Sprint(repair), func(t *testing.T) {
			p := &structuredProvider{nameOnly: "fixture"}
			p.answer = func(_ context.Context, n int, _ *Request) (*Response, error) {
				value := 7
				if repair && n > 0 {
					value = 9
				}
				return &Response{Text: fmt.Sprintf(`{"value":%d}`, value), Usage: Usage{Calls: 1}}, nil
			}
			out := structuredValue{Value: 42, Note: "original"}
			_, err := CompleteJSON(t.Context(), Binding{Provider: p}, structuredRequest(), &out, func(v *structuredValue) error {
				if v.Value != 9 {
					return errors.New("requested value must be 9")
				}
				return nil
			})
			if repair {
				if err != nil || out.Value != 9 || len(p.calls) != 2 {
					t.Fatal(out, err, len(p.calls))
				}
			} else if err == nil || out.Value != 42 || out.Note != "original" || len(p.calls) != DefaultMaxAttempts {
				t.Fatal("invalid reply escaped validation", out, err, len(p.calls))
			}
			if !strings.Contains(p.calls[1].Messages[2].Content, "requested value must be 9") {
				t.Fatal("missing validation feedback")
			}
		})
	}
}

func TestJSONValidatesPointerResults(t *testing.T) {
	replies := []string{"null", `{"value":0}`, `{"value":3}`}
	p := &structuredProvider{nameOnly: "fixture"}
	p.answer = func(_ context.Context, n int, _ *Request) (*Response, error) {
		return &Response{Text: replies[n]}, nil
	}
	var out *structuredValue
	_, err := CompleteJSON(context.Background(), Binding{Provider: p}, structuredRequest(), &out)
	if err != nil || out == nil || out.Value != 3 || len(p.calls) != 3 {
		t.Fatalf("out=%+v calls=%d err=%v", out, len(p.calls), err)
	}
}

func TestPromptFallbackClearsJSONMode(t *testing.T) {
	req := structuredRequest()
	req.JSONMode = true
	if got := prepareJSON(req, modePrompt); got.JSONMode || got.Schema != nil {
		t.Fatalf("prompt mode request = %+v", got)
	}
}

func TestJSONEnforcesRequiredFields(t *testing.T) {
	replies := []string{`{}`, `{"value":1,"items":[{}]}`, `{"value":1,"items":[{"id":"x"}]}`}
	p := &structuredProvider{nameOnly: "fixture"}
	p.answer = func(_ context.Context, n int, _ *Request) (*Response, error) {
		return &Response{Text: replies[n]}, nil
	}
	req := structuredRequest()
	req.Schema.JSON = json.RawMessage(`{"type":"object","required":["value"],"properties":{"value":{"type":"integer"},
		"items":{"type":"array","items":{"type":"object","required":["id"]}}}}`)
	var out structuredValue
	_, err := CompleteJSON(context.Background(), Binding{Provider: p}, req, &out)
	if err != nil || len(p.calls) != 3 {
		t.Fatalf("calls=%d err=%v", len(p.calls), err)
	}
	if !strings.Contains(p.calls[1].Messages[2].Content, `missing the required field "value"`) ||
		!strings.Contains(p.calls[2].Messages[4].Content, `reply.items[0] is missing the required field "id"`) {
		t.Errorf("feedback: %q / %q", p.calls[1].Messages[2].Content, p.calls[2].Messages[4].Content)
	}
}

func TestStripThinkingOnlyLeading(t *testing.T) {
	for in, want := range map[string]string{
		"<think>r</think>{}":                 "{}",
		" <think>a</think><think>b</think>x": "x",
		`{"t":"<think>k</think>"}`:           `{"t":"<think>k</think>"}`,
		"<think>unterminated":                "",
	} {
		if got := StripThinking(in); got != want {
			t.Errorf("%q: got %q, want %q", in, got, want)
		}
	}
}

func TestJSONChecksTheDecodedCandidate(t *testing.T) {
	replies := []string{`Result: {"note":1} {"value":1}`, `[]`, `{"value":2}`}
	p := &structuredProvider{nameOnly: "fixture"}
	p.answer = func(_ context.Context, n int, _ *Request) (*Response, error) {
		return &Response{Text: replies[n]}, nil
	}
	var out any
	_, err := CompleteJSON(context.Background(), Binding{Provider: p}, structuredRequest(), &out)
	if err != nil || len(p.calls) != 3 {
		t.Fatalf("out=%v calls=%d err=%v", out, len(p.calls), err)
	}
	if !strings.Contains(p.calls[2].Messages[4].Content, "must be a JSON object") {
		t.Errorf("feedback = %q", p.calls[2].Messages[4].Content)
	}
}

func TestShapeChecksTypes(t *testing.T) {
	schema := json.RawMessage(`{"type":"object","required":["name","n"],"properties":{"name":{"type":"string"},"n":{"type":"integer"},"opt":{"type":["string","null"]}}}`)
	for reply, ok := range map[string]bool{
		`{"name":"a","n":1}`:            true,
		`{"name":"a","n":1,"opt":null}`: true,
		`{"name":null,"n":1}`:           false,
		`{"name":"a","n":1.5}`:          false,
		`{"name":"a","n":"1"}`:          false,
		`[]`:                            false,
	} {
		if err := checkShape(schema, json.RawMessage(reply)); (err == nil) != ok {
			t.Errorf("%s: err = %v", reply, err)
		}
	}
}
