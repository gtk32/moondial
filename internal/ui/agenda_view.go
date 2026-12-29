package ui

import (
	"fmt"
	"strings"
	"time"

	"charm.land/lipgloss/v2"

	"github.com/gtk32/moondial/internal/datefmt"
	"github.com/gtk32/moondial/internal/ical"
)

const agendaDaysWindow = 30

type agendaEntry struct {
	day time.Time
	occ ical.Occurrence
}

func (m Model) renderAgendaView(width, height int) string {
	innerWidth := max(width-4, 30)
	innerHeight := max(height-2, 8)

	now := m.now()
	bannerSub := truncateWidth(
		fmt.Sprintf("  ·  Next %d days from %s", agendaDaysWindow, m.formatter.LongDate(m.selectedDay)),
		max(innerWidth-12, 10),
	)
	banner := m.theme.Title.Render("Event List") + m.theme.Muted.Render(bannerSub)

	headerLines := []string{banner, ""}

	if len(m.agendaEntries) == 0 {
		var empty string
		if len(m.calendars()) == 0 {
			empty = m.theme.Body.Render("No calendars found yet — press ") +
				m.theme.HintKey.Render("a") +
				m.theme.Body.Render(" to create a local calendar.")
		} else {
			empty = m.theme.Muted.Render(fmt.Sprintf("No events scheduled in the next %d days.", agendaDaysWindow))
		}
		content := strings.Join(append(headerLines, empty), "\n")
		return m.theme.PaneActive.Width(width).Height(height).Render(content)
	}

	var (
		bodyLines         []string
		selectedStartLine int
		lastDay           time.Time
	)

	for i, entry := range m.agendaEntries {
		if lastDay.IsZero() || !datefmt.SameDay(lastDay, entry.day) {
			if len(bodyLines) > 0 {
				bodyLines = append(bodyLines, "")
			}
			dayHdr := m.theme.PromptPreview.Bold(true).Render(truncateWidth(m.formatter.DayHeader(entry.day, now), innerWidth))
			rule := m.theme.Muted.Render(strings.Repeat("─", min(innerWidth, 44)))
			bodyLines = append(bodyLines, dayHdr, rule)
			lastDay = entry.day
		}

		selected := i == m.agendaIndex
		if selected {
			selectedStartLine = len(bodyLines)
		}
		bodyLines = append(bodyLines, m.renderAgendaRow(entry.occ, selected, innerWidth)...)
	}

	avail := max(innerHeight-len(headerLines), 3)
	start := 0
	if len(bodyLines) > avail && selectedStartLine >= avail/2 {
		start = min(selectedStartLine-avail/2, len(bodyLines)-avail)
	}
	end := min(start+avail, len(bodyLines))

	headerLines = append(headerLines, bodyLines[start:end]...)
	return m.theme.PaneActive.Width(width).Height(height).Render(strings.Join(headerLines, "\n"))
}

func (m Model) renderAgendaRow(occ ical.Occurrence, selected bool, innerWidth int) []string {
	color := m.calendarColor(occ.CalendarID)
	bar := m.theme.CalendarColorStyle(color).Render("▎")

	var timeCol string
	if occ.AllDay {
		timeCol = m.theme.AllDayPill.Render("ALL DAY")
	} else {
		timeCol = m.theme.Muted.Render(m.formatter.TimeRange(occ.Start, occ.End))
	}
	timeCol = lipgloss.NewStyle().Width(17).Render(timeCol)

	calTag := m.formatCalendarTag(occ.CalendarID)
	calTagW := lipgloss.Width(calTag)

	var badges []string
	if occ.Overlaps {
		badges = append(badges, m.theme.OverlapBadge.Render("󰀦 overlap"))
	}
	if occ.DayTotal > 1 {
		badges = append(badges, m.theme.Muted.Render(fmt.Sprintf("Day %d/%d", occ.DayIndex, occ.DayTotal)))
	}
	if occ.Protected {
		badges = append(badges, m.theme.ProtectedBadge.Render("󰌾"))
	}
	badgeStr := ""
	if len(badges) > 0 {
		badgeStr = " " + strings.Join(badges, " ")
	}
	badgeW := lipgloss.Width(badgeStr)

	summary := occ.Summary
	if strings.TrimSpace(summary) == "" {
		summary = "(No title)"
	}

	maxSummary := max(innerWidth-23-calTagW-badgeW-2, 8)
	trimmed := truncateWidth(summary, maxSummary)

	prefix := "  "
	titleStyle := m.theme.Title
	if selected {
		prefix = m.theme.SelectionArrow.Render("▸ ")
		titleStyle = m.theme.ActiveRow
	}

	left := prefix + timeCol + " " + bar + " " + titleStyle.Render(trimmed) + badgeStr
	gap := innerWidth - lipgloss.Width(left) - calTagW

	var mainLine string
	if gap >= 1 {
		mainLine = left + strings.Repeat(" ", gap) + calTag
	} else {
		mainLine = left + " " + calTag
	}
	if selected {
		mainLine = m.theme.ActiveRow.Width(innerWidth).Render(mainLine)
	}

	out := []string{mainLine}
	if loc := strings.TrimSpace(occ.Location); loc != "" {
		locText := truncateWidth("↳ "+loc, max(innerWidth-20, 8))
		out = append(out, strings.Repeat(" ", 19)+m.theme.Muted.Render(locText))
	}
	return out
}
