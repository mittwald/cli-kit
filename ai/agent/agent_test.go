package agent

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/mittwald/cli-kit/ai"
)

type fake struct {
	ai.Provider
	calls  []ai.ToolCall
	finish string
	last   ai.Request
}

func (p *fake) Complete(_ context.Context, r *ai.Request) (*ai.Response, error) {
	p.last = *r
	out := &ai.Response{Usage: ai.Usage{InputTokens: 1, Calls: 1}, Text: "done"}
	if len(r.Messages) == 0 {
		out.ToolCalls = p.calls
		out.Finish = p.finish
	}
	return out, nil
}

func TestOrderedResults(t *testing.T) {
	p := &fake{calls: []ai.ToolCall{{ID: "a", Name: "f", Arguments: `{"x":1}`}, {ID: "b", Name: "f", Arguments: `{"x":2}`}}}
	ready := make(chan struct{})
	tool := Tool{Definition: ai.Tool{Name: "f"}, Run: func(ctx context.Context, b json.RawMessage) (string, error) {
		if string(b) == `{"x":1}` {
			select {
			case <-ready:
			case <-ctx.Done():
				return "", ctx.Err()
			}
		} else {
			close(ready)
		}
		return string(b), nil
	}}
	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	out, err := Run(ctx, p, ai.Request{}, []Tool{tool}, Options{MaxParallel: 2})
	if err != nil || out.Usage.Calls != 2 || out.Usage.Total() != 2 {
		t.Fatalf("%v %v", out, err)
	}
	m := p.last.Messages
	if len(m) != 3 || m[1].ToolCallID != "a" || m[2].ToolCallID != "b" || m[2].Content != p.calls[1].Arguments {
		t.Fatal(m)
	}
}

func TestValidateBeforeExecution(t *testing.T) {
	first := ai.ToolCall{ID: "a", Name: "f"}
	for _, bad := range []ai.ToolCall{first, {ID: "b", Name: "unknown"}, {ID: "b", Name: "f", Arguments: "null"}} {
		p := &fake{calls: []ai.ToolCall{first, bad}}
		tool := Tool{Definition: ai.Tool{Name: "f"}, Run: func(context.Context, json.RawMessage) (string, error) { t.Error("unexpected call"); return "", nil }}
		if _, err := Run(t.Context(), p, ai.Request{}, []Tool{tool}, Options{}); err == nil {
			t.Error("expected rejection")
		}
		if _, err := Run(t.Context(), p, ai.Request{}, []Tool{tool}, Options{MaxCalls: 1}); !errors.Is(err, ErrLimit) {
			t.Fatal(err)
		}
	}
}

func TestTruncatedBatch(t *testing.T) {
	for _, finish := range []string{"length", "max_tokens"} {
		p := &fake{finish: finish, calls: []ai.ToolCall{{ID: "a", Name: "f", Arguments: "{}"}, {ID: "b", Name: "f"}}}
		tool := Tool{Definition: ai.Tool{Name: "f"}, Run: func(context.Context, json.RawMessage) (string, error) {
			t.Error("truncated batch dispatched")
			return "", nil
		}}
		out, err := Run(t.Context(), p, ai.Request{}, []Tool{tool}, Options{})
		if !errors.Is(err, ErrTruncated) || out.Usage.Calls != 1 || out.ToolCalls[1].Arguments != "" {
			t.Fatal(finish, out, err)
		}
	}
}
