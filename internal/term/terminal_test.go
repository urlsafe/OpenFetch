package term

import (
	"testing"
	"time"
)

func TestParserBasicKeys(t *testing.T) {
	p := &Parser{}
	now := time.Now()
	keys := p.Feed([]byte("p?q"), now)
	if len(keys) != 3 {
		t.Fatalf("want 3 keys, got %d", len(keys))
	}
	if keys[0].Rune != 'p' || keys[1].Rune != '?' || keys[2].Rune != 'q' {
		t.Fatalf("unexpected runes: %+v", keys)
	}
}

func TestParserArrowsAndFunctionKeys(t *testing.T) {
	p := &Parser{}
	now := time.Now()
	keys := p.Feed([]byte("\x1b[A\x1b[B\x1b[C\x1b[D\x1b[Z\x1b[3~\t\r"), now)
	want := []KeyType{KeyUp, KeyDown, KeyRight, KeyLeft, KeyShiftTab, KeyDelete, KeyTab, KeyEnter}
	if len(keys) != len(want) {
		t.Fatalf("got %d keys: %+v", len(keys), keys)
	}
	for i, w := range want {
		if keys[i].Type != w {
			t.Errorf("key %d: want %v got %v", i, w, keys[i].Type)
		}
	}
}

func TestParserEscapeTimeout(t *testing.T) {
	p := &Parser{}
	t0 := time.Unix(100, 0)
	if keys := p.Feed([]byte{0x1b}, t0); len(keys) != 0 {
		t.Fatalf("lone ESC must wait for timeout, got %+v", keys)
	}
	if keys := p.Flush(t0.Add(10 * time.Millisecond)); len(keys) != 0 {
		t.Fatalf("ESC flushed too early")
	}
	keys := p.Flush(t0.Add(80 * time.Millisecond))
	if len(keys) != 1 || keys[0].Type != KeyEsc {
		t.Fatalf("expected Escape after timeout, got %+v", keys)
	}
}

func TestParserBracketedPaste(t *testing.T) {
	p := &Parser{}
	now := time.Now()
	chunk := []byte("\x1b[200~/tmp/my photo.png\x1b[201~x")
	keys := p.Feed(chunk, now)
	if len(keys) != 2 {
		t.Fatalf("want paste + rune, got %+v", keys)
	}
	if keys[0].Type != KeyPaste || keys[0].Text != "/tmp/my photo.png" {
		t.Fatalf("bad paste: %+v", keys[0])
	}
	if keys[1].Type != KeyRune || keys[1].Rune != 'x' {
		t.Fatalf("bad trailing key: %+v", keys[1])
	}
}

func TestParserPasteSplitAcrossChunks(t *testing.T) {
	p := &Parser{}
	now := time.Now()
	if keys := p.Feed([]byte("\x1b[200~hello"), now); len(keys) != 0 {
		t.Fatalf("paste should not complete yet: %+v", keys)
	}
	keys := p.Feed([]byte(" world\x1b[201~"), now)
	if len(keys) != 1 || keys[0].Type != KeyPaste || keys[0].Text != "hello world" {
		t.Fatalf("bad split paste: %+v", keys)
	}
}

func TestParserUTF8(t *testing.T) {
	p := &Parser{}
	now := time.Now()
	keys := p.Feed([]byte("привет"), now)
	if len(keys) != 6 {
		t.Fatalf("want 6 runes, got %d", len(keys))
	}
	if keys[0].Rune != 'п' {
		t.Fatalf("unexpected first rune %q", keys[0].Rune)
	}
}
