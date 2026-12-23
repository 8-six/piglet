# Frontend design guide

How piglet's screens are laid out and painted, so a new overlay, card or work page looks like the rest without a second
pass. Every rule names the constant or function that carries it; when the code and this file disagree, the code wins and
this file is fixed. Read it with `AGENTS.md`, which owns naming, files and comments.

## Measure in cells

- Measure every width with `ansi.StringWidth`, never `len`, and cut with `ansi.Truncate(s, w, style.Ellipsis)`. A string
  that holds colour, a glyph or a wide rune is never as wide as its bytes.
- A row is exactly as wide as the area it is drawn in: pad with `dialog.PadTo` or `dialog.PadRight`. A short row leaves
  the previous frame's cells on screen, a long one pushes the next segment. Tests assert widths (see
  `TestValueLinesSpaceTheLeader`).
- Rows of the frame are segments placed by column (`joinRows`); a later segment overwrites an earlier one. Draw
  backgrounds first and the thing on top last.

## Glyphs

- Icons are in `components/pig-kit/icon` and follow the `icons` setting; other glyphs are tokens in `style/style.go`. No
  literal glyph lives in a screen package.
- Marks (done, failed, cursor, open) exist in every icon set. Pictures (folder, branch, model, kind of tool) exist only
  in `nerd`: draw them with `Lead()`, so that they leave no hole in the other sets, and only beside a word that says the
  same.
- Use glyphs every common monospace font draws at one cell: box drawing (`─│╭╮╰╯`), block elements (`▁▂▃▄▅▆▇█`),
  `→ ▸ ▾ ● • …`. Braille (`⠋⠙…`) draws as an empty box in many fonts, so nothing on by default uses it; the `dots`
  working preset is opt-in.
- Avoid East Asian ambiguous-width glyphs (`○ □ ◆ ★ ※` and most arrows outside `→ ←`). Some terminals draw them two
  cells wide, which shifts every cell after them and makes a highlighted row look short.

## Colour

- Colours are `style.Palette` tokens (`style.Primary`, `style.FgSubtle`, `style.Separator`, …), never hex.
- Every screen works with an empty palette (`style.Palette{}`): text only, with `Fill` falling back to reverse video.
  Focus, selection, errors and the current item must still read without colour, through a glyph (`→`, `●`), bold or
  reverse. The `nocolor-120x40` golden files check it.
- A colour that means something is drawn the same way everywhere it appears. In the Context overlay the grid cell and
  the table row of a category share one swatch, so the table is the grid's legend; a focused row keeps its swatch.
  Without colours each category has its own glyph (`categoryShades`).

## Frames and overlays

- An overlay is a `dialog.Frame` drawn by `dialog.Render`: a rounded border, the title on the top border followed by the
  border's own `─` and the meta right-aligned after one blank cell. When title and meta do not fit, the meta goes first.
- A floating overlay is at most `dialog.MaxWidth` (76) cells wide and `dialog.MaxHeight` rows tall, centred on the chat
  column. It stays above the composer when it fits there. A docked overlay (anchor `bottom-center`, see `isDocked`)
  takes the editor's place and is framed at the editor's full width by `dialog.Docked`, like the box it replaces
  (`dockRect`).
- Text between a dialog's title and its list wraps with one blank cell on each side, and one blank column stands before
  a scrollbar.
- On a narrow box the work counts and the keys of a question come before the model's name and the path.
- Text of a light theme is darkened to 4.5:1 on its darkest card (`style/contrast.go`).
- Under `fullRows` (20) terminal rows a floating overlay takes the whole terminal (`dialog.Area.Full`), and the rows a
  floating frame covers are blank on both sides of it (`clearUnder`).
- The help row sits at the bottom of the frame with one blank row above it (`Render` adds it). Body text never touches
  the help row or the border. Keys that do not fit are dropped whole and `esc` stays last (`hints.Fit`); a page with
  many keys takes two rows (`dialog.HelpRows`).
- One blank cell of padding inside the border on each side; sections inside a frame are parted by one blank row and a
  section header `Title ───` whose rule runs to the right edge, figures right-aligned on it.

## Lists and rows

- Every selectable row starts with the same gutter, `dialog.RowGutter` (3) cells: a space, the cursor
  (`style.ListCursor`, `→`, when focused, a space when not), a space. The text never moves when focus moves.
- When any row in a list is the current one (the active model, the current session), every row reserves a second column
  for `●`, so current and plain rows keep their titles in one line (`Row.dotColumn`).
- Columns are measured from the content, not fixed: the widest value, capped at a share of the room (Agents uses a
  quarter for the id, name and role columns) and floored at a minimum. A long name is cut with `…` in its column; it
  never pushes the columns after it. Right-hand figures (time, tokens, status) have fixed cells and right-align.
- Label and value rows use a dot leader with one space on each side: `Label ····· value`. The value right-aligns to the
  row's edge.
- Extension pages with one title share a settings tab; each page keeps its group headers and its note.
- Group long lists under headers (`modelpicker.Entry.Header`) while the filter is empty; the cursor steps over headers.
  A header that folds (`dialog.Fold`) shows `▾` or `▸` and its row count, one click turns it, and the cursor stops on it
  while it is closed. A filtered list is flat. The Commands overlay shows each command's keys, or its slash command, on
  the right.

## Words and keys

- Titles, commands and rows have a capital on the first word only; the names of modes stay as written. PiG's own titles
  go through `plainTitle`.
- In a footer the arrow keys `choose`, `enter` selects or names what it does, and `esc` is `close` for an overlay,
  `back` for a page in one, or `cancel` for an edit. Shared hints are in `dialog/keys.go`.
- A click on a single key in the footer of a floating dialog presses it (`hintKeys`).
- A page that a settings row opens has the title `Settings / <row>`, no tabs and `esc back`.
- In counts `jobs` and `to-dos` are the words; `bg` is only the command.

## Empty, loading and error states

- An empty overlay says what is missing and how to get it (`states.Empty`), not a bare "none".
- Without a model the empty chat says `/provider login` (`Chat.SetNoModel`).
- A notice that only confirms a key or a command shows on the box's top border for a moment and not in the chat
  (`chat.Passing`). One that says that nothing was there has a muted `•`, not the check.
- A key that needs the kitty keyboard protocol has `Kitty` and its slash command in `keybinds.Bindings`; the overlays
  show the command until the terminal proves the protocol (`noteKeyboard`).
- A running tool shows the block-bar spinner (`working.Spinner`); a still preset shows `●`.

## Layouts

- One layout (`layout.Compute`): the chat above the editor in one column. The box (`box.go`) sits at the bottom of the
  terminal. Its rounded frame puts the path first and Git info after it on top. The bottom has the mode and work counts
  on the left, and model, reasoning and context on the right. The top border also holds notices or the keys of an open
  docked dialog or work page; the keys come before the path. When the bottom is narrow, whole parts go in this order:
  effort, provider name, token counts (`boxModel`). The mode is never cut; after `!` the word `bash` takes its place and
  the frame its colour. The editor sits two cells inside the box (`boxWidth`).
- A question taller than the box scrolls with the cursor, or with `pgup`/`pgdn`, and says how many rows are hidden
  (`dockWindow`, `dialog.Body`).
- A work page (the subagents, the background jobs, the to-dos) and a waiting question take the composer's place inside
  the box; a docked dialog takes the whole box. The autocomplete popup opens above the box's border, never over it.
- One keymap for every screen: arrows, page keys, home and end move; where there is no filter to type in, `j`, `k`, `g`,
  `G` and space move too and `q` closes. `esc`, `ctrl+c` and a click outside close; the click does nothing while a field
  has typed text.
- `alt+w` is the one place for subagents and background jobs, those that ended included. A job's page has the end of its
  log; `x` stops what runs. The Agents overlay has only the modes.
- Chat cards hang on a rail (`chat/mixcard.go`): a coloured left edge and no border. The agent's messages are plain text
  and the user's start with `›` in the accent; neither has a background.
- A message the program sent is a card, never its raw text: an extension draws its own with `MessageRenderer` (a status
  glyph, the noun in the accent, then dim rows), and a goal's continuation prompt, a user message, is the `goal` rail
  card (`chat/mixgoal.go`). Text meant only for the model stays out of the card.
- The user's message keeps its line breaks and indents; only its fenced code is Markdown. Text wraps at 120 cells under
  the text of its list item or quote, a table is as wide as its content, and a code panel takes the chat's width.
- A closed command shows the end of its output, under the count of hidden rows; a click opens all of it.
- A failed turn is one rail card: the provider's message without its JSON, the attempt, and what to do
  (`chat/turn_error.go`). A turn the user stopped says `Cancelled`, muted.
- A call with no result while the agent neither works nor waits reads `interrupted`, in the warning colour.
- Every screen fits 80×24 and degrades without breaking at 40 columns and on very wide terminals. The golden screens
  render at 120×40 dark and light, 80×24 and 40×24.

## Tests

- A visual change updates the golden files and the diff is read before it is committed:
  `cd frontend && go test -run Golden -update ./...`, and `UPDATE_GOLDEN=1 go test -run Golden` in an extension.
- A new rule from this file gets a test that would have caught its bug: widths, alignment of titles across rows, the
  blank row before help.
- Behaviour visible in the terminal gets an end-to-end check in `piglets/piglin/tests/*.mjs`.

## Review checklist

Before a screen change is done, answer each item from the code or a terminal capture:

1. Is every width measured with `ansi.StringWidth` and every row padded to its area?
1. Are there literal glyphs, hex colours, or glyphs that are braille or ambiguous width?
1. Does every list keep its text in one column when focus or the current marker moves?
1. Are columns measured from content, capped, and cut with `…` instead of pushing their neighbours?
1. Is there one blank row above the help row, and one blank cell between the title's rule and the meta?
1. Does the screen fit 80×24, hold at 40 columns and stay centred or capped on a wide terminal?
1. Are focus, selection and errors visible with `NO_COLOR=1` (empty palette)?
1. Does an empty state say what is missing, in the words of what is listed?
1. Is every key in `keybinds` and shown in the help row or the Commands overlay?
1. Does the work run outside `View`, with no I/O while painting?
1. Are the golden files updated, read, and covering light and dark?
