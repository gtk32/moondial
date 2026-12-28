package ui

import (
	"fmt"
	"strings"
	"time"

	"charm.land/lipgloss/v2"

	"github.com/gtk32/moondial/internal/datefmt"
	"github.com/gtk32/moondial/internal/ical"
)

const maxWeekAllDayRows = 3

func (m Model) renderWeekView(width, height int) string {
	if width < splitMinWidth {
		return m.renderCompactWeekView(width, height)
	}

	innerWidth := max(width-4, 42)
	innerHeight := max(height-2, 10)

	weekStart := m.formatter.StartOfWeek(m.selectedDay)
	weekEnd := weekStart.AddDate(0, 0, 6)
	today := datefmt.DateOnly(m.now())

	title := m.formatWeekBanner(weekStart, weekEnd)
	sepCount := 6
	colWidth := max((innerWidth-sepCount)/7, 6)

	// Partition occurrences per day into all-day vs timed.
	allDayCols := make([][]ical.Occurrence, 7)
	timedCols := make([][]ical.Occurrence, 7)
	maxAllDay := 0

	for i := range 7 {
		day := weekStart.AddDate(0, 0, i)
		for _, occ := range m.weekCache[dayKey(day)] {
			if occ.AllDay {
				allDayCols[i] = append(allDayCols[i], occ)
			} else {
				timedCols[i] = append(timedCols[i], occ)
			}
		}
		if len(allDayCols[i]) > maxAllDay {
			maxAllDay = len(allDayCols[i])
		}
	}

	allDayRows := min(maxAllDay, maxWeekAllDayRows)
	// Lines budget: banner (1) + blank (1) + col header (1) + rule (1) + all-day band + timed area.
	fixedLines := 4
	if allDayRows > 0 {
		fixedLines += allDayRows + 1 // all-day rows + divider
	}
	timedHeight := max(innerHeight-fixedLines, 3)

	cols := make([]string, 7)
	for i := range 7 {
		day := weekStart.AddDate(0, 0, i)
		isSelectedDay := datefmt.SameDay(day, m.selectedDay)
		cols[i] = m.renderWeekColumn(
			day,
			today,
			isSelectedDay,
			allDayCols[i],
			timedCols[i],
			allDayRows,
			colWidth,
			timedHeight,
		)
	}

	dividerCol := m.renderColumnSeparator(innerHeight - 2)
	joinedParts := make([]string, 0, 13)
	for i, col := range cols {
		if i > 0 {
			joinedParts = append(joinedParts, dividerCol)
		}
		joinedParts = append(joinedParts, col)
	}

	grid := lipgloss.JoinHorizontal(lipgloss.Top, joinedParts...)
	content := lipgloss.JoinVertical(lipgloss.Left, title, "", grid)
	return m.theme.PaneActive.Width(width).Height(height).Render(content)
}

func (m Model) renderCompactWeekView(width, height int) string {
	weekStart := m.formatter.StartOfWeek(m.selectedDay)
	today := datefmt.DateOnly(m.now())
	compact := width < 60

	var pills []string
	for i := range 7 {
		day := weekStart.AddDate(0, 0, i)
		var label string
		if compact {
			label = fmt.Sprintf(" %02d ", day.Day())
		} else {
			label = fmt.Sprintf(" %s %02d ", day.Format("Mon")[:2], day.Day())
		}
		isToday := datefmt.SameDay(day, today)
		isSel := datefmt.SameDay(day, m.selectedDay)

		switch {
		case isToday && isSel:
			pills = append(pills, m.theme.TodaySelected.Render(label))
		case isToday:
			pills = append(pills, m.theme.TodayBadge.Render(label))
		case isSel:
			pills = append(pills, m.theme.SelectedBadge.Render(label))
		default:
			pills = append(pills, m.theme.Body.Render(label))
		}
	}

	ribbon := m.theme.HeaderBox.Width(width).Render(strings.Join(pills, " "))
	ribbonH := lipgloss.Height(ribbon)
	dayHeight := max(height-ribbonH, 8)
	dayPane := m.renderDayPane(width, dayHeight)
	return lipgloss.JoinVertical(lipgloss.Left, ribbon, dayPane)
}

func (m Model) renderWeekColumn(
	day time.Time,
	today time.Time,
	isSelectedDay bool,
	allDay []ical.Occurrence,
	timed []ical.Occurrence,
	allDayRows int,
	colWidth int,
	timedHeight int,
) string {
	var lines []string

	// Column day header.
	lines = append(lines, m.renderWeekDayHeader(day, today, isSelectedDay, colWidth))
	lines = append(lines, m.theme.Muted.Render(strings.Repeat("─", colWidth)))

	// All-day band (aligned across all 7 columns).
	if allDayRows > 0 {
		for r := range allDayRows {
			switch {
			case r == allDayRows-1 && len(allDay) > allDayRows:
				more := fmt.Sprintf("+%d more", len(allDay)-r)
				lines = append(lines, m.theme.Muted.Width(colWidth).Render(truncateWidth(more, colWidth)))
			case r < len(allDay):
				occ := allDay[r]
				selected := isSelectedDay && m.selectedEvent == r
				lines = append(lines, m.renderWeekAllDayCell(occ, selected, colWidth))
			default:
				lines = append(lines, strings.Repeat(" ", colWidth))
			}
		}
		lines = append(lines, m.theme.Muted.Render(strings.Repeat("╌", colWidth)))
	}

	// Timed event blocks.
	timedLines := make([]string, 0, len(timed)*3)
	allDayOffset := len(allDay)
	selectedStartLine := 0

	if len(timed) == 0 && len(allDay) == 0 {
		timedLines = append(timedLines, m.theme.Muted.Render("·"))
	} else {
		for i, occ := range timed {
			evIdx := allDayOffset + i
			selected := isSelectedDay && m.selectedEvent == evIdx
			if selected {
				selectedStartLine = len(timedLines)
			}
			timedLines = append(timedLines, m.renderWeekTimedBlock(occ, selected, colWidth)...)
		}
	}

	start := 0
	if isSelectedDay && len(timedLines) > timedHeight && selectedStartLine >= timedHeight/2 {
		start = min(selectedStartLine-timedHeight/2, len(timedLines)-timedHeight)
	}
	end := min(start+timedHeight, len(timedLines))
	lines = append(lines, timedLines[start:end]...)

	return lipgloss.NewStyle().Width(colWidth).Render(strings.Join(lines, "\n"))
}

func (m Model) renderWeekDayHeader(day, today time.Time, isSelected bool, colWidth int) string {
	wd := day.Format("Mon")[:2]
	text := fmt.Sprintf(" %s %02d ", wd, day.Day())
	isToday := datefmt.SameDay(day, today)

	var badge string
	switch {
	case isToday && isSelected:
		badge = m.theme.TodaySelected.Render(text)
	case isToday:
		badge = m.theme.TodayBadge.Render(text)
	case isSelected:
		badge = m.theme.SelectedBadge.Render(text)
	default:
		badge = m.theme.Title.Render(text)
	}

	return lipgloss.NewStyle().Width(colWidth).Align(lipgloss.Center).Render(badge)
}

func (m Model) renderWeekAllDayCell(occ ical.Occurrence, selected bool, colWidth int) string {
	color := m.calendarColor(occ.CalendarID)
	bar := m.theme.CalendarColorStyle(color).Render("▎")
	title := occ.Summary
	if strings.TrimSpace(title) == "" {
		title = "(No title)"
	}

	if selected {
		arrow := m.theme.SelectionArrow.Render("▸")
		trimmed := truncateWidth(title, max(colWidth-3, 4))
		return m.theme.ActiveRow.Width(colWidth).Render(arrow + bar + " " + trimmed)
	}
	trimmed := truncateWidth(title, max(colWidth-2, 4))
	return lipgloss.NewStyle().Width(colWidth).Render(bar + " " + m.theme.Body.Render(trimmed))
}

func (m Model) renderWeekTimedBlock(occ ical.Occurrence, selected bool, colWidth int) []string {
	color := m.calendarColor(occ.CalendarID)
	bar := m.theme.CalendarColorStyle(color).Render("▎")

	timeLabel := m.formatter.Time(occ.Start)
	if occ.Overlaps {
		timeLabel += " " + m.theme.OverlapBadge.Render("󰀦")
	}

	title := occ.Summary
	if strings.TrimSpace(title) == "" {
		title = "(No title)"
	}

	timeLine := m.theme.Muted.Render(truncateWidth(timeLabel, colWidth))
	var titleLine string
	if selected {
		arrow := m.theme.SelectionArrow.Render("▸")
		trimmed := truncateWidth(title, max(colWidth-3, 4))
		titleLine = m.theme.ActiveRow.Width(colWidth).Render(arrow + bar + " " + trimmed)
	} else {
		trimmed := truncateWidth(title, max(colWidth-2, 4))
		titleLine = bar + " " + m.theme.Body.Render(trimmed)
	}
	return []string{timeLine, titleLine, ""}
}

func (m Model) formatWeekBanner(weekStart, weekEnd time.Time) string {
	rangeText := fmt.Sprintf("%s – %s", m.formatter.ShortDate(weekStart), m.formatter.ShortDate(weekEnd))
	if m.formatter.ISOWeeks {
		wk := fmt.Sprintf("Week %02d", datefmt.ISOWeekNumber(m.selectedDay))
		return m.theme.Title.Render(wk) + m.theme.Muted.Render("  ·  ") + m.theme.Body.Render(rangeText)
	}
	return m.theme.Title.Render(rangeText)
}

func (m Model) renderColumnSeparator(height int) string {
	rows := make([]string, max(height, 1))
	pipe := m.theme.Muted.Render("│")
	for i := range rows {
		rows[i] = pipe
	}
	return strings.Join(rows, "\n")
}
