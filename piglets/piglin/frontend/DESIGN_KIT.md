# Design kit of piglin

The look follows the [`tui-design-kit`](../../../.agents/skills/tui-design-kit/SKILL.md) skill. This file holds only
what piglin adds to it or does in another way, why, and where the code is. For what neither says, look at
[Crush](https://github.com/charmbracelet/crush), which the kit grew from.

## Where piglin differs

| Kit                                   | piglin                                                          | Why                                                          |
| ------------------------------------- | --------------------------------------------------------------- | ------------------------------------------------------------ |
| `ctrl+c` always quits                 | it clears the text, and quits on the second press               | a draft or a running turn must not be lost to one key        |
| `esc` closes or goes back             | with nothing open it also cancels the turn                      | stopping the agent needs the nearest key                     |
| palette on `ctrl+k` or `:`            | `ctrl+p`, and `/` in an empty composer                          | PiG's keys; `ctrl+k` deletes to the end of the line          |
| composer on a `surface` strip, 1 to 8 | the frame and fill of an overlay, 3 to 15 rows                  | the composer and what opens in its place look like dialogs   |
| the accent bar marks the focused text | the frame is `accent` in a mode, `warning` in shell mode        | it tells where enter sends the text                          |
| one modal, the screen behind dimmed   | a question or permission stands in the composer's place, no dim | the answer is in the chat above it, which must stay readable |
| buttons in a permission               | a list of answers with numbers                                  | an answer is a sentence, and `1` to `9` press it             |
| status bar on `surface`               | plain text under the composer                                   | the composer already has a fill                              |
| tool call as a collapsible            | glyph, name and target; the end of the output stays in view     | the last rows say whether it worked                          |
| timestamps beside messages            | one line of figures under a reply                               | time, tokens and cost of a turn say more than the hour       |
| tone of warning toasts: 8 s           | twice the time that Settings gives a notice                     | the user can set the time                                    |
| code colours from the kit's tokens    | five syntax tokens of our own                                   | the kit names none                                           |
| `?` in the status bar                 | on the first screen and in Settings                             | the row holds mode, work, model and context                  |
| the form of `/bug`, the changelog     | as PiG draws them, in our colours and margins                   | they are text PiG lays out; a patch would only change looks  |

Two marks are added to the glyph set: `⋯` for work in progress where nothing moves, and `✦` `✧` for a pinned model.

## Screen

| Columns     | Margin | Text, from the margin                                      |
| ----------- | ------ | ---------------------------------------------------------- |
| 40 to 59    | 1      | marks at 0, text at 2, the body of a tool call at 4        |
| 60 and more | 2      | the same; messages wrap at 80, output and diffs use it all |

- From top to bottom: chat, composer, status row (location and Git, work, statuses of extensions, context).
- Under 20 rows the composer has one row of text and its border also shows the work and the context, and a dialog takes
  the terminal. Under 40x10 only the size message shows.
- 210x56 is the size to design for, 80x24 and 40x24 the limits to check.
- The list of `/` and `@` is at most 100 cells wide.
- Settings are at most 100 cells wide, with their sections in a list on the left; Compact has a strip of tabs instead.
- A list keeps the name of a scrolled group on its first row.
- A code block is as wide as the text, or as its longest line; a diff and output take the whole width.
- A floating dialog is at most 76 cells wide, as extensions draw for that width (`dialog.MaxWidth`).

## Parts of a harness

| Part                 | Look                                                                                                 | Code                                   |
| -------------------- | ---------------------------------------------------------------------------------------------------- | -------------------------------------- |
| User's message       | thin accent `│` on every row, no fill                                                                | `chat/mixmessage.go`                   |
| Reply                | plain text at 2, then `provider/model · 12s · 5.4k in · 240 out`, subtle                             | `chat/figures.go`                      |
| Tool call            | `✓ bash  $ go test ./...  ok · 4s`, body at 4, at most 5 rows until `ctrl+o`                         | `chat/mixcard.go`, `pig-kit/cards`     |
| Its states           | `⋯` running, `✓` done, `✗` failed, exit code or denied, `▲` waiting or cancelled; always with a word | `chat/mixcard.go`                      |
| Thinking             | `│` in `border`, muted text, `Thought for 4s` over it                                                | `chat/thinking.go`                     |
| Diff                 | full width bands, line numbers subtle                                                                | `chat/mixdiff.go`                      |
| Composer             | `╭╮╰╯` across the chat column; mode and model on its lower border, queued messages over the text     | `box.go`                               |
| Mode                 | `mode default` muted, any other name in `accent`; `bash` in `warning`                                | `box.go`                               |
| Subagents, jobs      | counts on the status row, their page in the composer's place                                         | `work.go`, `agents/`                   |
| Permission, question | in the composer's frame, with the title and the keys on its upper border                             | `dialog/permission.go`, `pig-question` |
| Notices              | toasts at the top right; an answer to a command stays in the chat                                    | `toast.go`, `chat/passing.go`          |
| Extension's dialog   | the same frame; its rows are recoloured                                                              | `dialog.Overlay`, `style.Adopter`      |

- The card of an extension comes from `pig-kit/cards`, so it looks the same here and has PiG's colours in plain PiG.
- A blank row stands between blocks, never two. Raw JSON and stack traces wait behind `ctrl+o`.
- A model is its `provider/model` ID wherever it shows. The filter of the list also finds display names.

## Colours

- `style.Resolve` turns background, accent, theme and colour profile into two palettes: one for the page and one for
  overlays, whose tokens are solved against the `overlay` fill. It runs when one of the four changes, never in a frame.
- The background comes from the terminal's reply to OSC 11. The first frame does not wait for it: until then the
  background is `#181818`, or white with a light theme of PiG.
- `auto` is the kit's rule, except that a theme the user picked in PiG stays in use. `pig` always takes PiG's theme.
- An extension paints with PiG's tokens. `style.Adopter` turns those colours into ours when its rows arrive.

## Writing

- The kit's rules, and these words: choose, open, close, back, cancel, stop; subagent, job, to-do; `esc` in lower case.
  "Cancelled" is by the user and "failed" is by itself. The product is piglin in every line it shows.
- `esc` is last in a footer, and never the key that is dropped (`hints.Fit`). It says `close` for an overlay, `back` for
  a page in one and `cancel` for an edit.
- An error never shows `usage:` syntax, Go or key=value text as the answer.
- Times are `<1s`, `12s`, `3m`; tokens are `950`, `12.3k`, `1.2M`.

## Checks

- Golden screens cover 210x56, 120x40 dark, light, Nerd and no colour, 80x24 dark and ASCII, and 40x24. Read their diff
  before you commit it: `go test . -run TestScreens -update` here, `UPDATE_GOLDEN=1 go test ./...` in an extension.
- A rule here has a test that catches its bug. Behaviour in the terminal has one in `piglets/piglin/tests/`.
- No picture of a frame costs I/O or layout that a cache can hold; compare `go test -bench . -count=10` before and
  after.
