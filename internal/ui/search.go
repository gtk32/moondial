package ui

import (
	"fmt"
	"sort"
	"strings"

	"charm.land/lipgloss/v2"

	"github.com/gtk32/moondial/internal/ical"
)

const maxSearchVisibleRows = 10

func (m *Model) refreshSearchResults() {
	m.searchResults = nil
	m.searchIndex = 0
	if m.store == nil {
		return
	}

	query := strings.ToLower(strings.TrimSpace(m.searchInput.Value()))
	hidden := make(map[string]struct{})
	for _, cal := range m.store.Calendars {
		if cal.Hidden {
			hidden[cal.ID] = struct{}{}
		}
	}

	// Search across a wide window (-1 year to +2 years) plus raw event matches
	// so both recurring and single events appear with their concrete dates.
	now := m.now()
	rangeStart := now.AddDate(-1, 0, 0)
	rangeEnd := now.AddDate(2, 0, 0)

	occs := m.store.OccurrencesInRange(rangeStart, rangeEnd, m.loc, false)
	seen := make(map[string]struct{})
	pastRecurring := make(map[string]ical.Occurrence)

	for _, occ := range occs {
		if _, skip := hidden[occ.CalendarID]; skip {
			continue
		}
		if query != "" && !occurrenceMatchesQuery(occ, query) {
			continue
		}
		// Deduplicate recurring series to avoid flooding results with 100 identical lines;
		// prefer the earliest upcoming occurrence, falling back to the latest past occurrence.
		if occ.Recurring && occ.UID != "" {
			key := occ.CalendarID + ":" + occ.UID
			if _, exists := seen[key]; exists {
				continue
			}
			if occ.End.Before(now) {
				pastRecurring[key] = occ
				continue
			}
			seen[key] = struct{}{}
			delete(pastRecurring, key)
		}
		m.searchResults = append(m.searchResults, occ)
	}

	for _, occ := range pastRecurring {
		m.searchResults = append(m.searchResults, occ)
	}

	sort.SliceStable(m.searchResults, func(i, j int) bool {
		return m.searchResults[i].Start.Before(m.searchResults[j].Start)
	})
}

func occurrenceMatchesQuery(occ ical.Occurrence, lowerQuery string) bool {
	return strings.Contains(strings.ToLower(occ.Summary), lowerQuery) ||
		strings.Contains(strings.ToLower(occ.Location), lowerQuery) ||
		strings.Contains(strings.ToLower(occ.Description), lowerQuery)
}

func (m Model) renderSearchOverlay(width, height int) string {
	boxWidth := min(max(width-10, 48), 76)
	innerWidth := max(boxWidth-6, 36)

	title := m.theme.RenderBrand("󰍉 Search Events")
	inputLine := m.theme.PromptLabel.Render("/ ") + m.searchInput.View()
	rule := m.theme.Muted.Render(strings.Repeat("─", innerWidth))

	rows := []string{title, "", inputLine, rule}

	if len(m.searchResults) == 0 {
		rows = append(rows, m.theme.Muted.Render("No matching events found."))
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

	hint := m.theme.Muted.Render("↑/↓ or Ctrl+N/P select · Enter jump · Esc close")
	rows = append(rows, "", hint)

	box := m.theme.ModalBox.Width(boxWidth).Render(strings.Join(rows, "\n"))
	return lipgloss.Place(width, height, lipgloss.Center, lipgloss.Center, box)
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
