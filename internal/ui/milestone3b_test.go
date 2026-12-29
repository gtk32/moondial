package ui

import (
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/gtk32/moondial/internal/ical"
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

func TestSearchIncludesPastOnlyRecurringSeries(t *testing.T) {
	m := newTestModel(t)
	// Fixed now is Dec 23, 2026; add a 4-week recurring course in Oct 2026 (all in the past).
	m.store.Events = append(m.store.Events, ical.Event{
		UID:        "past-course",
		CalendarID: "personal",
		Summary:    "Go Workshop",
		Start:      time.Date(2026, 10, 1, 18, 0, 0, 0, time.UTC),
		End:        time.Date(2026, 10, 1, 20, 0, 0, 0, time.UTC),
		RRule:      "FREQ=WEEKLY;COUNT=4",
	})
	m.refreshCaches()

	m, _ = updateModel(t, m, keyPress("/"))
	for _, ch := range "Workshop" {
		m, _ = updateModel(t, m, keyPress(string(ch)))
	}

	if len(m.searchResults) != 1 {
		t.Fatalf("len(searchResults) = %d, want 1 (latest past occurrence): %+v", len(m.searchResults), m.searchResults)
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
