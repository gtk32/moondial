// Package config handles XDG paths, TOML loading, defaults, and validation
// for moondial.
package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unicode"

	"github.com/BurntSushi/toml"

	"github.com/gtk32/moondial/internal/datefmt"
)

const appName = "moondial"

// Config holds the complete validated application configuration.
type Config struct {
	DateFormat      string           `toml:"date_format"`
	TimeFormat      string           `toml:"time_format"`
	WeekStart       string           `toml:"week_start"`
	ISOWeeks        bool             `toml:"iso_weeks"`
	DefaultView     string           `toml:"default_view"`
	Theme           ThemeConfig      `toml:"theme"`
	Sync            SyncConfig       `toml:"sync"`
	CalendarsDir    string           `toml:"calendars_dir"`
	DefaultCalendar string           `toml:"default_calendar"`
	Calendars       []CalendarConfig `toml:"calendars"`
}

// ThemeConfig controls Moonfly styling options.
type ThemeConfig struct {
	Preset         string `toml:"preset"`
	TransparentBG  bool   `toml:"transparent_bg"`
	GradientHeader bool   `toml:"gradient_header"`
	Accent         string `toml:"accent"`
	Secondary      string `toml:"secondary"`
}

// SyncConfig controls external vdirsyncer invocation and auto-reload.
type SyncConfig struct {
	Command     []string `toml:"command"`
	AutoReload  bool     `toml:"auto_reload"`
	Interactive bool     `toml:"interactive"`
}

// CalendarConfig configures or overrides a single local vdir calendar.
type CalendarConfig struct {
	ID       string `toml:"id"`
	Name     string `toml:"name"`
	Icon     string `toml:"icon"`
	Path     string `toml:"path"`
	Color    string `toml:"color"`
	ReadOnly bool   `toml:"read_only"`
}

// DefaultConfigPath returns $XDG_CONFIG_HOME/moondial/config.toml (or ~/.config/...).
func DefaultConfigPath() (string, error) {
	base, err := xdgDir("XDG_CONFIG_HOME", ".config")
	if err != nil {
		return "", err
	}
	return filepath.Join(base, appName, "config.toml"), nil
}

// DefaultCalendarsDir returns $XDG_DATA_HOME/calendars (or ~/.local/share/calendars).
func DefaultCalendarsDir() (string, error) {
	base, err := xdgDir("XDG_DATA_HOME", filepath.Join(".local", "share"))
	if err != nil {
		return "", err
	}
	return filepath.Join(base, "calendars"), nil
}

// DefaultCacheDir returns $XDG_CACHE_HOME/moondial (or ~/.cache/moondial).
func DefaultCacheDir() (string, error) {
	base, err := xdgDir("XDG_CACHE_HOME", ".cache")
	if err != nil {
		return "", err
	}
	return filepath.Join(base, appName), nil
}

// DefaultTrashDir returns $XDG_DATA_HOME/moondial/trash (or ~/.local/share/moondial/trash).
func DefaultTrashDir() (string, error) {
	base, err := xdgDir("XDG_DATA_HOME", filepath.Join(".local", "share"))
	if err != nil {
		return "", err
	}
	return filepath.Join(base, appName, "trash"), nil
}

// Default returns a validated configuration with sensible defaults.
func Default() (Config, error) {
	calDir, err := DefaultCalendarsDir()
	if err != nil {
		return Config{}, fmt.Errorf("resolve default calendars dir: %w", err)
	}

	return Config{
		DateFormat:  string(datefmt.PresetISO),
		TimeFormat:  "",
		WeekStart:   "",
		ISOWeeks:    true,
		DefaultView: "month",
		Theme: ThemeConfig{
			Preset:         "moonfly-neon",
			TransparentBG:  true,
			GradientHeader: true,
		},
		Sync: SyncConfig{
			Command:    []string{"vdirsyncer", "sync"},
			AutoReload: true,
		},
		CalendarsDir: calDir,
	}, nil
}

// Load reads and validates configuration from path.
// If path is empty, the default XDG config file is used and a missing file
// falls back to Default(). If path is explicitly provided, a missing file
// returns an error.
func Load(path string) (Config, error) {
	cfg, err := Default()
	if err != nil {
		return Config{}, err
	}

	explicit := strings.TrimSpace(path) != ""
	target := path
	if !explicit {
		target, err = DefaultConfigPath()
		if err != nil {
			return Config{}, fmt.Errorf("resolve default config path: %w", err)
		}
	}

	target, err = ExpandPath(target)
	if err != nil {
		return Config{}, fmt.Errorf("expand config path %q: %w", target, err)
	}

	data, err := os.ReadFile(target) // #nosec G304 -- user-configured config path
	if err != nil {
		if errors.Is(err, os.ErrNotExist) && !explicit {
			return cfg, nil
		}
		return Config{}, fmt.Errorf("read config %q: %w", target, err)
	}

	md, err := toml.Decode(string(data), &cfg)
	if err != nil {
		return Config{}, fmt.Errorf("parse config %q: %w", target, err)
	}
	if undecoded := md.Undecoded(); len(undecoded) > 0 {
		keys := make([]string, len(undecoded))
		for i, k := range undecoded {
			keys[i] = k.String()
		}
		return Config{}, fmt.Errorf("parse config %q: unknown keys: %s", target, strings.Join(keys, ", "))
	}

	if err := cfg.normalizePaths(); err != nil {
		return Config{}, err
	}
	if err := cfg.Validate(); err != nil {
		return Config{}, fmt.Errorf("validate config %q: %w", target, err)
	}

	return cfg, nil
}

// Formatter builds a datefmt.Formatter from the configuration.
func (c Config) Formatter() (datefmt.Formatter, error) {
	preset, err := datefmt.ParsePreset(c.DateFormat)
	if err != nil {
		return datefmt.Formatter{}, err
	}
	tf, err := datefmt.ParseTimeFormat(c.TimeFormat)
	if err != nil {
		return datefmt.Formatter{}, err
	}
	ws, err := datefmt.ParseWeekStart(c.WeekStart)
	if err != nil {
		return datefmt.Formatter{}, err
	}
	return datefmt.New(preset, tf, ws, c.ISOWeeks)
}

// Validate checks all configuration fields for correctness and safety.
func (c Config) Validate() error {
	if _, err := c.Formatter(); err != nil {
		return err
	}

	switch strings.ToLower(strings.TrimSpace(c.DefaultView)) {
	case "overview", "month", "week", "list", "agenda":
	default:
		return fmt.Errorf("invalid default_view %q (expected overview, week, or list)", c.DefaultView)
	}

	if err := c.Theme.validate(); err != nil {
		return err
	}
	if err := c.Sync.validate(); err != nil {
		return err
	}

	return validateCalendars(c.Calendars)
}

// ExpandPath expands a leading "~" or "~/" to the current user's home
// directory and cleans the resulting path.
func ExpandPath(p string) (string, error) {
	trimmed := strings.TrimSpace(p)
	if trimmed == "" {
		return "", nil
	}

	if trimmed == "~" || strings.HasPrefix(trimmed, "~/") {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", fmt.Errorf("resolve home directory: %w", err)
		}
		if trimmed == "~" {
			return filepath.Clean(home), nil
		}
		return filepath.Clean(filepath.Join(home, trimmed[2:])), nil
	}

	return filepath.Clean(trimmed), nil
}

// ValidateSafeID ensures an identifier (such as a calendar ID or filename stem)
// cannot be used for path traversal or control-character injection.
func ValidateSafeID(id string) error {
	if id == "" {
		return errors.New("id must not be empty")
	}
	if id == "." || id == ".." || strings.Contains(id, "..") {
		return fmt.Errorf("invalid id %q: must not contain '..'", id)
	}
	if strings.ContainsAny(id, `/\`) {
		return fmt.Errorf("invalid id %q: must not contain path separators", id)
	}
	for _, r := range id {
		if unicode.IsControl(r) || isBiDiControl(r) {
			return fmt.Errorf("invalid id %q: must not contain control characters", id)
		}
	}
	return nil
}

func isBiDiControl(r rune) bool {
	return r == 0x061C ||
		(r >= 0x200E && r <= 0x200F) ||
		(r >= 0x202A && r <= 0x202E) ||
		(r >= 0x2066 && r <= 0x2069)
}

func (c *Config) normalizePaths() error {
	var err error
	if c.CalendarsDir, err = ExpandPath(c.CalendarsDir); err != nil {
		return fmt.Errorf("expand calendars_dir: %w", err)
	}
	for i := range c.Calendars {
		c.Calendars[i].Path, err = ExpandPath(c.Calendars[i].Path)
		if err != nil {
			return fmt.Errorf("expand calendar %q path: %w", c.Calendars[i].ID, err)
		}
	}
	return nil
}

func (t ThemeConfig) validate() error {
	switch strings.ToLower(strings.TrimSpace(t.Preset)) {
	case "moonfly-neon", "moonfly-classic":
	default:
		return fmt.Errorf("invalid theme.preset %q (expected moonfly-neon or moonfly-classic)", t.Preset)
	}
	if t.Accent != "" && !isValidHexColor(t.Accent) {
		return fmt.Errorf("invalid theme.accent %q (expected #rrggbb)", t.Accent)
	}
	if t.Secondary != "" && !isValidHexColor(t.Secondary) {
		return fmt.Errorf("invalid theme.secondary %q (expected #rrggbb)", t.Secondary)
	}
	return nil
}

func (s SyncConfig) validate() error {
	if len(s.Command) == 0 {
		return errors.New("sync.command must not be empty")
	}
	if strings.TrimSpace(s.Command[0]) == "" {
		return errors.New("sync.command executable must not be empty")
	}
	return nil
}

func validateCalendars(cals []CalendarConfig) error {
	seen := make(map[string]struct{}, len(cals))
	for i, cal := range cals {
		if err := ValidateSafeID(cal.ID); err != nil {
			return fmt.Errorf("calendars[%d]: %w", i, err)
		}
		if _, dup := seen[cal.ID]; dup {
			return fmt.Errorf("calendars[%d]: duplicate calendar id %q", i, cal.ID)
		}
		seen[cal.ID] = struct{}{}

		if strings.TrimSpace(cal.Path) == "" {
			return fmt.Errorf("calendars[%d] (%q): path must not be empty", i, cal.ID)
		}
		if cal.Color != "" && !isValidHexColor(cal.Color) {
			return fmt.Errorf("calendars[%d] (%q): invalid color %q (expected #rrggbb)", i, cal.ID, cal.Color)
		}
	}
	return nil
}

func isValidHexColor(s string) bool {
	if len(s) != 7 || s[0] != '#' {
		return false
	}
	for _, c := range s[1:] {
		isHex := (c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')
		if !isHex {
			return false
		}
	}
	return true
}

func xdgDir(envVar, fallbackRel string) (string, error) {
	if val := strings.TrimSpace(os.Getenv(envVar)); val != "" {
		if expanded, err := ExpandPath(val); err == nil && filepath.IsAbs(expanded) {
			return expanded, nil
		}
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("resolve home directory: %w", err)
	}
	return filepath.Join(home, fallbackRel), nil
}
