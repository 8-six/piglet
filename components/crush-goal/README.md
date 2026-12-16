# crush-goal

The /goal commands and goal tool: a goal the agent keeps working toward, with turn and token budgets.

It is one Package of the [pig-crush Piglet](../../README.md) and installs on its own too:

```sh
pig install ./components/crush-goal
```

The Package builds against [`crush-shared`](../crush-shared/README.md), which sits beside it in a checkout.

## Goal

`crush-goal` runs a goal until the model completes it or a budget or command stops it. `/goal <text>` starts one (up to
the configured objective length), `/goal` reports the goal status as a short notice, `/goal edit <text>` replaces the
objective, `/goal done` marks it completed, and `/goal pause`, `/goal resume` and `/goal clear` control it. The model
calls the `goal` tool (`complete`, `blocked` or `status`); when a turn settles while the goal is active, the extension
sends one continuation prompt with the objective, status and usage, up to the configured turn and token budgets.
Continuation stops on completion, `blocked`, pause, clear, budget, user abort or agent error, and never grants new
permissions: tool calls in a continuation still ask or deny by the normal rules. State is a `crush-goal` custom session
entry, restored when the session reopens. The sidebar Goal section shows the status dot, objective, usage and stop
reason; the active Goal pill sits above the editor. Its options are the "Goal" page of `/settings`, stored in
`<agent dir>/pig-crush/goal.json`: `maxText` (default 4000, 100 to 20000), `maxTurns` (default 20, 1 to 500) and
`maxTokens` (default 200000, 1000 to 10000000). New or edited goals use the current settings and store the resolved
limits; existing and resumed goals keep their stored limits. There is no Goal overlay or keybind.
