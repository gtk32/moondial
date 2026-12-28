package ui

type helpEntry struct {
	key  string
	desc string
}

var helpEntries = []helpEntry{
	{key: "h j k l / arrows", desc: "Navigate days (month/week) or events (day/agenda)"},
	{key: "H / L  or  [ / ]", desc: "Previous / next month (month view) or week (week/agenda)"},
	{key: "1 / 2 / 3", desc: "Switch view: Month+Day / Week / Agenda"},
	{key: "t", desc: "Jump to today"},
	{key: "g", desc: "Jump to date, ISO week (W14), or offset (+7d)"},
	{key: "Tab", desc: "Switch focus between month and day panes"},
	{key: "Enter", desc: "Open selected event details"},
	{key: "a", desc: "New event (full form)"},
	{key: "A", desc: "Quick-add event (inline: 14:00-15:00 Dentist @Personal)"},
	{key: "d", desc: "Delete selected local event (confirmation + trash)"},
	{key: "u", desc: "Undo last deletion (current session)"},
	{key: "F", desc: "Cycle date format preset (iso / eu / nl / uk / us)"},
	{key: "r", desc: "Reload calendars from disk"},
	{key: "S", desc: "Run configured sync command (e.g. vdirsyncer sync)"},
	{key: "?", desc: "Toggle this help overlay"},
	{key: "q / Ctrl+C", desc: "Quit moondial"},
}

var footerHints = []helpEntry{
	{key: "hjkl", desc: "nav"},
	{key: "1/2/3", desc: "view"},
	{key: "Enter", desc: "details"},
	{key: "a/A", desc: "new"},
	{key: "d", desc: "del"},
	{key: "g", desc: "goto"},
	{key: "F", desc: "fmt"},
	{key: "S", desc: "sync"},
	{key: "?", desc: "help"},
	{key: "q", desc: "quit"},
}
