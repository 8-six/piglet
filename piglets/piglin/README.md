# piglin

[PiG](https://github.com/Pi-in-Go/PiG) with one chat column and a boxed composer, built as one binary from the frontend
in `frontend/` and the Packages in [`components/`](../../components).

- Linux amd64 only, PiG 0.9.5.
- Crush is a visual reference only; no Crush code is used.

## Build

Needs Go, `just`, `uv`, a `pig` release on `PATH` and, for the checks, `golangci-lint`, `node` and `tmux`.

```sh
just build      # stages the Piglet and builds dist/piglin
just run        # builds and starts it
just check      # format, lint, tests and manifest validation
just test-e2e   # drives the binary in tmux
```

The colours follow PiG's `theme` setting: `dark`, `light` or `system`, the terminal's own. A non-empty `NO_COLOR` turns
them off.

## Keys

| Key                                | Does                                               |
| ---------------------------------- | -------------------------------------------------- |
| `enter`                            | send                                               |
| `ctrl+j`, `shift+enter`            | newline                                            |
| `pgup`, `pgdn`                     | scroll the chat                                    |
| `ctrl+home`, `ctrl+end`            | chat top and bottom, while the editor is empty     |
| `ctrl+p`                           | commands overlay                                   |
| `?` (empty composer), `ctrl+/`     | keybinds overlay, with every key and mouse gesture |
| `ctrl+l`                           | model selector                                     |
| `shift+tab`, `alt+a`               | next agent mode: default, `plan`, `explore`        |
| `ctrl+b`                           | move a waiting subagent to the background          |
| `ctrl+shift+b`                     | move a running bash command to the background      |
| `shift+arrows`, `shift+home`/`end` | select; `ctrl+c` copies, `ctrl+x` cuts             |
| `ctrl+c`                           | clear the editor; `up` brings the text back        |
| `!`, `!!` before the text          | run it in bash; the agent does not see `!!`        |
| `ctrl+d`                           | quit, while empty; twice when jobs or agents run   |
| `alt+w`                            | subagents and jobs, with `x` to stop, and to-dos   |
| `ctrl+o`, `ctrl+t`                 | expand every card; show the thinking               |
| `ctrl+g`, `alt+up`                 | edit in `$EDITOR`; take back the queued messages   |
| `esc`                              | close a dialog                                     |

With the kitty keyboard protocol: `ctrl+/` opens the keybinds, `ctrl+,` the settings and `ctrl+shift+j` the session
list. Until the terminal sends a key of that protocol, the overlays show the slash commands instead.

The model selector closes and opens a provider's models with `left`/`right` or a click on its name, pins a model with
`p`, and connects or disconnects providers with `ctrl+n`. `ctrl+o` opens the providers and rules of an OpenRouter model.

The session list renames with `ctrl+r` and deletes with `ctrl+d`. A permission question shows what the call changes;
`pgup`/`pgdn` scroll it.

Lists use `up`/`down` (wraps), `pgup`/`pgdn`, `home`/`end`, `enter`, `esc` and `tab`/`shift+tab`.

## Mouse

- The wheel scrolls the pane under the pointer.
- Drag selects, double click a word, triple click a line. Releasing copies (OSC 52, `wl-copy` or `xclip`).
- Click a tool card to expand it; `space` then does it again. For the keyboard alone there is `ctrl+o`.
- Click a key in the footer of a dialog, such as `esc close`, to press it.
- Click the counts on the box's bottom border for subagents, jobs and to-dos.
- Click the model, thinking level, mode or context meter to change or open it.

## Commands

| Command                                                              | What it does                              |
| -------------------------------------------------------------------- | ----------------------------------------- |
| `/agent`                                                             | modes and subagents                       |
| `/agent mode [name]`, `stop <id>`, `bg`, `clean [id\|all]`, `reload` | switch the mode, act on subagents         |
| `/bg`, `/bg list`, `/bg stop <id>`                                   | background jobs                           |
| `/goal <text>`, `edit`, `pause`, `resume`, `done`, `clear`           | work until a goal is met                  |
| `/prune results`, `now`, `on`, `off`, `status`, …                    | pruned tool results                       |
| `/provider`, `/provider login`, `/provider logout`                   | connect and disconnect providers          |
| `/model`, `/model scope`                                             | choose the model, and which ones to offer |
| `/openrouter`, `model <id>`, `routing`, `account`                    | OpenRouter's providers, rules and balance |
| `/claude fast`, `account`, `add`, `remove`                           | Claude Code's fast mode and accounts      |
| `/sessions`, `/context`, `/tools`, `/cost`, `/prompts`, `/quota`     | overlays                                  |
| `/todo`                                                              | the to-do list                            |

The rest are PiG's own. `/hotkeys` opens the keybinds overlay, and `/resume` the session list with the sessions of every
folder. The list offers subcommands and their values; it scrolls with the wheel and runs on a click. Type `@` for files
and skills. An unknown command stays in the editor instead of going to the model.

## Context overlay

Click the context meter or press `ctrl+shift+c`.

- Tokens used, window size and percentage (`~` when estimated), a grid and a table by category.
- `enter` opens a category's biggest items, then an item's full text; `esc` goes back.
- `w` switches percentages, `c` copies the table, `z` zooms the grid, `r` refreshes.

## Files

piglin follows the [XDG base directories](https://specifications.freedesktop.org/basedir-spec/latest/) and never creates
`~/.pig`.

| Variable          | Default                 | Holds                                                                           |
| ----------------- | ----------------------- | ------------------------------------------------------------------------------- |
| `XDG_CONFIG_HOME` | `~/.config/piglin`      | settings, keybindings, `models.json`, skills, prompts, themes, extensions       |
| `XDG_DATA_HOME`   | `~/.local/share/piglin` | sessions, logins (`auth.json`), subagent transcripts, installed packages, tools |
| `XDG_STATE_HOME`  | `~/.local/state/piglin` | logs, locks, trusted projects, what to resume                                   |
| `XDG_CACHE_HOME`  | `~/.cache/piglin`       | model lists, built extensions, documentation                                    |

- `<agent dir>` in these READMEs is the configuration directory.
- `PIG_CODING_AGENT_DIR` puts sessions, logins and settings in one directory, and `PIG_HOME` everything, as in plain
  PiG.
- Nothing is read from `~/.pig`. To keep a login and the sessions of plain PiG, copy `~/.pig/agent/auth.json` and
  `~/.pig/agent/sessions` to `~/.local/share/piglin`.
- A project's own settings stay in its `.pig` folder. For the home directory that folder is `~/.config/piglin/home`.

## Settings

`/settings` has PiG's tabs, a Piglin tab and one tab per extension. `left`/`right` step a value, `space` toggles,
`enter` edits, `ctrl+r` resets. Changed rows show `*` and are written at once.

The Piglin tab is `<agent dir>/piglin/settings.json`, reread every half second. A missing key or zero is the default.

| Key                | Default   | Meaning                                                                |
| ------------------ | --------- | ---------------------------------------------------------------------- |
| `toolLines`        | 10        | rows of a tool card before it collapses                                |
| `thinkingLines`    | 10        | rows of a thinking box before it collapses                             |
| `gitMarks`         | `true`    | Git status on the top border                                           |
| `gitSeconds`       | 3         | how often Git is read                                                  |
| `helpStatus`       | `true`    | extension statuses on the top border                                   |
| `toastSeconds`     | 4         | how long a notice stays; a warning twice as long, an error until a key |
| `workingAnimation` | `shimmer` | `shimmer`, `waves`, `dna`, `cylon`, `snake`, `dots`, `pulse`, `none`   |
| `workingLabel`     | `Working` | text of the busy indicator                                             |
| `theme`            | `auto`    | `derived`, `high-contrast`, `ansi`, `mono` or `pig` (PiG's theme)      |
| `accent`           | none      | the one accent colour, as `#rrggbb`                                    |
| `reduceMotion`     | `false`   | still signs in place of the moving ones                                |
| `icons`            | `unicode` | `unicode`; `nerd`: needs a Nerd Font in the terminal; `ascii`          |
| `imageBlocks`      | `true`    | pasted images show as `image #1`                                       |
| `toolBlocks`       | `compact` | `compact`: one row per call; `full`: card with body                    |
| `contextGrid`      | `blocks`  | `blocks`, `compact` or `off`                                           |

Left out on purpose: turning off mouse capture, a native clipboard fallback and scrollbar auto-hide.

## Live state

`piglin-core` hands what the box, work pages and overlays show to the frontend in memory, through `pig-kit/livestate`.
`PIGLIN_LIVE_FILE` names a JSON file that the frontend reads instead, for tests.

## Design

[frontend/DESIGN_KIT.md](frontend/DESIGN_KIT.md) has the layout rules. `go test . -run Design` in `frontend/` checks
them.

## License

GPL-3.0, see [`LICENSE`](../../LICENSE).
