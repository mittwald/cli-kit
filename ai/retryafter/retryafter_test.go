package retryafter

import (
	"net/http"
	"strconv"
	"testing"
	"time"
)

var now = time.Date(2026, 5, 18, 18, 0, 0, 0, time.UTC)

func TestHeader(t *testing.T) {
	for _, tc := range []struct {
		name string
		h    http.Header
		want time.Duration
		ok   bool
	}{
		{"seconds", http.Header{"Retry-After": {"120"}}, 2 * time.Minute, true},
		{"date", http.Header{"Retry-After": {now.Add(90 * time.Second).Format(http.TimeFormat)}}, 90 * time.Second, true},
		{"unix reset", http.Header{"X-Ratelimit-Reset": {strconv.FormatInt(now.Add(5*time.Minute).Unix(), 10)}}, 5 * time.Minute, true},
		{"seconds to reset", http.Header{"Ratelimit-Reset": {"42"}}, 42 * time.Second, true},
		{"Retry-After first", http.Header{"Retry-After": {"7"}, "X-Ratelimit-Reset": {"300"}}, 7 * time.Second, true},
		{"past reset", http.Header{"X-Ratelimit-Reset": {strconv.FormatInt(now.Add(-time.Minute).Unix(), 10)}}, 0, true},
		{"none", http.Header{"X-Ratelimit-Remaining": {"0"}}, 0, false},
		{"junk", http.Header{"Retry-After": {"soon"}, "X-Ratelimit-Reset": {"later"}}, 0, false},
	} {
		if got, ok := Header(tc.h, now); got != tc.want || ok != tc.ok {
			t.Errorf("%s: %s %v, want %s %v", tc.name, got, ok, tc.want, tc.ok)
		}
	}
}

func TestText(t *testing.T) {
	for _, tc := range []struct {
		msg  string
		want time.Duration
		ok   bool
	}{
		{"Rate limit reached. Please try again in 20s.", 20 * time.Second, true},
		{"too many requests, try again in 15 minutes", 15 * time.Minute, true},
		{"HTTP 429: retry after 30 seconds", 30 * time.Second, true},
		{"Quota exceeded; wait 2 hours", 2 * time.Hour, true},
		{"Try again in 6m0s", 6 * time.Minute, true},
		{"Try again at 2026-05-18 18:18:30 UTC", 18*time.Minute + 30*time.Second, true},
		// several windows: the soonest
		{"per-day limit: try again in 9 hours; per-minute: try again in 40s", 40 * time.Second, true},
		{"try again in 3 days", 0, false},
		{"retry 3 times", 0, false},
		{"HTTP 429 Too Many Requests", 0, false},
	} {
		if got, ok := Text(tc.msg, now, 24*time.Hour); got != tc.want || ok != tc.ok {
			t.Errorf("%q: %s %v, want %s %v", tc.msg, got, ok, tc.want, tc.ok)
		}
	}
	if _, ok := Text("try again in 2 hours", now, time.Hour); ok {
		t.Error("a wait longer than the limit was taken")
	}
}

func TestHints(t *testing.T) {
	msg := "private at 2026-05-18T18:04:00Z, try again in 30s. private 2026-99-99T12:00:00Z"
	got := Hints(msg)
	if got != "2026-05-18T18:04:00Z, try again in 30s" {
		t.Fatalf("hints = %q", got)
	}
	if d, ok := Text(got, now, time.Minute); !ok || d != 30*time.Second {
		t.Fatalf("wait = %v, ok = %v", d, ok)
	}
}
