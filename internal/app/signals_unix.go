//go:build !windows

package app

import (
	"os"
	"os/signal"
	"syscall"
)

func (a *App) setupSignals() {
	a.winch = make(chan os.Signal, 2)
	a.termSig = make(chan os.Signal, 2)
	signal.Notify(a.winch, syscall.SIGWINCH)
	signal.Notify(a.termSig, syscall.SIGINT, syscall.SIGTERM, syscall.SIGHUP)
}

func (a *App) pollResize() {}
