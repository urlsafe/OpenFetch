package term

import (
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// key types
type KeyType int

const (
	KeyRune KeyType = iota
	KeyEnter
	KeyEsc
	KeyBackspace
	KeyTab
	KeyShiftTab
	KeyUp
	KeyDown
	KeyLeft
	KeyRight
	KeyHome
	KeyEnd
	KeyDelete
	KeyPageUp
	KeyPageDown
	KeyCtrlC
	KeyCtrlU
	KeyCtrlW
	KeyPaste
	KeyMouse
	KeyUnknown
)

// MouseEvent: SGR mouse report
type MouseEvent struct {
	X, Y    int
	Btn     int // 0 left, 1 middle, 2 right, -1 no button (motion)
	Wheel   int // +1 up, -1 down, 0 otherwise
	Motion  bool
	Press   bool
	Release bool
}

// Key
type Key struct {
	Type  KeyType
	Rune  rune
	Text  string
	Mouse MouseEvent
}

// Parser: keys, csi/ss3, bracketed paste
type Parser struct {
	pending  []byte
	escAt    time.Time
	inPaste  bool
	pasteBuf []byte
}

const (
	escTimeout = 40 * time.Millisecond
	maxPaste   = 1 << 20
)

// Feed
func (p *Parser) Feed(chunk []byte, now time.Time) []Key {
	if len(chunk) == 0 {
		return nil
	}
	p.pending = append(p.pending, chunk...)
	var keys []Key
	p.drain(now, &keys)
	return keys
}

// Flush
func (p *Parser) Flush(now time.Time) []Key {
	if p.inPaste || len(p.pending) == 0 || p.escAt.IsZero() {
		return nil
	}
	if now.Sub(p.escAt) < escTimeout {
		return nil
	}
	var keys []Key
	if p.pending[0] == 0x1b {
		keys = append(keys, Key{Type: KeyEsc})
		p.pending = p.pending[1:]
		p.escAt = time.Time{}
		p.drain(now, &keys)
	}
	return keys
}

// Pending
func (p *Parser) Pending() (bool, time.Time) {
	return len(p.pending) > 0 || p.inPaste, p.escAt
}

func (p *Parser) drain(now time.Time, keys *[]Key) {
	for len(p.pending) > 0 {
		if p.inPaste {
			end := []byte("\x1b[201~")
			idx := indexBytes(p.pending, end)
			if idx < 0 {
				// partial terminator
				keep := len(end) - 1
				if len(p.pending) > keep {
					p.appendPaste(p.pending[:len(p.pending)-keep])
					p.pending = append(p.pending[:0], p.pending[len(p.pending)-keep:]...)
				}
				return
			}
			p.appendPaste(p.pending[:idx])
			p.pending = append(p.pending[:0], p.pending[idx+len(end):]...)
			p.inPaste = false
			text := string(p.pasteBuf)
			p.pasteBuf = p.pasteBuf[:0]
			*keys = append(*keys, Key{Type: KeyPaste, Text: text})
			p.escAt = time.Time{}
			continue
		}

		b := p.pending[0]
		switch {
		case b == 0x1b:
			if p.escAt.IsZero() {
				p.escAt = now
			}
			if len(p.pending) == 1 {
				return
			}
			n := p.pending[1]
			switch n {
			case '[':
				// paste start
				if len(p.pending) >= 6 && string(p.pending[:6]) == "\x1b[200~" {
					p.inPaste = true
					p.pending = append(p.pending[:0], p.pending[6:]...)
					p.escAt = time.Time{}
					continue
				}
				// find final byte
				end := -1
				for j := 2; j < len(p.pending) && j < 16; j++ {
					c := p.pending[j]
					if c >= 0x40 && c <= 0x7e {
						end = j
						break
					}
					if !(c >= 0x30 && c <= 0x3f) && !(c >= 0x20 && c <= 0x2f) {
						break
					}
				}
				if end < 0 {
					if len(p.pending) >= 16 {
						// malformed
						*keys = append(*keys, Key{Type: KeyEsc})
						p.consume(1)
						p.escAt = time.Time{}
						continue
					}
					return
				}
				seq := string(p.pending[:end+1])
				p.consume(end + 1)
				p.escAt = time.Time{}
				if k, ok := parseCSI(seq); ok {
					*keys = append(*keys, k)
				}
			case 'O':
				if len(p.pending) < 3 {
					return
				}
				c := p.pending[2]
				p.consume(3)
				p.escAt = time.Time{}
				if k, ok := parseSS3(c); ok {
					*keys = append(*keys, k)
				}
			default:
				// alt+key
				*keys = append(*keys, Key{Type: KeyEsc})
				p.consume(1)
				p.escAt = time.Time{}
			}
		case b == '\r' || b == '\n':
			p.consume(1)
			// crlf
			if b == '\r' && len(p.pending) > 0 && p.pending[0] == '\n' {
				p.consume(1)
			}
			*keys = append(*keys, Key{Type: KeyEnter})
		case b == 0x03:
			p.consume(1)
			*keys = append(*keys, Key{Type: KeyCtrlC})
		case b == 0x15:
			p.consume(1)
			*keys = append(*keys, Key{Type: KeyCtrlU})
		case b == 0x17:
			p.consume(1)
			*keys = append(*keys, Key{Type: KeyCtrlW})
		case b == 0x7f || b == 0x08:
			p.consume(1)
			*keys = append(*keys, Key{Type: KeyBackspace})
		case b == 0x09:
			p.consume(1)
			*keys = append(*keys, Key{Type: KeyTab})
		case b < 0x20:
			p.consume(1)
		case b < 0x80:
			p.consume(1)
			*keys = append(*keys, Key{Type: KeyRune, Rune: rune(b)})
		default:
			if !utf8.FullRune(p.pending) && len(p.pending) < 4 {
				return
			}
			r, size := utf8.DecodeRune(p.pending)
			p.consume(size)
			*keys = append(*keys, Key{Type: KeyRune, Rune: r})
		}
	}
}

func (p *Parser) appendPaste(b []byte) {
	if len(p.pasteBuf)+len(b) > maxPaste {
		b = b[:maxPaste-len(p.pasteBuf)]
	}
	p.pasteBuf = append(p.pasteBuf, b...)
}

func (p *Parser) consume(n int) {
	if n >= len(p.pending) {
		p.pending = p.pending[:0]
		return
	}
	p.pending = append(p.pending[:0], p.pending[n:]...)
}

func parseCSI(seq string) (Key, bool) {
	if len(seq) < 3 {
		return Key{}, false
	}
	final := seq[len(seq)-1]
	params := seq[2 : len(seq)-1]
	if (final == 'M' || final == 'm') && strings.HasPrefix(params, "<") {
		parts := strings.Split(params[1:], ";")
		if len(parts) == 3 {
			b, eb := strconv.Atoi(parts[0])
			x, ex := strconv.Atoi(parts[1])
			y, ey := strconv.Atoi(parts[2])
			if eb == nil && ex == nil && ey == nil {
				ev := MouseEvent{X: x - 1, Y: y - 1}
				if b&64 != 0 {
					if b&1 == 0 {
						ev.Wheel = 1
					} else {
						ev.Wheel = -1
					}
				} else {
					ev.Btn = b & 3
					ev.Motion = b&32 != 0
					if ev.Motion && ev.Btn == 3 {
						ev.Btn = -1
					}
					ev.Press = final == 'M' && !ev.Motion
					ev.Release = final == 'm'
				}
				return Key{Type: KeyMouse, Mouse: ev}, true
			}
		}
		return Key{}, false
	}
	switch final {
	case 'A':
		return Key{Type: KeyUp}, true
	case 'B':
		return Key{Type: KeyDown}, true
	case 'C':
		return Key{Type: KeyRight}, true
	case 'D':
		return Key{Type: KeyLeft}, true
	case 'H':
		return Key{Type: KeyHome}, true
	case 'F':
		return Key{Type: KeyEnd}, true
	case 'Z':
		return Key{Type: KeyShiftTab}, true
	case '~':
		p := params
		if i := indexByteStr(p, ';'); i >= 0 {
			p = p[:i]
		}
		switch p {
		case "1", "7":
			return Key{Type: KeyHome}, true
		case "4", "8":
			return Key{Type: KeyEnd}, true
		case "3":
			return Key{Type: KeyDelete}, true
		case "5":
			return Key{Type: KeyPageUp}, true
		case "6":
			return Key{Type: KeyPageDown}, true
		}
	}
	return Key{}, false
}

func parseSS3(c byte) (Key, bool) {
	switch c {
	case 'A':
		return Key{Type: KeyUp}, true
	case 'B':
		return Key{Type: KeyDown}, true
	case 'C':
		return Key{Type: KeyRight}, true
	case 'D':
		return Key{Type: KeyLeft}, true
	case 'H':
		return Key{Type: KeyHome}, true
	case 'F':
		return Key{Type: KeyEnd}, true
	}
	return Key{}, false
}

func indexBytes(haystack, needle []byte) int {
	for i := 0; i+len(needle) <= len(haystack); i++ {
		ok := true
		for j := range needle {
			if haystack[i+j] != needle[j] {
				ok = false
				break
			}
		}
		if ok {
			return i
		}
	}
	return -1
}

func indexByteStr(s string, b byte) int {
	for i := 0; i < len(s); i++ {
		if s[i] == b {
			return i
		}
	}
	return -1
}
