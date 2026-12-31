package store

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/gtk32/moondial/internal/config"
	"github.com/gtk32/moondial/internal/ical"
)

const (
	maxICSFileBytes  = 10 * 1024 * 1024 // 10 MiB per .ics file
	maxMetaFileBytes = 1024             // 1 KiB for vdir displayname/color metadata
)

// DefaultPalette provides Moonfly Neon accent colors assigned deterministically
// to calendars without an explicit color.
var DefaultPalette = []string{
	"#ff5189", // Crimson Pink
	"#79dac8", // Electric Turquoise
	"#ae81ff", // Neon Violet
	"#36c692", // Mint Emerald
	"#e3c78a", // Warm Gold
	"#74b2ff", // Sky Blue
}

// Calendar describes a discovered or configured local vdir calendar.
type Calendar struct {
	ID       string
	Name     string
	Icon     string
	Path     string
	Color    string
	ReadOnly bool
	Hidden   bool
}

// LoadWarning records a non-fatal error encountered while reading a single .ics file.
type LoadWarning struct {
	CalendarID string
	FilePath   string
	Err        error
}

// Store holds all discovered calendars, parsed events, and non-fatal load warnings.
type Store struct {
	Calendars []Calendar
	Events    []ical.Event
	Warnings  []LoadWarning
}

// DiscoverCalendars merges explicit config calendar blocks with auto-discovered
// subdirectories under cfg.CalendarsDir.
func DiscoverCalendars(cfg config.Config) ([]Calendar, error) {
	calendars := make([]Calendar, 0, len(cfg.Calendars))
	seenIDs := make(map[string]struct{})
	seenPaths := make(map[string]struct{})

	for _, c := range cfg.Calendars {
		cal := buildCalendarFromConfig(c, len(calendars))
		calendars = append(calendars, cal)
		seenIDs[cal.ID] = struct{}{}
		seenPaths[filepath.Clean(cal.Path)] = struct{}{}
	}

	if strings.TrimSpace(cfg.CalendarsDir) == "" {
		return calendars, nil
	}

	entries, err := os.ReadDir(cfg.CalendarsDir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return calendars, nil
		}
		return nil, fmt.Errorf("read calendars_dir %q: %w", cfg.CalendarsDir, err)
	}

	for _, entry := range entries {
		if !entry.IsDir() || strings.HasPrefix(entry.Name(), ".") {
			continue
		}
		id := entry.Name()
		if err := config.ValidateSafeID(id); err != nil {
			continue
		}
		dirPath := filepath.Clean(filepath.Join(cfg.CalendarsDir, id))
		if _, exists := seenPaths[dirPath]; exists {
			continue
		}
		if _, exists := seenIDs[id]; exists {
			continue
		}

		cal := buildDiscoveredCalendar(id, dirPath, len(calendars))
		calendars = append(calendars, cal)
		seenIDs[id] = struct{}{}
		seenPaths[dirPath] = struct{}{}
	}

	return calendars, nil
}

// Load discovers calendars and parses all .ics files in parallel.
func Load(cfg config.Config, loc *time.Location) (*Store, error) {
	if loc == nil {
		loc = time.Local
	}

	calendars, err := DiscoverCalendars(cfg)
	if err != nil {
		return nil, err
	}

	st := &Store{
		Calendars: calendars,
	}

	type fileJob struct {
		calID   string
		calDir  string
		icsPath string
	}

	var jobs []fileJob
	for _, cal := range calendars {
		entries, readErr := os.ReadDir(cal.Path)
		if readErr != nil {
			if errors.Is(readErr, os.ErrNotExist) {
				continue
			}
			st.Warnings = append(st.Warnings, LoadWarning{
				CalendarID: cal.ID,
				FilePath:   cal.Path,
				Err:        readErr,
			})
			continue
		}

		for _, entry := range entries {
			if entry.IsDir() || !strings.HasSuffix(strings.ToLower(entry.Name()), ".ics") {
				continue
			}
			icsPath, joinErr := SafeJoin(cal.Path, entry.Name())
			if joinErr != nil {
				st.Warnings = append(st.Warnings, LoadWarning{
					CalendarID: cal.ID,
					FilePath:   entry.Name(),
					Err:        joinErr,
				})
				continue
			}
			jobs = append(jobs, fileJob{
				calID:   cal.ID,
				calDir:  cal.Path,
				icsPath: icsPath,
			})
		}
	}

	if len(jobs) == 0 {
		return st, nil
	}

	workers := runtime.NumCPU()
	if workers < 2 {
		workers = 2
	}
	if workers > len(jobs) {
		workers = len(jobs)
	}

	jobCh := make(chan fileJob, len(jobs))
	for _, j := range jobs {
		jobCh <- j
	}
	close(jobCh)

	var (
		mu       sync.Mutex
		wg       sync.WaitGroup
		events   []ical.Event
		warnings []LoadWarning
	)

	for range workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for job := range jobCh {
				parsed, parseErr := loadICSFile(job.calDir, job.icsPath, job.calID, loc)
				mu.Lock()
				if parseErr != nil {
					warnings = append(warnings, LoadWarning{
						CalendarID: job.calID,
						FilePath:   job.icsPath,
						Err:        parseErr,
					})
				} else {
					events = append(events, parsed...)
				}
				mu.Unlock()
			}
		}()
	}
	wg.Wait()

	sortEvents(events)
	sortWarnings(warnings)

	st.Events = events
	st.Warnings = append(st.Warnings, warnings...)
	return st, nil
}

// CalendarByID finds a calendar by its unique ID.
func (s *Store) CalendarByID(id string) (Calendar, bool) {
	for _, cal := range s.Calendars {
		if cal.ID == id {
			return cal, true
		}
	}
	return Calendar{}, false
}

// ToggleHidden flips visibility of the calendar matching id.
func (s *Store) ToggleHidden(id string) bool {
	for i := range s.Calendars {
		if s.Calendars[i].ID == id {
			s.Calendars[i].Hidden = !s.Calendars[i].Hidden
			return true
		}
	}
	return false
}

// OccurrencesInRange expands events intersecting [start, end). When
// includeHidden is false, events belonging to hidden calendars are skipped.
func (s *Store) OccurrencesInRange(start, end time.Time, loc *time.Location, includeHidden bool) []ical.Occurrence {
	visible := s.visibleEvents(includeHidden)
	return ical.Expand(visible, start, end, loc)
}

// SearchOccurrences finds matching occurrences across all years without a
// fixed date window. When pastOnly is false, only events on or after
// todayStart are returned (ascending). When pastOnly is true, only events
// strictly before todayStart are returned (descending, most recent first).
func (s *Store) SearchOccurrences(query string, todayStart time.Time, pastOnly bool, loc *time.Location, includeHidden bool) []ical.Occurrence {
	visible := s.visibleEvents(includeHidden)
	return ical.Search(visible, ical.SearchOptions{
		Query:      query,
		TodayStart: todayStart,
		PastOnly:   pastOnly,
		Loc:        loc,
	})
}

// OccurrencesOnDay returns sorted, overlap-annotated occurrences for a single
// calendar day across all visible calendars.
func (s *Store) OccurrencesOnDay(day time.Time, loc *time.Location) []ical.Occurrence {
	if loc == nil {
		loc = time.Local
	}
	dayStart := time.Date(day.Year(), day.Month(), day.Day(), 0, 0, 0, 0, loc)
	dayEnd := dayStart.AddDate(0, 0, 1)

	expanded := s.OccurrencesInRange(dayStart, dayEnd, loc, false)
	return ical.ForDay(expanded, dayStart)
}

func (s *Store) visibleEvents(includeHidden bool) []ical.Event {
	if includeHidden {
		return s.Events
	}
	hidden := make(map[string]struct{})
	for _, cal := range s.Calendars {
		if cal.Hidden {
			hidden[cal.ID] = struct{}{}
		}
	}
	if len(hidden) == 0 {
		return s.Events
	}

	out := make([]ical.Event, 0, len(s.Events))
	for _, ev := range s.Events {
		if _, skip := hidden[ev.CalendarID]; skip {
			continue
		}
		out = append(out, ev)
	}
	return out
}

func buildCalendarFromConfig(c config.CalendarConfig, idx int) Calendar {
	name := ical.SanitizeText(c.Name, false)
	if name == "" {
		name = readVdirMeta(c.Path, "displayname")
	}
	if name == "" {
		name = ical.SanitizeText(c.ID, false)
	}

	color := strings.TrimSpace(c.Color)
	if color == "" {
		color = sanitizeMetaColor(readVdirMeta(c.Path, "color"))
	}
	if color == "" {
		color = DefaultPalette[idx%len(DefaultPalette)]
	}

	return Calendar{
		ID:       c.ID,
		Name:     name,
		Icon:     ical.SanitizeText(c.Icon, false),
		Path:     filepath.Clean(c.Path),
		Color:    color,
		ReadOnly: c.ReadOnly,
	}
}

func buildDiscoveredCalendar(id, dirPath string, idx int) Calendar {
	name := readVdirMeta(dirPath, "displayname")
	if name == "" {
		name = ical.SanitizeText(id, false)
	}
	color := sanitizeMetaColor(readVdirMeta(dirPath, "color"))
	if color == "" {
		color = DefaultPalette[idx%len(DefaultPalette)]
	}
	return Calendar{
		ID:    id,
		Name:  name,
		Path:  dirPath,
		Color: color,
	}
}

func readVdirMeta(dirPath, filename string) string {
	metaPath, err := SafeJoin(dirPath, filename)
	if err != nil {
		return ""
	}
	if err := VerifyInsideDir(dirPath, metaPath); err != nil {
		return ""
	}
	f, err := os.Open(metaPath) // #nosec G304 -- verified inside calendar dir
	if err != nil {
		return ""
	}
	defer func() { _ = f.Close() }()

	data, err := io.ReadAll(io.LimitReader(f, maxMetaFileBytes))
	if err != nil {
		return ""
	}
	return ical.SanitizeText(strings.TrimSpace(string(data)), false)
}

func sanitizeMetaColor(raw string) string {
	// vdirsyncer color metadata may be #rrggbb or #rrggbbaa; strip alpha if present.
	s := strings.TrimSpace(raw)
	if len(s) == 9 && s[0] == '#' {
		s = s[:7]
	}
	if len(s) != 7 || s[0] != '#' {
		return ""
	}
	for _, c := range s[1:] {
		isHex := (c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')
		if !isHex {
			return ""
		}
	}
	return s
}

func loadICSFile(calDir, icsPath, calID string, loc *time.Location) ([]ical.Event, error) {
	if err := VerifyInsideDir(calDir, icsPath); err != nil {
		return nil, err
	}

	f, err := os.Open(icsPath) // #nosec G304 -- verified inside calendar dir
	if err != nil {
		return nil, fmt.Errorf("open %q: %w", icsPath, err)
	}
	defer func() { _ = f.Close() }()

	limited := io.LimitReader(f, maxICSFileBytes+1)
	data, err := io.ReadAll(limited)
	if err != nil {
		return nil, fmt.Errorf("read %q: %w", icsPath, err)
	}
	if len(data) > maxICSFileBytes {
		return nil, fmt.Errorf("%q exceeds maximum size (%d bytes)", icsPath, maxICSFileBytes)
	}

	parsed, err := ical.Parse(strings.NewReader(string(data)), loc)
	if err != nil {
		return nil, fmt.Errorf("parse %q: %w", icsPath, err)
	}

	for i := range parsed {
		parsed[i].CalendarID = calID
		parsed[i].FilePath = icsPath
	}
	return parsed, nil
}

func sortEvents(events []ical.Event) {
	sort.Slice(events, func(i, j int) bool {
		if !events[i].Start.Equal(events[j].Start) {
			return events[i].Start.Before(events[j].Start)
		}
		if events[i].CalendarID != events[j].CalendarID {
			return events[i].CalendarID < events[j].CalendarID
		}
		return events[i].UID < events[j].UID
	})
}

func sortWarnings(warnings []LoadWarning) {
	sort.Slice(warnings, func(i, j int) bool {
		return warnings[i].FilePath < warnings[j].FilePath
	})
}
