package ui

import (
	"fmt"
	"strings"
	"time"

	"charm.land/lipgloss/v2"

	"github.com/gtk32/moondial/internal/datefmt"
)

func (m Model) renderHeader(width int) string {
	innerWidth := max(width-4, 20)

	brand := m.theme.RenderBrand("󰃭 MOONDIAL")
	monthLabel := m.theme.Title.Render(m.formatter.MonthYear(m.selectedDay))

	leftParts := []string{brand, "  ", monthLabel}
	if m.formatter.ISOWeeks {
		weekText := fmt.Sprintf("W%02d", datefmt.ISOWeekNumber(m.selectedDay))
		leftParts = append(leftParts, "  ", m.theme.Muted.Render(weekText))
	}
	left := strings.Join(leftParts, "")

	viewTabs := m.renderViewTabs()
	fmtPill := m.theme.FormatBadge.Render("[" + strings.ToUpper(string(m.formatter.Preset)) + "]")

	rightParts := []string{viewTabs, " ", fmtPill}
	if syncStatus := m.renderSyncStatus(); syncStatus != "" {
		rightParts = append(rightParts, "  ", syncStatus)
	}
	if m.store != nil && len(m.store.Warnings) > 0 {
		warn := m.theme.OverlapBadge.Render(fmt.Sprintf(" 󰀦 %d", len(m.store.Warnings)))
		rightParts = append(rightParts, warn)
	}
	right := strings.Join(rightParts, "")

	gap := innerWidth - lipgloss.Width(left) - lipgloss.Width(right)
	var line string
	if gap >= 2 {
		line = left + strings.Repeat(" ", gap) + right
	} else {
		line = truncateWidth(left+"  "+right, innerWidth)
	}

	return m.theme.HeaderBox.Width(width).Render(line)
}

func (m Model) renderViewTabs() string {
	tabs := []struct {
		mode  viewMode
		label string
	}{
		{mode: viewMonth, label: "Overview [1]"},
		{mode: viewWeek, label: "Week [2]"},
		{mode: viewAgenda, label: "List [3]"},
	}

	parts := make([]string, len(tabs))
	for i, tab := range tabs {
		if m.view == tab.mode {
			parts[i] = m.theme.TabActive.Render(tab.label)
		} else {
			parts[i] = m.theme.TabInactive.Render(tab.label)
		}
	}
	return strings.Join(parts, "")
}

func (m Model) renderSyncStatus() string {
	if m.syncing {
		return m.spinner.View() + " " + m.theme.PromptLabel.Render("syncing")
	}
	if !m.lastSynced.IsZero() {
		elapsed := m.now().Sub(m.lastSynced)
		return m.theme.ToastInfo.Render("✓ synced " + formatElapsedShort(elapsed))
	}
	return ""
}

func formatElapsedShort(d time.Duration) string {
	if d < time.Minute {
		return "now"
	}
	if d < time.Hour {
		return fmt.Sprintf("%dm", int(d.Minutes()))
	}
	return fmt.Sprintf("%dh", int(d.Hours()))
}

func (m Model) renderFooter(width int) string {
	switch m.mode {
	case modeGoto:
		return m.renderGotoBar(width)
	case modeQuickAdd:
		return m.renderQuickAddBar(width)
	}

	if m.toast != "" {
		style := m.theme.ToastInfo
		if m.toastErr {
			style = m.theme.ToastError
		}
		return " " + style.Render(truncateWidth(m.toast, max(width-2, 10)))
	}

	var parts []string
	sep := m.theme.Muted.Render(" · ")
	for _, h := range footerHints {
		parts = append(parts, m.theme.HintKey.Render(h.key)+" "+m.theme.HintDesc.Render(h.desc))
	}

	line := " " + strings.Join(parts, sep)
	if lipgloss.Width(line) > width {
		compact := []string{
			m.theme.HintKey.Render("hjkl/←↓↑→") + " " + m.theme.HintDesc.Render("nav"),
			m.theme.HintKey.Render("1/2/3") + " " + m.theme.HintDesc.Render("view"),
			m.theme.HintKey.Render("z") + " " + m.theme.HintDesc.Render("zoom"),
			m.theme.HintKey.Render("a/e/d") + " " + m.theme.HintDesc.Render("event"),
			m.theme.HintKey.Render("/") + " " + m.theme.HintDesc.Render("search"),
			m.theme.HintKey.Render("F") + " " + m.theme.HintDesc.Render("date fmt"),
			m.theme.HintKey.Render("?") + " " + m.theme.HintDesc.Render("help"),
			m.theme.HintKey.Render("q") + " " + m.theme.HintDesc.Render("quit"),
		}
		line = " " + strings.Join(compact, sep)
	}
	return line
}

func truncateWidth(s string, maxWidth int) string {
	if maxWidth <= 0 {
		return ""
	}
	if lipgloss.Width(s) <= maxWidth {
		return s
	}
	if maxWidth == 1 {
		return "…"
	}

	var b strings.Builder
	used := 0
	limit := maxWidth - 1
	for _, r := range s {
		rw := lipgloss.Width(string(r))
		if used+rw > limit {
			break
		}
		b.WriteRune(r)
		used += rw
	}
	b.WriteRune('…')
	return b.String()
}
