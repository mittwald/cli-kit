# ai

Import `github.com/mittwald/cli-kit/ai`. The clients use Go's standard HTTP
library. An application can use one model directly or route work by role.

## One model

```go
client, err := ai.New(
    ai.WithPreset("mittwald"),
    ai.WithModel("Qwen3.8-27B-NVFP4"),
    ai.WithAPIKey(key),
)
if err != nil {
    return err
}
text, err := client.Text(ctx, "Summarize this change in one sentence.\n"+diff)
```

`ai.New` requires a model. It defaults to OpenAI's API. Pass `WithBaseURL`
for a compatible API root including its version path, or `WithPreset("anthropic")`
for native Messages. `WithConfig` replaces earlier options and accepts a custom
HTTP client, headers, timeouts, retry policy and shared `Quota`.

Environment lookup is opt-in. `ai.New(ai.FromEnv(os.Getenv))` reads
`LLM_PROVIDER`, `LLM_MODEL`, `LLM_BASE_URL` and `LLM_API_KEY`. With no provider,
URL or generic key, it checks `ANTHROPIC_API_KEY` first, then remote credentials
in `ai.Presets()` order. Set the provider explicitly when multiple accounts
are configured. For a custom `LLM_BASE_URL`, supply a generic or explicit key.
Only use trusted endpoint settings.

`ai.LookupPreset` and `ai.KnownModel` return copies. Customize a model's
`Params`, `ByEffort` or `Caps` and use `ai.Bind(provider, model)`. For multiple
models, build endpoints with `ai.NewOpenAI` or `ai.NewAnthropic`, then use
`ai.NewRouter` with application-defined roles, `provider/model` references and
optional fallback lists. The router supports per-role tuning and per-model
concurrency limits.

## Structured replies

```go
type Contact struct {
    Name string `json:"name"`
}
contact, usage, err := ai.JSON[Contact](ctx, client, ai.Request{
    Messages: []ai.Message{ai.User("Extract a name from this text.\n" + text)},
    Schema: &ai.Schema{
        Name: "contact",
        JSON: json.RawMessage(`{"type":"object","properties":{"name":{"type":"string"}},"required":["name"]}`),
    },
})
```

The client tries native structured output, JSON mode and a prompt with the
schema according to model capabilities. It remembers rejected modes per binding
or router. Failed decoding or validation can trigger correction turns. Set
`MaxRepairs: new(0)` to disable them. Shape checks cover a subset of JSON
Schema. Implement `Validate() error` or pass validation functions to `ai.JSON`
for domain rules. Validation feedback goes to the model. Keep secrets out of it.
`ai.CompleteJSON` accepts a router binding and a destination pointer.

## Streaming, media and tools

- `Complete` returns a response with text, reasoning, tool calls, finish
  reason and reported usage. `Stream` calls a synchronous callback with text
  and reasoning deltas. Returning an error stops the stream. `Request.Reasoning`
  can limit thinking time, detect loops and retry at lower effort before
  output reaches the callback. A broken stream can return partial content
  alongside an error. Check the error before using a reply or executing tools.
- `Request.MaxRequestBytes` trims plain text, starting with tool results
  and earlier turns. Media, tool IDs and structured arguments stay intact.
  If the request still cannot fit, the client returns `ErrRequestTooLarge`. For raw streaming,
  set `Stream: true` and pass the same extra fields to `TrimOpenAIRequest`
  and `Endpoint.OpenStreamWith`. Check the returned byte count before sending.
- `ai.UserWith("Read this", ai.ImagePart(ai.MediaJPEG, photo), ai.PDFPart("plan.pdf", pdf))`
  sends raw bytes. Compatible endpoints also support `VideoPart` and
  `Endpoint.Transcribe`. Use one `VideoSupport` per model and endpoint with
  `WithVideoFallback`. The application supplies the frame extractor.
- `Request.Tools` advertises functions. Inspect `Response.ToolCalls` directly
  or use [`agent.Run`](agent/agent.go) for a bounded conversation with
  registered handlers. The default limits are eight tool rounds, 64 calls
  and one handler at a time. Each handler must authorize the action and
  validate its arguments before use. Model output is untrusted.
- Pass a context deadline to bound the entire operation, including rate-limit
  waits and repair attempts. `ai.Observe` reports retry and fallback metadata.
  Provider messages, raw replies, reasoning, tool arguments and media may
  contain sensitive data.

## Supporting packages

| Import under `ai/` | Use |
|---|---|
| [`mock`](mock) | Queue replies and errors with `mock.New` or script by request tag with `mock.NewScripted`. See the [offline JSON example](client_test.go). |
| [`probe`](probe) | Check supported settings with explicit, billable requests and cache the results on disk. Probes never run tool handlers. |
| [`openai`](openai) | Use the raw Chat Completions wire types with `Endpoint.OpenStream` when the caller owns stream assembly and retries. Close the stream after use. |
| [`jsonx`](jsonx) | Recover JSON from prose, fences and malformed model output. |
| [`retryafter`](retryafter) | Interpret retry headers and reset times. |
| [`tokenestimate`](tokenestimate) | Estimate token counts for request planning. |
