package ai

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"strconv"
	"time"
)

// Transcriber supports OpenAI-compatible audio transcriptions.
type Transcriber interface {
	Transcribe(context.Context, AudioRequest) (*Transcript, error)
}

// AudioRequest carries an audio file and transcription model.
type AudioRequest struct {
	Model, Filename, ContentType, Language string
	Data                                   []byte
	Temperature                            *float64
}

// Transcript preserves segment confidence so callers can filter silence.
type Transcript struct {
	Text, Language string
	Segments       []Segment
}

// Segment is a single timestamped part of a transcript.
type Segment struct {
	Text       string
	Start, End float64
	AvgLogprob *float64 `json:"avg_logprob"`
	NoSpeech   *float64 `json:"no_speech_prob"`
}

// Transcribe submits a replayable multipart upload and requests segment metadata.
func (c *Endpoint) Transcribe(ctx context.Context, r AudioRequest) (*Transcript, error) {
	if c.anthropic {
		return nil, errors.New("ai: transcription unsupported by this endpoint")
	}
	if len(r.Data) == 0 || r.Model == "" || r.Filename == "" {
		return nil, errors.New("ai: transcription requires audio, model and filename")
	}
	var body bytes.Buffer
	w := multipart.NewWriter(&body)
	fields := map[string]string{"model": r.Model, "response_format": "verbose_json"}
	if r.Language != "" {
		fields["language"] = r.Language
	}
	if r.Temperature != nil {
		fields["temperature"] = strconv.FormatFloat(*r.Temperature, 'g', -1, 64)
	}
	for k, v := range fields {
		if err := w.WriteField(k, v); err != nil {
			return nil, err
		}
	}
	h := make(textproto.MIMEHeader)
	h.Set("Content-Disposition", mime.FormatMediaType("form-data", map[string]string{"name": "file", "filename": r.Filename}))
	ct := r.ContentType
	if ct == "" {
		ct = http.DetectContentType(r.Data)
		if ct == "application/octet-stream" {
			ct = "audio/mpeg"
		}
	}
	if _, _, err := mime.ParseMediaType(ct); err != nil {
		return nil, err
	}
	h.Set("Content-Type", ct)
	file, err := w.CreatePart(h)
	if err != nil {
		return nil, err
	}
	if _, err = file.Write(r.Data); err != nil {
		return nil, err
	}
	if err = w.Close(); err != nil {
		return nil, err
	}
	var out Transcript
	if err = c.DoJSON(ctx, http.MethodPost, "/audio/transcriptions", w.FormDataContentType(), body.Bytes(), &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// DoJSON sends a replayable provider-specific request relative to the configured endpoint.
func (c *Endpoint) DoJSON(ctx context.Context, method, path, contentType string, body []byte, out any) error {
	rt := c.cfg.Retrier
	var waited time.Duration
	retries, limited := 0, 0
	for {
		ac, cancel := context.WithTimeout(ctx, c.cfg.Timeout)
		err := c.doJSON(ac, method, path, contentType, body, out)
		cancel()
		var le *Error
		if !errors.As(err, &le) || !Retryable(le.Status) {
			return err
		}
		if le.Status == http.StatusTooManyRequests {
			wait := rt.RateLimitBackoff(limited, le)
			if !rt.KeepWaiting(limited, waited, wait) {
				return err
			}
			limited++
			waited += wait
			if err := WaitRateLimit(ctx, RateLimit{Provider: c.Name(), Wait: wait}); err != nil {
				return err
			}
		} else {
			if retries >= rt.MaxRetries {
				return err
			}
			if err := Wait(ctx, rt.Backoff(retries, le.Response())); err != nil {
				return err
			}
			retries++
		}
	}
}

func (c *Endpoint) doJSON(ctx context.Context, method, path, contentType string, body []byte, out any) error {
	if len(path) == 0 || path[0] != '/' {
		return errors.New("ai: expected endpoint-relative path")
	}
	req, err := http.NewRequestWithContext(ctx, method, c.endpoint(path), bytes.NewReader(body))
	if err != nil {
		return err
	}
	c.headers(req)
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	resp, err := c.send(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode/100 != 2 {
		return c.httpError(resp)
	}
	if err = json.NewDecoder(io.LimitReader(resp.Body, 64<<20)).Decode(out); err != nil {
		return fmt.Errorf("ai: decode response: %w", err)
	}
	return nil
}
