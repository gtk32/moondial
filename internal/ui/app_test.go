package ui

import (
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
