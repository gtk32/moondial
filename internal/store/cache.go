package store

import (
	"bytes"
	"encoding/gob"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/gtk32/moondial/internal/config"
	"github.com/gtk32/moondial/internal/ical"
)

const (
	indexCacheVersion  = 2
	indexCacheFilename = "index.gob"
	maxIndexCacheBytes = 32 * 1024 * 1024 // 32 MiB
)

type indexCacheFile struct {
	Version    int
	FallbackTZ string
	Entries    map[string]cachedICSFile
}

type cachedICSFile struct {
	ModTimeUnixNano int64
	Size            int64
	Events          []cachedEvent
}

type cachedEvent struct {
	Event   ical.Event
	StartTZ string
	EndTZ   string
}

// LoadWithCache discovers calendars and loads .ics files using an mtime/size
// gob index cache under cacheDir to keep startup instant on large calendars.
// If cacheDir is empty or unreadable, it falls back cleanly to uncached loading.
func LoadWithCache(cfg config.Config, loc *time.Location, cacheDir string) (*Store, error) {
	if strings.TrimSpace(cacheDir) == "" {
		return Load(cfg, loc)
	}
	if loc == nil {
		loc = time.Local
	}

	calendars, err := DiscoverCalendars(cfg)
	if err != nil {
		return nil, err
	}

	st := &Store{Calendars: calendars}
	tzKey := locationCacheKey(loc)
	prevEntries := readIndexCache(cacheDir, tzKey)
	nextEntries := make(map[string]cachedICSFile)

	type parseJob struct {
		calID   string
		calDir  string
		icsPath string
		modNano int64
		size    int64
	}

	var jobs []parseJob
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
			if vErr := VerifyInsideDir(cal.Path, icsPath); vErr != nil {
				st.Warnings = append(st.Warnings, LoadWarning{
					CalendarID: cal.ID,
					FilePath:   icsPath,
					Err:        vErr,
				})
				continue
			}

			info, statErr := entry.Info()
			if statErr != nil {
				st.Warnings = append(st.Warnings, LoadWarning{
					CalendarID: cal.ID,
					FilePath:   icsPath,
					Err:        statErr,
				})
				continue
			}

			modNano := info.ModTime().UnixNano()
			size := info.Size()
			if hit, ok := prevEntries[icsPath]; ok && hit.ModTimeUnixNano == modNano && hit.Size == size {
				st.Events = append(st.Events, hydrateCachedEvents(hit.Events, cal.ID, icsPath, loc)...)
				nextEntries[icsPath] = hit
				continue
			}

			jobs = append(jobs, parseJob{
				calID:   cal.ID,
				calDir:  cal.Path,
				icsPath: icsPath,
				modNano: modNano,
				size:    size,
			})
		}
	}

	parsedChanged := false
	if len(jobs) > 0 {
		workers := max(runtime.NumCPU(), 2)
		if workers > len(jobs) {
			workers = len(jobs)
		}

		jobCh := make(chan parseJob, len(jobs))
		for _, j := range jobs {
			jobCh <- j
		}
		close(jobCh)

		var (
			mu       sync.Mutex
			wg       sync.WaitGroup
			parsed   []ical.Event
			warnings []LoadWarning
		)

		for range workers {
			wg.Add(1)
			go func() {
				defer wg.Done()
				for job := range jobCh {
					evs, pErr := loadICSFile(job.calDir, job.icsPath, job.calID, loc)
					mu.Lock()
					if pErr != nil {
						warnings = append(warnings, LoadWarning{
							CalendarID: job.calID,
							FilePath:   job.icsPath,
							Err:        pErr,
						})
					} else {
						parsed = append(parsed, evs...)
						nextEntries[job.icsPath] = cachedICSFile{
							ModTimeUnixNano: job.modNano,
							Size:            job.size,
							Events:          dehydrateEvents(evs),
						}
						parsedChanged = true
					}
					mu.Unlock()
				}
			}()
		}
		wg.Wait()

		st.Events = append(st.Events, parsed...)
		st.Warnings = append(st.Warnings, warnings...)
	}

	sortEvents(st.Events)
	sortWarnings(st.Warnings)

	// Persist refreshed index best-effort only when cache contents changed
	// (never fail calendar loading on cache IO).
	dirty := prevEntries == nil || parsedChanged || len(nextEntries) != len(prevEntries)
	if dirty {
		writeIndexCache(cacheDir, tzKey, nextEntries)
	}
	return st, nil
}

func dehydrateEvents(evs []ical.Event) []cachedEvent {
	out := make([]cachedEvent, len(evs))
	for i, ev := range evs {
		out[i] = cachedEvent{
			Event:   ev,
			StartTZ: ev.Start.Location().String(),
			EndTZ:   ev.End.Location().String(),
		}
	}
	return out
}

func hydrateCachedEvents(cached []cachedEvent, calID, icsPath string, fallback *time.Location) []ical.Event {
	out := make([]ical.Event, len(cached))
	for i, c := range cached {
		ev := c.Event
		ev.CalendarID = calID
		ev.FilePath = icsPath
		if c.StartTZ != "" {
			ev.Start = ev.Start.In(ical.ResolveLocation(c.StartTZ, fallback))
		}
		if c.EndTZ != "" {
			ev.End = ev.End.In(ical.ResolveLocation(c.EndTZ, fallback))
		}
		out[i] = ev
	}
	return out
}

func readIndexCache(cacheDir, tzKey string) map[string]cachedICSFile {
	cachePath, err := SafeJoin(cacheDir, indexCacheFilename)
	if err != nil {
		return nil
	}
	data, err := ReadFileBounded(cacheDir, cachePath, maxIndexCacheBytes)
	if err != nil {
		return nil
	}

	var cf indexCacheFile
	if err := gob.NewDecoder(bytes.NewReader(data)).Decode(&cf); err != nil {
		return nil
	}
	if cf.Version != indexCacheVersion || cf.FallbackTZ != tzKey || cf.Entries == nil {
		return nil
	}
	return cf.Entries
}

func writeIndexCache(cacheDir, tzKey string, entries map[string]cachedICSFile) {
	if err := os.MkdirAll(cacheDir, 0o700); err != nil {
		return
	}
	cachePath, err := SafeJoin(cacheDir, indexCacheFilename)
	if err != nil {
		return
	}

	var buf bytes.Buffer
	cf := indexCacheFile{
		Version:    indexCacheVersion,
		FallbackTZ: tzKey,
		Entries:    entries,
	}
	if err := gob.NewEncoder(&buf).Encode(cf); err != nil {
		return
	}
	_ = WriteFileAtomic(filepath.Clean(cacheDir), cachePath, buf.Bytes())
}

func locationCacheKey(loc *time.Location) string {
	name := loc.String()
	if name != "Local" {
		return name
	}
	if tz := strings.TrimSpace(os.Getenv("TZ")); tz != "" {
		return "Local:" + tz
	}
	if target, err := filepath.EvalSymlinks("/etc/localtime"); err == nil {
		return "Local:" + target
	}
	zone, offset := time.Now().In(loc).Zone()
	return fmt.Sprintf("Local:%s:%d", zone, offset)
}
