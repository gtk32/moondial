package ui

import (
	"regexp"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/gtk32/moondial/internal/config"
	"github.com/gtk32/moondial/internal/ical"
	"github.com/gtk32/moondial/internal/store"
)

var ansiEscapeRE = regexp.MustCompile(`\x1b\[[0-9;]*[a-zA-Z]`)

func stripANSI(s string) string {
	return ansiEscapeRE.ReplaceAllString(s, "")
}

func TestDefaultViewConfig(t *testing.T) {
	tests := []struct {
		defaultView string
		want        viewMode
	}{
		{defaultView: "month", want: viewMonth},
		{defaultView: "week", want: viewWeek},
		{defaultView: "agenda", want: viewAgenda},
	}

	for _, tc := range tests {
		t.Run(tc.defaultView, func(t *testing.T) {
			cfg, err := config.Default()
			if err != nil {
				t.Fatalf("config.Default: %v", err)
			}
			cfg.DefaultView = tc.defaultView

			m, err := NewModel(cfg, &store.Store{}, Options{
				Now: func() time.Time { return time.Date(2026, 12, 23, 10, 0, 0, 0, time.UTC) },
				Loc: time.UTC,
			})
			if err != nil {
				t.Fatalf("NewModel: %v", err)
			}
			if m.view != tc.want {
				t.Errorf("m.view = %v, want %v", m.view, tc.want)
			}
		})
	}
}

func TestWeekViewRenderingAndNavigation(t *testing.T) {
	m := newTestModel(t)
	m, _ = updateModel(t, m, tea.WindowSizeMsg{Width: 120, Height: 34})

	// Switch to Week view ('2').
	m, _ = updateModel(t, m, keyPress("2"))
	if m.view != viewWeek {
		t.Fatalf("view = %v, want viewWeek", m.view)
	}

	out := stripANSI(m.View().Content)
	for _, want := range []string{"Week 52", "Mo 21", "We 23", "Su 27", "Winter", "Standup", "Dentist"} {
		if !strings.Contains(out, want) {
			t.Errorf("wide week view missing %q", want)
		}
	}

	// Step down through events on Dec 23 and open detail modal on 2nd event ("Standup").
	m, _ = updateModel(t, m, keyPress("j"))
	if m.selectedEvent != 1 {
		t.Fatalf("selectedEvent = %d, want 1", m.selectedEvent)
	}
	m, _ = updateModel(t, m, keyPress("enter"))
	if m.mode != modeDetail || m.detailOcc.Summary != "Standup" {
		t.Fatalf("detail modal = (mode=%v summary=%q), want (modeDetail, Standup)", m.mode, m.detailOcc.Summary)
	}
	m, _ = updateModel(t, m, keyPress("esc"))

	// H / L shift by 7 days in Week view.
	m, _ = updateModel(t, m, keyPress("L"))
	wantNextWeek := time.Date(2026, 12, 30, 0, 0, 0, 0, time.UTC)
	if !m.selectedDay.Equal(wantNextWeek) {
		t.Fatalf("after 'L' in week view selectedDay = %v, want %v", m.selectedDay, wantNextWeek)
	}
	m, _ = updateModel(t, m, keyPress("H"))
	wantOrig := time.Date(2026, 12, 23, 0, 0, 0, 0, time.UTC)
	if !m.selectedDay.Equal(wantOrig) {
		t.Fatalf("after 'H' in week view selectedDay = %v, want %v", m.selectedDay, wantOrig)
	}

	// Narrow terminal switches cleanly to compact ribbon + day view.
	m, _ = updateModel(t, m, tea.WindowSizeMsg{Width: 72, Height: 26})
	compact := stripANSI(m.View().Content)
	if !strings.Contains(compact, "We 23") || !strings.Contains(compact, "Dentist") {
		t.Error("compact week view missing expected ribbon or day events")
	}
}

func TestAgendaViewGroupingAndNavigation(t *testing.T) {
	m := newTestModel(t)
	// Add a future event on Dec 25 (2 days ahead) and Jan 05 (13 days ahead).
	m.store.Events = append(m.store.Events,
		ical.Event{
			UID:        "ev-xmas",
			CalendarID: "personal",
			Summary:    "Christmas Dinner",
			Location:   "Grandma's House",
			Start:      time.Date(2026, 12, 25, 18, 0, 0, 0, time.UTC),
			End:        time.Date(2026, 12, 25, 22, 0, 0, 0, time.UTC),
		},
		ical.Event{
			UID:        "ev-jan",
			CalendarID: "work",
			Summary:    "Q1 Kickoff",
			Start:      time.Date(2027, 1, 5, 9, 0, 0, 0, time.UTC),
			End:        time.Date(2027, 1, 5, 10, 0, 0, 0, time.UTC),
		},
	)
	m.refreshCaches()

	m, _ = updateModel(t, m, tea.WindowSizeMsg{Width: 110, Height: 34})
	m, _ = updateModel(t, m, keyPress("3"))
	if m.view != viewAgenda {
		t.Fatalf("view = %v, want viewAgenda", m.view)
	}

	if len(m.agendaEntries) != 5 {
		t.Fatalf("len(agendaEntries) = %d, want 5", len(m.agendaEntries))
	}

	out := m.View().Content
	for _, want := range []string{"Upcoming Agenda", "Today — Wed, 23 Dec 2026", "Fri, 25 Dec 2026", "Christmas Dinner", "Q1 Kickoff"} {
		if !strings.Contains(out, want) {
			t.Errorf("agenda view missing %q", want)
		}
	}

	// Step down to the 4th entry (index 3 = Christmas Dinner on Dec 25) and open details.
	for range 3 {
		m, _ = updateModel(t, m, keyPress("j"))
	}
	if m.agendaIndex != 3 {
		t.Fatalf("agendaIndex = %d, want 3", m.agendaIndex)
	}
	m, _ = updateModel(t, m, keyPress("enter"))
	if m.mode != modeDetail || m.detailOcc.Summary != "Christmas Dinner" {
		t.Fatalf("agenda detail = (mode=%v summary=%q), want (modeDetail, Christmas Dinner)", m.mode, m.detailOcc.Summary)
	}
	m, _ = updateModel(t, m, keyPress("esc"))

	// Switch back to Month view ('1').
	m, _ = updateModel(t, m, keyPress("1"))
	if m.view != viewMonth {
		t.Fatalf("view after '1' = %v, want viewMonth", m.view)
	}
}
