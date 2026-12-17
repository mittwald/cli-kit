package ai

import (
	"context"
	"slices"
	"sync"
)

// A model's concurrency limit holds its requests to at most so many at a
// time, across every question this process researches, so a provider that
// answers too many requests at once with "rate limit exceeded" gets fewer
// of them. A request waits for a free slot in the order it came; one that
// waits out a rate limit keeps its slot meanwhile.

// gate counts one model's requests under way.
type gate struct {
	mu      sync.Mutex
	busy    int
	waiting []*waiter
}

type waiter struct {
	limit int
	ready chan struct{}
}

// A replacement router shares the existing gates with in-flight calls.
func (r *Router) gateFor(ref string) *gate {
	v, _ := r.gates.LoadOrStore(ref, &gate{})
	g, _ := v.(*gate)
	return g
}

// acquire takes a slot of at most limit, waiting behind the requests that
// came before, or fails when ctx ends first.
func (g *gate) acquire(ctx context.Context, limit int) error {
	g.mu.Lock()
	if len(g.waiting) == 0 && g.busy < limit {
		g.busy++
		g.mu.Unlock()
		return nil
	}
	w := &waiter{limit: limit, ready: make(chan struct{})}
	g.waiting = append(g.waiting, w)
	g.mu.Unlock()
	select {
	case <-w.ready:
		return nil
	case <-ctx.Done():
		g.mu.Lock()
		if i := slices.Index(g.waiting, w); i >= 0 {
			g.waiting = slices.Delete(g.waiting, i, i+1)
			g.wake()
			g.mu.Unlock()
			return ctx.Err()
		}
		g.mu.Unlock()
		g.release() // handed a slot just as ctx ended
		return ctx.Err()
	}
}

func (g *gate) release() {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.busy--
	g.wake()
}

// wake hands free slots to the requests waiting first; g.mu is held.
func (g *gate) wake() {
	for len(g.waiting) > 0 && g.busy < g.waiting[0].limit {
		g.busy++
		close(g.waiting[0].ready)
		g.waiting = g.waiting[1:]
	}
}

// limited is a provider whose requests for one model pass its gate.
type limited struct {
	Provider
	gate  *gate
	limit int
}

func (l limited) Complete(ctx context.Context, req *Request) (*Response, error) {
	if err := l.gate.acquire(ctx, l.limit); err != nil {
		return nil, err
	}
	defer l.gate.release()
	return l.Provider.Complete(ctx, req)
}

func (l limited) Stream(ctx context.Context, req *Request, on func(Chunk) error) (*Response, error) {
	if err := l.gate.acquire(ctx, l.limit); err != nil {
		return nil, err
	}
	defer l.gate.release()
	return l.Provider.Stream(ctx, req, on)
}

// Limit sets each model's concurrency limit by "provider/model"; zero or
// a missing model has none. Bindings handed out before keep theirs.
func (r *Router) Limit(limits map[string]int) {
	l := map[string]int{}
	for ref, n := range limits {
		if n > 0 {
			l[ref] = n
		}
	}
	r.mu.Lock()
	r.limits = l
	r.mu.Unlock()
}

// Concurrency returns a model's concurrency limit, or 0 for none.
func (r *Router) Concurrency(ref string) int {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.limits[ref]
}
