package media

import (
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"
)

func TestTargetSize(t *testing.T) {
	cases := []struct{ w, h, max, tw, th int }{
		{1920, 1080, 256, 256, 144},
		{1080, 1920, 256, 144, 256},
		{300, 300, 256, 256, 256},
		{1, 1000, 256, 1, 256},
		{640, 360, 256, 256, 144},
	}
	for _, c := range cases {
		tw, th := TargetSize(c.w, c.h, c.max)
		if tw != c.tw || th != c.th {
			t.Errorf("TargetSize(%d,%d,%d) = %dx%d, want %dx%d", c.w, c.h, c.max, tw, th, c.tw, c.th)
		}
	}
}

func TestHumanSize(t *testing.T) {
	if got := HumanSize(512); got != "512 B" {
		t.Errorf("got %q", got)
	}
	if got := HumanSize(1536); got != "1.5 KiB" {
		t.Errorf("got %q", got)
	}
	if got := HumanSize(5 * 1024 * 1024 * 1024); got != "5.0 GiB" {
		t.Errorf("got %q", got)
	}
}

func TestFrameSamplerFitsAspect(t *testing.T) {
	// 4x2 frame: left half red, right half blue.
	fr := &Frame{W: 4, H: 2, RGB: make([]byte, 4*2*3)}
	for y := 0; y < 2; y++ {
		for x := 0; x < 4; x++ {
			o := (y*4 + x) * 3
			if x < 2 {
				fr.RGB[o] = 255
			} else {
				fr.RGB[o+2] = 255
			}
		}
	}
	s := fr.Sampler(0)
	if s == nil {
		t.Fatal("nil sampler")
	}
	// The frame (2:1) fits in a square as a 1x0.5 band centred vertically.
	if _, _, _, ok := s(0.5, 0.05); ok {
		t.Errorf("top letterbox should not be ok")
	}
	if _, _, _, ok := s(0.5, 0.95); ok {
		t.Errorf("bottom letterbox should not be ok")
	}
	r, g, b, ok := s(0.25, 0.5)
	if !ok || math.Abs(r-1) > 0.05 || g != 0 || b != 0 {
		t.Errorf("left sample = %v,%v,%v ok=%v; want red", r, g, b, ok)
	}
	r, g, b, ok = s(0.75, 0.5)
	if !ok || math.Abs(b-1) > 0.05 || r != 0 || g != 0 {
		t.Errorf("right sample = %v,%v,%v ok=%v; want blue", r, g, b, ok)
	}
	// Inset keeps the edges of the face clear for the HoloCube frame.
	si := fr.Sampler(0.1)
	if _, _, _, ok := si(0.02, 0.5); ok {
		t.Errorf("inset should leave margin clear")
	}
}

func TestDecodeImageFallbackAndFFmpeg(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "sample.png")
	img := image.NewRGBA(image.Rect(0, 0, 32, 16))
	for y := 0; y < 16; y++ {
		for x := 0; x < 32; x++ {
			img.Set(x, y, color.RGBA{R: 255, G: uint8(x * 8), B: 40, A: 255})
		}
	}
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
	f.Close()

	meta, err := Probe(path)
	if err != nil {
		t.Fatalf("probe failed: %v", err)
	}
	if meta.IsVideo || meta.Width != 32 || meta.Height != 16 {
		t.Fatalf("unexpected meta: %+v", meta)
	}
	if meta.HasFFmpeg {
		fr, err := DecodeImage(meta)
		if err != nil {
			t.Fatalf("ffmpeg decode failed: %v", err)
		}
		if fr.W != 256 || fr.H != 128 || len(fr.RGB) != 256*128*3 {
			t.Fatalf("unexpected frame %dx%d len=%d", fr.W, fr.H, len(fr.RGB))
		}
	}
	fr, err := decodeImageFallback(path)
	if err != nil {
		t.Fatalf("fallback decode failed: %v", err)
	}
	if fr.W != 256 || fr.H != 128 {
		t.Fatalf("unexpected fallback size %dx%d", fr.W, fr.H)
	}
	if fr.RGB[0] != 255 {
		t.Errorf("red channel lost: %d", fr.RGB[0])
	}
}

func TestProbeErrors(t *testing.T) {
	if _, err := Probe("/definitely/not/here.png"); err == nil {
		t.Errorf("expected error for missing file")
	}
	dir := t.TempDir()
	if _, err := Probe(dir); err == nil {
		t.Errorf("expected error for directory")
	}
	empty := filepath.Join(dir, "empty.png")
	_ = os.WriteFile(empty, nil, 0o644)
	if _, err := Probe(empty); err == nil {
		t.Errorf("expected error for empty file")
	}
	junk := filepath.Join(dir, "junk.png")
	_ = os.WriteFile(junk, []byte("not an image"), 0o644)
	if _, err := Probe(junk); err == nil {
		t.Errorf("expected error for junk file")
	}
}
