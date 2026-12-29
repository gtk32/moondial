package ical

import (
	"bytes"
	"strings"
	"testing"
	"time"
)

func TestFormatICSRoundTrip(t *testing.T) {
	amsterdam := mustLoadLocation(t, "Europe/Amsterdam")
	now := time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)

	tests := []struct {
		name string
		ev   Event
	}{
		{
			name: "timed event with TZID, escaping, emoji, and RRULE",
			ev: Event{
				UID:         "uid-timed-001",
				Summary:     "Sprint Review, Demo; & Pizza 🍕",
				Location:    "Room 4, Floor 2; HQ",
				Description: "Agenda:\n- Demo\n- Retro \\ notes\nLong line with emojis 🎉🎊🚀✨🌟 to verify RFC 5545 75-octet UTF-8-safe folding across boundaries",
				Start:       time.Date(2026, 12, 23, 14, 0, 0, 0, amsterdam),
				End:         time.Date(2026, 12, 23, 15, 30, 0, 0, amsterdam),
				RRule:       "FREQ=WEEKLY",
				Reminder:    "-PT15M",
			},
		},
		{
			name: "all-day single day event",
			ev: Event{
				UID:     "uid-allday-001",
				Summary: "Christmas Day 🎄",
				Start:   time.Date(2026, 12, 25, 0, 0, 0, 0, amsterdam),
				End:     time.Date(2026, 12, 26, 0, 0, 0, 0, amsterdam),
				AllDay:  true,
			},
		},
		{
			name: "UTC timed event",
			ev: Event{
				UID:     "uid-utc-001",
				Summary: "Release Window",
				Start:   time.Date(2026, 12, 24, 9, 0, 0, 0, time.UTC),
				End:     time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC),
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			raw, err := FormatICS(tc.ev, now)
			if err != nil {
				t.Fatalf("FormatICS() error: %v", err)
			}

			// Verify strict CRLF and <= 75 octets per folded line.
			if !bytes.Contains(raw, []byte("PRODID:"+ProdID+"\r\n")) {
				t.Errorf("missing moondial PRODID in:\n%s", string(raw))
			}
			for _, line := range strings.Split(strings.TrimSuffix(string(raw), "\r\n"), "\r\n") {
				if len(line) > maxFoldOctets {
					t.Errorf("line exceeds %d octets (%d): %q", maxFoldOctets, len(line), line)
				}
			}

			// Parse back and verify round-trip fidelity.
			parsed, err := Parse(bytes.NewReader(raw), amsterdam)
			if err != nil {
				t.Fatalf("Parse(round-trip) error: %v", err)
			}
			if len(parsed) != 1 {
				t.Fatalf("len(parsed) = %d, want 1", len(parsed))
			}

			got := parsed[0]
			if got.UID != tc.ev.UID {
				t.Errorf("UID = %q, want %q", got.UID, tc.ev.UID)
			}
			if got.Summary != tc.ev.Summary {
				t.Errorf("Summary = %q, want %q", got.Summary, tc.ev.Summary)
			}
			if got.Location != tc.ev.Location {
				t.Errorf("Location = %q, want %q", got.Location, tc.ev.Location)
			}
			if got.Description != tc.ev.Description {
				t.Errorf("Description = %q, want %q", got.Description, tc.ev.Description)
			}
			if got.AllDay != tc.ev.AllDay {
				t.Errorf("AllDay = %v, want %v", got.AllDay, tc.ev.AllDay)
			}
			if got.RRule != tc.ev.RRule {
				t.Errorf("RRule = %q, want %q", got.RRule, tc.ev.RRule)
			}
			if got.Reminder != tc.ev.Reminder {
				t.Errorf("Reminder = %q, want %q", got.Reminder, tc.ev.Reminder)
			}
			if !got.Start.Equal(tc.ev.Start) || !got.End.Equal(tc.ev.End) {
				t.Errorf("bounds = [%v, %v], want [%v, %v]", got.Start, got.End, tc.ev.Start, tc.ev.End)
			}
		})
	}
}

func TestFormatICSInjectionPreventionAndValidation(t *testing.T) {
	now := time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)

	// Attempt RFC 5545 property injection via CRLF in Summary and Description.
	ev := Event{
		UID:         "uid-inject-test",
		Summary:     "Innocent\r\nATTENDEE:mailto:attacker@evil.example\x00",
		Description: "Line1\r\nBEGIN:VALARM\r\nTRIGGER:-PT1M",
		Start:       time.Date(2026, 12, 23, 10, 0, 0, 0, time.UTC),
		End:         time.Date(2026, 12, 23, 11, 0, 0, 0, time.UTC),
	}

	raw, err := FormatICS(ev, now)
	if err != nil {
		t.Fatalf("FormatICS() unexpected error: %v", err)
	}

	parsed, err := Parse(bytes.NewReader(raw), time.UTC)
	if err != nil {
		t.Fatalf("Parse() error: %v", err)
	}
	if len(parsed) != 1 {
		t.Fatalf("expected 1 event, got %d", len(parsed))
	}
	if parsed[0].HasAttendee {
		t.Fatal("CRLF injection created an ATTENDEE property!")
	}
	if strings.ContainsRune(parsed[0].Summary, '\x00') {
		t.Fatal("NUL control character was not stripped")
	}

	// Reject unsafe/invalid event definitions.
	invalidCases := []struct {
		name string
		ev   Event
	}{
		{
			name: "empty UID",
			ev:   Event{Summary: "Test", Start: now},
		},
		{
			name: "path traversal UID",
			ev:   Event{UID: "../evil", Summary: "Test", Start: now},
		},
		{
			name: "CRLF in UID",
			ev:   Event{UID: "ok\r\nATTENDEE:x", Summary: "Test", Start: now},
		},
		{
			name: "empty summary",
			ev:   Event{UID: "u1", Summary: "   ", Start: now},
		},
		{
			name: "end before start",
			ev:   Event{UID: "u1", Summary: "Test", Start: now, End: now.Add(-time.Hour)},
		},
		{
			name: "invalid RRULE",
			ev:   Event{UID: "u1", Summary: "Test", Start: now, RRule: "FREQ=FOOBAR"},
		},
		{
			name: "CRLF in RRULE",
			ev:   Event{UID: "u1", Summary: "Test", Start: now, RRule: "FREQ=DAILY\r\nATTENDEE:x"},
		},
		{
			name: "CRLF in ExtraProps",
			ev:   Event{UID: "u1", Summary: "Test", Start: now, ExtraProps: []string{"URL:https://example.com\r\nATTENDEE:x"}},
		},
	}

	for _, tc := range invalidCases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := FormatICS(tc.ev, now); err == nil {
				t.Errorf("FormatICS(%s) expected error, got nil", tc.name)
			}
		})
	}
}

func TestSequenceAndExtraPropsRoundTrip(t *testing.T) {
	now := time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)
	origICS := strings.Join([]string{
		"BEGIN:VCALENDAR",
		"VERSION:2.0",
		"BEGIN:VEVENT",
		"UID:meta-roundtrip-1",
		"SEQUENCE:2",
		"DTSTART:20261223T100000Z",
		"DTEND:20261223T110000Z",
		"SUMMARY:External Client Event",
		"CATEGORIES:Work,Planning",
		"URL:https://example.com/meet",
		"CLASS:PRIVATE",
		"TRANSP:TRANSPARENT",
		"END:VEVENT",
		"END:VCALENDAR",
		"",
	}, "\r\n")

	parsed, err := Parse(strings.NewReader(origICS), time.UTC)
	if err != nil {
		t.Fatalf("Parse() error: %v", err)
	}
	if len(parsed) != 1 {
		t.Fatalf("len(parsed) = %d, want 1", len(parsed))
	}
	ev := parsed[0]
	if ev.Sequence != 2 {
		t.Fatalf("ev.Sequence = %d, want 2", ev.Sequence)
	}
	if len(ev.ExtraProps) != 4 {
		t.Fatalf("ev.ExtraProps = %v, want 4 preserved properties", ev.ExtraProps)
	}

	ev.Sequence++
	ev.Summary = "Edited in Moondial"
	raw, err := FormatICS(ev, now)
	if err != nil {
		t.Fatalf("FormatICS() error: %v", err)
	}
	out := string(raw)
	for _, want := range []string{
		"SEQUENCE:3\r\n",
		"CATEGORIES:Work,Planning\r\n",
		"URL:https://example.com/meet\r\n",
		"CLASS:PRIVATE\r\n",
		"TRANSP:TRANSPARENT\r\n",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("FormatICS output missing %q:\n%s", want, out)
		}
	}
}
