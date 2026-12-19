package render

import (
	"bytes"
	"strconv"
	"strings"
)

// Screen writes cell buffers to a terminal using differential updates.
type Screen struct {
	W, H int
	prev *Buffer

	// Sync wraps each update in DEC synchronized-output markers when supported.
	Sync bool

	scratch bytes.Buffer
}

// NewScreen creates a differential screen of the given size.
func NewScreen(w, h int) *Screen {
	return &Screen{W: w, H: h, Sync: true}
}

// Resize invalidates the cached frame so the next Draw repaints everything.
func (s *Screen) Resize(w, h int) {
	if w == s.W && h == s.H && s.prev != nil {
		return
	}
	s.W, s.H = w, h
	s.prev = nil
}

// Invalidate forces a complete repaint on the next Draw.
func (s *Screen) Invalidate() { s.prev = nil }

// Draw appends the difference between the current screen contents and cur to out.
func (s *Screen) Draw(cur *Buffer, out *bytes.Buffer) {
	if cur == nil || cur.W != s.W || cur.H != s.H {
		return
	}
	full := s.prev == nil || s.prev.W != cur.W || s.prev.H != cur.H
	if !full {
		// Fast path: nothing changed.
		same := true
		for i := range cur.Cells {
			if cur.Cells[i] != s.prev.Cells[i] {
				same = false
				break
			}
		}
		if same {
			return
		}
	}

	buf := &s.scratch
	buf.Reset()
	if s.Sync {
		buf.WriteString("\x1b[?2026h")
	}

	var sgr sgrState
	cx, cy := -10, -10 // terminal cursor position

	if !full {
		for y := 0; y < s.H; y++ {
			row := y * s.W
			for x := 0; x < s.W; x++ {
				c := cur.Cells[row+x]
				if c == s.prev.Cells[row+x] {
					continue
				}
				if x != cx || y != cy {
					appendCUP(buf, x, y)
				}
				sgr.apply(buf, c)
				appendRune(buf, c.Ch)
				cx, cy = x+1, y
			}
		}
	} else {
		for y := 0; y < s.H; y++ {
			row := y * s.W
			appendCUP(buf, 0, y)
			cx, cy = 0, y
			for x := 0; x < s.W; x++ {
				c := cur.Cells[row+x]
				sgr.apply(buf, c)
				appendRune(buf, c.Ch)
				cx = x + 1
			}
			_ = cy
		}
	}

	if buf.Len() > 0 {
		buf.WriteString("\x1b[0m")
	}
	if s.Sync {
		buf.WriteString("\x1b[0m\x1b[?2026l")
	}
	out.Write(buf.Bytes())

	// Cache the frame.
	if s.prev == nil || s.prev.W != cur.W || s.prev.H != cur.H {
		s.prev = NewBuffer(cur.W, cur.H, Color{})
	}
	copy(s.prev.Cells, cur.Cells)
	s.prev.W, s.prev.H = cur.W, cur.H
}

type sgrState struct {
	valid bool
	fg    Color
	bg    Color
	attr  Attr
}

func (s *sgrState) apply(buf *bytes.Buffer, c Cell) {
	// Normalise any reserved attributes so identical visuals compare equal.
	a := c.Attr & (Bold | Faint | Italic | Underline | Reverse)
	if s.valid && s.fg == c.FG && s.bg == c.BG && s.attr == a {
		return
	}
	if s.valid && s.attr == a {
		// Only colours changed: a single combined SGR is enough.
		buf.WriteString("\x1b[")
		first := true
		if s.fg != c.FG {
			buf.WriteString("38;2;")
			appendByte(buf, c.FG.R)
			buf.WriteByte(';')
			appendByte(buf, c.FG.G)
			buf.WriteByte(';')
			appendByte(buf, c.FG.B)
			first = false
		}
		if s.bg != c.BG {
			if !first {
				buf.WriteByte(';')
			}
			buf.WriteString("48;2;")
			appendByte(buf, c.BG.R)
			buf.WriteByte(';')
			appendByte(buf, c.BG.G)
			buf.WriteByte(';')
			appendByte(buf, c.BG.B)
		}
		buf.WriteByte('m')
	} else {
		buf.WriteString("\x1b[0")
		if a&Bold != 0 {
			buf.WriteString(";1")
		}
		if a&Faint != 0 {
			buf.WriteString(";2")
		}
		if a&Italic != 0 {
			buf.WriteString(";3")
		}
		if a&Underline != 0 {
			buf.WriteString(";4")
		}
		if a&Reverse != 0 {
			buf.WriteString(";7")
		}
		buf.WriteString(";38;2;")
		appendByte(buf, c.FG.R)
		buf.WriteByte(';')
		appendByte(buf, c.FG.G)
		buf.WriteByte(';')
		appendByte(buf, c.FG.B)
		buf.WriteString(";48;2;")
		appendByte(buf, c.BG.R)
		buf.WriteByte(';')
		appendByte(buf, c.BG.G)
		buf.WriteByte(';')
		appendByte(buf, c.BG.B)
		buf.WriteByte('m')
	}
	s.valid = true
	s.fg, s.bg, s.attr = c.FG, c.BG, a
}

func appendCUP(buf *bytes.Buffer, x, y int) {
	buf.WriteString("\x1b[")
	appendInt(buf, y+1)
	buf.WriteByte(';')
	appendInt(buf, x+1)
	buf.WriteByte('H')
}

func appendRune(buf *bytes.Buffer, r rune) {
	if r == 0 {
		r = ' '
	}
	buf.WriteRune(r)
}

func appendByte(buf *bytes.Buffer, v uint8) {
	if v >= 100 {
		buf.WriteByte('0' + v/100)
		v %= 100
		buf.WriteByte('0' + v/10)
		buf.WriteByte('0' + v%10)
		return
	}
	if v >= 10 {
		buf.WriteByte('0' + v/10)
		buf.WriteByte('0' + v%10)
		return
	}
	buf.WriteByte('0' + v)
}

func appendInt(buf *bytes.Buffer, v int) {
	if v < 10 {
		buf.WriteByte(byte('0' + v))
		return
	}
	if v < 100 {
		buf.WriteByte(byte('0' + v/10))
		buf.WriteByte(byte('0' + v%10))
		return
	}
	buf.WriteString(strconv.Itoa(v))
}

// Snapshot serialises the full buffer, either with ANSI colour or as plain text.
func Snapshot(cur *Buffer, color bool) string {
	var out bytes.Buffer
	if !color {
		lines := make([]string, 0, cur.H)
		for y := 0; y < cur.H; y++ {
			var sb strings.Builder
			for x := 0; x < cur.W; x++ {
				r := cur.Cells[y*cur.W+x].Ch
				if r == 0 {
					r = ' '
				}
				sb.WriteRune(r)
			}
			line := strings.TrimRight(sb.String(), " ")
			lines = append(lines, line)
		}
		for len(lines) > 0 && lines[len(lines)-1] == "" {
			lines = lines[:len(lines)-1]
		}
		return strings.Join(lines, "\n") + "\n"
	}
	var sgr sgrState
	for y := 0; y < cur.H; y++ {
		// Trim trailing blank background cells to keep output compact.
		last := cur.W - 1
		for last >= 0 {
			c := cur.Cells[y*cur.W+last]
			if c.Ch == ' ' {
				last--
				continue
			}
			break
		}
		if last < 0 {
			continue
		}
		appendCUP(&out, 0, y)
		for x := 0; x <= last; x++ {
			c := cur.Cells[y*cur.W+x]
			if c.Ch == 0 {
				c.Ch = ' '
			}
			sgr.apply(&out, c)
			appendRune(&out, c.Ch)
		}
		out.WriteString("\x1b[0m")
		sgr.valid = false
	}
	return out.String()
}
