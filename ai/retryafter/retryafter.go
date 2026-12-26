// Package retryafter reads how long a rate-limited server asks its client
// to wait: from the Retry-After header, from rate-limit reset headers, and
// from the text of its message ("try again in 20s", "Try again at
// 2026-05-18 18:18:30 UTC").
package retryafter

import (
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Parse reads a Retry-After value: delay seconds or an HTTP date.
func Parse(h string, now time.Time) (time.Duration, bool) {
	h = strings.TrimSpace(h)
	if h == "" {
		return 0, false
	}
	if s, err := strconv.Atoi(h); err == nil && s >= 0 {
		return time.Duration(s) * time.Second, true
	}
	if t, err := http.ParseTime(h); err == nil {
		return max(t.Sub(now), 0), true
	}
	return 0, false
}

// resetHeaders say when a rate limit resets, in seconds from now or as a
// Unix time (GitHub's X-RateLimit-Reset).
var resetHeaders = []string{"RateLimit-Reset", "X-RateLimit-Reset", "X-Ratelimit-Reset-After", "X-Rate-Limit-Reset"}

// unixAfter tells a Unix time from a count of seconds: no rate limit
// resets 30 years from now.
const unixAfter = 1_000_000_000

// Header reads the wait response headers ask for: Retry-After, else when
// the rate limit resets.
func Header(h http.Header, now time.Time) (time.Duration, bool) {
	if d, ok := Parse(h.Get("Retry-After"), now); ok {
		return d, true
	}
	for _, name := range resetHeaders {
		v := strings.TrimSpace(h.Get(name))
		if v == "" {
			continue
		}
		n, err := strconv.ParseFloat(v, 64)
		if err != nil || n < 0 {
			continue
		}
		if n >= unixAfter {
			return max(time.Unix(int64(n), 0).Sub(now), 0), true
		}
		return time.Duration(n * float64(time.Second)), true
	}
	return 0, false
}

const units = `ms|milliseconds?|hours?|h|minutes?|mins?|m|seconds?|secs?|s`

var (
	// timeRes find the times a message says to try again at.
	timeRes = []*regexp.Regexp{
		regexp.MustCompile(`(?i)\d{4}-\d{2}-\d{2}[ T]\d{2}:\d{2}:\d{2}(?:\.\d{1,9})?(?:\s*(?:UTC|GMT|Z|[+-]\d{2}:?\d{2}))`),
		regexp.MustCompile(`(?i)[A-Za-z]{3},\s+\d{2}\s+[A-Za-z]{3}\s+\d{4}\s+\d{2}:\d{2}:\d{2}\s+(?:GMT|UTC)`),
	}
	timeLayouts = []string{
		time.RFC3339Nano, time.RFC1123, time.RFC1123Z,
		"2006-01-02 15:04:05.999999999 MST", "2006-01-02T15:04:05.999999999 MST",
		"2006-01-02 15:04:05.999999999 Z07:00", "2006-01-02 15:04:05.999999999 -0700",
		"2006-01-02T15:04:05.999999999 -0700", "2006-01-02T15:04:05.999999999-0700",
	}
	// inRe finds a wait a message names ("try again in 20s", "in 6m0s",
	// "retry after 30 seconds", "in 1.5 seconds").
	inRe   = regexp.MustCompile(`(?i)\b(?:try again|retry|available again|retry after|try again after|wait)(?: in| after)? ((?:\d+(?:\.\d+)?\s*(?:` + units + `)\s*)+)\b`)
	unitRe = regexp.MustCompile(`(?i)(\d+(?:\.\d+)?)\s*(` + units + `)`)
)

// Hints extracts reset timestamps and relative waits recognized by Text
// without including surrounding provider text. The caller can apply its
// own clock and wait budget later.
func Hints(msg string) string {
	var hints []string
	for _, re := range timeRes {
		for _, s := range re.FindAllString(msg, -1) {
			if _, ok := parseTime(s); ok {
				hints = append(hints, s)
			}
		}
	}
	for _, s := range inRe.FindAllString(msg, -1) {
		hints = append(hints, strings.TrimSpace(s))
	}
	return strings.Join(hints, ", ")
}

// Text returns the soonest wait, at most limit, until a time a message
// says to try again at, or in. A message may name several windows (per
// minute, per day): the soonest is when requests work again.
func Text(msg string, now time.Time, limit time.Duration) (time.Duration, bool) {
	best, found := time.Duration(0), false
	consider := func(d time.Duration) {
		if d > 0 && d <= limit && (!found || d < best) {
			best, found = d, true
		}
	}
	for _, re := range timeRes {
		for _, s := range re.FindAllString(msg, -1) {
			if t, ok := parseTime(s); ok {
				consider(t.Sub(now))
			}
		}
	}
	for _, m := range inRe.FindAllStringSubmatch(msg, -1) {
		var d time.Duration
		for _, part := range unitRe.FindAllStringSubmatch(m[1], -1) {
			n, _ := strconv.ParseFloat(part[1], 64)
			d += time.Duration(n * float64(unit(part[2])))
		}
		consider(d)
	}
	return best, found
}

func unit(u string) time.Duration {
	switch u = strings.ToLower(u); {
	case u == "ms" || strings.HasPrefix(u, "milli"):
		return time.Millisecond
	case strings.HasPrefix(u, "h"):
		return time.Hour
	case strings.HasPrefix(u, "m"):
		return time.Minute
	}
	return time.Second
}

func parseTime(s string) (time.Time, bool) {
	s = strings.TrimSpace(s)
	if f := strings.Fields(s); len(f) > 1 {
		if last := strings.ToUpper(f[len(f)-1]); last == "UTC" || last == "GMT" {
			f[len(f)-1] = last
			s = strings.Join(f, " ")
		}
	}
	if strings.HasSuffix(s, "z") {
		s = s[:len(s)-1] + "Z"
	}
	for _, layout := range timeLayouts {
		if t, err := time.Parse(layout, s); err == nil {
			return t, true
		}
	}
	return time.Time{}, false
}
