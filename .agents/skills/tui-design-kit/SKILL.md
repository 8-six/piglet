---
name: "tui-design-kit"
description: "Design kit for terminal UIs: principles, computed color tokens, glyph sets, surfaces, states, motion, every common component and screen pattern, keyboard map and a screen review checklist. Use when designing, building or reviewing how a TUI looks and behaves."
---

# TUI design kit

The kit is a visual standard, not a library guide. Three inputs drive everything: the terminal background, one accent
color (the app's brand color, or the kit default) and the user's icon setting. A reference Go package (`tuikit`:
`theme`, `glyph`, `style`, `ui`, `cmd/gallery`) implements it on Lip Gloss v2; when it is present in the project, use
its tokens and components instead of hand-picked styles.

## Principles

1. One accent color, and it means "here": primary action, focus, cursor, active tab. Nothing else is accent.
1. Hierarchy by weight, then color, then case. The terminal has one font size.
1. Space before borders. Borders are for overlays, the focused dense panel and dashboards.
1. Exactly one focus indicator per screen: the accent focus bar `▌` on the left edge, or the accent fill on the focused
   button.
1. Never color alone: every state also has a glyph, a word or an attribute. Must work with `NO_COLOR=1`.
1. The user's terminal wins: read the real background, respect the color profile, fall back to the 16 ANSI colors.
1. Stable layout: focus, hover and selection never change any size.
1. Keyboard first: everything the mouse does has a key, and the key is on screen.

## Grid and spacing

- Unit is the cell; 1 line of vertical space weighs like 2 columns.
- Scale: Space1 = 1 (glyph to label, inline padding), Space2 = 2 (panel and button padding, button gap, help item gap),
  Space3 = 3 (groups), Space4 = 4 (nested indent, panels without a rule). 1 line between blocks; dialogs pad 1 line, 2
  columns.
- Screen margin: 1 column in Compact, 2 in Regular and Wide; no vertical margin.
- Text left, numbers right. Running text stops at 80 columns.
- Breakpoints: Compact < 60 cols (one column, labels above values, stacked screens), Regular 60–119 (list + detail, list
  35–40%), Wide ≥ 120 (three panes). Short < 20 lines: one-line header, help hidden behind `?`. Below 40x10 show only a
  centered "terminal too small" message with current and minimum size.

## Type

| Role           | Style                                                          |
| -------------- | -------------------------------------------------------------- |
| Title, Heading | bold, `text`                                                   |
| Label          | bold, `text.muted`; CAPS only for group labels                 |
| Body           | `text`                                                         |
| Muted          | `text.muted` (Faint without color)                             |
| Subtle         | `text.subtle`, placeholders and hints a label already explains |
| Disabled       | `text.disabled`                                                |
| Link           | `accent.text`, underlined                                      |
| Code           | `text` on `surface`                                            |
| Kbd            | `accent.text`, bold                                            |
| Match          | `warning`, bold, underlined                                    |

- Attributes: bold, underline, reverse everywhere; faint for muted without color; italic only for non-essential text;
  strikethrough only with words that say the same; never blink.
- Writing: sentence case; buttons are verbs ("Deploy", "Roll back"), never "OK"; messages say what happened, then what
  to do; numbers with units; relative recent dates; truncate text at the end and paths in the middle with `…`.

## Color tokens

All tokens are computed in OKLCH and solved against WCAG contrast targets versus the surface they sit on, by bisecting
lightness toward the text side while keeping hue and chroma; out-of-gamut colors lose chroma only; targets carry 1%
margin for 8-bit rounding. Neutrals take the background's own hue and chroma when its chroma > 0.015, otherwise a
0.012-chroma tint of the accent.

| Token           | Use                                                         | Target (high contrast)                                                                                                                                         |
| --------------- | ----------------------------------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `base`          | terminal background, never painted                          | input                                                                                                                                                          |
| `surface`       | fields, code, status bar, raised panel                      | 1.12 (1.2)                                                                                                                                                     |
| `hover`         | row under mouse, unfocused list cursor, editor current line | 1.22 (1.35)                                                                                                                                                    |
| `overlay`       | dialog, menu, palette, toast, tooltip                       | 1.32 (1.5)                                                                                                                                                     |
| `border`        | rules and borders between areas                             | 1.55 (2.2)                                                                                                                                                     |
| `border.strong` | overlay border, focused dense panel                         | 3.0 (4.5)                                                                                                                                                      |
| `text`          | body and titles                                             | 12 (15)                                                                                                                                                        |
| `text.muted`    | secondary                                                   | 5.0 (7.0)                                                                                                                                                      |
| `text.subtle`   | placeholder, hint                                           | 3.2 (4.5)                                                                                                                                                      |
| `text.disabled` | unavailable                                                 | 2.2 (3.0)                                                                                                                                                      |
| `accent`        | focused button fill, focus bar, cursor, spinner             | 3.0; the brand color is kept unchanged when it already passes                                                                                                  |
| `accent.text`   | links, active tab, key names                                | 4.5                                                                                                                                                            |
| `on.accent`     | text on `accent`                                            | 4.5 against `accent`; pick near-white or near-black, move the fill's lightness if neither passes, keep the fill ≥ 3.0 on base, prefer the smallest brand shift |
| `selected`      | focused list cursor, text selection                         | 1.4 (1.6), chroma ≤ 0.05 at the accent hue                                                                                                                     |

- Default accent: OKLCH(0.68, 0.15, 285).
- Status hues: success 150, warning 75, danger 27, info 235. Foreground chroma = accent chroma clamped to 0.09–0.15,
  preferred L 0.76 dark / 0.52 light, solved to 4.5 against its status background. Status background: same hue, chroma ≤
  0.05, 1.3 against base. Always with glyph `✓ ▲ ✗ ◆`.
- Data: 8 categorical series starting at the accent hue, +45° each, chroma 0.13, ≥ 3.0 on base, used in order (group the
  rest as "other"). Sequential ramp: 5 OKLab steps from `surface` to `accent`; zero is an empty cell. Diverging: danger
  negative, success positive, zero subtle.
- When a target is unreachable (mid-grey background), the token goes to the extreme.

## Themes

| Theme         | When                                                         | Rule                                                                                                                                                                                                                            |
| ------------- | ------------------------------------------------------------ | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Derived       | 256 colors or more (default)                                 | computed as above, surfaces painted                                                                                                                                                                                             |
| High contrast | user choice                                                  | stricter targets                                                                                                                                                                                                                |
| ANSI          | 16 colors, or user choice                                    | the terminal's 16 colors; nothing painted; selection = reverse; muted = faint; buttons get brackets; accent blue (or the app's ANSI pick), success green, warning yellow, danger red, info cyan, border and subtle bright black |
| Mono          | `NO_COLOR`, `TERM=dumb`, non-terminal output, or user choice | no color; bold, underline, reverse and glyphs only                                                                                                                                                                              |

- The detected profile always beats the preference: never ship a derived palette downsampled to 16 colors.
- Expose `theme = auto | derived | high-contrast | ansi | mono` and `accent = #rrggbb` in config and flags.
- Color rules: one accent-filled area per screen; `accent.text` only for clickable or active things; status colors only
  for status; paint only surface tokens, never base; gradients only in data.

## Glyphs

- Default Unicode; Nerd Font only when the user enables it (app env var or config), because the terminal cannot report
  the font; ASCII for terminals without Unicode.
- Unicode set: status `✓ ▲ ✗ ◆`, bullet `•`, dot `●`, prompt `›`, pointer and focus bar `▌`, disclosure `▾ ▸`, checkbox
  `■ □`, radio `◉ ○`, switch `━●` / `○━`, arrows `↑ ↓ ← →`, separator `·`, scrollbar `│ ┃`, braille spinner, blocks
  `▁…█`, eighths `▏…█`, heat cells `■ □`, rounded border, rule `─`.
- ASCII set: `+ ! x i`, `*`, `>`, focus bar `|`, `v >`, `[x] [ ]`, `(*) ( )`, `-o o-`, `^ v < >`, `|`, `| #`, `| / - \`,
  `# .`, `+-+`, `-`.
- Every one-cell glyph must measure one cell. No emoji, ever. A Nerd icon always precedes its label, never replaces it.

## Surfaces and layers

- Layers: base (content), surface (fields, code, status bar, side panel), hover/selected (interaction), overlay (dialog,
  menu, palette, toast, tooltip).
- Minimal look (default): panels separated by a `│` rule in `border` or 4 columns of space; the focused panel shows its
  title in `accent.text` with the focus bar; no layout shift.
- Dense look (dashboards, 6+ panels): thin `border` frame with the title in the top edge; focused panel frame turns
  `accent`.
- Overlays: rounded `border.strong` frame, `overlay` fill (border cells painted too), padding 1 line × 2 columns (menus
  0 × 1). Repaint the overlay background after every inner style reset so no holes show.
- Behind a modal, redraw the screen dimmed (all text `text.disabled`, no fills). One modal at a time; toasts never take
  focus; opening a modal closes menus.

## States

| State                  | Derived                                  | ANSI                       | Mono            |
| ---------------------- | ---------------------------------------- | -------------------------- | --------------- |
| Hover                  | `hover` fill                             | bold                       | bold            |
| Focus                  | accent bar; button gets accent fill      | accent bar; button reverse | bar, reverse    |
| Cursor, focused list   | `selected` fill, bold, bar               | reverse, bar               | reverse, bar    |
| Cursor, unfocused list | `hover` fill, no bar                     | bold                       | bold            |
| Marked                 | `■` in `accent.text`                     | same                       | mark            |
| Active (tab, filter)   | `accent.text` bold, accent underline     | same                       | bold, underline |
| Disabled               | `text.disabled`, no bold                 | faint                      | faint           |
| Loading                | accent spinner beside label, or skeleton | same                       | spinner         |
| Error                  | bar in `danger` + `✗` message below      | same                       | `x` message     |
| Read-only              | no prompt, plain value                   | same                       | same            |

- Every disabled control shows why; hide instead when the user can do nothing about it.

## Motion

- Spinner frame every 80 ms, shown only after 150 ms of waiting. Progress redraws at most 10/s.
- Toasts: info and success 4 s, warning 8 s, errors stay until dismissed.
- No layout animation, slides or fades. Springs only for a value the user is watching, critically damped.
- A reduce-motion setting turns spinners into a static `…` and stops auto-updates faster than 1/s. Never blink.

## Components

| Component                | Spec                                                                                                                                                                                                                                                                                                                                                      |
| ------------------------ | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Button                   | 1 line, padding 0×2. Primary `accent.text` bold on `surface`; Secondary `text` on `surface`; Ghost `text.muted` no fill; Danger `danger` on `surface`. Focused: `on.accent` bold on `accent` (Danger: on `danger`). Disabled: `text.disabled`. Without fills: `[Label]`, focus reverse. Primary last (right); destructive dialogs focus Cancel first      |
| Text field               | label above (Compact) or left, right-aligned (Regular); focus bar, prompt `›`, value on a `surface` strip sized to the expected value; focus: label and prompt `accent.text`; error: bar `danger`, `✗ message` below, validate on blur or submit; placeholder is an example, never the label; password `•` with reveal key; units inside, muted           |
| Editor                   | gutter right-aligned, digits+1 wide, `text.subtle`, current number `text`, `│` rule; current line `hover`; selection `selected`; soft-wrap `↪`; mode in the status bar accent block                                                                                                                                                                       |
| Composer                 | bottom, grows 1→8 lines then scrolls, `surface` strip, focus bar, placeholder; hint `enter send · alt+enter newline` subtle; `shift+enter` only when the terminal confirms keyboard enhancements; attachments as badges above; counter muted → warning at 90% → danger over                                                                               |
| Checkbox, radio, switch  | mark `accent.text` when on, `text.subtle` when off; radio for ≤ 5 options; switch acts immediately and always shows "on"/"off"; focus bar + bold label; `space` toggles                                                                                                                                                                                   |
| Select                   | field with `▾`; opens an overlay menu below (above if no room), filter when > 7 options; `esc` closes unchanged                                                                                                                                                                                                                                           |
| List                     | bar column + 1 padding; optional muted second line; filter with `/`, matches in Match, count in title; scrollbar only when needed; keep 2 rows of context; group headers as Labels; empty state, never blank                                                                                                                                              |
| Table                    | CAPS muted bold header, no fill or rule; 2-column gaps; text left, numbers right; no zebra or row rules; sort arrow; hide low-priority columns right to left with "N more columns"; status cells glyph + word                                                                                                                                             |
| Tree                     | 2-column indent; `▸ ▾` subtle; guides `├─ └─` only beyond 3 levels; `→` open, `←` close or parent; collapsed nodes show child count                                                                                                                                                                                                                       |
| Tabs                     | active `accent.text` bold with `━` accent underline over a `─` border track; inactive muted; `1`–`9`, `[` `]`; switch to a side list beyond 6 tabs                                                                                                                                                                                                        |
| Breadcrumb               | earlier parts muted, current bold, `·` subtle; Compact shows last two with `…`                                                                                                                                                                                                                                                                            |
| Collapsible              | disclosure, Heading title, muted summary always visible; focus: accent mark and `accent.text` title; content indented 4; opening never moves content above                                                                                                                                                                                                |
| Badge, chip              | lowercase, tone fg on status bg, padding 1; without fills glyph + word in tone color; removable chip ends with `×`; max 3 per line                                                                                                                                                                                                                        |
| Inline message, banner   | glyph + text in tone color under its subject; banner is one full-width status-bg line at the top with an action key, for lasting conditions, max one                                                                                                                                                                                                      |
| Toast                    | top right, 2 cols in, 1 line under header, 36–48 wide; left `▌` in tone, glyph + bold title, muted body, `overlay` fill; max 3 stacked; never focused; action keys written in the text                                                                                                                                                                    |
| Dialog                   | 40–64 wide, centered, one third down (Compact: full width − 2); title is the question with its object; body is the consequence; buttons right, primary last; strong confirmation types the object's name; `esc` cancels, `enter` presses the focused button                                                                                               |
| Menu, popover            | label left, key right subtle; dangerous item last after a rule, in `danger`; cursor `selected`; opens beside its trigger, flips if no room                                                                                                                                                                                                                |
| Command palette          | `ctrl+k` (or `:`), 50–70 wide, one fifth down; fuzzy matches in `accent.text`; recents first; disabled items stay visible with the reason                                                                                                                                                                                                                 |
| Tooltip                  | one line on `overlay`, after 500 ms hover or on the item's help key; never the only place for information                                                                                                                                                                                                                                                 |
| Side panel, drawer       | side panel 28–40 cols on `surface` or behind a rule, gone in Compact; drawer from the right on `overlay` with `border.strong` left edge, 40–50% wide, `esc` closes                                                                                                                                                                                        |
| Header                   | one line: Title, muted context, global state on the right                                                                                                                                                                                                                                                                                                 |
| Status bar               | bottom line on `surface`; mode block `on.accent` bold on `accent`; muted items; counters and `?` right; short messages may sit there for 4 s                                                                                                                                                                                                              |
| Help                     | footer of the 4–6 keys of the current screen: key `text` bold, desc muted, `·` subtle; drop items from the end whole; `?` opens the full grouped overlay; context keys only when they apply                                                                                                                                                               |
| Scrollbar                | `│` track in `border`, `┃` thumb muted, proportional, min 1; hidden when everything fits; long lists also show "41–60 of 312"                                                                                                                                                                                                                             |
| Progress, meter, spinner | eighth-cell bar in `accent`, `─` track, fixed-width muted percent; meter tone by level (≤ 70% accent, ≤ 90% warning, above danger) with the number; spinner accent before the step text with "(2 of 5)"; elapsed time after 5 s                                                                                                                           |
| Skeleton                 | half-height `▀` blocks in `hover`, ragged lengths, for known structure after 300 ms; no shimmer                                                                                                                                                                                                                                                           |
| Empty state              | centered title saying what is missing, one muted line why, the key that fixes it; "no results" is a separate state with `esc clear filter`                                                                                                                                                                                                                |
| Error state              | `✗` + danger title, cause in one sentence, muted details, keys `r retry · c copy details · esc back`; fatal errors restore the terminal and print plain text with the log path                                                                                                                                                                            |
| Charts                   | sparkline of blocks with label and current value; horizontal bars with one shared scale (default for categories); line charts in braille, ≤ 4 series, 3–5 y ticks, 3–6 x labels subtle; heatmap cells from the ramp with a less/more legend; legend `●` + muted name in series order; no pie, no 3D, bars start at zero, exact values available somewhere |
| Log viewer               | time subtle, 4-letter level column (DEBU subtle, INFO info, WARN warning, ERRO danger bold), message `text`, key=value muted; "following" at the bottom, scrolling up pauses with "N new lines, G to follow"                                                                                                                                              |
| Diff                     | `+` lines success on success bg, `-` lines danger on danger bg, full width; old/new numbers subtle; hunk header info muted; changed words bold; side by side only in Wide                                                                                                                                                                                 |
| Markdown                 | H1 `accent.text` bold, H2 bold, H3 Label; code blocks on `surface` with language label subtle; quotes `│` border + muted; wrap ≤ 80                                                                                                                                                                                                                       |
| Chat, agent              | user message with accent bar (optional `surface`); assistant indented 2, no bar; tool calls as collapsed sections with status glyph and duration; "Thinking…" spinner in place of the next reply; timestamps subtle on the right in Regular and Wide                                                                                                      |
| Key-value                | muted keys in a column (longest + 4), values `text`, groups under Labels                                                                                                                                                                                                                                                                                  |
| Pagination               | `‹ 2 of 14 ›` muted with `[` `]` or pgup/pgdn; dots only up to 7 pages                                                                                                                                                                                                                                                                                    |
| Form                     | one field per line, aligned labels or labels above, groups with Labels, buttons bottom right; tab order top to bottom; mark optional fields "(optional)", not required ones; submit shows a spinner on the primary and makes fields read-only; long forms become a wizard                                                                                 |

## Screen patterns

- App shell: header (1 line), optional tabs (2), content (the only scrolling area), optional help (1), status bar (1).
- List + detail: list 35–40% (min 28 cols), rule, detail; `tab` switches focus; Compact stacks with `enter`/`esc`.
- Dashboard: dense look, 2–3 column grid, each panel one big number, a small chart and at most one context line; `enter`
  maximizes.
- Wizard: one step per screen, "Step 2 of 4" muted, optional `● ● ○ ○`; Back ghost, Next primary, last button is the
  action verb; summary before hard-to-undo results.
- Settings: categories left, fields right; switches apply at once, other edits show "Unsaved changes" and save with
  `ctrl+s`; leaving unsaved asks.
- Search: focused field on top, results update while typing (100–150 ms debounce for costly searches), count, matches
  highlighted; `↓` into results, `esc` clears then goes back.
- Chat: history above, composer pinned at the bottom; auto-scroll only if already at the bottom, otherwise "▼ new
  messages" above the composer.
- File browser: tree left, preview right (syntax, image when supported, key-value metadata), breadcrumb header, dotfiles
  subtle and toggled with `.`.
- Live logs: viewer full screen, filters as badges in the header, lines/s and follow mode in the status bar.
- Destructive confirm: danger dialog, focus on Cancel, consequence in the body, type-the-name for large irreversible
  actions, "u undo" toast for 8 s when undo exists.
- First run: welcome with name, one sentence, at most 3 setup steps; a text logo up to 6 lines is allowed only here;
  skippable with `esc`.
- Inline CLI output: no alt screen; one line per step with status glyph and duration, spinner on the current last line,
  summary at the end; no color when output is not a terminal.

## Keyboard and mouse

| Key                          | Action                                                  |
| ---------------------------- | ------------------------------------------------------- |
| `↑ ↓` / `k j`                | move                                                    |
| `← →` / `h l`                | close/open tree, switch pane, move in field             |
| pgup pgdn, `ctrl+u` `ctrl+d` | page, half page                                         |
| `g` `G`, home end            | top, bottom                                             |
| `enter`                      | open, confirm, press                                    |
| `space`                      | mark, toggle                                            |
| `tab` `shift+tab`            | next, previous focus                                    |
| `esc`                        | close overlay, clear filter, go back; never quits       |
| `/`                          | filter or search                                        |
| `ctrl+k` or `:`              | command palette                                         |
| `?`                          | full help                                               |
| `q`                          | quit (confirm if unsaved); a plain letter inside fields |
| `ctrl+c`                     | always quit                                             |
| `r`                          | refresh, retry                                          |
| `n` `e` `d`                  | new, edit, delete (with confirmation)                   |
| `1`–`9`                      | go to tab or pane                                       |

- Focused text fields own letters; only `esc`, `tab`, `enter` and `ctrl`/`alt` combos leave them.
- Avoid `ctrl+s`/`ctrl+q` as the only binding (flow control), `ctrl+h` (backspace) and `shift+` on non-letters.
- Mouse is optional: click mode, not all-motion, unless the app has real hover; click focuses and presses; wheel scrolls
  the pane under the pointer; click outside closes menus; double click only opens; keep a way to select text (shift-drag
  or a key that turns mouse off).

## Accessibility

- Token targets guarantee contrast; verify on dark, light and tinted backgrounds.
- No state by color alone; `NO_COLOR` and `TERM=dumb` give a complete mono theme.
- High-contrast theme and reduce-motion setting in config.
- A plain mode for screen readers: no alt screen, one prompt per line, non-interactive output when not a terminal.
- Nerd icons opt-in; ASCII set available; usable from 40x10.

## Review checks

1. Exactly one element has the focus bar or the accent fill.
1. Accent only on action, focus, cursor and active items.
1. Every state has a glyph, word or attribute besides color.
1. All colors come from tokens; no loose hex in screens.
1. The base background is never painted.
1. Spacing follows 1, 2, 3, 4 columns and 1 line; numbers right-aligned.
1. Works in Compact, Regular and Wide; shows the size message under 40x10.
1. Focus, hover or selection never changes a size.
1. Overlays use `border.strong` and a hole-free `overlay` fill; the screen behind is dimmed.
1. The help footer shows the current screen's keys; `?` shows all.
1. `esc` closes or goes back without quitting; `ctrl+c` always quits.
1. Lists and tables have empty, loading and error states.
1. ANSI, mono and ASCII renderings were checked.
1. Copy follows the kit: sentence case, verbs on buttons, units on numbers.

Report findings as: screen, what breaks the rule, the fix (token, component or rule), and whether it was seen or
inferred.
