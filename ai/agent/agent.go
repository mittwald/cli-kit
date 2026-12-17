// Package agent runs bounded conversations with application-supplied tools.
package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"sync"

	"github.com/mittwald/cli-kit/ai"
)

// Handler validates arguments and authorizes each operation before executing it.
type Handler func(context.Context, json.RawMessage) (string, error)

// Tool pairs a declaration with the only handler allowed to serve it.
type Tool struct {
	Definition ai.Tool
	Run        Handler
}

// Options limits a run. Defaults allow eight rounds and one call at a time.
type Options struct {
	MaxRounds   int
	MaxParallel int
	MaxCalls    int
}

// ErrLimit indicates that the model asked for more than the configured budget.
var ErrLimit = errors.New("agent: tool budget exhausted")

// ErrTruncated indicates that generation stopped before the tool batch was complete.
var ErrTruncated = errors.New("agent: truncated tool batch")

// Run executes only registered tools. It validates each batch before dispatch,
// preserves result order even for parallel calls, and never retries a handler.
// Returned usage includes all completed model rounds, even on failure.
func Run(ctx context.Context, p ai.Provider, req ai.Request, tools []Tool, opts Options) (*ai.Response, error) {
	if opts.MaxRounds <= 0 {
		opts.MaxRounds = 8
	}
	if opts.MaxCalls <= 0 {
		opts.MaxCalls = 64
	}
	parallel := max(1, opts.MaxParallel)
	handlers := map[string]Handler{}
	req.Messages = slices.Clone(req.Messages)
	req.Tools = nil
	for _, t := range tools {
		name := t.Definition.Name
		if name == "" || handlers[name] != nil || t.Run == nil {
			return nil, errors.New("agent: invalid or duplicate tool")
		}
		handlers[name] = t.Run
		req.Tools = append(req.Tools, t.Definition)
	}
	req.ParallelToolCalls = parallel > 1
	var total ai.Usage
	seen := map[string]bool{}
	for round := 0; ; round++ {
		if err := ctx.Err(); err != nil {
			return &ai.Response{Usage: total}, err
		}
		out, err := p.Complete(ctx, &req)
		if out == nil {
			if err == nil {
				err = errors.New("agent: missing reply")
			}
			return &ai.Response{Usage: total}, err
		}
		total.Add(out.Usage)
		out.Usage = total
		if err != nil || len(out.ToolCalls) == 0 {
			return out, err
		}
		if out.Finish == "length" || out.Finish == "max_tokens" {
			return out, ErrTruncated
		}
		if round >= opts.MaxRounds || len(out.ToolCalls) > opts.MaxCalls-len(seen) {
			return out, ErrLimit
		}
		calls := slices.Clone(out.ToolCalls)
		for i, c := range calls {
			if c.ID == "" || seen[c.ID] || handlers[c.Name] == nil {
				return out, errors.New("agent: unknown tool or invalid call ID")
			}
			seen[c.ID] = true
			if c.Arguments == "" {
				calls[i].Arguments = "{}"
			}
			var args map[string]json.RawMessage
			if json.Unmarshal([]byte(calls[i].Arguments), &args) != nil || args == nil {
				return out, errors.New("agent: expected JSON object arguments")
			}
		}
		results, err := execute(ctx, calls, handlers, parallel)
		if err != nil {
			return out, err
		}
		req.Messages = append(req.Messages, ai.Message{Role: "assistant", Content: out.Text, ToolCalls: calls})
		req.Messages = append(req.Messages, results...)
	}
}

func execute(ctx context.Context, calls []ai.ToolCall, handlers map[string]Handler, parallel int) ([]ai.Message, error) {
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	results := make([]ai.Message, len(calls))
	work := make(chan int, len(calls))
	for i := range calls {
		work <- i
	}
	close(work)
	var wg sync.WaitGroup
	for range min(parallel, len(calls)) {
		wg.Go(func() {
			for i := range work {
				if ctx.Err() != nil {
					return
				}
				c := calls[i]
				text, err := handlers[c.Name](ctx, json.RawMessage(c.Arguments))
				if err != nil {
					cancel(fmt.Errorf("agent: %s: %w", c.Name, err))
					return
				}
				results[i] = ai.Message{Role: "tool", ToolCallID: c.ID, Content: text}
			}
		})
	}
	wg.Wait()
	return results, context.Cause(ctx)
}
