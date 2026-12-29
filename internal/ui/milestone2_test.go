package ui

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/gtk32/moondial/internal/config"
	"github.com/gtk32/moondial/internal/datefmt"
	"github.com/gtk32/moondial/internal/ical"
	"github.com/gtk32/moondial/internal/store"
)

func newDiskBackedTestModel(t *testing.T) (Model, string, string) {
	t.Helper()
	fixedNow := time.Date(2026, time.December, 23, 16, 43, 0, 0, time.UTC)
	calDir := t.TempDir()
	trashDir := t.TempDir()

	cfg, err := config.Default()
	if err != nil {
		t.Fatalf("config.Default: %v", err)
	}
	cfg.DateFormat = string(datefmt.PresetNL)
	cfg.DefaultCalendar = "personal"

	st := &store.Store{
		Calendars: []store.Calendar{
			{ID: "personal", Name: "Personal", Path: calDir, Color: "#ff5189"},
			{ID: "holidays", Name: "Holidays", Path: t.TempDir(), Color: "#e3c78a", ReadOnly: true},
		},
	}

	m, err := NewModel(cfg, st, Options{
		Now:      func() time.Time { return fixedNow },
		Loc:      time.UTC,
		TrashDir: trashDir,
		Reload: func() (*store.Store, error) {
			return st, nil
		},
		SyncFunc: func(_ context.Context) store.SyncResult {
			return store.SyncResult{Summary: "synced"}
		},
	})
	if err != nil {
		t.Fatalf("NewModel: %v", err)
	}
	return m, calDir, trashDir
}

func TestQuickAddDetailDeleteAndUndoFlow(t *testing.T) {
	m, calDir, _ := newDiskBackedTestModel(t)

	// 1. Quick-add an event via 'A'.
	m, _ = updateModel(t, m, keyPress("A"))
	if m.mode != modeQuickAdd {
		t.Fatalf("mode = %v, want modeQuickAdd", m.mode)
	}
	for _, ch := range "14:00-15:00 Dentist @Personal" {
		m, _ = updateModel(t, m, keyPress(string(ch)))
	}
	m, _ = updateModel(t, m, keyPress("enter"))

	if m.mode != modeNormal {
		t.Fatalf("mode after quickadd = %v, want modeNormal", m.mode)
	}
	if !strings.Contains(m.toast, "Created in [Personal]") {
		t.Fatalf("unexpected toast: %q", m.toast)
	}
	occs := m.selectedDayOccurrences()
	if len(occs) != 1 || occs[0].Summary != "Dentist" {
		t.Fatalf("expected 1 Dentist occurrence, got %+v", occs)
	}

	// Verify .ics file was written in calDir.
	entries, err := os.ReadDir(calDir)
	if err != nil || len(entries) != 1 {
		t.Fatalf("expected 1 .ics file in calDir, got %d (err=%v)", len(entries), err)
	}

	// 2. Open event detail overlay via Enter and close with Esc.
	m, _ = updateModel(t, m, keyPress("enter"))
	if m.mode != modeDetail {
		t.Fatalf("mode = %v, want modeDetail", m.mode)
	}
	if !strings.Contains(m.View().Content, "Dentist") {
		t.Error("detail overlay missing event summary")
	}
	m, _ = updateModel(t, m, keyPress("esc"))
	if m.mode != modeNormal {
		t.Fatalf("mode after esc = %v, want modeNormal", m.mode)
	}

	// 3. Delete with confirmation ('d' -> 'y') moves file to trash.
	m, _ = updateModel(t, m, keyPress("d"))
	if m.mode != modeConfirmDelete {
		t.Fatalf("mode = %v, want modeConfirmDelete", m.mode)
	}
	if !strings.Contains(m.View().Content, "Delete Event?") {
		t.Error("delete confirmation overlay missing prompt")
	}
	m, _ = updateModel(t, m, keyPress("y"))
	if m.mode != modeNormal {
		t.Fatalf("mode after delete = %v, want modeNormal", m.mode)
	}
	if len(m.selectedDayOccurrences()) != 0 {
		t.Fatalf("expected 0 occurrences after delete")
	}

	// 4. Undo ('u') restores the deleted event cleanly.
	m, _ = updateModel(t, m, keyPress("u"))
	if len(m.selectedDayOccurrences()) != 1 || m.selectedDayOccurrences()[0].Summary != "Dentist" {
		t.Fatalf("expected Dentist restored after undo, got %+v", m.selectedDayOccurrences())
	}
	if !strings.Contains(m.toast, "Restored") {
		t.Errorf("expected Restored toast, got %q", m.toast)
	}
}

func TestProtectedEventBlocksDeleteAndSyncFlow(t *testing.T) {
	m, _, _ := newDiskBackedTestModel(t)

	// Add a protected external event to the store directly.
	m.store.Events = append(m.store.Events, ical.Event{
		UID:        "ext-1",
		CalendarID: "personal",
		FilePath:   "/tmp/fake.ics",
		Summary:    "External Invite",
		Start:      time.Date(2026, 12, 23, 10, 0, 0, 0, time.UTC),
		End:        time.Date(2026, 12, 23, 11, 0, 0, 0, time.UTC),
		Protected:  true,
	})
	m.refreshCaches()

	// Attempting to delete must stay in modeNormal and show an error toast.
	m, _ = updateModel(t, m, keyPress("d"))
	if m.mode != modeNormal || !m.toastErr {
		t.Fatalf("expected protected delete to be blocked (mode=%v toastErr=%v toast=%q)", m.mode, m.toastErr, m.toast)
	}

	// Open huh/v2 form ('a') and cancel with Esc.
	m, _ = updateModel(t, m, keyPress("a"))
	if m.mode != modeForm || m.eventForm == nil {
		t.Fatalf("expected modeForm after 'a'")
	}
	if m.View().Content == "" {
		t.Error("form overlay rendered empty content")
	}
	m, _ = updateModel(t, m, keyPress("esc"))
	if m.mode != modeNormal || m.eventForm != nil {
		t.Fatalf("expected Esc to cancel form cleanly")
	}

	// Trigger async sync ('S') and deliver syncDoneMsg (success & error).
	m, _ = updateModel(t, m, keyPress("S"))
	if !m.syncing {
		t.Fatal("expected syncing=true after 'S'")
	}
	m, _ = updateModel(t, m, syncDoneMsg{res: store.SyncResult{Summary: "ok"}})
	if m.syncing || m.lastSynced.IsZero() {
		t.Fatalf("expected sync completion to clear syncing and set lastSynced")
	}

	m, _ = updateModel(t, m, syncDoneMsg{res: store.SyncResult{Err: errors.New("network down")}})
	if !m.toastErr || !strings.Contains(m.toast, "network down") {
		t.Errorf("expected error toast on sync failure, got %q", m.toast)
	}
}

func TestBuildEventFromForm(t *testing.T) {
	base := time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)
	f, err := datefmt.New(datefmt.PresetNL, "", "", true)
	if err != nil {
		t.Fatalf("datefmt.New: %v", err)
	}

	ev, err := buildEventFromForm(&eventFormData{
		Title:     "Team Lunch 🍜",
		Date:      "+1d",
		AllDay:    false,
		StartTime: "12:00",
		EndTime:   "13:30",
		Repeat:    "FREQ=WEEKLY",
		Location:  "Bistro",
		Notes:     "Bring appetite",
	}, base, f)
	if err != nil {
		t.Fatalf("buildEventFromForm unexpected error: %v", err)
	}
	if ev.Start.Day() != 24 || ev.Start.Hour() != 12 || ev.End.Hour() != 13 || ev.RRule != "FREQ=WEEKLY" {
		t.Errorf("unexpected form event: %+v", ev)
	}

	// All-day event ignores StartTime/EndTime cleanly.
	allDayEv, err := buildEventFromForm(&eventFormData{
		Title:  "Offsite",
		Date:   "25-12-2026",
		AllDay: true,
	}, base, f)
	if err != nil {
		t.Fatalf("buildEventFromForm(allday) error: %v", err)
	}
	if !allDayEv.AllDay || allDayEv.Start.Day() != 25 || allDayEv.End.Day() != 26 {
		t.Errorf("unexpected all-day event: %+v", allDayEv)
	}
}

func TestDetailAndToastBlockTerminalEscapeInjection(t *testing.T) {
	m, _, _ := newDiskBackedTestModel(t)
	osc52 := "\x1b]52;c;cHduZWQ=\x07"

	// 1. Detail modal with unsanitized RRule must not emit OSC 52 sequences.
	m.store.Events = append(m.store.Events, ical.Event{
		UID:        "evil-1",
		CalendarID: "personal",
		Summary:    "Invite",
		Start:      time.Date(2026, 12, 23, 10, 0, 0, 0, time.UTC),
		End:        time.Date(2026, 12, 23, 11, 0, 0, 0, time.UTC),
		RRule:      "X-EVIL=" + osc52 + "RAW",
	})
	m.refreshCaches()

	m, _ = updateModel(t, m, keyPress("enter"))
	if m.mode != modeDetail {
		t.Fatalf("mode = %v, want modeDetail", m.mode)
	}
	if strings.Contains(m.View().Content, "]52;c;") || strings.Contains(m.View().Content, "\x07") {
		t.Errorf("detail view leaked OSC 52 sequence")
	}

	// 2. Sync failure toast with OSC 52 must be sanitized before rendering.
	m, _ = updateModel(t, m, keyPress("esc"))
	m, _ = updateModel(t, m, syncDoneMsg{
		res: store.SyncResult{Err: errors.New("remote: " + osc52 + "failed")},
	})
	if strings.Contains(m.toast, "\x1b") || strings.Contains(m.toast, "\x07") {
		t.Errorf("m.toast leaked escape sequence: %q", m.toast)
	}
	if strings.Contains(m.View().Content, "]52;c;") || strings.Contains(m.View().Content, "\x07") {
		t.Errorf("footer toast view leaked OSC 52 sequence")
	}
}

func TestEditMultiDayAllDayPreservesSpan(t *testing.T) {
	m, _, _ := newDiskBackedTestModel(t)
	now := m.now()

	orig := ical.Event{
		UID:        "vacation-5d",
		CalendarID: "personal",
		Summary:    "Winter Vacation",
		Start:      time.Date(2026, 12, 23, 0, 0, 0, 0, time.UTC),
		End:        time.Date(2026, 12, 28, 0, 0, 0, 0, time.UTC),
		AllDay:     true,
	}

	_, data := newEditEventForm(orig, now, m.formatter, m.theme, 100)
	if data.AllDaySpanDays != 5 {
		t.Fatalf("AllDaySpanDays = %d, want 5", data.AllDaySpanDays)
	}

	// Edit title only -> must keep 5-day span (Dec 23..28).
	data.Title = "Winter Vacation Updated"
	edited, err := buildEventFromForm(data, now, m.formatter)
	if err != nil {
		t.Fatalf("buildEventFromForm(title edit) error: %v", err)
	}
	wantEnd := time.Date(2026, 12, 28, 0, 0, 0, 0, time.UTC)
	if !edited.End.Equal(wantEnd) {
		t.Errorf("edited.End = %v, want %v", edited.End, wantEnd)
	}

	// Shift start date forward by 1 day -> entire 5-day span shifts to Dec 24..29.
	data.Date = "24-12-2026"
	shifted, err := buildEventFromForm(data, now, m.formatter)
	if err != nil {
		t.Fatalf("buildEventFromForm(date shift) error: %v", err)
	}
	wantShiftedEnd := time.Date(2026, 12, 29, 0, 0, 0, 0, time.UTC)
	if !shifted.End.Equal(wantShiftedEnd) {
		t.Errorf("shifted.End = %v, want %v", shifted.End, wantShiftedEnd)
	}
}

func TestQuickAddPreviewMatchesActiveEventDayInListView(t *testing.T) {
	m, _, _ := newDiskBackedTestModel(t)
	m.width = 140
	m.height = 40

	// Seed two events: Dec 23 (selectedDay) and Dec 26.
	m.store.Events = append(m.store.Events,
		ical.Event{
			UID:        "ev-23",
			CalendarID: "personal",
			Summary:    "Today Event",
			Start:      time.Date(2026, 12, 23, 9, 0, 0, 0, time.UTC),
			End:        time.Date(2026, 12, 23, 10, 0, 0, 0, time.UTC),
		},
		ical.Event{
			UID:        "ev-26",
			CalendarID: "personal",
			Summary:    "Later Event",
			Start:      time.Date(2026, 12, 26, 9, 0, 0, 0, time.UTC),
			End:        time.Date(2026, 12, 26, 10, 0, 0, 0, time.UTC),
		},
	)
	m.refreshCaches()

	// Switch to List view ('3') and move cursor down onto Dec 26 event.
	m, _ = updateModel(t, m, keyPress("3"))
	m, _ = updateModel(t, m, keyPress("j"))
	if m.activeEventDay().Day() != 26 {
		t.Fatalf("activeEventDay().Day() = %d, want 26", m.activeEventDay().Day())
	}

	// Open Quick-Add and type a new event; preview must show Dec 26 ("26-12-2026").
	m, _ = updateModel(t, m, keyPress("A"))
	for _, ch := range "14:00-15:00 Coffee" {
		m, _ = updateModel(t, m, keyPress(string(ch)))
	}
	view := m.View().Content
	if !strings.Contains(view, "26-12-2026") {
		t.Errorf("Quick-Add preview missing active target date 26-12-2026:\n%s", view)
	}

	// Press Enter -> saved event must land on Dec 26 matching the preview.
	m, _ = updateModel(t, m, keyPress("enter"))
	dec26 := m.store.OccurrencesOnDay(time.Date(2026, 12, 26, 0, 0, 0, 0, time.UTC), time.UTC)
	found := false
	for _, occ := range dec26 {
		if occ.Summary == "Coffee" {
			found = true
			break
		}
	}
	if !found {
		t.Errorf("expected Quick-Add event 'Coffee' on Dec 26, got %+v", dec26)
	}
}

func TestDefaultEventTimeRangeLateNight(t *testing.T) {
	tests := []struct {
		hour      int
		min       int
		wantStart string
		wantEnd   string
	}{
		{hour: 0, min: 15, wantStart: "01:00", wantEnd: "02:00"},
		{hour: 16, min: 43, wantStart: "17:00", wantEnd: "18:00"},
		{hour: 21, min: 30, wantStart: "22:00", wantEnd: "23:00"},
		{hour: 22, min: 15, wantStart: "23:00", wantEnd: "23:59"},
		{hour: 23, min: 15, wantStart: "23:00", wantEnd: "23:59"},
		{hour: 23, min: 59, wantStart: "23:00", wantEnd: "23:59"},
	}

	for _, tc := range tests {
		now := time.Date(2026, 12, 23, tc.hour, tc.min, 0, 0, time.UTC)
		gotStart, gotEnd := defaultEventTimeRange(now)
		if gotStart != tc.wantStart || gotEnd != tc.wantEnd {
			t.Errorf("defaultEventTimeRange(%02d:%02d) = (%q, %q), want (%q, %q)",
				tc.hour, tc.min, gotStart, gotEnd, tc.wantStart, tc.wantEnd)
		}
	}
}

func TestValidateHHMMAndInteractiveSyncCmd(t *testing.T) {
	if err := validateHHMM("09:30"); err != nil {
		t.Errorf("validateHHMM(09:30) unexpected error: %v", err)
	}
	if err := validateHHMM("25:99"); err == nil {
		t.Error("validateHHMM(25:99) expected error, got nil")
	}

	// cappedBuffer truncates cleanly at limit without error.
	cb := cappedBuffer{limit: 5}
	n, err := cb.Write([]byte("hello world"))
	if err != nil || n != 11 {
		t.Fatalf("cappedBuffer.Write = (%d, %v), want (11, nil)", n, err)
	}
	if got := cb.buf.String(); got != "hello" {
		t.Errorf("cappedBuffer content = %q, want %q", got, "hello")
	}

	// interactiveSyncCmd wires stdin/stdout/stderr and captures stderr output.
	var stdout, stderr bytes.Buffer
	syncCmd := newInteractiveSyncCmd(exec.Command("ls", "/nonexistent-moondial-test-path-xyz"))
	syncCmd.SetStdin(strings.NewReader(""))
	syncCmd.SetStdout(&stdout)
	syncCmd.SetStderr(&stderr)
	if err := syncCmd.Run(); err == nil {
		t.Fatal("expected non-zero exit from ls on nonexistent path")
	}
	if syncCmd.CapturedStderr() == "" || stderr.Len() == 0 {
		t.Errorf("expected stderr to be both captured (%q) and teed (%q)", syncCmd.CapturedStderr(), stderr.String())
	}
}
