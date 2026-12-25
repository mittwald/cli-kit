package openai

import (
	"encoding/json"
	"errors"
	"io"
	"strings"
	"testing"
	"testing/iotest"
)

func TestRecvTruncatedLine(t *testing.T) {
	const partial = `data: {"choices":[`
	reset := errors.New("connection reset")
	for _, tt := range []struct {
		name string
		body io.Reader
		want error
	}{
		{"reset", io.MultiReader(strings.NewReader(partial), iotest.ErrReader(reset)), reset},
		{"eof", strings.NewReader(partial), io.ErrUnexpectedEOF},
		{"complete malformed line", strings.NewReader(partial + "\n" + partial), nil},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s := NewStream(io.NopCloser(iotest.DataErrReader(tt.body)))
			defer s.Close()
			_, err := s.Recv()
			if tt.want != nil {
				if !errors.Is(err, tt.want) {
					t.Fatalf("got %v, want %v", err, tt.want)
				}
			} else if _, ok := errors.AsType[*json.SyntaxError](err); !ok {
				t.Fatalf("got %v, want syntax error", err)
			}
		})
	}
}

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

func TestRecvArrayErrorMessage(t *testing.T) {
	const peer = "stream error: stream ID 57; INTERNAL_ERROR; received from peer"
	body := `data: {"error":{"message":["private",{"message":"` + peer + `","input":"secret"}],"input":"secret"}}`
	s := NewStream(io.NopCloser(strings.NewReader(body)))
	defer s.Close()
	event, err := s.Recv()
	e, ok := errors.AsType[*StreamError](err)
	if !ok || e.Message != "private, "+peer || strings.Contains(err.Error(), "private") || event.Error == nil || event.Error.Message != e.Message {
		t.Fatalf("got event=%+v err=%v, want a redacted stream error with the peer diagnostic", event, err)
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

func TestBareErrorEnvelopes(t *testing.T) {
	for _, body := range []string{
		`  {"error":{"message":"private"}}`,
		"{\n  \"error\": \"invalid\",\n  \"detail\": \"private\"\n}\n",
		": keepalive\n\n" + `{"error":"private"}` + "\n",
	} {
		s := NewStream(io.NopCloser(strings.NewReader(body)))
		_, err := s.Recv()
		e, ok := errors.AsType[*StreamError](err)
		if !ok || e.Message != "private" || strings.Contains(err.Error(), "private") {
			t.Fatalf("got %v, want a redacted provider error", err)
		}
		if _, err := s.Recv(); !errors.Is(err, io.EOF) {
			t.Fatalf("after provider error: %v", err)
		}
		_ = s.Close()
	}
}

func TestRecvDoneWithReadError(t *testing.T) {
	for _, end := range []string{"data: [DONE]\n\n", "data: [DONE]"} {
		body := io.MultiReader(strings.NewReader("data: {}\n"+end), iotest.ErrReader(io.ErrUnexpectedEOF))
		s := NewStream(io.NopCloser(iotest.DataErrReader(body)))
		if _, err := s.Recv(); err != nil {
			t.Fatal(err)
		}
		for range 2 {
			if _, err := s.Recv(); !errors.Is(err, io.EOF) {
				t.Fatalf("after %q: got %v, want EOF", end, err)
			}
		}
		_ = s.Close()
	}
}
