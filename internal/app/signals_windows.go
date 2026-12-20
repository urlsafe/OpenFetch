//go:build windows

package app

import (
	"os"
	"os/signal"

	"openfetch/internal/term"
)

func (a *App) setupSignals() {
	a.winch = nil
	a.termSig = make(chan os.Signal, 2)
	signal.Notify(a.termSig, os.Interrupt)
}

// Windows consoles do not deliver SIGWINCH, so poll the window size each tick.
func (a *App) pollResize() {
	w, h := term.Size()
	if w >= 10 && h >= 4 && (w != a.width || h != a.height) {
		a.handleResize()
	}
}
