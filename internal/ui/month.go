package ui

import (
	"fmt"
	"strings"
	"time"

	"charm.land/lipgloss/v2"

	"github.com/gtk32/moondial/internal/datefmt"
	"github.com/gtk32/moondial/internal/ical"
	"github.com/gtk32/moondial/internal/store"
)

const (
	maxDotsPerDay     = 3
	expandedMonthMinW = 75
)

func (m Model) renderMonthPane(width, height int) string {
	if m.zoomed && m.focus == paneMonth && width >= expandedMonthMinW {
		return m.renderExpandedMonthPane(width, height)
	}

	innerWidth := max(width-4, 24)
	innerHeight := max(height-2, 10)

	var lines []string

	// Title row inside the month pane.
	title := m.theme.Title.Render(m.formatter.MonthYear(m.selectedDay))
	lines = append(lines, title, "")

	// Weekday header row.
	headers := m.formatter.WeekdayHeaders()
	var hdr strings.Builder
	if m.formatter.ISOWeeks {
		hdr.WriteString(m.theme.Muted.Render("Wk "))
	}
	for i, d := range headers {
		if i > 0 {
			hdr.WriteString(" ")
		}
		hdr.WriteString(m.theme.Muted.Render(fmt.Sprintf(" %s ", d)))
	}
	lines = append(lines, hdr.String())

	// Render 6 week rows (number line + calendar dot line).
	today := datefmt.DateOnly(m.now())
	firstOfMonth := time.Date(m.selectedDay.Year(), m.selectedDay.Month(), 1, 0, 0, 0, 0, m.loc)
	gridStart := m.formatter.StartOfWeek(firstOfMonth)

	for week := range 6 {
		weekStart := gridStart.AddDate(0, 0, week*7)
		// Skip trailing 6th week if completely in the next month and height is tight.
		if week == 5 && weekStart.Month() != m.selectedDay.Month() && innerHeight < 18 {
			continue
		}

		numLine, dotLine := m.renderWeekRow(weekStart, today)
		lines = append(lines, numLine, dotLine)
	}

	// Calendar legend at the bottom of the month pane, wrapping across lines
	// so 3+ calendars (e.g. Personal, Work, Holidays) stay visible.
	availLegendLines := innerHeight - len(lines) - 1
	if availLegendLines > 0 {
		legendLines := m.renderCalendarLegend(innerWidth, availLegendLines)
		if len(legendLines) > 0 {
			lines = append(lines, "")
			lines = append(lines, legendLines...)
		}
	}

	content := strings.Join(lines, "\n")
	style := m.theme.PaneInactive
	if m.focus == paneMonth {
		style = m.theme.PaneActive
	}
	return style.Width(width).Height(height).Render(content)
}

func (m Model) renderWeekRow(weekStart, today time.Time) (string, string) {
	var numRow, dotRow strings.Builder

	if m.formatter.ISOWeeks {
		wn := fmt.Sprintf("%02d ", datefmt.ISOWeekNumber(weekStart))
		numRow.WriteString(m.theme.Muted.Render(wn))
		dotRow.WriteString("   ")
	}

	for col := range 7 {
		if col > 0 {
			numRow.WriteString(" ")
			dotRow.WriteString(" ")
		}

		day := weekStart.AddDate(0, 0, col)
		numRow.WriteString(m.renderDayCell(day, today))
		dotRow.WriteString(m.renderDayDots(day))
	}

	return numRow.String(), dotRow.String()
}

func (m Model) renderDayCell(day, today time.Time) string {
	label := fmt.Sprintf(" %02d ", day.Day())
	isSelected := datefmt.SameDay(day, m.selectedDay)
	isToday := datefmt.SameDay(day, today)
	inMonth := day.Month() == m.selectedDay.Month() && day.Year() == m.selectedDay.Year()

	switch {
	case isToday && isSelected:
		return m.theme.TodaySelected.Render(label)
	case isToday:
		return m.theme.TodayBadge.Render(label)
	case isSelected:
		return m.theme.SelectedBadge.Render(label)
	case !inMonth:
		return m.theme.Muted.Render(label)
	default:
		return m.theme.Body.Render(label)
	}
}

func (m Model) renderDayDots(day time.Time) string {
	key := dayKey(day)
	occs := m.monthCache[key]
	if len(occs) == 0 {
		return "    "
	}

	// Render up to 3 colored calendar dots plus '+' if more events exist.
	var b strings.Builder
	count := min(len(occs), maxDotsPerDay)
	for i := range count {
		color := m.calendarColor(occs[i].CalendarID)
		b.WriteString(m.theme.CalendarColorStyle(color).Render("●"))
	}

	extra := 0
	if len(occs) > maxDotsPerDay {
		b.WriteString(m.theme.Muted.Render("+"))
		extra = 1
	}

	// Pad cell to fixed 4-column width matching day number cell (" DD ").
	pad := 4 - (count + extra)
	if pad > 0 {
		b.WriteString(strings.Repeat(" ", pad))
	}
	return b.String()
}

func (m Model) renderCalendarLegend(maxWidth, maxLines int) []string {
	if m.store == nil || len(m.store.Calendars) == 0 {
		return []string{m.theme.Muted.Render(truncateWidth("No calendars — press a to create", maxWidth))}
	}
	if maxLines <= 0 {
		return nil
	}

	var (
		rows        []string
		currentRow  []string
		currentUsed int
	)

	flush := func() {
		if len(currentRow) > 0 {
			rows = append(rows, strings.Join(currentRow, "  "))
			currentRow = nil
			currentUsed = 0
		}
	}

	for i, cal := range m.store.Calendars {
		item := m.formatLegendItem(cal)
		itemW := lipgloss.Width(item)

		if len(currentRow) > 0 && currentUsed+2+itemW > maxWidth {
			if len(rows)+1 >= maxLines {
				remaining := len(m.store.Calendars) - i
				more := m.theme.Muted.Render(fmt.Sprintf("+%d", remaining))
				if currentUsed+2+lipgloss.Width(more) <= maxWidth {
					currentRow = append(currentRow, more)
				}
				break
			}
			flush()
		}

		if len(currentRow) > 0 {
			currentUsed += 2
		}
		currentRow = append(currentRow, item)
		currentUsed += itemW
	}
	flush()
	return rows
}

func (m Model) formatLegendItem(cal store.Calendar) string {
	dot := m.theme.CalendarColorStyle(cal.Color).Render("●")
	name := cal.Name
	if cal.Icon != "" {
		name = cal.Icon + " " + name
	}
	if cal.Hidden {
		return m.theme.Muted.Render("○ " + cal.Name)
	}
	return dot + " " + m.theme.Body.Render(name)
}

func (m Model) renderExpandedMonthPane(width, height int) string {
	innerWidth := max(width-4, 60)
	innerHeight := max(height-2, 14)

	wkColW := 0
	if m.formatter.ISOWeeks {
		wkColW = 3
	}
	colWidth := max((innerWidth-wkColW-6)/7, 8)
	gridWidth := wkColW + colWidth*7 + 6

	today := datefmt.DateOnly(m.now())
	firstOfMonth := time.Date(m.selectedDay.Year(), m.selectedDay.Month(), 1, 0, 0, 0, 0, m.loc)
	gridStart := m.formatter.StartOfWeek(firstOfMonth)

	numWeeks := 5
	if gridStart.AddDate(0, 0, 35).Month() == m.selectedDay.Month() {
		numWeeks = 6
	}

	// Title row + zoom hint.
	titleLeft := m.theme.Title.Render(m.formatter.MonthYear(m.selectedDay))
	zoomHint := m.theme.Muted.Render("[z / Esc] split view")
	titleGap := max(gridWidth-lipgloss.Width(titleLeft)-lipgloss.Width(zoomHint), 2)
	titleLine := titleLeft + strings.Repeat(" ", titleGap) + zoomHint

	// Weekday header row.
	headers := m.formatter.WeekdayHeaders()
	var hdrParts []string
	if m.formatter.ISOWeeks {
		hdrParts = append(hdrParts, m.theme.Muted.Width(wkColW).Render("Wk"))
	}
	for i, d := range headers {
		if i > 0 {
			hdrParts = append(hdrParts, m.theme.Muted.Render("│"))
		}
		hdrParts = append(hdrParts, m.theme.Muted.Width(colWidth).Align(lipgloss.Center).Render(d))
	}
	headerLine := strings.Join(hdrParts, "")
	topRule := m.renderExpandedHorizontalRule(wkColW, colWidth)

	// Budget vertical lines per week cell (leave space for title, header, dividers, and legend).
	fixedLines := 4 + (numWeeks - 1) + 2
	cellHeight := max((innerHeight-fixedLines)/numWeeks, 2)

	rows := []string{titleLine, "", headerLine, topRule}
	vSep := m.renderColumnSeparator(cellHeight)

	for week := range numWeeks {
		if week > 0 {
			rows = append(rows, topRule)
		}
		weekStart := gridStart.AddDate(0, 0, week*7)
		rows = append(rows, m.renderExpandedWeekRow(weekStart, today, wkColW, colWidth, cellHeight, vSep))
	}

	usedLines := 4 + numWeeks*cellHeight + (numWeeks - 1)
	if availLegend := innerHeight - usedLines - 1; availLegend > 0 {
		legendLines := m.renderCalendarLegend(innerWidth, availLegend)
		if len(legendLines) > 0 {
			rows = append(rows, "")
			rows = append(rows, legendLines...)
		}
	}

	content := strings.Join(rows, "\n")
	return m.theme.PaneActive.Width(width).Height(height).Render(content)
}

func (m Model) renderExpandedWeekRow(
	weekStart time.Time,
	today time.Time,
	wkColW int,
	colWidth int,
	cellHeight int,
	vSep string,
) string {
	parts := make([]string, 0, 14)

	if wkColW > 0 {
		wkLines := make([]string, cellHeight)
		wkLines[0] = m.theme.Muted.Width(wkColW).Render(fmt.Sprintf("%02d", datefmt.ISOWeekNumber(weekStart)))
		for i := 1; i < cellHeight; i++ {
			wkLines[i] = strings.Repeat(" ", wkColW)
		}
		parts = append(parts, strings.Join(wkLines, "\n"))
	}

	for col := range 7 {
		if col > 0 {
			parts = append(parts, vSep)
		}
		day := weekStart.AddDate(0, 0, col)
		parts = append(parts, m.renderExpandedDayCell(day, today, colWidth, cellHeight))
	}

	return lipgloss.JoinHorizontal(lipgloss.Top, parts...)
}

func (m Model) renderExpandedDayCell(day, today time.Time, colWidth, cellHeight int) string {
	lines := make([]string, 0, cellHeight)
	lines = append(lines, m.renderDayCell(day, today))

	occs := m.monthCache[dayKey(day)]
	maxEvents := max(cellHeight-1, 0)

	if maxEvents > 0 && len(occs) > 0 {
		showCount := len(occs)
		hasOverflow := false
		if len(occs) > maxEvents {
			hasOverflow = true
			showCount = maxEvents - 1
		}

		for i := range showCount {
			lines = append(lines, m.renderExpandedCellEvent(occs[i], colWidth))
		}
		if hasOverflow {
			remaining := len(occs) - showCount
			more := fmt.Sprintf("+%d more", remaining)
			lines = append(lines, m.theme.Muted.Render(truncateWidth(more, colWidth)))
		}
	}

	for len(lines) < cellHeight {
		lines = append(lines, "")
	}
	return lipgloss.NewStyle().Width(colWidth).Render(strings.Join(lines, "\n"))
}

func (m Model) renderExpandedCellEvent(occ ical.Occurrence, colWidth int) string {
	color := m.calendarColor(occ.CalendarID)
	bar := m.theme.CalendarColorStyle(color).Render("▎")

	title := strings.TrimSpace(occ.Summary)
	if title == "" {
		title = "(No title)"
	}

	prefix := ""
	if !occ.AllDay && colWidth >= 16 {
		prefix = m.formatter.Time(occ.Start) + " "
	}

	text := truncateWidth(prefix+title, max(colWidth-2, 4))
	return bar + " " + m.theme.Body.Render(text)
}

func (m Model) renderExpandedHorizontalRule(wkColW, colWidth int) string {
	var b strings.Builder
	if wkColW > 0 {
		b.WriteString(strings.Repeat("─", wkColW))
	}
	seg := strings.Repeat("─", colWidth)
	for i := range 7 {
		if i > 0 {
			b.WriteString("┼")
		}
		b.WriteString(seg)
	}
	return m.theme.Muted.Render(b.String())
}
