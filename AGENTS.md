# AGENTS.md — Moondial Development Guidelines

This file defines the mandatory rules, architecture conventions, and workflow for developing **moondial**. Follow every rule in this document strictly.

---

## 1. Project Identity & Scope

- **Name:** `moondial` (binary, repo, config paths `~/.config/moondial/`, cache `$XDG_CACHE_HOME/moondial/`, iCalendar `PRODID:-//moondial//moondial//EN`).
- **Goal:** A fast, keyboard-driven TUI calendar in Go built on the **Charm v2** stack, integrating cleanly with **`vdirsyncer`** (local vdir directories containing `.ics` files).
- **Philosophy:** KISS (Keep It Simple, Stupid) and Unix/Linux principles — do one thing well, stay fast, uncluttered, and easy to use.
- **Language:** All UI text, CLI output, config keys, code, comments, and documentation are strictly in **English**.
- **Visual Identity:** Spicier **Moonfly Neon** theme (plus `moonfly-classic`), transparent-background friendly, **Nerd Fonts only** (no ASCII/Unicode icon fallback layer), with safe display-width handling for emojis and Nerd Font glyphs.
- **Holidays (v1):** Handled via external read-only `.ics` calendars synced by `vdirsyncer` (Unix/KISS). Keep the store abstraction clean so an optional built-in holiday provider can be plugged in later without rewriting the UI.
- **Explicit v1 Non-Goals:**
  - No built-in CalDAV / OAuth2 / remote API client (`vdirsyncer` owns sync).
  - No email / meeting-invite delivery (`ATTENDEE` / iMIP).
  - No `VTODO` / task manager in v1.
  - No scriptable non-interactive CLI subcommands (`today`, `next`, `list`) in v1.

For full functional and visual requirements, see [docs/SPEC.md](docs/SPEC.md).

---

## 2. Workflow & Git Discipline (MANDATORY)

1. **NEVER push directly to `main`.**
2. **Always work on a dedicated feature branch** created from `main` (e.g., `feat/...`, `fix/...`, `docs/...`, `refactor/...`, `test/...`).
3. **Explain first, wait for approval:** Before making changes or starting a new step, clearly explain the plan and wait for the user's explicit go-ahead so the user stays in full control of what is built.
4. **Pull Requests only on explicit command:** Never open a PR or merge on your own. Only open a PR when the user explicitly gives the sign; the user reviews and merges all PRs themselves.
5. **Atomic commits:** Use Conventional Commits (`feat:`, `fix:`, `docs:`, `refactor:`, `test:`, `chore:`) with focused, reviewable diffs.
6. **Sandboxed environment:** Development runs inside a sandboxed Incus container. If any system tool or dependency is missing, report it to the user so it can be added to the cloud-init setup — never silently hack around missing dependencies.

---

## 3. Charm v2 Stack Rules (STRICT)

`moondial` uses **Charm v2 exclusively**. Never mix v1 and v2 APIs or imports.

- **Allowed Charm module paths:**
  - `charm.land/bubbletea/v2`
  - `charm.land/lipgloss/v2`
  - `charm.land/bubbles/v2`
  - `charm.land/huh/v2`
- **Forbidden:** Do **not** import `github.com/charmbracelet/bubbletea`, `lipgloss`, `bubbles`, or `huh` (v1 paths).
- **Verify upstream signatures:** Before using any unfamiliar Charm v2 API, verify it against upstream v2 docs or `go doc <pkg>` so v1 idioms never sneak in.
- **Core v2 idioms to enforce:**
  - `Model.View()` returns `tea.View` via `tea.NewView(content)` with declarative fields (`v.AltScreen = true`, `v.WindowTitle = "moondial"`, etc.) — never v1 `View() string` or `tea.WithAltScreen()`.
  - Handle keyboard input via `tea.KeyPressMsg` (not `tea.KeyMsg`); match `"space"` (not `" "`).
  - Keep Lip Gloss v2 styling pure (no global terminal I/O side effects) and use `lipgloss.NewLayer` / `lipgloss.NewCanvas` where clean compositing of modals/overlays helps.

---

## 4. Code Style & Architecture ("Consistent and Precise")

Write simple, readable, idiomatic Go that is easy to audit and maintain:

- **Package boundaries:**
  - `cmd/moondial/` — thin entrypoint (flags, config loading, `tea.NewProgram`).
  - `internal/config/` — XDG paths, TOML loading, validation, defaults.
  - `internal/datefmt/` — date/time preset formatting (`iso`, `eu`, `nl`, `uk`, `us`), week-start & ISO week calculations.
  - `internal/ical/` — pure RFC 5545 parsing, timezone resolution, `RRULE`/`EXDATE`/`RECURRENCE-ID` expansion, overlap detection, and RFC 5545 serialization.
  - `internal/store/` — vdir discovery, parallel loading, atomic writes, trash/safe-delete, `fsnotify` watcher, optional index cache.
  - `internal/theme/` — Moonfly Neon & Classic color tokens, Lip Gloss styles, truecolor gradient helpers.
  - `internal/ui/` — Bubble Tea v2 models, views, keymaps, overlays, and forms.
  - **Rule:** `internal/ical`, `internal/store`, `internal/datefmt`, and `internal/config` must have **zero** imports from `internal/ui` or `charm.land/*`.
- **Flat control flow:**
  - Prefer guard clauses and early returns over nested `if / else` blocks.
  - Never write long `if / else if / else` chains — use `switch` statements or lookup maps/tables instead.
- **Small, focused functions:**
  - Keep functions concise with a single clear responsibility.
  - Split Bubble Tea `Update()` cleanly by UI mode/component (e.g., `handleKey`, `updateForm`, `updateSearch`) instead of one monolithic switch.
- **Explicit error handling:**
  - Wrap errors with actionable context (`fmt.Errorf("parse %s: %w", name, err)`).
  - Never discard errors silently (`_ = ...` only when genuinely unrecoverable, with a brief reason if non-obvious).
  - Never `panic` in production paths.
- **No speculative abstractions:** Follow KISS — introduce interfaces only at real boundaries where multiple implementations or clean testing require them.

---

## 5. Security & Data-Safety Best Practices

`moondial` reads and writes real calendar files synchronized with external providers (such as Migadu via `vdirsyncer`). Treat filesystem, parser, and command execution boundaries as security-critical:

1. **No shell injection:** Run `sync_command` exclusively via `exec.CommandContext(ctx, cmd[0], cmd[1:]...)` using a string slice from config. Never invoke `/bin/sh -c` or concatenate strings into shell commands. Reject empty commands.
2. **Path traversal protection:**
   - Validate and clean all calendar paths (`filepath.Clean`) and enforce that every `.ics` file path resolved for read/write/delete stays strictly inside its calendar directory (`filepath.Rel` must not start with `..` or be absolute).
   - Reject path separators (`/`, `\`) and `..` in filenames or generated/parsed `UID`s.
3. **RFC 5545 injection prevention:** Properly escape `SUMMARY`, `LOCATION`, `DESCRIPTION`, and other text values (`\\`, `\;`, `\,`, `\n`) and strip raw CR/LF control characters so user input can never inject arbitrary iCalendar properties.
4. **Atomic, private file writes:** Write `.ics` files to a same-directory temporary file with `0600` permissions, `fsync`, close, and `os.Rename()` so `vdirsyncer` never reads a partial file.
5. **External & read-only event protection:**
   - Never allow creating, editing, or deleting events in `read_only = true` calendars.
   - Protect external events (containing `ATTENDEE`, `ORGANIZER`, or complex `RECURRENCE-ID` series) from accidental edit/delete by default, clearly marking them in the UI.
   - Always require explicit user confirmation before deleting an event, showing the event details, and move deleted local `.ics` files to a local trash folder (with undo/recovery) rather than blindly unlinking without recourse.
6. **Secrets & privacy:** Never commit, log, or print personal calendar content, passwords, or tokens. All test fixtures in `testdata/` must be synthetic or fully anonymized.
7. **Minimal dependencies & vulnerability checks:** Add third-party packages only when clearly justified and run `govulncheck ./...`.

---

## 6. Verification & Testing Gate

Before considering any code change complete (and before requesting review or a PR), run and pass all checks:

```bash
go test -race ./...
golangci-lint run
govulncheck ./...
```

Testing standards:
- Use **table-driven tests** for `internal/datefmt`, `internal/ical` (all-day `VALUE=DATE`, multi-day spans, timezones/DST, Windows TZ mapping, `RRULE`/`EXDATE`/`RECURRENCE-ID`, overlap detection, RFC 5545 write + round-trip), quick-add parsing, and jump-to-date parsing.
- Include unit tests for path-traversal rejection, CRLF escaping, atomic writes, and safe-delete behavior in `internal/store`.
- Include Bubble Tea state-transition tests (`Update()` / key handling) in `internal/ui`.
