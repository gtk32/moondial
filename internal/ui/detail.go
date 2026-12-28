package ui

import (
	"fmt"
	"strings"

	"charm.land/bubbles/v2/viewport"
	"charm.land/lipgloss/v2"

	"github.com/gtk32/moondial/internal/ical"
)

func (m *Model) openDetailModal(occ ical.Occurrence) {
	m.detailOcc = occ
	m.mode = modeDetail

	boxWidth := min(max(m.width-12, 44), 72)
	vpWidth := max(boxWidth-6, 30)
	vpHeight := min(max(m.height-18, 4), 12)

	vp := viewport.New(viewport.WithWidth(vpWidth), viewport.WithHeight(vpHeight))
	vp.SoftWrap = true

	desc := strings.TrimSpace(occ.Description)
	if desc == "" {
		vp.SetContent(m.theme.Muted.Render("No notes."))
	} else {
		vp.SetContent(m.theme.Body.Render(desc))
	}
	m.detailViewport = vp
}

func (m Model) renderDetailOverlay(width, height int) string {
	occ := m.detailOcc
	boxWidth := min(max(width-12, 44), 72)
	innerWidth := max(boxWidth-6, 30)

	summary := occ.Summary
	if strings.TrimSpace(summary) == "" {
		summary = "(No title)"
	}

	calTag := m.formatCalendarTag(occ.CalendarID)
	headerLine := m.theme.Title.Render(truncateWidth(summary, max(innerWidth-lipgloss.Width(calTag)-2, 12)))
	if calTag != "" {
		headerLine += "  " + calTag
	}

	var rows []string
	rows = append(rows, headerLine)

	if occ.Protected {
		rows = append(rows, m.theme.ProtectedBadge.Render("󰌾 External / protected event (read-only)"))
	}
	if occ.Overlaps {
		rows = append(rows, m.theme.OverlapBadge.Render("󰀦 Overlaps with another event on this day"))
	}

	rows = append(rows, "")

	// Date & time metadata.
	dateLine := m.formatter.LongDate(occ.Start)
	if occ.AllDay {
		dateLine += "  " + m.theme.AllDayPill.Render("ALL DAY")
		if occ.DayTotal > 1 {
			dateLine += "  " + m.theme.Muted.Render(fmt.Sprintf("Day %d/%d", occ.DayIndex, occ.DayTotal))
		}
	} else {
		dateLine += "  ·  " + m.formatter.TimeRange(occ.Start, occ.End)
		tzName := occ.Start.Location().String()
		if tzName != "" {
			dateLine += " " + m.theme.Muted.Render("("+tzName+")")
		}
	}
	rows = append(rows, m.theme.HintKey.Render("When:  ")+m.theme.Body.Render(dateLine))

	if occ.Event != nil && occ.Event.RRule != "" {
		repeatText := ical.DescribeRRule(occ.Event.RRule)
		rows = append(rows, m.theme.HintKey.Render("Repeat: ")+m.theme.Body.Render(repeatText))
	}
	if remLabel := ical.FormatReminderLabel(occ.Reminder); remLabel != "" {
		rows = append(rows, m.theme.HintKey.Render("Remind: ")+m.theme.Body.Render("󰂚 "+remLabel))
	}

	if loc := strings.TrimSpace(occ.Location); loc != "" {
		rows = append(rows, m.theme.HintKey.Render("Where: ")+m.theme.Body.Render(truncateWidth(loc, innerWidth-8)))
	}

	rows = append(rows, "", m.theme.Muted.Render("Notes:"), m.detailViewport.View(), "")

	// Footer actions.
	var actions []string
	if m.canModifyOccurrence(occ) == nil {
		actions = append(actions,
			m.theme.HintKey.Render("[e]")+" "+m.theme.HintDesc.Render("edit"),
			m.theme.HintKey.Render("[d]")+" "+m.theme.HintDesc.Render("delete"),
		)
	} else {
		actions = append(actions, m.theme.Muted.Render("read-only"))
	}
	actions = append(actions,
		m.theme.HintKey.Render("[j/k]")+" "+m.theme.HintDesc.Render("scroll"),
		m.theme.HintKey.Render("[Esc]")+" "+m.theme.HintDesc.Render("close"),
	)
	rows = append(rows, strings.Join(actions, m.theme.Muted.Render("  ·  ")))

	box := m.theme.ModalBox.Width(boxWidth).Render(strings.Join(rows, "\n"))
	return lipgloss.Place(width, height, lipgloss.Center, lipgloss.Center, box)
}

func (m Model) renderConfirmDeleteOverlay(width, height int) string {
	occ := m.deleteOcc
	boxWidth := min(max(width-16, 44), 64)

	title := m.theme.ToastError.Render("󰆴 Delete Event?")
	summary := m.theme.Title.Render(truncateWidth(occ.Summary, boxWidth-8))

	when := m.formatter.LongDate(occ.Start)
	if occ.AllDay {
		when += " (All day)"
	} else {
		when += " · " + m.formatter.TimeRange(occ.Start, occ.End)
	}

	calTag := m.formatCalendarTag(occ.CalendarID)
	note := m.theme.Muted.Render("Moves .ics file to local trash (press u after deleting to undo).")

	actions := m.theme.ToastError.Render("[y] delete") +
		m.theme.Muted.Render("  ·  ") +
		m.theme.HintKey.Render("[n / Esc]") + " " + m.theme.HintDesc.Render("cancel")

	body := strings.Join([]string{
		title,
		"",
		summary,
		m.theme.Body.Render(when) + "  " + calTag,
		"",
		note,
		"",
		actions,
	}, "\n")

	dangerBox := m.theme.ModalBox.
		BorderForeground(lipgloss.Color(m.theme.Palette.Error)).
		Width(boxWidth).
		Render(body)

	return lipgloss.Place(width, height, lipgloss.Center, lipgloss.Center, dangerBox)
}

func (m Model) renderFormOverlay(width, height int) string {
	if m.eventForm == nil {
		return ""
	}
	heading := "󰃭 New Event"
	if m.editingEvent != nil {
		heading = "󰏫 Edit Event"
	}
	title := m.theme.RenderBrand(heading)
	hint := m.theme.Muted.Render("Tab / Shift+Tab fields · Ctrl+S save · Enter next · Esc cancel")

	parts := []string{title, "", m.eventForm.View()}
	if m.toast != "" && m.toastErr {
		parts = append(parts, "", m.theme.ToastError.Render("✗ "+m.toast))
	}
	parts = append(parts, "", hint)

	box := m.theme.ModalBox.Render(strings.Join(parts, "\n"))
	return lipgloss.Place(width, height, lipgloss.Center, lipgloss.Center, box)
}
