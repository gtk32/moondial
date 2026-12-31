package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/gtk32/moondial/internal/config"
	"github.com/gtk32/moondial/internal/ical"
	"github.com/gtk32/moondial/internal/store"
)

func keySpace() tea.KeyPressMsg {
	return tea.KeyPressMsg(tea.Key{Code: tea.KeySpace, Text: " "})
}

func TestVimStyleUndoForCreateEditAndDelete(t *testing.T) {
	m, _, _ := newDiskBackedTestModel(t)

	// 1. Quick-add creates an event -> 'u' undoes the create (Vim-style).
	m, _ = updateModel(t, m, keyPress("A"))
	for _, ch := range "10:00-11:00 Coffee" {
		m, _ = updateModel(t, m, keyPress(string(ch)))
	}
	m, _ = updateModel(t, m, keyPress("enter"))
	if len(m.selectedDayOccurrences()) != 1 {
		t.Fatalf("expected 1 event after quick-add")
	}

	m, _ = updateModel(t, m, keyPress("u"))
	if len(m.selectedDayOccurrences()) != 0 {
		t.Fatalf("expected 0 events after undoing create")
	}
	if !strings.Contains(m.toast, "Undid create") {
		t.Errorf("expected 'Undid create' toast, got %q", m.toast)
	}

	// 2. Create again, open Edit ('e'), commit updated fields, then undo edit with 'u'.
	m, _ = updateModel(t, m, keyPress("A"))
	for _, ch := range "14:00-15:00 Dentist" {
		m, _ = updateModel(t, m, keyPress(string(ch)))
	}
	m, _ = updateModel(t, m, keyPress("enter"))

	m, _ = updateModel(t, m, keyPress("e"))
	if m.mode != modeForm || m.editingEvent == nil {
		t.Fatalf("expected modeForm with editingEvent set after 'e'")
	}
	if !strings.Contains(stripANSI(m.View().Content), "Edit Event") {
		t.Error("edit overlay did not render 'Edit Event' heading")
	}

	// Simulate completing the edit form cleanly.
	m.eventFormData.Title = "Dentist (Rescheduled)"
	m.eventFormData.StartTime = "16:00"
	m.eventFormData.EndTime = "17:00"
	next, _ := m.commitForm()
	m = next.(Model)

	occs := m.selectedDayOccurrences()
	if len(occs) != 1 || occs[0].Summary != "Dentist (Rescheduled)" || occs[0].Start.Hour() != 16 {
		t.Fatalf("expected updated event, got %+v", occs)
	}

	// Undo edit restores "Dentist" at 14:00.
	m, _ = updateModel(t, m, keyPress("u"))
	occs = m.selectedDayOccurrences()
	if len(occs) != 1 || occs[0].Summary != "Dentist" || occs[0].Start.Hour() != 14 {
		t.Fatalf("expected original event restored after undo edit, got %+v", occs)
	}
	if !strings.Contains(m.toast, "Undid edit") {
		t.Errorf("expected 'Undid edit' toast, got %q", m.toast)
	}
}

func TestLiveSearchAndCalendarFilter(t *testing.T) {
	m := newTestModel(t)
	m.store.Events = append(m.store.Events, ical.Event{
		UID:         "ev-search-target",
		CalendarID:  "work",
		Summary:     "Architecture Review",
		Location:    "Amsterdam HQ",
		Description: "Discuss moonfly neon styling",
		Start:       time.Date(2027, 2, 10, 11, 0, 0, 0, time.UTC),
		End:         time.Date(2027, 2, 10, 12, 0, 0, 0, time.UTC),
	})
	m.refreshCaches()

	// 1. Live search by description keyword ("moonfly") and jump on Enter.
	m, _ = updateModel(t, m, keyPress("/"))
	if m.mode != modeSearch {
		t.Fatalf("mode = %v, want modeSearch", m.mode)
	}
	for _, ch := range "moonfly" {
		m, _ = updateModel(t, m, keyPress(string(ch)))
	}
	if len(m.searchResults) != 1 || m.searchResults[0].UID != "ev-search-target" {
		t.Fatalf("unexpected search results: %+v", m.searchResults)
	}
	if !strings.Contains(stripANSI(m.View().Content), "Architecture Review") {
		t.Error("search overlay missing matching event")
	}

	m, _ = updateModel(t, m, keyPress("enter"))
	if m.mode != modeNormal {
		t.Fatalf("mode after search enter = %v, want modeNormal", m.mode)
	}
	wantDate := time.Date(2027, 2, 10, 0, 0, 0, 0, time.UTC)
	if !m.selectedDay.Equal(wantDate) {
		t.Fatalf("selectedDay = %v, want %v", m.selectedDay, wantDate)
	}

	// 2. Calendar filter ('c'): render overlay, move to "work" (index 1) and toggle hidden with Space.
	m, _ = updateModel(t, m, keyPress("c"))
	if m.mode != modeFilter {
		t.Fatalf("mode = %v, want modeFilter", m.mode)
	}
	filterView := stripANSI(m.View().Content)
	if !strings.Contains(filterView, "Calendars") || !strings.Contains(filterView, "Work") {
		t.Errorf("filter overlay missing expected labels:\n%s", filterView)
	}
	m, _ = updateModel(t, m, keyPress("j"))
	m, _ = updateModel(t, m, keySpace())
	m, _ = updateModel(t, m, keyPress("esc"))

	if len(m.selectedDayOccurrences()) != 0 {
		t.Fatalf("expected work event hidden after filter toggle, got %+v", m.selectedDayOccurrences())
	}

	// Reload ('r') must preserve the user's Hidden calendar toggle.
	m, _ = updateModel(t, m, keyPress("r"))
	if len(m.selectedDayOccurrences()) != 0 {
		t.Fatalf("expected hidden calendar state preserved across reload")
	}
}

func TestSelectionArrowIndicatorInDayPane(t *testing.T) {
	m := newTestModel(t)
	m, _ = updateModel(t, m, tea.WindowSizeMsg{Width: 110, Height: 34})
	m, _ = updateModel(t, m, keyPress("tab")) // focus Day pane

	out := stripANSI(m.View().Content)
	if !strings.Contains(out, "▸") {
		t.Error("expected high-contrast selection arrow '▸' in focused day pane")
	}
	if !strings.Contains(out, "date fmt") {
		t.Error("expected clearer 'date fmt' footer label")
	}
	if !strings.Contains(out, "hjkl/←↓↑→") {
		t.Error("expected arrow indicators next to hjkl in footer")
	}
}

func TestSearchUpcomingDefaultAndPastTabToggle(t *testing.T) {
	m := newTestModel(t)
	// Fixed now is Dec 23, 2026. Add past and future events with the same name
	// plus a past-only recurring series far outside the old 1-year window.
	m.store.Events = append(m.store.Events,
		ical.Event{
			UID:        "checkup-2023",
			CalendarID: "personal",
			Summary:    "Annual Checkup",
			Start:      time.Date(2023, 4, 10, 9, 0, 0, 0, time.UTC),
			End:        time.Date(2023, 4, 10, 10, 0, 0, 0, time.UTC),
		},
		ical.Event{
			UID:        "checkup-2026-past",
			CalendarID: "personal",
			Summary:    "Annual Checkup",
			Start:      time.Date(2026, 11, 5, 9, 0, 0, 0, time.UTC),
			End:        time.Date(2026, 11, 5, 10, 0, 0, 0, time.UTC),
		},
		ical.Event{
			UID:        "checkup-today",
			CalendarID: "personal",
			Summary:    "Annual Checkup",
			Start:      time.Date(2026, 12, 23, 8, 0, 0, 0, time.UTC),
			End:        time.Date(2026, 12, 23, 9, 0, 0, 0, time.UTC),
		},
		ical.Event{
			UID:        "checkup-2027",
			CalendarID: "personal",
			Summary:    "Annual Checkup",
			Start:      time.Date(2027, 2, 14, 14, 0, 0, 0, time.UTC),
			End:        time.Date(2027, 2, 14, 15, 0, 0, 0, time.UTC),
		},
		ical.Event{
			UID:        "checkup-2030",
			CalendarID: "personal",
			Summary:    "Annual Checkup",
			Start:      time.Date(2030, 8, 1, 10, 0, 0, 0, time.UTC),
			End:        time.Date(2030, 8, 1, 11, 0, 0, 0, time.UTC),
		},
		ical.Event{
			UID:        "past-course",
			CalendarID: "personal",
			Summary:    "Go Workshop",
			Start:      time.Date(2026, 10, 1, 18, 0, 0, 0, time.UTC),
			End:        time.Date(2026, 10, 1, 20, 0, 0, 0, time.UTC),
			RRule:      "FREQ=WEEKLY;COUNT=4",
		},
	)
	m.refreshCaches()

	// 1. Default search mode is Upcoming (today + future, ascending).
	m, _ = updateModel(t, m, keyPress("/"))
	for _, ch := range "Checkup" {
		m, _ = updateModel(t, m, keyPress(string(ch)))
	}
	if m.searchPast {
		t.Fatalf("expected searchPast = false by default")
	}
	if len(m.searchResults) != 3 {
		t.Fatalf("upcoming len(searchResults) = %d, want 3: %+v", len(m.searchResults), m.searchResults)
	}
	wantUpcoming := []string{"checkup-today", "checkup-2027", "checkup-2030"}
	for i, uid := range wantUpcoming {
		if m.searchResults[i].UID != uid {
			t.Errorf("upcoming[%d].UID = %q, want %q", i, m.searchResults[i].UID, uid)
		}
	}

	viewUpcoming := stripANSI(m.View().Content)
	if !strings.Contains(viewUpcoming, "Upcoming") || !strings.Contains(viewUpcoming, "Past") {
		t.Errorf("search overlay missing Upcoming/Past tabs:\n%s", viewUpcoming)
	}

	// 2. Press Tab to toggle to Past mode (descending: newest first, including >1 year old).
	m, _ = updateModel(t, m, keyPress("tab"))
	if !m.searchPast {
		t.Fatalf("expected searchPast = true after Tab")
	}
	if len(m.searchResults) != 2 {
		t.Fatalf("past len(searchResults) = %d, want 2: %+v", len(m.searchResults), m.searchResults)
	}
	wantPast := []string{"checkup-2026-past", "checkup-2023"}
	for i, uid := range wantPast {
		if m.searchResults[i].UID != uid {
			t.Errorf("past[%d].UID = %q, want %q", i, m.searchResults[i].UID, uid)
		}
	}

	// 3. Reopening search resets back to Upcoming; past-only recurring series appears only in Past.
	m, _ = updateModel(t, m, keyPress("esc"))
	m, _ = updateModel(t, m, keyPress("/"))
	if m.searchPast {
		t.Fatalf("expected searchPast reset to false when reopening '/'")
	}
	for _, ch := range "Workshop" {
		m, _ = updateModel(t, m, keyPress(string(ch)))
	}
	if len(m.searchResults) != 0 {
		t.Fatalf("expected 0 upcoming results for past-only recurring series, got %+v", m.searchResults)
	}

	m, _ = updateModel(t, m, keyPress("tab"))
	if len(m.searchResults) != 1 {
		t.Fatalf("len(searchResults) in Past = %d, want 1 (latest past occurrence): %+v", len(m.searchResults), m.searchResults)
	}
	// Oct 1 + 3 weeks = Oct 22 (the 4th and latest occurrence).
	if m.searchResults[0].Start.Month() != time.October || m.searchResults[0].Start.Day() != 22 {
		t.Errorf("searchResults[0].Start = %v, want Oct 22", m.searchResults[0].Start)
	}
}

func TestGotoBarRendersPreviewAndError(t *testing.T) {
	m := newTestModel(t)
	m.width = 120
	m.height = 30

	m, _ = updateModel(t, m, keyPress("g"))
	if m.mode != modeGoto {
		t.Fatalf("mode = %v, want modeGoto", m.mode)
	}
	emptyView := stripANSI(m.View().Content)
	if !strings.Contains(emptyView, "Jump to:") {
		t.Errorf("goto bar missing prompt label:\n%s", emptyView)
	}

	for _, ch := range "+1d" {
		m, _ = updateModel(t, m, keyPress(string(ch)))
	}
	validView := stripANSI(m.View().Content)
	if !strings.Contains(validView, "→") {
		t.Errorf("goto bar missing live date preview:\n%s", validView)
	}

	m.gotoInput.SetValue("not-a-date")
	errView := stripANSI(m.View().Content)
	if !strings.Contains(errView, "✗") {
		t.Errorf("goto bar missing error indicator for invalid input:\n%s", errView)
	}
}

func TestEditUTCTimedEventPreservesLocalTimeAndDate(t *testing.T) {
	tests := []struct {
		name      string
		tz        string
		dtStart   string
		dtEnd     string
		nowYear   int
		nowMonth  time.Month
		nowDay    int
		wantDay   int
		wantStart time.Time
	}{
		{
			name:      "Europe/Amsterdam positive offset keeps 14:00-15:00 CET",
			tz:        "Europe/Amsterdam",
			dtStart:   "20261229T130000Z",
			dtEnd:     "20261229T140000Z",
			nowYear:   2026,
			nowMonth:  time.December,
			nowDay:    29,
			wantDay:   29,
			wantStart: time.Date(2026, 12, 29, 13, 0, 0, 0, time.UTC),
		},
		{
			name:      "America/New_York negative offset keeps Dec 29 20:00-21:00 EST",
			tz:        "America/New_York",
			dtStart:   "20261230T010000Z",
			dtEnd:     "20261230T020000Z",
			nowYear:   2026,
			nowMonth:  time.December,
			nowDay:    29,
			wantDay:   29,
			wantStart: time.Date(2026, 12, 30, 1, 0, 0, 0, time.UTC),
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			loc, err := time.LoadLocation(tc.tz)
			if err != nil {
				t.Fatalf("LoadLocation(%q): %v", tc.tz, err)
			}

			calsRoot := filepath.Join(t.TempDir(), "calendars")
			calDir := filepath.Join(calsRoot, "personal")
			if err := os.MkdirAll(calDir, 0o700); err != nil {
				t.Fatalf("mkdir calDir: %v", err)
			}

			ics := strings.Join([]string{
				"BEGIN:VCALENDAR",
				"VERSION:2.0",
				"BEGIN:VEVENT",
				"UID:utc-edit-test",
				"DTSTART:" + tc.dtStart,
				"DTEND:" + tc.dtEnd,
				"SUMMARY:Doctor",
				"END:VEVENT",
				"END:VCALENDAR",
				"",
			}, "\r\n")
			if err := os.WriteFile(filepath.Join(calDir, "utc-edit-test.ics"), []byte(ics), 0o600); err != nil {
				t.Fatalf("write ics: %v", err)
			}

			cfg, err := config.Default()
			if err != nil {
				t.Fatalf("config.Default: %v", err)
			}
			cfg.CalendarsDir = calsRoot

			st, err := store.Load(cfg, loc)
			if err != nil {
				t.Fatalf("store.Load: %v", err)
			}

			fixedNow := time.Date(tc.nowYear, tc.nowMonth, tc.nowDay, 10, 0, 0, 0, loc)
			m, err := NewModel(cfg, st, Options{
				Loc:      loc,
				Now:      func() time.Time { return fixedNow },
				TrashDir: t.TempDir(),
			})
			if err != nil {
				t.Fatalf("NewModel: %v", err)
			}

			m, _ = updateModel(t, m, keyPress("tab"))
			m, _ = updateModel(t, m, keyPress("e"))
			if m.mode != modeForm || m.eventFormData == nil {
				t.Fatalf("expected modeForm after 'e', got mode=%v", m.mode)
			}

			// No-op save via Ctrl+S must keep exact UTC instant and local calendar day.
			m, _ = updateModel(t, m, tea.KeyPressMsg(tea.Key{Code: 's', Mod: tea.ModCtrl}))
			if m.mode != modeNormal {
				t.Fatalf("expected modeNormal after Ctrl+S, got mode=%v (toast=%q)", m.mode, m.toast)
			}
			if len(m.store.Events) != 1 {
				t.Fatalf("len(Events) = %d, want 1", len(m.store.Events))
			}

			gotStart := m.store.Events[0].Start
			if !gotStart.Equal(tc.wantStart) {
				t.Errorf("edited Start = %v (%v), want %v", gotStart.In(loc), gotStart.UTC(), tc.wantStart)
			}
			if gotStart.In(loc).Day() != tc.wantDay {
				t.Errorf("edited local day = %d, want %d", gotStart.In(loc).Day(), tc.wantDay)
			}
		})
	}
}
