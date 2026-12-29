package ical

import (
	"math"
	"strconv"
	"strings"
	"time"

	goical "github.com/emersion/go-ical"
)

// ParseReminderDuration parses an RFC 5545 relative VALARM TRIGGER duration
// (such as "PT0S", "-PT15M", "-PT1H", "-P1D", or "-P1DT2H30M") into a
// time.Duration offset relative to event start.
func ParseReminderDuration(raw string) (time.Duration, bool) {
	s := strings.ToUpper(strings.TrimSpace(raw))
	if s == "" {
		return 0, false
	}

	sign := time.Duration(1)
	switch s[0] {
	case '-':
		sign = -1
		s = s[1:]
	case '+':
		s = s[1:]
	}

	if !strings.HasPrefix(s, "P") || len(s) < 2 {
		return 0, false
	}
	s = s[1:]

	datePart, timePart, hasTime := strings.Cut(s, "T")

	var total time.Duration
	parsedAny := false

	if datePart != "" {
		d, ok := parseDurationChunk(datePart, false)
		if !ok {
			return 0, false
		}
		total += d
		parsedAny = true
	}

	if hasTime {
		if timePart == "" {
			return 0, false
		}
		d, ok := parseDurationChunk(timePart, true)
		if !ok || total > time.Duration(math.MaxInt64)-d {
			return 0, false
		}
		total += d
		parsedAny = true
	}

	if !parsedAny {
		return 0, false
	}
	return sign * total, true
}

// FormatReminderLabel returns a concise English label for an RFC 5545 TRIGGER value.
func FormatReminderLabel(trigger string) string {
	norm := strings.ToUpper(strings.TrimSpace(trigger))
	switch norm {
	case "":
		return ""
	case "PT0S", "-PT0S", "PT0M", "-PT0M":
		return "At start"
	case "-PT10M":
		return "10 min before"
	case "-PT15M":
		return "15 min before"
	case "-PT30M":
		return "30 min before"
	case "-PT1H":
		return "1 hour before"
	case "-P1D":
		return "1 day before"
	default:
		return norm
	}
}

func parseDurationChunk(chunk string, isTime bool) (time.Duration, bool) {
	var (
		total  time.Duration
		numBuf strings.Builder
	)

	for i := 0; i < len(chunk); i++ {
		ch := chunk[i]
		if ch >= '0' && ch <= '9' {
			numBuf.WriteByte(ch)
			continue
		}
		if numBuf.Len() == 0 {
			return 0, false
		}
		val, err := strconv.ParseInt(numBuf.String(), 10, 64)
		if err != nil || val < 0 {
			return 0, false
		}
		numBuf.Reset()

		unit, ok := durationUnit(ch, isTime)
		if !ok || val > math.MaxInt64/int64(unit) {
			return 0, false
		}
		part := time.Duration(val) * unit
		if total > time.Duration(math.MaxInt64)-part {
			return 0, false
		}
		total += part
	}

	return total, numBuf.Len() == 0
}

func durationUnit(ch byte, isTime bool) (time.Duration, bool) {
	if !isTime {
		switch ch {
		case 'W':
			return 7 * 24 * time.Hour, true
		case 'D':
			return 24 * time.Hour, true
		default:
			return 0, false
		}
	}

	switch ch {
	case 'H':
		return time.Hour, true
	case 'M':
		return time.Minute, true
	case 'S':
		return time.Second, true
	default:
		return 0, false
	}
}

// extractAlarms inspects child components of a VEVENT. It returns the first
// parseable relative VALARM trigger (if any) and reports whether any child
// component is complex enough that editing via moondial's simple form would
// risk dropping properties (e.g. multiple alarms, REPEAT/DURATION, AUDIO/EMAIL).
func extractAlarms(children []*goical.Component) (string, bool) {
	if len(children) == 0 {
		return "", false
	}

	var firstTrigger string
	for _, child := range children {
		if !strings.EqualFold(child.Name, goical.CompAlarm) {
			continue
		}
		trigProp := child.Props.Get(goical.PropTrigger)
		if trigProp == nil {
			continue
		}
		if strings.EqualFold(trigProp.Params.Get(goical.ParamValue), string(goical.ValueDateTime)) {
			continue
		}
		val := strings.TrimSpace(trigProp.Value)
		if _, ok := ParseReminderDuration(val); ok && firstTrigger == "" {
			firstTrigger = val
		}
	}

	if len(children) == 1 && isSimpleDisplayAlarm(children[0]) {
		return firstTrigger, false
	}
	return firstTrigger, true
}

func isSimpleDisplayAlarm(child *goical.Component) bool {
	if !strings.EqualFold(child.Name, goical.CompAlarm) {
		return false
	}
	action := child.Props.Get(goical.PropAction)
	if action == nil || !strings.EqualFold(strings.TrimSpace(action.Value), "DISPLAY") {
		return false
	}
	if child.Props.Get(goical.PropRepeat) != nil || child.Props.Get(goical.PropDuration) != nil {
		return false
	}
	trig := child.Props.Get(goical.PropTrigger)
	if trig == nil || strings.EqualFold(trig.Params.Get(goical.ParamValue), string(goical.ValueDateTime)) {
		return false
	}
	_, ok := ParseReminderDuration(trig.Value)
	return ok
}
