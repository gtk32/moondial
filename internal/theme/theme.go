// Package theme defines the Moonfly Neon and Moonfly Classic color palettes,
// Lip Gloss v2 styles, and truecolor gradient helpers for moondial.
package theme

import (
	"fmt"
	"strconv"
	"strings"

	"charm.land/lipgloss/v2"

	"github.com/gtk32/moondial/internal/config"
)

// Palette stores the raw hex tokens for a moondial theme preset.
type Palette struct {
	Canvas         string
	Surface        string
	SurfaceActive  string
	BorderInactive string
	BorderFocus    string
	Secondary      string
	Blue           string
	TextPrimary    string
	TextBody       string
	TextMuted      string
	Warning        string
	Error          string
	Success        string
	GradientStops  []string
}

// Theme holds the resolved palette and pre-built Lip Gloss v2 styles.
type Theme struct {
	Palette        Palette
	TransparentBG  bool
	GradientHeader bool
	IsClassic      bool

	HeaderBox      lipgloss.Style
	PaneActive     lipgloss.Style
	PaneInactive   lipgloss.Style
	ModalBox       lipgloss.Style
	TodayBadge     lipgloss.Style
	SelectedBadge  lipgloss.Style
	TodaySelected  lipgloss.Style
	TabActive      lipgloss.Style
	TabInactive    lipgloss.Style
	FormatBadge    lipgloss.Style
	AllDayPill     lipgloss.Style
	OverlapBadge   lipgloss.Style
	ProtectedBadge lipgloss.Style
	NowLine        lipgloss.Style
	Title          lipgloss.Style
	Body           lipgloss.Style
	Muted          lipgloss.Style
	ActiveRow      lipgloss.Style
	SelectionArrow lipgloss.Style
	HintKey        lipgloss.Style
	HintDesc       lipgloss.Style
	ToastInfo      lipgloss.Style
	ToastError     lipgloss.Style
	PromptLabel    lipgloss.Style
	PromptPreview  lipgloss.Style
}

// New constructs a Theme from configuration.
func New(cfg config.ThemeConfig) Theme {
	isClassic := strings.EqualFold(strings.TrimSpace(cfg.Preset), "moonfly-classic")

	p := neonPalette()
	if isClassic {
		p = classicPalette()
	}
	if cfg.Accent != "" {
		p.BorderFocus = cfg.Accent
		if len(p.GradientStops) > 0 {
			p.GradientStops[0] = cfg.Accent
		}
	}
	if cfg.Secondary != "" {
		p.Secondary = cfg.Secondary
		if len(p.GradientStops) > 1 {
			p.GradientStops[1] = cfg.Secondary
		}
	}

	gradient := cfg.GradientHeader && !isClassic

	t := Theme{
		Palette:        p,
		TransparentBG:  cfg.TransparentBG,
		GradientHeader: gradient,
		IsClassic:      isClassic,
	}

	t.HeaderBox = lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(lipgloss.Color(p.BorderInactive)).
		Padding(0, 1)

	t.PaneActive = lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(lipgloss.Color(p.BorderFocus)).
		Padding(0, 1)

	t.PaneInactive = lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(lipgloss.Color(p.BorderInactive)).
		Padding(0, 1)

	t.ModalBox = lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(lipgloss.Color(p.Secondary)).
		Padding(1, 2)
	if !cfg.TransparentBG {
		t.ModalBox = t.ModalBox.Background(lipgloss.Color(p.Surface))
	}

	t.TodayBadge = lipgloss.NewStyle().
		Bold(true).
		Foreground(lipgloss.Color(p.Canvas)).
		Background(lipgloss.Color(p.BorderFocus))

	t.SelectedBadge = lipgloss.NewStyle().
		Bold(true).
		Foreground(lipgloss.Color(p.Canvas)).
		Background(lipgloss.Color(p.Blue))

	t.TodaySelected = lipgloss.NewStyle().
		Bold(true).
		Underline(true).
		Foreground(lipgloss.Color(p.Canvas)).
		Background(lipgloss.Color(p.BorderFocus))

	t.TabActive = lipgloss.NewStyle().
		Bold(true).
		Foreground(lipgloss.Color(p.Canvas)).
		Background(lipgloss.Color(p.Secondary)).
		Padding(0, 1)

	t.TabInactive = lipgloss.NewStyle().
		Foreground(lipgloss.Color(p.TextMuted)).
		Padding(0, 1)

	t.FormatBadge = lipgloss.NewStyle().
		Bold(true).
		Foreground(lipgloss.Color(p.Blue))

	t.AllDayPill = lipgloss.NewStyle().
		Bold(true).
		Foreground(lipgloss.Color(p.Canvas)).
		Background(lipgloss.Color(p.Secondary)).
		Padding(0, 1)

	t.OverlapBadge = lipgloss.NewStyle().
		Bold(true).
		Foreground(lipgloss.Color(p.Warning))

	t.ProtectedBadge = lipgloss.NewStyle().
		Foreground(lipgloss.Color(p.TextMuted))

	t.NowLine = lipgloss.NewStyle().
		Bold(true).
		Foreground(lipgloss.Color(p.BorderFocus))

	t.Title = lipgloss.NewStyle().
		Bold(true).
		Foreground(lipgloss.Color(p.TextPrimary))

	t.Body = lipgloss.NewStyle().
		Foreground(lipgloss.Color(p.TextBody))

	t.Muted = lipgloss.NewStyle().
		Foreground(lipgloss.Color(p.TextMuted))

	t.ActiveRow = lipgloss.NewStyle().
		Bold(true).
		Background(lipgloss.Color(p.SurfaceActive)).
		Foreground(lipgloss.Color("#ffffff"))

	t.SelectionArrow = lipgloss.NewStyle().
		Bold(true).
		Foreground(lipgloss.Color(p.BorderFocus))

	t.HintKey = lipgloss.NewStyle().
		Bold(true).
		Foreground(lipgloss.Color(p.Secondary))

	t.HintDesc = lipgloss.NewStyle().
		Foreground(lipgloss.Color(p.TextMuted))

	t.ToastInfo = lipgloss.NewStyle().
		Bold(true).
		Foreground(lipgloss.Color(p.Success))

	t.ToastError = lipgloss.NewStyle().
		Bold(true).
		Foreground(lipgloss.Color(p.Error))

	t.PromptLabel = lipgloss.NewStyle().
		Bold(true).
		Foreground(lipgloss.Color(p.BorderFocus))

	t.PromptPreview = lipgloss.NewStyle().
		Foreground(lipgloss.Color(p.Blue))

	return t
}

// RenderBrand renders the header brand title using either a truecolor gradient
// (Moonfly Neon) or a crisp solid accent (Moonfly Classic).
func (t Theme) RenderBrand(text string) string {
	if t.GradientHeader && len(t.Palette.GradientStops) >= 2 {
		return GradientText(text, t.Palette.GradientStops)
	}
	return lipgloss.NewStyle().
		Bold(true).
		Foreground(lipgloss.Color(t.Palette.BorderFocus)).
		Render(text)
}

// CalendarColorStyle returns a foreground Lip Gloss v2 style for a calendar hex color.
func (t Theme) CalendarColorStyle(hex string) lipgloss.Style {
	if hex == "" {
		hex = t.Palette.Blue
	}
	return lipgloss.NewStyle().Foreground(lipgloss.Color(hex))
}

// GradientText applies character-by-character truecolor interpolation across
// hex color stops (e.g. "#ff5189" -> "#ae81ff" -> "#80a0ff").
func GradientText(text string, stops []string) string {
	runes := []rune(text)
	if len(runes) == 0 {
		return ""
	}
	if len(stops) == 0 {
		return text
	}
	if len(stops) == 1 || len(runes) == 1 {
		return lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color(stops[0])).
			Render(text)
	}

	rgbStops := make([][3]uint8, 0, len(stops))
	for _, s := range stops {
		if rgb, ok := parseHexRGB(s); ok {
			rgbStops = append(rgbStops, rgb)
		}
	}
	if len(rgbStops) == 0 {
		return text
	}

	var b strings.Builder
	maxIdx := float64(len(runes) - 1)
	segments := float64(len(rgbStops) - 1)

	for i, r := range runes {
		if r == ' ' {
			b.WriteRune(' ')
			continue
		}
		pos := (float64(i) / maxIdx) * segments
		segIdx := int(pos)
		if segIdx >= len(rgbStops)-1 {
			segIdx = len(rgbStops) - 2
		}
		frac := pos - float64(segIdx)
		hex := lerpHex(rgbStops[segIdx], rgbStops[segIdx+1], frac)
		b.WriteString(
			lipgloss.NewStyle().
				Bold(true).
				Foreground(lipgloss.Color(hex)).
				Render(string(r)),
		)
	}

	return b.String()
}

func neonPalette() Palette {
	return Palette{
		Canvas:         "#080808",
		Surface:        "#101116",
		SurfaceActive:  "#282c3e",
		BorderInactive: "#323437",
		BorderFocus:    "#ff5189",
		Secondary:      "#ae81ff",
		Blue:           "#80a0ff",
		TextPrimary:    "#e4e4e4",
		TextBody:       "#bdbdbd",
		TextMuted:      "#6c7380",
		Warning:        "#e3c78a",
		Error:          "#ff5d5d",
		Success:        "#36c692",
		GradientStops:  []string{"#ff5189", "#ae81ff", "#80a0ff"},
	}
}

func classicPalette() Palette {
	return Palette{
		Canvas:         "#080808",
		Surface:        "#101116",
		SurfaceActive:  "#2b2e3b",
		BorderInactive: "#323437",
		BorderFocus:    "#80a0ff",
		Secondary:      "#74b2ff",
		Blue:           "#80a0ff",
		TextPrimary:    "#e4e4e4",
		TextBody:       "#bdbdbd",
		TextMuted:      "#6c7380",
		Warning:        "#e3c78a",
		Error:          "#ff5d5d",
		Success:        "#8cc85f",
		GradientStops:  []string{"#80a0ff", "#74b2ff"},
	}
}

func parseHexRGB(hex string) ([3]uint8, bool) {
	if len(hex) != 7 || hex[0] != '#' {
		return [3]uint8{}, false
	}
	r, err1 := strconv.ParseUint(hex[1:3], 16, 8)
	g, err2 := strconv.ParseUint(hex[3:5], 16, 8)
	b, err3 := strconv.ParseUint(hex[5:7], 16, 8)
	if err1 != nil || err2 != nil || err3 != nil {
		return [3]uint8{}, false
	}
	return [3]uint8{uint8(r), uint8(g), uint8(b)}, true
}

func lerpHex(a, b [3]uint8, t float64) string {
	lerp := func(x, y uint8) uint8 {
		return uint8(float64(x) + (float64(y)-float64(x))*t + 0.5)
	}
	return fmt.Sprintf("#%02x%02x%02x", lerp(a[0], b[0]), lerp(a[1], b[1]), lerp(a[2], b[2]))
}
