package store

import (
	"context"
	"fmt"
	"os/exec"
	"strings"
)

// SyncResult holds the outcome of executing the configured external sync command.
type SyncResult struct {
	Summary string
	Err     error
}

// RunSync executes cmd directly via exec.CommandContext without invoking a shell.
func RunSync(ctx context.Context, cmd []string) SyncResult {
	if len(cmd) == 0 || strings.TrimSpace(cmd[0]) == "" {
		return SyncResult{Err: ErrEmptySyncCommand}
	}

	// #nosec G204 -- user-configured sync command executed directly as arg slice (no shell)
	c := exec.CommandContext(ctx, cmd[0], cmd[1:]...)
	out, err := c.CombinedOutput()
	lastLine := lastNonEmptyLine(string(out))

	if err != nil {
		if lastLine != "" {
			return SyncResult{
				Summary: lastLine,
				Err:     fmt.Errorf("%w: %s", err, lastLine),
			}
		}
		return SyncResult{Err: err}
	}

	return SyncResult{Summary: lastLine}
}

func lastNonEmptyLine(s string) string {
	lines := strings.Split(strings.ReplaceAll(s, "\r\n", "\n"), "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		if trimmed := strings.TrimSpace(lines[i]); trimmed != "" {
			return trimmed
		}
	}
	return ""
}
