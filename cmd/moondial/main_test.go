package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRunVersionFlag(t *testing.T) {
	var out bytes.Buffer
	if err := run([]string{"--version"}, &out); err != nil {
		t.Fatalf("run(--version) error: %v", err)
	}
	if !strings.HasPrefix(out.String(), "moondial ") {
		t.Errorf("unexpected version output: %q", out.String())
	}
}

func TestRunInvalidConfigReturnsError(t *testing.T) {
	badCfg := filepath.Join(t.TempDir(), "bad.toml")
	if err := os.WriteFile(badCfg, []byte("not = [valid toml"), 0o600); err != nil {
		t.Fatalf("write bad config: %v", err)
	}

	var out bytes.Buffer
	if err := run([]string{"--config", badCfg}, &out); err == nil {
		t.Fatal("run(invalid config) expected error, got nil")
	}
}

func TestRunNotifyWithEmptyCalendars(t *testing.T) {
	tmp := t.TempDir()
	calDir := filepath.Join(tmp, "calendars")
	cacheDir := filepath.Join(tmp, "cache")
	if err := os.MkdirAll(calDir, 0o700); err != nil {
		t.Fatalf("mkdir calendars: %v", err)
	}

	cfgPath := filepath.Join(tmp, "config.toml")
	cfgContent := "calendars_dir = " + `"` + calDir + `"` + "\n"
	if err := os.WriteFile(cfgPath, []byte(cfgContent), 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}

	t.Setenv("XDG_CACHE_HOME", cacheDir)

	var out bytes.Buffer
	if err := run([]string{"--config", cfgPath, "--notify"}, &out); err != nil {
		t.Fatalf("run(--notify) unexpected error: %v", err)
	}
}
