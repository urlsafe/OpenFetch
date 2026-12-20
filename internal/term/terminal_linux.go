//go:build linux

// Package term implements raw terminal access and key sequence parsing.
package term

import (
	"fmt"
	"os"
	"syscall"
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

// GetSize
func GetSize(fd int) (int, int, error) {
	var ws winsize
	if err := ioctl(uintptr(fd), syscall.TIOCGWINSZ, unsafe.Pointer(&ws)); err != nil {
		return 0, 0, err
	}
	return int(ws.Col), int(ws.Row), nil
}

// Size
func Size() (int, int) {
	w, h, err := GetSize(int(os.Stdout.Fd()))
	if err != nil || w <= 0 || h <= 0 {
		return 120, 36
	}
	return w, h
}

// IsTerminal
func IsTerminal(fd int) bool {
	var t syscall.Termios
	return ioctl(uintptr(fd), syscall.TCGETS, unsafe.Pointer(&t)) == nil
}

// RawState
type RawState struct {
	fd   int
	orig syscall.Termios
}

// MakeRaw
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

// Restore
func (r *RawState) Restore() {
	if r == nil {
		return
	}
	_ = ioctl(uintptr(r.fd), syscall.TCSETS, unsafe.Pointer(&r.orig))
}
