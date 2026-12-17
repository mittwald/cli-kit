package ai

import "maps"

// Tuning overrides a model's settings for one role, such as a lower
// reasoning effort for the planner than for the writer of the same model.
type Tuning struct {
	// Ref is the "provider/model" the tuning was made for; it applies only
	// while the role uses that model. "" applies it to any.
	Ref string
	// Params override the model's: a set temperature or reasoning effort
	// wins, and Extra is merged over the model's (a nil value drops a
	// parameter the model would send).
	Params Params
	// Thinking turns the model's thinking on or off where its server reads
	// chat_template_kwargs.enable_thinking (Qwen and others on vLLM).
	Thinking *bool
	// MaxOutput replaces the model's output limit.
	MaxOutput int
}

// IsZero reports whether the tuning changes nothing.
func (t Tuning) IsZero() bool {
	return t.Params.Temperature == nil && t.Params.ReasoningEffort == "" && len(t.Params.Extra) == 0 && t.Thinking == nil && t.MaxOutput == 0
}

// With returns p with the tuning applied.
func (p Params) With(t Tuning) Params {
	out := p
	if t.Params.Temperature != nil {
		v := *t.Params.Temperature
		out.Temperature = &v
	}
	if t.Thinking != nil && !*t.Thinking {
		// no thinking: no depth to ask for, unless the tuning asks anyway
		out.ReasoningEffort = ""
	}
	if t.Params.ReasoningEffort != "" {
		out.ReasoningEffort = t.Params.ReasoningEffort
	}
	if len(t.Params.Extra) == 0 && t.Thinking == nil {
		return out
	}
	extra := maps.Clone(p.Extra)
	if extra == nil {
		extra = map[string]any{}
	}
	kwargs := func() map[string]any {
		m := map[string]any{}
		if old, ok := extra["chat_template_kwargs"].(map[string]any); ok {
			maps.Copy(m, old)
		}
		return m
	}
	for k, v := range t.Params.Extra {
		switch sub, isMap := v.(map[string]any); {
		case v == nil:
			delete(extra, k)
		case k == "chat_template_kwargs" && isMap:
			m := kwargs()
			for kk, vv := range sub {
				if vv == nil {
					delete(m, kk)
				} else {
					m[kk] = vv
				}
			}
			extra[k] = m
		default:
			extra[k] = v
		}
	}
	if t.Thinking != nil {
		m := kwargs()
		m["enable_thinking"] = *t.Thinking
		extra["chat_template_kwargs"] = m
	}
	out.Extra = extra
	return out
}
