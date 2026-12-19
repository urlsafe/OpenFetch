package render

// BoxStyle selects the line-drawing characters used for card borders.
type BoxStyle int

const (
	BoxRounded BoxStyle = iota
	BoxSingle
	BoxDouble
	BoxHeavy
)

// BoxStyleFromKey maps config/CLI names to a BoxStyle.
func BoxStyleFromKey(s string) BoxStyle {
	switch s {
	case "single":
		return BoxSingle
	case "double":
		return BoxDouble
	case "heavy":
		return BoxHeavy
	}
	return BoxRounded
}

// Next returns the next border style in the cycle.
func (s BoxStyle) Next() BoxStyle { return (s + 1) % 4 }

// Key returns the config name for a border style.
func (s BoxStyle) Key() string {
	switch s {
	case BoxSingle:
		return "single"
	case BoxDouble:
		return "double"
	case BoxHeavy:
		return "heavy"
	}
	return "rounded"
}

func (s BoxStyle) glyphs() (tl, tr, bl, br, h, v rune) {
	switch s {
	case BoxSingle:
		return '┌', '┐', '└', '┘', '─', '│'
	case BoxDouble:
		return '╔', '╗', '╚', '╝', '═', '║'
	case BoxHeavy:
		return '┏', '┓', '┗', '┛', '━', '┃'
	}
	return '╭', '╮', '╰', '╯', '─', '│'
}

// DrawCard paints a filled, rounded card and its border. Both titles are
// embedded in the top border. Title spans are drawn on outerBg so the border
// remains continuous.
func DrawCard(b *Buffer, x, y, w, h int, bg, outerBg, border Color, left, right []Span) {
	DrawCardStyled(b, x, y, w, h, bg, outerBg, border, left, right, BoxRounded)
}

// DrawCardStyled is DrawCard with a selectable border style.
func DrawCardStyled(b *Buffer, x, y, w, h int, bg, outerBg, border Color, left, right []Span, style BoxStyle) {
	if w < 2 || h < 2 {
		return
	}
	tl, tr, bl, br, hl, vl := style.glyphs()
	// Interior.
	b.Fill(x+1, y+1, w-2, h-2, ' ', bg, bg, 0)

	// Border cells.
	for xx := x + 1; xx < x+w-1; xx++ {
		b.Set(xx, y, hl, border, outerBg, 0)
		b.Set(xx, y+h-1, hl, border, outerBg, 0)
	}
	for yy := y + 1; yy < y+h-1; yy++ {
		b.Set(x, yy, vl, border, outerBg, 0)
		b.Set(x+w-1, yy, vl, border, outerBg, 0)
	}
	b.Set(x, y, tl, border, outerBg, 0)
	b.Set(x+w-1, y, tr, border, outerBg, 0)
	b.Set(x, y+h-1, bl, border, outerBg, 0)
	b.Set(x+w-1, y+h-1, br, border, outerBg, 0)

	// Left title: corner + line + " Title " + line...
	cur := x + 1
	limit := x + w - 1
	if w >= 8 && len(left) > 0 {
		b.Set(x+2, y, ' ', border, outerBg, 0)
		cur = x + 3
		for _, sp := range left {
			for _, r := range sp.Text {
				if cur >= limit-1 {
					break
				}
				b.Set(cur, y, r, sp.FG, outerBg, sp.Attr)
				cur++
			}
		}
		if cur < limit-1 {
			b.Set(cur, y, ' ', border, outerBg, 0)
			cur++
		}
	}

	// Right title: ... line + " Right " + line + corner (title ends at x+w-3).
	if w >= 12 && len(right) > 0 {
		rw := 0
		for _, sp := range right {
			rw += RuneLen(sp.Text)
		}
		start := x + w - 3 - rw
		if start > cur+1 {
			b.Set(start-1, y, ' ', border, outerBg, 0)
			px := start
			for _, sp := range right {
				for _, r := range sp.Text {
					if px >= x+w-3 {
						break
					}
					b.Set(px, y, r, sp.FG, outerBg, sp.Attr)
					px++
				}
			}
		}
	}
}

// DrawBox paints a plain bordered box with a filled interior.
func DrawBox(b *Buffer, x, y, w, h int, bg, outerBg, border Color) {
	DrawCard(b, x, y, w, h, bg, outerBg, border, nil, nil)
}

// DrawBoxStyled paints a plain bordered box with a selectable style.
func DrawBoxStyled(b *Buffer, x, y, w, h int, bg, outerBg, border Color, style BoxStyle) {
	DrawCardStyled(b, x, y, w, h, bg, outerBg, border, nil, nil, style)
}

// GradientText draws s with colours sampled from stops. It returns the next column.
func GradientText(b *Buffer, x, y int, s string, stops []Color, bg Color, attr Attr) int {
	rs := []rune(s)
	den := len(rs) - 1
	if den < 1 {
		den = 1
	}
	for i, r := range rs {
		c := Gradient(stops, float64(i)/float64(den))
		b.Set(x+i, y, r, c, bg, attr)
	}
	return x + len(rs)
}

// HBar draws a high-resolution horizontal bar using eighth-block characters.
// frac is clamped to [0,1].
func HBar(b *Buffer, x, y, w int, frac float64, fill, track, bg Color) {
	if w <= 0 {
		return
	}
	if frac < 0 {
		frac = 0
	}
	if frac > 1 {
		frac = 1
	}
	blocks := []rune{' ', '▏', '▎', '▍', '▌', '▋', '▊', '▉', '█'}
	eighths := int(frac*float64(w)*8 + 0.5)
	for i := 0; i < w; i++ {
		v := eighths - i*8
		if v >= 8 {
			b.Set(x+i, y, '█', fill, bg, 0)
		} else if v > 0 {
			b.Set(x+i, y, blocks[v], fill, bg, 0)
		} else {
			b.Set(x+i, y, '─', track, bg, 0)
		}
	}
}

// DrawHLine draws a horizontal rule across w cells.
func DrawHLine(b *Buffer, x, y, w int, fg, bg Color) {
	for i := 0; i < w; i++ {
		b.Set(x+i, y, '─', fg, bg, 0)
	}
}

// PillWidth returns the number of cells a pill with the given label occupies.
func PillWidth(label string) int { return RuneLen(label) + 2 }

// Pill draws " label " using bg as the pill colour, returning the next column.
func Pill(b *Buffer, x, y int, label string, fg, bg Color, attr Attr) int {
	b.Set(x, y, ' ', fg, bg, attr)
	nx := b.Text(x+1, y, label, fg, bg, attr)
	b.Set(nx, y, ' ', fg, bg, attr)
	return nx + 1
}

// KeyHint draws a keycap followed by a description, returning the next column.
// Example:  P  Photo / video
func KeyHint(b *Buffer, x, y int, key, desc string, keyFG, keyBG, descColor, bg Color) int {
	x = Pill(b, x, y, key, keyFG, keyBG, Bold)
	x++
	return b.Text(x, y, desc, descColor, bg, 0)
}

// BlendSpans is a small helper to build spans.
func Sp(text string, fg, bg Color, attr Attr) Span {
	return Span{Text: text, FG: fg, BG: bg, Attr: attr}
}
