package ai

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/mittwald/cli-kit/ai/openai"
)

func TestHTTPErrorLargeAndIncompleteJSON(t *testing.T) {
	c := NewOpenAI(Config{})
	prefix := `{"input":"private` + strings.Repeat("x", 64<<10)
	for _, tt := range []struct{ name, body, want string }{
		{"large", prefix + `","detail":"prompt too long"}`, "prompt too long"},
		{"incomplete", prefix, ""},
		{"bracketed text", "[BadRequest] prompt too long", "[BadRequest] prompt too long"},
		{"bracketed code", "[rate_limit-429] try again in 1s", "[rate_limit-429] try again in 1s"},
		{"bracketed JSON", `[BadRequest] {"input":"private","message":"prompt too long"}`, "prompt too long"},
		{"bracketed incomplete JSON", "[BadRequest] " + prefix, ""},
		{"array", `[{"input":"private","message":"invalid"}]`, "invalid"},
		{"incomplete array", `[{"input":"private"`, ""},
		{"array with trailing data", `[true] private`, ""},
		{"malformed array", `[BadRequest, "private"]`, ""},
		{"unknown", `{"input":"private"}`, ""},
		{"over limit", prefix + strings.Repeat("x", 16<<20) + `","detail":"invalid"}`, ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			resp := &http.Response{StatusCode: 400, Body: io.NopCloser(strings.NewReader(tt.body))}
			err := c.httpError(resp)
			e, ok := errors.AsType[*Error](err)
			if !ok || e.Message != tt.want || strings.Contains(err.Error(), "private") {
				t.Fatalf("got %.80v, want only %q", e, tt.want)
			}
		})
	}
}

func TestBareJSONErrorOnSuccessfulStream(t *testing.T) {
	for _, provider := range []string{"openai", "openai-sse", "anthropic", "raw"} {
		t.Run(provider, func(t *testing.T) {
			var calls atomic.Int32
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				calls.Add(1)
				if provider == "openai-sse" {
					w.Header().Set("Content-Type", "text/event-stream")
				} else {
					w.Header().Set("Content-Type", "application/json")
				}
				_, _ = io.WriteString(w, `{"error":{"message":"private invalid parameter"}}`+"\n")
			}))
			defer srv.Close()
			cfg := Config{BaseURL: srv.URL, Retrier: fastRetrier()}
			endpoint := NewOpenAI(cfg)
			if provider == "anthropic" {
				endpoint = NewAnthropic(cfg)
			}
			var err error
			var message string
			if provider == "raw" {
				stream, openErr := endpoint.OpenStreamWith(t.Context(), openai.ChatCompletionRequest{}, nil)
				if openErr != nil {
					t.Fatal(openErr)
				}
				defer stream.Close()
				_, err = stream.Recv()
				if e, ok := errors.AsType[*openai.StreamError](err); ok {
					message = e.Message
				}
			} else {
				_, err = endpoint.Complete(t.Context(), &Request{Model: "m", Messages: []Message{User("hello")}})
				if e, ok := errors.AsType[*Error](err); ok {
					message = e.Message
				}
			}
			if calls.Load() != 1 || message != "private invalid parameter" || err == nil || strings.Contains(err.Error(), "private") {
				t.Fatalf("requests=%d, error=%v, message=%q", calls.Load(), err, message)
			}
		})
	}
}

func TestMixedIndentationStream(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = io.WriteString(w, "data: "+delta("first", "")+"\n\n  data: "+delta(" middle", "")+"\n\ndata: "+delta(" last", "")+"\n\n\tdata: [DONE]\n\n")
	}))
	defer srv.Close()
	c := NewOpenAI(Config{BaseURL: srv.URL, Retrier: fastRetrier()})
	resp, err := c.Complete(t.Context(), &Request{Model: "m", Messages: []Message{User("hello")}})
	if err != nil || resp.Text != "first middle last" {
		t.Fatalf("resp=%+v err=%v", resp, err)
	}
}

func TestStreamArrayErrorMessage(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		sse(w, `{"error":{"message":["private", "invalid parameter"],"input":"secret"}}`)
	}))
	defer srv.Close()
	c := NewOpenAI(Config{BaseURL: srv.URL, Retrier: fastRetrier()})
	_, err := c.Complete(t.Context(), &Request{Model: "m", Messages: []Message{User("hello")}})
	e, ok := errors.AsType[*Error](err)
	if !ok || e.Message != "private, invalid parameter" || strings.Contains(err.Error(), "private") {
		t.Fatalf("got %v, want a redacted provider error", err)
	}
}

func TestStreamKeepsFinishedReplyWithTruncatedTrailer(t *testing.T) {
	for _, trailer := range []string{
		`{"id":"id","choices":[],"usage":{"total_tokens":`,
		`{"choices":[],"usag`,
		`{"usage":{},"model":"cut`,
		`{"usage":{},"created":1734`,
		`{"choices":[],"model":"cut`,
		"[DON",
	} {
		t.Run(trailer, func(t *testing.T) {
			var calls atomic.Int32
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				calls.Add(1)
				w.Header().Set("Content-Type", "text/event-stream")
				_, _ = io.WriteString(w, `data: {"choices":[{"delta":{"content":"ok"},"finish_reason":"stop"}]}

data: `+trailer)
			}))
			defer srv.Close()
			c := NewOpenAI(Config{BaseURL: srv.URL, Retrier: fastRetrier()})
			resp, err := c.Complete(t.Context(), &Request{Model: "m"})
			if err != nil || resp == nil || resp.Text != "ok" || resp.Finish != "stop" || calls.Load() != 1 {
				t.Fatalf("resp=%+v err=%v calls=%d", resp, err, calls.Load())
			}
		})
	}
}
