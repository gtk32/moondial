package notify

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gtk32/moondial/internal/datefmt"
	"github.com/gtk32/moondial/internal/ical"
	"github.com/gtk32/moondial/internal/store"
)

func TestRunTriggersDueAlarmsAndDeduplicates(t *testing.T) {
	now := time.Date(2026, time.December, 23, 13, 46, 0, 0, time.UTC)
	cacheDir := t.TempDir()
	f, err := datefmt.New(datefmt.PresetNL, "", "", true)
	if err != nil {
		t.Fatalf("datefmt.New: %v", err)
	}

	st := &store.Store{
		Calendars: []store.Calendar{
			{ID: "personal", Name: "Personal", Color: "#ff5189"},
		},
		Events: []ical.Event{
			{
				// Starts at 14:00 with -15m reminder -> fires at 13:45 (1m ago -> DUE!)
				UID:        "ev-due",
				CalendarID: "personal",
				Summary:    "☕ Dentist",
				Location:   "Main Street",
				Start:      time.Date(2026, 12, 23, 14, 0, 0, 0, time.UTC),
				End:        time.Date(2026, 12, 23, 15, 0, 0, 0, time.UTC),
				Reminder:   "-PT15M",
			},
			{
				// Starts at 16:00 with -15m reminder -> fires at 15:45 (not due yet)
				UID:        "ev-later",
				CalendarID: "personal",
				Summary:    "Later Meeting",
				Start:      time.Date(2026, 12, 23, 16, 0, 0, 0, time.UTC),
				End:        time.Date(2026, 12, 23, 17, 0, 0, 0, time.UTC),
				Reminder:   "-PT15M",
			},
			{
				// Fires at 12:45 (61m ago -> outside 5m grace window)
				UID:        "ev-stale",
				CalendarID: "personal",
				Summary:    "Past Meeting",
				Start:      time.Date(2026, 12, 23, 13, 0, 0, 0, time.UTC),
				End:        time.Date(2026, 12, 23, 13, 30, 0, 0, time.UTC),
				Reminder:   "-PT15M",
			},
		},
	}

	type delivered struct {
		title string
		body  string
	}
	var got []delivered
	send := func(_ context.Context, title, body string) error {
		got = append(got, delivered{title: title, body: body})
		return nil
	}

	count, err := Run(context.Background(), st, f, cacheDir, now, send)
	if err != nil {
		t.Fatalf("Run(1) error: %v", err)
	}
	if count != 1 || len(got) != 1 {
		t.Fatalf("Run(1) sent = %d (%+v), want 1", count, got)
	}
	if got[0].title != "☕ Dentist" || !strings.Contains(got[0].body, "14:00 – 15:00") || !strings.Contains(got[0].body, "Main Street") {
		t.Errorf("unexpected notification payload: %+v", got[0])
	}

	// Second run 1 minute later must NOT duplicate the same notification.
	count2, err := Run(context.Background(), st, f, cacheDir, now.Add(time.Minute), send)
	if err != nil {
		t.Fatalf("Run(2) error: %v", err)
	}
	if count2 != 0 || len(got) != 1 {
		t.Fatalf("Run(2) duplicated notification: count=%d total=%d", count2, len(got))
	}
}

func TestSaveNotifiedStateDoesNotFollowDanglingTempSymlink(t *testing.T) {
	now := time.Date(2026, time.December, 23, 13, 46, 0, 0, time.UTC)
	cacheDir := t.TempDir()
	outsideDir := t.TempDir()
	pwnTarget := filepath.Join(outsideDir, "pwn.json")

	// Plant a dangling symlink at the old predictable temp filename.
	if err := os.Symlink(pwnTarget, filepath.Join(cacheDir, ".tmp-notified")); err != nil {
		t.Fatalf("symlink: %v", err)
	}

	f, err := datefmt.New(datefmt.PresetNL, "", "", true)
	if err != nil {
		t.Fatalf("datefmt.New: %v", err)
	}
	st := &store.Store{
		Calendars: []store.Calendar{{ID: "personal", Name: "Personal"}},
		Events: []ical.Event{{
			UID:        "ev-due",
			CalendarID: "personal",
			Summary:    "Standup",
			Start:      time.Date(2026, 12, 23, 14, 0, 0, 0, time.UTC),
			End:        time.Date(2026, 12, 23, 14, 30, 0, 0, time.UTC),
			Reminder:   "-PT15M",
		}},
	}

	noop := func(_ context.Context, _, _ string) error { return nil }
	if _, err := Run(context.Background(), st, f, cacheDir, now, noop); err != nil {
		t.Fatalf("Run() error: %v", err)
	}

	if _, err := os.Stat(pwnTarget); !os.IsNotExist(err) {
		t.Fatalf("dangling .tmp-notified symlink was followed outside cacheDir (stat err=%v)", err)
	}
	if _, err := os.Stat(filepath.Join(cacheDir, stateFilename)); err != nil {
		t.Fatalf("expected %s to be written safely inside cacheDir: %v", stateFilename, err)
	}
}

func TestRunTriggersWeeklyLookaheadAndReturnsStateSaveErrors(t *testing.T) {
	now := time.Date(2026, time.December, 23, 14, 1, 0, 0, time.UTC)
	cacheDir := t.TempDir()
	f, err := datefmt.New(datefmt.PresetNL, "", "", true)
	if err != nil {
		t.Fatalf("datefmt.New: %v", err)
	}

	// Event starts 7 days from now with -P1W reminder -> due at 14:00 (1m ago).
	st := &store.Store{
		Calendars: []store.Calendar{{ID: "personal", Name: "Personal"}},
		Events: []ical.Event{{
			UID:        "ev-week-ahead",
			CalendarID: "personal",
			Summary:    "Flight Check-in",
			Start:      time.Date(2026, 12, 30, 14, 0, 0, 0, time.UTC),
			End:        time.Date(2026, 12, 30, 15, 0, 0, 0, time.UTC),
			Reminder:   "-P1W",
		}},
	}

	noop := func(_ context.Context, _, _ string) error { return nil }
	count, err := Run(context.Background(), st, f, cacheDir, now, noop)
	if err != nil {
		t.Fatalf("Run(-P1W) error: %v", err)
	}
	if count != 1 {
		t.Fatalf("Run(-P1W) sent = %d, want 1", count)
	}

	// Empty cacheDir must return an explicit state-save error rather than silently duplicating.
	if _, err := Run(context.Background(), st, f, "", now, noop); err == nil {
		t.Fatal("Run(empty cacheDir) expected error, got nil")
	}
}

func TestFormatNotificationEscapesPangoMarkupInBody(t *testing.T) {
	f, err := datefmt.New(datefmt.PresetNL, "", "", true)
	if err != nil {
		t.Fatalf("datefmt.New: %v", err)
	}

	occ := ical.Occurrence{
		Summary:  "Coffee & Sync <Team>",
		Location: `Room <3 & <a href="https://evil.example">Click</a>`,
		Start:    time.Date(2026, 12, 23, 14, 0, 0, 0, time.UTC),
		End:      time.Date(2026, 12, 23, 15, 0, 0, 0, time.UTC),
	}

	title, body := formatNotification(occ, f)
	if title != "Coffee & Sync <Team>" {
		t.Errorf("title should remain plain text per Freedesktop spec, got %q", title)
	}
	wantBody := `14:00 – 15:00 · Room &lt;3 &amp; &lt;a href="https://evil.example"&gt;Click&lt;/a&gt;`
	if body != wantBody {
		t.Errorf("body = %q, want %q", body, wantBody)
	}
}
