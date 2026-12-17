package ai

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// busyProvider holds every request until release is closed, counting how
// many run at once.
type busyProvider struct {
	nameOnly
	release      chan struct{}
	running, max atomic.Int32
	order        chan string
}

func (p *busyProvider) Stream(ctx context.Context, req *Request, _ func(Chunk) error) (*Response, error) {
	n := p.running.Add(1)
	defer p.running.Add(-1)
	for {
		m := p.max.Load()
		if n <= m || p.max.CompareAndSwap(m, n) {
			break
		}
	}
	if p.order != nil {
		p.order <- req.Tag
	}
	select {
	case <-p.release:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	return &Response{}, nil
}

func (p *busyProvider) Complete(ctx context.Context, req *Request) (*Response, error) {
	return p.Stream(ctx, req, nil)
}

func TestConcurrencyLimitHoldsRequests(t *testing.T) {
	p := &busyProvider{nameOnly: "lim1", release: make(chan struct{})}
	r, err := NewRouter(map[string]Provider{"lim1": p}, map[string]ModelInfo{}, map[Role]string{RoleWriter: "lim1/m", RolePlanner: "lim1/other"})
	if err != nil {
		t.Fatal(err)
	}
	r.Limit(map[string]int{"lim1/m": 2, "lim1/none": 0})
	b, _ := r.For(RoleWriter)
	if _, ok := b.Provider.(limited); !ok || b.Ref() != "lim1/m" {
		t.Fatalf("binding %s is not limited", b.Ref())
	}
	if other, _ := r.For(RolePlanner); other.Provider != Provider(p) {
		t.Error("a model without a limit is throttled")
	}
	var wg sync.WaitGroup
	for range 5 {
		wg.Go(func() {
			if _, err := b.Provider.Complete(context.Background(), &Request{}); err != nil {
				t.Error(err)
			}
		})
	}
	time.Sleep(50 * time.Millisecond)
	if n := p.running.Load(); n != 2 {
		t.Errorf("%d requests running, want 2", n)
	}
	// a request that gives up waiting does not take a slot along
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	if _, err := b.Provider.Complete(ctx, &Request{}); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("err = %v", err)
	}
	close(p.release)
	wg.Wait()
	if p.max.Load() != 2 {
		t.Errorf("at most %d ran at once, want 2", p.max.Load())
	}
	if g := r.gateFor("lim1/m"); g.busy != 0 || len(g.waiting) != 0 {
		t.Errorf("gate left busy=%d waiting=%d", g.busy, len(g.waiting))
	}
}

// TestConcurrencyLimitIsFairAndShared: waiting requests go in the order they
// came, and a router that replaces another keeps counting the same model.
func TestConcurrencyLimitIsFairAndShared(t *testing.T) {
	p := &busyProvider{nameOnly: "lim2", release: make(chan struct{}), order: make(chan string, 8)}
	build := func() *Router {
		r, err := NewRouter(map[string]Provider{"lim2": p}, map[string]ModelInfo{}, map[Role]string{RoleWriter: "lim2/m"})
		if err != nil {
			t.Fatal(err)
		}
		r.Limit(map[string]int{"lim2/m": 1})
		return r
	}
	old := build()
	first, _ := old.For(RoleWriter)
	done := make(chan struct{})
	go func() { _, _ = first.Provider.Complete(context.Background(), &Request{Tag: "first"}); close(done) }()
	if got := <-p.order; got != "first" {
		t.Fatalf("first request: %s", got)
	}
	old.Replace(build())
	if old.Concurrency("lim2/m") != 1 {
		t.Error("the replaced router lost the limit")
	}
	b, _ := old.For(RoleWriter)
	for _, tag := range []string{"second", "third"} {
		go func() { _, _ = b.Provider.Complete(context.Background(), &Request{Tag: tag}) }()
		time.Sleep(20 * time.Millisecond)
	}
	if n := p.running.Load(); n != 1 {
		t.Fatalf("%d running across routers, want 1", n)
	}
	p.release <- struct{}{} // first ends
	<-done
	if got := <-p.order; got != "second" {
		t.Errorf("next: %s, want second", got)
	}
	p.release <- struct{}{}
	if got := <-p.order; got != "third" {
		t.Errorf("next: %s, want third", got)
	}
	p.release <- struct{}{}
}
