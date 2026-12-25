// Package ui implements the Bubble Tea v2 terminal interface for moondial.
package ui

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/gtk32/moondial/internal/datefmt"
)

// ParseJumpTarget resolves a user-entered jump expression relative to base.
// Supported forms:
//   - keywords: "today", "now", "tomorrow", "yesterday"
//   - relative offsets: "+7d", "-3d", "+2w", "-1w", "+1m", "-2m", "+1y"
//   - ISO week: "W14", "w14", "2027-W14", "2027W14"
//   - year-month: "2027-03"
//   - exact date: ISO (YYYY-MM-DD) or the active datefmt preset
func ParseJumpTarget(input string, base time.Time, f datefmt.Formatter) (time.Time, error) {
	raw := strings.TrimSpace(input)
	if raw == "" {
		return time.Time{}, fmt.Errorf("enter a date, week (W14), or offset (+7d)")
	}

	loc := base.Location()
	today := datefmt.DateOnly(base)
	lower := strings.ToLower(raw)

	switch lower {
	case "today", "now":
		return today, nil
	case "tomorrow", "tmrw":
		return today.AddDate(0, 0, 1), nil
	case "yesterday":
		return today.AddDate(0, 0, -1), nil
	}

	if target, ok := parseRelativeOffset(lower, today); ok {
		return target, nil
	}

	if year, week, ok := extractISOWeek(raw, today.Year()); ok {
		return datefmt.ISOWeekStart(year, week, loc)
	}

	if target, ok := parseYearMonth(raw, loc); ok {
		return target, nil
	}

	parsed, err := f.ParseDate(raw, loc)
	if err != nil {
		return time.Time{}, fmt.Errorf("unrecognized target %q (try YYYY-MM-DD, W14, or +7d)", raw)
	}
	return parsed, nil
}

func parseRelativeOffset(lower string, today time.Time) (time.Time, bool) {
	if len(lower) < 3 || (lower[0] != '+' && lower[0] != '-') {
		return time.Time{}, false
	}

	unit := lower[len(lower)-1]
	amount, err := strconv.Atoi(lower[:len(lower)-1])
	if err != nil {
		return time.Time{}, false
	}

	switch unit {
	case 'd':
		return today.AddDate(0, 0, amount), true
	case 'w':
		return today.AddDate(0, 0, amount*7), true
	case 'm':
		return today.AddDate(0, amount, 0), true
	case 'y':
		return today.AddDate(amount, 0, 0), true
	default:
		return time.Time{}, false
	}
}

func extractISOWeek(raw string, defaultYear int) (int, int, bool) {
	upper := strings.ToUpper(raw)

	// Short form: "W14"
	if strings.HasPrefix(upper, "W") {
		week, err := strconv.Atoi(upper[1:])
		if err != nil {
			return 0, 0, false
		}
		return defaultYear, week, true
	}

	// Full form: "2027-W14" or "2027W14"
	idx := strings.Index(upper, "W")
	if idx < 4 {
		return 0, 0, false
	}

	yearPart := strings.TrimSuffix(upper[:idx], "-")
	year, errY := strconv.Atoi(yearPart)
	week, errW := strconv.Atoi(upper[idx+1:])
	if errY != nil || errW != nil {
		return 0, 0, false
	}
	return year, week, true
}

func parseYearMonth(raw string, loc *time.Location) (time.Time, bool) {
	if len(raw) != 7 || raw[4] != '-' {
		return time.Time{}, false
	}
	t, err := time.ParseInLocation("2006-01", raw, loc)
	if err != nil {
		return time.Time{}, false
	}
	return t, true
}
