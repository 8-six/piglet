# pig-durable

Agent modes, subagents, the permission gate, background bash jobs, `/goal` and resume after a restart.

## Install

```sh
pig install ./components/pig-durable
```

Needs [`pig-kit`](../pig-kit/README.md) beside it, as in a checkout.

## Resume after a restart

The session records running subagents, background jobs, the main turn and the goal. After a crash or a quit mid-work, a
dialog names what was cut off:

- **Resume**: continues the subagents, tells the model which jobs were lost and sends the goal's next continuation.
- **Always resume automatically**: also turns on "Resume without asking" (`autoResume` in
  `<agent dir>/pig-durable/durable.json`). After 5 resumes in a row with no settled turn, it asks again.
- **Not now** or `esc`: leaves all stopped and pauses the goal. `/goal resume` and `agent` `resume` bring them back.

Limits:

- A bash job never runs again, and its output stops being collected.
- A response that was streaming is lost.
- Open questions and permission prompts are not restored.
- A second PiG on an open session leaves its work alone, and a fork does not take over its parent's work.

## Agents and modes

- The `agent` tool runs subagents as child sessions: `run`, `status`, `steer`, `stop`, optionally in a git worktree.
- Their transcripts are in `<agent dir>/pig-durable/sessions`, so `--continue` and `/resume` skip them.
- Their model calls count in the session totals and `/cost`.
- A subagent's `bash` has no background jobs, and it has no `goal` tool.
- Commands: `/agent [name]`, `/agent-stop <id>`, `/agent-bg`, `/agent-clean`, `/agent-reload`.

| Mode      | Use                                              |
| --------- | ------------------------------------------------ |
| `default` | the session as configured; default subagent type |
| `plan`    | no edits, commands need approval                 |
| `explore` | read-only search                                 |

A mode is a prompt, a tool list and permission rules. A file of the same name in `<agent dir>/agents/`,
`.agents/agents/` or `.pi/agents/` replaces it; `disable: true` hides it.

- `alt+a` cycles modes. piglin also takes `shift+tab`.
- `ctrl+b` in piglin moves a waiting subagent to the background (`/agent-bg`). In plain PiG set `backgroundKey`.

## Permissions

- Rules are in `<agent dir>/pig-agents/permissions.json` (pigpen's format), edited on the "Permissions" page.
- A missing or disabled file allows everything; a broken one warns and allows.
- A mode can only tighten the rules.
- `yoloMode` turns asks into allows in the main session. Denies still deny.
- A subagent follows the rules it was started with, and an ask is a deny.
- The dialog offers Allow, Allow for this session, Deny and Deny with a reason.

## Bash

`bash` can run in the background and returns a log path. `/bg` or `ctrl+shift+b` backgrounds a running command,
`/bg stop <id>` stops a job.

## Goal

- `/goal <text>` starts a goal; `edit`, `pause`, `resume`, `clear` and `done` control it.
- While active, each settled turn sends a continuation until the model reports `complete` or `blocked`, a budget ends,
  or you abort.
- Continuations follow the normal permission rules.
- Settings: the "Goal" page, `<agent dir>/pig-goal/goal.json`: `maxText` (4000), `maxTurns` (20), `maxTokens` (200000).

## Files

Settings and state are in `<agent dir>/pig-agents/`, `pig-background/`, `pig-goal/` and `pig-durable/`.

## Origin

The agents come from pigpen's `pig-agents`, same author. pigpen keeps its own copy.
