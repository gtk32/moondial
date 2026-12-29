package ui

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/gtk32/moondial/internal/datefmt"
	"github.com/gtk32/moondial/internal/ical"
	"github.com/gtk32/moondial/internal/store"
)

// QuickAddResult holds the parsed target calendar and event from a quick-add line.
type QuickAddResult struct {
	Calendar store.Calendar
	Event    ical.Event
}

// ParseQuickAdd parses a concise single-line event specification on selectedDay:
//   - "14:00-15:30 Dentist @Personal"
//   - "14:00 - 15:30 :coffee: Catch-up @Personal"
//   - "09:30 Coffee with Alex" (defaults to 1 hour & default calendar)
//   - "allday Birthday Mom @Personal"
//   - "Project Milestone" (all-day event on selectedDay)
func ParseQuickAdd(
	input string,
	selectedDay time.Time,
	defaultCalID string,
	calendars []store.Calendar,
) (QuickAddResult, error) {
	raw := strings.TrimSpace(input)
	if raw == "" {
		return QuickAddResult{}, errors.New("enter a title (e.g. 14:00-15:00 Dentist @Personal)")
	}

	cal, rest, err := extractQuickAddCalendar(raw, defaultCalID, calendars)
	if err != nil {
		return QuickAddResult{}, err
	}

	day := datefmt.DateOnly(selectedDay)
	tokens := strings.Fields(rest)
	if len(tokens) == 0 {
		return QuickAddResult{}, errors.New("event title must not be empty")
	}

	first := strings.ToLower(tokens[0])
	if first == "allday" || first == "all-day" {
		summary := ExpandEmojiShortcodes(strings.TrimSpace(strings.Join(tokens[1:], " ")))
		if summary == "" {
			return QuickAddResult{}, errors.New("event title must not be empty")
		}
		return QuickAddResult{
			Calendar: cal,
			Event: ical.Event{
				Summary: summary,
				Start:   day,
				End:     day.AddDate(0, 0, 1),
				AllDay:  true,
			},
		}, nil
	}

	if start, end, titleTokens, ok, timeErr := consumeQuickAddTime(tokens, day); ok {
		if timeErr != nil {
			return QuickAddResult{}, timeErr
		}
		summary := ExpandEmojiShortcodes(strings.TrimSpace(strings.Join(titleTokens, " ")))
		if summary == "" {
			return QuickAddResult{}, errors.New("event title must not be empty")
		}
		return QuickAddResult{
			Calendar: cal,
			Event: ical.Event{
				Summary: summary,
				Start:   start,
				End:     end,
				AllDay:  false,
			},
		}, nil
	}

	return QuickAddResult{
		Calendar: cal,
		Event: ical.Event{
			Summary: ExpandEmojiShortcodes(strings.Join(tokens, " ")),
			Start:   day,
			End:     day.AddDate(0, 0, 1),
			AllDay:  true,
		},
	}, nil
}

func extractQuickAddCalendar(raw, defaultCalID string, calendars []store.Calendar) (store.Calendar, string, error) {
	tokens := strings.Fields(raw)
	var kept []string
	var calHint string

	for _, tok := range tokens {
		if strings.HasPrefix(tok, "@") && len(tok) > 1 && calHint == "" {
			calHint = tok[1:]
			continue
		}
		kept = append(kept, tok)
	}

	if calHint != "" {
		cal, ok := matchCalendar(calHint, calendars)
		if !ok {
			return store.Calendar{}, "", fmt.Errorf("calendar @%s not found", calHint)
		}
		if cal.ReadOnly {
			return store.Calendar{}, "", fmt.Errorf("calendar %q is read-only", cal.Name)
		}
		return cal, strings.Join(kept, " "), nil
	}

	cal, ok := resolveDefaultWritableCalendar(defaultCalID, calendars)
	if !ok {
		return store.Calendar{}, "", errors.New("no writable calendar configured")
	}
	return cal, strings.Join(kept, " "), nil
}

func matchCalendar(hint string, calendars []store.Calendar) (store.Calendar, bool) {
	for _, c := range calendars {
		if strings.EqualFold(c.ID, hint) || strings.EqualFold(c.Name, hint) {
			return c, true
		}
	}
	return store.Calendar{}, false
}

func resolveDefaultWritableCalendar(defaultCalID string, calendars []store.Calendar) (store.Calendar, bool) {
	if defaultCalID != "" {
		for _, c := range calendars {
			if c.ID == defaultCalID && !c.ReadOnly {
				return c, true
			}
		}
	}
	for _, c := range calendars {
		if strings.EqualFold(c.ID, store.DefaultLocalCalendarName) && !c.ReadOnly {
			return c, true
		}
	}
	for _, c := range calendars {
		if !c.ReadOnly {
			return c, true
		}
	}
	return store.Calendar{}, false
}

// consumeQuickAddTime recognizes leading time specifications in 1, 2, or 3 tokens:
//   - "12:00-13:00" / "12:00–13:00"
//   - "12:00 - 13:00" / "12:00 – 13:00" / "12:00 to 13:00"
//   - "12:00- 13:00" / "12:00 -13:00"
//   - "12:00" (defaults to 1 hour duration)
func consumeQuickAddTime(tokens []string, day time.Time) (time.Time, time.Time, []string, bool, error) {
	first := strings.ReplaceAll(tokens[0], "–", "-")

	// Form 1: compact "12:00-13:00"
	if startStr, endStr, hasRange := strings.Cut(first, "-"); hasRange && endStr != "" {
		return makeClockRange(startStr, endStr, day, tokens[1:])
	}

	// Form 2: trailing dash "12:00- 13:00"
	if strings.HasSuffix(first, "-") && len(tokens) >= 2 {
		startStr := strings.TrimSuffix(first, "-")
		if start, end, rest, ok, err := makeClockRange(startStr, tokens[1], day, tokens[2:]); ok {
			return start, end, rest, true, err
		}
	}

	// Parse leading "12:00"
	sh, sm, okS := parseClockHHMM(first)
	if !okS {
		return time.Time{}, time.Time{}, tokens, false, nil
	}

	// Form 3: spaced separator "12:00 - 13:00" / "12:00 – 13:00" / "12:00 to 13:00"
	if len(tokens) >= 3 && isRangeSeparator(tokens[1]) {
		if start, end, rest, ok, err := makeClockRange(first, tokens[2], day, tokens[3:]); ok {
			return start, end, rest, true, err
		}
	}

	// Form 4: leading dash on end token "12:00 -13:00"
	if len(tokens) >= 2 {
		second := strings.ReplaceAll(tokens[1], "–", "-")
		if strings.HasPrefix(second, "-") {
			endStr := strings.TrimPrefix(second, "-")
			if start, end, rest, ok, err := makeClockRange(first, endStr, day, tokens[2:]); ok {
				return start, end, rest, true, err
			}
		}
	}

	// Form 5: single start time "12:00" (1-hour default duration)
	start := time.Date(day.Year(), day.Month(), day.Day(), sh, sm, 0, 0, day.Location())
	return start, start.Add(time.Hour), tokens[1:], true, nil
}

func makeClockRange(startStr, endStr string, day time.Time, rest []string) (time.Time, time.Time, []string, bool, error) {
	sh, sm, okS := parseClockHHMM(startStr)
	eh, em, okE := parseClockHHMM(endStr)
	if !okS || !okE {
		return time.Time{}, time.Time{}, nil, false, nil
	}
	start := time.Date(day.Year(), day.Month(), day.Day(), sh, sm, 0, 0, day.Location())
	end := time.Date(day.Year(), day.Month(), day.Day(), eh, em, 0, 0, day.Location())
	if !end.After(start) {
		return time.Time{}, time.Time{}, rest, true, errors.New("end time must be after start time")
	}
	return start, end, rest, true, nil
}

func isRangeSeparator(tok string) bool {
	switch strings.ToLower(strings.TrimSpace(tok)) {
	case "-", "–", "to":
		return true
	default:
		return false
	}
}

func parseClockHHMM(s string) (int, int, bool) {
	t, err := time.Parse("15:04", strings.TrimSpace(s))
	if err != nil {
		return 0, 0, false
	}
	return t.Hour(), t.Minute(), true
}
