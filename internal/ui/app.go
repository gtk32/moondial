package ui

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"charm.land/bubbles/v2/spinner"
	"charm.land/bubbles/v2/textinput"
	"charm.land/bubbles/v2/viewport"
	tea "charm.land/bubbletea/v2"
	"charm.land/huh/v2"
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
	modeQuickAdd
	modeHelp
	modeDetail
	modeForm
	modeConfirmDelete
	modeSearch
	modeFilter
	modeCreateCalendar
)

type viewMode int

const (
	viewMonth viewMode = iota
	viewWeek
	viewAgenda
)

type focusPane int

const (
	paneMonth focusPane = iota
	paneDay
)

type undoKind int

const (
	undoCreate undoKind = iota
	undoDelete
	undoEdit
)

type undoEntry struct {
	kind    undoKind
	created ical.Event
	trash   store.TrashRecord
	edit    store.EditRecord
}

const (
	defaultWidth  = 100
	defaultHeight = 32
	splitMinWidth = 90
	toastDuration = 3 * time.Second
	syncTimeout   = 60 * time.Second
)

type tickNowMsg time.Time

type clearToastMsg struct {
	seq int
}

type syncDoneMsg struct {
	res store.SyncResult
}

type watchReloadMsg struct{}

// Options configures optional hooks for deterministic testing and live reload.
type Options struct {
	Now      func() time.Time
	Reload   func() (*store.Store, error)
	SyncFunc func(ctx context.Context) store.SyncResult
	WatchCh  <-chan struct{}
	TrashDir string
	Loc      *time.Location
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
	syncFunc   func(ctx context.Context) store.SyncResult
	watchCh    <-chan struct{}
	trashDir   string

	width  int
	height int

	mode          uiMode
	view          viewMode
	focus         focusPane
	zoomed        bool
	selectedDay   time.Time
	selectedEvent int
	agendaIndex   int

	gotoInput      textinput.Model
	quickInput     textinput.Model
	searchInput    textinput.Model
	createCalInput textinput.Model

	searchResults []ical.Occurrence
	searchIndex   int
	searchPast    bool
	filterIndex   int

	detailOcc      ical.Occurrence
	detailViewport viewport.Model

	eventForm     *huh.Form
	eventFormData *eventFormData
	editingEvent  *ical.Event

	deleteOcc ical.Occurrence
	undoStack []undoEntry

	spinner    spinner.Model
	syncing    bool
	lastSynced time.Time

	toast    string
	toastErr bool
	toastSeq int

	monthCache    map[string][]ical.Occurrence
	weekCache     map[string][]ical.Occurrence
	agendaEntries []agendaEntry
	upcomingFill  []agendaEntry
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
	syncFunc := opts.SyncFunc
	if syncFunc == nil {
		cmd := append([]string(nil), cfg.Sync.Command...)
		syncFunc = func(ctx context.Context) store.SyncResult {
			return store.RunSync(ctx, cmd)
		}
	}
	trashDir := opts.TrashDir
	if trashDir == "" {
		trashDir, err = config.DefaultTrashDir()
		if err != nil {
			return Model{}, fmt.Errorf("resolve trash dir: %w", err)
		}
	}

	th := theme.New(cfg.Theme)

	gotoTI := textinput.New()
	gotoTI.Prompt = ""
	gotoTI.Placeholder = "2026-12-25 / W14 / +7d"
	gotoTI.CharLimit = 32
	gotoTI.SetWidth(24)

	quickTI := textinput.New()
	quickTI.Prompt = ""
	quickTI.Placeholder = "14:00-15:00 Dentist @Personal"
	quickTI.CharLimit = 120
	quickTI.SetWidth(34)

	searchTI := textinput.New()
	searchTI.Prompt = ""
	searchTI.Placeholder = "Type to filter by title, location, or notes..."
	searchTI.CharLimit = 80
	searchTI.SetWidth(46)

	createCalTI := textinput.New()
	createCalTI.Prompt = ""
	createCalTI.Placeholder = store.DefaultLocalCalendarName
	createCalTI.CharLimit = 48
	createCalTI.SetWidth(32)

	sp := spinner.New(
		spinner.WithSpinner(spinner.MiniDot),
		spinner.WithStyle(lipgloss.NewStyle().Foreground(lipgloss.Color(th.Palette.BorderFocus))),
	)

	m := Model{
		cfg:            cfg,
		theme:          th,
		formatter:      formatter,
		store:          st,
		loc:            loc,
		nowFunc:        nowFunc,
		reloadFunc:     reloadFunc,
		syncFunc:       syncFunc,
		watchCh:        opts.WatchCh,
		trashDir:       trashDir,
		width:          defaultWidth,
		height:         defaultHeight,
		mode:           modeNormal,
		view:           parseDefaultView(cfg.DefaultView),
		focus:          paneMonth,
		selectedDay:    datefmt.DateOnly(nowFunc()),
		gotoInput:      gotoTI,
		quickInput:     quickTI,
		searchInput:    searchTI,
		createCalInput: createCalTI,
		spinner:        sp,
		monthCache:     make(map[string][]ical.Occurrence),
		weekCache:      make(map[string][]ical.Occurrence),
	}
	m.refreshCaches()
	return m, nil
}

// Init starts background ticks and optional filesystem watch notifications.
func (m Model) Init() tea.Cmd {
	cmds := []tea.Cmd{scheduleMinuteTick()}
	if m.watchCh != nil {
		cmds = append(cmds, waitForWatchEvent(m.watchCh))
	}
	return tea.Batch(cmds...)
}

// Update handles Bubble Tea v2 messages and delegates cleanly by UI mode.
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

	case spinner.TickMsg:
		if !m.syncing {
			return m, nil
		}
		var cmd tea.Cmd
		m.spinner, cmd = m.spinner.Update(msg)
		return m, cmd

	case syncDoneMsg:
		return m.handleSyncDone(msg)

	case watchReloadMsg:
		return m.handleWatchReload()

	case tea.KeyPressMsg:
		return m.handleKey(msg)
	}

	return m.updateActiveWidget(msg)
}

// View returns the declarative Bubble Tea v2 terminal view.
func (m Model) View() tea.View {
	content := m.renderLayout()
	v := tea.NewView(content)
	v.AltScreen = true
	v.WindowTitle = "moondial"
	return v
}

func (m Model) updateActiveWidget(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch m.mode {
	case modeGoto:
		var cmd tea.Cmd
		m.gotoInput, cmd = m.gotoInput.Update(msg)
		return m, cmd
	case modeQuickAdd:
		var cmd tea.Cmd
		m.quickInput, cmd = m.quickInput.Update(msg)
		return m, cmd
	case modeSearch:
		var cmd tea.Cmd
		m.searchInput, cmd = m.searchInput.Update(msg)
		return m, cmd
	case modeCreateCalendar:
		var cmd tea.Cmd
		m.createCalInput, cmd = m.createCalInput.Update(msg)
		return m, cmd
	case modeForm:
		return m.updateForm(msg)
	case modeDetail:
		var cmd tea.Cmd
		m.detailViewport, cmd = m.detailViewport.Update(msg)
		return m, cmd
	default:
		return m, nil
	}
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
	case modeQuickAdd:
		return m.handleQuickAddKey(msg)
	case modeSearch:
		return m.handleSearchKey(msg)
	case modeFilter:
		return m.handleFilterKey(msg)
	case modeDetail:
		return m.handleDetailKey(msg)
	case modeForm:
		return m.handleFormKey(msg)
	case modeConfirmDelete:
		return m.handleConfirmDeleteKey(msg)
	case modeCreateCalendar:
		return m.handleCreateCalendarKey(msg)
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
			return m, m.setToast(err.Error(), true)
		}
		m.selectDay(target)
		m.mode = modeNormal
		m.gotoInput.Blur()
		return m, m.setToast("Jumped to "+m.formatter.LongDate(target), false)
	}

	var cmd tea.Cmd
	m.gotoInput, cmd = m.gotoInput.Update(msg)
	return m, cmd
}

func (m Model) handleQuickAddKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc":
		m.mode = modeNormal
		m.quickInput.Blur()
		return m, nil

	case "enter":
		targetDay := m.activeEventDay()
		res, err := ParseQuickAdd(m.quickInput.Value(), targetDay, m.cfg.DefaultCalendar, m.calendars())
		if err != nil {
			return m, m.setToast(err.Error(), true)
		}
		saved, err := m.store.CreateEvent(res.Calendar.ID, res.Event, m.now())
		if err != nil {
			return m, m.setToast("Save failed: "+err.Error(), true)
		}
		m.undoStack = append(m.undoStack, undoEntry{kind: undoCreate, created: saved})
		m.mode = modeNormal
		m.quickInput.Blur()
		m.refreshCaches()
		return m, m.setToast(fmt.Sprintf("✓ Created in [%s]", res.Calendar.Name), false)
	}

	var cmd tea.Cmd
	m.quickInput, cmd = m.quickInput.Update(msg)
	return m, cmd
}

func (m Model) handleSearchKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc":
		m.mode = modeNormal
		m.searchInput.Blur()
		return m, nil

	case "tab":
		m.searchPast = !m.searchPast
		m.refreshSearchResults()
		return m, nil

	case "up", "ctrl+p":
		if m.searchIndex > 0 {
			m.searchIndex--
		}
		return m, nil

	case "down", "ctrl+n":
		if m.searchIndex < len(m.searchResults)-1 {
			m.searchIndex++
		}
		return m, nil

	case "enter":
		if len(m.searchResults) == 0 {
			m.mode = modeNormal
			m.searchInput.Blur()
			return m, nil
		}
		picked := m.searchResults[m.searchIndex]
		m.mode = modeNormal
		m.searchInput.Blur()
		m.selectDay(picked.Start)
		m.selectMatchingOccurrence(picked.UID)
		return m, m.setToast("Jumped to "+picked.Summary, false)
	}

	prev := m.searchInput.Value()
	var cmd tea.Cmd
	m.searchInput, cmd = m.searchInput.Update(msg)
	if m.searchInput.Value() != prev {
		m.refreshSearchResults()
	}
	return m, cmd
}

func (m Model) handleFilterKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	cals := m.calendars()
	switch msg.String() {
	case "esc", "c", "q":
		m.mode = modeNormal
		return m, nil

	case "k", "up":
		if m.filterIndex > 0 {
			m.filterIndex--
		}
		return m, nil

	case "j", "down":
		if m.filterIndex < len(cals)-1 {
			m.filterIndex++
		}
		return m, nil

	case "space", "enter":
		if len(cals) > 0 && m.filterIndex < len(cals) {
			m.store.ToggleHidden(cals[m.filterIndex].ID)
			m.refreshCaches()
			m.clampSelections()
		}
		return m, nil
	}
	return m, nil
}

func (m Model) handleDetailKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc", "q", "enter":
		m.mode = modeNormal
		return m, nil
	case "e":
		return m.openEditEventForm(m.detailOcc)
	case "d":
		return m.requestDelete(m.detailOcc)
	case "j", "down":
		m.detailViewport.ScrollDown(1)
		return m, nil
	case "k", "up":
		m.detailViewport.ScrollUp(1)
		return m, nil
	case "pgdown", "space":
		m.detailViewport.PageDown()
		return m, nil
	case "pgup":
		m.detailViewport.PageUp()
		return m, nil
	}
	return m, nil
}

func (m Model) handleFormKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc":
		label := "Cancelled new event"
		if m.editingEvent != nil {
			label = "Cancelled edit"
		}
		m.clearFormState()
		return m, m.setToast(label, false)

	case "ctrl+s":
		if m.eventFormData == nil {
			return m, nil
		}
		if _, err := buildEventFromForm(m.eventFormData, m.now(), m.formatter); err != nil {
			return m, m.setToast(err.Error(), true)
		}
		return m.commitForm()
	}
	return m.updateForm(msg)
}

func (m Model) updateForm(msg tea.Msg) (tea.Model, tea.Cmd) {
	if m.eventForm == nil {
		m.mode = modeNormal
		return m, nil
	}

	next, cmd := m.eventForm.Update(msg)
	if f, ok := next.(*huh.Form); ok {
		m.eventForm = f
	}

	switch m.eventForm.State {
	case huh.StateAborted:
		label := "Cancelled new event"
		if m.editingEvent != nil {
			label = "Cancelled edit"
		}
		m.clearFormState()
		return m, m.setToast(label, false)

	case huh.StateCompleted:
		return m.commitForm()
	}

	return m, cmd
}

func (m Model) commitForm() (tea.Model, tea.Cmd) {
	data := m.eventFormData
	editing := m.editingEvent
	m.clearFormState()

	ev, err := buildEventFromForm(data, m.now(), m.formatter)
	if err != nil {
		return m, m.setToast(err.Error(), true)
	}

	if editing != nil {
		updated, rec, err := m.store.UpdateEvent(*editing, ev, m.now())
		if err != nil {
			return m, m.setToast("Update failed: "+err.Error(), true)
		}
		m.undoStack = append(m.undoStack, undoEntry{kind: undoEdit, edit: rec})
		m.selectDay(updated.Start)
		m.selectMatchingOccurrence(updated.UID)
		return m, m.setToast(fmt.Sprintf("✓ Updated %q", updated.Summary), false)
	}

	saved, err := m.store.CreateEvent(data.CalendarID, ev, m.now())
	if err != nil {
		return m, m.setToast("Save failed: "+err.Error(), true)
	}
	m.undoStack = append(m.undoStack, undoEntry{kind: undoCreate, created: saved})
	m.selectDay(saved.Start)
	m.selectMatchingOccurrence(saved.UID)

	calName := data.CalendarID
	if cal, ok := m.store.CalendarByID(data.CalendarID); ok {
		calName = cal.Name
	}
	return m, m.setToast(fmt.Sprintf("✓ Created in [%s]", calName), false)
}

func (m *Model) clearFormState() {
	m.mode = modeNormal
	m.eventForm = nil
	m.eventFormData = nil
	m.editingEvent = nil
}

func (m Model) handleConfirmDeleteKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "n", "esc", "q":
		m.mode = modeNormal
		return m, nil

	case "y", "enter":
		occ := m.deleteOcc
		m.mode = modeNormal
		if occ.Event == nil {
			return m, m.setToast("Cannot delete: missing source event", true)
		}
		rec, err := m.store.DeleteEvent(*occ.Event, m.trashDir)
		if err != nil {
			return m, m.setToast("Delete failed: "+err.Error(), true)
		}
		m.undoStack = append(m.undoStack, undoEntry{kind: undoDelete, trash: rec})
		m.refreshCaches()
		m.clampSelections()
		return m, m.setToast(fmt.Sprintf("Deleted %q (press u to undo)", rec.Summary), false)
	}
	return m, nil
}

func (m Model) handleNormalKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	key := msg.String()

	switch key {
	case "q":
		return m, tea.Quit

	case "?":
		m.mode = modeHelp
		return m, nil

	case "1":
		m.view = viewMonth
		m.zoomed = false
		m.clampSelections()
		return m, nil

	case "2":
		m.view = viewWeek
		m.zoomed = false
		m.clampSelections()
		return m, nil

	case "3":
		m.view = viewAgenda
		m.zoomed = false
		m.clampSelections()
		return m, nil

	case "z":
		if m.view == viewMonth {
			m.zoomed = !m.zoomed
		}
		return m, nil

	case "esc":
		if m.zoomed {
			m.zoomed = false
		}
		return m, nil

	case "tab":
		if m.view == viewMonth {
			if m.focus == paneMonth {
				m.focus = paneDay
			} else {
				m.focus = paneMonth
			}
			m.clampSelections()
		}
		return m, nil

	case "enter":
		occ, ok := m.currentOccurrence()
		if !ok {
			return m, nil
		}
		m.openDetailModal(occ)
		return m, nil

	case "a":
		if len(m.writableCalendars()) == 0 && strings.TrimSpace(m.cfg.CalendarsDir) != "" {
			return m.openCreateCalendarModal()
		}
		return m.openNewEventForm()

	case "A":
		if len(m.writableCalendars()) == 0 && strings.TrimSpace(m.cfg.CalendarsDir) != "" {
			return m.openCreateCalendarModal()
		}
		if len(m.writableCalendars()) == 0 {
			return m, m.setToast("No writable calendar configured", true)
		}
		m.mode = modeQuickAdd
		m.quickInput.Reset()
		return m, m.quickInput.Focus()

	case "e":
		occ, ok := m.currentOccurrence()
		if !ok {
			return m, nil
		}
		return m.openEditEventForm(occ)

	case "d":
		occ, ok := m.currentOccurrence()
		if !ok {
			return m, nil
		}
		return m.requestDelete(occ)

	case "u":
		return m.undoLastAction()

	case "/":
		m.mode = modeSearch
		m.searchPast = false
		m.searchInput.Reset()
		m.refreshSearchResults()
		return m, m.searchInput.Focus()

	case "c":
		m.mode = modeFilter
		if m.filterIndex >= len(m.calendars()) {
			m.filterIndex = 0
		}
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
		m.refreshCaches()
		return m, m.setToast("Date format: "+m.formatter.PresetLabel(), false)

	case "r":
		return m.triggerManualReload()

	case "S":
		return m.triggerSync()

	case "H", "[":
		if m.view == viewMonth {
			m.selectDay(m.selectedDay.AddDate(0, -1, 0))
		} else {
			m.selectDay(m.selectedDay.AddDate(0, 0, -7))
		}
		return m, nil

	case "L", "]":
		if m.view == viewMonth {
			m.selectDay(m.selectedDay.AddDate(0, 1, 0))
		} else {
			m.selectDay(m.selectedDay.AddDate(0, 0, 7))
		}
		return m, nil
	}

	m.handleDirectionalNav(key)
	return m, nil
}

func (m *Model) handleDirectionalNav(key string) {
	switch m.view {
	case viewWeek:
		m.handleDayNav(key)
	case viewAgenda:
		m.handleAgendaNav(key)
	default:
		if m.focus == paneMonth {
			m.handleMonthNav(key)
		} else {
			m.handleDayNav(key)
		}
	}
}

func (m Model) openCreateCalendarModal() (tea.Model, tea.Cmd) {
	if strings.TrimSpace(m.cfg.CalendarsDir) == "" {
		return m, m.setToast("No calendars_dir configured", true)
	}
	m.createCalInput.SetValue(store.DefaultLocalCalendarName)
	m.createCalInput.CursorEnd()
	m.mode = modeCreateCalendar
	return m, m.createCalInput.Focus()
}

func (m Model) handleCreateCalendarKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc":
		m.mode = modeNormal
		m.createCalInput.Blur()
		return m, nil

	case "enter":
		name, _, err := store.CreateLocalCalendar(m.cfg.CalendarsDir, m.createCalInput.Value())
		if err != nil {
			return m, m.setToast(err.Error(), true)
		}
		st, err := m.reloadFunc()
		if err != nil {
			m.mode = modeNormal
			m.createCalInput.Blur()
			return m, m.setToast("Created calendar, but reload failed: "+err.Error(), true)
		}

		m.applyReloadedStore(st)
		m.mode = modeNormal
		m.createCalInput.Blur()
		return m, m.setToast(fmt.Sprintf("✓ Created local calendar %q", name), false)
	}

	var cmd tea.Cmd
	m.createCalInput, cmd = m.createCalInput.Update(msg)
	return m, cmd
}

func (m Model) openNewEventForm() (tea.Model, tea.Cmd) {
	writable := m.writableCalendars()
	if len(writable) == 0 {
		return m, m.setToast("No writable calendar configured", true)
	}

	form, data := newEventForm(
		m.activeEventDay(),
		m.now(),
		m.formatter,
		writable,
		m.cfg.DefaultCalendar,
		m.theme,
		m.width,
	)
	m.eventForm = form
	m.eventFormData = data
	m.editingEvent = nil
	m.mode = modeForm
	return m, form.Init()
}

func (m Model) openEditEventForm(occ ical.Occurrence) (tea.Model, tea.Cmd) {
	if err := m.canModifyOccurrence(occ); err != nil {
		return m, m.setToast(err.Error(), true)
	}
	evCopy := *occ.Event
	form, data := newEditEventForm(evCopy, m.now(), m.formatter, m.theme, m.width)
	m.eventForm = form
	m.eventFormData = data
	m.editingEvent = &evCopy
	m.mode = modeForm
	return m, form.Init()
}

func (m Model) requestDelete(occ ical.Occurrence) (tea.Model, tea.Cmd) {
	if err := m.canModifyOccurrence(occ); err != nil {
		return m, m.setToast(err.Error(), true)
	}
	m.deleteOcc = occ
	m.mode = modeConfirmDelete
	return m, nil
}

func (m Model) canModifyOccurrence(occ ical.Occurrence) error {
	if occ.Event == nil || occ.Event.FilePath == "" {
		return errors.New("event has no local .ics file")
	}
	if occ.Protected {
		return errors.New("protected external event cannot be modified")
	}
	if m.store == nil {
		return errors.New("calendar store unavailable")
	}
	cal, ok := m.store.CalendarByID(occ.CalendarID)
	if !ok {
		return fmt.Errorf("calendar %q not found", occ.CalendarID)
	}
	if cal.ReadOnly {
		return fmt.Errorf("calendar %q is read-only", cal.Name)
	}
	return nil
}

func (m Model) undoLastAction() (tea.Model, tea.Cmd) {
	if len(m.undoStack) == 0 {
		return m, m.setToast("Nothing to undo", false)
	}

	lastIdx := len(m.undoStack) - 1
	entry := m.undoStack[lastIdx]

	var toastMsg string
	switch entry.kind {
	case undoCreate:
		if _, err := m.store.DeleteEvent(entry.created, m.trashDir); err != nil {
			return m, m.setToast("Undo create failed: "+err.Error(), true)
		}
		toastMsg = fmt.Sprintf("Undid create: %q", entry.created.Summary)

	case undoDelete:
		if err := m.store.RestoreEvent(entry.trash, m.loc); err != nil {
			return m, m.setToast("Undo delete failed: "+err.Error(), true)
		}
		toastMsg = fmt.Sprintf("✓ Restored %q", entry.trash.Summary)

	case undoEdit:
		if err := m.store.RestoreEditedEvent(entry.edit, m.loc); err != nil {
			return m, m.setToast("Undo edit failed: "+err.Error(), true)
		}
		toastMsg = fmt.Sprintf("Undid edit: %q", entry.edit.Summary)
	}

	m.undoStack = m.undoStack[:lastIdx]
	m.refreshCaches()
	m.clampSelections()
	return m, m.setToast(toastMsg, false)
}

func (m Model) triggerManualReload() (tea.Model, tea.Cmd) {
	st, err := m.reloadFunc()
	if err != nil {
		return m, m.setToast("Reload failed: "+err.Error(), true)
	}
	m.applyReloadedStore(st)
	return m, m.setToast(fmt.Sprintf("Reloaded %d events", len(st.Events)), false)
}

func (m Model) triggerSync() (tea.Model, tea.Cmd) {
	if m.syncing {
		return m, nil
	}

	if m.cfg.Sync.Interactive {
		rawCmd, err := store.BuildSyncCommand(m.cfg.Sync.Command)
		if err != nil {
			return m, m.setToast(err.Error(), true)
		}
		wrapped := newInteractiveSyncCmd(rawCmd)
		m.syncing = true
		return m, tea.Exec(wrapped, func(execErr error) tea.Msg {
			return syncDoneMsg{
				res: store.SyncResult{
					Err: store.ClassifySyncError(execErr, wrapped.CapturedStderr(), true),
				},
			}
		})
	}

	m.syncing = true
	syncFn := m.syncFunc
	syncCmd := func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), syncTimeout)
		defer cancel()
		return syncDoneMsg{res: syncFn(ctx)}
	}
	return m, tea.Batch(m.spinner.Tick, syncCmd)
}

func (m Model) handleSyncDone(msg syncDoneMsg) (tea.Model, tea.Cmd) {
	m.syncing = false
	if msg.res.Err != nil {
		return m, m.setToast(msg.res.Err.Error(), true)
	}

	m.lastSynced = m.now()
	st, err := m.reloadFunc()
	if err != nil {
		return m, m.setToast("Synced, but reload failed: "+err.Error(), true)
	}
	m.applyReloadedStore(st)
	return m, m.setToast(fmt.Sprintf("✓ Synced (%d events)", len(st.Events)), false)
}

func (m Model) handleWatchReload() (tea.Model, tea.Cmd) {
	if st, err := m.reloadFunc(); err == nil {
		m.applyReloadedStore(st)
	}
	if m.watchCh != nil {
		return m, waitForWatchEvent(m.watchCh)
	}
	return m, nil
}

// applyReloadedStore preserves user-toggled Hidden states across reloads.
func (m *Model) applyReloadedStore(st *store.Store) {
	hidden := make(map[string]bool)
	if m.store != nil {
		for _, cal := range m.store.Calendars {
			if cal.Hidden {
				hidden[cal.ID] = true
			}
		}
	}
	for i := range st.Calendars {
		if hidden[st.Calendars[i].ID] {
			st.Calendars[i].Hidden = true
		}
	}
	m.store = st
	m.refreshCaches()
	m.clampSelections()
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
		if maxIdx := len(m.activeDayListOccurrences()) - 1; m.selectedEvent < maxIdx {
			m.selectedEvent++
		}
	case "h", "left":
		m.selectDay(m.selectedDay.AddDate(0, 0, -1))
	case "l", "right":
		m.selectDay(m.selectedDay.AddDate(0, 0, 1))
	}
}

func (m *Model) handleAgendaNav(key string) {
	switch key {
	case "k", "up":
		if m.agendaIndex > 0 {
			m.agendaIndex--
		}
	case "j", "down":
		if maxIdx := len(m.agendaEntries) - 1; m.agendaIndex < maxIdx {
			m.agendaIndex++
		}
	case "h", "left":
		m.selectDay(m.selectedDay.AddDate(0, 0, -1))
	case "l", "right":
		m.selectDay(m.selectedDay.AddDate(0, 0, 1))
	}
}

func (m *Model) selectDay(target time.Time) {
	m.selectedDay = datefmt.DateOnly(target.In(m.loc))
	m.selectedEvent = 0
	m.agendaIndex = 0
	m.refreshCaches()
}

func (m *Model) selectMatchingOccurrence(uid string) {
	if uid == "" {
		return
	}
	for i, occ := range m.activeDayListOccurrences() {
		if occ.UID == uid {
			m.selectedEvent = i
			break
		}
	}
	for i, entry := range m.agendaEntries {
		if entry.occ.UID == uid {
			m.agendaIndex = i
			break
		}
	}
}

func (m *Model) clampSelections() {
	dayCount := len(m.activeDayListOccurrences())
	if dayCount == 0 {
		m.selectedEvent = 0
	} else if m.selectedEvent >= dayCount {
		m.selectedEvent = dayCount - 1
	}

	agendaCount := len(m.agendaEntries)
	if agendaCount == 0 {
		m.agendaIndex = 0
	} else if m.agendaIndex >= agendaCount {
		m.agendaIndex = agendaCount - 1
	}
}

func (m *Model) refreshCaches() {
	m.monthCache = make(map[string][]ical.Occurrence)
	m.weekCache = make(map[string][]ical.Occurrence)
	m.agendaEntries = nil
	m.upcomingFill = nil

	if m.store == nil {
		return
	}

	firstOfMonth := time.Date(m.selectedDay.Year(), m.selectedDay.Month(), 1, 0, 0, 0, 0, m.loc)
	gridStart := m.formatter.StartOfWeek(firstOfMonth)
	gridEnd := gridStart.AddDate(0, 0, 42)
	monthOccs := m.store.OccurrencesInRange(gridStart, gridEnd, m.loc, false)
	for offset := range 42 {
		day := gridStart.AddDate(0, 0, offset)
		dayOccs := ical.ForDay(monthOccs, day)
		if len(dayOccs) > 0 {
			m.monthCache[dayKey(day)] = dayOccs
		}
	}

	weekStart := m.formatter.StartOfWeek(m.selectedDay)
	weekEnd := weekStart.AddDate(0, 0, 7)
	weekOccs := m.store.OccurrencesInRange(weekStart, weekEnd, m.loc, false)
	for offset := range 7 {
		day := weekStart.AddDate(0, 0, offset)
		dayOccs := ical.ForDay(weekOccs, day)
		if len(dayOccs) > 0 {
			m.weekCache[dayKey(day)] = dayOccs
		}
	}

	agendaStart := datefmt.DateOnly(m.selectedDay)
	agendaEnd := agendaStart.AddDate(0, 0, agendaDaysWindow)
	agendaOccs := m.store.OccurrencesInRange(agendaStart, agendaEnd, m.loc, false)
	for offset := range agendaDaysWindow {
		day := agendaStart.AddDate(0, 0, offset)
		for _, occ := range ical.ForDay(agendaOccs, day) {
			m.agendaEntries = append(m.agendaEntries, agendaEntry{
				day: day,
				occ: occ,
			})
		}
	}

	m.refreshUpcomingFill()
}

func (m *Model) refreshUpcomingFill() {
	today := datefmt.DateOnly(m.now())
	if m.selectedDay.Before(today) {
		return
	}

	dayOccs := m.monthCache[dayKey(m.selectedDay)]
	needed := minDayPaneUpcomingItems - len(dayOccs)
	if needed <= 0 {
		return
	}

	shownMultiDay := make(map[string]struct{}, len(dayOccs))
	for _, occ := range dayOccs {
		if occ.DayTotal > 1 && occ.UID != "" {
			shownMultiDay[occ.CalendarID+":"+occ.UID] = struct{}{}
		}
	}

	lookStart := m.selectedDay.AddDate(0, 0, 1)
	lookEnd := lookStart.AddDate(0, 0, dayPaneUpcomingLookaheadDays)
	futureOccs := m.store.OccurrencesInRange(lookStart, lookEnd, m.loc, false)

	for offset := range dayPaneUpcomingLookaheadDays {
		if len(m.upcomingFill) >= needed {
			break
		}
		day := lookStart.AddDate(0, 0, offset)
		for _, occ := range ical.ForDay(futureOccs, day) {
			if occ.DayIndex > 1 && occ.UID != "" {
				if _, alreadyShown := shownMultiDay[occ.CalendarID+":"+occ.UID]; alreadyShown {
					continue
				}
			}
			m.upcomingFill = append(m.upcomingFill, agendaEntry{
				day: day,
				occ: occ,
			})
			if occ.DayTotal > 1 && occ.UID != "" {
				shownMultiDay[occ.CalendarID+":"+occ.UID] = struct{}{}
			}
			if len(m.upcomingFill) >= needed {
				break
			}
		}
	}
}

func (m Model) selectedDayOccurrences() []ical.Occurrence {
	key := dayKey(m.selectedDay)
	if m.view == viewWeek {
		return m.weekCache[key]
	}
	return m.monthCache[key]
}

// activeDayListOccurrences returns the occurrences selectable in the active
// day list: in Month view on today/future dates, this includes any upcoming
// fill items rendered below the selected day's events.
func (m Model) activeDayListOccurrences() []ical.Occurrence {
	base := m.selectedDayOccurrences()
	if m.view != viewMonth || len(m.upcomingFill) == 0 {
		return base
	}
	out := make([]ical.Occurrence, 0, len(base)+len(m.upcomingFill))
	out = append(out, base...)
	for _, entry := range m.upcomingFill {
		out = append(out, entry.occ)
	}
	return out
}

func (m Model) currentOccurrence() (ical.Occurrence, bool) {
	if m.view == viewAgenda {
		if len(m.agendaEntries) == 0 {
			return ical.Occurrence{}, false
		}
		idx := m.agendaIndex
		if idx < 0 || idx >= len(m.agendaEntries) {
			idx = 0
		}
		return m.agendaEntries[idx].occ, true
	}

	occs := m.activeDayListOccurrences()
	if len(occs) == 0 {
		return ical.Occurrence{}, false
	}
	idx := m.selectedEvent
	if idx < 0 || idx >= len(occs) {
		idx = 0
	}
	return occs[idx], true
}

func (m Model) activeEventDay() time.Time {
	if m.view == viewAgenda && m.agendaIndex >= 0 && m.agendaIndex < len(m.agendaEntries) {
		return m.agendaEntries[m.agendaIndex].day
	}
	return m.selectedDay
}

func (m Model) calendars() []store.Calendar {
	if m.store == nil {
		return nil
	}
	return m.store.Calendars
}

func (m Model) writableCalendars() []store.Calendar {
	if m.store == nil {
		return nil
	}
	return m.store.WritableCalendars()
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
	m.toast = ical.SanitizeText(msg, false)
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

	switch m.mode {
	case modeHelp:
		return m.renderHelpOverlay(w, h)
	case modeDetail:
		return m.renderDetailOverlay(w, h)
	case modeForm:
		return m.renderFormOverlay(w, h)
	case modeConfirmDelete:
		return m.renderConfirmDeleteOverlay(w, h)
	case modeSearch:
		return m.renderSearchOverlay(w, h)
	case modeFilter:
		return m.renderFilterOverlay(w, h)
	case modeCreateCalendar:
		return m.renderCreateCalendarOverlay(w, h)
	}

	header := m.renderHeader(w)
	footer := m.renderFooter(w)

	headerHeight := lipgloss.Height(header)
	footerHeight := lipgloss.Height(footer)
	bodyHeight := max(h-headerHeight-footerHeight, 10)

	var body string
	switch m.view {
	case viewWeek:
		body = m.renderWeekView(w, bodyHeight)
	case viewAgenda:
		body = m.renderAgendaView(w, bodyHeight)
	default:
		body = m.renderMonthSplitBody(w, bodyHeight)
	}

	return lipgloss.JoinVertical(lipgloss.Left, header, body, footer)
}

func (m Model) renderMonthSplitBody(w, bodyHeight int) string {
	if w >= splitMinWidth && !m.zoomed {
		monthWidth := 41
		if !m.formatter.ISOWeeks {
			monthWidth = 38
		}
		dayWidth := max(w-monthWidth-1, 30)
		left := m.renderMonthPane(monthWidth, bodyHeight)
		right := m.renderDayPane(dayWidth, bodyHeight)
		return lipgloss.JoinHorizontal(lipgloss.Top, left, " ", right)
	}
	if m.focus == paneMonth {
		return m.renderMonthPane(w, bodyHeight)
	}
	return m.renderDayPane(w, bodyHeight)
}

func parseDefaultView(raw string) viewMode {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "week":
		return viewWeek
	case "list", "agenda":
		return viewAgenda
	default:
		return viewMonth
	}
}

func dayKey(t time.Time) string {
	return t.Format("2006-01-02")
}

func scheduleMinuteTick() tea.Cmd {
	return tea.Tick(time.Minute, func(t time.Time) tea.Msg {
		return tickNowMsg(t)
	})
}

func waitForWatchEvent(ch <-chan struct{}) tea.Cmd {
	return func() tea.Msg {
		if _, ok := <-ch; !ok {
			return nil
		}
		return watchReloadMsg{}
	}
}
