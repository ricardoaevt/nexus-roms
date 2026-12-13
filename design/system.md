# Design system — Nexus ROMs

Source of truth: `frontend/src/style.css` (the project's only design source) plus `frontend/index.html` for the fonts.
All values below were read from those files. Nothing here is invented.

Design source paths:

- `frontend/src/style.css`
- `frontend/index.html`

## Colors

| Token | Value | Usage |
| --- | --- | --- |
| `--bg-deep` | `#020617` | Page background, the deepest surface |
| `--bg-surface` | `#0f172a` | Secondary surface tone behind glass panels |
| `--primary` | `#5eead4` | Primary action, active state, progress fill start |
| `--primary-glow` | `rgba(94, 234, 212, 0.4)` | Glow around primary controls |
| `--secondary` | `#8b5cf6` | Secondary accent, gradient midpoint |
| `--secondary-glow` | `rgba(139, 92, 246, 0.3)` | Glow around secondary accents |
| `--accent` | `#f472b6` | Tertiary accent, gradient end |
| `--text-primary` | `#f8fafc` | Body and heading text |
| `--text-secondary` | `#94a3b8` | Labels, secondary metadata |
| `--text-muted` | `#475569` | Timestamps, disabled text |
| `--success` | `#2dd4bf` | Success state, applied rename |
| `--error` | `#fb7185` | Error state, failed rename |
| `--warning` | `#fbbf24` | Warning state, pause, quota pressure |
| `--glass-bg` | `rgba(15, 23, 42, 0.65)` | Panel background behind blur |
| `--glass-border` | `rgba(255, 255, 255, 0.08)` | Hairline borders, dividers |
| `--glass-border-light` | `rgba(94, 234, 212, 0.2)` | Border of the active element |
| `--inner-glow` | `inset 0 1px 1px 0 rgba(255, 255, 255, 0.05)` | Top inner highlight on panels |

Background gradients declared in the source: a radial teal wash at `0% 0%` (5% alpha, 40% radius) and a radial purple wash at `100% 100%` (8% alpha, 40% radius) over `--bg-deep`.

## Typography

| Token | Value | Usage |
| --- | --- | --- |
| `--font-sans` | `Outfit`, weights 300/400/600/700 | All interface text |
| `--font-mono` | `JetBrains Mono`, weights 400/500 | Filenames, log stream, statistics, version badges |

Font sizes declared in the source: `1.75rem` page title, `1.5rem` stat value and overlay title, `1.25rem` card title, `1.1rem` brand name, `0.9rem` body and buttons, `0.85rem` table body and console, `0.8rem` section labels, `0.75rem` field labels and table headers, `0.7rem` badges and metadata, `0.65rem` brand subtitle, `0.6rem` micro-labels.

Line height: `1.5` on `body`. Letter spacing: `-0.02em` on the brand name, `0.05em`–`0.1em` on uppercase labels.

## Spacing

| Token | Value | Usage |
| --- | --- | --- |
| `--space-1` | `0.25rem` | Icon gaps |
| `--space-2` | `0.5rem` | Tight label gaps, chip padding |
| `--space-3` | `0.75rem` | Field label gap, checkbox gaps |
| `--space-4` | `1rem` | Standard gap inside a panel, table cell padding |
| `--space-5` | `1.25rem` | Logo gap, card header gap |
| `--space-6` | `1.5rem` | Card inner gap, panel padding |
| `--space-7` | `2rem` | Card padding, content padding, grid gap |
| `--space-8` | `2.5rem` | Nav and footer padding |
| `--space-9` | `3rem` | Settings column gap |

## Radius

| Token | Value | Usage |
| --- | --- | --- |
| `--radius-sm` | `10px` | Progress bar, version badge |
| `--radius-md` | `12px` | Inputs, buttons, stat cards, tab container inner item |
| `--radius-lg` | `14px` | Tab container |
| `--radius-xl` | `16px` | Table container, stat card |
| `--radius-2xl` | `20px` | Console, progress section, modal |
| `--radius-pill` | `9999px` | Status badges, progress track |

## Shadows

| Token | Value | Usage |
| --- | --- | --- |
| `--shadow-panel` | `0 20px 40px -20px rgba(0, 0, 0, 0.5)` | Card elevation |
| `--shadow-primary` | `0 8px 20px -6px var(--primary-glow)` | Primary button resting |
| `--shadow-primary-hover` | `0 12px 24px -6px var(--primary-glow)` | Primary button hover |
| `--shadow-tab` | `0 4px 12px rgba(0, 0, 0, 0.2)` | Active tab |
| `--shadow-modal` | `0 32px 100px rgba(0, 0, 0, 0.85)` | Modal elevation |
| `--shadow-logo` | `0 0 10px var(--primary-glow)` | Logo glow |

## Motion

| Token | Value | Usage |
| --- | --- | --- |
| `--ease-standard` | `cubic-bezier(0.4, 0, 0.2, 1)` | Tabs, inputs, generic transitions |
| `--ease-spring` | `cubic-bezier(0.175, 0.885, 0.32, 1.275)` | Button press and hover lift |
| `--duration-fast` | `0.15s` | Modal backdrop fade |
| `--duration-base` | `0.2s` | Modal entrance, active tab |
| `--duration-slow` | `0.3s` | Tabs, inputs, buttons, log row entrance |
| `--duration-shimmer` | `2s linear infinite` | Progress bar gradient shimmer |
| `--duration-spin` | `1s linear infinite` | Busy spinner rotation |

Reduced motion: the source declares **no** `prefers-reduced-motion` block. Every artboard must add one, so the shimmer, the spinner and the log entrance stop under `reduce`.

## Component rules

- Panels are `--glass-bg` with `backdrop-filter: blur(16px)`, a `--glass-border` hairline and `--radius-2xl` (24px on cards).
- The card title is marked with a 4px `--primary` bar drawn before the text.
- Primary buttons are a `--primary` gradient with `--bg-deep` text; ghost buttons are `rgba(255,255,255,0.05)` with a hairline border.
- Inputs are `rgba(0,0,0,0.3)` with a 1px hairline; focus shifts the border to `--primary` and lifts the shadow.
- Tables use a 1px `--glass-border` header rule, `--text-secondary` uppercase headers at `0.7rem`, and `--font-mono` at `0.75rem` for original filenames.
- The results table is the primary work surface: original filename in mono, proposed name in `--primary`, a success check and an error cross as the state cue (never color alone).
- Feedback states are `--success` (applied), `--error` (failed) and `--warning` (paused, quota pressure). Every state also carries a text label.
- Focus is not styled in the source. Artboards must define a visible focus ring that is distinct from the selected state.

## Offline font note

`frontend/src/style.css` imports Outfit and JetBrains Mono from Google Fonts, and `frontend/index.html` links the same. Artboards cannot load remote fonts, so they use the equivalent system stacks:

| Role | Stack |
| --- | --- |
| Sans | `system-ui, -apple-system, "Segoe UI", Roboto, "Helvetica Neue", Arial, sans-serif` |
| Mono | `ui-monospace, SFMono-Regular, "SF Mono", Menlo, Consolas, "Liberation Mono", monospace` |

## Known gaps in the current interface

These are the defects direction 01 repairs; every direction should avoid them.

1. The busy overlay hides the live table it fills.
2. Metadata at `0.6rem`–`0.7rem` in all caps is too small and too dim.
3. Tabs, card titles and buttons all compete at the same emphasis level.
4. English chrome, Spanish hints and Spanish log lines in the same screen.
5. The destructive rename has no confirmation, no preview and no undo.
6. The results table has no search, filter or sort.
7. Settings are isolated in one oversized card with the save action far from the fields.
8. Credential fields never say whether a value is stored.
9. Progress exposes no error count, quota state or throughput.
10. The console duplicates the status bar; the footer shows runtime versions instead of actionable state.
11. The fixed 380px sidebar takes width away from the table.
