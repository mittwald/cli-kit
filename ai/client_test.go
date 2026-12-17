package ai_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/mittwald/cli-kit/ai"
	"github.com/mittwald/cli-kit/ai/mock"
	"github.com/mittwald/cli-kit/ai/openai"
)

func ExampleJSON() {
	p := mock.New("local")
	p.Reply(`{"name":"Ada"}`)
	type Contact struct {
		Name string `json:"name"`
	}
	contact, usage, err := ai.JSON[Contact](context.Background(), p.Client(), ai.Request{
		Messages: []ai.Message{ai.User("Extract the name from Ada Lovelace.")},
		Schema:   &ai.Schema{Name: "contact", JSON: json.RawMessage(`{"type":"object","properties":{"name":{"type":"string"}},"required":["name"]}`)},
	})
	fmt.Println(contact.Name, usage.Calls, err)
	// Output: Ada 1 <nil>
}

func TestPresetCopyAndEnv(t *testing.T) {
	p, ok := ai.LookupPreset("mittwald")
	if !ok {
		t.Fatal("missing preset")
	}
	m, _ := p.Model("Qwen3.8-27B-NVFP4")
	m.ByEffort["none"].Extra["chat_template_kwargs"].(map[string]any)["enable_thinking"] = true
	n, _ := ai.KnownModel(m.ID)
	if n.ByEffort["none"].Extra["chat_template_kwargs"].(map[string]any)["enable_thinking"] != false {
		t.Fatal("shared mutable catalog")
	}
	env := map[string]string{"LLM_MODEL": m.ID, "MITTWALD_LLM_API_KEY": "fixture"}
	c, err := ai.New(ai.FromEnv(func(k string) string { return env[k] }))
	if err != nil || c.Name() != "mittwald" || c.Model.ID != m.ID {
		t.Fatal(c, err)
	}
}

func TestVideoLearning(t *testing.T) {
	var v ai.VideoSupport
	count := 0
	for _, status := range []int{413, 400, 400} {
		out, err := ai.WithVideoFallback(t.Context(), &v, func(context.Context) (int, error) {
			count++
			return 0, &ai.Error{Status: status, Message: "video unsupported"}
		}, func(context.Context) (int, error) { return 1, nil })
		if err != nil || out != 1 {
			t.Fatal(err)
		}
	}
	if count != 2 {
		t.Fatal(count)
	}
}

func TestToolsAndBytes(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		if len(b) > 1000 || !strings.Contains(string(b), "parallel_tool_calls") {
			t.Error("bad request")
		}
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, `data: {"choices":[{"delta":{"tool_calls":[{"id":"a","function":{"name":"f","arguments":"{"}}]}}]}

data: {"choices":[{"delta":{"tool_calls":[{"function":{"arguments":"}"}},{"id":"b","function":{"name":"f","arguments":"{}"}}]},"finish_reason":"tool_calls"}]}

data: [DONE]

`)
	}))
	defer srv.Close()
	c, err := ai.New(ai.WithBaseURL(srv.URL), ai.WithModel("m"))
	if err != nil {
		t.Fatal(err)
	}
	req := ai.Request{MaxRequestBytes: 1000, Messages: []ai.Message{ai.User(strings.Repeat("ü", 1500))}, Tools: []ai.Tool{{Name: "f", Parameters: json.RawMessage(`{}`)}}, ParallelToolCalls: true}
	out, err := c.Complete(t.Context(), &req)
	if err != nil || len(out.ToolCalls) != 2 || out.ToolCalls[0].Arguments != "{}" || out.ToolCalls[1].ID != "b" || len(req.Messages[0].Content) != 3000 {
		t.Fatal(out, err)
	}
	req.MaxRequestBytes = 20
	if _, err = c.Complete(t.Context(), &req); !errors.Is(err, ai.ErrRequestTooLarge) {
		t.Fatal(err)
	}
}

func TestTranscribe(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		file, header, err := r.FormFile("file")
		if err != nil {
			t.Error(err)
			return
		}
		defer file.Close()
		if header.Filename != "clip.mp3" || r.FormValue("model") != "speech" || r.FormValue("temperature") != "0" || r.URL.Path != "/audio/transcriptions" {
			t.Error("bad upload")
		}
		fmt.Fprint(w, `{"text":"Hi","language":"en","segments":[{"text":"Hi","no_speech_prob":0.1}]}`)
	}))
	defer srv.Close()
	ep := ai.NewOpenAI(ai.Config{BaseURL: srv.URL})
	out, err := ep.Transcribe(t.Context(), ai.AudioRequest{Data: []byte("audio"), Model: "speech", Filename: "clip.mp3", Temperature: new(0.0)})
	if err != nil || out.Text != "Hi" || len(out.Segments) != 1 || *out.Segments[0].NoSpeech != 0.1 {
		t.Fatal(out, err)
	}
}

func TestPresetCredentialScope(t *testing.T) {
	p, ok := ai.LookupPreset("mittwald")
	if !ok || p.BaseURL != "https://llm.aihosting.mittwald.de/v1" {
		t.Fatal(p.BaseURL)
	}
	env := map[string]string{"LLM_MODEL": "test", "MITTWALD_LLM_API_KEY": "private"}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "" {
			t.Error("credential leaked to custom endpoint")
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"choices":[{"message":{"content":"ok"}}]}`)
	}))
	defer srv.Close()
	c, err := ai.New(ai.FromEnv(func(k string) string { return env[k] }), ai.WithBaseURL(srv.URL))
	if err != nil {
		t.Fatal(err)
	}
	if reply, err := c.Text(t.Context(), "hi"); err != nil || reply != "ok" {
		t.Fatal(reply, err)
	}
}

func TestReasoningFallback(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Effort string `json:"reasoning_effort"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Error(err)
		}
		w.Header().Set("Content-Type", "application/json")
		switch req.Effort {
		case "high":
			fmt.Fprint(w, `{"choices":[{"message":{"reasoning":"thinking"}}],"usage":{"completion_tokens":2}}`)
		case "low":
			fmt.Fprint(w, `{"choices":[{"message":{"content":"answer"}}],"usage":{"completion_tokens":3}}`)
		default:
			t.Errorf("unexpected effort %q", req.Effort)
		}
	}))
	defer srv.Close()
	c := ai.Bind(ai.NewOpenAI(ai.Config{BaseURL: srv.URL}), ai.ModelInfo{ID: "test", Efforts: []string{"high", "low"}})
	req := &ai.Request{Messages: []ai.Message{ai.User("hi")}, Reasoning: ai.Reasoning{Effort: "high", Fallback: true}}
	out, err := c.Complete(t.Context(), req)
	if err != nil || out.Text != "answer" || out.Usage.Calls != 2 || out.Usage.Total() != 5 {
		t.Fatal(out, err)
	}
	chunks := 0
	out, err = c.Stream(t.Context(), req, func(ch ai.Chunk) error { chunks++; return nil })
	if err == nil || chunks != 1 || out.Usage.Calls != 1 {
		t.Fatal("replayed delivered stream", out, err)
	}
}

func TestRawRequestBudgetMatchesWire(t *testing.T) {
	p := openai.ChatCompletionRequest{Model: "m", Stream: true, Messages: []openai.ChatCompletionMessage{
		{Role: "tool", Content: strings.Repeat("ü", 1500)},
		{Role: "user", Content: "final question"},
	}}
	extra := map[string]any{"seed": int64(9007199254740993), "temperature": 0}
	trimmed, before, after, err := ai.TrimOpenAIRequest(p, extra, 800)
	if err != nil || before < 3000 || after > 800 || len(p.Messages[0].Content) != 3000 || trimmed.Messages[1].Content != p.Messages[1].Content {
		t.Fatal(before, after, err)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		wire, err := io.ReadAll(r.Body)
		if err != nil || len(wire) != after || !strings.Contains(string(wire), `"seed":9007199254740993`) || !strings.Contains(string(wire), ai.RequestContentOmitted) {
			t.Errorf("wrong wire size or content, got %d bytes, want %d", len(wire), after)
		}
		fmt.Fprint(w, "data: [DONE]\n\n")
	}))
	defer srv.Close()
	stream, err := ai.NewOpenAI(ai.Config{BaseURL: srv.URL}).OpenStreamWith(t.Context(), trimmed, extra)
	if err != nil {
		t.Fatal(err)
	}
	defer stream.Close()
	if _, err = stream.Recv(); !errors.Is(err, io.EOF) {
		t.Fatal(err)
	}
}

func TestNormalizeToolCallArgumentsPreservesNumbers(t *testing.T) {
	const want = `{"id":9007199254740993,"other":[123456789012345678901234567890,1.0050]}`
	for _, s := range []string{want, `Here: {'other':[123456789012345678901234567890,1.0050,], 'id':9007199254740993,}`} {
		if got, ok := ai.NormalizeToolCallArguments(s); !ok || got != want {
			t.Fatal(got, ok)
		}
	}
}

func TestVideoClipFallbackIsTemporary(t *testing.T) {
	for _, cause := range []error{
		fmt.Errorf("local budget: %w", ai.ErrRequestTooLarge),
		&ai.Error{Status: 400, Message: "video exceeds maximum duration"},
		&ai.Error{Status: 415, Message: "unsupported video codec"},
		&ai.Error{Status: 422, Message: "invalid video encoding"},
	} {
		var v ai.VideoSupport
		frames := func(context.Context) (string, error) { return "frames", nil }
		out, err := ai.WithVideoFallback(t.Context(), &v, func(context.Context) (string, error) { return "", cause }, frames)
		if err != nil || out != "frames" || v.FramesOnly() {
			t.Fatal(cause, out, err)
		}
		out, err = ai.WithVideoFallback(t.Context(), &v, func(context.Context) (string, error) { return "native", nil }, frames)
		if err != nil || out != "native" {
			t.Fatal(cause, out, err)
		}
	}
}
