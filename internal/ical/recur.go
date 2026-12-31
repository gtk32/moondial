package ical

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/teambition/rrule-go"
)

const (
	// maxRRuleSteps caps total RRULE iterator steps per event to prevent CPU
	// hangs from pathological rules (e.g. ancient DTSTART with FREQ=HOURLY or
	// BYSECOND/BYMINUTE amplification) while still supporting century-old
	// YEARLY birthdays and multi-decade DAILY series.
	maxRRuleSteps = 50_000

	// maxOccurrencesPerEvent caps concrete occurrences emitted per event in a
	// single Expand call to prevent OOM while covering multi-year daily windows.
	maxOccurrencesPerEvent = 1_500

	// maxSubDayRRuleTimeset caps BYHOUR cardinality on recurring rules so
	// Cartesian BYHOUR/BYMINUTE/BYSECOND expansions cannot trigger huge
	// single-period allocations inside rrule-go's Iterator.
	maxSubDayRRuleTimeset = 24
)

type uidKey struct {
	calendarID string
	uid        string
}

type eventGroup struct {
	masters   []*Event
	overrides []*Event
}

// Expand unfolds all events (single, recurring RRULE with EXDATE, and
// RECURRENCE-ID overrides) into concrete Occurrences intersecting [rangeStart, rangeEnd).
func Expand(events []Event, rangeStart, rangeEnd time.Time, loc *time.Location) []Occurrence {
	if loc == nil {
		loc = time.Local
	}
	if !rangeEnd.After(rangeStart) {
		return nil
	}

	groups, standalone := groupEventsByUID(events)
	var result []Occurrence

	for _, ev := range standalone {
		result = append(result, expandMaster(ev, nil, rangeStart, rangeEnd, loc)...)
	}

	for _, grp := range groups {
		overrideTimes := make([]time.Time, 0, len(grp.overrides))
		for _, ov := range grp.overrides {
			if ov.RecurrenceID != nil {
				overrideTimes = append(overrideTimes, *ov.RecurrenceID)
			}
		}

		for _, master := range grp.masters {
			result = append(result, expandMaster(master, overrideTimes, rangeStart, rangeEnd, loc)...)
		}

		for _, ov := range grp.overrides {
			if ov.Status == "CANCELLED" {
				continue
			}
			occStart, occEnd := normalizeBounds(ov.Start, ov.End, ov.AllDay, loc)
			if !intersectsRange(occStart, occEnd, rangeStart, rangeEnd) {
				continue
			}
			result = append(result, buildOccurrence(ov, occStart, occEnd, true))
		}
	}

	sortOccurrences(result)
	return result
}

// DescribeRRule produces a concise English recurrence summary for the event detail modal.
func DescribeRRule(raw string) string {
	clean := SanitizeText(raw, false)
	if clean == "" {
		return ""
	}

	parts := parseRRuleParts(clean)
	freq := strings.ToUpper(parts["FREQ"])
	interval := 1
	if iv, err := strconv.Atoi(parts["INTERVAL"]); err == nil && iv > 1 {
		interval = iv
	}

	unit := freqUnit(freq, interval)
	if unit == "" {
		return clean
	}

	if interval == 1 {
		return "Every " + unit
	}
	return fmt.Sprintf("Every %d %s", interval, unit)
}

func groupEventsByUID(events []Event) (map[uidKey]*eventGroup, []*Event) {
	groups := make(map[uidKey]*eventGroup)
	var standalone []*Event

	for i := range events {
		ev := &events[i]
		if ev.UID == "" {
			standalone = append(standalone, ev)
			continue
		}

		key := uidKey{calendarID: ev.CalendarID, uid: ev.UID}
		grp, ok := groups[key]
		if !ok {
			grp = &eventGroup{}
			groups[key] = grp
		}
		if ev.RecurrenceID != nil {
			grp.overrides = append(grp.overrides, ev)
		} else {
			grp.masters = append(grp.masters, ev)
		}
	}

	return groups, standalone
}

func expandMaster(ev *Event, overridden []time.Time, rangeStart, rangeEnd time.Time, loc *time.Location) []Occurrence {
	if ev.Status == "CANCELLED" {
		return nil
	}

	if ev.RRule == "" {
		if isExcluded(ev.Start, ev.AllDay, overridden) {
			return nil
		}
		occStart, occEnd := normalizeBounds(ev.Start, ev.End, ev.AllDay, loc)
		if !intersectsRange(occStart, occEnd, rangeStart, rangeEnd) {
			return nil
		}
		return []Occurrence{buildOccurrence(ev, occStart, occEnd, false)}
	}

	return expandRecurring(ev, overridden, rangeStart, rangeEnd, loc)
}

func expandRecurring(ev *Event, overridden []time.Time, rangeStart, rangeEnd time.Time, loc *time.Location) []Occurrence {
	opt, ok := parseEventRRule(ev)
	if !ok {
		// Fall back to emitting the base instance if the RRULE is malformed or sub-hourly.
		return fallbackBaseOccurrence(ev, rangeStart, rangeEnd, loc)
	}

	rule, err := rrule.NewRRule(*opt)
	if err != nil {
		return nil
	}

	dur, daySpan := eventSpan(ev)

	// Pad search start backwards by event duration so multi-day occurrences
	// beginning before rangeStart are still found.
	pad := dur
	if ev.AllDay {
		pad = time.Duration(daySpan+1) * 24 * time.Hour
	}
	searchStart := rangeStart.In(ev.Start.Location()).Add(-pad)
	searchEnd := rangeEnd.In(ev.Start.Location())

	next := rule.Iterator()
	var out []Occurrence

	for range maxRRuleSteps {
		instStart, hasNext := next()
		if !hasNext || instStart.After(searchEnd) {
			break
		}
		if instStart.Before(searchStart) {
			continue
		}
		if isExcluded(instStart, ev.AllDay, ev.ExDates) || isExcluded(instStart, ev.AllDay, overridden) {
			continue
		}

		instEnd := instanceEnd(ev.AllDay, instStart, dur, daySpan)
		occStart, occEnd := normalizeBounds(instStart, instEnd, ev.AllDay, loc)
		if !intersectsRange(occStart, occEnd, rangeStart, rangeEnd) {
			continue
		}
		out = append(out, buildOccurrence(ev, occStart, occEnd, true))
		if len(out) >= maxOccurrencesPerEvent {
			break
		}
	}

	return out
}

func parseEventRRule(ev *Event) (*rrule.ROption, bool) {
	opt, err := rrule.StrToROption(ev.RRule)
	if err != nil || isSubHourlyRule(opt) {
		return nil, false
	}

	opt.Dtstart = ev.Start
	if !opt.Until.IsZero() {
		if ev.AllDay {
			opt.Until = time.Date(opt.Until.Year(), opt.Until.Month(), opt.Until.Day(), 23, 59, 59, 0, ev.Start.Location())
		} else if opt.Until.Location() == time.UTC && ev.Start.Location() != time.UTC {
			opt.Until = opt.Until.In(ev.Start.Location())
		}
	}
	return opt, true
}

func eventSpan(ev *Event) (time.Duration, int) {
	dur := ev.End.Sub(ev.Start)
	if dur < 0 {
		dur = 0
	}
	daySpan := 1
	if ev.AllDay {
		daySpan = calendarDaysBetween(ev.Start, ev.End)
		if daySpan < 1 {
			daySpan = 1
		}
	}
	return dur, daySpan
}

func instanceEnd(allDay bool, instStart time.Time, dur time.Duration, daySpan int) time.Time {
	if allDay {
		return instStart.AddDate(0, 0, daySpan)
	}
	return instStart.Add(dur)
}

func isSubHourlyRule(opt *rrule.ROption) bool {
	if opt.Freq == rrule.SECONDLY || opt.Freq == rrule.MINUTELY {
		return true
	}
	return len(opt.Bysecond) > 1 || len(opt.Byminute) > 1 || len(opt.Byhour) > maxSubDayRRuleTimeset
}

func fallbackBaseOccurrence(ev *Event, rangeStart, rangeEnd time.Time, loc *time.Location) []Occurrence {
	occStart, occEnd := normalizeBounds(ev.Start, ev.End, ev.AllDay, loc)
	if !intersectsRange(occStart, occEnd, rangeStart, rangeEnd) {
		return nil
	}
	return []Occurrence{buildOccurrence(ev, occStart, occEnd, true)}
}

func normalizeBounds(start, end time.Time, allDay bool, loc *time.Location) (time.Time, time.Time) {
	if allDay {
		s := time.Date(start.Year(), start.Month(), start.Day(), 0, 0, 0, 0, loc)
		days := calendarDaysBetween(start, end)
		if days < 1 {
			days = 1
		}
		return s, s.AddDate(0, 0, days)
	}
	return start.In(loc), end.In(loc)
}

func isExcluded(candidate time.Time, allDay bool, list []time.Time) bool {
	for _, ex := range list {
		if allDay {
			if candidate.Year() == ex.Year() && candidate.Month() == ex.Month() && candidate.Day() == ex.Day() {
				return true
			}
			continue
		}
		if candidate.Equal(ex) {
			return true
		}
	}
	return false
}

func buildOccurrence(ev *Event, start, end time.Time, recurring bool) Occurrence {
	return Occurrence{
		Event:       ev,
		UID:         ev.UID,
		CalendarID:  ev.CalendarID,
		Summary:     ev.Summary,
		Description: ev.Description,
		Location:    ev.Location,
		Start:       start,
		End:         end,
		AllDay:      ev.AllDay,
		Recurring:   recurring,
		Reminder:    ev.Reminder,
		Protected:   ev.Protected,
	}
}

func sortOccurrences(occs []Occurrence) {
	sort.SliceStable(occs, func(i, j int) bool {
		a, b := occs[i], occs[j]
		if !a.Start.Equal(b.Start) {
			return a.Start.Before(b.Start)
		}
		if a.AllDay != b.AllDay {
			return a.AllDay
		}
		if !a.End.Equal(b.End) {
			return a.End.Before(b.End)
		}
		if a.Summary != b.Summary {
			return a.Summary < b.Summary
		}
		return a.UID < b.UID
	})
}

func parseRRuleParts(raw string) map[string]string {
	parts := make(map[string]string)
	for _, token := range strings.Split(raw, ";") {
		k, v, ok := strings.Cut(token, "=")
		if !ok {
			continue
		}
		parts[strings.ToUpper(strings.TrimSpace(k))] = strings.TrimSpace(v)
	}
	return parts
}

func freqUnit(freq string, interval int) string {
	switch freq {
	case "DAILY":
		if interval == 1 {
			return "day"
		}
		return "days"
	case "WEEKLY":
		if interval == 1 {
			return "week"
		}
		return "weeks"
	case "MONTHLY":
		if interval == 1 {
			return "month"
		}
		return "months"
	case "YEARLY":
		if interval == 1 {
			return "year"
		}
		return "years"
	default:
		return ""
	}
}
