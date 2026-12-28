package ui

import (
	"fmt"
	"strings"
	"time"

	"charm.land/lipgloss/v2"

	"github.com/gtk32/moondial/internal/datefmt"
	"github.com/gtk32/moondial/internal/ical"
)

const (
	minDayPaneUpcomingItems      = 3
	dayPaneUpcomingLookaheadDays = 60
)

func (m Model) renderDayPane(width, height int) string {
	innerWidth := max(width-4, 20)
	innerHeight := max(height-2, 8)

	now := m.now()
	isToday := datefmt.SameDay(m.selectedDay, now)
	occs := m.selectedDayOccurrences()

	var upcoming []agendaEntry
	if m.view == viewMonth {
		upcoming = m.upcomingFill
	}

	var lines []string
	header := m.theme.Title.Render(truncateWidth(m.formatter.DayHeader(m.selectedDay, now), innerWidth))
	lines = append(lines, header, "")

	if len(occs) == 0 && len(upcoming) == 0 {
		if isToday {
			lines = append(lines, m.renderNowLine(now, innerWidth), "")
		}
		if len(m.calendars()) == 0 {
			lines = append(lines,
				m.theme.Title.Render("No calendars found yet."),
				"",
				m.theme.Body.Render("Sync calendars with vdirsyncer into:"),
				m.theme.PromptPreview.Render("  "+truncateWidth(m.cfg.CalendarsDir, max(innerWidth-2, 16))),
				"",
				m.theme.Muted.Render("Then press r to reload (or ? for help)."),
			)
		} else {
			lines = append(lines, m.theme.Muted.Render("No events scheduled for this day."))
		}
		return m.wrapDayPane(strings.Join(lines, "\n"), width, height)
	}

	bodyLines := m.buildDayEventLines(occs, upcoming, now, isToday, innerWidth)
	avail := max(innerHeight-len(lines), 1)

	// Keep the currently selected event in view when the list scrolls.
	startLine := m.scrollOffsetForLines(len(bodyLines), avail)
	endLine := min(startLine+avail, len(bodyLines))
	lines = append(lines, bodyLines[startLine:endLine]...)

	return m.wrapDayPane(strings.Join(lines, "\n"), width, height)
}

func (m Model) buildDayEventLines(occs []ical.Occurrence, upcoming []agendaEntry, now time.Time, isToday bool, innerWidth int) []string {
	var lines []string

	if len(occs) == 0 {
		if isToday {
			lines = append(lines, m.renderNowLine(now, innerWidth), "")
		}
		lines = append(lines, m.theme.Muted.Render("No events scheduled for this day."), "")
	} else {
		hasAllDay := false
		nowInserted := !isToday

		for i, occ := range occs {
			selected := m.focus == paneDay && i == m.selectedEvent

			if occ.AllDay {
				if !hasAllDay {
					lines = append(lines, m.theme.AllDayPill.Render("ALL DAY"))
					hasAllDay = true
				}
				lines = append(lines, m.renderEventBlock(occ, selected, innerWidth)...)
				continue
			}

			if hasAllDay && i > 0 && occs[i-1].AllDay {
				lines = append(lines, "")
			}

			if !nowInserted && now.Before(occ.Start) {
				lines = append(lines, m.renderNowLine(now, innerWidth), "")
				nowInserted = true
			}

			lines = append(lines, m.renderEventBlock(occ, selected, innerWidth)...)
			lines = append(lines, "")
		}

		if !nowInserted {
			lines = append(lines, m.renderNowLine(now, innerWidth), "")
		}
	}

	if len(upcoming) > 0 {
		lines = append(lines, m.renderUpcomingSection(upcoming, len(occs), now, innerWidth)...)
	}

	return lines
}

func (m Model) renderUpcomingSection(upcoming []agendaEntry, baseIndex int, now time.Time, innerWidth int) []string {
	label := " Upcoming "
	ruleLen := max((innerWidth-lipgloss.Width(label))/2, 2)
	divider := m.theme.Muted.Render(strings.Repeat("─", ruleLen)) +
		m.theme.PromptLabel.Render(label) +
		m.theme.Muted.Render(strings.Repeat("─", max(innerWidth-ruleLen-lipgloss.Width(label), 2)))

	lines := []string{divider, ""}
	var lastDay time.Time

	for i, entry := range upcoming {
		if lastDay.IsZero() || !datefmt.SameDay(lastDay, entry.day) {
			dayHdr := m.theme.PromptPreview.Bold(true).Render(truncateWidth(m.formatter.DayHeader(entry.day, now), innerWidth))
			lines = append(lines, dayHdr)
			lastDay = entry.day
		}
		selected := m.focus == paneDay && (baseIndex+i) == m.selectedEvent
		lines = append(lines, m.renderEventBlock(entry.occ, selected, innerWidth)...)
		lines = append(lines, "")
	}
	return lines
}

func (m Model) renderEventBlock(occ ical.Occurrence, selected bool, innerWidth int) []string {
	color := m.calendarColor(occ.CalendarID)
	bar := m.theme.CalendarColorStyle(color).Render("▎")

	var out []string

	// Timed events get a time-range line (+ overlap badge if conflicting).
	if !occ.AllDay {
		timeText := m.theme.Muted.Render(m.formatter.TimeRange(occ.Start, occ.End))
		if occ.Overlaps {
			timeText += "  " + m.theme.OverlapBadge.Render("󰀦 overlap")
		}
		out = append(out, timeText)
	}

	// Build right-side calendar tag (+ optional icon).
	calTag := m.formatCalendarTag(occ.CalendarID)
	calTagWidth := lipgloss.Width(calTag)

	// Build title with multi-day / protected annotations.
	summary := occ.Summary
	if strings.TrimSpace(summary) == "" {
		summary = "(No title)"
	}

	var badges []string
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
	badgeWidth := lipgloss.Width(badgeStr)

	// Budget remaining width for summary text cleanly.
	maxSummary := max(innerWidth-5-calTagWidth-badgeWidth-2, 8)
	trimmedSummary := truncateWidth(summary, maxSummary)

	prefix := "  "
	titleStyle := m.theme.Title
	if selected {
		prefix = m.theme.SelectionArrow.Render("▸ ")
		titleStyle = m.theme.ActiveRow
	}
	left := prefix + bar + " " + titleStyle.Render(trimmedSummary) + badgeStr

	gap := innerWidth - lipgloss.Width(left) - calTagWidth
	var mainLine string
	if gap >= 1 {
		mainLine = left + strings.Repeat(" ", gap) + calTag
	} else {
		mainLine = left + " " + calTag
	}
	if selected {
		mainLine = m.theme.ActiveRow.Width(innerWidth).Render(mainLine)
	}
	out = append(out, mainLine)

	if loc := strings.TrimSpace(occ.Location); loc != "" {
		locText := truncateWidth("↳ "+loc, max(innerWidth-4, 8))
		out = append(out, "  "+m.theme.Muted.Render(locText))
	}

	return out
}

func (m Model) formatCalendarTag(calID string) string {
	if m.store == nil {
		return ""
	}
	cal, ok := m.store.CalendarByID(calID)
	if !ok {
		return ""
	}

	label := cal.Name
	if cal.Icon != "" {
		label = cal.Icon + " " + label
	}
	return m.theme.CalendarColorStyle(cal.Color).Render("[" + label + "]")
}

func (m Model) renderNowLine(now time.Time, width int) string {
	label := " " + m.formatter.Time(now) + " "
	labelWidth := lipgloss.Width(label)
	rem := max(width-labelWidth, 4)
	left := rem / 2
	right := rem - left
	line := strings.Repeat("━", left) + label + strings.Repeat("━", right)
	return m.theme.NowLine.Render(line)
}

func (m Model) wrapDayPane(content string, width, height int) string {
	style := m.theme.PaneInactive
	if m.focus == paneDay {
		style = m.theme.PaneActive
	}
	return style.Width(width).Height(height).Render(content)
}

func (m Model) scrollOffsetForLines(totalLines, avail int) int {
	if totalLines <= avail || m.selectedEvent <= 0 {
		return 0
	}
	// Approximate 3 lines per event block to keep focused event visible.
	estLine := m.selectedEvent * 3
	if estLine < avail/2 {
		return 0
	}
	offset := estLine - avail/2
	maxOffset := max(totalLines-avail, 0)
	return min(offset, maxOffset)
}
