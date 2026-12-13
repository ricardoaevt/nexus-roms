# Nexus ROMs — interface redesign directions

Ten clear alternatives for the Nexus ROMs desktop interface, each as a self-contained design artboard, so the user can pick the direction to implement. One direction repairs the interface that already exists.

## Specs

### S1 — Request (verbatim)

> quiero cambiar el diseño. dame 10 propuestas (imagenes de diseño) que cambien la interface. procura que cumplan reglas de ux/ui. una de las propuestas que sea arreglar el diseño que ya existe.

Derived requirements:
- Exactly 10 design proposals, delivered as visual artboards.
- The interface must change: a different layout or interaction model, not only new colors.
- Every proposal must obey UX/UI rules (hierarchy, contrast, feedback, states, accessibility).
- Exactly one proposal repairs the existing design.
- The user chooses one later; this turn produces the proposals only.

### S2 — Hard constraints for every artboard

Every artboard is one self-contained HTML file under `design/interface-directions/`, named `NN-<kebab-name>.html`.

- Inline CSS, JS and SVG only. No external URLs, no CDNs, no remote fonts, no images. System font stacks only.
- Realistic content for this product (the dataset in "Content model"). No lorem ipsum, no "Item 1".
- Accessible markup: semantic elements and landmarks (`header`/`nav`/`main`/`aside`/`table`), WCAG AA contrast for text (4.5:1) and UI boundaries (3:1), visible focus rings that differ from selection, labelled controls, keyboard access to every essential action, `prefers-reduced-motion` respected.
- Show real states, not only the happy path: empty, loading, error, conflict, success.
- Use the project tokens from `design/system.md` unless the direction explicitly calls for a different palette (artboards 08 and 09 change the palette on purpose).
- Each artboard states its own tradeoff in the manifest (`design.json`) and in a short caption block inside the artboard.
- Do not implement: no `wailsjs` imports, no live backend. These are static mockups.

### S3 — Direction 01: Repair the current design (`01-legacy-fix.html`)

Keep the recognizable dark cyber/glass language of the current app, but fix what is broken. The existing problems this direction must answer:

1. The `ENGINE ACTIVE` overlay covers the whole window during a run, hiding the live table it is populating.
2. Metadata is set at 0.6–0.75rem in all caps (≈10px), too small and too low contrast.
3. Three competing emphasis levels (all-caps tab labels, all-caps card titles, all-caps button labels) leave no hierarchy.
4. The UI mixes English chrome with Spanish hints and Spanish log messages.
5. `RENAME SELECTED` rewrites files on disk with no confirmation, no preview and no undo.
6. The results table has no search, filter or sort, so a 2,000-file library is unusable; bulk select is the only control.
7. Settings live in a separate tab inside one oversized card, with the only save action in the header, far from the fields.
8. Credential fields give no sign of whether a credential is already stored, and no way to reveal it.
9. Progress shows only processed/total: no error count, no quota state, no throughput.
10. The console duplicates the status bar while the footer reports runtime versions instead of anything actionable.
11. The fixed 380px sidebar steals width from the table, which is the primary work surface.

Structural change: the start controls become a top action bar, the table becomes the dominant surface, the analytics collapse into a compact strip, and the console becomes a collapsible drawer. Tradeoff: keeps the product's identity, so it is the least radical change; the two-column structure survives in a smaller form.

### S4 — Direction 02: Rail and inspector (`02-rail-inspector.html`)

Vertical icon rail on the left (Scan, Results, Settings), dense results table in the centre, 320px inspector on the right showing the selected ROM: cover placeholder, metadata, confidence, the proposed name broken into template tokens, and Accept / Reject. Visual strategy: neutral slate dark, one indigo accent, 13px dense rows, hairline separators, no glass. Tradeoff: best per-item decision support, but the inspector competes with the table for width on smaller windows.

### S5 — Direction 03: Command bar (`03-command-bar.html`)

A single command/search bar on top with a `⌘K` affordance, filter chips for the result set, a dense sortable table with inline editing of the proposed name, a persistent bulk action bar at the bottom, and keyboard shortcuts for every common action. Visual strategy: maximum contrast dark, monospaced numerics, almost no chrome. Tradeoff: fastest for an expert with a keyboard, hostile to a first-time user.

### S6 — Direction 04: Guided steps (`04-stepper-wizard.html`)

A four-step flow — 1 Choose folder, 2 Identify, 3 Review, 4 Apply — with a stepper header, one job per screen, a large single primary action, and an explicit summary plus confirmation before the destructive apply. Visual strategy: warm light neutral, one blue accent, generous type and spacing, calm. Tradeoff: lowest cognitive load and the safest rename step, but more clicks for an expert and no global view of the collection.

### S7 — Direction 05: Cover gallery (`05-cover-gallery.html`)

A browsable grid of ROM tiles with cover art placeholders, platform and region chips, multi-select, and a bulk rename bar pinned to the bottom. Visual strategy: dark shell so the artwork carries the colour, card grid, three to four columns. Tradeoff: the most delightful and the most retro-flavoured, but art is missing for many ROMs and comparing names is slower than in a table.

### S8 — Direction 06: Side-by-side review (`06-diff-review.html`)

A review surface built around the rename decision: original name on the left, proposed name on the right, changed tokens highlighted, per-row Accept / Reject, a summary bar counting pending, accepted and conflicts, and A/R shortcuts. Visual strategy: split panes with a vertical rule, amber for changes, green for applied, red for conflicts. Tradeoff: makes every rename an explicit, auditable decision, but needs both panes wide and is slower than a bulk accept.

### S9 — Direction 07: Operations panel (`07-ops-dashboard.html`)

A monitoring-first surface: a KPI row (processed, pending, errors, matches), a throughput chart, per-provider monthly quota meters with days remaining, and an activity feed. Visual strategy: NOC console, teal and amber on near-black, grid of tiles. Tradeoff: the best answer to "how is the run going and how much quota is left", but it pushes the rename task below the fold.

### S10 — Direction 08: Light and legible (`08-light-paper.html`)

The same workflow re-laid-out in a light, near-white, high-legibility theme: 16px body text, strong focus rings, one blue accent, generous spacing, hairline table rules, no glass and no glow. Visual strategy: paper-like light surfaces, restrained colour used only for state. Tradeoff: maximum legibility and calm, but it drops the gaming identity the current product trades on.

### S11 — Direction 09: Console first (`09-console-first.html`)

The live log stream as the hero surface in monospace, with results docked as a bottom table and the session controls as a compact command strip. Visual strategy: phosphor green and amber on deep black, subtle glow, terminal grid, no rounded cards. Tradeoff: the strongest identity for the retro audience and the best live feedback, but long filenames wrap badly and metadata is hard to scan.

### S12 — Direction 10: Focus queue (`10-focus-queue.html`)

One ROM at a time: a large centred card with the original name, the proposed name broken into editable token chips, a confidence meter and the key metadata, driven by Approve / Skip / Undo shortcuts, with session progress pips and a small stats corner. Visual strategy: deep neutral background, one accent, maximum whitespace. Tradeoff: the most careful review for hundreds of files, but no overview, so triage of a mixed batch is slow.

### S13 — Design system sync

The project has one design source: `frontend/src/style.css`. A system board must exist before the artboards: `design/system.md` records the tokens found in that file and `design/system.html` renders them at 1440px. Artboards follow those tokens, except artboards 08 and 09, which deliberately change the palette and say so in their caption.

## Content model

Use these values consistently across the artboards. They are the real data of Nexus ROMs.

Product: **Nexus ROMs** — Wails v2 + Svelte desktop app that identifies and renames a retro game collection using ScreenScraper and TheGamesDB.

App chrome strings: `Scan`, `Results`, `Settings`, `Start engine`, `Pause`, `Resume`, `Stop`, `Rename selected`, `Apply`, `Save changes`, `Choose folder`, `System status: Idle`.

Results dataset (12 rows of a 2,048-file library, 8 processed so far):

| Original filename | Proposed name | Platform | Region | Year | Provider | Confidence | State |
| --- | --- | --- | --- | --- | --- | --- | --- |
| `Super Mario Bros. (World) [!].nes` | `Super Mario Bros. (World) (1985).nes` | NES | World | 1985 | ScreenScraper | 98% | identified |
| `Sonic The Hedgehog 2 (USA, Europe).md` | `Sonic The Hedgehog 2 (USA, Europe) (1992).md` | Genesis | USA, Europe | 1992 | ScreenScraper | 95% | identified |
| `Final Fantasy VII (USA) (Disc 1).7z` | `Final Fantasy VII (USA) (1997).7z` | PlayStation | USA | 1997 | TheGamesDB | 91% | conflict |
| `Pokemon - Red Version (USA, Europe) (Rev 1).gb` | `Pokémon - Red Version (USA, Europe) (1996).gb` | Game Boy | USA, Europe | 1996 | ScreenScraper | 99% | identified |
| `Zelda II - The Adventure of Link (USA).nes` | `Zelda II - The Adventure of Link (USA) (1987).nes` | NES | USA | 1987 | ScreenScraper | 97% | identified |
| `Castlevania - Symphony of the Night (USA) (v1.0).zip` | `Castlevania - Symphony of the Night (USA) (1997).zip` | PlayStation | USA | 1997 | TheGamesDB | 88% | identified |
| `Chrono Trigger (USA) (Rev A).sfc` | `Chrono Trigger (USA) (1995).sfc` | SNES | USA | 1995 | ScreenScraper | 96% | identified |
| `Tetris (World) [!].nes` | `Tetris (World) (1989).nes` | NES | World | 1989 | ScreenScraper | 94% | identified |
| `Mega Man 2 (USA).nes` | `Mega Man 2 (USA) (1988).nes` | NES | USA | 1988 | TheGamesDB | 89% | identified |
| `Donkey Kong Country 2 (USA) (Rev A).sfc` | `Donkey Kong Country 2 (USA) (1995).sfc` | SNES | USA | 1995 | ScreenScraper | 97% | identified |
| `Street Fighter II Turbo (USA) (Rev B).sfc` | `Street Fighter II Turbo (USA) (1993).sfc` | SNES | USA | 1993 | ScreenScraper | 92% | identified |
| `Metal Gear Solid (USA) (Disc 1).zip` | `Metal Gear Solid (USA) (1998).zip` | PlayStation | USA | 1998 | TheGamesDB | 81% | error |

Conflict reason: `Final Fantasy VII (USA) (Disc 1).7z` — `target file already exists in the destination folder`.
Error reason: `Metal Gear Solid (USA) (Disc 1).zip` — `file is locked by another process`.

Template tokens in use: `{Name}`, `{Region}`, `{Year}`, `{Company}`, `{Developer}`, `{Genre}`, `{Players}`, `{Rating}`, `{RomType}`, `{Hash}`, `{Languages}`.

Metrics: `2,048` files in library, `8` processed, `1` pending, `1` error, `9` identified, `67%` complete, `4.2 files/s` throughput.
Quotas: ScreenScraper `148 / 200` this month, TheGamesDB `62 / 1,000` this month.
Config keys: `naming_template` = `{Name} ({Region})`, `worker_count` = `4`, `requests_per_second` = `4`, `max_attempts` = `3`, `quota_limit_screenscraper` = `200`, `quota_limit_thegamesdb` = `1000`, `search_by_hash`, `search_by_name`.

Log lines (realistic):
- `[12:04:41] scanning /home/lenovomint/ROMs/Nintendo`
- `[12:04:42] 2,048 files queued · 4 workers`
- `[12:04:43] hash match · Super Mario Bros. (World) [!].nes`
- `[12:05:02] quota check · ScreenScraper 148/200`
- `[12:05:19] name match · Pokemon - Red Version (USA, Europe) (Rev 1).gb`

Footer/version strings of the current app (used only by artboard 01): `CORE: WAILS 2.0`, `RUNTIME: GO + SVELTE`, `v1.2.0-ELITE`.

## Tasks

- T1 | S13 | inline | design/system.md + design/system.html (design system sync)
- T2 | S3 | inline | 01-legacy-fix.html
- T3 | S4 | worker | 02-rail-inspector.html
- T4 | S5 | worker | 03-command-bar.html
- T5 | S6 | worker | 04-stepper-wizard.html
- T6 | S7 | worker | 05-cover-gallery.html
- T7 | S8 | worker | 06-diff-review.html
- T8 | S9 | worker | 07-ops-dashboard.html
- T9 | S10 | worker | 08-light-paper.html
- T10 | S11 | worker | 09-console-first.html
- T11 | S12 | worker | 10-focus-queue.html
- T12 | S1 | inline | design.json manifest, canvas open, contact sheet

## Log

- L1 (user): "quiero cambiar el diseño. dame 10 propuestas (imagenes de diseño) que cambien la interface. procura que cumplan reglas de ux/ui. una de las propuestas que sea arreglar el diseño que ya existe."
- L2 (decision): the design source of the project is `frontend/src/style.css`; `design/system.md` and `design/system.html` are created first (T1) and every artboard follows those tokens, except artboards 08 and 09 which change the palette on purpose.
- L3 (decision): the 10 directions differ in structure and visual strategy, not only in colour — repair, rail+inspector, command bar, stepper, gallery, diff, operations panel, light, console, focus queue.
- L4 (evidence): the current interface problems listed in S3 were read from `frontend/src/App.svelte` and `frontend/src/style.css`.
- L6 (commit): work unit committed as `89c4770` on `feat/robustez-roms` — 14 files, 8,006 authored lines. The unit exceeds the ~400-line review slice on purpose: the ten artboards are only meaningful together with the system board and the manifest that names them. Delivery shape when publishing is still open: either one PR carrying the whole set, or a chained split (system board + `01` as the anchor PR, then `02`-`10` grouped by shared structure). The user's pending edits to `README.md` and `docs/api/wails-bindings.md` were deliberately left unstaged and untouched.
- L7 (chosen): the applied direction is `11-command-bar-focus-palette.html` — direction 03's command-bar layout with direction 10's palette — registered as the chosen artboard in `design/interface-directions/design.json` and implemented in `frontend/src/App.svelte` and `frontend/src/style.css` under the feature document `odd/tasks/implement-command-bar-focus-palette.md`. The other ten artboards remain alternatives, not part of the implementation.
- L8 (chosen): the applied direction changed to `12-rail-inspector-focus-palette.html` — direction 02's rail and inspector with the same palette of direction 10 — when the user pointed at the Rail and inspector artboard on the canvas. Artboard 11 stays as the record of the previous unit, and the feature document `odd/tasks/implement-command-bar-focus-palette.md` was reopened with the structure requirement of S3 rewritten.
