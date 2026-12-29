package ui

import (
	"path/filepath"
	"strings"

	"charm.land/lipgloss/v2"

	"github.com/gtk32/moondial/internal/store"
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

	rows = append(rows,
		"",
		m.theme.Muted.Render("Tip: add public holiday .ics calendars via curl or vdirsyncer (see README)"),
		m.theme.Muted.Render("Press ? or Esc to close"),
	)

	box := m.theme.ModalBox.Render(strings.Join(rows, "\n"))
	return lipgloss.Place(width, height, lipgloss.Center, lipgloss.Center, box)
}

func (m Model) renderCreateCalendarOverlay(width, height int) string {
	boxWidth := min(max(width-16, 48), 68)
	innerWidth := max(boxWidth-6, 36)

	title := m.theme.RenderBrand("󰃭 Create Local Calendar")
	introText := "No calendars found yet. Enter a name for a local vdir folder:"
	if len(m.calendars()) > 0 {
		introText = "No writable calendars found. Enter a name for a local vdir folder:"
	}
	intro := m.theme.Body.Render(introText)
	inputRow := m.theme.PromptLabel.Render(" Name: ") + m.createCalInput.View()

	var preview string
	if name, err := store.ValidateLocalCalendarName(m.createCalInput.Value()); err == nil {
		target := filepath.Join(m.cfg.CalendarsDir, name)
		preview = m.theme.HintKey.Render("Path:  ") +
			m.theme.PromptPreview.Render(truncateWidth(target, max(innerWidth-7, 16)))
	} else {
		preview = m.theme.ToastError.Render("✗ " + truncateWidth(err.Error(), max(innerWidth-2, 16)))
	}

	actions := strings.Join([]string{
		m.theme.HintKey.Render("[Enter]") + " " + m.theme.HintDesc.Render("create"),
		m.theme.HintKey.Render("[Esc]") + " " + m.theme.HintDesc.Render("cancel"),
	}, m.theme.Muted.Render("  ·  "))

	rows := []string{
		title,
		"",
		intro,
		"",
		inputRow,
		preview,
		"",
		actions,
	}

	box := m.theme.ModalBox.Width(boxWidth).Render(strings.Join(rows, "\n"))
	return lipgloss.Place(width, height, lipgloss.Center, lipgloss.Center, box)
}
