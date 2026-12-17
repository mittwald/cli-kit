package ai

import (
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"
	"strings"
)

// PartType is the kind of a message part.
type PartType string

// The part types.
const (
	PartText  PartType = "text"
	PartImage PartType = "image"
	PartVideo PartType = "video"
	PartPDF   PartType = "pdf"
)

// The media types models accept as images.
const (
	MediaJPEG = "image/jpeg"
	MediaPNG  = "image/png"
	MediaWebP = "image/webp"
	MediaGIF  = "image/gif"
	MediaPDF  = "application/pdf"
)

// Part is one piece of a message: text, an image or a PDF document.
type Part struct {
	Type PartType `json:"type"`
	// Text is the content of a text part.
	Text string `json:"text,omitempty"`
	// MediaType is the image's type (image/jpeg, image/png, image/webp,
	// image/gif) or application/pdf.
	MediaType string `json:"media_type,omitempty"`
	// Data is the raw image or PDF bytes (not base64).
	Data []byte `json:"-"`
	// Filename names a PDF for providers that want one.
	Filename string `json:"filename,omitempty"`
}

// TextPart returns a text part.
func TextPart(text string) Part { return Part{Type: PartText, Text: text} }

// ImagePart returns an image part. mediaType is image/jpeg, image/png,
// image/webp or image/gif.
func ImagePart(mediaType string, data []byte) Part {
	return Part{Type: PartImage, MediaType: mediaType, Data: data}
}

// PDFPart returns a PDF document part. filename may be empty.
func PDFPart(filename string, data []byte) Part {
	return Part{Type: PartPDF, MediaType: MediaPDF, Data: data, Filename: filename}
}

// MediaPart sniffs data and returns an image or PDF part for it, or an
// error when it is neither a supported image nor a PDF. It suits uploads
// whose declared content type cannot be trusted.
func MediaPart(filename string, data []byte) (Part, error) {
	mt := http.DetectContentType(data)
	if i := strings.IndexByte(mt, ';'); i >= 0 {
		mt = mt[:i]
	}
	switch {
	case mt == MediaPDF:
		return PDFPart(filename, data), nil
	case SupportedImage(mt):
		return ImagePart(mt, data), nil
	}
	return Part{}, fmt.Errorf("unsupported file type %s (want JPEG, PNG, WebP, GIF or PDF)", mt)
}

// SupportedImage reports whether models accept images of mediaType.
func SupportedImage(mediaType string) bool {
	switch mediaType {
	case MediaJPEG, MediaPNG, MediaWebP, MediaGIF:
		return true
	}
	return false
}

// Validate checks that the part is complete and of a supported type.
func (p Part) Validate() error {
	switch p.Type {
	case PartText:
		return nil
	case PartImage:
		if !SupportedImage(p.MediaType) {
			return fmt.Errorf("unsupported image type %q", p.MediaType)
		}
	case PartVideo:
		if p.MediaType != "video/mp4" {
			return errors.New("expected MP4 video")
		}
	case PartPDF:
		if p.MediaType != "" && p.MediaType != MediaPDF {
			return fmt.Errorf("PDF part has media type %q", p.MediaType)
		}
	default:
		return fmt.Errorf("unknown part type %q", p.Type)
	}
	if len(p.Data) == 0 {
		return errors.New(string(p.Type) + " part has no data")
	}
	return nil
}

// Base64 returns the part's data in standard base64.
func (p Part) Base64() string { return base64.StdEncoding.EncodeToString(p.Data) }

// DataURL returns the part's data as a data: URL.
func (p Part) DataURL() string {
	mt := p.MediaType
	if p.Type == PartPDF {
		mt = MediaPDF
	}
	return "data:" + mt + ";base64," + p.Base64()
}

// VideoPart attaches an MP4 clip.
func VideoPart(data []byte) Part { return Part{Type: PartVideo, MediaType: "video/mp4", Data: data} }
