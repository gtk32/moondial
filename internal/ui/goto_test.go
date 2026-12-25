package ui

import (
	"testing"
	"time"

	"github.com/gtk32/moondial/internal/datefmt"
)

func TestParseJumpTarget(t *testing.T) {
	base := time.Date(2026, time.December, 23, 14, 0, 0, 0, time.UTC)
	f, err := datefmt.New(datefmt.PresetNL, "", "", true)
	if err != nil {
		t.Fatalf("datefmt.New: %v", err)
	}

	tests := []struct {
		name    string
		input   string
		want    time.Time
		wantErr bool
	}{
		{name: "today", input: "today", want: time.Date(2026, 12, 23, 0, 0, 0, 0, time.UTC)},
		{name: "tomorrow", input: "tomorrow", want: time.Date(2026, 12, 24, 0, 0, 0, 0, time.UTC)},
		{name: "yesterday", input: "yesterday", want: time.Date(2026, 12, 22, 0, 0, 0, 0, time.UTC)},
		{name: "plus 7 days", input: "+7d", want: time.Date(2026, 12, 30, 0, 0, 0, 0, time.UTC)},
		{name: "minus 2 weeks", input: "-2w", want: time.Date(2026, 12, 9, 0, 0, 0, 0, time.UTC)},
		{name: "plus 1 month", input: "+1m", want: time.Date(2027, 1, 23, 0, 0, 0, 0, time.UTC)},
		{name: "plus 1 year", input: "+1y", want: time.Date(2027, 12, 23, 0, 0, 0, 0, time.UTC)},
		{name: "short ISO week", input: "W01", want: time.Date(2025, 12, 29, 0, 0, 0, 0, time.UTC)},
		{name: "explicit ISO week", input: "2027-W02", want: time.Date(2027, 1, 11, 0, 0, 0, 0, time.UTC)},
		{name: "year-month", input: "2027-03", want: time.Date(2027, 3, 1, 0, 0, 0, 0, time.UTC)},
		{name: "ISO date", input: "2027-03-15", want: time.Date(2027, 3, 15, 0, 0, 0, 0, time.UTC)},
		{name: "NL preset date", input: "15-03-2027", want: time.Date(2027, 3, 15, 0, 0, 0, 0, time.UTC)},
		{name: "empty fails", input: "  ", wantErr: true},
		{name: "invalid week fails", input: "W99", wantErr: true},
		{name: "garbage fails", input: "next tuesday please", wantErr: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := ParseJumpTarget(tc.input, base, f)
			if (err != nil) != tc.wantErr {
				t.Fatalf("ParseJumpTarget(%q) err = %v, wantErr = %v", tc.input, err, tc.wantErr)
			}
			if !tc.wantErr && !got.Equal(tc.want) {
				t.Errorf("ParseJumpTarget(%q) = %v, want %v", tc.input, got, tc.want)
			}
		})
	}
}
