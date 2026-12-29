package ui

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"charm.land/huh/v2"
	"charm.land/lipgloss/v2"

	"github.com/gtk32/moondial/internal/datefmt"
	"github.com/gtk32/moondial/internal/ical"
	"github.com/gtk32/moondial/internal/store"
	"github.com/gtk32/moondial/internal/theme"
)

type eventFormData struct {
	Title          string
	Emoji          string
	CalendarID     string
	Date           string
	AllDay         bool
	AllDaySpanDays int
	StartTime      string
	EndTime        string
	Repeat         string
	Reminder       string
	Location       string
	Notes          string
}

func reminderSelectField(value *string) huh.Field {
	return huh.NewSelect[string]().
		Title("Reminder").
		Height(5).
		Options(
			huh.NewOption("None", ""),
			huh.NewOption("At start", "PT0S"),
			huh.NewOption("10 min before", "-PT10M"),
			huh.NewOption("15 min before", "-PT15M"),
			huh.NewOption("30 min before", "-PT30M"),
			huh.NewOption("1 hour before", "-PT1H"),
			huh.NewOption("1 day before", "-P1D"),
		).
		Value(value)
}

func newEventForm(
	selectedDay time.Time,
	now time.Time,
	f datefmt.Formatter,
	writable []store.Calendar,
	defaultCalID string,
	th theme.Theme,
	width int,
) (*huh.Form, *eventFormData) {
	cal, _ := resolveDefaultWritableCalendar(defaultCalID, writable)

	// Smart default start: next full hour after now, 1 hour duration (clamped at 23:00–23:59).
	defaultStart, defaultEnd := defaultEventTimeRange(now)

	data := &eventFormData{
		CalendarID: cal.ID,
		Date:       f.ShortDate(selectedDay),
		AllDay:     false,
		StartTime:  defaultStart,
		EndTime:    defaultEnd,
		Repeat:     "",
	}

	basicFields := []huh.Field{
		huh.NewInput().
			Title("Title").
			Placeholder("e.g. Dentist appointment").
			Value(&data.Title).
			Validate(func(s string) error {
				if strings.TrimSpace(s) == "" {
					return errors.New("title is required")
				}
				return nil
			}),
	}

	if len(writable) > 1 {
		opts := make([]huh.Option[string], len(writable))
		for i, c := range writable {
			label := c.Name
			if c.Icon != "" {
				label = c.Icon + " " + label
			}
			opts[i] = huh.NewOption(label, c.ID)
		}
		basicFields = append(basicFields,
			huh.NewSelect[string]().
				Title("Calendar").
				Options(opts...).
				Value(&data.CalendarID),
		)
	}

	basicFields = append(basicFields,
		huh.NewInput().
			Title("Date").
			Description("Accepts "+f.PresetLabel()+", YYYY-MM-DD, +1d, or tomorrow").
			Value(&data.Date).
			Validate(func(s string) error {
				_, err := ParseJumpTarget(s, now, f)
				return err
			}),
		huh.NewConfirm().
			Title("All day?").
			Affirmative("Yes").
			Negative("No").
			Value(&data.AllDay),
	)

	basicsGroup := huh.NewGroup(basicFields...).Title("New Event — Basics")

	timeGroup := huh.NewGroup(
		huh.NewInput().
			Title("Start (HH:MM)").
			Placeholder("14:00").
			Value(&data.StartTime).
			Validate(validateHHMM),
		huh.NewInput().
			Title("End (HH:MM)").
			Placeholder("15:00").
			Value(&data.EndTime).
			Validate(func(s string) error {
				if err := validateHHMM(s); err != nil {
					return err
				}
				sh, sm, okS := parseClockHHMM(data.StartTime)
				eh, em, okE := parseClockHHMM(s)
				if okS && okE && (eh*60+em) <= (sh*60+sm) {
					return errors.New("end time must be after start time")
				}
				return nil
			}),
	).Title("New Event — Time").WithHideFunc(func() bool {
		return data.AllDay
	})

	detailsGroup := huh.NewGroup(
		huh.NewSelect[string]().
			Title("Emoji (press / to search)").
			Height(6).
			OptionsFunc(func() []huh.Option[string] {
				return BuildEmojiSelectOptions(data.Title)
			}, &data.Title).
			Value(&data.Emoji),
		huh.NewSelect[string]().
			Title("Repeat").
			Options(
				huh.NewOption("None", ""),
				huh.NewOption("Daily", "FREQ=DAILY"),
				huh.NewOption("Weekly", "FREQ=WEEKLY"),
				huh.NewOption("Monthly", "FREQ=MONTHLY"),
				huh.NewOption("Yearly", "FREQ=YEARLY"),
			).
			Value(&data.Repeat),
		reminderSelectField(&data.Reminder),
		huh.NewInput().
			Title("Location").
			Placeholder("Optional").
			Value(&data.Location),
		huh.NewText().
			Title("Notes").
			Placeholder("Optional notes...").
			Lines(3).
			Value(&data.Notes),
	).Title("New Event — Details")

	formWidth := min(max(width-10, 44), 66)
	form := huh.NewForm(basicsGroup, timeGroup, detailsGroup).
		WithTheme(moonflyHuhTheme(th)).
		WithWidth(formWidth).
		WithShowHelp(true).
		WithShowErrors(true)

	return form, data
}

func newEditEventForm(
	ev ical.Event,
	now time.Time,
	f datefmt.Formatter,
	th theme.Theme,
	width int,
) (*huh.Form, *eventFormData) {
	displayStart := ev.Start
	displayEnd := ev.End
	if !ev.AllDay {
		displayStart = ev.Start.In(now.Location())
		displayEnd = ev.End.In(now.Location())
	}

	startTime := displayStart.Format("15:04")
	endTime := displayEnd.Format("15:04")
	allDaySpan := 1
	if ev.AllDay {
		allDaySpan = calendarDaySpan(ev.Start, ev.End)
		startTime, endTime = defaultEventTimeRange(now)
	}

	repeatVal := ""
	switch strings.ToUpper(strings.TrimSpace(ev.RRule)) {
	case "FREQ=DAILY", "FREQ=WEEKLY", "FREQ=MONTHLY", "FREQ=YEARLY":
		repeatVal = strings.ToUpper(strings.TrimSpace(ev.RRule))
	}

	reminderVal := ""
	switch strings.ToUpper(strings.TrimSpace(ev.Reminder)) {
	case "PT0S", "-PT0S", "PT0M", "-PT0M":
		reminderVal = "PT0S"
	case "-PT10M", "-PT15M", "-PT30M", "-PT1H", "-P1D":
		reminderVal = strings.ToUpper(strings.TrimSpace(ev.Reminder))
	}

	existingEmoji, cleanTitle := StripLeadingEmoji(ev.Summary)

	data := &eventFormData{
		Title:          cleanTitle,
		Emoji:          existingEmoji,
		CalendarID:     ev.CalendarID,
		Date:           f.ShortDate(displayStart),
		AllDay:         ev.AllDay,
		AllDaySpanDays: allDaySpan,
		StartTime:      startTime,
		EndTime:        endTime,
		Repeat:         repeatVal,
		Reminder:       reminderVal,
		Location:       ev.Location,
		Notes:          ev.Description,
	}

	basicsGroup := huh.NewGroup(
		huh.NewInput().
			Title("Title").
			Value(&data.Title).
			Validate(func(s string) error {
				if strings.TrimSpace(s) == "" {
					return errors.New("title is required")
				}
				return nil
			}),
		huh.NewInput().
			Title("Date").
			Description("Accepts "+f.PresetLabel()+", YYYY-MM-DD, +1d, or tomorrow").
			Value(&data.Date).
			Validate(func(s string) error {
				_, err := ParseJumpTarget(s, now, f)
				return err
			}),
		huh.NewConfirm().
			Title("All day?").
			Affirmative("Yes").
			Negative("No").
			Value(&data.AllDay),
	).Title("Edit Event — Basics")

	timeGroup := huh.NewGroup(
		huh.NewInput().
			Title("Start (HH:MM)").
			Value(&data.StartTime).
			Validate(validateHHMM),
		huh.NewInput().
			Title("End (HH:MM)").
			Value(&data.EndTime).
			Validate(func(s string) error {
				if err := validateHHMM(s); err != nil {
					return err
				}
				sh, sm, okS := parseClockHHMM(data.StartTime)
				eh, em, okE := parseClockHHMM(s)
				if okS && okE && (eh*60+em) <= (sh*60+sm) {
					return errors.New("end time must be after start time")
				}
				return nil
			}),
	).Title("Edit Event — Time").WithHideFunc(func() bool {
		return data.AllDay
	})

	detailsGroup := huh.NewGroup(
		huh.NewSelect[string]().
			Title("Emoji (press / to search)").
			Height(6).
			OptionsFunc(func() []huh.Option[string] {
				return BuildEmojiSelectOptions(data.Title)
			}, &data.Title).
			Value(&data.Emoji),
		huh.NewSelect[string]().
			Title("Repeat").
			Options(
				huh.NewOption("None", ""),
				huh.NewOption("Daily", "FREQ=DAILY"),
				huh.NewOption("Weekly", "FREQ=WEEKLY"),
				huh.NewOption("Monthly", "FREQ=MONTHLY"),
				huh.NewOption("Yearly", "FREQ=YEARLY"),
			).
			Value(&data.Repeat),
		reminderSelectField(&data.Reminder),
		huh.NewInput().
			Title("Location").
			Placeholder("Optional").
			Value(&data.Location),
		huh.NewText().
			Title("Notes").
			Placeholder("Optional notes...").
			Lines(3).
			Value(&data.Notes),
	).Title("Edit Event — Details")

	formWidth := min(max(width-10, 44), 66)
	form := huh.NewForm(basicsGroup, timeGroup, detailsGroup).
		WithTheme(moonflyHuhTheme(th)).
		WithWidth(formWidth).
		WithShowHelp(true).
		WithShowErrors(true)

	return form, data
}

func buildEventFromForm(data *eventFormData, base time.Time, f datefmt.Formatter) (ical.Event, error) {
	title := strings.TrimSpace(data.Title)
	if title == "" {
		return ical.Event{}, errors.New("title is required")
	}
	title = ApplyEmoji(data.Emoji, title)

	day, err := ParseJumpTarget(data.Date, base, f)
	if err != nil {
		return ical.Event{}, fmt.Errorf("invalid date: %w", err)
	}

	ev := ical.Event{
		Summary:     title,
		Location:    strings.TrimSpace(data.Location),
		Description: strings.TrimSpace(data.Notes),
		AllDay:      data.AllDay,
		RRule:       strings.TrimSpace(data.Repeat),
		Reminder:    strings.TrimSpace(data.Reminder),
	}

	if data.AllDay {
		ev.Start = datefmt.DateOnly(day)
		ev.End = ev.Start.AddDate(0, 0, max(data.AllDaySpanDays, 1))
		return ev, nil
	}

	sh, sm, okS := parseClockHHMM(data.StartTime)
	if !okS {
		return ical.Event{}, fmt.Errorf("invalid start time %q (use HH:MM)", data.StartTime)
	}
	eh, em, okE := parseClockHHMM(data.EndTime)
	if !okE {
		return ical.Event{}, fmt.Errorf("invalid end time %q (use HH:MM)", data.EndTime)
	}

	ev.Start = time.Date(day.Year(), day.Month(), day.Day(), sh, sm, 0, 0, day.Location())
	ev.End = time.Date(day.Year(), day.Month(), day.Day(), eh, em, 0, 0, day.Location())
	if !ev.End.After(ev.Start) {
		return ical.Event{}, errors.New("end time must be after start time")
	}

	return ev, nil
}

func defaultEventTimeRange(now time.Time) (string, string) {
	if now.Hour() >= 22 {
		return "23:00", "23:59"
	}
	startHour := now.Hour() + 1
	return fmt.Sprintf("%02d:00", startHour), fmt.Sprintf("%02d:00", startHour+1)
}

func validateHHMM(s string) error {
	if _, _, ok := parseClockHHMM(s); !ok {
		return errors.New("use 24h HH:MM format (e.g. 14:30)")
	}
	return nil
}

func calendarDaySpan(start, end time.Time) int {
	s := time.Date(start.Year(), start.Month(), start.Day(), 0, 0, 0, 0, time.UTC)
	e := time.Date(end.Year(), end.Month(), end.Day(), 0, 0, 0, 0, time.UTC)
	return max(int(e.Sub(s)/(24*time.Hour)), 1)
}

func moonflyHuhTheme(th theme.Theme) huh.Theme {
	return huh.ThemeFunc(func(isDark bool) *huh.Styles {
		s := huh.ThemeBase(isDark)
		p := th.Palette

		accent := lipgloss.Color(p.BorderFocus)
		secondary := lipgloss.Color(p.Secondary)
		primary := lipgloss.Color(p.TextPrimary)
		muted := lipgloss.Color(p.TextMuted)
		errColor := lipgloss.Color(p.Error)
		canvas := lipgloss.Color(p.Canvas)

		s.Focused.Base = s.Focused.Base.BorderForeground(accent)
		s.Focused.Title = s.Focused.Title.Foreground(accent).Bold(true)
		s.Focused.Description = s.Focused.Description.Foreground(muted)
		s.Focused.ErrorIndicator = s.Focused.ErrorIndicator.Foreground(errColor)
		s.Focused.ErrorMessage = s.Focused.ErrorMessage.Foreground(errColor)
		s.Focused.SelectSelector = s.Focused.SelectSelector.Foreground(accent)
		s.Focused.Option = s.Focused.Option.Foreground(primary)
		s.Focused.SelectedOption = s.Focused.SelectedOption.Foreground(secondary).Bold(true)
		s.Focused.FocusedButton = s.Focused.FocusedButton.Foreground(canvas).Background(accent).Bold(true)
		s.Focused.BlurredButton = s.Focused.BlurredButton.Foreground(primary).Background(lipgloss.Color(p.SurfaceActive))
		s.Focused.TextInput.Prompt = s.Focused.TextInput.Prompt.Foreground(secondary)
		s.Focused.TextInput.Text = s.Focused.TextInput.Text.Foreground(primary)
		s.Focused.TextInput.Placeholder = s.Focused.TextInput.Placeholder.Foreground(muted)

		s.Blurred.Title = s.Blurred.Title.Foreground(muted)
		s.Blurred.Description = s.Blurred.Description.Foreground(muted)
		s.Group.Title = s.Group.Title.Foreground(secondary).Bold(true)
		return s
	})
}
