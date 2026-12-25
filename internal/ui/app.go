package ui

import (
	"fmt"
	"time"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/gtk32/moondial/internal/config"
	"github.com/gtk32/moondial/internal/datefmt"
	"github.com/gtk32/moondial/internal/ical"
	"github.com/gtk32/moondial/internal/store"
	"github.com/gtk32/moondial/internal/theme"
)

type uiMode int

const (
	modeNormal uiMode = iota
	modeGoto
	modeHelp
)

type focusPane int

const (
	paneMonth focusPane = iota
	paneDay
)

const (
	defaultWidth  = 100
	defaultHeight = 32
	splitMinWidth = 90
	toastDuration = 3 * time.Second
)

type tickNowMsg time.Time

type clearToastMsg struct {
	seq int
}

// Options configures optional hooks for deterministic testing.
type Options struct {
	Now    func() time.Time
	Reload func() (*store.Store, error)
	Loc    *time.Location
}

// Model is the root Bubble Tea v2 model for moondial.
type Model struct {
	cfg        config.Config
	theme      theme.Theme
	formatter  datefmt.Formatter
	store      *store.Store
	loc        *time.Location
	nowFunc    func() time.Time
	reloadFunc func() (*store.Store, error)

	width  int
	height int

	mode          uiMode
	focus         focusPane
	selectedDay   time.Time
	selectedEvent int

	gotoInput textinput.Model

	toast    string
	toastErr bool
	toastSeq int

	monthCache map[string][]ical.Occurrence
}

// NewModel builds the root moondial Bubble Tea v2 model.
func NewModel(cfg config.Config, st *store.Store, opts Options) (Model, error) {
	formatter, err := cfg.Formatter()
	if err != nil {
		return Model{}, fmt.Errorf("init date formatter: %w", err)
	}

	loc := opts.Loc
	if loc == nil {
		loc = time.Local
	}
	nowFunc := opts.Now
	if nowFunc == nil {
		nowFunc = func() time.Time { return time.Now().In(loc) }
	}
	reloadFunc := opts.Reload
	if reloadFunc == nil {
		reloadFunc = func() (*store.Store, error) {
			return store.Load(cfg, loc)
		}
	}

	th := theme.New(cfg.Theme)

	ti := textinput.New()
	ti.Prompt = ""
	ti.Placeholder = "2026-12-25 / W14 / +7d"
	ti.CharLimit = 32
	ti.SetWidth(24)

	m := Model{
		cfg:         cfg,
		theme:       th,
		formatter:   formatter,
		store:       st,
		loc:         loc,
		nowFunc:     nowFunc,
		reloadFunc:  reloadFunc,
		width:       defaultWidth,
		height:      defaultHeight,
		mode:        modeNormal,
		focus:       paneMonth,
		selectedDay: datefmt.DateOnly(nowFunc()),
		gotoInput:   ti,
		monthCache:  make(map[string][]ical.Occurrence),
	}
	m.refreshMonthCache()
	return m, nil
}

// Init starts the background minute clock tick so the NOW-line stays fresh.
func (m Model) Init() tea.Cmd {
	return scheduleMinuteTick()
}

// Update handles Bubble Tea v2 messages and delegates by UI mode.
func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		return m, nil

	case tickNowMsg:
		return m, scheduleMinuteTick()

	case clearToastMsg:
		if msg.seq == m.toastSeq {
			m.toast = ""
			m.toastErr = false
		}
		return m, nil

	case tea.KeyPressMsg:
		return m.handleKey(msg)
	}

	if m.mode == modeGoto {
		var cmd tea.Cmd
		m.gotoInput, cmd = m.gotoInput.Update(msg)
		return m, cmd
	}

	return m, nil
}

// View returns the declarative Bubble Tea v2 terminal view.
func (m Model) View() tea.View {
	content := m.renderLayout()
	v := tea.NewView(content)
	v.AltScreen = true
	v.WindowTitle = "moondial"
	return v
}

func (m Model) handleKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	if msg.String() == "ctrl+c" {
		return m, tea.Quit
	}

	switch m.mode {
	case modeHelp:
		return m.handleHelpKey(msg)
	case modeGoto:
		return m.handleGotoKey(msg)
	default:
		return m.handleNormalKey(msg)
	}
}

func (m Model) handleHelpKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc", "?", "q", "enter", "space":
		m.mode = modeNormal
	}
	return m, nil
}

func (m Model) handleGotoKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc":
		m.mode = modeNormal
		m.gotoInput.Blur()
		return m, nil

	case "enter":
		target, err := ParseJumpTarget(m.gotoInput.Value(), m.now(), m.formatter)
		if err != nil {
			cmd := m.setToast(err.Error(), true)
			return m, cmd
		}
		m.selectDay(target)
		m.mode = modeNormal
		m.gotoInput.Blur()
		cmd := m.setToast("Jumped to "+m.formatter.LongDate(target), false)
		return m, cmd
	}

	var cmd tea.Cmd
	m.gotoInput, cmd = m.gotoInput.Update(msg)
	return m, cmd
}

func (m Model) handleNormalKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	key := msg.String()

	switch key {
	case "q":
		return m, tea.Quit

	case "?":
		m.mode = modeHelp
		return m, nil

	case "tab":
		if m.focus == paneMonth {
			m.focus = paneDay
		} else {
			m.focus = paneMonth
		}
		m.clampSelectedEvent()
		return m, nil

	case "t":
		m.selectDay(datefmt.DateOnly(m.now()))
		return m, m.setToast("Jumped to today", false)

	case "g":
		m.mode = modeGoto
		m.gotoInput.Reset()
		return m, m.gotoInput.Focus()

	case "F":
		m.formatter = m.formatter.NextPreset()
		m.refreshMonthCache()
		return m, m.setToast("Date format: "+m.formatter.PresetLabel(), false)

	case "r":
		st, err := m.reloadFunc()
		if err != nil {
			return m, m.setToast("Reload failed: "+err.Error(), true)
		}
		m.store = st
		m.refreshMonthCache()
		m.clampSelectedEvent()
		return m, m.setToast(fmt.Sprintf("Reloaded %d events", len(st.Events)), false)

	case "H", "[":
		m.selectDay(m.selectedDay.AddDate(0, -1, 0))
		return m, nil

	case "L", "]":
		m.selectDay(m.selectedDay.AddDate(0, 1, 0))
		return m, nil
	}

	if m.focus == paneMonth {
		m.handleMonthNav(key)
	} else {
		m.handleDayNav(key)
	}
	return m, nil
}

func (m *Model) handleMonthNav(key string) {
	switch key {
	case "h", "left":
		m.selectDay(m.selectedDay.AddDate(0, 0, -1))
	case "l", "right":
		m.selectDay(m.selectedDay.AddDate(0, 0, 1))
	case "k", "up":
		m.selectDay(m.selectedDay.AddDate(0, 0, -7))
	case "j", "down":
		m.selectDay(m.selectedDay.AddDate(0, 0, 7))
	}
}

func (m *Model) handleDayNav(key string) {
	switch key {
	case "k", "up":
		if m.selectedEvent > 0 {
			m.selectedEvent--
		}
	case "j", "down":
		if maxIdx := len(m.selectedDayOccurrences()) - 1; m.selectedEvent < maxIdx {
			m.selectedEvent++
		}
	case "h", "left":
		m.selectDay(m.selectedDay.AddDate(0, 0, -1))
	case "l", "right":
		m.selectDay(m.selectedDay.AddDate(0, 0, 1))
	}
}

func (m *Model) selectDay(target time.Time) {
	prevYear, prevMonth := m.selectedDay.Year(), m.selectedDay.Month()
	m.selectedDay = datefmt.DateOnly(target.In(m.loc))
	m.selectedEvent = 0

	if m.selectedDay.Year() != prevYear || m.selectedDay.Month() != prevMonth {
		m.refreshMonthCache()
	}
}

func (m *Model) clampSelectedEvent() {
	count := len(m.selectedDayOccurrences())
	if count == 0 {
		m.selectedEvent = 0
		return
	}
	if m.selectedEvent >= count {
		m.selectedEvent = count - 1
	}
}

func (m *Model) refreshMonthCache() {
	m.monthCache = make(map[string][]ical.Occurrence)
	if m.store == nil {
		return
	}

	firstOfMonth := time.Date(m.selectedDay.Year(), m.selectedDay.Month(), 1, 0, 0, 0, 0, m.loc)
	gridStart := m.formatter.StartOfWeek(firstOfMonth)
	gridEnd := gridStart.AddDate(0, 0, 42)

	occs := m.store.OccurrencesInRange(gridStart, gridEnd, m.loc, false)
	for offset := range 42 {
		day := gridStart.AddDate(0, 0, offset)
		dayOccs := ical.ForDay(occs, day)
		if len(dayOccs) > 0 {
			m.monthCache[dayKey(day)] = dayOccs
		}
	}
}

func (m Model) selectedDayOccurrences() []ical.Occurrence {
	return m.monthCache[dayKey(m.selectedDay)]
}

func (m Model) calendarColor(calID string) string {
	if m.store == nil {
		return m.theme.Palette.Blue
	}
	if cal, ok := m.store.CalendarByID(calID); ok && cal.Color != "" {
		return cal.Color
	}
	return m.theme.Palette.Blue
}

func (m Model) now() time.Time {
	return m.nowFunc().In(m.loc)
}

func (m *Model) setToast(msg string, isErr bool) tea.Cmd {
	m.toast = msg
	m.toastErr = isErr
	m.toastSeq++
	seq := m.toastSeq
	return tea.Tick(toastDuration, func(time.Time) tea.Msg {
		return clearToastMsg{seq: seq}
	})
}

func (m Model) renderLayout() string {
	w := max(m.width, 40)
	h := max(m.height, 16)

	if m.mode == modeHelp {
		return m.renderHelpOverlay(w, h)
	}

	header := m.renderHeader(w)
	footer := m.renderFooter(w)

	headerHeight := lipgloss.Height(header)
	footerHeight := lipgloss.Height(footer)
	bodyHeight := max(h-headerHeight-footerHeight, 10)

	var body string
	if w >= splitMinWidth {
		monthWidth := 41
		if !m.formatter.ISOWeeks {
			monthWidth = 38
		}
		dayWidth := max(w-monthWidth-1, 30)
		left := m.renderMonthPane(monthWidth, bodyHeight)
		right := m.renderDayPane(dayWidth, bodyHeight)
		body = lipgloss.JoinHorizontal(lipgloss.Top, left, " ", right)
	} else {
		// Narrow terminal: show the focused pane cleanly at full width.
		if m.focus == paneMonth {
			body = m.renderMonthPane(w, bodyHeight)
		} else {
			body = m.renderDayPane(w, bodyHeight)
		}
	}

	return lipgloss.JoinVertical(lipgloss.Left, header, body, footer)
}

func dayKey(t time.Time) string {
	return t.Format("2006-01-02")
}

func scheduleMinuteTick() tea.Cmd {
	return tea.Tick(time.Minute, func(t time.Time) tea.Msg {
		return tickNowMsg(t)
	})
}
