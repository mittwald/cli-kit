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

func TestRecvTruncatedTrailerAfterFinish(t *testing.T) {
	const finished = "data: " + `{"choices":[{"index":0,"delta":{"content":"ok"},"finish_reason":"stop"}]}` + "\n\n"
	const partial = `data: {"choices":[],"usage":{"total_tokens":`
	for _, tc := range []struct {
		name, first, last string
		want              error
	}{
		{"usage", finished, partial, io.EOF},
		{"created after usage", finished, `data: {"choices":[],"usage":{"total_tokens":4},"created":1734`, io.EOF},
		{"created before usage", finished, `data: {"created":1734,"choices":[],"usage":{`, io.EOF},
		{"obfuscation after usage", finished, `data: {"usage":{"total_tokens":4},"obfuscation":"cut`, io.EOF},
		{"partial obfuscation key", finished, `data: {"choices":[],"usage":{},"obfu`, io.EOF},
		{"obfuscation before usage", finished, `data: {"obfuscation":"padding","usage":{`, io.EOF},
		{"obfuscation alone", finished, `data: {"obfuscation":"cut`, io.ErrUnexpectedEOF},
		{"obfuscation before finish", "data: {}\n", `data: {"usage":{},"obfuscation":"cut`, io.ErrUnexpectedEOF},
		{"invalid obfuscation", finished, `data: {"usage":{},"obfuscation":{`, io.ErrUnexpectedEOF},
		{"error after obfuscation", finished, `data: {"usage":{},"obfuscation":"ok","error":{`, io.ErrUnexpectedEOF},
		{"choices after usage", finished, `data: {"usage":{"total_tokens":4},"choices":`, io.EOF},
		{"partial choices key after usage", finished, `data: {"usage":{}, "choic`, io.EOF},
		{"choices key after usage", finished, `data: {"usage":{}, "choices"`, io.EOF},
		{"choices array start after usage", finished, `data: {"usage":{}, "choices" : [ `, io.EOF},
		{"choices before usage", finished, `data: {"choices":`, io.ErrUnexpectedEOF},
		{"choices after null usage", finished, `data: {"usage":null,"choices":`, io.ErrUnexpectedEOF},
		{"choices after error", finished, `data: {"usage":{},"error":{},"choices":`, io.ErrUnexpectedEOF},
		{"choices before finish", "data: {}\n", `data: {"usage":{},"choices":`, io.ErrUnexpectedEOF},
		{"malformed choices after usage", finished, `data: {"usage":{},"choices"{`, io.ErrUnexpectedEOF},
		{"choice begun after usage", finished, `data: {"usage":{},"choices":[{`, io.ErrUnexpectedEOF},
		{"ambiguous choices key", finished, `data: {"usage":{},"c`, io.ErrUnexpectedEOF},
		{"ambiguous message key", finished, `data: {"choices":[],"m`, io.ErrUnexpectedEOF},
		{"partial created key", finished, `data: {"usage":{},"crea`, io.EOF},
		{"missing timestamp", finished, `data: {"usage":{},"created":`, io.EOF},
		{"model alone", finished, `data: {"model":"cut`, io.ErrUnexpectedEOF},
		{"only metadata", finished, `data: {"id":"abc","created":1734`, io.ErrUnexpectedEOF},
		{"only metadata and comma", finished, `data: {"id":"abc",`, io.ErrUnexpectedEOF},
		{"only metadata key", finished, `data: {"id":"abc","mod`, io.ErrUnexpectedEOF},
		{"metadata then choices", finished, `data: {"id":"abc","choices":[],"model":"cut`, io.EOF},
		{"model key before usage", finished, `data: {"choices":[],"mod`, io.EOF},
		{"metadata before finish", "data: {}\n", `data: {"choices":[],"model":"cut`, io.ErrUnexpectedEOF},
		{"output before model", finished, `data: {"choices":[{"delta":{"content":"more"}}],"model":"cut`, io.ErrUnexpectedEOF},
		{"error before model", finished, `data: {"error":{},"model":"cut`, io.ErrUnexpectedEOF},
		{"diagnostic before model", finished, `data: {"message":"rate limited","model":"cut`, io.ErrUnexpectedEOF},
		{"error after model", finished, `data: {"model":"ok","error":{"message":"cut`, io.ErrUnexpectedEOF},
		{"null prefix n", finished, `data: {"usage":{},"system_fingerprint":n`, io.EOF},
		{"null prefix nu", finished, `data: {"usage":{},"system_fingerprint":nu`, io.EOF},
		{"null prefix nul", finished, `data: {"choices":[],"service_tier": nul`, io.EOF},
		{"full null", finished, `data: {"usage":{},"system_fingerprint":null`, io.EOF},
		{"invalid null", finished, `data: {"usage":{},"system_fingerprint":nux`, io.ErrUnexpectedEOF},
		{"null without trailer", finished, `data: {"system_fingerprint":nu`, io.ErrUnexpectedEOF},
		{"null before finish", "data: {}\n", `data: {"usage":{},"system_fingerprint":nu`, io.ErrUnexpectedEOF},
		{"partial null timestamp", finished, `data: {"usage":{},"created":nu`, io.ErrUnexpectedEOF},
		{"partial null usage", finished, `data: {"choices":[],"usage":nu`, io.ErrUnexpectedEOF},
		{"partial null error", finished, `data: {"usage":{},"error":nu`, io.ErrUnexpectedEOF},
		{"invalid timestamp", finished, `data: {"usage":{},"created":1.2`, io.ErrUnexpectedEOF},
		{"object timestamp", finished, `data: {"usage":{},"created":{"error":`, io.ErrUnexpectedEOF},
		{"invalid model type", finished, `data: {"choices":[],"model":{`, io.ErrUnexpectedEOF},
		{"diagnostic after usage", finished, `data: {"usage":{},"message":"rate limited"`, io.ErrUnexpectedEOF},
		{"unknown value after usage", finished, `data: {"usage":{},"other":"done"`, io.ErrUnexpectedEOF},
		{"invalid model after usage", finished, `data: {"usage":{},"model":{"error":"bad"}`, io.ErrUnexpectedEOF},
		{"empty choices after usage", finished, `data: {"usage":{},"choices":[],"model":"cut`, io.EOF},
		{"model after usage", finished, `data: {"choices":[],"usage":{"total_tokens":4},"model":"cut`, io.EOF},
		{"metadata key", finished, `data: {"usage":{},"mod`, io.EOF},
		{"id after usage", finished, `data: {"usage":{},"id":"cut`, io.EOF},
		{"final brace after metadata", finished, `data: {"usage":{},"model":"m"`, io.EOF},
		{"model before usage", finished, `data: {"choices":[],"model":"cut`, io.EOF},
		{"partial error after usage", finished, `data: {"usage":{},"error":{"message":"cut`, io.ErrUnexpectedEOF},
		{"complete error after usage", finished, `data: {"usage":{},"error":{},"model":"cut`, io.ErrUnexpectedEOF},
		{"output after usage", finished, `data: {"usage":{},"choices":[{"delta":{"content":"cut`, io.ErrUnexpectedEOF},
		{"unknown field after usage", finished, `data: {"usage":{},"other":"cut`, io.ErrUnexpectedEOF},
		{"malformed metadata", finished, `data: {"usage":{},"model":oops`, io.ErrUnexpectedEOF},
		{"non-metadata payload", finished, `data: {"usage":{},"model":{"error":"cut`, io.ErrUnexpectedEOF},
		{"null usage", finished, `data: {"usage":null,"model":"cut`, io.ErrUnexpectedEOF},
		{"partial usage key", finished, `data: {"choices":[],"usag`, io.EOF},
		{"truncated key with spaces", finished, `data: {"id":"id", "choices": [ ], "u`, io.EOF},
		{"usage missing quote", finished, `data: {"choices":[],"usage`, io.EOF},
		{"usage missing colon", finished, `data: {"choices":[],"usage"`, io.EOF},
		{"partial key before finish", "data: {}\n", `data: {"choices":[],"usag`, io.ErrUnexpectedEOF},
		{"other key", finished, `data: {"choices":[],"user`, io.ErrUnexpectedEOF},
		{"unknown key", finished, `data: {"choices":[],"`, io.ErrUnexpectedEOF},
		{"nested key", finished, `data: {"choices":[],"meta":{"usag`, io.ErrUnexpectedEOF},
		{"earlier error", finished, `data: {"error":{},"usag`, io.ErrUnexpectedEOF},
		{"nonempty choice before key", finished, `data: {"choices":[{}],"usag`, io.ErrUnexpectedEOF},
		{"missing comma", finished, `data: {"choices":[]"usag`, io.ErrUnexpectedEOF},
		{"short marker", finished, "data: [D", io.EOF},
		{"partial marker", finished, "data: [DON", io.EOF},
		{"missing bracket", finished, "data: [DONE", io.EOF},
		{"marker before finish", "data: {}\n", "data: [DON", io.ErrUnexpectedEOF},
		{"invalid marker", finished, "data: [DONEoops", io.ErrUnexpectedEOF},
		{"missing brace", finished, `data: {"choices":[ ],"usage":{"total_tokens":4}`, io.EOF},
		{"nonempty choice", finished, `data: {"choices":[{}],"usage":{`, io.ErrUnexpectedEOF},
		{"usage before finish", "data: {}\n", partial, io.ErrUnexpectedEOF},
		{"other choice", "data: " + `{"choices":[{"index":1,"finish_reason":"stop"}]}` + "\n", partial, io.ErrUnexpectedEOF},
		{"provider error", finished, `data: {"error":{"message":"usage`, io.ErrUnexpectedEOF},
		{"more output", finished, `data: {"choices":[{"delta":{"content":"usage`, io.ErrUnexpectedEOF},
		{"broken usage", finished, `data: {"usage":oops`, io.ErrUnexpectedEOF},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := NewStream(io.NopCloser(strings.NewReader(tc.first + tc.last)))
			defer s.Close()
			if _, err := s.Recv(); err != nil {
				t.Fatal(err)
			}
			if _, err := s.Recv(); !errors.Is(err, tc.want) {
				t.Fatalf("got %v, want %v", err, tc.want)
			}
		})
	}
}

func TestRecvInvalidDoneAfterFinish(t *testing.T) {
	const wire = "data: " + `{"choices":[{"finish_reason":"stop"}]}` + "\n\ndata: [DON"
	reset := errors.New("connection reset")
	for _, tc := range []struct {
		name string
		body io.Reader
		want error
	}{
		{"unexpected EOF", io.MultiReader(strings.NewReader(wire), iotest.ErrReader(io.ErrUnexpectedEOF)), io.EOF},
		{"reset", io.MultiReader(strings.NewReader(wire), iotest.ErrReader(reset)), reset},
		{"terminated line", strings.NewReader(wire + "\n\n"), nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := NewStream(io.NopCloser(iotest.DataErrReader(tc.body)))
			defer s.Close()
			if _, err := s.Recv(); err != nil {
				t.Fatal(err)
			}
			_, err := s.Recv()
			if tc.want == nil {
				if _, ok := errors.AsType[*json.SyntaxError](err); !ok {
					t.Fatalf("got %v, want syntax error", err)
				}
			} else if !errors.Is(err, tc.want) {
				t.Fatalf("got %v, want %v", err, tc.want)
			}
		})
	}
}

func TestRecvUsageReadErrorAfterFinish(t *testing.T) {
	const wire = "data: " + `{"choices":[{"finish_reason":"stop"}]}` + "\n\n" + `data: {"usage":{`
	body := io.MultiReader(strings.NewReader(wire), iotest.ErrReader(io.ErrUnexpectedEOF))
	s := NewStream(io.NopCloser(iotest.DataErrReader(body)))
	defer s.Close()
	if _, err := s.Recv(); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if _, err := s.Recv(); !errors.Is(err, io.EOF) {
			t.Fatalf("got %v, want EOF", err)
		}
	}
}
