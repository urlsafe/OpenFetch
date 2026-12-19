// Package logo3d renders OpenFetch's animated 3D artwork entirely in software
// using signed distance fields. It outputs one RGB colour per half-block pixel.
package logo3d

import (
	"math"

	"openfetch/internal/render"
	"openfetch/internal/theme"
)

// MediaSampler returns the colour of the media texture at normalised face
// coordinates (u,v), with (0,0) at the top-left. ok=false means the sample is
// outside the media (letterbox / empty glass).
type MediaSampler func(u, v float64) (r, g, b float64, ok bool)

// Options controls a single rendered frame.
type Options struct {
	Mode      string // "openfetch", "arch" or "cube"
	Time      float64
	Scale     float64
	Fade      float64
	Particles bool
	Sampler   MediaSampler
}

type dust struct {
	x, y, vx, vy float64
	base, phase  float64
	speed        float64
	color        int
	big          bool
}

type orbiter struct {
	ring     int
	offset   float64
	speed    float64
	colorIdx int
}

// Renderer holds reusable buffers for one 3D viewport.
type Renderer struct {
	W, H  int
	Th    theme.Theme
	pix   []render.Color
	depth []float64
	dusts []dust
	orbs  []orbiter

	// per-frame state
	opt      Options
	t        float64
	k        float64
	focal    float64
	modeCube bool
	modeArch bool
	cy, sy   float64
	ct, st   float64
	bob      float64
}

// New creates a renderer; call Resize before Render.
func New(th theme.Theme, w, h int) *Renderer {
	r := &Renderer{Th: th}
	r.initParticles()
	r.Resize(w, h)
	return r
}

// Resize reallocates the pixel and depth buffers. Minimum size is 8x8.
func (r *Renderer) Resize(w, h int) {
	if w < 8 {
		w = 8
	}
	if h < 8 {
		h = 8
	}
	if w == r.W && h == r.H && r.pix != nil {
		return
	}
	r.W, r.H = w, h
	r.pix = make([]render.Color, w*h)
	r.depth = make([]float64, w*h)
}

// Pixels returns the most recently rendered frame (row-major, W*H).
func (r *Renderer) Pixels() []render.Color { return r.pix }

func (r *Renderer) initParticles() {
	state := uint32(0x1234abcd)
	rnd := func() float64 {
		state ^= state << 13
		state ^= state >> 17
		state ^= state << 5
		return float64(state%100000) / 100000.0
	}
	r.dusts = nil
	for i := 0; i < 58; i++ {
		d := dust{
			x: rnd(), y: rnd(),
			vx:    (rnd() - 0.5) * 0.008,
			vy:    -(0.002 + rnd()*0.007),
			base:  0.18 + rnd()*0.42,
			phase: rnd() * 6.2831853,
			speed: 0.5 + rnd()*1.9,
			color: int(rnd() * 3),
		}
		if rnd() < 0.17 {
			d.base = 0.72 + rnd()*0.28
			d.big = true
		}
		r.dusts = append(r.dusts, d)
	}
	r.orbs = nil
	for i := 0; i < 9; i++ {
		r.orbs = append(r.orbs, orbiter{
			ring:     i % 2,
			offset:   rnd() * 6.2831853,
			speed:    0.45 + rnd()*0.75,
			colorIdx: i % 3,
		})
	}
}

// Render draws one frame and returns the pixel slice (W*H).
func (r *Renderer) Render(opt Options) []render.Color {
	if r.pix == nil {
		r.Resize(64, 64)
	}
	if opt.Fade <= 0 {
		opt.Fade = 1
	}
	if opt.Fade > 1 {
		opt.Fade = 1
	}
	if opt.Scale <= 0 {
		opt.Scale = 1
	}
	r.opt = opt
	r.t = opt.Time
	r.modeCube = opt.Mode == "cube"
	r.modeArch = opt.Mode == "arch"
	m := r.W
	if r.H < m {
		m = r.H
	}
	r.k = 0.345 * float64(m) * opt.Scale
	if r.modeCube {
		r.k *= 1.06
	}
	r.focal = 4.2

	// Object pose.
	var yaw, tilt float64
	if r.modeCube {
		yaw = 0.42 + r.t*0.62
		tilt = 0.30 + 0.07*math.Sin(r.t*0.8)
		r.bob = 0.055 * math.Sin(r.t*1.15)
	} else {
		yaw = -0.35 + r.t*0.68
		tilt = 0.17 + 0.07*math.Sin(r.t*0.63)
		r.bob = 0.05 * math.Sin(r.t*1.25)
	}
	r.cy, r.sy = math.Cos(yaw), math.Sin(yaw)
	r.ct, r.st = math.Cos(tilt), math.Sin(tilt)

	r.drawBackground()
	if opt.Particles {
		r.drawDust()
	}
	r.drawObject()
	r.drawRings()
	if opt.Fade < 1 {
		bg := r.Th.Bg
		for i := range r.pix {
			r.pix[i] = render.Mix(bg, r.pix[i], opt.Fade)
		}
	}
	return r.pix
}

func (r *Renderer) drawBackground() {
	th := r.Th
	W, H := r.W, r.H
	hw, hh := float64(W)*0.5, float64(H)*0.5
	top := render.Mix(th.Panel, th.Bg, 0.25)
	bot := render.Mix(th.Bg, th.BgAlt, 0.6)
	for py := 0; py < H; py++ {
		v := float64(py) / float64(H-1)
		base := render.Mix(top, bot, v)
		dy := (float64(py) + 0.5 - hh) / (float64(H) * 0.62)
		dy2 := dy * dy
		row := py * W
		for px := 0; px < W; px++ {
			dx := (float64(px) + 0.5 - hw) / (float64(W) * 0.62)
			rad := dx*dx + dy2
			c := base
			if rad < 5.0 {
				g := math.Exp(-rad * 2.35)
				c = c.Add(th.Glow, 0.13*g)
				c = c.Add(th.Glow2, 0.06*math.Exp(-rad*4.2))
			}
			vig := 1 - 0.16*clampF(rad*0.42, 0, 1)
			if vig < 1 {
				c = c.Scale(vig)
			}
			// Light dithering keeps the radial gradient smooth in 24-bit colour.
			n := float64((px*7+py*13)%5-2) * 0.45
			r.pix[row+px] = render.Color{
				R: addNoise(c.R, n), G: addNoise(c.G, n), B: addNoise(c.B, n),
			}
			r.depth[row+px] = -1e9
		}
	}
}

func addNoise(v uint8, n float64) uint8 {
	f := float64(v) + n
	if f < 0 {
		return 0
	}
	if f > 255 {
		return 255
	}
	return uint8(f + 0.5)
}

func mod1(x float64) float64 {
	x -= math.Floor(x)
	return x
}

func (r *Renderer) drawDust() {
	W, H := r.W, r.H
	th := r.Th
	t := r.t
	for _, d := range r.dusts {
		x := mod1(d.x+d.vx*t) * float64(W)
		y := mod1(d.y+d.vy*t) * float64(H)
		px, py := int(x), int(y)
		if px < 0 || py < 0 || px >= W || py >= H {
			continue
		}
		tw := 0.5 + 0.5*math.Sin(t*d.speed+d.phase)
		a := d.base * (0.25 + 0.75*tw*tw) * 0.8
		var c render.Color
		switch d.color {
		case 0:
			c = render.Mix(th.Text, render.Color{R: 255, G: 255, B: 255}, 0.4)
		case 1:
			c = render.Mix(th.Accent, render.Color{R: 255, G: 255, B: 255}, 0.25)
		default:
			c = render.Mix(th.Accent3, render.Color{R: 255, G: 255, B: 255}, 0.15)
		}
		idx := py*W + px
		r.pix[idx] = r.pix[idx].Add(c, a)
		if d.big {
			for _, off := range [4][2]int{{-1, 0}, {1, 0}, {0, -1}, {0, 1}} {
				nx, ny := px+off[0], py+off[1]
				if nx >= 0 && ny >= 0 && nx < W && ny < H {
					r.pix[ny*W+nx] = r.pix[ny*W+nx].Add(c, a*0.28)
				}
			}
		}
	}
}

func (r *Renderer) drawObject() {
	W, H := r.W, r.H
	focal := r.focal
	k := r.k
	maxSteps := 64
	bound := 1.62
	if r.modeArch {
		bound = 1.38
		maxSteps = 56
	}
	if r.modeCube {
		bound = 1.32
		maxSteps = 42
	}
	eps := 0.0012
	center := vec3{0, r.bob, 0}

	for py := 0; py < H; py++ {
		ny := -(float64(py) + 0.5 - float64(H)*0.5) / k
		row := py * W
		for px := 0; px < W; px++ {
			nx := (float64(px) + 0.5 - float64(W)*0.5) / k
			rd := normalize(vec3{nx, ny, -focal})
			ro := vec3{0, 0, focal}

			// Bounding sphere early-out.
			oc := ro.sub(center)
			b := dot(oc, rd)
			cc := dot(oc, oc) - bound*bound
			disc := b*b - cc
			if disc < 0 {
				continue
			}
			sq := math.Sqrt(disc)
			t0, t1 := -b-sq, -b+sq
			if t1 < 0.1 {
				continue
			}
			if t0 < 0.1 {
				t0 = 0.1
			}
			t := t0
			hit := false
			minD := 1e9
			for i := 0; i < maxSteps; i++ {
				p := vec3{ro.x + rd.x*t, ro.y + rd.y*t, ro.z + rd.z*t}
				d := r.mapWorld(p)
				if d < minD {
					minD = d
				}
				if d < eps {
					hit = true
					break
				}
				t += d
				if t > t1 {
					break
				}
			}
			idx := row + px
			if hit {
				p := vec3{ro.x + rd.x*t, ro.y + rd.y*t, ro.z + rd.z*t}
				var c render.Color
				if r.modeCube {
					c = r.shadeCube(p, rd)
				} else {
					c = r.shadeLogo(p, rd)
				}
				r.pix[idx] = c
				r.depth[idx] = p.z
				continue
			}
			// Soft neon halo around the silhouette.
			if minD < 0.42 {
				g := math.Exp(-minD * 13.5)
				if g > 0.003 {
					gt := clampF(0.5*(float64(px)/float64(W))+0.5*(1-float64(py)/float64(H))+0.25*math.Sin(r.t*0.35), 0, 1)
					gc := render.Mix(r.Th.Glow, r.Th.Glow2, gt)
					r.pix[idx] = r.pix[idx].Add(gc, 0.52*g)
				}
			}
		}
	}
}

// ringSpec returns the orbital parameters for ring 0 or 1.
func (r *Renderer) ringSpec(ring int) (R, tiltX, tiltZ, spinY, phase float64, col render.Color) {
	if ring == 0 {
		R, tiltX, tiltZ = 1.02, 1.08, 0.30
		if r.modeCube {
			R = 0.90
		}
		spinY = 0.35 + r.t*0.22
		phase = 0
		col = render.Mix(r.Th.Accent, render.Color{R: 255, G: 255, B: 255}, 0.18)
	} else {
		R, tiltX, tiltZ = 1.16, 1.22, -0.42
		if r.modeCube {
			R = 1.04
		}
		spinY = 0.9 - r.t*0.16
		phase = 2.1
		col = render.Mix(r.Th.Accent3, render.Color{R: 255, G: 255, B: 255}, 0.12)
	}
	return
}

func ringPoint(radius, theta, tiltX, tiltZ, spinY, bob float64) vec3 {
	x := radius * math.Cos(theta)
	y := radius * math.Sin(theta)
	z := 0.0
	cx, sx := math.Cos(tiltX), math.Sin(tiltX)
	y, z = y*cx-z*sx, y*sx+z*cx
	cz, sz := math.Cos(tiltZ), math.Sin(tiltZ)
	x, y = x*cz-y*sz, x*sz+y*cz
	cy, sy := math.Cos(spinY), math.Sin(spinY)
	x, z = x*cy+z*sy, -x*sy+z*cy
	y += bob
	return vec3{x, y, z}
}

func (r *Renderer) project(p vec3) (float64, float64, bool) {
	den := r.focal - p.z
	if den < 0.2 {
		return 0, 0, false
	}
	sc := r.k * r.focal / den
	return float64(r.W)*0.5 + p.x*sc, float64(r.H)*0.5 - p.y*sc, true
}

func (r *Renderer) addPixel(px, py int, z float64, c render.Color, alpha float64) {
	if px < 0 || py < 0 || px >= r.W || py >= r.H {
		return
	}
	idx := py*r.W + px
	if z <= r.depth[idx]+0.004 {
		return
	}
	if r.depth[idx] > -1e8 {
		// Passing in front of the object: keep the line subtle so it never
		// obscures the logo or media.
		alpha *= 0.58
	}
	r.pix[idx] = r.pix[idx].Add(c, alpha)
}

func (r *Renderer) drawRings() {
	W, H := r.W, r.H
	t := r.t
	for ring := 0; ring < 2; ring++ {
		R, tiltX, tiltZ, spinY, phase, col := r.ringSpec(ring)
		samples := int(R * 2 * math.Pi * r.k * 1.45)
		if samples < 140 {
			samples = 140
		}
		if samples > 520 {
			samples = 520
		}
		for i := 0; i < samples; i++ {
			theta := 2 * math.Pi * float64(i) / float64(samples)
			p := ringPoint(R, theta, tiltX, tiltZ, spinY, r.bob)
			sx, sy, ok := r.project(p)
			if !ok {
				continue
			}
			px, py := int(math.Floor(sx+0.5)), int(math.Floor(sy+0.5))
			if px < -1 || py < -1 || px > W || py > H {
				continue
			}
			tw := 0.5 + 0.5*math.Sin(theta-t*1.35+phase)
			front := clampF(0.55+0.45*(p.z+0.6), 0.45, 1.05)
			a := (0.14 + 0.46*tw*tw) * front
			r.addPixel(px, py, p.z, col, a*0.62)
			// Soft glow around the path.
			r.addPixel(px-1, py, p.z, col, a*0.16)
			r.addPixel(px+1, py, p.z, col, a*0.16)
			r.addPixel(px, py-1, p.z, col, a*0.16)
			r.addPixel(px, py+1, p.z, col, a*0.16)
		}
	}

	// Bright particles travelling along both rings.
	white := render.Color{R: 255, G: 255, B: 255}
	for _, o := range r.orbs {
		R, tiltX, tiltZ, spinY, _, col := r.ringSpec(o.ring)
		theta := t*o.speed + o.offset
		p := ringPoint(R, theta, tiltX, tiltZ, spinY, r.bob)
		sx, sy, ok := r.project(p)
		if !ok {
			continue
		}
		px, py := int(math.Floor(sx+0.5)), int(math.Floor(sy+0.5))
		c := render.Mix(col, white, 0.55)
		a := 0.85 + 0.15*math.Sin(t*3+o.offset)
		r.addPixel(px, py, p.z, c, a)
		r.addPixel(px-1, py, p.z, c, a*0.42)
		r.addPixel(px+1, py, p.z, c, a*0.42)
		r.addPixel(px, py-1, p.z, c, a*0.42)
		r.addPixel(px, py+1, p.z, c, a*0.42)
	}
}

// toObj transforms a world-space point into the object's local frame.
func (r *Renderer) toObj(p vec3) vec3 {
	dx := p.x
	dy := p.y - r.bob
	dz := p.z
	x1 := dx*r.cy - dz*r.sy
	z1 := dx*r.sy + dz*r.cy
	y2 := dy*r.ct + z1*r.st
	z2 := -dy*r.st + z1*r.ct
	return vec3{x1, y2, z2}
}

// mapWorld evaluates the signed distance to the current object in world space.
func (r *Renderer) mapWorld(p vec3) float64 {
	q := r.toObj(p)
	if r.modeCube {
		return sdRoundBox3(q.x, q.y, q.z, 0.70, 0.70, 0.70, 0.075)
	}
	if r.modeArch {
		return sdArch(q)
	}
	return sdOF(q)
}
