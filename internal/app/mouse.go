package app

import (
	"math"

	"openfetch/internal/term"
)

type hitRect struct {
	kind           string
	key            string
	x0, y0, x1, y1 int
	trackX, trackW int
}

func (a *App) addHit(h hitRect) { a.hits = append(a.hits, h) }

func (a *App) hitAt(x, y int, kind string) *hitRect {
	for i := len(a.hits) - 1; i >= 0; i-- {
		h := &a.hits[i]
		if h.kind == kind && x >= h.x0 && x <= h.x1 && y >= h.y0 && y <= h.y1 {
			return h
		}
	}
	return nil
}

func (a *App) mouseOver(x0, y0, x1, y1 int) bool {
	return a.mouseInside && a.mouseX >= x0 && a.mouseX <= x1 && a.mouseY >= y0 && a.mouseY <= y1
}

func absInt(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

func (a *App) updateSeekFrac(x int) {
	w := a.seekHit.trackW
	if w <= 1 {
		return
	}
	frac := float64(x-a.seekHit.trackX) / float64(w-1)
	if frac < 0 {
		frac = 0
	}
	if frac > 1 {
		frac = 1
	}
	a.seekFrac = frac
}

func (a *App) simulateKey(key string) {
	switch key {
	case "Tab":
		a.handleKey(term.Key{Type: term.KeyTab})
	case "Space":
		a.handleKey(term.Key{Type: term.KeyRune, Rune: ' '})
	case "←/→":
		a.handleKey(term.Key{Type: term.KeyRight})
	case "Esc":
		a.handleKey(term.Key{Type: term.KeyEsc})
	case "Enter":
		a.handleKey(term.Key{Type: term.KeyEnter})
	case "+/-":
		a.handleKey(term.Key{Type: term.KeyRune, Rune: '+'})
	case "Ctrl+U":
		a.handleKey(term.Key{Type: term.KeyCtrlU})
	default:
		for _, r := range key {
			a.handleKey(term.Key{Type: term.KeyRune, Rune: r})
		}
	}
}

// handleMouse: buttons, drag, zoom, seek
func (a *App) handleMouse(ev term.MouseEvent) {
	a.mouseX, a.mouseY = ev.X, ev.Y
	a.mouseInside = true
	if a.modalKind != ModalNone {
		a.handleMouseModal(ev)
		return
	}
	if ev.Wheel != 0 {
		if a.hitAt(ev.X, ev.Y, "stage") != nil {
			if ev.Wheel > 0 {
				a.zoom = math.Min(1.35, a.zoom*1.07)
			} else {
				a.zoom = math.Max(0.68, a.zoom/1.07)
			}
		} else if a.hitAt(ev.X, ev.Y, "player") != nil && a.ms != nil && a.ms.Player != nil {
			if ev.Wheel > 0 {
				a.ms.Player.SeekBy(5)
			} else {
				a.ms.Player.SeekBy(-5)
			}
		}
		return
	}
	if ev.Motion {
		if a.seekDragging {
			a.updateSeekFrac(ev.X)
			return
		}
		if a.dragStage && ev.Btn == 0 {
			if dx := ev.X - a.dragLastX; dx != 0 {
				a.viewYaw += float64(dx) * 0.045
				a.dragLastX = ev.X
				a.dragMoved = true
			}
			return
		}
		if a.dragPlayer && ev.Btn == 0 && absInt(ev.X-a.dragLastX) > 2 {
			a.dragMoved = true
		}
		return
	}
	if ev.Press && ev.Btn == 0 {
		if hit := a.hitAt(ev.X, ev.Y, "key"); hit != nil {
			a.simulateKey(hit.key)
			return
		}
		if hit := a.hitAt(ev.X, ev.Y, "seek"); hit != nil && a.ms != nil && a.ms.Player != nil && a.ms.Meta.Duration > 0 {
			a.seekDragging = true
			a.seekHit = *hit
			a.updateSeekFrac(ev.X)
			return
		}
		if a.hitAt(ev.X, ev.Y, "stage") != nil {
			a.dragStage = true
			a.dragMoved = false
			a.dragLastX = ev.X
			return
		}
		if a.hitAt(ev.X, ev.Y, "player") != nil && a.ms != nil && a.ms.Player != nil {
			a.dragPlayer = true
			a.dragMoved = false
			a.dragLastX = ev.X
		}
		return
	}
	if ev.Release {
		if a.seekDragging {
			a.seekDragging = false
			if a.ms != nil && a.ms.Player != nil && a.ms.Meta.Duration > 0 {
				a.ms.Player.SeekTo(a.seekFrac * a.ms.Meta.Duration)
			}
			return
		}
		if a.dragStage {
			moved := a.dragMoved
			a.dragStage, a.dragMoved = false, false
			if !moved {
				a.togglePause()
			}
			return
		}
		if a.dragPlayer {
			moved := a.dragMoved
			a.dragPlayer, a.dragMoved = false, false
			if !moved && a.ms != nil && a.ms.Player != nil {
				a.ms.Player.TogglePause()
				if a.ms.Player.Paused() {
					a.pushToast("Playback paused", 0)
				} else {
					a.pushToast("Playback resumed", 0)
				}
			}
		}
	}
}

func (a *App) handleMouseModal(ev term.MouseEvent) {
	if ev.Wheel != 0 || ev.Motion {
		return
	}
	if !ev.Press {
		return
	}
	if a.modalKind == ModalLoading {
		return
	}
	inside := ev.X >= a.modalX && ev.X < a.modalX+a.modalW && ev.Y >= a.modalY && ev.Y < a.modalY+a.modalH
	if !inside {
		a.modalKind = ModalNone
		return
	}
	if a.modalKind == ModalInput {
		if hit := a.hitAt(ev.X, ev.Y, "modal_key"); hit != nil {
			switch hit.key {
			case "Enter":
				a.submitInput()
			case "Tab":
				a.completeInputPath()
			case "Ctrl+U":
				a.input.Text = a.input.Text[:0]
				a.input.Cursor = 0
				a.input.Err = ""
			case "Esc":
				a.modalKind = ModalNone
			}
		}
	}
}
