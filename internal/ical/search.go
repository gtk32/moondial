package ical

import (
	"sort"
	"strings"
	"time"

	"github.com/teambition/rrule-go"
)

// maxSearchFutureYears bounds RRULE forward search for rules that never yield
// a valid date (e.g. Feb 30) while still covering century-scale horizons.
const maxSearchFutureYears = 100

// SearchOptions configures full-history/future event search filtering and ordering.
type SearchOptions struct {
	Query      string
	TodayStart time.Time
	PastOnly   bool
	Loc        *time.Location
}

// Search matches events across all years without a narrow date window.
//
// Non-recurring events are evaluated in O(1) across any year. Recurring series
// are pre-filtered by Query before RRULE evaluation and return at most one
// representative occurrence per (CalendarID, UID) series:
//   - PastOnly == false (Upcoming): earliest occurrence on or after TodayStart,
//     sorted ascending (closest first).
//   - PastOnly == true (Past): latest occurrence strictly before TodayStart,
//     sorted descending (most recent first).
func Search(events []Event, opts SearchOptions) []Occurrence {
	loc := opts.Loc
	if loc == nil {
		loc = opts.TodayStart.Location()
	}
	if loc == nil {
		loc = time.Local
	}

	todayInLoc := opts.TodayStart.In(loc)
	todayStart := time.Date(todayInLoc.Year(), todayInLoc.Month(), todayInLoc.Day(), 0, 0, 0, 0, loc)
	lowerQuery := strings.ToLower(strings.TrimSpace(opts.Query))

	groups, standalone := groupEventsByUID(events)
	var result []Occurrence

	for _, ev := range standalone {
		if occ, ok := searchSingleEvent(ev, nil, lowerQuery, todayStart, opts.PastOnly, loc); ok {
			result = append(result, occ)
		}
	}

	for _, grp := range groups {
		result = append(result, searchGroup(grp, lowerQuery, todayStart, opts.PastOnly, loc)...)
	}

	if opts.PastOnly {
		sortOccurrencesDesc(result)
	} else {
		sortOccurrences(result)
	}
	return result
}

func searchGroup(grp *eventGroup, lowerQuery string, todayStart time.Time, pastOnly bool, loc *time.Location) []Occurrence {
	overrideTimes := make([]time.Time, 0, len(grp.overrides))
	for _, ov := range grp.overrides {
		if ov.RecurrenceID != nil {
			overrideTimes = append(overrideTimes, *ov.RecurrenceID)
		}
	}

	isSeries := len(grp.overrides) > 0
	if !isSeries {
		for _, m := range grp.masters {
			if m.RRule != "" {
				isSeries = true
				break
			}
		}
	}

	if !isSeries {
		var out []Occurrence
		for _, master := range grp.masters {
			if occ, ok := searchSingleEvent(master, overrideTimes, lowerQuery, todayStart, pastOnly, loc); ok {
				out = append(out, occ)
			}
		}
		return out
	}

	var best Occurrence
	found := false
	consider := func(cand Occurrence) {
		if !found || isBetterSearchCandidate(cand, best, pastOnly) {
			best = cand
			found = true
		}
	}

	for _, master := range grp.masters {
		if occ, ok := searchSingleEvent(master, overrideTimes, lowerQuery, todayStart, pastOnly, loc); ok {
			consider(occ)
		}
	}

	for _, ov := range grp.overrides {
		if ov.Status == "CANCELLED" || !eventMatchesQuery(ov, lowerQuery) {
			continue
		}
		occStart, occEnd := normalizeBounds(ov.Start, ov.End, ov.AllDay, loc)
		if isOccurrencePast(occStart, occEnd, todayStart) != pastOnly {
			continue
		}
		consider(buildOccurrence(ov, occStart, occEnd, true))
	}

	if !found {
		return nil
	}
	return []Occurrence{best}
}

func searchSingleEvent(ev *Event, overridden []time.Time, lowerQuery string, todayStart time.Time, pastOnly bool, loc *time.Location) (Occurrence, bool) {
	if ev.Status == "CANCELLED" || !eventMatchesQuery(ev, lowerQuery) {
		return Occurrence{}, false
	}

	if ev.RRule == "" {
		if isExcluded(ev.Start, ev.AllDay, overridden) {
			return Occurrence{}, false
		}
		occStart, occEnd := normalizeBounds(ev.Start, ev.End, ev.AllDay, loc)
		if isOccurrencePast(occStart, occEnd, todayStart) != pastOnly {
			return Occurrence{}, false
		}
		return buildOccurrence(ev, occStart, occEnd, false), true
	}

	return findBestRecurringOccurrence(ev, overridden, todayStart, pastOnly, loc)
}

func findBestRecurringOccurrence(ev *Event, overridden []time.Time, todayStart time.Time, pastOnly bool, loc *time.Location) (Occurrence, bool) {
	opt, ok := parseEventRRule(ev)
	if !ok {
		occStart, occEnd := normalizeBounds(ev.Start, ev.End, ev.AllDay, loc)
		if isOccurrencePast(occStart, occEnd, todayStart) != pastOnly {
			return Occurrence{}, false
		}
		return buildOccurrence(ev, occStart, occEnd, true), true
	}

	dur, daySpan := eventSpan(ev)

	// Fast O(1) short-circuits before allocating or stepping an RRULE iterator.
	if pastOnly {
		baseStart, baseEnd := normalizeBounds(ev.Start, ev.End, ev.AllDay, loc)
		if !isOccurrencePast(baseStart, baseEnd, todayStart) {
			return Occurrence{}, false
		}
	} else if !opt.Until.IsZero() {
		maxEnd := instanceEnd(ev.AllDay, opt.Until, dur, daySpan)
		untilStart, untilEnd := normalizeBounds(opt.Until, maxEnd, ev.AllDay, loc)
		if isOccurrencePast(untilStart, untilEnd, todayStart) {
			return Occurrence{}, false
		}
	}

	rule, err := rrule.NewRRule(*opt)
	if err != nil {
		return Occurrence{}, false
	}

	next := rule.Iterator()
	if pastOnly {
		return findLatestPastOccurrence(ev, next, overridden, dur, daySpan, todayStart, loc)
	}
	return findEarliestUpcomingOccurrence(ev, next, overridden, dur, daySpan, todayStart, loc)
}

func findEarliestUpcomingOccurrence(ev *Event, next rrule.Next, overridden []time.Time, dur time.Duration, daySpan int, todayStart time.Time, loc *time.Location) (Occurrence, bool) {
	futureLimit := todayStart.AddDate(maxSearchFutureYears, 0, 0).In(ev.Start.Location())

	for range maxRRuleSteps {
		instStart, hasNext := next()
		if !hasNext || instStart.After(futureLimit) {
			break
		}
		instEnd := instanceEnd(ev.AllDay, instStart, dur, daySpan)
		occStart, occEnd := normalizeBounds(instStart, instEnd, ev.AllDay, loc)
		if isOccurrencePast(occStart, occEnd, todayStart) {
			continue
		}
		if isExcluded(instStart, ev.AllDay, ev.ExDates) || isExcluded(instStart, ev.AllDay, overridden) {
			continue
		}
		return buildOccurrence(ev, occStart, occEnd, true), true
	}

	return Occurrence{}, false
}

func findLatestPastOccurrence(ev *Event, next rrule.Next, overridden []time.Time, dur time.Duration, daySpan int, todayStart time.Time, loc *time.Location) (Occurrence, bool) {
	var best Occurrence
	found := false

	for range maxRRuleSteps {
		instStart, hasNext := next()
		if !hasNext {
			break
		}
		instEnd := instanceEnd(ev.AllDay, instStart, dur, daySpan)
		occStart, occEnd := normalizeBounds(instStart, instEnd, ev.AllDay, loc)
		if !isOccurrencePast(occStart, occEnd, todayStart) {
			break
		}
		if isExcluded(instStart, ev.AllDay, ev.ExDates) || isExcluded(instStart, ev.AllDay, overridden) {
			continue
		}
		best = buildOccurrence(ev, occStart, occEnd, true)
		found = true
	}

	return best, found
}

func eventMatchesQuery(ev *Event, lowerQuery string) bool {
	if lowerQuery == "" {
		return true
	}
	return strings.Contains(strings.ToLower(ev.Summary), lowerQuery) ||
		strings.Contains(strings.ToLower(ev.Location), lowerQuery) ||
		strings.Contains(strings.ToLower(ev.Description), lowerQuery)
}

func isOccurrencePast(start, end, todayStart time.Time) bool {
	if !end.After(start) {
		return start.Before(todayStart)
	}
	return !end.After(todayStart)
}

func isBetterSearchCandidate(cand, current Occurrence, pastOnly bool) bool {
	if !cand.Start.Equal(current.Start) {
		if pastOnly {
			return cand.Start.After(current.Start)
		}
		return cand.Start.Before(current.Start)
	}
	return cand.End.Before(current.End)
}

func sortOccurrencesDesc(occs []Occurrence) {
	sort.SliceStable(occs, func(i, j int) bool {
		a, b := occs[i], occs[j]
		if !a.Start.Equal(b.Start) {
			return a.Start.After(b.Start)
		}
		if !a.End.Equal(b.End) {
			return a.End.After(b.End)
		}
		if a.AllDay != b.AllDay {
			return a.AllDay
		}
		if a.Summary != b.Summary {
			return a.Summary < b.Summary
		}
		return a.UID < b.UID
	})
}
