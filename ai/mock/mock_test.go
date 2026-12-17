package mock

import (
	"errors"
	"strings"
	"testing"

	"github.com/mittwald/cli-kit/ai"
)

func TestScripted(t *testing.T) {
	p := NewScripted("test", nil)
	p.Script("task", strings.Repeat("ü", 32), "second")
	r := &ai.Request{Tag: "task", Messages: []ai.Message{ai.User("question")}}
	var text strings.Builder
	out, err := p.Stream(t.Context(), r, func(ch ai.Chunk) error { text.WriteString(ch.Text); return nil })
	if err != nil || text.String() != out.Text || out.Text != strings.Repeat("ü", 32) {
		t.Fatal(out, err)
	}
	if out, err = p.Complete(t.Context(), r); err != nil || out.Text != "second" {
		t.Fatal(out, err)
	}
	fail := errors.New("fail")
	p.FailWith("task", fail)
	if _, err = p.Complete(t.Context(), r); !errors.Is(err, fail) || len(p.Calls()) != 3 {
		t.Fatal(err)
	}
}
