// Package ical implements pure RFC 5545 parsing, timezone resolution,
// recurrence expansion, and overlap detection without any UI dependencies.
package ical

import (
	"sort"
	"time"
)

// Event represents a parsed VEVENT component from an .ics file.
type Event struct {
	UID          string
	CalendarID   string
	FilePath     string
	Summary      string
	Description  string
	Location     string
	Start        time.Time
	End          time.Time
	AllDay       bool
	RRule        string
	Reminder     string
	ExDates      []time.Time
	RecurrenceID *time.Time
	Status       string
	Sequence     int
	ExtraProps   []string
	Protected    bool
	HasAttendee  bool
	HasOrganizer bool
}

// Occurrence is a single concrete instance of an Event within a time window.
type Occurrence struct {
	Event       *Event
	UID         string
	CalendarID  string
	Summary     string
	Description string
	Location    string
	Start       time.Time
	End         time.Time
	AllDay      bool
	Recurring   bool
	Reminder    string
	Protected   bool
	Overlaps    bool
	DayIndex    int
	DayTotal    int
}

// MarkOverlaps sets Overlaps = true on every timed (non-all-day) occurrence
// whose [Start, End) interval overlaps with at least one other timed occurrence
// in the slice. Back-to-back events (a.End == b.Start) do not overlap.
func MarkOverlaps(occs []Occurrence) {
	type indexed struct {
		idx   int
		start time.Time
		end   time.Time
	}

	timed := make([]indexed, 0, len(occs))
	for i := range occs {
		occs[i].Overlaps = false
		if occs[i].AllDay {
			continue
		}
		if !occs[i].End.After(occs[i].Start) {
			continue
		}
		timed = append(timed, indexed{
			idx:   i,
			start: occs[i].Start,
			end:   occs[i].End,
		})
	}

	sort.Slice(timed, func(i, j int) bool {
		if !timed[i].start.Equal(timed[j].start) {
			return timed[i].start.Before(timed[j].start)
		}
		return timed[i].end.Before(timed[j].end)
	})

	for i := 0; i < len(timed); i++ {
		for j := i + 1; j < len(timed); j++ {
			if !timed[j].start.Before(timed[i].end) {
				break
			}
			occs[timed[i].idx].Overlaps = true
			occs[timed[j].idx].Overlaps = true
		}
	}
}

// ForDay filters occurrences intersecting the calendar day of day (in day's
// location), annotates multi-day spans (DayIndex / DayTotal), sorts all-day
// events before timed events, and marks timed overlaps.
func ForDay(occs []Occurrence, day time.Time) []Occurrence {
	loc := day.Location()
	dayStart := time.Date(day.Year(), day.Month(), day.Day(), 0, 0, 0, 0, loc)
	dayEnd := dayStart.AddDate(0, 0, 1)

	result := make([]Occurrence, 0)
	for _, occ := range occs {
		if !intersectsRange(occ.Start, occ.End, dayStart, dayEnd) {
			continue
		}
		item := occ
		item.DayIndex, item.DayTotal = daySpanInfo(occ, dayStart, loc)
		result = append(result, item)
	}

	sortDayOccurrences(result)
	MarkOverlaps(result)
	return result
}

func intersectsRange(evStart, evEnd, rangeStart, rangeEnd time.Time) bool {
	// Zero-duration point events match if start falls within [rangeStart, rangeEnd).
	if !evEnd.After(evStart) {
		return !evStart.Before(rangeStart) && evStart.Before(rangeEnd)
	}
	return evStart.Before(rangeEnd) && evEnd.After(rangeStart)
}

func daySpanInfo(occ Occurrence, dayStart time.Time, loc *time.Location) (int, int) {
	startLocal := occ.Start.In(loc)
	endLocal := occ.End.In(loc)

	firstDay := time.Date(startLocal.Year(), startLocal.Month(), startLocal.Day(), 0, 0, 0, 0, loc)
	if !endLocal.After(startLocal) {
		return 0, 0
	}

	// RFC 5545 DTEND is exclusive: an event ending at 00:00:00 on day D ends on day D-1.
	lastMoment := endLocal.Add(-time.Nanosecond)
	lastDay := time.Date(lastMoment.Year(), lastMoment.Month(), lastMoment.Day(), 0, 0, 0, 0, loc)

	total := calendarDaysBetween(firstDay, lastDay) + 1
	if total <= 1 {
		return 0, 0
	}

	idx := calendarDaysBetween(firstDay, dayStart) + 1
	if idx < 1 {
		idx = 1
	}
	if idx > total {
		idx = total
	}
	return idx, total
}

func calendarDaysBetween(a, b time.Time) int {
	aUTC := time.Date(a.Year(), a.Month(), a.Day(), 0, 0, 0, 0, time.UTC)
	bUTC := time.Date(b.Year(), b.Month(), b.Day(), 0, 0, 0, 0, time.UTC)
	return int(bUTC.Sub(aUTC) / (24 * time.Hour))
}

func sortDayOccurrences(occs []Occurrence) {
	sort.SliceStable(occs, func(i, j int) bool {
		a, b := occs[i], occs[j]
		if a.AllDay != b.AllDay {
			return a.AllDay
		}
		if !a.AllDay && !a.Start.Equal(b.Start) {
			return a.Start.Before(b.Start)
		}
		if !a.AllDay && !a.End.Equal(b.End) {
			return a.End.Before(b.End)
		}
		if a.Summary != b.Summary {
			return a.Summary < b.Summary
		}
		return a.UID < b.UID
	})
}
