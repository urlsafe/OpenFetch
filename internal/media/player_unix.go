//go:build !windows

package media

import (
	"os/exec"
	"syscall"
)

// configureChild makes the decoder exit if OpenFetch dies.
func configureChild(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Pdeathsig: syscall.SIGKILL}
}
