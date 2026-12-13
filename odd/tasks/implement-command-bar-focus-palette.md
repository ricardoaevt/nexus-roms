# Nexus ROMs — apply direction 03 with direction 10's palette

Implement the command-bar interface of design direction 03 in the real Wails + Svelte app, using the colour palette of design direction 10. The redesign replaces the dashboard layout of `frontend/src/App.svelte` and the whole visual system of `frontend/src/style.css`, while keeping every capability the app has today.

## Specs

### S1 — Request (verbatim)

> aplica el 3 con los colores del 10

Derived requirements:
- Direction 03 (`design/interface-directions/03-command-bar.html`) supplies the layout and the interaction model: one command/search bar, a filter-chip row, a dense results table, a persistent bulk action bar.
- Direction 10 (`design/interface-directions/10-focus-queue.html`) supplies the colours only. Its layout is not adopted.
- The result must be the real app, not a mockup: `frontend/src/App.svelte` and `frontend/src/style.css`.
- No capability of the current app may be lost in the process.

### S2 — Palette (tokens read from direction 10)

Every colour in the app comes from this list. No other hex value may appear in `frontend/src/style.css` except the focus ring named below.

| Token | Value | Usage |
| --- | --- | --- |
| `--bg-app` | `#0c1013` | Page background |
| `--bg-card` | `#141a1f` | Panels, cards, the results surface |
| `--bg-sunken` | `#0f1418` | Wells: the table body area, the log stream, the metrics strip |
| `--bg-chip` | `#1b2229` | Filter chips, badges, the token chips in the settings form |
| `--hairline` | `#2b3540` | 1px rules and panel borders |
| `--control-border` | `#5a6874` | Input, button and select borders (3:1 against `--bg-app`) |
| `--control-border-hover` | `#6f7d8b` | Same borders on hover |
| `--text` | `#eef2f5` | Body and heading text |
| `--text-2` | `#a8b3bd` | Labels and secondary metadata |
| `--text-3` | `#8492a0` | Timestamps and tertiary metadata |
| `--accent` | `#5eead4` | Primary action, active state, proposed names |
| `--accent-2` | `#2dd4bf` | Gradient end of the accent, progress fill |
| `--accent-soft` | `rgba(94, 234, 212, 0.12)` | Tinted surfaces: the active chip, the selected row |
| `--ok` | `#2dd4bf` | Success and applied states |
| `--warn` | `#fbbf24` | Warning, pause, quota pressure, conflicts |
| `--err` | `#fb7185` | Errors and failed renames |
| `--radius` | `16px` | Panels and cards |
| `--radius-sm` | `10px` | Inputs, buttons, chips |
| `--ease` | `cubic-bezier(0.4, 0, 0.2, 1)` | Every transition |

Focus ring: `#7fe3ff` at 2px with a 2px offset. It must stay distinguishable from the teal accent and from every state colour.

Direction 03's own palette (`#05060a`, `#070910`, `#0b0e14`, `#818cf8`, `#b6c2d2`, `#8b98ab`) is discarded. Direction 03's structural choices survive.

### S3 — Structure (from direction 03)

Top to bottom, on the Scan tab:

1. **Command bar** — one wide command/search field spanning the app, with a `⌘K` hint at its right edge; the engine status pill and the ScreenScraper quota sit at the far right of the same bar. The product name and the `Scan / Results / Settings` navigation live in the same bar, at its left.
2. **Command strip** — the source folder field with its browse button, and the `Start engine / Pause / Resume / Stop` controls, in one compact row.
3. **Filter row** — filter chips with the visible result count and the sort control. The chips are the states the table can show: all, ready, conflict, failed, renamed.
4. **Results table** — dense rows of about 32px with the columns: checkbox, original filename, proposed name, platform, year, provider, confidence, state. The proposed name is an inline editable field. The state column carries an icon and a word, never colour alone.
5. **Bulk bar** — pinned to the bottom: `N selected`, `Rename`, `Clear selection`, and the keyboard shortcut legend.

The settings tab keeps every field it has today, restyled with the same palette, and the `Save changes` action sits in a sticky footer of the settings pane, next to the fields it saves, not in a distant header.

The log stream stops being a permanent half-screen panel: it becomes a collapsible drawer under the table, opened on demand, with the last entries visible when collapsed.

### S4 — Functional parity (nothing may be lost)

Every Wails binding the app uses today must still be called with the same arguments, and every behaviour must survive:

- `StartScraping`, `PauseScraping`, `ResumeScraping`, `StopScraping` — the same engine control states as today: start when idle, stopped or completed; pause while running; resume while paused; stop while running.
- `SelectDirectory` — the folder picker; the chosen path is shown in the command strip.
- `CheckPreviousSession` — the previous-session decision still happens before a scan starts: a completed session offers a new scan or cancel; an incomplete session offers cancel, restart or resume.
- `GetAPICredentials` / `SaveAPICredentials` — both providers, with the same fields (developer id and token for ScreenScraper, API key for TheGamesDB), the same search-by-hash and search-by-name flags, and the same active flag.
- `GetConfigValue` / `SaveConfigValue` — `naming_template`, `worker_count`, `requests_per_second`, `max_attempts`, `quota_limit_screenscraper`, `quota_limit_thegamesdb`, plus the `search_by_hash` and `search_by_name` keys. The numeric validation of today is kept exactly: an empty field stores the default, a non-integer or a value below the minimum is refused and reported, a missing or invalid stored value falls back to the default.
- `ApplyRenaming` — the same call with the ids of the selected rows. The result handling is kept exactly: a failure with a `file_id` marks that row as failed with its reason and never as renamed; a failure without `file_id` means the operation failed and no selected row may show as renamed; a success marks the rows renamed and deselects them.
- `EventsOn('progress')` — every field the handler uses today: `total`, `processed`, `current_file`, `proposed_name`, `status`, `message`, `api_counts`, and `id`. A proposed name still prepends a row to the table, the api counts still update the quota meters, and the status transitions still drive the engine controls.

Also kept:

- The rename-errors modal, with the per-file reason and the system-level errors.
- The log with its four types (info, success, error, warning).
- The monthly API counters, read from `api_tracker_screenscraper` and `api_tracker_thegamesdb`.

Language: direction 03 is written in English, so the frontend chrome, the field hints and the frontend-generated log lines become English. The strings the Go backend sends in `progress.message` are data and are not translated — changing the backend is out of scope.

Not adopted: direction 01's rename confirmation sheet. Direction 03 does not have one, and adding a confirmation is a behaviour change the request does not ask for.

### S5 — Accessibility

- Semantic landmarks: `header`, `nav`, `main`, `aside`; the results table is a real `table` with `scope="col"` and a caption.
- Every control has an accessible name; icon-only controls carry `aria-label`.
- Text contrast at least 4.5:1 and control boundaries at least 3:1 against the `--bg-app` / `--bg-card` surfaces. The palette in S2 satisfies this; verify it rather than assuming it.
- A visible focus ring that is not confused with the selected state.
- State is never colour alone: every state carries an icon and a word.
- `@media (prefers-reduced-motion: reduce)` stops every animation and transition. The current `style.css` has no such block; this one does.
- The dense table keeps a readable body size: 13px is the floor for the filename column, and the rest of the interface is not smaller.

### S6 — Verification

- `npm run build` in `frontend/` must succeed.
- The app must be launched and its window captured, to confirm the command bar, the dense table, the bulk bar and the settings pane render as designed. A build alone is not proof.
- A parity pass over every binding and every behaviour listed in S4.

### S7 — The hybrid artboard

The applied direction is recorded as a new artboard, `design/interface-directions/11-command-bar-focus-palette.html`: direction 03's layout with direction 10's palette, at 1440x900, following the same hard rules as the other ten (self-contained, no external URLs, accessible, realistic content). It is appended to `design/interface-directions/design.json` as the chosen artboard, and the design document's `## Log` names it.

## Tasks

- T1 | S7 | worker | design/interface-directions/11-command-bar-focus-palette.html + design.json entry
- T2 | S2,S3,S4,S5 | worker | frontend/src/style.css + frontend/src/App.svelte (one coupled unit)
- T3 | S4 | inline | parity pass over every Wails binding and every behaviour
- T4 | S6 | inline | build, launch the real app, capture the window, report the handoff

## Log

- L1 (user): "aplica el 3 con los colores del 10"
- L2 (decision): direction 03 supplies the structure, direction 10 supplies the palette only; direction 10's layout is not adopted.
- L3 (decision): the hybrid is recorded as artboard 11 so the design set keeps the applied direction, and `design.json` names it as the chosen one.
- L4 (decision): direction 01's rename confirmation sheet is not adopted, because direction 03 has none and a destructive-action confirmation is a behaviour change beyond the request.
- L5 (decision): the frontend chrome, hints and frontend-generated log lines become English to match direction 03; the strings the backend sends are left untouched.
- L6 (decision): the project keeps its existing fonts (Outfit and JetBrains Mono, already declared in `frontend/src/style.css`); the artboards use the system stack only because artboards cannot load remote fonts, so this divergence is deliberate and not a defect.
- L7 (decision): the proposed-name cell is read-only. `ApplyRenaming(ids)` takes only ids and `renamer.RenameFileWithResult` renames with the `NewName` the orchestrator already stored in the database, so an inline edit made in the frontend would be silently overwritten by the backend. A field that looks editable and is not is a lie, so the cell keeps the field look of direction 03 but is read-only, and the active `naming_template` is surfaced next to the column so the real way to change a proposed name is discoverable. Honoring an inline edit would need a new backend method plus regenerated Wails bindings, which is a contract change beyond this request.
- L8 (evidence): the real app was built with `wails build` and launched; its window was captured at 2048x1536 and both tabs were inspected. The first render exposed four defects that the static checks had missed, all fixed and re-verified in a second capture: the filter chips printed the raw state keys ("state all 0") instead of human labels, the naming template overflowed the Proposed name column onto PLATFORM, the native sort select rendered in the light system theme, and the native number spinners read as light widgets on the dark surface. `npm run build` is warning-free and `wails build` produces `build/bin/nexus-roms`.
- L9 (gap): the Platform, Year, Provider and Confidence columns stay empty because the `progress` event of the Go backend carries no per-file metadata. Filling them needs a backend change plus regenerated bindings; the columns are shown with an explicit note rather than hidden, so the gap is visible instead of silent.
- L10 (commit): the work unit is committed as `50423ab` on `feat/robustez-roms` — 9 files, 4,382 insertions and 1,023 deletions. It is far past the ~400-line review slice: the stylesheet and the markup are one coupled unit, because splitting them would leave the app in a broken intermediate state between the two commits. The delivery shape when publishing is still the user's; the split that keeps every commit working is the token layer and the component system in `frontend/src/style.css` in one commit, and the markup in `frontend/src/App.svelte` in another, with the artboard and the documents in a third.
