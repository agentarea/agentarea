package service

import (
	"bytes"
	"encoding/binary"
	"hash/crc32"
	"image"
	"image/color"
	"image/png"
	"math/rand/v2"
	"testing"

	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/runs/domain"
)

func pngBytes(t *testing.T, w, h int) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewRGBA(image.Rect(0, 0, w, h))); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func TestInspectImageReadsAWholeImage(t *testing.T) {
	info, ok, err := inspectImage(pngBytes(t, 40, 30))
	if err != nil || !ok || info != (imageInfo{MimeType: "image/png", Width: 40, Height: 30}) {
		t.Fatalf("%+v %v %v", info, ok, err)
	}
}

func TestInspectImageLeavesOtherFilesAlone(t *testing.T) {
	for _, data := range [][]byte{[]byte("hello"), []byte("%PDF-1.7\n"), {}} {
		if _, ok, err := inspectImage(data); ok || err != nil {
			t.Fatalf("%q: ok %v err %v", data, ok, err)
		}
	}
}

func TestInspectImageRefusesABrokenOrHugeImage(t *testing.T) {
	data := pngBytes(t, 4, 4)
	if _, ok, err := inspectImage(data[:40]); !ok || err == nil {
		t.Fatalf("truncated: ok %v err %v", ok, err)
	}
	huge := append([]byte(nil), data...)
	binary.BigEndian.PutUint32(huge[16:20], 60000)
	binary.BigEndian.PutUint32(huge[20:24], 60000)
	binary.BigEndian.PutUint32(huge[29:33], crc32.ChecksumIEEE(huge[12:29]))
	if _, ok, err := inspectImage(huge); !ok || err == nil {
		t.Fatalf("60000x60000: ok %v err %v", ok, err)
	}
}

// photoImage is a gradient with sensor-like noise, which PNG stores badly and JPEG well, as with a photo or a rendered frame.
func photoImage(w, h int, alpha uint8) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	r := rand.New(rand.NewPCG(1, 2))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			n := uint8(r.IntN(16))
			img.SetNRGBA(x, y, color.NRGBA{R: uint8(x*255/w) + n, G: uint8(y*255/h) + n, B: 128 + n, A: alpha})
		}
	}
	return img
}

func encodePNG(t *testing.T, img image.Image) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func TestForModelScalesALargeOpaqueImageToJPEG(t *testing.T) {
	data := encodePNG(t, photoImage(1080, 1920, 255))
	info, _, _ := inspectImage(data)
	out, got, err := forModel(data, info)
	if err != nil {
		t.Fatal(err)
	}
	if got.MimeType != "image/jpeg" || got.Height != domain.ModelImageEdge || got.Width != 1080*domain.ModelImageEdge/1920 {
		t.Fatalf("got %+v, want a JPEG with a %d px longer edge", got, domain.ModelImageEdge)
	}
	if len(out) >= len(data)/2 {
		t.Fatalf("%d bytes from %d: not smaller", len(out), len(data))
	}
	if check, ok, err := inspectImage(out); !ok || err != nil || check != got {
		t.Fatalf("output reads as %+v %v %v, want %+v", check, ok, err, got)
	}
}

func TestForModelKeepsTransparencyAsPNG(t *testing.T) {
	data := encodePNG(t, photoImage(2400, 600, 128))
	info, _, _ := inspectImage(data)
	_, got, err := forModel(data, info)
	if err != nil {
		t.Fatal(err)
	}
	if got.MimeType != "image/png" || got.Width != domain.ModelImageEdge {
		t.Fatalf("got %+v, want a PNG %d px wide", got, domain.ModelImageEdge)
	}
}

func TestForModelLeavesAnImageThatFitsAsItIs(t *testing.T) {
	data := encodePNG(t, photoImage(800, 600, 255))
	info, _, _ := inspectImage(data)
	out, got, err := forModel(data, info)
	if err != nil || !bytes.Equal(out, data) || got != info {
		t.Fatalf("changed an image that fits: %+v %v", got, err)
	}
}
