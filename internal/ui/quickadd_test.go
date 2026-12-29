package ui

import (
	"testing"
	"time"

	"github.com/gtk32/moondial/internal/store"
)

func TestParseQuickAdd(t *testing.T) {
	day := time.Date(2026, time.December, 23, 0, 0, 0, 0, time.UTC)
	cals := []store.Calendar{
		{ID: "personal", Name: "Personal", Color: "#ff5189"},
		{ID: "work", Name: "Work", Color: "#79dac8"},
		{ID: "holidays", Name: "Holidays", Color: "#e3c78a", ReadOnly: true},
	}

	tests := []struct {
		name      string
		input     string
		wantCal   string
		wantTitle string
		wantAll   bool
		wantStart time.Time
		wantEnd   time.Time
		wantErr   bool
	}{
		{
			name:      "time range with calendar tag",
			input:     "14:00-15:30 Dentist @Personal",
			wantCal:   "personal",
			wantTitle: "Dentist",
			wantAll:   false,
			wantStart: time.Date(2026, 12, 23, 14, 0, 0, 0, time.UTC),
			wantEnd:   time.Date(2026, 12, 23, 15, 30, 0, 0, time.UTC),
		},
		{
			name:      "spaced time range with emoji shortcode",
			input:     "12:00 - 13:00 :coffee: test from moondial @Personal",
			wantCal:   "personal",
			wantTitle: "☕ test from moondial",
			wantAll:   false,
			wantStart: time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC),
			wantEnd:   time.Date(2026, 12, 23, 13, 0, 0, 0, time.UTC),
		},
		{
			name:      "time range with 'to' separator",
			input:     "09:00 to 10:30 Planning",
			wantCal:   "work",
			wantTitle: "Planning",
			wantAll:   false,
			wantStart: time.Date(2026, 12, 23, 9, 0, 0, 0, time.UTC),
			wantEnd:   time.Date(2026, 12, 23, 10, 30, 0, 0, time.UTC),
		},
		{
			name:      "asymmetric spacing 12:00- 13:00",
			input:     "12:00- 13:00 Quick Call",
			wantCal:   "work",
			wantTitle: "Quick Call",
			wantAll:   false,
			wantStart: time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC),
			wantEnd:   time.Date(2026, 12, 23, 13, 0, 0, 0, time.UTC),
		},
		{
			name:      "asymmetric spacing 12:00 -13:00",
			input:     "12:00 -13:00 Quick Call",
			wantCal:   "work",
			wantTitle: "Quick Call",
			wantAll:   false,
			wantStart: time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC),
			wantEnd:   time.Date(2026, 12, 23, 13, 0, 0, 0, time.UTC),
		},
		{
			name:      "single start time uses 1h default and default calendar",
			input:     "09:30 Coffee with Alex",
			wantCal:   "work",
			wantTitle: "Coffee with Alex",
			wantAll:   false,
			wantStart: time.Date(2026, 12, 23, 9, 30, 0, 0, time.UTC),
			wantEnd:   time.Date(2026, 12, 23, 10, 30, 0, 0, time.UTC),
		},
		{
			name:      "explicit allday keyword",
			input:     "allday Birthday Mom @personal",
			wantCal:   "personal",
			wantTitle: "Birthday Mom",
			wantAll:   true,
			wantStart: day,
			wantEnd:   day.AddDate(0, 0, 1),
		},
		{
			name:      "plain title defaults to allday",
			input:     "Release Day",
			wantCal:   "work",
			wantTitle: "Release Day",
			wantAll:   true,
			wantStart: day,
			wantEnd:   day.AddDate(0, 0, 1),
		},
		{
			name:    "read-only calendar rejected",
			input:   "10:00 Party @Holidays",
			wantErr: true,
		},
		{
			name:    "unknown calendar rejected",
			input:   "10:00 Party @Unknown",
			wantErr: true,
		},
		{
			name:    "end before start rejected",
			input:   "15:00-14:00 Backwards",
			wantErr: true,
		},
		{
			name:    "empty title after time rejected",
			input:   "14:00-15:00 @Personal",
			wantErr: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := ParseQuickAdd(tc.input, day, "work", cals)
			if (err != nil) != tc.wantErr {
				t.Fatalf("ParseQuickAdd(%q) err = %v, wantErr = %v", tc.input, err, tc.wantErr)
			}
			if tc.wantErr {
				return
			}
			if got.Calendar.ID != tc.wantCal {
				t.Errorf("calendar = %q, want %q", got.Calendar.ID, tc.wantCal)
			}
			if got.Event.Summary != tc.wantTitle {
				t.Errorf("summary = %q, want %q", got.Event.Summary, tc.wantTitle)
			}
			if got.Event.AllDay != tc.wantAll {
				t.Errorf("allDay = %v, want %v", got.Event.AllDay, tc.wantAll)
			}
			if !got.Event.Start.Equal(tc.wantStart) || !got.Event.End.Equal(tc.wantEnd) {
				t.Errorf("bounds = [%v, %v], want [%v, %v]", got.Event.Start, got.Event.End, tc.wantStart, tc.wantEnd)
			}
		})
	}
}

func TestResolveDefaultWritableCalendarPrefersPersonal(t *testing.T) {
	day := time.Date(2026, time.December, 23, 0, 0, 0, 0, time.UTC)
	// Simulate alphabetical auto-discovery where "holidays" precedes "personal".
	cals := []store.Calendar{
		{ID: "holidays", Name: "holidays", Color: "#ff5189"},
		{ID: "personal", Name: "personal", Color: "#79dac8"},
	}

	got, err := ParseQuickAdd("14:00 Dentist", day, "", cals)
	if err != nil {
		t.Fatalf("ParseQuickAdd() unexpected error: %v", err)
	}
	if got.Calendar.ID != "personal" {
		t.Errorf("default calendar = %q, want %q", got.Calendar.ID, "personal")
	}
}
