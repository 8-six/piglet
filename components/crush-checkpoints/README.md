# crush-checkpoints

Checkpoints of edit and write: undo, redo and restore of the files the agent changed.

It is one Package of the [pig-crush Piglet](../../README.md) and installs on its own too:

```sh
pig install ./components/crush-checkpoints
```

The Package builds against [`crush-shared`](../crush-shared/README.md), which sits beside it in a checkout.

## Checkpoints

`crush-checkpoints` descends from pigpen's `pig-checkpoints` (same author, copied and restructured; pigpen keeps its own
copy). Before each tracked `edit` or `write` call it keeps the file as it was, grouped by the prompt that led to it, in
`<agent dir>/pig-crush/checkpoints/<session id>/` (contents once each by hash, with an `index.json`, so `/resume` keeps
them). `/undo` puts the last prompt's files back (removing files it created), `/redo` reapplies them and `/restore N`
restores the files as they were before checkpoint N, undoing every newer prompt too. A file the user changed since the
agent did is listed and never overwritten without a confirmation (`force` skips it). The model is told on its next turn
which files came back. The three commands are silent: they show a toast and a compact block. The list of checkpoints is
the Checkpoints overlay (`ctrl+shift+k`, a click on the sidebar's Checkpoints rows, or `ctrl+p`), and `ctrl+p` also has
Undo and Redo.

Its options are the "Checkpoints" page of `/settings`, stored in `<agent dir>/pig-crush/checkpoints.json`: `enabled`
(default on) and `tools` (default `["edit", "write"]`). A workspace `.pi/crush-checkpoints.json` may turn it on or off.
The page and the list reach the frontend through the live file.
