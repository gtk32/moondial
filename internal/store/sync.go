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

// BuildSyncCommand validates cmd and returns a direct (non-shell) *exec.Cmd
// suitable for interactive execution via Bubble Tea's tea.ExecProcess.
func BuildSyncCommand(cmd []string) (*exec.Cmd, error) {
	if len(cmd) == 0 || strings.TrimSpace(cmd[0]) == "" {
		return nil, ErrEmptySyncCommand
	}

	bin := strings.TrimSpace(cmd[0])
	if _, err := exec.LookPath(bin); err != nil {
		return nil, fmt.Errorf("sync unavailable: %q is not installed or configured", bin)
	}

	// #nosec G204 -- user-configured sync command executed directly as arg slice (no shell)
	return exec.Command(bin, cmd[1:]...), nil
}

// RunSync executes cmd directly via exec.CommandContext without invoking a shell.
// It detaches the child from the controlling TTY so non-interactive background
// sync fails fast with a helpful message instead of hanging on password prompts.
func RunSync(ctx context.Context, cmd []string) SyncResult {
	if len(cmd) == 0 || strings.TrimSpace(cmd[0]) == "" {
		return SyncResult{Err: ErrEmptySyncCommand}
	}

	bin := strings.TrimSpace(cmd[0])
	if _, err := exec.LookPath(bin); err != nil {
		return SyncResult{
			Err: fmt.Errorf("sync unavailable: %q is not installed or configured", bin),
		}
	}

	// #nosec G204 -- user-configured sync command executed directly as arg slice (no shell)
	c := exec.CommandContext(ctx, bin, cmd[1:]...)
	c.Stdin = nil
	detachControllingTTY(c)

	out, err := c.CombinedOutput()
	rawOut := string(out)
	lastLine := lastNonEmptyLine(rawOut)

	if err != nil {
		if looksLikePromptFailure(rawOut) {
			return SyncResult{
				Summary: lastLine,
				Err:     fmt.Errorf("sync needs interactive input — set interactive = true under [sync] or use non-interactive password.fetch (e.g. secret-tool/pass)"),
			}
		}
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

func looksLikePromptFailure(output string) bool {
	lower := strings.ToLower(output)
	indicators := []string{
		"/dev/tty",
		"eoferror",
		"inappropriate ioctl",
		"no such device or address",
		"can not control echo",
		"password:",
	}
	for _, needle := range indicators {
		if strings.Contains(lower, needle) {
			return true
		}
	}
	return false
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
