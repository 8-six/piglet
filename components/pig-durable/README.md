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

In plain PiG, a signal that ends PiG in the middle of a turn can record the turn as ended, and then it is not offered.
piglin's PiG tells the two apart.

Limits:

- A bash job never runs again, and its output stops being collected.
- A response that was streaming is lost.
- Open questions and permission prompts are not restored.
- A second PiG on an open session leaves its work alone, and a fork does not take over its parent's work.

## Agents and modes

- The `agent` tool runs subagents as child sessions: `run`, `status`, `steer`, `stop`, optionally in a git worktree.
- Their transcripts are in `pig-durable/sessions` of the data directory, so `--continue` and `/resume` skip them.
- Their model calls count in the session totals and `/cost`.
- A subagent's `bash` has no background jobs, and it has no `goal` tool.
- `/agent` lists the modes and runs. Subcommands: `mode [name]`, `stop <id>`, `bg`, `clean [id|all]`, `reload`.
- `/agent clean` keeps worktrees with uncommitted work; `/agent clean <id> --force` discards one.

| Mode      | Use                                              |
| --------- | ------------------------------------------------ |
| `default` | the session as configured; default subagent type |
| `plan`    | no edits, commands need approval                 |
| `explore` | read-only search                                 |

A mode is a prompt, a tool list and permission rules. A file of the same name in `<agent dir>/agents/` replaces it;
`disable: true` hides it. A project's `.agents/agents/` or `.pi/agents/` can add modes, not replace a built-in.

- `alt+a` cycles modes. piglin also takes `shift+tab`.
- `ctrl+b` in piglin moves a waiting subagent to the background (`/agent bg`). In plain PiG set `backgroundKey`.

## Permissions

The gate is off until enabled. It guards against mistakes; it is not a sandbox: an allowed command can do anything, and
a `deny` on `read` does not cover `cat`.

- Rules are in `<agent dir>/pig-agents/permissions.json` (pigpen's format), edited on the "Permissions" page.
- A missing or disabled file allows everything; a broken one warns and allows.
- A mode can only tighten the rules.
- `yoloMode` turns asks into allows in the main session. Denies still deny.
- A subagent follows the rules it was started with, and an ask is a deny.
- The dialog shows the whole command. "Allow for this session" remembers each part that asked, so a longer line asks for
  the rest.
- A command that writes a file through a redirect is not covered by an `allow` with a pattern, and `write` rules apply
  to the file.
- Paths are matched cleaned, absolute or relative to the project; symlinks are not followed.

## Bash

`bash` can run in the background and returns a log path. `/bg` or `ctrl+shift+b` backgrounds a running command,
`/bg list` lists the jobs, `/bg stop <id>` stops one. In piglin, `alt+w` shows each job with the end of its output and
its log, and `x` stops it. It uses PiG's `shellPath` and `shellCommandPrefix`. A process the shell leaves running does
not hold the call.

## Goal

- `/goal <text>` starts a goal; `edit`, `pause`, `resume`, `clear` and `done` control it.
- While active, each settled turn sends a continuation until the model reports `complete` or `blocked`, a budget ends,
  or you abort.
- Continuations follow the normal permission rules.
- Settings: "Goal" on the "Tasks" page, `<agent dir>/pig-goal/goal.json`: `maxText` (4000), `maxTurns` (20), `maxTokens`
  (200000).

## Files

Settings are in `<agent dir>/pig-agents/`, `pig-background/`, `pig-goal/` and `pig-durable/`; logs, locks and
transcripts are in folders of the same names. Plain PiG has them all in the agent directory, piglin in its
[XDG directories](../../piglets/piglin/README.md#files).

## Origin

The agents come from pigpen's `pig-agents`, same author. pigpen keeps its own copy.
