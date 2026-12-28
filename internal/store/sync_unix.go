//go:build unix

package store

import (
	"os/exec"
	"syscall"
)

// detachControllingTTY puts the child process in a new session with no
// controlling terminal so tools like vdirsyncer's "prompt" fail immediately
// instead of hanging while the TUI owns /dev/tty.
func detachControllingTTY(c *exec.Cmd) {
	c.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
}
