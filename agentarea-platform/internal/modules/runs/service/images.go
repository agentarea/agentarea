package service

import (
	"bytes"
	"fmt"
	"image"
	_ "image/gif"
	"image/jpeg"
	"image/png"
	"net/http"

	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp"

	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/runs/domain"
)

// maxImagePixels bounds the image a run decodes to check it.
const maxImagePixels = 100_000_000

// imageInfo is an image a run keeps, as it is.
type imageInfo struct {
	MimeType      string
	Width, Height int
}

// inspectImage is data as an image a model reads: a PNG, JPEG, GIF or WebP
// that decodes whole. ok is false when data is none of those formats; a
// broken one is an error, since a provider refuses it on every later call.
func inspectImage(data []byte) (imageInfo, bool, error) {
	mime := http.DetectContentType(data)
	switch mime {
	case "image/png", "image/jpeg", "image/gif", "image/webp":
	default:
		return imageInfo{}, false, nil
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return imageInfo{}, true, fmt.Errorf("not a readable %s: %w", mime, err)
	}
	if cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width*cfg.Height > maxImagePixels {
		return imageInfo{}, true, fmt.Errorf("%dx%d is over %d pixels", cfg.Width, cfg.Height, maxImagePixels)
	}
	if _, _, err := image.Decode(bytes.NewReader(data)); err != nil {
		return imageInfo{}, true, fmt.Errorf("not a readable %s: %w", mime, err)
	}
	return imageInfo{MimeType: mime, Width: cfg.Width, Height: cfg.Height}, true, nil
}

// forModel is data as the model is sent it: an image whose longer edge is over
// domain.ModelImageEdge is scaled down to it, a JPEG unless it has transparency.
// A GIF stays as it is, since scaling keeps only its first frame.
func forModel(data []byte, info imageInfo) ([]byte, imageInfo, error) {
	w, h, scaled := modelSize(info)
	if !scaled {
		return data, info, nil
	}
	src, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, imageInfo{}, fmt.Errorf("not a readable %s: %w", info.MimeType, err)
	}
	dst := image.NewNRGBA(image.Rect(0, 0, w, h))
	draw.CatmullRom.Scale(dst, dst.Bounds(), src, src.Bounds(), draw.Src, nil)
	var b bytes.Buffer
	out := imageInfo{Width: w, Height: h}
	if dst.Opaque() {
		out.MimeType = "image/jpeg"
		err = jpeg.Encode(&b, dst, &jpeg.Options{Quality: 85})
	} else {
		out.MimeType = "image/png"
		err = png.Encode(&b, dst)
	}
	if err != nil {
		return nil, imageInfo{}, fmt.Errorf("scaling %s for the model: %w", info.MimeType, err)
	}
	return b.Bytes(), out, nil
}

// modelSize is the size forModel sends info at, and whether that is scaled down.
func modelSize(info imageInfo) (int, int, bool) {
	long := max(info.Width, info.Height)
	if long <= domain.ModelImageEdge || info.MimeType == "image/gif" {
		return info.Width, info.Height, false
	}
	return max(1, info.Width*domain.ModelImageEdge/long), max(1, info.Height*domain.ModelImageEdge/long), true
}

// imageReadNote is read_file's text for an image it attaches.
func imageReadNote(name string, info imageInfo, size int) string {
	note := fmt.Sprintf("%s is an image (%s, %dx%d px, %s); it is attached", name, info.MimeType, info.Width, info.Height, fileSize(size))
	if w, h, scaled := modelSize(info); scaled {
		return fmt.Sprintf("%s, scaled to %dx%d px.", note, w, h)
	}
	return note + "."
}

func fileSize(n int) string {
	if n < 1<<20 {
		return fmt.Sprintf("%d KB", (n+1023)/1024)
	}
	return fmt.Sprintf("%.1f MB", float64(n)/(1<<20))
}

const pdfMimeType = domain.PDFMimeType
