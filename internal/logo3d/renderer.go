// Package logo3d: software 3d logos (sdf ray marching)
package logo3d

import (
	"math"

	"openfetch/internal/render"
	"openfetch/internal/theme"
)

// MediaSampler: media texture sample at u,v
type MediaSampler func(u, v float64) (r, g, b float64, ok bool)

// frame options
type Options struct {
	Mode      string // openfetch, arch, debian, ubuntu, mint, fedora, manjaro, nixos, cube
	Time      float64
	Scale     float64
	Fade      float64
	Particles bool
	Sampler   MediaSampler
	SubX      float64 // horizontal sub-pixels per logical pixel (2 = quadrant canvas)
	YawExtra  float64 // extra rotation from mouse dragging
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

// renderer
type Renderer struct {
	W, H  int
	Th    theme.Theme
	pix   []render.Color
	depth []float64
	dusts []dust
	orbs  []orbiter

	opt      Options
	t        float64
	k        float64
	focal    float64
	subX     float64
	modeCube bool
	cy, sy   float64
	ct, st   float64
	bob      float64
	palette  []render.Color
	rimA     render.Color
	rimB     render.Color
	rimC     render.Color
}

// New
func New(th theme.Theme, w, h int) *Renderer {
	r := &Renderer{Th: th}
	r.initParticles()
	r.Resize(w, h)
	return r
}

// Resize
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

// Pixels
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

func (r *Renderer) setStyle() {
	th := r.Th
	r.palette = th.Logo[:]
	r.rimA, r.rimB, r.rimC = th.Accent, th.Accent3, th.Accent2
	if r.modeCube {
		return
	}
	switch r.opt.Mode {
	case "arch":
		r.palette = archStops
		r.rimA, r.rimB, r.rimC = render.RGB(0x55, 0xc9, 0xff), render.RGB(0x17, 0x93, 0xd1), render.RGB(0x8f, 0x7d, 0xff)
	case "debian":
		r.setBrand(debianStops)
	case "ubuntu":
		r.setBrand(ubuntuStops)
	case "mint":
		r.setBrand(mintStops)
	case "fedora":
		r.setBrand(fedoraStops)
	case "manjaro":
		r.setBrand(manjaroStops)
	case "nixos":
		r.setBrand(nixosStops)
	}
}

func (r *Renderer) setBrand(p []render.Color) {
	r.palette = p
	r.rimA, r.rimB, r.rimC = p[2], p[4], p[1]
}

func logoTraits(mode string) (bound float64, maxSteps int) {
	switch mode {
	case "cube":
		return 1.32, 42
	case "arch":
		return 1.38, 56
	case "debian":
		return 1.22, 72
	case "ubuntu":
		return 1.10, 48
	case "mint":
		return 1.30, 56
	case "fedora":
		return 1.18, 56
	case "manjaro":
		return 1.12, 48
	case "nixos":
		return 1.20, 56
	default:
		return 1.62, 64
	}
}

// Render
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
	if opt.SubX < 1 {
		opt.SubX = 1
	}
	r.opt = opt
	r.t = opt.Time
	r.modeCube = opt.Mode == "cube"
	r.subX = opt.SubX

	logicalW := float64(r.W) / r.subX
	logicalH := float64(r.H)
	m := logicalW
	if logicalH < m {
		m = logicalH
	}
	r.k = 0.345 * m * opt.Scale
	if r.modeCube {
		r.k *= 1.06
	}
	r.focal = 4.2

	// pose
	var yaw, tilt float64
	if r.modeCube {
		yaw = 0.42 + r.t*0.62 + opt.YawExtra
		tilt = 0.30 + 0.07*math.Sin(r.t*0.8)
		r.bob = 0.055 * math.Sin(r.t*1.15)
	} else {
		yaw = 0.15 + 0.68*math.Sin(r.t*0.78) + opt.YawExtra
		tilt = 0.17 + 0.07*math.Sin(r.t*0.63)
		r.bob = 0.05 * math.Sin(r.t*1.25)
	}
	r.cy, r.sy = math.Cos(yaw), math.Sin(yaw)
	r.ct, r.st = math.Cos(tilt), math.Sin(tilt)
	r.setStyle()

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

func (r *Renderer) drawBackground() {
	th := r.Th
	W, H := r.W, r.H
	logicalW := float64(W) / r.subX
	hw, hh := logicalW*0.5, float64(H)*0.5
	top := render.Mix(th.Panel, th.Bg, 0.25)
	bot := render.Mix(th.Bg, th.BgAlt, 0.6)
	for py := 0; py < H; py++ {
		v := float64(py) / float64(H-1)
		base := render.Mix(top, bot, v)
		dy := (float64(py) + 0.5 - hh) / (float64(H) * 0.62)
		dy2 := dy * dy
		row := py * W
		for px := 0; px < W; px++ {
			xl := (float64(px) + 0.5) / r.subX
			dx := (xl - hw) / (logicalW * 0.62)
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
			n := float64((px*7+py*13)%5-2) * 0.45
			r.pix[row+px] = render.Color{
				R: addNoise(c.R, n), G: addNoise(c.G, n), B: addNoise(c.B, n),
			}
			r.depth[row+px] = -1e9
		}
	}
}

// addDot
func (r *Renderer) addDot(lx, ly int, c render.Color, alpha float64) {
	if ly < 0 || ly >= r.H {
		return
	}
	steps := int(r.subX + 0.5)
	for dx := 0; dx < steps; dx++ {
		px := lx*steps + dx
		if px < 0 || px >= r.W {
			continue
		}
		idx := ly*r.W + px
		r.pix[idx] = r.pix[idx].Add(c, alpha)
	}
}

func (r *Renderer) drawDust() {
	W, H := r.W, r.H
	th := r.Th
	t := r.t
	logicalW := int(float64(W) / r.subX)
	for _, d := range r.dusts {
		x := mod1(d.x+d.vx*t) * float64(logicalW)
		y := mod1(d.y+d.vy*t) * float64(H)
		lx, ly := int(x), int(y)
		if lx < 0 || ly < 0 || lx >= logicalW || ly >= H {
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
		r.addDot(lx, ly, c, a)
		if d.big {
			for _, off := range [4][2]int{{-1, 0}, {1, 0}, {0, -1}, {0, 1}} {
				r.addDot(lx+off[0], ly+off[1], c, a*0.28)
			}
		}
	}
}

func (r *Renderer) drawObject() {
	W, H := r.W, r.H
	focal := r.focal
	k := r.k
	bound, maxSteps := logoTraits(r.opt.Mode)
	eps := 0.0012
	center := vec3{0, r.bob, 0}
	subX := r.subX
	halfW := float64(W) * 0.5
	halfH := float64(H) * 0.5
	denX := k * subX

	for py := 0; py < H; py++ {
		ny := -(float64(py) + 0.5 - halfH) / k
		row := py * W
		for px := 0; px < W; px++ {
			nx := (float64(px) + 0.5 - halfW) / denX
			rd := normalize(vec3{nx, ny, -focal})
			ro := vec3{0, 0, focal}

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
			if minD < 0.42 && !r.modeCube && (r.opt.Mode == "debian" || r.opt.Mode == "nixos") {

				minD *= 0.85
			}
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

// ringSpec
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

// project
func (r *Renderer) project(p vec3) (float64, float64, bool) {
	den := r.focal - p.z
	if den < 0.2 {
		return 0, 0, false
	}
	sc := r.k * r.focal / den
	logicalW := float64(r.W) / r.subX
	return logicalW*0.5 + p.x*sc, float64(r.H)*0.5 - p.y*sc, true
}

func (r *Renderer) addPixel(lx, ly int, z float64, c render.Color, alpha float64) {
	steps := int(r.subX + 0.5)
	logicalW := r.W / steps
	if lx < -1 || ly < -1 || lx > logicalW || ly > r.H {
		return
	}
	over := false
	for dx := 0; dx < steps; dx++ {
		px, py := lx*steps+dx, ly
		if px >= 0 && py >= 0 && px < r.W && py < r.H && r.depth[py*r.W+px] > -1e8 {
			over = true
			break
		}
	}
	if over {
		alpha *= 0.58
	}
	for dx := 0; dx < steps; dx++ {
		px, py := lx*steps+dx, ly
		if px < 0 || py < 0 || px >= r.W || py >= r.H {
			continue
		}
		idx := py*r.W + px
		if z <= r.depth[idx]+0.004 {
			continue
		}
		r.pix[idx] = r.pix[idx].Add(c, alpha)
	}
}

func (r *Renderer) drawRings() {
	W := r.W
	logicalW := float64(W) / r.subX
	t := r.t
	for ring := 0; ring < 2; ring++ {
		R, tiltX, tiltZ, spinY, phase, col := r.ringSpec(ring)
		samples := int(R * 2 * math.Pi * r.k * 2.2)
		if samples < 200 {
			samples = 200
		}
		if samples > 900 {
			samples = 900
		}
		for i := 0; i < samples; i++ {
			theta := 2 * math.Pi * float64(i) / float64(samples)
			p := ringPoint(R, theta, tiltX, tiltZ, spinY, r.bob)
			sx, sy, ok := r.project(p)
			if !ok {
				continue
			}
			px, py := int(math.Floor(sx+0.5)), int(math.Floor(sy+0.5))
			if px < -1 || py < -1 || px > int(logicalW)+1 || py > r.H+1 {
				continue
			}
			tw := 0.5 + 0.5*math.Sin(theta-t*1.35+phase)
			front := clampF(0.55+0.45*(p.z+0.6), 0.45, 1.05)
			a := (0.14 + 0.46*tw*tw) * front
			r.addPixel(px, py, p.z, col, a*0.62)
			r.addPixel(px-1, py, p.z, col, a*0.16)
			r.addPixel(px+1, py, p.z, col, a*0.16)
			r.addPixel(px, py-1, p.z, col, a*0.16)
			r.addPixel(px, py+1, p.z, col, a*0.16)
		}
	}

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

func (r *Renderer) mapWorld(p vec3) float64 {
	q := r.toObj(p)
	switch r.opt.Mode {
	case "cube":
		return sdRoundBox3(q.x, q.y, q.z, 0.70, 0.70, 0.70, 0.075)
	case "arch":
		return sdArch(q)
	case "debian":
		return sdDebian(q)
	case "ubuntu":
		return sdUbuntu(q)
	case "mint":
		return sdMint(q)
	case "fedora":
		return sdFedora(q)
	case "manjaro":
		return sdManjaro(q)
	case "nixos":
		return sdNixos(q)
	default:
		return sdOF(q)
	}
}
