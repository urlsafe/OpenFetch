package render

import "strings"

// Attr is a bitmask of text attributes.
type Attr uint8

const (
	Bold Attr = 1 << iota
	Faint
	Italic
	Underline
	Reverse
)

// Cell is one terminal character cell.
type Cell struct {
	Ch   rune
	FG   Color
	BG   Color
	Attr Attr
}

// Buffer is an off-screen grid of terminal cells.
type Buffer struct {
	W, H  int
	Cells []Cell
}

// NewBuffer allocates a buffer filled with spaces on bg.
func NewBuffer(w, h int, bg Color) *Buffer {
	if w < 0 {
		w = 0
	}
	if h < 0 {
		h = 0
	}
	b := &Buffer{W: w, H: h, Cells: make([]Cell, w*h)}
	b.Clear(bg)
	return b
}

// Clear fills the whole buffer with blank cells on bg.
func (b *Buffer) Clear(bg Color) {
	c := Cell{Ch: ' ', FG: bg, BG: bg}
	for i := range b.Cells {
		b.Cells[i] = c
	}
}

// InBounds reports whether (x,y) lies inside the buffer.
func (b *Buffer) InBounds(x, y int) bool {
	return x >= 0 && y >= 0 && x < b.W && y < b.H
}

// Set writes a single cell.
func (b *Buffer) Set(x, y int, ch rune, fg, bg Color, attr Attr) {
	if !b.InBounds(x, y) {
		return
	}
	b.Cells[y*b.W+x] = Cell{Ch: ch, FG: fg, BG: bg, Attr: attr}
}

// Get returns the cell at (x,y), or a blank cell when out of bounds.
func (b *Buffer) Get(x, y int) Cell {
	if !b.InBounds(x, y) {
		return Cell{Ch: ' '}
	}
	return b.Cells[y*b.W+x]
}

// Fill paints a rectangle of identical cells, clipped to buffer bounds.
func (b *Buffer) Fill(x, y, w, h int, ch rune, fg, bg Color, attr Attr) {
	c := Cell{Ch: ch, FG: fg, BG: bg, Attr: attr}
	x0, y0 := maxInt(x, 0), maxInt(y, 0)
	x1, y1 := minInt(x+w, b.W), minInt(y+h, b.H)
	for yy := y0; yy < y1; yy++ {
		row := yy * b.W
		for xx := x0; xx < x1; xx++ {
			b.Cells[row+xx] = c
		}
	}
}

// Text draws s starting at (x,y) and returns the next free column.
// Runes are assumed to be single-width, which holds for all glyphs OpenFetch uses.
func (b *Buffer) Text(x, y int, s string, fg, bg Color, attr Attr) int {
	if y < 0 || y >= b.H {
		return x + runeLen(s)
	}
	for _, r := range s {
		if x >= 0 && x < b.W {
			if r == '\t' {
				r = ' '
			}
			if r < 0x20 {
				x++
				continue
			}
			b.Cells[y*b.W+x] = Cell{Ch: r, FG: fg, BG: bg, Attr: attr}
		}
		x++
	}
	return x
}

// TextRight draws s so that it ends at column endX (exclusive).
func (b *Buffer) TextRight(endX, y int, s string, fg, bg Color, attr Attr) int {
	x := endX - runeLen(s)
	b.Text(x, y, s, fg, bg, attr)
	return x
}

// TextMax draws s clipped to maxW cells. When truncated, an ellipsis is appended.
func (b *Buffer) TextMax(x, y, maxW int, s string, fg, bg Color, attr Attr) int {
	if maxW <= 0 {
		return x
	}
	s = Truncate(s, maxW)
	return b.Text(x, y, s, fg, bg, attr)
}

// TextCenter draws s centered inside [x, x+w).
func (b *Buffer) TextCenter(x, y, w int, s string, fg, bg Color, attr Attr) int {
	n := runeLen(s)
	if n > w {
		s = Truncate(s, w)
		n = runeLen(s)
	}
	sx := x + (w-n)/2
	return b.Text(sx, y, s, fg, bg, attr)
}

// Span is a styled piece of text.
type Span struct {
	Text string
	FG   Color
	BG   Color
	Attr Attr
}

// Spans draws a sequence of styled spans starting at (x,y), clipped to maxW cells.
// It returns the next free column.
func (b *Buffer) Spans(x, y, maxW int, spans ...Span) int {
	limit := x + maxW
	for _, sp := range spans {
		for _, r := range sp.Text {
			if x >= limit {
				return x
			}
			if x >= 0 && x < b.W && y >= 0 && y < b.H {
				b.Cells[y*b.W+x] = Cell{Ch: r, FG: sp.FG, BG: sp.BG, Attr: sp.Attr}
			}
			x++
		}
	}
	return x
}

// Dim multiplies the brightness of every cell (used behind modal overlays).
func (b *Buffer) Dim(f float64) {
	for i := range b.Cells {
		c := &b.Cells[i]
		c.FG = c.FG.Scale(f)
		c.BG = c.BG.Scale(f)
	}
}

// dimRegion is kept for future partial-overlay effects.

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

// Clamp restricts v to [lo,hi].
func Clamp(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// RuneLen returns the cell width of plain single-width text.
func RuneLen(s string) int { return runeLen(s) }

func runeLen(s string) int {
	n := 0
	for range s {
		n++
	}
	return n
}

// Truncate cuts s to at most w cells, adding an ellipsis when shortened.
func Truncate(s string, w int) string {
	if w <= 0 {
		return ""
	}
	if runeLen(s) <= w {
		return s
	}
	if w == 1 {
		return "…"
	}
	rs := []rune(s)
	return string(rs[:w-1]) + "…"
}

// PadRight pads s with spaces up to width w, truncating when longer.
func PadRight(s string, w int) string {
	s = Truncate(s, w)
	n := runeLen(s)
	if n < w {
		s += strings.Repeat(" ", w-n)
	}
	return s
}

// PadLeft pads s on the left with spaces up to width w, truncating when longer.
func PadLeft(s string, w int) string {
	s = Truncate(s, w)
	n := runeLen(s)
	if n < w {
		s = strings.Repeat(" ", w-n) + s
	}
	return s
}

// MiddleTruncate shortens the middle of s to fit w cells, keeping both ends.
func MiddleTruncate(s string, w int) string {
	rs := []rune(s)
	if len(rs) <= w {
		return s
	}
	if w <= 1 {
		return "…"
	}
	if w <= 4 {
		return Truncate(s, w)
	}
	left := (w - 1) / 2
	right := w - 1 - left
	return string(rs[:left]) + "…" + string(rs[len(rs)-right:])
}

// WrapText wraps plain text into lines of at most w cells.
func WrapText(s string, w int) []string {
	if w <= 0 {
		return nil
	}
	words := strings.Fields(s)
	if len(words) == 0 {
		return []string{""}
	}
	var lines []string
	cur := ""
	for _, word := range words {
		if cur == "" {
			cur = word
			continue
		}
		if runeLen(cur)+1+runeLen(word) <= w {
			cur += " " + word
		} else {
			lines = append(lines, cur)
			cur = word
		}
	}
	if cur != "" {
		lines = append(lines, cur)
	}
	return lines
}
