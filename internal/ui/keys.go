package ui

type helpEntry struct {
	key  string
	desc string
}

var helpEntries = []helpEntry{
	{key: "h j k l / arrows", desc: "Navigate days (month grid) or events (day pane)"},
	{key: "H / L  or  [ / ]", desc: "Previous / next month"},
	{key: "t", desc: "Jump to today"},
	{key: "g", desc: "Jump to date, ISO week (W14), or offset (+7d)"},
	{key: "Tab", desc: "Switch focus between month and day panes"},
	{key: "F", desc: "Cycle date format preset (iso / eu / nl / uk / us)"},
	{key: "r", desc: "Reload calendars from disk"},
	{key: "?", desc: "Toggle this help overlay"},
	{key: "q / Ctrl+C", desc: "Quit moondial"},
}

var footerHints = []helpEntry{
	{key: "hjkl", desc: "nav"},
	{key: "H/L", desc: "month"},
	{key: "t", desc: "today"},
	{key: "g", desc: "goto"},
	{key: "Tab", desc: "pane"},
	{key: "F", desc: "fmt"},
	{key: "r", desc: "reload"},
	{key: "?", desc: "help"},
	{key: "q", desc: "quit"},
}
