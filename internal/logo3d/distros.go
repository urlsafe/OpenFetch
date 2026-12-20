package logo3d

import (
	"math"

	"openfetch/internal/render"
)

// brand gradients
var (
	debianStops = []render.Color{
		render.RGB(0x8e, 0x0f, 0x36), render.RGB(0xd7, 0x0a, 0x53), render.RGB(0xf2, 0x4d, 0x7f),
		render.RGB(0xff, 0x8f, 0xb0), render.RGB(0xff, 0xdc, 0xe6),
	}
	ubuntuStops = []render.Color{
		render.RGB(0xb8, 0x3a, 0x12), render.RGB(0xe9, 0x54, 0x20), render.RGB(0xf9, 0x73, 0x16),
		render.RGB(0xff, 0xa4, 0x5c), render.RGB(0xff, 0xd9, 0xa8),
	}
	mintStops = []render.Color{
		render.RGB(0x1f, 0x7a, 0x3d), render.RGB(0x2f, 0xa3, 0x50), render.RGB(0x55, 0xcf, 0x68),
		render.RGB(0x93, 0xe8, 0x6b), render.RGB(0xd9, 0xff, 0xb0),
	}
	fedoraStops = []render.Color{
		render.RGB(0x1d, 0x3f, 0x8f), render.RGB(0x2f, 0x5f, 0xb8), render.RGB(0x3c, 0x8c, 0xe0),
		render.RGB(0x62, 0xc4, 0xff), render.RGB(0xc2, 0xec, 0xff),
	}
	manjaroStops = []render.Color{
		render.RGB(0x0e, 0x6b, 0x52), render.RGB(0x17, 0xa6, 0x73), render.RGB(0x2b, 0xd1, 0x8f),
		render.RGB(0x6c, 0xeb, 0xb6), render.RGB(0xc4, 0xff, 0xe3),
	}
	nixosStops = []render.Color{
		render.RGB(0x34, 0x57, 0xb5), render.RGB(0x4f, 0x7e, 0xe0), render.RGB(0x6f, 0xb7, 0xff),
		render.RGB(0x9f, 0xe8, 0xff), render.RGB(0xe8, 0xfc, 0xff),
	}
)

// sdDebian: spiral swirl
func sdDebian(p vec3) float64 {
	const (
		a, b     = 0.24, 0.086
		th0, th1 = -math.Pi * 0.55, 8.0
		thick0   = 0.060
		thick1   = 0.100
	)
	x, y := p.x, p.y
	r0 := a + b*th0
	r1 := a + b*th1
	rad := math.Hypot(x, y)
	ang := math.Atan2(y, x)
	best := 1e9
	for k := -2; k <= 2; k++ {
		th := ang + 2*math.Pi*float64(k)
		if th < th0 || th > th1 {
			continue
		}
		rt := a + b*th
		t := (th - th0) / (th1 - th0)
		thick := thick0 + (thick1-thick0)*t
		// spiral distance
		bm := b / maxF(rad, 0.05)
		d := absF(rad-rt)/math.Sqrt(1+bm*bm) - thick
		if d < best {
			best = d
		}
	}
	e0x, e0y := r0*math.Cos(th0), r0*math.Sin(th0)
	e1x, e1y := r1*math.Cos(th1), r1*math.Sin(th1)
	d0 := math.Hypot(x-e0x, y-e0y) - thick0
	d1 := math.Hypot(x-e1x, y-e1y) - thick1
	// keep ray marching stable
	return 0.80 * extrude(minF(best, minF(d0, d1)), p.z, 0.21, 0.07)
}

// arcSpec: precomputed arc
type arcSpec struct {
	cx, cy             float64
	cm, sm             float64
	e1x, e1y, e2x, e2y float64
	R, thick           float64
	full               bool    // true when halfSpan > 90° (test the excluded gap)
	tanLimit           float64 // tan(halfSpan) or tan(π - halfSpan) for full arcs
}

func newArc(cx, cy, R, thick, mid, half float64) arcSpec {
	cm, sm := math.Cos(mid), math.Sin(mid)
	a := arcSpec{cx: cx, cy: cy, cm: cm, sm: sm, R: R, thick: thick}
	a.e1x, a.e1y = cx+R*math.Cos(mid-half), cy+R*math.Sin(mid-half)
	a.e2x, a.e2y = cx+R*math.Cos(mid+half), cy+R*math.Sin(mid+half)
	if half < math.Pi/2 {
		a.tanLimit = math.Tan(half)
	} else {
		a.full = true
		a.tanLimit = math.Tan(math.Pi - half)
	}
	return a
}

func (a arcSpec) dist(px, py float64) float64 {
	dx, dy := px-a.cx, py-a.cy
	u := dx*a.cm + dy*a.sm
	v := -dx*a.sm + dy*a.cm
	inside := false
	if !a.full {
		inside = u > 0 && absF(v) <= u*a.tanLimit
	} else {
		// outside gap
		inGap := u < 0 && absF(v) <= -u*a.tanLimit
		inside = !inGap
	}
	if inside {
		return absF(math.Hypot(u, v)-a.R) - a.thick
	}
	d1 := math.Hypot(dx-(a.e1x-a.cx), dy-(a.e1y-a.cy))
	d2 := math.Hypot(dx-(a.e2x-a.cx), dy-(a.e2y-a.cy))
	return minF(d1, d2) - a.thick
}

var (
	ubuntuArcs = [3]arcSpec{
		newArc(0, 0, 0.58, 0.12, 30*math.Pi/180, 0.44),
		newArc(0, 0, 0.58, 0.12, 150*math.Pi/180, 0.44),
		newArc(0, 0, 0.58, 0.12, 270*math.Pi/180, 0.44),
	}
	ubuntuDots = [3][2]float64{
		{0.68 * math.Cos(90*math.Pi/180), 0.68 * math.Sin(90*math.Pi/180)},
		{0.68 * math.Cos(210*math.Pi/180), 0.68 * math.Sin(210*math.Pi/180)},
		{0.68 * math.Cos(330*math.Pi/180), 0.68 * math.Sin(330*math.Pi/180)},
	}
	fedoraRing = newArc(0, 0, 0.74, 0.105, 200*math.Pi/180, 145*math.Pi/180)
	fedoraHook = newArc(0.16, 0.22, 0.24, 0.13, 112*math.Pi/180, 72*math.Pi/180)
)

func sdUbuntu2D(x, y float64) float64 {
	d := 1e9
	for i := 0; i < 3; i++ {
		if dd := ubuntuArcs[i].dist(x, y); dd < d {
			d = dd
		}
		if dd := math.Hypot(x-ubuntuDots[i][0], y-ubuntuDots[i][1]) - 0.155; dd < d {
			d = dd
		}
	}
	return d
}

// sdUbuntu: circle of friends
func sdUbuntu(p vec3) float64 {
	return extrude(sdUbuntu2D(p.x, p.y), p.z, 0.22, 0.075)
}

func sdMint2D(x, y float64) float64 {
	// leaf
	lx, ly := rot2(x, y, 0.42)
	const R, off, cy = 0.95, 0.40, 0.06
	c1 := math.Hypot(lx+off, ly-cy) - R
	c2 := math.Hypot(lx-off, ly-cy) - R
	leaf := maxF(c1, c2)
	vein := sdCapsule2(lx, ly, 0, -0.60, 0, 0.60, 0.045)
	leaf = maxF(leaf, -vein)
	stem := sdCapsule2(lx, ly, 0, -1.00, 0, -0.56, 0.065)
	return minF(leaf, stem)
}

// sdMint: leaf
func sdMint(p vec3) float64 {
	return extrude(sdMint2D(p.x, p.y), p.z, 0.20, 0.075)
}

func sdFedora2D(x, y float64) float64 {
	ring := fedoraRing.dist(x, y)
	stem := sdCapsule2(x, y, -0.08, -0.58, -0.08, 0.22, 0.13)
	hook := fedoraHook.dist(x, y)
	bar := sdCapsule2(x, y, -0.06, 0.0, 0.30, 0.0, 0.11)
	f := smin(smin(stem, hook, 0.06), bar, 0.06)
	return minF(ring, f)
}

// sdFedora: infinity ring
func sdFedora(p vec3) float64 {
	return extrude(sdFedora2D(p.x, p.y), p.z, 0.20, 0.07)
}

func sdManjaro2D(x, y float64) float64 {
	const r = 0.155
	d := sdCapsule2(x, y, -0.68, -0.62, -0.60, 0.62, r)
	d = minF(d, sdCapsule2(x, y, -0.60, 0.62, 0.0, -0.16, r))
	d = minF(d, sdCapsule2(x, y, 0.0, -0.16, 0.60, 0.62, r))
	d = minF(d, sdCapsule2(x, y, 0.60, 0.62, 0.68, -0.62, r))
	return d
}

// sdManjaro: bold M
func sdManjaro(p vec3) float64 {
	return extrude(sdManjaro2D(p.x, p.y), p.z, 0.22, 0.075)
}

func sdNixos2D(x, y float64) float64 {
	d := 1e9
	for i := 0; i < 3; i++ {
		u, v := rot2(x, y, float64(i)*math.Pi/3)
		au, av := absF(u), absF(v)
		if dd := sdCapsule2(au, av, 0.06, 0, 0.94, 0, 0.085); dd < d {
			d = dd
		}
		if dd := sdCapsule2(au, av, 0.48, 0, 0.72, 0.27, 0.068); dd < d {
			d = dd
		}
	}
	return d
}

// sdNixos: snowflake
func sdNixos(p vec3) float64 {
	return extrude(sdNixos2D(p.x, p.y), p.z, 0.20, 0.07)
}

// built-in logo keys
var BuiltinLogos = []string{
	"openfetch", "arch", "debian", "ubuntu", "mint", "fedora", "manjaro", "nixos",
}

// IsBuiltinLogo
func IsBuiltinLogo(name string) bool {
	for _, k := range BuiltinLogos {
		if k == name {
			return true
		}
	}
	return false
}
