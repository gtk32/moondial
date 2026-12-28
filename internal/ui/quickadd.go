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

	if start, end, ok, timeErr := parseQuickAddTimeToken(tokens[0], day); ok {
		if timeErr != nil {
			return QuickAddResult{}, timeErr
		}
		summary := ExpandEmojiShortcodes(strings.TrimSpace(strings.Join(tokens[1:], " ")))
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
		if !c.ReadOnly {
			return c, true
		}
	}
	return store.Calendar{}, false
}

func parseQuickAddTimeToken(tok string, day time.Time) (time.Time, time.Time, bool, error) {
	norm := strings.ReplaceAll(tok, "–", "-")
	if startStr, endStr, hasRange := strings.Cut(norm, "-"); hasRange {
		sh, sm, okS := parseClockHHMM(startStr)
		eh, em, okE := parseClockHHMM(endStr)
		if !okS || !okE {
			return time.Time{}, time.Time{}, false, nil
		}
		start := time.Date(day.Year(), day.Month(), day.Day(), sh, sm, 0, 0, day.Location())
		end := time.Date(day.Year(), day.Month(), day.Day(), eh, em, 0, 0, day.Location())
		if !end.After(start) {
			return time.Time{}, time.Time{}, true, errors.New("end time must be after start time")
		}
		return start, end, true, nil
	}

	h, m, ok := parseClockHHMM(norm)
	if !ok {
		return time.Time{}, time.Time{}, false, nil
	}
	start := time.Date(day.Year(), day.Month(), day.Day(), h, m, 0, 0, day.Location())
	return start, start.Add(time.Hour), true, nil
}

func parseClockHHMM(s string) (int, int, bool) {
	t, err := time.Parse("15:04", strings.TrimSpace(s))
	if err != nil {
		return 0, 0, false
	}
	return t.Hour(), t.Minute(), true
}
