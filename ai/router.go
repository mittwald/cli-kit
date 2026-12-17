package ai

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"sync"
)

// Binding is the provider and model chosen to serve a role.
type Binding struct {
	Provider Provider
	Model    ModelInfo
	reg      *Registry
}

// Ref is the "provider/model" reference of the binding.
func (b Binding) Ref() string { return b.Provider.Name() + "/" + b.Model.ID }

// Caps returns the model's capabilities, minus any the provider rejected at
// runtime.
func (b Binding) Caps() Caps {
	if b.reg == nil {
		return b.Model.Caps
	}
	return b.reg.caps(b.Ref(), b.Model.Caps)
}

func (b Binding) downgrade(mode jsonMode) {
	if b.reg == nil {
		return
	}
	b.reg.disable(b.Ref(), mode)
}

// Registry remembers capabilities learned at runtime: a model that rejected
// native structured output is not asked for it again.
type Registry struct {
	mu      sync.Mutex
	learned map[string]Caps
}

// NewRegistry returns an empty registry.
func NewRegistry() *Registry { return &Registry{learned: map[string]Caps{}} }

func (r *Registry) caps(ref string, declared Caps) Caps {
	r.mu.Lock()
	defer r.mu.Unlock()
	if c, ok := r.learned[ref]; ok {
		declared.JSONSchema = declared.JSONSchema && c.JSONSchema
		declared.JSONMode = declared.JSONMode && c.JSONMode
		return declared
	}
	return declared
}

func (r *Registry) disable(ref string, mode jsonMode) {
	r.mu.Lock()
	defer r.mu.Unlock()
	c := r.learned[ref]
	if _, ok := r.learned[ref]; !ok {
		c = Caps{JSONSchema: true, JSONMode: true}
	}
	switch mode {
	case modeSchema:
		c.JSONSchema = false
	case modeObject:
		c.JSONSchema, c.JSONMode = false, false
	}
	r.learned[ref] = c
}

// Router maps roles to bindings. Its configuration can be replaced while it
// is in use (an admin changing models in the web app); bindings handed out
// before keep working with what they were bound to.
type Router struct {
	gates     *sync.Map
	fallbacks map[Role][]Role
	mu        sync.RWMutex
	providers map[string]Provider
	models    map[string]ModelInfo // by "provider/model"
	roles     map[Role]string      // explicit role references
	tuning    map[Role]Tuning      // per-role settings over the model's
	limits    map[string]int       // concurrency limits by "provider/model"
	reg       *Registry
	// missing explains why no model is configured (Unconfigured).
	missing error
}

// NewRouter builds a router. models holds known model descriptions keyed by
// "provider/model"; roles maps roles to "provider/model" references.
func NewRouter(providers map[string]Provider, models map[string]ModelInfo, roles map[Role]string, fallback ...map[Role][]Role) (*Router, error) {
	r := &Router{gates: new(sync.Map), providers: providers, models: models, roles: map[Role]string{}, reg: NewRegistry()}
	if len(fallback) > 0 {
		r.fallbacks = fallback[0]
	}
	for role, ref := range roles {
		if ref == "" {
			continue
		}
		if _, err := r.Resolve(ref); err != nil {
			return nil, fmt.Errorf("llm.roles.%s: %w", role, err)
		}
		r.roles[role] = ref
	}
	if len(r.roles) == 0 {
		return nil, fmt.Errorf("no model configured")
	}
	return r, nil
}

// Unconfigured returns a router without models whose every lookup fails
// with why, so a server can run (and be configured) before a model is set.
func Unconfigured(why error) *Router {
	return &Router{gates: new(sync.Map), providers: map[string]Provider{}, models: map[string]ModelInfo{}, roles: map[Role]string{},
		reg: NewRegistry(), missing: why}
}

// Configured reports whether the router has models.
func (r *Router) Configured() bool {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return len(r.roles) > 0
}

// Replace takes over n's configuration. Capabilities learned at runtime
// start over, since the same names may now point elsewhere.
func (r *Router) Replace(n *Router) {
	if n == r {
		return
	}
	n.mu.RLock()
	providers, models, roles, tuning, limits, reg, missing := n.providers, n.models, n.roles, n.tuning, n.limits, n.reg, n.missing
	fallbacks := n.fallbacks
	n.mu.RUnlock()
	r.mu.Lock()
	r.fallbacks = fallbacks
	r.providers, r.models, r.roles, r.tuning, r.limits, r.reg, r.missing = providers, models, roles, tuning, limits, reg, missing
	r.mu.Unlock()
}

// Tune sets each role's settings over its model's own. A role's tuning
// applies while the role uses the model it was made for.
func (r *Router) Tune(tuning map[Role]Tuning) {
	t := maps.Clone(tuning)
	r.mu.Lock()
	r.tuning = t
	r.mu.Unlock()
}

// Tuning returns the role's settings when they apply to the model the role
// uses now.
func (r *Router) Tuning(role Role) (Tuning, bool) {
	b, err := r.Untuned(role)
	if err != nil {
		return Tuning{}, false
	}
	r.mu.RLock()
	t, ok := r.tuning[role]
	r.mu.RUnlock()
	if !ok || t.IsZero() || (t.Ref != "" && t.Ref != b.Ref()) {
		return Tuning{}, false
	}
	return t, true
}

// For returns the binding serving role, with the role's settings applied.
func (r *Router) For(role Role) (Binding, error) {
	b, err := r.Untuned(role)
	if err != nil {
		return b, err
	}
	if t, ok := r.Tuning(role); ok {
		b.Model.Params = b.Model.Params.With(t)
		b.Model.ByEffort = maps.Clone(b.Model.ByEffort)
		for e, v := range b.Model.ByEffort {
			b.Model.ByEffort[e] = v.With(t)
		}
		if t.MaxOutput > 0 {
			b.Model.MaxOutput = t.MaxOutput
		}
	}
	return b, nil
}

// Untuned returns the binding serving role with the model's own settings,
// before the role's.
func (r *Router) Untuned(role Role) (Binding, error) {
	r.mu.RLock()
	ref := r.roles[role]
	if ref == "" {
		for _, candidate := range r.fallbacks[role] {
			if ref = r.roles[candidate]; ref != "" {
				break
			}
		}
	}
	missing := r.missing
	r.mu.RUnlock()
	if ref != "" {
		return r.Resolve(ref)
	}
	if missing != nil {
		return Binding{}, missing
	}
	return Binding{}, fmt.Errorf("no model configured for the %s role: set llm.roles.%s to \"provider/model\"", role, role)
}

// Resolve turns a "provider/model" reference into a binding. The model part
// may itself contain slashes ("openrouter/anthropic/claude-…").
func (r *Router) Resolve(ref string) (Binding, error) {
	name, model, ok := strings.Cut(ref, "/")
	if !ok || name == "" || model == "" {
		return Binding{}, fmt.Errorf("model reference %q is not \"provider/model\"", ref)
	}
	r.mu.RLock()
	p, ok := r.providers[name]
	info, known := r.models[ref]
	d, hasDefaults := r.models[name+"/*"]
	reg := r.reg
	limit := r.limits[ref]
	r.mu.RUnlock()
	if !ok {
		return Binding{}, fmt.Errorf("unknown provider %q in %q (configured: %s)", name, ref, strings.Join(r.ProviderNames(), ", "))
	}
	if !known {
		info = ModelInfo{ID: model}
		if hasDefaults {
			info = d
		}
	}
	info.ID = model

	if limit > 0 {
		p = limited{Provider: p, gate: r.gateFor(ref), limit: limit}
	}
	return Binding{Provider: p, Model: info, reg: reg}, nil
}

// Prepare fills a request for the bound model: its ID, and the model's
// parameters wherever the request sets none.
func (b Binding) Prepare(req *Request) {
	req.Model = b.Model.ID
	p := b.Model.Params
	if req.Reasoning.Effort != "" {
		req.ReasoningEffort = req.Reasoning.Effort
	}
	if req.ReasoningEffort == "" {
		req.ReasoningEffort = p.ReasoningEffort
	}
	if params, ok := b.Model.ByEffort[req.ReasoningEffort]; ok {
		p = p.With(Tuning{Params: params})
	}
	if req.Temperature == nil && p.Temperature != nil {
		t := *p.Temperature
		req.Temperature = &t
	}
	if len(p.Extra) > 0 {
		extra := maps.Clone(p.Extra)
		maps.Copy(extra, req.Extra)
		req.Extra = extra
	}
	if p.EffortInTemplate && req.ReasoningEffort != "" {
		kwargs := map[string]any{}
		if m, ok := req.Extra["chat_template_kwargs"].(map[string]any); ok {
			maps.Copy(kwargs, m)
		}
		kwargs["reasoning_effort"] = req.ReasoningEffort
		req.Extra = maps.Clone(req.Extra)
		if req.Extra == nil {
			req.Extra = map[string]any{}
		}
		req.Extra["chat_template_kwargs"] = kwargs
	}
}

// WithRole returns a copy of the router with role bound to ref.
func (r *Router) WithRole(role Role, ref string) (*Router, error) {
	if _, err := r.Resolve(ref); err != nil {
		return nil, err
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	c := &Router{gates: r.gates, fallbacks: r.fallbacks, providers: r.providers, models: r.models, tuning: r.tuning, limits: r.limits, reg: r.reg, missing: r.missing,
		roles: make(map[Role]string, len(r.roles)+1)}
	maps.Copy(c.roles, r.roles)
	c.roles[role] = ref
	return c, nil
}

// ProviderNames lists the configured providers, sorted.
func (r *Router) ProviderNames() []string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return slices.Sorted(maps.Keys(r.providers))
}

// Provider returns a configured provider by name.
func (r *Router) Provider(name string) (Provider, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	p, ok := r.providers[name]
	return p, ok
}

// RoleRefs returns the effective reference for every role.
func (r *Router) RoleRefs() map[Role]string {
	out := map[Role]string{}
	r.mu.RLock()
	roles := slices.Collect(maps.Keys(r.roles))
	roles = append(roles, slices.Collect(maps.Keys(r.fallbacks))...)
	r.mu.RUnlock()
	for _, role := range roles {
		if b, err := r.For(role); err == nil {
			out[role] = b.Ref()
		}
	}
	return out
}

// DisableSchema remembers that this model rejected native schema output.
func (b Binding) DisableSchema() { b.downgrade(modeSchema) }
