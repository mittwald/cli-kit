// Package probe checks model features with small, explicit requests.
// Probes cost provider tokens. They never execute returned tool calls.
package probe

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"github.com/mittwald/cli-kit/ai"
)

// Result records the features demonstrated by the model.
type Result struct {
	Model    string
	Response bool
	Caps     ai.Caps
	Efforts  []string
	Usage    ai.Usage
}

// Check tests plain text, structured modes, tools with and without schema,
// and each requested effort. A transport or authentication failure aborts
// the check, while unsupported optional features remain disabled.
func Check(ctx context.Context, p ai.Provider, model string, efforts []string) (Result, error) {
	result := Result{Model: model}
	ask := func(r ai.Request, optional bool) (*ai.Response, error) {
		r.Model = model
		r.Probe = true
		out, err := p.Complete(ctx, &r)
		if out != nil {
			result.Usage.Add(out.Usage)
		}
		if e, ok := errors.AsType[*ai.Error](err); optional && ok && (e.Unsupported || e.Status == 400 || e.Status == 422) {
			return &ai.Response{}, nil
		}
		if err == nil && out == nil {
			return nil, errors.New("probe: missing reply")
		}
		return out, err
	}
	// Use the same prompt as a control and for both structured probes.
	// Mention JSON for servers requiring that keyword without giving away the
	// schema or asking for an object that a plain completion can mimic.
	plain := ai.Request{Messages: []ai.Message{ai.User("Reply with just the word OK, without JSON.")}}
	out, err := ask(plain, false)
	if err != nil {
		return result, err
	}
	var control map[string]json.RawMessage
	plainObject := json.Unmarshal([]byte(out.Text), &control) == nil && control != nil
	result.Response = strings.EqualFold(strings.TrimSpace(out.Text), "ok")
	result.Caps.Reasoning = out.Reasoning != ""
	for _, effort := range efforts {
		r := plain
		r.ReasoningEffort = effort

		out, err := ask(r, true)
		if err != nil {
			return result, err
		}
		if strings.EqualFold(strings.TrimSpace(out.Text), "ok") {
			result.Efforts = append(result.Efforts, effort)
		}
		result.Caps.Reasoning = result.Caps.Reasoning || out.Reasoning != ""
	}
	schema := &ai.Schema{Name: "check", JSON: json.RawMessage(`{"type":"object","properties":{"ok":{"type":"boolean"}},"required":["ok"],"additionalProperties":false}`)}
	for _, native := range []bool{true, false} {
		r := plain
		r.JSONMode = !native
		if native {
			r.Schema = schema
		}
		out, err := ask(r, true)
		if err != nil {
			return result, err
		}
		var obj map[string]any
		object := json.Unmarshal([]byte(out.Text), &obj) == nil && obj != nil
		if native {
			_, boolean := obj["ok"].(bool)
			result.Caps.JSONSchema = !plainObject && object && len(obj) == 1 && boolean
		} else {
			result.Caps.JSONMode = !plainObject && object
		}
	}
	r := ai.Request{Messages: []ai.Message{ai.User("Call check with ok set to true.")}, Tools: []ai.Tool{{Name: "check", Parameters: schema.JSON}}}
	for _, combined := range []bool{false, true} {
		if combined {
			if !result.Caps.Tools || !result.Caps.JSONSchema {
				break
			}
			r.Schema = schema
		}
		out, err := ask(r, true)
		if err != nil {
			return result, err
		}
		var arg struct{ OK bool }
		ok := len(out.ToolCalls) == 1 && out.ToolCalls[0].Name == "check" && out.ToolCalls[0].ID != "" && json.Unmarshal([]byte(out.ToolCalls[0].Arguments), &arg) == nil && arg.OK
		if combined {
			result.Caps.ToolsJSONSchema = ok
		} else {
			result.Caps.Tools = ok
		}
	}
	return result, nil
}
