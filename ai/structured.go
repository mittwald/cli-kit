package ai

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"reflect"
	"slices"
	"strings"

	"github.com/mittwald/cli-kit/ai/jsonx"
)

// Validator is implemented by structured response types that can check their
// own content beyond JSON syntax (required fields, value ranges).
type Validator interface {
	Validate() error
}

// ParseError reports a reply that stayed unusable after the repair turns.
type ParseError struct {
	Tag string
	Err error
	Raw string
}

func (e *ParseError) Error() string {
	return fmt.Sprintf("%s: model reply is not valid JSON for the expected shape: %v", e.Tag, e.Err)
}

func (e *ParseError) Unwrap() error { return e.Err }

type jsonMode int

const (
	modeSchema jsonMode = iota // native structured output
	modeObject                 // JSON mode, schema described in the prompt
	modePrompt                 // plain completion, schema described in the prompt
)

// maxRepairs is how many times a malformed reply is sent back for repair.
const maxRepairs = DefaultMaxAttempts - 1

// CompleteJSON asks the bound model for a reply shaped like out and decodes
// it. Most callers use the JSON function on a Client instead.
//
// It works with any model by stepping down a ladder: native JSON-schema
// output when the model supports it, then JSON mode with the schema in the
// prompt, then a plain completion with the schema in the prompt. Replies are decoded leniently
// (code fences, surrounding prose, trailing commas), and a reply that still
// fails to decode or validate is sent back with the error up to four times
// (five responses total). Local parsing repairs do not spend this budget.
//
// A provider that rejects a mode is remembered in the binding's registry, so
// later calls start one rung lower.
//
// If *T implements Validator, every decoded reply is validated. Additional
// validators enforce request-specific constraints during the same
// bounded repair loop, without changing the response type's static validator.
func CompleteJSON[T any](ctx context.Context, b Binding, req Request, out *T, validate ...func(*T) error) (Usage, error) {
	var total Usage
	if req.Schema == nil || !json.Valid(req.Schema.JSON) {
		return total, errors.New("llm: JSON request has no schema")
	}
	if out == nil {
		return total, errors.New("llm: JSON output target is nil")
	}
	mode := startMode(b.Caps())
	repairs := 0
	for {
		if err := ctx.Err(); err != nil {
			return total, err
		}
		prepared := prepareJSON(req, mode)
		var resp *Response
		var err error
		if req.Reasoning != (Reasoning{}) {
			resp, err = b.run(ctx, prepared, nil)
		} else {
			b.Prepare(&prepared)
			resp, err = b.Provider.Complete(ctx, &prepared)
		}
		if resp != nil {
			total.Add(resp.Usage)
		}
		if err != nil {
			var le *Error
			if errors.As(err, &le) && le.Unsupported && mode != modePrompt {
				emit(ctx, Event{Kind: "mode_fallback", Tag: req.Tag})
				b.downgrade(mode)
				mode++
				if mode == modeObject && !b.Model.Caps.JSONMode {
					mode = modePrompt
				}
				continue
			}
			return total, err
		}
		if resp == nil {
			return total, errors.New("ai: provider returned no response")
		}
		var decoded T
		schema := req.Schema.JSON
		if req.SkipShapeCheck {
			schema = nil
		}
		perr := decodeStructured(resp.Text, schema, &decoded)
		if perr == nil {
			for _, check := range validate {
				if perr = check(&decoded); perr != nil {
					break
				}
			}
		}
		if perr == nil {
			*out = decoded
			return total, nil
		}
		if repairs >= repairLimit(req) {
			return total, &ParseError{Tag: req.Tag, Err: perr, Raw: resp.Text}
		}
		repairs++
		emit(ctx, Event{Kind: "json_repair", Tag: req.Tag, Attempt: repairs})
		raw := resp.Text
		if strings.TrimSpace(raw) == "" {
			// Strict-role providers still need an assistant turn before the
			// user feedback when the failed response contained no text.
			raw = "[invalid response]"
		}
		req.Messages = append(append([]Message(nil), req.Messages...),
			Assistant(raw),
			User(fmt.Sprintf("Your reply could not be used: %v\n\nReply again with only the corrected JSON object, matching the schema exactly. No prose, no code fences.", perr)))
	}
}

func startMode(c Caps) jsonMode {
	switch {
	case c.JSONSchema:
		return modeSchema
	case c.JSONMode:
		return modeObject
	default:
		return modePrompt
	}
}

func prepareJSON(req Request, mode jsonMode) Request {
	out := req
	switch mode {
	case modeSchema:
		// The schema travels natively; a short reminder still helps models
		// that otherwise wrap the JSON in prose.
		out.System = joinNonEmpty(req.System, "Reply with JSON only.")
	case modeObject:
		out.Schema = nil
		out.JSONMode = true
		out.System = joinNonEmpty(req.System, schemaInstruction(req.Schema))
	case modePrompt:
		out.Schema = nil
		out.JSONMode = false
		out.System = joinNonEmpty(req.System, schemaInstruction(req.Schema))
	}
	return out
}

func schemaInstruction(s *Schema) string {
	return "Reply with a single JSON object that matches this JSON schema. Output only the JSON: no prose before or after it, no code fences.\n<json_schema name=\"" +
		s.Name + "\">\n" + string(s.JSON) + "\n</json_schema>"
}

// decodeStructured picks one JSON value out of the reply (leniently), checks
// it against the schema's shape, decodes it into a T and validates it. All
// checks see the same JSON value.
func decodeStructured[T any](text string, schema json.RawMessage, out *T) error {
	var raw json.RawMessage
	if err := jsonx.LenientUnmarshal(StripThinking(text), &raw); err != nil {
		return err
	}
	if err := checkShape(schema, raw); len(schema) > 0 && err != nil {
		return err
	}
	var decoded T
	if err := json.Unmarshal(raw, &decoded); err != nil {
		return err
	}
	if err := validateDecoded(&decoded); err != nil {
		return err
	}
	*out = decoded
	return nil
}

// validateDecoded runs the Validator of *T, or of T itself when T is a
// pointer type (out declared as *Result and passed as &out). A null reply
// for a pointer type with a validator is rejected.
func validateDecoded[T any](decoded *T) error {
	if v, ok := any(decoded).(Validator); ok {
		return v.Validate()
	}
	if v, ok := any(*decoded).(Validator); ok {
		if rv := reflect.ValueOf(*decoded); rv.Kind() == reflect.Pointer && rv.IsNil() {
			return errors.New("reply is null, expected a JSON object")
		}
		return v.Validate()
	}
	return nil
}

// schemaTypes reads a schema's "type": a name or a list of names.
func schemaTypes(t any) []string {
	switch x := t.(type) {
	case string:
		return []string{x}
	case []any:
		var out []string
		for _, n := range x {
			if s, ok := n.(string); ok {
				out = append(out, s)
			}
		}
		return out
	}
	return nil
}

// typeMatches reports whether a decoded JSON value is of the JSON schema
// type t. Unknown type names match anything.
func typeMatches(t string, v any) bool {
	switch t {
	case "object":
		_, ok := v.(map[string]any)
		return ok
	case "array":
		_, ok := v.([]any)
		return ok
	case "string":
		_, ok := v.(string)
		return ok
	case "number":
		_, ok := v.(float64)
		return ok
	case "integer":
		f, ok := v.(float64)
		return ok && f == math.Trunc(f)
	case "boolean":
		_, ok := v.(bool)
		return ok
	case "null":
		return v == nil
	}
	return true
}

// StripThinking removes the <think>…</think> blocks some models put in
// front of their answer. Only leading blocks count: the same text later in
// the reply (inside a JSON string, say) is answer content.
func StripThinking(s string) string {
	for {
		t := strings.TrimLeft(s, " \t\r\n")
		if !strings.HasPrefix(t, "<think>") {
			return s
		}
		_, after, ok := strings.Cut(t, "</think>")
		if !ok {
			// an unterminated block: everything after it is reasoning
			return ""
		}
		s = after
	}
}

// checkShape enforces the parts of the schema that decoding into a Go
// value cannot see: objects and arrays where the schema wants them, and the
// fields its "required" lists name, at every level. It catches a reply
// such as {} or null from a model without native structured output.
func checkShape(schema, value json.RawMessage) error {
	var s map[string]any
	if err := json.Unmarshal(schema, &s); err != nil {
		return err
	}
	var v any
	if err := json.Unmarshal(value, &v); err != nil {
		return err
	}
	return shapeError("reply", s, v)
}

func shapeError(path string, s map[string]any, v any) error {
	if want := schemaTypes(s["type"]); len(want) > 0 && !slices.ContainsFunc(want, func(t string) bool { return typeMatches(t, v) }) {
		if len(want) == 1 && (want[0] == "object" || want[0] == "array") {
			return fmt.Errorf("%s must be a JSON %s", path, want[0])
		}
		return fmt.Errorf("%s must be of type %s", path, strings.Join(want, " or "))
	}
	switch x := v.(type) {
	case map[string]any:
		if req, ok := s["required"].([]any); ok {
			for _, name := range req {
				if n, ok := name.(string); ok {
					if _, has := x[n]; !has {
						return fmt.Errorf("%s is missing the required field %q", path, n)
					}
				}
			}
		}
		props, _ := s["properties"].(map[string]any)
		for name, val := range x {
			if ps, ok := props[name].(map[string]any); ok {
				if err := shapeError(path+"."+name, ps, val); err != nil {
					return err
				}
			}
		}
	case []any:
		if is, ok := s["items"].(map[string]any); ok {
			for i, item := range x {
				if err := shapeError(fmt.Sprintf("%s[%d]", path, i), is, item); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

func joinNonEmpty(parts ...string) string {
	var kept []string
	for _, p := range parts {
		if p = strings.TrimSpace(p); p != "" {
			kept = append(kept, p)
		}
	}
	return strings.Join(kept, "\n\n")
}

func repairLimit(r Request) int {
	if r.MaxRepairs != nil {
		return *r.MaxRepairs
	}
	return maxRepairs
}
