# AGENTS.md

PiG is a Go terminal app. This repository holds piglin, a Piglet of it: a thin frontend and features built as
extensions. This file holds the conventions that tools cannot check. Formatting, imports and lint rules live in
`.golangci.yml` and `dprint.json`: read those when a rule seems missing here.

Go code also follows [`go-style`](.agents/skills/go-style/SKILL.md): read it before you write, edit or review Go. Where
it differs from this file or from the `go` skill, `go-style` wins, except for what `.golangci.yml` checks: the linter
decides (`funcorder`, for one, puts a type's exported methods before its unexported ones).

## Done

A task is done when every item holds:

1. `golangci-lint fmt --diff` is empty and `golangci-lint run` is clean.
1. `go test -race -shuffle=on ./...` is green in every module you touched, and `just test-e2e` is green when behavior
   visible in the terminal changed.
1. Every changed file still matches its name (see "Files"). Report any split you made or think is needed.
1. Every doc in `docs/` that the task touched is current, and a finished plan is deleted (see "Working docs").

## Layout

The layout is [pigpen](https://github.com/Pi-in-Go/pigpen)'s:

- `components/<name>/`: one PiG package per extension (`package.json`, `README.md`, `provenance.json`, `LICENSE`) with
  the Go module in `components/<name>/extensions/<name>/`. Everything that is not frontend lives here; when the home of
  a feature is unclear, it is an extension. A `pig-` package works in plain PiG, without any frontend; a `piglin-`
  package only makes sense inside piglin. `components/pig-kit/` is the library package the others import.
- `piglets/<name>/`: one Piglet each (`piglet.yaml`, `catalog.json`, `provenance.json`, `README.md`). Its `frontend/`
  member holds only what an extension cannot do (layout, painting, mouse input, editor keys), one package per screen
  area. Its `tests/` are end-to-end `node --test` files that drive the built binary in tmux, using the helpers in
  `tests/tmux.mjs`.
- `patches/`: the changes to PiG that piglin is built with, one per file, flat and numbered in the order they apply. A
  patch is the last resort, for what an extension and the frontend API cannot do, and never touches the SDK. See
  `patches/README.md`.
- `scripts/`: repository tooling, each script with its `*.test.mjs`. `stage-piglets.mjs` copies the shared components
  into each Piglet under `dist/staged/`, as PiG builds no `local:` package from outside the Piglet's folder.
- `docs/`: working docs, git-ignored (see "Working docs").
- One package per concept, named for it: never `view`, `data`, `types`, `models`, `util` or `common`, and an
  `internal/<concept>` package never repeats the extension's name. An extension's root package holds `Extension()` and
  files by SDK surface; SDK-free logic lives in `internal/<concept>`, shared types in one `schema.go`, and provider
  units in `providers/<name>`.
- Icons are in `components/pig-kit/icon`, other glyphs are tokens in `piglets/piglin/frontend/style/style.go` and
  colours are theme tokens; no literal glyph or colour lives elsewhere.
- Every screen follows the [`tui-design-kit`](.agents/skills/tui-design-kit/SKILL.md) skill: read it before a change
  that shows. `piglets/piglin/frontend/DESIGN_KIT.md` adapts it to piglin and wins where the two differ.

## Files

Every file has one **topic**: the noun it is about. Its name states the topic and its content stays inside it. A file
that gains a second topic is split.

- **Names:** snake_case families: `<topic>.go`, `<topic>_<aspect>.go`, `<topic>_test.go`, `<topic>_bench_test.go`. The
  topic is a domain noun (`session.go`, `quota_refill.go`). Every `x.go` has an `x_test.go` beside it.
- **Reserved suffixes:** Go reads a final `_<os>` or `_<arch>` as a build constraint, so `render_windows.go` or
  `input_js.go` compiles only on that platform. Use those endings only for platform files, and pick another aspect word
  otherwise (`render_window_list.go`). `go tool dist list` prints every reserved word.
- **Order:** imports, the main exported type with its doc comment, its constructor and methods, then constants,
  variables and small types right above their first user, helpers last below their first caller. A file reads top-down
  from the main thing to the details.
- **Casing:** MixedCaps exported, camelCase unexported, constants included (`callEventsOn`). Initialisms keep one case
  (`ID`, `JSON`, `userID`). Related constants share a prefix in one `const ( ... )` group. Receivers are one or two
  letters, the same in every method. Packages are one lowercase word.

## Comments

Comments and READMEs are simple, technical and direct, as in [vanilla-image](https://github.com/8-six/vanilla-image).

- A comment carries what the code cannot: a constraint, a workaround, the reason for a choice, a bug link
  (`// TODO(#123): ...`). Code with good names needs none.
- An exported identifier has a doc comment, usually one sentence, that starts with its name. Add a second sentence only
  for what a caller must know: units, concurrency safety, ownership, side effects, errors.
- No history, no origin stories, no restating the code.
- Lines wrap at 120 columns, checked by `lll` with `tab-width: 4`. Code samples, URLs and directives (`//go:build`,
  `//nolint`) stay as written. A trailing comment that would pass 120 columns moves above its line.
- A README has a one-line summary, then install, use and settings as short lists, tables and command blocks.

## Blank lines

`gofumpt` removes blank lines after `{`, before `}`, in runs of two, and before an `if err != nil` that follows an
assignment. Reviewers check the rest, in function bodies, function literals and blocks:

1. A blank line before `if`, `switch`, `select`, `for`, `go`, `defer` and `return`, unless it is the first statement of
   its block.
1. A blank line after the `}` of a multi-line block when another statement follows.
1. A blank line between a group of declarations (`:=`, `var`, `const`) and the logic after it.

An error check stays attached to the call it checks, and a `defer` that releases a resource stays attached to that
check. `else`, `else if` and `case` continue their statement, so they follow the `}` directly.

```go
func healthyRatio(panels []Panel) (float64, error) {
	healthy := countHealthy(panels)
	total := len(panels)

	if total == 0 {
		return 0, nil
	}

	f, err := os.Create("panels.log")
	if err != nil {
		return 0, err
	}
	defer f.Close()

	for _, p := range panels {
		log(f, p)
	}

	return float64(healthy) / float64(total), nil
}
```

## YAML and TOML

dprint formats both. Add by hand the blank lines it keeps but never inserts: between top-level YAML keys, between jobs
and between steps, and between TOML tables and groups of related keys. `go.mod` and `go.sum` change only through `go`
commands, and CI runs `go mod tidy -diff`.

## Shell scripts

A shell script is glue. Once it parses data, loops over it or handles errors, it becomes a Go program under `cmd/`.
Every `.sh` file has:

- `#!/usr/bin/env bash`, `set -euo pipefail`, `IFS=$'\n\t'` and a header comment with name, purpose and usage.
- `main` as the first function and `main "$@"` as the last line, public functions above `_private` helpers.
- Functions of at most 40 lines, every variable quoted and `local`, `local` and command substitution on separate lines.
- Errors on stderr that say what failed and what to do.
- A bats test for every behavior change, written first.

CI runs shellcheck, `shfmt -d -i 4` and bats.

## Lean work

Every line you add earns its place by carrying information. The target is the smallest change that fully solves the
task, as plain as the problem allows:

- One implementation means a concrete type. An interface appears with the second implementation, or when a test or a
  package boundary needs it, and lives in the package that consumes it.
- A helper exists once it has two callers. Generics exist once two types share the code.
- Programmer errors `panic`; everything a caller can cause returns an `error`. An ignored error carries a comment that
  says why.
- The standard library comes first (`slices`, `maps`, `log/slog`, `uuid`, `net/http` routing) before a new dependency.
- Deleted code is deleted, not commented out.

Reports and docs state facts in plain words. Every number names its command, date and machine; a speed-up comes from
`go test -bench -count=10` compared in `benchstat`. Say what you did not verify. Each fact lives in one place, and other
places link to it.

## Working docs

`docs/` holds working docs: plans, research and findings that help the current work and do not ship. It is git-ignored,
so a doc is a scratch pad with a lifetime, and the code, this file and doc comments stay the source of truth.

- **Kinds:** each doc is one of three kinds, named by its folder:
  - `docs/plan/<topic>.md`: a change in progress, with its goal, decisions and steps. One plan per change.
  - `docs/ref/<topic>.md`: research the code cannot show: comparisons with other tools, external APIs, measurements.
  - `docs/issue/<topic>.md`: a problem found and not yet fixed, with how to reproduce it.
- **Names:** lowercase kebab-case nouns, the same topic word the code uses (`bg-tasks`, `web-tools`). One topic per doc,
  like a source file.
- **Header:** the first lines are `# <Title>` and one line `Status: <draft|active|done> · <YYYY-MM-DD>`. Update the date
  when the content changes.
- **Lifetime:** when a plan's change lands, move what stays true into code, doc comments or this file, then delete the
  plan. A fixed issue is deleted. A `ref` doc older than three months is checked against its sources before you rely on
  it.
- **Reading:** before planning a change, read `docs/plan/` and `docs/issue/` for its topic. Treat every doc as notes
  that may be stale, and check its claims against the code.
