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
	for _, want := range []string{"Event List", "Today — Wed, 23 Dec 2026", "Fri, 25 Dec 2026", "Christmas Dinner", "Q1 Kickoff"} {
		if !strings.Contains(out, want) {
			t.Errorf("list view missing %q", want)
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

func TestDayPaneUpcomingFillTodayFutureAndPast(t *testing.T) {
	fixedNow := time.Date(2026, time.December, 23, 10, 0, 0, 0, time.UTC)
	cfg, err := config.Default()
	if err != nil {
		t.Fatalf("config.Default: %v", err)
	}

	st := &store.Store{
		Calendars: []store.Calendar{
			{ID: "personal", Name: "Personal", Color: "#ff5189"},
		},
		Events: []ical.Event{
			{
				UID:        "past-1",
				CalendarID: "personal",
				Summary:    "Past Event",
				Start:      time.Date(2026, 12, 22, 9, 0, 0, 0, time.UTC),
				End:        time.Date(2026, 12, 22, 10, 0, 0, 0, time.UTC),
			},
			{
				UID:        "today-1",
				CalendarID: "personal",
				Summary:    "Today Morning",
				Start:      time.Date(2026, 12, 23, 9, 0, 0, 0, time.UTC),
				End:        time.Date(2026, 12, 23, 10, 0, 0, 0, time.UTC),
			},
			{
				UID:        "today-2",
				CalendarID: "personal",
				Summary:    "Today Afternoon",
				Start:      time.Date(2026, 12, 23, 14, 0, 0, 0, time.UTC),
				End:        time.Date(2026, 12, 23, 15, 0, 0, 0, time.UTC),
			},
			{
				UID:        "future-1",
				CalendarID: "personal",
				Summary:    "Christmas Brunch",
				Start:      time.Date(2026, 12, 25, 11, 0, 0, 0, time.UTC),
				End:        time.Date(2026, 12, 25, 13, 0, 0, 0, time.UTC),
			},
			{
				UID:        "future-2",
				CalendarID: "personal",
				Summary:    "Christmas Dinner",
				Start:      time.Date(2026, 12, 25, 18, 0, 0, 0, time.UTC),
				End:        time.Date(2026, 12, 25, 21, 0, 0, 0, time.UTC),
			},
		},
	}

	m, err := NewModel(cfg, st, Options{
		Now: func() time.Time { return fixedNow },
		Loc: time.UTC,
	})
	if err != nil {
		t.Fatalf("NewModel: %v", err)
	}
	m, _ = updateModel(t, m, tea.WindowSizeMsg{Width: 110, Height: 34})

	// Today (Dec 23) has 2 events -> should fill exactly 1 upcoming event (Christmas Brunch, NOT Dinner).
	if len(m.upcomingFill) != 1 || m.upcomingFill[0].occ.Summary != "Christmas Brunch" {
		t.Fatalf("today upcomingFill = %+v, want [Christmas Brunch]", m.upcomingFill)
	}
	todayView := stripANSI(m.View().Content)
	for _, want := range []string{"Today Morning", "Today Afternoon", "Upcoming", "Christmas Brunch"} {
		if !strings.Contains(todayView, want) {
			t.Errorf("today split view missing %q", want)
		}
	}
	if strings.Contains(todayView, "Christmas Dinner") {
		t.Error("today split view should cap upcoming fill at 3 total events")
	}

	// Tab into Day pane, move down to index 2 (Christmas Brunch), Enter opens details.
	m, _ = updateModel(t, m, keyPress("tab"))
	m, _ = updateModel(t, m, keyPress("j"))
	m, _ = updateModel(t, m, keyPress("j"))
	m, _ = updateModel(t, m, keyPress("enter"))
	if m.mode != modeDetail || m.detailOcc.Summary != "Christmas Brunch" {
		t.Fatalf("detail on upcoming item = (mode=%v summary=%q), want Christmas Brunch", m.mode, m.detailOcc.Summary)
	}
	m, _ = updateModel(t, m, keyPress("esc"))
	m, _ = updateModel(t, m, keyPress("tab"))

	// Future empty day (Dec 24) shows both future events on Dec 25 as upcoming.
	m, _ = updateModel(t, m, keyPress("l"))
	if len(m.upcomingFill) != 2 {
		t.Fatalf("future empty day upcomingFill = %d, want 2", len(m.upcomingFill))
	}

	// Past day (Dec 22) must NEVER show upcoming fill — strictly that day only.
	m, _ = updateModel(t, m, keyPress("h"))
	m, _ = updateModel(t, m, keyPress("h"))
	if len(m.upcomingFill) != 0 {
		t.Fatalf("past day upcomingFill = %d, want 0", len(m.upcomingFill))
	}
	pastView := stripANSI(m.View().Content)
	if !strings.Contains(pastView, "Past Event") || strings.Contains(pastView, "Upcoming") {
		t.Error("past day view should only show past day's events without Upcoming section")
	}
}

func TestCtrlSQuickSaveAndOverviewZoom(t *testing.T) {
	m, _, _ := newDiskBackedTestModel(t)
	m, _ = updateModel(t, m, tea.WindowSizeMsg{Width: 110, Height: 34})

	// Create an event, open Edit ('e'), modify time + reminder, press Ctrl+S immediately.
	m, _ = updateModel(t, m, keyPress("A"))
	for _, ch := range "14:00-15:00 Dentist" {
		m, _ = updateModel(t, m, keyPress(string(ch)))
	}
	m, _ = updateModel(t, m, keyPress("enter"))

	m, _ = updateModel(t, m, keyPress("e"))
	if m.mode != modeForm || m.eventFormData == nil {
		t.Fatalf("expected modeForm after 'e'")
	}
	m.eventFormData.StartTime = "16:30"
	m.eventFormData.EndTime = "17:30"
	m.eventFormData.Reminder = "-PT15M"

	ctrlS := tea.KeyPressMsg(tea.Key{Code: 's', Mod: tea.ModCtrl})
	m, _ = updateModel(t, m, ctrlS)
	if m.mode != modeNormal {
		t.Fatalf("mode after Ctrl+S = %v, want modeNormal (toast=%q)", m.mode, m.toast)
	}
	occs := m.selectedDayOccurrences()
	if len(occs) != 1 || occs[0].Start.Hour() != 16 || occs[0].Reminder != "-PT15M" {
		t.Fatalf("expected updated event with reminder after Ctrl+S, got %+v", occs)
	}

	// Detail modal shows the reminder label.
	m, _ = updateModel(t, m, keyPress("enter"))
	if !strings.Contains(stripANSI(m.View().Content), "15 min before") {
		t.Error("detail overlay missing reminder label")
	}
	m, _ = updateModel(t, m, keyPress("esc"))

	// Overview tabs with [1] [2] [3] indicators & zoom ('z' toggles zoomed pane, 'esc' unzooms).
	headerView := stripANSI(m.View().Content)
	for _, want := range []string{"Overview [1]", "Week [2]", "List [3]"} {
		if !strings.Contains(headerView, want) {
			t.Errorf("header missing %q", want)
		}
	}

	// Zooming while focused on Month pane renders fullscreen expanded month grid with event titles.
	m, _ = updateModel(t, m, keyPress("z"))
	if !m.zoomed {
		t.Fatal("expected zoomed=true after 'z' on month pane")
	}
	expandedMonth := stripANSI(m.View().Content)
	if !strings.Contains(expandedMonth, "Dentist") || !strings.Contains(expandedMonth, "split view") {
		t.Error("zoomed month pane should render expanded grid with event titles and exit zoom hint")
	}
	m, _ = updateModel(t, m, keyPress("esc"))
	if m.zoomed {
		t.Fatal("expected zoomed=false after 'esc'")
	}

	// Zooming while focused on Day pane works as well.
	m, _ = updateModel(t, m, keyPress("tab"))
	m, _ = updateModel(t, m, keyPress("z"))
	if !m.zoomed {
		t.Fatal("expected zoomed=true after 'z' on day pane")
	}
	m, _ = updateModel(t, m, keyPress("esc"))
	if m.zoomed {
		t.Fatal("expected zoomed=false after 'esc'")
	}
}

func TestDayPaneScrollTracksExactSelectedLineWithLocations(t *testing.T) {
	m, _, _ := newDiskBackedTestModel(t)
	m.width = 110
	m.height = 18

	// Seed 6 timed events with locations (4 lines each -> 24+ lines, exceeding short pane).
	for i := range 6 {
		hour := 8 + i
		m.store.Events = append(m.store.Events, ical.Event{
			UID:        "loc-ev-" + string(rune('a'+i)),
			CalendarID: "personal",
			Summary:    "Event " + string(rune('A'+i)),
			Location:   "Room " + string(rune('1'+i)),
			Start:      time.Date(2026, 12, 23, hour, 0, 0, 0, time.UTC),
			End:        time.Date(2026, 12, 23, hour, 45, 0, 0, time.UTC),
		})
	}
	m.refreshCaches()

	// Focus Day pane and move to the last event ("Event F").
	m, _ = updateModel(t, m, keyPress("tab"))
	for range 5 {
		m, _ = updateModel(t, m, keyPress("j"))
	}
	if m.selectedEvent != 5 {
		t.Fatalf("selectedEvent = %d, want 5", m.selectedEvent)
	}

	rendered := stripANSI(m.View().Content)
	if !strings.Contains(rendered, "▸") || !strings.Contains(rendered, "Event F") {
		t.Errorf("expected selected last event ('▸' and 'Event F') to remain visible in scrolled day pane:\n%s", rendered)
	}
}
