//go:build windows

package media

import "os/exec"

// configureChild is a no-op on Windows: decoders are killed on close.
func configureChild(cmd *exec.Cmd) {}
