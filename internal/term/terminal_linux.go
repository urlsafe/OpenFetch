//go:build linux

// Package term implements raw terminal access and key sequence parsing.
package term

import (
	"fmt"
	"os"
	"syscall"
	"time"
	"unicode/utf8"
	"unsafe"
)

type winsize struct {
	Row, Col, Xpixel, Ypixel uint16
}

func ioctl(fd uintptr, req uintptr, arg unsafe.Pointer) error {
	_, _, errno := syscall.Syscall(syscall.SYS_IOCTL, fd, req, uintptr(arg))
	if errno != 0 {
		return errno
	}
	return nil
}

// GetSize returns the terminal size in character cells for fd.
func GetSize(fd int) (int, int, error) {
	var ws winsize
	if err := ioctl(uintptr(fd), syscall.TIOCGWINSZ, unsafe.Pointer(&ws)); err != nil {
		return 0, 0, err
	}
	return int(ws.Col), int(ws.Row), nil
}

// Size returns the size of stdout, falling back to 120x36.
func Size() (int, int) {
	w, h, err := GetSize(int(os.Stdout.Fd()))
	if err != nil || w <= 0 || h <= 0 {
		return 120, 36
	}
	return w, h
}

// IsTerminal reports whether fd refers to a TTY.
func IsTerminal(fd int) bool {
	var t syscall.Termios
	return ioctl(uintptr(fd), syscall.TCGETS, unsafe.Pointer(&t)) == nil
}

// RawState stores the original termios state so it can be restored.
type RawState struct {
	fd   int
	orig syscall.Termios
}

// MakeRaw switches fd into raw mode, preserving the original settings.
func MakeRaw(fd int) (*RawState, error) {
	var orig syscall.Termios
	if err := ioctl(uintptr(fd), syscall.TCGETS, unsafe.Pointer(&orig)); err != nil {
		return nil, fmt.Errorf("tcgets: %w", err)
	}
	raw := orig
	raw.Iflag &^= syscall.IGNBRK | syscall.BRKINT | syscall.PARMRK | syscall.ISTRIP | syscall.INLCR | syscall.IGNCR | syscall.ICRNL | syscall.IXON
	raw.Oflag &^= syscall.OPOST
	raw.Lflag &^= syscall.ECHO | syscall.ECHONL | syscall.ICANON | syscall.ISIG | syscall.IEXTEN
	raw.Cflag &^= syscall.CSIZE | syscall.PARENB
	raw.Cflag |= syscall.CS8
	raw.Cc[syscall.VMIN] = 1
	raw.Cc[syscall.VTIME] = 0
	if err := ioctl(uintptr(fd), syscall.TCSETS, unsafe.Pointer(&raw)); err != nil {
		return nil, fmt.Errorf("tcsets: %w", err)
	}
	return &RawState{fd: fd, orig: orig}, nil
}

// Restore puts the terminal back into its original mode.
func (r *RawState) Restore() {
	if r == nil {
		return
	}
	_ = ioctl(uintptr(r.fd), syscall.TCSETS, unsafe.Pointer(&r.orig))
}

// KeyType identifies a parsed input event.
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
	KeyUnknown
)

// Key is a single parsed input event.
type Key struct {
	Type KeyType
	Rune rune
	Text string
}

// Parser turns raw terminal bytes into Key events. It understands CSI/SS3
// sequences and bracketed paste.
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

// Feed consumes a chunk of terminal bytes and returns any completed events.
func (p *Parser) Feed(chunk []byte, now time.Time) []Key {
	if len(chunk) == 0 {
		return nil
	}
	p.pending = append(p.pending, chunk...)
	var keys []Key
	p.drain(now, &keys)
	return keys
}

// Flush emits a pending lone Escape (or malformed sequence) after a short timeout.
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

// Pending reports whether the parser is waiting for more bytes, and when the
// escape timeout started (zero when no timeout is active).
func (p *Parser) Pending() (bool, time.Time) {
	return len(p.pending) > 0 || p.inPaste, p.escAt
}

func (p *Parser) drain(now time.Time, keys *[]Key) {
	for len(p.pending) > 0 {
		if p.inPaste {
			end := []byte("\x1b[201~")
			idx := indexBytes(p.pending, end)
			if idx < 0 {
				// Keep a possible partial terminator at the tail.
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
				// Bracketed paste start: ESC [ 2 0 0 ~
				if len(p.pending) >= 6 && string(p.pending[:6]) == "\x1b[200~" {
					p.inPaste = true
					p.pending = append(p.pending[:0], p.pending[6:]...)
					p.escAt = time.Time{}
					continue
				}
				// Find final byte in the CSI sequence.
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
						// Malformed: emit Escape and continue after ESC.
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
				// Alt+<key>: treat as Escape followed by the key.
				*keys = append(*keys, Key{Type: KeyEsc})
				p.consume(1)
				p.escAt = time.Time{}
			}
		case b == '\r' || b == '\n':
			p.consume(1)
			// Collapse CRLF into one Enter.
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
