package ical

import (
	"errors"
	"fmt"
	"io"
	"sort"
	"strconv"
	"strings"
	"time"

	goical "github.com/emersion/go-ical"
)

// Parse decodes all VEVENT components from an RFC 5545 iCalendar stream.
func Parse(r io.Reader, loc *time.Location) ([]Event, error) {
	if loc == nil {
		loc = time.Local
	}

	dec := goical.NewDecoder(r)
	var events []Event
	decodedAny := false

	for {
		cal, err := dec.Decode()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("decode icalendar: %w", err)
		}
		decodedAny = true

		for _, ev := range cal.Events() {
			parsed, err := parseVEvent(ev.Component, loc)
			if err != nil {
				return nil, err
			}
			events = append(events, parsed)
		}
	}

	if !decodedAny {
		return nil, nil
	}

	markSeriesOverridesProtected(events)
	if len(events) > 1 {
		for i := range events {
			events[i].Protected = true
		}
	}
	return events, nil
}

func parseVEvent(comp *goical.Component, loc *time.Location) (Event, error) {
	dtStartProp := comp.Props.Get(goical.PropDateTimeStart)
	if dtStartProp == nil {
		return Event{}, errors.New("vevent missing DTSTART")
	}

	start, allDay, err := parseTimeProp(dtStartProp, loc)
	if err != nil {
		return Event{}, fmt.Errorf("parse DTSTART: %w", err)
	}

	end, err := parseEventEnd(comp, start, allDay, loc)
	if err != nil {
		return Event{}, err
	}

	uid := SanitizeText(propText(comp, goical.PropUID), false)
	summary := SanitizeText(propText(comp, goical.PropSummary), false)
	description := SanitizeText(propText(comp, goical.PropDescription), true)
	location := SanitizeText(propText(comp, goical.PropLocation), false)
	status := strings.ToUpper(strings.TrimSpace(propText(comp, goical.PropStatus)))

	rruleRaw := ""
	if rp := comp.Props.Get(goical.PropRecurrenceRule); rp != nil {
		rruleRaw = SanitizeText(rp.Value, false)
	}

	sequence := 0
	if seqProp := comp.Props.Get(goical.PropSequence); seqProp != nil {
		if n, err := strconv.Atoi(strings.TrimSpace(seqProp.Value)); err == nil && n > 0 {
			sequence = n
		}
	}
	extraProps := extractExtraProps(comp)

	exDates := parseExDates(comp, loc)
	recurrenceID, err := parseRecurrenceID(comp, loc)
	if err != nil {
		return Event{}, fmt.Errorf("parse RECURRENCE-ID: %w", err)
	}

	hasAttendee := len(comp.Props.Values(goical.PropAttendee)) > 0
	hasOrganizer := comp.Props.Get(goical.PropOrganizer) != nil
	reminder, hasComplexChildren := extractAlarms(comp.Children)
	hasComplexRRule := rruleRaw != "" && !isSimpleEditableRRule(rruleRaw)
	hasMultiDayTimed := !allDay && end.After(start) &&
		(!sameCalendarDay(start, end) || !sameCalendarDay(start.In(loc), end.In(loc)))
	protected := hasAttendee ||
		hasOrganizer ||
		recurrenceID != nil ||
		hasComplexChildren ||
		len(exDates) > 0 ||
		hasComplexRRule ||
		hasMultiDayTimed

	return Event{
		UID:          uid,
		Summary:      summary,
		Description:  description,
		Location:     location,
		Start:        start,
		End:          end,
		AllDay:       allDay,
		RRule:        rruleRaw,
		Reminder:     reminder,
		ExDates:      exDates,
		RecurrenceID: recurrenceID,
		Status:       status,
		Sequence:     sequence,
		ExtraProps:   extraProps,
		Protected:    protected,
		HasAttendee:  hasAttendee,
		HasOrganizer: hasOrganizer,
	}, nil
}

func parseEventEnd(comp *goical.Component, start time.Time, allDay bool, loc *time.Location) (time.Time, error) {
	if dtEndProp := comp.Props.Get(goical.PropDateTimeEnd); dtEndProp != nil {
		end, endAllDay, err := parseTimeProp(dtEndProp, loc)
		if err != nil {
			return time.Time{}, fmt.Errorf("parse DTEND: %w", err)
		}
		if allDay && !endAllDay {
			end = time.Date(end.Year(), end.Month(), end.Day(), 0, 0, 0, 0, start.Location())
		}
		if allDay && !end.After(start) {
			return start.AddDate(0, 0, 1), nil
		}
		if end.Before(start) {
			return start, nil
		}
		return end, nil
	}

	if durProp := comp.Props.Get(goical.PropDuration); durProp != nil {
		dur, err := durProp.Duration()
		if err != nil {
			return time.Time{}, fmt.Errorf("parse DURATION: %w", err)
		}
		if dur <= 0 && allDay {
			return start.AddDate(0, 0, 1), nil
		}
		if dur < 0 {
			return start, nil
		}
		return start.Add(dur), nil
	}

	if allDay {
		return start.AddDate(0, 0, 1), nil
	}
	return start, nil
}

func parseTimeProp(prop *goical.Prop, fallbackLoc *time.Location) (time.Time, bool, error) {
	raw := strings.TrimSpace(prop.Value)
	if raw == "" {
		return time.Time{}, false, errors.New("empty date/time value")
	}

	isDateValue := strings.EqualFold(prop.Params.Get(goical.ParamValue), string(goical.ValueDate)) ||
		(len(raw) == 8 && !strings.Contains(raw, "T"))
	if isDateValue {
		t, err := time.ParseInLocation("20060102", raw, fallbackLoc)
		if err != nil {
			return time.Time{}, true, fmt.Errorf("parse DATE %q: %w", raw, err)
		}
		return t, true, nil
	}

	if strings.HasSuffix(raw, "Z") {
		t, err := time.Parse("20060102T150405Z", raw)
		if err != nil {
			return time.Time{}, false, fmt.Errorf("parse UTC datetime %q: %w", raw, err)
		}
		return t, false, nil
	}

	tzLoc := ResolveLocation(prop.Params.Get(goical.ParamTimezoneID), fallbackLoc)
	t, err := time.ParseInLocation("20060102T150405", raw, tzLoc)
	if err != nil {
		return time.Time{}, false, fmt.Errorf("parse datetime %q: %w", raw, err)
	}
	return t, false, nil
}

func parseExDates(comp *goical.Component, loc *time.Location) []time.Time {
	props := comp.Props.Values(goical.PropExceptionDates)
	if len(props) == 0 {
		return nil
	}

	var exDates []time.Time
	for i := range props {
		p := props[i]
		parts := strings.Split(p.Value, ",")
		for _, part := range parts {
			part = strings.TrimSpace(part)
			if part == "" {
				continue
			}
			single := &goical.Prop{
				Name:   p.Name,
				Params: p.Params,
				Value:  part,
			}
			if t, _, err := parseTimeProp(single, loc); err == nil {
				exDates = append(exDates, t)
			}
		}
	}
	return exDates
}

func parseRecurrenceID(comp *goical.Component, loc *time.Location) (*time.Time, error) {
	prop := comp.Props.Get(goical.PropRecurrenceID)
	if prop == nil {
		return nil, nil
	}
	t, _, err := parseTimeProp(prop, loc)
	if err != nil {
		return nil, err
	}
	return &t, nil
}

func propText(comp *goical.Component, name string) string {
	prop := comp.Props.Get(name)
	if prop == nil {
		return ""
	}
	if text, err := prop.Text(); err == nil {
		return text
	}
	return prop.Value
}

func markSeriesOverridesProtected(events []Event) {
	overrideUIDs := make(map[string]struct{})
	for _, ev := range events {
		if ev.RecurrenceID != nil && ev.UID != "" {
			overrideUIDs[ev.UID] = struct{}{}
		}
	}
	if len(overrideUIDs) == 0 {
		return
	}
	for i := range events {
		if _, ok := overrideUIDs[events[i].UID]; ok {
			events[i].Protected = true
		}
	}
}

func isSimpleEditableRRule(raw string) bool {
	switch strings.ToUpper(strings.TrimSpace(raw)) {
	case "FREQ=DAILY", "FREQ=WEEKLY", "FREQ=MONTHLY", "FREQ=YEARLY":
		return true
	default:
		return false
	}
}

func sameCalendarDay(start, end time.Time) bool {
	endInStart := end.In(start.Location())
	return start.Year() == endInStart.Year() &&
		start.Month() == endInStart.Month() &&
		start.Day() == endInStart.Day()
}

var managedVEventProps = map[string]struct{}{
	goical.PropUID:            {},
	goical.PropDateTimeStamp:  {},
	goical.PropDateTimeStart:  {},
	goical.PropDateTimeEnd:    {},
	goical.PropDuration:       {},
	goical.PropSummary:        {},
	goical.PropLocation:       {},
	goical.PropDescription:    {},
	goical.PropRecurrenceRule: {},
	goical.PropSequence:       {},
	goical.PropLastModified:   {},
	goical.PropAttendee:       {},
	goical.PropOrganizer:      {},
	goical.PropExceptionDates: {},
	goical.PropRecurrenceID:   {},
}

func extractExtraProps(comp *goical.Component) []string {
	if comp == nil || len(comp.Props) == 0 {
		return nil
	}

	names := make([]string, 0, len(comp.Props))
	for name := range comp.Props {
		upper := strings.ToUpper(strings.TrimSpace(name))
		if _, managed := managedVEventProps[upper]; managed {
			continue
		}
		names = append(names, name)
	}
	if len(names) == 0 {
		return nil
	}
	sort.Strings(names)

	var extras []string
	for _, name := range names {
		for _, prop := range comp.Props[name] {
			if line, ok := formatExtraProp(prop); ok {
				extras = append(extras, line)
			}
		}
	}
	return extras
}

func formatExtraProp(prop goical.Prop) (string, bool) {
	name := strings.ToUpper(strings.TrimSpace(prop.Name))
	if name == "" || containsControlChar(name) || strings.ContainsAny(name, ";:") {
		return "", false
	}

	var b strings.Builder
	b.WriteString(name)

	if len(prop.Params) > 0 {
		paramKeys := make([]string, 0, len(prop.Params))
		for k := range prop.Params {
			paramKeys = append(paramKeys, k)
		}
		sort.Strings(paramKeys)

		for _, k := range paramKeys {
			pk := strings.ToUpper(strings.TrimSpace(k))
			if pk == "" || containsControlChar(pk) || strings.ContainsAny(pk, ";:=") {
				continue
			}
			vals := prop.Params[k]
			if len(vals) == 0 {
				continue
			}
			formattedVals := make([]string, 0, len(vals))
			for _, v := range vals {
				cleanVal := stripControlChars(strings.ReplaceAll(v, `"`, ""))
				if strings.ContainsAny(cleanVal, ";:,") {
					cleanVal = `"` + cleanVal + `"`
				}
				formattedVals = append(formattedVals, cleanVal)
			}
			b.WriteByte(';')
			b.WriteString(pk)
			b.WriteByte('=')
			b.WriteString(strings.Join(formattedVals, ","))
		}
	}

	b.WriteByte(':')
	b.WriteString(stripControlChars(prop.Value))
	return b.String(), true
}

func stripControlChars(s string) string {
	if !containsControlChar(s) {
		return s
	}
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		if r == '\r' || r == '\n' || containsControlChar(string(r)) {
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}
