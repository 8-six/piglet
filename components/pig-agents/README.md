# pig-agents

Agent modes, subagents behind one agent tool (run, status, steer, stop), worktrees and the single permission gate.

It is one Package of the [truffle Piglet](../../README.md) and installs on its own too:

```sh
pig install ./components/pig-agents
```

The Package builds against [`pig-kit`](../pig-kit/README.md), which sits beside it in a checkout.

## Agents and modes

`pig-agents` descends from pigpen's `pig-agents` (same author, copied and restructured; pigpen keeps its own copy). It
keeps agent modes (Markdown files with frontmatter; the built-in ones are embedded as `.mode` files, see below),
subagent runs as child sessions behind the `agent` tool, with `run`, `status`, `steer` and `stop` actions, permission
rules with the shared glob matcher, optional copy-on-write worktrees, `@` mentions and the mode cycle key. The silent
commands are `/agent [name]`, `/agent-stop <id>`, `/agent-bg`, `/agent-clean` and `/agent-reload`; the lists are the
Agents overlay (`ctrl+shift+a`, the subagent count on the box, or `ctrl+p`). Its options are the "Agents" page of
`/settings`, stored in `<agent dir>/pig-agents/agents.json`. Legacy agent tool names map to their corresponding actions
in permission rules. Child reports are framed as untrusted data, and run IDs include a session-specific prefix to avoid
collisions after restart. Each model call a subagent makes is recorded in the parent session with `appendUsage` (kind
`subagent`), so PiG's session totals and the Cost screen include what subagents spent. `pig-agents` also owns the single
permission gate.

## Built-in modes

Modes are only a prompt, a tool list and permission rules, so they add no tool. A file of the same name in
`<agent dir>/agents/`, `.agents/agents/` or `.pi/agents/` replaces one, and `disable: true` hides it.

| Mode          | Role     | Use                                                                                                |
| ------------- | -------- | -------------------------------------------------------------------------------------------------- |
| `plan`        | primary  | plan without changing files: edits are denied and commands need approval                           |
| `investigate` | primary  | one hard problem: reproduce, narrow down, prove the cause, fix with a test                         |
| `orchestrate` | primary  | split the work across subagents run in parallel, check their reports, decide                       |
| `explore`     | subagent | fast read-only search that answers with paths and excerpts                                         |
| `general`     | subagent | multi-step work with every tool; the default `subagent_type`                                       |
| `research`    | subagent | a question across code, docs and the web, answered with sources; edits are denied                  |
| `review`      | subagent | read-only review of a diff, branch or files; only read-only git commands (status, diff, log, show) |

The mode key (`alt+a` by default) cycles default, `plan`, then the other primary modes, so one press still toggles plan.
In Truffle `shift+tab` does the same, as in Claude Code; plain PiG keeps `shift+tab` for the thinking level, so there
the mode key is `alt+a` (or `shift+tab` once `app.thinking.cycle` is rebound in `keybindings.json`).

`/agent-bg` moves the subagents the main session waits on to the background, as `ctrl+b` does in Claude Code: the
`agent` call returns at once and the report arrives as a message when the run ends. Truffle sends it on `ctrl+b` while
such a subagent runs, and leaves `ctrl+b` to the editor (cursor left) the rest of the time. In plain PiG `ctrl+b` is the
editor's cursor-left key, so `backgroundKey` is empty by default; set it to a free key to have a shortcut.

## Permissions

`pig-agents` gates tool calls in the main session and in child sessions. The base policy is
`<agent dir>/pig-agents/permissions.json`, in pigpen's format; a missing or disabled file allows the base layer (active
modes still apply), and a broken one warns once and allows it. Mode files add `permission` rules and tool lists as
tightening overlays: the main decision is the most restrictive of base and active primary mode, so a mode cannot loosen
a base deny or ask. `yoloMode` turns a final ask into an allow in the main session only; denies still deny. A child
session enforces only its handoff snapshot (base, parent mode and child mode), ignores yolo and turns an ask into a
deny. One Crush Permission Required dialog offers Allow, Allow for this session, Deny and Deny with a reason, with one
grant store per tool and subject. The "Permissions" page of `/settings`, announced by `pig-agents`, edits
`permissions.json`.
