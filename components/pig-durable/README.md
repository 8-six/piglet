# pig-durable

Agent modes, subagents behind one agent tool (run, status, steer, stop), worktrees, the single permission gate, a bash
tool with background jobs and `/goal`. When a session is opened again, it offers to resume what a restart cut off.

It is one Package of the [truffle Piglet](../../README.md) and installs on its own too:

```sh
pig install ./components/pig-durable
```

The Package builds against [`pig-kit`](../pig-kit/README.md), which sits beside it in a checkout.

Its settings and state stay in `<agent dir>/pig-agents/`, `pig-background/` and `pig-goal/`, the folders of the three
Packages it replaces, so nothing needs to be moved. Only its own setting is in `<agent dir>/pig-durable/`.

## Resume after a restart

The session records the work that would die with the process, in `pig-durable` entries: subagent runs, background bash
jobs, whether a turn of the main agent is running, and (in `pig-goal` entries) the goal. When the session is opened
again after a crash, a killed terminal or a quit in the middle of work, a dialog names what was cut off:

- **Resume** continues each subagent in the background on its own transcript, tells the model which jobs were lost and
  whether its last turn was cut, and sends the active goal's next continuation, counted against its budget.
- **Always resume automatically** does the same and turns on "Resume without asking" (the "Resume" page of `/settings`,
  `autoResume` in `<agent dir>/pig-durable/durable.json`). After 5 automatic resumes in a row in which no turn settles,
  it asks again.
- **Not now**, or `esc`, leaves everything stopped and pauses the goal; `/goal resume` and `agent` with `resume` bring
  them back.

Limits: a bash job is never run again, and its output stops being collected when the process ends; a response that was
streaming is lost, so the model is only asked to carry on; open questions and permission prompts are not restored.
Subagent transcripts are kept in `<agent dir>/pig-durable/sessions`, apart from your own, so `--continue` and `/resume`
only offer your sessions. Nested subagents end with their parent. A second PiG on a session that is already open leaves
its work alone, and a fork does not take over its parent's work. A subagent's `bash` is PiG's own, without background
jobs, and it has no `goal` tool.

## Agents and modes

The agents descend from pigpen's `pig-agents` (same author, copied and restructured; pigpen keeps its own copy). The
Package keeps agent modes (Markdown files with frontmatter; the built-in ones are embedded as `.mode` files, see below),
subagent runs as child sessions behind the `agent` tool, with `run`, `status`, `steer` and `stop` actions, permission
rules with the shared glob matcher, optional copy-on-write worktrees, `@` mentions and the mode cycle key. The silent
commands are `/agent [name]`, `/agent-stop <id>`, `/agent-bg`, `/agent-clean` and `/agent-reload`; the lists are the
Agents overlay (`ctrl+shift+a`, the subagent count on the box, or `ctrl+p`). Its options are the "Agents" page of
`/settings`, stored in `<agent dir>/pig-agents/agents.json`. Legacy agent tool names map to their corresponding actions
in permission rules. Child reports are framed as untrusted data, and run IDs include a session-specific prefix to avoid
collisions after restart. Each model call a subagent makes is recorded in the parent session with `appendUsage` (kind
`subagent`), so PiG's session totals and the Cost screen include what subagents spent. `pig-durable` also owns the
single permission gate.

## Built-in modes

Modes are only a prompt, a tool list and permission rules, so they add no tool. A file of the same name in
`<agent dir>/agents/`, `.agents/agents/` or `.pi/agents/` replaces one, and `disable: true` hides it.

| Mode      | Role | Use                                                                                                     |
| --------- | ---- | ------------------------------------------------------------------------------------------------------- |
| `default` | all  | the session as configured; as a subagent, multi-step work with every tool (the default `subagent_type`) |
| `plan`    | all  | plan without changing files: edits are denied and commands need approval                                |
| `explore` | all  | fast read-only search that answers with paths and excerpts; edits and shell are denied                  |

Every built-in works both as the main agent and as a subagent.

The mode key (`alt+a` by default) cycles default, `plan`, then `explore` and any mode of your own, so one press still
toggles plan. In Truffle `shift+tab` does the same, as in Claude Code; plain PiG keeps `shift+tab` for the thinking
level, so there the mode key is `alt+a` (or `shift+tab` once `app.thinking.cycle` is rebound in `keybindings.json`).

`/agent-bg` moves the subagents the main session waits on to the background, as `ctrl+b` does in Claude Code: the
`agent` call returns at once and the report arrives as a message when the run ends. Truffle sends it on `ctrl+b` while
such a subagent runs, and leaves `ctrl+b` to the editor (cursor left) the rest of the time. In plain PiG `ctrl+b` is the
editor's cursor-left key, so `backgroundKey` is empty by default; set it to a free key to have a shortcut.

## Permissions

`pig-durable` gates tool calls in the main session and in child sessions. The base policy is
`<agent dir>/pig-agents/permissions.json`, in pigpen's format; a missing or disabled file allows the base layer (active
modes still apply), and a broken one warns once and allows it. Mode files add `permission` rules and tool lists as
tightening overlays: the main decision is the most restrictive of base and active primary mode, so a mode cannot loosen
a base deny or ask. `yoloMode` turns a final ask into an allow in the main session only; denies still deny. A child
session enforces only its handoff snapshot (base, parent mode and child mode), ignores yolo and turns an ask into a
deny. One Crush Permission Required dialog offers Allow, Allow for this session, Deny and Deny with a reason, with one
grant store per tool and subject. The "Permissions" page of `/settings`, announced by `pig-durable`, edits
`permissions.json`.

## Bash

`bash` can run commands in the background and returns a log path for the read tool. Use `/bg stop <id>` to stop a job,
or `/bg` or `ctrl+shift+b` to background a running command.

## Goal

`/goal` runs a goal until the model completes it or a budget or command stops it. `/goal <text>` starts one (up to the
configured objective length), `/goal` reports the goal status as a short notice, `/goal edit <text>` replaces the
objective, `/goal done` marks it completed, and `/goal pause`, `/goal resume` and `/goal clear` control it. The model
calls the `goal` tool (`complete`, `blocked` or `status`); when a turn settles while the goal is active, the extension
sends one continuation prompt with the objective, status and usage, up to the configured turn and token budgets.
Continuation stops on completion, `blocked`, pause, clear, budget, user abort or agent error, and never grants new
permissions: tool calls in a continuation still ask or deny by the normal rules. State is a `pig-goal` custom session
entry, restored when the session reopens. The active Goal pill sits above the editor. Its options are the "Goal" page of
`/settings`, stored in `<agent dir>/pig-goal/goal.json`: `maxText` (default 4000, 100 to 20000), `maxTurns` (default 20,
1 to 500) and `maxTokens` (default 200000, 1000 to 10000000). New or edited goals use the current settings and store the
resolved limits; existing and resumed goals keep their stored limits. There is no Goal overlay or keybind.
