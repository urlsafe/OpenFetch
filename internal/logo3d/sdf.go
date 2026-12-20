package logo3d

import "math"

type vec3 struct{ x, y, z float64 }

func (a vec3) add(b vec3) vec3    { return vec3{a.x + b.x, a.y + b.y, a.z + b.z} }
func (a vec3) sub(b vec3) vec3    { return vec3{a.x - b.x, a.y - b.y, a.z - b.z} }
func (a vec3) mul(s float64) vec3 { return vec3{a.x * s, a.y * s, a.z * s} }
func dot(a, b vec3) float64       { return a.x*b.x + a.y*b.y + a.z*b.z }
func length(a vec3) float64       { return math.Sqrt(a.x*a.x + a.y*a.y + a.z*a.z) }
func normalize(a vec3) vec3 {
	l := length(a)
	if l < 1e-12 {
		return vec3{0, 0, 1}
	}
	return vec3{a.x / l, a.y / l, a.z / l}
}

func clampF(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func smoothstep(e0, e1, x float64) float64 {
	t := clampF((x-e0)/(e1-e0), 0, 1)
	return t * t * (3 - 2*t)
}

func minF(a, b float64) float64 {
	if a < b {
		return a
	}
	return b
}

func maxF(a, b float64) float64 {
	if a > b {
		return a
	}
	return b
}

func absF(a float64) float64 {
	if a < 0 {
		return -a
	}
	return a
}

func signF(a float64) float64 {
	if a < 0 {
		return -1
	}
	return 1
}

// smin: polynomial smooth min
func smin(a, b, k float64) float64 {
	h := clampF(0.5+0.5*(b-a)/k, 0, 1)
	return b*(1-h) + a*h - k*h*(1-h)
}

// sdRoundBox2
func sdRoundBox2(px, py, cx, cy, hx, hy, r float64) float64 {
	qx := absF(px-cx) - hx + r
	qy := absF(py-cy) - hy + r
	ax := maxF(qx, 0)
	ay := maxF(qy, 0)
	return math.Hypot(ax, ay) + minF(maxF(qx, qy), 0) - r
}

// extrude
func extrude(d2, z, hz, r float64) float64 {
	wx := d2 + r
	wy := absF(z) - hz + r
	ax := maxF(wx, 0)
	ay := maxF(wy, 0)
	return math.Hypot(ax, ay) + minF(maxF(wx, wy), 0) - r
}

// sdOF: openfetch monogram
func sdOF(p vec3) float64 {
	const (
		ringR  = 0.56
		ringT  = 0.185
		ringCX = -0.50
		hz     = 0.24
		bevel  = 0.075
	)
	// O
	dRing := absF(math.Hypot(p.x-ringCX, p.y)-ringR) - ringT
	dO := extrude(dRing, p.z, hz, bevel)

	// F
	stem := sdRoundBox2(p.x, p.y, 0.54, 0.0, 0.145, 0.745, 0.07)
	top := sdRoundBox2(p.x, p.y, 0.8225, 0.60, 0.4275, 0.145, 0.07)
	mid := sdRoundBox2(p.x, p.y, 0.755, 0.0, 0.36, 0.13, 0.07)
	dF2 := smin(smin(stem, top, 0.03), mid, 0.03)
	dF := extrude(dF2, p.z, hz, bevel)

	return minF(dO, dF)
}

var archPoly = [3][2]float64{
	{0.0, 0.88},
	{-0.82, -0.76},
	{0.82, -0.76},
}

func sdPolygon(px, py float64, poly [][2]float64) float64 {
	n := len(poly)
	d := (px-poly[0][0])*(px-poly[0][0]) + (py-poly[0][1])*(py-poly[0][1])
	s := 1.0
	for i, j := 0, n-1; i < n; j, i = i, i+1 {
		ex := poly[j][0] - poly[i][0]
		ey := poly[j][1] - poly[i][1]
		wx := px - poly[i][0]
		wy := py - poly[i][1]
		t := clampF((wx*ex+wy*ey)/(ex*ex+ey*ey), 0, 1)
		bx := wx - ex*t
		by := wy - ey*t
		dd := bx*bx + by*by
		if dd < d {
			d = dd
		}
		// inside test
		c1 := py >= poly[i][1]
		c2 := py < poly[j][1]
		c3 := ex*wy > ey*wx
		if (c1 && c2 && c3) || (!c1 && !c2 && !c3) {
			s = -s
		}
	}
	return s * math.Sqrt(d)
}

// sdArch: arch emblem
func sdArch(p vec3) float64 {
	tri := sdPolygon(p.x, p.y, [][2]float64{{archPoly[0][0], archPoly[0][1]}, {archPoly[1][0], archPoly[1][1]}, {archPoly[2][0], archPoly[2][1]}})
	cut := math.Hypot(p.x, p.y+1.04) - 0.58
	d2 := math.Max(tri, -cut)
	// round tip
	tip := math.Hypot(p.x, p.y-0.86) - 0.055
	d2 = minF(d2, tip)
	return extrude(d2, p.z, 0.24, 0.075)
}

// sdRoundBox3
func sdRoundBox3(x, y, z, hx, hy, hz, r float64) float64 {
	qx := absF(x) - hx + r
	qy := absF(y) - hy + r
	qz := absF(z) - hz + r
	ax := maxF(qx, 0)
	ay := maxF(qy, 0)
	az := maxF(qz, 0)
	return math.Sqrt(ax*ax+ay*ay+az*az) + minF(maxF(qx, maxF(qy, qz)), 0) - r
}

// sdCapsule2
func sdCapsule2(px, py, ax, ay, bx, by, r float64) float64 {
	ex, ey := bx-ax, by-ay
	wx, wy := px-ax, py-ay
	t := clampF((wx*ex+wy*ey)/(ex*ex+ey*ey), 0, 1)
	dx, dy := wx-ex*t, wy-ey*t
	return math.Sqrt(dx*dx+dy*dy) - r
}

// sdArc2
func sdArc2(px, py, cx, cy, R, thick, mid, halfSpan float64) float64 {
	dx, dy := px-cx, py-cy
	ang := math.Atan2(dy, dx) - mid
	for ang > math.Pi {
		ang -= 2 * math.Pi
	}
	for ang < -math.Pi {
		ang += 2 * math.Pi
	}
	if absF(ang) <= halfSpan {
		return absF(math.Hypot(dx, dy)-R) - thick
	}
	// end caps
	sign := 1.0
	if ang < 0 {
		sign = -1
	}
	a := mid + sign*halfSpan
	ex, ey := cx+R*math.Cos(a), cy+R*math.Sin(a)
	return math.Hypot(px-ex, py-ey) - thick
}

func rot2(px, py, ang float64) (float64, float64) {
	c, s := math.Cos(ang), math.Sin(ang)
	return px*c - py*s, px*s + py*c
}
