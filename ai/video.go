package ai

import (
	"context"
	"errors"
	"strings"
	"sync/atomic"
)

// VideoSupport remembers whether an endpoint and model reject video input.
type VideoSupport struct{ framesOnly atomic.Bool }

// FramesOnly reports whether video has been rejected for this model.
func (v *VideoSupport) FramesOnly() bool { return v.framesOnly.Load() }

// WithVideoFallback tries a native video request, then lazily extracts frames
// on an unsupported video or oversized clip. Only feature rejections persist.
func WithVideoFallback[T any](ctx context.Context, v *VideoSupport, video, frames func(context.Context) (T, error)) (T, error) {
	if !v.FramesOnly() {
		out, err := video(ctx)
		e, ok := errors.AsType[*Error](err)
		if !ok {
			return out, err
		}
		switch e.Status {
		case 413:
		case 400, 415, 422:
			if !strings.Contains(strings.ToLower(e.Message), "video") {
				return out, err
			}
			v.framesOnly.Store(true)
		default:
			return out, err
		}
	}
	if err := ctx.Err(); err != nil {
		var zero T
		return zero, err
	}
	return frames(ctx)
}
