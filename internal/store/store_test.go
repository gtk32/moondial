package store

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gtk32/moondial/internal/config"
)

func TestSafeJoinAndPathTraversalRejection(t *testing.T) {
	base := t.TempDir()

	valid, err := SafeJoin(base, "event-123.ics")
	if err != nil {
		t.Fatalf("SafeJoin(valid) unexpected error: %v", err)
	}
	if valid != filepath.Join(base, "event-123.ics") {
		t.Errorf("SafeJoin = %q, want %q", valid, filepath.Join(base, "event-123.ics"))
	}

	badNames := []string{
		"",
		".",
		"..",
		"../secret.ics",
		"sub/event.ics",
		`sub\event.ics`,
		"foo..bar.ics",
		"bad\nname.ics",
	}
	for _, name := range badNames {
		if _, err := SafeJoin(base, name); err == nil {
			t.Errorf("SafeJoin(%q) expected error, got nil", name)
		}
	}
}

func TestVerifyInsideDirRejectsSymlinkEscape(t *testing.T) {
	calDir := t.TempDir()
	outsideDir := t.TempDir()

	secretFile := filepath.Join(outsideDir, "secret.ics")
	if err := os.WriteFile(secretFile, []byte("secret"), 0o600); err != nil {
		t.Fatalf("write secret file: %v", err)
	}

	linkPath := filepath.Join(calDir, "escape.ics")
	if err := os.Symlink(secretFile, linkPath); err != nil {
		t.Fatalf("create symlink: %v", err)
	}

	if err := VerifyInsideDir(calDir, linkPath); err == nil {
		t.Fatal("VerifyInsideDir() allowed symlink escape, expected error")
	}
}

func TestVerifyInsideDirRejectsDanglingSymlink(t *testing.T) {
	calDir := t.TempDir()
	outsideDir := t.TempDir()

	danglingTarget := filepath.Join(outsideDir, "nonexistent.ics")
	linkPath := filepath.Join(calDir, "dangling.ics")
	if err := os.Symlink(danglingTarget, linkPath); err != nil {
		t.Fatalf("create dangling symlink: %v", err)
	}

	if err := VerifyInsideDir(calDir, linkPath); err == nil {
		t.Fatal("VerifyInsideDir() allowed dangling symlink, expected error")
	}
}

func TestReadFileBoundedRejectsOversizedAndSymlinkEscape(t *testing.T) {
	baseDir := t.TempDir()
	outsideDir := t.TempDir()

	okPath := filepath.Join(baseDir, "small.bin")
	if err := os.WriteFile(okPath, []byte("hello"), 0o600); err != nil {
		t.Fatalf("write small file: %v", err)
	}
	got, err := ReadFileBounded(baseDir, okPath, 5)
	if err != nil || string(got) != "hello" {
		t.Fatalf("ReadFileBounded(exact limit) = (%q, %v), want (%q, nil)", got, err, "hello")
	}

	if _, err := ReadFileBounded(baseDir, okPath, 4); err == nil {
		t.Fatal("ReadFileBounded(oversized) expected error, got nil")
	}

	outsideFile := filepath.Join(outsideDir, "secret.bin")
	if err := os.WriteFile(outsideFile, []byte("secret"), 0o600); err != nil {
		t.Fatalf("write outside file: %v", err)
	}
	linkPath := filepath.Join(baseDir, "escape.bin")
	if err := os.Symlink(outsideFile, linkPath); err != nil {
		t.Fatalf("symlink: %v", err)
	}
	if _, err := ReadFileBounded(baseDir, linkPath, 1024); err == nil {
		t.Fatal("ReadFileBounded(symlink escape) expected error, got nil")
	}
}

func TestDiscoverAndLoadVdirCalendars(t *testing.T) {
	root := t.TempDir()
	personalDir := filepath.Join(root, "personal")
	workDir := filepath.Join(root, "work")
	outsideDir := t.TempDir()

	for _, d := range []string{personalDir, workDir} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatalf("mkdir %q: %v", d, err)
		}
	}

	// Write vdir metadata for auto-discovered "work" calendar.
	if err := os.WriteFile(filepath.Join(workDir, "displayname"), []byte("Work Calendar\n"), 0o600); err != nil {
		t.Fatalf("write displayname: %v", err)
	}
	if err := os.WriteFile(filepath.Join(workDir, "color"), []byte("#79dac8ff\n"), 0o600); err != nil {
		t.Fatalf("write color: %v", err)
	}

	personalICS := strings.Join([]string{
		"BEGIN:VCALENDAR",
		"VERSION:2.0",
		"BEGIN:VEVENT",
		"UID:p-1",
		"DTSTART:20261223T140000Z",
		"DTEND:20261223T153000Z",
		"SUMMARY:Dentist",
		"END:VEVENT",
		"END:VCALENDAR",
		"",
	}, "\r\n")
	workICS := strings.Join([]string{
		"BEGIN:VCALENDAR",
		"VERSION:2.0",
		"BEGIN:VEVENT",
		"UID:w-1",
		"DTSTART:20261223T150000Z",
		"DTEND:20261223T160000Z",
		"SUMMARY:Sprint Review",
		"END:VEVENT",
		"END:VCALENDAR",
		"",
	}, "\r\n")

	if err := os.WriteFile(filepath.Join(personalDir, "p-1.ics"), []byte(personalICS), 0o600); err != nil {
		t.Fatalf("write personal ics: %v", err)
	}
	if err := os.WriteFile(filepath.Join(workDir, "w-1.ics"), []byte(workICS), 0o600); err != nil {
		t.Fatalf("write work ics: %v", err)
	}
	// Add a corrupt .ics file to verify non-fatal warning handling.
	if err := os.WriteFile(filepath.Join(workDir, "broken.ics"), []byte("NOT VALID ICS"), 0o600); err != nil {
		t.Fatalf("write broken ics: %v", err)
	}
	// Add a symlink escape .ics file inside personalDir to verify it is blocked.
	secretICS := filepath.Join(outsideDir, "secret.ics")
	if err := os.WriteFile(secretICS, []byte(personalICS), 0o600); err != nil {
		t.Fatalf("write secret ics: %v", err)
	}
	if err := os.Symlink(secretICS, filepath.Join(personalDir, "escape.ics")); err != nil {
		t.Fatalf("symlink escape: %v", err)
	}

	cfg := config.Config{
		CalendarsDir: root,
		Calendars: []config.CalendarConfig{
			{
				ID:    "personal",
				Name:  "Personal",
				Icon:  "󰋜",
				Path:  personalDir,
				Color: "#ff5189",
			},
		},
	}

	st, err := Load(cfg, time.UTC)
	if err != nil {
		t.Fatalf("Load() unexpected error: %v", err)
	}

	if len(st.Calendars) != 2 {
		t.Fatalf("len(Calendars) = %d, want 2: %+v", len(st.Calendars), st.Calendars)
	}

	workCal, ok := st.CalendarByID("work")
	if !ok {
		t.Fatal("auto-discovered calendar 'work' missing")
	}
	if workCal.Name != "Work Calendar" || workCal.Color != "#79dac8" {
		t.Errorf("work metadata mismatch: %+v", workCal)
	}

	// Only p-1 and w-1 should be loaded; broken.ics and escape.ics become warnings.
	if len(st.Events) != 2 {
		t.Fatalf("len(Events) = %d, want 2: %+v", len(st.Events), st.Events)
	}
	if len(st.Warnings) != 2 {
		t.Fatalf("len(Warnings) = %d, want 2 (broken + symlink escape): %+v", len(st.Warnings), st.Warnings)
	}

	// Query Dec 23: p-1 (14:00-15:30) and w-1 (15:00-16:00) should both be flagged overlapping.
	day := time.Date(2026, 12, 23, 0, 0, 0, 0, time.UTC)
	occs := st.OccurrencesOnDay(day, time.UTC)
	if len(occs) != 2 {
		t.Fatalf("len(OccurrencesOnDay) = %d, want 2", len(occs))
	}
	if !occs[0].Overlaps || !occs[1].Overlaps {
		t.Errorf("expected both events to be marked overlapping: %+v", occs)
	}

	// Hiding 'work' removes w-1 and clears the overlap on p-1.
	if !st.ToggleHidden("work") {
		t.Fatal("ToggleHidden(work) returned false")
	}
	occsAfterHide := st.OccurrencesOnDay(day, time.UTC)
	if len(occsAfterHide) != 1 || occsAfterHide[0].UID != "p-1" || occsAfterHide[0].Overlaps {
		t.Errorf("unexpected occurrences after hiding work: %+v", occsAfterHide)
	}
}

func TestClassifySyncErrorSanitizesTerminalEscapes(t *testing.T) {
	osc52 := "\x1b]52;c;cHduZWQ=\x07"
	rawErr := errors.New("exit status 1")
	output := "remote: \x1b[31mHTTP 500\x1b[0m " + osc52 + "boom\n\x1b[0m\n"

	got := ClassifySyncError(rawErr, output, false)
	if got == nil {
		t.Fatal("ClassifySyncError() returned nil")
	}
	msg := got.Error()
	if strings.Contains(msg, "\x1b") || strings.Contains(msg, "\x07") {
		t.Errorf("ClassifySyncError() leaked escape sequence: %q", msg)
	}
	if !strings.Contains(msg, "HTTP 500 boom") {
		t.Errorf("ClassifySyncError() = %q, want sanitized error line", msg)
	}
}

func TestBuildCalendarFromConfigSanitizesNameAndIcon(t *testing.T) {
	dir := t.TempDir()
	cal := buildCalendarFromConfig(config.CalendarConfig{
		ID:   "personal",
		Name: "\x1b]52;c;cHdu\x07Per\u202esonal",
		Icon: "\x1b[31m󰋜\x1b[0m",
		Path: dir,
	}, 0)

	if cal.Name != "Personal" {
		t.Errorf("cal.Name = %q, want %q", cal.Name, "Personal")
	}
	if cal.Icon != "󰋜" {
		t.Errorf("cal.Icon = %q, want %q", cal.Icon, "󰋜")
	}
}

func TestLimitedTailBufferBoundsMemoryAndKeepsTail(t *testing.T) {
	b := &limitedTailBuffer{limit: 10}
	for _, chunk := range []string{"123456", "7890", "ABCDEF"} {
		n, err := b.Write([]byte(chunk))
		if err != nil || n != len(chunk) {
			t.Fatalf("Write(%q) = (%d, %v), want (%d, nil)", chunk, n, err, len(chunk))
		}
	}
	if got := b.String(); got != "7890ABCDEF" {
		t.Errorf("limitedTailBuffer = %q, want %q", got, "7890ABCDEF")
	}

	// Single write larger than limit keeps only the trailing limit bytes.
	if _, err := b.Write([]byte("0123456789final-err!")); err != nil {
		t.Fatalf("Write(large): %v", err)
	}
	if got := b.String(); got != "final-err!" {
		t.Errorf("limitedTailBuffer(large) = %q, want %q", got, "final-err!")
	}
}
