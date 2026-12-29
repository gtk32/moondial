package store

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gtk32/moondial/internal/ical"
)

func TestCreateDeleteAndRestoreEvent(t *testing.T) {
	calDir := t.TempDir()
	trashDir := t.TempDir()

	st := &Store{
		Calendars: []Calendar{
			{ID: "personal", Name: "Personal", Path: calDir, Color: "#ff5189"},
			{ID: "holidays", Name: "Holidays", Path: t.TempDir(), Color: "#e3c78a", ReadOnly: true},
		},
	}

	now := time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)
	ev := ical.Event{
		Summary:  "Dentist Appointment",
		Location: "Main Street 12",
		Start:    time.Date(2026, 12, 24, 14, 0, 0, 0, time.UTC),
		End:      time.Date(2026, 12, 24, 15, 0, 0, 0, time.UTC),
	}

	// Read-only calendar must reject creation.
	if _, err := st.CreateEvent("holidays", ev, now); err == nil {
		t.Fatal("CreateEvent on read-only calendar expected error, got nil")
	}

	created, err := st.CreateEvent("personal", ev, now)
	if err != nil {
		t.Fatalf("CreateEvent() unexpected error: %v", err)
	}
	if created.UID == "" || created.FilePath == "" {
		t.Fatalf("expected generated UID and FilePath, got %+v", created)
	}

	// Verify file permissions are private (0600).
	info, err := os.Stat(created.FilePath)
	if err != nil {
		t.Fatalf("stat created file: %v", err)
	}
	if perm := info.Mode().Perm(); perm != 0o600 {
		t.Errorf("created .ics permissions = %o, want 0600", perm)
	}

	// Verify protected event cannot be deleted.
	protectedEv := created
	protectedEv.Protected = true
	if _, err := st.DeleteEvent(protectedEv, trashDir); err == nil {
		t.Fatal("DeleteEvent on protected event expected error, got nil")
	}

	// Delete safely into trash.
	rec, err := st.DeleteEvent(created, trashDir)
	if err != nil {
		t.Fatalf("DeleteEvent() unexpected error: %v", err)
	}
	if _, err := os.Stat(created.FilePath); !os.IsNotExist(err) {
		t.Errorf("expected original .ics to be moved out of calendar dir")
	}
	if _, err := os.Stat(rec.TrashPath); err != nil {
		t.Errorf("expected trashed .ics at %q: %v", rec.TrashPath, err)
	}
	if len(st.Events) != 0 {
		t.Fatalf("len(st.Events) after delete = %d, want 0", len(st.Events))
	}

	// Restore from trash (session undo).
	if err := st.RestoreEvent(rec, time.UTC); err != nil {
		t.Fatalf("RestoreEvent() unexpected error: %v", err)
	}
	if len(st.Events) != 1 || st.Events[0].Summary != "Dentist Appointment" {
		t.Fatalf("unexpected events after restore: %+v", st.Events)
	}
	if _, err := os.Stat(created.FilePath); err != nil {
		t.Errorf("expected restored .ics at %q: %v", created.FilePath, err)
	}
}

func TestWatcherDebouncesICSChanges(t *testing.T) {
	dir := t.TempDir()
	w, err := NewWatcher([]string{dir}, 40*time.Millisecond)
	if err != nil {
		t.Fatalf("NewWatcher: %v", err)
	}
	defer func() { _ = w.Close() }()

	// Writing a .tmp- file should be ignored.
	if err := os.WriteFile(filepath.Join(dir, ".tmp-ignore"), []byte("x"), 0o600); err != nil {
		t.Fatalf("write tmp: %v", err)
	}

	// Writing a real .ics file should trigger a debounced signal.
	if err := os.WriteFile(filepath.Join(dir, "demo.ics"), []byte("BEGIN:VCALENDAR\r\nEND:VCALENDAR\r\n"), 0o600); err != nil {
		t.Fatalf("write ics: %v", err)
	}

	select {
	case <-w.Events():
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for watcher notification")
	}
}

func TestRunSync(t *testing.T) {
	if res := RunSync(context.Background(), nil); res.Err == nil {
		t.Error("RunSync(nil) expected error, got nil")
	}
	if res := RunSync(context.Background(), []string{"   "}); res.Err == nil {
		t.Error("RunSync(blank) expected error, got nil")
	}

	// Execute a safe non-shell command ("echo").
	res := RunSync(context.Background(), []string{"echo", "synced ok"})
	if res.Err != nil {
		t.Fatalf("RunSync(echo) unexpected error: %v", res.Err)
	}
	if res.Summary != "synced ok" {
		t.Errorf("RunSync summary = %q, want %q", res.Summary, "synced ok")
	}
}

func TestUpdateEventIncrementsSequenceAndPreservesExtraProps(t *testing.T) {
	calDir := t.TempDir()
	icsPath := filepath.Join(calDir, "client-ev.ics")
	origICS := strings.Join([]string{
		"BEGIN:VCALENDAR",
		"VERSION:2.0",
		"BEGIN:VEVENT",
		"UID:client-ev",
		"SEQUENCE:2",
		"DTSTART:20261224T100000Z",
		"DTEND:20261224T110000Z",
		"SUMMARY:Original Title",
		"CATEGORIES:Work",
		"URL:https://example.com/room",
		"CLASS:PRIVATE",
		"TRANSP:TRANSPARENT",
		"END:VEVENT",
		"END:VCALENDAR",
		"",
	}, "\r\n")
	if err := os.WriteFile(icsPath, []byte(origICS), 0o600); err != nil {
		t.Fatalf("write orig ics: %v", err)
	}

	parsed, err := ical.Parse(strings.NewReader(origICS), time.UTC)
	if err != nil || len(parsed) != 1 {
		t.Fatalf("Parse() = (%d, %v), want 1 event", len(parsed), err)
	}
	oldEv := parsed[0]
	oldEv.CalendarID = "personal"
	oldEv.FilePath = icsPath

	st := &Store{
		Calendars: []Calendar{{ID: "personal", Name: "Personal", Path: calDir}},
		Events:    []ical.Event{oldEv},
	}

	now := time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)
	edited := oldEv
	edited.Summary = "Updated Title"
	updated, _, err := st.UpdateEvent(oldEv, edited, now)
	if err != nil {
		t.Fatalf("UpdateEvent() error: %v", err)
	}
	if updated.Sequence != 3 {
		t.Errorf("updated.Sequence = %d, want 3", updated.Sequence)
	}

	diskBytes, err := os.ReadFile(icsPath)
	if err != nil {
		t.Fatalf("ReadFile() error: %v", err)
	}
	diskStr := string(diskBytes)
	for _, want := range []string{
		"SEQUENCE:3\r\n",
		"CATEGORIES:Work\r\n",
		"URL:https://example.com/room\r\n",
		"CLASS:PRIVATE\r\n",
		"TRANSP:TRANSPARENT\r\n",
	} {
		if !strings.Contains(diskStr, want) {
			t.Errorf("updated .ics missing %q:\n%s", want, diskStr)
		}
	}
}
