# piglet

Piglin and its Packages for [PiG](https://github.com/Pi-in-Go/PiG), in [pigpen](https://github.com/Pi-in-Go/pigpen)'s
layout.

| Path                                          | What is in it                                                         |
| --------------------------------------------- | --------------------------------------------------------------------- |
| [`piglets/piglin/`](piglets/piglin/README.md) | the piglin Piglet: its manifest, frontend and end-to-end tests        |
| [`components/`](components)                   | one PiG Package each, installable on its own                          |
| [`patches/`](patches/README.md)               | the changes to PiG that piglin is built with                          |
| [`scripts/`](scripts)                         | repository tooling: `stage-piglets.mjs` prepares a Piglet for a build |

## Packages

| Package                                                     | Tools                   | What it adds                                                                                          |
| ----------------------------------------------------------- | ----------------------- | ----------------------------------------------------------------------------------------------------- |
| [`piglin-core`](components/piglin-core/README.md)           | none                    | Crush tool cards, the live state the frontend reads, the context and cost reports, the settings relay |
| [`pig-durable`](components/pig-durable/README.md)           | `agent`, `bash`, `goal` | agent modes, subagents, the permission gate, background jobs, `/goal`, resume after a restart         |
| [`pig-question`](components/pig-question/README.md)         | `ask`                   | structured questions in a docked panel                                                                |
| [`pig-prune`](components/pig-prune/README.md)               | `compress`, `recall`    | cache-aware pruning of stale tool output, recall of compacted history                                 |
| [`pig-claude-agent`](components/pig-claude-agent/README.md) | none                    | the `claude` provider through Claude Code                                                             |
| [`pig-openkodo`](components/pig-openkodo/README.md)         | none                    | the `openkodo` provider                                                                               |
| [`pig-openrouter`](components/pig-openrouter/README.md)     | none                    | OpenRouter's providers, routing rules, balance and warnings: `/openrouter`                            |
| [`pig-quota`](components/pig-quota/README.md)               | none                    | plan usage of the model's provider: `/quota` and a status line                                        |
| [`pig-todo`](components/pig-todo/README.md)                 | `todo`                  | the to-do list                                                                                        |

A `pig-` Package works in plain PiG too (`pig install ./components/<name>`): its tools, cards, dialogs and widgets use
only PiG's public extension API, and its files live in `<agent dir>/<package name>/`, divided over the
[XDG directories](piglets/piglin/README.md#files) in piglin. A `piglin-` Package only makes sense inside piglin.
[`pig-kit`](components/pig-kit/README.md) is a Go library, not an extension: the helpers the extensions share.

## Build

```sh
just build      # stages the Piglet, patches PiG and builds dist/piglin
just check      # format, lint, tests, vulnerability scan and manifest validation
just test-e2e   # drives the built Binary in tmux
```

PiG refuses a `local:` Package outside its Piglet's folder, so `just stage` copies `components/` beside each
`piglet.yaml` under `dist/staged/` first. To run `pig piglet` commands yourself, use the staged manifest.

## License

GPL-3.0, see `LICENSE`.
