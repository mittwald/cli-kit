// Package ai provides model routing, structured replies, tools, media and
// streaming for OpenAI-compatible endpoints and Anthropic Messages.
//
// New configures a single model. Use NewRouter for application-defined roles
// and per-model concurrency limits. A Quota can be shared across clients
// belonging to one account. No provider is selected from the environment
// unless the application passes FromEnv.
//
// Providers return model output as untrusted data. Error.Message and
// ParseError.Raw may include sensitive content. Observe receives metadata only.
package ai
