# pig-prune

Cache-aware pruning of stale tool output, and recall of compacted history.

## Install

```sh
pig install ./components/pig-prune
```

Needs [`pig-kit`](../pig-kit/README.md) beside it, as in a checkout.

## What it does

- Replaces stale tool output (repeated results, superseded reads, old failed calls) with a placeholder.
- Only when it costs no prompt-cache rebuild: the cache is cold, something else rebuilds it, `/prune now`, or the reads
  saved over the next requests pay for the rebuild.
- Applied prunes are saved in the session, so the cached prefix never changes back.
- Caps the context (`contextCap.maxTokens`, default the window minus PiG's `reserveTokens`), compacting at the end of a
  run. Does nothing when PiG compaction is off.
- Above 200k and idle, compacts six minutes before the cache expires, unless PiG keeps the cache warm
  (`cacheWarming: idle`, PiG's default).
- `compress` tool: the model replaces finished explorations with its own summary. Off until `compress.enabled`.
- `recall` tool: searches and reads what compaction removed. On by default (`recall.enabled`). Current session only, not
  in subagents.

## Commands

| Command                              | Does                                           |
| ------------------------------------ | ---------------------------------------------- |
| `/prune now`, `on`, `off`            | prune now, enable, disable                     |
| `/prune restore <id>`, `hand <id>`   | restore or prune one call (rebuilds the cache) |
| `/prune set <key> <value>`, `reload` | change or reread the settings                  |
| `/prune results`                     | list the pruned results                        |
| `/prune status`, `stats`             | report                                         |

## Settings

The "Pruning" page of `/settings`, stored in `<agent dir>/pig-prune/prune.json`. A workspace `.pi/pig-prune.json` wins
key by key. Schema: `extensions/pig-prune/prune.schema.json`.

## Origin

From pigpen's `pig-cache-aware-prune`, same author. pigpen keeps its own copy.
