# pig-crush

[PiG](https://github.com/Pi-in-Go/PiG) in the layout of [Charm's Crush](https://github.com/charmbracelet/crush): chat
with Crush's message and tool cards on the left, a sidebar on the right (logo, path, context, speed and cache, cost,
LSPs, MCPs, skills, Goal, plan usage, to-dos), Crush's dialogs, question dialog, to-do list and context screens. It is a
Piglet: a frontend plus extensions, built into one binary:

- `crush`: the Crush tool cards, the live file the frontend reads, the context and cost reports, and the settings relay.
- `crush-ask`: the ask tool and its question dialog.
- `crush-provider-subq`: SubQ (docs.subq.ai) as the model provider `subq` (`docs/ref/subq.md`).
- `crush-todo`: the todo tool, its card, the pill above the editor and the list the sidebar shows.
- `crush-base24`: the Base24 themes.
- `crush-quota`: plan usage from the providers' usage endpoints, published as `pig-crush:quota`.
- `crush-checkpoints`: file checkpoints with undo, redo and restore, including files changed by foreground `bash`.
- `crush-permissions`: allow, ask and deny rules over each tool call (see [Permissions](docs/ref/permissions.md)).
- `crush-web-tools`: `web_search` and `web_fetch` for every model with per-provider settings (see
  [Web tools](docs/ref/web-tools.md)).
- `crush-mcp`: MCP server and LSP status management for `mcp.json`.
- `crush-goal`: the `/goal` mode, its model tool and its continuation.
- `crush-agents`, `crush-bg-tasks`, `crush-cache-aware-prune` and `crush-provider-claude`, described below.

`extensions/crush-shared` is not an extension: it holds the helpers the extensions share (row text, Crush cards, the
settings page and its announcer, the web tools' bus types, typed reads of loose JSON values, and the test host).

Linux amd64 only. Built on PiG 0.9.5 (pinned in `.github/actions/setup/action.yml`). Crush is a visual and behavioural
reference only; no Crush code is used. Where pig-crush differs from Crush, `docs/ref/inconsistencies.md` says how and
why.

## Build and run

- The recipes use the `pig` on your `$PATH`; install the PiG release from its GitHub releases page.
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
- `ctrl+l` opens the model selector; `ctrl+c` clears the editor and `ctrl+d` quits while it is empty and idle. `esc`
  closes a dialog.
- `ctrl+p` opens the commands overlay (like opencode's command palette), which the frontend takes before PiG sees the
  key: a filterable list of Switch Model, Reasoning Effort, Next Model, Previous Model, Context, Pruning, Prune Now,
  Prune On, Prune Off, Pruned Results, Quota, Checkpoints, Agents, MCP & LSP, Goal, Switch Mode, Undo, Redo, Sessions,
  Settings, Keybinds, To-Do List, Tools, Cost and System Prompt, each with its key, run with `enter` or a double click.
  It works like the model overlay. Next and Previous Model replace PiG's `ctrl+p` model cycling.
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
  the tabbed settings dialog on its Crush tab, `ctrl+shift+j` the frontend's session list (not `/resume`),
  `ctrl+shift+m` the MCP & LSP overlay and `ctrl+shift+g` the Goal overlay. `ctrl+shift+s` focuses the sidebar, keeping
  its scrollbar visible and scrolling it with the arrow keys, `j`/`k`, `pgup`/`pgdn` and `home`/`end` (`esc` leaves).
  They are not listed in the help row. PiG's own overlays (its settings, tree, thinking and model selectors) cannot be
  opened by an extension, and `Env.Send` leaves such an overlay without input, so they have no extra key; `ctrl+l` opens
  the model selector. `ctrl+k` stays with PiG and deletes to the end of the line; a legacy `ctrl+h` is PiG's backspace,
  and the kitty form of `ctrl+h` has no binding.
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
- Slash commands from the extensions: `/sessions`, `/context`, `/tools`, `/cost`, `/prompts`, `/quota`, `/checkpoints`,
  `/agents`, `/todo`, `/pruned`, `/prune` (`now`, `on` or `off`), `/undo`, `/redo`, `/restore N`, `/agent [name]`,
  `/agent-stop <id>`, `/agent-clean`, `/agent-reload`, `/bg` (`stop <id>`), `/mcp-lsp` (`add`, `remove`, `enable`,
  `disable`, `exposure`, `reload` and `-l` for a trusted project), `/goal` (`<text>`, `edit`, `pause`, `resume`,
  `clear`, `done`) and `/claude` (`fast`, `account`, `add` or `remove`), plus PiG's own.
- Overlays (PiG's selectors and settings, the skill viewer) share one key decoder and keymap: `up`/`down`,
  `pgup`/`pgdn`, `home`/`end`, `enter`, `esc`, `tab`/`shift+tab`, `left`/`right`; the wheel scrolls them wherever the
  pointer is. Text inputs take word moves, `ctrl+u`, `ctrl+w`, `shift` selection, `ctrl+c` and `ctrl+x`.
- `/settings` shows eleven tabs: General, Display, Images, Crush, Pruning, Permissions, Checkpoints, Web Tools, Agents,
  Background tasks and Claude Code. `tab`/`shift+tab` switches tabs and typing filters the rows. While the filter is
  empty, on pig-crush's and the extensions' pages `left`/`right` step a value, `space` toggles a boolean, `enter`
  toggles a boolean or opens the input of a number or text, and `ctrl+r` resets a row; changed rows show `*` and each
  change is written to that tab's file at once (`settings.json` for the Crush tab). On PiG's rows `enter` opens a
  submenu or changes the value.
- In the composer `shift+arrows`, `shift+home`/`end` and `ctrl+shift+arrows` select; typing replaces the selection,
  `ctrl+c` copies and `ctrl+x` cuts it.
- The question dialog (`ask`) takes `up` and `down` to move, `enter` to choose, `tab` for the next question, `esc` to
  dismiss.

## Mouse

Mouse capture is on. Wheel scrolls the pane under the pointer. Drag selects text in the chat, sidebar and dialogs; a
double click selects a word, a triple click a line. Releasing the button copies the selection (OSC 52, and `wl-copy` or
`xclip` when present) and shows `OKAY!` over the help row; one notice shows at a time and a new one replaces it. Tool
cards and dialog rows change colour under the pointer, and a click on a card toggles it. A click on a sidebar section
header (`LSPs`, `Skills`, ...) folds it; a double or triple click on a header only toggles, it selects nothing. A click
on an image block in the composer selects it. A click on the model or the thinking level at the right of the help row
opens an overlay to switch the model or the reasoning effort (filter, `up`/`down`, `enter`, `esc`, clicks and the
wheel); the choice is sent as PiG's own `/model provider/id` or `/thinking level`, so it applies only while the composer
takes input.

## Settings and live file

Colours follow the PiG theme. PiG's own settings live in PiG's agent directory (`PIG_CODING_AGENT_DIR` overrides it);
PiG 0.9.5 lets an extension add no rows or tabs to its `/settings`, so the frontend draws pig-crush's own settings as
the `Crush` tab of `/settings`, opened directly with `ctrl+,` (kitty protocol), and each extension's page after it. They
are stored in `<agent dir>/pig-crush/settings.json` (each extension page in its own file), which can also be edited by
hand; the frontend rereads them every half second, so a change shows at once. A missing file, a missing key or a zero
value is the default, which is how pig-crush looked before the file existed.

- `toolLines`: rows of a tool card shown before it collapses. Default 10; the picker steps 5, 10, 15, 20, 30.
- `thinkingLines`: rows of a thinking box shown before it collapses. Default 10; same steps.
- `sidebarWidth`: the sidebar's width in cells, 24 to 60. Default 40; steps of 2 in the Crush tab, applied live. The
  sidebar gives way to the compact header when it would leave the chat under 60 columns.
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
- `themeSwatches`: shows eight coloured blocks (the scheme's base08 to base0F) at the end of each Base24 theme's row in
  the theme picker. Default `true`; off keeps the author only.
- `contextGrid`: `blocks` (default) draws the Context overlay's grid three rows tall across the available width,
  `compact` one row, `off` no grid and no map, only the table; `z` zooms the grid to six rows and hides the map.
- `workingLabel`: the indicator's text. Default `Working`; in the Crush tab press `enter` to open its text input, type
  the label and press `enter` (empty restores the default).

Left out on purpose: the compact breakpoints (a smaller terminal needs the compact layout), mouse capture (the
selection, copy and hover features all rest on it), the native clipboard fallback (it only runs when `wl-copy` or
`xclip` exists) and the scrollbar auto-hide.

The sidebar's plan usage, LSP, MCP, skill, Checkpoints, Agents and Goal sections read a live file the `crush` extension
writes and refreshes: `<agent dir>/pig-crush/live/<hash of the session file>.json`, removed when the session ends. Its
`stats` object (output speed samples, cache read, write and new tokens, end of the last message) feeds the SPEED and
CACHE columns of the sidebar's usage block. Its `context` object (model, window, used, buffer, categories with children
and a capped preview of five items of 400 characters each) feeds the Context overlay; the extension rewrites it on turn
end, message end, compaction and model change. `PIG_CRUSH_LIVE_FILE` points the sidebar at another file; the end-to-end
tests use it for fixtures. Sections without data read `None`.

## Context pruning

`crush-cache-aware-prune` descends from pigpen's `pig-cache-aware-prune` (same author, copied and restructured; pigpen
keeps its own copy). It replaces stale tool output (a result repeated by a later identical call, a read replaced by a
later whole-file read or write, an old failed call) with a short placeholder, but only at moments when that costs no
prompt-cache rebuild: the cache is cold, something else already rebuilds it (compaction, a model change), `/prune now`,
or the reads saved over the next requests clearly exceed the rebuild
(`horizon x removed x read >= margin x tail x (write - read)`, prices as multiples of the input price). Applied prunes
stay applied and are saved in the session, so the cached prefix never changes back. It knows the cache of the Claude
provider, the Anthropic API, OpenCode Zen and Go (Claude models) and any provider with cache prices in PiG's model
registry, and reads the TTL in use from each response. It also caps the context of models whose window exceeds
`contextCap.maxTokens` (350k) by compacting at the end of a run, unless the model has a `compaction.modelOverrides`
entry. The optional `crush_compress` tool lets the model replace finished explorations with its own summary; it is off
until `compress.enabled`.

`/prune now`, `/prune on` and `/prune off` are the only commands: they are silent and show in the footer status
(`pruned 12.3k . pending 4.1k`, or `prune off`). Everything that shows information belongs to the Context overlay.

Its options are the "Pruning" page of `/settings`, stored in `<agent dir>/pig-crush/prune.json`; a workspace
`.pi/crush-cache-aware-prune.json` wins key by key. The settings page and the figures reach the frontend through the
live file; the schema is in `docs/ref/prune.md`.

## Checkpoints

`crush-checkpoints` descends from pigpen's `pig-checkpoints` (same author, copied and restructured; pigpen keeps its own
copy). Before each `edit` or `write` call it keeps the file as it was, grouped by the prompt that led to it, in
`<agent dir>/pig-crush/checkpoints/<session id>/` (contents once each by hash, with an `index.json`, so `/resume` keeps
them). It also tracks foreground agent `bash` calls: it takes a workspace baseline before the call and records created,
modified and deleted regular text files (up to 16 MiB each, 4000 files and 64 MiB per baseline; `.git` and `.pi` are
excluded; binary files, symlinks, oversized files, limit breaches and background jobs are skipped with a notice; user
`!` bash and background jobs are not tracked). `/undo` puts the last prompt's files back (removing files it created),
`/redo` reapplies them and `/restore N` restores the files as they were before checkpoint N, undoing every newer prompt
too. A file the user changed since the agent did is listed and never overwritten without a confirmation (`force` skips
it). The model is told on its next turn which files came back. The three commands are silent: they show a toast and a
compact block. The list of checkpoints is the Checkpoints overlay (`ctrl+shift+k`, a click on the sidebar's Checkpoints
rows, or `ctrl+p`), and `ctrl+p` also has Undo and Redo.

Its options are the "Checkpoints" page of `/settings`, stored in `<agent dir>/pig-crush/checkpoints.json`; a workspace
`.pi/crush-checkpoints.json` may turn it on or off and set `bash` (limits `bashMaxFiles` and `bashMaxBytes` are global).
The page and the list reach the frontend through the live file; the schema is in `docs/ref/checkpoints.md`.

## MCP and LSP

`crush-mcp` manages MCP servers in PiG's `mcp.json` without touching unrelated fields: `/mcp-lsp` lists, adds
(`command [args...]` or `--url <url>`) and removes servers, toggles `enable`/`disable`, sets `exposure` to `codemode`,
`deferred`, `direct` or `hidden`, and reloads PiG's MCP servers. It edits the user `<agent dir>/mcp.json` by default;
`-l` or `--project` edits a trusted workspace's `.pig/mcp.json` (refused while the project is untrusted). OAuth stays
with PiG (`/mcp`, `pig mcp login`). LSP management is read-only there: the extension reports `pig-lsp` status from PiG's
`pig-lsp:status` event because PiG 0.9.5 exposes no LSP config API. The MCP & LSP overlay opens with `ctrl+shift+m`,
`ctrl+p`, `/mcp-lsp` or a sidebar MCP row; add/edit, enable/disable, exposure cycling, remove confirmation and reload
work there.

## Goal

`crush-goal` runs a goal until the model completes it or a budget or command stops it. `/goal <text>` starts one (up to
4000 characters), `/goal` opens the Goal overlay, `/goal edit <text>` replaces the objective, `/goal done` marks it
completed, and `/goal pause`, `/goal resume` and `/goal clear` control it. The model calls the `goal` tool (`complete`,
`blocked` or `status`); when a turn settles while the goal is active, the extension sends one continuation prompt with
the objective, status and usage, up to 20 turns and 200000 tokens. Continuation stops on completion, `blocked`, pause,
clear, budget, user abort or agent error, and never grants new permissions: tool calls in a continuation still ask or
deny by the normal rules. State is a `crush-goal` custom session entry, restored when the session reopens. The sidebar
Goal section shows the status dot, objective, usage and stop reason; the active Goal pill sits above the editor; the
Goal overlay (`ctrl+shift+g`, `ctrl+p`, `/goal` or a sidebar click) shows the status, turns, tokens, objective and
reason, with `p` pause/resume, `c` clear, `e` edit and `esc` close.

## Base24 themes

The `crush` extension's `base24` package turns every scheme of
[tinted-theming/schemes](https://github.com/tinted-theming/schemes) (`base24/`, branch `spec-0.11`, copied as plain
files into `extensions/crush-base24/schemes` with its `LICENSE`) into a PiG theme with the id `base24-<file name>`, plus
`pig-crush-dark`, PiG's built-in dark theme as a Base24 scheme. To take newer schemes, copy the upstream `base24/` files
over the folder. The YAML is embedded in the binary; on start the extension writes the theme JSON files and an
`index.json` into `<agent dir>/pig-crush/themes/` and hands the files to PiG, so `{"theme": "base24-catppuccin-mocha"}`
in PiG's `settings.json` works (a first run applies it a moment after the start, because PiG reads the setting before
any extension runs). In `/settings`, Theme lists automatic, system, dark and light first, then the Base24 themes by
scheme name with the author and a swatch on the right.

Mapping (base24 slot, Crush role, PiG tokens; the table lives in `extensions/crush-base24/base24.go`): base05 is
`fgBase` (`text`), base04 `fgSubtle` (`muted`, comments), base04 and base03 mixed `fgMoreSubtle` (`dim`), base03
`fgMostSubtle` and the separator, base00 `bgBase` (`pageBg`), base01 `bgLeastVisible` (`cardBg`, code blocks), base02
`bgLessVisible` (`toolPendingBg`), base03 or base02 `bgMostVisible` (`selectedBg`), base0E `primary` (`accent`), base0D
`secondary` (`border`), base0B success, base08 error, base0A warning, base0C info (`mdLink`), base14, base12 and base15
the diff and thinking variants, base09 numbers. The tinted tones of the tool cards and highlights are base00 mixed with
the status colour. Text, muted and accent colours that would read below 4.5:1 and 3:1 on base00 are moved toward black
or white until they do, so no scheme gives unreadable text.

## Quota

The sidebar's "Plan usage" block, the help row's quota chip (compact mode) and the Quota overlay (`ctrl+shift+u`, the
`ctrl+p` list, a click on the plan rows) read one event, `pig-crush:quota`; the schema is in `docs/ref/quota.md`. The
`crush` extension's `quota` package publishes it:

- For Codex (`openai-codex`), from the ChatGPT usage endpoint, with GET only and the login PiG already stores. This is
  off by default: turn on "Fetch quota from Codex" in the Crush tab of `/settings`. "Quota refresh" is the time between
  fetches (1 to 60 minutes, default 5).
- For Claude Code, from `crush-provider-claude`, which publishes its own usage as `pig-crush:quota` (provider `claude`).

Any other extension can publish `pig-crush:quota` for its provider. The block follows the current model's provider; with
no quota for it the block is absent.

The Crush tab also has "Quota: credits and spend", "Quota: models", "Quota: history" and "Quota: analytics" to hide
those overlay sections, and "Live sidebar figures" (on by default): while a message streams, the sidebar's context and
speed follow the streamed text, marked with `~` until the provider's own count arrives.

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

## Agents

`crush-agents` descends from pigpen's `pig-agents` (same author, copied and restructured; pigpen keeps its own copy). It
keeps agent modes (Markdown files with frontmatter; the built-in `plan`, `general` and `explore` are embedded as `.mode`
files), subagent runs as child sessions behind the `agent` tool, with `run`, `status`, `steer` and `stop` actions,
permission rules with micromatch globs, optional copy-on-write worktrees, `@` mentions and the mode cycle key. The
silent commands are `/agent [name]`, `/agent-stop <id>`, `/agent-clean` and `/agent-reload`; the lists are the Agents
overlay (`ctrl+shift+a`, the sidebar's Agents rows, or `ctrl+p`). Its options are the "Agents" page of `/settings`,
stored in `<agent dir>/pig-crush/agents.json`; the schema is `docs/ref/agents.md`. Legacy agent tool names map to their
corresponding actions in permission rules. Child reports are framed as untrusted data, and run IDs include a
session-specific prefix to avoid collisions after restart.

## Permissions

`crush-permissions` asks before the tool calls its rules mark "ask", in Crush's Permission Required dialog, and blocks
the ones they deny. It is off until `<agent dir>/pig-crush/permissions.json` enables it, in pigpen's format. See
[Permissions](docs/ref/permissions.md).

## Web tools

`crush-web-tools` gives every model `web_search` (Brave, Jina or SearXNG) and `web_fetch`, with GET requests only, per
provider: `providers.<id>` in `web-tools.json` overrides `enabled`, `mode` (`auto`, `backend` or `off`), `backend`,
`maxResults` and `searxngUrl`, falling back to the global settings. In `auto` mode Claude models ask Claude Code's own
search first over webbus and fall back to the configured backend when unclaimed or failed; `backend` skips the bus and
`off` hides that provider's tools. The "Web Tools" settings page edits the global rows and the provider groups for
claude, openai, anthropic and openrouter. See [Web tools](docs/ref/web-tools.md).

## Bash

`bash` can run commands in the background and returns a log path for the read tool. Use `/bg stop <id>` to stop a job,
or `/bg` or `ctrl+shift+b` to background a running command. See [Bash](docs/ref/bg-tasks.md) for settings and limits.

## Claude

`crush-provider-claude` is a bridge to Claude Code. It descends from pigpen's `pig-claude-bridge` (same author, copied
and restructured; pigpen keeps its own copy) and registers the provider `claude`, whose Claude models run through the
local `claude` command under your own Claude Code login (install it and log in first; Claude Code's own traffic is the
only network use). PiG's tools are served to Claude Code, so every call runs under PiG's approvals; Claude Code's web
search and fetch answer `crush-web-tools`' `web_search` and `web_fetch` on its models, so the tools look the same on
every provider. `/claude fast|account|add|remove` toggles fast mode and manages the Claude accounts of the workspace.
Its options are the "Claude Code" page of `/settings`, stored in `<agent dir>/pig-crush/claude.json`; the old
`claude-bridge.json` is read until that file exists. The plan's usage is published as the `pig-crush:quota` event for
the provider `claude`, so the Plan usage block and the Quota overlay show it. See
[Claude Code bridge](docs/ref/claude.md).

## License

GPL-3.0, see `LICENSE`.
