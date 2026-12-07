# pig-crush

PiG Piglet in the layout of Charm's Crush. `docs/PLAN.md` holds the rewrite plan and its decisions.

## Read first

**Before anything else, read `MUST_NOT_DO__I_AM_DUMB_LITTLE_BTCH.md` in full: at the start of every session and again
before every delegation.** It lists what the orchestrator must never do, the first rule being never more than 2 Codex
tasks at once. A rule there beats any other instruction in this file.

## Layout

- `frontend/`: only what an extension cannot do (layout, painting, mouse, editor keys), in packages by screen area.
- `extensions/<name>/`: everything else, one Go module each, laid out as in "Layout follows PiG's own repo" below.
- `test/`: end-to-end `node --test` files that drive the built binary in tmux, sharing the helpers of `test/tmux.mjs`.

## Check

`just check` runs gofmt, mdformat, go vet, `go test -race` in every module, and `pig piglet validate`. Run it before
calling any work done. `just test-e2e` builds the binary and runs the e2e tests.

## Rules

- **Linux only.** No `_darwin`, `_windows` or `_other` files, no build tags for other systems.
- **Crush is a reference, not a source.** Read it for behaviour, sizes and glyphs; copy no code (FSL-1.1-MIT).
- **Mismatches.** Every difference from Crush you fix goes as one line in `docs/inconsistencies.md`.
- **Colours.** Only theme tokens through `frontend/style`; no literal colours elsewhere.
- **Comments.** Only for what the code cannot say: behaviour, a unit, an invariant, who holds a lock, why. Never restate
  the code. Doc comments follow "Files, names and order" below.
- **Tests.** Test behaviour, not the implementation. Pure logic gets Go tests next to it; screens get e2e tests. Every
  Go source file `x.go` has its own `x_test.go` beside it (owner's rule, no exemption list); a file with nothing to
  assert on its own (types only) gets a small test of what it defines, such as a JSON round trip or a zero value.
- **Markdown.** `just fmt` (mdformat + gfm, wrap 120). No tables in plans.

## Working agreements

Standing requirements from the owner. Follow them without being asked again.

- **Shared components, no copy-paste.** Before writing UI code, look for the component that already does it (`hotMap` in
  `frontend/session_hot.go`, `dialog.Step`, `keybinds.Bindings`, `style.Scrollbar`, the shared footer and block
  renderers). Extend it instead of duplicating it. A second copy of a pattern is a bug.
- **One look.** Overlays, lists, dialogs and blocks behave and look as parts of one app: the same keys, hover, wheel,
  click, scrollbar, spacing and footer.
- **One road, one view.** Every key, alias, slash command, click and `ctrl+p` entry that leads to a thing leads to the
  same view (owner rule, after `ctrl+l` opened PiG's old model list). When a feature gets a new look, check every road
  to it: PiG's own keys (`ctrl+l`, `/model`, `/settings`, `/resume`, `/theme`), our chords, the help row, the sidebar
  and `ctrl+p`. A road that PiG takes over is intercepted by the frontend, or written in `docs/inconsistencies.md` with
  the SDK reason.
- **One glyph per thing.** Glyphs (dots, balls, markers, separators, check and cross marks) live as tokens in one file,
  like colours (`frontend/style/glyphs.go`), never as literals in the code; one glyph per kind of thing.
- **Everything is reachable by mouse and keyboard.** Every clickable thing changes colour on hover; lists scroll with
  the wheel; every overlay has a shortcut and a command in the `ctrl+p` list.
- **Dynamic size.** Overlays and blocks take the height and width their content needs, up to the window. No fixed
  heights, no empty space that carries no meaning.
- **Settings.** Every new behaviour or look that has a reasonable alternative becomes a `Crush` setting with a default
  that matches the current look, resettable, in the right tab.
- **Themes.** Colours come from theme tokens only; check one light and one dark theme (for example
  `builtin-solarized-light`) so text, glyph colours and selections stay readable.
- **Terminals.** Kitty is the reference terminal. Anything that works only in kitty is listed in
  `docs/inconsistencies.md` with its fallback.
- **SDK limits.** If PiG's SDK cannot do something, record the reason and the options in `docs/inconsistencies.md`,
  never work around it with hacks. A frontend cannot forward raw keys, and `Env.Send` of an overlay-opening command
  wedges.
- **Privacy and network.** Extensions call the network only when a setting enables it, only with GET, and never send the
  user's name, email or project details. Credentials are read from PiG's own store, never copied or logged.
- **Report what you do.** Every change that differs from Crush gets a line in `docs/inconsistencies.md`. Bugs found on
  the way are fixed and listed separately in the report. Never claim a screen works without an e2e test or saying it was
  not seen in a real terminal.
- **Quota and usage data.** Providers publish one provider-keyed event (`pig-crush:quota`: provider, plan, windows with
  label, used percent and reset time, optional credits and spend). The UI reads only that event, so any extension can
  plug in. Prefer more than the raw windows: when a provider returns them, also carry usage history, cache figures and
  other analytics, taken from the provider and never computed by us. The schema has optional sections for these, and the
  quota overlay shows each section that has data. The schema is `docs/quota.md`; the `crush` extension's `quota` package
  publishes it (Codex from its usage endpoint behind the `quotaFetch` setting and the other providers behind theirs);
  `crush-provider-claude` publishes Claude Code usage itself.
- **Live usage.** The sidebar's context, speed and cache update live while a turn streams: first a prediction (for
  example streamed characters ÷ 4 for tokens, elapsed time for speed), then replaced by the provider's real figures when
  they arrive. Predicted values are marked (for example `~`) until corrected.
- **Compact mode (below 120×30).** The sidebar is hidden, so anything it opens stays reachable: the help row shows a
  clickable `ctx used/window`, and every overlay is in the `ctrl+p` list.
- **Models.** Models can be pinned with `p` or a click on the star in the model overlay. Pinned models sit on top under
  a Pinned header, are stored in the settings file, and are cycled first by Next and Previous Model.
- **Known SDK gaps stay documented, not hacked:** PiG's `/skill:` entries in the `/` list, and the wheel over the
  autocomplete popup.
- **Ask when unclear.** If a request, requirement or piece of feedback is ambiguous, ask the owner until it is 100%
  clear before building. Questions are welcome; guessing is not. Record each answer here as a requirement.
- **Migrated components.** Components moved in from `pigpen/components` become pig-crush modules and pig-crush owns them
  from then on: `pig-cache-aware-prune` → `crush-cache-aware-prune`, `pig-checkpoints` → `crush-checkpoints`,
  `pig-agents` → `crush-agents`, `pig-bg-tasks` → `crush-bg-tasks` (renamed from `crush-bash`: it is a background-task
  runner, as in xoviat/pig-bg-tasks), `pig-claude-bridge` → `crush-provider-claude` (name approved by the owner; it is
  only a bridge to Claude Code and keeps the reference's exact functionality, including its use of Claude Code's own
  login, an owner-approved exception to the privacy rule; it publishes its usage as `pig-crush:quota`, see the quota
  rule). Each gets a sidebar section, an overlay on the shared standard, a `ctrl+p` entry, a settings page of its own,
  and Crush-style tool blocks. Slash commands stay only for silent actions. Pruning is a core feature: the context
  overlay and the sidebar show its figures.
- **Small frontend code stays in the root.** A frontend concept small enough for one or two files, and used only by the
  root package, lives in the root as `session_<topic>.go` (the old `hot`, `todo`, `themes`, `commands`, `helpbar` and
  `mouse` packages), its names prefixed by the concept (`hotMap`, `themeIndex`). A folder is for a concept that has
  several files or that other frontend packages import (owner, 2026-12-06).
- **Layout follows PiG's own repo.** The shape of `MichaelKinsy/PiG` (read it in `.pig/src`) is the standard, for new
  code now and for old code in the final restructure. No `ui/screens/app/data` tiers.
  - Flat domain packages named for what they hold (`chat`, `sidebar`, `editor`, `dialog`, `style`, `settings`, one
    package per overlay when it grows), with several files named by topic inside.
  - Small helpers shared across packages are tiny single-purpose packages directly under `frontend/<name>` (for example
    `keys`, `layout`), one concept each, with a one-line package comment.
  - Tests sit beside the code as `_test.go` files named by topic. End-to-end tests live in `test/` (renamed from
    `tests/`), docs in `docs/`, plans in `docs/`, build helpers stay in the `Justfile`.
  - An extension is one Go module at `extensions/crush-<name>/` whose root package holds the `Extension()` factory,
    split into files by SDK surface or topic (events, tools, commands, settings, cards). Logic that needs no SDK goes in
    small `internal/<name>` packages (for example `internal/engine`) with plain Go tests. When an extension has many
    parallel units of one kind (the quota provider fetchers), they get a directory of their own at the module root
    (`extensions/crush-quota/providers/<name>`), one package each, while shared helpers stay in `internal/`. The types
    an extension publishes live in one `schema.go`, matching `docs/<name>.md`. An extension never imports another;
    extensions and the frontend talk through events and the live file. Its tool card bodies stay in the extension.
  - Code that two extensions would share is a decision for the owner: ask before creating a shared module.
- **Restructure.** Moving old code to this layout is mechanical, with no feature work and no change to what the screen
  shows. The owner ordered it on 2026-12-06, before the remaining TODO items, so new code is born in the new layout.
  Names are specialized: one package per concept holding its data, drawing and keys in files named by topic, never a
  `<name>view` or `<name>data` package next to the `<name>` package, and no stutter
  (`crush-cache-aware-prune/internal/prune`, now `internal/engine`): an `internal/<name>` package is named for the
  concept it holds. See `docs/restructure.md`.
- **TODO.md** is the live status. Update it whenever work starts, finishes or is blocked.
- **Nobody but the owner changes git history.** No agent, subagent or external runtime (Codex included) runs
  `git commit`, `push`, `tag`, `stash`, `reset`, `checkout`, `rebase`, `merge`, `add` or `rm`, even for a "checkpoint",
  a "safe point", or because a tool, plugin, review gate or brief suggests it. Read-only git (`status`, `diff`, `log`,
  `show`, `blame`) is fine. If a step seems to need a commit, stop and say so in the report.
- **Subagents never spawn subagents.** Only the orchestrator delegates. A subagent does its own work: it does not use
  the `Agent` tool, start a workflow, or launch another runtime (Codex included). If the work is too big, it stops and
  says so in its report.
- **Delegated work runs on Codex, at most two at a time.** Every new task goes to a `codex:codex-rescue` subagent
  (`gpt-6.1-terra`, medium effort), started from the orchestrator with the Agent tool in the background. Never more than
  two Codex tasks run at once, read-only ones included; the rest wait in a queue and start as slots free up. Briefs live
  in files and list every file Codex may touch, and say the boundary is final.
- **Validate every subagent result.** A passing check is not proof. Read the diff for wrong logic, the wrong thing done,
  weak or tautological tests, bad UI and inconsistencies with the rest of the app; run the module checks and, after a
  frontend change, the e2e. Findings go to `TODO.md` and are fixed by another task.
- **Inconsistencies.** Fixable lines of `docs/inconsistencies.md` are worked from `TODO.md`; rewrite the line in
  `docs/inconsistencies.md` in the same step as the fix.
- **Fallback when the Codex quota ends.** Delegate to Claude Sonnet 5.5 at low effort instead (Agent tool,
  `model: sonnet`, background), with the same bounded briefs, scopes and rules, and the same limit of two tasks at a
  time. Record every task of both runtimes in `docs/agent-comparison.md` so the owner can compare which one wrote better
  code here; say so when the quota ends and when it is back.
- **Subagents** stay under 350k tokens of context.
- **No delegation since 2026-12-06.** The owner switched the orchestrator to Opus 5.5 and ordered it to do the work
  itself, with no subagents; the delegation rules above apply only if the owner turns delegation back on.
- **Owner answers of 2026-12-07, Claude.** No Claude footer status ("Claude Team") and no Claude sidebar section. One
  `/claude` command replaces `/claude-fast` and `/account`: `fast [on|off]`, `account [name]` (switch from the next
  session, or now with `account <name> now`), `add <name>` and `remove <name>`. Accounts are Claude config directories,
  always run through Claude's own binary, never by copying tokens. Usage is not a command: `crush-provider-claude` asks
  Claude Code for `/usage` after every Claude turn and publishes it as `pig-crush:quota`, since Claude Code's
  `rate_limit_event` carries utilization only near a threshold.
- **Owner answers of 2026-12-07.** Every item of the review in `REPORT.md` is approved, including the frontend `viewer`
  registry, tracking `TODO.md` in git, and widening `crush-shared` with an any-to-string helper (`value.As`) and a typed
  settings page with its announcer (`settingspage`). `crush-shared` now holds `cards`, `hosttest`, `rowtext`,
  `settingspage`, `value` and `webbus` (the web tools' bus types, which `crush-provider-claude` imports too); every
  extension test uses `hosttest` except `crush-provider-claude`'s, kept as ported.
- **Owner answers of 2026-12-06, fifth round.** `ask`, `base24`, `checkpoints`, `permissions`, `quota` and `todo` are
  their own extensions again, `extensions/crush-<name>`, each with an `Extension()` factory. The helpers they share
  (`rowtext`, `hosttest`) live in the shared module `extensions/crush-shared`, which is not an extension; it is the one
  exception to "an extension never imports another". crush reads the quota only from the `pig-crush:quota` event. The
  main session's permission gate is `crush-permissions` (pigpen's format, `<agent>/pig-crush/permissions.json`);
  crush-agents keeps rule evaluation only for its modes and the subagent handoff. `crush-web-tools` owns `web_search`
  and `web_fetch` for every model; on a Claude model `crush-provider-claude` answers them over the `pig-crush:web:*`
  bus. PiG is pinned to main at `0494c0c9bae9951eaf8ab745a42450352a9b8e79` (`pig_commit` in the `Justfile`).
- **Owner answers of 2026-12-06, third round (replaced by the fifth).** `crush-ask`, `crush-todo`, `crush-quota` and
  `crush-base24` are packages of `extensions/crush` (`ask`, `todo`, `quota`, `base24`), each with a `Register(e)` the
  crush factory calls; the Base24 schemes are plain files, no submodule, with a `pig-crush-dark` scheme of the default
  theme. `crush-prune` is `crush-cache-aware-prune` and `crush-claude` is `crush-provider-claude`. pigpen's checkpoints
  are imported.
- **Owner answers of 2026-12-06, second round.** The prune overlay restores only: it lists pruned tool results and enter
  or a click restores one; pruning stays automatic. A file row of a checkpoint opens a unified diff on a reading page,
  in diff theme tokens. `crush-provider-claude` gets a settings page and a sidebar row with its login and session state,
  no overlay of its own; its usage shows in the quota overlay and its tool calls use the existing blocks.
- **Owner answers of 2026-12-06.** Settings and sessions roads: keep whatever is easier as long as it looks the same as
  the other settings. The status dot and the quota separator are one glyph. `frontend/context` becomes
  `frontend/ctxwindow`. The quota chip shows the reset time. `crush-provider-claude` lint: fix the safe findings and
  exclude the style-only linters (funlen, cyclop and the like) for that module, so the ported logic stays as the
  reference.

## Overlays

Every overlay we draw (model, sessions, settings, theme, skills, keybinds, commands, tools, to-do, context, ask, and the
ones to come) follows this standard. A new overlay must follow it, and `TestEveryOverlayDrawsTheSharedFooter` fails when
a titled `dialog.Frame` has no `HelpLine` footer.

- **Footer.** One builder, `dialog.HelpLine(palette, hints, width)`, fed by the overlay's own `[]dialog.Hint`: the key
  in bold, its label dim, pairs joined by a dim `•`, as `↑/↓ choose • enter preview • c copy • esc close`. Order: move
  keys, then actions, then `esc`. Reuse `dialog.HintChoose`, `HintScroll`, `HintPages`, `HintClose`, `HintBack`.
- **Keys.** One keymap, `dialog.Bind`, and one list model, `dialog.Step`. Up/down (plus j/k where there is no text
  input), pgup/pgdn, home/end, mouse wheel, hover and click, enter drills in, tab/shift+tab or left/right switch tabs,
  space or left/right fold. Keys that show in the footer also show in `keybinds.Bindings`.
- **Depth.** A sub-page (preview, detail, skill contents) is one level of `dialog.Depth`: `esc` calls `Depth.Back()`,
  which leaves one level and reports true only on the first page, where esc closes the overlay. Never write per-overlay
  back code. When an overlay opens another overlay (commands, then settings) esc closes it; it does not return.
- **Height.** Dynamic: as tall as the body needs, at most the window (`fitView`). Never a fixed height, never an empty
  block above the footer.
- **Shared parts.** Clickable rows and tabs through `hotMap` (`frontend/session_hot.go`), scrolling through
  `style.Scrollbar`, colours through `style` tokens, one glyph per kind of thing with colour as the only difference.

## Go

Load the `go-style` skill before writing Go, if it is available.

### Make it look good

Only `gofmt` is mandatory. Group related lines, separate logical steps with a blank line where it reads better, and keep
short blocks tight. A reviewer may ask for a change on looks alone. Keep a value and the check of that value together.

### Files, names and order (the shape of PiG's own source)

- **One job per file.** A file is named for one topic and holds only what that name says, so it never drifts from what
  it seems to do. When a file gains a second topic it is split. After a task, check the changed files against their
  names and report any split.
- **Names.** snake_case topic families: `<topic>.go`, `<topic>_<aspect>.go`, `<topic>_test.go`, `<topic>_bench_test.go`.
  The topic is the noun the file is about, never `util.go`, `helpers.go` or `common.go`.
- **Casing.** MixedCaps for exported names, camelCase for unexported ones including constants (`callEventsOn`, never
  ALL_CAPS), acronyms in capitals (`ID`, `JSON`, `URL`), constants grouped by a shared prefix, one or two letter
  receivers, one lowercase word for a package name.
- **Order inside a file.** Imports; the main exported type with its doc comment; its constructor and methods; then
  constants, package variables and small types next to what uses them; helpers last, near their first use. A file reads
  top-down from the main thing to the details.
- **Doc comments.** In PiG's voice: say how the thing behaves and why, in full sentences, with a blank `//` line between
  paragraphs and `[Name]` links to other identifiers. Every exported identifier has one. Comments wrap at 120 columns
  like code (`lll` checks them): fill each line, break between words, indent list items under their marker, and keep
  code samples and directives as written. A trailing comment that would pass 120 columns moves above its line.

### Return early, keep the happy path left

```go
// Avoid
func width(s *Sidebar) int {
	if s != nil {
		if s.visible {
			return s.width
		}
	}
	return 0
}

// Prefer
func width(s *Sidebar) int {
	if s == nil || !s.visible {
		return 0
	}

	return s.width
}
```

### Wrap errors with what was being done; never panic on input

```go
// Avoid
if err := json.Unmarshal(b, &st); err != nil {
	panic(err)
}

// Prefer
if err := json.Unmarshal(b, &st); err != nil {
	return State{}, fmt.Errorf("decode live state %s: %w", path, err)
}
```

### Be lazy: compute on demand, cache per input

Render only what is visible, and cache by the input that changes the output (width, theme, content).

```go
type card struct {
	body   string
	width  int
	render string
}

func (c *card) view(width int) string {
	if c.render != "" && c.width == width {
		return c.render
	}

	c.width = width
	c.render = wrap(c.body, width)

	return c.render
}
```

### Small types, zero values that work

```go
// Prefer a zero value that is ready to use over a constructor that only fills defaults.
type list struct {
	items  []item
	offset int
	follow bool
}

func (l *list) add(it item) {
	l.items = append(l.items, it)

	if l.follow {
		l.offset = l.maxOffset()
	}
}
```

### Accept interfaces where you need them, return concrete types

```go
// Avoid declaring an interface next to its only implementation.
type Renderer interface{ Render(width int) string }

// Prefer declaring the small interface where it is consumed.
func paint(rows []interface{ View(width int) string }, width int) []string
```

### Guard shared state in one place

```go
type session struct {
	mu    sync.Mutex // guards frame and hover
	frame frame
	hover point
}

func (s *session) setHover(p point) bool {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.hover == p {
		return false
	}

	s.hover = p

	return true
}
```

### Table-driven tests on behaviour

```go
func TestTruncateBody(t *testing.T) {
	tests := []struct {
		name  string
		lines int
		want  string
	}{
		{name: "fits", lines: 11, want: ""},
		{name: "hidden", lines: 15, want: "… (5 lines hidden)"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := hint(body(tt.lines))
			if !strings.HasPrefix(got, tt.want) {
				t.Errorf("hint = %q, want prefix %q", got, tt.want)
			}
		})
	}
}
```

### Linter notes

- `exhaustive`: a `default` case does not satisfy it. List every enum value, or let `default` cover the rest with
  `//nolint:exhaustive // why`.
- `err113`: declare a static error and wrap it with `%w`; never `fmt.Errorf("text")` with no wrapped error.

### Standard library first

Use `strings`, `slices`, `maps`, `cmp`, `min`/`max` before writing a helper. No helper that duplicates another.

## YAML (piglet.yaml, workflows)

- A blank line between top-level keys, between jobs, and between list items that are maps (extensions, steps).
- Folded `>` for long prose, literal `|` for multi-line scripts. No long one-line strings.
- Flow style for short scalar lists (`targets: [linux/amd64]`); block style for lists of maps.
- Comments only for a why, such as the version a pin stands for. No header essays.
- Actions by version tag (`actions/checkout@v4`).

```yaml
name: pig-crush
description: >
  PiG in the layout of Charm's Crush: chat and sidebar,
  Crush tool cards, questions, to-do list and context screens.

build:
  targets: [linux/amd64]

extensions:
  - name: crush
    origins: [local:extensions/crush]
    tools: [todo, ask]

  - name: crush-agents
    origins: [local:extensions/crush-agents]
    tools: [agent]
```

## Justfile

- `set default-list` instead of a `default` recipe.
- Recipes a-z inside each group, at most 3 groups; recipes without a group stay on top.
- Global variables only for values several recipes share; a command used by one recipe stays in it.
- Descriptive names everywhere, also in shell loops (`for module in ...`, never `for m in ...`).

# MUST NOT DO

Read this file in full at the start of every session, and again before every delegation. It lists what the orchestrator
has done wrong and must never do again. Each rule comes from a real failure.

## 1. Never run more than 2 Codex tasks at once

What happened: the orchestrator started TEN Codex tasks in one turn, after the owner had said two at most. Eight had to
be cancelled, two were left with half-finished edits, and the frontend module stopped compiling.

Rules:

- The limit is 2 Codex tasks alive at the same time, read-only research included. Not 3, not "just this once".
- Before starting any Codex task, count what is alive: the companion's `status` command lists the active jobs, and the
  agent list shows the subagents. If the count is 2, the task waits in the queue in `TODO.md`.
- Start tasks one slot at a time, as a completion notice frees a slot. Never launch a batch, never "launch everything
  and cancel later".
- Writing the briefs for a whole wave in advance is fine. Starting them all is not.
- When in doubt about the count, start nothing and check.

## 2. Codex always runs through a `codex:codex-rescue` subagent

The owner installed the plugin so Claude Code's own orchestration wraps Codex. Start Codex with the Agent tool
(`subagent_type: codex:codex-rescue`, in the background). Do not start it by running the companion script from the
shell. That is how the ten-task launch happened.

## 3. Stopping a client does not stop a Codex job

Stopping the shell task or the subagent leaves the Codex job running on the Codex side. To stop a job, use the
companion's `cancel <job id>`, then confirm with `status` that it is gone.

## 4. Stay the orchestrator

The orchestrator plans, delegates, verifies and reports. It does not turn into one more worker that fires off tasks
without looking at the state of the system. Before an action that starts work, state the count of running tasks.

## 5. Subagents never spawn subagents

Only the orchestrator delegates. A subagent that finds the work too big stops and reports.

## 6. Nobody but the owner changes git history

No commit, push, tag, stash, reset, checkout, rebase, merge, add or rm, by anyone, for any reason. Read-only git is
fine.

## 7. Do what was asked, then report

When the owner gives a limit, a rule or a correction, write it here or in `AGENTS.md` at once, and follow it from the
next action on. Report plainly, without grovelling and without excuses.
