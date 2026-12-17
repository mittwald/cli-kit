package ai

import (
	"context"
	"net/http"
	"strings"
	"time"
)

// Event reports call progress without prompt, credential or response content.
type Event struct {
	Kind, Tag string
	Attempt   int
	Wait      time.Duration
	Usage     Usage
}
type eventKey struct{}

// Observe attaches a synchronous observer. It may be invoked by concurrent calls.
func Observe(ctx context.Context, fn func(Event)) context.Context {
	return context.WithValue(ctx, eventKey{}, fn)
}

func emit(ctx context.Context, e Event) {
	if fn, _ := ctx.Value(eventKey{}).(func(Event)); fn != nil {
		fn(e)
	}
}

func (c *Endpoint) send(req *http.Request) (*http.Response, error) {
	q := c.cfg.Quota
	if q == nil {
		return c.hc.Do(req)
	}
	t, err := q.wait(req.Context())
	if err != nil {
		return nil, err
	}
	resp, err := c.hc.Do(req)
	if err != nil {
		q.seen(nil, false, t)
	} else {
		q.seen(resp.Header, resp.StatusCode == 429, t)
	}
	return resp, err
}

func (c *Endpoint) refusal() *Error {
	return &Error{Provider: c.Name(), Message: "the model declined to answer (refusal)", Internal: true}
}

type feature struct{ model, field string }

func (c *Endpoint) applyRejections(r *Request) {
	if _, ok := c.rejected.Load(feature{r.Model, "reasoning_effort"}); ok {
		r.ReasoningEffort = ""
	}
	if _, ok := c.rejected.Load(feature{r.Model, "chat_template_kwargs"}); ok {
		delete(r.Extra, "chat_template_kwargs")
	}
}

func (c *Endpoint) reject(r *Request, msg string) bool {
	field := ""
	if _, ok := r.Extra["chat_template_kwargs"]; ok && strings.Contains(msg, "chat_template_kwargs") {
		field = "chat_template_kwargs"
	} else if r.ReasoningEffort != "" && mentions(msg, "reasoning") {
		field = "reasoning_effort"
	}
	if field == "" {
		return false
	}
	c.rejected.Store(feature{r.Model, field}, true)
	c.applyRejections(r)
	return true
}
