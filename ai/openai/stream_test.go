package openai

import (
	"errors"
	"io"
	"strings"
	"testing"
)

func TestRecv(t *testing.T) {
	s := NewStream(io.NopCloser(strings.NewReader(`: keepalive
data:
data: {"choices":[{"delta":{"content":"hi"}}]}
data: {"usage":{"completion_tokens":2}}
data: [DONE]
data: invalid
`)))
	defer s.Close()
	event, err := s.Recv()
	if err != nil || len(event.Choices) != 1 || event.Choices[0].Delta.Content != "hi" {
		t.Fatal(event, err)
	}
	event, err = s.Recv()
	if err != nil || event.Usage == nil || event.Usage.CompletionTokens != 2 {
		t.Fatal(event, err)
	}
	if _, err = s.Recv(); !errors.Is(err, io.EOF) {
		t.Fatal(err)
	}
}
