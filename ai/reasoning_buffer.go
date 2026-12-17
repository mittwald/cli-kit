package ai

import (
	"strings"
	"sync"
)

// BufferedReasoningSink collects concurrent reasoning fragments.
type BufferedReasoningSink struct {
	mu  sync.Mutex
	buf strings.Builder
}

// Append adds one fragment.
func (b *BufferedReasoningSink) Append(delta string) {
	if b == nil || delta == "" {
		return
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	b.buf.WriteString(delta)
}

// End leaves the buffer available to read.
func (b *BufferedReasoningSink) End() {}

func (b *BufferedReasoningSink) String() string {
	if b == nil {
		return ""
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

type teeReasoningSink struct {
	sinks []ReasoningSink
}

// TeeReasoningSinks forwards events to every non-nil sink.
func TeeReasoningSinks(sinks ...ReasoningSink) ReasoningSink {
	filtered := make([]ReasoningSink, 0, len(sinks))
	for _, sink := range sinks {
		if sink != nil {
			filtered = append(filtered, sink)
		}
	}
	switch len(filtered) {
	case 0:
		return nil
	case 1:
		return filtered[0]
	default:
		return &teeReasoningSink{sinks: filtered}
	}
}

func (t *teeReasoningSink) Append(delta string) {
	if t == nil {
		return
	}
	for _, sink := range t.sinks {
		sink.Append(delta)
	}
}

func (t *teeReasoningSink) End() {
	if t == nil {
		return
	}
	for _, sink := range t.sinks {
		sink.End()
	}
}

// ReasoningSink receives streamed thinking followed by End.
type ReasoningSink interface {
	Append(string)
	End()
}
