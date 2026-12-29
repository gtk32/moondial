package ui

type helpEntry struct {
	key  string
	desc string
}

var helpEntries = []helpEntry{
	{key: "h j k l / ←↓↑→", desc: "Navigate days (month/week) or events (day/agenda)"},
	{key: "H / L  or  [ / ]", desc: "Previous / next month (month view) or week (week/agenda)"},
	{key: "1 / 2 / 3", desc: "Switch view: Overview / Week / List"},
	{key: "z", desc: "Toggle fullscreen zoom on active Overview pane"},
	{key: "t", desc: "Jump to today"},
	{key: "g", desc: "Jump to date, ISO week (W14), or offset (+7d)"},
	{key: "Tab", desc: "Switch focus between month and day panes"},
	{key: "Enter", desc: "Open selected event details"},
	{key: "a", desc: "New event (or local calendar when none exist yet)"},
	{key: "A", desc: "Quick-add event (inline: 14:00-15:00 Dentist @Personal)"},
	{key: "e", desc: "Edit selected local event (Ctrl+S saves immediately)"},
	{key: "d", desc: "Delete selected local event (confirmation + trash)"},
	{key: "u", desc: "Undo last create, edit, or delete (Vim-style)"},
	{key: "/", desc: "Live search across title, location, and notes"},
	{key: "c", desc: "Toggle calendar visibility filter"},
	{key: "F", desc: "Cycle date format preset (iso / eu / nl / uk / us)"},
	{key: "r", desc: "Reload calendars from disk"},
	{key: "S", desc: "Run configured sync command (e.g. vdirsyncer sync)"},
	{key: "?", desc: "Toggle this help overlay"},
	{key: "q / Ctrl+C", desc: "Quit moondial"},
}

var footerHints = []helpEntry{
	{key: "hjkl/←↓↑→", desc: "nav"},
	{key: "1/2/3", desc: "view"},
	{key: "z", desc: "zoom"},
	{key: "a/A", desc: "new"},
	{key: "e", desc: "edit"},
	{key: "d", desc: "del"},
	{key: "/", desc: "search"},
	{key: "c", desc: "cal"},
	{key: "F", desc: "date fmt"},
	{key: "S", desc: "sync"},
	{key: "?", desc: "help"},
	{key: "q", desc: "quit"},
}
