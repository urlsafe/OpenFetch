package logo3d

import (
	"math"

	"openfetch/internal/render"
)

var (
	white     = render.Color{R: 255, G: 255, B: 255}
	lightKey  = normalize(vec3{-0.42, 0.64, 0.72})
	lightFill = normalize(vec3{0.78, -0.20, 0.52})
	lightRim  = normalize(vec3{0.30, 0.50, -0.82})
	archStops = []render.Color{
		render.RGB(0x17, 0x8d, 0xc9), render.RGB(0x1c, 0x9b, 0xdd), render.RGB(0x33, 0xb4, 0xea),
		render.RGB(0x69, 0xcf, 0xf6), render.RGB(0xa9, 0xe6, 0xff),
	}
)

func (r *Renderer) calcNormal(p vec3) vec3 {
	const e = 0.0022
	d1 := r.mapWorld(vec3{p.x + e, p.y - e, p.z - e})
	d2 := r.mapWorld(vec3{p.x - e, p.y - e, p.z + e})
	d3 := r.mapWorld(vec3{p.x - e, p.y + e, p.z - e})
	d4 := r.mapWorld(vec3{p.x + e, p.y + e, p.z + e})
	return normalize(vec3{
		d1 - d2 - d3 + d4,
		-d1 - d2 + d3 + d4,
		-d1 + d2 - d3 + d4,
	})
}

func (r *Renderer) shadeGlossy(base render.Color, n, rd vec3, gloss float64) render.Color {
	v := vec3{-rd.x, -rd.y, -rd.z}
	view := clampF(dot(n, v), 0, 1)
	d1 := maxF(dot(n, lightKey), 0)
	d2 := maxF(dot(n, lightFill), 0)
	d3 := maxF(dot(n, lightRim), 0)
	hv := normalize(lightKey.add(v))
	ndh := maxF(dot(n, hv), 0)
	spec := math.Pow(ndh, 44)*0.52 + math.Pow(ndh, 180)*0.58
	fres := math.Pow(1-view, 3.0)
	reflY := clampF(2*view*n.y-v.y, 0, 1)
	rim := render.Mix(r.rimA, r.rimB, clampF(0.5+0.5*n.x, 0, 1))
	rim2 := render.Mix(r.rimC, r.rimA, clampF(0.5-0.5*n.y, 0, 1))
	br := 0.20 + 0.74*d1 + 0.20*d2 + 0.12*d3
	return render.Color{
		R: render.ClampByte(float64(base.R)*br + 255*spec*gloss + float64(rim.R)*(fres*0.46+reflY*reflY*0.18*gloss) + float64(rim2.R)*d3*0.08),
		G: render.ClampByte(float64(base.G)*br + 255*spec*gloss + float64(rim.G)*(fres*0.46+reflY*reflY*0.18*gloss) + float64(rim2.G)*d3*0.08),
		B: render.ClampByte(float64(base.B)*br + 255*spec*gloss + float64(rim.B)*(fres*0.46+reflY*reflY*0.18*gloss) + float64(rim2.B)*d3*0.08),
	}
}

func (r *Renderer) shadeLogo(p, rd vec3) render.Color {
	q := r.toObj(p)
	var t float64
	tt := r.t
	switch r.opt.Mode {
	case "arch":
		t = clampF(0.42+q.y*0.30+q.x*0.16+0.09*math.Sin(q.x*2.3+q.y*1.4+tt*0.6), 0, 1)
	case "debian":
		rr := math.Hypot(q.x, q.y)
		ang := math.Atan2(q.y, q.x)
		t = clampF(0.16+0.44*rr+0.26*math.Sin(ang*1.2-tt*0.8+rr*2.2)+0.10*math.Sin(tt*0.5), 0, 1)
	case "ubuntu":
		t = clampF(0.45+0.30*math.Sin(q.x*1.8+q.y*1.6+tt*0.7)+0.25*q.y, 0, 1)
	case "mint":
		t = clampF(0.30+0.45*(q.y+1.0)/2.0+0.18*math.Sin(q.x*2.4-tt*0.7+q.z*1.2), 0, 1)
	case "fedora":
		t = clampF(0.35+0.35*(q.x+0.9)/1.8+0.25*math.Sin(q.y*2.2-tt*0.6)+0.12*q.y, 0, 1)
	case "manjaro":
		t = clampF(0.25+0.45*(q.y+0.8)/1.6+0.25*math.Sin(q.x*2.2+tt*0.6), 0, 1)
	case "nixos":
		t = clampF(0.35+0.35*math.Sin(math.Atan2(q.y, q.x)*1.5+tt*0.5)+0.30*math.Hypot(q.x, q.y), 0, 1)
	default:
		u := clampF((q.x+1.25)/2.5, 0, 1)
		t = clampF(0.06+0.76*u+0.11*math.Sin(q.y*1.9-tt*0.9+q.z*1.2)+0.07*math.Sin(tt*0.5+u*4.2), 0, 1)
	}
	base := render.Gradient(r.palette, t)
	n := r.calcNormal(p)
	return r.shadeGlossy(base, n, rd, 1.0)
}

func (r *Renderer) shadeCube(p, rd vec3) render.Color {
	q := r.toObj(p)
	n := r.calcNormal(p)
	v := vec3{-rd.x, -rd.y, -rd.z}
	view := clampF(dot(n, v), 0, 1)
	fres := math.Pow(1-view, 3.0)
	d1 := maxF(dot(n, lightKey), 0)
	d2 := maxF(dot(n, lightFill), 0)
	hv := normalize(lightKey.add(v))
	ndh := maxF(dot(n, hv), 0)
	spec := math.Pow(ndh, 96)*0.36 + math.Pow(ndh, 260)*0.52
	rim2 := r.Th.Accent2

	const half = 0.70
	ax, ay, az := absF(q.x), absF(q.y), absF(q.z)

	if ay > ax && ay > az {
		ut := clampF(0.5+0.5*q.x/half, 0, 1)
		vt := clampF(0.5+0.5*q.z/half, 0, 1)
		e := minF(minF(ut, 1-ut), minF(vt, 1-vt))
		edge := 1 - smoothstep(0.025, 0.095, e)
		base := render.Mix(r.Th.Panel, r.Th.Bg, 0.30)
		tint := render.Mix(r.Th.Accent2, r.Th.Accent3, clampF(0.5+0.5*math.Sin(q.x*2.6+q.z*1.8+r.t*0.7), 0, 1))
		base = render.Mix(base, tint.Scale(0.55), 0.24+0.40*edge)
		c := r.shadeGlossy(base, n, rd, 0.42)
		pulse := 0.72 + 0.28*math.Sin(r.t*2.1+(ut+vt)*4.0)
		return c.Add(render.Mix(r.Th.Accent, r.Th.Accent2, ut), edge*0.34*pulse)
	}

	var u, vv float64
	if ax >= az {
		if q.x >= 0 {
			u = 0.5 - 0.5*q.z/half
		} else {
			u = 0.5 + 0.5*q.z/half
		}
		vv = 0.5 - 0.5*q.y/half
	} else {
		if q.z >= 0 {
			u = 0.5 + 0.5*q.x/half
		} else {
			u = 0.5 - 0.5*q.x/half
		}
		vv = 0.5 - 0.5*q.y/half
	}
	u = clampF(u, 0, 1)
	vv = clampF(vv, 0, 1)

	var tr, tg, tb float64
	ok := false
	if r.opt.Sampler != nil {
		tr, tg, tb, ok = r.opt.Sampler(u, vv)
	}
	if !ok {
		dark := render.Mix(r.Th.PanelHi, r.Th.Bg, 0.35)
		sh := 0.5 + 0.5*math.Sin((u+vv)*9.0+r.t*1.6)
		tr = clampF(float64(dark.R)/255+float64(r.Th.Accent2.R)/255*0.11*sh, 0, 1)
		tg = clampF(float64(dark.G)/255+float64(r.Th.Accent2.G)/255*0.11*sh, 0, 1)
		tb = clampF(float64(dark.B)/255+float64(r.Th.Accent2.B)/255*0.11*sh, 0, 1)
	}

	br := 0.63 + 0.46*d1 + 0.10*d2
	e := minF(minF(u, 1-u), minF(vv, 1-vv))
	bw := 1 - smoothstep(0.018, 0.060, e)
	pulse := 0.70 + 0.30*math.Sin(r.t*2.2+(u+vv)*5.0)
	bc := render.Mix(r.Th.Accent, r.Th.Accent2, 0.5+0.5*math.Sin((u-vv)*4.0+r.t*0.8))
	glow := bw*pulse*0.92 + fres*0.32
	return render.Color{
		R: render.ClampByte(tr*br*255 + 255*spec + float64(bc.R)*glow + float64(rim2.R)*fres*0.20),
		G: render.ClampByte(tg*br*255 + 255*spec + float64(bc.G)*glow + float64(rim2.G)*fres*0.20),
		B: render.ClampByte(tb*br*255 + 255*spec + float64(bc.B)*glow + float64(rim2.B)*fres*0.20),
	}
}
