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

func TestLoadWithCacheSkipsWriteOnCleanHitAndRewritesOnDirty(t *testing.T) {
	root := t.TempDir()
	calDir := filepath.Join(root, "personal")
	cacheDir := t.TempDir()
	cachePath := filepath.Join(cacheDir, indexCacheFilename)

	if err := os.MkdirAll(calDir, 0o700); err != nil {
		t.Fatalf("mkdir: %v", err)
	}

	cfg := config.Config{
		CalendarsDir: root,
		Calendars: []config.CalendarConfig{
			{ID: "personal", Name: "Personal", Path: calDir, Color: "#ff5189"},
		},
	}

	fixedPast := time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)
	stampCache := func() os.FileInfo {
		t.Helper()
		if err := os.Chtimes(cachePath, fixedPast, fixedPast); err != nil {
			t.Fatalf("chtimes index.gob: %v", err)
		}
		info, err := os.Stat(cachePath)
		if err != nil {
			t.Fatalf("stat index.gob: %v", err)
		}
		return info
	}

	assertUnchanged := func(step string, before os.FileInfo) {
		t.Helper()
		after, err := os.Stat(cachePath)
		if err != nil {
			t.Fatalf("%s: stat index.gob: %v", step, err)
		}
		if !os.SameFile(before, after) || !after.ModTime().Equal(fixedPast) {
			t.Fatalf("%s: expected index.gob untouched on clean hit (sameFile=%v modTime=%v)",
				step, os.SameFile(before, after), after.ModTime())
		}
	}

	assertRewritten := func(step string, before os.FileInfo) {
		t.Helper()
		after, err := os.Stat(cachePath)
		if err != nil {
			t.Fatalf("%s: stat index.gob: %v", step, err)
		}
		if os.SameFile(before, after) {
			t.Fatalf("%s: expected atomic rewrite of index.gob (new inode), but file was untouched", step)
		}
	}

	makeICS := func(uid, summary string) []byte {
		return []byte(strings.Join([]string{
			"BEGIN:VCALENDAR",
			"VERSION:2.0",
			"BEGIN:VEVENT",
			"UID:" + uid,
			"DTSTART:20261223T090000Z",
			"DTEND:20261223T100000Z",
			"SUMMARY:" + summary,
			"END:VEVENT",
			"END:VCALENDAR",
			"",
		}, "\r\n"))
	}

	// 1. Empty calendar: cold load creates index.gob; warm load skips rewrite.
	if _, err := LoadWithCache(cfg, time.UTC, cacheDir); err != nil {
		t.Fatalf("cold empty LoadWithCache: %v", err)
	}
	before := stampCache()
	if _, err := LoadWithCache(cfg, time.UTC, cacheDir); err != nil {
		t.Fatalf("warm empty LoadWithCache: %v", err)
	}
	assertUnchanged("empty warm hit", before)

	// 2. Adding ev1.ics rewrites index.gob; subsequent warm load skips rewrite.
	ev1Path := filepath.Join(calDir, "ev1.ics")
	if err := os.WriteFile(ev1Path, makeICS("ev-1", "First"), 0o600); err != nil {
		t.Fatalf("write ev1: %v", err)
	}
	st, err := LoadWithCache(cfg, time.UTC, cacheDir)
	if err != nil || len(st.Events) != 1 || st.Events[0].Summary != "First" {
		t.Fatalf("after add ev1: st=%+v err=%v", st, err)
	}
	assertRewritten("add ev1", before)

	before = stampCache()
	if _, err := LoadWithCache(cfg, time.UTC, cacheDir); err != nil {
		t.Fatalf("warm hit ev1: %v", err)
	}
	assertUnchanged("warm hit ev1", before)

	// 3. Modifying ev1.ics rewrites index.gob; subsequent warm load skips rewrite.
	if err := os.WriteFile(ev1Path, makeICS("ev-1", "First Updated"), 0o600); err != nil {
		t.Fatalf("modify ev1: %v", err)
	}
	futureMod := time.Now().Add(10 * time.Second)
	if err := os.Chtimes(ev1Path, futureMod, futureMod); err != nil {
		t.Fatalf("chtimes ev1: %v", err)
	}
	st, err = LoadWithCache(cfg, time.UTC, cacheDir)
	if err != nil || len(st.Events) != 1 || st.Events[0].Summary != "First Updated" {
		t.Fatalf("after modify ev1: st=%+v err=%v", st, err)
	}
	assertRewritten("modify ev1", before)

	// 4. Adding ev2.ics and then deleting it each rewrite index.gob once, then settle.
	before = stampCache()
	ev2Path := filepath.Join(calDir, "ev2.ics")
	if err := os.WriteFile(ev2Path, makeICS("ev-2", "Second"), 0o600); err != nil {
		t.Fatalf("write ev2: %v", err)
	}
	st, err = LoadWithCache(cfg, time.UTC, cacheDir)
	if err != nil || len(st.Events) != 2 {
		t.Fatalf("after add ev2: len=%d err=%v", len(st.Events), err)
	}
	assertRewritten("add ev2", before)

	before = stampCache()
	if err := os.Remove(ev2Path); err != nil {
		t.Fatalf("remove ev2: %v", err)
	}
	st, err = LoadWithCache(cfg, time.UTC, cacheDir)
	if err != nil || len(st.Events) != 1 {
		t.Fatalf("after delete ev2: len=%d err=%v", len(st.Events), err)
	}
	assertRewritten("delete ev2", before)

	before = stampCache()
	if _, err := LoadWithCache(cfg, time.UTC, cacheDir); err != nil {
		t.Fatalf("post-delete warm hit: %v", err)
	}
	assertUnchanged("post-delete warm hit", before)

	// 5. Corrupt index.gob and fallback timezone change both rewrite cleanly, then settle.
	if err := os.WriteFile(cachePath, []byte("not-a-valid-gob"), 0o600); err != nil {
		t.Fatalf("corrupt cache: %v", err)
	}
	before = stampCache()
	if _, err := LoadWithCache(cfg, time.UTC, cacheDir); err != nil {
		t.Fatalf("recover corrupt cache: %v", err)
	}
	assertRewritten("corrupt cache recovery", before)

	before = stampCache()
	amsterdam, err := time.LoadLocation("Europe/Amsterdam")
	if err != nil {
		t.Fatalf("LoadLocation: %v", err)
	}
	if _, err := LoadWithCache(cfg, amsterdam, cacheDir); err != nil {
		t.Fatalf("tz change load: %v", err)
	}
	assertRewritten("timezone change", before)

	before = stampCache()
	if _, err := LoadWithCache(cfg, amsterdam, cacheDir); err != nil {
		t.Fatalf("warm hit after tz change: %v", err)
	}
	assertUnchanged("warm hit after tz change", before)
}
