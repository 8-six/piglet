# pig-crush

[PiG](https://github.com/MichaelKinsy/PiG) in the layout of [Charm's Crush](https://github.com/charmbracelet/crush):
chat with Crush's message and tool cards on the left, a sidebar on the right (logo, session, model, plan usage, LSPs,
MCPs, skills, to-dos), Crush's dialogs, question dialog, to-do list and context screens. It is a Piglet: a frontend plus
three small extensions (`crush`, `crush-ask`, `crush-todo`), built into one Binary.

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
- The question dialog (`question_ask`) takes `up` and `down` to move, `enter` to choose, `tab` for the next question,
  `esc` to dismiss.

## Mouse

Mouse capture is on. Wheel scrolls the pane under the pointer. Drag selects text in the chat, sidebar and dialogs; a
double click selects a word, a triple click a line. Releasing the button copies the selection (OSC 52, and `wl-copy` or
`xclip` when present) and shows `OKAY!` over the help row. Tool cards and dialog rows change colour under the pointer,
and a click on a card toggles it. The editor takes no mouse input.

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

Left out on purpose: the compact breakpoints (a smaller terminal needs the compact layout), mouse capture (the
selection, copy and hover features all rest on it), the native clipboard fallback (it only runs when `wl-copy` or
`xclip` exists) and the scrollbar auto-hide.

The sidebar's plan usage, LSP, MCP and skill sections read a live file the `crush` extension writes and refreshes:
`<agent dir>/pig-crush/live/<hash of the session file>.json`, removed when the session ends. `PIG_CRUSH_LIVE_FILE`
points the sidebar at another file; the end-to-end tests use it for fixtures. Sections without data read `None`.

## Plan usage

The plan usage rows (`5h 3% · 4h`, in the sidebar, the help row and `/cost`) come from the `pig-claude-bridge:usage`
event. Install the `pig-claude-bridge` Piglet separately; pig-crush does not bundle it. Without it the section is
hidden.

## License

GPL-3.0, see `LICENSE`.
