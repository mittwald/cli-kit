// Package provider extracts diagnostics from provider error responses.
package provider

import (
	"bytes"
	"encoding/json"
	"io"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/mittwald/cli-kit/ai/retryafter"
)

// ErrorFields limits decoding to diagnostic fields. Responses may also
// contain an entire echoed request, which must stay out of error messages.
type ErrorFields struct {
	Error          any `json:"error"`
	Errors         any `json:"errors"`
	Loc            any `json:"loc"`
	Code           any `json:"code"`
	Type           any `json:"type"`
	Param          any `json:"param"`
	Message        any `json:"message"`
	Msg            any `json:"msg"`
	Detail         any `json:"detail"`
	Description    any `json:"error_description"`
	ResetAt        any `json:"reset_at"`
	Reset          any `json:"reset"`
	RetryAfter     any `json:"retry_after"`
	RetryAt        any `json:"retry_at"`
	RateLimitReset any `json:"rate_limit_reset"`
	// Some gateways use camelCase for the same reset timestamps.
	ResetAtCamel        any `json:"resetAt"`
	RetryAfterCamel     any `json:"retryAfter"`
	RetryAtCamel        any `json:"retryAt"`
	RateLimitResetCamel any `json:"rateLimitReset"`
}

// Diagnostic returns the most specific recognized error message.
func (e ErrorFields) Diagnostic() string { return e.diagnostic("") }

func (e ErrorFields) diagnostic(effort string) string {
	// Gateways can send a single validation entry instead of an array.
	// Use the same message and retry rules for both shapes.
	if entry, ok := e.Detail.(map[string]any); ok {
		e.Detail = []any{entry}
	}
	msg := e.message(effort)
	for _, value := range []any{
		e.ResetAt, e.ResetAtCamel, e.RetryAfter, e.RetryAfterCamel,
		e.Reset, e.RetryAt, e.RetryAtCamel, e.RateLimitReset, e.RateLimitResetCamel,
	} {
		reset := resetHint(value)
		if reset == "" || strings.Contains(msg, reset) {
			continue
		}
		if msg == "" {
			msg = reset
		} else {
			msg = reset + ": " + msg
		}
	}
	// Keep recognized retry hints ahead of potentially long messages.
	// Never copy arbitrary location segments or error codes into diagnostics.
	hint := e.retryHint()
	if hint == "" || strings.HasPrefix(strings.ToLower(msg), hint) {
		return msg
	}
	if msg == "" {
		return hint
	}
	return hint + ": " + msg
}

// Preserve the absolute reset time for the caller's clock and wait budget.
// Only return recognized timestamps or waits, never arbitrary field text.
func resetHint(value any) string {
	var text string
	switch v := value.(type) {
	case string:
		text = strings.TrimSpace(v)
	case float64:
		text = strconv.FormatFloat(v, 'f', -1, 64)
	default:
		return ""
	}
	if n, err := strconv.ParseInt(text, 10, 64); err == nil && n > 0 {
		switch len(text) {
		case 10:
			return time.Unix(n, 0).UTC().Format(time.RFC3339)
		case 13:
			return time.UnixMilli(n).UTC().Format(time.RFC3339Nano)
		}
	}
	return retryafter.Hints(text)
}

func matchesHint(value any, hint string) bool {
	s, _ := value.(string)
	return strings.EqualFold(strings.TrimSpace(s), hint)
}

// A diagnostic can be followed by a colon and the rejected input.
// Match only the complete label, leaving structured code fields exact.
func matchesDiagnostic(value any, hint string) bool {
	text, _ := value.(string)
	label, _, _ := strings.Cut(text, ":")
	return matchesHint(label, hint)
}

func contextLengthExceeded(code, typ any) bool {
	return matchesHint(code, "context_length_exceeded") || matchesHint(typ, "context_length_exceeded")
}

func reasoningEffort(param, location any) bool {
	loc, _ := location.([]any)
	if len(loc) == 2 && loc[0] == "body" {
		loc = loc[1:]
	}
	return matchesHint(param, "reasoning_effort") || (len(loc) == 1 && loc[0] == "reasoning_effort")
}

// Some validators key their errors by parameter. Use only the known key,
// as validation messages can contain the submitted value.
func effortErrors(value any) bool {
	fields, _ := value.(map[string]any)
	switch v := fields["reasoning_effort"].(type) {
	case []any:
		return len(v) > 0
	case string:
		return strings.TrimSpace(v) != ""
	}
	return false
}

// Field-keyed validation errors may include the whole prompt. Extract
// only the known context-limit phrase from direct validation strings.
func messageLimit(key string, value any) string {
	entries, ok := value.([]any)
	if !ok {
		entries = []any{value}
	}
	for _, entry := range entries {
		if matchesDiagnostic(entry, "context_length_exceeded") {
			return "context_length_exceeded"
		}
		text, _ := entry.(string)
		// An input field can echo user text. Only recognize a known
		// validation phrase at the start of a direct string.
		if key == "input" {
			if match := inputLimitText.FindStringSubmatch(strings.TrimSpace(text)); match != nil {
				return strings.ToLower(match[1])
			}
			continue
		}
		if hint := contextLimitText.FindString(text); hint != "" {
			return strings.ToLower(hint)
		}
	}
	return ""
}

func (e ErrorFields) retryHint() string {
	nested, _ := e.Error.(map[string]any)
	// Gateways can flatten the error object or use type instead of code.
	if matchesDiagnostic(e.Error, "context_length_exceeded") || contextLengthExceeded(e.Code, e.Type) ||
		contextLengthExceeded(nested["code"], nested["type"]) {
		return "context_length_exceeded"
	}
	effort := matchesHint(e.Error, "reasoning_effort") || reasoningEffort(e.Param, e.Loc) ||
		reasoningEffort(nested["param"], nested["loc"]) || effortErrors(e.Errors)
	// Check every validation entry for a context limit before falling back
	// to an effort hint. Ignore echoed input and deeper request paths.
	for _, group := range []any{e.Detail, e.Error, e.Errors} {
		entries, _ := group.([]any)
		for _, item := range entries {
			field, _ := item.(map[string]any)
			if contextLengthExceeded(field["code"], field["type"]) {
				return "context_length_exceeded"
			}
			if reasoningEffort(field["param"], field["loc"]) {
				effort = true
			}
		}
	}
	fields, _ := e.Errors.(map[string]any)
	for _, key := range []string{"messages", "prompt", "input"} {
		if hint := messageLimit(key, fields[key]); hint != "" {
			return hint
		}
	}
	if effort {
		return "reasoning_effort"
	}
	return ""
}

// Gateways can put a retry diagnostic in either the message or the detail.
func withDetail(message, detail string) string {
	if message == "" {
		return detail
	}
	if detail == "" || detail == message {
		return message
	}
	return message + ", " + detail
}

// A scalar error beside a generic gateway message can carry retry hints.
// Keep only recognized phrases, never arbitrary labels or input.
const contextLimitPattern = `prompt (?:is )?too long|prompt length exceeded|maximum context length|context length exceeded|input is too long|input too large|request exceeds maximum length`

var contextLimitText = regexp.MustCompile(`(?i)\b(?:` + contextLimitPattern + `)\b`)

var inputLimitText = regexp.MustCompile(`(?i)^(?:(?:the|your) )?(maximum context length exceeded|` + contextLimitPattern + `)\b`)

var quotedReasoning = regexp.MustCompile("(?i)'reasoning'|\"reasoning\"|`reasoning`")

var reasoningRejection = regexp.MustCompile(`(?i)\b(?:` +
	`invalid reasoning value|reasoning (?:value )?(?:is )?invalid|` +
	`reasoning (?:(?:is )?(?:not supported|unsupported)|isn['’]t supported)|` +
	`(?:do(?:es)?(?: not|n['’]t) support|unsupported|invalid value for) reasoning` +
	`)\b`)

var parameterValidation = regexp.MustCompile(`(?i)\bfailed to validate (?:[0-9]{1,6} )?parameters?\b`)

var effortText = regexp.MustCompile(`(?i)\breasoning[ _]effort\b`)

// Efforts returns recognized reasoning settings in descending order.
func Efforts() []string {
	return []string{"max", "xhigh", "high", "medium", "low", "minimal", "none", "off"}
}

var effortVariant = regexp.MustCompile("(?i)\\bunknown variant (?:\"([^\"\\r\\n]+)\"|`([^`\\r\\n]+)`)")

// Keep standard variants for callers that compare the rejected value.
// Only classify a custom variant if it matches the sent effort, without
// exposing the value or the list of expected alternatives.
func variantHint(label, effort string) string {
	match := effortVariant.FindStringSubmatch(label)
	if match == nil {
		return ""
	}
	variant := match[1] + match[2]
	if slices.Contains(Efforts(), strings.ToLower(variant)) {
		return match[0]
	}
	if strings.EqualFold(variant, strings.TrimSpace(effort)) {
		return "reasoning_effort"
	}
	return ""
}

func (e ErrorFields) message(effort string) string {
	nested, _ := e.Error.(map[string]any)
	var message string
	switch e.Error.(type) {
	case map[string]any, []any:
		message = providerMessage(e.Error)
	}
	// An explicit OpenAI error.message takes precedence. A fallback such
	// as error.detail must not hide a sibling message from the gateway.
	if explicit, _ := nested["message"].(string); strings.TrimSpace(explicit) == "" {
		outer := providerMessage(e.Message)
		// Only accept text for msg, never a nested copy of the input.
		if msg, ok := e.Msg.(string); ok && outer == "" {
			outer = trimMessage(msg)
		}
		message = withDetail(outer, message)
	}
	// Any of these fields may contain the specific retry diagnostic.
	message = withDetail(message, providerMessage(e.Detail))
	message = withDetail(message, providerMessage(e.Description))
	entries, _ := e.Errors.([]any)
	message = withDetail(message, providerMessage(entries))
	label, _ := e.Error.(string)
	if message == "" {
		return trimMessage(label)
	}
	if label == "" {
		return message
	}
	if hint := contextLimitText.FindString(label); hint != "" && !contextLimitText.MatchString(message) {
		message = hint + ": " + message
	}
	if effortText.MatchString(label) && !effortText.MatchString(message) {
		message = "reasoning_effort: " + message
	}
	if hint := variantHint(label, effort); hint != "" && !strings.Contains(message, hint) {
		message = hint + ": " + message
	}
	// Normalize only the known parameter name, never its rejected value.
	label = quotedReasoning.ReplaceAllString(label, "reasoning")
	if matchesDiagnostic(label, "Invalid reasoning") && !matchesDiagnostic(message, "Invalid reasoning") {
		message = "Invalid reasoning: " + message
	}
	for _, pattern := range []*regexp.Regexp{parameterValidation, reasoningRejection} {
		if hint := pattern.FindString(label); hint != "" && !pattern.MatchString(message) {
			message = hint + ": " + message
		}
	}
	if hints := retryafter.Hints(label); hints != "" && !strings.Contains(message, hints) {
		message = hints + ": " + message
	}
	return message
}

var bracketedErrorLabel = regexp.MustCompile(`^\[[A-Za-z][A-Za-z0-9_.-]*\]\s+`)

// ReadErrorMessage reads at most one bounded error response. A JSON prefix
// can include private input before the actual diagnostic, so never use it
// as a plain-text fallback.
func ReadErrorMessage(r io.Reader, effort string) string {
	const limit = 16 << 20
	raw, err := io.ReadAll(io.LimitReader(r, limit+1))
	if err != nil || len(raw) > limit {
		return ""
	}
	raw = bytes.TrimSpace(bytes.TrimPrefix(bytes.TrimSpace(raw), []byte("\xef\xbb\xbf")))
	plain := raw
	// A gateway may prefix text or JSON with a label such as [BadRequest].
	// Keep the label for plain text, but decode a JSON payload normally.
	// An actual array such as [true] is never a label.
	if label := bracketedErrorLabel.Find(raw); label != nil && !json.Valid(label) {
		raw = bytes.TrimSpace(bytes.TrimPrefix(raw[len(label):], []byte("\xef\xbb\xbf")))
	}
	if len(raw) == 0 {
		return ""
	}
	switch raw[0] {
	case '{':
		var fields ErrorFields
		if json.Unmarshal(raw, &fields) != nil {
			return ""
		}
		return fields.diagnostic(effort)
	case '[':
		// Some gateways return the validation list without a detail wrapper.
		var details []any
		if json.Unmarshal(raw, &details) != nil {
			return ""
		}
		return ErrorFields{Detail: details}.Diagnostic()
	case '"':
		var value string
		if json.Unmarshal(raw, &value) != nil {
			return ""
		}
		return trimMessage(value)
	default:
		return string(plain[:min(len(plain), 64<<10)])
	}
}

// RepeatedChunkMarker introduces the repeated output in LiteLLM errors.
const RepeatedChunkMarker = "The model is repeating the same chunk = "

func trimMessage(s string) string {
	// Without a model-group suffix, trailing newlines may be the entire
	// repeated chunk. Leave the payload for the loop detector to parse.
	if strings.Contains(s, RepeatedChunkMarker) {
		return strings.TrimLeftFunc(s, unicode.IsSpace)
	}
	return strings.TrimSpace(s)
}

// An OpenAI error object carries its own message. A string "error" is
// often just a label, with the actual retry hint in a sibling field.
func providerMessage(value any) string {
	switch v := value.(type) {
	case string:
		return trimMessage(v)
	case map[string]any:
		fields := ErrorFields{
			Error: v["error"], Errors: v["errors"], Message: v["message"], Msg: v["msg"],
			Detail: v["detail"], Description: v["error_description"],
			ResetAt: v["reset_at"], Reset: v["reset"],
			RetryAfter: v["retry_after"], RetryAt: v["retry_at"],
			ResetAtCamel: v["resetAt"], RetryAfterCamel: v["retryAfter"], RetryAtCamel: v["retryAt"],
			RateLimitReset: v["rate_limit_reset"], RateLimitResetCamel: v["rateLimitReset"],
		}
		return fields.Diagnostic()
	case []any:
		var messages []string
		for _, item := range v {
			if message := providerMessage(item); message != "" {
				messages = append(messages, message)
			}
		}
		return strings.Join(messages, ", ")
	}
	return ""
}
