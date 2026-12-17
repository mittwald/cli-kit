package ai

import (
	"context"
	"sync"
	"testing"
)

type nameOnly string

func (n nameOnly) Name() string { return string(n) }
func (nameOnly) Complete(context.Context, *Request) (*Response, error) {
	return &Response{}, nil
}

func (nameOnly) Stream(context.Context, *Request, func(Chunk) error) (*Response, error) {
	return &Response{}, nil
}

const (
	RolePlanner   = "planner"
	RoleExtractor = "extractor"
	RoleWriter    = "writer"
)

func TestRouterProviderKeysAndLimits(t *testing.T) {
	model := ModelInfo{MaxOutput: 8000, Caps: Caps{JSONSchema: true}}
	r, err := NewRouter(map[string]Provider{"a": NewOpenAI(Config{}), "b": NewOpenAI(Config{})},
		map[string]ModelInfo{"a/m": model, "b/m": model}, map[Role]string{"one": "a/m", "two": "b/m"}, map[Role][]Role{"fallback": {"two"}})
	if err != nil {
		t.Fatal(err)
	}
	r.Tune(map[Role]Tuning{"one": {Ref: "a/m", MaxOutput: 4000}})
	a, err := r.For("one")
	if err != nil {
		t.Fatal(err)
	}
	b, err := r.For("two")
	if err != nil {
		t.Fatal(err)
	}
	a.DisableSchema()
	if a.Ref() != "a/m" || b.Ref() != "b/m" || a.Caps().JSONSchema || !b.Caps().JSONSchema || r.RoleRefs()["fallback"] != "b/m" {
		t.Fatal(a.Ref(), b.Ref(), r.RoleRefs())
	}
	var req Request
	a.Prepare(&req)
	if req.MaxTokens != 4000 {
		t.Fatal(req.MaxTokens)
	}
	b.Prepare(&req)
	if req.MaxTokens != 4000 {
		t.Fatal("overrode explicit limit", req.MaxTokens)
	}
	req.MaxTokens = 0
	b.Prepare(&req)
	if req.MaxTokens != 8000 {
		t.Fatal(req.MaxTokens)
	}
}

func TestRouterReplaceSnapshot(t *testing.T) {
	build := func(name string, limit int) *Router {
		r, err := NewRouter(map[string]Provider{name: nameOnly(name)}, nil, map[Role]string{"role": name + "/m"})
		if err != nil {
			t.Fatal(err)
		}
		r.Tune(map[Role]Tuning{"role": {MaxOutput: limit}})
		return r
	}
	a, b := build("a", 1), build("b", 2)
	r := Unconfigured(nil)
	r.Replace(a)
	var wg sync.WaitGroup
	wg.Go(func() {
		for range 1000 {
			r.Replace(b)
			r.Replace(a)
		}
	})
	defer wg.Wait()
	for range 2000 {
		got, err := r.For("role")
		if err != nil {
			t.Fatal(err)
		}
		if got.Ref() == "a/m" && got.Model.MaxOutput != 1 || got.Ref() == "b/m" && got.Model.MaxOutput != 2 {
			t.Fatal(got.Ref(), got.Model.MaxOutput)
		}
	}
}
