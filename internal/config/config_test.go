package config

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/gtk32/moondial/internal/datefmt"
)

func TestLoadMissingDefaultFallsBackToDefaults(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", tmp)
	t.Setenv("XDG_DATA_HOME", tmp)

	cfg, err := Load("")
	if err != nil {
		t.Fatalf("Load(\"\") unexpected error: %v", err)
	}

	if cfg.DateFormat != string(datefmt.PresetISO) {
		t.Errorf("DateFormat = %q, want %q", cfg.DateFormat, datefmt.PresetISO)
	}
	if cfg.DefaultView != "month" {
		t.Errorf("DefaultView = %q, want month", cfg.DefaultView)
	}
	if cfg.Theme.Preset != "moonfly-neon" {
		t.Errorf("Theme.Preset = %q, want moonfly-neon", cfg.Theme.Preset)
	}
	if !cfg.Theme.TransparentBG || !cfg.ISOWeeks {
		t.Errorf("expected TransparentBG=true and ISOWeeks=true")
	}
	wantCalDir := filepath.Join(tmp, "calendars")
	if cfg.CalendarsDir != wantCalDir {
		t.Errorf("CalendarsDir = %q, want %q", cfg.CalendarsDir, wantCalDir)
	}
}

func TestLoadExplicitMissingReturnsError(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "does-not-exist.toml")
	if _, err := Load(missing); err == nil {
		t.Fatal("Load(missing) expected error, got nil")
	}
}

func TestLoadValidTOML(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "config.toml")
	content := `
date_format = "nl"
time_format = "24h"
week_start = "monday"
iso_weeks = false
default_view = "agenda"
calendars_dir = "~/calendars"
default_calendar = "personal"

[theme]
preset = "moonfly-classic"
transparent_bg = false
gradient_header = false
accent = "#ff5189"
secondary = "#ae81ff"

[sync]
command = ["vdirsyncer", "sync", "migadu"]
auto_reload = false

[[calendars]]
id = "personal"
name = "Personal"
icon = "󰋜"
path = "~/calendars/personal"
color = "#ff5189"
read_only = false

[[calendars]]
id = "holidays"
name = "Holidays"
path = "/var/cal/holidays"
color = "#e3c78a"
read_only = true
`
	if err := os.WriteFile(cfgPath, []byte(content), 0o600); err != nil {
		t.Fatalf("write temp config: %v", err)
	}

	cfg, err := Load(cfgPath)
	if err != nil {
		t.Fatalf("Load() unexpected error: %v", err)
	}

	if cfg.DateFormat != "nl" || cfg.ISOWeeks != false || cfg.DefaultView != "agenda" {
		t.Errorf("unexpected top-level config: %+v", cfg)
	}
	if cfg.Theme.Preset != "moonfly-classic" || cfg.Theme.TransparentBG != false {
		t.Errorf("unexpected theme config: %+v", cfg.Theme)
	}
	if len(cfg.Sync.Command) != 3 || cfg.Sync.AutoReload != false {
		t.Errorf("unexpected sync config: %+v", cfg.Sync)
	}
	if len(cfg.Calendars) != 2 || cfg.Calendars[0].ID != "personal" || !cfg.Calendars[1].ReadOnly {
		t.Errorf("unexpected calendars: %+v", cfg.Calendars)
	}

	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatalf("UserHomeDir: %v", err)
	}
	wantExpanded := filepath.Join(home, "calendars", "personal")
	if cfg.Calendars[0].Path != wantExpanded {
		t.Errorf("Calendars[0].Path = %q, want %q", cfg.Calendars[0].Path, wantExpanded)
	}
}

func TestLoadRejectsInvalidConfigs(t *testing.T) {
	tests := []struct {
		name string
		toml string
	}{
		{
			name: "unknown key catches typo",
			toml: `date_formt = "nl"`,
		},
		{
			name: "invalid date_format",
			toml: `date_format = "mars"`,
		},
		{
			name: "invalid default_view",
			toml: `default_view = "year"`,
		},
		{
			name: "invalid theme preset",
			toml: "[theme]\npreset = \"solarized\"\n",
		},
		{
			name: "invalid hex color",
			toml: "[theme]\naccent = \"red\"\n",
		},
		{
			name: "empty sync command",
			toml: "[sync]\ncommand = []\n",
		},
		{
			name: "blank sync executable",
			toml: "[sync]\ncommand = [\"   \"]\n",
		},
		{
			name: "path traversal in calendar id",
			toml: "[[calendars]]\nid = \"../etc\"\npath = \"/tmp/cal\"\n",
		},
		{
			name: "slash in calendar id",
			toml: "[[calendars]]\nid = \"a/b\"\npath = \"/tmp/cal\"\n",
		},
		{
			name: "duplicate calendar id",
			toml: "[[calendars]]\nid = \"work\"\npath = \"/tmp/a\"\n[[calendars]]\nid = \"work\"\npath = \"/tmp/b\"\n",
		},
		{
			name: "empty calendar path",
			toml: "[[calendars]]\nid = \"work\"\npath = \"\"\n",
		},
		{
			name: "invalid calendar color",
			toml: "[[calendars]]\nid = \"work\"\npath = \"/tmp/a\"\ncolor = \"#12345\"\n",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			p := filepath.Join(t.TempDir(), "config.toml")
			if err := os.WriteFile(p, []byte(tc.toml), 0o600); err != nil {
				t.Fatalf("write temp config: %v", err)
			}
			if _, err := Load(p); err == nil {
				t.Fatalf("Load() expected error for %q, got nil", tc.name)
			}
		})
	}
}

func TestValidateSafeID(t *testing.T) {
	tests := []struct {
		id      string
		wantErr bool
	}{
		{id: "personal", wantErr: false},
		{id: "work-2026_eu", wantErr: false},
		{id: "", wantErr: true},
		{id: ".", wantErr: true},
		{id: "..", wantErr: true},
		{id: "foo..bar", wantErr: true},
		{id: "a/b", wantErr: true},
		{id: `a\b`, wantErr: true},
		{id: "bad\nid", wantErr: true},
		{id: "work\u202elive", wantErr: true},
	}

	for _, tc := range tests {
		t.Run(tc.id, func(t *testing.T) {
			err := ValidateSafeID(tc.id)
			if (err != nil) != tc.wantErr {
				t.Errorf("ValidateSafeID(%q) err = %v, wantErr = %v", tc.id, err, tc.wantErr)
			}
		})
	}
}

func TestLoadExampleConfigFileIsValid(t *testing.T) {
	examplePath := filepath.Join("..", "..", "config-example.toml")
	cfg, err := Load(examplePath)
	if err != nil {
		t.Fatalf("Load(%q) failed: %v", examplePath, err)
	}
	if cfg.DateFormat != "nl" || cfg.DefaultView != "overview" || len(cfg.Calendars) != 3 {
		t.Errorf("unexpected parsed example config: %+v", cfg)
	}
}

func TestXDGDirIgnoresRelativePaths(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)

	// Relative XDG_CACHE_HOME must be ignored per XDG Base Directory Specification.
	t.Setenv("XDG_CACHE_HOME", "relative/cache")
	gotRel, err := DefaultCacheDir()
	if err != nil {
		t.Fatalf("DefaultCacheDir(relative) error: %v", err)
	}
	wantFallback := filepath.Join(home, ".cache", "moondial")
	if gotRel != wantFallback {
		t.Errorf("DefaultCacheDir(relative) = %q, want %q", gotRel, wantFallback)
	}

	// Absolute XDG_CACHE_HOME must be honored.
	absCache := filepath.Join(home, "custom-cache")
	t.Setenv("XDG_CACHE_HOME", absCache)
	gotAbs, err := DefaultCacheDir()
	if err != nil {
		t.Fatalf("DefaultCacheDir(abs) error: %v", err)
	}
	wantAbs := filepath.Join(absCache, "moondial")
	if gotAbs != wantAbs {
		t.Errorf("DefaultCacheDir(abs) = %q, want %q", gotAbs, wantAbs)
	}
}
