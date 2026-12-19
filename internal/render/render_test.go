package render

import (
	"bytes"
	"strings"
	"testing"
)

func TestBufferTextAndTruncate(t *testing.T) {
	b := NewBuffer(12, 2, Hex("#000000"))
	b.Text(0, 0, "hello", Hex("#ffffff"), Hex("#000000"), 0)
	if got := b.Get(1, 0).Ch; got != 'e' {
		t.Fatalf("unexpected cell %q", got)
	}
	if got := Truncate("abcdef", 4); got != "abc…" {
		t.Errorf("Truncate = %q", got)
	}
	if got := MiddleTruncate("abcdefghij", 6); RuneLen(got) != 6 || !strings.Contains(got, "…") {
		t.Errorf("MiddleTruncate = %q", got)
	}
}

func TestCardTitlesAndBorders(t *testing.T) {
	thBg := Hex("#060912")
	b := NewBuffer(40, 8, thBg)
	pan := Hex("#0b1222")
	DrawCardStyled(b, 0, 0, 30, 6, pan, thBg, Hex("#334455"),
		[]Span{Sp("TITLE", Hex("#3ee8ff"), thBg, Bold)},
		[]Span{Sp("LIVE", Hex("#4be39a"), thBg, 0)}, BoxRounded)
	if b.Get(0, 0).Ch != '╭' || b.Get(29, 0).Ch != '╮' || b.Get(0, 5).Ch != '╰' || b.Get(29, 5).Ch != '╯' {
		t.Fatalf("rounded corners missing: %q %q %q %q", b.Get(0, 0).Ch, b.Get(29, 0).Ch, b.Get(0, 5).Ch, b.Get(29, 5).Ch)
	}
	row := ""
	for x := 0; x < 30; x++ {
		row += string(b.Get(x, 0).Ch)
	}
	if !strings.Contains(row, "TITLE") || !strings.Contains(row, "LIVE") {
		t.Fatalf("titles missing from border: %q", row)
	}
	if b.Get(1, 1).BG != pan {
		t.Errorf("interior not filled with panel colour")
	}
	DrawCardStyled(b, 0, 0, 10, 4, pan, thBg, thBg, nil, nil, BoxDouble)
	if b.Get(0, 0).Ch != '╔' || b.Get(9, 3).Ch != '╝' {
		t.Errorf("double border not applied")
	}
}

func TestHalfBlocksAndSnapshot(t *testing.T) {
	b := NewBuffer(2, 1, Hex("#000000"))
	pix := []Color{Hex("#ff0000"), Hex("#00ff00"), Hex("#0000ff"), Hex("#ffffff")}
	DrawHalfBlocks(b, 0, 0, 2, 1, pix, 2)
	if c := b.Get(1, 0); c.Ch != '▀' || c.FG != Hex("#00ff00") || c.BG != Hex("#ffffff") {
		t.Fatalf("half-block mapping wrong: %+v", c)
	}
	plain := Snapshot(b, false)
	if strings.TrimSpace(plain) != "▀▀" {
		t.Fatalf("plain snapshot = %q", plain)
	}
	ansi := Snapshot(b, true)
	if !strings.Contains(ansi, "\x1b[") || !strings.Contains(ansi, "▀") {
		t.Fatalf("colour snapshot malformed")
	}
}

func TestScreenDiff(t *testing.T) {
	s := NewScreen(10, 2)
	s.Sync = false
	a := NewBuffer(10, 2, Hex("#000000"))
	a.Text(0, 0, "abc", Hex("#ffffff"), Hex("#000000"), 0)
	var out bytes.Buffer
	s.Draw(a, &out)
	first := out.String()
	if !strings.Contains(first, "abc") {
		t.Fatalf("initial draw missing text: %q", first)
	}
	out.Reset()
	s.Draw(a, &out)
	if out.Len() != 0 {
		t.Fatalf("identical frame should produce no output, got %q", out.String())
	}
	b := NewBuffer(10, 2, Hex("#000000"))
	copy(b.Cells, a.Cells)
	b.Set(1, 0, 'Z', Hex("#ff0000"), Hex("#000000"), 0)
	s.Draw(b, &out)
	diff := out.String()
	if !strings.Contains(diff, "Z") || strings.Contains(diff, "abc") {
		t.Fatalf("diff should only contain the changed cell: %q", diff)
	}
}

func TestHBarPrecision(t *testing.T) {
	b := NewBuffer(10, 1, Hex("#000000"))
	HBar(b, 0, 0, 10, 0.0, Hex("#ff0000"), Hex("#222222"), Hex("#000000"))
	for x := 0; x < 10; x++ {
		if b.Get(x, 0).Ch != '─' {
			t.Fatalf("empty bar expected track char at %d, got %q", x, b.Get(x, 0).Ch)
		}
	}
	HBar(b, 0, 0, 10, 0.5, Hex("#ff0000"), Hex("#222222"), Hex("#000000"))
	if b.Get(4, 0).Ch != '█' || b.Get(5, 0).Ch != '─' {
		t.Fatalf("half bar wrong: %q %q", b.Get(4, 0).Ch, b.Get(5, 0).Ch)
	}
	HBar(b, 0, 0, 10, 0.26, Hex("#ff0000"), Hex("#222222"), Hex("#000000"))
	if b.Get(2, 0).Ch != '▋' {
		t.Fatalf("fractional block wrong at cell 2: %q", b.Get(2, 0).Ch)
	}
}
