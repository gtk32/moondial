// Package datefmt provides international date/time formatting presets,
// live preset cycling, and week calculations for moondial.
package datefmt

import (
	"fmt"
	"strings"
	"time"
)

// Preset identifies a regional date formatting style.
type Preset string

const (
	PresetISO Preset = "iso"
	PresetEU  Preset = "eu"
	PresetNL  Preset = "nl"
	PresetUK  Preset = "uk"
	PresetUS  Preset = "us"
)

// TimeFormat selects 24-hour or 12-hour clock display.
type TimeFormat string

const (
	Time24H TimeFormat = "24h"
	Time12H TimeFormat = "12h"
)

// WeekStart selects the first day of a displayed calendar week.
type WeekStart string

const (
	WeekStartMonday WeekStart = "monday"
	WeekStartSunday WeekStart = "sunday"
)

type presetSpec struct {
	label            string
	shortDateLayout  string
	longDateLayout   string
	defaultTime      TimeFormat
	defaultWeekStart WeekStart
}

var presetOrder = []Preset{
	PresetISO,
	PresetEU,
	PresetNL,
	PresetUK,
	PresetUS,
}

var presetSpecs = map[Preset]presetSpec{
	PresetISO: {
		label:            "ISO (YYYY-MM-DD)",
		shortDateLayout:  "2006-01-02",
		longDateLayout:   "Mon, 2006-01-02",
		defaultTime:      Time24H,
		defaultWeekStart: WeekStartMonday,
	},
	PresetEU: {
		label:            "EU (DD.MM.YYYY)",
		shortDateLayout:  "02.01.2006",
		longDateLayout:   "Mon, 02 Jan 2006",
		defaultTime:      Time24H,
		defaultWeekStart: WeekStartMonday,
	},
	PresetNL: {
		label:            "NL (DD-MM-YYYY)",
		shortDateLayout:  "02-01-2006",
		longDateLayout:   "Mon, 02 Jan 2006",
		defaultTime:      Time24H,
		defaultWeekStart: WeekStartMonday,
	},
	PresetUK: {
		label:            "UK (DD/MM/YYYY)",
		shortDateLayout:  "02/01/2006",
		longDateLayout:   "Mon, 02 Jan 2006",
		defaultTime:      Time24H,
		defaultWeekStart: WeekStartMonday,
	},
	PresetUS: {
		label:            "US (MM/DD/YYYY)",
		shortDateLayout:  "01/02/2006",
		longDateLayout:   "Mon, Jan 02, 2006",
		defaultTime:      Time12H,
		defaultWeekStart: WeekStartSunday,
	},
}

// Formatter formats dates, times, and calendar week headers according to a
// chosen regional preset and optional explicit overrides.
type Formatter struct {
	Preset            Preset
	TimeFormat        TimeFormat
	WeekStart         WeekStart
	ISOWeeks          bool
	timeOverride      TimeFormat
	weekStartOverride WeekStart
}

// ParsePreset validates and normalizes a date-format preset string.
func ParsePreset(raw string) (Preset, error) {
	p := Preset(strings.ToLower(strings.TrimSpace(raw)))
	if _, ok := presetSpecs[p]; !ok {
		return "", fmt.Errorf("invalid date_format %q (expected one of: iso, eu, nl, uk, us)", raw)
	}
	return p, nil
}

// ParseTimeFormat validates and normalizes a time-format string.
// An empty string returns "" with no error (meaning "use preset default").
func ParseTimeFormat(raw string) (TimeFormat, error) {
	s := strings.ToLower(strings.TrimSpace(raw))
	if s == "" {
		return "", nil
	}
	switch TimeFormat(s) {
	case Time24H, Time12H:
		return TimeFormat(s), nil
	default:
		return "", fmt.Errorf("invalid time_format %q (expected \"24h\" or \"12h\")", raw)
	}
}

// ParseWeekStart validates and normalizes a week-start string.
// An empty string returns "" with no error (meaning "use preset default").
func ParseWeekStart(raw string) (WeekStart, error) {
	s := strings.ToLower(strings.TrimSpace(raw))
	if s == "" {
		return "", nil
	}
	switch WeekStart(s) {
	case WeekStartMonday, WeekStartSunday:
		return WeekStart(s), nil
	default:
		return "", fmt.Errorf("invalid week_start %q (expected \"monday\" or \"sunday\")", raw)
	}
}

// New constructs a Formatter for the given preset and optional overrides.
func New(preset Preset, timeOverride TimeFormat, weekStartOverride WeekStart, isoWeeks bool) (Formatter, error) {
	spec, ok := presetSpecs[preset]
	if !ok {
		return Formatter{}, fmt.Errorf("unknown preset %q", preset)
	}

	tf := spec.defaultTime
	if timeOverride != "" {
		if _, err := ParseTimeFormat(string(timeOverride)); err != nil {
			return Formatter{}, err
		}
		tf = timeOverride
	}

	ws := spec.defaultWeekStart
	if weekStartOverride != "" {
		if _, err := ParseWeekStart(string(weekStartOverride)); err != nil {
			return Formatter{}, err
		}
		ws = weekStartOverride
	}

	return Formatter{
		Preset:            preset,
		TimeFormat:        tf,
		WeekStart:         ws,
		ISOWeeks:          isoWeeks,
		timeOverride:      timeOverride,
		weekStartOverride: weekStartOverride,
	}, nil
}

// NextPreset returns a new Formatter switched to the next preset in cycle order
// (iso -> eu -> nl -> uk -> us -> iso). Any explicit time/week-start overrides
// are preserved; otherwise the new preset's defaults apply.
func (f Formatter) NextPreset() Formatter {
	next := presetOrder[0]
	for i, p := range presetOrder {
		if p == f.Preset {
			next = presetOrder[(i+1)%len(presetOrder)]
			break
		}
	}

	spec := presetSpecs[next]
	tf := spec.defaultTime
	if f.timeOverride != "" {
		tf = f.timeOverride
	}
	ws := spec.defaultWeekStart
	if f.weekStartOverride != "" {
		ws = f.weekStartOverride
	}

	return Formatter{
		Preset:            next,
		TimeFormat:        tf,
		WeekStart:         ws,
		ISOWeeks:          f.ISOWeeks,
		timeOverride:      f.timeOverride,
		weekStartOverride: f.weekStartOverride,
	}
}

// PresetLabel returns a concise human-readable label for the active preset.
func (f Formatter) PresetLabel() string {
	spec, ok := presetSpecs[f.Preset]
	if !ok {
		return string(f.Preset)
	}
	return spec.label
}

// ShortDate formats t using the active preset's numeric short date layout.
func (f Formatter) ShortDate(t time.Time) string {
	return t.Format(f.spec().shortDateLayout)
}

// LongDate formats t using the active preset's header date layout (English).
func (f Formatter) LongDate(t time.Time) string {
	return t.Format(f.spec().longDateLayout)
}

// MonthYear formats t as "December 2026".
func (f Formatter) MonthYear(t time.Time) string {
	return t.Format("January 2006")
}

// Time formats the clock portion of t using 24h or 12h format.
func (f Formatter) Time(t time.Time) string {
	if f.TimeFormat == Time12H {
		return t.Format("3:04 PM")
	}
	return t.Format("15:04")
}

// TimeRange formats a start and end time as "09:30 – 10:15" or "9:30 AM – 10:15 AM".
func (f Formatter) TimeRange(start, end time.Time) string {
	return f.Time(start) + " – " + f.Time(end)
}

// DayHeader returns a contextual English header such as "Today — Wed, 23 Dec 2026".
func (f Formatter) DayHeader(day, today time.Time) string {
	d := DateOnly(day)
	t := DateOnly(today)
	base := f.LongDate(day)

	switch {
	case d.Equal(t):
		return "Today — " + base
	case d.Equal(t.AddDate(0, 0, 1)):
		return "Tomorrow — " + base
	case d.Equal(t.AddDate(0, 0, -1)):
		return "Yesterday — " + base
	default:
		return base
	}
}

// ParseDate parses a date string using either ISO-8601 (YYYY-MM-DD) or the
// active preset's short date layout.
func (f Formatter) ParseDate(input string, loc *time.Location) (time.Time, error) {
	s := strings.TrimSpace(input)
	if s == "" {
		return time.Time{}, fmt.Errorf("empty date")
	}
	if loc == nil {
		loc = time.Local
	}

	layouts := []string{presetSpecs[PresetISO].shortDateLayout}
	activeLayout := f.spec().shortDateLayout
	if activeLayout != layouts[0] {
		layouts = append(layouts, activeLayout)
	}

	for _, layout := range layouts {
		if parsed, err := time.ParseInLocation(layout, s, loc); err == nil {
			return parsed, nil
		}
	}

	return time.Time{}, fmt.Errorf("invalid date %q (expected YYYY-MM-DD or %s)", input, f.PresetLabel())
}

// WeekdayHeaders returns the 7 two-letter English weekday column headers
// ordered according to WeekStart.
func (f Formatter) WeekdayHeaders() [7]string {
	if f.WeekStart == WeekStartSunday {
		return [7]string{"Su", "Mo", "Tu", "We", "Th", "Fr", "Sa"}
	}
	return [7]string{"Mo", "Tu", "We", "Th", "Fr", "Sa", "Su"}
}

// StartOfWeek returns local midnight of the first day of t's calendar week.
func (f Formatter) StartOfWeek(t time.Time) time.Time {
	day := DateOnly(t)
	wd := int(day.Weekday()) // Sunday = 0, Monday = 1, ...

	var offset int
	if f.WeekStart == WeekStartSunday {
		offset = wd
	} else {
		offset = (wd + 6) % 7
	}
	return day.AddDate(0, 0, -offset)
}

// DateOnly truncates t to midnight (00:00:00) in t's location.
func DateOnly(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, t.Location())
}

// SameDay reports whether a and b fall on the same calendar date in a's location.
func SameDay(a, b time.Time) bool {
	bInA := b.In(a.Location())
	return a.Year() == bInA.Year() && a.Month() == bInA.Month() && a.Day() == bInA.Day()
}

// ISOWeekNumber returns the ISO-8601 week number (1..53) for t.
func ISOWeekNumber(t time.Time) int {
	_, week := t.ISOWeek()
	return week
}

// ISOWeekStart returns midnight of the Monday starting the given ISO-8601
// (year, week) in loc.
func ISOWeekStart(year, week int, loc *time.Location) (time.Time, error) {
	if week < 1 || week > 53 {
		return time.Time{}, fmt.Errorf("invalid ISO week %d (must be 1..53)", week)
	}
	if loc == nil {
		loc = time.Local
	}

	// January 4 is always in ISO week 1.
	jan4 := time.Date(year, time.January, 4, 0, 0, 0, 0, loc)
	offsetToMonday := (int(jan4.Weekday()) + 6) % 7
	week1Monday := jan4.AddDate(0, 0, -offsetToMonday)
	target := week1Monday.AddDate(0, 0, (week-1)*7)

	isoYear, isoWeek := target.ISOWeek()
	if isoYear != year || isoWeek != week {
		return time.Time{}, fmt.Errorf("year %d does not have ISO week %d", year, week)
	}
	return target, nil
}

func (f Formatter) spec() presetSpec {
	if spec, ok := presetSpecs[f.Preset]; ok {
		return spec
	}
	return presetSpecs[PresetISO]
}
