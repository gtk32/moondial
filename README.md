# Moondial

A fast, keyboard-driven terminal calendar written in Go with the [Charm v2](https://charm.land/) stack. Built to integrate cleanly with `vdirsyncer`.

![Moondial](assets/moondial-sample.png)

---

## Features

- It's fast (`< 50 ms` warm startup time) 🚀
- Keyboard-driven workflow (with sensible defaults)
- Minimal (one single static Go binary)
- Live search events 🔍
- Emoji support 😄
- Works on both **Linux** 🐧 and **MacOS** 🍎

## Dependencies

**Required:**

- `Go 1.27.5+` *(building from source)*
- A Truecolor (24-bit) terminal such as `kitty`, `alacritty`, `ghostty`, etc.
- A [Nerd Font](https://www.nerdfonts.com/).
- `tzdata` — system timezone data, shipped on Linux and MacOS.

**Optional:**

- `vdirsyncer` — required for CalDAV synchronization
- `libnotify` (`notify-send`) — only required for desktop notifications

## Building

Clone the repository and build:

```bash
git clone https://github.com/gtk32/moondial.git && cd moondial
go build -o ~/.local/bin/moondial ./cmd/moondial
```

Run:

```bash
moondial
# or with an explicit config file:
moondial --config /path/to/config.toml
```

## Usage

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
| `a` | Create new event (or local calendar when none exist yet) |
| `A` | Quick-add event (`14:00-15:00 :coffee: Catch-up @Personal`) |
| `Ctrl+S` | Quick-save event (inside form) |
| `e` | Edit selected local event (`Ctrl+S` saves immediately) |
| `d` | Delete selected local event (moves to local trash) |
| `u` | Undo last action |
| `/` | Live search (`Tab` toggles upcoming / past) |
| `c` | Toggle calendar visibility filter |
| `F` | Cycle date-format preset (`iso` / `eu` / `nl` / `uk` / `us`) |
| `r` | Reload calendars from disk |
| `S` | Run configured sync command (e.g. `vdirsyncer sync`) |
| `?` | Toggle help overlay |
| `q` / `Ctrl+C` | Quit |

## Configuration

**Moondial** works out of the box. When no calendars exist yet, press `a` to create your first local calendar (default: `personal`). To customize presets, theme, icons, colors, or read-only holiday calendars, copy [config-example.toml](config-example.toml) to `~/.config/moondial/config.toml` and adjust according to your needs.
```bash
mkdir -p ~/.config/moondial && \
  curl -fsSL https://raw.githubusercontent.com/gtk32/moondial/refs/heads/main/config-example.toml \
    -o ~/.config/moondial/config.toml
```

### Syncing with `vdirsyncer`

**Moondial** intentionally leaves remote CalDAV/HTTP synchronization to **`vdirsyncer`**.

1. [Install](https://vdirsyncer.pimutils.org/en/stable/installation.html) `vdirsyncer` via your package manager.
2. Create `~/.config/vdirsyncer/config` pointing your local storage to `~/.local/share/calendars/`:

```ini
[general]
status_path = "~/.local/share/vdirsyncer/status/"

[pair caldav]
a = "local"
b = "remote"
# Sync all collections, or pin specific ones (e.g. ["home"]) to exclude unused calendars/tasks:
collections = ["from a", "from b"]
metadata = ["displayname", "color"]

[storage local]
type = "filesystem"
path = "~/.local/share/calendars/"
fileext = ".ics"

[storage remote]
type = "caldav"
url = "https://caldav.example.com/"
username = "you@example.com"
password.fetch = ["command", "secret-tool", "lookup", "service", "caldav"]
```

3. Run initial discovery and sync:

```bash
vdirsyncer discover
vdirsyncer sync
```

Press **S** inside `moondial` anytime to sync on demand (or set `interactive = true` under `[sync]` if `vdirsyncer` prompts for a password).

For provider-specific setups (Nextcloud, Fastmail, Migadu, Google, iCloud, HTTP holiday feeds, and `systemd` timers), see the official `vdirsyncer` [Tutorial](https://vdirsyncer.pimutils.org/en/stable/tutorial.html) and [Configuration Reference](https://vdirsyncer.pimutils.org/en/stable/config.html).

### Public Holiday Calendar (Optional)

Store local read-only `.ics` feeds (such as [Thunderbird Calendar Holidays](https://www.thunderbird.net/en-US/calendar/holidays/)) **outside** `~/.local/share/calendars/` so `vdirsyncer` does not attempt to push them to your CalDAV server:

```bash
mkdir -p ~/.local/share/moondial/holidays && \
  curl -fsSL https://www.thunderbird.net/media/caldata/autogen/DutchHolidays.ics \
    -o ~/.local/share/moondial/holidays/holidays.ics
```

Then register it as a read-only calendar in `~/.config/moondial/config.toml`:

```toml
[[calendars]]
id = "holidays"
name = "Holidays"
icon = "󰃰"
path = "~/.local/share/moondial/holidays"
color = "#e3c78a"
read_only = true
```

Press `r` inside `moondial` to reload.

## (Optional) Desktop Reminders

Add a **`systemd` user timer** to receive event notifications via `notify-send` (Linux only, no background daemon):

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

Enable with:

```bash
systemctl --user daemon-reload
systemctl --user enable --now moondial-notify.timer
```
