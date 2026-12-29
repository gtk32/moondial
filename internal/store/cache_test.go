package store

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gtk32/moondial/internal/config"
	"github.com/gtk32/moondial/internal/ical"
)

func TestUpdateEventAndRestoreEditedEvent(t *testing.T) {
	calDir := t.TempDir()
	st := &Store{
		Calendars: []Calendar{
			{ID: "personal", Name: "Personal", Path: calDir, Color: "#ff5189"},
		},
	}

	now := time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)
	created, err := st.CreateEvent("personal", ical.Event{
		Summary:  "Old Title",
		Location: "Old Room",
		Start:    time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC),
		End:      time.Date(2026, 12, 24, 11, 0, 0, 0, time.UTC),
	}, now)
	if err != nil {
		t.Fatalf("CreateEvent: %v", err)
	}

	updated, rec, err := st.UpdateEvent(created, ical.Event{
		Summary:  "New Title",
		Location: "New Room",
		Start:    time.Date(2026, 12, 24, 14, 0, 0, 0, time.UTC),
		End:      time.Date(2026, 12, 24, 15, 30, 0, 0, time.UTC),
	}, now)
	if err != nil {
		t.Fatalf("UpdateEvent: %v", err)
	}
	if updated.UID != created.UID {
		t.Errorf("UID changed: got %q, want %q", updated.UID, created.UID)
	}
	if len(st.Events) != 1 || st.Events[0].Summary != "New Title" {
		t.Fatalf("store events after update: %+v", st.Events)
	}

	// Undo edit restores exact prior state.
	if err := st.RestoreEditedEvent(rec, time.UTC); err != nil {
		t.Fatalf("RestoreEditedEvent: %v", err)
	}
	if len(st.Events) != 1 || st.Events[0].Summary != "Old Title" || st.Events[0].Start.Hour() != 10 {
		t.Fatalf("store events after restore: %+v", st.Events)
	}
}

func TestRunSyncMissingExecutableGivesPolishedError(t *testing.T) {
	res := RunSync(context.Background(), []string{"moondial-nonexistent-sync-tool-xyz", "sync"})
	if res.Err == nil {
		t.Fatal("expected error for missing sync binary, got nil")
	}
	if !strings.Contains(res.Err.Error(), "not installed or configured") {
		t.Errorf("unexpected error message: %v", res.Err)
	}

	if _, err := BuildSyncCommand([]string{"moondial-nonexistent-sync-tool-xyz"}); err == nil {
		t.Error("BuildSyncCommand(missing) expected error, got nil")
	}
	if cmd, err := BuildSyncCommand([]string{"echo", "ok"}); err != nil || cmd == nil {
		t.Errorf("BuildSyncCommand(echo) = (%v, %v), want valid cmd", cmd, err)
	}
	if !looksLikePromptFailure("Error: could not open /dev/tty: No such device or address") {
		t.Error("looksLikePromptFailure should detect /dev/tty error")
	}

	authErr := ClassifySyncError(os.ErrPermission, "error: 401 Client Error: Unauthorized for url", true)
	if !strings.Contains(authErr.Error(), "authentication failed") {
		t.Errorf("ClassifySyncError(401) = %v, want authentication failed", authErr)
	}

	discoverErr := ClassifySyncError(os.ErrPermission, "critical: Detected change in config file, please run `vdirsyncer discover migadu_calendar`.", true)
	if !strings.Contains(discoverErr.Error(), "Detected change in config file") {
		t.Errorf("ClassifySyncError(discover) = %v, want real vdirsyncer line", discoverErr)
	}
}

func TestLoadWithCacheBuildsAndReusesIndex(t *testing.T) {
	root := t.TempDir()
	calDir := filepath.Join(root, "personal")
	cacheDir := t.TempDir()

	if err := os.MkdirAll(calDir, 0o700); err != nil {
		t.Fatalf("mkdir: %v", err)
	}

	icsPath := filepath.Join(calDir, "ev1.ics")
	icsBody := strings.Join([]string{
		"BEGIN:VCALENDAR",
		"VERSION:2.0",
		"BEGIN:VEVENT",
		"UID:cache-ev-1",
		"DTSTART;TZID=Europe/Amsterdam:20261223T090000",
		"DTEND;TZID=Europe/Amsterdam:20261223T100000",
		"SUMMARY:Cached Event",
		"END:VEVENT",
		"END:VCALENDAR",
		"",
	}, "\r\n")
	if err := os.WriteFile(icsPath, []byte(icsBody), 0o600); err != nil {
		t.Fatalf("write ics: %v", err)
	}

	cfg := config.Config{
		CalendarsDir: root,
		Calendars: []config.CalendarConfig{
			{ID: "personal", Name: "Personal", Path: calDir, Color: "#ff5189"},
		},
	}

	// First load builds cache.
	st1, err := LoadWithCache(cfg, time.UTC, cacheDir)
	if err != nil {
		t.Fatalf("LoadWithCache(1): %v", err)
	}
	if len(st1.Events) != 1 || st1.Events[0].Summary != "Cached Event" {
		t.Fatalf("unexpected events on cold load: %+v", st1.Events)
	}
	if _, err := os.Stat(filepath.Join(cacheDir, indexCacheFilename)); err != nil {
		t.Fatalf("expected index.gob to exist: %v", err)
	}

	// Second load hits cache and preserves timezone name.
	st2, err := LoadWithCache(cfg, time.UTC, cacheDir)
	if err != nil {
		t.Fatalf("LoadWithCache(2): %v", err)
	}
	if len(st2.Events) != 1 || st2.Events[0].Start.Location().String() != "Europe/Amsterdam" {
		t.Fatalf("unexpected cached event or tz: %+v", st2.Events)
	}
}

func TestLoadWithCacheInvalidatesOnFallbackTimezoneChange(t *testing.T) {
	root := t.TempDir()
	calDir := filepath.Join(root, "personal")
	cacheDir := t.TempDir()

	if err := os.MkdirAll(calDir, 0o700); err != nil {
		t.Fatalf("mkdir: %v", err)
	}

	// Floating time (no Z, no TZID): must always interpret as 09:00 in the active local timezone.
	icsBody := strings.Join([]string{
		"BEGIN:VCALENDAR",
		"VERSION:2.0",
		"BEGIN:VEVENT",
		"UID:floating-1",
		"DTSTART:20261223T090000",
		"DTEND:20261223T100000",
		"SUMMARY:Morning Coffee",
		"END:VEVENT",
		"END:VCALENDAR",
		"",
	}, "\r\n")
	if err := os.WriteFile(filepath.Join(calDir, "floating.ics"), []byte(icsBody), 0o600); err != nil {
		t.Fatalf("write ics: %v", err)
	}

	cfg := config.Config{
		CalendarsDir: root,
		Calendars: []config.CalendarConfig{
			{ID: "personal", Name: "Personal", Path: calDir, Color: "#ff5189"},
		},
	}

	// Cold load in UTC -> 09:00 UTC.
	stUTC, err := LoadWithCache(cfg, time.UTC, cacheDir)
	if err != nil {
		t.Fatalf("LoadWithCache(UTC): %v", err)
	}
	if len(stUTC.Events) != 1 || stUTC.Events[0].Start.Hour() != 9 {
		t.Fatalf("UTC load = %+v, want 09:00", stUTC.Events)
	}

	// Warm load in Europe/Amsterdam -> cache must invalidate and re-parse as 09:00 CET (not 10:00 CET).
	amsterdam, err := time.LoadLocation("Europe/Amsterdam")
	if err != nil {
		t.Fatalf("LoadLocation: %v", err)
	}
	stAMS, err := LoadWithCache(cfg, amsterdam, cacheDir)
	if err != nil {
		t.Fatalf("LoadWithCache(Amsterdam): %v", err)
	}
	if len(stAMS.Events) != 1 {
		t.Fatalf("len(Events) = %d, want 1", len(stAMS.Events))
	}
	got := stAMS.Events[0].Start
	if got.Location().String() != "Europe/Amsterdam" || got.Hour() != 9 {
		t.Errorf("Amsterdam load Start = %v (loc=%s), want 09:00 Europe/Amsterdam", got, got.Location())
	}
}
