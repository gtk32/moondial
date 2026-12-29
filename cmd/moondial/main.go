// Command moondial launches the Moonfly Neon terminal calendar TUI.
package main

import (
	"context"
	"flag"
	"fmt"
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
	if err := run(); err != nil {
		fmt.Fprintf(os.Stderr, "moondial: %v\n", err)
		os.Exit(1)
	}
}

func run() error {
	configPath := flag.String("config", "", "path to config.toml (default: $XDG_CONFIG_HOME/moondial/config.toml)")
	showVersion := flag.Bool("version", false, "print version and exit")
	runNotify := flag.Bool("notify", false, "check due VALARM reminders once, send via notify-send, and exit")
	flag.Parse()

	if *showVersion {
		fmt.Printf("moondial %s\n", version)
		return nil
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

	opts := ui.Options{
		Loc: time.Local,
		Reload: func() (*store.Store, error) {
			return store.LoadWithCache(cfg, time.Local, cacheDir)
		},
	}

	if cfg.Sync.AutoReload {
		dirs := make([]string, 0, len(st.Calendars))
		for _, cal := range st.Calendars {
			dirs = append(dirs, cal.Path)
		}
		if watcher, wErr := store.NewWatcher(dirs, 0); wErr == nil {
			defer func() { _ = watcher.Close() }()
			opts.WatchCh = watcher.Events()
		}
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
