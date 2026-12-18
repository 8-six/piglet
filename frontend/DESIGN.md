# Frontend design guide

How piglet's screens are laid out and painted, so a new overlay, card or sidebar section looks like the rest without a
second pass. Every rule names the constant or function that carries it; when the code and this file disagree, the code
wins and this file is fixed. Read it with `AGENTS.md`, which owns naming, files and comments.

## Measure in cells

- Measure every width with `ansi.StringWidth`, never `len`, and cut with `ansi.Truncate(s, w, style.Ellipsis)`. A string
  that holds colour, a glyph or a wide rune is never as wide as its bytes.
- A row is exactly as wide as the area it is drawn in: pad with `dialog.PadTo` or `dialog.PadRight`. A short row leaves
  the previous frame's cells on screen, a long one pushes the next segment. Tests assert widths (see
  `TestComposerFrameRows`, `TestValueLinesSpaceTheLeader`).
- Rows of the frame are segments placed by column (`joinRows`); a later segment overwrites an earlier one. Draw
  backgrounds first and the thing on top last.

## Glyphs

- Glyphs are tokens in `style/style.go`; no literal glyph lives in a screen package.
- Use glyphs every common monospace font draws at one cell: box drawing (`─│╭╮╰╯`), block elements (`▁▂▃▄▅▆▇█`),
  `▸ ▾ ● • … ╱`. Braille (`⠋⠙…`) draws as an empty box in many fonts, so nothing on by default uses it; the `dots`
  working preset is opt-in.
- Avoid East Asian ambiguous-width glyphs (`○ ◆ ★ ※` and most arrows outside `→ ←`). Some terminals draw them two cells
  wide, which shifts every cell after them and makes a highlighted row look short.

## Colour

- Colours are `style.Palette` tokens (`style.Primary`, `style.FgSubtle`, `style.Separator`, …), never hex.
- Every screen works with an empty palette (`style.Palette{}`): text only, with `Fill` falling back to reverse video.
  Focus, selection, errors and the current item must still read without colour, through a glyph (`▸`, `●`), bold or
  reverse. The `nocolor-120x40` golden files check it.
- A colour that means something is drawn the same way everywhere it appears. In the Context overlay the grid cell and
  the table row of a category share one swatch, so the table is the grid's legend; a focused row keeps its swatch.

## Frames and overlays

- An overlay is a `dialog.Frame` drawn by `dialog.Render`: a rounded border, the title on the top border with a hatch
  fill (`╱`) and the meta right-aligned after one blank cell. When title, hatch and meta do not fit, the meta goes
  first.
- A floating overlay is at most `dialog.MaxWidth` (76) cells wide and `dialog.MaxHeight` rows tall, centred on the chat
  column. A docked overlay (anchor `bottom-center`, see `isDocked`) takes the editor's place and is framed at the
  editor's full width by `dialog.Docked`, like the composer it replaces. In the composer layout it takes the whole
  composer (`dockRect`).
- The help row sits at the bottom of the frame with one blank row above it (`Render` adds it). Body text never touches
  the help row or the border.
- One blank cell of padding inside the border on each side; sections inside a frame are parted by one blank row and a
  section header `Title ───` whose rule runs to the right edge, figures right-aligned on it.

## Lists and rows

- Every selectable row starts with the same gutter, `dialog.RowGutter` (3) cells: a space, the cursor (`▸` when focused,
  a space when not), a space. The text never moves when focus moves.
- When any row in a list is the current one (the active model, the current session), every row reserves a second column
  for `●`, so current and plain rows keep their titles in one line (`Row.dotColumn`).
- Columns are measured from the content, not fixed: the widest value, capped at a share of the room (Agents uses a
  quarter for the id, name and role columns) and floored at a minimum. A long name is cut with `…` in its column; it
  never pushes the columns after it. Right-hand figures (time, tokens, status) have fixed cells and right-align.
- Label and value rows use a dot leader with one space on each side: `Label ····· value`. The value right-aligns to the
  row's edge.
- Group long lists under headers (`modelpicker.Entry.Header`) while the filter is empty; the cursor steps over headers.
  A filtered list is flat. The Commands overlay shows each command's keys, or its slash command, on the right.

## Empty, loading and error states

- An empty overlay says what is missing and how to get it (`states.Empty`), not a bare "none".
- An empty sidebar section is one row: `▸ Title ─── no servers`, its note at the end of the rule in a muted colour, in
  the words of what the section lists (`emptyNotes`). It folds like any other section.
- A running tool shows the block-bar spinner (`working.Spinner`); a still preset shows `●`.

## Layouts

- `layout.ComputeFor` is the default: chat and editor on the left, the sidebar on the right when the terminal is wide
  enough, otherwise the compact layout with a one-row header.
- `layout.ComputeComposer` is the composer layout, chosen with the setting `"sidebar": "composer"`: no sidebar, no
  header row, the chat and a framed composer in one centred column at most `layout.ComposerMaxWidth` (100) cells wide.
  The composer's top border carries the details the compact header shows; the editor sits `layout.ComposerInset` cells
  inside it, and one blank row parts the chat from the composer. The autocomplete popup opens above the composer's
  border, never over it.
- Every screen fits 80×24 and degrades without breaking at 40 columns and on very wide terminals. The golden screens
  render at 120×40 dark and light, 80×24 and 40×24.

## Tests

- A visual change updates the golden files and the diff is read before it is committed:
  `cd frontend && go test -run Golden -update ./...`, and `UPDATE_GOLDEN=1 go test -run Golden` in an extension.
- A new rule from this file gets a test that would have caught its bug: widths, alignment of titles across rows, the
  blank row before help.
- Behaviour visible in the terminal gets an end-to-end check in `test/*.mjs`.

## Review checklist

Before a screen change is done, answer each item from the code or a terminal capture:

1. Is every width measured with `ansi.StringWidth` and every row padded to its area?
1. Are there literal glyphs, hex colours, or glyphs that are braille or ambiguous width?
1. Does every list keep its text in one column when focus or the current marker moves?
1. Are columns measured from content, capped, and cut with `…` instead of pushing their neighbours?
1. Is there one blank row above the help row, and one blank cell between the title fill and the meta?
1. Does the screen fit 80×24, hold at 40 columns and stay centred or capped on a wide terminal?
1. Are focus, selection and errors visible with `NO_COLOR=1` (empty palette)?
1. Does an empty state say what is missing, in the words of what is listed?
1. Is every key in `keybinds` and shown in the help row or the Commands overlay?
1. Does the work run outside `View`, with no I/O while painting?
1. Are the golden files updated, read, and covering light and dark?
