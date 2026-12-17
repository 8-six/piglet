# Truffle design guide

Rules every screen of the Truffle frontend follows, so panels look like one app and small layout bugs don't come back.
The look follows Charm's Bubble Tea apps (Crush): rounded frames, one accent colour, dim secondary text, nothing
decorative. When a rule and a screen disagree, fix the screen, or change the rule here first.

`golden_design_test.go` checks the rules a rendered screen can show against the golden screens in `testdata/golden`
(`go test ./frontend -run 'Golden|Design'` from the repository root).

## Colour and glyphs

- Take every colour from `style.Palette` tokens, never a raw hex or ANSI code. The theme decides the colour.
- Text has three levels: `FgBase` for content, `FgSubtle` (muted) for labels and secondary values, `FgMostSubtle` (dim)
  for hints, empty states and units. Use `Primary` for the one thing that is active, and status tokens (`Success`,
  `Warning`, `Error`) only for status.
- State is never colour alone: a selected row also has `▸`, the current item `●`, done `✓`, an error its icon.
- Glyphs come from `style` constants (`ListCursor`, `StatusDot`, `Cell`, `CellFree`, `Ellipsis`, `SectionSeparator`).
  Don't type a glyph into a screen.

## Frames

- Every overlay is drawn by `dialog.Render` with a `dialog.Frame`: rounded border, the title and `╱` up to the edge,
  then one blank row.
- One blank cell of padding between the border and the text on both sides.
- Floating dialogs are `dialog.MaxWidth` (76) cells wide at most, and 4 cells narrower than the pane at least.
- An overlay that takes the editor's place (the question dialog) is as wide as the editor, like the composer it replaces
  (`dialog.Docked`).
- The hint line is the last row, with a blank row above it. Hints are `key desc` pairs joined by `•` and come from
  `dialog.Hint` values.

## Lists

- Rows are `▸ ` (or two blanks) at the first text column, then the title. When any row is current, a second column holds
  `● ` on that row and blanks on the others, so every title starts in the same column.
- The focused row's fill (`SelBg`) covers the whole row up to the scroll bar gap; a hovered row only changes colour.
- Columns (names, roles, keys, descriptions) are as wide as their widest entry plus two blanks. Never use a fixed width
  that a long value such as `investigate` can overflow.
- Right-aligned figures (keys, tokens, percentages) end at the text's right edge, in one column for the whole list and
  for any section under it.
- Section headers are `dialog.SectionHeader`: the bold muted title, then `─` to the same right edge as the rows.
- Detail rows are `dialog.Fields`: the label dim in a fixed column, the value after it, wrapped under itself.

## Scrolling

- A scrolling pane lays its text out at `dialog.PaneText(width, gutter)` and draws it with `Pane.Visible`, which puts a
  blank and then the scroll bar (`┃`) after the text. The bar never touches the text.
- A selectable list (`dialog.List`) puts its bar in the same column: the row's own trailing blank, the bar, then one
  blank before the border. Every bar in every dialog sits two cells in from the right border.
- An extension's overlay goes through `dialog.Fit`: PiG renders its lines at a width taken from the terminal, so a row
  wider than the frame wraps under its own indent and a title rule is cut, instead of losing its end.
- Keep the focused row in view with `Reveal`; keep the scroll position when the data refreshes.

## Empty, loading and error states

- An empty list or section says what is missing in plain words, dim: "No MCP servers", "No subagents yet". Never a bare
  "none" or a blank space.
- A whole empty screen uses `states.Empty` (a title and one line on how to fill it), loading uses `states.Loading`, and
  a failure uses `states.Error` with the reason.

## Text

- Measure with `ansi.StringWidth`, never `len`, and cut with `ansi.Truncate` or `dialog.Cut`, which add `…`.
- Sentence case for labels and descriptions; title case only for screen titles and command names.
- A long value wraps at spaces (`dialog.Fields`, `ansi.Wordwrap`) or is cut with `…`; it never pushes another column.

## Sizes to check

Render every new or changed screen at 40×24, 80×24 and 120×40, dark, light and without colour (the golden tests do
this), and look at it once in a real terminal. At 40 columns a screen may drop a column or a legend, but it must not cut
a sentence in the middle or break its frame.
