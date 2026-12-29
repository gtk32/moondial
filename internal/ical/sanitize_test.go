package ical

import (
	"strings"
	"testing"
	"time"
)

func TestSanitizeTextStripsTerminalEscapes(t *testing.T) {
	tests := []struct {
		name          string
		input         string
		allowNewlines bool
		want          string
	}{
		{
			name:          "strips CSI color and clear screen",
			input:         "\x1b[31mRed\x1b[0m \x1b[2JMeeting ☕",
			allowNewlines: false,
			want:          "Red Meeting ☕",
		},
		{
			name:          "strips OSC clipboard and title injection",
			input:         "\x1b]52;c;cHduZWQ=\x07Safe Title\x1b]2;hijack\x1b\\",
			allowNewlines: false,
			want:          "Safe Title",
		},
		{
			name:          "strips NUL and BEL while keeping description newlines",
			input:         "Line 1\x07\nLine 2\x00\tTabbed",
			allowNewlines: true,
			want:          "Line 1\nLine 2\tTabbed",
		},
		{
			name:          "collapses newlines in single-line summary",
			input:         "Hello\nWorld",
			allowNewlines: false,
			want:          "Hello World",
		},
		{
			name:          "strips Unicode BiDi override and isolate controls",
			input:         "Standup \u202eReversed\u2069 \u200fOK",
			allowNewlines: false,
			want:          "Standup Reversed OK",
		},
		{
			name:          "strips colon-subparameter truecolor CSI without residue",
			input:         "\x1b[38:2:255:0:0mAlert\x1b[>4;2m!",
			allowNewlines: false,
			want:          "Alert!",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := SanitizeText(tc.input, tc.allowNewlines); got != tc.want {
				t.Errorf("SanitizeText(%q, %v) = %q, want %q", tc.input, tc.allowNewlines, got, tc.want)
			}
		})
	}
}

func TestComplexEventsMarkedProtected(t *testing.T) {
	tests := []struct {
		name          string
		ics           string
		wantProtected bool
	}{
		{
			name: "simple weekly event remains editable",
			ics: strings.Join([]string{
				"BEGIN:VCALENDAR", "VERSION:2.0",
				"BEGIN:VEVENT", "UID:simple-1",
				"DTSTART:20261223T090000Z", "DTEND:20261223T100000Z",
				"SUMMARY:Simple Weekly", "RRULE:FREQ=WEEKLY",
				"END:VEVENT", "END:VCALENDAR", "",
			}, "\r\n"),
			wantProtected: false,
		},
		{
			name: "simple DISPLAY VALARM remains editable and preserves reminder",
			ics: strings.Join([]string{
				"BEGIN:VCALENDAR", "VERSION:2.0",
				"BEGIN:VEVENT", "UID:alarm-simple",
				"DTSTART:20261223T090000Z", "DTEND:20261223T100000Z",
				"SUMMARY:With Simple Reminder",
				"BEGIN:VALARM", "ACTION:DISPLAY", "TRIGGER:-PT15M", "DESCRIPTION:Remind", "END:VALARM",
				"END:VEVENT", "END:VCALENDAR", "",
			}, "\r\n"),
			wantProtected: false,
		},
		{
			name: "complex repeating VALARM marks event protected",
			ics: strings.Join([]string{
				"BEGIN:VCALENDAR", "VERSION:2.0",
				"BEGIN:VEVENT", "UID:alarm-complex",
				"DTSTART:20261223T090000Z", "DTEND:20261223T100000Z",
				"SUMMARY:With Repeating Reminder",
				"BEGIN:VALARM", "ACTION:DISPLAY", "TRIGGER:-PT15M", "REPEAT:3", "DURATION:PT5M", "DESCRIPTION:Remind", "END:VALARM",
				"END:VEVENT", "END:VCALENDAR", "",
			}, "\r\n"),
			wantProtected: true,
		},
		{
			name: "complex RRULE with BYDAY marks event protected",
			ics: strings.Join([]string{
				"BEGIN:VCALENDAR", "VERSION:2.0",
				"BEGIN:VEVENT", "UID:complex-rrule",
				"DTSTART:20261223T090000Z", "DTEND:20261223T100000Z",
				"SUMMARY:MWF Standup", "RRULE:FREQ=WEEKLY;BYDAY=MO,WE,FR",
				"END:VEVENT", "END:VCALENDAR", "",
			}, "\r\n"),
			wantProtected: true,
		},
		{
			name: "EXDATE marks event protected",
			ics: strings.Join([]string{
				"BEGIN:VCALENDAR", "VERSION:2.0",
				"BEGIN:VEVENT", "UID:exdate-1",
				"DTSTART:20261223T090000Z", "DTEND:20261223T100000Z",
				"SUMMARY:Weekly with Exception", "RRULE:FREQ=WEEKLY",
				"EXDATE:20261230T090000Z",
				"END:VEVENT", "END:VCALENDAR", "",
			}, "\r\n"),
			wantProtected: true,
		},
		{
			name: "multi-VEVENT file marks all events protected",
			ics: strings.Join([]string{
				"BEGIN:VCALENDAR", "VERSION:2.0",
				"BEGIN:VEVENT", "UID:bundle-1",
				"DTSTART:20261223T090000Z", "DTEND:20261223T100000Z", "SUMMARY:One",
				"END:VEVENT",
				"BEGIN:VEVENT", "UID:bundle-2",
				"DTSTART:20261224T090000Z", "DTEND:20261224T100000Z", "SUMMARY:Two",
				"END:VEVENT", "END:VCALENDAR", "",
			}, "\r\n"),
			wantProtected: true,
		},
		{
			name: "overnight timed event marks event protected",
			ics: strings.Join([]string{
				"BEGIN:VCALENDAR", "VERSION:2.0",
				"BEGIN:VEVENT", "UID:overnight-1",
				"DTSTART:20261223T220000Z", "DTEND:20261224T020000Z",
				"SUMMARY:Night Shift",
				"END:VEVENT", "END:VCALENDAR", "",
			}, "\r\n"),
			wantProtected: true,
		},
		{
			name: "multi-day all-day event remains editable",
			ics: strings.Join([]string{
				"BEGIN:VCALENDAR", "VERSION:2.0",
				"BEGIN:VEVENT", "UID:vacation-5d",
				"DTSTART;VALUE=DATE:20261223", "DTEND;VALUE=DATE:20261228",
				"SUMMARY:Winter Vacation",
				"END:VEVENT", "END:VCALENDAR", "",
			}, "\r\n"),
			wantProtected: false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			events, err := Parse(strings.NewReader(tc.ics), time.UTC)
			if err != nil {
				t.Fatalf("Parse() error: %v", err)
			}
			for i, ev := range events {
				if ev.Protected != tc.wantProtected {
					t.Errorf("events[%d].Protected = %v, want %v", i, ev.Protected, tc.wantProtected)
				}
			}
		})
	}
}

func TestParseAndDescribeRRuleSanitizesTerminalEscapes(t *testing.T) {
	osc52 := "\x1b]52;c;cHduZWQ=\x07"
	ics := strings.Join([]string{
		"BEGIN:VCALENDAR",
		"VERSION:2.0",
		"BEGIN:VEVENT",
		"UID:evil-" + osc52 + "uid",
		"DTSTART:20261223T090000Z",
		"DTEND:20261223T100000Z",
		"SUMMARY:Meeting",
		"RRULE:X-EVIL=" + osc52 + "CUSTOM",
		"END:VEVENT",
		"END:VCALENDAR",
		"",
	}, "\r\n")

	events, err := Parse(strings.NewReader(ics), time.UTC)
	if err != nil {
		t.Fatalf("Parse() error: %v", err)
	}
	if len(events) != 1 {
		t.Fatalf("len(events) = %d, want 1", len(events))
	}

	ev := events[0]
	if strings.Contains(ev.UID, "\x1b") || strings.Contains(ev.UID, "\x07") {
		t.Errorf("ev.UID retained escape sequence: %q", ev.UID)
	}
	if strings.Contains(ev.RRule, "\x1b") || strings.Contains(ev.RRule, "\x07") {
		t.Errorf("ev.RRule retained escape sequence: %q", ev.RRule)
	}

	// Direct defense-in-depth check on DescribeRRule as well.
	described := DescribeRRule("X-EVIL=" + osc52 + "\x1b[31mRAW\x1b[0m")
	if strings.Contains(described, "\x1b") || strings.Contains(described, "\x07") {
		t.Errorf("DescribeRRule retained escape sequence: %q", described)
	}
	if described != "X-EVIL=RAW" {
		t.Errorf("DescribeRRule = %q, want %q", described, "X-EVIL=RAW")
	}
}
