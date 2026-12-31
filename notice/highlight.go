package notice

import (
	"regexp"
	"strings"
)

// A separator is punctuation, not a value a caller needs to mark.
var separator = Role{&roleSpec{name: "separator"}}

var clockTime = regexp.MustCompile(`^(?:[01]?\d|2[0-3]):[0-5]\d(?::[0-5]\d(?:\.\d+)?)?(?:Z|[+-](?:[01]\d|2[0-3]):[0-5]\d)?`)

// Try patterns only at the start of a token. A URL or a path keeps its
// color even when it contains a date, version or reference.
var highlights = []Pattern{
	{regexp.MustCompile(`^(?:(?i:https?://)|(?:~|\.\.?)?/|[A-Za-z]:[\\/])[^\s<>"'\x60(){}\[\]]+`), RolePath},
	{regexp.MustCompile(`^(?:\w[\w./-]*)?[#!]\d+`), RoleRef},
	{regexp.MustCompile(`^(?:\d{4}-(?:0[1-9]|1[0-2])-(?:0[1-9]|[12]\d|3[01])|(?:0?[1-9]|[12]\d|3[01])\.(?:0?[1-9]|1[0-2])\.\d{4})`), RoleDate},
	{clockTime, RoleTime},
	{regexp.MustCompile(`^v?\d+\.\d+\.\d+(?:-[\w-]+(?:\.[\w-]+)*)?(?:\+[\w-]+(?:\.[\w-]+)*)?`), RoleDetail},
	{regexp.MustCompile(`^\d+(?:\.\d+)? *(?:%|(?:[KMGTPE]i?|k)?B)`), RoleDetail},
	{regexp.MustCompile(`^(?:[[:xdigit:]]{64}|[[:xdigit:]]{7,40})`), RoleRef},
	{regexp.MustCompile(`^(?:->|::|[-·•–—|│→])`), separator},
}

const startDelimiters = " \n([{<\"'`=:,;"

// highlight appends ordinary text and its detected values, keeping every
// space around a separator outside the style.
func highlight(out []run, text string) []run {
	last := 0
	for start := 0; start < len(text); {
		size, role := detect(text, start)
		if size > 0 {
			if start > last {
				out = append(out, run{text: text[last:start]})
			}
			last = start + size
			out = append(out, run{text: text[start:last], role: role, value: true})
			start = last
			if role == RoleDate && strings.HasPrefix(text[start:], "T") {
				// The time in an ISO timestamp starts immediately after T.
				start++
				continue
			}
		}
		next := strings.IndexAny(text[start:], startDelimiters)
		if next < 0 {
			break
		}
		start += next + 1
	}
	if last < len(text) {
		out = append(out, run{text: text[last:]})
	}
	return out
}

func detect(text string, start int) (int, Role) {
	for _, pattern := range highlights {
		match := pattern.Match.FindString(text[start:])
		if match == "" {
			continue
		}
		switch pattern.Role {
		case separator:
			if start == 0 || text[start-1] != ' ' || !strings.HasPrefix(text[start+len(match):], " ") {
				continue
			}
		case RolePath:
			match = strings.TrimRight(match, ".,:;!?")
		case RoleTime:
			// A line and column such as main.go:12:34 are not a clock.
			if start > 0 && text[start-1] == ':' {
				continue
			}
		case RoleRef:
			// A bare decimal count is much more common than an all-digit commit ID.
			if !strings.ContainsAny(match, "#!abcdefABCDEF") {
				continue
			}
		}
		tail := text[start+len(match):]
		if pattern.Role == RoleDate && strings.HasPrefix(tail, "T") {
			clock := clockTime.FindString(tail[1:])
			if clock == "" {
				continue
			}
			tail = tail[1+len(clock):]
		}
		if tokenEnd(tail) {
			return len(match), pattern.Role
		}
	}
	return 0, Role{}
}

func tokenEnd(tail string) bool {
	// Accept a sentence-ending period, but not a partial IP address.
	tail = strings.TrimPrefix(tail, ".")
	return tail == "" || strings.IndexByte(" \n)]}>\"'`,;:!?", tail[0]) >= 0
}
