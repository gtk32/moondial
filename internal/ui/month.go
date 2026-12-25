package ui

import (
	"fmt"
	"strings"
	"time"

	"charm.land/lipgloss/v2"

	"github.com/gtk32/moondial/internal/datefmt"
)

const maxDotsPerDay = 3

func (m Model) renderMonthPane(width, height int) string {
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

	// Calendar legend at the bottom of the month pane if space permits.
	legend := m.renderCalendarLegend(innerWidth)
	if legend != "" && len(lines)+2 <= innerHeight {
		lines = append(lines, "", legend)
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

func (m Model) renderCalendarLegend(maxWidth int) string {
	if m.store == nil || len(m.store.Calendars) == 0 {
		return m.theme.Muted.Render("No calendars found")
	}

	var items []string
	used := 0
	for _, cal := range m.store.Calendars {
		dot := m.theme.CalendarColorStyle(cal.Color).Render("●")
		name := cal.Name
		if cal.Icon != "" {
			name = cal.Icon + " " + name
		}
		if cal.Hidden {
			name = m.theme.Muted.Render("○ " + cal.Name)
		} else {
			name = dot + " " + m.theme.Body.Render(name)
		}

		itemWidth := lipgloss.Width(name)
		if used > 0 && used+2+itemWidth > maxWidth {
			break
		}
		items = append(items, name)
		used += itemWidth + 2
	}

	return strings.Join(items, "  ")
}
