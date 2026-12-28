// Package notify implements one-shot desktop reminder delivery (moondial --notify)
// backed by RFC 5545 VALARM triggers and notify-send, designed to be run via
// a lightweight systemd --user timer or cron job.
package notify

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/gtk32/moondial/internal/datefmt"
	"github.com/gtk32/moondial/internal/ical"
	"github.com/gtk32/moondial/internal/store"
)

const (
	stateFilename   = "notified.json"
	fireGraceWindow = 5 * time.Minute
	stateRetention  = 7 * 24 * time.Hour
)

// Sender delivers a desktop notification with a title and body.
type Sender func(ctx context.Context, title, body string) error

// NotifySend invokes the system notify-send binary directly (never via a shell)
// using "--" to prevent option injection from untrusted event summaries.
func NotifySend(ctx context.Context, title, body string) error {
	bin, err := exec.LookPath("notify-send")
	if err != nil {
		return fmt.Errorf("notify-send not found in PATH: %w", err)
	}
	// #nosec G204 -- invokes resolved notify-send directly with "--" argument delimiter
	cmd := exec.CommandContext(ctx, bin, "--app-name=moondial", "--", title, body)
	if out, err := cmd.CombinedOutput(); err != nil {
		msg := strings.TrimSpace(string(out))
		if msg != "" {
			return fmt.Errorf("notify-send failed: %w: %s", err, msg)
		}
		return fmt.Errorf("notify-send failed: %w", err)
	}
	return nil
}

// Run evaluates VALARM triggers across all visible calendars at time now,
// delivers due notifications via send, and records sent keys in cacheDir to
// prevent duplicate popups across repeated timer runs.
func Run(
	ctx context.Context,
	st *store.Store,
	f datefmt.Formatter,
	cacheDir string,
	now time.Time,
	send Sender,
) (int, error) {
	if st == nil {
		return 0, nil
	}
	if send == nil {
		send = NotifySend
	}

	sentMap := loadNotifiedState(cacheDir, now)
	occs := st.OccurrencesInRange(now.Add(-24*time.Hour), now.Add(48*time.Hour), now.Location(), false)

	sentCount := 0
	dirty := false

	for _, occ := range occs {
		if occ.Reminder == "" {
			continue
		}
		offset, ok := ical.ParseReminderDuration(occ.Reminder)
		if !ok {
			continue
		}

		fireAt := occ.Start.Add(offset)
		elapsed := now.Sub(fireAt)
		if elapsed < 0 || elapsed > fireGraceWindow {
			continue
		}

		key := dedupKey(occ)
		if _, already := sentMap[key]; already {
			continue
		}

		title, body := formatNotification(occ, f)
		if err := send(ctx, title, body); err != nil {
			if dirty {
				saveNotifiedState(cacheDir, sentMap)
			}
			return sentCount, err
		}

		sentMap[key] = now.Unix()
		sentCount++
		dirty = true
	}

	if dirty {
		saveNotifiedState(cacheDir, sentMap)
	}
	return sentCount, nil
}

func formatNotification(occ ical.Occurrence, f datefmt.Formatter) (string, string) {
	title := strings.TrimSpace(occ.Summary)
	if title == "" {
		title = "Calendar Reminder"
	}

	var parts []string
	if occ.AllDay {
		parts = append(parts, f.LongDate(occ.Start)+" (All day)")
	} else {
		parts = append(parts, f.TimeRange(occ.Start, occ.End))
	}
	if loc := strings.TrimSpace(occ.Location); loc != "" {
		parts = append(parts, loc)
	}
	return title, strings.Join(parts, " · ")
}

func dedupKey(occ ical.Occurrence) string {
	return fmt.Sprintf("%s|%s|%d|%s", occ.CalendarID, occ.UID, occ.Start.Unix(), occ.Reminder)
}

func loadNotifiedState(cacheDir string, now time.Time) map[string]int64 {
	out := make(map[string]int64)
	if strings.TrimSpace(cacheDir) == "" {
		return out
	}

	path, err := store.SafeJoin(cacheDir, stateFilename)
	if err != nil {
		return out
	}
	data, err := os.ReadFile(path) // #nosec G304 -- SafeJoin verified inside cacheDir
	if err != nil {
		return out
	}

	var raw map[string]int64
	if err := json.Unmarshal(data, &raw); err != nil {
		return out
	}

	cutoff := now.Add(-stateRetention).Unix()
	for k, ts := range raw {
		if ts >= cutoff {
			out[k] = ts
		}
	}
	return out
}

func saveNotifiedState(cacheDir string, state map[string]int64) {
	if strings.TrimSpace(cacheDir) == "" {
		return
	}
	if err := os.MkdirAll(cacheDir, 0o700); err != nil {
		return
	}
	dst, err := store.SafeJoin(cacheDir, stateFilename)
	if err != nil {
		return
	}
	data, err := json.Marshal(state)
	if err != nil {
		return
	}

	tmp := filepath.Join(filepath.Clean(cacheDir), ".tmp-notified")
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return
	}
	if err := os.Rename(tmp, dst); err != nil {
		_ = os.Remove(tmp)
	}
}
