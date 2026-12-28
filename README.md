# 󰃭 moondial

A fast, keyboard-driven terminal calendar written in **Go** with the **Charm v2** stack (`bubbletea/v2`, `lipgloss/v2`, `bubbles/v2`, `huh/v2`). Built to integrate cleanly with **`vdirsyncer`** (local vdir directories of `.ics` files) following KISS and Unix/Linux principles.

---

## Features

- **Fast & keyboard-driven:** Single static Go binary, Vim keybindings (`hjkl` + arrows), instant startup with an optional `mtime`/size index cache (`$XDG_CACHE_HOME/moondial/index.gob`).
- **Three views (`1` / `2` / `3`):**
  - **Overview (`1`):** Split-view with ISO week numbers, color-coded calendar dots, Today/Selected badges, `ALL DAY` pills, `NOW` timeline, automatic next-3 upcoming fill on today/future dates, and `z` to zoom the active pane fullscreen.
  - **Week view (`2`):** 7-day column view respecting `week_start`, aligned `ALL DAY` strip, and overlap badges.
  - **List view (`3`):** 30-day chronological upcoming schedule grouped by date headers.
- **Two-way `vdirsyncer` workflow:**
  - Reads local `.ics` vdir directories (with auto-discovery + `displayname`/`color` metadata), handles all-day/multi-day events, IANA & Windows timezones, DST, `RRULE`, `EXDATE`, `RECURRENCE-ID` overrides, and `VALARM` reminders.
  - Creates (`a` full `huh/v2` form with searchable emoji picker, reminders & `Ctrl+S` instant save, or `A` inline quick-add with `:shortcode:` support) and edits (`e`) events via strict RFC 5545 atomic `0600` writes.
  - Optional lightweight desktop reminders via `moondial --notify` (`notify-send`) for `systemd --user` timers.
  - Protects `read_only` calendars and external invites (`ATTENDEE`/`ORGANIZER`) from accidental edits/deletes.
  - Safe delete (`d`) moves files into local trash (`$XDG_DATA_HOME/moondial/trash/`) with Vim-style session undo (`u`) for create, edit, and delete.
  - Live auto-reload via `fsnotify` and async sync trigger (`S`) with spinner.
- **International date presets (`F`):** Switch live between `iso`, `eu`, `nl`, `uk`, and `us` formats while keeping the UI cleanly in English.
- **Power features:** Overlap detection (`󰀦 overlap`), jump-to-date/week (`g`), live search (`/`), calendar visibility filter (`c`), and **Moonfly Neon** / **Moonfly Classic** themes (transparent-background friendly, Nerd Fonts + emoji ready).

---

## Installation

### Build from source (Go 1.24+)

```bash
go build -o ~/.local/bin/moondial ./cmd/moondial
```

Run directly:

```bash
moondial
# or with an explicit config file:
moondial --config /path/to/config.toml
```

---

## Configuration (`~/.config/moondial/config.toml`)

`moondial` works out of the box if your `vdirsyncer` calendars live under `~/.local/share/calendars/`. To customize presets, theme, icons, colors, or read-only holiday calendars, copy [config-example.toml](config-example.toml) to `~/.config/moondial/config.toml` or create one from scratch:

```toml
date_format = "nl"              # "iso" | "eu" | "nl" | "uk" | "us"
time_format = "24h"             # "24h" | "12h" (optional; overrides preset)
week_start = "monday"           # "monday" | "sunday" (optional; overrides preset)
iso_weeks = true
default_view = "month"          # "month" | "week" | "agenda"
calendars_dir = "~/.local/share/calendars"
default_calendar = "personal"

[theme]
preset = "moonfly-neon"         # "moonfly-neon" | "moonfly-classic"
transparent_bg = true
gradient_header = true
accent = "#ff5189"
secondary = "#ae81ff"

[sync]
command = ["vdirsyncer", "sync"]
auto_reload = true
interactive = false             # set true if vdirsyncer prompts for a password on TTY

[[calendars]]
id = "personal"
name = "Personal"
icon = "󰋜"
path = "~/.local/share/calendars/personal"
color = "#ff5189"
read_only = false

[[calendars]]
id = "work"
name = "Work"
icon = "󰃖"
path = "~/.local/share/calendars/work"
color = "#79dac8"
read_only = false

[[calendars]]
id = "holidays"
name = "Holidays"
icon = "󰃰"
path = "~/.local/share/calendars/holidays"
color = "#e3c78a"
read_only = true
```

---

## Keybindings

| Key | Action |
|---|---|
| `h` `j` `k` `l` / `←` `↓` `↑` `→` | Navigate days (month/week) or events (day/agenda) |
| `H` / `L` or `[` / `]` | Previous / next month (month view) or week (week/agenda) |
| `1` / `2` / `3` | Switch view: Overview / Week / List |
| `z` | Toggle fullscreen zoom on active Overview pane |
| `Tab` | Switch focus between month and day panes |
| `t` | Jump to today |
| `g` | Jump to date, ISO week (`W14`), or offset (`+7d`) |
| `Enter` | Open selected event details |
| `a` | New event (`huh/v2` form; `Ctrl+S` saves immediately) |
| `A` | Quick-add event (`14:00-15:00 :coffee: Catch-up @Personal`) |
| `e` | Edit selected local event (`Ctrl+S` saves immediately) |
| `d` | Safe delete selected local event (moves to local trash) |
| `u` | Undo last create, edit, or delete (Vim-style) |
| `/` | Live search across title, location, and notes |
| `c` | Toggle calendar visibility filter |
| `F` | Cycle date-format preset (`iso` / `eu` / `nl` / `uk` / `us`) |
| `r` | Reload calendars from disk |
| `S` | Run configured sync command (e.g. `vdirsyncer sync`) |
| `?` | Toggle help overlay |
| `q` / `Ctrl+C` | Quit |

---

## Optional Desktop Reminders (`systemd --user` timer)

Events with a **Reminder** write standard RFC 5545 `VALARM` triggers (so Thunderbird and mobile clients receive them automatically via `vdirsyncer`). For native Linux desktop popups via `notify-send` with zero background daemon overhead, add a 1-minute user timer:

```ini
# ~/.config/systemd/user/moondial-notify.service
[Unit]
Description=Check due moondial calendar reminders

[Service]
Type=oneshot
ExecStart=%h/.local/bin/moondial --notify
```

```ini
# ~/.config/systemd/user/moondial-notify.timer
[Unit]
Description=Run moondial reminder check every minute

[Timer]
OnBootSec=1m
OnUnitActiveSec=1m

[Install]
WantedBy=timers.target
```

Enable with `systemctl --user enable --now moondial-notify.timer`.

---

## Development & Verification

```bash
go test -race ./...
golangci-lint run
govulncheck ./...
```

See [AGENTS.md](AGENTS.md) and [docs/SPEC.md](docs/SPEC.md) for architecture and contribution guidelines.
