package ai

import (
	"reflect"
	"testing"
)

func TestParamsWith(t *testing.T) {
	temp := 1.0
	base := Params{Temperature: &temp, ReasoningEffort: "xhigh", EffortInTemplate: true, Extra: map[string]any{
		"top_p": 0.95, "top_k": 20, "chat_template_kwargs": map[string]any{"keep": true},
	}}
	low, off := 0.3, false
	got := base.With(Tuning{Params: Params{Temperature: &low, Extra: map[string]any{"top_k": nil, "seed": 7}}, Thinking: &off})
	if *got.Temperature != 0.3 || got.ReasoningEffort != "" || !got.EffortInTemplate {
		t.Errorf("params = %+v", got)
	}
	want := map[string]any{"top_p": 0.95, "seed": 7, "chat_template_kwargs": map[string]any{"keep": true, "enable_thinking": false}}
	if !reflect.DeepEqual(got.Extra, want) {
		t.Errorf("extra = %v, want %v", got.Extra, want)
	}
	if *base.Temperature != 1 || base.Extra["top_k"] != 20 || len(base.Extra["chat_template_kwargs"].(map[string]any)) != 1 {
		t.Errorf("the model's params changed: %+v", base)
	}
	if got := base.With(Tuning{Params: Params{ReasoningEffort: "medium"}}); got.ReasoningEffort != "medium" {
		t.Errorf("effort = %q", got.ReasoningEffort)
	}
}

// TestRouterTuning: a role's tuning applies only while the role uses the
// model it was made for, survives Replace and WithRole, and leaves the
// roles sharing the model alone.
func TestRouterTuning(t *testing.T) {
	temp := 1.0
	models := map[string]ModelInfo{"p/big": {ID: "big", MaxOutput: 32000, Params: Params{Temperature: &temp, ReasoningEffort: "xhigh"}}}
	r, err := NewRouter(map[string]Provider{"p": nameOnly("p")}, models, map[Role]string{RolePlanner: "p/big", RoleWriter: "p/big", RoleExtractor: "p/small"})
	if err != nil {
		t.Fatal(err)
	}
	r.Tune(map[Role]Tuning{
		RolePlanner:   {Ref: "p/big", Params: Params{ReasoningEffort: "medium"}, MaxOutput: 4000},
		RoleExtractor: {Ref: "p/other", Params: Params{ReasoningEffort: "low"}},
	})
	p, _ := r.For(RolePlanner)
	w, _ := r.For(RoleWriter)
	if p.Model.Params.ReasoningEffort != "medium" || p.Model.MaxOutput != 4000 || w.Model.Params.ReasoningEffort != "xhigh" || w.Model.MaxOutput != 32000 {
		t.Errorf("planner %+v, writer %+v", p.Model, w.Model)
	}
	if u, _ := r.Untuned(RolePlanner); u.Model.Params.ReasoningEffort != "xhigh" {
		t.Errorf("untuned = %+v", u.Model.Params)
	}
	if _, ok := r.Tuning(RoleExtractor); ok {
		t.Error("a tuning made for another model applies")
	}
	n := Unconfigured(nil)
	n.Replace(r)
	if b, _ := n.For(RolePlanner); b.Model.Params.ReasoningEffort != "medium" {
		t.Error("Replace lost the tuning")
	}
	o, err := r.WithRole(RolePlanner, "p/small")
	if err != nil {
		t.Fatal(err)
	}
	if b, _ := o.For(RolePlanner); b.Model.Params.ReasoningEffort != "" {
		t.Errorf("a run's own planner model got the tuning: %+v", b.Model.Params)
	}
}
