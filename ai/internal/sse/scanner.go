// Package sse reads JSON lines from provider event streams.
package sse

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"slices"
	"strconv"
	"strings"

	"github.com/mittwald/cli-kit/ai/internal/provider"
)

// Scanner tracks whether the final line ended at a read failure.
type Scanner struct {
	*bufio.Scanner
	unterminated bool
}

// NewScanner reads lines up to 16 MiB.
func NewScanner(r io.Reader) *Scanner {
	s := &Scanner{Scanner: bufio.NewScanner(r)}
	s.Buffer(make([]byte, 0, 64<<10), 16<<20)
	s.Split(func(data []byte, atEOF bool) (int, []byte, error) {
		advance, line, err := bufio.ScanLines(data, atEOF)
		// A gateway may send one JSON object instead of SSE. Keep a
		// pretty-printed object together within the same event size limit.
		if bytes.HasPrefix(bytes.TrimSpace(line), []byte("{")) && !json.Valid(line) {
			if !atEOF {
				return 0, nil, nil
			}
			if json.Valid(data) {
				return len(data), data, nil
			}
		}
		s.unterminated = atEOF && advance == len(data) && advance > 0 && data[advance-1] != '\n'
		return advance, line, err
	})
	return s
}

// Data returns the current SSE payload. Some gateways indent data lines.
func (s *Scanner) Data() (string, bool) {
	data, ok := bytes.CutPrefix(bytes.TrimLeft(s.Bytes(), " \t"), []byte("data:"))
	if !ok {
		return "", false
	}
	return string(bytes.TrimSpace(data)), true
}

// Decode parses the current event. ScanLines returns an unfinished line
// before Scanner.Err surfaces the transport failure that cut it short.
func (s *Scanner) Decode(data string, v any) error {
	err := json.Unmarshal([]byte(data), v)
	if err != nil && s.unterminated {
		if _, ok := errors.AsType[*json.SyntaxError](err); ok {
			if cause := s.Err(); cause != nil {
				return cause
			}
			return io.ErrUnexpectedEOF
		}
	}
	return err
}

// TruncatedTrailer recognizes a final [DONE] marker or metadata event cut
// short by EOF. Callers must have already received a finish reason.
func (s *Scanner) TruncatedTrailer(data string, expectUsage bool) bool {
	if !s.unterminated || (s.Err() != nil && !errors.Is(s.Err(), io.ErrUnexpectedEOF)) {
		return false
	}
	if data != "" && strings.HasPrefix("[DONE]", data) {
		return true
	}
	// Inspect top-level fields so a partial delta or error containing
	// the word "usage" cannot hide a stream failure.
	dec := json.NewDecoder(strings.NewReader(data))
	if start, err := dec.Token(); err != nil || start != json.Delim('{') {
		return false
	}
	// For a single finished choice with usage requested, a final chat
	// chunk can start with metadata before its empty choices and usage.
	// Still reject any evidence of more output or a provider error.
	trailer, sawUsage := false, false
	for {
		rest := strings.TrimSpace(data[dec.InputOffset():])
		if rest == "" || rest == "," {
			return trailer
		}
		if !dec.More() {
			return false
		}
		key, err := dec.Token()
		if errors.Is(err, io.ErrUnexpectedEOF) {
			partial := strings.TrimSpace(strings.TrimPrefix(rest, ","))
			return partialTrailerKey(partial, trailer, sawUsage)
		}
		name, ok := key.(string)
		if err != nil || !ok {
			return false
		}
		if name != "usage" && name != "choices" && name != "created" && !stringMetadata(name) {
			return false
		}
		var value json.RawMessage
		start := dec.InputOffset()
		err = dec.Decode(&value)
		if errors.Is(err, io.ErrUnexpectedEOF) || errors.Is(err, io.EOF) {
			tail := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(data[start:]), ":"))
			if name == "usage" {
				return tail == "" || tail[0] == '{'
			}
			// After complete usage, an empty choices array may be cut
			// before its closing bracket. Never accept a partial element.
			if name == "choices" {
				return sawUsage && (tail == "" || tail == "[")
			}
			// Nullable string fields may be cut inside the null literal.
			return trailer && (tail == "" || (stringMetadata(name) &&
				(tail[0] == '"' || strings.HasPrefix("null", tail))))
		}
		if err != nil || !validMetadata(name, value) {
			return false
		}
		if name == "usage" {
			sawUsage = true
		}
		if sawUsage || name == "choices" || (expectUsage && name == "object" && string(value) == `"chat.completion.chunk"`) {
			trailer = true
		}
	}
}

var stringFields = []string{"model", "id", "object", "service_tier", "system_fingerprint", "obfuscation"}

func stringMetadata(key string) bool {
	return slices.Contains(stringFields, key)
}

func partialTrailerKey(partial string, trailer, sawUsage bool) bool {
	key, ok := strings.CutPrefix(partial, `"`)
	// A single "c" or "m" could also begin choices or message.
	if !ok || key == "" || key == "c" || key == "m" {
		return false
	}
	if strings.HasPrefix("usage", key) || (sawUsage && strings.HasPrefix("choices", key)) {
		return true
	}
	if !trailer {
		return false
	}
	return strings.HasPrefix("created", key) ||
		slices.ContainsFunc(stringFields, func(name string) bool { return strings.HasPrefix(name, key) })
}

func validMetadata(name string, value json.RawMessage) bool {
	switch name {
	case "usage":
		return value[0] == '{'
	case "choices":
		return value[0] == '[' && len(bytes.TrimSpace(value[1:len(value)-1])) == 0
	case "created":
		_, err := strconv.ParseUint(string(value), 10, 64)
		return err == nil
	default:
		return value[0] == '"' || string(value) == "null"
	}
}

// BareError recognizes a JSON error envelope outside an SSE data field.
func (s *Scanner) BareError() (string, bool) {
	raw := bytes.TrimSpace(s.Bytes())
	if len(raw) == 0 || raw[0] != '{' {
		return "", false
	}
	var fields provider.ErrorFields
	if json.Unmarshal(raw, &fields) != nil || fields.Error == nil {
		return "", false
	}
	return fields.Diagnostic(), true
}
