package datefmt

import (
	"testing"
	"time"
)

func TestParsePreset(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		want    Preset
		wantErr bool
	}{
		{name: "iso lowercase", input: "iso", want: PresetISO},
		{name: "nl uppercase with spaces", input: " NL ", want: PresetNL},
		{name: "eu", input: "eu", want: PresetEU},
		{name: "uk", input: "uk", want: PresetUK},
		{name: "us", input: "us", want: PresetUS},
		{name: "empty", input: "", wantErr: true},
		{name: "unknown", input: "de", wantErr: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := ParsePreset(tc.input)
			if (err != nil) != tc.wantErr {
				t.Fatalf("ParsePreset(%q) err = %v, wantErr = %v", tc.input, err, tc.wantErr)
			}
			if got != tc.want {
				t.Errorf("ParsePreset(%q) = %q, want %q", tc.input, got, tc.want)
			}
		})
	}
}

func TestFormatterPresets(t *testing.T) {
	sample := time.Date(2026, time.December, 23, 16, 43, 0, 0, time.UTC)
	end := time.Date(2026, time.December, 23, 18, 0, 0, 0, time.UTC)

	tests := []struct {
		name      string
		preset    Preset
		wantShort string
		wantLong  string
		wantTime  string
		wantRange string
		wantFirst string
	}{
		{
			name:      "iso",
			preset:    PresetISO,
			wantShort: "2026-12-23",
			wantLong:  "Wed, 2026-12-23",
			wantTime:  "16:43",
			wantRange: "16:43 – 18:00",
			wantFirst: "Mo",
		},
		{
			name:      "eu",
			preset:    PresetEU,
			wantShort: "23.12.2026",
			wantLong:  "Wed, 23 Dec 2026",
			wantTime:  "16:43",
			wantRange: "16:43 – 18:00",
			wantFirst: "Mo",
		},
		{
			name:      "nl",
			preset:    PresetNL,
			wantShort: "23-12-2026",
			wantLong:  "Wed, 23 Dec 2026",
			wantTime:  "16:43",
			wantRange: "16:43 – 18:00",
			wantFirst: "Mo",
		},
		{
			name:      "uk",
			preset:    PresetUK,
			wantShort: "23/12/2026",
			wantLong:  "Wed, 23 Dec 2026",
			wantTime:  "16:43",
			wantRange: "16:43 – 18:00",
			wantFirst: "Mo",
		},
		{
			name:      "us",
			preset:    PresetUS,
			wantShort: "12/23/2026",
			wantLong:  "Wed, Dec 23, 2026",
			wantTime:  "4:43 PM",
			wantRange: "4:43 PM – 6:00 PM",
			wantFirst: "Su",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			f, err := New(tc.preset, "", "", true)
			if err != nil {
				t.Fatalf("New(%q) unexpected error: %v", tc.preset, err)
			}
			if got := f.ShortDate(sample); got != tc.wantShort {
				t.Errorf("ShortDate() = %q, want %q", got, tc.wantShort)
			}
			if got := f.LongDate(sample); got != tc.wantLong {
				t.Errorf("LongDate() = %q, want %q", got, tc.wantLong)
			}
			if got := f.Time(sample); got != tc.wantTime {
				t.Errorf("Time() = %q, want %q", got, tc.wantTime)
			}
			if got := f.TimeRange(sample, end); got != tc.wantRange {
				t.Errorf("TimeRange() = %q, want %q", got, tc.wantRange)
			}
			if got := f.WeekdayHeaders()[0]; got != tc.wantFirst {
				t.Errorf("WeekdayHeaders()[0] = %q, want %q", got, tc.wantFirst)
			}
		})
	}
}

func TestNextPresetCycleAndOverrides(t *testing.T) {
	f, err := New(PresetISO, "", "", true)
	if err != nil {
		t.Fatalf("New() error: %v", err)
	}

	wantCycle := []Preset{PresetEU, PresetNL, PresetUK, PresetUS, PresetISO}
	for _, want := range wantCycle {
		f = f.NextPreset()
		if f.Preset != want {
			t.Fatalf("NextPreset() = %q, want %q", f.Preset, want)
		}
	}

	// Without overrides, cycling into US picks 12h and sunday.
	fUS, err := New(PresetUK, "", "", true)
	if err != nil {
		t.Fatalf("New() error: %v", err)
	}
	fUS = fUS.NextPreset()
	if fUS.TimeFormat != Time12H || fUS.WeekStart != WeekStartSunday {
		t.Errorf("US defaults not applied: got (%q, %q)", fUS.TimeFormat, fUS.WeekStart)
	}

	// Explicit overrides are preserved across preset cycling.
	locked, err := New(PresetUK, Time24H, WeekStartMonday, true)
	if err != nil {
		t.Fatalf("New() error: %v", err)
	}
	locked = locked.NextPreset()
	if locked.Preset != PresetUS || locked.TimeFormat != Time24H || locked.WeekStart != WeekStartMonday {
		t.Errorf("overrides not preserved: got (%q, %q, %q)", locked.Preset, locked.TimeFormat, locked.WeekStart)
	}
}

func TestDayHeader(t *testing.T) {
	today := time.Date(2026, time.December, 23, 15, 0, 0, 0, time.UTC)
	f, err := New(PresetNL, "", "", true)
	if err != nil {
		t.Fatalf("New() error: %v", err)
	}

	tests := []struct {
		name string
		day  time.Time
		want string
	}{
		{name: "today", day: today, want: "Today — Wed, 23 Dec 2026"},
		{name: "tomorrow", day: today.AddDate(0, 0, 1), want: "Tomorrow — Thu, 24 Dec 2026"},
		{name: "yesterday", day: today.AddDate(0, 0, -1), want: "Yesterday — Tue, 22 Dec 2026"},
		{name: "other day", day: today.AddDate(0, 0, 5), want: "Mon, 28 Dec 2026"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := f.DayHeader(tc.day, today); got != tc.want {
				t.Errorf("DayHeader() = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestParseDate(t *testing.T) {
	tests := []struct {
		name    string
		preset  Preset
		input   string
		want    time.Time
		wantErr bool
	}{
		{
			name:   "nl preset format",
			preset: PresetNL,
			input:  "23-12-2026",
			want:   time.Date(2026, 12, 23, 0, 0, 0, 0, time.UTC),
		},
		{
			name:   "iso always accepted in nl preset",
			preset: PresetNL,
			input:  "2026-12-23",
			want:   time.Date(2026, 12, 23, 0, 0, 0, 0, time.UTC),
		},
		{
			name:   "us preset format",
			preset: PresetUS,
			input:  "12/23/2026",
			want:   time.Date(2026, 12, 23, 0, 0, 0, 0, time.UTC),
		},
		{
			name:    "invalid date",
			preset:  PresetNL,
			input:   "32-12-2026",
			wantErr: true,
		},
		{
			name:    "empty",
			preset:  PresetISO,
			input:   "   ",
			wantErr: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			f, err := New(tc.preset, "", "", true)
			if err != nil {
				t.Fatalf("New() error: %v", err)
			}
			got, err := f.ParseDate(tc.input, time.UTC)
			if (err != nil) != tc.wantErr {
				t.Fatalf("ParseDate(%q) err = %v, wantErr = %v", tc.input, err, tc.wantErr)
			}
			if !tc.wantErr && !got.Equal(tc.want) {
				t.Errorf("ParseDate(%q) = %v, want %v", tc.input, got, tc.want)
			}
		})
	}
}

func TestStartOfWeekAndISOWeek(t *testing.T) {
	// Wednesday, 2026-12-23 (ISO week 52).
	wed := time.Date(2026, 12, 23, 14, 30, 0, 0, time.UTC)

	fMon, _ := New(PresetISO, "", WeekStartMonday, true)
	gotMon := fMon.StartOfWeek(wed)
	wantMon := time.Date(2026, 12, 21, 0, 0, 0, 0, time.UTC)
	if !gotMon.Equal(wantMon) {
		t.Errorf("StartOfWeek(Monday) = %v, want %v", gotMon, wantMon)
	}

	fSun, _ := New(PresetUS, "", WeekStartSunday, true)
	gotSun := fSun.StartOfWeek(wed)
	wantSun := time.Date(2026, 12, 20, 0, 0, 0, 0, time.UTC)
	if !gotSun.Equal(wantSun) {
		t.Errorf("StartOfWeek(Sunday) = %v, want %v", gotSun, wantSun)
	}

	if w := ISOWeekNumber(wed); w != 52 {
		t.Errorf("ISOWeekNumber() = %d, want 52", w)
	}

	weekTests := []struct {
		name    string
		year    int
		week    int
		want    time.Time
		wantErr bool
	}{
		{
			name: "2026 W01",
			year: 2026,
			week: 1,
			want: time.Date(2025, 12, 29, 0, 0, 0, 0, time.UTC),
		},
		{
			name: "2026 W53 (long ISO year)",
			year: 2026,
			week: 53,
			want: time.Date(2026, 12, 28, 0, 0, 0, 0, time.UTC),
		},
		{
			name:    "2025 W53 does not exist",
			year:    2025,
			week:    53,
			wantErr: true,
		},
		{
			name:    "week 0 invalid",
			year:    2026,
			week:    0,
			wantErr: true,
		},
	}

	for _, tc := range weekTests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := ISOWeekStart(tc.year, tc.week, time.UTC)
			if (err != nil) != tc.wantErr {
				t.Fatalf("ISOWeekStart(%d, %d) err = %v, wantErr = %v", tc.year, tc.week, err, tc.wantErr)
			}
			if !tc.wantErr && !got.Equal(tc.want) {
				t.Errorf("ISOWeekStart(%d, %d) = %v, want %v", tc.year, tc.week, got, tc.want)
			}
		})
	}
}
