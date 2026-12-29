package ical

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/teambition/rrule-go"
)

// ProdID is the RFC 5545 product identifier emitted by moondial.
const ProdID = "-//moondial//moondial//EN"

const maxFoldOctets = 75

// FormatICS serializes a single Event into a strict RFC 5545 VCALENDAR payload
// with proper text escaping, CRLF line endings, and 75-octet UTF-8-safe folding.
func FormatICS(ev Event, now time.Time) ([]byte, error) {
	if err := validateWritableEvent(ev); err != nil {
		return nil, err
	}
	if now.IsZero() {
		now = time.Now().UTC()
	}

	start := ev.Start
	end := ev.End
	if end.IsZero() {
		if ev.AllDay {
			end = start.AddDate(0, 0, 1)
		} else {
			end = start.Add(time.Hour)
		}
	}

	lines := []string{
		"BEGIN:VCALENDAR",
		"VERSION:2.0",
		"PRODID:" + ProdID,
		"BEGIN:VEVENT",
		"UID:" + ev.UID,
		"DTSTAMP:" + now.UTC().Format("20060102T150405Z"),
		"SEQUENCE:" + strconv.Itoa(max(ev.Sequence, 0)),
	}

	dtStartLine, dtEndLine := formatStartEndLines(start, end, ev.AllDay)
	lines = append(lines, dtStartLine, dtEndLine)
	lines = append(lines, "SUMMARY:"+escapeICSText(ev.Summary))

	if loc := strings.TrimSpace(ev.Location); loc != "" {
		lines = append(lines, "LOCATION:"+escapeICSText(loc))
	}
	if desc := strings.TrimSpace(ev.Description); desc != "" {
		lines = append(lines, "DESCRIPTION:"+escapeICSText(desc))
	}
	if rule := strings.TrimSpace(ev.RRule); rule != "" {
		lines = append(lines, "RRULE:"+rule)
	}
	for _, extra := range ev.ExtraProps {
		if trimmed := strings.TrimSpace(extra); trimmed != "" {
			lines = append(lines, trimmed)
		}
	}
	if rem := strings.TrimSpace(ev.Reminder); rem != "" {
		lines = append(lines,
			"BEGIN:VALARM",
			"ACTION:DISPLAY",
			"TRIGGER:"+rem,
			"DESCRIPTION:Reminder",
			"END:VALARM",
		)
	}

	lines = append(lines, "END:VEVENT", "END:VCALENDAR")

	var b strings.Builder
	for _, line := range lines {
		b.WriteString(foldICSLine(line))
		b.WriteString("\r\n")
	}
	return []byte(b.String()), nil
}

func validateWritableEvent(ev Event) error {
	if err := validateUID(ev.UID); err != nil {
		return err
	}
	if strings.TrimSpace(ev.Summary) == "" {
		return errors.New("event summary must not be empty")
	}
	if ev.Start.IsZero() {
		return errors.New("event start time must not be zero")
	}
	if !ev.End.IsZero() && ev.End.Before(ev.Start) {
		return errors.New("event end time must not precede start time")
	}
	if rule := strings.TrimSpace(ev.RRule); rule != "" {
		if containsControlChar(rule) {
			return errors.New("RRULE must not contain control characters")
		}
		if _, err := rrule.StrToROption(rule); err != nil {
			return fmt.Errorf("invalid RRULE %q: %w", rule, err)
		}
	}
	if rem := strings.TrimSpace(ev.Reminder); rem != "" {
		if containsControlChar(rem) {
			return errors.New("reminder trigger must not contain control characters")
		}
		if _, ok := ParseReminderDuration(rem); !ok {
			return fmt.Errorf("invalid reminder trigger %q", rem)
		}
	}
	for _, extra := range ev.ExtraProps {
		if containsControlChar(extra) {
			return errors.New("extra property must not contain control characters")
		}
		if !strings.Contains(extra, ":") {
			return fmt.Errorf("invalid extra property %q: missing colon", extra)
		}
	}
	return nil
}

func validateUID(uid string) error {
	if strings.TrimSpace(uid) == "" {
		return errors.New("event UID must not be empty")
	}
	if strings.Contains(uid, "..") || strings.ContainsAny(uid, `/\`) {
		return fmt.Errorf("invalid UID %q: unsafe path characters", uid)
	}
	if containsControlChar(uid) {
		return fmt.Errorf("invalid UID %q: control characters not allowed", uid)
	}
	return nil
}

func formatStartEndLines(start, end time.Time, allDay bool) (string, string) {
	if allDay {
		s := time.Date(start.Year(), start.Month(), start.Day(), 0, 0, 0, 0, time.UTC)
		days := calendarDaysBetween(start, end)
		if days < 1 {
			days = 1
		}
		e := s.AddDate(0, 0, days)
		return "DTSTART;VALUE=DATE:" + s.Format("20060102"),
			"DTEND;VALUE=DATE:" + e.Format("20060102")
	}

	tzid := ianaTimezoneName(start.Location())
	if tzid != "" && tzid != "UTC" {
		return fmt.Sprintf("DTSTART;TZID=%s:%s", tzid, start.Format("20060102T150405")),
			fmt.Sprintf("DTEND;TZID=%s:%s", tzid, end.In(start.Location()).Format("20060102T150405"))
	}

	return "DTSTART:" + start.UTC().Format("20060102T150405Z"),
		"DTEND:" + end.UTC().Format("20060102T150405Z")
}

func ianaTimezoneName(loc *time.Location) string {
	if loc == nil {
		return ""
	}
	name := loc.String()
	if name == "" || name == "UTC" {
		return name
	}
	if name != "Local" {
		if !containsControlChar(name) && !strings.ContainsAny(name, ";:") {
			return name
		}
		return ""
	}

	// Best-effort resolve Linux /etc/localtime symlink to an IANA zone name
	// so recurring events preserve wall-clock time across DST on remote servers.
	if tz := strings.TrimSpace(os.Getenv("TZ")); tz != "" && !strings.HasPrefix(tz, ":") && !containsControlChar(tz) {
		if _, err := time.LoadLocation(tz); err == nil {
			return tz
		}
	}
	if target, err := filepath.EvalSymlinks("/etc/localtime"); err == nil {
		if _, after, ok := strings.Cut(target, "zoneinfo/"); ok && after != "" {
			if _, err := time.LoadLocation(after); err == nil {
				return after
			}
		}
	}
	return ""
}

// escapeICSText escapes RFC 5545 TEXT values and strips raw control characters
// to prevent iCalendar property injection.
func escapeICSText(s string) string {
	normalized := strings.ReplaceAll(s, "\r\n", "\n")
	normalized = strings.ReplaceAll(normalized, "\r", "\n")

	var b strings.Builder
	b.Grow(len(normalized))

	for _, r := range normalized {
		switch r {
		case '\\':
			b.WriteString(`\\`)
		case ';':
			b.WriteString(`\;`)
		case ',':
			b.WriteString(`\,`)
		case '\n':
			b.WriteString(`\n`)
		case '\t':
			b.WriteRune('\t')
		default:
			if unicode.IsControl(r) {
				continue
			}
			b.WriteRune(r)
		}
	}
	return b.String()
}

// foldICSLine folds a single RFC 5545 content line at 75 octets on UTF-8 rune
// boundaries using CRLF + single space continuations.
func foldICSLine(line string) string {
	if len(line) <= maxFoldOctets {
		return line
	}

	var b strings.Builder
	octets := 0
	limit := maxFoldOctets

	for _, r := range line {
		rLen := utf8.RuneLen(r)
		if octets > 0 && octets+rLen > limit {
			b.WriteString("\r\n ")
			octets = 1 // continuation leading space counts toward 75-octet limit
		}
		b.WriteRune(r)
		octets += rLen
	}

	return b.String()
}

func containsControlChar(s string) bool {
	for _, r := range s {
		if unicode.IsControl(r) {
			return true
		}
	}
	return false
}
