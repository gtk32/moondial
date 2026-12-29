// Command moondial launches the Moonfly Neon terminal calendar TUI.
package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/gtk32/moondial/internal/config"
	"github.com/gtk32/moondial/internal/notify"
	"github.com/gtk32/moondial/internal/store"
	"github.com/gtk32/moondial/internal/ui"
)

// version is overridden at build time via -ldflags.
var version = "dev"

func main() {
	if err := run(os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintf(os.Stderr, "moondial: %v\n", err)
		os.Exit(1)
	}
}

func run(args []string, stdout io.Writer) error {
	fs := flag.NewFlagSet("moondial", flag.ContinueOnError)
	configPath := fs.String("config", "", "path to config.toml (default: $XDG_CONFIG_HOME/moondial/config.toml)")
	showVersion := fs.Bool("version", false, "print version and exit")
	runNotify := fs.Bool("notify", false, "check due VALARM reminders once, send via notify-send, and exit")
	if err := fs.Parse(args); err != nil {
		return err
	}

	if *showVersion {
		_, err := fmt.Fprintf(stdout, "moondial %s\n", version)
		return err
	}

	cfg, err := config.Load(*configPath)
	if err != nil {
		return err
	}

	cacheDir, cacheErr := config.DefaultCacheDir()
	st, err := store.LoadWithCache(cfg, time.Local, cacheDir)
	if err != nil {
		return fmt.Errorf("load calendars: %w", err)
	}

	if *runNotify {
		if cacheErr != nil {
			return fmt.Errorf("resolve cache dir: %w", cacheErr)
		}
		formatter, fErr := cfg.Formatter()
		if fErr != nil {
			return fErr
		}
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		_, nErr := notify.Run(ctx, st, formatter, cacheDir, time.Now().In(time.Local), nil)
		return nErr
	}

	var watcher *store.Watcher
	if cfg.Sync.AutoReload {
		if w, wErr := store.NewWatcher(calendarDirs(st.Calendars), 0); wErr == nil {
			watcher = w
			defer func() { _ = watcher.Close() }()
		}
	}

	opts := ui.Options{
		Loc: time.Local,
		Reload: func() (*store.Store, error) {
			reloaded, loadErr := store.LoadWithCache(cfg, time.Local, cacheDir)
			if loadErr != nil {
				return nil, loadErr
			}
			if watcher != nil {
				// Best-effort watch newly created or discovered calendar directories.
				_ = watcher.AddDirs(calendarDirs(reloaded.Calendars))
			}
			return reloaded, nil
		},
	}
	if watcher != nil {
		opts.WatchCh = watcher.Events()
	}

	model, err := ui.NewModel(cfg, st, opts)
	if err != nil {
		return err
	}

	program := tea.NewProgram(model)
	if _, err := program.Run(); err != nil {
		return fmt.Errorf("run TUI: %w", err)
	}
	return nil
}

func calendarDirs(cals []store.Calendar) []string {
	dirs := make([]string, 0, len(cals))
	for _, cal := range cals {
		dirs = append(dirs, cal.Path)
	}
	return dirs
}
