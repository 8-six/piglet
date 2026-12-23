# Design kit

The one source for how piglin looks, moves and speaks. A screen, card or notice that differs from this file is a bug, in
the frontend and in the extensions. `AGENTS.md` owns naming, files and comments.

## Principles

1. **One column.** Everything in the chat starts at the same cell. The eye goes down, never sideways.
1. **One accent.** It marks the brand, focus and what is live. The other colours each say one thing.
1. **One way per idea.** One cursor, one mark for "current", one card, one frame, one word per action.
1. **Quiet until it matters.** Success is calm. Only what needs the user is loud.
1. **Colour is never alone.** With `NO_COLOR` a glyph, a word, bold or reverse says the same.
1. **Free per frame.** No I/O and no layout work in a paint that a cache can hold.

## Colour by role

Colours are `style.Palette` tokens, never hex. A theme may change the hue, not the role.

| Role      | Token            | Used for                                                   | Never for             |
| --------- | ---------------- | ---------------------------------------------------------- | --------------------- |
| Accent    | `Accent`         | titles, list cursor, `›`, mode, live work, percentages     | plain text, links     |
| Selection | `SelBg`, `SelFg` | the focused row: the accent mixed 22% into the page        | anything not focused  |
| Link      | `MdLink`         | file paths and URLs                                        | status                |
| Success   | `Success`        | the rail of a finished card, added lines, confirmations    | decoration            |
| Warning   | `Warning`        | waiting for the user, cancelled, limits from 80%           | headings              |
| Error     | `Error`          | failed, denied, removed lines, limits from 95%             | the user's own cancel |
| Text      | `Text`           | what is read first: replies, targets, values               |                       |
| Muted     | `TextMuted`      | labels, tool output, help                                  |                       |
| Subtle    | `TextSubtle`     | figures, IDs, separators in text, the page behind a dialog | anything required     |
| Line      | `Separator`      | every border and rule                                      | text                  |

- Running is the accent on every screen: card, work page, counts.
- Text on a light theme is darkened to 4.5:1 on its darkest card (`style/contrast.go`).
- Behind a floating dialog all text and lines become fainter than the dialog, on a light theme too.
- In the Context overlay a grid cell and its table row share a swatch; without colour each category has its own glyph.

## Type

| Style     | Meaning                                                 |
| --------- | ------------------------------------------------------- |
| Bold      | a title, a tool's name, a key in a help line            |
| Italic    | emphasis in Markdown only                               |
| Underline | the open tab, links and the matched letters of a filter |
| Strike    | a finished to-do                                        |
| Reverse   | the cursor, and the focused row without colour          |

Markdown headings are bold text; the first level is in the accent. One blank row stands before and after a heading.

## Space, in cells

Columns count from 0.

| Column | Holds                                                                                            |
| ------ | ------------------------------------------------------------------------------------------------ |
| 1      | the composer's border                                                                            |
| 2      | the mark: `›` of the user, the rail `│` of a card, of thinking and of an error                   |
| 4      | all text: messages, cards, thinking, notices, figures, the composer's text and its border labels |

- One blank row between blocks, also between turns. Never two.
- A frame has one blank cell inside each side, one blank row under the title and one above the help line.
- The scrollbar has its own column, reserved also when it is not shown, so rows keep their width between tabs.
- Text wraps at 120 cells. A code panel takes the chat's width and a table the width of its content.
- Measure with `ansi.StringWidth`, cut with `style.Ellipsis`, pad each row to its area (`dialog.PadTo`).

## Components

### Message

```text
  › the user's words                      › in the accent; keeps line breaks and indents
    The agent's reply, plain.
    acme / Sonnet X · 12s · 19 tok/s · 5.4k in · 240 out · 77% cached
```

The figures are one subtle line. A time has no `in`, which already means input: `ok · 4s`, `done · 9s`.

### Card

Tools, extensions, goals, skills, subagent reports and failed turns are all this card.

```text
  │ bash  $ go test ./...  exit 1 · 4s    name bold · target · detail · state word
  │ +19 lines · ctrl+o to expand
  │ FAIL  quota                           at most 5 rows until opened
```

| State                             | Rail    | Last word             |
| --------------------------------- | ------- | --------------------- |
| running                           | accent  | `running`             |
| done                              | success | none                  |
| waiting                           | warning | `waiting for you`     |
| cancelled, dismissed, interrupted | warning | that word             |
| failed                            | error   | `failed`, or `exit 1` |
| denied                            | error   | `denied`              |

- Two spaces part the fields of a header and `·` the facts inside one field.
- The name is the tool's own name in lower case. A header never says one state twice.
- The rail is the state, so a card has no state icon. Only a skill card has an icon, `<skill>` before its name. An
  extension's card has the same rail, name and columns.
- An error's body is in the error colour on every row it wraps to. Raw JSON and stack traces stay behind `ctrl+o`.
- Blank rows at the start and end of an output are dropped and runs of blank rows become one.
- Text meant only for the model stays out of the card.

### Frame

```text
╭─ Sessions ───────────────────── 3 ─╮     title in the accent · one blank · figure
│                                    │
│ > Type to filter                   │
│                                    │
│ → ● Fix the refill             now │
│     Read the docs               2h │
│                                    │
│ ↑/↓ choose • enter open • esc close│
╰────────────────────────────────────╯
```

- Floating: a choice that can wait. At most 76 cells wide, centred, above the composer, with one row free above it.
- Docked: a question the agent waits on, or a work page. It takes the composer's place, with its title on the border at
  column 4 and its keys on the right of the same border.
- The location is on that border only when it fits whole; it is never cut to `~…mo`.
- A dialog opens at its final size. While data loads it keeps the size and says `Reading the models…`.
- Under 20 rows a floating frame takes the whole terminal.
- A report puts each value under its label when fewer than 20 cells are left beside it.
- The list of `/` and `@` is flush above the composer, as wide as it, with one blank row over it.

### List

```text
 → ● Title                      figure     gutter 3 · current 2 · title · right column
```

- `→` is focus and nothing else. The focus band runs from border to border, less the scrollbar's column.
- `●` before the title is the current item, in every list. A list with one reserves the column on all rows.
- The right column has one kind of value per list, right-aligned. An unlike second value goes in the description.
- Columns are measured, capped and cut with `…`. Text never moves with focus.
- A section is `Title ─────`. A folding one starts with `▾` or `▸` and ends in its count.
- A filtered list puts the group with the best match first.
- Numbers show only where a number key answers: permissions, questions and short choices.
- Multiple choice uses `[x]` and `[ ]`; single choice needs no box, as the cursor chooses.

### Help line

`↑/↓ choose • enter select • esc close`: movement, then the main action, then the rest, and `esc` last. Keys are bold.
Keys that do not fit are dropped whole, `esc` never (`hints.Fit`). `•` parts keys; `·` parts facts.

### Tabs

The open tab is underlined and in the accent; `‹` and `›` say that there are more. Scopes, such as "This folder" and
"All", are tabs too.

### Composer border

```text
╭─ ~/code/piglin   main !1 ?1 ─────────────────── ✓ Copied 3 lines ─╮
╰─ mode plan · <subagent> 1 · <job> 1 · <to-dos> 1/3 ─── Sonnet X · Medium · 11% 23k/200k ─╯
```

The names in `<>` are icons.

On a narrow terminal whole parts go in this order: effort, provider, token counts, the model's name, the last count of
work. The mode is never cut. In shell mode `bash` takes its place and the border its colour.

### Notice

| Kind                        | Where                         | Form                                         |
| --------------------------- | ----------------------------- | -------------------------------------------- |
| Confirms a key or command   | top border, 3 s               | state icon and a few words                   |
| Needs a new action          | top border                    | warning icon; the first words say what to do |
| Answers a command with data | a frame (`reportscreen.Open`) | label and value in two columns               |
| A command failed            | a card with the error rail    | `Error` and one sentence                     |

One blank cell stands on each side of a notice.

### Empty

A bold line says what is missing and a muted one how to get it (`states.Empty`): "No quota yet", then "Turn on a
provider in the Quota settings."

### Bar and loading

- A bar is `█` over `░`, accent, warning from 80%, error from 95% (`style.LimitToken`).
- One working indicator at a time, in the chat at column 4: `Working · 12s · esc to cancel`. The default is the shimmer.
- When the user has scrolled up, `↓ new output` is on the composer's border.

## Icons

The `Icons` setting has three sets: `nerd` (default), `ascii` and `none`. An icon is one cell and one space, and both go
together: without the icon there is no gap.

The icons are in `components/pig-kit/icon`. Marks tell a state or a place and every set has them. They are plain
typography, so a font without pictures draws them and a selected row does not cut them. Pictures are only in `nerd`.

| Mark             | nerd, none | ascii   | Picture  | nerd                    |
| ---------------- | ---------- | ------- | -------- | ----------------------- |
| Done, Failed     | `✓` `×`    | `+` `x` | Folder   | U+F07B `nf-fa-folder`   |
| Running, Pending | `⋯` `◦`    | `~` `-` | Branch   | U+E0A0 `nf-pl-branch`   |
| Current, Cursor  | `●` `→`    | `*` `>` | Subagent | U+F0C0 `nf-fa-users`    |
| Pinned, Unpinned | `✦` `✧`    | `*` `.` | Job      | U+F120 `nf-fa-terminal` |
| Open, Closed     | `▾` `▸`    | `v` `>` | To-dos   | U+F0AE `nf-fa-tasks`    |
| Ahead, Behind    | `⇡` `⇣`    | `^` `v` | Skill    | U+F0E7 `nf-fa-bolt`     |
| Prompt           | `›`        | `>`     | Image    | U+F03E `nf-fa-image`    |

Warning is U+F071 `nf-fa-warning` in `nerd` and `!` in the other two.

- **Go in:** the to-do list, work rows, notices, the current row of a list, the location and the counts on the
  composer's border, attachment chips and the header of a skill card. Draw a picture with `Lead()`, which leaves no gap
  without it.
- **Stay out:** tool names, dialog titles, tabs, section headers, settings rows, commands, help lines, models,
  providers, file names, thinking and prose.
- A count keeps its word, `1 job`, `2 agents`, `1/3 to-dos`, until the border is too narrow.
- Lines, dots and bars are the same in every set: `│ ─ ╭ ╮ ╰ ╯ ‹ › · • … █ ░`, and so is `[x]` of a multiple choice. The
  frontend has them in `style/style.go`, the extensions in `pig-kit/rowtext`.
- Use no emoji and no glyph that is braille or of ambiguous width (`○ □ ◆ ★ ※`) by default: many fonts lack them or draw
  them two cells wide. The `dots` indicator is opt-in.

## In the code

- `chat/mixcard.go` draws the cards of the chat, `cards.Message` of pig-kit those of an extension.
- `dialog.Render` draws every frame and `dialog.List` every list. `Palette.Reband` gives the focused row of an
  extension's dialog our band, or reverses it without colour.
- A row is exactly as wide as its area: a short one leaves cells of the last frame, a long one pushes the next segment.
- Under `fullRows` rows a floating frame takes the terminal (`dialog.Area.Full`); `clearUnder` blanks its sides.
- A question taller than the box scrolls and says how many rows are hidden (`dockWindow`, `dialog.Body`).
- Extension settings with one title share a tab; each page keeps its group headers and one short note.
- A page that a settings row opens is titled `Settings / <row>`, has no tabs, and `esc` goes back.
- An extension's dialog leaves 4 cells free on each side of the terminal and pads every row to its width: a wider row
  wraps in our frame, and a shorter one narrows it. Under 60 cells a row's figures stand under its name.
- A press beside an extension's dialog reaches it as a click on its title row. It closes, unless a field has text.
- A list with figures names its columns, dim, over the first row. A value that comes from elsewhere says from where.
- A tab whose page holds a warning has the warning icon after its name; the last tab, so that no other one moves.
- A click on a key in the help line of a floating dialog presses it (`hintKeys`).
- `chat.Passing` lists the notices that show on the border for a moment and not in the chat.
- PiG's own notices lose their rules and outer blank rows (`trimNotice`), its titles go through `plainTitle` and the
  descriptions of its commands through `commandWords`.

## Motion

- Only live work moves, on one 100 ms clock (`working.Interval`) that stops with it.
- Dialogs open and close in one frame. No fades and no slides.
- A finished frame keeps its rows: a card changes colour and word in one paint, not body first and colour later.
- The cell count of the indicator is fixed, so nothing beside it moves. Times change once a second.
- Streaming adds rows at the end. It never moves the composer or the view of a user who scrolled up.

## Voice

- Sentence case for titles, commands and rows. Names of modes, tools and models stay as written.
- Short, plain, present tense. No full stop after a fragment, one after a sentence. `…`, never `...`.
- An error says what failed, then what to do. It never shows `usage:` syntax, Go or key=value text as the answer.
- Write times as `<1s`, `12s`, `3m`; tokens as `950`, `12.3k`, `1.2M`; plurals in full, never `turn(s)`.
- The product is piglin in every line it shows.
- A model is `provider / Name`, with the name the provider shows, and only `Name` where there is no room. The ID is for
  the model list and for files.

| Say                                                     | Not                                  |
| ------------------------------------------------------- | ------------------------------------ |
| choose, select, open, close, back, cancel, stop         | navigate, pick, dismiss, abort, kill |
| subagent, job, to-do                                    | agent run, bg, task, todo            |
| `esc`                                                   | escape, Esc                          |
| Cancelled, by the user; Failed, by itself               | aborted                              |
| thinking, for the text; reasoning effort, for the level | thinking level                       |

`enter` names what it does when it is not a plain choice. `esc` is `close` for an overlay, `back` for a page in one and
`cancel` for an edit.

## Keys

- Arrows, page keys, home and end move everywhere. Where there is no filter, `j`, `k`, `g`, `G` and space move and `q`
  closes. A click outside closes, unless a field has text.
- A key that needs the kitty protocol has `Kitty` and a slash command in `keybinds.Bindings`; screens show the command
  until the terminal proves the protocol.
- Every way out that stops live work asks once, `/quit` too.

## Tests

- Golden screens cover 120×40 dark and light, 80×24, 40×24 and no colour. Read their diff before you commit it:
  `go test -run Golden -update ./...` here, `UPDATE_GOLDEN=1 go test -run Golden` in an extension.
- A rule here has a test that would catch its bug. Behaviour in the terminal has one in `piglets/piglin/tests/`.

## Review checklist

1. Does all text start at column 4 and every mark at column 2?
1. Is every colour, icon and word used for its one meaning above?
1. Is the card, frame, list or notice the shared component, in extensions too?
1. Does the text stay still when focus, the scrollbar, a tab or a state changes?
1. Does it read with `NO_COLOR`, and with `Icons` at `ascii` and `none`, without gaps?
1. Does it hold at 80×24 and 40×24, with whole parts dropped and not cut to scraps?
1. Is the empty, loading, error and cancelled state designed?
1. Are the keys in `keybinds` and in the help line, in order, `esc` last?
1. Does it open at its final size, with no work or I/O in the paint?
1. Are the golden files updated and read?
