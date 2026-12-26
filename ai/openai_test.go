package ai

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"testing/iotest"
	"time"
)

func sse(w http.ResponseWriter, events ...string) {
	w.Header().Set("Content-Type", "text/event-stream")
	for _, e := range events {
		fmt.Fprintf(w, "data: %s\n\n", e)
		if f, ok := w.(http.Flusher); ok {
			f.Flush()
		}
	}
	fmt.Fprint(w, "data: [DONE]\n\n")
}

func delta(content, reasoning string) string {
	b, _ := json.Marshal(map[string]any{"choices": []any{map[string]any{"delta": map[string]any{"content": content, "reasoning_content": reasoning}}}})
	return string(b)
}

func fastRetrier() *Retrier {
	return &Retrier{MaxRetries: 2, InitialBackoff: time.Millisecond, MaxBackoff: 2 * time.Millisecond, MaxRetryAfter: 5 * time.Millisecond}
}

func TestHTTPErrorDetails(t *testing.T) {
	c := NewOpenAI(Config{})
	for _, tt := range []struct{ body, want string }{
		{`{"error":"Bad Request","message":"prompt too long"}`, "prompt too long"},
		{`{"msg":"prompt too long"}`, "prompt too long"},
		{`{"error":"Bad Request","msg":" prompt too long ","input":"private"}`, "prompt too long"},
		{`{"message":"specific","msg":"other"}`, "specific"},
		{`{"msg":{"message":"private"},"input":{"msg":"private"}}`, ""},
		{`{"msg":42,"detail":"invalid parameter"}`, "invalid parameter"},
		{`{"message":"Bad Request","error":{"message":"nested"}}`, "nested"},
		{`{"error":{"detail":"Bad request","input":"private"},"message":"prompt too long"}`, "prompt too long, Bad request"},
		{`{"error":{"detail":"prompt too long"},"message":"Bad request"}`, "Bad request, prompt too long"},
		{`{"message":"prompt too long","error":{"detail":[{"msg":"prompt too long","input":"private"}]}}`, "prompt too long"},
		{`{"message":"prompt too long","error":{"message":" ","detail":{"msg":"invalid","input":"private"}}}`, "prompt too long, invalid"},
		{`{"message":"prompt too long","error":{"msg":"Bad request"}}`, "prompt too long, Bad request"},
		{`{"detail":"invalid parameter","input":"private"}`, "invalid parameter"},
		{`{"error":{"detail":"Bad request","input":"private"},"detail":"prompt too long"}`, "Bad request, prompt too long"},
		{`{"error":{"detail":"prompt too long"},"detail":"Bad request"}`, "prompt too long, Bad request"},
		{`{"error":{"message":"Bad request"},"detail":"prompt too long"}`, "Bad request, prompt too long"},
		{`{"message":"prompt too long","detail":"prompt too long"}`, "prompt too long"},
		{`{"detail":[{"message":"first"},{"message":"second"}]}`, "first, second"},
		{`{"detail":[{"msg":"prompt too long","input":"private"}]}`, "prompt too long"},
		{`{"message":"Bad request","detail":[{"msg":"prompt too long","input":"private"}]}`, "Bad request, prompt too long"},
		{`{"error":{"message":"Bad request"},"detail":[{"msg":"prompt too long"}]}`, "Bad request, prompt too long"},
		{`{"detail":[{"msg":" first "},{"message":"second"},{"input":"private","msg":42}]}`, "first, second"},
		{`{"detail":[{"msg":{"input":"private"},"ctx":{"msg":"private"}}]}`, ""},
		{`{"error":"invalid","error_description":"bad key"}`, "bad key"},
		{`{"error":{"detail":"Bad request","input":"private"},"error_description":"prompt too long"}`, "Bad request, prompt too long"},
		{`{"error_description":"prompt too long","detail":"prompt too long"}`, "prompt too long"},
		{`{"error":{"detail":"invalid"},"msg":"prompt too long"}`, "prompt too long, invalid"},
		{`[{"code":"context_length_exceeded"}]`, "context_length_exceeded"},
		{`[{"msg":"invalid","input":"private"},{"type":"context_length_exceeded"}]`, "context_length_exceeded: invalid"},
		{`[{"param":"reasoning_effort","msg":"invalid","input":"private"}]`, "reasoning_effort: invalid"},
		{`[{"input":{"code":"context_length_exceeded"},"type":"private"}]`, ""},
		{`{"error":[{"code":"context_length_exceeded"}]}`, "context_length_exceeded"},
		{`{"msg":"Bad request","error":"context_length_exceeded"}`, "context_length_exceeded: Bad request"},
		{`{"error":" CONTEXT_LENGTH_EXCEEDED ","detail":"too long"}`, "context_length_exceeded: too long"},
		{`{"error":"reasoning_effort","message":"unsupported"}`, "reasoning_effort: unsupported"},
		{`{"error":[{"msg":"invalid","input":"private"},{"type":"context_length_exceeded"}],"message":"Bad request"}`, "context_length_exceeded: Bad request, invalid"},
		{`{"error":[{"loc":["body","reasoning_effort"],"msg":"unsupported","input":"private"}]}`, "reasoning_effort: unsupported"},
		{`{"error":[{"param":"reasoning_effort"}],"detail":[{"code":"context_length_exceeded"}]}`, "context_length_exceeded"},
		{`{"error":[{"type":"private","input":{"code":"context_length_exceeded"}}],"msg":"Bad request"}`, "Bad request"},
		{`{"error":"private_context_length_exceeded","msg":"Bad request"}`, "Bad request"},
		{`{"msg":"Bad request","error":"prompt too long"}`, "prompt too long: Bad request"},
		{`{"message":"Invalid","error":"Your prompt is too long. private input"}`, "prompt is too long: Invalid"},
		{`{"msg":"Bad request","error":"private label","input":"prompt too long"}`, "Bad request"},
		{`{"errors":[{"message":"prompt too long","input":"private"}]}`, "prompt too long"},
		{`{"message":"Bad request","errors":[{"message":"first","input":"private"},{"msg":"second","type":"context_length_exceeded"}]}`, "context_length_exceeded: Bad request, first, second"},
		{`{"error":{"errors":[{"code":"context_length_exceeded"}]}}`, "context_length_exceeded"},
		{`{"errors":[{"input":{"message":"private"},"ctx":{"code":"context_length_exceeded"}}]}`, ""},
		{`{"errors":"private","msg":"invalid"}`, "invalid"},
		{`{"loc":["body","reasoning_effort"],"msg":"invalid value","input":"private"}`, "reasoning_effort: invalid value"},
		{`{"loc":["reasoning_effort"]}`, "reasoning_effort"},
		{`{"error":{"loc":["body","reasoning_effort"],"message":"unsupported"}}`, "reasoning_effort: unsupported"},
		{`{"loc":["body","messages",0,"reasoning_effort"],"input":"private"}`, ""},
		{`{"errors":[{"loc":["body","reasoning_effort"],"msg":"invalid"}]}`, "reasoning_effort: invalid"},
		{`{"msg":"Bad request","error":"Unsupported reasoning_effort value: private"}`, "reasoning_effort: Bad request"},
		{`{"msg":"Bad request","error":"private_reasoning_effort_label"}`, "Bad request"},
		{`{"msg":"Too many requests","error":"private. Try again at 2026-05-18 18:18:30 UTC."}`, "2026-05-18 18:18:30 UTC: Too many requests"},
		{`{"msg":"Too many requests","error":"Try again in 20s. private"}`, "Try again in 20s: Too many requests"},
		{`{"errors":{"reasoning_effort":["Invalid value"],"input":["private"]}}`, "reasoning_effort"},
		{`{"msg":"Invalid","errors":{"reasoning_effort":"private"}}`, "reasoning_effort: Invalid"},
		{`{"error":{"errors":{"reasoning_effort":["private"]}}}`, "reasoning_effort"},
		{`{"errors":{"other":["reasoning_effort"],"reasoning_effort":[],"input":{"reasoning_effort":["private"]}}}`, ""},
		{`{"errors":{"reasoning_effort":["Invalid value"]},"code":"context_length_exceeded"}`, "context_length_exceeded"},
		{`{"msg":"Bad request","error":"unknown variant \"high\""}`, "unknown variant \"high\": Bad request"},
		{`{"msg":"Bad request","error":"unknown variant \"private\""}`, "Bad request"},
		{`{"msg":"Bad request","error":"unknown variant \"higher\""}`, "Bad request"},
		{`{"errors":{"messages":["Prompt is too long"]}}`, "prompt is too long"},
		{`{"errors":{"messages":["private","Your prompt is too long. private"]},"msg":"Bad request"}`, "prompt is too long: Bad request"},
		{`{"errors":{"messages":"context_length_exceeded"}}`, "context_length_exceeded"},
		{`{"errors":{"input":["prompt too long"],"messages":[{"content":"prompt too long"},"private"]}}`, "prompt too long"},
		{`{"errors":{"input":[{"content":"prompt too long"}],"messages":[{"content":"prompt too long"},"private"]}}`, ""},
		{`{"error":{"errors":{"messages":["Maximum context length exceeded"]}}}`, "maximum context length"},
		{"{\"error\":\"unknown variant `low`, private\",\"msg\":\"Bad request\"}", "unknown variant `low`: Bad request"},
		{`{"msg":"Bad request","error":"Failed to validate 1 parameters"}`, "Failed to validate 1 parameters: Bad request"},
		{`{"msg":"Invalid","error":"private. Failed to validate 2 parameters: private"}`, "Failed to validate 2 parameters: Invalid"},
		{`{"msg":"Invalid","error":"Failed to validate private parameters"}`, "Invalid"},
		{`{"errors":{"prompt":["Prompt is too long"]}}`, "prompt is too long"},
		{`{"errors":{"messages":["private"],"prompt":"Your prompt is too long. private"}}`, "prompt is too long"},
		{`{"errors":{"prompt":[{"input":"prompt is too long"},"private"]}}`, ""},
		{`{"error":{"errors":{"prompt":["context_length_exceeded"]}}}`, "context_length_exceeded"},
		{`{"reset_at":"2026-05-18T18:18:30Z","msg":"Busy","input":"private"}`, "2026-05-18T18:18:30Z: Busy"},
		{`{"error":{"reset_at":1779128310,"message":"Busy"}}`, "2026-05-18T18:18:30Z: Busy"},
		{`{"reset_at":"1779128310000"}`, "2026-05-18T18:18:30Z"},
		{`{"reset_at":"2026-05-18 18:18:30 UTC"}`, "2026-05-18 18:18:30 UTC"},
		{`{"reset_at":"private","msg":"Busy","input":{"reset_at":1779128310}}`, "Busy"},
		{`{"reset_at":{"input":"private"},"msg":"Busy"}`, "Busy"},
		{`{"reset_at":"private 2026-05-18T18:18:30Z private","msg":"Busy"}`, "2026-05-18T18:18:30Z: Busy"},
		{`{"msg":"Bad request","error":"Reasoning is not supported"}`, "Reasoning is not supported: Bad request"},
		{`{"error":"This model does not support reasoning. private","msg":"Invalid"}`, "does not support reasoning: Invalid"},
		{`{"error":"This model doesn't support reasoning. private","msg":"Invalid"}`, "doesn't support reasoning: Invalid"},
		{`{"error":"This model doesn’t support reasoning","message":"Bad request"}`, "doesn’t support reasoning: Bad request"},
		{`{"error":"Reasoning isn't supported here","msg":"Invalid"}`, "Reasoning isn't supported: Invalid"},
		{`{"error":"Models don’t support reasoning","msg":"Invalid"}`, "don’t support reasoning: Invalid"},
		{`{"error":"This model doesn't support streaming","msg":"Invalid"}`, "Invalid"},
		{`{"error":"Reasoning is supported","msg":"Invalid"}`, "Invalid"},
		{`{"error":"private reasoning data","msg":"Invalid"}`, "Invalid"},
		{`{"errors":{"input":["context_length_exceeded"]}}`, "context_length_exceeded"},
		{`{"error":{"errors":{"input":" CONTEXT_LENGTH_EXCEEDED "}},"msg":"Invalid"}`, "Invalid, context_length_exceeded"},
		{`{"msg":"Bad request","errors":{"input":["private","context_length_exceeded"]}}`, "context_length_exceeded: Bad request"},
		{`{"errors":{"input":["private context_length_exceeded",{"code":"context_length_exceeded"}]}}`, ""},
		{`{"errors":{"input":["Input is too long"]}}`, "input is too long"},
		{`{"msg":"Bad request","errors":{"input":["private","Your input is too long. private"]}}`, "input is too long: Bad request"},
		{`{"error":{"errors":{"input":"Input too large"}}}`, "input too large"},
		{`{"input":"Input is too long","errors":{"input":[{"content":"Input is too long"},"private"]}}`, ""},
		{`{"errors":{"input":["private prompt too long","Explain why input is too long"]}}`, ""},
		{`{"retry_after":"2026-05-18T18:18:30Z","msg":"Busy"}`, "2026-05-18T18:18:30Z: Busy"},
		{`{"error":{"retry_after":1779128310,"message":"Busy"}}`, "2026-05-18T18:18:30Z: Busy"},
		{`{"retry_after":"1779128310000"}`, "2026-05-18T18:18:30Z"},
		{`{"retry_after":"private 2026-05-18 18:18:30 UTC","reset_at":"2026-05-18 18:18:30 UTC"}`, "2026-05-18 18:18:30 UTC"},
		{`{"retry_after":"private","msg":"Busy","input":{"retry_after":1779128310}}`, "Busy"},
		{`{"retry_after":{"input":"private"},"msg":"Busy"}`, "Busy"},
		{`{"error":"Invalid value for reasoning: high","msg":"Bad request"}`, "Invalid value for reasoning: Bad request"},
		{`{"error":"Invalid value for reasoning: private","msg":"Bad request"}`, "Invalid value for reasoning: Bad request"},
		{`{"error":"Invalid value for temperature: high","msg":"Bad request"}`, "Bad request"},
		{`{"errors":{"input":["Maximum context length exceeded"]}}`, "maximum context length exceeded"},
		{`{"msg":"Bad request","errors":{"input":["Maximum context length exceeded. private"]}}`, "maximum context length exceeded: Bad request"},
		{`{"errors":{"input":["Explain maximum context length exceeded","private"]}}`, ""},
		{`{"msg":"Busy","reset":"2026-05-18T18:18:30Z"}`, "2026-05-18T18:18:30Z: Busy"},
		{`{"error":{"message":"Busy","reset":1779128310}}`, "2026-05-18T18:18:30Z: Busy"},
		{`{"reset":"1779128310000","retry_after":"2026-05-18T18:18:30Z"}`, "2026-05-18T18:18:30Z"},
		{`{"reset":"private","msg":"Busy","input":{"reset":1779128310}}`, "Busy"},
		{`{"error":"Invalid reasoning value: high","msg":"Bad request"}`, "Invalid reasoning value: Bad request"},
		{`{"error":"Invalid reasoning value: private","message":"Bad request"}`, "Invalid reasoning value: Bad request"},
		{`{"error":"Reasoning value is invalid. private","msg":"Invalid"}`, "Reasoning value is invalid: Invalid"},
		{`{"error":"Invalid reasoning metadata","msg":"Invalid"}`, "Invalid"},
		{`{"errors":{"input":["Prompt is too long"]}}`, "prompt is too long"},
		{`{"error":{"errors":{"input":"Your prompt is too long. private"}}}`, "prompt is too long"},
		{`{"errors":{"input":["Explain why the prompt is too long","private"]}}`, ""},
		{`{"msg":"Busy","retry_at":"2026-05-18T18:18:30Z"}`, "2026-05-18T18:18:30Z: Busy"},
		{`{"error":{"message":"Busy","retry_at":1779128310}}`, "2026-05-18T18:18:30Z: Busy"},
		{`{"retry_at":"1779128310000","reset":"2026-05-18T18:18:30Z"}`, "2026-05-18T18:18:30Z"},
		{`{"retry_at":"private","msg":"Busy","input":{"retry_at":1779128310}}`, "Busy"},
		{`{"error":"Invalid value for 'reasoning': high","msg":"Bad request"}`, "Invalid value for reasoning: Bad request"},
		{`{"error":"Invalid value for \"reasoning\": private","msg":"Bad request"}`, "Invalid value for reasoning: Bad request"},
		{"{\"error\":\"Unsupported `reasoning`: private\",\"msg\":\"Bad request\"}", "Unsupported reasoning: Bad request"},
		{`{"error":"Invalid value for 'reasoning_mode': high","msg":"Bad request"}`, "Bad request"},
		{`{"errors":{"input":["Prompt too long"]}}`, "prompt too long"},
		{`{"msg":"Bad request","errors":{"input":["Prompt length exceeded. private"]}}`, "prompt length exceeded: Bad request"},
		{`{"errors":{"input":"Your request exceeds maximum length. private"}}`, "request exceeds maximum length"},
		{`{"errors":{"input":["Summarize: Prompt length exceeded","private prompt too long"]}}`, ""},
		{`{"msg":"Busy","retryAfter":"2026-05-18T18:18:30Z"}`, "2026-05-18T18:18:30Z: Busy"},
		{`{"error":{"message":"Busy","retryAfter":1779128310}}`, "2026-05-18T18:18:30Z: Busy"},
		{`{"retryAfter":"1779128310000","retry_after":"2026-05-18T18:18:30Z"}`, "2026-05-18T18:18:30Z"},
		{`{"retryAfter":"private","msg":"Busy","input":{"retryAfter":1779128310}}`, "Busy"},
		{`{"retryAt":1779128310,"msg":"Busy"}`, "2026-05-18T18:18:30Z: Busy"},
		{`{"error":{"resetAt":1779128310,"message":"Busy"}}`, "2026-05-18T18:18:30Z: Busy"},
		{`{"error":"Invalid reasoning: high","msg":"Bad request"}`, "Invalid reasoning: Bad request"},
		{`{"error":"  Invalid 'reasoning' : private","message":"Bad request"}`, "Invalid reasoning: Bad request"},
		{`{"error":"Invalid reasoning metadata: private","msg":"Bad request"}`, "Bad request"},
		{`{"error":"context_length_exceeded: reduce the number of tokens","msg":"Bad request"}`, "context_length_exceeded: Bad request"},
		{`{"errors":{"input":["context_length_exceeded: reduce the number of tokens"]}}`, "context_length_exceeded"},
		{`{"msg":"Bad request","errors":{"input":" CONTEXT_LENGTH_EXCEEDED : private"}}`, "context_length_exceeded: Bad request"},
		{`{"errors":{"prompt":["context_length_exceeded: private"]}}`, "context_length_exceeded"},
		{`{"errors":{"input":["private context_length_exceeded: private","context_length_exceeded_extra: private"]}}`, ""},
		{`{"error":"private_context_length_exceeded: private","msg":"Bad request"}`, "Bad request"},
		{`{"msg":"Busy","rate_limit_reset":"2026-05-18T18:18:30Z"}`, "2026-05-18T18:18:30Z: Busy"},
		{`{"error":{"message":"Busy","rate_limit_reset":1779128310}}`, "2026-05-18T18:18:30Z: Busy"},
		{`{"rate_limit_reset":"1779128310000","reset":"2026-05-18T18:18:30Z"}`, "2026-05-18T18:18:30Z"},
		{`{"rate_limit_reset":"private","msg":"Busy","input":{"rate_limit_reset":1779128310}}`, "Busy"},
		{`{"rateLimitReset":"1779128310000","msg":"Busy"}`, "2026-05-18T18:18:30Z: Busy"},
		{`{"error":{"message":"Busy","rateLimitReset":1779128310}}`, "2026-05-18T18:18:30Z: Busy"},
		{`{"error":"plain error"}`, "plain error"},
		{"bad request", "bad request"},
		{`{"detail":[{"loc":["body","reasoning_effort"],"input":"private","msg":"invalid value"}]}`, "reasoning_effort: invalid value"},
		{`{"message":"invalid value","detail":[{"loc":["body","reasoning_effort"],"input":"private"}]}`, "reasoning_effort: invalid value"},
		{`{"error":{"code":"context_length_exceeded","message":"too many tokens","input":"private"}}`, "context_length_exceeded: too many tokens"},
		{`{"error":{"code":"context_length_exceeded"}}`, "context_length_exceeded"},
		{`{"error":{"type":"context_length_exceeded"}}`, "context_length_exceeded"},
		{`{"type":" CONTEXT_LENGTH_EXCEEDED ","input":"private"}`, "context_length_exceeded"},
		{`{"detail":[{"type":"context_length_exceeded","input":"private"}]}`, "context_length_exceeded"},
		{`{"detail":[{"code":"context_length_exceeded"}]}`, "context_length_exceeded"},
		{`{"detail":{"type":"context_length_exceeded","input":"private"}}`, "context_length_exceeded"},
		{`{"detail":{"code":"context_length_exceeded","msg":"too long"}}`, "context_length_exceeded: too long"},
		{`{"detail":{"param":"reasoning_effort"}}`, "reasoning_effort"},
		{`{"message":"Bad request","detail":{"msg":"prompt too long","input":"private"}}`, "Bad request, prompt too long"},
		{`{"detail":[{"param":" REASONING_EFFORT ","msg":"unsupported","input":"private"}]}`, "reasoning_effort: unsupported"},
		{`{"error":{"detail":{"loc":["body","reasoning_effort"],"msg":"unsupported"}}}`, "reasoning_effort: unsupported"},
		{`{"detail":[{"param":"reasoning_effort"},{"code":"context_length_exceeded"}]}`, "context_length_exceeded"},
		{`{"detail":{"param":42,"type":"private","input":{"param":"reasoning_effort"},"ctx":{"code":"context_length_exceeded"}}}`, ""},
		{`{"message":"Bad request","detail":[{"type":"invalid"},{"code":" CONTEXT_LENGTH_EXCEEDED ","msg":"too long"}]}`, "context_length_exceeded: Bad request, too long"},
		{`{"error":{"detail":[{"type":"context_length_exceeded","msg":"too long"}]}}`, "context_length_exceeded: too long"},
		{`{"detail":[{"loc":["body","reasoning_effort"]},{"type":"context_length_exceeded"}]}`, "context_length_exceeded"},
		{`{"detail":[{"code":400,"type":"private","input":{"type":"context_length_exceeded"},"ctx":{"code":"context_length_exceeded"}}]}`, ""},
		{`{"param":"reasoning_effort"}`, "reasoning_effort"},
		{`{"param":"REASONING_EFFORT","error":{"message":"unsupported","input":"private"}}`, "reasoning_effort: unsupported"},
		{`{"error":{"type":"context_length_exceeded","code":"invalid_request"},"message":"Bad request"}`, "context_length_exceeded: Bad request"},
		{`{"type":"private","param":"private","error":{"type":"private","input":{"param":"reasoning_effort"}}}`, ""},
		{`{"type":400,"param":["reasoning_effort"],"error":{"type":true,"message":"invalid"}}`, "invalid"},
		{`{"code":"context_length_exceeded","error":"bad request","input":"private"}`, "context_length_exceeded: bad request"},
		{`{"error":{"param":"reasoning_effort","message":"unsupported","input":"private"}}`, "reasoning_effort: unsupported"},
		{`{"error":{"param":"reasoning_effort"},"message":"Bad request"}`, "reasoning_effort: Bad request"},
		{`{"code":"CONTEXT_LENGTH_EXCEEDED","message":"context_length_exceeded: too long"}`, "context_length_exceeded: too long"},
		{`{"code":"private","error":{"param":"private","message":"invalid"}}`, "invalid"},
		{`{"code":400,"error":{"param":["private"],"message":"invalid"}}`, "invalid"},
		{`{"error":{"code":"private"},"detail":[{"loc":["body","private"],"input":"reasoning_effort"}]}`, ""},
		{`{"detail":[{"loc":["body","messages",0,"reasoning_effort"]}]}`, ""},
		{"  ", ""},
	} {
		resp := &http.Response{StatusCode: 400, Status: "400 Bad Request", Body: io.NopCloser(strings.NewReader(tt.body))}
		err := c.httpError(resp)
		e, ok := errors.AsType[*Error](err)
		if !ok || e.Message != tt.want || err.Error() != "openai: HTTP 400" {
			t.Errorf("body %q: got %#v, want message %q and redacted error", tt.body, err, tt.want)
		}
	}
}

func TestStreamCollectsTextReasoningAndUsage(t *testing.T) {
	var gotBody map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/chat/completions" || r.Header.Get("Authorization") != "Bearer k" {
			t.Errorf("unexpected request %s auth=%q", r.URL.Path, r.Header.Get("Authorization"))
		}
		_ = json.NewDecoder(r.Body).Decode(&gotBody)
		sse(w,
			`: keep-alive`,
			delta("", "let me think"),
			delta("<thi", ""),
			delta("nk>hidden</think>Hel", ""),
			delta("lo", ""),
			`{"choices":[{"delta":{},"finish_reason":"stop"}],"model":"m1","usage":{"prompt_tokens":10,"completion_tokens":5,"completion_tokens_details":{"reasoning_tokens":3}}}`,
		)
	}))
	defer srv.Close()
	c := NewOpenAI(Config{Name: "t", BaseURL: srv.URL + "/v1", APIKey: "k", Retrier: fastRetrier()})
	var chunks []string
	resp, err := c.Stream(context.Background(), &Request{
		Model: "m1", System: "sys", Messages: []Message{User("hi")}, MaxTokens: 100,
		Schema: &Schema{Name: "my schema", JSON: json.RawMessage(`{"type":"object"}`)},
	}, func(ch Chunk) error { chunks = append(chunks, ch.Text); return nil })
	if err != nil {
		t.Fatal(err)
	}
	if resp.Text != "Hello" {
		t.Errorf("Text = %q, want Hello", resp.Text)
	}
	if resp.Reasoning != "let me thinkhidden" {
		t.Errorf("Reasoning = %q", resp.Reasoning)
	}
	if resp.Usage.InputTokens != 10 || resp.Usage.OutputTokens != 5 || resp.Usage.ReasoningTokens != 3 || resp.Finish != "stop" {
		t.Errorf("resp = %+v", resp)
	}
	if strings.Join(chunks, "") != "Hello" {
		t.Errorf("chunks = %q", chunks)
	}
	rf := gotBody["response_format"].(map[string]any)
	if rf["type"] != "json_schema" || rf["json_schema"].(map[string]any)["name"] != "my_schema" {
		t.Errorf("response_format = %v", rf)
	}
	if gotBody["max_tokens"] != float64(100) {
		t.Errorf("max_tokens = %v", gotBody["max_tokens"])
	}
	msgs := gotBody["messages"].([]any)
	if msgs[0].(map[string]any)["role"] != "system" {
		t.Errorf("first message = %v", msgs[0])
	}
}

func TestUnsupportedSchemaIsFlagged(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = io.WriteString(w, `{"error":{"message":"response_format type json_schema is not supported"}}`)
	}))
	defer srv.Close()
	c := NewOpenAI(Config{Name: "t", BaseURL: srv.URL, Retrier: fastRetrier()})
	_, err := c.Complete(context.Background(), &Request{Model: "m", Schema: &Schema{Name: "x", JSON: json.RawMessage(`{}`)}})
	var le *Error
	if !errors.As(err, &le) || !le.Unsupported || le.Status != 400 {
		t.Fatalf("err = %v, want unsupported Error", err)
	}
}

func TestRetriesRateLimitThenSucceeds(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if calls.Add(1) == 1 {
			w.Header().Set("Retry-After", "0")
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		sse(w, delta("ok", ""))
	}))
	defer srv.Close()
	c := NewOpenAI(Config{Name: "t", BaseURL: srv.URL, Retrier: fastRetrier()})
	resp, err := c.Complete(context.Background(), &Request{Model: "m"})
	if err != nil || resp.Text != "ok" || calls.Load() != 2 {
		t.Fatalf("resp=%v err=%v calls=%d", resp, err, calls.Load())
	}
}

func TestRetryBudgetsAllowFiveAttemptsEach(t *testing.T) {
	for _, tc := range []struct {
		name      string
		statuses  []int
		wantCalls int32
		wantErr   bool
	}{
		{"rate limit succeeds on fifth", []int{429, 429, 429, 429}, 5, false},
		{"rate limit stops at fifth", []int{429, 429, 429, 429, 429}, 5, true},
		{"server error succeeds on fifth", []int{503, 503, 503, 503}, 5, false},
		{"server error stops at fifth", []int{503, 503, 503, 503, 503}, 5, true},
		{"rate limits and server errors are independent", []int{429, 503, 429, 503, 429, 503, 429, 503}, 9, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var calls atomic.Int32
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				i := int(calls.Add(1)) - 1
				if i < len(tc.statuses) {
					w.WriteHeader(tc.statuses[i])
					fmt.Fprint(w, `{"error":{"message":"try later"}}`)
					return
				}
				sse(w, delta("ok", ""))
			}))
			defer srv.Close()
			rt := DefaultRetrier()
			rt.MaxRateLimitRetries = 4 // explicit five-attempt fixture budget
			rt.InitialBackoff, rt.MaxBackoff = time.Millisecond, time.Millisecond
			c := NewOpenAI(Config{Name: "fixture", BaseURL: srv.URL, Retrier: rt})
			waits := 0
			ctx := OnRateLimit(context.Background(), func(RateLimit) func() {
				waits++
				return func() {}
			})
			resp, err := c.Complete(ctx, &Request{Model: "fixture"})
			if calls.Load() != tc.wantCalls || (err != nil) != tc.wantErr {
				t.Fatalf("calls=%d err=%v", calls.Load(), err)
			}
			if !tc.wantErr && resp.Text != "ok" {
				t.Fatalf("response=%+v", resp)
			}
			if waits > 4 {
				t.Fatalf("waited %d times for rate limits", waits)
			}
		})
	}
}

func TestJSONRepairsHaveIndependentProviderRetries(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		n := calls.Add(1)
		if n%5 != 0 {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		if n < 25 {
			sse(w, delta("bad JSON", ""))
			return
		}
		sse(w, delta(`{"ok":true}`, ""))
	}))
	defer srv.Close()
	rt := DefaultRetrier()
	rt.InitialBackoff, rt.MaxBackoff = time.Millisecond, time.Millisecond
	c := NewOpenAI(Config{Name: "fixture", BaseURL: srv.URL, Retrier: rt})
	var out struct {
		OK bool `json:"ok"`
	}
	_, err := CompleteJSON(context.Background(), Binding{Provider: c}, Request{
		Schema: &Schema{Name: "fixture", JSON: json.RawMessage(`{"type":"object"}`)},
	}, &out)
	if err != nil || !out.OK || calls.Load() != 25 {
		t.Fatalf("ok=%v calls=%d err=%v", out.OK, calls.Load(), err)
	}
}

// TestWaitsOutRateLimits: 429s are retried at the time their message names
// ("Try again at …"), up to four retries. Each wait is reported,
// so callers can tell.
func TestWaitsOutRateLimits(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if calls.Add(1) <= 4 {
			reset := time.Now().Add(40 * time.Millisecond).UTC().Format(time.RFC3339Nano)
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusTooManyRequests)
			fmt.Fprintf(w, `{"error":{"message":"Rate limit exceeded. Try again at %s."}}`, reset)
			return
		}
		sse(w, delta("ok", ""))
	}))
	defer srv.Close()
	rt := fastRetrier()
	rt.MaxRetries = 4
	rt.MaxRetryAfter, rt.MaxRateLimitWait = time.Second, time.Second
	c := NewOpenAI(Config{Name: "fixture", BaseURL: srv.URL, Retrier: rt})
	var waits []RateLimit
	ctx := OnRateLimit(context.Background(), func(rl RateLimit) func() {
		waits = append(waits, rl)
		return func() {}
	})
	resp, err := c.Complete(ctx, &Request{Model: "m"})
	if err != nil || resp.Text != "ok" || calls.Load() != 5 {
		t.Fatalf("resp=%v err=%v calls=%d", resp, err, calls.Load())
	}
	if len(waits) != 4 || waits[0].Provider != "fixture" || waits[0].Wait < 20*time.Millisecond || waits[0].Wait > 40*time.Millisecond {
		t.Errorf("waits = %+v", waits)
	}
}

// TestGivesUpWhenTheWaitBudgetIsSpent: a call rate limited for longer than
// MaxRateLimitWait fails with the provider's message and how long it waited.
func TestGivesUpWhenTheWaitBudgetIsSpent(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusTooManyRequests)
		fmt.Fprint(w, `{"error":{"message":"Rate limit exceeded. Please try again in a moment."}}`)
	}))
	defer srv.Close()
	rt := fastRetrier()
	rt.MaxRetries = 4
	rt.MaxRateLimitWait = 3 * time.Millisecond
	c := NewOpenAI(Config{Name: "fixture", BaseURL: srv.URL, Retrier: rt})
	_, err := c.Complete(context.Background(), &Request{Model: "m"})
	var le *Error
	if !errors.As(err, &le) || le.Status != http.StatusTooManyRequests || !strings.Contains(err.Error(), "HTTP 429: rate limited (still rate limited after waiting") || strings.Contains(err.Error(), "Rate limit exceeded") {
		t.Fatalf("err = %v", err)
	}
	if calls.Load() >= 5 {
		t.Errorf("time budget did not end retries early: %d calls", calls.Load())
	}
}

func TestDropsReasoningEffortWhenRejected(t *testing.T) {
	for _, rejection := range []struct {
		status int
		body   string
	}{
		{http.StatusBadRequest, `{"error":{"message":"Unrecognized request argument: reasoning_effort"}}`},
		{http.StatusBadRequest, `{"error":{"message":"unsupported","param":"reasoning_effort","input":"private"}}`},
		{http.StatusBadRequest, `{"param":"reasoning_effort"}`},
		{http.StatusUnprocessableEntity, `{"detail":[{"loc":["body","reasoning_effort"],"msg":"invalid value","input":"private"}]}`},
	} {
		t.Run(http.StatusText(rejection.status), func(t *testing.T) {
			var sawEffort []bool
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var b map[string]any
				_ = json.NewDecoder(r.Body).Decode(&b)
				_, has := b["reasoning_effort"]
				sawEffort = append(sawEffort, has)
				if has {
					w.WriteHeader(rejection.status)
					_, _ = io.WriteString(w, rejection.body)
					return
				}
				sse(w, delta("fine", ""))
			}))
			defer srv.Close()
			c := NewOpenAI(Config{Name: "t", BaseURL: srv.URL, Retrier: fastRetrier()})
			resp, err := c.Complete(context.Background(), &Request{Model: "m", ReasoningEffort: "high"})
			if err != nil || resp.Text != "fine" {
				t.Fatalf("resp=%v err=%v", resp, err)
			}
			if len(sawEffort) != 2 || !sawEffort[0] || sawEffort[1] {
				t.Errorf("sawEffort = %v", sawEffort)
			}
		})
	}
}

func TestNonStreamingServer(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"model":"m","choices":[{"message":{"content":"<think>a</think>answer"},"finish_reason":"stop"}],"usage":{"prompt_tokens":1,"completion_tokens":2}}`)
	}))
	defer srv.Close()
	c := NewOpenAI(Config{Name: "t", BaseURL: srv.URL, Retrier: fastRetrier()})
	resp, err := c.Complete(context.Background(), &Request{Model: "m"})
	if err != nil || resp.Text != "answer" || resp.Reasoning != "a" || resp.Usage.OutputTokens != 2 {
		t.Fatalf("resp=%+v err=%v", resp, err)
	}
}

func TestAzureAuthAndVersion(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("api-key") != "az" || r.URL.Query().Get("api-version") != "2024-10-21" {
			t.Errorf("auth=%q version=%q", r.Header.Get("api-key"), r.URL.Query().Get("api-version"))
		}
		sse(w, delta("x", ""))
	}))
	defer srv.Close()
	c := NewOpenAI(Config{Name: "az", BaseURL: srv.URL, APIKey: "az", AuthStyle: "api-key", APIVersion: "2024-10-21", Retrier: fastRetrier()})
	if _, err := c.Complete(context.Background(), &Request{Model: "m"}); err != nil {
		t.Fatal(err)
	}
}

func TestIdleTimeoutAborts(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprintf(w, "data: %s\n\n", delta("a", ""))
		w.(http.Flusher).Flush()
		<-r.Context().Done()
	}))
	defer srv.Close()
	c := NewOpenAI(Config{Name: "t", BaseURL: srv.URL, IdleTimeout: 50 * time.Millisecond, Retrier: fastRetrier()})
	start := time.Now()
	_, err := c.Complete(context.Background(), &Request{Model: "m"})
	if err == nil || !strings.Contains(err.Error(), "no data") {
		t.Fatalf("err = %v, want idle timeout", err)
	}
	if time.Since(start) > 2*time.Second {
		t.Errorf("idle abort took %s", time.Since(start))
	}
}

func TestThinkSplitter(t *testing.T) {
	cases := []struct {
		chunks        []string
		text, reasons string
	}{
		{[]string{"plain"}, "plain", ""},
		{[]string{"<think>r</think>t"}, "t", "r"},
		{[]string{"<", "think", ">r</th", "ink>t"}, "t", "r"},
		{[]string{"a < b"}, "a < b", ""},
		{[]string{"x<"}, "x<", ""},
		{[]string{"  <think>r</think>t"}, "t", "r"},
		{[]string{"a <think>x</think> b"}, "a <think>x</think> b", ""},
		{[]string{"<think>r</think>", `{"s":"<think>k</think>"}`}, `{"s":"<think>k</think>"}`, "r"},
	}
	for _, c := range cases {
		var s thinkSplitter
		var gt, gr strings.Builder
		for _, ch := range c.chunks {
			t1, r1 := s.feed(ch)
			gt.WriteString(t1)
			gr.WriteString(r1)
		}
		t1, r1 := s.flush()
		gt.WriteString(t1)
		gr.WriteString(r1)
		if gt.String() != c.text || gr.String() != c.reasons {
			t.Errorf("%q → text %q reasoning %q, want %q %q", c.chunks, gt.String(), gr.String(), c.text, c.reasons)
		}
	}
}

func TestMultimodalRequestBody(t *testing.T) {
	var gotBody map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&gotBody)
		sse(w, delta("seen", ""))
	}))
	defer srv.Close()
	c := NewOpenAI(Config{Name: "t", BaseURL: srv.URL, Retrier: fastRetrier()})
	img := []byte{0x89, 'P', 'N', 'G'}
	pdf := []byte("%PDF-1.7")
	resp, err := c.Complete(context.Background(), &Request{Model: "m", Messages: []Message{
		User("plain"),
		UserWith("What is on this receipt?", ImagePart(MediaPNG, img), PDFPart("receipt.pdf", pdf)),
	}})
	if err != nil || resp.Text != "seen" {
		t.Fatalf("resp=%v err=%v", resp, err)
	}
	msgs := gotBody["messages"].([]any)
	if msgs[0].(map[string]any)["content"] != "plain" {
		t.Errorf("plain message = %v", msgs[0])
	}
	parts := msgs[1].(map[string]any)["content"].([]any)
	want := []map[string]any{
		{"type": "text", "text": "What is on this receipt?"},
		{"type": "image_url", "image_url": map[string]any{"url": "data:image/png;base64,iVBORw=="}},
		{"type": "file", "file": map[string]any{"filename": "receipt.pdf", "file_data": "data:application/pdf;base64,JVBERi0xLjc="}},
	}
	if len(parts) != len(want) {
		t.Fatalf("parts = %v", parts)
	}
	for i := range want {
		got, _ := json.Marshal(parts[i])
		exp, _ := json.Marshal(want[i])
		if string(got) != string(exp) {
			t.Errorf("part %d = %s, want %s", i, got, exp)
		}
	}
}

func TestRejectsUnsupportedImageType(t *testing.T) {
	c := NewOpenAI(Config{Name: "t", BaseURL: "http://127.0.0.1:1", Retrier: fastRetrier()})
	_, err := c.Complete(context.Background(), &Request{Model: "m", Messages: []Message{
		UserWith("x", ImagePart("image/tiff", []byte{1})),
	}})
	if err == nil || !strings.Contains(err.Error(), "image/tiff") {
		t.Fatalf("err = %v", err)
	}
}

func TestDefaultsForOpenAI(t *testing.T) {
	c := NewOpenAI(Config{})
	if c.cfg.BaseURL != DefaultBaseURL || c.cfg.MaxTokensField != "max_completion_tokens" {
		t.Errorf("cfg = %+v", c.cfg)
	}
	if NewOpenAI(Config{BaseURL: "http://localhost:11434/v1"}).cfg.MaxTokensField != "max_tokens" {
		t.Error("compatible servers default to max_tokens")
	}
}

func TestTruncatedStreamIsAnError(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		if calls.Add(1) == 1 {
			// closes cleanly without [DONE] or a finish reason, before any output
			return
		}
		fmt.Fprintf(w, "data: %s\n\n", delta("partial", ""))
	}))
	defer srv.Close()
	c := NewOpenAI(Config{Name: "t", BaseURL: srv.URL, Retrier: fastRetrier()})
	_, err := c.Complete(context.Background(), &Request{Model: "m"})
	if err == nil || !strings.Contains(err.Error(), "before the reply was complete") {
		t.Fatalf("err = %v", err)
	}
	// the empty first stream was retried; the partial one was not
	if calls.Load() != 2 {
		t.Errorf("calls = %d", calls.Load())
	}
}

func TestCancelDuringRetryWaitReportsCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.AfterFunc(50*time.Millisecond, cancel) // during the one-second backoff
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer srv.Close()
	rt := fastRetrier()
	rt.InitialBackoff, rt.MaxBackoff = time.Second, time.Second
	c := NewOpenAI(Config{Name: "t", BaseURL: srv.URL, Retrier: rt})
	_, err := c.Complete(ctx, &Request{Model: "m"})
	var le *Error
	if !errors.Is(err, context.Canceled) || !errors.As(err, &le) || le.Status != http.StatusServiceUnavailable {
		t.Fatalf("err = %v", err)
	}
}

func TestCallbackErrorIsNotRetried(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		sse(w, delta("a", ""), delta("b", ""))
	}))
	defer srv.Close()
	c := NewOpenAI(Config{Name: "t", BaseURL: srv.URL, Retrier: fastRetrier()})
	stop := &Error{Provider: "caller", Status: http.StatusServiceUnavailable, Message: "stop"}
	_, err := c.Stream(context.Background(), &Request{Model: "m"}, func(Chunk) error { return stop })
	if !errors.Is(err, stop) || calls.Load() != 1 {
		t.Fatalf("err=%v calls=%d", err, calls.Load())
	}
}

func TestMalformedStreamEvent(t *testing.T) {
	for _, first := range []string{delta("hello", ""), `{"choices":[{"delta":{"tool_calls":[{"id":"a","function":{"name":"f","arguments":"{"}}]}}]}`} {
		var calls atomic.Int32
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			calls.Add(1)
			sse(w, "", ": keep-alive", first, `{"choices":[`, delta("partial", ""))
		}))
		t.Cleanup(srv.Close)
		c := NewOpenAI(Config{BaseURL: srv.URL, Retrier: fastRetrier()})
		partial, err := c.Complete(t.Context(), &Request{Model: "m"})
		if partial == nil || (partial.Text != "hello" && (len(partial.ToolCalls) != 1 || partial.ToolCalls[0].Arguments != "{")) {
			t.Fatalf("lost received fragments: %+v", partial)
		}
		var se *streamError
		if !errors.As(err, &se) || !se.started || calls.Load() != 1 {
			t.Fatalf("err=%v calls=%d", err, calls.Load())
		}
	}
}

func TestMalformedStreamBeforeOutputCanRetry(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if calls.Add(1) == 1 {
			sse(w, "broken")
			return
		}
		sse(w, delta("ok", ""))
	}))
	defer srv.Close()
	c := NewOpenAI(Config{BaseURL: srv.URL, Retrier: fastRetrier()})
	out, err := c.Complete(t.Context(), &Request{Model: "m"})
	if err != nil || out.Text != "ok" || calls.Load() != 2 {
		t.Fatal(out, err, calls.Load())
	}
}

func TestOpenAIRefusal(t *testing.T) {
	for _, stream := range []bool{false, true} {
		var calls atomic.Int32
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			calls.Add(1)
			if stream {
				sse(w, `{"choices":[{"delta":{"content":null,"refusal":"sensitive"},"finish_reason":"stop"}]}`)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprint(w, `{"choices":[{"message":{"refusal":"sensitive","content":null},"finish_reason":"stop"}]}`)
		}))
		t.Cleanup(srv.Close)
		c := Bind(NewOpenAI(Config{BaseURL: srv.URL, Retrier: fastRetrier()}), ModelInfo{ID: "m", Caps: Caps{JSONSchema: true}})
		_, textErr := c.Text(t.Context(), "hi")
		_, _, jsonErr := JSON[structuredValue](t.Context(), c, structuredRequest())
		for _, err := range []error{textErr, jsonErr} {
			var le *Error
			if !errors.As(err, &le) || !strings.Contains(le.Message, "refusal") || strings.Contains(err.Error(), "sensitive") {
				t.Fatal(err)
			}
		}
		if calls.Load() != 2 {
			t.Fatal("retried refused generation", calls.Load())
		}
	}
}

func TestInvalidSchemaDoesNotDowngrade(t *testing.T) {
	for _, tc := range []struct {
		status  int
		message string
	}{
		{400, "Invalid schema for response_format"},
		{422, "tools.0.input_schema: unsupported keyword in schema"},
		{400, "output_config.format: invalid JSON schema"},
		{422, "schema property pattern is not supported"},
		{400, "response_format: unsupported keyword pattern in schema"},
	} {
		var calls atomic.Int32
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if calls.Add(1) == 1 {
				w.WriteHeader(tc.status)
				fmt.Fprint(w, tc.message)
				return
			}
			body, _ := io.ReadAll(r.Body)
			if !strings.Contains(string(body), `"type":"json_schema"`) {
				t.Error("schema dropped")
			}
			sse(w, delta(`{"value":7}`, ""))
		}))
		t.Cleanup(srv.Close)
		c := Bind(NewOpenAI(Config{BaseURL: srv.URL}), ModelInfo{ID: "m", Caps: Caps{JSONSchema: true, JSONMode: true}})
		_, _, err := JSON[structuredValue](t.Context(), c, structuredRequest())
		var le *Error
		if !errors.As(err, &le) || le.Unsupported || !c.Caps().JSONSchema || calls.Load() != 1 {
			t.Fatal(tc.message, err, calls.Load())
		}
		if got, _, err := JSON[structuredValue](t.Context(), c, structuredRequest()); err != nil || got.Value != 7 {
			t.Fatal(got, err)
		}
	}
}

func TestReasoningFailureRetainsUsage(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if calls.Add(1) == 1 {
			sse(w, delta("", "thinking"), `{"usage":{"completion_tokens":9}}`)
			return
		}
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer srv.Close()
	c := Bind(NewOpenAI(Config{BaseURL: srv.URL}), ModelInfo{ID: "m", Efforts: []string{"high", "low"}})
	req := structuredRequest()
	req.Reasoning = Reasoning{Effort: "high", Fallback: true}
	_, u, err := JSON[structuredValue](t.Context(), c, req)
	if err == nil || u.Calls != 1 || u.Total() != 9 || calls.Load() != 2 {
		t.Fatal(u, err, calls.Load())
	}
}

type doneTransport struct{}

func (doneTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	_ = req.Body.Close()
	data := "data: " + delta("complete", "") + "\n\ndata: [DONE]\n\n"
	body := io.MultiReader(strings.NewReader(data), iotest.ErrReader(io.ErrUnexpectedEOF))
	return &http.Response{StatusCode: 200, Body: io.NopCloser(iotest.DataErrReader(body)), Request: req}, nil
}

func TestStreamDoneWithReadError(t *testing.T) {
	c := NewOpenAI(Config{HTTPClient: &http.Client{Transport: doneTransport{}}})
	resp, err := c.Complete(t.Context(), &Request{Model: "m", Messages: []Message{User("hello")}})
	if err != nil || resp.Text != "complete" {
		t.Fatalf("got %+v, %v", resp, err)
	}
}
