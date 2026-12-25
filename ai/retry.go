package ai

import (
	"context"
	"math/rand/v2"
	"net/http"
	"time"

	"github.com/mittwald/cli-kit/ai/retryafter"
)

// DefaultMaxAttempts includes the initial call and four retries. Each retry
// mechanism has its own budget; nested mechanisms do not share a counter.
const DefaultMaxAttempts = 5

// Retrier decides whether and how long to wait before retrying a failed
// provider call (adapted from nickpit's retrier).
//
// Rate limits (429) are waited out apart from other failures: until the
// reset time the provider names, when it names one. Each category gets its
// own MaxRetries budget; MaxRateLimitWait also bounds total rate-limit waits.
type Retrier struct {
	MaxRetries int
	// MaxRateLimitRetries gives quota waits their own attempt budget. Zero uses MaxRetries.
	MaxRateLimitRetries int
	InitialBackoff      time.Duration
	MaxBackoff          time.Duration
	// MaxRetryAfter caps one server-instructed wait: a Retry-After header,
	// or a reset time a 429's headers or message name. Zero disables reset
	// hints and caps explicit Retry-After delays at MaxBackoff.
	MaxRetryAfter time.Duration
	// MaxRateLimitWait caps how long one call waits out rate limits in all;
	// zero disables the time cap, but MaxRetries still bounds their count.
	MaxRateLimitWait time.Duration
	Now              func() time.Time
	Random           func() float64
}

// DefaultRetrier allows five attempts for provider failures and, separately,
// twenty retries for rate limits, with at most ten minutes of rate-limit waits.
func DefaultRetrier() *Retrier {
	return &Retrier{MaxRetries: DefaultMaxAttempts - 1, InitialBackoff: time.Second, MaxBackoff: 30 * time.Second,
		MaxRetryAfter: 5 * time.Minute, MaxRateLimitWait: 10 * time.Minute, MaxRateLimitRetries: 20}
}

// Retryable reports whether an HTTP status is worth retrying.
func Retryable(status int) bool {
	switch status {
	case http.StatusTooManyRequests, http.StatusInternalServerError, http.StatusBadGateway,
		http.StatusServiceUnavailable, http.StatusGatewayTimeout, 529: // 529: Anthropic "overloaded"
		return true
	}
	return false
}

// Backoff returns the wait before retry number attempt (0-based), honoring
// a Retry-After header when the response carries one.
func (r *Retrier) Backoff(attempt int, resp *http.Response) time.Duration {
	if resp != nil {
		now := r.timeNow()
		var d time.Duration
		var ok bool
		if resp.StatusCode == http.StatusTooManyRequests && r.MaxRetryAfter > 0 {
			d, ok = retryafter.Header(resp.Header, now)
		} else {
			d, ok = retryafter.Parse(resp.Header.Get("Retry-After"), now)
		}
		if ok {
			return r.boundHeaderDelay(d)
		}
	}
	backoff := r.InitialBackoff
	for i := 0; i < attempt && backoff > 0 && backoff < r.MaxBackoff; i++ {
		if backoff > r.MaxBackoff/2 {
			backoff = r.MaxBackoff
			break
		}
		backoff *= 2
	}
	backoff = min(backoff, r.MaxBackoff)
	// ±20% jitter so concurrent calls do not retry in lockstep
	random := r.Random
	if random == nil {
		random = rand.Float64
	}
	return time.Duration(float64(backoff) * (0.8 + 0.4*random()))
}

func (r *Retrier) boundHeaderDelay(d time.Duration) time.Duration {
	limit := r.MaxRetryAfter
	if limit <= 0 {
		limit = r.MaxBackoff
	}
	return min(max(d, r.InitialBackoff), limit)
}

// RateLimitBackoff honors an explicit Retry-After before considering reset
// hints in the message. Without either hint it falls back to Backoff.
func (r *Retrier) RateLimitBackoff(attempt int, e *Error) time.Duration {
	now := r.timeNow()
	if d, ok := retryafter.Parse(e.header.Get("Retry-After"), now); ok {
		return r.boundHeaderDelay(d)
	}
	if d, ok := resetIn(e.Message, now, r.MaxRetryAfter); ok {
		return max(d, r.InitialBackoff)
	}
	return r.Backoff(attempt, e.Response())
}

// KeepWaiting reports whether a call that has been rate limited attempts
// times, and has waited for waited, may wait next more.
func (r *Retrier) KeepWaiting(attempts int, waited, next time.Duration) bool {
	attemptLimit := r.MaxRateLimitRetries
	if attemptLimit <= 0 {
		attemptLimit = r.MaxRetries
	}
	if attempts >= attemptLimit {
		return false
	}
	if r.MaxRateLimitWait > 0 {
		return waited+next <= r.MaxRateLimitWait
	}
	return true
}

// Wait sleeps for d or until ctx ends.
func Wait(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

// RateLimit is a call waiting out a provider's rate limit before it tries
// again.
type RateLimit struct {
	Provider string
	Wait     time.Duration
}

type rateLimitKey struct{}

// OnRateLimit returns a context whose calls tell wait when they start
// waiting out a rate limit; they call the function it returns when the wait
// is over. The research engine stops its time limits meanwhile.
func OnRateLimit(ctx context.Context, wait func(RateLimit) (done func())) context.Context {
	return context.WithValue(ctx, rateLimitKey{}, wait)
}

// WaitRateLimit waits out a rate limit, telling the context's OnRateLimit
// function before and after.
func WaitRateLimit(ctx context.Context, rl RateLimit) error {
	if wait, ok := ctx.Value(rateLimitKey{}).(func(RateLimit) func()); ok {
		done := wait(rl)
		defer done()
	}
	return Wait(ctx, rl.Wait)
}

func (r *Retrier) timeNow() time.Time {
	if r.Now != nil {
		return r.Now()
	}
	return time.Now()
}

// resetIn returns the soonest wait, at most limit, until a time a rate
// limit's message says to try again at, or in.
func resetIn(msg string, now time.Time, limit time.Duration) (time.Duration, bool) {
	return retryafter.Text(msg, now, limit)
}
