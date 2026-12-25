package theme

import (
	"strings"
	"testing"

	"github.com/gtk32/moondial/internal/config"
)

func TestNewThemePresetsAndOverrides(t *testing.T) {
	neon := New(config.ThemeConfig{
		Preset:         "moonfly-neon",
		TransparentBG:  true,
		GradientHeader: true,
		Accent:         "#79dac8",
		Secondary:      "#36c692",
	})
	if neon.IsClassic {
		t.Error("expected moonfly-neon IsClassic=false")
	}
	if !neon.GradientHeader {
		t.Error("expected moonfly-neon GradientHeader=true")
	}
	if neon.Palette.BorderFocus != "#79dac8" || neon.Palette.Secondary != "#36c692" {
		t.Errorf("overrides not applied: %+v", neon.Palette)
	}

	classic := New(config.ThemeConfig{
		Preset:         "moonfly-classic",
		TransparentBG:  false,
		GradientHeader: true,
	})
	if !classic.IsClassic {
		t.Error("expected moonfly-classic IsClassic=true")
	}
	if classic.GradientHeader {
		t.Error("expected moonfly-classic GradientHeader=false")
	}
}

func TestGradientText(t *testing.T) {
	if got := GradientText("", []string{"#ff5189", "#80a0ff"}); got != "" {
		t.Errorf("GradientText(empty) = %q, want empty", got)
	}

	got := GradientText("󰃭 MOONDIAL", []string{"#ff5189", "#ae81ff", "#80a0ff"})
	if !strings.Contains(got, "M") || !strings.Contains(got, "L") {
		t.Errorf("GradientText output missing characters: %q", got)
	}
}
