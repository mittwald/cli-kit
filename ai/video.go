package ai

import (
	"context"
	"errors"
	"regexp"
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
		if !errors.Is(err, ErrRequestTooLarge) {
			e, ok := errors.AsType[*Error](err)
			if !ok || (e.Status != 413 && !videoError(e)) {
				return out, err
			}
			if e.Status != 413 && rejectsVideo(e.Message) {
				v.framesOnly.Store(true)
			}
		}
	}
	if err := ctx.Err(); err != nil {
		var zero T
		return zero, err
	}
	return frames(ctx)
}

// Clip errors (duration, encoding, resolution, etc.) warrant a one-shot
// fallback. Remember only an explicit rejection of video as an input type.
const videoInput = `['"]?video(?:_url| inputs?| content| modality|s)?\b['"]?`

var videoRejection = regexp.MustCompile(`(?i)\b(?:` +
	videoInput + `\s*:?\s*(?:(?:is|are)\s+)?(?:unsupported|not supported|not allowed)\b` +
	`|(?:does not support|doesn't support|cannot accept|unsupported(?: (?:input|content|media) type:?)?)\s+` + videoInput +
	`|at most 0 videos?\b)`)

func rejectsVideo(msg string) bool {
	if mentions(msg, "codec", "encoding", "duration", "resolution", "too large", "format", "size limit", "mime", "file type", "video/", "this video", "the video file") {
		return false
	}
	return videoRejection.MatchString(msg)
}

func videoError(e *Error) bool {
	return (e.Status == 400 || e.Status == 415 || e.Status == 422) && mentions(e.Message, "video")
}
