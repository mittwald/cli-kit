// Package sse reads JSON lines from provider event streams.
package sse

import (
	"bufio"
	"encoding/json"
	"errors"
	"io"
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
		s.unterminated = atEOF && advance == len(data) && advance > 0 && data[advance-1] != '\n'
		return advance, line, err
	})
	return s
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
