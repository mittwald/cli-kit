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
)

func sseServer(t *testing.T, stopReason string, body *map[string]any) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/messages" {
			http.NotFound(w, r)
			return
		}
		if body != nil {
			raw, _ := io.ReadAll(r.Body)
			_ = json.Unmarshal(raw, body)
		}
		w.Header().Set("Content-Type", "text/event-stream")
		events := []string{
			`{"type":"message_start","message":{"id":"msg_1","type":"message","role":"assistant","model":"claude-opus-5-5","content":[],"stop_reason":null,"usage":{"input_tokens":10,"cache_read_input_tokens":90,"output_tokens":1}}}`,
			`{"type":"content_block_start","index":0,"content_block":{"type":"thinking","thinking":"","signature":""}}`,
			`{"type":"content_block_delta","index":0,"delta":{"type":"thinking_delta","thinking":"pondering"}}`,
			`{"type":"content_block_stop","index":0}`,
			`{"type":"content_block_start","index":1,"content_block":{"type":"text","text":""}}`,
			`{"type":"content_block_delta","index":1,"delta":{"type":"text_delta","text":"Hel"}}`,
			`{"type":"content_block_delta","index":1,"delta":{"type":"text_delta","text":"lo"}}`,
			`{"type":"content_block_stop","index":1}`,
			fmt.Sprintf(`{"type":"message_delta","delta":{"stop_reason":%q},"usage":{"output_tokens":5}}`, stopReason),
			`{"type":"message_stop"}`,
		}
		for _, e := range events {
			var typ struct{ Type string }
			_ = json.Unmarshal([]byte(e), &typ)
			fmt.Fprintf(w, "event: %s\ndata: %s\n\n", typ.Type, e)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestAnthropicStream(t *testing.T) {
	var body map[string]any
	srv := sseServer(t, "end_turn", &body)
	c := NewAnthropic(Config{Name: "claude", APIKey: "k", BaseURL: srv.URL, MaxRetries: 1})
	var text, thinking strings.Builder
	resp, err := c.Stream(context.Background(), &Request{
		Model: "claude-opus-5-5", System: "be brief", Messages: []Message{User("hi")},
		Schema: &Schema{Name: "x", JSON: json.RawMessage(`{"type":"object","properties":{"items":{"type":"array","maxItems":3,"items":{"type":"object","properties":{"a":{"type":"string"}}}}},"required":["items"]}`)},
	}, func(ch Chunk) error {
		text.WriteString(ch.Text)
		thinking.WriteString(ch.Reasoning)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if resp.Text != "Hello" || text.String() != "Hello" || thinking.String() != "pondering" || resp.Reasoning != "pondering" {
		t.Errorf("resp=%+v text=%q thinking=%q", resp, text.String(), thinking.String())
	}
	if resp.Usage.InputTokens != 100 || resp.Usage.CachedInputTokens != 90 || resp.Usage.OutputTokens != 5 {
		t.Errorf("usage = %+v", resp.Usage)
	}
	sys := body["system"].([]any)[0].(map[string]any)
	if sys["cache_control"] == nil {
		t.Errorf("system prompt not cached: %v", sys)
	}
	format := body["output_config"].(map[string]any)["format"].(map[string]any)
	schema := format["schema"].(map[string]any)
	if schema["additionalProperties"] != false {
		t.Errorf("top-level schema not strict: %v", schema)
	}
	items := schema["properties"].(map[string]any)["items"].(map[string]any)
	if _, has := items["maxItems"]; has {
		t.Errorf("maxItems not stripped: %v", items)
	}
	if items["items"].(map[string]any)["additionalProperties"] != false {
		t.Errorf("nested object not strict: %v", items)
	}
	if _, has := body["temperature"]; has {
		t.Error("temperature sent")
	}
	if _, has := body["fallbacks"]; has {
		t.Error("fallbacks sent to a non-Anthropic base URL")
	}
}

func TestAnthropicRetriesOnlyTruncatedEventsBeforeOutput(t *testing.T) {
	const partial = `data: {"type":"content_block_delta","delta":`
	const output = `data: {"type":"content_block_delta","delta":{"text":"hi"}}` + "\n\n"
	for _, tt := range []struct {
		name string
		body string
		want int32
	}{
		{"before output", partial, 2},
		{"after output", output + partial, 1},
		{"malformed complete event", partial + "\n\n", 1},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var calls atomic.Int32
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				calls.Add(1)
				w.Header().Set("Content-Type", "text/event-stream")
				_, _ = io.WriteString(w, tt.body)
			}))
			defer srv.Close()
			rt := fastRetrier()
			rt.MaxRetries = 1
			c := NewAnthropic(Config{BaseURL: srv.URL, Retrier: rt})
			_, err := c.Complete(t.Context(), &Request{Model: "m", Messages: []Message{User("hi")}})
			if err == nil || calls.Load() != tt.want {
				t.Fatalf("got %d calls and %v, want %d calls and an error", calls.Load(), err, tt.want)
			}
		})
	}
}

func TestAnthropicTemperature(t *testing.T) {
	for _, tc := range []struct {
		name    string
		tuning  *float64
		request *float64
		want    float64
	}{
		{"model default", nil, nil, 0.7},
		{"router override", new(0.3), nil, 0.3},
		{"request override", new(0.3), new(0.5), 0.5},
		{"explicit zero", new(0.3), new(0.0), 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var body map[string]any
			srv := sseServer(t, "end_turn", &body)
			c := NewAnthropic(Config{BaseURL: srv.URL})
			router, err := NewRouter(map[string]Provider{"anthropic": c},
				map[string]ModelInfo{"anthropic/m": {Params: Params{Temperature: new(0.7)}}},
				map[Role]string{"writer": "anthropic/m"})
			if err != nil {
				t.Fatal(err)
			}
			router.Tune(map[Role]Tuning{"writer": {Params: Params{Temperature: tc.tuning}}})
			b, err := router.For("writer")
			if err != nil {
				t.Fatal(err)
			}
			req := &Request{Messages: []Message{User("hi")}, Temperature: tc.request}
			b.Prepare(req)
			if _, err := b.Provider.Complete(t.Context(), req); err != nil {
				t.Fatal(err)
			}
			if got := body["temperature"]; got != tc.want {
				t.Errorf("temperature = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestAnthropicRefusal(t *testing.T) {
	srv := sseServer(t, "refusal", nil)
	c := NewAnthropic(Config{Name: "claude", APIKey: "k", BaseURL: srv.URL, MaxRetries: 1})
	_, err := c.Complete(context.Background(), &Request{Model: "claude-opus-5-5", Messages: []Message{User("x")}})
	var le *Error
	if !errors.As(err, &le) || !strings.Contains(le.Message, "refusal") {
		t.Fatalf("err = %v", err)
	}
}

func TestAnthropicBadRequestUnsupported(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		_, _ = io.WriteString(w, `{"type":"error","error":{"type":"invalid_request_error","message":"output_config.format: schema feature not supported"}}`)
	}))
	defer srv.Close()
	c := NewAnthropic(Config{Name: "claude", APIKey: "k", BaseURL: srv.URL, MaxRetries: 1})
	_, err := c.Complete(context.Background(), &Request{Model: "m", Messages: []Message{User("x")}})
	var le *Error
	if !errors.As(err, &le) || !le.Unsupported || le.Status != 400 {
		t.Fatalf("err = %#v", err)
	}
}

func TestAnthropicFallbacksOnlyForSupportedModels(t *testing.T) {
	c := NewAnthropic(Config{Name: "claude", APIKey: "k"})
	cases := map[string]bool{"claude-opus-5-5": true, "claude-sonnet-5-5": true, "claude-fable-5-1": true, "claude-haiku-5-5": false, "claude-sonnet-4-6": false}
	for m, want := range cases {
		if got := c.fallbacks(m); got != want {
			t.Errorf("fallbacks(%s) = %v, want %v", m, got, want)
		}
	}
	if NewAnthropic(Config{NoFallbacks: true}).fallbacks("claude-opus-5-5") {
		t.Error("NoFallbacks ignored")
	}
}

func TestAnthropicMultimodalContentBlocks(t *testing.T) {
	var body map[string]any
	srv := sseServer(t, "end_turn", &body)
	c := NewAnthropic(Config{Name: "claude", APIKey: "k", BaseURL: srv.URL, MaxRetries: 1})
	_, err := c.Complete(context.Background(), &Request{Model: "claude-sonnet-5-5", Messages: []Message{
		UserWith("Read this", ImagePart(MediaJPEG, []byte{0xff, 0xd8, 0xff}), PDFPart("plan.pdf", []byte("%PDF-1.7"))),
	}})
	if err != nil {
		t.Fatal(err)
	}
	content := body["messages"].([]any)[0].(map[string]any)["content"].([]any)
	if len(content) != 3 {
		t.Fatalf("content = %v", content)
	}
	text := content[0].(map[string]any)
	img := content[1].(map[string]any)
	doc := content[2].(map[string]any)
	if text["type"] != "text" || text["text"] != "Read this" {
		t.Errorf("text block = %v", text)
	}
	src := img["source"].(map[string]any)
	if img["type"] != "image" || src["type"] != "base64" || src["media_type"] != "image/jpeg" || src["data"] != "/9j/" {
		t.Errorf("image block = %v", img)
	}
	dsrc := doc["source"].(map[string]any)
	if doc["type"] != "document" || doc["title"] != "plan.pdf" || dsrc["type"] != "base64" || dsrc["media_type"] != "application/pdf" || dsrc["data"] != "JVBERi0xLjc=" {
		t.Errorf("document block = %v", doc)
	}
}

func TestAnthropicStrictSchemaRecursesIntoCompositions(t *testing.T) {
	var in map[string]any
	_ = json.Unmarshal([]byte(`{"type":"object","properties":{
		"v":{"anyOf":[{"type":"object","properties":{"a":{"type":"string","maxLength":3}}},{"type":"null"}]},
		"e":{"enum":[{"type":"object","pattern":"keep"}]}
	},"$defs":{"pattern":{"type":"object"}}}`), &in)
	out := strictSchema(in)
	props := out["properties"].(map[string]any)
	branch := props["v"].(map[string]any)["anyOf"].([]any)[0].(map[string]any)
	if branch["additionalProperties"] != false {
		t.Errorf("anyOf branch not strict: %v", branch)
	}
	if _, has := branch["properties"].(map[string]any)["a"].(map[string]any)["maxLength"]; has {
		t.Errorf("maxLength kept in branch: %v", branch)
	}
	lit := props["e"].(map[string]any)["enum"].([]any)[0].(map[string]any)
	if lit["pattern"] != "keep" || lit["additionalProperties"] != nil {
		t.Errorf("enum literal changed: %v", lit)
	}
	if def, ok := out["$defs"].(map[string]any)["pattern"].(map[string]any); !ok || def["additionalProperties"] != false {
		t.Errorf("$defs entry named like a keyword lost: %v", out["$defs"])
	}
}

func TestAnthropicTruncatedStreamIsAnError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		for _, e := range []string{
			`{"type":"message_start","message":{"id":"msg_1","type":"message","role":"assistant","model":"m","content":[],"stop_reason":null,"usage":{"input_tokens":1,"output_tokens":1}}}`,
			`{"type":"content_block_start","index":0,"content_block":{"type":"text","text":""}}`,
			`{"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"part"}}`,
		} {
			var typ struct{ Type string }
			_ = json.Unmarshal([]byte(e), &typ)
			fmt.Fprintf(w, "event: %s\ndata: %s\n\n", typ.Type, e)
		}
	}))
	defer srv.Close()
	c := NewAnthropic(Config{Name: "claude", APIKey: "k", BaseURL: srv.URL, MaxRetries: 1})
	_, err := c.Complete(context.Background(), &Request{Model: "m", Messages: []Message{User("x")}})
	if err == nil || !strings.Contains(err.Error(), "before the reply was complete") {
		t.Fatalf("err = %v", err)
	}
}

func TestAnthropicCancellationStaysRecognizable(t *testing.T) {
	srv := sseServer(t, "end_turn", nil)
	c := NewAnthropic(Config{Name: "claude", APIKey: "k", BaseURL: srv.URL, MaxRetries: 1})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := c.Complete(ctx, &Request{Model: "m", Messages: []Message{User("x")}})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v", err)
	}
}

func TestAnthropicStrictSchemaKeepsDictionaries(t *testing.T) {
	out := strictSchema(map[string]any{"type": "object", "additionalProperties": map[string]any{"type": "string", "maxLength": float64(3)}})
	ap, ok := out["additionalProperties"].(map[string]any)
	if !ok || ap["type"] != "string" || ap["maxLength"] != nil {
		t.Fatalf("dictionary schema = %v", out)
	}
}

func TestAnthropicModelPages(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/models" || r.Header.Get("x-api-key") != "test" {
			t.Error("wrong endpoint or key")
		}
		switch r.URL.Query().Get("after_id") {
		case "":
			fmt.Fprint(w, `{"has_more":true,"last_id":"a+b","data":[{"id":"a+b","max_input_tokens":100,"max_tokens":40}]}`)
		case "a+b":
			fmt.Fprint(w, `{"data":[{"id":"c"}]}`)
		default:
			t.Error("bad page cursor")
		}
	}))
	defer srv.Close()
	models, err := NewAnthropic(Config{BaseURL: srv.URL, APIKey: "test"}).Models(t.Context())
	if err != nil || len(models) != 2 || models[0].Context != 100 || models[0].MaxOutput != 40 || !models[0].Caps.JSONSchema || models[1].ID != "c" {
		t.Fatal(models, err)
	}
}

func TestAnthropicByteLimit(t *testing.T) {
	var body map[string]any
	srv := sseServer(t, "end_turn", &body)
	c := NewAnthropic(Config{BaseURL: srv.URL})
	large := strings.Repeat("ü", 5000)
	req := Request{Model: "m", MaxRequestBytes: 1000, Messages: []Message{
		UserWith("photo", ImagePart(MediaJPEG, []byte{1, 2, 3})),
		{Role: "assistant", ToolCalls: []ToolCall{{ID: "call", Name: "f", Arguments: `{"key":"value"}`}}},
		{Role: "tool", ToolCallID: "call", Content: large},
		User(large),
	}}
	out, err := c.Complete(t.Context(), &req)
	if err != nil || out.RequestBytes > req.MaxRequestBytes {
		t.Fatal(out, err)
	}
	messages := body["messages"].([]any)
	block := func(i, j int) map[string]any {
		return messages[i].(map[string]any)["content"].([]any)[j].(map[string]any)
	}
	if block(0, 1)["source"].(map[string]any)["data"] != "AQID" || block(1, 0)["input"].(map[string]any)["key"] != "value" || block(2, 0)["tool_use_id"] != "call" {
		t.Fatal("media or call structure changed")
	}
	if !strings.Contains(block(2, 0)["content"].(string), RequestContentOmitted) || !strings.Contains(block(3, 0)["text"].(string), RequestContentOmitted) {
		t.Fatal("text not shortened")
	}
	if req.Messages[2].Content != large || req.Messages[3].Content != large {
		t.Fatal("caller data mutated")
	}
}

func TestAnthropicDoesNotProbeJSONMode(t *testing.T) {
	srv := sseServer(t, "end_turn", nil)
	c := NewAnthropic(Config{BaseURL: srv.URL})
	_, err := c.Complete(t.Context(), &Request{Probe: true, JSONMode: true, Messages: []Message{User("hi")}})
	var le *Error
	if !errors.As(err, &le) || !le.Unsupported {
		t.Fatal(err)
	}
}
