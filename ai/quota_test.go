package ai

import (
	"context"
	"net/http"
	"strconv"
	"testing"
	"time"
)

// After a quiet minute the budget is full again; an answer from the window
// before does not empty the new one.
func TestRateBudgetWindows(t *testing.T) {
	hdr := func(left int) http.Header {
		h := http.Header{}
		h.Set("x-ratelimit-user-limit-requests", "30")
		h.Set("x-ratelimit-user-remaining-requests", strconv.Itoa(left))
		return h
	}
	b := &Quota{}
	ctx := context.Background()
	w0, _ := b.wait(ctx)
	b.seen(hdr(1), false, w0) // nearly used up
	b.mu.Lock()
	b.windowStart = b.windowStart.Add(-2 * rateWindow) // a quiet while
	b.mu.Unlock()
	start := time.Now()
	w1, _ := b.wait(ctx)
	if time.Since(start) > time.Second || b.remaining < 20 {
		t.Fatalf("not refreshed after a quiet window: %d left", b.remaining)
	}
	// an old request (sent in the window before) answers late, low
	b.seen(hdr(0), false, sendTicket{window: w1.window.Add(-rateWindow), seq: w1.seq})
	if b.remaining < 20 {
		t.Errorf("old answer emptied the new window: %d", b.remaining)
	}

	// out of order in one window: a late answer with more left is no reset
	c := &Quota{}
	t0, _ := c.wait(ctx)
	c.seen(hdr(11), false, t0)
	var tks []sendTicket
	for range 4 {
		tk, _ := c.wait(ctx)
		tks = append(tks, tk)
	}
	c.seen(hdr(7), false, tks[3])
	ws := c.windowStart
	c.seen(hdr(9), false, tks[1]) // two were sent after it: 9 fits
	if !c.windowStart.Equal(ws) || c.remaining > 7 {
		t.Errorf("late answer taken for a reset: %d left", c.remaining)
	}

	// waiting for the next window: an answer that shows the reset frees it
	d := &Quota{}
	first, _ := d.wait(ctx)
	d.seen(hdr(3), false, first)
	a, _ := d.wait(ctx)
	_, _ = d.wait(ctx) // one left: the next one waits
	got := make(chan time.Duration)
	go func() { s := time.Now(); _, _ = d.wait(ctx); got <- time.Since(s) }()
	time.Sleep(20 * time.Millisecond)
	d.seen(hdr(29), false, a) // the service counts again
	select {
	case dt := <-got:
		if dt > 5*time.Second {
			t.Errorf("freed after %v", dt)
		}
	case <-time.After(5 * time.Second):
		t.Error("the waiting request was not freed")
	}
}

// Until the first answer brings the numbers, one request at a time; a
// service without them is not held up after that.
func TestRateBudgetFirstAnswer(t *testing.T) {
	b := &Quota{}
	ctx := context.Background()
	first, _ := b.wait(ctx)
	got := make(chan struct{})
	go func() { _, _ = b.wait(ctx); close(got) }()
	select {
	case <-got:
		t.Fatal("a second request before the first answer")
	case <-time.After(50 * time.Millisecond):
	}
	b.seen(http.Header{}, false, first) // no numbers at all
	select {
	case <-got:
	case <-time.After(5 * time.Second):
		t.Fatal("not freed by the first answer")
	}
	for range 5 { // no numbers: no limit
		start := time.Now()
		_, _ = b.wait(ctx)
		if time.Since(start) > time.Second {
			t.Fatal("held up without numbers")
		}
	}
}

func TestQuotaWindowAdvance(t *testing.T) {
	now := time.Now()
	q := Quota{Window: -time.Second, UnknownWait: -1, known: true, windowStart: now.Add(-3 * rateWindow)}
	q.roll(now)
	if !q.windowStart.Equal(now) || q.unknownWait() != rateUnknown {
		t.Fatal("invalid duration defaults")
	}
	q.Window = time.Nanosecond
	q.windowStart = now.Add(-24 * time.Hour)
	q.roll(now)
	if !q.windowStart.Equal(now) || !q.nextWindow(now).Equal(now.Add(q.Window)) {
		t.Fatal("missed reset")
	}
}

func TestQuotaInitialTransportFailure(t *testing.T) {
	q := &Quota{}
	first, err := q.wait(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	// Observe the same notification as concurrent calls waiting for headers.
	q.changed = make(chan struct{})
	changed := q.changed
	q.seen(nil, false, first)
	select {
	case <-changed:
	default:
		t.Fatal("initial slot was released without waking waiters")
	}
	if q.answered || q.known || q.inflight != 0 {
		t.Fatal("failed request established a quota")
	}
}
