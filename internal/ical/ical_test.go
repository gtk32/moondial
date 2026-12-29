package ical

import (
	"os"
	"strings"
	"testing"
	"time"
)

func mustLoadLocation(t *testing.T, name string) *time.Location {
	t.Helper()
	loc, err := time.LoadLocation(name)
	if err != nil {
		t.Fatalf("LoadLocation(%q): %v", name, err)
	}
	return loc
}

func TestParseBasicAndProtected(t *testing.T) {
	basicICS := strings.Join([]string{
		"BEGIN:VCALENDAR",
		"VERSION:2.0",
		"PRODID:-//moondial//test//EN",
		"BEGIN:VEVENT",
		"UID:ev-basic",
		"DTSTART:20261223T093000Z",
		"DTEND:20261223T101500Z",
		"SUMMARY:Standup\\, Sprint & Coffee ☕",
		"LOCATION:Room A\\; Floor 2",
		"DESCRIPTION:Line 1\\nLine 2",
		"END:VEVENT",
		"END:VCALENDAR",
		"",
	}, "\r\n")

	externalICS := strings.Join([]string{
		"BEGIN:VCALENDAR",
		"VERSION:2.0",
		"BEGIN:VEVENT",
		"UID:ev-external",
		"DTSTART:20261223T140000Z",
		"DURATION:PT45M",
		"SUMMARY:External Sync",
		"ORGANIZER:mailto:boss@example.com",
		"ATTENDEE:mailto:user@example.com",
		"END:VEVENT",
		"END:VCALENDAR",
		"",
	}, "\r\n")

	basicEvents, err := Parse(strings.NewReader(basicICS), time.UTC)
	if err != nil {
		t.Fatalf("Parse(basic) error: %v", err)
	}
	if len(basicEvents) != 1 {
		t.Fatalf("len(basicEvents) = %d, want 1", len(basicEvents))
	}

	ev0 := basicEvents[0]
	if ev0.UID != "ev-basic" || ev0.Summary != "Standup, Sprint & Coffee ☕" {
		t.Errorf("unexpected ev0: %+v", ev0)
	}
	if ev0.Location != "Room A; Floor 2" || ev0.Description != "Line 1\nLine 2" {
		t.Errorf("unescaping mismatch: loc=%q desc=%q", ev0.Location, ev0.Description)
	}
	if ev0.Protected {
		t.Errorf("ev0.Protected = true, want false")
	}

	extEvents, err := Parse(strings.NewReader(externalICS), time.UTC)
	if err != nil {
		t.Fatalf("Parse(external) error: %v", err)
	}
	if len(extEvents) != 1 {
		t.Fatalf("len(extEvents) = %d, want 1", len(extEvents))
	}

	ev1 := extEvents[0]
	if !ev1.Protected || !ev1.HasAttendee || !ev1.HasOrganizer {
		t.Errorf("expected ev1 to be protected external event: %+v", ev1)
	}
	if gotDur := ev1.End.Sub(ev1.Start); gotDur != 45*time.Minute {
		t.Errorf("DURATION end mismatch: got %v, want 45m", gotDur)
	}
}

func TestAllDayMultiDaySpan(t *testing.T) {
	amsterdam := mustLoadLocation(t, "Europe/Amsterdam")
	ics := strings.Join([]string{
		"BEGIN:VCALENDAR",
		"VERSION:2.0",
		"BEGIN:VEVENT",
		"UID:holiday-multi",
		"DTSTART;VALUE=DATE:20261224",
		"DTEND;VALUE=DATE:20261227",
		"SUMMARY:Winter Break 🎄",
		"END:VEVENT",
		"END:VCALENDAR",
		"",
	}, "\r\n")

	events, err := Parse(strings.NewReader(ics), amsterdam)
	if err != nil {
		t.Fatalf("Parse() error: %v", err)
	}
	if len(events) != 1 || !events[0].AllDay {
		t.Fatalf("expected 1 all-day event, got %+v", events)
	}

	rangeStart := time.Date(2026, 12, 1, 0, 0, 0, 0, amsterdam)
	rangeEnd := time.Date(2027, 1, 1, 0, 0, 0, 0, amsterdam)
	occs := Expand(events, rangeStart, rangeEnd, amsterdam)

	tests := []struct {
		day       int
		wantCount int
		wantIdx   int
		wantTotal int
	}{
		{day: 23, wantCount: 0},
		{day: 24, wantCount: 1, wantIdx: 1, wantTotal: 3},
		{day: 25, wantCount: 1, wantIdx: 2, wantTotal: 3},
		{day: 26, wantCount: 1, wantIdx: 3, wantTotal: 3},
		{day: 27, wantCount: 0}, // RFC 5545 DTEND is exclusive
	}

	for _, tc := range tests {
		d := time.Date(2026, 12, tc.day, 0, 0, 0, 0, amsterdam)
		got := ForDay(occs, d)
		if len(got) != tc.wantCount {
			t.Fatalf("Dec %d: len = %d, want %d", tc.day, len(got), tc.wantCount)
		}
		if tc.wantCount == 1 && (got[0].DayIndex != tc.wantIdx || got[0].DayTotal != tc.wantTotal) {
			t.Errorf("Dec %d: Day %d/%d, want Day %d/%d",
				tc.day, got[0].DayIndex, got[0].DayTotal, tc.wantIdx, tc.wantTotal)
		}
	}
}

func TestResolveLocation(t *testing.T) {
	tests := []struct {
		name     string
		tzid     string
		wantName string
	}{
		{name: "IANA standard", tzid: "Europe/Amsterdam", wantName: "Europe/Amsterdam"},
		{name: "Windows W. Europe", tzid: "W. Europe Standard Time", wantName: "Europe/Amsterdam"},
		{name: "Windows Eastern", tzid: `"Eastern Standard Time"`, wantName: "America/New_York"},
		{name: "Mozilla vendor prefix", tzid: "/mozilla.org/20050126_1/Europe/Amsterdam", wantName: "Europe/Amsterdam"},
		{name: "UTC literal", tzid: "UTC", wantName: "UTC"},
		{name: "Unknown falls back", tzid: "Mars/Olympus_Mons", wantName: "UTC"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := ResolveLocation(tc.tzid, time.UTC)
			if got.String() != tc.wantName {
				t.Errorf("ResolveLocation(%q) = %q, want %q", tc.tzid, got.String(), tc.wantName)
			}
		})
	}
}

func TestRecurrenceExDateAndOverrideFixture(t *testing.T) {
	amsterdam := mustLoadLocation(t, "Europe/Amsterdam")
	f, err := os.Open("testdata/sample_series.ics")
	if err != nil {
		t.Fatalf("open fixture: %v", err)
	}
	defer func() { _ = f.Close() }()

	events, err := Parse(f, amsterdam)
	if err != nil {
		t.Fatalf("Parse(fixture) error: %v", err)
	}
	if len(events) != 2 {
		t.Fatalf("len(events) = %d, want 2", len(events))
	}
	if !events[0].Protected || !events[1].Protected {
		t.Errorf("series with RECURRENCE-ID override must mark all events protected")
	}

	start := time.Date(2026, 12, 1, 0, 0, 0, 0, amsterdam)
	end := time.Date(2027, 1, 1, 0, 0, 0, 0, amsterdam)
	occs := Expand(events, start, end, amsterdam)

	// COUNT=4 (Dec 7, 14, 21, 28):
	// - Dec 7  @ 09:30 (master)
	// - Dec 14 excluded by EXDATE
	// - Dec 21 replaced by override @ 11:00 ("Weekly Standup (Moved)")
	// - Dec 28 @ 09:30 (master)
	if len(occs) != 3 {
		t.Fatalf("len(occs) = %d, want 3: %+v", len(occs), occs)
	}

	wantDates := []struct {
		day     int
		hour    int
		minute  int
		summary string
	}{
		{day: 7, hour: 9, minute: 30, summary: "Weekly Standup 🚀"},
		{day: 21, hour: 11, minute: 0, summary: "Weekly Standup (Moved)"},
		{day: 28, hour: 9, minute: 30, summary: "Weekly Standup 🚀"},
	}

	for i, w := range wantDates {
		got := occs[i]
		if got.Start.Day() != w.day || got.Start.Hour() != w.hour || got.Start.Minute() != w.minute {
			t.Errorf("occ[%d] start = %v, want Dec %d %02d:%02d", i, got.Start, w.day, w.hour, w.minute)
		}
		if got.Summary != w.summary {
			t.Errorf("occ[%d] summary = %q, want %q", i, got.Summary, w.summary)
		}
	}
}

func TestRecurrenceAcrossDST(t *testing.T) {
	// Europe/Amsterdam springs forward on Sunday 2026-03-29 at 02:00 -> 03:00.
	amsterdam := mustLoadLocation(t, "Europe/Amsterdam")
	ics := strings.Join([]string{
		"BEGIN:VCALENDAR",
		"VERSION:2.0",
		"BEGIN:VEVENT",
		"UID:dst-weekly",
		"DTSTART;TZID=Europe/Amsterdam:20260323T090000",
		"DTEND;TZID=Europe/Amsterdam:20260323T100000",
		"SUMMARY:Monday Morning Check-in",
		"RRULE:FREQ=WEEKLY;COUNT=2",
		"END:VEVENT",
		"END:VCALENDAR",
		"",
	}, "\r\n")

	events, err := Parse(strings.NewReader(ics), amsterdam)
	if err != nil {
		t.Fatalf("Parse() error: %v", err)
	}

	occs := Expand(
		events,
		time.Date(2026, 3, 1, 0, 0, 0, 0, amsterdam),
		time.Date(2026, 4, 15, 0, 0, 0, 0, amsterdam),
		amsterdam,
	)
	if len(occs) != 2 {
		t.Fatalf("len(occs) = %d, want 2", len(occs))
	}

	for i, occ := range occs {
		if occ.Start.Hour() != 9 || occ.Start.Minute() != 0 {
			t.Errorf("occ[%d] wall-clock shifted across DST: %v", i, occ.Start)
		}
	}
}

func TestMarkOverlapsAndForDaySorting(t *testing.T) {
	day := time.Date(2026, 12, 23, 0, 0, 0, 0, time.UTC)
	occs := []Occurrence{
		{
			UID:     "back-to-back",
			Summary: "After Standup",
			Start:   time.Date(2026, 12, 23, 10, 0, 0, 0, time.UTC),
			End:     time.Date(2026, 12, 23, 11, 0, 0, 0, time.UTC),
		},
		{
			UID:     "overlap-a",
			Summary: "Design Review",
			Start:   time.Date(2026, 12, 23, 14, 0, 0, 0, time.UTC),
			End:     time.Date(2026, 12, 23, 15, 30, 0, 0, time.UTC),
		},
		{
			UID:     "overlap-b",
			Summary: "Dentist",
			Start:   time.Date(2026, 12, 23, 15, 0, 0, 0, time.UTC),
			End:     time.Date(2026, 12, 23, 16, 0, 0, 0, time.UTC),
		},
		{
			UID:     "morning",
			Summary: "Standup",
			Start:   time.Date(2026, 12, 23, 9, 0, 0, 0, time.UTC),
			End:     time.Date(2026, 12, 23, 10, 0, 0, 0, time.UTC),
		},
		{
			UID:     "allday",
			Summary: "Public Holiday",
			Start:   day,
			End:     day.AddDate(0, 0, 1),
			AllDay:  true,
		},
	}

	got := ForDay(occs, day)
	if len(got) != 5 {
		t.Fatalf("len(ForDay) = %d, want 5", len(got))
	}

	// Expected order: allday, morning (09-10), back-to-back (10-11), overlap-a (14-15:30), overlap-b (15-16)
	wantOrder := []struct {
		uid      string
		overlaps bool
	}{
		{uid: "allday", overlaps: false},
		{uid: "morning", overlaps: false},
		{uid: "back-to-back", overlaps: false},
		{uid: "overlap-a", overlaps: true},
		{uid: "overlap-b", overlaps: true},
	}

	for i, w := range wantOrder {
		if got[i].UID != w.uid {
			t.Errorf("got[%d].UID = %q, want %q", i, got[i].UID, w.uid)
		}
		if got[i].Overlaps != w.overlaps {
			t.Errorf("got[%d] (%s) Overlaps = %v, want %v", i, got[i].UID, got[i].Overlaps, w.overlaps)
		}
	}
}

func TestDescribeRRule(t *testing.T) {
	tests := []struct {
		raw  string
		want string
	}{
		{raw: "", want: ""},
		{raw: "FREQ=DAILY", want: "Every day"},
		{raw: "FREQ=WEEKLY;INTERVAL=1", want: "Every week"},
		{raw: "FREQ=WEEKLY;INTERVAL=2", want: "Every 2 weeks"},
		{raw: "FREQ=MONTHLY", want: "Every month"},
		{raw: "FREQ=YEARLY;INTERVAL=3", want: "Every 3 years"},
		{raw: "CUSTOM=1", want: "CUSTOM=1"},
	}

	for _, tc := range tests {
		if got := DescribeRRule(tc.raw); got != tc.want {
			t.Errorf("DescribeRRule(%q) = %q, want %q", tc.raw, got, tc.want)
		}
	}
}

func TestExpandPathologicalRRuleBounded(t *testing.T) {
	rangeStart := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	rangeEnd := time.Date(2029, 12, 1, 0, 0, 0, 0, time.UTC)

	tests := []struct {
		name      string
		ev        Event
		wantCount int
	}{
		{
			name: "secondly in range falls back to base instance",
			ev: Event{
				UID:     "dos-secondly",
				Summary: "Secondly",
				Start:   time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC),
				End:     time.Date(2026, 12, 2, 10, 1, 0, 0, time.UTC),
				RRule:   "FREQ=SECONDLY",
			},
			wantCount: 1,
		},
		{
			name: "minutely in range falls back to base instance",
			ev: Event{
				UID:     "dos-minutely",
				Summary: "Minutely",
				Start:   time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC),
				End:     time.Date(2026, 12, 2, 10, 1, 0, 0, time.UTC),
				RRule:   "FREQ=MINUTELY",
			},
			wantCount: 1,
		},
		{
			name: "ancient DTSTART with secondly returns immediately",
			ev: Event{
				UID:     "dos-ancient-secondly",
				Summary: "Ancient Secondly",
				Start:   time.Date(1900, 1, 1, 0, 0, 0, 0, time.UTC),
				End:     time.Date(1900, 1, 1, 0, 1, 0, 0, time.UTC),
				RRule:   "FREQ=SECONDLY",
			},
			wantCount: 0,
		},
		{
			name: "ancient DTSTART with hourly bounded by maxRRuleSteps",
			ev: Event{
				UID:     "dos-ancient-hourly",
				Summary: "Ancient Hourly",
				Start:   time.Date(1900, 1, 1, 0, 0, 0, 0, time.UTC),
				End:     time.Date(1900, 1, 1, 1, 0, 0, 0, time.UTC),
				RRule:   "FREQ=HOURLY",
			},
			wantCount: 0,
		},
		{
			name: "hourly over 3-year window capped at maxOccurrencesPerEvent",
			ev: Event{
				UID:     "dos-hourly-wide",
				Summary: "Hourly Wide",
				Start:   time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC),
				End:     time.Date(2026, 12, 1, 0, 30, 0, 0, time.UTC),
				RRule:   "FREQ=HOURLY",
			},
			wantCount: maxOccurrencesPerEvent,
		},
		{
			name: "historical yearly birthday still expands normally",
			ev: Event{
				UID:     "birthday-1940",
				Summary: "Birthday",
				Start:   time.Date(1940, 5, 15, 0, 0, 0, 0, time.UTC),
				End:     time.Date(1940, 5, 16, 0, 0, 0, 0, time.UTC),
				AllDay:  true,
				RRule:   "FREQ=YEARLY",
			},
			wantCount: 3, // 2027, 2028, 2029
		},
		{
			name: "yearly BYSECOND and BYMINUTE amplification falls back safely",
			ev: Event{
				UID:     "dos-bysecond-yearly",
				Summary: "Amplified Yearly",
				Start:   time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC),
				End:     time.Date(2026, 12, 2, 10, 30, 0, 0, time.UTC),
				RRule:   "FREQ=YEARLY;BYMONTH=1,2,3,4,5,6,7,8,9,10,11,12;BYMONTHDAY=1,2,3,4,5,6,7,8,9,10;BYHOUR=0,1,2,3,4,5,6,7,8,9,10,11,12,13,14,15,16,17,18,19,20,21,22,23;BYMINUTE=0,1,2,3,4,5,6,7,8,9,10,11,12,13,14,15;BYSECOND=0,1,2,3,4,5,6,7,8,9,10,11,12,13,14,15",
			},
			wantCount: 1,
		},
		{
			name: "daily multi-BYMINUTE falls back safely",
			ev: Event{
				UID:     "dos-byminute-daily",
				Summary: "Amplified Daily",
				Start:   time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC),
				End:     time.Date(2026, 12, 2, 10, 30, 0, 0, time.UTC),
				RRule:   "FREQ=DAILY;BYMINUTE=0,15,30,45",
			},
			wantCount: 1,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			start := time.Now()
			occs := Expand([]Event{tc.ev}, rangeStart, rangeEnd, time.UTC)
			elapsed := time.Since(start)
			if elapsed > 2*time.Second {
				t.Fatalf("Expand took %v, expected fast bounded execution", elapsed)
			}
			if len(occs) != tc.wantCount {
				t.Errorf("len(occs) = %d, want %d", len(occs), tc.wantCount)
			}
		})
	}
}

func TestAllDayUntilInclusiveAcrossTimezones(t *testing.T) {
	ics := strings.Join([]string{
		"BEGIN:VCALENDAR",
		"VERSION:2.0",
		"BEGIN:VEVENT",
		"UID:allday-until",
		"DTSTART;VALUE=DATE:20261201",
		"RRULE:FREQ=DAILY;UNTIL=20261205",
		"SUMMARY:Five-Day Series",
		"END:VEVENT",
		"END:VCALENDAR",
		"",
	}, "\r\n")

	zones := []string{"America/New_York", "UTC", "Europe/Amsterdam"}
	for _, tz := range zones {
		t.Run(tz, func(t *testing.T) {
			loc := mustLoadLocation(t, tz)
			events, err := Parse(strings.NewReader(ics), loc)
			if err != nil {
				t.Fatalf("Parse() error: %v", err)
			}

			occs := Expand(
				events,
				time.Date(2026, 12, 1, 0, 0, 0, 0, loc),
				time.Date(2026, 12, 10, 0, 0, 0, 0, loc),
				loc,
			)
			if len(occs) != 5 {
				t.Fatalf("%s: len(occs) = %d, want 5", tz, len(occs))
			}
			for i, occ := range occs {
				wantDay := i + 1
				if occ.Start.Day() != wantDay {
					t.Errorf("%s: occ[%d].Start.Day() = %d, want %d", tz, i, occ.Start.Day(), wantDay)
				}
			}
		})
	}
}

func TestParseReminderDurationAndOverflow(t *testing.T) {
	tests := []struct {
		raw    string
		want   time.Duration
		wantOK bool
	}{
		{raw: "PT0S", want: 0, wantOK: true},
		{raw: "-PT15M", want: -15 * time.Minute, wantOK: true},
		{raw: "-PT1H30M5S", want: -(time.Hour + 30*time.Minute + 5*time.Second), wantOK: true},
		{raw: "-P1D", want: -24 * time.Hour, wantOK: true},
		{raw: "-P2W", want: -14 * 24 * time.Hour, wantOK: true},
		{raw: "+PT10M", want: 10 * time.Minute, wantOK: true},
		{raw: "-P1DT2H", want: -(26 * time.Hour), wantOK: true},
		{raw: "", wantOK: false},
		{raw: "P", wantOK: false},
		{raw: "-PT", wantOK: false},
		{raw: "-P1X", wantOK: false},
		{raw: "-P99999999999W", wantOK: false},
		{raw: "-PT999999999999999H", wantOK: false},
		{raw: "-P15000W15000W", wantOK: false},
		{raw: "-P15000WT2000000H", wantOK: false},
	}

	for _, tc := range tests {
		t.Run(tc.raw, func(t *testing.T) {
			got, ok := ParseReminderDuration(tc.raw)
			if ok != tc.wantOK {
				t.Fatalf("ParseReminderDuration(%q) ok = %v, want %v (dur=%v)", tc.raw, ok, tc.wantOK, got)
			}
			if ok && got != tc.want {
				t.Errorf("ParseReminderDuration(%q) = %v, want %v", tc.raw, got, tc.want)
			}
		})
	}
}

func TestFormatReminderLabel(t *testing.T) {
	tests := []struct {
		raw  string
		want string
	}{
		{raw: "", want: ""},
		{raw: "PT0S", want: "At start"},
		{raw: "-PT0M", want: "At start"},
		{raw: "-PT10M", want: "10 min before"},
		{raw: "-PT15M", want: "15 min before"},
		{raw: "-PT30M", want: "30 min before"},
		{raw: "-PT1H", want: "1 hour before"},
		{raw: "-P1D", want: "1 day before"},
		{raw: "-P1W", want: "-P1W"},
	}

	for _, tc := range tests {
		if got := FormatReminderLabel(tc.raw); got != tc.want {
			t.Errorf("FormatReminderLabel(%q) = %q, want %q", tc.raw, got, tc.want)
		}
	}
}

func TestParseProtectsTimedEventCrossingLocalMidnight(t *testing.T) {
	amsterdam := mustLoadLocation(t, "Europe/Amsterdam")
	ics := strings.Join([]string{
		"BEGIN:VCALENDAR",
		"VERSION:2.0",
		"BEGIN:VEVENT",
		"UID:utc-cross-local-midnight",
		"DTSTART:20261229T223000Z",
		"DTEND:20261229T233000Z",
		"SUMMARY:Late Call",
		"END:VEVENT",
		"END:VCALENDAR",
		"",
	}, "\r\n")

	events, err := Parse(strings.NewReader(ics), amsterdam)
	if err != nil || len(events) != 1 {
		t.Fatalf("Parse() = (%d, %v), want 1 event", len(events), err)
	}
	if !events[0].Protected {
		t.Errorf("expected UTC 22:30Z-23:30Z (23:30-00:30 CET) to be Protected in Europe/Amsterdam")
	}
}
