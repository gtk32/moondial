package ical

import (
	"fmt"
	"testing"
	"time"
)

func TestSearchUpcomingAndPastOrdering(t *testing.T) {
	loc := time.UTC
	today := time.Date(2026, 12, 31, 0, 0, 0, 0, loc)

	events := []Event{
		{
			UID:        "dentist-2018",
			CalendarID: "personal",
			Summary:    "Dentist",
			Start:      time.Date(2018, 5, 10, 9, 0, 0, 0, loc),
			End:        time.Date(2018, 5, 10, 10, 0, 0, 0, loc),
		},
		{
			UID:        "dentist-2026-past",
			CalendarID: "personal",
			Summary:    "Dentist",
			Start:      time.Date(2026, 12, 30, 23, 0, 0, 0, loc),
			End:        time.Date(2026, 12, 30, 23, 59, 0, 0, loc),
		},
		{
			UID:        "dentist-today-earlier",
			CalendarID: "personal",
			Summary:    "Dentist",
			Start:      time.Date(2026, 12, 31, 8, 0, 0, 0, loc),
			End:        time.Date(2026, 12, 31, 9, 0, 0, 0, loc),
		},
		{
			UID:        "dentist-2027",
			CalendarID: "personal",
			Summary:    "Dentist",
			Start:      time.Date(2027, 1, 15, 14, 0, 0, 0, loc),
			End:        time.Date(2027, 1, 15, 15, 0, 0, 0, loc),
		},
		{
			UID:        "dentist-2035",
			CalendarID: "personal",
			Summary:    "Dentist",
			Start:      time.Date(2035, 6, 1, 11, 0, 0, 0, loc),
			End:        time.Date(2035, 6, 1, 12, 0, 0, 0, loc),
		},
		{
			UID:        "dentist-cancelled",
			CalendarID: "personal",
			Summary:    "Dentist",
			Status:     "CANCELLED",
			Start:      time.Date(2027, 1, 2, 10, 0, 0, 0, loc),
			End:        time.Date(2027, 1, 2, 11, 0, 0, 0, loc),
		},
	}

	tests := []struct {
		name     string
		pastOnly bool
		wantUIDs []string
	}{
		{
			name:     "upcoming includes today and far future in ascending order",
			pastOnly: false,
			wantUIDs: []string{"dentist-today-earlier", "dentist-2027", "dentist-2035"},
		},
		{
			name:     "past includes yesterday and distant past in descending order",
			pastOnly: true,
			wantUIDs: []string{"dentist-2026-past", "dentist-2018"},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := Search(events, SearchOptions{
				Query:      "dentist",
				TodayStart: today,
				PastOnly:   tc.pastOnly,
				Loc:        loc,
			})
			if len(got) != len(tc.wantUIDs) {
				t.Fatalf("len(got) = %d, want %d: %+v", len(got), len(tc.wantUIDs), got)
			}
			for i, wantUID := range tc.wantUIDs {
				if got[i].UID != wantUID {
					t.Errorf("got[%d].UID = %q, want %q", i, got[i].UID, wantUID)
				}
			}
		})
	}
}

func TestSearchDayBoundariesAllDayAndMultiDay(t *testing.T) {
	loc := time.UTC
	today := time.Date(2026, 12, 31, 15, 30, 0, 0, loc)

	events := []Event{
		{
			UID:        "yesterday-allday",
			CalendarID: "personal",
			Summary:    "Trip",
			AllDay:     true,
			Start:      time.Date(2026, 12, 30, 0, 0, 0, 0, loc),
			End:        time.Date(2026, 12, 31, 0, 0, 0, 0, loc),
		},
		{
			UID:        "today-allday",
			CalendarID: "personal",
			Summary:    "Trip",
			AllDay:     true,
			Start:      time.Date(2026, 12, 31, 0, 0, 0, 0, loc),
			End:        time.Date(2027, 1, 1, 0, 0, 0, 0, loc),
		},
		{
			UID:        "multiday-spanning-today",
			CalendarID: "personal",
			Summary:    "Trip",
			AllDay:     true,
			Start:      time.Date(2026, 12, 29, 0, 0, 0, 0, loc),
			End:        time.Date(2027, 1, 3, 0, 0, 0, 0, loc),
		},
	}

	upcoming := Search(events, SearchOptions{Query: "Trip", TodayStart: today, PastOnly: false, Loc: loc})
	if len(upcoming) != 2 {
		t.Fatalf("len(upcoming) = %d, want 2: %+v", len(upcoming), upcoming)
	}
	if upcoming[0].UID != "multiday-spanning-today" || upcoming[1].UID != "today-allday" {
		t.Errorf("upcoming UIDs = [%q, %q], want [multiday-spanning-today, today-allday]", upcoming[0].UID, upcoming[1].UID)
	}

	past := Search(events, SearchOptions{Query: "Trip", TodayStart: today, PastOnly: true, Loc: loc})
	if len(past) != 1 || past[0].UID != "yesterday-allday" {
		t.Fatalf("past = %+v, want only yesterday-allday", past)
	}
}

func TestSearchRecurringSeriesAndOverrides(t *testing.T) {
	loc := time.UTC
	today := time.Date(2026, 12, 31, 0, 0, 0, 0, loc)
	ovRecID := time.Date(2027, 1, 4, 9, 0, 0, 0, loc)

	events := []Event{
		{
			UID:        "birthday-1990",
			CalendarID: "personal",
			Summary:    "Alice Birthday",
			AllDay:     true,
			Start:      time.Date(1990, 3, 15, 0, 0, 0, 0, loc),
			End:        time.Date(1990, 3, 16, 0, 0, 0, 0, loc),
			RRule:      "FREQ=YEARLY",
		},
		{
			UID:        "leap-conference",
			CalendarID: "work",
			Summary:    "Quadrennial Summit",
			Start:      time.Date(2020, 6, 10, 9, 0, 0, 0, loc),
			End:        time.Date(2020, 6, 10, 17, 0, 0, 0, loc),
			RRule:      "FREQ=YEARLY;INTERVAL=4",
		},
		{
			UID:        "ended-series",
			CalendarID: "work",
			Summary:    "Old Course",
			Start:      time.Date(2022, 10, 1, 18, 0, 0, 0, loc),
			End:        time.Date(2022, 10, 1, 20, 0, 0, 0, loc),
			RRule:      "FREQ=WEEKLY;UNTIL=20221022T235959Z",
		},
		{
			UID:        "weekly-standup",
			CalendarID: "work",
			Summary:    "Weekly Standup",
			Start:      time.Date(2026, 12, 21, 9, 0, 0, 0, loc),
			End:        time.Date(2026, 12, 21, 9, 30, 0, 0, loc),
			RRule:      "FREQ=WEEKLY",
		},
		{
			UID:          "weekly-standup",
			CalendarID:   "work",
			Summary:      "Weekly Standup (Special)",
			RecurrenceID: &ovRecID,
			Start:        time.Date(2027, 1, 5, 10, 0, 0, 0, loc),
			End:          time.Date(2027, 1, 5, 10, 30, 0, 0, loc),
		},
	}

	// Upcoming birthday from 1990 resolves to 2027-03-15.
	bdayUp := Search(events, SearchOptions{Query: "Alice", TodayStart: today, PastOnly: false, Loc: loc})
	if len(bdayUp) != 1 || bdayUp[0].Start.Year() != 2027 || bdayUp[0].Start.Month() != time.March || bdayUp[0].Start.Day() != 15 {
		t.Fatalf("upcoming birthday = %+v, want 2027-03-15", bdayUp)
	}

	// Past birthday from 1990 resolves to 2026-03-15.
	bdayPast := Search(events, SearchOptions{Query: "Alice", TodayStart: today, PastOnly: true, Loc: loc})
	if len(bdayPast) != 1 || bdayPast[0].Start.Year() != 2026 || bdayPast[0].Start.Month() != time.March || bdayPast[0].Start.Day() != 15 {
		t.Fatalf("past birthday = %+v, want 2026-03-15", bdayPast)
	}

	// Every-4-years event beyond old +2y window: next is 2028-06-10, past is 2024-06-10.
	summitUp := Search(events, SearchOptions{Query: "Summit", TodayStart: today, PastOnly: false, Loc: loc})
	if len(summitUp) != 1 || summitUp[0].Start.Year() != 2028 {
		t.Fatalf("upcoming summit = %+v, want year 2028", summitUp)
	}
	summitPast := Search(events, SearchOptions{Query: "Summit", TodayStart: today, PastOnly: true, Loc: loc})
	if len(summitPast) != 1 || summitPast[0].Start.Year() != 2024 {
		t.Fatalf("past summit = %+v, want year 2024", summitPast)
	}

	// Series that ended in 2022 is excluded from Upcoming and found in Past (Oct 22, 2022).
	oldUp := Search(events, SearchOptions{Query: "Old Course", TodayStart: today, PastOnly: false, Loc: loc})
	if len(oldUp) != 0 {
		t.Fatalf("ended series in upcoming = %+v, want empty", oldUp)
	}
	oldPast := Search(events, SearchOptions{Query: "Old Course", TodayStart: today, PastOnly: true, Loc: loc})
	if len(oldPast) != 1 || oldPast[0].Start.Year() != 2022 || oldPast[0].Start.Day() != 22 {
		t.Fatalf("ended series in past = %+v, want 2022-10-22", oldPast)
	}

	// Rescheduled override (Jan 5) beats next non-overridden master instance (Jan 11).
	standupUp := Search(events, SearchOptions{Query: "Standup", TodayStart: today, PastOnly: false, Loc: loc})
	if len(standupUp) != 1 || standupUp[0].Start.Day() != 5 || standupUp[0].Summary != "Weekly Standup (Special)" {
		t.Fatalf("upcoming standup = %+v, want Jan 5 override", standupUp)
	}

	// Query matching only override summary still finds it.
	specialUp := Search(events, SearchOptions{Query: "Special", TodayStart: today, PastOnly: false, Loc: loc})
	if len(specialUp) != 1 || specialUp[0].Start.Day() != 5 {
		t.Fatalf("special override search = %+v, want Jan 5", specialUp)
	}

	// Past standup returns Dec 28, 2026 (most recent past Monday).
	standupPast := Search(events, SearchOptions{Query: "Standup", TodayStart: today, PastOnly: true, Loc: loc})
	if len(standupPast) != 1 || standupPast[0].Start.Month() != time.December || standupPast[0].Start.Day() != 28 {
		t.Fatalf("past standup = %+v, want 2026-12-28", standupPast)
	}
}

func TestSearchLargeMultiDecadeDatasetIsFast(t *testing.T) {
	loc := time.UTC
	today := time.Date(2026, 12, 31, 0, 0, 0, 0, loc)

	events := make([]Event, 0, 2200)
	for i := range 2000 {
		year := 2000 + (i % 50)
		events = append(events, Event{
			UID:        fmt.Sprintf("single-%d", i),
			CalendarID: "personal",
			Summary:    fmt.Sprintf("Event %d", i),
			Start:      time.Date(year, time.Month(1+(i%12)), 1+(i%28), 10, 0, 0, 0, loc),
			End:        time.Date(year, time.Month(1+(i%12)), 1+(i%28), 11, 0, 0, 0, loc),
		})
	}
	for i := range 200 {
		events = append(events, Event{
			UID:        fmt.Sprintf("recur-%d", i),
			CalendarID: "work",
			Summary:    fmt.Sprintf("Recurring Series %d", i),
			Start:      time.Date(2015, 1, 1+(i%28), 9, 0, 0, 0, loc),
			End:        time.Date(2015, 1, 1+(i%28), 10, 0, 0, 0, loc),
			RRule:      "FREQ=MONTHLY",
		})
	}

	start := time.Now()
	up := Search(events, SearchOptions{Query: "Series 42", TodayStart: today, PastOnly: false, Loc: loc})
	past := Search(events, SearchOptions{Query: "Series 42", TodayStart: today, PastOnly: true, Loc: loc})
	elapsed := time.Since(start)

	if len(up) != 1 || len(past) != 1 {
		t.Fatalf("expected 1 upcoming and 1 past match, got up=%d past=%d", len(up), len(past))
	}
	if elapsed > 200*time.Millisecond {
		t.Errorf("search across 2200 multi-decade events took %v, want < 200ms", elapsed)
	}
}
