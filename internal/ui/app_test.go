package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/gtk32/moondial/internal/config"
	"github.com/gtk32/moondial/internal/datefmt"
	"github.com/gtk32/moondial/internal/ical"
	"github.com/gtk32/moondial/internal/store"
)

func keyPress(text string) tea.KeyPressMsg {
	switch text {
	case "enter":
		return tea.KeyPressMsg(tea.Key{Code: tea.KeyEnter})
	case "esc":
		return tea.KeyPressMsg(tea.Key{Code: tea.KeyEscape})
	case "tab":
		return tea.KeyPressMsg(tea.Key{Code: tea.KeyTab})
	default:
		runes := []rune(text)
		return tea.KeyPressMsg(tea.Key{Code: runes[0], Text: text})
	}
}

func newTestModel(t *testing.T) Model {
	t.Helper()
	fixedNow := time.Date(2026, time.December, 23, 16, 43, 0, 0, time.UTC)

	cfg, err := config.Default()
	if err != nil {
		t.Fatalf("config.Default: %v", err)
	}
	cfg.DateFormat = string(datefmt.PresetNL)

	st := &store.Store{
		Calendars: []store.Calendar{
			{ID: "personal", Name: "Personal", Icon: "󰋜", Color: "#ff5189"},
			{ID: "work", Name: "Work", Icon: "󰃖", Color: "#79dac8"},
		},
		Events: []ical.Event{
			{
				UID:        "ev-allday",
				CalendarID: "personal",
				Summary:    "Winter Holiday 🎄",
				Start:      time.Date(2026, 12, 23, 0, 0, 0, 0, time.UTC),
				End:        time.Date(2026, 12, 24, 0, 0, 0, 0, time.UTC),
				AllDay:     true,
			},
			{
				UID:        "ev-1",
				CalendarID: "work",
				Summary:    "Standup",
				Location:   "Jitsi",
				Start:      time.Date(2026, 12, 23, 14, 0, 0, 0, time.UTC),
				End:        time.Date(2026, 12, 23, 15, 30, 0, 0, time.UTC),
				Protected:  true,
			},
			{
				UID:        "ev-2",
				CalendarID: "personal",
				Summary:    "Dentist",
				Start:      time.Date(2026, 12, 23, 15, 0, 0, 0, time.UTC),
				End:        time.Date(2026, 12, 23, 16, 0, 0, 0, time.UTC),
			},
		},
	}

	m, err := NewModel(cfg, st, Options{
		Now: func() time.Time { return fixedNow },
		Loc: time.UTC,
		Reload: func() (*store.Store, error) {
			return st, nil
		},
	})
	if err != nil {
		t.Fatalf("NewModel: %v", err)
	}
	return m
}

func updateModel(t *testing.T, m Model, msg tea.Msg) (Model, tea.Cmd) {
	t.Helper()
	next, cmd := m.Update(msg)
	typed, ok := next.(Model)
	if !ok {
		t.Fatalf("Update returned unexpected model type %T", next)
	}
	return typed, cmd
}

func TestViewAndInitialRender(t *testing.T) {
	m := newTestModel(t)
	m, _ = updateModel(t, m, tea.WindowSizeMsg{Width: 110, Height: 34})

	v := m.View()
	if !v.AltScreen {
		t.Error("expected View().AltScreen = true")
	}
	if v.WindowTitle != "moondial" {
		t.Errorf("View().WindowTitle = %q, want moondial", v.WindowTitle)
	}

	content := v.Content
	for _, want := range []string{"December 2026", "Winter Holiday", "Standup", "Dentist", "overlap", "16:43"} {
		if !strings.Contains(content, want) {
			t.Errorf("initial split view missing %q", want)
		}
	}

	// Narrow terminal switches cleanly without panicking.
	m, _ = updateModel(t, m, tea.WindowSizeMsg{Width: 70, Height: 24})
	if narrow := m.View().Content; !strings.Contains(narrow, "December 2026") {
		t.Error("narrow view missing month title")
	}
}

func TestMonthLegendWrapsMultipleCalendars(t *testing.T) {
	m := newTestModel(t)
	m.store.Calendars = append(m.store.Calendars,
		store.Calendar{ID: "holidays", Name: "Holidays", Icon: "󰃰", Color: "#e3c78a", ReadOnly: true},
		store.Calendar{ID: "projects", Name: "Projects", Icon: "󰏗", Color: "#ae81ff"},
	)
	m, _ = updateModel(t, m, tea.WindowSizeMsg{Width: 110, Height: 34})

	out := stripANSI(m.View().Content)
	for _, want := range []string{"Personal", "Work", "Holidays", "Projects"} {
		if !strings.Contains(out, want) {
			t.Errorf("wrapped month legend missing %q", want)
		}
	}
}

func TestNavigationAndPresetCycling(t *testing.T) {
	m := newTestModel(t)

	// Move right (+1d), down (+7d), then jump back to today.
	m, _ = updateModel(t, m, keyPress("l"))
	if m.selectedDay.Day() != 24 {
		t.Fatalf("after 'l' day = %d, want 24", m.selectedDay.Day())
	}

	m, _ = updateModel(t, m, keyPress("j"))
	if m.selectedDay.Day() != 31 {
		t.Fatalf("after 'j' day = %d, want 31", m.selectedDay.Day())
	}

	m, _ = updateModel(t, m, keyPress("L"))
	if m.selectedDay.Month() != time.January || m.selectedDay.Year() != 2027 {
		t.Fatalf("after 'L' date = %v, want Jan 2027", m.selectedDay)
	}

	m, _ = updateModel(t, m, keyPress("t"))
	if m.selectedDay.Day() != 23 || m.selectedDay.Month() != time.December {
		t.Fatalf("after 't' date = %v, want Dec 23", m.selectedDay)
	}

	// Switch focus to Day pane and step down through events.
	m, _ = updateModel(t, m, keyPress("tab"))
	if m.focus != paneDay {
		t.Fatal("expected focus = paneDay after Tab")
	}
	m, _ = updateModel(t, m, keyPress("j"))
	if m.selectedEvent != 1 {
		t.Fatalf("selectedEvent = %d, want 1", m.selectedEvent)
	}

	// Cycle date format preset: NL -> UK.
	m, _ = updateModel(t, m, keyPress("F"))
	if m.formatter.Preset != datefmt.PresetUK {
		t.Fatalf("preset after 'F' = %q, want uk", m.formatter.Preset)
	}
	if !strings.Contains(m.toast, "UK") {
		t.Errorf("expected UK preset toast, got %q", m.toast)
	}
}

func TestGotoPromptAndHelpOverlay(t *testing.T) {
	m := newTestModel(t)

	// Open Goto prompt, type "2027-03-15", press Enter.
	m, _ = updateModel(t, m, keyPress("g"))
	if m.mode != modeGoto {
		t.Fatalf("mode = %v, want modeGoto", m.mode)
	}
	for _, ch := range "2027-03-15" {
		m, _ = updateModel(t, m, keyPress(string(ch)))
	}
	m, _ = updateModel(t, m, keyPress("enter"))

	if m.mode != modeNormal {
		t.Fatalf("mode after goto enter = %v, want modeNormal", m.mode)
	}
	wantDate := time.Date(2027, 3, 15, 0, 0, 0, 0, time.UTC)
	if !m.selectedDay.Equal(wantDate) {
		t.Fatalf("selectedDay = %v, want %v", m.selectedDay, wantDate)
	}

	// Toggle Help overlay and close with Esc.
	m, _ = updateModel(t, m, keyPress("?"))
	if m.mode != modeHelp {
		t.Fatalf("mode = %v, want modeHelp", m.mode)
	}
	if !strings.Contains(m.View().Content, "Jump to today") {
		t.Error("help overlay did not render keybindings")
	}
	m, _ = updateModel(t, m, keyPress("esc"))
	if m.mode != modeNormal {
		t.Fatalf("mode after esc = %v, want modeNormal", m.mode)
	}

	// Reload triggers reloadFunc cleanly.
	m, _ = updateModel(t, m, keyPress("r"))
	if !strings.Contains(m.toast, "Reloaded 3 events") {
		t.Errorf("unexpected reload toast: %q", m.toast)
	}
}

func newEmptyCalendarTestModel(t *testing.T, calDir string) Model {
	t.Helper()
	fixedNow := time.Date(2026, time.December, 23, 16, 43, 0, 0, time.UTC)

	cfg, err := config.Default()
	if err != nil {
		t.Fatalf("config.Default: %v", err)
	}
	cfg.CalendarsDir = calDir

	st, err := store.Load(cfg, time.UTC)
	if err != nil {
		t.Fatalf("store.Load: %v", err)
	}

	m, err := NewModel(cfg, st, Options{
		Now:      func() time.Time { return fixedNow },
		Loc:      time.UTC,
		TrashDir: t.TempDir(),
		Reload: func() (*store.Store, error) {
			return store.Load(cfg, time.UTC)
		},
	})
	if err != nil {
		t.Fatalf("NewModel: %v", err)
	}
	m, _ = updateModel(t, m, tea.WindowSizeMsg{Width: 110, Height: 34})
	return m
}

func TestCreateLocalCalendarFlowFromEmptyState(t *testing.T) {
	calDir := filepath.Join(t.TempDir(), "calendars")
	m := newEmptyCalendarTestModel(t, calDir)

	// Empty state renders local-create hint and calendars_dir path.
	initialView := stripANSI(m.View().Content)
	if !strings.Contains(initialView, "Press a to create a local calendar") {
		t.Errorf("empty view missing local calendar hint:\n%s", initialView)
	}

	// Help overlay includes public holiday calendar tip.
	m, _ = updateModel(t, m, keyPress("?"))
	if !strings.Contains(stripANSI(m.View().Content), "holiday .ics") {
		t.Error("help overlay missing public holiday .ics tip")
	}
	m, _ = updateModel(t, m, keyPress("esc"))

	// Pressing 'a' opens create-calendar modal pre-filled with "personal".
	m, _ = updateModel(t, m, keyPress("a"))
	if m.mode != modeCreateCalendar {
		t.Fatalf("mode = %v, want modeCreateCalendar", m.mode)
	}
	if got := m.createCalInput.Value(); got != store.DefaultLocalCalendarName {
		t.Fatalf("createCalInput default = %q, want %q", got, store.DefaultLocalCalendarName)
	}
	modalView := stripANSI(m.View().Content)
	if !strings.Contains(modalView, "Create Local Calendar") || !strings.Contains(modalView, "personal") {
		t.Errorf("create calendar modal missing expected content:\n%s", modalView)
	}

	// Esc cancels without creating the directory.
	m, _ = updateModel(t, m, keyPress("esc"))
	if m.mode != modeNormal {
		t.Fatalf("mode after esc = %v, want modeNormal", m.mode)
	}
	if _, err := os.Stat(calDir); !os.IsNotExist(err) {
		t.Fatalf("expected %q not to exist after cancel, stat err=%v", calDir, err)
	}

	// Invalid name is rejected cleanly while remaining in modal.
	m, _ = updateModel(t, m, keyPress("a"))
	m.createCalInput.SetValue("../escape")
	m, _ = updateModel(t, m, keyPress("enter"))
	if m.mode != modeCreateCalendar {
		t.Fatalf("expected modeCreateCalendar on invalid name, got %v", m.mode)
	}
	if !m.toastErr {
		t.Error("expected error toast for invalid calendar name")
	}

	// Default name creates <calDir>/personal, reloads store, and returns to normal mode.
	m.createCalInput.SetValue(store.DefaultLocalCalendarName)
	m, _ = updateModel(t, m, keyPress("enter"))
	if m.mode != modeNormal {
		t.Fatalf("mode after creating calendar from 'a' = %v, want modeNormal", m.mode)
	}
	if _, err := os.Stat(filepath.Join(calDir, "personal")); err != nil {
		t.Fatalf("expected personal calendar directory to exist: %v", err)
	}
	if len(m.calendars()) != 1 || m.calendars()[0].ID != "personal" {
		t.Fatalf("reloaded calendars = %+v, want [personal]", m.calendars())
	}
	if !strings.Contains(m.toast, `Created local calendar "personal"`) {
		t.Errorf("unexpected toast: %q", m.toast)
	}
}

func TestCreateLocalCalendarCustomNameFromQuickAdd(t *testing.T) {
	calDir := filepath.Join(t.TempDir(), "calendars")
	m := newEmptyCalendarTestModel(t, calDir)

	m, _ = updateModel(t, m, keyPress("A"))
	if m.mode != modeCreateCalendar {
		t.Fatalf("mode = %v, want modeCreateCalendar", m.mode)
	}

	m.createCalInput.SetValue("work")
	m, _ = updateModel(t, m, keyPress("enter"))
	if m.mode != modeNormal {
		t.Fatalf("mode after creating calendar from 'A' = %v, want modeNormal", m.mode)
	}
	if _, err := os.Stat(filepath.Join(calDir, "work")); err != nil {
		t.Fatalf("expected work calendar directory to exist: %v", err)
	}
	if len(m.calendars()) != 1 || m.calendars()[0].ID != "work" {
		t.Fatalf("reloaded calendars = %+v, want [work]", m.calendars())
	}
}

func TestReadOnlyOnlyCalendarsOnboardingBehavior(t *testing.T) {
	// With calendars_dir configured and only read-only calendars present, 'a' opens create modal.
	cfg, err := config.Default()
	if err != nil {
		t.Fatalf("config.Default: %v", err)
	}
	cfg.CalendarsDir = t.TempDir()
	st := &store.Store{
		Calendars: []store.Calendar{
			{ID: "holidays", Name: "Holidays", Path: t.TempDir(), ReadOnly: true},
		},
	}
	m, err := NewModel(cfg, st, Options{
		Loc:      time.UTC,
		TrashDir: t.TempDir(),
	})
	if err != nil {
		t.Fatalf("NewModel: %v", err)
	}

	m, _ = updateModel(t, m, keyPress("a"))
	if m.mode != modeCreateCalendar {
		t.Fatalf("mode = %v, want modeCreateCalendar when calendars_dir is set", m.mode)
	}
	if !strings.Contains(stripANSI(m.View().Content), "No writable calendars found") {
		t.Errorf("expected read-only onboarding subtitle in modal:\n%s", stripANSI(m.View().Content))
	}

	// Without calendars_dir configured, 'a' stays in normal mode with an error toast.
	cfg.CalendarsDir = ""
	mNoDir, err := NewModel(cfg, st, Options{
		Loc:      time.UTC,
		TrashDir: t.TempDir(),
	})
	if err != nil {
		t.Fatalf("NewModel (no dir): %v", err)
	}
	mNoDir, _ = updateModel(t, mNoDir, keyPress("a"))
	if mNoDir.mode != modeNormal {
		t.Fatalf("mode = %v, want modeNormal when calendars_dir is empty", mNoDir.mode)
	}
	if !mNoDir.toastErr || !strings.Contains(mNoDir.toast, "No writable calendar") {
		t.Errorf("unexpected toast: %q (err=%v)", mNoDir.toast, mNoDir.toastErr)
	}
}

func TestEmptyCalendarOnboardingHintsAcrossViews(t *testing.T) {
	calDir := filepath.Join(t.TempDir(), "calendars")
	m := newEmptyCalendarTestModel(t, calDir)

	// Narrow (< 90 cols) Overview shows month pane with create hint.
	m, _ = updateModel(t, m, tea.WindowSizeMsg{Width: 80, Height: 24})
	if narrow := stripANSI(m.View().Content); !strings.Contains(narrow, "press a to create") {
		t.Errorf("narrow Overview missing onboarding hint:\n%s", narrow)
	}

	// List view [3] shows empty-calendar onboarding hint.
	m, _ = updateModel(t, m, tea.WindowSizeMsg{Width: 110, Height: 34})
	m, _ = updateModel(t, m, keyPress("3"))
	if listView := stripANSI(m.View().Content); !strings.Contains(listView, "press a to create a local calendar") {
		t.Errorf("List view missing onboarding hint:\n%s", listView)
	}

	// Filter overlay [c] shows empty-calendar onboarding hint.
	m, _ = updateModel(t, m, keyPress("c"))
	if filterView := stripANSI(m.View().Content); !strings.Contains(filterView, "press a to create one") {
		t.Errorf("Filter overlay missing onboarding hint:\n%s", filterView)
	}
}
