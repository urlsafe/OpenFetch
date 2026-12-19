package app

import (
	"math"

	"openfetch/internal/logo3d"
	"openfetch/internal/media"
	"openfetch/internal/render"
	"openfetch/internal/theme"
)

type layout struct {
	W, H     int
	mx       int
	contentW int
	headerY  int
	dividerY int
	contentY int
	contentH int
	footerY  int
	zen      bool

	// Main dashboard regions.
	stacked bool
	leftX   int
	leftY   int
	leftW   int
	leftH   int
	rightX  int
	rightY  int
	rightW  int
	rightH  int

	// Focus (zen) mode geometry.
	zenX, zenY, zenW, zenH int
	zenFooterY             int
	mediaControlsY         int
	mediaHintsY            int
	mediaZen               bool
}

func (a *App) computeLayout(W, H int) layout {
	var L layout
	L.W, L.H = W, H
	mx := 2
	if W < 100 {
		mx = 1
	}
	contentW := W - 2*mx
	if contentW > 196 {
		contentW = 196
		mx = (W - contentW) / 2
	}
	if contentW < 20 {
		contentW = 20
	}
	L.mx, L.contentW = mx, contentW

	top := 1
	if H < 30 {
		top = 0
	}
	L.headerY = top
	L.dividerY = L.headerY + 1
	if H >= 28 {
		L.contentY = L.dividerY + 2
	} else {
		L.contentY = L.dividerY + 1
	}
	L.footerY = H - 2
	if H < 16 {
		L.footerY = H - 1
	}
	L.contentH = L.footerY - L.contentY
	if L.contentH < 4 {
		L.contentH = 4
		L.contentY = maxInt(0, L.footerY-L.contentH)
	}

	if a.zen {
		L.zen = true
		zy := 1
		if H < 18 {
			zy = 0
		}
		L.zenY = zy
		L.zenFooterY = H - 1
		if a.view == viewMedia && a.ms != nil && !a.cube {
			L.mediaZen = true
			L.zenX = mx
			L.zenW = contentW
			L.zenH = H - 3 - zy
			if L.zenH < 4 {
				L.zenH = maxInt(4, H-zy)
				L.zenH = minInt(L.zenH, maxInt(4, H-zy-1))
			}
			L.mediaControlsY = zy + L.zenH
			L.mediaHintsY = L.mediaControlsY + 1
			if L.mediaControlsY >= H {
				L.mediaControlsY = H - 1
			}
			if L.mediaHintsY >= H {
				L.mediaHintsY = H - 1
			}
			L.zenFooterY = H - 1
			return L
		}
		// Stage focus: make the pixel canvas as close to square as possible.
		zh := H - 1 - zy
		if zh < 3 {
			zh = 3
		}
		interiorRows := zh - 2
		maxInteriorCols := contentW - 2
		if maxInteriorCols < 8 {
			maxInteriorCols = 8
		}
		interiorCols := 2 * interiorRows
		if interiorCols > maxInteriorCols {
			interiorCols = maxInteriorCols
		}
		if interiorCols < 8 {
			interiorCols = 8
		}
		zw := interiorCols + 2
		L.zenW, L.zenH = zw, zh
		L.zenX = (W - zw) / 2
		if L.zenX < 0 {
			L.zenX = 0
		}
		return L
	}

	L.stacked = contentW < 84
	if L.stacked {
		L.leftX, L.leftY, L.leftW = mx, L.contentY, contentW
		stageH := L.contentH * 42 / 100
		if stageH < 7 {
			stageH = 7
		}
		if stageH > L.contentH-4 {
			stageH = L.contentH - 4
		}
		if stageH < 4 {
			stageH = L.contentH
		}
		L.leftH = stageH
		L.rightX = mx
		L.rightY = L.contentY + stageH + 1
		L.rightW = contentW
		L.rightH = L.contentH - stageH - 1
		if L.rightH < 0 {
			L.rightH = 0
		}
		return L
	}

	gap := 2
	if contentW < 112 {
		gap = 1
	}
	leftW := int(math.Round(float64(contentW) * 0.42))
	if contentW < 112 {
		leftW = int(math.Round(float64(contentW) * 0.37))
	}
	if leftW > 86 {
		leftW = 86
	}
	if contentW >= 112 && leftW < 44 {
		leftW = 44
	}
	if contentW < 112 && leftW < 30 {
		leftW = 30
	}
	minRight := 58
	if contentW < 112 {
		minRight = 44
	}
	if contentW-leftW-gap < minRight {
		leftW = contentW - gap - minRight
	}
	if leftW < 24 {
		leftW = 24
	}
	rightW := contentW - leftW - gap
	if rightW < 10 {
		rightW = 10
	}
	L.leftX, L.leftY, L.leftW, L.leftH = mx, L.contentY, leftW, L.contentH
	L.rightX, L.rightY, L.rightW, L.rightH = mx+leftW+gap, L.contentY, rightW, L.contentH
	return L
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

// fitSize returns dimensions that fit srcW x srcH inside boxW x boxH while
// preserving aspect ratio.
func fitSize(srcW, srcH, boxW, boxH int) (int, int) {
	if srcW <= 0 || srcH <= 0 || boxW <= 0 || boxH <= 0 {
		return 0, 0
	}
	sw, sh := float64(srcW), float64(srcH)
	bw, bh := float64(boxW), float64(boxH)
	scale := math.Min(bw/sw, bh/sh)
	dw := int(math.Round(sw * scale))
	dh := int(math.Round(sh * scale))
	if dw < 1 {
		dw = 1
	}
	if dh < 1 {
		dh = 1
	}
	if dw > boxW {
		dw = boxW
	}
	if dh > boxH {
		dh = boxH
	}
	return dw, dh
}

// blitFrame draws fr scaled with bilinear filtering into the destination
// rectangle (dx,dy,dw,dh) of a pixel canvas. Out-of-bounds pixels are clipped.
func blitFrame(dst []render.Color, dstW, dstH int, fr *media.Frame, dx, dy, dw, dh int) {
	if fr == nil || fr.W <= 0 || fr.H <= 0 || dw <= 0 || dh <= 0 {
		return
	}
	sw, sh := fr.W, fr.H
	rgb := fr.RGB
	// Precompute horizontal sample positions and weights.
	x0s := make([]int, dw)
	x1s := make([]int, dw)
	wxs := make([]float64, dw)
	for x := 0; x < dw; x++ {
		sx := (float64(x)+0.5)*float64(sw)/float64(dw) - 0.5
		if sx < 0 {
			sx = 0
		}
		if sx > float64(sw-1) {
			sx = float64(sw - 1)
		}
		ix := int(math.Floor(sx))
		fx := sx - float64(ix)
		ix1 := ix + 1
		if ix1 >= sw {
			ix1 = sw - 1
		}
		x0s[x], x1s[x], wxs[x] = ix, ix1, fx
	}
	for y := 0; y < dh; y++ {
		py := dy + y
		if py < 0 || py >= dstH {
			continue
		}
		sy := (float64(y)+0.5)*float64(sh)/float64(dh) - 0.5
		if sy < 0 {
			sy = 0
		}
		if sy > float64(sh-1) {
			sy = float64(sh - 1)
		}
		iy := int(math.Floor(sy))
		fy := sy - float64(iy)
		iy1 := iy + 1
		if iy1 >= sh {
			iy1 = sh - 1
		}
		row0 := iy * sw * 3
		row1 := iy1 * sw * 3
		w00y := 1 - fy
		w01y := fy
		for x := 0; x < dw; x++ {
			px := dx + x
			if px < 0 || px >= dstW {
				continue
			}
			ix0, ix1, fx := x0s[x], x1s[x], wxs[x]
			a := row0 + ix0*3
			b := row0 + ix1*3
			c := row1 + ix0*3
			d := row1 + ix1*3
			w00 := (1 - fx) * w00y
			w10 := fx * w00y
			w01 := (1 - fx) * w01y
			w11 := fx * w01y
			cr := float64(rgb[a])*w00 + float64(rgb[b])*w10 + float64(rgb[c])*w01 + float64(rgb[d])*w11
			cg := float64(rgb[a+1])*w00 + float64(rgb[b+1])*w10 + float64(rgb[c+1])*w01 + float64(rgb[d+1])*w11
			cb := float64(rgb[a+2])*w00 + float64(rgb[b+2])*w10 + float64(rgb[c+2])*w01 + float64(rgb[d+2])*w11
			dst[py*dstW+px] = render.Color{R: clampU8(cr), G: clampU8(cg), B: clampU8(cb)}
		}
	}
}

func clampU8(v float64) uint8 {
	if v <= 0 {
		return 0
	}
	if v >= 255 {
		return 255
	}
	return uint8(v + 0.5)
}

// fillSceneBackdrop paints OpenFetch's signature deep-space gradient.
func fillSceneBackdrop(pix []render.Color, W, H int, th theme.Theme, t float64) {
	hw, hh := float64(W)*0.5, float64(H)*0.5
	top := render.Mix(th.Panel, th.Bg, 0.25)
	bot := render.Mix(th.Bg, th.BgAlt, 0.6)
	for y := 0; y < H; y++ {
		v := float64(y) / float64(maxInt(H-1, 1))
		base := render.Mix(top, bot, v)
		dy := (float64(y) + 0.5 - hh) / (float64(H) * 0.62)
		row := y * W
		for x := 0; x < W; x++ {
			dx := (float64(x) + 0.5 - hw) / (float64(W) * 0.62)
			rad := dx*dx + dy*dy
			c := base
			if rad < 5.0 {
				c = c.Add(th.Glow, 0.12*math.Exp(-rad*2.35))
				c = c.Add(th.Glow2, 0.05*math.Exp(-rad*4.2))
			}
			pix[row+x] = c
		}
	}
}

// renderCustomLogoPix renders a user-supplied image as the stage logo with a
// softly animated starfield backdrop.
func renderCustomLogoPix(pix []render.Color, W, H int, fr *media.Frame, th theme.Theme, t float64) {
	fillSceneBackdrop(pix, W, H, th, t)
	// A handful of twinkling stars to keep the stage alive.
	for i := 0; i < 34; i++ {
		h := uint32(i*2654435761 + 97)
		h ^= h << 13
		h ^= h >> 17
		h ^= h << 5
		nx := float64((h>>8)%10000) / 10000.0
		ny := float64((h>>3)%10000) / 10000.0
		phase := float64(i) * 0.77
		tw := 0.5 + 0.5*math.Sin(t*(0.6+float64(i%5)*0.23)+phase)
		px := int(nx * float64(W-1))
		py := int(ny * float64(H-1))
		col := render.Mix(th.Accent, th.Text, 0.5)
		if i%3 == 0 {
			col = th.Accent3
		}
		a := (0.15 + 0.55*tw*tw) * 0.65
		idx := py*W + px
		if idx >= 0 && idx < len(pix) {
			pix[idx] = pix[idx].Add(col, a)
		}
	}
	if fr == nil {
		return
	}
	mx := maxInt(1, W/14)
	my := maxInt(1, H/14)
	bw, bh := W-2*mx, H-2*my
	if bw < 1 || bh < 1 {
		return
	}
	dw, dh := fitSize(fr.W, fr.H, bw, bh)
	dx := (W - dw) / 2
	dy := (H - dh) / 2
	// Darken behind the image slightly so it sits on the backdrop.
	blitFrame(pix, W, H, fr, dx, dy, dw, dh)
}

// drawStageCard renders the 3D stage card (or custom image) at the given cell
// rectangle.
func (a *App) drawStageCard(b *render.Buffer, x, y, w, h int, forZen bool) {
	if w < 4 || h < 3 {
		return
	}
	ix, iy := x+1, y+1
	cols, rows := w-2, h-2
	pw, ph := cols, rows*2

	cube := a.cube && a.ms != nil
	logoKey := ""
	custom := false
	if !cube {
		logoKey = a.currentLogoKey()
		custom = logoKey == "custom"
	}

	// Titles.
	var left []render.Span
	var right []render.Span
	live := false
	pausedState := false
	if cube {
		left = []render.Span{
			render.Sp("3D HOLOCUBE", a.th.Accent, a.th.Bg, render.Bold),
			render.Sp(" · ", a.th.Muted, a.th.Bg, 0),
			render.Sp("Media Texture", a.th.Dim, a.th.Bg, 0),
		}
		if a.ms.Player != nil && a.ms.Player.Paused() {
			pausedState = true
		} else if a.paused {
			pausedState = true
		}
	} else if custom {
		left = []render.Span{
			render.Sp("CUSTOM LOGO", a.th.Accent, a.th.Bg, render.Bold),
			render.Sp(" · ", a.th.Muted, a.th.Bg, 0),
			render.Sp("Image", a.th.Dim, a.th.Bg, 0),
		}
	} else if logoKey == "arch" {
		left = []render.Span{
			render.Sp("3D LOGO", a.th.Accent, a.th.Bg, render.Bold),
			render.Sp(" · ", a.th.Muted, a.th.Bg, 0),
			render.Sp("Arch Emblem", a.th.Dim, a.th.Bg, 0),
		}
	} else {
		left = []render.Span{
			render.Sp("3D LOGO", a.th.Accent, a.th.Bg, render.Bold),
			render.Sp(" · ", a.th.Muted, a.th.Bg, 0),
			render.Sp("OpenFetch Monogram", a.th.Dim, a.th.Bg, 0),
		}
	}
	if !cube && a.paused {
		pausedState = true
	}
	if pausedState {
		right = []render.Span{render.Sp("❚❚ PAUSED", a.th.Warn, a.th.Bg, render.Bold)}
	} else {
		live = true
		fps := a.displayFPS()
		right = []render.Span{
			render.Sp("● LIVE", a.th.Good, a.th.Bg, render.Bold),
			render.Sp(" · ", a.th.Muted, a.th.Bg, 0),
			render.Sp(fps+" FPS", a.th.Dim, a.th.Bg, 0),
		}
		_ = cube
	}
	style := a.border
	render.DrawCardStyled(b, x, y, w, h, a.th.Panel, a.th.Bg, a.th.Border, left, right, style)

	// Scene pixels.
	a.scenePixW, a.scenePixH = pw, ph
	a.scene.Th = a.th
	introScale, introFade := 1.0, 1.0
	if a.introActive {
		ip := render.EaseOutCubic(a.introProgress())
		introScale = 0.84 + 0.16*ip
		introFade = 0.2 + 0.8*ip
	}
	var pix []render.Color
	if custom && !cube {
		if a.customLogoPix == nil || len(a.customLogoPix) != pw*ph {
			a.customLogoPix = make([]render.Color, pw*ph)
		}
		renderCustomLogoPix(a.customLogoPix, pw, ph, a.customLogo, a.th, a.simTime)
		pix = a.customLogoPix
		if a.introActive && introFade < 1 {
			for i := range pix {
				pix[i] = render.Mix(a.th.Bg, pix[i], introFade)
			}
		}
	} else {
		a.scene.Resize(pw, ph)
		var sampler logo3d.MediaSampler
		mode := logoKey
		if cube {
			mode = "cube"
			if fr := a.ms.Frame(); fr != nil {
				sampler = fr.Sampler(0.075)
			}
		}
		particles := !a.particlesOff()
		pix = a.scene.Render(logo3d.Options{
			Mode: mode, Time: a.simTime, Scale: introScale, Fade: introFade,
			Particles: particles, Sampler: sampler,
		})
	}
	render.DrawHalfBlocks(b, ix, iy, cols, rows, pix, pw)
	_ = live
	_ = forZen
}

func (a *App) particlesOff() bool { return !a.cfg.Particles }
