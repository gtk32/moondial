package ui

import (
	"bytes"
	"io"
	"os/exec"
)

const maxCapturedStderrBytes = 8 * 1024

// interactiveSyncCmd wraps *exec.Cmd as a Bubble Tea v2 tea.ExecCommand while
// teeing stderr into a bounded buffer so moondial can show real vdirsyncer
// error messages (e.g. 401 auth failure or discover hints) after resuming.
type interactiveSyncCmd struct {
	cmd    *exec.Cmd
	stderr cappedBuffer
}

func newInteractiveSyncCmd(cmd *exec.Cmd) *interactiveSyncCmd {
	return &interactiveSyncCmd{
		cmd:    cmd,
		stderr: cappedBuffer{limit: maxCapturedStderrBytes},
	}
}

func (c *interactiveSyncCmd) Run() error {
	return c.cmd.Run()
}

func (c *interactiveSyncCmd) SetStdin(r io.Reader) {
	c.cmd.Stdin = r
}

func (c *interactiveSyncCmd) SetStdout(w io.Writer) {
	c.cmd.Stdout = w
}

func (c *interactiveSyncCmd) SetStderr(w io.Writer) {
	if w == nil {
		c.cmd.Stderr = &c.stderr
		return
	}
	c.cmd.Stderr = io.MultiWriter(w, &c.stderr)
}

func (c *interactiveSyncCmd) CapturedStderr() string {
	return c.stderr.buf.String()
}

type cappedBuffer struct {
	buf   bytes.Buffer
	limit int
}

func (b *cappedBuffer) Write(p []byte) (int, error) {
	remaining := b.limit - b.buf.Len()
	if remaining > 0 {
		if len(p) > remaining {
			_, _ = b.buf.Write(p[:remaining])
		} else {
			_, _ = b.buf.Write(p)
		}
	}
	return len(p), nil
}
