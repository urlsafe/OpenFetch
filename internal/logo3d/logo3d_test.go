package logo3d

import (
	"math"
	"testing"

	"openfetch/internal/render"
	"openfetch/internal/theme"
)

func TestSDFPrimitives(t *testing.T) {
	// A circle SDF: inside negative, outside positive.
	if d := sdRoundBox2(0, 0, 0, 0, 1, 1, 0.1); d >= 0 {
		t.Errorf("centre of box should be inside, got %v", d)
	}
	if d := sdRoundBox2(3, 0, 0, 0, 1, 1, 0.1); d <= 0 {
		t.Errorf("far point should be outside, got %v", d)
	}
	if d := sdOF(vec3{0.06, 0, 0}); d >= 0 {
		t.Errorf("point on the O ring centreline should be inside, got %v", d)
	}
	if d := sdOF(vec3{0.54, 0, 0}); d >= 0 {
		t.Errorf("point on the F stem should be inside, got %v", d)
	}
	if d := sdOF(vec3{5, 5, 5}); d <= 1 {
		t.Errorf("far point should be outside, got %v", d)
	}
	if d := sdArch(vec3{0, -0.3, 0}); d >= 0 {
		t.Errorf("arch body should be inside, got %v", d)
	}
	if d := sdArch(vec3{0, -1.0, 0}); d <= 0 {
		t.Errorf("arch cutout centre should be outside, got %v", d)
	}
}

func TestRenderModesProducePixels(t *testing.T) {
	th, _ := theme.Get("aurora")
	for _, mode := range []string{"openfetch", "arch", "cube"} {
		r := New(th, 64, 72)
		pix := r.Render(Options{Mode: mode, Time: 1.0, Scale: 1, Fade: 1, Particles: true})
		if len(pix) != 64*72 {
			t.Fatalf("%s: wrong pixel count %d", mode, len(pix))
		}
		// Count pixels that are noticeably brighter than the dark background.
		bright := 0
		for _, c := range pix {
			if int(c.R)+int(c.G)+int(c.B) > 240 {
				bright++
			}
		}
		if bright < 80 {
			t.Errorf("%s: expected a visible object, only %d bright pixels", mode, bright)
		}
		// No pixel should contain NaN-derived zeros inside the object region:
		// the centre of the frame must not be pure background black.
		c := pix[(36)*64+32]
		if c.R == 0 && c.G == 0 && c.B == 0 {
			t.Errorf("%s: centre pixel is empty", mode)
		}
	}
}

func TestCubeSamplerAndDeterminism(t *testing.T) {
	th, _ := theme.Get("sunset")
	r1 := New(th, 48, 48)
	r2 := New(th, 48, 48)
	sampler := func(u, v float64) (float64, float64, float64, bool) {
		if u < 0.1 || u > 0.9 || v < 0.1 || v > 0.9 {
			return 0, 0, 0, false
		}
		return u, v, 0.5, true
	}
	full := r1.Render(Options{Mode: "cube", Time: 2.0, Scale: 1, Fade: 1, Particles: true, Sampler: sampler})
	p1 := append([]render.Color(nil), full...)
	p2 := r2.Render(Options{Mode: "cube", Time: 2.0, Scale: 1, Fade: 1, Particles: true, Sampler: sampler})
	for i := range p1 {
		if p1[i] != p2[i] {
			t.Fatalf("rendering is not deterministic at pixel %d: %+v vs %+v", i, p1[i], p2[i])
		}
	}
	// Fade=0.5 should mix the rendered frame toward the background.
	pHalf := r1.Render(Options{Mode: "cube", Time: 2.0, Scale: 1, Fade: 0.5, Particles: true, Sampler: sampler})
	if pHalf[24*48+24] == p1[24*48+24] {
		t.Errorf("fade had no effect")
	}
}

func TestResizeAndBounds(t *testing.T) {
	th, _ := theme.Get("matrix")
	r := New(th, 40, 40)
	r.Resize(4, 4) // below minimum, clamped
	if r.W < 8 || r.H < 8 {
		t.Fatalf("Resize should clamp to 8x8, got %dx%d", r.W, r.H)
	}
	pix := r.Render(Options{Mode: "openfetch", Time: 0.2, Scale: 1, Fade: 1})
	if len(pix) != r.W*r.H {
		t.Fatalf("pixel buffer size mismatch")
	}
	for i, c := range pix {
		if math.IsNaN(float64(c.R)) {
			t.Fatalf("NaN pixel %d", i)
		}
	}
}

func BenchmarkOpenFetchLogo(b *testing.B) {
	th, _ := theme.Get("aurora")
	r := New(th, 67, 72)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		r.Render(Options{Mode: "openfetch", Time: float64(i) / 30, Scale: 1, Fade: 1, Particles: true})
	}
}

func BenchmarkHoloCube(b *testing.B) {
	th, _ := theme.Get("aurora")
	r := New(th, 67, 72)
	sampler := func(u, v float64) (float64, float64, float64, bool) { return u, v, 0.5, true }
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		r.Render(Options{Mode: "cube", Time: float64(i) / 30, Scale: 1, Fade: 1, Particles: true, Sampler: sampler})
	}
}

var _ = render.Color{}
