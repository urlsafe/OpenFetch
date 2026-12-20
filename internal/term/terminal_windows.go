//go:build windows

package term

import (
	"fmt"
	"os"
	"syscall"
	"unsafe"
)

var (
	kernel32                       = syscall.NewLazyDLL("kernel32.dll")
	procGetConsoleMode             = kernel32.NewProc("GetConsoleMode")
	procSetConsoleMode             = kernel32.NewProc("SetConsoleMode")
	procGetConsoleScreenBufferInfo = kernel32.NewProc("GetConsoleScreenBufferInfo")
)

const (
	enableProcessedInput      = 0x0001
	enableLineInput           = 0x0002
	enableEchoInput           = 0x0004
	enableWindowInput         = 0x0008
	enableMouseInput          = 0x0010
	enableInsertMode          = 0x0020
	enableQuickEditMode       = 0x0040
	enableExtendedFlags       = 0x0080
	enableVirtualTerminalIn   = 0x0200
	enableProcessedOutput     = 0x0001
	enableWrapAtEOLOutput     = 0x0002
	enableVirtualTerminalProc = 0x0004
)

type coord struct {
	X, Y int16
}

type smallRect struct {
	Left, Top, Right, Bottom int16
}

type consoleScreenBufferInfo struct {
	Size              coord
	CursorPosition    coord
	Attributes        uint16
	Window            smallRect
	MaximumWindowSize coord
}

func getConsoleMode(fd uintptr) (uint32, error) {
	var mode uint32
	r1, _, e1 := procGetConsoleMode.Call(fd, uintptr(unsafe.Pointer(&mode)))
	if r1 == 0 {
		if e1 != syscall.Errno(0) {
			return 0, e1
		}
		return 0, syscall.EINVAL
	}
	return mode, nil
}

func setConsoleMode(fd uintptr, mode uint32) error {
	r1, _, e1 := procSetConsoleMode.Call(fd, uintptr(mode))
	if r1 == 0 {
		if e1 != syscall.Errno(0) {
			return e1
		}
		return syscall.EINVAL
	}
	return nil
}

// GetSize
func GetSize(fd int) (int, int, error) {
	var info consoleScreenBufferInfo
	r1, _, e1 := procGetConsoleScreenBufferInfo.Call(uintptr(fd), uintptr(unsafe.Pointer(&info)))
	if r1 == 0 {
		if e1 != syscall.Errno(0) {
			return 0, 0, e1
		}
		return 0, 0, syscall.EINVAL
	}
	w := int(info.Window.Right-info.Window.Left) + 1
	h := int(info.Window.Bottom-info.Window.Top) + 1
	return w, h, nil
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
	_, err := getConsoleMode(uintptr(fd))
	return err == nil
}

// RawState
type RawState struct {
	inFd    uintptr
	inOrig  uint32
	outFd   uintptr
	outOrig uint32
}

// MakeRaw
func MakeRaw(fd int) (*RawState, error) {
	orig, err := getConsoleMode(uintptr(fd))
	if err != nil {
		return nil, fmt.Errorf("get console mode: %w", err)
	}
	raw := orig
	raw &^= enableEchoInput | enableLineInput | enableProcessedInput |
		enableMouseInput | enableWindowInput | enableQuickEditMode | enableInsertMode
	raw |= enableVirtualTerminalIn | enableExtendedFlags
	if err := setConsoleMode(uintptr(fd), raw); err != nil {
		return nil, fmt.Errorf("set console mode: %w", err)
	}
	st := &RawState{inFd: uintptr(fd), inOrig: orig}

	outFd := uintptr(os.Stdout.Fd())
	if om, err := getConsoleMode(outFd); err == nil {
		vm := om | enableProcessedOutput | enableVirtualTerminalProc
		if setConsoleMode(outFd, vm) == nil {
			st.outFd, st.outOrig = outFd, om
		}
	}
	return st, nil
}

// Restore
func (r *RawState) Restore() {
	if r == nil {
		return
	}
	_ = setConsoleMode(r.inFd, r.inOrig)
	if r.outFd != 0 {
		_ = setConsoleMode(r.outFd, r.outOrig)
	}
}
