# truffle

[PiG](https://github.com/Pi-in-Go/PiG) in the layout of [Charm's Crush](https://github.com/charmbracelet/crush): chat
with Crush's message and tool cards on the left, a sidebar on the right (logo, path, context, speed and cache, cost,
LSPs, MCPs, skills, Goal, agents, to-dos), Crush's dialogs, question dialog, to-do list and context screens. It is a
Piglet: the frontend in `frontend/` plus the Packages in `components/`, built into one binary.

## Layout

The repository follows [Pigpen](https://github.com/Pi-in-Go/pigpen)'s layout: every extension is a PiG Package under
`components/<name>/` (`package.json` with the `pig-package` keyword, `README.md`, `LICENSE`, `provenance.json` and the
Go module in `extensions/<name>/`), so each one also installs on its own with `pig install ./components/<name>`.
`piglet.yaml` selects them through `packages:`, and `frontend/` is the Piglet's frontend member. Pigpen keeps its
Piglets under `piglets/` and stages them before a build, because PiG refuses a `local:` path that leaves the Piglet's
folder; this repository has one Piglet, so `piglet.yaml` stays at the root and needs no staging.

| Package                                                     | Tools      | What it adds                                                                                         |
| ----------------------------------------------------------- | ---------- | ---------------------------------------------------------------------------------------------------- |
| [`truffle-core`](components/truffle-core/README.md)         | none       | Crush tool cards, the live file the frontend reads, the context and cost reports, the settings relay |
| [`pig-agents`](components/pig-agents/README.md)             | `agent`    | agent modes, subagents, worktrees and the single permission gate                                     |
| [`pig-question`](components/pig-question/README.md)         | `ask`      | structured questions in a docked panel                                                               |
| [`pig-base24`](components/pig-base24/README.md)             | none       | the Base24 themes                                                                                    |
| [`pig-background`](components/pig-background/README.md)     | `bash`     | background bash jobs and `/bg`                                                                       |
| [`pig-prune`](components/pig-prune/README.md)               | `compress` | cache-aware pruning of stale tool output                                                             |
| [`pig-goal`](components/pig-goal/README.md)                 | `goal`     | `/goal` with turn and token budgets                                                                  |
| [`pig-claude-agent`](components/pig-claude-agent/README.md) | none       | the `claude` provider through Claude Code                                                            |
| [`truffle-quota`](components/truffle-quota/README.md)       | none       | plan usage from the providers' usage endpoints                                                       |
| [`pig-todo`](components/pig-todo/README.md)                 | `todo`     | the to-do list                                                                                       |

Names say where a Package runs. A `pig-` Package works in plain PiG too (`pig -e components/<name>/extensions/<name>`):
its tools, cards, dialogs and widgets use only PiG's public extension API, and its state lives in
`<agent dir>/<package name>/`. A `truffle-` Package only makes sense inside Truffle: `truffle-core` feeds the frontend's
sidebar and settings dialog, and `truffle-quota` publishes plan usage that only the frontend shows. `pig-background` is
not called `pig-bg-tasks` because the PiG catalog already has a Package of that name.

[`pig-kit`](components/pig-kit/README.md) is a Go library, not an extension: the helpers the extensions share (row text,
Crush cards, the settings page and its announcer, typed reads of loose JSON values, and the test host).

Linux amd64 only. Built on PiG 0.9.5 (pinned in `.github/actions/setup/action.yml`). Crush is a visual and behavioural
reference only; no Crush code is used.

## Build and run

- The recipes use the `pig` on your `$PATH`; install the PiG release from its GitHub releases page.
- `just build` builds the Binary into `dist/truffle`.
- `just run` builds and starts it.

Needs Go, `just`, `uv` (for the Markdown formatter) and, for the checks, `golangci-lint` and `node` with `tmux`.
`just check` runs the formatters, linters, Go tests and `pig piglet validate`; `just test-e2e` builds the Binary and
drives it in tmux.

The default PiG theme (`system`) has no colours. Set `"theme": "dark"` in PiG's `settings.json` to get the Crush look.

## Keys

- `pgup` and `pgdn` scroll the chat, in the forms the kitty keyboard protocol sends them as well; `ctrl+home` and
  `ctrl+end` jump to its top and bottom while the editor is empty.
- `enter` sends; `ctrl+j` or `shift+enter` inserts a newline.
- `ctrl+l` opens the model selector; `ctrl+c` clears the editor and `ctrl+d` quits while it is empty and idle. `esc`
  closes a dialog.
- `ctrl+p` opens the commands overlay (like opencode's command palette), which the frontend takes before PiG sees the
  key: a filterable list of Switch Model, Reasoning Effort, Next Model, Previous Model, Context, Pruning, Prune Now,
  Prune On, Prune Off, Pruned Results, Quota, Agents, Switch Mode, Sessions, Settings, Keybinds, To-Do List, Tools, Cost
  and System Prompt, each with its key, run with `enter` or a double click. It works like the model overlay. Next and
  Previous Model replace PiG's `ctrl+p` model cycling.
- `?` on an empty composer, or `ctrl+/` in a terminal with the kitty keyboard protocol, opens the keybinds overlay:
  every key and mouse gesture from one table, as an accent-coloured key column and a description column under category
  headers (Overlays, Editing, Chat, Dialogs, Mouse, Session), scrolled with the same keys and wheel as the other
  overlays. A `?` typed after other text types a question mark. A legacy `ctrl+/` is byte `0x1f`, which PiG reads as
  undo (`ctrl+-`), so only the kitty form opens it. The help row lists `? keys` and drops its hints by rank, lowest
  first, when narrow: `ctrl+d quit`, `ctrl+c clear`, `ctrl+j newline`, `ctrl+p commands` and `? keys`, keeping
  `enter send` (and `esc cancel` while working) longest; `ctrl+c clear` shows only while the composer has text and
  `ctrl+d quit` only while it is empty and idle.
- A click on a skill in the sidebar opens the skill viewer: its frontmatter as a table, then the body as Markdown.
  Wheel, arrow keys, `pgup`/`pgdn`, `home`/`end` and `j`/`k` scroll; `esc`, `q` or a click outside closes it.
- The slash autocomplete list opens above the editor, over the bottom of the chat, at most eight rows tall.
- A click on a tool card header expands its output; `space` does it for the clicked card while the editor is empty.
- Extra shortcuts, which need the kitty keyboard protocol (a terminal without it has the slash commands): `ctrl+,` opens
  the tabbed settings dialog on its Truffle tab and `ctrl+shift+j` the frontend's session list (not `/resume`).
  `ctrl+shift+s` focuses the sidebar, keeping its scrollbar visible and scrolling it with the arrow keys, `j`/`k`,
  `pgup`/`pgdn` and `home`/`end` (`esc` leaves). They are not listed in the help row. PiG's own overlays (its settings,
  tree, thinking and model selectors) cannot be opened by an extension, and `Env.Send` leaves such an overlay without
  input, so they have no extra key; `ctrl+l` opens the model selector. `ctrl+k` stays with PiG and deletes to the end of
  the line; a legacy `ctrl+h` is PiG's backspace, and the kitty form of `ctrl+h` has no binding.
- A click on CONTEXT in the sidebar (or `ctrl+shift+c` with the kitty keyboard protocol, which also reaches it when the
  sidebar is hidden) opens the Context overlay, titled `Context`: a Usage line with the model and `127.1k/272k (47%)`
  (or `~` before it when PiG gave no count), then, unless `contextGrid` is `off`, a grid of `█` cells for the window
  (one glyph per cell, one theme colour per category, the auto-compact buffer and free space in the two greys; one cell
  is about window/cells tokens) and a Map of coloured `█` swatches naming each category, Free space included, with the
  size of one cell. The fixed list below has dotted leaders, tokens and percentages: System Prompt, Instruction files,
  Skills, Built-in tools, Extension tools, Tool calls, Tool output (with a sub-row per tool), User messages, Assistant
  messages, Compacted data and Auto-compact buffer. `up`/`down` moves the selected row; `enter`, `p` or a click opens
  the preview page of the biggest items of a category (file paths, skills, messages, tool outputs, with sizes and the
  start of each), and `enter` or a click on an item opens its full text in a reading page; `esc` or `backspace` goes
  back one page. `w` switches percentages between window and content; `c` copies the table as text; `z` zooms the grid
  to six rows and hides the map and legend; `r` asks the extension for fresh figures; the wheel scrolls. Figures are
  estimates (4 characters per token) scaled to PiG's own total when it has one.
- Slash commands from the extensions: `/sessions`, `/context`, `/tools`, `/cost`, `/prompts`, `/quota`, `/agents`,
  `/todo`, `/pruned`, `/prune` (`now`, `on`, `off`, `reload`, `set`, `hand`, `restore`, `status` or `stats`),
  `/agent [name]`, `/agent-stop <id>`, `/agent-bg`, `/agent-clean`, `/agent-reload`, `/bg` (`stop <id>`), `/goal`
  (`<text>`, `edit`, `pause`, `resume`, `clear`, `done`) and `/claude` (`fast`, `account`, `add` or `remove`), plus
  PiG's own.
- Overlays (PiG's selectors and settings, the skill viewer) share one key decoder and keymap: `up`/`down`,
  `pgup`/`pgdn`, `home`/`end`, `enter`, `esc`, `tab`/`shift+tab`, `left`/`right`; the wheel scrolls them wherever the
  pointer is. Text inputs take word moves, `ctrl+u`, `ctrl+w`, `shift` selection, `ctrl+c` and `ctrl+x`.
- `/settings` shows ten tabs: General, Display, Images, Truffle, Pruning, Permissions, Agents, Goal, Background tasks
  and Claude Code. `tab`/`shift+tab` switches tabs and typing filters the rows. While the filter is empty, on truffle's
  and the extensions' pages `left`/`right` step a value, `space` toggles a boolean, `enter` toggles a boolean or opens
  the input of a number or text, and `ctrl+r` resets a row; changed rows show `*` and each change is written to that
  tab's file at once (`settings.json` for the Truffle tab). On PiG's rows `enter` opens a submenu or changes the value.
- `shift+tab` (or `alt+a`) switches the main session to the next agent mode: default, `plan`, `investigate`,
  `orchestrate`, as in Claude Code; the thinking level stays on the help row and in `/thinking`. `ctrl+b` moves a
  subagent the session waits on to the background (and moves the cursor left when none runs), and `ctrl+shift+b` a
  running bash command.
- In the composer `shift+arrows`, `shift+home`/`end` and `ctrl+shift+arrows` select; typing replaces the selection,
  `ctrl+c` copies and `ctrl+x` cuts it.
- The question dialog (`ask`) takes `up` and `down` to move, `enter` to choose, `tab` for the next question, `esc` to
  dismiss.

## Mouse

Mouse capture is on. Wheel scrolls the pane under the pointer. Drag selects text in the chat, sidebar and dialogs; a
double click selects a word, a triple click a line. Releasing the button copies the selection (OSC 52, and `wl-copy` or
`xclip` when present) and shows `✓ Copied to clipboard` over the help row; one notice shows at a time and a new one
replaces it. Tool cards and dialog rows change colour under the pointer, and a click on a card toggles it. A click on a
sidebar section header (`LSPs`, `Skills`, ...) folds it; a double or triple click on a header only toggles, it selects
nothing. A click on an image block in the composer selects it. A click on the model or the thinking level at the right
of the help row opens an overlay to switch the model or the reasoning effort (filter, `up`/`down`, `enter`, `esc`,
clicks and the wheel); the choice is sent as PiG's own `/model provider/id` or `/thinking level`, so it applies only
while the composer takes input.

## Settings and live file

Colours follow the PiG theme. PiG's own settings live in PiG's agent directory (`PIG_CODING_AGENT_DIR` overrides it);
PiG 0.9.5 lets an extension add no rows or tabs to its `/settings`, so the frontend draws truffle's own settings as the
`Truffle` tab of `/settings`, opened directly with `ctrl+,` (kitty protocol), and each extension's page after it. They
are stored in `<agent dir>/truffle/settings.json` (each extension page in its own file), which can also be edited by
hand; the frontend rereads them every half second, so a change shows at once. A missing file, a missing key or a zero
value is the default, which is how truffle looked before the file existed.

- `toolLines`: rows of a tool card shown before it collapses. Default 10; the picker steps 5, 10, 15, 20, 30.
- `thinkingLines`: rows of a thinking box shown before it collapses. Default 10; same steps.
- `sidebarWidth`: the sidebar's width in cells, 24 to 60. Default 40; steps of 2 in the Truffle tab, applied live. The
  sidebar gives way to the compact header when it would leave the chat under 60 columns.
- `sidebar`: `auto` shows the sidebar when the terminal is at least 120x30; `never` always uses the compact header.
  Default `auto`.
- `gitMarks`: the git status after the branch in the sidebar and header. Default `true`.
- `helpStatus`: extension statuses (plan usage) in the help row. Default `true`.
- `toastSeconds`: how long a notice such as `✓ Copied to clipboard` stays over the help row. Default 3; steps 2, 3, 5,
  10, 30.
- `gitSeconds`: how often the `truffle-core` extension looks at the working tree. Default 3; steps 1, 3, 5, 10, 30.
- `workingAnimation`: the indicator under the last chat message while PiG works. One of `shimmer` (default), `waves`,
  `dna`, `cylon`, `snake`, `dots`, `pulse` or `none`; the picker steps through them. It runs only while PiG works.
- `sidebarContrast`: `dim` (default) paints the sidebar close to the background, `normal` at full contrast. Hovered and
  clicked rows stay readable; the `system` theme uses dim text.
- `usageStyle`: `compact` (default) shows CONTEXT, SPEED and CACHE with their details folded (click SPEED or CACHE to
  open them); `card` draws CONTEXT as one bar row with SPEED and CACHE side by side, always open.
- `imageBlocks`: shows the path of an image pasted into the composer (`pi-clipboard-<uuid>.png` in the temp directory)
  as one block, `▣ image #1`, numbered in order, in the composer and in the sent message. The text keeps the real path.
  In the composer the block moves, selects and deletes as one cell (`left`, `right`, word moves, `backspace`, `delete`,
  shift selection) and a click on it selects it. Default `true`; off shows the path.
- `toolBlocks`: `compact` (default) draws a finished read, grep, find, ls, bash, edit or write call as one header
  (`✓ View main.go:1-80 · 80 lines`, `✓ Bash go test ./... · ok in 3.2s`, `✓ Edit foo.go +12 −3`); a click or space
  shows the body cut to `toolLines` rows, a second one all of it, a third folds it again. A running call shows a spinner
  in the working animation's colours; a failed call starts open. `full` keeps the card with its body.
- `themeSwatches`: shows eight coloured blocks (the scheme's base08 to base0F) at the end of each Base24 theme's row in
  the theme picker. Default `true`; off keeps the author only.
- `contextGrid`: `blocks` (default) draws the Context overlay's grid three rows tall across the available width,
  `compact` one row, `off` no grid and no map, only the table; `z` zooms the grid to six rows and hides the map.
- `workingLabel`: the indicator's text. Default `Working`; in the Truffle tab press `enter` to open its text input, type
  the label and press `enter` (empty restores the default).

Left out on purpose: the compact breakpoints (a smaller terminal needs the compact layout), mouse capture (the
selection, copy and hover features all rest on it), the native clipboard fallback (it only runs when `wl-copy` or
`xclip` exists) and the scrollbar auto-hide.

The sidebar's LSP, MCP, skill, Goal and Agents sections, and the help row's quota chip, read a live file the
`truffle-core` extension writes and refreshes: `<agent dir>/truffle/live/<hash of the session file>.json`, removed when
the session ends. Its `stats` object (output speed samples, cache read, write and new tokens, end of the last message)
feeds the SPEED and CACHE columns of the sidebar's usage block. Its `context` object (model, window, used, buffer,
categories with children and a capped preview of five items of 400 characters each) feeds the Context overlay; the
extension rewrites it on turn end, message end, compaction and model change. `TRUFFLE_LIVE_FILE` points the sidebar at
another file; the end-to-end tests use it for fixtures. Sections without data read `None`.

## List navigation

Every list overlay (the model and thinking choosers, selectors, the `/settings` rows) moves through `dialog.Step`: `up`
and `down` wrap at the ends like Crush's lists, `pgup` and `pgdn` stop at them, `home` and `end` jump. Scrollbars are
one `style.Scrollbar`: at rest a thin thumb a shade off the background and no track, brighter with a track while the
sidebar scrolls.

## Clickable things

Everything clickable is one `hot.Map` target, registered while a frame is drawn: sidebar skill rows and section headers,
chat cards, dialog rows and tabs, and the model and thinking level on the help row. The pointer hover, the lit colour
and the click dispatch all read that map, which is rebuilt every frame and drops its hover when the screen under the
pointer changes (a resize, an overlay opening or closing).

## Design

[frontend/DESIGN.md](frontend/DESIGN.md) holds the layout rules every screen follows (frames, list columns, scroll bars,
empty states). `go test ./frontend -run Design` checks the ones a rendered screen can show.

## License

GPL-3.0, see `LICENSE`.
