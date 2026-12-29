package store

import (
	"context"
	"fmt"
	"os/exec"
	"strings"
	"sync"

	"github.com/gtk32/moondial/internal/ical"
)

const maxSyncOutputBytes = 64 * 1024 // 64 KiB tail buffer for background sync output

// SyncResult holds the outcome of executing the configured external sync command.
type SyncResult struct {
	Summary string
	Err     error
}

// BuildSyncCommand validates cmd and returns a direct (non-shell) *exec.Cmd
// suitable for interactive execution via Bubble Tea's tea.Exec.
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
	outBuf := &limitedTailBuffer{limit: maxSyncOutputBytes}
	c.Stdout = outBuf
	c.Stderr = outBuf
	detachControllingTTY(c)

	err := c.Run()
	rawOut := outBuf.String()
	lastLine := lastNonEmptyLine(rawOut)

	if err != nil {
		return SyncResult{
			Summary: lastLine,
			Err:     ClassifySyncError(err, rawOut, false),
		}
	}

	return SyncResult{Summary: lastLine}
}

// ClassifySyncError turns raw exit errors and captured stderr/output from
// vdirsyncer into a clear, actionable user-facing error message.
func ClassifySyncError(err error, output string, interactive bool) error {
	if err == nil {
		return nil
	}
	if !interactive && looksLikePromptFailure(output) {
		return fmt.Errorf("sync needs interactive input — set interactive = true under [sync] or use non-interactive password.fetch (e.g. secret-tool/pass)")
	}
	if looksLikeAuthFailure(output) {
		return fmt.Errorf("sync failed: authentication failed (wrong username or password)")
	}
	if lastLine := lastNonEmptyLine(output); lastLine != "" {
		return fmt.Errorf("sync failed: %s", lastLine)
	}
	return fmt.Errorf("sync failed: %w", err)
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

func looksLikeAuthFailure(output string) bool {
	lower := strings.ToLower(output)
	indicators := []string{
		"401",
		"unauthorized",
		"authentication failed",
		"invalid credentials",
		"incorrect password",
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
		if cleaned := ical.SanitizeText(lines[i], false); cleaned != "" {
			return cleaned
		}
	}
	return ""
}

// limitedTailBuffer bounds captured process output to the last limit bytes so
// verbose sync commands cannot exhaust memory while still keeping the final
// error lines intact for classification.
type limitedTailBuffer struct {
	mu    sync.Mutex
	buf   []byte
	limit int
}

func (b *limitedTailBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()

	if b.limit <= 0 {
		return len(p), nil
	}
	if len(p) >= b.limit {
		b.buf = append(b.buf[:0], p[len(p)-b.limit:]...)
		return len(p), nil
	}
	if overflow := len(b.buf) + len(p) - b.limit; overflow > 0 {
		b.buf = append(b.buf[:0], b.buf[overflow:]...)
	}
	b.buf = append(b.buf, p...)
	return len(p), nil
}

func (b *limitedTailBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return string(b.buf)
}
