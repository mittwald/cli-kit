package ai

import (
	"context"
	"net/http"
	"testing"
	"time"
)

func TestRateLimitBackoffReadsTheReset(t *testing.T) {
	now := time.Date(2026, 5, 18, 18, 18, 0, 0, time.UTC)
	r := DefaultRetrier()
	r.Now = func() time.Time { return now }
	for msg, want := range map[string]time.Duration{
		"Rate limit exceeded. Try again at 2026-05-18 18:18:30 UTC.":                      30 * time.Second,
		"Rate limit exceeded. Try again at 2026-05-18T18:19:00Z":                          time.Minute,
		"try again at 2026-05-18 20:18:15 +02:00":                                         15 * time.Second,
		"Retry after Mon, 18 May 2026 18:18:45 GMT":                                       45 * time.Second,
		"Rate limit reached for requests in organization org-x. Please try again in 20s.": 20 * time.Second,
		"Please try again in 1m30s":                                                       90 * time.Second,
		"Please try again in 2 minutes":                                                   2 * time.Minute,
		"Please try again in 1.5 seconds":                                                 1500 * time.Millisecond,
		"Please try again in 200ms":                                                       time.Second, // at least InitialBackoff
		// several windows: the soonest
		"Per minute: try again at 2026-05-18 18:18:40 UTC; per day: try again at 2026-05-19 00:00:00 UTC": 40 * time.Second,
	} {
		if got := r.RateLimitBackoff(0, &Error{Status: http.StatusTooManyRequests, Message: msg}); got != want {
			t.Errorf("%q: wait %s, want %s", msg, got, want)
		}
	}
	// a reset that passed, lies beyond MaxRetryAfter, or is not named: back off
	for _, msg := range []string{
		"Rate limit exceeded. Try again at 2026-05-18 18:17:59 UTC.",
		"Daily quota used up. Try again at 2026-05-19 00:00:00 UTC.",
		"Rate limit exceeded. Please try again in a moment.",
		"You sent 5 messages",
	} {
		if got := r.RateLimitBackoff(0, &Error{Status: http.StatusTooManyRequests, Message: msg}); got < 800*time.Millisecond || got > 1200*time.Millisecond {
			t.Errorf("%q: wait %s, want the first backoff", msg, got)
		}
	}
	// Retry-After when the message names nothing
	e := &Error{Status: http.StatusTooManyRequests, Message: "slow down"}
	e.SetResponse(&http.Response{Header: http.Header{"Retry-After": {"12"}}})
	if got := r.RateLimitBackoff(0, e); got != 12*time.Second {
		t.Errorf("Retry-After: wait %s", got)
	}
}

func TestRateLimitBackoffPrefersRetryAfterToMessage(t *testing.T) {
	now := time.Date(2026, 5, 18, 18, 18, 0, 0, time.UTC)
	r := DefaultRetrier()
	r.Now = func() time.Time { return now }
	for _, tc := range []struct {
		header, message string
		want            time.Duration
	}{
		{"120", "Try again in 1s", 2 * time.Minute},
		{now.Add(time.Minute).Format(http.TimeFormat), "Try again in 1s", time.Minute},
		{"600", "Try again in 1s", r.MaxRetryAfter},
		{"0", "Try again in 20s", r.InitialBackoff},
		{"invalid", "Try again in 20s", 20 * time.Second},
	} {
		e := &Error{Status: http.StatusTooManyRequests, Message: tc.message}
		e.SetResponse(&http.Response{Header: http.Header{"Retry-After": {tc.header}}})
		if got := r.RateLimitBackoff(0, e); got != tc.want {
			t.Errorf("Retry-After %q and %q: wait %s, want %s", tc.header, tc.message, got, tc.want)
		}
	}
}

func TestKeepWaitingIsBoundedByCountAndTime(t *testing.T) {
	r := DefaultRetrier()
	if !r.KeepWaiting(3, 9*time.Minute, time.Minute) || r.KeepWaiting(20, 0, time.Second) || r.KeepWaiting(1, 9*time.Minute, 61*time.Second) {
		t.Error("both attempt and wait budgets bound rate limits")
	}
	r.MaxRateLimitWait = 0
	if !r.KeepWaiting(19, time.Hour, time.Minute) || r.KeepWaiting(20, 0, time.Second) {
		t.Error("without a wait budget, the attempt cap still applies")
	}
}

func TestWaitRateLimitTellsTheContext(t *testing.T) {
	var got []RateLimit
	ended := 0
	ctx := OnRateLimit(context.Background(), func(rl RateLimit) func() {
		got = append(got, rl)
		return func() { ended++ }
	})
	if err := WaitRateLimit(ctx, RateLimit{Provider: "mittwald", Wait: time.Millisecond}); err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Provider != "mittwald" || ended != 1 {
		t.Errorf("told %v, ended %d", got, ended)
	}
	if err := WaitRateLimit(context.Background(), RateLimit{Wait: time.Millisecond}); err != nil {
		t.Errorf("without a listener: %v", err)
	}
}

func TestBackoffReadsResetHeaders(t *testing.T) {
	r := DefaultRetrier()
	r.Random = func() float64 { return 0.5 }
	resp := &http.Response{StatusCode: http.StatusTooManyRequests, Header: http.Header{"Ratelimit-Reset": {"7"}}}
	if got := r.Backoff(0, resp); got != 7*time.Second {
		t.Errorf("RateLimit-Reset: wait %s", got)
	}
	resp.StatusCode = http.StatusServiceUnavailable
	if got := r.Backoff(0, resp); got != time.Second {
		t.Errorf("503 should ignore reset headers: wait %s", got)
	}
	resp.Header.Set("Retry-After", "3")
	if got := r.Backoff(0, resp); got != 3*time.Second {
		t.Errorf("503 should honor Retry-After: wait %s", got)
	}
	resp.StatusCode = http.StatusTooManyRequests
	r.MaxRetryAfter = 0
	if got := r.Backoff(0, resp); got != 3*time.Second {
		t.Errorf("disabled reset hints should preserve Retry-After: wait %s", got)
	}
	resp.Header.Del("Retry-After")
	if got := r.Backoff(0, resp); got != time.Second {
		t.Errorf("disabled reset hints: wait %s", got)
	}
}
