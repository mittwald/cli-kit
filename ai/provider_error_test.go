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
