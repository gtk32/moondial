//go:build !unix

package store

import "os/exec"

func detachControllingTTY(_ *exec.Cmd) {}
