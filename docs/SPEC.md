# Moondial — Specification (`docs/SPEC.md`)

**Moondial** is a fast, keyboard-driven terminal calendar built in **Go** with the **Charm v2** stack (`bubbletea/v2`, `lipgloss/v2`, `bubbles/v2`, `huh/v2`). It integrates natively with **`vdirsyncer`** (local vdir directories containing `.ics` files) and follows KISS and Unix/Linux design principles.

---

## 1. Vision & Scope

### In Scope (v1)
- **Fast TUI-first calendar:** Single static Go binary, instant startup (< 30 ms), fully keyboard-driven with Vim keybindings.
- **Native `vdirsyncer` two-way workflow:** Reads local `.ics` vdir folders, auto-reloads on disk changes (`fsnotify`), writes valid RFC 5545 `.ics` files atomically so `vdirsyncer` syncs them upstream (e.g., Migadu), and supports manual async sync (`S`).
- **International date formats:** English-only UI/CLI with configurable date-format presets in `config.toml` (`iso`, `eu`, `nl`, `uk`, `us`) plus a live in-session preset switcher, `24h`/`12h` clock, configurable `week_start` (`monday` / `sunday`), and ISO week numbers.
- **Holidays (v1):** Displayed via external read-only `.ics` calendars synced through `vdirsyncer` (pure Unix/KISS). Architecture stays modular so an optional built-in holiday provider can be added later if desired.
- **Event management:** View events, detect scheduling overlaps, create events via both a structured `huh/v2` form (`a`, with `Ctrl+S` instant save and `VALARM` reminders) and a clean quick-add bar (`A`), jump quickly to any date or week (`g`), edit local/safe events (`e`), delete safely (`d`) with confirmation and local trash protection, and trigger optional desktop reminders via `moondial --notify` (`notify-send`).
- **Nerd Fonts & Emoji:** Nerd Fonts only (no ASCII fallback icon mode); full display-width safety for emojis and Nerd Font glyphs in calendar icons and event text.
- **Moonfly Neon aesthetic:** Spicier Moonfly palette with truecolor header gradient, crisp rounded borders, transparent-background support, and a calmer `moonfly-classic` preset.

### Explicit Non-Goals (v1)
- No built-in CalDAV, OAuth2, or provider APIs (`vdirsyncer` owns sync).
- No email / meeting-invite sending (`ATTENDEE` / iMIP).
- No `VTODO` / task list.
- No non-interactive/scriptable CLI subcommands (`today`, `next`, `list`).
- No ASCII/Unicode icon fallback mode.

---

## 2. Visual Design — Theme "Moonfly Neon"

Built on the Moonfly palette (`#080808` canvas, `#bdbdbd` body text) with added Charm vibrancy: layered dark surfaces, a character-by-character truecolor gradient header, glowing focus borders, and jewel-toned calendar accents.

### Color Palette (`moonfly-neon`)

| Role | Hex | Usage |
|---|---|---|
| Canvas / Background | `#080808` *(or transparent)* | Main background (`transparent_bg = true` default) |
| Surface (Card / Modal) | `#101116` | Subtle fill for modals and detail panes |
| Surface Active | `#282c3e` | Highlighted row in agenda/event lists |
| Border Inactive | `#323437` | Rounded border of unfocused panes |
| Border Focus | `#ff5189` / `#ae81ff` | Hot crimson or electric violet on active pane |
| Text Primary | `#e4e4e4` | Titles, dates, active events |
| Text Body | `#bdbdbd` | Regular text, descriptions |
| Text Muted | `#6c7380` | ISO week numbers, out-of-month days, hints |
| **Spice Gradient** | `#ff5189 -> #ae81ff -> #80a0ff` | Header brand & month banner |
| **Today Badge** | `#080808` on `#ff5189` (bold) | "Today" pill in month grid |
| **Selected Day** | `#080808` on `#80a0ff` (bold) | Cursor in month grid |
| **NOW-line** | `#ff5189` | Horizontal timeline indicator (`━━ 16:43 ━━`) |
| **Overlap / Warning** | `#e3c78a` | Overlapping events indicator, sync warnings |
| **Error / Danger** | `#ff5d5d` | Sync errors, destructive delete confirmation |

### Default Calendar Accent Palette
1. `#ff5189` — Crimson Pink (e.g., `Personal`)
2. `#79dac8` — Electric Turquoise (e.g., `Work`)
3. `#ae81ff` — Neon Violet (e.g., `Projects`)
4. `#36c692` — Mint Emerald (e.g., `Fitness`)
5. `#e3c78a` — Warm Gold (e.g., `Holidays`)
6. `#74b2ff` — Sky Blue (e.g., `Shared`)

### Visual Details
- **Transparency-friendly:** With `transparent_bg = true` (default), the main canvas stays uncolored so terminal/compositor transparency (e.g., Kitty/Hyprland) shines through while pills, badges, and borders remain crisp.
- **Calendar dots in month grid:** Up to 3 colored dots (`●`) per day in each calendar's color (plus `+` when > 3) give an instant overview of busyness and which calendars are active.
- **Vertical accent bars (`▎`):** Each event in day/week/agenda lists starts with a thick colored bar in its calendar color (plus optional configured calendar Nerd Font icon or emoji).
- **Overlap indicator:** Overlapping timed events on the same day receive a subtle `#e3c78a` conflict badge (e.g., `󰀦 overlap`) so double-bookings stand out immediately.
- **Second preset (`moonfly-classic`):** Calmer variant without header gradient, plus optional hex overrides in `config.toml`.

---

## 3. Date Formats & Presets

The UI language is always **English** (month names, weekday labels, menus, help, forms). Date formatting is controlled via presets in `config.toml` and can also be cycled live during a session with a keybind (`F`).

| Preset | Short Date | Long Header Example | Default Time | Default Week Start |
|---|---|---|---|---|
| `iso` | `2026-12-23` | `Wed, 2026-12-23` | `24h` | `monday` |
| `eu` | `23.12.2026` | `Wed, 23 Dec 2026` | `24h` | `monday` |
| `nl` | `23-12-2026` | `Wed, 23 Dec 2026` | `24h` | `monday` |
| `uk` | `23/12/2026` | `Wed, 23 Dec 2026` | `24h` | `monday` |
| `us` | `12/23/2026` | `Wed, Dec 23, 2026` | `12h` | `sunday` |

- `time_format` (`"24h"` / `"12h"`) and `week_start` (`"monday"` / `"sunday"`) in `config.toml` can explicitly override preset defaults.
- Live preset switching (`F`) updates all displayed dates immediately for the current session and shows a brief toast (e.g., `Date format: NL (DD-MM-YYYY)`).

---

## 4. Screen Layout & Views

### 4.1 Default Split-View (`1` — Overview: Month + Day)

```text
╭─ 󰃭 MOONDIAL  December 2026  W52 ─────────── [Overview [1]] Week [2] List [3] ✓ 2m ─╮
│                                                                                    │
│ ╭─ December 2026 ───────────────────╮ ╭─ Wed, 23-12-2026 ────────────────────────╮ │
│ │     Mo  Tu  We  Th  Fr  Sa  Su    │ │                                          │ │
│ │ 49      01  02  03  04  05  06    │ │  ALL DAY                                 │ │
│ │         •       ••                │ │  ▎ Winter Holiday             [Personal] │ │
│ │ 50  07  08  09  10  11  12  13    │ │                                          │ │
│ │     •       •   •                 │ │  09:30 – 10:15                           │ │
│ │ 51  14  15  16  17  18  19  20    │ │  ▎ Standup & Sprint Review        [Work] │ │
│ │         ••      •       •         │ │    ↳ Teams / Jitsi                       │ │
│ │ 52  21  22 [23] 24  25  26  27    │ │                                          │ │
│ │     •   •  •••  •   ••            │ │  ━━━━━━━━━━━━━━━━ 16:43 ━━━━━━━━━━━━━━━━ │ │
│ │ 53  28  29  30  31                │ │                                          │ │
│ │         •                         │ │  19:00 – 21:00  󰀦 overlap                │ │
│ │                                   │ │  ▎ Dinner with Friends        [Personal] │ │
│ │ ● Personal  ● Work  ● Holidays    │ │    ↳ Downtown                            │ │
│ ╰───────────────────────────────────╯ ╰──────────────────────────────────────────╯ │
│                                                                                    │
│  hjkl nav · t today · g goto · a/A new · / search · F fmt · S sync · ? help · q    │
╰────────────────────────────────────────────────────────────────────────────────────╯
```

- Responsive layout: on narrow terminals (`< 90` columns), switches cleanly to a stacked or single-pane view with `Tab` to toggle focus; press `z` in Overview to zoom the active pane fullscreen (`Esc` or `z` returns to split view).

### 4.2 Week View (`2`) & List View (`3`)
- **Week view (`2`):** 7-day columns (`Mo–Su` or `Su–Sa`), ISO week number, `ALL DAY` header strip, chronological event blocks with overlap badges.
- **List view (`3`):** Continuous chronological list for upcoming 30 days grouped by formatted day headers (e.g., `Today — Wed, 23-12-2026`, `Tomorrow — Thu, 24-12-2026`).

### 4.3 Event Detail Modal (`Enter`)
Centered Lip Gloss v2 overlay:
- Title + colored calendar pill (+ `󰌾 external` badge when protected)
- Formatted date, time range, timezone, recurrence summary (e.g., *"Every week on Wednesday"*), and overlap warning if conflicting
- Location (when present)
- Scrollable description via `bubbles/v2/viewport`
- Footer actions: `[e] edit` (if editable), `[d] delete` (if editable), `[Esc] close`

### 4.4 Full New/Edit Event Modal (`a` / `e`)
Built with **`charm.land/huh/v2`** in the Moonfly Neon theme (press `Ctrl+S` from any field to save immediately):
1. **Title** (required)
2. **Calendar** (writable calendars only; default from config)
3. **Date** (prefilled with selected date; supports ISO, active preset, or relative shortcuts like `+1d`, `tomorrow`)
4. **All day?** (`Yes` / `No` — hides start/end time when `Yes`)
5. **Start & End** (smart default: next full hour + 1 hour duration)
6. **Emoji** (optional searchable select via `/` with smart English keyword suggestions, `None` default)
7. **Repeat** (`None`, `Daily`, `Weekly`, `Monthly`, `Yearly`)
8. **Reminder** (`None`, `At start`, `10 min`, `15 min`, `30 min`, `1 hour`, `1 day before` — written as RFC 5545 `VALARM`)
9. **Location** (optional)
10. **Notes** (optional, multiline)

### 4.5 Quick-Add Bar (`A`)
A single uncluttered inline prompt at the bottom of the screen for fast capture on the selected day (no modal clutter):
- Examples:
  - `14:00-15:00 Dentist @Personal`
  - `14:00 :coffee: Catch-up with Alex @Personal` (optional `:shortcode:` expands to emoji)
  - `09:30 Coffee with Alex` (defaults to 1-hour duration & default calendar)
  - `allday Birthday Mom @Personal`
- Shows a live subtle preview of parsed time + target calendar before pressing `Enter` to save, or `Esc` to cancel.

### 4.6 Jump to Date / Week (`g`)
A compact single-line inline prompt:
- Accepts ISO date (`2027-03-15`), active preset date (e.g. `15-03-2027`), month (`2027-03`), ISO week (`W14` or `2027-W14`), or relative offset (`+7d`, `-2w`, `+1m`).
- Shows a live preview of the resolved target date before jumping on `Enter`.

### 4.7 Safe Delete (`d`)
- Blocked for `read_only` calendars and protected external events (with a clear toast explaining why).
- Opens a focused confirmation modal showing event title, date/time, and calendar name (`[y] delete` / `[n/Esc] cancel`).
- Instead of permanently unlinking immediately, moves the `.ics` file into `$XDG_DATA_HOME/moondial/trash/<calendar>/` (same-filesystem move or safe copy+remove) and displays a toast with instant session undo (`u` to restore).

---

## 5. Keybinds

| Key | Action |
|---|---|
| `h` `j` `k` `l` / arrows | Navigate days (month/week grid) or events (day/agenda pane) |
| `H` / `L` or `[` / `]` | Previous / next month (or week in week view) |
| `t` | Jump to **today** |
| `g` | **Jump to date / week** inline prompt |
| `Tab` | Switch focus between panes |
| `1` / `2` / `3` | Switch view: **Overview** / **Week** / **List** |
| `z` | Toggle fullscreen zoom on active Overview pane |
| `Enter` | Open event details |
| `a` | **New event** (`huh/v2` form modal; creates a local calendar when none exist yet) |
| `A` | **Quick-add** inline bar |
| `e` | Edit event (local/safe events only) |
| `d` | Safe delete event (confirmation + trash) |
| `u` | Undo last create, edit, or delete (Vim-style) |
| `/` | Live search across title, location, description |
| `c` | Calendar visibility filter popup |
| `F` | Cycle date-format preset (`iso` -> `eu` -> `nl` -> `uk` -> `us`) |
| `r` | Reload `.ics` directories manually |
| `S` | Trigger `sync.command` (e.g., `vdirsyncer sync`) async with spinner |
| `?` | Full keybind help overlay |
| `q` / `Ctrl+C` | Quit |

---

## 6. `vdirsyncer` & `.ics` Architecture

### 6.1 Vdir Directory Layout
`vdirsyncer` stores each calendar as a directory of individual `*.ics` files (one file per `UID`) plus optional metadata files (`displayname`, `color`):

```text
~/.local/share/calendars/
├── personal/
│   ├── displayname
│   ├── color
│   ├── 4f9a1c...ics
│   └── 8b2e7d...ics
├── work/
│   └── ...
└── holidays/
    └── ...
```

Supports both auto-discovery under `calendars_dir` and explicit `[[calendars]]` overrides in `config.toml` (name, color, icon, `read_only`).

### 6.2 Reading & Edge Cases
- Parallel loading per calendar directory parsed with `emersion/go-ical`.
- **All-day & multi-day events (`VALUE=DATE`):** RFC 5545 exclusive `DTEND` handling, multi-day display indicators (`Day 2/5`).
- **Recurrence (`RRULE` + `EXDATE` + `RECURRENCE-ID`):** Expanded via `teambition/rrule-go` across a rolling window around the visible range, excluding `EXDATE`s and applying `RECURRENCE-ID` overrides without duplicates.
- **Timezones & DST:** UTC (`Z`), IANA `TZID`, floating local times, and a compact Windows-to-IANA mapping table (for Outlook/Exchange invites).
- **Overlap detection:** Pure interval overlap check on timed (non-all-day) events per day; marks overlapping instances for UI rendering.
- **Performance:** Optional `mtime`/size cache in `$XDG_CACHE_HOME/moondial/index.gob` for large calendars.

### 6.3 Writing & Safety
- **Atomic RFC 5545 write:** Generate UUIDv4 (`UID` & `<uuid>.ics`), strictly escape text properties, fold lines at 75 octets with CRLF (`\r\n`), write to `.tmp-<uuid>` (`0600`), `Sync()`, `Close()`, and `os.Rename()`.
- **External event guard:** Events containing `ATTENDEE`, `ORGANIZER`, or complex `RECURRENCE-ID` chains are marked `Protected = true` and cannot be overwritten or deleted from the UI.
- **Live reload & sync:** `fsnotify` watcher with ~250 ms debounce reloads changes automatically; `S` runs `sync.command` via `exec.CommandContext` (args slice, never a shell) and surfaces spinner/status/errors cleanly.

---

## 7. Configuration (`~/.config/moondial/config.toml`)

Fully XDG-compliant; works out of the box with sensible defaults if `~/.local/share/calendars/` exists.

```toml
date_format = "nl"              # "iso" | "eu" | "nl" | "uk" | "us"
time_format = "24h"             # "24h" | "12h" (optional; overrides preset default)
week_start = "monday"           # "monday" | "sunday" (optional; overrides preset default)
iso_weeks = true
default_view = "overview"       # "overview" | "week" | "list" ("month"/"agenda" aliases accepted)
calendars_dir = "~/.local/share/calendars"
default_calendar = "personal"

[theme]
preset = "moonfly-neon"         # "moonfly-neon" | "moonfly-classic"
transparent_bg = true
gradient_header = true
accent = "#ff5189"              # optional override
secondary = "#ae81ff"

[sync]
command = ["vdirsyncer", "sync"]
auto_reload = true
interactive = false             # set true if vdirsyncer prompts for a password on TTY

[[calendars]]
id = "personal"
name = "Personal"
icon = "󰋜"                      # optional Nerd Font glyph or emoji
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

## 8. Tech Stack & Project Layout

### Core Dependencies (Go + Charm v2)

| Package | Purpose |
|---|---|
| `charm.land/bubbletea/v2` | TUI event loop (Elm Architecture, declarative `tea.View`) |
| `charm.land/lipgloss/v2` | Styling, layout, Moonfly Neon theme, layers/overlays |
| `charm.land/bubbles/v2` | `textinput`, `viewport`, `spinner`, `help`, `key` |
| `charm.land/huh/v2` | Keyboard-driven forms for new/edit event modals |
| `github.com/emersion/go-ical` | RFC 5545 `.ics` parsing and serialization |
| `github.com/teambition/rrule-go` | `RRULE` recurrence expansion |
| `github.com/fsnotify/fsnotify` | Live reload on `vdirsyncer` filesystem changes |
| `github.com/BurntSushi/toml` | TOML config loading |
| `github.com/google/uuid` | UUIDv4 generation for event `UID`s and filenames |

### Repository Layout

```text
moondial/
├── AGENTS.md
├── docs/
│   └── SPEC.md
├── cmd/moondial/
│   └── main.go                 # Entrypoint, flags (--config, --version, --notify), tea.NewProgram
├── internal/
│   ├── config/                 # XDG paths, TOML config, validation, defaults
│   ├── datefmt/                # Presets (iso/eu/nl/uk/us), live cycler, week numbers
│   ├── ical/                   # Parse, RRULE/EXDATE/RECURRENCE-ID, VALARM, TZ, overlap, RFC 5545 writer
│   ├── notify/                 # One-shot --notify VALARM reminder delivery via notify-send
│   ├── store/                  # vdir discovery, parallel load, atomic CRUD, trash/undo, fsnotify, cache
│   ├── theme/                  # Moonfly Neon & Classic palettes, styles, truecolor gradient
│   └── ui/                     # Bubble Tea v2 root model, views, overlays, huh/v2 form, quick-add, goto
├── .golangci.yml
├── go.mod
└── README.md
```

---

## 9. Phased Roadmap

### Milestone 1 — Read-Only MVP
- Go module setup (Charm v2), `.golangci.yml`, `internal/config`, `internal/datefmt`, `internal/theme` (Moonfly Neon + gradient).
- `internal/ical`: `VEVENT` parsing (all-day, multi-day, timezones, `RRULE`, `EXDATE`, `RECURRENCE-ID`, overlap detection) with table-driven tests and anonymized fixtures.
- `internal/store`: parallel vdir loader + path-safety guards.
- `internal/ui`: Split-view (Month grid with ISO week numbers & colored dots + Day agenda with `NOW`-line & overlap badges), Vim navigation, jump-to-date (`g`), live date-format switcher (`F`), responsive layout.

### Milestone 2 — Event Creation, Safe Delete & Live `vdirsyncer`
- `internal/ical`: RFC 5545 writer (escaping, line folding) + round-trip tests.
- `internal/store`: atomic `0600` writes, safe delete to local trash + session undo (`u`), `fsnotify` live reload.
- `internal/ui`: `huh/v2` new-event modal (`a`), quick-add inline bar (`A`), event detail modal (`Enter`), safe delete confirmation (`d`), async sync trigger (`S`) with spinner.

### Milestone 3 — Full Views, Search, Editing & Polish
- Week view (`2`) and Agenda view (`3`).
- Live search (`/`) and calendar filter popup (`c`).
- Edit local/safe events (`e`).
- `mtime`/size index cache for large calendars + Windows TZ mapping table.
- Release packaging (`.goreleaser.yaml`) & GitHub Actions CI (`go test -race`, `golangci-lint`, `govulncheck`).
