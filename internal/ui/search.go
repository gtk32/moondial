package ui

import (
	"fmt"
	"strings"

	"charm.land/lipgloss/v2"

	"github.com/gtk32/moondial/internal/datefmt"
	"github.com/gtk32/moondial/internal/ical"
)

const maxSearchVisibleRows = 10

func (m *Model) refreshSearchResults() {
	m.searchResults = nil
	m.searchIndex = 0
	if m.store == nil {
		return
	}

	todayStart := datefmt.DateOnly(m.now().In(m.loc))
	m.searchResults = m.store.SearchOccurrences(
		m.searchInput.Value(),
		todayStart,
		m.searchPast,
		m.loc,
		false,
	)
}

func (m Model) renderSearchOverlay(width, height int) string {
	boxWidth := min(max(width-10, 48), 76)
	innerWidth := max(boxWidth-6, 36)

	titleLine := m.renderSearchHeader(innerWidth)
	inputLine := m.theme.PromptLabel.Render("/ ") + m.searchInput.View()
	rule := m.theme.Muted.Render(strings.Repeat("─", innerWidth))

	rows := []string{titleLine, "", inputLine, rule}

	if len(m.searchResults) == 0 {
		emptyMsg := "No matching upcoming events found."
		if m.searchPast {
			emptyMsg = "No matching past events found."
		}
		rows = append(rows, m.theme.Muted.Render(emptyMsg))
	} else {
		visible := min(maxSearchVisibleRows, max(height-16, 4))
		start := 0
		if len(m.searchResults) > visible && m.searchIndex >= visible/2 {
			start = min(m.searchIndex-visible/2, len(m.searchResults)-visible)
		}
		end := min(start+visible, len(m.searchResults))

		for i := start; i < end; i++ {
			occ := m.searchResults[i]
			selected := i == m.searchIndex
			rows = append(rows, m.renderSearchRow(occ, selected, innerWidth))
		}

		if len(m.searchResults) > visible {
			countHint := fmt.Sprintf("Showing %d–%d of %d matches", start+1, end, len(m.searchResults))
			rows = append(rows, "", m.theme.Muted.Render(countHint))
		}
	}

	hint := m.theme.Muted.Render("↑/↓ select · Tab upcoming/past · Enter jump · Esc close")
	rows = append(rows, "", hint)

	box := m.theme.ModalBox.Width(boxWidth).Render(strings.Join(rows, "\n"))
	return lipgloss.Place(width, height, lipgloss.Center, lipgloss.Center, box)
}

func (m Model) renderSearchHeader(innerWidth int) string {
	title := m.theme.RenderBrand("󰍉 Search Events")

	var upcomingTab, pastTab string
	if m.searchPast {
		upcomingTab = m.theme.TabInactive.Render("Upcoming")
		pastTab = m.theme.TabActive.Render("Past")
	} else {
		upcomingTab = m.theme.TabActive.Render("Upcoming")
		pastTab = m.theme.TabInactive.Render("Past")
	}
	tabs := upcomingTab + pastTab

	gap := innerWidth - lipgloss.Width(title) - lipgloss.Width(tabs)
	if gap >= 2 {
		return title + strings.Repeat(" ", gap) + tabs
	}
	return title + "  " + tabs
}

func (m Model) renderSearchRow(occ ical.Occurrence, selected bool, innerWidth int) string {
	color := m.calendarColor(occ.CalendarID)
	bar := m.theme.CalendarColorStyle(color).Render("▎")

	dateStr := m.formatter.ShortDate(occ.Start)
	if !occ.AllDay {
		dateStr += " " + m.formatter.Time(occ.Start)
	}
	dateCol := lipgloss.NewStyle().Width(17).Render(m.theme.Muted.Render(dateStr))

	calTag := m.formatCalendarTag(occ.CalendarID)
	calTagW := lipgloss.Width(calTag)

	summary := occ.Summary
	if strings.TrimSpace(summary) == "" {
		summary = "(No title)"
	}
	trimmed := truncateWidth(summary, max(innerWidth-23-calTagW, 8))

	prefix := "  "
	titleStyle := m.theme.Title
	if selected {
		prefix = m.theme.SelectionArrow.Render("▸ ")
		titleStyle = m.theme.ActiveRow
	}

	left := prefix + dateCol + " " + bar + " " + titleStyle.Render(trimmed)
	gap := innerWidth - lipgloss.Width(left) - calTagW

	var line string
	if gap >= 1 {
		line = left + strings.Repeat(" ", gap) + calTag
	} else {
		line = left + " " + calTag
	}
	if selected {
		return m.theme.ActiveRow.Width(innerWidth).Render(line)
	}
	return line
}

func (m Model) renderFilterOverlay(width, height int) string {
	boxWidth := min(max(width-16, 44), 60)
	innerWidth := max(boxWidth-6, 30)

	title := m.theme.RenderBrand("󰈲 Calendars")
	rows := []string{title, ""}

	cals := m.calendars()
	if len(cals) == 0 {
		rows = append(rows, m.theme.Muted.Render("No calendars yet — press a to create one."))
	} else {
		for i, cal := range cals {
			selected := i == m.filterIndex
			prefix := "  "
			if selected {
				prefix = m.theme.SelectionArrow.Render("▸ ")
			}

			var check string
			if cal.Hidden {
				check = m.theme.Muted.Render("[○]")
			} else {
				check = m.theme.CalendarColorStyle(cal.Color).Render("[●]")
			}

			label := cal.Name
			if cal.Icon != "" {
				label = cal.Icon + " " + label
			}
			if cal.ReadOnly {
				label += " (read-only)"
			}
			label = truncateWidth(label, max(innerWidth-8, 12))

			nameStyle := m.theme.Body
			if cal.Hidden {
				nameStyle = m.theme.Muted
			}
			if selected {
				nameStyle = m.theme.ActiveRow
			}

			line := prefix + check + " " + nameStyle.Render(label)
			if selected {
				line = m.theme.ActiveRow.Width(innerWidth).Render(line)
			}
			rows = append(rows, line)
		}
	}

	rows = append(rows, "", m.theme.Muted.Render("j/k move · Space/Enter toggle · Esc close"))
	box := m.theme.ModalBox.Width(boxWidth).Render(strings.Join(rows, "\n"))
	return lipgloss.Place(width, height, lipgloss.Center, lipgloss.Center, box)
}
