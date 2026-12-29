package ui

import (
	"strings"

	"charm.land/lipgloss/v2"
)

func (m Model) renderGotoBar(width int) string {
	label := m.theme.PromptLabel.Render(" Jump to: ")
	inputView := m.gotoInput.View()

	preview := ""
	raw := strings.TrimSpace(m.gotoInput.Value())
	if raw != "" {
		if target, err := ParseJumpTarget(raw, m.now(), m.formatter); err == nil {
			preview = "  " + m.theme.PromptPreview.Render("→ "+m.formatter.LongDate(target))
		} else {
			preview = "  " + m.theme.ToastError.Render("✗ "+err.Error())
		}
	} else {
		preview = "  " + m.theme.Muted.Render("(YYYY-MM-DD, W14, +7d, tomorrow)")
	}

	line := label + inputView + preview
	if lipgloss.Width(line) > width {
		return truncateWidth(line, width)
	}
	return line
}

func (m Model) renderQuickAddBar(width int) string {
	label := m.theme.PromptLabel.Render(" Quick add: ")
	inputView := m.quickInput.View()

	preview := ""
	raw := strings.TrimSpace(m.quickInput.Value())
	if raw != "" {
		cals := m.calendars()
		targetDay := m.activeEventDay()
		if res, err := ParseQuickAdd(raw, targetDay, m.cfg.DefaultCalendar, cals); err == nil {
			when := "All day"
			if !res.Event.AllDay {
				when = m.formatter.TimeRange(res.Event.Start, res.Event.End)
			}
			tag := m.theme.CalendarColorStyle(res.Calendar.Color).Render("[" + res.Calendar.Name + "]")
			titlePreview := truncateWidth(res.Event.Summary, 24)
			dateLabel := m.formatter.ShortDate(targetDay)
			preview = "  " + m.theme.PromptPreview.Render("→ "+dateLabel+" "+when+" · "+titlePreview+" ") + tag
		} else {
			preview = "  " + m.theme.ToastError.Render("✗ "+err.Error())
		}
	} else {
		preview = "  " + m.theme.Muted.Render("(14:00-15:00 :coffee: Catch-up @Personal)")
	}

	line := label + inputView + preview
	if lipgloss.Width(line) > width {
		return truncateWidth(line, width)
	}
	return line
}

func (m Model) renderHelpOverlay(width, height int) string {
	title := m.theme.RenderBrand("󰃭 MOONDIAL — Keybindings")

	var rows []string
	rows = append(rows, title, "")

	const keyColWidth = 20
	for _, entry := range helpEntries {
		k := m.theme.HintKey.Width(keyColWidth).Render(entry.key)
		d := m.theme.Body.Render(entry.desc)
		rows = append(rows, k+" "+d)
	}

	rows = append(rows, "", m.theme.Muted.Render("Press ? or Esc to close"))

	box := m.theme.ModalBox.Render(strings.Join(rows, "\n"))
	return lipgloss.Place(width, height, lipgloss.Center, lipgloss.Center, box)
}
