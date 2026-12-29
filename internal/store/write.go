package store

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/google/uuid"

	"github.com/gtk32/moondial/internal/config"
	"github.com/gtk32/moondial/internal/ical"
)

// DefaultLocalCalendarName is the default directory name used when creating a
// local calendar interactively without specifying a custom name.
const DefaultLocalCalendarName = "personal"

// TrashRecord tracks a safely deleted .ics file so the UI can undo the deletion
// during the current session.
type TrashRecord struct {
	CalendarID   string
	UID          string
	Summary      string
	OriginalPath string
	TrashPath    string
}

// EditRecord tracks the previous .ics contents of an edited event so Vim-style
// undo can restore the exact prior version atomically.
type EditRecord struct {
	CalendarID    string
	UID           string
	Summary       string
	FilePath      string
	PreviousBytes []byte
}

// WritableCalendars returns all non-read-only calendars in configured order.
func (s *Store) WritableCalendars() []Calendar {
	out := make([]Calendar, 0, len(s.Calendars))
	for _, cal := range s.Calendars {
		if !cal.ReadOnly {
			out = append(out, cal)
		}
	}
	return out
}

// CreateEvent serializes ev as a strict RFC 5545 .ics file and writes it
// atomically (0600 + fsync + rename) into the chosen calendar directory.
func (s *Store) CreateEvent(calID string, ev ical.Event, now time.Time) (ical.Event, error) {
	cal, ok := s.CalendarByID(calID)
	if !ok {
		return ical.Event{}, fmt.Errorf("calendar %q not found", calID)
	}
	if cal.ReadOnly {
		return ical.Event{}, fmt.Errorf("calendar %q is read-only", cal.Name)
	}

	if strings.TrimSpace(ev.UID) == "" {
		ev.UID = uuid.NewString()
	}

	payload, err := ical.FormatICS(ev, now)
	if err != nil {
		return ical.Event{}, fmt.Errorf("format event: %w", err)
	}

	if err := os.MkdirAll(cal.Path, 0o700); err != nil {
		return ical.Event{}, fmt.Errorf("ensure calendar dir %q: %w", cal.Path, err)
	}

	dstPath, err := SafeJoin(cal.Path, ev.UID+".ics")
	if err != nil {
		return ical.Event{}, err
	}
	if err := VerifyInsideDir(cal.Path, dstPath); err != nil {
		return ical.Event{}, err
	}

	if err := WriteFileAtomic(cal.Path, dstPath, payload); err != nil {
		return ical.Event{}, err
	}

	ev.CalendarID = cal.ID
	ev.FilePath = dstPath
	if ev.End.IsZero() {
		if ev.AllDay {
			ev.End = ev.Start.AddDate(0, 0, 1)
		} else {
			ev.End = ev.Start.Add(time.Hour)
		}
	}

	s.Events = append(s.Events, ev)
	sortEvents(s.Events)
	return ev, nil
}

// UpdateEvent atomically overwrites an existing local, editable event's .ics
// file while preserving its UID, returning an EditRecord for session undo.
func (s *Store) UpdateEvent(oldEv, newEv ical.Event, now time.Time) (ical.Event, EditRecord, error) {
	cal, ok := s.CalendarByID(oldEv.CalendarID)
	if !ok {
		return ical.Event{}, EditRecord{}, fmt.Errorf("calendar %q not found", oldEv.CalendarID)
	}
	if cal.ReadOnly {
		return ical.Event{}, EditRecord{}, fmt.Errorf("calendar %q is read-only", cal.Name)
	}
	if oldEv.Protected {
		return ical.Event{}, EditRecord{}, errors.New("cannot edit protected external event")
	}
	if strings.TrimSpace(oldEv.FilePath) == "" {
		return ical.Event{}, EditRecord{}, errors.New("event has no backing .ics file")
	}
	if err := VerifyInsideDir(cal.Path, oldEv.FilePath); err != nil {
		return ical.Event{}, EditRecord{}, fmt.Errorf("refusing to edit outside calendar dir: %w", err)
	}

	prevBytes, err := readBoundedFile(oldEv.FilePath)
	if err != nil {
		return ical.Event{}, EditRecord{}, fmt.Errorf("read existing event: %w", err)
	}

	newEv.UID = oldEv.UID
	newEv.CalendarID = cal.ID
	newEv.FilePath = oldEv.FilePath
	newEv.Sequence = max(oldEv.Sequence, 0) + 1
	newEv.ExtraProps = oldEv.ExtraProps

	payload, err := ical.FormatICS(newEv, now)
	if err != nil {
		return ical.Event{}, EditRecord{}, fmt.Errorf("format updated event: %w", err)
	}

	if err := WriteFileAtomic(cal.Path, oldEv.FilePath, payload); err != nil {
		return ical.Event{}, EditRecord{}, err
	}

	if newEv.End.IsZero() {
		if newEv.AllDay {
			newEv.End = newEv.Start.AddDate(0, 0, 1)
		} else {
			newEv.End = newEv.Start.Add(time.Hour)
		}
	}

	s.removeEventsByFilePath(oldEv.FilePath)
	s.Events = append(s.Events, newEv)
	sortEvents(s.Events)

	return newEv, EditRecord{
		CalendarID:    cal.ID,
		UID:           oldEv.UID,
		Summary:       oldEv.Summary,
		FilePath:      oldEv.FilePath,
		PreviousBytes: prevBytes,
	}, nil
}

// RestoreEditedEvent writes the previous bytes from an EditRecord back to disk
// atomically and reloads the event into the in-memory store.
func (s *Store) RestoreEditedEvent(rec EditRecord, loc *time.Location) error {
	if loc == nil {
		loc = time.Local
	}
	cal, ok := s.CalendarByID(rec.CalendarID)
	if !ok {
		return fmt.Errorf("calendar %q not found", rec.CalendarID)
	}
	if cal.ReadOnly {
		return fmt.Errorf("calendar %q is read-only", cal.Name)
	}
	if err := VerifyInsideDir(cal.Path, rec.FilePath); err != nil {
		return fmt.Errorf("refusing to restore outside calendar dir: %w", err)
	}

	if err := WriteFileAtomic(cal.Path, rec.FilePath, rec.PreviousBytes); err != nil {
		return err
	}

	parsed, err := loadICSFile(cal.Path, rec.FilePath, cal.ID, loc)
	if err != nil {
		return err
	}

	s.removeEventsByFilePath(rec.FilePath)
	s.Events = append(s.Events, parsed...)
	sortEvents(s.Events)
	return nil
}

func readBoundedFile(path string) ([]byte, error) {
	in, err := os.Open(path) // #nosec G304 -- caller verified path inside calendar dir
	if err != nil {
		return nil, err
	}
	defer func() { _ = in.Close() }()

	data, err := io.ReadAll(io.LimitReader(in, maxICSFileBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxICSFileBytes {
		return nil, fmt.Errorf("%q exceeds maximum size", path)
	}
	return data, nil
}

// DeleteEvent moves a local, editable event's .ics file into the local trash
// directory rather than unlinking without recourse.
func (s *Store) DeleteEvent(ev ical.Event, trashBaseDir string) (TrashRecord, error) {
	cal, ok := s.CalendarByID(ev.CalendarID)
	if !ok {
		return TrashRecord{}, fmt.Errorf("calendar %q not found", ev.CalendarID)
	}
	if cal.ReadOnly {
		return TrashRecord{}, fmt.Errorf("calendar %q is read-only", cal.Name)
	}
	if ev.Protected {
		return TrashRecord{}, errors.New("cannot delete protected external event")
	}
	if strings.TrimSpace(ev.FilePath) == "" {
		return TrashRecord{}, errors.New("event has no backing .ics file")
	}
	if err := VerifyInsideDir(cal.Path, ev.FilePath); err != nil {
		return TrashRecord{}, fmt.Errorf("refusing to delete outside calendar dir: %w", err)
	}

	trashCalDir, err := SafeJoin(trashBaseDir, cal.ID)
	if err != nil {
		return TrashRecord{}, fmt.Errorf("resolve trash dir: %w", err)
	}
	if err := os.MkdirAll(trashCalDir, 0o700); err != nil {
		return TrashRecord{}, fmt.Errorf("create trash dir: %w", err)
	}

	trashName := fmt.Sprintf("%d-%s", time.Now().UTC().UnixNano(), filepath.Base(ev.FilePath))
	trashPath, err := SafeJoin(trashCalDir, trashName)
	if err != nil {
		return TrashRecord{}, fmt.Errorf("resolve trash filename: %w", err)
	}
	if err := VerifyInsideDir(trashCalDir, trashPath); err != nil {
		return TrashRecord{}, err
	}

	if err := moveFileSafe(ev.FilePath, trashPath); err != nil {
		return TrashRecord{}, fmt.Errorf("move event to trash: %w", err)
	}

	s.removeEventsByFilePath(ev.FilePath)

	return TrashRecord{
		CalendarID:   cal.ID,
		UID:          ev.UID,
		Summary:      ev.Summary,
		OriginalPath: ev.FilePath,
		TrashPath:    trashPath,
	}, nil
}

// RestoreEvent moves a trashed .ics file back to its original calendar
// directory and reloads it into the in-memory store.
func (s *Store) RestoreEvent(rec TrashRecord, loc *time.Location) error {
	if loc == nil {
		loc = time.Local
	}
	cal, ok := s.CalendarByID(rec.CalendarID)
	if !ok {
		return fmt.Errorf("calendar %q not found", rec.CalendarID)
	}
	if cal.ReadOnly {
		return fmt.Errorf("calendar %q is read-only", cal.Name)
	}
	if err := VerifyInsideDir(cal.Path, rec.OriginalPath); err != nil {
		return fmt.Errorf("refusing to restore outside calendar dir: %w", err)
	}

	if _, err := os.Stat(rec.OriginalPath); err == nil {
		return fmt.Errorf("cannot restore: %q already exists", filepath.Base(rec.OriginalPath))
	}

	if err := moveFileSafe(rec.TrashPath, rec.OriginalPath); err != nil {
		return fmt.Errorf("restore from trash: %w", err)
	}

	parsed, err := loadICSFile(cal.Path, rec.OriginalPath, cal.ID, loc)
	if err != nil {
		return err
	}

	s.Events = append(s.Events, parsed...)
	sortEvents(s.Events)
	return nil
}

func (s *Store) removeEventsByFilePath(path string) {
	clean := filepath.Clean(path)
	kept := s.Events[:0]
	for _, ev := range s.Events {
		if filepath.Clean(ev.FilePath) == clean {
			continue
		}
		kept = append(kept, ev)
	}
	s.Events = kept
}

// WriteFileAtomic writes data to dstPath inside dir using a private 0600
// O_CREATE|O_EXCL temporary file, fsync, and atomic os.Rename.
func WriteFileAtomic(dir, dstPath string, data []byte) error {
	if err := VerifyInsideDir(dir, dstPath); err != nil {
		return err
	}
	tmpName := ".tmp-" + uuid.NewString()
	tmpPath, err := SafeJoin(dir, tmpName)
	if err != nil {
		return err
	}

	f, err := os.OpenFile(tmpPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600) // #nosec G304 -- SafeJoin verified inside dir
	if err != nil {
		return fmt.Errorf("create temp file: %w", err)
	}

	cleanup := func() {
		_ = os.Remove(tmpPath)
	}

	if _, err := f.Write(data); err != nil {
		_ = f.Close()
		cleanup()
		return fmt.Errorf("write temp file: %w", err)
	}
	if err := f.Sync(); err != nil {
		_ = f.Close()
		cleanup()
		return fmt.Errorf("fsync temp file: %w", err)
	}
	if err := f.Close(); err != nil {
		cleanup()
		return fmt.Errorf("close temp file: %w", err)
	}

	if err := os.Rename(tmpPath, dstPath); err != nil {
		cleanup()
		return fmt.Errorf("atomic rename to %q: %w", dstPath, err)
	}
	return nil
}

func moveFileSafe(src, dst string) error {
	err := os.Rename(src, dst)
	if err == nil {
		return nil
	}
	if !errors.Is(err, syscall.EXDEV) {
		return err
	}

	// Cross-filesystem fallback: atomic copy to dst, then unlink src.
	in, err := os.Open(src) // #nosec G304 -- caller verified paths inside allowed dirs
	if err != nil {
		return err
	}
	data, readErr := io.ReadAll(io.LimitReader(in, maxICSFileBytes+1))
	_ = in.Close()
	if readErr != nil {
		return readErr
	}
	if len(data) > maxICSFileBytes {
		return fmt.Errorf("%q exceeds maximum size", src)
	}

	if err := WriteFileAtomic(filepath.Dir(dst), dst, data); err != nil {
		return err
	}
	return os.Remove(src)
}

// ValidateLocalCalendarName normalizes and validates a local calendar folder name.
// An empty input defaults to DefaultLocalCalendarName ("personal").
func ValidateLocalCalendarName(raw string) (string, error) {
	name := strings.TrimSpace(raw)
	if name == "" {
		return DefaultLocalCalendarName, nil
	}
	if strings.HasPrefix(name, ".") {
		return "", fmt.Errorf("calendar name %q must not start with '.'", name)
	}
	if err := config.ValidateSafeID(name); err != nil {
		return "", err
	}
	for _, r := range name {
		isSlug := (r >= 'a' && r <= 'z') ||
			(r >= 'A' && r <= 'Z') ||
			(r >= '0' && r <= '9') ||
			r == '-' || r == '_'
		if !isSlug {
			return "", fmt.Errorf("calendar name %q: use letters, numbers, '-' or '_'", name)
		}
	}
	return name, nil
}

// CreateLocalCalendar creates a private (0700) local vdir calendar folder under
// calendarsDir after validating the name and verifying path containment.
func CreateLocalCalendar(calendarsDir, rawName string) (string, string, error) {
	trimmedBase := strings.TrimSpace(calendarsDir)
	if trimmedBase == "" {
		return "", "", errors.New("calendars directory must not be empty")
	}
	cleanBase := filepath.Clean(trimmedBase)
	if cleanBase == "." {
		return "", "", errors.New("calendars directory must not be empty")
	}

	name, err := ValidateLocalCalendarName(rawName)
	if err != nil {
		return "", "", err
	}

	dirPath, err := SafeJoin(cleanBase, name)
	if err != nil {
		return "", "", err
	}

	if err := os.MkdirAll(cleanBase, 0o700); err != nil {
		return "", "", fmt.Errorf("create calendars directory %q: %w", cleanBase, err)
	}
	if err := VerifyInsideDir(cleanBase, dirPath); err != nil {
		return "", "", err
	}

	info, err := os.Lstat(dirPath)
	switch {
	case err == nil:
		if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
			return "", "", fmt.Errorf("path %q already exists and is not a directory", dirPath)
		}
		return name, dirPath, nil
	case !errors.Is(err, os.ErrNotExist):
		return "", "", fmt.Errorf("stat local calendar %q: %w", dirPath, err)
	}

	if err := os.Mkdir(dirPath, 0o700); err != nil {
		return "", "", fmt.Errorf("create local calendar %q: %w", name, err)
	}
	return name, dirPath, nil
}
