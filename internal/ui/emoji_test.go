package ui

import (
	"strings"
	"testing"
	"time"

	"github.com/gtk32/moondial/internal/datefmt"
	"github.com/gtk32/moondial/internal/store"
)

func TestSuggestEmoji(t *testing.T) {
	tests := []struct {
		name      string
		title     string
		wantEmoji string
		wantFound bool
	}{
		{name: "coffee match", title: "Coffee with Alex", wantEmoji: "☕", wantFound: true},
		{name: "sport match", title: "Evening sport session", wantEmoji: "🏋️", wantFound: true},
		{name: "dentist match", title: "Dentist checkup", wantEmoji: "🦷", wantFound: true},
		{name: "flight punctuation", title: "Flight: AMS -> LHR", wantEmoji: "✈️", wantFound: true},
		{name: "word boundary avoids car in card", title: "Pick up credit card", wantFound: false},
		{name: "unmatched generic title", title: "Quarterly planning", wantFound: false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := SuggestEmoji(tc.title)
			if ok != tc.wantFound {
				t.Fatalf("SuggestEmoji(%q) found = %v, want %v (got %+v)", tc.title, ok, tc.wantFound, got)
			}
			if ok && got.emoji != tc.wantEmoji {
				t.Errorf("SuggestEmoji(%q) = %q, want %q", tc.title, got.emoji, tc.wantEmoji)
			}
		})
	}
}

func TestExpandEmojiShortcodesAndQuickAdd(t *testing.T) {
	tests := []struct {
		input string
		want  string
	}{
		{input: ":coffee: Catch-up", want: "☕ Catch-up"},
		{input: ":sport: Evening session", want: "🏋️ Evening session"},
		{input: ":unknown: stays intact", want: ":unknown: stays intact"},
		{input: "Regular title", want: "Regular title"},
	}

	for _, tc := range tests {
		if got := ExpandEmojiShortcodes(tc.input); got != tc.want {
			t.Errorf("ExpandEmojiShortcodes(%q) = %q, want %q", tc.input, got, tc.want)
		}
	}

	day := time.Date(2026, 12, 23, 0, 0, 0, 0, time.UTC)
	cals := []store.Calendar{{ID: "personal", Name: "Personal", Color: "#ff5189"}}
	res, err := ParseQuickAdd("14:00-15:00 :coffee: Catch-up @Personal", day, "personal", cals)
	if err != nil {
		t.Fatalf("ParseQuickAdd: %v", err)
	}
	if res.Event.Summary != "☕ Catch-up" {
		t.Errorf("QuickAdd summary = %q, want %q", res.Event.Summary, "☕ Catch-up")
	}
}

func TestStripAndApplyEmojiRoundTrip(t *testing.T) {
	emoji, clean := StripLeadingEmoji("☕ Morning Coffee")
	if emoji != "☕" || clean != "Morning Coffee" {
		t.Fatalf("StripLeadingEmoji = (%q, %q), want (☕, Morning Coffee)", emoji, clean)
	}

	// Applying the same emoji again must not duplicate it.
	if got := ApplyEmoji("☕", "☕ Morning Coffee"); got != "☕ Morning Coffee" {
		t.Errorf("ApplyEmoji duplicated prefix: %q", got)
	}
	if got := ApplyEmoji("", "Morning Coffee"); got != "Morning Coffee" {
		t.Errorf("ApplyEmoji(empty) = %q, want Morning Coffee", got)
	}

	// Form builder applies selected emoji cleanly.
	base := time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)
	f, _ := datefmt.New(datefmt.PresetNL, "", "", true)
	ev, err := buildEventFromForm(&eventFormData{
		Title:  "Morning Run",
		Emoji:  "🏃",
		Date:   "23-12-2026",
		AllDay: true,
	}, base, f)
	if err != nil {
		t.Fatalf("buildEventFromForm: %v", err)
	}
	if ev.Summary != "🏃 Morning Run" {
		t.Errorf("form summary = %q, want %q", ev.Summary, "🏃 Morning Run")
	}
}

func TestBuildEmojiSelectOptionsOrder(t *testing.T) {
	opts := BuildEmojiSelectOptions("Morning coffee chat")
	if len(opts) < 3 {
		t.Fatalf("expected full catalog options, got %d", len(opts))
	}
	if opts[0].Key != "None" || opts[0].Value != "" {
		t.Errorf("opts[0] = (%q, %q), want (None, \"\")", opts[0].Key, opts[0].Value)
	}
	if !strings.HasPrefix(opts[1].Key, "Suggested: ☕") || opts[1].Value != "☕" {
		t.Errorf("opts[1] = (%q, %q), want Suggested coffee", opts[1].Key, opts[1].Value)
	}
}
