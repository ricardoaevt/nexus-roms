# Design system — Nexus ROMs

Source of truth: `frontend/src/style.css` (the project's only design source). The two font families are the ones that same file imports.
Every value below was read from that file. Nothing here is invented.

Design source paths:

- `frontend/src/style.css` — the tokens, the type, the spacing, the motion
- `frontend/src/App.svelte` — the components the stylesheet dresses
- `design/system.html` — the board that renders these tokens

The stylesheet declares 20 custom properties: 17 colours, 2 radii and 1 easing curve. All 20 are recorded below.

## Colors

Every colour of the interface comes from this block. The only other colour values in the file are the alpha variants listed at the end of the section.

| Token | Value | Source | Usage |
| --- | --- | --- | --- |
| `--bg-app` | `#0c1013` | `frontend/src/style.css` → `:root` (13) | App shell background; also the text colour of the primary button |
| `--bg-card` | `#141a1f` | `frontend/src/style.css` → `:root` (14) | Topbar, command strip, filter row, bulk bar, settings footer, panels |
| `--bg-sunken` | `#0f1418` | `frontend/src/style.css` → `:root` (15) | Wells: command field, folder field, status pill, metrics strip, table header, log drawer, tag fills, modal facts |
| `--bg-chip` | `#1b2229` | `frontend/src/style.css` → `:root` (16) | Hover fill of the filter chips and of the buttons |
| `--hairline` | `#2b3540` | `frontend/src/style.css` → `:root` (17) | 1px rules: bar separators, panel borders, table header and row rules, the separators between counters |
| `--control-border` | `#5a6874` | `frontend/src/style.css` → `:root` (20) | Border of the command field, the folder field, the chips, the selects, the buttons and the text inputs |
| `--control-border-hover` | `#6f7d8b` | `frontend/src/style.css` → `:root` (21) | The same borders on hover |
| `--text` | `#eef2f5` | `frontend/src/style.css` → `:root` (24) | Body and heading text |
| `--text-2` | `#a8b3bd` | `frontend/src/style.css` → `:root` (25) | Labels, secondary metadata, the text of the table rows |
| `--text-3` | `#8492a0` | `frontend/src/style.css` → `:root` (26) | Tertiary metadata: timestamps, placeholders, the original filename, the uppercase labels |
| `--accent` | `#5eead4` | `frontend/src/style.css` → `:root` (29) | Primary action, the active tab underline, the live status, the proposed name, the checkbox tick, the selection bar |
| `--accent-2` | `#2dd4bf` | `frontend/src/style.css` → `:root` (30) | The fill of the quota bars, the progress track and the modal track; the hover fill of the primary button |
| `--accent-soft` | `rgba(94, 234, 212, 0.12)` | `frontend/src/style.css` → `:root` (31) | Tinted surfaces: the brand mark, the pressed chip, the hovered row, the selected row |
| `--ok` | `#2dd4bf` | `frontend/src/style.css` → `:root` (32) | Success state: the `Renamed` and `Ready` tags, the success log lines, the completed status |
| `--warn` | `#fbbf24` | `frontend/src/style.css` → `:root` (33) | Warning state: the paused status, the over-quota bar, the low confidence, the `Conflict` tag, the warning log lines |
| `--err` | `#fb7185` | `frontend/src/style.css` → `:root` (34) | Error state: the failed status, the `Failed` tag, the per-row error note, the error log lines, the modal errors |
| `--focus` | `#7fe3ff` | `frontend/src/style.css` → `:root` (42) | The focus ring only. It is a colour of its own and is never used for a state |

Alpha colours that are written literally in the file instead of through a token:

| Value | Usage | Source |
| --- | --- | --- |
| `rgba(94, 234, 212, 0.35)` | Border of the brand mark | `frontend/src/style.css` → `.brand-mark` |
| `rgba(168, 179, 189, 0.24)` | Track of the quota bar, the metric bar, the confidence bar and the modal track | `frontend/src/style.css` → `.q-bar`, `.metric-track`, `.cbar`, `.modal-track` |
| `rgba(45, 212, 191, 0.35)` / `rgba(45, 212, 191, 0.07)` | Border and row tint of the renamed state | `frontend/src/style.css` → `.tag-ok`, `.results tbody tr.is-renamed td` |
| `rgba(251, 191, 36, 0.35)` / `rgba(251, 191, 36, 0.5)` / `rgba(251, 191, 36, 0.08)` | Border of the warning tag, of the warning button and its hover fill | `frontend/src/style.css` → `.tag-warn`, `.btn-warn` |
| `rgba(251, 113, 133, 0.35)` / `rgba(251, 113, 133, 0.5)` / `rgba(251, 113, 133, 0.08)` | Border of the error tag, of the error button and its hover fill, and the tint of a failed row | `frontend/src/style.css` → `.tag-err`, `.btn-err`, `.results tbody tr.is-error td` |
| `rgba(12, 16, 19, 0.78)` | Dimming layer of the modal | `frontend/src/style.css` → `.modal-backdrop` |
| `rgba(12, 16, 19, 0.9)` | The dark halo that keeps the focus ring readable on every surface | `frontend/src/style.css` → `:focus-visible` |
| `rgba(0, 0, 0, 0.9)` | Shadow of the modal box | `frontend/src/style.css` → `.modal-box` |

There is no gradient, no glow and no backdrop blur anywhere in the file: the surfaces are flat, and the depth comes from the four surface tokens and the hairline alone.

## Typography

| Role | Family | Weights | Source |
| --- | --- | --- | --- |
| Interface | `'Outfit', sans-serif` | 300 / 400 / 600 / 700 | `frontend/src/style.css` → `@import` (1), `body` (57) |
| Machine text | `'JetBrains Mono', monospace` | 400 / 500 | `frontend/src/style.css` → `@import` (1), `.mono` (75) |

- `body` sets `line-height: 1.5` and the anti-aliasing flags `-webkit-font-smoothing: antialiased` and `-moz-osx-font-smoothing: grayscale`.
- `.mono` adds `font-variant-numeric: tabular-nums`; it is the class used for the counters, the quota values, the folder path and the log stream.
- `button`, `input`, `select` and `textarea` inherit the interface family.
- The two families are imported from Google Fonts by the `@import` at the top of the file.

Type scale, exactly as declared:

| Role | Size | Weight | Family | Line height | Letter spacing | Selector |
| --- | --- | --- | --- | --- | --- | --- |
| Settings pane title | `1.06rem` | `700` | Outfit | inherited `1.5` | `-0.01em` | `.settings-head h2` |
| Modal title | `1.05rem` | `700` | Outfit | inherited | — | `.modal-head h2` |
| Brand name | `0.98rem` | `700` | Outfit | `1.15` | `-0.01em` | `.brand-name` |
| Brand subtitle | `0.66rem` | `700` | Outfit | `1.15` | `0.11em` | `.brand-sub` |
| Panel title | `0.92rem` | `700` | Outfit | inherited | — | `.panel-head .name` |
| Settings intro | `0.82rem` | `400` | Outfit | inherited | — | `.settings-head p` |
| Command field, text inputs, modal text | `0.84rem` | `400` | Outfit | inherited | — | `.cmd-input`, `input[type="text"\|"password"\|"number"]`, `.modal-text` |
| Button | `0.8rem` | `600` | Outfit | inherited | — | `.btn` |
| Small button | `0.74rem` | `600` | Outfit | inherited | — | `.btn-small` |
| Selected counter of the bulk bar | `0.8rem` | `700` | Outfit | inherited | — | `.sel` |
| Navigation tab | `0.78rem` | `600` | Outfit | inherited | `0.02em` | `.navbtn` |
| Table body | `0.78rem` | `400` | Outfit | inherited | — | `.results tbody td` |
| Table header | `0.7rem` | `700` | Outfit | inherited | `0.07em`, uppercase | `.results thead th` |
| Original filename | `13px` | `400` | JetBrains Mono | inherited | — | `.c-orig .fn` |
| Proposed name field | `13px` | `400` | JetBrains Mono | inherited | — | `.pn` |
| Table caption | `0.72rem` | `400` | Outfit | inherited | — | `.results caption` |
| Filter chip | `0.74rem` | `400` | Outfit | inherited | — | `.chip` |
| Chip value | `0.72rem` | `400` | JetBrains Mono | inherited | — | `.chip-val` |
| Status, counters, note, destination | `0.72rem` | `400` | Outfit (mono on `.stat` and `.dest`) | inherited | — | `.stat`, `.metric`, `.num`, `.note`, `.dest`, `.load-note`, `.drawer-preview`, `.legend li` |
| Status word | `0.72rem` | `700` | Outfit | inherited | `0.06em` | `.run` |
| State tag | `0.72rem` | `600` | Outfit | inherited | — | `.tag` |
| Quota provider name | `0.7rem` | `400` | Outfit | inherited | — | `.q-name` |
| Quota value | `0.72rem` | `400` | JetBrains Mono (via `.mono`) | inherited | — | `.q-val` |
| Metric value | `0.82rem` | `400` | JetBrains Mono | inherited | — | `.metric strong` |
| Uppercase field label | `0.68rem` | `700` | Outfit | inherited | `0.08em`, uppercase | `.field-label`, `.cmdstrip .field-label` |
| Column title | `0.72rem` | `700` | Outfit | inherited | `0.1em`, uppercase | `.col-title` |
| Log kind | `0.68rem` | `700` | Outfit | inherited | `0.06em`, uppercase | `.log-kind` |
| Legend label | `0.68rem` | `400` | Outfit | inherited | `0.1em`, uppercase | `.legend-label` |
| Keyboard key | `0.68rem` | `400` | JetBrains Mono | `1` | — | `.kbd`, `.legend kbd` |
| Folder path | `0.76rem` | `400` | JetBrains Mono | inherited | — | `.folder` |
| Year | `0.76rem` | `400` | JetBrains Mono | inherited | — | `.c-year` |
| Provider | `0.76rem` | `400` | Outfit | inherited | — | `.c-prov` |
| Sort label, counters, switch label | `0.74rem` | `400` | Outfit | inherited | — | `.sortlabel`, `.counts`, `.switch` |
| Log line and log time | `0.74rem` | `400` | JetBrains Mono | inherited | — | `.log-item`, `.log-time`, `.log-msg-*` |
| Modal fact | `0.8rem` | `400` | Outfit | inherited | — | `.modal-facts` |
| Error file name | `0.78rem` | `700` | JetBrains Mono | inherited | — | `.modal-error .file` |
| Error reason | `0.76rem` | `400` | Outfit | inherited | — | `.modal-error .reason` |
| Field hint | `0.72rem` | `400` | Outfit | `1.6` | — | `.field-hint` |

The two data columns of the table — the original filename and the proposed name — are `13px`, the floor of the text that carries data. The chrome is smaller in pixels: the brand subtitle is `0.66rem` and the uppercase labels run at `0.68rem`.

The counters that carry no family of their own — `.stat`, `.q-val`, `.dest`, the `.counts` numbers — take the mono family from the `.mono` utility that the markup applies.

## Spacing

The stylesheet declares **no** spacing custom properties: every gap, padding and height is a literal value. These are the values it uses.

| Value | Used for | Source |
| --- | --- | --- |
| `1px` | The hairline rules and the control borders | `.topbar`, `.cmdstrip`, `.filterbar`, `.metrics`, `.bulkbar`, `.results` |
| `2px` | The selection bar, the status square, the tag padding, the note margin, the bar radii | `.sel .bar`, `.run .sq`, `.tag`, `.note`, `.q-bar`, `.cbar` |
| `4px` | The padding of the keys, the height of every bar and track | `.kbd`, `.legend kbd`, `.q-bar`, `.metric-track`, `.cbar`, `.modal-track` |
| `5px` | The gap of the legend items, the radius of the keys | `.legend li`, `.kbd` |
| `6px` | The gap of the chips, the fields, the switches, the tag content and the modal facts | `.filters`, `.field`, `.switches`, `.switch`, `.tag`, `.modal-facts` |
| `7px` | The gap of the buttons, the drawer toggle, the metrics | `.btn`, `.drawer-toggle`, `.metric` |
| `8px` | The gap of the command field, the counts, the sort, the confidence and the selection; the padding of the filter row | `.command`, `.counts`, `.sortwrap`, `.conf`, `.sel`, `.filterbar` |
| `9px` | The gap of the status pill, the horizontal padding of the tabs, the radius of the brand mark | `.status`, `.navbtn`, `.brand-mark` |
| `10px` | The gap of the brand, the horizontal padding of the bars, the cell padding | `.brand`, `.topbar`, `.cmdstrip`, `.filterbar`, `.bulkbar`, `.results thead th`, `.results tbody td` |
| `12px` | The gap of the quota, the legend, the drawer head, the panels, the log rows | `.quota`, `.legend`, `.drawer-head`, `.panel`, `.log-item`, `.load-inner` |
| `14px` | The gap of the command strip, the filter row, the settings columns and the settings footer | `.cmdstrip`, `.filterbar`, `.settings-head`, `.settings-col`, `.settings-footer` |
| `16px` | The gap and the horizontal padding of the topbar, the command strip, the filter row and the bulk bar | `.topbar`, `.cmdstrip`, `.filterbar`, `.bulkbar` |
| `18px` | The gap of the metrics strip, the top padding of the settings head | `.metrics`, `.settings-head` |
| `20px` | The gap of the settings grid, the padding of the modal box | `.settings-grid`, `.modal-box` |
| `24px` | The horizontal padding of the settings pane, the padding of the modal backdrop | `.settings-head`, `.settings-body`, `.settings-footer`, `.modal-backdrop` |

Fixed heights that the layout depends on: the topbar is `56px`, the command field and the folder field are `34px`, the status pill is `30px`, the filter chips are `26px`, the select is `28px`, the table header is `28px`, a table row is `32px`, the proposed name field is `24px` and the bulk bar is `48px`.

## Radius

| Value | Used for | Source |
| --- | --- | --- |
| `--radius` → `16px` | Panels and modal boxes | `frontend/src/style.css` → `:root` (37), `.panel`, `.modal-box` |
| `--radius-sm` → `10px` | Inputs, buttons, chips, selects, the status pill, the command field, the folder field, the state tags, the modal facts and the modal errors | `frontend/src/style.css` → `:root` (38), `.btn`, `.chip`, `.sort`, `.command`, `.folder`, `.status`, `.tag`, `.modal-facts`, `.modal-errors` |

Radii written literally in the file:

| Value | Used for | Source |
| --- | --- | --- |
| `9px` / `8px` | The brand mark and the icon inside it | `.brand-mark`, `.brand-mark img` |
| `6px` | The proposed name field | `.pn` |
| `5px` | The keyboard keys | `.kbd`, `.legend kbd` |
| `2px` | The quota bar, the confidence bar, the modal track, the scrollbar thumb | `.q-bar`, `.cbar`, `.modal-track`, `.table-wrap::-webkit-scrollbar-thumb` |
| `1px` | The selection bar, the status square | `.sel .bar`, `.run .sq` |
| `9999px` | The metric progress track | `.metric-track` |

## Shadows

The stylesheet declares **no** shadow tokens, and the cards have no elevation: the flat surfaces come from the surface tokens alone. Two box shadows exist in the whole file.

| Declaration | Used for | Source |
| --- | --- | --- |
| `outline: 2px solid var(--focus); outline-offset: 2px; box-shadow: 0 0 0 4px rgba(12, 16, 19, 0.9);` | The focus ring. The halo in `--bg-app` keeps the ring readable on any surface, and the ring colour is never used for a state | `frontend/src/style.css` → `:focus-visible` (91) |
| `box-shadow: 0 30px 60px -30px rgba(0, 0, 0, 0.9);` | The modal box, the only elevated element of the interface | `frontend/src/style.css` → `.modal-box` (1313) |

The depth of the other surfaces is drawn with borders instead of shadows: the `--hairline` rule of the bars and of the panels, the `--control-border` of the controls, and the alpha borders of the state tags.

## Motion

| Token | Value | Used for | Source |
| --- | --- | --- | --- |
| `--ease` | `cubic-bezier(0.4, 0, 0.2, 1)` | Every transition of the file | `frontend/src/style.css` → `:root` (39) |

Durations:

| Duration | Used for | Source |
| --- | --- | --- |
| `0.18s` | The tab colour and underline, the border of the command field, the background, the border and the colour of the chips and of the buttons, the border of the text inputs, the rotation of the drawer caret | `.navbtn`, `.command`, `.chip`, `.btn`, `input[type="text"\|"password"\|"number"]`, `.drawer-toggle .caret` |
| `0.3s` | The width of the progress bar | `.metric-track > span` (448) |
| `2.4s` | The opacity pulse of the live status square, infinite | `.run.is-live .sq` (297), `@keyframes pulse` (1447) |

The only keyframe of the file:

```css
@keyframes pulse {
  0%, 100% { opacity: 1; }
  50% { opacity: 0.35; }
}
```

The only keyframe of the file is the opacity pulse of the status square.

Reduced motion: the file declares the block, so every animation and every transition stops under `reduce`.

```css
@media (prefers-reduced-motion: reduce) {
  *,
  *::before,
  *::after {
    animation: none !important;
    animation-duration: 0.01ms !important;
    animation-iteration-count: 1 !important;
    transition: none !important;
    transition-duration: 0.01ms !important;
    scroll-behavior: auto !important;
  }
}
```

## Component rules

- **App shell.** A flex column of `100vh` with `overflow: hidden`, on `--bg-app`. The page never scrolls; the table is the only scroll area, and it scrolls inside `--bg-app`.
- **Topbar.** `56px` high, on `--bg-card`, with a `--hairline` rule at the bottom and a `16px` gap. The brand, the navigation, the command field, the status pill and the quota all live in this one bar.
- **Brand.** A `30px` mark with an `--accent-soft` fill and a `rgba(94, 234, 212, 0.35)` border, radius `9px`; the name at `0.98rem`/`700` and the subtitle at `0.66rem`/`700` in `--accent`.
- **Navigation.** Transparent buttons with a `2px` transparent bottom border. The current page keeps the `--text` colour and gets an `--accent` underline; the idle tabs are `--text-3` and turn to `--text` on hover.
- **Command bar.** A `34px` field on `--bg-sunken` with a `1px --control-border`, radius `--radius-sm`; on hover the border becomes `--control-border-hover`, and while the field holds the focus the border becomes `--focus`. The input has no border of its own, the placeholder is `--text-3`, and the `⌘K` key is a `kbd` with a mono `0.68rem` label.
- **Status pill.** `30px` high, on `--bg-sunken` with a `--hairline` border. The state word is `0.72rem`/`700` with a `0.06em` tracking and an `8px` square in `currentColor`; the square pulses only while the engine runs. The colours are `--accent` (running), `--warn` (paused), `--ok` (completed), `--err` (error) and `--text-3` (idle).
- **Quota.** The provider name is `--text-3` at `0.7rem`, the counter is mono at `0.72rem` in `--text-2`, and the `40×4` bar is filled with `--accent-2`, or with `--warn` when it is over the limit.
- **Command strip.** One compact row on `--bg-card`: the uppercase `--text-3` label, the folder field and the engine buttons. The folder field is mono at `0.76rem` on `--bg-sunken` with a `--control-border`, and it is read-only.
- **Metrics strip.** On `--bg-sunken` with a `--hairline` rule. The counters are `--text-3` at `0.72rem` and the values are mono at `0.82rem` in `--text`; the track is `4px` with a `9999px` radius, filled with `--accent-2`, and it is the only element that animates its width.
- **Filter chips.** `26px` high, on `--bg-sunken` with a `--control-border`, radius `--radius-sm`. On hover the fill becomes `--bg-chip` and the border `--control-border-hover`. The pressed chip takes the `--accent-soft` fill, the `--accent` border and the bold `--text` label; its value turns `--accent`. The count is mono.
- **Sort.** A `28px` select on `--bg-sunken` with a `--control-border` and radius `--radius-sm`, plus a small quiet button that flips the direction.
- **Results table.** A real `table` with a caption, `scope="col"` headers and a fixed layout of at least `1000px`. The header is sticky, `28px` high, on `--bg-sunken`, uppercase `--text-3` at `0.7rem`; a row is `32px` high at `0.78rem` in `--text-2`, separated by a `--hairline` rule. The hovered row and the selected row take the `--accent-soft` tint; the selected row also gets a `2px --accent` bar on its first cell. A failed row is tinted `rgba(251, 113, 133, 0.08)` and a renamed row `rgba(45, 212, 191, 0.07)`.
- **Original filename.** Mono at `13px` in `--text-3`, clipped with an ellipsis; the full name travels in the `title` attribute.
- **Proposed name.** A `24px` mono field on `--bg-sunken` with a `--hairline` border and a `6px` radius. It is **read-only**: the border turns dashed and the cursor becomes `not-allowed`. The active naming template travels in the column header, in `--accent` at `0.68rem`.
- **Per-row error.** A `--err` note at `0.72rem` under the proposed name, with the reason of the failure.
- **Empty cells.** `--text-3` at `0.76rem`; the platform, the year, the provider and the confidence are all reported as `—` today.
- **Confidence.** A `32×4` bar filled with `--accent`, or with `--warn` when it is low, next to the number.
- **State tag.** `0.72rem`/`600`, radius `--radius-sm`, with the state word and its icon. The colour stays in the text and in the border, and the fill stays on `--bg-sunken`, so the word never drops below 4.5:1.
- **Checkbox.** `14×14`, with `accent-color: var(--accent)`.
- **Bulk bar.** `48px` high, on `--bg-card` with a `--hairline` rule at the top. It shows the selection count (`0.8rem`/`700`, preceded by a `3×16 --accent` bar), the `Rename selected` and `Clear selection` buttons, the destination path in mono `--text-3`, and the keyboard legend. Below `1280px` the legend is dropped and the destination is shortened to `180px`: the actions keep their room.
- **Log drawer.** A strip under the table, on `--bg-sunken` with a `--hairline` rule at the top. The toggle is uppercase `0.72rem`/`700` with a caret that rotates `90deg` when the drawer is open; the count is mono. The last two entries stay visible while the drawer is closed. The open stream is at most `180px` high, and every line is a grid of an `84px` timestamp and the message, in mono at `0.74rem`, with the kind as an uppercase `--text-3` prefix and the message coloured by its type.
- **Buttons.** `0.8rem`/`600`, padding `7px 13px`, radius `--radius-sm`, on `--bg-sunken` with a `--control-border`; on hover the fill becomes `--bg-chip` and the border `--control-border-hover`. The primary button takes the `--accent` fill with the `--bg-app` text and turns to `--accent-2` on hover. The quiet button is transparent with a `--hairline` border; the warning and the error buttons are transparent with a `0.5` alpha border of their state colour and gain a `0.08` alpha fill on hover. A disabled button drops to `0.45` opacity and stops the pointer.
- **Inputs.** `--bg-sunken` with a `--control-border`, radius `--radius-sm`, `9px 11px` of padding, `0.84rem`. The border turns `--control-border-hover` on hover and `--accent` on focus; the placeholder is `--text-3`. The switch is a `14×14` checkbox with a text label.
- **Settings pane.** A scrolling body over a `--bg-sunken` background, with a grid of at least `320px` columns. A panel is `--bg-card` with a `--hairline` border, radius `--radius`, and `16px 18px` of padding. The uppercase `--text-3` labels are at `0.68rem`, the hints at `0.72rem` with a `1.6` line height, and the tokens inside the hints are mono in `--accent`. The `Save changes` action sits in a sticky footer of the pane, on `--bg-card`, next to the fields it saves.
- **Modals.** A fixed backdrop at `rgba(12, 16, 19, 0.78)`, a `460px` box (`620px` when wide) on `--bg-card` with a `--hairline` border, radius `--radius` and the only shadow of the interface. The facts panel and the error list are wells on `--bg-sunken`. The actions are right-aligned, in a grid of two or three columns for the session dialog.
- **Focus.** `:focus-visible` draws a `2px` ring in `--focus` with a `2px` offset and a `4px` `--bg-app` halo. The ring colour is never a state colour, so the focus is never confused with the selection.
- **Utilities.** `.sr-only` hides a label visually while keeping it for the screen readers; `.mono` switches to the mono family with tabular numerals; the scrollbars are thin, with a `--control-border` thumb over `--bg-app`.

## Offline font note

`frontend/src/style.css` imports Outfit and JetBrains Mono from Google Fonts with a single `@import` at the top of the file; `frontend/index.html` links nothing, so the stylesheet is the only place the families are named. Artboards cannot load remote fonts, so they use the equivalent system stacks:

| Role | Stack |
| --- | --- |
| Sans | `system-ui, -apple-system, "Segoe UI", Roboto, "Helvetica Neue", Arial, sans-serif` |
| Mono | `ui-monospace, SFMono-Regular, "SF Mono", Menlo, Consolas, "Liberation Mono", monospace` |

The divergence is deliberate: the application keeps Outfit and JetBrains Mono, the artboards keep the system stack.

## Known gaps in the current interface

These are read from the current `frontend/src/App.svelte`. They are the gaps a next direction has to repair.

1. The proposed name cannot be edited in the table. The cell is a read-only field, because `ApplyRenaming` renames with the name the engine already stored; the only way to change a name is to change the naming template in the settings.
2. The engine reports no platform, no year, no provider and no confidence. Four of the eight columns are permanently `—`, and a note row repeats it at the bottom of every table.
3. The `conflict` filter chip is hardcoded to `0`, and the filter behind it matches no row: no row ever carries a conflict state.
4. The `Results` tab repeats the `Scan` tab. Both show the same filter row, the same table, the same log drawer and the same bulk bar; only the command strip and the metrics strip differ.
5. The keyboard legend advertises six shortcuts and only one of them exists. `⌘K` is bound; `/`, `↑`/`↓`, `↵`, `Alt X` and `⌘↵` do nothing.
6. `Rename selected` is disabled only when the table is empty, not when the selection is empty: pressed with nothing selected, it only writes a warning into the log.
7. The source folder is read-only. The path can only be chosen with the `Browse` button, never typed.
8. The command field only filters the table, although its placeholder and its hint both promise commands.
9. The destructive rename has no confirmation, no preview and no undo. It is deliberately out of this direction, but it is still a gap.
10. The progress is read twice: the status pill of the topbar shows `processed / total` and the metrics strip repeats it with the percentage.
11. The progress bar reports `aria-valuemax="0"` while the queue is still empty, so its accessible range collapses before the first file arrives.
12. A single file can only be renamed through the bulk action: there is no per-row rename.
13. The log keeps the last 100 lines in memory and drops the rest without telling the user.
