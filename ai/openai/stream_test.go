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

func TestStreamErrorRedactsProviderMessage(t *testing.T) {
	s := NewStream(io.NopCloser(strings.NewReader(`data: {"error":{"message":"private prompt"}}`)))
	defer s.Close()
	event, err := s.Recv()
	var provider *StreamError
	if !errors.As(err, &provider) || strings.Contains(err.Error(), "private") || provider.Message != "private prompt" || event.Error.Message != provider.Message {
		t.Fatal(event, err)
	}
}

func TestRawRefusal(t *testing.T) {
	stream := NewStream(io.NopCloser(strings.NewReader(`data: : keep-alive
data: {"choices":[{"delta":{"refusal":"private"}}]}
`)))
	defer stream.Close()
	ev, err := stream.Recv()
	if !errors.Is(err, ErrRefusal) || strings.Contains(err.Error(), "private") || ev.Choices[0].Delta.Refusal != "private" {
		t.Fatal(ev, err)
	}
}
