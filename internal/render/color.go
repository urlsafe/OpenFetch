package render

import "math"

// Color is a 24-bit RGB colour.
type Color struct {
	R, G, B uint8
}

// RGB builds a colour from components.
func RGB(r, g, b uint8) Color { return Color{R: r, G: g, B: b} }

// Hex parses a "#rrggbb" colour. Invalid input returns black.
func Hex(s string) Color {
	if len(s) > 0 && s[0] == '#' {
		s = s[1:]
	}
	if len(s) != 6 {
		return Color{}
	}
	var v uint32
	for i := 0; i < 6; i++ {
		v <<= 4
		switch c := s[i]; {
		case c >= '0' && c <= '9':
			v |= uint32(c - '0')
		case c >= 'a' && c <= 'f':
			v |= uint32(c-'a') + 10
		case c >= 'A' && c <= 'F':
			v |= uint32(c-'A') + 10
		default:
			return Color{}
		}
	}
	return Color{R: uint8(v >> 16), G: uint8(v >> 8), B: uint8(v)}
}

func clamp01(t float64) float64 {
	if t < 0 {
		return 0
	}
	if t > 1 {
		return 1
	}
	return t
}

// ClampByte converts a float to a clamped byte.
func ClampByte(v float64) uint8 { return clampByte(v) }

func clampByte(v float64) uint8 {
	if v <= 0 {
		return 0
	}
	if v >= 255 {
		return 255
	}
	return uint8(v + 0.5)
}

// Scale multiplies brightness by f.
func (c Color) Scale(f float64) Color {
	return Color{clampByte(float64(c.R) * f), clampByte(float64(c.G) * f), clampByte(float64(c.B) * f)}
}

// Mix linearly interpolates two colours (t=0 → a, t=1 → b).
func Mix(a, b Color, t float64) Color {
	t = clamp01(t)
	return Color{
		clampByte(float64(a.R) + (float64(b.R)-float64(a.R))*t),
		clampByte(float64(a.G) + (float64(b.G)-float64(a.G))*t),
		clampByte(float64(a.B) + (float64(b.B)-float64(a.B))*t),
	}
}

// Add adds b scaled by alpha with saturation.
func (c Color) Add(b Color, alpha float64) Color {
	if alpha <= 0 {
		return c
	}
	return Color{
		clampByte(float64(c.R) + float64(b.R)*alpha),
		clampByte(float64(c.G) + float64(b.G)*alpha),
		clampByte(float64(c.B) + float64(b.B)*alpha),
	}
}

// Gradient samples a multi-stop gradient at t in [0,1].
func Gradient(stops []Color, t float64) Color {
	if len(stops) == 0 {
		return Color{}
	}
	if len(stops) == 1 {
		return stops[0]
	}
	t = clamp01(t)
	pos := t * float64(len(stops)-1)
	i := int(pos)
	if i >= len(stops)-1 {
		return stops[len(stops)-1]
	}
	return Mix(stops[i], stops[i+1], pos-float64(i))
}

// Gradient3 samples a three-colour gradient.
func Gradient3(a, b, c Color, t float64) Color {
	return Gradient([]Color{a, b, c}, t)
}

// Fade mixes a foreground colour toward a background colour.
func Fade(fg, bg Color, alpha float64) Color { return Mix(bg, fg, alpha) }

// Luma returns perceived brightness in [0,1].
func (c Color) Luma() float64 {
	return (0.2126*float64(c.R) + 0.7152*float64(c.G) + 0.0722*float64(c.B)) / 255.0
}

// Tint blends a colour toward white by t.
func (c Color) Tint(t float64) Color { return Mix(c, Color{255, 255, 255}, t) }

// Shade blends a colour toward black by t.
func (c Color) Shade(t float64) Color { return Mix(c, Color{0, 0, 0}, t) }

// EaseOutCubic eases 0→1.
func EaseOutCubic(t float64) float64 {
	t = clamp01(t)
	u := 1 - t
	return 1 - u*u*u
}

// EaseInOut eases 0→1 smoothly.
func EaseInOut(t float64) float64 {
	t = clamp01(t)
	return t * t * (3 - 2*t)
}

// Smoothstep returns a smooth 0→1 ramp between e0 and e1.
func Smoothstep(e0, e1, x float64) float64 {
	if e0 == e1 {
		return 0
	}
	t := clamp01((x - e0) / (e1 - e0))
	return t * t * (3 - 2*t)
}

// Abs returns the absolute value of x.
func Abs(x float64) float64 { return math.Abs(x) }
