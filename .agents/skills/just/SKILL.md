______________________________________________________________________

## name: "just" description: "Justfile conventions (just 1.59+): strict header, quoting, arguments, environment, safety. Use when writing, editing or reviewing a justfile."

# Just

Conventions for `justfile`s on `just` 1.59 or later, Linux only. A recipe reads like a small strict script and is safe
with any argument.

## Header

Open every justfile, and every module file, with:

```just
set minimum-version := '1.59.0'

set lazy

set default-list
set default-script

set shell := ['bash', '-euo', 'pipefail', '-c']
set script-interpreter := ['bash', '-euo', 'pipefail']
```

- `lazy` skips the backticks of variables the invoked recipe does not use.
- `default-script` runs each recipe as one bash process, so `cd`, variables and loops span lines.
- `default-list` makes a bare `just` list recipes.

Done means `just --fmt --check` is clean (four-space indent) and `just --list` shows a description for every public
recipe. `just --dry-run <recipe>` shows the evaluated body before a destructive run.

`set unstable` stays out of shared justfiles: lists, `[cache]`, user functions and `&&`/`||` on values change
incompatibly. `import` stays out too, because the earlier import wins on a name clash. When the repository has modules,
add recipes to the module that owns the area; create a new `mod` (`<name>/mod.just`, with a doc comment) only when the
owner approves it.

## Layout and names

The file is `justfile`, lowercase, at the repository root. Order, one blank line between parts: settings, modules,
aliases, exported variables, plain variables, public recipes grouped by purpose (most used first), private helpers.

- Recipes: kebab-case, verb first (`run-migrations`). Standard names: `build`, `test`, `lint`, `fmt`, `check`, `run`,
  `dev`, `clean`, `deploy`. `check` runs everything CI runs.
- Private helpers: leading underscore (`_ensure-venv`), so a dependency shows at the call site that it is internal.
- Variables and parameters: snake_case. Exported variables: SHOUTY_SNAKE_CASE, matching what the tool reads.
- Groups: lowercase, `[group('test')]`. An alias exists only for a recipe typed many times a day.
- Attributes: one per line, ordered group and doc, `[arg]`, execution (`[confirm]`, `[parallel]`, `[working-directory]`,
  `[env]`), then `[script(...)]`.
- Interpolation: `{{ expr }}` with one inner space.
- A recipe with more than three dependencies, or dependencies with arguments, breaks them with `\` and an indent.

## Documentation

A `#` comment above every public recipe and module, as one imperative sentence without a period
(`# Run the test suite`). `[arg(name, help='...')]` explains each parameter whose meaning is not obvious. Private
recipes need none.

## Parameters

- `{{ x }}` pastes text before bash runs, so a value with a space splits and `;` or `$(...)` executes. Interpolate every
  value with `quote()`: `touch {{ quote(name) }}`. Unquoted is fine for literals you wrote without spaces, values
  limited by a `pattern`, and a variadic `*args` meant to split into words.
- `set positional-arguments` and `set export` stay off: both disable the misspelled-parameter check.
- Constrain with `[arg('n', pattern='\d+')]`; a pattern is anchored at both ends and rejects `3; rm -rf /`.
- One or two required parameters are positional; optional or swappable ones are `long` options. A dangerous recipe
  demands an explicit flag with `value=`.
- `*args` passes extra flags to a wrapped tool, with `[no-exit-message]` so the tool's own error is the only one shown.

## Environment

- `env('NAME')` stops before any recipe runs when the variable is missing; give a default only when it is safe
  (`env('LOG_LEVEL', 'info')`). `env_var()` and `env_var_or_default()` are deprecated.
- `set dotenv-load` stays off, since it loads any parent `.env`. Load by path and require it:
  `set dotenv-path := '.env'` with `set dotenv-required`. Secrets come from `set dotenv-command` and a secret manager,
  never a committed file.
- Export only what a tool reads. A variable needed by one recipe uses `[env('NAME', 'value')]`. Secrets are never
  exported module-wide.
- `require('docker')` resolves a tool and fails with a clear message; with `lazy`, recipes that skip it still run
  without it.

## Recipe bodies

- `default-script` already runs bash, so a `#!/usr/bin/env bash` shebang adds nothing. Other languages use
  `[script('uv', 'run', '--script')]`.
- `@`, `-` and `?` do nothing in script recipes; write `rmdir build || true` for an allowed failure.
- `[working-directory('web')]` replaces a leading `cd web`.
- A recipe calls another through a dependency or `&& notify`; `just other` inside a body re-evaluates every variable,
  can run dependencies twice and drops command-line overrides.
- `set default-list` or `[default]` replaces `default: @just --list`.
- Paths come from `justfile_directory() / 'target'` or `source_directory()`, never the current directory, and carry no
  trailing slash (`'a/' / 'b'` gives `a//b`).
- Module-level backticks run before every recipe, even under `--dry-run`, so they stay cheap and read-only. Commands
  that write, deploy or delete belong in recipes.
- `if` expressions choose values known up front (`os()`); bash `if` tests system state.
- `[parallel]` on an aggregate recipe whose dependencies share no files or database: `check: lint typecheck test`.
- `[confirm]` on every recipe that deletes data, deploys or touches production. `just --yes` skips it, so CI passes
  `--yes` only to recipes built for CI.

## Pitfalls tools miss

- `rm -rf {{ dir }}/` with an empty or spaced `dir` deletes the wrong tree. Quote it and guard with
  `[[ -n {{ quote(dir) }} ]]`.
- `{{ ... }}` is evaluated inside bash comments, so a commented-out broken expression still fails.
- `x'...'` strings expand at parse time and cannot see `.env` values or exported variables.
- A variable set with `export` is invisible to backticks in the same module.
- Module recipes run in the module directory, but `justfile_directory()` still returns the root; use
  `source_directory()` for module-relative paths.
- A recipe runs once per distinct argument set in one invocation; a dependency never runs twice.
- A refused `[confirm]` stops everything after it on the command line.
