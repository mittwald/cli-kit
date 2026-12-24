package probe

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mittwald/cli-kit/ai"
)

type fixture struct{ ai.Provider }

func (fixture) Complete(_ context.Context, r *ai.Request) (*ai.Response, error) {
	if !r.Probe {
		panic("unexpected fallback")
	}
	if r.ReasoningEffort == "high" || r.Schema != nil && len(r.Tools) > 0 {
		return nil, &ai.Error{Status: 400}
	}
	out := &ai.Response{Text: "OK", Usage: ai.Usage{Calls: 1}}
	if r.Schema != nil || r.JSONMode {
		out.Text = `{"ok":true}`
	}
	if len(r.Tools) > 0 {
		out.ToolCalls = []ai.ToolCall{{Name: "check", ID: "test", Arguments: `{"ok":true}`}}
	}
	return out, nil
}

func TestCombinationAndCache(t *testing.T) {
	r, err := Check(t.Context(), fixture{}, "test", []string{"high", "low"})
	if err != nil || len(r.Efforts) != 1 || r.Efforts[0] != "low" || !r.Caps.Tools || !r.Caps.JSONSchema || !r.Caps.JSONMode || r.Caps.ToolsJSONSchema {
		t.Fatalf("%+v %v", r, err)
	}
	c := Cache[Result]{Path: filepath.Join(t.TempDir(), "caps"), Model: func(r Result) string { return r.Model }}
	if err := c.Store(Entry[Result]{BaseURL: "https://example.test/", Settings: "v1", DetectedAt: time.Now(), Capability: r}); err != nil {
		t.Fatal(err)
	}
	if got, ok, err := c.Lookup("https://example.test", "test", "v1"); err != nil || !ok || got.Model != "test" {
		t.Fatal(got, ok, err)
	}
	if _, ok, err := c.Lookup("https://example.test", "test", "v2"); err != nil || ok {
		t.Fatal(ok, err)
	}
}

func TestCacheReplaceCorrupt(t *testing.T) {
	c := Cache[string]{Path: filepath.Join(t.TempDir(), "caps"), Model: func(s string) string { return s }}
	entry := Entry[string]{BaseURL: "https://example.test", Capability: "model"}
	if err := os.WriteFile(c.Path, []byte(`{"entries":[{"detected_at":123}]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := c.Store(entry); err == nil {
		t.Fatal("Store overwrote malformed data without opt-in")
	}
	c.ReplaceCorrupt = true
	if _, _, err := c.Lookup(entry.BaseURL, "model", ""); err == nil {
		t.Fatal("Lookup hid the decode failure")
	}
	if err := c.Store(entry); err != nil {
		t.Fatal(err)
	}
	if got, ok, err := c.Lookup(entry.BaseURL, "model", ""); err != nil || !ok || got != "model" {
		t.Fatal(got, ok, err)
	}
	c.Path = t.TempDir()
	if _, ok := errors.AsType[*os.PathError](c.Store(entry)); !ok {
		t.Fatal("expected filesystem error when reading a directory")
	}
}

type promptOnly struct {
	ai.Provider
	alwaysJSON bool
}

func (p promptOnly) Complete(_ context.Context, r *ai.Request) (*ai.Response, error) {
	text := "OK"
	if p.alwaysJSON || strings.Contains(r.Messages[0].Content, `{"ok":true}`) {
		text = `{"ok":true}`
	}
	return &ai.Response{Text: text}, nil
}

func TestPromptComplianceDoesNotDemonstrateStructuredModes(t *testing.T) {
	for _, always := range []bool{false, true} {
		result, err := Check(t.Context(), promptOnly{alwaysJSON: always}, "m", nil)
		if err != nil || result.Caps.JSONSchema || result.Caps.JSONMode {
			t.Fatal(result, err)
		}
	}
}
