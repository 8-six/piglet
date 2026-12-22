# pig-prune

Replaces stale tool output only when that costs no prompt-cache rebuild, plus the optional compress tool. The `recall`
tool searches what compaction removed from the context.

It is one Package of the [truffle Piglet](../../README.md) and installs on its own too:

```sh
pig install ./components/pig-prune
```

The Package builds against [`pig-kit`](../pig-kit/README.md), which sits beside it in a checkout.

## Recall

Compaction replaces old messages with a summary, but the session file keeps them. The `recall` tool searches what the
latest compaction took out of the context (messages, tool calls, results, `!` commands and extension reports) and reads
one entry in full, a page at a time. It writes nothing, makes no model call and stores nothing of its own. Thinking,
`!!` commands and its own calls stay out. While the tool is active, each compaction summary sent to the model ends with
a line saying the originals can be searched. It is on by default; `recall.enabled` turns it off from the next session.
It does not search other sessions, and a subagent does not have it.

## Context pruning

`pig-prune` descends from pigpen's `pig-cache-aware-prune` (same author, copied and restructured; pigpen keeps its own
copy). It replaces stale tool output (a result repeated by a later identical call, a read replaced by a later whole-file
read or write, an old failed call) with a short placeholder, but only at moments when that costs no prompt-cache
rebuild: the cache is cold, something else already rebuilds it (compaction, a model change), `/prune now`, or the reads
saved over the next requests clearly exceed the rebuild (`horizon x removed x read >= margin x tail x (write - read)`,
prices as multiples of the input price). Applied prunes stay applied and are saved in the session, so the cached prefix
never changes back. It knows the cache of the Claude provider, the Anthropic API, OpenCode Zen and Go (Claude models)
and any provider with cache prices in PiG's model registry, and reads the TTL in use from each response, keyed by
provider and model; `model_select` re-keys the active model and profile to the new model the handler sees, while
requests read `GetModelInfo` as a fallback. The dynamic horizon is `min(100, (cap - context) / average growth)` with
`gate.horizon` as fallback. The context cap is `contextCap.maxTokens` when set, otherwise each model's context window
minus PiG's `compaction.reserveTokens` (including an exact `provider/modelId` `compaction.modelOverrides` reserve) and
`cacheWarming`, all read from PiG's effective settings through `ctx.GetSettings()`; it compacts at the end of a run and
fails closed when PiG compaction is disabled or its settings cannot be read. `Context.CompactWithOptions` is confirmed
in the SDK. When idle with no pending messages above 200k, pre-expiry compaction is scheduled six minutes before the
cache TTL expires unless PiG's `cacheWarming` is `idle` (PiG's default, which keeps the cache warm itself); the timer
starts at session start, stops at shutdown and cancels on any activity. The optional `compress` tool lets the model
replace finished explorations with its own summary; it is off until `compress.enabled`, accepts or queues compressions
by the cache-aware formula, persists the queue in a session custom entry, flushes it when the agent settles and nudges
at 150k tokens and every +75k with a next-turn message that never starts a turn. Rebuild cost and net savings come from
real session usage entries; the extension makes no direct model calls of its own (compaction usage lands in PiG's
compaction entry and session totals), so no `ctx.AppendUsage` records are needed.

`/prune now`, `/prune on` and `/prune off` set flags silently and show in the footer status
(`pruned 12.3k · pending 4.1k · compress queued 2`, or `prune off`). `/prune restore <id>` and `/prune hand <id>`
restore or prune one call and invalidate the cache (hand pruning confirms while warm); `/prune reload`,
`/prune set <key> <value>`, `/prune status` and `/prune stats` manage and report the settings. Protected names are
checked against the running session's tool registry and missing ones warn. Everything else that shows figures belongs to
the Context overlay.

Its options are the "Pruning" page of `/settings`, stored in `<agent dir>/pig-prune/prune.json`; a workspace
`.pi/pig-prune.json` wins key by key. The settings page and the figures reach the frontend through the live file; the
JSON Schema is `extensions/pig-prune/prune.schema.json`.
