# pig-crush

[PiG](https://github.com/MichaelKinsy/PiG) in the layout of [Charm's Crush](https://github.com/charmbracelet/crush):
chat with Crush's message and tool cards on the left, a sidebar on the right (logo, model, context, speed and cache,
LSPs, MCPs, skills, plan usage, to-dos), Crush's dialogs, question dialog, to-do list and context screens. It is a
Piglet: a frontend plus three small extensions (`crush`, `crush-ask`, `crush-todo`), built into one Binary.

Linux amd64 only. Built on PiG 0.9.5 (the commit is pinned in the `Justfile` as `pig_commit`). Crush is a visual and
behavioural reference only; no Crush code is used. Where pig-crush differs from Crush, `docs/inconsistencies.md` says
how and why.

## Build and run

- `just pig` clones the pinned PiG source into `.pig/src` and builds the `pig` tool into `.pig/bin/pig`.
- `just build` builds the Binary into `dist/pig-crush`.
- `just run` builds and starts it.

Needs Go, `just`, `uv` (for the Markdown formatter) and, for the checks, `golangci-lint` and `node` with `tmux`.
`just check` runs the formatters, linters, Go tests and `pig piglet validate`; `just test-e2e` builds the Binary and
drives it in tmux.

The default PiG theme (`system`) has no colours. Set `"theme": "dark"` in PiG's `settings.json` to get the Crush look.

## Keys

- `pgup` and `pgdn` scroll the chat, in the forms the kitty keyboard protocol sends them as well; `ctrl+home` and
  `ctrl+end` jump to its top and bottom while the editor is empty.
- `enter` sends; `ctrl+j` or `shift+enter` inserts a newline.
- `ctrl+l` opens the model selector; `ctrl+c` quits. `esc` closes a dialog.
- A click on a skill in the sidebar opens the skill viewer: its frontmatter as a table, then the body as Markdown.
  Wheel, arrow keys, `pgup`/`pgdn`, `home`/`end` and `j`/`k` scroll; `esc`, `q` or a click outside closes it.
- The slash autocomplete list opens above the editor, over the bottom of the chat, at most eight rows tall.
- A click on a tool card header expands its output; `space` does it for the clicked card while the editor is empty.
- Extra shortcuts, which need the kitty keyboard protocol (a terminal without it has the slash commands): `ctrl+,` opens
  the pig-crush settings picker and `ctrl+shift+j` the session list. They are not listed in the help row. PiG's own
  overlays (its settings, tree, thinking and model selectors) cannot be opened by an extension, and `Env.Send` leaves
  such an overlay without input, so they have no extra key; `ctrl+l` opens the model selector. `ctrl+h`, `ctrl+k` and
  `ctrl+p` stay with PiG (backspace, kill line, next model).
- Slash commands from the extensions: `/sessions`, `/context`, `/tools`, `/cost`, `/prompts`, `/todos`, plus PiG's own.
- Overlays (PiG's selectors and settings, the skill viewer) share one key decoder and keymap: `up`/`down`,
  `pgup`/`pgdn`, `home`/`end`, `enter`, `esc`, `tab`/`shift+tab`, `left`/`right`; the wheel scrolls them wherever the
  pointer is. Text inputs take word moves, `ctrl+u`, `ctrl+w`, `shift` selection, `ctrl+c` and `ctrl+x`.
- `/settings` shows tabs (General, Display, Images, `pig-crush`). In the `pig-crush` tab `left`/`right` step a value,
  `enter` opens the input of a number or text, a digit starts typing a number, `backspace` (or `ctrl+r`) resets a row,
  and rows at their default show `default`. Changes are written to `settings.json` at once.
- In the composer `shift+arrows`, `shift+home`/`end` and `ctrl+shift+arrows` select; typing replaces the selection,
  `ctrl+c` copies and `ctrl+x` cuts it.
- The question dialog (`ask`) takes `up` and `down` to move, `enter` to choose, `tab` for the next question, `esc` to
  dismiss.

## Mouse

Mouse capture is on. Wheel scrolls the pane under the pointer. Drag selects text in the chat, sidebar and dialogs; a
double click selects a word, a triple click a line. Releasing the button copies the selection (OSC 52, and `wl-copy` or
`xclip` when present) and shows `OKAY!` over the help row. Tool cards and dialog rows change colour under the pointer,
and a click on a card toggles it. A click on a sidebar section header (`LSPs`, `Skills`, ...) folds it; a double or
triple click on a header only toggles, it selects nothing. A click on an image block in the composer selects it. A click
on the model line or the `Reasoning` line of the sidebar opens an overlay to switch the model or the reasoning effort
(filter, `up`/`down`, `enter`, `esc`, clicks and the wheel); the choice is sent as the silent command
`/crush-model provider/id` or `/crush-thinking level`, so it applies only while the composer takes input.

## Settings and live file

Colours follow the PiG theme. PiG's own settings live in PiG's agent directory (`PIG_CODING_AGENT_DIR` overrides it);
PiG 0.9.5 lets an extension add no rows or tabs to its `/settings`, so pig-crush's own settings have their own picker,
opened with `ctrl+,` (kitty protocol): choose a row to step it to its next value, `esc` to leave. They are stored in
`<agent dir>/pig-crush/settings.json`, which can also be edited by hand; the frontend rereads it every half second, so a
change shows at once. A missing file, a missing key or a zero value is the default, which is how pig-crush looked before
the file existed.

- `toolLines`: rows of a tool card shown before it collapses. Default 10; the picker steps 5, 10, 15, 20, 30.
- `thinkingLines`: rows of a thinking box shown before it collapses. Default 10; same steps.
- `sidebar`: `auto` shows the sidebar when the terminal is at least 120x30; `never` always uses the compact header.
  Default `auto`.
- `gitMarks`: the git status after the branch in the sidebar and header. Default `true`.
- `helpStatus`: extension statuses (plan usage) in the help row. Default `true`.
- `toastSeconds`: how long a notice such as `OKAY!` stays over the help row. Default 5; steps 2, 5, 10, 30.
- `gitSeconds`: how often the `crush` extension looks at the working tree. Default 3; steps 1, 3, 5, 10, 30.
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
- `workingLabel`: the indicator's text. Default `Working`; set in the file only, the picker has no text input.

Left out on purpose: the compact breakpoints (a smaller terminal needs the compact layout), mouse capture (the
selection, copy and hover features all rest on it), the native clipboard fallback (it only runs when `wl-copy` or
`xclip` exists) and the scrollbar auto-hide.

The sidebar's plan usage, LSP, MCP and skill sections read a live file the `crush` extension writes and refreshes:
`<agent dir>/pig-crush/live/<hash of the session file>.json`, removed when the session ends. Its `stats` object (output
speed samples, cache read, write and new tokens, end of the last message) feeds the SPEED and CACHE columns of the
sidebar's usage block. `PIG_CRUSH_LIVE_FILE` points the sidebar at another file; the end-to-end tests use it for
fixtures. Sections without data read `None`.

## Plan usage

The plan usage rows (`5h 3% · 4h`, in the sidebar, the help row and `/cost`) come from the `pig-claude-bridge:usage`
event. Install the `pig-claude-bridge` Piglet separately; pig-crush does not bundle it. Without it the section is
hidden.

## License

GPL-3.0, see `LICENSE`.
