// Package sse reads JSON lines from provider event streams.
package sse

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"io"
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

// TruncatedTrailer recognizes a final [DONE] marker or usage event cut
// short by EOF. Callers must have already received a finish reason.
func (s *Scanner) TruncatedTrailer(data string) bool {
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
	for dec.More() {
		key, err := dec.Token()
		if errors.Is(err, io.ErrUnexpectedEOF) {
			// The unread key can include the preceding comma and
			// whitespace. A quote alone identifies no field.
			partial := strings.TrimLeft(strings.TrimPrefix(data[dec.InputOffset():], ","), " \t\r\n")
			return len(partial) > 1 && strings.HasPrefix(`"usage`, partial)
		}
		if err != nil || key == "error" || key == "errors" {
			return false
		}
		if key == "choices" {
			var choices []json.RawMessage
			if dec.Decode(&choices) != nil || len(choices) > 0 {
				return false
			}
			continue
		}
		var value json.RawMessage
		err = dec.Decode(&value)
		if key == "usage" {
			// The usage value or just the final closing brace can be missing.
			return errors.Is(err, io.ErrUnexpectedEOF) || errors.Is(err, io.EOF) ||
				(err == nil && strings.TrimSpace(data[dec.InputOffset():]) == "")
		}
		if err != nil {
			return false
		}
	}
	return false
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
