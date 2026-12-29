package store

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/fsnotify/fsnotify"
)

const defaultWatchDebounce = 250 * time.Millisecond

// Watcher monitors local vdir calendar directories for .ics changes and
// emits a single debounced notification per filesystem burst.
type Watcher struct {
	fsw      *fsnotify.Watcher
	events   chan struct{}
	done     chan struct{}
	debounce time.Duration
	closeMu  sync.Mutex
	watched  map[string]struct{}
	closed   bool
}

// NewWatcher starts watching all existing directories in dirs. Non-existent
// directories are silently skipped so startup never fails on an empty setup.
func NewWatcher(dirs []string, debounce time.Duration) (*Watcher, error) {
	if debounce <= 0 {
		debounce = defaultWatchDebounce
	}

	fsw, err := fsnotify.NewWatcher()
	if err != nil {
		return nil, err
	}

	seen := make(map[string]struct{}, len(dirs))
	for _, dir := range dirs {
		clean := filepath.Clean(dir)
		if _, dup := seen[clean]; dup {
			continue
		}
		if info, statErr := os.Stat(clean); statErr != nil || !info.IsDir() {
			continue
		}
		if addErr := fsw.Add(clean); addErr != nil {
			_ = fsw.Close()
			return nil, addErr
		}
		seen[clean] = struct{}{}
	}

	w := &Watcher{
		fsw:      fsw,
		events:   make(chan struct{}, 1),
		done:     make(chan struct{}),
		debounce: debounce,
		watched:  seen,
	}
	go w.loop()
	return w, nil
}

// AddDirs starts watching any existing directories in dirs not yet watched.
// Non-existent directories are silently skipped.
func (w *Watcher) AddDirs(dirs []string) error {
	w.closeMu.Lock()
	defer w.closeMu.Unlock()
	if w.closed {
		return nil
	}

	for _, dir := range dirs {
		clean := filepath.Clean(dir)
		if _, dup := w.watched[clean]; dup {
			continue
		}
		if info, statErr := os.Stat(clean); statErr != nil || !info.IsDir() {
			continue
		}
		if addErr := w.fsw.Add(clean); addErr != nil {
			return addErr
		}
		w.watched[clean] = struct{}{}
	}
	return nil
}

// Events returns a channel that receives a signal whenever watched .ics files change.
func (w *Watcher) Events() <-chan struct{} {
	return w.events
}

// Close stops the watcher and releases OS resources.
func (w *Watcher) Close() error {
	w.closeMu.Lock()
	if w.closed {
		w.closeMu.Unlock()
		return nil
	}
	w.closed = true
	err := w.fsw.Close()
	w.closeMu.Unlock()

	<-w.done
	return err
}

func (w *Watcher) loop() {
	defer close(w.done)
	defer close(w.events)

	var timer *time.Timer
	var timerCh <-chan time.Time

	for {
		select {
		case ev, ok := <-w.fsw.Events:
			if !ok {
				if timer != nil {
					timer.Stop()
				}
				return
			}
			if !isRelevantVdirEvent(ev) {
				continue
			}
			if timer == nil {
				timer = time.NewTimer(w.debounce)
				timerCh = timer.C
			} else {
				timer.Reset(w.debounce)
			}

		case _, ok := <-w.fsw.Errors:
			if !ok {
				if timer != nil {
					timer.Stop()
				}
				return
			}

		case <-timerCh:
			timer = nil
			timerCh = nil
			select {
			case w.events <- struct{}{}:
			default:
			}
		}
	}
}

func isRelevantVdirEvent(ev fsnotify.Event) bool {
	base := filepath.Base(ev.Name)
	if strings.HasPrefix(base, ".tmp-") {
		return false
	}
	if !strings.HasSuffix(strings.ToLower(base), ".ics") && base != "displayname" && base != "color" {
		return false
	}
	return ev.Has(fsnotify.Create) || ev.Has(fsnotify.Write) || ev.Has(fsnotify.Remove) || ev.Has(fsnotify.Rename)
}

// ErrEmptySyncCommand is returned when sync.command is empty.
var ErrEmptySyncCommand = errors.New("sync command must not be empty")
