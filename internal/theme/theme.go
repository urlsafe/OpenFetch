// Package theme contains the colour palettes used by OpenFetch.
package theme

import "openfetch/internal/render"

// Theme describes every colour the interface needs.
type Theme struct {
	Key      string
	Name     string
	Bg       render.Color
	BgAlt    render.Color
	Panel    render.Color
	PanelHi  render.Color
	Field    render.Color
	Border   render.Color
	BorderHi render.Color
	Text     render.Color
	Dim      render.Color
	Muted    render.Color
	Accent   render.Color
	Accent2  render.Color
	Accent3  render.Color
	Good     render.Color
	Warn     render.Color
	Bad      render.Color
	Logo     [5]render.Color
	Glow     render.Color
	Glow2    render.Color
	Track    render.Color
}

func rgb(hex uint32) render.Color {
	return render.Color{R: uint8(hex >> 16), G: uint8(hex >> 8), B: uint8(hex)}
}

var themes = []Theme{
	{
		Key: "aurora", Name: "Aurora",
		Bg: rgb(0x060912), BgAlt: rgb(0x080d19), Panel: rgb(0x0b1222), PanelHi: rgb(0x111b31), Field: rgb(0x0e172a),
		Border: rgb(0x1b2a46), BorderHi: rgb(0x2c426b),
		Text: rgb(0xe8eef9), Dim: rgb(0x94a6c6), Muted: rgb(0x5c7094),
		Accent: rgb(0x3ee8ff), Accent2: rgb(0x8f7dff), Accent3: rgb(0xff6fd8),
		Good: rgb(0x4be39a), Warn: rgb(0xffc857), Bad: rgb(0xff6b81),
		Logo: [5]render.Color{rgb(0x1de5ff), rgb(0x3f9bff), rgb(0x7c6bff), rgb(0xc05cff), rgb(0xff5fcf)},
		Glow: rgb(0x4f7dff), Glow2: rgb(0xff4fc8), Track: rgb(0x1a2740),
	},
	{
		Key: "sunset", Name: "Sunset",
		Bg: rgb(0x100911), BgAlt: rgb(0x140b15), Panel: rgb(0x1a0f1b), PanelHi: rgb(0x251522), Field: rgb(0x1f1220),
		Border: rgb(0x3d2336), BorderHi: rgb(0x5e344b),
		Text: rgb(0xfdeee6), Dim: rgb(0xd0a99f), Muted: rgb(0x946c75),
		Accent: rgb(0xffb454), Accent2: rgb(0xff7d6b), Accent3: rgb(0xff5b9e),
		Good: rgb(0x8ee08a), Warn: rgb(0xffd166), Bad: rgb(0xff5d73),
		Logo: [5]render.Color{rgb(0xffe08a), rgb(0xffb454), rgb(0xff7a59), rgb(0xff4d7d), rgb(0xb84dff)},
		Glow: rgb(0xff6b4a), Glow2: rgb(0xc44dff), Track: rgb(0x38202f),
	},
	{
		Key: "ocean", Name: "Ocean",
		Bg: rgb(0x030d16), BgAlt: rgb(0x04111c), Panel: rgb(0x071a2a), PanelHi: rgb(0x0c263b), Field: rgb(0x092033),
		Border: rgb(0x123650), BorderHi: rgb(0x1e5478),
		Text: rgb(0xe3f3fc), Dim: rgb(0x8bb2c9), Muted: rgb(0x567f9a),
		Accent: rgb(0x35e0d0), Accent2: rgb(0x3ab8ff), Accent3: rgb(0x7d8cff),
		Good: rgb(0x4fe0a0), Warn: rgb(0xffd166), Bad: rgb(0xff6b81),
		Logo: [5]render.Color{rgb(0x5cffd6), rgb(0x2fe0e0), rgb(0x2fa8ff), rgb(0x5568ff), rgb(0x9a5cff)},
		Glow: rgb(0x1fb6ff), Glow2: rgb(0x6a5cff), Track: rgb(0x0f2c42),
	},
	{
		Key: "matrix", Name: "Matrix",
		Bg: rgb(0x020a06), BgAlt: rgb(0x030d08), Panel: rgb(0x06150d), PanelHi: rgb(0x0a2216), Field: rgb(0x071b11),
		Border: rgb(0x123a25), BorderHi: rgb(0x1e5a3a),
		Text: rgb(0xdcfce8), Dim: rgb(0x85b99a), Muted: rgb(0x4f8066),
		Accent: rgb(0x42ff92), Accent2: rgb(0x16d979), Accent3: rgb(0xc4ff5a),
		Good: rgb(0x54f29a), Warn: rgb(0xf5e663), Bad: rgb(0xff6b6b),
		Logo: [5]render.Color{rgb(0xc9ff66), rgb(0x6dff7c), rgb(0x2aff9a), rgb(0x12d6a0), rgb(0x5affd0)},
		Glow: rgb(0x22ff88), Glow2: rgb(0xb8ff4d), Track: rgb(0x0e2e1d),
	},
	{
		Key: "violet", Name: "Violet",
		Bg: rgb(0x0a0715), BgAlt: rgb(0x0d0a1b), Panel: rgb(0x130e26), PanelHi: rgb(0x1c1536), Field: rgb(0x17112e),
		Border: rgb(0x2e2354), BorderHi: rgb(0x473679),
		Text: rgb(0xeee9ff), Dim: rgb(0xac9fd0), Muted: rgb(0x776a9d),
		Accent: rgb(0xc59bff), Accent2: rgb(0xf07dff), Accent3: rgb(0x66b6ff),
		Good: rgb(0x66e6a8), Warn: rgb(0xffd166), Bad: rgb(0xff6b8a),
		Logo: [5]render.Color{rgb(0x7ad7ff), rgb(0x8f8cff), rgb(0xbd78ff), rgb(0xef6df2), rgb(0xff7bb8)},
		Glow: rgb(0x9a6bff), Glow2: rgb(0xff5fd2), Track: rgb(0x281e48),
	},
	{
		Key: "mono", Name: "Mono",
		Bg: rgb(0x09090b), BgAlt: rgb(0x0c0c0f), Panel: rgb(0x121215), PanelHi: rgb(0x1b1b20), Field: rgb(0x16161a),
		Border: rgb(0x2c2c34), BorderHi: rgb(0x474752),
		Text: rgb(0xf2f2f4), Dim: rgb(0xa9a9b4), Muted: rgb(0x74747f),
		Accent: rgb(0xf4f4f5), Accent2: rgb(0xb9b9c4), Accent3: rgb(0x8f8f9c),
		Good: rgb(0xd8d8de), Warn: rgb(0xbdbdc7), Bad: rgb(0xffffff),
		Logo: [5]render.Color{rgb(0xffffff), rgb(0xd4d4dc), rgb(0xb0b0bc), rgb(0x90909e), rgb(0xf0f0f4)},
		Glow: rgb(0xc8c8d4), Glow2: rgb(0x8f8f9e), Track: rgb(0x27272e),
	},
}

// All returns every built-in theme in display order.
func All() []Theme { return themes }

// Get finds a theme by key (case-insensitive matching is done by the caller).
func Get(key string) (Theme, bool) {
	for _, t := range themes {
		if t.Key == key {
			return t, true
		}
	}
	return Theme{}, false
}

// Index returns the index of a theme key, or 0 when unknown.
func Index(key string) int {
	for i, t := range themes {
		if t.Key == key {
			return i
		}
	}
	return 0
}
