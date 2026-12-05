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
- A click on a tool card header expands its output; `space` does it for the clicked card while the editor is empty.
- Slash commands from the extensions: `/sessions`, `/context`, `/tools`, `/cost`, `/prompts`, `/todos`, plus PiG's own.
- The question dialog (`question_ask`) takes `up` and `down` to move, `enter` to choose, `tab` for the next question,
  `esc` to dismiss.

## Mouse

Mouse capture is on. Wheel scrolls the pane under the pointer. Drag selects text in the chat, sidebar and dialogs; a
double click selects a word, a triple click a line. Releasing the button copies the selection (OSC 52, and `wl-copy` or
`xclip` when present) and shows `OKAY!` over the help row. Tool cards and dialog rows change colour under the pointer,
and a click on a card toggles it. The editor takes no mouse input.

## Settings and live file

pig-crush has no settings of its own; colours follow the PiG theme. PiG's own settings live in PiG's agent directory
(`PIG_CODING_AGENT_DIR` overrides it).

The sidebar's plan usage, LSP, MCP and skill sections read a live file the `crush` extension writes and refreshes:
`<agent dir>/pig-crush/live/<hash of the session file>.json`, removed when the session ends. `PIG_CRUSH_LIVE_FILE`
points the sidebar at another file; the end-to-end tests use it for fixtures. Sections without data read `None`.

## Plan usage

The plan usage rows (`5h 3% · 4h`, in the sidebar, the help row and `/cost`) come from the `pig-claude-bridge:usage`
event. Install the `pig-claude-bridge` Piglet separately; pig-crush does not bundle it. Without it the section is
hidden.

## License

GPL-3.0, see `LICENSE`.
