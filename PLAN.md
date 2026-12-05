# pig-crush rewrite plan

A from-scratch rewrite of pigpen's `piglets/pig-crush` as a standalone repository: a PiG Piglet that looks like Charm's
Crush (near 1:1), with simpler, readable code. You are the orchestrator: split the work below into tasks, hand each task
to a subagent with the context it lists, review what comes back, and keep this file's checklist current. Do the work in
task order; a task is done when its acceptance items hold and `just check` passes.

## Decisions already made (do not reopen)

- **Repository:** standalone at `~/Projects/github/8-six/pig-crush/`. pigpen's `piglets/pig-crush` stays untouched.
- **Contents:** only pig-crush itself: frontend + its own extensions. No pigpen components (no pig-claude-bridge,
  pig-agents, pig-qol...). The user installs those separately.
- **Extensions:** three. `crush` (tool cards, sidebar data, `/sessions`, `/context` `/tools` `/cost` `/prompts`,
  settings), `crush-ask` (`ask`), `crush-base24` (Base24 themes), `crush-todo` (`todo`). 1-3 Go files each.
- **Frontend:** only what an extension cannot do: layout (chat + sidebar + dock), painting the transcript, mouse
  (selection, hover, click, wheel), editor keys. Everything else is an extension. Organise in packages (folders); no
  file over ~400 lines.
- **Look:** near 1:1 Crush. Pig-only features (plan usage, to-do, questions, context screens) use Crush's own idioms:
  section headers, dialog chrome, list rows, help-bar styling. No new visual vocabulary.
- **Colours:** follow the active PiG theme (theme tokens everywhere, including modal borders). No bundled theme by hand;
  `crush-base24` generates one per Base24 scheme.
- **Logo:** Crush's layout (diagonal fields + stacked letterforms + meta row), but the wordmark spells **PIG** (not
  CRUSH), with no "Charm™" or "PiG" tag.
- **Plan usage:** keep. Data comes from `pig-claude-bridge:usage` on the event bus when that package is installed;
  absent otherwise. Sidebar section restyled like Crush sections. Compact line below the editor, left of the help hints,
  styled like the help bar (bold key, dim value, `•` separators, no ↻ or other icons).
- **Modified files:** removed from the sidebar.
- **Newline in editor:** `shift+enter` and `ctrl+j`. Help shows `ctrl+j newline`.
- **Mouse:** keep mouse capture. Own drag-select in every pane (chat, sidebar, dialogs, skill viewer), double-click
  word, triple-click line, copy on release via OSC 52 (+ `wl-copy`/`xclip` fallback if present), toast "Copied to
  clipboard". Clickable things change colour slightly on hover.
- **Skill viewer:** render skill contents as Markdown (glamour), not only syntax highlighting.
- **Platform:** Linux only (`linux/amd64`). No darwin/windows/other files or build tags.
- **PiG version:** unreleased **PiG 0.9.5**, pinned to the last commit of branch `release/0.9.5`:
  `68250b35c0038eae49a7a381f29d5ff5beb5a87c` (2026-12-04). The pin lives only in the Justfile (`pig_commit`); CI reads
  it with `just --evaluate pig_commit`. `just pig` clones PiG into `.pig/src` at that commit and builds `.pig/bin/pig`;
  every recipe uses that binary with `PIG_SOURCE_ROOT=.pig/src`. Go 1.27.4 (`.go-version` at the pin).
- **SDK requirement:** every module requires `github.com/MichaelKinsy/PiG/extensions/sdk v0.9.0`, not a pseudo-version
  of the pin. PiG 0.9.5 itself still requires SDK v0.9.0, the builder links the SDK of the PiG source it fuses into, and
  it refuses a member that requires a newer SDK ("newer than the v0.9.0 this PiG source pins"). The pseudo-version
  `v0.9.1-0.20261205021721-68250b35c003` also has no checksum-database entry. Consequence: code that uses SDK API added
  after v0.9.0 (12 files changed in `extensions/sdk`) compiles in the fused build but not in a standalone `go build`; if
  a task needs such API, ask the user before adding a `replace` to `.pig/src/extensions/sdk`.
- **Old code:** port selectively. Rewrite structure from Crush's design; port logic from pigpen that already works,
  simplified (see [Porting](#porting-from-pigpen)).
- **Crush code:** look only. Crush is FSL-1.1-MIT: read it for behaviour, sizes and glyphs, reimplement; copy no code.
- **E2E tests:** `node --test` files in `tests/`, driving the **built binary** in tmux with PiG's faux provider (the
  frontend only exists in a binary). Go unit tests only for pure logic.
- **Comments:** only where the code cannot say it (unit, invariant, lock owner, why). Exported identifiers get a short
  doc comment.
- **Markdown:** format with mdformat + mdformat-gfm through `uvx` (`just fmt`), wrap 120.

## Facts you need

### PiG

- Docs: <https://pi-in-go.dev/docs/latest/> (any page). Local copy: `pig docs` syncs to `~/.config/pig/docs/bundle-*/`
  and `pig docs show <topic>`. Key pages:
  - Frontend members: <https://pi-in-go.dev/docs/latest/piglet-binaries/> ("Frontend members"; not in the local bundle).
    A frontend is a Go module whose root package exports `func Frontend() frontend.Frontend` from
    `github.com/MichaelKinsy/PiG/extensions/sdk/frontend`. Fused only, native builder only.
  - Piglet manifest: `piglets.md`, `piglet-lifecycle.md`; `pig piglet schema` prints the closed schema.
  - Extension API: `extension-api.md` (UI bridge, widgets, themes, autocomplete), `ui-views.md` (kit nodes, slots such
    as `tool-card`, `mouse-region`), `tui.md`, `event-bus.md`, `themes.md`, `keybindings.md`.
- Frontend SDK source (authoritative for types): `extensions/sdk/frontend/frontend.go` and `view.go` in the PiG 0.9.5
  checkout. Interfaces in use: `Frontend`, `Session`, `ScreenSession` (`Screen()`), `StructuredTranscriptSession`,
  `ProgramStatusSession`; nodes `ToolCard`, `MarkdownText`, `Thinking`, `Editor`, `Working`, `Footer`, `Selector`,
  `Settings`, `Overlay`, `Lines`, `Toast`; regions main/dock/overlay; `Env` actions `Edit`, `Undo`, `Send`, `Act`,
  `Click`, `Wheel`. Raw input (keys, SGR mouse) reaches the session's `HandleInput`.
- Frontend data limits: the frame carries footer data (cwd, branch, session, tokens, cost, context, model, thinking,
  extension statuses). It does **not** carry the context breakdown, plan usage or MCP list. The old code passes those
  from the `crush` extension to the frontend through a per-session JSON file (pigpen
  `piglets/pig-crush/extensions/pig-crush/internal/live/live.go`). Keep that mechanism unless the docs show a frontend
  event-bus API (unknown today; check `frontend.go` first).
- Event bus: `ctx.Events().On/Emit(channel, data)`, JSON by value, synchronous, names prefixed with the owner
  (`pig-claude-bridge:usage`). The payload shape is in pigpen
  `components/pig-claude-bridge/extensions/pig-claude-bridge` (grep `pig-claude-bridge:usage`).
- Build: `pig piglet build piglet.yaml --format binary --targets linux/amd64 --out dist/pig-crush` (`just build`). Needs
  PiG's source: a release pig downloads it; otherwise set `PIG_SOURCE_ROOT`.
- **Fused build pitfall** (found in this session): PiG merges only the `require` lines a member's `go.mod` lists. A
  dependency's own requirement that `go mod tidy` drops (because no member package imports it) is not raised, and the
  build fails with `go: updates to go.mod needed ... go mod tidy`. Fix: add that requirement explicitly to the member's
  `go.mod` with a one-line comment. Diagnose by bisecting members in a copy of `piglet.yaml`, then reproducing with
  PiG's source from `$(go env GOMODCACHE)/github.com/!michael!kinsy/!pi!g@v<ver>` + a `replace` to the member +
  `go build -mod=mod`, and diffing `go.mod`.
- `pig --piglet piglet.yaml` loads the extensions but never the frontend. Use the binary to see the layout.

### What PiG 0.9.5 adds over 0.9.0

From the 98 commit messages on `release/0.9.5` since `v0.9.0` (messages only; read the code or `git show <sha>` before
relying on any item). PiG 0.9.5 ports Pi v1.8.0.

Likely useful here:

- **`pi.appendUsage()`**: extensions can record usage (tokens/cost) into the session ("let extensions record usage with
  pi.appendUsage()", Pi #12654). Check whether the Go SDK exposes it; it may let plan usage or bridge costs show in
  PiG's own footer and `/cost` without a side channel.
- **TUI input fixes**: printable keys, Shift+Backspace/Delete handling (Pi #12728, #12740), and `TextInput.SetValue`
  moving the cursor to the end with an undo step (Pi #12677). Relevant to the editor and dialog inputs.
- **Markdown**: blockquote style kept after list bullets and for quoted HTML/LaTeX blocks (Pi #12697). Compare with the
  glamour rendering in chat.
- **Chord `RenderMessage`** (with `FacetHost.PrincipalKey`, ERNDL-1320): a new message-rendering entry point. Check if
  it reaches the extension or frontend SDK before using it.
- **Screen 256-colour fix** (follow-main port): affects colour fallback when `COLORTERM` is not truecolor; relevant to
  theme tokens and e2e captures with `TERM=xterm-256color`.
- **Session robustness**: dead terminal recorded as `terminal_lost` with bounded cleanup, EPIPE/EIO treated as crashes
  (Pi #12701); a concurrent idle prompt queued into the running one (Pi #12708); lazy session directories (Pi #12702);
  tree navigation summarising the selected prompt (Pi #12577). Matters for `/sessions` and the sessions list.
- **MCP**: stateless protocol 2026-07-28 and extension result hooks; `mcp.json` JSON schema artifact (Pi #12706).
  Relevant to the sidebar MCP section if its data source changes.
- **Skills**: skill name/description cloned so `SKILL.md` buffers are not retained (Pi #12781). The skill viewer reads
  skills; nothing to do unless it held raw buffers.
- **Images**: OpenRouter chat images, `POST /images` API, shared image encode policy with MIME checks. Only if
  attachments chips grow beyond pasting images.

Probably irrelevant to pig-crush: chord sync/store/host internals (cached tables, `ProtocolVersion` 4, document
renames), `env` daemon and SSH transport (`pi-env`), provider fixes (Google, OpenRouter, Bedrock, Groq, DeepSeek,
OpenCode, Baseten), durable core schema v3, Windows bash transport, codemode fixes, nightly release workflow.

Watch for breakage: the SDK pin moves off a tagged version, the chord rename `DefineState` → `DefineDocument` and the
durable schema v3 upgrade happened in this range; if the frontend SDK types differ from the notes in this plan, the SDK
source at the pin wins.

### Crush (reference, look only)

Clone read-only: `git clone --depth 1 https://github.com/charmbracelet/crush /tmp/crush-ref`. The UI lives in
`internal/ui/`. Key places:

- **Layout:** `internal/ui/model/ui.go` (layout fn ~l.4785; compact ~l.4617, ~l.4875). Sidebar width 32; compact if
  width < 120 or height < 30; 1-cell app margins; help bar spans the chat column only.
- **Compact header:** `internal/ui/model/header.go`. Wordmark + `╱` fill + details joined by `•`.
- **Sidebar:** `internal/ui/model/sidebar.go`. Order: logo, session title, blank, cwd+branch, blank, model info, files,
  LSPs, MCPs, skills. Content width - 2; virtual scroll with an auto-hiding `┃` scrollbar.
- **Logo:** `internal/ui/logo/logo.go`, `letterforms.go`. Gradient letterforms, diagonal fields; small form when height
  < 30.
- **Section header:** `internal/ui/common/elements.go` `Section` (~l.257). `Title ───…`, title in fgSubtle, line in the
  separator colour.
- **Model info:** `elements.go` `ModelInfo` (~l.69). `◇ model via provider`, `Reasoning <x>`, `  12% (24.5K) $0.03`.
- **Chat list:** `internal/ui/list/list.go`, `internal/ui/model/chat.go`. Starts at top, grows down, gap 1, follow mode
  on scroll-to-bottom.
- **Messages:** `internal/ui/chat/messages.go`, `user.go`, `assistant.go`. User: `│` in primary + pad 1; assistant: pad
  2; thinking box collapsed to 10 lines; `Thought for <dur>`; turn footer `◇ model via provider in <dur> ───`.
- **Tool cards:** `internal/ui/chat/tools.go` + per-tool files. Icons `●` `✓` `×`; header `Name main (k=v)`; body pad 2,
  10 lines, `… (N lines hidden) [click or space to expand]`.
- **Editor:** `ui.go` ~l.5177, `keys.go` l.131-175. ` >` on the first line, `::: ` on others; placeholders "Ready for
  instructions" etc.
- **Help bar:** `internal/ui/model/status.go`. Key fgMoreSubtle, description fgMostSubtle, separator `•`.
- **Dialogs:** `internal/ui/dialog/`, `common.DialogTitle`. Rounded border in primary; title + `╱` gradient fill;
  selected row bg primary, fg onPrimary; help line below.
- **Mouse:** `chat.go` ~l.965, `list/highlight.go`, `common/common.go` ~l.281. 400 ms multi-click; selection onPrimary
  on primary; copy after 400 ms without a new click.
- **Markdown:** `internal/ui/common/markdown.go`, `styles/quickstyle.go` ~l.306. Glamour v2 with chroma.
- **Tokens:** `internal/ui/styles/quickstyle.go`, `styles.go`, `themes.go`. Map Crush token names to PiG theme roles
  once, in one file.

### pigpen (old implementation)

`~/Projects/github/8-six/pigpen/piglets/pig-crush/` (README, `docs/`, `extensions/`, `frontend/`). Its
`docs/research/crush.md` and `docs/design/decisions.md` hold earlier research. Upstream e2e test style:
`git clone --depth 1 https://github.com/Pi-in-Go/pigpen /tmp/upstream-pigpen`, then read
`piglets/pig-with-batteries/tests/pig-snake.integration.test.mjs`.

## Known defects to fix (from the user's screenshots)

1. Chat starts at the bottom of the pane; it must start at the top and grow down (Crush list behaviour).
1. Text cannot be selected with the mouse anywhere in the TUI.
1. Modal borders use a fixed blue, not the theme's primary.
1. Logo shows "PiG" tag + CRUSH; must be the PIG wordmark in Crush's logo layout.
1. Plan usage section has its own look (big bars, odd spacing); restyle with Crush section/list idioms.
1. Status line `Claude Team · 5h 3% ↻4h · 7d 3% ↻5d` uses icons and its own style; restyle like the help bar.
1. Modified Files section in the sidebar; remove.
1. Newline keys in the editor do not work; use shift+enter and ctrl+j.
1. Skill viewer only highlights; render Markdown.
1. No hover feedback on clickable things.

Every other mismatch with Crush you find while building: fix it and add a line to `docs/inconsistencies.md` (what
differed, what you did). The user wants this report.

## Target layout

```
pig-crush/
  AGENTS.md            done: rules for agents
  Justfile             done: build, run; groups Go (check, fmt, tidy), Test (test, test-e2e)
  LICENSE              GPL-3.0 (copy from pigpen)
  PLAN.md              this file
  README.md            short: what, run, keys, configuration
  piglet.yaml          done
  provenance.json      done
  docs/inconsistencies.md
  extensions/
    crush/             go.mod; extension.go (register, commands, events), cards.go (tool cards), state.go (sidebar/live state, sessions, settings)
    crush-ask/         go.mod; ask.go (+ dialog.go if needed)
    crush-todo/        go.mod; todo.go
  frontend/            go.mod; frontend.go (Frontend/Session glue only)
    layout/            chat/sidebar/dock geometry, compact mode, header
    chat/              transcript list, message/thinking/tool painting, follow mode
    sidebar/           logo, sections, model info, plan usage, LSP/MCP
    editor/            prompt, keys, placeholders, attachments
    dialog/            frame, title, list rows, help line, skill viewer
    mouse/             SGR parsing, hit testing, hover, selection, clipboard
    style/             theme-token mapping, glyphs, markdown renderer
  tests/               *.test.mjs e2e (tmux + faux provider)
```

Adjust names if something fits better, but keep the split: frontend packages by screen area, extensions flat. Delete the
`.gitkeep` files and the empty `prompts/` and `skills/` folders unless a task needs them.

## Code rules

- Read and follow the `go-style` skill (in pigpen's `.claude/skills/`) for every Go file. The user mentioned a
  `ponytail` skill for "safe and lazy Go"; if it is available in your session, load it; otherwise apply: no premature
  abstraction, return errors, no panics on input, compute only on demand, cache per width.
- Follow `AGENTS.md` (breathing code, Go examples).
- Small files, small functions, no helper that duplicates the standard library or another helper.
- No tests that only restate the implementation.
- Every module: `gofmt`, `GOWORK=off go vet ./...`, `GOWORK=off go test -race ./...` (`just check` runs them all, plus
  mdformat and `pig piglet validate`).
- Linux only: no `_darwin`, `_windows`, `_other` files.

## Porting from pigpen

Port, simplified, from `~/Projects/github/8-six/pigpen/piglets/pig-crush/`:

- **Bash step parsing for cards:** `extensions/pig-crush/internal/bashsteps/` → `extensions/crush/cards.go`.
- **Tool card bodies per tool:** `extensions/pig-crush/internal/tools/`, `internal/card/` → `extensions/crush/cards.go`.
- **Live state file to frontend:** `extensions/pig-crush/internal/live/`, `app/livestate.go` →
  `extensions/crush/state.go` + `frontend/sidebar/`.
- **Sessions list:** `extensions/pig-crush/internal/sessions/` → `extensions/crush/state.go`.
- **Settings (Appearance tab):** `internal/settings/`, `internal/settingsreg/` → `extensions/crush/state.go` (only
  settings still needed).
- **Context/tools/cost/prompts report:** `extensions/crush-context/internal/report/` → `extensions/crush/` (merged).
- **Ask dialog:** `extensions/crush-ask/internal/ask/` → `extensions/crush-ask/ask.go`.
- **To-do list + pill:** `extensions/crush-todo/` → `extensions/crush-todo/todo.go`.
- **OSC 52 copy, SGR mouse parsing:** `frontend/focus.go`, `frontend/crush.go` (`isMouse`, `handleMouseLocked`) →
  `frontend/mouse/`.
- **Loader/turn footer:** `frontend/loader.go` → `frontend/chat/` (match Crush's footer).

Drop: the palette (`internal/palette`, `frontend/palette.go`) unless Crush has the equivalent (it has a commands dialog:
match that), the bundled `crush.json` theme, the `PIG_CRUSH_STOCK_TUI` switch unless trivial.

## E2E tests

- Files: `tests/<area>.test.mjs`, one per area (`layout`, `chat`, `editor`, `mouse`, `dialogs`, `ask`, `todo`,
  `sidebar`). Each is self-contained (copy the small tmux helpers into each file, as upstream does).
- Run: `just test-e2e` (builds, then `PIG_CRUSH_BINARY=<abs path> node --test tests/*.test.mjs`). Not in CI.
- Harness (from upstream `pig-snake.integration.test.mjs`): sealed temp dir for `HOME`, `PIG_HOME`,
  `PIG_CODING_AGENT_DIR`, `PI_CODING_AGENT_DIR`; `PIG_TEST_FAUX=1`, `PIG_TEST_FAUX_SCENARIO=parity-basic`,
  `--model test-faux/faux-1`; `TERM=xterm-256color`, `COLORTERM=truecolor`; Go caches from `go env`. Start with
  `tmux new-session -d -x W -y H`, type with `send-keys`, read with `capture-pane -p` (`-e` for colours), poll with an
  `until(what, predicate, ms)` that dumps the screen on timeout. Mouse: send SGR sequences with
  `send-keys -l $'\e[<0;X;YM'`.
- Each known defect above gets at least one assertion (e.g. first user message appears on row 2, not near the bottom;
  ctrl+j adds a `::: ` row; modal border colour equals the theme's primary in `capture-pane -e`).
- Look up which faux scenarios exist in PiG's source (`test/parity/scenarios/`) before writing prompts.

## Tasks

Mark each `[x]` when done. Run `just check` after every task; `just test-e2e` from task 4 on.

- [x] **1. Bootstrap.** Done: `LICENSE`, `AGENTS.md`, `.golangci.yml` (strict, `just lint`), three extension modules
  that only register, a frontend that returns no session (PiG's renderer), `just pig`, `just build`, `just run` and
  `just check` pass; CI and release use `just`.

- [x] **2. Style + tokens.** `frontend/style`: map Crush token names (primary, secondary, fgBase, fgSubtle,
  fgMoreSubtle, fgMostSubtle, onPrimary, bg levels, separator, success/error/warning/info + subtle variants) to PiG
  theme roles in one table; glyphs; glamour renderer cached per width. Unit test: every token resolves for PiG's
  built-in themes. Done: `frontend/style` (`tokens.go` table, `glyphs.go`, `markdown.go` + `glamour.go`, tests); glamour
  v2.0.1 added and `just build` still passes; `exhaustruct_v5` disabled in `.golangci.yml`.

- [x] **3. Layout.** Chat left, sidebar 32 right, dock (editor + status + help) under the chat column only, 1-cell
  margins, compact mode below 120×30 with the 1-row header. Resize handling. Done: `frontend/layout` (pure `Compute`
  geometry + `Header`, table-tested) and a real `Session` in `frontend/` (`session.go` paints rows on the alternate
  screen, `nodes.go` keeps the region trees, `placeholder.go` holds throwaway pane content). The SDK has no node
  delegation: the session paints everything, keys stay with PiG (`HandleInput` returns false).

- [x] **4. Chat.** Top-anchored list with gap 1, follow mode, auto-hiding scrollbar; user/assistant/thinking/turn footer
  exactly as Crush; tool card frame (icons, header, 10-line truncation, click/space expand). E2E harness and
  `tests/layout.test.mjs`, `tests/chat.test.mjs`. Done: `frontend/chat` (`scroll.go`, `truncate.go`, `messages.go`,
  `tools.go`, `chat.go`, table-tested) replaces the chat placeholder; the session opts into
  `StructuredTranscriptSession` (AssistantTurn + Toast nodes) and takes PageUp/PageDown in `HandleInput` (the editor is
  unaffected). Both e2e files pass; resize re-wraps with no stale rows. Not done: wheel and click expand (task 9,
  `Toggle` exists), tool-specific bodies (task 8), a streaming spinner, scrollbar idle-hide. Items are measured in full
  and cached per width, so only the visible rows are painted, not only visible items rendered.

- [x] **5. Editor + help bar.** Prompt glyphs, placeholders, shift+enter / ctrl+j newline, attachments chips, help bar
  styling, status row with extension statuses (plan usage line styled as help). `tests/editor.test.mjs`. Done:
  `frontend/editor` (`wrap.go`, `view.go`, `chips.go`, `help.go`, `keys.go`, unit-tested) and `frontend/dock.go`. The
  dock height now comes from the editor (3-15 text rows + 2 margin, min 5) into `layout.Compute`. `HandleInput` consumes
  ctrl+j (`\n`) and shift+enter (CSI u, modifyOtherKeys) and inserts the break through `Env.Edit` at the editor node's
  cursor. Help row shows status items (bold key, dim value, no icons) then the hints, cut from the end by width.
  Attachment chips are derived from `[paste #N ...]` markers (the Editor node carries no attachments).
  Selector/Lines/Working dock nodes are still placeholder lines. `tests/editor.test.mjs` passes.

- [x] **6. Sidebar.** PIG logo (big and small forms), session title, cwd+branch, model info, plan usage section, LSPs,
  MCPs, skills; no modified files; virtual scroll. Live state file from task 8 (stub until then).
  `tests/sidebar.test.mjs`. Done: `frontend/sidebar` (`logo.go`, `content.go`, `rows.go`, `sidebar.go`, `live.go`,
  `header.go`, table-tested) replaces the sidebar placeholder, and `frontend/livestate.go` polls the live file every 500
  ms. Live file: `<agentDir>/pig-crush/live/<sha256(session file)[:8] hex>.json`, JSON with optional `usage`
  (pig-claude-bridge shape), `lsps`, `mcps`, `skills`; `PIG_CRUSH_LIVE_FILE` overrides the path (the e2e fixture uses
  it); task 8 writes the file. `layout.Header` details now come from `sidebar.HeaderDetails` (branch, trimmed cwd, LSP
  errors, context percent). `Sidebar.Scroll` exists but nothing calls it until the mouse task (wheel) lands, so the
  scrollbar never shows yet.

- [x] **7. Dialogs.** Selector/settings/overlay chrome from theme primary, title with `╱` fill, list rows, help line;
  commands dialog; skill viewer rendering Markdown. `tests/dialogs.test.mjs`. Done: `frontend/dialog` (`frame.go`,
  `rows.go`, `help.go`, `picker.go`, `overlay.go`, `skill.go`, table-tested) replaces the selector/overlay placeholders;
  `frontend/modals.go` draws the blocks centred over the composed screen (overlays at their anchor). Selector and
  Settings dock nodes draw nothing in the dock; keys stay with PiG (`HandleInput` unchanged). The commands dialog is
  whatever selector PiG reports (tabs become radios). A skill invocation reaches the frontend as plain `Lines`; only a
  skill-invocation `Lines.View` carries the source, so `chat` renders Markdown for that case only. The e2e needs
  `settings.json` with `theme: dark`: the default `system` theme has no colours. `tests/dialogs.test.mjs` passes.

- [x] **8. `crush` extension.** Tool cards per tool (bash steps, edit diffs, read, search, fetch, LSP), sessions,
  context/tools/cost/prompts screens in Crush dialog style, live state (context breakdown, plan usage from
  `pig-claude-bridge:usage`, MCP list) for the frontend, settings. Done: `extensions/crush` (`extension.go` commands,
  events and screens, `cards.go` tool bodies, `bashsteps.go` the bash parser, `state.go` live file, `report.go` screen
  rows; table-tested). Cards: a `ToolRenderer` resolver gives `bash`, `read`, `write`, `edit`, `grep`, `find`, `ls`,
  `web_*`, `lsp_*` and `ast_grep` a result body (the header stays the frontend's); `chat.toolBody` now prefers
  `ToolCard.Result` over `Output`. Live file: the writer matches `frontend/sidebar.Live` (`updatedAt`, `usage`, `mcps`,
  `lsps`, `skills`), written when the content changes (session start, turn/message/agent end, model select, the
  `pig-claude-bridge:usage` and `pig-lsp:status` channels) and removed on shutdown; both sides pin the path hash in a
  test. No context breakdown is written because the sidebar has no use for it (it shows PiG's footer percentage);
  `/context` computes it on demand. `/sessions` is `ctx.Select` (the frontend draws the dialog), the other screens are
  `ctx.Custom` pagers the frontend frames. Skipped: settings (nothing left to configure: colours follow the theme and
  the card limits live in the frontend) and a Markdown skill view from the extension (see `docs/inconsistencies.md`).
  `tests/crush.test.mjs` asserts the real live file, the sidebar skill and context percentage, read and edit bodies and
  the screens; `tests/sidebar.test.mjs` keeps `PIG_CRUSH_LIVE_FILE` for plan usage, LSPs and MCPs, which need the
  bridge.

- [x] **9. Mouse.** SGR parsing, hit testing per pane, hover colour shift on clickable items, drag selection (onPrimary
  on primary), double/triple click, copy on release (OSC 52 + `wl-copy`/`xclip`), wheel with coalescing.
  `tests/mouse.test.mjs`. Done: `frontend/mouse` (pure: `event.go` SGR, `clicks.go` 400 ms multi-click and wheel
  coalescer, `selection.go` spans, text extraction and highlight over rendered rows, table-tested) and
  `frontend/{mouse,panes,clipboard}.go`. The session enables SGR mouse (1000, 1003, 1006) in `enterScreen` and disables
  it in `leaveScreen`, so it follows the alternate screen, Suspend and Close; `HandleInput` swallows every mouse report.
  `compose` registers the chat, sidebar, editor and each dialog as panes (drawn area, selectable area, raw rows); a
  press is hit-tested against them (only dialogs while one is open) and a selection stays in the pane it began in,
  clamped to its selectable area (no scrollbar, sidebar gutter or dialog border). Drag, double-click (word) and
  triple-click (line) highlight onPrimary on primary and copy on release: OSC 52 through `Env.Out` plus `wl-copy`
  (Wayland) or `xclip` (X11) run without a shell, then the Crush info status (`OKAY!` badge) over the help row for 5 s.
  Chat: click on a card header or expand hint toggles it, hover shifts the card's colours (`Palette.FgHover`), wheel
  scrolls 3 rows per notch coalesced in 16 ms windows. Sidebar: wheel scrolls and shows its scrollbar. Dialogs: hover
  shifts the row, click highlights it and a double-click chooses it through `Env.Act`, wheel highlights the next or
  previous row. A space toggles the last clicked card only while the editor is empty. `tests/mouse.test.mjs` passes.

- [x] **10. `crush-ask` and `crush-todo`.** Question dialog in Crush dialog chrome (tabs per question, options with
  descriptions and previews, free-text row, review tab); to-do pill above the editor and sidebar section in Crush
  section style, `/todos`. `tests/ask.test.mjs`, `tests/todo.test.mjs`. Done: `extensions/crush-ask` (`ask.go` parse,
  tab/answer state machine and result text; `dialog.go` rows and keys; `extension.go` the tool; table-tested) draws
  `ask` as an overlay whose first row is the title (the frontend frames it), keyboard only. `extensions/ crush-todo`
  (`todo.go`, table-tested) holds `todo`, `/todos` (an overlay), the pill (`SetWidget` lines, `aboveEditor`) and the
  replay of the list from the last `todo` result on the session branch at session start, tree move and compaction. The
  list reaches the sidebar through the event bus: crush-todo emits `pig-crush:todos` and the crush extension writes it
  as the live file's `todos` field; `frontend/sidebar.Live.Tasks` reads it and draws a `To-do` section above plan usage
  while the list is not empty. crush-todo emits again on every turn end because the crush extension may subscribe after
  session start. The faux provider calls extension tools with `Run: ext tool <name> <json>`; both e2e files use it, and
  `todo.test.mjs` reloads with `--continue`. Not done: mouse in the question dialog, ctrl+space whole list, a `todo`
  card body.

- [x] **11. Polish.** Side-by-side pass against Crush for every screen; log and fix each mismatch in
  `docs/inconsistencies.md`. Check the fused-build pitfall: `just build` from a clean cache. Done: plan usage reads
  `5h 3% · 4h` in the help row, sidebar and `/cost`; card headers use Crush's names (`View`, `Glob`, `List`, `Fetch`,
  `Search`, `Diagnostics`, `To-Do`) and `todo` has a `To-Do 1/3 · task` header with a glyph-list body; a double click no
  longer leaves a card toggled; extension warnings and errors before the first message show as a `WARNING` or `ERROR`
  toast (PiG's own `host` notices stay out); `just build` passes from an empty module and build cache; `bashsteps.go`
  and `todo.go` were split (`bashargs.go`, `view.go`); linter notes added to `AGENTS.md`. Not done: mouse in overlays
  (the SDK gives a frontend no way to send keys to an extension overlay), and a full capture-by-capture pass at 140x40
  and 100x28, which only covered the changed screens.

- [x] **12. Docs.** `README.md` (what, `just run`, keys, settings files, plan usage needs pig-claude-bridge),
  `just fmt`, final `just check` and `just test-e2e`. Report to the user: what changed, the inconsistencies list, any
  open questions. Done: `README.md`, `docs/inconsistencies.md` grouped by area with the last pass's fixes; task 11's
  capture pass ran at 140x40 and 100x28 (empty, chat, read, edit, bash, to-do, ask, selector, `/context`), fixing a
  `<nil>` in the to-do header, a stray `…` on padded card rows and the sidebar and header losing the footer while an
  extension dialog is open; `bashsteps.go` and `report.go` split (`bashtext.go`, `rowtext.go`).

## Open items to confirm with the user when reached

- Whether the `crush` settings tab is still wanted, and which settings it keeps.
- CI and release are in `.github/workflows/` (`ci.yml`: `just check` + `just build`; `release.yml`: tag `v<version>`,
  signed Binary, `pig piglet publish`). Before the first release the owner creates a `release` environment with the
  secret `PIGLET_SIGNING_KEY` (Ed25519 key). Both pin PiG `PIG_COMMIT` (0.9.5 commit above); bump it together with the
  SDK pin.
